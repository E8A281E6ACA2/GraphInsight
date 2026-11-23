#!/usr/bin/env python3
"""Offline SQLite unit suite for GI-WO-050.01 + GI-WO-050.02 fencing, boundary, timeout, and frozen targets."""
from __future__ import annotations

import importlib
import json
import os
import sys
import tempfile
import threading
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"
if str(BACKEND_DIR) not in sys.path:
    sys.path.insert(0, str(BACKEND_DIR))


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _setup_sqlite_env(tmpdir: str):
    tmp = Path(tmpdir)
    db_path = tmp / "fencing_unit.sqlite3"
    env_file = tmp / "backend.env"
    db_url = f"sqlite:///{db_path}"
    env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")

    os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    os.environ["ADMIN_DATABASE_URL"] = db_url
    os.environ["PYTHONUTF8"] = "1"
    os.environ["INTERNAL_AUTH_ENFORCE"] = "false"

    if str(BACKEND_DIR) not in sys.path:
        sys.path.insert(0, str(BACKEND_DIR))

    from admin.database import Base  # noqa: E402
    from admin.models import (  # noqa: F401, E402
        AdminJob,
        AdminJobTarget,
        AdminLog,
        AdminUser,
        KnowledgeBase,
        KnowledgeBaseDocument,
    )

    engine = create_engine(db_url, connect_args={"check_same_thread": False, "timeout": 30}, future=True)
    if engine.dialect.name != "sqlite":
        raise SystemExit(9)
    Base.metadata.create_all(bind=engine)
    SessionMaker = sessionmaker(autocommit=False, autoflush=False, bind=engine)
    return engine, SessionMaker, db_path, env_file


def _seed_base(SessionMaker) -> None:
    from admin.models import AdminUser, KnowledgeBase

    with SessionMaker() as db:
        db.add(AdminUser(id=7, username="alice", password_hash="h", email="alice@example.invalid", is_active=True, auth_version=1))
        db.add(
            KnowledgeBase(
                id="kb-1",
                tenant_id="tenant-a",
                project_id="project-a",
                name="KB One",
                status="active",
                storage_prefix="kb-1",
            )
        )
        db.commit()


