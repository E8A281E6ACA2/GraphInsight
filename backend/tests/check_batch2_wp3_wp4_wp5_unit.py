"""Offline unit & dual-domain contract verification for Batch 2 (WP3 media/VLM, WP4 spatiotemporal plugin, WP5 federation)."""
from __future__ import annotations

import json
import os
from pathlib import Path
import sys
import tempfile
import unittest

BACKEND_ROOT = Path(__file__).resolve().parents[1]
if str(BACKEND_ROOT) not in sys.path:
    sys.path.insert(0, str(BACKEND_ROOT))

from sqlalchemy import create_engine, inspect

from admin import migrate_federation_bridge as mig_wp5
from admin import migrate_media_assets as mig_wp3
from admin import migrate_spatiotemporal_norms as mig_wp4
from services.federation_bridge_service import (
    build_alignment_record,
    build_cross_link_record,
    is_publishable_to_neo4j,
    persist_bridge_records_to_pg,
    publish_verified_bridge_links_to_neo4j,
)
from services.knowledge_discovery.extraction.schema_extractor import validate_atomic_ontology_schema
from services.media_service import MediaService, persist_media_assets_to_pg
from services.scope_contract import CODE_KB_ACCESS_DENIED, CODE_KB_CROSS_SCOPE, KnowledgeScopeError, resolve_federated_kb_scope
from services.spatiotemporal_normalizer import (
    NormalizerDictionaryPlugin,
    normalize_spatial,
    normalize_temporal,
    persist_spatiotemporal_norms_to_pg,
)
from services.vlm_media_aligner import (
    VisionModelRequiredError,
    align_figure_to_entities,
    build_alignment_messages,
    model_supports_vision,
)


class _DummySession:
    def __init__(self, log_list: list) -> None:
        self._log = log_list

    def __enter__(self):
        return self

    def __exit__(self, *args) -> None:
        return None

    def run(self, query: str, **kwargs) -> None:
        self._log.append({"query": query, "kwargs": kwargs})


class _DummyDriver:
    def __init__(self) -> None:
        self.runs: list = []

    def session(self) -> _DummySession:
        return _DummySession(self.runs)


