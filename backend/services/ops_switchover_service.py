"""Controlled switchover, fail-closed write freeze, read-only startup compat & digest verification (GI-WO-090.01)."""
from __future__ import annotations

import hashlib
import json
import os
import uuid
from datetime import datetime, timezone
from typing import Any, Callable, Dict, Optional

from sqlalchemy import inspect, text
from sqlalchemy.orm import Session

from admin.models import AdminOpsProtocolState


FROZEN_DIGEST_EXCLUDED_TABLES = frozenset(
    {
        "ops_protocol_state",
        "audit_event_ledger",
        "audit_event_consumptions",
        "admin_logs",
    }
)

FROZEN_SWITCHOVER_STATES = frozenset(
    {
        "migrating",
        "write_frozen",
        "reconciling",
        "aborted",
    }
)

ACTIVE_COMPATIBLE_STATES = frozenset({"active", "rolled_back"})


class WriteFrozenError(RuntimeError):
    error_code = "WRITE_FROZEN"
    http_status = 503


class WriteFreezeUnavailableError(RuntimeError):
    error_code = "WRITE_FREEZE_UNAVAILABLE"
    http_status = 503


class ProtocolCompatibilityError(RuntimeError):
    error_code = "PROTOCOL_INCOMPATIBLE"


class ProtocolMigrationBlockedError(RuntimeError):
    error_code = "MIGRATION_IN_PROGRESS"


class ProtocolRollbackVerificationError(RuntimeError):
    error_code = "DIGEST_MISMATCH"


class DirectRollbackForbiddenError(RuntimeError):
    error_code = "ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD"


def _is_pg(db: Session) -> bool:
    bind = db.get_bind()
    return bind is not None and bind.dialect.name == "postgresql"


def _storage_now(db: Session) -> datetime:
    now_utc = datetime.now(timezone.utc)
    if _is_pg(db):
        return now_utc
    return now_utc.replace(tzinfo=None)


def _ops_table_exists(db: Session) -> bool:
    dialect = db.get_bind().dialect.name if db.get_bind() is not None else ""
    if dialect == "postgresql":
        row = db.execute(
            text(
                """
                SELECT 1
                FROM information_schema.tables
                WHERE table_schema = ANY(current_schemas(false))
                  AND table_name = 'ops_protocol_state'
                LIMIT 1
                """
            )
        ).scalar()
        return bool(row)
    row = db.execute(
        text("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'ops_protocol_state' LIMIT 1")
    ).scalar()
    return bool(row)


def _env_write_freeze_enforce() -> bool:
    return os.getenv("OPS_WRITE_FREEZE_ENFORCE", "").strip().lower() in {"1", "true", "yes", "on"}


def assert_writers_allowed(
    db: Session,
    *,
    state_key: str = "default",
    strict: Optional[bool] = None,
) -> None:
    """
    Rank-0 fail-closed write freeze check (must execute BEFORE any business TX lock).
    Under strict=True or OPS_WRITE_FREEZE_ENFORCE=true, missing table/row or any DB error fails closed.
    Under non-strict legacy unit mode, ONLY absent ops_protocol_state table or absent state_key row passes;
    an existing frozen row ALWAYS raises WriteFrozenError and any DB exception ALWAYS raises WriteFreezeUnavailableError.
    """
    enforce_strict = _env_write_freeze_enforce() if strict is None else bool(strict)
    if (
        db is not None
        and not enforce_strict
        and not isinstance(db, Session)
        and not hasattr(db, "get_bind")
        and not hasattr(db, "execute")
    ):
        return
    try:
        if not _ops_table_exists(db):
            if enforce_strict:
                raise WriteFreezeUnavailableError("WRITE_FREEZE_UNAVAILABLE: ops_protocol_state table missing")
            return
        row = db.execute(
            text(
                """
                SELECT switchover_state, write_freeze
                FROM ops_protocol_state
                WHERE state_key = :state_key
                LIMIT 1
                """
            ),
            {"state_key": state_key},
        ).fetchone()
    except (WriteFrozenError, WriteFreezeUnavailableError):
        raise
    except Exception as exc:
        raise WriteFreezeUnavailableError(f"WRITE_FREEZE_UNAVAILABLE: {type(exc).__name__}: {exc}") from exc

    if row is None:
        if enforce_strict:
            raise WriteFreezeUnavailableError(f"WRITE_FREEZE_UNAVAILABLE: state_key={state_key!r} missing")
        return

    sw_state = str(row[0] or "").strip()
    freeze_flag = bool(row[1])
    if freeze_flag or sw_state in FROZEN_SWITCHOVER_STATES:
        raise WriteFrozenError(f"WRITE_FROZEN: switchover_state={sw_state}, write_freeze={freeze_flag}")


