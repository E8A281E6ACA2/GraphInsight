"""Generic Layer-0 document frontmatter extraction, verbatim org/author validation, and graph derivation."""
from __future__ import annotations

from dataclasses import dataclass, field
import json
from pathlib import Path
import re
from typing import Any, Dict, List, Mapping, Optional, Sequence, Tuple
import unicodedata

from services.mineru_bundle_importer import sha256_file
from services.knowledge_discovery.chunking.structured_chunker import is_garbled_text
from services.scope_contract import entity_key as scope_entity_key


_BODY_START_RE = re.compile(r"^(?:1\s*引言|1\s*前言|1\s*材料与方法|1\s*Introduction|1\s*Background|一、|引言$|前言$|Introduction$)", re.IGNORECASE)
_REF_HEAD_RE = re.compile(r"^(?:参考文献|references|bibliography)\b", re.IGNORECASE)
_WS_RE = re.compile(r"\s+")
_SKIP_TYPES = frozenset({"header", "footer", "page_number", "index", "ref_text", "image", "chart"})
_STRIP_PUNCT_RE = re.compile(r"[\s《》〈〉「」『』“”\"'()（）\[\]【】·•,，.。;；:：、*＊]+")


@dataclass
class FrontmatterOrg:
    org_index: int
    name: str
    primary_org: str
    sub_unit: Optional[str] = None
    org_type: Optional[str] = None


@dataclass
class FrontmatterAuthor:
    name: str
    author_order: int = 1
    is_corresponding: bool = False
    role: str = "author"
    org_indices: List[int] = field(default_factory=list)


@dataclass
class FrontmatterExtract:
    title: str
    subtitle: Optional[str] = None
    doc_type: str = "document"
    pub_year: Optional[int] = None
    venue_or_publisher: Optional[str] = None
    keywords: List[str] = field(default_factory=list)
    abstract: Optional[str] = None
    authors: List[FrontmatterAuthor] = field(default_factory=list)
    orgs: List[FrontmatterOrg] = field(default_factory=list)


def normalize_surface_for_disamb(text: str) -> str:
    s = unicodedata.normalize("NFKC", str(text or "")).strip()
    s = _STRIP_PUNCT_RE.sub("", s)
    return s or unicodedata.normalize("NFKC", str(text or "")).strip()


def person_disambiguation_key(name: str, primary_org: Optional[str], *, scope_suffix: str = "") -> str:
    norm_name = normalize_surface_for_disamb(name)
    if primary_org and str(primary_org).strip():
        return f"person::{norm_name}::{normalize_surface_for_disamb(primary_org)}"
    if scope_suffix:
        return f"person::{norm_name}::no_org::{scope_suffix}"
    return f"person::{norm_name}::no_org"


def _strip_markup(text: str) -> str:
    cleaned = re.sub(r"<[^>]+>", " ", str(text or ""))
    return _WS_RE.sub("", unicodedata.normalize("NFKC", cleaned)).casefold()


def extract_frontmatter_text(
    bundle_dir: Path,
    *,
    extra_body_start_patterns: Optional[Sequence[str]] = None,
) -> Tuple[str, Dict[str, Any]]:
    """Read-only extract frontmatter text from page_idx=0 (and up to 2 abstract blocks on page_idx=1)."""
    comp_path = bundle_dir / "completed.json"
    sc_path = bundle_dir / "structured_content.json"
    if not comp_path.exists() or not sc_path.exists():
        raise FileNotFoundError(f"Missing MinerU outputs in {bundle_dir}")

    completed = json.loads(comp_path.read_text(encoding="utf-8"))
    expected_sc_sha = str((completed.get("assets") or {}).get("structured_content.json") or "").strip().lower()
    actual_sc_sha = sha256_file(sc_path).lower()
    if expected_sc_sha and actual_sc_sha != expected_sc_sha:
        raise ValueError(f"structured_content.json sha256 mismatch for {bundle_dir.name}")

    sc = json.loads(sc_path.read_text(encoding="utf-8"))
    pages = sc.get("pages", [])
    collected: List[str] = []
    extra_res = [re.compile(p, re.IGNORECASE) for p in (extra_body_start_patterns or []) if str(p).strip()]

    for p_pos, page in enumerate(pages[:2]):
        blocks = page.get("blocks", [])
        added_on_p1 = 0
        for blk in blocks:
            bt = str(blk.get("type") or "").strip().lower()
            if bt in _SKIP_TYPES:
                continue
            txt = str(blk.get("content") or blk.get("text") or "").strip()
            if not txt:
                continue
            if is_garbled_text(txt)[0]:
                continue
            if _REF_HEAD_RE.match(txt):
                break
            if bt in ("doc_title", "paragraph_title") and (
                _BODY_START_RE.match(txt) or any(rx.match(txt) for rx in extra_res)
            ):
                break
            if p_pos == 1:
                if bt in ("doc_title", "paragraph_title") and not any(
                    k in txt for k in ("摘要", "Abstract", "关键词", "Key")
                ):
                    break
                if added_on_p1 >= 2:
                    break
                added_on_p1 += 1
            collected.append(txt)

    meta = {
        "page_count": len(pages),
        "raw_sha256": str(((completed.get("identity") or {}).get("fingerprint") or {}).get("sha256") or ""),
        "sc_metadata": sc.get("metadata", {}),
    }
    return "\n".join(collected), meta


