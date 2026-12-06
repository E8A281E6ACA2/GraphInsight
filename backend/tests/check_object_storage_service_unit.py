#!/usr/bin/env python3
"""Unit tests for Python S3/MinIO/OSS object storage driver and GC/materialization helpers."""
from __future__ import annotations

from datetime import datetime, timezone
from pathlib import Path
from types import SimpleNamespace
import sys
import tempfile
from unittest.mock import patch

BACKEND_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(BACKEND_ROOT))


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _check_key_and_url() -> None:
    from services.object_storage_service import build_object_key, build_object_url, sign_s3_request_v4

    key = build_object_key("tenant-data", "t-1/p-1/kb-a", "nested/file.pdf")
    _assert(key == "tenant-data/t-1/p-1/kb-a/nested/file.pdf", key)

    rejected = False
    try:
        build_object_key("tenant-data", "kb-a", "../secret.txt")
    except ValueError:
        rejected = True
    _assert(rejected, "traversal '..' must raise ValueError")

    url_path = build_object_url(
        {"active_provider": "minio", "endpoint": "http://127.0.0.1:9000", "bucket": "gi-bucket", "path_style": True},
        key,
    )
    _assert(url_path == "http://127.0.0.1:9000/gi-bucket/tenant-data/t-1/p-1/kb-a/nested/file.pdf", url_path)

    url_vhost = build_object_url(
        {"active_provider": "oss", "endpoint": "https://oss-cn-hangzhou.aliyuncs.com", "bucket": "gi-bkt", "path_style": False},
        key,
    )
    _assert(url_vhost == "https://gi-bkt.oss-cn-hangzhou.aliyuncs.com/tenant-data/t-1/p-1/kb-a/nested/file.pdf", url_vhost)

    imds_blocked = False
    try:
        build_object_url({"active_provider": "s3", "endpoint": "http://169.254.169.254", "bucket": "b"}, "a.txt")
    except ValueError:
        imds_blocked = True
    _assert(imds_blocked, "IMDS host 169.254.169.254 must be rejected")

    headers = sign_s3_request_v4(
        "GET",
        url_path,
        "us-east-1",
        "ak-test",
        "sk-test",
        now=datetime(2026, 12, 6, 12, 0, 0, tzinfo=timezone.utc),
    )
    _assert(headers["X-Amz-Date"] == "20261206T120000Z", headers)
    _assert(headers["Authorization"].startswith("AWS4-HMAC-SHA256 Credential=ak-test/20261206/us-east-1/s3/aws4_request"), headers)


def _check_download_delete_and_gc() -> None:
    from services.object_storage_service import build_file_gc_deleter, delete_object, download_object_to_path
    from services import document_registry

    captured = []

    class _FakeResp:
        def __init__(self, status_code: int, content: bytes = b""):
            self.status_code = status_code
            self.content = content

    class _FakeClient:
        def __init__(self, **_kwargs):
            pass

        def __enter__(self):
            return self

        def __exit__(self, *_args):
            return False

        def get(self, url, headers=None):
            captured.append(("GET", url, headers or {}))
            return _FakeResp(200, b"downloaded-pdf-bytes")

        def delete(self, url, headers=None):
            captured.append(("DELETE", url, headers or {}))
            return _FakeResp(204, b"")

    cfg = {
        "active_provider": "minio",
        "enabled": True,
        "endpoint": "http://127.0.0.1:9000",
        "bucket": "gi-bucket",
        "region": "us-east-1",
        "prefix": "data",
        "access_key_id": "minioadmin",
        "secret_access_key": "miniosecret",
        "use_ssl": False,
        "path_style": True,
    }

    with tempfile.TemporaryDirectory() as tmp, patch("services.object_storage_service.httpx.Client", _FakeClient):
        dest = Path(tmp) / "kb-a" / "doc.pdf"
        out = download_object_to_path(cfg, "data/kb-a/doc.pdf", dest)
        _assert(out.read_bytes() == b"downloaded-pdf-bytes", out)

        _assert(delete_object(cfg, "data/kb-a/doc.pdf") is True, "delete should return True on 204")

        doc = SimpleNamespace(doc_id="doc-1", kb_id="kb-a", relative_path="missing.txt")
        kb = SimpleNamespace(id="kb-a", storage_prefix="t-1/p-1/kb-a")
        missing_target = Path(tmp) / "missing.txt"
        with patch("services.runtime_config.get_storage_runtime_config", return_value=cfg):
            mat_ok = document_registry.materialize_remote_document_if_needed(doc, kb, missing_target)
            _assert(mat_ok and missing_target.read_bytes() == b"downloaded-pdf-bytes", mat_ok)

            # GC deleter must clean up both local file (if present under root) and remote S3 object
            local_gc_file = Path(tmp) / "t-1/p-1/kb-a/doc.pdf"
            local_gc_file.parent.mkdir(parents=True, exist_ok=True)
            local_gc_file.write_bytes(b"gc-target")
            deleter = build_file_gc_deleter(storage_root=Path(tmp))
            deleter("t-1/p-1/kb-a/doc.pdf")
            _assert(not local_gc_file.exists(), "GC deleter did not unlink local file")

    methods = [m for m, _, _ in captured]
    _assert(methods == ["GET", "DELETE", "GET", "DELETE"], methods)
    for _m, _u, hdrs in captured:
        _assert(hdrs.get("Authorization", "").startswith("AWS4-HMAC-SHA256 "), hdrs)


def main() -> int:
    _check_key_and_url()
    _check_download_delete_and_gc()
    print("OBJECT_STORAGE_SERVICE_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
