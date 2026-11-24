#!/usr/bin/env python3
"""Verify parent_child_chunks additive columns, m5a_schema_check parity, web_search table & rollback (ADV-16A-01)."""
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
CHUNK_REV_MIGRATE = BACKEND_DIR / "admin" / "migrate_chunk_revisions.py"
SCRIPT = BACKEND_DIR / "admin" / "migrate_parent_child_chunks.py"
WEB_SEARCH_TABLE = "admin_web_search_providers"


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


def _column_names(db_path: Path, table_name: str) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute(f"PRAGMA table_info({table_name})").fetchall()
    return {str(r[1]) for r in rows}


def _run(script: Path, db_url: str, env_file: Path, *args: str) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    env["ADMIN_DATABASE_URL"] = db_url
    env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    return subprocess.run(  # noqa: S603
        [sys.executable, str(script), *args],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def _assert_m5a_schema_ok(db_url: str) -> None:
    if str(BACKEND_DIR) not in sys.path:
        sys.path.insert(0, str(BACKEND_DIR))
    from admin.m5a_schema_check import check_chunk_revisions_structure  # noqa: E402

    eng = create_engine(db_url, future=True)
    try:
        with eng.connect() as conn:
            results = check_chunk_revisions_structure(conn)
            failed = [name for name, ok, _detail in results if not ok]
            _assert(not failed, f"m5a_schema_check failed items: {failed}")
    finally:
        eng.dispose()


def _test_migrate_with_chunk_revisions_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="parent-child-mig-") as tmpdir:
        db_path = Path(tmpdir) / "test.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        # 1. Create base chunk_revisions and verify m5a_schema_check BEFORE migrate
        base = _run(CHUNK_REV_MIGRATE, db_url, env_file, "--action", "migrate")
        _assert(base.returncode == 0, f"migrate_chunk_revisions failed: {base.stdout}\n{base.stderr}")
        _assert_m5a_schema_ok(db_url)

        # 2. Dry-run does not modify schema
        dry = _run(SCRIPT, db_url, env_file, "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stderr}")
        _assert(not _table_exists(db_path, WEB_SEARCH_TABLE), "dry-run created web search table")
        _assert("parent_chunk_id" not in _column_names(db_path, "chunk_revisions"), "dry-run altered chunk_revisions")

        # 3. Migrate adds 3 columns + index + admin_web_search_providers and keeps m5a_schema_check valid
        mig = _run(SCRIPT, db_url, env_file, "--action", "migrate")
        _assert(mig.returncode == 0, f"migrate failed: {mig.stdout}\n{mig.stderr}")
        cols = _column_names(db_path, "chunk_revisions")
        for col in ("parent_chunk_id", "chunk_level", "generated_questions_json"):
            _assert(col in cols, f"missing additive column {col}")
        _assert(_table_exists(db_path, WEB_SEARCH_TABLE), "admin_web_search_providers missing")
        _assert_m5a_schema_ok(db_url)

        # Idempotent re-run
        mig2 = _run(SCRIPT, db_url, env_file, "--action", "migrate")
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")

        # Verify partial unique index single default on admin_web_search_providers
        with sqlite3.connect(db_path) as conn:
            conn.execute(
                "INSERT INTO admin_web_search_providers (provider_uid, name, provider_type, is_default) "
                "VALUES ('ws-1', 'DDG', 'duckduckgo', 1)"
            )
            dup_default = False
            try:
                conn.execute(
                    "INSERT INTO admin_web_search_providers (provider_uid, name, provider_type, is_default) "
                    "VALUES ('ws-2', 'Tavily', 'tavily', 1)"
                )
            except sqlite3.IntegrityError:
                dup_default = True
            _assert(dup_default, "uq_web_search_single_default must reject two default providers")

        # 4. Rollback drops index FIRST, then 3 additive columns, then web search table; m5a_schema_check remains OK
        rb = _run(SCRIPT, db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        cols_after = _column_names(db_path, "chunk_revisions")
        for col in ("parent_chunk_id", "chunk_level", "generated_questions_json"):
            _assert(col not in cols_after, f"rollback left column {col}")
        _assert(not _table_exists(db_path, WEB_SEARCH_TABLE), "rollback left admin_web_search_providers")
        _assert_m5a_schema_ok(db_url)


def _test_orm_web_search_parity() -> None:
    with tempfile.TemporaryDirectory(prefix="web-search-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import AdminWebSearchProvider, Base  # noqa: E402

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(bind=engine, tables=[AdminWebSearchProvider.__table__])
        finally:
            engine.dispose()

        mig = _run(SCRIPT, db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM table failed: {mig.stderr}")
        rb = _run(SCRIPT, db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM table failed: {rb.stderr}")
        _assert(not _table_exists(db_path, WEB_SEARCH_TABLE), "ORM rollback left admin_web_search_providers")


def main() -> int:
    _test_migrate_with_chunk_revisions_and_rollback()
    _test_orm_web_search_parity()
    print("MIGRATE_PARENT_CHILD_CHUNKS_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
