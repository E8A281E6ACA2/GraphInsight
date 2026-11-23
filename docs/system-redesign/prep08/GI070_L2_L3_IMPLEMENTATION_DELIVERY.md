# GI-WO-070.01 L2 Go HTTP+PG Wiring & L3 Frontend Integration Author Delivery

- **Date (UTC)**: 2026-11-22 (updated for Repair Loop 1)
- **Author / Operator Identity**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Detached Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3`
- **Base Commit SHA**: `5291ecd81c22c1c639e126c4aee85dd0a83551aa` (`HEAD (no branch)`)
- **Evidence Directory**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-l2-l3-author-evidence-20261122`
- **Author Evidence Manifest**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-l2-l3-author-evidence-20261122/MANIFEST.json` (`49` entries, `12318` bytes, SHA-256 `59afc48d5cbf714657484fd20737c8cbe04c6b94eaf3c8b3331e82d6e793c359`)

## 1. Bound Contracts, Rulings & Repair Loop 1 Fixes

- Bound contracts: `GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md` (V1) and `GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md` (V2 §§1–9.4).
- **Step 1 Overlay & Decision**:
  - Copied the 21 bounded overlay files across `agent-adff27b124b345cde`, `agent-a1a3dcdbf57c142e3`, `agent-aa7e288a86fb528c1`, and `agent-a901819fbf4349c6a` into `$WT` (preserving `$WT/frontend/src/services/adminService.ts` 040 base SHA-256 `be7dfaab565b59014301fb96cece3ce14c609962395e1c0f5e47f046b3332d48`), symlinked `frontend/node_modules`, and skipped `qa_traces_test.go` (`gi070FixedMain` dependency outside scope).
- **Ruling 1 (`config_global_authz.go` In-Tx PG Catalog Verification)**:
  - Preserved `config_offline_reader.go` (`04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`) and `config_authz_facts.go` (`298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`) 100% unmodified.
  - Implemented `EvaluateGlobalConfigAuthz` / `verifyPGAuthzCatalogInTx` in `go-backend/internal/adminstore/config_global_authz.go` inside the same `REPEATABLE READ READ ONLY` transaction after S0 unique active user + `scopeValid()` and before `s.readRelations()`, verifying `NOT pg_is_in_recovery()`, isolation/read-only settings, UTF-8 encoding, unqualified `public` resolution + `relkind='r'` + `relrowsecurity=false` across all 5 RBAC tables, 10 `NOT NULL` key columns, and exact column types. Stage proof booleans are populated only on a copied `facts` struct for `configStageComplete` stages after both `verifyPGAuthzCatalogInTx == true` and `obs.commitAckObserved == true`.
  - Note: Implements §7.2 L2 in-tx catalog verification only; does NOT close §7.3 external C-OPS/DBA deployment closure.
- **Ruling 2 (`config.go` Fail-Closed Gates & HTTP Stack)**:
  - `Config.RetrievalModeReadGateOpen` and `Config.RetrievalModeWriteGateOpen` default to `false` (explicit env flags `GI_RETRIEVAL_MODE_READ_GATE_OPEN` / `GI_RETRIEVAL_MODE_WRITE_GATE_OPEN`).
  - `server.go` wraps `mux` with `RetrievalModeTraceGuard(Trace(Recovery(logger, RequestLogging(logger, CORS(cfg.AllowedOrigins, mux)))), nil)`.
  - Wired `buildRetrievalModeNativeHandler` inside `handlers.go::buildAdminConfigHandler` with typed-nil-safe `asRetrievalModeAuthzStore` and `asRetrievalModeCASStore`.
- **R1 Option 1 & Repair Loop 1 Hygiene (`configs.go`)**:
  - Kept `buildConfigWhere` unchanged so `go-backend/internal/adminstore/client_test.go::TestBuildConfigWhere` (`db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed`) stays 100% untouched.
  - Updated `retrievalModeExclusionPredicate` in `go-backend/internal/adminstore/configs.go` to `NOT (LOWER(BTRIM(c.category)) = 'retrieval' AND LOWER(BTRIM(c.key)) = 'mode')`, aligning SQL filtering in `buildListConfigsWhere` (`ListConfigs` `COUNT(*)` + `SELECT` + `ListConfigCategory`) with `isRetrievalModeTarget` (`strings.EqualFold(strings.TrimSpace(...))`), verified via unit assertions (`config_global_authz_test.go`) and real-PG `NON_CANONICAL_PROBE` (`' Retrieval '` / `' Mode '` in `retrieval_mode_l2_pg_test.go`).
- **Repair Loop 1 `BLOCKER-R2-01` Fix (`retrieval_mode_http.go` + `retrieval_mode_http_test.go`)**:
  - Updated `matchesRetrievalModeSubpath(raw string)` in `go-backend/internal/httpserver/retrieval_mode_http.go` (`import "path"`) to apply `path.Clean` to both `raw` and `url.PathUnescape(raw)` (when `err == nil && unescaped != raw`) before prefix matching `"/api/v1/admin/config/"` and 2-segment `isRetrievalModeCategoryKey` matching.
  - Added `TestRetrievalModeTraceGuardDotSegmentsAndDoubleSlash` (`-race`) in `retrieval_mode_http_test.go` covering `GET` & `PUT` across `/api/v1/admin/config/foo/../retrieval/mode`, `/api/v1/admin/config/./retrieval/mode`, `/api/v1/admin/foo/../config/retrieval/mode`, `//api/v1/admin/config/retrieval/mode`, and `/api/v1/admin/config/foo/%2e%2e/retrieval/mode`:
    - The 4 literal dot-segment / leading double-slash paths receive `301 Moved Permanently` from Go 1.22 `http.ServeMux` with `"spoofed-dirty"` stripped and replaced by fresh 32-hex server `X-Trace-Id`, and `0` authz/CAS/DB calls.
    - Because Go 1.22 `http.ServeMux` runs `cleanPath(r.URL.EscapedPath())`, `/api/v1/admin/config/foo/%2e%2e/retrieval/mode` bypasses `301` and dispatches into `buildAdminConfigHandler` -> `retrievalModeHandler`, replacing `"spoofed-dirty"` with fresh 32-hex server `X-Trace-Id` on both `401 UNAUTHORIZED` (unauthenticated, `0` authz/CAS calls) and `404 NOT_FOUND` (authenticated after S0 authz, `0` CAS calls, never falling back to legacy handlers).
    - `randRead` failure across all 5 paths fails closed with `503 ADMIN_STORE_UNAVAILABLE`, no `X-Trace-Id` header or `trace_id` JSON leak, and `0` downstream calls.
    - Direct non-mux `RetrievalModeTraceGuard(buildAdminConfigHandler(...))` across all 5 paths returns `401` unauthenticated (`0` authz/CAS calls) and `404 NOT_FOUND` authenticated (`0` CAS calls).
    - Negative assertions confirm `isRetrievalModeTraceTarget` returns `false` for `/api/v1/admin/config/retrieval/mode/..` and `/api/v1/admin/config/retrieval/mode/extra`.

