"""Runtime config helpers for Python capability and worker layers."""
from __future__ import annotations

import os
from typing import Any, Dict, List, Optional

from config import get_settings


settings = get_settings()


def _load_category(category: str) -> Dict[str, str]:
    try:
        from admin.database import SessionLocal
        from admin.crud.config import config_crud

        db = SessionLocal()
        try:
            rows = config_crud.get_by_category(db, category)
            result: Dict[str, str] = {}
            for row in rows:
                key = str(getattr(row, "key", "") or "").strip()
                if key:
                    result[key] = str(getattr(row, "value", "") or "")
            return result
        finally:
            db.close()
    except Exception:
        return {}


def _to_bool(value: Any, default: bool) -> bool:
    if isinstance(value, bool):
        return value
    if value is None:
        return default
    if isinstance(value, (int, float)):
        return bool(value)
    return str(value).strip().lower() in {"1", "true", "yes", "on"}


def _to_int(value: Any, default: int) -> int:
    try:
        return int(value)
    except Exception:
        return default


def _to_str_list(value: Any, default: Any) -> List[str]:
    """把配置值规范成字符串名单（支持 list / 逗号分隔字符串）；空值回落 default。"""
    if value is None or (isinstance(value, str) and not value.strip()):
        value = default
    if isinstance(value, str):
        return [item.strip() for item in value.split(",") if item.strip()]
    if isinstance(value, (list, tuple, set)):
        return [str(item).strip() for item in value if str(item).strip()]
    return []


def _to_float(value: Any, default: float) -> float:
    try:
        return float(value)
    except Exception:
        return default


def _first_non_empty(*values: Any) -> str:
    for value in values:
        text = str(value or "").strip()
        if text:
            return text
    return ""


def get_ai_runtime_config() -> Dict[str, Any]:
    loaded = _load_category("ai_service")
    registered = get_registered_default_model("llm") or {}
    api_key = _first_non_empty(loaded.get("api_key"), registered.get("api_key"), settings.llm_api_key, settings.openai_api_key)
    return {
        "provider": _first_non_empty(loaded.get("provider"), registered.get("provider"), os.getenv("AI_SERVICE_PROVIDER"), "openai"),
        "enabled": _to_bool(loaded.get("enabled"), True),
        "base_url": _first_non_empty(loaded.get("base_url"), registered.get("base_url"), settings.llm_base_url, os.getenv("OPENAI_BASE_URL")),
        "api_key": api_key,
        "model": _first_non_empty(loaded.get("model"), registered.get("model_name"), settings.llm_qa_model, settings.llm_model, settings.openai_model),
        "temperature": _to_float(loaded.get("temperature"), settings.openai_temperature),
        "max_tokens": _to_int(loaded.get("max_tokens"), settings.openai_max_tokens),
        "docqa_reasoning_profile": loaded.get("docqa_reasoning_profile", "balanced"),
        "deep_research_reasoning_profile": loaded.get("deep_research_reasoning_profile", "deep"),
        "model_probe_reasoning_profile": loaded.get("model_probe_reasoning_profile", "fast"),
        "graph_extract_reasoning_profile": loaded.get("graph_extract_reasoning_profile", "fast"),
        "graph_extract_complex_reasoning_profile": loaded.get("graph_extract_complex_reasoning_profile", "balanced"),
    }