def _test_claim_reclaim_strict_p_lt_l_and_heartbeat_exit() -> None:
    from admin.models import AdminJob
    js_mod = importlib.import_module("admin.services.job_service")
    from admin.services.job_service import JOB_STATUS_PENDING, JOB_STATUS_RUNNING, JOB_STATUS_SUCCEEDED, JobService

    with tempfile.TemporaryDirectory(prefix="graphinsight-fencing-unit-boundary-") as tmpdir:
        engine, SessionMaker, _, _ = _setup_sqlite_env(tmpdir)
        try:
            _seed_base(SessionMaker)
            t0 = datetime(2026, 11, 22, 12, 0, 0, tzinfo=timezone.utc)
            now_holder = {"now": t0}

            svc1 = JobService(worker_id="W1", clock=lambda: now_holder["now"])
            svc2 = JobService(worker_id="W2", clock=lambda: now_holder["now"])

            with SessionMaker() as db:
                j = AdminJob(
                    job_type="build_graph",
                    status=JOB_STATUS_PENDING,
                    tenant_id="tenant-a",
                    project_id="project-a",
                    kb_id="kb-1",
                    payload='{"kb_id":"kb-1"}',
                    requested_by=7,
                    max_retries=3,
                )
                db.add(j)
                db.commit()
                db.refresh(j)
                jid = int(j.id)

            # Cancelled pending job is never claimed
            with SessionMaker() as db:
                jc = AdminJob(job_type="clear_kb", status=JOB_STATUS_PENDING, kb_id="kb-1", payload='{"kb_id":"kb-1"}', cancel_requested=True)
                db.add(jc)
                db.commit()
                db.refresh(jc)
                _assert(svc1.claim_job(db, job_id=int(jc.id)) is None, "cancelled pending job must not be claimed")

            # Claim epoch 1
            with SessionMaker() as db:
                c1 = svc1.claim_job(db, job_id=jid, lease_seconds=10)
                _assert(c1 is not None and c1.claim_epoch == 1 and c1.status == JOB_STATUS_RUNNING and c1.claimed_by == "W1", f"unexpected claim1: {c1}")
                _assert(svc2.claim_job(db, job_id=jid) is None, "second claim on running job must fail")

            # P < L (9.999s): renew succeeds and reclaim skips
            now_holder["now"] = t0 + timedelta(seconds=9, milliseconds=999)
            with SessionMaker() as db:
                _assert(svc1.renew_job_lease(db, jid, claim_epoch=1, worker_id="W1", lease_seconds=10) is True, "P < L must renew")
                _assert(svc1.recover_stale_running_jobs_once(db) == 0, "P < L must not reclaim")

            # Reset clock to exact L (19.999s after renewal at 9.999s -> claim_expires_at = t0 + 19.999s)
            now_holder["now"] = t0 + timedelta(seconds=19, milliseconds=999)
            with SessionMaker() as db:
                # P == L strict gate: renew fails, heartbeat sets lease_lost_event and exits immediately
                _assert(svc1.renew_job_lease(db, jid, claim_epoch=1, worker_id="W1", lease_seconds=10) is False, "P == L must reject renew")

            # Verify _heartbeat_loop sets lease_lost_event immediately when renew returns False
            stop_ev = threading.Event()
            lost_ev = threading.Event()
            with patch.object(js_mod, "SessionLocal", SessionMaker), patch.object(js_mod, "JOB_HEARTBEAT_INTERVAL_SECONDS", 0.01):
                hb = threading.Thread(target=svc1._heartbeat_loop, args=(jid, 1, stop_ev, lost_ev), daemon=True)
                hb.start()
                _assert(lost_ev.wait(timeout=2.0), "heartbeat must set lease_lost_event on P == L")
                hb.join(timeout=2.0)

            # Reclaim at P == L transitions to pending and preserves claim_epoch = 1
            with SessionMaker() as db:
                rec_cnt = svc2.recover_stale_running_jobs_once(db)
                _assert(rec_cnt == 1, f"expected 1 reclaimed job at P == L, got {rec_cnt}")
                row = db.query(AdminJob).filter(AdminJob.id == jid).first()
                _assert(row is not None and row.status == JOB_STATUS_PENDING and row.claim_epoch == 1 and row.claimed_by is None, f"unexpected row after reclaim: {row}")

            # W2 claims epoch 2
            with SessionMaker() as db:
                c2 = svc2.claim_job(db, job_id=jid, lease_seconds=10)
                _assert(c2 is not None and c2.claim_epoch == 2 and c2.claimed_by == "W2", f"expected epoch 2 for W2, got {c2}")

            # Stale W1 epoch 1 finish/fail reject without mutating W2
            with SessionMaker() as db:
                _assert(svc1.finish_job_fenced(db, jid, claim_epoch=1, worker_id="W1", result={"stale": True}) is False, "stale W1 finish must fail")
                _assert(svc1.fail_job_fenced(db, jid, claim_epoch=1, worker_id="W1", error_message="stale", result={}) is False, "stale W1 fail must fail")
                _assert(svc2.finish_job_fenced(db, jid, claim_epoch=2, worker_id="W2", result={"ok": True}) is True, "active W2 finish must succeed")
                final = db.query(AdminJob).filter(AdminJob.id == jid).first()
                _assert(final.status == JOB_STATUS_SUCCEEDED and final.claim_epoch == 2, f"unexpected final row: {final}")
        finally:
            engine.dispose()