class TestBatch2WP3WP4WP5(unittest.TestCase):
    def test_01_batch2_migrations_dry_run_migrate_rollback_sqlite(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            env_file = Path(tmpdir) / "isolated.env"
            env_file.write_text("", encoding="utf-8")
            prev_env = os.environ.get("GRAPHINSIGHT_BACKEND_ENV_FILE")
            prev_db_url = os.environ.get("ADMIN_DATABASE_URL")
            db_path = Path(tmpdir) / "wp3_wp5.db"
            sqlite_url = f"sqlite:///{db_path}"
            os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(env_file)
            os.environ["ADMIN_DATABASE_URL"] = sqlite_url
            try:
                engine = create_engine(sqlite_url)
                if engine.dialect.name != "sqlite":
                    raise RuntimeError("migration unit test must run on sqlite")
                with engine.begin() as conn:
                    conn.exec_driver_sql("CREATE TABLE knowledge_bases (kb_id VARCHAR(100) PRIMARY KEY, name TEXT)")

                mig_wp3.migrate(engine, dry_run=True)
                mig_wp4.migrate(engine, dry_run=True)
                mig_wp5.migrate(engine, dry_run=True)
                self.assertNotIn("kb_media_assets", inspect(engine).get_table_names())

                mig_wp3.migrate(engine, dry_run=False)
                mig_wp4.migrate(engine, dry_run=False)
                mig_wp5.migrate(engine, dry_run=False)
                tables = set(inspect(engine).get_table_names())
                self.assertTrue({
                    "kb_media_assets",
                    "kb_entity_media_links",
                    "kb_temporal_norms",
                    "kb_spatial_norms",
                    "kb_entity_alignments",
                    "kb_cross_links",
                }.issubset(tables))
                self.assertIn("normalizer_plugin_json", {c["name"] for c in inspect(engine).get_columns("knowledge_bases")})

                mig_wp5.rollback(engine, dry_run=False)
                mig_wp4.rollback(engine, dry_run=False)
                mig_wp3.rollback(engine, dry_run=False)
                self.assertNotIn("kb_media_assets", inspect(engine).get_table_names())
                self.assertNotIn("kb_cross_links", inspect(engine).get_table_names())
            finally:
                if prev_env is None:
                    os.environ.pop("GRAPHINSIGHT_BACKEND_ENV_FILE", None)
                else:
                    os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = prev_env
                if prev_db_url is None:
                    os.environ.pop("ADMIN_DATABASE_URL", None)
                else:
                    os.environ["ADMIN_DATABASE_URL"] = prev_db_url

    def test_02_wp3_vlm_text_routing_guard_and_160_thumbnail_cache(self) -> None:
        # Text-only models must strictly block image_url
        text_cfg = {"model": "qwen-flash"}
        vlm_cfg = {"model": "qwen3-vl-32b"}
        self.assertFalse(model_supports_vision(text_cfg))
        self.assertTrue(model_supports_vision(vlm_cfg))

        with self.assertRaises(VisionModelRequiredError):
            build_alignment_messages(
                caption="Fig 1 Kiln cross section",
                adjacent_context="Kiln Drum A2 diagram",
                candidate_names=["Kiln Drum A2"],
                model_config=text_cfg,
                image_data_url="data:image/png;base64,iVBORw0KGgo=",
            )

        vlm_msgs = build_alignment_messages(
            caption="Fig 1 Kiln cross section",
            adjacent_context="Kiln Drum A2 diagram",
            candidate_names=["Kiln Drum A2"],
            model_config=vlm_cfg,
            image_data_url="data:image/png;base64,iVBORw0KGgo=",
        )
        self.assertIsInstance(vlm_msgs[0]["content"], list)
        self.assertEqual(vlm_msgs[0]["content"][0]["type"], "image_url")

        # Text-only alignment succeeds via captions without image_url
        fig = {
            "kb_id": "kb_ind",
            "media_id": "m1",
            "caption": "Fig 1: Kiln Drum A2 assembly",
            "adjacent_texts": ["Ceramic Shaft rotates inside"],
            "bbox": [10, 20, 300, 400],
        }
        links = align_figure_to_entities(
            fig,
            [
                {"entity_key": "k1", "name": "Kiln Drum A2"},
                {"entity_key": "k2", "name": "Ceramic Shaft"},
            ],
            model_config=text_cfg,
        )
        self.assertEqual(len(links), 2)
        self.assertEqual({l["basis"] for l in links}, {"caption_exact", "adjacent_context"})

        # 160x160 thumbnail cache + PG persistence (read-only source preserved)
        with tempfile.TemporaryDirectory() as tmpdir:
            src_dir = Path(tmpdir) / "readonly_src"
            media_dir = Path(tmpdir) / "storage"
            src_dir.mkdir()
            img_path = src_dir / "diagram.png"
            try:
                from PIL import Image
                Image.new("RGB", (640, 480), color=(40, 120, 80)).save(img_path)
            except Exception:
                img_path.write_bytes(b"PNGDATA")

            orig_mtime = img_path.stat().st_mtime_ns
            svc = MediaService()
            svc.media_dir = str(media_dir)
            asset = svc.register_readonly_media_file(
                img_path,
                kb_id="kb_ind",
                doc_id="doc_1",
                page_idx=2,
                caption="Fig 1",
            )
            self.assertEqual(img_path.stat().st_mtime_ns, orig_mtime)
            self.assertTrue((media_dir / asset["storage_key"]).exists())
            self.assertTrue((media_dir / asset["thumbnail_key"]).exists())

            engine = create_engine(f"sqlite:///{Path(tmpdir)/'media.db'}")
            mig_wp3.migrate(engine, dry_run=False)
            counts = persist_media_assets_to_pg(engine, assets=[asset], links=[links[0]])
            self.assertEqual(counts, {"assets": 1, "links": 1})

    def test_03_wp4_dual_domain_spatiotemporal_plugins_never_fabricate(self) -> None:
        # Domain A: European Industrial Revolution plugin (zero agriculture concepts)
        ind_plugin = NormalizerDictionaryPlugin.from_config({
            "temporal_periods": {
                "First Industrial Revolution": {"canonical": "1st Industrial Revolution", "calendar_system": "historical_period", "year_start": 1760, "year_end": 1840}
            },
            "temporal_tags": {"WinterQuarter": {"calendar_system": "fiscal_cycle", "tag": "Q4"}},
            "spatial_aliases": {"Manchester Cottonopolis": "Manchester"},
            "spatial_hierarchy": {
                "Manchester": {"parent_region": "Lancashire", "admin_level": "city", "coord_lat": 53.4808, "coord_lon": -2.2426, "coord_source": "gazetteer_v1"},
                "Unlocated Foundry": {"parent_region": "Unknown", "admin_level": "site"},
            },
        })
        t_ind = normalize_temporal("First Industrial Revolution WinterQuarter", plugin=ind_plugin, kb_id="kb_ind", target_id="ev1")
        self.assertEqual((t_ind["year_start"], t_ind["year_end"]), (1760, 1840))
        self.assertEqual(t_ind["period_label"], "1st Industrial Revolution")
        self.assertEqual(t_ind["domain_tags"]["tags"][0]["tag"], "Q4")

        s_located = normalize_spatial("Manchester Cottonopolis", plugin=ind_plugin, kb_id="kb_ind", target_id="ev1")
        self.assertEqual(s_located["canonical_name"], "Manchester")
        self.assertEqual(s_located["coord_source"], "gazetteer_v1")

        s_unlocated = normalize_spatial("Unlocated Foundry", plugin=ind_plugin, kb_id="kb_ind", target_id="ev2")
        self.assertIsNone(s_unlocated["coord_lat"])
        self.assertIsNone(s_unlocated["coord_lon"])

        # Domain B: Traditional calendar expression without Gregorian coercion
        cal_plugin = NormalizerDictionaryPlugin.from_config({
            "temporal_periods": {"元皇庆二年": {"canonical": "元·皇庆二年", "calendar_system": "era_reign", "year_start": 1313, "year_end": 1313}},
            "temporal_tags": {"清明": {"calendar_system": "solar_term", "phase": "spring"}},
            "spatial_aliases": {"东鲁": "山东"},
        })
        t_trad = normalize_temporal("元皇庆二年清明前后", plugin=cal_plugin, kb_id="kb_trad", target_id="ev9")
        self.assertEqual(t_trad["precision_level"], "period_range")
        self.assertEqual(t_trad["calendar_system"], "era_reign")
        self.assertNotIn("gregorian_month", t_trad)  # Never fabricates Gregorian day from solar term

        with tempfile.TemporaryDirectory() as tmpdir:
            engine = create_engine(f"sqlite:///{Path(tmpdir)/'st.db'}")
            mig_wp4.migrate(engine, dry_run=False)
            cnt = persist_spatiotemporal_norms_to_pg(engine, temporal_norms=[t_ind, t_trad], spatial_norms=[s_located, s_unlocated])
            self.assertEqual(cnt, {"temporal_norms": 2, "spatial_norms": 2})

    def test_04_wp5_federation_scope_and_origin_gate(self) -> None:
        # Normal KB cannot access multiple source_kb_ids
        with self.assertRaises(KnowledgeScopeError) as ctx:
            resolve_federated_kb_scope({"kb_id": "kb_a", "kb_kind": "standard", "source_kb_ids": ["kb_b"]}, ["kb_a", "kb_b"])
        self.assertEqual(ctx.exception.error_code, CODE_KB_CROSS_SCOPE)

        # Federation bridge requires grants on bridge + ALL source_kb_ids
        with self.assertRaises(KnowledgeScopeError) as ctx2:
            resolve_federated_kb_scope({"kb_id": "kb_bridge", "kb_kind": "federation_bridge", "source_kb_ids": ["kb_a", "kb_b"]}, ["kb_bridge", "kb_a"])
        self.assertEqual(ctx2.exception.error_code, CODE_KB_ACCESS_DENIED)

        allowed = resolve_federated_kb_scope({"kb_id": "kb_bridge", "kb_kind": "federation_bridge", "source_kb_ids": ["kb_a", "kb_b"]}, ["kb_bridge", "kb_a", "kb_b"])
        self.assertEqual(allowed, ["kb_bridge", "kb_a", "kb_b"])

        # Bridge ontology validation + model_candidate blocked from Neo4j
        onto = validate_atomic_ontology_schema({
            "entity_types": ["Concept", "Device"],
            "predicate_rules": {"RELATED_TO": {"subject_types": ["Concept", "Device"], "object_types": ["Concept", "Device"]}},
        })
        l_cand = build_cross_link_record(
            bridge_kb_id="kb_bridge",
            source_kb_id="kb_a",
            source_entity_key="ek_1",
            predicate="RELATED_TO",
            target_kb_id="kb_b",
            target_entity_key="ek_2",
            origin="model_candidate",
            ontology=onto,
        )
        l_curated = build_cross_link_record(
            bridge_kb_id="kb_bridge",
            source_kb_id="kb_a",
            source_entity_key="ek_1",
            predicate="RELATED_TO",
            target_kb_id="kb_b",
            target_entity_key="ek_2",
            origin="human_curated",
            ontology=onto,
        )
        self.assertFalse(is_publishable_to_neo4j(l_cand))
        self.assertTrue(is_publishable_to_neo4j(l_curated))

        driver = _DummyDriver()
        pub_res = publish_verified_bridge_links_to_neo4j(driver, bridge_kb_id="kb_bridge", cross_links=[l_cand, l_curated])
        self.assertEqual(pub_res, {"published": 1, "blocked_unverified": 1})
        self.assertEqual(len(driver.runs), 1)
        published_rows = driver.runs[0]["kwargs"]["rows"]
        self.assertEqual(len(published_rows), 1)
        self.assertEqual(published_rows[0]["origin"], "human_curated")

        align = build_alignment_record(
            bridge_kb_id="kb_bridge",
            source_kb_id="kb_a",
            source_entity_key="ek_1",
            target_kb_id="kb_b",
            target_entity_key="ek_2",
            origin="authoritative",
        )
        with tempfile.TemporaryDirectory() as tmpdir:
            engine = create_engine(f"sqlite:///{Path(tmpdir)/'fed.db'}")
            mig_wp5.migrate(engine, dry_run=False)
            res = persist_bridge_records_to_pg(engine, alignments=[align], cross_links=[l_cand, l_curated])
            self.assertEqual(res, {"alignments": 1, "cross_links": 2})


if __name__ == "__main__":
    unittest.main(verbosity=2)
