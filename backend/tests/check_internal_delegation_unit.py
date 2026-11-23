#!/usr/bin/env python3
"""Offline unit verification for GI-WO-040.03 signed internal delegation & worker checkpoints."""
from __future__ import annotations

import os
import sys
import tempfile
import time
import uuid
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

from fastapi.testclient import TestClient
from sqlalchemy import create_engine
from sqlalchemy.orm import sessionmaker


BACKEND_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(BACKEND_ROOT))
from _offline_services import install_offline_doubles  # noqa: E402

install_offline_doubles()

from api.internal_access import operator_id_from_headers  # noqa: E402
from api.internal_delegation import (  # noqa: E402
    INTERNAL_TOKEN_HEADER,
    TRACE_HEADER,
    DelegationVerificationError,
    compute_scope_hash,
    decode_and_verify_internal_token,
    load_internal_auth_config,
    override_delegation_verifier_for_test,
    sign_internal_jwt,
)
from main import app  # noqa: E402


TEST_ADMIN_SECRET = "test-admin-secret-key-040-03-do-not-reuse"
TEST_INTERNAL_SECRET = "test-internal-service-secret-040-03-distinct-key"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _user_token(
    *,
    route: str,
    method: str,
    perm: str,
    trace_id: str,
    uid: int = 7,
    av: int = 3,
    sub: str = "alice@example.invalid",
    tenant_id: str = "",
    project_id: str = "",
    kb_ids: tuple[str, ...] = (),
    iat: int | None = None,
    nbf: int | None = None,
    exp: int | None = None,
    jti: str | None = None,
    secret: str = TEST_INTERNAL_SECRET,
) -> str:
    now = int(time.time())
    iat_v = now if iat is None else iat
    nbf_v = now if nbf is None else nbf
    exp_v = (now + 30) if exp is None else exp
    clean_kbs = sorted({k.strip().lower() for k in kb_ids if k.strip()})
    return sign_internal_jwt(
        {
            "iss": "graphinsight-go",
            "aud": "graphinsight-python",
            "tok_type": "internal_delegation",
            "plane": "user",
            "sub": sub,
            "uid": uid,
            "av": av,
            "perm": perm,
            "route": route,
            "method": method,
            "scope": {
                "tenant_id": tenant_id.strip().lower(),
                "project_id": project_id.strip().lower(),
                "kb_ids": clean_kbs,
            },
            "scope_hash": compute_scope_hash(tenant_id, project_id, clean_kbs),
            "tid": trace_id,
            "jti": jti if jti is not None else uuid.uuid4().hex,
            "iat": iat_v,
            "nbf": nbf_v,
            "exp": exp_v,
        },
        secret,
    )


def _system_token(
    *,
    route: str,
    method: str,
    perm: str,
    trace_id: str,
    sub: str = "system:go-control-plane",
    actor_uid: object = 7,
    secret: str = TEST_INTERNAL_SECRET,
) -> str:
    now = int(time.time())
    payload = {
        "iss": "graphinsight-go",
        "aud": "graphinsight-python",
        "tok_type": "internal_service",
        "plane": "system",
        "sub": sub,
        "perm": perm,
        "route": route,
        "method": method,
        "scope": {"tenant_id": "", "project_id": "", "kb_ids": []},
        "scope_hash": compute_scope_hash("", "", ()),
        "tid": trace_id,
        "jti": uuid.uuid4().hex,
        "iat": now,
        "nbf": now,
        "exp": now + 30,
    }
    if actor_uid is not None:
        payload["actor_uid"] = actor_uid
    return sign_internal_jwt(payload, secret)


