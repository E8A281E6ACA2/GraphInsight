"""Internal capability routes for MCP discovery and governed invocation (GI-WO-120.02)."""
from __future__ import annotations

import os
from typing import Any, Dict, List, Optional

from fastapi import APIRouter, Depends, HTTPException, Request
from pydantic import BaseModel, Field
from sqlalchemy import text
from sqlalchemy.orm import Session

from api.internal_access import (
    operator_id_from_headers,
    require_go_capability_request,
    require_go_control_plane_request,
    resolve_request_scope,
    verify_delegation_scope_binding,
)
from api.internal_delegation import (
    DelegationVerificationError,
    compute_scope_hash,
    delegation_error_response,
)
from config import get_settings
from core import success_response
from services.mcp_client_service import (
    MCPApprovalError,
    MCPClientService,
    compute_mcp_args_sha256,
    decrypt_mcp_auth_headers,
    verify_mcp_approval_token,
)
from services.runtime_db import get_runtime_db

internal_router = APIRouter()


class MCPDiscoverRequest(BaseModel):
    server_uid: str = Field(..., min_length=1, max_length=64)


class MCPInvokeRequest(BaseModel):
    server_uid: str = Field(..., min_length=1, max_length=64)
    tool_name: str = Field(..., min_length=1, max_length=128)
    arguments: Dict[str, Any] = Field(default_factory=dict)
    approval_token: Optional[str] = Field(default=None, max_length=2048)
    kb_id: Optional[str] = None
    kb_ids: Optional[List[str]] = None


def _admin_secret_key() -> str:
    env_val = str(os.environ.get("ADMIN_SECRET_KEY") or "").strip()
    if env_val:
        return env_val
    settings = get_settings()
    return str(getattr(settings, "admin_secret_key", "") or getattr(settings, "secret_key", "") or "").strip()


@internal_router.post("/internal/mcp/discover", summary="内部 MCP 工具发现入口")
async def internal_mcp_discover(
    payload: MCPDiscoverRequest,
    request: Request,
    db: Session = Depends(get_runtime_db),
):
    denied = require_go_control_plane_request(
        request,
        allowed_planes_perms={"user": "config:write"},
        expected_scope_hash=compute_scope_hash("", "", ()),
    )
    if denied is not None:
        return denied

    row = db.execute(
        text(
            "SELECT transport, endpoint_url, auth_headers_encrypted, timeout_seconds, allow_private_hosts, is_enabled "
            "FROM mcp_servers WHERE server_uid = :suid"
        ),
        {"suid": payload.server_uid.strip()},
    ).fetchone()
    if row is None:
        raise HTTPException(status_code=404, detail="MCP server not found")
    if not bool(row[5]):
        raise HTTPException(status_code=409, detail="MCP server is disabled")

    auth_headers = decrypt_mcp_auth_headers(_admin_secret_key(), str(row[2] or "")) if row[2] else {}
    res = MCPClientService().discover_tools(
        server_uid=payload.server_uid.strip(),
        transport=str(row[0] or ""),
        endpoint_url=str(row[1] or ""),
        auth_headers=auth_headers,
        timeout_seconds=float(row[3] or 15),
        allow_private_hosts=bool(row[4]),
    )
    return success_response(data=res.to_dict(), message="ok")


@internal_router.post("/internal/mcp/invoke", summary="内部 MCP 工具治理执行入口")
async def internal_mcp_invoke(
    payload: MCPInvokeRequest,
    request: Request,
    db: Session = Depends(get_runtime_db),
):
    denied = require_go_capability_request(
        request,
        allowed_planes_perms={"user": "qa:ask"},
    )
    if denied is not None:
        return denied

    scope = resolve_request_scope(request, payload)
    try:
        verify_delegation_scope_binding(request, scope)
    except DelegationVerificationError as exc:
        return delegation_error_response(exc)

    row = db.execute(
        text(
            "SELECT s.transport, s.endpoint_url, s.auth_headers_encrypted, s.timeout_seconds, "
            "s.allow_private_hosts, s.is_enabled, t.permission_mode, t.is_enabled "
            "FROM mcp_tools t JOIN mcp_servers s ON t.server_id = s.id "
            "WHERE s.server_uid = :suid AND t.tool_name = :tname"
        ),
        {"suid": payload.server_uid.strip(), "tname": payload.tool_name.strip()},
    ).fetchone()
    if row is None:
        raise HTTPException(status_code=404, detail="MCP tool not found")
    if not bool(row[5]) or not bool(row[7]):
        raise HTTPException(status_code=403, detail="MCP server or tool is disabled")

    perm_mode = str(row[6] or "read_only").strip().lower()
    operator_id = operator_id_from_headers(request) or 0
    secret = _admin_secret_key()
    args_digest = compute_mcp_args_sha256(payload.arguments)
    if perm_mode == "confirm_before_write":
        token = str(payload.approval_token or "").strip()
        if not token:
            raise HTTPException(
                status_code=403,
                detail={
                    "error_code": "MCP_APPROVAL_REQUIRED",
                    "server_uid": payload.server_uid.strip(),
                    "tool_name": payload.tool_name.strip(),
                    "args_sha256": args_digest,
                },
            )
        try:
            verify_mcp_approval_token(
                secret,
                token,
                principal_id=int(operator_id),
                server_uid=payload.server_uid.strip(),
                tool_name=payload.tool_name.strip(),
                args_sha256=args_digest,
            )
        except MCPApprovalError as exc:
            raise HTTPException(status_code=403, detail={"error_code": "MCP_APPROVAL_INVALID", "message": str(exc)}) from exc

    auth_headers = decrypt_mcp_auth_headers(secret, str(row[2] or "")) if row[2] else {}
    res = MCPClientService().invoke_tool(
        server_uid=payload.server_uid.strip(),
        transport=str(row[0] or ""),
        endpoint_url=str(row[1] or ""),
        tool_name=payload.tool_name.strip(),
        arguments=dict(payload.arguments),
        auth_headers=auth_headers,
        timeout_seconds=float(row[3] or 15),
        allow_private_hosts=bool(row[4]),
    )
    return success_response(data=res.to_dict(), message="ok")
