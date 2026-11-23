"""Independent Stage 10 Live Adversarial QA Probes (G1-G6) against Disposable PG16 + Live -race cmd/api Gateway."""
from __future__ import annotations

import base64
import hashlib
import hmac
import http.client
import json
import os
import pathlib
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timedelta, timezone
from typing import Any, Dict, List, Optional, Tuple

from sqlalchemy import text

WT10 = pathlib.Path(os.environ["QA_WT10"]).resolve()
QA10 = pathlib.Path(os.environ["QA_OUT_DIR"]).resolve()
GW_URL = os.environ["QA_GW_URL"].rstrip("/")
GW_SECRET = os.environ["QA_GW_SECRET"]
GO_BIN = os.environ.get("QA_GO_BIN", "/home/yuanhuan/.local/bin/go")

sys.path.insert(0, str(WT10 / "backend"))

from admin.database import Base, SessionLocal, engine  # noqa: E402
import admin.models  # noqa: E402,F401
from admin.models import DocQAGeneration, DocQAStreamEvent  # noqa: E402
from services.generation_service import (  # noqa: E402
    GenerationLostError,
    SenderPermit,
    SenderPermitCutoffError,
    StreamPersistError,
    append_stream_event_fenced,
    cancel_generation,
    claim_generation,
    complete_generation_fenced,
    compute_request_fingerprint,
    create_or_get_generation,
    reap_expired_generations_once,
    renew_generation_lease_fenced,
    run_generation_with_read_snapshot,
    terminate_revoked_generation,
)
from services.publication_service import AuthorizationRevokedError, compute_revision_digest  # noqa: E402
from services.read_snapshot import DocumentTombstonedError, SnapshotExpiredError  # noqa: E402


