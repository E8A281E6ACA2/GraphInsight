"""Document parser adapters for graph ingestion."""
from __future__ import annotations

import base64
import csv
import io
import json
import mimetypes
from dataclasses import dataclass, field
from html.parser import HTMLParser
from pathlib import Path
from typing import Any, Dict, Iterable, List, Optional

import httpx

from config import get_settings
from core import get_logger
from services.runtime_config import get_document_parser_runtime_config


logger = get_logger()
settings = get_settings()


@dataclass
class ParsedBlock:
    text: str
    block_type: str = "text"
    heading_path: List[str] = field(default_factory=list)
    page_start: Optional[int] = None
    page_end: Optional[int] = None
    source_location: str = ""


@dataclass
class ParsedDocument:
    text: str
    parser_provider: str
    parser_version: str = ""
    parse_mode: str = ""
    blocks: List[ParsedBlock] = field(default_factory=list)
    warnings: List[str] = field(default_factory=list)
    raw_payload: Any = None
    raw_output_path: str = ""

    def page_range(self) -> tuple[Optional[int], Optional[int]]:
        starts = [block.page_start for block in self.blocks if block.page_start is not None]
        ends = [block.page_end for block in self.blocks if block.page_end is not None]
        return (min(starts) if starts else None, max(ends) if ends else None)


class DocumentParserError(RuntimeError):
    """Raised when a parser cannot produce text for a document."""


class NativeDocumentParser:
    provider = "native"
    version = "builtin-pdfplumber-pypdf-docx"
    parse_mode = "builtin"

    def parse(self, path: Path) -> ParsedDocument:
        text, error = self._read_text(path)
        warnings = [error] if error else []
        blocks = [
            ParsedBlock(
                text=text,
                block_type="text",
                source_location=path.name,
            )
        ] if text.strip() else []
        return ParsedDocument(
            text=text,
            parser_provider=self.provider,
            parser_version=self.version,
            parse_mode=self.parse_mode,
            blocks=blocks,
            warnings=warnings,
        )

    def _read_text(self, path: Path) -> tuple[str, str | None]:
        ext = path.suffix.lower()
        if ext in {".txt", ".md", ".markdown", ".csv", ".log"}:
            return path.read_text(encoding="utf-8", errors="ignore"), None
        if ext == ".json":
            try:
                content = json.loads(path.read_text(encoding="utf-8", errors="ignore"))
                return json.dumps(content, ensure_ascii=False, indent=2), None
            except Exception:
                return path.read_text(encoding="utf-8", errors="ignore"), None
        if ext == ".docx":
            try:
                import docx  # type: ignore
            except Exception:
                logger.warning("缺少 python-docx，无法解析 docx", context={"file": str(path)})
                return "", "missing_python_docx"
            doc = docx.Document(str(path))
            return "\n".join([p.text for p in doc.paragraphs if p.text]), None
        if ext == ".pdf":
            try:
                import pdfplumber  # type: ignore

                with pdfplumber.open(str(path)) as pdf:
                    pages = [(page.extract_text() or "") for page in pdf.pages]
                return "\n".join(pages), None
            except Exception as exc:
                logger.warning(
                    "pdfplumber 解析失败，回退 pypdf",
                    context={"file": str(path), "error": str(exc)},
                )

            try:
                from pypdf import PdfReader  # type: ignore
            except Exception:
                logger.warning("缺少 pypdf，无法解析 pdf", context={"file": str(path)})
                return "", "missing_pypdf"
            try:
                reader = PdfReader(str(path))
                pages = []
                for page in reader.pages:
                    text = page.extract_text() or ""
                    pages.append(text)
                return "\n".join(pages), None
            except Exception as exc:  # noqa: BLE001
                logger.warning("PDF 解析失败，已跳过", context={"file": str(path), "error": str(exc)})
                return "", f"pdf_parse_error: {exc}"
        return "", "unsupported_file"


