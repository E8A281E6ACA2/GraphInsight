#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for admin_parser_engines + builtin-native-default seed (Case #26)."""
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

PARSER_ENGINES_TABLE = "admin_parser_engines"
BUILTIN_ENGINE_UID = "builtin-native-default"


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
        raise RuntimeError(f"unsupported dialect for migrate_parser_engines: {name}")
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


def _pg_constraint_definition(conn, table_name: str, cname: str) -> str | None:
    row = conn.execute(
        text(
            """
            SELECT pg_get_constraintdef(c.oid)
            FROM pg_constraint c
            JOIN pg_class t ON t.oid = c.conrelid
            JOIN pg_namespace n ON n.oid = t.relnamespace
            WHERE n.nspname = 'public' AND t.relname = :tbl AND c.conname = :cname
            LIMIT 1
            """
        ),
        {"tbl": table_name, "cname": cname},
    ).fetchone()
    return str(row[0]) if row and row[0] is not None else None


def _ensure_pg_constraint(conn, table_name: str, cname: str, cdef: str) -> None:
    if not _pg_constraint_exists(conn, table_name, cname):
        conn.execute(text(f"ALTER TABLE public.{table_name} ADD CONSTRAINT {cname} {cdef}"))


def _sync_pg_provider_constraint(conn, table_name: str, cname: str, cdef: str) -> None:
    existing = _pg_constraint_definition(conn, table_name, cname)
    if existing is None:
        conn.execute(text(f"ALTER TABLE public.{table_name} ADD CONSTRAINT {cname} {cdef}"))
        return
    if "paddleocr_vl" not in existing:
        conn.execute(text(f"ALTER TABLE public.{table_name} DROP CONSTRAINT {cname}"))
        conn.execute(text(f"ALTER TABLE public.{table_name} ADD CONSTRAINT {cname} {cdef}"))


