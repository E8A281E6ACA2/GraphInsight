import base64, hashlib, hmac, http.client, json, os, threading, time
from datetime import datetime, timedelta, timezone
import psycopg2
from admin.database import SessionLocal
from admin.models import AdminJob, AdminJobTarget, AdminUser, DocQAGeneration, KnowledgeBaseDocument
from services.generation_service import (
    append_stream_event_fenced,
    claim_generation,
    complete_generation_fenced,
    compute_request_fingerprint,
    create_or_get_generation,
    reap_expired_generations_once,
    run_generation_with_read_snapshot,
)
from services.publication_service import (
    commit_publication,
    record_readability_receipt,
    stage_publication_manifest,
    write_revisions_fenced,
)

GW_PORT = int(os.environ["QA_GW_PORT"])
PG_DSN = os.environ["QA_PG_DSN"]
SECRET = os.environ["QA_JWT_SECRET"]
QA10V3 = os.environ["QA10V3"]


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

def req_json(method, path, token=None, body=None, headers=None):
    conn = http.client.HTTPConnection("127.0.0.1", GW_PORT, timeout=10)
    hdrs = {"Content-Type": "application/json", "Connection": "close"}
    if token is not None:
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


def read_sse_events(path, token, headers=None, on_event=None):
    conn = http.client.HTTPConnection("127.0.0.1", GW_PORT, timeout=10)
    hdrs = {"Authorization": f"Bearer {token}", "Accept": "text/event-stream", "Connection": "close"}
    if headers:
        hdrs.update(headers)
    conn.request("GET", path, headers=hdrs)
    resp = conn.getresponse()
    events = []
    cur = {}
    while True:
        line_b = resp.readline()
        if not line_b:
            break
        line = line_b.decode("utf-8", errors="replace").rstrip("\r\n")
        if line == "":
            if cur:
                events.append(cur)
                if on_event:
                    on_event(cur, events)
                cur = {}
        elif line.startswith(":"):
            continue
        elif ":" in line:
            k, v = line.split(":", 1)
            cur[k] = v.lstrip(" ")
    if cur:
        events.append(cur)
    status = resp.status
    resp_hdrs = {k.lower(): v for k, v in resp.getheaders()}
    conn.close()
    return status, resp_hdrs, events


def db_exec(sql, params=None, fetch=False):
    with psycopg2.connect(PG_DSN) as c:
        with c.cursor() as cur:
            cur.execute(sql, params or ())
            res = cur.fetchall() if fetch else None
        c.commit()
    return res


def reset_user(uid, av=1, active=True):
    db_exec("UPDATE public.admin_users SET auth_version=%s, is_active=%s WHERE id=%s", (av, active, uid))


def create_and_claim(uid, kb_id, question, claim=True):
    with SessionLocal() as db:
        g = create_or_get_generation(db, principal_id=uid, expected_auth_version=1, kb_id=kb_id, question=question)
        gid = g["generation_id"]
        sid = g["stream_id"]
        if claim:
            cl = claim_generation(db, generation_id=gid, worker_id="qa-w1")
            append_stream_event_fenced(db, generation_id=gid, expected_epoch=cl["generation_epoch"], worker_id="qa-w1", kind="started", payload={"step": "run"})
    return gid, sid


def inspect_gen_db(gid):
    rows = db_exec(
        "SELECT g.state, g.error_code, "
        "(SELECT count(*) FROM public.docqa_stream_events e WHERE e.generation_id=g.generation_id AND e.kind IN ('completed','failed','cancelled')), "
        "(SELECT string_agg(e.kind, ',' ORDER BY e.seq) FROM public.docqa_stream_events e WHERE e.generation_id=g.generation_id) "
        "FROM public.docqa_generations g WHERE g.generation_id=%s",
        (gid,),
        fetch=True,
    )
    return {"state": rows[0][0], "error_code": rows[0][1], "terminal_event_count": int(rows[0][2]), "events": rows[0][3]}