def _test_timeout_abandoned_event_and_legitimate_cas() -> None:
    from admin.models import AdminJob
    js_mod = importlib.import_module("admin.services.job_service")
    from admin.services.job_service import (
        JOB_STATUS_FAILED,
        JOB_STATUS_PENDING,
        JOB_STATUS_SUCCEEDED,
        JobLeaseLostError,
        JobService,
    )

    with tempfile.TemporaryDirectory(prefix="graphinsight-fencing-unit-timeout-") as tmpdir:
        engine, SessionMaker, _, _ = _setup_sqlite_env(tmpdir)
        try:
            _seed_base(SessionMaker)
            t0 = datetime(2026, 11, 22, 12, 0, 0, tzinfo=timezone.utc)
            clock_holder = {"now": t0}

            with SessionMaker() as db:
                j_valid = AdminJob(job_type="reindex", status=JOB_STATUS_PENDING, payload='{}', max_retries=0)
                j_stale = AdminJob(job_type="reindex", status=JOB_STATUS_PENDING, payload='{}', max_retries=0)
                db.add_all([j_valid, j_stale])
                db.commit()
                db.refresh(j_valid)
                db.refresh(j_stale)
                jv_id, js_id = int(j_valid.id), int(j_stale.id)

            # Case (b): legitimate timeout at P < L records failed via fail_job_fenced
            svc = JobService(worker_id="W1", clock=lambda: clock_holder["now"])

            def _slow_exec(**_kwargs):
                time.sleep(0.25)
                return {"ok": True}

            with patch.object(js_mod, "SessionLocal", SessionMaker), \
                 patch.object(js_mod, "JOB_EXECUTION_TIMEOUT_SECONDS", 0.05), \
                 patch.object(js_mod, "JOB_HEARTBEAT_INTERVAL_SECONDS", 5.0), \
                 patch.object(js_mod, "JOB_WORKER_LEASE_SECONDS", 30), \
                 patch.object(js_mod, "JOB_AUTO_RETRY_ENABLED", False), \
                 patch.object(svc, "_execute_job_logic", side_effect=_slow_exec):
                svc.run_job(jv_id)

            with SessionMaker() as db:
                row_v = db.query(AdminJob).filter(AdminJob.id == jv_id).first()
                _assert(row_v is not None and row_v.status == JOB_STATUS_FAILED, f"P < L timeout must mark failed, got {row_v.status}")
                _assert("JobExecutionTimeoutError" in (row_v.error_message or ""), f"expected timeout error, got {row_v.error_message}")

            # Case (a) + (c): W1 timeout when already expired & reclaimed by W2 + delayed thread hits abandoned_event
            delayed_woke_err: list[str] = []
            hang_release = threading.Event()

            def _hung_then_checkpoint(**kwargs):
                clock_holder["now"] = t0 + timedelta(seconds=60)  # lease expired!
                hang_release.wait(timeout=3.0)
                try:
                    kwargs["verify_checkpoint"]("post_timeout_step")
                except JobLeaseLostError as exc:
                    delayed_woke_err.append(exc.error_code)
                    raise
                return {"late": "should_never_write"}

            # Patch recover + W2 reclaim inside fail wait? Simpler: check _execute_job_logic_with_guardrails abandoned_event + stale run_job
            w1 = JobService(worker_id="W1", clock=lambda: clock_holder["now"])
            w2 = JobService(worker_id="W2", clock=lambda: clock_holder["now"])

            with patch.object(js_mod, "SessionLocal", SessionMaker), \
                 patch.object(js_mod, "JOB_EXECUTION_TIMEOUT_SECONDS", 0.05), \
                 patch.object(js_mod, "JOB_HEARTBEAT_INTERVAL_SECONDS", 5.0), \
                 patch.object(js_mod, "JOB_WORKER_LEASE_SECONDS", 10), \
                 patch.object(js_mod, "JOB_AUTO_RETRY_ENABLED", False), \
                 patch.object(w1, "_execute_job_logic", side_effect=_hung_then_checkpoint):
                w1.run_job(js_id)

            # Because clock jumped past lease (+60s >= +10s), W1's fail_job_fenced rejected (status stayed running!)
            with SessionMaker() as db:
                _assert(w2.recover_stale_running_jobs_once(db) == 1, "expected W2 reclaim expired timed-out job")
                c2 = w2.claim_job(db, job_id=js_id, lease_seconds=30)
                _assert(c2 is not None and c2.claim_epoch == 2, f"W2 expected epoch 2, got {c2}")
                _assert(w2.finish_job_fenced(db, js_id, claim_epoch=2, worker_id="W2", result={"w2": "clean"}) is True, "W2 finish must succeed")

            hang_release.set()
            time.sleep(0.15)
            _assert(delayed_woke_err == ["LEASE_LOST"], f"abandoned thread must fail on LEASE_LOST, got {delayed_woke_err}")
            with SessionMaker() as db:
                final_s = db.query(AdminJob).filter(AdminJob.id == js_id).first()
                _assert(final_s.status == JOB_STATUS_SUCCEEDED and final_s.claim_epoch == 2 and "w2" in (final_s.result or ""), f"W2 outcome corrupted: {final_s.result}")
        finally:
            engine.dispose()


