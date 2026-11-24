#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for chunk_overrides (Case #29)."""
from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

from sqlalchemy import create_engine, text
from sqlalchemy.engine import make_url


BACKEND_DIR = Path(__file__).resolve().parents[1]
if str(BACKEND_DIR) not in sys.path:
    sys.path.insert(0, str(BACKEND_DIR))

from admin.database import ADMIN_DATABASE_URL  # noqa: E402

OVERRIDES_TABLE = "chunk_overrides"
OVERRIDES_INDEX = "idx_chunk_overrides_kb_doc_enabled"
OVERRIDES_UNIQUE = "uq_chunk_overrides_kb_doc_chunk"


def _resolve_db_url(explicit_url: str = "") -> str:
    raw = str(explicit_url or "").strip()
    if raw:
        return raw
    env_url = str(os.environ.get("ADMIN_DATABASE_URL") or "").strip()
    if env_url:
        return env_url
    return str(ADMIN_DATABASE_URL)


def _safe_db_url(raw: str) -> str:
    try:
        return make_url(raw).render_as_string(hide_password=True)
    except Exception:
        return "<unparseable>"


def _dialect_name(target_engine) -> str:
    name = str(target_engine.dialect.name or "").lower()
    if name not in {"postgresql", "sqlite"}:
        raise RuntimeError(f"unsupported dialect for migrate_chunk_overrides: {name}")
    return name


def _table_exists(conn, dialect: str, table_name: str) -> bool:
    if dialect == "sqlite":
        row = conn.execute(
            text("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = :name LIMIT 1"),
            {"name": table_name},
        ).fetchone()
    else:
        row = conn.execute(
            text(
                "SELECT 1 FROM information_schema.tables "
                "WHERE table_schema = 'public' AND table_name = :name LIMIT 1"
            ),
            {"name": table_name},
        ).fetchone()
    return row is not None


def _pg_constraint_exists(conn, table_name: str, constraint_name: str) -> bool:
    row = conn.execute(
        text(
            "SELECT 1 FROM pg_constraint c "
            "JOIN pg_class t ON c.conrelid = t.oid "
            "JOIN pg_namespace n ON t.relnamespace = n.oid "
            "WHERE n.nspname = 'public' AND t.relname = :tbl AND c.conname = :cname LIMIT 1"
        ),
        {"tbl": table_name, "cname": constraint_name},
    ).fetchone()
    return row is not None


def _ensure_pg_constraint(conn, table_name: str, cname: str, cdef: str) -> None:
    if not _pg_constraint_exists(conn, table_name, cname):
        conn.execute(text(f"ALTER TABLE public.{table_name} ADD CONSTRAINT {cname} {cdef}"))


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        if not _table_exists(conn, dialect, OVERRIDES_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{OVERRIDES_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        kb_id VARCHAR(64) NOT NULL,
                        doc_id VARCHAR(64) NOT NULL,
                        chunk_id VARCHAR(128) NOT NULL,
                        override_content TEXT NULL,
                        is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
                        qa_hints_json TEXT NOT NULL DEFAULT '[]',
                        updated_by INTEGER NULL,
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT {OVERRIDES_UNIQUE} UNIQUE (kb_id, doc_id, chunk_id)
                    )
                    """
                )
            )
            print(f"created table {OVERRIDES_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, OVERRIDES_TABLE, OVERRIDES_UNIQUE, "UNIQUE (kb_id, doc_id, chunk_id)")
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS {OVERRIDES_INDEX} "
                f"ON public.{OVERRIDES_TABLE} (kb_id, doc_id, is_enabled)"
            )
        )
        return

    if not _table_exists(conn, dialect, OVERRIDES_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {OVERRIDES_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    kb_id VARCHAR(64) NOT NULL,
                    doc_id VARCHAR(64) NOT NULL,
                    chunk_id VARCHAR(128) NOT NULL,
                    override_content TEXT NULL,
                    is_enabled BOOLEAN NOT NULL DEFAULT 1,
                    qa_hints_json TEXT NOT NULL DEFAULT '[]',
                    updated_by INTEGER NULL,
                    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT {OVERRIDES_UNIQUE} UNIQUE (kb_id, doc_id, chunk_id)
                )
                """
            )
        )
        print(f"created table {OVERRIDES_TABLE} (sqlite)")
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {OVERRIDES_INDEX} "
            f"ON {OVERRIDES_TABLE} (kb_id, doc_id, is_enabled)"
        )
    )


def _run_rollback(conn, dialect: str) -> None:
    if dialect == "postgresql":
        conn.execute(text(f"DROP INDEX IF EXISTS public.{OVERRIDES_INDEX}"))
        conn.execute(text(f"DROP TABLE IF EXISTS public.{OVERRIDES_TABLE} CASCADE"))
    else:
        conn.execute(text(f"DROP INDEX IF EXISTS {OVERRIDES_INDEX}"))
        conn.execute(text(f"DROP TABLE IF EXISTS {OVERRIDES_TABLE}"))
    print("dropped chunk_overrides")


def _print_status(target_engine) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.connect() as conn:
        exists = _table_exists(conn, dialect, OVERRIDES_TABLE)
    print(f"status[{dialect}]: chunk_overrides={exists}")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
        elif action == "rollback":
            _run_rollback(conn, dialect)


def main() -> int:
    parser = argparse.ArgumentParser(description="Migrate chunk_overrides")
    parser.add_argument("--action", choices=("migrate", "rollback", "status"), default="migrate")
    parser.add_argument("--rollback", action="store_true", help="Alias for --action rollback")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--database-url", default="")
    args = parser.parse_args()

    action = "rollback" if args.rollback else args.action
    db_url = _resolve_db_url(args.database_url)
    print(f"database url: {_safe_db_url(db_url)}")
    engine = create_engine(db_url, future=True)
    try:
        dialect = _dialect_name(engine)
        if action == "status":
            _print_status(engine)
            return 0
        if args.dry_run:
            if action == "migrate":
                print(f"plan[migrate:{dialect}]: ensure {OVERRIDES_TABLE} + {OVERRIDES_INDEX}")
            else:
                print(f"plan[rollback:{dialect}]: drop {OVERRIDES_TABLE} + {OVERRIDES_INDEX}")
            return 0
        _run(engine, action)
    finally:
        engine.dispose()

    print(f"MIGRATE_CHUNK_OVERRIDES_{action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
