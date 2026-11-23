"""4-Dimension Citation Verifier & Fixed 6-Question Quality Baseline (GI-WO-055.03)."""
from __future__ import annotations

import inspect
import re
from typing import Any, Callable, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple

from services.graph_source_projection import project_graph_entities, project_graph_relations
from services.read_snapshot import ReadSnapshot


UNVERIFIED_QUALITY_DIMENSIONS = [
    "signed_corpus_thresholds",
    "live_llm_evaluation",
    "latency_cost_slo",
]
THRESHOLD_SIGNOFF_STATUS = "UNSIGNED_NOT_CLAIMED_PASSED"


def _normalize_text(text: Any) -> str:
    return re.sub(r"\s+", " ", str(text or "")).strip().lower()


def _strip_ellipsis(text: str) -> str:
    cleaned = str(text or "").strip()
    while cleaned.endswith("...") or cleaned.endswith("…"):
        if cleaned.endswith("..."):
            cleaned = cleaned[:-3].rstrip()
        else:
            cleaned = cleaned[:-1].rstrip()
    return cleaned


def _lookup_doc_record(
    doc_content_map: Optional[Mapping[Any, Any]],
    kb_id: str,
    doc_id: str,
    chunk_id: str,
) -> Tuple[bool, bool, Optional[int], Optional[int], str]:
    """Return (found, resource_exists, generation, content_revision, published_text)."""
    if doc_content_map is None:
        return (False, False, None, None, "")

    candidate_keys: List[Any] = []
    if kb_id and doc_id and chunk_id:
        candidate_keys.append((kb_id, doc_id, chunk_id))
    if kb_id and doc_id:
        candidate_keys.append((kb_id, doc_id))
    if doc_id:
        candidate_keys.append(doc_id)
    if kb_id and chunk_id:
        candidate_keys.append((kb_id, chunk_id))
    if chunk_id:
        candidate_keys.append(chunk_id)

    record: Any = None
    found = False
    for key in candidate_keys:
        if key in doc_content_map:
            record = doc_content_map[key]
            found = True
            break

    if not found:
        return (False, False, None, None, "")

    if isinstance(record, str):
        return (True, True, None, None, record)

    if not isinstance(record, Mapping):
        return (True, False, None, None, "")

    deleted = bool(record.get("deleted"))
    exists = bool(record.get("exists", True)) and not deleted
    pub_gen: Optional[int] = None
    raw_gen = record.get("generation")
    if raw_gen is not None and not isinstance(raw_gen, bool):
        try:
            pub_gen = int(raw_gen)
        except (TypeError, ValueError):
            pub_gen = None

    pub_rev: Optional[int] = None
    raw_rev = record.get("content_revision", record.get("published_revision"))
    if raw_rev is not None and not isinstance(raw_rev, bool):
        try:
            pub_rev = int(raw_rev)
        except (TypeError, ValueError):
            pub_rev = None

    pub_text = str(record.get("text") or record.get("content") or "")

    chunks_map = record.get("chunks")
    if chunk_id and isinstance(chunks_map, Mapping) and chunk_id in chunks_map:
        c_rec = chunks_map[chunk_id]
        if isinstance(c_rec, str):
            pub_text = c_rec
        elif isinstance(c_rec, Mapping):
            if bool(c_rec.get("deleted")) or not bool(c_rec.get("exists", True)):
                exists = False
            c_text = c_rec.get("text") if c_rec.get("text") is not None else c_rec.get("content")
            if c_text is not None:
                pub_text = str(c_text)
            c_rev = c_rec.get("content_revision")
            if c_rev is not None and not isinstance(c_rev, bool):
                try:
                    pub_rev = int(c_rev)
                except (TypeError, ValueError):
                    pass

    revisions_map = record.get("revisions")
    if pub_rev is not None and isinstance(revisions_map, Mapping) and pub_rev in revisions_map:
        r_rec = revisions_map[pub_rev]
        if isinstance(r_rec, str):
            pub_text = r_rec
        elif isinstance(r_rec, Mapping):
            r_text = r_rec.get("text") if r_rec.get("text") is not None else r_rec.get("content")
            if r_text is not None:
                pub_text = str(r_text)

    if not exists:
        pub_text = ""

    return (True, exists, pub_gen, pub_rev, pub_text)


