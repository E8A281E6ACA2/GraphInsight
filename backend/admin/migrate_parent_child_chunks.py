"""
Dual-dialect reversible migration for chunk_revisions parent/child columns & admin_web_search_providers (GI-WO-120.03).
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


CHUNK_REVISIONS_TABLE = "chunk_revisions"
IDX_CHUNK_REV_PARENT = "idx_chunk_rev_parent"
CHK_CHUNK_LEVEL = "chk_chunk_revisions_level"

WEB_SEARCH_TABLE = "admin_web_search_providers"
UQ_WEB_SEARCH_UID = "uq_admin_web_search_providers_uid"
IX_WEB_SEARCH_TYPE_ENABLED = "ix_web_search_type_enabled"
UQ_WEB_SEARCH_DEFAULT = "uq_web_search_single_default"

WEB_SEARCH_CHECKS = (
    (
        "ck_web_search_provider_type",
        "provider_type IN ('duckduckgo', 'searxng', 'tavily', 'bing')",
    ),
    (
        "ck_web_search_test_status",
        "last_test_status IS NULL OR last_test_status IN ('success', 'failed', 'timeout', 'unreachable')",
    ),
    (
        "ck_web_search_latency_nonneg",
        "last_test_latency_ms IS NULL OR last_test_latency_ms >= 0",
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


def _column_exists(conn, dialect: str, table_name: str, column_name: str) -> bool:
    if dialect == "postgresql":
        row = conn.execute(
            text(
                """
                SELECT 1
                FROM information_schema.columns
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = :table_name
                  AND column_name = :column_name
                LIMIT 1
                """
            ),
            {"table_name": table_name, "column_name": column_name},
        ).scalar()
        return bool(row)
    rows = conn.execute(text(f"PRAGMA table_info({table_name})")).fetchall()
    return any(str(row[1]).lower() == column_name.lower() for row in rows)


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


def _ensure_chunk_revision_columns(conn, dialect: str) -> None:
    if not _table_exists(conn, dialect, CHUNK_REVISIONS_TABLE):
        return
    if not _column_exists(conn, dialect, CHUNK_REVISIONS_TABLE, "parent_chunk_id"):
        conn.execute(
            text(f"ALTER TABLE {CHUNK_REVISIONS_TABLE} ADD COLUMN parent_chunk_id VARCHAR(255) NULL")
        )
    if not _column_exists(conn, dialect, CHUNK_REVISIONS_TABLE, "chunk_level"):
        if dialect == "postgresql":
            conn.execute(
                text(
                    f"ALTER TABLE {CHUNK_REVISIONS_TABLE} ADD COLUMN chunk_level VARCHAR(16) NOT NULL DEFAULT 'flat'"
                )
            )
        else:
            conn.execute(
                text(
                    f"ALTER TABLE {CHUNK_REVISIONS_TABLE} ADD COLUMN chunk_level VARCHAR(16) NOT NULL DEFAULT 'flat' "
                    "CHECK (chunk_level IN ('flat', 'parent', 'child'))"
                )
            )
    if dialect == "postgresql" and not _pg_constraint_exists(conn, CHUNK_REVISIONS_TABLE, CHK_CHUNK_LEVEL):
        conn.execute(
            text(
                f"ALTER TABLE {CHUNK_REVISIONS_TABLE} ADD CONSTRAINT {CHK_CHUNK_LEVEL} "
                "CHECK (chunk_level IN ('flat', 'parent', 'child'))"
            )
        )
    if not _column_exists(conn, dialect, CHUNK_REVISIONS_TABLE, "generated_questions_json"):
        conn.execute(
            text(
                f"ALTER TABLE {CHUNK_REVISIONS_TABLE} ADD COLUMN generated_questions_json TEXT NOT NULL DEFAULT '[]'"
            )
        )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {IDX_CHUNK_REV_PARENT} "
            f"ON {CHUNK_REVISIONS_TABLE} (kb_id, doc_id, parent_chunk_id)"
        )
    )


def _ensure_web_search_pg_constraints(conn) -> None:
    if not _pg_constraint_exists(conn, WEB_SEARCH_TABLE, UQ_WEB_SEARCH_UID):
        conn.execute(
            text(f"ALTER TABLE {WEB_SEARCH_TABLE} ADD CONSTRAINT {UQ_WEB_SEARCH_UID} UNIQUE (provider_uid)")
        )
    for cname, expr in WEB_SEARCH_CHECKS:
        if not _pg_constraint_exists(conn, WEB_SEARCH_TABLE, cname):
            conn.execute(
                text(f"ALTER TABLE {WEB_SEARCH_TABLE} ADD CONSTRAINT {cname} CHECK ({expr})")
            )


def _ensure_web_search_indexes(conn, dialect: str) -> None:
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {IX_WEB_SEARCH_TYPE_ENABLED} "
            f"ON {WEB_SEARCH_TABLE} (provider_type, is_enabled)"
        )
    )
    where_clause = "is_default IS TRUE" if dialect == "postgresql" else "is_default = 1"
    conn.execute(
        text(
            f"CREATE UNIQUE INDEX IF NOT EXISTS {UQ_WEB_SEARCH_DEFAULT} "
            f"ON {WEB_SEARCH_TABLE} (is_default) WHERE {where_clause}"
        )
    )


def _print_plan(action: str, dialect: str) -> None:
    if action == "migrate":
        print(
            f"plan[migrate:{dialect}]: add parent_chunk_id/chunk_level/generated_questions_json to "
            f"{CHUNK_REVISIONS_TABLE} (if present) + ensure {WEB_SEARCH_TABLE}"
        )
    else:
        print(
            f"plan[rollback:{dialect}]: drop {IDX_CHUNK_REV_PARENT} & 3 additive columns from "
            f"{CHUNK_REVISIONS_TABLE} (if present) + drop {WEB_SEARCH_TABLE}"
        )


def _run_migrate(conn, dialect: str) -> None:
    _ensure_chunk_revision_columns(conn, dialect)

    if dialect == "postgresql":
        id_ddl = "id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY"
        ts_nullable = "TIMESTAMPTZ NULL"
        ts_def = "TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP"
        bool_false = "FALSE"
        bool_true = "TRUE"
    else:
        id_ddl = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        ts_nullable = "DATETIME NULL"
        ts_def = "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"
        bool_false = "0"
        bool_true = "1"

    if not _table_exists(conn, dialect, WEB_SEARCH_TABLE):
        checks_sql = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in WEB_SEARCH_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {WEB_SEARCH_TABLE} (
                    {id_ddl},
                    provider_uid VARCHAR(64) NOT NULL,
                    name VARCHAR(128) NOT NULL,
                    provider_type VARCHAR(32) NOT NULL,
                    base_url VARCHAR(512) NOT NULL DEFAULT '',
                    api_key_encrypted TEXT NOT NULL DEFAULT '',
                    api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
                    is_default BOOLEAN NOT NULL DEFAULT {bool_false},
                    is_enabled BOOLEAN NOT NULL DEFAULT {bool_true},
                    extra_config_json TEXT NOT NULL DEFAULT '{{}}',
                    last_test_status VARCHAR(32) NULL,
                    last_test_latency_ms INTEGER NULL,
                    last_tested_at {ts_nullable},
                    created_by INTEGER NULL,
                    updated_by INTEGER NULL,
                    created_at {ts_def},
                    updated_at {ts_def},
                    CONSTRAINT {UQ_WEB_SEARCH_UID} UNIQUE (provider_uid),
                    {checks_sql}
                )
                """
            )
        )
        print(f"created table {WEB_SEARCH_TABLE} ({dialect})")
    elif dialect == "postgresql":
        _ensure_web_search_pg_constraints(conn)

    _ensure_web_search_indexes(conn, dialect)