def validate_frontmatter_extraction(
    frontmatter_text: str,
    raw_data: Mapping[str, Any],
) -> Tuple[bool, List[str], Optional[FrontmatterExtract]]:
    """Validate frontmatter JSON and enforce author.name, org.name, and org.primary_org appear in source text."""
    errors: List[str] = []
    if not isinstance(raw_data, Mapping):
        return False, ["frontmatter payload must be an object"], None

    title = str(raw_data.get("title") or "").strip()
    if not title:
        errors.append("title is required")

    orgs: List[FrontmatterOrg] = []
    for idx, raw_o in enumerate(raw_data.get("orgs") or []):
        if not isinstance(raw_o, Mapping):
            errors.append(f"orgs[{idx}]: must be object")
            continue
        o_name = str(raw_o.get("name") or "").strip()
        p_org = str(raw_o.get("primary_org") or "").strip()
        if not o_name or not p_org or int(raw_o.get("org_index") or 0) < 1:
            errors.append(f"orgs[{idx}]: invalid org_index/name/primary_org")
            continue
        orgs.append(
            FrontmatterOrg(
                org_index=int(raw_o["org_index"]),
                name=o_name,
                primary_org=p_org,
                sub_unit=str(raw_o["sub_unit"]).strip() if raw_o.get("sub_unit") else None,
                org_type=str(raw_o["org_type"]).strip() if raw_o.get("org_type") else None,
            )
        )

    authors: List[FrontmatterAuthor] = []
    for idx, raw_a in enumerate(raw_data.get("authors") or []):
        if not isinstance(raw_a, Mapping):
            errors.append(f"authors[{idx}]: must be object")
            continue
        a_name = str(raw_a.get("name") or "").strip()
        if not a_name:
            errors.append(f"authors[{idx}]: missing name")
            continue
        authors.append(
            FrontmatterAuthor(
                name=a_name,
                author_order=max(1, int(raw_a.get("author_order") or (idx + 1))),
                is_corresponding=bool(raw_a.get("is_corresponding", False)),
                role=str(raw_a.get("role") or "author").strip() or "author",
                org_indices=[int(i) for i in (raw_a.get("org_indices") or [])],
            )
        )

    norm_src = _strip_markup(frontmatter_text)
    valid_org_indices = {o.org_index for o in orgs}

    for idx, org in enumerate(orgs):
        if _strip_markup(org.name) not in norm_src or _strip_markup(org.primary_org) not in norm_src:
            errors.append(
                f"orgs[{idx}] (name={org.name!r}, primary_org={org.primary_org!r}): must both appear in frontmatter_text"
            )

    for idx, author in enumerate(authors):
        if _strip_markup(author.name) not in norm_src:
            errors.append(f"authors[{idx}] ({author.name}): not found in frontmatter_text")
        for oi in author.org_indices:
            if oi not in valid_org_indices:
                errors.append(f"authors[{idx}] ({author.name}): unknown org_index {oi}")

    if errors:
        return False, errors, None

    parsed = FrontmatterExtract(
        title=title,
        subtitle=str(raw_data["subtitle"]).strip() if raw_data.get("subtitle") else None,
        doc_type=str(raw_data.get("doc_type") or "document").strip() or "document",
        pub_year=int(raw_data["pub_year"]) if raw_data.get("pub_year") is not None else None,
        venue_or_publisher=str(raw_data["venue_or_publisher"]).strip() if raw_data.get("venue_or_publisher") else None,
        keywords=[str(k).strip() for k in (raw_data.get("keywords") or []) if str(k).strip()],
        abstract=str(raw_data["abstract"]).strip() if raw_data.get("abstract") else None,
        authors=authors,
        orgs=orgs,
    )
    return True, [], parsed


