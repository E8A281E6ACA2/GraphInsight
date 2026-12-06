"""Evidence anchoring and strict typed-ontology extraction validation."""
from __future__ import annotations

from dataclasses import dataclass, field
import re
from typing import Any, Dict, Iterable, List, Mapping, Optional, Tuple

from services.knowledge_discovery.extraction.schema_extractor import OntologyProfileSpec
from services.knowledge_discovery.normalization import normalize_entity_name


MAX_EVIDENCE_SOFT_CHARS = 220
_SENTENCE_SPLIT_RE = re.compile(r"[。！？；\n.!?;]+")


@dataclass
class TypedValidationReport:
    ok: bool
    errors: List[str] = field(default_factory=list)
    parsed: Optional[Dict[str, Any]] = None


def locate_exact_span(
    chunk_text: str,
    evidence: str,
    hint_start: Optional[int] = None,
    hint_end: Optional[int] = None,
) -> Optional[Tuple[int, int]]:
    """Verify `evidence` is an exact contiguous substring of `chunk_text` and return [start, end)."""
    if not evidence or not chunk_text:
        return None
    if (
        hint_start is not None
        and hint_end is not None
        and 0 <= hint_start < hint_end <= len(chunk_text)
        and chunk_text[hint_start:hint_end] == evidence
    ):
        return hint_start, hint_end
    idx = chunk_text.find(evidence)
    if idx < 0:
        return None
    return idx, idx + len(evidence)


def _sentence_bounds_for_span(chunk_text: str, start: int, end: int) -> Tuple[int, int]:
    s_start = 0
    for match in _SENTENCE_SPLIT_RE.finditer(chunk_text, 0, start):
        s_start = match.end()
    match_after = _SENTENCE_SPLIT_RE.search(chunk_text, end)
    s_end = match_after.end() if match_after else len(chunk_text)
    return s_start, s_end


def check_evidence_soft_limit(
    chunk_text: str,
    evidence: str,
    *,
    max_soft_chars: int = MAX_EVIDENCE_SOFT_CHARS,
) -> Tuple[bool, Optional[str]]:
    """Check exact substring `evidence in chunk_text` with <=220 char soft limit (single-sentence exception)."""
    span = locate_exact_span(chunk_text, evidence)
    if span is None:
        return False, "evidence is not an exact substring of chunk_text"
    if len(evidence) <= max_soft_chars:
        return True, None
    if _SENTENCE_SPLIT_RE.search(evidence[:-1]):
        return False, f"multi-sentence evidence length {len(evidence)} exceeds soft limit {max_soft_chars}"
    s_start, s_end = _sentence_bounds_for_span(chunk_text, span[0], span[1])
    sentence = chunk_text[s_start:s_end].strip()
    if len(sentence) > max_soft_chars and len(evidence) <= len(sentence):
        return True, None
    return False, (
        f"evidence length {len(evidence)} exceeds soft limit {max_soft_chars} "
        f"(enclosing sentence len={len(sentence)})"
    )


def has_directed_cycle(edges: Iterable[Tuple[str, str]]) -> bool:
    """Return True if directed edges contain a self-loop or cycle."""
    adj: Dict[str, List[str]] = {}
    nodes = set()
    for src, dst in edges:
        if src == dst:
            return True
        adj.setdefault(src, []).append(dst)
        nodes.add(src)
        nodes.add(dst)

    state: Dict[str, int] = {}

    def _dfs(node: str) -> bool:
        state[node] = 1
        for nxt in adj.get(node, []):
            st = state.get(nxt, 0)
            if st == 1:
                return True
            if st == 0 and _dfs(nxt):
                return True
        state[node] = 2
        return False

    for node in nodes:
        if state.get(node, 0) == 0 and _dfs(node):
            return True
    return False


def _would_create_cycle(existing: List[Tuple[str, str]], src: str, dst: str) -> bool:
    return has_directed_cycle([*existing, (src, dst)])


def _normalize_qualifiers(raw_qual: Any) -> Dict[str, Any]:
    qual = dict(raw_qual) if isinstance(raw_qual, Mapping) else {}
    return {
        "modality": str(qual.get("modality") or "陈述").strip() or "陈述",
        "attribution": str(qual.get("attribution") or "文献陈述").strip() or "文献陈述",
        "polarity": str(qual.get("polarity") or "肯定").strip() or "肯定",
        "condition": str(qual["condition"]).strip() if qual.get("condition") else None,
        "time_offset": str(qual["time_offset"]).strip() if qual.get("time_offset") else None,
    }


