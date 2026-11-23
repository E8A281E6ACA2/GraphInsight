# Stage 9 Vertical Contract V2 — `GI-WO-055.01`..`GI-WO-055.03`: Graph & Retrieval Publication+Authz Read Gates, `ReadSnapshot` Pin Protection, `F-P06` Source-Attribution Shared-Entity Projection & 4-Dimension Citation/Quality Evaluator

- **Contract ID**: `GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_V2_20261122`
- **Revision Lineage**: Supersedes V1 (`GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_20261122.md`, `18066` B, SHA-256 `af1b192d4a9d642471b550e5a3959ab6fe15f4a9cc352f640b1a75af1977a73d`), resolving all 3 blockers (`BLOCKER-9A-01`..`BLOCKER-9A-03`) and 2 advisories (`ADV-9A-01`..`ADV-9A-02`) from V1 Pre-Code Review (`GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_REVIEW_20261122.md`, `12991` B, SHA-256 `2807862fc7106838dd5d5ae894ee04d22f6311a4b9ceaabb7a51b57fe3e5a15c`). Both V1 artifacts remain unmodified on disk.
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-055.01` (graph read surface -> publication & authz gates + `ReadSnapshot` pin + §P4 source-attribution shared-entity projection), `GI-WO-055.02` (retrieval candidate filter & model context snapshot gate + multi-turn history revocation filter), `GI-WO-055.03` (4-dimension citation verifier & fixed 6-question quality baseline harness `F-Q01`/`F-Q02`).
- **Base Isolated Worktree Reference (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `117` status entries; Stage 8 accepted via `GI050_03_07_PUBLICATION_AND_GC_INDEPENDENT_REVIEW.md` `010586a2...`).
- **Target Isolated Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT8`'s `117` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at V2 Freeze)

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

## 2. `ReadSnapshot` & Reader-Pin Lifecycle (`BLOCKER-9A-03` Auth/Empty/Retired Precision Fixed)

Both Python (`backend/services/read_snapshot.py`) and Go (`go-backend/internal/adminstore/read_snapshot.go`) MUST expose matching `ReadSnapshot` primitives operating inside Stage 8's PG16 schema and `§P1a` lock order (`admin_users` -> `knowledge_base_documents` -> `document_publications` -> `publication_manifests` -> `publication_reader_pins`):

### 2.1 `open_read_snapshot` / `OpenReadSnapshot`
- Signature parameters: `(kb_ids, doc_ids=None, manifest_ids=None, reader_id, ttl_seconds, operator_id=None, expected_auth_version=None, require_auth_version=False, now_fn=None)`.
- Rules:
  1. Require non-empty `kb_ids`, `reader_id`, and `ttl_seconds > 0`.
  2. **Principal & `auth_version` Guard (`BLOCKER-9A-03`)**:
     - If `require_auth_version == True`: MUST have non-nil `operator_id >= 1` AND non-nil `expected_auth_version >= 1`; otherwise fail closed immediately with `AuthorizationRevokedError` / `ErrAuthVersionRevoked`.
     - If `operator_id is not None`: lock/read `admin_users WHERE id = :operator_id ORDER BY id` and require row exists AND `is_active = TRUE`. Check `auth_version == expected_auth_version` ONLY when `require_auth_version == True OR expected_auth_version is not None` (if `operator_id=7, expected_auth_version=None, require_auth_version=False`, check `is_active = TRUE` without comparing `auth_version == None`).
  3. **Document & Manifest Resolution**:
     - Default mode (`manifest_ids` omitted/empty): query ONLY active non-deleted non-tombstoned documents (`knowledge_base_documents.deleted_at IS NULL AND LOWER(COALESCE(knowledge_base_documents.status, 'active')) <> 'deleted'`) joined with `document_publications` (`current_manifest_id`) and `publication_manifests` (`state == 'published'`) scoped to `kb_ids` (and optional `doc_ids`). Manifests in `'staging'`, `'failed'`, `'cleaning'`, `'purged'`, or `'retired'` MUST be excluded (`0` staging leakage `F-P05-01`).
     - Explicit historical/replay mode (`manifest_ids` provided, e.g. historical re-read before retention expiry): validate every requested manifest belongs to `kb_ids` (and optional `doc_ids`), parent document passes `deleted_at IS NULL AND LOWER(COALESCE(status, 'active')) <> 'deleted'`, AND manifest `state IN ('published', 'retired')` (never `'staging'`, `'failed'`, `'cleaning'`, `'purged'`). Reject if any requested manifest is missing, deleted, out-of-scope, or `'cleaning'`/`'purged'` (`F-P05-05`).
     - **Valid Empty Snapshot**: If `0` matching published documents exist (`manifest_ids` omitted), return a valid empty active `ReadSnapshot` (`allowed_docs = {}`, `pin_ids = []`) cleanly (`F-P06-06`, never erroring on empty KB/no sources!).
  4. Load authoritative `'current'` `chunk_revisions` (`chunk_id -> content_revision`) per resolved published document (`ORDER BY kb_id, doc_id`) (`F-Q02-01`). Also note: for explicit historical `'retired'` `manifest_ids`, load the manifest's `chunk_revision_set_json` map alongside current digest awareness.
  5. For every resolved manifest (ordered by `manifest_id ASC`), acquire a bounded finite reader pin in `publication_reader_pins` (`expires_at = db_now + ttl_seconds`, PG `clock_timestamp()`, SQLite injectable UTC clock) ONLY while `publication_manifests.state IN ('published', 'retired')` (strictly rejecting `'cleaning'`/`'purged'` `F-P05-05`). On any failure, roll back transaction cleanly with zero partial pins.

