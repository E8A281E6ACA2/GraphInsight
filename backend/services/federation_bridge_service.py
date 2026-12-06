"""Purely generic cross-KB federation bridge service with origin gate (WP5)."""
from __future__ import annotations

import hashlib
import json
from typing import Any, Dict, List, Mapping, Optional, Sequence

from sqlalchemy import text

from services.knowledge_discovery.extraction.schema_extractor import OntologyProfileSpec


ALLOWED_BRIDGE_ORIGINS = frozenset({"authoritative", "verified_rule", "human_curated", "model_candidate"})
NEO4J_PUBLISHABLE_ORIGINS = frozenset({"authoritative", "verified_rule", "human_curated"})
BLOCKED_REVIEW_STATUSES = frozenset({"rejected", "deleted"})


def validate_origin(origin: str) -> str:
    clean = str(origin or "").strip().lower()
    if clean not in ALLOWED_BRIDGE_ORIGINS:
        raise ValueError(f"invalid bridge origin {origin!r}; allowed={sorted(ALLOWED_BRIDGE_ORIGINS)}")
    return clean


def is_publishable_to_neo4j(link: Mapping[str, Any]) -> bool:
    """Enforce WP5 red line: model_candidate and rejected rows stay in PG and NEVER enter Neo4j."""
    origin = str(link.get("origin") or "").strip().lower()
    review_status = str(link.get("review_status") or "").strip().lower()
    if origin not in NEO4J_PUBLISHABLE_ORIGINS:
        return False
    if review_status in BLOCKED_REVIEW_STATUSES:
        return False
    return True


def build_alignment_record(
    *,
    bridge_kb_id: str,
    source_kb_id: str,
    source_entity_key: str,
    target_kb_id: str,
    target_entity_key: str,
    origin: str,
    alignment_kind: str = "equivalent",
    confidence: float = 1.0,
    review_status: Optional[str] = None,
    evidence: str = "",
) -> Dict[str, Any]:
    clean_origin = validate_origin(origin)
    eff_status = str(
        review_status
        or ("pending_review" if clean_origin == "model_candidate" else "auto_verified")
    ).strip()
    aid_mat = f"{bridge_kb_id}|{source_kb_id}|{source_entity_key}|{target_kb_id}|{target_entity_key}|{alignment_kind}"
    return {
        "alignment_id": hashlib.sha256(aid_mat.encode("utf-8")).hexdigest()[:32],
        "bridge_kb_id": bridge_kb_id,
        "source_kb_id": source_kb_id,
        "source_entity_key": source_entity_key,
        "target_kb_id": target_kb_id,
        "target_entity_key": target_entity_key,
        "alignment_kind": str(alignment_kind or "equivalent").strip(),
        "confidence": float(confidence),
        "origin": clean_origin,
        "review_status": eff_status,
        "evidence": str(evidence or ""),
    }


def build_cross_link_record(
    *,
    bridge_kb_id: str,
    source_kb_id: str,
    source_entity_key: str,
    predicate: str,
    target_kb_id: str,
    target_entity_key: str,
    origin: str,
    qualifiers: Optional[Mapping[str, Any]] = None,
    confidence: float = 1.0,
    review_status: Optional[str] = None,
    evidence: str = "",
    ontology: Optional[OntologyProfileSpec] = None,
) -> Dict[str, Any]:
    clean_origin = validate_origin(origin)
    clean_pred = str(predicate or "").strip()
    if not clean_pred:
        raise ValueError("cross link predicate is required")
    if ontology is not None and ontology.predicate_rules and clean_pred not in ontology.predicate_rules:
        raise ValueError(f"predicate {clean_pred!r} is not declared in bridge ontology {ontology.profile_id!r}")

    eff_status = str(
        review_status
        or ("pending_review" if clean_origin == "model_candidate" else "auto_verified")
    ).strip()
    lid_mat = f"{bridge_kb_id}|{source_kb_id}|{source_entity_key}|{clean_pred}|{target_kb_id}|{target_entity_key}"
    return {
        "link_id": hashlib.sha256(lid_mat.encode("utf-8")).hexdigest()[:32],
        "bridge_kb_id": bridge_kb_id,
        "source_kb_id": source_kb_id,
        "source_entity_key": source_entity_key,
        "predicate": clean_pred,
        "target_kb_id": target_kb_id,
        "target_entity_key": target_entity_key,
        "qualifiers_json": json.dumps(dict(qualifiers or {}), ensure_ascii=False),
        "confidence": float(confidence),
        "origin": clean_origin,
        "review_status": eff_status,
        "evidence": str(evidence or ""),
        "neo4j_published": False,
    }


