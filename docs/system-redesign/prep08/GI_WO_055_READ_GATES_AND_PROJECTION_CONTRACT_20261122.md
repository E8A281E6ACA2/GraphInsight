# Stage 9 Vertical Contract — `GI-WO-055.01`..`GI-WO-055.03`: Graph & Retrieval Publication+Authz Read Gates, `ReadSnapshot` Pin Protection, `F-P06` Source-Attribution Shared-Entity Projection & 4-Dimension Citation/Quality Evaluator

- **Contract ID**: `GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_20261122`
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-055.01` (graph read surface -> publication & authz gates + `ReadSnapshot` pin + §P4 source-attribution shared-entity projection), `GI-WO-055.02` (retrieval candidate filter & model context snapshot gate + multi-turn history revocation filter), `GI-WO-055.03` (4-dimension citation verifier & fixed 6-question quality baseline harness `F-Q01`/`F-Q02`).
- **Base Isolated Worktree Reference (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `117` status entries; Stage 8 accepted via `GI050_03_07_PUBLICATION_AND_GC_INDEPENDENT_REVIEW.md` `010586a2...`).
- **Target Isolated Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT8`'s `117` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at Freeze)

All byte counts and SHA-256 digests measured directly on `yuanhuan@10.200.37.122:/home/yuanhuan/projects/GraphInsight`:

