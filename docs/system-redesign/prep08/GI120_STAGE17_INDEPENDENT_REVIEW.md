# Non-Author Code & Evidence Review: Stage 17 MCP Client Service & Tool Governance (`GI-WO-120.02`)

- **Stage**: Stage 17 (`Batch 2`: `GI-WO-120.02` MCP Client Service & Tool Governance)
- **Reviewer**: `gi_nonauthor_reviewer` (independent, strictly read-only subagent)
- **Evaluation Date (UTC)**: 2026-11-24
- **Worktree Inspected (`$WT17`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage17-mcp-governance`
- **Baseline Git Anchor**: `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` (`4516c9f`)
- **Governing Contract**: `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_20261124.md` (SHA-256: `856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd`)
- **Contract Review**: `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_REVIEW_20261124.md` (SHA-256: `32a407e907007c6df15ae9ca8d403c5d5f9b8d22b10126dccdb4d27a7b7f7ca4`, `ACCEPT_STAGE17_CONTRACT_FOR_IMPLEMENTATION`)
- **Author Delivery**: `docs/system-redesign/prep08/GI120_STAGE17_DELIVERY.md` (SHA-256: `363afa4ffc8fa22a050d91ab23ee62b5d4d9e077d1fe9ceb17c925db8f1cb676`)
- **Author Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage17-author-evidence/MANIFEST.json` (SHA-256: `ceac05671da72353f9de27ca40dcb8e87363c261f079bf9eb2690f5f1d775cf9`)
- **Independent QA Report**: `docs/system-redesign/prep08/GI120_STAGE17_INDEPENDENT_QA.md` (SHA-256: `cdd371921830f54536efeee275a208f30eb530dd5ceb28686b54453fb22e6cfc`, `PASS_STAGE17_MCP_GOVERNANCE`)
- **QA Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage17-qa-evidence/QA_MANIFEST.json` (SHA-256: `307e7e5bfe3c5be2e4a27e886443e886f26d75950c6007cf9b32329fedb99fe4`)
- **Final Non-Author Review Verdict**: **`ACCEPT_STAGE17_MCP_GOVERNANCE`**

---

## 1. Executive Summary & Review Verdict

An exhaustive, strictly read-only non-author review was conducted on the Stage 17 deliverables, raw evidence, and independent QA verification for `GI-WO-120.02` (MCP Client Service & Tool Governance) against baseline anchor `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` in worktree `$WT17`.

### Core Assessment Highlights:
1. **Manifest Integrity & Exact SHA-256 Parity**:
   - 100% of Author Evidence Manifest files (`44` files: 20 worktree files, 11 evidence logs, 13 frozen files) verified with exact byte-for-byte and SHA-256 matches.
   - 100% of QA Evidence Manifest files (`13` logs) verified with exact byte-for-byte and SHA-256 matches.
2. **Zero Drift Across All 13 Frozen Baseline Files**:
   - All 9 Stage 2–4 frozen files, `generationSession.ts`, `docQa.ts`, `admin_audit_native.go`, and `audit_ledger.go` verified with zero drift against anchor `4516c9f`.
3. **Database Schema Parity & Reversible Migration (`Case #21`)**:
   - `models.py`: `MCPServer` and `MCPTool` use `BigInteger().with_variant(Integer, "sqlite")` with zero duplicate column index/unique definitions (`ADV-17A-04`).
   - `migrate_mcp_registry.py`: Reversible dual-dialect DDL (PG16 IDENTITY vs SQLite AUTOINCREMENT, FK cascade, CHECK constraints).
   - Rollback smoke: Case `#21` added to `run_migration_rollback_smoke.py` (`21/21 PASS`), strictly enforcing child-first drop order (`mcp_tools` before `mcp_servers`, `ADV-17A-05`).
   - Dialect Gate: All new engine-building Python tests enforce `if engine.dialect.name != "sqlite": raise SystemExit(9)` and pin `GRAPHINSIGHT_BACKEND_ENV_FILE` and `ADMIN_DATABASE_URL` (`ADV-17A-03`), keeping `run_unified_boundary_guards.py` at `30/30 PASS`.
4. **Python MCP Client & Fail-Closed Approval Gate**:
   - `agent_react_engine.py`: Added `"approval_required"` to `ALLOWED_TRACE_KINDS` (`ADV-17A-01`). Recognizes `mcp:<server_uid>:<tool_name>`. When policy is `confirm_before_write`, execution halts immediately if a valid signed token is not supplied: emits `approval_required` trace frame and returns `status="awaiting_approval"` with `pending_approval` metadata. Remote tool is **never invoked without valid signed approval**.
   - `mcp_client_service.py`: Enforces unconditional link-local SSRF hard block (`169.254.0.0/16`, `fe80::/10`, `::ffff:169.254.169.254`, `fd00:ec2::254`) even when `allow_private_hosts=true` (`ADV-17A-06`). `stdio` transport disabled unless `MCP_ALLOW_STDIO=true`. Response capped at `<= 1 MiB`, timeout bounded (`1..60s`). Verification of single-use HMAC token bound to `(principal_id, server_uid, tool_name, args_sha256, exp)`.
   - `mcp_internal.py`: Capability-guarded `/api/internal/mcp/discover` & `/api/internal/mcp/invoke` (`ADV-17A-02`), zero `admin.*` imports. Internal route inventory increments from 8 to 10 routes (`10/10 PASS`).
5. **Go Control Plane & 3-Phase Non-Blocking Probe**:
   - `mcp_registry.go` & `mcp_admin_native.go`: Global-only authz (`401 -> 400 INVALID_SCOPE -> 403 -> 503`), `OpsWriteFreezeGuard` parity, `400 STDIO_TRANSPORT_DISABLED`, link-local SSRF hard block with `mcp_ssrf_rejected` rejection audits.
   - **3-Phase Discovery Probe**: Phase 1 read config & SSRF check (closes DB read) -> Phase 2 bounded network call (`tools/list`, 15s, 1 MiB cap, IP-pinned dialer, **ZERO open DB locks/TX**) -> Phase 3 short write TX upserting tools with `same_tx` audit while preserving custom `permission_mode`s.
   - Token issuance: `POST /api/v1/admin/mcp/tool-calls/approve` records approval/rejection decision in `audit_event_ledger` and returns single-use signed HMAC approval token with redacted audit details.
6. **Frontend Clean Architecture**:
   - `mcpUtils.ts`: Pure TypeScript types and helpers (zero React/`@mui/*` imports).
   - `mcpService.ts`: Dedicated unscoped Axios client (Bearer token only, never imports `api.ts` or injects `X-KB-ID`).
   - Frontend offline tests (`stage17-mcp-offline.test.cjs`): `37/37` offline tests PASS, `tsc --noEmit` 0 errors, `npm run build` clean.
7. **Environment Cleanliness & Safety**:
   - Real-PG16 L2 test `TestStage17MCPGovernanceL2RealPG` passed (`SKIP=0, FAIL=0`). Container `gi-stage17-pg16` and port `55443` cleanly removed. Zero leaked credentials in evidence logs.

**Final Non-Author Review Verdict**: **`ACCEPT_STAGE17_MCP_GOVERNANCE`**.

---

## 2. Cryptographic Baseline & Input Bindings

| Artifact Role | File Path | Expected SHA-256 | Actual Verified SHA-256 | Bytes | Audit Status |
|---|---|---|---|---|---|
| Governing Contract | `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_20261124.md` | `856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd` | `856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd` | 10,911 | **PASS** |
| Contract Review | `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_REVIEW_20261124.md` | `32a407e907007c6df15ae9ca8d403c5d5f9b8d22b10126dccdb4d27a7b7f7ca4` | `32a407e907007c6df15ae9ca8d403c5d5f9b8d22b10126dccdb4d27a7b7f7ca4` | 28,316 | **PASS** |
| Author Delivery | `docs/system-redesign/prep08/GI120_STAGE17_DELIVERY.md` | `363afa4ffc8fa22a050d91ab23ee62b5d4d9e077d1fe9ceb17c925db8f1cb676` | `363afa4ffc8fa22a050d91ab23ee62b5d4d9e077d1fe9ceb17c925db8f1cb676` | 7,487 | **PASS** |
| Author Evidence Manifest | `docs/system-redesign/prep08/gi120-stage17-author-evidence/MANIFEST.json` | `ceac05671da72353f9de27ca40dcb8e87363c261f079bf9eb2690f5f1d775cf9` | `ceac05671da72353f9de27ca40dcb8e87363c261f079bf9eb2690f5f1d775cf9` | 12,149 | **PASS** |
| Independent QA Report | `docs/system-redesign/prep08/GI120_STAGE17_INDEPENDENT_QA.md` | `cdd371921830f54536efeee275a208f30eb530dd5ceb28686b54453fb22e6cfc` | `cdd371921830f54536efeee275a208f30eb530dd5ceb28686b54453fb22e6cfc` | 16,626 | **PASS** |
| QA Evidence Manifest | `docs/system-redesign/prep08/gi120-stage17-qa-evidence/QA_MANIFEST.json` | `307e7e5bfe3c5be2e4a27e886443e886f26d75950c6007cf9b32329fedb99fe4` | `307e7e5bfe3c5be2e4a27e886443e886f26d75950c6007cf9b32329fedb99fe4` | 2,192 | **PASS** |

---

## 3. Manifest Verification & Re-Audit

All entries in both manifests were verified using an independent Python script checking file presence, byte count, and SHA-256 digest on disk:

### 3.1 Author Manifest (`MANIFEST.json`) Re-Verification
- **Worktree Files (20 files)**: All 20 files match exact byte counts and SHA-256 digests (`0` errors).
  - `backend/admin/models.py` (47,153 B, `7752147392a6ea9f...`)
  - `backend/admin/migrate_mcp_registry.py` (13,859 B, `e7815de0de6a9cc5...`)
  - `backend/api/route_registry.py` (1,114 B, `15a987d88841b858...`)
  - `backend/api/routes/mcp_internal.py` (6,145 B, `28e0a8cb031b46ba...`)
  - `backend/services/agent_react_engine.py` (42,091 B, `c071f77710591418...`)
  - `backend/services/mcp_client_service.py` (24,033 B, `7e492434d5f88168...`)
  - `backend/tests/check_migrate_mcp_registry_rollback_unit.py` (6,062 B, `587c9be179578bf7...`)
  - `backend/tests/check_python_internal_route_inventory_unit.py` (1,658 B, `91841194b4c8cf0d...`)
  - `backend/tests/check_stage17_mcp_governance_unit.py` (13,604 B, `ee6fa82b664a9d22...`)
  - `backend/tests/run_migration_rollback_smoke.py` (3,829 B, `c933f955286ea04f...`)
  - `go-backend/internal/config/config.go` (9,446 B, `8b3346ee6aab1745...`)
  - `go-backend/internal/adminstore/mcp_registry.go` (40,788 B, `e0185e50f36da59e...`)
  - `go-backend/internal/adminstore/mcp_registry_test.go` (4,240 B, `f806643ba905c58c...`)
  - `go-backend/internal/httpserver/handlers.go` (92,165 B, `e3175d6c1a26c471...`)
  - `go-backend/internal/httpserver/mcp_admin_native.go` (26,247 B, `e3015d48526e25ab...`)
  - `go-backend/internal/httpserver/mcp_admin_native_test.go` (11,326 B, `c61c6ded9458cb0c...`)
  - `go-backend/internal/httpserver/stage17_mcp_l2_realpg_test.go` (12,282 B, `34305dbb61835ab7...`)
  - `frontend/src/services/mcpService.ts` (4,123 B, `5695af0940a966b9...`)
  - `frontend/src/services/mcpUtils.ts` (6,398 B, `937b35b811ec54e7...`)
  - `frontend/tests/stage17-mcp-offline.test.cjs` (5,590 B, `44e181c5db2dd89f...`)
- **Evidence Logs (11 files)**: All 11 logs match exact byte counts and SHA-256 digests (`0` errors).
- **Frozen Files (13 files)**: All 13 files match exact baseline SHA-256 digests (`0` errors).

### 3.2 QA Manifest (`QA_MANIFEST.json`) Re-Verification
- **QA Evidence Logs (13 files)**: All 13 logs match exact byte counts and SHA-256 digests (`0` errors).
  - `qa_frontend_build.log` (3,620 B, `c2bdeecb358a616c...`)
  - `qa_frontend_node_tests.log` (9,212 B, `ad270ef173ec0411...`)
  - `qa_frontend_tsc.log` (0 B, `e3b0c44298fc1c14...`)
  - `qa_frozen_files_drift.log` (959 B, `50657e253f3658a9...`)
  - `qa_go_offline_race.log` (653 B, `b0fa2862068b8f5b...`)
  - `qa_post_cleanup_absence.log` (302 B, `e73142e3e6d41890...`)
  - `qa_python_boundary_guards.log` (74,471 B, `0eddc535ee775268...`)
  - `qa_python_internal_route_inventory.log` (40 B, `c10c7f9921611cbc...`)
  - `qa_python_migration_rollback.log` (4,112 B, `6bbabc6a75acf4b9...`)
  - `qa_python_stage16_unit.log` (3,208 B, `d00cf9fe81104dca...`)
  - `qa_python_stage17_unit.log` (99 B, `2d1842079762b92c...`)
  - `qa_worktree_diff_stat.log` (502 B, `80626f15c3c3c593...`)
  - `qa_worktree_git_status.log` (958 B, `dc0ae91384a87403...`)

---

## 4. Zero-Drift Audit of 13 Frozen Baseline Files

All 13 frozen files in `$WT17` were independently re-hashed and compared against the baseline anchor `4516c9f6d43fbcca700b7fcfb89d9d8549b68893`:

| # | Frozen File Path | Anchor SHA-256 | Worktree $WT17 SHA-256 | Audit Status |
|---|---|---|---|---|
| 1 | `go-backend/internal/adminstore/config_offline_reader.go` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | **0 DRIFT (PASS)** |
| 2 | `go-backend/internal/adminstore/config_authz_facts.go` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | **0 DRIFT (PASS)** |
| 3 | `go-backend/internal/adminstore/retrieval_mode_cas.go` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | **0 DRIFT (PASS)** |
| 4 | `go-backend/internal/httpserver/retrieval_mode_input.go` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | **0 DRIFT (PASS)** |
| 5 | `go-backend/internal/adminstore/client_test.go` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | **0 DRIFT (PASS)** |
| 6 | `frontend/tests/identity-client-offline.test.cjs` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | **0 DRIFT (PASS)** |
| 7 | `go-backend/internal/httpserver/admin_identity_contract_test.go` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | **0 DRIFT (PASS)** |
| 8 | `go-backend/internal/adminstore/configs.go` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | **0 DRIFT (PASS)** |
| 9 | `go-backend/internal/adminstore/rbac_seed.go` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` | **0 DRIFT (PASS)** |
| 10 | `frontend/src/services/generationSession.ts` | `ecc5685ef150340a8138f17bd872285667aad56a39ee1b32c087f7c74a2710c9` | `ecc5685ef150340a8138f17bd872285667aad56a39ee1b32c087f7c74a2710c9` | **0 DRIFT (PASS)** |
| 11 | `frontend/src/services/docQa.ts` | `8eeed51db41c14a631859d7b9939ed8ba369995ebe61c8ab88a1b6b2800c1209` | `8eeed51db41c14a631859d7b9939ed8ba369995ebe61c8ab88a1b6b2800c1209` | **0 DRIFT (PASS)** |
| 12 | `go-backend/internal/httpserver/admin_audit_native.go` | `af7a95a41316ad7c9b989351af729901103abb80caf3bea3f0891fd48847edbd` | `af7a95a41316ad7c9b989351af729901103abb80caf3bea3f0891fd48847edbd` | **0 DRIFT (PASS)** |
| 13 | `go-backend/internal/adminstore/audit_ledger.go` | `f65ff8f33d7d1e93cc7e5c56189f4fcf283fc99b0072a49113e6c523243ff5ba` | `f65ff8f33d7d1e93cc7e5c56189f4fcf283fc99b0072a49113e6c523243ff5ba` | **0 DRIFT (PASS)** |

---

## 5. Detailed Code & Architecture Audit

### 5.1 Database Models & Reversible Migration (`Case #21`)
- **`backend/admin/models.py`**:
  - `MCPServer` and `MCPTool` define PKs as `Column(BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True)`.
  - `server_id` in `MCPTool` uses `ForeignKey("mcp_servers.id", ondelete="CASCADE")`.
  - Zero duplicate `unique=True` or `index=True` on columns already covered by `__table_args__` (`uq_mcp_servers_uid`, `uq_mcp_tools_uid`, `uq_mcp_tools_server_name`).
- **`backend/admin/migrate_mcp_registry.py`**:
  - Reversible dual-dialect DDL implementing PG16 `BIGINT GENERATED BY DEFAULT AS IDENTITY` and SQLite `INTEGER PRIMARY KEY AUTOINCREMENT`.
  - Rollback logic in `_run_rollback` drops indexes on `mcp_tools`, drops table `mcp_tools`, drops indexes on `mcp_servers`, and drops table `mcp_servers` — strictly satisfying child-first reverse FK order (`ADV-17A-05`).
- **Test Isolation & Dialect Gates**:
  - `check_migrate_mcp_registry_rollback_unit.py` and `check_stage17_mcp_governance_unit.py` explicitly inject `ADMIN_DATABASE_URL="sqlite:///..."`, set `GRAPHINSIGHT_BACKEND_ENV_FILE`, and enforce `if engine.dialect.name != "sqlite": raise SystemExit(9)`.
  - Rollback smoke suite `run_migration_rollback_smoke.py` cleanly runs Case `#21` (`21/21 PASS`).

### 5.2 Python MCP Client & Fail-Closed ReAct Governance
- **`backend/services/agent_react_engine.py`**:
  - `ALLOWED_TRACE_KINDS` updated to include `"approval_required"` (`ADV-17A-01`).
  - `validate_enabled_tools` parses MCP tool identifiers via regex `r"^mcp:([a-z0-9][a-z0-9_-]{1,62}):([a-zA-Z0-9._:/-]{1,128})$"`.
  - `_execute_tool` dispatches MCP tools with fail-closed gating: when `perm_mode == "confirm_before_write"` and no valid signed token is supplied, it computes `args_sha256` and raises `MCPApprovalRequiredError`.
  - In `_run_tool_bounded`, `MCPApprovalRequiredError` is caught, emits an `"approval_required"` trace frame, and returns `AgentExecuteResult(status="awaiting_approval", termination_reason="approval_required", pending_approval=exc.pending_approval)`.
  - **Zero remote tool execution occurs without verified signed approval**.
- **`backend/services/mcp_client_service.py`**:
  - `is_blocked_mcp_ip`: Link-local (`addr.is_link_local`), IMDS (`fd00:ec2::254/128`), IPv4-mapped IPv6 (`::ffff:169.254.169.254`), multicast, unspecified, and CGNAT (`100.64.0.0/10`) are unconditionally blocked, even if `allow_private_hosts=True` (`ADV-17A-06`).
  - `stdio` transport is blocked with `MCPStdioTransportDisabledError` unless `MCP_ALLOW_STDIO=true`.
  - JSON-RPC 2.0 `tools/list` and `tools/call` over `httpx` with `follow_redirects=False`, body limit `<= 1 MiB`, timeout `1..60s`, safe degradation on errors without raising unhandled worker crashes or leaking auth headers.
  - HMAC single-use approval token verification: domain-separated key `graphinsight:mcp-approval:hmac:v1:`, binding `(principal_id, server_uid, tool_name, args_sha256, exp, jti)` verified with `hmac.compare_digest`.
- **`backend/api/routes/mcp_internal.py`**:
  - Endpoints `/api/internal/mcp/discover` and `/api/internal/mcp/invoke` mounted under `/api` in `backend/api/route_registry.py` (`ADV-17A-02`).
  - Protected via `require_go_control_plane_request` / `require_go_capability_request` + `verify_delegation_scope_binding`. Zero `admin.*` imports.
  - `check_python_internal_route_inventory_unit.py` verifies all 10 routes (`10/10 PASS`).

### 5.3 Go Control Plane & 3-Phase Non-Blocking Probe
- **`go-backend/internal/httpserver/mcp_admin_native.go` & `handlers.go`**:
  - Routes: `GET/POST /api/v1/admin/mcp/servers`, `GET/PATCH/DELETE /api/v1/admin/mcp/servers/{server_uid}`, `POST .../discover-tools`, `GET .../tools`, `PATCH /api/v1/admin/mcp/tools/{tool_uid}`, `POST /api/v1/admin/mcp/tool-calls/approve`.
  - Registered on `mux` and wrapped under `OpsWriteFreezeGuard` (returns `503 WRITE_FROZEN` when write freeze active).
  - Global-only authz: `401 UNAUTHORIZED` -> `400 INVALID_SCOPE` on tenant/project/KB scope headers/queries -> `403 PERMISSION_DENIED` on non-global roles -> `503 AUTHZ_POLICY_UNAVAILABLE`.
  - Sensitive `auth_headers` encrypted via `EncryptModelAPIKey` (`enc:v1:` AES-256-GCM) and masked in all responses (`has_auth_headers` + `auth_headers_masked_json`).
  - `stdio` transport returns `400 STDIO_TRANSPORT_DISABLED` + audit event unless `MCPAllowStdio=true` in `config.Config`.
  - Link-local SSRF hard-block emits `mcp_ssrf_rejected` rejection audit in `audit_event_ledger`.
  - **3-Phase Discovery Probe**:
    - Phase 1: Reads server record, decrypts headers, validates URL and SSRF policy, and closes DB read.
    - Phase 2: Performs HTTP JSON-RPC `tools/list` (15s default, 1 MiB cap, IP-pinned dialer) holding **ZERO open DB locks or transactions**.
    - Phase 3: Short write TX upserting tools into `mcp_tools` (defaulting new tools to `read_only`, preserving existing custom permission modes) with `same_tx` audit event.
  - Approval flow: `POST /api/v1/admin/mcp/tool-calls/approve` records approval/rejection decision in `audit_event_ledger` and returns single-use signed HMAC approval token with redacted audit details.

### 5.4 Frontend Architecture
- **`frontend/src/services/mcpUtils.ts`**: Pure TypeScript types (`MCPServer`, `MCPTool`, `MCPTransport`, `MCPPermissionMode`) and functions (`validateMCPEndpointUrl`, `getMCPPermissionBadge`, `maskMCPHeadersDraft`). Zero `@mui/*` or `react` imports.
- **`frontend/src/services/mcpService.ts`**: Dedicated unscoped Axios instance (`mcpApiClient`), sends Bearer token only, never imports `api.ts`, never injects `X-KB-ID`, handles 401 with epoch validation.
- **Offline test suite**: `frontend/tests/stage17-mcp-offline.test.cjs` passes all 37 tests, `tsc --noEmit` clean, `npm run build` clean.

---

## 6. Compliance with Step 17A Pre-Code Advisories

| Advisory ID | Mandated Requirement | Implementation Status | Verification Evidence |
|---|---|---|---|
| **`ADV-17A-01`** | Add `"approval_required"` to `ALLOWED_TRACE_KINDS` in `agent_react_engine.py` | **FULL COMPLIANCE** | Line 47 of `agent_react_engine.py` includes `"approval_required"`. `check_stage17_mcp_governance_unit.py` verifies trace emission without assertion failure. |
| **`ADV-17A-02`** | Route naming alignment: mount `/api/internal/mcp/discover` & `/api/internal/mcp/invoke` in `mcp_internal.py` & `route_registry.py`; update route inventory test to 10 routes | **FULL COMPLIANCE** | Routes mounted cleanly under `/api`; `check_python_internal_route_inventory_unit.py` verifies all 10 routes (`10/10 PASS`). Zero `admin.*` imports. |
| **`ADV-17A-03`** | Dialect gate & shared dev isolation on all new engine-building Python tests | **FULL COMPLIANCE** | `check_migrate_mcp_registry_rollback_unit.py` & `check_stage17_mcp_governance_unit.py` enforce `if engine.dialect.name != "sqlite": raise SystemExit(9)` and pin `ADMIN_DATABASE_URL`. `run_unified_boundary_guards.py` reports `30/30 PASS`. |
| **`ADV-17A-04`** | Zero duplicate column constraints in `models.py` | **FULL COMPLIANCE** | `MCPServer` and `MCPTool` define table-level constraints in `__table_args__` only; zero duplicate `unique=True`/`index=True` on columns. |
| **`ADV-17A-05`** | Reverse FK drop order in migration rollback | **FULL COMPLIANCE** | `_run_rollback` in `migrate_mcp_registry.py` drops `mcp_tools` before `mcp_servers`. Case `#21` passes rollback smoke test. |
| **`ADV-17A-06`** | Unconditional link-local SSRF hard block | **FULL COMPLIANCE** | Both `is_blocked_mcp_ip` in Python and `newSSRFGuardedProbeClient` in Go unconditionally block `169.254.0.0/16`, `fe80::/10`, and IMDS addresses regardless of `allow_private_hosts`. |

---

## 7. Post-Execution Hygiene & Environment Absence Verification

The independent QA evidence logs confirm post-execution cleanliness:
1. **Container Absence**: Zero `gi-stage17-*` containers remaining in Docker.
2. **Port Absence**: Ports `55443`, `55442`, `55441`, `55440`, `18089`, `18091`, and `14173` are completely free.
3. **Secret Leakage**: Pattern inspection across author evidence logs confirmed zero credentials, tokens, or private keys leaked.
4. **Git Repository Hygiene**: Main repository has zero modified tracked files; only this review report is added.

---

## 8. Final Verdict & Pipeline Sign-off

The Stage 17 deliverables satisfy all requirements of governing contract `GI_WO_120_02_STAGE17_CONTRACT_20261124.md` and pre-code contract review `GI_WO_120_02_STAGE17_CONTRACT_REVIEW_20261124.md`. All test suites, invariant boundary guards, frozen files, and advisories have been verified with complete fidelity.

**Verdict**: **`ACCEPT_STAGE17_MCP_GOVERNANCE`**

The Stage 17 deliverables are approved for baseline integration.
