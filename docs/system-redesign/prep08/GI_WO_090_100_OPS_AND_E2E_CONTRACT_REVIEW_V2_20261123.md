# Stage 12 Pre-Code Non-Author Contract V2 Review (`GI-WO-090.01..03`, `GI-WO-100.01..03`)

- **Review ID**: `GI_WO_090_100_OPS_AND_E2E_CONTRACT_REVIEW_V2_20261123`
- **Audited Artifact**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_V2_20261123.md` (`42320` B, `227` lines, SHA-256 `ab7b0da7f5667380b9bad4f1fe73a164c36c56610ad374cb8d9fb76af34851b1`)
- **Preserved Prior Revisions (Untouched)**:
  - V1 Contract: `GI_WO_090_100_OPS_AND_E2E_CONTRACT_20261123.md` (`30622` B, `197` lines, SHA-256 `6e45e9960b8cdb60b17d1f09a8779ae3d32ab33f1c024c60dcecc7b0c5e7b617`)
  - V1 Review (`CHANGES_REQUIRED`): `GI_WO_090_100_OPS_AND_E2E_CONTRACT_REVIEW_20261123.md` (`15206` B, `88` lines, SHA-256 `24857370845f3315faee88b9e5aaafc7438481cbc1da6dad9e7bddc4977653fc`)
- **Reviewer**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-23`
- **Inspected Baseline Worktree (`$WT11`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `160` status entries, read-only; `$WT12` absent = `true`; `0` Docker/SQL/build/test executions)
- **Verdict**: `CHANGES_REQUIRED`

---

## 1. Executive Summary

Contract V2 closes `BLOCKER-12A-01`, `BLOCKER-12A-03`, `ADV-12A-01..03`, and the structural core of `BLOCKER-12A-02`.