def _check_secret_and_decoder_rules() -> None:
    # 1. Scope hash parity vectors (must match Go InternalScopeHash verbatim)
    _assert(
        compute_scope_hash("", "", ()) == "565d240f5343e625ae579a4d45a770f1f02c6368b5ed4d06da4fbe6f47c28866",
        f"unexpected empty scope hash: {compute_scope_hash('', '', ())}",
    )
    _assert(
        compute_scope_hash(" Tenant-A ", "Proj-1", ["KB-B", "kb-a", "kb-b"])
        == compute_scope_hash("tenant-a", "proj-1", ["kb-a", "kb-b"]),
        "scope_hash normalization mismatch",
    )

    # 2. Empty secret / matching admin secret -> 503 INTERNAL_AUTH_UNAVAILABLE
    for bad_secret in ("", "   ", TEST_ADMIN_SECRET):
        with patch.dict(
            os.environ,
            {
                "INTERNAL_AUTH_ENFORCE": "true",
                "ADMIN_SECRET_KEY": TEST_ADMIN_SECRET,
                "INTERNAL_SERVICE_SECRET": bad_secret,
            },
            clear=False,
        ):
            cfg = load_internal_auth_config()
            raised = False
            try:
                decode_and_verify_internal_token("a.b.c", cfg=cfg)
            except DelegationVerificationError as exc:
                raised = True
                _assert(exc.status_code == 503 and exc.error_code == "INTERNAL_AUTH_UNAVAILABLE", f"unexpected err: {exc.status_code} {exc.error_code}")
            _assert(raised, f"expected 503 for bad secret {bad_secret!r}")

    with patch.dict(
        os.environ,
        {
            "INTERNAL_AUTH_ENFORCE": "true",
            "ADMIN_SECRET_KEY": TEST_ADMIN_SECRET,
            "INTERNAL_SERVICE_SECRET": TEST_INTERNAL_SECRET,
            "INTERNAL_AUTH_CLOCK_SKEW_SECONDS": "10",
            "INTERNAL_DELEGATION_MAX_TTL_SECONDS": "60",
        },
        clear=False,
    ):
        cfg = load_internal_auth_config()
        fixed_now = 1763800000
        tok = _user_token(
            route="/api/internal/docqa",
            method="POST",
            perm="qa:ask",
            trace_id="t-clock",
            kb_ids=("kb-1",),
            iat=fixed_now,
            nbf=fixed_now,
            exp=fixed_now + 30,
        )
        # t = exp - 1 succeeds
        ok = decode_and_verify_internal_token(
            tok,
            cfg=cfg,
            expected_route="/api/internal/docqa",
            expected_method="POST",
            expected_trace_id="t-clock",
            expected_scope_hash=compute_scope_hash("", "", ("kb-1",)),
            allowed_planes_perms={"user": "qa:ask"},
            now_fn=lambda: float(fixed_now + 29),
        )
        _assert(ok.uid == 7 and ok.auth_version == 3, f"unexpected verified claims: {ok}")

        # t == exp MUST REJECT even with clock_skew = 10s (OV5-09)
        for boundary in (fixed_now + 30, fixed_now + 31):
            expired = False
            try:
                decode_and_verify_internal_token(tok, cfg=cfg, now_fn=lambda b=boundary: float(b))
            except DelegationVerificationError as exc:
                expired = True
                _assert(exc.error_code == "INTERNAL_TOKEN_EXPIRED", f"expected INTERNAL_TOKEN_EXPIRED at {boundary}, got {exc.error_code}")
            _assert(expired, f"expected boundary {boundary} to reject")

        # alg=none rejected
        import base64, json
        hdr = base64.urlsafe_b64encode(json.dumps({"alg": "none", "typ": "JWT"}).encode()).rstrip(b"=").decode()
        pld = base64.urlsafe_b64encode(json.dumps({"iss": "graphinsight-go", "aud": "graphinsight-python"}).encode()).rstrip(b"=").decode()
        for bad_tok in (
            f"{hdr}.{pld}.sig",
            tok[:-1] + ("A" if tok[-1] != "A" else "B"),
            _user_token(route="/api/internal/docqa", method="POST", perm="qa:ask", trace_id="t", jti="", iat=fixed_now, nbf=fixed_now, exp=fixed_now + 30),
            _user_token(route="/api/internal/docqa", method="POST", perm="qa:ask", trace_id="t", iat=fixed_now, nbf=fixed_now, exp=fixed_now + 120),
            _user_token(route="/api/internal/docqa", method="POST", perm="qa:ask", trace_id="t", uid=True, iat=fixed_now, nbf=fixed_now, exp=fixed_now + 30),  # type: ignore[arg-type]
            _user_token(route="/api/internal/docqa", method="POST", perm="qa:ask", trace_id="t", av=True, iat=fixed_now, nbf=fixed_now, exp=fixed_now + 30),  # type: ignore[arg-type]
            _user_token(route="/api/internal/docqa", method="POST", perm="qa:ask", trace_id="t", uid=0, iat=fixed_now, nbf=fixed_now, exp=fixed_now + 30),
            _user_token(route="/api/internal/docqa", method="POST", perm="qa:ask", trace_id="t", sub="system:escalate", iat=fixed_now, nbf=fixed_now, exp=fixed_now + 30),
            _system_token(route="/api/internal/jobs/wake", method="POST", perm="system:jobs:wake", trace_id="t", actor_uid=True),
        ):
            failed = False
            try:
                decode_and_verify_internal_token(bad_tok, cfg=cfg, now_fn=lambda: float(fixed_now + 1))
            except DelegationVerificationError:
                failed = True
            _assert(failed, f"expected malformed token rejection for {bad_tok[:32]}...")


