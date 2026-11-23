"""
Dual-dialect reversible migration for chat_sessions and chat_messages (GI-WO-110.02).
"""
from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

from dotenv import find_dotenv, load_dotenv
from sqlalchemy import create_engine, text


backend_dir = Path(__file__).parent.parent
sys.path.insert(0, str(backend_dir))

from admin.database import ADMIN_DATABASE_URL, engine as default_engine  # noqa: E402

if not os.getenv("GRAPHINSIGHT_BACKEND_ENV_FILE", "").strip():
    load_dotenv(find_dotenv(), override=True)


CHAT_SESSIONS_TABLE = "chat_sessions"
CHAT_MESSAGES_TABLE = "chat_messages"

UQ_SESSIONS_UID = "uq_chat_sessions_uid"
CHK_SESSIONS_MSG_COUNT = "chk_chat_sessions_msg_count_nonneg"
IDX_SESSIONS_OWNER_UPDATED = "idx_chat_sessions_owner_updated"

UQ_MESSAGES_UID = "uq_chat_messages_uid"
UQ_MESSAGES_SESSION_SEQ = "uq_chat_messages_session_seq"
CHK_MESSAGES_ROLE = "chk_chat_messages_role"
CHK_MESSAGES_SEQ_POS = "chk_chat_messages_seq_pos"
IDX_MESSAGES_GENERATION = "idx_chat_messages_generation"

SESSIONS_CHECKS = (
    (CHK_SESSIONS_MSG_COUNT, "message_count >= 0"),
)

MESSAGES_CHECKS = (
    (CHK_MESSAGES_ROLE, "role IN ('user', 'assistant', 'system')"),
    (CHK_MESSAGES_SEQ_POS, "seq >= 1"),
)


def _safe_db_url(raw: str) -> str:
    if "@" not in raw:
        return raw
    left, right = raw.split("@", 1)
    if "://" in left and ":" in left.split("://", 1)[1]:
        prefix, account = left.split("://", 1)
        username = account.split(":", 1)[0]
        return f"{prefix}://{username}:****@{right}"
    return raw


def _dialect_name(target_engine) -> str:
    dialect = target_engine.dialect.name
    if dialect not in {"postgresql", "sqlite"}:
        raise RuntimeError(f"unsupported dialect: {dialect}")
    return dialect


def _table_exists(conn, dialect: str, table_name: str) -> bool:
    if dialect == "postgresql":
        row = conn.execute(
            text(
                """
                SELECT 1
                FROM information_schema.tables
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = :table_name
                LIMIT 1
                """
            ),
            {"table_name": table_name},
        ).scalar()
        return bool(row)
    row = conn.execute(
        text("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = :table_name LIMIT 1"),
        {"table_name": table_name},
    ).scalar()
    return bool(row)


def _pg_constraint_exists(conn, table_name: str, constraint_name: str) -> bool:
    row = conn.execute(
        text(
            """
            SELECT 1
            FROM pg_constraint con
            JOIN pg_class rel ON rel.oid = con.conrelid
            WHERE rel.relname = :table_name
              AND pg_table_is_visible(rel.oid)
              AND con.conname = :constraint_name
            LIMIT 1
            """
        ),
        {"table_name": table_name, "constraint_name": constraint_name},
    ).scalar()
    return bool(row)


def _ensure_pg_constraints(conn) -> None:
    if not _pg_constraint_exists(conn, CHAT_SESSIONS_TABLE, UQ_SESSIONS_UID):
        conn.execute(
            text(f"ALTER TABLE {CHAT_SESSIONS_TABLE} ADD CONSTRAINT {UQ_SESSIONS_UID} UNIQUE (session_uid)")
        )
    for cname, expr in SESSIONS_CHECKS:
        if not _pg_constraint_exists(conn, CHAT_SESSIONS_TABLE, cname):
            conn.execute(
                text(f"ALTER TABLE {CHAT_SESSIONS_TABLE} ADD CONSTRAINT {cname} CHECK ({expr})")
            )

    if not _pg_constraint_exists(conn, CHAT_MESSAGES_TABLE, UQ_MESSAGES_UID):
        conn.execute(
            text(f"ALTER TABLE {CHAT_MESSAGES_TABLE} ADD CONSTRAINT {UQ_MESSAGES_UID} UNIQUE (message_uid)")
        )
    if not _pg_constraint_exists(conn, CHAT_MESSAGES_TABLE, UQ_MESSAGES_SESSION_SEQ):
        conn.execute(
            text(
                f"ALTER TABLE {CHAT_MESSAGES_TABLE} ADD CONSTRAINT {UQ_MESSAGES_SESSION_SEQ} UNIQUE (session_id, seq)"
            )
        )
    for cname, expr in MESSAGES_CHECKS:
        if not _pg_constraint_exists(conn, CHAT_MESSAGES_TABLE, cname):
            conn.execute(
                text(f"ALTER TABLE {CHAT_MESSAGES_TABLE} ADD CONSTRAINT {cname} CHECK ({expr})")
            )


def _ensure_indexes(conn) -> None:
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {IDX_SESSIONS_OWNER_UPDATED} "
            f"ON {CHAT_SESSIONS_TABLE} (owner_user_id, archived, updated_at)"
        )
    )
    conn.execute(
        text(
            f"CREATE INDEX IF NOT EXISTS {IDX_MESSAGES_GENERATION} "
            f"ON {CHAT_MESSAGES_TABLE} (generation_id)"
        )
    )