tok_alice = make_jwt("qa_alice@example.invalid", 101, 1)
tok_bob = make_jwt("qa_bob@example.invalid", 102, 1)
tok_deact = make_jwt("qa_deact@example.invalid", 103, 1)
tok_noqa = make_jwt("qa_noqa@example.invalid", 104, 1)
tok_forged = make_jwt("qa_alice@example.invalid", 101, 1, secret="wrong-secret-xyz")
tok_expired = make_jwt("qa_alice@example.invalid", 101, 1, exp_offset=-120)

report = {}

# G1 & G2: Create + Idempotency + Scope + <->& Fingerprint Parity
st_unauth, _, _ = req_json("POST", "/api/v1/docqa/generations", body={"kb_id": "kb-qa-a", "question": "Q1"})
st_hdr403, _, _ = req_json("POST", "/api/v1/docqa/generations", token=tok_alice, body={"kb_id": "kb-qa-a", "question": "Q1"}, headers={"X-KB-ID": "kb-qa-b"})
st_cross, _, bd_cross = req_json("POST", "/api/v1/docqa/generations", token=tok_alice, body={"kb_id": "kb-qa-b", "question": "Q1"}, headers={"X-KB-ID": "kb-qa-a"})
assert st_hdr403 == 403
st_bob_a, _, _ = req_json("POST", "/api/v1/docqa/generations", token=tok_bob, body={"kb_id": "kb-qa-a", "question": "Q1"})
st_c1, hdr_c1, bd_c1 = req_json("POST", "/api/v1/docqa/generations", token=tok_alice, body={"kb_id": "kb-qa-a", "question": "a < b & c > d", "top_k": 5, "reasoning_profile": "balanced", "idempotency_key": "idem-qa-g1"})
g1_id = bd_c1["data"]["generation"]["generation_id"]
g1_fp = bd_c1["data"]["generation"]["request_fingerprint"]
st_c1_rep, _, bd_c1_rep = req_json("POST", "/api/v1/docqa/generations", token=tok_alice, body={"kb_id": "kb-qa-a", "question": "a < b & c > d", "top_k": 5, "reasoning_profile": "balanced", "idempotency_key": "idem-qa-g1"})
st_c1_conf, _, bd_c1_conf = req_json("POST", "/api/v1/docqa/generations", token=tok_alice, body={"kb_id": "kb-qa-a", "question": "DIFFERENT", "top_k": 5, "reasoning_profile": "balanced", "idempotency_key": "idem-qa-g1"})
py_fp = compute_request_fingerprint(kb_id="kb-qa-a", question="a < b & c > d", top_k=5, reasoning_profile="balanced")

assert st_unauth == 401
assert st_cross == 400 and err_code(bd_cross) == "KB_CROSS_SCOPE"
assert st_bob_a == 403
assert st_c1 in (200, 201) and hdr_c1.get("x-graphinsight-route-owner") == "go-native"
assert st_c1_rep == 200 and bd_c1_rep["data"]["generation"]["generation_id"] == g1_id and bd_c1_rep["data"]["replayed"] is True
assert st_c1_conf == 409 and err_code(bd_c1_conf) == "IDEMPOTENCY_CONFLICT"
assert g1_fp == py_fp
assert compute_request_fingerprint(kb_id="kb-1", question="a < b & c > d", top_k=5, reasoning_profile="balanced") == "ee34659d3b63bfa7463dece06fc213c38470b67a5775c464a182d1f65386e093"

report["g1_g2_create_idempotency_fingerprint"] = {
    "unauth_status": st_unauth,
    "unauth_header_kb_status": st_hdr403,
    "cross_kb_status": st_cross,
    "cross_kb_error": err_code(bd_cross),
    "bob_on_kb_a_status": st_bob_a,
    "create_status": st_c1,
    "route_owner": hdr_c1.get("x-graphinsight-route-owner"),
    "replay_status": st_c1_rep,
    "replay_same_id": bd_c1_rep["data"]["generation"]["generation_id"] == g1_id,
    "conflict_status": st_c1_conf,
    "conflict_error": err_code(bd_c1_conf),
    "html_escape_fingerprint_go_vs_py": g1_fp == py_fp,
    "html_escape_fingerprint": g1_fp,
}

