"""Generic structure-aware and block-provenance chunker driven by KB chunking_profile_json."""
from __future__ import annotations

from dataclasses import asdict, dataclass, field
import hashlib
import json
import re
from typing import Any, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple

from services.document_parser import ParsedDocument
from services.knowledge_discovery.chunking.table_extractor import parse_html_table


_DEFAULT_SKIP_BLOCK_TYPES = frozenset({"header", "footer", "page_number", "index", "ref_text"})
_DEFAULT_STOP_HEADINGS = (
    "参考文献",
    "references",
    "bibliography",
    "参考文献references",
    "references参考文献",
    "参考文献/references",
)
_DEFAULT_PLACEHOLDER_PATTERNS = ("[Unreadable]", "[No text detected]")
_SENTENCE_BREAK_RE = re.compile(r"(?<=[。！？；\n])")
_SENTENCE_END_ONLY_RE = re.compile(r"[。！？；]")
_SECTION_NUM_RE = re.compile(
    r"^(卷[一二三四五六七八九十百上下中末]+|第[一二三四五六七八九十百\d]+[卷篇章回节门目]|"
    r"[一二三四五六七八九十]+、|\d+(?:\.\d+){0,3}\s*\S)"
)


@dataclass
class ChunkingProfile:
    """Generic configurable KB chunking policy (configured via knowledge_bases.chunking_profile_json)."""

    target_min_chars: int = 150
    target_max_chars: int = 400
    dense_text_max_chars: int = 220
    dense_punctuation_ratio_chars: int = 120
    default_text_layer: str = "body"
    layer_markers: Dict[str, str] = field(default_factory=dict)
    skip_block_types: Tuple[str, ...] = tuple(sorted(_DEFAULT_SKIP_BLOCK_TYPES))
    stop_section_headings: Tuple[str, ...] = _DEFAULT_STOP_HEADINGS
    filter_garbled: bool = True
    clean_tables: bool = True
    section_patterns: List[str] = field(default_factory=list)

    @classmethod
    def from_profile(cls, raw: Any) -> "ChunkingProfile":
        if isinstance(raw, cls):
            return raw
        if isinstance(raw, str):
            txt = raw.strip()
            if not txt or txt == "{}":
                return cls()
            try:
                obj = json.loads(txt)
            except Exception:
                return cls()
        elif isinstance(raw, Mapping):
            obj = dict(raw)
        else:
            return cls()

        skip_types = tuple(
            str(x).strip().lower() for x in (obj.get("skip_block_types") or _DEFAULT_SKIP_BLOCK_TYPES) if str(x).strip()
        )
        stop_heads = tuple(
            str(x).strip().lower() for x in (obj.get("stop_section_headings") or _DEFAULT_STOP_HEADINGS) if str(x).strip()
        )
        markers_raw = obj.get("layer_markers") or {}
        markers = {str(k).strip(): str(v).strip() for k, v in markers_raw.items() if str(k).strip() and str(v).strip()}
        return cls(
            target_min_chars=max(20, int(obj.get("target_min_chars") or 150)),
            target_max_chars=max(80, int(obj.get("target_max_chars") or 400)),
            dense_text_max_chars=max(80, int(obj.get("dense_text_max_chars") or 220)),
            dense_punctuation_ratio_chars=max(40, int(obj.get("dense_punctuation_ratio_chars") or 120)),
            default_text_layer=str(obj.get("default_text_layer") or "body").strip() or "body",
            layer_markers=markers,
            skip_block_types=skip_types or tuple(sorted(_DEFAULT_SKIP_BLOCK_TYPES)),
            stop_section_headings=stop_heads,
            filter_garbled=bool(obj.get("filter_garbled", True)),
            clean_tables=bool(obj.get("clean_tables", True)),
            section_patterns=[str(p) for p in (obj.get("section_patterns") or []) if str(p).strip()],
        )


