#!/usr/bin/env python3
"""Offline SQLite unit suite for GI-WO-060.01..06 DocQA generation lifecycle, reaper, SenderPermit & ReadSnapshot."""
from __future__ import annotations

import json
import os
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
    db_path = Path(tmpdir) / "gi060_gen_unit.sqlite3"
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
    return engine, SessionMaker


def _seed(SessionMaker, now: datetime) -> None:
    from admin.models import AdminJob, AdminJobTarget, AdminUser, KnowledgeBase, KnowledgeBaseDocument

    db = SessionMaker()
    try:
        for uid, uname in ((1, "alice"), (2, "bob")):
            db.add(AdminUser(id=uid, username=uname, email=f"{uname}@example.invalid", password_hash="x", is_active=True, auth_version=1))
        db.add(KnowledgeBase(id="kb-1", tenant_id="t-1", project_id="p-1", name="KB 1", status="active", storage_prefix="kb-1", created_by=1, updated_by=1))
        db.add(KnowledgeBase(id="kb-2", tenant_id="t-1", project_id="p-1", name="KB 2", status="active", storage_prefix="kb-2", created_by=1, updated_by=1))
        db.add(KnowledgeBaseDocument(doc_id="doc-a", kb_id="kb-1", tenant_id="t-1", project_id="p-1", name="a.txt", relative_path="a.txt", sha256="a"*64, version=1, delete_epoch=0, status="uploaded"))
        db.add(AdminJob(id=10, job_type="build_graph", status="running", kb_id="kb-1", tenant_id="t-1", project_id="p-1", requested_by=1, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False))
        exp = (now + timedelta(minutes=20)).replace(tzinfo=None)
        db.add(AdminJobTarget(job_id=10, kb_id="kb-1", doc_id="doc-a", state="running", claim_epoch=1, attempt=1, claimed_by="w-1", claim_expires_at=exp, source_version=1, delete_epoch=0))
        db.commit()
    finally:
        db.close()


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="gi060-gen-") as tmpdir:
        _, SessionMaker = _setup_sqlite_env(tmpdir)
        t0 = datetime(2026, 11, 22, 18, 0, 0, tzinfo=timezone.utc)
        now_box = [t0]
        mono_box = [1000.0]
        now_fn = lambda: now_box[0]  # noqa: E731
        mono_fn = lambda: mono_box[0]  # noqa: E731
        _seed(SessionMaker, t0)

        from admin.models import AdminUser, DocQAGeneration, DocQAStreamEvent, KnowledgeBaseDocument, PublicationReaderPin
        from services.generation_service import (
            GenerationForbiddenError,
            GenerationLostError,
            GenerationScopeError,
            SenderPermit,
            SenderPermitCutoffError,
            StreamPersistError,
            append_stream_event_fenced,
            cancel_generation,
            claim_generation,
    compute_request_fingerprint,
            complete_generation_fenced,
            create_or_get_generation,
            reap_expired_generations_once,
            renew_generation_lease_fenced,
            run_generation_with_read_snapshot,
            terminate_revoked_generation,
        )
        from services.publication_service import (
            AuthorizationRevokedError,
            IdempotencyConflictError,
            commit_publication,
            record_readability_receipt,
            stage_publication_manifest,
            write_revisions_fenced,
        )
        from services.read_snapshot import DocumentTombstonedError

        db = SessionMaker()
        try:
            # 1. Blank idempotency_key -> NULL; distinct rows allowed
            g_blank1 = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="Q1", idempotency_key="", now_fn=now_fn)
            g_blank2 = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="Q1", idempotency_key="   ", now_fn=now_fn)
            _assert(g_blank1["generation_id"] != g_blank2["generation_id"], "blank idempotency keys must normalize to SQL NULL")
            raw_ik = db.execute(text("SELECT idempotency_key FROM docqa_generations WHERE generation_id = :g"), {"g": g_blank1["generation_id"]}).scalar()
            _assert(raw_ik is None, f"expected SQL NULL idempotency_key, got {raw_ik!r}")

            # 2. Idempotent Ask + 409 conflict + regenerate rotation + regenerate retry
            g1 = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="Latency?", idempotency_key="k-1", now_fn=now_fn)
            g1_rep = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="Latency?", idempotency_key="k-1", now_fn=now_fn)
            _assert(g1_rep["replayed"] is True and g1_rep["generation_id"] == g1["generation_id"], g1_rep)

            conflict = False
            try:
                create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="Different?", idempotency_key="k-1", now_fn=now_fn)
            except IdempotencyConflictError:
                conflict = True
            _assert(conflict, "expected 409 IdempotencyConflictError")

            # Add event to g1 before regenerate to prove zero event splicing
            cg1 = claim_generation(db, generation_id=g1["generation_id"], worker_id="w-1", now_fn=now_fn)
            append_stream_event_fenced(db, generation_id=g1["generation_id"], expected_epoch=cg1["generation_epoch"], worker_id="w-1", kind="text_delta", payload={"delta": "G1"}, now_fn=now_fn)
            complete_generation_fenced(db, generation_id=g1["generation_id"], expected_epoch=cg1["generation_epoch"], worker_id="w-1", final_answer="A1", now_fn=now_fn)

            # Reuse key k-1 with regenerate=True -> rotates atomically + retries idempotently without G3
            g2 = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="Latency?", idempotency_key="k-1", regenerate=True, now_fn=now_fn)
            _assert(g2["generation_id"] != g1["generation_id"] and g2["parent_generation_id"] == g1["generation_id"] and g2["attempt"] == 2 and g2["is_regenerate"], g2)
            g2_rep = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="Latency?", idempotency_key="k-1", regenerate=True, now_fn=now_fn)
            _assert(g2_rep["replayed"] is True and g2_rep["generation_id"] == g2["generation_id"], g2_rep)
            g1_ev_cnt = db.query(DocQAStreamEvent).filter_by(generation_id=g1["generation_id"]).count()
            _assert(g1_ev_cnt == 2, f"g1 events spliced! count={g1_ev_cnt}")

            # Cross-principal / cross-KB parent rejection
            cross_p = False
            try:
                create_or_get_generation(db, principal_id=2, expected_auth_version=1, kb_id="kb-1", question="Latency?", parent_generation_id=g1["generation_id"], regenerate=True, now_fn=now_fn)
            except GenerationForbiddenError:
                cross_p = True
            _assert(cross_p, "cross-principal parent must fail")
            cross_kb = False
            try:
                create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-2", question="Latency?", parent_generation_id=g1["generation_id"], regenerate=True, now_fn=now_fn)
            except GenerationScopeError:
                cross_kb = True
            _assert(cross_kb, "cross-KB parent must fail")

            # 3. Heartbeat without progress triggers NO_PROGRESS_TIMEOUT; progress without exceed triggers DEADLINE_EXCEEDED
            g_hb = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="HB", no_progress_ttl_seconds=10, absolute_ttl_seconds=40, now_fn=now_fn)
            c_hb = claim_generation(db, generation_id=g_hb["generation_id"], worker_id="w-hb", lease_ttl_seconds=15, no_progress_ttl_seconds=10, now_fn=now_fn)
            now_box[0] = t0 + timedelta(seconds=6)
            hb_row = db.query(DocQAGeneration).filter_by(generation_id=g_hb["generation_id"]).one()
            old_no_prog = hb_row.no_progress_deadline
            renew_generation_lease_fenced(db, generation_id=g_hb["generation_id"], expected_epoch=c_hb["generation_epoch"], worker_id="w-hb", lease_ttl_seconds=20, now_fn=now_fn)
            db.refresh(hb_row)
            _assert(hb_row.no_progress_deadline == old_no_prog, "heartbeat MUST NOT advance no_progress_deadline")
            now_box[0] = t0 + timedelta(seconds=11)
            reaped = reap_expired_generations_once(db, now_fn=now_fn)
            _assert(any(r["generation_id"] == g_hb["generation_id"] and r["error_code"] == "NO_PROGRESS_TIMEOUT" for r in reaped), reaped)

            # Persist-before-send DB failure -> STREAM_PERSIST_FAILED + 0 partial deltas
            g_pf = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="PF", now_fn=now_fn)
            c_pf = claim_generation(db, generation_id=g_pf["generation_id"], worker_id="w-pf", now_fn=now_fn)
            pf_err = False
            try:
                append_stream_event_fenced(
                    db, generation_id=g_pf["generation_id"], expected_epoch=c_pf["generation_epoch"], worker_id="w-pf",
                    kind="text_delta", payload={"delta": "NEVER_SENT"},
                    inject_persist_failure=lambda: (_ for _ in ()).throw(RuntimeError("injected disk full")), now_fn=now_fn,
                )
            except StreamPersistError:
                pf_err = True
            _assert(pf_err, "expected StreamPersistError")
            pf_row = db.query(DocQAGeneration).filter_by(generation_id=g_pf["generation_id"]).one()
            pf_evs = db.query(DocQAStreamEvent).filter_by(generation_id=g_pf["generation_id"]).all()
            _assert(pf_row.state == "failed" and pf_row.error_code == "STREAM_PERSIST_FAILED" and len(pf_evs) == 1 and pf_evs[0].kind == "failed", (pf_row.state, pf_evs))

            # 4. Non-terminal guard: cancel preserves completed/failed/cancelled; revocation never overwrites completed; SenderPermit >= deadline
            c_idemp = cancel_generation(db, generation_id=g1["generation_id"], caller_principal_id=1, expected_auth_version=1, now_fn=now_fn)
            _assert(c_idemp["state"] == "completed", f"cancel overwrote completed! {c_idemp}")

            g_can = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="CancelMe", now_fn=now_fn)
            c_can = cancel_generation(db, generation_id=g_can["generation_id"], caller_principal_id=1, expected_auth_version=1, now_fn=now_fn)
            _assert(c_can["state"] == "cancelled", c_can)
            c_can2 = cancel_generation(db, generation_id=g_can["generation_id"], caller_principal_id=1, expected_auth_version=1, now_fn=now_fn)
            _assert(c_can2["state"] == "cancelled" and db.query(DocQAStreamEvent).filter_by(generation_id=g_can["generation_id"]).count() == 1, "double cancel emitted 2nd event")

            # Monotonic SenderPermit inclusive now >= deadline
            permit = SenderPermit.issue(principal_id=1, auth_version=1, generation_id="gp", generation_epoch=1, ttl_seconds=5.0, monotonic_fn=mono_fn)
            permit.check(db, monotonic_fn=mono_fn)
            mono_box[0] = permit.deadline_monotonic
            perm_cut = False
            try:
                permit.check(db, monotonic_fn=mono_fn)
            except SenderPermitCutoffError:
                perm_cut = True
            _assert(perm_cut, "now == permit.deadline_monotonic must fail inclusively")

            # 5. Live ADV-9D-01 ReadSnapshot integration + mid-stream auth revocation & tombstone abort + pin cleanup in finally
            rev = write_revisions_fenced(
                db, kb_id="kb-1", tenant_id="t-1", project_id="p-1", doc_id="doc-a", job_id=10, target_claim_epoch=1, worker_id="w-1",
                expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=1,
                chunks=[{"chunk_id": "c-a1", "doc_id": "doc-a", "text": "Snap grounded fact"}], now_fn=now_fn,
            )
            m = stage_publication_manifest(
                db, kb_id="kb-1", doc_id="doc-a", job_id=10, target_claim_epoch=1, worker_id="w-1",
                source_version=1, delete_epoch=0, expected_current_generation=0, chunk_revisions=rev["revisions"],
                vector_namespace=None, vector_required=False, staging_id="st-gen-1", now_fn=now_fn,
            )
            m = record_readability_receipt(
                db, manifest_id=m.manifest_id,
                receipt={"kb_id": "kb-1", "doc_id": "doc-a", "generation": 1, "target_claim_epoch": 1, "revision_digest": m.revision_digest, "graph": {"artifact_key": m.graph_namespace, "probe_readable": True}},
                verified_artifacts={"graph": {m.graph_namespace}}, now_fn=now_fn,
            )
            commit_publication(
                db, manifest_id=m.manifest_id, job_id=10, kb_id="kb-1", doc_id="doc-a", target_claim_epoch=1, worker_id="w-1",
                expected_source_version=1, expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=1, retention_seconds=60, now_fn=now_fn,
            )

            g_rs = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="WithSnap", now_fn=now_fn)
            mono_box[0] = 2000.0
            done_rs = run_generation_with_read_snapshot(
                db, generation_id=g_rs["generation_id"], worker_id="w-rs",
                produce_fn=lambda snap, perm, emit: (emit("text_delta", {"delta": "ok"}) and "FinalSnap", [{"doc_id": "doc-a"}]),
                now_fn=now_fn, monotonic_fn=mono_fn,
            )
            _assert(done_rs["state"] == "completed" and "doc-a" in (done_rs["evidence_manifest_json"] or ""), done_rs)
            active_pins = db.query(PublicationReaderPin).filter(PublicationReaderPin.released_at.is_(None)).count()
            _assert(active_pins == 0, f"pin leaked after completion! active={active_pins}")

            # Mid-stream auth_version bump inside produce_fn -> AUTHORIZATION_REVOKED, terminal completed g1 preserved, pin released!
            g_rev = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="RevokeMid", now_fn=now_fn)
            def _bump_auth_mid(snap, perm, emit):
                emit("text_delta", {"delta": "safe-before-revoke"})
                db.query(AdminUser).filter_by(id=1).update({"auth_version": 2})
                db.commit()
                emit("text_delta", {"delta": "SECRET_POST_REVOCATION"})
                return "NEVER", []

            rev_raised = False
            try:
                run_generation_with_read_snapshot(db, generation_id=g_rev["generation_id"], worker_id="w-rev", produce_fn=_bump_auth_mid, now_fn=now_fn, monotonic_fn=mono_fn)
            except AuthorizationRevokedError:
                rev_raised = True
            _assert(rev_raised, "expected AuthorizationRevokedError mid-stream")
            rev_row = db.query(DocQAGeneration).filter_by(generation_id=g_rev["generation_id"]).one()
            _assert(rev_row.state == "failed" and rev_row.error_code == "AUTHORIZATION_REVOKED", (rev_row.state, rev_row.error_code))
            _assert(db.query(DocQAGeneration).filter_by(generation_id=g1["generation_id"]).one().state == "completed", "completed g1 must stay completed after principal revocation")
            _assert(db.query(PublicationReaderPin).filter(PublicationReaderPin.released_at.is_(None)).count() == 0, "pin leaked after revocation")

            # Mid-stream tombstone abort
            db.query(AdminUser).filter_by(id=1).update({"auth_version": 1})
            db.commit()
            g_tomb = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="TombMid", now_fn=now_fn)
            def _tomb_mid(snap, perm, emit):
                db.query(KnowledgeBaseDocument).filter_by(kb_id="kb-1", doc_id="doc-a").update({"delete_epoch": 1})
                db.commit()
                emit("text_delta", {"delta": "POST_TOMB"})
                return "NEVER", []

            tomb_raised = False
            try:
                run_generation_with_read_snapshot(db, generation_id=g_tomb["generation_id"], worker_id="w-tomb", produce_fn=_tomb_mid, now_fn=now_fn, monotonic_fn=mono_fn)
            except DocumentTombstonedError:
                tomb_raised = True
            _assert(tomb_raised, "expected DocumentTombstonedError mid-stream")
            tomb_row = db.query(DocQAGeneration).filter_by(generation_id=g_tomb["generation_id"]).one()
            _assert(tomb_row.state == "failed" and tomb_row.error_code == "DOCUMENT_TOMBSTONED", tomb_row.error_code)
            _assert(db.query(PublicationReaderPin).filter(PublicationReaderPin.released_at.is_(None)).count() == 0, "pin leaked after tombstone")

            # BLOCKER-10D-02: direct cancel_generation with revoked expected_auth_version & is_active=False
            # on untouched running row terminates to failed/AUTHORIZATION_REVOKED, and preserves completed row!
            db.query(AdminUser).filter_by(id=1).update({"auth_version": 1, "is_active": True})
            db.commit()
            fp_html = compute_request_fingerprint(kb_id="kb-1", question="a < b & c > d", top_k=5, reasoning_profile="balanced")
            _assert(fp_html == "ee34659d3b63bfa7463dece06fc213c38470b67a5775c464a182d1f65386e093", fp_html)

            g_crev = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="UntouchedRunningCancelRev", now_fn=now_fn)
            claim_generation(db, generation_id=g_crev["generation_id"], worker_id="w-crev", now_fn=now_fn)
            db.query(AdminUser).filter_by(id=1).update({"auth_version": 2})
            db.commit()
            raised_rev = False
            try:
                cancel_generation(db, generation_id=g_crev["generation_id"], caller_principal_id=1, expected_auth_version=1, expected_kb_id="kb-1", now_fn=now_fn)
            except AuthorizationRevokedError:
                raised_rev = True
            _assert(raised_rev, "expected AuthorizationRevokedError on revoked expected_auth_version cancel")
            row_crev = db.query(DocQAGeneration).filter_by(generation_id=g_crev["generation_id"]).one()
            _assert(row_crev.state == "failed" and row_crev.error_code == "AUTHORIZATION_REVOKED", (row_crev.state, row_crev.error_code))
            evs_crev = db.query(DocQAStreamEvent).filter_by(stream_id=row_crev.stream_id).all()
            _assert(len(evs_crev) == 1 and evs_crev[0].kind == "failed", evs_crev)

            # Deactivated user cancel_generation on untouched running row -> AUTHORIZATION_REVOKED, on completed g1 -> stays completed!
            db.query(AdminUser).filter_by(id=1).update({"auth_version": 1, "is_active": True})
            db.commit()
            g_cinact = create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="InactiveCancelRun", now_fn=now_fn)
            claim_generation(db, generation_id=g_cinact["generation_id"], worker_id="w-cinact", now_fn=now_fn)
            db.query(AdminUser).filter_by(id=1).update({"is_active": False})
            db.commit()
            raised_inact = False
            try:
                cancel_generation(db, generation_id=g_cinact["generation_id"], caller_principal_id=1, expected_auth_version=1, now_fn=now_fn)
            except AuthorizationRevokedError:
                raised_inact = True
            _assert(raised_inact, "expected AuthorizationRevokedError on deactivated user cancel")
            row_inact = db.query(DocQAGeneration).filter_by(generation_id=g_cinact["generation_id"]).one()
            _assert(row_inact.state == "failed" and row_inact.error_code == "AUTHORIZATION_REVOKED", (row_inact.state, row_inact.error_code))

            raised_comp = False
            try:
                cancel_generation(db, generation_id=g1["generation_id"], caller_principal_id=1, expected_auth_version=1, now_fn=now_fn)
            except AuthorizationRevokedError:
                raised_comp = True
            _assert(raised_comp, "expected AuthorizationRevokedError when cancelling completed generation while inactive")
            _assert(db.query(DocQAGeneration).filter_by(generation_id=g1["generation_id"]).one().state == "completed", "completed g1 must remain completed")

            print("GENERATION_LIFECYCLE_UNIT_OK")
            return 0
        finally:
            db.close()


if __name__ == "__main__":
    raise SystemExit(main())
