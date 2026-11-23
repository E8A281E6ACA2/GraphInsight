# GraphInsight B09–B11 Master Roadmap & 13-Work-Order Independent Non-Author Review

- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only against code, `.env*`, frozen files, and `$WT3`–`$WT12`)
- **Review Date (UTC)**: `2026-11-23`
- **Repository Anchor (`HEAD`)**: `ff5f5efd997ecab25bc1189c4f426d5ccb869eb9` (`ff5f5ef`)
- **Inputs Audited**:
  1. `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md` — `51192` bytes, `488` lines, SHA-256 `f36946b178b81678b0ca83b854cf0d39145fdb119de97a72819d0393dadc367f`
  2. `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json` — `46232` bytes, `686` lines, SHA-256 `461654dcb991d166d1ed56a3028a640e8765a11eabe89c5e26bdbc89a8dfb67a`
- **Verdict**: `ACCEPT_ROADMAP_FOR_USER_APPROVAL`

---

## 1. Executive Summary

`B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md` (`f36946b1...`) and `B09_B11_WORK_ORDERS_20261124.json` (`461654dc...`) define a coherent, graph-native, security-preserving 3-batch / 10-stage (`Stage 13`–`Stage 22`) / 13-work-order plan (`GI-WO-110.01`..`110.05`, `GI-WO-120.01`..`120.04`, `GI-WO-130.01`..`130.04`) grounded directly on `HEAD ff5f5efd997ecab25bc1189c4f426d5ccb869eb9`.

Every audited architecture anchor (`9/9` Stage 2–4 frozen files, `22` SQLAlchemy ORM tables in `backend/admin/models.py`, `19` core RBAC permissions, `7` Python internal capability routes, `30` unified boundary guard cases, `16` migration rollback smoke cases, and existing frontend `package.json` dependencies) was verified verbatim on `HEAD ff5f5ef`, and Markdown-vs-JSON consistency is `100%` exact (`0` string mismatches across all `13` work orders and `0` edge diffs across all `24` dependency edges).

No architectural or frozen-contract blocker prevents user approval of the Master Roadmap. However, **seven concrete `HEAD ff5f5ef` codebase invariants** (detailed in §4) MUST be explicitly addressed as mandatory **Stage 13–22 Pre-Code Contract Conditions** before any implementation stage opens.

---

## 2. Verification Matrix Across the Four Review Criteria

| Criterion | Method & Observed Evidence (`HEAD ff5f5ef`) | Result |
|---|---|---|
| **1. Coverage & WeKnora 0.9.0 + `B09–B11` Parity** | Cross-checked all `13` WOs against WeKnora 0.9.0 feature domains and `docs/system-redesign/BEHAVIORS.json` (`B09`, `B10`, `B11`). Absorbs `B09` (`F-CLIENT-063` storage provider allowlist -> `GI-WO-110.04`, `GI-WO-120.03`), `B10` (`F-CLIENT-064` `NormalizeOrigin` + strict HTTP CSP -> `GI-WO-130.01`), and `B11` (`F-CLIENT-074` `AppendWithExactOverlap` -> `GI-WO-120.03`), plus full B01–B08 admin/audit/ops UI exposure (`GI-WO-110.04`, `GI-WO-110.05`) and graph-native Neo4j + Milvus `graphinsight_chunks_v3` + PG16 retention. | **PASS** |
| **2. DAG, Dependencies & MD-vs-JSON Consistency** | Pure stdlib `python3 -I` verification: `13` WOs (`Batch 1`: `5`, `Batch 2`: `4`, `Batch 3`: `4`), `10` stages (`Stage 13`–`Stage 22`), `24` Mermaid `-->` edges vs `24` JSON `dependencies` edges (`sym_diff = set()`), `backward_stage_deps = []`, acyclic topological order, and `MD_VS_JSON_EXACT_MISMATCHES = []` (`0` mismatches across `id`, `title`, `objective`, `deferred_vs_in_scope`, and all 6 target/invariant/acceptance lists). One intra-stage dependency exists in `Stage 13` (`GI-WO-110.01 -> GI-WO-110.03`; see Advisory `ADV-P2-03`). | **PASS** |
| **3. B01–B08 Security & Boundary Compatibility** | Verified against `go-backend/internal/httpserver/` (`handlers.go`, `authz_middleware.go`, `qa_scope.go`, `generations_native.go`, `admin_identity_contract_test.go`), `go-backend/internal/adminstore/` (`rbac_seed.go`, `rbac_seed_parity_test.go`, `users.go`, `audit_redact.go`), `backend/tests/` (`run_unified_boundary_guards.py` `30` cases, `check_python_internal_route_inventory_unit.py` `7` routes, `check_rbac_catalog_parity.py`, `check_runtime_config_boundary_unit.py`, `check_migration_cleanup_guards.py`, `check_unified_route_mounts_unit.py`, `run_migration_rollback_smoke.py` `16` cases), `backend/admin/models.py` (`22` tables), `backend/core/redaction.py`, and `frontend/tests/identity-client-offline.test.cjs`. Zero frozen-file edits planned; zero legacy root-directory path contamination (`has_root_path = False`). | **PASS WITH CONDITIONS** (§4) |
| **4. Actionability for Stage Pre-Code Contracts** | Every WO declares concrete Go/Python/Frontend targets, reversible dual-dialect (`PG16` + `SQLite`) migration scripts, explicit `OpsWriteFreezeGuard`/`same_tx` audit/`ReadSnapshot` invariants, acceptance criteria, and `IN_SCOPE` / `DEFERRED` boundaries. | **PASS** |