# G3: GET + SSE Last-Event-ID replay + STREAM_EXPIRED + INVALID_LAST_SEQ
with SessionLocal() as db:
    cl1 = claim_generation(db, generation_id=g1_id, worker_id="qa-w-g3")
    append_stream_event_fenced(db, generation_id=g1_id, expected_epoch=cl1["generation_epoch"], worker_id="qa-w-g3", kind="started", payload={"step": "start"})
    append_stream_event_fenced(db, generation_id=g1_id, expected_epoch=cl1["generation_epoch"], worker_id="qa-w-g3", kind="text_delta", payload={"delta": "hello "})
    complete_generation_fenced(db, generation_id=g1_id, expected_epoch=cl1["generation_epoch"], worker_id="qa-w-g3", final_answer="hello world", final_citations=[])

st_get1, _, bd_get1 = req_json("GET", f"/api/v1/docqa/generations/{g1_id}", token=tok_alice)
assert st_get1 == 200 and bd_get1["data"]["generation"]["state"] == "completed"
st_sse3, _, evs_sse3 = read_sse_events(f"/api/v1/docqa/generations/{g1_id}/events?last_seq=1", tok_alice)
st_hw, _, bd_hw = req_json("GET", f"/api/v1/docqa/generations/{g1_id}/events?last_seq=99", token=tok_alice)
assert st_hw == 400 and err_code(bd_hw) == "INVALID_LAST_SEQ"
assert st_sse3 == 200 and [int(e["id"]) for e in evs_sse3] == [2, 3] and [e["event"] for e in evs_sse3] == ["text_delta", "completed"]
db_exec("UPDATE public.docqa_generations SET min_available_seq = 3 WHERE generation_id = %s", (g1_id,))
st_exp, _, bd_exp = req_json("GET", f"/api/v1/docqa/generations/{g1_id}/events?last_seq=1", token=tok_alice)
st_invseq, _, bd_invseq = req_json("GET", f"/api/v1/docqa/generations/{g1_id}/events?last_seq=-5", token=tok_alice)
assert st_exp == 410 and err_code(bd_exp) == "STREAM_EXPIRED"
assert st_invseq == 400 and err_code(bd_invseq) == "INVALID_LAST_SEQ"

report["g3_sse_replay_and_errors"] = {
    "get_state": bd_get1["data"]["generation"]["state"],
    "sse_replay_status": st_sse3,
    "sse_replay_ids": [int(e["id"]) for e in evs_sse3],
    "sse_replay_events": [e["event"] for e in evs_sse3],
    "stream_expired_status": st_exp,
    "stream_expired_error": err_code(bd_exp),
    "invalid_last_seq_status": st_invseq,
    "invalid_last_seq_error": err_code(bd_invseq),
    "high_water_exceeded_status": st_hw,
    "high_water_exceeded_error": err_code(bd_hw),
}

# G4 / BLOCKER-10D-01: Live SSE mid-stream revocation triggered via HTTP :cancel!
reset_user(101, av=1, active=True)
g4_id, _ = create_and_claim(101, "kb-qa-a", "Live SSE mid-stream revocation", claim=True)
with SessionLocal() as db:
    g4_row = db.query(DocQAGeneration).filter_by(generation_id=g4_id).one()
    append_stream_event_fenced(db, generation_id=g4_id, expected_epoch=int(g4_row.generation_epoch), worker_id="qa-w1", kind="text_delta", payload={"delta": "partial"})

triggered = {"done": False, "cancel_status": None, "cancel_code": None}
def _on_g4_event(ev, all_evs):
    if not triggered["done"] and ev.get("event") == "text_delta":
        triggered["done"] = True
        def _fire():
            reset_user(101, av=2, active=True)
            cst, _, cbd = req_json("POST", f"/api/v1/docqa/generations/{g4_id}:cancel", token=tok_alice)
            triggered["cancel_status"] = cst
            triggered["cancel_code"] = err_code(cbd)
        threading.Thread(target=_fire, daemon=True).start()

