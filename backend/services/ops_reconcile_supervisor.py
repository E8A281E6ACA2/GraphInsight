"""Explicit, idempotent partial-failure reconciliation supervisor (GI-WO-090.03)."""
from __future__ import annotations

import uuid
from dataclasses import dataclass, field
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any, Callable, Dict, List, Optional

from sqlalchemy import text
from sqlalchemy.orm import Session

from admin.models import DocumentUploadStaging, PublicationManifest
from admin.services.audit_ledger_service import record_audit_event_tx
from admin.services.job_service import job_service
from services import generation_service, publication_service


@dataclass
class ReconciliationReport:
    stale_jobs_recovered: int = 0
    expired_targets_reclaimed: int = 0
    expired_generations_reaped: int = 0
    orphan_stagings_collected: int = 0
    gc_manifests_purged: int = 0
    gc_manifests_deferred: int = 0
    gc_deleter_calls: int = 0
    spill_replayed: int = 0
    alerts: List[Dict[str, Any]] = field(default_factory=list)


def _is_pg(db: Session) -> bool:
    bind = db.get_bind()
    return bind is not None and bind.dialect.name == "postgresql"


def _has_table(db: Session, table_name: str) -> bool:
    dialect = db.get_bind().dialect.name if db.get_bind() is not None else ""
    if dialect == "postgresql":
        return bool(
            db.execute(
                text(
                    "SELECT 1 FROM information_schema.tables "
                    "WHERE table_schema = ANY(current_schemas(false)) AND table_name = :t LIMIT 1"
                ),
                {"t": table_name},
            ).scalar()
        )
    return bool(
        db.execute(
            text("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = :t LIMIT 1"),
            {"t": table_name},
        ).scalar()
    )


def _now_utc(now_fn: Optional[Callable[[], datetime]]) -> datetime:
    dt = now_fn() if now_fn is not None else datetime.now(timezone.utc)
    if dt.tzinfo is None:
        return dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def _as_utc(dt: datetime) -> datetime:
    if dt.tzinfo is None:
        return dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def _storage_ts(db: Session, dt: datetime) -> datetime:
    utc_dt = _as_utc(dt)
    return utc_dt if _is_pg(db) else utc_dt.replace(tzinfo=None)


def _reconcile_orphan_stagings(
    db: Session,
    *,
    cleaner_id: str,
    staging_root: Path,
    limit: int,
    orphan_grace_seconds: int,
    now_fn: Optional[Callable[[], datetime]],
) -> int:
    if not _has_table(db, "document_upload_stagings"):
        return 0
    root_resolved = Path(staging_root).resolve()
    now_utc = _now_utc(now_fn)
    cutoff_utc = now_utc - timedelta(seconds=max(0, int(orphan_grace_seconds)))
    is_pg = _is_pg(db)

    q = (
        db.query(DocumentUploadStaging)
        .filter(DocumentUploadStaging.state.in_(("abandoned", "staged", "collectible")))
        .order_by(DocumentUploadStaging.staging_id.asc())
        .limit(max(1, int(limit)))
    )
    if is_pg:
        q = q.populate_existing().with_for_update()
    candidates = q.all()
    if not candidates:
        db.rollback()
        return 0

    collected = 0
    for row in candidates:
        state_val = str(row.state or "")
        if row.bound_doc_id is not None or state_val in {"bound", "collected"}:
            continue
        if state_val == "staged" and row.created_at is not None and _as_utc(row.created_at) > cutoff_utc:
            continue

        expected_epoch = int(row.state_epoch or 1)
        claim_epoch = expected_epoch + 1
        upd = db.execute(
            text(
                """
                UPDATE document_upload_stagings
                SET state = 'collectible',
                    state_epoch = :next_epoch,
                    cleaner_owner = :cleaner_id,
                    updated_at = :now_ts
                WHERE staging_id = :sid
                  AND state_epoch = :expected_epoch
                  AND state IN ('abandoned', 'staged', 'collectible')
                  AND bound_doc_id IS NULL
                """
            ),
            {
                "next_epoch": claim_epoch,
                "cleaner_id": cleaner_id,
                "now_ts": _storage_ts(db, now_utc),
                "sid": row.staging_id,
                "expected_epoch": expected_epoch,
            },
        )
        if int(upd.rowcount or 0) != 1:
            continue
        db.commit()

        # Re-verify file inside staging_root without allowing path traversal
        rel = str(row.staged_rel_path or "").strip()
        if rel:
            candidate_path = (root_resolved / rel).resolve()
            try:
                candidate_path.relative_to(root_resolved)
                if candidate_path.is_file():
                    candidate_path.unlink(missing_ok=True)
            except ValueError:
                pass

        done_upd = db.execute(
            text(
                """
                UPDATE document_upload_stagings
                SET state = 'collected',
                    state_epoch = :done_epoch,
                    updated_at = :now_ts
                WHERE staging_id = :sid
                  AND state = 'collectible'
                  AND state_epoch = :claim_epoch
                  AND cleaner_owner = :cleaner_id
                  AND bound_doc_id IS NULL
                """
            ),
            {
                "done_epoch": claim_epoch + 1,
                "now_ts": _storage_ts(db, now_utc),
                "sid": row.staging_id,
                "claim_epoch": claim_epoch,
                "cleaner_id": cleaner_id,
            },
        )
        if int(done_upd.rowcount or 0) == 1:
            collected += 1
        db.commit()
    return collected


