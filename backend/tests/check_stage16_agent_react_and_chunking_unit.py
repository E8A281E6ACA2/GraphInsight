#!/usr/bin/env python3
"""Stage 16 unit suite: ReAct 10 tools, ReadSnapshot, ADV-16A-02 cancel/revocation, B09+B11, parser router, web search SSRF."""
from __future__ import annotations

import json
import socket
import sys
import tempfile
from pathlib import Path
from types import SimpleNamespace

from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker


BACKEND_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(BACKEND_ROOT))

from admin.migrate_parent_child_chunks import _run as migrate_parent_child  # noqa: E402
from admin.models import Base  # noqa: E402
from services.agent_react_engine import (  # noqa: E402
    ALLOWED_AGENT_TOOLS,
    AgentDecision,
    AgentExecuteRequest,
    AgentTemplateError,
    AgentToolValidationError,
    ReActAgentEngine,
    render_safe_prompt_template,
    validate_enabled_tools,
    validate_iteration_budget,
)
from services.chunk_revision_lifecycle import (  # noqa: E402
    AppendWithExactOverlap,
    ParentChildSplitter,
    generate_chunk_questions_heuristic_or_llm,
    write_parent_child_revisions_on_connection,
)
from services.document_parser import (  # noqa: E402
    DocumentParserManager,
    ParsedDocument,
    StoragePolicyError,
    resolve_parser_for_path,
    validate_storage_provider_policy,
)
from services.read_snapshot import AllowedDocumentSnapshot, ReadSnapshot  # noqa: E402
from services.web_search_service import (  # noqa: E402
    WebSearchSSRFError,
    WebSearchService,
    sanitize_search_snippet,
    validate_web_search_url,
)


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _check_zero_admin_imports() -> None:
    for rel in (
        "api/routes/agent_internal.py",
        "services/agent_react_engine.py",
        "services/web_search_service.py",
    ):
        src = (BACKEND_ROOT / rel).read_text(encoding="utf-8")
        _assert("admin." not in src and "from admin" not in src and "import admin" not in src, f"forbidden admin import in {rel}")


def _check_prompt_interpolation_and_validation() -> None:
    rendered = render_safe_prompt_template(
        "Q={{question}} KBs={{kb_ids}} Date={{current_date}}",
        question="What is {{kb_ids}}?",
        kb_ids=["kb-1", "kb-2"],
    )
    _assert("Q=What is {{kb_ids}}? KBs=kb-1, kb-2" in rendered, rendered)

    for bad in (
        "{{__class__}}",
        "{% for x in a %}{% endfor %}",
        "${HOME}",
        "eval(1+1)",
        "{{unknown_var}}",
    ):
        raised = False
        try:
            render_safe_prompt_template(bad, question="q", kb_ids=["kb-1"])
        except AgentTemplateError:
            raised = True
        _assert(raised, f"expected AgentTemplateError for {bad!r}")

    _assert(len(ALLOWED_AGENT_TOOLS) == 10, ALLOWED_AGENT_TOOLS)
    _assert(validate_enabled_tools(["search_kb", "search_kb", "think"]) == ["search_kb", "think"], "dedup tools")
    for invalid_iter in (0, -1, 13):
        raised = False
        try:
            validate_iteration_budget(invalid_iter)
        except AgentToolValidationError:
            raised = True
        _assert(raised, f"expected invalid max_iterations={invalid_iter}")


