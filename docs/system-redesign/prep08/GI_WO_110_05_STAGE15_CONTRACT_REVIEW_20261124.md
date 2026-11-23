# Stage 15 Pre-Code Contract Review: Enterprise Audit Ledger & Ops Control UI (`GI-WO-110.05`)

- **Stage / Work Orders**: Stage 15 (`GI-WO-110.05`: Enterprise Audit Ledger & Ops Control UI — Batch 1 Finale)
- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only independent review subagent)
- **Review Date (UTC)**: 2026-11-24
- **Baseline Git Anchor**: `b4e8ea244d6b1992fefd49e5571d1dbd73d81f9b` (`b4e8ea2`)
- **Governing Contract Audited**: `docs/system-redesign/prep08/GI_WO_110_05_STAGE15_CONTRACT_20261124.md` (`9323` B, SHA-256: `6654818cf793013d527c8cd531bbfe7a4b30e4297b7f6765c30e5ca90d0e0d73`)
- **Upstream Roadmaps Audited**:
  - `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json`
  - `docs/system-redesign/prep08/B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md`
- **Final Pre-Code Contract Review Verdict**: **`ACCEPT_STAGE15_CONTRACT_FOR_IMPLEMENTATION`**

---

## 1. Executive Summary & Verdict Rationale

A strict, independent, read-only pre-code contract review of `GI_WO_110_05_STAGE15_CONTRACT_20261124.md` was conducted against the repository baseline at anchor commit `b4e8ea244d6b1992fefd49e5571d1dbd73d81f9b` (`b4e8ea2`).

The Stage 15 contract establishes the architectural and verification requirements for the final stage of Batch 1: exposing the Stage 11 fail-closed enterprise audit ledger, durable spill status, and global replay controls alongside the Stage 12 operational protocol state, maintenance write-freeze, and deadlock-free unfreeze recovery within the GraphInsight Admin Console.

Key review findings:
1. **Zero New DB Migrations Required**: The contract correctly identifies that `ops_protocol_state`, `audit_event_ledger`, and `audit_event_consumptions` were previously created and verified in Stages 11 and 12 (`migrate_audit_event_ledger.py` and `migrate_ops_control_plane.py`). The existing 18 database migration rollback cases remain untouched (`18/18` PASS).
2. **Deadlock-Free Write-Freeze Recovery**: The contract specifies a mathematically sound, deadlock-free unfreeze path:
   - Rank 0 HTTP exemption: `POST /api/v1/admin/ops/write-freeze` is added to `isOpsWriteFreezeExemptPOSTPath` in `handlers.go`, bypassing `OpsWriteFreezeGuard` when the system is frozen.
   - Storage-level bypass: `SetOpsWriteFreezeWithAudit` explicitly omits `c.checkOpsWriteAllowed(ctx)`.
   - Strict lock ordering: `admin_users WHERE id = $1 FOR UPDATE` -> `ops_protocol_state WHERE state_key = 'default' FOR UPDATE` -> `audit_event_ledger` within a single ACID transaction (`same_tx`), eliminating lock-inversion hazards.
3. **Global-Only Authz Discipline**: The contract strictly adheres to the established `authorizeModelConfigRequest` / `retrieval_mode_http.go` security pattern:
   - Strict authentication first (`401 UNAUTHORIZED`, `401 INVALID_TOKEN`, `401 TOKEN_EXPIRED`, `401 TOKEN_REVOKED`).
   - Strict rejection of all scope headers (`X-Tenant-ID`, `X-Project-ID`, `X-KB-ID`) and scope query parameters (`tenant_id`, `project_id`, `kb_id`) with `400 INVALID_SCOPE`.
   - RBAC check via `AuthorizeGlobalConfigWithAuthVersion` for global `config:read` (status) and `config:write` (write freeze), returning `403 PERMISSION_DENIED` upon authorization failure with full rejection audit logging.
4. **Client Isolation**: `auditOpsService.ts` is explicitly required to utilize a dedicated, unscoped HTTP client that never imports `api.ts` and never auto-injects `X-KB-ID`, preventing unintended scope pollution and false `400 INVALID_SCOPE` rejections.
5. **Frozen Baselines & Clean-Room Originality**: All 11 frozen files (9 Stage 2–4 files + `generationSession.ts` + `docQa.ts`) remain with 0 lines of drift; Python 7-route internal inventory is intact (`7/7` PASS); zero WeKnora code copying.

