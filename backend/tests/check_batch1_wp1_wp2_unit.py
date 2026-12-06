"""Unit and offline contract verification for Batch 1 (WP1 typed ontology + WP2 MinerU/chunking/frontmatter)."""
from __future__ import annotations

import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

BACKEND_ROOT = Path(__file__).resolve().parents[1]
if str(BACKEND_ROOT) not in sys.path:
    sys.path.insert(0, str(BACKEND_ROOT))

from sqlalchemy import create_engine, inspect

from admin import migrate_chunk_provenance_and_frontmatter as mig_wp2
from admin import migrate_typed_ontology_and_events as mig_wp1
from services.frontmatter_extractor import (
    derive_frontmatter_graph,
    extract_frontmatter_text,
    validate_frontmatter_extraction,
)
from services.knowledge_discovery.chunking.structured_chunker import ChunkingProfile, StructuredChunker
from services.knowledge_discovery.extraction import (
    BudgetExceededError,
    TypedOntologyExtractor,
    has_directed_cycle,
    sanitize_typed_extraction,
    validate_atomic_ontology_schema,
    validate_typed_extraction,
)
from services.mineru_bundle_importer import ingest_mineru_bundle, validate_allowed_bundle_path
from services.scope_contract import entity_key as scope_entity_key


GENERIC_INDUSTRIAL_SCHEMA = {
    "entity_types": ["Device", "Component", "Material", "ProcessStep", "Work", "Person", "Organization"],
    "event_types": ["operation_event", "measurement_event"],
    "acyclic_predicates": ["EVOLVES_FROM"],
    "non_self_loop_predicates": ["CONTAINS", "USES_MATERIAL"],
    "predicate_specs": [
        {"predicate": "CONTAINS", "source_types": ["Device"], "target_types": ["Component"]},
        {"predicate": "USES_MATERIAL", "source_types": ["ProcessStep"], "target_types": ["Material"]},
        {"predicate": "APPLIED_IN", "source_types": ["Device", "Material"], "target_types": ["ProcessStep"]},
        {"predicate": "EVOLVES_FROM", "source_types": ["Device"], "target_types": ["Device"]},
        {"predicate": "authored", "source_types": ["Person"], "target_types": ["Work"]},
        {"predicate": "affiliated_with", "source_types": ["Person"], "target_types": ["Organization"]},
    ],
}


