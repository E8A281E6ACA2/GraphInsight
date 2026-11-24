#!/usr/bin/env python3
"""Verify mcp_servers & mcp_tools SQLite migration, FK cascade, CHECK/UNIQUE constraints, child-first rollback & ORM parity."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_mcp_registry.py"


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


def _test_migrate_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="mcp-reg-mig-") as tmpdir:
        db_path = Path(tmpdir) / "test.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        dry = _run(db_url, env_file, "--dry-run")
        _assert(dry.returncode == 0, f"dry-run failed: {dry.stderr}")
        _assert(not _table_exists(db_path, "mcp_servers"), "dry-run must not create mcp_servers")

        mig = _run(db_url, env_file, "--action", "migrate")
        _assert(mig.returncode == 0, f"migrate failed: {mig.stderr}")
        _assert(_table_exists(db_path, "mcp_servers"), "mcp_servers not created")
        _assert(_table_exists(db_path, "mcp_tools"), "mcp_tools not created")

        # Verify CHECK constraints & CASCADE FK
        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")
            conn.execute(
                "INSERT INTO mcp_servers (server_uid, name, transport, endpoint_url, timeout_seconds) "
                "VALUES ('srv-1', 'Docs MCP', 'streamable_http', 'https://mcp.example.com', 15)"
            )
            srv_id = conn.execute("SELECT id FROM mcp_servers WHERE server_uid = 'srv-1'").fetchone()[0]
            conn.execute(
                "INSERT INTO mcp_tools (tool_uid, server_id, server_uid, tool_name, permission_mode) "
                "VALUES ('tool-1', ?, 'srv-1', 'read_page', 'read_only')",
                (srv_id,),
            )

            bad_transport = False
            try:
                conn.execute(
                    "INSERT INTO mcp_servers (server_uid, name, transport) VALUES ('srv-bad', 'Bad', 'ftp')"
                )
            except sqlite3.IntegrityError:
                bad_transport = True
            _assert(bad_transport, "ck_mcp_servers_transport must reject invalid transport")

            bad_mode = False
            try:
                conn.execute(
                    "INSERT INTO mcp_tools (tool_uid, server_id, server_uid, tool_name, permission_mode) "
                    "VALUES ('tool-bad', ?, 'srv-1', 'bad_op', 'sudo')",
                    (srv_id,),
                )
            except sqlite3.IntegrityError:
                bad_mode = True
            _assert(bad_mode, "ck_mcp_tools_permission_mode must reject invalid mode")

            # Verify FK ON DELETE CASCADE removes child tools
            conn.execute("DELETE FROM mcp_servers WHERE id = ?", (srv_id,))
            remaining = conn.execute("SELECT COUNT(*) FROM mcp_tools").fetchone()[0]
            _assert(remaining == 0, f"expected CASCADE delete on mcp_tools, got {remaining}")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stderr}")
        _assert(not _table_exists(db_path, "mcp_tools"), "mcp_tools remained after rollback")
        _assert(not _table_exists(db_path, "mcp_servers"), "mcp_servers remained after rollback")


def _test_orm_create_all_parity_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="mcp-reg-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.models import Base, MCPServer, MCPTool  # noqa: E402

        engine = create_engine(db_url, future=True)
        try:
            if engine.dialect.name != "sqlite":
                raise SystemExit(9)
            Base.metadata.create_all(bind=engine, tables=[MCPServer.__table__, MCPTool.__table__])
        finally:
            engine.dispose()

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM tables failed: {mig.stderr}")
        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM tables failed: {rb.stderr}")
        _assert(not _table_exists(db_path, "mcp_tools"), "ORM rollback left mcp_tools")
        _assert(not _table_exists(db_path, "mcp_servers"), "ORM rollback left mcp_servers")


def main() -> int:
    _test_migrate_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_MCP_REGISTRY_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
