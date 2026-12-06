#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for WP2: document provenance/frontmatter and block-level chunk coordinates."""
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

DOC_ADDED_COLUMNS = (
    ("work_id", "VARCHAR(128)", "VARCHAR(128)"),
    ("doc_type", "VARCHAR(64)", "VARCHAR(64)"),
    ("era_label", "VARCHAR(64)", "VARCHAR(64)"),
    ("pub_year", "INTEGER", "INTEGER"),
    ("topic_tags", "TEXT NOT NULL DEFAULT '[]'", "TEXT NOT NULL DEFAULT '[]'"),
    ("raw_sha256", "VARCHAR(64)", "VARCHAR(64)"),
    ("structured_sha256", "VARCHAR(64)", "VARCHAR(64)"),
    ("frontmatter_json", "TEXT NOT NULL DEFAULT '{}'", "TEXT NOT NULL DEFAULT '{}'"),
    ("outbound_api_allowed", "BOOLEAN NOT NULL DEFAULT TRUE", "INTEGER NOT NULL DEFAULT 1"),
)

CHUNK_ADDED_COLUMNS = (
    ("section_path", "TEXT", "TEXT"),
    ("section_confidence", "VARCHAR(32)", "VARCHAR(32)"),
    ("page_idx", "INTEGER", "INTEGER"),
    ("pdf_page_number", "INTEGER", "INTEGER"),
    ("printed_page_label", "VARCHAR(64)", "VARCHAR(64)"),
    ("block_indices", "TEXT NOT NULL DEFAULT '[]'", "TEXT NOT NULL DEFAULT '[]'"),
    ("bbox_json", "TEXT NOT NULL DEFAULT '[]'", "TEXT NOT NULL DEFAULT '[]'"),
    ("text_layer", "VARCHAR(64)", "VARCHAR(64)"),
    ("image_sources", "TEXT NOT NULL DEFAULT '[]'", "TEXT NOT NULL DEFAULT '[]'"),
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
        raise RuntimeError(f"unsupported dialect for migrate_chunk_provenance_and_frontmatter: {name}")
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


def migrate(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    if dry_run:
        print(f"[dry-run] dialect={dialect} add provenance cols to knowledge_base_documents & chunk_revisions")
        return
    with target_engine.begin() as conn:
        if _table_exists(conn, dialect, "knowledge_base_documents"):
            for col_name, pg_def, sq_def in DOC_ADDED_COLUMNS:
                if not _column_exists(conn, dialect, "knowledge_base_documents", col_name):
                    conn.execute(
                        text(
                            f"ALTER TABLE knowledge_base_documents ADD COLUMN {col_name} "
                            f"{sq_def if dialect == 'sqlite' else pg_def}"
                        )
                    )
            conn.execute(
                text(
                    "CREATE INDEX IF NOT EXISTS idx_kb_documents_work_id "
                    "ON knowledge_base_documents (kb_id, work_id)"
                )
            )
        if _table_exists(conn, dialect, "chunk_revisions"):
            for col_name, pg_def, sq_def in CHUNK_ADDED_COLUMNS:
                if not _column_exists(conn, dialect, "chunk_revisions", col_name):
                    conn.execute(
                        text(
                            f"ALTER TABLE chunk_revisions ADD COLUMN {col_name} "
                            f"{sq_def if dialect == 'sqlite' else pg_def}"
                        )
                    )
            conn.execute(
                text(
                    "CREATE INDEX IF NOT EXISTS idx_chunk_rev_kb_doc_page "
                    "ON chunk_revisions (kb_id, doc_id, page_idx)"
                )
            )


def rollback(target_engine, dry_run: bool = False) -> None:
    dialect = _dialect_name(target_engine)
    if dry_run:
        print(f"[dry-run] dialect={dialect} rollback provenance cols on knowledge_base_documents & chunk_revisions")
        return
    with target_engine.begin() as conn:
        if _table_exists(conn, dialect, "knowledge_base_documents"):
            conn.execute(text("DROP INDEX IF EXISTS idx_kb_documents_work_id"))
            for col_name, _, _ in DOC_ADDED_COLUMNS:
                if _column_exists(conn, dialect, "knowledge_base_documents", col_name):
                    try:
                        conn.execute(text(f"ALTER TABLE knowledge_base_documents DROP COLUMN IF EXISTS {col_name}" if dialect == "postgresql" else f"ALTER TABLE knowledge_base_documents DROP COLUMN {col_name}"))
                    except Exception:
                        pass
        if _table_exists(conn, dialect, "chunk_revisions"):
            conn.execute(text("DROP INDEX IF EXISTS idx_chunk_rev_kb_doc_page"))
            for col_name, _, _ in CHUNK_ADDED_COLUMNS:
                if _column_exists(conn, dialect, "chunk_revisions", col_name):
                    try:
                        conn.execute(text(f"ALTER TABLE chunk_revisions DROP COLUMN IF EXISTS {col_name}" if dialect == "postgresql" else f"ALTER TABLE chunk_revisions DROP COLUMN {col_name}"))
                    except Exception:
                        pass


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Migrate WP2 chunk provenance and frontmatter columns.")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--database-url", default="")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args(argv)

    db_url = _resolve_db_url(args.database_url)
    print(f"database url: {_safe_db_url(db_url)}")
    target_engine = create_engine(db_url, future=True)
    if args.action == "migrate":
        migrate(target_engine, dry_run=args.dry_run)
        print("MIGRATE_CHUNK_PROVENANCE_AND_FRONTMATTER_MIGRATE_OK")
    else:
        rollback(target_engine, dry_run=args.dry_run)
        print("MIGRATE_CHUNK_PROVENANCE_AND_FRONTMATTER_ROLLBACK_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
