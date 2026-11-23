#!/usr/bin/env python3
"""Verify document_upload_stagings and knowledge_base_documents tombstone migration & rollback."""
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
SCRIPT = REPO_ROOT / "backend" / "admin" / "migrate_document_upload_staging.py"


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


def _columns(db_path: Path, table_name: str) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute(f"PRAGMA table_info({table_name})").fetchall()
    return {str(row[1]) for row in rows}


def _indexes(db_path: Path, table_name: str) -> set[str]:
    with sqlite3.connect(db_path) as conn:
        rows = conn.execute(f"PRAGMA index_list({table_name})").fetchall()
    return {str(row[1]) for row in rows if not str(row[1]).startswith("sqlite_autoindex_")}


def _indexed_columns(db_path: Path, table_name: str) -> set[str]:
    cols: set[str] = set()
    with sqlite3.connect(db_path) as conn:
        for idx in _indexes(db_path, table_name):
            info = conn.execute(f"PRAGMA index_info({idx})").fetchall()
            for row in info:
                if row[2]:
                    cols.add(str(row[2]))
    return cols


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


def _test_legacy_migration_and_rollback() -> None:
    with tempfile.TemporaryDirectory(prefix="graphinsight-migrate-doc-staging-") as tmpdir:
        db_path = Path(tmpdir) / "admin.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        with sqlite3.connect(db_path) as conn:
            conn.execute(
                """
                CREATE TABLE knowledge_base_documents (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    doc_id VARCHAR(64) NOT NULL UNIQUE,
                    kb_id VARCHAR(100) NOT NULL,
                    tenant_id VARCHAR(100) NOT NULL,
                    project_id VARCHAR(100) NOT NULL,
                    name VARCHAR(255) NOT NULL,
                    relative_path VARCHAR(500) NOT NULL,
                    source_type VARCHAR(20) NOT NULL DEFAULT 'upload',
                    size BIGINT NOT NULL DEFAULT 0,
                    sha256 VARCHAR(64) NOT NULL,
                    version INTEGER NOT NULL DEFAULT 1,
                    status VARCHAR(20) NOT NULL DEFAULT 'uploaded',
                    graph_status VARCHAR(20) NOT NULL DEFAULT 'pending',
                    vector_status VARCHAR(20) NOT NULL DEFAULT 'pending'
                )
                """
            )
            conn.execute(
                """
                INSERT INTO knowledge_base_documents (
                    doc_id, kb_id, tenant_id, project_id, name, relative_path, sha256
                ) VALUES ('doc-1', 'kb-1', 't-1', 'p-1', 'a.txt', 'a.txt', 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa')
                """
            )
            conn.commit()

        baseline = _columns(db_path, "knowledge_base_documents")

        dry_migrate = _run(db_url, env_file, "--dry-run")
        _assert(dry_migrate.returncode == 0, f"migrate dry-run failed: {dry_migrate.stdout}\n{dry_migrate.stderr}")
        _assert(not _table_exists(db_path, "document_upload_stagings"), "dry-run created staging table")
        _assert(_columns(db_path, "knowledge_base_documents") == baseline, "dry-run altered document columns")

        migrate = _run(db_url, env_file, "--action", "migrate")
        _assert(migrate.returncode == 0, f"migrate failed: {migrate.stdout}\n{migrate.stderr}")
        _assert(_table_exists(db_path, "document_upload_stagings"), "staging table missing after migrate")
        after_cols = _columns(db_path, "knowledge_base_documents")
        _assert({"delete_epoch", "deleted_at"}.issubset(after_cols), f"tombstone columns missing: {after_cols}")

        indexed_cols = _indexed_columns(db_path, "knowledge_base_documents")
        _assert("delete_epoch" not in indexed_cols and "deleted_at" not in indexed_cols, f"unexpected indexes on {indexed_cols}")

        with sqlite3.connect(db_path) as conn:
            row = conn.execute("SELECT delete_epoch, deleted_at FROM knowledge_base_documents WHERE doc_id = 'doc-1'").fetchone()
            _assert(row == (0, None), f"expected legacy row=(0, None), got {row}")

            # Reject negative delete_epoch
            bad_epoch = False
            try:
                conn.execute("UPDATE knowledge_base_documents SET delete_epoch = -1 WHERE doc_id = 'doc-1'")
            except sqlite3.IntegrityError:
                bad_epoch = True
            _assert(bad_epoch, "expected CHECK (delete_epoch >= 0) to reject -1")

            # Reject bad staging state
            bad_state = False
            try:
                conn.execute(
                    """
                    INSERT INTO document_upload_stagings (
                        staging_id, kb_id, tenant_id, project_id, request_fingerprint,
                        original_name, staged_rel_path, size, sha256, state, state_epoch
                    ) VALUES ('st-bad', 'kb-1', 't-1', 'p-1', 'fp', 'a.txt', '.staging/st-bad/payload.bin', 1, 'h1', 'bad', 1)
                    """
                )
            except sqlite3.IntegrityError:
                bad_state = True
            _assert(bad_state, "expected CHECK constraint on state to reject 'bad'")

            # Reject state_epoch=0
            bad_state_epoch = False
            try:
                conn.execute(
                    """
                    INSERT INTO document_upload_stagings (
                        staging_id, kb_id, tenant_id, project_id, request_fingerprint,
                        original_name, staged_rel_path, size, sha256, state, state_epoch
                    ) VALUES ('st-bad-epoch', 'kb-1', 't-1', 'p-1', 'fp', 'a.txt', '.staging/st-bad-epoch/payload.bin', 1, 'h1', 'staged', 0)
                    """
                )
            except sqlite3.IntegrityError:
                bad_state_epoch = True
            _assert(bad_state_epoch, "expected CHECK constraint on state_epoch to reject 0")

            # Partial unique index allows multiple 'abandoned' rows for same (kb_id, idempotency_key)
            for idx in (1, 2):
                conn.execute(
                    """
                    INSERT INTO document_upload_stagings (
                        staging_id, kb_id, tenant_id, project_id, idempotency_key,
                        request_fingerprint, original_name, staged_rel_path, size, sha256, state, state_epoch
                    ) VALUES (?, 'kb-1', 't-1', 'p-1', 'idem-k', 'fp', 'a.txt', '.staging/s/payload.bin', 3, 'h1', 'abandoned', 2)
                    """,
                    (f"st-abandoned-{idx}",),
                )
            # And allows one 'bound' row, rejecting a second 'bound' row for same (kb_id, idempotency_key)
            conn.execute(
                """
                INSERT INTO document_upload_stagings (
                    staging_id, kb_id, tenant_id, project_id, idempotency_key,
                    request_fingerprint, original_name, staged_rel_path, size, sha256, state, state_epoch, bound_doc_id
                ) VALUES ('st-bound-1', 'kb-1', 't-1', 'p-1', 'idem-k', 'fp', 'a.txt', '.staging/s/payload.bin', 3, 'h1', 'bound', 2, 'doc-1')
                """
            )
            dup_bound = False
            try:
                conn.execute(
                    """
                    INSERT INTO document_upload_stagings (
                        staging_id, kb_id, tenant_id, project_id, idempotency_key,
                        request_fingerprint, original_name, staged_rel_path, size, sha256, state, state_epoch, bound_doc_id
                    ) VALUES ('st-bound-2', 'kb-1', 't-1', 'p-1', 'idem-k', 'fp', 'a.txt', '.staging/s/payload.bin', 3, 'h1', 'bound', 2, 'doc-1')
                    """
                )
            except sqlite3.IntegrityError:
                dup_bound = True
            _assert(dup_bound, "expected partial unique index to forbid duplicate bound (kb_id, idempotency_key)")
            conn.commit()

        migrate_again = _run(db_url, env_file, "--action", "migrate")
        _assert(migrate_again.returncode == 0, f"idempotent migrate failed: {migrate_again.stdout}\n{migrate_again.stderr}")

        dry_rollback = _run(db_url, env_file, "--action", "rollback", "--dry-run")
        _assert(dry_rollback.returncode == 0, f"rollback dry-run failed: {dry_rollback.stdout}\n{dry_rollback.stderr}")
        _assert(_table_exists(db_path, "document_upload_stagings"), "rollback dry-run dropped staging table")

        rollback = _run(db_url, env_file, "--action", "rollback")
        _assert(rollback.returncode == 0, f"rollback failed: {rollback.stdout}\n{rollback.stderr}")
        _assert(not _table_exists(db_path, "document_upload_stagings"), "staging table survived rollback")
        _assert(_columns(db_path, "knowledge_base_documents") == baseline, f"unexpected columns after rollback: {_columns(db_path, 'knowledge_base_documents')}")

        rollback_again = _run(db_url, env_file, "--action", "rollback")
        _assert(rollback_again.returncode == 0, f"idempotent rollback failed: {rollback_again.stdout}\n{rollback_again.stderr}")

        remigrate = _run(db_url, env_file, "--action", "migrate")
        _assert(remigrate.returncode == 0, f"re-migrate failed: {remigrate.stdout}\n{remigrate.stderr}")
        _assert(_table_exists(db_path, "document_upload_stagings"), "staging table missing after re-migrate")
        _assert({"delete_epoch", "deleted_at"}.issubset(_columns(db_path, "knowledge_base_documents")), "tombstone columns missing after re-migrate")


