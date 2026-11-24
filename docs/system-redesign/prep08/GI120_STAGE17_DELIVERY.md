# Stage 17 Isolated Implementation Delivery (`GI-WO-120.02` — MCP Client Service & Tool Governance)

- **Generated (UTC)**: `2026-11-24T01:53:05Z`
- **Baseline Git Anchor**: `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` (`4516c9f`)
- **Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage17-mcp-governance`
- **Governing Contract**: `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_20261124.md` (`sha256:856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd`)
- **Contract Review**: `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_REVIEW_20261124.md` (`sha256:32a407e907007c6df15ae9ca8d403c5d5f9b8d22b10126dccdb4d27a7b7f7ca4`, `ACCEPT_STAGE17_CONTRACT_FOR_IMPLEMENTATION`)
- **Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage17-author-evidence/MANIFEST.json` (`sha256:ceac05671da72353f9de27ca40dcb8e87363c261f079bf9eb2690f5f1d775cf9`)

## 1. Scope Implemented

1. **ORM & Reversible Dual-Dialect Migration (`Case #21`)**:
   - `backend/admin/models.py`: Added `MCPServer` (`mcp_servers`) and `MCPTool` (`mcp_tools`) using `BigInteger().with_variant(Integer, "sqlite")` and zero duplicate `index=True`/`unique=True` (`ADV-17A-04`).
   - `backend/admin/migrate_mcp_registry.py` & `backend/tests/check_migrate_mcp_registry_rollback_unit.py` (`Case #21`, `ADV-17A-03` & `ADV-17A-05`): PG16/SQLite DDL, child-first rollback dropping `mcp_tools` before `mcp_servers`, SQLite dialect gate enforced.
2. **Python MCP Client, 10-Route Inventory & ReAct Approval Gate**:
   - `backend/services/mcp_client_service.py`: DNS `socket.getaddrinfo` SSRF validator (`ADV-17A-06` unconditionally hard-blocking `169.254.0.0/16`, `fe80::/10`, `::ffff:169.254.169.254`, `fd00:ec2::254`), `stdio` disabled unless `MCP_ALLOW_STDIO=true`, `<= 1 MiB` response cap, `1..60s` timeout, JSON-RPC 2.0 `tools/list` & `tools/call`, safe degradation with zero auth header leakage, AEAD header decryption, and single-use HMAC-SHA256 `verify_mcp_approval_token` bound to `(principal_id, server_uid, tool_name, args_sha256, exp)`.
   - `backend/services/agent_react_engine.py`: Added `"approval_required"` to `ALLOWED_TRACE_KINDS` (`ADV-17A-01`), integrated `mcp:<server_uid>:<tool_name>` dispatch enforcing `confirm_before_write` fail-closed pause (`status="awaiting_approval"`, `pending_approval` metadata, zero remote invocation when unapproved).
   - `backend/api/routes/mcp_internal.py`, `backend/api/route_registry.py`, `backend/tests/check_python_internal_route_inventory_unit.py` (`ADV-17A-02`): Mounted `/api/internal/mcp/discover` & `/api/internal/mcp/invoke` (`10/10` routes, zero `admin.*` imports).
   - `backend/tests/check_stage17_mcp_governance_unit.py` (`ADV-17A-03` SQLite dialect gate).
3. **Go Control Plane & Approval Gate**:
   - `go-backend/internal/config/config.go` (`MCPAllowStdio`), `go-backend/internal/adminstore/mcp_registry.go` (AEAD encrypted auth headers, masked responses, `IssueMCPApprovalToken`, `same_tx` audit), `go-backend/internal/httpserver/mcp_admin_native.go` & `handlers.go` (global-only authz, `OpsWriteFreezeGuard`, `400 STDIO_TRANSPORT_DISABLED`, link-local SSRF hard block + `mcp_ssrf_rejected` audit, 3-phase non-blocking `discover-tools` preserving existing `permission_mode`, `PATCH /tools/{uid}`, `POST /tool-calls/approve`).
4. **Frontend Services & Offline Tests**:
   - `frontend/src/services/mcpUtils.ts` (`0` React/`@mui/*` imports), unscoped Bearer-only `frontend/src/services/mcpService.ts` (never imports `api.ts` or injects `X-KB-ID`), `frontend/tests/stage17-mcp-offline.test.cjs`.

## 2. Verification Matrix Results (All Post-Final-Edit)

