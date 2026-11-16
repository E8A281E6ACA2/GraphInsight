"""Real Go -> PG queue -> Python -> Neo4j/Milvus reindex on disposable KB only.

Stale state is injected by fixture SQL; this is NOT a test of a chunk editing API.
The model and embedding provider is the local HTTP double.
"""
import json
import os
import time
from urllib.parse import urlencode

from sqlalchemy import create_engine, text
from neo4j import GraphDatabase
from pymilvus import MilvusClient

from check_documents_soft_delete_flow import _upload_document, _delete_document
from check_test_stack_services import login, request


def wait_job(job_id, token, kb_id):
    for _ in range(90):
        status, body = request(f"/api/v1/admin/jobs/{job_id}?" + urlencode({"kb_id": kb_id}), token=token)
        assert status == 200, "job detail rejected"
        job = body["data"]
        if job["status"] in {"succeeded", "failed", "cancelled"}:
            assert job["status"] == "succeeded", f"job failed: {job.get('error_message')}"
            assert job.get("trace_id"), "job missing trace_id"
            return job
        time.sleep(1)
    raise AssertionError("job did not converge")


def main():
    assert os.environ.get("GRAPHINSIGHT_ENVIRONMENT_ID", "").startswith("gi-test-"), "test stack required"
    base, kb_id = os.environ["GO_BASE_URL"], os.environ["E2E_KB_ID"]
    token = login()
    engine = create_engine(os.environ["ADMIN_DATABASE_URL"])
    doc = None
    try:
        doc = _upload_document(base, token, kb_id, "reindex-fixture.txt",
            b"GraphInsight reindex contract verifies knowledge base chunk projection revision alignment.")
        status, body = request("/api/graph/build", {"kb_id": kb_id, "doc_ids": [doc], "force": False},
                               token=token, headers={"X-KB-ID": kb_id})
        assert status == 200, "graph submission rejected"
        build = wait_job(body["data"]["job_id"], token, kb_id)
        with engine.begin() as conn:
            revisions = conn.execute(text("SELECT chunk_id, content_revision, content FROM chunk_revisions WHERE kb_id=:kb AND doc_id=:doc AND revision_status='current' ORDER BY chunk_id"), {"kb": kb_id, "doc": doc}).mappings().all()
            assert revisions, "build did not create current revisions"
            conn.execute(text("UPDATE chunk_revisions SET graph_status='stale', vector_status='stale' WHERE kb_id=:kb AND doc_id=:doc AND revision_status='current'"), {"kb": kb_id, "doc": doc})
        targets = [{"chunk_id": row["chunk_id"], "target_revision": row["content_revision"]} for row in revisions]
        payload = {"kb_id": kb_id, "payload": {"doc_id": doc, "targets": targets}}
        first_status, first = request("/api/v1/admin/jobs/reindex-chunks", payload, token=token, headers={"X-KB-ID": kb_id})
        assert first_status == 201, f"reindex create rejected http={first_status} code={first.get('code')}"
        job_id = first["data"]["id"]
        job = wait_job(job_id, token, kb_id)
        second_status, second = request("/api/v1/admin/jobs/reindex-chunks", payload, token=token, headers={"X-KB-ID": kb_id})
        assert second_status == 200 and second["data"]["id"] == job_id, "replay did not reuse job"
        with engine.connect() as conn:
            final = conn.execute(text("SELECT chunk_id, content_revision, graph_status, vector_status, graph_content_revision, vector_content_revision FROM chunk_revisions WHERE kb_id=:kb AND doc_id=:doc AND revision_status='current' ORDER BY chunk_id"), {"kb": kb_id, "doc": doc}).mappings().all()
            assert len(final) == len(revisions), "revision count drift"
            assert all(r["graph_status"] == r["vector_status"] == "indexed" and r["graph_content_revision"] == r["vector_content_revision"] == r["content_revision"] for r in final), "PG projections not aligned"
            count = conn.execute(text("SELECT count(*) FROM admin_jobs WHERE kb_id=:kb AND targets_hash=:hash"), {"kb": kb_id, "hash": job["targets_hash"]}).scalar()
            assert count == 1, "duplicate queued jobs"
        driver = GraphDatabase.driver(os.environ["NEO4J_URI"], auth=(os.environ["NEO4J_USER"], os.environ["NEO4J_PASSWORD"]))
        client = MilvusClient(uri=os.environ["MILVUS_URI"], timeout=15)
        try:
            collection = os.environ["MILVUS_COLLECTION"]
            from services.vector_store import content_revision_field_is_int64
            assert content_revision_field_is_int64(client, collection), "missing explicit INT64 revision"
            client.flush(collection_name=collection)
            for row in revisions:
                with driver.session() as session:
                    graph = session.run("MATCH (c:Chunk {kb_id:$kb, chunk_id:$chunk}) RETURN c.content_revision AS revision, c.text AS text", kb=kb_id, chunk=row["chunk_id"]).single()
                assert graph and graph["revision"] == row["content_revision"] and graph["text"] == row["content"], "Neo4j mismatch"
                vectors = client.query(collection_name=collection, filter=f'kb_id == "{kb_id}" and chunk_id == "{row["chunk_id"]}"', output_fields=["content_revision", "text"], consistency_level="Strong")
                assert len(vectors) == 1 and vectors[0]["content_revision"] == row["content_revision"] and vectors[0]["text"] == row["content"], "Milvus mismatch"
            print("REINDEX_LIVE_PROOF " + json.dumps({"build_job_id": build["id"], "reindex_job_id": job_id,
                "trace_id": job["trace_id"], "targets_hash": job["targets_hash"], "replay_same_id": True,
                "queued_rows": count, "aligned_chunks": len(final), "collection": collection,
                "explicit_revision_int64": True, "provider": "local deterministic HTTP double",
                "stale_source": "fixture SQL; editing API not verified"}))
        finally:
            client.close()
            driver.close()
    finally:
        if doc:
            _delete_document(base, token, kb_id, doc, purge_graph=True, soft_delete=False, dry_run=True, verify_after=True)
            _delete_document(base, token, kb_id, doc, purge_graph=True, soft_delete=False, dry_run=False, verify_after=True)
        engine.dispose()


if __name__ == "__main__":
    main()