class MinerUDocumentParser:
    provider = "mineru"

    def __init__(self, config: Dict[str, Any]) -> None:
        self.config = config

    def parse(self, path: Path) -> ParsedDocument:
        adapter_cfg = (self.config.get("adapters") or {}).get(self.provider) or {}
        base_url = str(adapter_cfg.get("base_url") or self.config.get("base_url") or "").strip().rstrip("/")
        if not base_url:
            raise DocumentParserError("mineru_base_url_missing")
        endpoint_path = str(adapter_cfg.get("endpoint_path") or self.config.get("endpoint_path") or "/file_parse").strip() or "/file_parse"
        if not endpoint_path.startswith("/"):
            endpoint_path = f"/{endpoint_path}"
        url = f"{base_url}{endpoint_path}"
        parse_mode = str(adapter_cfg.get("parse_mode") or self.config.get("parse_mode") or "auto").strip() or "auto"
        timeout = float(adapter_cfg.get("timeout_seconds") or self.config.get("timeout_seconds") or 300)
        output_format = str(adapter_cfg.get("output_format") or self.config.get("output_format") or "markdown,json").strip()
        file_field = str(adapter_cfg.get("file_field") or self.config.get("file_field") or "files").strip() or "files"
        api_key = str(adapter_cfg.get("api_key") or self.config.get("api_key") or "").strip()
        mime_type = mimetypes.guess_type(path.name)[0] or "application/octet-stream"

        headers: Dict[str, str] = {}
        if api_key:
            headers["Authorization"] = api_key if api_key.lower().startswith(("bearer ", "token ")) else f"Bearer {api_key}"

        data = {
            "parse_method": parse_mode,
            "parse_mode": parse_mode,
            "output_format": output_format,
        }
        with path.open("rb") as file_obj:
            files = {file_field: (path.name, file_obj, mime_type)}
            with httpx.Client(timeout=timeout, trust_env=settings.http_client_trust_env) as client:
                response = client.post(url, data=data, files=files, headers=headers or None)
        if response.status_code >= 400:
            raise DocumentParserError(f"mineru_http_{response.status_code}: {response.text[:300]}")

        payload = self._decode_response(response)
        text = self._extract_text(payload)
        blocks = self._extract_blocks(payload)
        if not text and blocks:
            text = "\n\n".join(block.text for block in blocks if block.text.strip())
        if not text.strip():
            raise DocumentParserError("mineru_empty_text")

        version = self._first_text(payload, ["parser_version", "version", "mineru_version"]) or str(
            self.config.get("parser_version") or ""
        )
        warnings = self._extract_warnings(payload)
        return ParsedDocument(
            text=text,
            parser_provider=self.provider,
            parser_version=version,
            parse_mode=parse_mode,
            blocks=blocks or [ParsedBlock(text=text, source_location=path.name)],
            warnings=warnings,
            raw_payload=payload,
        )

    @staticmethod
    def _decode_response(response: httpx.Response) -> Any:
        content_type = response.headers.get("content-type", "")
        if "json" in content_type.lower():
            return response.json()
        try:
            return response.json()
        except Exception:
            return response.text

    @classmethod
    def _extract_text(cls, payload: Any) -> str:
        if isinstance(payload, str):
            return payload
        direct = cls._first_text(
            payload,
            [
                "markdown",
                "md",
                "md_content",
                "content",
                "text",
                "plain_text",
                "result_text",
            ],
        )
        if direct:
            return direct
        if isinstance(payload, dict):
            for key in ("results", "data", "result", "output", "document"):
                if key in payload:
                    nested = cls._extract_text(payload[key])
                    if nested:
                        return nested
            metadata_keys = {
                "task_id",
                "status",
                "backend",
                "file_names",
                "created_at",
                "started_at",
                "completed_at",
                "error",
                "status_url",
                "result_url",
                "version",
                "protocol_version",
                "queued_tasks",
                "processing_tasks",
                "completed_tasks",
                "failed_tasks",
            }
            for key, value in payload.items():
                if key in metadata_keys:
                    continue
                if isinstance(value, (dict, list)):
                    nested = cls._extract_text(value)
                    if nested:
                        return nested
        if isinstance(payload, list):
            texts = []
            for item in payload:
                nested = cls._extract_text(item)
                if nested:
                    texts.append(nested)
            return "\n\n".join(texts).strip()
        return ""

    @classmethod
    def _extract_blocks(cls, payload: Any) -> List[ParsedBlock]:
        candidates: List[Any] = []
        if isinstance(payload, dict):
            for key in ("blocks", "content_list", "pages", "paragraphs", "items"):
                value = payload.get(key)
                if isinstance(value, list):
                    candidates.extend(value)
            for key in ("data", "result", "output", "document"):
                if isinstance(payload.get(key), (dict, list)):
                    candidates.extend(cls._extract_blocks(payload[key]))
        elif isinstance(payload, list):
            candidates.extend(payload)

        blocks: List[ParsedBlock] = []
        for item in candidates:
            if isinstance(item, ParsedBlock):
                blocks.append(item)
                continue
            if isinstance(item, str):
                text = item.strip()
                if text:
                    blocks.append(ParsedBlock(text=text))
                continue
            if not isinstance(item, dict):
                continue
            text = cls._first_text(item, ["text", "content", "markdown", "md", "value"])
            if not text:
                continue
            page = cls._first_int(item, ["page", "page_no", "page_idx", "page_start"])
            page_end = cls._first_int(item, ["page_end", "end_page"]) or page
            block_type = cls._first_text(item, ["block_type", "type", "category"]) or "text"
            headings = item.get("heading_path") or item.get("headings") or []
            if isinstance(headings, str):
                heading_path = [part.strip() for part in headings.split("/") if part.strip()]
            elif isinstance(headings, list):
                heading_path = [str(part).strip() for part in headings if str(part).strip()]
            else:
                heading_path = []
            source_location = cls._first_text(item, ["source_location", "location", "bbox"]) or (
                f"Page {page}" if page is not None else ""
            )
            blocks.append(
                ParsedBlock(
                    text=text,
                    block_type=block_type,
                    heading_path=heading_path,
                    page_start=page,
                    page_end=page_end,
                    source_location=source_location,
                )
            )
        return blocks

    @classmethod
    def _extract_warnings(cls, payload: Any) -> List[str]:
        warnings = []
        if isinstance(payload, dict):
            value = payload.get("warnings") or payload.get("warning")
            if isinstance(value, list):
                warnings.extend(str(item) for item in value if str(item).strip())
            elif value:
                warnings.append(str(value))
            for key in ("data", "result", "output"):
                if key in payload:
                    warnings.extend(cls._extract_warnings(payload[key]))
        return warnings[:20]

    @classmethod
    def _first_text(cls, payload: Any, keys: Iterable[str]) -> str:
        if not isinstance(payload, dict):
            return ""
        for key in keys:
            value = payload.get(key)
            if isinstance(value, str) and value.strip():
                return value.strip()
            if isinstance(value, (int, float)):
                return str(value)
        return ""

    @staticmethod
    def _first_int(payload: Dict[str, Any], keys: Iterable[str]) -> Optional[int]:
        for key in keys:
            value = payload.get(key)
            if value is None:
                continue
            try:
                return int(value)
            except Exception:
                continue
        return None