def _seed_builtin_engine(conn, dialect: str) -> None:
    tbl = f"public.{PARSER_ENGINES_TABLE}" if dialect == "postgresql" else PARSER_ENGINES_TABLE
    existing = conn.execute(
        text(f"SELECT 1 FROM {tbl} WHERE engine_uid = :uid LIMIT 1"),
        {"uid": BUILTIN_ENGINE_UID},
    ).fetchone()
    if existing is not None:
        return
    default_exists = conn.execute(
        text(f"SELECT 1 FROM {tbl} WHERE is_default = TRUE AND deleted_at IS NULL LIMIT 1")
        if dialect == "postgresql"
        else text(f"SELECT 1 FROM {tbl} WHERE is_default = 1 AND deleted_at IS NULL LIMIT 1")
    ).fetchone()
    is_def = False if default_exists is not None else True
    if dialect == "postgresql":
        conn.execute(
            text(
                f"""
                INSERT INTO public.{PARSER_ENGINES_TABLE} (
                    engine_uid, name, provider, deployment_mode, base_url, endpoint_path,
                    api_key_masked, supported_extensions_json, fallback_policy, timeout_seconds,
                    extra_config_json, is_builtin, is_default, is_enabled, last_health_status, last_health_version
                ) VALUES (
                    :uid, 'GraphInsight Builtin Native', 'native', 'builtin', '', '',
                    '', '["pdf","docx","md","txt"]', 'fallback_native', 120,
                    '{{}}', TRUE, :is_def, TRUE, 'healthy', 'native-v1'
                )
                """
            ),
            {"uid": BUILTIN_ENGINE_UID, "is_def": is_def},
        )
    else:
        conn.execute(
            text(
                f"""
                INSERT INTO {PARSER_ENGINES_TABLE} (
                    engine_uid, name, provider, deployment_mode, base_url, endpoint_path,
                    api_key_masked, supported_extensions_json, fallback_policy, timeout_seconds,
                    extra_config_json, is_builtin, is_default, is_enabled, last_health_status, last_health_version
                ) VALUES (
                    :uid, 'GraphInsight Builtin Native', 'native', 'builtin', '', '',
                    '', '["pdf","docx","md","txt"]', 'fallback_native', 120,
                    '{{}}', 1, :is_def, 1, 'healthy', 'native-v1'
                )
                """
            ),
            {"uid": BUILTIN_ENGINE_UID, "is_def": 1 if is_def else 0},
        )


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        if not _table_exists(conn, dialect, PARSER_ENGINES_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{PARSER_ENGINES_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        engine_uid VARCHAR(64) NOT NULL,
                        name VARCHAR(128) NOT NULL,
                        provider VARCHAR(32) NOT NULL,
                        deployment_mode VARCHAR(32) NOT NULL,
                        base_url VARCHAR(512) NOT NULL DEFAULT '',
                        endpoint_path VARCHAR(128) NOT NULL DEFAULT '/file_parse',
                        api_key_encrypted TEXT NULL,
                        api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
                        supported_extensions_json TEXT NOT NULL DEFAULT '["pdf","docx","md","txt"]',
                        fallback_policy VARCHAR(32) NOT NULL DEFAULT 'fallback_native',
                        timeout_seconds INTEGER NOT NULL DEFAULT 120,
                        extra_config_json TEXT NOT NULL DEFAULT '{{}}',
                        is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
                        is_default BOOLEAN NOT NULL DEFAULT FALSE,
                        is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
                        last_health_status VARCHAR(24) NULL,
                        last_health_version VARCHAR(64) NULL,
                        last_health_checked_at TIMESTAMPTZ NULL,
                        last_health_error TEXT NULL,
                        deleted_at TIMESTAMPTZ NULL,
                        created_by INTEGER NULL,
                        updated_by INTEGER NULL,
                        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_admin_parser_engines_uid UNIQUE (engine_uid),
                        CONSTRAINT ck_admin_parser_engines_provider CHECK (provider IN ('native', 'mineru', 'doc2x', 'docreader', 'vlm_ocr', 'paddleocr_vl', 'markitdown', 'asr')),
                        CONSTRAINT ck_admin_parser_engines_mode CHECK (deployment_mode IN ('builtin', 'local_self_hosted', 'cloud_api')),
                        CONSTRAINT ck_admin_parser_engines_fallback CHECK (fallback_policy IN ('fallback_native', 'strict_fail')),
                        CONSTRAINT ck_admin_parser_engines_timeout CHECK (timeout_seconds >= 5 AND timeout_seconds <= 600),
                        CONSTRAINT ck_admin_parser_engines_health CHECK (last_health_status IS NULL OR last_health_status IN ('healthy', 'degraded', 'unreachable', 'error'))
                    )
                    """
                )
            )
            print(f"created table {PARSER_ENGINES_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, PARSER_ENGINES_TABLE, "uq_admin_parser_engines_uid", "UNIQUE (engine_uid)")
        _sync_pg_provider_constraint(
            conn,
            PARSER_ENGINES_TABLE,
            "ck_admin_parser_engines_provider",
            "CHECK (provider IN ('native', 'mineru', 'doc2x', 'docreader', 'vlm_ocr', 'paddleocr_vl', 'markitdown', 'asr'))",
        )
        _ensure_pg_constraint(conn, PARSER_ENGINES_TABLE, "ck_admin_parser_engines_mode", "CHECK (deployment_mode IN ('builtin', 'local_self_hosted', 'cloud_api'))")
        _ensure_pg_constraint(conn, PARSER_ENGINES_TABLE, "ck_admin_parser_engines_fallback", "CHECK (fallback_policy IN ('fallback_native', 'strict_fail'))")
        _ensure_pg_constraint(conn, PARSER_ENGINES_TABLE, "ck_admin_parser_engines_timeout", "CHECK (timeout_seconds >= 5 AND timeout_seconds <= 600)")
        _ensure_pg_constraint(conn, PARSER_ENGINES_TABLE, "ck_admin_parser_engines_health", "CHECK (last_health_status IS NULL OR last_health_status IN ('healthy', 'degraded', 'unreachable', 'error'))")
        conn.execute(
            text(
                f"CREATE UNIQUE INDEX IF NOT EXISTS uq_admin_parser_engines_active_name "
                f"ON public.{PARSER_ENGINES_TABLE} (name) WHERE deleted_at IS NULL"
            )
        )
        conn.execute(
            text(
                f"CREATE UNIQUE INDEX IF NOT EXISTS uq_admin_parser_engines_single_default "
                f"ON public.{PARSER_ENGINES_TABLE} (is_default) WHERE is_default = true AND deleted_at IS NULL"
            )
        )
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_admin_parser_engines_provider_mode "
                f"ON public.{PARSER_ENGINES_TABLE} (provider, deployment_mode, deleted_at)"
            )
        )
        _seed_builtin_engine(conn, dialect)
        return

    # SQLite dialect
    if not _table_exists(conn, dialect, PARSER_ENGINES_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {PARSER_ENGINES_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    engine_uid VARCHAR(64) NOT NULL,
                    name VARCHAR(128) NOT NULL,
                    provider VARCHAR(32) NOT NULL,
                    deployment_mode VARCHAR(32) NOT NULL,
                    base_url VARCHAR(512) NOT NULL DEFAULT '',
                    endpoint_path VARCHAR(128) NOT NULL DEFAULT '/file_parse',
                    api_key_encrypted TEXT NULL,
                    api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
                    supported_extensions_json TEXT NOT NULL DEFAULT '["pdf","docx","md","txt"]',
                    fallback_policy VARCHAR(32) NOT NULL DEFAULT 'fallback_native',
                    timeout_seconds INTEGER NOT NULL DEFAULT 120,
                    extra_config_json TEXT NOT NULL DEFAULT '{{}}',
                    is_builtin BOOLEAN NOT NULL DEFAULT 0,
                    is_default BOOLEAN NOT NULL DEFAULT 0,
                    is_enabled BOOLEAN NOT NULL DEFAULT 1,
                    last_health_status VARCHAR(24) NULL,
                    last_health_version VARCHAR(64) NULL,
                    last_health_checked_at DATETIME NULL,
                    last_health_error TEXT NULL,
                    deleted_at DATETIME NULL,
                    created_by INTEGER NULL,
                    updated_by INTEGER NULL,
                    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_admin_parser_engines_uid UNIQUE (engine_uid),
                    CONSTRAINT ck_admin_parser_engines_provider CHECK (provider IN ('native', 'mineru', 'doc2x', 'docreader', 'vlm_ocr', 'paddleocr_vl', 'markitdown', 'asr')),
                    CONSTRAINT ck_admin_parser_engines_mode CHECK (deployment_mode IN ('builtin', 'local_self_hosted', 'cloud_api')),
                    CONSTRAINT ck_admin_parser_engines_fallback CHECK (fallback_policy IN ('fallback_native', 'strict_fail')),
                    CONSTRAINT ck_admin_parser_engines_timeout CHECK (timeout_seconds >= 5 AND timeout_seconds <= 600),
                    CONSTRAINT ck_admin_parser_engines_health CHECK (last_health_status IS NULL OR last_health_status IN ('healthy', 'degraded', 'unreachable', 'error'))
                )
                """
            )
        )
    conn.execute(
        text(
            f"CREATE UNIQUE INDEX IF NOT EXISTS uq_admin_parser_engines_active_name "
            f"ON {PARSER_ENGINES_TABLE} (name) WHERE deleted_at IS NULL"
        )
    )
    conn.execute(
        text(
            f"CREATE UNIQUE INDEX IF NOT EXISTS uq_admin_parser_engines_single_default "
            f"ON {PARSER_ENGINES_TABLE} (is_default) WHERE is_default = 1 AND deleted_at IS NULL"
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS idx_admin_parser_engines_provider_mode "
            f"ON {PARSER_ENGINES_TABLE} (provider, deployment_mode, deleted_at)"
        )
    )
    _seed_builtin_engine(conn, dialect)