---

## 3. Direct Codebase Anchor Verification (`HEAD ff5f5ef`)

- **Immutable Stage 2–4 Frozen Anchors (`9/9`)**: All `9` listed frozen files (`config_offline_reader.go`, `config_authz_facts.go`, `retrieval_mode_cas.go`, `retrieval_mode_input.go`, `client_test.go`, `identity-client-offline.test.cjs`, `admin_identity_contract_test.go`, `configs.go`, `rbac_seed.go`) exist at the exact cited paths on `HEAD ff5f5ef`, and no WO instructs editing them.
- **Python Internal Capability Inventory**: `backend/tests/check_python_internal_route_inventory_unit.py` (`EXPECTED_INTERNAL_PATHS`) locks exact `7` routes (`/api/internal/docqa`, `/api/internal/docqa/deep-research`, `/api/internal/docqa/health`, `/api/internal/docqa/retrieval-diagnostics`, `/api/internal/nl2cypher`, `/api/internal/vector/delete-doc`, `/api/internal/jobs/wake`). Roadmap §2 #1 and `GI-WO-110.03`/`110.04`/`120.01`/`120.02` explicitly require Pattern A (`verify_delegation_live` + synchronized `EXPECTED_INTERNAL_PATHS` update) or Pattern B (`admin_jobs` + `/api/internal/jobs/wake`).
- **Frontend Asset & Runtime Gaps Confirmed**: `frontend/index.html` (`<title>frontend</title>`, `/vite.svg`), `frontend/src/index.css:1`, and `frontend/src/styles/adminTheme.css:1` (`@import url('https://fonts.googleapis.com/...')`) match Section 1.1 verbatim. `frontend/package.json` (`react: ^19.2.0`, `@mui/material: ^7.3.5`, `cytoscape: ^3.33.1`, `3d-force-graph: ^1.79.0`, `vite: ^7.2.2`) is accurately cited.
- **Guard Counts Confirmed**: `GuardCase` count in `backend/tests/run_unified_boundary_guards.py` = `30`; `SmokeCase` count in `backend/tests/run_migration_rollback_smoke.py` = `16`.

---

## 4. Mandatory Stage 13–22 Pre-Code Contract Conditions (Non-Blocking Advisories)

These findings do **not** block user approval of the Master Roadmap, because each is resolved inside the corresponding Stage Pre-Code Contract (`Step 13A`..`Step 22A`) without altering the roadmap's architecture or scope. Each item below MUST be satisfied in its stage contract before code edits begin:

