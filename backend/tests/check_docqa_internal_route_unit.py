#!/usr/bin/env python3
"""Unit-style checks for internal DocQA routes under signed delegation auth."""
from __future__ import annotations

import os
import sys
import time
import uuid
from pathlib import Path
from unittest.mock import patch

from fastapi.testclient import TestClient


BACKEND_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(BACKEND_ROOT))
from _offline_services import install_offline_doubles  # noqa: E402

install_offline_doubles()

from api.internal_delegation import (  # noqa: E402
    INTERNAL_TOKEN_HEADER,
    TRACE_HEADER,
    compute_scope_hash,
    override_delegation_verifier_for_test,
    sign_internal_jwt,
)
from main import app  # noqa: E402


TEST_ADMIN_SECRET = "test-admin-secret-key-040-03-do-not-reuse"
TEST_INTERNAL_SECRET = "test-internal-service-secret-040-03-distinct-key"


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _sign_user_token(
    *,
    route: str,
    method: str,
    perm: str,
    trace_id: str,
    tenant_id: str = "",
    project_id: str = "",
    kb_ids: tuple[str, ...] = (),
    secret: str = TEST_INTERNAL_SECRET,
) -> str:
    now = int(time.time())
    clean_kbs = sorted({k.strip().lower() for k in kb_ids if k.strip()})
    return sign_internal_jwt(
        {
            "iss": "graphinsight-go",
            "aud": "graphinsight-python",
            "tok_type": "internal_delegation",
            "plane": "user",
            "sub": "alice@example.invalid",
            "uid": 7,
            "av": 3,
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
            "jti": uuid.uuid4().hex,
            "iat": now,
            "nbf": now,
            "exp": now + 30,
        },
        secret,
    )


def _sign_system_token(*, route: str, method: str, perm: str, trace_id: str) -> str:
    now = int(time.time())
    return sign_internal_jwt(
        {
            "iss": "graphinsight-go",
            "aud": "graphinsight-python",
            "tok_type": "internal_service",
            "plane": "system",
            "sub": "system:go-control-plane",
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
        },
        TEST_INTERNAL_SECRET,
    )


