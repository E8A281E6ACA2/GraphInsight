#!/usr/bin/env python3
"""Offline unit suite for GI-WO-055.01..03 ReadSnapshot, GC pin blocking, §P4 Go<->Python parity, & Retrieval/DocQA gates."""
from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tempfile
from datetime import datetime, timedelta, timezone
from pathlib import Path
from unittest.mock import patch

from sqlalchemy import create_engine, text
from sqlalchemy.orm import sessionmaker


REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"
GO_BACKEND_DIR = REPO_ROOT / "go-backend"


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _setup_sqlite_env(tmpdir: str):
    db_path = Path(tmpdir) / "gi055_read_gates_unit.sqlite3"
    env_file = Path(tmpdir) / "backend.env"
    db_url = f"sqlite:///{db_path}"
    env_file.write_text(f'ADMIN_DATABASE_URL="{db_url}"\n', encoding="utf-8")
    os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
    os.environ["ADMIN_DATABASE_URL"] = db_url
    if str(BACKEND_DIR) not in sys.path:
        sys.path.insert(0, str(BACKEND_DIR))

    from admin.database import Base  # noqa: E402
    import admin.models  # noqa: F401, E402

    engine = create_engine(db_url, future=True)
    if engine.dialect.name != "sqlite":
        raise SystemExit(9)
    Base.metadata.create_all(bind=engine)
    with engine.begin() as conn:
        conn.execute(
            text(
                """
                CREATE TABLE IF NOT EXISTS chunk_revisions (
                    revision_id INTEGER PRIMARY KEY AUTOINCREMENT,
                    kb_id VARCHAR(100) NOT NULL,
                    tenant_id VARCHAR(100) NOT NULL,
                    project_id VARCHAR(100) NOT NULL,
                    doc_id VARCHAR(64) NOT NULL,
                    chunk_id VARCHAR(128) NOT NULL,
                    source_content TEXT NOT NULL,
                    source_content_hash VARCHAR(64) NOT NULL,
                    content TEXT NOT NULL,
                    content_hash VARCHAR(64) NOT NULL,
                    content_revision INTEGER NOT NULL,
                    revision_status VARCHAR(20) NOT NULL DEFAULT 'current',
                    graph_status VARCHAR(20) NOT NULL DEFAULT 'pending',
                    vector_status VARCHAR(20) NOT NULL DEFAULT 'pending',
                    graph_content_revision INTEGER NULL,
                    vector_content_revision INTEGER NULL,
                    revision_source VARCHAR(32) NOT NULL,
                    source_version VARCHAR(100) NULL,
                    parser_version VARCHAR(50) NULL,
                    edited_by INTEGER NULL,
                    edited_at DATETIME DEFAULT CURRENT_TIMESTAMP,
                    reason VARCHAR(255) NULL,
                    trace_id VARCHAR(100) NULL
                )
                """
            )
        )
        conn.execute(
            text(
                "CREATE UNIQUE INDEX IF NOT EXISTS uq_chunk_revisions_current "
                "ON chunk_revisions (kb_id, chunk_id) WHERE revision_status = 'current'"
            )
        )
    SessionMaker = sessionmaker(autocommit=False, autoflush=False, bind=engine)
    return engine, SessionMaker


