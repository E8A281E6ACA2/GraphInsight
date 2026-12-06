"""Dynamic extraction schema assembly and strongly-typed atomic ontology validator."""
from __future__ import annotations

from dataclasses import asdict, dataclass, field
import hashlib
import json
import re
from typing import Any, Dict, FrozenSet, Iterable, List, Mapping, Optional, Tuple

from services.knowledge_discovery.profiling.document_types import DOCUMENT_TYPE_SPECS


COMPOUND_CLASS_SEPARATORS_RE = re.compile(r"(与|和|及|/|&|、)")
FORBIDDEN_FORMAL_CLASS_NAMES = frozenset({"entity", "node", "thing", "object", "item", "unknown"})


class OntologyValidationError(ValueError):
    """Raised when a KB custom ontology schema violates atomic naming or endpoint constraints."""


@dataclass
class DynamicExtractionSchema:
    document_type: str = "unknown"
    domain: str = "general"
    entity_types: List[str] = field(default_factory=list)
    relation_types: List[str] = field(default_factory=list)
    attribute_types: List[str] = field(default_factory=list)

    def to_dict(self) -> Dict[str, Any]:
        return asdict(self)

    def to_prompt_payload(self) -> Dict[str, Any]:
        return {
            "document_type": self.document_type,
            "domain": self.domain,
            "entity_types": [{"name": item} for item in self.entity_types],
            "relation_types": [{"name": item} for item in self.relation_types],
            "attribute_types": [{"name": item} for item in self.attribute_types],
        }


@dataclass
class OntologyProfileSpec:
    """Generic strongly-typed atomic ontology definition bound to a KB."""

    profile_id: str
    name: str
    version: str
    entity_types: Tuple[str, ...]
    predicate_rules: Dict[str, Optional[Tuple[FrozenSet[str], FrozenSet[str]]]]
    event_types: Tuple[str, ...] = ("action_event", "observation_event", "rule_claim")
    acyclic_predicates: FrozenSet[str] = frozenset()
    non_self_loop_predicates: FrozenSet[str] = frozenset()
    disambiguation_rules: Dict[str, Any] = field(default_factory=dict)
    qualifiers: Dict[str, List[str]] = field(default_factory=dict)
    attribute_specs: Dict[str, Any] = field(default_factory=dict)
    sub_types: Dict[str, List[str]] = field(default_factory=dict)
    schema_sha256: str = ""
    raw_schema: Dict[str, Any] = field(default_factory=dict)

    @property
    def entity_type_set(self) -> FrozenSet[str]:
        return frozenset(self.entity_types)


def _normalize_predicate_rule(
    pred_name: str,
    raw_rule: Any,
    allowed_entity_set: FrozenSet[str],
) -> Optional[Tuple[FrozenSet[str], FrozenSet[str]]]:
    if raw_rule is None:
        return None
    if isinstance(raw_rule, Mapping):
        if bool(raw_rule.get("same_type")):
            return None
        subj_list = raw_rule.get("subject_types") or raw_rule.get("subjects") or raw_rule.get("source_types") or []
        obj_list = raw_rule.get("object_types") or raw_rule.get("objects") or raw_rule.get("target_types") or []
    elif isinstance(raw_rule, (list, tuple)) and len(raw_rule) == 2:
        subj_list, obj_list = raw_rule[0], raw_rule[1]
    else:
        raise OntologyValidationError(
            f"predicate {pred_name!r} rule must be null/same_type or {{subject_types, object_types}}"
        )

    clean_subj = frozenset(str(x or "").strip() for x in subj_list if str(x or "").strip())
    clean_obj = frozenset(str(x or "").strip() for x in obj_list if str(x or "").strip())
    if not clean_subj or not clean_obj:
        raise OntologyValidationError(f"predicate {pred_name!r} must declare non-empty subject_types and object_types")

    unknown_subj = clean_subj - allowed_entity_set
    unknown_obj = clean_obj - allowed_entity_set
    if unknown_subj or unknown_obj:
        raise OntologyValidationError(
            f"predicate {pred_name!r} references undeclared entity types: "
            f"subjects={sorted(unknown_subj)}, objects={sorted(unknown_obj)}"
        )
    return clean_subj, clean_obj


