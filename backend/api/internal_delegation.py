"""Go <-> Python signed service identity, delegation permits, and revocation checks."""
from __future__ import annotations

import base64
from contextlib import contextmanager
from contextvars import ContextVar
from dataclasses import dataclass
import hashlib
import hmac
import json
import os
import re
import time
import urllib.error
import urllib.request
from typing import Any, Callable, Dict, Iterable, Optional, Tuple
import uuid

from fastapi import Request, status

from config import get_settings
from core import error_response, get_logger

logger = get_logger()

INTERNAL_TOKEN_HEADER = "X-Go-Internal-Token"
TRACE_HEADER = "X-Trace-Id"

PLANE_USER = "user"
PLANE_SYSTEM = "system"

TOK_TYPE_DELEGATION = "internal_delegation"
TOK_TYPE_SERVICE = "internal_service"
TOK_TYPE_VERIFIER = "internal_verifier"

ISSUER_GO = "graphinsight-go"
AUDIENCE_PYTHON = "graphinsight-python"
ISSUER_PYTHON = "graphinsight-python"
AUDIENCE_GO = "graphinsight-go"

_BASE64URL_RE = re.compile(r"^[A-Za-z0-9_-]+$")
_LEGACY_WARNING_EMITTED = False
_TEST_VERIFIER_HOOK: ContextVar[Optional[Callable[[Dict[str, Any]], Dict[str, Any]]]] = ContextVar(
    "gi_test_delegation_verifier_hook",
    default=None,
)


class DelegationVerificationError(RuntimeError):
    """Raised when internal delegation validation or live revocation check fails."""

    def __init__(
        self,
        message: str,
        *,
        status_code: int = status.HTTP_401_UNAUTHORIZED,
        error_code: str = "INVALID_INTERNAL_TOKEN",
        details: Optional[Dict[str, Any]] = None,
    ) -> None:
        super().__init__(message)
        self.message = message
        self.status_code = status_code
        self.error_code = error_code
        self.details = details or {}


@dataclass(frozen=True)
class InternalAuthConfig:
    enforce: bool
    internal_service_secret: str
    admin_secret_key: str
    max_ttl_seconds: int
    clock_skew_seconds: int
    go_internal_verify_url: str
    require_live_verify: bool
    verify_timeout_seconds: float
    system_governance_enabled: bool


@dataclass(frozen=True)
class VerifiedDelegation:
    plane: str
    tok_type: str
    sub: str
    uid: Optional[int]
    auth_version: Optional[int]
    actor_uid: Optional[int]
    perm: str
    route: str
    method: str
    tenant_id: str
    project_id: str
    kb_ids: Tuple[str, ...]
    scope_hash: str
    trace_id: str
    jti: str
    iat: int
    nbf: int
    exp: int
    enforced: bool


def _parse_bool(raw: Optional[str], default: bool) -> bool:
    if raw is None or not str(raw).strip():
        return default
    norm = str(raw).strip().lower()
    if norm in {"1", "true", "yes", "on"}:
        return True
    if norm in {"0", "false", "no", "off"}:
        return False
    return default


def _clamp_int(raw: Optional[str], default: int, min_val: int, max_val: int) -> int:
    if raw is None or not str(raw).strip():
        return default
    try:
        val = int(str(raw).strip())
    except ValueError:
        return default
    return max(min_val, min(max_val, val))


