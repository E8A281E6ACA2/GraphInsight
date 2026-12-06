"""Runtime chunk override loader & applicator for hybrid retrieval and DocQA."""
from __future__ import annotations

import json
from typing import Any, Dict, Iterable, List, Tuple


def _parse_qa_hints(raw_json: Any) -> List[str]:
    if isinstance(raw_json, list):
        items = raw_json
    else:
        raw_str = str(raw_json or "[]").strip() or "[]"
        try:
            parsed = json.loads(raw_str)
            items = parsed if isinstance(parsed, list) else []
        except Exception:
            items = []
    cleaned: List[str] = []
    seen = set()
    for entry in items:
        val = str(entry or "").strip()
        if val and val not in seen:
            seen.add(val)
            cleaned.append(val)
    return cleaned


def load_chunk_overrides(
    kb_ids: Iterable[str],
    chunk_ids: Iterable[str],
) -> Dict[Tuple[str, str], Dict[str, Any]]:
    """Load persisted chunk overrides for the given scoped kb_ids and chunk_ids."""
    clean_kbs = sorted({str(k or "").strip() for k in (kb_ids or []) if str(k or "").strip()})
    clean_chunks = sorted({str(c or "").strip() for c in (chunk_ids or []) if str(c or "").strip()})
    if not clean_kbs or not clean_chunks:
        return {}

    try:
        from sqlalchemy import bindparam, text
        from services.runtime_db import get_runtime_db

        stmt = text(
            """
            SELECT kb_id, chunk_id, override_content, is_enabled, qa_hints_json
            FROM chunk_overrides
            WHERE kb_id IN :kb_ids AND chunk_id IN :chunk_ids
            """
        ).bindparams(
            bindparam("kb_ids", expanding=True),
            bindparam("chunk_ids", expanding=True),
        )
        db = next(get_runtime_db())
        try:
            rows = db.execute(stmt, {"kb_ids": clean_kbs, "chunk_ids": clean_chunks}).mappings().all()
        finally:
            db.close()
    except Exception:
        return {}

    overrides: Dict[Tuple[str, str], Dict[str, Any]] = {}
    for row in rows:
        kb = str(row.get("kb_id") or "").strip()
        cid = str(row.get("chunk_id") or "").strip()
        if not kb or not cid:
            continue
        raw_content = row.get("override_content")
        override_text = str(raw_content) if raw_content is not None and str(raw_content).strip() else None
        is_enabled = bool(row.get("is_enabled")) if row.get("is_enabled") is not None else True
        overrides[(kb, cid)] = {
            "override_content": override_text,
            "is_enabled": is_enabled,
            "qa_hints": _parse_qa_hints(row.get("qa_hints_json")),
        }
    return overrides


def apply_chunk_overrides(
    items: List[Dict[str, Any]],
    overrides: Dict[Tuple[str, str], Dict[str, Any]],
    *,
    fallback_kb_id: str = "",
) -> Tuple[List[Dict[str, Any]], Dict[str, int]]:
    """Apply disabled filtering, content override, and qa_hints to retrieval items."""
    stats = {
        "matched": 0,
        "disabled_filtered": 0,
        "content_overridden": 0,
        "hints_attached": 0,
    }
    if not items or not overrides:
        return list(items or []), stats

    single_kb = str(fallback_kb_id or "").strip()
    by_chunk_fallback: Dict[str, Dict[str, Any]] = {}
    for (_kb, cid), ov in overrides.items():
        if cid not in by_chunk_fallback:
            by_chunk_fallback[cid] = ov

    out: List[Dict[str, Any]] = []
    for raw_item in items:
        item = dict(raw_item)
        cid = str(item.get("chunk_id") or item.get("id") or "").strip()
        meta = item.get("metadata") if isinstance(item.get("metadata"), dict) else {}
        kb = str(item.get("kb_id") or meta.get("kb_id") or single_kb).strip()
        ov = overrides.get((kb, cid)) if kb and cid else None
        if ov is None and cid and not kb:
            ov = by_chunk_fallback.get(cid)
        if ov is None:
            out.append(item)
            continue

        stats["matched"] += 1
        if not bool(ov.get("is_enabled", True)):
            stats["disabled_filtered"] += 1
            continue

        ov_text = ov.get("override_content")
        if isinstance(ov_text, str) and ov_text.strip():
            item["text"] = ov_text
            if "content" in item:
                item["content"] = ov_text
            item["override_applied"] = True
            stats["content_overridden"] += 1

        hints = list(ov.get("qa_hints") or [])
        if hints:
            item["qa_hints"] = hints
            item["override_applied"] = True
            stats["hints_attached"] += 1

        out.append(item)

    return out, stats


def format_qa_hints_line(item: Dict[str, Any]) -> str:
    """Format optional curated qa_hints into a compact prompt line."""
    hints = item.get("qa_hints")
    if not isinstance(hints, list):
        return ""
    clean = [str(h or "").strip() for h in hints if str(h or "").strip()]
    if not clean:
        return ""
    return "QA_HINTS: " + "；".join(clean[:10])