def _test_orm_create_all_rollback_compatibility() -> None:
    """Verify ADV-6A-04: Base.metadata.create_all SQLite DB drops delete_epoch cleanly without CheckConstraint lock."""
    with tempfile.TemporaryDirectory(prefix="graphinsight-orm-doc-staging-") as tmpdir:
        db_path = Path(tmpdir) / "orm.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        os.environ["ADMIN_DATABASE_URL"] = db_url
        if str(BACKEND_DIR) not in sys.path:
            sys.path.insert(0, str(BACKEND_DIR))
        from admin.database import Base  # noqa: E402
        from admin.models import AdminUser, DocumentUploadStaging, KnowledgeBaseDocument  # noqa: F401, E402

        engine = create_engine(db_url, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        Base.metadata.create_all(bind=engine)
        engine.dispose()

        _assert({"delete_epoch", "deleted_at"}.issubset(_columns(db_path, "knowledge_base_documents")), "ORM missing tombstone columns")
        _assert(_table_exists(db_path, "document_upload_stagings"), "ORM missing staging table")

        rollback = _run(db_url, env_file, "--action", "rollback")
        _assert(rollback.returncode == 0, f"ORM SQLite rollback failed: {rollback.stdout}\n{rollback.stderr}")
        _assert(not _table_exists(db_path, "document_upload_stagings"), "ORM staging table survived rollback")
        cols_after = _columns(db_path, "knowledge_base_documents")
        _assert("delete_epoch" not in cols_after and "deleted_at" not in cols_after, f"ORM columns survived rollback: {cols_after}")

        remigrate = _run(db_url, env_file, "--action", "migrate")
        _assert(remigrate.returncode == 0, f"ORM re-migrate failed: {remigrate.stdout}\n{remigrate.stderr}")


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    _test_legacy_migration_and_rollback()
    _test_orm_create_all_rollback_compatibility()
    print("MIGRATE_DOCUMENT_UPLOAD_STAGING_ROLLBACK_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
