#!/usr/bin/env python3
"""Offline SQLite unit verification for GI-WO-050.03..07 publication & multi-leg GC service."""
from __future__ import annotations

import os
import sqlite3
import sys
import tempfile
from datetime import datetime, timedelta, timezone
from pathlib import Path

from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _setup_sqlite_env(tmpdir: str):
    db_path = Path(tmpdir) / "pub_gc_unit.sqlite3"
    env_file = Path(tmpdir) / "backend.env"
    db_url = f"sqlite:///{db_path}"
    env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")
    os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    os.environ["ADMIN_DATABASE_URL"] = db_url
    if str(BACKEND_DIR) not in sys.path:
        sys.path.insert(0, str(BACKEND_DIR))

    from admin.database import Base  # noqa: E402
    import admin.models  # noqa: F401, E402

    engine = create_engine(db_url, future=True)
    if engine.dialect.name != "sqlite":
        raise SystemExit(9)
    Base.metadata.create_all(bind=engine)
    # Create chunk_revisions minimal DDL matching m5a contract for unit TX parity
    with engine.begin() as conn:
        conn.execute(
            text(
                """
                CREATE TABLE IF NOT EXISTS chunk_revisions (
                    revision_id INTEGER PRIMARY KEY AUTOINCREMENT,
                    kb_id VARCHAR(100) NOT NULL,
                    tenant_id VARCHAR(100) NOT NULL,
                    project_id VARCHAR(100) NOT NULL,
                    doc_id VARCHAR(64) NOT NULL,
                    chunk_id VARCHAR(128) NOT NULL,
                    source_content TEXT NOT NULL,
                    source_content_hash VARCHAR(64) NOT NULL,
                    content TEXT NOT NULL,
                    content_hash VARCHAR(64) NOT NULL,
                    content_revision INTEGER NOT NULL,
                    revision_status VARCHAR(20) NOT NULL DEFAULT 'current',
                    graph_status VARCHAR(20) NOT NULL DEFAULT 'pending',
                    vector_status VARCHAR(20) NOT NULL DEFAULT 'pending',
                    graph_content_revision INTEGER NULL,
                    vector_content_revision INTEGER NULL,
                    revision_source VARCHAR(32) NOT NULL,
                    source_version VARCHAR(100) NULL,
                    parser_version VARCHAR(50) NULL,
                    edited_by INTEGER NULL,
                    edited_at DATETIME DEFAULT CURRENT_TIMESTAMP,
                    reason VARCHAR(255) NULL,
                    trace_id VARCHAR(100) NULL
                )
                """
            )
        )
        conn.execute(
            text(
                "CREATE UNIQUE INDEX IF NOT EXISTS uq_chunk_revisions_current "
                "ON chunk_revisions (kb_id, chunk_id) WHERE revision_status = 'current'"
            )
        )
    SessionMaker = sessionmaker(autocommit=False, autoflush=False, bind=engine)
    return engine, SessionMaker, db_path


