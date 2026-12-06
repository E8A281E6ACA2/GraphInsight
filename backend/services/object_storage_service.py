"""S3-compatible object storage driver (AWS SigV4) for Python data plane."""
from __future__ import annotations

from datetime import datetime, timezone
import hashlib
import hmac
import ipaddress
import os
from pathlib import Path
import tempfile
from typing import Any, Callable, Dict, Mapping, Optional
from urllib.parse import parse_qsl, quote, urlparse, urlunparse

import httpx


EMPTY_PAYLOAD_SHA256 = hashlib.sha256(b"").hexdigest()
_ALLOWED_PROVIDERS = {"minio", "s3", "oss"}
_BLOCKED_METADATA_HOSTS = {"169.254.169.254", "metadata.google.internal"}


def _clean_segment_group(raw: str, *, allow_empty: bool = True, field_name: str = "segment") -> str:
    trimmed = str(raw or "").strip()
    if not trimmed:
        if allow_empty:
            return ""
        raise ValueError(f"{field_name} cannot be empty")
    if trimmed.startswith("/") or trimmed.startswith("\\") or ":" in trimmed:
        raise ValueError(f"{field_name} contains invalid absolute path or drive separator")
    parts = []
    for seg in trimmed.replace("\\", "/").split("/"):
        if seg in {"", "."}:
            continue
        if seg == "..":
            raise ValueError(f"{field_name} cannot contain '..'")
        parts.append(seg)
    joined = "/".join(parts)
    if not joined and not allow_empty:
        raise ValueError(f"{field_name} cannot be empty")
    return joined


def build_object_key(prefix: str, kb_storage_prefix: str, relative_path: str) -> str:
    """Build normalized S3 object key matching Go buildDocumentObjectKey."""
    parts = []
    clean_prefix = _clean_segment_group(prefix, allow_empty=True, field_name="prefix")
    if clean_prefix:
        parts.append(clean_prefix)
    clean_kb = _clean_segment_group(kb_storage_prefix, allow_empty=True, field_name="kb_storage_prefix")
    if clean_kb:
        parts.append(clean_kb)
    clean_rel = _clean_segment_group(relative_path, allow_empty=False, field_name="relative_path")
    parts.append(clean_rel)
    return "/".join(parts)


def _validate_endpoint_url(raw_endpoint: str, *, use_ssl: bool) -> str:
    ep = str(raw_endpoint or "").strip()
    if not ep:
        raise ValueError("object storage endpoint is empty")
    if "://" not in ep:
        ep = ("https://" if use_ssl else "http://") + ep
    parsed = urlparse(ep)
    if parsed.scheme not in {"http", "https"}:
        raise ValueError(f"unsupported object storage scheme: {parsed.scheme}")
    host = (parsed.hostname or "").strip().lower()
    if not host:
        raise ValueError("object storage endpoint missing hostname")
    if host in _BLOCKED_METADATA_HOSTS:
        raise ValueError(f"blocked metadata host in object storage endpoint: {host}")
    try:
        ip_obj = ipaddress.ip_address(host)
        if ip_obj.is_link_local and str(ip_obj) == "169.254.169.254":
            raise ValueError("blocked link-local IMDS host")
    except ValueError as exc:
        if "blocked link-local" in str(exc):
            raise
    return ep


def build_object_url(storage_cfg: Mapping[str, Any], object_key: str) -> str:
    """Construct S3 request URL using path-style (default/MinIO) or virtual-hosted-style."""
    provider = str(storage_cfg.get("active_provider") or "").strip().lower()
    if provider not in _ALLOWED_PROVIDERS:
        raise ValueError(f"object storage not enabled for provider={provider!r}")

    endpoint = str(storage_cfg.get("endpoint") or "").strip()
    bucket = str(storage_cfg.get("bucket") or "").strip()
    if not bucket:
        raise ValueError("object storage bucket is empty")
    use_ssl = bool(storage_cfg.get("use_ssl", endpoint.lower().startswith("https://")))
    validated_ep = _validate_endpoint_url(endpoint, use_ssl=use_ssl)
    parsed = urlparse(validated_ep)

    clean_key = _clean_segment_group(object_key, allow_empty=False, field_name="object_key")
    encoded_key = "/".join(quote(seg, safe="") for seg in clean_key.split("/"))
    encoded_bucket = quote(bucket, safe="")

    path_style = bool(storage_cfg.get("path_style", True)) or provider == "minio"
    base_path = parsed.path.rstrip("/")
    netloc = parsed.netloc
    if path_style:
        full_path = f"{base_path}/{encoded_bucket}/{encoded_key}"
    else:
        netloc = f"{bucket}.{parsed.netloc}"
        full_path = f"{base_path}/{encoded_key}" if base_path else f"/{encoded_key}"

    return urlunparse((parsed.scheme, netloc, full_path, "", "", ""))


def _hmac_sha256(key: bytes, data: str) -> bytes:
    return hmac.new(key, data.encode("utf-8"), hashlib.sha256).digest()