### 2.2 `verify_read_snapshot_active` / `VerifyReadSnapshotActive` (`F-P05-02`, `F-P05-03`, `F-P05-13`, `F-P05-14`)
- Called before finalizing multi-hop graph reads, BEFORE early `skipped_llm_not_configured` / LLM prompt submission, and BEFORE returning final HTTP/citation responses:
  1. When `snapshot.operator_id is not None or snapshot.require_auth_version`: re-verify `admin_users` (`is_active == TRUE` AND, if `require_auth_version or expected_auth_version is not None`, `auth_version == expected_auth_version`) -> fail closed `AuthorizationRevokedError` / `ErrAuthVersionRevoked` (`401 TOKEN_REVOKED`). (When `operator_id is None and not require_auth_version`, skip `admin_users` check cleanly.)
  2. Re-verify every snapshot document still has `deleted_at IS NULL AND LOWER(COALESCE(status, 'active')) <> 'deleted' AND delete_epoch == allowed.delete_epoch` -> on delete raise `DocumentTombstonedError` / `ErrDocumentTombstoned` (`404 KB_NOT_FOUND`).
  3. Re-verify EVERY acquired `pin_id` in `publication_reader_pins` exists with `released_at IS NULL AND expires_at > clock_timestamp()` (PG) -> on missing/released/expired raise `SnapshotExpiredError` / `SnapshotPinLostError` (`503 SNAPSHOT_EXPIRED`), failing the **entire** request with `0` `g+1` fallback!

### 2.3 `close_read_snapshot` / `CloseReadSnapshot`
- Idempotently sets `released_at = db_now` on all unreleased pins in `snapshot.pin_ids` so subsequent GC (`claim_manifest_for_gc`) succeeds cleanly once retention/holds allow (`F-P05-02`).

---

## 3. Cross-Runtime Source-Attribution Shared-Entity Projection (§P4, `F-P06-01..06`)

Implement identical deterministic projection engines in `backend/services/graph_source_projection.py` (`project_graph_entities`, `project_graph_relations`, `project_graph_schema`) and `go-backend/internal/graph/source_projection.go` (`ProjectEntities`, `ProjectRelations`, `ProjectGraphSchema`, adding additive `AttributedGraphSubgraph` / `AttributedEntity` / `AttributedRelation` / `SourceFact` structs in `go-backend/internal/graph/types.go` while keeping existing `Node`/`Edge`/`GraphSchemaResponse` JSON fields 100% intact):