def _test_locked_schedule_retry_cas_and_worker_loop_target_reclaim() -> None:
    from admin.models import AdminJob, AdminJobTarget
    js_mod = importlib.import_module("admin.services.job_service")
    from admin.services.job_service import (
        JOB_STATUS_CANCELLED,
        JOB_STATUS_FAILED,
        JOB_STATUS_PENDING,
        JOB_STATUS_RUNNING,
        JobService,
    )

    with tempfile.TemporaryDirectory(prefix="graphinsight-fencing-unit-retry-cas-") as tmpdir:
        engine, SessionMaker, _, _ = _setup_sqlite_env(tmpdir)
        try:
            _seed_base(SessionMaker)
            t0 = datetime(2026, 11, 22, 12, 0, 0, tzinfo=timezone.utc)
            svc = JobService(worker_id="W1", clock=lambda: t0)

            with SessionMaker() as db:
                j = AdminJob(
                    job_type="build_graph",
                    status=JOB_STATUS_FAILED,
                    kb_id="kb-1",
                    payload='{"kb_id":"kb-1","doc_ids":["d1"]}',
                    retry_count=1,
                    max_retries=3,
                    version=2,
                    cancel_requested=False,
                )
                db.add(j)
                db.commit()
                db.refresh(j)
                jid = int(j.id)

            # Simulate human cancel changing status/version BEFORE _schedule_retry timer fires
            with SessionMaker() as db:
                row = db.query(AdminJob).filter(AdminJob.id == jid).first()
                row.status = JOB_STATUS_CANCELLED
                row.cancel_requested = True
                row.version = 3
                db.commit()

            with patch.object(js_mod, "SessionLocal", SessionMaker):
                svc._schedule_retry(jid, retry_attempt=1, delay_seconds=0.05, expected_version=2)
                time.sleep(0.15)

            with SessionMaker() as db:
                after = db.query(AdminJob).filter(AdminJob.id == jid).first()
                _assert(after.status == JOB_STATUS_CANCELLED and after.version == 3, f"stale _schedule_retry must abort cleanly: {after.status}/{after.version}")

            # Check _worker_loop executes reclaim_expired_targets_once
            with SessionMaker() as db:
                jt = AdminJob(job_type="build_graph", status=JOB_STATUS_RUNNING, kb_id="kb-1", payload='{"kb_id":"kb-1"}', claim_epoch=1)
                db.add(jt)
                db.flush()
                t = AdminJobTarget(
                    job_id=int(jt.id),
                    kb_id="kb-1",
                    doc_id="d-exp",
                    state=JOB_STATUS_RUNNING,
                    claim_epoch=1,
                    attempt=1,
                    claimed_by="W-old",
                    claim_expires_at=(t0 - timedelta(seconds=1)).replace(tzinfo=None),
                )
                db.add(t)
                db.commit()
                tid = int(t.id)

            reclaimed_seen: list[int] = []
            stop_ev = threading.Event()
            wake_ev = threading.Event()
            orig_reclaim_tgt = svc.reclaim_expired_targets_once

            def _wrapped_reclaim_tgt():
                cnt = orig_reclaim_tgt()
                reclaimed_seen.append(cnt)
                stop_ev.set()
                wake_ev.set()
                return cnt

            with patch.object(js_mod, "SessionLocal", SessionMaker), \
                 patch.object(svc, "recover_stale_running_jobs_once", return_value=0), \
                 patch.object(svc, "run_next_pending_job_once", return_value=False), \
                 patch.object(svc, "reclaim_expired_targets_once", side_effect=_wrapped_reclaim_tgt):
                svc._worker_loop(stop_ev, wake_ev)

            _assert(reclaimed_seen == [1], f"_worker_loop must reclaim expired targets: {reclaimed_seen}")
            with SessionMaker() as db:
                tgt = db.query(AdminJobTarget).filter(AdminJobTarget.id == tid).first()
                _assert(tgt.state == JOB_STATUS_PENDING and tgt.claim_epoch == 1 and tgt.attempt == 1, f"target state/epoch mismatch: {tgt}")
        finally:
            engine.dispose()


