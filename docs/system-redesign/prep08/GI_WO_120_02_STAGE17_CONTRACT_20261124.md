# Stage 17 Architecture & Acceptance Contract (`GI-WO-120.02`)

- **Stage / Batch**: Stage 17 (`Batch 2`: MCP Client Service & Tool Governance)
- **Work Order**: `GI-WO-120.02`
- **Repository Anchor (`HEAD`)**: `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` (`4516c9f`)
- **Upstream Master Roadmap**: `B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md` & `B09_B11_WORK_ORDERS_20261124.json`
- **Clean-Room Originality Guarantee**:
  - **ZERO code copying from WeKnora**: 100% original GraphInsight Go `net/http` + `database/sql` (`adminstore`), Python FastAPI + SQLAlchemy dual-dialect migrations, and TypeScript pure utilities.

---

## 1. Worktree Isolation, Frozen Baselines & Dialect Gate Invariant

1. **Isolated Detached Worktree (`$WT17`)**:
   - Path: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage17-mcp-governance`
   - Base: `4516c9f6d43fbcca700b7fcfb89d9d8549b68893`
   - Symlink `frontend/node_modules` and `backend/.venv`.
2. **Frozen File Zero-Drift (`13/13` protected files + `OpsWriteFreezeGuard` parity)**:
   - All `9/9` Stage 2–4 frozen files, `generationSession.ts`, `docQa.ts`, `admin_audit_native.go`, and `audit_ledger.go` MUST remain byte-identical to `4516c9f`.
3. **Python Internal Route Inventory Update (`8 -> 10`)**:
   - Add `/api/internal/mcp/discover` and `/api/internal/mcp/invoke` in `backend/api/routes/mcp_internal.py` + `backend/api/route_registry.py`.
   - Update `EXPECTED_INTERNAL_PATHS` in `backend/tests/check_python_internal_route_inventory_unit.py` from `8` to `10` routes. Zero `admin.*` imports in `api/routes/*_internal.py` or `services/*`.
4. **Python Test Isolation Dialect Gate (`check_migration_cleanup_guards.py` compliance)**:
   - EVERY new Python test script calling `create_engine(...)` (`check_migrate_mcp_registry_rollback_unit.py`, `check_stage17_mcp_governance_unit.py`, etc.) MUST set `GRAPHINSIGHT_BACKEND_ENV_FILE`, use `ADMIN_DATABASE_URL` (zero bare `DATABASE_URL`), and explicitly enforce `if engine.dialect.name != "sqlite": raise SystemExit(9)`.

---

## 2. Database Schema & Reversible Migration (`Case #21`)

### 2.1 `backend/admin/models.py` ORM (`ADV-16A-04` parity)
Add `MCPServer` and `MCPTool` using `BigInteger().with_variant(Integer, "sqlite")` and zero duplicate `index=True`/`unique=True` where `__table_args__` covers it:
1. **`mcp_servers`**:
   - `id`: BigInteger/Integer PK autoincrement
   - `server_uid`: `VARCHAR(64)` NOT NULL (`uq_mcp_servers_uid`)
   - `name`: `VARCHAR(128)` NOT NULL
   - `description`: `TEXT` NOT NULL DEFAULT `''`
   - `transport`: `VARCHAR(32)` NOT NULL (`CHECK (transport IN ('sse', 'streamable_http', 'stdio'))`)
   - `endpoint_url`: `VARCHAR(512)` NOT NULL DEFAULT `''`
   - `command_json`: `TEXT` NOT NULL DEFAULT `'[]'` (only permitted if `stdio` explicitly enabled via `MCP_ALLOW_STDIO=true`)
   - `auth_headers_encrypted`: `TEXT` NOT NULL DEFAULT `''` (`enc:v1:` AES-256-GCM encrypted JSON object reusing `EncryptModelAPIKey`)
   - `auth_headers_masked_json`: `TEXT` NOT NULL DEFAULT `'{}'` (JSON map `header_name -> masked_value`)
   - `has_auth_headers`: `BOOLEAN` NOT NULL DEFAULT `false`
   - `is_enabled`: `BOOLEAN` NOT NULL DEFAULT `true`
   - `timeout_seconds`: `INTEGER` NOT NULL DEFAULT `15` (`CHECK (timeout_seconds >= 1 AND timeout_seconds <= 60)`)
   - `allow_private_hosts`: `BOOLEAN` NOT NULL DEFAULT `false`
   - `last_sync_status`: `VARCHAR(32)` NULL (`NULL` or `IN ('success', 'failed', 'timeout', 'unreachable')`)
   - `last_sync_error`: `TEXT` NULL
   - `last_synced_at`, `created_at`, `updated_at`: `TIMESTAMPTZ`/`TIMESTAMP`
   - `created_by`, `updated_by`: `INTEGER` NULL
2. **`mcp_tools`**:
   - `id`: BigInteger/Integer PK autoincrement
   - `tool_uid`: `VARCHAR(64)` NOT NULL (`uq_mcp_tools_uid`)
   - `server_id`: BigInteger/Integer NOT NULL FK `mcp_servers.id ON DELETE CASCADE`
   - `server_uid`: `VARCHAR(64)` NOT NULL
   - `tool_name`: `VARCHAR(128)` NOT NULL (`uq_mcp_tools_server_name` on `(server_id, tool_name)`)
   - `description`: `TEXT` NOT NULL DEFAULT `''`
   - `input_schema_json`: `TEXT` NOT NULL DEFAULT `'{}'`
   - `permission_mode`: `VARCHAR(32)` NOT NULL DEFAULT `'read_only'` (`CHECK (permission_mode IN ('read_only', 'confirm_before_write', 'auto'))`)
   - `is_enabled`: `BOOLEAN` NOT NULL DEFAULT `true`
   - `created_at`, `updated_at`: `TIMESTAMPTZ`/`TIMESTAMP`
   - Indexes: `idx_mcp_tools_server_enabled (server_uid, is_enabled)`.

### 2.2 `backend/admin/migrate_mcp_registry.py` & Rollback Case `#21`
- Reversible PG16/SQLite DDL (`mcp_tools` dropped before `mcp_servers`), honoring `GRAPHINSIGHT_BACKEND_ENV_FILE` & `ADMIN_DATABASE_URL`, zero bare `DATABASE_URL`.
- Registered as Case `#21` (`check_migrate_mcp_registry_rollback_unit.py`) in `run_migration_rollback_smoke.py` (`21/21 PASS`).

---

## 3. Backend Go Specification (`GI-WO-120.02`)

### 3.1 `go-backend/internal/adminstore/mcp_registry.go` & `httpserver/mcp_admin_native.go`
- **Global-Only Authz & Write-Freeze Discipline**:
  - Follows `admin_models_native.go` / `admin_web_search_native.go` (`401 -> 400 INVALID_SCOPE -> 403 PERMISSION_DENIED + rejection audit -> 503 AUTHZ_POLICY_UNAVAILABLE`), wrapped in `targetMux` with `OpsWriteFreezeGuard`.
  - Reads use `config:read`; writes/discovery/tool-approval use `config:write`.
- **Transport & SSRF Rules**:
  - `stdio` transport is rejected (`400 STDIO_TRANSPORT_DISABLED` + rejection audit) unless `MCP_ALLOW_STDIO=true` in config.
  - `sse` / `streamable_http` URLs validated via strict SSRF validator (rejecting `169.254.0.0/16`, IPv6 link-local `fe80::/10`, loopback, RFC1918 unless explicit `allow_private_hosts=true` with non-link-local IP; link-local / IMDS is ALWAYS forbidden even if `allow_private_hosts=true`) + emits rejection audit in `audit_event_ledger` (`mcp_ssrf_rejected`) when blocked!
  - `auth_headers` encrypted at rest with `EncryptModelAPIKey` (`enc:v1:`), returned strictly masked (`has_auth_headers` + `auth_headers_masked`), NEVER returned plaintext, and sanitized via `NewRequestRedactor(...)` across all logs & `same_tx` audit payloads.
- **Routes**:
  - `GET/POST /api/v1/admin/mcp/servers`
  - `GET/PATCH/DELETE /api/v1/admin/mcp/servers/{server_uid}`
  - `POST /api/v1/admin/mcp/servers/{server_uid}/discover-tools`: **3-phase non-blocking discovery** (`BLOCKER-13A-03` parity): Phase 1 short read & decrypt + SSRF validation (close DB read) -> Phase 2 bounded HTTP JSON-RPC `tools/list` call (`15s` default, `1 MiB` response cap, `CheckRedirect` disabled, IP-pinned dialer, ZERO open DB TX) -> Phase 3 short write TX upserting discovered tools (defaulting new tools to `permission_mode='read_only'`, preserving existing custom `permission_mode`s) + `same_tx` audit.
  - `GET /api/v1/admin/mcp/servers/{server_uid}/tools`
  - `PATCH /api/v1/admin/mcp/tools/{tool_uid}` (update `permission_mode` in `read_only`/`confirm_before_write`/`auto`, `is_enabled`)
  - `POST /api/v1/admin/mcp/tool-calls/approve` (validates tool & request signature/context, records explicit `same_tx` approval/rejection decision in `audit_event_ledger` + returns signed single-use HMAC approval token bound to `principal_id`, `server_uid`, `tool_name`, `args_digest`, `exp`!).

---

## 4. Backend Python Specification (`GI-WO-120.02`)

### 4.1 `backend/services/mcp_client_service.py`
- **Strict SSRF DNS & IP Blocklist Validator (`validate_mcp_endpoint_url`)**:
  - Validates scheme (`http`/`https`), rejects URL userinfo, resolves DNS (`socket.getaddrinfo`), ALWAYS blocks `169.254.0.0/16`, `fe80::/10`, multicast, unspecified, and `::ffff:169.254.169.254`. Blocks loopback/private/CGNAT when `allow_private_hosts=False`.
- **Transport Adapter (`discover_mcp_tools`, `invoke_mcp_tool`)**:
  - JSON-RPC 2.0 `tools/list` and `tools/call` over `httpx` (`follow_redirects=False`), strict response size cap (`<= 1 MiB`), bounded timeout (`1..60s`), `stdio` blocked unless `MCP_ALLOW_STDIO=true`.
  - Any timeout, HTTP error, oversized body, or malformed JSON-RPC degrades safely into structured `MCPInvocationResult(ok=False, error_code=..., observation=...)` without raising unhandled worker crashes or leaking auth headers.
- **HMAC Approval Token Verification (`issue_mcp_approval_token` / `verify_mcp_approval_token`)**:
  - Derives domain-separated key from `ADMIN_SECRET_KEY` (`HMAC-SHA256`), binds `(principal_id, server_uid, tool_name, args_sha256, exp)` with constant-time compare (`hmac.compare_digest`).

### 4.2 `backend/services/agent_react_engine.py` & `backend/api/routes/mcp_internal.py`
- **ReAct Engine Integration**:
  - Recognizes `mcp:<server_uid>:<tool_name>` tools in `validate_enabled_tools` & `_execute_tool`.
  - Enforces tool permission policy (`read_only` / `confirm_before_write` / `auto`): when policy is `confirm_before_write` and no valid matching signed `approval_token` is supplied for that `(principal_id, server_uid, tool_name, args_sha256)`, engine MUST NOT invoke the remote tool — instead it immediately emits an `approval_required` trace frame and returns `status="awaiting_approval"` with `pending_approval` metadata!
- **Internal Routes (`/api/internal/mcp/discover` & `/api/internal/mcp/invoke`)**:
  - Protected via `require_go_capability_request(request, allowed_planes_perms={"user": "config:write"})` (discover) / `{"user": "qa:ask"}` (invoke) + `resolve_request_scope` / `verify_delegation_scope_binding`, zero `admin.*` imports.
  - Update `check_python_internal_route_inventory_unit.py` (`8 -> 10` routes).

---

## 5. Frontend Services (`frontend/src/services/`)
- Pure `.ts` helpers (`0` React / `@mui/*`): `mcpUtils.ts` (`MCPTransport`, `MCPPermissionMode`, URL SSRF pre-check, permission badge mapping, header masking helpers).
- Unscoped client: `mcpService.ts` (dedicated Axios instance sending Bearer token ONLY, never importing `api.ts` or injecting `X-KB-ID`).
- Offline tests: `frontend/tests/stage17-mcp-offline.test.cjs`.

---

## 6. Verification Matrix
1. Python Migration Rollback Smoke: **`21/21` PASS** (Cases `#1..#21` including `migrate_mcp_registry`).
2. Python Unified Boundary Guards: **`30/30` PASS** (including `MIGRATION_CLEANUP_GUARDS_OK` on all newly tracked test files!).
3. Python Internal Route Inventory: **`10/10` PASS**.
4. Python Stage 17 Unit Suite (`check_stage17_mcp_governance_unit.py`): PASS covering SSRF link-local/private blocking, timeout/malformed degradation, header non-leakage, `confirm_before_write` fail-closed pause + signed approval resume, and `sqlite` dialect gate.
5. Frontend Offline Tests (`tests/*.test.cjs`): **`38+` PASS**, `npx tsc --noEmit --incremental false` (`0` errors), `npm run build` clean.
6. Go Offline `-race`: `go test -race -count=1 ./...` ALL PASS.
7. Go Real-PG16 `-race` L2 Suite (`gi-stage17-pg16`, port `55443`): `SKIP=0`, `FAIL=0` (including `TestStage17MCPGovernanceL2RealPG`), cleanly removing container & freeing port `55443`.
8. Zero drift across all `13` frozen files.