ALLOWED_STORAGE_PROVIDERS = frozenset({"local", "minio", "s3", "oss"})
ALLOWED_PARSER_ADAPTERS = frozenset(
    {"native", "docreader", "mineru", "markitdown", "paddleocr_vl", "vlm_ocr", "asr", "simple"}
)
EXTENSION_DEFAULT_PARSERS: Dict[str, str] = {
    ".pdf": "mineru",
    ".docx": "docreader",
    ".pptx": "docreader",
    ".xlsx": "docreader",
    ".md": "markitdown",
    ".txt": "simple",
    ".html": "markitdown",
    ".htm": "markitdown",
    ".png": "vlm_ocr",
    ".jpg": "vlm_ocr",
    ".jpeg": "vlm_ocr",
    ".webp": "vlm_ocr",
    ".mp3": "asr",
    ".wav": "asr",
    ".m4a": "asr",
}


class StoragePolicyError(ValueError):
    """Raised when storage provider or relative prefix violates B09 allowlist rules."""


def validate_storage_provider_policy(provider: str, prefix: str = "") -> tuple[str, str]:
    """B09 storage provider allowlist & clean relative prefix check."""
    clean_provider = str(provider or "").strip().lower()
    if clean_provider not in ALLOWED_STORAGE_PROVIDERS:
        raise StoragePolicyError(f"unsupported storage provider: {clean_provider!r}")

    raw_prefix = str(prefix or "").strip()
    if not raw_prefix:
        return clean_provider, ""
    if any(ord(ch) < 32 for ch in raw_prefix):
        raise StoragePolicyError("control characters rejected in storage prefix")
    if raw_prefix.startswith(("/", "\\")) or ":" in raw_prefix:
        raise StoragePolicyError("absolute paths or drive prefixes are rejected")
    normalized_parts = []
    for seg in raw_prefix.replace("\\", "/").split("/"):
        if not seg or seg == ".":
            continue
        if seg == "..":
            raise StoragePolicyError("path traversal segment '..' rejected in storage prefix")
        normalized_parts.append(seg)
    return clean_provider, "/".join(normalized_parts)


