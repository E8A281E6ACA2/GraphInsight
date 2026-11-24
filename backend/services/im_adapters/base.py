"""Shared stateless IM event/reply normalization helpers."""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any


@dataclass(frozen=True)
class NormalizedIMEvent:
    provider: str
    event_type: str
    question: str = ""
    challenge: str = ""
    sender_id: str = ""
    conversation_id: str = ""
    message_id: str = ""
    metadata: dict[str, Any] = field(default_factory=dict)


@dataclass(frozen=True)
class OutboundIMReply:
    provider: str
    payload: dict[str, Any]


def append_citations_footer(answer: str, citations: list[dict[str, Any]] | None) -> str:
    text = str(answer or "").strip()
    if not citations:
        return text
    titles: list[str] = []
    for item in citations[:5]:
        label = str(item.get("title") or item.get("source") or item.get("doc_id") or "").strip()
        if label and label not in titles:
            titles.append(label)
    if not titles:
        return text
    return f"{text}\n\n参考来源：" + "；".join(titles)


def normalize_inbound_event(provider: str, payload: dict[str, Any]) -> NormalizedIMEvent:
    norm = str(provider or "").strip().lower()
    if not isinstance(payload, dict):
        raise ValueError("payload must be a dict")
    if norm == "slack":
        from .slack import normalize_slack_event
        return normalize_slack_event(payload)
    if norm == "feishu":
        from .feishu import normalize_feishu_event
        return normalize_feishu_event(payload)
    if norm == "dingtalk":
        from .dingtalk import normalize_dingtalk_event
        return normalize_dingtalk_event(payload)
    if norm == "wecom":
        from .wecom import normalize_wecom_event
        return normalize_wecom_event(payload)
    raise ValueError(f"unsupported IM provider: {provider}")


def format_outbound_reply(
    provider: str,
    answer: str,
    citations: list[dict[str, Any]] | None = None,
) -> OutboundIMReply:
    norm = str(provider or "").strip().lower()
    if norm == "slack":
        from .slack import format_slack_reply
        return format_slack_reply(answer, citations)
    if norm == "feishu":
        from .feishu import format_feishu_reply
        return format_feishu_reply(answer, citations)
    if norm == "dingtalk":
        from .dingtalk import format_dingtalk_reply
        return format_dingtalk_reply(answer, citations)
    if norm == "wecom":
        from .wecom import format_wecom_reply
        return format_wecom_reply(answer, citations)
    raise ValueError(f"unsupported IM provider: {provider}")