def validate_startup_protocol_compatibility(
    db: Session,
    *,
    expected_protocol_version: int = 1,
    expected_reader_version: int = 1,
    expected_schema_version: Optional[str] = None,
    state_key: str = "default",
) -> Dict[str, Any]:
    """Read-only SELECT validation of ops_protocol_state compatibility (zero DDL/DML/auto-repair)."""
    try:
        if not _ops_table_exists(db):
            raise ProtocolCompatibilityError("ops_protocol_state table missing")
        row = db.execute(
            text(
                """
                SELECT state_key, protocol_version, schema_version, switchover_state, write_freeze, min_reader_version
                FROM ops_protocol_state
                WHERE state_key = :state_key
                LIMIT 1
                """
            ),
            {"state_key": state_key},
        ).fetchone()
    except ProtocolCompatibilityError:
        raise
    except Exception as exc:
        raise ProtocolCompatibilityError(f"protocol compatibility check failed: {type(exc).__name__}: {exc}") from exc

    if row is None:
        raise ProtocolCompatibilityError(f"ops_protocol_state row {state_key!r} missing")

    proto_ver = int(row[1])
    schema_ver = str(row[2] or "")
    sw_state = str(row[3] or "")
    freeze_flag = bool(row[4])
    min_reader = int(row[5])

    if sw_state not in ACTIVE_COMPATIBLE_STATES or freeze_flag:
        raise ProtocolCompatibilityError(
            f"startup blocked: switchover_state={sw_state!r}, write_freeze={freeze_flag}"
        )
    if int(expected_reader_version) < min_reader:
        raise ProtocolCompatibilityError(
            f"reader version {expected_reader_version} < min_reader_version {min_reader}"
        )
    if int(expected_protocol_version) != proto_ver:
        raise ProtocolCompatibilityError(
            f"protocol version mismatch: expected {expected_protocol_version}, found {proto_ver}"
        )
    if expected_schema_version is not None and str(expected_schema_version) != schema_ver:
        raise ProtocolCompatibilityError(
            f"schema version mismatch: expected {expected_schema_version!r}, found {schema_ver!r}"
        )

    return {
        "state_key": str(row[0]),
        "protocol_version": proto_ver,
        "schema_version": schema_ver,
        "switchover_state": sw_state,
        "write_freeze": freeze_flag,
        "min_reader_version": min_reader,
    }


def compute_frozen_state_digest(db: Session) -> str:
    """
    Deterministic SHA-256 digest of schema DDL & business/protocol tables, explicitly excluding
    ops_protocol_state, audit_event_ledger, audit_event_consumptions, and admin_logs.
    """
    db.flush()
    conn = db.connection()
    insp = inspect(conn)
    preparer = conn.dialect.identifier_preparer
    table_names = sorted(t for t in insp.get_table_names() if t not in FROZEN_DIGEST_EXCLUDED_TABLES)

    hasher = hashlib.sha256()
    for tname in table_names:
        cols = sorted(
            (
                str(col["name"]),
                str(col["type"]).upper(),
                bool(col.get("nullable", True)),
            )
            for col in insp.get_columns(tname)
        )
        quoted = preparer.quote_identifier(tname)
        rows = conn.execute(text(f"SELECT * FROM {quoted}")).mappings().all()
        encoded_rows = sorted(
            json.dumps(dict(r), sort_keys=True, ensure_ascii=True, default=str)
            for r in rows
        )
        table_payload = {
            "table": tname,
            "columns": cols,
            "row_count": len(encoded_rows),
            "rows": encoded_rows,
        }
        hasher.update(json.dumps(table_payload, sort_keys=True, ensure_ascii=True).encode("utf-8"))
        hasher.update(b"\n")
    return hasher.hexdigest()