| Check | Result | Evidence Log |
|---|---|---|
| Python Migration Rollback Smoke | **21/21 PASS** (`exit 0`) | `python_migration_rollback.log` |
| Python Unified Boundary Guards | **30/30 PASS** (`exit 0`, including `MIGRATION_CLEANUP_GUARDS_OK`) | `python_boundary_guards.log` |
| Python Internal Route Inventory | **10/10 PASS** (`exit 0`) | `python_internal_route_inventory.log` |
| Python Stage 17 MCP Governance Unit | **PASS** (`STAGE17_MCP_GOVERNANCE_UNIT_OK`, `exit 0`) | `python_stage17_unit.log` |
| Python Stage 16 ReAct/Chunking Unit | **PASS** (`STAGE16_AGENT_REACT_AND_CHUNKING_UNIT_OK`, `exit 0`) | `python_stage16_unit.log` |
| Frontend Offline + `tsc --noEmit` + `npm run build` | **37/37 PASS**, `0` TS errors, `vite build` clean (`exit 0`) | `frontend_offline_build.log` |
| Go Offline `-race` (`go test -race -count=1 ./...`) | **ALL PACKAGES PASS** (`exit 0`) | `go_offline_race.log` |
| Disposable PG16 (`gi-stage17-pg16`, `:55443`) Migrations + Go L2 `-race` | **PASS=16 SKIP=0 FAIL=0** (`TestStage17MCPGovernanceL2RealPG` PASS, container & port cleanly removed) | `pg16_migrations.log`, `go_l2_realpg.log` |
| 13 Frozen Files Drift Check | **0 drift** (`13/13` exact baseline SHA-256 parity) | `frozen_sha256.log` |

## 3. Worktree File Checksums

| File | Bytes | SHA-256 |
|---|---|---|
| `backend/admin/models.py` | 47153 | `7752147392a6ea9f21145b2194293e8fdd1924e8eeead7b44cb49f1ae9e1547e` |
| `backend/admin/migrate_mcp_registry.py` | 13859 | `e7815de0de6a9cc57807797c115862adbec36acc984512d36db602a6b7aa5959` |
| `backend/api/route_registry.py` | 1114 | `15a987d88841b858fe72b074d6fd0a3edfb1c8aa1f0fe19cb5049f03fed9e3d3` |
| `backend/api/routes/mcp_internal.py` | 6145 | `28e0a8cb031b46bac223f860d324d88d7b82fd2c9ba79f9c30416a86f9e0992c` |
| `backend/services/agent_react_engine.py` | 42091 | `c071f777105914186db168cf686f342c082195081e6750f0d7ea277641899adf` |
| `backend/services/mcp_client_service.py` | 24033 | `7e492434d5f88168cceb3bf26d331ae723227b83b64fd01b39f9c3dd9a3348c1` |
| `backend/tests/check_migrate_mcp_registry_rollback_unit.py` | 6062 | `587c9be179578bf7c2cb0c76c501fcef3da1477df2e98829bfc950edde7ccf03` |
| `backend/tests/check_python_internal_route_inventory_unit.py` | 1658 | `91841194b4c8cf0d1a0d95c42dba109aac17117eb9a2ddeac84220b21863d9ef` |
| `backend/tests/check_stage17_mcp_governance_unit.py` | 13604 | `ee6fa82b664a9d22641da34bed73f407f40cbfa9b889c4a155f2895cf5b8342f` |
| `backend/tests/run_migration_rollback_smoke.py` | 3829 | `c933f955286ea04f382c8aba314db7670a10303c04a76e2a450fda831a6248b3` |
| `go-backend/internal/config/config.go` | 9446 | `8b3346ee6aab174548536882ecdf4b39963a3d40ba4bbc4c5d667c023c372322` |
| `go-backend/internal/adminstore/mcp_registry.go` | 40788 | `e0185e50f36da59ef9f506167b25c107eca37135f8a8c2b8acc77d45ca7f7a02` |
| `go-backend/internal/adminstore/mcp_registry_test.go` | 4240 | `f806643ba905c58cff1eb965c01c3fde989bc3e75ddd76c695cbb66fdbb8b0ce` |
| `go-backend/internal/httpserver/handlers.go` | 92165 | `e3175d6c1a26c4716c1aa82d7c13896879479f71081cd96cc59e1fe0208c8409` |
| `go-backend/internal/httpserver/mcp_admin_native.go` | 26247 | `e3015d48526e25abf9de9e28900d89ba350b2cb9d4f20b15bc2b8f68b37b6088` |
| `go-backend/internal/httpserver/mcp_admin_native_test.go` | 11326 | `c61c6ded9458cb0cbdd1cb05766cb78403ddb23d36dc8ca0826d1145f255fc8b` |
| `go-backend/internal/httpserver/stage17_mcp_l2_realpg_test.go` | 12282 | `34305dbb61835ab769c7fc3a03ecf302abecc84eeed5a1aaca6a48218fa98825` |
| `frontend/src/services/mcpService.ts` | 4123 | `5695af0940a966b976deb8528ee63d7c434aba3cd7cfb5ff6f1191f631ea9af0` |
| `frontend/src/services/mcpUtils.ts` | 6398 | `937b35b811ec54e77f1e2e2ac69f7240fc47b684e19a26ae93b65122cd731905` |
| `frontend/tests/stage17-mcp-offline.test.cjs` | 5590 | `44e181c5db2dd89f8f286bf16049965f9a8eafe2e34901099bf4ad55f10a2945` |