def _check_all_7_routes_and_pre_llm() -> None:
    client = TestClient(app)
    env_patch = {
        "INTERNAL_AUTH_ENFORCE": "true",
        "ADMIN_SECRET_KEY": TEST_ADMIN_SECRET,
        "INTERNAL_SERVICE_SECRET": TEST_INTERNAL_SECRET,
        "INTERNAL_AUTH_REQUIRE_LIVE_VERIFY": "true",
        "SYSTEM_GOVERNANCE_ENABLED": "true",
    }
    with patch.dict(os.environ, env_patch, clear=False):
        # 1. OV5-01: Static headers rejected across ALL 7 routes
        routes = [
            ("POST", "/api/internal/docqa", {"question": "hi", "kb_ids": ["kb-1"]}),
            ("POST", "/api/internal/docqa/deep-research", {"question": "hi", "kb_ids": ["kb-1"]}),
            ("GET", "/api/internal/docqa/health?probe_llm=false", None),
            ("POST", "/api/internal/docqa/retrieval-diagnostics", {"question": "hi", "kb_ids": ["kb-1"]}),
            ("POST", "/api/internal/nl2cypher", {"natural_language": "find docs", "kb_ids": ["kb-1"]}),
            ("POST", "/api/internal/vector/delete-doc", {"doc_id": "d1", "kb_id": "kb-1"}),
            ("POST", "/api/internal/jobs/wake", {}),
        ]
        for method, path, body in routes:
            hdrs = {"X-Go-Orchestrator": "graphinsight-go", "X-Go-Proxy": "graphinsight-go", "X-Trace-Id": "t-static", "x-tenant-id": "t1", "x-project-id": "p1", "x-kb-id": "kb-1"}
            resp = client.request(method, path, json=body, headers=hdrs)
            _assert(resp.status_code == 401, f"expected 401 for {method} {path}, got {resp.status_code}")

        # 2. OV5-04: vector/delete-doc tenant/project/kb parity + operator_id spoofing prevention
        vec_tok = _user_token(
            route="/api/internal/vector/delete-doc",
            method="POST",
            perm="kb:delete",
            trace_id="t-vec",
            tenant_id="tenant-1",
            project_id="project-1",
            kb_ids=("kb-1",),
        )
        # Wrong KB in header vs body -> KB_CROSS_SCOPE
        with patch("api.routes.vector_internal.retrieval_orchestrator.delete_doc", return_value=True) as mock_del:
            mismatch = client.post(
                "/api/internal/vector/delete-doc",
                json={"doc_id": "doc-1", "kb_id": "kb-1"},
                headers={
                    INTERNAL_TOKEN_HEADER: vec_tok,
                    TRACE_HEADER: "t-vec",
                    "x-tenant-id": "tenant-1",
                    "x-project-id": "project-1",
                    "x-kb-id": "kb-other",
                },
            )
            _assert(mismatch.status_code in {400, 403}, f"expected scope rejection, got {mismatch.status_code}")
            _assert(mock_del.call_count == 0, "expected 0 delete_doc calls on scope mismatch")

            # Missing tenant/project -> 400 KB_SCOPE_REQUIRED
            no_parent = client.post(
                "/api/internal/vector/delete-doc",
                json={"doc_id": "doc-1", "kb_id": "kb-1"},
                headers={INTERNAL_TOKEN_HEADER: vec_tok, TRACE_HEADER: "t-vec", "x-kb-id": "kb-1"},
            )
            _assert(no_parent.status_code == 400, f"expected 400 missing tenant/project, got {no_parent.status_code}")

            ok_del = client.post(
                "/api/internal/vector/delete-doc",
                json={"doc_id": "doc-1", "kb_id": "kb-1"},
                headers={
                    INTERNAL_TOKEN_HEADER: vec_tok,
                    TRACE_HEADER: "t-vec",
                    "x-tenant-id": "tenant-1",
                    "x-project-id": "project-1",
                    "x-kb-id": "kb-1",
                },
            )
            _assert(ok_del.status_code == 200, f"expected 200 on matching vector delete, got {ok_del.status_code}: {ok_del.text}")
            mock_del.assert_called_once_with("doc-1", "kb-1")

        # 3. operator_id_from_headers ignores spoofed x-auth-user-id=999
        fake_req = SimpleNamespace(
            headers={"x-auth-user-id": "999"},
            state=SimpleNamespace(delegation=SimpleNamespace(plane="user", uid=7)),
        )
        _assert(operator_id_from_headers(fake_req) == 7, "operator_id must come from verified delegation uid")  # type: ignore[arg-type]

        # 4. SYSTEM_GOVERNANCE_ENABLED=false rejects system docqa/health probe
        sys_health_tok = _system_token(route="/api/internal/docqa/health", method="GET", perm="system:docqa:health", trace_id="t-sys-off")
        with patch.dict(os.environ, {"SYSTEM_GOVERNANCE_ENABLED": "false"}, clear=False):
            sys_off = client.get(
                "/api/internal/docqa/health?probe_llm=false",
                headers={INTERNAL_TOKEN_HEADER: sys_health_tok, TRACE_HEADER: "t-sys-off"},
            )
            _assert(sys_off.status_code == 403, f"expected 403 SYSTEM_GOVERNANCE_REVOKED, got {sys_off.status_code}")

        # 5. OV5-06: pre_llm fail-closed on docqa, deep-research, nl2cypher (0 LLM calls on revocation & outage)
        docqa_tok = _user_token(route="/api/internal/docqa", method="POST", perm="qa:ask", trace_id="t-docqa-prellm", kb_ids=("kb-1",))
        dr_tok = _user_token(route="/api/internal/docqa/deep-research", method="POST", perm="qa:ask", trace_id="t-dr-prellm", kb_ids=("kb-1",))
        nl_tok = _user_token(route="/api/internal/nl2cypher", method="POST", perm="nl2cypher:use", trace_id="t-nl-prellm", kb_ids=("kb-1",))

        import services.doc_qa_service as dq_mod
        import services.nl2cypher_service as nl_mod
        fake_citations = {"items": [{"id": "c1", "title": "T", "location": "L", "text": "Evidence text", "retrieval_score": 0.9}], "trace": {}}
        with patch.object(dq_mod.retrieval_orchestrator, "retrieve", return_value=fake_citations),              patch.object(dq_mod.doc_qa_service, "_refresh_runtime_config", lambda: None),              patch.object(dq_mod.doc_qa_service, "enabled", True),              patch.object(dq_mod.doc_qa_service, "_client", object()),              patch.object(dq_mod.doc_qa_service, "_request_llm_json") as mock_docqa_llm,              patch.object(nl_mod, "get_ai_runtime_config", return_value={"enabled": True, "api_key": "dummy", "model": "gpt-4o-mini", "temperature": 0.0, "max_tokens": 100}),              patch.object(nl_mod.NL2CypherService, "_build_prompt", return_value=[{"role": "user", "content": "hi"}]), patch.object(nl_mod.NL2CypherService, "_call_llm") as mock_nl_llm:

            # (a) Verifier revokes
            with override_delegation_verifier_for_test(lambda req: {"valid": False, "error_code": "TOKEN_REVOKED", "reason": "revoked"}):
                r1 = client.post("/api/internal/docqa", json={"question": "q", "kb_ids": ["kb-1"]}, headers={INTERNAL_TOKEN_HEADER: docqa_tok, TRACE_HEADER: "t-docqa-prellm", "x-auth-user-id": "999"})
                r2 = client.post("/api/internal/docqa/deep-research", json={"question": "q", "kb_ids": ["kb-1"]}, headers={INTERNAL_TOKEN_HEADER: dr_tok, TRACE_HEADER: "t-dr-prellm"})
                r3 = client.post("/api/internal/nl2cypher", json={"natural_language": "find nodes", "kb_ids": ["kb-1"]}, headers={INTERNAL_TOKEN_HEADER: nl_tok, TRACE_HEADER: "t-nl-prellm"})
                _assert(r1.status_code == 401 and r2.status_code == 401 and r3.status_code == 401, f"expected 401 across all pre_llm revocations: {r1.status_code}, {r2.status_code}, {r3.status_code}")
                _assert(mock_docqa_llm.call_count == 0 and mock_nl_llm.call_count == 0, "expected 0 LLM calls when revoked")

            # (b) Verifier outage (empty GO_INTERNAL_VERIFY_URL) -> 503 AUTHZ_UNAVAILABLE, 0 LLM calls
            with patch.dict(os.environ, {"GO_INTERNAL_VERIFY_URL": ""}, clear=False):
                with override_delegation_verifier_for_test(None):
                    o1 = client.post("/api/internal/docqa", json={"question": "q", "kb_ids": ["kb-1"]}, headers={INTERNAL_TOKEN_HEADER: docqa_tok, TRACE_HEADER: "t-docqa-prellm"})
                    o2 = client.post("/api/internal/docqa/deep-research", json={"question": "q", "kb_ids": ["kb-1"]}, headers={INTERNAL_TOKEN_HEADER: dr_tok, TRACE_HEADER: "t-dr-prellm"})
                    o3 = client.post("/api/internal/nl2cypher", json={"natural_language": "find nodes", "kb_ids": ["kb-1"]}, headers={INTERNAL_TOKEN_HEADER: nl_tok, TRACE_HEADER: "t-nl-prellm"})
                    _assert(o1.status_code == 503 and o2.status_code == 503 and o3.status_code == 503, f"expected 503 AUTHZ_UNAVAILABLE on outage: {o1.status_code}, {o2.status_code}, {o3.status_code}")
                    _assert(mock_docqa_llm.call_count == 0 and mock_nl_llm.call_count == 0, "expected 0 LLM calls on verifier outage")


