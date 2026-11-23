# Stage 9 Step 9B (`GI-WO-055.01..03`) Read Gates, §P4 Source-Attribution Projection & Quality Baseline Implementation Delivery

- **Generated UTC**: `2026-11-22T17:49:03Z`
- **Author Identity**: `gi_operator (antigravity:d87734f5-a228-4242-be8d-6939558b48fa)`
- **Isolated Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (detached HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `git status --porcelain` entries: `130` vs `$WT8` frozen `117`, **`0` schema migrations added**)
- **Contract V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_V2_20261122.md` (`24043` B, SHA-256 `0bc6998f6240a034789967f1ebacb958535ccec7419d3177028577b836247d10`)
- **Review V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_REVIEW_V2_20261122.md` (`6632` B, SHA-256 `87a597b612a656f157158b7ba3e4715e572afd7db2269b077ecdce83f0ed1568`)
- **Evidence Manifest**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi055-author-evidence-20261122/MANIFEST.json` (`14433` B, SHA-256 `1e307fed73ac3441a6028170c427b7b1c3cc85fb360d698058c749eb6b43d695`)

---

## 1. Stage 9 Code & Test Deliverables (`$WT9`, `15` Files)

| File | Change | Bytes | SHA-256 |
|---|---|---:|---|
| `backend/services/read_snapshot.py` | added | 21141 | `3ee01ddce496a04cd7e6ddbc46d087731d123ea8bc4c7d69d867042ee8fe757c` |
| `backend/services/graph_source_projection.py` | added | 12387 | `df64f208494f6134eeb4d412a3d935bc417d0d3f7b2dc3f39a472bafb92c6fb8` |
| `backend/services/retrieval_orchestrator.py` | modified | 46175 | `b7423ec2c19111dc333ca1c38520b62639ee8bdd20c1a327879acf6b4689d1f4` |
| `backend/services/doc_qa_service.py` | modified | 61850 | `3384157a01897e107152c974a678b02a7f6d9219a1e47af9a82a69bf436a7993` |
| `backend/services/quality_evaluator.py` | added | 24677 | `36eebe3132fe82c37c29f24948efc074676f92d0f55bc3e99fe25b3a9f0f7804` |
| `backend/tests/check_read_gates_and_projection_unit.py` | added | 29395 | `013a60f664448dc6c38c6aa43545c146950c5d7dfbfdaaabff91c1b057dca09e` |
| `backend/tests/check_quality_baseline_unit.py` | added | 15656 | `cfd2b471c1b6b4a61f073868cef83a4699d86eb10dd28f59369ff18e4dfa8b5c` |
| `go-backend/internal/adminstore/read_snapshot.go` | added | 18066 | `c2508168d115eeb152fa462f6962d2bdebe221d083a8f683bd65dbe915a2541d` |
| `go-backend/internal/graph/types.go` | modified | 7927 | `6119a2b6eccbb1b33ab99b7b508d6f67407296b50ee736c68bc3a2f26bf33c58` |
| `go-backend/internal/graph/source_projection.go` | added | 16856 | `9b735506f01326c64f0c1a9d136f62e8839685618d421f5739a83c53654ccead` |
| `go-backend/internal/graph/source_projection_test.go` | modified | 7489 | `8ad0cb1b2d98d816bb49366704254227eb57251c70d331816fbadacd71804dde` |
| `go-backend/internal/httpserver/graph_read_gate.go` | added | 3477 | `6e0e36d8b5bf63fc9f0bde0d63d742d3d5beee7eb68047ab5e4dd6841d5243a5` |
| `go-backend/internal/httpserver/handlers.go` | modified | 83888 | `a77638a2f56e2d013b86e89b59b3a37f90fbffed9673fc2293e17246b94f2721` |
| `go-backend/internal/httpserver/graph_read_gate_test.go` | added | 11023 | `f7163b65161360f83744477f529aff9fdaabf5a410812709112df3d36182fdce` |
| `go-backend/internal/httpserver/read_gates_l2_realpg_test.go` | added | 17434 | `ebc1600f0f6d10c228d76143b1a991e069ccfbff793a838b21745414d5d97e56` |

---

## 2. Implemented Capabilities & Review V2 Guardrail Adherence

1. **Cross-Runtime `ReadSnapshot` & Pin Blocking (`backend/services/read_snapshot.py`, `go-backend/internal/adminstore/read_snapshot.go`)**:
   - Opens pin-protected `ReadSnapshot` in strict `§P1a` lock order (`admin_users` -> `knowledge_base_documents` -> `document_publications` -> `publication_manifests` -> `publication_reader_pins`) with PG16 `clock_timestamp()` TTL and `FOR UPDATE` locking.
   - Reads committed `publication_manifests.chunk_revision_set_json` (falling back to `chunk_revisions` only when manifest JSON is empty) so uncommitted `g+1` staging revision bumps never leak into active `g` snapshots.
   - Blocks GC on active pins (`ACTIVE_READER_PIN`) and immediately releases pins on `close_read_snapshot` / `CloseReadSnapshot`.
   - `verify_read_snapshot_active` / `VerifyReadSnapshotActive` fail closed on `auth_version` bump (`401 TOKEN_REVOKED` / `AuthorizationRevokedError`), `delete_epoch` / `deleted_at` tombstone (`404 KB_NOT_FOUND` / `DocumentTombstonedError`), or pin expiry/release (`503 SNAPSHOT_EXPIRED` / `SnapshotExpiredError`).

2. **Cross-Runtime Source-Attribution Projection (§P4, `F-P06-01..06`, `backend/services/graph_source_projection.py`, `go-backend/internal/graph/types.go`, `source_projection.go`)**:
   - Ignores untrusted global cache fields (`global_name`, `global_type`, `global_summary`, `global_labels`, unattributed `Properties`).
   - Retains only `SourceFact` entries whose `(kb_id, document_id, generation)` matches the active `ReadSnapshot`, deterministically tie-breaks scalars by UTF-8 byte order `(document_id, generation, source_fact_id)`, unions & sorts multi-value fields, hides 0-source entities/relations, and recomputes `ProjectGraphSchema` counts strictly from surviving elements.
   - Byte-identical parity across Go and Python verified across the 6-branch matrix and 3 reversed input orderings.

3. **Go Graph Read Gate Wiring (`go-backend/internal/httpserver/graph_read_gate.go`, `handlers.go`, `NOTE-9A-V2-01`)**:
   - Keeps the 12-method `graphService` interface untouched and wires variadic `snapshotStores ...adminReadSnapshotStore` via `asAdminReadSnapshotStore(adminStore)` plus `attributedGraphReadService`.
   - Gates `/api/graph/schema`, `/api/expand` (including dangling-edge pruning and stats recomputation), and `/api/node/{id}` (`NOTE-9A-V2-01`: verifies active snapshot even on `graph.ErrNodeNotFound` so revoked/expired snapshots return `401 TOKEN_REVOKED` / `503 SNAPSHOT_EXPIRED` before `404 NODE_NOT_FOUND`, avoiding existence-oracle leakage).
   - Fails closed with `503 GRAPH_ATTRIBUTION_UNAVAILABLE` if `snapshotStore != nil`, `len(AllowedDocs) > 0`, and `graphSvc` lacks `attributedGraphReadService` (returning empty `GraphSchemaResponse` when `len(AllowedDocs) == 0`).

4. **Python Retrieval & DocQA Gates (`backend/services/retrieval_orchestrator.py`, `backend/services/doc_qa_service.py`, `NOTE-9A-V2-01`)**:
   - Preserves `check_runtime_config_boundary_unit.py` (no `admin.services.config_service` / `admin.database.SessionLocal` imports) and backward-compatible mock signatures when `read_snapshot is None`.
   - Runs `filter_candidates_by_read_snapshot` pre-fusion, pre-`rerank_service.rerank`, pre-`[:top_k]`, and post-rerank, enforcing strict `chunk_revisions` matching (`None` / stale `r1` dropped) and recomputing `entity_names` cleanly from projected `graph_entities`.
   - Runs `filter_history_by_read_snapshot` BEFORE `_normalize_conversation_history`, enforces active-snapshot checkpoints pre-early-returns (`skipped_no_citations`, `skipped_llm_not_configured`), pre-LLM, and pre-return (including fallback paths), serializes ONLY projected `graph_entities`/`graph_relations` into LLM `context_blocks` (`NOTE-9A-V2-01`), and re-raises fatal authz/snapshot/delegation errors uncaught out of all `except Exception` handlers in `answer`, `deep_research`, `_decompose_question`, `_request_llm_json`, and `diagnose`.

5. **4-Dimension Citation Verifier & Fixed 6-Question Quality Baseline (`backend/services/quality_evaluator.py`)**:
   - Implements `verify_citation_dimensions` (`resource_exists`, `version_matches`, `authorized`, `evidence_supported`, `citation_valid`, `reasons`), `score_citation_batch`, and `evaluate_fixed_quality_suite` with `threshold_signoff_status: "UNSIGNED_NOT_CLAIMED_PASSED"` and `unverified_dimensions: ["signed_corpus_thresholds", "live_llm_evaluation", "latency_cost_slo"]`, retaining all failing cases in denominator.

---

## 3. Verification Summary (All Executed Post-Final Edit)

| Verification Suite | Result | Evidence Artifact |
|---|---|---|
| Python Offline Suites (`11` suites incl. `run_migration_rollback_smoke.py` `13/13`, `check_read_gates_and_projection_unit.py` + Go<->Python `F-P06` parity, `check_quality_baseline_unit.py`, `check_retrieval_orchestrator_unit.py`, `check_runtime_config_boundary_unit.py`, `check_internal_delegation_unit.py`, `check_publication_and_gc_unit.py`, `check_m5_build_graph_revision.py` `23/23`, `check_job_fencing_unit.py`, `check_job_worker_unit.py`, `check_document_registry_tombstone_unit.py`) | **PASS** (`STAGE9_PYTHON_OFFLINE_ALL_PASS`, `EXIT=0`) | `stage9_python_offline.log` |
| `backend/tests/run_unified_boundary_guards.py` | **`SUMMARY total=30 failed=1`** (ONLY pre-existing `main HEAD` `[FAIL] migration_cleanup`; all `29` remaining cases `[OK]`) | `stage9_unified_boundary_guards.log` |
| Stage 9 AST Isolation Selfcheck | **PASS** (`STAGE9_AST_CHECK db_findings=0 real_findings=0 details=[]`) | `stage9_ast_selfcheck.log` |
| Go Offline `-race` Suite (`go test -race -count=1 ./...`) | **PASS** (all test packages `ok`, `0` fail, `0` data race) | `stage9_go_offline_race.log` |
| Frontend Offline & Triple Typecheck (`identity-client-offline.test.cjs` `11/11`, `retrieval-mode-cas-offline.test.cjs` `5/5`, `tsc -p tsconfig.json`, `tsconfig.app.json`, `tsconfig.node.json` `--noEmit --incremental false`) | **PASS** (`FRONTEND_ALL_OK`, `0` TS errors) | `stage9_frontend_offline_and_tsc.log` |
| Disposable `postgres:16-alpine` Part A (Stage 4–8 PG16 idempotent migrate/rollback/re-migrate, `m5a_schema_check.py chunk_revisions`, ALL `7/7` Real-PG Go `-race` L2 suites + `TestLiveRaceHTTPGraphGatewayRealPG`) | **PASS** (`PASS=8 SKIP=0 FAIL=0`, `PG16_PART_A_ALL_PASS`) | `stage9_pg16_partA.log` |
| Disposable `postgres:16-alpine` Part B (`OV9-01..02` `ACTIVE_READER_PIN` GC block/release, `clock_timestamp()` expiry, `auth_version` & `delete_epoch` uncaught out of `DocQAService`, live compiled `-race` `cmd/api` gateway `503 DATABASE_UNAVAILABLE` / `401 TOKEN_REVOKED`, `LIVE_RACE_STDERR_BYTES=0`, `0` `DATA RACE`) | **PASS** (`PG16_PART_B_EVID_ALL_PASS`) | `stage9_pg16_partB.log` |
| Hygiene & Parity Audit | **PASS** (`wt8_status_count=117`, `wt9_status_count=130`, `main_repo_code_dirty=''`, `frozen_mismatch_count=0` (`9/9`), `docker_gi0_count=0`, `tmp_gi055_count=0`, `lingering_proc_count=0`) | `stage9_hygiene_and_parity.log` |

### Evidence Log Digests

| Filename | Bytes | SHA-256 |
|---|---:|---|
| `stage9_python_offline.log` | 30291 | `bdcd2601a51af5a3169d7407ab3b9f9995849e9136252b782753f4ed8f3c69b1` |
| `stage9_unified_boundary_guards.log` | 76054 | `6a8248af7480d70bc2de550cd4e95f21bc1489de2c4eb566f18bc61577459ec2` |
| `stage9_ast_selfcheck.log` | 58 | `6ce9d7d1380faaba1e92a0808eea3c047d1ae2a267f64d0205aed2e1e4833f35` |
| `stage9_go_offline_race.log` | 662 | `4f8f8c2ebc3b8adfde7e37d0827d5080e76f12b0fd10cd4720b0696635c37d82` |
| `stage9_frontend_offline_and_tsc.log` | 4151 | `7e9c2aa888248019577c9cf1afa4477c6bfa5d14c892fc21e6cdd4d34fbccd4f` |
| `stage9_pg16_partA.log` | 499 | `ef4887b2be94d479ffe3a4fe1198c9bd5862962627a0b4c371a5dc009ada7341` |
| `stage9_pg16_partB.log` | 188 | `f17b87e30844902978b22514ba4089eb760d29890d3344aa93190ecf36532fc6` |
| `stage9_hygiene_and_parity.log` | 150 | `b8cbfb8e35be8d4a38de439d5fc594d96754852bf26a3e8698dd84b70cd1e458` |

---

## 4. Explicit `NOT_PROVED` Boundary (§7)

1. Live external Neo4j / Milvus / LLM vendor service calls (Stage 9 verifies Go HTTP routes via attributed/stub graphService backed by real PG16 ReadSnapshot + cross-runtime projection parity + Python RetrievalOrchestrator/DocQAService with injectable stores).
2. Formal C-CAP (N-030.02: frozen SLA/TTL/clock-tolerance signoff) and C-QUALITY (N-030.03: formal corpus/threshold signoff) owner receipts (threshold_signoff_status reported explicitly as UNSIGNED_NOT_CLAIMED_PASSED).
3. GI-WO-060.01..06 (persistent generations + stream_events replay, stale-lease supervisor takeover & SSE mid-stream revocation cutoff) and GI-WO-070.02 (business audit fail-closed).
4. Offline-skipped TestP6* (GI_P6_PG_DSN unset), pre-existing main HEAD CASE migration_cleanup, and section 7.3 production closure.
