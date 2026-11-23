#!/usr/bin/env python3
"""Verify audit_event_ledger & audit_event_consumptions SQLite migration, constraints, rollback & ORM parity."""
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
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_audit_event_ledger.py"

EXPECTED_TABLES = {
    "audit_event_ledger",
    "audit_event_consumptions",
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


def _indexes(db_path: Path, table_name: str) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute(f"PRAGMA index_list({table_name})").fetchall()
    return {str(row[1]) for row in rows if not str(row[1]).startswith("sqlite_autoindex_")}


def _run(db_url: str, env_file: Path, *args: str) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    env["ADMIN_DATABASE_URL"] = db_url
    env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    env["PYTHONUTF8"] = "1"
    return subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        cwd=str(REPO_ROOT),
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )


def _test_migrate_constraints_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi070-mig-") as tmpdir:
        db_path = Path(tmpdir) / "mig.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        dry_mig = _run(db_url, env_file, "--action", "migrate", "--dry-run", "--database-url", db_url)
        _assert(dry_mig.returncode == 0, f"migrate dry-run failed: {dry_mig.stdout}\n{dry_mig.stderr}")
        for t in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, t), f"dry-run created {t}")

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate failed: {mig.stdout}\n{mig.stderr}")
        mig2 = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig2.returncode == 0, f"idempotent migrate failed: {mig2.stderr}")

        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"missing table {t}")

        ledger_idxs = _indexes(db_path, "audit_event_ledger")
        for expected_idx in (
            "ix_audit_event_ledger_trace_occurred",
            "ix_audit_event_ledger_action_outcome",
            "ix_audit_event_ledger_scope_occurred",
            "ix_audit_event_ledger_actor_occurred",
        ):
            _assert(expected_idx in ledger_idxs, f"missing ledger index {expected_idx}: {ledger_idxs}")

        cons_idxs = _indexes(db_path, "audit_event_consumptions")
        _assert("ix_audit_event_consumptions_event_id" in cons_idxs, f"missing consumption index: {cons_idxs}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")

            # Rejection audit with NULL or non-existent actor_id succeeds (no FK to admin_users)
            conn.execute(
                """
                INSERT INTO audit_event_ledger (event_id, actor_id, action, resource, outcome)
                VALUES ('evt-null', NULL, 'auth_rejected', 'auth_session', 'rejected'),
                       ('evt-missing', 999999, 'authz_denied', 'kb_scope', 'denied')
                """
            )
            # Duplicate event_id rejected
            dup_evt = False
            try:
                conn.execute(
                    """
                    INSERT INTO audit_event_ledger (event_id, action, resource, outcome)
                    VALUES ('evt-null', 'auth_rejected', 'auth_session', 'rejected')
                    """
                )
            except sqlite3.IntegrityError:
                dup_evt = True
            _assert(dup_evt, "expected unique event_id constraint")

            # Invalid CHECK values rejected
            for col, bad_val in (
                ("outcome", "bogus"),
                ("source_plane", "unknown_plane"),
                ("delivery_mode", "magic_tx"),
                ("scope_type", "cluster"),
            ):
                vals = {
                    "outcome": "success",
                    "source_plane": "go_control",
                    "delivery_mode": "same_tx",
                    "scope_type": "global",
                }
                vals[col] = bad_val
                blocked = False
                try:
                    conn.execute(
                        """
                        INSERT INTO audit_event_ledger (
                            event_id, action, resource, outcome, source_plane, delivery_mode, scope_type
                        ) VALUES (?, 'a', 'r', ?, ?, ?, ?)
                        """,
                        (f"bad-{col}", vals["outcome"], vals["source_plane"], vals["delivery_mode"], vals["scope_type"]),
                    )
                except sqlite3.IntegrityError:
                    blocked = True
                _assert(blocked, f"expected CHECK constraint on {col}={bad_val}")

            # Consumption uniqueness
            conn.execute(
                "INSERT INTO audit_event_consumptions (consumer_id, event_id, outcome) VALUES ('c1', 'evt-null', 'applied')"
            )
            dup_cons = False
            try:
                conn.execute(
                    "INSERT INTO audit_event_consumptions (consumer_id, event_id, outcome) VALUES ('c1', 'evt-null', 'applied')"
                )
            except sqlite3.IntegrityError:
                dup_cons = True
            _assert(dup_cons, "expected unique (consumer_id, event_id)")
            conn.commit()

        dry_rb = _run(db_url, env_file, "--action", "rollback", "--dry-run", "--database-url", db_url)
        _assert(dry_rb.returncode == 0, f"rollback dry-run failed: {dry_rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"dry-run rollback dropped {t}")

        rb = _run(db_url, env_file, "--rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, t), f"rollback left {t}")

        rb2 = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb2.returncode == 0, f"idempotent rollback failed: {rb2.stderr}")

        remig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(remig.returncode == 0, f"remigrate failed: {remig.stderr}")
        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"remigrate missing {t}")


def _test_orm_create_all_parity_and_rollback() -> None:
    sys.path.insert(0, str(BACKEND_DIR))
    from admin.models import AdminAuditEventConsumption, AdminAuditEventLedger  # noqa: E402

    with tempfile.TemporaryDirectory(prefix="gi070-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        engine = create_engine(db_url, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        AdminAuditEventLedger.__table__.create(bind=engine)
        AdminAuditEventConsumption.__table__.create(bind=engine)
        engine.dispose()

        mig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(mig.returncode == 0, f"migrate over ORM tables failed: {mig.stderr}")

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback over ORM tables failed: {rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, t), f"ORM rollback left {t}")


def main() -> int:
    _test_migrate_constraints_and_rollback()
    _test_orm_create_all_parity_and_rollback()
    print("MIGRATE_AUDIT_EVENT_LEDGER_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
