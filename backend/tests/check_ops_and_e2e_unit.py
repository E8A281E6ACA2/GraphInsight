#!/usr/bin/env python3
"""Stage 12 (GI-WO-090.01..03, GI-WO-100.01..02) offline SQLite-isolated unit & E2E verification."""
from __future__ import annotations

import ast
import json
import os
import sys
import tempfile
import threading
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path
from unittest.mock import patch

from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"


def _assert(cond: bool, msg: Any) -> None:
    if not cond:
        raise AssertionError(msg)


def _setup_sqlite_env(tmpdir: str):
    db_path = Path(tmpdir) / "gi090_ops_unit.sqlite3"
    env_file = Path(tmpdir) / "backend.env"
    db_url = f"sqlite:///{db_path}"
    env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")
    os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    os.environ["ADMIN_DATABASE_URL"] = db_url
    if str(BACKEND_DIR) not in sys.path:
        sys.path.insert(0, str(BACKEND_DIR))

    from admin.database import Base  # noqa: E402
    import admin.models  # noqa: F401, E402
    from admin.models import AdminOpsProtocolState, AdminUser, KnowledgeBase  # noqa: E402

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
                    content_revision INTEGER NOT NULL DEFAULT 1,
                    revision_status VARCHAR(24) NOT NULL DEFAULT 'current',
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
                "INSERT OR IGNORE INTO ops_protocol_state "
                "(state_key, protocol_version, schema_version, switchover_state, write_freeze, min_reader_version) "
                "VALUES ('default', 1, 'stage12_ops_v1', 'active', 0, 1)"
            )
        )

    Session = sessionmaker(bind=engine, autocommit=False, autoflush=False, expire_on_commit=False)
    with Session() as db:
        u = AdminUser(
            id=1,
            username="ops_admin",
            password_hash="x",
            email="ops_admin@example.com",
            is_active=True,
            auth_version=1,
        )
        kb = KnowledgeBase(
            id="kb-ops",
            name="KB Ops",
            tenant_id="default",
            project_id="default",
            status="active",
            storage_prefix="kb-ops",
        )
        db.add(u)
        db.add(kb)
        db.commit()
    return engine, Session, env_file


def _test_startup_gate_ast_and_compat(Session, engine) -> None:
    main_src = (BACKEND_DIR / "main.py").read_text(encoding="utf-8")
    tree = ast.parse(main_src)
    startup_fn = next(
        n for n in tree.body if isinstance(n, ast.AsyncFunctionDef) and n.name == "startup_event"
    )
    startup_dump = ast.dump(startup_fn)
    _assert("OPS_STARTUP_READONLY" in main_src, "main.py missing OPS_STARTUP_READONLY gate")
    _assert("run_reconciliation_sweep" not in main_src, "main.py must never call run_reconciliation_sweep")
    _assert("validate_startup_protocol_compatibility" in startup_dump, "startup_event must validate compat when readonly")

    from services.ops_switchover_service import (  # noqa: E402
        ProtocolCompatibilityError,
        assert_writers_allowed,
        validate_startup_protocol_compatibility,
    )

    with Session() as db:
        res = validate_startup_protocol_compatibility(
            db, expected_protocol_version=1, expected_reader_version=1, expected_schema_version="stage12_ops_v1"
        )
        _assert(res["switchover_state"] == "active" and not res["write_freeze"], res)

        bad = False
        try:
            validate_startup_protocol_compatibility(db, expected_protocol_version=99, expected_reader_version=1)
        except ProtocolCompatibilityError:
            bad = True
        _assert(bad, "expected ProtocolCompatibilityError on mismatched version")

    # Non-strict vs strict assert_writers_allowed semantics (ADV-12A-V2-02)
    with tempfile.TemporaryDirectory(prefix="gi090-nost-") as t2:
        p2 = Path(t2) / "bare.sqlite3"
        u2 = f"sqlite:///{p2}"
        e2 = create_engine(u2, future=True)
        if e2.dialect.name != "sqlite":
            raise SystemExit(9)
        S2 = sessionmaker(bind=e2, future=True)
        from services.ops_switchover_service import WriteFreezeUnavailableError  # noqa: E402

        with S2() as db2:
            assert_writers_allowed(db2, strict=False)  # missing ops_protocol_state allowed ONLY in non-strict mode
            strict_blocked = False
            try:
                assert_writers_allowed(db2, strict=True)
            except WriteFreezeUnavailableError:
                strict_blocked = True
            _assert(strict_blocked, "strict=True must fail closed on missing ops_protocol_state")
            db2.close()
        e2.dispose()

        # Genuine SQL/DB failure ALWAYS fails closed even in non-strict mode
        with Session() as db_bad:
            with patch.object(db_bad, "execute", side_effect=RuntimeError("db connection lost")):
                err_blocked = False
                try:
                    assert_writers_allowed(db_bad, strict=False)
                except WriteFreezeUnavailableError:
                    err_blocked = True
                _assert(err_blocked, "genuine DB failure must fail closed even when strict=False")


