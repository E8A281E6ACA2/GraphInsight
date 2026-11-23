# Stage 9 Step 9D Independent Non-Author Code, Test & Evidence Review (`GI-WO-055.01`..`GI-WO-055.03`)

- **Review ID**: `GI055_READ_GATES_AND_PROJECTION_INDEPENDENT_REVIEW`
- **Reviewer Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Target Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `130` git status entries vs `$WT8`'s `117`)
- **Review Date (UTC)**: `2026-11-22`
- **Verdict**: **`ACCEPT_BOUNDED_STAGE9_055_READ_GATES_PROJECTION`**

---

## 1. Authoritative Input, Lineage & Integrity Bindings (Verified on Disk)

All Stage 9 contract, pre-code review, author delivery, author manifest, independent QA report, QA manifest, and QA proof artifacts match disk byte counts and SHA-256 digests (`0` mismatches, `0` `/root*` identity strings):

| Artifact | Bytes | Lines | SHA-256 | Role / Provenance |
|---|---:|---:|---|---|
| `GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_V2_20261122.md` | `24043` | `161` | `0bc6998f6240a034789967f1ebacb958535ccec7419d3177028577b836247d10` | Accepted Stage 9 V2 contract |
| `GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_REVIEW_V2_20261122.md` | `6632` | `43` | `87a597b612a656f157158b7ba3e4715e572afd7db2269b077ecdce83f0ed1568` | Pre-code V2 non-author review (`ACCEPT`) |
| `GI055_READ_GATES_AND_PROJECTION_IMPLEMENTATION_DELIVERY.md` | `12215` | `95` | `8d10f85a54f75aa6fc8c30828e9b7351ee36a8e821917c47c8dd5dd550249278` | Author delivery (`gi_operator`) |
| `gi055-author-evidence-20261122/MANIFEST.json` | `14433` | `262` | `1e307fed73ac3441a6028170c427b7b1c3cc85fb360d698058c749eb6b43d695` | `25` file/log entries + `9` frozen parity verified (`0` mismatches); `author_identity`: `gi_operator (antigravity:d87734f5-a228-4242-be8d-6939558b48fa)` |
| `GI055_READ_GATES_AND_PROJECTION_INDEPENDENT_QA.md` | `11312` | `72` | `c7910f8d351d9192ebba1d1994d282412ebd603e99749de3febd5e0b00c9c897` | Independent QA report (`PASS_BOUNDED_STAGE9_055_READ_GATES_PROJECTION`) |
| `gi055-qa-evidence-20261122/QA_MANIFEST.json` | `2591` | `82` | `a56b9dc16c368de8cc7b1775d6f9b00666fe54d43be48d7e35daa90a5671a226` | `15/15` QA evidence files verified (`0` mismatches) |
| `gi055-qa-evidence-20261122/qa-host-preflight.json` | `189` | `8` | `21b5e763fc7313c3c468e69718ffda7104b12b8d218dfe517f9669ed9af7336b` | `ok: true` |
| `gi055-qa-evidence-20261122/qa-cleanup-proof.json` | `393` | `14` | `8008b56acc49aa6aeb29f0a55d6c54f5be4a78a5b97d27adba3a4be2667dea11` | `ok: true`; `0` containers/networks/processes/`/tmp/gi055*` |
| `gi055-qa-evidence-20261122/qa-live-read-gates-probes.json` | `4165` | `178` | `a68d3c56a8202f690b978f13c777ca524a98107518e216d4163c21182a35fd51` | Live PG16 + `-race` gateway & Python probes `R1`..`R6` `ok: true` |