class TestBatch1WP1WP2(unittest.TestCase):
    def test_01_migrations_dry_run_migrate_rollback_sqlite(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            env_file = Path(tmpdir) / "isolated.env"
            env_file.write_text("", encoding="utf-8")
            prev_env = os.environ.get("GRAPHINSIGHT_BACKEND_ENV_FILE")
            prev_db_url = os.environ.get("ADMIN_DATABASE_URL")
            db_path = Path(tmpdir) / "wp1_wp2.db"
            sqlite_url = f"sqlite:///{db_path}"
            os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
            os.environ["ADMIN_DATABASE_URL"] = sqlite_url
            try:
                engine = create_engine(sqlite_url)
                if engine.dialect.name != "sqlite":
                    raise RuntimeError("migration unit test must run on sqlite")
                with engine.begin() as conn:
                    conn.exec_driver_sql("CREATE TABLE knowledge_bases (kb_id VARCHAR(100) PRIMARY KEY, name TEXT)")
                    conn.exec_driver_sql("CREATE TABLE knowledge_base_documents (id VARCHAR(64) PRIMARY KEY, kb_id VARCHAR(100))")
                    conn.exec_driver_sql("CREATE TABLE chunk_revisions (id VARCHAR(64) PRIMARY KEY, kb_id VARCHAR(100), doc_id VARCHAR(64))")

                # dry-run leaves schema untouched
                mig_wp1.migrate(engine, dry_run=True)
                mig_wp2.migrate(engine, dry_run=True)
                self.assertNotIn("kb_ontology_profiles", inspect(engine).get_table_names())

                # real migrate
                mig_wp1.migrate(engine, dry_run=False)
                mig_wp2.migrate(engine, dry_run=False)
                insp = inspect(engine)
                for tbl in ("kb_ontology_profiles", "kb_knowledge_events", "kb_entity_attributes", "kb_fact_measurements"):
                    self.assertIn(tbl, insp.get_table_names())
                kb_cols = {c["name"] for c in insp.get_columns("knowledge_bases")}
                self.assertTrue({"ontology_profile_id", "kb_kind", "source_kb_ids", "extraction_policy_json", "chunking_profile_json"}.issubset(kb_cols))
                doc_cols = {c["name"] for c in insp.get_columns("knowledge_base_documents")}
                self.assertTrue({"work_id", "doc_type", "raw_sha256", "structured_sha256", "frontmatter_json"}.issubset(doc_cols))
                chk_cols = {c["name"] for c in insp.get_columns("chunk_revisions")}
                self.assertTrue({"section_path", "page_idx", "block_indices", "bbox_json", "text_layer", "image_sources"}.issubset(chk_cols))

                # rollback drops new tables cleanly
                mig_wp2.rollback(engine, dry_run=False)
                mig_wp1.rollback(engine, dry_run=False)
                self.assertNotIn("kb_ontology_profiles", inspect(engine).get_table_names())
            finally:
                if prev_env is None:
                    os.environ.pop("GRAPHINSIGHT_BACKEND_ENV_FILE", None)
                else:
                    os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = prev_env
                if prev_db_url is None:
                    os.environ.pop("ADMIN_DATABASE_URL", None)
                else:
                    os.environ["ADMIN_DATABASE_URL"] = prev_db_url

    def test_02_atomic_ontology_anti_flattening_and_tianji_compatible_shapes(self) -> None:
        spec = validate_atomic_ontology_schema(GENERIC_INDUSTRIAL_SCHEMA, profile_id="ind-v1")
        self.assertEqual(len(spec.schema_sha256), 64)
        self.assertIn("CONTAINS", spec.predicate_rules)

        # Simulated 3 domain ontology shapes (pure atomic types) also pass generically
        sample_domain = {
            "entity_types": ["FarmTool", "Crop", "SolarTerm", "Region", "LiteratiWork", "HistoricalEvent"],
            "event_types": ["farming_event"],
            "predicate_specs": [
                {"predicate": "RECORDED_IN", "source_types": ["FarmTool"], "target_types": ["LiteratiWork"]},
                {"predicate": "USED_IN_TERM", "source_types": ["FarmTool"], "target_types": ["SolarTerm"]},
            ],
        }
        dom_spec = validate_atomic_ontology_schema(sample_domain, profile_id="dom-v1")
        self.assertIn("FarmTool", dom_spec.entity_types)

        # Forbidden compound & untyped names
        for bad_name in ("设备与耗材", "Tool/Sensor", "entity", "Node"):
            with self.assertRaises(Exception):
                validate_atomic_ontology_schema({"entity_types": [bad_name, "Material"], "predicate_specs": []})

        # Undefined predicate endpoint rejected
        with self.assertRaises(Exception):
            validate_atomic_ontology_schema({
                "entity_types": ["Device", "Material"],
                "predicate_specs": [{"predicate": "USES", "source_types": ["Device"], "target_types": ["GhostType"]}],
            })

    def test_03_evidence_substring_soft_limit_cycle_and_sanitizer(self) -> None:
        spec = validate_atomic_ontology_schema(GENERIC_INDUSTRIAL_SCHEMA)
        chunk = (
            "Rotary Kiln A2 contains Ceramic Drum B1. "
            "Step Sintering uses Alumina Powder at 1450 C during sintering. "
            "Rotary Kiln A2 does not operate above 1600 C."
        )
        valid_payload = {
            "entities": [
                {"local_id": "E1", "name": "Rotary Kiln A2", "entity_type": "Device", "evidence": "Rotary Kiln A2"},
                {"local_id": "E2", "name": "Ceramic Drum B1", "entity_type": "Component", "evidence": "Ceramic Drum B1"},
                {"local_id": "E3", "name": "Sintering", "entity_type": "ProcessStep", "evidence": "Sintering"},
                {"local_id": "E4", "name": "Alumina Powder", "entity_type": "Material", "evidence": "Alumina Powder"},
            ],
            "events": [
                {
                    "local_id": "EV1",
                    "event_type": "operation_event",
                    "anchor_id": "E3",
                    "participants": [{"entity_id": "E4", "role": "input"}],
                    "modality": "陈述",
                    "polarity": "肯定",
                    "evidence": "Step Sintering uses Alumina Powder at 1450 C during sintering.",
                }
            ],
            "relations": [
                {
                    "subject_id": "E1",
                    "predicate": "CONTAINS",
                    "object_id": "E2",
                    "evidence": "Rotary Kiln A2 contains Ceramic Drum B1.",
                }
            ],
            "entity_attributes": [
                {"target_id": "E1", "attr_name": "max_temp", "raw_value": "1600 C", "evidence": "above 1600 C"}
            ],
            "fact_measurements": [
                {
                    "target_type": "event",
                    "target_id": "EV1",
                    "attr_name": "temperature",
                    "raw_value": "1450 C",
                    "num_min": 1450.0,
                    "num_max": 1450.0,
                    "unit": "C",
                    "change_dir": "exact",
                    "evidence": "at 1450 C",
                }
            ],
        }
        rep = validate_typed_extraction(chunk, valid_payload, spec)
        self.assertTrue(rep.ok, rep.errors)

        # Paraphrase / hallucinated evidence + cyclic EVOLVES_FROM must fail, then sanitize drops bad items
        bad_payload = json.loads(json.dumps(valid_payload))
        bad_payload["entities"].append(
            {"local_id": "E9", "name": "Phantom Valve", "entity_type": "Component", "evidence": "Phantom Valve invented"}
        )
        bad_payload["relations"].append(
            {"subject_id": "E1", "predicate": "EVOLVES_FROM", "object_id": "E1", "evidence": "Rotary Kiln A2"}
        )
        rep_bad = validate_typed_extraction(chunk, bad_payload, spec)
        self.assertFalse(rep_bad.ok)
        self.assertTrue(has_directed_cycle([("A", "B"), ("B", "A")]))

        sanitized, dropped = sanitize_typed_extraction(chunk, bad_payload, spec)
        self.assertIsNotNone(sanitized)
        self.assertEqual(len(sanitized["entities"]), 4)
        self.assertGreaterEqual(len(dropped), 2)

        # >220 chars across multiple sentences rejected
        long_chunk = ("Sentence one has content. " * 15).strip()
        too_long = long_chunk[:250]
        long_payload = {
            "entities": [{"local_id": "E1", "name": "Sentence one", "entity_type": "Device", "evidence": "Sentence one"}],
            "relations": [{"subject_id": "E1", "predicate": "CONTAINS", "object_id": "E1", "evidence": too_long}],
        }
        rep_long = validate_typed_extraction(long_chunk, long_payload, spec)
        self.assertFalse(rep_long.ok)

    def test_04_typed_extractor_mocked_bailian_retry_budget_and_batch(self) -> None:
        spec = validate_atomic_ontology_schema(GENERIC_INDUSTRIAL_SCHEMA)
        extractor = TypedOntologyExtractor(
            spec,
            ai_config={"base_url": "https://dashscope.aliyuncs.com/compatible-mode/v1", "api_key": "sk-test", "model": "qwen-plus"},
            max_rpm=6000,
            token_budget=500,
        )
        chunk = "Kiln X uses Quartz Sand."

        responses = [
            {
                "usage": {"prompt_tokens": 100, "completion_tokens": 50},
                "choices": [{
                    "message": {
                        "content": json.dumps({
                            "entities": [
                                {"local_id": "E1", "name": "Kiln X", "entity_type": "Device", "evidence": "hallucinated span"},
                            ]
                        })
                    }
                }],
            },
            {
                "usage": {"prompt_tokens": 120, "completion_tokens": 60, "prompt_tokens_details": {"cached_tokens": 40}},
                "choices": [{
                    "message": {
                        "content": json.dumps({
                            "entities": [
                                {"local_id": "E1", "name": "Kiln X", "entity_type": "ProcessStep", "evidence": "Kiln X"},
                                {"local_id": "E2", "name": "Quartz Sand", "entity_type": "Material", "evidence": "Quartz Sand"},
                            ],
                            "relations": [
                                {"subject_id": "E1", "predicate": "USES_MATERIAL", "object_id": "E2", "evidence": "Kiln X uses Quartz Sand."}
                            ],
                        })
                    }
                }],
            },
        ]

        class _FakeResp:
            def __init__(self, payload: dict) -> None:
                self.status_code = 200
                self._payload = payload
                self.text = ""

            def json(self) -> dict:
                return self._payload

        class _FakeClient:
            def __init__(self, *args, **kwargs) -> None:
                pass

            def __enter__(self):
                return self

            def __exit__(self, *args) -> None:
                return None

            def post(self, *args, **kwargs):
                return _FakeResp(responses.pop(0))

        with patch("services.knowledge_discovery.extraction.typed_extractor.httpx.Client", _FakeClient):
            res = extractor.extract_chunk(chunk)
        self.assertEqual(res["review_status"], "auto_verified")
        self.assertEqual(extractor.usage.calls, 2)
        self.assertEqual(extractor.usage.total_tokens, 330)
        self.assertEqual(extractor.usage.cached_tokens, 40)

        # Batch export & parse round-trip
        with tempfile.TemporaryDirectory() as tmpdir:
            batch_in = Path(tmpdir) / "batch_in.jsonl"
            batch_out = Path(tmpdir) / "batch_out.jsonl"
            n = extractor.export_batch_jsonl([{"chunk_id": "c1", "text": chunk}], batch_in)
            self.assertEqual(n, 1)
            batch_out.write_text(
                json.dumps({
                    "custom_id": "c1",
                    "response": {
                        "body": {
                            "choices": [{"message": {"content": json.dumps({
                                "entities": [{"local_id": "E1", "name": "Kiln X", "entity_type": "Device", "evidence": "Kiln X"}]
                            })}}]
                        }
                    },
                }) + "\n",
                encoding="utf-8",
            )
            parsed = extractor.parse_batch_output_jsonl(batch_out, {"c1": chunk})
            self.assertEqual(parsed["c1"]["review_status"], "auto_verified")

        # Budget circuit breaker
        extractor.usage.prompt_tokens = 450
        extractor.usage.completion_tokens = 100
        with self.assertRaises(BudgetExceededError):
            extractor.extract_chunk(chunk)

    def test_05_configurable_chunker_frontmatter_and_disambiguation(self) -> None:
        profile = ChunkingProfile.from_profile({
            "target_min_chars": 80,
            "target_max_chars": 260,
            "dense_text_max_chars": 220,
            "dense_punctuation_ratio_chars": 100,
            "default_text_layer": "body",
            "layer_markers": {"【注】": "commentary", "[NOTE]": "annotation"},
            "stop_section_headings": ["参考文献", "references"],
        })
        dense_unpunctuated = "甲乙丙丁戊己庚辛壬癸" * 35  # 350 chars without sentence punctuation
        pages = [
            {
                "page_idx": 0,
                "pdf_page_number": 1,
                "printed_page_label": "1",
                "blocks": [
                    {"type": "doc_title", "content": "1 引言", "bbox": [10, 10, 100, 30]},
                    {"type": "text", "content": f"【注】{dense_unpunctuated}", "bbox": [10, 40, 200, 120]},
                    {"type": "paragraph_title", "content": "参考文献", "bbox": [10, 130, 100, 150]},
                    {"type": "text", "content": "[1] Do not extract reference item.", "bbox": [10, 160, 200, 180]},
                ],
            }
        ]
        chunks, diag = StructuredChunker(profile=profile).chunk_blocks(pages, doc_id="doc_test")
        self.assertGreaterEqual(len(chunks), 2)
        self.assertEqual(chunks[0].text_layer, "commentary")
        self.assertTrue(all(len(c.text) <= 225 for c in chunks))
        self.assertFalse(any("Do not extract reference" in c.text for c in chunks))
        self.assertTrue(chunks[0].bbox_json)
        self.assertGreaterEqual(diag["skipped_blocks"]["references_cutoff"], 1)

        # Frontmatter validation & (name, primary_org) disambiguation
        fm_src = "Title: Smart Irrigation Control\nAuthor: Zhang Wei (Tsinghua University)\nAuthor: Zhang Wei (Zhejiang University)"
        bad_fm = {
            "title": "Smart Irrigation Control",
            "doc_type": "paper",
            "orgs": [{"org_index": 1, "name": "Tsinghua Univ", "primary_org": "Peking University"}],
            "authors": [{"name": "Zhang Wei", "author_order": 1, "org_indices": [1]}],
        }
        ok_bad, errs_bad, _ = validate_frontmatter_extraction(fm_src, bad_fm)
        self.assertFalse(ok_bad)
        self.assertTrue(any("primary_org" in e for e in errs_bad))

        good_fm = {
            "title": "Smart Irrigation Control",
            "doc_type": "paper",
            "pub_year": 2025,
            "orgs": [
                {"org_index": 1, "name": "Tsinghua University", "primary_org": "Tsinghua University"},
                {"org_index": 2, "name": "Zhejiang University", "primary_org": "Zhejiang University"},
            ],
            "authors": [
                {"name": "Zhang Wei", "author_order": 1, "org_indices": [1]},
                {"name": "Zhang Wei", "author_order": 2, "org_indices": [2]},
            ],
        }
        ok_good, errs_good, parsed = validate_frontmatter_extraction(fm_src, good_fm)
        self.assertTrue(ok_good, errs_good)
        g = derive_frontmatter_graph(kb_id="kb_demo", doc_id="doc1", work_id="w1", fm=parsed)
        person_keys = [e["entity_key"] for e in g["entities"] if e["entity_type"] == "Person"]
        self.assertEqual(len(person_keys), 2)
        self.assertNotEqual(person_keys[0], person_keys[1])
        self.assertEqual(
            scope_entity_key("kb_demo", "zhangwei", "Person", disambiguation_key=None) != person_keys[0],
            True,
        )

    def test_06_readonly_real_mineru_book_and_paper_smoke(self) -> None:
        root = Path("/home/yuanhuan/projects/agriheritage-ai/data/mineru/output-4.2.1-batch")
        book_dir = root / "books" / "御制耕织图 1 (康熙编) (z-library.sk, 1lib.sk, z-lib.sk).pdf"
        paper_dir = root / "papers" / "中国农业文化" / "希腊古典文化的农业性特征——城邦土地制度：文化之根.pdf"
        if not (book_dir / "completed.json").exists() or not (paper_dir / "completed.json").exists():
            self.skipTest("Optional local MinerU sample dirs not present")

        # Validate allowed roots guard
        with self.assertRaises(PermissionError):
            validate_allowed_bundle_path("/etc", allowed_roots=[root])

        res_book = ingest_mineru_bundle(
            book_dir,
            kb_id="kb_smoke_book",
            allowed_roots=[root],
            chunking_profile={"dense_text_max_chars": 220, "layer_markers": {"【注】": "commentary"}},
            max_chunks=30,
        )
        self.assertGreater(len(res_book.chunks), 0)
        self.assertTrue(res_book.doc_meta["structured_sha256"])
        self.assertTrue(all(c.page_idx is not None for c in res_book.chunks))

        res_paper = ingest_mineru_bundle(
            paper_dir,
            kb_id="kb_smoke_paper",
            doc_type="paper",
            allowed_roots=[root],
            max_chunks=30,
        )
        self.assertGreater(len(res_paper.chunks), 0)
        fm_txt, fm_meta = extract_frontmatter_text(paper_dir)
        self.assertTrue(len(fm_txt.strip()) > 20)
        self.assertEqual(fm_meta["raw_sha256"], res_paper.doc_meta["raw_sha256"])


if __name__ == "__main__":
    unittest.main(verbosity=2)
