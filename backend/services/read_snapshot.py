"""Authoritative pinned ReadSnapshot gate for Python retrieval and DocQA pipelines (GI-WO-055.01..03)."""
from __future__ import annotations

import json
import uuid
from dataclasses import dataclass, field
from datetime import datetime, timedelta
from typing import Callable, Dict, Iterable, List, Optional, Tuple

from sqlalchemy import text
from sqlalchemy.orm import Session

from admin.models import (
    AdminUser,
    DocumentPublication,
    KnowledgeBaseDocument,
    PublicationManifest,
    PublicationReaderPin,
)
from services.publication_service import (
    AuthorizationRevokedError,
    PublicationError,
    _as_utc,
    _db_clock,
    _is_pg,
    _now_utc,
    _storage_timestamp,
)


class ReadSnapshotError(PublicationError):
    """Base fail-closed error for ReadSnapshot validation and verification gates."""


class DocumentTombstonedError(ReadSnapshotError):
    def __init__(self, message: str = "document deleted, tombstoned, or delete_epoch changed") -> None:
        super().__init__("DOCUMENT_TOMBSTONED", message)


class SnapshotExpiredError(ReadSnapshotError):
    def __init__(self, message: str = "read snapshot pin expired") -> None:
        super().__init__("SNAPSHOT_EXPIRED", message)


class SnapshotPinLostError(SnapshotExpiredError):
    def __init__(self, message: str = "read snapshot pin missing or released") -> None:
        PublicationError.__init__(self, "SNAPSHOT_EXPIRED", message)


class SnapshotManifestInvalidError(ReadSnapshotError):
    def __init__(self, message: str = "requested manifest invalid, out of scope, or purged/cleaning") -> None:
        super().__init__("SNAPSHOT_MANIFEST_INVALID", message)


@dataclass(frozen=True)
class AllowedDocumentSnapshot:
    kb_id: str
    doc_id: str
    generation: int
    manifest_id: str
    manifest_state: str
    delete_epoch: int
    source_version: Optional[int]
    revision_digest: str
    graph_namespace: str
    vector_namespace: Optional[str]
    graph_status: str
    vector_status: str
    chunk_revisions: Dict[str, int] = field(default_factory=dict)


@dataclass(frozen=True)
class ReadSnapshot:
    snapshot_id: str
    reader_id: str
    operator_id: Optional[int]
    expected_auth_version: Optional[int]
    require_auth_version: bool
    kb_ids: Tuple[str, ...]
    allowed_docs: Dict[Tuple[str, str], AllowedDocumentSnapshot]
    pin_ids: Tuple[str, ...]
    manifest_pin_map: Dict[str, str]
    historical_replay: bool = False

    def get_allowed(self, kb_id: str, doc_id: str) -> Optional[AllowedDocumentSnapshot]:
        return self.allowed_docs.get((str(kb_id or "").strip(), str(doc_id or "").strip()))

    def is_authorized_for(self, kb_id: str, doc_id: str, generation: Optional[int] = None) -> bool:
        allowed = self.get_allowed(kb_id, doc_id)
        if allowed is None:
            return False
        if generation is not None and int(generation) != int(allowed.generation):
            return False
        return True

    def allows_source(self, kb_id: str, doc_id: str, generation: int) -> bool:
        return self.is_authorized_for(kb_id, doc_id, generation=int(generation))


def _clean_unique_strs(values: Optional[Iterable[str]]) -> List[str]:
    out: List[str] = []
    seen: set[str] = set()
    for val in values or []:
        s = str(val or "").strip()
        if s and s not in seen:
            seen.add(s)
            out.append(s)
    return out


def _parse_chunk_revision_set_json(raw: Optional[str]) -> Dict[str, int]:
    try:
        parsed = json.loads(str(raw or "{}"))
    except (TypeError, ValueError):
        return {}
    if not isinstance(parsed, dict):
        return {}
    out: Dict[str, int] = {}
    for cid, rev in parsed.items():
        c = str(cid or "").strip()
        if not c:
            continue
        try:
            out[c] = int(rev)
        except (TypeError, ValueError):
            continue
    return out