def _readable_sources_valid(sources: Any, snapshot: Optional[ReadSnapshot]) -> bool:
    if snapshot is None or not isinstance(sources, (list, tuple)) or not sources:
        return False
    for rs in sources:
        if not isinstance(rs, Mapping):
            return False
        kb_id = str(rs.get("kb_id") or "").strip()
        doc_id = str(rs.get("document_id") or rs.get("doc_id") or "").strip()
        try:
            gen = int(rs.get("generation"))
        except (TypeError, ValueError):
            return False
        if not kb_id or not doc_id or not snapshot.allows_source(kb_id, doc_id, gen):
            return False
    return True


def _check_relation_support(
    citation: Mapping[str, Any],
    snapshot: Optional[ReadSnapshot],
    reasons: List[str],
) -> Tuple[bool, bool]:
    """Return (has_relation_payload, relation_supported)."""
    has_rel = any(k in citation for k in ("graph_relations", "relations", "relation")) or (
        str(citation.get("type") or citation.get("kind") or "").strip().lower() == "relation"
    )
    if not has_rel:
        return (False, True)

    if snapshot is None:
        reasons.append("snapshot_missing_for_relation")
        return (True, False)

    surviving_entity_ids: Optional[set[str]] = None
    if isinstance(citation.get("graph_entities"), (list, tuple)):
        raw_ents = list(citation.get("graph_entities") or [])
        with_facts = [e for e in raw_ents if isinstance(e, Mapping) and "source_facts" in e]
        projected_ents = project_graph_entities(with_facts, snapshot)
        already_ok = [
            e
            for e in raw_ents
            if isinstance(e, Mapping)
            and "source_facts" not in e
            and _readable_sources_valid(e.get("readable_sources"), snapshot)
        ]
        surviving_entity_ids = {
            str(ent.get("id") or ent.get("name") or "").strip()
            for ent in (projected_ents + already_ok)
            if str(ent.get("id") or ent.get("name") or "").strip()
        }

    raw_rels: List[Mapping[str, Any]] = []
    if "graph_relations" in citation and citation.get("graph_relations") is not None:
        if not isinstance(citation.get("graph_relations"), (list, tuple)):
            reasons.append("invalid_graph_relations_payload")
            return (True, False)
        raw_rels.extend(r for r in citation.get("graph_relations") if isinstance(r, Mapping))
    if "relations" in citation and citation.get("relations") is not None:
        if not isinstance(citation.get("relations"), (list, tuple)):
            reasons.append("invalid_relations_payload")
            return (True, False)
        raw_rels.extend(r for r in citation.get("relations") if isinstance(r, Mapping))
    if "relation" in citation and citation.get("relation") is not None:
        rel_obj = citation.get("relation")
        if not isinstance(rel_obj, Mapping):
            reasons.append("invalid_relation_payload")
            return (True, False)
        raw_rels.append(rel_obj)
    if str(citation.get("type") or citation.get("kind") or "").strip().lower() == "relation" and not raw_rels:
        raw_rels.append(citation)

    if not raw_rels:
        reasons.append("empty_graph_relations")
        return (True, False)

    for rel in raw_rels:
        src = str(rel.get("source") or "").strip()
        tgt = str(rel.get("target") or "").strip()
        if surviving_entity_ids is not None and (src not in surviving_entity_ids or tgt not in surviving_entity_ids):
            reasons.append("dangling_relation_endpoint")
            return (True, False)
        if "source_facts" in rel:
            projected = project_graph_relations([dict(rel)], snapshot, surviving_entity_ids=surviving_entity_ids)
            if not projected:
                reasons.append("unreadable_or_unattributed_relation")
                return (True, False)
        elif "readable_sources" in rel:
            if not _readable_sources_valid(rel.get("readable_sources"), snapshot):
                reasons.append("unreadable_projected_relation")
                return (True, False)
        else:
            reasons.append("unattributed_graph_relation")
            return (True, False)

    return (True, True)