def derive_frontmatter_graph(
    *,
    kb_id: str,
    doc_id: str,
    work_id: str,
    fm: FrontmatterExtract,
    work_entity_type: str = "Document",
    person_entity_type: str = "Person",
    org_entity_type: str = "Organization",
    authored_predicate: str = "authored",
    affiliated_predicate: str = "affiliated_with",
    coauthored_predicate: str = "coauthored_with",
) -> Dict[str, Any]:
    """Deterministically derive (Work, Person, Org) nodes + co-author/affiliation relations with (name, primary_org) keys."""
    w_key = scope_entity_key(kb_id, normalize_surface_for_disamb(fm.title), work_entity_type)
    entities: List[Dict[str, Any]] = [
        {
            "local_id": "FM_W0",
            "entity_key": w_key,
            "name": fm.title,
            "entity_type": work_entity_type,
            "sub_type": fm.doc_type,
            "evidence": fm.title,
        }
    ]

    org_by_idx: Dict[int, Dict[str, Any]] = {}
    for org in fm.orgs:
        oid = f"FM_O{org.org_index}"
        okey = scope_entity_key(kb_id, normalize_surface_for_disamb(org.primary_org), org_entity_type)
        ent = {
            "local_id": oid,
            "entity_key": okey,
            "name": org.primary_org,
            "entity_type": org_entity_type,
            "sub_type": org.org_type,
            "evidence": org.name,
        }
        org_by_idx[org.org_index] = ent
        entities.append(ent)

    author_entries: List[Tuple[Dict[str, Any], FrontmatterAuthor]] = []
    for idx, author in enumerate(fm.authors, start=1):
        aid = f"FM_A{idx}"
        primary_org_name = None
        for oi in author.org_indices:
            if oi in org_by_idx:
                primary_org_name = org_by_idx[oi]["name"]
                break
        disamb_key = person_disambiguation_key(author.name, primary_org_name, scope_suffix=doc_id)
        akey = scope_entity_key(
            kb_id,
            normalize_surface_for_disamb(author.name),
            person_entity_type,
            disambiguation_key=disamb_key,
        )
        ent = {
            "local_id": aid,
            "entity_key": akey,
            "name": author.name,
            "entity_type": person_entity_type,
            "sub_type": author.role,
            "disambiguation_key": disamb_key,
            "primary_org": primary_org_name,
            "evidence": author.name,
        }
        author_entries.append((ent, author))
        entities.append(ent)

    relations: List[Dict[str, Any]] = []
    year_cond = f"pub_year={fm.pub_year}" if fm.pub_year else None
    for ent, author in author_entries:
        relations.append(
            {
                "subject_id": ent["local_id"],
                "subject_key": ent["entity_key"],
                "predicate": authored_predicate,
                "object_id": "FM_W0",
                "object_key": w_key,
                "evidence": f"{author.name} {authored_predicate} {fm.title}"[:200],
                "condition": f"author_order={author.author_order}; corresponding={author.is_corresponding}",
            }
        )
        for oi in author.org_indices:
            org_ent = org_by_idx.get(oi)
            if org_ent:
                relations.append(
                    {
                        "subject_id": ent["local_id"],
                        "subject_key": ent["entity_key"],
                        "predicate": affiliated_predicate,
                        "object_id": org_ent["local_id"],
                        "object_key": org_ent["entity_key"],
                        "evidence": author.name,
                        "condition": year_cond,
                    }
                )

    for i in range(len(author_entries)):
        for j in range(i + 1, len(author_entries)):
            a1, _ = author_entries[i]
            a2, _ = author_entries[j]
            relations.append(
                {
                    "subject_id": a1["local_id"],
                    "subject_key": a1["entity_key"],
                    "predicate": coauthored_predicate,
                    "object_id": a2["local_id"],
                    "object_key": a2["entity_key"],
                    "evidence": fm.title,
                    "condition": year_cond,
                }
            )

    org_list = list(org_by_idx.values())
    for i in range(len(org_list)):
        for j in range(i + 1, len(org_list)):
            relations.append(
                {
                    "subject_id": org_list[i]["local_id"],
                    "subject_key": org_list[i]["entity_key"],
                    "predicate": coauthored_predicate,
                    "object_id": org_list[j]["local_id"],
                    "object_key": org_list[j]["entity_key"],
                    "evidence": fm.title,
                    "condition": year_cond,
                }
            )

    return {
        "doc_id": doc_id,
        "work_id": work_id,
        "entities": entities,
        "relations": relations,
    }