def _seed_data(SessionMaker, now: datetime) -> None:
    from admin.models import AdminJob, AdminJobTarget, AdminUser, KnowledgeBase, KnowledgeBaseDocument

    db = SessionMaker()
    try:
        db.add(AdminUser(id=1, username="alice", email="alice@example.invalid", password_hash="x", is_active=True, auth_version=1))
        db.add(KnowledgeBase(id="kb-1", tenant_id="t-1", project_id="p-1", name="KB 1", status="active", storage_prefix="kb-1", created_by=1, updated_by=1))
        for doc_id, sha in (("doc-a", "a" * 64), ("doc-b", "b" * 64)):
            db.add(
                KnowledgeBaseDocument(
                    doc_id=doc_id, kb_id="kb-1", tenant_id="t-1", project_id="p-1",
                    name=f"{doc_id}.txt", relative_path=f"{doc_id}.txt", sha256=sha,
                    version=1, delete_epoch=0, status="uploaded",
                )
            )
        db.add(
            AdminJob(
                id=10, job_type="build_graph", status="running", kb_id="kb-1", tenant_id="t-1", project_id="p-1",
                requested_by=1, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False,
            )
        )
        exp = (now + timedelta(minutes=20)).replace(tzinfo=None)
        for doc_id in ("doc-a", "doc-b"):
            db.add(
                AdminJobTarget(
                    job_id=10, kb_id="kb-1", doc_id=doc_id, state="running", claim_epoch=1, attempt=1,
                    claimed_by="w-1", claim_expires_at=exp, source_version=1, delete_epoch=0,
                )
            )
        db.commit()
    finally:
        db.close()


def _resolve_go_bin() -> str:
    found = shutil.which("go")
    if found:
        return found
    cand = Path.home() / ".local" / "bin" / "go"
    if cand.exists():
        return str(cand)
    raise RuntimeError("go binary not found for F-P06 cross-runtime parity check")


def _run_go_projection_parity(input_payload: dict) -> dict:
    go_bin = _resolve_go_bin()
    env = dict(os.environ)
    env["GI_PARITY_INPUT_JSON"] = json.dumps(input_payload, ensure_ascii=False)
    proc = subprocess.run(
        [go_bin, "test", "-count=1", "-v", "-run", "^TestSourceProjectionSixBranchParityJSON$", "./internal/graph"],
        cwd=str(GO_BACKEND_DIR),
        env=env,
        capture_output=True,
        text=True,
        check=True,
    )
    for line in proc.stdout.splitlines():
        if "PARITY_RESULT_JSON=" in line:
            raw_json = line.split("PARITY_RESULT_JSON=", 1)[1].strip()
            return json.loads(raw_json)
    raise AssertionError(f"PARITY_RESULT_JSON not found in Go output:\n{proc.stdout}\n{proc.stderr}")


