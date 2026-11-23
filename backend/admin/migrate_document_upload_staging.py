"""
数据库迁移脚本：创建/回滚 document_upload_stagings 表，以及
knowledge_base_documents 的 delete_epoch 与 deleted_at 字段（GI-WO-045）。
"""
from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

from dotenv import find_dotenv, load_dotenv
from sqlalchemy import text


backend_dir = Path(__file__).parent.parent
sys.path.insert(0, str(backend_dir))

from admin.database import ADMIN_DATABASE_URL, engine  # noqa: E402

if not os.getenv("GRAPHINSIGHT_BACKEND_ENV_FILE", "").strip():
    load_dotenv(find_dotenv(), override=True)


STAGING_TABLE = "document_upload_stagings"
STAGING_STATE_INDEX = "idx_doc_upload_staging_kb_state"
STAGING_IDEM_INDEX = "uq_doc_upload_staging_kb_idem_bound"
KB_DOCS_TABLE = "knowledge_base_documents"
KB_DOCS_DELETE_EPOCH_CHECK = "chk_kb_documents_delete_epoch_nonneg"


def _safe_db_url(raw: str) -> str:
    if "@" not in raw:
        return raw
    left, right = raw.split("@", 1)
    if "://" in left and ":" in left.split("://", 1)[1]:
        prefix, account = left.split("://", 1)
        username = account.split(":", 1)[0]
        return f"{prefix}://{username}:****@{right}"
    return raw


def _dialect_name() -> str:
    dialect = engine.dialect.name
    if dialect not in {"postgresql", "sqlite"}:
        raise RuntimeError(f"unsupported dialect: {dialect}")
    return dialect


def _table_exists(conn, table_name: str) -> bool:
    dialect = _dialect_name()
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
        text(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = :table_name LIMIT 1"
        ),
        {"table_name": table_name},
    ).scalar()
    return bool(row)


def _columns(conn, table_name: str) -> set[str]:
    dialect = _dialect_name()
    if not _table_exists(conn, table_name):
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
        print(f"- ensure table {STAGING_TABLE}")
        print(f"- ensure index {STAGING_STATE_INDEX} on {STAGING_TABLE}(kb_id, state)")
        print(
            f"- ensure partial unique index {STAGING_IDEM_INDEX} "
            f"on {STAGING_TABLE}(kb_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND state = 'bound'"
        )
        print(f"- if {KB_DOCS_TABLE} exists: ensure delete_epoch BIGINT NOT NULL DEFAULT 0 (CHECK >= 0)")
        print(f"- if {KB_DOCS_TABLE} exists: ensure deleted_at TIMESTAMP/DATETIME NULL")
        return
    print(f"- drop index {STAGING_IDEM_INDEX} and {STAGING_STATE_INDEX} if present")
    print(f"- drop table {STAGING_TABLE} if present")
    if dialect == "postgresql":
        print(f"- drop constraint {KB_DOCS_DELETE_EPOCH_CHECK} on {KB_DOCS_TABLE} if present")
    print(f"- drop columns deleted_at, delete_epoch on {KB_DOCS_TABLE} if present")


