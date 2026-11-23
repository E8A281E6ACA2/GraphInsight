# Stage 9 Step 9A Pre-Code Non-Author Contract Review — `GI-WO-055.01`..`GI-WO-055.03`

- **Pre-Code Verdict**: **`CHANGES_REQUIRED`**
- **Role / Reviewer**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-23`
- **Target Contract V1**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_20261122.md` (`18066` bytes, `150` lines, SHA-256 `af1b192d4a9d642471b550e5a3959ab6fe15f4a9cc352f640b1a75af1977a73d`)
- **Base Reference (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (detached `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `117` status entries untouched)
- **Target Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (`EXISTS: False` at pre-code freeze)

---

## 1. Authoritative Inputs & Section 1 Hash Parity (`14/14` Verified, `0` Mismatches)

All `14` pinned Section 1 files (`4` formal contracts/ledgers + `10` `$WT8` source/guard files) matched disk byte-for-byte via read-only `python3 -I` `hashlib.sha256` (`SECTION1_CHECKED=14 MISMATCH=0`):

| File | Bytes | SHA-256 | Parity |
|---|---:|---|---|
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` | **MATCH** |
| `docs/system-redesign/AUTH_GENERATION_CONTRACT.md` | `10211` | `9fa26e8c8bcd2f9447f0ecd37089765ee1342d861154155a7573793277557d75` | **MATCH** |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` | **MATCH** |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` | **MATCH** |
| `$WT8/backend/services/publication_service.py` | `54904` | `eb7a9ae6edb6fc0af923affe2efb2e7d81e65dd1d045c36c35e98bfd8c1c3e99` | **MATCH** |
| `$WT8/backend/services/retrieval_orchestrator.py` | `38948` | `5a3c2c17b1702797ceca345e3d5dcfee2fcbe4ebafb505a13daca1588dc8e86f` | **MATCH** |
| `$WT8/backend/services/doc_qa_service.py` | `49766` | `4b1beee1f9537feeb1e37c723015f60b0c664ea7413b9e5f5b6823661cd70163` | **MATCH** |
| `$WT8/backend/tests/check_runtime_config_boundary_unit.py` | `6838` | `2a33a6d1ff3f136d9250b30ffbbc6e701ffe6a08a0a72a3d8b7814326fec61f6` | **MATCH** |
| `$WT8/backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` | **MATCH** |
| `$WT8/go-backend/internal/adminstore/publication.go` | `16391` | `935cb45bb28fa539d5379c8272a6575d1424caa629bf9e93a2c90b0dfd5edd5e` | **MATCH** |
| `$WT8/go-backend/internal/graph/types.go` | `3616` | `aec04414548a2b52c27f5c7e3fbcd1c0c80b410e50f9f46ddd4967ad8c92be11` | **MATCH** |
| `$WT8/go-backend/internal/httpserver/handlers.go` | `79885` | `db0de85e959a1fb141316ee994f266a04ef4a97c06c3e98cecf657debbe56dfb` | **MATCH** |
| `$WT8/go-backend/internal/httpserver/graph_service.go` | `1219` | `3d5896a93982da3a1eec3fa08c3b53aed76b31be3f6e92358f97f55963de43f1` | **MATCH** |
| `$WT8/go-backend/internal/httpserver/docqa_native.go` | `16381` | `762b5e2b17e17eeac1dc4821fdbc12beb5e9ad5d0ec58d4ea586278555fd22d4` | **MATCH** |

### Verified Compatible Contract Areas
- **Zero DB Schema Migrations**: Reusing `document_publications`, `publication_manifests`, `publication_reader_pins`, `knowledge_base_documents`, `chunk_revisions`, and `admin_users` preserves `run_migration_rollback_smoke.py` (`13/13`) and `m5a_schema_check.py`.
- **Variadic `snapshotStores ...adminReadSnapshotStore` on `registerNativeGraphRoutes`**: Existing 7-arg callers (`m4r1_kb_failclosed_soft_test.go:179`, `m4r1_kb_exceptions_test.go:368`, `m4r1_cross_scope_negative_test.go:95,120,142`) and `registerRoutes(..., newGraphRouteKBStore())` (`node_contract_test.go:165,202,239,273`, where `fakeUnifiedGraphBuildStore` does not implement `adminReadSnapshotStore`) resolve `snapshotStore == nil` cleanly with zero offline unit test breakage.
- **`§P1a` Lock Order Compatibility**: `ReadSnapshot` (`admin_users -> knowledge_base_documents -> document_publications -> publication_manifests -> publication_reader_pins`) is a strict subsequence of Stage 8's `§P1a` global lock order.

---

## 2. Contract Blockers Requiring Revision (`BLOCKER-9A-01` .. `BLOCKER-9A-03`)

### `BLOCKER-9A-01` — `/api/graph/schema` Cannot Perform `§3`/`§4` Source-Attribution Projection via `graphService.DiscoverSchema` Alone
- **Conflict**:
  - Contract `§3.4` (`L76`) requires `ProjectGraphSchema` to recompute `Labels`, `Relationships`, `Patterns`, `NodeProperties`, `RelProperties`, and `Stats.{NodeCount, EdgeCount}` strictly from projected readable entities & relations (`0` leaked `SECRET1` / `B_ONLY` labels or counts), and `OV9-01` / `OV9-03` require this behavior on `/api/graph/schema`.
  - However, Contract `§4` (`L88-90`) only calls `graphSvc.DiscoverSchema(ctx, kbItem.ID)` (`graph_service.go:20`), whose return type `graph.GraphSchemaResponse` (`go-backend/internal/graph/types.go:58-95`) contains only aggregated summaries (`GraphLabelSummary`, `GraphRelationshipSummary`, `GraphPatternSummary`, `GraphPropertySummary`, `GraphSchemaStats`) and **carries zero entities, edges, `kb_id`, `doc_id`, `generation`, or `SourceFacts` metadata**.
  - Whenever `doc-A` (`g0`) is published alongside unpermitted `doc-B` (`g1` staging, revoked, deleted, or failed), `DiscoverSchema` alone returns mixed counts/labels with zero per-source attribution, making it impossible for `/api/graph/schema` to strip `B_ONLY` / `SECRET1` labels or invoke `ProjectGraphSchema`.
  - Additionally, `§4` omits the required HTTP mapping when `/api/node/{id}` (`GetNodeDetail`) strips the single requested node (`0` readable `SourceFact`s or unattributed) and omits dangling-edge removal + `QueryResponse.Stats.{NodeCount, EdgeCount}` recomputation on `/api/expand`.
- **Required V2 Fix**:
  1. Keep the 12-method `graphService` interface untouched for `stubGraphService` compatibility, and define an explicit optional Go interface (e.g., `attributedGraphReadService` providing `DiscoverAttributedSubgraph(ctx, kbID)` returning attributed entities & relations with `SourceFacts`), so `/api/graph/schema` under `snapshotStore != nil` projects via `ProjectEntities` + `ProjectRelations` + `ProjectGraphSchema` cleanly; also define fail-closed fallback behavior if a plain `graphService` without attribution is queried while `snapshotStore != nil` (`len(AllowedDocs) == 0` -> empty `GraphSchemaResponse{}`, `len(AllowedDocs) > 0` -> reject fail-closed `503 GRAPH_ATTRIBUTION_UNAVAILABLE` rather than leaking unattributed `DiscoverSchema` aggregates).
  2. Explicitly require `/api/node/{id}` to return `404 NODE_NOT_FOUND` when the target node is hidden by `ReadSnapshot`/`ProjectEntities` (`0` readable `SourceFact`s or unattributed), and require `/api/expand` to remove dangling edges whose `Source` or `Target` node was stripped and recompute `Stats.NodeCount` and `Stats.EdgeCount`.

### `BLOCKER-9A-02` — `DocQAService` Broad `except Exception` Fallbacks & Early Return Leak Unredacted Citations
- **Conflict**:
  - In `$WT8/backend/services/doc_qa_service.py`:
    - `DocQAService.answer` (`L184-214`), `DocQAService.deep_research` (`L496-520`), and `_decompose_question` (`L652-656`) catch `except Exception as exc:`, re-raising **only** `type(exc).__name__ == "DelegationVerificationError"` and otherwise falling back to `_fallback_answer(question, citations)` returning full unredacted `citations` and snippets.
    - If `verify_read_snapshot_active` raises `AuthorizationRevokedError`, `DocumentTombstonedError`, `SnapshotExpiredError`, or `SnapshotPinLostError` inside the LLM `try:` block, lines `184-214` will silently catch it and emit fallback `citations` and answer text!
    - Furthermore, `DocQAService.answer` lines `125-130` (`if not self.enabled or not self._client:`) return early with non-empty `citations` before reaching line `150` (`pre_llm_check` / LLM), bypassing Contract `§5.2`'s pre-return `verify_read_snapshot_active` check.
- **Required V2 Fix**:
  1. Explicitly require `ReadSnapshotError` / `PublicationError` (`AuthorizationRevokedError`, `DocumentTombstonedError`, `SnapshotExpiredError`, `SnapshotPinLostError`) to be re-raised uncaught out of ALL `except Exception` fallback blocks in `doc_qa_service.py` (never swallowed into `_fallback_answer`).
  2. Require `verify_read_snapshot_active` BEFORE the `skipped_llm_not_configured` early return (`L125-130`), BEFORE LLM prompt submission (`L158-160`), and BEFORE returning final answer/citations (`L183`).

### `BLOCKER-9A-03` — `ReadSnapshot` Auth/Empty Semantics & Retrieval/History Filtering Underspecifications
- **Conflict**:
  1. **`§2.1 L47-50` & `§2.2 L54`**:
     - `§2.1 L47` states `When operator_id is supplied (or require_auth_version=True): lock/read admin_users ... and require is_active = TRUE AND auth_version == expected_auth_version`. If a caller supplies `operator_id=7` with `expected_auth_version=None, require_auth_version=False`, comparing `auth_version == None` rejects valid non-enforced requests. Likewise `§2.2 L54` must only check `admin_users` when `operator_id is not None or require_auth_version` (failing closed when `require_auth_version=True` and either ID or version is missing, and checking `auth_version` when `expected_auth_version is not None or require_auth_version`).
     - `§2.1 L48` omits `LOWER(knowledge_base_documents.status) <> 'deleted'` (present in `adminstore/publication.go:127` & `publication_service.py:261`), omits whether `0` matching published documents returns an empty active `ReadSnapshot` (`allowed_docs={}`, `pin_ids=[]`) rather than an error (`OV9-03` branch 6), and leaves optional `'retired'` replay `manifest_ids` parameter unspecified (`L50`).
  2. **`§5.1 L106` & `§5.2 L109`**:
     - In `retrieval_orchestrator.py:662`, `_record_to_item` allows `"content_revision": None` on unbackfilled Neo4j chunks. Contract `§5.1 L106` (`when chunk_id / content_revision present`) would pass `content_revision=None` through if `read_snapshot` is active; when `allowed.chunk_revisions` is non-empty for `(kb_id, doc_id)`, require `chunk_id in allowed.chunk_revisions` AND `content_revision is not None` AND `int(content_revision) == int(allowed.chunk_revisions[chunk_id])`.
     - In `retrieval_orchestrator.py:158-183`, `filter_candidates_by_read_snapshot` MUST execute BEFORE `rerank_service.rerank` and BEFORE `[:top_k]` truncation (and re-run post-rerank), and MUST recompute `entity_names` from projected `graph_entities` when present so `B_ONLY` names do not leak via `entity_names`.
     - In `doc_qa_service.py:860-868`, `_normalize_conversation_history` strips all keys except `role` and `content`. Therefore `filter_history_by_read_snapshot(conversation_history, read_snapshot)` MUST run **BEFORE** `_normalize_conversation_history`, with explicit inspected turn metadata keys (`kb_id`/`doc_id`/`generation` and nested `citations`/`sources`/`source_docs`), and `DocQAService.answer` must avoid altering `retrieval_orchestrator.retrieve(...)` kwargs when `read_snapshot is None` so existing mocks (`check_internal_delegation_unit.py:328`) keep passing cleanly.
- **Required V2 Fix**: Pin all of the exact `§2.1`, `§2.2`, `§5.1`, and `§5.2` behaviors above in Contract V2.

---

## 3. Non-Blocking Stage 9B Implementation Advisories (`ADV-9A-01` .. `ADV-9A-02`)

1. **`ADV-9A-01` (Static Boundary & Engine Isolation Guards)**: Every new Python test under `backend/tests/` constructing SQLAlchemy engines (`create_engine`/`SessionLocal`/`Base.metadata.create_all`) MUST pin `GRAPHINSIGHT_BACKEND_ENV_FILE`, explicit `ADMIN_DATABASE_URL` (`sqlite://...`), and `if engine.dialect.name != "sqlite": raise SystemExit(9)` (`check_migration_cleanup_guards.py:720-875`). `retrieval_orchestrator.py` and `doc_qa_service.py` must not import `admin.services.config_service` or `admin.database.SessionLocal` directly (`check_runtime_config_boundary_unit.py:74-82`).
2. **`ADV-9A-02` (`§6` `verify_citation_dimensions` & `evaluate_fixed_quality_suite` Schema)**: Pin exact field names for `verify_citation_dimensions` (`resource_exists`, `version_matches`, `authorized`, `evidence_supported`, `citation_valid`, per-dimension rates `{resource_rate, version_rate, auth_rate, support_rate}`) and `evaluate_fixed_quality_suite` (`cases_total=6`, `threshold_signoff_status="UNSIGNED_NOT_CLAIMED_PASSED"`, `unverified_dimensions`) so `OV9-04`/`OV9-05` assertions stay unambiguous.

---

## 4. Verdict & Scope Integrity Confirmation

- **Pre-Code Verdict**: **`CHANGES_REQUIRED`** (re-submit Stage 9 Contract V2 closing `BLOCKER-9A-01`..`BLOCKER-9A-03` before `$WT9` implementation).
- **Scope Integrity**: Strictly read-only audit; `$WT9` does not exist; `$WT8` (`117` entries), `$WT3..$WT7`, formal contracts, and main repo source directories remain untouched.
