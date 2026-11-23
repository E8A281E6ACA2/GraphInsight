"""
数据库迁移脚本：为 admin_jobs 增加单调 fencing epoch / version / run_round / cancel_requested，
并创建/回滚 frozen target 状态表 admin_job_targets（GI-WO-050.01 / GI-WO-050.02）。
"""
from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

from dotenv import find_dotenv, load_dotenv
from sqlalchemy import create_engine, text


backend_dir = Path(__file__).parent.parent
sys.path.insert(0, str(backend_dir))

from admin.database import ADMIN_DATABASE_URL, engine as default_engine  # noqa: E402

if not os.getenv("GRAPHINSIGHT_BACKEND_ENV_FILE", "").strip():
    load_dotenv(find_dotenv(), override=True)


JOBS_TABLE = "admin_jobs"
TARGETS_TABLE = "admin_job_targets"
TARGETS_UQ_NAME = "uq_admin_job_targets_job_doc"
TARGETS_STATE_INDEX = "ix_admin_job_targets_job_state"

PG_JOB_CHECK_CONSTRAINTS = (
    ("chk_admin_jobs_claim_epoch_non_negative", "claim_epoch >= 0"),
    ("chk_admin_jobs_run_round_positive", "run_round >= 1"),
    ("chk_admin_jobs_version_positive", "version >= 1"),
)

TARGET_CHECK_CONSTRAINTS = (
    ("chk_admin_job_targets_state", "state IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')"),
    ("chk_admin_job_targets_claim_epoch_non_negative", "claim_epoch >= 0"),
    ("chk_admin_job_targets_attempt_non_negative", "attempt >= 0"),
)


def _safe_db_url(raw: str) -> str:
    if "@" not in raw:
        return raw
    left, right = raw.split("@", 1)
    if "://" in left and ":" in left.split("://", 1)[1]:
        prefix, account = left.split("://", 1)
        username = account.split(":", 1)[0]
        return f"{prefix}://{username}:****@{right}"
    return raw


def _dialect_name(target_engine) -> str:
    dialect = target_engine.dialect.name
    if dialect not in {"postgresql", "sqlite"}:
        raise RuntimeError(f"unsupported dialect: {dialect}")
    return dialect


def _table_exists(conn, dialect: str, table_name: str) -> bool:
    if dialect == "postgresql":
        row = conn.execute(
            text(
                """
                SELECT 1
                FROM information_schema.tables
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = :table_name
                LIMIT 1
                """
            ),
            {"table_name": table_name},
        ).scalar()
        return bool(row)
    row = conn.execute(
        text("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = :table_name LIMIT 1"),
        {"table_name": table_name},
    ).scalar()
    return bool(row)


def _columns(conn, dialect: str, table_name: str) -> set[str]:
    if not _table_exists(conn, dialect, table_name):
        return set()
    if dialect == "postgresql":
        rows = conn.execute(
            text(
                """
                SELECT column_name
                FROM information_schema.columns
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = :table_name
                """
            ),
            {"table_name": table_name},
        ).fetchall()
        return {str(row[0]) for row in rows}
    rows = conn.execute(text(f"PRAGMA table_info({table_name})")).fetchall()
    return {str(row[1]) for row in rows}


def _pg_constraint_exists(conn, table_name: str, constraint_name: str) -> bool:
    row = conn.execute(
        text(
            """
            SELECT 1
            FROM pg_constraint con
            JOIN pg_class rel ON rel.oid = con.conrelid
            WHERE rel.relname = :table_name
              AND pg_table_is_visible(rel.oid)
              AND con.conname = :constraint_name
            LIMIT 1
            """
        ),
        {"table_name": table_name, "constraint_name": constraint_name},
    ).scalar()
    return bool(row)


