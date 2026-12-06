"""Versioned document publication, P1a lock-ordered fencing, and pin-protected multi-leg GC service.

Implements GI-WO-050.03 .. GI-WO-050.07 per accepted Contract V2:
- `compute_revision_digest`: cross-runtime canonical UTF-8 byte-sorted SHA-256 digest ("" on empty)
- `write_revisions_fenced`: P1a locked chunk_revisions update via `write_revisions_on_connection`
- `stage_publication_manifest`: isolated per-generation staging manifest (`state='staging'`)
- `record_readability_receipt`: identity & required/optional leg verification (`staging` -> `ready`/`failed`)
- `commit_publication`: P1a auth->job->target->doc -> idempotency -> lease -> doc_pub -> manifest 4-way atomic commit + post-commit parent aggregation
- `acquire_reader_pin` / `release_reader_pin`: finite reader lease pins for old retired generations
- `claim_manifest_for_gc` / `reconcile_manifest_gc`: pin/hold/retention/live-binding guarded exclusive GC claim & idempotent per-leg reconciliation
"""
from __future__ import annotations

import hashlib
import json
import uuid
from datetime import datetime, timedelta, timezone
from typing import Any, Callable, Dict, Iterable, List, Optional, Tuple

from sqlalchemy import text
from sqlalchemy.orm import Session

from admin.services.audit_ledger_service import record_audit_event_tx
from services.ops_switchover_service import WriteFreezeUnavailableError, WriteFrozenError, assert_writers_allowed
from admin.models import (
    AdminJob,
    AdminJobTarget,
    AdminLog,
    AdminUser,
    DocumentPublication,
    KnowledgeBase,
    KnowledgeBaseDocument,
    PublicationGCLedger,
    PublicationManifest,
    PublicationReaderPin,
)
from services.chunk_revision_lifecycle import write_revisions_on_connection


