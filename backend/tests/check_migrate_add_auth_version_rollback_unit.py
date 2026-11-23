#!/usr/bin/env python3
"""Verify admin_users.auth_version migration supports dry-run, migrate, normalization, and rollback."""
from __future__ import annotations

import os
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_add_auth_version.py"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _columns(db_path: Path) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute("PRAGMA table_info(admin_users)").fetchall()
    return {str(row[1]) for row in rows}


def _indexes(db_path: Path) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute("PRAGMA index_list(admin_users)").fetchall()
    return {str(row[1]) for row in rows if not str(row[1]).startswith("sqlite_autoindex_")}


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


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    with tempfile.TemporaryDirectory(prefix="graphinsight-migrate-auth-version-") as tmpdir:
        db_path = Path(tmpdir) / "admin.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                """
                CREATE TABLE admin_users (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    username TEXT,
                    email TEXT
                )
                """
            )
            conn.execute("INSERT INTO admin_users(id, username, email) VALUES (1, 'alice', 'alice@example.invalid')")
            conn.commit()

        baseline = _columns(db_path)
        _assert(baseline == {"id", "username", "email"}, f"unexpected baseline columns: {baseline}")

        dry_migrate = _run(db_url, env_file, "--dry-run")
        _assert(dry_migrate.returncode == 0, f"migrate dry-run failed: {dry_migrate.stdout}\n{dry_migrate.stderr}")
        _assert(_columns(db_path) == baseline, f"dry-run modified columns: {_columns(db_path)}")

        migrate = _run(db_url, env_file, "--action", "migrate")
        _assert(migrate.returncode == 0, f"migrate failed: {migrate.stdout}\n{migrate.stderr}")
        _assert("auth_version" in _columns(db_path), f"auth_version missing after migrate: {_columns(db_path)}")
        _assert(not _indexes(db_path), f"unexpected secondary indexes on admin_users: {_indexes(db_path)}")

        with sqlite3.connect(db_path) as conn:
            row = conn.execute("SELECT auth_version FROM admin_users WHERE id = 1").fetchone()
            _assert(row == (1,), f"expected default auth_version=1 on existing row, got {row}")
            constraint_rejected = False
            try:
                conn.execute(
                    "INSERT INTO admin_users(id, username, email, auth_version) VALUES (2, 'bad', 'bad@example.invalid', 0)"
                )
            except sqlite3.IntegrityError:
                constraint_rejected = True
            _assert(constraint_rejected, "expected CHECK (auth_version >= 1) to reject 0")

        migrate_again = _run(db_url, env_file, "--action", "migrate")
        _assert(migrate_again.returncode == 0, f"idempotent migrate failed: {migrate_again.stdout}\n{migrate_again.stderr}")

        dry_rollback = _run(db_url, env_file, "--action", "rollback", "--dry-run")
        _assert(dry_rollback.returncode == 0, f"rollback dry-run failed: {dry_rollback.stdout}\n{dry_rollback.stderr}")
        _assert("auth_version" in _columns(db_path), "rollback dry-run dropped auth_version")

        rollback = _run(db_url, env_file, "--action", "rollback")
        _assert(rollback.returncode == 0, f"rollback failed: {rollback.stdout}\n{rollback.stderr}")
        _assert(_columns(db_path) == baseline, f"unexpected columns after rollback: {_columns(db_path)}")

        rollback_again = _run(db_url, env_file, "--action", "rollback")
        _assert(rollback_again.returncode == 0, f"idempotent rollback failed: {rollback_again.stdout}\n{rollback_again.stderr}")
        _assert(_columns(db_path) == baseline, f"unexpected columns after idempotent rollback: {_columns(db_path)}")

        remigrate = _run(db_url, env_file, "--action", "migrate")
        _assert(remigrate.returncode == 0, f"re-migrate failed: {remigrate.stdout}\n{remigrate.stderr}")
        _assert("auth_version" in _columns(db_path), "auth_version missing after re-migrate")

        # Verify migrate normalizes pre-existing NULL or <1 auth_version rows without failing.
        norm_db_path = Path(tmpdir) / "norm.sqlite3"
        norm_env_file = Path(tmpdir) / "norm.env"
        norm_db_url = f"sqlite:///{norm_db_path}"
        norm_env_file.write_text(f'ADMIN_DATABASE_URL="{norm_db_url}"\n', encoding="utf-8")
        with sqlite3.connect(norm_db_path) as conn:
            conn.execute(
                """
                CREATE TABLE admin_users (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    username TEXT,
                    email TEXT,
                    auth_version BIGINT
                )
                """
            )
            conn.executemany(
                "INSERT INTO admin_users(id, username, email, auth_version) VALUES (?, ?, ?, ?)",
                [
                    (1, "u1", "u1@example.invalid", None),
                    (2, "u2", "u2@example.invalid", 0),
                    (3, "u3", "u3@example.invalid", -5),
                    (4, "u4", "u4@example.invalid", 7),
                ],
            )
            conn.commit()
        norm_run = _run(norm_db_url, norm_env_file, "--action", "migrate")
        _assert(norm_run.returncode == 0, f"normalize migrate failed: {norm_run.stdout}\n{norm_run.stderr}")
        with sqlite3.connect(norm_db_path) as conn:
            rows = conn.execute("SELECT id, auth_version FROM admin_users ORDER BY id ASC").fetchall()
            _assert(rows == [(1, 1), (2, 1), (3, 1), (4, 7)], f"unexpected normalized auth_version rows: {rows}")

    print("MIGRATE_ADD_AUTH_VERSION_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
