# Stage 15 Architecture & Acceptance Contract (`GI-WO-110.05`)

- **Stage / Batch**: Stage 15 (`Batch 1 Final Stage`: Enterprise Audit Ledger & Ops Control UI)
- **Work Order**: `GI-WO-110.05`
- **Repository Anchor (`HEAD`)**: `b4e8ea244d6b1992fefd49e5571d1dbd73d81f9b` (`b4e8ea2`)
- **Upstream Master Roadmap**: `B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md` & `B09_B11_WORK_ORDERS_20261124.json`
- **Clean-Room Originality Guarantee**:
  - **ZERO code copying from WeKnora**: All frontend React 19 + MUI components, pure TS utilities, Go `net/http` handlers, and `adminstore` methods MUST be 100% original GraphInsight engineering.

---

## 1. Worktree Isolation & Immutable Baseline Invariants

1. **Isolated Detached Worktree (`$WT15`)**:
   - Path: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage15-audit-ops`
   - Base: `b4e8ea244d6b1992fefd49e5571d1dbd73d81f9b`
   - Symlink `frontend/node_modules` and `backend/.venv` cleanly.
2. **Frozen File Zero-Drift Guarantees (`0` diff)**:
   - All **9/9 Stage 2–4 frozen files** MUST remain SHA-256 identical to `b4e8ea2`.
   - `frontend/src/services/generationSession.ts` and `frontend/src/services/docQa.ts` MUST remain untouched.
   - `go-backend/internal/httpserver/admin_audit_native.go` and `go-backend/internal/adminstore/audit_ledger.go` keep all existing Stage 11 global-only authz & durability semantics intact.
   - **Zero New DB Migrations**: Reads/writes existing `audit_event_ledger`, `audit_event_consumptions`, `ops_protocol_state`. `run_migration_rollback_smoke.py` stays `18/18` PASS.
   - **Python 7-Route Inventory Invariant**: Zero Python route additions/edits (`check_python_internal_route_inventory_unit.py` stays `7/7` PASS).

---

## 2. Backend Go Specification (`GI-WO-110.05`)

### 2.1 `go-backend/internal/adminstore/ops_lifecycle.go`
Extend `ops_lifecycle.go` cleanly:
- **`OpsProtocolStatus`**:
  - `StateKey string` (`"state_key"`)
  - `ProtocolVersion int` (`"protocol_version"`)
  - `SchemaVersion string` (`"schema_version"`)
  - `SwitchoverState string` (`"switchover_state"`)
  - `WriteFreeze bool` (`"write_freeze"`)
  - `MinReaderVersion int` (`"min_reader_version"`)
  - `FrozenPreDigest *string` (`"frozen_pre_digest,omitempty"`)
  - `FrozenPostDigest *string` (`"frozen_post_digest,omitempty"`)
  - `LastErrorCode *string` (`"last_error_code,omitempty"`)
  - `UpdatedBy *int` (`"updated_by,omitempty"`)
  - `UpdatedAt time.Time` (`"updated_at"`)
- **`SetOpsWriteFreezeRequest`**:
  - `WriteFreeze bool`, `Reason string`, `ActorID int`, `ActorSubject string`, `ActorAuthVersion *int64`, `TraceID *string`
- **`GetOpsProtocolStatus(ctx context.Context) (OpsProtocolStatus, error)`**:
  - Reads `ops_protocol_state WHERE state_key = 'default' LIMIT 1`; returns `ErrOpsWriteFreezeUnavailable` if row missing or DB error (fail-closed `503`).
- **`SetOpsWriteFreezeWithAudit(ctx context.Context, req SetOpsWriteFreezeRequest) (OpsProtocolStatus, error)`**:
  - **Deadlock-Free Control Exemption**: Explicitly does NOT call `checkOpsWriteAllowed` so global admins can recover (`write_freeze=false`) while frozen.
  - Opens single ACID TX locking `admin_users WHERE id = $1 FOR UPDATE` -> `ops_protocol_state WHERE state_key = 'default' FOR UPDATE`.
  - Updates `write_freeze` and sets `switchover_state = 'write_frozen'` when `req.WriteFreeze == true` (or `'active'` when `false`), `updated_by = req.ActorID`, `updated_at = CURRENT_TIMESTAMP`.
  - Records `same_tx` audit event in `audit_event_ledger` (action: `"ops_write_freeze_toggled"`, resource: `"ops_protocol_state"`, resource_id: `"default"`, outcome: `"success"`, scope_type: `"global"`, details sanitized via `c.NewRequestRedactor().RedactMap(...)` with `previous_write_freeze`, `write_freeze`, `switchover_state`, `reason`).

### 2.2 `go-backend/internal/httpserver/ops_control_native.go` & `handlers.go`
- **Write-Freeze Exemption in `handlers.go`**:
  - Add `"/api/v1/admin/ops/write-freeze"` to `isOpsWriteFreezeExemptPOSTPath(p string)`. (`GET /api/v1/admin/ops/status` is already exempt by `GET` method).
- **Global-Only Authz Discipline** (modeled identically on `admin_models_native.go` / `retrieval_mode_http.go` — NO `guard.wrap`):
  - Authenticate JWT + `auth_version` FIRST (`401 UNAUTHORIZED`/`INVALID_TOKEN`/`TOKEN_EXPIRED`/`TOKEN_REVOKED`).
  - Reject ANY scope header (`X-Tenant-ID`, `X-Project-ID`, `X-KB-ID`) or scope query param (`tenant_id`, `project_id`, `kb_id`) -> `400 INVALID_SCOPE` + rejection audit (`scope_type: "global"`).
  - Verify global permission (`config:read` for `GET /status`, `config:write` for `POST /write-freeze`) via `AuthorizeGlobalConfigWithAuthVersion` -> non-global/scoped roles receive `403 PERMISSION_DENIED` + rejection audit; policy store error returns `503 AUTHZ_POLICY_UNAVAILABLE`.
- **Routes**:
  - `GET /api/v1/admin/ops/status`: Returns `{ protocol: OpsProtocolStatus, ops_write_freeze_check_enabled: cfg.OpsWriteFreezeCheckEnabled }`.
  - `POST /api/v1/admin/ops/write-freeze`: Strict `json.NewDecoder` with `DisallowUnknownFields()`, body `{"write_freeze": bool, "reason": string}` (reason trimmed, max 256 chars, required when `write_freeze=true`), updates `ops_protocol_state` + `same_tx` audit and returns `{ protocol: OpsProtocolStatus, ops_write_freeze_check_enabled: cfg.OpsWriteFreezeCheckEnabled }`.
- Register `/api/v1/admin/ops/status` & `/api/v1/admin/ops/write-freeze` on `targetMux` in `handlers.go`.

---

## 3. Frontend Architecture (`GI-WO-110.05`)

### 3.1 Pure TS Utilities & Unscoped HTTP Client
- `frontend/src/services/auditOpsUtils.ts` (zero React / `@mui/*` imports for headless `node --test`):
  - `buildAuditEventQueryString(filters)` building `/api/v1/admin/audit/events?...` query string cleanly.
  - `getAuditOutcomeChipColor(outcome)`, `getSwitchoverStateTone(state, writeFreeze)` pure helpers.
  - `validateWriteFreezeConfirmation(targetFreeze, confirmInput, reason)`: requires typing `"FREEZE"` when enabling freeze (or `"UNFREEZE"` when lifting freeze) and non-empty reason when freezing.
- `frontend/src/services/auditOpsService.ts`:
  - Uses unscoped Axios/fetch client sending `Authorization: Bearer <token>` ONLY (never imports `api.ts` or auto-injects `X-KB-ID` so global audit/ops endpoints never trigger `400 SCOPE_INVALID` / `400 INVALID_SCOPE`).
  - Wraps:
    - `listAuditEvents(filters)` -> `GET /api/v1/admin/audit/events`
    - `getAuditSpillStatus()` -> `GET /api/v1/admin/audit/events/status`
    - `replayAuditSpill()` -> `POST /api/v1/admin/audit/events/replay`
    - `getOpsStatus()` -> `GET /api/v1/admin/ops/status`
    - `setOpsWriteFreeze(payload)` -> `POST /api/v1/admin/ops/write-freeze`

### 3.2 Pages, Cross-Links & Wiring
- `frontend/src/pages/Admin/AuditLedgerPage.tsx` (`/admin/audit`):
  - Filter controls: `trace_id`, `action`, `outcome` (`success`/`rejected`/`error`), `kb_id`, `page`, `page_size`.
  - Durable Spill Status card (`GET /api/v1/admin/audit/events/status` — gracefully hides replay/shows permission notice if scoped admin lacks global `logs:read`/`logs:clean` while still displaying scoped ledger events).
  - Global-admin "Replay Spill" action button calling `POST /api/v1/admin/audit/events/replay` with result summary (`replayed_count`, `duplicate_skipped`, `torn_skipped`, `remaining_lines`).
  - Expandable redacted details dialog/drawer for each audit row.
- `frontend/src/pages/Admin/OpsControlPage.tsx` (`/admin/ops`):
  - Displays live `ops_protocol_state` (`switchover_state`, `write_freeze`, `protocol_version`, `schema_version`, `min_reader_version`, `ops_write_freeze_check_enabled`, `updated_at`).
  - Prominent alert banner when `write_freeze=true` indicating read-only protection active and unfreeze recovery path ready.
  - Explicit confirmation dialog requiring `FREEZE` / `UNFREEZE` keyword + audit reason to toggle `POST /api/v1/admin/ops/write-freeze`.
- `LogsPage.tsx` & `MonitorPage.tsx`: Add subtle MUI cross-link buttons (`navigate('/admin/audit')` & `navigate('/admin/ops')`).
- Wiring: Add `/admin/audit` & `/admin/ops` routes in `App.tsx`, sidebar nav items in `AdminLayout.tsx`, `CommandPalette` items in `commandPaletteUtils.ts`, bilingual strings in `dictionaries.ts`, and comprehensive headless unit tests in `frontend/tests/stage15-audit-ops-offline.test.cjs` (including verifying `auditOpsService.ts` never imports `api.ts` or injects `X-KB-ID`).

---

## 4. Verification Matrix
1. Python Rollback Smoke: `18/18` PASS.
2. Python Unified Boundary Guards: `30/30` PASS.
3. Python Internal Route Inventory: `7/7` PASS.
4. Frontend Node Offline Tests (`tests/*.test.cjs`): PASS (including `stage15-audit-ops-offline.test.cjs`).
5. Frontend `tsc --noEmit --incremental false`: `0` errors + `npm run build` clean.
6. Go Offline `-race`: `go test -race -count=1 ./...` PASS (including `ops_control_native_test.go`).
7. Go Real-PG16 `-race` L2 Suite (`gi-stage15-pg16`, port `55441`): `SKIP=0`, `FAIL=0` (including `TestStage15OpsControlL2RealPG`: non-global 403 rejection audit, scoped header 400 rejection, live freeze -> business write 503 -> deadlock-free unfreeze -> write resumes + `same_tx` audit), followed by clean container removal.
8. Zero drift across all 11 frozen files (`9` Stage 2–4 + `generationSession.ts` + `docQa.ts`) + `admin_audit_native.go` + `audit_ledger.go`.