def _lock_protocol_row(db: Session, state_key: str) -> AdminOpsProtocolState:
    q = (
        db.query(AdminOpsProtocolState)
        .filter(AdminOpsProtocolState.state_key == state_key)
        .order_by(AdminOpsProtocolState.state_key.asc())
    )
    if _is_pg(db):
        q = q.populate_existing().with_for_update()
    row = q.first()
    if row is None:
        raise ProtocolCompatibilityError(f"ops_protocol_state row {state_key!r} missing")
    return row


def _record_ops_audit(
    db: Session,
    *,
    action: str,
    outcome: str,
    actor_id: Optional[int],
    actor_auth_version: Optional[int] = None,
    error_code: Optional[str] = None,
    trace_id: Optional[str] = None,
    details: Optional[Dict[str, Any]] = None,
) -> None:
    from admin.services.audit_ledger_service import record_audit_event_tx

    record_audit_event_tx(
        db,
        event_id=f"ops:{action}:{uuid.uuid4().hex}",
        action=action,
        resource="ops_protocol_state",
        resource_id="default",
        outcome=outcome,
        error_code=error_code,
        trace_id=trace_id,
        actor_id=actor_id,
        actor_auth_version=actor_auth_version,
        scope_type="system",
        source_plane="python_worker",
        delivery_mode="same_tx",
        details=details or {},
    )


def begin_controlled_migration(
    db: Session,
    *,
    target_protocol_version: int,
    target_schema_version: str,
    apply_fn: Callable[[Session], None],
    actor_id: int,
    actor_auth_version: Optional[int] = None,
    inject_interrupt_hook: Optional[Callable[[], None]] = None,
    trace_id: Optional[str] = None,
    state_key: str = "default",
) -> Dict[str, Any]:
    """Freeze writers in Rank-0 TX, snapshot pre-digest, apply migration cleanly, or fail closed on interruption."""
    row = _lock_protocol_row(db, state_key)
    if row.switchover_state == "migrating":
        db.rollback()
        raise ProtocolMigrationBlockedError("MIGRATION_IN_PROGRESS")
    if bool(row.write_freeze) or row.switchover_state not in ACTIVE_COMPATIBLE_STATES:
        db.rollback()
        raise ProtocolMigrationBlockedError(f"MIGRATION_BLOCKED_STATE:{row.switchover_state}")

    pre_digest = compute_frozen_state_digest(db)
    now_ts = _storage_now(db)
    row.write_freeze = True
    row.switchover_state = "migrating"
    row.frozen_pre_digest = pre_digest
    row.last_error_code = None
    row.updated_by = int(actor_id)
    row.updated_at = now_ts
    _record_ops_audit(
        db,
        action="ops_migration_started",
        outcome="success",
        actor_id=actor_id,
        actor_auth_version=actor_auth_version,
        trace_id=trace_id,
        details={
            "target_protocol_version": int(target_protocol_version),
            "target_schema_version": str(target_schema_version),
            "frozen_pre_digest": pre_digest,
        },
    )
    db.commit()

    try:
        apply_fn(db)
        if inject_interrupt_hook is not None:
            inject_interrupt_hook()
        db.commit()
    except Exception as exc:
        db.rollback()
        err_row = _lock_protocol_row(db, state_key)
        err_row.switchover_state = "aborted"
        err_row.write_freeze = True
        err_row.last_error_code = "MIGRATION_INTERRUPTED"
        err_row.updated_by = int(actor_id)
        err_row.updated_at = _storage_now(db)
        _record_ops_audit(
            db,
            action="ops_migration_failed",
            outcome="failed",
            actor_id=actor_id,
            actor_auth_version=actor_auth_version,
            error_code="MIGRATION_INTERRUPTED",
            trace_id=trace_id,
            details={"reason": type(exc).__name__},
        )
        db.commit()
        raise

    return {
        "state_key": state_key,
        "switchover_state": "migrating",
        "write_freeze": True,
        "frozen_pre_digest": pre_digest,
    }


