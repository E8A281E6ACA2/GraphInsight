# GI-WO-070.01 Stage 3 Non-Author Independent Code & Evidence Review (`GI-WO-040.01` + `GI-WO-070.01` Live Headless Browser E2E)

- **Date (UTC)**: 2026-11-22
- **Reviewer Role**: `gi_nonauthor_reviewer` (`antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Author / Operator Audited**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Independent QA Audited**: `gi_independent_qa` (`antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Audited Detached Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (`HEAD` detached at `5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Verdict**: **`ACCEPT_BOUNDED_STAGE3_L3_BROWSER_E2E`**

---

## 1. Executive Decision & Scope

Independent strictly read-only non-author review of Stage 3 confirms **zero Stage 2 product code drift**, complete manifest integrity across Stage 2 and Stage 3 Author/QA archives, spec-compliant live headless Chromium E2E coverage (`E2E-01`..`E2E-06`) corroborated by Go gateway logs and read-only PostgreSQL audit trails (`E2E-07`), clean post-run resource cleanup, and zero secret/token leaks.

Stage 3 is accepted strictly under **`ACCEPT_BOUNDED_STAGE3_L3_BROWSER_E2E`** for the isolated disposable loopback PostgreSQL + Go API gateway + `serve-dist.mjs` stack inside `$WT`. This bounded acceptance does **not** open production runtime gates (`RetrievalModeReadGateOpen=false`, `RetrievalModeWriteGateOpen=false`), does **not** certify external production/staging infrastructure (§7.3), and does **not** authorize main-branch merge outside explicit Coordinator admission.

---

## 2. Role Separation, Immutability & Cross-Stage Integrity Verification

| Artifact / Target | Bytes | Recomputed SHA-256 | Verification Result |
| --- | ---: | --- | --- |
| `$WT/frontend/tests/e2e/playwright.gi070.config.ts` | 723 | `f07f143b59a53839bce5e91aa340e865618bda4749eb64092849cf7ddac7c263` | Verified added Stage 3 test config |
| `$WT/frontend/tests/e2e/retrieval-mode-cas.spec.ts` | 14894 | `045e649b6fc20f18eddacf310075d7f47301e08bd1e9cb63dc79bdb7d4b68ddb` | Verified added Stage 3 E2E spec |
| `prep08/GI070_L3_BROWSER_E2E_DELIVERY.md` | 10583 | `eae91abf70e912a980605683cc37d1ff9fae81c04581ab6a21ffda408ae1e411` | Verified Author delivery report |
| `gi070-l3-e2e-author-evidence-20261122/MANIFEST.json` | 3699 | `ae62420d8825e7f266ce74acc2068b6879b375907d90f4b9782c09859832dc70` | **`15/15` entries exact (`bad=0`)** |
| `prep08/GI070_L3_BROWSER_E2E_INDEPENDENT_QA.md` | 9766 | `174a81f14f12499f468ebe6148b05a769459403fa885d868581a9548ae675cc1` | Verified QA report (`PASS_BOUNDED_STAGE3_L3_BROWSER_E2E`) |
| `gi070-l3-e2e-independent-qa/QA_MANIFEST.json` | 2485 | `f2ea8ac8e137af475f0664f13b04144c56cf0caed8ae0228be27d6640e80f966` | **`14/14` entries exact (`bad=0`)** |
| `gi070-l2-l3-author-evidence-20261122/MANIFEST.json` | 12318 | `59afc48d5cbf714657484fd20737c8cbe04c6b94eaf3c8b3331e82d6e793c359` | **`49/49` Stage 2 entries intact (`bad=0`)** |
| `gi070-l2-l3-independent-qa/QA_MANIFEST.json` | 3904 | `0fdf803fa493c46aa11060398b850faeddad7ca2b3e6795d90c0ca05d160076a` | **`23/23` Stage 2 QA entries intact (`bad=0`)** |

Additional non-drift and workspace hygiene checks independently verified:
1. **Zero Stage 2 Product Code Drift**: Stage 2 `MANIFEST.json` (`49/49`) binds all `36` Stage 2 Go/TypeScript modified and untracked files in `$WT`; every single digest matches byte-for-byte after Stage 3 completion.
2. **Scoped `$WT` Additions Only**: `git -C "$WT" status --short` contains exactly `38` lines (`36` Stage 2 entries plus only the `2` new files under `frontend/tests/e2e/`). `git -C "$WT" status --ignored --short -- frontend/test-results frontend/dist frontend/tsconfig.tsbuildinfo` shows only `!! frontend/dist/` (the gitignored production build output, whose file tree QA verified identical to its isolated `--outDir` build via `dist_parity_with_wt_dist: true`). `frontend/test-results` is absent.
3. **Main Repository & Sibling Worktree Isolation**: `git -C /home/yuanhuan/projects/GraphInsight status --short -- go-backend backend frontend` is empty. `.claude/worktrees/agent-*` source worktrees were not modified by Stage 3.
4. **Role Separation & Identity Check**: Distinct Antigravity roles/conversation IDs (`gi_operator` `d87734f5-a228-4242-be8d-6939558b48fa`, `gi_independent_qa` `fcedd2b9-4b44-4afb-859a-457efa82ee5e`, `gi_nonauthor_reviewer` `42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`, Coordinator `c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`); no prior `/root*` identity impersonation.

---

## 3. Playwright Configuration, Test Spec (`E2E-01`..`E2E-06`) & Harness Audit

### 3.1 `playwright.gi070.config.ts`
- Enforces `workers: 1`, `retries: 0`, `timeout: 90_000`, `expect.timeout: 15_000`, `Desktop Chrome`, and **no `webServer`**.
- Sets `trace: 'off'`, `video: 'off'`, and `screenshot: 'only-on-failure'`, preventing retention of trace/video artifacts containing live admin JWTs.
- Routes reports and artifact outputs via `E2E_JSON_REPORT` and `E2E_OUTPUT_DIR`, keeping `$WT/frontend/test-results` clean.

### 3.2 `retrieval-mode-cas.spec.ts` (`test.describe.serial`, Real Browser -> `serve-dist.mjs` -> Go API -> Disposable PG)
1. **`E2E-01 Real Login (040.01) + Authoritative GET + R1 DOM Isolation`**:
   - Submits `/admin/login` form as `admin_a@example.invalid`, confirms real `POST /api/v1/admin/auth/login` HTTP `200` and navigation to `/admin/dashboard`.
   - Navigates to `/admin/config?tab=1`, verifies `GET /api/v1/admin/config/retrieval` omits `"mode"` and excludes `"SECRET_DESCRIPTION_PROBE_NEVER_IN_DOM"` and `"NON_CANONICAL_PROBE_NEVER_IN_DOM"`, and verifies `GET /api/v1/admin/config/retrieval/mode` returns `id: 101`, `value: 'keyword'`, `version: 7` with no `"description"` field.
   - Verifies UI status `当前已保存设置：keyword (version 7) · 仅展示持久化设置，不承诺运行态已生效`, `<select>` value `'keyword'`, and absence of both probe strings in `document.body.innerText`.
2. **`E2E-02 Full-Page Reset & Other-Field Isolation (C06/C07)`**:
   - Confirms `问答模型` (`synthetic-model`) and `RRF K` (`60`) load cleanly; clears `问答模型` via `#model-strategy button` index `1` (using its `onMouseDown` `preventDefault` handler rather than `RRF K`'s pre-existing `onBlur` auto-save in `ConfigPage.tsx`), selects `'hybrid'` in `检索模式`, clicks `重置更改`.
   - Asserts toast/banner `已重置其他配置的未保存更改；检索模式独立保存`, `问答模型` reverted to `'synthetic-model'`, `RRF K` unchanged at `'60'`, `检索模式` draft `'hybrid'` preserved, and **`0` `PUT` requests** to `/api/v1/admin/config/retrieval/mode` or `/api/v1/admin/config/ai_service/model`.
3. **`E2E-03 Normal Explicit CAS Save (C02, v7 -> v8)`**:
   - Clicks `保存检索模式`; asserts real `PUT` payload `{ value: 'hybrid', expected_version: 7 }`, HTTP `200`, `Cache-Control` containing `no-store`, 32-hex lowercase `x-trace-id` equal to JSON `trace_id`, `data={id:101,value:'hybrid',version:8}` without `description`, UI status `hybrid (version 8)`, and disabled save button afterward.
4. **`E2E-04 Real Multi-Writer 409 VERSION_CONFLICT Recovery (C03, v8 -> v9 -> v10)`**:
   - Refreshes (`GET` `200`), drafts `'vector'`, logs in `admin_b@example.invalid` (`POST /api/v1/admin/auth/login` -> `200`) and commits real `PUT` `{ value: 'graph_hybrid', expected_version: 8 }` (`200`, `v9`).
   - Tab 1 clicks save -> real `409` `VERSION_CONFLICT` + automatic `GET` (`200`); verifies UI displays `配置版本已变更：当前权威值 graph_hybrid (v9)，本地草稿 vector。`, preserves `'vector'`, keeps save disabled until clicking `确认使用最新基线覆盖保存`, then submits real `PUT` (`v9 -> v10`, `'vector'`) returning `200` and updating UI to `vector (version 10)`.
5. **`E2E-05 Controlled UNKNOWN_COMMIT + Explicit Discard Draft Dialog (C05)`**:
   - Refreshes (`200`), drafts `'keyword'`, intercepts **one** `PUT` via `page.route` to return `503` `UNKNOWN_COMMIT` (cleaned up in `finally`).
   - Asserts amber warning `保存结果待核实（上次保存结果未能核实，草稿已保留；可先刷新查看当前设置，确认后才可另发新命令）`, preserved `'keyword'` draft, and disabled save button.
   - Clicks `丢弃本键草稿` -> verifies confirmation modal `丢弃检索模式草稿` + `仅丢弃本地草稿，不代表上次保存失败或成功` -> clicks `确认丢弃本地草稿` -> real `GET` (`200`) restores `vector (version 10)` while retaining `/保存结果待核实/`.
6. **`E2E-06 Real Multi-Tab Browser storage Event Session Switch (C09/R3)`**:
   - Refreshes (`200`), drafts `'hybrid'` in Tab 1, opens `page2` to `/admin/config?tab=1`, obtains real `admin_b` JWT via `POST /api/v1/admin/auth/login` (`200`), sets `localStorage.setItem('admin_token', tokenB)` in `page2`.
   - Verifies genuine cross-tab `StorageEvent` triggers `GET /api/v1/admin/config/retrieval/mode` (`200`) in Tab 1, discarding the `'hybrid'` draft and reloading `vector (version 10)`; then verifies `localStorage.removeItem('admin_token')` in `page2` navigates Tab 1 to `/admin/login`.

### 3.3 Runners (`run_l3_e2e.py` & `run_qa_l3_e2e.py`) & `serve-dist.mjs`
- Both runners generate ephemeral random passwords/secrets (`secrets.token_hex`) and bcrypt hashes in `/tmp` memory/scratch (removed in `finally`), run PostgreSQL `cache.qs.al/library/postgres:16-alpine@sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e` with `--memory=256m --cpus=1` on `127.0.0.1` ephemeral port, and isolate Neo4j (`bolt://127.0.0.1:1`) and Python (`http://127.0.0.1:1`) with `RBAC_AUTHZ_MODE=go_db`, `RBAC_ENFORCE_BUSINESS_API=true`, `RBAC_ENABLE=true`, `RETRIEVAL_MODE_READ_GATE_OPEN=true`, and `RETRIEVAL_MODE_WRITE_GATE_OPEN=true`.
- `WT/frontend/scripts/serve-dist.mjs` acts strictly as a static `dist/` + same-origin `/api/*` reverse proxy (`127.0.0.1`).
- QA's `run_qa_l3_e2e.py` independently executed `tsc -p tsconfig.app.json --noEmit --incremental false`, `tsc -p tsconfig.node.json --noEmit --incremental false`, and `vite build --outDir /tmp/gi070-qa-l3-run-bd3d4e5ecefa/dist`, confirming zero TypeScript errors and exact SHA-256 tree parity (`dist_parity_with_wt_dist: true`) against `$WT/frontend/dist` without touching `$WT`.

---

## 4. Author vs. Independent QA Evidence Cross-Audit (`E2E-01`..`E2E-07`)

| Check Dimension | Author Evidence (`S3A`) | Independent QA Evidence (`S3Q`) | Audit Consistency |
| --- | --- | --- | --- |
| Disposable PG Container | `gi070-l3-pg-1f2b3268a416` (`5fc4f6d74170...`) | `gi070-qa-l3-pg-bd3d4e5ecefa` (`d4bd7248621b...`, `127.0.0.1:32784`) | Independent runs verified |
| Go Gateway / `serve-dist` | `127.0.0.1:37041` (`PID 2605871`) / `127.0.0.1:32855` (`PID 2605881`), `go-gateway.stderr` `0` B | `127.0.0.1:43061` (`PID 2633928`) / `127.0.0.1:55075` (`PID 2634024`), `qa-go-gateway.stderr` `0` B | Loopback-only, clean SIGTERM shutdown |
| Playwright Outcome | Exit `0`: **`6` passed, `0` failed, `0` skipped, `0` flaky** (`5.8s`, `5827.85ms`) | Exit `0`: **`6` passed, `0` failed, `0` skipped, `0` flaky** (`5.9s`, `5934.425ms`) | `e2e-results.json` & `qa-e2e-results.json` verified |
| Go HTTP Access Log (`stdout`) | `36` API requests + `/health` (`PUT` `200`, `200`, `409`, `200`; discard `GET` `200`; cross-tab `GET` `200`) | `36` API requests + `/health` (`PUT` `200`, `200`, `409`, `200`; discard `GET` `200`; cross-tab `GET` `200`) | 1:1 request/status match with `E2E-01`..`E2E-06` |
| PG Row `101` (`E2E-07`) | `category='retrieval'`, `key='mode'`, `value='vector'`, `version=10`, `updated_by=7` | `category='retrieval'`, `key='mode'`, `value='vector'`, `version=10`, `updated_by=7` | Exact match |
| PG `admin_logs` (`E2E-07`) | Exact `3` rows (`902` u7 `7->8` `0a2a88f9...`, `904` u8 `8->9` `b83c72e6...`, `905` u7 `9->10` `28267fe5...`) | Exact `3` rows (`902` u7 `7->8` `911d0ab1...`, `904` u8 `8->9` `9aab7786...`, `905` u7 `9->10` `f50c6079...`) | Distinct run trace IDs; all `tenant_id`/`ip_address`/`user_agent` `null`; strict 4-key `details` |
| Post-Cleanup Proof | `container_absent: true`, Go `absent: true` (`rc=0`), UI `absent: true` (`rc=-15`), `tmp_root_absent: true` | `container_absent: true`, Go `absent: true` (`rc=0`), UI `absent: true` (`rc=-15`), `tmp_root_absent: true` | Verified via JSON + `0` `/tmp/gi070*l3*` dirs on host |

Independent `/usr/bin/python3 -I` regex scan across all `15` files in `gi070-l3-e2e-author-evidence-20261122` and all `14` files in `gi070-l3-e2e-independent-qa` confirmed **`0` JWTs, `0` Bearer tokens, `0` bcrypt hashes, and `0` runtime DSN credentials/passwords** (the only regex hit on `postgresql://...` was the parameterized Python source template `postgresql://postgres:{pg_pw}@` in `run_l3_e2e.py` and `run_qa_l3_e2e.py`).

*(Note on host `/tmp`: `/tmp/gi070*` currently holds `43` pre-Stage-3 files/directories dated `Nov 21` and `Nov 22 <= 06:35` from earlier Stage 1/prep runs, with **zero** Stage 3 `/tmp/gi070-l3-*` or `/tmp/gi070-qa-l3-*` leftovers.)*

---

## 5. Explicit Unverified & Acceptance Boundaries (Mandatory)

1. **`E2E-05` `503 UNKNOWN_COMMIT` Simulation**: Simulated via a single `page.route` `PUT` interception in Playwright (not an actual gateway/PostgreSQL mid-commit drop); PostgreSQL cleanly remained at `version=10`.
2. **External Runtime Dependencies Isolated/Offline**: Neo4j (`bolt://127.0.0.1:1`), Milvus, and live Python backend runtime (`http://127.0.0.1:1`) were intentionally unreachable during this test stack and remain **UNVERIFIED / NOT_CLOSED**.
3. **Production / Staging Operational Closure (§7.3) Open**: Contract V2 §7.3 external proofs — ingress reverse-proxy path normalization and header-precedence ordering (`C-AUTH`), live multi-writer drain and PostgreSQL role privilege verification (`C-DATA`), end-to-end retrieval runtime propagation across Go/Python/Neo4j/Milvus (`C-API`), and rollback execution drills (`C-OPS`) — remain **UNVERIFIED / NOT_CLOSED**.
4. **Fail-Closed Defaults & Merge Gate Preserved**: `go-backend/internal/config/config.go` defaults remain fail-closed (`RetrievalModeReadGateOpen=false`, `RetrievalModeWriteGateOpen=false`). Stage 3 acceptance does not merge `$WT` into `main` or authorize production gate activation.

---

## 6. Final Verdict & SHA-256 Binding

- **Verdict**: **`ACCEPT_BOUNDED_STAGE3_L3_BROWSER_E2E`**
- **Scope Bound**: Live headless Chromium Playwright E2E (`E2E-01`..`E2E-06`) + read-only PG audit verification (`E2E-07`) against the disposable loopback PostgreSQL + Go API gateway + `serve-dist.mjs` stack inside `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (`5291ecd81c22c1c639e126c4aee85dd0a83551aa`), subject to all unverified boundaries in §5.