def validate_atomic_ontology_schema(
    raw_schema: Mapping[str, Any] | str,
    *,
    profile_id: str = "",
    name: str = "",
    version: str = "",
) -> OntologyProfileSpec:
    """Validate atomic entity naming, predicate endpoint closure, and ontology metadata."""
    if isinstance(raw_schema, str):
        try:
            schema_obj = json.loads(raw_schema)
        except json.JSONDecodeError as exc:
            raise OntologyValidationError(f"invalid ontology JSON: {exc}") from exc
    elif isinstance(raw_schema, Mapping):
        schema_obj = dict(raw_schema)
    else:
        raise OntologyValidationError("ontology schema must be a JSON object")

    raw_entities = schema_obj.get("entity_types") or schema_obj.get("object_types")
    if not isinstance(raw_entities, list) or not raw_entities:
        raise OntologyValidationError("ontology must declare non-empty entity_types list")

    entity_types: List[str] = []
    seen_entities = set()
    sub_types: Dict[str, List[str]] = {}
    for entry in raw_entities:
        if isinstance(entry, Mapping):
            etype = str(entry.get("name") or entry.get("type") or "").strip()
            subs = [str(s).strip() for s in (entry.get("sub_types") or []) if str(s).strip()]
        else:
            etype = str(entry or "").strip()
            subs = []
        if not etype:
            raise OntologyValidationError("entity_types contains blank name")
        if etype.lower() in FORBIDDEN_FORMAL_CLASS_NAMES:
            raise OntologyValidationError(
                f"formal ontology entity_type {etype!r} is too generic / forbidden (cannot be {sorted(FORBIDDEN_FORMAL_CLASS_NAMES)})"
            )
        if COMPOUND_CLASS_SEPARATORS_RE.search(etype):
            raise OntologyValidationError(
                f"compound entity_type {etype!r} violates single-responsibility atomic naming rule"
            )
        if etype in seen_entities:
            raise OntologyValidationError(f"duplicate entity_type {etype!r}")
        seen_entities.add(etype)
        entity_types.append(etype)
        if subs:
            sub_types[etype] = subs

    allowed_set = frozenset(entity_types)
    raw_preds = schema_obj.get("predicate_rules") or schema_obj.get("predicates")
    if raw_preds is None and isinstance(schema_obj.get("predicate_specs"), list):
        raw_preds = {}
        for item in schema_obj["predicate_specs"]:
            if not isinstance(item, Mapping):
                raise OntologyValidationError("predicate_specs entries must be JSON objects")
            p_name = str(item.get("predicate") or "").strip()
            if not p_name:
                raise OntologyValidationError("predicate_specs entry missing predicate name")
            raw_preds[p_name] = item
    if raw_preds is None:
        raw_preds = {}
    if not isinstance(raw_preds, Mapping):
        raise OntologyValidationError("predicate_rules must be a JSON object")

    predicate_rules: Dict[str, Optional[Tuple[FrozenSet[str], FrozenSet[str]]]] = {}
    acyclic = set(str(x).strip() for x in (schema_obj.get("acyclic_predicates") or []) if str(x).strip())
    non_self = set(str(x).strip() for x in (schema_obj.get("non_self_loop_predicates") or []) if str(x).strip())
    for raw_pred_name, raw_rule in raw_preds.items():
        pred_name = str(raw_pred_name or "").strip()
        if not pred_name:
            raise OntologyValidationError("predicate_rules contains blank predicate name")
        if isinstance(raw_rule, Mapping):
            if raw_rule.get("acyclic"):
                acyclic.add(pred_name)
            if raw_rule.get("non_self_loop") or raw_rule.get("no_self_loop"):
                non_self.add(pred_name)
        predicate_rules[pred_name] = _normalize_predicate_rule(pred_name, raw_rule, allowed_set)

    raw_events = schema_obj.get("event_types")
    if isinstance(raw_events, list) and raw_events:
        event_types = tuple(str(x).strip() for x in raw_events if str(x).strip())
    else:
        event_types = ("action_event", "observation_event", "rule_claim")

    disamb = schema_obj.get("disambiguation_rules") or {}
    quals = schema_obj.get("qualifiers") or {
        "modality": ["陈述", "可能", "建议", "目的"],
        "polarity": ["肯定", "否定"],
    }
    attr_specs = schema_obj.get("attribute_specs") or {}
    canonical_json = json.dumps(schema_obj, ensure_ascii=False, sort_keys=True)
    sha = hashlib.sha256(canonical_json.encode("utf-8")).hexdigest()

    return OntologyProfileSpec(
        profile_id=str(profile_id or schema_obj.get("profile_id") or "").strip(),
        name=str(name or schema_obj.get("name") or "custom-ontology").strip(),
        version=str(version or schema_obj.get("version") or "1.0").strip(),
        entity_types=tuple(entity_types),
        predicate_rules=predicate_rules,
        event_types=event_types,
        acyclic_predicates=frozenset(acyclic),
        non_self_loop_predicates=frozenset(non_self),
        disambiguation_rules=dict(disamb) if isinstance(disamb, Mapping) else {},
        qualifiers=dict(quals) if isinstance(quals, Mapping) else {},
        attribute_specs=dict(attr_specs) if isinstance(attr_specs, Mapping) else {},
        sub_types=sub_types,
        schema_sha256=sha,
        raw_schema=schema_obj,
    )


