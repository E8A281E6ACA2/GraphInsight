#!/usr/bin/env python3
"""Verify publication & multi-leg GC SQLite migration, constraints, child-first rollback, and ORM parity."""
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
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_publication_and_gc.py"

EXPECTED_TABLES = {
    "document_publications",
    "publication_manifests",
    "publication_reader_pins",
    "publication_gc_ledger",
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
    with tempfile.TemporaryDirectory(prefix="gi050-pub-mig-") as tmpdir:
        db_path = Path(tmpdir) / "mig.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        with sqlite3.connect(db_path) as conn:
            conn.execute("CREATE TABLE admin_jobs (id INTEGER PRIMARY KEY AUTOINCREMENT, job_type VARCHAR(50))")
            conn.execute("INSERT INTO admin_jobs (job_type) VALUES ('build_graph')")
            conn.commit()

        dry_migrate = _run(db_url, env_file, "--action", "migrate", "--dry-run", "--database-url", db_url)
        _assert(dry_migrate.returncode == 0, f"migrate dry-run failed: {dry_migrate.stdout}\n{dry_migrate.stderr}")
        for t in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, t), f"dry-run created unexpected table {t}")

        migrate = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(migrate.returncode == 0, f"migrate failed: {migrate.stdout}\n{migrate.stderr}")
        migrate_repeat = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(migrate_repeat.returncode == 0, f"idempotent migrate failed: {migrate_repeat.stderr}")

        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"missing table {t}")
        manifest_idxs = _indexes(db_path, "publication_manifests")
        _assert("uq_pub_manifest_kb_doc_idem" in manifest_idxs, f"missing idem index: {manifest_idxs}")
        _assert("ix_pub_manifest_kb_doc_state" in manifest_idxs, f"missing state index: {manifest_idxs}")
        pin_idxs = _indexes(db_path, "publication_reader_pins")
        _assert("ix_pub_pin_manifest_active" in pin_idxs, f"missing pin active index: {pin_idxs}")

        with sqlite3.connect(db_path) as conn:
            conn.execute("PRAGMA foreign_keys = ON")
            # Invalid state rejected
            bad_state = False
            try:
                conn.execute(
                    """
                    INSERT INTO publication_manifests (
                        manifest_id, kb_id, doc_id, generation, revision_digest,
                        graph_namespace, file_key, state
                    ) VALUES ('m-bad', 'kb-1', 'doc-1', 1, 'dig', 'gns', 'f1', 'bogus')
                    """
                )
            except sqlite3.IntegrityError:
                bad_state = True
            _assert(bad_state, "expected chk_pub_manifest_state to reject bogus state")

            # Invalid generation rejected
            bad_gen = False
            try:
                conn.execute(
                    """
                    INSERT INTO publication_manifests (
                        manifest_id, kb_id, doc_id, generation, revision_digest,
                        graph_namespace, file_key, state
                    ) VALUES ('m-gen0', 'kb-1', 'doc-1', 0, 'dig', 'gns', 'f1', 'staging')
                    """
                )
            except sqlite3.IntegrityError:
                bad_gen = True
            _assert(bad_gen, "expected chk_pub_manifest_generation_positive to reject 0")

            # Multiple NULL idempotency_keys allowed; duplicate non-NULL rejected
            conn.execute(
                """
                INSERT INTO publication_manifests (
                    manifest_id, kb_id, doc_id, generation, job_id, revision_digest,
                    graph_namespace, file_key, state, idempotency_key
                ) VALUES ('m-1', 'kb-1', 'doc-1', 1, 1, 'd1', 'gns-1', 'f1', 'published', NULL)
                """
            )
            conn.execute(
                """
                INSERT INTO publication_manifests (
                    manifest_id, kb_id, doc_id, generation, job_id, revision_digest,
                    graph_namespace, file_key, state, idempotency_key
                ) VALUES ('m-2', 'kb-1', 'doc-1', 2, 1, 'd2', 'gns-2', 'f2', 'staging', NULL)
                """
            )
            conn.execute(
                """
                INSERT INTO publication_manifests (
                    manifest_id, kb_id, doc_id, generation, job_id, revision_digest,
                    graph_namespace, file_key, state, idempotency_key
                ) VALUES ('m-3', 'kb-1', 'doc-1', 3, 1, 'd3', 'gns-3', 'f3', 'staging', 'idem-k1')
                """
            )
            dup_idem = False
            try:
                conn.execute(
                    """
                    INSERT INTO publication_manifests (
                        manifest_id, kb_id, doc_id, generation, job_id, revision_digest,
                        graph_namespace, file_key, state, idempotency_key
                    ) VALUES ('m-4', 'kb-1', 'doc-1', 4, 1, 'd4', 'gns-4', 'f4', 'staging', 'idem-k1')
                    """
                )
            except sqlite3.IntegrityError:
                dup_idem = True
            _assert(dup_idem, "expected partial unique index uq_pub_manifest_kb_doc_idem to reject duplicate key")

            # Child rows present during rollback to prove strict child-before-parent drop order
            conn.execute(
                """
                INSERT INTO document_publications (
                    kb_id, doc_id, current_generation, current_manifest_id, current_revision_digest
                ) VALUES ('kb-1', 'doc-1', 1, 'm-1', 'd1')
                """
            )
            conn.execute(
                """
                INSERT INTO publication_reader_pins (
                    pin_id, manifest_id, kb_id, doc_id, generation, reader_id, expires_at
                ) VALUES ('pin-1', 'm-1', 'kb-1', 'doc-1', 1, 'qa-1', CURRENT_TIMESTAMP)
                """
            )
            conn.execute(
                """
                INSERT INTO publication_gc_ledger (
                    manifest_id, leg, artifact_key, status
                ) VALUES ('m-1', 'file', 'f1', 'pending')
                """
            )
            conn.commit()

        dry_rb = _run(db_url, env_file, "--action", "rollback", "--dry-run", "--database-url", db_url)
        _assert(dry_rb.returncode == 0, f"rollback dry-run failed: {dry_rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"dry-run rollback dropped {t}")

        rb = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb.returncode == 0, f"rollback failed: {rb.stdout}\n{rb.stderr}")
        for t in EXPECTED_TABLES:
            _assert(not _table_exists(db_path, t), f"rollback left table {t}")

        rb_repeat = _run(db_url, env_file, "--action", "rollback", "--database-url", db_url)
        _assert(rb_repeat.returncode == 0, f"idempotent rollback failed: {rb_repeat.stderr}")

        remig = _run(db_url, env_file, "--action", "migrate", "--database-url", db_url)
        _assert(remig.returncode == 0, f"remigrate failed: {remig.stderr}")
        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"remigrate missing {t}")