def get_retrieval_runtime_config() -> Dict[str, Any]:
    loaded = _load_category("retrieval")
    ai_config = get_ai_runtime_config()
    registered_rerank = get_registered_default_model("rerank") or {}
    return {
        "mode": str(loaded.get("mode", settings.docqa_retrieval_mode) or "keyword").strip().lower(),
        "rrf_k": _to_int(loaded.get("rrf_k"), settings.docqa_retrieval_rrf_k),
        "candidate_multiplier": _to_int(
            loaded.get("candidate_multiplier"),
            settings.docqa_retrieval_candidate_multiplier,
        ),
        "graph_enabled": _to_bool(loaded.get("graph_enabled"), settings.docqa_retrieval_graph_enabled),
        "rerank_enabled": _to_bool(loaded.get("rerank_enabled"), bool(registered_rerank.get("model_name"))),
        "rerank_model": _first_non_empty(loaded.get("rerank_model"), registered_rerank.get("model_name"), os.getenv("DOCQA_RERANK_MODEL")),
        "rerank_base_url": _first_non_empty(
            loaded.get("rerank_base_url"),
            registered_rerank.get("base_url"),
            os.getenv("DOCQA_RERANK_BASE_URL"),
            ai_config.get("base_url"),
            settings.llm_base_url,
        ),
        "rerank_api_key": _first_non_empty(
            loaded.get("rerank_api_key"),
            registered_rerank.get("api_key"),
            os.getenv("DOCQA_RERANK_API_KEY"),
            ai_config.get("api_key"),
            settings.llm_api_key,
        ),
        "rerank_endpoint_path": _first_non_empty(
            loaded.get("rerank_endpoint_path"),
            os.getenv("DOCQA_RERANK_ENDPOINT_PATH"),
            "/rerank",
        ),
        "rerank_top_n": _to_int(loaded.get("rerank_top_n"), _to_int(os.getenv("DOCQA_RERANK_TOP_N"), 20)),
        "rerank_timeout_seconds": _to_float(
            loaded.get("rerank_timeout_seconds"),
            _to_float(os.getenv("DOCQA_RERANK_TIMEOUT_SECONDS"), 15.0),
        ),
    }


def get_embedding_runtime_config() -> Dict[str, Any]:
    ai_config = get_ai_runtime_config()
    loaded = _load_category("embedding")
    registered_emb = get_registered_default_model("embedding") or {}
    # 嵌入模型可以和问答模型不是同一家供应商，所以优先级为：
    # 配置中心 DB > 模型中心默认 Embedding > 嵌入专属 env > 复用 ai_service/LLM。
    return {
        "enabled": _to_bool(loaded.get("enabled"), settings.embedding_enabled),
        "provider": _first_non_empty(
            loaded.get("provider"),
            registered_emb.get("provider"),
            os.getenv("EMBEDDING_PROVIDER"),
            ai_config.get("provider"),
            "openai",
        ),
        "base_url": _first_non_empty(
            loaded.get("base_url"),
            registered_emb.get("base_url"),
            os.getenv("EMBEDDING_BASE_URL"),
            ai_config.get("base_url"),
            settings.llm_base_url,
        ),
        "api_key": _first_non_empty(
            loaded.get("api_key"),
            registered_emb.get("api_key"),
            os.getenv("EMBEDDING_API_KEY"),
            ai_config.get("api_key"),
            settings.llm_api_key,
        ),
        "model": _first_non_empty(loaded.get("model"), registered_emb.get("model_name"), settings.embedding_model),
        "dimension": _to_int(loaded.get("dimension"), settings.embedding_dimension),
        "batch_size": _to_int(loaded.get("batch_size"), settings.embedding_batch_size),
    }


