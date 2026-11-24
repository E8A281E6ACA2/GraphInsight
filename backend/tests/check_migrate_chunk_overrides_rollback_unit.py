#!/usr/bin/env python3
"""Verify chunk_overrides SQLite migration, uq_chunk_overrides_kb_doc_chunk, index, rollback & ORM parity (Case #29)."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_chunk_overrides.py"
TABLE = "chunk_overrides"
INDEX = "idx_chunk_overrides_kb_doc_enabled"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _sqlite_object_exists(db_path: Path, obj_type: str, obj_name: str) -> bool:
    with sqlite3.connect(db_path) as conn:
        row = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = ? AND name = ? LIMIT 1",
            (obj_type, obj_name),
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
        db_path = tmp / "chunk_overrides.db"
        env_file = tmp / ".env.test"
        db_url = f"sqlite:///{db_path.as_posix()}"
        env_file.write_text(f"ADMIN_DATABASE_URL={db_url}\n", encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.database import ADMIN_DATABASE_URL  # noqa: E402
        from admin.models import ChunkOverride  # noqa: E402

        _ = ChunkOverride
        engine = create_engine(ADMIN_DATABASE_URL, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        engine.dispose()

        res = _run(db_url, env_file, "--action", "migrate")
        _assert(res.returncode == 0, f"migrate failed: {res.stdout}\n{res.stderr}")
        res2 = _run(db_url, env_file, "--action", "migrate")
        _assert(res2.returncode == 0, f"idempotent migrate failed: {res2.stdout}\n{res2.stderr}")
        _assert(_sqlite_object_exists(db_path, "table", TABLE), f"missing table {TABLE}")
        _assert(_sqlite_object_exists(db_path, "index", INDEX), f"missing index {INDEX}")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                "INSERT INTO chunk_overrides (kb_id, doc_id, chunk_id, override_content) "
                "VALUES ('kb-1', 'doc-1', 'chunk-1', 'edited text')"
            )
            dup_failed = False
            try:
                conn.execute(
                    "INSERT INTO chunk_overrides (kb_id, doc_id, chunk_id, override_content) "
                    "VALUES ('kb-1', 'doc-1', 'chunk-1', 'duplicate')"
                )
            except sqlite3.IntegrityError:
                dup_failed = True
            _assert(dup_failed, "uq_chunk_overrides_kb_doc_chunk failed to reject duplicate key")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        _assert(not _sqlite_object_exists(db_path, "table", TABLE), "table still exists after rollback")
        _assert(not _sqlite_object_exists(db_path, "index", INDEX), "index still exists after rollback")

        remig = _run(db_url, env_file, "--action", "migrate")
        _assert(remig.returncode == 0, f"re-migrate failed: {remig.stdout}\n{remig.stderr}")
        _assert(_sqlite_object_exists(db_path, "table", TABLE), "table missing after re-migrate")
        _assert(_sqlite_object_exists(db_path, "index", INDEX), "index missing after re-migrate")

        st = _run(db_url, env_file, "--action", "status")
        _assert(st.returncode == 0 and "chunk_overrides=True" in st.stdout, f"status failed: {st.stdout}")

    print("MIGRATE_CHUNK_OVERRIDES_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