def load_internal_auth_config() -> InternalAuthConfig:
    settings = get_settings()
    enforce = (
        _parse_bool(os.getenv("INTERNAL_AUTH_ENFORCE"), settings.internal_auth_enforce)
        if "INTERNAL_AUTH_ENFORCE" in os.environ
        else bool(getattr(settings, "internal_auth_enforce", True))
    )
    secret = (
        os.getenv("INTERNAL_SERVICE_SECRET", "")
        if "INTERNAL_SERVICE_SECRET" in os.environ
        else str(getattr(settings, "internal_service_secret", ""))
    ).strip()
    admin_secret = (
        os.getenv("ADMIN_SECRET_KEY", "")
        if "ADMIN_SECRET_KEY" in os.environ
        else str(getattr(settings, "admin_secret_key", ""))
    ).strip()
    max_ttl_raw = os.getenv("INTERNAL_DELEGATION_MAX_TTL_SECONDS") or os.getenv("INTERNAL_DELEGATION_TTL_SECONDS")
    max_ttl = (
        _clamp_int(max_ttl_raw, 60, 1, 60)
        if max_ttl_raw is not None
        else int(getattr(settings, "internal_delegation_max_ttl_seconds", 60))
    )
    skew_raw = os.getenv("INTERNAL_AUTH_CLOCK_SKEW_SECONDS") or os.getenv("INTERNAL_CLOCK_SKEW_SECONDS")
    skew = (
        _clamp_int(skew_raw, 5, 0, 10)
        if skew_raw is not None
        else int(getattr(settings, "internal_auth_clock_skew_seconds", 5))
    )
    verify_url = (
        os.getenv("GO_INTERNAL_VERIFY_URL", "")
        if "GO_INTERNAL_VERIFY_URL" in os.environ
        else str(getattr(settings, "go_internal_verify_url", ""))
    ).strip()
    require_live = (
        _parse_bool(os.getenv("INTERNAL_AUTH_REQUIRE_LIVE_VERIFY"), True)
        if "INTERNAL_AUTH_REQUIRE_LIVE_VERIFY" in os.environ
        else bool(getattr(settings, "internal_auth_require_live_verify", True))
    )
    timeout_sec = float(getattr(settings, "internal_auth_verify_timeout_seconds", 1.5))
    if "INTERNAL_AUTH_VERIFY_TIMEOUT_SECONDS" in os.environ:
        try:
            timeout_sec = max(0.1, min(10.0, float(os.getenv("INTERNAL_AUTH_VERIFY_TIMEOUT_SECONDS", "1.5"))))
        except ValueError:
            pass
    elif "INTERNAL_VERIFY_TIMEOUT_MS" in os.environ:
        try:
            timeout_sec = max(0.1, min(10.0, float(os.getenv("INTERNAL_VERIFY_TIMEOUT_MS", "1500")) / 1000.0))
        except ValueError:
            pass
    sys_gov = (
        _parse_bool(os.getenv("SYSTEM_GOVERNANCE_ENABLED"), True)
        if "SYSTEM_GOVERNANCE_ENABLED" in os.environ
        else bool(getattr(settings, "system_governance_enabled", True))
    )
    return InternalAuthConfig(
        enforce=enforce,
        internal_service_secret=secret,
        admin_secret_key=admin_secret,
        max_ttl_seconds=max_ttl,
        clock_skew_seconds=skew,
        go_internal_verify_url=verify_url,
        require_live_verify=require_live,
        verify_timeout_seconds=timeout_sec,
        system_governance_enabled=sys_gov,
    )


def validate_internal_secret(cfg: InternalAuthConfig) -> None:
    if not cfg.internal_service_secret:
        raise DelegationVerificationError(
            "内部服务密钥未配置",
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            error_code="INTERNAL_AUTH_UNAVAILABLE",
        )
    if cfg.admin_secret_key and hmac.compare_digest(
        cfg.internal_service_secret.encode("utf-8"),
        cfg.admin_secret_key.encode("utf-8"),
    ):
        raise DelegationVerificationError(
            "内部服务密钥不可与管理员 JWT 密钥相同",
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            error_code="INTERNAL_AUTH_UNAVAILABLE",
        )


def compute_scope_hash(
    tenant_id: Optional[str] = None,
    project_id: Optional[str] = None,
    kb_ids: Optional[Iterable[str]] = None,
) -> str:
    norm_tenant = str(tenant_id or "").strip().lower()
    norm_project = str(project_id or "").strip().lower()
    clean_kbs = sorted({str(item or "").strip().lower() for item in (kb_ids or []) if str(item or "").strip()})
    canonical = f"{norm_tenant}|{norm_project}|{','.join(clean_kbs)}"
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


