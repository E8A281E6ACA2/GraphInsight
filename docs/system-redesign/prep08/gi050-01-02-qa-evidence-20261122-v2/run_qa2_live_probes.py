#!/usr/bin/env python3
from __future__ import annotations
import importlib, json, os, subprocess, sys, threading, time, urllib.error, urllib.request
from unittest.mock import patch
import bcrypt
from sqlalchemy import create_engine, text

WT7 = sys.argv[1]
QA2 = sys.argv[2]
PG_PORT = int(sys.argv[3])
GO_PORT = int(sys.argv[4])
SA_URL = os.environ["ADMIN_DATABASE_URL"]
ADMIN_PASS = os.environ["QA_ADMIN_PASS"]
MODE = sys.argv[5]

def seed():
    pw_hash = bcrypt.hashpw(ADMIN_PASS.encode("utf-8"), bcrypt.gensalt()).decode("utf-8")
    eng = create_engine(SA_URL, future=True)
    ddl = """
    CREATE TABLE public.admin_users (
        id serial PRIMARY KEY,
        username varchar(50) UNIQUE NOT NULL,
        password_hash varchar(255) NOT NULL,
        email varchar(100) UNIQUE NOT NULL,
        full_name varchar(100),
        avatar varchar(255),
        phone varchar(20),
        department varchar(100),
        preferred_home_path varchar(64) DEFAULT '/admin/dashboard',
        is_active boolean DEFAULT true,
        auth_version bigint NOT NULL DEFAULT 1 CHECK (auth_version >= 1),
        last_login timestamptz,
        last_login_ip varchar(45),
        login_count integer DEFAULT 0,
        created_at timestamptz DEFAULT now(),
        updated_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_roles (
        id serial PRIMARY KEY,
        name varchar(50) UNIQUE NOT NULL,
        description text,
        is_system boolean NOT NULL DEFAULT true,
        created_at timestamptz DEFAULT now(),
        updated_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_permissions (
        id serial PRIMARY KEY,
        code varchar(100) UNIQUE NOT NULL,
        resource_type varchar(50) NOT NULL,
        action varchar(50) NOT NULL,
        description text,
        created_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_role_permissions (
        id serial PRIMARY KEY,
        role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
        permission_id integer NOT NULL REFERENCES public.admin_permissions(id) ON DELETE CASCADE,
        created_at timestamptz DEFAULT now(),
        CONSTRAINT uq_admin_role_permission UNIQUE(role_id, permission_id)
    );
    CREATE TABLE public.admin_user_role_bindings (
        id serial PRIMARY KEY,
        user_id integer NOT NULL REFERENCES public.admin_users(id) ON DELETE CASCADE,
        role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
        scope_type varchar(20) NOT NULL DEFAULT 'global',
        tenant_id varchar(100),
        project_id varchar(100),
        kb_id varchar(100),
        expires_at timestamptz,
        created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_configs (
        id serial PRIMARY KEY,
        category varchar(50) NOT NULL,
        key varchar(100) NOT NULL,
        value text NOT NULL,
        description text,
        is_sensitive boolean DEFAULT false,
        is_encrypted boolean DEFAULT false,
        updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        updated_at timestamptz DEFAULT now(),
        version integer DEFAULT 1,
        CONSTRAINT uq_admin_config_category_key UNIQUE(category, key)
    );
    CREATE TABLE public.admin_logs (
        id serial PRIMARY KEY,
        user_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        operator_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        tenant_id varchar(100),
        project_id varchar(100),
        kb_id varchar(100),
        trace_id varchar(100),
        action varchar(100) NOT NULL,
        resource varchar(100),
        resource_id varchar(100),
        details text,
        ip_address varchar(50),
        user_agent varchar(500),
        status varchar(20) DEFAULT 'success',
        error_message text,
        created_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.knowledge_bases (
        id varchar(64) PRIMARY KEY,
        tenant_id varchar(100) NOT NULL,
        project_id varchar(100) NOT NULL,
        name varchar(200) NOT NULL,
        slug varchar(100),
        description text,
        status varchar(20) NOT NULL DEFAULT 'active',
        storage_prefix varchar(255) NOT NULL,
        parser_profile text,
        retrieval_profile text,
        created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now(),
        updated_at timestamptz DEFAULT now(),
        archived_at timestamptz,
        metadata text
    );
    CREATE TABLE public.knowledge_base_documents (
        id serial PRIMARY KEY,
        doc_id varchar(64) NOT NULL UNIQUE,
        kb_id varchar(100) NOT NULL,
        tenant_id varchar(100) NOT NULL,
        project_id varchar(100) NOT NULL,
        name varchar(255) NOT NULL,
        relative_path varchar(500) NOT NULL,
        source_type varchar(20) NOT NULL DEFAULT 'upload',
        source_uri varchar(500),
        mime_type varchar(120),
        size bigint NOT NULL DEFAULT 0,
        sha256 varchar(64) NOT NULL,
        version integer NOT NULL DEFAULT 1,
        status varchar(20) NOT NULL DEFAULT 'uploaded',
        parser_provider varchar(50),
        parser_version varchar(50),
        graph_status varchar(20) NOT NULL DEFAULT 'pending',
        vector_status varchar(20) NOT NULL DEFAULT 'pending',
        error_summary text,
        delete_epoch bigint NOT NULL DEFAULT 0 CHECK (delete_epoch >= 0),
        deleted_at timestamptz NULL,
        created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now(),
        updated_at timestamptz DEFAULT now(),
        CONSTRAINT uq_kb_document_content_version UNIQUE (kb_id, sha256, version)
    );
    CREATE TABLE public.admin_jobs (
        id serial PRIMARY KEY,
        job_type varchar(50) NOT NULL,
        status varchar(20) NOT NULL DEFAULT 'pending',
        tenant_id varchar(100),
        project_id varchar(100),
        kb_id varchar(100),
        payload text,
        result text,
        error_message text,
        retry_count integer NOT NULL DEFAULT 0,
        max_retries integer NOT NULL DEFAULT 3,
        requested_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        requested_auth_version bigint NULL,
        execution_plane varchar(20) NOT NULL DEFAULT 'user' CHECK (execution_plane IN ('user', 'system')),
        trace_id varchar(100),
        claimed_by varchar(100),
        claim_expires_at timestamptz,
        last_heartbeat_at timestamptz,
        started_at timestamptz,
        finished_at timestamptz,
        created_at timestamptz DEFAULT now(),
        updated_at timestamptz DEFAULT now(),
        claim_epoch bigint NOT NULL DEFAULT 0 CONSTRAINT chk_admin_jobs_claim_epoch_non_negative CHECK (claim_epoch >= 0),
        run_round integer NOT NULL DEFAULT 1 CONSTRAINT chk_admin_jobs_run_round_positive CHECK (run_round >= 1),
        version integer NOT NULL DEFAULT 1 CONSTRAINT chk_admin_jobs_version_positive CHECK (version >= 1),
        cancel_requested boolean NOT NULL DEFAULT FALSE,
        targets_hash varchar(64) NULL
    );
    CREATE TABLE public.admin_job_targets (
        id serial PRIMARY KEY,
        job_id integer NOT NULL REFERENCES public.admin_jobs(id) ON DELETE CASCADE,
        kb_id varchar(100) NOT NULL,
        doc_id varchar(64) NOT NULL,
        state varchar(20) NOT NULL DEFAULT 'pending' CONSTRAINT chk_admin_job_targets_state CHECK (state IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
        claim_epoch bigint NOT NULL DEFAULT 0 CONSTRAINT chk_admin_job_targets_claim_epoch_non_negative CHECK (claim_epoch >= 0),
        attempt integer NOT NULL DEFAULT 0 CONSTRAINT chk_admin_job_targets_attempt_non_negative CHECK (attempt >= 0),
        claimed_by varchar(100),
        claim_expires_at timestamptz,
        last_heartbeat_at timestamptz,
        source_version bigint,
        delete_epoch bigint,
        expected_current_version bigint,
        publication_ref varchar(128),
        no_op boolean NOT NULL DEFAULT FALSE,
        result text,
        error_message text,
        started_at timestamptz,
        finished_at timestamptz,
        created_at timestamptz NOT NULL DEFAULT now(),
        updated_at timestamptz NOT NULL DEFAULT now(),
        CONSTRAINT uq_admin_job_targets_job_doc UNIQUE (job_id, doc_id)
    );
    CREATE INDEX ix_admin_job_targets_job_state ON public.admin_job_targets (job_id, state);
    CREATE UNIQUE INDEX uq_admin_jobs_targets_hash ON public.admin_jobs (job_type, kb_id, targets_hash) WHERE targets_hash IS NOT NULL;
    CREATE TABLE public.admin_job_logs (
        id serial PRIMARY KEY,
        job_id integer NOT NULL REFERENCES public.admin_jobs(id) ON DELETE CASCADE,
        action varchar(100) NOT NULL,
        status varchar(20) NOT NULL DEFAULT 'success',
        error_message text,
        trace_id varchar(100),
        operator_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now(),
        details text
    );
    """
    with eng.begin() as c:
        for stmt in [s.strip() for s in ddl.split(";") if s.strip()]:
            c.execute(text(stmt))
        c.execute(text("""
            INSERT INTO public.admin_roles(id, name, description, is_system) VALUES (1, 'super_admin', 'Super Admin', true);
            INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
                (1, 'graph:read', 'graph', 'read', 'r'),
                (2, 'graph:build', 'graph', 'build', 'b'),
                (3, 'kb:delete', 'kb', 'delete', 'd'),
                (4, 'kb:write', 'kb', 'write', 'w'),
                (5, 'job:manage', 'job', 'manage', 'jm'),
                (6, 'job:read', 'job', 'read', 'jr'),
                (7, 'config:read', 'config', 'read', 'cr'),
                (8, 'config:write', 'config', 'write', 'cw'),
                (9, 'user:manage', 'user', 'manage', 'um');
            INSERT INTO public.admin_role_permissions(role_id, permission_id)
            SELECT 1, id FROM public.admin_permissions;
            INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version)
            VALUES (7, 'alice', :pw_hash, 'yh@qs.al', true, 1);
            SELECT setval(pg_get_serial_sequence('public.admin_users','id'), 10, true);
            INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
            VALUES (7, 1, 'kb', 'tenant-a', 'project-a', 'kb-alpha');
            INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, slug, status, storage_prefix, created_by, updated_by)
            VALUES ('kb-alpha', 'tenant-a', 'project-a', 'KB Alpha', 'kb-alpha', 'active', 'tenant-a/project-a/kb-alpha', 7, 7);
        """), {"pw_hash": pw_hash})
        for idx, did in enumerate(["doc-a", "doc-b", "doc-c", "d1", "d2"], start=1):
            c.execute(text("""
                INSERT INTO public.knowledge_base_documents(doc_id, kb_id, tenant_id, project_id, name, relative_path, sha256, version, status)
                VALUES (:did, 'kb-alpha', 'tenant-a', 'project-a', :name, :name, :sha, 1, 'uploaded')
            """), {"did": did, "name": f"{did}.txt", "sha": f"{idx:064x}"})
    print("LIVE_PG16_SEEDED")