### Role & Worktree Isolation Verification
- **Role separation**: Author (`gi_operator`), Independent QA (`gi_independent_qa`), and Non-Author Reviewer (`gi_nonauthor_reviewer`) are cleanly separated; full scan across all `15` `$WT9` delta files, Author Delivery/Manifest, QA Report/Manifest, and `run_qa9_live_probes.py` found `0` `/root*` identity strings (`ROOT_IDENTITY_SCAN_HITS: []`).
- **Worktree & main repo isolation**: Main repo code directories (`backend`, `go-backend`, `frontend`, `scripts`, `deploy`) are clean (`[]`). `$WT8` (`117` entries) and prior worktrees `$WT3..$WT7` remain untouched; `$WT9` adds `0` DB schema migrations.
- **Stage 2-4 frozen file parity (`9/9`)**: All `9/9` frozen files match byte-for-byte between `$WT8` and `$WT9`:
  - `go-backend/internal/adminstore/config_offline_reader.go` (`04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`)
  - `go-backend/internal/adminstore/config_authz_facts.go` (`298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`)
  - `go-backend/internal/adminstore/retrieval_mode_cas.go` (`0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`)
  - `go-backend/internal/httpserver/retrieval_mode_input.go` (`22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748`)
  - `go-backend/internal/adminstore/client_test.go` (`db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed`)
  - `frontend/tests/identity-client-offline.test.cjs` (`98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940`)
  - `go-backend/internal/httpserver/admin_identity_contract_test.go` (`ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719`)
  - `go-backend/internal/adminstore/configs.go` (`dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216`)
  - `go-backend/internal/adminstore/rbac_seed.go` (`5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b`)

---

## 2. Exact `$WT9` vs `$WT8` Stage 9 Code & Test Delta (`15` Files)

| Change | Relative Path (`$WT9/...`) | Bytes | SHA-256 |
|---|---|---:|---|
| `MOD` | `backend/services/doc_qa_service.py` | `61850` | `3384157a01897e107152c974a678b02a7f6d9219a1e47af9a82a69bf436a7993` |
| `NEW` | `backend/services/graph_source_projection.py` | `12387` | `df64f208494f6134eeb4d412a3d935bc417d0d3f7b2dc3f39a472bafb92c6fb8` |
| `NEW` | `backend/services/quality_evaluator.py` | `24677` | `36eebe3132fe82c37c29f24948efc074676f92d0f55bc3e99fe25b3a9f0f7804` |
| `NEW` | `backend/services/read_snapshot.py` | `21141` | `3ee01ddce496a04cd7e6ddbc46d087731d123ea8bc4c7d69d867042ee8fe757c` |
| `MOD` | `backend/services/retrieval_orchestrator.py` | `46175` | `b7423ec2c19111dc333ca1c38520b62639ee8bdd20c1a327879acf6b4689d1f4` |
| `NEW` | `backend/tests/check_quality_baseline_unit.py` | `15656` | `cfd2b471c1b6b4a61f073868cef83a4699d86eb10dd28f59369ff18e4dfa8b5c` |
| `NEW` | `backend/tests/check_read_gates_and_projection_unit.py` | `29395` | `013a60f664448dc6c38c6aa43545c146950c5d7dfbfdaaabff91c1b057dca09e` |
| `NEW` | `go-backend/internal/adminstore/read_snapshot.go` | `18066` | `c2508168d115eeb152fa462f6962d2bdebe221d083a8f683bd65dbe915a2541d` |
| `NEW` | `go-backend/internal/graph/source_projection.go` | `16856` | `9b735506f01326c64f0c1a9d136f62e8839685618d421f5739a83c53654ccead` |
| `NEW` | `go-backend/internal/graph/source_projection_test.go` | `7489` | `8ad0cb1b2d98d816bb49366704254227eb57251c70d331816fbadacd71804dde` |
| `MOD` | `go-backend/internal/graph/types.go` | `7927` | `6119a2b6eccbb1b33ab99b7b508d6f67407296b50ee736c68bc3a2f26bf33c58` |
| `NEW` | `go-backend/internal/httpserver/graph_read_gate.go` | `3477` | `6e0e36d8b5bf63fc9f0bde0d63d742d3d5beee7eb68047ab5e4dd6841d5243a5` |
| `NEW` | `go-backend/internal/httpserver/graph_read_gate_test.go` | `11023` | `f7163b65161360f83744477f529aff9fdaabf5a410812709112df3d36182fdce` |
| `MOD` | `go-backend/internal/httpserver/handlers.go` | `83888` | `a77638a2f56e2d013b86e89b59b3a37f90fbffed9673fc2293e17246b94f2721` |
| `NEW` | `go-backend/internal/httpserver/read_gates_l2_realpg_test.go` | `17434` | `ebc1600f0f6d10c228d76143b1a991e069ccfbff793a838b21745414d5d97e56` |

---

## 3. Contract V2 Code & Test Compliance Audit (`§2`–`§6` + `NOTE-9A-V2-01`)