def open_read_snapshot(
    db: Session,
    *,
    kb_ids: Iterable[str],
    doc_ids: Optional[Iterable[str]] = None,
    manifest_ids: Optional[Iterable[str]] = None,
    reader_id: str,
    ttl_seconds: int = 120,
    operator_id: Optional[int] = None,
    expected_auth_version: Optional[int] = None,
    require_auth_version: bool = False,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> ReadSnapshot:
    """Open a finite pin-protected ReadSnapshot strictly in §P1a lock order."""
    clean_kbs = _clean_unique_strs(kb_ids)
    if not clean_kbs:
        raise ValueError("kb_ids must be non-empty")
    clean_reader = str(reader_id or "").strip()
    if not clean_reader:
        raise ValueError("reader_id must be non-empty")
    if int(ttl_seconds) <= 0:
        raise ValueError("ttl_seconds must be positive")

    clean_docs = _clean_unique_strs(doc_ids) if doc_ids is not None else []
    clean_manifests = _clean_unique_strs(manifest_ids) if manifest_ids is not None else []

    if require_auth_version:
        if operator_id is None or int(operator_id) < 1 or expected_auth_version is None or int(expected_auth_version) < 1:
            raise AuthorizationRevokedError("require_auth_version requires valid operator_id and expected_auth_version")

    is_pg = _is_pg(db)
    try:
        if operator_id is not None:
            uq = (
                db.query(AdminUser)
                .filter(AdminUser.id == int(operator_id))
                .order_by(AdminUser.id.asc())
            )
            if is_pg:
                uq = uq.populate_existing().with_for_update()
            user = uq.first()
            if user is None or not bool(user.is_active):
                raise AuthorizationRevokedError("operator missing or inactive")
            if require_auth_version or expected_auth_version is not None:
                if int(user.auth_version or 1) != int(expected_auth_version):
                    raise AuthorizationRevokedError(
                        f"auth_version mismatch: db={user.auth_version} expected={expected_auth_version}"
                    )

        dq = db.query(KnowledgeBaseDocument).filter(KnowledgeBaseDocument.kb_id.in_(clean_kbs))
        if doc_ids is not None:
            if not clean_docs:
                dq = dq.filter(text("1 = 0"))
            else:
                dq = dq.filter(KnowledgeBaseDocument.doc_id.in_(clean_docs))
        dq = dq.order_by(KnowledgeBaseDocument.kb_id.asc(), KnowledgeBaseDocument.doc_id.asc())
        if is_pg:
            dq = dq.populate_existing().with_for_update()
        doc_rows = dq.all()

        active_docs: Dict[Tuple[str, str], KnowledgeBaseDocument] = {}
        all_docs_by_key: Dict[Tuple[str, str], KnowledgeBaseDocument] = {}
        for row in doc_rows:
            key = (str(row.kb_id), str(row.doc_id))
            all_docs_by_key[key] = row
            status_val = str(row.status if row.status is not None else "active").strip().lower()
            if row.deleted_at is None and status_val != "deleted":
                active_docs[key] = row

        resolved_pairs: List[Tuple[KnowledgeBaseDocument, PublicationManifest, Dict[str, int]]] = []

        if not clean_manifests:
            pq = db.query(DocumentPublication).filter(DocumentPublication.kb_id.in_(clean_kbs))
            if doc_ids is not None:
                if not clean_docs:
                    pq = pq.filter(text("1 = 0"))
                else:
                    pq = pq.filter(DocumentPublication.doc_id.in_(clean_docs))
            pq = pq.order_by(DocumentPublication.kb_id.asc(), DocumentPublication.doc_id.asc())
            if is_pg:
                pq = pq.populate_existing().with_for_update()
            pubs = pq.all()

            candidate_mids = sorted({str(p.current_manifest_id) for p in pubs if str(p.current_manifest_id or "").strip()})
            manifests_by_id: Dict[str, PublicationManifest] = {}
            if candidate_mids:
                mq = (
                    db.query(PublicationManifest)
                    .filter(PublicationManifest.manifest_id.in_(candidate_mids))
                    .order_by(PublicationManifest.manifest_id.asc())
                )
                if is_pg:
                    mq = mq.populate_existing().with_for_update()
                for m in mq.all():
                    manifests_by_id[str(m.manifest_id)] = m

            for pub in pubs:
                doc_key = (str(pub.kb_id), str(pub.doc_id))
                doc_row = active_docs.get(doc_key)
                if doc_row is None:
                    continue
                m = manifests_by_id.get(str(pub.current_manifest_id))
                if m is None or str(m.state) != "published":
                    continue
                if str(m.kb_id) != str(pub.kb_id) or str(m.doc_id) != str(pub.doc_id):
                    continue
                if int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0):
                    continue
                chunk_revs = _parse_chunk_revision_set_json(m.chunk_revision_set_json)
                if not chunk_revs:
                    cr_rows = db.execute(
                        text(
                            "SELECT chunk_id, content_revision FROM chunk_revisions "
                            "WHERE kb_id = :kb_id AND doc_id = :doc_id AND revision_status = 'current' "
                            "ORDER BY chunk_id ASC"
                        ),
                        {"kb_id": str(pub.kb_id), "doc_id": str(pub.doc_id)},
                    ).fetchall()
                    chunk_revs = {str(r[0]): int(r[1]) for r in cr_rows}
                resolved_pairs.append((doc_row, m, chunk_revs))
        else:
            mq = (
                db.query(PublicationManifest)
                .filter(PublicationManifest.manifest_id.in_(sorted(clean_manifests)))
                .order_by(PublicationManifest.manifest_id.asc())
            )
            if is_pg:
                mq = mq.populate_existing().with_for_update()
            manifests_by_id = {str(m.manifest_id): m for m in mq.all()}

            seen_doc_keys: set[Tuple[str, str]] = set()
            kb_set = set(clean_kbs)
            doc_set = set(clean_docs) if doc_ids is not None else None
            for mid in sorted(clean_manifests):
                m = manifests_by_id.get(mid)
                if m is None:
                    raise SnapshotManifestInvalidError(f"manifest {mid} not found")
                if str(m.kb_id) not in kb_set:
                    raise SnapshotManifestInvalidError(f"manifest {mid} kb_id={m.kb_id} out of scope")
                if doc_set is not None and str(m.doc_id) not in doc_set:
                    raise SnapshotManifestInvalidError(f"manifest {mid} doc_id={m.doc_id} out of scope")
                doc_key = (str(m.kb_id), str(m.doc_id))
                if doc_key in seen_doc_keys:
                    raise SnapshotManifestInvalidError(f"multiple manifests specified for {doc_key}")
                seen_doc_keys.add(doc_key)

                doc_row = active_docs.get(doc_key)
                if doc_row is None:
                    if doc_key in all_docs_by_key:
                        raise DocumentTombstonedError(f"document {doc_key} deleted or tombstoned")
                    raise SnapshotManifestInvalidError(f"document {doc_key} missing for manifest {mid}")
                if str(m.state) not in {"published", "retired"}:
                    raise SnapshotManifestInvalidError(
                        f"manifest {mid} in state={m.state} cannot be pinned for read snapshot"
                    )
                if int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0):
                    raise SnapshotManifestInvalidError(
                        f"manifest {mid} delete_epoch={m.delete_epoch} mismatches document delete_epoch={doc_row.delete_epoch}"
                    )

                chunk_revs = _parse_chunk_revision_set_json(m.chunk_revision_set_json)
                if not chunk_revs and str(m.state) == "published":
                    cr_rows = db.execute(
                        text(
                            "SELECT chunk_id, content_revision FROM chunk_revisions "
                            "WHERE kb_id = :kb_id AND doc_id = :doc_id AND revision_status = 'current' "
                            "ORDER BY chunk_id ASC"
                        ),
                        {"kb_id": str(m.kb_id), "doc_id": str(m.doc_id)},
                    ).fetchall()
                    chunk_revs = {str(r[0]): int(r[1]) for r in cr_rows}
                resolved_pairs.append((doc_row, m, chunk_revs))

        if not resolved_pairs:
            db.rollback()
            return ReadSnapshot(
                snapshot_id=f"rs-{uuid.uuid4().hex}",
                reader_id=clean_reader,
                operator_id=int(operator_id) if operator_id is not None else None,
                expected_auth_version=int(expected_auth_version) if expected_auth_version is not None else None,
                require_auth_version=bool(require_auth_version),
                kb_ids=tuple(clean_kbs),
                allowed_docs={},
                pin_ids=(),
                manifest_pin_map={},
                historical_replay=bool(clean_manifests),
            )

        now_utc = _db_clock(db, now_fn)
        created_ts = _storage_timestamp(db, now_utc)
        expires_ts = _storage_timestamp(db, now_utc + timedelta(seconds=int(ttl_seconds)))

        allowed_docs: Dict[Tuple[str, str], AllowedDocumentSnapshot] = {}
        pin_ids: List[str] = []
        manifest_pin_map: Dict[str, str] = {}

        for doc_row, m, chunk_revs in sorted(resolved_pairs, key=lambda pair: str(pair[1].manifest_id)):
            pin_id = f"pin-{uuid.uuid4().hex}"
            db.add(
                PublicationReaderPin(
                    pin_id=pin_id,
                    manifest_id=str(m.manifest_id),
                    kb_id=str(m.kb_id),
                    doc_id=str(m.doc_id),
                    generation=int(m.generation),
                    reader_id=clean_reader,
                    expires_at=expires_ts,
                    released_at=None,
                    created_at=created_ts,
                )
            )
            pin_ids.append(pin_id)
            manifest_pin_map[str(m.manifest_id)] = pin_id
            allowed_docs[(str(m.kb_id), str(m.doc_id))] = AllowedDocumentSnapshot(
                kb_id=str(m.kb_id),
                doc_id=str(m.doc_id),
                generation=int(m.generation),
                manifest_id=str(m.manifest_id),
                manifest_state=str(m.state),
                delete_epoch=int(m.delete_epoch or 0),
                source_version=int(m.source_version) if m.source_version is not None else None,
                revision_digest=str(m.revision_digest),
                graph_namespace=str(m.graph_namespace),
                vector_namespace=str(m.vector_namespace) if m.vector_namespace is not None else None,
                graph_status=str(m.graph_status),
                vector_status=str(m.vector_status),
                chunk_revisions=dict(chunk_revs),
            )

        db.commit()
        return ReadSnapshot(
            snapshot_id=f"rs-{uuid.uuid4().hex}",
            reader_id=clean_reader,
            operator_id=int(operator_id) if operator_id is not None else None,
            expected_auth_version=int(expected_auth_version) if expected_auth_version is not None else None,
            require_auth_version=bool(require_auth_version),
            kb_ids=tuple(clean_kbs),
            allowed_docs=allowed_docs,
            pin_ids=tuple(pin_ids),
            manifest_pin_map=manifest_pin_map,
            historical_replay=bool(clean_manifests),
        )
    except Exception:
        db.rollback()
        raise