def persist_bridge_records_to_pg(
    target_engine,
    *,
    alignments: Sequence[Mapping[str, Any]] = (),
    cross_links: Sequence[Mapping[str, Any]] = (),
) -> Dict[str, int]:
    """Idempotently persist federation alignments & cross links into PG/SQLite."""
    dialect = str(target_engine.dialect.name or "").lower()
    a_cnt = 0
    l_cnt = 0
    with target_engine.begin() as conn:
        for item in alignments:
            validate_origin(str(item.get("origin") or ""))
            params = {
                "alignment_id": str(item["alignment_id"]),
                "bridge_kb_id": str(item["bridge_kb_id"]),
                "source_kb_id": str(item["source_kb_id"]),
                "source_entity_key": str(item["source_entity_key"]),
                "target_kb_id": str(item["target_kb_id"]),
                "target_entity_key": str(item["target_entity_key"]),
                "alignment_kind": str(item.get("alignment_kind") or "equivalent"),
                "confidence": float(item.get("confidence", 1.0)),
                "origin": str(item["origin"]).strip().lower(),
                "review_status": str(item.get("review_status") or "pending_review"),
                "evidence": str(item.get("evidence") or ""),
            }
            if dialect == "postgresql":
                conn.execute(
                    text(
                        """
                        INSERT INTO kb_entity_alignments (
                            alignment_id, bridge_kb_id, source_kb_id, source_entity_key,
                            target_kb_id, target_entity_key, alignment_kind, confidence, origin, review_status, evidence
                        ) VALUES (
                            :alignment_id, :bridge_kb_id, :source_kb_id, :source_entity_key,
                            :target_kb_id, :target_entity_key, :alignment_kind, :confidence, :origin, :review_status, :evidence
                        ) ON CONFLICT (alignment_id) DO UPDATE SET
                            origin = EXCLUDED.origin,
                            review_status = EXCLUDED.review_status,
                            confidence = EXCLUDED.confidence,
                            updated_at = NOW()
                        """
                    ),
                    params,
                )
            else:
                conn.execute(
                    text(
                        """
                        INSERT OR REPLACE INTO kb_entity_alignments (
                            alignment_id, bridge_kb_id, source_kb_id, source_entity_key,
                            target_kb_id, target_entity_key, alignment_kind, confidence, origin, review_status, evidence
                        ) VALUES (
                            :alignment_id, :bridge_kb_id, :source_kb_id, :source_entity_key,
                            :target_kb_id, :target_entity_key, :alignment_kind, :confidence, :origin, :review_status, :evidence
                        )
                        """
                    ),
                    params,
                )
            a_cnt += 1

        for lnk in cross_links:
            validate_origin(str(lnk.get("origin") or ""))
            lparams = {
                "link_id": str(lnk["link_id"]),
                "bridge_kb_id": str(lnk["bridge_kb_id"]),
                "source_kb_id": str(lnk["source_kb_id"]),
                "source_entity_key": str(lnk["source_entity_key"]),
                "predicate": str(lnk["predicate"]),
                "target_kb_id": str(lnk["target_kb_id"]),
                "target_entity_key": str(lnk["target_entity_key"]),
                "qualifiers_json": str(lnk.get("qualifiers_json") or "{}"),
                "confidence": float(lnk.get("confidence", 1.0)),
                "origin": str(lnk["origin"]).strip().lower(),
                "review_status": str(lnk.get("review_status") or "pending_review"),
                "evidence": str(lnk.get("evidence") or ""),
                "neo4j_published": bool(lnk.get("neo4j_published", False)),
            }
            if dialect == "postgresql":
                conn.execute(
                    text(
                        """
                        INSERT INTO kb_cross_links (
                            link_id, bridge_kb_id, source_kb_id, source_entity_key, predicate,
                            target_kb_id, target_entity_key, qualifiers_json, confidence, origin, review_status, evidence, neo4j_published
                        ) VALUES (
                            :link_id, :bridge_kb_id, :source_kb_id, :source_entity_key, :predicate,
                            :target_kb_id, :target_entity_key, :qualifiers_json, :confidence, :origin, :review_status, :evidence, :neo4j_published
                        ) ON CONFLICT (link_id) DO UPDATE SET
                            origin = EXCLUDED.origin,
                            review_status = EXCLUDED.review_status,
                            qualifiers_json = EXCLUDED.qualifiers_json,
                            confidence = EXCLUDED.confidence,
                            updated_at = NOW()
                        """
                    ),
                    lparams,
                )
            else:
                conn.execute(
                    text(
                        """
                        INSERT OR REPLACE INTO kb_cross_links (
                            link_id, bridge_kb_id, source_kb_id, source_entity_key, predicate,
                            target_kb_id, target_entity_key, qualifiers_json, confidence, origin, review_status, evidence, neo4j_published
                        ) VALUES (
                            :link_id, :bridge_kb_id, :source_kb_id, :source_entity_key, :predicate,
                            :target_kb_id, :target_entity_key, :qualifiers_json, :confidence, :origin, :review_status, :evidence, :neo4j_published
                        )
                        """
                    ),
                    lparams,
                )
            l_cnt += 1
    return {"alignments": a_cnt, "cross_links": l_cnt}