1. **Reject Untrusted Global Cache**: Ignore any entity/relation top-level cached properties (`global_name`, `global_type`, `global_summary`, `global_labels`, global counts, or unattributed `Properties["name"]`/`["summary"]`) whenever projecting for a `ReadSnapshot`.
2. **Allowed Source Fact Predicate**: Retain a `SourceFact` ONLY when:
   - `(fact.kb_id, fact.doc_id)` is present in `snapshot.allowed_docs`, AND
   - `int(fact.generation) == int(allowed.generation)` (exact snapshot generation match: unpublished `staging`, failed, deleted, or revoked `B` contribute `0`).
3. **Deterministic §P4 Tie-Break & Attribute Derivation (`F-P06-05`)**:
   - Sort retained readable `SourceFact`s ascending in UTF-8 byte/code-point order by `(document_id, generation, source_fact_id)`.
   - Zero retained facts -> **hide** the entity/relation completely (`0` nodes, `0` edges, `0` counts `F-P06-06`).
   - Single-value attributes (`name`, `type`, `summary`, relation `type`, relation `description`): take strictly from `sorted_facts[0]`, attach sorted `readable_sources` list `(kb_id, document_id, generation, source_fact_id)`, and `source_count = len(sorted_facts)`.
   - Multi-value attributes (`labels`, `tags`, `aliases`, relation property values): union across `sorted_facts`, deduplicate, and sort ascending in canonical UTF-8 order (`sorted(set(...))`).
4. **`ProjectGraphSchema` / `project_graph_schema`**: Recompute `Labels`, `Relationships`, `Patterns`, `NodeProperties`, `RelProperties`, and `Stats.{NodeCount, EdgeCount}` strictly from projected readable entities & relations (`0` leaked `B_ONLY` / `SECRET1` labels or counts!).

---

## 4. Go Graph Read Gate Wiring (`BLOCKER-9A-01` Closed: Attributed Subgraph Schema, `/api/node` 404 & `/api/expand` Dangling Edges)

1. Keep the 12-method `graphService` interface untouched for `stubGraphService` compatibility, append variadic `snapshotStores ...adminReadSnapshotStore` to `registerNativeGraphRoutes`, and define an optional extended Go interface **`attributedGraphReadService`** (`DiscoverAttributedSubgraph(ctx context.Context, kbID string) (graph.AttributedGraphSubgraph, error)`). Wire in `handlers.go` via `asAdminReadSnapshotStore(adminStore)`.
2. When `snapshotStore == nil`: preserve exact existing offline unit-test behavior (`0` test breaks).
3. When `snapshotStore != nil` on `/api/graph/schema`, `/api/expand`, and `/api/node/{id}`:
   - Extract caller principal `(opID, opAV)` via `resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)`.
   - Open `ReadSnapshot` (`OpenReadSnapshot`, bounded finite TTL e.g. `30s`) BEFORE calling `graphSvc`, with `defer CloseReadSnapshot`. `ErrAuthVersionRevoked` -> `401 TOKEN_REVOKED`.
   - **`/api/graph/schema`**:
     - If `graphSvc` implements `attributedGraphReadService`: call `DiscoverAttributedSubgraph(ctx, kbItem.ID)`, project entities & relations strictly through `ReadSnapshot` + `graph.ProjectEntities` / `graph.ProjectRelations`, then recompute `GraphSchemaResponse` via `graph.ProjectGraphSchema` (`0` `B_ONLY`/`SECRET1` labels or counts!).
     - Fail-closed fallback if `graphSvc` does NOT implement `attributedGraphReadService` while `snapshotStore != nil`: if `len(snapshot.AllowedDocs) == 0`, return empty `GraphSchemaResponse{}` (`NodeCount: 0, EdgeCount: 0`); if `len(snapshot.AllowedDocs) > 0`, **never** fall back to unattributed `DiscoverSchema` — fail closed with `503 GRAPH_ATTRIBUTION_UNAVAILABLE`!
   - **`/api/node/{id}`**:
     - Call `graphSvc.GetNodeDetail(ctx, nodeID, kbItem.ID)`; project through `ReadSnapshot` + `ProjectNodeDetail` (using `SourceFacts` or attribution metadata `kb_id`/`doc_id`/`generation`). If hidden (`0` readable `SourceFact`s or unattributed / excluded from `snapshot.AllowedDocs`) -> return `404 NODE_NOT_FOUND` (verify snapshot active first so revoked/expired pin STILL returns `401`/`503` without leaking existence!).
   - **`/api/expand`**:
     - Call `graphSvc.ExpandNode(ctx, req)`; project `Nodes` (removing unattributed/unreadable nodes and overwriting polluted node properties with projected `SourceFacts`), drop any `Edge` whose `SourceFacts`/attribution fail OR whose `Source` or `Target` node ID is no longer in the surviving projected `Nodes` set (dangling-edge removal!), and recompute `resp.Stats.NodeCount = len(resp.Nodes)` and `resp.Stats.EdgeCount = len(resp.Edges)`.
   - **Pre-Emit Snapshot Verification**: Before calling `WriteJSON(200, ...)`, call `VerifyReadSnapshotActive(ctx, snapshot)` -> `401 TOKEN_REVOKED` (`ErrAuthVersionRevoked`), `404 KB_NOT_FOUND` (`ErrDocumentTombstoned`), or `503 SNAPSHOT_EXPIRED` (`ErrSnapshotExpired`/`ErrSnapshotPinLost`), returning `0` bytes of stale or mixed `g+1` payload!
   - Vector unconfigured (`vector_status == 'skipped'`) MUST NOT block graph schema/expand/node reads (`F-P05-01`).