def _check_worker_checkpoints_and_planes() -> None:
    from admin.models import AdminJob, AdminLog, AdminUser, Base
    from admin.services.job_service import JOB_STATUS_FAILED, JOB_STATUS_PENDING, JOB_STATUS_SUCCEEDED, JobService
    import admin.services.job_service  # noqa: F401
    js_mod = sys.modules["admin.services.job_service"]

    with tempfile.TemporaryDirectory(prefix="graphinsight-delegation-worker-") as tmpdir:
        tmp = Path(tmpdir)
        db_path = tmp / "worker.sqlite3"
        env_file = tmp / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

        engine = create_engine(db_url, connect_args={"check_same_thread": False})
        if engine.dialect.name != "sqlite":
            raise AssertionError(f"unexpected dialect: {engine.dialect.name}")
        Base.metadata.create_all(bind=engine)
        SessionMaker = sessionmaker(autocommit=False, autoflush=False, bind=engine)

        with SessionMaker() as db:
            db.add(AdminUser(id=7, username="alice", password_hash="x", email="alice@example.invalid", is_active=True, auth_version=3))
            db.commit()

        sample_file = tmp / "doc1.txt"
        sample_file.write_text("hello graph", encoding="utf-8")

        env_patch = {}
        env_patch["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        env_patch.update({
            "ADMIN_DATABASE_URL": db_url,
            "INTERNAL_AUTH_ENFORCE": "true",
            "ADMIN_SECRET_KEY": TEST_ADMIN_SECRET,
            "INTERNAL_SERVICE_SECRET": TEST_INTERNAL_SECRET,
            "INTERNAL_AUTH_REQUIRE_LIVE_VERIFY": "true",
            "SYSTEM_GOVERNANCE_ENABLED": "true",
        })
        with patch.dict(os.environ, env_patch, clear=False),              patch.object(js_mod, "SessionLocal", SessionMaker),              patch.object(js_mod, "write_back_job_failure", lambda *_a, **_kw: {"doc_ids": [], "status": "failed"}):

            svc = JobService()

            # 1. Missing requested_by on user job MUST fail closed (never fallback to system)
            with SessionMaker() as db:
                j1 = AdminJob(
                    job_type="build_graph",
                    status=JOB_STATUS_PENDING,
                    kb_id="kb-1",
                    tenant_id="t1",
                    project_id="p1",
                    payload='{"kb_id":"kb-1","tenant_id":"t1","project_id":"p1","doc_ids":["doc-1"]}',
                    requested_by=None,
                    requested_auth_version=None,
                    execution_plane="user",
                    max_retries=3,
                )
                db.add(j1)
                db.commit()
                db.refresh(j1)
                j1_id = j1.id
            svc.run_job(j1_id)
            with SessionMaker() as db:
                row1 = db.query(AdminJob).filter(AdminJob.id == j1_id).first()
                _assert(row1 is not None and row1.status == JOB_STATUS_FAILED and (row1.retry_count or 0) == 0, f"expected failed with 0 retries, got {row1}")

            # 2. build_graph on system plane -> INVALID_EXECUTION_PLANE
            with SessionMaker() as db:
                j2 = AdminJob(
                    job_type="build_graph",
                    status=JOB_STATUS_PENDING,
                    kb_id="kb-1",
                    tenant_id="t1",
                    project_id="p1",
                    payload='{"kb_id":"kb-1","tenant_id":"t1","project_id":"p1","doc_ids":["doc-1"]}',
                    requested_by=7,
                    requested_auth_version=None,
                    execution_plane="system",
                    max_retries=3,
                )
                db.add(j2)
                db.commit()
                db.refresh(j2)
                j2_id = j2.id
            svc.run_job(j2_id)
            with SessionMaker() as db:
                row2 = db.query(AdminJob).filter(AdminJob.id == j2_id).first()
                _assert(row2 is not None and row2.status == JOB_STATUS_FAILED and "INVALID_EXECUTION_PLANE" in (row2.result or ""), f"expected INVALID_EXECUTION_PLANE, got {row2.result if row2 else None}")

            # 3. Mid-flight revocation at pre_file_delete halts BEFORE unlink/clear_document_graph (OV5-07)
            with SessionMaker() as db:
                j3 = AdminJob(
                    job_type="clear_kb",
                    status=JOB_STATUS_PENDING,
                    kb_id="kb-1",
                    tenant_id="t1",
                    project_id="p1",
                    payload='{"kb_id":"kb-1","tenant_id":"t1","project_id":"p1","purge_graph":true}',
                    requested_by=7,
                    requested_auth_version=3,
                    execution_plane="user",
                    max_retries=3,
                )
                db.add(j3)
                db.commit()
                db.refresh(j3)
                j3_id = j3.id

            checkpoints_seen: list[str] = []
            def _revoke_on_file_delete(req: dict) -> dict:
                cp = str(req.get("checkpoint") or "")
                checkpoints_seen.append(cp)
                if cp == "pre_file_delete":
                    return {"valid": False, "error_code": "TOKEN_REVOKED", "reason": "revoked mid-flight"}
                return {"valid": True, "error_code": "", "reason": "ok"}

            fake_doc = SimpleNamespace(doc_id="doc-1")
            with override_delegation_verifier_for_test(_revoke_on_file_delete),                  patch("services.document_registry.get_knowledge_base", return_value=SimpleNamespace(id="kb-1")),                  patch("services.document_registry.resolve_kb_storage_root", return_value=tmp),                  patch("services.document_registry.list_kb_documents", return_value=[fake_doc]),                  patch("services.document_registry.resolve_document_file_path", return_value=sample_file),                  patch("services.job_runtime.DocumentGraphService") as mock_dgs:
                svc.run_job(j3_id)
                _assert(mock_dgs.call_count == 0, "clear_document_graph must not execute when pre_file_delete revokes")
            _assert(sample_file.exists(), "sample file must NOT be unlinked when pre_file_delete revokes")
            _assert(checkpoints_seen == ["job_claim", "pre_file_delete"], f"unexpected checkpoints: {checkpoints_seen}")
            with SessionMaker() as db:
                row3 = db.query(AdminJob).filter(AdminJob.id == j3_id).first()
                _assert(row3 is not None and row3.status == JOB_STATUS_FAILED and row3.requested_by == 7 and (row3.retry_count or 0) == 0, f"expected non-retriable failed with requested_by preserved, got {row3}")
                _assert("AUTHORIZATION_REVOKED" in (row3.result or ""), f"expected AUTHORIZATION_REVOKED in result: {row3.result}")

            # 4. System-plane clear_kb with SYSTEM_GOVERNANCE_ENABLED=false halts BEFORE unlink (OV5-08)
            with SessionMaker() as db:
                j4 = AdminJob(
                    job_type="clear_kb",
                    status=JOB_STATUS_PENDING,
                    kb_id="kb-1",
                    tenant_id="t1",
                    project_id="p1",
                    payload='{"kb_id":"kb-1","tenant_id":"t1","project_id":"p1","purge_graph":true}',
                    requested_by=7,
                    requested_auth_version=None,
                    execution_plane="system",
                    max_retries=1,
                )
                db.add(j4)
                db.commit()
                db.refresh(j4)
                j4_id = j4.id
            with patch.dict(os.environ, {"SYSTEM_GOVERNANCE_ENABLED": "false"}, clear=False):
                svc.run_job(j4_id)
            _assert(sample_file.exists(), "system governance kill-switch must prevent file unlink")
            with SessionMaker() as db:
                row4 = db.query(AdminJob).filter(AdminJob.id == j4_id).first()
                _assert(row4 is not None and row4.status == JOB_STATUS_FAILED and "SYSTEM_GOVERNANCE_REVOKED" in (row4.result or ""), f"expected SYSTEM_GOVERNANCE_REVOKED, got {row4.result if row4 else None}")

            # 5. Re-run authorized system-plane clear_kb reaches job_pre_write & succeeds
            with SessionMaker() as db:
                j5 = AdminJob(
                    job_type="reindex",
                    status=JOB_STATUS_PENDING,
                    payload="{}",
                    requested_by=7,
                    requested_auth_version=None,
                    execution_plane="system",
                    max_retries=1,
                )
                db.add(j5)
                db.commit()
                db.refresh(j5)
                j5_id = j5.id
            seen_sys: list[dict] = []
            def _allow_sys(req: dict) -> dict:
                seen_sys.append(req)
                return {"valid": True, "error_code": "", "reason": "ok"}
            class _DummySession:
                def __enter__(self): return self
                def __exit__(self, *a): return False
                def run(self, *_a, **_kw): return []
            fake_neo4j = SimpleNamespace(ensure_connected=lambda: None, session=lambda: _DummySession())
            with override_delegation_verifier_for_test(_allow_sys),                  patch("services.neo4j_service.get_neo4j_service", return_value=fake_neo4j):
                svc.run_job(j5_id)
            with SessionMaker() as db:
                row5 = db.query(AdminJob).filter(AdminJob.id == j5_id).first()
                _assert(row5 is not None and row5.status == JOB_STATUS_SUCCEEDED, f"expected system reindex succeeded, got {row5.status if row5 else None}")
            _assert([r["checkpoint"] for r in seen_sys] == ["job_claim", "pre_index_ddl", "job_pre_write"], f"unexpected sys checkpoints: {seen_sys}")
            _assert(all(r.get("actor_origin_uid") == 7 and r.get("plane") == "system" for r in seen_sys), f"expected actor_origin_uid attribution: {seen_sys}")

            # 6. build_graph pre_extract revocation halts BEFORE Neo4j/Milvus writes
            with SessionMaker() as db:
                j6 = AdminJob(
                    job_type="build_graph",
                    status=JOB_STATUS_PENDING,
                    kb_id="kb-1",
                    tenant_id="t1",
                    project_id="p1",
                    payload='{"kb_id":"kb-1","tenant_id":"t1","project_id":"p1","doc_ids":["doc-1"]}',
                    requested_by=7,
                    requested_auth_version=3,
                    execution_plane="user",
                    max_retries=2,
                )
                db.add(j6)
                db.commit()
                db.refresh(j6)
                j6_id = j6.id
            bg_file = tmp / "bg_doc.txt"
            bg_file.write_text("entity alpha beta", encoding="utf-8")
            with override_delegation_verifier_for_test(lambda req: {"valid": req.get("checkpoint") != "pre_extract", "error_code": "TOKEN_REVOKED"}), \
                 patch("services.document_registry.get_knowledge_base", return_value=SimpleNamespace(id="kb-1", status="active", tenant_id="t1", project_id="p1")), \
                 patch("services.document_registry.get_documents", return_value={"doc-1": SimpleNamespace(doc_id="doc-1", kb_id="kb-1", tenant_id="t1", project_id="p1", name="bg_doc.txt")}), \
                 patch("services.document_registry.document_scope", return_value={"kb_id": "kb-1", "tenant_id": "t1", "project_id": "p1"}), \
                 patch("services.document_registry.resolve_document_file_path", return_value=bg_file), \
                 patch("services.document_graph_service.DocumentGraphService._neo4j", return_value=SimpleNamespace(ensure_connected=lambda: None, session=lambda: _DummySession())), \
                 patch("services.document_graph_service.DocumentGraphService._ensure_schema", lambda *_a: None), \
                 patch("services.retrieval_orchestrator.retrieval_orchestrator.index_chunks") as mock_idx:
                svc.run_job(j6_id)
                _assert(mock_idx.call_count == 0, "index_chunks must not run on pre_extract revocation")
            with SessionMaker() as db:
                row6 = db.query(AdminJob).filter(AdminJob.id == j6_id).first()
                _assert(row6 is not None and row6.status == JOB_STATUS_FAILED and (row6.retry_count or 0) == 0, f"expected failed build_graph, got {row6}")

            # 7. reindex_chunks pre_projection_write revocation halts BEFORE Neo4j/Milvus projection writes
            with SessionMaker() as db:
                j7 = AdminJob(
                    job_type="reindex_chunks",
                    status=JOB_STATUS_PENDING,
                    kb_id="kb-1",
                    tenant_id="t1",
                    project_id="p1",
                    payload='{"kb_id":"kb-1","tenant_id":"t1","project_id":"p1","targets":[{"chunk_id":"c1","target_revision":1}]}',
                    requested_by=7,
                    requested_auth_version=3,
                    execution_plane="user",
                    max_retries=2,
                )
                db.add(j7)
                db.commit()
                db.refresh(j7)
                j7_id = j7.id
            fake_rows = {"c1": {"chunk_id": "c1", "doc_id": "doc-1", "tenant_id": "t1", "project_id": "p1", "content": "text", "content_revision": 1, "graph_status": "pending", "vector_status": "pending", "graph_content_revision": None, "vector_content_revision": None}}
            with override_delegation_verifier_for_test(lambda req: {"valid": req.get("checkpoint") != "pre_projection_write", "error_code": "KB_ACCESS_DENIED"}), \
                 patch("services.chunk_projection_reindex._require_registry_scope_matches", lambda *_a: None), \
                 patch("services.chunk_projection_reindex.get_projection_capabilities", return_value={"graph": True, "vector": True}), \
                 patch("services.chunk_projection_reindex._load_current_rows", return_value=fake_rows), \
                 patch("services.chunk_projection_reindex._write_neo4j_projection") as mock_neo_proj, \
                 patch("services.chunk_projection_reindex._write_milvus_projection") as mock_mil_proj:
                svc.run_job(j7_id)
                _assert(mock_neo_proj.call_count == 0 and mock_mil_proj.call_count == 0, "projections must not run when pre_projection_write revokes")
            with SessionMaker() as db:
                row7 = db.query(AdminJob).filter(AdminJob.id == j7_id).first()
                _assert(row7 is not None and row7.status == JOB_STATUS_FAILED and (row7.retry_count or 0) == 0, f"expected failed reindex_chunks, got {row7}")


def main() -> int:
    _check_secret_and_decoder_rules()
    _check_all_7_routes_and_pre_llm()
    _check_worker_checkpoints_and_planes()
    print("INTERNAL_DELEGATION_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