def _test_orm_create_all_raw_sql_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="gi050-pub-orm-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        os.environ["ADMIN_DATABASE_URL"] = db_url
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))

        from admin.database import Base  # noqa: E402
        from admin.models import (  # noqa: F401, E402
            AdminJob,
            DocumentPublication,
            PublicationGCLedger,
            PublicationManifest,
            PublicationReaderPin,
        )

        engine = create_engine(db_url, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        Base.metadata.create_all(bind=engine)
        engine.dispose()

        for t in EXPECTED_TABLES:
            _assert(_table_exists(db_path, t), f"ORM create_all missing {t}")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                """
                INSERT INTO publication_manifests (
                    manifest_id, kb_id, doc_id, generation, revision_digest, graph_namespace, file_key
                ) VALUES ('orm-m1', 'kb-orm', 'doc-orm', 1, 'dig-orm', 'gns-orm', 'file-orm')
                """
            )
            conn.execute(
                """
                INSERT INTO document_publications (
                    kb_id, doc_id, current_generation, current_manifest_id, current_revision_digest
                ) VALUES ('kb-orm', 'doc-orm', 1, 'orm-m1', 'dig-orm')
                """
            )
            conn.execute(
                """
                INSERT INTO publication_reader_pins (
                    pin_id, manifest_id, kb_id, doc_id, generation, reader_id, expires_at
                ) VALUES ('orm-pin', 'orm-m1', 'kb-orm', 'doc-orm', 1, 'qa-orm', CURRENT_TIMESTAMP)
                """
            )
            conn.execute(
                """
                INSERT INTO publication_gc_ledger (
                    manifest_id, leg, artifact_key
                ) VALUES ('orm-m1', 'graph', 'gns-orm')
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
    print("CHECK_MIGRATE_PUBLICATION_AND_GC_ROLLBACK_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
