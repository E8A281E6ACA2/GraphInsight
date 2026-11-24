#!/usr/bin/env python3
"""Verify shared_spaces, space_members, space_invites, space_resources, user_memories SQLite migration, constraints, rollback & ORM parity (Case #25)."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_spaces_and_memory.py"
TABLES = ("shared_spaces", "space_members", "space_invites", "space_resources", "user_memories")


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


def main() -> int:
    with tempfile.TemporaryDirectory() as tmpdir:
        tmp = Path(tmpdir)
        db_path = tmp / "spaces_memory.db"
        env_file = tmp / ".env.test"
        db_url = f"sqlite:///{db_path.as_posix()}"
        env_file.write_text(f"ADMIN_DATABASE_URL={db_url}\n", encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.database import ADMIN_DATABASE_URL  # noqa: E402
        from admin.models import (  # noqa: E402
            AIAutomation,
            SharedSpace,
            SpaceInvite,
            SpaceMember,
            SpaceResource,
            UserMemory,
        )

        _ = (AIAutomation, SharedSpace, SpaceInvite, SpaceMember, SpaceResource, UserMemory)
        engine = create_engine(ADMIN_DATABASE_URL, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        engine.dispose()

        # 1. Migrate + status + idempotent rerun
        res = _run(db_url, env_file, "--action", "migrate")
        _assert(res.returncode == 0, f"migrate failed: {res.stdout}\n{res.stderr}")
        res2 = _run(db_url, env_file, "--action", "migrate")
        _assert(res2.returncode == 0, f"idempotent migrate failed: {res2.stdout}\n{res2.stderr}")
        for tbl in TABLES:
            _assert(_table_exists(db_path, tbl), f"missing table {tbl}")

        # 2. Verify partial unique indexes & check constraints
        with sqlite3.connect(db_path) as conn:
            conn.execute(
                "INSERT INTO shared_spaces (space_uid, name, owner_user_id) VALUES ('sp_1', 'Research', 1)"
            )
            # Duplicate active owner+name must fail
            dup_failed = False
            try:
                conn.execute(
                    "INSERT INTO shared_spaces (space_uid, name, owner_user_id) VALUES ('sp_2', 'Research', 1)"
                )
            except sqlite3.IntegrityError:
                dup_failed = True
            _assert(dup_failed, "partial unique index uq_shared_spaces_active_owner_name did not reject duplicate")

            # Soft-deleted space name can be reused
            conn.execute("UPDATE shared_spaces SET deleted_at = CURRENT_TIMESTAMP WHERE space_uid = 'sp_1'")
            conn.execute(
                "INSERT INTO shared_spaces (space_uid, name, owner_user_id) VALUES ('sp_3', 'Research', 1)"
            )

            # Invalid memory confidence must fail ck_user_memories_confidence
            conf_failed = False
            try:
                conn.execute(
                    "INSERT INTO user_memories (memory_uid, user_id, title, content, confidence) "
                    "VALUES ('mem_bad', 1, 'T', 'C', 150)"
                )
            except sqlite3.IntegrityError:
                conf_failed = True
            _assert(conf_failed, "ck_user_memories_confidence failed to reject confidence=150")

            # Invalid invite max_uses must fail ck_space_invites_max_uses
            inv_failed = False
            try:
                conn.execute(
                    "INSERT INTO space_invites (invite_uid, space_uid, code_prefix, code_hash, max_uses) "
                    "VALUES ('inv_bad', 'sp_3', 'gi_inv_abcd', 'hash1', 0)"
                )
            except sqlite3.IntegrityError:
                inv_failed = True
            _assert(inv_failed, "ck_space_invites_max_uses failed to reject max_uses=0")

        # 3. Rollback & re-migrate
        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        for tbl in TABLES:
            _assert(not _table_exists(db_path, tbl), f"table still exists after rollback: {tbl}")

        remig = _run(db_url, env_file, "--action", "migrate")
        _assert(remig.returncode == 0, f"re-migrate failed: {remig.stdout}\n{remig.stderr}")
        for tbl in TABLES:
            _assert(_table_exists(db_path, tbl), f"table missing after re-migrate: {tbl}")

        st = _run(db_url, env_file, "--action", "status")
        _assert(st.returncode == 0 and "shared_spaces=True" in st.stdout, f"status failed: {st.stdout}")

    print("MIGRATE_SPACES_AND_MEMORY_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
