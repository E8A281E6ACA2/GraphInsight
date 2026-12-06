#!/usr/bin/env python3
"""Static guard for Python runtime config boundary."""
from __future__ import annotations

import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))


def _source(path: str) -> str:
    return (ROOT / path).read_text(encoding="utf-8")


def _assert(condition: bool, message: str) -> None:
    if not condition:
        raise AssertionError(message)


def _check_empty_runtime_values_do_not_shadow_defaults() -> None:
    import services.runtime_config as runtime_config

    original_loader = runtime_config._load_category
    original_registered_parsers = runtime_config.get_registered_parser_engines
    original_mineru_base_url = runtime_config.settings.mineru_base_url
    original_milvus_uri = runtime_config.settings.milvus_uri
    original_neo4j_uri = runtime_config.settings.neo4j_uri
    try:
        runtime_config.settings.mineru_base_url = "http://mineru.default"
        runtime_config.settings.milvus_uri = "http://milvus.default:19530"
        runtime_config.settings.neo4j_uri = "bolt://neo4j.default:7687"
        runtime_config.get_registered_parser_engines = lambda: []

        def fake_loader(category: str) -> dict[str, str]:
            if category == "document_parser":
                return {"base_url": "", "endpoint_path": "", "file_field": "", "parse_mode": "", "output_format": ""}
            if category == "vector_store":
                return {"uri": "", "collection": "", "metric_type": "", "index_type": ""}
            if category == "neo4j":
                return {"uri": "", "user": "", "password": "", "database": ""}
            return {}

        runtime_config._load_category = fake_loader
        parser_cfg = runtime_config.get_document_parser_runtime_config()
        vector_cfg = runtime_config.get_vector_store_runtime_config()
        neo4j_cfg = runtime_config.get_neo4j_runtime_config()

        _assert(parser_cfg["base_url"] == "http://mineru.default", parser_cfg)
        _assert(parser_cfg["endpoint_path"], parser_cfg)
        _assert(vector_cfg["uri"] == "http://milvus.default:19530", vector_cfg)
        _assert(vector_cfg["collection"], vector_cfg)
        _assert(neo4j_cfg["uri"] == "bolt://neo4j.default:7687", neo4j_cfg)
        _assert(neo4j_cfg["user"], neo4j_cfg)
    finally:
        runtime_config._load_category = original_loader
        runtime_config.get_registered_parser_engines = original_registered_parsers
        runtime_config.settings.mineru_base_url = original_mineru_base_url
        runtime_config.settings.milvus_uri = original_milvus_uri
        runtime_config.settings.neo4j_uri = original_neo4j_uri