def _verify_cross_runtime_f_p06_parity() -> None:
    from services.graph_source_projection import project_graph_entities, project_graph_relations, project_graph_schema
    from services.read_snapshot import AllowedDocumentSnapshot, ReadSnapshot

    fact_a = {
        "kb_id": "kb-1", "document_id": "doc-20", "generation": 1, "source_fact_id": "sf-a",
        "name": "Alpha20", "type": "EntityA", "summary": "From doc-20",
        "labels": ["Alpha", "Shared"], "tags": ["t-20", "common"], "aliases": ["AliasA"],
        "properties": {"scalar": "from-20", "multi": ["m2", "m1"]},
    }
    fact_b_g2 = {
        "kb_id": "kb-1", "document_id": "doc-10", "generation": 2, "source_fact_id": "sf-b",
        "name": "Beta10", "type": "EntityB", "summary": "From doc-10",
        "labels": ["Beta", "Shared"], "tags": ["t-10", "common"], "aliases": ["AliasB"],
        "properties": {"scalar": "from-10", "multi": ["m3", "m1"]},
    }
    fact_b_secret = {
        "kb_id": "kb-1", "document_id": "doc-secret", "generation": 3, "source_fact_id": "sf-sec",
        "name": "SECRET1", "type": "B_ONLY_TYPE", "summary": "B_ONLY_SECRET",
        "labels": ["B_ONLY"], "tags": ["secret-tag"], "aliases": ["SecretAlias"],
        "properties": {"scalar": "secret"},
    }
    rel_a = {
        "kb_id": "kb-1", "document_id": "doc-20", "generation": 1, "source_fact_id": "rf-a",
        "type": "LINKS_20", "description": "Rel from 20", "tags": ["rtag-20"],
        "properties": {"weight": "1", "rel_multi": ["x2", "x1"]},
    }
    rel_b = {
        "kb_id": "kb-1", "document_id": "doc-10", "generation": 2, "source_fact_id": "rf-b",
        "type": "LINKS_10", "description": "Rel from 10", "tags": ["rtag-10"],
        "properties": {"weight": "2", "rel_multi": ["x3", "x1"]},
    }

    # Branch 5 (A + B readable across 3 reversed orderings) + poisoned global cache + hidden nodes
    orderings = [
        [fact_a, fact_b_g2, fact_b_secret],
        [fact_b_secret, fact_b_g2, fact_a],
        [fact_b_g2, fact_a, fact_b_secret],
    ]
    baseline_py = None
    for idx, sf_order in enumerate(orderings):
        entities = [
            {"id": "e-1", "kb_id": "kb-1", "global_name": "POISON_GLOBAL", "global_labels": ["POISON_LABEL"], "source_facts": sf_order},
            {"id": "e-2", "kb_id": "kb-1", "source_facts": [{"kb_id": "kb-1", "document_id": "doc-20", "generation": 1, "source_fact_id": "sf-e2", "name": "Target20", "type": "Node", "labels": ["Alpha"]}]},
            {"id": "e-hidden", "kb_id": "kb-1", "global_name": "HIDDEN", "source_facts": [fact_b_secret]},
        ]
        relations = [
            {"id": "r-1", "source": "e-1", "target": "e-2", "kb_id": "kb-1", "global_type": "POISON_REL", "source_facts": list(reversed([rel_a, rel_b])) if idx % 2 else [rel_a, rel_b]},
            {"id": "r-dangling", "source": "e-1", "target": "e-hidden", "kb_id": "kb-1", "source_facts": [rel_a]},
            {"id": "r-secret", "source": "e-1", "target": "e-2", "kb_id": "kb-1", "source_facts": [{"kb_id": "kb-1", "document_id": "doc-secret", "generation": 3, "source_fact_id": "rf-sec", "type": "SECRET_REL"}]},
        ]
        snap = ReadSnapshot(
            snapshot_id="snap-parity", reader_id="r-1", operator_id=1, expected_auth_version=1, require_auth_version=True,
            kb_ids=("kb-1",),
            allowed_docs={
                ("kb-1", "doc-20"): AllowedDocumentSnapshot("kb-1", "doc-20", 1, "m-20", "published", 0, 1, "d20", "g20", None, "ready", "skipped"),
                ("kb-1", "doc-10"): AllowedDocumentSnapshot("kb-1", "doc-10", 2, "m-10", "published", 0, 1, "d10", "g10", None, "ready", "skipped"),
            },
            pin_ids=(), manifest_pin_map={},
        )
        py_ents = project_graph_entities(entities, snap)
        py_rels = project_graph_relations(relations, snap, surviving_entity_ids={e["id"] for e in py_ents})
        py_schema = project_graph_schema(entities, relations, snap, sample_query="MATCH (n) RETURN n")
        py_norm = {"entities": py_ents, "relations": py_rels, "schema": {k: py_schema[k] for k in ("labels", "relationships", "patterns", "nodeProperties", "relProperties", "sampleQuery", "stats")}}

        go_payload = {
            "allowed": [
                {"kb_id": "kb-1", "doc_id": "doc-20", "generation": 1},
                {"kb_id": "kb-1", "doc_id": "doc-10", "generation": 2},
            ],
            "entities": entities,
            "relations": relations,
            "sample_query": "MATCH (n) RETURN n",
        }
        go_norm = _run_go_projection_parity(go_payload)
        _assert(py_norm == go_norm, f"Go<->Python F-P06 parity mismatch at perm {idx}:\nPY={py_norm}\nGO={go_norm}")
        if baseline_py is None:
            baseline_py = py_norm
        else:
            _assert(py_norm == baseline_py, f"Permutation {idx} altered deterministic tie-break")
        _assert(py_ents[0]["name"] == "Beta10" and py_ents[0]["type"] == "EntityB", f"doc-10 must win tie-break: {py_ents[0]}")
        _assert("B_ONLY" not in json.dumps(py_norm), "B_ONLY leaked into projected output")

    # Branch 6: no readable sources -> hidden, 0 counts
    empty_snap = ReadSnapshot("snap-empty", "r-1", 1, 1, True, ("kb-1",), {}, (), {})
    go_empty = _run_go_projection_parity({"allowed": [], "entities": entities, "relations": relations, "sample_query": "Q"})
    py_empty = project_graph_schema(entities, relations, empty_snap, sample_query="Q")
    _assert(py_empty["entities"] == [] and py_empty["relations"] == [] and py_empty["stats"]["nodeCount"] == 0 and py_empty["stats"]["edgeCount"] == 0, py_empty)
    _assert(go_empty["entities"] == [] and go_empty["relations"] == [] and go_empty["schema"]["stats"]["nodeCount"] == 0, go_empty)


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="gi055-unit-") as tmpdir:
        engine, SessionMaker = _setup_sqlite_env(tmpdir)
        t0 = datetime(2026, 11, 22, 12, 0, 0, tzinfo=timezone.utc)
        now_box = [t0]
        now_fn = lambda: now_box[0]  # noqa: E731
        _seed_data(SessionMaker, t0)

        from admin.models import AdminUser, KnowledgeBaseDocument
        from services.doc_qa_service import DocQAService, filter_history_by_read_snapshot
        from services.publication_service import (
            AuthorizationRevokedError,
            claim_manifest_for_gc,
            commit_publication,
            record_readability_receipt,
            stage_publication_manifest,
            write_revisions_fenced,
        )
        from services.read_snapshot import (
            AllowedDocumentSnapshot,
            DocumentTombstonedError,
            ReadSnapshot,
            SnapshotExpiredError,
            SnapshotManifestInvalidError,
            close_read_snapshot,
            open_read_snapshot,
            verify_read_snapshot_active,
        )
        from services.retrieval_orchestrator import RetrievalOrchestrator, filter_candidates_by_read_snapshot

        db = SessionMaker()
        try:
            from admin.models import AdminJob, AdminJobTarget
            # Publish doc-a gen=1 (r=1) & stage gen=2 (staging SECRET1) -> verify ReadSnapshot + GC pin blocking
            rev1 = write_revisions_fenced(
                db, kb_id="kb-1", tenant_id="t-1", project_id="p-1", doc_id="doc-a",
                job_id=10, target_claim_epoch=1, worker_id="w-1",
                expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=1,
                chunks=[{"chunk_id": "c-a1", "doc_id": "doc-a", "text": "DocA v1 grounded fact 250ms."}], now_fn=now_fn,
            )
            m1 = stage_publication_manifest(
                db, kb_id="kb-1", doc_id="doc-a", job_id=10, target_claim_epoch=1, worker_id="w-1",
                source_version=1, delete_epoch=0, expected_current_generation=0,
                chunk_revisions=rev1["revisions"], vector_namespace=None, vector_required=False,
                staging_id="st-1", now_fn=now_fn,
            )
            m1 = record_readability_receipt(
                db, manifest_id=m1.manifest_id,
                receipt={"kb_id": "kb-1", "doc_id": "doc-a", "generation": 1, "target_claim_epoch": 1, "revision_digest": m1.revision_digest,
                         "graph": {"artifact_key": m1.graph_namespace, "probe_readable": True}},
                verified_artifacts={"graph": {m1.graph_namespace}}, now_fn=now_fn,
            )
            commit_publication(
                db, manifest_id=m1.manifest_id, job_id=10, kb_id="kb-1", doc_id="doc-a",
                target_claim_epoch=1, worker_id="w-1", expected_source_version=1, expected_delete_epoch=0,
                expected_current_generation=0, expected_auth_version=1, operator_id=1,
                idempotency_key="idem-g1", retention_seconds=60, now_fn=now_fn,
            )

            # Seed job 11 for gen=2 staging (SECRET1) -> ReadSnapshot MUST pin g1 ONLY
            db.add(AdminJob(id=11, job_type="build_graph", status="running", kb_id="kb-1", tenant_id="t-1", project_id="p-1",
                            requested_by=1, requested_auth_version=1, execution_plane="user", claim_epoch=1, run_round=1, version=1, cancel_requested=False))
            db.add(AdminJobTarget(job_id=11, kb_id="kb-1", doc_id="doc-a", state="running", claim_epoch=1, attempt=1,
                                  claimed_by="w-2", claim_expires_at=(t0 + timedelta(minutes=20)).replace(tzinfo=None), source_version=1, delete_epoch=0))
            db.commit()

            rev2 = write_revisions_fenced(
                db, kb_id="kb-1", tenant_id="t-1", project_id="p-1", doc_id="doc-a",
                job_id=11, target_claim_epoch=1, worker_id="w-2",
                expected_source_version=1, expected_delete_epoch=0, expected_auth_version=1, operator_id=1,
                chunks=[{"chunk_id": "c-a1", "doc_id": "doc-a", "text": "SECRET1 staging v2"}], now_fn=now_fn,
            )
            m2_stage = stage_publication_manifest(
                db, kb_id="kb-1", doc_id="doc-a", job_id=11, target_claim_epoch=1, worker_id="w-2",
                source_version=1, delete_epoch=0, expected_current_generation=1,
                chunk_revisions=rev2["revisions"], vector_namespace=None, vector_required=False,
                staging_id="st-2-stage", now_fn=now_fn,
            )

            snap_g1 = open_read_snapshot(
                db, kb_ids=["kb-1"], doc_ids=["doc-a"], reader_id="reader-1", ttl_seconds=600,
                operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn,
            )
            _assert(snap_g1.allowed_docs[("kb-1", "doc-a")].generation == 1, "staging g2 must not replace published g1")
            _assert(snap_g1.allowed_docs[("kb-1", "doc-a")].chunk_revisions == {"c-a1": 1}, "chunk_revisions mismatch")

            # Commit g2 -> m1 retires, active snap_g1 MUST block GC, then close_read_snapshot unblocks GC
            m2_stage = record_readability_receipt(
                db, manifest_id=m2_stage.manifest_id,
                receipt={"kb_id": "kb-1", "doc_id": "doc-a", "generation": 2, "target_claim_epoch": 1, "revision_digest": m2_stage.revision_digest,
                         "graph": {"artifact_key": m2_stage.graph_namespace, "probe_readable": True}},
                verified_artifacts={"graph": {m2_stage.graph_namespace}}, now_fn=now_fn,
            )
            commit_publication(
                db, manifest_id=m2_stage.manifest_id, job_id=11, kb_id="kb-1", doc_id="doc-a",
                target_claim_epoch=1, worker_id="w-2", expected_source_version=1, expected_delete_epoch=0,
                expected_current_generation=1, expected_auth_version=1, operator_id=1,
                idempotency_key="idem-g2", retention_seconds=60, now_fn=now_fn,
            )
            verify_read_snapshot_active(db, snap_g1, now_fn=now_fn)
            _assert(snap_g1.allowed_docs[("kb-1", "doc-a")].generation == 1, "g2 commit must not mix into active g1 snapshot")

            now_box[0] = t0 + timedelta(seconds=120)
            gc_blocked = claim_manifest_for_gc(db, manifest_id=m1.manifest_id, cleaner_id="cleaner-1", now_fn=now_fn)
            _assert(not gc_blocked["claimed"], f"active reader pin must block GC: {gc_blocked}")

            # Close pin -> GC claim succeeds cleanly
            close_read_snapshot(db, snap_g1, now_fn=now_fn)
            gc_ok = claim_manifest_for_gc(db, manifest_id=m1.manifest_id, cleaner_id="cleaner-1", now_fn=now_fn)
            _assert(gc_ok["claimed"], f"released pin should allow GC claim: {gc_ok}")

            # Open expired & verify 503 SnapshotExpiredError + auth_version bump + tombstone checks
            snap_exp = open_read_snapshot(db, kb_ids=["kb-1"], doc_ids=["doc-a"], reader_id="reader-2", ttl_seconds=10, operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn)
            now_box[0] = now_box[0] + timedelta(seconds=11)
            exp_raised = False
            try:
                verify_read_snapshot_active(db, snap_exp, now_fn=now_fn)
            except SnapshotExpiredError:
                exp_raised = True
            _assert(exp_raised, "expired pin must raise SnapshotExpiredError")

            # Auth version revocation -> uncaught through DocQAService.answer (even when LLM disabled!) & deep_research
            snap_live = open_read_snapshot(db, kb_ids=["kb-1"], doc_ids=["doc-a"], reader_id="reader-3", ttl_seconds=60, operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn)
            qa = DocQAService()
            qa.enabled = False
            qa._client = None
            db.query(AdminUser).filter(AdminUser.id == 1).update({"auth_version": 2})
            db.commit()

            with patch.object(RetrievalOrchestrator, "retrieve", return_value={"items": [{"id": "c-a1", "chunk_id": "c-a1", "kb_id": "kb-1", "doc_id": "doc-a", "generation": 2, "content_revision": 2, "title": "doc-a", "text": "VALUE_NEW"}], "trace": {}}):
                auth_raised = False
                try:
                    qa.answer("What?", 3, kb_ids=["kb-1"], read_snapshot=snap_live, db=db)
                except AuthorizationRevokedError:
                    auth_raised = True
                _assert(auth_raised, "DocQAService.answer must raise AuthorizationRevokedError uncaught even before skipped_llm_not_configured")

            # Tombstone check
            db.query(AdminUser).filter(AdminUser.id == 1).update({"auth_version": 1})
            db.commit()
            verify_read_snapshot_active(db, snap_live, now_fn=now_fn)
            db.query(KnowledgeBaseDocument).filter(KnowledgeBaseDocument.kb_id == "kb-1", KnowledgeBaseDocument.doc_id == "doc-a").update({"delete_epoch": 1})
            db.commit()
            tomb_raised = False
            try:
                verify_read_snapshot_active(db, snap_live, now_fn=now_fn)
            except DocumentTombstonedError:
                tomb_raised = True
            _assert(tomb_raised, "delete_epoch change must raise DocumentTombstonedError")

            # Purged manifest invalid check
            purged_err = False
            try:
                open_read_snapshot(db, kb_ids=["kb-1"], manifest_ids=[m1.manifest_id], reader_id="reader-4", operator_id=1, expected_auth_version=1, now_fn=now_fn)
            except SnapshotManifestInvalidError:
                purged_err = True
            _assert(purged_err, "cleaning/purged manifest must raise SnapshotManifestInvalidError")

            # OV9-04: Pre-rerank + strict content_revision + recomputed entity_names + NOTE-9A-V2-01 prompt context
            snap_r2 = ReadSnapshot(
                snapshot_id="snap-r2", reader_id="r", operator_id=1, expected_auth_version=1, require_auth_version=True,
                kb_ids=("kb-1",),
                allowed_docs={("kb-1", "doc-a"): AllowedDocumentSnapshot("kb-1", "doc-a", 2, "m-2", "published", 0, 1, "d2", "g2", None, "ready", "skipped", {"c-a1": 2})},
                pin_ids=(), manifest_pin_map={},
            )
            candidates = [
                {"id": "c-a1", "chunk_id": "c-a1", "kb_id": "kb-1", "doc_id": "doc-a", "generation": 2, "content_revision": None, "text": "UNVERSIONED"},
                {"id": "c-a1", "chunk_id": "c-a1", "kb_id": "kb-1", "doc_id": "doc-a", "generation": 2, "content_revision": 1, "text": "VALUE_OLD"},
                {"id": "c-stage", "chunk_id": "c-stage", "kb_id": "kb-1", "doc_id": "doc-a", "generation": 3, "manifest_state": "staging", "content_revision": 3, "text": "SECRET1"},
                {
                    "id": "c-a1", "chunk_id": "c-a1", "kb_id": "kb-1", "doc_id": "doc-a", "generation": 2, "content_revision": 2,
                    "title": "doc-a", "text": "VALUE_NEW", "entity_names": ["CleanEnt", "B_ONLY"],
                    "graph_entities": [
                        {"id": "ge-1", "kb_id": "kb-1", "global_name": "POISON_GLOBAL_ENT", "source_facts": [
                            {"kb_id": "kb-1", "document_id": "doc-a", "generation": 2, "source_fact_id": "sf1", "name": "CleanEnt", "labels": ["Valid"]},
                            {"kb_id": "kb-1", "document_id": "doc-b", "generation": 1, "source_fact_id": "sf2", "name": "B_ONLY", "labels": ["B_ONLY_LABEL"]},
                        ]},
                        {"id": "ge-b", "kb_id": "kb-1", "source_facts": [
                            {"kb_id": "kb-1", "document_id": "doc-b", "generation": 1, "source_fact_id": "sf3", "name": "B_ONLY", "labels": ["B_ONLY_LABEL"]},
                        ]},
                    ],
                    "graph_relations": [
                        {"id": "gr-dangling", "source": "ge-1", "target": "ge-b", "kb_id": "kb-1", "source_facts": [{"kb_id": "kb-1", "document_id": "doc-a", "generation": 2, "source_fact_id": "rf1", "type": "LINKS"}]},
                    ],
                },
            ]
            filtered = filter_candidates_by_read_snapshot(candidates, snap_r2)
            _assert(len(filtered) == 1 and filtered[0]["text"] == "VALUE_NEW", f"strict r2 filter failed: {filtered}")
            _assert(filtered[0]["entity_names"] == ["CleanEnt"], f"entity_names leaked: {filtered[0]['entity_names']}")
            _assert(filtered[0]["graph_relations"] == [], f"dangling relation not stripped: {filtered[0]['graph_relations']}")

            # Verify pre-rerank filtering in RetrievalOrchestrator._retrieve_with_mode
            ro = RetrievalOrchestrator()
            rerank_seen = []
            def fake_rerank(q, items, top_k=1):
                rerank_seen.extend(items)
                return {"items": items[:top_k], "trace": {"applied": True}}

            with patch("services.retrieval_orchestrator.get_retrieval_runtime_config", return_value={"mode": "keyword", "rerank_enabled": True, "candidate_multiplier": 6, "rrf_k": 60}), \
                 patch.object(RetrievalOrchestrator, "_keyword_search", return_value=candidates), \
                 patch("services.retrieval_orchestrator.rerank_service.rerank", side_effect=fake_rerank):
                res = ro.retrieve("test", 1, kb_ids=["kb-1"], read_snapshot=snap_r2)
            _assert(len(rerank_seen) == 1 and rerank_seen[0]["text"] == "VALUE_NEW", f"rerank saw forbidden candidates: {rerank_seen}")
            _assert(len(res["items"]) == 1 and res["items"][0]["text"] == "VALUE_NEW", res)

            # Verify NOTE-9A-V2-01 LLM prompt context excludes POISON_GLOBAL_ENT / B_ONLY & backward-compatible mock without read_snapshot
            captured_prompts = []
            class FakeClient:
                class chat:
                    class completions:
                        @staticmethod
                        def create(**kw):
                            captured_prompts.append(kw["messages"])
                            class Msg: content = '{"answer":"ok","used_chunk_ids":["c-a1"]}'
                            class Ch: message = Msg()
                            class R: choices = [Ch()]; usage = None
                            return R()
            qa2 = DocQAService()
            qa2._refresh_runtime_config = lambda: None
            qa2.enabled = True
            qa2._client = FakeClient()
            with patch("services.doc_qa_service.retrieval_orchestrator.retrieve", return_value={"items": filtered, "trace": {}}) as m_ret:
                qa2.answer("Check?", 3, kb_ids=["kb-1"], read_snapshot=snap_r2)
                _assert("read_snapshot" in m_ret.call_args.kwargs, "expected read_snapshot passed when provided")
                qa2.answer("Compat?", 3, kb_ids=["kb-1"])
                _assert("read_snapshot" not in m_ret.call_args.kwargs, "must omit read_snapshot kwarg when None")
            prompt_blob = json.dumps(captured_prompts[0], ensure_ascii=False)
            _assert("CleanEnt" in prompt_blob and "B_ONLY" not in prompt_blob and "POISON_GLOBAL_ENT" not in prompt_blob, prompt_blob)

            # Verify cross-runtime Go<->Python F-P06 6-branch parity
            _verify_cross_runtime_f_p06_parity()

            # Restored/epoch-bumped doc (delete_epoch=1) MUST NOT resurrect stale delete_epoch=0 manifest
            snap_stale_cur = open_read_snapshot(db, kb_ids=["kb-1"], doc_ids=["doc-a"], reader_id="reader-stale-cur", ttl_seconds=60, operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn)
            _assert(snap_stale_cur.allowed_docs == {} and len(snap_stale_cur.pin_ids) == 0, f"stale manifest resurrected on current read: {snap_stale_cur}")
            stale_rep_err = False
            try:
                open_read_snapshot(db, kb_ids=["kb-1"], manifest_ids=[m2_stage.manifest_id], reader_id="reader-stale-rep", ttl_seconds=60, operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn)
            except SnapshotManifestInvalidError:
                stale_rep_err = True
            _assert(stale_rep_err, "stale delete_epoch=0 manifest replay must raise SnapshotManifestInvalidError")

            # Reset delete_epoch back to 0 so deep_research verifies SnapshotExpiredError specifically
            db.query(KnowledgeBaseDocument).filter(KnowledgeBaseDocument.kb_id == "kb-1", KnowledgeBaseDocument.doc_id == "doc-a").update({"delete_epoch": 0})
            db.commit()
            deep_exp = False
            snap_exp_live_doc = open_read_snapshot(db, kb_ids=["kb-1"], doc_ids=["doc-a"], reader_id="reader-deep-exp", ttl_seconds=5, operator_id=1, expected_auth_version=1, require_auth_version=True, now_fn=now_fn)
            now_box[0] = now_box[0] + timedelta(seconds=10)
            with patch("services.doc_qa_service.retrieval_orchestrator.retrieve", return_value={"items": filtered, "trace": {}}):
                try:
                    qa2.deep_research("Deep?", 3, kb_ids=["kb-1"], read_snapshot=snap_exp_live_doc, snapshot_verifier=lambda s: verify_read_snapshot_active(db, s, now_fn=now_fn))
                except SnapshotExpiredError:
                    deep_exp = True
            _assert(deep_exp, "deep_research must raise SnapshotExpiredError uncaught")

            class BoomClient:
                class chat:
                    class completions:
                        @staticmethod
                        def create(**kw):
                            raise RuntimeError("transient llm fail")
            qa3 = DocQAService()
            qa3._refresh_runtime_config = lambda: None
            qa3.enabled = True
            qa3._client = BoomClient()
            revoked_calls = [0]
            def fake_verifier_mid(_snap):
                revoked_calls[0] += 1
                if revoked_calls[0] >= 2:
                    raise AuthorizationRevokedError("revoked mid-request")
            post_fail = False
            with patch("services.doc_qa_service.retrieval_orchestrator.retrieve", return_value={"items": filtered, "trace": {}}):
                try:
                    qa3.answer("Fallback blocked?", 3, kb_ids=["kb-1"], read_snapshot=snap_r2, snapshot_verifier=fake_verifier_mid)
                except AuthorizationRevokedError:
                    post_fail = True
            _assert(post_fail, "fallback answer after LLM failure must still fail closed on mid-request revocation")

            print("READ_GATES_AND_PROJECTION_UNIT_OK")
            return 0
        finally:
            db.close()


if __name__ == "__main__":
    raise SystemExit(main())
