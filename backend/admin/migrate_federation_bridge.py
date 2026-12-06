#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for WP5: purely generic federation bridge alignments & cross-links."""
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
    "kb_cross_links",
    "kb_entity_alignments",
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
        raise RuntimeError(f"unsupported dialect for migrate_federation_bridge: {name}")
    return name


def _sqlite_ddl() -> list[str]:
    return [
        """
        CREATE TABLE IF NOT EXISTS kb_entity_alignments (
            alignment_id VARCHAR(64) PRIMARY KEY,
            bridge_kb_id VARCHAR(100) NOT NULL,
            source_kb_id VARCHAR(100) NOT NULL,
            source_entity_key VARCHAR(64) NOT NULL,
            target_kb_id VARCHAR(100) NOT NULL,
            target_entity_key VARCHAR(64) NOT NULL,
            alignment_kind VARCHAR(64) NOT NULL DEFAULT 'equivalent',
            confidence DOUBLE PRECISION NOT NULL DEFAULT 1.0,
            origin VARCHAR(32) NOT NULL CHECK (origin IN ('authoritative', 'verified_rule', 'human_curated', 'model_candidate')),
            review_status VARCHAR(32) NOT NULL DEFAULT 'pending_review',
            evidence TEXT NOT NULL DEFAULT '',
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
            updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_align_bridge ON kb_entity_alignments (bridge_kb_id, origin, review_status)",
        "CREATE INDEX IF NOT EXISTS idx_kb_align_src ON kb_entity_alignments (source_kb_id, source_entity_key)",
        """
        CREATE TABLE IF NOT EXISTS kb_cross_links (
            link_id VARCHAR(64) PRIMARY KEY,
            bridge_kb_id VARCHAR(100) NOT NULL,
            source_kb_id VARCHAR(100) NOT NULL,
            source_entity_key VARCHAR(64) NOT NULL,
            predicate VARCHAR(128) NOT NULL,
            target_kb_id VARCHAR(100) NOT NULL,
            target_entity_key VARCHAR(64) NOT NULL,
            qualifiers_json TEXT NOT NULL DEFAULT '{}',
            confidence DOUBLE PRECISION NOT NULL DEFAULT 1.0,
            origin VARCHAR(32) NOT NULL CHECK (origin IN ('authoritative', 'verified_rule', 'human_curated', 'model_candidate')),
            review_status VARCHAR(32) NOT NULL DEFAULT 'pending_review',
            evidence TEXT NOT NULL DEFAULT '',
            neo4j_published BOOLEAN NOT NULL DEFAULT 0,
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
            updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_cross_links_bridge ON kb_cross_links (bridge_kb_id, predicate, origin)",
        "CREATE INDEX IF NOT EXISTS idx_kb_cross_links_src ON kb_cross_links (source_kb_id, source_entity_key)",
    ]


def _pg_ddl() -> list[str]:
    return [
        """
        CREATE TABLE IF NOT EXISTS kb_entity_alignments (
            alignment_id VARCHAR(64) PRIMARY KEY,
            bridge_kb_id VARCHAR(100) NOT NULL,
            source_kb_id VARCHAR(100) NOT NULL,
            source_entity_key VARCHAR(64) NOT NULL,
            target_kb_id VARCHAR(100) NOT NULL,
            target_entity_key VARCHAR(64) NOT NULL,
            alignment_kind VARCHAR(64) NOT NULL DEFAULT 'equivalent',
            confidence DOUBLE PRECISION NOT NULL DEFAULT 1.0,
            origin VARCHAR(32) NOT NULL CHECK (origin IN ('authoritative', 'verified_rule', 'human_curated', 'model_candidate')),
            review_status VARCHAR(32) NOT NULL DEFAULT 'pending_review',
            evidence TEXT NOT NULL DEFAULT '',
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_align_bridge ON kb_entity_alignments (bridge_kb_id, origin, review_status)",
        "CREATE INDEX IF NOT EXISTS idx_kb_align_src ON kb_entity_alignments (source_kb_id, source_entity_key)",
        """
        CREATE TABLE IF NOT EXISTS kb_cross_links (
            link_id VARCHAR(64) PRIMARY KEY,
            bridge_kb_id VARCHAR(100) NOT NULL,
            source_kb_id VARCHAR(100) NOT NULL,
            source_entity_key VARCHAR(64) NOT NULL,
            predicate VARCHAR(128) NOT NULL,
            target_kb_id VARCHAR(100) NOT NULL,
            target_entity_key VARCHAR(64) NOT NULL,
            qualifiers_json TEXT NOT NULL DEFAULT '{}',
            confidence DOUBLE PRECISION NOT NULL DEFAULT 1.0,
            origin VARCHAR(32) NOT NULL CHECK (origin IN ('authoritative', 'verified_rule', 'human_curated', 'model_candidate')),
            review_status VARCHAR(32) NOT NULL DEFAULT 'pending_review',
            evidence TEXT NOT NULL DEFAULT '',
            neo4j_published BOOLEAN NOT NULL DEFAULT FALSE,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_cross_links_bridge ON kb_cross_links (bridge_kb_id, predicate, origin)",
        "CREATE INDEX IF NOT EXISTS idx_kb_cross_links_src ON kb_cross_links (source_kb_id, source_entity_key)",
    ]


def migrate(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    ddls = _sqlite_ddl() if dialect == "sqlite" else _pg_ddl()
    if dry_run:
        print(f"[dry-run] dialect={dialect} migrate kb_entity_alignments & kb_cross_links")
        return
    with target_engine.begin() as conn:
        for stmt in ddls:
            conn.execute(text(stmt))


def rollback(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    if dry_run:
        print(f"[dry-run] dialect={dialect} rollback kb_cross_links & kb_entity_alignments")
        return
    with target_engine.begin() as conn:
        for tbl in NEW_TABLES:
            conn.execute(text(f"DROP TABLE IF EXISTS {tbl}"))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Migrate WP5 generic federation bridge tables.")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--database-url", default="")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args(argv)

    db_url = _resolve_db_url(args.database_url)
    target_engine = create_engine(db_url, pool_pre_ping=True)
    print(f"Target database: {_safe_db_url(db_url)}")
    if args.action == "migrate":
        migrate(target_engine, dry_run=args.dry_run)
        print("MIGRATE_FEDERATION_BRIDGE_MIGRATE_OK")
    else:
        rollback(target_engine, dry_run=args.dry_run)
        print("MIGRATE_FEDERATION_BRIDGE_ROLLBACK_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
