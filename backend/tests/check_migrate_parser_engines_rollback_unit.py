#!/usr/bin/env python3
"""Verify admin_parser_engines SQLite migration, partial unique indexes, constraints, rollback & builtin seed (Case #26)."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_parser_engines.py"
TABLE = "admin_parser_engines"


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
        db_path = tmp / "parser_engines.db"
        env_file = tmp / ".env.test"
        db_url = f"sqlite:///{db_path.as_posix()}"
        env_file.write_text(f"ADMIN_DATABASE_URL={db_url}\n", encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.database import ADMIN_DATABASE_URL  # noqa: E402
        from admin.models import DocumentParserEngine  # noqa: E402

        _ = DocumentParserEngine
        engine = create_engine(ADMIN_DATABASE_URL, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        engine.dispose()

        # 1. Migrate + idempotent rerun + builtin seed verification
        res = _run(db_url, env_file, "--action", "migrate")
        _assert(res.returncode == 0, f"migrate failed: {res.stdout}\n{res.stderr}")
        res2 = _run(db_url, env_file, "--action", "migrate")
        _assert(res2.returncode == 0, f"idempotent migrate failed: {res2.stdout}\n{res2.stderr}")
        _assert(_table_exists(db_path, TABLE), f"missing table {TABLE}")

        with sqlite3.connect(db_path) as conn:
            row = conn.execute(
                "SELECT engine_uid, provider, deployment_mode, is_builtin, is_default FROM admin_parser_engines WHERE engine_uid = 'builtin-native-default'"
            ).fetchone()
            _assert(row is not None and row[1] == "native" and row[2] == "builtin" and row[3] == 1 and row[4] == 1, f"bad builtin seed: {row}")

            # 2. Second default must be rejected by uq_admin_parser_engines_single_default
            dup_def_failed = False
            try:
                conn.execute(
                    "INSERT INTO admin_parser_engines (engine_uid, name, provider, deployment_mode, is_default) "
                    "VALUES ('pe_1', 'MinerU Local', 'mineru', 'local_self_hosted', 1)"
                )
            except sqlite3.IntegrityError:
                dup_def_failed = True
            _assert(dup_def_failed, "uq_admin_parser_engines_single_default failed to reject second default")

            # 3. Duplicate active name must be rejected by uq_admin_parser_engines_active_name
            dup_name_failed = False
            try:
                conn.execute(
                    "INSERT INTO admin_parser_engines (engine_uid, name, provider, deployment_mode, is_default) "
                    "VALUES ('pe_dup', 'GraphInsight Builtin Native', 'mineru', 'local_self_hosted', 0)"
                )
            except sqlite3.IntegrityError:
                dup_name_failed = True
            _assert(dup_name_failed, "uq_admin_parser_engines_active_name failed to reject duplicate active name")

            # 4. Invalid timeout must be rejected by ck_admin_parser_engines_timeout
            bad_timeout = False
            try:
                conn.execute(
                    "INSERT INTO admin_parser_engines (engine_uid, name, provider, deployment_mode, timeout_seconds) "
                    "VALUES ('pe_t', 'BadTimeout', 'mineru', 'local_self_hosted', 9999)"
                )
            except sqlite3.IntegrityError:
                bad_timeout = True
            _assert(bad_timeout, "ck_admin_parser_engines_timeout failed to reject timeout=9999")

            # 4b. paddleocr_vl provider must be allowed by ck_admin_parser_engines_provider
            conn.execute(
                "INSERT INTO admin_parser_engines (engine_uid, name, provider, deployment_mode, is_default) "
                "VALUES ('pe_paddle', 'PaddleOCR Cloud', 'paddleocr_vl', 'cloud_api', 0)"
            )
            pad_row = conn.execute(
                "SELECT provider FROM admin_parser_engines WHERE engine_uid = 'pe_paddle'"
            ).fetchone()
            _assert(pad_row is not None and pad_row[0] == "paddleocr_vl", f"paddleocr_vl insert mismatch: {pad_row}")

        # 5. Rollback & re-migrate
        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        _assert(not _table_exists(db_path, TABLE), "table still exists after rollback")

        remig = _run(db_url, env_file, "--action", "migrate")
        _assert(remig.returncode == 0, f"re-migrate failed: {remig.stdout}\n{remig.stderr}")
        _assert(_table_exists(db_path, TABLE), "table missing after re-migrate")

        st = _run(db_url, env_file, "--action", "status")
        _assert(st.returncode == 0 and "builtin_seeded=True" in st.stdout, f"status failed: {st.stdout}")

    print("MIGRATE_PARSER_ENGINES_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
