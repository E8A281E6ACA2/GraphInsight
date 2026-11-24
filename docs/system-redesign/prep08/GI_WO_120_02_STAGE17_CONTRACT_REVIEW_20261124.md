# Stage 17 Pre-Code Contract Review: MCP Client Service & Tool Governance (`GI-WO-120.02`)

- **Stage / Work Order**: Stage 17 (`Batch 2`: `GI-WO-120.02` MCP Client Service & Tool Governance)
- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only independent review subagent)
- **Review Date (UTC)**: 2026-11-24
- **Baseline Git Anchor**: `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` (`4516c9f`)
- **Governing Contract Audited**: `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_20261124.md` (`10,911` B, SHA-256: `856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd`)
- **Upstream Roadmaps Audited**:
  - `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json`
  - `docs/system-redesign/prep08/B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md`
- **Final Pre-Code Contract Review Verdict**: **`ACCEPT_STAGE17_CONTRACT_FOR_IMPLEMENTATION`**

---

## 1. Executive Summary & Verdict Rationale

An independent, strictly read-only pre-code contract review of `GI_WO_120_02_STAGE17_CONTRACT_20261124.md` was conducted against the repository baseline at anchor commit `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` (`4516c9f`).

Stage 17 delivers **MCP Client Service & Tool Governance (`GI-WO-120.02`)** under Batch 2, enabling administrators to register external Model Context Protocol (MCP) servers (`sse`, `streamable_http`, and policy-gated `stdio`), dynamically discover remote tools via JSON-RPC 2.0 `tools/list`, govern per-tool execution policies (`read_only`, `confirm_before_write`, `auto`), and safely execute remote tools inside the ReAct multi-step reasoning engine with fail-closed human approval gating, strict SSRF protection, timeout bounds, and `same_tx` audit logging.

Key review findings:
1. **Database Schema Parity & Reversible Migration (`Case #21`)**:
   - `migrate_mcp_registry.py` defines tables `mcp_servers` and `mcp_tools` with strict PG16 IDENTITY vs SQLite AUTOINCREMENT parity, explicit foreign key cascade (`server_id` FK `mcp_servers.id ON DELETE CASCADE`), CHECK constraints on `transport`, `permission_mode`, `timeout_seconds`, and `last_sync_status`.
   - Rollback strictly obeys reverse foreign key dependency drop order (`mcp_tools` dropped before `mcp_servers`).
   - In `backend/admin/models.py`, `MCPServer` and `MCPTool` define PKs using `BigInteger().with_variant(Integer, "sqlite")` and avoid duplicate `unique=True` or `index=True` on columns already covered by `__table_args__` (`uq_mcp_servers_uid`, `uq_mcp_tools_uid`, `uq_mcp_tools_server_name`).
   - All new Python test scripts creating SQLAlchemy engines strictly enforce the dialect gate `if engine.dialect.name != "sqlite": raise SystemExit(9)` and pin `GRAPHINSIGHT_BACKEND_ENV_FILE` and `ADMIN_DATABASE_URL` per `check_migration_cleanup_guards.py`.
2. **Go Control Plane & Tool Discovery Architecture**:
   - `mcp_registry.go` and `mcp_admin_native.go` follow established Stage 13/15/16 admin patterns: global-only authz (`401 UNAUTHORIZED` -> `400 INVALID_SCOPE` on tenant/project/KB scope headers or parameters -> `403 PERMISSION_DENIED` on non-global roles -> `503 AUTHZ_POLICY_UNAVAILABLE`).
   - Mutations are registered under `OpsWriteFreezeGuard` (returning `503 WRITE_FROZEN` during active write-freeze).
   - Sensitive credentials in `auth_headers` are envelope-encrypted at rest (`enc:v1:` AES-256-GCM reusing `EncryptModelAPIKey`) and strictly masked in API responses (`has_auth_headers` + `auth_headers_masked_json`).
   - **3-Phase Non-Blocking Tool Discovery** (`POST /api/v1/admin/mcp/servers/{server_uid}/discover-tools`): Phase 1 reads and validates configuration with immediate DB read closure; Phase 2 executes bounded HTTP JSON-RPC `tools/list` (15s default, 1 MiB cap, `CheckRedirect` disabled, IP-pinned dialer) holding **ZERO open DB transactions/locks**; Phase 3 writes discovered tools in a short write transaction defaulting new tools to `read_only` while preserving existing custom permissions, accompanied by a `same_tx` audit event.