def main() -> int:
    nl2_source = _source("services/nl2cypher_service.py")
    neo4j_source = _source("services/neo4j_service.py")
    job_source = _source("admin/services/job_service.py")
    job_runtime_source = _source("services/job_runtime.py")
    qa_trace_source = _source("admin/services/qa_trace_service.py")
    monitor_source = _source("admin/services/monitor_service.py")
    docqa_route_source = _source("api/routes/doc_qa.py")
    docqa_internal_route_source = _source("api/routes/doc_qa_internal.py")
    helper_source = _source("services/runtime_config.py")
    db_helper_source = _source("services/runtime_db.py")
    config_service_source = _source("admin/services/config_service.py")

    for label, source in (
        ("nl2cypher_service", nl2_source),
        ("neo4j_service", neo4j_source),
        ("qa_trace_service", qa_trace_source),
        ("monitor_service", monitor_source),
    ):
        _assert("from admin.services.config_service import config_service" not in source, f"{label} must not import admin config_service directly")
        _assert("from .config_service import config_service" not in source, f"{label} must not import local admin config_service directly")
        _assert("from admin.database import SessionLocal" not in source, f"{label} must not own direct admin SessionLocal reads")

    _assert("from .config_service import config_service" not in job_source, "job_service build-graph defaults must not import admin config_service directly")
    _assert("from services.job_runtime import execute_job" in job_source, "job_service should delegate runnable execution to job runtime")
    _assert("DocumentGraphService" not in job_source, "job_service must not own graph execution capability directly")
    _assert("get_graph_build_runtime_defaults" not in job_source, "job_service must not own graph runtime config defaults directly")
    _assert("get_neo4j_service" not in job_source, "job_service must not own Neo4j execution directly")
    _assert("def execute_job" in job_runtime_source, "job runtime missing execute_job dispatcher")
    _assert("get_graph_build_runtime_defaults" in job_runtime_source, "job runtime should own graph build runtime defaults")

    _assert("admin.schemas.qa_traces" not in docqa_route_source, "DocQA capability route must not import admin QA trace schemas directly")
    _assert("admin.services" not in docqa_route_source, "DocQA capability route must not import admin services directly")
    _assert("record_qa_trace" in docqa_route_source, "DocQA capability route should use runtime QA trace recorder")
    _assert("admin.database" not in docqa_internal_route_source, "DocQA internal route must use runtime DB dependency adapter")
    _assert("get_runtime_db" in docqa_internal_route_source, "DocQA internal route should depend on runtime DB adapter")

    _assert(not (ROOT / "api/routes/documents.py").exists(), "retired Python documents route implementation must stay removed")

    _assert("def get_ai_runtime_config" in helper_source, "runtime_config helper missing AI runtime loader")
    _assert("def get_ai_cost_runtime_config" in helper_source, "runtime_config helper missing AI cost runtime loader")
    _assert("def get_nl2cypher_runtime_config" in helper_source, "runtime_config helper missing NL2Cypher runtime loader")
    _assert("def get_neo4j_runtime_config" in helper_source, "runtime_config helper missing Neo4j runtime loader")
    _assert("def get_document_parser_runtime_config" in helper_source, "runtime_config helper missing document parser runtime loader")
    _assert("def get_runtime_db" in db_helper_source, "runtime DB helper missing get_runtime_db")
    _assert("from admin.database import SessionLocal" in db_helper_source, "runtime DB helper should be the DB dependency adapter")
    _assert("def get_openai_config" not in config_service_source, "legacy get_openai_config must stay removed; use ai_service")
    _assert("def test_openai_connection" not in config_service_source, "legacy test_openai_connection must stay removed; use ai_service")
    _assert("def get_available_openai_models" not in config_service_source, "legacy get_available_openai_models must stay removed; use ai_service model catalog")
    _check_empty_runtime_values_do_not_shadow_defaults()

    import base64
    import hashlib
    import os
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM
    import services.runtime_config as rc_mod

    orig_loader_2 = rc_mod._load_category
    orig_reg_2 = rc_mod.get_registered_default_model
    orig_parsers_2 = rc_mod.get_registered_parser_engines
    orig_secret = os.environ.get("ADMIN_SECRET_KEY")
    try:
        rc_mod._load_category = lambda _cat: {}
        rc_mod.get_registered_default_model = lambda cat: (
            {"provider": "openai_compatible", "base_url": "https://reg.example/v1", "model_name": "gpt-6.1-sol", "api_key": "sk-reg"}
            if cat == "llm"
            else {"provider": "openai", "base_url": "https://reg.example/v1", "model_name": "emb-reg", "api_key": "sk-emb"}
            if cat == "embedding"
            else None
        )
        rc_mod.get_registered_parser_engines = lambda: [
            {
                "engine_uid": "pe-paddle-default",
                "name": "PaddleOCR Cloud",
                "provider": "paddleocr_vl",
                "deployment_mode": "cloud_api",
                "base_url": "https://paddle.example.com",
                "endpoint_path": "/layout-parsing",
                "api_key": "tok-paddle-123",
                "timeout_seconds": 90,
                "supported_extensions": [".pdf", ".png"],
                "fallback_policy": "strict_fail",
                "is_default": True,
                "priority": 100,
            }
        ]
        ai_cfg = rc_mod.get_ai_runtime_config()
        emb_cfg = rc_mod.get_embedding_runtime_config()
        parser_cfg = rc_mod.get_document_parser_runtime_config()
        _assert(ai_cfg["model"] == "gpt-6.1-sol" and ai_cfg["base_url"] == "https://reg.example/v1", ai_cfg)
        _assert(emb_cfg["model"] == "emb-reg", emb_cfg)
        _assert(parser_cfg["provider"] == "paddleocr_vl", parser_cfg)
        _assert(parser_cfg["fallback_provider"] == "none", parser_cfg)
        _assert(parser_cfg["adapters"]["paddleocr_vl"]["base_url"] == "https://paddle.example.com", parser_cfg)
        _assert(parser_cfg["adapters"]["paddleocr_vl"]["api_key"] == "tok-paddle-123", parser_cfg)

        os.environ["ADMIN_SECRET_KEY"] = "unit-test-admin-secret"
        key = hashlib.sha256(b"graphinsight:model-registry:aead:v1:unit-test-admin-secret").digest()
        nonce = b"123456789012"
        cipher = AESGCM(key).encrypt(nonce, b"super-minio-secret", None)
        go_enc_token = "enc:enc:v1:" + base64.urlsafe_b64encode(nonce + cipher).decode("ascii").rstrip("=")
        rc_mod._load_category = lambda cat: (
            {
                "active_provider": "minio",
                "endpoint": "http://127.0.0.1:9000",
                "bucket": "gi-bucket",
                "prefix": "data",
                "access_key_id": "minioadmin",
                "secret_access_key": go_enc_token,
                "use_ssl": "false",
                "path_style": "true",
            }
            if cat == "storage"
            else {}
        )
        storage_cfg = rc_mod.get_storage_runtime_config()
        _assert(storage_cfg["enabled"] is True, storage_cfg)
        _assert(storage_cfg["secret_access_key"] == "super-minio-secret", storage_cfg)

        rc_mod._load_category = lambda cat: (
            {"active_provider": "s3", "endpoint": "https://s3.example", "bucket": "b", "secret_access_key": "enc:enc:v1:corrupted"}
            if cat == "storage"
            else {}
        )
        bad_storage_cfg = rc_mod.get_storage_runtime_config()
        _assert(bad_storage_cfg["secret_access_key"] == "", bad_storage_cfg)
    finally:
        rc_mod._load_category = orig_loader_2
        rc_mod.get_registered_default_model = orig_reg_2
        rc_mod.get_registered_parser_engines = orig_parsers_2
        if orig_secret is None:
            os.environ.pop("ADMIN_SECRET_KEY", None)
        else:
            os.environ["ADMIN_SECRET_KEY"] = orig_secret

    print("RUNTIME_CONFIG_BOUNDARY_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
