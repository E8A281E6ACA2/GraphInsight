"""
Dual-dialect reversible migration for audit_event_ledger & audit_event_consumptions (GI-WO-070.02).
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


LEDGER_TABLE = "audit_event_ledger"
CONSUMPTION_TABLE = "audit_event_consumptions"

LEDGER_UQ_EVENT = "uq_audit_event_ledger_event_id"
LEDGER_IX_TRACE = "ix_audit_event_ledger_trace_occurred"
LEDGER_IX_ACTION = "ix_audit_event_ledger_action_outcome"
LEDGER_IX_SCOPE = "ix_audit_event_ledger_scope_occurred"
LEDGER_IX_ACTOR = "ix_audit_event_ledger_actor_occurred"

CONSUMPTION_UQ_KEY = "uq_audit_event_consumptions_consumer_event"
CONSUMPTION_IX_EVENT = "ix_audit_event_consumptions_event_id"

LEDGER_CHECKS = (
    (
        "ck_audit_event_ledger_outcome",
        "outcome IN ('success', 'denied', 'denied_soft_allow', 'rejected', 'failed', 'replayed')",
    ),
    (
        "ck_audit_event_ledger_source_plane",
        "source_plane IN ('go_control', 'python_worker', 'spill_replay')",
    ),
    (
        "ck_audit_event_ledger_delivery_mode",
        "delivery_mode IN ('same_tx', 'independent_tx', 'spill_replay')",
    ),
    (
        "ck_audit_event_ledger_scope_type",
        "scope_type IN ('global', 'tenant', 'project', 'kb', 'system')",
    ),
)

CONSUMPTION_CHECKS = (
    ("ck_audit_event_consumptions_outcome", "outcome IN ('applied', 'skipped')"),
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
            print(f"ensured constraint {cname} on {table_name}")


def _print_plan(action: str, dialect: str) -> None:
    print("-" * 60)
    print(f"migration action={action} dialect={dialect}")
    if action == "migrate":
        print(f"- ensure table {LEDGER_TABLE} + unique {LEDGER_UQ_EVENT} + indexes")
        print(f"- ensure table {CONSUMPTION_TABLE} + unique {CONSUMPTION_UQ_KEY} + index {CONSUMPTION_IX_EVENT}")
        return
    print(f"- drop tables {CONSUMPTION_TABLE} -> {LEDGER_TABLE} if present")


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        id_ddl = "id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY"
        ts_def = "TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP"
    else:
        id_ddl = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        ts_def = "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"

    if not _table_exists(conn, dialect, LEDGER_TABLE):
        ledger_checks = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in LEDGER_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {LEDGER_TABLE} (
                    {id_ddl},
                    event_id VARCHAR(128) NOT NULL,
                    trace_id VARCHAR(100) NULL,
                    actor_id INTEGER NULL,
                    actor_subject VARCHAR(255) NULL,
                    actor_auth_version BIGINT NULL,
                    scope_type VARCHAR(32) NOT NULL DEFAULT 'global',
                    tenant_id VARCHAR(100) NULL,
                    project_id VARCHAR(100) NULL,
                    kb_id VARCHAR(100) NULL,
                    action VARCHAR(100) NOT NULL,
                    resource VARCHAR(100) NOT NULL,
                    resource_id VARCHAR(128) NULL,
                    outcome VARCHAR(32) NOT NULL,
                    error_code VARCHAR(64) NULL,
                    source_plane VARCHAR(32) NOT NULL DEFAULT 'go_control',
                    delivery_mode VARCHAR(32) NOT NULL DEFAULT 'same_tx',
                    details_json TEXT NOT NULL DEFAULT '{{}}',
                    occurred_at {ts_def},
                    persisted_at {ts_def},
                    CONSTRAINT {LEDGER_UQ_EVENT} UNIQUE (event_id),
                    {ledger_checks}
                )
                """
            )
        )
        print(f"created table {LEDGER_TABLE} ({dialect})")
    elif dialect == "postgresql":
        _ensure_pg_checks(conn, LEDGER_TABLE, LEDGER_CHECKS)

    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {LEDGER_IX_TRACE} ON {LEDGER_TABLE} (trace_id, occurred_at)"
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {LEDGER_IX_ACTION} ON {LEDGER_TABLE} (action, outcome, occurred_at)"
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {LEDGER_IX_SCOPE} ON {LEDGER_TABLE} (kb_id, resource, occurred_at)"
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {LEDGER_IX_ACTOR} ON {LEDGER_TABLE} (actor_id, occurred_at)"
        )
    )

    if not _table_exists(conn, dialect, CONSUMPTION_TABLE):
        cons_checks = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in CONSUMPTION_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {CONSUMPTION_TABLE} (
                    {id_ddl},
                    consumer_id VARCHAR(128) NOT NULL,
                    event_id VARCHAR(128) NOT NULL,
                    outcome VARCHAR(32) NOT NULL DEFAULT 'applied',
                    effect_hash VARCHAR(64) NULL,
                    consumed_at {ts_def},
                    CONSTRAINT {CONSUMPTION_UQ_KEY} UNIQUE (consumer_id, event_id),
                    {cons_checks}
                )
                """
            )
        )
        print(f"created table {CONSUMPTION_TABLE} ({dialect})")
    elif dialect == "postgresql":
        _ensure_pg_checks(conn, CONSUMPTION_TABLE, CONSUMPTION_CHECKS)

    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {CONSUMPTION_IX_EVENT} ON {CONSUMPTION_TABLE} (event_id)"
        )
    )


def _run_rollback(conn, dialect: str) -> None:
    _ = dialect
    for idx_name in (
        CONSUMPTION_IX_EVENT,
        LEDGER_IX_ACTOR,
        LEDGER_IX_SCOPE,
        LEDGER_IX_ACTION,
        LEDGER_IX_TRACE,
    ):
        conn.execute(text(f"DROP INDEX IF EXISTS {idx_name}"))
    for table_name in (CONSUMPTION_TABLE, LEDGER_TABLE):
        conn.execute(text(f"DROP TABLE IF EXISTS {table_name}"))
        print(f"dropped table {table_name} (if present)")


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
        description="Create or rollback GI-WO-070.02 audit_event_ledger & audit_event_consumptions tables"
    )
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--rollback", action="store_true", help="Alias for --action rollback")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--database-url", default="")
    args = parser.parse_args()

    action = "rollback" if args.rollback else args.action
    explicit_url = str(args.database_url or "").strip()
    target_url = explicit_url or ADMIN_DATABASE_URL
    target_engine = (
        create_engine(explicit_url, pool_pre_ping=True, future=True) if explicit_url else default_engine
    )
    try:
        print(f"database url: {_safe_db_url(target_url)}")
        dialect = _dialect_name(target_engine)
        _print_plan(action, dialect)
        if args.dry_run:
            print("DRY_RUN_ONLY")
            return 0
        _run(target_engine, action)
        print(f"MIGRATE_AUDIT_EVENT_LEDGER_{action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