def is_strict_positive_int(value: Any) -> bool:
    return isinstance(value, int) and not isinstance(value, bool) and value >= 1


def _b64url_encode(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def _b64url_decode_strict(segment: str) -> bytes:
    if not segment or not _BASE64URL_RE.fullmatch(segment):
        raise ValueError("invalid base64url segment")
    padded = segment + ("=" * ((4 - len(segment) % 4) % 4))
    raw = base64.urlsafe_b64decode(padded.encode("ascii"))
    if _b64url_encode(raw) != segment:
        raise ValueError("non-canonical base64url segment")
    return raw


def sign_internal_jwt(payload: Dict[str, Any], secret: str) -> str:
    header_b64 = _b64url_encode(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode("utf-8"))
    payload_b64 = _b64url_encode(json.dumps(payload, separators=(",", ":"), ensure_ascii=False).encode("utf-8"))
    signing_input = f"{header_b64}.{payload_b64}"
    mac = hmac.new(secret.encode("utf-8"), signing_input.encode("ascii"), hashlib.sha256).digest()
    return f"{signing_input}.{_b64url_encode(mac)}"


def decode_and_verify_internal_token(
    token: str,
    *,
    cfg: Optional[InternalAuthConfig] = None,
    expected_route: Optional[str] = None,
    expected_method: Optional[str] = None,
    expected_trace_id: Optional[str] = None,
    expected_scope_hash: Optional[str] = None,
    allowed_planes_perms: Optional[Dict[str, str]] = None,
    now_fn: Optional[Callable[[], float]] = None,
) -> VerifiedDelegation:
    cfg = cfg or load_internal_auth_config()
    validate_internal_secret(cfg)

    raw_token = (token or "").strip()
    if not raw_token:
        raise DelegationVerificationError(
            "缺少内部认证令牌",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="MISSING_INTERNAL_TOKEN",
        )

    parts = raw_token.split(".")
    if len(parts) != 3:
        raise DelegationVerificationError(
            "内部认证令牌格式无效",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )
    header_seg, payload_seg, sig_seg = parts
    try:
        header_bytes = _b64url_decode_strict(header_seg)
        payload_bytes = _b64url_decode_strict(payload_seg)
        sig_bytes = _b64url_decode_strict(sig_seg)
        header = json.loads(header_bytes.decode("utf-8"))
        payload = json.loads(payload_bytes.decode("utf-8"))
        signing_input = f"{header_seg}.{payload_seg}".encode("ascii")
    except Exception as exc:
        raise DelegationVerificationError(
            "内部认证令牌解析失败",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        ) from exc

    if not isinstance(header, dict) or header.get("alg") != "HS256" or header.get("typ") != "JWT":
        raise DelegationVerificationError(
            "内部认证令牌头无效",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )
    expected_sig = hmac.new(cfg.internal_service_secret.encode("utf-8"), signing_input, hashlib.sha256).digest()
    if not hmac.compare_digest(sig_bytes, expected_sig):
        raise DelegationVerificationError(
            "内部认证令牌签名无效",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )

    if not isinstance(payload, dict):
        raise DelegationVerificationError(
            "内部认证载荷无效",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )

    if payload.get("iss") != ISSUER_GO or payload.get("aud") != AUDIENCE_PYTHON:
        raise DelegationVerificationError(
            "内部认证令牌发行方或受众无效",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )

    for req_str in ("tok_type", "plane", "sub", "perm", "route", "method", "scope_hash", "tid", "jti"):
        val = payload.get(req_str)
        if not isinstance(val, str) or not val.strip():
            raise DelegationVerificationError(
                f"内部认证令牌缺少有效字段 {req_str}",
                status_code=status.HTTP_401_UNAUTHORIZED,
                error_code="INVALID_INTERNAL_TOKEN",
            )

    iat = payload.get("iat")
    nbf = payload.get("nbf")
    exp = payload.get("exp")
    if not (is_strict_positive_int(iat) and is_strict_positive_int(nbf) and is_strict_positive_int(exp)):
        raise DelegationVerificationError(
            "内部认证令牌时间戳声明无效",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )

    if iat > exp or nbf > exp or (exp - iat) > cfg.max_ttl_seconds:
        raise DelegationVerificationError(
            "内部认证令牌生命周期越界",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )

    now_sec = float((now_fn or time.time)())
    if now_sec + float(cfg.clock_skew_seconds) < float(iat) or now_sec + float(cfg.clock_skew_seconds) < float(nbf):
        raise DelegationVerificationError(
            "内部认证令牌尚未生效",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )
    if now_sec >= float(exp):
        raise DelegationVerificationError(
            "内部认证令牌已过期",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INTERNAL_TOKEN_EXPIRED",
        )

    plane = payload["plane"].strip().lower()
    tok_type = payload["tok_type"].strip()
    sub = payload["sub"].strip()
    uid: Optional[int] = None
    av: Optional[int] = None
    actor_uid: Optional[int] = None

    if plane == PLANE_USER:
        if tok_type != TOK_TYPE_DELEGATION:
            raise DelegationVerificationError(
                "用户平面令牌类型无效",
                status_code=status.HTTP_401_UNAUTHORIZED,
                error_code="INVALID_INTERNAL_TOKEN",
            )
        if sub.lower().startswith("system:"):
            raise DelegationVerificationError(
                "用户平面拒绝 system: 主体",
                status_code=status.HTTP_403_FORBIDDEN,
                error_code="INTERNAL_TOKEN_FORBIDDEN",
            )
        raw_uid = payload.get("uid")
        raw_av = payload.get("av")
        if not (is_strict_positive_int(raw_uid) and is_strict_positive_int(raw_av)):
            raise DelegationVerificationError(
                "用户平面令牌缺少合法 uid/av",
                status_code=status.HTTP_401_UNAUTHORIZED,
                error_code="INVALID_INTERNAL_TOKEN",
            )
        uid = int(raw_uid)
        av = int(raw_av)
    elif plane == PLANE_SYSTEM:
        if tok_type != TOK_TYPE_SERVICE or not sub.startswith("system:"):
            raise DelegationVerificationError(
                "系统平面令牌身份声明无效",
                status_code=status.HTTP_401_UNAUTHORIZED,
                error_code="INVALID_INTERNAL_TOKEN",
            )
        raw_actor_uid = payload.get("actor_uid")
        if raw_actor_uid is not None:
            if not is_strict_positive_int(raw_actor_uid):
                raise DelegationVerificationError(
                    "actor_uid 必须为正整数",
                    status_code=status.HTTP_401_UNAUTHORIZED,
                    error_code="INVALID_INTERNAL_TOKEN",
                )
            actor_uid = int(raw_actor_uid)
    else:
        raise DelegationVerificationError(
            "不支持的令牌执行平面",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )

    scope_obj = payload.get("scope")
    if not isinstance(scope_obj, dict):
        raise DelegationVerificationError(
            "内部认证令牌缺少 scope 对象",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )
    scope_tenant = str(scope_obj.get("tenant_id") or "").strip().lower()
    scope_project = str(scope_obj.get("project_id") or "").strip().lower()
    raw_kbs = scope_obj.get("kb_ids")
    if raw_kbs is None:
        raw_kbs = []
    if not isinstance(raw_kbs, list):
        raise DelegationVerificationError(
            "内部认证令牌 scope.kb_ids 必须为列表",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="INVALID_INTERNAL_TOKEN",
        )
    norm_kbs = tuple(sorted({str(item or "").strip().lower() for item in raw_kbs if str(item or "").strip()}))
    claim_scope_hash = compute_scope_hash(scope_tenant, scope_project, norm_kbs)
    token_scope_hash = payload["scope_hash"].strip()
    if not hmac.compare_digest(token_scope_hash, claim_scope_hash):
        raise DelegationVerificationError(
            "内部认证令牌 scope_hash 与声明 scope 不一致",
            status_code=status.HTTP_403_FORBIDDEN,
            error_code="KB_CROSS_SCOPE",
        )

    route = payload["route"].strip()
    method = payload["method"].strip().upper()
    if expected_route is not None and route != expected_route:
        raise DelegationVerificationError(
            "内部认证令牌路由绑定不匹配",
            status_code=status.HTTP_403_FORBIDDEN,
            error_code="INTERNAL_TOKEN_FORBIDDEN",
        )
    if expected_method is not None and method != expected_method.strip().upper():
        raise DelegationVerificationError(
            "内部认证令牌方法绑定不匹配",
            status_code=status.HTTP_403_FORBIDDEN,
            error_code="INTERNAL_TOKEN_FORBIDDEN",
        )

    token_tid = payload["tid"].strip()
    if expected_trace_id is not None:
        clean_tid = expected_trace_id.strip()
        if not clean_tid or not hmac.compare_digest(token_tid, clean_tid):
            raise DelegationVerificationError(
                "内部认证令牌 Trace-Id 绑定不匹配",
                status_code=status.HTTP_401_UNAUTHORIZED,
                error_code="INVALID_INTERNAL_TOKEN",
            )

    if expected_scope_hash is not None and not hmac.compare_digest(token_scope_hash, expected_scope_hash):
        raise DelegationVerificationError(
            "内部认证令牌作用域哈希不匹配",
            status_code=status.HTTP_403_FORBIDDEN,
            error_code="KB_CROSS_SCOPE",
        )

    perm = payload["perm"].strip()
    if allowed_planes_perms is not None:
        required_perm = allowed_planes_perms.get(plane)
        if not required_perm or perm != required_perm:
            raise DelegationVerificationError(
                "内部认证令牌权限或执行平面不满足当前入口要求",
                status_code=status.HTTP_403_FORBIDDEN,
                error_code="FORBIDDEN",
            )

    return VerifiedDelegation(
        plane=plane,
        tok_type=tok_type,
        sub=sub,
        uid=uid,
        auth_version=av,
        actor_uid=actor_uid,
        perm=perm,
        route=route,
        method=method,
        tenant_id=scope_tenant,
        project_id=scope_project,
        kb_ids=norm_kbs,
        scope_hash=token_scope_hash,
        trace_id=token_tid,
        jti=payload["jti"].strip(),
        iat=int(iat),
        nbf=int(nbf),
        exp=int(exp),
        enforced=True,
    )


def require_signed_internal_request(
    request: Request,
    *,
    allowed_planes_perms: Dict[str, str],
    expected_scope_hash: str,
    check_system_governance: bool = False,
    now_fn: Optional[Callable[[], float]] = None,
) -> Optional[VerifiedDelegation]:
    global _LEGACY_WARNING_EMITTED
    cfg = load_internal_auth_config()
    if not cfg.enforce:
        if not _LEGACY_WARNING_EMITTED:
            logger.warning("INTERNAL_AUTH_ENFORCE=false 仅限过渡期离线兼容，不可用于生产环境")
            _LEGACY_WARNING_EMITTED = True
        return None

    validate_internal_secret(cfg)
    raw_token = (request.headers.get(INTERNAL_TOKEN_HEADER) or "").strip()
    if not raw_token:
        raise DelegationVerificationError(
            "缺少 Go 内部签名令牌",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="MISSING_INTERNAL_TOKEN",
        )
    trace_id = (request.headers.get(TRACE_HEADER) or request.headers.get(TRACE_HEADER.lower()) or "").strip()
    verified = decode_and_verify_internal_token(
        raw_token,
        cfg=cfg,
        expected_route=request.url.path,
        expected_method=request.method,
        expected_trace_id=trace_id,
        expected_scope_hash=expected_scope_hash,
        allowed_planes_perms=allowed_planes_perms,
        now_fn=now_fn,
    )
    if check_system_governance and verified.plane == PLANE_SYSTEM and not cfg.system_governance_enabled:
        raise DelegationVerificationError(
            "系统治理执行开关已关闭",
            status_code=status.HTTP_403_FORBIDDEN,
            error_code="SYSTEM_GOVERNANCE_REVOKED",
        )
    request.state.delegation = verified
    return verified


def mint_verifier_token(
    *,
    cfg: InternalAuthConfig,
    trace_id: str,
    sub: str = "system:python-capability",
    now_fn: Optional[Callable[[], float]] = None,
) -> str:
    validate_internal_secret(cfg)
    now_ts = int((now_fn or time.time)())
    ttl = min(30, cfg.max_ttl_seconds)
    payload = {
        "iss": ISSUER_PYTHON,
        "aud": AUDIENCE_GO,
        "tok_type": TOK_TYPE_VERIFIER,
        "plane": PLANE_SYSTEM,
        "sub": sub,
        "perm": "system:delegation:verify",
        "route": "/api/v1/internal/delegation/verify",
        "method": "POST",
        "scope": {"tenant_id": "", "project_id": "", "kb_ids": []},
        "scope_hash": compute_scope_hash("", "", ()),
        "tid": trace_id.strip() or f"verify-{uuid.uuid4().hex[:12]}",
        "jti": uuid.uuid4().hex,
        "iat": now_ts,
        "nbf": now_ts,
        "exp": now_ts + ttl,
    }
    return sign_internal_jwt(payload, cfg.internal_service_secret)


@contextmanager
def override_delegation_verifier_for_test(hook: Optional[Callable[[Dict[str, Any]], Dict[str, Any]]]):
    token = _TEST_VERIFIER_HOOK.set(hook)
    try:
        yield
    finally:
        _TEST_VERIFIER_HOOK.reset(token)


def call_go_delegation_verify(
    *,
    plane: str,
    uid: Optional[int],
    sub: str,
    auth_version: Optional[int],
    perm: str,
    kb_ids: Iterable[str],
    tenant_id: str = "",
    project_id: str = "",
    actor_origin_uid: Optional[int] = None,
    job_id: Optional[int] = None,
    checkpoint: str,
    trace_id: str,
    caller_sub: str = "system:python-capability",
) -> Dict[str, Any]:
    cfg = load_internal_auth_config()
    if not cfg.enforce or not cfg.require_live_verify:
        return {"valid": True, "error_code": "", "reason": "live_verify_disabled"}

    clean_kbs = sorted({str(item or "").strip().lower() for item in kb_ids if str(item or "").strip()})
    body_obj: Dict[str, Any] = {
        "plane": plane,
        "sub": sub,
        "perm": perm,
        "kb_ids": clean_kbs,
        "tenant_id": str(tenant_id or "").strip(),
        "project_id": str(project_id or "").strip(),
        "checkpoint": checkpoint,
        "trace_id": trace_id,
    }
    if uid is not None:
        body_obj["uid"] = int(uid)
    if auth_version is not None:
        body_obj["av"] = int(auth_version)
    if actor_origin_uid is not None:
        body_obj["actor_origin_uid"] = int(actor_origin_uid)
    if job_id is not None:
        body_obj["job_id"] = int(job_id)

    hook = _TEST_VERIFIER_HOOK.get()
    if hook is not None:
        result = hook(body_obj)
        if not isinstance(result, dict):
            raise DelegationVerificationError(
                "权限实时校验响应格式异常",
                status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
                error_code="AUTHZ_UNAVAILABLE",
            )
        return result

    if not cfg.go_internal_verify_url:
        raise DelegationVerificationError(
            "未配置 Go 内部委托校验地址，拒绝继续执行",
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            error_code="AUTHZ_UNAVAILABLE",
        )

    clean_trace = (trace_id or "").strip() or f"verify-{uuid.uuid4().hex[:12]}"
    verifier_jwt = mint_verifier_token(cfg=cfg, trace_id=clean_trace, sub=caller_sub)
    req = urllib.request.Request(
        cfg.go_internal_verify_url,
        data=json.dumps(body_obj, ensure_ascii=False).encode("utf-8"),
        headers={
            "Content-Type": "application/json",
            "Accept": "application/json",
            INTERNAL_TOKEN_HEADER: verifier_jwt,
            TRACE_HEADER: clean_trace,
        },
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=cfg.verify_timeout_seconds) as resp:
            raw = resp.read().decode("utf-8", errors="replace")
            if resp.status != 200:
                raise DelegationVerificationError(
                    "Go 内部委托校验服务异常",
                    status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
                    error_code="AUTHZ_UNAVAILABLE",
                )
            parsed = json.loads(raw)
    except DelegationVerificationError:
        raise
    except urllib.error.HTTPError as exc:
        if exc.code in {401, 403}:
            raise DelegationVerificationError(
                "内部校验服务凭证无效",
                status_code=status.HTTP_401_UNAUTHORIZED,
                error_code="AUTHORIZATION_REVOKED",
            ) from exc
        raise DelegationVerificationError(
            "Go 内部委托校验服务不可用",
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            error_code="AUTHZ_UNAVAILABLE",
        ) from exc
    except Exception as exc:
        raise DelegationVerificationError(
            f"Go 内部委托校验请求失败: {exc}",
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            error_code="AUTHZ_UNAVAILABLE",
        ) from exc

    data = parsed.get("data") if isinstance(parsed, dict) and isinstance(parsed.get("data"), dict) else parsed
    if not isinstance(data, dict) or "valid" not in data:
        raise DelegationVerificationError(
            "Go 内部委托校验响应缺少 valid 字段",
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            error_code="AUTHZ_UNAVAILABLE",
        )
    return data


def verify_delegation_live(
    request: Request,
    *,
    checkpoint: str = "pre_llm",
    kb_ids: Optional[Iterable[str]] = None,
    tenant_id: Optional[str] = None,
    project_id: Optional[str] = None,
) -> None:
    cfg = load_internal_auth_config()
    if not cfg.enforce or not cfg.require_live_verify:
        return

    delegation: Optional[VerifiedDelegation] = getattr(request.state, "delegation", None)
    if delegation is None:
        raise DelegationVerificationError(
            "缺少已验证的内部委托上下文",
            status_code=status.HTTP_401_UNAUTHORIZED,
            error_code="MISSING_INTERNAL_TOKEN",
        )

    target_kbs = list(kb_ids) if kb_ids is not None else list(delegation.kb_ids)
    target_tenant = tenant_id if tenant_id is not None else delegation.tenant_id
    target_project = project_id if project_id is not None else delegation.project_id
    decision = call_go_delegation_verify(
        plane=delegation.plane,
        uid=delegation.uid,
        sub=delegation.sub,
        auth_version=delegation.auth_version,
        perm=delegation.perm,
        kb_ids=target_kbs,
        tenant_id=target_tenant,
        project_id=target_project,
        actor_origin_uid=delegation.actor_uid,
        checkpoint=checkpoint,
        trace_id=delegation.trace_id,
        caller_sub="system:python-capability",
    )
    if decision.get("valid") is True:
        return

    err_code = str(decision.get("error_code") or "AUTHORIZATION_REVOKED")
    if err_code in {"PERMISSION_DENIED", "KB_ACCESS_DENIED", "KB_ARCHIVED", "KB_CROSS_SCOPE", "SYSTEM_GOVERNANCE_REVOKED"}:
        http_code = status.HTTP_403_FORBIDDEN
    elif err_code in {"AUTHZ_UNAVAILABLE", "INTERNAL_AUTH_UNAVAILABLE"}:
        http_code = status.HTTP_503_SERVICE_UNAVAILABLE
    else:
        http_code = status.HTTP_401_UNAUTHORIZED
    raise DelegationVerificationError(
        str(decision.get("reason") or "委托已失效或被撤销"),
        status_code=http_code,
        error_code=err_code,
    )


def delegation_error_response(exc: DelegationVerificationError):
    return error_response(
        message=exc.message,
        code=exc.status_code,
        error_code=exc.error_code,
        details=exc.details or None,
    )
