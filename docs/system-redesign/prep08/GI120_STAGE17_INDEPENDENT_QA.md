# Independent QA Report: Stage 17 MCP Governance (`GI-WO-120.02`)

- **Stage**: Stage 17 (`GI-WO-120.02` MCP Client Service & Tool Governance — Batch 2)
- **Work Order**: `GI-WO-120.02`
- **Evaluation Date**: 2026-11-24 (UTC 2026-11-24T02:00:00Z)
- **QA Agent**: Independent QA Subagent
- **Worktree Inspected (`$WT17`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage17-mcp-governance`
- **Baseline Git Anchor**: `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` (`4516c9f`)
- **Governing Contract**: `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_20261124.md` (SHA-256: `856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd`)
- **Contract Review**: `docs/system-redesign/prep08/GI_WO_120_02_STAGE17_CONTRACT_REVIEW_20261124.md` (SHA-256: `32a407e907007c6df15ae9ca8d403c5d5f9b8d22b10126dccdb4d27a7b7f7ca4`, `ACCEPT_STAGE17_CONTRACT_FOR_IMPLEMENTATION`)
- **Author Delivery**: `docs/system-redesign/prep08/GI120_STAGE17_DELIVERY.md` (SHA-256: `363afa4ffc8fa22a050d91ab23ee62b5d4d9e077d1fe9ceb17c925db8f1cb676`)
- **Author Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage17-author-evidence/MANIFEST.json` (SHA-256: `ceac05671da72353f9de27ca40dcb8e87363c261f079bf9eb2690f5f1d775cf9`)
- **QA Evidence Directory**: `docs/system-redesign/prep08/gi120-stage17-qa-evidence/`
- **QA Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage17-qa-evidence/QA_MANIFEST.json` (SHA-256: `307e7e5bfe3c5be2e4a27e886443e886f26d75950c6007cf9b32329fedb99fe4`)
- **Explicit QA Verdict**: `PASS_STAGE17_MCP_GOVERNANCE`

---

## 1. Executive Summary & QA Verdict

The Independent QA subagent performed an exhaustive and independent evaluation of the Stage 17 delivery covering `GI-WO-120.02` (MCP Client Service & Tool Governance — Batch 2).

All acceptance criteria, invariant constraints, frozen file protections, and architectural boundaries mandated by Governing Contract `GI_WO_120_02_STAGE17_CONTRACT_20261124.md` have been met with zero regressions:
1. **100% Verification of Author Evidence Manifest**: All 46 entries (11 raw evidence logs, 20 changed worktree files, 13 frozen files, and 2 governing contracts) in `gi120-stage17-author-evidence/MANIFEST.json` matched exact byte sizes and SHA-256 checksums.
2. **0 Drift Across All 13 Frozen Files**: All 9 Stage 2–4 frozen files, `frontend/src/services/generationSession.ts`, `frontend/src/services/docQa.ts`, `go-backend/internal/httpserver/admin_audit_native.go`, and `go-backend/internal/adminstore/audit_ledger.go` verified with zero drift against baseline anchor `4516c9f`.
3. **Independent Test Execution in `$WT17`**:
   - Python Migration Rollback Smoke: **21/21 PASS** (`SUMMARY total=21 failed=0`, including Case #21 `migrate_mcp_registry`).
   - Python Unified Boundary Guards: **30/30 PASS** (`SUMMARY total=30 failed=0`, `MIGRATION_CLEANUP_GUARDS_OK`).
   - Python Internal Route Inventory: **10/10 PASS** (`PYTHON_INTERNAL_ROUTE_INVENTORY_UNIT_OK`, including `/api/internal/mcp/discover` & `/api/internal/mcp/invoke`).
   - Python Stage 17 MCP Governance Unit: **PASS** (`STAGE17_MCP_GOVERNANCE_UNIT_OK`).
   - Python Stage 16 ReAct/Chunking Unit: **PASS** (`STAGE16_AGENT_REACT_AND_CHUNKING_UNIT_OK`).
   - Frontend Node Tests: **37/37 PASS** (`node --test tests/*.test.cjs`).
   - Frontend TypeScript Compilation: **0 errors** (`npx tsc --noEmit --incremental false`).
   - Frontend Vite Production Build: **0 warnings/errors** (`npm run build`).
   - Go Race Detector: **9/9 packages PASS** (`go test -race -count=1 ./...`).
4. **Environment Hygiene & Secret Leakage**: Zero leftover `gi-stage17-*` docker containers, zero listeners on port `55443` (and `55442`, `55441`, `55440`, `18089`, `18091`, `14173`), and zero leaked credentials in author logs.

**Final Verdict**: `PASS_STAGE17_MCP_GOVERNANCE`.

---

## 2. 100% Verification of Author Evidence Manifest

Author Evidence Manifest Path: `docs/system-redesign/prep08/gi120-stage17-author-evidence/MANIFEST.json` (SHA-256: `ceac05671da72353f9de27ca40dcb8e87363c261f079bf9eb2690f5f1d775cf9`)

### 2.1 Evidence Logs Verification (11 Files)
| Evidence File | Expected Bytes | Actual Bytes | Expected SHA-256 | Actual SHA-256 | Status |
|---|---|---|---|---|---|
| `frontend_offline_build.log` | 12831 | 12831 | `cfd9f22c803362a79fc2c4c82b0cb0409cb34b0d87ebca701c4097f4fa11c5d0` | `cfd9f22c...` | MATCH |
| `frozen_sha256.log` | 1492 | 1492 | `35280e1b4bf6d201798767c2567df00979740fda2ff47b9113807da5465f0d5b` | `35280e1b...` | MATCH |
| `go_l2_realpg.log` | 3757 | 3757 | `9a5e9e71b88019a86b2450ba71120281b37fe5fa11fb264ee133e387c2b0c363` | `9a5e9e71...` | MATCH |
| `go_offline_race.log` | 653 | 653 | `957a093ecda6177579f64bf50cf4fbf7565be007d4bca4bb83515ea2641e7fa8` | `957a093e...` | MATCH |
| `pg16_migrations.log` | 17609 | 17609 | `c30e893bfbed60d8a5775f284b3956cb8623b01851965bbd78627b16a04e548f` | `c30e893b...` | MATCH |
| `python_boundary_guards.log` | 74472 | 74472 | `01bd48bf7a710ba03ba452583842c2be9dbbb5bfb8a6d63ea089bc2132338f38` | `01bd48bf...` | MATCH |
| `python_internal_route_inventory.log` | 40 | 40 | `c10c7f9921611cbcfe431f0115f7d532946bc22ddb3bb1a41d6b706b2c827006` | `c10c7f99...` | MATCH |
| `python_migration_rollback.log` | 4112 | 4112 | `baf7c16e4f9ab361836f6d2e66699ff81816e8dbb0a2bfcfc1c4b7b2ce8f4672` | `baf7c16e...` | MATCH |
| `python_stage16_unit.log` | 3208 | 3208 | `bf89cd2b6a469f64c6778f5f466b093155700865cbbd6a2f7c040d34ddb4931f` | `bf89cd2b...` | MATCH |
| `python_stage17_unit.log` | 99 | 99 | `2d1842079762b92c067769d3fdd510c4081336d6d0973c428deb9f5d2464d599` | `2d184207...` | MATCH |
| `worktree_git_status.log` | 958 | 958 | `dc0ae91384a8740371f38b43fc65c055d99b3e45288e5be31013676cca089853` | `dc0ae913...` | MATCH |

### 2.2 Worktree Files & Frozen Files Verification
- All 20 worktree files recorded in `worktree_files` verified with exact byte sizes and SHA-256 checksums.
- All 13 frozen files recorded in `frozen_files` verified byte-for-byte identical.
- Total manifest entries verified: **46/46 items (100% PASS, 0 failures)**.

---

## 3. Zero-Drift Verification of 13 Frozen Files

Target Baseline Anchor: `4516c9f6d43fbcca700b7fcfb89d9d8549b68893` (`4516c9f`)

| Target Target | Category | Diff Lines vs `4516c9f` | Status |
|---|---|---|---|
| `go-backend/internal/adminstore/config_offline_reader.go` | Stage 2–4 Frozen | 0 | PASS |
| `go-backend/internal/adminstore/config_authz_facts.go` | Stage 2–4 Frozen | 0 | PASS |
| `go-backend/internal/adminstore/retrieval_mode_cas.go` | Stage 2–4 Frozen | 0 | PASS |
| `go-backend/internal/httpserver/retrieval_mode_input.go` | Stage 2–4 Frozen | 0 | PASS |
| `go-backend/internal/adminstore/client_test.go` | Stage 2–4 Frozen | 0 | PASS |
| `frontend/tests/identity-client-offline.test.cjs` | Stage 2–4 Frozen | 0 | PASS |
| `go-backend/internal/httpserver/admin_identity_contract_test.go` | Stage 2–4 Frozen | 0 | PASS |
| `go-backend/internal/adminstore/configs.go` | Stage 2–4 Frozen | 0 | PASS |
| `go-backend/internal/adminstore/rbac_seed.go` | Stage 2–4 Frozen | 0 | PASS |
| `frontend/src/services/generationSession.ts` | Stage 14 Frozen | 0 | PASS |
| `frontend/src/services/docQa.ts` | Stage 14 Frozen | 0 | PASS |
| `go-backend/internal/httpserver/admin_audit_native.go` | Stage 15 Frozen | 0 | PASS |
| `go-backend/internal/adminstore/audit_ledger.go` | Stage 15 Frozen | 0 | PASS |

Result: **All 13 frozen files have 0 drift against baseline anchor `4516c9f`**.

---

## 4. Independent Verification Suite Execution

All test suites were independently executed inside `$WT17` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage17-mcp-governance`).

### 4.1 Python Migration Rollback Smoke Test
- Command: `/home/yuanhuan/projects/GraphInsight/backend/.venv/bin/python3 backend/tests/run_migration_rollback_smoke.py`
- Result: **21/21 PASS** (`SUMMARY total=21 failed=0`).
- Case verified:
  - Case #21: `CASE migrate_mcp_registry` (`MIGRATE_MCP_REGISTRY_ROLLBACK_UNIT_OK`, 2.1s). Validated child-first rollback dropping `mcp_tools` before `mcp_servers`.
- Saved Evidence: `qa_python_migration_rollback.log`.

### 4.2 Python Unified Boundary Guards
- Command: `/home/yuanhuan/projects/GraphInsight/backend/.venv/bin/python3 backend/tests/run_unified_boundary_guards.py`
- Result: **30/30 PASS** (`SUMMARY total=30 failed=0`, `MIGRATION_CLEANUP_GUARDS_OK`).
- Saved Evidence: `qa_python_boundary_guards.log`.

### 4.3 Python Internal Route Inventory Unit Check
- Command: `/home/yuanhuan/projects/GraphInsight/backend/.venv/bin/python3 backend/tests/check_python_internal_route_inventory_unit.py`
- Result: **PASS** (`PYTHON_INTERNAL_ROUTE_INVENTORY_UNIT_OK`).
- Routes preserved intact: Exactly 10 internal capability routes:
  1. `/api/internal/agent/execute`
  2. `/api/internal/docqa`
  3. `/api/internal/docqa/deep-research`
  4. `/api/internal/docqa/health`
  5. `/api/internal/docqa/retrieval-diagnostics`
  6. `/api/internal/jobs/wake`
  7. `/api/internal/mcp/discover` (New in Stage 17)
  8. `/api/internal/mcp/invoke` (New in Stage 17)
  9. `/api/internal/nl2cypher`
  10. `/api/internal/vector/delete-doc`
- Saved Evidence: `qa_python_internal_route_inventory.log`.

### 4.4 Python Stage 17 MCP Governance Unit Tests
- Command: `/home/yuanhuan/projects/GraphInsight/backend/.venv/bin/python3 backend/tests/check_stage17_mcp_governance_unit.py`
- Result: **PASS** (`STAGE17_MCP_GOVERNANCE_UNIT_OK`).
- Validated: JSON-RPC 2.0 dispatch, HMAC-SHA256 single-use token verification, SSRF DNS blocking, stdio gating, ReAct approval pause.
- Saved Evidence: `qa_python_stage17_unit.log`.

### 4.5 Python Stage 16 ReAct/Chunking Unit Tests
- Command: `/home/yuanhuan/projects/GraphInsight/backend/.venv/bin/python3 backend/tests/check_stage16_agent_react_and_chunking_unit.py`
- Result: **PASS** (`STAGE16_AGENT_REACT_AND_CHUNKING_UNIT_OK`).
- Saved Evidence: `qa_python_stage16_unit.log`.

### 4.6 Frontend Node Tests
- Command: `node --test tests/*.test.cjs` in `$WT17/frontend`
- Result: **37/37 PASS** (0 failed, 0 cancelled, 0 skipped).
- Tests covering Stage 17 features:
  - Subtest 36: `Stage 17 mcpUtils: zero React/MUI deps, ADV-17A-06 link-local SSRF hard block, permission badges & masking`
  - Subtest 37: `Stage 17 mcpService is strictly unscoped (Bearer only, never imports api.ts or injects X-KB-ID)`
- Saved Evidence: `qa_frontend_node_tests.log`.

### 4.7 Frontend TypeScript Check
- Command: `npx tsc --noEmit --incremental false` in `$WT17/frontend`
- Result: **PASS** (Exit code 0, 0 type errors).
- Saved Evidence: `qa_frontend_tsc.log`.

### 4.8 Frontend Vite Production Build
- Command: `npm run build` in `$WT17/frontend`
- Result: **PASS** (Built in 13.01s, generated `dist/` without errors or warnings).
- Saved Evidence: `qa_frontend_build.log`.

### 4.9 Go Test with Race Detector
- Command: `go test -race -count=1 ./...` in `$WT17/go-backend`
- Result: **9/9 packages PASS** (Exit code 0):
  - `graphinsight/go-backend/internal/adminstore` (ok, 4.543s)
  - `graphinsight/go-backend/internal/app` (ok, 1.025s)
  - `graphinsight/go-backend/internal/config` (ok, 1.031s)
  - `graphinsight/go-backend/internal/contract` (ok, 1.030s)
  - `graphinsight/go-backend/internal/graph` (ok, 1.032s)
  - `graphinsight/go-backend/internal/httpserver` (ok, 13.467s)
  - `graphinsight/go-backend/internal/orchestrator` (ok, 1.125s)
  - `graphinsight/go-backend/internal/proxy` (ok, 1.026s)
  - `graphinsight/go-backend/internal/scope` (ok, 1.043s)
- Saved Evidence: `qa_go_offline_race.log`.

---

## 5. Post-Cleanup Absence & Secret Leakage Inspection

1. **Docker Container Absence**:
   - Command: `docker ps -a --filter "name=gi-stage17"`
   - Output: Empty (0 containers matching `gi-stage17-*`).
2. **Port Absence**:
   - Port `55443`: Free (0 listening sockets).
   - Port `55442`: Free.
   - Port `55441`: Free.
   - Port `55440`: Free.
   - Port `18089`: Free.
   - Port `18091`: Free.
   - Port `14173`: Free.
3. **Secret Leakage Inspection**:
   - Pattern scanner on author evidence directory: `grep -rnE "(password|secret|PRIVATE KEY|BEGIN RSA)" docs/system-redesign/prep08/gi120-stage17-author-evidence/`
   - Result: Matches were strictly confined to test fixture names (`"without copying secrets or writing tokens"`, `"secret_scanner_selftest"`, `TestAuthVersionL2RealPG`). Zero credentials, tokens, or private keys leaked.
- Saved Evidence: `qa_post_cleanup_absence.log`.

---

## 6. Architecture & Contract Conformance Audit

| Contract Requirement / Advisory | Implementation Audit Findings | Verdict |
|---|---|---|
| **Clean-Room Implementation** | Pure Python/Go/TS original implementation. Zero WeKnora code copying. | PASS |
| **Child-First Rollback (`ADV-17A-05`)** | `migrate_mcp_registry.py` drops `mcp_tools` before `mcp_servers` on rollback. | PASS |
| **SSRF Link-Local Hard Block (`ADV-17A-06`)** | `mcp_client_service.py` unconditionally blocks `169.254.0.0/16`, `fe80::/10`, `::ffff:169.254.169.254`, `fd00:ec2::254` even if `ALLOW_PRIVATE_IPS=true`. Go admin endpoints reject link-local hosts with `mcp_ssrf_rejected` audit event. | PASS |
| **Tool Approval Flow (`ADV-17A-01`)** | Added `"approval_required"` to `ALLOWED_TRACE_KINDS`. ReAct pause returns `status="awaiting_approval"` with `pending_approval` metadata without invoking remote tool. Single-use token bound to caller, server, tool, args hash, expiration. | PASS |
| **Stdio Transport Hard-Gating** | `mcp_client_service.py` and `mcp_admin_native.go` reject `transport="stdio"` unless `MCP_ALLOW_STDIO=true`. | PASS |
| **Route Inventory Expansion (`ADV-17A-02`)** | Mounted `/api/internal/mcp/discover` & `/api/internal/mcp/invoke` without `admin.*` imports. Inventory updated to 10/10. | PASS |
| **Unscoped Client Architecture** | `mcpService.ts` uses dedicated unscoped Axios instance with Bearer auth only; never imports `api.ts` or injects `X-KB-ID`. | PASS |

---

## 7. QA Evidence Manifest (`QA_MANIFEST.json`)

Location: `docs/system-redesign/prep08/gi120-stage17-qa-evidence/QA_MANIFEST.json`
SHA-256: `307e7e5bfe3c5be2e4a27e886443e886f26d75950c6007cf9b32329fedb99fe4`

```json
{
  "stage": "Stage 17",
  "role": "independent_qa",
  "work_orders": [
    "GI-WO-120.02"
  ],
  "created_at_utc": "2026-11-24T01:59:50Z",
  "baseline_anchor": "4516c9f6d43fbcca700b7fcfb89d9d8549b68893",
  "files": {
    "qa_frontend_build.log": {
      "size_bytes": 3620,
      "sha256": "c2bdeecb358a616cb04505c1a36cd11b0e4390fa4e3150fea4b70e81a249ae52"
    },
    "qa_frontend_node_tests.log": {
      "size_bytes": 9212,
      "sha256": "ad270ef173ec0411b850906283bb139e03ebb4d78cd2fcd3ecaf263d5ff8486b"
    },
    "qa_frontend_tsc.log": {
      "size_bytes": 0,
      "sha256": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
    },
    "qa_frozen_files_drift.log": {
      "size_bytes": 959,
      "sha256": "50657e253f3658a9f7b0d7fd8eb61980f6c03a4579d1c923a9910097fcd2bec4"
    },
    "qa_go_offline_race.log": {
      "size_bytes": 653,
      "sha256": "b0fa2862068b8f5b9313f00803a84c33c21290cee6be4f71f5cbc1590073e55b"
    },
    "qa_post_cleanup_absence.log": {
      "size_bytes": 302,
      "sha256": "e73142e3e6d41890c73264d9032ddde281778588514b2b8883ce2f24a661549a"
    },
    "qa_python_boundary_guards.log": {
      "size_bytes": 74471,
      "sha256": "0eddc535ee77526819ef51def960ebe1324e369739ba988564a4ce6226c41097"
    },
    "qa_python_internal_route_inventory.log": {
      "size_bytes": 40,
      "sha256": "c10c7f9921611cbcfe431f0115f7d532946bc22ddb3bb1a41d6b706b2c827006"
    },
    "qa_python_migration_rollback.log": {
      "size_bytes": 4112,
      "sha256": "6bbabc6a75acf4b9fbe2cf8371d894150bf371bf9db60c6937938cbf81dce5dc"
    },
    "qa_python_stage16_unit.log": {
      "size_bytes": 3208,
      "sha256": "d00cf9fe81104dca458c4b00c18d343ec571bd4d9501b3f5400e758b69970bdc"
    },
    "qa_python_stage17_unit.log": {
      "size_bytes": 99,
      "sha256": "2d1842079762b92c067769d3fdd510c4081336d6d0973c428deb9f5d2464d599"
    },
    "qa_worktree_diff_stat.log": {
      "size_bytes": 502,
      "sha256": "80626f15c3c3c593ae8834df524afb815b5d6ac7a23bd826962cff383381b7e3"
    },
    "qa_worktree_git_status.log": {
      "size_bytes": 958,
      "sha256": "dc0ae91384a8740371f38b43fc65c055d99b3e45288e5be31013676cca089853"
    }
  }
}
```

---

## 8. Final QA Signoff

All criteria, boundaries, and invariant requirements established in `GI_WO_120_02_STAGE17_CONTRACT_20261124.md` have been independently validated.

- **Final Verdict**: `PASS_STAGE17_MCP_GOVERNANCE`
- **Sign-off Timestamp**: 2026-11-24 (UTC 2026-11-24T02:00:00Z)