1. **`ADV-P2-01` (Stage 16+ RBAC Extension Dual-Leg Parity Lock — `GI-WO-120.01+`)**:
   - **Observed on `HEAD ff5f5ef`**: `go-backend/internal/adminstore/rbac_seed.go` (`9/9` frozen) defines `permissionSeeds`, `rolePermissionSeeds`, and `ensureRbacSeedDataTx`. Currently BOTH parity legs — Python's `backend/tests/check_rbac_catalog_parity.py` (`GO_SEED = rbac_seed.go`, scanning `guard.wrap(...)` in `handlers.go`) AND Go's `go-backend/internal/adminstore/rbac_seed_parity_test.go` (`len(permissionSeeds) == len(pyPermissions)` against `backend/admin/services/authz_service.py`) — require exact 1:1 parity against `rbac_seed.go`.
   - **Requirement**: Roadmap §2 #2 names `rbac_extensions.go` and `check_rbac_catalog_parity.py`, but omits `rbac_seed_parity_test.go`, `authz_service.py`, and explicit WO ownership. Until a dedicated additive RBAC extension WO/sub-task updates **all four non-frozen parity files** (`rbac_extensions.go`, `authz_service.py`, `check_rbac_catalog_parity.py`, and `rbac_seed_parity_test.go`) plus `ensureRbacSeedData` / migration bootstrap while leaving `rbac_seed.go` untouched, Batch 2–3 handlers using `guard.wrap(...)` MUST use existing `19` core permissions (as `GI-WO-120.01` already specifies with `qa:ask` / `config:write`).

2. **`ADV-P2-02` (Stage 13 `preferred_home_path=/chat` Allowlist & `Stage 13` vs `Stage 14` Landing Safety — `GI-WO-110.01`)**:
   - **Observed on `HEAD ff5f5ef`**:
     - `go-backend/internal/httpserver/handlers.go:2111-2114` (`PUT /api/v1/admin/profile`), `frontend/src/pages/Admin/ProfilePage.tsx:77`, `frontend/src/types/admin.ts:75,858`, and `frontend/src/utils/adminAuth.ts` (`AdminHomePath`) strictly allow ONLY `"/admin/dashboard"` and `"/workspace"` (rejecting `"/chat"`). Meanwhile `GI-WO-110.01` listed `admin_auth_native.go`, `users.go`, `App.tsx`, and `utils/adminAuth.ts`, omitting `handlers.go`, `ProfilePage.tsx`, `types/admin.ts`, and `admin_control_plane_routes_test.go`.
     - Frozen `go-backend/internal/httpserver/admin_identity_contract_test.go` uses `fakeAdminUserStore` (`identityUserGolden`), and frozen `frontend/tests/identity-client-offline.test.cjs` stubs `../src/utils/adminAuth` (`getAdminSessionEpoch`, `getAdminToken`, `setAdminToken`, `syncPreferredAdminHome`, `clearAdminSession`).
     - Additionally, `ChatWorkbenchPage.tsx` (`/chat`) is deferred to **Stage 14 (`GI-WO-110.02`)**, after `GI-WO-110.01` (`Stage 13`).
   - **Requirement**: In Stage 13 Pre-Code Contract (`GI-WO-110.01`): (a) extend the allowlist in `handlers.go`, `ProfilePage.tsx`, `types/admin.ts`, and `utils/adminAuth.ts` while preserving all 5 `adminAuth` exports and leaving `admin_identity_contract_test.go`, `identity-client-offline.test.cjs`, and `migrate_add_preferred_home_path.py` untouched; (b) either mount a functional `/chat` shell placeholder/redirect in Stage 13 or flip default `preferred_home_path` to `/chat` in Stage 14 (`GI-WO-110.02`) so Stage 13 logins never land on a dead route.

3. **`ADV-P2-03` (Stage 13 Intra-Stage Ordering — `GI-WO-110.01` -> `GI-WO-110.03`)**:
   - **Observed**: `recommended_stage_sequence` pairs `GI-WO-110.01` and `GI-WO-110.03` in `Stage 13`, while `GI-WO-110.03` has `"dependencies": ["GI-WO-110.01"]`.
   - **Requirement**: Stage 13 must serialize `GI-WO-110.01` before `GI-WO-110.03` (at minimum for shared navigation shell / `App.tsx` integration), not run them out of dependency order.

