"""Unit checks for stateless parser_registry_helper.py (ADV-23A-05)."""

from __future__ import annotations

import ast
from pathlib import Path
import sys

BACKEND_ROOT = Path(__file__).resolve().parents[1]
if str(BACKEND_ROOT) not in sys.path:
    sys.path.insert(0, str(BACKEND_ROOT))

from services.parser_registry_helper import (  # noqa: E402
    build_compare_summary,
    build_mineru_deploy_guide,
    evaluate_parser_fallback,
    normalize_parser_extensions,
)


def main() -> None:
    src = (BACKEND_ROOT / "services" / "parser_registry_helper.py").read_text(encoding="utf-8")
    tree = ast.parse(src)
    forbidden = ("admin", "fastapi", "sqlalchemy")
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                assert not alias.name.startswith(forbidden), f"Forbidden import {alias.name}"
        elif isinstance(node, ast.ImportFrom):
            mod = node.module or ""
            assert not mod.startswith(forbidden), f"Forbidden import-from {mod}"

    exts = normalize_parser_extensions([" .PDF ", "md", "pdf", ".DOCX"])
    assert exts == ["pdf", "md", "docx"], exts

    guide = build_mineru_deploy_guide(device_mode="cpu")
    assert guide["service_port"] == 8031
    assert '127.0.0.1:8031:8009' in guide["compose_yaml"]
    assert "MINERU_DEVICE_MODE=cpu" in guide["compose_yaml"]
    assert "/file_parse" == guide["endpoint_path"]

    fb_ok = evaluate_parser_fallback({"fallback_policy": "fallback_native"}, remote_error="timeout", baseline_markdown="# Native")
    assert fb_ok["ok"] is True and fb_ok["fallback_applied"] is True and fb_ok["markdown"] == "# Native"

    fb_strict = evaluate_parser_fallback({"fallback_policy": "strict_fail"}, remote_error="timeout", baseline_markdown="# Native")
    assert fb_strict["ok"] is False and fb_strict["fallback_applied"] is False

    summary = build_compare_summary("# Base", "# Base\n\n## Table", fallback_applied=False)
    assert summary["char_delta"] > 0 and summary["candidate_lines"] == 3

    print("PARSER_REGISTRY_HELPER_UNIT_OK")


if __name__ == "__main__":
    main()
