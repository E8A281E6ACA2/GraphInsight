#!/usr/bin/env python3
"""Stage 11 (GI-WO-070.02) offline unit & AST verification for audit ledger, redaction, and trace continuity."""
from __future__ import annotations

import ast
import io
import json
import logging
import os
import sys
import tempfile
from datetime import datetime, timedelta, timezone
from pathlib import Path
from unittest.mock import MagicMock

from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _setup_sqlite_env(tmpdir: str):
    db_path = Path(tmpdir) / "audit_trace_unit.sqlite3"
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
                "CREATE UNIQUE INDEX IF NOT EXISTS uq_chunk_revisions_current "
                "ON chunk_revisions (kb_id, chunk_id) WHERE revision_status = 'current'"
            )
        )
    SessionMaker = sessionmaker(autocommit=False, autoflush=False, bind=engine)
    return engine, SessionMaker


def _check_doc_qa_static_boundaries() -> None:
    doc_qa_path = BACKEND_DIR / "api" / "routes" / "doc_qa.py"
    src = doc_qa_path.read_text(encoding="utf-8")
    tree = ast.parse(src, filename=str(doc_qa_path))
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                _assert(
                    not alias.name.startswith("admin"),
                    f"doc_qa.py must NOT import admin.*: found {alias.name}",
                )
        elif isinstance(node, ast.ImportFrom):
            mod = node.module or ""
            _assert(
                not mod.startswith("admin"),
                f"doc_qa.py must NOT import from admin.*: found {mod}",
            )
    _assert("payload.question" not in src.split("record_qa_trace")[0] or "redact_prompt_text" in src, "doc_qa.py must redact question logs")
    for forbidden_line in ('"question": payload.question', '"item": item'):
        _assert(forbidden_line not in src, f"doc_qa.py still leaks raw field: {forbidden_line}")


def _check_redaction_and_logger() -> None:
    if str(BACKEND_DIR) not in sys.path:
        sys.path.insert(0, str(BACKEND_DIR))
    from core.redaction import (
        redact_prompt_text,
        redact_structure,
        redact_text,
        register_redaction_secret,
        safe_json_dumps_redacted,
        unregister_redaction_secret,
    )
    from core.logger import JSONFormatter, SensitiveDataFilter, TextFormatter

    token_canary = "TOKEN_CANARY_py_redaction_99887766"
    prompt_canary = "PROMPT_CANARY_py_sensitive_question_42"
    register_redaction_secret(token_canary)
    try:
        payload = {
            "question": prompt_canary,
            "answer_preview": "contains " + token_canary,
            "prompt_tokens": 99,
            "api_key": "sk-live-secret999999999",
            "pg": "postgresql://admin:pass1234@127.0.0.1:5432/db",
            "note": f"Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sigabcdef12 {token_canary}",
        }
        scrubbed = redact_structure(payload)
        encoded = safe_json_dumps_redacted(payload)
        _assert(token_canary not in encoded and prompt_canary not in encoded, f"canary leaked in redacted json: {encoded}")
        _assert("pass1234" not in encoded and "sk-live-secret999999999" not in encoded, f"secret leaked: {encoded}")
        _assert(scrubbed["prompt_tokens"] == 99, f"numeric safe key corrupted: {scrubbed}")
        _assert(str(scrubbed["question"]).startswith("[REDACTED_TEXT len="), f"prompt placeholder missing: {scrubbed['question']}")
        _assert(redact_text("kb-prod-key_1234567890", structural=True) == "kb-prod-key_1234567890", "structural id must stay intact")

        # Logger must NEVER output partial val[:2]***val[-2:] secret substrings
        rec = logging.LogRecord(
            name="gi.test",
            level=logging.INFO,
            pathname=__file__,
            lineno=1,
            msg=f"auth failure for {token_canary} Bearer secretTokenValue999",
            args=(),
            exc_info=None,
        )
        rec.context = {"token": token_canary, "question": prompt_canary, "api_key": "sk-test-abcdef123456789"}
        rec.trace_id = "trace-py-logger-01"
        sf = SensitiveDataFilter(["password", "token", "api_key", "secret", "authorization"])
        j_out = JSONFormatter(sf).format(rec)
        t_out = TextFormatter(sf).format(rec)
        _assert(sf.mask_value(token_canary) == "[REDACTED]", "mask_value must emit full [REDACTED]")
        _assert("trace-py-logger-01" in j_out, f"JSON logger dropped trace_id: {j_out}")
        for out in (j_out, t_out):
            _assert(token_canary not in out and prompt_canary not in out, f"logger leaked canary: {out}")
            _assert("TO***" not in out and "***66" not in out, f"logger leaked partial secret mask: {out}")
            _assert("[REDACTED]" in out, f"logger missing [REDACTED]: {out}")
    finally:
        unregister_redaction_secret(token_canary)


