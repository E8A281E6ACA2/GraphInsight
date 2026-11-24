"""Stateless DingTalk outgoing robot webhook adapter."""
from __future__ import annotations

from typing import Any

from .base import NormalizedIMEvent, OutboundIMReply, append_citations_footer


def normalize_dingtalk_event(payload: dict[str, Any]) -> NormalizedIMEvent:
    txt_obj = payload.get("text")
    text = ""
    if isinstance(txt_obj, dict):
        text = str(txt_obj.get("content") or "").strip()
    elif isinstance(txt_obj, str):
        text = txt_obj.strip()
    if not text:
        text = str(payload.get("content") or payload.get("question") or "").strip()
    return NormalizedIMEvent(
        provider="dingtalk",
        event_type="message" if text else "ignored",
        question=text,
        sender_id=str(payload.get("senderStaffId") or payload.get("senderId") or ""),
        conversation_id=str(payload.get("conversationId") or ""),
        message_id=str(payload.get("msgId") or ""),
    )


def format_dingtalk_reply(answer: str, citations: list[dict[str, Any]] | None = None) -> OutboundIMReply:
    return OutboundIMReply(
        provider="dingtalk",
        payload={
            "msg_type": "text",
            "content": {"text": append_citations_footer(answer, citations)},
        },
    )