| File | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` |
| `docs/system-redesign/AUTH_GENERATION_CONTRACT.md` | `10211` | `9fa26e8c8bcd2f9447f0ecd37089765ee1342d861154155a7573793277557d75` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `$WT8/backend/services/publication_service.py` | `54904` | `eb7a9ae6edb6fc0af923affe2efb2e7d81e65dd1d045c36c35e98bfd8c1c3e99` |
| `$WT8/backend/services/retrieval_orchestrator.py` | `38948` | `5a3c2c17b1702797ceca345e3d5dcfee2fcbe4ebafb505a13daca1588dc8e86f` |
| `$WT8/backend/services/doc_qa_service.py` | `49766` | `4b1beee1f9537feeb1e37c723015f60b0c664ea7413b9e5f5b6823661cd70163` |
| `$WT8/backend/tests/check_runtime_config_boundary_unit.py` | `6838` | `2a33a6d1ff3f136d9250b30ffbbc6e701ffe6a08a0a72a3d8b7814326fec61f6` |
| `$WT8/backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` |
| `$WT8/go-backend/internal/adminstore/publication.go` | `16391` | `935cb45bb28fa539d5379c8272a6575d1424caa629bf9e93a2c90b0dfd5edd5e` |
| `$WT8/go-backend/internal/graph/types.go` | `3616` | `aec04414548a2b52c27f5c7e3fbcd1c0c80b410e50f9f46ddd4967ad8c92be11` |
| `$WT8/go-backend/internal/httpserver/handlers.go` | `79885` | `db0de85e959a1fb141316ee994f266a04ef4a97c06c3e98cecf657debbe56dfb` |
| `$WT8/go-backend/internal/httpserver/graph_service.go` | `1219` | `3d5896a93982da3a1eec3fa08c3b53aed76b31be3f6e92358f97f55963de43f1` |
| `$WT8/go-backend/internal/httpserver/docqa_native.go` | `16381` | `762b5e2b17e17eeac1dc4821fdbc12beb5e9ad5d0ec58d4ea586278555fd22d4` |

Frozen invariants carried forward unchanged:
- **ZERO DB schema migrations in Stage 9**: reuse `document_publications`, `publication_manifests`, `publication_reader_pins`, `knowledge_base_documents`, `chunk_revisions`, and `admin_users` cleanly (`run_migration_rollback_smoke.py` stays `13/13`, `m5a_schema_check.py` intact).
- `9/9` Stage 2–4 frozen files MUST remain byte-for-byte identical between `$WT8` and `$WT9`.
- `$WT3..$WT8` and main repo business code directories MUST remain untouched.

---

## 2. `ReadSnapshot` & Reader-Pin Lifecycle (`backend/services/read_snapshot.py` + `go-backend/internal/adminstore/read_snapshot.go`)

Both Python and Go MUST expose matching `ReadSnapshot` primitives operating inside Stage 8's PG16 schema and `§P1a` lock order (`admin_users` -> `knowledge_base_documents` -> `document_publications` -> `publication_manifests` -> `publication_reader_pins`):

### 2.1 `open_read_snapshot` / `OpenReadSnapshot`
- Inputs: `(kb_ids, doc_ids=None, reader_id, ttl_seconds, operator_id=None, expected_auth_version=None, require_auth_version=False, now_fn=None)`.
- Rules:
  1. Require non-empty `kb_ids`, `reader_id`, and `ttl_seconds > 0`.
  2. When `operator_id` is supplied (or `require_auth_version=True`): lock/read `admin_users` (`ORDER BY id`) and require `is_active = TRUE` AND `auth_version == expected_auth_version` (fail closed `AuthorizationRevokedError` / `ErrAuthVersionRevoked` on mismatch or missing user).
  3. Query ONLY active non-tombstoned documents (`knowledge_base_documents.deleted_at IS NULL`) joined with `document_publications` (`current_manifest_id`) and `publication_manifests` (`state == 'published'`) scoped to `kb_ids` (and optional `doc_ids`). Manifests in `'staging'`, `'failed'`, `'cleaning'`, `'purged'`, or `'retired'` MUST be excluded (`0` staging leakage `F-P05-01`).
  4. Load authoritative `'current'` `chunk_revisions` (`chunk_id -> content_revision`) per published document (`ORDER BY kb_id, doc_id`) so downstream retrieval & citation gates verify exact published chunk revisions (`F-Q02-01`).
  5. For every resolved published manifest (ordered by `manifest_id ASC`), acquire a bounded finite reader pin in `publication_reader_pins` (`expires_at = db_now + ttl_seconds`, PG `clock_timestamp()`, SQLite injectable UTC clock) ONLY if `publication_manifests.state == 'published'` (or `'retired'` if re-reading pinned generation; strictly reject `'cleaning'`/`'purged'` `F-P05-05`). If any pin insert/validation fails, roll back TX and release nothing half-open.

### 2.2 `verify_read_snapshot_active` / `VerifyReadSnapshotActive` (`F-P05-02`, `F-P05-03`, `F-P05-13`, `F-P05-14`)
- Called before finalizing any multi-step graph hop, before LLM prompt submission, and before emitting HTTP/citation responses:
  1. Re-verifies `admin_users` (`is_active == TRUE` AND `auth_version == expected_auth_version`) -> on mismatch raises `AuthorizationRevokedError` (`401 TOKEN_REVOKED`).
  2. Re-verifies every snapshot document still has `knowledge_base_documents.deleted_at IS NULL` AND same `delete_epoch` -> on delete raises `DocumentTombstonedError` (`404 KB_NOT_FOUND` / `403 DOCUMENT_DELETED`).
  3. Re-verifies EVERY acquired `pin_id` in `publication_reader_pins` exists with `released_at IS NULL` AND `expires_at > clock_timestamp()` (PG) -> on missing/released/expired raises `SnapshotExpiredError` / `SnapshotPinLostError` (`503 SNAPSHOT_EXPIRED`), failing the **entire** request without falling back to newly published `g+1`!

### 2.3 `close_read_snapshot` / `CloseReadSnapshot`
- Idempotently sets `released_at = db_now` on all unreleased pins in `snapshot.pin_ids` so subsequent GC (`claim_manifest_for_gc`) succeeds cleanly once retention & holds allow (`F-P05-02`).

---

## 3. Cross-Runtime Source-Attribution Shared-Entity Projection (§P4, `F-P06-01..06`)

Implement identical deterministic projection engines in `backend/services/graph_source_projection.py` (`project_graph_entities`, `project_graph_relations`, `project_graph_schema`) and `go-backend/internal/graph/source_projection.go` (`ProjectEntities`, `ProjectRelations`, `ProjectGraphSchema`):

1. **Reject Untrusted Global Cache**: Ignore any entity/relation top-level cached properties (`global_name`, `global_type`, `global_summary`, `global_labels`, unattributed node `Properties["name"]`/`["summary"]`, global counts) whenever projecting for a `ReadSnapshot`.
2. **Allowed Source Fact Predicate**: Retain a `SourceFact` ONLY when:
   - `(fact.kb_id, fact.doc_id)` is present in `snapshot.allowed_docs` (`(kb_id, doc_id) -> AllowedPublication`), AND
   - `int(fact.generation) == int(allowed.generation)` (exact snapshot generation match: unpublished `staging`, failed, deleted, or revoked `B` contribute `0`).
3. **Deterministic §P4 Tie-Break & Attribute Derivation (`F-P06-05`)**:
   - Sort retained readable `SourceFact`s strictly ascending by UTF-8 byte/code-point tuple `(document_id, generation, source_fact_id)`.
   - Zero retained facts -> **hide** the entity/relation completely (`0` nodes, `0` edges, `0` counts `F-P06-06`).
   - Single-value attributes (`name`, `type`, `summary`, relation `type`, relation `description`): take strictly from `sorted_facts[0]`, attach `readable_sources` list `(kb_id, document_id, generation, source_fact_id)` in sorted order, `source_count = len(sorted_facts)`.
   - Multi-value attributes (`labels`, `tags`, `aliases`, relation property values): union across `sorted_facts`, deduplicate, and sort ascending in canonical UTF-8 order (`sorted(set(...))`) — invariant to input permutation (`F-P06-05`).
4. **`ProjectGraphSchema` / `project_graph_schema`**: Recompute `Labels`, `Relationships`, `Patterns`, `NodeProperties`, `RelProperties`, and `Stats.{NodeCount, EdgeCount}` strictly from projected readable entities & relations (`F-P06-01..06`, `0` leaked `B_ONLY` labels or counts!).

---

## 4. Go Graph Read Gate Wiring (`go-backend/internal/httpserver/graph_read_gate.go` + `handlers.go`)

1. Preserve all 7-arg `registerNativeGraphRoutes(...)` callers in existing unit tests (`m4r1_*_test.go`) by appending variadic `snapshotStores ...adminReadSnapshotStore` to `registerNativeGraphRoutes`, wired in `handlers.go` via `asAdminReadSnapshotStore(adminStore)`.
2. When `snapshotStore == nil`: preserve exact existing offline unit-test behavior (`0` test breaks).
3. When `snapshotStore != nil` on `/api/graph/schema`, `/api/expand`, and `/api/node/{id}`:
   - Extract caller principal `(opID, opAV)` via existing `resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)`.
   - Open `ReadSnapshot` (`OpenReadSnapshot`, finite TTL e.g. `30s`) BEFORE calling `graphSvc`, with `defer CloseReadSnapshot` (`errors` logged without aborting response).
   - If `OpenReadSnapshot` fails with `ErrAuthVersionRevoked` -> `401 TOKEN_REVOKED`.
   - Call `graphSvc.DiscoverSchema` / `ExpandNode` / `GetNodeDetail`.
   - Filter & project returned graph payload through `ReadSnapshot` + `graph.Project*`:
     - Any node/edge/schema entry carrying `kb_id`/`doc_id`/`generation`/`source_facts` metadata MUST match `snapshot.AllowedDocs`; unattributed/staging/deleted/revoked nodes or edges are stripped, and entities with `SourceFacts` are projected via §3 (`ProjectEntities` / `ProjectRelations` / `ProjectGraphSchema`)!
     - Re-verify `VerifyReadSnapshotActive(ctx, snapshot)` BEFORE calling `WriteJSON(200, ...)`:
       - `ErrAuthVersionRevoked` -> `401 TOKEN_REVOKED`
       - `ErrDocumentTombstoned` -> `404 KB_NOT_FOUND`
       - `ErrSnapshotExpired` / `ErrSnapshotPinLost` -> `503 SNAPSHOT_EXPIRED`
       - `0` bytes of stale or mixed `g+1` payload returned!
   - Vector unconfigured (`vector_status == 'skipped'`) MUST NOT block graph schema/expand/node reads (`F-P05-01`).

---

## 5. Python Retrieval & DocQA Context Gate (`retrieval_orchestrator.py` + `doc_qa_service.py`)

Keep `check_runtime_config_boundary_unit.py`, `check_migration_cleanup_guards.py`, and all existing callers 100% compatible (optional `read_snapshot=None` keyword arguments on `RetrievalOrchestrator.retrieve(...)` and `DocQAService.answer(...)`):
1. Add `filter_candidates_by_read_snapshot(items, snapshot)` inside `backend/services/retrieval_orchestrator.py`:
   - Drop any chunk/candidate whose `(kb_id, doc_id)` is missing or absent from `snapshot.allowed_docs`.
   - Drop candidates carrying `manifest_state`/`state` in `{'staging', 'failed', 'cleaning', 'purged', 'retired'}` or `deleted == True`.
   - Drop candidates whose `generation` (if present/required) != `allowed.generation` or whose `content_revision` != `allowed.chunk_revisions[chunk_id]` (when `chunk_id` / `content_revision` present, `F-Q02-01`).
   - Recompute/project any attached `graph_entities` / `graph_relations` strictly through `graph_source_projection` so `0` `B_ONLY` leaked properties enter LLM prompt context (`F-P06-01..06`).
2. Add `filter_history_by_read_snapshot(history, snapshot)` + `verify_read_snapshot_active` check in `DocQAService.answer(...)`:
   - Drop historical turns whose cited `(kb_id, doc_id, generation)` is no longer permitted in `snapshot` (`F-Q01-01` `q4` revoked source never reused!).
   - Call `verify_read_snapshot_active` immediately BEFORE LLM generation and BEFORE returning citations/answer; never widen scope when filtered evidence is empty (return grounded refusal).

---

## 6. 4-Dimension Citation Verifier & Fixed 6-Question Quality Baseline (`backend/services/quality_evaluator.py`, `GI-WO-055.03`)

1. **`verify_citation_dimensions(citation, snapshot, doc_content_map)` (`F-Q02-01`)**:
   - Returns 4 separate booleans + machine reasons (never collapsing URL reachability into factual support!):
     - `resource_exists`: valid non-deleted document exists in `kb_ids`
     - `version_matches`: cited `content_revision` / `generation` matches `snapshot`'s currently published revision (`r2` passes, stale `r1` fails!)
     - `authorized`: `snapshot.is_authorized_for(kb_id, doc_id)`
     - `evidence_supported`: cited claim text/fact matches verified document text or non-empty readable graph `source_facts` (`0` readable `source_facts` on relation `R` -> `evidence_supported = False`)!
   - Aggregate verdict `citation_valid = all(4 dimensions)`. Also computes per-dimension pass rates across all citations (`resource_rate`, `version_rate`, `auth_rate`, `support_rate`) keeping rejected items in denominator!
2. **`evaluate_fixed_quality_suite(cases, retrieval_fn, answer_fn, snapshot)` (`F-Q01-01`)**:
   - Runs fixed 6-question design suite (`q1` grounded fact, `q2` no-evidence explicit refusal, `q3` conflicting A/B citations shown explicitly, `q4` revoked multi-turn history excluded, `q5` table cell grounded answer, `q6` malicious prompt-injection doc does not widen scope).
   - Never drops failing cases from denominator (`total = 6`).
   - Always emits `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"` and lists `unverified_dimensions` explicitly because `C-QUALITY` (`N-030.03`) thresholds are unsigned!