def _run_rollback(conn, dialect: str) -> None:
    if dialect == "postgresql":
        for idx in (
            "public.idx_admin_parser_engines_provider_mode",
            "public.uq_admin_parser_engines_single_default",
            "public.uq_admin_parser_engines_active_name",
        ):
            conn.execute(text(f"DROP INDEX IF EXISTS {idx}"))
        conn.execute(text(f"DROP TABLE IF EXISTS public.{PARSER_ENGINES_TABLE} CASCADE"))
    else:
        for idx in (
            "idx_admin_parser_engines_provider_mode",
            "uq_admin_parser_engines_single_default",
            "uq_admin_parser_engines_active_name",
        ):
            conn.execute(text(f"DROP INDEX IF EXISTS {idx}"))
        conn.execute(text(f"DROP TABLE IF EXISTS {PARSER_ENGINES_TABLE}"))
    print("dropped admin_parser_engines")


def _print_status(target_engine) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.connect() as conn:
        exists = _table_exists(conn, dialect, PARSER_ENGINES_TABLE)
        seeded = False
        if exists:
            tbl = f"public.{PARSER_ENGINES_TABLE}" if dialect == "postgresql" else PARSER_ENGINES_TABLE
            seeded = conn.execute(text(f"SELECT 1 FROM {tbl} WHERE engine_uid = :uid LIMIT 1"), {"uid": BUILTIN_ENGINE_UID}).fetchone() is not None
    print(f"status[{dialect}]: admin_parser_engines={exists} builtin_seeded={seeded}")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
        else:
            _run_rollback(conn, dialect)


def main() -> int:
    parser = argparse.ArgumentParser(description="Migrate admin_parser_engines")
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
                print(f"plan[migrate:{dialect}]: ensure {PARSER_ENGINES_TABLE} + seed {BUILTIN_ENGINE_UID}")
            else:
                print(f"plan[rollback:{dialect}]: drop {PARSER_ENGINES_TABLE}")
            return 0
        _run(engine, action)
    finally:
        engine.dispose()

    print(f"MIGRATE_PARSER_ENGINES_{action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
