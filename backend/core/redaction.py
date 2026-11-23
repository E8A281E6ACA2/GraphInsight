"""Deterministic secret and prompt/answer redaction utilities (GI-WO-070.02, stdlib-only)."""
from __future__ import annotations

import hashlib
import json
import os
import re
import threading
from typing import Any, Optional


REDACTED_VALUE = "[REDACTED]"

SENSITIVE_CREDENTIAL_KEYS = frozenset({
    "token",
    "secret",
    "password",
    "passwd",
    "pwd",
    "api_key",
    "apikey",
    "authorization",
    "cookie",
    "set-cookie",
    "set_cookie",
    "credential",
    "credentials",
    "private_key",
    "access_key",
    "access_token",
    "refresh_token",
    "id_token",
    "auth_token",
    "internal_token",
    "x-go-internal-token",
    "session_id",
    "signature",
    "bearer",
    "dsn",
    "admin_secret_key",
    "token_canary",
})

PROMPT_BODY_KEYS = frozenset({
    "question",
    "prompt",
    "answer",
    "answer_preview",
    "final_answer",
    "conversation_history",
    "messages",
    "raw_text",
    "content",
    "context",
    "chunks",
    "document_text",
    "snippet",
    "prompt_canary",
})

NUMERIC_SAFE_KEYS = frozenset({
    "prompt_tokens",
    "completion_tokens",
    "total_tokens",
    "max_tokens",
    "suggested_max_tokens",
    "context_window",
    "max_output_tokens",
    "token_limit_source",
    "top_k",
    "latency_ms",
    "retrieval_count",
    "citation_count",
})

_RE_BEARER = re.compile(r"(?i)Bearer\s+[A-Za-z0-9._\-~+/]+=*")
_RE_JWT = re.compile(r"eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}")
_RE_KEY_PREFIX = re.compile(r"(?i)\b(?:sk|pk|api|tok|sec|key)[-_][A-Za-z0-9_-]{8,}")
_RE_URI_CREDS = re.compile(r"(?i)(postgres(?:ql)?|neo4j|bolt|redis|https?)://[^:\s/@]+:[^@\s]+@")
_RE_KV_CANARY = re.compile(
    r"(?i)\b(token_canary|prompt_canary|password|passwd|secret|api_key|apikey|authorization|access_token|refresh_token)\s*[:=]\s*([^\s,;'\")\}\]]+)"
)

_SECRET_LOCK = threading.Lock()
_REGISTERED_SECRETS: set[str] = set()


def _bootstrap_env_secrets() -> None:
    for env_name in (
        "ADMIN_SECRET_KEY",
        "LLM_API_KEY",
        "OPENAI_API_KEY",
        "INTERNAL_SERVICE_TOKEN",
        "GO_INTERNAL_TOKEN",
    ):
        val = (os.getenv(env_name) or "").strip()
        if len(val) >= 8 and val != "your-secret-key-change-in-production":
            _REGISTERED_SECRETS.add(val)


_bootstrap_env_secrets()


def register_redaction_secret(value: Optional[str]) -> None:
    """Register a runtime secret or canary value (>= 8 chars) for deterministic scrubbing."""
    clean = str(value or "").strip()
    if len(clean) < 8:
        return
    with _SECRET_LOCK:
        _REGISTERED_SECRETS.add(clean)


def unregister_redaction_secret(value: Optional[str]) -> None:
    """Remove a test-registered canary secret."""
    clean = str(value or "").strip()
    if not clean:
        return
    with _SECRET_LOCK:
        _REGISTERED_SECRETS.discard(clean)


def redact_prompt_text(value: Any) -> str:
    """Summarize raw prompt/answer prose as length + sha256 prefix without storing plaintext."""
    if value is None:
        return "[REDACTED_TEXT len=0 sha256=e3b0c44298fc]"
    if isinstance(value, (dict, list, tuple)):
        raw = json.dumps(value, ensure_ascii=False, sort_keys=True, default=str)
    else:
        raw = str(value)
    digest = hashlib.sha256(raw.encode("utf-8")).hexdigest()[:12]
    return f"[REDACTED_TEXT len={len(raw)} sha256={digest}]"


def _is_sensitive_key(key_lower: str) -> bool:
    if key_lower in NUMERIC_SAFE_KEYS:
        return False
    if key_lower in SENSITIVE_CREDENTIAL_KEYS:
        return True
    parts = [p for p in re.split(r"[^a-z0-9]+", key_lower) if p]
    return any(
        token in parts
        for token in ("secret", "password", "passwd", "pwd", "apikey", "authorization", "cookie", "credential", "bearer", "dsn")
    ) or (
        key_lower.endswith("_token")
        or (key_lower.endswith("_key") and "api" in key_lower)
        or key_lower == "token"
    )


def _is_prompt_body_key(key_lower: str) -> bool:
    return key_lower in PROMPT_BODY_KEYS


def redact_text(value: Optional[str], *, structural: bool = False) -> Optional[str]:
    """Scrub secrets, JWTs, Bearer tokens, URI credentials, and registered canaries from text."""
    if value is None:
        return None
    text = str(value)
    if not text:
        return text

    with _SECRET_LOCK:
        secrets = sorted(_REGISTERED_SECRETS, key=len, reverse=True)
    for secret in secrets:
        if secret in text:
            text = text.replace(secret, REDACTED_VALUE)

    text = _RE_BEARER.sub("Bearer [REDACTED]", text)
    text = _RE_JWT.sub("[REDACTED_JWT]", text)
    text = _RE_URI_CREDS.sub(r"\1://[REDACTED]:[REDACTED]@", text)
    text = _RE_KV_CANARY.sub(r"\1=[REDACTED]", text)
    if not structural:
        text = _RE_KEY_PREFIX.sub("[REDACTED_SECRET]", text)
    return text


def redact_structure(value: Any, *, key_hint: Optional[str] = None) -> Any:
    """Recursively redact dictionaries, lists, and strings preserving valid JSON structure."""
    if key_hint is not None:
        key_lower = str(key_hint).strip().lower()
        if _is_sensitive_key(key_lower):
            return REDACTED_VALUE if value is not None else None
        if _is_prompt_body_key(key_lower):
            if value is None:
                return None
            return redact_prompt_text(value)

    if isinstance(value, dict):
        return {str(k): redact_structure(v, key_hint=str(k)) for k, v in value.items()}
    if isinstance(value, list):
        return [redact_structure(item) for item in value]
    if isinstance(value, tuple):
        return [redact_structure(item) for item in value]
    if isinstance(value, str):
        return redact_text(value)
    return value


def safe_json_dumps_redacted(value: Any) -> str:
    """Redact structure and serialize strictly as valid JSON text."""
    cleaned = redact_structure(value if value is not None else {})
    if not isinstance(cleaned, dict):
        cleaned = {"value": cleaned}
    return json.dumps(cleaned, ensure_ascii=False, sort_keys=True, default=str)