st_sse4, _, evs_sse4 = read_sse_events(f"/api/v1/docqa/generations/{g4_id}/events", tok_alice, on_event=_on_g4_event)
assert st_sse4 == 200
assert [e["event"] for e in evs_sse4] == ["started", "text_delta", "failed"], evs_sse4
assert [int(e["id"]) for e in evs_sse4] == [1, 2, 3], evs_sse4
assert "error" not in [e["event"] for e in evs_sse4]
failed_data4 = json.loads(evs_sse4[2]["data"])
assert failed_data4.get("error_code") == "AUTHORIZATION_REVOKED", failed_data4
assert triggered["cancel_status"] == 401 and triggered["cancel_code"] == "TOKEN_REVOKED"

report["g4_blocker_10d_01_live_sse_revocation"] = {
    "sse_status": st_sse4,
    "sse_events": [e["event"] for e in evs_sse4],
    "sse_ids": [int(e["id"]) for e in evs_sse4],
    "sse_terminal_error_code": failed_data4.get("error_code"),
    "trigger_cancel_http_status": triggered["cancel_status"],
    "trigger_cancel_error_code": triggered["cancel_code"],
}

# G5 / BLOCKER-10D-02 HTTP :cancel Revocation 6-Case Matrix + Adversarial Cases
reset_user(101, av=1, active=True)
ga_id, _ = create_and_claim(101, "kb-qa-a", "Matrix (a)", claim=True)
reset_user(101, av=2, active=True)
st_a, hdr_a, bd_a = req_json("POST", f"/api/v1/docqa/generations/{ga_id}:cancel", token=tok_alice)
db_a = inspect_gen_db(ga_id)
assert st_a == 401 and err_code(bd_a) == "TOKEN_REVOKED" and hdr_a.get("x-graphinsight-route-owner") == "go-native"
assert db_a["state"] == "failed" and db_a["error_code"] == "AUTHORIZATION_REVOKED" and db_a["terminal_event_count"] == 1

reset_user(103, av=1, active=True)
gb_id, _ = create_and_claim(103, "kb-qa-a", "Matrix (b)", claim=True)
reset_user(103, av=1, active=False)
st_b, _, bd_b = req_json("POST", f"/api/v1/docqa/generations/{gb_id}:cancel", token=tok_deact)
db_b = inspect_gen_db(gb_id)
assert st_b == 401 and err_code(bd_b) == "TOKEN_REVOKED"
assert db_b["state"] == "failed" and db_b["error_code"] == "AUTHORIZATION_REVOKED" and db_b["terminal_event_count"] == 1

reset_user(101, av=1, active=True)
gc_id, _ = create_and_claim(101, "kb-qa-a", "Matrix (c)", claim=True)
with SessionLocal() as db:
    gc_row = db.query(DocQAGeneration).filter_by(generation_id=gc_id).one()
    complete_generation_fenced(db, generation_id=gc_id, expected_epoch=int(gc_row.generation_epoch), worker_id="qa-w1", final_answer="done", final_citations=[])
reset_user(101, av=2, active=True)
st_c, _, bd_c = req_json("POST", f"/api/v1/docqa/generations/{gc_id}:cancel", token=tok_alice)
db_c = inspect_gen_db(gc_id)
assert st_c == 401 and err_code(bd_c) == "TOKEN_REVOKED"
assert db_c["state"] == "completed" and db_c["terminal_event_count"] == 1 and db_c["events"] == "started,completed"

reset_user(101, av=1, active=True)
gd_id, _ = create_and_claim(101, "kb-qa-a", "Matrix (d)", claim=True)
reset_user(102, av=2, active=True)
st_d, _, bd_d = req_json("POST", f"/api/v1/docqa/generations/{gd_id}:cancel", token=tok_bob)
db_d = inspect_gen_db(gd_id)
assert st_d == 401 and err_code(bd_d) == "TOKEN_REVOKED"
assert db_d["state"] == "running" and db_d["terminal_event_count"] == 0

