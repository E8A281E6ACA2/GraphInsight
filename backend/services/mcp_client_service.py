"""Clean-room MCP client service, SSRF validator, and HMAC approval gate (GI-WO-120.02)."""
from __future__ import annotations

import base64
import hashlib
import hmac
import ipaddress
import json
import os
import secrets
import socket
import threading
import time
from collections import OrderedDict
from dataclasses import dataclass, field
from typing import Any, Callable, Dict, List, Optional, Tuple
from urllib.parse import urlparse

import httpx


MAX_MCP_RESPONSE_BYTES = 1024 * 1024  # 1 MiB strict cap
MIN_MCP_TIMEOUT_SECONDS = 1.0
MAX_MCP_TIMEOUT_SECONDS = 60.0
DEFAULT_MCP_TIMEOUT_SECONDS = 15.0

ALLOWED_MCP_TRANSPORTS = frozenset({"sse", "streamable_http", "stdio"})
ALLOWED_MCP_PERMISSION_MODES = frozenset({"read_only", "confirm_before_write", "auto"})

_MODEL_KEY_KDF_PREFIX = "graphinsight:model-registry:aead:v1:"
_MODEL_CIPHERTEXT_PREFIX = "enc:v1:"
_MCP_APPROVAL_KDF_PREFIX = "graphinsight:mcp-approval:hmac:v1:"
_MCP_APPROVAL_TOKEN_PREFIX = "mcpapp.v1."

_CGNAT_NET = ipaddress.ip_network("100.64.0.0/10")
_ZERO_NET_V4 = ipaddress.ip_network("0.0.0.0/8")
_IMDS_NET_V6 = ipaddress.ip_network("fd00:ec2::254/128")


class MCPClientError(RuntimeError):
    """Base error raised by MCP client validation or transport."""


class MCPSSRFError(MCPClientError):
    """Raised when an MCP endpoint violates SSRF protections."""


class MCPStdioDisabledError(MCPClientError):
    """Raised when stdio transport is attempted without MCP_ALLOW_STDIO=true."""


class MCPApprovalError(ValueError):
    """Raised when an MCP approval token is missing, invalid, expired, or replayed."""


@dataclass(frozen=True)
class MCPDiscoveredTool:
    tool_name: str
    description: str = ""
    input_schema: Dict[str, Any] = field(default_factory=dict)

    def to_dict(self) -> Dict[str, Any]:
        return {
            "tool_name": self.tool_name,
            "description": self.description,
            "input_schema": dict(self.input_schema),
        }


@dataclass(frozen=True)
class MCPDiscoveryResult:
    ok: bool
    tools: List[MCPDiscoveredTool] = field(default_factory=list)
    sync_status: str = "success"
    error_code: str = ""
    error_message: str = ""

    def to_dict(self) -> Dict[str, Any]:
        return {
            "ok": self.ok,
            "tools": [t.to_dict() for t in self.tools],
            "sync_status": self.sync_status,
            "error_code": self.error_code,
            "error_message": self.error_message,
        }


@dataclass(frozen=True)
class MCPInvocationResult:
    ok: bool
    server_uid: str
    tool_name: str
    output: Any = None
    error_code: str = ""
    error_message: str = ""
    is_error: bool = False

    def to_dict(self) -> Dict[str, Any]:
        return {
            "ok": self.ok,
            "server_uid": self.server_uid,
            "tool_name": self.tool_name,
            "output": self.output,
            "error_code": self.error_code,
            "error_message": self.error_message,
            "is_error": self.is_error,
        }


def is_stdio_transport_allowed() -> bool:
    return str(os.environ.get("MCP_ALLOW_STDIO") or "").strip().lower() in {"1", "true", "yes", "on"}


def clamp_mcp_timeout(timeout_seconds: Optional[float]) -> float:
    if timeout_seconds is None:
        return DEFAULT_MCP_TIMEOUT_SECONDS
    try:
        val = float(timeout_seconds)
    except (TypeError, ValueError):
        return DEFAULT_MCP_TIMEOUT_SECONDS
    if val < MIN_MCP_TIMEOUT_SECONDS:
        return MIN_MCP_TIMEOUT_SECONDS
    if val > MAX_MCP_TIMEOUT_SECONDS:
        return MAX_MCP_TIMEOUT_SECONDS
    return val


