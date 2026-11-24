#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for mcp_servers and mcp_tools (Case #21)."""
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

MCP_SERVERS_TABLE = "mcp_servers"
MCP_TOOLS_TABLE = "mcp_tools"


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
        raise RuntimeError(f"unsupported dialect for migrate_mcp_registry: {name}")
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


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        if not _table_exists(conn, dialect, MCP_SERVERS_TABLE):
            conn.execute(
                text(
                    """
                    CREATE TABLE public.mcp_servers (
                        id BIGSERIAL PRIMARY KEY,
                        server_uid VARCHAR(64) NOT NULL,
                        name VARCHAR(128) NOT NULL,
                        description TEXT NOT NULL DEFAULT '',
                        transport VARCHAR(32) NOT NULL,
                        endpoint_url VARCHAR(512) NOT NULL DEFAULT '',
                        command_json TEXT NOT NULL DEFAULT '[]',
                        auth_headers_encrypted TEXT NOT NULL DEFAULT '',
                        auth_headers_masked_json TEXT NOT NULL DEFAULT '{}',
                        has_auth_headers BOOLEAN NOT NULL DEFAULT FALSE,
                        is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
                        timeout_seconds INTEGER NOT NULL DEFAULT 15,
                        allow_private_hosts BOOLEAN NOT NULL DEFAULT FALSE,
                        last_sync_status VARCHAR(32),
                        last_sync_error TEXT,
                        last_synced_at TIMESTAMPTZ,
                        created_by INTEGER,
                        updated_by INTEGER,
                        created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        CONSTRAINT uq_mcp_servers_uid UNIQUE (server_uid),
                        CONSTRAINT ck_mcp_servers_transport CHECK (transport IN ('sse', 'streamable_http', 'stdio')),
                        CONSTRAINT ck_mcp_servers_timeout CHECK (timeout_seconds >= 1 AND timeout_seconds <= 60),
                        CONSTRAINT ck_mcp_servers_sync_status CHECK (
                            last_sync_status IS NULL OR last_sync_status IN ('success', 'failed', 'timeout', 'unreachable')
                        )
                    )
                    """
                )
            )
            print(f"created table {MCP_SERVERS_TABLE} (postgresql)")
        for cname, csql in (
            ("uq_mcp_servers_uid", "UNIQUE (server_uid)"),
            ("ck_mcp_servers_transport", "CHECK (transport IN ('sse', 'streamable_http', 'stdio'))"),
            ("ck_mcp_servers_timeout", "CHECK (timeout_seconds >= 1 AND timeout_seconds <= 60)"),
            (
                "ck_mcp_servers_sync_status",
                "CHECK (last_sync_status IS NULL OR last_sync_status IN ('success', 'failed', 'timeout', 'unreachable'))",
            ),
        ):
            if not _pg_constraint_exists(conn, MCP_SERVERS_TABLE, cname):
                conn.execute(text(f"ALTER TABLE public.{MCP_SERVERS_TABLE} ADD CONSTRAINT {cname} {csql}"))
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_mcp_servers_transport_enabled "
                f"ON public.{MCP_SERVERS_TABLE} (transport, is_enabled)"
            )
        )

        if not _table_exists(conn, dialect, MCP_TOOLS_TABLE):
            conn.execute(
                text(
                    """
                    CREATE TABLE public.mcp_tools (
                        id BIGSERIAL PRIMARY KEY,
                        tool_uid VARCHAR(64) NOT NULL,
                        server_id BIGINT NOT NULL REFERENCES public.mcp_servers(id) ON DELETE CASCADE,
                        server_uid VARCHAR(64) NOT NULL,
                        tool_name VARCHAR(128) NOT NULL,
                        description TEXT NOT NULL DEFAULT '',
                        input_schema_json TEXT NOT NULL DEFAULT '{}',
                        permission_mode VARCHAR(32) NOT NULL DEFAULT 'read_only',
                        is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
                        created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        CONSTRAINT uq_mcp_tools_uid UNIQUE (tool_uid),
                        CONSTRAINT uq_mcp_tools_server_name UNIQUE (server_id, tool_name),
                        CONSTRAINT ck_mcp_tools_permission_mode CHECK (
                            permission_mode IN ('read_only', 'confirm_before_write', 'auto')
                        )
                    )
                    """
                )
            )
            print(f"created table {MCP_TOOLS_TABLE} (postgresql)")
        for cname, csql in (
            ("uq_mcp_tools_uid", "UNIQUE (tool_uid)"),
            ("uq_mcp_tools_server_name", "UNIQUE (server_id, tool_name)"),
            (
                "ck_mcp_tools_permission_mode",
                "CHECK (permission_mode IN ('read_only', 'confirm_before_write', 'auto'))",
            ),
        ):
            if not _pg_constraint_exists(conn, MCP_TOOLS_TABLE, cname):
                conn.execute(text(f"ALTER TABLE public.{MCP_TOOLS_TABLE} ADD CONSTRAINT {cname} {csql}"))
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_mcp_tools_server_enabled "
                f"ON public.{MCP_TOOLS_TABLE} (server_uid, is_enabled)"
            )
        )
    else:
        conn.execute(text("PRAGMA foreign_keys = ON"))
        if not _table_exists(conn, dialect, MCP_SERVERS_TABLE):
            conn.execute(
                text(
                    """
                    CREATE TABLE mcp_servers (
                        id INTEGER PRIMARY KEY AUTOINCREMENT,
                        server_uid VARCHAR(64) NOT NULL,
                        name VARCHAR(128) NOT NULL,
                        description TEXT NOT NULL DEFAULT '',
                        transport VARCHAR(32) NOT NULL,
                        endpoint_url VARCHAR(512) NOT NULL DEFAULT '',
                        command_json TEXT NOT NULL DEFAULT '[]',
                        auth_headers_encrypted TEXT NOT NULL DEFAULT '',
                        auth_headers_masked_json TEXT NOT NULL DEFAULT '{}',
                        has_auth_headers BOOLEAN NOT NULL DEFAULT 0,
                        is_enabled BOOLEAN NOT NULL DEFAULT 1,
                        timeout_seconds INTEGER NOT NULL DEFAULT 15,
                        allow_private_hosts BOOLEAN NOT NULL DEFAULT 0,
                        last_sync_status VARCHAR(32),
                        last_sync_error TEXT,
                        last_synced_at DATETIME,
                        created_by INTEGER,
                        updated_by INTEGER,
                        created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        CONSTRAINT uq_mcp_servers_uid UNIQUE (server_uid),
                        CONSTRAINT ck_mcp_servers_transport CHECK (transport IN ('sse', 'streamable_http', 'stdio')),
                        CONSTRAINT ck_mcp_servers_timeout CHECK (timeout_seconds >= 1 AND timeout_seconds <= 60),
                        CONSTRAINT ck_mcp_servers_sync_status CHECK (
                            last_sync_status IS NULL OR last_sync_status IN ('success', 'failed', 'timeout', 'unreachable')
                        )
                    )
                    """
                )
            )
            print(f"created table {MCP_SERVERS_TABLE} (sqlite)")
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_mcp_servers_transport_enabled "
                f"ON {MCP_SERVERS_TABLE} (transport, is_enabled)"
            )
        )

        if not _table_exists(conn, dialect, MCP_TOOLS_TABLE):
            conn.execute(
                text(
                    """
                    CREATE TABLE mcp_tools (
                        id INTEGER PRIMARY KEY AUTOINCREMENT,
                        tool_uid VARCHAR(64) NOT NULL,
                        server_id INTEGER NOT NULL REFERENCES mcp_servers(id) ON DELETE CASCADE,
                        server_uid VARCHAR(64) NOT NULL,
                        tool_name VARCHAR(128) NOT NULL,
                        description TEXT NOT NULL DEFAULT '',
                        input_schema_json TEXT NOT NULL DEFAULT '{}',
                        permission_mode VARCHAR(32) NOT NULL DEFAULT 'read_only',
                        is_enabled BOOLEAN NOT NULL DEFAULT 1,
                        created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                        CONSTRAINT uq_mcp_tools_uid UNIQUE (tool_uid),
                        CONSTRAINT uq_mcp_tools_server_name UNIQUE (server_id, tool_name),
                        CONSTRAINT ck_mcp_tools_permission_mode CHECK (
                            permission_mode IN ('read_only', 'confirm_before_write', 'auto')
                        )
                    )
                    """
                )
            )
            print(f"created table {MCP_TOOLS_TABLE} (sqlite)")
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_mcp_tools_server_enabled "
                f"ON {MCP_TOOLS_TABLE} (server_uid, is_enabled)"
            )
        )


