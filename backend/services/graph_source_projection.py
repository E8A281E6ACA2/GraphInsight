"""Cross-runtime source-attributed shared-entity projection engine (§P4, F-P06-01..06).

Projects entities, relations, and graph schemas strictly from readable `SourceFact`
provenance matching an active `ReadSnapshot`, ignoring untrusted global caches.
"""
from __future__ import annotations

from collections import Counter
from dataclasses import dataclass, field
from typing import Any, Dict, Iterable, List, Optional, Sequence, Tuple

from services.read_snapshot import ReadSnapshot


@dataclass(frozen=True)
class SourceFact:
    kb_id: str
    document_id: str
    generation: int
    source_fact_id: str
    name: str = ""
    type: str = ""
    summary: str = ""
    description: str = ""
    labels: Tuple[str, ...] = ()
    tags: Tuple[str, ...] = ()
    aliases: Tuple[str, ...] = ()
    properties: Dict[str, Any] = field(default_factory=dict)


def _to_str_tuple(raw: Any) -> Tuple[str, ...]:
    if not raw or isinstance(raw, (str, bytes)):
        if isinstance(raw, str) and raw.strip():
            return (raw.strip(),)
        return ()
    seen: set[str] = set()
    items: List[str] = []
    for elem in raw:
        s = str(elem or "").strip()
        if s and s not in seen:
            seen.add(s)
            items.append(s)
    return tuple(sorted(items, key=lambda x: x.encode("utf-8")))


def coerce_source_fact(raw: Any, *, default_kb_id: str = "") -> Optional[SourceFact]:
    if isinstance(raw, SourceFact):
        kb = raw.kb_id or default_kb_id
        if kb == raw.kb_id:
            return raw
        return SourceFact(
            kb_id=kb,
            document_id=raw.document_id,
            generation=raw.generation,
            source_fact_id=raw.source_fact_id,
            name=raw.name,
            type=raw.type,
            summary=raw.summary,
            description=raw.description,
            labels=raw.labels,
            tags=raw.tags,
            aliases=raw.aliases,
            properties=dict(raw.properties),
        )
    if not isinstance(raw, dict):
        return None
    kb_id = str(raw.get("kb_id") or default_kb_id or "").strip()
    doc_id = str(raw.get("document_id") or raw.get("doc_id") or "").strip()
    sf_id = str(raw.get("source_fact_id") or raw.get("fact_id") or "").strip()
    try:
        gen = int(raw.get("generation"))
    except (TypeError, ValueError):
        return None
    if not kb_id or not doc_id or gen < 1 or not sf_id:
        return None
    props = raw.get("properties") if isinstance(raw.get("properties"), dict) else {}
    return SourceFact(
        kb_id=kb_id,
        document_id=doc_id,
        generation=gen,
        source_fact_id=sf_id,
        name=str(raw.get("name") or ""),
        type=str(raw.get("type") or ""),
        summary=str(raw.get("summary") or ""),
        description=str(raw.get("description") or ""),
        labels=_to_str_tuple(raw.get("labels")),
        tags=_to_str_tuple(raw.get("tags")),
        aliases=_to_str_tuple(raw.get("aliases")),
        properties=dict(props),
    )


def _fact_sort_key(fact: SourceFact) -> Tuple[bytes, int, bytes, bytes]:
    return (
        fact.document_id.encode("utf-8"),
        int(fact.generation),
        fact.source_fact_id.encode("utf-8"),
        fact.kb_id.encode("utf-8"),
    )


def _filter_and_sort_facts(
    raw_facts: Iterable[Any],
    snapshot: ReadSnapshot,
    *,
    default_kb_id: str = "",
) -> List[SourceFact]:
    dedup: Dict[Tuple[str, str, int, str], SourceFact] = {}
    for raw in raw_facts or ():
        fact = coerce_source_fact(raw, default_kb_id=default_kb_id)
        if fact is None:
            continue
        if not snapshot.allows_source(fact.kb_id, fact.document_id, fact.generation):
            continue
        dedup[(fact.kb_id, fact.document_id, int(fact.generation), fact.source_fact_id)] = fact
    return sorted(dedup.values(), key=_fact_sort_key)