def _b64u(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def _mint_jwt(sub: str, uid: int, av: int) -> str:
    now = int(time.time())
    hdr = _b64u(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
    pld = _b64u(
        json.dumps({"sub": sub, "uid": uid, "av": av, "iat": now, "exp": now + 600}, separators=(",", ":")).encode()
    )
    msg = f"{hdr}.{pld}".encode("ascii")
    sig = _b64u(hmac.new(GW_SECRET.encode("utf-8"), msg, hashlib.sha256).digest())
    return f"{hdr}.{pld}.{sig}"


def _http_req(
    method: str,
    path: str,
    *,
    token: Optional[str] = None,
    body: Optional[Dict[str, Any]] = None,
    headers: Optional[Dict[str, str]] = None,
) -> Tuple[int, Dict[str, Any]]:
    raw_body = None if body is None else json.dumps(body, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(f"{GW_URL}{path}", data=raw_body, method=method)
    if body is not None:
        req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", f"Bearer {token}")
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            return int(resp.status), json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as err:
        txt = err.read().decode("utf-8", errors="replace")
        try:
            parsed = json.loads(txt)
        except Exception:
            parsed = {"raw": txt}
        return int(err.code), parsed


def _read_sse_events(path: str, token: str, *, on_first_event: Optional[Any] = None, max_wait_s: float = 8.0) -> Tuple[int, List[Dict[str, Any]]]:
    u = urllib.parse.urlparse(GW_URL)
    conn = http.client.HTTPConnection(u.hostname, u.port, timeout=max_wait_s)
    events: List[Dict[str, Any]] = []
    fired = False
    try:
        conn.request(
            "GET",
            path,
            headers={"Authorization": f"Bearer {token}", "Accept": "text/event-stream", "Connection": "close"},
        )
        resp = conn.getresponse()
        status = int(resp.status)
        if status != 200:
            raw = resp.read().decode("utf-8", errors="replace")
            return status, [{"raw": raw}]
        cur: Dict[str, Any] = {}
        while True:
            raw_line = resp.readline()
            if not raw_line:
                if cur:
                    events.append(cur)
                break
            line = raw_line.decode("utf-8", errors="replace").rstrip("\r\n")
            if line == "":
                if cur:
                    events.append(cur)
                    cur = {}
                    if not fired and on_first_event is not None:
                        fired = True
                        on_first_event()
                continue
            if line.startswith("id:"):
                cur["id"] = int(line[3:].strip())
            elif line.startswith("event:"):
                cur["event"] = line[6:].strip()
            elif line.startswith("data:"):
                d_str = line[5:].strip()
                try:
                    cur["data"] = json.loads(d_str)
                except Exception:
                    cur["data"] = d_str
        return status, events
    finally:
        conn.close()


def _seed_pg_fixtures() -> None:
    assert engine.url.host == "127.0.0.1"
    Base.metadata.create_all(bind=engine)
    for script_args in (
        ["admin/migrate_add_auth_version.py", "--action", "migrate"],
        ["admin/migrate_add_job_auth_version.py", "--action", "migrate"],
        ["admin/migrate_document_upload_staging.py", "--action", "migrate"],
        ["admin/migrate_job_fencing_epoch.py", "--action", "migrate"],
        ["admin/migrate_publication_and_gc.py", "--action", "migrate"],
        ["admin/migrate_generations_and_streams.py", "--action", "migrate"],
    ):
        subprocess.run(
            [sys.executable, *script_args],
            cwd=str(WT10 / "backend"),
            env={**os.environ, "GRAPHINSIGHT_BACKEND_ENV_FILE": "/dev/null"},
            check=True,
            capture_output=True,
            text=True,
        )

    import dotenv as _dotenv
    import runpy

    _orig_find, _orig_load = _dotenv.find_dotenv, _dotenv.load_dotenv
    old_argv = sys.argv
    old_cwd = os.getcwd()
    try:
        _dotenv.find_dotenv = lambda *a, **k: ""
        _dotenv.load_dotenv = lambda *a, **k: False
        os.chdir(str(WT10 / "backend"))
        sys.argv = ["admin/migrate_chunk_revisions.py", "--action", "migrate"]
        try:
            runpy.run_path("admin/migrate_chunk_revisions.py", run_name="__main__")
        except SystemExit as _se:
            if _se.code not in (None, 0):
                raise
    finally:
        os.chdir(old_cwd)
        sys.argv = old_argv
        _dotenv.find_dotenv = _orig_find
        _dotenv.load_dotenv = _orig_load

    dr1 = compute_revision_digest([("c-pub-1", 1)])
    ds1 = compute_revision_digest([("c-stg-1", 1)])
    with engine.begin() as conn:
        conn.execute(text("""
            INSERT INTO admin_permissions(id, code, resource_type, action, description) VALUES
                (951, 'qa:ask', 'qa', 'ask', 'DocQA Ask'),
                (952, 'graph:read', 'graph', 'read', 'Graph Read')
            ON CONFLICT (code) DO NOTHING;
            INSERT INTO admin_roles(id, name, description, is_system) VALUES (1, 'admin', 'Admin', true)
            ON CONFLICT (id) DO NOTHING;
            INSERT INTO admin_role_permissions(role_id, permission_id)
            SELECT 1, id FROM admin_permissions WHERE code IN ('qa:ask', 'graph:read')
            ON CONFLICT DO NOTHING;
            INSERT INTO admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
                (951, 'qa_p', 'not-a-secret-hash', 'qa_p@example.invalid', true, 1),
                (952, 'qa_q', 'not-a-secret-hash', 'qa_q@example.invalid', true, 1),
                (953, 'qa_x', 'not-a-secret-hash', 'qa_x@example.invalid', true, 1),
                (954, 'qa_r', 'not-a-secret-hash', 'qa_r@example.invalid', true, 1),
                (955, 'qa_g5', 'not-a-secret-hash', 'qa_g5@example.invalid', true, 1),
                (956, 'qa_hcan', 'not-a-secret-hash', 'qa_hcan@example.invalid', true, 1),
                (957, 'qa_pycan', 'not-a-secret-hash', 'qa_pycan@example.invalid', true, 1)
            ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
            INSERT INTO knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
                ('kb-g1', 't-g', 'p-g', 'KB G1', 'active', 'kb-g1', 951, 951),
                ('kb-g2', 't-g', 'p-g', 'KB G2', 'active', 'kb-g2', 951, 951),
                ('kb-g5', 't-g', 'p-g', 'KB G5', 'active', 'kb-g5', 955, 955)
            ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
            INSERT INTO admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES
                (951, 1, 'kb', 't-g', 'p-g', 'kb-g1'),
                (951, 1, 'kb', 't-g', 'p-g', 'kb-g2'),
                (952, 1, 'kb', 't-g', 'p-g', 'kb-g1'),
                (953, 1, 'kb', 't-g', 'p-g', 'kb-g1'),
                (954, 1, 'kb', 't-g', 'p-g', 'kb-g1'),
                (955, 1, 'kb', 't-g', 'p-g', 'kb-g5'),
                (956, 1, 'kb', 't-g', 'p-g', 'kb-g1'),
                (957, 1, 'kb', 't-g', 'p-g', 'kb-g1')
            ON CONFLICT DO NOTHING;
            INSERT INTO knowledge_base_documents(doc_id, kb_id, tenant_id, project_id, name, relative_path, source_type, size, sha256, version, graph_status, vector_status, delete_epoch, status, deleted_at) VALUES
                ('doc-g5-pub', 'kb-g5', 't-g', 'p-g', 'pub.txt', 'pub.txt', 'upload', 100, '1111111111111111111111111111111111111111111111111111111111111951', 1, 'indexed', 'skipped', 0, 'indexed', NULL),
                ('doc-g5-stg', 'kb-g5', 't-g', 'p-g', 'stg.txt', 'stg.txt', 'upload', 100, '2222222222222222222222222222222222222222222222222222222222222952', 1, 'pending', 'pending', 0, 'uploaded', NULL)
            ON CONFLICT (doc_id) DO UPDATE SET status = EXCLUDED.status, deleted_at = EXCLUDED.deleted_at, delete_epoch = EXCLUDED.delete_epoch;
            DELETE FROM chunk_revisions WHERE kb_id = 'kb-g5';
            INSERT INTO chunk_revisions(kb_id, tenant_id, project_id, doc_id, chunk_id, source_content, source_content_hash, content, content_hash, content_revision, revision_status, revision_source) VALUES
                ('kb-g5', 't-g', 'p-g', 'doc-g5-pub', 'c-pub-1', 'PUB_FACT', 'hp', 'PUB_FACT', 'hp', 1, 'current', 'system_initial'),
                ('kb-g5', 't-g', 'p-g', 'doc-g5-stg', 'c-stg-1', 'SECRET1',  'hs', 'SECRET1',  'hs', 1, 'current', 'system_initial');
        """))
        conn.execute(text("""
            INSERT INTO publication_manifests(
                manifest_id, kb_id, doc_id, generation, revision_digest, chunk_revision_set_json,
                graph_namespace, vector_namespace, file_key, graph_status, vector_status, state, gc_legs_json
            ) VALUES
                ('m-g5-pub', 'kb-g5', 'doc-g5-pub', 1, :dr1, :cr1, 'gns-g5-pub', NULL, 'file-g5-pub', 'ready', 'skipped', 'published', :lp),
                ('m-g5-stg', 'kb-g5', 'doc-g5-stg', 1, :ds1, :cs1, 'gns-g5-stg', NULL, 'file-g5-stg', 'pending', 'pending', 'staging', :ls)
            ON CONFLICT (manifest_id) DO UPDATE SET state = EXCLUDED.state;
            INSERT INTO document_publications(kb_id, doc_id, current_generation, current_manifest_id, current_source_version, current_delete_epoch, current_revision_digest, version) VALUES
                ('kb-g5', 'doc-g5-pub', 1, 'm-g5-pub', 1, 0, :dr1, 1)
            ON CONFLICT (kb_id, doc_id) DO UPDATE SET current_manifest_id = EXCLUDED.current_manifest_id;
        """), {
            "dr1": dr1, "ds1": ds1,
            "cr1": '{"c-pub-1":1}', "cs1": '{"c-stg-1":1}',
            "lp": '{"file":"file-g5-pub","graph":"gns-g5-pub","vector":""}',
            "ls": '{"file":"file-g5-stg","graph":"gns-g5-stg","vector":""}',
        })


def run_g1() -> Dict[str, Any]:
    tok_p = _mint_jwt("qa_p@example.invalid", 951, 1)

    # 1. Create with idempotency_key K -> 201, replay -> 200 replayed=True
    st1, b1 = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={
        "kb_id": "kb-g1", "question": "G1 initial?", "idempotency_key": "idem-g1-k",
    })
    assert st1 == 201 and b1["data"]["replayed"] is False
    gen1_id = b1["data"]["generation_id"]
    stream1_id = b1["data"]["stream_id"]

    st2, b2 = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={
        "kb_id": "kb-g1", "question": "G1 initial?", "idempotency_key": "idem-g1-k",
    })
    assert st2 == 200 and b2["data"]["replayed"] is True
    assert b2["data"]["generation_id"] == gen1_id and b2["data"]["stream_id"] == stream1_id

    # 2. Different fingerprint with same K -> 409 IDEMPOTENCY_CONFLICT
    st_conf, b_conf = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={
        "kb_id": "kb-g1", "question": "G1 DIFFERENT QUESTION?", "idempotency_key": "idem-g1-k",
    })
    assert st_conf == 409 and b_conf["data"]["error_code"] == "IDEMPOTENCY_CONFLICT"

    # 3. regenerate=true reusing K links parent, attempt+1, distinct stream_id, and retry is idempotent
    st_reg, b_reg = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={
        "kb_id": "kb-g1", "question": "G1 regen?", "idempotency_key": "idem-g1-k", "regenerate": True,
    })
    assert st_reg == 201 and b_reg["data"]["replayed"] is False
    assert b_reg["data"]["attempt"] == 2 and b_reg["data"]["is_regenerate"] is True
    assert b_reg["data"]["generation_id"] != gen1_id and b_reg["data"]["stream_id"] != stream1_id
    assert b_reg["data"]["generation"]["parent_generation_id"] == gen1_id

    st_reg_retry, b_reg_retry = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={
        "kb_id": "kb-g1", "question": "G1 regen?", "idempotency_key": "idem-g1-k", "regenerate": True,
    })
    assert st_reg_retry == 200 and b_reg_retry["data"]["replayed"] is True
    assert b_reg_retry["data"]["generation_id"] == b_reg["data"]["generation_id"]
    assert b_reg_retry["data"]["attempt"] == 2

    # 4. Multi-KB POST -> 400 SCOPE_INVALID
    st_multi, b_multi = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={
        "kb_ids": ["kb-g1", "kb-g2"], "question": "multi kb?",
    })
    assert st_multi == 400 and b_multi["data"]["error_code"] == "SCOPE_INVALID"

    # 5. Revoked user replaying K -> 401 TOKEN_REVOKED (0 old content)
    db = SessionLocal()
    try:
        db.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 951"))
        db.commit()
    finally:
        db.close()

    st_rev, b_rev = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={
        "kb_id": "kb-g1", "question": "G1 regen?", "idempotency_key": "idem-g1-k", "regenerate": True,
    })
    assert st_rev == 401 and "TOKEN_REVOKED" in json.dumps(b_rev)

    # Restore P auth_version=2 token usage cleanly or leave av=2 (G2 tests av=2 for P)
    return {
        "ok": True,
        "create_status": st1,
        "replay_status": st2,
        "conflict_status": st_conf,
        "regen_attempt": b_reg["data"]["attempt"],
        "regen_retry_replayed": b_reg_retry["data"]["replayed"],
        "multi_kb_status": st_multi,
        "revoked_replay_status": st_rev,
    }