def validate_typed_extraction(
    chunk_text: str,
    raw_data: Any,
    ontology: OntologyProfileSpec,
    *,
    max_soft_chars: int = MAX_EVIDENCE_SOFT_CHARS,
) -> TypedValidationReport:
    """Strictly validate typed entities, events, relations, attributes & measurements against ontology."""
    if not isinstance(raw_data, Mapping):
        return TypedValidationReport(ok=False, errors=["root payload must be a JSON object"])

    errors: List[str] = []
    allowed_types = ontology.entity_type_set
    predicate_rules = ontology.predicate_rules
    allowed_events = set(ontology.event_types or ())

    entities: List[Dict[str, Any]] = []
    entities_by_id: Dict[str, Dict[str, Any]] = {}
    for idx, raw_ent in enumerate(raw_data.get("entities") or []):
        if not isinstance(raw_ent, Mapping):
            errors.append(f"entities[{idx}]: must be an object")
            continue
        lid = str(raw_ent.get("local_id") or "").strip()
        name = str(raw_ent.get("name") or "").strip()
        etype = str(raw_ent.get("entity_type") or "").strip()
        ev = str(raw_ent.get("evidence") or name).strip()
        if not lid or not name or not etype:
            errors.append(f"entities[{idx}]: local_id, name, entity_type are required")
            continue
        if lid in entities_by_id:
            errors.append(f"entities[{idx}]: duplicate local_id {lid!r}")
            continue
        if etype not in allowed_types:
            errors.append(f"entities[{idx}] ({lid}): invalid entity_type {etype!r}")
        span = locate_exact_span(chunk_text, ev, raw_ent.get("char_start"), raw_ent.get("char_end"))
        if span is None:
            errors.append(f"entities[{idx}] ({lid}): evidence {ev!r} not exact substring of chunk_text")
            c_start, c_end = None, None
        else:
            c_start, c_end = span
        item = {
            "local_id": lid,
            "name": name,
            "entity_type": etype,
            "sub_type": str(raw_ent["sub_type"]).strip() if raw_ent.get("sub_type") else None,
            "evidence": ev,
            "char_start": c_start,
            "char_end": c_end,
        }
        entities_by_id[lid] = item
        entities.append(item)

    events: List[Dict[str, Any]] = []
    events_by_id: Dict[str, Dict[str, Any]] = {}
    for idx, raw_ev in enumerate(raw_data.get("events") or []):
        if not isinstance(raw_ev, Mapping):
            errors.append(f"events[{idx}]: must be an object")
            continue
        lid = str(raw_ev.get("local_id") or "").strip()
        ev_type = str(raw_ev.get("event_type") or "").strip()
        anchor_id = str(raw_ev.get("anchor_id") or "").strip()
        ev_text = str(raw_ev.get("evidence") or "").strip()
        if not lid or not ev_type or not anchor_id or not ev_text:
            errors.append(f"events[{idx}]: local_id, event_type, anchor_id, evidence are required")
            continue
        if allowed_events and ev_type not in allowed_events:
            errors.append(f"events[{idx}] ({lid}): invalid event_type {ev_type!r}")
        if lid in events_by_id:
            errors.append(f"events[{idx}]: duplicate local_id {lid!r}")
            continue
        if anchor_id not in entities_by_id:
            errors.append(f"events[{idx}] ({lid}): unknown anchor_id {anchor_id!r}")
        for fld in ("temporal_ids", "spatial_ids"):
            for tid in raw_ev.get(fld) or []:
                if str(tid).strip() not in entities_by_id:
                    errors.append(f"events[{idx}] ({lid}): unknown {fld} item {tid!r}")
        for p_idx, part in enumerate(raw_ev.get("participants") or []):
            if not isinstance(part, Mapping) or str(part.get("entity_id") or "").strip() not in entities_by_id:
                errors.append(f"events[{idx}] ({lid}).participants[{p_idx}]: unknown entity_id")
        ok_ev, err_ev = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not ok_ev:
            errors.append(f"events[{idx}] ({lid}): {err_ev}")
        ev_item = {
            "local_id": lid,
            "event_type": ev_type,
            "anchor_id": anchor_id,
            "participants": list(raw_ev.get("participants") or []),
            "temporal_ids": [str(x).strip() for x in (raw_ev.get("temporal_ids") or []) if str(x).strip()],
            "spatial_ids": [str(x).strip() for x in (raw_ev.get("spatial_ids") or []) if str(x).strip()],
            "modality": str(raw_ev.get("modality") or "陈述").strip() or "陈述",
            "polarity": str(raw_ev.get("polarity") or "肯定").strip() or "肯定",
            "condition": str(raw_ev["condition"]).strip() if raw_ev.get("condition") else None,
            "time_offset": str(raw_ev["time_offset"]).strip() if raw_ev.get("time_offset") else None,
            "evidence": ev_text,
        }
        events_by_id[lid] = ev_item
        events.append(ev_item)

    acyclic_edges: Dict[str, List[Tuple[str, str]]] = {}
    relations: List[Dict[str, Any]] = []
    valid_rel_indices = set()
    for idx, raw_rel in enumerate(raw_data.get("relations") or []):
        if not isinstance(raw_rel, Mapping):
            errors.append(f"relations[{idx}]: must be an object")
            continue
        subj_id = str(raw_rel.get("subject_id") or "").strip()
        pred = str(raw_rel.get("predicate") or "").strip()
        obj_id = str(raw_rel.get("object_id") or "").strip()
        ev_text = str(raw_rel.get("evidence") or "").strip()
        if predicate_rules and pred not in predicate_rules:
            errors.append(f"relations[{idx}]: unknown predicate {pred!r}")
            continue
        subj = entities_by_id.get(subj_id)
        obj = entities_by_id.get(obj_id)
        if subj is None:
            errors.append(f"relations[{idx}]: unknown subject_id {subj_id!r}")
        if obj is None:
            errors.append(f"relations[{idx}]: unknown object_id {obj_id!r}")
        if subj is not None and obj is not None and pred in predicate_rules:
            rule = predicate_rules[pred]
            if rule is None:
                if subj["entity_type"] != obj["entity_type"]:
                    errors.append(
                        f"relations[{idx}] ({pred}): same-type required, got {subj['entity_type']!r} -> {obj['entity_type']!r}"
                    )
                if subj_id == obj_id:
                    errors.append(f"relations[{idx}] ({pred}): self-loop not allowed")
            else:
                allowed_subj, allowed_obj = rule
                if subj["entity_type"] not in allowed_subj:
                    errors.append(f"relations[{idx}] ({pred}): invalid subject type {subj['entity_type']!r}")
                if obj["entity_type"] not in allowed_obj:
                    errors.append(f"relations[{idx}] ({pred}): invalid object type {obj['entity_type']!r}")
                if pred in ontology.non_self_loop_predicates and subj_id == obj_id:
                    errors.append(f"relations[{idx}] ({pred}): self-loop not allowed")

        ev_lid = str(raw_rel.get("event_local_id") or "").strip() or None
        if ev_lid is not None and ev_lid not in events_by_id:
            errors.append(f"relations[{idx}]: unknown event_local_id {ev_lid!r}")
        r_ok, r_err = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not r_ok:
            errors.append(f"relations[{idx}]: {r_err}")
        if pred in ontology.acyclic_predicates:
            acyclic_edges.setdefault(pred, []).append((subj_id, obj_id))
        valid_rel_indices.add(idx)
        relations.append(
            {
                "subject_id": subj_id,
                "predicate": pred,
                "object_id": obj_id,
                "event_local_id": ev_lid,
                "evidence": ev_text,
                "qualifiers": _normalize_qualifiers(raw_rel.get("qualifiers")),
            }
        )

    for pred_name, edges in acyclic_edges.items():
        if has_directed_cycle(edges):
            errors.append(f"relations ({pred_name}): directed graph contains a cycle")

    attributes: List[Dict[str, Any]] = []
    for idx, raw_attr in enumerate(raw_data.get("entity_attributes") or []):
        if not isinstance(raw_attr, Mapping):
            errors.append(f"entity_attributes[{idx}]: must be an object")
            continue
        tid = str(raw_attr.get("target_id") or "").strip()
        aname = str(raw_attr.get("attr_name") or "").strip()
        rval = str(raw_attr.get("raw_value") or "").strip()
        ev_text = str(raw_attr.get("evidence") or "").strip()
        if tid not in entities_by_id:
            errors.append(f"entity_attributes[{idx}]: unknown target_id {tid!r}")
        a_ok, a_err = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not a_ok:
            errors.append(f"entity_attributes[{idx}]: {a_err}")
        if aname and rval:
            attributes.append({"target_id": tid, "attr_name": aname, "raw_value": rval, "evidence": ev_text})
        else:
            errors.append(f"entity_attributes[{idx}]: attr_name and raw_value are required")

    measurements: List[Dict[str, Any]] = []
    for idx, raw_meas in enumerate(raw_data.get("fact_measurements") or []):
        if not isinstance(raw_meas, Mapping):
            errors.append(f"fact_measurements[{idx}]: must be an object")
            continue
        ttype = str(raw_meas.get("target_type") or "").strip()
        tid = str(raw_meas.get("target_id") or "").strip()
        aname = str(raw_meas.get("attr_name") or "").strip()
        rval = str(raw_meas.get("raw_value") or "").strip()
        ev_text = str(raw_meas.get("evidence") or "").strip()
        if ttype == "entity" and tid not in entities_by_id:
            errors.append(f"fact_measurements[{idx}]: unknown entity target_id {tid!r}")
        elif ttype == "event" and tid not in events_by_id:
            errors.append(f"fact_measurements[{idx}]: unknown event target_id {tid!r}")
        elif ttype == "relation":
            rel_idx_str = tid.removeprefix("R")
            if not rel_idx_str.isdigit() or int(rel_idx_str) not in valid_rel_indices:
                errors.append(f"fact_measurements[{idx}]: relation target_id {tid!r} must match relation index")
        elif ttype not in {"entity", "event", "relation"}:
            errors.append(f"fact_measurements[{idx}]: invalid target_type {ttype!r}")
        m_ok, m_err = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not m_ok:
            errors.append(f"fact_measurements[{idx}]: {m_err}")
        if aname and rval:
            measurements.append(
                {
                    "target_type": ttype,
                    "target_id": tid,
                    "attr_name": aname,
                    "raw_value": rval,
                    "num_min": raw_meas.get("num_min"),
                    "num_max": raw_meas.get("num_max"),
                    "unit": str(raw_meas["unit"]).strip() if raw_meas.get("unit") else None,
                    "change_dir": str(raw_meas.get("change_dir") or "exact").strip() or "exact",
                    "evidence": ev_text,
                }
            )
        else:
            errors.append(f"fact_measurements[{idx}]: attr_name and raw_value are required")

    parsed = {
        "entities": entities,
        "events": events,
        "relations": relations,
        "entity_attributes": attributes,
        "fact_measurements": measurements,
    }
    return TypedValidationReport(ok=len(errors) == 0, errors=errors, parsed=parsed)


