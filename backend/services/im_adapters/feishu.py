"""Stateless Feishu / Lark webhook adapter."""
from __future__ import annotations

import json
from typing import Any

from .base import NormalizedIMEvent, OutboundIMReply, append_citations_footer


def normalize_feishu_event(payload: dict[str, Any]) -> NormalizedIMEvent:
    if payload.get("challenge"):
        return NormalizedIMEvent(
            provider="feishu",
            event_type="challenge",
            challenge=str(payload["challenge"]),
        )
    ev = payload.get("event") if isinstance(payload.get("event"), dict) else {}
    msg = ev.get("message") if isinstance(ev.get("message"), dict) else {}
    text = ""
    raw_content = msg.get("content")
    if isinstance(raw_content, str) and raw_content.strip().startswith("{"):
        try:
            text = str(json.loads(raw_content).get("text") or "").strip()
        except ValueError:
            text = raw_content.strip()
    elif isinstance(raw_content, str):
        text = raw_content.strip()
    if not text:
        text = str(ev.get("text") or payload.get("text") or payload.get("question") or "").strip()
    sender = ev.get("sender") if isinstance(ev.get("sender"), dict) else {}
    sender_id_obj = sender.get("sender_id") if isinstance(sender.get("sender_id"), dict) else {}
    return NormalizedIMEvent(
        provider="feishu",
        event_type="message" if text else "ignored",
        question=text,
        sender_id=str(sender_id_obj.get("open_id") or sender_id_obj.get("user_id") or ""),
        conversation_id=str(msg.get("chat_id") or ""),
        message_id=str(msg.get("message_id") or ""),
    )


def format_feishu_reply(answer: str, citations: list[dict[str, Any]] | None = None) -> OutboundIMReply:
    return OutboundIMReply(
        provider="feishu",
        payload={
            "msg_type": "text",
            "content": {"text": append_citations_footer(answer, citations)},
        },
    )
