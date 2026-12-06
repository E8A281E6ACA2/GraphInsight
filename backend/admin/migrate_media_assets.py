#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for WP3: generic multimodal MediaAsset & Entity-Media links."""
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
    "kb_entity_media_links",
    "kb_media_assets",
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
        raise RuntimeError(f"unsupported dialect for migrate_media_assets: {name}")
    return name


def _sqlite_ddl() -> list[str]:
    return [
        """
        CREATE TABLE IF NOT EXISTS kb_media_assets (
            media_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NULL,
            work_id VARCHAR(64) NULL,
            media_kind VARCHAR(32) NOT NULL DEFAULT 'image',
            storage_key TEXT NOT NULL,
            thumbnail_key TEXT NULL,
            sha256 VARCHAR(64) NULL,
            mime_type VARCHAR(64) NULL,
            width INTEGER NULL,
            height INTEGER NULL,
            page_idx INTEGER NULL,
            pdf_page_number INTEGER NULL,
            bbox_json TEXT NULL,
            caption TEXT NULL,
            adjacent_context TEXT NULL,
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_media_assets_kb_doc ON kb_media_assets (kb_id, doc_id, page_idx)",
        """
        CREATE TABLE IF NOT EXISTS kb_entity_media_links (
            link_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            entity_key VARCHAR(64) NOT NULL,
            media_id VARCHAR(64) NOT NULL,
            role VARCHAR(32) NOT NULL DEFAULT 'illustration',
            bbox_json TEXT NULL,
            basis VARCHAR(64) NOT NULL DEFAULT 'caption_match',
            confidence DOUBLE PRECISION NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_entity_media_kb_ent ON kb_entity_media_links (kb_id, entity_key)",
        "CREATE INDEX IF NOT EXISTS idx_kb_entity_media_kb_med ON kb_entity_media_links (kb_id, media_id)",
    ]


def _pg_ddl() -> list[str]:
    return [
        """
        CREATE TABLE IF NOT EXISTS kb_media_assets (
            media_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NULL,
            work_id VARCHAR(64) NULL,
            media_kind VARCHAR(32) NOT NULL DEFAULT 'image',
            storage_key TEXT NOT NULL,
            thumbnail_key TEXT NULL,
            sha256 VARCHAR(64) NULL,
            mime_type VARCHAR(64) NULL,
            width INTEGER NULL,
            height INTEGER NULL,
            page_idx INTEGER NULL,
            pdf_page_number INTEGER NULL,
            bbox_json TEXT NULL,
            caption TEXT NULL,
            adjacent_context TEXT NULL,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_media_assets_kb_doc ON kb_media_assets (kb_id, doc_id, page_idx)",
        """
        CREATE TABLE IF NOT EXISTS kb_entity_media_links (
            link_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            entity_key VARCHAR(64) NOT NULL,
            media_id VARCHAR(64) NOT NULL,
            role VARCHAR(32) NOT NULL DEFAULT 'illustration',
            bbox_json TEXT NULL,
            basis VARCHAR(64) NOT NULL DEFAULT 'caption_match',
            confidence DOUBLE PRECISION NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_entity_media_kb_ent ON kb_entity_media_links (kb_id, entity_key)",
        "CREATE INDEX IF NOT EXISTS idx_kb_entity_media_kb_med ON kb_entity_media_links (kb_id, media_id)",
    ]


def migrate(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    ddls = _sqlite_ddl() if dialect == "sqlite" else _pg_ddl()
    if dry_run:
        print(f"[dry-run] dialect={dialect} migrate kb_media_assets & kb_entity_media_links")
        return
    with target_engine.begin() as conn:
        for stmt in ddls:
            conn.execute(text(stmt))


def rollback(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    if dry_run:
        print(f"[dry-run] dialect={dialect} rollback kb_entity_media_links & kb_media_assets")
        return
    with target_engine.begin() as conn:
        for tbl in NEW_TABLES:
            conn.execute(text(f"DROP TABLE IF EXISTS {tbl}"))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Migrate WP3 generic MediaAsset tables.")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--database-url", default="")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args(argv)

    db_url = _resolve_db_url(args.database_url)
    target_engine = create_engine(db_url, pool_pre_ping=True)
    print(f"Target database: {_safe_db_url(db_url)}")
    if args.action == "migrate":
        migrate(target_engine, dry_run=args.dry_run)
        print("MIGRATE_MEDIA_ASSETS_MIGRATE_OK")
    else:
        rollback(target_engine, dry_run=args.dry_run)
        print("MIGRATE_MEDIA_ASSETS_ROLLBACK_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
