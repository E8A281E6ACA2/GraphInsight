"""Internal capability route for ReAct agent execution."""
from __future__ import annotations

from typing import Any, Dict, List, Optional

from fastapi import APIRouter, Depends, HTTPException, Request
from pydantic import BaseModel, Field
from sqlalchemy import text
from sqlalchemy.orm import Session

from api.internal_access import (
    operator_id_from_headers,
    require_go_capability_request,
    resolve_request_scope,
    verify_delegation_scope_binding,
)
from api.internal_delegation import (
    DelegationVerificationError,
    delegation_error_response,
)
from core import success_response
from services.agent_react_engine import (
    ALLOWED_AGENT_TOOLS,
    AgentEngineError,
    AgentExecuteRequest,
    ReActAgentEngine,
)
from services.runtime_db import get_runtime_db

internal_router = APIRouter()


class AgentExecutePayload(BaseModel):
    question: str = Field(..., min_length=1, max_length=8000)
    agent_uid: Optional[str] = Field(default=None, max_length=64)
    kb_id: Optional[str] = None
    kb_ids: Optional[List[str]] = None
    document_ids: Optional[List[str]] = None
    system_prompt: str = Field(default="", max_length=16000)
    prompt_template: str = Field(default="{{question}}", max_length=16000)
    enabled_tools: Optional[List[str]] = None
    max_iterations: int = Field(default=6, ge=1, le=12)
    tool_timeout_seconds: float = Field(default=10.0, gt=0.0, le=10.0)
    temperature: float = Field(default=0.2, ge=0.0, le=2.0)
    history: List[Dict[str, str]] = Field(default_factory=list)
    generation_id: Optional[str] = Field(default=None, max_length=128)
    expected_auth_version: Optional[int] = Field(default=None, ge=1)


def _load_agent_profile_defaults(db: Session, agent_uid: Optional[str]) -> Dict[str, Any]:
    uid = str(agent_uid or "").strip()
    if not uid:
        return {}
    row = db.execute(
        text(
            "SELECT system_prompt, prompt_template, enabled_tools_json, max_iterations, temperature "
            "FROM agent_profiles WHERE agent_uid = :uid AND is_enabled = :active"
        ),
        {"uid": uid, "active": True},
    ).fetchone()
    if row is None:
        return {}
    import json

    try:
        tools = json.loads(str(row[2] or "[]"))
    except (TypeError, ValueError):
        tools = list(ALLOWED_AGENT_TOOLS)
    return {
        "system_prompt": str(row[0] or ""),
        "prompt_template": str(row[1] or "{{question}}"),
        "enabled_tools": tools if isinstance(tools, list) and tools else list(ALLOWED_AGENT_TOOLS),
        "max_iterations": int(row[3] or 6),
        "temperature": float(row[4] or 0.2),
    }


@internal_router.post("/internal/agent/execute", summary="内部 ReAct Agent 推理执行入口")
async def internal_agent_execute(
    payload: AgentExecutePayload,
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

    operator_id = operator_id_from_headers(request)
    profile = _load_agent_profile_defaults(db, payload.agent_uid)
    enabled_tools = payload.enabled_tools or profile.get("enabled_tools") or list(ALLOWED_AGENT_TOOLS)
    system_prompt = payload.system_prompt or profile.get("system_prompt") or ""
    prompt_template = (
        payload.prompt_template
        if payload.prompt_template != "{{question}}" or not profile.get("prompt_template")
        else str(profile["prompt_template"])
    )

    auth_ver_header = request.headers.get("X-GraphInsight-Auth-Version")
    expected_auth_version = payload.expected_auth_version
    if expected_auth_version is None and auth_ver_header and auth_ver_header.strip().isdigit():
        expected_auth_version = int(auth_ver_header.strip())

    engine = ReActAgentEngine()
    exec_req = AgentExecuteRequest(
        question=payload.question,
        kb_ids=list(scope.kb_ids),
        document_ids=list(scope.document_ids) if getattr(scope, "document_ids", None) else payload.document_ids,
        agent_uid=payload.agent_uid,
        system_prompt=system_prompt,
        prompt_template=prompt_template,
        enabled_tools=list(enabled_tools),
        max_iterations=int(payload.max_iterations or profile.get("max_iterations") or 6),
        tool_timeout_seconds=float(payload.tool_timeout_seconds),
        temperature=float(payload.temperature),
        history=list(payload.history),
        generation_id=payload.generation_id,
        principal_id=operator_id,
        expected_auth_version=expected_auth_version,
        operator_id=operator_id,
    )
    try:
        result = await engine.execute_async(exec_req, db=db)
    except AgentEngineError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc

    return success_response(data=result.to_dict(), message="ok")