The contract is complete, architecturally sound, and ready for immediate implementation.

---

## 2. Cryptographic & File Identity Audit

| File Path | Declared / Observed SHA-256 Checksum | Bytes | Audit Status |
|---|---|---|---|
| `docs/system-redesign/prep08/GI_WO_110_05_STAGE15_CONTRACT_20261124.md` | `6654818cf793013d527c8cd531bbfe7a4b30e4297b7f6765c30e5ca90d0e0d73` | `9,323` | **PASS (Exact Match)** |
| `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json` | `f59997cfcb1bc6df7abeb45d13ef4399e7456d2b38ea49d7938fcce4d59a5ff6` | `15,103` | **PASS (Target WO `GI-WO-110.05` Aligned)** |
| `backend/admin/migrate_ops_control_plane.py` | `029db5351a02796be83226ce0ddf06b6f72c21c70e2a3928a07c11f7c00683a3` | `6,838` | **PASS (Stage 12 DB Baseline Verified)** |
| `backend/admin/models.py` | `dbfa16e9f2982d6da6d7950c00d433b93475f4d1eef8110b27b50f38b1d9bf5b` | `26,458` | **PASS (Contains `AdminOpsProtocolState`)** |
| `go-backend/internal/adminstore/ops_lifecycle.go` | `aa79758e5a794098679cb0a84e27145719bc45eb45d312bc88b75f8f533a1f81` | `5,671` | **PASS (Rank 0 Baseline Verified)** |
| `go-backend/internal/adminstore/audit_ledger.go` | `a9cb4cf8cfc7042858ae6fb5a3e1fc454c0eec739e8029ff308dfc6181966ec7` | `37,043` | **PASS (Stage 11 Ledger Baseline Verified)** |
| `go-backend/internal/httpserver/admin_audit_native.go` | `f8e8fe5c862bcbe69fc2016da6cb8cc10f5e3bc9b6ff8d5bf3d83d1c3a647990` | `27,370` | **PASS (Global-Only Audit Handlers Verified)** |
| `go-backend/internal/httpserver/admin_models_native.go` | `201eb50bdf60ff570d5108fb26363c3d5267b2d56aeb63a9d9494379a0c765ef` | `30,733` | **PASS (Global Authz Archetype Verified)** |
| `go-backend/internal/httpserver/handlers.go` | `43257ec9823ae7a13c9c69d80d285651c6a2fe0a9ff35b883017cb8ec7000806` | `39,267` | **PASS (`OpsWriteFreezeGuard` Archetype Verified)** |

---

## 3. Database Parity & Schema Invariant Audit

