#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for system_branding_configs (Case #28)."""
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

BRANDING_TABLE = "system_branding_configs"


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
        raise RuntimeError(f"unsupported dialect for migrate_branding_config: {name}")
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
        if not _table_exists(conn, dialect, BRANDING_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{BRANDING_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        brand_key VARCHAR(32) NOT NULL DEFAULT 'default',
                        brand_name VARCHAR(128) NOT NULL DEFAULT 'GraphInsight',
                        brand_subtitle VARCHAR(255) NOT NULL DEFAULT '知识库工作台',
                        browser_title VARCHAR(255) NOT NULL DEFAULT 'GraphInsight · 知识图谱智能工作台',
                        login_heading VARCHAR(255) NOT NULL DEFAULT '沉淀团队知识，洞察深层关联',
                        login_subheading VARCHAR(512) NOT NULL DEFAULT '将零散文档转化为结构化知识网络，提供有据可查的精准问答体验。',
                        footer_copyright VARCHAR(255) NOT NULL DEFAULT '企业级数据隔离保护 · 全链路操作可追溯',
                        hide_powered_by BOOLEAN NOT NULL DEFAULT FALSE,
                        primary_color VARCHAR(16) NOT NULL DEFAULT '#1B7F79',
                        accent_color VARCHAR(16) NOT NULL DEFAULT '#2563EB',
                        logo_mime VARCHAR(64) NULL,
                        logo_data_b64 TEXT NULL,
                        favicon_mime VARCHAR(64) NULL,
                        favicon_data_b64 TEXT NULL,
                        login_hero_mime VARCHAR(64) NULL,
                        login_hero_data_b64 TEXT NULL,
                        updated_by INTEGER NULL,
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_system_branding_key UNIQUE (brand_key)
                    )
                    """
                )
            )
            print(f"created table {BRANDING_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, BRANDING_TABLE, "uq_system_branding_key", "UNIQUE (brand_key)")
        return

    if not _table_exists(conn, dialect, BRANDING_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {BRANDING_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    brand_key VARCHAR(32) NOT NULL DEFAULT 'default',
                    brand_name VARCHAR(128) NOT NULL DEFAULT 'GraphInsight',
                    brand_subtitle VARCHAR(255) NOT NULL DEFAULT '知识库工作台',
                    browser_title VARCHAR(255) NOT NULL DEFAULT 'GraphInsight · 知识图谱智能工作台',
                    login_heading VARCHAR(255) NOT NULL DEFAULT '沉淀团队知识，洞察深层关联',
                    login_subheading VARCHAR(512) NOT NULL DEFAULT '将零散文档转化为结构化知识网络，提供有据可查的精准问答体验。',
                    footer_copyright VARCHAR(255) NOT NULL DEFAULT '企业级数据隔离保护 · 全链路操作可追溯',
                    hide_powered_by BOOLEAN NOT NULL DEFAULT 0,
                    primary_color VARCHAR(16) NOT NULL DEFAULT '#1B7F79',
                    accent_color VARCHAR(16) NOT NULL DEFAULT '#2563EB',
                    logo_mime VARCHAR(64) NULL,
                    logo_data_b64 TEXT NULL,
                    favicon_mime VARCHAR(64) NULL,
                    favicon_data_b64 TEXT NULL,
                    login_hero_mime VARCHAR(64) NULL,
                    login_hero_data_b64 TEXT NULL,
                    updated_by INTEGER NULL,
                    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_system_branding_key UNIQUE (brand_key)
                )
                """
            )
        )


def _run_rollback(conn, dialect: str) -> None:
    if dialect == "postgresql":
        conn.execute(text(f"DROP TABLE IF EXISTS public.{BRANDING_TABLE} CASCADE"))
    else:
        conn.execute(text(f"DROP TABLE IF EXISTS {BRANDING_TABLE}"))
    print("dropped system_branding_configs")


def _print_status(target_engine) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.connect() as conn:
        exists = _table_exists(conn, dialect, BRANDING_TABLE)
    print(f"status[{dialect}]: system_branding_configs={exists}")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
        else:
            _run_rollback(conn, dialect)


def main() -> int:
    parser = argparse.ArgumentParser(description="Migrate system_branding_configs")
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
                print(f"plan[migrate:{dialect}]: ensure {BRANDING_TABLE}")
            else:
                print(f"plan[rollback:{dialect}]: drop {BRANDING_TABLE}")
            return 0
        _run(engine, action)
    finally:
        engine.dispose()

    print(f"MIGRATE_BRANDING_CONFIG_{action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
