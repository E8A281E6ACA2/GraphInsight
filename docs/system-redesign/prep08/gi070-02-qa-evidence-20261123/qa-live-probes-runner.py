import argparse, base64, hashlib, hmac, http.client, json, os, time
from datetime import datetime, timedelta, timezone
import psycopg2
from sqlalchemy import text
from admin.database import SessionLocal
from admin.models import AdminJob, AdminJobTarget, AdminQATrace, AdminUser, DocQAGeneration, KnowledgeBaseDocument
from admin.services.audit_ledger_service import consume_audit_event_once, record_audit_event_tx
from services.generation_service import cancel_generation, create_or_get_generation, terminate_revoked_generation
from services.publication_service import commit_publication, record_readability_receipt, stage_publication_manifest, write_revisions_fenced
from services.qa_trace_runtime import get_diagnostic_trace_metrics, record_qa_trace, reset_diagnostic_trace_metrics_for_test

GW_PORT = int(os.environ["QA_GW_PORT"])
PG_DSN = os.environ.get("QA_PG_DSN", "")
SECRET = os.environ["QA_JWT_SECRET"]
QA11 = os.environ["QA11"]
SPILL_PATH = os.environ["QA_SPILL_PATH"]
TOK_CANARY = os.environ["QA_TOKEN_CANARY"]
PRM_CANARY = os.environ["QA_PROMPT_CANARY"]


