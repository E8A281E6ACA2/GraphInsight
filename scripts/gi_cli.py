#!/usr/bin/env python3
"""GraphInsight Thin CLI (pure Python stdlib, GI-WO-130.02)."""
from __future__ import annotations

import argparse
import json
import mimetypes
import os
import sys
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path
from typing import Any, Callable


DEFAULT_BASE_URL = "http://127.0.0.1:8081"


def _scrub_secret(text: str, secrets: tuple[str, ...]) -> str:
    out = str(text or "")
    for sec in secrets:
        s = str(sec or "").strip()
        if s:
            out = out.replace(s, "[REDACTED]")
    return out


class CLIClient:
    """Thin stdlib HTTP client for GraphInsight Go control-plane & MCP endpoints."""

    def __init__(
        self,
        base_url: str | None = None,
        api_key: str | None = None,
        token: str | None = None,
        timeout: float = 30.0,
        opener: Callable[..., Any] | None = None,
    ) -> None:
        raw_base = (base_url if base_url is not None else os.environ.get("GI_BASE_URL", "")) or DEFAULT_BASE_URL
        self.base_url = raw_base.strip().rstrip("/")
        self.api_key = (api_key if api_key is not None else os.environ.get("GI_API_KEY", "")).strip()
        self.token = (token if token is not None else os.environ.get("GI_TOKEN", "")).strip()
        self.timeout = timeout
        self._opener = opener or urllib.request.urlopen

    def _auth_headers(self) -> dict[str, str]:
        headers: dict[str, str] = {"Accept": "application/json"}
        if self.api_key:
            headers["X-API-Key"] = self.api_key
        elif self.token:
            headers["Authorization"] = f"Bearer {self.token}"
        return headers

    def request_bytes(
        self,
        method: str,
        path: str,
        *,
        body: bytes | None = None,
        headers: dict[str, str] | None = None,
    ) -> tuple[int, dict[str, Any]]:
        url = f"{self.base_url}{path}"
        merged = self._auth_headers()
        if headers:
            merged.update(headers)
        req = urllib.request.Request(url=url, data=body, headers=merged, method=method.upper())
        try:
            with self._opener(req, timeout=self.timeout) as resp:
                status = int(getattr(resp, "status", 200))
                raw = resp.read().decode("utf-8", errors="replace")
        except urllib.error.HTTPError as exc:
            status = int(exc.code)
            raw = exc.read().decode("utf-8", errors="replace") if exc.fp else str(exc)
        except urllib.error.URLError as exc:
            safe_reason = _scrub_secret(str(exc.reason), (self.api_key, self.token))
            raise RuntimeError(f"request failed ({method} {path}): {safe_reason}") from None

        safe_raw = _scrub_secret(raw, (self.api_key, self.token))
        if not safe_raw.strip():
            return status, {}
        try:
            parsed = json.loads(safe_raw)
        except ValueError:
            parsed = {"raw": safe_raw}
        return status, parsed if isinstance(parsed, dict) else {"data": parsed}

    def request_json(
        self,
        method: str,
        path: str,
        *,
        payload: dict[str, Any] | None = None,
        headers: dict[str, str] | None = None,
    ) -> tuple[int, dict[str, Any]]:
        req_headers = dict(headers or {})
        body: bytes | None = None
        if payload is not None:
            body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
            req_headers["Content-Type"] = "application/json; charset=utf-8"
        return self.request_bytes(method, path, body=body, headers=req_headers)

    def upload_file(self, kb_id: str, file_path: Path) -> tuple[int, dict[str, Any]]:
        if not file_path.is_file():
            raise FileNotFoundError(f"file not found: {file_path}")
        boundary = f"----GraphInsightCLI{uuid.uuid4().hex}"
        mime_type, _ = mimetypes.guess_type(str(file_path))
        ctype = mime_type or "application/octet-stream"
        file_bytes = file_path.read_bytes()
        parts = [
            f"--{boundary}\r\n".encode("utf-8"),
            f'Content-Disposition: form-data; name="kb_id"\r\n\r\n{kb_id}\r\n'.encode("utf-8"),
            f"--{boundary}\r\n".encode("utf-8"),
            (
                f'Content-Disposition: form-data; name="file"; filename="{file_path.name}"\r\n'
                f"Content-Type: {ctype}\r\n\r\n"
            ).encode("utf-8"),
            file_bytes,
            f"\r\n--{boundary}--\r\n".encode("utf-8"),
        ]
        body = b"".join(parts)
        return self.request_bytes(
            "POST",
            "/api/documents/upload",
            body=body,
            headers={
                "Content-Type": f"multipart/form-data; boundary={boundary}",
                "X-KB-ID": kb_id,
            },
        )


def _mcp_rpc(client: CLIClient, method: str, params: dict[str, Any] | None = None) -> tuple[int, dict[str, Any]]:
    payload: dict[str, Any] = {"jsonrpc": "2.0", "id": 1, "method": method}
    if params is not None:
        payload["params"] = params
    return client.request_json("POST", "/api/v1/mcp", payload=payload)


def _cmd_auth_status(client: CLIClient) -> int:
    auth_mode = "api_key" if client.api_key else ("bearer_token" if client.token else "none")
    if client.api_key:
        status, data = _mcp_rpc(client, "initialize")
    elif client.token:
        status, data = client.request_json("GET", "/api/v1/admin/auth/me")
    else:
        status, data = client.request_json("GET", "/health")
    print(
        json.dumps(
            {
                "base_url": client.base_url,
                "auth_mode": auth_mode,
                "authenticated": status < 400 and auth_mode != "none",
                "status_code": status,
                "response": data,
            },
            ensure_ascii=False,
            indent=2,
        )
    )
    return 0 if status < 400 else 1