def _check_qa_trace_runtime(SessionMaker) -> None:
    from types import SimpleNamespace
    from admin.models import AdminQATrace
    from services import qa_trace_runtime
    from core.redaction import register_redaction_secret, unregister_redaction_secret

    token_canary = "TOKEN_CANARY_qa_trace_secret_5544"
    prompt_canary = "PROMPT_CANARY_qa_trace_question_5544"
    register_redaction_secret(token_canary)
    try:
        qa_trace_runtime.reset_diagnostic_trace_metrics_for_test()
        req = SimpleNamespace(state=SimpleNamespace(trace_id="trace-diag-001"))

        # 1. Transient failure once -> bounded retry succeeds without increment drop count
        orig_create = qa_trace_runtime.qa_trace_service.create_trace
        calls = {"n": 0}

        def flaky_create(db, payload):
            calls["n"] += 1
            if calls["n"] == 1:
                raise RuntimeError(f"transient {token_canary}")
            return orig_create(db, payload)

        db = SessionMaker()
        try:
            qa_trace_runtime.qa_trace_service.create_trace = flaky_create
            ok = qa_trace_runtime.record_qa_trace(
                db,
                request=req,
                operator_id=1,
                qa_type="graph",
                question=prompt_canary,
                top_k=5,
                started_at=0.0,
                result={"answer": f"secret {token_canary} {prompt_canary}", "trace": {"retrieval": {"count": 1}}},
                max_attempts=2,
            )
            _assert(ok is True and calls["n"] == 2, f"expected bounded retry success in 2 calls, got ok={ok} calls={calls['n']}")
            metrics = qa_trace_runtime.get_diagnostic_trace_metrics()
            _assert(metrics["diagnostic_trace_drop_count"] == 0, f"drop count should still be 0: {metrics}")

            row = db.query(AdminQATrace).filter_by(trace_id="trace-diag-001").one()
            _assert(prompt_canary not in (row.question or "") and prompt_canary not in (row.answer_preview or ""), "prompt leaked into admin_qa_traces")
            _assert(token_canary not in (row.answer_preview or ""), "token leaked into admin_qa_traces")

            # 2. Both attempts fail/None -> increments diagnostic_trace_drop_count
            qa_trace_runtime.qa_trace_service.create_trace = lambda _db, _p: None
            ok2 = qa_trace_runtime.record_qa_trace(
                db,
                request=SimpleNamespace(state=SimpleNamespace(trace_id="trace-diag-002")),
                operator_id=1,
                qa_type="vector",
                question="normal question",
                top_k=3,
                started_at=0.0,
                max_attempts=2,
            )
            _assert(ok2 is False, "expected False when all trace attempts return None")
            m2 = qa_trace_runtime.get_diagnostic_trace_metrics()
            _assert(m2["diagnostic_trace_drop_count"] == 1 and m2["last_dropped_trace_id"] == "trace-diag-002", f"unexpected drop metrics: {m2}")
        finally:
            qa_trace_runtime.qa_trace_service.create_trace = orig_create
            db.close()
    finally:
        unregister_redaction_secret(token_canary)