def resolve_parser_for_path(
    path: Path,
    *,
    extension_overrides: Optional[Dict[str, str]] = None,
    default_provider: str = "native",
) -> str:
    """Resolve parser adapter from file extension with deterministic allowlist fallback."""
    ext = path.suffix.lower()
    if extension_overrides:
        override = str(extension_overrides.get(ext) or "").strip().lower()
        if override in ALLOWED_PARSER_ADAPTERS:
            return override
    mapped = EXTENSION_DEFAULT_PARSERS.get(ext)
    if mapped in ALLOWED_PARSER_ADAPTERS:
        return mapped
    fallback = str(default_provider or "native").strip().lower()
    return fallback if fallback in ALLOWED_PARSER_ADAPTERS else "native"


class RemoteAdapterDocumentParser:
    """Clean-room HTTP adapter for docreader/markitdown/vlm_ocr/asr microservices."""

    def __init__(self, adapter_name: str, config: Optional[Dict[str, Any]] = None) -> None:
        self.provider = adapter_name
        self.config = config or {}

    def parse(self, path: Path) -> ParsedDocument:
        adapter_cfg = (self.config.get("adapters") or {}).get(self.provider) or {}
        base_url = str(adapter_cfg.get("base_url") or self.config.get(f"{self.provider}_base_url") or "").strip().rstrip("/")
        if not base_url:
            raise DocumentParserError(f"{self.provider}_base_url_not_configured")
        endpoint_path = str(adapter_cfg.get("endpoint_path") or "/parse").strip() or "/parse"
        if not endpoint_path.startswith("/"):
            endpoint_path = f"/{endpoint_path}"
        timeout_seconds = max(1, min(int(adapter_cfg.get("timeout_seconds") or 10), 120))
        api_key = str(adapter_cfg.get("api_key") or "").strip()
        headers: Dict[str, str] = {}
        if api_key:
            headers["Authorization"] = api_key if api_key.lower().startswith(("bearer ", "token ")) else f"Bearer {api_key}"
        mime_type = mimetypes.guess_type(path.name)[0] or "application/octet-stream"
        with httpx.Client(timeout=timeout_seconds, follow_redirects=False) as client:
            with path.open("rb") as fh:
                response = client.post(
                    f"{base_url}{endpoint_path}",
                    files={"file": (path.name, fh, mime_type)},
                    headers=headers or None,
                )
        if response.status_code >= 400:
            raise DocumentParserError(f"{self.provider}_http_{response.status_code}")
        payload = response.json()
        text = str((payload or {}).get("text") or (payload or {}).get("markdown") or "").strip()
        if not text:
            raise DocumentParserError(f"{self.provider}_empty_text")
        return ParsedDocument(
            text=text,
            parser_provider=self.provider,
            parser_version=str((payload or {}).get("parser_version") or self.provider),
            blocks=[ParsedBlock(text=text, source_location=path.name)],
            raw_payload=payload,
        )


class SimpleDocumentParser(NativeDocumentParser):
    """Lightweight plain-text parser adapter tagged as `simple`."""

    def parse(self, path: Path) -> ParsedDocument:
        parsed = super().parse(path)
        parsed.parser_provider = "simple"
        return parsed