def _print_plan(action: str, dialect: str) -> None:
    if action == "migrate":
        print(
            f"plan[migrate:{dialect}]: ensure {CHAT_SESSIONS_TABLE} and {CHAT_MESSAGES_TABLE}, "
            "constraints, and indexes"
        )
    else:
        print(
            f"plan[rollback:{dialect}]: drop indexes and tables {CHAT_MESSAGES_TABLE}, "
            f"{CHAT_SESSIONS_TABLE} if exists"
        )


def _run_migrate(conn, dialect: str) -> None:
    if dialect == "postgresql":
        id_ddl = "id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY"
        session_id_type = "BIGINT"
        ts_def = "TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP"
        bool_false = "FALSE"
    else:
        id_ddl = "id INTEGER PRIMARY KEY AUTOINCREMENT"
        session_id_type = "INTEGER"
        ts_def = "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"
        bool_false = "0"

    if not _table_exists(conn, dialect, CHAT_SESSIONS_TABLE):
        checks_sql = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in SESSIONS_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {CHAT_SESSIONS_TABLE} (
                    {id_ddl},
                    session_uid VARCHAR(64) NOT NULL,
                    owner_user_id INTEGER NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
                    title VARCHAR(200) NOT NULL DEFAULT '新对话',
                    kb_id VARCHAR(100) NULL,
                    kb_ids_json TEXT NOT NULL DEFAULT '[]',
                    model_uid VARCHAR(64) NULL,
                    pinned BOOLEAN NOT NULL DEFAULT {bool_false},
                    archived BOOLEAN NOT NULL DEFAULT {bool_false},
                    message_count INTEGER NOT NULL DEFAULT 0,
                    last_generation_id VARCHAR(128) NULL,
                    created_at {ts_def},
                    updated_at {ts_def},
                    CONSTRAINT {UQ_SESSIONS_UID} UNIQUE (session_uid),
                    {checks_sql}
                )
                """
            )
        )
        print(f"created table {CHAT_SESSIONS_TABLE} ({dialect})")

    if not _table_exists(conn, dialect, CHAT_MESSAGES_TABLE):
        checks_sql = ",\n                    ".join(
            f"CONSTRAINT {cname} CHECK ({expr})" for cname, expr in MESSAGES_CHECKS
        )
        conn.execute(
            text(
                f"""
                CREATE TABLE {CHAT_MESSAGES_TABLE} (
                    {id_ddl},
                    message_uid VARCHAR(64) NOT NULL,
                    session_id {session_id_type} NOT NULL REFERENCES {CHAT_SESSIONS_TABLE}(id) ON DELETE CASCADE,
                    owner_user_id INTEGER NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
                    seq INTEGER NOT NULL,
                    role VARCHAR(16) NOT NULL,
                    content TEXT NOT NULL DEFAULT '',
                    generation_id VARCHAR(128) NULL,
                    citations_json TEXT NOT NULL DEFAULT '[]',
                    graph_entities_json TEXT NOT NULL DEFAULT '[]',
                    mention_doc_ids_json TEXT NOT NULL DEFAULT '[]',
                    created_at {ts_def},
                    CONSTRAINT {UQ_MESSAGES_UID} UNIQUE (message_uid),
                    CONSTRAINT {UQ_MESSAGES_SESSION_SEQ} UNIQUE (session_id, seq),
                    {checks_sql}
                )
                """
            )
        )
        print(f"created table {CHAT_MESSAGES_TABLE} ({dialect})")

    if dialect == "postgresql":
        _ensure_pg_constraints(conn)

    _ensure_indexes(conn)


def _run_rollback(conn, dialect: str) -> None:
    _ = dialect
    conn.execute(text(f"DROP INDEX IF EXISTS {IDX_MESSAGES_GENERATION}"))
    conn.execute(text(f"DROP INDEX IF EXISTS {IDX_SESSIONS_OWNER_UPDATED}"))
    conn.execute(text(f"DROP TABLE IF EXISTS {CHAT_MESSAGES_TABLE}"))
    conn.execute(text(f"DROP TABLE IF EXISTS {CHAT_SESSIONS_TABLE}"))
    print(f"dropped tables {CHAT_MESSAGES_TABLE}, {CHAT_SESSIONS_TABLE} (if present)")


def _run(target_engine, action: str) -> None:
    dialect = _dialect_name(target_engine)
    with target_engine.begin() as conn:
        if action == "migrate":
            _run_migrate(conn, dialect)
            return
        if action == "rollback":
            _run_rollback(conn, dialect)
            return
        raise ValueError(f"unsupported action: {action}")


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    parser = argparse.ArgumentParser(
        description="Create or rollback GI-WO-110.02 chat_sessions and chat_messages tables"
    )
    parser.add_argument("--action", choices=("migrate", "rollback"), default="migrate")
    parser.add_argument("--rollback", action="store_true", help="Alias for --action rollback")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--database-url", default="")
    args = parser.parse_args()

    action = "rollback" if args.rollback else args.action
    explicit_url = str(args.database_url or "").strip()
    target_url = explicit_url or ADMIN_DATABASE_URL
    target_engine = (
        create_engine(explicit_url, pool_pre_ping=True, future=True) if explicit_url else default_engine
    )
    try:
        print(f"database url: {_safe_db_url(target_url)}")
        dialect = _dialect_name(target_engine)
        _print_plan(action, dialect)
        if args.dry_run:
            print("DRY_RUN_ONLY")
            return 0
        _run(target_engine, action)
        print(f"MIGRATE_CHAT_SESSIONS_{action.upper()}_OK")
        return 0
    finally:
        if explicit_url:
            target_engine.dispose()


if __name__ == "__main__":
    raise SystemExit(main())
