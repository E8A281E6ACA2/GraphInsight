"""Fail-closed same-TX audit ledger & consumer idempotency service (GI-WO-070.02)."""
from __future__ import annotations

import uuid
from datetime import UTC, datetime
from typing import Any, Callable, Dict, Optional

from sqlalchemy.dialects.postgresql import insert as pg_insert
from sqlalchemy.dialects.sqlite import insert as sqlite_insert
from sqlalchemy.orm import Session

from admin.models import AdminAuditEventConsumption, AdminAuditEventLedger
from core.redaction import redact_text, safe_json_dumps_redacted


def _dialect_insert(db: Session, model: Any):
    bind = db.get_bind()
    dialect = bind.dialect.name if bind is not None else "sqlite"
    if dialect == "postgresql":
        return pg_insert(model)
    return sqlite_insert(model)


def _clean_str(val: Optional[str], limit: int, *, structural: bool = False) -> Optional[str]:
    if val is None:
        return None
    s = str(val).strip()
    if not s:
        return None
    scrubbed = redact_text(s, structural=structural)
    if scrubbed is None:
        return None
    return scrubbed[:limit]


def record_audit_event_tx(
    db: Session,
    *,
    event_id: Optional[str],
    action: str,
    resource: str,
    outcome: str = "success",
    trace_id: Optional[str] = None,
    actor_id: Optional[int] = None,
    actor_subject: Optional[str] = None,
    actor_auth_version: Optional[int] = None,
    scope_type: str = "global",
    tenant_id: Optional[str] = None,
    project_id: Optional[str] = None,
    kb_id: Optional[str] = None,
    resource_id: Optional[str] = None,
    error_code: Optional[str] = None,
    source_plane: str = "python_worker",
    delivery_mode: str = "same_tx",
    details: Optional[Dict[str, Any]] = None,
    occurred_at: Optional[datetime] = None,
    before_insert_hook: Optional[Callable[[], None]] = None,
) -> bool:
    """
    Insert one redacted row into audit_event_ledger inside caller's transaction.
    Never calls db.commit(). Returns True if inserted, False if deduplicated on event_id.
    Raises on any DB or fault-hook error so the caller rolls back the business TX.
    """
    clean_event_id = _clean_str(event_id, 128, structural=True) or f"evt-{uuid.uuid4().hex}"
    clean_action = _clean_str(action, 100, structural=True) or "unknown_action"
    clean_resource = _clean_str(resource, 100, structural=True) or "unknown_resource"
    clean_outcome = (str(outcome or "success").strip() or "success")[:32]
    clean_scope_type = (str(scope_type or "global").strip() or "global")[:32]
    clean_source_plane = (str(source_plane or "python_worker").strip() or "python_worker")[:32]
    clean_delivery_mode = (str(delivery_mode or "same_tx").strip() or "same_tx")[:32]

    values: Dict[str, Any] = {
        "event_id": clean_event_id,
        "trace_id": _clean_str(trace_id, 100, structural=True),
        "actor_id": int(actor_id) if actor_id is not None else None,
        "actor_subject": _clean_str(actor_subject, 255, structural=False),
        "actor_auth_version": int(actor_auth_version) if actor_auth_version is not None else None,
        "scope_type": clean_scope_type,
        "tenant_id": _clean_str(tenant_id, 100, structural=True),
        "project_id": _clean_str(project_id, 100, structural=True),
        "kb_id": _clean_str(kb_id, 100, structural=True),
        "action": clean_action,
        "resource": clean_resource,
        "resource_id": _clean_str(resource_id, 128, structural=True),
        "outcome": clean_outcome,
        "error_code": _clean_str(error_code, 64, structural=True),
        "source_plane": clean_source_plane,
        "delivery_mode": clean_delivery_mode,
        "details_json": safe_json_dumps_redacted(details or {}),
    }
    if occurred_at is not None:
        ts = occurred_at.astimezone(UTC) if occurred_at.tzinfo is not None else occurred_at.replace(tzinfo=UTC)
        bind = db.get_bind()
        if bind is not None and bind.dialect.name == "sqlite":
            ts = ts.replace(tzinfo=None)
        values["occurred_at"] = ts

    if before_insert_hook is not None:
        before_insert_hook()

    stmt = (
        _dialect_insert(db, AdminAuditEventLedger)
        .values(**values)
        .on_conflict_do_nothing(index_elements=["event_id"])
        .returning(AdminAuditEventLedger.id)
    )
    inserted_id = db.execute(stmt).scalar_one_or_none()
    return inserted_id is not None


def claim_audit_event_consumption_tx(
    db: Session,
    *,
    consumer_id: str,
    event_id: str,
    outcome: str = "applied",
    effect_hash: Optional[str] = None,
) -> bool:
    """Atomically claim (consumer_id, event_id) in caller's transaction."""
    clean_consumer = _clean_str(consumer_id, 128, structural=True)
    clean_event = _clean_str(event_id, 128, structural=True)
    if not clean_consumer or not clean_event:
        raise ValueError("consumer_id and event_id are required")

    stmt = (
        _dialect_insert(db, AdminAuditEventConsumption)
        .values(
            consumer_id=clean_consumer,
            event_id=clean_event,
            outcome=(str(outcome or "applied").strip() or "applied")[:32],
            effect_hash=_clean_str(effect_hash, 64, structural=True),
        )
        .on_conflict_do_nothing(index_elements=["consumer_id", "event_id"])
        .returning(AdminAuditEventConsumption.id)
    )
    claimed_id = db.execute(stmt).scalar_one_or_none()
    return claimed_id is not None


def consume_audit_event_once(
    db: Session,
    *,
    consumer_id: str,
    event_id: str,
    apply_fn: Callable[[Session], Any],
    effect_hash: Optional[str] = None,
    commit: bool = True,
) -> bool:
    """Execute apply_fn at most once per (consumer_id, event_id) under a single TX."""
    try:
        claimed = claim_audit_event_consumption_tx(
            db,
            consumer_id=consumer_id,
            event_id=event_id,
            outcome="applied",
            effect_hash=effect_hash,
        )
        if not claimed:
            if commit:
                db.rollback()
            return False
        apply_fn(db)
        if commit:
            db.commit()
        return True
    except Exception:
        if commit:
            db.rollback()
        raise