def verify_read_snapshot_active(
    db: Session,
    snapshot: ReadSnapshot,
    *,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> None:
    """Re-verify principal auth_version, document delete/tombstone status, and unexpired unreleased pins."""
    is_pg = _is_pg(db)
    try:
        if snapshot.operator_id is not None or snapshot.require_auth_version:
            if snapshot.operator_id is None or int(snapshot.operator_id) < 1:
                raise AuthorizationRevokedError("snapshot missing operator_id under require_auth_version")
            if snapshot.require_auth_version and (snapshot.expected_auth_version is None or int(snapshot.expected_auth_version) < 1):
                raise AuthorizationRevokedError("snapshot missing expected_auth_version")
            uq = (
                db.query(AdminUser)
                .filter(AdminUser.id == int(snapshot.operator_id))
                .order_by(AdminUser.id.asc())
            )
            if is_pg:
                uq = uq.populate_existing()
            user = uq.first()
            if user is None or not bool(user.is_active):
                raise AuthorizationRevokedError("operator missing or inactive")
            if snapshot.require_auth_version or snapshot.expected_auth_version is not None:
                if int(user.auth_version or 1) != int(snapshot.expected_auth_version):
                    raise AuthorizationRevokedError(
                        f"auth_version revoked: db={user.auth_version} expected={snapshot.expected_auth_version}"
                    )

        if snapshot.allowed_docs:
            doc_keys = sorted(snapshot.allowed_docs.keys())
            kb_set = sorted({k for k, _ in doc_keys})
            doc_set = sorted({d for _, d in doc_keys})
            dq = (
                db.query(KnowledgeBaseDocument)
                .filter(
                    KnowledgeBaseDocument.kb_id.in_(kb_set),
                    KnowledgeBaseDocument.doc_id.in_(doc_set),
                )
                .order_by(KnowledgeBaseDocument.kb_id.asc(), KnowledgeBaseDocument.doc_id.asc())
            )
            if is_pg:
                dq = dq.populate_existing()
            found_docs = {(str(r.kb_id), str(r.doc_id)): r for r in dq.all()}
            for key in doc_keys:
                allowed = snapshot.allowed_docs[key]
                row = found_docs.get(key)
                if row is None:
                    raise DocumentTombstonedError(f"document {key} missing")
                status_val = str(row.status if row.status is not None else "active").strip().lower()
                if row.deleted_at is not None or status_val == "deleted":
                    raise DocumentTombstonedError(f"document {key} tombstoned")
                if int(row.delete_epoch or 0) != int(allowed.delete_epoch):
                    raise DocumentTombstonedError(
                        f"document {key} delete_epoch moved: db={row.delete_epoch} expected={allowed.delete_epoch}"
                    )

        if snapshot.pin_ids:
            pins_sorted = sorted(snapshot.pin_ids)
            if is_pg and now_fn is None:
                rows = db.execute(
                    text(
                        "SELECT pin_id, released_at, CASE WHEN expires_at > clock_timestamp() THEN 1 ELSE 0 END "
                        "FROM publication_reader_pins WHERE pin_id = ANY(:pins) ORDER BY pin_id ASC"
                    ),
                    {"pins": pins_sorted},
                ).fetchall()
                by_pid = {str(r[0]): (r[1], int(r[2] or 0)) for r in rows}
                for pid in pins_sorted:
                    info = by_pid.get(pid)
                    if info is None or info[0] is not None:
                        raise SnapshotPinLostError(f"reader pin {pid} missing or released")
                    if info[1] != 1:
                        raise SnapshotExpiredError(f"reader pin {pid} expired")
            else:
                pq = (
                    db.query(PublicationReaderPin)
                    .filter(PublicationReaderPin.pin_id.in_(pins_sorted))
                    .order_by(PublicationReaderPin.pin_id.asc())
                )
                if is_pg:
                    pq = pq.populate_existing()
                by_pid = {str(p.pin_id): p for p in pq.all()}
                now_utc = _now_utc(now_fn)
                for pid in pins_sorted:
                    pin = by_pid.get(pid)
                    if pin is None or pin.released_at is not None:
                        raise SnapshotPinLostError(f"reader pin {pid} missing or released")
                    if not (_as_utc(pin.expires_at) > now_utc):
                        raise SnapshotExpiredError(f"reader pin {pid} expired")
    finally:
        db.rollback()


def close_read_snapshot(
    db: Session,
    snapshot: Optional[ReadSnapshot],
    *,
    now_fn: Optional[Callable[[], datetime]] = None,
) -> int:
    """Idempotently release all pins owned by `snapshot`."""
    if snapshot is None or not snapshot.pin_ids:
        return 0
    is_pg = _is_pg(db)
    try:
        pins_sorted = sorted(snapshot.pin_ids)
        pq = (
            db.query(PublicationReaderPin)
            .filter(PublicationReaderPin.pin_id.in_(pins_sorted))
            .order_by(PublicationReaderPin.pin_id.asc())
        )
        if is_pg:
            pq = pq.populate_existing().with_for_update()
        pins = pq.all()
        now_ts = _storage_timestamp(db, _db_clock(db, now_fn))
        released_count = 0
        for pin in pins:
            if pin.released_at is None:
                pin.released_at = now_ts
                released_count += 1
        db.commit()
        return released_count
    except Exception:
        db.rollback()
        raise


def verify_space_grant_snapshot(
    space_uid: Optional[str],
    expected_grant_version: Optional[int],
    live_grant_version: Optional[int],
    is_active: bool,
) -> None:
    """Verify additive SharedSpace membership snapshot remains active and un-drifted (ADV-22A-05)."""
    uid = (space_uid or "").strip()
    if not uid:
        return
    if not is_active:
        raise SnapshotPinLostError(f"shared space {uid} membership revoked or inactive")
    if expected_grant_version is not None and live_grant_version != expected_grant_version:
        raise SnapshotPinLostError(
            f"shared space {uid} grant_version drifted ({expected_grant_version} != {live_grant_version})"
        )
