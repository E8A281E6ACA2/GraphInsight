#!/usr/bin/env python3
"""Verify scripts/gi_cli.py header injection, secret non-disclosure, JSON output & build-graph --wait."""
from __future__ import annotations

import contextlib
import io
import json
import sys
import tempfile
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPTS_DIR = REPO_ROOT / "scripts"
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

import gi_cli  # noqa: E402


class _FakeHTTPResponse:
    def __init__(self, status: int, body: dict[str, Any]) -> None:
        self.status = status
        self._raw = json.dumps(body).encode("utf-8")

    def read(self) -> bytes:
        return self._raw

    def __enter__(self) -> "_FakeHTTPResponse":
        return self

    def __exit__(self, *_args: object) -> None:
        return None


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _run_with_capture(argv: list[str], client: gi_cli.CLIClient) -> tuple[int, str]:
    buf = io.StringIO()
    with contextlib.redirect_stdout(buf):
        rc = gi_cli.main(argv, client=client)
    return rc, buf.getvalue()


def main() -> int:
    recorded: list[tuple[str, str, dict[str, str], bytes | None]] = []
    poll_count = 0
    secret_key = "gi_live_11112222333344445555666677778888"

    def fake_urlopen(req: Any, timeout: float = 30.0) -> _FakeHTTPResponse:
        nonlocal poll_count
        url = str(req.full_url)
        method = str(req.get_method())
        headers = {k.lower(): v for k, v in req.header_items()}
        body = req.data
        recorded.append((method, url, headers, body))

        if url.endswith("/api/v1/mcp"):
            rpc = json.loads((body or b"{}").decode("utf-8"))
            if rpc.get("method") == "initialize":
                return _FakeHTTPResponse(200, {"jsonrpc": "2.0", "id": 1, "result": {"serverInfo": {"name": "GraphInsight MCP Server"}}})
            if rpc.get("method") == "tools/list":
                return _FakeHTTPResponse(200, {"jsonrpc": "2.0", "id": 1, "result": {"tools": [{"name": "list_knowledge_bases"}, {"name": "search_kb"}, {"name": "query_graph"}]}})
            return _FakeHTTPResponse(200, {"jsonrpc": "2.0", "id": 1, "result": {"structuredContent": {"knowledge_bases": [{"id": "kb-alpha"}]}}})
        if url.endswith("/api/docqa"):
            return _FakeHTTPResponse(200, {"code": 200, "data": {"answer": "OK"}})
        if url.endswith("/api/v1/admin/jobs/build-graph"):
            return _FakeHTTPResponse(202, {"code": 202, "data": {"job_id": "job-42", "status": "pending"}})
        if url.endswith("/api/v1/admin/jobs/job-42"):
            poll_count += 1
            state = "running" if poll_count == 1 else "completed"
            return _FakeHTTPResponse(200, {"code": 200, "data": {"job_id": "job-42", "status": state}})
        if url.endswith("/api/documents/upload"):
            return _FakeHTTPResponse(201, {"code": 201, "data": {"doc_id": "doc-1"}})
        return _FakeHTTPResponse(200, {"code": 200, "data": {"user": "admin"}})

    api_client = gi_cli.CLIClient(base_url="http://127.0.0.1:8081", api_key=secret_key, opener=fake_urlopen)

    for argv in (
        ["auth", "status"],
        ["kb", "list"],
        ["ask", "--question", "hello", "--kb-id", "kb-alpha"],
        ["mcp", "ping"],
        ["mcp", "tools"],
    ):
        rc, out = _run_with_capture(argv, api_client)
        _assert(rc == 0, f"{argv} failed rc={rc} out={out}")
        _assert(secret_key not in out, f"secret leaked in stdout for {argv}")
        json.loads(out)

    # Verify X-API-Key header injection
    _assert(all(h.get("x-api-key") == secret_key for _, _, h, _ in recorded), "missing X-API-Key header")

    # Verify upload + build-graph --wait with Bearer token
    jwt_secret = "jwt_secret_token_do_not_print"
    jwt_client = gi_cli.CLIClient(base_url="http://127.0.0.1:8081", token=jwt_secret, opener=fake_urlopen)
    with tempfile.NamedTemporaryFile("w", suffix=".txt", delete=False) as tmp:
        tmp.write("GraphInsight sample content")
        tmp_path = Path(tmp.name)
    try:
        rc, out = _run_with_capture(["kb", "upload", "kb-alpha", str(tmp_path)], jwt_client)
        _assert(rc == 0 and jwt_secret not in out, f"upload failed or leaked: {out}")
    finally:
        tmp_path.unlink(missing_ok=True)

    orig_sleep = gi_cli.time.sleep
    gi_cli.time.sleep = lambda _s: None
    try:
        rc, out = _run_with_capture(["kb", "build-graph", "kb-alpha", "--wait"], jwt_client)
    finally:
        gi_cli.time.sleep = orig_sleep
    _assert(rc == 0 and poll_count == 2 and '"completed"' in out and jwt_secret not in out, f"build-graph --wait failed: {out}")

    print("GI_CLI_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