def sanitize_typed_extraction(
    chunk_text: str,
    raw_data: Any,
    ontology: OntologyProfileSpec,
    *,
    max_soft_chars: int = MAX_EVIDENCE_SOFT_CHARS,
) -> Tuple[Optional[Dict[str, Any]], List[Dict[str, Any]]]:
    """Keep strictly valid items per ontology/evidence rules and return audit trail of dropped violations."""
    if not isinstance(raw_data, Mapping):
        return None, [{"bucket": "root", "reason": "raw_data is not an object"}]

    allowed_types = ontology.entity_type_set
    predicate_rules = ontology.predicate_rules
    allowed_events = set(ontology.event_types or ())
    dropped: List[Dict[str, Any]] = []

    kept_entities: List[Dict[str, Any]] = []
    entities_by_id: Dict[str, Dict[str, Any]] = {}
    for idx, raw_ent in enumerate(raw_data.get("entities") or []):
        if not isinstance(raw_ent, Mapping):
            dropped.append({"bucket": "entities", "index": idx, "reason": "not an object"})
            continue
        lid = str(raw_ent.get("local_id") or "").strip()
        name = str(raw_ent.get("name") or "").strip()
        etype = str(raw_ent.get("entity_type") or "").strip()
        ev = str(raw_ent.get("evidence") or name).strip()
        if not lid or not name or not etype:
            dropped.append({"bucket": "entities", "index": idx, "reason": "missing local_id/name/entity_type"})
            continue
        if lid in entities_by_id:
            dropped.append({"bucket": "entities", "index": idx, "local_id": lid, "reason": "duplicate local_id"})
            continue
        if etype not in allowed_types:
            dropped.append({"bucket": "entities", "index": idx, "local_id": lid, "reason": f"invalid entity_type {etype!r}"})
            continue
        span = locate_exact_span(chunk_text, ev, raw_ent.get("char_start"), raw_ent.get("char_end"))
        if span is None:
            dropped.append({"bucket": "entities", "index": idx, "local_id": lid, "reason": f"evidence {ev!r} not in chunk_text"})
            continue
        ent_obj = {
            "local_id": lid,
            "name": name,
            "entity_type": etype,
            "sub_type": str(raw_ent["sub_type"]).strip() if raw_ent.get("sub_type") else None,
            "evidence": ev,
            "char_start": span[0],
            "char_end": span[1],
        }
        entities_by_id[lid] = ent_obj
        kept_entities.append(ent_obj)

    kept_events: List[Dict[str, Any]] = []
    events_by_id: Dict[str, Dict[str, Any]] = {}
    for idx, raw_ev in enumerate(raw_data.get("events") or []):
        if not isinstance(raw_ev, Mapping):
            dropped.append({"bucket": "events", "index": idx, "reason": "not an object"})
            continue
        lid = str(raw_ev.get("local_id") or "").strip()
        ev_type = str(raw_ev.get("event_type") or "").strip()
        anchor_id = str(raw_ev.get("anchor_id") or "").strip()
        ev_text = str(raw_ev.get("evidence") or "").strip()
        if not lid or not ev_type or not anchor_id or not ev_text:
            dropped.append({"bucket": "events", "index": idx, "reason": "missing required event field"})
            continue
        if allowed_events and ev_type not in allowed_events:
            dropped.append({"bucket": "events", "index": idx, "local_id": lid, "reason": f"invalid event_type {ev_type!r}"})
            continue
        if lid in events_by_id or anchor_id not in entities_by_id:
            dropped.append({"bucket": "events", "index": idx, "local_id": lid, "reason": "duplicate or unknown anchor_id"})
            continue
        ev_ok, ev_err = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not ev_ok:
            dropped.append({"bucket": "events", "index": idx, "local_id": lid, "reason": ev_err})
            continue
        ev_obj = {
            "local_id": lid,
            "event_type": ev_type,
            "anchor_id": anchor_id,
            "participants": [
                p for p in (raw_ev.get("participants") or [])
                if isinstance(p, Mapping) and str(p.get("entity_id") or "").strip() in entities_by_id
            ],
            "temporal_ids": [str(t).strip() for t in (raw_ev.get("temporal_ids") or []) if str(t).strip() in entities_by_id],
            "spatial_ids": [str(s).strip() for s in (raw_ev.get("spatial_ids") or []) if str(s).strip() in entities_by_id],
            "modality": str(raw_ev.get("modality") or "陈述").strip() or "陈述",
            "polarity": str(raw_ev.get("polarity") or "肯定").strip() or "肯定",
            "condition": str(raw_ev["condition"]).strip() if raw_ev.get("condition") else None,
            "time_offset": str(raw_ev["time_offset"]).strip() if raw_ev.get("time_offset") else None,
            "evidence": ev_text,
        }
        events_by_id[lid] = ev_obj
        kept_events.append(ev_obj)

    kept_relations: List[Dict[str, Any]] = []
    rel_idx_map: Dict[str, str] = {}
    acyclic_edges: Dict[str, List[Tuple[str, str]]] = {}
    for idx, raw_rel in enumerate(raw_data.get("relations") or []):
        if not isinstance(raw_rel, Mapping):
            dropped.append({"bucket": "relations", "index": idx, "reason": "not an object"})
            continue
        subj_id = str(raw_rel.get("subject_id") or "").strip()
        pred = str(raw_rel.get("predicate") or "").strip()
        obj_id = str(raw_rel.get("object_id") or "").strip()
        ev_text = str(raw_rel.get("evidence") or "").strip()
        if predicate_rules and pred not in predicate_rules:
            dropped.append({"bucket": "relations", "index": idx, "predicate": pred, "reason": "unknown predicate"})
            continue
        subj = entities_by_id.get(subj_id)
        obj = entities_by_id.get(obj_id)
        if subj is None or obj is None:
            dropped.append({"bucket": "relations", "index": idx, "predicate": pred, "reason": "unknown endpoint"})
            continue
        if pred in predicate_rules:
            rule = predicate_rules[pred]
            if rule is None:
                if subj["entity_type"] != obj["entity_type"] or subj_id == obj_id:
                    dropped.append({"bucket": "relations", "index": idx, "predicate": pred, "reason": "same-type non-self failed"})
                    continue
            else:
                allowed_subj, allowed_obj = rule
                if subj["entity_type"] not in allowed_subj or obj["entity_type"] not in allowed_obj:
                    dropped.append({"bucket": "relations", "index": idx, "predicate": pred, "reason": "endpoint type mismatch"})
                    continue
                if pred in ontology.non_self_loop_predicates and subj_id == obj_id:
                    dropped.append({"bucket": "relations", "index": idx, "predicate": pred, "reason": "self-loop"})
                    continue
        r_ok, r_err = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not r_ok:
            dropped.append({"bucket": "relations", "index": idx, "predicate": pred, "reason": r_err})
            continue
        if pred in ontology.acyclic_predicates:
            edges = acyclic_edges.setdefault(pred, [])
            if _would_create_cycle(edges, subj_id, obj_id):
                dropped.append({"bucket": "relations", "index": idx, "predicate": pred, "reason": "cycle"})
                continue
            edges.append((subj_id, obj_id))
        ev_lid = str(raw_rel.get("event_local_id") or "").strip() or None
        if ev_lid is not None and ev_lid not in events_by_id:
            ev_lid = None
        new_idx = len(kept_relations)
        rel_idx_map[str(idx)] = str(new_idx)
        rel_idx_map[f"R{idx}"] = f"R{new_idx}"
        kept_relations.append(
            {
                "subject_id": subj_id,
                "predicate": pred,
                "object_id": obj_id,
                "event_local_id": ev_lid,
                "evidence": ev_text,
                "qualifiers": _normalize_qualifiers(raw_rel.get("qualifiers")),
            }
        )

    kept_attrs: List[Dict[str, Any]] = []
    for idx, raw_attr in enumerate(raw_data.get("entity_attributes") or []):
        if not isinstance(raw_attr, Mapping):
            dropped.append({"bucket": "entity_attributes", "index": idx, "reason": "not an object"})
            continue
        tid = str(raw_attr.get("target_id") or "").strip()
        aname = str(raw_attr.get("attr_name") or "").strip()
        rval = str(raw_attr.get("raw_value") or "").strip()
        ev_text = str(raw_attr.get("evidence") or "").strip()
        if tid not in entities_by_id or not aname or not rval:
            dropped.append({"bucket": "entity_attributes", "index": idx, "reason": "unknown target or empty field"})
            continue
        a_ok, a_err = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not a_ok:
            dropped.append({"bucket": "entity_attributes", "index": idx, "reason": a_err})
            continue
        kept_attrs.append({"target_id": tid, "attr_name": aname, "raw_value": rval, "evidence": ev_text})

    kept_meas: List[Dict[str, Any]] = []
    for idx, raw_meas in enumerate(raw_data.get("fact_measurements") or []):
        if not isinstance(raw_meas, Mapping):
            dropped.append({"bucket": "fact_measurements", "index": idx, "reason": "not an object"})
            continue
        ttype = str(raw_meas.get("target_type") or "").strip()
        tid = str(raw_meas.get("target_id") or "").strip()
        aname = str(raw_meas.get("attr_name") or "").strip()
        rval = str(raw_meas.get("raw_value") or "").strip()
        ev_text = str(raw_meas.get("evidence") or "").strip()
        if ttype == "entity" and tid not in entities_by_id:
            dropped.append({"bucket": "fact_measurements", "index": idx, "reason": f"unknown entity {tid!r}"})
            continue
        if ttype == "event" and tid not in events_by_id:
            dropped.append({"bucket": "fact_measurements", "index": idx, "reason": f"unknown event {tid!r}"})
            continue
        if ttype == "relation":
            mapped = rel_idx_map.get(tid)
            if mapped is None:
                dropped.append({"bucket": "fact_measurements", "index": idx, "reason": f"dropped relation {tid!r}"})
                continue
            tid = mapped
        elif ttype not in {"entity", "event", "relation"}:
            dropped.append({"bucket": "fact_measurements", "index": idx, "reason": f"invalid target_type {ttype!r}"})
            continue
        m_ok, m_err = check_evidence_soft_limit(chunk_text, ev_text, max_soft_chars=max_soft_chars)
        if not m_ok or not aname or not rval:
            dropped.append({"bucket": "fact_measurements", "index": idx, "reason": m_err or "empty field"})
            continue
        kept_meas.append(
            {
                "target_type": ttype,
                "target_id": tid,
                "attr_name": aname,
                "raw_value": rval,
                "num_min": raw_meas.get("num_min"),
                "num_max": raw_meas.get("num_max"),
                "unit": str(raw_meas["unit"]).strip() if raw_meas.get("unit") else None,
                "change_dir": str(raw_meas.get("change_dir") or "exact").strip() or "exact",
                "evidence": ev_text,
            }
        )

    if not kept_entities:
        return None, dropped
    return {
        "entities": kept_entities,
        "events": kept_events,
        "relations": kept_relations,
        "entity_attributes": kept_attrs,
        "fact_measurements": kept_meas,
    }, dropped