def get_vector_store_runtime_config() -> Dict[str, Any]:
    loaded = _load_category("vector_store")
    return {
        "enabled": _to_bool(loaded.get("enabled"), settings.vector_store_enabled),
        "provider": str(loaded.get("provider", settings.vector_store_provider) or "milvus").strip().lower(),
        "uri": _first_non_empty(loaded.get("uri"), settings.milvus_uri),
        "token": _first_non_empty(loaded.get("token"), settings.milvus_token),
        "db_name": _first_non_empty(loaded.get("db_name"), settings.milvus_db_name),
        "collection": _first_non_empty(loaded.get("collection"), settings.milvus_collection),
        "metric_type": _first_non_empty(loaded.get("metric_type"), settings.milvus_metric_type),
        "index_type": _first_non_empty(loaded.get("index_type"), settings.milvus_index_type),
        "search_nprobe": _to_int(loaded.get("search_nprobe"), settings.milvus_search_nprobe),
        # §16.1 S1 双写开关与影子 collection（配置中心优先，压过 env/settings）。
        # 默认关闭；shadow_collection 留空时 vector_store 侧判定双写不生效（见 resolve_dual_write）。
        "dual_write": _to_bool(loaded.get("dual_write"), settings.milvus_dual_write),
        "shadow_collection": _first_non_empty(loaded.get("shadow_collection"), settings.milvus_shadow_collection),
        # 写入范围（canary 保护）：kb_ids 非空时，非名单 KB 在任何 mutation 前被拒（零写入）。
        # 留空 = 不限制；tenant/project 可选，非空则逐 chunk 校验。
        "write_scope": {
            "kb_ids": _to_str_list(loaded.get("write_scope_kb_ids"), settings.milvus_write_scope_kb_ids),
            # 是否**被显式配置过**（含"只写了逗号"这类非法形态）：消费方据此区分
            # "未配置 = 不限制 KB" 与 "配置非法 = 拒绝"，后者不得退化成无限制（P1-4）。
            "kb_ids_configured": bool(
                str(loaded.get("write_scope_kb_ids") or "").strip()
                or str(getattr(settings, "milvus_write_scope_kb_ids_raw", "") or "").strip()
            ),
            "tenant_id": _first_non_empty(loaded.get("write_scope_tenant"), settings.milvus_write_scope_tenant),
            "project_id": _first_non_empty(loaded.get("write_scope_project"), settings.milvus_write_scope_project),
        },
    }


def get_projection_capabilities() -> Dict[str, bool]:
    """投影重建能力判定（§15.3：graph = LLM_ENABLED；vector = embedding 已配置且 vector_store 开启）。

    backfill（M5-A 前置门）与 reindex worker（M5-B0 消费端）必须共用这一份判定：
    两边口径不一致时，门会按"能力已配置"要求投影收敛，而 worker 按另一套口径写
    `skipped`（或反之），造成前置门永不 CLOSED 或假性 CLOSED_DEGRADED。
    """
    embedding = get_embedding_runtime_config()
    store = get_vector_store_runtime_config()
    return {
        "graph": bool(getattr(settings, "llm_enabled", False)),
        "vector": bool(embedding.get("enabled"))
        and bool(str(embedding.get("api_key") or "").strip())
        and bool(store.get("enabled")),
    }


def get_registered_parser_engines() -> List[Dict[str, Any]]:
    """Load enabled registered parser engines from admin_parser_engines (default first)."""
    try:
        import json
        from sqlalchemy import text
        from services.runtime_db import get_runtime_db

        db = next(get_runtime_db())
        try:
            rows = db.execute(
                text(
                    """
                    SELECT engine_uid, name, provider, deployment_mode, base_url, endpoint_path,
                           api_key_encrypted, supported_extensions_json, fallback_policy,
                           timeout_seconds, extra_config_json, is_builtin, is_default
                    FROM admin_parser_engines
                    WHERE deleted_at IS NULL AND is_enabled = TRUE
                    ORDER BY is_default DESC, is_builtin DESC, id ASC
                    """
                )
            ).mappings().all()
            secret = _first_non_empty(os.getenv("ADMIN_SECRET_KEY"), getattr(settings, "admin_secret_key", ""))
            engines: List[Dict[str, Any]] = []
            for row in rows:
                enc_key = str(row.get("api_key_encrypted") or "").strip()
                api_key = ""
                if enc_key:
                    decrypted = _decrypt_model_registry_api_key(enc_key, secret)
                    if decrypted is None:
                        continue
                    api_key = decrypted
                exts: List[str] = []
                try:
                    parsed_exts = json.loads(str(row.get("supported_extensions_json") or "[]"))
                    if isinstance(parsed_exts, list):
                        exts = [str(item).strip().lower().lstrip(".") for item in parsed_exts if str(item).strip()]
                except Exception:
                    exts = []
                extra: Dict[str, Any] = {}
                try:
                    parsed_extra = json.loads(str(row.get("extra_config_json") or "{}"))
                    if isinstance(parsed_extra, dict):
                        extra = parsed_extra
                except Exception:
                    extra = {}
                engines.append(
                    {
                        "engine_uid": str(row.get("engine_uid") or ""),
                        "name": str(row.get("name") or ""),
                        "provider": str(row.get("provider") or "native").strip().lower(),
                        "deployment_mode": str(row.get("deployment_mode") or "builtin").strip().lower(),
                        "base_url": str(row.get("base_url") or "").strip().rstrip("/"),
                        "endpoint_path": str(row.get("endpoint_path") or "").strip(),
                        "api_key": api_key,
                        "supported_extensions": exts,
                        "fallback_policy": str(row.get("fallback_policy") or "fallback_native").strip().lower(),
                        "timeout_seconds": float(row.get("timeout_seconds") or 120),
                        "extra_config": extra,
                        "is_builtin": bool(row.get("is_builtin")),
                        "is_default": bool(row.get("is_default")),
                    }
                )
            return engines
        finally:
            db.close()
    except Exception:
        return []