class PublicationError(RuntimeError):
    """Base error for fenced publication and GC gates."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code


class AuthorizationRevokedError(PublicationError):
    def __init__(self, message: str = "operator inactive or auth_version revoked") -> None:
        super().__init__("AUTHORIZATION_REVOKED", message)


class JobCancelledError(PublicationError):
    def __init__(self, message: str = "job or target already cancelled") -> None:
        super().__init__("JOB_CANCELLED", message)


class LeaseFencedError(PublicationError):
    def __init__(self, message: str = "target claim_epoch or worker lease invalid/expired") -> None:
        super().__init__("LEASE_FENCED", message)


class StaleDocumentVersionError(PublicationError):
    def __init__(self, message: str = "document missing, tombstoned, or version/delete_epoch changed") -> None:
        super().__init__("STALE_DOCUMENT_VERSION", message)


class StaleGenerationError(PublicationError):
    def __init__(self, message: str = "expected_current_generation does not match current publication") -> None:
        super().__init__("STALE_GENERATION", message)


class EmptyChunkRevisionsError(PublicationError):
    def __init__(self, message: str = "no current chunk_revisions rows for document") -> None:
        super().__init__("EMPTY_CHUNK_REVISIONS", message)


class RevisionDigestMismatchError(PublicationError):
    def __init__(self, message: str = "live chunk_revisions digest mismatches manifest") -> None:
        super().__init__("REVISION_DIGEST_MISMATCH", message)


class ManifestNotFoundError(PublicationError):
    def __init__(self, message: str = "publication manifest not found") -> None:
        super().__init__("MANIFEST_NOT_FOUND", message)


class ReadabilityGateError(PublicationError):
    def __init__(self, message: str = "publication readability receipt failed gate") -> None:
        super().__init__("READABILITY_GATE_FAILED", message)


class IdempotencyConflictError(PublicationError):
    def __init__(self, message: str = "idempotency_key conflicts with existing manifest or failed state") -> None:
        super().__init__("IDEMPOTENCY_CONFLICT", message)


class GCFencingError(PublicationError):
    def __init__(self, message: str = "GC claim epoch or owner fencing mismatch") -> None:
        super().__init__("GC_FENCED", message)


def _is_pg(db: Session) -> bool:
    bind = db.get_bind()
    return str(getattr(getattr(bind, "dialect", None), "name", "") or "") == "postgresql"


def _now_utc(now_fn: Optional[Callable[[], datetime]] = None) -> datetime:
    dt = now_fn() if now_fn is not None else datetime.now(timezone.utc)
    if dt.tzinfo is None:
        return dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def _as_utc(dt: datetime) -> datetime:
    if dt.tzinfo is None:
        return dt.replace(tzinfo=timezone.utc)
    return dt.astimezone(timezone.utc)


def _db_clock(db: Session, now_fn: Optional[Callable[[], datetime]] = None) -> datetime:
    if now_fn is not None:
        return _now_utc(now_fn)
    if _is_pg(db):
        val = db.execute(text("SELECT clock_timestamp()")).scalar()
        if isinstance(val, datetime):
            return _as_utc(val)
    return datetime.now(timezone.utc)


def _storage_timestamp(db: Session, dt: datetime) -> datetime:
    utc_dt = _as_utc(dt)
    if _is_pg(db):
        return utc_dt
    return utc_dt.replace(tzinfo=None)


def compute_revision_digest(pairs_or_mapping: Dict[str, int] | Iterable[Tuple[str, int]]) -> str:
    """Compute canonical SHA-256 hex digest over UTF-8 byte-sorted `(chunk_id, content_revision)` pairs.

    Returns `""` when empty (never matching any published SHA-256 digest).
    """
    raw_items = pairs_or_mapping.items() if isinstance(pairs_or_mapping, dict) else pairs_or_mapping
    items = sorted(
        ((str(cid), int(rev)) for cid, rev in raw_items),
        key=lambda item: item[0].encode("utf-8"),
    )
    if not items:
        return ""
    payload = "\n".join(f"{cid}:{rev}" for cid, rev in items)
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


def _query_live_chunk_revisions(
    db: Session,
    *,
    kb_id: str,
    doc_id: str,
    for_update: bool = False,
) -> Dict[str, int]:
    sql = (
        "SELECT chunk_id, content_revision "
        "FROM chunk_revisions "
        "WHERE kb_id = :kb_id AND doc_id = :doc_id AND revision_status = 'current' "
        "ORDER BY chunk_id ASC"
    )
    if for_update and _is_pg(db):
        sql += " FOR UPDATE"
    rows = db.execute(text(sql), {"kb_id": kb_id, "doc_id": doc_id}).fetchall()
    sorted_rows = sorted(
        ((str(row[0]), int(row[1])) for row in rows),
        key=lambda item: item[0].encode("utf-8"),
    )
    return {cid: rev for cid, rev in sorted_rows}


def _lock_user_job_target_document(
    db: Session,
    *,
    job_id: int,
    kb_id: str,
    doc_id: str,
    expected_source_version: int,
    expected_delete_epoch: int,
    expected_auth_version: Optional[int],
    operator_id: Optional[int],
    execution_plane: str,
) -> Tuple[Optional[AdminUser], AdminJob, AdminJobTarget, KnowledgeBaseDocument]:
    is_pg = _is_pg(db)
    plane = str(execution_plane or "user").strip().lower()
    uid = operator_id
    if uid is None and plane == "user":
        meta_row = db.execute(
            text("SELECT requested_by, execution_plane FROM admin_jobs WHERE id = :job_id"),
            {"job_id": int(job_id)},
        ).fetchone()
        if meta_row is not None:
            plane = str(meta_row[1] or "user").strip().lower()
            if meta_row[0] is not None:
                uid = int(meta_row[0])

    # Step 1: Lock admin_users (ORDER BY id ASC) BEFORE admin_jobs / targets / documents.
    user: Optional[AdminUser] = None
    if uid is not None or plane == "user":
        if uid is None:
            raise AuthorizationRevokedError("user-plane job missing operator_id")
        uq = db.query(AdminUser).filter(AdminUser.id == int(uid)).order_by(AdminUser.id.asc())
        if is_pg:
            uq = uq.populate_existing().with_for_update()
        user = uq.first()
        if user is None or not bool(user.is_active):
            raise AuthorizationRevokedError("operator missing or inactive")
        if expected_auth_version is not None and int(user.auth_version or 1) != int(expected_auth_version):
            raise AuthorizationRevokedError(
                f"auth_version mismatch: db={user.auth_version} expected={expected_auth_version}"
            )

    # Step 2: Lock admin_jobs -> admin_job_targets (ORDER BY kb_id ASC, doc_id ASC).
    jq = db.query(AdminJob).filter(AdminJob.id == int(job_id)).order_by(AdminJob.id.asc())
    if is_pg:
        jq = jq.populate_existing().with_for_update()
    job = jq.first()
    if job is None:
        raise LeaseFencedError(f"job {job_id} not found")

    if user is not None and expected_auth_version is None and job.requested_auth_version is not None:
        if int(user.auth_version or 1) != int(job.requested_auth_version):
            raise AuthorizationRevokedError(
                f"auth_version mismatch against job: db={user.auth_version} job={job.requested_auth_version}"
            )

    tq = (
        db.query(AdminJobTarget)
        .filter(
            AdminJobTarget.job_id == int(job_id),
            AdminJobTarget.kb_id == kb_id,
            AdminJobTarget.doc_id == doc_id,
        )
        .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
    )
    if is_pg:
        tq = tq.populate_existing().with_for_update()
    target = tq.first()
    if target is None:
        raise LeaseFencedError(f"target ({kb_id}, {doc_id}) not found on job {job_id}")

    # Step 3: Lock knowledge_base_documents (ORDER BY kb_id ASC, doc_id ASC).
    dq = (
        db.query(KnowledgeBaseDocument)
        .filter(
            KnowledgeBaseDocument.kb_id == kb_id,
            KnowledgeBaseDocument.doc_id == doc_id,
        )
        .order_by(KnowledgeBaseDocument.kb_id.asc(), KnowledgeBaseDocument.doc_id.asc())
    )
    if is_pg:
        dq = dq.populate_existing().with_for_update()
    doc = dq.first()
    if doc is None or doc.deleted_at is not None or str(doc.status or "").lower() == "deleted":
        raise StaleDocumentVersionError("document missing or tombstoned")
    if int(doc.delete_epoch or 0) != int(expected_delete_epoch):
        raise StaleDocumentVersionError(
            f"delete_epoch mismatch: db={doc.delete_epoch} expected={expected_delete_epoch}"
        )
    if int(doc.version or 1) != int(expected_source_version):
        raise StaleDocumentVersionError(
            f"document version mismatch: db={doc.version} expected={expected_source_version}"
        )
    return user, job, target, doc


def _validate_active_lease(
    db: Session,
    job: AdminJob,
    target: AdminJobTarget,
    *,
    target_claim_epoch: int,
    worker_id: str,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> None:
    if bool(getattr(job, "cancel_requested", False)) or str(job.status or "") == "cancelled" or str(target.state or "") == "cancelled":
        raise JobCancelledError("job or target was cancelled")
    if str(target.state or "") != "running":
        raise LeaseFencedError(f"target state is {target.state}, expected running")
    if int(target.claim_epoch or 0) != int(target_claim_epoch):
        raise LeaseFencedError(
            f"claim_epoch mismatch: db={target.claim_epoch} expected={target_claim_epoch}"
        )
    if str(target.claimed_by or "") != str(worker_id or ""):
        raise LeaseFencedError(
            f"worker_id mismatch: db={target.claimed_by} expected={worker_id}"
        )
    if target.claim_expires_at is None:
        raise LeaseFencedError("target claim_expires_at is NULL")
    if _is_pg(db) and now_fn is None:
        active = db.execute(
            text(
                "SELECT CASE WHEN clock_timestamp() < claim_expires_at THEN 1 ELSE 0 END "
                "FROM admin_job_targets WHERE id = :tid"
            ),
            {"tid": int(target.id)},
        ).scalar()
        if int(active or 0) != 1:
            raise LeaseFencedError("target lease expired per clock_timestamp()")
    else:
        now_dt = _now_utc(now_fn)
        if not (now_dt < _as_utc(target.claim_expires_at)):
            raise LeaseFencedError("target lease expired")


def write_revisions_fenced(
    db: Session,
    *,
    job_id: int,
    kb_id: str,
    tenant_id: str,
    project_id: str,
    doc_id: str,
    chunks: Iterable[Dict[str, Any]],
    target_claim_epoch: int,
    worker_id: str,
    expected_source_version: int,
    expected_delete_epoch: int,
    expected_auth_version: Optional[int] = None,
    operator_id: Optional[int] = None,
    execution_plane: str = "user",
    parser_version: str = "",
    revision_source: str = "system_initial",
    reason: str = "build_graph_publication",
    trace_id: str = "",
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Verify P1a auth/job/target/document fencing in one TX and write chunk_revisions on open connection."""
    assert_writers_allowed(db)
    try:
        _, job, target, _ = _lock_user_job_target_document(
            db,
            job_id=job_id,
            kb_id=kb_id,
            doc_id=doc_id,
            expected_source_version=expected_source_version,
            expected_delete_epoch=expected_delete_epoch,
            expected_auth_version=expected_auth_version,
            operator_id=operator_id,
            execution_plane=execution_plane,
        )
        _validate_active_lease(
            db,
            job,
            target,
            target_claim_epoch=target_claim_epoch,
            worker_id=worker_id,
            now_fn=now_fn,
        )
        res = write_revisions_on_connection(
            db.connection(),
            kb_id=kb_id,
            tenant_id=tenant_id,
            project_id=project_id,
            doc_id=doc_id,
            chunks=chunks,
            source_version=str(expected_source_version),
            parser_version=parser_version,
            revision_source=revision_source,
            reason=reason,
            trace_id=trace_id,
        )
        res["revision_digest"] = compute_revision_digest(res["revisions"])
        db.commit()
        return res
    except Exception:
        db.rollback()
        raise


