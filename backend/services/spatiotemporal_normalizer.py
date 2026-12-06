"""Purely generic spatiotemporal normalizer + external KB dictionary plugin slot (WP4)."""
from __future__ import annotations

from dataclasses import dataclass, field
import hashlib
import json
import re
from typing import Any, Dict, List, Mapping, Optional, Sequence
import unicodedata

from sqlalchemy import text


_YEAR_RANGE_RE = re.compile(r"\b(1\d{3}|20\d{2})\s*[-–—~至]\s*(1\d{3}|20\d{2})\b")
_SINGLE_YEAR_RE = re.compile(r"\b(1\d{3}|20\d{2})(?:\s*[-/.年]\s*(\d{1,2}))?(?:\s*[-/.月]\s*(\d{1,2}))?\b")
_CENTURY_RE = re.compile(r"\b(1\d|20|21)\s*(?:th\s*)?(?:century|世纪)\b", re.IGNORECASE)
_ADMIN_SUFFIX_RE = re.compile(r"(市|省|自治区|特别行政区|地区|县|区)$")


@dataclass
class NormalizerDictionaryPlugin:
    """Generic per-KB external dictionary configuration (never hardcoded inside GraphInsight)."""

    temporal_periods: Dict[str, Dict[str, Any]] = field(default_factory=dict)
    temporal_tags: Dict[str, Dict[str, Any]] = field(default_factory=dict)
    spatial_aliases: Dict[str, str] = field(default_factory=dict)
    spatial_hierarchy: Dict[str, Dict[str, Any]] = field(default_factory=dict)

    @classmethod
    def from_config(cls, raw: Any) -> "NormalizerDictionaryPlugin":
        if isinstance(raw, cls):
            return raw
        if isinstance(raw, str):
            txt = raw.strip()
            if not txt or txt == "{}":
                return cls()
            obj = json.loads(txt)
        elif isinstance(raw, Mapping):
            obj = dict(raw)
        else:
            return cls()
        return cls(
            temporal_periods=dict(obj.get("temporal_periods") or {}),
            temporal_tags=dict(obj.get("temporal_tags") or {}),
            spatial_aliases={str(k): str(v) for k, v in (obj.get("spatial_aliases") or {}).items()},
            spatial_hierarchy=dict(obj.get("spatial_hierarchy") or {}),
        )


def _match_longest_key(norm_text: str, mapping: Mapping[str, Any]) -> Optional[str]:
    best_k: Optional[str] = None
    for k in mapping:
        ks = str(k or "").strip()
        if ks and ks in norm_text:
            if best_k is None or len(ks) > len(best_k):
                best_k = ks
    return best_k