3. **SSRF Guardrails & Transport Restrictions**:
   - Hard blocklist: `169.254.0.0/16` (IPv4 link-local / IMDS), `fe80::/10` (IPv6 link-local), `::ffff:169.254.169.254` (IPv4-mapped IPv6), `fd00:ec2::254/128`, multicast, and unspecified addresses are **ALWAYS BLOCKED**, even if `allow_private_hosts=true`.
   - Private/loopback/CGNAT addresses are blocked unless `allow_private_hosts=true` is explicitly configured.
   - `stdio` transport is disabled by default (`400 STDIO_TRANSPORT_DISABLED` + audit rejection) unless `MCP_ALLOW_STDIO=true` is explicitly set in configuration.
   - Every SSRF or transport rejection generates an audit record in `audit_event_ledger` (`mcp_ssrf_rejected`, `mcp_transport_disabled`).
4. **Python MCP Client & ReAct Fail-Closed Approval Gate**:
   - `backend/services/mcp_client_service.py` provides resilient JSON-RPC 2.0 discovery and invocation (`tools/list`, `tools/call`) with strict response size cap (`<= 1 MiB`), timeout bounds (`1..60s`), and safe error degradation (`MCPInvocationResult(ok=False)`) without uncaught worker crashes or credential leaks.
   - Single-use HMAC approval tokens (`POST /api/v1/admin/mcp/tool-calls/approve` in Go, verified in Python) bind `(principal_id, server_uid, tool_name, args_sha256, exp)` with constant-time verification (`hmac.compare_digest`).
   - `backend/services/agent_react_engine.py` recognizes `mcp:<server_uid>:<tool_name>` tools. When `permission_mode="confirm_before_write"` and no valid signed token is supplied, the engine immediately pauses: emits an `approval_required` trace frame and returns `status="awaiting_approval"` with `pending_approval` metadata, completely preventing remote execution until approved.
   - Python internal route inventory increments from 8 to 10 routes (`/api/internal/mcp/discover` and `/api/internal/mcp/invoke`) behind Go capability guards, with zero `admin.*` imports.
5. **Frontend Discipline & Frozen Invariants**:
   - Frontend services export pure DTOs and utilities in `mcpUtils.ts` (0 React/MUI imports) and an unscoped client in `mcpService.ts` (dedicated Axios instance sending Bearer token only, never injecting `X-KB-ID` or importing `api.ts`).
   - All `13/13` frozen files remain byte-identical to baseline anchor `4516c9f`.

The contract is thorough, robust, and accepted for implementation.

---

## 2. Cryptographic Checksums & Audited Baselines

### 2.1 Audited Primary Baselines

