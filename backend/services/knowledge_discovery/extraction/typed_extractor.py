"""Generic ontology-driven typed extraction client (Alibaba Bailian / OpenAI-compatible JSON Mode & Batch)."""
from __future__ import annotations

from dataclasses import dataclass, field
import json
from pathlib import Path
import threading
import time
from typing import Any, Dict, List, Mapping, Optional, Sequence

import httpx

from services.knowledge_discovery.extraction.evidence_validator import (
    sanitize_typed_extraction,
    validate_typed_extraction,
)
from services.knowledge_discovery.extraction.schema_extractor import OntologyProfileSpec
from services import runtime_config


class BudgetExceededError(RuntimeError):
    """Raised when cumulative prompt+completion tokens reach configured extraction budget."""


@dataclass
class ExtractionUsageStats:
    calls: int = 0
    prompt_tokens: int = 0
    completion_tokens: int = 0
    cached_tokens: int = 0

    @property
    def total_tokens(self) -> int:
        return self.prompt_tokens + self.completion_tokens


class _RateLimiter:
    def __init__(self, max_rpm: int = 60) -> None:
        self._min_interval = 60.0 / max(1, int(max_rpm))
        self._lock = threading.Lock()
        self._last = 0.0

    def wait(self) -> None:
        with self._lock:
            now = time.monotonic()
            delta = self._min_interval - (now - self._last)
            if delta > 0:
                time.sleep(delta)
            self._last = time.monotonic()


def build_ontology_system_prompt(ontology: OntologyProfileSpec) -> str:
    """Build compact generic JSON extraction system prompt from any OntologyProfileSpec."""
    ent_list = ", ".join(ontology.entity_types)
    pred_lines = []
    for pred, rule in ontology.predicate_rules.items():
        if rule is None:
            pred_lines.append(f"- {pred}: same entity_type -> same entity_type (no self-loop)")
        else:
            s_types = "/".join(sorted(rule[0]))
            o_types = "/".join(sorted(rule[1]))
            pred_lines.append(f"- {pred}: ({s_types}) -> ({o_types})")
    pred_block = "\n".join(pred_lines)
    ev_list = ", ".join(ontology.event_types or ("action_event",))
    return (
        f"You are a strict knowledge graph extractor bound to ontology '{ontology.name}' (v{ontology.version}).\n"
        f"Allowed entity_types (atomic only, never emit 'entity' or compound types): {ent_list}\n"
        f"Allowed event_types: {ev_list}\n"
        f"Allowed predicates and subject/object constraints:\n{pred_block}\n"
        "Output ONLY a single valid JSON object with keys:\n"
        '{"entities":[{"local_id":"E1","name":"...","entity_type":"...","sub_type":null,"evidence":"exact surface"}],'
        '"events":[{"local_id":"EV1","event_type":"...","anchor_id":"E1","participants":[{"entity_id":"E2","role":"object"}],'
        '"temporal_ids":[],"spatial_ids":[],"modality":"陈述","polarity":"肯定","condition":null,"time_offset":null,"evidence":"exact substring <=220 chars"}],'
        '"relations":[{"subject_id":"E1","predicate":"...","object_id":"E2","event_local_id":"EV1","evidence":"exact substring <=220 chars",'
        '"qualifiers":{"modality":"陈述","attribution":"文献陈述","polarity":"肯定","condition":null,"time_offset":null}}],'
        '"entity_attributes":[{"target_id":"E1","attr_name":"...","raw_value":"...","evidence":"exact substring <=220 chars"}],'
        '"fact_measurements":[{"target_type":"event","target_id":"EV1","attr_name":"...","raw_value":"...","num_min":null,"num_max":null,"unit":null,"change_dir":"exact","evidence":"exact substring <=220 chars"}]}\n'
        "Hard rules:\n"
        "1. Every evidence string MUST be an exact contiguous substring of chunk_text (never alter characters or punctuation).\n"
        "2. Keep each evidence <=220 chars unless a single sentence exceeds 220 chars.\n"
        "3. Never emit predicates or endpoint types outside the ontology table above.\n"
        "4. Preserve negative statements (polarity='否定') and conditions verbatim."
    )


