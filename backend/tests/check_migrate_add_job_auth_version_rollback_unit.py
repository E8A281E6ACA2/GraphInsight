#!/usr/bin/env python3
"""Verify admin_jobs.requested_auth_version and execution_plane migration & rollback."""
from __future__ import annotations

import os
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_add_job_auth_version.py"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _columns(db_path: Path) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute("PRAGMA table_info(admin_jobs)").fetchall()
    return {str(row[1]) for row in rows}


def _indexes(db_path: Path) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute("PRAGMA index_list(admin_jobs)").fetchall()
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
    with tempfile.TemporaryDirectory(prefix="graphinsight-migrate-job-auth-version-") as tmpdir:
        db_path = Path(tmpdir) / "admin.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                """
                CREATE TABLE admin_jobs (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    job_type TEXT NOT NULL,
                    status TEXT NOT NULL,
                    requested_by INTEGER
                )
                """
            )
            conn.execute(
                "INSERT INTO admin_jobs(id, job_type, status, requested_by) VALUES (1, 'build_graph', 'pending', 7)"
            )
            conn.commit()

        baseline = _columns(db_path)
        _assert(baseline == {"id", "job_type", "status", "requested_by"}, f"unexpected baseline columns: {baseline}")

        dry_migrate = _run(db_url, env_file, "--dry-run")
        _assert(dry_migrate.returncode == 0, f"migrate dry-run failed: {dry_migrate.stdout}\n{dry_migrate.stderr}")
        _assert(_columns(db_path) == baseline, f"dry-run modified columns: {_columns(db_path)}")

        migrate = _run(db_url, env_file, "--action", "migrate")
        _assert(migrate.returncode == 0, f"migrate failed: {migrate.stdout}\n{migrate.stderr}")
        after_migrate = _columns(db_path)
        _assert({"requested_auth_version", "execution_plane"}.issubset(after_migrate), f"columns missing: {after_migrate}")
        _assert(not _indexes(db_path), f"unexpected secondary indexes on admin_jobs: {_indexes(db_path)}")

        with sqlite3.connect(db_path) as conn:
            row = conn.execute("SELECT requested_auth_version, execution_plane FROM admin_jobs WHERE id = 1").fetchone()
            _assert(row == (None, "user"), f"expected legacy row=(None, 'user'), got {row}")
            constraint_rejected = False
            try:
                conn.execute(
                    "INSERT INTO admin_jobs(id, job_type, status, execution_plane) VALUES (2, 'clear_kb', 'pending', 'root')"
                )
            except sqlite3.IntegrityError:
                constraint_rejected = True
            _assert(constraint_rejected, "expected CHECK (execution_plane IN ('user', 'system')) to reject 'root'")

        migrate_again = _run(db_url, env_file, "--action", "migrate")
        _assert(migrate_again.returncode == 0, f"idempotent migrate failed: {migrate_again.stdout}\n{migrate_again.stderr}")

        dry_rollback = _run(db_url, env_file, "--action", "rollback", "--dry-run")
        _assert(dry_rollback.returncode == 0, f"rollback dry-run failed: {dry_rollback.stdout}\n{dry_rollback.stderr}")
        _assert({"requested_auth_version", "execution_plane"}.issubset(_columns(db_path)), "rollback dry-run dropped columns")

        rollback = _run(db_url, env_file, "--action", "rollback")
        _assert(rollback.returncode == 0, f"rollback failed: {rollback.stdout}\n{rollback.stderr}")
        _assert(_columns(db_path) == baseline, f"unexpected columns after rollback: {_columns(db_path)}")

        rollback_again = _run(db_url, env_file, "--action", "rollback")
        _assert(rollback_again.returncode == 0, f"idempotent rollback failed: {rollback_again.stdout}\n{rollback_again.stderr}")
        _assert(_columns(db_path) == baseline, f"unexpected columns after idempotent rollback: {_columns(db_path)}")

        remigrate = _run(db_url, env_file, "--action", "migrate")
        _assert(remigrate.returncode == 0, f"re-migrate failed: {remigrate.stdout}\n{remigrate.stderr}")
        _assert({"requested_auth_version", "execution_plane"}.issubset(_columns(db_path)), "columns missing after re-migrate")

    print("MIGRATE_ADD_JOB_AUTH_VERSION_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
