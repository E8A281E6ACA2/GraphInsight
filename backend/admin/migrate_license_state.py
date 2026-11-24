#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for system_license_state (Case #27)."""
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

LICENSE_TABLE = "system_license_state"


def _resolve_db_url(explicit_url: str = "") -> str:
    raw = str(explicit_url or "").strip()
    if raw:
        return raw
    env_url = str(os.environ.get("ADMIN_DATABASE_URL") or "").strip()
    if env_url:
        return env_url
    from admin.database import ADMIN_DATABASE_URL

    return str(ADMIN_DATABASE_URL)


def _safe_db_url(raw: str) -> str:
    try:
        return make_url(raw).render_as_string(hide_password=True)
    except Exception:
        return "<unparseable>"


def _dialect_name(target_engine) -> str:
    name = str(target_engine.dialect.name or "").lower()
    if name not in {"postgresql", "sqlite"}:
        raise RuntimeError(f"unsupported dialect for migrate_license_state: {name}")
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
        if not _table_exists(conn, dialect, LICENSE_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{LICENSE_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        state_key VARCHAR(32) NOT NULL DEFAULT 'active',
                        license_token TEXT NOT NULL,
                        license_id VARCHAR(64) NOT NULL,
                        customer_name VARCHAR(128) NOT NULL,
                        edition VARCHAR(32) NOT NULL,
                        issued_at TIMESTAMPTZ NOT NULL,
                        expires_at TIMESTAMPTZ NOT NULL,
                        grace_days INTEGER NOT NULL DEFAULT 14,
                        machine_fingerprint VARCHAR(128) NOT NULL DEFAULT '',
                        quotas_json TEXT NOT NULL DEFAULT '{{}}',
                        features_json TEXT NOT NULL DEFAULT '{{}}',
                        activated_by INTEGER NULL,
                        activated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_system_license_state_key UNIQUE (state_key),
                        CONSTRAINT ck_system_license_edition CHECK (edition IN ('community', 'pro', 'enterprise', 'oem')),
                        CONSTRAINT ck_system_license_grace_days CHECK (grace_days >= 0 AND grace_days <= 90)
                    )
                    """
                )
            )
            print(f"created table {LICENSE_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, LICENSE_TABLE, "uq_system_license_state_key", "UNIQUE (state_key)")
        _ensure_pg_constraint(conn, LICENSE_TABLE, "ck_system_license_edition", "CHECK (edition IN ('community', 'pro', 'enterprise', 'oem'))")
        _ensure_pg_constraint(conn, LICENSE_TABLE, "ck_system_license_grace_days", "CHECK (grace_days >= 0 AND grace_days <= 90)")
        return

    if not _table_exists(conn, dialect, LICENSE_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {LICENSE_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    state_key VARCHAR(32) NOT NULL DEFAULT 'active',
                    license_token TEXT NOT NULL,
                    license_id VARCHAR(64) NOT NULL,
                    customer_name VARCHAR(128) NOT NULL,
                    edition VARCHAR(32) NOT NULL,
                    issued_at DATETIME NOT NULL,
                    expires_at DATETIME NOT NULL,
                    grace_days INTEGER NOT NULL DEFAULT 14,
                    machine_fingerprint VARCHAR(128) NOT NULL DEFAULT '',
                    quotas_json TEXT NOT NULL DEFAULT '{{}}',
                    features_json TEXT NOT NULL DEFAULT '{{}}',
                    activated_by INTEGER NULL,
                    activated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_system_license_state_key UNIQUE (state_key),
                    CONSTRAINT ck_system_license_edition CHECK (edition IN ('community', 'pro', 'enterprise', 'oem')),
                    CONSTRAINT ck_system_license_grace_days CHECK (grace_days >= 0 AND grace_days <= 90)
                )
                """
            )
        )


def _run_rollback(conn, dialect: str) -> None:
    if dialect == "postgresql":
        conn.execute(text(f"DROP TABLE IF EXISTS public.{LICENSE_TABLE} CASCADE"))
    else:
        conn.execute(text(f"DROP TABLE IF EXISTS {LICENSE_TABLE}"))
    print("dropped system_license_state")


def _print_status(target_engine) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.connect() as conn:
        exists = _table_exists(conn, dialect, LICENSE_TABLE)
    print(f"status[{dialect}]: system_license_state={exists}")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
        else:
            _run_rollback(conn, dialect)


def main() -> int:
    parser = argparse.ArgumentParser(description="Migrate system_license_state")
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
                print(f"plan[migrate:{dialect}]: ensure {LICENSE_TABLE}")
            else:
                print(f"plan[rollback:{dialect}]: drop {LICENSE_TABLE}")
            return 0
        _run(engine, action)
    finally:
        engine.dispose()

    print(f"MIGRATE_LICENSE_STATE_{action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