def stage_publication_manifest(
    db: Session,
    *,
    kb_id: str,
    doc_id: str,
    job_id: Optional[int],
    target_claim_epoch: int,
    worker_id: str,
    source_version: Optional[int],
    delete_epoch: int,
    expected_current_generation: int,
    chunk_revisions: Optional[Dict[str, int]] = None,
    graph_namespace: Optional[str] = None,
    vector_namespace: Optional[str] = None,
    file_key: Optional[str] = None,
    staging_id: Optional[str] = None,
    config_version: Optional[str] = None,
    graph_required: bool = True,
    vector_required: bool = False,
    idempotency_key: Optional[str] = None,
    manifest_id: Optional[str] = None,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> PublicationManifest:
    """Create an isolated `state='staging'` generation manifest without disturbing readers."""
    assert_writers_allowed(db)
    is_pg = _is_pg(db)
    try:
        pq = (
            db.query(DocumentPublication)
            .filter(DocumentPublication.kb_id == kb_id, DocumentPublication.doc_id == doc_id)
            .order_by(DocumentPublication.kb_id.asc(), DocumentPublication.doc_id.asc())
        )
        if is_pg:
            pq = pq.populate_existing().with_for_update()
        _ = pq.first()

        mq = (
            db.query(PublicationManifest)
            .filter(PublicationManifest.kb_id == kb_id, PublicationManifest.doc_id == doc_id)
            .order_by(PublicationManifest.manifest_id.asc())
        )
        if is_pg:
            mq = mq.populate_existing().with_for_update()
        existing_manifests = mq.all()

        live_map = _query_live_chunk_revisions(db, kb_id=kb_id, doc_id=doc_id, for_update=False)
        if not live_map:
            raise EmptyChunkRevisionsError(f"no current chunk_revisions rows for ({kb_id}, {doc_id})")
        live_digest = compute_revision_digest(live_map)
        if chunk_revisions is not None:
            if not chunk_revisions:
                raise EmptyChunkRevisionsError("supplied chunk_revisions cannot be empty")
            supplied_digest = compute_revision_digest(chunk_revisions)
            if supplied_digest != live_digest:
                raise RevisionDigestMismatchError(
                    f"supplied revision digest {supplied_digest} != live {live_digest}"
                )

        if idempotency_key:
            for m in existing_manifests:
                if m.idempotency_key == idempotency_key:
                    if m.state == "failed" or m.revision_digest != live_digest:
                        raise IdempotencyConflictError(
                            f"idempotency_key={idempotency_key} conflicts with manifest {m.manifest_id}"
                        )
                    db.rollback()
                    return m

        max_gen = max((int(m.generation) for m in existing_manifests), default=0)
        next_gen = max_gen + 1
        mid = manifest_id or f"pub-{kb_id}-{doc_id}-g{next_gen}-{uuid.uuid4().hex[:8]}"
        gns = graph_namespace or f"gi_pub_{kb_id}_{doc_id}_g{next_gen}_e{int(target_claim_epoch)}"
        vns = vector_namespace
        fkey = file_key or f"{kb_id}/documents/{doc_id}/g{next_gen}/source.bin"
        gc_legs = json.dumps({"file": fkey, "graph": gns, "vector": vns or ""}, sort_keys=True)
        now_ts = _storage_timestamp(db, _db_clock(db, now_fn))

        row = PublicationManifest(
            manifest_id=mid,
            kb_id=kb_id,
            doc_id=doc_id,
            generation=next_gen,
            job_id=int(job_id) if job_id is not None else None,
            target_claim_epoch=int(target_claim_epoch),
            worker_id=worker_id,
            staging_id=staging_id,
            source_version=int(source_version) if source_version is not None else None,
            delete_epoch=int(delete_epoch),
            expected_current_generation=int(expected_current_generation),
            chunk_revision_set_json=json.dumps(live_map),
            revision_digest=live_digest,
            config_version=config_version,
            graph_namespace=gns,
            vector_namespace=vns,
            file_key=fkey,
            graph_required=bool(graph_required),
            vector_required=bool(vector_required),
            graph_status="pending",
            vector_status="pending",
            state="staging",
            idempotency_key=idempotency_key,
            gc_legs_json=gc_legs,
            created_at=now_ts,
            updated_at=now_ts,
        )
        db.add(row)
        db.commit()
        db.refresh(row)
        return row
    except Exception:
        db.rollback()
        raise


def _verified_key_set(verified_artifacts: Optional[Dict[str, Any] | Iterable[str]], leg: str) -> Optional[set[str]]:
    if verified_artifacts is None:
        return None
    if isinstance(verified_artifacts, dict):
        if leg in verified_artifacts and isinstance(verified_artifacts[leg], (set, list, tuple, dict)):
            val = verified_artifacts[leg]
            return set(val.keys()) if isinstance(val, dict) else {str(x) for x in val}
        return {str(k) for k, v in verified_artifacts.items() if v}
    return {str(x) for x in verified_artifacts}


def record_readability_receipt(
    db: Session,
    *,
    manifest_id: str,
    receipt: Dict[str, Any],
    verified_artifacts: Optional[Dict[str, Any] | Iterable[str]] = None,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> PublicationManifest:
    """Verify readability receipt tuple + required/optional legs before transitioning `staging` -> `ready`."""
    assert_writers_allowed(db)
    is_pg = _is_pg(db)
    mq = (
        db.query(PublicationManifest)
        .filter(PublicationManifest.manifest_id == manifest_id)
        .order_by(PublicationManifest.manifest_id.asc())
    )
    if is_pg:
        mq = mq.populate_existing().with_for_update()
    manifest = mq.first()
    if manifest is None:
        db.rollback()
        raise ManifestNotFoundError(f"manifest {manifest_id} not found")
    if str(manifest.state) != "staging":
        db.rollback()
        raise ReadabilityGateError(f"manifest state is {manifest.state}, expected staging")

    try:
        receipt_tuple = (
            str(receipt.get("kb_id") or ""),
            str(receipt.get("doc_id") or ""),
            int(receipt.get("generation", -1)),
            int(receipt.get("target_claim_epoch", -1)),
            str(receipt.get("revision_digest") or ""),
        )
    except (TypeError, ValueError) as exc:
        db.rollback()
        raise ReadabilityGateError(f"invalid receipt tuple fields: {exc}") from exc

    expected_tuple = (
        str(manifest.kb_id),
        str(manifest.doc_id),
        int(manifest.generation),
        int(manifest.target_claim_epoch),
        str(manifest.revision_digest),
    )
    if receipt_tuple != expected_tuple:
        db.rollback()
        raise ReadabilityGateError(
            f"receipt tuple mismatch: got={receipt_tuple} expected={expected_tuple}"
        )

    now_ts = _storage_timestamp(db, _db_clock(db, now_fn))
    receipt_json = json.dumps(receipt, sort_keys=True)

    # Required graph leg verification.
    graph_leg = receipt.get("graph") if isinstance(receipt.get("graph"), dict) else {}
    graph_key = str(graph_leg.get("artifact_key") or "")
    verified_graph = _verified_key_set(verified_artifacts, "graph")
    graph_ok = (
        bool(graph_leg.get("probe_readable"))
        and graph_key == str(manifest.graph_namespace)
        and (verified_graph is None or manifest.graph_namespace in verified_graph)
    )
    if not graph_ok:
        manifest.graph_status = "failed"
        manifest.state = "failed"
        manifest.readability_receipt_json = receipt_json
        manifest.updated_at = now_ts
        db.commit()
        raise ReadabilityGateError(f"required graph artifact unverified/unreadable: {manifest.graph_namespace}")

    # Optional/required vector leg verification.
    vec_leg = receipt.get("vector") if isinstance(receipt.get("vector"), dict) else {}
    claimed_vec_key = str(vec_leg.get("artifact_key") or "").strip()
    vec_probe = bool(vec_leg.get("probe_readable"))
    verified_vec = _verified_key_set(verified_artifacts, "vector")

    if bool(manifest.vector_required):
        expected_vec_key = str(manifest.vector_namespace or "")
        vec_ok = (
            bool(expected_vec_key)
            and vec_probe
            and claimed_vec_key == expected_vec_key
            and (verified_vec is None or expected_vec_key in verified_vec)
        )
        if not vec_ok:
            manifest.graph_status = "ready"
            manifest.vector_status = "failed"
            manifest.state = "failed"
            manifest.readability_receipt_json = receipt_json
            manifest.updated_at = now_ts
            db.commit()
            raise ReadabilityGateError(f"required vector artifact unverified/unreadable: {expected_vec_key}")
        vector_status = "ready"
    else:
        if claimed_vec_key or vec_probe:
            target_vec_key = claimed_vec_key or str(manifest.vector_namespace or "")
            vec_ok = (
                bool(target_vec_key)
                and vec_probe
                and (not manifest.vector_namespace or target_vec_key == str(manifest.vector_namespace))
                and (verified_vec is None or target_vec_key in verified_vec)
            )
            if not vec_ok:
                manifest.graph_status = "ready"
                manifest.vector_status = "failed"
                manifest.state = "failed"
                manifest.readability_receipt_json = receipt_json
                manifest.updated_at = now_ts
                db.commit()
                raise ReadabilityGateError(f"claimed optional vector artifact missing/unverified: {target_vec_key}")
            vector_status = "ready"
        else:
            vector_status = "unavailable" if bool(vec_leg.get("unavailable")) else "skipped"

    manifest.graph_status = "ready"
    manifest.vector_status = vector_status
    manifest.state = "ready"
    manifest.readability_receipt_json = receipt_json
    manifest.updated_at = now_ts
    db.commit()
    db.refresh(manifest)
    return manifest


def _readability_ready_for_commit(manifest: PublicationManifest) -> bool:
    if str(manifest.state) != "ready":
        return False
    if str(manifest.graph_status) != "ready":
        return False
    if not str(manifest.readability_receipt_json or "").strip():
        return False
    if bool(manifest.vector_required):
        return str(manifest.vector_status) == "ready"
    return str(manifest.vector_status) in {"ready", "skipped", "unavailable"}


def commit_publication(
    db: Session,
    *,
    job_id: int,
    kb_id: str,
    doc_id: str,
    manifest_id: str,
    target_claim_epoch: int,
    worker_id: str,
    expected_source_version: int,
    expected_delete_epoch: int,
    expected_current_generation: int,
    expected_auth_version: Optional[int] = None,
    operator_id: Optional[int] = None,
    idempotency_key: Optional[str] = None,
    expected_revision_digest: Optional[str] = None,
    retention_seconds: int = 86400,
    now_fn: Optional[Callable[[], datetime]] = None,
    before_commit_hook: Optional[Callable[[], None]] = None,
    aggregate_parent: bool = True,
) -> Dict[str, Any]:
    """Atomically switch `document_publications` to `manifest_id` under strict P1a lock & auth fencing."""
    assert_writers_allowed(db)
    is_pg = _is_pg(db)
    try:
        # Steps 1-3: Lock admin_users -> admin_jobs -> admin_job_targets -> knowledge_base_documents.
        _, job, target, _ = _lock_user_job_target_document(
            db,
            job_id=job_id,
            kb_id=kb_id,
            doc_id=doc_id,
            expected_source_version=expected_source_version,
            expected_delete_epoch=expected_delete_epoch,
            expected_auth_version=expected_auth_version,
            operator_id=operator_id,
            execution_plane="user",
        )

        # Pre-lock document_publications -> publication_manifests ASC in P1a order.
        pq = (
            db.query(DocumentPublication)
            .filter(DocumentPublication.kb_id == kb_id, DocumentPublication.doc_id == doc_id)
            .order_by(DocumentPublication.kb_id.asc(), DocumentPublication.doc_id.asc())
        )
        if is_pg:
            pq = pq.populate_existing().with_for_update()
        pub = pq.first()

        mq = (
            db.query(PublicationManifest)
            .filter(PublicationManifest.kb_id == kb_id, PublicationManifest.doc_id == doc_id)
            .order_by(PublicationManifest.manifest_id.asc())
        )
        if is_pg:
            mq = mq.populate_existing().with_for_update()
        doc_manifests = mq.all()
        by_id = {m.manifest_id: m for m in doc_manifests}
        target_manifest = by_id.get(manifest_id)

        # Step 4: Check idempotency_key replay/conflict (after auth & doc checks, BEFORE active lease check).
        if idempotency_key:
            existing_idem = next(
                (m for m in doc_manifests if m.idempotency_key == idempotency_key),
                None,
            )
            if existing_idem is not None:
                target_digest = (
                    str(expected_revision_digest)
                    if expected_revision_digest is not None
                    else (str(target_manifest.revision_digest) if target_manifest is not None else "")
                )
                if existing_idem.state in ("published", "retired"):
                    if (
                        target_manifest is not None
                        and existing_idem.manifest_id == manifest_id
                        and existing_idem.revision_digest == target_digest
                        and str(target.state) == "succeeded"
                        and str(target.publication_ref or "") == manifest_id
                    ):
                        db.rollback()
                        return {
                            "job_id": int(job_id),
                            "target_id": int(target.id),
                            "publication_ref": manifest_id,
                            "generation": int(existing_idem.generation),
                            "revision_digest": str(existing_idem.revision_digest),
                            "replayed": True,
                        }
                    raise IdempotencyConflictError(
                        f"idempotency_key {idempotency_key} conflicts with manifest {existing_idem.manifest_id}"
                    )
                if (
                    target_manifest is None
                    or existing_idem.manifest_id != manifest_id
                    or existing_idem.revision_digest != target_digest
                    or existing_idem.state == "failed"
                ):
                    raise IdempotencyConflictError(
                        f"idempotency_key {idempotency_key} conflicts with state={existing_idem.state}"
                    )

        if target_manifest is None:
            raise ManifestNotFoundError(f"manifest {manifest_id} not found for ({kb_id}, {doc_id})")

        # Step 5: Active lease & cancellation check.
        _validate_active_lease(
            db,
            job,
            target,
            target_claim_epoch=target_claim_epoch,
            worker_id=worker_id,
            now_fn=now_fn,
        )

        # Step 6: Expected current generation + live chunk_revisions digest parity.
        cur_gen = int(pub.current_generation) if pub is not None else 0
        if cur_gen != int(expected_current_generation):
            raise StaleGenerationError(
                f"current_generation={cur_gen} != expected={expected_current_generation}"
            )

        live_map = _query_live_chunk_revisions(db, kb_id=kb_id, doc_id=doc_id, for_update=is_pg)
        if not live_map:
            raise EmptyChunkRevisionsError(f"chunk_revisions empty for ({kb_id}, {doc_id})")
        live_digest = compute_revision_digest(live_map)
        if live_digest != str(target_manifest.revision_digest):
            raise RevisionDigestMismatchError(
                f"live digest {live_digest} != manifest digest {target_manifest.revision_digest}"
            )

        # Step 7: Manifest target & readability checks.
        if (
            target_manifest.job_id is not None and int(target_manifest.job_id) != int(job_id)
        ) or int(target_manifest.target_claim_epoch or 0) != int(target_claim_epoch):
            raise LeaseFencedError("manifest job_id/target_claim_epoch mismatch")
        if not _readability_ready_for_commit(target_manifest):
            raise ReadabilityGateError(
                f"manifest {manifest_id} not ready for commit (state={target_manifest.state}, "
                f"graph={target_manifest.graph_status}, vector={target_manifest.vector_status})"
            )

        # Step 8: 4-way atomic commit + audit row.
        now_utc = _db_clock(db, now_fn)
        now_ts = _storage_timestamp(db, now_utc)
        retention_ts = _storage_timestamp(db, now_utc + timedelta(seconds=max(int(retention_seconds), 0)))

        for m in doc_manifests:
            if m.manifest_id != manifest_id and m.state == "published":
                m.state = "retired"
                m.retired_at = now_ts
                m.retention_until = retention_ts
                m.updated_at = now_ts

        target_manifest.state = "published"
        if idempotency_key and not target_manifest.idempotency_key:
            target_manifest.idempotency_key = idempotency_key
        target_manifest.updated_at = now_ts

        if pub is None:
            pub = DocumentPublication(
                kb_id=kb_id,
                doc_id=doc_id,
                current_generation=int(target_manifest.generation),
                current_manifest_id=manifest_id,
                current_source_version=int(expected_source_version),
                current_delete_epoch=int(expected_delete_epoch),
                current_revision_digest=live_digest,
                version=1,
                updated_at=now_ts,
            )
            db.add(pub)
        else:
            pub.current_generation = int(target_manifest.generation)
            pub.current_manifest_id = manifest_id
            pub.current_source_version = int(expected_source_version)
            pub.current_delete_epoch = int(expected_delete_epoch)
            pub.current_revision_digest = live_digest
            pub.version = int(pub.version or 1) + 1
            pub.updated_at = now_ts

        target.state = "succeeded"
        target.publication_ref = manifest_id
        target.finished_at = now_ts
        target.claimed_by = None
        target.claim_expires_at = None
        target.updated_at = now_ts

        audit_op = operator_id if operator_id is not None else job.requested_by
        db.add(
            AdminLog(
                user_id=audit_op,
                operator_id=audit_op,
                kb_id=kb_id,
                trace_id=job.trace_id,
                action="publication_committed",
                resource="publication",
                resource_id=manifest_id,
                details=json.dumps(
                    {
                        "job_id": int(job_id),
                        "doc_id": doc_id,
                        "generation": int(target_manifest.generation),
                        "revision_digest": live_digest,
                    },
                    sort_keys=True,
                ),
                status="success",
            )
        )
        db.flush()
        record_audit_event_tx(
            db,
            event_id=f"pub_commit:{manifest_id}",
            action="publication_committed",
            resource="publication",
            resource_id=manifest_id,
            outcome="success",
            trace_id=job.trace_id,
            actor_id=int(audit_op) if audit_op is not None else None,
            scope_type="kb",
            tenant_id=getattr(job, "tenant_id", None),
            project_id=getattr(job, "project_id", None),
            kb_id=kb_id,
            source_plane="python_worker",
            delivery_mode="same_tx",
            details={
                "job_id": int(job_id),
                "doc_id": doc_id,
                "generation": int(target_manifest.generation),
                "revision_digest": live_digest,
            },
        )

        if before_commit_hook is not None:
            before_commit_hook()

        target_id = int(target.id)
        gen_num = int(target_manifest.generation)
        db.commit()
    except Exception:
        db.rollback()
        raise

    if aggregate_parent:
        from admin.services.job_service import job_service

        job_service.aggregate_job_targets(db, int(job_id), commit=True)

    return {
        "job_id": int(job_id),
        "target_id": target_id,
        "publication_ref": manifest_id,
        "generation": gen_num,
        "revision_digest": live_digest,
        "replayed": False,
    }


def acquire_reader_pin(
    db: Session,
    *,
    manifest_id: str,
    reader_id: str,
    ttl_seconds: int = 120,
    pin_id: Optional[str] = None,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> PublicationReaderPin:
    """Acquire a finite reader lease pin on a `published` or `retired` manifest."""
    if not str(reader_id or "").strip():
        raise ValueError("reader_id is required")
    if int(ttl_seconds) <= 0:
        raise ValueError("ttl_seconds must be positive")
    is_pg = _is_pg(db)
    try:
        mq = (
            db.query(PublicationManifest)
            .filter(PublicationManifest.manifest_id == manifest_id)
            .order_by(PublicationManifest.manifest_id.asc())
        )
        if is_pg:
            mq = mq.populate_existing().with_for_update()
        manifest = mq.first()
        if manifest is None:
            raise ManifestNotFoundError(f"manifest {manifest_id} not found")
        if str(manifest.state) not in {"published", "retired"}:
            raise PublicationError(
                "PIN_STATE_INVALID",
                f"cannot pin manifest {manifest_id} in state={manifest.state}",
            )

        now_utc = _db_clock(db, now_fn)
        created_ts = _storage_timestamp(db, now_utc)
        expires_ts = _storage_timestamp(db, now_utc + timedelta(seconds=int(ttl_seconds)))
        pin = PublicationReaderPin(
            pin_id=pin_id or f"pin-{uuid.uuid4().hex}",
            manifest_id=manifest.manifest_id,
            kb_id=manifest.kb_id,
            doc_id=manifest.doc_id,
            generation=int(manifest.generation),
            reader_id=str(reader_id),
            expires_at=expires_ts,
            released_at=None,
            created_at=created_ts,
        )
        db.add(pin)
        db.commit()
        db.refresh(pin)
        return pin
    except Exception:
        db.rollback()
        raise


def release_reader_pin(
    db: Session,
    *,
    pin_id: str,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Optional[PublicationReaderPin]:
    """Explicitly release an active reader pin."""
    is_pg = _is_pg(db)
    try:
        pq = (
            db.query(PublicationReaderPin)
            .filter(PublicationReaderPin.pin_id == pin_id)
            .order_by(PublicationReaderPin.pin_id.asc())
        )
        if is_pg:
            pq = pq.populate_existing().with_for_update()
        pin = pq.first()
        if pin is None:
            db.rollback()
            return None
        if pin.released_at is None:
            pin.released_at = _storage_timestamp(db, _db_clock(db, now_fn))
            db.commit()
            db.refresh(pin)
        else:
            db.rollback()
        return pin
    except Exception:
        db.rollback()
        raise


def _has_table(db: Session, table_name: str) -> bool:
    if _is_pg(db):
        row = db.execute(
            text(
                "SELECT 1 FROM information_schema.tables "
                "WHERE table_schema = ANY(current_schemas(false)) AND table_name = :t LIMIT 1"
            ),
            {"t": table_name},
        ).scalar()
        return bool(row)
    row = db.execute(
        text("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = :t LIMIT 1"),
        {"t": table_name},
    ).scalar()
    return bool(row)


def claim_manifest_for_gc(
    db: Session,
    *,
    manifest_id: str,
    cleaner_id: str,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Attempt exclusive P1a-locked GC claim on a retired manifest; fails closed on any active guard."""
    return _prepare_manifest_gc_claim(
        db,
        manifest_id=manifest_id,
        cleaner_id=cleaner_id,
        allow_cleaning_resume=False,
        now_fn=now_fn,
    )


def resume_cleaning_manifest_for_gc(
    db: Session,
    *,
    manifest_id: str,
    cleaner_id: str,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Re-verify Stage 8 §P1a protections on partial-failure state='cleaning' manifest before resuming incomplete legs."""
    return _prepare_manifest_gc_claim(
        db,
        manifest_id=manifest_id,
        cleaner_id=cleaner_id,
        allow_cleaning_resume=True,
        now_fn=now_fn,
    )


def _prepare_manifest_gc_claim(
    db: Session,
    *,
    manifest_id: str,
    cleaner_id: str,
    allow_cleaning_resume: bool,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    if not str(cleaner_id or "").strip():
        raise ValueError("cleaner_id is required")
    is_pg = _is_pg(db)
    try:
        meta = db.execute(
            text("SELECT kb_id, doc_id FROM publication_manifests WHERE manifest_id = :mid"),
            {"mid": manifest_id},
        ).fetchone()
        if meta is None:
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "MANIFEST_NOT_FOUND"}
        kb_id, doc_id = str(meta[0]), str(meta[1])

        # P1a: document_publications -> publication_manifests -> publication_reader_pins -> admin_job_targets -> document_upload_stagings
        pq = (
            db.query(DocumentPublication)
            .filter(DocumentPublication.kb_id == kb_id, DocumentPublication.doc_id == doc_id)
            .order_by(DocumentPublication.kb_id.asc(), DocumentPublication.doc_id.asc())
        )
        if is_pg:
            pq = pq.populate_existing().with_for_update()
        pub = pq.first()

        mq = (
            db.query(PublicationManifest)
            .filter(PublicationManifest.manifest_id == manifest_id)
            .order_by(PublicationManifest.manifest_id.asc())
        )
        if is_pg:
            mq = mq.populate_existing().with_for_update()
        manifest = mq.first()
        if manifest is None:
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "MANIFEST_NOT_FOUND"}

        pin_q = (
            db.query(PublicationReaderPin)
            .filter(PublicationReaderPin.manifest_id == manifest_id)
            .order_by(PublicationReaderPin.pin_id.asc())
        )
        if is_pg:
            pin_q = pin_q.populate_existing().with_for_update()
        pins = pin_q.all()

        # Check 1: gc_legs_json well-formed with required artifact keys.
        try:
            legs_raw = json.loads(str(manifest.gc_legs_json or ""))
        except (TypeError, ValueError):
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "INVALID_GC_LEGS"}
        if not isinstance(legs_raw, dict):
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "INVALID_GC_LEGS"}
        file_key = str(legs_raw.get("file") or "").strip()
        graph_key = str(legs_raw.get("graph") or "").strip()
        if "vector" not in legs_raw or not file_key or not graph_key:
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "MISSING_GC_LEG_KEY"}
        vector_key = str(legs_raw.get("vector") or "").strip()
        vector_unconfigured = (
            str(manifest.vector_status) in {"skipped", "unavailable"}
            and not bool(manifest.vector_required)
            and not str(manifest.vector_namespace or "").strip()
        )
        if not vector_key and not vector_unconfigured:
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "MISSING_VECTOR_LEG_KEY"}

        # Check 2: state matches expected ('retired' or resumable 'cleaning' with full_purged=False) and not current pointer.
        allowed_states = {"cleaning"} if allow_cleaning_resume else {"retired"}
        if (
            str(manifest.state) not in allowed_states
            or (allow_cleaning_resume and bool(manifest.full_purged))
            or (pub is not None and str(pub.current_manifest_id) == manifest_id)
        ):
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "NOT_RETIRED_OR_CURRENT"}

        # Check 3: legal_hold / history_hold.
        if bool(manifest.legal_hold) or bool(manifest.history_hold):
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "HOLD_ACTIVE"}

        # Check 4: retention_until <= db_now.
        if manifest.retention_until is None:
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "RETENTION_NOT_SET"}
        if is_pg and now_fn is None:
            ret_expired = db.execute(
                text(
                    "SELECT CASE WHEN retention_until <= clock_timestamp() THEN 1 ELSE 0 END "
                    "FROM publication_manifests WHERE manifest_id = :mid"
                ),
                {"mid": manifest_id},
            ).scalar()
            if int(ret_expired or 0) != 1:
                db.rollback()
                return {"claimed": False, "manifest_id": manifest_id, "reason": "RETENTION_NOT_EXPIRED"}
        else:
            now_utc = _now_utc(now_fn)
            if not (_as_utc(manifest.retention_until) <= now_utc):
                db.rollback()
                return {"claimed": False, "manifest_id": manifest_id, "reason": "RETENTION_NOT_EXPIRED"}

        # Check 5: zero active reader pins.
        if is_pg and now_fn is None:
            active_pins = db.execute(
                text(
                    "SELECT COUNT(*) FROM publication_reader_pins "
                    "WHERE manifest_id = :mid AND released_at IS NULL AND expires_at > clock_timestamp()"
                ),
                {"mid": manifest_id},
            ).scalar()
            if int(active_pins or 0) > 0:
                db.rollback()
                return {"claimed": False, "manifest_id": manifest_id, "reason": "ACTIVE_READER_PIN"}
        else:
            now_utc = _now_utc(now_fn)
            for p in pins:
                if p.released_at is None and _as_utc(p.expires_at) > now_utc:
                    db.rollback()
                    return {"claimed": False, "manifest_id": manifest_id, "reason": "ACTIVE_READER_PIN"}

        # Check 6 (NOTE-8A-V2-02 & BLOCKER-8A-01): Live admin_job_targets + document_upload_stagings guard.
        tq = (
            db.query(AdminJobTarget)
            .filter(
                AdminJobTarget.kb_id == kb_id,
                AdminJobTarget.doc_id == doc_id,
                AdminJobTarget.state.in_(("pending", "running")),
            )
            .order_by(AdminJobTarget.kb_id.asc(), AdminJobTarget.doc_id.asc())
        )
        if is_pg:
            tq = tq.populate_existing().with_for_update()
        if tq.first() is not None:
            db.rollback()
            return {"claimed": False, "manifest_id": manifest_id, "reason": "LIVE_JOB_TARGET"}

        if _has_table(db, "document_upload_stagings"):
            staging_sql = (
                "SELECT staging_id, state, staged_rel_path, bound_doc_id "
                "FROM document_upload_stagings "
                "WHERE kb_id = :kb_id AND state IN ('staged', 'bound') "
                "ORDER BY staging_id ASC"
            )
            if is_pg:
                staging_sql += " FOR UPDATE"
            st_rows = db.execute(text(staging_sql), {"kb_id": kb_id}).fetchall()
            m_staging_id = str(manifest.staging_id or "").strip()
            m_file_key = str(manifest.file_key or "").strip()
            for sid, st_state, st_path, bound_doc in st_rows:
                id_or_path_match = (
                    (bool(m_staging_id) and str(sid) == m_staging_id)
                    or str(st_path or "") in {file_key, m_file_key}
                )
                if not id_or_path_match:
                    continue
                if str(st_state) == "staged" or (str(st_state) == "bound" and str(bound_doc or "") == doc_id):
                    db.rollback()
                    return {"claimed": False, "manifest_id": manifest_id, "reason": "LIVE_STAGING_BINDING"}

        # All 7 checks passed -> claim or preserve cleaning lease, seed missing ledger rows only.
        now_ts = _storage_timestamp(db, _db_clock(db, now_fn))
        if (
            allow_cleaning_resume
            and str(manifest.state) == "cleaning"
            and str(manifest.cleaning_claimed_by or "") == str(cleaner_id)
            and int(manifest.cleaning_epoch or 0) >= 1
        ):
            new_epoch = int(manifest.cleaning_epoch)
        else:
            new_epoch = int(manifest.cleaning_epoch or 0) + 1
        manifest.state = "cleaning"
        manifest.cleaning_claimed_by = cleaner_id
        manifest.cleaning_epoch = new_epoch
        manifest.full_purged = False
        manifest.updated_at = now_ts

        existing_legs = {
            row.leg: row
            for row in (
                db.query(PublicationGCLedger)
                .filter(PublicationGCLedger.manifest_id == manifest_id)
                .order_by(PublicationGCLedger.id.asc())
                .all()
            )
        }
        leg_defs = [
            ("file", file_key, "pending"),
            ("graph", graph_key, "pending"),
            ("vector", vector_key, "skipped" if (not vector_key and vector_unconfigured) else "pending"),
        ]
        for leg_name, akey, init_status in leg_defs:
            row = existing_legs.get(leg_name)
            if row is None:
                db.add(
                    PublicationGCLedger(
                        manifest_id=manifest_id,
                        leg=leg_name,
                        artifact_key=akey,
                        status=init_status,
                        attempts=0,
                        last_error=None,
                        updated_at=now_ts,
                    )
                )
            elif row.status not in {"done", "skipped"}:
                row.artifact_key = akey
                row.status = init_status
                row.updated_at = now_ts

        db.commit()
        return {
            "claimed": True,
            "manifest_id": manifest_id,
            "cleaning_epoch": new_epoch,
            "cleaning_claimed_by": cleaner_id,
        }
    except Exception:
        db.rollback()
        raise


