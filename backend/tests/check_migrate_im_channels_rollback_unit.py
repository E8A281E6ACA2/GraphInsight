#!/usr/bin/env python3
"""Verify im_webhook_channels & webhook_nonces SQLite migration, partial unique index, replay uniqueness, rollback & ORM parity."""
from __future__ import annotations

import os
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

from sqlalchemy import create_engine


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"
SCRIPT = BACKEND_DIR / "admin" / "migrate_im_channels.py"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _table_exists(db_path: Path, table_name: str) -> bool:
    with sqlite3.connect(db_path) as conn:
        row = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ? LIMIT 1",
            (table_name,),
        ).fetchone()
    return row is not None


def _run(db_url: str, env_file: Path, *args: str) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    env["ADMIN_DATABASE_URL"] = db_url
    env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    return subprocess.run(  # noqa: S603
        [sys.executable, str(SCRIPT), *args],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def _test_migrate_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="im-ch-mig-") as tmpdir:
        db_path = Path(tmpdir) / "test.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        dry = _run(db_url, env_file, "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stderr}")
        _assert(not _table_exists(db_path, "im_webhook_channels"), "dry-run must not create im_webhook_channels")

        mig = _run(db_url, env_file, "--action", "migrate")
        _assert(mig.returncode == 0, f"migrate failed: {mig.stderr}")
        _assert(_table_exists(db_path, "im_webhook_channels"), "im_webhook_channels not created")
        _assert(_table_exists(db_path, "webhook_nonces"), "webhook_nonces not created")

        # Idempotent re-migrate & status check
        mig2 = _run(db_url, env_file, "--action", "migrate")
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")
        status = _run(db_url, env_file, "--action", "status")
        _assert(status.returncode == 0, f"status failed: {status.stderr}")
        _assert("im_webhook_channels=True" in status.stdout and "webhook_nonces=True" in status.stdout, f"unexpected status: {status.stdout}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")
            conn.execute(
                "INSERT INTO im_webhook_channels "
                "(channel_uid, provider, name, signing_secret_encrypted, signing_secret_masked, kb_ids_json, owner_user_id, owner_subject) "
                "VALUES ('ch-1', 'slack', 'Support Bot', 'enc:v1:abc', 'secr****1234', '[\"kb-1\"]', 1, 'admin')"
            )
            # Partial unique index blocks duplicate active (provider, name)
            dup_active = False
            try:
                conn.execute(
                    "INSERT INTO im_webhook_channels "
                    "(channel_uid, provider, name, signing_secret_encrypted, signing_secret_masked, owner_user_id) "
                    "VALUES ('ch-2', 'slack', 'Support Bot', 'enc:v1:def', 'secr****5678', 1)"
                )
            except sqlite3.IntegrityError:
                dup_active = True
            _assert(dup_active, "uq_im_channels_active_name must reject duplicate active (provider, name)")

            # Soft-delete allows reusing same (provider, name)
            conn.execute("UPDATE im_webhook_channels SET deleted_at = CURRENT_TIMESTAMP WHERE channel_uid = 'ch-1'")
            conn.execute(
                "INSERT INTO im_webhook_channels "
                "(channel_uid, provider, name, signing_secret_encrypted, signing_secret_masked, owner_user_id) "
                "VALUES ('ch-3', 'slack', 'Support Bot', 'enc:v1:ghi', 'secr****9999', 1)"
            )

            # Provider CHECK constraint
            bad_provider = False
            try:
                conn.execute(
                    "INSERT INTO im_webhook_channels "
                    "(channel_uid, provider, name, signing_secret_encrypted, signing_secret_masked, owner_user_id) "
                    "VALUES ('ch-bad', 'telegram', 'Bad', 'enc:v1:x', 'xxxx', 1)"
                )
            except sqlite3.IntegrityError:
                bad_provider = True
            _assert(bad_provider, "ck_im_channels_provider must reject unsupported provider")

            # Nonce uniqueness rejects replay
            conn.execute(
                "INSERT INTO webhook_nonces (provider, channel_uid, nonce_hash, expires_at) "
                "VALUES ('slack', 'ch-3', 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', CURRENT_TIMESTAMP)"
            )
            dup_nonce = False
            try:
                conn.execute(
                    "INSERT INTO webhook_nonces (provider, channel_uid, nonce_hash, expires_at) "
                    "VALUES ('slack', 'ch-3', 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', CURRENT_TIMESTAMP)"
                )
            except sqlite3.IntegrityError:
                dup_nonce = True
            _assert(dup_nonce, "uq_webhook_nonces_provider_channel_hash must reject duplicate nonce")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stderr}")
        _assert(not _table_exists(db_path, "webhook_nonces"), "webhook_nonces remained after rollback")
        _assert(not _table_exists(db_path, "im_webhook_channels"), "im_webhook_channels remained after rollback")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="im-ch-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import AdminUser, Base, IMWebhookChannel, WebhookNonce  # noqa: E402

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(
                bind=engine,
                tables=[AdminUser.__table__, IMWebhookChannel.__table__, WebhookNonce.__table__],
            )
        finally:
            engine.dispose()

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                "INSERT INTO admin_users (username, password_hash, email) VALUES ('owner1', 'hash', 'owner1@example.com')"
            )

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM tables failed: {mig.stderr}")
        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM tables failed: {rb.stderr}")
        _assert(not _table_exists(db_path, "webhook_nonces"), "ORM rollback left webhook_nonces")
        _assert(not _table_exists(db_path, "im_webhook_channels"), "ORM rollback left im_webhook_channels")


def main() -> int:
    _test_migrate_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_IM_CHANNELS_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