class _HTMLToMarkdownParser(HTMLParser):
    """Pure-stdlib HTML-to-Markdown extractor for lightweight MarkItDown builtin mode."""

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self._chunks: List[str] = []
        self._skip_depth = 0
        self._in_pre = False
        self._heading_level = 0
        self._in_tr = False
        self._row_cells: List[str] = []
        self._cell_buf: List[str] = []
        self._in_cell = False

    def handle_starttag(self, tag: str, attrs: list[tuple[str, Optional[str]]]) -> None:
        t = tag.lower()
        if t in {"script", "style", "noscript"}:
            self._skip_depth += 1
            return
        if self._skip_depth > 0:
            return
        if t in {"h1", "h2", "h3", "h4", "h5", "h6"}:
            self._heading_level = int(t[1])
            self._chunks.append(f"\n\n{'#' * self._heading_level} ")
        elif t in {"p", "div", "section", "article"}:
            self._chunks.append("\n\n")
        elif t == "br":
            self._chunks.append("\n")
        elif t == "li":
            self._chunks.append("\n- ")
        elif t == "pre":
            self._in_pre = True
            self._chunks.append("\n\n```\n")
        elif t == "code" and not self._in_pre:
            self._chunks.append("`")
        elif t == "tr":
            self._in_tr = True
            self._row_cells = []
        elif t in {"td", "th"} and self._in_tr:
            self._in_cell = True
            self._cell_buf = []

    def handle_endtag(self, tag: str) -> None:
        t = tag.lower()
        if t in {"script", "style", "noscript"}:
            self._skip_depth = max(0, self._skip_depth - 1)
            return
        if self._skip_depth > 0:
            return
        if t in {"h1", "h2", "h3", "h4", "h5", "h6"}:
            self._heading_level = 0
            self._chunks.append("\n\n")
        elif t == "pre":
            self._in_pre = False
            self._chunks.append("\n```\n\n")
        elif t == "code" and not self._in_pre:
            self._chunks.append("`")
        elif t in {"td", "th"} and self._in_cell:
            self._in_cell = False
            self._row_cells.append("".join(self._cell_buf).strip().replace("|", "\\|"))
            self._cell_buf = []
        elif t == "tr" and self._in_tr:
            self._in_tr = False
            if self._row_cells:
                self._chunks.append("\n| " + " | ".join(self._row_cells) + " |")

    def handle_data(self, data: str) -> None:
        if self._skip_depth > 0:
            return
        if self._in_cell:
            self._cell_buf.append(data)
            return
        if self._in_pre:
            self._chunks.append(data)
        else:
            collapsed = " ".join(data.split())
            if collapsed:
                if self._chunks and not self._chunks[-1].endswith((" ", "\n", "`", "# ")):
                    self._chunks.append(" ")
                self._chunks.append(collapsed)

    def markdown(self) -> str:
        raw = "".join(self._chunks)
        lines = [line.rstrip() for line in raw.splitlines()]
        cleaned: List[str] = []
        blank_run = 0
        for line in lines:
            if not line.strip():
                blank_run += 1
                if blank_run <= 1:
                    cleaned.append("")
            else:
                blank_run = 0
                cleaned.append(line)
        return "\n".join(cleaned).strip()


class MarkItDownDocumentParser:
    """Lightweight builtin MarkItDown adapter with optional `markitdown` package acceleration."""

    provider = "markitdown"
    parse_mode = "builtin"

    def __init__(self, config: Optional[Dict[str, Any]] = None) -> None:
        self.config = config or {}
        self._native = NativeDocumentParser()

    def parse(self, path: Path) -> ParsedDocument:
        try:
            from markitdown import MarkItDown  # type: ignore

            converter = MarkItDown()
            result = converter.convert(str(path))
            text = str(getattr(result, "text_content", "") or "").strip()
            if text:
                return ParsedDocument(
                    text=text,
                    parser_provider=self.provider,
                    parser_version="markitdown-pkg",
                    parse_mode=self.parse_mode,
                    blocks=[ParsedBlock(text=text, block_type="markdown", source_location=path.name)],
                )
        except ImportError:
            pass
        except Exception as exc:  # noqa: BLE001
            logger.warning("markitdown 包解析失败，回退内置轻量转换", context={"file": str(path), "error": str(exc)})

        text, warnings = self._convert_builtin(path)
        blocks = [ParsedBlock(text=text, block_type="markdown", source_location=path.name)] if text.strip() else []
        return ParsedDocument(
            text=text,
            parser_provider=self.provider,
            parser_version="markitdown-builtin-lite",
            parse_mode=self.parse_mode,
            blocks=blocks,
            warnings=warnings,
        )

    def _convert_builtin(self, path: Path) -> tuple[str, List[str]]:
        ext = path.suffix.lower()
        if ext in {".html", ".htm"}:
            raw_html = path.read_text(encoding="utf-8", errors="ignore")
            parser = _HTMLToMarkdownParser()
            parser.feed(raw_html)
            parser.close()
            return parser.markdown(), []
        if ext == ".csv":
            raw_csv = path.read_text(encoding="utf-8", errors="ignore")
            rows = list(csv.reader(io.StringIO(raw_csv)))
            if not rows:
                return "", []
            header = [cell.strip().replace("|", "\\|") for cell in rows[0]]
            md_lines = [
                "| " + " | ".join(header) + " |",
                "| " + " | ".join(["---"] * len(header)) + " |",
            ]
            for row in rows[1:]:
                padded = list(row) + [""] * max(0, len(header) - len(row))
                md_lines.append("| " + " | ".join(c.strip().replace("|", "\\|") for c in padded[: len(header)]) + " |")
            return "\n".join(md_lines), []
        if ext == ".json":
            raw_json = path.read_text(encoding="utf-8", errors="ignore")
            try:
                pretty = json.dumps(json.loads(raw_json), ensure_ascii=False, indent=2)
                return f"```json\n{pretty}\n```", []
            except Exception:
                return raw_json, []
        native_doc = self._native.parse(path)
        return native_doc.text, list(native_doc.warnings)