## 2. Changed & Added Files in `$WT` (`36` Total)

| File (relative to `$WT/`) | Status | Bytes | SHA-256 |
|---|---|---:|---|
| `frontend/src/components/Admin/AdminLayout.tsx` | Overlay (040) | `9191` | `2795e23aa98b9f1dc7e0295ae584ec809fb4998f6b1587b52e46436886e57b8b` |
| `frontend/src/components/Admin/PasswordDialog.tsx` | Overlay (040) | `9211` | `bd99c209f9bff66193d5a860bdf04c28b25913eadfc93e1f529179b85621934b` |
| `frontend/src/pages/Admin/ConfigPage.tsx` | Modified (L3) | `115660` | `964b49f92e5724dc1569b78083f3ac3f47fa5c836c73faeeacec55a96205e6ba` |
| `frontend/src/pages/Admin/LoginPage.tsx` | Overlay (040) | `3707` | `7416d43d36bda3b5dcb330436fc097e3702d7eb04c6a9df3b3cb9b7435caa3d2` |
| `frontend/src/pages/Admin/ProfilePage.tsx` | Overlay (040) | `14349` | `d0c44c2acad8f649a6d09862cd7bb956ce721499b3eea1fd373a9e3ed19ad9fd` |
| `frontend/src/pages/Admin/RbacPage.tsx` | Overlay (040) | `15143` | `290c3e163db82b157691e7e88d368f3934bb3016ae92b12ef85a1e15ea01631d` |
| `frontend/src/services/adminService.ts` | Modified (L3) | `46735` | `a93470aaa1ffc01469a77d2bf79ca885db07c45eecf393118342933bac6a3482` |
| `frontend/src/services/adminSession.ts` | Overlay (040) | `2111` | `ab29a30bb3ed35112a918f209d1b96fdf28706d4ac081d3ac9fece4dd7b22357` |
| `frontend/src/services/retrievalMode.ts` | New (L3) | `10492` | `7a47900038b1cc29b01f1db0e0a37ccfb9a551dc19021fd5c912d4523430ebed` |
| `frontend/src/types/admin.ts` | Modified (L3) | `19322` | `b79dbf63c2507902acf74bce5d5e724b10ef5c0afba988558af8551b5f7cccbb` |
| `frontend/src/utils/adminAuth.ts` | Overlay (040) | `3150` | `a4d2d0791608f0d9ba93b3681bb317c3410779710877fac798645c5b0c2426c1` |
| `frontend/tests/identity-client-offline.test.cjs` | Overlay (040) | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` |
| `frontend/tests/retrieval-mode-cas-offline.test.cjs` | New (L3) | `18619` | `12e2877c30a8c2d1dbeaf7aa7a9759bc542449cff453b8a40a85df821911f9d8` |
| `go-backend/internal/adminstore/config_authz_facts.go` | Overlay (L0) | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` |
| `go-backend/internal/adminstore/config_authz_facts_test.go` | Overlay (L0) | `20651` | `f8388968bbcb5c1bf35e42fbde1104f80206cd3f2c3015e6f9742e6efdb4253b` |
| `go-backend/internal/adminstore/config_global_authz.go` | New (L2) | `6869` | `d91bce7309457b2b8333f2661c3c0839ffe76cd13d8c46e07cf370a940c9fd8f` |
| `go-backend/internal/adminstore/config_global_authz_test.go` | New (L2, R1 hygiene) | `9887` | `21c9a1ab7aaf857497972da2a20851aa5e79febb122f073423111933ba9fbc66` |
| `go-backend/internal/adminstore/config_offline_reader.go` | Overlay (L0) | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` |
| `go-backend/internal/adminstore/config_offline_reader_test.go` | Overlay (L0) | `32450` | `4ca05546d00044e3ce2227a649022c28b3abeaf2f545acabe741e5e48fcec2db` |
| `go-backend/internal/adminstore/configs.go` | Modified (L2, R1 hygiene) | `18326` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` |
| `go-backend/internal/adminstore/retrieval_mode_cas.go` | Overlay (L0) | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` |
| `go-backend/internal/adminstore/retrieval_mode_cas_test.go` | Overlay (L0) | `12664` | `189a13acd42a45f1ea5e9a353009ff6eb029582a42b14910622a909fc764ccf8` |
| `go-backend/internal/adminstore/testdata/gi070_l1_fixture.sql` | Overlay (L1) | `3694` | `82509c7c27cd2d63bb3306929f7621ab778d0736ffe67ada608f259928bade8a` |
| `go-backend/internal/config/config.go` | Modified (L2) | `6239` | `9267698c0f76198e4291198a776ee6633fc2e7437c0815e2012df81c3333c3eb` |
| `go-backend/internal/config/config_test.go` | Modified (L2) | `2308` | `e17882c89a2da598c29db143a09b6a27cd7582f637cd87792179c090c26644f2` |
| `go-backend/internal/httpserver/admin_auth_native.go` | Overlay (040) | `11759` | `d5454ed2f45d006d5585f9cec3ce9e9a8a61e243f122870c5683b4308825b682` |
| `go-backend/internal/httpserver/admin_config_native.go` | Modified (L2) | `40299` | `8733495f2543609a02c39fda98b215fdd829186c879a1e4d4c469b3b0e857517` |
| `go-backend/internal/httpserver/admin_identity_contract_test.go` | Overlay (040) | `14470` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` |
| `go-backend/internal/httpserver/handlers.go` | Modified (L2) | `74526` | `ae692dce4d3f3dbc16ed7449f1e5aa868e8b30583776a74216aa1753ab104779` |
| `go-backend/internal/httpserver/middleware.go` | Modified (L2) | `3159` | `1316608e8511e32f7b152e16ddc2e05ee115de2417f961a0f0244b66950372ac` |
| `go-backend/internal/httpserver/retrieval_mode_http.go` | New (L2, BLOCKER-R2-01 fix) | `11193` | `3129308d510ab02770d20f32ff6680fe5e9a88d81999cf7d9e463663a15ee4c3` |
| `go-backend/internal/httpserver/retrieval_mode_http_test.go` | New (L2, BLOCKER-R2-01 tests) | `40023` | `b8d7e6d34986d5d621e16705772a8461b01c0f5fd3bb304d3a7996bd4026be27` |
| `go-backend/internal/httpserver/retrieval_mode_input.go` | Overlay (L0) | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` |
| `go-backend/internal/httpserver/retrieval_mode_input_test.go` | Overlay (L0) | `2489` | `4522ec432a8d53342ad62f5393e131828e61d07c7cc5a65463ec91b433fec20f` |
| `go-backend/internal/httpserver/retrieval_mode_l2_pg_test.go` | New (L2, R1 PG probe) | `20127` | `77d5ba9a07e89df90b53347874a616ba49c515a7e5feebe164d3acd0070a6d1d` |
| `go-backend/internal/httpserver/server.go` | Modified (L2) | `3405` | `152dbea19ab1c14fdbee716928c6a2d1ab526505f29cf0dc364c70fc5e5e999b` |

## 3. Exact Author Verification Commands, Exit Codes & Counts

1. **Go full suite (`-race -count=1`)**:
   - Command: `(cd "$WT/go-backend" && /home/yuanhuan/.local/bin/go test -v -race -count=1 ./...)`
   - Exit: `0`
   - Scope/Counts: `12` packages total (`8` packages `ok`: `adminstore` `3.267s`, `config` `1.024s`, `contract` `1.021s`, `graph` `1.023s`, `httpserver` `13.195s`, `orchestrator` `1.113s`, `proxy` `1.025s`, `scope` `1.035s`; `4` `[no test files]`), `324` `--- PASS:` test entries, `0` failures, `13` `--- SKIP:` (`12` pre-existing `TestP6*` integration tests + `1` `TestRetrievalModeL2RealPG` because `GI070_L2_PG_DSN` unset).
   - Logs: `go-test-race.stdout` (`182849` bytes, SHA-256 `8d70eb062019b3f9d1e08ac1fe43d125b7901fb3575c87fd8625eda246f2657e`), `go-test-race.stderr` (`0` bytes, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`).