However, V2 contains **four concrete blockers (`BLOCKER-12A-V2-01..04`)** that fail strict pre-code admission and must be fixed in Contract V3 before creating `$WT12`:
1. **`BLOCKER-12A-V2-01` (§2.3 #2, line 110)**: The `OpsWriteFreezeGuard` exempt route list names **8 routes that do not exist anywhere in `$WT11/go-backend/internal/httpserver`** (`0` matches on disk). Implementing `"Explicitly exempt ONLY:"` literally blocks every real Go read-only query/delegation `POST` route (`/api/query`, `/api/expand`, `/api/docqa`, `/api/docqa/deep-research`, `/api/nl2cypher`, `/api/v1/admin/qa/retrieval-diagnostics`, `/api/v1/internal/delegation/verify`) and real login/logout routes (`/api/v1/admin/auth/login`, `/api/v1/admin/auth/logout`) with `503 WRITE_FROZEN`, while wrongly intending to exempt `auth/register` (`RegisterAdminUser` inserts into `admin_users`).
2. **`BLOCKER-12A-V2-02` (§2.3 #1, line 104)**: `compute_frozen_state_digest(db)` hashes `"table schemas + row counts + ordered ID digests"` without excluding `ops_protocol_state` or append-only audit/log tables (`audit_event_ledger`, `audit_event_consumptions`, `admin_logs`). Because `begin_controlled_migration` mutates `ops_protocol_state` (`frozen_pre_digest`, `'migrating'`, `'aborted'`, `'MIGRATION_INTERRUPTED'`) and appends `ops_migration_started` + failure audit rows before `rollback_interrupted_migration` verifies `compute_frozen_state_digest(db) == frozen_pre_digest`, literal implementation guarantees `DIGEST_MISMATCH` (`F-O01-01`).
3. **`BLOCKER-12A-V2-03` (§2.3 #2, lines 107 & 109)**: Open-writer freeze coverage is asymmetric across Python vs Go and omits live mutating methods inside already-pinned §1.2a editable `adminstore` / `job_service.py` targets (`ClaimGeneration`/`RenewGenerationLeaseFenced`/`AppendStreamEventFenced`/`CompleteGenerationFenced` in `generations.go`; `CreateDocumentStaging`/`MarkDocumentStagingAbandoned` in `document_staging.go`; `RegisterAdminUser`/`ResetUserPassword`/`Batch*`/`*Profile*` in `users.go`; `retry_job`/`cancel_job` in `job_service.py`) as well as unpinned store mutators (`document_registry.go`, `reindex_queue.go`, `logs.go`).
4. **`BLOCKER-12A-V2-04` (§1.1 #1, line 26)**: Section 1 pins `36` file hashes (`10` frozen/global + `4` Python inventory + `19` editable + `3` read-only). `35/36` match `$WT11` byte-for-byte, but `go-backend/internal/adminstore/retrieval_mode_cas.go` (line 26) records a truncated **63-hex** string (`0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da06`, missing `4`) instead of the measured 64-hex SHA-256 `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`.

---

## 2. Verification Matrix (V1 Blockers/Advisories & Section 1 Hygiene)

| Item | Verification Target | Observed `$WT11` / V2 Result | Status |
|---|---|---|---|
| Section 1 Baseline Pinning | §1.1 #1 (`10` frozen/global), §1.1 #2 (`4` Python inventory), §1.2a (`19` editable), §1.2b (`3` read-only) | `35/36` SHA-256 pairs + all `22/22` §1.2 byte sizes match `$WT11`; **`1/36` defect**: `retrieval_mode_cas.go` line 26 is truncated to 63 hex (`...b16da06` vs actual `...b16da406`) -> **`BLOCKER-12A-V2-04`** | **FAIL (`35/36`)** |
| `BLOCKER-12A-01` | Drain lease resets & terminations (§3.1 #4, §3.2 #2) | `AdminJob` (`models.py:167-205`: `status`, `claim_epoch`, `claimed_by`, `claim_expires_at`, `last_heartbeat_at`, `started_at`, `version`, `error_message`) and `AdminJobTarget` (`models.py:207-236`: `state`, `claim_epoch`, `claimed_by`, `claim_expires_at`, `last_heartbeat_at`, `started_at`, `error_message`, no `version`) match §3.2 #2 verbatim (`job_service.py:1078-1255`). Stage 7 & Stage 10 lock orders and `terminateLockedGenWithFailureTx` (`generations.go:368`) / `_terminate_locked_gen_with_failure` (`generation_service.py:266`) match `$WT11` | **CLOSED** |
| `BLOCKER-12A-02` | `ops_protocol_state` Rank-0, `'default'` seed, PG-down fail-closed, `main.py` `OPS_STARTUP_READONLY` (§2.1–§2.3) | Schema/seed/Rank-0/PG-unavailable fail-closed & `main.py` `init_db()` bypass (`database.py:50-53`) are properly designed; **remaining writer/digest/exempt-route gaps split into `BLOCKER-12A-V2-01..03`** | **PARTIAL (`V2-01..03`)** |
| `BLOCKER-12A-03` | Supervisor partial GC resume on `state='cleaning'` (§4.1) | Separates `'retired'` (`claim_manifest_for_gc` -> `reconcile_manifest_gc`) from `'cleaning'` (`full_purged=False`, Stage 8 `§P1a` lock order, re-verifies holds/pins/retention/live targets/stagings/`gc_legs_json`, preserves or fenced-bumps `cleaning_epoch`, resumes `reconcile_manifest_gc` at `publication_service.py:1216`); explicit `system_principal_id`/`system_auth_version` supplied | **CLOSED** |
| `ADV-12A-01` | §1.2a Editable vs §1.2b Read-Only vs §6 | `quality_evaluator.py`, `generationSession.ts`, `docQa.ts` isolated cleanly into §1.2b (`0` edits) and omitted from §6 | **CLOSED** |
| `ADV-12A-02` | `registerRoutes` signature + active SSE `drainCh` | Variadic `registerRoutes` preserved via `registerRoutesForServer`; `generationStreamHub` `drainCh` closes inside `genCtx` (§3.1 #2) | **CLOSED** |
| `ADV-12A-03` | `check_migration_cleanup_guards.py` + `run_migration_rollback_smoke.py` (`16/16`) | Explicit temporary `GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL="sqlite:///..."`, `dialect.name != "sqlite"`, zero bare `DATABASE_URL`; `run_migration_rollback_smoke.py:22-38` currently has `15` cases (+ Case `#16` = `16/16`) | **CLOSED** |
| Hygiene & Boundaries | Worktree, main repo code, `/root*` | `$WT11` `160` entries untouched; `$WT12` absent; main repo has only non-code doc/config entries (`.gitignore`, `AGENTS.md`, `ENTERPRISE_ROADMAP_CHECKLIST.md`, `AGENT_TEAM_DISPATCH.md`, `ENGINEERING_WORKFLOW.md` + `prep08/`); `0` `/root*` paths in V2 | **PASS** |

---

## 3. Blocking Findings (`CHANGES_REQUIRED`)

### `BLOCKER-12A-V2-01`: `OpsWriteFreezeGuard` Exempt Path List Uses Non-Existent Routes (Blocks Real Read Queries/Delegation) & Wrongly Exempts `auth/register` (`§2.3 #2`, line 110)

1. **Contract Specification (V2 line 110)**:
   > *"Explicitly exempt ONLY: `GET`/`HEAD`/`OPTIONS`, `/health`, read-only query POSTs (`/api/graph/query`, `/api/v1/graph/query`, `/api/qa`, `/api/nl2cypher/generate`, `/api/nl2cypher/execute`), auth session endpoints (`/api/v1/auth/login`, `/api/v1/auth/logout`, `/api/v1/auth/register`), and `/api/v1/admin/audit/events/replay` (which runs its own JWT + global `logs:clean` authz)."*
2. **Contradiction Against `$WT11/go-backend/internal/httpserver`**:
   - Grepping all `.go` files in `$WT11/go-backend/internal/httpserver/` returns **zero occurrences** of ALL `8` named query/auth exempt routes (`/api/graph/query`, `/api/v1/graph/query`, `/api/qa`, `/api/nl2cypher/generate`, `/api/nl2cypher/execute`, `/api/v1/auth/login`, `/api/v1/auth/logout`, `/api/v1/auth/register`).
   - Meanwhile, the **actual** Go `POST` read-only query, delegation, and auth session routes registered in `$WT11/go-backend/internal/httpserver/handlers.go` and `internal_delegation.go` would all be **blocked with `503 WRITE_FROZEN`** by a literal implementation:
     - `POST /api/query` (`handlers.go:201`)
     - `POST /api/expand` (`handlers.go:306`)
     - `POST /api/docqa` (`handlers.go:521`)
     - `POST /api/docqa/deep-research` (`handlers.go:524`)
     - `POST /api/nl2cypher` (`handlers.go:530`)
     - `POST /api/v1/admin/qa/retrieval-diagnostics` (`handlers.go:695`)
     - `POST /api/v1/internal/delegation/verify` (`handlers.go:714`, `internal_delegation.go:649` — required for delegated Python read/QA verification while writers are frozen)
     - `POST /api/v1/admin/auth/login` (`handlers.go:668`)
     - `POST /api/v1/admin/auth/logout` (`handlers.go:670`, `users.go:314-365` — bumps `auth_version` to revoke compromised/logged-out tokens and records logout audit)
   - Furthermore, `POST /api/v1/admin/auth/register` (`handlers.go:669` -> `admin_auth_native.go:175` -> `users.go:367-420`) calls `RegisterAdminUser`, which performs `INSERT INTO admin_users`. Creating new admin user accounts is a business/principal mutation just like `CreateUser` (which §2.3 #2 explicitly freezes) and **MUST NOT** be exempt during `write_freeze`.
   - Note also: `/api/query`, `/api/docqa`, `/api/docqa/deep-research`, and `/api/nl2cypher` write operational business audit rows via `logStore.RecordBusinessAudit`, and `LoginAdminUser` / `LogoutAdminUserWithAuthVersion` update `admin_users` login/auth_version metadata + `insertAuthAuditLog`. V2 §2.3 #2 already keeps `adminstore/logs.go` (`RecordBusinessAudit`/`RecordAuditEventTx`) outside frozen business writers so read queries and audit recording work under write freeze; V3 must make that intent explicit.
3. **Required V3 Fix**:
   - Replace line 110's exempt list with the exact canonical `$WT11` paths:
     - `GET`/`HEAD`/`OPTIONS`, `/health`
     - Read-only query `POST`s: `/api/query`, `/api/expand`, `/api/docqa`, `/api/docqa/deep-research`, `/api/nl2cypher`, `/api/v1/admin/qa/retrieval-diagnostics`
     - Read-only internal delegation check: `POST /api/v1/internal/delegation/verify`
     - Auth session login/logout ONLY (explicitly **do NOT** exempt `/api/v1/admin/auth/register`): `/api/v1/admin/auth/login`, `/api/v1/admin/auth/logout`
     - Spill replay endpoint: `/api/v1/admin/audit/events/replay`
   - Require exact canonical path match (`r.URL.RawPath == ""`) for exempt checks so path-traversal / encoded-dot variants cannot bypass `OpsWriteFreezeGuard`.

---

### `BLOCKER-12A-V2-02`: `compute_frozen_state_digest(db)` Self-Contradicts `ops_protocol_state` & Audit Ledger Writes During `F-O01-01` Migration Rollback (`§2.3 #1`, line 104)

1. **Contract Specification (V2 line 104)**:
   - `compute_frozen_state_digest(db)` computes sorted SHA-256 *"over table schemas + row counts + ordered ID digests"*.
   - `begin_controlled_migration(...)` writes `frozen_pre_digest`, transitions `ops_protocol_state` (`write_freeze=True, switchover_state='migrating'`), commits checkpoint + `ops_migration_started` ledger event (`audit_event_ledger`), invokes `apply_fn` + `inject_interrupt_hook`, transitions `ops_protocol_state` (`switchover_state='aborted', write_freeze=True, last_error_code='MIGRATION_INTERRUPTED'`), and emits redacted failure audit.
   - `rollback_interrupted_migration(...)` runs `undo_fn` and verifies `compute_frozen_state_digest(db) == frozen_pre_digest` (`ProtocolRollbackVerificationError("DIGEST_MISMATCH")` on mismatch).
2. **Logic Contradiction**:
   - Between `frozen_pre_digest = compute_frozen_state_digest(db)` and `rollback_interrupted_migration(...)`, `ops_protocol_state` itself mutates (`switchover_state`, `frozen_pre_digest`, `last_error_code`, `updated_at`) AND append-only audit tables (`audit_event_ledger`, and potentially `admin_logs`) gain `ops_migration_started` and failure audit records.
   - Unless `compute_frozen_state_digest(db)` explicitly defines its table scope to **exclude** control-plane state (`ops_protocol_state`) and append-only audit/log tables (`audit_event_ledger`, `audit_event_consumptions`, `admin_logs`) — hashing schema DDL + business/RBAC/document/publication/job/generation tables only — `compute_frozen_state_digest(db)` after `undo_fn` can NEVER equal `frozen_pre_digest`, making `F-O01-01` always abort with `DIGEST_MISMATCH`.
3. **Required V3 Fix**:
   - Explicitly specify the exact excluded tables (`ops_protocol_state`, `audit_event_ledger`, `audit_event_consumptions`, `admin_logs`) in `compute_frozen_state_digest(db)` (keeping schema structure + row counts + ordered ID/content digests across all business, identity/RBAC, config, job, staging, publication, and generation tables).

---

### `BLOCKER-12A-V2-03`: Asymmetric & Incomplete Open-Writer Freeze Coverage in `§2.3 #2` (Lines 107 & 109) Across Editable `adminstore` / `job_service.py` Files

1. **Contract Mismatches Observed in `$WT11`**:
   - **Go `generations.go` vs Python `generation_service.py` asymmetry**: Python line 107 freezes `create_or_get_generation`, `claim_generation`, `append_stream_event_fenced`, `complete_generation_fenced`, and `cancel_generation`. Go line 109 (even though `generations.go` is in §1.2a/§6) only mentions `CreateOrGetGeneration` and `CancelGeneration`, omitting `ClaimGeneration`, `RenewGenerationLeaseFenced`, `AppendStreamEventFenced`, and `CompleteGenerationFenced` (`generations.go:704,777,820,914`).
   - **Go `users.go` (`§1.2a`) omitted HTTP-wired mutators**: `users.go` is pinned for edits in §1.2a/§6, yet line 109 only lists `CreateUser`, `UpdateUser`, `ToggleUserStatus`, and `DeleteUser`, omitting `7` live mutating methods called by `admin_auth_native.go` and `handlers.go:1475-1553,1933-1962`: `RegisterAdminUser`, `ResetUserPassword`, `BatchUpdateUserStatus`, `BatchDeleteUsers`, `BatchResetUserPasswords`, `UpdateProfileBySubject` / `UpdateProfileBySubjectWithAuthVersion`, and `ChangeProfilePasswordBySubject` / `ChangeProfilePasswordBySubjectWithAuthVersion`.
   - **Go `document_staging.go` (`§1.2a`) omitted mutators**: Line 109 omits `CreateDocumentStaging` and `MarkDocumentStagingAbandoned` (`document_staging.go:135,235`, called by `documents_native.go:597,618,747`).
   - **Python `job_service.py` (`§1.2a`) omitted mutators**: Line 107 omits `retry_job` (`job_service.py:2802`) and `cancel_job` (`job_service.py:2908`), whereas Go line 109 explicitly gates `RetryJob` and `CancelJob`. (Note: `_create_reindex_chunks_job` at `job_service.py:514` is invoked via `create_job` at line `435`, so gating `create_job` covers it.)
   - **Unpinned Go store files with live HTTP mutators**: `document_registry.go` (`InsertDocument`, `MarkDocumentStatus`, `DeleteDocumentRow`, `DeleteDocumentRowsByKB`), `reindex_queue.go` (`EnqueueReindexChunks` via `admin_jobs_native.go:377`), and `logs.go` (`CleanOldLogs` via `admin_logs_native.go:259`) are omitted from both §1.2a/§6 and line 109.
2. **Required V3 Fix**:
   - Explicitly bring all mutating writers inside already-editable files (`generations.go`, `document_staging.go`, `users.go`, `job_service.py`) under `checkOpsWriteAllowed` / `assert_writers_allowed` (with clear Go/Python symmetry on generation claim/append/complete vs `write_freeze`), and either add `document_registry.go` / `reindex_queue.go` / `logs.go` (hashes pinned in §1.2a & §6) to `checkOpsWriteAllowed` OR explicitly specify the exact contract boundary between HTTP-level `OpsWriteFreezeGuard` and `adminstore`-level `checkOpsWriteAllowed` (including confirming whether `InvalidateActiveLeasesOnDrain` and `graceful_drain_worker_and_close` remain exempt from `write_freeze` so draining during pre-migration freeze never wedges lease cleanup).

---

### `BLOCKER-12A-V2-04`: Section 1 Frozen Hash Truncation for `retrieval_mode_cas.go` (`§1.1 #1`, line 26)

1. **Contract Specification (V2 line 26)**:
   > `- go-backend/internal/adminstore/retrieval_mode_cas.go: 0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da06` (**63** hex characters).
2. **Required V3 Fix**:
   - Restore the exact measured 64-hex SHA-256 (`0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`) so all `36/36` Section 1 hashes match `$WT11` cleanly.

---

## 4. Non-Blocking Advisories (Must Be Accounted For Cleanly in V3)

1. **`ADV-12A-V2-01` — `server.go` Middleware Layering Around `OpsWriteFreezeGuard` (`§2.3 #2` / `server.go:81-85`)**:
   - In `$WT11/go-backend/internal/httpserver/server.go:81-85`, wrapping runs `CORS` -> `RequestLogging` -> `Recovery` -> `Trace` -> `RetrievalModeTraceGuard` (`retrieval_mode_http.go:143`, which is outermost and injects `X-Trace-Id` into context before `Trace`).
   - V3 should explicitly specify placing `OpsWriteFreezeGuard` inside `RetrievalModeTraceGuard` -> `Trace` -> `Recovery` -> `RequestLogging` -> `CORS` (just above `mux`), plus inside `registerRoutes` / `registerRoutesForServer` with request-context deduplication, so `503 WRITE_FROZEN` / `503 WRITE_FREEZE_UNAVAILABLE` responses preserve `CORS`, `RequestLogging`, `Recovery`, and `X-Trace-Id` (including `PUT /api/v1/admin/config/retrieval/mode` without modifying `retrieval_mode_http.go` behavior for non-canonical paths).
2. **`ADV-12A-V2-02` — Clarify `assert_writers_allowed` Non-Strict Missing-Table Phrasing (`§2.2 #2`, line 98)**:
   - Line 98 reads: *"if table does not exist or DB error occurs on non-strict legacy unit setup, only missing-table/missing-row in non-strict mode permits legacy tests, whereas explicit DB exceptions still fail closed (`WriteFreezeUnavailableError`)."* Tighten the first clause so there is zero ambiguity that **only** missing `ops_protocol_state` table / missing `'default'` row under non-strict mode (`OPS_WRITE_FREEZE_ENFORCE` unset) passes legacy Stage 5-11 SQLite tests, whereas genuine DB exceptions ALWAYS raise `WriteFreezeUnavailableError`.
3. **`ADV-12A-V2-03` — Stage 6 Orphan Staging Fencing Details (`§4.1`, line 165)**:
   - Step 3 of `run_reconciliation_sweep` (`stage 6 orphan staging hygiene`) should explicitly cite Stage 6 `document_upload_stagings` fencing (`state IN ('staged', 'cleaning')`, `claim_epoch` / `claimed_by`, `ORDER BY staging_id ASC`) mirroring `document_staging.go:259-310` so concurrent Stage 6 binds/uploads cannot race with orphan cleanup.

---

## 5. Exact Non-Author Signoff Condition

Verdict is **`CHANGES_REQUIRED`**. Stage 12B (`$WT12` creation & coding) remains **BLOCKED** until Contract V3 closes `BLOCKER-12A-V2-01..04` (incorporating `ADV-12A-V2-01..03`) while keeping V1 Contract (`6e45e996...`), V1 Review (`24857370...`), V2 Contract (`ab7b0da7...`), V2 Review, and `$WT11` (`160` status entries) completely untouched.
