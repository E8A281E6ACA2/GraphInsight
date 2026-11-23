#!/usr/bin/env python3
"""Verify admin_jobs fencing columns & admin_job_targets SQLite migration & ORM rollback."""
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
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_job_fencing_epoch.py"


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


def _columns(db_path: Path, table_name: str) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute(f"PRAGMA table_info({table_name})").fetchall()
    return {str(row[1]) for row in rows}


def _indexes(db_path: Path, table_name: str) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute(f"PRAGMA index_list({table_name})").fetchall()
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


def _test_legacy_migration_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="graphinsight-migrate-job-fencing-") as tmpdir:
        db_path = Path(tmpdir) / "legacy.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                """
                CREATE TABLE admin_jobs (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    job_type VARCHAR(50) NOT NULL,
                    status VARCHAR(20) NOT NULL DEFAULT 'pending',
                    tenant_id VARCHAR(100),
                    project_id VARCHAR(100),
                    kb_id VARCHAR(100),
                    payload TEXT,
                    result TEXT,
                    error_message TEXT,
                    retry_count INTEGER NOT NULL DEFAULT 0,
                    max_retries INTEGER NOT NULL DEFAULT 3,
                    requested_by INTEGER NULL,
                    requested_auth_version BIGINT NULL,
                    execution_plane VARCHAR(20) NOT NULL DEFAULT 'user',
                    trace_id VARCHAR(100),
                    claimed_by VARCHAR(100),
                    claim_expires_at DATETIME,
                    last_heartbeat_at DATETIME,
                    started_at DATETIME,
                    finished_at DATETIME,
                    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
                    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
                    targets_hash VARCHAR(64) NULL
                )
                """
            )
            conn.execute(
                "INSERT INTO admin_jobs (job_type, status, kb_id, payload) VALUES ('build_graph', 'pending', 'kb-1', '{}')"
            )
            conn.commit()

        baseline_cols = _columns(db_path, "admin_jobs")

        dry = _run(db_url, env_file, "--action", "migrate", "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stdout}\n{dry.stderr}")
        _assert(not _table_exists(db_path, "admin_job_targets"), "dry-run created admin_job_targets")

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate failed: {mig.stdout}\n{mig.stderr}")
        _assert(_table_exists(db_path, "admin_job_targets"), "admin_job_targets missing after migrate")
        _assert("ix_admin_job_targets_job_state" in _indexes(db_path, "admin_job_targets"), "state index missing")

        new_cols = _columns(db_path, "admin_jobs")
        expected = {"claim_epoch", "run_round", "version", "cancel_requested"}
        _assert(expected.issubset(new_cols), f"missing job columns: {expected - new_cols}")

        with sqlite3.connect(db_path) as conn:
            row = conn.execute(
                "SELECT claim_epoch, run_round, version, cancel_requested FROM admin_jobs WHERE id = 1"
            ).fetchone()
            _assert(row == (0, 1, 1, 0), f"unexpected backfilled defaults: {row}")

            # Verify raw SQL insert omitting new columns (BLOCKER-7A-01 / server_default parity)
            conn.execute("INSERT INTO admin_jobs (job_type, status, kb_id) VALUES ('reindex_chunks', 'pending', 'kb-1')")
            conn.execute(
                "INSERT INTO admin_job_targets (job_id, kb_id, doc_id) VALUES (1, 'kb-1', 'doc-a')"
            )
            dup_failed = False
            try:
                conn.execute(
                    "INSERT INTO admin_job_targets (job_id, kb_id, doc_id) VALUES (1, 'kb-1', 'doc-a')"
                )
            except sqlite3.IntegrityError:
                dup_failed = True
            _assert(dup_failed, "expected UNIQUE(job_id, doc_id) to reject duplicate target")
            conn.commit()

        mig_again = _run(db_url, env_file, "--action", "migrate")
        _assert(mig_again.returncode == 0, f"idempotent migrate failed: {mig_again.stdout}\n{mig_again.stderr}")

        dry_rb = _run(db_url, env_file, "--action", "rollback", "--dry-run")
        _assert(dry_rb.returncode == 0, f"rollback dry-run failed: {dry_rb.stdout}\n{dry_rb.stderr}")
        _assert(_table_exists(db_path, "admin_job_targets"), "rollback dry-run dropped admin_job_targets")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        _assert(not _table_exists(db_path, "admin_job_targets"), "admin_job_targets survived rollback")
        _assert(_columns(db_path, "admin_jobs") == baseline_cols, f"unexpected cols after rollback: {_columns(db_path, 'admin_jobs')}")

        rb_again = _run(db_url, env_file, "--action", "rollback")
        _assert(rb_again.returncode == 0, f"idempotent rollback failed: {rb_again.stdout}\n{rb_again.stderr}")

        remig = _run(db_url, env_file, "--action", "migrate")
        _assert(remig.returncode == 0, f"re-migrate failed: {remig.stdout}\n{remig.stderr}")
        _assert(_table_exists(db_path, "admin_job_targets"), "admin_job_targets missing after re-migrate")
        _assert(expected.issubset(_columns(db_path, "admin_jobs")), "job columns missing after re-migrate")


def _test_orm_create_all_rollback_compatibility() -> None:
    """Verify BLOCKER-7A-01 / ADV-6A-04: Base.metadata.create_all SQLite DB + raw SQL inserts + clean rollback."""
    with tempfile.TemporaryDirectory(prefix="graphinsight-orm-job-fencing-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        os.environ["ADMIN_DATABASE_URL"] = db_url
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))
        from admin.database import Base  # noqa: E402
        from admin.models import AdminJob, AdminJobTarget, AdminUser  # noqa: F401, E402

        engine = create_engine(db_url, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        Base.metadata.create_all(bind=engine)
        engine.dispose()

        expected = {"claim_epoch", "run_round", "version", "cancel_requested"}
        _assert(expected.issubset(_columns(db_path, "admin_jobs")), "ORM missing fencing columns")
        _assert(_table_exists(db_path, "admin_job_targets"), "ORM missing admin_job_targets")

        # Raw SQL INSERT omitting fencing columns must succeed via ORM server_default
        with sqlite3.connect(db_path) as conn:
            conn.execute(
                """
                INSERT INTO admin_jobs (
                    job_type, status, tenant_id, project_id, kb_id, payload, retry_count, max_retries
                ) VALUES ('reindex_chunks', 'pending', 't-1', 'p-1', 'kb-1', '{}', 0, 3)
                """
            )
            row = conn.execute(
                "SELECT claim_epoch, run_round, version, cancel_requested, execution_plane FROM admin_jobs WHERE id = 1"
            ).fetchone()
            _assert(row == (0, 1, 1, 0, "user"), f"unexpected raw insert defaults: {row}")
            conn.commit()

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"ORM SQLite rollback failed: {rb.stdout}\n{rb.stderr}")
        _assert(not _table_exists(db_path, "admin_job_targets"), "ORM admin_job_targets survived rollback")
        cols_after = _columns(db_path, "admin_jobs")
        _assert(expected.isdisjoint(cols_after), f"ORM fencing columns survived rollback: {cols_after & expected}")

        remig = _run(db_url, env_file, "--action", "migrate")
        _assert(remig.returncode == 0, f"ORM re-migrate failed: {remig.stdout}\n{remig.stderr}")


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    _test_legacy_migration_and_rollback()
    _test_orm_create_all_rollback_compatibility()
    print("MIGRATE_JOB_FENCING_EPOCH_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