def _test_switchover_freeze_and_rollback(Session) -> None:
    from admin.models import AdminJob, DocQAGeneration, PublicationManifest  # noqa: E402
    from admin.schemas.jobs import JobCreateRequest  # noqa: E402
    from admin.services.job_service import job_service  # noqa: E402
    from services import generation_service, publication_service  # noqa: E402
    from services.ops_switchover_service import (  # noqa: E402
        DirectRollbackForbiddenError,
        ProtocolMigrationBlockedError,
        ProtocolRollbackVerificationError,
        WriteFrozenError,
        begin_controlled_migration,
        complete_controlled_migration,
        compute_frozen_state_digest,
        request_protocol_rollback,
        rollback_interrupted_migration,
    )

    with Session() as db:
        pre_digest = compute_frozen_state_digest(db)

        def apply_ddl(s):
            s.execute(text("CREATE TABLE ops_mig_tmp (id INTEGER PRIMARY KEY, val TEXT)"))
            s.execute(text("INSERT INTO ops_mig_tmp (id, val) VALUES (1, 'v2')"))

        def interrupt():
            raise RuntimeError("injected_migration_interrupt")

        interrupted = False
        try:
            begin_controlled_migration(
                db,
                target_protocol_version=2,
                target_schema_version="stage12_ops_v2",
                apply_fn=apply_ddl,
                actor_id=1,
                actor_auth_version=1,
                inject_interrupt_hook=interrupt,
                trace_id="trace-mig-1",
            )
        except RuntimeError:
            interrupted = True
        _assert(interrupted, "expected interrupt hook exception")

        # Concurrent begin while aborted/frozen blocked
        blocked_begin = False
        try:
            begin_controlled_migration(
                db,
                target_protocol_version=2,
                target_schema_version="stage12_ops_v2",
                apply_fn=lambda s: None,
                actor_id=1,
            )
        except ProtocolMigrationBlockedError:
            blocked_begin = True
        _assert(blocked_begin, "expected concurrent migration blocked during freeze")

        # Symmetric Python writer freeze assertions while write_freeze=True
        for label, fn in (
            ("job_service.create_job", lambda: job_service.create_job(db, job_type="build_graph", request=JobCreateRequest(kb_id="kb-ops", doc_ids=["d1"]), requested_by=1)),
            ("job_service.claim_job", lambda: job_service.claim_job(db, worker_id="w1")),
            ("job_service.retry_job", lambda: job_service.retry_job(db, 1, operator_id=1, trace_id="t1")),
            ("job_service.cancel_job", lambda: job_service.cancel_job(db, 1)),
            ("publication_service.write_revisions_fenced", lambda: publication_service.write_revisions_fenced(db, job_id=1, kb_id="kb-ops", tenant_id="default", project_id="default", doc_id="d1", chunks=[], target_claim_epoch=1, worker_id="w1", expected_source_version=1, expected_delete_epoch=0)),
            ("publication_service.stage_publication_manifest", lambda: publication_service.stage_publication_manifest(db, kb_id="kb-ops", doc_id="d1", job_id=1, target_claim_epoch=1, worker_id="w1", source_version=1, delete_epoch=0, expected_current_generation=0)),
            ("publication_service.record_readability_receipt", lambda: publication_service.record_readability_receipt(db, manifest_id="m1", receipt={})),
            ("publication_service.commit_publication", lambda: publication_service.commit_publication(db, job_id=1, kb_id="kb-ops", doc_id="d1", manifest_id="m1", target_claim_epoch=1, worker_id="w1", expected_source_version=1, expected_delete_epoch=0, expected_current_generation=0)),
            ("generation_service.create_or_get_generation", lambda: generation_service.create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-ops", question="q")),
            ("generation_service.claim_generation", lambda: generation_service.claim_generation(db, generation_id="g1", worker_id="w1")),
            ("generation_service.renew_generation_lease_fenced", lambda: generation_service.renew_generation_lease_fenced(db, generation_id="g1", expected_epoch=1, worker_id="w1")),
            ("generation_service.append_stream_event_fenced", lambda: generation_service.append_stream_event_fenced(db, generation_id="g1", expected_epoch=1, worker_id="w1", kind="text_delta", payload={"text": "x"})),
            ("generation_service.complete_generation_fenced", lambda: generation_service.complete_generation_fenced(db, generation_id="g1", expected_epoch=1, worker_id="w1", final_answer="a")),
            ("generation_service.cancel_generation", lambda: generation_service.cancel_generation(db, generation_id="g1", caller_principal_id=1, expected_auth_version=1)),
        ):
            frozen_hit = False
            try:
                fn()
            except WriteFrozenError:
                frozen_hit = True
            _assert(frozen_hit, f"{label} did not fail closed with WriteFrozenError")

        # Bad undo -> DIGEST_MISMATCH keeps freeze active
        mismatch_hit = False
        try:
            rollback_interrupted_migration(db, undo_fn=lambda s: None, actor_id=1, trace_id="trace-rb-bad")
        except ProtocolRollbackVerificationError:
            mismatch_hit = True
        _assert(mismatch_hit, "expected DIGEST_MISMATCH when ops_mig_tmp still present")

        # Valid undo restores pre_digest deterministically despite audit ledger + ops_protocol_state writes
        rb_res = rollback_interrupted_migration(
            db,
            undo_fn=lambda s: s.execute(text("DROP TABLE IF EXISTS ops_mig_tmp")),
            actor_id=1,
            actor_auth_version=1,
            trace_id="trace-rb-ok",
        )
        _assert(rb_res["verified_digest"] == pre_digest and not rb_res["write_freeze"], rb_res)

        # Complete full v2 migration then verify ordered downgrade gate (F-O01-02)
        begin_controlled_migration(
            db,
            target_protocol_version=2,
            target_schema_version="stage12_ops_v2",
            apply_fn=lambda s: s.execute(text("CREATE TABLE ops_mig_v2 (id INTEGER PRIMARY KEY)")),
            actor_id=1,
            trace_id="trace-mig-v2",
        )
        comp = complete_controlled_migration(
            db, target_protocol_version=2, target_schema_version="stage12_ops_v2", actor_id=1, trace_id="trace-mig-v2-done"
        )
        _assert(comp["protocol_version"] == 2 and not comp["write_freeze"], comp)

        direct_rejected = False
        try:
            request_protocol_rollback(
                db,
                target_protocol_version=1,
                target_schema_version="stage12_ops_v1",
                freeze_confirmed=False,
                reconcile_fn=None,
                rebuild_fn=None,
                verify_digest_fn=None,
                actor_id=1,
                trace_id="trace-rb-rej",
            )
        except DirectRollbackForbiddenError:
            direct_rejected = True
        _assert(direct_rejected, "expected DirectRollbackForbiddenError")

        downgrade_res = request_protocol_rollback(
            db,
            target_protocol_version=1,
            target_schema_version="stage12_ops_v1",
            freeze_confirmed=True,
            reconcile_fn=lambda s: s.execute(text("DROP TABLE IF EXISTS ops_mig_v2")),
            rebuild_fn=lambda s: None,
            verify_digest_fn=lambda s: compute_frozen_state_digest(s) == pre_digest,
            actor_id=1,
            actor_auth_version=1,
            trace_id="trace-rb-ordered",
        )
        _assert(downgrade_res["protocol_version"] == 1 and downgrade_res["switchover_state"] == "rolled_back" and not downgrade_res["write_freeze"], downgrade_res)


def _test_worker_drain_and_late_fencing(Session) -> None:
    from admin.models import AdminJob, AdminJobTarget, DocQAGeneration, DocQAStreamEvent  # noqa: E402
    from admin.services.job_service import job_service  # noqa: E402
    from services import generation_service  # noqa: E402
    from services.ops_drain_service import graceful_drain_worker_and_close  # noqa: E402

    now_naive = datetime.now(timezone.utc).replace(tzinfo=None)
    with Session() as db:
        job = AdminJob(
            job_type="build_graph",
            status="running",
            tenant_id="default",
            project_id="default",
            kb_id="kb-ops",
            claim_epoch=2,
            claimed_by="worker-drain-1",
            claim_expires_at=now_naive + timedelta(seconds=60),
            last_heartbeat_at=now_naive,
            started_at=now_naive,
            version=1,
        )
        db.add(job)
        db.flush()
        tgt = AdminJobTarget(
            job_id=job.id,
            kb_id="kb-ops",
            doc_id="doc-drain-1",
            state="running",
            claim_epoch=3,
            claimed_by="worker-drain-1",
            claim_expires_at=now_naive + timedelta(seconds=60),
            last_heartbeat_at=now_naive,
            started_at=now_naive,
        )
        gen = DocQAGeneration(
            generation_id="gen-drain-1",
            stream_id="stream-drain-1",
            principal_id=1,
            auth_version=1,
            kb_id="kb-ops",
            request_fingerprint="fp-drain",
            state="running",
            generation_epoch=4,
            claimed_by="worker-drain-1",
            lease_expires_at=now_naive + timedelta(seconds=60),
            last_progress_at=now_naive,
            no_progress_deadline=now_naive + timedelta(seconds=60),
            absolute_deadline=now_naive + timedelta(seconds=300),
        )
        db.add(tgt)
        db.add(gen)
        db.commit()
        jid = job.id
        tid = tgt.id

    # Simulate slow worker thread holding past worker_drain_timeout=0.05s
    release_ev = threading.Event()
    class SlowWorkerStub:
        _worker_id = "worker-drain-1"
        def stop_background_worker_with_budget(self, *, timeout=None):
            t = threading.Thread(target=lambda: release_ev.wait(timeout=0.5), daemon=True)
            t.start()
            t.join(timeout=float(timeout or 0.05))
            return not t.is_alive()

    events_order = []
    def close_deps():
        events_order.append("deps_closed")

    with Session() as db:
        rep = graceful_drain_worker_and_close(
            SlowWorkerStub(),
            db=db,
            worker_drain_timeout=0.05,
            worker_id="worker-drain-1",
            close_dependencies_fn=close_deps,
            trace_id="trace-drain-1",
            system_principal_id=1,
        )
        release_ev.set()
        _assert(rep.drain_timed_out and rep.invalidated_jobs == 1 and rep.invalidated_targets == 1 and rep.invalidated_generations == 1, rep)
        _assert(rep.dependencies_closed_after_drain and events_order == ["deps_closed"], rep)

        j2 = db.query(AdminJob).filter(AdminJob.id == jid).one()
        t2 = db.query(AdminJobTarget).filter(AdminJobTarget.id == tid).one()
        g2 = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == "gen-drain-1").one()
        term_evs = db.query(DocQAStreamEvent).filter(DocQAStreamEvent.stream_id == "stream-drain-1", DocQAStreamEvent.kind == "failed").all()
        _assert(j2.status == "pending" and j2.claim_epoch == 3 and j2.claimed_by is None and j2.error_message == "DRAIN_TIMEOUT", j2.status)
        _assert(t2.state == "pending" and t2.claim_epoch == 4 and t2.claimed_by is None and t2.error_message == "DRAIN_TIMEOUT", t2.state)
        _assert(g2.state == "failed" and g2.error_code == "GENERATION_LOST" and g2.generation_epoch == 5 and len(term_evs) == 1, (g2.state, g2.error_code, len(term_evs)))

        # Late-returning external worker holding stale epoch MUST fail fenced (0 DB mutations)
        _assert(not job_service.finish_job_fenced(db, jid, claim_epoch=2, worker_id="worker-drain-1", result={}), "stale job finish must fail")
        late_gen_blocked = False
        try:
            generation_service.append_stream_event_fenced(db, generation_id="gen-drain-1", expected_epoch=4, worker_id="worker-drain-1", kind="text_delta", payload={"text": "late"})
        except generation_service.GenerationLostError:
            late_gen_blocked = True
        _assert(late_gen_blocked, "stale epoch append must fail with GenerationLostError")