def _check_all_10_react_tools_and_snapshot_tombstones() -> None:
    snapshot_events = {"opened": 0, "closed": 0}

    def fake_open(db, *, kb_ids, doc_ids=None, reader_id="", **kwargs):
        snapshot_events["opened"] += 1
        return ReadSnapshot(
            snapshot_id="snap-1",
            reader_id=reader_id,
            operator_id=1,
            expected_auth_version=1,
            require_auth_version=True,
            kb_ids=tuple(kb_ids),
            allowed_docs={
                ("kb-1", "doc-live"): AllowedDocumentSnapshot(
                    kb_id="kb-1",
                    doc_id="doc-live",
                    generation=2,
                    manifest_id="man-1",
                    manifest_state="active",
                    delete_epoch=0,
                    source_version=1,
                    revision_digest="sha256:abc",
                    graph_namespace="kb-1",
                    vector_namespace="kb-1",
                    graph_status="ready",
                    vector_status="ready",
                    chunk_revisions={"doc-live::p0": 1},
                )
            },
            pin_ids=("pin-1",),
            manifest_pin_map={"kb-1": "man-1"},
        )

    def fake_close(db, snapshot):
        snapshot_events["closed"] += 1
        return 1

    def fake_retriever(query, top_k, *, kb_ids, document_ids=None, read_snapshot=None):
        # Include one tombstoned doc that MUST be filtered out by ReadSnapshot
        return {
            "results": [
                {"kb_id": "kb-1", "doc_id": "doc-live", "chunk_id": "c1", "content": "live fact", "generation": 2},
                {"kb_id": "kb-1", "doc_id": "doc-tombstoned", "chunk_id": "c2", "content": "leaked tombstoned", "generation": 1},
            ]
        }

    def fake_graph(cypher, params, snapshot):
        return [
            {"kb_id": "kb-1", "doc_id": "doc-live", "node": "Wheat"},
            {"kb_id": "kb-1", "doc_id": "doc-tombstoned", "node": "DeletedDocNode"},
        ]

    def fake_nl2cypher(nl, kb_ids, snapshot):
        return {"cypher": "MATCH (n {kb_id: 'kb-1'}) RETURN n LIMIT 5"}

    def fake_web_search(query, **kwargs):
        return [{"title": "Example", "url": "https://example.org", "snippet": "Public search snippet"}]

    # Run 9 tools then final answer
    step_plan = [
        AgentDecision(thought="plan first", action="plan", action_input={"steps": ["s1", "s2"]}),
        AgentDecision(thought="think", action="think", action_input={"thought": "check history"}),
        AgentDecision(thought="history", action="review_history", action_input={"limit": 2}),
        AgentDecision(thought="list", action="list_docs", action_input={}),
        AgentDecision(thought="search", action="search_kb", action_input={"query": "wheat", "top_k": 5}),
        AgentDecision(thought="read", action="read_doc", action_input={"kb_id": "kb-1", "doc_id": "doc-live"}),
        AgentDecision(thought="graph", action="query_graph", action_input={"cypher": "MATCH (n) RETURN n LIMIT 5"}),
        AgentDecision(thought="nl2c", action="nl2cypher", action_input={"query": "find wheat"}),
        AgentDecision(thought="web", action="web_search", action_input={"query": "wheat"}),
        AgentDecision(thought="done", final_answer="Grounded answer from live doc."),
    ]
    idx = {"i": 0}

    def planner(ctx):
        dec = step_plan[idx["i"]]
        idx["i"] += 1
        return dec

    engine = ReActAgentEngine(
        planner=planner,
        retriever=fake_retriever,
        graph_runner=fake_graph,
        nl2cypher_runner=fake_nl2cypher,
        web_search_runner=fake_web_search,
        snapshot_opener=fake_open,
        snapshot_closer=fake_close,
    )
    res = engine.execute(
        AgentExecuteRequest(
            question="Tell me about wheat",
            kb_ids=["kb-1"],
            max_iterations=11,
            history=[{"role": "user", "content": "prior turn"}],
        )
    )
    _assert(res.status == "completed", res)
    _assert(res.answer == "Grounded answer from live doc.", res.answer)
    # 5 snapshot-protected tools: list_docs, search_kb, read_doc, query_graph, nl2cypher
    _assert(snapshot_events["opened"] == 5 and snapshot_events["closed"] == 5, snapshot_events)
    # Ensure tombstoned doc never entered citations or observations
    serialized = json.dumps(res.to_dict(), ensure_ascii=False)
    _assert("doc-tombstoned" not in serialized, serialized)
    _assert(not any(f["kind"] == "tool_error" for f in res.trace), res.trace)
    # Verify monotonic trace steps
    steps = [f["step"] for f in res.trace]
    _assert(steps == list(range(1, len(steps) + 1)), steps)

    # Test ask_user tool terminates cleanly with awaiting_user=True
    ask_engine = ReActAgentEngine(
        planner=lambda ctx: AgentDecision(
            thought="need clarification",
            action="ask_user",
            action_input={"question": "Which crop season?", "options": ["Spring", "Winter"]},
        )
    )
    ask_res = ask_engine.execute(AgentExecuteRequest(question="Crop?", kb_ids=["kb-1"], max_iterations=4))
    _assert(ask_res.status == "awaiting_user" and ask_res.awaiting_user is True, ask_res)
    _assert(ask_res.model_calls == 1, ask_res.model_calls)