1. **`ReadSnapshot` & Reader Pin Lifecycle (§2 — Go & Python Verified)**:
   - Both `backend/services/read_snapshot.py` (`open_read_snapshot`, `verify_read_snapshot_active`, `close_read_snapshot`) and `go-backend/internal/adminstore/read_snapshot.go` (`OpenReadSnapshot`, `VerifyReadSnapshotActive`, `CloseReadSnapshot`) execute in strict `§P1a` lock order (`admin_users` -> `knowledge_base_documents` -> `document_publications` -> `publication_manifests` -> `publication_reader_pins`).
   - Principal/auth-version rules (`BLOCKER-9A-03`) match Contract V2 §2.1: `require_auth_version=True` rejects missing/invalid `operator_id` or `expected_auth_version` with `AuthorizationRevokedError`/`ErrAuthVersionRevoked`; when `operator_id` is supplied without `expected_auth_version` and `require_auth_version=False`, `is_active` is checked without comparing `auth_version == None`.
   - Default resolution excludes tombstoned documents (`deleted_at IS NOT NULL` or `LOWER(COALESCE(status,'active')) == 'deleted'`) and non-`'published'` manifests (`'staging'`, `'failed'`, `'cleaning'`, `'purged'`, `'retired'`), and returns a valid empty `ReadSnapshot` (`allowed_docs = {}`, `pin_ids = []`) when `0` documents match. Explicit `manifest_ids` replay allows only `'published'`/`'retired'` on active parent docs, rejecting `'cleaning'`/`'purged'`/deleted/out-of-scope with clean rollback (`0` leftover pins).
   - `VerifyReadSnapshotActive` / `verify_read_snapshot_active` re-checks `admin_users`, document tombstone/`delete_epoch`, and PG `clock_timestamp()` pin expiry/release state, failing the whole request with `401 TOKEN_REVOKED`, `404 KB_NOT_FOUND` (`DocumentTombstonedError`), or `503 SNAPSHOT_EXPIRED` (`SnapshotExpiredError` / `SnapshotPinLostError`) without `g+1` fallback.
2. **Cross-Runtime Source-Attributed Shared-Entity Projection (§3, `F-P06-01..06` Verified)**:
   - `go-backend/internal/graph/source_projection.go` (`ProjectEntities`, `ProjectRelations`, `ProjectGraphSchema`, `ProjectNodeDetail`, `ProjectExpandResponse`) and `backend/services/graph_source_projection.py` (`project_graph_entities`, `project_graph_relations`, `project_graph_schema`) ignore untrusted global cache fields (`global_name`, `global_type`, `global_summary`, `global_labels`, unattributed `Properties`), retain only `(kb_id, document_id, generation)` facts allowed by `ReadSnapshot`, tie-break deterministically by `(document_id, generation, source_fact_id)` UTF-8, sort/dedup multi-value fields canonically, hide `0`-fact nodes/edges, prune dangling edges, and recompute schema counts.
   - `check_read_gates_and_projection_unit.py` (`_verify_cross_runtime_f_p06_parity`) and `run_qa9_live_probes.py` (`r3_f_p06_6branch_go_py_parity`) prove exact Go<->Python JSON output parity across all 6 `F-P06` branches and 3 reversed input orderings.
3. **Go HTTP Graph Read Gates (§4 + `NOTE-9A-V2-01` Verified)**:
   - `go-backend/internal/httpserver/graph_service.go` keeps the 12-method `graphService` interface untouched; `registerNativeGraphRoutes` (`handlers.go:192`) accepts variadic `snapshotStores ...adminReadSnapshotStore` via `asAdminReadSnapshotStore(adminStore)` (`graph_read_gate.go`), preserving existing test signatures.
   - `/api/graph/schema` opens a `30s` `ReadSnapshot`, projects via optional `attributedGraphReadService` (`DiscoverAttributedSubgraph`), returns an empty schema on plain `graphService` when `len(snap.AllowedDocs) == 0`, and fails closed `503 GRAPH_ATTRIBUTION_UNAVAILABLE` when `len(snap.AllowedDocs) > 0` without attribution support (`0` fallback to unattributed `DiscoverSchema`).
   - `/api/expand` projects nodes/edges via `ProjectExpandResponse`, drops hidden nodes, strips dangling edges, and recomputes `Stats`. `/api/node/{id}` enforces `VerifyReadSnapshotActive` BEFORE returning `404 NODE_NOT_FOUND` on `graph.ErrNodeNotFound` (`handlers.go:402`, closing the `NOTE-9A-V2-01` existence oracle) and returns `404 NODE_NOT_FOUND` on hidden nodes. `vector_status='skipped'` does not block graph reads.