def _unwrap_ip(ip_obj: ipaddress.IPv4Address | ipaddress.IPv6Address) -> ipaddress.IPv4Address | ipaddress.IPv6Address:
    if isinstance(ip_obj, ipaddress.IPv6Address) and ip_obj.ipv4_mapped is not None:
        return ip_obj.ipv4_mapped
    return ip_obj


def is_blocked_mcp_ip(
    ip_obj: ipaddress.IPv4Address | ipaddress.IPv6Address,
    *,
    allow_private_hosts: bool = False,
) -> Tuple[bool, str]:
    """ADV-17A-06: Link-local / IMDS / multicast / unspecified / CGNAT ALWAYS blocked even when allow_private_hosts=True."""
    addr = _unwrap_ip(ip_obj)
    if addr.is_unspecified or (isinstance(addr, ipaddress.IPv4Address) and addr in _ZERO_NET_V4):
        return True, "unspecified_ip"
    if addr.is_multicast:
        return True, "multicast_ip"
    if addr.is_link_local:
        return True, "link_local_metadata_ip"
    if isinstance(addr, ipaddress.IPv6Address) and addr in _IMDS_NET_V6:
        return True, "imds_ipv6_blocked"
    if isinstance(addr, ipaddress.IPv4Address) and addr in _CGNAT_NET:
        return True, "cgnat_ip"
    if not allow_private_hosts and (addr.is_private or addr.is_loopback):
        return True, "private_or_loopback_ip"
    return False, ""


def validate_mcp_endpoint_url(
    raw_url: str,
    *,
    allow_private_hosts: bool = False,
    resolver: Optional[Callable[..., List[Tuple[Any, ...]]]] = None,
) -> str:
    """Validate MCP HTTP/SSE URL with DNS resolution and unconditional link-local SSRF blocking."""
    candidate = str(raw_url or "").strip()
    if not candidate:
        raise MCPSSRFError("MCP endpoint_url is required")
    parsed = urlparse(candidate)
    if parsed.scheme.lower() not in {"http", "https"}:
        raise MCPSSRFError(f"MCP endpoint_url scheme not allowed: {parsed.scheme!r}")
    if parsed.username or parsed.password:
        raise MCPSSRFError("MCP endpoint_url must not embed userinfo credentials")
    hostname = (parsed.hostname or "").strip().rstrip(".")
    if not hostname:
        raise MCPSSRFError("MCP endpoint_url missing hostname")

    port = parsed.port or (443 if parsed.scheme.lower() == "https" else 80)

    try:
        literal_ip = ipaddress.ip_address(hostname)
    except ValueError:
        literal_ip = None

    if literal_ip is not None:
        blocked, reason = is_blocked_mcp_ip(literal_ip, allow_private_hosts=allow_private_hosts)
        if blocked:
            raise MCPSSRFError(f"MCP endpoint IP blocked ({reason})")
        return candidate

    low_host = hostname.lower()
    if not allow_private_hosts and (
        low_host == "localhost"
        or low_host.endswith(".localhost")
        or low_host.endswith(".local")
        or low_host.endswith(".internal")
    ):
        raise MCPSSRFError(f"MCP endpoint hostname blocked: {hostname}")

    resolve_fn = resolver or socket.getaddrinfo
    try:
        infos = resolve_fn(hostname, port, type=socket.SOCK_STREAM)
    except OSError as exc:
        raise MCPSSRFError(f"MCP endpoint DNS resolution failed: {exc}") from exc
    if not infos:
        raise MCPSSRFError("MCP endpoint DNS resolution returned no addresses")

    for info in infos:
        sockaddr = info[4]
        if not sockaddr:
            continue
        ip_str = str(sockaddr[0]).split("%", 1)[0]
        try:
            ip_obj = ipaddress.ip_address(ip_str)
        except ValueError as exc:
            raise MCPSSRFError(f"invalid resolved IP address: {ip_str!r}") from exc
        blocked, reason = is_blocked_mcp_ip(ip_obj, allow_private_hosts=allow_private_hosts)
        if blocked:
            raise MCPSSRFError(f"MCP endpoint resolved to blocked IP ({reason})")

    return candidate


