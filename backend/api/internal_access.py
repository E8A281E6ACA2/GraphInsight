"""Helpers for Python internal entrypoints reached from the Go gateway."""
from __future__ import annotations

import hmac
from typing import Any, Dict, Optional

from fastapi import Request, status

from api.internal_delegation import (
    DelegationVerificationError,
    VerifiedDelegation,
    compute_scope_hash,
    delegation_error_response,
    load_internal_auth_config,
    require_signed_internal_request,
)
from core import error_response


GO_ORCHESTRATOR_HEADER = "X-Go-Orchestrator"
GO_CONTROL_HEADER = "X-Go-Proxy"
GO_HEADER_VALUE = "graphinsight-go"
TRACE_HEADER = "X-Trace-Id"


def is_go_orchestrator_request(request: Request) -> bool:
    return request.headers.get(GO_ORCHESTRATOR_HEADER) == GO_HEADER_VALUE


def is_go_control_plane_request(request: Request) -> bool:
    return request.headers.get(GO_CONTROL_HEADER) == GO_HEADER_VALUE


def require_go_capability_request(
    request: Request,
    *,
    allowed_planes_perms: Optional[Dict[str, str]] = None,
    expected_scope_hash: Optional[str] = None,
    check_system_governance: bool = False,
):
    cfg = load_internal_auth_config()
    if cfg.enforce:
        try:
            require_signed_internal_request(
                request,
                allowed_planes_perms=allowed_planes_perms if allowed_planes_perms is not None else {},
                expected_scope_hash=expected_scope_hash if expected_scope_hash is not None else None,
                check_system_governance=check_system_governance,
            )
        except DelegationVerificationError as exc:
            return delegation_error_response(exc)
        return None

    if not is_go_orchestrator_request(request):
        return error_response(
            message="禁止访问",
            code=status.HTTP_403_FORBIDDEN,
            error_code="FORBIDDEN",
        )
    trace_id = (request.headers.get(TRACE_HEADER) or request.headers.get(TRACE_HEADER.lower()) or "").strip()
    if trace_id:
        return None
    return error_response(
        message="缺少 trace_id",
        code=status.HTTP_400_BAD_REQUEST,
        error_code="MISSING_TRACE_ID",
    )


def require_go_control_plane_request(
    request: Request,
    *,
    allowed_planes_perms: Optional[Dict[str, str]] = None,
    expected_scope_hash: Optional[str] = None,
    check_system_governance: bool = False,
):
    cfg = load_internal_auth_config()
    if cfg.enforce:
        try:
            require_signed_internal_request(
                request,
                allowed_planes_perms=allowed_planes_perms if allowed_planes_perms is not None else {},
                expected_scope_hash=expected_scope_hash if expected_scope_hash is not None else None,
                check_system_governance=check_system_governance,
            )
        except DelegationVerificationError as exc:
            return delegation_error_response(exc)
        return None

    if not is_go_control_plane_request(request):
        return error_response(
            message="禁止访问",
            code=status.HTTP_403_FORBIDDEN,
            error_code="FORBIDDEN",
        )
    return None


def verify_delegation_scope_binding(request: Request, scope) -> None:
    """Bind verified token scope_hash to resolved SearchTarget after require_go_* succeeds."""
    cfg = load_internal_auth_config()
    if not cfg.enforce:
        return
    delegation: Optional[VerifiedDelegation] = getattr(request.state, "delegation", None)
    if delegation is None:
        raise DelegationVerificationError(
            "缺少内部认证上下文",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="MISSING_INTERNAL_TOKEN",
        )
    expected_hash = compute_scope_hash(
        getattr(scope, "tenant_id", ""),
        getattr(scope, "project_id", ""),
        getattr(scope, "kb_ids", ()),
    )
    if not hmac.compare_digest(delegation.scope_hash, expected_hash):
        raise DelegationVerificationError(
            "内部认证令牌作用域与请求不一致",
            status_code=status.HTTP_403_FORBIDDEN,
            error_code="KB_CROSS_SCOPE",
        )


def header_scope_map(request: Request) -> Dict[str, Any]:
    """收集 x-tenant-id / x-project-id / x-kb-id / x-kb-ids 请求头（契约 §3.2）。"""
    values: Dict[str, Any] = {}
    aliases = {
        "x-tenant-id": "tenant_id",
        "x-project-id": "project_id",
        "x-kb-id": "kb_id",
        "x-kb-ids": "kb_ids",
    }
    for header_name, field_name in aliases.items():
        raw = request.headers.get(header_name)
        if isinstance(raw, str) and raw.strip():
            values[field_name] = raw
    return values


def query_scope_map(request: Request) -> Dict[str, Any]:
    values: Dict[str, Any] = {}
    for field_name in ("tenant_id", "project_id", "kb_id", "kb_ids", "document_ids", "doc_ids"):
        raw = request.query_params.getlist(field_name)
        if not raw:
            continue
        values[field_name] = raw[0] if len(raw) == 1 else [item for item in raw if item]
    return values


def body_scope_map(payload: Any) -> Dict[str, Any]:
    """从已验证的请求模型收集作用域字段（仅包含显式传入的字段）。"""
    values: Dict[str, Any] = {}
    for field_name in ("tenant_id", "project_id", "kb_id", "kb_ids", "document_ids"):
        raw = getattr(payload, field_name, None)
        if raw is None:
            continue
        values[field_name] = raw
    return values


def resolve_request_scope(request: Request, payload: Any = None):
    """内部入口的严格作用域解析（契约 §2.4/§3.2，纵深防御层）。"""
    from services.scope_contract import resolve_search_target

    return resolve_search_target(
        header=header_scope_map(request),
        query=query_scope_map(request),
        body=body_scope_map(payload) if payload is not None else {},
    )


def operator_id_from_headers(request: Request) -> Optional[int]:
    delegation: Optional[VerifiedDelegation] = getattr(getattr(request, "state", None), "delegation", None)
    if delegation is not None:
        if delegation.plane == "user" and isinstance(delegation.uid, int) and delegation.uid > 0:
            return int(delegation.uid)
        return None
    if load_internal_auth_config().enforce:
        return None
    raw = (request.headers.get("x-auth-user-id") or "").strip()
    if not raw:
        return None
    try:
        value = int(raw)
    except Exception:
        return None
    return value if value > 0 else None
