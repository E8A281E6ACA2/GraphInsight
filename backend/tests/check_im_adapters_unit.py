#!/usr/bin/env python3
"""Verify stateless IM adapters (zero admin.* imports, zero FastAPI routes, all 4 providers)."""
from __future__ import annotations

import ast
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
BACKEND_DIR = REPO_ROOT / "backend"
if str(BACKEND_DIR) not in sys.path:
    sys.path.insert(0, str(BACKEND_DIR))

from services.im_adapters import format_outbound_reply, normalize_inbound_event  # noqa: E402


def _assert(cond: bool, msg: str) -> None:
    if not cond:
        raise AssertionError(msg)


def _check_stateless_imports() -> None:
    adapters_dir = BACKEND_DIR / "services" / "im_adapters"
    for py_file in sorted(adapters_dir.glob("*.py")):
        tree = ast.parse(py_file.read_text(encoding="utf-8"), filename=str(py_file))
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                for alias in node.names:
                    _assert(
                        not alias.name.startswith(("admin", "fastapi", "sqlalchemy")),
                        f"forbidden import {alias.name} in {py_file.name}",
                    )
            elif isinstance(node, ast.ImportFrom):
                mod = node.module or ""
                _assert(
                    not mod.startswith(("admin", "fastapi", "sqlalchemy")),
                    f"forbidden from-import {mod} in {py_file.name}",
                )


def _check_provider_roundtrips() -> None:
    slack_chal = normalize_inbound_event("slack", {"type": "url_verification", "challenge": "abc"})
    _assert(slack_chal.event_type == "challenge" and slack_chal.challenge == "abc", "slack challenge mismatch")

    slack_msg = normalize_inbound_event("slack", {"event": {"text": "What is Neo4j?", "user": "U1", "channel": "C1"}})
    _assert(slack_msg.question == "What is Neo4j?" and slack_msg.sender_id == "U1", "slack message mismatch")
    _assert("参考来源：DocA" in format_outbound_reply("slack", "Answer", [{"title": "DocA"}]).payload["text"], "slack reply mismatch")

    feishu_chal = normalize_inbound_event("feishu", {"challenge": "lark-chal"})
    _assert(feishu_chal.event_type == "challenge" and feishu_chal.challenge == "lark-chal", "feishu challenge mismatch")

    feishu_msg = normalize_inbound_event("feishu", {"event": {"message": {"content": '{"text":"Hello Feishu"}', "chat_id": "oc_1"}}})
    _assert(feishu_msg.question == "Hello Feishu" and feishu_msg.conversation_id == "oc_1", "feishu message mismatch")
    _assert(format_outbound_reply("feishu", "Ans").payload["msg_type"] == "text", "feishu reply mismatch")

    dt_msg = normalize_inbound_event("dingtalk", {"text": {"content": "DingTalk QA"}, "senderStaffId": "staff-1"})
    _assert(dt_msg.question == "DingTalk QA" and dt_msg.sender_id == "staff-1", "dingtalk message mismatch")
    _assert(format_outbound_reply("dingtalk", "Ans").payload["content"]["text"] == "Ans", "dingtalk reply mismatch")

    wc_msg = normalize_inbound_event("wecom", {"Content": "WeCom QA", "FromUserName": "zhangsan"})
    _assert(wc_msg.question == "WeCom QA" and wc_msg.sender_id == "zhangsan", "wecom message mismatch")
    _assert(format_outbound_reply("wecom", "Ans").payload["msgtype"] == "text", "wecom reply mismatch")


def main() -> int:
    _check_stateless_imports()
    _check_provider_roundtrips()
    print("IM_ADAPTERS_UNIT_OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