def publish_verified_bridge_links_to_neo4j(
    driver,
    *,
    bridge_kb_id: str,
    cross_links: Sequence[Mapping[str, Any]],
) -> Dict[str, int]:
    """
    Publish only verified cross-KB bridge links to Neo4j as generic :BRIDGE_LINK edges.
    Strictly skips model_candidate and rejected rows.
    """
    publishable = [dict(item) for item in cross_links if is_publishable_to_neo4j(item)]
    blocked = len(cross_links) - len(publishable)
    if driver is None or not publishable:
        return {"published": 0, "blocked_unverified": blocked}

    rows = [
        {
            "link_id": str(item["link_id"]),
            "bridge_kb_id": bridge_kb_id,
            "source_kb_id": str(item["source_kb_id"]),
            "source_entity_key": str(item["source_entity_key"]),
            "target_kb_id": str(item["target_kb_id"]),
            "target_entity_key": str(item["target_entity_key"]),
            "predicate": str(item["predicate"]),
            "qualifiers_json": str(item.get("qualifiers_json") or "{}"),
            "confidence": float(item.get("confidence", 1.0)),
            "origin": str(item["origin"]).strip().lower(),
            "evidence": str(item.get("evidence") or "")[:300],
        }
        for item in publishable
    ]
    with driver.session() as session:
        session.run(
            """
            UNWIND $rows AS row
            MATCH (s:Entity {kb_id: row.source_kb_id, entity_key: row.source_entity_key})
            MATCH (t:Entity {kb_id: row.target_kb_id, entity_key: row.target_entity_key})
            MERGE (s)-[r:BRIDGE_LINK {link_id: row.link_id}]->(t)
            SET r.bridge_kb_id = row.bridge_kb_id,
                r.predicate = row.predicate,
                r.qualifiers_json = row.qualifiers_json,
                r.confidence = row.confidence,
                r.origin = row.origin,
                r.evidence = row.evidence
            """,
            rows=rows,
        )
    return {"published": len(rows), "blocked_unverified": blocked}