class PaddleOCRVLDocumentParser:
    """Adapter for PaddleOCR-VL Cloud API and local PaddleX serving endpoints."""

    provider = "paddleocr_vl"

    def __init__(self, config: Optional[Dict[str, Any]] = None) -> None:
        self.config = config or {}

    def parse(self, path: Path) -> ParsedDocument:
        adapter_cfg = (self.config.get("adapters") or {}).get(self.provider) or {}
        base_url = str(adapter_cfg.get("base_url") or self.config.get("paddleocr_vl_base_url") or "").strip().rstrip("/")
        if not base_url:
            raise DocumentParserError("paddleocr_vl_base_url_not_configured")
        endpoint_path = str(adapter_cfg.get("endpoint_path") or self.config.get("paddleocr_vl_endpoint_path") or "/layout-parsing").strip() or "/layout-parsing"
        if not endpoint_path.startswith("/"):
            endpoint_path = f"/{endpoint_path}"
        deployment_mode = str(adapter_cfg.get("deployment_mode") or self.config.get("deployment_mode") or "local_self_hosted").strip().lower()
        api_key = str(adapter_cfg.get("api_key") or self.config.get("paddleocr_vl_api_key") or "").strip()
        timeout_seconds = max(5, min(int(adapter_cfg.get("timeout_seconds") or self.config.get("timeout_seconds") or 120), 600))

        headers: Dict[str, str] = {"Content-Type": "application/json"}
        if api_key:
            lower_key = api_key.lower()
            if lower_key.startswith("bearer ") or lower_key.startswith("token "):
                headers["Authorization"] = api_key
            elif deployment_mode == "cloud_api":
                headers["Authorization"] = f"token {api_key}"
            else:
                headers["Authorization"] = f"Bearer {api_key}"

        file_b64 = base64.b64encode(path.read_bytes()).decode("ascii")
        file_type = 0 if path.suffix.lower() == ".pdf" else 1
        req_payload = {
            "file": file_b64,
            "fileType": file_type,
        }
        with httpx.Client(timeout=timeout_seconds, trust_env=settings.http_client_trust_env, follow_redirects=False) as client:
            response = client.post(
                f"{base_url}{endpoint_path}",
                json=req_payload,
                headers=headers,
            )
        if response.status_code >= 400:
            raise DocumentParserError(f"paddleocr_vl_http_{response.status_code}: {response.text[:300]}")

        payload = MinerUDocumentParser._decode_response(response)
        text, blocks = self._extract_paddle_output(payload, path.name)
        if not text.strip():
            raise DocumentParserError("paddleocr_vl_empty_text")
        return ParsedDocument(
            text=text,
            parser_provider=self.provider,
            parser_version=str((payload or {}).get("version") or "paddleocr-vl") if isinstance(payload, dict) else "paddleocr-vl",
            parse_mode=deployment_mode,
            blocks=blocks or [ParsedBlock(text=text, source_location=path.name)],
            raw_payload=payload,
        )

    @staticmethod
    def _extract_paddle_output(payload: Any, filename: str) -> tuple[str, List[ParsedBlock]]:
        blocks: List[ParsedBlock] = []
        if isinstance(payload, dict):
            result_obj = payload.get("result")
            if isinstance(result_obj, dict):
                layout_items = result_obj.get("layoutParsingResults")
                if isinstance(layout_items, list):
                    page_texts: List[str] = []
                    for idx, item in enumerate(layout_items, start=1):
                        if not isinstance(item, dict):
                            continue
                        md_obj = item.get("markdown")
                        page_text = ""
                        if isinstance(md_obj, dict):
                            page_text = str(md_obj.get("text") or "").strip()
                        elif isinstance(md_obj, str):
                            page_text = md_obj.strip()
                        if page_text:
                            page_texts.append(page_text)
                            blocks.append(
                                ParsedBlock(
                                    text=page_text,
                                    block_type="markdown",
                                    page_start=idx,
                                    page_end=idx,
                                    source_location=f"{filename}#page={idx}",
                                )
                            )
                    if page_texts:
                        return "\n\n".join(page_texts), blocks
        fallback_text = MinerUDocumentParser._extract_text(payload)
        return fallback_text, blocks