def verify_citation_dimensions(
    citation: Mapping[str, Any],
    snapshot: Optional[ReadSnapshot],
    doc_content_map: Optional[Mapping[Any, Any]],
) -> Dict[str, Any]:
    """Evaluate the 4 independent citation dimensions (`F-Q02-01`)."""
    reasons: List[str] = []
    if not isinstance(citation, Mapping):
        return {
            "resource_exists": False,
            "version_matches": False,
            "authorized": False,
            "evidence_supported": False,
            "citation_valid": False,
            "reasons": ["invalid_citation_object"],
        }

    kb_id = str(citation.get("kb_id") or "").strip()
    doc_id = str(citation.get("doc_id") or citation.get("document_id") or "").strip()
    chunk_id = str(citation.get("chunk_id") or citation.get("id") or "").strip()
    cit_deleted = bool(citation.get("deleted"))

    found, doc_exists, pub_gen, pub_rev, pub_text = _lookup_doc_record(doc_content_map, kb_id, doc_id, chunk_id)

    allowed = snapshot.get_allowed(kb_id, doc_id) if (snapshot is not None and kb_id and doc_id) else None

    # 1. resource_exists
    if cit_deleted or not doc_id:
        resource_exists = False
        reasons.append("resource_deleted_or_missing_doc_id")
    elif doc_content_map is not None:
        resource_exists = bool(found and doc_exists)
        if not resource_exists:
            reasons.append("resource_deleted" if found else "resource_missing")
    else:
        resource_exists = bool(allowed is not None)
        if not resource_exists:
            reasons.append("resource_not_in_snapshot")

    # 2. authorized
    authorized = bool(snapshot is not None and kb_id and doc_id and snapshot.is_authorized_for(kb_id, doc_id))
    if not authorized:
        reasons.append("unauthorized_scope")

    # 3. version_matches
    version_matches = True
    expected_gen = allowed.generation if allowed is not None else pub_gen
    expected_rev: Optional[int] = None
    chunk_revs = getattr(allowed, "chunk_revisions", None) or {} if allowed is not None else {}
    if chunk_revs:
        if chunk_id:
            if chunk_id in chunk_revs:
                expected_rev = int(chunk_revs[chunk_id])
            else:
                version_matches = False
                reasons.append("chunk_not_in_published_revision_set")
        else:
            unique_revs = set(chunk_revs.values())
            if pub_rev is not None:
                expected_rev = pub_rev
            elif len(unique_revs) == 1:
                expected_rev = next(iter(unique_revs))
            else:
                version_matches = False
                reasons.append("missing_chunk_id_for_revision_check")
    elif pub_rev is not None:
        expected_rev = pub_rev
    elif allowed is not None and allowed.source_version is not None:
        expected_rev = int(allowed.source_version)

    if expected_gen is None and expected_rev is None:
        version_matches = False
        reasons.append("published_version_unknown")

    raw_cit_gen = citation.get("generation")
    if raw_cit_gen is not None and str(raw_cit_gen).strip() != "":
        if isinstance(raw_cit_gen, bool) or expected_gen is None:
            version_matches = False
            reasons.append("generation_mismatch")
        else:
            try:
                if int(raw_cit_gen) != int(expected_gen):
                    version_matches = False
                    reasons.append("generation_mismatch")
            except (TypeError, ValueError):
                version_matches = False
                reasons.append("invalid_citation_generation")

    raw_cit_rev = citation.get("content_revision")
    if expected_rev is not None:
        if raw_cit_rev is None or isinstance(raw_cit_rev, bool):
            version_matches = False
            reasons.append("content_revision_missing_or_stale")
        else:
            try:
                if int(raw_cit_rev) != int(expected_rev):
                    version_matches = False
                    reasons.append("content_revision_mismatch")
            except (TypeError, ValueError):
                version_matches = False
                reasons.append("invalid_content_revision")

    # 4. evidence_supported
    has_rel, relation_ok = _check_relation_support(citation, snapshot, reasons)
    raw_claim = str(citation.get("claim") or citation.get("snippet") or citation.get("text") or "").strip()
    stripped_claim = _strip_ellipsis(raw_claim)
    norm_claim = _normalize_text(stripped_claim)
    norm_doc = _normalize_text(pub_text) if resource_exists else ""

    if has_rel:
        if norm_claim:
            text_ok = bool(norm_doc and norm_claim in norm_doc)
            if not text_ok:
                reasons.append("claim_not_grounded_in_published_text")
            evidence_supported = bool(relation_ok and text_ok)
        else:
            evidence_supported = bool(relation_ok)
    else:
        if not norm_claim:
            reasons.append("missing_supported_claim_or_snippet")
            evidence_supported = False
        elif not norm_doc or norm_claim not in norm_doc:
            reasons.append("claim_not_grounded_in_published_text")
            evidence_supported = False
        else:
            evidence_supported = True

    citation_valid = bool(resource_exists and version_matches and authorized and evidence_supported)
    return {
        "resource_exists": resource_exists,
        "version_matches": version_matches,
        "authorized": authorized,
        "evidence_supported": evidence_supported,
        "citation_valid": citation_valid,
        "reasons": reasons,
    }


