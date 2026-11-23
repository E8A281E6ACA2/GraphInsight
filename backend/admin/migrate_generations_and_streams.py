"""
数据库迁移脚本：创建/回滚持久化 DocQA 生成与流事件重放表：
docqa_generations, docqa_stream_events（GI-WO-060.01 .. GI-WO-060.05）。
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


GEN_TABLE = "docqa_generations"
EVENT_TABLE = "docqa_stream_events"
USERS_TABLE = "admin_users"

GEN_UQ_STREAM = "uq_docqa_gen_stream_id"
GEN_UQ_IDEM_IDX = "uq_docqa_gen_scope_idem"
GEN_STATE_LEASE_IDX = "ix_docqa_gen_state_lease"

EVENT_UQ_STREAM_SEQ = "uq_docqa_stream_events_stream_seq"
EVENT_UQ_TERMINAL_IDX = "uq_docqa_stream_events_terminal"
EVENT_GEN_SEQ_IDX = "ix_docqa_stream_events_gen_seq"

GEN_CHECKS = (
    ("chk_docqa_gen_attempt_positive", "attempt >= 1"),
    ("chk_docqa_gen_auth_version_positive", "auth_version >= 1"),
    ("chk_docqa_gen_state", "state IN ('accepted','running','completed','failed','cancelled')"),
    ("chk_docqa_gen_epoch_non_negative", "generation_epoch >= 0"),
    ("chk_docqa_gen_min_seq_positive", "min_available_seq >= 1"),
)

EVENT_CHECKS = (
    ("chk_docqa_stream_event_seq_positive", "seq >= 1"),
    ("chk_docqa_stream_event_kind", "kind IN ('started','text_delta','citation','completed','failed','cancelled')"),
    ("chk_docqa_stream_event_epoch_non_negative", "generation_epoch >= 0"),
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


def _ensure_pg_checks(conn, table_name: str, checks: tuple[tuple[str, str], ...]) -> None:
    for cname, expr in checks:
        if not _pg_constraint_exists(conn, table_name, cname):
            conn.execute(text(f"ALTER TABLE {table_name} ADD CONSTRAINT {cname} CHECK ({expr})"))
            print(f"✓ added constraint {cname} on {table_name}")


def _print_plan(action: str, dialect: str) -> None:
    print("-" * 60)
    print(f"计划动作: {action} ({dialect})")
    if action == "migrate":
        print(f"- ensure parent table {GEN_TABLE} + {GEN_UQ_STREAM}, {GEN_UQ_IDEM_IDX}, {GEN_STATE_LEASE_IDX}")
        print(f"- ensure child table {EVENT_TABLE} + {EVENT_UQ_STREAM_SEQ}, {EVENT_UQ_TERMINAL_IDX}, {EVENT_GEN_SEQ_IDX}")
        return
    print(f"- drop indexes {EVENT_GEN_SEQ_IDX}, {EVENT_UQ_TERMINAL_IDX}, {GEN_STATE_LEASE_IDX}, {GEN_UQ_IDEM_IDX} if present")
    print(f"- drop child-before-parent tables: {EVENT_TABLE} -> {GEN_TABLE}")


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        pk_big = "id BIGSERIAL PRIMARY KEY"
        ts_def = "TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()"
        ts_req = "TIMESTAMP WITH TIME ZONE NOT NULL"
        ts_nullable = "TIMESTAMP WITH TIME ZONE NULL"
        bool_false = "FALSE"
    else:
        pk_big = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        ts_def = "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"
        ts_req = "DATETIME NOT NULL"
        ts_nullable = "DATETIME NULL"
        bool_false = "0"

    if not _table_exists(conn, dialect, GEN_TABLE):
        user_fk = f" REFERENCES {USERS_TABLE}(id) ON DELETE CASCADE" if _table_exists(conn, dialect, USERS_TABLE) else ""
        gen_checks_ddl = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in GEN_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {GEN_TABLE} (
                    generation_id VARCHAR(128) PRIMARY KEY,
                    stream_id VARCHAR(128) NOT NULL,
                    parent_generation_id VARCHAR(128) NULL,
                    attempt INTEGER NOT NULL DEFAULT 1,
                    is_regenerate BOOLEAN NOT NULL DEFAULT {bool_false},
                    principal_id INTEGER NOT NULL{user_fk},
                    auth_version BIGINT NOT NULL,
                    tenant_id VARCHAR(100) NULL,
                    project_id VARCHAR(100) NULL,
                    kb_id VARCHAR(100) NOT NULL,
                    idempotency_key VARCHAR(128) NULL,
                    request_fingerprint VARCHAR(128) NOT NULL,
                    state VARCHAR(32) NOT NULL DEFAULT 'accepted',
                    error_code VARCHAR(64) NULL,
                    error_message TEXT NULL,
                    generation_epoch BIGINT NOT NULL DEFAULT 0,
                    claimed_by VARCHAR(128) NULL,
                    lease_expires_at {ts_nullable},
                    last_progress_at {ts_def},
                    no_progress_deadline {ts_req},
                    absolute_deadline {ts_req},
                    evidence_manifest_json TEXT NULL,
                    final_answer TEXT NULL,
                    final_citations_json TEXT NULL,
                    retention_until {ts_nullable},
                    min_available_seq INTEGER NOT NULL DEFAULT 1,
                    trace_id VARCHAR(100) NULL,
                    created_at {ts_def},
                    updated_at {ts_def},
                    finished_at {ts_nullable},
                    CONSTRAINT {GEN_UQ_STREAM} UNIQUE (stream_id),
                    {gen_checks_ddl}
                )
                """
            )
        )
        print(f"✓ created table {GEN_TABLE}")
    else:
        print(f"✓ table {GEN_TABLE} already exists")
        if dialect == "postgresql":
            _ensure_pg_checks(conn, GEN_TABLE, GEN_CHECKS)

    conn.execute(
        text(
            f"""
            CREATE UNIQUE INDEX IF NOT EXISTS {GEN_UQ_IDEM_IDX}
            ON {GEN_TABLE} (principal_id, kb_id, idempotency_key)
            WHERE idempotency_key IS NOT NULL
            """
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {GEN_STATE_LEASE_IDX} "
            f"ON {GEN_TABLE} (state, lease_expires_at, no_progress_deadline, absolute_deadline)"
        )
    )
    print(f"✓ ensured indexes {GEN_UQ_IDEM_IDX}, {GEN_STATE_LEASE_IDX} on {GEN_TABLE}")

    if not _table_exists(conn, dialect, EVENT_TABLE):
        event_checks_ddl = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in EVENT_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {EVENT_TABLE} (
                    {pk_big},
                    generation_id VARCHAR(128) NOT NULL REFERENCES {GEN_TABLE}(generation_id) ON DELETE CASCADE,
                    stream_id VARCHAR(128) NOT NULL,
                    seq INTEGER NOT NULL,
                    kind VARCHAR(32) NOT NULL,
                    payload_json TEXT NOT NULL DEFAULT '{{}}',
                    generation_epoch BIGINT NOT NULL DEFAULT 0,
                    quarantined BOOLEAN NOT NULL DEFAULT {bool_false},
                    created_at {ts_def},
                    CONSTRAINT {EVENT_UQ_STREAM_SEQ} UNIQUE (stream_id, seq),
                    {event_checks_ddl}
                )
                """
            )
        )
        print(f"✓ created table {EVENT_TABLE}")
    else:
        print(f"✓ table {EVENT_TABLE} already exists")
        if dialect == "postgresql":
            _ensure_pg_checks(conn, EVENT_TABLE, EVENT_CHECKS)

    conn.execute(
        text(
            f"""
            CREATE UNIQUE INDEX IF NOT EXISTS {EVENT_UQ_TERMINAL_IDX}
            ON {EVENT_TABLE} (stream_id)
            WHERE kind IN ('completed', 'failed', 'cancelled')
            """
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {EVENT_GEN_SEQ_IDX} "
            f"ON {EVENT_TABLE} (generation_id, quarantined, seq)"
        )
    )
    print(f"✓ ensured indexes {EVENT_UQ_TERMINAL_IDX}, {EVENT_GEN_SEQ_IDX} on {EVENT_TABLE}")


def _run_rollback(conn, dialect: str) -> None:
    _ = dialect
    for idx_name in (EVENT_GEN_SEQ_IDX, EVENT_UQ_TERMINAL_IDX, GEN_STATE_LEASE_IDX, GEN_UQ_IDEM_IDX):
        conn.execute(text(f"DROP INDEX IF EXISTS {idx_name}"))
    # Strict child-before-parent drop order
    for table_name in (EVENT_TABLE, GEN_TABLE):
        conn.execute(text(f"DROP TABLE IF EXISTS {table_name}"))
        print(f"✓ dropped table {table_name} (if present)")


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
        description="Create or rollback GI-WO-060.01..05 docqa_generations & docqa_stream_events tables"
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
        print(f"MIGRATE_GENERATIONS_AND_STREAMS_{args.action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