4. **`ADV-P2-04` (Stage 15 `OpsWriteFreezeGuard` Exemption Hygiene — `GI-WO-110.05`)**:
   - **Observed on `HEAD ff5f5ef`**: `go-backend/internal/httpserver/handlers.go:51-92` (`isOpsWriteFreezeExemptPOSTPath` + `isOpsWriteFreezeExemptRequest`) blocks all non-exempt POST requests when `write_freeze=true`.
   - **Requirement**: Stage 15 Pre-Code Contract (`GI-WO-110.05`) must explicitly add canonical `/api/v1/admin/ops/write-freeze` (and `/api/v1/admin/ops/reconcile` if recovery requires it under freeze) to `isOpsWriteFreezeExemptPOSTPath`, strictly guarded by `super_admin` global-only RBAC and canonical path checks (`RawPath == ""`, no `..`, `path.Clean` exact equality), plus choose Pattern B (`admin_jobs`) or Pattern A (`/api/internal/ops/reconcile` + `EXPECTED_INTERNAL_PATHS`) unambiguously.

5. **`ADV-P2-05` (Stage 16 & 21 Python Runtime Boundary & SQLite Index/Migration Parity — `GI-WO-110.03`, `120.03`, `130.03`)**:
   - **Observed on `HEAD ff5f5ef`**: `backend/tests/check_runtime_config_boundary_unit.py` requires capability layers to read config via `services/runtime_config.py` (preserving existing getters and empty-value fallback tests) rather than importing `admin.services.config_service` / `admin.database.SessionLocal`; `backend/admin/models.py:185-189` warns that ORM `index=True` diverging from migration partial indexes breaks SQLite `ALTER TABLE ... DROP COLUMN` rollback; `AdminJob.job_type` (`models.py:173`) is `String(50)` without SQL `CHECK`.
   - **Requirement**: Stage 13 (`110.03`), Stage 16 (`120.03`), and Stage 21 (`130.03`) contracts must preserve `runtime_config.py`'s tested getters, register every `migrate_*.py` rollback unit test in `run_migration_rollback_smoke.py`, avoid conflicting ORM `index=True` vs partial indexes on `chunk_revisions` / new tables, and validate `AdminJob.job_type` allowlists in `adminstore/jobs.go` + `job_runtime.py`.

6. **`ADV-P2-06` (Stage 19 API Key Caller Attribution in `generations_native.go` & `qa_scope.go` — `GI-WO-130.01`)**:
   - **Observed on `HEAD ff5f5ef`**: `generations_native.go:256-281` (`resolveLiveCaller`) authenticates callers via `resolveJobOperatorAttribution` + `genStore.VerifyPrincipalLiveAuth`, and `qa_scope.go:315-353` (`authorizeQAEffectiveKBIDs`) intersects requested KBs with `AuthorizedKBIDsWithAuthVersion`.
   - **Requirement**: Stage 19 Pre-Code Contract (`GI-WO-130.01`) must define exact API-key principal attribution (`actor_id`, `auth_version`, key `revoked_at`, key-scoped `kb_ids` intersected with owner KB grants) across `authz_middleware.go`, `resolveLiveCaller`, `qa_scope.go`, `OpsWriteFreezeGuard`, and `audit_event_ledger` so revoked keys or revoked owner `auth_version`s fail closed immediately (`401`/`403`) without weakening user JWT enforcement.

7. **`ADV-P2-07` (Stage 20 `im_adapters/*` Internal Route Clarity & `B09–B11` Local Contract Signoff — `GI-WO-110.04`, `120.03`, `130.01`, `130.02`)**:
   - **Observed on `HEAD ff5f5ef`**: `BEHAVIORS.json` marks `B09`, `B10`, `B11` as `DEFERRED` pending local behavior contract signoff; `GI-WO-130.02` places `backend/services/im_adapters/*` `"behind Go internal delegation"`.
   - **Requirement**: Before implementing `110.04`/`120.03`/`130.01`, sign off the local `B09–B11` behavioral assertions inside those stages' pre-code contracts; in Stage 20 (`130.02`), specify explicitly whether `im_adapters` uses a new Pattern A `/api/internal/im/...` route (`verify_delegation_live` + `EXPECTED_INTERNAL_PATHS` update) or runs inside Go / `/api/internal/agent/execute`.

---

## 5. Verdict & Signoff

- **Review Verdict**: **`ACCEPT_ROADMAP_FOR_USER_APPROVAL`**
- **Actionability**: Ready for user review and signoff (`Step P3`). Implementation of `Stage 13`–`Stage 22` must proceed stage-by-stage with each Stage Pre-Code Contract explicitly closing the applicable `ADV-P2-*` conditions above.