def run_reconciliation_sweep(
    db: Session,
    *,
    cleaner_id: str,
    system_principal_id: int,
    system_auth_version: int,
    staging_root: Optional[Path] = None,
    deleters: Optional[Dict[str, Callable[[str], None]]] = None,
    spill_replay_fn: Optional[Callable[[], Dict[str, Any]]] = None,
    limit: int = 50,
    orphan_grace_seconds: int = 0,
    now_fn: Optional[Callable[[], datetime]] = None,
    trace_id: Optional[str] = None,
    emit_audit: bool = True,
) -> ReconciliationReport:
    """
    Explicitly invoked idempotent reconciliation sweep covering Stage 7 lease recovery,
    Stage 10 generation reaping, Stage 6 orphan staging hygiene, Stage 8 'retired'/'cleaning' GC,
    and optional Stage 11 spill replay. NEVER called implicitly during startup_event.
    """
    clean_id = str(cleaner_id or "").strip()
    if not clean_id:
        raise ValueError("cleaner_id is required")

    report = ReconciliationReport()

    # Step 1: Stage 7 lease recovery
    report.stale_jobs_recovered = int(job_service.recover_stale_running_jobs_once(db) or 0)
    report.expired_targets_reclaimed = int(job_service.reclaim_expired_targets_once(db) or 0)

    # Step 2: Stage 10 generation reaping
    if _has_table(db, "docqa_generations"):
        reaped = generation_service.reap_expired_generations_once(db, limit=limit, now_fn=now_fn)
        report.expired_generations_reaped = len(reaped)

    # Step 3: Stage 6 orphan staging hygiene
    if staging_root is not None:
        report.orphan_stagings_collected = _reconcile_orphan_stagings(
            db,
            cleaner_id=clean_id,
            staging_root=Path(staging_root),
            limit=limit,
            orphan_grace_seconds=orphan_grace_seconds,
            now_fn=now_fn,
        )

    # Step 4: Stage 8 multi-leg GC reconciliation across state IN ('retired', 'cleaning')
    if _has_table(db, "publication_manifests"):
        manifest_rows = (
            db.query(PublicationManifest)
            .filter(PublicationManifest.state.in_(("retired", "cleaning")))
            .order_by(PublicationManifest.manifest_id.asc())
            .limit(max(1, int(limit)))
            .all()
        )
        manifest_snapshot = [(str(m.manifest_id), str(m.state), bool(m.full_purged)) for m in manifest_rows]
        db.rollback()

        for mid, mstate, full_purged in manifest_snapshot:
            if full_purged:
                continue
            if mstate == "retired":
                claim_res = publication_service.claim_manifest_for_gc(
                    db, manifest_id=mid, cleaner_id=clean_id, now_fn=now_fn
                )
            elif mstate == "cleaning":
                claim_res = publication_service.resume_cleaning_manifest_for_gc(
                    db, manifest_id=mid, cleaner_id=clean_id, now_fn=now_fn
                )
            else:
                continue

            if not claim_res.get("claimed"):
                report.gc_manifests_deferred += 1
                report.alerts.append(
                    {
                        "manifest_id": mid,
                        "state": mstate,
                        "reason": claim_res.get("reason", "GC_DEFERRED"),
                    }
                )
                continue

            if deleters is None:
                report.gc_manifests_deferred += 1
                report.alerts.append(
                    {
                        "manifest_id": mid,
                        "state": "cleaning",
                        "reason": "DELETERS_NOT_PROVIDED",
                    }
                )
                continue

            try:
                gc_res = publication_service.reconcile_manifest_gc(
                    db,
                    manifest_id=mid,
                    cleaner_id=str(claim_res["cleaning_claimed_by"]),
                    cleaning_epoch=int(claim_res["cleaning_epoch"]),
                    deleters=deleters,
                    now_fn=now_fn,
                )
                report.gc_deleter_calls += int(gc_res.get("deleted_calls") or 0)
                if gc_res.get("full_purged"):
                    report.gc_manifests_purged += 1
                else:
                    report.gc_manifests_deferred += 1
            except Exception as exc:
                report.gc_manifests_deferred += 1
                report.alerts.append(
                    {
                        "manifest_id": mid,
                        "state": "cleaning",
                        "reason": f"GC_LEG_ERROR:{type(exc).__name__}",
                    }
                )

    # Step 5: Optional Stage 11 spill replay
    if spill_replay_fn is not None:
        replay_res = spill_replay_fn() or {}
        report.spill_replayed = int(replay_res.get("replayed_count", replay_res.get("ReplayedCount", 0)) or 0)

    # Step 6: Redacted summary audit
    if emit_audit:
        record_audit_event_tx(
            db,
            event_id=f"ops_reconcile:{uuid.uuid4().hex}",
            action="ops_reconcile_sweep",
            resource="ops_reconcile",
            resource_id=clean_id,
            outcome="success",
            trace_id=trace_id,
            actor_id=int(system_principal_id),
            actor_auth_version=int(system_auth_version),
            scope_type="system",
            source_plane="python_worker",
            delivery_mode="same_tx",
            details={
                "stale_jobs_recovered": report.stale_jobs_recovered,
                "expired_targets_reclaimed": report.expired_targets_reclaimed,
                "expired_generations_reaped": report.expired_generations_reaped,
                "orphan_stagings_collected": report.orphan_stagings_collected,
                "gc_manifests_purged": report.gc_manifests_purged,
                "gc_manifests_deferred": report.gc_manifests_deferred,
                "gc_deleter_calls": report.gc_deleter_calls,
                "spill_replayed": report.spill_replayed,
                "alert_count": len(report.alerts),
            },
        )
        db.commit()

    return report
