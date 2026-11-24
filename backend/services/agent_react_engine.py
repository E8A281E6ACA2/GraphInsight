"""Clean-room ReAct multi-step reasoning engine for GraphInsight Stage 16."""
from __future__ import annotations

import asyncio
import inspect
import json
import os
import re
from concurrent.futures import ThreadPoolExecutor, TimeoutError as FuturesTimeoutError
from dataclasses import dataclass, field
from datetime import datetime, timezone
from typing import Any, Callable, Dict, Iterable, List, Optional, Sequence, Tuple

from sqlalchemy import text
from sqlalchemy.orm import Session

from services.read_snapshot import (
    ReadSnapshot,
    ReadSnapshotError,
    close_read_snapshot,
    open_read_snapshot,
)
from services.mcp_client_service import (
    MCPApprovalError,
    MCPClientService,
    compute_mcp_args_sha256,
    decrypt_mcp_auth_headers,
    verify_mcp_approval_token,
)
from services.web_search_service import WebSearchError, search_web


ALLOWED_AGENT_TOOLS: Tuple[str, ...] = (
    "search_kb",
    "read_doc",
    "list_docs",
    "query_graph",
    "nl2cypher",
    "web_search",
    "think",
    "plan",
    "ask_user",
    "review_history",
)
ALLOWED_AGENT_TOOL_SET = frozenset(ALLOWED_AGENT_TOOLS)
ALLOWED_TRACE_KINDS = frozenset(
    {"thought", "action", "observation", "tool_error", "citation", "answer", "cancelled", "revoked", "approval_required"}
)
_MCP_TOOL_NAME_RE = re.compile(r"^mcp:([a-z0-9][a-z0-9_-]{1,62}):([a-zA-Z0-9._:/-]{1,128})$")

MIN_REACT_ITERATIONS = 1
MAX_REACT_ITERATIONS = 12
MAX_TOOL_TIMEOUT_SECONDS = 10.0

_SAFE_TEMPLATE_VARS = frozenset({"question", "kb_ids", "current_date"})
_TEMPLATE_TOKEN_RE = re.compile(r"\{\{\s*([^{}]+?)\s*\}\}")
_DANGEROUS_TEMPLATE_PATTERNS = (
    re.compile(r"\{%"),
    re.compile(r"\$\{"),
    re.compile(r"__[a-zA-Z0-9_]+__"),
    re.compile(r"\b(?:eval|exec|__import__|builtins|globals|locals)\s*\("),
)
_WRITE_CYPHER_RE = re.compile(
    r"\b(?:CREATE|MERGE|SET|DELETE|DETACH|REMOVE|DROP|ALTER|LOAD\s+CSV|CALL\s+DBMS|FOREACH)\b",
    re.IGNORECASE,
)


class AgentEngineError(ValueError):
    """Base error raised by the ReAct agent engine."""


class AgentTemplateError(AgentEngineError):
    """Raised when a prompt template contains unsafe injection syntax."""


class AgentToolValidationError(AgentEngineError):
    """Raised when tool allowlists or iteration bounds are invalid."""


class MCPApprovalRequiredError(AgentEngineError):
    """Raised when a confirm_before_write MCP tool lacks a valid signed approval token."""

    def __init__(self, pending_approval: Dict[str, Any], message: str = "approval required for MCP tool") -> None:
        super().__init__(message)
        self.pending_approval = dict(pending_approval)


@dataclass(frozen=True)
class AgentTraceFrame:
    step: int
    kind: str
    content: str
    tool: Optional[str] = None
    metadata: Dict[str, Any] = field(default_factory=dict)

    def to_dict(self) -> Dict[str, Any]:
        return {
            "step": self.step,
            "kind": self.kind,
            "tool": self.tool,
            "content": self.content,
            "metadata": dict(self.metadata),
        }


@dataclass(frozen=True)
class AgentDecision:
    """Single planner step decision produced by an LLM or deterministic step planner."""

    thought: str = ""
    action: Optional[str] = None
    action_input: Dict[str, Any] = field(default_factory=dict)
    final_answer: Optional[str] = None
    citations: List[Dict[str, Any]] = field(default_factory=list)


@dataclass
class AgentExecuteRequest:
    question: str
    kb_ids: List[str]
    document_ids: Optional[List[str]] = None
    agent_uid: Optional[str] = None
    system_prompt: str = ""
    prompt_template: str = "{{question}}"
    enabled_tools: List[str] = field(default_factory=lambda: list(ALLOWED_AGENT_TOOLS))
    max_iterations: int = 6
    tool_timeout_seconds: float = MAX_TOOL_TIMEOUT_SECONDS
    temperature: float = 0.2
    history: List[Dict[str, str]] = field(default_factory=list)
    generation_id: Optional[str] = None
    principal_id: Optional[int] = None
    expected_auth_version: Optional[int] = None
    operator_id: Optional[int] = None
    web_search_provider: Optional[Dict[str, Any]] = None
    mcp_approval_tokens: Dict[str, str] = field(default_factory=dict)
    approval_secret: str = ""