| Artifact Role | File Path | SHA-256 Checksum | Bytes | Audit Status |
|---|---|---|---|---|
| Governing Contract | `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_20261124.md` | `856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd` | `10,911` | **PASS (Exact Match)** |
| Work Order Catalog | `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json` | `461654dcb991d166d1ed56a3028a640e8765a11eabe89c5e26bdbc89a8dfb67a` | `46,232` | **PASS (`GI-WO-120.02` Aligned)** |
| Migration Cleanup Guards | `backend/tests/check_migration_cleanup_guards.py` | `bcf02f5a1307ef361618d15f39036b2e49df70a3e2c80c845be7747574dfe3a4` | `53,616` | **PASS (Baseline verified)** |
| Internal Route Inventory | `backend/tests/check_python_internal_route_inventory_unit.py` | `8b4879f29ddd63a20e966c5398e6d4f65ba703e656b7d539b2697bf97b8208a3` | `1,592` | **PASS (Baseline 8 routes verified)** |
| Migration Rollback Smoke | `backend/tests/run_migration_rollback_smoke.py` | `2ecd1a79fd3c62bc5fc5e9202b9f7ebb0921629fd150a092352c07f1557308ea` | `3,738` | **PASS (Baseline 20 cases verified)** |
| ReAct Reasoning Engine | `backend/services/agent_react_engine.py` | `af053884420505bf44b4479076eea9d28cc6b07f54417851d4acf16efda8758f` | `34,793` | **PASS (Baseline 10 tools verified)** |
| Web Search Service | `backend/services/web_search_service.py` | `1b5f3417c049bcffb45b923ebbefa23ec80403e97aae95f27caa9e74e07b870c` | `12,472` | **PASS (SSRF validator reference verified)** |
| Model AEAD Crypto Helper | `go-backend/internal/adminstore/model_crypto.go` | `be3cdcc3a15b5a1d9bb36bbf6b7f1f38853978b3069d4b3e3b97890554864d9c` | `2,962` | **PASS (AEAD `enc:v1:` pattern verified)** |
| Web Search Config Store | `go-backend/internal/adminstore/web_search_config.go` | `aee73f9bdfed8b5ca466d6bb3eef71ed4e49bf241167d473c4cbf685b1d2e20f` | `25,187` | **PASS (Store pattern verified)** |
| Web Search Native HTTP | `go-backend/internal/httpserver/admin_web_search_native.go` | `80f04d783fd5c3662a4111a78511bf9ea5dd467e17f524f998c366300a758d6e` | `15,657` | **PASS (3-phase probe reference verified)** |
| HTTP Handlers Mux | `go-backend/internal/httpserver/handlers.go` | `576ba908d4e76a8ee7427a0e2bd51a1683dbce5a7a3f8a7df060b06fa1d62b62` | `91,761` | **PASS (`OpsWriteFreezeGuard` mux verified)** |
| SQLAlchemy Models ORM | `backend/admin/models.py` | `8909287051969760c3a9f800c81058453911dfb4eba6d45d55dd2b944ad346bb` | `43,188` | **PASS (27 baseline tables verified)** |

### 2.2 Pinned 13 Frozen Baseline Files (Zero-Drift Invariant)

All 13 frozen files match byte-for-byte at anchor `4516c9f6d43fbcca700b7fcfb89d9d8549b68893`:

| # | Frozen File Path | SHA-256 Checksum | Bytes | Invariant Status |
|---|---|---|---|---|
| 1 | `go-backend/internal/adminstore/config_offline_reader.go` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | `17,689` | **FROZEN (Stage 2–4)** |
| 2 | `go-backend/internal/adminstore/config_authz_facts.go` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | `10,492` | **FROZEN (Stage 2–4)** |
| 3 | `go-backend/internal/adminstore/retrieval_mode_cas.go` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | `8,600` | **FROZEN (Stage 2–4)** |
| 4 | `go-backend/internal/httpserver/retrieval_mode_input.go` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | `3,321` | **FROZEN (Stage 2–4)** |
| 5 | `go-backend/internal/adminstore/client_test.go` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | `16,501` | **FROZEN (Stage 2–4)** |
| 6 | `frontend/tests/identity-client-offline.test.cjs` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | `9,995` | **FROZEN (Stage 2–4)** |
| 7 | `go-backend/internal/httpserver/admin_identity_contract_test.go` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | `14,470` | **FROZEN (Stage 2–4)** |
| 8 | `go-backend/internal/adminstore/configs.go` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | `18,326` | **FROZEN (Stage 2–4)** |
| 9 | `go-backend/internal/adminstore/rbac_seed.go` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` | `5,919` | **FROZEN (Stage 2–4)** |
| 10 | `frontend/src/services/generationSession.ts` | `ecc5685ef150340a8138f17bd872285667aad56a39ee1b32c087f7c74a2710c9` | `12,999` | **FROZEN (Stage 10)** |
| 11 | `frontend/src/services/docQa.ts` | `8eeed51db41c14a631859d7b9939ed8ba369995ebe61c8ab88a1b6b2800c1209` | `10,528` | **FROZEN (Stage 10)** |
| 12 | `go-backend/internal/httpserver/admin_audit_native.go` | `af7a95a41316ad7c9b989351af729901103abb80caf3bea3f0891fd48847edbd` | `27,247` | **FROZEN (Stage 11)** |
| 13 | `go-backend/internal/adminstore/audit_ledger.go` | `f65ff8f33d7d1e93cc7e5c56189f4fcf283fc99b0072a49113e6c523243ff5ba` | `42,468` | **FROZEN (Stage 11)** |

---

## 3. Database Schema, Parity & Reversible Migration Audit (`Case #21`)