def normalize_temporal(
    raw_text: str,
    plugin: Optional[NormalizerDictionaryPlugin | Mapping[str, Any] | str] = None,
    *,
    kb_id: str = "",
    target_type: str = "chunk",
    target_id: str = "",
) -> Dict[str, Any]:
    """
    Normalize temporal expressions into generic structured spans without fabricating non-Gregorian dates.
    """
    raw = str(raw_text or "").strip()
    norm = unicodedata.normalize("NFKC", raw)
    prof = plugin if isinstance(plugin, NormalizerDictionaryPlugin) else NormalizerDictionaryPlugin.from_config(plugin)

    calendar_system = "unknown"
    year_start: Optional[int] = None
    year_end: Optional[int] = None
    precision_level = "raw_only"
    period_label: Optional[str] = None
    domain_tags: Dict[str, Any] = {}
    confidence = 0.5

    # 1. Domain dictionary period match (external KB plugin only)
    p_key = _match_longest_key(norm, prof.temporal_periods)
    if p_key is not None:
        meta = dict(prof.temporal_periods[p_key] or {})
        period_label = str(meta.get("canonical") or p_key)
        calendar_system = str(meta.get("calendar_system") or "period_era")
        if meta.get("year_start") is not None:
            year_start = int(meta["year_start"])
        if meta.get("year_end") is not None:
            year_end = int(meta["year_end"])
        precision_level = str(meta.get("precision_level") or "period_range")
        if meta.get("tags"):
            domain_tags["period_tags"] = meta["tags"]
        confidence = float(meta.get("confidence") or 0.9)

    # 2. Domain dictionary seasonal/cycle/domain tags (never converts lunar/cycle terms into fake Gregorian month/day)
    matched_tags: List[Dict[str, Any]] = []
    for t_key, t_meta in prof.temporal_tags.items():
        if t_key and t_key in norm:
            entry = dict(t_meta or {}) if isinstance(t_meta, Mapping) else {"value": t_meta}
            entry.setdefault("raw_term", t_key)
            matched_tags.append(entry)
    if matched_tags:
        domain_tags["tags"] = matched_tags
        if calendar_system == "unknown":
            calendar_system = str(matched_tags[0].get("calendar_system") or "calendar_term")
        confidence = max(confidence, 0.88)

    # 3. Generic Gregorian / ISO expressions
    m_range = _YEAR_RANGE_RE.search(norm)
    m_single = _SINGLE_YEAR_RE.search(norm) if m_range is None else None
    m_cent = _CENTURY_RE.search(norm) if (m_range is None and m_single is None) else None
    if m_range:
        y1, y2 = int(m_range.group(1)), int(m_range.group(2))
        if calendar_system == "unknown":
            calendar_system = "gregorian"
        year_start = min(y1, y2)
        year_end = max(y1, y2)
        precision_level = "year_range"
        confidence = max(confidence, 0.95)
    elif m_single:
        yr = int(m_single.group(1))
        if calendar_system == "unknown":
            calendar_system = "gregorian"
        year_start = yr
        year_end = yr
        precision_level = "day" if m_single.group(3) else ("month" if m_single.group(2) else "year")
        confidence = max(confidence, 0.95)
    elif m_cent:
        c = int(m_cent.group(1))
        if calendar_system == "unknown":
            calendar_system = "gregorian"
        year_start = (c - 1) * 100
        year_end = c * 100 - 1
        precision_level = "century"
        confidence = max(confidence, 0.85)

    nid_mat = f"{kb_id}|{target_type}|{target_id}|{raw}"
    return {
        "norm_id": hashlib.sha256(nid_mat.encode("utf-8")).hexdigest()[:32],
        "kb_id": kb_id,
        "target_type": target_type,
        "target_id": target_id,
        "raw_text": raw,
        "calendar_system": calendar_system,
        "year_start": year_start,
        "year_end": year_end,
        "precision_level": precision_level,
        "period_label": period_label,
        "domain_tags": domain_tags,
        "domain_tags_json": json.dumps(domain_tags, ensure_ascii=False),
        "confidence": confidence,
    }


def normalize_spatial(
    raw_text: str,
    plugin: Optional[NormalizerDictionaryPlugin | Mapping[str, Any] | str] = None,
    *,
    kb_id: str = "",
    target_type: str = "chunk",
    target_id: str = "",
) -> Dict[str, Any]:
    """
    Normalize spatial expressions via KB plugin dictionary; never invents coordinates without explicit source.
    """
    raw = str(raw_text or "").strip()
    norm = unicodedata.normalize("NFKC", raw).strip()
    prof = plugin if isinstance(plugin, NormalizerDictionaryPlugin) else NormalizerDictionaryPlugin.from_config(plugin)

    canonical = prof.spatial_aliases.get(norm)
    matched_alias_from = None
    if canonical is None:
        ak = _match_longest_key(norm, prof.spatial_aliases)
        if ak is not None:
            canonical = prof.spatial_aliases[ak]
            matched_alias_from = ak
    if canonical is None:
        canonical = _ADMIN_SUFFIX_RE.sub("", norm) or norm

    hier = dict(prof.spatial_hierarchy.get(canonical) or prof.spatial_hierarchy.get(norm) or {})
    parent_region = hier.get("parent_region")
    admin_level = hier.get("admin_level")
    coord_lat = hier.get("coord_lat")
    coord_lon = hier.get("coord_lon")
    coord_source = hier.get("coord_source") if (coord_lat is not None and coord_lon is not None) else None
    domain_tags: Dict[str, Any] = {}
    if matched_alias_from:
        domain_tags["matched_alias"] = matched_alias_from
    if hier.get("tags"):
        domain_tags["tags"] = hier["tags"]

    confidence = 0.92 if (canonical != norm or hier) else 0.7
    nid_mat = f"{kb_id}|{target_type}|{target_id}|{raw}"
    return {
        "norm_id": hashlib.sha256(nid_mat.encode("utf-8")).hexdigest()[:32],
        "kb_id": kb_id,
        "target_type": target_type,
        "target_id": target_id,
        "raw_text": raw,
        "canonical_name": canonical,
        "parent_region": parent_region,
        "admin_level": admin_level,
        "coord_lat": float(coord_lat) if coord_lat is not None and coord_source else None,
        "coord_lon": float(coord_lon) if coord_lon is not None and coord_source else None,
        "coord_source": coord_source,
        "domain_tags": domain_tags,
        "domain_tags_json": json.dumps(domain_tags, ensure_ascii=False),
        "confidence": confidence,
    }