def _check_adv_16a_02_cancel_and_auth_revocation() -> None:
    engine_db = create_engine("sqlite:///:memory:", future=True)
    with engine_db.begin() as conn:
        conn.execute(text("CREATE TABLE admin_users (id INTEGER PRIMARY KEY, is_active BOOLEAN, auth_version INTEGER)"))
        conn.execute(text("CREATE TABLE docqa_generations (generation_id TEXT PRIMARY KEY, state TEXT, principal_id INTEGER, auth_version INTEGER)"))
        conn.execute(text("INSERT INTO admin_users VALUES (7, 1, 1)"))
        conn.execute(text("INSERT INTO docqa_generations VALUES ('gen-cancel', 'streaming', 7, 1)"))
    SessionLocal = sessionmaker(bind=engine_db, future=True)

    # Case A: Cancel during step 1 tool execution -> halts before step 2 planner call
    calls_a = {"planner": 0}
    with SessionLocal() as db:
        def planner_a(ctx):
            calls_a["planner"] += 1
            if calls_a["planner"] == 1:
                # Simulate external :cancel arriving during step 1
                db.execute(text("UPDATE docqa_generations SET state = 'cancelled' WHERE generation_id = 'gen-cancel'"))
                db.commit()
                return AgentDecision(thought="step1", action="think", action_input={"note": "working"})
            return AgentDecision(thought="step2 should never run", final_answer="nope")

        eng = ReActAgentEngine(planner=planner_a)
        res_cancel = eng.execute(
            AgentExecuteRequest(
                question="q",
                kb_ids=["kb-1"],
                generation_id="gen-cancel",
                principal_id=7,
                expected_auth_version=1,
                max_iterations=5,
            ),
            db=db,
        )
        _assert(res_cancel.status == "cancelled", res_cancel)
        _assert(calls_a["planner"] == 1, f"planner should halt after step 1, got {calls_a['planner']}")

    # Case B: auth_version bumped -> halts immediately with revoked
    with SessionLocal() as db:
        db.execute(text("UPDATE docqa_generations SET state = 'streaming' WHERE generation_id = 'gen-cancel'"))
        db.execute(text("UPDATE admin_users SET auth_version = 2 WHERE id = 7"))
        db.commit()
        calls_b = {"planner": 0}
        eng_b = ReActAgentEngine(planner=lambda ctx: (calls_b.__setitem__("planner", calls_b["planner"] + 1) or AgentDecision(final_answer="x")))
        res_rev = eng_b.execute(
            AgentExecuteRequest(
                question="q",
                kb_ids=["kb-1"],
                generation_id="gen-cancel",
                principal_id=7,
                expected_auth_version=1,
                max_iterations=5,
            ),
            db=db,
        )
        _assert(res_rev.status == "revoked", res_rev)
        _assert(calls_b["planner"] == 0, f"planner should not run once auth_version revoked, got {calls_b['planner']}")


