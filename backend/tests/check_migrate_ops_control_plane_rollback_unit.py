#!/usr/bin/env python3
"""Verify ops_protocol_state SQLite migration, 'default' seed, CHECK/UNIQUE constraints, rollback & ORM parity."""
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
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_ops_control_plane.py"
EXPECTED_TABLE = "ops_protocol_state"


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
    env["PYTHONUTF8"] = "1"
    return subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def _test_migrate_seed_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi090-mig-") as tmpdir:
        db_path = Path(tmpdir) / "mig.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        dry_mig = _run(db_url, env_file, "--action", "migrate", "--dry-run", "--database-url", db_url)
        _assert(dry_mig.returncode == 0, f"migrate dry-run failed: {dry_mig.stdout}\n{dry_mig.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "dry-run created ops_protocol_state")

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate failed: {mig.stdout}\n{mig.stderr}")
        mig2 = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")
        _assert(_table_exists(db_path, EXPECTED_TABLE), "missing ops_protocol_state")

        with sqlite3.connect(db_path) as conn:
            row = conn.execute(
                """
                SELECT state_key, protocol_version, schema_version, switchover_state, write_freeze, min_reader_version
                FROM ops_protocol_state
                WHERE state_key = 'default'
                """
            ).fetchone()
            _assert(row is not None, "missing idempotent 'default' seed row")
            _assert(
                row[0] == "default"
                and int(row[1]) == 1
                and row[2] == "stage12_ops_v1"
                and row[3] == "active"
                and int(row[4]) == 0
                and int(row[5]) == 1,
                f"unexpected seed row: {row}",
            )

            dup_key = False
            try:
                conn.execute("INSERT INTO ops_protocol_state (state_key) VALUES ('default')")
            except sqlite3.IntegrityError:
                dup_key = True
            _assert(dup_key, "expected unique constraint on state_key")

            for label, sql in (
                ("bad switchover_state", "INSERT INTO ops_protocol_state (state_key, switchover_state) VALUES ('b1', 'invalid_state')"),
                ("bad protocol_version", "INSERT INTO ops_protocol_state (state_key, protocol_version) VALUES ('b2', 0)"),
                ("bad min_reader_version", "INSERT INTO ops_protocol_state (state_key, min_reader_version) VALUES ('b3', 0)"),
            ):
                blocked = False
                try:
                    conn.execute(sql)
                except sqlite3.IntegrityError:
                    blocked = True
                _assert(blocked, f"expected CHECK failure for {label}")
            conn.commit()

        dry_rb = _run(db_url, env_file, "--action", "rollback", "--dry-run", "--database-url", db_url)
        _assert(dry_rb.returncode == 0, f"rollback dry-run failed: {dry_rb.stderr}")
        _assert(_table_exists(db_path, EXPECTED_TABLE), "dry-run rollback dropped ops_protocol_state")

        rb = _run(db_url, env_file, "--rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "rollback left ops_protocol_state")

        rb2 = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb2.returncode == 0, f"idempotent rollback failed: {rb2.stderr}")

        remig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(remig.returncode == 0, f"remigrate failed: {remig.stderr}")
        _assert(_table_exists(db_path, EXPECTED_TABLE), "remigrate missing ops_protocol_state")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi090-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        os.environ["ADMIN_DATABASE_URL"] = db_url

        sys.path.insert(0, str(BACKEND_DIR))
        from admin.models import AdminOpsProtocolState  # noqa: E402

        engine = create_engine(db_url, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        AdminOpsProtocolState.__table__.create(bind=engine)
        engine.dispose()

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM table failed: {mig.stderr}")
        with sqlite3.connect(db_path) as conn:
            row = conn.execute("SELECT state_key FROM ops_protocol_state WHERE state_key = 'default'").fetchone()
            _assert(row is not None, "migrate over ORM table failed to seed 'default'")

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM table failed: {rb.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "ORM rollback left ops_protocol_state")


def main() -> int:
    _test_migrate_seed_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_OPS_CONTROL_PLANE_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