def b64u(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


def make_jwt(sub: str, uid: int, av: int, secret: str = SECRET, exp_offset: int = 3600) -> str:
    now = int(time.time())
    hdr = b64u(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
    pl = b64u(json.dumps({"sub": sub, "uid": uid, "av": av, "iat": now, "exp": now + exp_offset}, separators=(",", ":")).encode())
    msg = f"{hdr}.{pl}".encode()
    sig = b64u(hmac.new(secret.encode(), msg, hashlib.sha256).digest())
    return f"{hdr}.{pl}.{sig}"


def err_code(bd):
    d = bd.get("data")
    return d.get("error_code") if isinstance(d, dict) and "error_code" in d else bd.get("error_code")


def req_json(method, path, token=None, body=None, headers=None, raw_auth=None):
    conn = http.client.HTTPConnection("127.0.0.1", GW_PORT, timeout=10)
    hdrs = {"Content-Type": "application/json", "Connection": "close"}
    if raw_auth is not None:
        hdrs["Authorization"] = raw_auth
    elif token is not None:
        hdrs["Authorization"] = f"Bearer {token}"
    if headers:
        hdrs.update(headers)
    payload = json.dumps(body).encode() if body is not None else None
    conn.request(method, path, body=payload, headers=hdrs)
    resp = conn.getresponse()
    raw = resp.read().decode("utf-8", errors="replace")
    rh = {k.lower(): v for k, v in resp.getheaders()}
    conn.close()
    try:
        parsed = json.loads(raw)
    except Exception:
        parsed = {"raw": raw}
    return resp.status, rh, parsed


def db_exec(sql, params=None, fetch=False):
    with psycopg2.connect(PG_DSN) as c:
        with c.cursor() as cur:
            cur.execute(sql, params or ())
            res = cur.fetchall() if fetch else None
        c.commit()
    return res


def run_phase1():
    # PG unreachable: HTTP must still fail closed AND write redacted records to SPILL_PATH
    st1, _, bd1 = req_json("GET", "/api/v1/admin/audit/events/status")
    st2, _, bd2 = req_json("GET", "/api/v1/admin/audit/events", raw_auth=f"Bearer {TOK_CANARY}")
    st3, _, bd3 = req_json("POST", "/api/v1/docqa/generations", raw_auth=f"Bearer {TOK_CANARY}", body={"kb_id": "kb-a1", "question": PRM_CANARY})
    assert st1 == 401 and err_code(bd1) == "UNAUTHORIZED", (st1, bd1)
    assert st2 == 401 and err_code(bd2) == "INVALID_TOKEN", (st2, bd2)
    assert st3 == 401 and err_code(bd3) == "INVALID_TOKEN", (st3, bd3)

    assert os.path.exists(SPILL_PATH), "spill file missing after PG-down rejections"
    raw_spill = open(SPILL_PATH, "r", encoding="utf-8").read()
    lines = [ln for ln in raw_spill.splitlines() if ln.strip()]
    assert len(lines) >= 3, f"expected >=3 spill lines, got {len(lines)}"
    assert TOK_CANARY not in raw_spill and PRM_CANARY not in raw_spill

    # Append 105 valid spill records (multi-batch > 100!) + 1 crash-torn trailing fragment without newline
    with open(SPILL_PATH, "a", encoding="utf-8") as f:
        now_iso = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        for idx in range(105):
            rec = {
                "schema_version": 1,
                "event_id": f"rej-qa11-batch-{idx:03d}",
                "trace_id": f"trace-qa11-batch-{idx:03d}",
                "scope_type": "kb" if idx % 2 == 0 else "global",
                "tenant_id": "t-1" if idx % 2 == 0 else None,
                "project_id": "p-1" if idx % 2 == 0 else None,
                "kb_id": "kb-a1" if idx % 2 == 0 else None,
                "action": "authz_rejected",
                "resource": "http_route",
                "outcome": "rejected",
                "error_code": "PERMISSION_DENIED",
                "source_plane": "go_control",
                "details": {"batch_idx": idx},
                "occurred_at": now_iso,
            }
            f.write(json.dumps(rec, separators=(",", ":")) + "\n")
        f.write('{"event_id":"rej-qa11-torn-tail","action":"broken')
        f.flush()
        os.fsync(f.fileno())

    out = {"phase1_statuses": [st1, st2, st3], "phase1_spill_lines_before_append": len(lines), "phase1_total_valid_prepped": len(lines) + 105, "torn_tail_appended": True}
    with open(f"{QA11}/phase1-summary.json", "w") as f:
        json.dump(out, f, indent=2)
    print("PHASE1_OK")


def run_phase1b():
    # Dual fault: PG unreachable AND unwritable spill path -> HTTP MUST STILL DENY (never 200), emit AUDIT_DURABILITY_GAP
    st1, _, bd1 = req_json("GET", "/api/v1/admin/audit/events/status")
    st2, _, bd2 = req_json("POST", "/api/v1/docqa/generations", raw_auth=f"Bearer {TOK_CANARY}", body={"kb_id": "kb-a1", "question": PRM_CANARY})
    assert st1 == 401 and err_code(bd1) == "UNAUTHORIZED"
    assert st2 == 401 and err_code(bd2) == "INVALID_TOKEN"
    print("PHASE1B_OK")


def run_phase2():
    report = {}
    tok_super = make_jwt("qa_super@example.invalid", 101, 1)
    tok_tenant1 = make_jwt("qa_tenant1@example.invalid", 102, 1)
    tok_proj1 = make_jwt("qa_proj1@example.invalid", 103, 1)
    tok_kb1 = make_jwt("qa_kb1@example.invalid", 104, 1)
    tok_nologs = make_jwt("qa_nologs@example.invalid", 105, 1)
    tok_forged = make_jwt("qa_super@example.invalid", 101, 1, secret="wrong-secret")
    tok_expired = make_jwt("qa_super@example.invalid", 101, 1, exp_offset=-120)

    # 1. Verify startup auto-replay & torn-tail quarantine
    p1 = json.load(open(f"{QA11}/phase1-summary.json"))
    expected_replayed = p1["phase1_total_valid_prepped"]
    assert os.path.exists(SPILL_PATH) and os.path.getsize(SPILL_PATH) == 0, f"spill file not compacted: {os.path.getsize(SPILL_PATH)}"
    qpath = SPILL_PATH + ".quarantine"
    assert os.path.exists(qpath) and "rej-qa11-torn-tail" in open(qpath, "r", encoding="utf-8").read()

    replayed_rows = db_exec("SELECT count(*) FROM public.audit_event_ledger WHERE delivery_mode = 'spill_replay'", fetch=True)[0][0]
    assert replayed_rows == expected_replayed, (replayed_rows, expected_replayed)

    st_stat, hdr_stat, bd_stat = req_json("GET", "/api/v1/admin/audit/events/status", token=tok_super)
    assert st_stat == 200 and hdr_stat.get("x-graphinsight-route-owner") == "go-native"
    snap = bd_stat["data"]
    assert snap["spill_replayed_count"] == expected_replayed and snap["quarantined_spill_lines_count"] == 1 and snap["spill_pending_lines"] == 0, snap

    # Verify idempotent replay endpoint + duplicate rejection
    st_rep1, _, bd_rep1 = req_json("POST", "/api/v1/admin/audit/events/replay", token=tok_super)
    assert st_rep1 == 200 and bd_rep1["data"]["replayed_count"] == 0 and bd_rep1["data"]["remaining_lines"] == 0

    # Place 1 already-persisted event + 1 fresh event + 1 torn tail into SPILL_PATH and POST /replay
    with open(SPILL_PATH, "w", encoding="utf-8") as f:
        now_iso = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        for eid in ("rej-qa11-batch-000", "rej-qa11-replay-fresh-01"):
            f.write(json.dumps({
                "schema_version": 1, "event_id": eid, "trace_id": "tr-rep-01",
                "scope_type": "global", "action": "authz_rejected", "resource": "http_route",
                "outcome": "rejected", "error_code": "UNAUTHORIZED", "source_plane": "go_control",
                "details": {"token": TOK_CANARY}, "occurred_at": now_iso,
            }, separators=(",", ":")) + "\n")
        f.write('{"event_id":"rej-qa11-torn-2"')
    st_rep2, _, bd_rep2 = req_json("POST", "/api/v1/admin/audit/events/replay", token=tok_super)
    assert st_rep2 == 200 and bd_rep2["data"]["replayed_count"] == 1 and bd_rep2["data"]["duplicate_skipped"] == 1 and bd_rep2["data"]["torn_skipped"] == 1 and bd_rep2["data"]["remaining_lines"] == 0, bd_rep2
    assert os.path.getsize(SPILL_PATH) == 0

    # Verify post-quarantine O_APPEND writes cleanly and parses on replay
    with open(SPILL_PATH, "a", encoding="utf-8") as f:
        f.write(json.dumps({
            "schema_version": 1, "event_id": "rej-qa11-post-quarantine-append", "trace_id": "tr-post-q",
            "scope_type": "global", "action": "authz_rejected", "resource": "http_route",
            "outcome": "rejected", "error_code": "UNAUTHORIZED", "source_plane": "go_control",
            "details": {}, "occurred_at": now_iso,
        }, separators=(",", ":")) + "\n")
    st_rep3, _, bd_rep3 = req_json("POST", "/api/v1/admin/audit/events/replay", token=tok_super)
    assert st_rep3 == 200 and bd_rep3["data"]["replayed_count"] == 1 and bd_rep3["data"]["torn_skipped"] == 0, bd_rep3

    report["ov11_03_spill_quarantine_replay"] = {
        "startup_replayed": int(replayed_rows),
        "startup_quarantined": snap["quarantined_spill_lines_count"],
        "manual_replay_dedup": bd_rep2["data"],
        "post_quarantine_append_replay": bd_rep3["data"],
    }

    # 2. BLOCKER-11A-V2-01 Authz & Scope Partitioning Matrix on /api/v1/admin/audit/events*
    # Seed distinct scope rows in audit_event_ledger
    seed_rows = [
        ("ev-scope-global", "tr-s-g", "global", None, None, None),
        ("ev-scope-t1", "tr-s-t1", "tenant", "t-1", None, None),
        ("ev-scope-t2", "tr-s-t2", "tenant", "t-2", None, None),
        ("ev-scope-p1", "tr-s-p1", "project", "t-1", "p-1", None),
        ("ev-scope-p2", "tr-s-p2", "project", "t-1", "p-2", None),
        ("ev-scope-kb-a1", "tr-s-ka1", "kb", "t-1", "p-1", "kb-a1"),
        ("ev-scope-kb-a2", "tr-s-ka2", "kb", "t-1", "p-2", "kb-a2"),
        ("ev-scope-kb-b1", "tr-s-kb1", "kb", "t-2", "p-3", "kb-b1"),
    ]
    for eid, tr, stype, tid, pid, kid in seed_rows:
        db_exec(
            "INSERT INTO public.audit_event_ledger(event_id, trace_id, scope_type, tenant_id, project_id, kb_id, action, resource, outcome, source_plane, delivery_mode, details_json) "
            "VALUES (%s, %s, %s, %s, %s, %s, 'scope_probe', 'scope_res', 'success', 'go_control', 'same_tx', '{}') ON CONFLICT (event_id) DO NOTHING",
            (eid, tr, stype, tid, pid, kid),
        )

    # /status & /replay authz matrix
    assert req_json("GET", "/api/v1/admin/audit/events/status", token=tok_super)[0] == 200
    assert req_json("POST", "/api/v1/admin/audit/events/replay", token=tok_super)[0] == 200
    st_s_scope, _, bd_s_scope = req_json("GET", "/api/v1/admin/audit/events/status?kb_id=kb-a1", token=tok_super)
    st_r_scope, _, bd_r_scope = req_json("POST", "/api/v1/admin/audit/events/replay", token=tok_super, headers={"X-Tenant-ID": "t-1"})
    st_s_proj, _, bd_s_proj = req_json("GET", "/api/v1/admin/audit/events/status", token=tok_proj1)
    st_r_proj, _, bd_r_proj = req_json("POST", "/api/v1/admin/audit/events/replay", token=tok_proj1)
    st_s_kb, _, _ = req_json("GET", "/api/v1/admin/audit/events/status", token=tok_kb1)
    st_s_nolog, _, _ = req_json("GET", "/api/v1/admin/audit/events/status", token=tok_nologs)
    st_s_forged, _, bd_s_forged = req_json("GET", "/api/v1/admin/audit/events/status", token=tok_forged)
    st_s_exp, _, bd_s_exp = req_json("GET", "/api/v1/admin/audit/events/status", token=tok_expired)
    assert st_s_scope == 400 and err_code(bd_s_scope) == "SCOPE_INVALID"
    assert st_r_scope == 400 and err_code(bd_r_scope) == "SCOPE_INVALID"
    assert st_s_proj == 403 and err_code(bd_s_proj) == "PERMISSION_DENIED"
    assert st_r_proj == 403 and err_code(bd_r_proj) == "PERMISSION_DENIED"
    assert st_s_kb == 403 and st_s_nolog == 403
    assert st_s_forged == 401 and err_code(bd_s_forged) == "INVALID_TOKEN"
    assert st_s_exp == 401 and err_code(bd_s_exp) == "TOKEN_EXPIRED"

    # Case A: header-only X-KB-ID coalescing + mismatches
    st_hdr_kb, _, bd_hdr_kb = req_json("GET", "/api/v1/admin/audit/events?action=scope_probe", token=tok_kb1, headers={"X-KB-ID": "kb-a1"})
    kb_a1_ids = [it["event_id"] for it in bd_hdr_kb["data"]["items"]]
    assert st_hdr_kb == 200 and kb_a1_ids == ["ev-scope-kb-a1"], (st_hdr_kb, kb_a1_ids)
    st_kb_mis, _, bd_kb_mis = req_json("GET", "/api/v1/admin/audit/events?kb_id=kb-a2", token=tok_super, headers={"X-KB-ID": "kb-a1"})
    st_kb_tmis, _, bd_kb_tmis = req_json("GET", "/api/v1/admin/audit/events?tenant_id=t-2", token=tok_super, headers={"X-KB-ID": "kb-a1"})
    st_kb_404, _, bd_kb_404 = req_json("GET", "/api/v1/admin/audit/events?kb_id=kb-nonexistent", token=tok_super)
    st_kb_403, _, _ = req_json("GET", "/api/v1/admin/audit/events?kb_id=kb-a2", token=tok_kb1)
    assert st_kb_mis == 400 and err_code(bd_kb_mis) == "KB_CROSS_SCOPE"
    assert st_kb_tmis == 400 and err_code(bd_kb_tmis) == "KB_CROSS_SCOPE"
    assert st_kb_404 == 404 and err_code(bd_kb_404) == "KB_NOT_FOUND"
    assert st_kb_403 == 403

    # Case B: scope_type partitioning & explicit filter rejection
    st_kb_all, _, bd_kb_all = req_json("GET", "/api/v1/admin/audit/events?action=scope_probe", token=tok_kb1)
    assert st_kb_all == 200 and [it["event_id"] for it in bd_kb_all["data"]["items"]] == ["ev-scope-kb-a1"]
    st_kb_tfilt, _, _ = req_json("GET", "/api/v1/admin/audit/events?tenant_id=t-1", token=tok_kb1)
    st_kb_pfilt, _, _ = req_json("GET", "/api/v1/admin/audit/events?project_id=p-1", token=tok_kb1)
    assert st_kb_tfilt == 403 and st_kb_pfilt == 403

    st_proj_all, _, bd_proj_all = req_json("GET", "/api/v1/admin/audit/events?action=scope_probe", token=tok_proj1)
    proj_eids = sorted([it["event_id"] for it in bd_proj_all["data"]["items"]])
    assert st_proj_all == 200 and proj_eids == ["ev-scope-kb-a1", "ev-scope-p1"], proj_eids
    st_proj_tfilt, _, _ = req_json("GET", "/api/v1/admin/audit/events?tenant_id=t-1", token=tok_proj1)
    assert st_proj_tfilt == 403

    st_ten_all, _, bd_ten_all = req_json("GET", "/api/v1/admin/audit/events?action=scope_probe", token=tok_tenant1)
    ten_eids = sorted([it["event_id"] for it in bd_ten_all["data"]["items"]])
    assert st_ten_all == 200 and ten_eids == ["ev-scope-kb-a1", "ev-scope-kb-a2", "ev-scope-p1", "ev-scope-p2", "ev-scope-t1"], ten_eids

    # Revoked super_admin & kb_admin -> 401 TOKEN_REVOKED
    db_exec("UPDATE public.admin_users SET auth_version = 2 WHERE id IN (101, 104)")
    st_sup_rev, _, bd_sup_rev = req_json("GET", "/api/v1/admin/audit/events/status", token=tok_super)
    st_kb_rev, _, bd_kb_rev = req_json("GET", "/api/v1/admin/audit/events?kb_id=kb-a1", token=tok_kb1)
    assert st_sup_rev == 401 and err_code(bd_sup_rev) == "TOKEN_REVOKED"
    assert st_kb_rev == 401 and err_code(bd_kb_rev) == "TOKEN_REVOKED"
    db_exec("UPDATE public.admin_users SET auth_version = 1 WHERE id IN (101, 104)")

    report["ov11_05_audit_endpoints_matrix"] = {
        "status_scope_400": st_s_scope, "replay_scope_400": st_r_scope,
        "proj_admin_global_status_403": st_s_proj, "proj_admin_global_replay_403": st_r_proj,
        "header_only_x_kb_id_items": kb_a1_ids,
        "kb_only_explicit_tenant_403": st_kb_tfilt, "proj_only_explicit_tenant_403": st_proj_tfilt,
        "proj_unfiltered_items": proj_eids, "tenant_unfiltered_items": ten_eids,
        "revoked_super_401": err_code(bd_sup_rev), "revoked_kb_401": err_code(bd_kb_rev),
    }

    # 3. Live HTTP Business Same-TX Audit + Trace Continuity + Canary Redaction
    st_cas, _, bd_cas = req_json("POST", "/api/v1/admin/config", token=tok_super, headers={"X-Trace-Id": "tr-qa11-cas"}, body={"category": "retrieval", "key": "mode", "value": "hybrid"})
    assert st_cas == 409 and err_code(bd_cas) == "CONFIG_CAS_REQUIRED"
    st_cfg, hdr_cfg, _ = req_json("POST", "/api/v1/admin/config", token=tok_super, headers={"X-Trace-Id": "tr-qa11-cfg"}, body={"category": "qa_stage11", "key": "api_secret_token", "value": TOK_CANARY, "is_sensitive": True})
    assert st_cfg in (200, 201) and hdr_cfg.get("x-trace-id") == "tr-qa11-cfg"
    st_gen, hdr_gen, _ = req_json("POST", "/api/v1/docqa/generations", token=tok_kb1, headers={"X-Trace-Id": "tr-qa11-gen"}, body={"kb_id": "kb-a1", "question": f"Summarize {PRM_CANARY} using {TOK_CANARY}"})
    assert st_gen in (200, 201) and hdr_gen.get("x-trace-id") == "tr-qa11-gen"

    cfg_rows = db_exec("SELECT action, outcome, delivery_mode FROM public.audit_event_ledger WHERE trace_id = 'tr-qa11-cfg'", fetch=True)
    gen_rows = db_exec("SELECT action, outcome, delivery_mode, scope_type, kb_id FROM public.audit_event_ledger WHERE trace_id = 'tr-qa11-gen'", fetch=True)
    assert len(cfg_rows) >= 1 and cfg_rows[0][2] == "same_tx"
    assert len(gen_rows) >= 1 and gen_rows[0][2] == "same_tx" and gen_rows[0][3] == "kb" and gen_rows[0][4] == "kb-a1"

    # 3b. Go HTTP POST /api/v1/admin/config fails closed on PG audit trigger -> 0 config rows committed!
    db_exec('''
        CREATE OR REPLACE FUNCTION qa11_fail_cfg_audit() RETURNS TRIGGER AS $fn$
        BEGIN
          IF NEW.action = 'config_created' AND NEW.resource_id = 'qa_stage11/must_rollback_key' THEN
            RAISE EXCEPTION 'injected_go_cfg_audit_fault';
          END IF;
          RETURN NEW;
        END;
        $fn$ LANGUAGE plpgsql;
        CREATE TRIGGER trg_qa11_fail_cfg_audit BEFORE INSERT ON public.audit_event_ledger
        FOR EACH ROW EXECUTE FUNCTION qa11_fail_cfg_audit();
    ''')
    try:
        st_cfg_rb, _, _ = req_json("POST", "/api/v1/admin/config", token=tok_super, headers={"X-Trace-Id": "tr-qa11-cfg-rb"}, body={"category": "qa_stage11", "key": "must_rollback_key", "value": "val"})
        assert st_cfg_rb >= 500, st_cfg_rb
        cfg_leaked = db_exec("SELECT count(*) FROM public.admin_configs WHERE category='qa_stage11' AND key='must_rollback_key'", fetch=True)[0][0]
        assert cfg_leaked == 0, f"admin_configs leaked on audit fault: {cfg_leaked}"
    finally:
        db_exec("DROP TRIGGER IF EXISTS trg_qa11_fail_cfg_audit ON public.audit_event_ledger; DROP FUNCTION IF EXISTS qa11_fail_cfg_audit();")
    report["ov11_02_go_http_config_audit_fault_rollback"] = {"http_status": st_cfg_rb, "leaked_config_rows": int(cfg_leaked)}

    # 4. Python PG16 Same-TX Fail-Closed Rollback, Idempotency & QA Trace Drop Accounting
    class _InjectedAuditFault(RuntimeError):
        pass

    def _boom_hook():
        raise _InjectedAuditFault("injected_pg_audit_insert_fault")

    # (a) record_audit_event_tx dedup & consume_audit_event_once single-effect on PG16
    effect_counter = {"n": 0}
    with SessionLocal() as db:
        ins1 = record_audit_event_tx(db, event_id="py-pg-dedup-01", action="py_probe", resource="doc", outcome="success", trace_id="tr-py-01", details={"secret": TOK_CANARY, "prompt": PRM_CANARY})
        ins2 = record_audit_event_tx(db, event_id="py-pg-dedup-01", action="py_probe", resource="doc", outcome="success", trace_id="tr-py-01")
        db.commit()
        assert ins1 is True and ins2 is False

        def _apply(_db):
            effect_counter["n"] += 1
            return "h1"

        c1 = consume_audit_event_once(db, consumer_id="cons-qa11", event_id="py-pg-dedup-01", apply_fn=_apply)
        c2 = consume_audit_event_once(db, consumer_id="cons-qa11", event_id="py-pg-dedup-01", apply_fn=_apply)
        assert c1 is True and c2 is False and effect_counter["n"] == 1

    # (b) Python commit_publication fails closed on PG audit insert error -> 0 partial commits!
    t_now = datetime.now(timezone.utc)
    with SessionLocal() as db:
        db.add(KnowledgeBaseDocument(doc_id="qa11-doc-pub", kb_id="kb-a1", tenant_id="t-1", project_id="p-1", name="pub.txt", relative_path="pub.txt", sha256="b"*64, version=1, delete_epoch=0, status="uploaded"))
        db.add(AdminJob(id=301, job_type="build_graph", status="running", kb_id="kb-a1", tenant_id="t-1", project_id="p-1", requested_by=101, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False))
        db.add(AdminJobTarget(job_id=301, kb_id="kb-a1", doc_id="qa11-doc-pub", state="running", claim_epoch=1, attempt=1, claimed_by="w-11", claim_expires_at=t_now + timedelta(minutes=20), source_version=1, delete_epoch=0))
        db.commit()
        rev = write_revisions_fenced(
            db, kb_id="kb-a1", tenant_id="t-1", project_id="p-1", doc_id="qa11-doc-pub", job_id=301, target_claim_epoch=1, worker_id="w-11",
            expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=101,
            chunks=[{"chunk_id": "c11", "doc_id": "qa11-doc-pub", "text": "hello"}],
        )
        m1 = stage_publication_manifest(
            db, kb_id="kb-a1", doc_id="qa11-doc-pub", job_id=301, target_claim_epoch=1, worker_id="w-11",
            source_version=1, delete_epoch=0, expected_current_generation=0, chunk_revisions=rev["revisions"],
            vector_namespace=None, vector_required=False, staging_id="st-qa11-1",
        )
        m1 = record_readability_receipt(
            db, manifest_id=m1.manifest_id,
            receipt={"kb_id": "kb-a1", "doc_id": "qa11-doc-pub", "generation": 1, "target_claim_epoch": 1, "revision_digest": m1.revision_digest, "graph": {"artifact_key": m1.graph_namespace, "probe_readable": True}},
            verified_artifacts={"graph": {m1.graph_namespace}},
        )
        # Fault inject via PG BEFORE INSERT trigger on audit_event_ledger for action='publication_committed'
        db_exec("""
            CREATE OR REPLACE FUNCTION qa11_fail_pub_audit() RETURNS TRIGGER AS $fn$
            BEGIN
              IF NEW.action = 'publication_committed' THEN
                RAISE EXCEPTION 'injected_pg_pub_audit_fault';
              END IF;
              RETURN NEW;
            END;
            $fn$ LANGUAGE plpgsql;
            CREATE TRIGGER trg_qa11_fail_pub_audit BEFORE INSERT ON public.audit_event_ledger
            FOR EACH ROW EXECUTE FUNCTION qa11_fail_pub_audit();
        """)
        pub_rolled_back = False
        try:
            commit_publication(
                db, manifest_id=m1.manifest_id, job_id=301, kb_id="kb-a1", doc_id="qa11-doc-pub", target_claim_epoch=1, worker_id="w-11",
                expected_source_version=1, expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=101, retention_seconds=60,
            )
        except Exception:
            pub_rolled_back = True
        finally:
            db_exec("DROP TRIGGER IF EXISTS trg_qa11_fail_pub_audit ON public.audit_event_ledger; DROP FUNCTION IF EXISTS qa11_fail_pub_audit();")
        assert pub_rolled_back
        pub_count = db_exec("SELECT count(*) FROM public.document_publications WHERE doc_id = 'qa11-doc-pub'", fetch=True)[0][0]
        assert pub_count == 0, f"publication leaked on audit fault: {pub_count}"

    # (c) Python generation_service create_or_get_generation & terminate_revoked_generation fail closed via PG trigger!
    db_exec("""
        CREATE OR REPLACE FUNCTION qa11_fail_gen_audit() RETURNS TRIGGER AS $fn$
        BEGIN
          IF NEW.resource = 'docqa_generation' THEN
            RAISE EXCEPTION 'injected_pg_gen_audit_fault';
          END IF;
          RETURN NEW;
        END;
        $fn$ LANGUAGE plpgsql;
        CREATE TRIGGER trg_qa11_fail_gen_audit BEFORE INSERT ON public.audit_event_ledger
        FOR EACH ROW EXECUTE FUNCTION qa11_fail_gen_audit();
    """)
    gen_create_rb = False
    try:
        with SessionLocal() as db:
            create_or_get_generation(db, principal_id=104, expected_auth_version=1, kb_id="kb-a1", question="MustRollBackOnAuditFault")
    except Exception:
        gen_create_rb = True
    finally:
        db_exec("DROP TRIGGER IF EXISTS trg_qa11_fail_gen_audit ON public.audit_event_ledger; DROP FUNCTION IF EXISTS qa11_fail_gen_audit();")
    assert gen_create_rb
    assert db_exec("SELECT count(*) FROM public.docqa_generations WHERE kb_id = 'kb-a1' AND error_code IS NULL AND state = 'accepted'", fetch=True)[0][0] == 1  # only the earlier HTTP one

    # (d) QA Trace redaction + bounded retry + diagnostic_trace_drop_count
    class _ReqState:
        trace_id = "tr-qa11-trace-01"

    class _FakeReq:
        state = _ReqState()

    class _Scope:
        kb_ids = ["kb-a1"]
        document_ids = []
        tenant_id = "t-1"
        project_id = "p-1"

    reset_diagnostic_trace_metrics_for_test()
    with SessionLocal() as db:
        ok_trace = record_qa_trace(
            db, request=_FakeReq(), operator_id=104, qa_type="doc_qa",
            question=f"Question {PRM_CANARY} Bearer {TOK_CANARY}", top_k=5, started_at=time.perf_counter(),
            result={"answer": f"Answer {PRM_CANARY}", "citations": [], "trace": {"generation": {"model": "test-m", "token": TOK_CANARY}}},
            status="success", scope=_Scope(),
        )
        assert ok_trace is True

    # Force DB failure on admin_qa_traces insert -> bounded retry (2) + diagnostic_trace_drop_count == 1
    db_exec("""
        CREATE OR REPLACE FUNCTION qa11_fail_trace() RETURNS TRIGGER AS $fn$
        BEGIN
          RAISE EXCEPTION 'injected_trace_fault';
        END;
        $fn$ LANGUAGE plpgsql;
        CREATE TRIGGER trg_qa11_fail_trace BEFORE INSERT ON public.admin_qa_traces
        FOR EACH ROW EXECUTE FUNCTION qa11_fail_trace();
    """)
    try:
        with SessionLocal() as db:
            drop_res = record_qa_trace(
                db, request=_FakeReq(), operator_id=104, qa_type="doc_qa",
                question=f"Dropped {PRM_CANARY}", top_k=5, started_at=time.perf_counter(),
                status="error", error=f"Bearer {TOK_CANARY}", scope=_Scope(),
            )
            assert drop_res is False
    finally:
        db_exec("DROP TRIGGER IF EXISTS trg_qa11_fail_trace ON public.admin_qa_traces; DROP FUNCTION IF EXISTS qa11_fail_trace();")
    metrics = get_diagnostic_trace_metrics()
    assert metrics["diagnostic_trace_drop_count"] == 1 and metrics["last_dropped_trace_id"] == "tr-qa11-trace-01", metrics

    # 5. Zero-Canary SQL & File Scan
    c_ledger = db_exec("SELECT count(*) FROM public.audit_event_ledger WHERE details_json LIKE %s OR details_json LIKE %s OR COALESCE(actor_subject,'') LIKE %s", (f"%{TOK_CANARY}%", f"%{PRM_CANARY}%", f"%{TOK_CANARY}%"), fetch=True)[0][0]
    c_logs = db_exec("SELECT count(*) FROM public.admin_logs WHERE COALESCE(details,'') LIKE %s OR COALESCE(details,'') LIKE %s", (f"%{TOK_CANARY}%", f"%{PRM_CANARY}%"), fetch=True)[0][0]
    c_traces = db_exec("SELECT count(*) FROM public.admin_qa_traces WHERE question LIKE %s OR COALESCE(answer_preview,'') LIKE %s OR COALESCE(error_message,'') LIKE %s OR COALESCE(generation_snapshot,'') LIKE %s", (f"%{PRM_CANARY}%", f"%{PRM_CANARY}%", f"%{TOK_CANARY}%", f"%{TOK_CANARY}%"), fetch=True)[0][0]
    c_spill = 1 if (TOK_CANARY in open(SPILL_PATH).read() or PRM_CANARY in open(SPILL_PATH).read()) else 0
    c_quar = 1 if (TOK_CANARY in open(qpath).read() or PRM_CANARY in open(qpath).read()) else 0
    assert c_ledger == 0 and c_logs == 0 and c_traces == 0 and c_spill == 0 and c_quar == 0, (c_ledger, c_logs, c_traces, c_spill, c_quar)

    report["ov11_02_04_py_fail_closed_and_redaction"] = {
        "py_event_dedup_ok": True,
        "py_consume_once_effect_count": effect_counter["n"],
        "commit_publication_rollback_on_audit_fault": pub_rolled_back,
        "generation_create_rollback_on_audit_fault": gen_create_rb,
        "trace_drop_count": metrics["diagnostic_trace_drop_count"],
        "canary_hits": {"ledger": int(c_ledger), "admin_logs": int(c_logs), "qa_traces": int(c_traces), "spill": c_spill, "quarantine": c_quar},
    }
    report["QA11_LIVE_PROBES_ALL_OK"] = True

    with open(f"{QA11}/qa-live-audit-trace-probes.json", "w") as f:
        json.dump(report, f, indent=2)
    print("PHASE2_ALL_OK")


ap = argparse.ArgumentParser()
ap.add_argument("--phase", choices=("1", "1b", "2"), required=True)
args = ap.parse_args()
if args.phase == "1":
    run_phase1()
elif args.phase == "1b":
    run_phase1b()
else:
    run_phase2()
