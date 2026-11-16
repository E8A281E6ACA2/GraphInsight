"""Live probes exclusively for scripts/test-stack.sh's disposable endpoints.

Freshness is checked before schema/seed; no shared defaults are accepted.
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request

from sqlalchemy import create_engine, inspect, text
from neo4j import GraphDatabase
from pymilvus import MilvusClient


def request(path, data=None, token="", headers=None):
    req = urllib.request.Request(os.environ["GO_BASE_URL"] + path,
        data=json.dumps(data).encode() if data is not None else None,
        headers={"Content-Type": "application/json", **({"Authorization": f"Bearer {token}"} if token else {}), **(headers or {})})
    try:
        with urllib.request.urlopen(req, timeout=10) as response:
            return response.status, json.load(response)
    except urllib.error.HTTPError as exc:
        return exc.code, json.load(exc)


def login():
    status, payload = request("/api/v1/admin/auth/login", {"username": os.environ["ADMIN_EMAIL"], "password": os.environ["ADMIN_PASSWORD"]})
    assert status == 200 and payload["code"] == 200, "login rejected"
    return payload["data"]["token"]


def main():
    assert os.environ.get("GRAPHINSIGHT_ENVIRONMENT_ID", "").startswith("gi-test-"), "test environment required"
    mode = sys.argv[1]
    if mode == "http":
        for _ in range(90):
            try:
                status, body = request("/health")
                data = body["data"]
                if status == 200 and all(data[key]["connected"] for key in ("neo4j", "python_backend", "orchestrator")):
                    print("SELF_PROOF neo4j=connected python=connected go=connected")
                    login()
                    return
            except (OSError, KeyError, ValueError):
                pass
            time.sleep(1)
        raise AssertionError("Go/Python/Neo4j did not become ready")

    engine = create_engine(os.environ["ADMIN_DATABASE_URL"])
    driver = GraphDatabase.driver(os.environ["NEO4J_URI"], auth=(os.environ["NEO4J_USER"], os.environ["NEO4J_PASSWORD"]))
    client = MilvusClient(uri=os.environ["MILVUS_URI"], timeout=15)
    try:
        with driver.session() as session:
            nodes = session.run("MATCH (n) RETURN count(n) AS n").single()["n"]
        collections = client.list_collections()
        if mode == "fresh":
            assert inspect(engine).get_table_names() == [], "PG is not empty"
            assert nodes == 0, "Neo4j is not empty"
            assert collections == [], "Milvus is not empty"
            with engine.connect() as conn:
                pg_version = conn.execute(text("SELECT version()")).scalar()
            with driver.session() as session:
                neo_version = session.run("CALL dbms.components() YIELD versions RETURN versions[0] AS version").single()["version"]
            print("SERVICE_VERSIONS " + json.dumps({"postgres": pg_version, "neo4j": neo_version,
                                                   "milvus": client.get_server_version()}))
            for key in ("MEDIA_STORAGE_PATH", "DOCUMENT_STORAGE_PATH", "PARSED_DOCUMENT_STORAGE_PATH"):
                from pathlib import Path
                assert not any(Path(os.environ[key]).iterdir()), "storage is not empty"
            print("FRESH_PROOF pg_tables=0 neo4j_nodes=0 milvus_collections=0 storage_files=0")
        elif mode == "readback":
            with engine.connect() as conn:
                jobs = conn.execute(text("SELECT id, job_type, status, trace_id FROM admin_jobs ORDER BY id")).mappings().all()
                assert jobs and all(j["status"] == "succeeded" and j["trace_id"] for j in jobs), "jobs not converged or untraceable"
                assert conn.execute(text("SELECT count(*) FROM knowledge_base_documents")).scalar() == 0, "E2E documents remain"
                traces = conn.execute(text("SELECT generation_snapshot FROM admin_qa_traces WHERE status='success'")).scalars().all()
                assert traces, "QA trace missing"
                assert all(json.loads(trace)["mode"] == "llm_success" for trace in traces), "QA degraded instead of using model HTTP fixture"
            assert nodes == 0, "E2E graph content remains after hard cleanup"
            name = os.environ["MILVUS_COLLECTION"]
            assert name in collections, "no actual Milvus collection was created"
            rows = client.query(collection_name=name, filter="", output_fields=["count(*)"], consistency_level="Strong")
            assert rows[0]["count(*)"] == 0, "E2E vector content remains"
            print("READBACK_PROOF " + json.dumps({"jobs": [dict(j) for j in jobs], "neo4j_nodes_after_e2e_cleanup": nodes,
                "milvus_collection": name, "milvus_rows_after_e2e_cleanup": 0, "documents_after_e2e_cleanup": 0}))
        else:
            raise ValueError("unknown mode")
    finally:
        client.close()
        driver.close()
        engine.dispose()


if __name__ == "__main__":
    main()