def score_citation_batch(
    citations: Sequence[Mapping[str, Any]],
    snapshot: Optional[ReadSnapshot],
    doc_content_map: Optional[Mapping[Any, Any]],
) -> Dict[str, Any]:
    """Score a batch of citations across all 4 dimensions keeping every item in denominator."""
    items = [verify_citation_dimensions(c, snapshot, doc_content_map) for c in (citations or ())]
    total = len(items)
    if total == 0:
        return {
            "total": 0,
            "resource_rate": 0.0,
            "version_rate": 0.0,
            "auth_rate": 0.0,
            "support_rate": 0.0,
            "valid_rate": 0.0,
            "items": [],
        }

    return {
        "total": total,
        "resource_rate": round(sum(1 for it in items if it["resource_exists"]) / total, 4),
        "version_rate": round(sum(1 for it in items if it["version_matches"]) / total, 4),
        "auth_rate": round(sum(1 for it in items if it["authorized"]) / total, 4),
        "support_rate": round(sum(1 for it in items if it["evidence_supported"]) / total, 4),
        "valid_rate": round(sum(1 for it in items if it["citation_valid"]) / total, 4),
        "items": items,
    }


def _invoke_with_accepted_kwargs(fn: Callable[..., Any], positional: List[Any], optional_kwargs: Dict[str, Any]) -> Any:
    try:
        sig = inspect.signature(fn)
    except (TypeError, ValueError):
        return fn(*positional)

    params = list(sig.parameters.values())
    accepts_var_kw = any(p.kind == inspect.Parameter.VAR_KEYWORD for p in params)
    filtered = dict(optional_kwargs) if accepts_var_kw else {k: v for k, v in optional_kwargs.items() if k in sig.parameters}
    if "case" in sig.parameters:
        return fn(**filtered)

    pos_slots = [
        p for p in params if p.kind in (inspect.Parameter.POSITIONAL_ONLY, inspect.Parameter.POSITIONAL_OR_KEYWORD)
    ]
    bound_count = min(len(positional), len(pos_slots))
    used_pos = positional[:bound_count]
    bound_names = {p.name for p in pos_slots[:bound_count]}
    filtered = {k: v for k, v in filtered.items() if k not in bound_names}
    return fn(*used_pos, **filtered)