def run_probes():
    sys.path.insert(0, f"{WT7}/backend")
    from admin.database import SessionLocal, engine
    from admin.models import AdminJob, AdminJobTarget
    from core import ValidationException
    from services.reindex_queue import enqueue_on_connection
    js_mod = importlib.import_module("admin.services.job_service")
    JobService = js_mod.JobService
    BASE = f"http://127.0.0.1:{GO_PORT}"

    def http_req(method, path, payload=None, token=None, kb_id="kb-alpha"):
        headers = {"Content-Type": "application/json"}
        if token:
            headers["Authorization"] = f"Bearer {token}"
        if kb_id:
            headers["x-kb-id"] = kb_id
        body = json.dumps(payload).encode("utf-8") if payload is not None else None
        req = urllib.request.Request(f"{BASE}{path}", data=body, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=10) as resp:
                return resp.status, json.loads(resp.read().decode("utf-8"))
        except urllib.error.HTTPError as exc:
            raw = exc.read().decode("utf-8")
            try:
                return exc.code, json.loads(raw)
            except Exception:
                return exc.code, raw

    st, login_body = http_req("POST", "/api/v1/admin/auth/login", {"username": "yh@qs.al", "password": ADMIN_PASS}, kb_id=None)
    assert st == 200, (st, login_body)
    token = login_body["data"]["token"]
    probes = {}

    # J1: Barrier claim + reclaim + stale fence (job + target)
    st, b1 = http_req("POST", "/api/v1/admin/jobs/build-graph", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha","payload":{"doc_ids":["doc-a","doc-b"]},"max_retries":1}, token)
    assert st == 201, (st, b1)
    j1_id = int(b1["data"]["id"])
    svc1 = JobService(worker_id="qa-W1")
    svc2 = JobService(worker_id="qa-W2")

    st, b1_job = http_req("POST", "/api/v1/admin/jobs/clear-kb", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha"}, token)
    assert st == 201, (st, b1_job)
    j1_solo = int(b1_job["data"]["id"])

    barrier = threading.Barrier(2)
    job_winners = []
    def race_job(svc):
        with SessionLocal() as db:
            barrier.wait()
            c = svc.claim_job(db, j1_solo, lease_seconds=10)
            if c is not None:
                job_winners.append((svc._worker_id, int(c.claim_epoch)))

    ts = [threading.Thread(target=race_job, args=(svc1,)), threading.Thread(target=race_job, args=(svc2,))]
    for t in ts: t.start()
    for t in ts: t.join()
    assert len(job_winners) == 1 and job_winners[0][1] == 1, job_winners
    w1_wid = job_winners[0][0]
    w1_svc = svc1 if w1_wid == "qa-W1" else svc2
    w2_svc = svc2 if w1_wid == "qa-W1" else svc1

    barrier_t = threading.Barrier(2)
    tgt_winners = []
    def race_tgt(svc):
        with SessionLocal() as db:
            barrier_t.wait()
            c = svc.claim_job_target(db, j1_id, doc_id="doc-a", lease_seconds=10)
            if c is not None:
                tgt_winners.append((svc._worker_id, int(c.claim_epoch), int(c.attempt)))

    ts = [threading.Thread(target=race_tgt, args=(svc1,)), threading.Thread(target=race_tgt, args=(svc2,))]
    for t in ts: t.start()
    for t in ts: t.join()
    assert len(tgt_winners) == 1 and tgt_winners[0][1:] == (1, 1), tgt_winners
    tw1_wid = tgt_winners[0][0]
    tw1_svc = svc1 if tw1_wid == "qa-W1" else svc2
    with SessionLocal() as db:
        tw1_tid = db.query(AdminJobTarget).filter_by(job_id=j1_id, doc_id="doc-a").one().id
        db.execute(text("UPDATE admin_jobs SET claim_expires_at = clock_timestamp() - INTERVAL '10 seconds' WHERE id = :id"), {"id": j1_solo})
        db.execute(text("UPDATE admin_job_targets SET claim_expires_at = clock_timestamp() - INTERVAL '10 seconds' WHERE id = :id"), {"id": tw1_tid})
        db.commit()

    reclaimed_j = w2_svc.recover_stale_running_jobs_once()
    reclaimed_t = w2_svc.reclaim_expired_targets_once()
    with SessionLocal() as db:
        j2_claimed = w2_svc.claim_job(db, j1_solo, lease_seconds=10)
        t2_claimed = w2_svc.claim_job_target(db, j1_id, doc_id="doc-a", lease_seconds=10)
        assert j2_claimed and j2_claimed.claim_epoch == 2
        assert t2_claimed and t2_claimed.claim_epoch == 2
        w2_j_ep = int(j2_claimed.claim_epoch)
        w2_t_ep = int(t2_claimed.claim_epoch)
        stale_checks = [
            w1_svc.renew_job_lease(db, j1_solo, claim_epoch=1, worker_id=w1_wid, lease_seconds=10),
            w1_svc.finish_job_fenced(db, j1_solo, claim_epoch=1, worker_id=w1_wid, result={"stale": True}),
            w1_svc.fail_job_fenced(db, j1_solo, claim_epoch=1, worker_id=w1_wid, error_message="stale", result={}),
            tw1_svc.renew_job_target_lease(db, tw1_tid, claim_epoch=1, worker_id=tw1_wid, lease_seconds=10),
            tw1_svc.finish_job_target_fenced(db, tw1_tid, claim_epoch=1, worker_id=tw1_wid, result={}),
            tw1_svc.fail_job_target_fenced(db, tw1_tid, claim_epoch=1, worker_id=tw1_wid, error_message="stale", result={}),
        ]
        assert all(x is False for x in stale_checks), stale_checks

    probes["J1_barrier_claim_reclaim_and_stale_fence"] = {
        "ok": True,
        "job_barrier_winners": job_winners,
        "target_barrier_winners": tgt_winners,
        "reclaimed_jobs": reclaimed_j,
        "reclaimed_targets": reclaimed_t,
        "w2_reclaim_job_epoch": w2_j_ep,
        "w2_reclaim_target_epoch": w2_t_ep,
        "stale_w1_mutations_all_false": True,
    }

    # J2: PG clock boundary & heartbeat exit
    st, b2 = http_req("POST", "/api/v1/admin/jobs/clear-kb", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha"}, token)
    assert st == 201
    j2_id = int(b2["data"]["id"])
    with SessionLocal() as db:
        svc1.claim_job(db, j2_id, lease_seconds=10)
        valid_renew = svc1.renew_job_lease(db, j2_id, claim_epoch=1, worker_id="qa-W1", lease_seconds=10)
        skip_rec = svc2.recover_stale_running_jobs_once(db)
        db.execute(text("UPDATE admin_jobs SET claim_expires_at = clock_timestamp() WHERE id = :id"), {"id": j2_id})
        db.commit()
        boundary_renew = svc1.renew_job_lease(db, j2_id, claim_epoch=1, worker_id="qa-W1", lease_seconds=10)
        db.execute(text("UPDATE admin_jobs SET claim_expires_at = clock_timestamp() - INTERVAL '1 second' WHERE id = :id"), {"id": j2_id})
        db.commit()

    stop_ev = threading.Event()
    lost_ev = threading.Event()
    with patch.object(js_mod, "JOB_HEARTBEAT_INTERVAL_SECONDS", 0.05):
        hb = threading.Thread(target=svc1._heartbeat_loop, args=(j2_id, 1, stop_ev, lost_ev), daemon=True)
        hb.start()
        hb.join(timeout=3.0)
    hb_exited = not hb.is_alive()
    assert hb_exited and lost_ev.is_set()
    assert svc2.recover_stale_running_jobs_once() >= 1
    with SessionLocal() as db:
        row = db.execute(text("SELECT status, claim_epoch FROM admin_jobs WHERE id = :id"), {"id": j2_id}).one()
        assert (row[0], int(row[1])) == ("pending", 1), row
        c2b = svc2.claim_job(db, j2_id, lease_seconds=10)
        assert c2b and c2b.claim_epoch == 2
        c2b_ep = int(c2b.claim_epoch)
        s_fin = svc1.finish_job_fenced(db, j2_id, claim_epoch=1, worker_id="qa-W1", result={})
        s_fail = svc1.fail_job_fenced(db, j2_id, claim_epoch=1, worker_id="qa-W1", error_message="late", result={})
        assert not s_fin and not s_fail

    probes["J2_pg_clock_boundary_and_heartbeat_exit"] = {
        "ok": True,
        "valid_p_lt_l_renew": valid_renew,
        "reclaim_skipped_while_valid": skip_rec,
        "boundary_p_ge_l_renew": boundary_renew,
        "heartbeat_exited_cleanly": hb_exited,
        "lease_lost_event_set": lost_ev.is_set(),
        "reclaimed_epoch_preserved_and_next_epoch": c2b_ep,
        "stale_finish_and_fail_zero_rows": True,
    }

    # J3: Timeout isolation & legitimate timeout
    with SessionLocal() as db:
        ja = AdminJob(job_type="clear_kb", status="pending", kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", execution_plane="system", payload='{"kb_id":"kb-alpha"}')
        db.add(ja); db.commit(); db.refresh(ja); ja_id = ja.id
    fail_returns = []
    orig_fail = svc1.fail_job_fenced
    def spy_fail(*a, **kw):
        res = orig_fail(*a, **kw)
        fail_returns.append(res)
        return res
    entered = threading.Event()
    def slow_exec(**kw):
        entered.set()
        time.sleep(0.60)
        return {"ok": True}
    with patch.object(js_mod, "JOB_EXECUTION_TIMEOUT_SECONDS", 0.35), \
         patch.object(js_mod, "JOB_WORKER_LEASE_SECONDS", 1), \
         patch.object(svc1, "_verify_job_checkpoint", return_value=None), \
         patch.object(svc1, "_execute_job_logic", side_effect=slow_exec), \
         patch.object(svc1, "fail_job_fenced", side_effect=spy_fail):
        t_run = threading.Thread(target=svc1.run_job, args=(ja_id,), daemon=True)
        t_run.start()
        assert entered.wait(timeout=3.0)
        with SessionLocal() as db:
            db.execute(text("UPDATE admin_jobs SET claim_expires_at = clock_timestamp() - INTERVAL '5 seconds' WHERE id = :id"), {"id": ja_id})
            db.commit()
        assert svc2.recover_stale_running_jobs_once() >= 1
        with SessionLocal() as db:
            ca = svc2.claim_job(db, ja_id, lease_seconds=10)
            assert ca and ca.claim_epoch == 2
            assert svc2.finish_job_fenced(db, ja_id, claim_epoch=2, worker_id="qa-W2", result={"winner": "W2"})
        t_run.join(timeout=3.0)
    with SessionLocal() as db:
        row_a = db.execute(text("SELECT status, claim_epoch FROM admin_jobs WHERE id = :id"), {"id": ja_id}).one()
        assert (row_a[0], int(row_a[1])) == ("succeeded", 2) and fail_returns == [False], (row_a, fail_returns)

    with SessionLocal() as db:
        jb = AdminJob(job_type="clear_kb", status="pending", kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", execution_plane="system", payload='{"kb_id":"kb-alpha"}')
        db.add(jb); db.commit(); db.refresh(jb); jb_id = jb.id
    with patch.object(js_mod, "JOB_EXECUTION_TIMEOUT_SECONDS", 0.08), \
         patch.object(js_mod, "JOB_WORKER_LEASE_SECONDS", 15), \
         patch.object(svc1, "_verify_job_checkpoint", return_value=None), \
         patch.object(svc1, "_execute_job_logic", side_effect=lambda **kw: (time.sleep(0.18), {"ok": True})[1]):
        svc1.run_job(jb_id)
    with SessionLocal() as db:
        row_b = db.execute(text("SELECT status, error_message FROM admin_jobs WHERE id = :id"), {"id": jb_id}).one()
        assert row_b[0] == "failed" and "JobExecutionTimeoutError" in (row_b[1] or ""), row_b

    probes["J3_timeout_isolation_and_legitimate_timeout"] = {
        "ok": True,
        "case_a_stale_fail_fenced_returned": fail_returns,
        "case_a_final_parent_state": [row_a[0], int(row_a[1])],
        "case_b_legitimate_p_lt_l_status": row_b[0],
        "case_b_timeout_error_recorded": True,
    }

    # J4: Selective retry, max retries, duplicate cancel, and PG auth_version revocation via live Go gateway
    st, b4 = http_req("POST", "/api/v1/admin/jobs/build-graph", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha","payload":{"doc_ids":["doc-a","doc-b"]},"max_retries":1}, token)
    assert st == 201
    j4_id = int(b4["data"]["id"])
    with SessionLocal() as db:
        svc1.claim_job(db, j4_id, lease_seconds=10)
        ta = svc1.claim_job_target(db, j4_id, doc_id="doc-a", lease_seconds=10)
        tb = svc1.claim_job_target(db, j4_id, doc_id="doc-b", lease_seconds=10)
        assert svc1.finish_job_target_fenced(db, ta.id, claim_epoch=ta.claim_epoch, worker_id="qa-W1", result={"ok": True})
        assert svc1.fail_job_target_fenced(db, tb.id, claim_epoch=tb.claim_epoch, worker_id="qa-W1", error_message="err-b")
        svc1.aggregate_job_targets(db, j4_id)

    st_ret, ret_body = http_req("POST", f"/api/v1/admin/jobs/{j4_id}:retry", {"target_doc_ids": ["doc-b"]}, token)
    assert st_ret == 200, (st_ret, ret_body)
    with SessionLocal() as db:
        p_row = db.execute(text("SELECT status, run_round, retry_count, version FROM admin_jobs WHERE id = :id"), {"id": j4_id}).one()
        ta2 = db.query(AdminJobTarget).filter_by(job_id=j4_id, doc_id="doc-a").one()
        tb2 = db.query(AdminJobTarget).filter_by(job_id=j4_id, doc_id="doc-b").one()
        assert ta2.state == "succeeded" and tb2.state == "pending" and tb2.claim_epoch == 1
        svc1.claim_job(db, j4_id, lease_seconds=10)
        tb3 = svc1.claim_job_target(db, j4_id, doc_id="doc-b", lease_seconds=10)
        assert tb3.claim_epoch == 2
        tb3_ep = int(tb3.claim_epoch)
        svc1.fail_job_target_fenced(db, tb3.id, claim_epoch=tb3.claim_epoch, worker_id="qa-W1", error_message="err-b2")
        svc1.aggregate_job_targets(db, j4_id)
        p_before_max = db.execute(text("SELECT status, run_round, retry_count, version FROM admin_jobs WHERE id = :id"), {"id": j4_id}).one()

    st_max, max_body = http_req("POST", f"/api/v1/admin/jobs/{j4_id}:retry", {"target_doc_ids": ["doc-b"]}, token)
    assert st_max == 400 and max_body.get("data", {}).get("error_code") == "JOB_MAX_RETRIES_REACHED", (st_max, max_body)
    with SessionLocal() as db:
        p_after = db.execute(text("SELECT status, run_round, retry_count, version FROM admin_jobs WHERE id = :id"), {"id": j4_id}).one()
        assert tuple(p_after) == tuple(p_before_max) == ("failed", 2, 1, 6), (p_after, p_before_max)

    st_c0, c_body = http_req("POST", "/api/v1/admin/jobs/clear-kb", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha"}, token)
    assert st_c0 == 201
    jc_id = int(c_body["data"]["id"])
    st_c1, _ = http_req("POST", f"/api/v1/admin/jobs/{jc_id}:cancel", {}, token)
    st_c2, _ = http_req("POST", f"/api/v1/admin/jobs/{jc_id}:cancel", {}, token)
    assert (st_c1, st_c2) == (200, 200)

    st_av, av_body = http_req("POST", "/api/v1/admin/jobs/clear-kb", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha"}, token)
    assert st_av == 201
    jav_id = int(av_body["data"]["id"])
    with SessionLocal() as db:
        db.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 7"))
        db.commit()
    exec_calls = [0]
    def count_exec(**kw):
        exec_calls[0] += 1
        return {"ok": True}
    with patch.object(svc1, "_execute_job_logic", side_effect=count_exec):
        svc1.run_job(jav_id)
    with SessionLocal() as db:
        row_av = db.execute(text("SELECT status, error_message FROM admin_jobs WHERE id = :id"), {"id": jav_id}).one()
        assert exec_calls[0] == 0 and row_av[0] == "failed" and "TOKEN_REVOKED" in (row_av[1] or ""), (exec_calls, row_av)

    with SessionLocal() as db:
        db.execute(text("UPDATE admin_users SET auth_version = 1 WHERE id = 7"))
        db.commit()
    st, login_body2 = http_req("POST", "/api/v1/admin/auth/login", {"username": "yh@qs.al", "password": ADMIN_PASS}, kb_id=None)
    assert st == 200
    token = login_body2["data"]["token"]

    probes["J4_batch_retry_max_cancel_and_auth_revoke"] = {
        "ok": True,
        "selective_retry_status": st_ret,
        "post_retry_parent": [p_row[0], int(p_row[1]), int(p_row[2]), int(p_row[3])],
        "post_retry_target_b_pending_epoch": 1,
        "post_claim_target_b_epoch": tb3_ep,
        "max_retries_status": st_max,
        "max_retries_error": "JOB_MAX_RETRIES_REACHED",
        "max_retries_counters_unchanged": True,
        "duplicate_cancel_statuses": [st_c1, st_c2],
        "auth_revoke_exec_calls": exec_calls[0],
        "auth_revoke_job_status": row_av[0],
        "auth_revoke_token_revoked": True,
    }

    # J5: Empty doc_ids, omitted doc_ids, dedup, mixed outcome, add_job_targets, reindex reset
    with SessionLocal() as db:
        jobs_before = db.execute(text("SELECT count(*) FROM admin_jobs")).scalar()
    empty_statuses = []
    for bad_val in ([], ["  "], None):
        s_bad1, _ = http_req("POST", "/api/graph/build", {"source":"qa","doc_ids": bad_val}, token)
        s_bad2, _ = http_req("POST", "/api/v1/admin/jobs/build-graph", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha","payload":{"doc_ids": bad_val}}, token)
        empty_statuses.extend([s_bad1, s_bad2])
    assert all(s == 400 for s in empty_statuses), empty_statuses
    with SessionLocal() as db:
        assert db.execute(text("SELECT count(*) FROM admin_jobs")).scalar() == jobs_before

    st_omit, _ = http_req("POST", "/api/v1/admin/jobs/build-graph", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha"}, token)
    assert st_omit == 201

    st_dedup, dedup_body = http_req("POST", "/api/v1/admin/jobs/build-graph", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha","payload":{"doc_ids":["d2","d1","d2"]}}, token)
    assert st_dedup == 201
    jdedup_id = int(dedup_body["data"]["id"])
    with SessionLocal() as db:
        dedup_docs = [r[0] for r in db.execute(text("SELECT doc_id FROM admin_job_targets WHERE job_id = :id ORDER BY doc_id ASC"), {"id": jdedup_id}).fetchall()]
        assert dedup_docs == ["d1", "d2"], dedup_docs

    st_mix, mix_body = http_req("POST", "/api/v1/admin/jobs/build-graph", {"tenant_id":"tenant-a","project_id":"project-a","kb_id":"kb-alpha","payload":{"doc_ids":["doc-a","doc-b","doc-c"]}}, token)
    assert st_mix == 201
    jmix_id = int(mix_body["data"]["id"])
    with SessionLocal() as db:
        svc1.claim_job(db, jmix_id, lease_seconds=10)
        t_a = svc1.claim_job_target(db, jmix_id, doc_id="doc-a", lease_seconds=10)
        t_b = svc1.claim_job_target(db, jmix_id, doc_id="doc-b", lease_seconds=10)
        svc1.finish_job_target_fenced(db, t_a.id, claim_epoch=t_a.claim_epoch, worker_id="qa-W1", result={"ok": True})
        svc1.fail_job_target_fenced(db, t_b.id, claim_epoch=t_b.claim_epoch, worker_id="qa-W1", error_message="b-fail")
        db.execute(text("UPDATE admin_job_targets SET state='cancelled' WHERE job_id=:id AND doc_id='doc-c'"), {"id": jmix_id})
        db.commit()
        agg = svc1.aggregate_job_targets(db, jmix_id)
        agg_res = json.loads(agg.result)
        assert agg.status == "failed" and agg_res.get("outcome") == "partial_success", (agg.status, agg_res)
        mix_st_val = str(agg.status)
        try:
            svc1.add_job_targets(db, jmix_id, ["doc-x"])
            raise AssertionError("Expected ValidationException")
        except ValidationException:
            exp_rejected = True

        with engine.begin() as conn:
            t1 = {"kb_id": "kb-alpha", "doc_id": "doc-a", "tenant_id": "tenant-a", "project_id": "project-a", "chunk_id": "chunk-rx-1", "target_revision": 1}
            r1 = enqueue_on_connection(conn, [t1], source="qa")
            rx_id = r1["jobs"][0]["child_job_id"]
            conn.execute(text("UPDATE admin_jobs SET status='cancelled', cancel_requested=TRUE, claim_epoch=3, run_round=1, version=2 WHERE id=:id"), {"id": rx_id})
            r2 = enqueue_on_connection(conn, [t1], source="qa")
            assert r2["jobs"][0]["outcome"] == "reset", r2
            rx_row = conn.execute(text("SELECT status, cancel_requested, claim_epoch, run_round, version FROM admin_jobs WHERE id=:id"), {"id": rx_id}).one()
            assert tuple(rx_row) == ("pending", False, 3, 2, 3), rx_row

    probes["J5_empty_doc_ids_dedup_mixed_and_reindex_reset"] = {
        "ok": True,
        "empty_doc_ids_statuses": empty_statuses,
        "omitted_doc_ids_status": st_omit,
        "dedup_target_doc_ids": dedup_docs,
        "mixed_outcome": agg_res.get("outcome"),
        "mixed_status": mix_st_val,
        "batch_expansion_rejected": exp_rejected,
        "reindex_reset_state": [rx_row[0], bool(rx_row[1]), int(rx_row[2]), int(rx_row[3]), int(rx_row[4])],
    }

    # J6: Official check_jobs_api.py live smoke against -race Go gateway
    p6 = subprocess.run(
        [sys.executable, f"{WT7}/backend/tests/check_jobs_api.py", "--base-url", BASE, "--admin-token", token],
        cwd=f"{WT7}/backend",
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
    )
    assert p6.returncode == 0 and "JOBS_API_SMOKE_OK" in p6.stdout, (p6.returncode, p6.stdout)
    probes["J6_check_jobs_api_live_smoke"] = {
        "ok": True,
        "exit_code": p6.returncode,
        "output_lines": [l for l in p6.stdout.splitlines() if l.strip()],
    }

    out_doc = {"probes": probes, "ports": {"pg": PG_PORT, "go": GO_PORT}}
    with open(f"{QA2}/qa-live-job-fencing-probes.json", "w") as f:
        json.dump(out_doc, f, indent=2)
    print("LIVE_QA7_V2_PROBES_OK")

if __name__ == "__main__":
    if MODE == "seed":
        seed()
    elif MODE == "probes":
        run_probes()
    else:
        raise SystemExit(f"unknown mode {MODE}")
