"""Stateless WeCom (Enterprise WeChat) bot webhook adapter."""
from __future__ import annotations

from typing import Any

from .base import NormalizedIMEvent, OutboundIMReply, append_citations_footer


def normalize_wecom_event(payload: dict[str, Any]) -> NormalizedIMEvent:
    txt_obj = payload.get("text")
    text = ""
    if isinstance(txt_obj, dict):
        text = str(txt_obj.get("content") or "").strip()
    elif isinstance(txt_obj, str):
        text = txt_obj.strip()
    if not text:
        text = str(payload.get("Content") or payload.get("content") or payload.get("question") or "").strip()
    return NormalizedIMEvent(
        provider="wecom",
        event_type="message" if text else "ignored",
        question=text,
        sender_id=str(payload.get("FromUserName") or payload.get("from_user") or ""),
        conversation_id=str(payload.get("ChatId") or payload.get("chat_id") or ""),
        message_id=str(payload.get("MsgId") or payload.get("msg_id") or ""),
    )


def format_wecom_reply(answer: str, citations: list[dict[str, Any]] | None = None) -> OutboundIMReply:
    return OutboundIMReply(
        provider="wecom",
        payload={
            "msgtype": "text",
            "text": {"content": append_citations_footer(answer, citations)},
        },
    )