def _readable_sources_payload(facts: Sequence[SourceFact]) -> List[Dict[str, Any]]:
    return [
        {
            "kb_id": f.kb_id,
            "document_id": f.document_id,
            "generation": int(f.generation),
            "source_fact_id": f.source_fact_id,
        }
        for f in facts
    ]


def _merge_fact_properties(facts: Sequence[SourceFact]) -> Dict[str, Any]:
    winner = facts[0]
    merged: Dict[str, Any] = {}
    multi_buckets: Dict[str, set[str]] = {}
    scalar_chosen: Dict[str, Any] = {}
    for fact in facts:
        for k in sorted(fact.properties.keys(), key=lambda s: str(s).encode("utf-8")):
            val = fact.properties[k]
            if isinstance(val, (list, tuple, set)):
                bucket = multi_buckets.setdefault(str(k), set())
                for elem in val:
                    s = str(elem or "").strip()
                    if s:
                        bucket.add(s)
            elif k not in scalar_chosen:
                scalar_chosen[str(k)] = val
    for k, val in scalar_chosen.items():
        merged[k] = val
    for k, bucket in multi_buckets.items():
        merged[k] = sorted(bucket, key=lambda s: s.encode("utf-8"))
    if winner.name:
        merged["name"] = winner.name
    if winner.type:
        merged["type"] = winner.type
    if winner.summary:
        merged["summary"] = winner.summary
    if winner.description:
        merged["description"] = winner.description
    return merged


def project_graph_entities(
    entities: Iterable[Dict[str, Any]],
    snapshot: ReadSnapshot,
) -> List[Dict[str, Any]]:
    """Project attributed entities against `snapshot`, ignoring all untrusted global fields."""
    projected: List[Dict[str, Any]] = []
    for ent in entities or ():
        if not isinstance(ent, dict):
            continue
        ent_id = str(ent.get("id") or "").strip()
        default_kb = str(ent.get("kb_id") or "").strip()
        facts = _filter_and_sort_facts(ent.get("source_facts") or (), snapshot, default_kb_id=default_kb)
        if not facts:
            continue
        winner = facts[0]
        labels = sorted({lbl for f in facts for lbl in f.labels if lbl}, key=lambda s: s.encode("utf-8"))
        tags = sorted({t for f in facts for t in f.tags if t}, key=lambda s: s.encode("utf-8"))
        aliases = sorted({a for f in facts for a in f.aliases if a}, key=lambda s: s.encode("utf-8"))
        props = _merge_fact_properties(facts)
        if labels:
            props["labels"] = list(labels)
        if tags:
            props["tags"] = list(tags)
        if aliases:
            props["aliases"] = list(aliases)
        projected.append(
            {
                "id": ent_id,
                "kb_id": winner.kb_id,
                "name": winner.name,
                "type": winner.type,
                "summary": winner.summary,
                "labels": labels,
                "tags": tags,
                "aliases": aliases,
                "properties": props,
                "readable_sources": _readable_sources_payload(facts),
                "source_count": len(facts),
            }
        )
    projected.sort(key=lambda item: item["id"].encode("utf-8"))
    return projected


def project_graph_relations(
    relations: Iterable[Dict[str, Any]],
    snapshot: ReadSnapshot,
    *,
    surviving_entity_ids: Optional[set[str]] = None,
) -> List[Dict[str, Any]]:
    """Project attributed relations against `snapshot`, optionally pruning dangling endpoints."""
    projected: List[Dict[str, Any]] = []
    for rel in relations or ():
        if not isinstance(rel, dict):
            continue
        rel_id = str(rel.get("id") or "").strip()
        src = str(rel.get("source") or "").strip()
        tgt = str(rel.get("target") or "").strip()
        if surviving_entity_ids is not None and (src not in surviving_entity_ids or tgt not in surviving_entity_ids):
            continue
        default_kb = str(rel.get("kb_id") or "").strip()
        facts = _filter_and_sort_facts(rel.get("source_facts") or (), snapshot, default_kb_id=default_kb)
        if not facts:
            continue
        winner = facts[0]
        rel_type = winner.type or str(rel.get("type") or "").strip()
        description = winner.description or winner.summary
        props = _merge_fact_properties(facts)
        if rel_type:
            props["type"] = rel_type
        if description:
            props["description"] = description
        projected.append(
            {
                "id": rel_id,
                "source": src,
                "target": tgt,
                "kb_id": winner.kb_id,
                "type": rel_type,
                "description": description,
                "properties": props,
                "readable_sources": _readable_sources_payload(facts),
                "source_count": len(facts),
            }
        )
    projected.sort(
        key=lambda item: (
            item["id"].encode("utf-8"),
            item["source"].encode("utf-8"),
            item["target"].encode("utf-8"),
            item["type"].encode("utf-8"),
        )
    )
    return projected


