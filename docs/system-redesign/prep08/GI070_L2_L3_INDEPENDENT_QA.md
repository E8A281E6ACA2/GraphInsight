# GI-WO-070.01 Stage 2 Independent QA Report (Go L2 HTTP+PG Wiring & Frontend L3 Integration — Repair Loop 1)

- **Date (UTC)**: 2026-11-22
- **QA Role**: `gi_independent_qa` (`antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Verdict**: **`PASS_BOUNDED_STAGE2_L2_L3_OFFLINE_AND_DISPOSABLE_PG`**
- **Target Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (base commit `5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Author Delivery Audited**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L2_L3_IMPLEMENTATION_DELIVERY.md` (SHA-256 `36eb09cff2b6f0e6971b5051e852598adba6bcfa8b79c32ec0a8ce0865a163fe`)
- **Review Trigger Audited**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L2_L3_INDEPENDENT_REVIEW.md` (SHA-256 `d45cdfeea016b46ec9f910af5f722a16a44334603cf211455a25bb8f2b63b202`)
- **QA Evidence Directory**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-l2-l3-independent-qa` (`QA_MANIFEST.json`: `23` entries, `3904` bytes, SHA-256 `0fdf803fa493c46aa11060398b850faeddad7ca2b3e6795d90c0ca05d160076a`)

## 1. Repair Loop 1 History & BLOCKER-R2-01 Closure

- **Initial QA Historical Discovery (Pre-Repair, Preserved)**: During initial Stage 2 QA probing, QA observed that `PUT /api/v1/admin/config/foo/../retrieval/mode` returned a `301` `ServeMux` redirect (`0` authz/CAS/DB calls) with inbound `X-Trace-Id` echoed pre-redirect (`QA_OBSERVATION`, archived in `integrity-verification.json` / initial run). `gi_nonauthor_reviewer` elevated this finding to **`BLOCKER-R2-01`** in `GI070_L2_L3_INDEPENDENT_REVIEW.md`, along with a non-blocking SQL/Go symmetry note for `configs.go::retrievalModeExclusionPredicate`.
- **Operator Repair & Fresh Re-Verification**: `gi_operator` (`d87734f5-a228-4242-be8d-6939558b48fa`) updated `retrieval_mode_http.go` (`path.Clean` inside `matchesRetrievalModeSubpath`), `configs.go` (`NOT (LOWER(BTRIM(c.category)) = 'retrieval' AND LOWER(BTRIM(c.key)) = 'mode')`), and Go unit/L2-PG tests. Because Go sources changed, prior QA PASS was invalidated and all integrity checks, author test suites, ephemeral real-PG tests, negative Go/HTTP probes, and frontend tests/builds were re-executed from scratch against the updated `$WT`.

## 2. Integrity & Baseline Non-Mutation Verification

1. **Updated Author Delivery, Review & Manifest (`49/49` Verified)**:
   - Verified `GI070_L2_L3_INDEPENDENT_REVIEW.md` SHA-256 `d45cdfeea016b46ec9f910af5f722a16a44334603cf211455a25bb8f2b63b202`.
   - Verified updated `GI070_L2_L3_IMPLEMENTATION_DELIVERY.md` SHA-256 `36eb09cff2b6f0e6971b5051e852598adba6bcfa8b79c32ec0a8ce0865a163fe`.
   - Verified updated `gi070-l2-l3-author-evidence-20261122/MANIFEST.json` SHA-256 `59afc48d5cbf714657484fd20737c8cbe04c6b94eaf3c8b3331e82d6e793c359`.
   - Recomputed byte sizes and SHA-256 digests for `49/49` entries (`36` `$WT` files + `13` author evidence files) both before and after all Repair Loop 1 QA runs (`repair-loop1-integrity.json`), confirming `$WT` remained bit-for-bit unmodified.
2. **Five Updated Go Files Exact SHA-256 Bindings**:
   - `go-backend/internal/httpserver/retrieval_mode_http.go`: `3129308d510ab02770d20f32ff6680fe5e9a88d81999cf7d9e463663a15ee4c3`
   - `go-backend/internal/httpserver/retrieval_mode_http_test.go`: `b8d7e6d34986d5d621e16705772a8461b01c0f5fd3bb304d3a7996bd4026be27`
   - `go-backend/internal/adminstore/configs.go`: `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216`
   - `go-backend/internal/adminstore/config_global_authz_test.go`: `21c9a1ab7aaf857497972da2a20851aa5e79febb122f073423111933ba9fbc66`
   - `go-backend/internal/httpserver/retrieval_mode_l2_pg_test.go`: `77d5ba9a07e89df90b53347874a616ba49c515a7e5feebe164d3acd0070a6d1d`
3. **Prior Frozen Baselines & Repo Cleanliness (`6/6` Exact Match)**:
   - `config_offline_reader.go`: `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`
   - `config_authz_facts.go`: `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`
   - `retrieval_mode_cas.go`: `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`
   - `retrieval_mode_input.go`: `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748`
   - `client_test.go`: `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed`
   - `identity-client-offline.test.cjs`: `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940`
   - Main repository `go-backend/`, `backend/`, `frontend/` clean; all `agent-*` worktrees untouched; `l2-pg-post-cleanup.json` (`gi070-l2-pg-36aeac9287e4`) + live `docker container ls -a --filter name=gi070` confirm `0` containers on host.

## 3. Fresh Independent Re-Execution of Updated `$WT` Suites

| Check | Exact Command | Exit | Result Summary | QA Log Artifact |
|---|---|---|---|---|
| Go unit & `-race` suite | `(cd "$WT/go-backend" && /home/yuanhuan/.local/bin/go test -v -race -count=1 ./...)` | `0` | `8/8` packages `ok`; `324` top-level `PASS` + `731` subtest `PASS` (`1055` total `--- PASS:`); `13` `SKIP` (`12` `TestP6*` + `TestRetrievalModeL2RealPG` without DSN); `0` `FAIL` | `go-test-race.stdout` (`182849` bytes), `go-test-race.stderr` (`0` bytes) |
| Frontend 040 offline suite | `(cd "$WT/frontend" && /home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node --test tests/identity-client-offline.test.cjs)` | `0` | `11/11` pass (`0` fail, `0` skipped) | `frontend-040-offline.stdout` (`2812` bytes), `.stderr` (`0` bytes) |
| Frontend retrieval-mode CAS offline suite | `(cd "$WT/frontend" && /home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node --test tests/retrieval-mode-cas-offline.test.cjs)` | `0` | `5/5` pass (`0` fail, `0` skipped) | `frontend-retrieval-mode-offline.stdout` (`1391` bytes), `.stderr` (`0` bytes) |
| Frontend strict TypeScript + Vite production build (non-mutating) | `(cd "$WT/frontend" && PATH=/home/yuanhuan/.nvm/versions/node/v22.22.2/bin:$PATH ./node_modules/.bin/tsc -p tsconfig.app.json --noEmit --incremental false && ./node_modules/.bin/tsc -p tsconfig.node.json --noEmit --incremental false && ./node_modules/.bin/vite build --outDir /tmp/gi070-qa-dist)` | `0` | `12858` modules transformed (`11.90s`); `$WT/frontend/dist` preserved untouched; `/tmp/gi070-qa-dist` cleaned up | `frontend-build.stdout` (`4497` bytes), `frontend-build.stderr` (`115` bytes outDir notice) |

## 4. QA Fresh Ephemeral Real-PG Re-Run & Updated Negative Edge Probes

Executed inside a fresh SHA-256-verified copy (`/tmp/gi070-qa-go-copy`, `112/112` Go source files verified against `$WT/go-backend`, cleaned up in `finally:`) against QA's fresh ephemeral loopback PG container `gi070-qa-pg-65739f1c6e87` (`ba022d6ec4b7515ab7adc1dbe38a6ddb643048655dc7503116cfd6414e883223`, bound `127.0.0.1:32779`, image `sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e`, preflight & post-cleanup absence verified):

1. **Author L2 Real-PG Test Re-Run (`TestRetrievalModeL2RealPG`)**:
   - Exit `0`, `1` top-level `PASS` + `1` subtest `PASS` (`negative_pg_catalog_rls_fails_closed_503`) = `2` total `PASS`, `0` fail/skip (`qa-l2-pg-rerun.stdout`), including `NON_CANONICAL_PROBE` mixed-case/whitespace PG omission check.
2. **QA Independent Go + Real-PG Negative Probes (`qa_edge_probes_test.go`)**:
   - Exit `0`, `2` top-level `PASS` + `15` subtests `PASS` = `17` total `PASS`, `0` fail/skip (`qa-go-probes.stdout`):
   - **`BLOCKER-R2-01` Verification (Both `GET` & `PUT` across ALL 5 paths)**:
     - Paths tested via live `httptest.NewServer` + non-redirect client: `/api/v1/admin/config/foo/../retrieval/mode`, `/api/v1/admin/config/./retrieval/mode`, `/api/v1/admin/foo/../config/retrieval/mode`, `//api/v1/admin/config/retrieval/mode`, and `/api/v1/admin/config/foo/%2e%2e/retrieval/mode`.
     - Spoofed inbound `X-Trace-Id` (`"spoofed-dirty"`) is NEVER echoed in any `301`, `401`, or `404` response header or body; fresh server 32-hex `X-Trace-Id` emitted on every response (`0` authz/CAS/DB calls on `301` and `401`, `0` CAS/DB calls on `%2e%2e` `404`).
     - `randRead` failure across all 5 paths (`GET` & `PUT`) returns `503 ADMIN_STORE_UNAVAILABLE`, omits `trace_id`, deletes `X-Trace-Id`, and makes `0` downstream calls.
     - Direct non-mux `buildAdminConfigHandler` invocation across all 5 paths (`GET` & `PUT`) returns `401 UNAUTHORIZED` (unauthenticated) and `404 NOT_FOUND` (authenticated) with fresh 32-hex `X-Trace-Id` and `0` CAS/legacy calls.
     - Negative non-targets `/api/v1/admin/config/retrieval/mode/..` and `/api/v1/admin/config/retrieval/mode/extra` return `false` from `isRetrievalModeTraceTarget`.
   - **R1 Pagination & `LOWER(BTRIM(...))` Mixed-Case/Whitespace Omission**:
     - Real PG seeded with `alpha_key`, `candidate_multiplier`, `mode` (`'QA_SECRET_MODE_DESC_MUST_NOT_LEAK'`), `rrf_k`, `zeta_key`, `embedding/model`, plus `' Retrieval '/' Mode '` (`QA_NON_CANONICAL_PROBE_1`) and `'RETRIEVAL'/' mode'` (`QA_NON_CANONICAL_PROBE_2`): all `ListConfigs` pages (`page_size=2`, `page_size=1`, `key=mode` filter, global list) and `/retrieval` exclude canonical and mixed-case/whitespace `retrieval/mode` rows from both `total` and `items` with zero description/value leaks.
   - **S0 Auth/Authz & H05 Batch/Aliases/CAS**:
     - Duplicate `Authorization` headers and comma-merged `Authorization` header both return `401 INVALID_TOKEN` with `WWW-Authenticate: Bearer`; expired JWT returns `401 TOKEN_EXPIRED`; closed mode / `RBACEnforceBusinessAPI=false` / nil store / live PG `ENABLE ROW LEVEL SECURITY` return `503 AUTHZ_POLICY_UNAVAILABLE` without `WWW-Authenticate`; expired binding returns `403 PERMISSION_DENIED`.
     - `POST /api/v1/admin/config/batch` with `retrieval/mode` at index `0`, middle, last, and case/whitespace variants rejects entire batch (`409 CONFIG_CAS_REQUIRED`) with `0` DB/audit mutations; `POST /config`, `DELETE /retrieval/mode` (`409`), `POST /retrieval/mode` (`405`), closed write gate (`503` before body parse), bad media types/bodies (`400`), and concurrent real-PG CAS race all pass.
3. **QA Independent Frontend Probes (`qa-frontend-probes.test.cjs`)**:
   - Exit `0`, `3/3` pass (`0` fail, `0` skipped, `qa-frontend-probes.stdout`): R3 `A -> B -> A` with identical token string invalidating gen A1 and ignoring stale `401` + late `200` PUT, `configApi.update` case/whitespace zero-IO `409`, and TypeScript AST verification of `ConfigPage.tsx` excluding `retrieval_mode`.

## 5. Exact QA Artifact Bindings (`gi070-l2-l3-independent-qa/`)

- `QA_MANIFEST.json`: `3904` bytes, SHA-256 `0fdf803fa493c46aa11060398b850faeddad7ca2b3e6795d90c0ca05d160076a` (`23` entries covering all QA logs, probes, preflight/post-cleanup proofs, and integrity snapshots).

## 6. Explicit Unverified & Acceptance Boundaries

- **Verdict Scope Only**: `PASS_BOUNDED_STAGE2_L2_L3_OFFLINE_AND_DISPOSABLE_PG` certifies ONLY Stage 2 Go L2 HTTP+PG wiring and Frontend L3 integration inside detached worktree `$WT` (after Repair Loop 1) under offline unit/race tests, TypeScript/Vite build, and disposable loopback PostgreSQL tests.
- **UNVERIFIED / NOT_CLOSED**:
  - Live browser DOM / Playwright E2E testing against `ConfigPage.tsx` and real cross-tab browser runtime remain **UNVERIFIED**.
  - Neo4j, Milvus, live Python backend runtime, shared dev environments, and §7.3 external C-AUTH/C-API/C-DATA/C-OPS deployment closure proofs (ingress proxy header/path ordering, production PostgreSQL role privileges, writer draining, rollback verification) remain **UNVERIFIED / NOT_CLOSED**.
  - Default `config.Load()` keeps `RetrievalModeReadGateOpen=false` and `RetrievalModeWriteGateOpen=false`.
  - Independent QA sign-off does NOT replace final `gi_nonauthor_reviewer` post-repair acceptance or main-branch merge admission.