def run_g2() -> Dict[str, Any]:
    tok_p_old = _mint_jwt("qa_p@example.invalid", 951, 1)
    tok_p = _mint_jwt("qa_p@example.invalid", 951, 2)
    tok_q = _mint_jwt("qa_q@example.invalid", 952, 1)
    tok_x = _mint_jwt("qa_x@example.invalid", 953, 1)

    # Create generation owned by P (av=2) and another by X (X_ONLY)
    st_p, b_p = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={"kb_id": "kb-g1", "question": "G2 stream?"})
    assert st_p == 201
    gen_p_id = b_p["data"]["generation_id"]

    st_x, b_x = _http_req("POST", "/api/v1/docqa/generations", token=tok_x, body={"kb_id": "kb-g1", "question": "X secret?"})
    assert st_x == 201
    gen_x_id = b_x["data"]["generation_id"]

    db = SessionLocal()
    try:
        cx = claim_generation(db, generation_id=gen_x_id, worker_id="wx")
        append_stream_event_fenced(db, generation_id=gen_x_id, expected_epoch=cx["generation_epoch"], worker_id="wx", kind="text_delta", payload={"delta": "X_ONLY"})

        cp = claim_generation(db, generation_id=gen_p_id, worker_id="wp")
        ep = cp["generation_epoch"]
        for i in range(1, 6):
            kind = "started" if i == 1 else ("citation" if i == 5 else "text_delta")
            append_stream_event_fenced(db, generation_id=gen_p_id, expected_epoch=ep, worker_id="wp", kind=kind, payload={"delta": f"D{i}"})

        # Exact check order: 401 -> 400 syntax -> 403/404 -> 410 STREAM_EXPIRED -> 400 bounds
        st_401, _ = _http_req("GET", f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=bad", token=tok_p_old)
        assert st_401 == 401
        st_400_bad_q, b_400_bad_q = _http_req("GET", f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=-1", token=tok_q)
        assert st_400_bad_q == 400 and b_400_bad_q["data"]["error_code"] == "INVALID_LAST_SEQ"
        st_400_empty, _ = _http_req("GET", f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=", token=tok_p)
        assert st_400_empty == 400

        # Q probing P with valid last_seq=999 -> 403 FORBIDDEN (NOT 400 high_water oracle!)
        st_403, b_403 = _http_req("GET", f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=999", token=tok_q)
        assert st_403 == 403 and b_403["data"]["error_code"] == "FORBIDDEN"
        st_404, b_404 = _http_req("GET", "/api/v1/docqa/generations/gen-does-not-exist/events?last_seq=0", token=tok_q)
        assert st_404 == 404 and b_404["data"]["error_code"] == "NOT_FOUND"

        # Upper-bound cursor last_seq > high_water_seq (5) -> 400 INVALID_LAST_SEQ
        st_400_hw, b_400_hw = _http_req("GET", f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=6", token=tok_p)
        assert st_400_hw == 400 and b_400_hw["data"]["error_code"] == "INVALID_LAST_SEQ"

        # Live SSE ?last_seq=2 catches up 3..5 and then catches seq 6 persisted via Python/DB after connect!
        def _complete_after_first():
            def _bg():
                time.sleep(0.15)
                db2 = SessionLocal()
                try:
                    complete_generation_fenced(
                        db2, generation_id=gen_p_id, expected_epoch=ep, worker_id="wp",
                        final_answer="FINAL_G2", final_citations=[{"doc_id": "doc-1"}],
                    )
                finally:
                    db2.close()
            threading.Thread(target=_bg, daemon=True).start()

        st_sse, sse_evs = _read_sse_events(f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=2", tok_p, on_first_event=_complete_after_first)
        assert st_sse == 200
        seqs = [ev.get("id") for ev in sse_evs]
        assert seqs == [3, 4, 5, 6], f"expected seqs [3,4,5,6], got {seqs} evs={sse_evs}"
        assert sse_evs[-1]["event"] == "completed"
        assert "X_ONLY" not in json.dumps(sse_evs)

        # Truncated min_available_seq -> 410 STREAM_EXPIRED
        db.execute(text("UPDATE docqa_generations SET min_available_seq = 4 WHERE generation_id = :gid"), {"gid": gen_p_id})
        db.commit()
        st_410_trunc, b_410_trunc = _http_req("GET", f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=2", token=tok_p)
        assert st_410_trunc == 410 and b_410_trunc["data"]["error_code"] == "STREAM_EXPIRED"

        # Expired retention_until -> 410 STREAM_EXPIRED
        db.execute(text("UPDATE docqa_generations SET min_available_seq = 1, retention_until = clock_timestamp() - interval '1 minute' WHERE generation_id = :gid"), {"gid": gen_p_id})
        db.commit()
        st_410_ret, b_410_ret = _http_req("GET", f"/api/v1/docqa/generations/{gen_p_id}/events?last_seq=2", token=tok_p)
        assert st_410_ret == 410 and b_410_ret["data"]["error_code"] == "STREAM_EXPIRED"

        # STREAM_INTEGRITY_ERROR when state='completed' in DB without terminal event
        st_int, b_int = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={"kb_id": "kb-g1", "question": "Integrity?"})
        assert st_int == 201
        gen_int_id = b_int["data"]["generation_id"]
        db.execute(text("UPDATE docqa_generations SET state = 'completed', finished_at = clock_timestamp() WHERE generation_id = :gid"), {"gid": gen_int_id})
        db.commit()
        st_500_int, b_500_int = _http_req("GET", f"/api/v1/docqa/generations/{gen_int_id}/events?last_seq=0", token=tok_p)
        assert st_500_int == 500 and b_500_int["data"]["error_code"] == "STREAM_INTEGRITY_ERROR"

        # Persist-before-send DB error (STREAM_PERSIST_FAILED) emits 0 bytes and marks failed
        st_pf, b_pf = _http_req("POST", "/api/v1/docqa/generations", token=tok_p, body={"kb_id": "kb-g1", "question": "PersistFail?"})
        assert st_pf == 201
        gen_pf_id = b_pf["data"]["generation_id"]
        cpf = claim_generation(db, generation_id=gen_pf_id, worker_id="wpf")
        emitted_frames: List[Dict[str, Any]] = []
        try:
            def _boom():
                raise RuntimeError("disk_full")
            ev = append_stream_event_fenced(
                db, generation_id=gen_pf_id, expected_epoch=cpf["generation_epoch"], worker_id="wpf",
                kind="text_delta", payload={"delta": "NEVER_SENT"}, inject_persist_failure=_boom,
            )
            emitted_frames.append(ev)
            raise AssertionError("expected StreamPersistError")
        except StreamPersistError:
            pass
        assert len(emitted_frames) == 0
        row_pf = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == gen_pf_id).one()
        evs_pf = db.query(DocQAStreamEvent).filter(DocQAStreamEvent.generation_id == gen_pf_id).all()
        assert row_pf.state == "failed" and row_pf.error_code == "STREAM_PERSIST_FAILED"
        assert [e.kind for e in evs_pf] == ["failed"]

        return {
            "ok": True,
            "order_401_400syntax_403_404_400hw": [st_401, st_400_bad_q, st_403, st_404, st_400_hw],
            "sse_replay_seqs": seqs,
            "stream_expired_410": [st_410_trunc, st_410_ret],
            "stream_integrity_500": st_500_int,
            "persist_fail_0_bytes_terminal": row_pf.error_code,
        }
    finally:
        db.close()


def run_g3() -> Dict[str, Any]:
    db = SessionLocal()
    try:
        t0 = datetime(2026, 11, 22, 18, 0, 0, tzinfo=timezone.utc)
        clock = [t0]
        now_fn = lambda: clock[0]

        # 1. Heartbeat renew_generation_lease_fenced extends lease WITHOUT extending no_progress_deadline -> NO_PROGRESS_TIMEOUT
        g_np = create_or_get_generation(
            db, principal_id=952, expected_auth_version=1, kb_id="kb-g1", question="NoProgress?",
            no_progress_ttl_seconds=10, absolute_ttl_seconds=60, now_fn=now_fn,
        )
        c_np = claim_generation(db, generation_id=g_np["generation_id"], worker_id="w-np", lease_ttl_seconds=15, no_progress_ttl_seconds=10, now_fn=now_fn)
        ep_np = c_np["generation_epoch"]
        row_np_before = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_np["generation_id"]).one()
        orig_np_dl = row_np_before.no_progress_deadline
        orig_lease = row_np_before.lease_expires_at

        clock[0] = t0 + timedelta(seconds=6)
        renew_generation_lease_fenced(db, generation_id=g_np["generation_id"], expected_epoch=ep_np, worker_id="w-np", lease_ttl_seconds=20, now_fn=now_fn)
        db.expire_all()
        row_np_after = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_np["generation_id"]).one()
        assert row_np_after.lease_expires_at > orig_lease, "heartbeat must extend lease_expires_at"
        assert row_np_after.no_progress_deadline == orig_np_dl, "heartbeat must NOT move no_progress_deadline!"

        # Move past t0 + 11s (> no_progress_deadline t0+10s, while lease is still valid until t0+26s!)
        clock[0] = t0 + timedelta(seconds=11)
        reaped_np = reap_expired_generations_once(db, now_fn=now_fn)
        np_hits = [x for x in reaped_np if x["generation_id"] == g_np["generation_id"]]
        assert len(np_hits) == 1 and np_hits[0]["error_code"] == "NO_PROGRESS_TIMEOUT"

        # 2. Active progress keeps no_progress alive until absolute_deadline -> DEADLINE_EXCEEDED
        clock[0] = t0
        g_dl = create_or_get_generation(
            db, principal_id=952, expected_auth_version=1, kb_id="kb-g1", question="AbsDeadline?",
            no_progress_ttl_seconds=10, absolute_ttl_seconds=15, now_fn=now_fn,
        )
        c_dl = claim_generation(db, generation_id=g_dl["generation_id"], worker_id="w-dl", lease_ttl_seconds=10, no_progress_ttl_seconds=10, now_fn=now_fn)
        ep_dl = c_dl["generation_epoch"]
        clock[0] = t0 + timedelta(seconds=8)
        append_stream_event_fenced(db, generation_id=g_dl["generation_id"], expected_epoch=ep_dl, worker_id="w-dl", kind="text_delta", payload={"delta": "tick"}, lease_ttl_seconds=10, no_progress_ttl_seconds=10, now_fn=now_fn)
        clock[0] = t0 + timedelta(seconds=16)  # > absolute_deadline (t0+15s), <= no_progress (clamped to abs)
        reaped_dl = reap_expired_generations_once(db, now_fn=now_fn)
        dl_hits = [x for x in reaped_dl if x["generation_id"] == g_dl["generation_id"]]
        assert len(dl_hits) == 1 and dl_hits[0]["error_code"] == "DEADLINE_EXCEEDED"

        # 3. Expired lease -> GENERATION_LOST
        clock[0] = t0
        g_lost = create_or_get_generation(
            db, principal_id=952, expected_auth_version=1, kb_id="kb-g1", question="LostLease?",
            no_progress_ttl_seconds=30, absolute_ttl_seconds=60, now_fn=now_fn,
        )
        claim_generation(db, generation_id=g_lost["generation_id"], worker_id="w-lost", lease_ttl_seconds=5, no_progress_ttl_seconds=30, now_fn=now_fn)
        clock[0] = t0 + timedelta(seconds=6)
        reaped_lost = reap_expired_generations_once(db, now_fn=now_fn)
        lost_hits = [x for x in reaped_lost if x["generation_id"] == g_lost["generation_id"]]
        assert len(lost_hits) == 1 and lost_hits[0]["error_code"] == "GENERATION_LOST"

        # 4. Valid finish wins reaper (0 rows) & cancel preserves completed/failed/cancelled (max 1 terminal)
        clock[0] = t0
        g_win = create_or_get_generation(db, principal_id=952, expected_auth_version=1, kb_id="kb-g1", question="WinReaper?", no_progress_ttl_seconds=10, absolute_ttl_seconds=20, now_fn=now_fn)
        c_win = claim_generation(db, generation_id=g_win["generation_id"], worker_id="w-win", lease_ttl_seconds=10, no_progress_ttl_seconds=10, now_fn=now_fn)
        complete_generation_fenced(db, generation_id=g_win["generation_id"], expected_epoch=c_win["generation_epoch"], worker_id="w-win", final_answer="WIN", now_fn=now_fn)
        clock[0] = t0 + timedelta(seconds=25)
        reap_after_win = reap_expired_generations_once(db, now_fn=now_fn)
        assert not [x for x in reap_after_win if x["generation_id"] == g_win["generation_id"]]

        # Cancel preserves completed, failed, and cancelled idempotently
        c_completed = cancel_generation(db, generation_id=g_win["generation_id"], caller_principal_id=952, expected_auth_version=1, now_fn=now_fn)
        c_failed = cancel_generation(db, generation_id=g_np["generation_id"], caller_principal_id=952, expected_auth_version=1, now_fn=now_fn)
        assert c_completed["state"] == "completed" and c_failed["state"] == "failed"

        g_can = create_or_get_generation(db, principal_id=952, expected_auth_version=1, kb_id="kb-g1", question="Cancel?", now_fn=now_fn)
        c_can1 = cancel_generation(db, generation_id=g_can["generation_id"], caller_principal_id=952, expected_auth_version=1, now_fn=now_fn)
        c_can2 = cancel_generation(db, generation_id=g_can["generation_id"], caller_principal_id=952, expected_auth_version=1, now_fn=now_fn)
        assert c_can1["state"] == "cancelled" and c_can2["state"] == "cancelled"
        term_cnt = db.execute(text("SELECT COUNT(*) FROM docqa_stream_events WHERE generation_id = :gid AND kind IN ('completed','failed','cancelled')"), {"gid": g_can["generation_id"]}).scalar_one()
        assert int(term_cnt) == 1

        # 5. Concurrent barrier race: cancel vs append/complete on PG16 -> 0 deadlocks, max 1 terminal event
        g_bar = create_or_get_generation(db, principal_id=952, expected_auth_version=1, kb_id="kb-g1", question="Barrier?")
        c_bar = claim_generation(db, generation_id=g_bar["generation_id"], worker_id="w-bar")
        ep_bar = c_bar["generation_epoch"]
        bar_errs: List[str] = []

        def _worker_finish():
            d = SessionLocal()
            try:
                complete_generation_fenced(d, generation_id=g_bar["generation_id"], expected_epoch=ep_bar, worker_id="w-bar", final_answer="BAR_WIN")
            except (GenerationLostError, Exception) as exc:
                bar_errs.append(f"worker:{type(exc).__name__}")
            finally:
                d.close()

        def _caller_cancel():
            d = SessionLocal()
            try:
                cancel_generation(d, generation_id=g_bar["generation_id"], caller_principal_id=952, expected_auth_version=1)
            except Exception as exc:
                bar_errs.append(f"cancel:{type(exc).__name__}")
            finally:
                d.close()

        t1 = threading.Thread(target=_worker_finish)
        t2 = threading.Thread(target=_caller_cancel)
        t1.start()
        t2.start()
        t1.join(timeout=10)
        t2.join(timeout=10)
        bar_row = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_bar["generation_id"]).one()
        bar_terms = db.execute(text("SELECT COUNT(*) FROM docqa_stream_events WHERE generation_id = :gid AND kind IN ('completed','failed','cancelled')"), {"gid": g_bar["generation_id"]}).scalar_one()
        assert bar_row.state in ("completed", "cancelled") and int(bar_terms) == 1

        return {
            "ok": True,
            "no_progress_timeout": np_hits[0]["error_code"],
            "deadline_exceeded": dl_hits[0]["error_code"],
            "generation_lost": lost_hits[0]["error_code"],
            "completed_preserved_on_cancel": c_completed["state"],
            "failed_preserved_on_cancel": c_failed["state"],
            "barrier_final_state": bar_row.state,
            "barrier_terminal_count": int(bar_terms),
            "barrier_notes": bar_errs,
        }
    finally:
        db.close()


def run_g4() -> Dict[str, Any]:
    # 1. Monotonic SenderPermit exact >= deadline cutoff
    mono = [100.0]
    permit = SenderPermit.issue(principal_id=954, auth_version=1, generation_id="g-perm", generation_epoch=1, ttl_seconds=5.0, monotonic_fn=lambda: mono[0])
    permit.check(now_monotonic=104.999)
    for boundary in (105.0, 105.5):
        try:
            permit.check(now_monotonic=boundary)
            raise AssertionError(f"expected SenderPermitCutoffError at {boundary}")
        except SenderPermitCutoffError:
            pass

    # 2. BLOCKER-10D-01: Live -race cmd/api SSE mid-stream revocation emits ONLY persisted failed row (no synthetic event:error)
    tok_r_v1 = _mint_jwt("qa_r@example.invalid", 954, 1)
    st_r, b_r = _http_req("POST", "/api/v1/docqa/generations", token=tok_r_v1, body={"kb_id": "kb-g1", "question": "Revoke mid stream?"})
    assert st_r == 201
    gen_r_id = b_r["data"]["generation_id"]

    st_done, b_done = _http_req("POST", "/api/v1/docqa/generations", token=tok_r_v1, body={"kb_id": "kb-g1", "question": "Completed before revoke?"})
    assert st_done == 201
    gen_done_id = b_done["data"]["generation_id"]

    db = SessionLocal()
    try:
        cd = claim_generation(db, generation_id=gen_done_id, worker_id="w-done")
        append_stream_event_fenced(db, generation_id=gen_done_id, expected_epoch=cd["generation_epoch"], worker_id="w-done", kind="started", payload={"ok": True})
        complete_generation_fenced(db, generation_id=gen_done_id, expected_epoch=cd["generation_epoch"], worker_id="w-done", final_answer="DONE_SAFE")

        cr = claim_generation(db, generation_id=gen_r_id, worker_id="w-rev")
        ep_r = cr["generation_epoch"]
        append_stream_event_fenced(db, generation_id=gen_r_id, expected_epoch=ep_r, worker_id="w-rev", kind="started", payload={"step": 1})
        append_stream_event_fenced(db, generation_id=gen_r_id, expected_epoch=ep_r, worker_id="w-rev", kind="text_delta", payload={"delta": "SAFE_1"})

        def _bump_av_mid_sse():
            def _bg():
                time.sleep(0.12)
                d2 = SessionLocal()
                try:
                    d2.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 954"))
                    d2.commit()
                finally:
                    d2.close()
            threading.Thread(target=_bg, daemon=True).start()

        st_sse, evs_sse = _read_sse_events(f"/api/v1/docqa/generations/{gen_r_id}/events", tok_r_v1, on_first_event=_bump_av_mid_sse)
        assert st_sse == 200
        sse_kinds = [ev.get("event") for ev in evs_sse]
        sse_ids = [ev.get("id") for ev in evs_sse]
        assert sse_kinds == ["started", "text_delta", "failed"], f"BLOCKER-10D-01 expected persisted ['started','text_delta','failed'], got {evs_sse}"
        assert sse_ids == [1, 2, 3], f"BLOCKER-10D-01 expected monotonic ids [1,2,3], got {sse_ids}"
        assert "error" not in sse_kinds
        assert evs_sse[-1]["data"].get("error_code") == "AUTHORIZATION_REVOKED"

        row_r = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == gen_r_id).one()
        assert row_r.state == "failed" and row_r.error_code == "AUTHORIZATION_REVOKED"
        evs_db = db.query(DocQAStreamEvent).filter(DocQAStreamEvent.generation_id == gen_r_id).order_by(DocQAStreamEvent.seq.asc()).all()
        assert [(e.seq, e.kind) for e in evs_db] == [(1, "started"), (2, "text_delta"), (3, "failed")]

        # Quarantine tail check
        st_q, b_q = _http_req("POST", "/api/v1/docqa/generations", token=_mint_jwt("qa_r@example.invalid", 954, 2), body={"kb_id": "kb-g1", "question": "Quarantine check?"})
        assert st_q == 201
        gq_id = b_q["data"]["generation_id"]
        cq = claim_generation(db, generation_id=gq_id, worker_id="wq")
        append_stream_event_fenced(db, generation_id=gq_id, expected_epoch=cq["generation_epoch"], worker_id="wq", kind="started", payload={"s": 1})
        append_stream_event_fenced(db, generation_id=gq_id, expected_epoch=cq["generation_epoch"], worker_id="wq", kind="text_delta", payload={"delta": "TAIL_LEAK"})
        db.execute(text("UPDATE admin_users SET auth_version = 3 WHERE id = 954"))
        db.commit()
        terminated = terminate_revoked_generation(db, principal_id=954, generation_id=gq_id, quarantine_after_seq=1)
        assert gq_id in terminated
        tail_ev = db.query(DocQAStreamEvent).filter(DocQAStreamEvent.generation_id == gq_id, DocQAStreamEvent.seq == 2).one()
        assert tail_ev.quarantined is True

        # Completed-before-revocation stays completed, while replay returns 401 TOKEN_REVOKED
        row_done = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == gen_done_id).one()
        assert row_done.state == "completed"
        st_done_replay, _ = _http_req("GET", f"/api/v1/docqa/generations/{gen_done_id}/events", token=tok_r_v1)
        assert st_done_replay == 401

        # 3. BLOCKER-10D-02 Part A: Direct Python cancel_generation on untouched 'running' rows (bumped av + is_active=false) + already-completed row
        g_py1 = create_or_get_generation(db, principal_id=957, expected_auth_version=1, kb_id="kb-g1", question="PyCancelAV?")
        claim_generation(db, generation_id=g_py1["generation_id"], worker_id="w-py1")
        db.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 957"))
        db.commit()
        try:
            cancel_generation(db, generation_id=g_py1["generation_id"], caller_principal_id=957, expected_auth_version=1)
            raise AssertionError("expected AuthorizationRevokedError on revoked python cancel_generation")
        except AuthorizationRevokedError:
            pass
        db.expire_all()
        row_py1 = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_py1["generation_id"]).one()
        assert row_py1.state == "failed" and row_py1.error_code == "AUTHORIZATION_REVOKED"
        evs_py1 = db.query(DocQAStreamEvent).filter(DocQAStreamEvent.generation_id == g_py1["generation_id"]).all()
        assert [(e.seq, e.kind) for e in evs_py1] == [(1, "failed")]

        # Already-completed + deactivated user 957 -> preserves completed (0 23505)
        g_py_done = create_or_get_generation(db, principal_id=957, expected_auth_version=2, kb_id="kb-g1", question="PyCancelDone?")
        c_pyd = claim_generation(db, generation_id=g_py_done["generation_id"], worker_id="w-pyd")
        complete_generation_fenced(db, generation_id=g_py_done["generation_id"], expected_epoch=c_pyd["generation_epoch"], worker_id="w-pyd", final_answer="OK")
        db.execute(text("UPDATE admin_users SET is_active = false WHERE id = 957"))
        db.commit()
        try:
            cancel_generation(db, generation_id=g_py_done["generation_id"], caller_principal_id=957, expected_auth_version=2)
            raise AssertionError("expected AuthorizationRevokedError on inactive user completed cancel_generation")
        except AuthorizationRevokedError:
            pass
        db.expire_all()
        row_pyd = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_py_done["generation_id"]).one()
        assert row_pyd.state == "completed"

        # 4. BLOCKER-10D-02 Part B: Live HTTP POST /api/v1/docqa/generations/{id}:cancel with revoked JWT on UNTOUCHED 'running' row
        tok_hcan_v1 = _mint_jwt("qa_hcan@example.invalid", 956, 1)
        st_hc, b_hc = _http_req("POST", "/api/v1/docqa/generations", token=tok_hcan_v1, body={"kb_id": "kb-g1", "question": "HTTP cancel untouched running?"})
        assert st_hc == 201
        gen_hcan_id = b_hc["data"]["generation_id"]
        claim_generation(db, generation_id=gen_hcan_id, worker_id="w-hcan")
        db.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 956"))
        db.commit()
        st_http_can, body_http_can = _http_req("POST", f"/api/v1/docqa/generations/{gen_hcan_id}:cancel", token=tok_hcan_v1)
        db.expire_all()
        row_hcan = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == gen_hcan_id).one()
        hcan_term_cnt = db.execute(text("SELECT COUNT(*) FROM docqa_stream_events WHERE generation_id = :gid AND kind IN ('completed','failed','cancelled')"), {"gid": gen_hcan_id}).scalar_one()

        return {
            "ok": True,
            "permit_boundary_cutoff": True,
            "sse_cutoff_events": sse_kinds,
            "sse_cutoff_ids": sse_ids,
            "revoked_error_code": row_r.error_code,
            "tail_quarantined": tail_ev.quarantined,
            "completed_before_revoke_preserved": row_done.state,
            "completed_replay_after_revoke_status": st_done_replay,
            "py_cancel_untouched_running_converged_state": row_py1.state,
            "py_cancel_untouched_running_error_code": row_py1.error_code,
            "py_cancel_completed_inactive_preserved": row_pyd.state,
            "http_cancel_untouched_status": st_http_can,
            "http_cancel_untouched_error_code": body_http_can.get("data", {}).get("error_code"),
            "http_cancel_untouched_db_state_after": row_hcan.state,
            "http_cancel_untouched_db_error_code_after": row_hcan.error_code,
            "http_cancel_untouched_terminal_events_after": int(hcan_term_cnt),
        }
    finally:
        db.close()