def main() -> int:
    env_patch = {
        "INTERNAL_AUTH_ENFORCE": "true",
        "ADMIN_SECRET_KEY": TEST_ADMIN_SECRET,
        "INTERNAL_SERVICE_SECRET": TEST_INTERNAL_SECRET,
        "INTERNAL_AUTH_REQUIRE_LIVE_VERIFY": "true",
        "SYSTEM_GOVERNANCE_ENABLED": "true",
    }
    client = TestClient(app)

    with patch.dict(os.environ, env_patch, clear=False):
        denied = client.get("/api/internal/docqa/health?probe_llm=false")
        _assert(denied.status_code == 401, f"expected 401 without internal token, got {denied.status_code}")

        static_only = client.get(
            "/api/internal/docqa/health?probe_llm=false",
            headers={"X-Go-Orchestrator": "graphinsight-go", "X-Trace-Id": "trace-static-only"},
        )
        _assert(static_only.status_code == 401, f"expected 401 for static X-Go-Orchestrator alone, got {static_only.status_code}")

        proxy_only = client.get(
            "/api/internal/docqa/health?probe_llm=false",
            headers={"X-Go-Proxy": "graphinsight-go", "X-Trace-Id": "trace-proxy-only"},
        )
        _assert(proxy_only.status_code == 401, f"expected 401 for static X-Go-Proxy alone, got {proxy_only.status_code}")

        human_jwt = sign_internal_jwt(
            {"sub": "alice@example.invalid", "uid": 7, "av": 3, "exp": int(time.time()) + 60},
            TEST_ADMIN_SECRET,
        )
        human_rejected = client.get(
            "/api/internal/docqa/health?probe_llm=false",
            headers={INTERNAL_TOKEN_HEADER: human_jwt, TRACE_HEADER: "trace-human-jwt"},
        )
        _assert(human_rejected.status_code == 401, f"expected 401 for human JWT in X-Go-Internal-Token, got {human_rejected.status_code}")

        user_tok = _sign_user_token(
            route="/api/internal/docqa/health",
            method="GET",
            perm="monitor:read",
            trace_id="trace-internal-docqa",
        )
        allowed = client.get(
            "/api/internal/docqa/health?probe_llm=false",
            headers={INTERNAL_TOKEN_HEADER: user_tok, TRACE_HEADER: "trace-internal-docqa"},
        )
        _assert(allowed.status_code == 200, f"expected 200 with signed user token, got {allowed.status_code}: {allowed.text}")
        body = allowed.json()
        _assert(body.get("trace_id") == "trace-internal-docqa", f"expected trace_id echoed, got {body}")
        data = body.get("data") or {}
        _assert("status" in data, f"expected status in data, got {data}")

        sys_tok = _sign_system_token(
            route="/api/internal/docqa/health",
            method="GET",
            perm="system:docqa:health",
            trace_id="trace-system-health",
        )
        sys_allowed = client.get(
            "/api/internal/docqa/health?probe_llm=false",
            headers={INTERNAL_TOKEN_HEADER: sys_tok, TRACE_HEADER: "trace-system-health"},
        )
        _assert(sys_allowed.status_code == 200, f"expected 200 for signed system health probe, got {sys_allowed.status_code}")

        diag_denied = client.post(
            "/api/internal/docqa/retrieval-diagnostics",
            json={"question": "hybrid search"},
            headers={"X-Go-Proxy": "graphinsight-go", "X-Trace-Id": "trace-diag-static"},
        )
        _assert(diag_denied.status_code == 401, f"expected 401 for unsigned diagnostics, got {diag_denied.status_code}")

        diag_tok = _sign_user_token(
            route="/api/internal/docqa/retrieval-diagnostics",
            method="POST",
            perm="qa:ask",
            trace_id="trace-diag-ok",
            kb_ids=("kb-1",),
        )
        with patch(
            "api.routes.doc_qa_internal.retrieval_orchestrator.diagnose",
            return_value={"query": "hybrid search", "runs": {"keyword": {"items": []}}},
        ) as diagnose:
            diag_allowed = client.post(
                "/api/internal/docqa/retrieval-diagnostics",
                json={"question": "hybrid search", "top_k": 3, "modes": ["keyword"], "kb_ids": ["kb-1"]},
                headers={INTERNAL_TOKEN_HEADER: diag_tok, TRACE_HEADER: "trace-diag-ok"},
            )
        _assert(diag_allowed.status_code == 200, f"expected 200 for signed diagnostics, got {diag_allowed.status_code}: {diag_allowed.text}")
        diagnose.assert_called_once()
        diag_body = diag_allowed.json()
        _assert((diag_body.get("data") or {}).get("query") == "hybrid search", f"unexpected diagnostics body: {diag_body}")

        # Verify probe_llm=true executes live pre_llm check before touching LLM client
        probe_tok = _sign_user_token(
            route="/api/internal/docqa/health",
            method="GET",
            perm="monitor:read",
            trace_id="trace-probe-revoked",
        )
        with override_delegation_verifier_for_test(lambda _req: {"valid": False, "error_code": "TOKEN_REVOKED", "reason": "revoked"}):
            with patch("services.doc_qa_service.doc_qa_service._request_llm_json") as mock_llm:
                with patch.object(sys.modules["services.doc_qa_service"].doc_qa_service, "_client", object()):
                    probe_revoked = client.get(
                        "/api/internal/docqa/health?probe_llm=true",
                        headers={INTERNAL_TOKEN_HEADER: probe_tok, TRACE_HEADER: "trace-probe-revoked"},
                    )
                _assert(probe_revoked.status_code == 401, f"expected 401 on revoked probe_llm=true, got {probe_revoked.status_code}")
                _assert(mock_llm.call_count == 0, f"expected 0 LLM probe calls on revocation, got {mock_llm.call_count}")

    print("DOCQA_INTERNAL_ROUTE_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