2. **Disposable Real PostgreSQL L2 HTTP Integration Test**:
   - Container: `gi070-l2-pg-36aeac9287e4` (`c2ba997c6120aeb79e0aefea921ab856fb527883586550772a53f7900a1933c1`), image `cache.qs.al/library/postgres:16-alpine@sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e`, bound `127.0.0.1:32777`, `--memory=256m --cpus=1`, ephemeral in-memory password never persisted or logged.
   - Preflight absence (`l2-pg-preflight.json`, `341` bytes, SHA-256 `c7e6f85e6ce391a66633ae358a78b3250f724cb978e5fdcfca9ff916fa574f7b`): `exit: 0`, `stdout: ""`.
   - Command: `(cd "$WT/go-backend" && GI070_L2_PG_DSN=... /home/yuanhuan/.local/bin/go test -v -race -count=1 -run TestRetrievalModeL2RealPG ./internal/httpserver)`
   - Exit: `0` (`PASS`, `ok graphinsight/go-backend/internal/httpserver 1.258s`, including subtest `negative_pg_catalog_rls_fails_closed_503` and `' Retrieval '` / `' Mode '` `NON_CANONICAL_PROBE`).
   - Post-cleanup absence (`l2-pg-post-cleanup.json`, `714` bytes, SHA-256 `fa6a36b785257a45722809edf6917ab0bbb0adc74aa1d3ecb6a5c730ba304d82`): both name filter `^/gi070-l2-pg-36aeac9287e4$` and container ID filter `c2ba997c6120aeb79e0aefea921ab856fb527883586550772a53f7900a1933c1` returned `exit: 0`, `stdout: ""`.
   - Logs: `l2-pg-test.stdout` (`307` bytes, SHA-256 `1d46127df147ee8b4cc0e137832c88b9361833c8998809873d2ab75cd02ca856`), `l2-pg-test.stderr` (`0` bytes, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`), `l2-pg-summary.json` (`448` bytes, SHA-256 `850ce5fb2053cbfd27fc0ae3db6f9cafc6fc79a658d9fb1dcfd630f756045209`).
3. **Frontend 040 Regression Suite (Untouched)**:
   - Command: `(cd "$WT/frontend" && /home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node --test tests/identity-client-offline.test.cjs)`
   - Exit: `0` (`11` tests, `11` pass, `0` fail, `0` skipped).
   - Logs: `frontend-040-offline.stdout` (`2809` bytes, SHA-256 `dcfa72e0288ac3fa81687a58e2fd51333cc3a2048ebce1785896c77fe363a812`), `frontend-040-offline.stderr` (`0` bytes, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`).
