"""Stateless Wiki KB compiler and staleness detector (Stage 21, GI-WO-130.03).

Contract & ADV-21A-05:
- Zero database/ORM/FastAPI imports (pure standard library only).
- Filters deleted/tombstoned documents before assembling citations or pages.
- Preserves per-document delete_epoch maps for deterministic staleness checks.
"""

from __future__ import annotations

import re
from typing import Any, Dict, List, Optional

_CONCEPT_LINK_RE = re.compile(r"\[\[([A-Za-z0-9_\-\u4e00-\u9fff\s]{1,80})\]\]")
_SLUG_SANITIZE_RE = re.compile(r"[^a-z0-9\-\u4e00-\u9fff]+")


def extract_concept_links(markdown_text: str) -> List[str]:
    """Extract distinct [[Concept]] cross-links from Markdown while preserving order."""
    if not markdown_text:
        return []
    seen = set()
    links: List[str] = []
    for match in _CONCEPT_LINK_RE.finditer(markdown_text):
        concept = " ".join(match.group(1).strip().split())
        if concept and concept not in seen:
            seen.add(concept)
            links.append(concept)
    return links


def _slugify(raw: str, fallback: str) -> str:
    cleaned = _SLUG_SANITIZE_RE.sub("-", (raw or "").strip().lower()).strip("-")
    return cleaned[:100] if cleaned else fallback


def _is_document_deleted(doc: Dict[str, Any]) -> bool:
    if doc.get("deleted_at") is not None:
        return True
    if str(doc.get("status") or "").strip().lower() in {"deleted", "tombstoned"}:
        return True
    return False


def compile_kb_wiki_pages(
    kb_id: str,
    active_documents: List[Dict[str, Any]],
    snapshot_id: Optional[str] = None,
    existing_pages: Optional[List[Dict[str, Any]]] = None,
) -> List[Dict[str, Any]]:
    """Compile normalized Wiki page drafts from active KB documents only.

    Deleted documents are unconditionally excluded so tombstoned claims never resurface.
    """
    kb = (kb_id or "").strip()
    if not kb:
        raise ValueError("kb_id is required")

    live_docs = [doc for doc in (active_documents or []) if isinstance(doc, dict) and not _is_document_deleted(doc) and doc.get("doc_id")]
    active_epochs: Dict[str, int] = {}
    citations: List[Dict[str, Any]] = []
    source_doc_ids: List[str] = []
    entity_set: List[str] = []

    overview_lines = [f"# {kb} 知识百科总览", ""]
    if snapshot_id:
        overview_lines.append(f"- 只读快照: `{snapshot_id}`")
    overview_lines.append(f"- 活跃来源文档数: {len(live_docs)}")
    overview_lines.append("")

    topic_pages: List[Dict[str, Any]] = []
    for idx, doc in enumerate(live_docs):
        doc_id = str(doc["doc_id"]).strip()
        title = str(doc.get("title") or doc.get("name") or doc_id).strip()
        summary = str(doc.get("summary") or "").strip()
        epoch = int(doc.get("delete_epoch") or 0)
        entities = [str(e).strip() for e in (doc.get("entities") or []) if str(e).strip()]

        active_epochs[doc_id] = epoch
        source_doc_ids.append(doc_id)
        citations.append({"doc_id": doc_id, "title": title, "snippet": summary[:160]})
        for ent in entities:
            if ent not in entity_set:
                entity_set.append(ent)

        entity_tags = " ".join(f"[[{ent}]]" for ent in entities[:5])
        overview_lines.append(f"- **{title}** (`{doc_id}`) {entity_tags}".rstrip())

        topic_md_parts = [f"# {title}", "", summary or f"来源文档 `{doc_id}` 的结构化百科条目。", ""]
        if entities:
            topic_md_parts.append("## 关联实体")
            topic_md_parts.extend(f"- [[{ent}]]" for ent in entities)
            topic_md_parts.append("")
        topic_md = "\n".join(topic_md_parts)
        topic_pages.append(
            {
                "kb_id": kb,
                "slug": _slugify(title, f"doc-{idx + 1}"),
                "title": title,
                "summary": summary or f"源自文档 {title}",
                "content_md": topic_md,
                "parent_page_uid": "overview",
                "source_doc_ids": [doc_id],
                "source_epochs": {doc_id: epoch},
                "graph_entities": entities,
                "concept_links": extract_concept_links(topic_md),
                "citations": [{"doc_id": doc_id, "title": title, "snippet": summary[:160]}],
                "read_snapshot_id": snapshot_id,
            }
        )

    overview_md = "\n".join(overview_lines)
    overview_page = {
        "kb_id": kb,
        "slug": "overview",
        "title": "知识库总览",
        "summary": f"基于 {len(live_docs)} 份活跃文档汇编",
        "content_md": overview_md,
        "parent_page_uid": None,
        "source_doc_ids": source_doc_ids,
        "source_epochs": active_epochs,
        "graph_entities": entity_set,
        "concept_links": extract_concept_links(overview_md),
        "citations": citations,
        "read_snapshot_id": snapshot_id,
    }

    # Ensure unique slugs across compiled pages
    used_slugs = {"overview"}
    deduped_topics: List[Dict[str, Any]] = []
    for idx, page in enumerate(topic_pages):
        slug = page["slug"]
        if slug in used_slugs:
            slug = f"{slug}-{idx + 1}"
        used_slugs.add(slug)
        page["slug"] = slug
        deduped_topics.append(page)

    _ = existing_pages  # kept for forward-compatible diffing
    return [overview_page] + deduped_topics


def detect_stale_wiki_pages(
    pages: List[Dict[str, Any]],
    current_doc_epochs: Dict[str, Any],
) -> List[Dict[str, Any]]:
    """Detect Wiki pages whose source_epochs no longer match active KB documents."""
    stale_reports: List[Dict[str, Any]] = []
    live_map = current_doc_epochs or {}

    for page in pages or []:
        if not isinstance(page, dict):
            continue
        page_uid = str(page.get("page_uid") or page.get("slug") or "")
        recorded_epochs = page.get("source_epochs") or {}
        reasons: List[str] = []

        for doc_id, compiled_epoch in recorded_epochs.items():
            state = live_map.get(doc_id)
            if state is None:
                reasons.append(f"source document {doc_id} missing or deleted")
                continue
            if isinstance(state, dict):
                if state.get("deleted_at") is not None or state.get("deleted"):
                    reasons.append(f"source document {doc_id} was deleted")
                    continue
                cur_epoch = int(state.get("delete_epoch") or 0)
            else:
                cur_epoch = int(state)
            if cur_epoch > int(compiled_epoch or 0):
                reasons.append(f"source document {doc_id} delete_epoch changed ({compiled_epoch} -> {cur_epoch})")

        if reasons:
            stale_reports.append(
                {
                    "page_uid": page_uid,
                    "slug": page.get("slug"),
                    "is_stale": True,
                    "stale_reason": "; ".join(reasons),
                }
            )
    return stale_reports