def _print_plan(action: str, dialect: str) -> None:
    print("-" * 60)
    print(f"计划动作: {action} (dialect={dialect})")
    if action == "migrate":
        print(f"- if {JOBS_TABLE} exists: add columns claim_epoch, run_round, version, cancel_requested")
        if dialect == "postgresql":
            for cname, expr in PG_JOB_CHECK_CONSTRAINTS:
                print(f"- ensure constraint {cname} CHECK ({expr}) on {JOBS_TABLE}")
        print(f"- ensure table {TARGETS_TABLE} + UNIQUE({TARGETS_UQ_NAME}) + INDEX({TARGETS_STATE_INDEX})")
        return
    print(f"- drop index {TARGETS_STATE_INDEX} if present")
    print(f"- drop table {TARGETS_TABLE} if present")
    if dialect == "postgresql":
        for cname, _ in PG_JOB_CHECK_CONSTRAINTS:
            print(f"- drop constraint {cname} on {JOBS_TABLE} if present")
    print(f"- drop columns cancel_requested, version, run_round, claim_epoch from {JOBS_TABLE} if present")


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        pk_def = "id SERIAL PRIMARY KEY"
        ts_def = "TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()"
        ts_nullable = "TIMESTAMP WITH TIME ZONE NULL"
        bool_false = "FALSE"
    else:
        pk_def = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        ts_def = "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"
        ts_nullable = "DATETIME NULL"
        bool_false = "0"

    if _table_exists(conn, dialect, JOBS_TABLE):
        cols = _columns(conn, dialect, JOBS_TABLE)
        add_specs = (
            ("claim_epoch", "BIGINT NOT NULL DEFAULT 0"),
            ("run_round", "INTEGER NOT NULL DEFAULT 1"),
            ("version", "INTEGER NOT NULL DEFAULT 1"),
            ("cancel_requested", f"BOOLEAN NOT NULL DEFAULT {bool_false}"),
        )
        for col_name, col_ddl in add_specs:
            if col_name not in cols:
                conn.execute(text(f"ALTER TABLE {JOBS_TABLE} ADD COLUMN {col_name} {col_ddl}"))
                print(f"✓ added column {JOBS_TABLE}.{col_name}")
            else:
                print(f"✓ {JOBS_TABLE}.{col_name} already exists")

        conn.execute(text(f"UPDATE {JOBS_TABLE} SET claim_epoch = 0 WHERE claim_epoch IS NULL OR claim_epoch < 0"))
        conn.execute(text(f"UPDATE {JOBS_TABLE} SET run_round = 1 WHERE run_round IS NULL OR run_round < 1"))
        conn.execute(text(f"UPDATE {JOBS_TABLE} SET version = 1 WHERE version IS NULL OR version < 1"))
        conn.execute(text(f"UPDATE {JOBS_TABLE} SET cancel_requested = {bool_false} WHERE cancel_requested IS NULL"))

        if dialect == "postgresql":
            for cname, expr in PG_JOB_CHECK_CONSTRAINTS:
                if not _pg_constraint_exists(conn, JOBS_TABLE, cname):
                    conn.execute(text(f"ALTER TABLE {JOBS_TABLE} ADD CONSTRAINT {cname} CHECK ({expr})"))
                    print(f"✓ added constraint {cname}")
                else:
                    print(f"✓ constraint {cname} already exists")
    else:
        print(f"✓ table {JOBS_TABLE} absent; skipped additive job columns")

    if not _table_exists(conn, dialect, TARGETS_TABLE):
        fk_clause = f" REFERENCES {JOBS_TABLE}(id) ON DELETE CASCADE" if _table_exists(conn, dialect, JOBS_TABLE) else ""
        check_lines = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in TARGET_CHECK_CONSTRAINTS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {TARGETS_TABLE} (
                    {pk_def},
                    job_id INTEGER NOT NULL{fk_clause},
                    kb_id VARCHAR(100) NOT NULL,
                    doc_id VARCHAR(64) NOT NULL,
                    state VARCHAR(20) NOT NULL DEFAULT 'pending',
                    claim_epoch BIGINT NOT NULL DEFAULT 0,
                    attempt INTEGER NOT NULL DEFAULT 0,
                    claimed_by VARCHAR(100) NULL,
                    claim_expires_at {ts_nullable},
                    last_heartbeat_at {ts_nullable},
                    source_version BIGINT NULL,
                    delete_epoch BIGINT NULL,
                    expected_current_version BIGINT NULL,
                    publication_ref VARCHAR(128) NULL,
                    no_op BOOLEAN NOT NULL DEFAULT {bool_false},
                    result TEXT NULL,
                    error_message TEXT NULL,
                    started_at {ts_nullable},
                    finished_at {ts_nullable},
                    created_at {ts_def},
                    updated_at {ts_def},
                    CONSTRAINT {TARGETS_UQ_NAME} UNIQUE (job_id, doc_id),
                    {check_lines}
                )
                """
            )
        )
        print(f"✓ created table {TARGETS_TABLE}")
    else:
        print(f"✓ table {TARGETS_TABLE} already exists")

    conn.execute(
        text(f"CREATE INDEX IF NOT EXISTS {TARGETS_STATE_INDEX} ON {TARGETS_TABLE} (job_id, state)")
    )
    print(f"✓ ensured index {TARGETS_STATE_INDEX} on {TARGETS_TABLE}")


def _run_rollback(conn, dialect: str) -> None:
    conn.execute(text(f"DROP INDEX IF EXISTS {TARGETS_STATE_INDEX}"))
    conn.execute(text(f"DROP TABLE IF EXISTS {TARGETS_TABLE}"))
    print(f"✓ dropped table {TARGETS_TABLE} and index {TARGETS_STATE_INDEX} (if present)")

    if not _table_exists(conn, dialect, JOBS_TABLE):
        print(f"✓ table {JOBS_TABLE} absent; skipped column rollback")
        return

    cols = _columns(conn, dialect, JOBS_TABLE)
    if dialect == "postgresql":
        for cname, _ in PG_JOB_CHECK_CONSTRAINTS:
            if _pg_constraint_exists(conn, JOBS_TABLE, cname):
                conn.execute(text(f"ALTER TABLE {JOBS_TABLE} DROP CONSTRAINT IF EXISTS {cname}"))
                print(f"✓ dropped constraint {cname}")

    for col_name in ("cancel_requested", "version", "run_round", "claim_epoch"):
        if col_name in cols:
            conn.execute(text(f"ALTER TABLE {JOBS_TABLE} DROP COLUMN {col_name}"))
            print(f"✓ dropped column {JOBS_TABLE}.{col_name}")
        else:
            print(f"✓ {JOBS_TABLE}.{col_name} already absent")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
            return
        if action == "rollback":
            _run_rollback(conn, dialect)
            return
        raise ValueError(f"unsupported action: {action}")


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    parser = argparse.ArgumentParser(
        description="Create or rollback admin_jobs fencing columns and admin_job_targets table"
    )
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--database-url", default="")
    args = parser.parse_args()

    explicit_url = str(args.database_url or "").strip()
    target_url = explicit_url or ADMIN_DATABASE_URL
    target_engine = (
        create_engine(explicit_url, pool_pre_ping=True, future=True) if explicit_url else default_engine
    )
    try:
        print(f"数据库 URL: {_safe_db_url(target_url)}")
        dialect = _dialect_name(target_engine)
        _print_plan(args.action, dialect)
        if args.dry_run:
            print("DRY_RUN_ONLY")
            return 0
        _run(target_engine, args.action)
        print(f"MIGRATE_JOB_FENCING_EPOCH_{args.action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