def get_document_parser_runtime_config() -> Dict[str, Any]:
    loaded = _load_category("document_parser")
    legacy_provider = str(loaded.get("provider", settings.document_parser_provider) or "native").strip().lower()
    legacy_fallback = str(
        loaded.get("fallback_provider", settings.document_parser_fallback_provider) or "native"
    ).strip().lower()
    cfg: Dict[str, Any] = {
        "provider": legacy_provider,
        "fallback_provider": legacy_fallback,
        "base_url": _first_non_empty(loaded.get("base_url"), settings.mineru_base_url),
        "endpoint_path": _first_non_empty(loaded.get("endpoint_path"), settings.mineru_endpoint_path),
        "file_field": _first_non_empty(loaded.get("file_field"), settings.mineru_file_field),
        "parse_mode": _first_non_empty(loaded.get("parse_mode"), settings.mineru_parse_mode),
        "output_format": _first_non_empty(loaded.get("output_format"), settings.mineru_output_format),
        "timeout_seconds": _to_float(loaded.get("timeout_seconds"), settings.mineru_timeout_seconds),
        "parser_version": _first_non_empty(loaded.get("parser_version"), settings.mineru_parser_version),
        "adapters": {},
        "extension_parsers": {},
    }

    registered = get_registered_parser_engines()
    if not registered:
        return cfg

    adapters: Dict[str, Dict[str, Any]] = {}
    ext_parsers: Dict[str, str] = {}
    default_engine: Optional[Dict[str, Any]] = None
    for eng in registered:
        prov = eng["provider"]
        if prov and prov not in adapters:
            adapters[prov] = eng
        if eng.get("is_default") and default_engine is None:
            default_engine = eng
        if prov != "native":
            for ext in eng.get("supported_extensions") or []:
                dotted = f".{ext}" if not ext.startswith(".") else ext
                if dotted not in ext_parsers:
                    ext_parsers[dotted] = prov

    cfg["adapters"] = adapters
    cfg["extension_parsers"] = ext_parsers

    if default_engine is not None:
        has_explicit_legacy = bool(str(loaded.get("provider") or "").strip()) and legacy_provider != "native"
        if not has_explicit_legacy or not default_engine.get("is_builtin"):
            cfg["provider"] = default_engine["provider"]
            cfg["deployment_mode"] = default_engine["deployment_mode"]
            if default_engine.get("base_url"):
                cfg["base_url"] = default_engine["base_url"]
            if default_engine.get("endpoint_path"):
                cfg["endpoint_path"] = default_engine["endpoint_path"]
            if default_engine.get("api_key"):
                cfg["api_key"] = default_engine["api_key"]
            cfg["timeout_seconds"] = float(default_engine.get("timeout_seconds") or cfg["timeout_seconds"])
            cfg["fallback_provider"] = "none" if default_engine.get("fallback_policy") == "strict_fail" else "native"
            cfg["supported_extensions"] = list(default_engine.get("supported_extensions") or [])
    return cfg


