"""Stateless Cross-Session Long-Term Memory domain helpers (Stage 22, GI-WO-130.04).

Contract & ADV-22A-05:
- Pure Python standard library only (ZERO admin.*, fastapi.*, sqlalchemy.* imports).
- Enforces strict per-user isolation (user_id == target user_id) and active-only
  context injection (status == 'active').
"""

from __future__ import annotations

import re
from typing import Any, Dict, Iterable, List, Optional

_SECRET_PATTERNS = (
    re.compile(r"(?i)\b(?:gi[-_](?:live|inv)[-_][A-Za-z0-9_-]{8,}|(?:sk|pk|api|tok|sec|key)[-_][A-Za-z0-9_-]{8,})"),
    re.compile(r"(?i)Bearer\s+[A-Za-z0-9._\-~+/]+=*"),
    re.compile(r"(?i)\b(password|passwd|secret|api_key|token)\s*[:=]\s*([^\s,;'\"]+)"),
)

_PREF_HINTS = ("prefer", "always", "never", "偏好", "习惯", "风格", "请使用")
_WORKFLOW_HINTS = ("workflow", "step", "pipeline", "deploy", "流程", "步骤", "规范")
_PROJECT_HINTS = ("project", "architecture", "repo", "schema", "项目", "架构", "模块")


def _scrub_secrets(text: str) -> str:
    cleaned = " ".join((text or "").split())
    for pat in _SECRET_PATTERNS:
        cleaned = pat.sub("[REDACTED]", cleaned)
    return cleaned


def _infer_category(text: str) -> str:
    low = (text or "").lower()
    if any(k in low for k in _PREF_HINTS):
        return "preference"
    if any(k in low for k in _WORKFLOW_HINTS):
        return "workflow"
    if any(k in low for k in _PROJECT_HINTS):
        return "project_context"
    return "fact"


def _field(obj: Any, key: str, default: Any = None) -> Any:
    if isinstance(obj, dict):
        return obj.get(key, default)
    return getattr(obj, key, default)


def extract_memory_candidates(
    user_id: int,
    session_uid: Optional[str],
    kb_id: Optional[str],
    conversation_turns: Iterable[Dict[str, Any]],
    *,
    auto_approve: bool = False,
    max_candidates: int = 5,
) -> List[Dict[str, Any]]:
    """Extract scrubbed long-term memory candidates from user conversation turns."""
    if not isinstance(user_id, int) or user_id < 1:
        raise ValueError("user_id must be a positive integer")

    limit = max(1, min(int(max_candidates or 5), 20))
    status = "active" if auto_approve else "pending_review"
    candidates: List[Dict[str, Any]] = []
    seen_contents = set()

    for turn in conversation_turns or ():
        if not isinstance(turn, dict):
            continue
        role = str(turn.get("role") or "").strip().lower()
        if role not in {"user", "human"}:
            continue
        raw = str(turn.get("content") or "").strip()
        if len(raw) < 12:
            continue
        scrubbed = _scrub_secrets(raw)
        if not scrubbed or scrubbed in seen_contents:
            continue
        seen_contents.add(scrubbed)

        category = _infer_category(scrubbed)
        title = scrubbed[:60].strip()
        if len(scrubbed) > 60:
            title = f"{title}..."
        candidates.append(
            {
                "user_id": user_id,
                "kb_id": (kb_id or "").strip() or None,
                "session_uid": (session_uid or "").strip() or None,
                "category": category,
                "title": title,
                "content": scrubbed[:600],
                "confidence": 75,
                "status": status,
                "source": "extracted",
            }
        )
        if len(candidates) >= limit:
            break

    return candidates


def build_memory_context_block(
    user_id: int,
    kb_id: Optional[str],
    memories: Iterable[Any],
    *,
    max_items: int = 8,
    max_chars: int = 2000,
) -> str:
    """Build prompt memory block strictly scoped to user_id and status=='active'."""
    if not isinstance(user_id, int) or user_id < 1:
        return ""

    target_kb = (kb_id or "").strip()
    eligible: List[Dict[str, Any]] = []
    for mem in memories or ():
        mem_uid = _field(mem, "user_id")
        if mem_uid != user_id:
            continue
        mem_status = str(_field(mem, "status") or "").strip().lower()
        if mem_status != "active":
            continue
        if _field(mem, "deleted_at") is not None:
            continue
        mem_kb = (_field(mem, "kb_id") or "").strip()
        if target_kb and mem_kb and mem_kb != target_kb:
            continue
        eligible.append(
            {
                "category": str(_field(mem, "category") or "fact").strip(),
                "title": _scrub_secrets(str(_field(mem, "title") or "")),
                "content": _scrub_secrets(str(_field(mem, "content") or "")),
                "confidence": int(_field(mem, "confidence") or 0),
            }
        )

    eligible.sort(key=lambda item: item["confidence"], reverse=True)
    lines: List[str] = []
    total_chars = 0
    for item in eligible[: max(1, max_items)]:
        line = f"- [{item['category']}] {item['title']}: {item['content']}".strip()
        if not line:
            continue
        if total_chars + len(line) + 1 > max_chars:
            break
        lines.append(line)
        total_chars += len(line) + 1

    return "\n".join(lines)