### 3.1 ORM Table Declarations (`backend/admin/models.py`)
The contract adds `MCPServer` and `MCPTool` with strict dual-dialect parity:
1. **`MCPServer` (`mcp_servers`)**:
   - `id`: `BigInteger().with_variant(Integer, "sqlite")`, primary key, autoincrement.
   - `server_uid`: `String(64)`, nullable=False, unique via `UniqueConstraint("server_uid", name="uq_mcp_servers_uid")`.
   - `name`: `String(128)`, nullable=False.
   - `description`: `Text`, nullable=False, default `""`.
   - `transport`: `String(32)`, nullable=False, with CHECK constraint `ck_mcp_servers_transport` enforcing `transport IN ('sse', 'streamable_http', 'stdio')`.
   - `endpoint_url`: `String(512)`, nullable=False, default `""`.
   - `command_json`: `Text`, nullable=False, default `'[]'`.
   - `auth_headers_encrypted`: `Text`, nullable=False, default `""` (`enc:v1:` AES-256-GCM).
   - `auth_headers_masked_json`: `Text`, nullable=False, default `'{}'`.
   - `has_auth_headers`: `Boolean`, nullable=False, default=False.
   - `is_enabled`: `Boolean`, nullable=False, default=True.
   - `timeout_seconds`: `Integer`, nullable=False, default=15, with CHECK constraint `ck_mcp_servers_timeout` enforcing `timeout_seconds >= 1 AND timeout_seconds <= 60`.
   - `allow_private_hosts`: `Boolean`, nullable=False, default=False.
   - `last_sync_status`: `String(32)`, nullable=True, with CHECK constraint `ck_mcp_servers_sync_status` enforcing `last_sync_status IS NULL OR last_sync_status IN ('success', 'failed', 'timeout', 'unreachable')`.
   - `last_sync_error`: `Text`, nullable=True.
   - `last_synced_at`, `created_at`, `updated_at`: `DateTime(timezone=True)`.
   - `created_by`, `updated_by`: `Integer`, nullable=True.
2. **`MCPTool` (`mcp_tools`)**:
   - `id`: `BigInteger().with_variant(Integer, "sqlite")`, primary key, autoincrement.
   - `tool_uid`: `String(64)`, nullable=False, unique via `UniqueConstraint("tool_uid", name="uq_mcp_tools_uid")`.
   - `server_id`: `BigInteger().with_variant(Integer, "sqlite")`, nullable=False, ForeignKey `mcp_servers.id ON DELETE CASCADE`.
   - `server_uid`: `String(64)`, nullable=False.
   - `tool_name`: `String(128)`, nullable=False.
   - `description`: `Text`, nullable=False, default `""`.
   - `input_schema_json`: `Text`, nullable=False, default `'{}'`.
   - `permission_mode`: `String(32)`, nullable=False, default `'read_only'`, with CHECK constraint `ck_mcp_tools_permission_mode` enforcing `permission_mode IN ('read_only', 'confirm_before_write', 'auto')`.
   - `is_enabled`: `Boolean`, nullable=False, default=True.
   - `created_at`, `updated_at`: `DateTime(timezone=True)`.
   - Table args: `UniqueConstraint("server_id", "tool_name", name="uq_mcp_tools_server_name")`, and `Index("idx_mcp_tools_server_enabled", "server_uid", "is_enabled")`.

