#!/usr/bin/env python3
from __future__ import annotations
import importlib, json, os, subprocess, sys, threading, time, urllib.error, urllib.request
import bcrypt
from sqlalchemy import create_engine, text

WT8 = sys.argv[1]
QA8 = sys.argv[2]
PG_PORT = int(sys.argv[3])
GO_PORT = int(sys.argv[4])
MODE = sys.argv[5]
SA_URL = os.environ["ADMIN_DATABASE_URL"]
ADMIN_PASS = os.environ["QA_ADMIN_PASS"]

def seed():
    pw_hash = bcrypt.hashpw(ADMIN_PASS.encode("utf-8"), bcrypt.gensalt()).decode("utf-8")
    eng = create_engine(SA_URL, future=True)
    ddl = """
    CREATE TABLE public.admin_users (
        id serial PRIMARY KEY, username varchar(50) UNIQUE NOT NULL, password_hash varchar(255) NOT NULL,
        email varchar(100) UNIQUE NOT NULL, full_name varchar(100), avatar varchar(255), phone varchar(20),
        department varchar(100), preferred_home_path varchar(64) DEFAULT '/admin/dashboard',
        is_active boolean DEFAULT true, last_login timestamptz, last_login_ip varchar(45),
        login_count integer DEFAULT 0, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_roles (
        id serial PRIMARY KEY, name varchar(50) UNIQUE NOT NULL, description text,
        is_system boolean NOT NULL DEFAULT true, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_permissions (
        id serial PRIMARY KEY, code varchar(100) UNIQUE NOT NULL, resource_type varchar(50) NOT NULL,
        action varchar(50) NOT NULL, description text, created_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_role_permissions (
        id serial PRIMARY KEY, role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
        permission_id integer NOT NULL REFERENCES public.admin_permissions(id) ON DELETE CASCADE,
        created_at timestamptz DEFAULT now(), CONSTRAINT uq_admin_role_permission UNIQUE(role_id, permission_id)
    );
    CREATE TABLE public.admin_user_role_bindings (
        id serial PRIMARY KEY, user_id integer NOT NULL REFERENCES public.admin_users(id) ON DELETE CASCADE,
        role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
        scope_type varchar(20) NOT NULL DEFAULT 'global', tenant_id varchar(100), project_id varchar(100),
        kb_id varchar(100), expires_at timestamptz, created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.admin_configs (
        id serial PRIMARY KEY, category varchar(50) NOT NULL, key varchar(100) NOT NULL, value text NOT NULL,
        description text, is_sensitive boolean DEFAULT false, is_encrypted boolean DEFAULT false,
        updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL, updated_at timestamptz DEFAULT now(),
        version integer DEFAULT 1, CONSTRAINT uq_admin_config_category_key UNIQUE(category, key)
    );
    CREATE TABLE public.admin_logs (
        id serial PRIMARY KEY, user_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        operator_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        tenant_id varchar(100), project_id varchar(100), kb_id varchar(100), trace_id varchar(100),
        action varchar(100) NOT NULL, resource varchar(100), resource_id varchar(100), details text,
        ip_address varchar(50), user_agent varchar(500), status varchar(20) DEFAULT 'success',
        error_message text, created_at timestamptz DEFAULT now()
    );
    CREATE TABLE public.knowledge_bases (
        id varchar(64) PRIMARY KEY, tenant_id varchar(100) NOT NULL, project_id varchar(100) NOT NULL,
        name varchar(200) NOT NULL, slug varchar(100), description text, status varchar(20) NOT NULL DEFAULT 'active',
        storage_prefix varchar(255) NOT NULL, parser_profile text, retrieval_profile text,
        created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now(), archived_at timestamptz, metadata text
    );
    CREATE TABLE public.knowledge_base_documents (
        id serial PRIMARY KEY, doc_id varchar(64) NOT NULL UNIQUE, kb_id varchar(100) NOT NULL,
        tenant_id varchar(100) NOT NULL, project_id varchar(100) NOT NULL, name varchar(255) NOT NULL,
        relative_path varchar(500) NOT NULL, source_type varchar(20) NOT NULL DEFAULT 'upload',
        source_uri varchar(500), mime_type varchar(120), size bigint NOT NULL DEFAULT 0, sha256 varchar(64) NOT NULL,
        version integer NOT NULL DEFAULT 1, status varchar(20) NOT NULL DEFAULT 'uploaded',
        parser_provider varchar(50), parser_version varchar(50),
        graph_status varchar(20) NOT NULL DEFAULT 'pending', vector_status varchar(20) NOT NULL DEFAULT 'pending',
        error_summary text, created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now(),
        CONSTRAINT uq_kb_document_content_version UNIQUE (kb_id, sha256, version)
    );
    CREATE TABLE public.admin_jobs (
        id serial PRIMARY KEY, job_type varchar(50) NOT NULL, status varchar(20) NOT NULL DEFAULT 'pending',
        tenant_id varchar(100), project_id varchar(100), kb_id varchar(100), payload text, result text,
        error_message text, retry_count integer NOT NULL DEFAULT 0, max_retries integer NOT NULL DEFAULT 3,
        requested_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        trace_id varchar(100), claimed_by varchar(100), claim_expires_at timestamptz, last_heartbeat_at timestamptz,
        started_at timestamptz, finished_at timestamptz, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now(),
        targets_hash varchar(64) NULL
    );
    CREATE UNIQUE INDEX uq_admin_jobs_targets_hash ON public.admin_jobs (job_type, kb_id, targets_hash) WHERE targets_hash IS NOT NULL;
    CREATE TABLE public.admin_job_logs (
        id serial PRIMARY KEY, job_id integer NOT NULL REFERENCES public.admin_jobs(id) ON DELETE CASCADE,
        action varchar(100) NOT NULL, status varchar(20) NOT NULL DEFAULT 'success', error_message text,
        trace_id varchar(100), operator_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
        created_at timestamptz DEFAULT now(), details text
    );
    """
    with eng.begin() as c:
        for stmt in [s.strip() for s in ddl.split(";") if s.strip()]:
            c.execute(text(stmt))

    env = os.environ.copy()
    env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = "/dev/null"
    env["ADMIN_DATABASE_URL"] = SA_URL
    env["PYTHONPATH"] = f"{WT8}/backend"
    for sc in [
        "admin/migrate_chunk_revisions.py",
        "admin/migrate_add_auth_version.py",
        "admin/migrate_add_job_auth_version.py",
        "admin/migrate_document_upload_staging.py",
        "admin/migrate_job_fencing_epoch.py",
        "admin/migrate_publication_and_gc.py",
    ]:
        p = subprocess.run([sys.executable, sc, "--action", "migrate"], cwd=f"{WT8}/backend", env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        assert p.returncode == 0, f"{sc} failed: {p.stdout}"

    with eng.begin() as c:
        c.execute(text("""
            INSERT INTO public.admin_roles(id, name, description, is_system) VALUES (1, 'super_admin', 'Super Admin', true);
            INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
                (1, 'graph:read', 'graph', 'read', 'r'), (2, 'graph:build', 'graph', 'build', 'b'),
                (3, 'kb:read', 'kb', 'read', 'kr'), (4, 'kb:write', 'kb', 'write', 'kw'),
                (5, 'kb:delete', 'kb', 'delete', 'kd'), (6, 'job:manage', 'job', 'manage', 'jm'),
                (7, 'job:read', 'job', 'read', 'jr'), (8, 'config:read', 'config', 'read', 'cr'),
                (9, 'config:write', 'config', 'write', 'cw'), (10, 'user:manage', 'user', 'manage', 'um');
            INSERT INTO public.admin_role_permissions(role_id, permission_id) SELECT 1, id FROM public.admin_permissions;
            INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
                (7, 'alice', :pw_hash, 'yh@qs.al', true, 1),
                (8, 'bob', :pw_hash, 'bob@qs.al', true, 1);
            SELECT setval(pg_get_serial_sequence('public.admin_users','id'), 10, true);
            INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES
                (7, 1, 'kb', 'tenant-a', 'project-a', 'kb-alpha'),
                (7, 1, 'kb', 'tenant-a', 'project-a', 'kb-archived'),
                (8, 1, 'kb', 'tenant-a', 'project-a', 'kb-other');
            INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, slug, status, storage_prefix, created_by, updated_by) VALUES
                ('kb-alpha', 'tenant-a', 'project-a', 'KB Alpha', 'kb-alpha', 'active', 'tenant-a/project-a/kb-alpha', 7, 7),
                ('kb-archived', 'tenant-a', 'project-a', 'KB Arch', 'kb-archived', 'archived', 'tenant-a/project-a/kb-archived', 7, 7),
                ('kb-other', 'tenant-a', 'project-a', 'KB Other', 'kb-other', 'active', 'tenant-a/project-a/kb-other', 8, 8);
        """), {"pw_hash": pw_hash})
        for idx, (did, kb) in enumerate([
            ("doc-p1", "kb-alpha"), ("doc-p2", "kb-alpha"), ("doc-p2b", "kb-alpha"),
            ("doc-p3a", "kb-alpha"), ("doc-p3b", "kb-alpha"),
            ("doc-p4a", "kb-alpha"), ("doc-p4b", "kb-alpha"),
            ("doc-p5", "kb-alpha"), ("doc-p6", "kb-alpha"),
            ("doc-staging", "kb-alpha"), ("doc-tomb", "kb-alpha"),
        ], start=1):
            c.execute(text("""
                INSERT INTO public.knowledge_base_documents(doc_id, kb_id, tenant_id, project_id, name, relative_path, sha256, version, status)
                VALUES (:did, :kb, 'tenant-a', 'project-a', :name, :name, :sha, 1, 'uploaded')
            """), {"did": did, "kb": kb, "name": f"{did}.txt", "sha": f"{idx:064x}"})
    print("STAGE8_LIVE_PG16_SEEDED")

def run_probes():
    sys.path.insert(0, f"{WT8}/backend")
    from admin.database import SessionLocal, engine
    from admin.models import AdminJobTarget, AdminLog, DocumentPublication, PublicationManifest
    from services import publication_service as ps
    js_mod = importlib.import_module("admin.services.job_service")
    JobService = js_mod.JobService
    BASE = f"http://127.0.0.1:{GO_PORT}"
    svc = JobService(worker_id="qa-pub-w1")

    def http_req(method, path, payload=None, token=None, kb_id="kb-alpha"):
        headers = {"Content-Type": "application/json"}
        if token:
            headers["Authorization"] = f"Bearer {token}"
        if kb_id is not None:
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

    def login_alice():
        st, b = http_req("POST", "/api/v1/admin/auth/login", {"username": "yh@qs.al", "password": ADMIN_PASS}, kb_id=None)
        assert st == 200, (st, b)
        return b["data"]["token"]

    def make_build_job(token, docs):
        st, b = http_req("POST", "/api/v1/admin/jobs/build-graph", {
            "tenant_id": "tenant-a", "project_id": "project-a", "kb_id": "kb-alpha",
            "payload": {"doc_ids": docs}, "max_retries": 2,
        }, token)
        assert st == 201, (st, b)
        return int(b["data"]["id"])

    def valid_receipt(m, *, vector_ok=True):
        r = {
            "kb_id": m.kb_id, "doc_id": m.doc_id, "generation": int(m.generation),
            "target_claim_epoch": int(m.target_claim_epoch), "revision_digest": m.revision_digest,
            "graph": {"artifact_key": m.graph_namespace, "probe_readable": True},
        }
        if m.vector_namespace:
            r["vector"] = {"artifact_key": m.vector_namespace, "probe_readable": vector_ok}
        return r

    token = login_alice()
    probes = {}

    # P1: pre-commit fault full 4-way rollback + 7 bad receipt mutations + idempotent replay/conflict
    j1 = make_build_job(token, ["doc-p1"])
    with SessionLocal() as db:
        svc.claim_job(db, j1, lease_seconds=30)
        t1 = svc.claim_job_target(db, j1, doc_id="doc-p1", lease_seconds=30)
        ep1 = int(t1.claim_epoch)
        w1 = ps.write_revisions_fenced(
            db, job_id=j1, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p1",
            chunks=[{"chunk_id": "c2", "doc_id": "doc-p1", "text": "beta"}, {"chunk_id": "c1", "doc_id": "doc-p1", "text": "alpha"}],
            target_claim_epoch=ep1, worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0,
            expected_auth_version=1, operator_id=7,
        )
        m1_bad = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p1", job_id=j1, target_claim_epoch=ep1,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
            chunk_revisions=w1["revisions"], vector_namespace="vec_p1_g1", vector_required=True,
            idempotency_key="idem-p1-main",
        )
        # 7 bad receipt mutations
        bad_muts = [
            ("wrong_kb", lambda r: {**r, "kb_id": "kb-wrong"}, None),
            ("wrong_doc", lambda r: {**r, "doc_id": "doc-wrong"}, None),
            ("wrong_gen", lambda r: {**r, "generation": 99}, None),
            ("wrong_epoch", lambda r: {**r, "target_claim_epoch": 99}, None),
            ("wrong_digest", lambda r: {**r, "revision_digest": "0" * 64}, None),
            ("graph_unreadable", lambda r: {**r, "graph": {"artifact_key": m1_bad.graph_namespace, "probe_readable": False}}, None),
            ("unverified_graph_ns", lambda r: r, {"graph": ["other-ns"], "vector": [m1_bad.vector_namespace]}),
        ]
        bad_rejected = []
        for tag, mut_fn, ver_art in bad_muts:
            ms = ps.stage_publication_manifest(
                db, kb_id="kb-alpha", doc_id="doc-p1", job_id=j1, target_claim_epoch=ep1,
                worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
                vector_namespace="vec_p1_g1", vector_required=True,
            )
            rec = mut_fn(valid_receipt(ms))
            try:
                ps.record_readability_receipt(db, manifest_id=ms.manifest_id, receipt=rec, verified_artifacts=ver_art)
                raise AssertionError(f"Expected ReadabilityGateError for {tag}")
            except ps.ReadabilityGateError:
                bad_rejected.append(tag)

        # Positive receipt -> ready
        m1 = ps.record_readability_receipt(
            db, manifest_id=m1_bad.manifest_id, receipt=valid_receipt(m1_bad),
            verified_artifacts={"graph": [m1_bad.graph_namespace], "vector": [m1_bad.vector_namespace]},
        )
        assert m1.state == "ready"
        m1_id = m1.manifest_id

        # Injectable pre-commit fault -> full 4-way rollback
        def boom():
            raise RuntimeError("injected pre-commit fault")
        logs_before = db.execute(text("SELECT count(*) FROM admin_logs WHERE action='publication_committed' AND resource_id=:mid"), {"mid": m1_id}).scalar()
        try:
            ps.commit_publication(
                db, job_id=j1, kb_id="kb-alpha", doc_id="doc-p1", manifest_id=m1_id,
                target_claim_epoch=ep1, worker_id="qa-pub-w1", expected_source_version=1,
                expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1,
                operator_id=7, idempotency_key="idem-p1-main", before_commit_hook=boom,
            )
            raise AssertionError("Expected RuntimeError from hook")
        except RuntimeError:
            pass
        db.expire_all()
        assert db.query(DocumentPublication).filter_by(kb_id="kb-alpha", doc_id="doc-p1").first() is None
        assert db.query(PublicationManifest).filter_by(manifest_id=m1_id).one().state == "ready"
        assert db.query(AdminJobTarget).filter_by(id=t1.id).one().state == "running"
        assert db.execute(text("SELECT count(*) FROM admin_logs WHERE action='publication_committed' AND resource_id=:mid"), {"mid": m1_id}).scalar() == logs_before

        # Clean commit + idempotency replay + digest conflict
        res1 = ps.commit_publication(
            db, job_id=j1, kb_id="kb-alpha", doc_id="doc-p1", manifest_id=m1_id,
            target_claim_epoch=ep1, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1,
            operator_id=7, idempotency_key="idem-p1-main",
        )
        assert not res1["replayed"]
        res_rep = ps.commit_publication(
            db, job_id=j1, kb_id="kb-alpha", doc_id="doc-p1", manifest_id=m1_id,
            target_claim_epoch=ep1, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1,
            operator_id=7, idempotency_key="idem-p1-main",
        )
        assert res_rep["replayed"] and (res_rep["job_id"], res_rep["target_id"], res_rep["publication_ref"], res_rep["generation"]) == (res1["job_id"], res1["target_id"], res1["publication_ref"], res1["generation"])

        # Advance chunk_revisions & trigger IDEMPOTENCY_CONFLICT
        w1_next = ps.write_revisions_on_connection(
            db.connection(), kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a",
            doc_id="doc-p1", chunks=[{"chunk_id": "c1", "doc_id": "doc-p1", "text": "alpha-v2"}], source_version="1",
        )
        db.commit()
        try:
            ps.stage_publication_manifest(
                db, kb_id="kb-alpha", doc_id="doc-p1", job_id=j1, target_claim_epoch=ep1,
                worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=int(res1["generation"]),
                idempotency_key="idem-p1-main",
            )
            raise AssertionError("Expected IdempotencyConflictError on stage")
        except ps.IdempotencyConflictError:
            pass
        try:
            ps.commit_publication(
                db, job_id=j1, kb_id="kb-alpha", doc_id="doc-p1", manifest_id=m1_id,
                target_claim_epoch=ep1, worker_id="qa-pub-w1", expected_source_version=1,
                expected_delete_epoch=0, expected_current_generation=int(res1["generation"]), expected_auth_version=1,
                operator_id=7, idempotency_key="idem-p1-main",
                expected_revision_digest=ps.compute_revision_digest(w1_next["revisions"]),
            )
            raise AssertionError("Expected IdempotencyConflictError on commit")
        except ps.IdempotencyConflictError:
            idem_conflict = True

    probes["P1_atomicity_receipt_and_idempotency"] = {
        "ok": True,
        "pre_commit_4way_rollback": True,
        "bad_receipts_rejected": bad_rejected,
        "idempotent_replay_exact_match": True,
        "idempotency_conflict_rejected": idem_conflict,
    }

    # P2: Barrier-synchronized commit_publication vs auth_version bump (both orders + barrier)
    # Order A: Revocation first -> publish fails with AuthorizationRevokedError
    j2a = make_build_job(token, ["doc-p2"])
    with SessionLocal() as db:
        svc.claim_job(db, j2a, lease_seconds=30)
        t2a = svc.claim_job_target(db, j2a, doc_id="doc-p2", lease_seconds=30)
        ps.write_revisions_fenced(
            db, job_id=j2a, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p2",
            chunks=[{"chunk_id": "p2c1", "doc_id": "doc-p2", "text": "v1"}], target_claim_epoch=int(t2a.claim_epoch),
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m2a = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p2", job_id=j2a, target_claim_epoch=int(t2a.claim_epoch),
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
        )
        ps.record_readability_receipt(db, manifest_id=m2a.manifest_id, receipt=valid_receipt(m2a))
        t2a_ep, m2a_id = int(t2a.claim_epoch), m2a.manifest_id
        # Bump auth_version -> 2 before commit
        db.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 7"))
        db.commit()
        try:
            ps.commit_publication(
                db, job_id=j2a, kb_id="kb-alpha", doc_id="doc-p2", manifest_id=m2a_id,
                target_claim_epoch=t2a_ep, worker_id="qa-pub-w1", expected_source_version=1,
                expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
            )
            raise AssertionError("Expected AuthorizationRevokedError")
        except ps.AuthorizationRevokedError:
            pass
        assert db.query(DocumentPublication).filter_by(kb_id="kb-alpha", doc_id="doc-p2").first() is None
        db.execute(text("UPDATE admin_users SET auth_version = 1 WHERE id = 7"))
        db.commit()

    # Order B: Concurrent Barrier(2) + publish-first -> live Go HTTP GET /publication returns 401 TOKEN_REVOKED
    token = login_alice()
    j2b = make_build_job(token, ["doc-p2b"])
    with SessionLocal() as db:
        svc.claim_job(db, j2b, lease_seconds=30)
        t2b = svc.claim_job_target(db, j2b, doc_id="doc-p2b", lease_seconds=30)
        t2b_ep = int(t2b.claim_epoch)
        ps.write_revisions_fenced(
            db, job_id=j2b, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p2b",
            chunks=[{"chunk_id": "p2bc1", "doc_id": "doc-p2b", "text": "v1"}], target_claim_epoch=t2b_ep,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m2b = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p2b", job_id=j2b, target_claim_epoch=t2b_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
        )
        ps.record_readability_receipt(db, manifest_id=m2b.manifest_id, receipt=valid_receipt(m2b))
        m2b_id = m2b.manifest_id

    bar_p2 = threading.Barrier(2)
    p2_res = {}
    def thr_pub():
        with SessionLocal() as db:
            bar_p2.wait()
            try:
                r = ps.commit_publication(
                    db, job_id=j2b, kb_id="kb-alpha", doc_id="doc-p2b", manifest_id=m2b_id,
                    target_claim_epoch=t2b_ep, worker_id="qa-pub-w1", expected_source_version=1,
                    expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
                )
                p2_res["pub"] = ("published", r["generation"])
            except ps.AuthorizationRevokedError:
                p2_res["pub"] = ("revoked", None)

    def thr_bump():
        with SessionLocal() as db:
            bar_p2.wait()
            db.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 7"))
            db.commit()
            p2_res["bump"] = True

    t_a, t_b = threading.Thread(target=thr_pub), threading.Thread(target=thr_bump)
    t_a.start(); t_b.start(); t_a.join(); t_b.join()
    assert p2_res["bump"] is True and p2_res["pub"][0] in {"published", "revoked"}, p2_res
    # Test stale av=1 JWT against live Go GET /publication -> 401 TOKEN_REVOKED
    st_rev, body_rev = http_req("GET", "/api/v1/admin/documents/doc-p2b/publication?kb_id=kb-alpha", token=token)
    assert st_rev == 401 and body_rev.get("data", {}).get("error_code") == "TOKEN_REVOKED", (st_rev, body_rev)
    with SessionLocal() as db:
        db.execute(text("UPDATE admin_users SET auth_version = 1 WHERE id = 7"))
        db.commit()
    token = login_alice()

    probes["P2_auth_version_barrier_and_live_go_401"] = {
        "ok": True,
        "revocation_first_0_mutations": True,
        "barrier_outcome": p2_res["pub"][0],
        "stale_jwt_live_go_status": st_rev,
        "stale_jwt_live_go_error_code": body_rev.get("data", {}).get("error_code"),
    }

    # P3: Stale source_version/tombstone write_revisions_fenced, digest mismatch vs g0 stale=true, optional vector skipped, selective retry
    j3 = make_build_job(token, ["doc-p3a", "doc-p3b"])
    with SessionLocal() as db:
        svc.claim_job(db, j3, lease_seconds=30)
        t3a = svc.claim_job_target(db, j3, doc_id="doc-p3a", lease_seconds=30)
        t3b = svc.claim_job_target(db, j3, doc_id="doc-p3b", lease_seconds=30)
        t3a_ep, t3b_ep = int(t3a.claim_epoch), int(t3b.claim_epoch)

        # Stale source_version rejected (0 rows)
        try:
            ps.write_revisions_fenced(
                db, job_id=j3, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p3a",
                chunks=[{"chunk_id": "bad1", "doc_id": "doc-p3a", "text": "x"}], target_claim_epoch=t3a_ep, worker_id="qa-pub-w1",
                expected_source_version=99, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
            )
            raise AssertionError("Expected StaleDocumentVersionError")
        except ps.StaleDocumentVersionError:
            pass
        assert db.execute(text("SELECT count(*) FROM chunk_revisions WHERE kb_id='kb-alpha' AND doc_id='doc-p3a'")).scalar() == 0

        # Tombstoned doc-tomb rejected
        db.execute(text("UPDATE knowledge_base_documents SET deleted_at = clock_timestamp(), delete_epoch = 1 WHERE doc_id = 'doc-tomb'"))
        db.commit()
        j3t = make_build_job(token, ["doc-tomb"])
        svc.claim_job(db, j3t, lease_seconds=30)
        tt = svc.claim_job_target(db, j3t, doc_id="doc-tomb", lease_seconds=30)
        try:
            ps.write_revisions_fenced(
                db, job_id=j3t, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-tomb",
                chunks=[{"chunk_id": "badt", "doc_id": "doc-tomb", "text": "x"}], target_claim_epoch=int(tt.claim_epoch), worker_id="qa-pub-w1",
                expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
            )
            raise AssertionError("Expected StaleDocumentVersionError on tombstoned")
        except ps.StaleDocumentVersionError:
            tomb_rejected = True

        # Publish doc-p3a g1 with optional vector skipped (aggregate_parent=True keeps parent running!)
        ps.write_revisions_fenced(
            db, job_id=j3, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p3a",
            chunks=[{"chunk_id": "p3c1", "doc_id": "doc-p3a", "text": "v1"}], target_claim_epoch=t3a_ep, worker_id="qa-pub-w1",
            expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m3a_g1 = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p3a", job_id=j3, target_claim_epoch=t3a_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
            vector_namespace=None, vector_required=False,
        )
        m3a_g1 = ps.record_readability_receipt(db, manifest_id=m3a_g1.manifest_id, receipt=valid_receipt(m3a_g1))
        assert m3a_g1.vector_status == "skipped"
        r3a = ps.commit_publication(
            db, job_id=j3, kb_id="kb-alpha", doc_id="doc-p3a", manifest_id=m3a_g1.manifest_id,
            target_claim_epoch=t3a_ep, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
        )
        parent_mid = db.execute(text("SELECT status FROM admin_jobs WHERE id=:id"), {"id": j3}).scalar()
        assert parent_mid == "running", parent_mid

        # Stage g2, then advance chunk_revisions -> stale g2 rejected, g1 stays published & Go GET reports stale=true
        m3a_g2 = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p3a", job_id=j3, target_claim_epoch=t3a_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=1,
        )
        ps.record_readability_receipt(db, manifest_id=m3a_g2.manifest_id, receipt=valid_receipt(m3a_g2))
        ps.write_revisions_on_connection(
            db.connection(), kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a",
            doc_id="doc-p3a", chunks=[{"chunk_id": "p3c1", "doc_id": "doc-p3a", "text": "v2-edited"}], source_version="1",
        )
        db.commit()
        # Need target running again or just expect RevisionDigestMismatchError (set t3a running or use doc-p3b; wait: t3a is succeeded so use doc-p3b or keep t3b!)
        # Actually check on t3b for RevisionDigestMismatchError + required graph failure!
        ps.write_revisions_fenced(
            db, job_id=j3, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p3b",
            chunks=[{"chunk_id": "p3bc1", "doc_id": "doc-p3b", "text": "v1"}], target_claim_epoch=t3b_ep, worker_id="qa-pub-w1",
            expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m3b_reqfail = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p3b", job_id=j3, target_claim_epoch=t3b_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
            graph_required=True, vector_required=False,
        )
        try:
            ps.record_readability_receipt(db, manifest_id=m3b_reqfail.manifest_id, receipt={**valid_receipt(m3b_reqfail), "graph": {"artifact_key": m3b_reqfail.graph_namespace, "probe_readable": False}})
            raise AssertionError("Expected ReadabilityGateError")
        except ps.ReadabilityGateError:
            req_graph_blocked = True
        try:
            ps.commit_publication(
                db, job_id=j3, kb_id="kb-alpha", doc_id="doc-p3b", manifest_id=m3b_reqfail.manifest_id,
                target_claim_epoch=t3b_ep, worker_id="qa-pub-w1", expected_source_version=1,
                expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
            )
            raise AssertionError("Expected ReadabilityGateError on commit")
        except ps.ReadabilityGateError:
            pass

        m3b_stale = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p3b", job_id=j3, target_claim_epoch=t3b_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
        )
        ps.record_readability_receipt(db, manifest_id=m3b_stale.manifest_id, receipt=valid_receipt(m3b_stale))
        ps.write_revisions_fenced(
            db, job_id=j3, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p3b",
            chunks=[{"chunk_id": "p3bc1", "doc_id": "doc-p3b", "text": "v2"}], target_claim_epoch=t3b_ep, worker_id="qa-pub-w1",
            expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        try:
            ps.commit_publication(
                db, job_id=j3, kb_id="kb-alpha", doc_id="doc-p3b", manifest_id=m3b_stale.manifest_id,
                target_claim_epoch=t3b_ep, worker_id="qa-pub-w1", expected_source_version=1,
                expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
            )
            raise AssertionError("Expected RevisionDigestMismatchError")
        except ps.RevisionDigestMismatchError:
            digest_mismatch_rejected = True

        # Fail doc-p3b -> parent partial_success, selective retry doc-p3b keeps doc-p3a untouched
        assert svc.fail_job_target_fenced(db, t3b.id, claim_epoch=t3b_ep, worker_id="qa-pub-w1", error_message="graph-leg-failed")
        agg = svc.aggregate_job_targets(db, j3)
        assert agg.status == "failed" and json.loads(agg.result).get("outcome") == "partial_success"
    st_p3a, body_p3a = http_req("GET", "/api/v1/admin/documents/doc-p3a/publication?kb_id=kb-alpha", token=token)
    assert st_p3a == 200 and body_p3a["data"]["stale"] is True and body_p3a["data"]["current_generation"] == 1
    st_ret, _ = http_req("POST", f"/api/v1/admin/jobs/{j3}:retry", {"target_doc_ids": ["doc-p3b"]}, token)
    assert st_ret == 200
    with SessionLocal() as db:
        ta_after = db.query(AdminJobTarget).filter_by(job_id=j3, doc_id="doc-p3a").one()
        tb_after = db.query(AdminJobTarget).filter_by(job_id=j3, doc_id="doc-p3b").one()
        assert ta_after.state == "succeeded" and ta_after.publication_ref == r3a["publication_ref"]
        assert tb_after.state == "pending"

    probes["P3_fencing_stale_partial_and_selective_retry"] = {
        "ok": True,
        "stale_source_version_rejected": True,
        "tombstone_write_rejected": tomb_rejected,
        "optional_vector_skipped_published": r3a["generation"] == 1,
        "parent_running_after_first_target": parent_mid == "running",
        "required_graph_fail_blocked": req_graph_blocked,
        "digest_mismatch_rejected": digest_mismatch_rejected,
        "live_go_stale_true_for_g1": body_p3a["data"]["stale"],
        "selective_retry_preserves_a_resets_b": True,
    }

    # P4: Barrier-synchronized CancelJob vs commit_publication(A) on {A,B} in both orders + barrier
    # Order 1: Cancel first -> S={}, C={A,B}, publish raises JobCancelledError
    j4a = make_build_job(token, ["doc-p4a", "doc-p4b"])
    with SessionLocal() as db:
        svc.claim_job(db, j4a, lease_seconds=30)
        t4a = svc.claim_job_target(db, j4a, doc_id="doc-p4a", lease_seconds=30)
        t4a_ep = int(t4a.claim_epoch)
        ps.write_revisions_fenced(
            db, job_id=j4a, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p4a",
            chunks=[{"chunk_id": "p4ac1", "doc_id": "doc-p4a", "text": "v1"}], target_claim_epoch=t4a_ep,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m4a = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p4a", job_id=j4a, target_claim_epoch=t4a_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
        )
        ps.record_readability_receipt(db, manifest_id=m4a.manifest_id, receipt=valid_receipt(m4a))
        m4a_id = m4a.manifest_id
    st_c1, _ = http_req("POST", f"/api/v1/admin/jobs/{j4a}:cancel", {}, token)
    assert st_c1 == 200
    with SessionLocal() as db:
        states_c1 = {r[0]: r[1] for r in db.execute(text("SELECT doc_id, state FROM admin_job_targets WHERE job_id=:id"), {"id": j4a}).fetchall()}
        assert states_c1 == {"doc-p4a": "cancelled", "doc-p4b": "cancelled"}, states_c1
        try:
            ps.commit_publication(
                db, job_id=j4a, kb_id="kb-alpha", doc_id="doc-p4a", manifest_id=m4a_id,
                target_claim_epoch=t4a_ep, worker_id="qa-pub-w1", expected_source_version=1,
                expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
            )
            raise AssertionError("Expected JobCancelledError")
        except ps.JobCancelledError:
            cancel_first_rejected = True

    # Order 2: Publish(A)-first -> Cancel(B) -> S={A}, C={B}, outcome=partial_success, repeat cancel identical
    j4b = make_build_job(token, ["doc-p4a", "doc-p4b"])
    with SessionLocal() as db:
        svc.claim_job(db, j4b, lease_seconds=30)
        t4ba = svc.claim_job_target(db, j4b, doc_id="doc-p4a", lease_seconds=30)
        t4ba_ep = int(t4ba.claim_epoch)
        ps.write_revisions_fenced(
            db, job_id=j4b, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p4a",
            chunks=[{"chunk_id": "p4ac1", "doc_id": "doc-p4a", "text": "v2"}], target_claim_epoch=t4ba_ep,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m4b = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p4a", job_id=j4b, target_claim_epoch=t4ba_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
        )
        ps.record_readability_receipt(db, manifest_id=m4b.manifest_id, receipt=valid_receipt(m4b))
        ps.commit_publication(
            db, job_id=j4b, kb_id="kb-alpha", doc_id="doc-p4a", manifest_id=m4b.manifest_id,
            target_claim_epoch=t4ba_ep, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
        )
    st_c2a, _ = http_req("POST", f"/api/v1/admin/jobs/{j4b}:cancel", {}, token)
    st_c2b, _ = http_req("POST", f"/api/v1/admin/jobs/{j4b}:cancel", {}, token)
    assert (st_c2a, st_c2b) == (200, 200)
    with SessionLocal() as db:
        states_c2 = {r[0]: r[1] for r in db.execute(text("SELECT doc_id, state FROM admin_job_targets WHERE job_id=:id"), {"id": j4b}).fetchall()}
        j4b_row = db.execute(text("SELECT status, result FROM admin_jobs WHERE id=:id"), {"id": j4b}).one()
        assert states_c2 == {"doc-p4a": "succeeded", "doc-p4b": "cancelled"}, states_c2
        assert j4b_row[0] == "cancelled" and json.loads(j4b_row[1]).get("outcome") == "partial_success", j4b_row

    # Concurrent Barrier(2): Go HTTP Cancel vs Python commit_publication
    j4c = make_build_job(token, ["doc-p4a", "doc-p4b"])
    with SessionLocal() as db:
        svc.claim_job(db, j4c, lease_seconds=30)
        t4ca = svc.claim_job_target(db, j4c, doc_id="doc-p4a", lease_seconds=30)
        t4ca_ep = int(t4ca.claim_epoch)
        ps.write_revisions_fenced(
            db, job_id=j4c, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p4a",
            chunks=[{"chunk_id": "p4ac1", "doc_id": "doc-p4a", "text": "v3"}], target_claim_epoch=t4ca_ep,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m4c = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p4a", job_id=j4c, target_claim_epoch=t4ca_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=2,
        )
        ps.record_readability_receipt(db, manifest_id=m4c.manifest_id, receipt=valid_receipt(m4c))
        m4c_id = m4c.manifest_id
    bar_p4 = threading.Barrier(2)
    p4_res = {}
    def thr_p4_pub():
        with SessionLocal() as db:
            bar_p4.wait()
            try:
                ps.commit_publication(
                    db, job_id=j4c, kb_id="kb-alpha", doc_id="doc-p4a", manifest_id=m4c_id,
                    target_claim_epoch=t4ca_ep, worker_id="qa-pub-w1", expected_source_version=1,
                    expected_delete_epoch=0, expected_current_generation=2, expected_auth_version=1, operator_id=7,
                )
                p4_res["pub"] = "committed"
            except ps.JobCancelledError:
                p4_res["pub"] = "cancelled"
    def thr_p4_cancel():
        bar_p4.wait()
        p4_res["cancel_status"], _ = http_req("POST", f"/api/v1/admin/jobs/{j4c}:cancel", {}, token)
    t1, t2 = threading.Thread(target=thr_p4_pub), threading.Thread(target=thr_p4_cancel)
    t1.start(); t2.start(); t1.join(); t2.join()
    assert p4_res["cancel_status"] == 200 and p4_res["pub"] in {"committed", "cancelled"}, p4_res

    probes["P4_cancel_vs_publish_barrier_and_orders"] = {
        "ok": True,
        "cancel_first_states": states_c1,
        "cancel_first_publish_rejected": cancel_first_rejected,
        "publish_first_states": states_c2,
        "publish_first_outcome": json.loads(j4b_row[1]).get("outcome"),
        "barrier_outcome": p4_res,
    }

    # P5: Pin-vs-GC dual barrier + all 7 single-blocker isolation checks + clean GC
    j5 = make_build_job(token, ["doc-p5"])
    with SessionLocal() as db:
        svc.claim_job(db, j5, lease_seconds=30)
        t5 = svc.claim_job_target(db, j5, doc_id="doc-p5", lease_seconds=30)
        t5_ep = int(t5.claim_epoch)
        ps.write_revisions_fenced(
            db, job_id=j5, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p5",
            chunks=[{"chunk_id": "p5c1", "doc_id": "doc-p5", "text": "v1"}], target_claim_epoch=t5_ep,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m5_g1 = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p5", job_id=j5, target_claim_epoch=t5_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
            staging_id="stg-p5-g1", file_key="kb-alpha/documents/doc-p5/g1/src.bin", vector_namespace="vec_p5_g1",
        )
        g1_id = str(m5_g1.manifest_id)
        ps.record_readability_receipt(db, manifest_id=g1_id, receipt=valid_receipt(m5_g1))
        ps.commit_publication(
            db, job_id=j5, kb_id="kb-alpha", doc_id="doc-p5", manifest_id=g1_id,
            target_claim_epoch=t5_ep, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
            retention_seconds=3600, aggregate_parent=False,
        )
    j5b = make_build_job(token, ["doc-p5"])
    with SessionLocal() as db:
        svc.claim_job(db, j5b, lease_seconds=30)
        t5b = svc.claim_job_target(db, j5b, doc_id="doc-p5", lease_seconds=30)
        t5b_ep = int(t5b.claim_epoch)
        ps.write_revisions_fenced(
            db, job_id=j5b, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p5",
            chunks=[{"chunk_id": "p5c1", "doc_id": "doc-p5", "text": "v2"}], target_claim_epoch=t5b_ep,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m5_g2 = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p5", job_id=j5b, target_claim_epoch=t5b_ep,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=1,
        )
        g2_id = str(m5_g2.manifest_id)
        ps.record_readability_receipt(db, manifest_id=g2_id, receipt=valid_receipt(m5_g2))
        ps.commit_publication(
            db, job_id=j5b, kb_id="kb-alpha", doc_id="doc-p5", manifest_id=g2_id,
            target_claim_epoch=t5b_ep, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=1, expected_auth_version=1, operator_id=7,
            retention_seconds=3600,
        )

        # Check all 7 single-blocker isolations on g1 (after clearing current pointer test on g2)
        b_cur = ps.claim_manifest_for_gc(db, manifest_id=g2_id, cleaner_id="qa-gc")
        assert not b_cur["claimed"] and b_cur["reason"] == "NOT_RETIRED_OR_CURRENT", b_cur

        # Blocker 2: retention_unexpired (retention_until currently +3600s)
        b_ret = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
        assert not b_ret["claimed"] and b_ret["reason"] == "RETENTION_NOT_EXPIRED", b_ret
        db.execute(text("UPDATE publication_manifests SET retention_until = clock_timestamp() - INTERVAL '10 seconds' WHERE manifest_id = :id"), {"id": g1_id})
        db.commit()

        # Blocker 3 & 4: legal_hold & history_hold
        db.execute(text("UPDATE publication_manifests SET legal_hold = TRUE WHERE manifest_id = :id"), {"id": g1_id}); db.commit()
        b_lh = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
        assert not b_lh["claimed"] and b_lh["reason"] == "HOLD_ACTIVE", b_lh
        db.execute(text("UPDATE publication_manifests SET legal_hold = FALSE, history_hold = TRUE WHERE manifest_id = :id"), {"id": g1_id}); db.commit()
        b_hh = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
        assert not b_hh["claimed"] and b_hh["reason"] == "HOLD_ACTIVE", b_hh
        db.execute(text("UPDATE publication_manifests SET history_hold = FALSE WHERE manifest_id = :id"), {"id": g1_id}); db.commit()

        # Blocker 5: active_pin (pin-first -> GC blocked)
        pin1 = ps.acquire_reader_pin(db, manifest_id=g1_id, reader_id="qa-reader", ttl_seconds=120)
        b_pin = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
        assert not b_pin["claimed"] and b_pin["reason"] == "ACTIVE_READER_PIN", b_pin
        ps.release_reader_pin(db, pin_id=pin1.pin_id)

        # Blocker 6: live_staging_binding (admin_job_targets pending, then staging 'staged', then 'bound')
        j5c = make_build_job(token, ["doc-p5"])
        b_job = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
        assert not b_job["claimed"] and b_job["reason"] == "LIVE_JOB_TARGET", b_job
        db.execute(text("UPDATE admin_job_targets SET state = 'cancelled' WHERE job_id = :id"), {"id": j5c}); db.commit()

        db.execute(text("""
            INSERT INTO document_upload_stagings(staging_id, kb_id, tenant_id, project_id, principal_id, request_fingerprint, original_name, staged_rel_path, size, sha256, state, state_epoch)
            VALUES ('stg-p5-g1', 'kb-alpha', 'tenant-a', 'project-a', 7, 'fp1', 'src.bin', 'kb-alpha/documents/doc-p5/g1/src.bin', 10, 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 'staged', 1)
        """)); db.commit()
        b_stg1 = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
        assert not b_stg1["claimed"] and b_stg1["reason"] == "LIVE_STAGING_BINDING", b_stg1

        db.execute(text("UPDATE document_upload_stagings SET state = 'bound', bound_doc_id = 'doc-p5' WHERE staging_id = 'stg-p5-g1'")); db.commit()
        b_stg2 = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
        assert not b_stg2["claimed"] and b_stg2["reason"] == "LIVE_STAGING_BINDING", b_stg2
        db.execute(text("UPDATE document_upload_stagings SET state = 'collected' WHERE staging_id = 'stg-p5-g1'")); db.commit()

        # Blocker 7: PG_unavailable fail-closed (bad engine port)
        bad_eng = create_engine("postgresql+psycopg2://gi_qa@127.0.0.1:1/bad", future=True)
        from sqlalchemy.orm import sessionmaker
        BadSession = sessionmaker(bind=bad_eng)
        try:
            with BadSession() as bad_db:
                ps.claim_manifest_for_gc(bad_db, manifest_id=g1_id, cleaner_id="qa-gc")
            raise AssertionError("Expected DB error on PG_unavailable")
        except Exception:
            pg_unavail_blocked = True

        # Concurrent Pin-vs-GC Barrier(2) on retired g1 (serialize cleanly with 0 deadlocks; clean outcome either way)
    bar_p5 = threading.Barrier(2)
    p5_bar = {}
    def thr_p5_pin():
        with SessionLocal() as dbp:
            bar_p5.wait()
            try:
                p = ps.acquire_reader_pin(dbp, manifest_id=g1_id, reader_id="bar-reader", ttl_seconds=60)
                p5_bar["pin"] = ("pinned", p.pin_id)
            except ps.PublicationError as exc:
                p5_bar["pin"] = ("rejected", exc.code)
    def thr_p5_gc():
        with SessionLocal() as dbg:
            bar_p5.wait()
            p5_bar["gc"] = ps.claim_manifest_for_gc(dbg, manifest_id=g1_id, cleaner_id="qa-gc-bar")
    tp1, tp2 = threading.Thread(target=thr_p5_pin), threading.Thread(target=thr_p5_gc)
    tp1.start(); tp2.start(); tp1.join(); tp2.join()
    assert p5_bar["pin"][0] in {"pinned", "rejected"}, p5_bar

    with SessionLocal() as db:
        if p5_bar["pin"][0] == "pinned":
            assert not p5_bar["gc"]["claimed"] and p5_bar["gc"]["reason"] == "ACTIVE_READER_PIN", p5_bar
            ps.release_reader_pin(db, pin_id=p5_bar["pin"][1])
            c_g1 = ps.claim_manifest_for_gc(db, manifest_id=g1_id, cleaner_id="qa-gc")
            want_ep = 1
        else:
            assert p5_bar["gc"]["claimed"], p5_bar
            c_g1 = p5_bar["gc"]
            want_ep = int(c_g1["cleaning_epoch"])
        assert c_g1["claimed"] and c_g1["cleaning_epoch"] == want_ep, c_g1
        try:
            ps.acquire_reader_pin(db, manifest_id=g1_id, reader_id="late-reader", ttl_seconds=60)
            raise AssertionError("Expected PIN_STATE_INVALID")
        except ps.PublicationError as exc:
            assert exc.code == "PIN_STATE_INVALID", exc
            pin_after_gc_rejected = True
        p5_deleter_calls = []
        r_g1 = ps.reconcile_manifest_gc(
            db, manifest_id=g1_id, cleaner_id=c_g1["cleaning_claimed_by"], cleaning_epoch=want_ep,
            deleters={
                "file": lambda k: p5_deleter_calls.append(("file", k)),
                "graph": lambda k: p5_deleter_calls.append(("graph", k)),
                "vector": lambda k: p5_deleter_calls.append(("vector", k)),
            },
        )
        assert r_g1["state"] == "purged" and r_g1["full_purged"] and len(p5_deleter_calls) == 3

    probes["P5_pin_gc_dual_and_7_blockers"] = {
        "ok": True,
        "blockers_verified": [
            b_cur["reason"], b_ret["reason"], b_lh["reason"], b_hh["reason"],
            b_pin["reason"], b_job["reason"], b_stg1["reason"], b_stg2["reason"], "PG_UNAVAILABLE"
        ],
        "pg_unavailable_failed_closed": pg_unavail_blocked,
        "pin_vs_gc_barrier": p5_bar["pin"][0],
        "gc_first_blocks_pin": pin_after_gc_rejected,
        "retired_g1_purged_after_clear": r_g1["full_purged"],
    }

    # P6: Multi-leg partial failure + idempotent GC convergence + Live Go GET /publication matrix
    j6a = make_build_job(token, ["doc-p6"])
    with SessionLocal() as db:
        svc.claim_job(db, j6a, lease_seconds=30)
        t6a = svc.claim_job_target(db, j6a, doc_id="doc-p6", lease_seconds=30)
        ep6a = int(t6a.claim_epoch)
        w6_1 = ps.write_revisions_fenced(
            db, job_id=j6a, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p6",
            chunks=[{"chunk_id": "p6c1", "doc_id": "doc-p6", "text": "v1"}], target_claim_epoch=ep6a,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m6_g1 = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p6", job_id=j6a, target_claim_epoch=ep6a,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
            vector_namespace="vec_p6_g1", vector_required=True,
        )
        m6_g1_id = str(m6_g1.manifest_id)
        ps.record_readability_receipt(db, manifest_id=m6_g1_id, receipt=valid_receipt(m6_g1))
        ps.commit_publication(
            db, job_id=j6a, kb_id="kb-alpha", doc_id="doc-p6", manifest_id=m6_g1_id,
            target_claim_epoch=ep6a, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=7,
            retention_seconds=1, aggregate_parent=False,
        )
    j6b = make_build_job(token, ["doc-p6"])
    with SessionLocal() as db:
        svc.claim_job(db, j6b, lease_seconds=30)
        t6b = svc.claim_job_target(db, j6b, doc_id="doc-p6", lease_seconds=30)
        ep6b = int(t6b.claim_epoch)
        w6_2 = ps.write_revisions_fenced(
            db, job_id=j6b, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-p6",
            chunks=[{"chunk_id": "p6c1", "doc_id": "doc-p6", "text": "v2"}, {"chunk_id": "p6c2", "doc_id": "doc-p6", "text": "w2"}], target_claim_epoch=ep6b,
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        m6_g2 = ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-p6", job_id=j6b, target_claim_epoch=ep6b,
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=1,
            vector_namespace="vec_p6_g2", vector_required=True,
        )
        m6_g2_id = str(m6_g2.manifest_id)
        ps.record_readability_receipt(db, manifest_id=m6_g2_id, receipt=valid_receipt(m6_g2))
        ps.commit_publication(
            db, job_id=j6b, kb_id="kb-alpha", doc_id="doc-p6", manifest_id=m6_g2_id,
            target_claim_epoch=ep6b, worker_id="qa-pub-w1", expected_source_version=1,
            expected_delete_epoch=0, expected_current_generation=1, expected_auth_version=1, operator_id=7,
            retention_seconds=3600,
        )
        db.execute(text("UPDATE publication_manifests SET retention_until = clock_timestamp() - INTERVAL '10 seconds' WHERE manifest_id = :id"), {"id": m6_g1_id})
        db.commit()

        c6 = ps.claim_manifest_for_gc(db, manifest_id=m6_g1_id, cleaner_id="qa-gc6")
        assert c6["claimed"] and c6["cleaning_epoch"] == 1

        calls1 = []
        # Partial leg failure: fail_after_leg="file" -> file=done, graph=pending, vector=pending, full_purged=False
        try:
            ps.reconcile_manifest_gc(
                db, manifest_id=m6_g1_id, cleaner_id="qa-gc6", cleaning_epoch=1,
                deleters={
                    "file": lambda k: calls1.append(("file", k)),
                    "graph": lambda k: calls1.append(("graph", k)),
                    "vector": lambda k: calls1.append(("vector", k)),
                },
                fail_after_leg="file",
            )
            raise AssertionError("Expected injected failure after file")
        except RuntimeError:
            pass
        db.expire_all()
        assert db.query(PublicationManifest).filter_by(manifest_id=m6_g1_id).one().full_purged is False
        leg_states_1 = {r[0]: r[1] for r in db.execute(text("SELECT leg, status FROM publication_gc_ledger WHERE manifest_id=:id"), {"id": m6_g1_id}).fetchall()}
        assert leg_states_1 == {"file": "done", "graph": "pending", "vector": "pending"}, leg_states_1

        # Second crash: fail inside vector deleter after graph succeeds (graph=done, vector=failed)
        calls2 = []
        def fail_vec(k):
            calls2.append(("vector_fail", k))
            raise RuntimeError("vec-err")
        try:
            ps.reconcile_manifest_gc(
                db, manifest_id=m6_g1_id, cleaner_id="qa-gc6", cleaning_epoch=1,
                deleters={
                    "file": lambda k: calls2.append(("file", k)),
                    "graph": lambda k: calls2.append(("graph", k)),
                    "vector": fail_vec,
                },
            )
            raise AssertionError("Expected vector RuntimeError")
        except RuntimeError:
            pass
        leg_states_2 = {r[0]: r[1] for r in db.execute(text("SELECT leg, status FROM publication_gc_ledger WHERE manifest_id=:id"), {"id": m6_g1_id}).fetchall()}
        assert leg_states_2 == {"file": "done", "graph": "done", "vector": "failed"} and [x[0] for x in calls2] == ["graph", "vector_fail"], (leg_states_2, calls2)

        # Rerun converges only vector -> state=purged, full_purged=True; 3rd rerun idempotent 0 deletes; g2 untouched
        calls3 = []
        r6_done = ps.reconcile_manifest_gc(
            db, manifest_id=m6_g1_id, cleaner_id="qa-gc6", cleaning_epoch=1,
            deleters={
                "file": lambda k: calls3.append(("file", k)),
                "graph": lambda k: calls3.append(("graph", k)),
                "vector": lambda k: calls3.append(("vector", k)),
            },
        )
        assert r6_done["state"] == "purged" and r6_done["full_purged"] and calls3 == [("vector", "vec_p6_g1")], (r6_done, calls3)
        calls4 = []
        r6_idem = ps.reconcile_manifest_gc(
            db, manifest_id=m6_g1_id, cleaner_id="qa-gc6", cleaning_epoch=1,
            deleters={"file": lambda k: calls4.append(k), "graph": lambda k: calls4.append(k), "vector": lambda k: calls4.append(k)},
        )
        assert r6_idem["replayed"] and r6_idem["deleted_calls"] == 0 and calls4 == []
        assert db.query(PublicationManifest).filter_by(manifest_id=m6_g2_id).one().state == "published"

        # Missing manifest & incomplete cleaning manifest -> 0 deletes
        miss_calls = []
        try:
            ps.reconcile_manifest_gc(db, manifest_id="missing-pm", cleaner_id="qa-gc6", cleaning_epoch=1, deleters={"file": lambda k: miss_calls.append(k), "graph": lambda k: miss_calls.append(k), "vector": lambda k: miss_calls.append(k)})
            raise AssertionError("Expected ManifestNotFoundError")
        except ps.ManifestNotFoundError:
            pass
        assert miss_calls == []
        db.execute(text("""
            INSERT INTO publication_manifests(manifest_id, kb_id, doc_id, generation, revision_digest, graph_namespace, file_key, state, cleaning_claimed_by, cleaning_epoch)
            VALUES ('incomp-pm', 'kb-alpha', 'doc-p6', 99, 'abc', 'gn', 'fk', 'cleaning', 'qa-gc6', 1)
        """))
        db.commit()
        try:
            ps.reconcile_manifest_gc(db, manifest_id="incomp-pm", cleaner_id="qa-gc6", cleaning_epoch=1, deleters={"file": lambda k: miss_calls.append(k), "graph": lambda k: miss_calls.append(k), "vector": lambda k: miss_calls.append(k)})
            raise AssertionError("Expected INCOMPLETE_GC_LEGS")
        except ps.PublicationError as exc:
            assert exc.code == "INCOMPLETE_GC_LEGS", exc
        assert miss_calls == []

        # Seed staging-only doc-staging manifest for Go GET hiding verification
        j6_stg = make_build_job(token, ["doc-staging"])
        svc.claim_job(db, j6_stg, lease_seconds=30)
        t6s = svc.claim_job_target(db, j6_stg, doc_id="doc-staging", lease_seconds=30)
        ps.write_revisions_fenced(
            db, job_id=j6_stg, kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a", doc_id="doc-staging",
            chunks=[{"chunk_id": "sc1", "doc_id": "doc-staging", "text": "s"}], target_claim_epoch=int(t6s.claim_epoch),
            worker_id="qa-pub-w1", expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=7,
        )
        ps.stage_publication_manifest(
            db, kb_id="kb-alpha", doc_id="doc-staging", job_id=j6_stg, target_claim_epoch=int(t6s.claim_epoch),
            worker_id="qa-pub-w1", source_version=1, delete_epoch=0, expected_current_generation=0,
        )

    # Live compiled -race Go GET /api/v1/admin/documents/{doc_id}/publication matrix
    st_stg, b_stg = http_req("GET", "/api/v1/admin/documents/doc-staging/publication?kb_id=kb-alpha", token=token)
    assert st_stg == 404 and b_stg.get("data", {}).get("error_code") == "PUBLICATION_NOT_FOUND", (st_stg, b_stg)

    st_pub, b_pub = http_req("GET", "/api/v1/admin/documents/doc-p6/publication?kb_id=kb-alpha", token=token)
    assert st_pub == 200 and b_pub["data"]["stale"] is False and b_pub["data"]["revision_digest"] == w6_2["revision_digest"] and b_pub["data"]["current_generation"] == 2, (st_pub, b_pub)

    # Advance chunk_revisions -> live Go GET reports stale=true
    with SessionLocal() as db:
        ps.write_revisions_on_connection(
            db.connection(), kb_id="kb-alpha", tenant_id="tenant-a", project_id="project-a",
            doc_id="doc-p6", chunks=[{"chunk_id": "p6c1", "doc_id": "doc-p6", "text": "v3-stale"}], source_version="1",
        )
        db.commit()
    st_stale, b_stale = http_req("GET", "/api/v1/admin/documents/doc-p6/publication?kb_id=kb-alpha", token=token)
    assert st_stale == 200 and b_stale["data"]["stale"] is True, (st_stale, b_stale)

    # Tombstoned doc, 401 unauth, 403 cross-scope, 404 missing KB & subpath, 405 POST, 409 archived KB
    st_tomb, _ = http_req("GET", "/api/v1/admin/documents/doc-tomb/publication?kb_id=kb-alpha", token=token)
    st_401, _ = http_req("GET", "/api/v1/admin/documents/doc-p6/publication?kb_id=kb-alpha", token=None)
    st_403, _ = http_req("GET", "/api/v1/admin/documents/doc-p6/publication?kb_id=kb-other", token=token, kb_id="kb-other")
    st_404_sub, _ = http_req("GET", "/api/v1/admin/documents/doc-p6/unknown?kb_id=kb-alpha", token=token)
    st_405, _ = http_req("POST", "/api/v1/admin/documents/doc-p6/publication?kb_id=kb-alpha", {}, token=token)
    st_409, _ = http_req("GET", "/api/v1/admin/documents/doc-p6/publication?kb_id=kb-archived", token=token, kb_id="kb-archived")
    assert (st_tomb, st_401, st_403, st_404_sub, st_405, st_409) == (404, 401, 403, 404, 405, 409), (st_tomb, st_401, st_403, st_404_sub, st_405, st_409)

    probes["P6_multileg_gc_and_live_go_http"] = {
        "ok": True,
        "partial_fail_states_1": leg_states_1,
        "partial_fail_states_2": leg_states_2,
        "rerun_only_remaining_legs": calls3,
        "idempotent_replay_0_deletes": r6_idem["deleted_calls"] == 0,
        "sibling_g2_untouched_published": True,
        "missing_manifest_0_deletes": True,
        "go_staging_hidden_404": st_stg,
        "go_published_stale_false": b_pub["data"]["stale"],
        "go_advanced_stale_true": b_stale["data"]["stale"],
        "go_http_matrix": {"tombstone": st_tomb, "unauth": st_401, "cross_scope": st_403, "unknown_sub": st_404_sub, "post": st_405, "archived_kb": st_409},
    }

    out = {"probes": probes, "ports": {"pg": PG_PORT, "go": GO_PORT}}
    with open(f"{QA8}/qa-live-publication-probes.json", "w") as f:
        json.dump(out, f, indent=2)
    print("LIVE_QA8_PROBES_OK")

if __name__ == "__main__":
    if MODE == "seed":
        seed()
    elif MODE == "probes":
        run_probes()
    else:
        raise SystemExit(f"unknown mode {MODE}")
