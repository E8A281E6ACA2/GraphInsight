#!/usr/bin/env python3
"""Verify docqa_generations & docqa_stream_events SQLite migration, constraints, child-first rollback & ORM parity."""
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
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_generations_and_streams.py"

EXPECTED_TABLES = {
    "docqa_generations",
    "docqa_stream_events",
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


def _test_migrate_constraints_and_child_first_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi060-mig-") as tmpdir:
        db_path = Path(tmpdir) / "mig.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        with sqlite3.connect(db_path) as conn:
            conn.execute("CREATE TABLE admin_users (id INTEGER PRIMARY KEY AUTOINCREMENT, username VARCHAR(64))")
            conn.execute("INSERT INTO admin_users (id, username) VALUES (1, 'alice')")
            conn.commit()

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
        gen_idxs = _indexes(db_path, "docqa_generations")
        _assert("uq_docqa_gen_scope_idem" in gen_idxs, f"missing idem index: {gen_idxs}")
        _assert("ix_docqa_gen_state_lease" in gen_idxs, f"missing state lease index: {gen_idxs}")
        ev_idxs = _indexes(db_path, "docqa_stream_events")
        _assert("uq_docqa_stream_events_terminal" in ev_idxs, f"missing terminal index: {ev_idxs}")
        _assert("ix_docqa_stream_events_gen_seq" in ev_idxs, f"missing gen seq index: {ev_idxs}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")

            # Invalid state rejected
            bad_state = False
            try:
                conn.execute(
                    """
                    INSERT INTO docqa_generations (
                        generation_id, stream_id, principal_id, auth_version, kb_id, request_fingerprint,
                        state, no_progress_deadline, absolute_deadline
                    ) VALUES ('g-bad', 's-bad', 1, 1, 'kb-1', 'fp', 'bogus', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
                    """
                )
            except sqlite3.IntegrityError:
                bad_state = True
            _assert(bad_state, "expected chk_docqa_gen_state to reject bogus state")

            # Multiple NULL idempotency_keys allowed; duplicate non-NULL rejected
            for gid, sid, idem in (("g-n1", "s-n1", None), ("g-n2", "s-n2", None), ("g-k1", "s-k1", "idem-1")):
                conn.execute(
                    """
                    INSERT INTO docqa_generations (
                        generation_id, stream_id, principal_id, auth_version, kb_id, idempotency_key, request_fingerprint,
                        no_progress_deadline, absolute_deadline
                    ) VALUES (?, ?, 1, 1, 'kb-1', ?, 'fp1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
                    """,
                    (gid, sid, idem),
                )
            dup_idem = False
            try:
                conn.execute(
                    """
                    INSERT INTO docqa_generations (
                        generation_id, stream_id, principal_id, auth_version, kb_id, idempotency_key, request_fingerprint,
                        no_progress_deadline, absolute_deadline
                    ) VALUES ('g-k2', 's-k2', 1, 1, 'kb-1', 'idem-1', 'fp1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
                    """
                )
            except sqlite3.IntegrityError:
                dup_idem = True
            _assert(dup_idem, "expected uq_docqa_gen_scope_idem to reject duplicate non-NULL idempotency_key")

            # Child events: multiple non-terminal allowed; 2nd terminal blocked by uq_docqa_stream_events_terminal
            conn.execute(
                """
                INSERT INTO docqa_stream_events (generation_id, stream_id, seq, kind, payload_json)
                VALUES ('g-n1', 's-n1', 1, 'started', '{}'), ('g-n1', 's-n1', 2, 'text_delta', '{"delta":"hi"}'),
                       ('g-n1', 's-n1', 3, 'completed', '{"answer":"hi"}')
                """
            )
            dup_term = False
            try:
                conn.execute(
                    """
                    INSERT INTO docqa_stream_events (generation_id, stream_id, seq, kind, payload_json)
                    VALUES ('g-n1', 's-n1', 4, 'failed', '{"error_code":"AUTHORIZATION_REVOKED"}')
                    """
                )
            except sqlite3.IntegrityError:
                dup_term = True
            _assert(dup_term, "expected uq_docqa_stream_events_terminal to block 2nd terminal event")

            bad_kind = False
            try:
                conn.execute(
                    """
                    INSERT INTO docqa_stream_events (generation_id, stream_id, seq, kind, payload_json)
                    VALUES ('g-n2', 's-n2', 1, 'bogus_kind', '{}')
                    """
                )
            except sqlite3.IntegrityError:
                bad_kind = True
            _assert(bad_kind, "expected chk_docqa_stream_event_kind to reject invalid kind")
            conn.commit()

        dry_rb = _run(db_url, env_file, "--action", "rollback", "--dry-run", "--database-url", db_url)
        _assert(dry_rb.returncode == 0, f"rollback dry-run failed: {dry_rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"dry-run rollback dropped {t}")

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, t), f"rollback left {t}")

        rb2 = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb2.returncode == 0, f"idempotent rollback failed: {rb2.stderr}")

        remig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(remig.returncode == 0, f"remigrate failed: {remig.stderr}")
        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"remigrate missing {t}")


def _test_orm_create_all_raw_sql_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi060-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        os.environ["ADMIN_DATABASE_URL"] = db_url
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.database import Base  # noqa: E402
        from admin.models import AdminUser, DocQAGeneration, DocQAStreamEvent  # noqa: F401, E402

        engine = create_engine(db_url, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        Base.metadata.create_all(bind=engine)
        engine.dispose()

        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"ORM create_all missing {t}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("INSERT INTO admin_users (id, username, email, password_hash, is_active, auth_version) VALUES (1, 'alice', 'a@b', 'x', 1, 1)")
            conn.execute(
                """
                INSERT INTO docqa_generations (
                    generation_id, stream_id, principal_id, auth_version, kb_id, request_fingerprint,
                    no_progress_deadline, absolute_deadline
                ) VALUES ('orm-g1', 'orm-s1', 1, 1, 'kb-orm', 'fp-orm', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
                """
            )
            conn.execute(
                """
                INSERT INTO docqa_stream_events (generation_id, stream_id, seq, kind, payload_json)
                VALUES ('orm-g1', 'orm-s1', 1, 'started', '{}')
                """
            )
            conn.commit()

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"ORM rollback failed: {rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, t), f"ORM rollback left {t}")


def main() -> int:
    _test_migrate_constraints_and_child_first_rollback()
    _test_orm_create_all_raw_sql_and_rollback()
    print("CHECK_MIGRATE_GENERATIONS_AND_STREAMS_ROLLBACK_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
