#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for WP1: typed ontology profiles, events, attributes, and measurements."""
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

NEW_TABLES = (
    "kb_fact_measurements",
    "kb_entity_attributes",
    "kb_knowledge_events",
    "kb_ontology_profiles",
)

KB_ADDED_COLUMNS = (
    ("ontology_profile_id", "VARCHAR(64)", "VARCHAR(64)"),
    ("kb_kind", "VARCHAR(32) NOT NULL DEFAULT 'standard'", "VARCHAR(32) NOT NULL DEFAULT 'standard'"),
    ("source_kb_ids", "TEXT NOT NULL DEFAULT '[]'", "TEXT NOT NULL DEFAULT '[]'"),
    ("extraction_policy_json", "TEXT NOT NULL DEFAULT '{}'", "TEXT NOT NULL DEFAULT '{}'"),
    ("chunking_profile_json", "TEXT NOT NULL DEFAULT '{}'", "TEXT NOT NULL DEFAULT '{}'"),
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
        raise RuntimeError(f"unsupported dialect for migrate_typed_ontology_and_events: {name}")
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
        CREATE TABLE IF NOT EXISTS kb_ontology_profiles (
            profile_id VARCHAR(64) PRIMARY KEY,
            name VARCHAR(128) NOT NULL,
            version VARCHAR(64) NOT NULL DEFAULT '1.0',
            description TEXT NOT NULL DEFAULT '',
            schema_json TEXT NOT NULL,
            schema_sha256 VARCHAR(64) NOT NULL,
            is_builtin INTEGER NOT NULL DEFAULT 0,
            created_by INTEGER NULL,
            updated_by INTEGER NULL,
            created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
            updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
            deleted_at DATETIME NULL
        )
        """,
        "CREATE UNIQUE INDEX IF NOT EXISTS uq_kb_ontology_profiles_active_name ON kb_ontology_profiles (name) WHERE deleted_at IS NULL",
        """
        CREATE TABLE IF NOT EXISTS kb_knowledge_events (
            event_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NOT NULL,
            chunk_id VARCHAR(255) NOT NULL,
            anchor_entity_key VARCHAR(64) NOT NULL,
            event_type VARCHAR(64) NOT NULL,
            participants_json TEXT NOT NULL DEFAULT '[]',
            temporal_keys_json TEXT NOT NULL DEFAULT '[]',
            spatial_keys_json TEXT NOT NULL DEFAULT '[]',
            modality VARCHAR(32) NOT NULL DEFAULT '陈述',
            polarity VARCHAR(16) NOT NULL DEFAULT '肯定',
            condition_text TEXT NULL,
            time_offset_text TEXT NULL,
            evidence TEXT NOT NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
            updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_knowledge_events_kb_doc ON kb_knowledge_events (kb_id, doc_id)",
        "CREATE INDEX IF NOT EXISTS idx_kb_knowledge_events_anchor ON kb_knowledge_events (kb_id, anchor_entity_key)",
        """
        CREATE TABLE IF NOT EXISTS kb_entity_attributes (
            attr_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NOT NULL,
            chunk_id VARCHAR(255) NOT NULL,
            entity_key VARCHAR(64) NOT NULL,
            attr_name VARCHAR(128) NOT NULL,
            raw_value TEXT NOT NULL,
            evidence TEXT NOT NULL,
            char_start INTEGER NULL,
            char_end INTEGER NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_entity_attributes_kb_ent ON kb_entity_attributes (kb_id, entity_key)",
        """
        CREATE TABLE IF NOT EXISTS kb_fact_measurements (
            measure_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NOT NULL,
            chunk_id VARCHAR(255) NOT NULL,
            target_type VARCHAR(32) NOT NULL,
            target_id VARCHAR(128) NOT NULL,
            attr_name VARCHAR(128) NOT NULL,
            raw_value TEXT NOT NULL,
            num_min REAL NULL,
            num_max REAL NULL,
            unit VARCHAR(64) NULL,
            change_dir VARCHAR(32) NOT NULL DEFAULT 'exact',
            evidence TEXT NOT NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_fact_measurements_kb_target ON kb_fact_measurements (kb_id, target_type, target_id)",
    ]


def _pg_ddl() -> list[str]:
    return [
        """
        CREATE TABLE IF NOT EXISTS kb_ontology_profiles (
            profile_id VARCHAR(64) PRIMARY KEY,
            name VARCHAR(128) NOT NULL,
            version VARCHAR(64) NOT NULL DEFAULT '1.0',
            description TEXT NOT NULL DEFAULT '',
            schema_json TEXT NOT NULL,
            schema_sha256 VARCHAR(64) NOT NULL,
            is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
            created_by INTEGER NULL REFERENCES admin_users(id),
            updated_by INTEGER NULL REFERENCES admin_users(id),
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            deleted_at TIMESTAMPTZ NULL
        )
        """,
        "CREATE UNIQUE INDEX IF NOT EXISTS uq_kb_ontology_profiles_active_name ON kb_ontology_profiles (name) WHERE deleted_at IS NULL",
        """
        CREATE TABLE IF NOT EXISTS kb_knowledge_events (
            event_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NOT NULL,
            chunk_id VARCHAR(255) NOT NULL,
            anchor_entity_key VARCHAR(64) NOT NULL,
            event_type VARCHAR(64) NOT NULL,
            participants_json TEXT NOT NULL DEFAULT '[]',
            temporal_keys_json TEXT NOT NULL DEFAULT '[]',
            spatial_keys_json TEXT NOT NULL DEFAULT '[]',
            modality VARCHAR(32) NOT NULL DEFAULT '陈述',
            polarity VARCHAR(16) NOT NULL DEFAULT '肯定',
            condition_text TEXT NULL,
            time_offset_text TEXT NULL,
            evidence TEXT NOT NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_knowledge_events_kb_doc ON kb_knowledge_events (kb_id, doc_id)",
        "CREATE INDEX IF NOT EXISTS idx_kb_knowledge_events_anchor ON kb_knowledge_events (kb_id, anchor_entity_key)",
        """
        CREATE TABLE IF NOT EXISTS kb_entity_attributes (
            attr_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NOT NULL,
            chunk_id VARCHAR(255) NOT NULL,
            entity_key VARCHAR(64) NOT NULL,
            attr_name VARCHAR(128) NOT NULL,
            raw_value TEXT NOT NULL,
            evidence TEXT NOT NULL,
            char_start INTEGER NULL,
            char_end INTEGER NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_entity_attributes_kb_ent ON kb_entity_attributes (kb_id, entity_key)",
        """
        CREATE TABLE IF NOT EXISTS kb_fact_measurements (
            measure_id VARCHAR(64) PRIMARY KEY,
            kb_id VARCHAR(100) NOT NULL,
            doc_id VARCHAR(64) NOT NULL,
            chunk_id VARCHAR(255) NOT NULL,
            target_type VARCHAR(32) NOT NULL,
            target_id VARCHAR(128) NOT NULL,
            attr_name VARCHAR(128) NOT NULL,
            raw_value TEXT NOT NULL,
            num_min DOUBLE PRECISION NULL,
            num_max DOUBLE PRECISION NULL,
            unit VARCHAR(64) NULL,
            change_dir VARCHAR(32) NOT NULL DEFAULT 'exact',
            evidence TEXT NOT NULL,
            review_status VARCHAR(32) NOT NULL DEFAULT 'auto_verified',
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )
        """,
        "CREATE INDEX IF NOT EXISTS idx_kb_fact_measurements_kb_target ON kb_fact_measurements (kb_id, target_type, target_id)",
    ]


def migrate(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    ddls = _sqlite_ddl() if dialect == "sqlite" else _pg_ddl()
    if dry_run:
        print(f"[dry-run] dialect={dialect} migrate kb_ontology_profiles/events/attributes/measurements + knowledge_bases cols")
        return
    with target_engine.begin() as conn:
        for stmt in ddls:
            conn.execute(text(stmt))
        if _table_exists(conn, dialect, "knowledge_bases"):
            for col_name, pg_def, sq_def in KB_ADDED_COLUMNS:
                if not _column_exists(conn, dialect, "knowledge_bases", col_name):
                    col_def = sq_def if dialect == "sqlite" else pg_def
                    conn.execute(text(f"ALTER TABLE knowledge_bases ADD COLUMN {col_name} {col_def}"))
            if dialect == "postgresql":
                ck = conn.execute(
                    text(
                        "SELECT 1 FROM pg_constraint c JOIN pg_class t ON c.conrelid=t.oid "
                        "JOIN pg_namespace n ON t.relnamespace=n.oid "
                        "WHERE n.nspname='public' AND t.relname='knowledge_bases' AND c.conname='ck_kb_kind_allowed'"
                    )
                ).fetchone()
                if ck is None:
                    conn.execute(
                        text(
                            "ALTER TABLE knowledge_bases ADD CONSTRAINT ck_kb_kind_allowed "
                            "CHECK (kb_kind IN ('standard', 'federation_bridge'))"
                        )
                    )


def rollback(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    if dry_run:
        print(f"[dry-run] dialect={dialect} rollback kb_ontology_profiles/events/attributes/measurements")
        return
    with target_engine.begin() as conn:
        for tbl in NEW_TABLES:
            conn.execute(text(f"DROP TABLE IF EXISTS {tbl}"))
        if _table_exists(conn, dialect, "knowledge_bases"):
            if dialect == "postgresql":
                conn.execute(text("ALTER TABLE knowledge_bases DROP CONSTRAINT IF EXISTS ck_kb_kind_allowed"))
                for col_name, _, _ in KB_ADDED_COLUMNS:
                    conn.execute(text(f"ALTER TABLE knowledge_bases DROP COLUMN IF EXISTS {col_name}"))
            else:
                for col_name, _, _ in KB_ADDED_COLUMNS:
                    if _column_exists(conn, dialect, "knowledge_bases", col_name):
                        try:
                            conn.execute(text(f"ALTER TABLE knowledge_bases DROP COLUMN {col_name}"))
                        except Exception:
                            pass


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Migrate WP1 typed ontology & event tables.")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--database-url", default="")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args(argv)

    db_url = _resolve_db_url(args.database_url)
    print(f"database url: {_safe_db_url(db_url)}")
    target_engine = create_engine(db_url, future=True)
    if args.action == "migrate":
        migrate(target_engine, dry_run=args.dry_run)
        print("MIGRATE_TYPED_ONTOLOGY_AND_EVENTS_MIGRATE_OK")
    else:
        rollback(target_engine, dry_run=args.dry_run)
        print("MIGRATE_TYPED_ONTOLOGY_AND_EVENTS_ROLLBACK_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
