"""Separate-budget graceful Python worker drain & non-orphaning lease invalidation (GI-WO-090.02)."""
from __future__ import annotations

import os
import time
import uuid
from dataclasses import dataclass
from datetime import datetime, timezone
from typing import Any, Callable, Optional

from sqlalchemy.orm import Session

from admin.database import SessionLocal
from admin.models import AdminJob, AdminJobTarget, AdminUser, DocQAGeneration
from admin.services.audit_ledger_service import record_audit_event_tx
from services import generation_service


def _env_float(name: str, default: float, minimum: float = 0.05) -> float:
    raw = os.getenv(name, "").strip()
    if not raw:
        return default
    try:
        return max(minimum, float(raw))
    except ValueError:
        return default


def _is_pg(db: Session) -> bool:
    bind = db.get_bind()
    return bind is not None and bind.dialect.name == "postgresql"


def _storage_now(db: Session) -> datetime:
    now_utc = datetime.now(timezone.utc)
    return now_utc if _is_pg(db) else now_utc.replace(tzinfo=None)


@dataclass(frozen=True)
class WorkerDrainReport:
    stopped_claims: bool
    joined: bool
    drain_timed_out: bool
    invalidated_jobs: int
    invalidated_targets: int
    invalidated_generations: int
    dependencies_closed_after_drain: bool
    elapsed_ms: float