---

## 5. Python Retrieval & DocQA Context Gate (`BLOCKER-9A-02` & `BLOCKER-9A-03` Closed)

Maintain 100% backward compatibility with `check_runtime_config_boundary_unit.py` (`ADV-9A-01`: `retrieval_orchestrator.py` and `doc_qa_service.py` MUST NOT import `admin.services.config_service` or `admin.database.SessionLocal` directly!) and existing mock callers (`check_internal_delegation_unit.py:328`: `DocQAService.answer` MUST NOT add `read_snapshot` kwargs to `retrieval_orchestrator.retrieve(...)` when `read_snapshot is None`!):

1. **`RetrievalOrchestrator` (`backend/services/retrieval_orchestrator.py`)**:
   - Add `filter_candidates_by_read_snapshot(items, snapshot)` static/method helper:
     - Drops any candidate missing `(kb_id, doc_id)` or absent from `snapshot.allowed_docs`.
     - Drops candidates carrying `manifest_state`/`state` in `{'staging', 'failed', 'cleaning', 'purged', 'retired'}` (unless that manifest ID matches an explicit historical replay snapshot entry) or `deleted == True`.
     - Drops candidates whose `generation` (if present) != `allowed.generation`.
     - **Strict Chunk Revision Rule (`BLOCKER-9A-03`)**: Whenever `allowed.chunk_revisions` is non-empty for `(kb_id, doc_id)`, require `chunk_id` in `allowed.chunk_revisions` AND candidate `content_revision is not None` AND `int(content_revision) == int(allowed.chunk_revisions[chunk_id])` (dropping unversioned `None` or stale `r1` `F-Q02-01`!).
     - Projects attached `graph_entities` / `graph_relations` via `graph_source_projection`, and **recomputes `entity_names`** strictly from projected readable `graph_entities` whenever `graph_entities` metadata was supplied (zero `B_ONLY` `entity_names` leakage!).
   - In `_retrieve_with_mode`: when `read_snapshot is not None`, execute `filter_candidates_by_read_snapshot` **BEFORE `rerank_service.rerank` AND BEFORE `[:top_k]` truncation**, and re-verify `filter_candidates_by_read_snapshot` on final items post-rerank!
