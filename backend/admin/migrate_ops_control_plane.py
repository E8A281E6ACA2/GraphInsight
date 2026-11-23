"""
Dual-dialect reversible migration for ops_protocol_state (GI-WO-090.01).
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


OPS_PROTOCOL_TABLE = "ops_protocol_state"
OPS_UQ_STATE_KEY = "uq_ops_protocol_state_key"

OPS_CHECKS = (
    ("ck_ops_protocol_state_protocol_version", "protocol_version >= 1"),
    ("ck_ops_protocol_state_min_reader_version", "min_reader_version >= 1"),
    (
        "ck_ops_protocol_state_switchover_state",
        "switchover_state IN ('active', 'migrating', 'write_frozen', 'reconciling', 'rolled_back', 'aborted')",
    ),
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
    if action == "migrate":
        print(f"plan[migrate:{dialect}]: ensure {OPS_PROTOCOL_TABLE}, constraints, and idempotent 'default' seed")
    else:
        print(f"plan[rollback:{dialect}]: drop table {OPS_PROTOCOL_TABLE} if exists")


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        id_ddl = "id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY"
        ts_def = "TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP"
    else:
        id_ddl = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        ts_def = "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"

    if not _table_exists(conn, dialect, OPS_PROTOCOL_TABLE):
        checks_sql = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in OPS_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {OPS_PROTOCOL_TABLE} (
                    {id_ddl},
                    state_key VARCHAR(64) NOT NULL DEFAULT 'default',
                    protocol_version INTEGER NOT NULL DEFAULT 1,
                    schema_version VARCHAR(64) NOT NULL DEFAULT 'stage12_ops_v1',
                    switchover_state VARCHAR(32) NOT NULL DEFAULT 'active',
                    write_freeze BOOLEAN NOT NULL DEFAULT FALSE,
                    min_reader_version INTEGER NOT NULL DEFAULT 1,
                    frozen_pre_digest VARCHAR(64) NULL,
                    frozen_post_digest VARCHAR(64) NULL,
                    last_error_code VARCHAR(64) NULL,
                    updated_by INTEGER NULL,
                    updated_at {ts_def},
                    CONSTRAINT {OPS_UQ_STATE_KEY} UNIQUE (state_key),
                    {checks_sql}
                )
                """
            )
        )
        print(f"created table {OPS_PROTOCOL_TABLE} ({dialect})")
    elif dialect == "postgresql":
        _ensure_pg_checks(conn, OPS_PROTOCOL_TABLE, OPS_CHECKS)

    conn.execute(
        text(
            f"""
            INSERT INTO {OPS_PROTOCOL_TABLE} (
                state_key, protocol_version, schema_version, switchover_state, write_freeze, min_reader_version
            ) VALUES (
                'default', 1, 'stage12_ops_v1', 'active', FALSE, 1
            )
            ON CONFLICT (state_key) DO NOTHING
            """
        )
    )


def _run_rollback(conn, dialect: str) -> None:
    _ = dialect
    conn.execute(text(f"DROP TABLE IF EXISTS {OPS_PROTOCOL_TABLE}"))
    print(f"dropped table {OPS_PROTOCOL_TABLE} (if present)")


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
        description="Create or rollback GI-WO-090.01 ops_protocol_state table"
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
        print(f"MIGRATE_OPS_CONTROL_PLANE_{action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
