"""
数据库迁移脚本：创建/回滚版本化发布与多腿 GC 状态表：
document_publications, publication_manifests, publication_reader_pins, publication_gc_ledger
（GI-WO-050.03 .. GI-WO-050.07）。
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


DOC_PUB_TABLE = "document_publications"
MANIFEST_TABLE = "publication_manifests"
PIN_TABLE = "publication_reader_pins"
GC_LEDGER_TABLE = "publication_gc_ledger"
JOBS_TABLE = "admin_jobs"

DOC_PUB_UQ_NAME = "uq_doc_pub_kb_doc"
MANIFEST_UQ_GEN_NAME = "uq_pub_manifest_kb_doc_gen"
MANIFEST_UQ_IDEM_INDEX = "uq_pub_manifest_kb_doc_idem"
MANIFEST_STATE_INDEX = "ix_pub_manifest_kb_doc_state"
PIN_ACTIVE_INDEX = "ix_pub_pin_manifest_active"
GC_LEDGER_UQ_NAME = "uq_pub_gc_ledger_manifest_leg"

DOC_PUB_CHECKS = (
    ("chk_doc_pub_current_generation_positive", "current_generation >= 1"),
    ("chk_doc_pub_current_delete_epoch_non_negative", "current_delete_epoch >= 0"),
    ("chk_doc_pub_version_positive", "version >= 1"),
)

MANIFEST_CHECKS = (
    ("chk_pub_manifest_generation_positive", "generation >= 1"),
    ("chk_pub_manifest_claim_epoch_non_negative", "target_claim_epoch >= 0"),
    ("chk_pub_manifest_delete_epoch_non_negative", "delete_epoch >= 0"),
    ("chk_pub_manifest_expected_gen_non_negative", "expected_current_generation >= 0"),
    ("chk_pub_manifest_graph_status", "graph_status IN ('pending','ready','failed')"),
    ("chk_pub_manifest_vector_status", "vector_status IN ('pending','ready','failed','skipped','unavailable')"),
    ("chk_pub_manifest_state", "state IN ('staging','ready','published','retired','failed','cleaning','purged')"),
    ("chk_pub_manifest_cleaning_epoch_non_negative", "cleaning_epoch >= 0"),
)

PIN_CHECKS = (
    ("chk_pub_pin_generation_positive", "generation >= 1"),
)

GC_LEDGER_CHECKS = (
    ("chk_pub_gc_ledger_leg", "leg IN ('file','graph','vector')"),
    ("chk_pub_gc_ledger_status", "status IN ('pending','done','failed','skipped')"),
    ("chk_pub_gc_ledger_attempts_non_negative", "attempts >= 0"),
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
        print(f"- ensure parent table {MANIFEST_TABLE} + unique/partial indexes")
        print(f"- ensure table {DOC_PUB_TABLE} + {DOC_PUB_UQ_NAME}")
        print(f"- ensure child table {PIN_TABLE} + {PIN_ACTIVE_INDEX}")
        print(f"- ensure child table {GC_LEDGER_TABLE} + {GC_LEDGER_UQ_NAME}")
        return
    print(f"- drop indexes {PIN_ACTIVE_INDEX}, {MANIFEST_STATE_INDEX}, {MANIFEST_UQ_IDEM_INDEX} if present")
    print(f"- drop child tables in strict order: {GC_LEDGER_TABLE} -> {PIN_TABLE} -> {DOC_PUB_TABLE} -> {MANIFEST_TABLE}")


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        pk_big = "id BIGSERIAL PRIMARY KEY"
        ts_def = "TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()"
        ts_nullable = "TIMESTAMP WITH TIME ZONE NULL"
        bool_true = "TRUE"
        bool_false = "FALSE"
    else:
        pk_big = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        ts_def = "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"
        ts_nullable = "DATETIME NULL"
        bool_true = "1"
        bool_false = "0"

    if not _table_exists(conn, dialect, MANIFEST_TABLE):
        job_fk = f" REFERENCES {JOBS_TABLE}(id) ON DELETE SET NULL" if _table_exists(conn, dialect, JOBS_TABLE) else ""
        manifest_checks_ddl = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in MANIFEST_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {MANIFEST_TABLE} (
                    manifest_id VARCHAR(128) PRIMARY KEY,
                    kb_id VARCHAR(100) NOT NULL,
                    doc_id VARCHAR(64) NOT NULL,
                    generation BIGINT NOT NULL,
                    job_id INTEGER NULL{job_fk},
                    target_claim_epoch BIGINT NOT NULL DEFAULT 0,
                    worker_id VARCHAR(100) NULL,
                    staging_id VARCHAR(64) NULL,
                    source_version BIGINT NULL,
                    delete_epoch BIGINT NOT NULL DEFAULT 0,
                    expected_current_generation BIGINT NOT NULL DEFAULT 0,
                    chunk_revision_set_json TEXT NOT NULL DEFAULT '{{}}',
                    revision_digest VARCHAR(64) NOT NULL,
                    config_version VARCHAR(128) NULL,
                    graph_namespace VARCHAR(128) NOT NULL,
                    vector_namespace VARCHAR(128) NULL,
                    file_key VARCHAR(255) NOT NULL,
                    graph_required BOOLEAN NOT NULL DEFAULT {bool_true},
                    vector_required BOOLEAN NOT NULL DEFAULT {bool_false},
                    graph_status VARCHAR(32) NOT NULL DEFAULT 'pending',
                    vector_status VARCHAR(32) NOT NULL DEFAULT 'pending',
                    readability_receipt_json TEXT NULL,
                    state VARCHAR(32) NOT NULL DEFAULT 'staging',
                    idempotency_key VARCHAR(128) NULL,
                    legal_hold BOOLEAN NOT NULL DEFAULT {bool_false},
                    history_hold BOOLEAN NOT NULL DEFAULT {bool_false},
                    retention_until {ts_nullable},
                    retired_at {ts_nullable},
                    cleaning_claimed_by VARCHAR(100) NULL,
                    cleaning_epoch BIGINT NOT NULL DEFAULT 0,
                    full_purged BOOLEAN NOT NULL DEFAULT {bool_false},
                    gc_legs_json TEXT NULL,
                    created_at {ts_def},
                    updated_at {ts_def},
                    CONSTRAINT {MANIFEST_UQ_GEN_NAME} UNIQUE (kb_id, doc_id, generation),
                    {manifest_checks_ddl}
                )
                """
            )
        )
        print(f"✓ created table {MANIFEST_TABLE}")
    else:
        print(f"✓ table {MANIFEST_TABLE} already exists")
        if dialect == "postgresql":
            _ensure_pg_checks(conn, MANIFEST_TABLE, MANIFEST_CHECKS)

    conn.execute(
        text(
            f"""
            CREATE UNIQUE INDEX IF NOT EXISTS {MANIFEST_UQ_IDEM_INDEX}
            ON {MANIFEST_TABLE} (kb_id, doc_id, idempotency_key)
            WHERE idempotency_key IS NOT NULL
            """
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {MANIFEST_STATE_INDEX} ON {MANIFEST_TABLE} (kb_id, doc_id, state)"
        )
    )
    print(f"✓ ensured indexes {MANIFEST_UQ_IDEM_INDEX}, {MANIFEST_STATE_INDEX} on {MANIFEST_TABLE}")

    if not _table_exists(conn, dialect, DOC_PUB_TABLE):
        doc_pub_checks_ddl = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in DOC_PUB_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {DOC_PUB_TABLE} (
                    {pk_big},
                    kb_id VARCHAR(100) NOT NULL,
                    doc_id VARCHAR(64) NOT NULL,
                    current_generation BIGINT NOT NULL,
                    current_manifest_id VARCHAR(128) NOT NULL,
                    current_source_version BIGINT NULL,
                    current_delete_epoch BIGINT NOT NULL DEFAULT 0,
                    current_revision_digest VARCHAR(64) NOT NULL,
                    version INTEGER NOT NULL DEFAULT 1,
                    updated_at {ts_def},
                    CONSTRAINT {DOC_PUB_UQ_NAME} UNIQUE (kb_id, doc_id),
                    {doc_pub_checks_ddl}
                )
                """
            )
        )
        print(f"✓ created table {DOC_PUB_TABLE}")
    else:
        print(f"✓ table {DOC_PUB_TABLE} already exists")
        if dialect == "postgresql":
            _ensure_pg_checks(conn, DOC_PUB_TABLE, DOC_PUB_CHECKS)

    if not _table_exists(conn, dialect, PIN_TABLE):
        pin_checks_ddl = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in PIN_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {PIN_TABLE} (
                    pin_id VARCHAR(128) PRIMARY KEY,
                    manifest_id VARCHAR(128) NOT NULL REFERENCES {MANIFEST_TABLE}(manifest_id) ON DELETE CASCADE,
                    kb_id VARCHAR(100) NOT NULL,
                    doc_id VARCHAR(64) NOT NULL,
                    generation BIGINT NOT NULL,
                    reader_id VARCHAR(128) NOT NULL,
                    expires_at {ts_def.replace(' DEFAULT NOW()', '').replace(' DEFAULT CURRENT_TIMESTAMP', '')},
                    released_at {ts_nullable},
                    created_at {ts_def},
                    {pin_checks_ddl}
                )
                """
            )
        )
        print(f"✓ created table {PIN_TABLE}")
    else:
        print(f"✓ table {PIN_TABLE} already exists")
        if dialect == "postgresql":
            _ensure_pg_checks(conn, PIN_TABLE, PIN_CHECKS)

    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {PIN_ACTIVE_INDEX} ON {PIN_TABLE} (manifest_id, released_at, expires_at)"
        )
    )
    print(f"✓ ensured index {PIN_ACTIVE_INDEX} on {PIN_TABLE}")

    if not _table_exists(conn, dialect, GC_LEDGER_TABLE):
        gc_checks_ddl = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in GC_LEDGER_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {GC_LEDGER_TABLE} (
                    {pk_big},
                    manifest_id VARCHAR(128) NOT NULL REFERENCES {MANIFEST_TABLE}(manifest_id) ON DELETE CASCADE,
                    leg VARCHAR(32) NOT NULL,
                    artifact_key VARCHAR(255) NOT NULL,
                    status VARCHAR(32) NOT NULL DEFAULT 'pending',
                    attempts INTEGER NOT NULL DEFAULT 0,
                    last_error TEXT NULL,
                    updated_at {ts_def},
                    CONSTRAINT {GC_LEDGER_UQ_NAME} UNIQUE (manifest_id, leg),
                    {gc_checks_ddl}
                )
                """
            )
        )
        print(f"✓ created table {GC_LEDGER_TABLE}")
    else:
        print(f"✓ table {GC_LEDGER_TABLE} already exists")
        if dialect == "postgresql":
            _ensure_pg_checks(conn, GC_LEDGER_TABLE, GC_LEDGER_CHECKS)


def _run_rollback(conn, dialect: str) -> None:
    _ = dialect
    for idx_name in (PIN_ACTIVE_INDEX, MANIFEST_STATE_INDEX, MANIFEST_UQ_IDEM_INDEX):
        conn.execute(text(f"DROP INDEX IF EXISTS {idx_name}"))
    # Strict child-before-parent drop order
    for table_name in (GC_LEDGER_TABLE, PIN_TABLE, DOC_PUB_TABLE, MANIFEST_TABLE):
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
        description="Create or rollback GI-WO-050.03..07 publication and multi-leg GC tables"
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
        print(f"MIGRATE_PUBLICATION_AND_GC_{args.action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
