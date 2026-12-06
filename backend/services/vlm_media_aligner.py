"""Generic multimodal MediaAsset aligner with strict text-only vs VLM capability routing (WP3)."""
from __future__ import annotations

import hashlib
import json
import re
from typing import Any, Dict, List, Mapping, Optional, Sequence


class VisionModelRequiredError(ValueError):
    """Raised when image_url payload is routed to a model without vision capability."""


_TEXT_ONLY_MODEL_HINTS = (
    "qwen-flash",
    "qwen-turbo",
    "qwen-plus",
    "qwen-max",
    "qwen-long",
    "deepseek-chat",
    "deepseek-reasoner",
    "deepseek-r1",
    "deepseek-v3",
    "glm-4-flash",
    "glm-4-air",
    "glm-4-plus",
    "text-embedding",
)

_VLM_MODEL_HINTS = (
    "-vl",
    "qwen-vl",
    "qwen2-vl",
    "qwen2.5-vl",
    "qwen3-vl",
    "qvq-",
    "gpt-4o",
    "gpt-4.1",
    "gpt-4-vision",
    "claude-3",
    "claude-4",
    "gemini-1.5",
    "gemini-2",
    "gemini-3",
    "glm-4v",
    "glm-4.5v",
    "internvl",
    "llava",
    "minicpm-v",
)


def model_supports_vision(model_config: Optional[Mapping[str, Any]]) -> bool:
    """Explicitly determine if a model supports image_url inputs; defaults fail-closed to False."""
    if not model_config:
        return False
    explicit = model_config.get("supports_vision")
    if explicit is not None:
        return bool(explicit)
    caps = model_config.get("capabilities")
    if isinstance(caps, (list, tuple, set)) and any(str(c).strip().lower() in {"vision", "vlm", "multimodal_image"} for c in caps):
        return True
    model_name = str(model_config.get("model") or model_config.get("model_name") or "").strip().lower()
    if not model_name:
        return False
    if any(hint in model_name for hint in _VLM_MODEL_HINTS):
        return True
    if any(hint in model_name for hint in _TEXT_ONLY_MODEL_HINTS):
        return False
    return False


def build_alignment_messages(
    *,
    caption: str,
    adjacent_context: str,
    candidate_names: Sequence[str],
    model_config: Optional[Mapping[str, Any]],
    image_data_url: Optional[str] = None,
) -> List[Dict[str, Any]]:
    """Build chat messages for figure-entity alignment; blocks image_url for text-only models."""
    candidates_txt = ", ".join(str(x).strip() for x in candidate_names if str(x).strip()) or "(none)"
    text_prompt = (
        "Align the figure caption and surrounding context to matching candidate entity names.\n"
        f"Caption: {caption or '(empty)'}\n"
        f"Adjacent context: {adjacent_context[:600] or '(empty)'}\n"
        f"Candidate entities: {candidates_txt}\n"
        'Return JSON: {"matched_entities":[{"name":"...","role":"illustration|diagram|structure|photo","basis":"vlm_vision|caption_match"}]}'
    )
    if image_data_url:
        if not model_supports_vision(model_config):
            model_name = str((model_config or {}).get("model") or (model_config or {}).get("model_name") or "unknown")
            raise VisionModelRequiredError(
                f"model {model_name!r} does not support vision; sending image_url to a text-only model is forbidden"
            )
        return [
            {
                "role": "user",
                "content": [
                    {"type": "image_url", "image_url": {"url": str(image_data_url)}},
                    {"type": "text", "text": text_prompt},
                ],
            }
        ]
    return [{"role": "user", "content": text_prompt}]


def align_figure_to_entities(
    figure: Mapping[str, Any],
    candidate_entities: Sequence[Mapping[str, Any]],
    *,
    model_config: Optional[Mapping[str, Any]] = None,
    image_data_url: Optional[str] = None,
    require_vlm: bool = False,
) -> List[Dict[str, Any]]:
    """
    Deterministically align a figure candidate with entities in the same doc/page scope.
    If image_data_url is given, enforces model_supports_vision guard before building VLM payload.
    """
    if (image_data_url or require_vlm) and not model_supports_vision(model_config):
        model_name = str((model_config or {}).get("model") or (model_config or {}).get("model_name") or "unknown")
        raise VisionModelRequiredError(
            f"model {model_name!r} is text-only; cannot run VLM visual alignment"
        )

    kb_id = str(figure.get("kb_id") or "").strip()
    media_id = str(figure.get("media_id") or figure.get("figure_id") or "").strip()
    bbox_json = json.dumps(figure.get("bbox") or [], ensure_ascii=False)
    captions = [str(c).strip() for c in (figure.get("captions") or []) if str(c).strip()]
    if figure.get("caption"):
        captions.append(str(figure["caption"]).strip())
    adj = [str(a).strip() for a in (figure.get("adjacent_texts") or []) if str(a).strip()]
    caption_blob = " ".join(captions)
    adj_blob = " ".join(adj)
    role = "chart" if str(figure.get("media_kind") or "").lower() == "chart" else "illustration"

    links: List[Dict[str, Any]] = []
    seen_keys = set()
    for ent in candidate_entities:
        e_key = str(ent.get("entity_key") or "").strip()
        e_name = str(ent.get("name") or "").strip()
        if not e_key or not e_name or e_key in seen_keys:
            continue
        if e_name in caption_blob:
            basis = "caption_exact"
            conf = 0.95
        elif len(e_name) >= 2 and re.search(re.escape(e_name), adj_blob, re.IGNORECASE):
            basis = "adjacent_context"
            conf = 0.78
        elif image_data_url and model_supports_vision(model_config) and captions:
            basis = "vlm_candidate"
            conf = 0.7
        else:
            continue

        seen_keys.add(e_key)
        link_mat = f"{kb_id}|{e_key}|{media_id}|{role}"
        links.append(
            {
                "link_id": hashlib.sha256(link_mat.encode("utf-8")).hexdigest()[:32],
                "kb_id": kb_id,
                "entity_key": e_key,
                "media_id": media_id,
                "role": role,
                "bbox_json": bbox_json,
                "basis": basis,
                "confidence": conf,
                "review_status": "auto_verified",
            }
        )
    return links