def _run_rollback(conn, dialect: str) -> None:
    # ADV-17A-05: Strict child-first drop order (mcp_tools -> mcp_servers)
    if dialect == "postgresql":
        conn.execute(text("DROP INDEX IF EXISTS public.idx_mcp_tools_server_enabled"))
        conn.execute(text(f"DROP TABLE IF EXISTS public.{MCP_TOOLS_TABLE}"))
        conn.execute(text("DROP INDEX IF EXISTS public.idx_mcp_servers_transport_enabled"))
        conn.execute(text(f"DROP TABLE IF EXISTS public.{MCP_SERVERS_TABLE}"))
    else:
        conn.execute(text("DROP INDEX IF EXISTS idx_mcp_tools_server_enabled"))
        conn.execute(text(f"DROP TABLE IF EXISTS {MCP_TOOLS_TABLE}"))
        conn.execute(text("DROP INDEX IF EXISTS idx_mcp_servers_transport_enabled"))
        conn.execute(text(f"DROP TABLE IF EXISTS {MCP_SERVERS_TABLE}"))
    print("dropped mcp_tools and mcp_servers (child-first)")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
        else:
            _run_rollback(conn, dialect)


def main() -> int:
    parser = argparse.ArgumentParser(description="Migrate mcp_servers & mcp_tools")
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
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
        if args.dry_run:
            if action == "migrate":
                print(f"plan[migrate:{dialect}]: ensure mcp_servers, mcp_tools, constraints, and indexes")
            else:
                print(f"plan[rollback:{dialect}]: drop mcp_tools then mcp_servers")
            return 0
        _run(engine, action)
    finally:
        engine.dispose()

    print(f"MIGRATE_MCP_REGISTRY_{action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