class DocumentParserManager:
    def __init__(self, config: Optional[Dict[str, Any]] = None) -> None:
        self.config = config or get_document_parser_runtime_config()
        self.native = NativeDocumentParser()

    def parse(self, path: Path, provider_override: Optional[str] = None) -> ParsedDocument:
        raw_provider = str(provider_override or self.config.get("provider") or "native").strip().lower()
        if raw_provider == "auto":
            provider = resolve_parser_for_path(
                path,
                extension_overrides=self.config.get("extension_parsers"),
                default_provider="native",
            )
        else:
            provider = self._normalize_provider(raw_provider)
        candidates = self._candidate_providers(path, provider)
        failures: List[str] = []
        for candidate in candidates:
            try:
                parsed = self._parser(candidate).parse(path)
                if failures:
                    parsed.warnings = [f"fallback_from_{provider}: {'; '.join(failures)}"] + parsed.warnings
                return parsed
            except Exception as exc:  # noqa: BLE001
                reason = f"{candidate}: {exc}"
                failures.append(reason)
                logger.warning("文档解析器失败", context={"file": str(path), "provider": candidate, "error": str(exc)})
        raise DocumentParserError("; ".join(failures) if failures else "no_parser_available")

    def _candidate_providers(self, path: Path, provider: str) -> List[str]:
        if provider == "native":
            return ["native"]
        fallback = self._normalize_provider(self.config.get("fallback_provider") or "native", allow_none=True)
        ext = path.suffix.lower().lstrip(".")
        adapter_cfg = (self.config.get("adapters") or {}).get(provider) or {}
        configured_exts = {
            str(item).strip().lower().lstrip(".")
            for item in (adapter_cfg.get("supported_extensions") or self.config.get("supported_extensions") or [])
            if str(item).strip()
        }
        if provider == "mineru":
            allowed_exts = configured_exts or {"pdf"}
            if ext not in allowed_exts:
                return ["native"]
        elif provider == "paddleocr_vl" and configured_exts and ext not in configured_exts:
            return ["native"]
        candidates = [provider]
        if fallback != "none" and fallback not in candidates:
            candidates.append(fallback)
        return candidates

    def _parser(self, provider: str):
        if provider == "native":
            return self.native
        if provider == "simple":
            return SimpleDocumentParser()
        if provider == "mineru":
            return MinerUDocumentParser(self.config)
        if provider == "markitdown":
            adapter_cfg = (self.config.get("adapters") or {}).get("markitdown") or {}
            if str(adapter_cfg.get("base_url") or self.config.get("markitdown_base_url") or "").strip():
                return RemoteAdapterDocumentParser("markitdown", self.config)
            return MarkItDownDocumentParser(self.config)
        if provider == "paddleocr_vl":
            return PaddleOCRVLDocumentParser(self.config)
        if provider in {"docreader", "vlm_ocr", "asr"}:
            return RemoteAdapterDocumentParser(provider, self.config)
        raise DocumentParserError(f"unsupported_parser_provider: {provider}")

    @staticmethod
    def _normalize_provider(value: Any, *, allow_none: bool = False) -> str:
        provider = str(value or "native").strip().lower()
        if allow_none and provider == "none":
            return "none"
        return provider if provider in ALLOWED_PARSER_ADAPTERS else "native"


__all__ = [
    "ALLOWED_PARSER_ADAPTERS",
    "ALLOWED_STORAGE_PROVIDERS",
    "DocumentParserError",
    "DocumentParserManager",
    "EXTENSION_DEFAULT_PARSERS",
    "MarkItDownDocumentParser",
    "MinerUDocumentParser",
    "NativeDocumentParser",
    "PaddleOCRVLDocumentParser",
    "ParsedBlock",
    "ParsedDocument",
    "RemoteAdapterDocumentParser",
    "SimpleDocumentParser",
    "StoragePolicyError",
    "resolve_parser_for_path",
    "validate_storage_provider_policy",
]