def mask_secret_value(raw: str) -> str:
    s = str(raw or "").strip()
    if not s:
        return ""
    if len(s) <= 8:
        return "****"
    return f"{s[:4]}****{s[-4:]}"


def mask_auth_headers(headers: Optional[Dict[str, str]]) -> Dict[str, str]:
    if not headers:
        return {}
    return {str(k).strip(): mask_secret_value(str(v)) for k, v in headers.items() if str(k).strip()}


def sanitize_mcp_error(message: str, secrets_to_redact: Optional[Dict[str, str]] = None) -> str:
    cleaned = str(message or "").strip()
    if secrets_to_redact:
        for val in secrets_to_redact.values():
            s = str(val or "").strip()
            if len(s) >= 4 and s in cleaned:
                cleaned = cleaned.replace(s, "[REDACTED]")
    return cleaned[:400]


def decrypt_mcp_auth_headers(admin_secret_key: str, encoded: str) -> Dict[str, str]:
    trimmed = str(encoded or "").strip()
    if not trimmed:
        return {}
    if not trimmed.startswith(_MODEL_CIPHERTEXT_PREFIX):
        raise MCPClientError("unsupported auth_headers ciphertext prefix")
    secret = str(admin_secret_key or "").strip()
    if not secret:
        raise MCPClientError("ADMIN_SECRET_KEY unavailable for MCP header decryption")

    from cryptography.hazmat.primitives.ciphers.aead import AESGCM

    key = hashlib.sha256((_MODEL_KEY_KDF_PREFIX + secret).encode("utf-8")).digest()
    b64_part = trimmed[len(_MODEL_CIPHERTEXT_PREFIX):]
    blob = base64.urlsafe_b64decode(b64_part + "=" * ((-len(b64_part)) % 4))
    if len(blob) <= 12:
        raise MCPClientError("invalid MCP ciphertext blob")
    nonce, ciphertext = blob[:12], blob[12:]
    plaintext = AESGCM(key).decrypt(nonce, ciphertext, None).decode("utf-8")
    parsed = json.loads(plaintext)
    if not isinstance(parsed, dict):
        raise MCPClientError("decrypted MCP auth headers must be a JSON object")
    return {str(k): str(v) for k, v in parsed.items() if str(k).strip()}