def run_g5() -> Dict[str, Any]:
    db = SessionLocal()
    try:
        # 1. Success path with ADV-9D-01 ReadSnapshot + pin release in finally
        g_ok = create_or_get_generation(db, principal_id=955, expected_auth_version=1, kb_id="kb-g5", question="G5 ok?")

        def _produce_ok(snap, permit, emit):
            assert list(snap.allowed_docs.keys()) == [("kb-g5", "doc-g5-pub")]
            emit("started", {"step": "snapshot_bound"})
            emit("text_delta", {"delta": "PUB_FACT"})
            emit("citation", {"doc_id": "doc-g5-pub"})
            return "PUB_FACT", [{"doc_id": "doc-g5-pub"}]

        res_ok = run_generation_with_read_snapshot(db, generation_id=g_ok["generation_id"], worker_id="w-g5", produce_fn=_produce_ok)
        assert res_ok["state"] == "completed"
        row_ok = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_ok["generation_id"]).one()
        manifest = json.loads(row_ok.evidence_manifest_json or "{}")
        assert [d["doc_id"] for d in manifest.get("allowed_docs", [])] == ["doc-g5-pub"]
        assert "SECRET1" not in (row_ok.evidence_manifest_json or "")
        unreleased = db.execute(text("SELECT COUNT(*) FROM publication_reader_pins WHERE released_at IS NULL")).scalar_one()
        assert int(unreleased) == 0, f"pin leak detected: {unreleased}"

        # 2. Pin expiry aborts generation cleanly and releases pin
        g_exp = create_or_get_generation(db, principal_id=955, expected_auth_version=1, kb_id="kb-g5", question="G5 expire?")

        def _produce_expire(snap, permit, emit):
            with engine.begin() as c:
                c.execute(text("UPDATE publication_reader_pins SET expires_at = clock_timestamp() - interval '2 seconds' WHERE released_at IS NULL"))
            emit("text_delta", {"delta": "NEVER"})
            return "NEVER", []

        try:
            run_generation_with_read_snapshot(db, generation_id=g_exp["generation_id"], worker_id="w-g5-exp", produce_fn=_produce_expire)
            raise AssertionError("expected SnapshotExpiredError")
        except SnapshotExpiredError:
            pass
        row_exp = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_exp["generation_id"]).one()
        assert row_exp.state == "failed" and row_exp.error_code == "SNAPSHOT_EXPIRED"
        assert int(db.execute(text("SELECT COUNT(*) FROM publication_reader_pins WHERE released_at IS NULL")).scalar_one()) == 0

        # 3. Document tombstone aborts generation cleanly and releases pin
        g_tomb = create_or_get_generation(db, principal_id=955, expected_auth_version=1, kb_id="kb-g5", question="G5 tomb?")

        def _produce_tomb(snap, permit, emit):
            with engine.begin() as c:
                c.execute(text("UPDATE knowledge_base_documents SET deleted_at = clock_timestamp(), delete_epoch = delete_epoch + 1, status = 'deleted' WHERE doc_id = 'doc-g5-pub'"))
            emit("text_delta", {"delta": "NEVER"})
            return "NEVER", []

        try:
            run_generation_with_read_snapshot(db, generation_id=g_tomb["generation_id"], worker_id="w-g5-tomb", produce_fn=_produce_tomb)
            raise AssertionError("expected DocumentTombstonedError")
        except DocumentTombstonedError:
            pass
        row_tomb = db.query(DocQAGeneration).filter(DocQAGeneration.generation_id == g_tomb["generation_id"]).one()
        assert row_tomb.state == "failed" and row_tomb.error_code == "DOCUMENT_TOMBSTONED"
        assert int(db.execute(text("SELECT COUNT(*) FROM publication_reader_pins WHERE released_at IS NULL")).scalar_one()) == 0

        return {
            "ok": True,
            "allowed_docs_manifest": [d["doc_id"] for d in manifest["allowed_docs"]],
            "pins_unreleased_after_finally": 0,
            "expire_error_code": row_exp.error_code,
            "tombstone_error_code": row_tomb.error_code,
        }
    finally:
        db.close()


