#!/usr/bin/env python3
"""Unit-style checks for internal NL2Cypher capability route under signed delegation."""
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


def _sign_nl2cypher_token(*, trace_id: str, kb_ids: tuple[str, ...] = ("kb-1",), perm: str = "nl2cypher:use") -> str:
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
            "route": "/api/internal/nl2cypher",
            "method": "POST",
            "scope": {"tenant_id": "", "project_id": "", "kb_ids": clean_kbs},
            "scope_hash": compute_scope_hash("", "", clean_kbs),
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
    }
    client = TestClient(app)

    with patch.dict(os.environ, env_patch, clear=False):
        denied = client.post("/api/internal/nl2cypher", json={"natural_language": "MATCH"})
        _assert(denied.status_code == 401, f"expected 401 without token, got {denied.status_code}")

        static_only = client.post(
            "/api/internal/nl2cypher",
            headers={"X-Go-Orchestrator": "graphinsight-go", "X-Trace-Id": "trace-nl-static"},
            json={"natural_language": "查找所有文档", "kb_ids": ["kb-1"]},
        )
        _assert(static_only.status_code == 401, f"expected 401 for static header alone, got {static_only.status_code}")

        tok_missing_trace = _sign_nl2cypher_token(trace_id="trace-nl-missing-hdr")
        missing_trace = client.post(
            "/api/internal/nl2cypher",
            headers={INTERNAL_TOKEN_HEADER: tok_missing_trace},
            json={"natural_language": "查找所有文档", "kb_ids": ["kb-1"]},
        )
        _assert(missing_trace.status_code == 401, f"expected 401 without matching X-Trace-Id, got {missing_trace.status_code}")

        tok_blank = _sign_nl2cypher_token(trace_id="trace-internal-nl2cypher-blank")
        blank = client.post(
            "/api/internal/nl2cypher",
            headers={INTERNAL_TOKEN_HEADER: tok_blank, TRACE_HEADER: "trace-internal-nl2cypher-blank"},
            json={"natural_language": "   ", "kb_ids": ["kb-1"]},
        )
        _assert(blank.status_code == 400, f"expected 400 for blank natural language, got {blank.status_code}")

        tok_scope_mismatch = _sign_nl2cypher_token(trace_id="trace-nl-scope-mismatch", kb_ids=("kb-1",))
        scope_mismatch = client.post(
            "/api/internal/nl2cypher",
            headers={INTERNAL_TOKEN_HEADER: tok_scope_mismatch, TRACE_HEADER: "trace-nl-scope-mismatch"},
            json={"natural_language": "查找所有文档", "kb_ids": ["kb-2"]},
        )
        _assert(scope_mismatch.status_code == 403, f"expected 403 KB_CROSS_SCOPE on kb mismatch, got {scope_mismatch.status_code}")

        tok_allowed = _sign_nl2cypher_token(trace_id="trace-internal-nl2cypher")
        with override_delegation_verifier_for_test(lambda _req: {"valid": True, "error_code": "", "reason": "ok"}):
            allowed = client.post(
                "/api/internal/nl2cypher",
                headers={INTERNAL_TOKEN_HEADER: tok_allowed, TRACE_HEADER: "trace-internal-nl2cypher"},
                json={"natural_language": "查找所有文档", "kb_ids": ["kb-1"]},
            )
        _assert(allowed.status_code in {200, 500, 503}, f"unexpected status with signed token: {allowed.status_code}: {allowed.text}")

    print("NL2CYPHER_INTERNAL_ROUTE_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