def compute_mcp_args_sha256(arguments: Optional[Dict[str, Any]]) -> str:
    canonical = json.dumps(arguments or {}, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


def _derive_mcp_approval_key(secret: str) -> bytes:
    clean = str(secret or "").strip()
    if not clean:
        raise MCPApprovalError("approval signing secret is empty")
    return hashlib.sha256((_MCP_APPROVAL_KDF_PREFIX + clean).encode("utf-8")).digest()


def _b64url_encode(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def _b64url_decode(encoded: str) -> bytes:
    padded = encoded + "=" * ((-len(encoded)) % 4)
    return base64.urlsafe_b64decode(padded.encode("ascii"))


class _SingleUseJTICache:
    """Bounded thread-safe single-use JTI store for MCP approval tokens."""

    def __init__(self, max_entries: int = 8192) -> None:
        self._lock = threading.Lock()
        self._seen: OrderedDict[str, int] = OrderedDict()
        self._max = max_entries

    def check_and_consume(self, jti: str, exp: int, now_ts: int) -> bool:
        with self._lock:
            stale = [k for k, v in self._seen.items() if v < now_ts]
            for k in stale:
                self._seen.pop(k, None)
            if jti in self._seen:
                return False
            self._seen[jti] = exp
            while len(self._seen) > self._max:
                self._seen.popitem(last=False)
            return True


_DEFAULT_JTI_CACHE = _SingleUseJTICache()


def issue_mcp_approval_token(
    secret: str,
    *,
    principal_id: int,
    server_uid: str,
    tool_name: str,
    arguments: Optional[Dict[str, Any]] = None,
    args_sha256: Optional[str] = None,
    ttl_seconds: int = 300,
    now_ts: Optional[int] = None,
) -> str:
    """Issue an HMAC-SHA256 approval token matching Go IssueMCPApprovalToken."""
    key = _derive_mcp_approval_key(secret)
    current = int(now_ts if now_ts is not None else time.time())
    exp = current + max(10, min(int(ttl_seconds), 3600))
    digest = args_sha256 or compute_mcp_args_sha256(arguments)
    payload = {
        "args_sha256": digest,
        "exp": exp,
        "jti": secrets.token_hex(8),
        "principal_id": int(principal_id),
        "server_uid": str(server_uid).strip(),
        "tool_name": str(tool_name).strip(),
    }
    payload_bytes = json.dumps(payload, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    payload_b64 = _b64url_encode(payload_bytes)
    sig = hmac.new(key, payload_b64.encode("ascii"), hashlib.sha256).digest()
    return f"{_MCP_APPROVAL_TOKEN_PREFIX}{payload_b64}.{_b64url_encode(sig)}"


def verify_mcp_approval_token(
    secret: str,
    token: str,
    *,
    principal_id: int,
    server_uid: str,
    tool_name: str,
    arguments: Optional[Dict[str, Any]] = None,
    args_sha256: Optional[str] = None,
    consume: bool = True,
    now_ts: Optional[int] = None,
) -> Dict[str, Any]:
    """Verify single-use HMAC approval token bound to (principal_id, server_uid, tool_name, args_sha256, exp)."""
    raw = str(token or "").strip()
    if not raw.startswith(_MCP_APPROVAL_TOKEN_PREFIX):
        raise MCPApprovalError("invalid approval token prefix")
    rest = raw[len(_MCP_APPROVAL_TOKEN_PREFIX):]
    parts = rest.split(".")
    if len(parts) != 2 or not parts[0] or not parts[1]:
        raise MCPApprovalError("malformed approval token")
    payload_b64, sig_b64 = parts

    key = _derive_mcp_approval_key(secret)
    expected_sig = _b64url_encode(hmac.new(key, payload_b64.encode("ascii"), hashlib.sha256).digest())
    if not hmac.compare_digest(sig_b64, expected_sig):
        raise MCPApprovalError("approval token signature mismatch")

    try:
        claims = json.loads(_b64url_decode(payload_b64).decode("utf-8"))
    except Exception as exc:
        raise MCPApprovalError("invalid approval token payload") from exc
    if not isinstance(claims, dict):
        raise MCPApprovalError("approval token claims must be a JSON object")

    current = int(now_ts if now_ts is not None else time.time())
    exp = int(claims.get("exp") or 0)
    if exp < current:
        raise MCPApprovalError("approval token expired")

    expected_digest = args_sha256 or compute_mcp_args_sha256(arguments)
    if int(claims.get("principal_id") or -1) != int(principal_id):
        raise MCPApprovalError("approval token principal mismatch")
    if str(claims.get("server_uid") or "") != str(server_uid).strip():
        raise MCPApprovalError("approval token server_uid mismatch")
    if str(claims.get("tool_name") or "") != str(tool_name).strip():
        raise MCPApprovalError("approval token tool_name mismatch")
    if not hmac.compare_digest(str(claims.get("args_sha256") or ""), expected_digest):
        raise MCPApprovalError("approval token arguments digest mismatch")

    jti = str(claims.get("jti") or "").strip()
    if not jti:
        raise MCPApprovalError("approval token missing jti")
    if consume and not _DEFAULT_JTI_CACHE.check_and_consume(jti, exp, current):
        raise MCPApprovalError("approval token already consumed")
    return claims


def _read_bounded_json(response: httpx.Response, max_bytes: int = MAX_MCP_RESPONSE_BYTES) -> Dict[str, Any]:
    content_length = response.headers.get("content-length")
    if content_length:
        try:
            if int(content_length) > max_bytes:
                raise MCPClientError(f"MCP response exceeds {max_bytes} bytes limit")
        except ValueError:
            pass
    raw_bytes = response.content if hasattr(response, "content") else b""
    if len(raw_bytes) > max_bytes:
        raise MCPClientError(f"MCP response exceeds {max_bytes} bytes limit")
    parsed = json.loads(raw_bytes.decode("utf-8"))
    if not isinstance(parsed, dict):
        raise MCPClientError("MCP JSON-RPC payload must be a JSON object")
    return parsed


class MCPClientService:
    """Clean-room JSON-RPC 2.0 MCP discovery and invocation adapter."""

    def discover_tools(
        self,
        *,
        server_uid: str,
        transport: str,
        endpoint_url: str,
        auth_headers: Optional[Dict[str, str]] = None,
        timeout_seconds: float = DEFAULT_MCP_TIMEOUT_SECONDS,
        allow_private_hosts: bool = False,
        http_client: Optional[httpx.Client] = None,
        resolver: Optional[Callable[..., List[Tuple[Any, ...]]]] = None,
    ) -> MCPDiscoveryResult:
        tmode = str(transport or "").strip().lower()
        if tmode not in ALLOWED_MCP_TRANSPORTS:
            return MCPDiscoveryResult(ok=False, sync_status="failed", error_code="INVALID_TRANSPORT", error_message=f"unsupported transport: {tmode}")
        if tmode == "stdio":
            if not is_stdio_transport_allowed():
                return MCPDiscoveryResult(ok=False, sync_status="failed", error_code="STDIO_TRANSPORT_DISABLED", error_message="stdio transport disabled")
            return MCPDiscoveryResult(ok=False, sync_status="failed", error_code="STDIO_UNSUPPORTED_RUNTIME", error_message="stdio runtime not configured")

        try:
            clean_url = validate_mcp_endpoint_url(
                endpoint_url,
                allow_private_hosts=allow_private_hosts,
                resolver=resolver,
            )
        except MCPSSRFError as exc:
            return MCPDiscoveryResult(ok=False, sync_status="unreachable", error_code="MCP_SSRF_BLOCKED", error_message=sanitize_mcp_error(str(exc), auth_headers))

        bounded_timeout = clamp_mcp_timeout(timeout_seconds)
        headers = {"Content-Type": "application/json", "Accept": "application/json"}
        if auth_headers:
            for k, v in auth_headers.items():
                if str(k).strip():
                    headers[str(k).strip()] = str(v)

        payload = {"jsonrpc": "2.0", "id": f"disc-{server_uid}", "method": "tools/list", "params": {}}
        close_client = False
        client = http_client
        if client is None:
            client = httpx.Client(timeout=bounded_timeout, follow_redirects=False)
            close_client = True

        try:
            resp = client.post(clean_url, json=payload, headers=headers, timeout=bounded_timeout)
            resp.raise_for_status()
            rpc = _read_bounded_json(resp, MAX_MCP_RESPONSE_BYTES)
            if "error" in rpc and rpc["error"]:
                return MCPDiscoveryResult(
                    ok=False,
                    sync_status="failed",
                    error_code="MCP_RPC_ERROR",
                    error_message=sanitize_mcp_error(str(rpc["error"]), auth_headers),
                )
            result_obj = rpc.get("result")
            if not isinstance(result_obj, dict) or not isinstance(result_obj.get("tools"), list):
                return MCPDiscoveryResult(
                    ok=False,
                    sync_status="failed",
                    error_code="MCP_MALFORMED_RESPONSE",
                    error_message="tools/list missing result.tools list",
                )
            tools: List[MCPDiscoveredTool] = []
            for raw_tool in result_obj["tools"]:
                if not isinstance(raw_tool, dict):
                    continue
                tname = str(raw_tool.get("name") or "").strip()
                if not tname:
                    continue
                schema = raw_tool.get("inputSchema") or raw_tool.get("input_schema") or {}
                if not isinstance(schema, dict):
                    schema = {}
                tools.append(
                    MCPDiscoveredTool(
                        tool_name=tname[:128],
                        description=str(raw_tool.get("description") or "")[:1000],
                        input_schema=schema,
                    )
                )
            return MCPDiscoveryResult(ok=True, tools=tools, sync_status="success")
        except httpx.TimeoutException as exc:
            return MCPDiscoveryResult(ok=False, sync_status="timeout", error_code="MCP_TIMEOUT", error_message=sanitize_mcp_error(str(exc), auth_headers))
        except Exception as exc:
            return MCPDiscoveryResult(ok=False, sync_status="failed", error_code="MCP_DISCOVERY_ERROR", error_message=sanitize_mcp_error(str(exc), auth_headers))
        finally:
            if close_client and client is not None:
                client.close()

    def invoke_tool(
        self,
        *,
        server_uid: str,
        transport: str,
        endpoint_url: str,
        tool_name: str,
        arguments: Optional[Dict[str, Any]] = None,
        auth_headers: Optional[Dict[str, str]] = None,
        timeout_seconds: float = DEFAULT_MCP_TIMEOUT_SECONDS,
        allow_private_hosts: bool = False,
        http_client: Optional[httpx.Client] = None,
        resolver: Optional[Callable[..., List[Tuple[Any, ...]]]] = None,
    ) -> MCPInvocationResult:
        tmode = str(transport or "").strip().lower()
        if tmode not in ALLOWED_MCP_TRANSPORTS:
            return MCPInvocationResult(ok=False, server_uid=server_uid, tool_name=tool_name, error_code="INVALID_TRANSPORT", error_message="unsupported transport", is_error=True)
        if tmode == "stdio":
            if not is_stdio_transport_allowed():
                return MCPInvocationResult(ok=False, server_uid=server_uid, tool_name=tool_name, error_code="STDIO_TRANSPORT_DISABLED", error_message="stdio transport disabled", is_error=True)
            return MCPInvocationResult(ok=False, server_uid=server_uid, tool_name=tool_name, error_code="STDIO_UNSUPPORTED_RUNTIME", error_message="stdio runtime not configured", is_error=True)

        try:
            clean_url = validate_mcp_endpoint_url(
                endpoint_url,
                allow_private_hosts=allow_private_hosts,
                resolver=resolver,
            )
        except MCPSSRFError as exc:
            return MCPInvocationResult(ok=False, server_uid=server_uid, tool_name=tool_name, error_code="MCP_SSRF_BLOCKED", error_message=sanitize_mcp_error(str(exc), auth_headers), is_error=True)

        bounded_timeout = clamp_mcp_timeout(timeout_seconds)
        headers = {"Content-Type": "application/json", "Accept": "application/json"}
        if auth_headers:
            for k, v in auth_headers.items():
                if str(k).strip():
                    headers[str(k).strip()] = str(v)

        payload = {
            "jsonrpc": "2.0",
            "id": f"call-{server_uid}-{tool_name}",
            "method": "tools/call",
            "params": {"name": tool_name, "arguments": dict(arguments or {})},
        }
        close_client = False
        client = http_client
        if client is None:
            client = httpx.Client(timeout=bounded_timeout, follow_redirects=False)
            close_client = True

        try:
            resp = client.post(clean_url, json=payload, headers=headers, timeout=bounded_timeout)
            resp.raise_for_status()
            rpc = _read_bounded_json(resp, MAX_MCP_RESPONSE_BYTES)
            if "error" in rpc and rpc["error"]:
                return MCPInvocationResult(
                    ok=False,
                    server_uid=server_uid,
                    tool_name=tool_name,
                    error_code="MCP_RPC_ERROR",
                    error_message=sanitize_mcp_error(str(rpc["error"]), auth_headers),
                    is_error=True,
                )
            if "result" not in rpc:
                return MCPInvocationResult(
                    ok=False,
                    server_uid=server_uid,
                    tool_name=tool_name,
                    error_code="MCP_MALFORMED_RESPONSE",
                    error_message="tools/call missing result field",
                    is_error=True,
                )
            res_obj = rpc.get("result")
            is_err = bool(res_obj.get("isError")) if isinstance(res_obj, dict) else False
            return MCPInvocationResult(
                ok=not is_err,
                server_uid=server_uid,
                tool_name=tool_name,
                output=res_obj,
                error_code="MCP_TOOL_REPORTED_ERROR" if is_err else "",
                is_error=is_err,
            )
        except httpx.TimeoutException as exc:
            return MCPInvocationResult(ok=False, server_uid=server_uid, tool_name=tool_name, error_code="MCP_TIMEOUT", error_message=sanitize_mcp_error(str(exc), auth_headers), is_error=True)
        except Exception as exc:
            return MCPInvocationResult(ok=False, server_uid=server_uid, tool_name=tool_name, error_code="MCP_INVOCATION_ERROR", error_message=sanitize_mcp_error(str(exc), auth_headers), is_error=True)
        finally:
            if close_client and client is not None:
                client.close()