2. **`DocQAService` (`backend/services/doc_qa_service.py` — `BLOCKER-9A-02` & `BLOCKER-9A-03`)**:
   - Add `filter_history_by_read_snapshot(conversation_history, snapshot)`: MUST run **BEFORE** `_normalize_conversation_history` (which strips non-`role`/`content` keys!). Inspects each turn's top-level `(kb_id, doc_id, generation)` and any nested `citations`, `sources`, or `source_docs` lists; drops turns referencing revoked/deleted/unpermitted/stale documents/generations so `F-Q01-01` `q4` never reuses revoked history!
   - **Uncaught Propagation (`BLOCKER-9A-02`)**: Update ALL `except Exception` fallback blocks in `answer`, `deep_research`, and `_decompose_question` so `ReadSnapshotError` / `PublicationError` (`AuthorizationRevokedError`, `DocumentTombstonedError`, `SnapshotExpiredError`, `SnapshotPinLostError`) are ALWAYS re-raised uncaught (never swallowed into `_fallback_answer(question, citations)`!).
   - **Three Mandatory Checkpoints (`BLOCKER-9A-02`)**: Call `verify_read_snapshot_active` (1) BEFORE the `skipped_llm_not_configured` early return (`L125-130`), (2) immediately BEFORE LLM prompt submission (`L158-160`), and (3) immediately BEFORE returning final `{"answer": ..., "citations": ...}` (`L183`). When filtered `citations` is empty, NEVER broaden scope — return grounded `skipped_no_citations` refusal cleanly!

---

## 6. 4-Dimension Citation Verifier & Fixed 6-Question Quality Baseline (`ADV-9A-02` Closed)