def _cmd_kb_list(client: CLIClient) -> int:
    if client.api_key:
        status, data = _mcp_rpc(client, "tools/call", {"name": "list_knowledge_bases", "arguments": {}})
    else:
        status, data = client.request_json("GET", "/api/workspace/knowledge-bases")
    print(json.dumps(data, ensure_ascii=False, indent=2))
    return 0 if status < 400 else 1


def _cmd_kb_upload(client: CLIClient, kb_id: str, file_path: str) -> int:
    status, data = client.upload_file(kb_id, Path(file_path))
    print(json.dumps(data, ensure_ascii=False, indent=2))
    return 0 if status < 400 else 1


def _cmd_kb_build_graph(
    client: CLIClient,
    kb_id: str,
    wait: bool,
    poll_interval: float = 1.0,
    max_polls: int = 120,
) -> int:
    status, data = client.request_json(
        "POST",
        "/api/v1/admin/jobs/build-graph",
        payload={"kb_id": kb_id},
        headers={"X-KB-ID": kb_id},
    )
    if status >= 400:
        print(json.dumps(data, ensure_ascii=False, indent=2))
        return 1
    job_data = data.get("data") if isinstance(data.get("data"), dict) else data
    job_id = str((job_data or {}).get("job_id") or (job_data or {}).get("id") or "").strip()
    if wait and job_id:
        for _ in range(max_polls):
            p_status, p_data = client.request_json(
                "GET",
                f"/api/v1/admin/jobs/{job_id}",
                headers={"X-KB-ID": kb_id},
            )
            inner = p_data.get("data") if isinstance(p_data.get("data"), dict) else p_data
            state = str((inner or {}).get("status") or (inner or {}).get("state") or "").lower()
            if p_status >= 400 or state in {"completed", "succeeded", "failed", "cancelled"}:
                print(json.dumps(p_data, ensure_ascii=False, indent=2))
                return 0 if p_status < 400 and state in {"completed", "succeeded"} else 1
            time.sleep(poll_interval)
    print(json.dumps(data, ensure_ascii=False, indent=2))
    return 0


def _cmd_ask(client: CLIClient, question: str, kb_id: str | None, top_k: int) -> int:
    payload: dict[str, Any] = {"question": question, "top_k": top_k}
    headers: dict[str, str] = {}
    if kb_id:
        payload["kb_id"] = kb_id
        payload["kb_ids"] = [kb_id]
        headers["X-KB-ID"] = kb_id
    status, data = client.request_json("POST", "/api/docqa", payload=payload, headers=headers)
    print(json.dumps(data, ensure_ascii=False, indent=2))
    return 0 if status < 400 else 1


def _cmd_mcp_ping(client: CLIClient) -> int:
    status, data = _mcp_rpc(client, "initialize")
    print(json.dumps(data, ensure_ascii=False, indent=2))
    return 0 if status < 400 else 1


def _cmd_mcp_tools(client: CLIClient) -> int:
    status, data = _mcp_rpc(client, "tools/list")
    print(json.dumps(data, ensure_ascii=False, indent=2))
    return 0 if status < 400 else 1


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="gi_cli.py", description="GraphInsight CLI")
    parser.add_argument("--base-url", default=None, help="Override GI_BASE_URL")
    sub = parser.add_subparsers(dest="group", required=True)

    auth_p = sub.add_parser("auth", help="Authentication inspection")
    auth_sub = auth_p.add_subparsers(dest="action", required=True)
    auth_sub.add_parser("status", help="Check active authentication status")

    kb_p = sub.add_parser("kb", help="Knowledge base operations")
    kb_sub = kb_p.add_subparsers(dest="action", required=True)
    kb_sub.add_parser("list", help="List accessible knowledge bases")

    up_p = kb_sub.add_parser("upload", help="Upload a document into a knowledge base")
    up_p.add_argument("kb_id")
    up_p.add_argument("file_path")

    bg_p = kb_sub.add_parser("build-graph", help="Trigger knowledge graph build job")
    bg_p.add_argument("kb_id")
    bg_p.add_argument("--wait", action="store_true", help="Poll until completion")

    ask_p = sub.add_parser("ask", help="Run knowledge base Q&A")
    ask_p.add_argument("--question", required=True)
    ask_p.add_argument("--kb-id", default=None)
    ask_p.add_argument("--top-k", type=int, default=5)

    mcp_p = sub.add_parser("mcp", help="Outbound MCP server inspection")
    mcp_sub = mcp_p.add_subparsers(dest="action", required=True)
    mcp_sub.add_parser("ping", help="Send MCP initialize handshake")
    mcp_sub.add_parser("tools", help="List available MCP tools")

    return parser


def main(argv: list[str] | None = None, client: CLIClient | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    cli = client or CLIClient(base_url=args.base_url)

    if args.group == "auth" and args.action == "status":
        return _cmd_auth_status(cli)
    if args.group == "kb" and args.action == "list":
        return _cmd_kb_list(cli)
    if args.group == "kb" and args.action == "upload":
        return _cmd_kb_upload(cli, args.kb_id, args.file_path)
    if args.group == "kb" and args.action == "build-graph":
        return _cmd_kb_build_graph(cli, args.kb_id, args.wait)
    if args.group == "ask":
        return _cmd_ask(cli, args.question, args.kb_id, args.top_k)
    if args.group == "mcp" and args.action == "ping":
        return _cmd_mcp_ping(cli)
    if args.group == "mcp" and args.action == "tools":
        return _cmd_mcp_tools(cli)
    parser.print_help()
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