@dataclass
class AgentExecuteResult:
    status: str
    answer: str
    citations: List[Dict[str, Any]]
    trace: List[Dict[str, Any]]
    steps_executed: int
    model_calls: int
    generation_id: Optional[str] = None
    awaiting_user: bool = False
    termination_reason: str = "completed"
    pending_approval: Optional[Dict[str, Any]] = None

    def to_dict(self) -> Dict[str, Any]:
        return {
            "status": self.status,
            "answer": self.answer,
            "citations": list(self.citations),
            "trace": list(self.trace),
            "steps_executed": self.steps_executed,
            "model_calls": self.model_calls,
            "generation_id": self.generation_id,
            "awaiting_user": self.awaiting_user,
            "termination_reason": self.termination_reason,
            "pending_approval": self.pending_approval,
        }


def parse_mcp_tool_identifier(tool_name: str) -> Optional[Tuple[str, str]]:
    match = _MCP_TOOL_NAME_RE.match(str(tool_name or "").strip())
    if not match:
        return None
    return match.group(1), match.group(2)


def validate_enabled_tools(tools: Optional[Sequence[str]]) -> List[str]:
    """Validate and deduplicate tool names against the 10-tool allowlist and mcp:<server>:<tool> identifiers."""
    if not tools:
        raise AgentToolValidationError("enabled_tools must contain at least one allowed tool")
    out: List[str] = []
    seen: set[str] = set()
    for raw in tools:
        name = str(raw or "").strip()
        if name not in ALLOWED_AGENT_TOOL_SET and parse_mcp_tool_identifier(name) is None:
            raise AgentToolValidationError(f"unsupported agent tool: {name!r}")
        if name not in seen:
            seen.add(name)
            out.append(name)
    return out


def validate_iteration_budget(max_iterations: int) -> int:
    value = int(max_iterations)
    if value < MIN_REACT_ITERATIONS or value > MAX_REACT_ITERATIONS:
        raise AgentToolValidationError(
            f"max_iterations must be between {MIN_REACT_ITERATIONS} and {MAX_REACT_ITERATIONS}"
        )
    return value


def clamp_tool_timeout(timeout_seconds: Optional[float]) -> float:
    if timeout_seconds is None:
        return MAX_TOOL_TIMEOUT_SECONDS
    value = float(timeout_seconds)
    if value <= 0.0:
        raise AgentToolValidationError("tool_timeout_seconds must be positive")
    return min(value, MAX_TOOL_TIMEOUT_SECONDS)


def render_safe_prompt_template(
    template: str,
    *,
    question: str,
    kb_ids: Sequence[str],
    now: Optional[datetime] = None,
) -> str:
    """Safely interpolate only {{question}}, {{kb_ids}}, {{current_date}} in a single pass."""
    raw = str(template if template is not None else "{{question}}")
    for pattern in _DANGEROUS_TEMPLATE_PATTERNS:
        if pattern.search(raw):
            raise AgentTemplateError("dangerous template syntax rejected")

    for match in _TEMPLATE_TOKEN_RE.finditer(raw):
        token = match.group(1).strip()
        if token not in _SAFE_TEMPLATE_VARS:
            raise AgentTemplateError(f"unsupported prompt template variable: {token!r}")

    current_dt = now or datetime.now(timezone.utc)
    replacements = {
        "question": str(question or ""),
        "kb_ids": ", ".join(str(k).strip() for k in kb_ids if str(k).strip()),
        "current_date": current_dt.strftime("%Y-%m-%d"),
    }

    def _replace(match: re.Match[str]) -> str:
        key = match.group(1).strip()
        return replacements[key]

    return _TEMPLATE_TOKEN_RE.sub(_replace, raw)


def verify_generation_active(
    db: Optional[Session],
    *,
    generation_id: Optional[str] = None,
    principal_id: Optional[int] = None,
    expected_auth_version: Optional[int] = None,
) -> Tuple[bool, str]:
    """Verify generation has not been cancelled and principal auth_version is still active."""
    if db is None:
        return True, "ok"

    if principal_id is not None and int(principal_id) > 0:
        user_row = db.execute(
            text("SELECT is_active, auth_version FROM admin_users WHERE id = :uid"),
            {"uid": int(principal_id)},
        ).fetchone()
        if user_row is None or not bool(user_row[0]):
            return False, "revoked"
        db_auth_ver = int(user_row[1] or 1)
        if expected_auth_version is not None and db_auth_ver != int(expected_auth_version):
            return False, "revoked"

    if generation_id:
        gen_row = db.execute(
            text(
                "SELECT state, principal_id, auth_version "
                "FROM docqa_generations WHERE generation_id = :gid"
            ),
            {"gid": str(generation_id).strip()},
        ).fetchone()
        if gen_row is not None:
            gen_state = str(gen_row[0] or "").strip().lower()
            if gen_state in ("cancelled", "failed", "completed"):
                return False, "cancelled" if gen_state == "cancelled" else gen_state
            if principal_id is not None and int(gen_row[1]) != int(principal_id):
                return False, "revoked"
            if expected_auth_version is not None and int(gen_row[2] or 1) != int(expected_auth_version):
                return False, "revoked"

    return True, "ok"