4. **Frontend Retrieval-Mode CAS Offline Suite**:
   - Command: `(cd "$WT/frontend" && /home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node --test tests/retrieval-mode-cas-offline.test.cjs)`
   - Exit: `0` (`5` tests, `5` pass, `0` fail, `0` skipped).
   - Logs: `frontend-retrieval-mode-offline.stdout` (`1392` bytes, SHA-256 `6b46332e22cac3ae8f755944f78d5ef64751883e14dc4e0db56f033a0c28641c`), `frontend-retrieval-mode-offline.stderr` (`0` bytes, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`).
5. **Frontend Production Build (`tsc -b && vite build`)**:
   - Command: `(cd "$WT/frontend" && PATH=/home/yuanhuan/.nvm/versions/node/v22.22.2/bin:$PATH npm run build)`
   - Exit: `0` (`12858 modules transformed`, `✓ built in 11.49s`).
   - Logs: `frontend-build.stdout` (`3102` bytes, SHA-256 `29e9882ba45b49743d03b4c41ef06a96137307f313fe791e314a29f7f75bf0c0`), `frontend-build.stderr` (`0` bytes, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`).

## 4. Strict Unverified & Acceptance Boundaries

- Author delivery and author tests do NOT constitute independent QA (`gi_independent_qa`) or independent non-author review (`gi_nonauthor_reviewer`) sign-off.
- No live browser DOM / Playwright E2E test was executed against `ConfigPage.tsx`; frontend runtime invariants were verified via Node 22.22.2 offline harnesses over transpiled TypeScript modules (`adminAuth.ts`, `adminService.ts`, `retrievalMode.ts`), static `ConfigPage.tsx` checks, and `tsc -b && vite build`.
- Disposable L2 PostgreSQL validation exercised a synthetic local PG container; Neo4j, Milvus, live Python backend runtime, shared dev environments, and §7.3 production C-AUTH/C-API/C-DATA/C-OPS deployment closure proofs (ingress proxy header ordering, PostgreSQL role privileges, writer draining, rollback artifacts) remain UNVERIFIED and NOT_ACCEPTED.
- Default `config.Load()` leaves `RetrievalModeReadGateOpen=false` and `RetrievalModeWriteGateOpen=false` until production gates are closed.
- Main repository code files, the prior `.claude/worktrees/agent-*` source worktrees, `.env`/credentials, shared dev containers/databases, and historical V12/V13/V14 prep08 evidence were never modified; no `docker prune`, `git commit`, `git push`, `git reset`, or `git stash` was executed.