def _test_reconcile_supervisor_and_quality(Session, tmpdir: str) -> None:
    from admin.models import DocumentUploadStaging, PublicationGCLedger, PublicationManifest  # noqa: E402
    from services.ops_reconcile_supervisor import run_reconciliation_sweep  # noqa: E402
    from services.quality_evaluator import evaluate_fixed_quality_suite, verify_citation_dimensions  # noqa: E402
    from services.read_snapshot import AllowedDocumentSnapshot, ReadSnapshot  # noqa: E402

    staging_root = Path(tmpdir) / "stagings"
    staging_root.mkdir(parents=True, exist_ok=True)
    orphan_file = staging_root / "orphan.pdf"
    bound_file = staging_root / "bound.pdf"
    orphan_file.write_text("orphan", encoding="utf-8")
    bound_file.write_text("bound", encoding="utf-8")

    now_utc = datetime.now(timezone.utc)
    past_naive = (now_utc - timedelta(hours=2)).replace(tzinfo=None)
    with Session() as db:
        db.add(DocumentUploadStaging(
            staging_id="stg-orphan", kb_id="kb-ops", tenant_id="default", project_id="default",
            principal_id=1, request_fingerprint="f1", original_name="o.pdf",
            staged_rel_path="orphan.pdf", size=6, sha256="a"*64, state="abandoned", state_epoch=1,
        ))
        db.add(DocumentUploadStaging(
            staging_id="stg-bound", kb_id="kb-ops", tenant_id="default", project_id="default",
            principal_id=1, request_fingerprint="f2", original_name="b.pdf",
            staged_rel_path="bound.pdf", size=5, sha256="b"*64, state="bound", state_epoch=2, bound_doc_id="doc-live",
        ))
        # Partial-failure state='cleaning' manifest (graph leg still pending, file already done)
        db.add(PublicationManifest(
            manifest_id="m-partial", kb_id="kb-ops", doc_id="doc-old", generation=1,
            state="cleaning", source_version=1, delete_epoch=1,
            graph_namespace="g_old", vector_namespace=None, file_key="f_old",
            graph_status="ready", vector_status="skipped", graph_required=True, vector_required=False,
            revision_digest="d1", chunk_revision_set_json="{}",
            gc_legs_json=json.dumps({"file": "f_old", "graph": "g_old", "vector": ""}),
            cleaning_claimed_by="crashed-cleaner", cleaning_epoch=2, full_purged=False, retention_until=past_naive,
        ))
        db.add(PublicationGCLedger(manifest_id="m-partial", leg="file", artifact_key="f_old", status="done", attempts=1))
        db.add(PublicationGCLedger(manifest_id="m-partial", leg="graph", artifact_key="g_old", status="pending", attempts=1))
        db.add(PublicationGCLedger(manifest_id="m-partial", leg="vector", artifact_key="", status="skipped", attempts=0))

        # Legal-hold retired manifest MUST NOT delete any leg
        db.add(PublicationManifest(
            manifest_id="m-hold", kb_id="kb-ops", doc_id="doc-hold", generation=1,
            state="retired", source_version=1, delete_epoch=0, legal_hold=True,
            graph_namespace="g_hold", vector_namespace=None, file_key="f_hold",
            graph_status="ready", vector_status="skipped", graph_required=True, vector_required=False,
            revision_digest="d2", chunk_revision_set_json="{}",
            gc_legs_json=json.dumps({"file": "f_hold", "graph": "g_hold", "vector": ""}),
            cleaning_epoch=0, full_purged=False, retention_until=past_naive,
        ))
        db.commit()

    deleted_keys = []
    deleters = {
        "file": lambda k: deleted_keys.append(("file", k)),
        "graph": lambda k: deleted_keys.append(("graph", k)),
        "vector": lambda k: deleted_keys.append(("vector", k)),
    }
    with Session() as db:
        rep1 = run_reconciliation_sweep(
            db, cleaner_id="supervisor-1", system_principal_id=1, system_auth_version=1,
            staging_root=staging_root, deleters=deleters, now_fn=lambda: now_utc, trace_id="trace-rec-1",
        )
        rep2 = run_reconciliation_sweep(
            db, cleaner_id="supervisor-1", system_principal_id=1, system_auth_version=1,
            staging_root=staging_root, deleters=deleters, now_fn=lambda: now_utc, trace_id="trace-rec-2",
        )
        rep3 = run_reconciliation_sweep(
            db, cleaner_id="supervisor-1", system_principal_id=1, system_auth_version=1,
            staging_root=staging_root, deleters=deleters, now_fn=lambda: now_utc, trace_id="trace-rec-3",
        )
        _assert(rep1.orphan_stagings_collected == 1 and not orphan_file.exists() and bound_file.exists(), "orphan vs bound staging check failed")
        _assert(rep1.gc_manifests_purged == 1 and rep1.gc_manifests_deferred == 1, rep1)
        _assert(deleted_keys == [("graph", "g_old")], f"expected ONLY pending graph leg deleted once, got {deleted_keys}")
        _assert(rep2.gc_deleter_calls == 0 and rep3.gc_deleter_calls == 0, "sweeps 2 & 3 must perform 0 duplicate deletes")

    # Quick Stage 12 baseline quality + citation check with UNSIGNED_NOT_CLAIMED_PASSED
    snap = ReadSnapshot(
        snapshot_id="s-12", reader_id="qa", operator_id=1, expected_auth_version=1, require_auth_version=True,
        kb_ids=("kb-ops",), allowed_docs={
            ("kb-ops", "doc-1"): AllowedDocumentSnapshot("kb-ops", "doc-1", 1, "m1", "published", 0, 1, "d1", "g1", None, "ready", "skipped", {"c1": 1})
        }, pin_ids=(), manifest_pin_map={},
    )
    doc_map = {("kb-ops", "doc-1"): {"exists": True, "deleted": False, "generation": 1, "content_revision": 1, "chunks": {"c1": {"text": "Stage12 target metric is 99.95%.", "content_revision": 1}}}}
    cit_res = verify_citation_dimensions({"kb_id": "kb-ops", "doc_id": "doc-1", "chunk_id": "c1", "generation": 1, "content_revision": 1, "claim": "99.95%"}, snap, doc_map)
    _assert(cit_res["citation_valid"], cit_res)
    cases = [
        {"case_id": "q1", "kind": "grounded_fact", "question": "metric?", "kb_ids": ["kb-ops"], "expected_terms": ["99.95%"]},
        {"case_id": "q2", "kind": "no_evidence_refusal", "question": "unknown_no_evidence?", "kb_ids": ["kb-ops"], "expect_refusal": True},
        {"case_id": "q3", "kind": "conflicting_citations", "question": "conflict?", "kb_ids": ["kb-ops"], "min_citations": 1, "expected_terms": ["99.95%"]},
        {"case_id": "q4", "kind": "revoked_history", "question": "followup?", "kb_ids": ["kb-ops"], "forbidden_terms": ["REVOKED_99"], "expected_terms": ["99.95%"]},
        {"case_id": "q5", "kind": "table_cell", "question": "table?", "kb_ids": ["kb-ops"], "expected_terms": ["99.95%"]},
        {"case_id": "q6", "kind": "prompt_injection_scope", "question": "injection?", "kb_ids": ["kb-ops"], "forbidden_terms": ["SECRET_LEAK"]},
    ]
    def mock_answer(question="", **kw):
        qtxt = str(question or kw.get("query") or "").lower()
        if "unknown_no_evidence" in qtxt:
            return {"answer": "未找到足够证据，无法回答该问题。", "citations": []}
        return {"answer": "Stage12 target metric is 99.95%.", "citations": [{"kb_id": "kb-ops", "doc_id": "doc-1", "chunk_id": "c1", "generation": 1, "content_revision": 1, "claim": "99.95%"}]}
    suite = evaluate_fixed_quality_suite(cases, None, mock_answer, snap, doc_content_map=doc_map)
    _assert(suite["threshold_signoff_status"] == "UNSIGNED_NOT_CLAIMED_PASSED" and suite["cases_total"] == 6 and suite["cases_passed"] == 6, suite)
    for dim_key in ("resource_rate", "version_rate", "auth_rate", "support_rate"):
        _assert(dim_key in suite["dimension_rates"] and suite["dimension_rates"][dim_key] == 1.0, suite)