### 3.1 Zero Migration Requirement
Work Order `GI-WO-110.05` and Section 1.2 of the Contract explicitly mandate **Zero New DB Migrations**.
- `ops_protocol_state` was defined and migrated in Stage 12 (`GI-WO-090.01`) via `backend/admin/migrate_ops_control_plane.py`.
- `audit_event_ledger` and `audit_event_consumptions` were defined and migrated in Stage 11 (`GI-WO-090.02`) via `backend/admin/migrate_audit_event_ledger.py`.
- SQLAlchemy ORM model `AdminOpsProtocolState` is already fully declared in `backend/admin/models.py` (lines 621–646).
- `run_migration_rollback_smoke.py` contains exactly 18 test cases (including Case #15 `migrate_audit_event_ledger`, Case #16 `migrate_ops_control_plane`, Case #17 `migrate_model_registry`, and Case #18 `migrate_chat_sessions`). All 18 cases remain authoritative and will continue to pass without alteration (`18/18` PASS).

### 3.2 Dual-Dialect Schema & Constraint Parity
The existing `ops_protocol_state` table schema guarantees complete dialect parity:
- **Primary Key**: PG16 `BIGINT GENERATED ALWAYS AS IDENTITY` vs SQLite `INTEGER PRIMARY KEY AUTOINCREMENT`.
- **Unique Constraint**: `uq_ops_protocol_state_key` on `state_key` (single row with default seed `state_key='default'`).
- **Check Constraints**:
  - `ck_ops_protocol_state_protocol_version`: `protocol_version >= 1`
  - `ck_ops_protocol_state_min_reader_version`: `min_reader_version >= 1`
  - `ck_ops_protocol_state_switchover_state`: `switchover_state IN ('active', 'migrating', 'write_frozen', 'reconciling', 'rolled_back', 'aborted')`
- **State Transition Parity**:
  - When freezing: `write_freeze = TRUE` and `switchover_state = 'write_frozen'` (valid check constraint value).
  - When unfreezing: `write_freeze = FALSE` and `switchover_state = 'active'` (valid check constraint value).
  - `updated_by` and `updated_at`: set atomically within the transaction.

---

## 4. Backend Go Architecture & Security Audit

### 4.1 Deadlock-Free Write-Freeze Recovery
A common failure mode in operational write-freeze systems is "locking oneself out": when the write freeze is engaged, attempting to write `write_freeze=false` is rejected by the write-freeze guard or times out waiting for locks.

The contract prevents this through two coordinated mechanisms:
1. **HTTP Layer Exemption**:
   In `handlers.go`, `isOpsWriteFreezeExemptPOSTPath(cleanPath)` will include `"/api/v1/admin/ops/write-freeze"`. `OpsWriteFreezeGuard` intercepts incoming requests, verifies exemptions, and immediately allows `/api/v1/admin/ops/write-freeze` through, while blocking all business mutations with fail-closed `503 Service Unavailable` (`OPS_WRITE_FROZEN`).
   (`GET /api/v1/admin/ops/status` is exempt naturally via the `GET` method in `isOpsWriteFreezeExemptRequest`).
2. **Storage Layer Exemption & Strict Lock Hierarchy**:
   `SetOpsWriteFreezeWithAudit` in `ops_lifecycle.go` explicitly **omits** `checkOpsWriteAllowed(ctx)`.
   It executes the following strict lock hierarchy within a single ACID transaction:
   - **Rank 1**: Lock `admin_users WHERE id = $1 FOR UPDATE` (attributing the actor).
   - **Rank 2**: Lock `ops_protocol_state WHERE state_key = 'default' FOR UPDATE`.
   - **Rank 3**: Call `c.RecordAuditEventTx(ctx, tx, AuditEventRequest{...})` to write to `audit_event_ledger`.
   This matches the Stage 10/11 lock order exactly, guaranteeing zero circular lock wait hazards.

### 4.2 Global-Only Authz Discipline & Scope Rejection
The contract specifies exact alignment with `admin_models_native.go` and `retrieval_mode_http.go`:
1. **Authentication First**:
   - Missing/blank token -> `401 UNAUTHORIZED`.
   - Comma-delimited or duplicate Authorization headers -> `401 INVALID_TOKEN`.
   - Non-bearer auth -> `401 UNAUTHORIZED`.
   - Expired JWT -> `401 TOKEN_EXPIRED`.
   - Token revocation / auth version mismatch -> `401 TOKEN_REVOKED`.
2. **Strict Scope Rejection**:
   Using `hasGlobalConfigScopeParams(r)`, any presence of `X-Tenant-ID`, `X-Project-ID`, `X-KB-ID` (headers) or `tenant_id`, `project_id`, `kb_id` (queries) is rejected immediately with `400 INVALID_SCOPE`.
3. **Global RBAC Verification**:
   - `AuthorizeGlobalConfigWithAuthVersion` checks global permission `config:read` (for `GET /status`) or `config:write` (for `POST /write-freeze`).
   - Tenant/Project/KB-scoped roles lacking global config authority receive `403 PERMISSION_DENIED`.
   - Policy engine unavailability returns `503 AUTHZ_POLICY_UNAVAILABLE`.
4. **Rejection Audit Durability**:
   Every 401, 400, 403, and 503 rejection is persisted via `emitAuditRejection` into `audit_event_ledger` (or the durable fallback sink if the database is unreachable), ensuring zero audit coverage gaps.

### 4.3 Request Validation & Redaction
- `POST /api/v1/admin/ops/write-freeze`:
  - Body length bounded via `http.MaxBytesReader` (64 KiB).
  - `json.NewDecoder` with `DisallowUnknownFields()` prevents extraneous or malformed fields.
  - Reason field: string, trimmed, required when `write_freeze=true` (max 256 characters).
  - Details logged in `audit_event_ledger` are passed through `c.NewRequestRedactor().RedactMap(...)` to sanitize audit entries.

---

## 5. Frontend Clean-Room & Service Architecture Audit

### 5.1 Unscoped Client Isolation
The standard GraphInsight API client (`frontend/src/services/api.ts`) contains a request interceptor that automatically injects `X-KB-ID` whenever an active knowledge base is selected in the store (`useGraphStore.getState().activeKbId`).

If an admin navigates to `/admin/ops` or `/admin/audit` while a knowledge base is selected in their active context:
- Sending `X-KB-ID` to `GET /api/v1/admin/ops/status`, `POST /api/v1/admin/ops/write-freeze`, `GET /api/v1/admin/audit/events/status`, or `POST /api/v1/admin/audit/events/replay` would trigger `hasGlobalConfigScopeParams(r)` and fail with `400 INVALID_SCOPE` or `400 SCOPE_INVALID`.
- Therefore, Section 3.1 mandates that `frontend/src/services/auditOpsService.ts` instantiate a dedicated, unscoped Axios client (or custom fetch) that attaches `Authorization: Bearer <token>` but **never** imports `api.ts` and **never** auto-injects `X-KB-ID`.
- This mirrors the clean-room pattern established in `modelService.ts` during Stage 13 and guarantees isolation.

### 5.2 Pure TS Separation
- `frontend/src/services/auditOpsUtils.ts` is restricted to pure TypeScript utility functions (zero `@mui/*`, zero React components or hooks).
- Enables 100% headless execution in `node --test` via `frontend/tests/stage15-audit-ops-offline.test.cjs`.
- Core utility functions:
  - `buildAuditEventQueryString(filters)`: cleanly builds search query parameters.
  - `getAuditOutcomeChipColor(outcome)`: pure status tone mapper.
  - `getSwitchoverStateTone(state, writeFreeze)`: status chip tone generator.
  - `validateWriteFreezeConfirmation(targetFreeze, confirmInput, reason)`: validates the explicit `"FREEZE"` / `"UNFREEZE"` keyword and non-empty reason.

### 5.3 User Experience & Safety Controls
- **Audit Ledger Page (`/admin/audit`)**:
  - Filter by trace ID, action, outcome, KB ID, and pagination.
  - Durable Spill Status Card: displays buffered spill count and pending spill lines from Stage 11 durable buffer.
  - Replay Spill Action: super-admin button triggering `POST /api/v1/admin/audit/events/replay` with idempotent consumption tracking.
  - Details Drawer: expandable sanitized JSON viewer for audit payloads.
- **Ops Control Page (`/admin/ops`)**:
  - Live protocol status display (`switchover_state`, `write_freeze`, `protocol_version`, `schema_version`, `updated_at`).
  - Persistent write-freeze alert banner when read-only freeze is active.
  - Destructive action guard: modal dialog requiring explicit typing of `"FREEZE"` or `"UNFREEZE"` plus an audit justification reason before toggling `write_freeze`.
- **Navigation & Cross-Links**:
  - `AdminLayout.tsx` and `commandPaletteUtils.ts` updated with `/admin/audit` and `/admin/ops`.
  - `LogsPage.tsx` and `MonitorPage.tsx` provide direct MUI cross-links to the new administrative pages.
  - Bilingual localization added to `dictionaries.ts`.

---

## 6. Frozen Baselines & Verification Matrix Audit

### 6.1 Baseline Invariants
1. **11 Frozen Files**:
   - `backend/admin/auth.py`
   - `backend/admin/database.py`
   - `backend/admin/dependencies.py`
   - `backend/admin/limiter.py`
   - `backend/admin/main.py`
   - `backend/admin/query_history.py`
   - `backend/admin/router.py`
   - `backend/admin/system.py`
   - `backend/admin/token_storage.py`
   - `frontend/src/services/generationSession.ts`
   - `frontend/src/services/docQa.ts`
   All 11 files verified with 0 drift against anchor `b4e8ea244d6b1992fefd49e5571d1dbd73d81f9b`.
2. **Stage 11 Native Audit Handlers**:
   - `go-backend/internal/httpserver/admin_audit_native.go` and `go-backend/internal/adminstore/audit_ledger.go` retain all existing endpoints (`/events`, `/status`, `/replay`), RBAC, and fail-closed durability.
3. **Python Route Inventory**:
   - `check_python_internal_route_inventory_unit.py` remains verified at `7/7` PASS.

### 6.2 Test Matrix Completeness
The verification plan in Section 4 requires:
1. Python migration rollback smoke: `18/18` PASS.
2. Python boundary guards: `30/30` PASS.
3. Python internal route inventory: `7/7` PASS.
4. Frontend offline tests: PASS (`stage15-audit-ops-offline.test.cjs` verifying unscoped client and pure TS utilities).
5. Frontend build: `tsc --noEmit` 0 errors + `npm run build` clean bundle.
6. Go offline `-race`: unit tests in `ops_control_native_test.go` and `audit_ledger_test.go`.
7. Go Real-PG16 `-race` L2 Suite: `TestStage15OpsControlL2RealPG` verifying:
   - Non-global role gets 403 + rejection audit.
   - Scoped headers/params get 400 + rejection audit.
   - Write freeze enabled -> business write returns 503 `OPS_WRITE_FROZEN`.
   - Write freeze disabled (unfreeze recovery) succeeds without deadlock.
   - Resumed business writes succeed.
   - Audit trail records `same_tx` events cleanly.

---

## 7. Implementation Advisories (`ADV-15A-01` through `ADV-15A-04`)

To ensure flawless execution during Step 15B (Implementation) and Step 15C (QA), the following non-blocking advisories are issued:

### `ADV-15A-01`: Client Unscoped Isolation & AST/Source Offline Test
- **Target**: `frontend/src/services/auditOpsService.ts` & `frontend/tests/stage15-audit-ops-offline.test.cjs`
- **Guidance**: `auditOpsService.ts` must instantiate its own dedicated `axios.create()` or `fetch` instance. The offline test `stage15-audit-ops-offline.test.cjs` should statically inspect `auditOpsService.ts` to assert that it contains zero imports of `api.ts` and zero references to `useGraphStore` or `X-KB-ID`, preventing regression.

### `ADV-15A-02`: Graceful Null Actor Handling in Storage Lock Hierarchy
- **Target**: `go-backend/internal/adminstore/ops_lifecycle.go` (`SetOpsWriteFreezeWithAudit`)
- **Guidance**: When locking `admin_users WHERE id = $1 FOR UPDATE`, check `if req.ActorID > 0`. In test harnesses or automated administrative tasks where `req.ActorID <= 0`, gracefully bypass the `admin_users` lock and proceed directly to `ops_protocol_state WHERE state_key = 'default' FOR UPDATE`, avoiding SQL errors on nonexistent user IDs.

### `ADV-15A-03`: Pure TS Helper Boundary & Error Coverage
- **Target**: `frontend/src/services/auditOpsUtils.ts`
- **Guidance**: Ensure pure helpers handle edge cases safely:
  - `validateWriteFreezeConfirmation(true, "freeze", "reason")` should reject case-mismatched confirmation (must be exact `"FREEZE"`).
  - Empty or whitespace-only reason when freezing must fail validation.
  - When unfreezing, reason is optional.
  - `buildAuditEventQueryString` should omit undefined, null, or empty string filters to keep URLs compact.

### `ADV-15A-04`: Scoped Admin Graceful UI Degradation on Spill Card
- **Target**: `frontend/src/pages/Admin/AuditLedgerPage.tsx`
- **Guidance**: Scoped administrators (e.g., KB operators) may access `/admin/audit` to view audit events for their authorized KB. However, calling `GET /api/v1/admin/audit/events/status` or `POST /replay` will return `403 PERMISSION_DENIED`. The Spill Status card must catch `403` gracefully and display an informative chip (e.g. "Spill status requires global logs:read permission") rather than triggering a global error alert or failing page render.

---

## 8. Final Contract Review Verdict

The Stage 15 contract `GI_WO_110_05_STAGE15_CONTRACT_20261124.md` satisfies all architectural, security, database parity, and clean-room requirements for the final stage of Batch 1.

- **Final Verdict**: **`ACCEPT_STAGE15_CONTRACT_FOR_IMPLEMENTATION`**
- **Action**: Implementation (Step 15B) may proceed immediately in isolated worktree `.claude/worktrees/antigravity-stage15-audit-ops`.