def graceful_drain_worker_and_close(
    job_svc: Any,
    *,
    db: Optional[Session] = None,
    worker_drain_timeout: Optional[float] = None,
    worker_id: Optional[str] = None,
    invalidate_owned_leases: bool = False,
    close_dependencies_fn: Optional[Callable[[], None]] = None,
    trace_id: Optional[str] = None,
    system_principal_id: Optional[int] = None,
) -> WorkerDrainReport:
    """
    Execute Step 1 (stop claims + join within own worker_drain_timeout) ->
    Step 2 (if timed out or invalidate_owned_leases=True, non-orphaning Stage 7/Stage 10 lock-ordered reset/failure) ->
    Step 3 (close_dependencies_fn strictly AFTER Steps 1 & 2).
    """
    started = time.perf_counter()
    timeout_sec = (
        max(0.01, float(worker_drain_timeout))
        if worker_drain_timeout is not None
        else _env_float("JOB_WORKER_DRAIN_TIMEOUT_SECONDS", 10.0, minimum=0.05)
    )

    joined = bool(job_svc.stop_background_worker_with_budget(timeout=timeout_sec))
    drain_timed_out = not joined
    invalidated_jobs = 0
    invalidated_targets = 0
    invalidated_generations = 0

    if drain_timed_out or invalidate_owned_leases:
        own_db = db is None
        session = SessionLocal() if own_db else db
        try:
            now_utc = datetime.now(timezone.utc)
            ts_now = _storage_now(session)
            target_wid = (worker_id or getattr(job_svc, "_worker_id", "") or "").strip()

            # Stage 7 strict lock order: admin_jobs (ORDER BY id ASC) -> admin_job_targets (ORDER BY kb_id ASC, doc_id ASC)
            job_q = (
                session.query(AdminJob)
                .filter(AdminJob.status == "running")
                .order_by(AdminJob.id.asc())
            )
            if target_wid:
                job_q = job_q.filter(AdminJob.claimed_by == target_wid)
            if _is_pg(session):
                job_q = job_q.populate_existing().with_for_update()
            running_jobs = job_q.all()

            target_q = (
                session.query(AdminJobTarget)
                .filter(AdminJobTarget.state == "running")
                .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc(), AdminJobTarget.id.asc())
            )
            if target_wid:
                target_q = target_q.filter(AdminJobTarget.claimed_by == target_wid)
            if _is_pg(session):
                target_q = target_q.populate_existing().with_for_update()
            running_targets = target_q.all()

            for tgt in running_targets:
                tgt.state = "pending"
                tgt.claim_epoch = int(tgt.claim_epoch or 0) + 1
                tgt.claimed_by = None
                tgt.claim_expires_at = None
                tgt.last_heartbeat_at = None
                tgt.started_at = None
                tgt.error_message = "DRAIN_TIMEOUT"
                tgt.updated_at = ts_now
                invalidated_targets += 1

            for job in running_jobs:
                job.status = "pending"
                job.claim_epoch = int(job.claim_epoch or 0) + 1
                job.claimed_by = None
                job.claim_expires_at = None
                job.last_heartbeat_at = None
                job.started_at = None
                job.version = int(job.version or 1) + 1
                job.error_message = "DRAIN_TIMEOUT"
                job.updated_at = ts_now
                invalidated_jobs += 1

            # Stage 10 strict lock order: admin_users ORDER BY id ASC -> docqa_generations ORDER BY generation_id ASC
            cand_q = session.query(DocQAGeneration.principal_id).filter(
                DocQAGeneration.state.in_(("accepted", "running"))
            )
            if target_wid:
                cand_q = cand_q.filter(DocQAGeneration.claimed_by == target_wid)
            principal_ids = sorted({int(r[0]) for r in cand_q.all() if r[0] is not None})
            if principal_ids:
                uq = (
                    session.query(AdminUser)
                    .filter(AdminUser.id.in_(principal_ids))
                    .order_by(AdminUser.id.asc())
                )
                if _is_pg(session):
                    uq = uq.populate_existing().with_for_update()
                uq.all()

            gq = (
                session.query(DocQAGeneration)
                .filter(DocQAGeneration.state.in_(("accepted", "running")))
                .order_by(DocQAGeneration.generation_id.asc())
            )
            if target_wid:
                gq = gq.filter(DocQAGeneration.claimed_by == target_wid)
            if _is_pg(session):
                gq = gq.populate_existing().with_for_update()
            gens = gq.all()

            for gen in gens:
                if str(gen.state) == "running":
                    terminated = generation_service._terminate_locked_gen_with_failure(
                        session,
                        gen,
                        now_utc,
                        error_code="GENERATION_LOST",
                        error_message="worker drain timeout",
                    )
                    gen.claimed_by = None
                    gen.lease_expires_at = None
                    if terminated:
                        invalidated_generations += 1
                elif str(gen.state) == "accepted":
                    gen.generation_epoch = int(gen.generation_epoch or 1) + 1
                    gen.claimed_by = None
                    gen.lease_expires_at = None
                    gen.updated_at = ts_now
                    invalidated_generations += 1

            record_audit_event_tx(
                session,
                event_id=f"ops_drain:{uuid.uuid4().hex}",
                action="ops_worker_drain_fenced",
                resource="worker_pool",
                resource_id=target_wid or "default",
                outcome="success",
                error_code="DRAIN_TIMEOUT" if drain_timed_out else None,
                trace_id=trace_id,
                actor_id=system_principal_id,
                scope_type="system",
                source_plane="python_worker",
                delivery_mode="same_tx",
                details={
                    "joined": joined,
                    "drain_timed_out": drain_timed_out,
                    "invalidated_jobs": invalidated_jobs,
                    "invalidated_targets": invalidated_targets,
                    "invalidated_generations": invalidated_generations,
                },
            )
            session.commit()
        except Exception:
            session.rollback()
            raise
        finally:
            if own_db:
                session.close()

    dependencies_closed_after_drain = False
    if close_dependencies_fn is not None:
        close_dependencies_fn()
        dependencies_closed_after_drain = True

    elapsed_ms = round((time.perf_counter() - started) * 1000.0, 2)
    return WorkerDrainReport(
        stopped_claims=True,
        joined=joined,
        drain_timed_out=drain_timed_out,
        invalidated_jobs=invalidated_jobs,
        invalidated_targets=invalidated_targets,
        invalidated_generations=invalidated_generations,
        dependencies_closed_after_drain=dependencies_closed_after_drain,
        elapsed_ms=elapsed_ms,
    )