def _seed_core_rows(SessionMaker, now: datetime) -> None:
    from admin.models import AdminJob, AdminJobTarget, AdminUser, KnowledgeBase, KnowledgeBaseDocument

    db = SessionMaker()
    try:
        db.add(
            AdminUser(
                id=1,
                username="alice",
                email="alice@example.invalid",
                password_hash="x",
                is_active=True,
                auth_version=1,
            )
        )
        db.add(
            KnowledgeBase(
                id="kb-1",
                tenant_id="t-1",
                project_id="p-1",
                name="KB 1",
                status="active",
                storage_prefix="kb-1",
                created_by=1,
                updated_by=1,
            )
        )
        for doc_id, sha in (("doc-a", "a" * 64), ("doc-b", "b" * 64)):
            db.add(
                KnowledgeBaseDocument(
                    doc_id=doc_id,
                    kb_id="kb-1",
                    tenant_id="t-1",
                    project_id="p-1",
                    name=f"{doc_id}.txt",
                    relative_path=f"{doc_id}.txt",
                    sha256=sha,
                    version=1,
                    delete_epoch=0,
                    status="uploaded",
                )
            )
        db.add(
            AdminJob(
                id=10,
                job_type="build_graph",
                status="running",
                kb_id="kb-1",
                tenant_id="t-1",
                project_id="p-1",
                requested_by=1,
                requested_auth_version=1,
                execution_plane="user",
                claim_epoch=1,
                run_round=1,
                version=1,
                cancel_requested=False,
            )
        )
        exp = (now + timedelta(minutes=10)).replace(tzinfo=None)
        for doc_id in ("doc-a", "doc-b"):
            db.add(
                AdminJobTarget(
                    job_id=10,
                    kb_id="kb-1",
                    doc_id=doc_id,
                    state="running",
                    claim_epoch=1,
                    attempt=1,
                    claimed_by="w-1",
                    claim_expires_at=exp,
                    source_version=1,
                    delete_epoch=0,
                )
            )
        db.commit()
    finally:
        db.close()


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="gi050-unit-") as tmpdir:
        engine, SessionMaker, db_path = _setup_sqlite_env(tmpdir)
        t0 = datetime(2026, 11, 22, 12, 0, 0, tzinfo=timezone.utc)
        now_box = [t0]
        now_fn = lambda: now_box[0]  # noqa: E731
        _seed_core_rows(SessionMaker, t0)

        from admin.models import (
            AdminJob,
            AdminJobTarget,
            AdminUser,
            DocumentPublication,
            DocumentUploadStaging,
            KnowledgeBaseDocument,
            PublicationGCLedger,
            PublicationManifest,
        )
        from admin.services.job_service import job_service
        from services.publication_service import (
            AuthorizationRevokedError,
            EmptyChunkRevisionsError,
            GCFencingError,
            IdempotencyConflictError,
            JobCancelledError,
            LeaseFencedError,
            ReadabilityGateError,
            RevisionDigestMismatchError,
            StaleDocumentVersionError,
            StaleGenerationError,
            acquire_reader_pin,
            claim_manifest_for_gc,
            commit_publication,
            compute_revision_digest,
            reconcile_manifest_gc,
            record_readability_receipt,
            release_reader_pin,
            stage_publication_manifest,
            write_revisions_fenced,
        )

        # 1. Canonical digest cross-order & empty sentinel
        _assert(compute_revision_digest({}) == "", "empty digest must be empty sentinel")
        d1 = compute_revision_digest({"c-b": 2, "c-a": 1, "c-\u4e2d": 3})
        d2 = compute_revision_digest([("c-\u4e2d", 3), ("c-a", 1), ("c-b", 2)])
        _assert(d1 == d2 and len(d1) == 64, "digest must be UTF-8 byte-order invariant")

        db = SessionMaker()
        try:
            # 2. write_revisions_fenced negative checks produce 0 chunk_revisions rows
            for label, exc_cls, kwargs in (
                ("stale_epoch", LeaseFencedError, {"target_claim_epoch": 99}),
                ("wrong_worker", LeaseFencedError, {"worker_id": "w-other"}),
                ("stale_version", StaleDocumentVersionError, {"expected_source_version": 2}),
                ("stale_del_epoch", StaleDocumentVersionError, {"expected_delete_epoch": 1}),
                ("revoked_auth", AuthorizationRevokedError, {"expected_auth_version": 2}),
            ):
                raised = False
                try:
                    params = {
                        "job_id": 10,
                        "kb_id": "kb-1",
                        "tenant_id": "t-1",
                        "project_id": "p-1",
                        "doc_id": "doc-a",
                        "chunks": [{"chunk_id": "c-1", "doc_id": "doc-a", "text": "hello"}],
                        "target_claim_epoch": 1,
                        "worker_id": "w-1",
                        "expected_source_version": 1,
                        "expected_delete_epoch": 0,
                        "expected_auth_version": 1,
                        "operator_id": 1,
                        "now_fn": now_fn,
                    }
                    params.update(kwargs)
                    write_revisions_fenced(db, **params)
                except exc_cls:
                    raised = True
                _assert(raised, f"expected {exc_cls.__name__} for {label}")
            cnt = db.execute(text("SELECT COUNT(*) FROM chunk_revisions")).scalar()
            _assert(cnt == 0, f"expected 0 chunk_revisions after fenced rejections, got {cnt}")

            # 3. stage empty fails, then happy write_revisions_fenced -> stage g1
            empty_raised = False
            try:
                stage_publication_manifest(
                    db,
                    kb_id="kb-1",
                    doc_id="doc-a",
                    job_id=10,
                    target_claim_epoch=1,
                    worker_id="w-1",
                    source_version=1,
                    delete_epoch=0,
                    expected_current_generation=0,
                    now_fn=now_fn,
                )
            except EmptyChunkRevisionsError:
                empty_raised = True
            _assert(empty_raised, "stage with 0 chunk_revisions must fail")

            rev_res = write_revisions_fenced(
                db,
                job_id=10,
                kb_id="kb-1",
                tenant_id="t-1",
                project_id="p-1",
                doc_id="doc-a",
                chunks=[{"chunk_id": "c-2", "doc_id": "doc-a", "text": "world"}, {"chunk_id": "c-1", "doc_id": "doc-a", "text": "hello"}],
                target_claim_epoch=1,
                worker_id="w-1",
                expected_source_version=1,
                expected_delete_epoch=0,
                expected_auth_version=1,
                operator_id=1,
                now_fn=now_fn,
            )
            _assert(rev_res["revisions"] == {"c-1": 1, "c-2": 1}, f"unexpected revisions: {rev_res}")

            # source_version stored as string '1'
            sv = db.execute(text("SELECT source_version FROM chunk_revisions WHERE doc_id='doc-a' LIMIT 1")).scalar()
            _assert(sv == "1", f"expected source_version='1', got {sv!r}")

            m1 = stage_publication_manifest(
                db,
                kb_id="kb-1",
                doc_id="doc-a",
                job_id=10,
                target_claim_epoch=1,
                worker_id="w-1",
                source_version=1,
                delete_epoch=0,
                expected_current_generation=0,
                chunk_revisions=rev_res["revisions"],
                vector_namespace="vec-g1",
                vector_required=False,
                staging_id="st-g1",
                now_fn=now_fn,
            )
            _assert(m1.state == "staging" and m1.generation == 1, f"bad m1: {m1.state}, {m1.generation}")

            # Readability negative: claimed vector absent -> failed
            vec_fail = False
            try:
                record_readability_receipt(
                    db,
                    manifest_id=m1.manifest_id,
                    receipt={
                        "kb_id": "kb-1",
                        "doc_id": "doc-a",
                        "generation": 1,
                        "target_claim_epoch": 1,
                        "revision_digest": m1.revision_digest,
                        "graph": {"artifact_key": m1.graph_namespace, "probe_readable": True},
                        "vector": {"artifact_key": "vec-g1", "probe_readable": True},
                    },
                    verified_artifacts={"graph": {m1.graph_namespace}, "vector": set()},
                    now_fn=now_fn,
                )
            except ReadabilityGateError:
                vec_fail = True
            _assert(vec_fail, "expected unverified vector leg to fail gate")
            db.refresh(m1)
            _assert(m1.state == "failed" and m1.vector_status == "failed", f"expected failed m1, got {m1.state}/{m1.vector_status}")

            # Stage m2 (generation=2) with optional skipped vector leg & verify ready
            m2 = stage_publication_manifest(
                db,
                kb_id="kb-1",
                doc_id="doc-a",
                job_id=10,
                target_claim_epoch=1,
                worker_id="w-1",
                source_version=1,
                delete_epoch=0,
                expected_current_generation=0,
                chunk_revisions=rev_res["revisions"],
                vector_namespace=None,
                vector_required=False,
                staging_id="st-g2",
                now_fn=now_fn,
            )
            _assert(m2.generation == 2, f"expected generation=2 after failed gen=1, got {m2.generation}")

            m2 = record_readability_receipt(
                db,
                manifest_id=m2.manifest_id,
                receipt={
                    "kb_id": "kb-1",
                    "doc_id": "doc-a",
                    "generation": 2,
                    "target_claim_epoch": 1,
                    "revision_digest": m2.revision_digest,
                    "graph": {"artifact_key": m2.graph_namespace, "probe_readable": True},
                },
                verified_artifacts={"graph": {m2.graph_namespace}},
                now_fn=now_fn,
            )
            _assert(m2.state == "ready" and m2.graph_status == "ready" and m2.vector_status == "skipped", "optional empty vector must record skipped")

            # 4. before_commit_hook abort leaves 0 mutations across all 4 tables
            hook_raised = False
            try:
                def _boom():
                    raise RuntimeError("injected pre-commit crash")
                commit_publication(
                    db,
                    job_id=10,
                    kb_id="kb-1",
                    doc_id="doc-a",
                    manifest_id=m2.manifest_id,
                    target_claim_epoch=1,
                    worker_id="w-1",
                    expected_source_version=1,
                    expected_delete_epoch=0,
                    expected_current_generation=0,
                    expected_auth_version=1,
                    operator_id=1,
                    idempotency_key="idem-pub-a",
                    before_commit_hook=_boom,
                    now_fn=now_fn,
                )
            except RuntimeError as exc:
                hook_raised = "pre-commit" in str(exc)
            _assert(hook_raised, "before_commit_hook crash expected")
            _assert(db.query(DocumentPublication).count() == 0, "hook rollback left document_publications row")
            t_a = db.query(AdminJobTarget).filter_by(job_id=10, doc_id="doc-a").one()
            _assert(t_a.state == "running" and t_a.publication_ref is None, "hook rollback mutated target")

            # 5. Clean atomic commit of doc-a while doc-b stays running -> parent job stays running
            c_res = commit_publication(
                db,
                job_id=10,
                kb_id="kb-1",
                doc_id="doc-a",
                manifest_id=m2.manifest_id,
                target_claim_epoch=1,
                worker_id="w-1",
                expected_source_version=1,
                expected_delete_epoch=0,
                expected_current_generation=0,
                expected_auth_version=1,
                operator_id=1,
                idempotency_key="idem-pub-a",
                retention_seconds=60,
                now_fn=now_fn,
            )
            _assert(c_res["replayed"] is False and c_res["generation"] == 2, f"unexpected commit res: {c_res}")
            j10 = db.query(AdminJob).filter_by(id=10).one()
            _assert(j10.status == "running", f"multi-target parent job must stay running while doc-b running, got {j10.status}")

            # Replay with valid auth succeeds identically; conflict raises; revoked auth rejects replay
            replay = commit_publication(
                db,
                job_id=10,
                kb_id="kb-1",
                doc_id="doc-a",
                manifest_id=m2.manifest_id,
                target_claim_epoch=1,
                worker_id="w-1",
                expected_source_version=1,
                expected_delete_epoch=0,
                expected_current_generation=0,
                expected_auth_version=1,
                operator_id=1,
                idempotency_key="idem-pub-a",
                now_fn=now_fn,
            )
            _assert(replay["replayed"] is True and replay["publication_ref"] == m2.manifest_id, f"bad replay: {replay}")

            conflict_raised = False
            try:
                commit_publication(
                    db,
                    job_id=10,
                    kb_id="kb-1",
                    doc_id="doc-a",
                    manifest_id="other-manifest",
                    target_claim_epoch=1,
                    worker_id="w-1",
                    expected_source_version=1,
                    expected_delete_epoch=0,
                    expected_current_generation=0,
                    expected_auth_version=1,
                    operator_id=1,
                    idempotency_key="idem-pub-a",
                    now_fn=now_fn,
                )
            except IdempotencyConflictError:
                conflict_raised = True
            _assert(conflict_raised, "expected IdempotencyConflictError on conflicting manifest_id")

            # Bump user auth_version=2 -> replay MUST reject fail-closed
            u1 = db.query(AdminUser).filter_by(id=1).one()
            u1.auth_version = 2
            db.commit()
            revoked_replay = False
            try:
                commit_publication(
                    db,
                    job_id=10,
                    kb_id="kb-1",
                    doc_id="doc-a",
                    manifest_id=m2.manifest_id,
                    target_claim_epoch=1,
                    worker_id="w-1",
                    expected_source_version=1,
                    expected_delete_epoch=0,
                    expected_current_generation=0,
                    expected_auth_version=1,
                    operator_id=1,
                    idempotency_key="idem-pub-a",
                    now_fn=now_fn,
                )
            except AuthorizationRevokedError:
                revoked_replay = True
            _assert(revoked_replay, "revoked auth_version must block replay too")
            u1.auth_version = 1
            db.commit()

            # 6. Cancel-vs-Publish F-J03: cancel_job cancels doc-b ONLY, preserves succeeded doc-a -> partial_success
            cancel_item = job_service.cancel_job(db, 10)
            _assert(cancel_item.status == "cancelled", f"expected parent cancelled, got {cancel_item.status}")
            t_a = db.query(AdminJobTarget).filter_by(job_id=10, doc_id="doc-a").one()
            t_b = db.query(AdminJobTarget).filter_by(job_id=10, doc_id="doc-b").one()
            _assert(t_a.state == "succeeded" and t_b.state == "cancelled", f"bad states A={t_a.state} B={t_b.state}")
            _assert(cancel_item.result["outcome"] == "partial_success", f"expected partial_success: {cancel_item.result}")

            # 7. Supersede g2 with g3 on new job 11, verify reader pin + GC hold/retention/live-staging guards + partial crash + idempotent rerun
            db.add(
                AdminJob(
                    id=11,
                    job_type="build_graph",
                    status="running",
                    kb_id="kb-1",
                    tenant_id="t-1",
                    project_id="p-1",
                    requested_by=1,
                    requested_auth_version=1,
                    execution_plane="user",
                    claim_epoch=1,
                    run_round=1,
                    version=1,
                    cancel_requested=False,
                )
            )
            db.add(
                AdminJobTarget(
                    job_id=11,
                    kb_id="kb-1",
                    doc_id="doc-a",
                    state="running",
                    claim_epoch=1,
                    attempt=1,
                    claimed_by="w-2",
                    claim_expires_at=(t0 + timedelta(minutes=10)).replace(tzinfo=None),
                    source_version=1,
                    delete_epoch=0,
                )
            )
            db.commit()

            m3 = stage_publication_manifest(
                db,
                kb_id="kb-1",
                doc_id="doc-a",
                job_id=11,
                target_claim_epoch=1,
                worker_id="w-2",
                source_version=1,
                delete_epoch=0,
                expected_current_generation=2,
                chunk_revisions=rev_res["revisions"],
                vector_namespace="vec-g3",
                vector_required=True,
                staging_id="st-g3",
                now_fn=now_fn,
            )
            m3 = record_readability_receipt(
                db,
                manifest_id=m3.manifest_id,
                receipt={
                    "kb_id": "kb-1",
                    "doc_id": "doc-a",
                    "generation": 3,
                    "target_claim_epoch": 1,
                    "revision_digest": m3.revision_digest,
                    "graph": {"artifact_key": m3.graph_namespace, "probe_readable": True},
                    "vector": {"artifact_key": "vec-g3", "probe_readable": True},
                },
                verified_artifacts={"graph": {m3.graph_namespace}, "vector": {"vec-g3"}},
                now_fn=now_fn,
            )
            commit_publication(
                db,
                job_id=11,
                kb_id="kb-1",
                doc_id="doc-a",
                manifest_id=m3.manifest_id,
                target_claim_epoch=1,
                worker_id="w-2",
                expected_source_version=1,
                expected_delete_epoch=0,
                expected_current_generation=2,
                expected_auth_version=1,
                operator_id=1,
                retention_seconds=60,
                now_fn=now_fn,
            )
            db.refresh(m2)
            _assert(m2.state == "retired", f"m2 must become retired, got {m2.state}")

            # Pin blocks GC even after retention expires; live staging blocks GC; holds block GC
            pin = acquire_reader_pin(db, manifest_id=m2.manifest_id, reader_id="qa-1", ttl_seconds=300, now_fn=now_fn)
            now_box[0] = t0 + timedelta(seconds=120)  # retention expired (60s), pin still valid (300s)
            _assert(not claim_manifest_for_gc(db, manifest_id=m2.manifest_id, cleaner_id="gc-1", now_fn=now_fn)["claimed"], "pin must block GC")
            release_reader_pin(db, pin_id=pin.pin_id, now_fn=now_fn)

            # Live staging guard (F-P05-07): matching staged row blocks GC even with released pin & expired retention
            st_row = DocumentUploadStaging(
                staging_id="st-g2",
                kb_id="kb-1",
                tenant_id="t-1",
                project_id="p-1",
                request_fingerprint="fp",
                original_name="a.txt",
                staged_rel_path=m2.file_key,
                size=10,
                sha256="c" * 64,
                state="staged",
                state_epoch=1,
            )
            db.add(st_row)
            db.commit()
            _assert(claim_manifest_for_gc(db, manifest_id=m2.manifest_id, cleaner_id="gc-1", now_fn=now_fn)["reason"] == "LIVE_STAGING_BINDING", "live staging must block GC")
            st_row.state = "collected"
            db.commit()

            # Legal hold guard
            m2.legal_hold = True
            db.commit()
            _assert(claim_manifest_for_gc(db, manifest_id=m2.manifest_id, cleaner_id="gc-1", now_fn=now_fn)["reason"] == "HOLD_ACTIVE", "legal_hold must block GC")
            m2.legal_hold = False
            db.commit()

            # Claim m2 & reconcile with fail_after_leg="file", then rerun idempotently
            claim = claim_manifest_for_gc(db, manifest_id=m2.manifest_id, cleaner_id="gc-1", now_fn=now_fn)
            _assert(claim["claimed"] is True and claim["cleaning_epoch"] == 1, f"claim failed: {claim}")
            deleted_log = []
            deleters = {
                "file": lambda k: deleted_log.append(("file", k)),
                "graph": lambda k: deleted_log.append(("graph", k)),
                "vector": lambda k: deleted_log.append(("vector", k)),
            }
            crashed = False
            try:
                reconcile_manifest_gc(
                    db,
                    manifest_id=m2.manifest_id,
                    cleaner_id="gc-1",
                    cleaning_epoch=1,
                    deleters=deleters,
                    fail_after_leg="file",
                    now_fn=now_fn,
                )
            except RuntimeError:
                crashed = True
            _assert(crashed and len(deleted_log) == 1, f"expected crash after 1 delete: {deleted_log}")

            # Rerun resumes ONLY remaining leg(s) (vector was skipped for m2)
            rec2 = reconcile_manifest_gc(
                db,
                manifest_id=m2.manifest_id,
                cleaner_id="gc-1",
                cleaning_epoch=1,
                deleters=deleters,
                now_fn=now_fn,
            )
            _assert(rec2["full_purged"] is True and rec2["state"] == "purged" and rec2["replayed"] is False, f"bad rec2: {rec2}")
            _assert(len(deleted_log) == 2, f"expected file+graph deleted only (vector skipped), got {deleted_log}")

            # Already-purged idempotent replay (0 deletions)
            rec3 = reconcile_manifest_gc(
                db,
                manifest_id=m2.manifest_id,
                cleaner_id="gc-1",
                cleaning_epoch=1,
                deleters=deleters,
                now_fn=now_fn,
            )
            _assert(rec3["replayed"] is True and rec3["deleted_calls"] == 0, f"bad rec3: {rec3}")
        finally:
            db.close()
        engine.dispose()

    print("CHECK_PUBLICATION_AND_GC_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