@dataclass
class StructuredChunk:
    text: str
    block_type: str = "paragraph"
    heading_path: List[str] = field(default_factory=list)
    caption: str = ""
    neighbor_before: str = ""
    neighbor_after: str = ""
    table_columns: List[str] = field(default_factory=list)
    table_rows: List[Dict[str, str]] = field(default_factory=list)
    page_start: Optional[int] = None
    page_end: Optional[int] = None
    source_location: str = ""
    # WP2 block-level provenance fields (with backward-compatible defaults)
    chunk_id: str = ""
    section_path: Optional[str] = None
    section_confidence: str = "missing"
    page_idx: Optional[int] = None
    pdf_page_number: Optional[int] = None
    printed_page_label: Optional[str] = None
    block_indices: List[int] = field(default_factory=list)
    bbox_json: List[Any] = field(default_factory=list)
    text_layer: Optional[str] = None
    image_sources: List[str] = field(default_factory=list)

    def to_dict(self) -> Dict[str, Any]:
        return asdict(self)


def _is_cjk_or_common(ch: str) -> bool:
    cp = ord(ch)
    if ch in "\n\r\t ":
        return True
    if 0x20 <= cp <= 0x7E:
        return True
    if 0x4E00 <= cp <= 0x9FFF or 0x3400 <= cp <= 0x4DBF or 0xF900 <= cp <= 0xFAFF:
        return True
    if 0x20000 <= cp <= 0x2EBFF:
        return True
    if 0x3000 <= cp <= 0x303F or 0xFF00 <= cp <= 0xFFEF or 0x2000 <= cp <= 0x206F:
        return True
    return 0x2460 <= cp <= 0x24FF


def _is_suspicious_garble_char(ch: str) -> bool:
    cp = ord(ch)
    if cp == 0xFFFD:
        return True
    suspicious_ranges = (
        (0x0400, 0x074F),
        (0x0900, 0x10FF),
        (0x1200, 0x167F),
        (0x1E00, 0x1EFF),
        (0xE000, 0xF8FF),
    )
    return any(lo <= cp <= hi for lo, hi in suspicious_ranges)


def is_garbled_text(text: str) -> Tuple[bool, Optional[str]]:
    """Detect CID font corruption, placeholder failures, or unreadable OCR blocks."""
    stripped = str(text or "").strip()
    if not stripped:
        return True, "empty"
    for ph in _DEFAULT_PLACEHOLDER_PATTERNS:
        if ph in stripped:
            return True, f"placeholder:{ph}"
    non_ws = [c for c in stripped if not c.isspace()]
    if not non_ws:
        return True, "whitespace_only"
    suspicious = sum(1 for c in non_ws if _is_suspicious_garble_char(c))
    if suspicious >= 2:
        return True, f"suspicious_scripts:{suspicious}"
    common = sum(1 for c in non_ws if _is_cjk_or_common(c))
    common_ratio = common / len(non_ws)
    if len(non_ws) >= 8 and common_ratio < 0.65:
        return True, f"low_common_ratio:{common_ratio:.2f}"
    return False, None


def _is_stop_heading(text: str, stop_headings: Sequence[str]) -> bool:
    norm = re.sub(r"\s+", "", text).casefold()
    norm = re.sub(r"^[\[【(（]?\d+(?:[.、．:]\d+)*[.、．:：)）\]]*", "", norm)
    norm = norm.strip("[]【】()（）:：.．、")
    return norm in set(stop_headings)


def _clean_table_text(raw: str) -> str:
    if "<table" in raw.lower():
        raw_clean = re.sub(r"<[^>]+>", " ", raw)
        return re.sub(r"[ \t]+", " ", raw_clean).strip()
    lines: List[str] = []
    for raw_line in raw.splitlines():
        line = raw_line.strip()
        if not line or re.fullmatch(r"[\|\-\s:]+", line):
            continue
        cells = [c.strip() for c in line.strip("|").split("|") if c.strip()]
        if cells:
            lines.append(" ".join(cells))
    return "\n".join(lines).strip()


