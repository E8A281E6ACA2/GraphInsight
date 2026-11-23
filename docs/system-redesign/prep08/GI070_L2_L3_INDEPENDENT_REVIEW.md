# GI-WO-070.01 Stage 2 Go L2 HTTP+PG Wiring & Frontend L3 Integration Independent Non-Author Review (Repair Loop 1)

- **Date (UTC)**: 2026-11-22
- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only independent non-author reviewer)
- **Reviewer Identity**: `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Author / Operator Identity**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Independent QA Identity**: `gi_independent_qa` (`antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Detached Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (`HEAD` detached at `5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Bound Contracts**:
  - `GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md` (`20701` bytes, SHA-256 `b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b`)
  - `GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md` (§1–§9.4, `34118` bytes, SHA-256 `847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79`)
  - Coordinator **Ruling 1**, **Ruling 2**, and **R1 Option 1** (as recorded in `GI070_L2_L3_IMPLEMENTATION_DELIVERY.md`)

## Verdict

`ACCEPT_BOUNDED_STAGE2_L2_L3_FOR_NEXT_STAGE`

This bounded acceptance applies **ONLY** to Stage 2 Go L2 HTTP+PG wiring and Frontend L3 integration inside detached worktree `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` against offline unit/race harnesses, TypeScript/Vite build, and disposable loopback PostgreSQL verification after **Repair Loop 1**. It does **NOT** verify or close live browser Playwright E2E/cross-tab runtime, Neo4j, Milvus, live Python backend runtime, §7.3 external C-AUTH/C-API/C-DATA/C-OPS production proofs, gate-open deployment, or main-branch merge.

---

## 1. Prior Review History & Repair Loop 1 Closure

- **Initial Stage 2 Review (Preserved History)**:
  - Verdict: `CHANGES_REQUIRED` (prior `GI070_L2_L3_INDEPENDENT_REVIEW.md`, `25755` bytes, SHA-256 `d45cdfeea016b46ec9f910af5f722a16a44334603cf211455a25bb8f2b63b202`).
  - Raised **1 blocking defect (`BLOCKER-R2-01`)**: `matchesRetrievalModeSubpath` (`go-backend/internal/httpserver/retrieval_mode_http.go`) omitted `path.Clean` before segment splitting, causing dot-segment and leading double-slash paths (`foo/../retrieval/mode`, `./retrieval/mode`, `/admin/foo/../config/retrieval/mode`, `//api/v1/admin/config/retrieval/mode`, `foo/%2e%2e/retrieval/mode`) to bypass `RetrievalModeTraceGuard` and echo inbound `X-Trace-Id` via `Trace` on `http.ServeMux` `301` redirects (`V2 §9.2 R2`).
  - Also recorded **1 non-blocking hygiene note**: aligning `configs.go::retrievalModeExclusionPredicate` SQL matching (`NOT (c.category = 'retrieval' AND c.key = 'mode')`) with `isRetrievalModeTarget` (`LOWER(BTRIM(...))`).
- **Repair Loop 1 Closure (`VERIFIED_CLOSED`)**:
  1. **`BLOCKER-R2-01` (`retrieval_mode_http.go` `3129308d510ab02770d20f32ff6680fe5e9a88d81999cf7d9e463663a15ee4c3`) — CLOSED**:
     - `matchesRetrievalModeSubpath` (`go-backend/internal/httpserver/retrieval_mode_http.go:99-126`) now applies `path.Clean` to both `raw` and `url.PathUnescape(raw)` (when `err == nil && unescaped != raw`) prior to `"/api/v1/admin/config/"` prefix matching and 2-segment `isRetrievalModeCategoryKey` matching.
     - Verified via both `retrieval_mode_http_test.go::TestRetrievalModeTraceGuardDotSegmentsAndDoubleSlash` (`b8d7e6d3...`) and QA `qa_edge_probes_test.go` (`f1f3473f...`) across `GET` and `PUT` for all 5 paths:
       - `/api/v1/admin/config/foo/../retrieval/mode`, `/api/v1/admin/config/./retrieval/mode`, `/api/v1/admin/foo/../config/retrieval/mode`, and `//api/v1/admin/config/retrieval/mode`: `http.ServeMux` emits `301` with fresh 32-hex server `X-Trace-Id` (never echoing `"spoofed-dirty"`), `0` authz calls, `0` CAS/DB calls.
       - `/api/v1/admin/config/foo/%2e%2e/retrieval/mode`: Go 1.22 `ServeMux` `EscapedPath()` routes to `buildAdminConfigHandler -> retrievalModeHandler`; unauthenticated returns `401 UNAUTHORIZED` (`0` authz/CAS calls) and authenticated returns `404 NOT_FOUND` (`0` CAS/DB calls), both with fresh 32-hex server `X-Trace-Id` and zero `"spoofed-dirty"` echo.
       - `randRead` failure across all 5 paths (`GET` & `PUT`) fails closed `503 ADMIN_STORE_UNAVAILABLE`, omits `trace_id`, deletes `X-Trace-Id` header, and makes `0` downstream calls.
       - Direct non-mux `buildAdminConfigHandler` calls across all 5 paths (`GET` & `PUT`) return `401 UNAUTHORIZED` (unauthenticated) and `404 NOT_FOUND` (authenticated) with fresh 32-hex server `X-Trace-Id` and `0` CAS/legacy calls.
       - Negative non-target exclusions `/api/v1/admin/config/retrieval/mode/..` (cleans to `/api/v1/admin/config/retrieval`, 1 segment) and `/api/v1/admin/config/retrieval/mode/extra` (3 segments) return `false` from `isRetrievalModeTraceTarget`, preserving non-target `Trace` behavior.
  2. **SQL/Go Symmetry Hygiene (`configs.go` `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216`) — CLOSED**:
     - `retrievalModeExclusionPredicate` (`configs.go:17`) updated to `"NOT (LOWER(BTRIM(c.category)) = 'retrieval' AND LOWER(BTRIM(c.key)) = 'mode')"`, leaving `buildConfigWhere` (`configs.go:511-530`) and `client_test.go` (`db8a5bca...`) 100% unmodified per R1 Option 1.
     - Verified by `config_global_authz_test.go::TestBuildListConfigsWhereAlwaysExcludesRetrievalMode` (`21c9a1ab...`), `retrieval_mode_l2_pg_test.go` (`77d5ba9a...`, `' Retrieval '/' Mode '` `NON_CANONICAL_PROBE`), and QA `qa_edge_probes_test.go` (`' Retrieval '/' Mode '`, `'RETRIEVAL'/' mode'` in disposable real PG), all omitted from `total` and `items`.
- **Minor Non-Blocking Documentation Note**:
  - `GI070_L2_L3_IMPLEMENTATION_DELIVERY.md:21` refers to `GI_RETRIEVAL_MODE_READ_GATE_OPEN` / `GI_RETRIEVAL_MODE_WRITE_GATE_OPEN`, whereas `go-backend/internal/config/config.go:114-115` reads **`RETRIEVAL_MODE_READ_GATE_OPEN`** and **`RETRIEVAL_MODE_WRITE_GATE_OPEN`** (defaulting `false`). Downstream §7.3 / Stage 3 deployment must use the exact code env var names (`RETRIEVAL_MODE_READ_GATE_OPEN` and `RETRIEVAL_MODE_WRITE_GATE_OPEN`).

---

## 2. Worktree Integrity, Updated Files & Baseline Verification

### 2.1 Clean Isolation of Main Repo, Frontend & Prior Worktrees
- Main repository `/home/yuanhuan/projects/GraphInsight`: `git -C "$REPO" status --short -- go-backend backend frontend` is empty (`0` modifications/untracked files in code directories).
- All 6 prior `.claude/worktrees/agent-*` worktrees remain untouched relative to their Stage 0/1/040 overlays.
- `$WT` contains exactly `36` changed/added files (`porcelain_count=36`). All 5 Frontend L3 files (`ConfigPage.tsx`, `adminService.ts`, `retrievalMode.ts`, `types/admin.ts`, `retrieval-mode-cas-offline.test.cjs`), all other unchanged Go files, and all 6 frozen Stage 0/1/040 baseline files remained 100% unmodified across Repair Loop 1.

### 2.2 Recomputed Reports, Manifests & Updated Go / Baseline Hashes

| Artifact / File | Bytes | SHA-256 (Recomputed) | Status |
|---|---:|---|---|
| `GI070_L2_L3_IMPLEMENTATION_DELIVERY.md` | `16858` | `36eb09cff2b6f0e6971b5051e852598adba6bcfa8b79c32ec0a8ce0865a163fe` | Repair Loop 1 delivery verified |
| `gi070-l2-l3-author-evidence-20261122/MANIFEST.json` | `12318` | `59afc48d5cbf714657484fd20737c8cbe04c6b94eaf3c8b3331e82d6e793c359` | **`49/49`** entries exact bytes & SHA-256 |
| `GI070_L2_L3_INDEPENDENT_QA.md` | `11751` | `28677e3860d02a7321690c739873d47dc7e04b603b5459d1dd021463cd9b7895` | Repair Loop 1 QA report verified |
| `gi070-l2-l3-independent-qa/QA_MANIFEST.json` | `3904` | `0fdf803fa493c46aa11060398b850faeddad7ca2b3e6795d90c0ca05d160076a` | **`23/23`** entries exact bytes & SHA-256 |
| `$WT/go-backend/internal/httpserver/retrieval_mode_http.go` | `11193` | `3129308d510ab02770d20f32ff6680fe5e9a88d81999cf7d9e463663a15ee4c3` | Updated (`BLOCKER-R2-01` fixed) |
| `$WT/go-backend/internal/httpserver/retrieval_mode_http_test.go` | `40023` | `b8d7e6d34986d5d621e16705772a8461b01c0f5fd3bb304d3a7996bd4026be27` | Updated (dot/double-slash tests) |
| `$WT/go-backend/internal/adminstore/configs.go` | `18326` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | Updated (`LOWER(BTRIM(...))`) |
| `$WT/go-backend/internal/adminstore/config_global_authz_test.go` | `9887` | `21c9a1ab7aaf857497972da2a20851aa5e79febb122f073423111933ba9fbc66` | Updated (R1 SQL assertion) |
| `$WT/go-backend/internal/httpserver/retrieval_mode_l2_pg_test.go` | `20127` | `77d5ba9a07e89df90b53347874a616ba49c515a7e5feebe164d3acd0070a6d1d` | Updated (`NON_CANONICAL_PROBE`) |
| `$WT/go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | Unmodified (`== agent-aa7e288a86fb528c1`) |
| `$WT/go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | Unmodified (`== agent-aa7e288a86fb528c1`, `agent-ada8c104352e8ccbf`) |
| `$WT/go-backend/internal/adminstore/retrieval_mode_cas.go` | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | Unmodified (`== agent-a901819fbf4349c6a`) |
| `$WT/go-backend/internal/httpserver/retrieval_mode_input.go` | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | Unmodified (`== agent-a901819fbf4349c6a`) |
| `$WT/go-backend/internal/adminstore/client_test.go` | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | Unmodified (`== HEAD` / all prior worktrees) |
| `$WT/frontend/tests/identity-client-offline.test.cjs` | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | Unmodified (`== agent-a1a3dcdbf57c142e3`) |
| `$WT/frontend/src/pages/Admin/ConfigPage.tsx` | `115660` | `964b49f92e5724dc1569b78083f3ac3f47fa5c836c73faeeacec55a96205e6ba` | Unmodified vs initial Stage 2 |
| `$WT/frontend/src/services/adminService.ts` | `46735` | `a93470aaa1ffc01469a77d2bf79ca885db07c45eecf393118342933bac6a3482` | Unmodified vs initial Stage 2 (on 040 `be7dfaab...`) |
| `$WT/frontend/src/services/retrievalMode.ts` | `10492` | `7a47900038b1cc29b01f1db0e0a37ccfb9a551dc19021fd5c912d4523430ebed` | Unmodified vs initial Stage 2 |
| `$WT/frontend/src/types/admin.ts` | `19322` | `b79dbf63c2507902acf74bce5d5e724b10ef5c0afba988558af8551b5f7cccbb` | Unmodified vs initial Stage 2 |
| `$WT/frontend/tests/retrieval-mode-cas-offline.test.cjs` | `18619` | `12e2877c30a8c2d1dbeaf7aa7a9759bc542449cff453b8a40a85df821911f9d8` | Unmodified vs initial Stage 2 |

All remaining `$WT` Go/Frontend files (`config.go`, `config_test.go`, `config_global_authz.go`, `admin_config_native.go`, `handlers.go`, `middleware.go`, `server.go`, and 040 overlay files) retain their exact initial Stage 2 SHA-256 digests.

---

## 3. Full Contract Compliance Summary (V1 + V2 §1–§9.4, Rulings 1 & 2, R1 Option 1)

1. **R1 & R1 Option 1 (`configs.go`, `admin_config_native.go`, `adminService.ts`) — PASS**:
   - `buildListConfigsWhere` injects `NOT (LOWER(BTRIM(c.category)) = 'retrieval' AND LOWER(BTRIM(c.key)) = 'mode')` into both `SELECT COUNT(*)` and `SELECT ... LIMIT ... OFFSET ...` prior to pagination; `buildConfigWhere` and `TestBuildConfigWhere` stay unchanged.
   - `ListConfigCategory` delegates to `ListConfigs`; `GetConfigValueMap("retrieval")` filters `AND key <> 'mode'`; `GetConfigItem`, `CreateConfig`, `UpdateConfig`, `DeleteConfig`, `BatchUpdateConfigs`, `createConfigInTransaction`, and `upsertConfigInTransaction` reject `isRetrievalModeTarget` with `ErrRetrievalModeCASRequired` before `BeginTx`/insert.
   - `admin_config_native.go` intercepts `POST /api/v1/admin/config`, `POST /api/v1/admin/config/batch`, `PUT`, and `DELETE` with `409 CONFIG_CAS_REQUIRED` via `isRetrievalModeCategoryKey`; `adminService.ts::configApi.getAll()` consumes `/api/v1/admin/config/retrieval` (no `/retrieval/all`).
2. **Global Authz Bridge & Ruling 1 (`config_global_authz.go`, `config_global_authz_test.go`) — PASS**:
   - `EvaluateGlobalConfigAuthz` runs S0 (`beginConfigOfflineIdentity`) in `REPEATABLE READ READ ONLY` -> `scopeValid()` (`s.abort()` on invalid scope) -> `verifyPGAuthzCatalogInTx` in the same transaction before `s.readRelations()`, checking `NOT pg_is_in_recovery()`, `transaction_isolation = 'repeatable read'`, `transaction_read_only = 'on'`, `UTF8`, all 5 RBAC tables (`public` exact resolution, `relkind='r'`, `relrowsecurity=false`), 10 `attnotnull` columns, and column types.
   - Stage proof booleans bind only on a copied `facts` struct for `configStageComplete` stages after `verifyPGAuthzCatalogInTx == true` and `obs.commitAckObserved == true` (`configStageEmptySkip` untouched). Explicitly bounded to §7.2 L2 verification only.
3. **R2 Trace Guard, Ruling 2, V2 §5.2 S0 & H05 (`config.go`, `retrieval_mode_http.go`, `middleware.go`, `server.go`, `handlers.go`) — PASS**:
   - `RetrievalModeReadGateOpen` (`RETRIEVAL_MODE_READ_GATE_OPEN`) and `RetrievalModeWriteGateOpen` (`RETRIEVAL_MODE_WRITE_GATE_OPEN`) default to `false` in `config.Load()`.
   - `RetrievalModeTraceGuard` runs outermost (`server.go`), intercepts canonical, case/slash/percent-encoded aliases, and dot-segment/leading-double-slash paths (`matchesRetrievalModeSubpath` + `path.Clean`), strips `X-Trace-Id` + `x-auth-*` + `x-scope-tenant-id` (keeping scope headers/queries for post-S0 `400 INVALID_SCOPE`), fails closed `503 ADMIN_STORE_UNAVAILABLE` with omitted `trace_id` & `0` downstream calls on `randRead` failure/short-read, and feeds private context 32-hex trace identically to `Trace`, `writeRetrievalModeJSON`, and CAS audit (`admin_logs`).
   - Exact V2 §5.2 S0 wire table (`503 AUTHZ_POLICY_UNAVAILABLE` without `WWW-Authenticate`; `401 UNAUTHORIZED`/`INVALID_TOKEN`/`TOKEN_EXPIRED` with `WWW-Authenticate: Bearer`; duplicate/comma-merged `Authorization` -> `401 INVALID_TOKEN`; `400 INVALID_SCOPE` post-S0; `403 PERMISSION_DENIED`), `404 NOT_FOUND` on non-canonical aliases after authz, `405` on canonical `POST`, `409 CONFIG_CAS_REQUIRED` on canonical `DELETE`, and `Cache-Control: no-store`.
4. **Frontend L3 & R3 (`types/admin.ts`, `retrievalMode.ts`, `adminService.ts`, `ConfigPage.tsx`) — PASS**:
   - `adminService.ts` enforces `requestEpochs` + `requestTokens` in the 401 interceptor preserving `11/11` 040 expectations unmodified; `configApi.update` rejects `(retrieval, mode)` client-side (`409 CONFIG_CAS_REQUIRED`, zero HTTP I/O).
   - `retrievalMode.ts` enforces strict §3 response validation, `unknown_commit` rules, single in-flight lock, fresh GET before write/post-200 save, explicit conflict/unknown confirmation, `discardDraft` warning preservation, and `mountGen`/`sessionEpoch`/`tokenSnapshot`/`readSeq` guards (`A->B->A` same-token and unmount safety).
   - `ConfigPage.tsx` fully isolates `retrieval/mode` from `FormValues`, `RETRIEVAL_FIELD_CONFIGS`, `buildFormValuesFromConfigs`, `handleSaveField`, `handleSaveAll`, `manualSaveDirtyCount`, `handleReset`, and connection-test saves.

---

## 4. Repair Loop 1 Re-Executed Evidence Audit

- **Author Evidence (`gi070-l2-l3-author-evidence-20261122/`, `49/49` verified)**:
  - `go test -v -race -count=1 ./...` (`go-test-race.stdout`, `182849` B, SHA-256 `8d70eb062019b3f9d1e08ac1fe43d125b7901fb3575c87fd8625eda246f2657e`): `324` top-level `--- PASS:` (`1055` total `--- PASS:` incl. subtests), `0` fail, `13` skip (`12` `TestP6*` + `1` `TestRetrievalModeL2RealPG`).
  - Disposable PG `TestRetrievalModeL2RealPG` (`l2-pg-test.stdout`, `307` B, SHA-256 `1d46127df147ee8b4cc0e137832c88b9361833c8998809873d2ab75cd02ca856`, container `gi070-l2-pg-36aeac9287e4`): `PASS` (`0.22s`, `1` top + `1` subtest), `l2-pg-preflight.json` (`c7e6f85e...`) & `l2-pg-post-cleanup.json` (`fa6a36b7...`) absent.
  - Frontend `11/11` (`frontend-040-offline.stdout`, `dcfa72e0...`), `5/5` (`frontend-retrieval-mode-offline.stdout`, `6b46332e...`), `npm run build` exit `0` (`frontend-build.stdout`, `29e9882b...`).
- **Independent QA Evidence (`gi070-l2-l3-independent-qa/`, `23/23` verified)**:
  - `reexecution-exits.json` (`0fdce165...`): all `6` exit codes `0` (`go_test_race_exit`, `frontend_040_offline_exit`, `frontend_retrieval_mode_offline_exit`, `qa_frontend_probes_exit`, `frontend_build_exit`, `qa_pg_probes_exit`).
  - QA Go `-race` re-run (`go-test-race.stdout`, `182849` B, SHA-256 `ada2359908ac5cc46907761e9465e572212901f77c9032e11faaaedd279bea56`): `324` top-level / `1055` total `--- PASS:`, `0` fail, `13` skip.
  - QA disposable PG probes + re-run (`qa_edge_probes_test.go` `f1f3473f...`, container `gi070-qa-pg-65739f1c6e87`, `qa-pg-summary.json` `eae14c11...`): `17/17` probes `PASS` (`qa-go-probes.stdout`, `11ed07d7...`, `0` `QA_OBSERVATION`s) + `TestRetrievalModeL2RealPG` `2/2` `PASS` (`qa-l2-pg-rerun.stdout`, `65385f3c...`), `qa-pg-preflight.json` (`bb58bca7...`) & `qa-pg-post-cleanup.json` (`4f51dc9c...`) absent, `/tmp/gi070-qa-go-copy` removed.
  - QA Node `11/11` (`154e2194...`), `5/5` (`217bad06...`), QA probes `3/3` (`aa1e6bfa...`), `tsc --noEmit` + `vite build --outDir /tmp/gi070-qa-dist` exit `0` (`3cfeea2f...`).

---

## 5. Explicit Unverified & Non-Closed Boundaries

- **Live Browser DOM / Playwright E2E**: No real browser DOM interaction with `ConfigPage.tsx` or live multi-tab browser `storage` event timing has been executed (**UNVERIFIED**).
- **External / Sibling Runtimes**: Neo4j, Milvus, live Python backend runtime (including verifying legacy Python admin routes are unreachable at deployment boundary per V2 §9.1), and shared dev environments remain **UNVERIFIED**.
- **§7.3 Production Deployment & Gate Closure**: External C-AUTH, C-API, C-DATA, and C-OPS proofs (reverse-proxy/listener path/header stripping & preservation order, production PostgreSQL role exclusivity & DDL constraints, legacy writer draining, rollback artifacts, and flipping `RETRIEVAL_MODE_READ_GATE_OPEN` / `RETRIEVAL_MODE_WRITE_GATE_OPEN` from default `false` to `true`) remain **UNVERIFIED / NOT_CLOSED**.
- **Repository / Merge State**: Work exists only in detached worktree `antigravity-gi070-l2-l3` (`5291ecd81c22c1c639e126c4aee85dd0a83551aa`); main-repo merge, `git commit`, and `git push` are **NOT_EXECUTED / NOT_AUTHORIZED** under this Stage 2 review.
