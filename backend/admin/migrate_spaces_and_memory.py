#!/usr/bin/env python3
"""Reversible PG16/SQLite migration for shared_spaces, space_members, space_invites, space_resources, user_memories (Case #25)."""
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

SHARED_SPACES_TABLE = "shared_spaces"
SPACE_MEMBERS_TABLE = "space_members"
SPACE_INVITES_TABLE = "space_invites"
SPACE_RESOURCES_TABLE = "space_resources"
USER_MEMORIES_TABLE = "user_memories"
ALL_TABLES = (
    SHARED_SPACES_TABLE,
    SPACE_MEMBERS_TABLE,
    SPACE_INVITES_TABLE,
    SPACE_RESOURCES_TABLE,
    USER_MEMORIES_TABLE,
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
        raise RuntimeError(f"unsupported dialect for migrate_spaces_and_memory: {name}")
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
        if not _table_exists(conn, dialect, SHARED_SPACES_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{SHARED_SPACES_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        space_uid VARCHAR(64) NOT NULL,
                        name VARCHAR(128) NOT NULL,
                        description TEXT NOT NULL DEFAULT '',
                        owner_user_id INTEGER NOT NULL,
                        owner_subject VARCHAR(255) NOT NULL DEFAULT '',
                        is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
                        deleted_at TIMESTAMPTZ NULL,
                        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_shared_spaces_uid UNIQUE (space_uid)
                    )
                    """
                )
            )
            print(f"created table {SHARED_SPACES_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, SHARED_SPACES_TABLE, "uq_shared_spaces_uid", "UNIQUE (space_uid)")
        conn.execute(
            text(
                f"CREATE UNIQUE INDEX IF NOT EXISTS uq_shared_spaces_active_owner_name "
                f"ON public.{SHARED_SPACES_TABLE} (owner_user_id, name) WHERE deleted_at IS NULL"
            )
        )

        if not _table_exists(conn, dialect, SPACE_MEMBERS_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{SPACE_MEMBERS_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        member_uid VARCHAR(64) NOT NULL,
                        space_uid VARCHAR(64) NOT NULL,
                        user_id INTEGER NOT NULL,
                        user_subject VARCHAR(255) NOT NULL DEFAULT '',
                        role VARCHAR(24) NOT NULL DEFAULT 'viewer',
                        status VARCHAR(24) NOT NULL DEFAULT 'active',
                        grant_version BIGINT NOT NULL DEFAULT 1,
                        invited_by INTEGER NULL,
                        revoked_by INTEGER NULL,
                        revoked_at TIMESTAMPTZ NULL,
                        joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_space_members_uid UNIQUE (member_uid),
                        CONSTRAINT uq_space_members_space_user UNIQUE (space_uid, user_id),
                        CONSTRAINT ck_space_members_role CHECK (role IN ('owner', 'contributor', 'viewer')),
                        CONSTRAINT ck_space_members_status CHECK (status IN ('active', 'revoked'))
                    )
                    """
                )
            )
            print(f"created table {SPACE_MEMBERS_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, SPACE_MEMBERS_TABLE, "uq_space_members_uid", "UNIQUE (member_uid)")
        _ensure_pg_constraint(conn, SPACE_MEMBERS_TABLE, "uq_space_members_space_user", "UNIQUE (space_uid, user_id)")
        _ensure_pg_constraint(conn, SPACE_MEMBERS_TABLE, "ck_space_members_role", "CHECK (role IN ('owner', 'contributor', 'viewer'))")
        _ensure_pg_constraint(conn, SPACE_MEMBERS_TABLE, "ck_space_members_status", "CHECK (status IN ('active', 'revoked'))")
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_space_members_user_active "
                f"ON public.{SPACE_MEMBERS_TABLE} (user_id, status)"
            )
        )

        if not _table_exists(conn, dialect, SPACE_INVITES_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{SPACE_INVITES_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        invite_uid VARCHAR(64) NOT NULL,
                        space_uid VARCHAR(64) NOT NULL,
                        code_prefix VARCHAR(24) NOT NULL,
                        code_hash VARCHAR(64) NOT NULL,
                        role VARCHAR(24) NOT NULL DEFAULT 'viewer',
                        max_uses INTEGER NOT NULL DEFAULT 10,
                        used_count INTEGER NOT NULL DEFAULT 0,
                        expires_at TIMESTAMPTZ NULL,
                        revoked_at TIMESTAMPTZ NULL,
                        created_by INTEGER NULL,
                        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_space_invites_uid UNIQUE (invite_uid),
                        CONSTRAINT uq_space_invites_code_hash UNIQUE (code_hash),
                        CONSTRAINT ck_space_invites_role CHECK (role IN ('contributor', 'viewer')),
                        CONSTRAINT ck_space_invites_max_uses CHECK (max_uses >= 1 AND max_uses <= 1000),
                        CONSTRAINT ck_space_invites_used_count CHECK (used_count >= 0)
                    )
                    """
                )
            )
            print(f"created table {SPACE_INVITES_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, SPACE_INVITES_TABLE, "uq_space_invites_uid", "UNIQUE (invite_uid)")
        _ensure_pg_constraint(conn, SPACE_INVITES_TABLE, "uq_space_invites_code_hash", "UNIQUE (code_hash)")
        _ensure_pg_constraint(conn, SPACE_INVITES_TABLE, "ck_space_invites_role", "CHECK (role IN ('contributor', 'viewer'))")
        _ensure_pg_constraint(conn, SPACE_INVITES_TABLE, "ck_space_invites_max_uses", "CHECK (max_uses >= 1 AND max_uses <= 1000)")
        _ensure_pg_constraint(conn, SPACE_INVITES_TABLE, "ck_space_invites_used_count", "CHECK (used_count >= 0)")
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_space_invites_space_active "
                f"ON public.{SPACE_INVITES_TABLE} (space_uid, revoked_at)"
            )
        )

        if not _table_exists(conn, dialect, SPACE_RESOURCES_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{SPACE_RESOURCES_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        resource_uid VARCHAR(64) NOT NULL,
                        space_uid VARCHAR(64) NOT NULL,
                        resource_type VARCHAR(24) NOT NULL,
                        resource_id VARCHAR(64) NOT NULL,
                        access_level VARCHAR(24) NOT NULL DEFAULT 'read',
                        shared_by INTEGER NULL,
                        deleted_at TIMESTAMPTZ NULL,
                        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_space_resources_uid UNIQUE (resource_uid),
                        CONSTRAINT ck_space_resources_type CHECK (resource_type IN ('kb', 'agent')),
                        CONSTRAINT ck_space_resources_access CHECK (access_level IN ('read', 'contribute'))
                    )
                    """
                )
            )
            print(f"created table {SPACE_RESOURCES_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, SPACE_RESOURCES_TABLE, "uq_space_resources_uid", "UNIQUE (resource_uid)")
        _ensure_pg_constraint(conn, SPACE_RESOURCES_TABLE, "ck_space_resources_type", "CHECK (resource_type IN ('kb', 'agent'))")
        _ensure_pg_constraint(conn, SPACE_RESOURCES_TABLE, "ck_space_resources_access", "CHECK (access_level IN ('read', 'contribute'))")
        conn.execute(
            text(
                f"CREATE UNIQUE INDEX IF NOT EXISTS uq_space_resources_active_unique "
                f"ON public.{SPACE_RESOURCES_TABLE} (space_uid, resource_type, resource_id) WHERE deleted_at IS NULL"
            )
        )

        if not _table_exists(conn, dialect, USER_MEMORIES_TABLE):
            conn.execute(
                text(
                    f"""
                    CREATE TABLE public.{USER_MEMORIES_TABLE} (
                        id BIGSERIAL PRIMARY KEY,
                        memory_uid VARCHAR(64) NOT NULL,
                        user_id INTEGER NOT NULL,
                        user_subject VARCHAR(255) NOT NULL DEFAULT '',
                        kb_id VARCHAR(64) NULL,
                        session_uid VARCHAR(64) NULL,
                        category VARCHAR(32) NOT NULL DEFAULT 'fact',
                        title VARCHAR(255) NOT NULL,
                        content TEXT NOT NULL,
                        confidence INTEGER NOT NULL DEFAULT 80,
                        status VARCHAR(24) NOT NULL DEFAULT 'pending_review',
                        source VARCHAR(32) NOT NULL DEFAULT 'manual',
                        deleted_at TIMESTAMPTZ NULL,
                        approved_at TIMESTAMPTZ NULL,
                        archived_at TIMESTAMPTZ NULL,
                        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
                        CONSTRAINT uq_user_memories_uid UNIQUE (memory_uid),
                        CONSTRAINT ck_user_memories_category CHECK (category IN ('preference', 'fact', 'project_context', 'workflow')),
                        CONSTRAINT ck_user_memories_confidence CHECK (confidence >= 0 AND confidence <= 100),
                        CONSTRAINT ck_user_memories_status CHECK (status IN ('pending_review', 'active', 'archived')),
                        CONSTRAINT ck_user_memories_source CHECK (source IN ('manual', 'extracted'))
                    )
                    """
                )
            )
            print(f"created table {USER_MEMORIES_TABLE} (postgresql)")
        _ensure_pg_constraint(conn, USER_MEMORIES_TABLE, "uq_user_memories_uid", "UNIQUE (memory_uid)")
        _ensure_pg_constraint(conn, USER_MEMORIES_TABLE, "ck_user_memories_category", "CHECK (category IN ('preference', 'fact', 'project_context', 'workflow'))")
        _ensure_pg_constraint(conn, USER_MEMORIES_TABLE, "ck_user_memories_confidence", "CHECK (confidence >= 0 AND confidence <= 100)")
        _ensure_pg_constraint(conn, USER_MEMORIES_TABLE, "ck_user_memories_status", "CHECK (status IN ('pending_review', 'active', 'archived'))")
        _ensure_pg_constraint(conn, USER_MEMORIES_TABLE, "ck_user_memories_source", "CHECK (source IN ('manual', 'extracted'))")
        conn.execute(
            text(
                f"CREATE INDEX IF NOT EXISTS idx_user_memories_user_status "
                f"ON public.{USER_MEMORIES_TABLE} (user_id, status, deleted_at)"
            )
        )
        return

    # SQLite dialect
    if not _table_exists(conn, dialect, SHARED_SPACES_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {SHARED_SPACES_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    space_uid VARCHAR(64) NOT NULL,
                    name VARCHAR(128) NOT NULL,
                    description TEXT NOT NULL DEFAULT '',
                    owner_user_id INTEGER NOT NULL,
                    owner_subject VARCHAR(255) NOT NULL DEFAULT '',
                    is_enabled BOOLEAN NOT NULL DEFAULT 1,
                    deleted_at DATETIME NULL,
                    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_shared_spaces_uid UNIQUE (space_uid)
                )
                """
            )
        )
    conn.execute(
        text(
            f"CREATE UNIQUE INDEX IF NOT EXISTS uq_shared_spaces_active_owner_name "
            f"ON {SHARED_SPACES_TABLE} (owner_user_id, name) WHERE deleted_at IS NULL"
        )
    )

    if not _table_exists(conn, dialect, SPACE_MEMBERS_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {SPACE_MEMBERS_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    member_uid VARCHAR(64) NOT NULL,
                    space_uid VARCHAR(64) NOT NULL,
                    user_id INTEGER NOT NULL,
                    user_subject VARCHAR(255) NOT NULL DEFAULT '',
                    role VARCHAR(24) NOT NULL DEFAULT 'viewer',
                    status VARCHAR(24) NOT NULL DEFAULT 'active',
                    grant_version INTEGER NOT NULL DEFAULT 1,
                    invited_by INTEGER NULL,
                    revoked_by INTEGER NULL,
                    revoked_at DATETIME NULL,
                    joined_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_space_members_uid UNIQUE (member_uid),
                    CONSTRAINT uq_space_members_space_user UNIQUE (space_uid, user_id),
                    CONSTRAINT ck_space_members_role CHECK (role IN ('owner', 'contributor', 'viewer')),
                    CONSTRAINT ck_space_members_status CHECK (status IN ('active', 'revoked'))
                )
                """
            )
        )
    conn.execute(text(f"CREATE INDEX IF NOT EXISTS idx_space_members_user_active ON {SPACE_MEMBERS_TABLE} (user_id, status)"))

    if not _table_exists(conn, dialect, SPACE_INVITES_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {SPACE_INVITES_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    invite_uid VARCHAR(64) NOT NULL,
                    space_uid VARCHAR(64) NOT NULL,
                    code_prefix VARCHAR(24) NOT NULL,
                    code_hash VARCHAR(64) NOT NULL,
                    role VARCHAR(24) NOT NULL DEFAULT 'viewer',
                    max_uses INTEGER NOT NULL DEFAULT 10,
                    used_count INTEGER NOT NULL DEFAULT 0,
                    expires_at DATETIME NULL,
                    revoked_at DATETIME NULL,
                    created_by INTEGER NULL,
                    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_space_invites_uid UNIQUE (invite_uid),
                    CONSTRAINT uq_space_invites_code_hash UNIQUE (code_hash),
                    CONSTRAINT ck_space_invites_role CHECK (role IN ('contributor', 'viewer')),
                    CONSTRAINT ck_space_invites_max_uses CHECK (max_uses >= 1 AND max_uses <= 1000),
                    CONSTRAINT ck_space_invites_used_count CHECK (used_count >= 0)
                )
                """
            )
        )
    conn.execute(text(f"CREATE INDEX IF NOT EXISTS idx_space_invites_space_active ON {SPACE_INVITES_TABLE} (space_uid, revoked_at)"))

    if not _table_exists(conn, dialect, SPACE_RESOURCES_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {SPACE_RESOURCES_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    resource_uid VARCHAR(64) NOT NULL,
                    space_uid VARCHAR(64) NOT NULL,
                    resource_type VARCHAR(24) NOT NULL,
                    resource_id VARCHAR(64) NOT NULL,
                    access_level VARCHAR(24) NOT NULL DEFAULT 'read',
                    shared_by INTEGER NULL,
                    deleted_at DATETIME NULL,
                    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_space_resources_uid UNIQUE (resource_uid),
                    CONSTRAINT ck_space_resources_type CHECK (resource_type IN ('kb', 'agent')),
                    CONSTRAINT ck_space_resources_access CHECK (access_level IN ('read', 'contribute'))
                )
                """
            )
        )
    conn.execute(
        text(
            f"CREATE UNIQUE INDEX IF NOT EXISTS uq_space_resources_active_unique "
            f"ON {SPACE_RESOURCES_TABLE} (space_uid, resource_type, resource_id) WHERE deleted_at IS NULL"
        )
    )

    if not _table_exists(conn, dialect, USER_MEMORIES_TABLE):
        conn.execute(
            text(
                f"""
                CREATE TABLE {USER_MEMORIES_TABLE} (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    memory_uid VARCHAR(64) NOT NULL,
                    user_id INTEGER NOT NULL,
                    user_subject VARCHAR(255) NOT NULL DEFAULT '',
                    kb_id VARCHAR(64) NULL,
                    session_uid VARCHAR(64) NULL,
                    category VARCHAR(32) NOT NULL DEFAULT 'fact',
                    title VARCHAR(255) NOT NULL,
                    content TEXT NOT NULL,
                    confidence INTEGER NOT NULL DEFAULT 80,
                    status VARCHAR(24) NOT NULL DEFAULT 'pending_review',
                    source VARCHAR(32) NOT NULL DEFAULT 'manual',
                    deleted_at DATETIME NULL,
                    approved_at DATETIME NULL,
                    archived_at DATETIME NULL,
                    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    CONSTRAINT uq_user_memories_uid UNIQUE (memory_uid),
                    CONSTRAINT ck_user_memories_category CHECK (category IN ('preference', 'fact', 'project_context', 'workflow')),
                    CONSTRAINT ck_user_memories_confidence CHECK (confidence >= 0 AND confidence <= 100),
                    CONSTRAINT ck_user_memories_status CHECK (status IN ('pending_review', 'active', 'archived')),
                    CONSTRAINT ck_user_memories_source CHECK (source IN ('manual', 'extracted'))
                )
                """
            )
        )
    conn.execute(text(f"CREATE INDEX IF NOT EXISTS idx_user_memories_user_status ON {USER_MEMORIES_TABLE} (user_id, status, deleted_at)"))