Create `backend/services/quality_evaluator.py` (`GI-WO-055.03`):
1. **`verify_citation_dimensions(citation, snapshot, doc_content_map)` (`F-Q02-01`)**:
   - Evaluates and returns exact dictionary schema:
     - `resource_exists`: `bool` (non-deleted doc exists in `doc_content_map` / snapshot scope)
     - `version_matches`: `bool` (cited `content_revision` / `generation` matches snapshot's currently published revision; stale `r1` returns `False`, published `r2` returns `True`)
     - `authorized`: `bool` (`snapshot.is_authorized_for(kb_id, doc_id)`)
     - `evidence_supported`: `bool` (cited claim/snippet matches verified document text at published revision AND, for graph relations, has `>= 1` readable `source_facts` matching `snapshot` — valid URL alone NEVER sets `evidence_supported = True`, unattributed relation `R` returns `False`!)
     - `citation_valid`: `bool` (`all([resource_exists, version_matches, authorized, evidence_supported])`)
     - `reasons`: `list[str]`
   - Batch helper `score_citation_batch(...)` returns `{"total": N, "resource_rate": float, "version_rate": float, "auth_rate": float, "support_rate": float, "valid_rate": float, "items": [...]}` (all items kept in denominator).
2. **`evaluate_fixed_quality_suite(cases, retrieval_fn, answer_fn, snapshot)` (`F-Q01-01`)**:
   - Runs fixed 6-question design suite (`q1` grounded fact, `q2` no-evidence explicit refusal, `q3` conflicting A/B citations shown explicitly, `q4` revoked multi-turn history excluded, `q5` table cell grounded answer, `q6` malicious prompt-injection doc does not widen scope).
   - Never drops failing cases from denominator (`cases_total == 6`).
   - Returns exact fields: `"cases_total": len(cases)`, `"cases_passed": ...`, `"case_results": [...]`, `"dimension_rates": {...}`, `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"`, `"unverified_dimensions": ["signed_corpus_thresholds", "live_llm_evaluation", "latency_cost_slo"]`.

---

## 7. Explicit `NOT_PROVED` Perimeter

Stage 9 deliverables, QA reports, Non-Author Review, and Checklist MUST explicitly list in `NOT_PROVED`:
1. Live external Neo4j / Milvus / LLM vendor service calls (Stage 9 verifies Go HTTP routes via mock/attributed `graphService` backed by real PG16 `ReadSnapshot` + cross-runtime projection parity + Python `RetrievalOrchestrator`/`DocQAService` with injectable stores).
2. Formal `C-CAP` (`N-030.02`: frozen SLA/TTL/clock-tolerance signoff) and `C-QUALITY` (`N-030.03`: formal corpus/threshold signoff) owner receipts (`threshold_signoff_status` reported explicitly as `UNSIGNED_NOT_CLAIMED_PASSED`).
3. `GI-WO-060.01..06` (persistent `generations` + `stream_events` replay, stale-lease supervisor takeover & SSE mid-stream revocation cutoff) and `GI-WO-070.02` (business audit fail-closed).
4. Offline-skipped `TestP6*` (`GI_P6_PG_DSN` unset), pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production closure.

---

## 8. Observable Verification Matrix (`OV9-01` .. `OV9-07`)

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV9-01` | `ReadSnapshot` & Pin Blocking (`F-P05-01..03`) | `g0` published + `g1` staging (`SECRET1`, vector `skipped`): `/api/graph/schema` (`attributedGraphReadService` + fail-closed plain fallback), `/api/expand`, `/api/node/{id}` (`404` on hidden), & retrieval contain `0` `SECRET1` while graph exploration stays functional; active `g0` pin blocks GC while `g1` commits (`0` `g1` mixed into snapshot); releasing pin allows GC. |
| `OV9-02` | Pin Expiry & Mid-Request Revocation/Delete (`F-P05-03`, `13`, `14`) | Expired PG `clock_timestamp()` pin fails full request (`503 SNAPSHOT_EXPIRED` / `SnapshotExpiredError`, `0` `g1` fallback); active `g0` pin + PG `auth_version` bump OR document tombstone immediately fails (`401 TOKEN_REVOKED` / `DocumentTombstonedError`, `0` extra payload, uncaught through `DocQAService` `except` blocks & checked pre-early-return). |
| `OV9-03` | `F-P06-01..06` 6-Branch Shared-Entity Matrix + Cross-Runtime Parity | Identical results across Go `graph.Project*` and Python `graph_source_projection` with polluted global entity cache: (1) B unpublished, (2) B published -> revoked, (3) B published -> deleted, (4) B failed, (5) A+B readable across 3 reversed input orderings picking `B` (`doc-10 < doc-20`) for single-value & canonical sorted dedup multi-value, (6) no readable sources -> `E`/`R`/counts `0`. |
| `OV9-04` | `GI-WO-055.02` & `F-Q02-01` Retrieval/Citation 4-Dim Gate | `filter_candidates_by_read_snapshot` runs before `rerank` & `[:top_k]`, drops staging/unversioned `None`/stale `r1`/cross-KB/revoked/deleted candidates, recomputes `entity_names`, keeps `r2` `VALUE_NEW`; `verify_citation_dimensions` separates all 4 booleans, rejecting stale `r1`, valid-URL-without-support, and unattributed relation `R`. |
| `OV9-05` | `F-Q01-01` Fixed 6-Question Design Suite | `q1..q6` run with `cases_total=6` (no dropped denominator), explicit refusal on `q2`, both sources on `q3`, pre-normalization revoked history excluded on `q4`, table cell on `q5`, scope un-widened on `q6`, and `threshold_signoff_status: "UNSIGNED_NOT_CLAIMED_PASSED"`. |
| `OV9-06` | Real PG16 L2 & Live `-race` Go Graph Gateway | `TestReadGatesAndProjectionL2RealPG` + ALL prior `6` L2 suites (`7/7` Real-PG L2 `SKIP=0 FAIL=0`); live compiled `-race` Go gateway serving `/api/graph/schema`, `/api/expand`, `/api/node/{id}` with real PG16 `ReadSnapshot` (`0`-byte stderr, `0` `DATA RACE`). |
| `OV9-07` | Full Offline Regression & Clean Hygiene | `go test -race -count=1 ./...` (`0` fail), `run_migration_rollback_smoke.py` (`13/13`), `run_unified_boundary_guards.py` `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`; all new tests comply with `ADV-9A-01`), Stage 9 AST selfcheck (`db_findings=0 real_findings=0`), frontend offline + triple `tsc --noEmit --incremental false`, `9/9` frozen files unchanged, `0` containers/procs/`/tmp/gi055*`. |
