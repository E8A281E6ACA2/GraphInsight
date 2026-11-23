# GI-WO-040.03 Independent Non-Author Pre-Code Contract Re-Review V2 (Stage 5 Step 5A.2)

- **Verdict**: `ACCEPT_GI_WO_040_03_CONTRACT_FOR_STAGE5B_IMPLEMENTATION`
- **Review Date (UTC)**: 2026-11-22
- **Reviewer**: `gi_nonauthor_reviewer` (`antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Author / Operator**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Reviewed Target (Rev 2)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md`
  - **Bytes**: `58260` (`439` lines)
  - **SHA-256**: `f0fcf1015df947d2344d1c05be9c78314a73b3decd97e1a65f5b2da80d01afd0`
- **Preserved Prior V1 Review**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_20261122.md`
  - **Bytes**: `20301`, **SHA-256**: `f6d0b0e502f41a8779240cb598628b3d8de9c9a0a92c6bce1e7f1c2f5843198b` (`CHANGES_REQUIRED`, untouched)
- **Base Stage 4 Worktree (`$WT4`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-02-auth-version` (detached `HEAD` at `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + Stage 4 `GI-WO-040.02` overlay)
- **Audit Mode**: Strictly read-only inspection (no source/test/contract/worktree/ledger/V1 mutations, no Docker/DB queries, no builds or business tests executed; only file reads, `stat`/`sha256sum`, `git status`/`rev-parse`, and stdlib `python3 -I` hash verification).

---

## 1. Executive Summary

Revision 2 of `GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md` (`58260` bytes, `439` lines, SHA-256 `f0fcf1015df947d2344d1c05be9c78314a73b3decd97e1a65f5b2da80d01afd0`) **cleanly and completely resolves all five blocking findings (`BLOCKER-5A-01`..`BLOCKER-5A-05`) and incorporates both advisories (`ADV-5A-01`..`ADV-5A-02`)** identified in the V1 review without introducing new contradictions against `$WT4` code, invariants, or tests.

Every mandatory §1.3 anchor (`67 / 67` rows) now verifies byte-for-byte on disk with valid 64-character SHA-256 digests (`0` mismatches). The `scope_hash` canonicalization across Go/Python, non-spoofable `execution_plane` DB/HTTP gate, DB-first migration & rollout sequence (`--action migrate|rollback` + `jobs_test.go` tail-column preservation + atomic `(requested_by, requested_auth_version)` reset), in-executor checkpoint threading (`execute_job` -> runners), and `/api/docqa/health` non-escalation rules are unambiguous and ready for Stage 5B implementation under `ADV-5B-01`..`ADV-5B-02`.

---

## 2. Independent Hash & Baseline Verification (§1.3 Audit)

1. **Target & Preserved V1 Artifacts**:
   - Revised contract verified at `58260` bytes (`439` lines), SHA-256 `f0fcf1015df947d2344d1c05be9c78314a73b3decd97e1a65f5b2da80d01afd0`.
   - Prior V1 review verified untouched at `20301` bytes, SHA-256 `f6d0b0e502f41a8779240cb598628b3d8de9c9a0a92c6bce1e7f1c2f5843198b`.
2. **Full §1.3 Anchor Verification (`67 / 67` Exact Match)**:
   - Programmatic verification (`python3 -I`) of all `67` rows (`8` Formal / Stage 4–5 docs under `$REPO`, `31` Go files under `$WT4`, `28` Python files under `$WT4`) returned **`Total mismatches: 0 / 67`** and confirmed every digest is 64 lowercase hex characters:
     - `go-backend/internal/authz/client.go` fixed to `381` B / `31e5e067de998975460f72d392e496bb2c89575c5a1496f85e7ff8f2c2aa5a96`.
     - `backend/tests/check_admin_public_routes_removed_unit.py` fixed to `2169` B / `0b802da71daa5ac4a5a04d0e58bd923801be459629d85f8812b1805f46e96dd7`.
     - Newly bound anchors (`jobs.go`, `reindex_queue.go`, `jobs_test.go`, `models.py`, `migrate_add_auth_version.py`, `scope_contract.py`, `job_runtime.py`, `doc_qa_service.py`, `run_migration_rollback_smoke.py`, `p6_disposable_pg_driver.py`, and V1 review `GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_20261122.md`) all match disk byte-for-byte.

---

## 3. Blocker & Advisory Closure Verification Matrix

| Prior Finding | Verification Against Revised Contract & `$WT4` Codebase | Status |
|---|---|---|
| **`BLOCKER-5A-01`** (`scope_hash` & multi-KB narrowing / `vector/delete-doc`) | §3.3 Rule 4 (`lines 250-257`), §4.2 (`lines 277-282`), §6.2 Items 2–3 (`lines 389-392`), and `OV5-02`/`OV5-04`: Go unconditionally rewrites forwarded JSON body `kb_id=nil`, `kb_ids=effectiveKBIDs` in `buildNativeDocQAHandler`, `buildNativeDeepResearchHandler`, and `buildNativeNL2CypherGenerateHandler` (mirroring `admin_qa_diagnostics_native.go:81-83`) and strips `kb_id`/`kb_ids`/`tenant_id`/`project_id` from forwarded `rawQuery` on KB-scoped forwards (while preserving non-scope flags such as `probe_llm`). On Python, `docqa`, `deep-research`, `nl2cypher`, `retrieval-diagnostics`, AND `internal_vector_delete_doc` (`vector_internal.py`) all derive `(tenant_id, project_id, kb_ids)` via `resolve_request_scope(request, payload)` (`scope_contract.py`), verifying header/body `kb_id` agreement and non-empty parent `tenant_id`/`project_id` on `vector/delete-doc`, while hashing empty `""\|""` parents consistently when omitted on `docqa`/`nl2cypher`. Verified compatible with `orchestrator_handlers_test.go` (`TestDocQARouteWritesBusinessAudit`, `TestDeepResearchRouteWritesBusinessAudit`, `TestOrchestratorNL2CypherRoutes`). | **CLOSED** |
| **`BLOCKER-5A-02`** (Non-spoofable `execution_plane` & `F-A05` gate) | §4.3 (`lines 285-299`), §7.1 (`lines 402-403`), and `OV5-08`: Introduces server-owned `execution_plane VARCHAR(20) NOT NULL DEFAULT 'user'` (`chk_admin_jobs_execution_plane CHECK (execution_plane IN ('user', 'system'))`, zero secondary index, SQLAlchemy `server_default=text("'user'")`). Unconditionally strips client keys (`"plane"`, `"execution_plane"`, `"system_maintenance"`, `"requested_auth_version"`) on all public HTTP job creation/retry entrypoints (`admin_jobs_native.go`, `documents_native.go`) and hardcodes `ExecutionPlane = "user"`. Restricts `execution_plane = "system"` solely to non-HTTP Go `adminstore.CreateSystemMaintenanceJob` (rejected for `build_graph`/`reindex_chunks`, failing closed if `SystemGovernanceEnabled == false`, optionally recording `requested_by = actorOriginUID` for attribution). User-plane jobs with `requested_by == NULL` fail closed and never escalate to `"system"`. | **CLOSED** |
| **`BLOCKER-5A-03`** (DB-first rollout, CLI flags, `jobs_test.go`, atomic retry/reset) | §5.3 Item 2 (`lines 352-356`), §6.1 Item 5 (`line 376`), §7.1 (`lines 398-409`), and `OV5-07`/`OV5-10`: Standardizes `migrate_add_job_auth_version.py` on `--action migrate\|rollback` + `--dry-run` (paired with `check_migrate_add_job_auth_version_rollback_unit.py` in `run_migration_rollback_smoke.py`). Orders DB migration (`--action migrate`) strictly BEFORE Go binary deployment (preventing `42703` across all 6 `jobColumns` queries) and binary downgrade BEFORE `--action rollback`. Inserts `requested_auth_version` and `execution_plane` immediately after `requested_by` and BEFORE `targets_hash` in `jobColumns`/`scanJobItem`, keeping `targets_hash` final as asserted by `jobs_test.go:130-146`. Mandates atomic `(requested_by, requested_auth_version)` updates on `CreateJob`, `EnqueueReindexChunks`, `RetryJob`, and `resetReindexJob` (failing closed under `AuthVersionEnforce=true` if absent; preserving P6 legacy `AuthVersionEnforce=false` and `server_default=text("'user'")` `INSERT` compatibility in `p6_disposable_pg_driver.py` and `p6_disposable_pg_integration_test.go`). | **CLOSED** |
| **`BLOCKER-5A-04`** (In-executor worker checkpoints & `docqa/health` boundaries) | §4.2 Row 3 (`line 279`), §5.3 Items 1 & 3 (`lines 348-364`), and `OV5-04`/`OV5-07`: Threads injectable `verify_checkpoint: Optional[Callable[[str], None]] = None` through `JobService.run_job` -> `_execute_job_logic_with_guardrails` -> `execute_job` (`job_runtime.py:90`) -> runners immediately before irreversible side effects (`pre_extract` before extraction LLM batches & per-doc commits in `DocumentGraphService.build_graph`, `pre_file_delete` before `file_path.unlink()` and `pre_graph_clear` before `clear_document_graph` in `execute_clear_kb`, `pre_projection_write` before Neo4j `MERGE`/Milvus `upsert` in `chunk_projection_reindex.py:226,376`, `pre_index_ddl` before `DROP INDEX`/`CREATE FULLTEXT INDEX` in `execute_reindex`, plus `job_claim` and `job_pre_write`), raising non-retriable `JobAuthorizationRevokedError` (`0` auto-retries). Tightens `GET /api/docqa/health`: external `/api/docqa/health` ONLY mints `plane="user"` (`perm="monitor:read"`) and fails closed (`401 MISSING_USER_CONTEXT`) when unauthenticated under `InternalAuthEnforce=true` (even if `RBACEnforceBusinessAPI=false`); `system:docqa:health` is restricted to Go server-internal probe helper; `probe_llm=true` executes `verify(checkpoint="pre_llm")` before `_request_llm_json`. | **CLOSED** |
| **`BLOCKER-5A-05`** (§1.3 SHA-256 typos) | Both 63-char digests in §1.3 corrected; all `67 / 67` bindings match disk 100%. | **CLOSED** |
| **`ADV-5A-01` & `ADV-5A-02`** (ORM/P6 parity, AST guards, `jti`/`sub`) | Incorporated cleanly in §3.2, §5.2, §6.1 Items 5–6, §7.2 Item 3, and `OV5-03`/`OV5-05`/`OV5-10`. | **CLOSED** |

---

## 4. Non-Blocking Implementation Advisories for Stage 5B (`ADV-5B-01`..`ADV-5B-02`)

1. **`ADV-5B-01` (Preserve Optional Body Fields Like `document_ids` During Go Body Canonicalization)**:
   - In `backend/api/routes/doc_qa.py:56-65`, `DocQARequest` defines `document_ids: List[str] | None = None`, whereas `publicDocQAPayload` in `go-backend/internal/httpserver/docqa_native.go:25-33` does not declare a `DocumentIDs` field. When rewriting `kb_id`/`kb_ids` on forwarded JSON bodies in `docqa_native.go` and `nl2cypher_native.go` (§6.2 Item 2), either declare `DocumentIDs []string \`json:"document_ids,omitempty"\`` cleanly across the request structs (matching Python schemas) or patch `kb_id`/`kb_ids` on a decoded `map[string]interface{}` copy so optional client fields are preserved untouched while `kb_id` is removed and `kb_ids` equals `effectiveKBIDs`.
2. **`ADV-5B-02` (Unit-Test Compatibility Under Middleware `clearPropagatedAuthContext` vs `InternalAuthEnforce=false`)**:
   - In `go-backend/internal/httpserver/orchestrator_handlers_test.go:701, 734`, `TestOrchestratorNL2CypherRoutes` calls `attachAllowedTestAuth` (`RBACEnforceBusinessAPI=false` with `fakeAdminUserStore` populating Go-authoritative `x-authz-permission: nl2cypher:use` via `propagateAuthzResult`) and asserts upstream observes `x-authz-permission == "nl2cypher:use"`. Ensure §6.2 Item 1 strips *client-inbound* spoofed `Authorization`, `X-Go-Internal-Token`, `X-Go-Orchestrator`, `X-Go-Proxy`, `x-authz-*`, `x-auth-user-*` prior to `guard`/Go-authoritative propagation (already enforced by `authz_middleware.go:136::clearPropagatedAuthContext` on `guard.wrap` routes) and forwards Go-authoritative values cleanly so legacy `InternalAuthEnforce=false` tests (`orchestrator_handlers_test.go`, `proxy/client_test.go`, `orchestrator/client_test.go`) remain green alongside `OV5-01`..`OV5-10`.

---

## 5. Final Verdict

**`ACCEPT_GI_WO_040_03_CONTRACT_FOR_STAGE5B_IMPLEMENTATION`**

`GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md` (`58260` bytes, SHA-256 `f0fcf1015df947d2344d1c05be9c78314a73b3decd97e1a65f5b2da80d01afd0`) is approved as the authoritative pre-code specification for Stage 5B implementation (`gi_operator`) and Stage 5C independent QA / non-author review (`OV5-01`..`OV5-10`), subject to `ADV-5B-01`..`ADV-5B-02`.
