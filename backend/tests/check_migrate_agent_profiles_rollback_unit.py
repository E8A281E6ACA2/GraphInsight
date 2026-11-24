#!/usr/bin/env python3
"""Verify agent_profiles SQLite migration, 4 builtin presets, CHECK/UNIQUE constraints, rollback & ORM parity."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_agent_profiles.py"
EXPECTED_TABLE = "agent_profiles"
EXPECTED_PRESETS = {
    "builtin-fast-qa",
    "builtin-smart-react",
    "builtin-graph-analyst",
    "builtin-wiki-qa",
}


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


def _test_migrate_presets_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="agent-profiles-mig-") as tmpdir:
        db_path = Path(tmpdir) / "test.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        dry = _run(db_url, env_file, "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "dry-run must not create agent_profiles")

        mig = _run(db_url, env_file, "--action", "migrate")
        _assert(mig.returncode == 0, f"migrate failed: {mig.stdout}\n{mig.stderr}")
        _assert(_table_exists(db_path, EXPECTED_TABLE), "agent_profiles missing after migrate")

        # Idempotent re-run must not duplicate builtin presets
        mig2 = _run(db_url, env_file, "--action", "migrate")
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")

        with sqlite3.connect(db_path) as conn:
            rows = conn.execute("SELECT agent_uid, is_builtin FROM agent_profiles").fetchall()
            uids = {r[0] for r in rows}
            _assert(EXPECTED_PRESETS.issubset(uids), f"missing builtin presets: {uids}")
            _assert(len(rows) == 4, f"expected exactly 4 builtin rows after idempotent migrate, got {len(rows)}")
            _assert(all(bool(r[1]) for r in rows), "all seeded presets must have is_builtin=1")

            # CHECK constraints: bad mode & bad max_iterations
            bad_mode = False
            try:
                conn.execute(
                    "INSERT INTO agent_profiles (agent_uid, name, mode) VALUES ('custom-1', 'X', 'invalid_mode')"
                )
            except sqlite3.IntegrityError:
                bad_mode = True
            _assert(bad_mode, "ck_agent_profiles_mode must reject invalid mode")

            bad_iter = False
            try:
                conn.execute(
                    "INSERT INTO agent_profiles (agent_uid, name, mode, max_iterations) VALUES ('custom-2', 'X', 'custom', 99)"
                )
            except sqlite3.IntegrityError:
                bad_iter = True
            _assert(bad_iter, "ck_agent_profiles_max_iterations must reject max_iterations > 12")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "agent_profiles remained after rollback")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="agent-profiles-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import AgentProfile, Base  # noqa: E402

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(bind=engine, tables=[AgentProfile.__table__])
        finally:
            engine.dispose()

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM table failed: {mig.stderr}")
        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM table failed: {rb.stderr}")
        _assert(not _table_exists(db_path, EXPECTED_TABLE), "ORM rollback left agent_profiles")


def main() -> int:
    _test_migrate_presets_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_AGENT_PROFILES_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
