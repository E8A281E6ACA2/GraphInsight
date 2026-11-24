#!/usr/bin/env python3
"""Stage 17 unit suite: MCP SSRF link-local hard block, safe degradation, AEAD, HMAC approval & ReAct gate."""
from __future__ import annotations

import base64
import hashlib
import json
import os
import socket
import sys
import tempfile
import time
from pathlib import Path

import httpx
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker


BACKEND_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(BACKEND_ROOT))

from admin.migrate_mcp_registry import _run as migrate_mcp_registry  # noqa: E402
from services.agent_react_engine import (  # noqa: E402
    AgentDecision,
    AgentExecuteRequest,
    ReActAgentEngine,
)
from services.mcp_client_service import (  # noqa: E402
    MCPApprovalError,
    MCPClientService,
    MCPSSRFError,
    compute_mcp_args_sha256,
    decrypt_mcp_auth_headers,
    issue_mcp_approval_token,
    mask_auth_headers,
    validate_mcp_endpoint_url,
    verify_mcp_approval_token,
)


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _check_zero_admin_imports() -> None:
    for rel in ("api/routes/mcp_internal.py", "services/mcp_client_service.py"):
        src = (BACKEND_ROOT / rel).read_text(encoding="utf-8")
        _assert("admin." not in src and "from admin" not in src and "import admin" not in src, f"forbidden admin import in {rel}")


def _check_ssrf_and_stdio_and_degradation() -> None:
    def _resolver(host, *_args, **_kwargs):
        mapping = {
            "imds.test": "169.254.169.254",
            "imds6.test": "fd00:ec2::254",
            "link6.test": "fe80::1",
            "mapped.test": "::ffff:169.254.169.254",
            "internal.corp": "10.10.1.5",
            "public.mcp.example": "93.184.216.34",
        }
        ip = mapping[host]
        fam = socket.AF_INET6 if ":" in ip else socket.AF_INET
        return [(fam, socket.SOCK_STREAM, 6, "", (ip, 443, 0, 0) if fam == socket.AF_INET6 else (ip, 443))]

    # ADV-17A-06: Link-local / IMDS MUST remain blocked even when allow_private_hosts=True
    for host in ("imds.test", "imds6.test", "link6.test", "mapped.test"):
        blocked = False
        try:
            validate_mcp_endpoint_url(f"https://{host}/mcp", allow_private_hosts=True, resolver=_resolver)
        except MCPSSRFError:
            blocked = True
        _assert(blocked, f"expected unconditional SSRF block on {host} even with allow_private_hosts=True")

    # Private host blocked by default, allowed when allow_private_hosts=True
    blocked_priv = False
    try:
        validate_mcp_endpoint_url("https://internal.corp/mcp", allow_private_hosts=False, resolver=_resolver)
    except MCPSSRFError:
        blocked_priv = True
    _assert(blocked_priv, "private IP should be blocked when allow_private_hosts=False")
    _assert(
        validate_mcp_endpoint_url("https://internal.corp/mcp", allow_private_hosts=True, resolver=_resolver)
        == "https://internal.corp/mcp",
        "non-link-local private IP should be allowed when allow_private_hosts=True",
    )

    # stdio blocked unless MCP_ALLOW_STDIO=true
    svc = MCPClientService()
    os.environ.pop("MCP_ALLOW_STDIO", None)
    stdio_res = svc.discover_tools(server_uid="s1", transport="stdio", endpoint_url="")
    _assert(not stdio_res.ok and stdio_res.error_code == "STDIO_TRANSPORT_DISABLED", stdio_res)

    # Credential masking & non-leakage on timeout / malformed / oversized JSON-RPC
    masked = mask_auth_headers({"Authorization": "Bearer mcp-secret-token-9988"})
    _assert("mcp-secret-token-9988" not in json.dumps(masked) and "****" in masked["Authorization"], masked)

    class _TimeoutHTTP:
        def post(self, *args, **kwargs):
            raise httpx.ReadTimeout("timeout with Bearer mcp-secret-token-9988")

    t_res = svc.invoke_tool(
        server_uid="s1",
        transport="streamable_http",
        endpoint_url="https://93.184.216.34/mcp",
        tool_name="ping",
        auth_headers={"Authorization": "Bearer mcp-secret-token-9988"},
        http_client=_TimeoutHTTP(),
    )
    _assert(not t_res.ok and t_res.error_code == "MCP_TIMEOUT", t_res)
    _assert("mcp-secret-token-9988" not in t_res.error_message, t_res.error_message)

    class _OversizedResp:
        headers = {"content-length": str(2 * 1024 * 1024)}
        content = b"{}"
        def raise_for_status(self):
            return None

    class _OversizedHTTP:
        def post(self, *args, **kwargs):
            return _OversizedResp()

    o_res = svc.discover_tools(
        server_uid="s1",
        transport="streamable_http",
        endpoint_url="https://93.184.216.34/mcp",
        http_client=_OversizedHTTP(),
    )
    _assert(not o_res.ok and "exceeds" in o_res.error_message, o_res)

    class _BadRPCResp:
        headers = {}
        content = b'{"jsonrpc":"2.0","id":1}'
        def raise_for_status(self):
            return None

    class _BadRPCHTTP:
        def post(self, *args, **kwargs):
            return _BadRPCResp()

    m_res = svc.invoke_tool(
        server_uid="s1",
        transport="streamable_http",
        endpoint_url="https://93.184.216.34/mcp",
        tool_name="ping",
        http_client=_BadRPCHTTP(),
    )
    _assert(not m_res.ok and m_res.error_code == "MCP_MALFORMED_RESPONSE", m_res)