def _ensure_read_only_cypher(cypher: str) -> str:
    cleaned = str(cypher or "").strip()
    if not cleaned:
        raise AgentEngineError("empty Cypher query rejected")
    if ";" in cleaned.rstrip(";"):
        raise AgentEngineError("multi-statement Cypher query rejected")
    if _WRITE_CYPHER_RE.search(cleaned):
        raise AgentEngineError("write or administrative Cypher clause rejected")
    return cleaned.rstrip(";")


def _filter_records_against_snapshot(
    items: Iterable[Dict[str, Any]],
    snapshot: ReadSnapshot,
) -> List[Dict[str, Any]]:
    allowed: List[Dict[str, Any]] = []
    for raw in items:
        if not isinstance(raw, dict):
            continue
        kb_id = str(raw.get("kb_id") or "").strip()
        doc_id = str(raw.get("doc_id") or "").strip()
        if not kb_id or not doc_id:
            continue
        gen_raw = raw.get("generation")
        gen_val: Optional[int] = int(gen_raw) if gen_raw is not None else None
        if snapshot.is_authorized_for(kb_id, doc_id, generation=gen_val):
            allowed.append(dict(raw))
    return allowed


def _run_with_snapshot(
    db: Optional[Session],
    *,
    kb_ids: Sequence[str],
    doc_ids: Optional[Sequence[str]],
    reader_id: str,
    operator_id: Optional[int],
    expected_auth_version: Optional[int],
    snapshot_opener: Optional[Callable[..., ReadSnapshot]],
    snapshot_closer: Optional[Callable[[Session, Optional[ReadSnapshot]], int]],
    fn: Callable[[ReadSnapshot], Any],
) -> Any:
    if db is None and snapshot_opener is None:
        raise AgentEngineError("database session required for snapshot-protected tool")
    opener = snapshot_opener or open_read_snapshot
    closer = snapshot_closer or close_read_snapshot
    snapshot: Optional[ReadSnapshot] = None
    try:
        snapshot = opener(
            db,
            kb_ids=list(kb_ids),
            doc_ids=list(doc_ids) if doc_ids else None,
            reader_id=reader_id,
            operator_id=operator_id,
            expected_auth_version=expected_auth_version,
            require_auth_version=expected_auth_version is not None,
        )
        return fn(snapshot)
    finally:
        if snapshot is not None:
            try:
                closer(db, snapshot)  # type: ignore[arg-type]
            except Exception:
                pass