def _run_rollback(conn, dialect: str) -> None:
    # ADV-16A-01: Drop index BEFORE dropping indexed column (required by SQLite)
    conn.execute(text(f"DROP INDEX IF EXISTS {IDX_CHUNK_REV_PARENT}"))
    if _table_exists(conn, dialect, CHUNK_REVISIONS_TABLE):
        if dialect == "postgresql" and _pg_constraint_exists(conn, CHUNK_REVISIONS_TABLE, CHK_CHUNK_LEVEL):
            conn.execute(text(f"ALTER TABLE {CHUNK_REVISIONS_TABLE} DROP CONSTRAINT IF EXISTS {CHK_CHUNK_LEVEL}"))
        for col in ("generated_questions_json", "chunk_level", "parent_chunk_id"):
            if _column_exists(conn, dialect, CHUNK_REVISIONS_TABLE, col):
                conn.execute(text(f"ALTER TABLE {CHUNK_REVISIONS_TABLE} DROP COLUMN {col}"))

    conn.execute(text(f"DROP INDEX IF EXISTS {UQ_WEB_SEARCH_DEFAULT}"))
    conn.execute(text(f"DROP INDEX IF EXISTS {IX_WEB_SEARCH_TYPE_ENABLED}"))
    conn.execute(text(f"DROP TABLE IF EXISTS {WEB_SEARCH_TABLE}"))
    print(f"rolled back {CHUNK_REVISIONS_TABLE} additive columns & {WEB_SEARCH_TABLE}")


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
        description="Migrate or rollback GI-WO-120.03 parent-child chunk columns & admin_web_search_providers"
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
        print(f"MIGRATE_PARENT_CHILD_CHUNKS_{action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