### 3.2 Dual-Dialect Migration & Rollback (`migrate_mcp_registry.py`)
- **PostgreSQL 16 vs SQLite 3.45.1 DDL Parity**:
  - Primary keys: `BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY` on PG16 vs `INTEGER PRIMARY KEY AUTOINCREMENT` on SQLite.
  - Foreign key: `CONSTRAINT fk_mcp_tools_server_id FOREIGN KEY (server_id) REFERENCES mcp_servers(id) ON DELETE CASCADE`.
  - Timestamps: `TIMESTAMPTZ` on PG16 vs `TIMESTAMP` on SQLite.
  - Booleans: `BOOLEAN DEFAULT TRUE/FALSE` on PG16 vs `INTEGER DEFAULT 1/0` on SQLite.
- **Rollback Order Constraint**:
  - `mcp_tools` MUST be dropped before `mcp_servers` to prevent foreign key dependency errors during rollback.
- **Registration in Rollback Smoke**:
  - Added as Case `#21` (`SmokeCase("migrate_mcp_registry", "check_migrate_mcp_registry_rollback_unit.py", 120)`) in `backend/tests/run_migration_rollback_smoke.py`, achieving `21/21 PASS`.

### 3.3 Test Suite Dialect Gate & Shared Dev Isolation
All new Python test scripts that call `create_engine(...)` (`check_migrate_mcp_registry_rollback_unit.py`, `check_stage17_mcp_governance_unit.py`) MUST obey `check_migration_cleanup_guards.py`:
- Set `os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"]`
- Inject `ADMIN_DATABASE_URL="sqlite:///:memory:"` or temp SQLite file (zero bare `DATABASE_URL`)
- Enforce the dialect fail-closed gate: `if engine.dialect.name != "sqlite": raise SystemExit(9)`

---

## 4. Go API Architecture, Security & 3-Phase Discovery Probe Audit

### 4.1 Route Catalog & Handler Registration
Routes registered in `go-backend/internal/httpserver/handlers.go`:
- `GET    /api/v1/admin/mcp/servers` (list servers, requires `config:read`)
- `POST   /api/v1/admin/mcp/servers` (create server, requires `config:write`)
- `GET    /api/v1/admin/mcp/servers/{server_uid}` (get server details, requires `config:read`)
- `PATCH  /api/v1/admin/mcp/servers/{server_uid}` (update server, requires `config:write`)
- `DELETE /api/v1/admin/mcp/servers/{server_uid}` (delete server, requires `config:write`)
- `POST   /api/v1/admin/mcp/servers/{server_uid}/discover-tools` (discover remote tools, requires `config:write`)
- `GET    /api/v1/admin/mcp/servers/{server_uid}/tools` (list tools for server, requires `config:read`)
- `PATCH  /api/v1/admin/mcp/tools/{tool_uid}` (update tool policy/enabled, requires `config:write`)
- `POST   /api/v1/admin/mcp/tool-calls/approve` (record approval decision & issue single-use HMAC token, requires `config:write`)

### 4.2 Security & Operational Guardrails
1. **Global-Only Authz Discipline**:
   - Matches `admin_models_native.go` and `admin_web_search_native.go`.
   - Anonymous requests return `401 UNAUTHORIZED`.
   - Requests carrying tenant/project/KB scope headers (`X-KB-ID`, `X-Tenant-ID`, `X-Project-ID`) or query parameters return `400 INVALID_SCOPE`.
   - Non-global or unprivileged roles return `403 PERMISSION_DENIED` + rejection audit in `audit_event_ledger`.
   - Database/authz infrastructure failure returns `503 AUTHZ_POLICY_UNAVAILABLE`.
2. **`OpsWriteFreezeGuard` Integration**:
   - All mutation endpoints (`POST`, `PATCH`, `DELETE`) are wrapped with `OpsWriteFreezeGuard` and call `checkOpsWriteAllowed(ctx)` inside transactions. Returns `503 WRITE_FROZEN` when freeze is active.
3. **Envelope Encryption & Header Masking**:
   - `auth_headers` are encrypted with `EncryptModelAPIKey` (`enc:v1:` AES-256-GCM) at rest.
   - Plaintext headers are NEVER returned in GET responses, error responses, or `audit_event_ledger` payloads. Responses return `has_auth_headers` (boolean) and `auth_headers_masked_json` (e.g. `{"Authorization": "Bearer ****"}`).
   - Error messages and audit details are sanitized via `NewRequestRedactor(...)`.