st_e, _, bd_e = req_json("POST", f"/api/v1/docqa/generations/{gd_id}:cancel", token=tok_forged)
db_e = inspect_gen_db(gd_id)
assert st_e == 401 and err_code(bd_e) == "INVALID_TOKEN"
assert db_e["state"] == "running" and db_e["terminal_event_count"] == 0

st_e2, _, bd_e2 = req_json("POST", f"/api/v1/docqa/generations/{gd_id}:cancel", token=tok_expired)
db_e2 = inspect_gen_db(gd_id)
assert st_e2 == 401 and err_code(bd_e2) == "TOKEN_EXPIRED"
assert db_e2["state"] == "running" and db_e2["terminal_event_count"] == 0

st_e3, _, _ = req_json("POST", f"/api/v1/docqa/generations/{gd_id}:cancel", token=None)
db_e3 = inspect_gen_db(gd_id)
assert st_e3 == 401 and db_e3["state"] == "running" and db_e3["terminal_event_count"] == 0

reset_user(104, av=1, active=True)
gf_id, _ = create_and_claim(104, "kb-qa-a", "Matrix (f)", claim=True)
st_f, _, _ = req_json("POST", f"/api/v1/docqa/generations/{gf_id}:cancel", token=tok_noqa)
db_f = inspect_gen_db(gf_id)
assert st_f == 403 and db_f["state"] == "running" and db_f["terminal_event_count"] == 0

reset_user(102, av=1, active=True)
st_g, _, _ = req_json("POST", f"/api/v1/docqa/generations/{gd_id}:cancel", token=tok_bob)
db_g = inspect_gen_db(gd_id)
assert st_g == 403 and db_g["state"] == "running" and db_g["terminal_event_count"] == 0

reset_user(101, av=1, active=True)
gh_id, _ = create_and_claim(101, "kb-qa-a", "Matrix (h) queued", claim=False)
reset_user(101, av=2, active=True)
st_h, _, bd_h = req_json("POST", f"/api/v1/docqa/generations/{gh_id}:cancel", token=tok_alice)
db_h = inspect_gen_db(gh_id)
assert st_h == 401 and err_code(bd_h) == "TOKEN_REVOKED"
assert db_h["state"] == "failed" and db_h["error_code"] == "AUTHORIZATION_REVOKED" and db_h["terminal_event_count"] == 1

tok_alice_v2 = make_jwt("qa_alice@example.invalid", 101, 2)
with SessionLocal() as db:
    gi_created = create_or_get_generation(db, principal_id=101, expected_auth_version=2, kb_id="kb-qa-a", question="Matrix (i) active cancel")
    gi_id = gi_created["generation_id"]
    cl_i = claim_generation(db, generation_id=gi_id, worker_id="qa-w1")
    append_stream_event_fenced(db, generation_id=gi_id, expected_epoch=cl_i["generation_epoch"], worker_id="qa-w1", kind="started", payload={"step": "run"})
st_i1, _, _ = req_json("POST", f"/api/v1/docqa/generations/{gi_id}:cancel", token=tok_alice_v2)
st_i2, _, _ = req_json("POST", f"/api/v1/docqa/generations/{gi_id}:cancel", token=tok_alice_v2)
db_i = inspect_gen_db(gi_id)
assert st_i1 == 200 and st_i2 == 200 and db_i["state"] == "cancelled" and db_i["terminal_event_count"] == 1