4. **Python Retrieval & DocQA Context Gates (§5 + `NOTE-9A-V2-01` Verified)**:
   - `RetrievalOrchestrator.filter_candidates_by_read_snapshot` (`retrieval_orchestrator.py`) filters before `rerank_service.rerank`, before `[:top_k]`, and post-rerank; enforces strict `chunk_revisions` when non-empty (drops `None` / stale `r1`); recomputes `entity_names` strictly from projected `graph_entities`; and omits `read_snapshot` from `retrieval_orchestrator.retrieve(...)` kwargs when `read_snapshot is None` (`check_internal_delegation_unit.py:328` preserved).
   - `DocQAService.filter_history_by_read_snapshot` (`doc_qa_service.py`) executes BEFORE `_normalize_conversation_history`.
   - All `except Exception` blocks in `DocQAService.answer`, `deep_research`, and `_decompose_question` re-raise fatal `DelegationVerificationError`/`ReadSnapshotError`/`PublicationError` via `_is_fatal_authz_or_snapshot_error` and re-verify active snapshot via `_assert_read_snapshot_active` prior to fallback, prior to `skipped_no_citations` / `skipped_llm_not_configured` early returns, prior to LLM invocation, and prior to returning answers. Context blocks serialize only projected `graph_entities` / `graph_relations`.
   - Neither `retrieval_orchestrator.py` nor `doc_qa_service.py` imports `admin.services.config_service` or `admin.database.SessionLocal` (`db_findings=0`, `RUNTIME_CONFIG_BOUNDARY_UNIT_OK`).
5. **4-Dimension Citation Verifier & Fixed 6-Question Quality Suite (§6 Verified)**:
   - `backend/services/quality_evaluator.py` implements `verify_citation_dimensions`, `score_citation_batch`, and `evaluate_fixed_quality_suite` with `cases_total=6` preserved on failure, `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"`, and `"unverified_dimensions": ["signed_corpus_thresholds", "live_llm_evaluation", "latency_cost_slo"]`.

---

## 4. Independent Evidence Audit Summary (`$QA9` Raw Logs)