4. **Transport & SSRF Protection**:
   - `stdio` transport is disabled by default; registration or discovery returns `400 STDIO_TRANSPORT_DISABLED` + audit event unless `MCP_ALLOW_STDIO=true`.
   - Remote endpoint URLs (`sse`, `streamable_http`) are checked against strict SSRF rules:
     - `169.254.0.0/16`, `fe80::/10`, `::ffff:169.254.169.254`, `fd00:ec2::254/128`, multicast, and unspecified IPs are **ALWAYS BLOCKED**, even when `allow_private_hosts=true`.
     - RFC1918 private ranges, loopback, and CGNAT (`100.64.0.0/10`) are blocked unless `allow_private_hosts=true` is set.
     - Blocked attempts emit `mcp_ssrf_rejected` in `audit_event_ledger`.
5. **3-Phase Non-Blocking Tool Discovery (`discover-tools`)**:
   - **Phase 1 (Short Read)**: Read server record, decrypt auth headers, validate URL and SSRF policy. Close DB transaction immediately.
   - **Phase 2 (Bounded Network I/O)**: Perform JSON-RPC 2.0 `tools/list` over HTTP using an IP-pinned dialer with `CheckRedirect` disabled, bounded timeout (15s default), and strict body limit (`<= 1 MiB`). **ZERO open DB transactions or row locks during this phase**.
   - **Phase 3 (Short Write & Same-Tx Audit)**: Open short transaction to upsert tools into `mcp_tools` (defaulting new tools to `permission_mode='read_only'`, preserving existing custom permission modes) and record a `same_tx` audit event in `audit_event_ledger`.

---

## 5. Python Architecture & ReAct Engine Integration Audit

### 5.1 `backend/services/mcp_client_service.py`
- **SSRF URL & IP Validator (`validate_mcp_endpoint_url`)**:
  - Enforces `http`/`https` scheme, forbids URL userinfo, resolves DNS, checks against the hard blocklist (`169.254.0.0/16`, IPv6 link-local, IMDS, multicast) and private ranges when `allow_private_hosts=False`.
- **JSON-RPC 2.0 Client (`discover_mcp_tools`, `invoke_mcp_tool`)**:
  - Handles `tools/list` and `tools/call`.
  - Body limit `<= 1 MiB`, timeout bounded (`1..60s`).
  - Degrades safely on network error, HTTP error, timeout, or malformed JSON-RPC into `MCPInvocationResult(ok=False, error_code=..., observation=...)` without raising unhandled exceptions or leaking credentials.
- **HMAC Single-Use Approval Token (`issue_mcp_approval_token` / `verify_mcp_approval_token`)**:
  - Derives key from `ADMIN_SECRET_KEY` using domain separation.
  - Payload binds `(principal_id, server_uid, tool_name, args_sha256, exp)`.
  - Verified with constant-time equality `hmac.compare_digest`.

### 5.2 `backend/services/agent_react_engine.py` Integration
- Tool identification: Remote MCP tools are identified with naming pattern `mcp:<server_uid>:<tool_name>`.
- Tool validation: `validate_enabled_tools` recognizes allowlisted MCP tool prefixes.
- **Fail-Closed Execution Gate (`confirm_before_write`)**:
  - When tool permission policy is `confirm_before_write`:
    - Checks for valid signed `approval_token` matching `(principal_id, server_uid, tool_name, args_sha256)`.
    - If token is missing, expired, or invalid, the engine **MUST NOT invoke the remote tool**.
    - Emits an `approval_required` trace frame (updating `ALLOWED_TRACE_KINDS`).
    - Halts execution and returns `AgentExecuteResult(status="awaiting_approval", ...)` with `pending_approval` metadata containing `(server_uid, tool_name, tool_input, args_sha256)`.
  - When valid approval token is presented, execution resumes and calls remote tool.