def _run_migrate(conn, dialect: str) -> None:
    has_admin_users = _table_exists(conn, "admin_users")
    principal_fk = " REFERENCES admin_users(id) ON DELETE SET NULL" if has_admin_users else ""
    if dialect == "postgresql":
        pk_def = "id SERIAL PRIMARY KEY"
        ts_def = "TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()"
        deleted_at_type = "TIMESTAMP WITH TIME ZONE NULL"
    else:
        pk_def = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        ts_def = "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"
        deleted_at_type = "DATETIME NULL"

    if not _table_exists(conn, STAGING_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {STAGING_TABLE} (
                    {pk_def},
                    staging_id VARCHAR(64) NOT NULL UNIQUE,
                    kb_id VARCHAR(100) NOT NULL,
                    tenant_id VARCHAR(100) NOT NULL,
                    project_id VARCHAR(100) NOT NULL,
                    principal_id INTEGER NULL{principal_fk},
                    idempotency_key VARCHAR(128) NULL,
                    request_fingerprint VARCHAR(64) NOT NULL,
                    original_name VARCHAR(255) NOT NULL,
                    staged_rel_path VARCHAR(500) NOT NULL,
                    size BIGINT NOT NULL DEFAULT 0,
                    sha256 VARCHAR(64) NOT NULL,
                    state VARCHAR(20) NOT NULL DEFAULT 'staged',
                    state_epoch BIGINT NOT NULL DEFAULT 1,
                    bound_doc_id VARCHAR(64) NULL,
                    cleaner_owner VARCHAR(100) NULL,
                    created_at {ts_def},
                    updated_at {ts_def},
                    CONSTRAINT chk_doc_upload_staging_state CHECK (state IN ('staged', 'bound', 'abandoned', 'collectible', 'collected')),
                    CONSTRAINT chk_doc_upload_staging_state_epoch CHECK (state_epoch >= 1)
                )
                """
            )
        )
        print(f"✓ created table {STAGING_TABLE}")
    else:
        print(f"✓ table {STAGING_TABLE} already exists")

    conn.execute(
        text(f"CREATE INDEX IF NOT EXISTS {STAGING_STATE_INDEX} ON {STAGING_TABLE} (kb_id, state)")
    )
    conn.execute(
        text(
            f"CREATE UNIQUE INDEX IF NOT EXISTS {STAGING_IDEM_INDEX} "
            f"ON {STAGING_TABLE} (kb_id, idempotency_key) "
            "WHERE idempotency_key IS NOT NULL AND state = 'bound'"
        )
    )
    print(f"✓ ensured indexes on {STAGING_TABLE}")

    if not _table_exists(conn, KB_DOCS_TABLE):
        print(f"✓ table {KB_DOCS_TABLE} absent; skipped additive document columns")
        return

    cols = _columns(conn, KB_DOCS_TABLE)
    if "delete_epoch" not in cols:
        if dialect == "postgresql":
            conn.execute(
                text(f"ALTER TABLE {KB_DOCS_TABLE} ADD COLUMN delete_epoch BIGINT NOT NULL DEFAULT 0")
            )
        else:
            conn.execute(
                text(
                    f"ALTER TABLE {KB_DOCS_TABLE} "
                    "ADD COLUMN delete_epoch BIGINT NOT NULL DEFAULT 0 CHECK (delete_epoch >= 0)"
                )
            )
        print(f"✓ added column {KB_DOCS_TABLE}.delete_epoch")
    else:
        print(f"✓ {KB_DOCS_TABLE}.delete_epoch already exists")

    if "deleted_at" not in cols:
        conn.execute(
            text(f"ALTER TABLE {KB_DOCS_TABLE} ADD COLUMN deleted_at {deleted_at_type}")
        )
        print(f"✓ added column {KB_DOCS_TABLE}.deleted_at")
    else:
        print(f"✓ {KB_DOCS_TABLE}.deleted_at already exists")

    conn.execute(
        text(
            f"UPDATE {KB_DOCS_TABLE} SET delete_epoch = 0 "
            "WHERE delete_epoch IS NULL OR delete_epoch < 0"
        )
    )
    if dialect == "postgresql":
        if not _pg_constraint_exists(conn, KB_DOCS_TABLE, KB_DOCS_DELETE_EPOCH_CHECK):
            conn.execute(
                text(
                    f"ALTER TABLE {KB_DOCS_TABLE} "
                    f"ADD CONSTRAINT {KB_DOCS_DELETE_EPOCH_CHECK} CHECK (delete_epoch >= 0)"
                )
            )
            print(f"✓ added constraint {KB_DOCS_DELETE_EPOCH_CHECK}")
        else:
            print(f"✓ constraint {KB_DOCS_DELETE_EPOCH_CHECK} already exists")


def _run_rollback(conn, dialect: str) -> None:
    conn.execute(text(f"DROP INDEX IF EXISTS {STAGING_IDEM_INDEX}"))
    conn.execute(text(f"DROP INDEX IF EXISTS {STAGING_STATE_INDEX}"))
    conn.execute(text(f"DROP TABLE IF EXISTS {STAGING_TABLE}"))
    print(f"✓ dropped table {STAGING_TABLE} and staging indexes (if present)")

    if not _table_exists(conn, KB_DOCS_TABLE):
        print(f"✓ table {KB_DOCS_TABLE} absent; skipped column rollback")
        return

    cols = _columns(conn, KB_DOCS_TABLE)
    if dialect == "postgresql" and _pg_constraint_exists(conn, KB_DOCS_TABLE, KB_DOCS_DELETE_EPOCH_CHECK):
        conn.execute(
            text(f"ALTER TABLE {KB_DOCS_TABLE} DROP CONSTRAINT IF EXISTS {KB_DOCS_DELETE_EPOCH_CHECK}")
        )
        print(f"✓ dropped constraint {KB_DOCS_DELETE_EPOCH_CHECK}")

    if "deleted_at" in cols:
        conn.execute(text(f"ALTER TABLE {KB_DOCS_TABLE} DROP COLUMN deleted_at"))
        print(f"✓ dropped column {KB_DOCS_TABLE}.deleted_at")
    else:
        print(f"✓ {KB_DOCS_TABLE}.deleted_at already absent")

    if "delete_epoch" in cols:
        conn.execute(text(f"ALTER TABLE {KB_DOCS_TABLE} DROP COLUMN delete_epoch"))
        print(f"✓ dropped column {KB_DOCS_TABLE}.delete_epoch")
    else:
        print(f"✓ {KB_DOCS_TABLE}.delete_epoch already absent")


def _run(action: str) -> None:
    dialect = _dialect_name()
    with engine.begin() as conn:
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
        description="Create or rollback document_upload_stagings and knowledge_base_documents tombstone columns"
    )
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    print(f"数据库 URL: {_safe_db_url(ADMIN_DATABASE_URL)}")
    dialect = _dialect_name()
    _print_plan(args.action, dialect)
    if args.dry_run:
        print("DRY_RUN_ONLY")
        return 0

    _run(args.action)
    print(f"MIGRATE_DOCUMENT_UPLOAD_STAGING_{args.action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
