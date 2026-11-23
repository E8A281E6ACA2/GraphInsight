"""Runtime QA trace recording with deterministic redaction & bounded drop accounting."""
from __future__ import annotations

import threading
import time
from typing import Any, Dict, Optional

from fastapi import Request
from sqlalchemy.orm import Session

from admin.schemas.qa_traces import QATraceCreate
from admin.services.qa_trace_service import qa_trace_service
from core import get_logger
from core.redaction import redact_prompt_text, redact_structure, redact_text
from services.scope_contract import SearchTarget


_runtime_logger = get_logger()
_METRICS_LOCK = threading.Lock()
_DIAGNOSTIC_METRICS: Dict[str, Any] = {
    "diagnostic_trace_drop_count": 0,
    "last_dropped_trace_id": None,
    "last_drop_error": None,
}


def get_diagnostic_trace_metrics() -> Dict[str, Any]:
    """Return a copy of non-secret diagnostic trace drop observability metrics."""
    with _METRICS_LOCK:
        return dict(_DIAGNOSTIC_METRICS)


def reset_diagnostic_trace_metrics_for_test() -> None:
    """Reset diagnostic trace metrics in isolated unit tests."""
    with _METRICS_LOCK:
        _DIAGNOSTIC_METRICS["diagnostic_trace_drop_count"] = 0
        _DIAGNOSTIC_METRICS["last_dropped_trace_id"] = None
        _DIAGNOSTIC_METRICS["last_drop_error"] = None


def _scope_snapshot(scope: Optional[SearchTarget]) -> Optional[Dict[str, Any]]:
    """Build non-secret request scope snapshot for diagnostic trace review."""
    if scope is None:
        return None
    return {
        "kb_ids": list(scope.kb_ids or []),
        "document_ids": list(scope.document_ids or []),
        "tenant_id": scope.tenant_id,
        "project_id": scope.project_id,
    }


def record_qa_trace(
    db: Session,
    *,
    request: Request,
    operator_id: Optional[int],
    qa_type: str,
    question: str,
    top_k: int,
    started_at: float,
    result: Optional[Dict[str, Any]] = None,
    status: str = "success",
    error: Optional[str] = None,
    scope: Optional[SearchTarget] = None,
    max_attempts: int = 2,
) -> bool:
    trace_payload = (result or {}).get("trace") if isinstance(result, dict) else None
    citations = (result or {}).get("citations") if isinstance(result, dict) else []
    raw_answer = (
        (result or {}).get("answer")
        or (result or {}).get("final_conclusion")
        or (result or {}).get("summary")
        or ""
    )
    retrieval = trace_payload.get("retrieval") if isinstance(trace_payload, dict) else None
    generation = trace_payload.get("generation") if isinstance(trace_payload, dict) else None
    response = trace_payload.get("response") if isinstance(trace_payload, dict) else None
    model = generation.get("model") if isinstance(generation, dict) else None
    retrieval_count = (
        int((retrieval or {}).get("count") or len(citations or []))
        if isinstance(retrieval, dict)
        else len(citations or [])
    )

    scope_snapshot = _scope_snapshot(scope)
    if scope_snapshot is not None:
        if isinstance(retrieval, dict):
            retrieval = {**retrieval, "scope": retrieval.get("scope") or scope_snapshot}
        else:
            retrieval = {"scope": scope_snapshot}

    trace_id = getattr(request.state, "trace_id", None)
    redacted_question = redact_prompt_text(question or "")
    redacted_answer_preview = redact_prompt_text(str(raw_answer)[:1200]) if raw_answer else None
    redacted_retrieval = redact_structure(retrieval) if retrieval is not None else None
    redacted_generation = redact_structure(generation) if generation is not None else None
    redacted_response = redact_structure(response) if response is not None else None
    redacted_error = redact_text(error) if error is not None else None

    create_payload = QATraceCreate(
        trace_id=trace_id,
        qa_type=qa_type,
        status=status,
        question=redacted_question,
        operator_id=operator_id,
        tenant_id=scope.tenant_id if scope is not None else None,
        project_id=scope.project_id if scope is not None else None,
        kb_id=(scope.kb_ids[0] if scope.kb_ids else None) if scope is not None else None,
        model=model,
        top_k=top_k,
        latency_ms=int(round((time.perf_counter() - started_at) * 1000)),
        retrieval_count=retrieval_count,
        citation_count=len(citations or []),
        answer_preview=redacted_answer_preview,
        retrieval_snapshot=redacted_retrieval,
        generation_snapshot=redacted_generation,
        response_snapshot=redacted_response,
        error_message=redacted_error,
    )

    attempts = max(1, int(max_attempts or 2))
    last_err: Optional[str] = None
    for _ in range(attempts):
        try:
            created = qa_trace_service.create_trace(db, create_payload)
            if created is not None:
                return True
            last_err = "create_trace_returned_none"
        except Exception as exc:  # noqa: BLE001
            last_err = redact_text(str(exc)) or type(exc).__name__

    with _METRICS_LOCK:
        _DIAGNOSTIC_METRICS["diagnostic_trace_drop_count"] += 1
        _DIAGNOSTIC_METRICS["last_dropped_trace_id"] = trace_id
        _DIAGNOSTIC_METRICS["last_drop_error"] = last_err
        drop_count = _DIAGNOSTIC_METRICS["diagnostic_trace_drop_count"]

    _runtime_logger.warning(
        "DIAGNOSTIC_TRACE_DROPPED",
        context={
            "qa_type": qa_type,
            "drop_count": drop_count,
            "error": last_err,
        },
        trace_id=trace_id,
    )
    return False
