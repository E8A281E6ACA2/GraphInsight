"""Persistent DocQA generation lifecycle, persist-before-send replay, reaper & ReadSnapshot integration (GI-WO-060.01..06)."""
from __future__ import annotations

import hashlib
import json
import time
import uuid
from dataclasses import dataclass
from datetime import datetime, timedelta
from typing import Any, Callable, Dict, List, Optional, Sequence, Tuple

from sqlalchemy import text
from sqlalchemy.orm import Session

from admin.models import AdminUser, DocQAGeneration, DocQAStreamEvent, KnowledgeBase
from admin.services.audit_ledger_service import record_audit_event_tx
from services.ops_switchover_service import assert_writers_allowed
from services.publication_service import (
    AuthorizationRevokedError,
    IdempotencyConflictError,
    PublicationError,
    _as_utc,
    _db_clock,
    _is_pg,
    _storage_timestamp,
)
from services.read_snapshot import (
    ReadSnapshot,
    ReadSnapshotError,
    close_read_snapshot,
    open_read_snapshot,
    verify_read_snapshot_active,
)

NON_TERMINAL_STATES = frozenset({"accepted", "running"})
TERMINAL_STATES = frozenset({"completed", "failed", "cancelled"})
TERMINAL_EVENT_KINDS = frozenset({"completed", "failed", "cancelled"})
NON_TERMINAL_EVENT_KINDS = frozenset({"started", "text_delta", "citation"})
ALLOWED_EVENT_KINDS = TERMINAL_EVENT_KINDS | NON_TERMINAL_EVENT_KINDS


class GenerationError(PublicationError):
    """Base error for persistent DocQA generation lifecycle and SSE gates."""


class GenerationNotFoundError(GenerationError):
    def __init__(self, message: str = "generation not found") -> None:
        super().__init__("NOT_FOUND", message)


class GenerationForbiddenError(GenerationError):
    def __init__(self, message: str = "generation owned by another principal") -> None:
        super().__init__("FORBIDDEN", message)


class GenerationScopeError(GenerationError):
    def __init__(self, code: str = "SCOPE_INVALID", message: str = "invalid or cross-scope kb_id") -> None:
        super().__init__(code, message)


class GenerationLostError(GenerationError):
    def __init__(self, message: str = "generation epoch, owner, or lease expired/lost") -> None:
        super().__init__("GENERATION_LOST", message)


class StreamPersistError(GenerationError):
    def __init__(self, message: str = "failed to persist stream event before send") -> None:
        super().__init__("STREAM_PERSIST_FAILED", message)


class StreamExpiredError(GenerationError):
    def __init__(self, message: str = "generation stream retention expired or truncated") -> None:
        super().__init__("STREAM_EXPIRED", message)


class InvalidLastSeqError(GenerationError):
    def __init__(self, message: str = "invalid last_seq cursor") -> None:
        super().__init__("INVALID_LAST_SEQ", message)


class StreamIntegrityError(GenerationError):
    def __init__(self, message: str = "terminal generation missing persisted terminal stream event") -> None:
        super().__init__("STREAM_INTEGRITY_ERROR", message)


class SenderPermitCutoffError(GenerationError):
    def __init__(self, code: str = "SENDER_PERMIT_EXPIRED", message: str = "sender permit expired or revoked") -> None:
        super().__init__(code, message)


@dataclass(frozen=True)
class SenderPermit:
    principal_id: int
    auth_version: int
    generation_id: str
    generation_epoch: int
    issued_at: datetime
    deadline: datetime
    issued_monotonic: float
    deadline_monotonic: float
    evidence_manifest_digest: str = ""

    @classmethod
    def issue(
        cls,
        *,
        principal_id: int,
        auth_version: int,
        generation_id: str,
        generation_epoch: int,
        ttl_seconds: float,
        evidence_manifest_digest: str = "",
        now_utc: Optional[datetime] = None,
        monotonic_fn: Callable[[], float] = time.monotonic,
    ) -> "SenderPermit":
        issued = _as_utc(now_utc) if now_utc is not None else _as_utc(datetime.utcnow())
        ttl = max(0.001, float(ttl_seconds))
        mono_now = float(monotonic_fn())
        return cls(
            principal_id=int(principal_id),
            auth_version=int(auth_version),
            generation_id=str(generation_id),
            generation_epoch=int(generation_epoch),
            issued_at=issued,
            deadline=issued + timedelta(seconds=ttl),
            issued_monotonic=mono_now,
            deadline_monotonic=mono_now + ttl,
            evidence_manifest_digest=str(evidence_manifest_digest or ""),
        )

    def check(
        self,
        db: Optional[Session] = None,
        *,
        now_monotonic: Optional[float] = None,
        monotonic_fn: Callable[[], float] = time.monotonic,
    ) -> None:
        mono = float(monotonic_fn()) if now_monotonic is None else float(now_monotonic)
        if mono >= self.deadline_monotonic:
            raise SenderPermitCutoffError("SENDER_PERMIT_EXPIRED", "sender permit deadline reached")
        if db is not None:
            user = (
                db.query(AdminUser)
                .filter(AdminUser.id == int(self.principal_id))
                .populate_existing()
                .first()
            )
            if user is None or not bool(user.is_active) or int(user.auth_version or 1) != int(self.auth_version):
                raise AuthorizationRevokedError("principal inactive or auth_version revoked during sender permit check")
            gen = (
                db.query(DocQAGeneration)
                .filter(DocQAGeneration.generation_id == self.generation_id)
                .populate_existing()
                .first()
            )
            if gen is not None and gen.state == "failed" and gen.error_code == "AUTHORIZATION_REVOKED":
                raise AuthorizationRevokedError("generation already terminated for authorization revocation")