def sync_media_assets_to_neo4j(
    driver,
    *,
    kb_id: str,
    media_assets: Sequence[Mapping[str, Any]],
    entity_media_links: Sequence[Mapping[str, Any]],
    media_url_prefix: str = "/api/media",
) -> Dict[str, int]:
    """Upsert generic :Media nodes and (:Entity)-[:DEPICTED_IN]->(:Media) edges + primary_media_id index."""
    if driver is None or not kb_id:
        return {"media_nodes": 0, "depicted_in_edges": 0, "primary_updated": 0}

    prefix = media_url_prefix.rstrip("/")
    media_rows = []
    thumb_by_id: Dict[str, str] = {}
    for asset in media_assets:
        mid = str(asset.get("media_id") or "").strip()
        if not mid:
            continue
        tkey = str(asset.get("thumbnail_key") or asset.get("storage_key") or "").lstrip("/")
        turl = f"{prefix}/{tkey}" if tkey else ""
        thumb_by_id[mid] = turl
        media_rows.append(
            {
                "media_id": mid,
                "kb_id": kb_id,
                "doc_id": str(asset.get("doc_id") or ""),
                "work_id": str(asset.get("work_id") or ""),
                "media_kind": str(asset.get("media_kind") or "image"),
                "storage_key": str(asset.get("storage_key") or ""),
                "thumbnail_key": str(asset.get("thumbnail_key") or ""),
                "thumbnail_url": turl,
                "page_idx": asset.get("page_idx"),
                "caption": str(asset.get("caption") or "")[:300],
            }
        )

    link_rows = []
    primary_map: Dict[str, Dict[str, Any]] = {}
    for lnk in entity_media_links:
        ekey = str(lnk.get("entity_key") or "").strip()
        mid = str(lnk.get("media_id") or "").strip()
        if not ekey or not mid:
            continue
        conf = float(lnk.get("confidence") or 0.0)
        row = {
            "entity_key": ekey,
            "media_id": mid,
            "kb_id": kb_id,
            "role": str(lnk.get("role") or "illustration"),
            "bbox_json": str(lnk.get("bbox_json") or "[]"),
            "basis": str(lnk.get("basis") or "caption_match"),
            "confidence": conf,
        }
        link_rows.append(row)
        prev = primary_map.get(ekey)
        if prev is None or conf > float(prev["confidence"]):
            primary_map[ekey] = {
                "entity_key": ekey,
                "kb_id": kb_id,
                "primary_media_id": mid,
                "primary_thumbnail_url": thumb_by_id.get(mid, ""),
                "confidence": conf,
            }

    media_count = 0
    edge_count = 0
    primary_count = 0
    with driver.session() as session:
        if media_rows:
            session.run(
                """
                UNWIND $rows AS row
                MERGE (m:Media {media_id: row.media_id, kb_id: row.kb_id})
                SET m.doc_id = row.doc_id,
                    m.work_id = row.work_id,
                    m.media_kind = row.media_kind,
                    m.storage_key = row.storage_key,
                    m.thumbnail_key = row.thumbnail_key,
                    m.thumbnail_url = row.thumbnail_url,
                    m.page_idx = row.page_idx,
                    m.caption = row.caption
                """,
                rows=media_rows,
            )
            media_count = len(media_rows)
        if link_rows:
            session.run(
                """
                UNWIND $rows AS row
                MATCH (e:Entity {entity_key: row.entity_key, kb_id: row.kb_id})
                MATCH (m:Media {media_id: row.media_id, kb_id: row.kb_id})
                MERGE (e)-[r:DEPICTED_IN {media_id: row.media_id}]->(m)
                SET r.kb_id = row.kb_id,
                    r.role = row.role,
                    r.bbox_json = row.bbox_json,
                    r.basis = row.basis,
                    r.confidence = row.confidence
                """,
                rows=link_rows,
            )
            edge_count = len(link_rows)
        if primary_map:
            session.run(
                """
                UNWIND $rows AS row
                MATCH (e:Entity {entity_key: row.entity_key, kb_id: row.kb_id})
                SET e.primary_media_id = row.primary_media_id,
                    e.primary_thumbnail_url = row.primary_thumbnail_url
                """,
                rows=list(primary_map.values()),
            )
            primary_count = len(primary_map)
    return {"media_nodes": media_count, "depicted_in_edges": edge_count, "primary_updated": primary_count}