def _strip_json_fences(raw_text: str) -> str:
    txt = str(raw_text or "").strip()
    if txt.startswith("```"):
        txt = txt.split("\n", 1)[1] if "\n" in txt else txt[3:]
        if txt.endswith("```"):
            txt = txt[:-3]
    return txt.strip()


class TypedOntologyExtractor:
    """Domain-agnostic Bailian / OpenAI-compatible extractor with rate-limit, budget & repair."""

    def __init__(
        self,
        ontology: OntologyProfileSpec,
        *,
        ai_config: Optional[Mapping[str, Any]] = None,
        max_tokens: int = 6144,
        max_rpm: int = 60,
        token_budget: int = 0,
        timeout_seconds: float = 90.0,
    ) -> None:
        self.ontology = ontology
        self.ai_config = dict(ai_config) if ai_config is not None else runtime_config.get_ai_runtime_config()
        self.max_tokens = max(512, min(int(max_tokens or 6144), 16384))
        self.token_budget = max(0, int(token_budget or 0))
        self.timeout_seconds = float(timeout_seconds or 90.0)
        self._limiter = _RateLimiter(max_rpm=max_rpm)
        self.usage = ExtractionUsageStats()
        self.system_prompt = build_ontology_system_prompt(ontology)

    def _call_chat_completion(self, messages: List[Dict[str, str]]) -> Dict[str, Any]:
        if self.token_budget > 0 and self.usage.total_tokens >= self.token_budget:
            raise BudgetExceededError(
                f"token budget exceeded: used={self.usage.total_tokens} budget={self.token_budget}"
            )
        base_url = str(self.ai_config.get("base_url") or "").strip().rstrip("/")
        api_key = str(self.ai_config.get("api_key") or "").strip()
        model = str(self.ai_config.get("model") or "").strip()
        if not base_url or not api_key or not model:
            raise RuntimeError("AI runtime config missing base_url, api_key, or model for typed extraction")

        endpoint = base_url if base_url.endswith("/chat/completions") else f"{base_url}/chat/completions"
        self._limiter.wait()
        body = {
            "model": model,
            "messages": messages,
            "temperature": 0.1,
            "max_tokens": self.max_tokens,
            "response_format": {"type": "json_object"},
        }
        headers = {"Authorization": f"Bearer {api_key}", "Content-Type": "application/json"}
        with httpx.Client(trust_env=False, timeout=self.timeout_seconds) as client:
            resp = client.post(endpoint, json=body, headers=headers)
            if resp.status_code >= 400:
                raise RuntimeError(f"typed extraction HTTP {resp.status_code}: {resp.text[:300]}")
            data = resp.json()

        usage_obj = data.get("usage") or {}
        self.usage.calls += 1
        self.usage.prompt_tokens += int(usage_obj.get("prompt_tokens") or 0)
        self.usage.completion_tokens += int(usage_obj.get("completion_tokens") or 0)
        prompt_details = usage_obj.get("prompt_tokens_details") or {}
        self.usage.cached_tokens += int(prompt_details.get("cached_tokens") or 0)

        content = (
            (((data.get("choices") or [{}])[0]).get("message") or {}).get("content")
            or "{}"
        )
        return json.loads(_strip_json_fences(content))

    def extract_chunk(self, chunk_text: str, *, context_hint: str = "") -> Dict[str, Any]:
        """Extract + validate chunk; performs <=1 repair retry then falls back to auditable item pruning."""
        user_content = f"chunk_text:\n{chunk_text}"
        if context_hint:
            user_content = f"section_context: {context_hint}\n{user_content}"

        messages = [
            {"role": "system", "content": self.system_prompt},
            {"role": "user", "content": user_content},
        ]
        raw_obj = self._call_chat_completion(messages)
        report = validate_typed_extraction(chunk_text, raw_obj, self.ontology)
        if report.ok and report.parsed is not None:
            return {
                **report.parsed,
                "review_status": "auto_verified",
                "validation_errors": [],
                "dropped_items": [],
            }

        # Targeted 1-shot repair retry
        repair_msg = (
            "Your previous JSON failed strict validation with these errors:\n"
            + "\n".join(f"- {e}" for e in report.errors[:12])
            + "\nReturn corrected JSON strictly copying substrings from chunk_text."
        )
        repaired = self._call_chat_completion(
            [
                *messages,
                {"role": "assistant", "content": json.dumps(raw_obj, ensure_ascii=False)},
                {"role": "user", "content": repair_msg},
            ]
        )
        report2 = validate_typed_extraction(chunk_text, repaired, self.ontology)
        if report2.ok and report2.parsed is not None:
            return {
                **report2.parsed,
                "review_status": "auto_verified",
                "validation_errors": [],
                "dropped_items": [],
            }

        sanitized, dropped = sanitize_typed_extraction(chunk_text, repaired, self.ontology)
        if sanitized is None:
            return {
                "entities": [],
                "events": [],
                "relations": [],
                "entity_attributes": [],
                "fact_measurements": [],
                "review_status": "validation_failed",
                "validation_errors": report2.errors,
                "dropped_items": dropped,
            }
        return {
            **sanitized,
            "review_status": "pruned_review",
            "validation_errors": report2.errors,
            "dropped_items": dropped,
        }

    def export_batch_jsonl(
        self,
        chunks: Sequence[Mapping[str, Any]],
        output_path: Path,
        *,
        model: Optional[str] = None,
    ) -> int:
        """Export OpenAI/Bailian compatible Batch API JSONL file without consuming online tokens."""
        target_model = str(model or self.ai_config.get("model") or "").strip() or "qwen-plus"
        dest = Path(output_path)
        dest.parent.mkdir(parents=True, exist_ok=True)
        count = 0
        with dest.open("w", encoding="utf-8") as fh:
            for item in chunks:
                custom_id = str(item.get("chunk_id") or "").strip()
                text_val = str(item.get("text") or item.get("content") or "")
                if not custom_id or not text_val:
                    continue
                line = {
                    "custom_id": custom_id,
                    "method": "POST",
                    "url": "/v1/chat/completions",
                    "body": {
                        "model": target_model,
                        "messages": [
                            {"role": "system", "content": self.system_prompt},
                            {"role": "user", "content": f"chunk_text:\n{text_val}"},
                        ],
                        "temperature": 0.1,
                        "max_tokens": self.max_tokens,
                        "response_format": {"type": "json_object"},
                    },
                }
                fh.write(json.dumps(line, ensure_ascii=False) + "\n")
                count += 1
        return count

    def parse_batch_output_jsonl(
        self,
        output_jsonl: Path,
        chunk_text_map: Mapping[str, str],
    ) -> Dict[str, Dict[str, Any]]:
        """Validate & sanitize Bailian/OpenAI Batch JSONL output lines per chunk_id."""
        results: Dict[str, Dict[str, Any]] = {}
        with Path(output_jsonl).open("r", encoding="utf-8") as fh:
            for line in fh:
                raw_line = line.strip()
                if not raw_line:
                    continue
                row = json.loads(raw_line)
                cid = str(row.get("custom_id") or "").strip()
                chunk_text = chunk_text_map.get(cid, "")
                if not cid or not chunk_text:
                    continue
                body = ((row.get("response") or {}).get("body") or {})
                content = (((body.get("choices") or [{}])[0]).get("message") or {}).get("content") or "{}"
                parsed_json = json.loads(_strip_json_fences(content))
                report = validate_typed_extraction(chunk_text, parsed_json, self.ontology)
                if report.ok and report.parsed is not None:
                    results[cid] = {**report.parsed, "review_status": "auto_verified", "validation_errors": [], "dropped_items": []}
                else:
                    sanitized, dropped = sanitize_typed_extraction(chunk_text, parsed_json, self.ontology)
                    if sanitized is not None:
                        results[cid] = {**sanitized, "review_status": "pruned_review", "validation_errors": report.errors, "dropped_items": dropped}
                    else:
                        results[cid] = {"entities": [], "events": [], "relations": [], "entity_attributes": [], "fact_measurements": [], "review_status": "validation_failed", "validation_errors": report.errors, "dropped_items": dropped}
        return results
