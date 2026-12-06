"""
任务中心服务（含 GI-WO-050.01/02 单调 fencing epoch、DB clock 严格租约、超时隔离与 frozen batch targets）
"""
from __future__ import annotations

import contextvars
import json
import os
import socket
import threading
import time
import uuid
from concurrent.futures import ThreadPoolExecutor, TimeoutError as FutureTimeoutError
from datetime import datetime, timedelta, timezone
from types import SimpleNamespace
from typing import Any, Callable, Dict, List, Optional, Tuple

from sqlalchemy import func, inspect, text
from sqlalchemy.orm import Session

from services.chunk_projection_state import aggregate_document_states, write_back_job_failure
from services.job_runtime import execute_job
from services.job_runtime import JobAuthorizationRevokedError
from services.ops_switchover_service import WriteFreezeUnavailableError, WriteFrozenError, assert_writers_allowed
from services.reindex_queue import (
    JOB_TYPE as REINDEX_CHUNKS_JOB_TYPE,
    OUTCOME_CREATED,
    OUTCOME_REJECTED,
    REJECT_REASON_RETRY_EXHAUSTED,
    audit_action_for_outcome,
    audit_details,
    enqueue_on_connection,
    targets_from_payload,
)
from services.scope_contract import normalize_scope_id
from ..crud import log_crud
from ..database import SessionLocal
from ..models import AdminJob, AdminJobTarget, AdminLog, KnowledgeBase
from ..schemas.jobs import (
    JobCreateRequest,
    JobItem,
    JobQuery,
    JobTargetItem,
    JobTargetSummary,
)
from ..schemas.logs import LogCreate
from core import BusinessException, NotFoundException, ValidationException, get_logger
from core.exceptions import ErrorCode, KnowledgeScopeError

logger = get_logger()

JOB_STATUS_PENDING = "pending"
JOB_STATUS_RUNNING = "running"
JOB_STATUS_SUCCEEDED = "succeeded"
JOB_STATUS_FAILED = "failed"
JOB_STATUS_CANCELLED = "cancelled"

ALLOWED_RETRY_FROM = {JOB_STATUS_FAILED, JOB_STATUS_CANCELLED}
ALLOWED_CANCEL_FROM = {JOB_STATUS_PENDING, JOB_STATUS_RUNNING}
SUPPORTED_JOB_TYPES = {"build_graph", "clear_kb", "reindex", "reindex_chunks", "import_mineru_bundle"}
RUNNABLE_JOB_TYPES = {"build_graph", "clear_kb", "reindex", "reindex_chunks", "import_mineru_bundle"}
KB_SCOPED_JOB_TYPES = {"build_graph", "clear_kb", "reindex_chunks", "import_mineru_bundle"}


def _env_int(name: str, default: int, minimum: int) -> int:
    raw = os.getenv(name)
    if raw is None:
        return default
    try:
        value = int(raw)
    except Exception:
        return default
    return max(value, minimum)


def _env_bool(name: str, default: bool) -> bool:
    raw = os.getenv(name)
    if raw is None:
        return default
    return raw.strip().lower() in {"1", "true", "yes", "on"}


JOB_EXECUTION_TIMEOUT_SECONDS = _env_int("JOB_EXECUTION_TIMEOUT_SECONDS", 600, 30)
JOB_HEARTBEAT_INTERVAL_SECONDS = _env_int("JOB_HEARTBEAT_INTERVAL_SECONDS", 10, 3)
JOB_AUTO_RETRY_ENABLED = _env_bool("JOB_AUTO_RETRY_ENABLED", True)
JOB_AUTO_RETRY_BASE_DELAY_SECONDS = _env_int("JOB_AUTO_RETRY_BASE_DELAY_SECONDS", 10, 1)
JOB_AUTO_RETRY_MAX_DELAY_SECONDS = _env_int("JOB_AUTO_RETRY_MAX_DELAY_SECONDS", 300, 5)
JOB_WORKER_ENABLED = _env_bool("JOB_WORKER_ENABLED", True)
JOB_WORKER_POLL_INTERVAL_SECONDS = _env_int("JOB_WORKER_POLL_INTERVAL_SECONDS", 2, 1)
JOB_WORKER_STOP_TIMEOUT_SECONDS = _env_int("JOB_WORKER_STOP_TIMEOUT_SECONDS", 5, 1)
JOB_WORKER_LEASE_SECONDS = _env_int("JOB_WORKER_LEASE_SECONDS", 30, 5)


class JobExecutionTimeoutError(TimeoutError):
    """任务执行超时"""


class JobLeaseLostError(RuntimeError):
    """Worker lost lease, fencing epoch, or was fenced off after cancel/timeout."""

    def __init__(self, message: str, *, error_code: str = "LEASE_LOST") -> None:
        super().__init__(message)
        self.error_code = error_code


def _to_json_text(payload: Optional[dict]) -> str:
    if payload is None:
        return "{}"
    return json.dumps(payload, ensure_ascii=False)


def _parse_json_text(value: Optional[str]) -> Optional[dict]:
    if not value:
        return None
    try:
        loaded = json.loads(value)
        return loaded if isinstance(loaded, dict) else {"raw": loaded}
    except Exception:
        return {"raw": value}


def _coerce_utc_aware(dt: datetime) -> datetime:
    if dt.tzinfo is None:
        return dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def _coerce_utc_naive(dt: datetime) -> datetime:
    if dt.tzinfo is not None:
        return dt.astimezone(timezone.utc).replace(tzinfo=None)
    return dt


def _format_utc_iso(dt: datetime) -> str:
    return _coerce_utc_naive(dt).isoformat() + "Z"


def _db_dialect(db: Any) -> str:
    try:
        bind = getattr(db, "bind", None)
        if bind is None and callable(getattr(db, "get_bind", None)):
            bind = db.get_bind()
        if bind is not None and getattr(bind, "dialect", None) is not None:
            return str(bind.dialect.name or "mock")
    except Exception:
        return "mock"
    return "mock"


def _is_pg(db: Any) -> bool:
    return _db_dialect(db) == "postgresql"


def _has_targets_table(db: Any) -> bool:
    try:
        bind = getattr(db, "bind", None)
        if bind is None and callable(getattr(db, "get_bind", None)):
            bind = db.get_bind()
        if bind is None:
            return False
        return bool(inspect(bind).has_table("admin_job_targets"))
    except Exception:
        return False


def _normalize_doc_ids_list(raw: Any, *, allow_none: bool) -> Optional[List[str]]:
    if raw is None:
        if allow_none:
            return None
        raise ValidationException(
            "EMPTY_DOC_IDS_NOT_ALLOWED",
            error_code="INVALID_BODY",
            details={"reason": "EMPTY_DOC_IDS_NOT_ALLOWED"},
        )
    if not isinstance(raw, list):
        raise ValidationException(
            "doc_ids 必须是字符串数组",
            error_code="INVALID_BODY",
            details={"reason": "EMPTY_DOC_IDS_NOT_ALLOWED"},
        )
    seen: set[str] = set()
    normalized: List[str] = []
    for elem in raw:
        if not isinstance(elem, str):
            raise ValidationException(
                "doc_ids 元素必须是字符串",
                error_code="INVALID_BODY",
                details={"reason": "EMPTY_DOC_IDS_NOT_ALLOWED"},
            )
        trimmed = elem.strip()
        if not trimmed or trimmed in seen:
            continue
        seen.add(trimmed)
        normalized.append(trimmed)
    if not normalized:
        raise ValidationException(
            "EMPTY_DOC_IDS_NOT_ALLOWED",
            error_code="INVALID_BODY",
            details={"reason": "EMPTY_DOC_IDS_NOT_ALLOWED"},
        )
    return normalized


def _target_to_item(target: AdminJobTarget) -> JobTargetItem:
    return JobTargetItem(
        id=int(target.id),
        job_id=int(target.job_id),
        kb_id=str(target.kb_id),
        doc_id=str(target.doc_id),
        state=str(target.state),
        claim_epoch=int(getattr(target, "claim_epoch", 0) or 0),
        attempt=int(getattr(target, "attempt", 0) or 0),
        claimed_by=getattr(target, "claimed_by", None),
        claim_expires_at=getattr(target, "claim_expires_at", None),
        last_heartbeat_at=getattr(target, "last_heartbeat_at", None),
        source_version=getattr(target, "source_version", None),
        delete_epoch=getattr(target, "delete_epoch", None),
        expected_current_version=getattr(target, "expected_current_version", None),
        publication_ref=getattr(target, "publication_ref", None),
        no_op=bool(getattr(target, "no_op", False)),
        result=_parse_json_text(getattr(target, "result", None)),
        error_message=getattr(target, "error_message", None),
        started_at=getattr(target, "started_at", None),
        finished_at=getattr(target, "finished_at", None),
        created_at=getattr(target, "created_at", None),
        updated_at=getattr(target, "updated_at", None),
    )


def _compute_target_summary(
    targets: List[AdminJobTarget],
    current_parent_status: str,
) -> Tuple[Dict[str, Any], str]:
    pending_ids: List[str] = []
    running_ids: List[str] = []
    succeeded_ids: List[str] = []
    failed_ids: List[str] = []
    cancelled_ids: List[str] = []
    skipped_noop_ids: List[str] = []
    no_op_count = 0

    for t in targets:
        doc_id = str(t.doc_id)
        st = str(t.state or JOB_STATUS_PENDING)
        is_noop = bool(getattr(t, "no_op", False))
        if st == JOB_STATUS_PENDING:
            pending_ids.append(doc_id)
        elif st == JOB_STATUS_RUNNING:
            running_ids.append(doc_id)
        elif st == JOB_STATUS_SUCCEEDED:
            succeeded_ids.append(doc_id)
            if is_noop:
                no_op_count += 1
                skipped_noop_ids.append(doc_id)
        elif st == JOB_STATUS_FAILED:
            failed_ids.append(doc_id)
        elif st == JOB_STATUS_CANCELLED:
            cancelled_ids.append(doc_id)

    total = len(targets)
    if pending_ids or running_ids:
        if (
            not running_ids
            and not succeeded_ids
            and not failed_ids
            and current_parent_status == JOB_STATUS_PENDING
        ):
            derived_status = JOB_STATUS_PENDING
        else:
            derived_status = JOB_STATUS_RUNNING
        outcome = "in_progress"
    elif failed_ids:
        derived_status = JOB_STATUS_FAILED
        outcome = "partial_success" if succeeded_ids else "failed"
    elif cancelled_ids:
        derived_status = JOB_STATUS_CANCELLED
        outcome = "partial_success" if succeeded_ids else "cancelled"
    else:
        derived_status = JOB_STATUS_SUCCEEDED
        outcome = "no_op" if (total > 0 and no_op_count == total) else "succeeded"

    summary = {
        "total": total,
        "pending": len(pending_ids),
        "running": len(running_ids),
        "succeeded": len(succeeded_ids),
        "failed": len(failed_ids),
        "cancelled": len(cancelled_ids),
        "no_op": no_op_count,
        "outcome": outcome,
        "pending_ids": pending_ids,
        "running_ids": running_ids,
        "succeeded_ids": succeeded_ids,
        "failed_ids": failed_ids,
        "cancelled_ids": cancelled_ids,
        "skipped_noop_ids": skipped_noop_ids,
    }
    return summary, derived_status


def _to_item(job: AdminJob, targets: Optional[List[AdminJobTarget]] = None) -> JobItem:
    parsed_result = _parse_json_text(job.result)
    target_items: Optional[List[JobTargetItem]] = None
    summary_model: Optional[JobTargetSummary] = None
    if targets:
        target_items = [_target_to_item(t) for t in targets]
        summary_dict, _ = _compute_target_summary(targets, str(job.status or JOB_STATUS_PENDING))
        summary_model = JobTargetSummary(**summary_dict)
    elif isinstance(parsed_result, dict) and isinstance(parsed_result.get("target_summary"), dict):
        try:
            summary_model = JobTargetSummary(**parsed_result["target_summary"])
        except Exception:
            summary_model = None

    return JobItem(
        id=job.id,
        job_type=job.job_type,
        status=job.status,
        tenant_id=job.tenant_id,
        project_id=job.project_id,
        kb_id=job.kb_id,
        payload=_parse_json_text(job.payload) or {},
        result=parsed_result,
        error_message=job.error_message,
        retry_count=job.retry_count or 0,
        max_retries=job.max_retries or 0,
        requested_by=job.requested_by,
        trace_id=job.trace_id,
        targets_hash=job.targets_hash,
        claim_epoch=int(getattr(job, "claim_epoch", 0) or 0),
        run_round=int(getattr(job, "run_round", 1) or 1),
        version=int(getattr(job, "version", 1) or 1),
        cancel_requested=bool(getattr(job, "cancel_requested", False)),
        targets=target_items,
        target_summary=summary_model,
        started_at=job.started_at,
        finished_at=job.finished_at,
        created_at=job.created_at,
        updated_at=job.updated_at,
    )