def _check_b11_parent_child_and_questions() -> None:
    _assert(AppendWithExactOverlap("Hello 小麦", "小麦 is wheat🌾", 10) == "Hello 小麦 is wheat🌾", "unicode overlap")
    _assert(AppendWithExactOverlap("", "abc", 5) == "abc", "empty prev")
    _assert(AppendWithExactOverlap("abc", "", 5) == "abc", "empty next")
    _assert(AppendWithExactOverlap("abcdef", "defxyz", 0) == "abcdefdefxyz", "zero overlap")
    _assert(AppendWithExactOverlap("abcdef", "defxyz", -3) == "abcdefdefxyz", "negative overlap")
    _assert(AppendWithExactOverlap("abcdef", "cdef", 10) == "abcdef", "full containment")
    _assert(AppendWithExactOverlap("abc", "xyz", 10) == "abcxyz", "disjoint")

    splitter = ParentChildSplitter(parent_chunk_size=120, child_chunk_size=50, child_overlap=10)
    sample = "Wheat disease management. " * 12
    chunks = splitter.split(sample, doc_id="doc-99")
    parents = [c for c in chunks if c["chunk_level"] == "parent"]
    children = [c for c in chunks if c["chunk_level"] == "child"]
    _assert(len(parents) >= 2 and len(children) >= 4, (len(parents), len(children)))
    parent_ids = {p["chunk_id"] for p in parents}
    _assert(all(c["parent_chunk_id"] in parent_ids for c in children), children)

    qs = generate_chunk_questions_heuristic_or_llm("试验在贵州进行。土壤类型为黄泥土。", llm_callable=lambda _: (_ for _ in ()).throw(RuntimeError("llm down")))
    _assert(len(qs) >= 1, qs)

    with tempfile.TemporaryDirectory() as tmp:
        db_path = Path(tmp) / "pc.db"
        import subprocess, os
        env_file = Path(tmp) / "empty.env"
        env_file.write_text("", encoding="utf-8")
        env = os.environ.copy()
        env["ADMIN_DATABASE_URL"] = f"sqlite:///{db_path}"
        env["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
        subprocess.run([sys.executable, str(BACKEND_ROOT / "admin" / "migrate_chunk_revisions.py"), "--action", "migrate"], env=env, check=True)
        engine = create_engine(f"sqlite:///{db_path}", future=True)
        if engine.dialect.name != "sqlite":
            raise SystemExit(9)
        migrate_parent_child(engine, "migrate")
        engine2 = engine
        with engine2.begin() as conn:
            out = write_parent_child_revisions_on_connection(
                conn,
                kb_id="kb-1",
                tenant_id="t1",
                project_id="p1",
                doc_id="doc-99",
                chunks=chunks,
            )
            _assert(len(out["inserted"]) == len(chunks), out)
            rows = conn.execute(
                text("SELECT chunk_level, parent_chunk_id, generated_questions_json FROM chunk_revisions WHERE doc_id = 'doc-99'")
            ).fetchall()
            _assert(any(r[0] == "parent" and r[1] is None for r in rows), rows)
            _assert(any(r[0] == "child" and r[1] in parent_ids and len(json.loads(r[2])) >= 1 for r in rows), rows)
        engine.dispose()


def _check_b09_and_parser_router() -> None:
    _assert(validate_storage_provider_policy("s3", "kb/docs/") == ("s3", "kb/docs"), "s3 valid")
    _assert(validate_storage_provider_policy("minio", "./uploads/pdf") == ("minio", "uploads/pdf"), "minio valid")
    for bad_args in (
        ("gcs", "kb"),
        ("local", "../etc/passwd"),
        ("local", "/var/data"),
        ("s3", "C:\\temp"),
    ):
        raised = False
        try:
            validate_storage_provider_policy(*bad_args)
        except StoragePolicyError:
            raised = True
        _assert(raised, f"expected StoragePolicyError for {bad_args}")

    _assert(resolve_parser_for_path(Path("a.pdf")) == "mineru", "pdf")
    _assert(resolve_parser_for_path(Path("b.docx")) == "docreader", "docx")
    _assert(resolve_parser_for_path(Path("c.md")) == "markitdown", "md")
    _assert(resolve_parser_for_path(Path("d.png")) == "vlm_ocr", "png")
    _assert(resolve_parser_for_path(Path("e.mp3")) == "asr", "mp3")
    _assert(resolve_parser_for_path(Path("f.txt")) == "simple", "txt")

    with tempfile.TemporaryDirectory() as tmp:
        p = Path(tmp) / "note.md"
        p.write_text("# Hello Markdown", encoding="utf-8")
        mgr = DocumentParserManager({"provider": "auto", "fallback_provider": "native"})
        parsed = mgr.parse(p)
        _assert(parsed.parser_provider == "native", parsed.parser_provider)
        _assert("Hello Markdown" in parsed.text, parsed.text)


def _check_web_search_ssrf_and_sanitization() -> None:
    def _fake_resolver(host, *_args, **_kwargs):
        mapping = {
            "localhost": "127.0.0.1",
            "metadata.google.internal": "169.254.169.254",
            "cgnat.test": "100.64.1.10",
            "ipv6local.test": "::1",
            "public.example": "93.184.216.34",
        }
        ip = mapping.get(host, "10.0.0.5")
        fam = socket.AF_INET6 if ":" in ip else socket.AF_INET
        return [(fam, socket.SOCK_STREAM, 6, "", (ip, 443, 0, 0) if fam == socket.AF_INET6 else (ip, 443))]

    for blocked in (
        "http://localhost:8080/search",
        "http://127.0.0.1/search",
        "http://metadata.google.internal/computeMetadata/v1/",
        "https://cgnat.test/api",
        "https://ipv6local.test/api",
        "ftp://public.example/file",
    ):
        raised = False
        try:
            validate_web_search_url(blocked, resolver=_fake_resolver)
        except WebSearchSSRFError:
            raised = True
        _assert(raised, f"expected SSRF rejection for {blocked}")

    ok_url = validate_web_search_url("https://public.example/search", resolver=_fake_resolver)
    _assert(ok_url == "https://public.example/search", ok_url)

    clean = sanitize_search_snippet("<script>alert(1)</script><b>Safe</b>   text")
    _assert("script" not in clean.lower() and "alert" not in clean.lower() and "Safe text" in clean, clean)

    class _FakeResp:
        def raise_for_status(self):
            return None

        def json(self):
            return {
                "results": [
                    {"title": f"<b>T{i}</b>", "url": f"https://public.example/{i}", "content": f"<script>x()</script>Body {i}"}
                    for i in range(15)
                ]
            }

    class _FakeHTTP:
        def get(self, url, **kwargs):
            _assert(kwargs["timeout"] <= 10.0, kwargs["timeout"])
            return _FakeResp()

    svc = WebSearchService()
    hits = svc.search(
        "wheat",
        provider_type="searxng",
        base_url="https://public.example/search",
        max_results=99,
        timeout_seconds=99.0,
        http_client=_FakeHTTP(),
        resolver=_fake_resolver,
    )
    _assert(len(hits) == 10, len(hits))
    _assert("script" not in hits[0].snippet.lower(), hits[0].snippet)


def main() -> int:
    _check_zero_admin_imports()
    _check_prompt_interpolation_and_validation()
    _check_all_10_react_tools_and_snapshot_tombstones()
    _check_adv_16a_02_cancel_and_auth_revocation()
    _check_b11_parent_child_and_questions()
    _check_b09_and_parser_router()
    _check_web_search_ssrf_and_sanitization()
    print("STAGE16_AGENT_REACT_AND_CHUNKING_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
