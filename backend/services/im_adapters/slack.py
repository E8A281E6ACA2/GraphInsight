"""Stateless Slack Events / Webhook adapter."""
from __future__ import annotations

from typing import Any

from .base import NormalizedIMEvent, OutboundIMReply, append_citations_footer


def normalize_slack_event(payload: dict[str, Any]) -> NormalizedIMEvent:
    if payload.get("type") == "url_verification" and payload.get("challenge"):
        return NormalizedIMEvent(
            provider="slack",
            event_type="challenge",
            challenge=str(payload["challenge"]),
        )
    ev = payload.get("event") if isinstance(payload.get("event"), dict) else payload
    text = str(ev.get("text") or payload.get("question") or "").strip()
    return NormalizedIMEvent(
        provider="slack",
        event_type="message" if text else "ignored",
        question=text,
        sender_id=str(ev.get("user") or ""),
        conversation_id=str(ev.get("channel") or ""),
        message_id=str(ev.get("ts") or ev.get("client_msg_id") or ""),
    )


def format_slack_reply(answer: str, citations: list[dict[str, Any]] | None = None) -> OutboundIMReply:
    return OutboundIMReply(
        provider="slack",
        payload={"text": append_citations_footer(answer, citations)},
    )
