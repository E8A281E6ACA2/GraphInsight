#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for WP4: purely generic spatiotemporal norms + KB plugin config."""
from __future__ import annotations

import argparse
import os
from pathlib import Path
import sys

from sqlalchemy import create_engine, text
from sqlalchemy.engine import make_url

BACKEND_DIR = Path(__file__).resolve().parents[1]
if str(BACKEND_DIR) not in sys.path:
    sys.path.insert(0, str(BACKEND_DIR))

NEW_TABLES = (
    "kb_spatial_norms",
    "kb_temporal_norms",
)

KB_ADDED_COLUMNS = (
    ("normalizer_plugin_json", "TEXT NOT NULL DEFAULT '{}'", "TEXT NOT NULL DEFAULT '{}'"),
)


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
        raise RuntimeError(f"unsupported dialect for migrate_spatiotemporal_norms: {name}")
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


def _column_exists(conn, dialect: str, table_name: str, column_name: str) -> bool:
    if dialect == "sqlite":
        rows = conn.execute(text(f"PRAGMA table_info({table_name})")).fetchall()
        return any(str(r[1]) == column_name for r in rows)
    row = conn.execute(
        text(
            "SELECT 1 FROM information_schema.columns "
            "WHERE table_schema = 'public' AND table_name = :tbl AND column_name = :col LIMIT 1"
        ),
        {"tbl": table_name, "col": column_name},
    ).fetchone()
    return row is not None


def _sqlite_ddl() -> list[str]:
    return [
        """
        CREATE TABLE IF NOT EXISTS kb_temporal_norms (
            norm_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            target_type VARCHAR(32) NOT NULL,
            target_id VARCHAR(128) NOT NULL,
            raw_text TEXT NOT NULL,
            calendar_system VARCHAR(32) NOT NULL DEFAULT 'unknown',
            year_start INTEGER NULL,
            year_end INTEGER NULL,
            precision_level VARCHAR(32) NOT NULL DEFAULT 'raw_only',
            period_label VARCHAR(128) NULL,
            domain_tags_json TEXT NOT NULL DEFAULT '{}',
            confidence DOUBLE PRECISION NULL,
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_temporal_kb_target ON kb_temporal_norms (kb_id, target_type, target_id)",
        "CREATE INDEX IF NOT EXISTS idx_kb_temporal_kb_years ON kb_temporal_norms (kb_id, year_start, year_end)",
        """
        CREATE TABLE IF NOT EXISTS kb_spatial_norms (
            norm_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            target_type VARCHAR(32) NOT NULL,
            target_id VARCHAR(128) NOT NULL,
            raw_text TEXT NOT NULL,
            canonical_name VARCHAR(255) NOT NULL,
            parent_region VARCHAR(255) NULL,
            admin_level VARCHAR(64) NULL,
            coord_lat DOUBLE PRECISION NULL,
            coord_lon DOUBLE PRECISION NULL,
            coord_source VARCHAR(128) NULL,
            domain_tags_json TEXT NOT NULL DEFAULT '{}',
            confidence DOUBLE PRECISION NULL,
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_spatial_kb_target ON kb_spatial_norms (kb_id, target_type, target_id)",
        "CREATE INDEX IF NOT EXISTS idx_kb_spatial_kb_name ON kb_spatial_norms (kb_id, canonical_name)",
    ]


def _pg_ddl() -> list[str]:
    return [
        """
        CREATE TABLE IF NOT EXISTS kb_temporal_norms (
            norm_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            target_type VARCHAR(32) NOT NULL,
            target_id VARCHAR(128) NOT NULL,
            raw_text TEXT NOT NULL,
            calendar_system VARCHAR(32) NOT NULL DEFAULT 'unknown',
            year_start INTEGER NULL,
            year_end INTEGER NULL,
            precision_level VARCHAR(32) NOT NULL DEFAULT 'raw_only',
            period_label VARCHAR(128) NULL,
            domain_tags_json TEXT NOT NULL DEFAULT '{}',
            confidence DOUBLE PRECISION NULL,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_temporal_kb_target ON kb_temporal_norms (kb_id, target_type, target_id)",
        "CREATE INDEX IF NOT EXISTS idx_kb_temporal_kb_years ON kb_temporal_norms (kb_id, year_start, year_end)",
        """
        CREATE TABLE IF NOT EXISTS kb_spatial_norms (
            norm_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            target_type VARCHAR(32) NOT NULL,
            target_id VARCHAR(128) NOT NULL,
            raw_text TEXT NOT NULL,
            canonical_name VARCHAR(255) NOT NULL,
            parent_region VARCHAR(255) NULL,
            admin_level VARCHAR(64) NULL,
            coord_lat DOUBLE PRECISION NULL,
            coord_lon DOUBLE PRECISION NULL,
            coord_source VARCHAR(128) NULL,
            domain_tags_json TEXT NOT NULL DEFAULT '{}',
            confidence DOUBLE PRECISION NULL,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_spatial_kb_target ON kb_spatial_norms (kb_id, target_type, target_id)",
        "CREATE INDEX IF NOT EXISTS idx_kb_spatial_kb_name ON kb_spatial_norms (kb_id, canonical_name)",
    ]


def migrate(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    ddls = _sqlite_ddl() if dialect == "sqlite" else _pg_ddl()
    if dry_run:
        print(f"[dry-run] dialect={dialect} migrate kb_temporal_norms, kb_spatial_norms, knowledge_bases.normalizer_plugin_json")
        return
    with target_engine.begin() as conn:
        for stmt in ddls:
            conn.execute(text(stmt))
        if _table_exists(conn, dialect, "knowledge_bases"):
            for col_name, pg_def, sq_def in KB_ADDED_COLUMNS:
                if not _column_exists(conn, dialect, "knowledge_bases", col_name):
                    col_def = sq_def if dialect == "sqlite" else pg_def
                    conn.execute(text(f"ALTER TABLE knowledge_bases ADD COLUMN {col_name} {col_def}"))


def rollback(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    if dry_run:
        print(f"[dry-run] dialect={dialect} rollback kb_spatial_norms & kb_temporal_norms")
        return
    with target_engine.begin() as conn:
        for tbl in NEW_TABLES:
            conn.execute(text(f"DROP TABLE IF EXISTS {tbl}"))
        if _table_exists(conn, dialect, "knowledge_bases"):
            for col_name, _, _ in KB_ADDED_COLUMNS:
                if dialect == "postgresql":
                    conn.execute(text(f"ALTER TABLE knowledge_bases DROP COLUMN IF EXISTS {col_name}"))
                elif _column_exists(conn, dialect, "knowledge_bases", col_name):
                    try:
                        conn.execute(text(f"ALTER TABLE knowledge_bases DROP COLUMN {col_name}"))
                    except Exception:
                        pass


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Migrate WP4 generic spatiotemporal normalization tables.")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--database-url", default="")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args(argv)

    db_url = _resolve_db_url(args.database_url)
    target_engine = create_engine(db_url, pool_pre_ping=True)
    print(f"Target database: {_safe_db_url(db_url)}")
    if args.action == "migrate":
        migrate(target_engine, dry_run=args.dry_run)
        print("MIGRATE_SPATIOTEMPORAL_NORMS_MIGRATE_OK")
    else:
        rollback(target_engine, dry_run=args.dry_run)
        print("MIGRATE_SPATIOTEMPORAL_NORMS_ROLLBACK_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
