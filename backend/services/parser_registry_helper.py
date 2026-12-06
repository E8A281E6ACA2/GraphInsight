"""Stateless Document Parser Engine registry helpers (Stage 23, GI-WO-140.01).

Contract & ADV-23A-05:
- Pure Python standard library only (ZERO admin.*, fastapi.*, sqlalchemy.* imports).
- Provides extension normalization, deploy guide generation, fallback policy
  evaluation, and comparison metrics without shell or network side effects.
"""

from __future__ import annotations

from typing import Any, Dict, Iterable, List, Optional

_DEFAULT_EXTENSIONS = ["pdf", "docx", "md", "txt"]


def normalize_parser_extensions(raw_extensions: Optional[Iterable[str]]) -> List[str]:
    """Normalize supported file extensions to lowercase without leading dots."""
    if not raw_extensions:
        return list(_DEFAULT_EXTENSIONS)
    seen = set()
    cleaned: List[str] = []
    for raw in raw_extensions:
        ext = str(raw or "").strip().lower().lstrip(".")
        if ext and ext not in seen:
            seen.add(ext)
            cleaned.append(ext)
    return cleaned or list(_DEFAULT_EXTENSIONS)


def build_mineru_deploy_guide(device_mode: str = "cuda", port: int = 8031) -> Dict[str, Any]:
    """Return standalone Docker Compose template & health hints for MinerU self-hosting."""
    mode = (device_mode or "cuda").strip().lower()
    if mode not in {"cuda", "cpu"}:
        mode = "cuda"
    listen_port = int(port or 8031)
    if listen_port < 1024 or listen_port > 65535:
        listen_port = 8031

    compose_yaml = (
        "services:\n"
        "  mineru-parser:\n"
        "    image: ${MINERU_IMAGE:-opendatalab/mineru:latest}\n"
        "    container_name: graphinsight-mineru-parser\n"
        "    ports:\n"
        f'      - "127.0.0.1:{listen_port}:8009"\n'
        "    environment:\n"
        f"      - MINERU_DEVICE_MODE={mode}\n"
        "      - MINERU_MODEL_SOURCE=modelscope\n"
        "    volumes:\n"
        "      - ./mineru-models:/root/.cache/modelscope\n"
        "    healthcheck:\n"
        '      test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8009/health"]\n'
        "      interval: 20s\n"
        "      timeout: 5s\n"
        "      retries: 5\n"
        "    restart: unless-stopped"
    )
    return {
        "device_mode": mode,
        "service_port": listen_port,
        "recommended_url": f"http://127.0.0.1:{listen_port}",
        "endpoint_path": "/file_parse",
        "health_path": "/health",
        "compose_yaml": compose_yaml,
        "cli_start_command": "docker compose -f docker/docker-compose.parser-mineru.yml up -d",
        "profiles_start_command": "docker compose -f docker/docker-compose.parsers.yml --profile mineru up -d",
    }


def build_paddleocr_vl_deploy_guide(device_mode: str = "cuda", port: int = 8080) -> Dict[str, Any]:
    """Return Cloud API and local deployment instructions for PaddleOCR-VL."""
    mode = (device_mode or "cuda").strip().lower()
    if mode not in {"cuda", "cpu"}:
        mode = "cuda"
    listen_port = int(port or 8080)
    if listen_port < 1024 or listen_port > 65535:
        listen_port = 8080
    device_flag = "gpu:0" if mode == "cuda" else "cpu"
    return {
        "cloud_api": {
            "recommended_mode": "cloud_api",
            "recommended_url": "https://paddleocr.aistudio-app.com",
            "endpoint_path": "/layout-parsing",
            "auth_header": "Authorization: token <YOUR_AISTUDIO_TOKEN>",
            "supported_extensions": ["pdf", "png", "jpg", "jpeg", "webp"],
        },
        "local_self_hosted": {
            "service_port": listen_port,
            "recommended_mode": "local_self_hosted",
            "recommended_url": f"http://127.0.0.1:{listen_port}",
            "endpoint_path": "/layout-parsing",
            "health_path": "/health",
            "cli_start_command": f"paddlex --serve --pipeline PaddleOCR-VL --port {listen_port} --device {device_flag}",
            "docker_run_command": (
                f"docker run -d --name graphinsight-paddleocr-vl -p 127.0.0.1:{listen_port}:8080 "
                "ccr-2vdh3abv-pub.cnc.bj.baidubce.com/paddlepaddle/paddleocr-vl:latest"
            ),
        },
    }


def build_markitdown_guide() -> Dict[str, Any]:
    """Return builtin lightweight MarkItDown capability guide."""
    return {
        "deployment_mode": "builtin",
        "supported_extensions": ["md", "html", "htm", "csv", "json", "docx", "pdf", "txt"],
        "optional_pip_command": "backend/.venv/bin/pip install markitdown",
    }


def evaluate_parser_fallback(
    engine: Dict[str, Any],
    remote_result: Optional[str] = None,
    remote_error: Optional[str] = None,
    baseline_markdown: str = "",
) -> Dict[str, Any]:
    """Evaluate fallback_native vs strict_fail policy when invoking a candidate engine."""
    policy = str(engine.get("fallback_policy") or "fallback_native").strip().lower()
    candidate = (remote_result or "").strip()
    if candidate:
        return {
            "ok": True,
            "markdown": candidate,
            "fallback_applied": False,
            "fallback_reason": "",
        }
    reason = (remote_error or "remote parser returned empty output").strip()
    if policy == "strict_fail":
        return {
            "ok": False,
            "markdown": "",
            "fallback_applied": False,
            "fallback_reason": reason,
        }
    return {
        "ok": True,
        "markdown": baseline_markdown,
        "fallback_applied": True,
        "fallback_reason": reason,
    }


def build_compare_summary(
    baseline_markdown: str,
    candidate_markdown: str,
    *,
    fallback_applied: bool = False,
    fallback_reason: str = "",
) -> Dict[str, Any]:
    """Compute concise character/line metrics for side-by-side parser comparison."""
    base_txt = baseline_markdown or ""
    cand_txt = candidate_markdown or ""
    return {
        "baseline_chars": len(base_txt),
        "baseline_lines": len(base_txt.splitlines()) if base_txt else 0,
        "candidate_chars": len(cand_txt),
        "candidate_lines": len(cand_txt.splitlines()) if cand_txt else 0,
        "char_delta": len(cand_txt) - len(base_txt),
        "fallback_applied": bool(fallback_applied),
        "fallback_reason": (fallback_reason or "").strip(),
    }