def complete_controlled_migration(
    db: Session,
    *,
    target_protocol_version: int,
    target_schema_version: str,
    actor_id: int,
    actor_auth_version: Optional[int] = None,
    min_reader_version: Optional[int] = None,
    trace_id: Optional[str] = None,
    state_key: str = "default",
) -> Dict[str, Any]:
    """Finalize 'migrating' protocol cutover, compute post-digest, and lift write_freeze."""
    row = _lock_protocol_row(db, state_key)
    if row.switchover_state != "migrating":
        db.rollback()
        raise ProtocolMigrationBlockedError(f"EXPECTED_MIGRATING_STATE:{row.switchover_state}")

    post_digest = compute_frozen_state_digest(db)
    row.protocol_version = int(target_protocol_version)
    row.schema_version = str(target_schema_version)
    if min_reader_version is not None:
        row.min_reader_version = int(min_reader_version)
    row.frozen_post_digest = post_digest
    row.write_freeze = False
    row.switchover_state = "active"
    row.last_error_code = None
    row.updated_by = int(actor_id)
    row.updated_at = _storage_now(db)
    _record_ops_audit(
        db,
        action="ops_migration_completed",
        outcome="success",
        actor_id=actor_id,
        actor_auth_version=actor_auth_version,
        trace_id=trace_id,
        details={
            "protocol_version": int(row.protocol_version),
            "schema_version": str(row.schema_version),
            "frozen_post_digest": post_digest,
        },
    )
    db.commit()
    return {
        "state_key": state_key,
        "protocol_version": int(row.protocol_version),
        "schema_version": str(row.schema_version),
        "switchover_state": "active",
        "write_freeze": False,
        "frozen_post_digest": post_digest,
    }


def rollback_interrupted_migration(
    db: Session,
    *,
    undo_fn: Callable[[Session], None],
    actor_id: int,
    actor_auth_version: Optional[int] = None,
    trace_id: Optional[str] = None,
    state_key: str = "default",
) -> Dict[str, Any]:
    """Run undo_fn on interrupted/aborted migration and require exact frozen_pre_digest match before lifting freeze."""
    row = _lock_protocol_row(db, state_key)
    if row.switchover_state not in {"aborted", "migrating", "write_frozen"} or not row.frozen_pre_digest:
        db.rollback()
        raise ProtocolRollbackVerificationError("NO_INTERRUPTED_MIGRATION_TO_ROLLBACK")
    expected_digest = str(row.frozen_pre_digest)

    undo_fn(db)
    actual_digest = compute_frozen_state_digest(db)
    if actual_digest != expected_digest:
        db.rollback()
        fail_row = _lock_protocol_row(db, state_key)
        fail_row.write_freeze = True
        fail_row.last_error_code = "DIGEST_MISMATCH"
        fail_row.updated_by = int(actor_id)
        fail_row.updated_at = _storage_now(db)
        _record_ops_audit(
            db,
            action="ops_migration_rollback_failed",
            outcome="failed",
            actor_id=actor_id,
            actor_auth_version=actor_auth_version,
            error_code="DIGEST_MISMATCH",
            trace_id=trace_id,
            details={"expected": expected_digest, "actual": actual_digest},
        )
        db.commit()
        raise ProtocolRollbackVerificationError(
            f"DIGEST_MISMATCH: expected {expected_digest}, got {actual_digest}"
        )

    row.write_freeze = False
    row.switchover_state = "rolled_back"
    row.last_error_code = None
    row.updated_by = int(actor_id)
    row.updated_at = _storage_now(db)
    _record_ops_audit(
        db,
        action="ops_migration_rolled_back",
        outcome="success",
        actor_id=actor_id,
        actor_auth_version=actor_auth_version,
        trace_id=trace_id,
        details={"verified_digest": actual_digest},
    )
    db.commit()
    return {
        "state_key": state_key,
        "switchover_state": "rolled_back",
        "write_freeze": False,
        "verified_digest": actual_digest,
    }