class EvidenceValidator:
    """Validate and enrich relation evidence against the source chunk text."""

    def validate_relation(
        self,
        relation: Dict[str, object],
        text: str,
        *,
        require_evidence: bool = True,
    ) -> Optional[Dict[str, object]]:
        source = normalize_entity_name(relation.get("source") or "")
        target = normalize_entity_name(relation.get("target") or "")
        label = str(relation.get("label") or relation.get("relation") or relation.get("type") or "").strip()
        if not source or not target or not label or source == target:
            return None

        evidence = str(relation.get("evidence") or "").strip()
        if evidence and not self.is_supported(evidence, text):
            evidence = ""
        if not evidence:
            evidence = self.find_evidence(text, [source, target], require_all=True)
        if require_evidence and not evidence:
            return None

        enriched = dict(relation)
        enriched["source"] = source
        enriched["target"] = target
        enriched["label"] = label
        if evidence:
            enriched["evidence"] = evidence[:1000]
        return enriched

    def is_supported(self, evidence: str, text: str) -> bool:
        evidence_norm = self._compact(evidence)
        text_norm = self._compact(text)
        if not evidence_norm or not text_norm:
            return False
        if evidence_norm in text_norm:
            return True
        tokens = [token for token in re.split(r"[，,；;。.\s:：=]+", evidence) if len(token.strip()) >= 2]
        if not tokens:
            return False
        hits = sum(1 for token in tokens if self._compact(token) in text_norm)
        return hits >= max(1, min(3, len(tokens)))

    def find_evidence(
        self,
        text: str,
        entities: Iterable[str],
        *,
        max_len: int = 240,
        require_all: bool = False,
    ) -> str:
        cleaned = re.sub(r"\s+", " ", text or "").strip()
        if not cleaned:
            return ""

        entity_terms = [self._compact(item) for item in entities if self._compact(item)]
        if not entity_terms:
            return ""

        sentences = [item.strip() for item in re.split(r"(?<=[。！？!?；;])\s*", cleaned) if item.strip()]
        if not sentences:
            sentences = [cleaned]

        for sentence in sentences:
            compact_sentence = self._compact(sentence)
            if all(term in compact_sentence for term in entity_terms):
                return sentence[:max_len]

        if not require_all:
            for sentence in sentences:
                compact_sentence = self._compact(sentence)
                if any(term in compact_sentence for term in entity_terms):
                    return sentence[:max_len]
        return ""

    @staticmethod
    def _compact(value: object) -> str:
        return re.sub(r"\s+", "", str(value or "")).lower()


evidence_validator = EvidenceValidator()