def get_ai_cost_runtime_config() -> Dict[str, Any]:
    loaded = _load_category("ai_cost")
    return {
        "model_pricing_json": loaded.get("model_pricing_json", ""),
        "currency": loaded.get("currency", ""),
    }


def get_nl2cypher_runtime_config() -> Dict[str, Any]:
    loaded = _load_category("nl2cypher")
    return {
        "enabled": _to_bool(loaded.get("enabled"), settings.nl2cypher_enabled),
        "cache_size": _to_int(loaded.get("cache_size"), 100),
        "max_limit": _to_int(loaded.get("max_limit"), settings.nl2cypher_max_limit),
    }


def get_graph_build_runtime_defaults(*, complex_extraction: bool) -> str:
    ai_config = get_ai_runtime_config()
    key = "graph_extract_complex_reasoning_profile" if complex_extraction else "graph_extract_reasoning_profile"
    fallback = "balanced" if complex_extraction else "fast"
    value = str(ai_config.get(key, fallback) or "").strip().lower()
    if value in {"fast", "balanced", "deep"}:
        return value
    return fallback


def get_neo4j_runtime_config() -> Dict[str, str]:
    loaded = _load_category("neo4j")
    user = _first_non_empty(loaded.get("user"), loaded.get("username"), settings.neo4j_user)
    return {
        "uri": _first_non_empty(loaded.get("uri"), settings.neo4j_uri),
        "user": user,
        "password": _first_non_empty(loaded.get("password"), settings.neo4j_password),
        "database": _first_non_empty(loaded.get("database"), getattr(settings, "neo4j_database", "neo4j")),
    }
def _decrypt_model_registry_api_key(encrypted_value: str, admin_secret_key: str) -> Optional[str]:
    """Fail-closed AEAD AES-256-GCM decryption matching Go adminstore/model_crypto.go."""
    token = str(encrypted_value or "").strip()
    if not token:
        return ""
    secret = str(admin_secret_key or "").strip()
    if not secret or not token.startswith("enc:v1:"):
        return None
    payload_b64 = token[len("enc:v1:"):]
    if not payload_b64:
        return None
    try:
        import base64
        import hashlib
        from cryptography.hazmat.primitives.ciphers.aead import AESGCM

        padded = payload_b64 + ("=" * (-len(payload_b64) % 4))
        raw = base64.urlsafe_b64decode(padded.encode("ascii"))
        if len(raw) < 13:
            return None
        nonce, ciphertext = raw[:12], raw[12:]
        key = hashlib.sha256(
            f"graphinsight:model-registry:aead:v1:{secret}".encode("utf-8")
        ).digest()
        plain = AESGCM(key).decrypt(nonce, ciphertext, None)
        return plain.decode("utf-8")
    except Exception:
        return None


def get_registered_default_model(category: str) -> Optional[Dict[str, Any]]:
    """Return enabled default registered model config for category; fail-closed if encrypted key cannot decrypt."""
    normalized = str(category or "").strip().lower()
    if normalized not in {"llm", "embedding", "rerank", "vlm", "asr"}:
        return None
    try:
        import json
        from sqlalchemy import text
        from services.runtime_db import get_runtime_db

        db = next(get_runtime_db())
        try:
            row = db.execute(
                text(
                    """
                    SELECT model_uid, name, category, provider, base_url, model_name,
                           api_key_encrypted, extra_config_json
                    FROM admin_model_configs
                    WHERE category = :category AND is_default = TRUE AND is_enabled = TRUE
                    LIMIT 1
                    """
                ),
                {"category": normalized},
            ).mappings().first()
            if not row:
                return None
            enc_key = str(row.get("api_key_encrypted") or "").strip()
            secret = _first_non_empty(os.getenv("ADMIN_SECRET_KEY"), getattr(settings, "admin_secret_key", ""))
            api_key = _decrypt_model_registry_api_key(enc_key, secret)
            if api_key is None:
                return None
            extra: Dict[str, Any] = {}
            raw_extra = str(row.get("extra_config_json") or "{}").strip() or "{}"
            try:
                parsed = json.loads(raw_extra)
                if isinstance(parsed, dict):
                    extra = parsed
            except Exception:
                extra = {}
            return {
                "model_uid": str(row.get("model_uid") or ""),
                "name": str(row.get("name") or ""),
                "category": normalized,
                "provider": str(row.get("provider") or ""),
                "base_url": str(row.get("base_url") or ""),
                "model_name": str(row.get("model_name") or ""),
                "api_key": api_key,
                "extra_config": extra,
            }
        finally:
            db.close()
    except Exception:
        return None