class ReActAgentEngine:
    """Clean-room bounded ReAct agent orchestrator with 10 snapshot/SSRF-protected tools."""

    def __init__(
        self,
        *,
        planner: Optional[Callable[[Dict[str, Any]], Any]] = None,
        retriever: Optional[Callable[..., Dict[str, Any]]] = None,
        graph_runner: Optional[Callable[[str, Dict[str, Any], ReadSnapshot], List[Dict[str, Any]]]] = None,
        nl2cypher_runner: Optional[Callable[[str, List[str], ReadSnapshot], Dict[str, Any]]] = None,
        web_search_runner: Optional[Callable[..., List[Dict[str, Any]]]] = None,
        snapshot_opener: Optional[Callable[..., ReadSnapshot]] = None,
        snapshot_closer: Optional[Callable[[Session, Optional[ReadSnapshot]], int]] = None,
        active_verifier: Optional[Callable[..., Tuple[bool, str]]] = None,
        mcp_tool_resolver: Optional[Callable[[str, str], Optional[Dict[str, Any]]]] = None,
        mcp_invoker: Optional[Callable[..., Any]] = None,
    ) -> None:
        self._planner = planner
        self._retriever = retriever
        self._graph_runner = graph_runner
        self._nl2cypher_runner = nl2cypher_runner
        self._web_search_runner = web_search_runner
        self._snapshot_opener = snapshot_opener
        self._snapshot_closer = snapshot_closer
        self._active_verifier = active_verifier
        self._mcp_tool_resolver = mcp_tool_resolver
        self._mcp_invoker = mcp_invoker

    def _check_active(
        self,
        db: Optional[Session],
        req: AgentExecuteRequest,
    ) -> Tuple[bool, str]:
        if self._active_verifier is not None:
            return self._active_verifier(
                db,
                generation_id=req.generation_id,
                principal_id=req.principal_id,
                expected_auth_version=req.expected_auth_version,
            )
        return verify_generation_active(
            db,
            generation_id=req.generation_id,
            principal_id=req.principal_id,
            expected_auth_version=req.expected_auth_version,
        )

    def _execute_tool(
        self,
        db: Optional[Session],
        req: AgentExecuteRequest,
        tool_name: str,
        tool_input: Dict[str, Any],
        *,
        step: int,
    ) -> Tuple[Dict[str, Any], List[Dict[str, Any]], bool]:
        """Run one allowlisted tool and return (observation_payload, new_citations, await_user)."""
        kb_ids = [str(k).strip() for k in req.kb_ids if str(k).strip()]
        doc_ids = [str(d).strip() for d in (req.document_ids or []) if str(d).strip()] or None
        reader_id = f"agent:{req.agent_uid or 'default'}:{req.generation_id or 'sync'}:s{step}"

        if tool_name == "think":
            note = str(tool_input.get("thought") or tool_input.get("note") or "").strip()[:1000]
            return {"tool": "think", "recorded": note}, [], False

        if tool_name == "plan":
            raw_steps = tool_input.get("steps") or []
            steps = [str(item).strip()[:300] for item in raw_steps if str(item).strip()][:10]
            return {"tool": "plan", "steps": steps}, [], False

        if tool_name == "ask_user":
            prompt = str(tool_input.get("question") or "Please provide additional clarification.").strip()[:500]
            options = [str(o).strip()[:120] for o in (tool_input.get("options") or []) if str(o).strip()][:6]
            return {"tool": "ask_user", "question": prompt, "options": options}, [], True

        if tool_name == "review_history":
            limit = max(1, min(int(tool_input.get("limit") or 6), 20))
            tail = list(req.history[-limit:]) if req.history else []
            digest = [
                {
                    "role": str(item.get("role") or "user")[:32],
                    "content": str(item.get("content") or "")[:400],
                }
                for item in tail
                if isinstance(item, dict)
            ]
            return {"tool": "review_history", "turns": digest, "count": len(digest)}, [], False

        if tool_name == "web_search":
            query = str(tool_input.get("query") or req.question).strip()
            max_results = max(1, min(int(tool_input.get("max_results") or 5), 10))
            provider_cfg = dict(req.web_search_provider or {"provider_type": "duckduckgo"})
            runner = self._web_search_runner or search_web
            hits = runner(
                query,
                provider_type=str(provider_cfg.get("provider_type") or "duckduckgo"),
                base_url=str(provider_cfg.get("base_url") or ""),
                api_key=str(provider_cfg.get("api_key") or ""),
                max_results=max_results,
                timeout_seconds=min(float(req.tool_timeout_seconds), MAX_TOOL_TIMEOUT_SECONDS),
            )
            citations = [
                {
                    "source_type": "web",
                    "title": str(h.get("title") or "")[:200],
                    "url": str(h.get("url") or "")[:500],
                    "snippet": str(h.get("snippet") or "")[:400],
                }
                for h in hits[:max_results]
                if isinstance(h, dict)
            ]
            return {"tool": "web_search", "results": citations, "count": len(citations)}, citations, False

        if tool_name == "search_kb":
            query = str(tool_input.get("query") or req.question).strip()
            top_k = max(1, min(int(tool_input.get("top_k") or 5), 20))

            def _do_search(snapshot: ReadSnapshot) -> Tuple[Dict[str, Any], List[Dict[str, Any]]]:
                if not snapshot.allowed_docs:
                    return {"tool": "search_kb", "results": [], "count": 0}, []
                if self._retriever is not None:
                    res = self._retriever(
                        query,
                        top_k,
                        kb_ids=kb_ids,
                        document_ids=doc_ids,
                        read_snapshot=snapshot,
                    )
                else:
                    from services.retrieval_orchestrator import retrieval_orchestrator

                    res = retrieval_orchestrator.retrieve(
                        query,
                        top_k,
                        kb_ids=kb_ids,
                        document_ids=doc_ids,
                        read_snapshot=snapshot,
                    )
                raw_items = list((res or {}).get("results") or (res or {}).get("items") or [])
                safe_items = _filter_records_against_snapshot(raw_items, snapshot)
                cites = [
                    {
                        "source_type": "kb_chunk",
                        "kb_id": item.get("kb_id"),
                        "doc_id": item.get("doc_id"),
                        "chunk_id": item.get("chunk_id"),
                        "snippet": str(item.get("content") or item.get("text") or "")[:300],
                    }
                    for item in safe_items[:top_k]
                ]
                return {"tool": "search_kb", "results": safe_items[:top_k], "count": len(safe_items)}, cites

            obs, cites = _run_with_snapshot(
                db,
                kb_ids=kb_ids,
                doc_ids=doc_ids,
                reader_id=reader_id,
                operator_id=req.operator_id,
                expected_auth_version=req.expected_auth_version,
                snapshot_opener=self._snapshot_opener,
                snapshot_closer=self._snapshot_closer,
                fn=_do_search,
            )
            return obs, cites, False

        if tool_name == "list_docs":
            def _do_list(snapshot: ReadSnapshot) -> Dict[str, Any]:
                docs = [
                    {
                        "kb_id": meta.kb_id,
                        "doc_id": meta.doc_id,
                        "generation": meta.generation,
                        "manifest_id": meta.manifest_id,
                    }
                    for _, meta in sorted(snapshot.allowed_docs.items(), key=lambda kv: kv[0])
                ]
                return {"tool": "list_docs", "documents": docs, "count": len(docs)}

            obs = _run_with_snapshot(
                db,
                kb_ids=kb_ids,
                doc_ids=doc_ids,
                reader_id=reader_id,
                operator_id=req.operator_id,
                expected_auth_version=req.expected_auth_version,
                snapshot_opener=self._snapshot_opener,
                snapshot_closer=self._snapshot_closer,
                fn=_do_list,
            )
            return obs, [], False

        if tool_name == "read_doc":
            target_doc_id = str(tool_input.get("doc_id") or "").strip()
            target_kb_id = str(tool_input.get("kb_id") or (kb_ids[0] if kb_ids else "")).strip()
            if not target_doc_id:
                raise AgentEngineError("read_doc requires doc_id")

            def _do_read(snapshot: ReadSnapshot) -> Tuple[Dict[str, Any], List[Dict[str, Any]]]:
                allowed = snapshot.get_allowed(target_kb_id, target_doc_id)
                if allowed is None:
                    raise ReadSnapshotError(f"document {target_kb_id}/{target_doc_id} not accessible or tombstoned")
                excerpt = ""
                chunk_rows: List[Dict[str, Any]] = []
                if db is not None:
                    try:
                        rows = db.execute(
                            text(
                                "SELECT chunk_id, chunk_index, content "
                                "FROM chunk_revisions "
                                "WHERE kb_id = :kid AND doc_id = :did AND revision_status IN ('current', 'active') "
                                "ORDER BY chunk_index ASC LIMIT 10"
                            ),
                            {"kid": target_kb_id, "did": target_doc_id},
                        ).fetchall()
                        chunk_rows = [
                            {"chunk_id": str(r[0]), "chunk_index": int(r[1] or 0), "content": str(r[2] or "")}
                            for r in rows
                        ]
                        excerpt = "\n".join(c["content"] for c in chunk_rows)[:2400]
                    except Exception:
                        excerpt = ""
                cite = {
                    "source_type": "kb_doc",
                    "kb_id": target_kb_id,
                    "doc_id": target_doc_id,
                    "generation": allowed.generation,
                }
                return {
                    "tool": "read_doc",
                    "kb_id": target_kb_id,
                    "doc_id": target_doc_id,
                    "generation": allowed.generation,
                    "chunks": chunk_rows,
                    "excerpt": excerpt,
                }, [cite]

            obs, cites = _run_with_snapshot(
                db,
                kb_ids=[target_kb_id] if target_kb_id else kb_ids,
                doc_ids=[target_doc_id],
                reader_id=reader_id,
                operator_id=req.operator_id,
                expected_auth_version=req.expected_auth_version,
                snapshot_opener=self._snapshot_opener,
                snapshot_closer=self._snapshot_closer,
                fn=_do_read,
            )
            return obs, cites, False

        if tool_name == "query_graph":
            cypher = _ensure_read_only_cypher(str(tool_input.get("cypher") or "MATCH (n) WHERE n.kb_id IN $kb_ids RETURN n LIMIT 10"))

            def _do_graph(snapshot: ReadSnapshot) -> Tuple[Dict[str, Any], List[Dict[str, Any]]]:
                if self._graph_runner is not None:
                    rows = self._graph_runner(cypher, {"kb_ids": list(snapshot.kb_ids)}, snapshot)
                else:
                    rows = []
                safe_rows = []
                cites = []
                for row in rows or []:
                    if not isinstance(row, dict):
                        continue
                    row_kb = str(row.get("kb_id") or "").strip()
                    row_doc = str(row.get("doc_id") or "").strip()
                    if row_kb and row_kb not in snapshot.kb_ids:
                        continue
                    if row_doc and row_kb and not snapshot.is_authorized_for(row_kb, row_doc):
                        continue
                    safe_rows.append(row)
                    if row_doc:
                        cites.append({"source_type": "graph_node", "kb_id": row_kb, "doc_id": row_doc})
                return {"tool": "query_graph", "rows": safe_rows[:25], "count": len(safe_rows)}, cites[:10]

            obs, cites = _run_with_snapshot(
                db,
                kb_ids=kb_ids,
                doc_ids=doc_ids,
                reader_id=reader_id,
                operator_id=req.operator_id,
                expected_auth_version=req.expected_auth_version,
                snapshot_opener=self._snapshot_opener,
                snapshot_closer=self._snapshot_closer,
                fn=_do_graph,
            )
            return obs, cites, False

        if tool_name == "nl2cypher":
            nl_query = str(tool_input.get("query") or req.question).strip()

            def _do_nl2cypher(snapshot: ReadSnapshot) -> Dict[str, Any]:
                if self._nl2cypher_runner is not None:
                    res = dict(self._nl2cypher_runner(nl_query, list(snapshot.kb_ids), snapshot) or {})
                else:
                    from services.nl2cypher_service import nl2cypher_service

                    cached = nl2cypher_service.get_cached_conversion(nl_query, tuple(snapshot.kb_ids))
                    if cached:
                        res = dict(cached)
                    else:
                        res = {"cypher": "MATCH (n) WHERE n.kb_id IN $kb_ids RETURN n LIMIT 10", "kb_ids": list(snapshot.kb_ids)}
                if res.get("cypher"):
                    res["cypher"] = _ensure_read_only_cypher(str(res["cypher"]))
                return {"tool": "nl2cypher", **res}

            obs = _run_with_snapshot(
                db,
                kb_ids=kb_ids,
                doc_ids=doc_ids,
                reader_id=reader_id,
                operator_id=req.operator_id,
                expected_auth_version=req.expected_auth_version,
                snapshot_opener=self._snapshot_opener,
                snapshot_closer=self._snapshot_closer,
                fn=_do_nl2cypher,
            )
            return obs, [], False

        mcp_parts = parse_mcp_tool_identifier(tool_name)
        if mcp_parts is not None:
            server_uid, remote_tool_name = mcp_parts
            tool_meta: Optional[Dict[str, Any]] = None
            if self._mcp_tool_resolver is not None:
                tool_meta = self._mcp_tool_resolver(server_uid, remote_tool_name)
            elif db is not None:
                row = db.execute(
                    text(
                        "SELECT s.transport, s.endpoint_url, s.auth_headers_encrypted, "
                        "s.timeout_seconds, s.allow_private_hosts, s.is_enabled, "
                        "t.permission_mode, t.is_enabled "
                        "FROM mcp_tools t JOIN mcp_servers s ON t.server_id = s.id "
                        "WHERE s.server_uid = :suid AND t.tool_name = :tname"
                    ),
                    {"suid": server_uid, "tname": remote_tool_name},
                ).fetchone()
                if row is not None:
                    tool_meta = {
                        "transport": str(row[0] or ""),
                        "endpoint_url": str(row[1] or ""),
                        "auth_headers_encrypted": str(row[2] or ""),
                        "timeout_seconds": float(row[3] or 15),
                        "allow_private_hosts": bool(row[4]),
                        "server_enabled": bool(row[5]),
                        "permission_mode": str(row[6] or "read_only"),
                        "tool_enabled": bool(row[7]),
                    }
            if not tool_meta or not bool(tool_meta.get("server_enabled", True)) or not bool(tool_meta.get("tool_enabled", True)):
                raise AgentEngineError(f"MCP tool {tool_name} is missing or disabled")

            perm_mode = str(tool_meta.get("permission_mode") or "read_only").strip().lower()
            clean_args = {k: v for k, v in dict(tool_input or {}).items() if k != "_approval_token"}
            args_sha256 = compute_mcp_args_sha256(clean_args)

            if perm_mode == "confirm_before_write":
                token = str(req.mcp_approval_tokens.get(tool_name) or tool_input.get("_approval_token") or "").strip()
                secret = str(req.approval_secret or os.environ.get("ADMIN_SECRET_KEY") or "").strip()
                pending_meta = {
                    "server_uid": server_uid,
                    "tool_name": remote_tool_name,
                    "arguments": clean_args,
                    "args_sha256": args_sha256,
                    "permission_mode": perm_mode,
                }
                if not token or not secret:
                    raise MCPApprovalRequiredError(pending_meta, "missing approval token for confirm_before_write MCP tool")
                try:
                    verify_mcp_approval_token(
                        secret,
                        token,
                        principal_id=int(req.principal_id or 0),
                        server_uid=server_uid,
                        tool_name=remote_tool_name,
                        args_sha256=args_sha256,
                    )
                except MCPApprovalError as exc:
                    pending_meta["reason"] = str(exc)
                    raise MCPApprovalRequiredError(pending_meta, str(exc)) from exc

            auth_headers = dict(tool_meta.get("auth_headers") or {})
            if not auth_headers and tool_meta.get("auth_headers_encrypted"):
                secret = str(req.approval_secret or os.environ.get("ADMIN_SECRET_KEY") or "").strip()
                auth_headers = decrypt_mcp_auth_headers(secret, str(tool_meta["auth_headers_encrypted"]))

            if self._mcp_invoker is not None:
                inv_res = self._mcp_invoker(
                    server_uid=server_uid,
                    transport=str(tool_meta.get("transport") or "streamable_http"),
                    endpoint_url=str(tool_meta.get("endpoint_url") or ""),
                    tool_name=remote_tool_name,
                    arguments=clean_args,
                    auth_headers=auth_headers,
                    timeout_seconds=float(tool_meta.get("timeout_seconds") or 15.0),
                    allow_private_hosts=bool(tool_meta.get("allow_private_hosts", False)),
                )
            else:
                inv_res = MCPClientService().invoke_tool(
                    server_uid=server_uid,
                    transport=str(tool_meta.get("transport") or "streamable_http"),
                    endpoint_url=str(tool_meta.get("endpoint_url") or ""),
                    tool_name=remote_tool_name,
                    arguments=clean_args,
                    auth_headers=auth_headers,
                    timeout_seconds=float(tool_meta.get("timeout_seconds") or 15.0),
                    allow_private_hosts=bool(tool_meta.get("allow_private_hosts", False)),
                )
            res_dict = inv_res.to_dict() if hasattr(inv_res, "to_dict") else dict(inv_res)
            return {"tool": tool_name, **res_dict}, [], False

        raise AgentToolValidationError(f"unsupported tool {tool_name!r}")

    def _run_tool_bounded(
        self,
        db: Optional[Session],
        req: AgentExecuteRequest,
        tool_name: str,
        tool_input: Dict[str, Any],
        *,
        step: int,
    ) -> Tuple[Dict[str, Any], List[Dict[str, Any]], bool]:
        timeout = clamp_tool_timeout(req.tool_timeout_seconds)
        with ThreadPoolExecutor(max_workers=1) as pool:
            fut = pool.submit(
                self._execute_tool,
                db,
                req,
                tool_name,
                tool_input,
                step=step,
            )
            try:
                return fut.result(timeout=timeout)
            except FuturesTimeoutError as exc:
                raise TimeoutError(f"tool {tool_name} exceeded timeout of {timeout:.2f}s") from exc

    async def execute_async(
        self,
        req: AgentExecuteRequest,
        *,
        db: Optional[Session] = None,
    ) -> AgentExecuteResult:
        enabled_tools = validate_enabled_tools(req.enabled_tools)
        max_iterations = validate_iteration_budget(req.max_iterations)
        clamp_tool_timeout(req.tool_timeout_seconds)
        kb_ids = [str(k).strip() for k in req.kb_ids if str(k).strip()]
        if not kb_ids:
            raise AgentToolValidationError("kb_ids must be non-empty")

        rendered_prompt = render_safe_prompt_template(
            req.prompt_template,
            question=req.question,
            kb_ids=kb_ids,
        )

        trace: List[AgentTraceFrame] = []
        citations: List[Dict[str, Any]] = []
        observations: List[Dict[str, Any]] = []
        step_counter = 0
        model_calls = 0

        def _emit(kind: str, content: str, tool: Optional[str] = None, metadata: Optional[Dict[str, Any]] = None) -> None:
            nonlocal step_counter
            assert kind in ALLOWED_TRACE_KINDS
            step_counter += 1
            trace.append(
                AgentTraceFrame(
                    step=step_counter,
                    kind=kind,
                    content=content,
                    tool=tool,
                    metadata=dict(metadata or {}),
                )
            )

        for iteration in range(1, max_iterations + 1):
            active, reason = self._check_active(db, req)
            if not active:
                halt_kind = "revoked" if reason == "revoked" else "cancelled"
                _emit(halt_kind, f"Execution halted before step {iteration}: {reason}")
                return AgentExecuteResult(
                    status=halt_kind,
                    answer="",
                    citations=citations,
                    trace=[f.to_dict() for f in trace],
                    steps_executed=iteration - 1,
                    model_calls=model_calls,
                    generation_id=req.generation_id,
                    termination_reason=reason,
                )

            planner_ctx = {
                "iteration": iteration,
                "max_iterations": max_iterations,
                "question": req.question,
                "rendered_prompt": rendered_prompt,
                "system_prompt": req.system_prompt,
                "kb_ids": kb_ids,
                "enabled_tools": enabled_tools,
                "observations": list(observations),
                "history": list(req.history),
            }
            model_calls += 1
            if self._planner is not None:
                raw_decision = self._planner(planner_ctx)
                if inspect.isawaitable(raw_decision):
                    raw_decision = await raw_decision
                decision = (
                    raw_decision
                    if isinstance(raw_decision, AgentDecision)
                    else AgentDecision(**dict(raw_decision))
                )
            else:
                if iteration == 1 and "search_kb" in enabled_tools:
                    decision = AgentDecision(
                        thought="Search authorized knowledge base first.",
                        action="search_kb",
                        action_input={"query": req.question, "top_k": 5},
                    )
                else:
                    summary_parts = [
                        str(obs.get("results") or obs.get("excerpt") or obs.get("count") or "")[:300]
                        for obs in observations
                    ]
                    decision = AgentDecision(
                        thought="Synthesize grounded answer from observations.",
                        final_answer="; ".join(p for p in summary_parts if p) or f"Completed analysis for: {req.question}",
                    )

            if decision.thought:
                _emit("thought", decision.thought, metadata={"iteration": iteration})

            if decision.final_answer is not None:
                for cite in decision.citations:
                    citations.append(cite)
                    _emit("citation", json.dumps(cite, ensure_ascii=False), metadata=cite)
                _emit("answer", decision.final_answer, metadata={"iteration": iteration})
                return AgentExecuteResult(
                    status="completed",
                    answer=decision.final_answer,
                    citations=citations,
                    trace=[f.to_dict() for f in trace],
                    steps_executed=iteration,
                    model_calls=model_calls,
                    generation_id=req.generation_id,
                    termination_reason="final_answer",
                )

            action_name = str(decision.action or "").strip()
            if action_name not in enabled_tools:
                _emit("tool_error", f"Tool {action_name!r} is not enabled for this agent", tool=action_name or None)
                observations.append({"tool": action_name, "error": "TOOL_NOT_ENABLED"})
            else:
                _emit(
                    "action",
                    json.dumps(decision.action_input, ensure_ascii=False),
                    tool=action_name,
                    metadata={"iteration": iteration},
                )
                try:
                    obs_payload, new_cites, await_user = await asyncio.to_thread(
                        self._run_tool_bounded,
                        db,
                        req,
                        action_name,
                        dict(decision.action_input or {}),
                        step=iteration,
                    )
                    observations.append(obs_payload)
                    for cite in new_cites:
                        citations.append(cite)
                        _emit("citation", json.dumps(cite, ensure_ascii=False), tool=action_name, metadata=cite)
                    _emit(
                        "observation",
                        json.dumps(obs_payload, ensure_ascii=False),
                        tool=action_name,
                        metadata={"iteration": iteration},
                    )
                    if await_user:
                        prompt_txt = str(obs_payload.get("question") or "")
                        _emit("answer", prompt_txt, tool="ask_user", metadata={"awaiting_user": True})
                        return AgentExecuteResult(
                            status="awaiting_user",
                            answer=prompt_txt,
                            citations=citations,
                            trace=[f.to_dict() for f in trace],
                            steps_executed=iteration,
                            model_calls=model_calls,
                            generation_id=req.generation_id,
                            awaiting_user=True,
                            termination_reason="ask_user",
                        )
                except MCPApprovalRequiredError as exc:
                    _emit(
                        "approval_required",
                        str(exc),
                        tool=action_name,
                        metadata=exc.pending_approval,
                    )
                    return AgentExecuteResult(
                        status="awaiting_approval",
                        answer=f"Approval required before executing {action_name}.",
                        citations=citations,
                        trace=[f.to_dict() for f in trace],
                        steps_executed=iteration,
                        model_calls=model_calls,
                        generation_id=req.generation_id,
                        termination_reason="approval_required",
                        pending_approval=exc.pending_approval,
                    )
                except (TimeoutError, WebSearchError, ReadSnapshotError, AgentEngineError, Exception) as exc:
                    err_msg = f"{type(exc).__name__}: {exc}"
                    observations.append({"tool": action_name, "error": err_msg})
                    _emit("tool_error", err_msg, tool=action_name, metadata={"iteration": iteration})

            active_after, reason_after = self._check_active(db, req)
            if not active_after:
                halt_kind = "revoked" if reason_after == "revoked" else "cancelled"
                _emit(halt_kind, f"Execution halted after step {iteration}: {reason_after}")
                return AgentExecuteResult(
                    status=halt_kind,
                    answer="",
                    citations=citations,
                    trace=[f.to_dict() for f in trace],
                    steps_executed=iteration,
                    model_calls=model_calls,
                    generation_id=req.generation_id,
                    termination_reason=reason_after,
                )

        fallback_answer = (
            f"Reached max_iterations ({max_iterations}) without final answer."
            if not citations
            else f"Reached max_iterations ({max_iterations}); synthesized {len(citations)} grounded sources."
        )
        _emit("answer", fallback_answer, metadata={"max_iterations_reached": True})
        return AgentExecuteResult(
            status="completed",
            answer=fallback_answer,
            citations=citations,
            trace=[f.to_dict() for f in trace],
            steps_executed=max_iterations,
            model_calls=model_calls,
            generation_id=req.generation_id,
            termination_reason="max_iterations",
        )

    def execute(
        self,
        req: AgentExecuteRequest,
        *,
        db: Optional[Session] = None,
    ) -> AgentExecuteResult:
        return asyncio.run(self.execute_async(req, db=db))