def sign_s3_request_v4(
    method: str,
    url: str,
    region: str,
    access_key_id: str,
    secret_access_key: str,
    *,
    payload_hash: str = EMPTY_PAYLOAD_SHA256,
    now: Optional[datetime] = None,
) -> Dict[str, str]:
    """Generate AWS SigV4 headers matching Go signS3RequestV4WithPayloadHash."""
    ak = str(access_key_id or "").strip()
    sk = str(secret_access_key or "").strip()
    if not ak or not sk:
        return {}
    reg = str(region or "").strip() or "us-east-1"
    p_hash = str(payload_hash or "").strip() or EMPTY_PAYLOAD_SHA256

    ts = (now or datetime.now(timezone.utc)).astimezone(timezone.utc)
    amz_date = ts.strftime("%Y%m%dT%H%M%SZ")
    date_stamp = ts.strftime("%Y%m%d")

    parsed = urlparse(url)
    canonical_uri = parsed.path or "/"
    query_pairs = sorted(parse_qsl(parsed.query, keep_blank_values=True))
    canonical_query = "&".join(f"{quote(k, safe='')}={quote(v, safe='')}" for k, v in query_pairs)

    canonical_headers = f"host:{parsed.netloc}\nx-amz-content-sha256:{p_hash}\nx-amz-date:{amz_date}\n"
    signed_headers = "host;x-amz-content-sha256;x-amz-date"
    canonical_request = "\n".join(
        [
            str(method).upper(),
            canonical_uri,
            canonical_query,
            canonical_headers,
            signed_headers,
            p_hash,
        ]
    )

    scope = f"{date_stamp}/{reg}/s3/aws4_request"
    req_hash = hashlib.sha256(canonical_request.encode("utf-8")).hexdigest()
    string_to_sign = "\n".join(["AWS4-HMAC-SHA256", amz_date, scope, req_hash])

    k_date = _hmac_sha256(("AWS4" + sk).encode("utf-8"), date_stamp)
    k_region = _hmac_sha256(k_date, reg)
    k_service = _hmac_sha256(k_region, "s3")
    k_signing = _hmac_sha256(k_service, "aws4_request")
    signature = hmac.new(k_signing, string_to_sign.encode("utf-8"), hashlib.sha256).hexdigest()

    return {
        "Host": parsed.netloc,
        "X-Amz-Date": amz_date,
        "X-Amz-Content-Sha256": p_hash,
        "Authorization": (
            f"AWS4-HMAC-SHA256 Credential={ak}/{scope}, "
            f"SignedHeaders={signed_headers}, Signature={signature}"
        ),
    }


def download_object_to_path(
    storage_cfg: Mapping[str, Any],
    object_key: str,
    target_path: Path,
    *,
    timeout: float = 60.0,
) -> Path:
    """Download object via S3 GET and atomically write to target_path."""
    url = build_object_url(storage_cfg, object_key)
    headers = sign_s3_request_v4(
        "GET",
        url,
        str(storage_cfg.get("region") or "us-east-1"),
        str(storage_cfg.get("access_key_id") or ""),
        str(storage_cfg.get("secret_access_key") or ""),
    )

    dest = Path(target_path)
    dest.parent.mkdir(parents=True, exist_ok=True)
    tmp_path: Optional[Path] = None
    try:
        with httpx.Client(follow_redirects=False, timeout=timeout) as client:
            resp = client.get(url, headers=headers)
            if resp.status_code < 200 or resp.status_code >= 300:
                raise RuntimeError(f"object storage download failed (HTTP {resp.status_code})")
            fd, tmp_name = tempfile.mkstemp(prefix=".objdl-", dir=str(dest.parent))
            tmp_path = Path(tmp_name)
            with os.fdopen(fd, "wb") as fh:
                fh.write(resp.content)
        os.replace(str(tmp_path), str(dest))
        tmp_path = None
        return dest
    finally:
        if tmp_path is not None and tmp_path.exists():
            try:
                tmp_path.unlink()
            except OSError:
                pass


def delete_object(
    storage_cfg: Mapping[str, Any],
    object_key: str,
    *,
    timeout: float = 30.0,
) -> bool:
    """Delete object via S3 DELETE; treats 200/202/204/404 as success."""
    url = build_object_url(storage_cfg, object_key)
    headers = sign_s3_request_v4(
        "DELETE",
        url,
        str(storage_cfg.get("region") or "us-east-1"),
        str(storage_cfg.get("access_key_id") or ""),
        str(storage_cfg.get("secret_access_key") or ""),
    )
    with httpx.Client(follow_redirects=False, timeout=timeout) as client:
        resp = client.delete(url, headers=headers)
    if resp.status_code in {200, 202, 204, 404}:
        return True
    raise RuntimeError(f"object storage delete failed (HTTP {resp.status_code})")


def build_file_gc_deleter(storage_root: Optional[Path] = None) -> Callable[[str], None]:
    """Build GC file-leg deleter supporting local disk and configured S3/MinIO/OSS."""
    resolved_root = Path(storage_root).resolve() if storage_root is not None else None

    def _delete_artifact(artifact_key: str) -> None:
        clean_key = _clean_segment_group(artifact_key, allow_empty=False, field_name="artifact_key")
        if resolved_root is not None:
            candidate = (resolved_root / clean_key).resolve()
            if candidate != resolved_root and resolved_root in candidate.parents:
                if candidate.exists() and candidate.is_file():
                    candidate.unlink()

        from services import runtime_config

        storage_cfg = runtime_config.get_storage_runtime_config()
        if storage_cfg.get("enabled"):
            obj_key = build_object_key(str(storage_cfg.get("prefix") or ""), "", clean_key)
            delete_object(storage_cfg, obj_key)

    return _delete_artifact
