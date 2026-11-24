#!/usr/bin/env python3
"""Verify system_license_state SQLite migration, constraints, rollback & ORM parity (Case #27)."""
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
SCRIPT = BACKEND_DIR / "admin" / "migrate_license_state.py"
TABLE = "system_license_state"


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
        db_path = tmp / "license_state.db"
        env_file = tmp / ".env.test"
        db_url = f"sqlite:///{db_path.as_posix()}"
        env_file.write_text(f"ADMIN_DATABASE_URL={db_url}\n", encoding="utf-8")

        os.environ["ADMIN_DATABASE_URL"] = db_url
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.database import ADMIN_DATABASE_URL  # noqa: E402
        from admin.models import SystemLicenseState  # noqa: E402

        _ = SystemLicenseState
        engine = create_engine(ADMIN_DATABASE_URL, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        engine.dispose()

        res = _run(db_url, env_file, "--action", "migrate")
        _assert(res.returncode == 0, f"migrate failed: {res.stdout}\n{res.stderr}")
        res2 = _run(db_url, env_file, "--action", "migrate")
        _assert(res2.returncode == 0, f"idempotent migrate failed: {res2.stdout}\n{res2.stderr}")
        _assert(_table_exists(db_path, TABLE), f"missing table {TABLE}")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                "INSERT INTO system_license_state (state_key, license_token, license_id, customer_name, edition, issued_at, expires_at, grace_days) "
                "VALUES ('active', 'GI1.a.b', 'lic-1', 'Acme', 'enterprise', '2026-11-01T00:00:00Z', '2027-11-01T00:00:00Z', 14)"
            )
            dup_failed = False
            try:
                conn.execute(
                    "INSERT INTO system_license_state (state_key, license_token, license_id, customer_name, edition, issued_at, expires_at, grace_days) "
                    "VALUES ('active', 'GI1.c.d', 'lic-2', 'Beta', 'pro', '2026-11-01T00:00:00Z', '2027-11-01T00:00:00Z', 14)"
                )
            except sqlite3.IntegrityError:
                dup_failed = True
            _assert(dup_failed, "uq_system_license_state_key failed to reject duplicate state_key")

            bad_ed = False
            try:
                conn.execute(
                    "INSERT INTO system_license_state (state_key, license_token, license_id, customer_name, edition, issued_at, expires_at, grace_days) "
                    "VALUES ('k2', 'GI1.c.d', 'lic-3', 'Beta', 'pirate', '2026-11-01T00:00:00Z', '2027-11-01T00:00:00Z', 14)"
                )
            except sqlite3.IntegrityError:
                bad_ed = True
            _assert(bad_ed, "ck_system_license_edition failed to reject invalid edition")

            bad_grace = False
            try:
                conn.execute(
                    "INSERT INTO system_license_state (state_key, license_token, license_id, customer_name, edition, issued_at, expires_at, grace_days) "
                    "VALUES ('k3', 'GI1.c.d', 'lic-4', 'Beta', 'pro', '2026-11-01T00:00:00Z', '2027-11-01T00:00:00Z', 120)"
                )
            except sqlite3.IntegrityError:
                bad_grace = True
            _assert(bad_grace, "ck_system_license_grace_days failed to reject grace_days=120")

        rb = _run(db_url, env_file, "--action", "rollback")
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        _assert(not _table_exists(db_path, TABLE), "table still exists after rollback")

        remig = _run(db_url, env_file, "--action", "migrate")
        _assert(remig.returncode == 0, f"re-migrate failed: {remig.stdout}\n{remig.stderr}")
        _assert(_table_exists(db_path, TABLE), "table missing after re-migrate")

        st = _run(db_url, env_file, "--action", "status")
        _assert(st.returncode == 0 and "system_license_state=True" in st.stdout, f"status failed: {st.stdout}")

    print("MIGRATE_LICENSE_STATE_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