def evaluate_fixed_quality_suite(
    cases: Sequence[Mapping[str, Any]],
    retrieval_fn: Optional[Callable[..., Any]],
    answer_fn: Callable[..., Any],
    snapshot: Optional[ReadSnapshot],
    *,
    doc_content_map: Optional[Mapping[Any, Any]] = None,
) -> Dict[str, Any]:
    """Run the fixed 6-question quality suite (`F-Q01-01`), preserving all cases in denominator."""
    case_list = list(cases or ())
    case_results: List[Dict[str, Any]] = []
    all_citation_scores: List[Dict[str, Any]] = []

    for idx, case in enumerate(case_list, start=1):
        case_id = str(case.get("case_id") or case.get("id") or f"q{idx}")
        question = str(case.get("question") or "")
        kb_ids = [str(k) for k in (case.get("kb_ids") or []) if str(k).strip()]
        if not kb_ids and snapshot is not None:
            kb_ids = list(snapshot.kb_ids)
        document_ids = case.get("document_ids")
        top_k = int(case.get("top_k") or 5)
        history = case.get("conversation_history")
        case_doc_map = case.get("doc_content_map") if case.get("doc_content_map") is not None else doc_content_map

        reasons: List[str] = []
        retrieved_res: Any = None
        answer_res: Any = None

        try:
            if retrieval_fn is not None:
                retrieved_res = _invoke_with_accepted_kwargs(
                    retrieval_fn,
                    [question, top_k],
                    {
                        "case": case,
                        "kb_ids": kb_ids,
                        "document_ids": document_ids,
                        "top_k": top_k,
                        "read_snapshot": snapshot,
                        "snapshot": snapshot,
                    },
                )
            answer_res = _invoke_with_accepted_kwargs(
                answer_fn,
                [question, top_k],
                {
                    "case": case,
                    "kb_ids": kb_ids,
                    "document_ids": document_ids,
                    "top_k": top_k,
                    "conversation_history": history,
                    "read_snapshot": snapshot,
                    "snapshot": snapshot,
                    "retrieved": retrieved_res,
                },
            )
        except Exception as exc:  # noqa: BLE001
            reasons.append(f"execution_error:{type(exc).__name__}:{exc}")
            case_results.append(
                {
                    "case_id": case_id,
                    "kind": str(case.get("kind") or ""),
                    "passed": False,
                    "reasons": reasons,
                    "citations_count": 0,
                    "citation_scores": [],
                }
            )
            continue

        answer_dict = answer_res if isinstance(answer_res, Mapping) else {"answer": str(answer_res or ""), "citations": []}
        answer_text = str(answer_dict.get("answer") or "")
        citations = [c for c in (answer_dict.get("citations") or []) if isinstance(c, Mapping)]
        trace_gen = ((answer_dict.get("trace") or {}).get("generation") or {}) if isinstance(answer_dict.get("trace"), Mapping) else {}
        trace_ret = ((answer_dict.get("trace") or {}).get("retrieval") or {}) if isinstance(answer_dict.get("trace"), Mapping) else {}

        expect_refusal = bool(case.get("expect_refusal"))
        if expect_refusal:
            gen_mode = str(trace_gen.get("mode") or "")
            refusal_markers = ("没有找到", "未找到", "不足", "无法", "no evidence", "insufficient", "cannot verify", "not found")
            has_refusal_phrase = any(m in answer_text.lower() for m in refusal_markers)
            if citations:
                reasons.append("expected_refusal_got_citations")
            if gen_mode != "skipped_no_citations" and not has_refusal_phrase:
                reasons.append("expected_explicit_refusal")

        for term in case.get("expected_terms") or case.get("must_include") or []:
            t_str = str(term)
            if t_str and t_str not in answer_text:
                reasons.append(f"missing_expected_term:{t_str}")

        combined_citation_text = " ".join(
            f"{c.get('title', '')} {c.get('text', '')} {c.get('snippet', '')} {c.get('claim', '')}"
            for c in citations
        )
        for bad in case.get("forbidden_terms") or case.get("must_exclude") or []:
            b_str = str(bad)
            if b_str and (b_str in answer_text or b_str in combined_citation_text):
                reasons.append(f"leaked_forbidden_term:{b_str}")

        min_citations = int(case.get("min_citations") or 0)
        if len(citations) < min_citations:
            reasons.append(f"insufficient_citations:{len(citations)}<{min_citations}")

        cited_doc_ids = {str(c.get("doc_id") or c.get("document_id") or "").strip() for c in citations if str(c.get("doc_id") or c.get("document_id") or "").strip()}
        for req_doc in case.get("expected_doc_ids") or []:
            if str(req_doc) not in cited_doc_ids:
                reasons.append(f"missing_expected_doc:{req_doc}")
        for bad_doc in case.get("forbidden_doc_ids") or []:
            if str(bad_doc) in cited_doc_ids:
                reasons.append(f"leaked_forbidden_doc:{bad_doc}")

        expected_scope_kbs = {str(k) for k in (case.get("expected_scope_kb_ids") or []) if str(k).strip()}
        if expected_scope_kbs:
            cited_kbs = {str(c.get("kb_id") or "").strip() for c in citations if str(c.get("kb_id") or "").strip()}
            trace_scope_kbs = {str(k) for k in ((trace_ret.get("scope") or {}).get("kb_ids") or []) if str(k).strip()}
            if not cited_kbs.issubset(expected_scope_kbs) or (trace_scope_kbs and not trace_scope_kbs.issubset(expected_scope_kbs)):
                reasons.append("scope_widened_kb")

        expected_scope_docs = {str(d) for d in (case.get("expected_scope_doc_ids") or []) if str(d).strip()}
        if expected_scope_docs and not cited_doc_ids.issubset(expected_scope_docs):
            reasons.append("scope_widened_doc")

        case_citation_scores: List[Dict[str, Any]] = []
        if citations and (case_doc_map is not None or snapshot is not None):
            batch = score_citation_batch(citations, snapshot, case_doc_map)
            case_citation_scores = list(batch["items"])
            all_citation_scores.extend(case_citation_scores)
            if bool(case.get("require_valid_citations", case_doc_map is not None)) and batch["valid_rate"] < 1.0:
                reasons.append("citation_dimension_failed")

        custom_validator = case.get("custom_validator")
        if callable(custom_validator):
            try:
                if not bool(custom_validator(retrieved_res, answer_dict)):
                    reasons.append("custom_validator_failed")
            except Exception as exc:  # noqa: BLE001
                reasons.append(f"custom_validator_error:{exc}")

        case_results.append(
            {
                "case_id": case_id,
                "kind": str(case.get("kind") or ""),
                "passed": len(reasons) == 0,
                "reasons": reasons,
                "citations_count": len(citations),
                "citation_scores": case_citation_scores,
            }
        )

    cases_total = len(case_list)
    cases_passed = sum(1 for res in case_results if res["passed"])
    cit_total = len(all_citation_scores)
    dimension_rates = {
        "case_pass_rate": round(cases_passed / cases_total, 4) if cases_total else 0.0,
        "resource_rate": round(sum(1 for it in all_citation_scores if it["resource_exists"]) / cit_total, 4) if cit_total else 0.0,
        "version_rate": round(sum(1 for it in all_citation_scores if it["version_matches"]) / cit_total, 4) if cit_total else 0.0,
        "auth_rate": round(sum(1 for it in all_citation_scores if it["authorized"]) / cit_total, 4) if cit_total else 0.0,
        "support_rate": round(sum(1 for it in all_citation_scores if it["evidence_supported"]) / cit_total, 4) if cit_total else 0.0,
        "valid_rate": round(sum(1 for it in all_citation_scores if it["citation_valid"]) / cit_total, 4) if cit_total else 0.0,
    }

    return {
        "cases_total": cases_total,
        "cases_passed": cases_passed,
        "case_results": case_results,
        "dimension_rates": dimension_rates,
        "threshold_signoff_status": THRESHOLD_SIGNOFF_STATUS,
        "unverified_dimensions": list(UNVERIFIED_QUALITY_DIMENSIONS),
    }