def reconcile_manifest_gc(
    db: Session,
    *,
    manifest_id: str,
    cleaner_id: str,
    cleaning_epoch: int,
    deleters: Dict[str, Callable[[str], None]],
    fail_after_leg: Optional[str] = None,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> Dict[str, Any]:
    """Execute fenced, crash-recoverable, idempotent per-leg artifact deletion & ledger reconciliation."""
    is_pg = _is_pg(db)
    deleted_calls = 0

    mq = (
        db.query(PublicationManifest)
        .filter(PublicationManifest.manifest_id == manifest_id)
        .order_by(PublicationManifest.manifest_id.asc())
    )
    if is_pg:
        mq = mq.populate_existing().with_for_update()
    manifest = mq.first()
    if manifest is None:
        db.rollback()
        raise ManifestNotFoundError(f"manifest {manifest_id} not found")
    if str(manifest.state) == "purged" and bool(manifest.full_purged):
        db.rollback()
        return {
            "manifest_id": manifest_id,
            "state": "purged",
            "full_purged": True,
            "deleted_calls": 0,
            "replayed": True,
        }
    if (
        str(manifest.state) != "cleaning"
        or int(manifest.cleaning_epoch or 0) != int(cleaning_epoch)
        or str(manifest.cleaning_claimed_by or "") != str(cleaner_id)
    ):
        db.rollback()
        raise GCFencingError(
            f"manifest {manifest_id} GC fence mismatch: state={manifest.state}, "
            f"epoch={manifest.cleaning_epoch}/{cleaning_epoch}, owner={manifest.cleaning_claimed_by}/{cleaner_id}"
        )
    legs_to_visit = [
        str(row.leg)
        for row in (
            db.query(PublicationGCLedger)
            .filter(PublicationGCLedger.manifest_id == manifest_id)
            .order_by(PublicationGCLedger.id.asc())
            .all()
        )
    ]
    db.rollback()

    for leg_name in legs_to_visit:
        mq = (
            db.query(PublicationManifest)
            .filter(PublicationManifest.manifest_id == manifest_id)
            .order_by(PublicationManifest.manifest_id.asc())
        )
        if is_pg:
            mq = mq.populate_existing().with_for_update()
        manifest = mq.first()
        if manifest is None:
            db.rollback()
            raise ManifestNotFoundError(f"manifest {manifest_id} disappeared during GC")
        if str(manifest.state) == "purged" and bool(manifest.full_purged):
            db.rollback()
            return {
                "manifest_id": manifest_id,
                "state": "purged",
                "full_purged": True,
                "deleted_calls": deleted_calls,
                "replayed": True,
            }
        if (
            str(manifest.state) != "cleaning"
            or int(manifest.cleaning_epoch or 0) != int(cleaning_epoch)
            or str(manifest.cleaning_claimed_by or "") != str(cleaner_id)
        ):
            db.rollback()
            raise GCFencingError(f"GC fencing lost before leg={leg_name}")

        lq = (
            db.query(PublicationGCLedger)
            .filter(
                PublicationGCLedger.manifest_id == manifest_id,
                PublicationGCLedger.leg == leg_name,
            )
            .order_by(PublicationGCLedger.id.asc())
        )
        if is_pg:
            lq = lq.populate_existing().with_for_update()
        ledger_row = lq.first()
        if ledger_row is None:
            db.rollback()
            raise PublicationError("MISSING_GC_LEDGER", f"ledger leg {leg_name} missing for {manifest_id}")
        if str(ledger_row.status) in {"done", "skipped"}:
            db.rollback()
            continue
        cur_artifact_key = str(ledger_row.artifact_key)
        db.rollback()

        deleter = deleters.get(leg_name)
        if deleter is None:
            raise PublicationError("MISSING_DELETER", f"no deleter configured for leg={leg_name}")

        deleter_err: Optional[Exception] = None
        try:
            deleter(cur_artifact_key)
            deleted_calls += 1
        except Exception as exc:  # noqa: BLE001
            deleter_err = exc

        try:
            mq = (
                db.query(PublicationManifest)
                .filter(PublicationManifest.manifest_id == manifest_id)
                .order_by(PublicationManifest.manifest_id.asc())
            )
            if is_pg:
                mq = mq.populate_existing().with_for_update()
            manifest = mq.first()
            if (
                manifest is None
                or str(manifest.state) != "cleaning"
                or int(manifest.cleaning_epoch or 0) != int(cleaning_epoch)
                or str(manifest.cleaning_claimed_by or "") != str(cleaner_id)
            ):
                raise GCFencingError(f"GC fencing lost after leg={leg_name}")

            lq = (
                db.query(PublicationGCLedger)
                .filter(
                    PublicationGCLedger.manifest_id == manifest_id,
                    PublicationGCLedger.leg == leg_name,
                )
                .order_by(PublicationGCLedger.id.asc())
            )
            if is_pg:
                lq = lq.populate_existing().with_for_update()
            ledger_row = lq.first()
            if ledger_row is None:
                raise PublicationError("MISSING_GC_LEDGER", f"ledger leg {leg_name} missing")

            now_ts = _storage_timestamp(db, _db_clock(db, now_fn))
            ledger_row.attempts = int(ledger_row.attempts or 0) + 1
            ledger_row.updated_at = now_ts
            if deleter_err is None:
                ledger_row.status = "done"
                ledger_row.last_error = None
            else:
                ledger_row.status = "failed"
                ledger_row.last_error = str(deleter_err)[:500]
            db.commit()
        except Exception:
            db.rollback()
            raise

        if deleter_err is not None:
            raise deleter_err
        if fail_after_leg is not None and leg_name == fail_after_leg:
            raise RuntimeError(f"injected GC failure after leg={leg_name}")

    try:
        mq = (
            db.query(PublicationManifest)
            .filter(PublicationManifest.manifest_id == manifest_id)
            .order_by(PublicationManifest.manifest_id.asc())
        )
        if is_pg:
            mq = mq.populate_existing().with_for_update()
        manifest = mq.first()
        if (
            manifest is None
            or str(manifest.state) != "cleaning"
            or int(manifest.cleaning_epoch or 0) != int(cleaning_epoch)
            or str(manifest.cleaning_claimed_by or "") != str(cleaner_id)
        ):
            raise GCFencingError("GC fencing lost before final purge commit")

        all_legs = (
            db.query(PublicationGCLedger)
            .filter(PublicationGCLedger.manifest_id == manifest_id)
            .order_by(PublicationGCLedger.id.asc())
            .all()
        )
        if len(all_legs) < 3 or any(str(row.status) not in {"done", "skipped"} for row in all_legs):
            raise PublicationError("INCOMPLETE_GC_LEGS", "not all GC legs done/skipped")

        now_ts = _storage_timestamp(db, _db_clock(db, now_fn))
        manifest.full_purged = True
        manifest.state = "purged"
        manifest.updated_at = now_ts
        db.add(
            AdminLog(
                kb_id=manifest.kb_id,
                action="publication_purged",
                resource="publication",
                resource_id=manifest_id,
                details=json.dumps({"cleaning_epoch": int(cleaning_epoch), "cleaner_id": cleaner_id}),
                status="success",
            )
        )
        db.flush()
        kb_scope = (
            db.query(KnowledgeBase.tenant_id, KnowledgeBase.project_id)
            .filter(KnowledgeBase.id == manifest.kb_id)
            .first()
        )
        record_audit_event_tx(
            db,
            event_id=f"pub_gc_purge:{manifest_id}:{int(cleaning_epoch)}",
            action="gc_reconciled",
            resource="publication_manifest",
            resource_id=manifest_id,
            outcome="success",
            scope_type="kb",
            tenant_id=kb_scope[0] if kb_scope else None,
            project_id=kb_scope[1] if kb_scope else None,
            kb_id=manifest.kb_id,
            source_plane="python_worker",
            delivery_mode="same_tx",
            details={"cleaning_epoch": int(cleaning_epoch), "cleaner_id": cleaner_id, "deleted_calls": deleted_calls},
        )
        db.commit()
    except Exception:
        db.rollback()
        raise

    return {
        "manifest_id": manifest_id,
        "state": "purged",
        "full_purged": True,
        "deleted_calls": deleted_calls,
        "replayed": False,
    }


def build_default_file_gc_deleter(storage_root: Optional[Path] = None) -> Callable[[str], None]:
    """Return file-leg GC deleter covering local storage and active S3/MinIO/OSS."""
    from services.object_storage_service import build_file_gc_deleter

    return build_file_gc_deleter(storage_root=storage_root)