def project_graph_schema(
    entities: Iterable[Dict[str, Any]],
    relations: Iterable[Dict[str, Any]],
    snapshot: ReadSnapshot,
    *,
    sample_query: str = "",
) -> Dict[str, Any]:
    """Recompute graph schema summaries strictly from snapshot-projected entities & relations."""
    proj_entities = project_graph_entities(entities, snapshot)
    ent_by_id = {e["id"]: e for e in proj_entities}
    proj_relations = project_graph_relations(relations, snapshot, surviving_entity_ids=set(ent_by_id.keys()))

    label_counts: Counter[str] = Counter()
    node_prop_counts: Counter[Tuple[str, str]] = Counter()
    for ent in proj_entities:
        ent_labels = ent["labels"] or ([ent["type"]] if ent.get("type") else [])
        for lbl in ent_labels:
            label_counts[lbl] += 1
        owners = ent_labels or ["Node"]
        for owner in owners:
            for k in ent["properties"].keys():
                node_prop_counts[(owner, str(k))] += 1

    rel_counts: Counter[str] = Counter()
    rel_prop_counts: Counter[Tuple[str, str]] = Counter()
    pattern_counts: Counter[Tuple[Tuple[str, ...], str, Tuple[str, ...]]] = Counter()
    for rel in proj_relations:
        rtype = rel["type"]
        if rtype:
            rel_counts[rtype] += 1
        for k in rel["properties"].keys():
            rel_prop_counts[(rtype or "RELATED", str(k))] += 1
        src_ent = ent_by_id.get(rel["source"])
        tgt_ent = ent_by_id.get(rel["target"])
        if src_ent is not None and tgt_ent is not None:
            src_lbls = tuple(src_ent["labels"])
            tgt_lbls = tuple(tgt_ent["labels"])
            pattern_counts[(src_lbls, rtype, tgt_lbls)] += 1

    return {
        "labels": [
            {"label": lbl, "count": label_counts[lbl]}
            for lbl in sorted(label_counts.keys(), key=lambda s: s.encode("utf-8"))
        ],
        "relationships": [
            {"type": rtype, "count": rel_counts[rtype]}
            for rtype in sorted(rel_counts.keys(), key=lambda s: s.encode("utf-8"))
        ],
        "patterns": [
            {
                "sourceLabels": list(src_lbls),
                "relationship": rtype,
                "targetLabels": list(tgt_lbls),
                "count": cnt,
            }
            for (src_lbls, rtype, tgt_lbls), cnt in sorted(
                pattern_counts.items(),
                key=lambda item: (
                    tuple(s.encode("utf-8") for s in item[0][0]),
                    item[0][1].encode("utf-8"),
                    tuple(s.encode("utf-8") for s in item[0][2]),
                ),
            )
        ],
        "nodeProperties": [
            {"owner": owner, "key": key, "count": node_prop_counts[(owner, key)]}
            for owner, key in sorted(node_prop_counts.keys(), key=lambda k: (k[0].encode("utf-8"), k[1].encode("utf-8")))
        ],
        "relProperties": [
            {"owner": owner, "key": key, "count": rel_prop_counts[(owner, key)]}
            for owner, key in sorted(rel_prop_counts.keys(), key=lambda k: (k[0].encode("utf-8"), k[1].encode("utf-8")))
        ],
        "sampleQuery": sample_query,
        "stats": {
            "nodeCount": len(proj_entities),
            "edgeCount": len(proj_relations),
            "executionTime": 0.0,
        },
        "entities": proj_entities,
        "relations": proj_relations,
    }