def _split_block_text(text: str, profile: ChunkingProfile) -> List[str]:
    effective_max = profile.target_max_chars
    if (
        len(text) > profile.dense_text_max_chars
        and len(_SENTENCE_END_ONLY_RE.findall(text)) < max(1, len(text) // profile.dense_punctuation_ratio_chars)
    ):
        effective_max = min(effective_max, profile.dense_text_max_chars)
    if len(text) <= effective_max:
        return [text]

    sentences = [s for s in _SENTENCE_BREAK_RE.split(text) if s]
    parts: List[str] = []
    buf = ""
    for sent in sentences:
        if buf and len(buf) + len(sent) > effective_max:
            parts.append(buf.strip())
            buf = sent
        elif len(sent) > effective_max:
            if buf:
                parts.append(buf.strip())
                buf = ""
            for start in range(0, len(sent), effective_max):
                parts.append(sent[start : start + effective_max].strip())
        else:
            buf += sent
    if buf.strip():
        parts.append(buf.strip())
    return [p for p in parts if p]


def _resolve_layer(
    current_layer: str,
    block_type: str,
    text: str,
    profile: ChunkingProfile,
) -> str:
    s = text.strip()
    for prefix, layer_name in profile.layer_markers.items():
        if s.startswith(prefix):
            return layer_name
    if block_type in ("aside_text", "page_footnote"):
        return "aside_note"
    if block_type in ("doc_title", "paragraph_title") and not s.startswith("【") and len(s) <= 40:
        return profile.default_text_layer
    return current_layer


def _is_likely_section_title(text: str, custom_patterns: Sequence[re.Pattern[str]]) -> bool:
    s = text.strip()
    if len(s) > 48 or len(s) < 2:
        return False
    if _SECTION_NUM_RE.match(s):
        return True
    return any(p.match(s) for p in custom_patterns)


class StructuredChunker:
    """Split parsed text or native structured pages by document structure and KB ChunkingProfile."""

    def __init__(self, max_chars: int = 1600, min_chars: int = 30, *, profile: Optional[ChunkingProfile] = None) -> None:
        self.profile = profile or ChunkingProfile(target_min_chars=min_chars, target_max_chars=max_chars)
        self.max_chars = self.profile.target_max_chars if profile is not None else max_chars
        self.min_chars = self.profile.target_min_chars if profile is not None else min_chars

    @classmethod
    def from_profile(cls, raw_profile: Any) -> "StructuredChunker":
        prof = ChunkingProfile.from_profile(raw_profile)
        return cls(max_chars=prof.target_max_chars, min_chars=prof.target_min_chars, profile=prof)

    def chunk_blocks(
        self,
        pages: Sequence[Mapping[str, Any]],
        *,
        doc_id: str = "",
        raw_sha256: str = "",
        page_range_filter: Optional[set[int]] = None,
        max_chunks: Optional[int] = None,
        profile: Optional[ChunkingProfile] = None,
    ) -> Tuple[List[StructuredChunk], Dict[str, Any]]:
        """Chunk native page/block trees keeping section_path, page_idx, block_indices, bbox_json & image_sources."""
        prof = profile or self.profile
        custom_sec_patterns = [re.compile(p) for p in prof.section_patterns]
        skip_types = set(prof.skip_block_types)

        chunks: List[StructuredChunk] = []
        diagnostics: Dict[str, Any] = {
            "total_pages": len(pages),
            "selected_pages": 0,
            "skipped_blocks": {"layout_noise": 0, "garbled": 0, "references_cutoff": 0},
        }
        current_doc_title: Optional[str] = None
        current_para_title: Optional[str] = None
        current_layer = prof.default_text_layer
        prev_context = ""
        in_stop_section = False

        for page in pages:
            if in_stop_section:
                break
            page_idx = int(page.get("page_idx", 0))
            pdf_page_num = page.get("pdf_page_number")
            pdf_page_number = int(pdf_page_num) if pdf_page_num is not None else page_idx + 1
            printed_label = str(page.get("printed_page_label") or "").strip() or None
            blocks = list(page.get("blocks") or [])

            if page_range_filter is not None and page_idx not in page_range_filter:
                for blk in blocks:
                    bt = str(blk.get("type") or "").strip().lower()
                    raw_txt = str(blk.get("content") or blk.get("text") or "").strip()
                    if not raw_txt:
                        continue
                    if bt in ("doc_title", "paragraph_title", "text") and _is_stop_heading(raw_txt, prof.stop_section_headings):
                        in_stop_section = True
                        break
                    if prof.filter_garbled and is_garbled_text(raw_txt)[0]:
                        continue
                    if bt == "doc_title":
                        current_doc_title = raw_txt
                        current_para_title = None
                    elif bt == "paragraph_title" and not raw_txt.startswith("【"):
                        current_para_title = raw_txt
                    current_layer = _resolve_layer(current_layer, bt, raw_txt, prof)
                continue

            diagnostics["selected_pages"] += 1
            page_image_sources: List[str] = []
            for blk in blocks:
                if str(blk.get("type") or "").strip().lower() in {"image", "chart"}:
                    img_src = str(blk.get("image_source") or blk.get("image_path") or "").strip()
                    if img_src and img_src not in page_image_sources:
                        page_image_sources.append(img_src)

            pending: List[Dict[str, Any]] = []

            def flush_pending() -> None:
                nonlocal prev_context
                if not pending:
                    return
                if max_chunks is not None and len(chunks) >= max_chunks:
                    pending.clear()
                    return
                merged = "\n".join(item["text"] for item in pending).strip()
                if not merged:
                    pending.clear()
                    return
                split_parts = _split_block_text(merged, prof)
                b_indices = [int(item["idx"]) for item in pending]
                bboxes = [item["bbox"] for item in pending if item.get("bbox")]
                sec_path = pending[-1]["section_path"]
                sec_conf = pending[-1]["section_confidence"]
                t_layer = pending[0]["text_layer"]
                h_path = [p.strip() for p in sec_path.split(" / ")] if sec_path else []

                for part in split_parts:
                    if max_chunks is not None and len(chunks) >= max_chunks:
                        break
                    b_range = f"{b_indices[0]}-{b_indices[-1]}" if b_indices else "none"
                    cid_mat = f"{raw_sha256 or doc_id}|{page_idx}|{b_range}|v2|{part}"
                    cid = hashlib.sha256(cid_mat.encode("utf-8")).hexdigest()[:32]
                    chunks.append(
                        StructuredChunk(
                            text=part,
                            block_type="section" if sec_path else "paragraph",
                            heading_path=h_path,
                            neighbor_before=prev_context,
                            page_start=page_idx,
                            page_end=page_idx,
                            source_location=f"{doc_id}#p{page_idx}",
                            chunk_id=cid,
                            section_path=sec_path,
                            section_confidence=sec_conf,
                            page_idx=page_idx,
                            pdf_page_number=pdf_page_number,
                            printed_page_label=printed_label,
                            block_indices=list(b_indices),
                            bbox_json=list(bboxes),
                            text_layer=t_layer,
                            image_sources=list(page_image_sources),
                        )
                    )
                    prev_context = self._context_preview(part)
                pending.clear()

            for blk_idx, blk in enumerate(blocks):
                bt = str(blk.get("type") or "").strip().lower()
                if bt in skip_types or bt in {"image", "chart"}:
                    if bt in skip_types:
                        diagnostics["skipped_blocks"]["layout_noise"] += 1
                    continue

                raw_txt = str(blk.get("content") or blk.get("text") or "").strip()
                if not raw_txt:
                    continue
                if bt in ("doc_title", "paragraph_title", "text") and _is_stop_heading(raw_txt, prof.stop_section_headings):
                    diagnostics["skipped_blocks"]["references_cutoff"] += 1
                    flush_pending()
                    in_stop_section = True
                    break

                if bt == "table" and prof.clean_tables:
                    raw_txt = _clean_table_text(raw_txt)
                    if not raw_txt:
                        continue

                if prof.filter_garbled and is_garbled_text(raw_txt)[0]:
                    diagnostics["skipped_blocks"]["garbled"] += 1
                    continue

                if bt == "doc_title":
                    flush_pending()
                    current_doc_title = raw_txt
                    current_para_title = None
                    current_layer = _resolve_layer(current_layer, bt, raw_txt, prof)
                    continue
                if bt == "paragraph_title":
                    current_layer = _resolve_layer(current_layer, bt, raw_txt, prof)
                    if any(raw_txt.startswith(m) for m in prof.layer_markers):
                        pass
                    elif _is_likely_section_title(raw_txt, custom_sec_patterns):
                        flush_pending()
                        current_para_title = raw_txt
                        continue
                else:
                    current_layer = _resolve_layer(current_layer, bt, raw_txt, prof)

                if current_doc_title and current_para_title:
                    sec_path = f"{current_doc_title} / {current_para_title}"
                    sec_conf = "explicit"
                elif current_doc_title or current_para_title:
                    sec_path = current_doc_title or current_para_title
                    sec_conf = "inferred"
                else:
                    sec_path = None
                    sec_conf = "missing"

                pending_len = sum(len(item["text"]) for item in pending)
                if pending and (pending_len + len(raw_txt) > prof.target_max_chars or pending[-1]["text_layer"] != current_layer):
                    flush_pending()

                pending.append(
                    {
                        "idx": int(blk.get("block_index", blk_idx)),
                        "text": raw_txt,
                        "bbox": blk.get("bbox"),
                        "section_path": sec_path,
                        "section_confidence": sec_conf,
                        "text_layer": current_layer,
                    }
                )
            flush_pending()

        self._attach_neighbor_after(chunks)
        return chunks, diagnostics

    def chunk(self, parsed: ParsedDocument, *, doc_id: str = "") -> List[StructuredChunk]:
        page_start, page_end = parsed.page_range()
        source_location = self._source_location(parsed, doc_id)
        text = self._normalize_text(parsed.text)
        if not text:
            return []

        lines = [line.strip() for line in text.splitlines()]
        chunks: List[StructuredChunk] = []
        heading_path: List[str] = []
        buffer: List[str] = []
        pending_caption = ""
        last_context = ""

        def flush_buffer() -> None:
            nonlocal buffer, last_context
            paragraph = "\n".join(line for line in buffer if line.strip()).strip()
            buffer = []
            if not paragraph:
                return
            for piece in self._split_long_text(paragraph):
                block_type = self._paragraph_type(piece, heading_path)
                sec_str = " / ".join(h for h in heading_path if h) if heading_path else None
                chunks.append(
                    StructuredChunk(
                        text=piece,
                        block_type=block_type,
                        heading_path=list(heading_path),
                        page_start=page_start,
                        page_end=page_end,
                        source_location=source_location,
                        section_path=sec_str,
                        section_confidence="explicit" if sec_str else "missing",
                        page_idx=page_start,
                        pdf_page_number=(page_start + 1) if page_start is not None else None,
                    )
                )
                last_context = self._context_preview(piece)

        index = 0
        while index < len(lines):
            line = lines[index]
            if not line:
                index += 1
                continue

            heading = self._parse_heading(line)
            if heading:
                flush_buffer()
                level, title = heading
                if level <= len(heading_path):
                    heading_path = heading_path[: level - 1]
                while len(heading_path) < level - 1:
                    heading_path.append("")
                heading_path.append(title)
                index += 1
                continue

            if self._is_table_caption(line):
                flush_buffer()
                pending_caption = line
                index += 1
                continue

            if "<table" in line.lower():
                flush_buffer()
                table_lines = [line]
                while "</table>" not in line.lower() and index + 1 < len(lines):
                    index += 1
                    line = lines[index]
                    table_lines.append(line)
                table_text = "\n".join(table_lines).strip()
                columns, rows = parse_html_table(table_text)
                text_with_caption = f"{pending_caption}\n\n{table_text}".strip() if pending_caption else table_text
                sec_str = " / ".join(h for h in heading_path if h) if heading_path else None
                chunks.append(
                    StructuredChunk(
                        text=text_with_caption,
                        block_type="table",
                        heading_path=list(heading_path),
                        caption=pending_caption,
                        neighbor_before=last_context,
                        table_columns=columns,
                        table_rows=rows,
                        page_start=page_start,
                        page_end=page_end,
                        source_location=source_location,
                        section_path=sec_str,
                        section_confidence="explicit" if sec_str else "missing",
                        page_idx=page_start,
                        pdf_page_number=(page_start + 1) if page_start is not None else None,
                    )
                )
                pending_caption = ""
                last_context = self._context_preview(text_with_caption)
                index += 1
                continue

            buffer.append(line)
            index += 1

        flush_buffer()
        self._attach_neighbor_after(chunks)
        return [chunk for chunk in chunks if len(chunk.text.strip()) >= self.min_chars or chunk.block_type == "table"]

    @staticmethod
    def _normalize_text(text: str) -> str:
        text = (text or "").replace("\xa0", " ").replace("\u3000", " ")
        text = re.sub(r"[ \t]+", " ", text)
        return text.strip()

    @staticmethod
    def _parse_heading(line: str) -> Optional[tuple[int, str]]:
        match = re.match(r"^(#{1,6})\s+(.+)$", line.strip())
        if not match:
            return None
        title = re.sub(r"\s+", " ", match.group(2)).strip()
        return (len(match.group(1)), title) if title else None

    @staticmethod
    def _is_table_caption(line: str) -> bool:
        return bool(re.match(r"^表\s*\d+[\s：:、.．-]*.+", line.strip()))

    @staticmethod
    def _paragraph_type(text: str, heading_path: List[str]) -> str:
        compact = re.sub(r"\s+", "", text)
        if "摘要" in compact[:20] or "[摘要" in compact[:20] or "[摘" in compact[:20]:
            return "abstract"
        if heading_path:
            return "section"
        return "paragraph"

    def _split_long_text(self, text: str) -> List[str]:
        if len(text) <= self.max_chars:
            return [text]
        sentences = re.split(r"(?<=[。！？!?；;])\s*", text)
        chunks: List[str] = []
        current = ""
        for sentence in sentences:
            if not sentence:
                continue
            if len(current) + len(sentence) + 1 <= self.max_chars:
                current = f"{current} {sentence}".strip()
                continue
            if current:
                chunks.append(current)
            if len(sentence) <= self.max_chars:
                current = sentence
            else:
                chunks.extend(sentence[i : i + self.max_chars] for i in range(0, len(sentence), self.max_chars))
                current = ""
        if current:
            chunks.append(current)
        return chunks

    @staticmethod
    def _source_location(parsed: ParsedDocument, doc_id: str) -> str:
        for block in parsed.blocks:
            if block.source_location:
                return block.source_location
        return doc_id

    @staticmethod
    def _context_preview(text: str, limit: int = 240) -> str:
        cleaned = re.sub(r"\s+", " ", text or "").strip()
        return cleaned[:limit]

    @staticmethod
    def _attach_neighbor_after(chunks: List[StructuredChunk]) -> None:
        for index, chunk in enumerate(chunks):
            if chunk.block_type != "table" or chunk.neighbor_after:
                continue
            for candidate in chunks[index + 1 :]:
                if candidate.block_type != "table" and candidate.text.strip():
                    chunk.neighbor_after = StructuredChunker._context_preview(candidate.text)
                    break