def _decrypt_storage_secret(raw_value: str, admin_secret_key: str) -> str:
    """Decrypt Go-encrypted storage secret ('enc:enc:v1:...') or return raw env plaintext; fail-closed on ciphertext error."""
    token = str(raw_value or "").strip()
    if not token:
        return ""
    if token.startswith("enc:"):
        candidate = token[4:] if token[4:].startswith("enc:v1:") else token
        plain = _decrypt_model_registry_api_key(candidate, admin_secret_key)
        return plain if plain is not None else ""
    return token


def get_storage_runtime_config() -> Dict[str, Any]:
    """Return active storage runtime config from admin_configs('storage') + env fallback."""
    loaded = _load_category("storage")
    active_provider = _first_non_empty(
        loaded.get("active_provider"),
        os.getenv("STORAGE_PROVIDER"),
        "local",
    ).lower()
    if active_provider not in {"local", "minio", "s3", "oss"}:
        active_provider = "local"

    endpoint = _first_non_empty(
        loaded.get("endpoint"),
        os.getenv("S3_ENDPOINT"),
        os.getenv("MINIO_ENDPOINT"),
    )
    bucket = _first_non_empty(
        loaded.get("bucket"),
        os.getenv("S3_BUCKET"),
        os.getenv("MINIO_BUCKET"),
        "graphinsight",
    )
    region = _first_non_empty(
        loaded.get("region"),
        os.getenv("S3_REGION"),
        "us-east-1",
    )
    prefix = _first_non_empty(
        loaded.get("prefix"),
        os.getenv("S3_PREFIX"),
    ).strip("/")
    access_key_id = _first_non_empty(
        loaded.get("access_key_id"),
        os.getenv("S3_ACCESS_KEY_ID"),
        os.getenv("MINIO_ACCESS_KEY"),
    )
    raw_secret = _first_non_empty(
        loaded.get("secret_access_key"),
        os.getenv("S3_SECRET_ACCESS_KEY"),
        os.getenv("MINIO_SECRET_KEY"),
    )
    admin_secret = _first_non_empty(
        os.getenv("ADMIN_SECRET_KEY"),
        getattr(settings, "admin_secret_key", ""),
    )
    secret_access_key = _decrypt_storage_secret(raw_secret, admin_secret)

    raw_use_ssl = loaded.get("use_ssl")
    if raw_use_ssl is None or str(raw_use_ssl).strip() == "":
        use_ssl = endpoint.lower().startswith("https://")
    else:
        use_ssl = _to_bool(raw_use_ssl, endpoint.lower().startswith("https://"))

    raw_path_style = loaded.get("path_style")
    if raw_path_style is None or str(raw_path_style).strip() == "":
        path_style = True
    else:
        path_style = _to_bool(raw_path_style, True)

    object_enabled = (
        active_provider in {"minio", "s3", "oss"}
        and bool(endpoint.strip())
        and bool(bucket.strip())
    )
    return {
        "active_provider": active_provider,
        "enabled": object_enabled,
        "endpoint": endpoint.strip(),
        "bucket": bucket.strip(),
        "region": region.strip() or "us-east-1",
        "prefix": prefix,
        "access_key_id": access_key_id.strip(),
        "secret_access_key": secret_access_key,
        "use_ssl": use_ssl,
        "path_style": path_style,
    }