def _test_frozen_targets_batch_selective_retry_cancel_and_reindex_reset() -> None:
    from admin.models import AdminJob, AdminJobTarget
    from admin.schemas.jobs import JobCreateRequest
    js_mod = importlib.import_module("admin.services.job_service")
    from admin.services.job_service import (
        JOB_STATUS_CANCELLED,
        JOB_STATUS_FAILED,
        JOB_STATUS_PENDING,
        JOB_STATUS_SUCCEEDED,
        JobService,
    )
    from core import ValidationException
    from services.reindex_queue import _reset_cancelled_job

    with tempfile.TemporaryDirectory(prefix="graphinsight-fencing-unit-batch-") as tmpdir:
        engine, SessionMaker, _, _ = _setup_sqlite_env(tmpdir)
        try:
            _seed_base(SessionMaker)
            t0 = datetime(2026, 11, 22, 12, 0, 0, tzinfo=timezone.utc)
            svc = JobService(worker_id="W1", clock=lambda: t0)

            with SessionMaker() as db:
                # Empty doc_ids=[] / [" "] rejected
                for bad in ([], ["  ", "\t"], None):
                    raised = False
                    try:
                        svc.create_job(
                            db,
                            job_type="build_graph",
                            request=JobCreateRequest(kb_id="kb-1", payload={"doc_ids": bad}, max_retries=2),
                            requested_by=7,
                        )
                    except ValidationException as exc:
                        raised = exc.error_code == "INVALID_BODY"
                    _assert(raised, f"expected INVALID_BODY for doc_ids={bad!r}")

                # Deduplicate & freeze canonical targets
                created = svc.create_job(
                    db,
                    job_type="build_graph",
                    request=JobCreateRequest(kb_id="kb-1", payload={"doc_ids": ["doc-b", "doc-a", " doc-b ", "doc-c"]}, max_retries=2),
                    requested_by=7,
                )
                jid = int(created.id)
                _assert(created.payload["doc_ids"] == ["doc-b", "doc-a", "doc-c"], f"unexpected dedup doc_ids: {created.payload}")
                _assert(created.targets is not None and len(created.targets) == 3, "expected 3 frozen targets")

                # Batch expansion forbidden
                froze = False
                try:
                    svc.add_job_targets(db, jid, ["doc-d"])
                except ValidationException as exc:
                    froze = "JOB_TARGETS_FROZEN" in str(exc)
                _assert(froze, "add_job_targets must fail with JOB_TARGETS_FROZEN")

            # Execute batch with mocked execute_job: doc-a=succeed, doc-b=fail, doc-c=cancel before claim
            with SessionMaker() as db:
                svc.cancel_job(db, jid, target_doc_ids=["doc-c"], trace_id="t-cancel-c")
                # ADV-7A-01: repeat cancel of already-cancelled target doc-c returns idempotently
                idem_c = svc.cancel_job(db, jid, target_doc_ids=["doc-c"], trace_id="t-cancel-c2")
                _assert(idem_c.target_summary is not None and idem_c.target_summary.cancelled == 1, f"repeat target cancel unexpected: {idem_c}")

            def _batch_exec(*, job_id, job_type, payload, verify_checkpoint=None):
                docs = payload.get("doc_ids") or []
                if docs == ["doc-b"]:
                    raise RuntimeError("doc-b synthetic failure")
                return {"execution_status": "completed", "doc_ids": docs}

            with patch.object(js_mod, "SessionLocal", SessionMaker), \
                 patch.object(js_mod, "JOB_AUTO_RETRY_ENABLED", False), \
                 patch.object(js_mod, "execute_job", side_effect=_batch_exec):
                svc.run_job(jid)

            with SessionMaker() as db:
                detail = svc.get_job(db, jid)
                _assert(detail.status == JOB_STATUS_FAILED, f"mixed failed/succeeded/cancelled parent must be failed, got {detail.status}")
                _assert(detail.target_summary is not None and detail.target_summary.outcome == "partial_success", f"expected partial_success: {detail.target_summary}")

                # ADV-7A-01: even when parent is FAILED, cancelling already-cancelled doc-c returns 200 idempotently!
                idem_after_fail = svc.cancel_job(db, jid, target_doc_ids=["doc-c"])
                _assert(idem_after_fail.status == JOB_STATUS_FAILED, "idempotent target cancel must preserve parent failed state")

                # Selective retry of doc-a (succeeded) must fail
                rejected_succ = False
                try:
                    svc.retry_job(db, jid, operator_id=7, trace_id="t-bad", target_doc_ids=["doc-a"])
                except ValidationException:
                    rejected_succ = True
                _assert(rejected_succ, "retrying succeeded target must be rejected")

                # Selective retry of doc-b moves parent to pending (NOT running), bumps (retry_count, run_round, version), preserves doc-a & claim_epoch
                retried = svc.retry_job(db, jid, operator_id=7, trace_id="t-retry-b", target_doc_ids=["doc-b"])
                _assert(retried.status == JOB_STATUS_PENDING and retried.retry_count == 1 and retried.run_round == 2 and retried.version > detail.version, f"unexpected selective retry: {retried}")
                tmap = {t.doc_id: t for t in (retried.targets or [])}
                _assert(tmap["doc-a"].state == JOB_STATUS_SUCCEEDED and tmap["doc-b"].state == JOB_STATUS_PENDING and tmap["doc-c"].state == JOB_STATUS_CANCELLED, f"unexpected target states: {tmap}")
                _assert(tmap["doc-b"].claim_epoch == 1, "target claim_epoch must NOT increment before re-claim")

            # Test reindex_queue._reset_cancelled_job resets cancel_requested=FALSE & bumps run_round/version
            with engine.begin() as conn:
                conn.execute(
                    text(
                        "INSERT INTO admin_jobs (job_type, status, kb_id, payload, retry_count, max_retries, cancel_requested, run_round, version, claim_epoch) "
                        "VALUES ('reindex_chunks', 'cancelled', 'kb-1', '{}', 1, 3, 1, 1, 2, 4)"
                    )
                )
                rx_id = int(conn.execute(text("SELECT id FROM admin_jobs WHERE job_type='reindex_chunks' ORDER BY id DESC LIMIT 1")).scalar_one())
                _reset_cancelled_job(conn, job_id=rx_id, trace_id="t-rx-reset")
                rx_row = conn.execute(
                    text("SELECT status, retry_count, cancel_requested, run_round, version, claim_epoch FROM admin_jobs WHERE id = :jid"),
                    {"jid": rx_id},
                ).fetchone()
                _assert(tuple(rx_row) == ("pending", 0, 0, 2, 3, 4), f"unexpected _reset_cancelled_job row: {rx_row}")
        finally:
            engine.dispose()


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8")
    _test_claim_reclaim_strict_p_lt_l_and_heartbeat_exit()
    _test_timeout_abandoned_event_and_legitimate_cas()
    _test_locked_schedule_retry_cas_and_worker_loop_target_reclaim()
    _test_frozen_targets_batch_selective_retry_cancel_and_reindex_reset()
    print("JOB_FENCING_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