def run_g6() -> Dict[str, Any]:
    p_go = subprocess.run(
        [
            GO_BIN, "test", "-race", "-count=1", "-v", "./internal/httpserver", "-run",
            "^(TestGenerationSSEMissedNotifySlowClientAndPermitCutoff|TestGenerationSSERevocationEmitsPersistedFailedNotSyntheticError)$",
        ],
        cwd=str(WT10 / "go-backend"),
        capture_output=True,
        text=True,
        check=True,
    )
    assert "PASS" in p_go.stdout and "WARNING: DATA RACE" not in (p_go.stdout + p_go.stderr)

    # ADV-10D-02 cross-language HTML escaping fingerprint parity (<>&)
    p_fp = subprocess.run(
        [GO_BIN, "test", "-race", "-count=1", "-v", "./internal/adminstore", "-run", "^TestComputeGenerationRequestFingerprintAndIdempotencyNorm$"],
        cwd=str(WT10 / "go-backend"),
        capture_output=True,
        text=True,
        check=True,
    )
    assert "PASS" in p_fp.stdout
    py_fp = compute_request_fingerprint(kb_id="kb-1", question="a < b & c > d", top_k=5, reasoning_profile="balanced", conversation_history=None)
    assert py_fp == "ee34659d3b63bfa7463dece06fc213c38470b67a5775c464a182d1f65386e093"
    return {
        "ok": True,
        "go_slow_client_and_revocation_persisted_failed_race_pass": True,
        "cross_lang_html_fingerprint_parity": py_fp,
    }


def main() -> int:
    _seed_pg_fixtures()
    report = {
        "timestamp_utc": datetime.now(timezone.utc).isoformat(),
        "g1_idempotency_regen_multikb": run_g1(),
        "g2_sse_replay_order_integrity": run_g2(),
        "g3_lease_noprog_reaper_cancel_barrier": run_g3(),
        "g4_revocation_permit_quarantine": run_g4(),
        "g5_python_read_snapshot_pin_lifecycle": run_g5(),
        "g6_slow_client_race_verification": run_g6(),
    }
    out = QA10 / "qa-live-generations-probes.json"
    out.write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print("QA10_LIVE_PROBES_ALL_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