def persist_spatiotemporal_norms_to_pg(
    target_engine,
    *,
    temporal_norms: Sequence[Mapping[str, Any]] = (),
    spatial_norms: Sequence[Mapping[str, Any]] = (),
) -> Dict[str, int]:
    """Idempotently persist generic temporal & spatial norms into PG/SQLite."""
    dialect = str(target_engine.dialect.name or "").lower()
    t_cnt = 0
    s_cnt = 0
    with target_engine.begin() as conn:
        for item in temporal_norms:
            params = {
                "norm_id": str(item["norm_id"]),
                "kb_id": str(item["kb_id"]),
                "target_type": str(item["target_type"]),
                "target_id": str(item["target_id"]),
                "raw_text": str(item["raw_text"]),
                "calendar_system": str(item.get("calendar_system") or "unknown"),
                "year_start": item.get("year_start"),
                "year_end": item.get("year_end"),
                "precision_level": str(item.get("precision_level") or "raw_only"),
                "period_label": item.get("period_label"),
                "domain_tags_json": str(item.get("domain_tags_json") or "{}"),
                "confidence": item.get("confidence"),
            }
            if dialect == "postgresql":
                conn.execute(
                    text(
                        """
                        INSERT INTO kb_temporal_norms (
                            norm_id, kb_id, target_type, target_id, raw_text, calendar_system,
                            year_start, year_end, precision_level, period_label, domain_tags_json, confidence
                        ) VALUES (
                            :norm_id, :kb_id, :target_type, :target_id, :raw_text, :calendar_system,
                            :year_start, :year_end, :precision_level, :period_label, :domain_tags_json, :confidence
                        ) ON CONFLICT (norm_id) DO UPDATE SET
                            calendar_system = EXCLUDED.calendar_system,
                            year_start = EXCLUDED.year_start,
                            year_end = EXCLUDED.year_end,
                            domain_tags_json = EXCLUDED.domain_tags_json
                        """
                    ),
                    params,
                )
            else:
                conn.execute(
                    text(
                        """
                        INSERT OR REPLACE INTO kb_temporal_norms (
                            norm_id, kb_id, target_type, target_id, raw_text, calendar_system,
                            year_start, year_end, precision_level, period_label, domain_tags_json, confidence
                        ) VALUES (
                            :norm_id, :kb_id, :target_type, :target_id, :raw_text, :calendar_system,
                            :year_start, :year_end, :precision_level, :period_label, :domain_tags_json, :confidence
                        )
                        """
                    ),
                    params,
                )
            t_cnt += 1

        for item in spatial_norms:
            sparams = {
                "norm_id": str(item["norm_id"]),
                "kb_id": str(item["kb_id"]),
                "target_type": str(item["target_type"]),
                "target_id": str(item["target_id"]),
                "raw_text": str(item["raw_text"]),
                "canonical_name": str(item["canonical_name"]),
                "parent_region": item.get("parent_region"),
                "admin_level": item.get("admin_level"),
                "coord_lat": item.get("coord_lat"),
                "coord_lon": item.get("coord_lon"),
                "coord_source": item.get("coord_source"),
                "domain_tags_json": str(item.get("domain_tags_json") or "{}"),
                "confidence": item.get("confidence"),
            }
            if dialect == "postgresql":
                conn.execute(
                    text(
                        """
                        INSERT INTO kb_spatial_norms (
                            norm_id, kb_id, target_type, target_id, raw_text, canonical_name,
                            parent_region, admin_level, coord_lat, coord_lon, coord_source, domain_tags_json, confidence
                        ) VALUES (
                            :norm_id, :kb_id, :target_type, :target_id, :raw_text, :canonical_name,
                            :parent_region, :admin_level, :coord_lat, :coord_lon, :coord_source, :domain_tags_json, :confidence
                        ) ON CONFLICT (norm_id) DO UPDATE SET
                            canonical_name = EXCLUDED.canonical_name,
                            parent_region = EXCLUDED.parent_region,
                            domain_tags_json = EXCLUDED.domain_tags_json
                        """
                    ),
                    sparams,
                )
            else:
                conn.execute(
                    text(
                        """
                        INSERT OR REPLACE INTO kb_spatial_norms (
                            norm_id, kb_id, target_type, target_id, raw_text, canonical_name,
                            parent_region, admin_level, coord_lat, coord_lon, coord_source, domain_tags_json, confidence
                        ) VALUES (
                            :norm_id, :kb_id, :target_type, :target_id, :raw_text, :canonical_name,
                            :parent_region, :admin_level, :coord_lat, :coord_lon, :coord_source, :domain_tags_json, :confidence
                        )
                        """
                    ),
                    sparams,
                )
            s_cnt += 1
    return {"temporal_norms": t_cnt, "spatial_norms": s_cnt}
