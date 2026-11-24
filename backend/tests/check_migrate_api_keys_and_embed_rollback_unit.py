#!/usr/bin/env python3
"""Verify api_keys & embed_widget_configs SQLite migration, partial unique indexes, CHECK constraints, rollback & ORM parity."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_api_keys_and_embed.py"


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
    with tempfile.TemporaryDirectory(prefix="api-keys-mig-") as tmpdir:
        db_path = Path(tmpdir) / "test.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        dry = _run(db_url, env_file, "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stderr}")
        _assert(not _table_exists(db_path, "api_keys"), "dry-run must not create api_keys")

        mig = _run(db_url, env_file, "--action", "migrate")
        _assert(mig.returncode == 0, f"migrate failed: {mig.stderr}")
        _assert(_table_exists(db_path, "api_keys"), "api_keys not created")
        _assert(_table_exists(db_path, "embed_widget_configs"), "embed_widget_configs not created")

        # Idempotent second migrate & status check
        mig2 = _run(db_url, env_file, "--action", "migrate")
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")
        status = _run(db_url, env_file, "--action", "status")
        _assert(status.returncode == 0, f"status failed: {status.stderr}")
        _assert("api_keys=True" in status.stdout and "embed_widget_configs=True" in status.stdout, f"unexpected status: {status.stdout}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")
            conn.execute(
                "INSERT INTO api_keys (key_uid, name, key_prefix, key_hash, owner_user_id, owner_subject, kb_ids_json, rate_limit_rpm) "
                "VALUES ('key-1', 'primary-key', 'gi_live_12345678', 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 1, 'admin', '[\"kb-1\"]', 60)"
            )
            # Partial unique index uq_api_keys_active_name blocks duplicate active name for same owner
            dup_active = False
            try:
                conn.execute(
                    "INSERT INTO api_keys (key_uid, name, key_prefix, key_hash, owner_user_id, owner_subject) "
                    "VALUES ('key-2', 'primary-key', 'gi_live_99999999', 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', 1, 'admin')"
                )
            except sqlite3.IntegrityError:
                dup_active = True
            _assert(dup_active, "uq_api_keys_active_name must reject duplicate active name")

            # After revoking key-1, reusing same name for owner 1 is allowed
            conn.execute("UPDATE api_keys SET revoked_at = CURRENT_TIMESTAMP WHERE key_uid = 'key-1'")
            conn.execute(
                "INSERT INTO api_keys (key_uid, name, key_prefix, key_hash, owner_user_id, owner_subject) "
                "VALUES ('key-3', 'primary-key', 'gi_live_88888888', 'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc', 1, 'admin')"
            )

            bad_rpm = False
            try:
                conn.execute(
                    "INSERT INTO api_keys (key_uid, name, key_prefix, key_hash, owner_user_id, rate_limit_rpm) "
                    "VALUES ('key-bad', 'bad-rpm', 'gi_live_77777777', 'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd', 1, 99999)"
                )
            except sqlite3.IntegrityError:
                bad_rpm = True
            _assert(bad_rpm, "ck_api_keys_rpm must reject rpm > 6000")

            conn.execute(
                "INSERT INTO embed_widget_configs (widget_uid, name, slug, api_key_uid, kb_id, theme_mode) "
                "VALUES ('wid-1', 'Help Widget', 'help-widget', 'key-3', 'kb-1', 'light')"
            )
            dup_slug = False
            try:
                conn.execute(
                    "INSERT INTO embed_widget_configs (widget_uid, name, slug, api_key_uid, kb_id, theme_mode) "
                    "VALUES ('wid-2', 'Help Widget 2', 'help-widget', 'key-3', 'kb-1', 'dark')"
                )
            except sqlite3.IntegrityError:
                dup_slug = True
            _assert(dup_slug, "uq_embed_widgets_active_slug must reject duplicate active slug")

            conn.execute("UPDATE embed_widget_configs SET deleted_at = CURRENT_TIMESTAMP WHERE widget_uid = 'wid-1'")
            conn.execute(
                "INSERT INTO embed_widget_configs (widget_uid, name, slug, api_key_uid, kb_id, theme_mode) "
                "VALUES ('wid-3', 'Help Widget 3', 'help-widget', 'key-3', 'kb-1', 'auto')"
            )

            bad_theme = False
            try:
                conn.execute(
                    "INSERT INTO embed_widget_configs (widget_uid, name, slug, api_key_uid, kb_id, theme_mode) "
                    "VALUES ('wid-bad', 'Bad Theme', 'bad-theme', 'key-3', 'kb-1', 'neon')"
                )
            except sqlite3.IntegrityError:
                bad_theme = True
            _assert(bad_theme, "ck_embed_widgets_theme must reject invalid theme_mode")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stderr}")
        _assert(not _table_exists(db_path, "embed_widget_configs"), "embed_widget_configs remained after rollback")
        _assert(not _table_exists(db_path, "api_keys"), "api_keys remained after rollback")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="api-keys-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import AdminUser, Base, EmbedWidgetConfig, ScopedAPIKey  # noqa: E402

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(
                bind=engine,
                tables=[AdminUser.__table__, ScopedAPIKey.__table__, EmbedWidgetConfig.__table__],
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
        _assert(not _table_exists(db_path, "embed_widget_configs"), "ORM rollback left embed_widget_configs")
        _assert(not _table_exists(db_path, "api_keys"), "ORM rollback left api_keys")


def main() -> int:
    _test_migrate_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_API_KEYS_AND_EMBED_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