def _run_rollback(conn, dialect: str) -> None:
    if dialect == "postgresql":
        for idx in (
            "public.idx_user_memories_user_status",
            "public.uq_space_resources_active_unique",
            "public.idx_space_invites_space_active",
            "public.idx_space_members_user_active",
            "public.uq_shared_spaces_active_owner_name",
        ):
            conn.execute(text(f"DROP INDEX IF EXISTS {idx}"))
        for tbl in (USER_MEMORIES_TABLE, SPACE_RESOURCES_TABLE, SPACE_INVITES_TABLE, SPACE_MEMBERS_TABLE, SHARED_SPACES_TABLE):
            conn.execute(text(f"DROP TABLE IF EXISTS public.{tbl} CASCADE"))
    else:
        for idx in (
            "idx_user_memories_user_status",
            "uq_space_resources_active_unique",
            "idx_space_invites_space_active",
            "idx_space_members_user_active",
            "uq_shared_spaces_active_owner_name",
        ):
            conn.execute(text(f"DROP INDEX IF EXISTS {idx}"))
        for tbl in (USER_MEMORIES_TABLE, SPACE_RESOURCES_TABLE, SPACE_INVITES_TABLE, SPACE_MEMBERS_TABLE, SHARED_SPACES_TABLE):
            conn.execute(text(f"DROP TABLE IF EXISTS {tbl}"))
    print("dropped user_memories, space_resources, space_invites, space_members, and shared_spaces")


def _print_status(target_engine) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.connect() as conn:
        states = {tbl: _table_exists(conn, dialect, tbl) for tbl in ALL_TABLES}
    summary = " ".join(f"{k}={v}" for k, v in states.items())
    print(f"status[{dialect}]: {summary}")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
        else:
            _run_rollback(conn, dialect)


def main() -> int:
    parser = argparse.ArgumentParser(description="Migrate shared_spaces, space_members, space_invites, space_resources, user_memories")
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
                print(f"plan[migrate:{dialect}]: ensure {', '.join(ALL_TABLES)}")
            else:
                print(f"plan[rollback:{dialect}]: drop {', '.join(reversed(ALL_TABLES))}")
            return 0
        _run(engine, action)
    finally:
        engine.dispose()

    print(f"MIGRATE_SPACES_AND_MEMORY_{action.upper()}_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