def _check_same_tx_audit_and_consumption(SessionMaker) -> None:
    from admin.models import (
        AdminAuditEventConsumption,
        AdminAuditEventLedger,
        AdminJob,
        AdminJobTarget,
        AdminLog,
        AdminUser,
        DocQAGeneration,
        DocumentPublication,
        KnowledgeBase,
        KnowledgeBaseDocument,
        PublicationGCLedger,
        PublicationManifest,
    )
    import admin.services.audit_ledger_service as audit_svc
    from services import generation_service, publication_service

    now = datetime(2026, 11, 23, 2, 0, 0, tzinfo=timezone.utc)
    now_fn = lambda: now  # noqa: E731

    db = SessionMaker()
    try:
        db.add(AdminUser(id=1, username="alice", email="alice@example.invalid", password_hash="x", is_active=True, auth_version=1))
        db.add(KnowledgeBase(id="kb-1", tenant_id="t-1", project_id="p-1", name="KB 1", status="active", storage_prefix="kb-1", created_by=1, updated_by=1))
        db.add(KnowledgeBaseDocument(doc_id="doc-a", kb_id="kb-1", tenant_id="t-1", project_id="p-1", name="a.txt", relative_path="a.txt", sha256="a"*64, version=1, delete_epoch=0, status="uploaded"))
        db.add(AdminJob(id=10, job_type="build_graph", status="running", kb_id="kb-1", tenant_id="t-1", project_id="p-1", requested_by=1, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False))
        db.add(AdminJobTarget(job_id=10, kb_id="kb-1", doc_id="doc-a", state="running", claim_epoch=1, attempt=1, claimed_by="w-1", claim_expires_at=(now + timedelta(minutes=20)).replace(tzinfo=None), source_version=1, delete_epoch=0))
        db.commit()

        # 1. record_audit_event_tx dedup + consume_audit_event_once single-effect guarantee
        inserted1 = audit_svc.record_audit_event_tx(
            db, event_id="evt-dedup-1", action="test_action", resource="test", trace_id="t-1", source_plane="python_worker"
        )
        inserted2 = audit_svc.record_audit_event_tx(
            db, event_id="evt-dedup-1", action="test_action", resource="test", trace_id="t-1", source_plane="python_worker"
        )
        db.commit()
        _assert(inserted1 is True and inserted2 is False, f"expected True then False on duplicate event_id, got {inserted1}/{inserted2}")

        side_effects = {"n": 0}
        try:
            def _boom(_tx):
                side_effects["n"] += 1
                raise RuntimeError("consumer effect boom")
            audit_svc.consume_audit_event_once(db, consumer_id="c1", event_id="evt-dedup-1", apply_fn=_boom)
            raise AssertionError("expected consumer error")
        except RuntimeError:
            pass
        _assert(db.query(AdminAuditEventConsumption).count() == 0, "failed consumption must roll back claim")
        c1 = audit_svc.consume_audit_event_once(db, consumer_id="c1", event_id="evt-dedup-1", apply_fn=lambda _tx: side_effects.__setitem__("n", side_effects["n"] + 1))
        c2 = audit_svc.consume_audit_event_once(db, consumer_id="c1", event_id="evt-dedup-1", apply_fn=lambda _tx: side_effects.__setitem__("n", side_effects["n"] + 1))
        _assert(c1 is True and c2 is False and side_effects["n"] == 2, f"single-effect failed: c1={c1} c2={c2} n={side_effects['n']}")

        # 2. Publication commit_publication same-TX rollback on audit failure + clean success
        rev_res = publication_service.write_revisions_fenced(
            db, job_id=10, kb_id="kb-1", tenant_id="t-1", project_id="p-1", doc_id="doc-a", worker_id="w-1", target_claim_epoch=1,
            expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=1,
            chunks=[{"chunk_id": "c-1", "doc_id": "doc-a", "text": "hello"}],
            now_fn=now_fn,
        )
        m = publication_service.stage_publication_manifest(
            db, kb_id="kb-1", doc_id="doc-a", job_id=10, target_claim_epoch=1, worker_id="w-1",
            source_version=1, delete_epoch=0, expected_current_generation=0,
            chunk_revisions=rev_res["revisions"], vector_namespace=None, vector_required=False,
            staging_id="st-1", now_fn=now_fn,
        )
        m = publication_service.record_readability_receipt(
            db, manifest_id=m.manifest_id,
            receipt={"kb_id": "kb-1", "doc_id": "doc-a", "generation": 1, "target_claim_epoch": 1, "revision_digest": m.revision_digest, "graph": {"artifact_key": m.graph_namespace, "probe_readable": True}},
            verified_artifacts={"graph": {m.graph_namespace}}, now_fn=now_fn,
        )

        orig_pub_audit = publication_service.record_audit_event_tx
        try:
            def _fail_audit(*_a, **_kw):
                raise RuntimeError("injected audit insert fail")
            publication_service.record_audit_event_tx = _fail_audit
            try:
                publication_service.commit_publication(
                    db, job_id=10, kb_id="kb-1", doc_id="doc-a", manifest_id=m.manifest_id,
                    target_claim_epoch=1, worker_id="w-1", expected_source_version=1, expected_delete_epoch=0,
                    expected_current_generation=0, expected_auth_version=1, operator_id=1, idempotency_key="idem-pub-audit", now_fn=now_fn,
                )
                raise AssertionError("commit_publication should fail closed on audit failure")
            except RuntimeError as exc:
                _assert("injected audit insert fail" in str(exc), str(exc))
            _assert(db.query(DocumentPublication).count() == 0, "rollback left publication row")
            _assert(db.query(AdminLog).filter_by(action="publication_committed").count() == 0, "rollback left admin_logs row")
        finally:
            publication_service.record_audit_event_tx = orig_pub_audit

        publication_service.commit_publication(
            db, job_id=10, kb_id="kb-1", doc_id="doc-a", manifest_id=m.manifest_id,
            target_claim_epoch=1, worker_id="w-1", expected_source_version=1, expected_delete_epoch=0,
            expected_current_generation=0, expected_auth_version=1, operator_id=1, idempotency_key="idem-pub-audit", now_fn=now_fn,
        )
        _assert(db.query(AdminAuditEventLedger).filter_by(event_id=f"pub_commit:{m.manifest_id}", tenant_id="t-1", project_id="p-1").count() == 1, "missing pub_commit ledger row")

        # 3. Generation lifecycle audit fail-closed + persistence
        orig_gen_audit = generation_service.record_audit_event_tx
        try:
            generation_service.record_audit_event_tx = lambda *_a, **_kw: (_ for _ in ()).throw(RuntimeError("gen audit boom"))
            try:
                generation_service.create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="PROMPT_CANARY_gen_1", idempotency_key="k-gen-1", now_fn=now_fn)
                raise AssertionError("expected gen create fail-closed rollback")
            except RuntimeError:
                pass
            _assert(db.query(DocQAGeneration).count() == 0, "failed audit must roll back generation create")
        finally:
            generation_service.record_audit_event_tx = orig_gen_audit

        res_gen = generation_service.create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="PROMPT_CANARY_gen_1", idempotency_key="k-gen-1", now_fn=now_fn)
        gid = res_gen["generation_id"]
        _assert(db.query(AdminAuditEventLedger).filter_by(event_id=f"gen_create:{gid}").count() == 1, "missing gen_create ledger row")
        generation_service.cancel_generation(db, generation_id=gid, caller_principal_id=1, expected_auth_version=1, now_fn=now_fn)
        _assert(db.query(AdminAuditEventLedger).filter_by(action="generation_cancelled", resource_id=gid).count() == 1, "missing gen_cancel ledger row")

        # 3b. Revoked termination emits generation_revoked_terminated in same TX
        res_gen2 = generation_service.create_or_get_generation(db, principal_id=1, expected_auth_version=1, kb_id="kb-1", question="PROMPT_CANARY_gen_2", idempotency_key="k-gen-2", now_fn=now_fn)
        gid2 = res_gen2["generation_id"]
        u1 = db.query(AdminUser).filter_by(id=1).one()
        u1.auth_version = 2
        db.commit()
        term_ids = generation_service.terminate_revoked_generation(db, principal_id=1, generation_id=gid2, now_fn=now_fn)
        _assert(gid2 in term_ids, f"expected {gid2} terminated, got {term_ids}")
        _assert(db.query(AdminAuditEventLedger).filter_by(action="generation_revoked_terminated", resource_id=gid2).count() == 1, "missing gen_term ledger row")

        # 4. GC reconcile purge same-TX audit + replay no-op
        db.add(
            PublicationManifest(
                manifest_id="man-gc-1", kb_id="kb-1", doc_id="doc-a", job_id=10, generation=2,
                graph_namespace="ns-g-2", vector_namespace=None, file_key="file-k-2", revision_digest="0"*64,
                state="cleaning", cleaning_epoch=1, cleaning_claimed_by="cleaner-1",
                created_at=now.replace(tzinfo=None), updated_at=now.replace(tzinfo=None),
            )
        )
        db.add_all([
            PublicationGCLedger(manifest_id="man-gc-1", leg="graph", artifact_key="ns-g-2", status="pending", updated_at=now.replace(tzinfo=None)),
            PublicationGCLedger(manifest_id="man-gc-1", leg="vector", artifact_key="none", status="skipped", updated_at=now.replace(tzinfo=None)),
            PublicationGCLedger(manifest_id="man-gc-1", leg="file", artifact_key="file-k-2", status="skipped", updated_at=now.replace(tzinfo=None)),
        ])
        db.commit()
        # Inject audit failure on final GC purge transition -> must roll back full_purged
        orig_pub_audit2 = publication_service.record_audit_event_tx
        try:
            publication_service.record_audit_event_tx = lambda *_a, **_kw: (_ for _ in ()).throw(RuntimeError("gc audit boom"))
            try:
                publication_service.reconcile_manifest_gc(
                    db, manifest_id="man-gc-1", cleaner_id="cleaner-1", cleaning_epoch=1,
                    deleters={"graph": lambda _k: None}, now_fn=now_fn,
                )
                raise AssertionError("expected gc purge fail-closed rollback on audit failure")
            except RuntimeError:
                pass
            m_gc = db.query(PublicationManifest).filter_by(manifest_id="man-gc-1").one()
            _assert(m_gc.state == "cleaning" and bool(m_gc.full_purged) is False, f"gc audit rollback failed: state={m_gc.state} purged={m_gc.full_purged}")
        finally:
            publication_service.record_audit_event_tx = orig_pub_audit2

        gc_res = publication_service.reconcile_manifest_gc(
            db, manifest_id="man-gc-1", cleaner_id="cleaner-1", cleaning_epoch=1,
            deleters={"graph": lambda _k: None}, now_fn=now_fn,
        )
        _assert(gc_res["state"] == "purged" and gc_res["replayed"] is False, f"unexpected gc_res: {gc_res}")
        _assert(db.query(AdminAuditEventLedger).filter_by(event_id="pub_gc_purge:man-gc-1:1", tenant_id="t-1", project_id="p-1").count() == 1, "missing gc_purge ledger row")
        gc_replay = publication_service.reconcile_manifest_gc(
            db, manifest_id="man-gc-1", cleaner_id="cleaner-1", cleaning_epoch=1,
            deleters={"graph": lambda _k: None}, now_fn=now_fn,
        )
        _assert(gc_replay["replayed"] is True, "expected gc replay")
        _assert(db.query(AdminAuditEventLedger).filter_by(event_id="pub_gc_purge:man-gc-1:1", tenant_id="t-1", project_id="p-1").count() == 1, "gc replay duplicated ledger row")
    finally:
        db.close()


def main() -> int:
    _check_doc_qa_static_boundaries()
    _check_redaction_and_logger()
    with tempfile.TemporaryDirectory(prefix="gi070-audit-unit-") as tmpdir:
        _, SessionMaker = _setup_sqlite_env(tmpdir)
        _check_qa_trace_runtime(SessionMaker)
        _check_same_tx_audit_and_consumption(SessionMaker)
    print("CHECK_AUDIT_AND_TRACE_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
