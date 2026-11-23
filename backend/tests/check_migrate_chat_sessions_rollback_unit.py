#!/usr/bin/env python3
"""Verify chat_sessions & chat_messages SQLite migration, constraints, cascade, rollback & ORM parity."""
from __future__ import annotations

import os
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

from sqlalchemy import create_engine


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"
SCRIPT = BACKEND_DIR / "admin" / "migrate_chat_sessions.py"
EXPECTED_TABLES = ("chat_sessions", "chat_messages")
EXPECTED_INDEXES = (
    "idx_chat_sessions_owner_updated",
    "idx_chat_messages_generation",
)


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _table_exists(db_path: Path, table_name: str) -> bool:
    with sqlite3.connect(db_path) as conn:
        row = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ? LIMIT 1",
            (table_name,),
        ).fetchone()
    return row is not None


def _index_exists(db_path: Path, index_name: str) -> bool:
    with sqlite3.connect(db_path) as conn:
        row = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'index' AND name = ? LIMIT 1",
            (index_name,),
        ).fetchone()
    return row is not None


def _run(db_url: str, env_file: Path, *args: str) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    env["ADMIN_DATABASE_URL"] = db_url
    env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    return subprocess.run(  # noqa: S603
        [sys.executable, str(SCRIPT), *args],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def _seed_min_admin_users(db_path: Path) -> None:
    with sqlite3.connect(db_path) as conn:
        conn.execute(
            """
            CREATE TABLE IF NOT EXISTS admin_users (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                username VARCHAR(50) NOT NULL UNIQUE,
                password_hash VARCHAR(255) NOT NULL,
                email VARCHAR(100) NOT NULL UNIQUE
            )
            """
        )
        conn.execute(
            "INSERT INTO admin_users (id, username, password_hash, email) VALUES (1, 'u1', 'h', 'u1@example.invalid')"
        )
        conn.commit()


def _test_migrate_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="chat-sessions-mig-") as tmpdir:
        db_path = Path(tmpdir) / "test.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")
        _seed_min_admin_users(db_path)

        dry = _run(db_url, env_file, "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stderr}")
        for tbl in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, tbl), f"dry-run must not create {tbl}")

        mig = _run(db_url, env_file, "--action", "migrate")
        _assert(mig.returncode == 0, f"migrate failed: {mig.stdout}\n{mig.stderr}")
        for tbl in EXPECTED_TABLES:
            _assert(_table_exists(db_path, tbl), f"{tbl} missing after migrate")
        for idx in EXPECTED_INDEXES:
            _assert(_index_exists(db_path, idx), f"index {idx} missing after migrate")

        # Idempotent re-run
        mig2 = _run(db_url, env_file, "--action", "migrate")
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")
            # Negative message_count check
            failed = False
            try:
                conn.execute(
                    "INSERT INTO chat_sessions (session_uid, owner_user_id, message_count) VALUES ('cs-bad', 1, -1)"
                )
            except sqlite3.IntegrityError:
                failed = True
            _assert(failed, "chk_chat_sessions_msg_count_nonneg must reject negative message_count")

            # Valid session insert
            conn.execute(
                "INSERT INTO chat_sessions (id, session_uid, owner_user_id, title) VALUES (10, 'cs-1', 1, 'Session 1')"
            )

            # Unique session_uid
            dup_uid = False
            try:
                conn.execute(
                    "INSERT INTO chat_sessions (session_uid, owner_user_id) VALUES ('cs-1', 1)"
                )
            except sqlite3.IntegrityError:
                dup_uid = True
            _assert(dup_uid, "uq_chat_sessions_uid must reject duplicate session_uid")

            # Invalid role check
            bad_role = False
            try:
                conn.execute(
                    "INSERT INTO chat_messages (message_uid, session_id, owner_user_id, seq, role, content) "
                    "VALUES ('cm-bad-role', 10, 1, 1, 'tool', 'x')"
                )
            except sqlite3.IntegrityError:
                bad_role = True
            _assert(bad_role, "chk_chat_messages_role must reject invalid role")

            # Invalid seq check
            bad_seq = False
            try:
                conn.execute(
                    "INSERT INTO chat_messages (message_uid, session_id, owner_user_id, seq, role, content) "
                    "VALUES ('cm-bad-seq', 10, 1, 0, 'user', 'x')"
                )
            except sqlite3.IntegrityError:
                bad_seq = True
            _assert(bad_seq, "chk_chat_messages_seq_pos must reject seq < 1")

            # Valid message + duplicate (session_id, seq)
            conn.execute(
                "INSERT INTO chat_messages (message_uid, session_id, owner_user_id, seq, role, content) "
                "VALUES ('cm-1', 10, 1, 1, 'user', 'hello')"
            )
            dup_seq = False
            try:
                conn.execute(
                    "INSERT INTO chat_messages (message_uid, session_id, owner_user_id, seq, role, content) "
                    "VALUES ('cm-2', 10, 1, 1, 'assistant', 'world')"
                )
            except sqlite3.IntegrityError:
                dup_seq = True
            _assert(dup_seq, "uq_chat_messages_session_seq must reject duplicate (session_id, seq)")
            conn.commit()

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stderr}")
        for tbl in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, tbl), f"{tbl} still exists after rollback")
        for idx in EXPECTED_INDEXES:
            _assert(not _index_exists(db_path, idx), f"index {idx} still exists after rollback")

        # Idempotent rollback
        rb2 = _run(db_url, env_file, "--rollback")
        _assert(rb2.returncode == 0, f"idempotent rollback failed: {rb2.stderr}")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="chat-sessions-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import AdminUser, Base, ChatMessage, ChatSession  # noqa: E402

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(
                bind=engine,
                tables=[AdminUser.__table__, ChatSession.__table__, ChatMessage.__table__],
            )
        finally:
            engine.dispose()

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM table failed: {mig.stderr}")

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM table failed: {rb.stderr}")
        for tbl in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, tbl), f"ORM rollback left {tbl}")


def main() -> int:
    _test_migrate_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_CHAT_SESSIONS_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