### 5.3 Internal Capability Routes (`backend/api/routes/mcp_internal.py`)
- Endpoints:
  - `POST /api/internal/mcp/discover`: Discovers tools from registered MCP server.
  - `POST /api/internal/mcp/invoke`: Invokes remote MCP tool under capability verification.
- Security:
  - Guarded with `require_go_capability_request` + `resolve_request_scope` + `verify_delegation_scope_binding`.
  - Zero `admin.*` imports in `mcp_internal.py` or `services/mcp_client_service.py`.
- Inventory:
  - `backend/tests/check_python_internal_route_inventory_unit.py` increments `EXPECTED_INTERNAL_PATHS` from 8 to 10 routes (`10/10 PASS`).

---

## 6. Frontend Architecture & Unscoped Client Audit

### 6.1 DTOs & Pure Utilities (`frontend/src/services/mcpUtils.ts`)
- Pure TypeScript types and functions:
  - Types: `MCPServer`, `MCPTool`, `MCPTransport`, `MCPPermissionMode`, `MCPSyncStatus`.
  - Utilities: SSRF pre-validation helper, permission badge color mapper, header masking helper.
  - Zero `@mui/*`, `react`, or `react-router-dom` imports to ensure headless Node.js test execution.

### 6.2 Unscoped Admin Service Client (`frontend/src/services/mcpService.ts`)
- Dedicated Axios instance (`mcpApiClient = axios.create(...)`).
- Injects `Authorization: Bearer <token>` from `adminAuth.ts`.
- **Strictly unscoped**: NEVER imports `api.ts` or injects `X-KB-ID`, `X-Tenant-ID`, or `X-Project-ID`.
- Handles 401 with session epoch check and redirects to `/admin/login`.

### 6.3 Offline Test Suite (`frontend/tests/stage17-mcp-offline.test.cjs`)
- Verifies DTO types, transport options, SSRF pre-check, header masking, and API client request interceptors offline.

---

## 7. Implementation Advisories (`ADV-17A-01` .. `ADV-17A-06`)

To ensure smooth delivery and eliminate regression risks during Step 17B implementation, the following binding advisories are issued:

### ADV-17A-01: Update `ALLOWED_TRACE_KINDS` in `agent_react_engine.py`
In `backend/services/agent_react_engine.py`, `_emit` asserts `assert kind in ALLOWED_TRACE_KINDS` (line 687). Currently, `ALLOWED_TRACE_KINDS` only includes `{"thought", "action", "observation", "tool_error", "citation", "answer", "cancelled", "revoked"}`. Emitting `kind="approval_required"` when pausing for `confirm_before_write` will trigger an `AssertionError`.
- **Mandatory Action**: Add `"approval_required"` to `ALLOWED_TRACE_KINDS` in `backend/services/agent_react_engine.py`.

### ADV-17A-02: Strict Internal Route Naming Alignment (`discover` & `invoke`)
The Work Order catalog (`B09_B11_WORK_ORDERS_20261124.json`) and the governing contract explicitly designate `/api/internal/mcp/discover` and `/api/internal/mcp/invoke` as the two internal capability routes.
- **Mandatory Action**: Implement exactly `/api/internal/mcp/discover` and `/api/internal/mcp/invoke` in `backend/api/routes/mcp_internal.py`, register them in `backend/api/route_registry.py`, and update `EXPECTED_INTERNAL_PATHS` in `backend/tests/check_python_internal_route_inventory_unit.py` from 8 to 10 routes. Approval token issuance is handled in Go at `/api/v1/admin/mcp/tool-calls/approve`.

### ADV-17A-03: Dialect Gate & Shared Dev Isolation in New Python Test Scripts
Any new test script in `backend/tests/` creating a SQLAlchemy engine will be statically audited by `backend/tests/check_migration_cleanup_guards.py`.
- **Mandatory Action**: All new test scripts (e.g. `check_migrate_mcp_registry_rollback_unit.py`, `check_stage17_mcp_governance_unit.py`) must:
  1. Set `os.environ["GRAPHINSIGHT_BACKEND_ENV_FILE"] = str(tmp_env)`
  2. Inject `os.environ["ADMIN_DATABASE_URL"] = "sqlite:///:memory:"` or temp SQLite file (NEVER bare `DATABASE_URL`)
  3. Enforce the dialect gate: `if engine.dialect.name != "sqlite": raise SystemExit(9)`