def normalize_idempotency_key(raw: Optional[str]) -> Optional[str]:
    cleaned = str(raw or "").strip()
    return cleaned if cleaned else None


def compute_request_fingerprint(
    *,
    kb_id: str,
    question: str,
    top_k: int = 5,
    reasoning_profile: Optional[str] = None,
    conversation_history: Optional[Sequence[Dict[str, Any]]] = None,
) -> str:
    payload = {
        "kb_id": str(kb_id or "").strip(),
        "question": str(question or "").strip(),
        "top_k": int(top_k),
        "reasoning_profile": str(reasoning_profile or "").strip(),
        "conversation_history": list(conversation_history or []),
    }
    encoded = json.dumps(payload, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode("utf-8")
    return hashlib.sha256(encoded).hexdigest()


def _lock_admin_user(db: Session, principal_id: int) -> Optional[AdminUser]:
    q = db.query(AdminUser).filter(AdminUser.id == int(principal_id)).order_by(AdminUser.id.asc())
    if _is_pg(db):
        q = q.populate_existing().with_for_update()
    return q.first()


def _lock_generation(db: Session, generation_id: str) -> Optional[DocQAGeneration]:
    q = (
        db.query(DocQAGeneration)
        .filter(DocQAGeneration.generation_id == str(generation_id))
        .order_by(DocQAGeneration.generation_id.asc())
    )
    if _is_pg(db):
        q = q.populate_existing().with_for_update()
    return q.first()


def _assert_user_active_auth(user: Optional[AdminUser], expected_auth_version: Optional[int]) -> AdminUser:
    if user is None or not bool(user.is_active):
        raise AuthorizationRevokedError("operator missing or inactive")
    if expected_auth_version is not None and int(user.auth_version or 1) != int(expected_auth_version):
        raise AuthorizationRevokedError(
            f"auth_version mismatch: db={user.auth_version} expected={expected_auth_version}"
        )
    return user


def _next_stream_seq(db: Session, stream_id: str) -> int:
    max_seq = db.execute(
        text("SELECT COALESCE(MAX(seq), 0) FROM docqa_stream_events WHERE stream_id = :sid"),
        {"sid": str(stream_id)},
    ).scalar()
    return int(max_seq or 0) + 1


def _has_terminal_event(db: Session, stream_id: str) -> bool:
    row = db.execute(
        text(
            "SELECT 1 FROM docqa_stream_events "
            "WHERE stream_id = :sid AND kind IN ('completed', 'failed', 'cancelled') LIMIT 1"
        ),
        {"sid": str(stream_id)},
    ).scalar()
    return bool(row)


def _gen_to_dict(gen: DocQAGeneration, *, replayed: bool = False) -> Dict[str, Any]:
    return {
        "generation_id": gen.generation_id,
        "stream_id": gen.stream_id,
        "parent_generation_id": gen.parent_generation_id,
        "attempt": int(gen.attempt),
        "is_regenerate": bool(gen.is_regenerate),
        "principal_id": int(gen.principal_id),
        "auth_version": int(gen.auth_version),
        "kb_id": gen.kb_id,
        "state": gen.state,
        "error_code": gen.error_code,
        "error_message": gen.error_message,
        "generation_epoch": int(gen.generation_epoch),
        "claimed_by": gen.claimed_by,
        "evidence_manifest_json": gen.evidence_manifest_json,
        "final_answer": gen.final_answer,
        "final_citations_json": gen.final_citations_json,
        "min_available_seq": int(gen.min_available_seq),
        "replayed": bool(replayed),
    }


def _event_to_dict(ev: DocQAStreamEvent) -> Dict[str, Any]:
    return {
        "id": int(ev.id) if ev.id is not None else None,
        "generation_id": ev.generation_id,
        "stream_id": ev.stream_id,
        "seq": int(ev.seq),
        "kind": ev.kind,
        "payload_json": ev.payload_json,
        "generation_epoch": int(ev.generation_epoch),
        "quarantined": bool(ev.quarantined),
    }


def _terminate_locked_gen_with_failure(
    db: Session,
    gen: DocQAGeneration,
    db_now: datetime,
    *,
    error_code: str,
    error_message: str,
    retention_ttl_seconds: int = 3600,
    quarantine_after_seq: Optional[int] = None,
) -> bool:
    """Strictly guard non-terminal states ('accepted', 'running') before failing + emitting single terminal event."""
    if quarantine_after_seq is not None:
        db.execute(
            text(
                "UPDATE docqa_stream_events SET quarantined = TRUE "
                "WHERE stream_id = :sid AND seq > :cutoff AND kind NOT IN ('completed','failed','cancelled')"
            ),
            {"sid": gen.stream_id, "cutoff": int(quarantine_after_seq)},
        )

    if gen.state not in NON_TERMINAL_STATES:
        return False

    gen.state = "failed"
    gen.error_code = str(error_code)
    gen.error_message = str(error_message)
    gen.generation_epoch = int(gen.generation_epoch or 0) + 1
    ts_now = _storage_timestamp(db, db_now)
    gen.finished_at = ts_now
    gen.updated_at = ts_now
    if gen.retention_until is None:
        gen.retention_until = _storage_timestamp(db, db_now + timedelta(seconds=max(1, int(retention_ttl_seconds))))
    db.flush()

    if not _has_terminal_event(db, gen.stream_id):
        seq = _next_stream_seq(db, gen.stream_id)
        ev = DocQAStreamEvent(
            generation_id=gen.generation_id,
            stream_id=gen.stream_id,
            seq=seq,
            kind="failed",
            payload_json=json.dumps({"error_code": str(error_code), "message": str(error_message)}, ensure_ascii=False),
            generation_epoch=int(gen.generation_epoch),
            quarantined=False,
        )
        db.add(ev)
        db.flush()
    term_action = "generation_revoked_terminated" if str(error_code) == "AUTHORIZATION_REVOKED" else "generation_reaped_failed"
    record_audit_event_tx(
        db,
        event_id=f"gen_term:{gen.generation_id}:{int(gen.generation_epoch)}",
        action=term_action,
        resource="docqa_generation",
        resource_id=gen.generation_id,
        outcome="success",
        error_code=str(error_code),
        trace_id=gen.trace_id,
        actor_id=int(gen.principal_id),
        actor_auth_version=int(gen.auth_version),
        scope_type="kb",
        tenant_id=gen.tenant_id,
        project_id=gen.project_id,
        kb_id=gen.kb_id,
        source_plane="python_worker",
        delivery_mode="same_tx",
        details={"generation_epoch": int(gen.generation_epoch), "reason": str(error_code)},
    )
    return True


def create_or_get_generation(
    db: Session,
    *,
    principal_id: int,
    expected_auth_version: int,
    kb_id: str,
    question: str,
    top_k: int = 5,
    reasoning_profile: Optional[str] = None,
    conversation_history: Optional[Sequence[Dict[str, Any]]] = None,
    idempotency_key: Optional[str] = None,
    regenerate: bool = False,
    parent_generation_id: Optional[str] = None,
    tenant_id: Optional[str] = None,
    project_id: Optional[str] = None,
    trace_id: Optional[str] = None,
    no_progress_ttl_seconds: int = 30,
    absolute_ttl_seconds: int = 300,
    retention_ttl_seconds: int = 3600,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Create a persistent generation or replay/rotate idempotently (`BLOCKER-10A-03`)."""
    assert_writers_allowed(db)
    clean_kb = str(kb_id or "").strip()
    if not clean_kb:
        raise GenerationScopeError("SCOPE_INVALID", "kb_id is required")

    user = _lock_admin_user(db, principal_id)
    _assert_user_active_auth(user, expected_auth_version)

    db_now = _db_clock(db, now_fn=now_fn)
    idem = normalize_idempotency_key(idempotency_key)
    fp = compute_request_fingerprint(
        kb_id=clean_kb,
        question=question,
        top_k=top_k,
        reasoning_profile=reasoning_profile,
        conversation_history=conversation_history,
    )

    attempt = 1
    resolved_parent_id: Optional[str] = None
    if parent_generation_id is not None and str(parent_generation_id).strip():
        pid_str = str(parent_generation_id).strip()
        parent = _lock_generation(db, pid_str)
        if parent is None:
            raise GenerationNotFoundError(f"parent generation {pid_str} not found")
        if int(parent.principal_id) != int(principal_id):
            raise GenerationForbiddenError("parent generation owned by another principal")
        if str(parent.kb_id) != clean_kb:
            raise GenerationScopeError("KB_CROSS_SCOPE", "parent generation belongs to another kb_id")
        resolved_parent_id = parent.generation_id
        attempt = int(parent.attempt) + 1

    if idem is not None:
        q = db.query(DocQAGeneration).filter(
            DocQAGeneration.principal_id == int(principal_id),
            DocQAGeneration.kb_id == clean_kb,
            DocQAGeneration.idempotency_key == idem,
        )
        if _is_pg(db):
            q = q.populate_existing().with_for_update()
        existing = q.first()
        if existing is not None:
            if not regenerate:
                if existing.request_fingerprint != fp:
                    db.rollback()
                    raise IdempotencyConflictError("idempotency_key conflicts with different request_fingerprint")
                res = _gen_to_dict(existing, replayed=True)
                db.commit()
                return res
            if bool(existing.is_regenerate):
                if existing.request_fingerprint != fp:
                    db.rollback()
                    raise IdempotencyConflictError("regenerate idempotency_key conflicts with different request_fingerprint")
                res = _gen_to_dict(existing, replayed=True)
                db.commit()
                return res
            existing.idempotency_key = None
            existing.updated_at = _storage_timestamp(db, db_now)
            db.flush()
            resolved_parent_id = existing.generation_id
            attempt = int(existing.attempt) + 1

    ts_now = _storage_timestamp(db, db_now)
    no_prog_dl = _storage_timestamp(db, db_now + timedelta(seconds=max(1, int(no_progress_ttl_seconds))))
    abs_dl = _storage_timestamp(db, db_now + timedelta(seconds=max(1, int(absolute_ttl_seconds))))
    ret_dl = _storage_timestamp(db, db_now + timedelta(seconds=max(1, int(retention_ttl_seconds))))

    if not tenant_id or not project_id:
        kb_row = db.query(KnowledgeBase.tenant_id, KnowledgeBase.project_id).filter(KnowledgeBase.id == clean_kb).first()
        if kb_row:
            tenant_id = tenant_id or kb_row[0]
            project_id = project_id or kb_row[1]
    gen = DocQAGeneration(
        generation_id=f"gen-{uuid.uuid4().hex}",
        stream_id=f"str-{uuid.uuid4().hex}",
        parent_generation_id=resolved_parent_id,
        attempt=attempt,
        is_regenerate=bool(regenerate),
        principal_id=int(principal_id),
        auth_version=int(user.auth_version),
        tenant_id=str(tenant_id) if tenant_id else None,
        project_id=str(project_id) if project_id else None,
        kb_id=clean_kb,
        idempotency_key=idem,
        request_fingerprint=fp,
        state="accepted",
        generation_epoch=0,
        last_progress_at=ts_now,
        no_progress_deadline=no_prog_dl,
        absolute_deadline=abs_dl,
        retention_until=ret_dl,
        min_available_seq=1,
        trace_id=str(trace_id) if trace_id else None,
        created_at=ts_now,
        updated_at=ts_now,
    )
    try:
        db.add(gen)
        db.flush()
        record_audit_event_tx(
            db,
            event_id=f"gen_create:{gen.generation_id}",
            action="generation_created",
            resource="docqa_generation",
            resource_id=gen.generation_id,
            outcome="success",
            trace_id=gen.trace_id,
            actor_id=int(principal_id),
            actor_auth_version=int(user.auth_version),
            scope_type="kb",
            tenant_id=gen.tenant_id,
            project_id=gen.project_id,
            kb_id=gen.kb_id,
            source_plane="python_worker",
            delivery_mode="same_tx",
            details={"attempt": int(gen.attempt), "is_regenerate": bool(gen.is_regenerate)},
        )
        db.commit()
    except Exception:
        db.rollback()
        raise
    db.refresh(gen)
    return _gen_to_dict(gen, replayed=False)


def _lookup_principal_id(db: Session, generation_id: str) -> Optional[int]:
    row = db.execute(
        text("SELECT principal_id FROM docqa_generations WHERE generation_id = :gid"),
        {"gid": str(generation_id)},
    ).scalar()
    return int(row) if row is not None else None


def _lock_user_then_gen(db: Session, generation_id: str) -> Tuple[Optional[AdminUser], Optional[DocQAGeneration]]:
    pid = _lookup_principal_id(db, generation_id)
    if pid is None:
        return None, None
    user = _lock_admin_user(db, pid)
    gen = _lock_generation(db, generation_id)
    if gen is not None and int(gen.principal_id) != int(pid):
        user = _lock_admin_user(db, int(gen.principal_id))
    return user, gen


def _deadlines_valid(gen: DocQAGeneration, db_now: datetime, *, check_lease: bool) -> bool:
    if check_lease:
        if gen.lease_expires_at is None or db_now >= _as_utc(gen.lease_expires_at):
            return False
    if db_now >= _as_utc(gen.no_progress_deadline):
        return False
    if db_now >= _as_utc(gen.absolute_deadline):
        return False
    return True


def claim_generation(
    db: Session,
    *,
    generation_id: str,
    worker_id: str,
    lease_ttl_seconds: int = 30,
    no_progress_ttl_seconds: int = 30,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    assert_writers_allowed(db)
    clean_worker = str(worker_id or "").strip()
    if not clean_worker:
        raise ValueError("worker_id is required")

    user, gen = _lock_user_then_gen(db, generation_id)
    if gen is None:
        db.rollback()
        raise GenerationNotFoundError(f"generation {generation_id} not found")

    db_now = _db_clock(db, now_fn=now_fn)
    if user is None or not bool(user.is_active) or int(user.auth_version or 1) != int(gen.auth_version):
        if gen.state in NON_TERMINAL_STATES:
            _terminate_locked_gen_with_failure(
                db, gen, db_now, error_code="AUTHORIZATION_REVOKED", error_message="principal inactive or auth_version revoked"
            )
            db.commit()
        else:
            db.rollback()
        raise AuthorizationRevokedError("principal revoked before generation claim")

    if gen.state != "accepted":
        db.rollback()
        raise GenerationLostError(f"generation state={gen.state} is not claimable")

    if db_now >= _as_utc(gen.absolute_deadline):
        _terminate_locked_gen_with_failure(
            db, gen, db_now, error_code="DEADLINE_EXCEEDED", error_message="absolute deadline reached before claim"
        )
        db.commit()
        raise GenerationLostError("absolute deadline exceeded")

    abs_dl = _as_utc(gen.absolute_deadline)
    lease_dl = min(abs_dl, db_now + timedelta(seconds=max(1, int(lease_ttl_seconds))))
    no_prog_dl = min(abs_dl, db_now + timedelta(seconds=max(1, int(no_progress_ttl_seconds))))
    ts_now = _storage_timestamp(db, db_now)

    gen.state = "running"
    gen.generation_epoch = int(gen.generation_epoch) + 1
    gen.claimed_by = clean_worker
    gen.lease_expires_at = _storage_timestamp(db, lease_dl)
    gen.last_progress_at = ts_now
    gen.no_progress_deadline = _storage_timestamp(db, no_prog_dl)
    gen.updated_at = ts_now
    db.commit()
    db.refresh(gen)
    return _gen_to_dict(gen)


def renew_generation_lease_fenced(
    db: Session,
    *,
    generation_id: str,
    expected_epoch: int,
    worker_id: str,
    lease_ttl_seconds: int = 30,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Extend ONLY lease_expires_at; NEVER advances last_progress_at or no_progress_deadline (`BLOCKER-10A-04`)."""
    assert_writers_allowed(db)
    user, gen = _lock_user_then_gen(db, generation_id)
    if gen is None:
        db.rollback()
        raise GenerationNotFoundError(f"generation {generation_id} not found")

    db_now = _db_clock(db, now_fn=now_fn)
    if user is None or not bool(user.is_active) or int(user.auth_version or 1) != int(gen.auth_version):
        if gen.state in NON_TERMINAL_STATES:
            _terminate_locked_gen_with_failure(
                db, gen, db_now, error_code="AUTHORIZATION_REVOKED", error_message="principal revoked during heartbeat"
            )
            db.commit()
        else:
            db.rollback()
        raise AuthorizationRevokedError("principal revoked")

    if (
        gen.state != "running"
        or int(gen.generation_epoch) != int(expected_epoch)
        or str(gen.claimed_by or "") != str(worker_id)
        or not _deadlines_valid(gen, db_now, check_lease=True)
    ):
        db.rollback()
        raise GenerationLostError("heartbeat fenced: generation state, epoch, worker, or deadline invalid")

    new_lease = min(_as_utc(gen.absolute_deadline), db_now + timedelta(seconds=max(1, int(lease_ttl_seconds))))
    gen.lease_expires_at = _storage_timestamp(db, new_lease)
    gen.updated_at = _storage_timestamp(db, db_now)
    db.commit()
    db.refresh(gen)
    return _gen_to_dict(gen)


def append_stream_event_fenced(
    db: Session,
    *,
    generation_id: str,
    expected_epoch: int,
    worker_id: str,
    kind: str,
    payload: Optional[Dict[str, Any]] = None,
    lease_ttl_seconds: int = 30,
    no_progress_ttl_seconds: int = 30,
    inject_persist_failure: Optional[Callable[[], None]] = None,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Persist-before-send fenced event append (`BLOCKER-10A-04`, `F-G05-04`)."""
    assert_writers_allowed(db)
    if kind not in NON_TERMINAL_EVENT_KINDS:
        raise ValueError(f"invalid non-terminal event kind: {kind}")

    user, gen = _lock_user_then_gen(db, generation_id)
    if gen is None:
        db.rollback()
        raise GenerationNotFoundError(f"generation {generation_id} not found")

    db_now = _db_clock(db, now_fn=now_fn)
    if user is None or not bool(user.is_active) or int(user.auth_version or 1) != int(gen.auth_version):
        if gen.state in NON_TERMINAL_STATES:
            _terminate_locked_gen_with_failure(
                db, gen, db_now, error_code="AUTHORIZATION_REVOKED", error_message="principal revoked before stream append"
            )
            db.commit()
        else:
            db.rollback()
        raise AuthorizationRevokedError("principal revoked")

    if (
        gen.state != "running"
        or int(gen.generation_epoch) != int(expected_epoch)
        or str(gen.claimed_by or "") != str(worker_id)
        or not _deadlines_valid(gen, db_now, check_lease=True)
    ):
        db.rollback()
        raise GenerationLostError("append fenced: generation state, epoch, worker, or deadline invalid")

    try:
        seq = _next_stream_seq(db, gen.stream_id)
        ev = DocQAStreamEvent(
            generation_id=gen.generation_id,
            stream_id=gen.stream_id,
            seq=seq,
            kind=kind,
            payload_json=json.dumps(payload or {}, ensure_ascii=False),
            generation_epoch=int(gen.generation_epoch),
            quarantined=False,
            created_at=_storage_timestamp(db, db_now),
        )
        db.add(ev)
        db.flush()
        if inject_persist_failure is not None:
            inject_persist_failure()

        abs_dl = _as_utc(gen.absolute_deadline)
        ts_now = _storage_timestamp(db, db_now)
        gen.last_progress_at = ts_now
        gen.no_progress_deadline = _storage_timestamp(db, min(abs_dl, db_now + timedelta(seconds=max(1, int(no_progress_ttl_seconds)))))
        gen.lease_expires_at = _storage_timestamp(db, min(abs_dl, db_now + timedelta(seconds=max(1, int(lease_ttl_seconds)))))
        gen.updated_at = ts_now
        db.commit()
        db.refresh(ev)
        return _event_to_dict(ev)
    except Exception as exc:  # noqa: BLE001
        db.rollback()
        _, locked_gen = _lock_user_then_gen(db, generation_id)
        if locked_gen is not None and locked_gen.state in NON_TERMINAL_STATES:
            fail_now = _db_clock(db, now_fn=now_fn)
            _terminate_locked_gen_with_failure(
                db, locked_gen, fail_now, error_code="STREAM_PERSIST_FAILED", error_message=str(exc)
            )
            db.commit()
        raise StreamPersistError(f"persist stream event failed: {exc}") from exc


def complete_generation_fenced(
    db: Session,
    *,
    generation_id: str,
    expected_epoch: int,
    worker_id: str,
    final_answer: str,
    final_citations: Optional[Sequence[Dict[str, Any]]] = None,
    retention_ttl_seconds: int = 3600,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Atomic single-TX completion preserving global lock order and non-terminal guard (`BLOCKER-10A-V2-02`)."""
    assert_writers_allowed(db)
    user, gen = _lock_user_then_gen(db, generation_id)
    if gen is None:
        db.rollback()
        raise GenerationNotFoundError(f"generation {generation_id} not found")

    db_now = _db_clock(db, now_fn=now_fn)
    if user is None or not bool(user.is_active) or int(user.auth_version or 1) != int(gen.auth_version):
        if gen.state in NON_TERMINAL_STATES:
            _terminate_locked_gen_with_failure(
                db, gen, db_now, error_code="AUTHORIZATION_REVOKED", error_message="principal revoked before completion"
            )
            db.commit()
        else:
            db.rollback()
        raise AuthorizationRevokedError("principal revoked")

    if (
        gen.state != "running"
        or int(gen.generation_epoch) != int(expected_epoch)
        or str(gen.claimed_by or "") != str(worker_id)
        or not _deadlines_valid(gen, db_now, check_lease=True)
    ):
        db.rollback()
        raise GenerationLostError("completion fenced: generation state, epoch, worker, or deadline invalid")

    ts_now = _storage_timestamp(db, db_now)
    ret_until = _storage_timestamp(db, db_now + timedelta(seconds=max(1, int(retention_ttl_seconds))))
    cits = list(final_citations or [])
    cits_json = json.dumps(cits, ensure_ascii=False)

    gen.state = "completed"
    gen.final_answer = str(final_answer or "")
    gen.final_citations_json = cits_json
    gen.finished_at = ts_now
    gen.last_progress_at = ts_now
    gen.retention_until = ret_until
    gen.generation_epoch = int(gen.generation_epoch) + 1
    gen.updated_at = ts_now
    db.flush()

    seq = _next_stream_seq(db, gen.stream_id)
    ev = DocQAStreamEvent(
        generation_id=gen.generation_id,
        stream_id=gen.stream_id,
        seq=seq,
        kind="completed",
        payload_json=json.dumps({"answer": gen.final_answer, "citations": cits}, ensure_ascii=False),
        generation_epoch=int(gen.generation_epoch),
        quarantined=False,
        created_at=ts_now,
    )
    db.add(ev)
    db.commit()
    db.refresh(gen)
    return _gen_to_dict(gen)


def cancel_generation(
    db: Session,
    *,
    generation_id: str,
    caller_principal_id: int,
    expected_auth_version: int,
    expected_kb_id: Optional[str] = None,
    retention_ttl_seconds: int = 3600,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Cancel non-terminal generation idempotently; preserve terminal states & never mask revocation."""
    assert_writers_allowed(db)
    caller = _lock_admin_user(db, caller_principal_id)

    gen = _lock_generation(db, generation_id)
    if gen is None:
        db.rollback()
        raise GenerationNotFoundError(f"generation {generation_id} not found")
    if int(gen.principal_id) != int(caller_principal_id):
        db.rollback()
        raise GenerationForbiddenError("generation owned by another principal")
    if expected_kb_id is not None and str(expected_kb_id).strip() and str(expected_kb_id).strip() != str(gen.kb_id):
        db.rollback()
        raise GenerationScopeError("KB_CROSS_SCOPE", "X-KB-ID conflicts with generation kb_id")

    db_now = _db_clock(db, now_fn=now_fn)
    revoked = (
        caller is None
        or not bool(caller.is_active)
        or int(caller.auth_version or 1) != int(gen.auth_version)
        or int(caller.auth_version or 1) != int(expected_auth_version)
    )
    if revoked:
        if gen.state in NON_TERMINAL_STATES:
            _terminate_locked_gen_with_failure(
                db, gen, db_now, error_code="AUTHORIZATION_REVOKED", error_message="principal authorization revoked before cancel"
            )
            db.commit()
        else:
            db.rollback()
        raise AuthorizationRevokedError("principal authorization revoked")

    if gen.state in TERMINAL_STATES:
        res = _gen_to_dict(gen)
        db.commit()
        return res

    try:
        ts_now = _storage_timestamp(db, db_now)
        gen.state = "cancelled"
        gen.finished_at = ts_now
        gen.generation_epoch = int(gen.generation_epoch) + 1
        gen.updated_at = ts_now
        if gen.retention_until is None:
            gen.retention_until = _storage_timestamp(db, db_now + timedelta(seconds=max(1, int(retention_ttl_seconds))))
        db.flush()

        if not _has_terminal_event(db, gen.stream_id):
            seq = _next_stream_seq(db, gen.stream_id)
            db.add(
                DocQAStreamEvent(
                    generation_id=gen.generation_id,
                    stream_id=gen.stream_id,
                    seq=seq,
                    kind="cancelled",
                    payload_json=json.dumps({"reason": "cancelled_by_user"}, ensure_ascii=False),
                    generation_epoch=int(gen.generation_epoch),
                    quarantined=False,
                    created_at=ts_now,
                )
            )
        record_audit_event_tx(
            db,
            event_id=f"gen_cancel:{gen.generation_id}:{int(gen.generation_epoch)}",
            action="generation_cancelled",
            resource="docqa_generation",
            resource_id=gen.generation_id,
            outcome="success",
            trace_id=gen.trace_id,
            actor_id=int(caller_principal_id),
            actor_auth_version=int(caller.auth_version),
            scope_type="kb",
            tenant_id=gen.tenant_id,
            project_id=gen.project_id,
            kb_id=gen.kb_id,
            source_plane="python_worker",
            delivery_mode="same_tx",
            details={"generation_epoch": int(gen.generation_epoch)},
        )
        db.commit()
    except Exception:
        db.rollback()
        raise
    db.refresh(gen)
    return _gen_to_dict(gen)


def terminate_revoked_generation(
    db: Session,
    *,
    principal_id: int,
    generation_id: Optional[str] = None,
    quarantine_after_seq: Optional[int] = None,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> List[str]:
    """Terminate all non-terminal generations for revoked principal in strict global lock order (`BLOCKER-10A-02`)."""
    _lock_admin_user(db, principal_id)
    q = (
        db.query(DocQAGeneration)
        .filter(DocQAGeneration.principal_id == int(principal_id))
        .order_by(DocQAGeneration.generation_id.asc())
    )
    if generation_id is not None:
        q = q.filter(DocQAGeneration.generation_id == str(generation_id))
    if _is_pg(db):
        q = q.populate_existing().with_for_update()

    db_now = _db_clock(db, now_fn=now_fn)
    terminated_ids: List[str] = []
    try:
        for gen in q.all():
            changed = _terminate_locked_gen_with_failure(
                db,
                gen,
                db_now,
                error_code="AUTHORIZATION_REVOKED",
                error_message="authorization revoked mid-generation",
                quarantine_after_seq=quarantine_after_seq,
            )
            if changed:
                terminated_ids.append(gen.generation_id)
        db.commit()
    except Exception:
        db.rollback()
        raise
    return terminated_ids


def reap_expired_generations_once(
    db: Session,
    *,
    limit: int = 50,
    retention_ttl_seconds: int = 3600,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> List[Dict[str, Any]]:
    """AB-BA deadlock-free reaper: unlocked candidate scan -> locked admin_users -> docqa_generations (`BLOCKER-10A-02`)."""
    scan_now = _db_clock(db, now_fn=now_fn)
    if _is_pg(db) and now_fn is None:
        candidates = db.execute(
            text(
                "SELECT generation_id, principal_id FROM docqa_generations "
                "WHERE state IN ('accepted', 'running') "
                "AND (lease_expires_at <= clock_timestamp() OR no_progress_deadline <= clock_timestamp() OR absolute_deadline <= clock_timestamp()) "
                "ORDER BY generation_id ASC LIMIT :lim"
            ),
            {"lim": max(1, int(limit))},
        ).fetchall()
    else:
        ts_scan = _storage_timestamp(db, scan_now)
        candidates = db.execute(
            text(
                "SELECT generation_id, principal_id FROM docqa_generations "
                "WHERE state IN ('accepted', 'running') "
                "AND (lease_expires_at <= :now_ts OR no_progress_deadline <= :now_ts OR absolute_deadline <= :now_ts) "
                "ORDER BY generation_id ASC LIMIT :lim"
            ),
            {"now_ts": ts_scan, "lim": max(1, int(limit))},
        ).fetchall()
    db.commit()

    reaped: List[Dict[str, Any]] = []
    for row in candidates:
        gid = str(row[0])
        pid = int(row[1])
        user = _lock_admin_user(db, pid)
        gen = _lock_generation(db, gid)
        if gen is None or gen.state not in NON_TERMINAL_STATES:
            db.commit()
            continue

        db_now = _db_clock(db, now_fn=now_fn)
        abs_expired = db_now >= _as_utc(gen.absolute_deadline)
        no_prog_expired = db_now >= _as_utc(gen.no_progress_deadline)
        lease_expired = gen.lease_expires_at is not None and db_now >= _as_utc(gen.lease_expires_at)

        if not (abs_expired or no_prog_expired or lease_expired):
            db.commit()
            continue

        if user is None or not bool(user.is_active) or int(user.auth_version or 1) != int(gen.auth_version):
            err_code = "AUTHORIZATION_REVOKED"
            err_msg = "principal revoked before reaper completion"
        elif abs_expired:
            err_code = "DEADLINE_EXCEEDED"
            err_msg = "generation exceeded absolute_deadline"
        elif no_prog_expired:
            err_code = "NO_PROGRESS_TIMEOUT"
            err_msg = "generation exceeded no_progress_deadline without persisted stream progress"
        else:
            err_code = "GENERATION_LOST"
            err_msg = "worker lease expired"

        if _terminate_locked_gen_with_failure(
            db, gen, db_now, error_code=err_code, error_message=err_msg, retention_ttl_seconds=retention_ttl_seconds
        ):
            db.commit()
            reaped.append({"generation_id": gid, "error_code": err_code})
        else:
            db.commit()
    return reaped


def run_generation_with_read_snapshot(
    db: Session,
    *,
    generation_id: str,
    worker_id: str,
    produce_fn: Callable[[ReadSnapshot, SenderPermit, Callable[[str, Dict[str, Any]], Dict[str, Any]]], Tuple[str, List[Dict[str, Any]]]],
    doc_ids: Optional[Sequence[str]] = None,
    lease_ttl_seconds: int = 30,
    no_progress_ttl_seconds: int = 30,
    permit_ttl_seconds: float = 120.0,
    snapshot_ttl_seconds: int = 120,
    retention_ttl_seconds: int = 3600,
    now_fn: Optional[Callable[[], datetime]] = None,
    monotonic_fn: Callable[[], float] = time.monotonic,
) -> Dict[str, Any]:
    """Claim generation, bind Stage 9 ReadSnapshot (`ADV-9D-01`), enforce SenderPermit pre-LLM & pre-delta, close pin in finally."""
    claimed = claim_generation(
        db,
        generation_id=generation_id,
        worker_id=worker_id,
        lease_ttl_seconds=lease_ttl_seconds,
        no_progress_ttl_seconds=no_progress_ttl_seconds,
        now_fn=now_fn,
    )
    epoch = int(claimed["generation_epoch"])
    snapshot: Optional[ReadSnapshot] = None
    try:
        snapshot = open_read_snapshot(
            db,
            kb_ids=[claimed["kb_id"]],
            doc_ids=list(doc_ids) if doc_ids is not None else None,
            reader_id=f"gen:{generation_id}",
            ttl_seconds=snapshot_ttl_seconds,
            operator_id=int(claimed["principal_id"]),
            expected_auth_version=int(claimed["auth_version"]),
            require_auth_version=True,
            now_fn=now_fn,
        )
        manifest_payload = {
            "snapshot_id": snapshot.snapshot_id,
            "pin_ids": list(snapshot.pin_ids),
            "allowed_docs": [
                {
                    "kb_id": a.kb_id,
                    "doc_id": a.doc_id,
                    "generation": int(a.generation),
                    "manifest_id": a.manifest_id,
                    "revision_digest": a.revision_digest,
                }
                for _, a in sorted(snapshot.allowed_docs.items())
            ],
        }
        manifest_json = json.dumps(manifest_payload, ensure_ascii=False, sort_keys=True)
        manifest_digest = hashlib.sha256(manifest_json.encode("utf-8")).hexdigest()

        user, gen = _lock_user_then_gen(db, generation_id)
        if gen is None or gen.state != "running" or int(gen.generation_epoch) != epoch:
            db.rollback()
            raise GenerationLostError("generation lost while persisting evidence_manifest_json")
        gen.evidence_manifest_json = manifest_json
        db.commit()

        permit = SenderPermit.issue(
            principal_id=int(claimed["principal_id"]),
            auth_version=int(claimed["auth_version"]),
            generation_id=generation_id,
            generation_epoch=epoch,
            ttl_seconds=permit_ttl_seconds,
            evidence_manifest_digest=manifest_digest,
            now_utc=_db_clock(db, now_fn=now_fn),
            monotonic_fn=monotonic_fn,
        )

        verify_read_snapshot_active(db, snapshot, now_fn=now_fn)
        permit.check(db, monotonic_fn=monotonic_fn)

        def emit(kind: str, payload: Dict[str, Any]) -> Dict[str, Any]:
            verify_read_snapshot_active(db, snapshot, now_fn=now_fn)
            permit.check(db, monotonic_fn=monotonic_fn)
            return append_stream_event_fenced(
                db,
                generation_id=generation_id,
                expected_epoch=epoch,
                worker_id=worker_id,
                kind=kind,
                payload=payload,
                lease_ttl_seconds=lease_ttl_seconds,
                no_progress_ttl_seconds=no_progress_ttl_seconds,
                now_fn=now_fn,
            )

        final_answer, final_citations = produce_fn(snapshot, permit, emit)
        verify_read_snapshot_active(db, snapshot, now_fn=now_fn)
        permit.check(db, monotonic_fn=monotonic_fn)
        return complete_generation_fenced(
            db,
            generation_id=generation_id,
            expected_epoch=epoch,
            worker_id=worker_id,
            final_answer=final_answer,
            final_citations=final_citations,
            retention_ttl_seconds=retention_ttl_seconds,
            now_fn=now_fn,
        )
    except AuthorizationRevokedError:
        terminate_revoked_generation(db, principal_id=int(claimed["principal_id"]), generation_id=generation_id, now_fn=now_fn)
        raise
    except (ReadSnapshotError, SenderPermitCutoffError) as exc:
        err_code = getattr(exc, "code", "SNAPSHOT_EXPIRED")
        _, gen = _lock_user_then_gen(db, generation_id)
        if gen is not None and gen.state in NON_TERMINAL_STATES:
            _terminate_locked_gen_with_failure(
                db, gen, _db_clock(db, now_fn=now_fn), error_code=err_code, error_message=str(exc)
            )
            db.commit()
        raise
    finally:
        if snapshot is not None:
            try:
                close_read_snapshot(db, snapshot, now_fn=now_fn)
            except Exception:
                db.rollback()
                close_read_snapshot(db, snapshot, now_fn=now_fn)