def _check_aead_and_hmac_and_react_approval_gate() -> None:
    secret = "stage17-shared-admin-secret-32b"
    key = hashlib.sha256(("graphinsight:model-registry:aead:v1:" + secret).encode("utf-8")).digest()
    nonce = b"123456789012"
    plain_json = json.dumps({"Authorization": "Bearer header-secret-55"}).encode("utf-8")
    ct = AESGCM(key).encrypt(nonce, plain_json, None)
    enc_val = "enc:v1:" + base64.urlsafe_b64encode(nonce + ct).rstrip(b"=").decode("ascii")
    decrypted = decrypt_mcp_auth_headers(secret, enc_val)
    _assert(decrypted == {"Authorization": "Bearer header-secret-55"}, decrypted)

    # Single-use HMAC approval verification
    args = {"doc_id": "d-1", "force": True}
    digest = compute_mcp_args_sha256(args)
    tok = issue_mcp_approval_token(
        secret,
        principal_id=42,
        server_uid="srv-docs",
        tool_name="write_note",
        arguments=args,
        ttl_seconds=60,
    )
    wrong_args = False
    try:
        verify_mcp_approval_token(
            secret,
            tok,
            principal_id=42,
            server_uid="srv-docs",
            tool_name="write_note",
            arguments={"doc_id": "d-2"},
            consume=False,
        )
    except MCPApprovalError:
        wrong_args = True
    _assert(wrong_args, "HMAC approval token must reject tampered arguments")

    # SQLite dialect-gated DB test for ReAct + MCP permission gate (ADV-17A-01 & ADV-17A-03)
    with tempfile.TemporaryDirectory(prefix="stage17-unit-") as tmpdir:
        db_path = Path(tmpdir) / "stage17.sqlite3"
        env_file = Path(tmpdir) / "backend.env"
        db_url = f"sqlite:///{db_path}"
        env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")
        os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        os.environ["ADMIN_DATABASE_URL"] = db_url

        engine = create_engine(db_url, future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        migrate_mcp_registry(engine, "migrate")

        with engine.begin() as conn:
            conn.execute(text("CREATE TABLE admin_users (id INTEGER PRIMARY KEY, is_active BOOLEAN, auth_version INTEGER)"))
            conn.execute(text("INSERT INTO admin_users VALUES (42, 1, 1)"))
            conn.execute(
                text(
                    "INSERT INTO mcp_servers (server_uid, name, transport, endpoint_url, auth_headers_encrypted, has_auth_headers, is_enabled) "
                    "VALUES ('srv-docs', 'Docs MCP', 'streamable_http', 'https://93.184.216.34/mcp', :enc, 1, 1)"
                ),
                {"enc": enc_val},
            )
            srv_id = conn.execute(text("SELECT id FROM mcp_servers WHERE server_uid = 'srv-docs'")).scalar()
            conn.execute(
                text(
                    "INSERT INTO mcp_tools (tool_uid, server_id, server_uid, tool_name, permission_mode, is_enabled) "
                    "VALUES ('tool-w', :sid, 'srv-docs', 'write_note', 'confirm_before_write', 1)"
                ),
                {"sid": srv_id},
            )
            conn.execute(
                text(
                    "INSERT INTO mcp_tools (tool_uid, server_id, server_uid, tool_name, permission_mode, is_enabled) "
                    "VALUES ('tool-r', :sid, 'srv-docs', 'read_note', 'read_only', 1)"
                ),
                {"sid": srv_id},
            )

        SessionLocal = sessionmaker(bind=engine, future=True)
        invoked_calls = []

        def fake_invoker(**kwargs):
            invoked_calls.append(kwargs)
            return {"ok": True, "server_uid": kwargs["server_uid"], "tool_name": kwargs["tool_name"], "output": {"written": True}}

        with SessionLocal() as db:
            # 1) Unapproved confirm_before_write MUST NOT call remote tool -> awaiting_approval + approval_required trace frame
            eng = ReActAgentEngine(
                planner=lambda ctx: AgentDecision(
                    thought="Write note via MCP",
                    action="mcp:srv-docs:write_note",
                    action_input=args,
                ),
                mcp_invoker=fake_invoker,
            )
            res_pause = eng.execute(
                AgentExecuteRequest(
                    question="Write note",
                    kb_ids=["kb-1"],
                    enabled_tools=["mcp:srv-docs:write_note"],
                    principal_id=42,
                    approval_secret=secret,
                    max_iterations=3,
                ),
                db=db,
            )
            _assert(res_pause.status == "awaiting_approval", res_pause)
            _assert(len(invoked_calls) == 0, f"remote MCP tool must NOT execute unapproved: {invoked_calls}")
            _assert(res_pause.pending_approval is not None and res_pause.pending_approval["args_sha256"] == digest, res_pause.pending_approval)
            _assert(any(f["kind"] == "approval_required" for f in res_pause.trace), res_pause.trace)

            # 2) Valid single-use HMAC approval token -> executes remote MCP tool cleanly, and replay fails
            step_i = {"n": 0}

            def planner_approved(ctx):
                step_i["n"] += 1
                if step_i["n"] == 1:
                    return AgentDecision(thought="Approved write", action="mcp:srv-docs:write_note", action_input=args)
                return AgentDecision(thought="Done", final_answer="MCP write succeeded.")

            eng_ok = ReActAgentEngine(planner=planner_approved, mcp_invoker=fake_invoker)
            res_ok = eng_ok.execute(
                AgentExecuteRequest(
                    question="Write note",
                    kb_ids=["kb-1"],
                    enabled_tools=["mcp:srv-docs:write_note"],
                    principal_id=42,
                    approval_secret=secret,
                    mcp_approval_tokens={"mcp:srv-docs:write_note": tok},
                    max_iterations=4,
                ),
                db=db,
            )
            _assert(res_ok.status == "completed" and len(invoked_calls) == 1, (res_ok, invoked_calls))
            _assert(invoked_calls[0]["auth_headers"] == {"Authorization": "Bearer header-secret-55"}, invoked_calls[0])

            # Single-use replay check: same token rejected if reused
            step_i["n"] = 0
            res_replay = eng_ok.execute(
                AgentExecuteRequest(
                    question="Replay write",
                    kb_ids=["kb-1"],
                    enabled_tools=["mcp:srv-docs:write_note"],
                    principal_id=42,
                    approval_secret=secret,
                    mcp_approval_tokens={"mcp:srv-docs:write_note": tok},
                    max_iterations=4,
                ),
                db=db,
            )
            _assert(res_replay.status == "awaiting_approval" and len(invoked_calls) == 1, "replayed token must not invoke remote tool")

            # 3) read_only mode invokes without approval token
            step_r = {"n": 0}

            def planner_ro(ctx):
                step_r["n"] += 1
                if step_r["n"] == 1:
                    return AgentDecision(thought="Read note", action="mcp:srv-docs:read_note", action_input={"id": "1"})
                return AgentDecision(thought="Done", final_answer="Read complete.")

            eng_ro = ReActAgentEngine(planner=planner_ro, mcp_invoker=fake_invoker)
            res_ro = eng_ro.execute(
                AgentExecuteRequest(
                    question="Read note",
                    kb_ids=["kb-1"],
                    enabled_tools=["mcp:srv-docs:read_note"],
                    principal_id=42,
                    approval_secret=secret,
                    max_iterations=4,
                ),
                db=db,
            )
            _assert(res_ro.status == "completed" and len(invoked_calls) == 2, (res_ro, invoked_calls))
        engine.dispose()


def main() -> int:
    _check_zero_admin_imports()
    _check_ssrf_and_stdio_and_degradation()
    _check_aead_and_hmac_and_react_approval_gate()
    print("STAGE17_MCP_GOVERNANCE_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