### ADV-17A-04: Zero Duplicate Column Constraints in `models.py`
In `backend/admin/models.py`, `MCPServer` and `MCPTool` define table-level unique constraints (`uq_mcp_servers_uid`, `uq_mcp_tools_uid`, `uq_mcp_tools_server_name`) in `__table_args__`.
- **Mandatory Action**: Do NOT specify `unique=True` or `index=True` on `server_uid` or `tool_uid` inside `Column(...)`, as doing so creates redundant indexes and violates the duplicate index static guard. Use `BigInteger().with_variant(Integer, "sqlite")` for primary keys and foreign keys.

### ADV-17A-05: Reverse FK Drop Order in Migration Rollback
In `backend/admin/migrate_mcp_registry.py`, `mcp_tools` holds a foreign key reference to `mcp_servers.id`.
- **Mandatory Action**: During `--action rollback`, drop indexes on `mcp_tools`, drop table `mcp_tools`, drop indexes on `mcp_servers`, and then drop table `mcp_servers`. Never attempt to drop `mcp_servers` before `mcp_tools`.

### ADV-17A-06: Unconditional Link-Local SSRF Hard Block
When an administrator configures `allow_private_hosts=true` on an MCP server to access internal microservices, link-local addresses (`169.254.0.0/16`, `fe80::/10`, `::ffff:169.254.169.254`) and cloud metadata endpoints (`fd00:ec2::254/128`) MUST REMAIN UNCONDITIONALLY BLOCKED.
- **Mandatory Action**: Ensure that both Go's `isBlockedSSRFIP` and Python's `validate_mcp_endpoint_url` enforce the link-local hard-block regardless of the `allow_private_hosts` setting.

---

## 8. Verification Matrix & Preconditions

Before submitting Stage 17 delivery for code review (Step 17D), the author and QA must satisfy the full verification matrix:

1. **Python Migration Rollback Smoke**: `21/21 PASS` (Cases `#1..#21` including `migrate_mcp_registry.py`).
2. **Python Boundary Guards**: `30/30 PASS` (`run_unified_boundary_guards.py`), with all new test files passing `MIGRATION_CLEANUP_GUARDS_OK`.
3. **Python Internal Route Inventory**: `10/10 PASS` (`check_python_internal_route_inventory_unit.py`).
4. **Python Stage 17 Unit Suite**: `check_stage17_mcp_governance_unit.py` passing:
   - SSRF link-local hard block and private host filtering
   - Timeout and malformed JSON-RPC safe degradation
   - Credential masking and non-leakage
   - `confirm_before_write` fail-closed pause + HMAC token verified resume
   - SQLite dialect gate compliance
5. **Frontend Offline & Build Suite**:
   - `stage17-mcp-offline.test.cjs` PASS (`38+` tests total across offline suite)
   - `npx tsc --noEmit --incremental false` (0 errors)
   - `npm run build` clean
6. **Go Offline `-race` Suite**: `go test -race -count=1 ./...` ALL PASS.
7. **Go Real-PG16 `-race` L2 Suite**:
   - `TestStage17MCPGovernanceL2RealPG` in disposable container `gi-stage17-pg16` (port `55443`): `SKIP=0, FAIL=0`.
   - Clean container teardown freeing port `55443`.
8. **Frozen Baselines**: Zero drift across all 13 frozen files.

---

## 9. Final Pre-Code Contract Review Verdict

The architecture, security guardrails, database migration design, API routing, and ReAct fail-closed mechanisms specified in `GI_WO_120_02_STAGE17_CONTRACT_20261124.md` satisfy all requirements for Stage 17 (`GI-WO-120.02`).

**Final Verdict**: **`ACCEPT_STAGE17_CONTRACT_FOR_IMPLEMENTATION`**

The implementation team may proceed to Step 17B (Worktree Setup & Implementation).