def load_kb_ontology_profile(kb_id: str, profile_id: Optional[str] = None) -> Optional[OntologyProfileSpec]:
    """Load bound atomic ontology profile for kb_id from PG/SQLite; returns None if unbound."""
    clean_kb = str(kb_id or "").strip().lower()
    explicit_pid = str(profile_id or "").strip()
    if not clean_kb and not explicit_pid:
        return None
    try:
        from sqlalchemy import text
        from services.runtime_db import get_runtime_db

        db = next(get_runtime_db())
        try:
            pid = explicit_pid
            if not pid:
                kb_row = db.execute(
                    text("SELECT ontology_profile_id FROM knowledge_bases WHERE id = :kb_id LIMIT 1"),
                    {"kb_id": clean_kb},
                ).mappings().first()
                if not kb_row:
                    return None
                pid = str(kb_row.get("ontology_profile_id") or "").strip()
            if not pid:
                return None
            prof_row = db.execute(
                text(
                    "SELECT profile_id, name, version, schema_json "
                    "FROM kb_ontology_profiles "
                    "WHERE profile_id = :pid AND deleted_at IS NULL LIMIT 1"
                ),
                {"pid": pid},
            ).mappings().first()
            if not prof_row:
                return None
            return validate_atomic_ontology_schema(
                str(prof_row["schema_json"]),
                profile_id=str(prof_row["profile_id"]),
                name=str(prof_row["name"]),
                version=str(prof_row["version"]),
            )
        finally:
            db.close()
    except Exception:
        return None


def build_extraction_schema(profile: Dict[str, Any] | None) -> DynamicExtractionSchema:
    profile = profile or {}
    document_type = str(profile.get("document_type") or "unknown").strip() or "unknown"
    if document_type not in DOCUMENT_TYPE_SPECS:
        document_type = "unknown"
    spec = DOCUMENT_TYPE_SPECS[document_type]
    fallback_spec = DOCUMENT_TYPE_SPECS["unknown"]
    return DynamicExtractionSchema(
        document_type=document_type,
        domain=str(profile.get("domain") or "general").strip() or "general",
        entity_types=_unique([*spec.get("entity_types", []), *profile.get("suggested_entity_types", []), *fallback_spec["entity_types"]])[:18],
        relation_types=_unique([*spec.get("relation_types", []), *profile.get("suggested_relation_types", []), *fallback_spec["relation_types"]])[:18],
        attribute_types=_unique([*spec.get("attribute_types", []), *fallback_spec["attribute_types"]])[:12],
    )


def _unique(values: Iterable[object]) -> List[str]:
    result: List[str] = []
    seen = set()
    for value in values:
        text_val = str(value or "").strip()
        key = text_val.lower()
        if not text_val or key in seen:
            continue
        seen.add(key)
        result.append(text_val)
    return result