def request_protocol_rollback(
    db: Session,
    *,
    target_protocol_version: int,
    target_schema_version: str,
    freeze_confirmed: bool,
    reconcile_fn: Optional[Callable[[Session], Any]],
    rebuild_fn: Optional[Callable[[Session], Any]],
    verify_digest_fn: Optional[Callable[[Session], bool]],
    actor_id: int,
    actor_auth_version: Optional[int] = None,
    min_reader_version: int = 1,
    trace_id: Optional[str] = None,
    state_key: str = "default",
) -> Dict[str, Any]:
    """Enforce ordered F-O01-02 downgrade gate: freeze -> reconcile -> rebuild -> verify_digest -> cutback."""
    if not freeze_confirmed or reconcile_fn is None or rebuild_fn is None or verify_digest_fn is None:
        _record_ops_audit(
            db,
            action="ops_rollback_rejected",
            outcome="rejected",
            actor_id=actor_id,
            actor_auth_version=actor_auth_version,
            error_code="ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD",
            trace_id=trace_id,
            details={
                "freeze_confirmed": bool(freeze_confirmed),
                "has_reconcile": reconcile_fn is not None,
                "has_rebuild": rebuild_fn is not None,
                "has_verify": verify_digest_fn is not None,
            },
        )
        db.commit()
        raise DirectRollbackForbiddenError("ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD")

    row = _lock_protocol_row(db, state_key)
    row.write_freeze = True
    row.switchover_state = "write_frozen"
    row.last_error_code = None
    row.updated_by = int(actor_id)
    row.updated_at = _storage_now(db)
    db.commit()

    row = _lock_protocol_row(db, state_key)
    row.switchover_state = "reconciling"
    row.write_freeze = True
    row.updated_by = int(actor_id)
    row.updated_at = _storage_now(db)
    db.commit()

    reconcile_fn(db)
    rebuild_fn(db)
    if not bool(verify_digest_fn(db)):
        db.rollback()
        frozen_row = _lock_protocol_row(db, state_key)
        frozen_row.switchover_state = "write_frozen"
        frozen_row.write_freeze = True
        frozen_row.last_error_code = "ROLLBACK_DIGEST_FAILED"
        frozen_row.updated_by = int(actor_id)
        frozen_row.updated_at = _storage_now(db)
        _record_ops_audit(
            db,
            action="ops_rollback_failed",
            outcome="failed",
            actor_id=actor_id,
            actor_auth_version=actor_auth_version,
            error_code="ROLLBACK_DIGEST_FAILED",
            trace_id=trace_id,
            details={"target_protocol_version": int(target_protocol_version)},
        )
        db.commit()
        raise ProtocolRollbackVerificationError("ROLLBACK_DIGEST_FAILED")

    done_row = _lock_protocol_row(db, state_key)
    done_row.protocol_version = int(target_protocol_version)
    done_row.schema_version = str(target_schema_version)
    done_row.min_reader_version = int(min_reader_version)
    done_row.switchover_state = "rolled_back"
    done_row.write_freeze = False
    done_row.last_error_code = None
    done_row.updated_by = int(actor_id)
    done_row.updated_at = _storage_now(db)
    _record_ops_audit(
        db,
        action="ops_protocol_rolled_back",
        outcome="success",
        actor_id=actor_id,
        actor_auth_version=actor_auth_version,
        trace_id=trace_id,
        details={
            "protocol_version": int(target_protocol_version),
            "schema_version": str(target_schema_version),
        },
    )
    db.commit()
    return {
        "state_key": state_key,
        "protocol_version": int(target_protocol_version),
        "schema_version": str(target_schema_version),
        "switchover_state": "rolled_back",
        "write_freeze": False,
    }