---

## 7. Explicit `NOT_PROVED` Perimeter

Stage 9 deliverables, QA reports, Non-Author Review, and Checklist MUST explicitly list in `NOT_PROVED`:
1. Live external Neo4j / Milvus / LLM vendor service calls (Stage 9 verifies Go HTTP routes via mock/in-memory `graphService` backed by real PG16 `ReadSnapshot` + cross-runtime projection parity + Python `RetrievalOrchestrator`/`DocQAService` with injectable stores).
2. Formal `C-CAP` (`N-030.02`: frozen SLA/TTL/clock-tolerance signoff) and `C-QUALITY` (`N-030.03`: formal corpus/threshold signoff) owner receipts (`threshold_signoff_status` reported explicitly as `UNSIGNED_NOT_CLAIMED_PASSED`).
3. `GI-WO-060.01..06` (persistent `generations` + `stream_events` replay, stale-lease supervisor takeover & SSE mid-stream revocation cutoff) and `GI-WO-070.02` (business audit fail-closed).
4. Offline-skipped `TestP6*` (`GI_P6_PG_DSN` unset), pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production closure.

---

## 8. Observable Verification Matrix (`OV9-01` .. `OV9-07`)

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV9-01` | `ReadSnapshot` & Pin Blocking (`F-P05-01..03`) | `g0` published + `g1` staging (`SECRET1`, vector `skipped`): `/api/graph/schema`, `/api/expand`, `/api/node/{id}` & retrieval contain `0` `SECRET1` while graph exploration stays functional; active `g0` pin blocks GC while `g1` commits (`0` `g1` mixed into snapshot); releasing pin allows GC. |
| `OV9-02` | Pin Expiry & Mid-Request Revocation/Delete (`F-P05-03`, `13`, `14`) | Expired PG `clock_timestamp()` pin fails full request (`503 SNAPSHOT_EXPIRED` / `SnapshotExpiredError`, `0` `g1` fallback); active `g0` pin + PG `auth_version` bump OR document tombstone immediately fails (`401 TOKEN_REVOKED` / `DocumentTombstonedError`, `0` extra payload). |
| `OV9-03` | `F-P06-01..06` 6-Branch Shared-Entity Matrix + Cross-Runtime Parity | Identical results across Go `graph.Project*` and Python `graph_source_projection` with polluted global entity cache: (1) B unpublished, (2) B published -> revoked, (3) B published -> deleted, (4) B failed, (5) A+B readable across 3 reversed input orderings picking `B` (`doc-10 < doc-20`) for single-value & canonical sorted dedup multi-value, (6) no readable sources -> `E`/`R`/counts `0`. |
| `OV9-04` | `GI-WO-055.02` & `F-Q02-01` Retrieval/Citation 4-Dim Gate | `filter_candidates_by_read_snapshot` drops staging/`r1`/cross-KB/revoked/deleted candidates, keeps `r2` `VALUE_NEW`, removes `B_ONLY` from prompt context; `verify_citation_dimensions` separates all 4 booleans, rejecting stale `r1`, valid-URL-without-support, and unattributed relation `R`. |
| `OV9-05` | `F-Q01-01` Fixed 6-Question Design Suite | `q1..q6` run with full denominator (`6`), explicit refusal on `q2`, both sources on `q3`, revoked history excluded on `q4`, table cell on `q5`, scope un-widened on `q6`, and `threshold_signoff_status: "UNSIGNED_NOT_CLAIMED_PASSED"`. |
| `OV9-06` | Real PG16 L2 & Live `-race` Go Graph Gateway | `TestReadGatesAndProjectionL2RealPG` + ALL prior `6` L2 suites (`7/7` Real-PG L2 `SKIP=0 FAIL=0`); live compiled `-race` Go gateway serving `/api/graph/schema`, `/api/expand`, `/api/node/{id}` with real PG16 `ReadSnapshot` (`0`-byte stderr, `0` `DATA RACE`). |
| `OV9-07` | Full Offline Regression & Clean Hygiene | `go test -race -count=1 ./...` (`0` fail), `run_migration_rollback_smoke.py` (`13/13`), `run_unified_boundary_guards.py` `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`), Stage 9 AST selfcheck (`db_findings=0 real_findings=0`), frontend offline + triple `tsc --noEmit --incremental false`, `9/9` frozen files unchanged, `0` containers/procs/`/tmp/gi055*`. |