report["g5_blocker_10d_02_http_cancel_matrix"] = {
    "a_revoked_av_own_running": {"http": st_a, "err": err_code(bd_a), "route_owner": hdr_a.get("x-graphinsight-route-owner"), **db_a},
    "b_deactivated_own_running": {"http": st_b, "err": err_code(bd_b), **db_b},
    "c_revoked_own_completed": {"http": st_c, "err": err_code(bd_c), **db_c},
    "d_bob_revoked_vs_alice_running": {"http": st_d, "err": err_code(bd_d), **db_d},
    "e_forged_jwt_vs_alice_running": {"http": st_e, "err": err_code(bd_e), **db_e},
    "e2_expired_jwt_vs_alice_running": {"http": st_e2, "err": err_code(bd_e2), **db_e2},
    "e3_missing_auth_vs_alice_running": {"http": st_e3, **db_e3},
    "f_active_no_qa_ask_perm": {"http": st_f, **db_f},
    "g_bob_active_vs_alice_running": {"http": st_g, **db_g},
    "h_revoked_own_queued_accepted": {"http": st_h, "err": err_code(bd_h), **db_h},
    "i_active_cancel_and_idempotent": {"http1": st_i1, "http2": st_i2, **db_i},
}

# G6: ADV-9D-01 ReadSnapshot Pinning across concurrent v2 publish + Reaper on PG16
reset_user(101, av=1, active=True)
t_now = datetime.now(timezone.utc)
with SessionLocal() as db:
    db.add(KnowledgeBaseDocument(doc_id="qa-doc-pin-1", kb_id="kb-qa-a", tenant_id="t-qa", project_id="p-qa", name="pin.txt", relative_path="pin.txt", sha256="a"*64, version=1, delete_epoch=0, status="uploaded"))
    db.add(AdminJob(id=201, job_type="build_graph", status="running", kb_id="kb-qa-a", tenant_id="t-qa", project_id="p-qa", requested_by=101, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False))
    db.add(AdminJobTarget(job_id=201, kb_id="kb-qa-a", doc_id="qa-doc-pin-1", state="running", claim_epoch=1, attempt=1, claimed_by="w-p1", claim_expires_at=t_now + timedelta(minutes=20), source_version=1, delete_epoch=0))
    db.commit()
    rev1 = write_revisions_fenced(
        db, kb_id="kb-qa-a", tenant_id="t-qa", project_id="p-qa", doc_id="qa-doc-pin-1", job_id=201, target_claim_epoch=1, worker_id="w-p1",
        expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=101,
        chunks=[{"chunk_id": "c1", "doc_id": "qa-doc-pin-1", "text": "v1"}],
    )
    m1 = stage_publication_manifest(
        db, kb_id="kb-qa-a", doc_id="qa-doc-pin-1", job_id=201, target_claim_epoch=1, worker_id="w-p1",
        source_version=1, delete_epoch=0, expected_current_generation=0, chunk_revisions=rev1["revisions"],
        vector_namespace=None, vector_required=False, staging_id="st-qa-1",
    )
    m1 = record_readability_receipt(
        db, manifest_id=m1.manifest_id,
        receipt={"kb_id": "kb-qa-a", "doc_id": "qa-doc-pin-1", "generation": 1, "target_claim_epoch": 1, "revision_digest": m1.revision_digest, "graph": {"artifact_key": m1.graph_namespace, "probe_readable": True}},
        verified_artifacts={"graph": {m1.graph_namespace}},
    )
    commit_publication(
        db, manifest_id=m1.manifest_id, job_id=201, kb_id="kb-qa-a", doc_id="qa-doc-pin-1", target_claim_epoch=1, worker_id="w-p1",
        expected_source_version=1, expected_delete_epoch=0, expected_current_generation=0, expected_auth_version=1, operator_id=101, retention_seconds=120,
    )

    g_rs = create_or_get_generation(db, principal_id=101, expected_auth_version=1, kb_id="kb-qa-a", question="ADV-9D-01 snapshot pin")
    observed = {}
    def _produce_rs(snap, perm, emit):
        observed["before_pub2_gen"] = snap.allowed_docs[("kb-qa-a", "qa-doc-pin-1")].generation
        emit("started", {"step": "rs"})
        with SessionLocal() as db2:
            db2.add(AdminJob(id=202, job_type="build_graph", status="running", kb_id="kb-qa-a", tenant_id="t-qa", project_id="p-qa", requested_by=101, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False))
            db2.add(AdminJobTarget(job_id=202, kb_id="kb-qa-a", doc_id="qa-doc-pin-1", state="running", claim_epoch=1, attempt=1, claimed_by="w-p2", claim_expires_at=t_now + timedelta(minutes=20), source_version=1, delete_epoch=0))
            db2.commit()
            rev2 = write_revisions_fenced(
                db2, kb_id="kb-qa-a", tenant_id="t-qa", project_id="p-qa", doc_id="qa-doc-pin-1", job_id=202, target_claim_epoch=1, worker_id="w-p2",
                expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=101,
                chunks=[{"chunk_id": "c1", "doc_id": "qa-doc-pin-1", "text": "v2"}],
            )
            m2 = stage_publication_manifest(
                db2, kb_id="kb-qa-a", doc_id="qa-doc-pin-1", job_id=202, target_claim_epoch=1, worker_id="w-p2",
                source_version=1, delete_epoch=0, expected_current_generation=1, chunk_revisions=rev2["revisions"],
                vector_namespace=None, vector_required=False, staging_id="st-qa-2",
            )
            m2 = record_readability_receipt(
                db2, manifest_id=m2.manifest_id,
                receipt={"kb_id": "kb-qa-a", "doc_id": "qa-doc-pin-1", "generation": 2, "target_claim_epoch": 1, "revision_digest": m2.revision_digest, "graph": {"artifact_key": m2.graph_namespace, "probe_readable": True}},
                verified_artifacts={"graph": {m2.graph_namespace}},
            )
            commit_publication(
                db2, manifest_id=m2.manifest_id, job_id=202, kb_id="kb-qa-a", doc_id="qa-doc-pin-1", target_claim_epoch=1, worker_id="w-p2",
                expected_source_version=1, expected_delete_epoch=0, expected_current_generation=1, expected_auth_version=1, operator_id=101, retention_seconds=120,
            )
        emit("text_delta", {"delta": "pinned-v1"})
        observed["during_pub2_pinned_gen"] = snap.allowed_docs[("kb-qa-a", "qa-doc-pin-1")].generation
        return "pinned-v1", [{"doc_id": "qa-doc-pin-1", "generation": observed["during_pub2_pinned_gen"]}]

    rs_res = run_generation_with_read_snapshot(db, generation_id=g_rs["generation_id"], worker_id="qa-w-rs", produce_fn=_produce_rs)
    active_pins_after = db_exec("SELECT count(*) FROM public.publication_reader_pins WHERE released_at IS NULL", fetch=True)[0][0]
    assert observed["before_pub2_gen"] == 1 and observed["during_pub2_pinned_gen"] == 1
    assert rs_res["state"] == "completed" and active_pins_after == 0

    g_reap = create_or_get_generation(db, principal_id=101, expected_auth_version=1, kb_id="kb-qa-a", question="Reaper timeout", no_progress_ttl_seconds=1, now_fn=lambda: t_now - timedelta(seconds=60))
    reaped = reap_expired_generations_once(db, now_fn=lambda: t_now)
    reap_db = inspect_gen_db(g_reap["generation_id"])
    assert reap_db["state"] == "failed"

report["g6_adv_9d_01_read_snapshot_and_reaper"] = {
    "before_pub2_gen": observed["before_pub2_gen"],
    "during_pub2_pinned_gen": observed["during_pub2_pinned_gen"],
    "rs_state": rs_res["state"],
    "active_pins_after": int(active_pins_after),
    "reaped_count": len(reaped),
    "reaped_state": reap_db["state"],
    "reaped_error_code": reap_db["error_code"],
}
report["QA10_V3_LIVE_PROBES_ALL_OK"] = True

with open(f"{QA10V3}/qa-live-generations-probes.json", "w") as f:
    json.dump(report, f, indent=2)
print("QA10_V3_LIVE_PROBES_ALL_OK")