class JobService:
    def __init__(
        self,
        *,
        worker_id: Optional[str] = None,
        clock: Optional[Callable[[], datetime]] = None,
    ) -> None:
        self._worker_lock = threading.Lock()
        self._worker_stop_event = threading.Event()
        self._worker_wake_event = threading.Event()
        self._worker_thread: threading.Thread | None = None
        self._worker_id = (worker_id or "").strip() or self._build_worker_id()
        self._clock = clock
        self._pending_retry_versions: Dict[int, int] = {}
        self._pending_retry_lock = threading.Lock()

    def _build_worker_id(self) -> str:
        host = socket.gethostname().strip() or "localhost"
        pid = os.getpid()
        suffix = uuid.uuid4().hex[:8]
        return f"py-job-worker:{host}:{pid}:{suffix}"

    def _clock_now(self) -> datetime:
        if self._clock is not None:
            return _coerce_utc_aware(self._clock())
        return datetime.now(timezone.utc)

    def _clock_naive(self) -> datetime:
        return _coerce_utc_naive(self._clock_now())

    def _db_now_utc(self, db: Session) -> datetime:
        if _is_pg(db):
            val = db.execute(text("SELECT clock_timestamp() AT TIME ZONE 'UTC'")).scalar()
            if isinstance(val, datetime):
                return _coerce_utc_naive(val)
        return self._clock_naive()

    def _validate_kb_usable(self, db: Session, kb_id: str) -> None:
        """任务创建时的 KB 校验：必须存在（KB_NOT_FOUND/404）且为 active（KB_ARCHIVED/409）。"""
        row = db.query(KnowledgeBase).filter(KnowledgeBase.id == kb_id).first()
        if row is None:
            raise KnowledgeScopeError(
                ErrorCode.KB_NOT_FOUND,
                message=f"知识库不存在: {kb_id}",
                details={"kb_id": kb_id},
            )
        status = str(row.status or "").strip().lower()
        if status != "active":
            raise KnowledgeScopeError(
                ErrorCode.KB_ARCHIVED,
                message=f"知识库当前状态禁止创建该任务: {status}",
                details={"kb_id": kb_id, "status": status},
            )

    def _resolve_job_scope(
        self,
        db: Session,
        *,
        job_type: str,
        request: JobCreateRequest,
    ) -> tuple[Dict[str, str], Dict[str, Any]]:
        payload = dict(request.payload or {})
        scope: Dict[str, str] = {}
        for field in ("kb_id", "tenant_id", "project_id"):
            raw = payload.get(field) or getattr(request, field)
            scope[field] = normalize_scope_id(field, raw) or ""

        if job_type in KB_SCOPED_JOB_TYPES and not scope["kb_id"]:
            raise ValidationException(
                "任务缺少 kb_id 作用域",
                error_code=ErrorCode.KB_SCOPE_REQUIRED,
                details={"job_type": job_type},
            )
        if scope["kb_id"]:
            self._validate_kb_usable(db, scope["kb_id"])

        for field, value in scope.items():
            if value:
                payload[field] = value
        return scope, payload

    def create_job(
        self,
        db: Session,
        *,
        job_type: str,
        request: JobCreateRequest,
        requested_by: Optional[int],
        trace_id: Optional[str] = None,
    ) -> JobItem:
        assert_writers_allowed(db)
        if job_type not in SUPPORTED_JOB_TYPES:
            raise ValidationException(f"不支持的任务类型: {job_type}")
        if job_type == REINDEX_CHUNKS_JOB_TYPE:
            return self._create_reindex_chunks_job(
                db, request=request, requested_by=requested_by, trace_id=trace_id
            )
        try:
            scope, payload = self._resolve_job_scope(db, job_type=job_type, request=request)
            canonical_doc_ids: Optional[List[str]] = None
            if job_type == "build_graph" and "doc_ids" in payload:
                canonical_doc_ids = _normalize_doc_ids_list(payload.get("doc_ids"), allow_none=False)
                payload["doc_ids"] = canonical_doc_ids

            job = AdminJob(
                job_type=job_type,
                status=JOB_STATUS_PENDING,
                tenant_id=scope["tenant_id"] or None,
                project_id=scope["project_id"] or None,
                kb_id=scope["kb_id"] or None,
                payload=_to_json_text(payload),
                retry_count=0,
                max_retries=request.max_retries,
                requested_by=requested_by,
                trace_id=trace_id,
                claim_epoch=0,
                run_round=1,
                version=1,
                cancel_requested=False,
            )
            db.add(job)
            db.flush()

            created_targets: List[AdminJobTarget] = []
            if job_type == "build_graph" and canonical_doc_ids:
                for doc_id in canonical_doc_ids:
                    t = AdminJobTarget(
                        job_id=job.id,
                        kb_id=scope["kb_id"],
                        doc_id=doc_id,
                        state=JOB_STATUS_PENDING,
                        claim_epoch=0,
                        attempt=0,
                    )
                    db.add(t)
                    created_targets.append(t)

            db.commit()
            db.refresh(job)
            for t in created_targets:
                db.refresh(t)

            self._write_job_log(
                db,
                job=job,
                action="job_created",
                details={
                    "job_type": job.job_type,
                    "status": job.status,
                    "max_retries": job.max_retries,
                    "kb_id": job.kb_id,
                    "tenant_id": job.tenant_id,
                    "project_id": job.project_id,
                    "target_count": len(created_targets),
                },
            )
            return _to_item(job, targets=created_targets if created_targets else None)
        except (ValidationException, KnowledgeScopeError):
            db.rollback()
            raise
        except Exception as exc:
            db.rollback()
            logger.error(f"创建任务失败: {exc}", exc_info=True)
            raise BusinessException("创建任务失败")

    def add_job_targets(self, db: Session, job_id: int, doc_ids: List[str]) -> None:
        """Frozen batch contract (F-J04-02..04): post-create target set expansion is forbidden."""
        raise ValidationException(
            "JOB_TARGETS_FROZEN",
            error_code="INVALID_BODY",
            details={"job_id": job_id, "reason": "JOB_TARGETS_FROZEN"},
        )

    def _create_reindex_chunks_job(
        self,
        db: Session,
        *,
        request: JobCreateRequest,
        requested_by: Optional[int],
        trace_id: Optional[str],
    ) -> JobItem:
        scope, payload = self._resolve_job_scope(db, job_type=REINDEX_CHUNKS_JOB_TYPE, request=request)
        try:
            targets = targets_from_payload(payload)
        except ValueError as exc:
            db.rollback()
            raise ValidationException(
                str(exc),
                error_code=ErrorCode.REINDEX_SCOPE_REQUIRED,
                details={"job_type": REINDEX_CHUNKS_JOB_TYPE, "kb_id": scope["kb_id"]},
            ) from exc

        report = enqueue_on_connection(
            db.connection(),
            targets,
            source="admin_api",
            trace_id=trace_id or "",
            max_retries=request.max_retries,
        )
        entry = (report.get("jobs") or [{}])[0]
        child_job_id = entry.get("child_job_id")
        outcome = entry.get("outcome")
        detail = (report.get("rejected_detail") or [{}])[0]

        if outcome == OUTCOME_REJECTED:
            db.rollback()
            self._audit_reindex_rejected(
                db, job_id=child_job_id, requested_by=requested_by, detail=detail
            )
            raise BusinessException(
                "reindex_chunks 重试额度已用尽，需人工介入后再提交",
                error_code=ErrorCode.OPERATION_NOT_ALLOWED,
                details={
                    "child_job_id": child_job_id,
                    "kb_id": scope["kb_id"],
                    "targets_hash": detail.get("targets_hash"),
                    "reason": REJECT_REASON_RETRY_EXHAUSTED,
                    "retry_count": detail.get("retry_count"),
                    "max_retries": detail.get("max_retries"),
                },
            )
        if child_job_id is None:
            db.rollback()
            raise BusinessException(
                "reindex_chunks 入队异常：命中去重索引但读不到既有任务行",
                error_code=ErrorCode.OPERATION_FAILED,
                details={"kb_id": scope["kb_id"], "targets_hash": entry.get("targets_hash")},
            )

        db.commit()
        job = db.query(AdminJob).filter(AdminJob.id == child_job_id).first()
        if job is None:
            raise BusinessException(
                "reindex_chunks 入队后任务行读取失败",
                error_code=ErrorCode.OPERATION_FAILED,
                details={"child_job_id": child_job_id, "kb_id": scope["kb_id"]},
            )
        if requested_by is not None and job.requested_by is None:
            job.requested_by = requested_by
            db.commit()
            db.refresh(job)
        self._write_job_log(
            db,
            job=job,
            action=audit_action_for_outcome(outcome),
            details=audit_details(
                entry,
                job_type=job.job_type,
                kb_id=job.kb_id,
                status=job.status,
                source="admin_api",
                report=report,
            ),
        )
        return _to_item(job)

    def _audit_reindex_rejected(
        self, db: Session, *, job_id: Optional[int], requested_by: Optional[int], detail: Dict[str, Any]
    ) -> None:
        job = db.query(AdminJob).filter(AdminJob.id == job_id).first() if job_id else None
        if job is None:
            logger.warning("reindex 超限拒绝审计跳过：任务行不存在", context={"job_id": job_id})
            return
        if requested_by is not None and job.requested_by is None:
            job.requested_by = requested_by
            db.commit()
            db.refresh(job)
        self._write_job_log(
            db,
            job=job,
            action="kb_chunk_reindex_failed",
            status_value="failed",
            details={
                "job_type": job.job_type,
                "kb_id": job.kb_id,
                "reason": REJECT_REASON_RETRY_EXHAUSTED,
                "targets_hash": detail.get("targets_hash"),
                "retry_count": detail.get("retry_count"),
                "max_retries": detail.get("max_retries"),
                "chunk_ids": detail.get("chunk_ids"),
                "submit_source": "admin_api",
            },
            error_message="reindex_chunks 重试额度已用尽，拒绝再次入队（§16.3）",
        )

    def _write_back_terminal_failure(
        self, db: Session, *, job: AdminJob, error_code: Optional[str]
    ) -> None:
        if job.job_type != REINDEX_CHUNKS_JOB_TYPE:
            return
        payload = _parse_json_text(job.payload) or {}
        kb_id = str(payload.get("kb_id") or job.kb_id or "").strip()
        if not kb_id:
            logger.warning("作业终态父子回写缺少 kb_id，跳过", context={"job_id": job.id})
            return
        try:
            targets = targets_from_payload(payload)
        except ValueError as exc:
            logger.warning(
                "作业终态父子回写 payload 非法，跳过",
                context={"job_id": job.id, "error": str(exc)},
            )
            return
        keep_vector_untouched = error_code == ErrorCode.INDEX_UNAVAILABLE
        try:
            report = write_back_job_failure(
                kb_id, targets, keep_vector_untouched=keep_vector_untouched
            )
            document_states = (
                aggregate_document_states(kb_id, report["doc_ids"]) if report["doc_ids"] else []
            )
        except Exception as wb_exc:  # noqa: BLE001
            logger.error(
                "作业终态父子回写失败",
                context={"job_id": job.id, "kb_id": kb_id, "error": str(wb_exc)},
                exc_info=True,
            )
            return
        self._write_job_log(
            db,
            job=job,
            action="kb_chunk_reindex_failed",
            status_value="failed",
            details={
                "job_type": job.job_type,
                "kb_id": kb_id,
                "targets_hash": job.targets_hash,
                "targets": report["targets"],
                "updated": report["updated"],
                "current_moved": report["current_moved"],
                "keep_vector_untouched": keep_vector_untouched,
                "document_states": document_states[:20],
            },
            error_message=str(job.error_message or "")[:1000],
        )

    def should_auto_run(self, item: JobItem) -> bool:
        return item.job_type in RUNNABLE_JOB_TYPES and item.status == JOB_STATUS_PENDING

    def start_background_worker(self) -> None:
        if not JOB_WORKER_ENABLED:
            logger.info("后台任务 worker 已禁用（JOB_WORKER_ENABLED=false）")
            return

        with self._worker_lock:
            if self._worker_thread and self._worker_thread.is_alive():
                return
            self._worker_stop_event = threading.Event()
            self._worker_wake_event = threading.Event()
            self._worker_thread = threading.Thread(
                target=self._worker_loop,
                args=(self._worker_stop_event, self._worker_wake_event),
                daemon=True,
                name="admin-job-worker",
            )
            self._worker_thread.start()
        logger.info(
            "后台任务 worker 已启动",
            context={
                "enabled": True,
                "poll_interval_seconds": JOB_WORKER_POLL_INTERVAL_SECONDS,
            },
        )

    def stop_background_worker_with_budget(self, *, timeout: Optional[float] = None) -> bool:
        with self._worker_lock:
            thread = self._worker_thread
            stop_event = self._worker_stop_event
            wake_event = self._worker_wake_event
            self._worker_thread = None
        if not thread:
            return True
        stop_event.set()
        wake_event.set()
        budget = float(timeout) if timeout is not None else max(
            0.05, float(os.getenv("JOB_WORKER_DRAIN_TIMEOUT_SECONDS", str(JOB_WORKER_STOP_TIMEOUT_SECONDS)) or JOB_WORKER_STOP_TIMEOUT_SECONDS)
        )
        thread.join(timeout=max(0.01, budget))
        joined = not thread.is_alive()
        logger.info("后台任务 worker 已停止", context={"joined": joined, "timeout": budget})
        return joined

    def stop_background_worker(self) -> None:
        self.stop_background_worker_with_budget(timeout=JOB_WORKER_STOP_TIMEOUT_SECONDS)

    def wake_worker(self) -> bool:
        if JOB_WORKER_ENABLED:
            self.start_background_worker()
            with self._worker_lock:
                thread = self._worker_thread
                wake_event = self._worker_wake_event
            if thread and thread.is_alive():
                wake_event.set()
                return True

        thread = threading.Thread(
            target=self.run_next_pending_job_once,
            daemon=True,
            name="admin-job-worker-wake-once",
        )
        thread.start()
        return True

    def _worker_loop(self, stop_event: threading.Event, wake_event: threading.Event) -> None:
        while not stop_event.is_set():
            try:
                recovered_jobs = self.recover_stale_running_jobs_once()
                recovered_targets = self.reclaim_expired_targets_once()
                processed = self.run_next_pending_job_once()
            except Exception as exc:  # noqa: BLE001
                logger.error("后台任务 worker 轮询失败", context={"error": str(exc)}, exc_info=True)
                recovered_jobs = 0
                recovered_targets = 0
                processed = False
            if recovered_jobs > 0 or recovered_targets > 0 or processed:
                continue
            wake_event.wait(JOB_WORKER_POLL_INTERVAL_SECONDS)
            wake_event.clear()

    def recover_stale_running_jobs_once(self, db: Optional[Session] = None) -> int:
        own_db = db is None
        session = SessionLocal() if own_db else db
        try:
            dialect = _db_dialect(session)
            pending_logs: List[Tuple[Any, Dict[str, Any]]] = []
            if dialect == "postgresql":
                rows = session.execute(
                    text(
                        """
                        SELECT id, job_type, claimed_by, claim_epoch, tenant_id, requested_by, trace_id,
                               to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"') AS now_iso
                        FROM admin_jobs
                        WHERE status = 'running'
                          AND claim_expires_at IS NOT NULL
                          AND claim_expires_at <= clock_timestamp()
                        ORDER BY id ASC
                        LIMIT 20
                        FOR UPDATE SKIP LOCKED
                        """
                    )
                ).mappings().all()
                if not rows:
                    session.rollback()
                    return 0
                for row in rows:
                    now_iso = str(row["now_iso"] or _format_utc_iso(self._clock_now()))
                    expired_epoch = int(row["claim_epoch"] or 0)
                    prev_by = row["claimed_by"]
                    session.execute(
                        text(
                            """
                            UPDATE admin_jobs
                            SET status = 'pending',
                                started_at = NULL,
                                finished_at = NULL,
                                claimed_by = NULL,
                                claim_expires_at = NULL,
                                last_heartbeat_at = NULL,
                                version = COALESCE(version, 1) + 1,
                                error_message = :err_msg,
                                updated_at = clock_timestamp()
                            WHERE id = :job_id
                            """
                        ),
                        {
                            "job_id": int(row["id"]),
                            "err_msg": f"worker lease expired and job was re-queued at {now_iso}",
                        },
                    )
                    snap = SimpleNamespace(
                        id=int(row["id"]),
                        job_type=row["job_type"],
                        requested_by=row["requested_by"],
                        tenant_id=row["tenant_id"],
                        trace_id=row["trace_id"],
                    )
                    pending_logs.append(
                        (
                            snap,
                            {
                                "job_type": row["job_type"],
                                "previous_claimed_by": prev_by,
                                "expired_claim_epoch": expired_epoch,
                                "recovered_at": now_iso,
                            },
                        )
                    )
                session.commit()
            else:
                now = self._clock_naive()
                now_iso = _format_utc_iso(now)
                q = (
                    session.query(AdminJob)
                    .filter(
                        AdminJob.status == JOB_STATUS_RUNNING,
                        AdminJob.claim_expires_at.is_not(None),
                        AdminJob.claim_expires_at <= now,
                    )
                    .order_by(AdminJob.id.asc())
                    .limit(20)
                )
                rows = q.all()
                if not rows:
                    return 0
                for job in rows:
                    prev_by = job.claimed_by
                    expired_epoch = getattr(job, "claim_epoch", 0) or 0
                    job.status = JOB_STATUS_PENDING
                    job.started_at = None
                    job.finished_at = None
                    job.claimed_by = None
                    job.claim_expires_at = None
                    job.last_heartbeat_at = None
                    job.version = (getattr(job, "version", None) or 1) + 1
                    job.error_message = f"worker lease expired and job was re-queued at {now_iso}"
                    session.flush()
                    snap = SimpleNamespace(
                        id=job.id,
                        job_type=job.job_type,
                        requested_by=getattr(job, "requested_by", None),
                        tenant_id=getattr(job, "tenant_id", None),
                        trace_id=getattr(job, "trace_id", None),
                    )
                    pending_logs.append(
                        (
                            snap,
                            {
                                "job_type": job.job_type,
                                "previous_claimed_by": prev_by,
                                "expired_claim_epoch": expired_epoch,
                                "recovered_at": now_iso,
                            },
                        )
                    )
                session.commit()

            for snap, details in pending_logs:
                self._write_job_log(
                    session,
                    job=snap,
                    action="job_requeued_stale_lease",
                    status_value="success",
                    details=details,
                )
            recovered = len(pending_logs)
            if recovered > 0:
                logger.warning("检测到过期运行任务并已重新入队", context={"recovered_jobs": recovered})
            return recovered
        except Exception:
            session.rollback()
            raise
        finally:
            if own_db:
                session.close()

    def reclaim_expired_targets_once(self, db: Optional[Session] = None) -> int:
        own_db = db is None
        session = SessionLocal() if own_db else db
        try:
            dialect = _db_dialect(session)
            if dialect == "mock" or not _has_targets_table(session):
                return 0
            pending_logs: List[Tuple[Any, Dict[str, Any]]] = []
            if dialect == "postgresql":
                job_id_rows = session.execute(
                    text(
                        """
                        SELECT DISTINCT job_id
                        FROM admin_job_targets
                        WHERE state = 'running'
                          AND claim_expires_at IS NOT NULL
                          AND claim_expires_at <= clock_timestamp()
                        ORDER BY job_id ASC
                        LIMIT 20
                        """
                    )
                ).fetchall()
                if not job_id_rows:
                    session.rollback()
                    return 0
                for (jid,) in job_id_rows:
                    parent = session.execute(
                        text(
                            "SELECT id, job_type, tenant_id, requested_by, trace_id FROM admin_jobs WHERE id = :jid FOR UPDATE"
                        ),
                        {"jid": int(jid)},
                    ).mappings().first()
                    if parent is None:
                        continue
                    targets = session.execute(
                        text(
                            """
                            SELECT id, doc_id, claimed_by, claim_epoch, attempt
                            FROM admin_job_targets
                            WHERE job_id = :jid
                              AND state = 'running'
                              AND claim_expires_at IS NOT NULL
                              AND claim_expires_at <= clock_timestamp()
                            ORDER BY kb_id ASC, doc_id ASC
                            FOR UPDATE SKIP LOCKED
                            """
                        ),
                        {"jid": int(jid)},
                    ).mappings().all()
                    for tgt in targets:
                        session.execute(
                            text(
                                """
                                UPDATE admin_job_targets
                                SET state = 'pending',
                                    claimed_by = NULL,
                                    claim_expires_at = NULL,
                                    last_heartbeat_at = NULL,
                                    started_at = NULL,
                                    finished_at = NULL,
                                    error_message = 'worker target lease expired and re-queued',
                                    updated_at = clock_timestamp()
                                WHERE id = :tid
                                """
                            ),
                            {"tid": int(tgt["id"])},
                        )
                        snap = SimpleNamespace(
                            id=int(parent["id"]),
                            job_type=parent["job_type"],
                            requested_by=parent["requested_by"],
                            tenant_id=parent["tenant_id"],
                            trace_id=parent["trace_id"],
                        )
                        pending_logs.append(
                            (
                                snap,
                                {
                                    "job_type": parent["job_type"],
                                    "target_id": int(tgt["id"]),
                                    "doc_id": tgt["doc_id"],
                                    "previous_claimed_by": tgt["claimed_by"],
                                    "expired_claim_epoch": int(tgt["claim_epoch"] or 0),
                                    "attempt": int(tgt["attempt"] or 0),
                                },
                            )
                        )
                session.commit()
            else:
                now = self._clock_naive()
                job_id_rows = (
                    session.query(AdminJobTarget.job_id)
                    .filter(
                        AdminJobTarget.state == JOB_STATUS_RUNNING,
                        AdminJobTarget.claim_expires_at.is_not(None),
                        AdminJobTarget.claim_expires_at <= now,
                    )
                    .distinct()
                    .order_by(AdminJobTarget.job_id.asc())
                    .limit(20)
                    .all()
                )
                if not job_id_rows:
                    return 0
                for (jid,) in job_id_rows:
                    parent = session.query(AdminJob).filter(AdminJob.id == jid).first()
                    if parent is None:
                        continue
                    targets = (
                        session.query(AdminJobTarget)
                        .filter(
                            AdminJobTarget.job_id == jid,
                            AdminJobTarget.state == JOB_STATUS_RUNNING,
                            AdminJobTarget.claim_expires_at.is_not(None),
                            AdminJobTarget.claim_expires_at <= now,
                        )
                        .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
                        .all()
                    )
                    for tgt in targets:
                        prev_by = tgt.claimed_by
                        expired_epoch = tgt.claim_epoch or 0
                        tgt.state = JOB_STATUS_PENDING
                        tgt.claimed_by = None
                        tgt.claim_expires_at = None
                        tgt.last_heartbeat_at = None
                        tgt.started_at = None
                        tgt.finished_at = None
                        tgt.error_message = "worker target lease expired and re-queued"
                        tgt.updated_at = now
                        snap = SimpleNamespace(
                            id=parent.id,
                            job_type=parent.job_type,
                            requested_by=parent.requested_by,
                            tenant_id=parent.tenant_id,
                            trace_id=parent.trace_id,
                        )
                        pending_logs.append(
                            (
                                snap,
                                {
                                    "job_type": parent.job_type,
                                    "target_id": tgt.id,
                                    "doc_id": tgt.doc_id,
                                    "previous_claimed_by": prev_by,
                                    "expired_claim_epoch": expired_epoch,
                                    "attempt": tgt.attempt or 0,
                                },
                            )
                        )
                session.commit()

            for snap, details in pending_logs:
                self._write_job_log(
                    session,
                    job=snap,
                    action="job_target_requeued_stale_lease",
                    status_value="success",
                    details=details,
                )
            return len(pending_logs)
        except Exception:
            session.rollback()
            raise
        finally:
            if own_db:
                session.close()

    def run_next_pending_job_once(self) -> bool:
        db = SessionLocal()
        try:
            assert_writers_allowed(db)
            row = (
                db.query(AdminJob.id)
                .filter(
                    AdminJob.status == JOB_STATUS_PENDING,
                    AdminJob.cancel_requested == False,  # noqa: E712
                    AdminJob.job_type.in_(tuple(RUNNABLE_JOB_TYPES)),
                )
                .order_by(AdminJob.created_at.asc(), AdminJob.id.asc())
                .first()
            )
            if not row:
                return False
            job_id = int(row[0])
        finally:
            db.close()

        self.run_job(job_id)
        return True

    def claim_job(
        self,
        db: Session,
        job_id: Optional[int] = None,
        *,
        worker_id: Optional[str] = None,
        lease_seconds: Optional[int] = None,
    ) -> Optional[AdminJob]:
        assert_writers_allowed(db)
        wid = (worker_id or self._worker_id).strip()
        lease = max(1, int(lease_seconds if lease_seconds is not None else JOB_WORKER_LEASE_SECONDS))
        if _is_pg(db):
            if job_id is not None:
                row = db.execute(
                    text(
                        """
                        WITH candidate AS (
                            SELECT id
                            FROM admin_jobs
                            WHERE id = :job_id
                              AND status = 'pending'
                              AND cancel_requested = FALSE
                            FOR UPDATE SKIP LOCKED
                        )
                        UPDATE admin_jobs
                        SET status = 'running',
                            claim_epoch = COALESCE(claim_epoch, 0) + 1,
                            claimed_by = :worker_id,
                            claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'),
                            last_heartbeat_at = clock_timestamp(),
                            started_at = clock_timestamp(),
                            finished_at = NULL,
                            error_message = NULL,
                            version = COALESCE(version, 1) + 1,
                            updated_at = clock_timestamp()
                        FROM candidate
                        WHERE admin_jobs.id = candidate.id
                          AND admin_jobs.status = 'pending'
                          AND admin_jobs.cancel_requested = FALSE
                        RETURNING admin_jobs.id
                        """
                    ),
                    {"job_id": int(job_id), "worker_id": wid, "lease_seconds": float(lease)},
                ).scalar()
            else:
                row = db.execute(
                    text(
                        """
                        WITH candidate AS (
                            SELECT id
                            FROM admin_jobs
                            WHERE status = 'pending'
                              AND cancel_requested = FALSE
                              AND job_type IN ('build_graph', 'clear_kb', 'reindex', 'reindex_chunks', 'import_mineru_bundle')
                            ORDER BY created_at ASC, id ASC
                            LIMIT 1
                            FOR UPDATE SKIP LOCKED
                        )
                        UPDATE admin_jobs
                        SET status = 'running',
                            claim_epoch = COALESCE(claim_epoch, 0) + 1,
                            claimed_by = :worker_id,
                            claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'),
                            last_heartbeat_at = clock_timestamp(),
                            started_at = clock_timestamp(),
                            finished_at = NULL,
                            error_message = NULL,
                            version = COALESCE(version, 1) + 1,
                            updated_at = clock_timestamp()
                        FROM candidate
                        WHERE admin_jobs.id = candidate.id
                          AND admin_jobs.status = 'pending'
                          AND admin_jobs.cancel_requested = FALSE
                        RETURNING admin_jobs.id
                        """
                    ),
                    {"worker_id": wid, "lease_seconds": float(lease)},
                ).scalar()
            if not row:
                db.rollback()
                return None
            db.commit()
            db.expire_all()
            return db.query(AdminJob).filter(AdminJob.id == int(row)).first()

        now = self._clock_naive()
        expires = now + timedelta(seconds=lease)
        target_id = job_id
        if target_id is None:
            candidate = (
                db.query(AdminJob.id)
                .filter(
                    AdminJob.status == JOB_STATUS_PENDING,
                    AdminJob.cancel_requested == False,  # noqa: E712
                    AdminJob.job_type.in_(tuple(RUNNABLE_JOB_TYPES)),
                )
                .order_by(AdminJob.created_at.asc(), AdminJob.id.asc())
                .first()
            )
            if not candidate:
                return None
            target_id = int(candidate[0])

        claimed = (
            db.query(AdminJob)
            .filter(
                AdminJob.id == target_id,
                AdminJob.status == JOB_STATUS_PENDING,
                AdminJob.cancel_requested == False,  # noqa: E712
            )
            .update(
                {
                    AdminJob.status: JOB_STATUS_RUNNING,
                    AdminJob.claim_epoch: func.coalesce(AdminJob.claim_epoch, 0) + 1,
                    AdminJob.claimed_by: wid,
                    AdminJob.claim_expires_at: expires,
                    AdminJob.last_heartbeat_at: now,
                    AdminJob.started_at: now,
                    AdminJob.finished_at: None,
                    AdminJob.error_message: None,
                    AdminJob.version: func.coalesce(AdminJob.version, 1) + 1,
                    AdminJob.updated_at: now,
                },
                synchronize_session=False,
            )
        )
        if claimed != 1:
            db.rollback()
            return None
        db.commit()
        db.expire_all()
        return db.query(AdminJob).filter(AdminJob.id == target_id).first()

    def claim_job_target(
        self,
        db: Session,
        job_id: int,
        *,
        doc_id: Optional[str] = None,
        worker_id: Optional[str] = None,
        lease_seconds: Optional[int] = None,
    ) -> Optional[AdminJobTarget]:
        assert_writers_allowed(db)
        wid = (worker_id or self._worker_id).strip()
        lease = max(1, int(lease_seconds if lease_seconds is not None else JOB_WORKER_LEASE_SECONDS))
        if _is_pg(db):
            parent = db.execute(
                text("SELECT id, status, cancel_requested FROM admin_jobs WHERE id = :job_id FOR UPDATE"),
                {"job_id": int(job_id)},
            ).mappings().first()
            if (
                parent is None
                or parent["status"] not in {JOB_STATUS_PENDING, JOB_STATUS_RUNNING}
                or bool(parent["cancel_requested"])
            ):
                db.rollback()
                return None

            params: Dict[str, Any] = {
                "job_id": int(job_id),
                "worker_id": wid,
                "lease_seconds": float(lease),
            }
            doc_clause = ""
            if doc_id is not None:
                doc_clause = "AND doc_id = :doc_id"
                params["doc_id"] = doc_id.strip()

            tid = db.execute(
                text(
                    f"""
                    WITH candidate AS (
                        SELECT id
                        FROM admin_job_targets
                        WHERE job_id = :job_id
                          AND state = 'pending'
                          {doc_clause}
                        ORDER BY kb_id ASC, doc_id ASC
                        LIMIT 1
                        FOR UPDATE SKIP LOCKED
                    )
                    UPDATE admin_job_targets
                    SET state = 'running',
                        claim_epoch = COALESCE(claim_epoch, 0) + 1,
                        attempt = COALESCE(attempt, 0) + 1,
                        claimed_by = :worker_id,
                        claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'),
                        last_heartbeat_at = clock_timestamp(),
                        started_at = clock_timestamp(),
                        finished_at = NULL,
                        error_message = NULL,
                        updated_at = clock_timestamp()
                    FROM candidate
                    WHERE admin_job_targets.id = candidate.id
                      AND admin_job_targets.state = 'pending'
                    RETURNING admin_job_targets.id
                    """
                ),
                params,
            ).scalar()
            if not tid:
                db.rollback()
                return None
            db.commit()
            db.expire_all()
            return db.query(AdminJobTarget).filter(AdminJobTarget.id == int(tid)).first()

        # SQLite path: §P1a parent check then target conditional update
        parent = db.query(AdminJob).filter(AdminJob.id == job_id).first()
        if (
            parent is None
            or parent.status not in {JOB_STATUS_PENDING, JOB_STATUS_RUNNING}
            or bool(getattr(parent, "cancel_requested", False))
        ):
            db.rollback()
            return None

        now = self._clock_naive()
        expires = now + timedelta(seconds=lease)
        q = db.query(AdminJobTarget.id).filter(
            AdminJobTarget.job_id == job_id,
            AdminJobTarget.state == JOB_STATUS_PENDING,
        )
        if doc_id is not None:
            q = q.filter(AdminJobTarget.doc_id == doc_id.strip())
        candidate = q.order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc()).first()
        if not candidate:
            db.rollback()
            return None
        tid = int(candidate[0])
        claimed = (
            db.query(AdminJobTarget)
            .filter(AdminJobTarget.id == tid, AdminJobTarget.state == JOB_STATUS_PENDING)
            .update(
                {
                    AdminJobTarget.state: JOB_STATUS_RUNNING,
                    AdminJobTarget.claim_epoch: func.coalesce(AdminJobTarget.claim_epoch, 0) + 1,
                    AdminJobTarget.attempt: func.coalesce(AdminJobTarget.attempt, 0) + 1,
                    AdminJobTarget.claimed_by: wid,
                    AdminJobTarget.claim_expires_at: expires,
                    AdminJobTarget.last_heartbeat_at: now,
                    AdminJobTarget.started_at: now,
                    AdminJobTarget.finished_at: None,
                    AdminJobTarget.error_message: None,
                    AdminJobTarget.updated_at: now,
                },
                synchronize_session=False,
            )
        )
        if claimed != 1:
            db.rollback()
            return None
        db.commit()
        db.expire_all()
        return db.query(AdminJobTarget).filter(AdminJobTarget.id == tid).first()

    def renew_job_lease(
        self,
        db: Session,
        job_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        lease_seconds: Optional[int] = None,
    ) -> bool:
        assert_writers_allowed(db)
        lease = max(1, int(lease_seconds if lease_seconds is not None else JOB_WORKER_LEASE_SECONDS))
        if _is_pg(db):
            row = db.execute(
                text(
                    """
                    UPDATE admin_jobs
                    SET claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'),
                        last_heartbeat_at = clock_timestamp(),
                        updated_at = clock_timestamp()
                    WHERE id = :job_id
                      AND status = 'running'
                      AND cancel_requested = FALSE
                      AND claim_epoch = :claim_epoch
                      AND claimed_by = :worker_id
                      AND claim_expires_at IS NOT NULL
                      AND clock_timestamp() < claim_expires_at
                    RETURNING id
                    """
                ),
                {
                    "job_id": int(job_id),
                    "claim_epoch": int(claim_epoch),
                    "worker_id": worker_id,
                    "lease_seconds": float(lease),
                },
            ).scalar()
            if not row:
                db.rollback()
                return False
            db.commit()
            return True

        now = self._clock_naive()
        new_exp = now + timedelta(seconds=lease)
        updated = (
            db.query(AdminJob)
            .filter(
                AdminJob.id == job_id,
                AdminJob.status == JOB_STATUS_RUNNING,
                AdminJob.cancel_requested == False,  # noqa: E712
                AdminJob.claim_epoch == claim_epoch,
                AdminJob.claimed_by == worker_id,
                AdminJob.claim_expires_at.is_not(None),
                AdminJob.claim_expires_at > now,
            )
            .update(
                {
                    AdminJob.claim_expires_at: new_exp,
                    AdminJob.last_heartbeat_at: now,
                    AdminJob.updated_at: now,
                },
                synchronize_session=False,
            )
        )
        if updated != 1:
            db.rollback()
            return False
        db.commit()
        return True

    def renew_job_target_lease(
        self,
        db: Session,
        target_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        lease_seconds: Optional[int] = None,
    ) -> bool:
        assert_writers_allowed(db)
        lease = max(1, int(lease_seconds if lease_seconds is not None else JOB_WORKER_LEASE_SECONDS))
        if _is_pg(db):
            meta = db.execute(
                text("SELECT job_id FROM admin_job_targets WHERE id = :tid"),
                {"tid": int(target_id)},
            ).first()
            if not meta:
                db.rollback()
                return False
            parent = db.execute(
                text("SELECT status, cancel_requested FROM admin_jobs WHERE id = :jid FOR UPDATE"),
                {"jid": int(meta[0])},
            ).mappings().first()
            if (
                parent is None
                or parent["status"] not in {JOB_STATUS_PENDING, JOB_STATUS_RUNNING}
                or bool(parent["cancel_requested"])
            ):
                db.rollback()
                return False
            row = db.execute(
                text(
                    """
                    UPDATE admin_job_targets
                    SET claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'),
                        last_heartbeat_at = clock_timestamp(),
                        updated_at = clock_timestamp()
                    WHERE id = :target_id
                      AND state = 'running'
                      AND claim_epoch = :claim_epoch
                      AND claimed_by = :worker_id
                      AND claim_expires_at IS NOT NULL
                      AND clock_timestamp() < claim_expires_at
                    RETURNING id
                    """
                ),
                {
                    "target_id": int(target_id),
                    "claim_epoch": int(claim_epoch),
                    "worker_id": worker_id,
                    "lease_seconds": float(lease),
                },
            ).scalar()
            if not row:
                db.rollback()
                return False
            db.commit()
            return True

        tgt = db.query(AdminJobTarget).filter(AdminJobTarget.id == target_id).first()
        if not tgt:
            db.rollback()
            return False
        parent = db.query(AdminJob).filter(AdminJob.id == tgt.job_id).first()
        if (
            parent is None
            or parent.status not in {JOB_STATUS_PENDING, JOB_STATUS_RUNNING}
            or bool(getattr(parent, "cancel_requested", False))
        ):
            db.rollback()
            return False
        now = self._clock_naive()
        new_exp = now + timedelta(seconds=lease)
        updated = (
            db.query(AdminJobTarget)
            .filter(
                AdminJobTarget.id == target_id,
                AdminJobTarget.state == JOB_STATUS_RUNNING,
                AdminJobTarget.claim_epoch == claim_epoch,
                AdminJobTarget.claimed_by == worker_id,
                AdminJobTarget.claim_expires_at.is_not(None),
                AdminJobTarget.claim_expires_at > now,
            )
            .update(
                {
                    AdminJobTarget.claim_expires_at: new_exp,
                    AdminJobTarget.last_heartbeat_at: now,
                    AdminJobTarget.updated_at: now,
                },
                synchronize_session=False,
            )
        )
        if updated != 1:
            db.rollback()
            return False
        db.commit()
        return True

    def _finish_or_fail_job_fenced(
        self,
        db: Session,
        job_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        target_status: str,
        result: Dict[str, Any],
        error_message: Optional[str],
    ) -> bool:
        result_text = _to_json_text(result)
        truncated_err = error_message[:2000] if error_message is not None else None
        if _is_pg(db):
            row = db.execute(
                text(
                    """
                    UPDATE admin_jobs
                    SET status = :target_status,
                        result = :result_text,
                        error_message = :error_message,
                        claimed_by = NULL,
                        claim_expires_at = NULL,
                        last_heartbeat_at = clock_timestamp(),
                        finished_at = clock_timestamp(),
                        version = COALESCE(version, 1) + 1,
                        updated_at = clock_timestamp()
                    WHERE id = :job_id
                      AND status = 'running'
                      AND cancel_requested = FALSE
                      AND claim_epoch = :claim_epoch
                      AND claimed_by = :worker_id
                      AND claim_expires_at IS NOT NULL
                      AND clock_timestamp() < claim_expires_at
                    RETURNING id
                    """
                ),
                {
                    "job_id": int(job_id),
                    "target_status": target_status,
                    "result_text": result_text,
                    "error_message": truncated_err,
                    "claim_epoch": int(claim_epoch),
                    "worker_id": worker_id,
                },
            ).scalar()
            updated_ok = bool(row)
        else:
            now = self._clock_naive()
            updated = (
                db.query(AdminJob)
                .filter(
                    AdminJob.id == job_id,
                    AdminJob.status == JOB_STATUS_RUNNING,
                    AdminJob.cancel_requested == False,  # noqa: E712
                    AdminJob.claim_epoch == claim_epoch,
                    AdminJob.claimed_by == worker_id,
                    AdminJob.claim_expires_at.is_not(None),
                    AdminJob.claim_expires_at > now,
                )
                .update(
                    {
                        AdminJob.status: target_status,
                        AdminJob.result: result_text,
                        AdminJob.error_message: truncated_err,
                        AdminJob.claimed_by: None,
                        AdminJob.claim_expires_at: None,
                        AdminJob.last_heartbeat_at: now,
                        AdminJob.finished_at: now,
                        AdminJob.version: func.coalesce(AdminJob.version, 1) + 1,
                        AdminJob.updated_at: now,
                    },
                    synchronize_session=False,
                )
            )
            updated_ok = updated == 1

        if not updated_ok:
            db.rollback()
            existing = db.query(AdminJob).filter(AdminJob.id == job_id).first()
            if existing is not None:
                rej_action = (
                    "job_stale_finish_rejected"
                    if target_status == JOB_STATUS_SUCCEEDED
                    else "job_stale_failure_rejected"
                )
                self._write_job_log(
                    db,
                    job=existing,
                    action=rej_action,
                    status_value="failed",
                    details={
                        "job_type": existing.job_type,
                        "attempted_epoch": claim_epoch,
                        "attempted_worker": worker_id,
                        "current_status": existing.status,
                        "current_epoch": existing.claim_epoch,
                        "cancel_requested": bool(getattr(existing, "cancel_requested", False)),
                    },
                )
            return False

        db.commit()
        db.expire_all()
        return True

    def finish_job_fenced(
        self,
        db: Session,
        job_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        result: Dict[str, Any],
    ) -> bool:
        assert_writers_allowed(db)
        ok = self._finish_or_fail_job_fenced(
            db,
            job_id,
            claim_epoch=claim_epoch,
            worker_id=worker_id,
            target_status=JOB_STATUS_SUCCEEDED,
            result=result,
            error_message=None,
        )
        if not ok:
            return False
        latest = db.query(AdminJob).filter(AdminJob.id == job_id).first()
        if latest is not None:
            self._write_job_log(
                db,
                job=latest,
                action="job_succeeded",
                details={
                    "job_type": latest.job_type,
                    "status": latest.status,
                    "claim_epoch": latest.claim_epoch,
                    "runtime": result.get("runtime"),
                },
            )
        return True

    def fail_job_fenced(
        self,
        db: Session,
        job_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        error_message: str,
        result: Dict[str, Any],
    ) -> bool:
        assert_writers_allowed(db)
        ok = self._finish_or_fail_job_fenced(
            db,
            job_id,
            claim_epoch=claim_epoch,
            worker_id=worker_id,
            target_status=JOB_STATUS_FAILED,
            result=result,
            error_message=error_message,
        )
        if not ok:
            return False
        latest = db.query(AdminJob).filter(AdminJob.id == job_id).first()
        if latest is not None:
            self._write_job_log(
                db,
                job=latest,
                action="job_failed",
                status_value="failed",
                details={
                    "job_type": latest.job_type,
                    "status": latest.status,
                    "claim_epoch": latest.claim_epoch,
                    "error_type": result.get("error_type"),
                },
                error_message=error_message[:1000],
            )
        return True

    def _finish_or_fail_job_target_fenced(
        self,
        db: Session,
        target_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        target_state: str,
        result: Optional[Dict[str, Any]],
        error_message: Optional[str],
        no_op: bool = False,
        source_version: Optional[int] = None,
        delete_epoch: Optional[int] = None,
        expected_current_version: Optional[int] = None,
        publication_ref: Optional[str] = None,
    ) -> bool:
        res_text = _to_json_text(result) if result is not None else None
        err_text = error_message[:2000] if error_message is not None else None
        if _is_pg(db):
            meta = db.execute(
                text("SELECT job_id FROM admin_job_targets WHERE id = :tid"),
                {"tid": int(target_id)},
            ).first()
            if not meta:
                db.rollback()
                return False
            parent = db.execute(
                text("SELECT status, cancel_requested FROM admin_jobs WHERE id = :jid FOR UPDATE"),
                {"jid": int(meta[0])},
            ).mappings().first()
            if (
                parent is None
                or parent["status"] not in {JOB_STATUS_PENDING, JOB_STATUS_RUNNING}
                or bool(parent["cancel_requested"])
            ):
                db.rollback()
                return False
            row = db.execute(
                text(
                    """
                    UPDATE admin_job_targets
                    SET state = :target_state,
                        result = :result_text,
                        error_message = :error_message,
                        no_op = :no_op,
                        source_version = COALESCE(:source_version, source_version),
                        delete_epoch = COALESCE(:delete_epoch, delete_epoch),
                        expected_current_version = COALESCE(:expected_current_version, expected_current_version),
                        publication_ref = COALESCE(:publication_ref, publication_ref),
                        claimed_by = NULL,
                        claim_expires_at = NULL,
                        last_heartbeat_at = clock_timestamp(),
                        finished_at = clock_timestamp(),
                        updated_at = clock_timestamp()
                    WHERE id = :target_id
                      AND state = 'running'
                      AND claim_epoch = :claim_epoch
                      AND claimed_by = :worker_id
                      AND claim_expires_at IS NOT NULL
                      AND clock_timestamp() < claim_expires_at
                    RETURNING id
                    """
                ),
                {
                    "target_id": int(target_id),
                    "target_state": target_state,
                    "result_text": res_text,
                    "error_message": err_text,
                    "no_op": bool(no_op),
                    "source_version": source_version,
                    "delete_epoch": delete_epoch,
                    "expected_current_version": expected_current_version,
                    "publication_ref": publication_ref,
                    "claim_epoch": int(claim_epoch),
                    "worker_id": worker_id,
                },
            ).scalar()
            if not row:
                db.rollback()
                return False
            db.commit()
            db.expire_all()
            return True

        tgt = db.query(AdminJobTarget).filter(AdminJobTarget.id == target_id).first()
        if not tgt:
            db.rollback()
            return False
        parent = db.query(AdminJob).filter(AdminJob.id == tgt.job_id).first()
        if (
            parent is None
            or parent.status not in {JOB_STATUS_PENDING, JOB_STATUS_RUNNING}
            or bool(getattr(parent, "cancel_requested", False))
        ):
            db.rollback()
            return False
        now = self._clock_naive()
        values: Dict[Any, Any] = {
            AdminJobTarget.state: target_state,
            AdminJobTarget.result: res_text,
            AdminJobTarget.error_message: err_text,
            AdminJobTarget.no_op: bool(no_op),
            AdminJobTarget.claimed_by: None,
            AdminJobTarget.claim_expires_at: None,
            AdminJobTarget.last_heartbeat_at: now,
            AdminJobTarget.finished_at: now,
            AdminJobTarget.updated_at: now,
        }
        if source_version is not None:
            values[AdminJobTarget.source_version] = source_version
        if delete_epoch is not None:
            values[AdminJobTarget.delete_epoch] = delete_epoch
        if expected_current_version is not None:
            values[AdminJobTarget.expected_current_version] = expected_current_version
        if publication_ref is not None:
            values[AdminJobTarget.publication_ref] = publication_ref
        updated = (
            db.query(AdminJobTarget)
            .filter(
                AdminJobTarget.id == target_id,
                AdminJobTarget.state == JOB_STATUS_RUNNING,
                AdminJobTarget.claim_epoch == claim_epoch,
                AdminJobTarget.claimed_by == worker_id,
                AdminJobTarget.claim_expires_at.is_not(None),
                AdminJobTarget.claim_expires_at > now,
            )
            .update(values, synchronize_session=False)
        )
        if updated != 1:
            db.rollback()
            return False
        db.commit()
        db.expire_all()
        return True

    def finish_job_target_fenced(
        self,
        db: Session,
        target_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        result: Optional[Dict[str, Any]] = None,
        no_op: bool = False,
        source_version: Optional[int] = None,
        delete_epoch: Optional[int] = None,
        expected_current_version: Optional[int] = None,
        publication_ref: Optional[str] = None,
    ) -> bool:
        assert_writers_allowed(db)
        return self._finish_or_fail_job_target_fenced(
            db,
            target_id,
            claim_epoch=claim_epoch,
            worker_id=worker_id,
            target_state=JOB_STATUS_SUCCEEDED,
            result=result,
            error_message=None,
            no_op=no_op,
            source_version=source_version,
            delete_epoch=delete_epoch,
            expected_current_version=expected_current_version,
            publication_ref=publication_ref,
        )

    def fail_job_target_fenced(
        self,
        db: Session,
        target_id: int,
        *,
        claim_epoch: int,
        worker_id: str,
        error_message: str,
        result: Optional[Dict[str, Any]] = None,
    ) -> bool:
        assert_writers_allowed(db)
        return self._finish_or_fail_job_target_fenced(
            db,
            target_id,
            claim_epoch=claim_epoch,
            worker_id=worker_id,
            target_state=JOB_STATUS_FAILED,
            result=result,
            error_message=error_message,
            no_op=False,
        )

    def _aggregate_targets_in_tx(self, db: Session, job: AdminJob) -> Tuple[Optional[Dict[str, Any]], str]:
        q = (
            db.query(AdminJobTarget)
            .filter(AdminJobTarget.job_id == job.id)
            .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
        )
        if _is_pg(db):
            q = q.with_for_update()
        targets = q.all()
        if not targets:
            return None, str(job.status or JOB_STATUS_PENDING)

        summary, derived_status = _compute_target_summary(targets, str(job.status or JOB_STATUS_PENDING))
        existing_res = _parse_json_text(job.result) or {}
        existing_res["target_summary"] = summary
        existing_res["outcome"] = summary["outcome"]
        res_text = _to_json_text(existing_res)
        terminal = derived_status in {JOB_STATUS_SUCCEEDED, JOB_STATUS_FAILED, JOB_STATUS_CANCELLED}

        if _is_pg(db):
            db.execute(
                text(
                    """
                    UPDATE admin_jobs
                    SET status = :derived_status,
                        result = :result_text,
                        claimed_by = CASE WHEN :terminal THEN NULL ELSE claimed_by END,
                        claim_expires_at = CASE WHEN :terminal THEN NULL ELSE claim_expires_at END,
                        finished_at = CASE WHEN :terminal THEN COALESCE(finished_at, clock_timestamp()) ELSE NULL END,
                        last_heartbeat_at = CASE WHEN :terminal THEN clock_timestamp() ELSE last_heartbeat_at END,
                        version = COALESCE(version, 1) + 1,
                        updated_at = clock_timestamp()
                    WHERE id = :job_id
                    """
                ),
                {
                    "job_id": int(job.id),
                    "derived_status": derived_status,
                    "result_text": res_text,
                    "terminal": terminal,
                },
            )
            db.expire(job)
        else:
            now = self._clock_naive()
            job.status = derived_status
            job.result = res_text
            if terminal:
                job.claimed_by = None
                job.claim_expires_at = None
                job.finished_at = job.finished_at or now
                job.last_heartbeat_at = now
            else:
                job.finished_at = None
            job.version = (job.version or 1) + 1
            job.updated_at = now
            db.flush()
        return summary, derived_status

    def aggregate_job_targets(self, db: Session, job_id: int, *, commit: bool = True) -> Optional[AdminJob]:
        assert_writers_allowed(db)
        q = db.query(AdminJob).filter(AdminJob.id == job_id)
        if _is_pg(db):
            q = q.with_for_update()
        job = q.first()
        if job is None:
            if commit:
                db.rollback()
            return None
        self._aggregate_targets_in_tx(db, job)
        if commit:
            db.commit()
            db.expire_all()
            job = db.query(AdminJob).filter(AdminJob.id == job_id).first()
        return job

    def _write_job_log(
        self,
        db: Session,
        *,
        job: Any,
        action: str,
        status_value: str = "success",
        details: Optional[Dict[str, Any]] = None,
        error_message: Optional[str] = None,
    ) -> None:
        try:
            log_crud.create(
                db,
                LogCreate(
                    user_id=getattr(job, "requested_by", None),
                    operator_id=getattr(job, "requested_by", None),
                    tenant_id=getattr(job, "tenant_id", None),
                    trace_id=getattr(job, "trace_id", None),
                    action=action,
                    resource="job",
                    resource_id=str(job.id),
                    details=details or {},
                    status=status_value,
                    error_message=error_message,
                ),
            )
        except Exception as exc:  # noqa: BLE001
            logger.warning(
                "写入任务审计日志失败",
                context={"job_id": job.id, "action": action, "error": str(exc)},
            )

    def _compute_backoff_delay(self, retry_attempt: int) -> int:
        raw = JOB_AUTO_RETRY_BASE_DELAY_SECONDS * (2 ** max(retry_attempt - 1, 0))
        return min(raw, JOB_AUTO_RETRY_MAX_DELAY_SECONDS)

    def _schedule_retry(
        self,
        job_id: int,
        retry_attempt: int,
        delay_seconds: int,
        expected_version: Optional[int] = None,
    ) -> None:
        with self._pending_retry_lock:
            captured_version = self._pending_retry_versions.pop(job_id, expected_version)

        def _runner() -> None:
            if delay_seconds > 0:
                time.sleep(delay_seconds)

            db = SessionLocal()
            try:
                q = db.query(AdminJob).filter(AdminJob.id == job_id)
                if _is_pg(db):
                    q = q.with_for_update()
                row = q.first()
                if not row:
                    db.rollback()
                    return
                target_ver = captured_version if captured_version is not None else (row.version or 1)
                if (
                    row.status != JOB_STATUS_FAILED
                    or bool(getattr(row, "cancel_requested", False))
                    or (row.retry_count or 0) != retry_attempt
                    or (row.version or 1) != target_ver
                ):
                    db.rollback()
                    logger.info(
                        "自动重试 CAS 校验未命中，跳过",
                        context={
                            "job_id": job_id,
                            "status": row.status,
                            "cancel_requested": bool(getattr(row, "cancel_requested", False)),
                            "retry_count": row.retry_count,
                            "expected_retry": retry_attempt,
                            "version": row.version,
                            "expected_version": target_ver,
                        },
                    )
                    return

                # If target-backed, reopen failed targets ONLY while keeping succeeded targets & target epochs intact
                if _has_targets_table(db):
                    tgt_q = (
                        db.query(AdminJobTarget)
                        .filter(AdminJobTarget.job_id == job_id)
                        .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
                    )
                    if _is_pg(db):
                        tgt_q = tgt_q.with_for_update()
                    targets = tgt_q.all()
                else:
                    targets = []
                now = self._clock_naive()
                for tgt in targets:
                    if tgt.state == JOB_STATUS_FAILED:
                        tgt.state = JOB_STATUS_PENDING
                        tgt.claimed_by = None
                        tgt.claim_expires_at = None
                        tgt.last_heartbeat_at = None
                        tgt.started_at = None
                        tgt.finished_at = None
                        tgt.error_message = None
                        tgt.result = None
                        tgt.updated_at = now

                if _is_pg(db):
                    updated = db.execute(
                        text(
                            """
                            UPDATE admin_jobs
                            SET status = 'pending',
                                started_at = NULL,
                                finished_at = NULL,
                                error_message = NULL,
                                result = NULL,
                                claimed_by = NULL,
                                claim_expires_at = NULL,
                                last_heartbeat_at = NULL,
                                run_round = COALESCE(run_round, 1) + 1,
                                version = version + 1,
                                updated_at = clock_timestamp()
                            WHERE id = :job_id
                              AND status = 'failed'
                              AND cancel_requested = FALSE
                              AND retry_count = :retry_attempt
                              AND version = :expected_version
                            RETURNING id
                            """
                        ),
                        {
                            "job_id": int(job_id),
                            "retry_attempt": int(retry_attempt),
                            "expected_version": int(target_ver),
                        },
                    ).scalar()
                    if not updated:
                        db.rollback()
                        return
                else:
                    updated = (
                        db.query(AdminJob)
                        .filter(
                            AdminJob.id == job_id,
                            AdminJob.status == JOB_STATUS_FAILED,
                            AdminJob.cancel_requested == False,  # noqa: E712
                            AdminJob.retry_count == retry_attempt,
                            AdminJob.version == target_ver,
                        )
                        .update(
                            {
                                AdminJob.status: JOB_STATUS_PENDING,
                                AdminJob.started_at: None,
                                AdminJob.finished_at: None,
                                AdminJob.error_message: None,
                                AdminJob.result: None,
                                AdminJob.claimed_by: None,
                                AdminJob.claim_expires_at: None,
                                AdminJob.last_heartbeat_at: None,
                                AdminJob.run_round: func.coalesce(AdminJob.run_round, 1) + 1,
                                AdminJob.version: AdminJob.version + 1,
                                AdminJob.updated_at: now,
                            },
                            synchronize_session=False,
                        )
                    )
                    if updated != 1:
                        db.rollback()
                        return

                db.commit()
                db.expire_all()
                fresh = db.query(AdminJob).filter(AdminJob.id == job_id).first()
                if fresh is not None:
                    self._write_job_log(
                        db,
                        job=fresh,
                        action="job_retry_queued",
                        details={
                            "job_type": fresh.job_type,
                            "retry_attempt": retry_attempt,
                            "delay_seconds": delay_seconds,
                            "run_round": fresh.run_round,
                            "version": fresh.version,
                        },
                    )
            finally:
                db.close()

            if JOB_WORKER_ENABLED:
                self.wake_worker()
                return
            self.run_job(job_id)

        thread = threading.Thread(target=_runner, daemon=True, name=f"admin-job-retry-{job_id}")
        thread.start()

    def _plan_auto_retry_if_eligible(
        self,
        db: Session,
        *,
        job_id: int,
        error_type: str,
        error_message: str,
        is_non_retriable: bool,
    ) -> Optional[Tuple[int, int, int]]:
        q = db.query(AdminJob).filter(AdminJob.id == job_id)
        if _is_pg(db):
            q = q.with_for_update()
        failed = q.first()
        if (
            not failed
            or failed.status != JOB_STATUS_FAILED
            or bool(getattr(failed, "cancel_requested", False))
            or not JOB_AUTO_RETRY_ENABLED
            or failed.job_type not in RUNNABLE_JOB_TYPES
            or is_non_retriable
            or error_type == "ValidationException"
            or (failed.retry_count or 0) >= (failed.max_retries or 0)
        ):
            return None

        retry_attempt = (failed.retry_count or 0) + 1
        delay_seconds = self._compute_backoff_delay(retry_attempt)
        prev_version = int(failed.version or 1)
        new_version = prev_version + 1
        sched_msg = (
            f"{error_message[:800]} | 已计划自动重试({retry_attempt}/{failed.max_retries})，"
            f"{delay_seconds}s 后执行"
        )
        failed.retry_count = retry_attempt
        failed.error_message = sched_msg
        failed.version = new_version
        db.commit()
        db.refresh(failed)
        self._write_job_log(
            db,
            job=failed,
            action="job_retry_scheduled",
            details={
                "job_type": failed.job_type,
                "retry_attempt": retry_attempt,
                "max_retries": failed.max_retries,
                "delay_seconds": delay_seconds,
                "reason": error_type,
                "expected_version": new_version,
            },
        )
        return retry_attempt, delay_seconds, new_version

    def run_job(self, job_id: int) -> None:
        db = SessionLocal()
        started_monotonic: float | None = None
        claimed_epoch = 0
        try:
            assert_writers_allowed(db)
            job = self.claim_job(db, job_id=job_id, worker_id=self._worker_id)
            if not job:
                existing = db.query(AdminJob).filter(AdminJob.id == job_id).first()
                if not existing:
                    logger.warning("任务不存在，忽略执行", context={"job_id": job_id})
                else:
                    logger.info(
                        "任务状态非待执行或已被取消，忽略调度",
                        context={"job_id": job_id, "status": existing.status, "cancel_requested": bool(getattr(existing, "cancel_requested", False))},
                    )
                return

            claimed_epoch = int(getattr(job, "claim_epoch", 0) or 0)
            verify_checkpoint = lambda cp: self._verify_job_checkpoint(job, cp)
            verify_checkpoint("job_claim")

            self._write_job_log(
                db,
                job=job,
                action="job_started",
                details={
                    "job_type": job.job_type,
                    "status": job.status,
                    "claimed_by": self._worker_id,
                    "claim_epoch": claimed_epoch,
                },
            )
            started_monotonic = time.monotonic()

            target_count = (
                db.query(AdminJobTarget)
                .filter(AdminJobTarget.job_id == job_id)
                .count()
                if _has_targets_table(db)
                else 0
            )
            if target_count > 0:
                self._run_target_backed_job(
                    db,
                    job=job,
                    claim_epoch=claimed_epoch,
                    started_monotonic=started_monotonic,
                )
                return

            lease_lost_event = threading.Event()
            result = self._execute_job_logic_with_guardrails(
                job_id=job.id,
                claim_epoch=claimed_epoch,
                job_type=job.job_type,
                payload_text=job.payload,
                verify_checkpoint=verify_checkpoint,
                lease_lost_event=lease_lost_event,
            )
            if lease_lost_event.is_set():
                logger.warning(
                    "任务执行结束但租约已失效，放弃回写",
                    context={"job_id": job_id, "claim_epoch": claimed_epoch},
                )
                return

            duration_seconds = round(time.monotonic() - started_monotonic, 3)
            result.setdefault("runtime", {})
            result["runtime"].update(
                {
                    "duration_seconds": duration_seconds,
                    "timeout_seconds": JOB_EXECUTION_TIMEOUT_SECONDS,
                    "heartbeat_interval_seconds": JOB_HEARTBEAT_INTERVAL_SECONDS,
                }
            )

            db.expire_all()
            latest = db.query(AdminJob).filter(AdminJob.id == job_id).first()
            if not latest:
                logger.warning("任务执行完成但记录已丢失", context={"job_id": job_id})
                return
            if latest.status == JOB_STATUS_CANCELLED or bool(getattr(latest, "cancel_requested", False)):
                logger.info("任务已被取消，跳过成功状态回写", context={"job_id": job_id})
                return

            self._verify_job_checkpoint(latest, "job_pre_write")
            if lease_lost_event.is_set():
                logger.warning("pre_write 检查前租约失效，放弃回写", context={"job_id": job_id})
                return

            finished = self.finish_job_fenced(
                db,
                job_id,
                claim_epoch=claimed_epoch,
                worker_id=self._worker_id,
                result=result,
            )
            if not finished:
                logger.warning(
                    "fenced 完成 CAS 未命中，拒绝覆盖终态",
                    context={"job_id": job_id, "claim_epoch": claimed_epoch},
                )
        except (WriteFrozenError, WriteFreezeUnavailableError):
            db.rollback()
            raise
        except JobLeaseLostError as exc:
            db.rollback()
            logger.warning(
                "worker 租约或 fencing epoch 已失效，fail-closed 中止",
                context={"job_id": job_id, "claim_epoch": claimed_epoch, "error": str(exc)},
            )
        except Exception as exc:
            db.rollback()
            duration_seconds: float | None = None
            if started_monotonic is not None:
                duration_seconds = round(time.monotonic() - started_monotonic, 3)
            error_type = type(exc).__name__
            error_message = f"{error_type}: {str(exc)}"
            error_details = getattr(exc, "details", None)
            logger.error("后台任务执行失败", context={"job_id": job_id, "error": error_message}, exc_info=True)
            try:
                fail_payload = {
                    "job_id": job_id,
                    "error_type": error_type,
                    "error_code": getattr(exc, "error_code", None),
                    "reason_code": getattr(exc, "reason_code", None),
                    "error": str(exc),
                    "details": error_details,
                    "runtime": {
                        "duration_seconds": duration_seconds,
                        "timeout_seconds": JOB_EXECUTION_TIMEOUT_SECONDS,
                        "heartbeat_interval_seconds": JOB_HEARTBEAT_INTERVAL_SECONDS,
                    },
                }
                if claimed_epoch <= 0:
                    return
                recorded = self.fail_job_fenced(
                    db,
                    job_id,
                    claim_epoch=claimed_epoch,
                    worker_id=self._worker_id,
                    error_message=error_message,
                    result=fail_payload,
                )
                if not recorded:
                    logger.warning(
                        "fenced 失败回写 CAS 未命中，拒绝覆盖（可能已过期被接管或已取消）",
                        context={"job_id": job_id, "claim_epoch": claimed_epoch},
                    )
                    return

                plan = self._plan_auto_retry_if_eligible(
                    db,
                    job_id=job_id,
                    error_type=error_type,
                    error_message=error_message,
                    is_non_retriable=isinstance(exc, (JobAuthorizationRevokedError, JobLeaseLostError)),
                )
                if plan is not None:
                    retry_attempt, delay_seconds, expected_version = plan
                    with self._pending_retry_lock:
                        self._pending_retry_versions[job_id] = expected_version
                    self._schedule_retry(job_id, retry_attempt, delay_seconds)
                else:
                    failed_row = db.query(AdminJob).filter(AdminJob.id == job_id).first()
                    if failed_row is not None:
                        self._write_back_terminal_failure(
                            db, job=failed_row, error_code=getattr(exc, "error_code", None)
                        )
            except Exception as update_exc:  # noqa: BLE001
                db.rollback()
                logger.error(
                    "回写任务失败状态异常",
                    context={"job_id": job_id, "error": str(update_exc)},
                    exc_info=True,
                )
        finally:
            db.close()

    def _run_target_backed_job(
        self,
        db: Session,
        *,
        job: AdminJob,
        claim_epoch: int,
        started_monotonic: float,
    ) -> None:
        job_id = int(job.id)
        base_payload = _parse_json_text(job.payload) or {}
        lease_lost_event = threading.Event()
        stop_event = threading.Event()
        target_ref: Dict[str, Any] = {"target_id": None, "claim_epoch": 0}
        target_ref_lock = threading.Lock()
        heartbeat_thread = threading.Thread(
            target=self._heartbeat_loop,
            args=(job_id, claim_epoch, stop_event, lease_lost_event, target_ref, target_ref_lock),
            daemon=True,
            name=f"admin-job-heartbeat-{job_id}",
        )
        heartbeat_thread.start()
        non_retriable_exc: Optional[Exception] = None
        last_error_type = ""
        last_error_message = ""
        try:
            while not lease_lost_event.is_set():
                target = self.claim_job_target(db, job_id, worker_id=self._worker_id)
                if target is None:
                    break
                target_epoch = int(getattr(target, "claim_epoch", 0) or 0)
                with target_ref_lock:
                    target_ref["target_id"] = int(target.id)
                    target_ref["claim_epoch"] = target_epoch

                target_payload = dict(base_payload)
                target_payload["doc_ids"] = [target.doc_id]
                verify_cp = lambda cp: self._verify_job_checkpoint(job, cp)
                try:
                    res = self._execute_job_logic_with_guardrails(
                        job_id=job_id,
                        claim_epoch=claim_epoch,
                        job_type=job.job_type,
                        payload_text=_to_json_text(target_payload),
                        verify_checkpoint=verify_cp,
                        lease_lost_event=lease_lost_event,
                        manage_heartbeat=False,
                    )
                    if lease_lost_event.is_set():
                        break
                    self._verify_job_checkpoint(job, "job_pre_write")
                    if lease_lost_event.is_set():
                        break
                    ok = self.finish_job_target_fenced(
                        db,
                        int(target.id),
                        claim_epoch=target_epoch,
                        worker_id=self._worker_id,
                        result=res,
                        no_op=bool(res.get("no_op", False)),
                    )
                    if not ok:
                        lease_lost_event.set()
                        break
                except JobLeaseLostError:
                    lease_lost_event.set()
                    break
                except Exception as tgt_exc:
                    if lease_lost_event.is_set():
                        break
                    err_type = type(tgt_exc).__name__
                    err_msg = f"{err_type}: {str(tgt_exc)}"
                    last_error_type = err_type
                    last_error_message = err_msg
                    self.fail_job_target_fenced(
                        db,
                        int(target.id),
                        claim_epoch=target_epoch,
                        worker_id=self._worker_id,
                        error_message=err_msg,
                        result={"doc_id": target.doc_id, "error_type": err_type, "error": str(tgt_exc)},
                    )
                    if isinstance(tgt_exc, (JobAuthorizationRevokedError, ValidationException)):
                        non_retriable_exc = tgt_exc
                        break
                finally:
                    with target_ref_lock:
                        target_ref["target_id"] = None
                        target_ref["claim_epoch"] = 0
        finally:
            stop_event.set()
            heartbeat_thread.join(timeout=1)

        if lease_lost_event.is_set():
            logger.warning(
                "batch worker 租约失效，中止聚合与终态写入",
                context={"job_id": job_id, "claim_epoch": claim_epoch},
            )
            return

        agg_job = self.aggregate_job_targets(db, job_id, commit=True)
        if agg_job is None:
            return
        if agg_job.status == JOB_STATUS_SUCCEEDED:
            self._write_job_log(
                db,
                job=agg_job,
                action="job_succeeded",
                details={
                    "job_type": agg_job.job_type,
                    "status": agg_job.status,
                    "claim_epoch": agg_job.claim_epoch,
                    "duration_seconds": round(time.monotonic() - started_monotonic, 3),
                },
            )
            return
        if agg_job.status == JOB_STATUS_FAILED:
            err_msg = last_error_message or (agg_job.error_message or "target execution failed")
            self._write_job_log(
                db,
                job=agg_job,
                action="job_failed",
                status_value="failed",
                details={"job_type": agg_job.job_type, "status": agg_job.status},
                error_message=err_msg[:1000],
            )
            plan = self._plan_auto_retry_if_eligible(
                db,
                job_id=job_id,
                error_type=last_error_type or "TargetExecutionError",
                error_message=err_msg,
                is_non_retriable=non_retriable_exc is not None,
            )
            if plan is not None:
                retry_attempt, delay_seconds, expected_version = plan
                with self._pending_retry_lock:
                    self._pending_retry_versions[job_id] = expected_version
                self._schedule_retry(job_id, retry_attempt, delay_seconds)

    def _heartbeat_loop(
        self,
        job_id: int,
        claim_epoch: int,
        stop_event: threading.Event,
        lease_lost_event: threading.Event,
        target_ref: Optional[Dict[str, Any]] = None,
        target_ref_lock: Optional[threading.Lock] = None,
    ) -> None:
        while not stop_event.wait(JOB_HEARTBEAT_INTERVAL_SECONDS):
            hb_db = SessionLocal()
            try:
                ok = self.renew_job_lease(
                    hb_db,
                    job_id,
                    claim_epoch=claim_epoch,
                    worker_id=self._worker_id,
                    lease_seconds=JOB_WORKER_LEASE_SECONDS,
                )
                if not ok:
                    lease_lost_event.set()
                    return
                if target_ref is not None and target_ref_lock is not None:
                    with target_ref_lock:
                        tid = target_ref.get("target_id")
                        tepoch = int(target_ref.get("claim_epoch") or 0)
                    if tid is not None and tepoch > 0:
                        tgt_ok = self.renew_job_target_lease(
                            hb_db,
                            int(tid),
                            claim_epoch=tepoch,
                            worker_id=self._worker_id,
                            lease_seconds=JOB_WORKER_LEASE_SECONDS,
                        )
                        if not tgt_ok:
                            lease_lost_event.set()
                            return
            except Exception as exc:  # noqa: BLE001
                hb_db.rollback()
                logger.warning("任务心跳更新失败", context={"job_id": job_id, "error": str(exc)})
            finally:
                hb_db.close()

    def _verify_job_checkpoint(self, job: AdminJob, checkpoint: str) -> None:
        from api.internal_delegation import (
            DelegationVerificationError,
            call_go_delegation_verify,
            load_internal_auth_config,
        )

        job_type = str(getattr(job, "job_type", "") or "").strip()
        raw_plane = getattr(job, "execution_plane", None)
        plane = str(raw_plane if raw_plane is not None else "user").strip().lower() or "user"
        if plane not in {"user", "system"}:
            raise JobAuthorizationRevokedError(
                f"非法任务执行平面: {plane}",
                reason_code="INVALID_EXECUTION_PLANE",
            )
        if plane == "system" and job_type not in {"clear_kb", "reindex"}:
            raise JobAuthorizationRevokedError(
                f"job_type={job_type} 禁止在 system 平面执行",
                reason_code="INVALID_EXECUTION_PLANE",
            )

        cfg = load_internal_auth_config()
        if plane == "system" and not cfg.system_governance_enabled:
            raise JobAuthorizationRevokedError(
                "系统治理开关已关闭，禁止执行系统维护任务",
                reason_code="SYSTEM_GOVERNANCE_REVOKED",
            )
        if not cfg.enforce:
            return

        payload = _parse_json_text(getattr(job, "payload", None)) or {}
        kb_id = str(getattr(job, "kb_id", None) or payload.get("kb_id") or "").strip().lower()
        kb_ids = [kb_id] if kb_id else []
        tenant_id = str(getattr(job, "tenant_id", None) or payload.get("tenant_id") or "").strip()
        project_id = str(getattr(job, "project_id", None) or payload.get("project_id") or "").strip()
        trace_id = str(getattr(job, "trace_id", None) or f"job-{job.id}").strip()
        requested_by = getattr(job, "requested_by", None)
        requested_av = getattr(job, "requested_auth_version", None)

        if plane == "user":
            if not isinstance(requested_by, int) or isinstance(requested_by, bool) or requested_by < 1:
                raise JobAuthorizationRevokedError(
                    "用户平面任务缺少合法 requested_by，拒绝执行",
                    reason_code="USER_NOT_FOUND",
                )
            if not isinstance(requested_av, int) or isinstance(requested_av, bool) or requested_av < 1:
                raise JobAuthorizationRevokedError(
                    "用户平面任务缺少合法 requested_auth_version，拒绝执行",
                    reason_code="MISSING_AUTH_VERSION",
                )
            perm = {
                "build_graph": "graph:build",
                "reindex_chunks": "kb:write",
                "import_mineru_bundle": "kb:write",
                "clear_kb": "kb:delete",
                "reindex": "job:manage",
            }.get(job_type, "")
            uid_val: Optional[int] = int(requested_by)
            av_val: Optional[int] = int(requested_av)
            sub_val = ""
            actor_origin_uid = None
        else:
            perm = "system:cleanup:execute"
            uid_val = None
            av_val = None
            sub_val = "system:python-worker"
            actor_origin_uid = (
                int(requested_by)
                if isinstance(requested_by, int) and not isinstance(requested_by, bool) and requested_by >= 1
                else None
            )

        if not cfg.require_live_verify:
            return
        try:
            decision = call_go_delegation_verify(
                plane=plane,
                uid=uid_val,
                sub=sub_val,
                auth_version=av_val,
                perm=perm,
                kb_ids=kb_ids,
                tenant_id=tenant_id,
                project_id=project_id,
                actor_origin_uid=actor_origin_uid,
                job_id=int(job.id),
                checkpoint=checkpoint,
                trace_id=trace_id,
                caller_sub="system:python-worker",
            )
        except DelegationVerificationError as exc:
            raise JobAuthorizationRevokedError(
                f"任务校验服务不可用或凭证拒绝 ({checkpoint}): {exc.message}",
                reason_code=exc.error_code,
            ) from exc

        if decision.get("valid") is not True:
            reason_code = str(decision.get("error_code") or "AUTHORIZATION_REVOKED")
            raise JobAuthorizationRevokedError(
                f"任务委托已失效 ({checkpoint}): {reason_code} {decision.get('reason') or ''}",
                reason_code=reason_code,
            )

    def _execute_job_logic_with_guardrails(
        self,
        *,
        job_id: int,
        job_type: str,
        payload_text: Optional[str],
        claim_epoch: int = 0,
        verify_checkpoint: Optional[Callable[[str], None]] = None,
        lease_lost_event: Optional[threading.Event] = None,
        manage_heartbeat: bool = True,
    ) -> Dict[str, Any]:
        payload = _parse_json_text(payload_text) or {}
        lost_ev = lease_lost_event if lease_lost_event is not None else threading.Event()
        abandoned_ev = threading.Event()
        stop_event = threading.Event()
        heartbeat_thread: threading.Thread | None = None
        if manage_heartbeat:
            heartbeat_thread = threading.Thread(
                target=self._heartbeat_loop,
                args=(job_id, claim_epoch, stop_event, lost_ev),
                daemon=True,
                name=f"admin-job-heartbeat-{job_id}",
            )
            heartbeat_thread.start()

        def _guarded_checkpoint(cp: str) -> None:
            if lost_ev.is_set() or abandoned_ev.is_set():
                raise JobLeaseLostError(f"worker execution fenced off at checkpoint {cp}")
            if verify_checkpoint is not None:
                verify_checkpoint(cp)

        ctx = contextvars.copy_context()
        executor = ThreadPoolExecutor(max_workers=1, thread_name_prefix=f"admin-job-{job_id}")
        future = executor.submit(
            ctx.run,
            self._execute_job_logic,
            job_id=job_id,
            job_type=job_type,
            payload=payload,
            verify_checkpoint=_guarded_checkpoint,
        )
        try:
            return future.result(timeout=JOB_EXECUTION_TIMEOUT_SECONDS)
        except FutureTimeoutError as exc:
            # BLOCKER-7A-04: fence off the abandoned worker thread ONLY, leaving lost_ev
            # untouched so legitimate fail_job_fenced evaluates SQL CAS clock_timestamp() < claim_expires_at.
            abandoned_ev.set()
            future.cancel()
            raise JobExecutionTimeoutError(f"任务执行超时（>{JOB_EXECUTION_TIMEOUT_SECONDS}s）") from exc
        finally:
            stop_event.set()
            if heartbeat_thread is not None:
                heartbeat_thread.join(timeout=1)
            executor.shutdown(wait=False, cancel_futures=True)

    def _execute_job_logic(
        self,
        *,
        job_id: int,
        job_type: str,
        payload: Dict[str, Any],
        verify_checkpoint: Optional[Callable[[str], None]] = None,
    ) -> Dict[str, Any]:
        return execute_job(
            job_id=job_id,
            job_type=job_type,
            payload=payload,
            verify_checkpoint=verify_checkpoint,
        )

    def get_job_logs(
        self,
        db: Session,
        job_id: int,
        *,
        page: int = 1,
        page_size: int = 50,
    ) -> Tuple[List[Dict[str, Any]], int]:
        job = db.query(AdminJob).filter(AdminJob.id == job_id).first()
        if not job:
            raise NotFoundException("任务不存在")

        base_query = db.query(AdminLog).filter(
            AdminLog.resource == "job",
            AdminLog.resource_id == str(job_id),
        )
        total = base_query.count()
        offset = (page - 1) * page_size
        rows = (
            base_query.order_by(AdminLog.created_at.desc())
            .offset(offset)
            .limit(page_size)
            .all()
        )
        items = [
            {
                "id": row.id,
                "action": row.action,
                "status": row.status or "success",
                "error_message": row.error_message,
                "trace_id": row.trace_id,
                "operator_id": row.operator_id,
                "created_at": row.created_at,
                "details": _parse_json_text(row.details),
            }
            for row in rows
        ]
        return items, total

    def list_jobs(self, db: Session, query: JobQuery) -> Tuple[List[JobItem], int]:
        try:
            db_query = db.query(AdminJob)
            if query.job_type:
                db_query = db_query.filter(AdminJob.job_type == query.job_type)
            if query.status:
                db_query = db_query.filter(AdminJob.status == query.status)
            if query.tenant_id:
                db_query = db_query.filter(AdminJob.tenant_id == query.tenant_id)
            if query.project_id:
                db_query = db_query.filter(AdminJob.project_id == query.project_id)
            if query.kb_id:
                db_query = db_query.filter(AdminJob.kb_id == query.kb_id)

            total = db_query.count()
            offset = (query.page - 1) * query.page_size
            rows = (
                db_query.order_by(AdminJob.created_at.desc())
                .offset(offset)
                .limit(query.page_size)
                .all()
            )
            return [_to_item(row) for row in rows], total
        except Exception as exc:
            logger.error(f"查询任务列表失败: {exc}", exc_info=True)
            raise BusinessException("查询任务列表失败")

    def get_job(self, db: Session, job_id: int) -> JobItem:
        try:
            job = db.query(AdminJob).filter(AdminJob.id == job_id).first()
            if not job:
                raise NotFoundException("任务不存在")
            targets = (
                db.query(AdminJobTarget)
                .filter(AdminJobTarget.job_id == job_id)
                .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
                .all()
                if _has_targets_table(db)
                else []
            )
            return _to_item(job, targets=targets if targets else None)
        except NotFoundException:
            raise
        except Exception as exc:
            logger.error(f"查询任务详情失败: {exc}", exc_info=True)
            raise BusinessException("查询任务详情失败")

    def retry_job(
        self,
        db: Session,
        job_id: int,
        *,
        operator_id: Optional[int],
        trace_id: Optional[str],
        target_doc_ids: Optional[List[str]] = None,
    ) -> JobItem:
        assert_writers_allowed(db)
        try:
            q = db.query(AdminJob).filter(AdminJob.id == job_id)
            if _is_pg(db):
                q = q.with_for_update()
            job = q.first()
            if not job:
                raise NotFoundException("任务不存在")
            if str(getattr(job, "execution_plane", "user") or "user") == "system":
                raise ValidationException("系统维护任务禁止经用户入口重试")
            if job.status not in ALLOWED_RETRY_FROM:
                raise ValidationException("仅失败/已取消任务可重试")
            if (job.retry_count or 0) >= (job.max_retries or 0):
                raise ValidationException("任务已达到最大重试次数")

            if _has_targets_table(db):
                tq = (
                    db.query(AdminJobTarget)
                    .filter(AdminJobTarget.job_id == job_id)
                    .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
                )
                if _is_pg(db):
                    tq = tq.with_for_update()
                targets = tq.all()
            else:
                targets = []
            now = self._clock_naive()
            if targets:
                by_doc = {str(t.doc_id): t for t in targets}
                if target_doc_ids:
                    selected_ids = _normalize_doc_ids_list(target_doc_ids, allow_none=False) or []
                    to_reset: List[AdminJobTarget] = []
                    for doc_id in selected_ids:
                        t = by_doc.get(doc_id)
                        if t is None:
                            raise ValidationException(f"目标文档不属于该任务: {doc_id}")
                        if t.state not in ALLOWED_RETRY_FROM:
                            raise ValidationException(f"目标文档状态不允许重试: {doc_id}={t.state}")
                        to_reset.append(t)
                else:
                    to_reset = [t for t in targets if t.state in ALLOWED_RETRY_FROM]
                    if not to_reset:
                        raise ValidationException("没有可重试的失败或已取消目标")
                for t in to_reset:
                    t.state = JOB_STATUS_PENDING
                    t.claimed_by = None
                    t.claim_expires_at = None
                    t.last_heartbeat_at = None
                    t.started_at = None
                    t.finished_at = None
                    t.error_message = None
                    t.result = None
                    t.updated_at = now
            elif target_doc_ids:
                raise ValidationException("该任务不存在 frozen targets")

            job.retry_count = (job.retry_count or 0) + 1
            job.run_round = (getattr(job, "run_round", None) or 1) + 1
            job.version = (getattr(job, "version", None) or 1) + 1
            job.cancel_requested = False
            job.status = JOB_STATUS_PENDING
            job.error_message = None
            job.result = None
            job.started_at = None
            job.finished_at = None
            job.claimed_by = None
            job.claim_expires_at = None
            job.last_heartbeat_at = None
            job.requested_by = operator_id or job.requested_by
            job.trace_id = trace_id or job.trace_id
            job.updated_at = now
            db.commit()
            db.refresh(job)
            for t in targets:
                db.refresh(t)
            self._write_job_log(
                db,
                job=job,
                action="job_retry_submitted",
                details={
                    "job_type": job.job_type,
                    "retry_count": job.retry_count,
                    "max_retries": job.max_retries,
                    "run_round": job.run_round,
                    "version": job.version,
                    "operator_id": operator_id,
                    "target_doc_ids": target_doc_ids,
                },
            )
            return _to_item(job, targets=targets if targets else None)
        except (NotFoundException, ValidationException):
            db.rollback()
            raise
        except Exception as exc:
            db.rollback()
            logger.error(f"重试任务失败: {exc}", exc_info=True)
            raise BusinessException("重试任务失败")

    def cancel_job(
        self,
        db: Session,
        job_id: int,
        *,
        trace_id: Optional[str] = None,
        target_doc_ids: Optional[List[str]] = None,
    ) -> JobItem:
        assert_writers_allowed(db)
        try:
            q = db.query(AdminJob).filter(AdminJob.id == job_id)
            if _is_pg(db):
                q = q.with_for_update()
            job = q.first()
            if not job:
                raise NotFoundException("任务不存在")

            if _has_targets_table(db):
                tq = (
                    db.query(AdminJobTarget)
                    .filter(AdminJobTarget.job_id == job_id)
                    .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
                )
                if _is_pg(db):
                    tq = tq.with_for_update()
                targets = tq.all()
            else:
                targets = []
            now = self._clock_naive()

            if not target_doc_ids:
                if job.status == JOB_STATUS_CANCELLED:
                    db.rollback()
                    return _to_item(job, targets=targets if targets else None)
                if job.status not in ALLOWED_CANCEL_FROM:
                    raise ValidationException("当前任务状态不支持取消")

                job.cancel_requested = True
                job.trace_id = trace_id or job.trace_id
                if targets:
                    for t in targets:
                        if t.state in ALLOWED_CANCEL_FROM:
                            t.state = JOB_STATUS_CANCELLED
                            t.claimed_by = None
                            t.claim_expires_at = None
                            t.last_heartbeat_at = now
                            t.finished_at = t.finished_at or now
                            t.updated_at = now
                    job.claimed_by = None
                    job.claim_expires_at = None
                    self._aggregate_targets_in_tx(db, job)
                else:
                    job.status = JOB_STATUS_CANCELLED
                    job.finished_at = now
                    job.claimed_by = None
                    job.claim_expires_at = None
                    job.last_heartbeat_at = now
                    job.version = (getattr(job, "version", None) or 1) + 1
                    job.updated_at = now
            else:
                if not targets:
                    raise ValidationException("该任务不存在 frozen targets")
                by_doc = {str(t.doc_id): t for t in targets}
                selected_ids = _normalize_doc_ids_list(target_doc_ids, allow_none=False) or []
                requested_targets: List[AdminJobTarget] = []
                for doc_id in selected_ids:
                    t = by_doc.get(doc_id)
                    if t is None:
                        raise ValidationException(f"目标文档不属于该任务: {doc_id}")
                    requested_targets.append(t)

                # ADV-7A-01: if ALL requested targets are already cancelled, return idempotently
                if all(t.state == JOB_STATUS_CANCELLED for t in requested_targets):
                    db.rollback()
                    return _to_item(job, targets=targets)

                cancellable = [t for t in requested_targets if t.state in ALLOWED_CANCEL_FROM]
                if not cancellable:
                    raise ValidationException("请求的目标状态不支持取消")

                for t in cancellable:
                    t.state = JOB_STATUS_CANCELLED
                    t.claimed_by = None
                    t.claim_expires_at = None
                    t.last_heartbeat_at = now
                    t.finished_at = t.finished_at or now
                    t.updated_at = now

                remaining_active = any(t.state in ALLOWED_CANCEL_FROM for t in targets)
                if not remaining_active:
                    job.cancel_requested = True
                    job.claimed_by = None
                    job.claim_expires_at = None
                job.trace_id = trace_id or job.trace_id
                self._aggregate_targets_in_tx(db, job)

            db.commit()
            db.refresh(job)
            for t in targets:
                db.refresh(t)
            self._write_job_log(
                db,
                job=job,
                action="job_cancelled",
                details={
                    "job_type": job.job_type,
                    "status": job.status,
                    "target_doc_ids": target_doc_ids,
                    "cancel_requested": bool(job.cancel_requested),
                },
            )
            return _to_item(job, targets=targets if targets else None)
        except (NotFoundException, ValidationException):
            db.rollback()
            raise
        except Exception as exc:
            db.rollback()
            logger.error(f"取消任务失败: {exc}", exc_info=True)
            raise BusinessException("取消任务失败")


job_service = JobService()