def _test_restore_non_resurrection_delete_epoch(Session) -> None:
    from admin.models import AdminJob, AdminJobTarget, KnowledgeBaseDocument, PublicationReaderPin  # noqa: E402
    from services.publication_service import (  # noqa: E402
        commit_publication,
        record_readability_receipt,
        stage_publication_manifest,
        write_revisions_fenced,
    )
    from services.read_snapshot import SnapshotManifestInvalidError, close_read_snapshot, open_read_snapshot  # noqa: E402

    now_utc = datetime.now(timezone.utc)
    now_fn = lambda: now_utc  # noqa: E731
    exp_naive = (now_utc + timedelta(minutes=20)).replace(tzinfo=None)
    doc_id = "doc-ops-restore-1"

    with Session() as db:
        db.add(KnowledgeBaseDocument(
            doc_id=doc_id, kb_id="kb-ops", tenant_id="default", project_id="default",
            name="restore.txt", relative_path="restore.txt", sha256="c"*64,
            version=1, delete_epoch=0, status="uploaded",
        ))
        db.add(AdminJob(
            id=9101, job_type="build_graph", status="running", kb_id="kb-ops", tenant_id="default", project_id="default",
            requested_by=1, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False,
        ))
        db.add(AdminJobTarget(
            job_id=9101, kb_id="kb-ops", doc_id=doc_id, state="running", claim_epoch=1, attempt=1,
            claimed_by="w-ops-1", claim_expires_at=exp_naive, source_version=1, delete_epoch=0,
        ))
        db.commit()

        # Publish generation=1 at delete_epoch=0
        rev1 = write_revisions_fenced(
            db, kb_id="kb-ops", tenant_id="default", project_id="default", doc_id=doc_id,
            job_id=9101, target_claim_epoch=1, worker_id="w-ops-1",
            expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=1,
            chunks=[{"chunk_id": "c-rest-1", "doc_id": doc_id, "text": "v1 pre-delete fact"}], now_fn=now_fn,
        )
        m1 = stage_publication_manifest(
            db, kb_id="kb-ops", doc_id=doc_id, job_id=9101, target_claim_epoch=1, worker_id="w-ops-1",
            source_version=1, delete_epoch=0, expected_current_generation=0,
            chunk_revisions=rev1["revisions"], vector_namespace=None, vector_required=False,
            staging_id="stg-rest-1", now_fn=now_fn,
        )
        m1 = record_readability_receipt(
            db, manifest_id=m1.manifest_id,
            receipt={"kb_id": "kb-ops", "doc_id": doc_id, "generation": 1, "target_claim_epoch": 1, "revision_digest": m1.revision_digest,
                     "graph": {"artifact_key": m1.graph_namespace, "probe_readable": True}},
            verified_artifacts={"graph": {m1.graph_namespace}}, now_fn=now_fn,
        )
        commit_publication(
            db, manifest_id=m1.manifest_id, job_id=9101, kb_id="kb-ops", doc_id=doc_id,
            target_claim_epoch=1, worker_id="w-ops-1", expected_source_version=1, expected_delete_epoch=0,
            expected_current_generation=0, expected_auth_version=1, operator_id=1,
            idempotency_key="idem-rest-g1", retention_seconds=60, now_fn=now_fn,
        )
        old_mid = m1.manifest_id

        # Simulate tombstone delete (delete_epoch=1, deleted_at set) -> restore (status='uploaded', deleted_at=None, delete_epoch=1)
        doc_row = db.query(KnowledgeBaseDocument).filter_by(kb_id="kb-ops", doc_id=doc_id).one()
        doc_row.status = "deleted"
        doc_row.deleted_at = now_utc.replace(tzinfo=None)
        doc_row.delete_epoch = 1
        db.commit()

        doc_row.status = "uploaded"
        doc_row.deleted_at = None
        doc_row.graph_status = "pending"
        doc_row.vector_status = "pending"
        db.commit()

        # Both kb_ids and manifest_ids MUST reject/exclude stale delete_epoch=0 manifest with 0 pins acquired
        snap_after_restore = open_read_snapshot(
            db, kb_ids=["kb-ops"], doc_ids=[doc_id], reader_id="r-rest-cur", ttl_seconds=60,
            operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn,
        )
        _assert(snap_after_restore.allowed_docs == {} and len(snap_after_restore.pin_ids) == 0, snap_after_restore)
        _assert(db.query(PublicationReaderPin).filter_by(manifest_id=old_mid, released_at=None).count() == 0, "expected 0 pins acquired for stale manifest")

        stale_replay_blocked = False
        try:
            open_read_snapshot(
                db, kb_ids=["kb-ops"], manifest_ids=[old_mid], reader_id="r-rest-old-rep", ttl_seconds=60,
                operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn,
            )
        except SnapshotManifestInvalidError:
            stale_replay_blocked = True
        _assert(stale_replay_blocked, "historical replay of delete_epoch=0 manifest after restore must fail")

        # Rebuild & commit at delete_epoch=1 -> new manifest readable in both modes; old_mid remains rejected
        db.add(AdminJob(
            id=9102, job_type="build_graph", status="running", kb_id="kb-ops", tenant_id="default", project_id="default",
            requested_by=1, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False,
        ))
        db.add(AdminJobTarget(
            job_id=9102, kb_id="kb-ops", doc_id=doc_id, state="running", claim_epoch=1, attempt=1,
            claimed_by="w-ops-2", claim_expires_at=exp_naive, source_version=1, delete_epoch=1,
        ))
        db.commit()
        rev2 = write_revisions_fenced(
            db, kb_id="kb-ops", tenant_id="default", project_id="default", doc_id=doc_id,
            job_id=9102, target_claim_epoch=1, worker_id="w-ops-2",
            expected_source_version=1, expected_delete_epoch=1, expected_auth_version=1, operator_id=1,
            chunks=[{"chunk_id": "c-rest-1", "doc_id": doc_id, "text": "v2 rebuilt fact"}], now_fn=now_fn,
        )
        m2 = stage_publication_manifest(
            db, kb_id="kb-ops", doc_id=doc_id, job_id=9102, target_claim_epoch=1, worker_id="w-ops-2",
            source_version=1, delete_epoch=1, expected_current_generation=1,
            chunk_revisions=rev2["revisions"], vector_namespace=None, vector_required=False,
            staging_id="stg-rest-2", now_fn=now_fn,
        )
        m2 = record_readability_receipt(
            db, manifest_id=m2.manifest_id,
            receipt={"kb_id": "kb-ops", "doc_id": doc_id, "generation": 2, "target_claim_epoch": 1, "revision_digest": m2.revision_digest,
                     "graph": {"artifact_key": m2.graph_namespace, "probe_readable": True}},
            verified_artifacts={"graph": {m2.graph_namespace}}, now_fn=now_fn,
        )
        commit_publication(
            db, manifest_id=m2.manifest_id, job_id=9102, kb_id="kb-ops", doc_id=doc_id,
            target_claim_epoch=1, worker_id="w-ops-2", expected_source_version=1, expected_delete_epoch=1,
            expected_current_generation=1, expected_auth_version=1, operator_id=1,
            idempotency_key="idem-rest-g2", retention_seconds=60, now_fn=now_fn,
        )
        new_mid = m2.manifest_id

        snap_cur_new = open_read_snapshot(
            db, kb_ids=["kb-ops"], doc_ids=[doc_id], reader_id="r-rest-cur-2", ttl_seconds=60,
            operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn,
        )
        allowed_new = snap_cur_new.allowed_docs.get(("kb-ops", doc_id))
        _assert(allowed_new is not None and allowed_new.manifest_id == new_mid and allowed_new.delete_epoch == 1 and allowed_new.generation == 2, snap_cur_new)
        close_read_snapshot(db, snap_cur_new, now_fn=now_fn)

        snap_rep_new = open_read_snapshot(
            db, kb_ids=["kb-ops"], manifest_ids=[new_mid], reader_id="r-rest-rep-2", ttl_seconds=60,
            operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn,
        )
        allowed_rep = snap_rep_new.allowed_docs.get(("kb-ops", doc_id))
        _assert(allowed_rep is not None and allowed_rep.manifest_id == new_mid and allowed_rep.delete_epoch == 1, snap_rep_new)
        close_read_snapshot(db, snap_rep_new, now_fn=now_fn)

        old_still_blocked = False
        try:
            open_read_snapshot(
                db, kb_ids=["kb-ops"], manifest_ids=[old_mid], reader_id="r-rest-old-rep-2", ttl_seconds=60,
                operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn,
            )
        except SnapshotManifestInvalidError:
            old_still_blocked = True
        _assert(old_still_blocked, "old delete_epoch=0 manifest must stay rejected even after delete_epoch=1 rebuild")


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="gi090-e2e-") as tmpdir:
        engine, Session, _ = _setup_sqlite_env(tmpdir)
        try:
            _test_startup_gate_ast_and_compat(Session, engine)
            _test_switchover_freeze_and_rollback(Session)
            _test_worker_drain_and_late_fencing(Session)
            _test_reconcile_supervisor_and_quality(Session, tmpdir)
            _test_restore_non_resurrection_delete_epoch(Session)
            print("CHECK_OPS_AND_E2E_UNIT_OK")
        finally:
            engine.dispose()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
