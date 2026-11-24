"""Unit checks for stateless backend/services/wiki_compiler.py (ADV-21A-05)."""

from __future__ import annotations

import ast
from pathlib import Path
import sys

BACKEND_ROOT = Path(__file__).resolve().parents[1]
if str(BACKEND_ROOT) not in sys.path:
    sys.path.insert(0, str(BACKEND_ROOT))

from services.wiki_compiler import compile_kb_wiki_pages, detect_stale_wiki_pages, extract_concept_links  # noqa: E402


def main() -> None:
    src = (BACKEND_ROOT / "services" / "wiki_compiler.py").read_text(encoding="utf-8")
    tree = ast.parse(src)
    forbidden = ("admin", "fastapi", "sqlalchemy")
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                assert not alias.name.startswith(forbidden), f"Forbidden import {alias.name}"
        elif isinstance(node, ast.ImportFrom):
            mod = node.module or ""
            assert not mod.startswith(forbidden), f"Forbidden import-from {mod}"

    links = extract_concept_links("Connect [[GraphInsight]] with [[ReadSnapshot]] and [[GraphInsight]].")
    assert links == ["GraphInsight", "ReadSnapshot"], links

    docs = [
        {"doc_id": "doc-live", "title": "System Guide", "summary": "Active doc", "delete_epoch": 2, "entities": ["GraphInsight", "RBAC"]},
        {"doc_id": "doc-gone", "title": "Old Draft", "summary": "Should never appear", "delete_epoch": 5, "deleted_at": "2026-11-24T00:00:00Z"},
    ]
    pages = compile_kb_wiki_pages("kb-1", docs, snapshot_id="snap-99")
    assert len(pages) == 2
    overview = pages[0]
    assert overview["source_doc_ids"] == ["doc-live"], overview
    assert overview["source_epochs"] == {"doc-live": 2}, overview
    assert all(c["doc_id"] == "doc-live" for c in overview["citations"])
    assert "doc-gone" not in overview["content_md"]

    stale = detect_stale_wiki_pages(
        [{"page_uid": "wp_1", "slug": "overview", "source_epochs": {"doc-live": 2}}],
        {"doc-live": {"delete_epoch": 3, "deleted_at": None}},
    )
    assert len(stale) == 1 and stale[0]["is_stale"] is True
    assert "delete_epoch changed (2 -> 3)" in stale[0]["stale_reason"]

    print("WIKI_COMPILER_UNIT_OK")


if __name__ == "__main__":
    main()
