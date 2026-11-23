# Stage 9 Independent QA Report — `GI-WO-055.01`..`GI-WO-055.03` (Read Gates, Source-Attribution Projection & Quality Baseline)

- **Verdict**: `PASS_BOUNDED_STAGE9_055_READ_GATES_PROJECTION`
- **Role**: Independent QA Subagent (`gi_independent_qa`)
- **Timestamp (UTC)**: `2026-11-22T18:11:00Z`
- **Isolated Target Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `130` `git status --porcelain=v1` entries)
- **QA Evidence Directory (`$QA9`)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi055-qa-evidence-20261122/`
- **QA Manifest**: `$QA9/QA_MANIFEST.json` (`2591` bytes, SHA-256 `a56b9dc16c368de8cc7b1775d6f9b00666fe54d43be48d7e35daa90a5671a226`, `15/15` verified entries)

---

## 1. Authoritative Input Bindings & Worktree Integrity

All authoritative bindings, Stage 9 deliverables, frozen parity invariants, and worktree isolation boundaries were verified cleanly before and after live test execution:

| Artifact | Bytes | SHA-256 | Result |
|---|---:|---|---|
| `GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_V2_20261122.md` | `24043` | `0bc6998f6240a034789967f1ebacb958535ccec7419d3177028577b836247d10` | VERIFIED |
| `GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_REVIEW_V2_20261122.md` | `6632` | `87a597b612a656f157158b7ba3e4715e572afd7db2269b077ecdce83f0ed1568` | VERIFIED |
| `GI055_READ_GATES_AND_PROJECTION_IMPLEMENTATION_DELIVERY.md` | `12215` | `8d10f85a54f75aa6fc8c30828e9b7351ee36a8e821917c47c8dd5dd550249278` | VERIFIED |
| `gi055-author-evidence-20261122/MANIFEST.json` | `14433` | `1e307fed73ac3441a6028170c427b7b1c3cc85fb360d698058c749eb6b43d695` | VERIFIED (`34/34`) |

- **Manifest & Delta Integrity**: Recomputed byte sizes and SHA-256 digests across all `34/34` author manifest entries (`2` contract inputs, `15` Stage 9 deliverables, `9` Stage 2–4 frozen files matching byte-for-byte between `$WT8` and `$WT9`, `8` author logs) with `0` mismatches (`integrity-verification.json`, re-checked in `qa-cleanup-proof.json`).
- **Stage 9 Diff Scope**: `$WT9` vs `$WT8` diff comprises exactly `15` changed/added files and `0` new DB schema migrations (`schema_migrations_added_count=0`).
- **Worktree & Main Repo Isolation**: `wt9=130`, `wt8=117`, `wt7=107`, `wt6=98`, `wt5=88`, `wt4=52`, `wt3=38`, `main_code_dirs_status=""` (`0` dirty entries in main `go-backend/`, `backend/`, `frontend/`).

---

## 2. Independent Verification Results (`OV9-01` .. `OV9-07` & Probes `R1`..`R6`)

### 2.1 Offline Regression, AST Isolation & Boundary Guards (`OV9-07`, `R6`)
- **Go Offline `-race` Suite** (`qa-go-test-race-offline.log`): `env -u DATABASE_URL ... go test -v -race -count=1 ./...` exited `0`: `8` packages `ok`, `4` `[no test files]`, `347` top-level `--- PASS:` (`1107` total `PASS` lines including subtests), `20` `SKIP` (`8` Real-PG L2 suites run separately in §2.2 + `12` `TestP6*` requiring `GI_P6_PG_DSN`), `0` failures, `0` `WARNING: DATA RACE`.
- **Frontend Offline & Triple `tsc`** (`qa-frontend-offline-and-tsc.log`): `identity-client-offline.test.cjs` `11/11` pass (`EXIT=0`), `retrieval-mode-cas-offline.test.cjs` `5/5` pass (`EXIT=0`), `tsc -p tsconfig.json`, `tsconfig.app.json`, and `tsconfig.node.json` (`--noEmit --incremental false`) all exited `0`; `tsconfig.*.tsbuildinfo` mtimes preserved (`Nov 22 16:35`).
- **Python Offline Units & Rollback Smoke (`11/11` scripts)** (`qa-python-offline-units-and-smoke.log`): All `11` scripts exited `0`, including:
  - `tests/run_migration_rollback_smoke.py`: `SUMMARY total=13 failed=0` (`13/13`)
  - `tests/check_read_gates_and_projection_unit.py`: `READ_GATES_AND_PROJECTION_UNIT_OK`
  - `tests/check_quality_baseline_unit.py`: `QUALITY_BASELINE_UNIT_OK`
  - `tests/check_m5_build_graph_revision.py`: `passed=23 failed=0`
  - Plus `check_retrieval_orchestrator_unit.py`, `check_runtime_config_boundary_unit.py`, `check_internal_delegation_unit.py`, `check_publication_and_gc_unit.py`, `check_job_fencing_unit.py`, `check_job_worker_unit.py`, `check_document_registry_tombstone_unit.py` (all `*_OK`).
- **Stage 9 AST Isolation Selfcheck** (`qa-python-stage9-ast-selfcheck.log`): `files=7 test_files=2 db_findings=0 real_findings=0 port_findings=0`.
- **Unified Boundary Guards vs `main HEAD`** (`qa-python-unified-boundary-guards.log`, `qa-main-head-migration-cleanup-direct.log`): `$WT9` ran `SUMMARY total=30 failed=1` (`29/30` `[OK]`, ONLY `[FAIL] migration_cleanup exit=1`); direct execution on `main HEAD` reproduced identical pre-existing `check_test_stack_reindex.py` / `check_test_stack_services.py` errors (`MAIN_DIRECT_MC_EXIT=1`).
- **Probe `R6` (`ADV-9A-01`)**: AST import inspection confirmed `retrieval_orchestrator.py` and `doc_qa_service.py` do NOT import `admin.services.config_service` or `admin.database.SessionLocal` directly; `DocQAService.answer(..., read_snapshot=None)` preserves legacy `retrieval_orchestrator.retrieve` signature without injecting a `read_snapshot` kwarg.

### 2.2 Disposable `postgres:16-alpine` Migrations, Schema Check & All `8` Go `-race` L2 Tests (`OV9-06`)
- **PG16 Migrations & Schema Validation** (`qa-pg16-migrations-and-schema.log`): Against fresh isolated `postgres:16-alpine` database `qa_mig_db` (`GRAPHINSIGHT_BACKEND_ENV_FILE=/dev/null`), ran `migrate_add_auth_version.py`, `migrate_add_job_auth_version.py`, `migrate_document_upload_staging.py`, `migrate_job_fencing_epoch.py`, `migrate_publication_and_gc.py`, and `migrate_chunk_revisions.py`, verified `admin/m5a_schema_check.py chunk_revisions` (`✓ schema structure validation passed`), and executed full rollback + re-migrate cycle of `migrate_publication_and_gc.py` (`PG16_MIGRATIONS_AND_SCHEMA_OK`, exit `0`).
- **All `7/7` Real-PG Go `-race` L2 Suites + Live HTTP Gateway (`8` Tests Total)** (`qa-l2-real-pg-all8.log`): Executed each test against its own isolated PG16 database under `-race -count=1`:
  - `TestAuthVersionL2RealPG` (`22.44s`), `TestDocumentLifecycleL2RealPG` (`3.37s`), `TestInternalDelegationL2RealPG` (`0.19s`), `TestRetrievalModeL2RealPG` (`0.29s`), `TestJobFencingL2RealPG` (`0.25s`), `TestPublicationAndGCL2RealPG` (`0.25s`), `TestReadGatesAndProjectionL2RealPG` (`0.21s`), `TestLiveRaceHTTPGraphGatewayRealPG` (`0.27s`)
  - Result: **`PASS=8 SKIP=0 FAIL=0`**, `0` `WARNING: DATA RACE`.

### 2.3 Adversarial Live Probes (`R1`–`R5`, `OV9-01`..`OV9-06`) on PG16 + Live `-race` `cmd/api` Gateway
Recorded in `$QA9/qa-live-read-gates-probes.json` (`QA9_LIVE_PROBES_ALL_OK`), `$QA9/qa-go-gateway.stdout`, and `$QA9/qa-go-gateway.stderr` (`0` bytes, `GW_EXIT=0`, `0` `DATA RACE`):
- **`R1` (`OV9-01` & `BLOCKER-9A-03`)**: Real PG16 `open_read_snapshot` pinned published `doc-pub` (`gen=2`, `vector_status='skipped'`, `chunk_revisions={"c-pub-1": 2}`), excluded `staging`/`deleted`/`retired`; historical `retired` replay blocked `claim_manifest_for_gc` (`ACTIVE_READER_PIN`) until `close_read_snapshot` released the pin allowing GC (`claimed=true`); `cleaning`/`purged`/cross-KB manifests failed with `SNAPSHOT_MANIFEST_INVALID` and `0` leftover pins; empty KB returned valid empty snapshot; `require_auth_version=True` missing operator/av rejected (`AuthorizationRevokedError`) while `require_auth_version=False, expected_auth_version=None` succeeded checking `is_active=True`. Live compiled `-race` `cmd/api` served `/health` (`200`, `enforce_business_api=true`), `/api/knowledge-bases` (`200` scoped only to `kb-qa-r1`), `/api/graph/schema?kb_id=kb-qa-r1` (`503 DATABASE_UNAVAILABLE` fail-closed without Neo4j), and rejected `auth_version`-bumped JWTs with `401 TOKEN_REVOKED` on both `/api/knowledge-bases` and `/api/graph/schema`.
- **`R2` (`OV9-02` & `BLOCKER-9A-02`)**: PG16 `clock_timestamp()` expired pin raised `SnapshotExpiredError`; deleted pin row raised `SnapshotPinLostError`; `auth_version` bump before `skipped_llm_not_configured` raised `AuthorizationRevokedError` uncaught from both `DocQAService.answer` and `DocQAService.deep_research`; mid-LLM document tombstone during failing `_client` raised `DocumentTombstonedError` uncaught through `except Exception` fallback in both `answer` and `deep_research`; staging-only candidate drop produced `skipped_no_citations`.
- **`R3` (`OV9-03`, `F-P06-01..06`)**: Cross-runtime Go `TestSourceProjectionSixBranchParityJSON` vs Python `graph_source_projection` (`project_graph_entities`, `project_graph_relations`, `project_graph_schema`) produced identical outputs across all `6` branches (`1_b_unpublished`, `2_b_revoked`, `3_b_deleted`, `4_b_failed`, `5_both_readable`, `6_none_readable`) and `3` permutations with poisoned global cache (`POISON_GLOBAL`/`B_ONLY`/`SECRET1` excluded, `doc-10 < doc-20` winning `BetaEntity`, canonical deduped labels `["LabelA", "LabelZ", "Shared"]`, dangling edges dropped, branch 6 zeroed).
- **`R4` (`OV9-04`, `GI-WO-055.02`, `F-Q02-01`)**: `RetrievalOrchestrator._retrieve_with_mode` ran `filter_candidates_by_read_snapshot` BEFORE fusion and `rerank` (`rerank` observed only `["VALUE_NEW"]`), dropping `staging`, unversioned `None`, stale `r1`, cross-KB, and `deleted` hits and recomputing `entity_names=["CLEAN_ENT"]`; `verify_citation_dimensions` and `score_citation_batch` (`total=6`, `valid_rate=0.1667`) cleanly distinguished all `4` boolean dimensions and rejected stale `r1`, unsupported URL-only claims, unattributed `graph_relations`, unauthorized KBs, and deleted docs.
- **`R5` (`OV9-05`, `F-Q01-01`)**: Fixed 6-question suite (`q1..q6`) passed `6/6` (`threshold_signoff_status="UNSIGNED_NOT_CLAIMED_PASSED"`, `unverified_dimensions=["signed_corpus_thresholds", "live_llm_evaluation", "latency_cost_slo"]`); `filter_history_by_read_snapshot` excluded revoked `q4` turn pre-normalization; synthetic `q1` failure preserved full denominator (`cases_total=6`, `cases_passed=5`).

---

## 3. Explicit `NOT_PROVED` Perimeter & Bounded Disclosure

1. Live external Neo4j / Milvus / LLM vendor service calls (Go HTTP routes verified via attributed/mock `graphService` backed by real PG16 `ReadSnapshot` + live `-race` `cmd/api` fail-closed/RBAC/authz checks + cross-runtime projection parity + Python `RetrievalOrchestrator`/`DocQAService` injectable stores).
2. Formal `C-CAP` (`N-030.02`: frozen SLA/TTL/clock-tolerance signoff) and `C-QUALITY` (`N-030.03`: formal corpus/threshold signoff) owner receipts (`threshold_signoff_status="UNSIGNED_NOT_CLAIMED_PASSED"`).
3. `GI-WO-060.01..06` (persistent `generations` + `stream_events` replay, stale-lease supervisor takeover & SSE mid-stream revocation cutoff) and `GI-WO-070.02` (business audit fail-closed).
4. Offline-skipped `TestP6*` (`12` tests skipped because `GI_P6_PG_DSN` unset), pre-existing `main HEAD` `CASE migration_cleanup` failure (`check_test_stack_reindex.py`, `check_test_stack_services.py`), and §7.3 production closure.

---

## 4. Hygiene & Post-Cleanup Proof

- `$QA9/qa-cleanup-proof.json` verified `ok: true`: `0` `gi0*` Docker containers, `0` `gi0*` Docker networks, `0` `/tmp/gi055*` leftover files, `0` lingering `gi055`/`cmd/api` processes, `0` static secret findings across `$QA9`, `34/34` author manifest items intact (`0` errors), and clean git isolation (`main_code_entries=0`, `wt9=130`).
- `$QA9/QA_MANIFEST.json` verified `15/15` entries (`sha256` + `bytes`).
