"""Read-only MinerU 4.2.1 pre-parsed bundle importer (zero duplicate OCR, SHA-256 verified)."""
from __future__ import annotations

from dataclasses import dataclass, field
import hashlib
import json
import os
from pathlib import Path
import re
from typing import Any, Dict, List, Mapping, Optional, Sequence, Tuple

from services.knowledge_discovery.chunking.structured_chunker import (
    ChunkingProfile,
    StructuredChunk,
    StructuredChunker,
)


_CAPTION_TEXT_RE = re.compile(r"^(图\s*\d+|插[图圖][一二三四五六七八九十\d]+|[\u4e00-\u9fff]{1,12}[：:]|Figure\s+\d+|Fig\.\s*\d+)", re.IGNORECASE)


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with Path(path).open("rb") as fh:
        for block in iter(lambda: fh.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


@dataclass
class FigureCandidate:
    figure_id: str
    doc_id: str
    work_id: str
    page_idx: int
    pdf_page_number: int
    block_index: int
    image_source: str
    bbox: List[Any]
    captions: List[str] = field(default_factory=list)
    adjacent_texts: List[str] = field(default_factory=list)


@dataclass
class BundleImportResult:
    doc_meta: Dict[str, Any]
    chunks: List[StructuredChunk]
    figures: List[FigureCandidate]
    diagnostics: Dict[str, Any]


def resolve_allowed_roots(explicit_roots: Optional[Sequence[str | Path]] = None) -> List[Path]:
    raw_items: List[str | Path] = []
    if explicit_roots:
        raw_items.extend(explicit_roots)
    else:
        env_raw = str(os.getenv("MINERU_ALLOWED_ROOTS") or "").strip()
        if env_raw:
            raw_items.extend([seg.strip() for seg in env_raw.split(",") if seg.strip()])
    return [Path(p).resolve() for p in raw_items if str(p).strip()]


def validate_allowed_bundle_path(bundle_dir: str | Path, allowed_roots: Optional[Sequence[str | Path]] = None) -> Path:
    """Resolve bundle directory strictly within allowed_roots (when configured) and forbid '..' escapes."""
    raw_str = str(bundle_dir or "").strip()
    if not raw_str:
        raise ValueError("bundle_dir is required")
    if ".." in Path(raw_str).parts:
        raise PermissionError(f"bundle_dir contains forbidden '..' segment: {raw_str}")
    resolved = Path(raw_str).resolve()
    roots = resolve_allowed_roots(allowed_roots)
    if roots:
        if not any(resolved == root or root in resolved.parents for root in roots):
            raise PermissionError(f"bundle_dir {resolved} is outside MINERU_ALLOWED_ROOTS")
    if not resolved.exists() or not resolved.is_dir():
        raise FileNotFoundError(f"MinerU bundle directory not found: {resolved}")
    return resolved


def verify_bundle_integrity(bundle_dir: Path) -> Tuple[Dict[str, Any], Dict[str, Any], str, str]:
    """Read completed.json + structured_content.json read-only and enforce SHA-256 integrity."""
    comp_path = bundle_dir / "completed.json"
    sc_path = bundle_dir / "structured_content.json"
    if not comp_path.exists() or not sc_path.exists():
        raise FileNotFoundError(f"Missing completed.json or structured_content.json in {bundle_dir}")

    completed = json.loads(comp_path.read_text(encoding="utf-8"))
    expected_sc_sha = str((completed.get("assets") or {}).get("structured_content.json") or "").strip().lower()
    actual_sc_sha = sha256_file(sc_path).lower()
    if expected_sc_sha and actual_sc_sha != expected_sc_sha:
        raise ValueError(
            f"structured_content.json sha256 mismatch for {bundle_dir.name}: "
            f"expected={expected_sc_sha} actual={actual_sc_sha}"
        )

    raw_sha = str(((completed.get("identity") or {}).get("fingerprint") or {}).get("sha256") or "").strip().lower()
    sc = json.loads(sc_path.read_text(encoding="utf-8"))
    return completed, sc, raw_sha, actual_sc_sha


def _extract_figures_from_pages(
    pages: Sequence[Mapping[str, Any]],
    *,
    doc_id: str,
    work_id: str,
    raw_sha256: str,
    page_range_filter: Optional[set[int]] = None,
) -> List[FigureCandidate]:
    figures: List[FigureCandidate] = []
    for page in pages:
        p_idx = int(page.get("page_idx", 0))
        if page_range_filter is not None and p_idx not in page_range_filter:
            continue
        pdf_page = int(page.get("pdf_page_number") or (p_idx + 1))
        blocks = list(page.get("blocks") or [])
        page_texts = [
            str(b.get("content") or b.get("text") or "").strip()
            for b in blocks
            if str(b.get("type") or "").strip().lower() in {"text", "doc_title", "paragraph_title", "aside_text"}
            and str(b.get("content") or b.get("text") or "").strip()
        ]
        for b_idx, blk in enumerate(blocks):
            bt = str(blk.get("type") or "").strip().lower()
            if bt not in {"image", "chart"}:
                continue
            img_src = str(blk.get("image_source") or blk.get("image_path") or "").strip()
            if not img_src:
                continue
            captions = [str(c).strip() for c in (blk.get("captions") or []) if str(c).strip()]
            if not captions and page_texts:
                for pt in page_texts:
                    if _CAPTION_TEXT_RE.match(pt):
                        captions.append(pt)
            fid_mat = f"{raw_sha256 or doc_id}|{p_idx}|{b_idx}|{img_src}"
            fid = hashlib.sha256(fid_mat.encode("utf-8")).hexdigest()[:32]
            figures.append(
                FigureCandidate(
                    figure_id=fid,
                    doc_id=doc_id,
                    work_id=work_id,
                    page_idx=p_idx,
                    pdf_page_number=pdf_page,
                    block_index=b_idx,
                    image_source=img_src,
                    bbox=list(blk.get("bbox") or []),
                    captions=captions[:4],
                    adjacent_texts=page_texts[:6],
                )
            )
    return figures


def ingest_mineru_bundle(
    bundle_dir: str | Path,
    *,
    kb_id: str,
    tenant_id: str = "default",
    project_id: str = "default",
    work_id: str = "",
    title: str = "",
    doc_type: str = "document",
    era_label: str = "",
    pub_year: Optional[int] = None,
    topic_tags: Optional[Sequence[str]] = None,
    outbound_api_allowed: bool = True,
    chunking_profile: Any = None,
    page_range_filter: Optional[set[int]] = None,
    max_chunks: Optional[int] = None,
    allowed_roots: Optional[Sequence[str | Path]] = None,
) -> BundleImportResult:
    """Read-only ingest a MinerU 4.2.1 bundle with SHA-256 integrity & block-level provenance."""
    resolved_dir = validate_allowed_bundle_path(bundle_dir, allowed_roots=allowed_roots)
    completed, sc, raw_sha256, structured_sha256 = verify_bundle_integrity(resolved_dir)
    identity = completed.get("identity") or {}
    pages = list(sc.get("pages") or [])

    doc_seed = raw_sha256 or hashlib.sha256(resolved_dir.name.encode("utf-8")).hexdigest()
    doc_id = f"doc_{kb_id}_{doc_seed[:20]}"
    eff_work_id = str(work_id or f"work_{doc_seed[:16]}").strip()
    eff_title = str(title or resolved_dir.name).strip()
    sc_path = resolved_dir / "structured_content.json"

    prof = ChunkingProfile.from_profile(chunking_profile)
    chunker = StructuredChunker(profile=prof)
    chunks, diag = chunker.chunk_blocks(
        pages,
        doc_id=doc_id,
        raw_sha256=raw_sha256,
        page_range_filter=page_range_filter,
        max_chunks=max_chunks,
        profile=prof,
    )
    figures = _extract_figures_from_pages(
        pages,
        doc_id=doc_id,
        work_id=eff_work_id,
        raw_sha256=raw_sha256,
        page_range_filter=page_range_filter,
    )

    doc_meta: Dict[str, Any] = {
        "doc_id": doc_id,
        "kb_id": kb_id,
        "tenant_id": tenant_id,
        "project_id": project_id,
        "work_id": eff_work_id,
        "name": eff_title,
        "relative_path": f"mineru/{resolved_dir.name}",
        "source_type": "mineru_bundle",
        "source_uri": str(resolved_dir),
        "mime_type": "application/json",
        "size": sc_path.stat().st_size,
        "sha256": raw_sha256 or structured_sha256,
        "raw_sha256": raw_sha256 or structured_sha256,
        "structured_sha256": structured_sha256,
        "mineru_version": str(identity.get("mineru") or "4.2.1"),
        "doc_type": doc_type,
        "era_label": era_label or None,
        "pub_year": pub_year,
        "topic_tags": [str(t).strip() for t in (topic_tags or []) if str(t).strip()],
        "frontmatter_json": sc.get("metadata") or {},
        "outbound_api_allowed": bool(outbound_api_allowed),
        "page_count": len(pages),
    }
    diag["bundle_dir"] = resolved_dir.name
    diag["chunk_count"] = len(chunks)
    diag["figure_count"] = len(figures)
    return BundleImportResult(doc_meta=doc_meta, chunks=chunks, figures=figures, diagnostics=diag)


def persist_bundle_import_to_pg(
    result: BundleImportResult,
    *,
    db_session: Any = None,
) -> Dict[str, Any]:
    """Idempotently persist MinerU bundle document + chunk_revisions with provenance into PG/SQLite."""
    from sqlalchemy import text as sql_text
    from services.chunk_revision_lifecycle import write_revisions_on_connection

    dm = result.doc_meta
    own_db = db_session is None
    if db_session is None:
        from services.runtime_db import get_runtime_db

        db_session = next(get_runtime_db())

    try:
        existing = db_session.execute(
            sql_text(
                "SELECT doc_id, structured_sha256 FROM knowledge_base_documents "
                "WHERE kb_id = :kb_id AND raw_sha256 = :raw_sha AND structured_sha256 = :sc_sha AND deleted_at IS NULL LIMIT 1"
            ),
            {"kb_id": dm["kb_id"], "raw_sha": dm["raw_sha256"], "sc_sha": dm["structured_sha256"]},
        ).mappings().first()
        if existing:
            return {"skipped": True, "reason": "already_imported", "doc_id": existing["doc_id"], "chunks_written": 0}

        existing_by_id = db_session.execute(
            sql_text("SELECT doc_id FROM knowledge_base_documents WHERE doc_id = :doc_id LIMIT 1"),
            {"doc_id": dm["doc_id"]},
        ).fetchone()
        if not existing_by_id:
            db_session.execute(
                sql_text(
                    """
                    INSERT INTO knowledge_base_documents (
                        doc_id, kb_id, tenant_id, project_id, name, relative_path,
                        source_type, source_uri, mime_type, size, sha256, version, status,
                        parser_provider, parser_version, graph_status, vector_status,
                        work_id, doc_type, era_label, pub_year, topic_tags,
                        raw_sha256, structured_sha256, frontmatter_json, outbound_api_allowed
                    ) VALUES (
                        :doc_id, :kb_id, :tenant_id, :project_id, :name, :relative_path,
                        'upload', :source_uri, :mime_type, :size, :sha256, 1, 'uploaded',
                        'mineru', :mineru_version, 'pending', 'pending',
                        :work_id, :doc_type, :era_label, :pub_year, :topic_tags,
                        :raw_sha256, :structured_sha256, :frontmatter_json, :outbound_api_allowed
                    )
                    """
                ),
                {
                    **dm,
                    "topic_tags": json.dumps(dm.get("topic_tags") or [], ensure_ascii=False),
                    "frontmatter_json": json.dumps(dm.get("frontmatter_json") or {}, ensure_ascii=False),
                },
            )

        rev_chunks = [
            {
                "chunk_id": ch.chunk_id or f"{dm['doc_id']}-{i:04d}",
                "doc_id": dm["doc_id"],
                "text": ch.text,
            }
            for i, ch in enumerate(result.chunks)
        ]
        conn = db_session.connection()
        rev_res = write_revisions_on_connection(
            conn,
            kb_id=dm["kb_id"],
            tenant_id=dm["tenant_id"],
            project_id=dm["project_id"],
            doc_id=dm["doc_id"],
            chunks=rev_chunks,
            source_version=dm["structured_sha256"][:16],
            parser_version=f"mineru-{dm['mineru_version']}",
            revision_source="system_initial",
            reason="mineru_bundle_import",
        )
        for ch, rch in zip(result.chunks, rev_chunks):
            db_session.execute(
                sql_text(
                    """
                    UPDATE chunk_revisions
                    SET section_path = :section_path,
                        section_confidence = :section_confidence,
                        page_idx = :page_idx,
                        pdf_page_number = :pdf_page_number,
                        printed_page_label = :printed_page_label,
                        block_indices = :block_indices,
                        bbox_json = :bbox_json,
                        text_layer = :text_layer,
                        image_sources = :image_sources
                    WHERE kb_id = :kb_id AND chunk_id = :chunk_id AND revision_status = 'current'
                    """
                ),
                {
                    "kb_id": dm["kb_id"],
                    "chunk_id": rch["chunk_id"],
                    "section_path": ch.section_path,
                    "section_confidence": ch.section_confidence,
                    "page_idx": ch.page_idx,
                    "pdf_page_number": ch.pdf_page_number,
                    "printed_page_label": ch.printed_page_label,
                    "block_indices": json.dumps(ch.block_indices or []),
                    "bbox_json": json.dumps(ch.bbox_json or []),
                    "text_layer": ch.text_layer,
                    "image_sources": json.dumps(ch.image_sources or [], ensure_ascii=False),
                },
            )
        db_session.commit()
        return {
            "skipped": False,
            "doc_id": dm["doc_id"],
            "chunks_written": len(rev_chunks),
            "revisions": rev_res.get("revisions") or {},
            "figures_found": len(result.figures),
        }
    except Exception:
        db_session.rollback()
        raise
    finally:
        if own_db:
            db_session.close()