| Check Suite | Raw Evidence File | Verified Result |
|---|---|---|
| Real-PG16 `-race` L2 Suite (`8` test funcs / `7` suites) | `qa-l2-real-pg-all8.log` | `8/8` `EXIT=0` (`PASS`), `0` skips (`TestAuthVersionL2RealPG`, `TestDocumentLifecycleL2RealPG`, `TestInternalDelegationL2RealPG`, `TestRetrievalModeL2RealPG`, `TestJobFencingL2RealPG`, `TestPublicationAndGCL2RealPG`, `TestReadGatesAndProjectionL2RealPG`, `TestLiveRaceHTTPGraphGatewayRealPG`) |
| Live PG16 + Compiled `-race` Go Gateway Probes | `qa-live-read-gates-probes.json`, `qa-go-gateway.stdout`, `qa-go-gateway.stderr` | `R1..R6` all `ok: true`; `qa-go-gateway.stderr` `= 0` bytes (`0` `DATA RACE`); `live_gw_health=200`, `live_gw_revoked_kb=401`, `live_gw_revoked_graph=401`; `/api/graph/schema` without Neo4j failed closed `503 DATABASE_UNAVAILABLE` |
| PG16 Migrations & Schema Validation | `qa-pg16-migrations-and-schema.log` | All 5 prerequisite migrations + schema check + `migrate_publication_and_gc.py` rollback/re-migrate `PG16_MIGRATIONS_AND_SCHEMA_OK` |
| Offline Go `-race` Suite | `qa-go-test-race-offline.log` | `8` packages `ok`, `4` `[no test files]`, `0` fail, `20` real-PG/`TestP6*` skips offline |
| Python Offline Units & Migration Rollback Smoke | `qa-python-offline-units-and-smoke.log` | `run_migration_rollback_smoke.py` `13/13` (`failed=0`), `check_read_gates_and_projection_unit.py` `OK`, `check_quality_baseline_unit.py` `OK`, `check_retrieval_orchestrator_unit.py` `OK`, `check_runtime_config_boundary_unit.py` `OK`, `check_internal_delegation_unit.py` `OK`, `check_publication_and_gc_unit.py` `OK`, `check_m5_build_graph_revision.py` exit `0`, `check_job_fencing_unit.py` `OK`, `check_job_worker_unit.py` `OK`, `check_document_registry_tombstone_unit.py` `OK` |
| AST Isolation Selfcheck | `qa-python-stage9-ast-selfcheck.log` | `files=7 test_files=2 db_findings=0 real_findings=0 port_findings=0` |
| Unified Boundary Guards & `main HEAD` Control | `qa-python-unified-boundary-guards.log`, `qa-main-head-migration-cleanup-direct.log` | `29/30` pass; `CASE migration_cleanup` failed ONLY on pre-existing untouched `main HEAD` scripts (`check_test_stack_reindex.py`, `check_test_stack_services.py`), reproduced identically on `main HEAD` |
| Frontend Offline & Typechecks | `qa-frontend-offline-and-tsc.log` | `11/11` identity offline pass, `5/5` retrieval-mode CAS offline pass, `3/3` `tsc --noEmit --incremental false` exit `0` |
| Clean Hygiene & Teardown | `qa-cleanup-proof.json` | `ok: true` (`0` containers/networks/procs/`/tmp/gi055*, `0` secrets) |

---

## 5. Non-Blocking Advisories & Explicit `NOT_PROVED` Perimeter

### Non-Blocking Advisories (Carry-Forward Observations)
1. **`ADV-9D-01` (Downstream HTTP DocQA Route Snapshot Wiring)**: Stage 9 Contract V2 §5 scoped service-layer snapshot gates (`RetrievalOrchestrator`, `DocQAService`) and Go native graph routes (`/api/graph/schema`, `/api/expand`, `/api/node/{id}`). Automatically opening, passing, and closing `ReadSnapshot` from HTTP `/api/docqa` and `/api/docqa/deep-research` entrypoints (`backend/api/routes/doc_qa.py`, `go-backend/internal/httpserver/docqa_native.go`) remains to be wired in downstream runtime/HTTP integration stages.
2. **`ADV-9D-02` (`read_gates_l2_realpg_test.go` Shared-DB Cleanup Hygiene)**: Seeded fixture rows in `go-backend/internal/httpserver/read_gates_l2_realpg_test.go` (`kb-rg-l2`, `kb-live-gw`, users `901`/`902`, manifests, pins) use `ON CONFLICT` idempotency and rely on ephemeral Docker PG16 containers in QA (`qa-cleanup-proof.json`) rather than an explicit `t.Cleanup(DELETE ...)` teardown if ever executed against a long-lived shared test database.
3. **`ADV-9D-03` (Standalone Compiled Gateway Neo4j Pre-Check)**: In QA's external `cmd/api` binary run (`qa-go-gateway.stdout`), Neo4j was intentionally offline (`503 DATABASE_UNAVAILABLE` at `handlers.go:242` pre-check on `/api/graph/schema`, while `/api/knowledge-bases` returned `200` and revoked tokens returned `401 TOKEN_REVOKED`). End-to-end `-race` TCP HTTP handler execution of `/api/graph/schema`, `/api/expand`, and `/api/node/{id}` against real PG16 `ReadSnapshot` + attributed graph data was instead exercised via `TestLiveRaceHTTPGraphGatewayRealPG`.

### Explicit `NOT_PROVED` Perimeter (Carried Verbatim Per Contract V2 §7)
1. Live external Neo4j / Milvus / LLM vendor service calls (Stage 9 verified Go HTTP routes via mock/attributed `graphService` backed by real PG16 `ReadSnapshot` + cross-runtime projection parity + Python `RetrievalOrchestrator`/`DocQAService` with injectable stores).
2. Formal `C-CAP` (`N-030.02`: frozen SLA/TTL/clock-tolerance signoff) and `C-QUALITY` (`N-030.03`: formal corpus/threshold signoff) owner receipts (`threshold_signoff_status` remains explicitly `"UNSIGNED_NOT_CLAIMED_PASSED"`).
3. `GI-WO-060.01..06` (persistent `generations` + `stream_events` replay, stale-lease supervisor takeover & SSE mid-stream revocation cutoff) and `GI-WO-070.02` (business audit fail-closed).
4. Offline-skipped `TestP6*` (`GI_P6_PG_DSN` unset), pre-existing `main HEAD` `CASE migration_cleanup` (`check_test_stack_reindex.py` / `check_test_stack_services.py`), and §7.3 production closure.
