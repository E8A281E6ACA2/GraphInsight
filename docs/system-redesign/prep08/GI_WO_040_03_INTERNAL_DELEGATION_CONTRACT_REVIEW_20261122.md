# GI-WO-040.03 Independent Non-Author Pre-Code Contract Review (Stage 5 Step 5A.2)

- **Verdict**: `CHANGES_REQUIRED`
- **Review Date (UTC)**: 2026-11-22
- **Reviewer**: `gi_nonauthor_reviewer` (`antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Author / Operator**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Reviewed Target**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md`
  - **Bytes**: `47316` (`403` lines)
  - **SHA-256**: `86c3b877457a44b77faf5670ffc6bc67c5dad773fcb50d5246ad8450422ccb16`
- **Base Stage 4 Worktree (`$WT4`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-02-auth-version` (detached `HEAD` at `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + Stage 4 `GI-WO-040.02` overlay)
- **Audit Mode**: Strictly read-only inspection (no source/test/contract/worktree/ledger mutations, no Docker/DB queries, no builds or business tests executed; only file reads, `stat`/`sha256sum`, `git status`/`rev-parse`, and stdlib `python3 -I` hash verification).

---

## 1. Executive Summary

`GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md` defines a solid architectural direction for `GI-WO-040.03` (`N-040.03`): HS256 realm separation (`INTERNAL_SERVICE_SECRET != ADMIN_SECRET_KEY`), non-bool strict integer claim decoding, `now >= exp` rejection without clock-skew extension, exact `rbac_seed.go` permission reconciliation (`nl2cypher:use`, `kb:delete`, `monitor:read`), preservation of the 7 Python `/api/internal/*` paths without Go→Python authorize regressions, single-transaction `REPEATABLE READ READ ONLY` verification at Go `POST /api/v1/internal/delegation/verify`, and explicit `NOT_PROVED` boundaries aligned with `DEPENDENCY_GAP_AUDIT_040_03.md`.

However, an independent code-grounded verification against `$WT4` revealed **5 concrete blocking issues (`BLOCKER-5A-01`..`BLOCKER-5A-05`)** and **2 non-blocking implementation advisories (`ADV-5A-01`..`ADV-5A-02`)** that must be corrected in the contract before Stage 5B implementation begins:

1. **`BLOCKER-5A-01`**: `scope_hash` and multi-KB narrowing contradiction across `docqa_native.go` / `nl2cypher_native.go` vs `scope_contract.py` (`KB_CROSS_SCOPE`), plus undefined `(tenant_id, project_id, kb_ids)` derivation for `POST /api/internal/vector/delete-doc` (`VectorDeleteDocRequest` lacks `tenant_id`/`project_id`).
2. **`BLOCKER-5A-02`**: Missing authoritative persistence/anti-spoofing specification for `system`-maintenance `clear_kb` / `reindex` jobs (`admin_jobs` has no `plane` column and `admin_jobs_native.go` stores user-supplied `payload.Payload`), creating an `F-A05` user→system privilege escalation ambiguity.
3. **`BLOCKER-5A-03`**: Broken §7.1 DB-vs-binary rollout order (deploying Go whose `jobColumns` queries `requested_auth_version` before `migrate_add_job_auth_version.py` triggers PG `42703`), inconsistent CLI flags (`--apply`/`--rollback` vs repo standard `--action migrate|rollback`), unaddressed `jobs_test.go` tail-column pin (`last == "targets_hash"`), and non-atomic `(requested_by, requested_auth_version)` reset in `RetryJob` / `resetReindexJob`.
4. **`BLOCKER-5A-04`**: Incomplete mid-execution worker checkpoint positioning (`job_service.py` calls `execute_job` which deletes files and writes Neo4j/Milvus/LLM *before* `JOB_STATUS_SUCCEEDED` writeback) and missing Go caller/guard rules for `GET /api/docqa/health` (`RBACEnforceBusinessAPI=false` fallback & `probe_llm=true`).
5. **`BLOCKER-5A-05`**: Two truncated 63-character SHA-256 hashes in §1.3 (`go-backend/internal/authz/client.go` at line 49 and `backend/tests/check_admin_public_routes_removed_unit.py` at line 92; remaining `54/56` anchors matched verbatim).

---

## 2. Independent Hash & Baseline Verification (§1.3 Audit)

### 2.1 Contract & Worktree Integrity
- Reviewed contract verified at `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md`: `47316` bytes, `403` lines, SHA-256 `86c3b877457a44b77faf5670ffc6bc67c5dad773fcb50d5246ad8450422ccb16`.
- `$WT4` verified detached at `5291ecd81c22c1c639e126c4aee85dd0a83551aa` with Stage 4 `GI-WO-040.02` overlay intact and unmodified.

### 2.2 Full Verification of All 56 Anchor Rows in Contract §1.3
Programmatic verification of every row in §1.3 (`7` Formal/Stage-4 docs under `$REPO` + `49` Go/Python files under `$WT4`):
- **54 / 56 matched byte-for-byte and exact 64-char SHA-256** (including `AUTH_GENERATION_CONTRACT.md` `10211` B, `NEW_TASKS.json` `124531` B, `FAILURE_FIXTURES.json` `477326` B, `DEPENDENCY_GAP_AUDIT_040_03.md` `9016` B, and `47/49` `$WT4` files).
- **2 / 56 mismatches (`BLOCKER-5A-05`)**:

| Contract Line | File (`$WT4/...`) | Contract Size / SHA-256 | Verified Disk Size / SHA-256 | Defect |
|---:|---|---|---|---:|
| `49` | `go-backend/internal/authz/client.go` | `381` / `31e5e067de998975460f72d392496bb2c89575c5a1496f85e7ff8f2c2aa5a96` | `381` / `31e5e067de998975460f72d392e496bb2c89575c5a1496f85e7ff8f2c2aa5a96` | 63-char truncated hash (missing `e` before `496bb`) |
| `92` | `backend/tests/check_admin_public_routes_removed_unit.py` | `2169` / `0b802da71daa5ac4a5a04d0e58bd923801be459629d85f8812b1805f46e96dd` | `2169` / `0b802da71daa5ac4a5a04d0e58bd923801be459629d85f8812b1805f46e96dd7` | 63-char truncated hash (missing trailing `7`) |

---

## 3. Blocking Findings (`CHANGES_REQUIRED`)

### `BLOCKER-5A-01`: `scope_hash` & Multi-KB Narrowing / `vector/delete-doc` Scope Canonicalization Contradiction (§3.3 Rule 4, §4.2 Rows 1/2/5/6, §6.2)

- **Code Evidence (`$WT4`)**:
  1. `go-backend/internal/httpserver/docqa_native.go:104-121` (`POST /api/docqa`), `docqa_native.go:259-276` (`POST /api/docqa/deep-research`), and `go-backend/internal/httpserver/nl2cypher_native.go:93-106` (`POST /api/nl2cypher`) compute `effectiveKBIDs` via `guard.authorizeQAEffectiveKBIDs` (`qa_scope.go:52-132`) and populate narrowed headers via `buildScopedForwardHeaders(r, target, effectiveKBIDs)` (`orchestrator_handlers.go:394-411`), **while forwarding the unmodified raw client JSON `body`** (`payload.KBID` / `payload.KBIDs`). Unlike `admin_qa_diagnostics_native.go:81-83` (which explicitly sets `payload.KBID = nil; payload.KBIDs = effectiveKBIDs` and re-marshals `forwardBody`), `docqa_native.go` and `nl2cypher_native.go` leave the broader client-submitted KB list inside `body`.
  2. In Python, `backend/api/routes/doc_qa_internal.py:53,72` and `nl2cypher_internal.py:24` invoke `resolve_request_scope(request, payload)` (`backend/api/internal_access.py:79-92` → `backend/services/scope_contract.py:_resolve_kb_ids:89-118`), which collects non-empty KB sets across `(header, query, body)` and **raises `KB_CROSS_SCOPE` whenever `len(source_sets) > 1`**. Consequently, any multi-KB request narrowed by Go (`["kb-a", "kb-b"]` → `["kb-a"]`) fails in Python with `KB_CROSS_SCOPE` AND cannot satisfy `scope_hash` parity across header and body.
  3. On `POST /api/internal/vector/delete-doc`, `documents_native.go:62-106` (`buildVectorCleanupHeaders` / `requestVectorCleanup`) sends `x-tenant-id: kb.TenantID`, `x-project-id: kb.ProjectID`, `x-kb-id: kb.ID` **only in HTTP headers** while the JSON body (`VectorDeleteDocRequest` in `backend/api/routes/vector_internal.py:15-19`) contains only `{doc_id, kb_id}` (no `tenant_id` or `project_id`) and `internal_vector_delete_doc` does not call `resolve_request_scope`.
  4. On `docqa` / `deep-research` / `nl2cypher`, `authorizeQAEffectiveKBIDs` (`qa_scope.go:52-132`) does not query `knowledge_bases`, so `target.TenantID` and `target.ProjectID` remain `""` whenever the caller sends only `kb_id`/`kb_ids`.
- **Required Contract Fix**:
  - Mandate in §6.2 / §4.2 that `docqa_native.go` (`buildNativeDocQAHandler`, `buildNativeDeepResearchHandler`) and `nl2cypher_native.go` (`buildNativeNL2CypherGenerateHandler`) rewrite forwarded JSON body `kb_id`/`kb_ids` to `effectiveKBIDs` (matching `admin_qa_diagnostics_native.go:81-83`) and omit conflicting query `kb_id`/`kb_ids` if present on upstream requests so Go-minted token `scope`, forwarded headers, and forwarded body agree.
  - Explicitly define in §3.3 Rule 4 how Python derives `(tenant_id, project_id, kb_ids)` for `expected_scope_hash` on every scoped route — specifically requiring `internal_vector_delete_doc` (`vector_internal.py`) to call `resolve_request_scope(request, payload)` (or extract validated `header_scope_map` + body `kb_id` parity check) so `kb.TenantID` / `kb.ProjectID` / `kb.ID` match the Go-signed `scope_hash`, and explicitly verifying `expected_scope_hash` with `tenant_id=""` / `project_id=""` when `docqa`/`nl2cypher` omit parent scope headers.

---

### `BLOCKER-5A-02`: Unspecified Authoritative Marker & Anti-Spoofing Gate for System-Maintenance `clear_kb` / `reindex` (§4.3 Rows 3–4, §5.3 Item 2, `OV5-08`)

- **Code Evidence (`$WT4`)**:
  - `AdminJob` (`backend/admin/models.py:166-197`) has no `plane` / `execution_plane` column, and contract §5.3 Item 2 (`line 335`) only adds `requested_auth_version BIGINT NULL`.
  - `admin_jobs_native.go:235-257, 520-526` (`POST /api/v1/admin/jobs/clear-kb`, `/api/v1/admin/jobs/reindex`) decodes user-controlled JSON `payload.Payload` straight into `admin_jobs.payload` (`freezeJobPayloadScope` only overwrites `kb_id`, `tenant_id`, `project_id`, `purge_graph`).
- **Security / Design Gap (`F-A05` Escalation Risk)**:
  - §4.3 (`lines 272-273`) classifies `clear_kb` and `reindex` as *"`user` by default; `system` ONLY if explicitly marked system maintenance"* and `OV5-08(c)` (`line 401`) tests disabled `SYSTEM_GOVERNANCE_ENABLED=false` on a system maintenance operation.
  - Because the contract does **not** specify (1) where the `system`-maintenance marker is stored, (2) that public HTTP job creation endpoints (`/api/v1/admin/jobs/*`) MUST strip/reject any client-supplied `plane` / `system_maintenance` field inside `payload.Payload`, (3) what Go control-plane / internal authority is permitted to enqueue a `system`-mode maintenance job with `actor_origin_uid = requested_by`, and (4) that legacy rows with `requested_by == NULL` NEVER fall back to `system` under `INTERNAL_AUTH_ENFORCE=true`, a naive Step 5B implementation checking `payload.get("plane")` would allow any user with `kb:delete` or `job:manage` to inject `"plane": "system"` and bypass subsequent user revocation (`F-A05`).
- **Required Contract Fix**:
  - Either: (a) add an explicit non-user-writable `execution_plane VARCHAR(20) NOT NULL DEFAULT 'user'` column (with migration & Go/ORM stripping/enforcement) OR a Go-sanitized server-stamped field stripped unconditionally from inbound `adminJobCreatePayload.Payload` on all user HTTP routes, AND (b) specify the exact trusted path allowed to create a `system`-maintenance `clear_kb`/`reindex` job (while guaranteeing `requested_by == NULL` user jobs fail closed under `INTERNAL_AUTH_ENFORCE=true`).

---

### `BLOCKER-5A-03`: Broken §7.1 Rollout Order, Wrong Migration CLI Flags, `jobs_test.go` Tail Pin, and Non-Atomic Retry/Reset Attribution (§5.3, §7.1)

- **Code Evidence (`$WT4`)**:
  1. **Outage-inducing rollout order in §7.1 (`line 373`)**: `go-backend/internal/adminstore/jobs.go:34-51` (`jobColumns`) is shared by all 6 job SQL `SELECT`/`RETURNING` statements (`jobs.go:168, 228, 287, 320, 354, 622`; `reindex_queue.go:244, 261, 323`). Yet §7.1 Item 2 (`line 373`) states *"Deploy Go ... first"* without requiring `migrate_add_job_auth_version.py` to run **before** deploying the Go binary that selects `requested_auth_version`. Deploying Go before the DB column exists immediately breaks `/api/v1/admin/jobs*` with PostgreSQL SQLSTATE `42703`.
  2. **CLI flag mismatch in §7.1 (`lines 369-370`)**: Specifies `--apply` and `--rollback`, whereas `$WT4` migration scripts (`backend/admin/migrate_add_auth_version.py:161-162`, `migrate_jobs_targets_hash.py:155`, `migrate_job_worker_lease.py:193`) use **`--action migrate|rollback` (+ `--dry-run`)**.
  3. **Pinned column order in `go-backend/internal/adminstore/jobs_test.go:139-145`**: `TestJobColumnsAndScanTargetsStayAligned` explicitly fails if `targets_hash` is not the **last** column of `jobColumns` (`last != "targets_hash"` / `*sql.NullString`). Appending `requested_auth_version` after `targets_hash` breaks `go test ./...` unless `requested_auth_version` is inserted *before* `targets_hash` (e.g., immediately after `requested_by`) or `jobs_test.go` is updated in scope.
  4. **Non-atomic `(requested_by, requested_auth_version)` reset in `RetryJob` / `resetReindexJob`**: `adminstore/reindex_queue.go:308-324` (`resetReindexJob`) currently does not update `requested_by` at all, and `adminstore/jobs.go:223` (`RetryJob`) uses `COALESCE($3, requested_by)`. Under §5.3 (`line 335`), if Operator B (`uid=8, av=2`) retries/resets a failed/cancelled job originally submitted by Operator A (`uid=7, av=1`), updating `requested_auth_version` without atomically updating `requested_by` (or failing closed if caller auth context is missing when `AuthVersionEnforce=true`) produces corrupted `(uid=7, av=2)` pairs or locks out authorized retries after Operator A is revoked.
- **Required Contract Fix**:
  - Standardize `migrate_add_job_auth_version.py` on `--action migrate|rollback` (+ `--dry-run`) and update §7.1 Item 2 rollout order to explicitly run **`migrate_add_job_auth_version.py --action migrate` BEFORE Go binary rollout**.
  - Specify placing `requested_auth_version` before `targets_hash` (preserving `TestJobColumnsAndScanTargetsStayAligned`) OR explicitly scoping `jobs_test.go` updates.
  - Specify in §5.3 Item 2 that `CreateJob`, `EnqueueReindexChunks`, `RetryJob`, and `resetReindexJob` atomically write/update `(requested_by, requested_auth_version)` as an indivisible pair from the verified caller (failing closed if `AuthVersionEnforce=true` and operator auth version is absent).

---

### `BLOCKER-5A-04`: Mid-Flight Worker Checkpoints Relative to Side Effects (`execute_job`) & `GET /api/docqa/health` Plane / `probe_llm` Rules (§4.2 Row 3, §5.3, `OV5-07`)

- **Code Evidence (`$WT4`)**:
  1. In `backend/admin/services/job_service.py:877-912` and `backend/services/job_runtime.py:90-345`, `execute_job` runs inside a `ThreadPoolExecutor` and executes **irreversible side effects and outbound LLM calls before returning**: `execute_build_graph` calls `DocumentGraphService().build_graph` (`llm_entity_extractor`, `llm_relation_extractor`, Neo4j/Milvus writes), `execute_clear_kb` unlinks files and invokes `clear_document_graph` (Neo4j + Milvus wipe), `execute_reindex_chunks` mutates Neo4j/Milvus/chunk projections, and `execute_reindex` executes `DROP INDEX` / `CREATE FULLTEXT INDEX`. Placing `checkpoint="job_pre_write"` only in `job_service.py` after `execute_job` returns (before updating `admin_jobs.status = 'succeeded'`) leaves mid-execution deletions, graph/vector writes, and extraction LLM calls unguarded.
  2. For `GET /api/docqa/health`: `handlers.go:418` wraps `buildNativeDocQAHealthHandler` (`docqa_native.go:355-395`) with `guard.wrap("monitor:read", ...)`, which permits unauthenticated calls when `RBACEnforceBusinessAPI=false` (`authz_middleware.go:138-146`) with empty `x-auth-user-*` headers. Meanwhile `doc_qa_service.py:598` (`diagnose(probe_llm=probe_llm)`) dispatches an outbound LLM call (`_request_llm_json`) when `probe_llm=true`.
- **Required Contract Fix**:
  - Specify threading an injectable verifier check inside `execute_job` / `build_graph` / `clear_kb` / `reindex_chunks` / `reindex` **immediately prior to irreversible file/Neo4j/Milvus commits and extraction LLM batches** (in addition to `job_claim` and final completion writeback) so `OV5-07` genuinely guarantees *"commits 0 unauthorized projection writes"* on mid-flight revocation.
  - Clarify §4.2 Row 3 (`GET /api/docqa/health` → `GET /api/internal/docqa/health`): explicitly forbid unauthenticated external `/api/docqa/health` requests (e.g., under `RBACEnforceBusinessAPI=false`) from auto-minting `plane="system"` (`system:docqa:health`) tokens (unauthenticated calls fail closed when `InternalAuthEnforce=true`), identify which internal Go probe triggers `system:docqa:health`, and state whether `probe_llm=true` triggers a `pre_llm` / `SystemGovernanceEnabled` gate before `_request_llm_json`.

---

### `BLOCKER-5A-05`: Two Truncated 63-Char SHA-256 Bindings in §1.3

- Update §1.3 lines 49 and 92 to full 64-char SHA-256 digests (`31e5e067de998975460f72d392e496bb2c89575c5a1496f85e7ff8f2c2aa5a96` for `go-backend/internal/authz/client.go`, and `0b802da71daa5ac4a5a04d0e58bd923801be459629d85f8812b1805f46e96dd7` for `backend/tests/check_admin_public_routes_removed_unit.py`).

---

## 4. Non-Blocking Advisories for Stage 5B / 5C (`ADV-5A-01`..`ADV-5A-02`)

1. **`ADV-5A-01` (ORM Index Parity, Python Guard Compliance & Disposable P6 Compatibility)**:
   - On `AdminJob` (`backend/admin/models.py`), `requested_auth_version = Column(BigInteger, nullable=True)` MUST NOT carry `index=True` (consistent with `targets_hash` comment at `models.py:182-184` so SQLite `ALTER TABLE ... DROP COLUMN` rollback succeeds cleanly).
   - Any new Python test file under `backend/tests/check_*.py` building SQLAlchemy engines MUST satisfy `check_migration_cleanup_guards.py` (`GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL`, fail-closed `engine.dialect.name` check, and `--authorize`/`--confirm` + non-shared ports for disposable PG tests).
   - Verify `backend/tests/check_m5_p6_disposable_pg.py` remains green after `AdminJob` gains `requested_auth_version` (`p6_disposable_pg_driver.py` uses `Base.metadata.create_all` before rolling back only `targets_hash`; also ensure `p6Harness` works cleanly when `InternalAuthEnforce=true` or explicitly configure unit/P6 harness flags cleanly).
2. **`ADV-5A-02` (`jti` Replay Posture & `sub` Cross-Check Clarity)**:
   - Schemas A/B/C include `jti`, while no distributed replay cache is specified in Stage 5B. Add a short clarifying note in §3.2 / §7.2 that `jti` is mandatory non-empty claim & structured audit correlation (`NOT_PROVED` stateful replay store in Stage 5B, mitigated via tight `exp` + `tid`/`route`/`method`/`scope_hash` binding + live `VerifyUserDelegation` check). Also document `sub` matching behavior in §5.2 (`admin_users.username` vs `email` uniqueness / case-insensitive `EqualFold` parity with `admin_jwt.go`).

---

## 5. Checklist Assessment Summary

| Audit Dimension | Status | Notes |
|---|---|---|
| 1. §1.3 Hash & Baseline Bindings | **FAIL (`BLOCKER-5A-05`)** | 54/56 exact match; 2 lines (49, 92) have 63-char truncated SHA-256 digests. |
| 2. Cryptographic Realm & Decoder Rules (§2–§3) | **PARTIAL (`BLOCKER-5A-01`)** | Strong HS256 realm separation, non-bool int64, `now >= exp`, skew rule; `scope_hash` input derivation & narrowed body parity need fixes. |
| 3. 7-Route Inventory, RBAC Codes & Sanitization (§4, §6) | **PARTIAL (`BLOCKER-5A-01`, `BLOCKER-5A-04`)** | Exact `rbac_seed.go` perms & 7-route preservation strong; header sanitization thorough; `docqa`/`nl2cypher` body narrowing and `docqa/health` `system` plane boundaries need tightening. |
| 4. Go Verify Endpoint & Worker Compatibility (§5, §7.1) | **FAIL (`BLOCKER-5A-03`, `BLOCKER-5A-04`)** | RR-RO single snapshot and route placement outside `/api/v1/admin/*` are sound; DB-first rollout order, `--action migrate|rollback`, `jobs_test.go` column order, `(requested_by, requested_auth_version)` reset, and in-executor checkpoints need fixes. |
| 5. User/System Separation & Out-of-Scope Honesty (§4.3, §7.2, §8) | **PARTIAL (`BLOCKER-5A-02`)** | §7.2 `NOT_PROVED` honesty is exemplary; `admin_jobs` system-maintenance marker & anti-spoofing gate require explicit specification before Stage 5B. |

---

## 6. Re-Review Condition

Upon `gi_operator` revising `GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md` to close `BLOCKER-5A-01`..`BLOCKER-5A-05` (with updated §1.3 SHA-256 bindings and clarified `scope_hash` / anti-spoofing / rollout / worker checkpoint specs), submit the updated contract path and SHA-256 for fast Non-Author Step 5A.2 re-review prior to Stage 5B implementation.
