# GI-WO-070.01 Stage 3 Live Headless Browser Playwright E2E Independent QA Report (`GI-WO-040.01` + `GI-WO-070.01`)

- **Date (UTC)**: 2026-11-22
- **QA Role**: `gi_independent_qa` (`antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Verdict**: **`PASS_BOUNDED_STAGE3_L3_BROWSER_E2E`**
- **Detached Worktree Audited**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (base commit `5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Author Delivery Audited**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L3_BROWSER_E2E_DELIVERY.md` (SHA-256 `eae91abf70e912a980605683cc37d1ff9fae81c04581ab6a21ffda408ae1e411`)
- **QA Evidence Directory**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-l3-e2e-independent-qa` (`QA_MANIFEST.json`: `14` entries, `2485` bytes, SHA-256 `f2ea8ac8e137af475f0664f13b04144c56cf0caed8ae0228be27d6640e80f966`)

## 1. Integrity, Zero-Drift & Zero-Secret Audit

1. **Stage 3 Author Delivery & Manifest (`15/15` Verified)**:
   - Verified `GI070_L3_BROWSER_E2E_DELIVERY.md` SHA-256 `eae91abf70e912a980605683cc37d1ff9fae81c04581ab6a21ffda408ae1e411` and `gi070-l3-e2e-author-evidence-20261122/MANIFEST.json` (`3699` bytes, SHA-256 `ae62420d8825e7f266ce74acc2068b6879b375907d90f4b9782c09859832dc70`).
   - Recomputed byte sizes and SHA-256 digests for `15/15` entries on disk (`playwright.gi070.config.ts`: `723` bytes, `f07f143b59a53839bce5e91aa340e865618bda4749eb64092849cf7ddac7c263`; `retrieval-mode-cas.spec.ts`: `14894` bytes, `045e649b6fc20f18eddacf310075d7f47301e08bd1e9cb63dc79bdb7d4b68ddb`; plus `13` author logs/scripts) both before and after QA execution.
2. **Stage 2 Product Code Immutability & Cross-Stage Non-Drift**:
   - Verified Stage 2 `gi070-l2-l3-author-evidence-20261122/MANIFEST.json` (`59afc48d5cbf714657484fd20737c8cbe04c6b94eaf3c8b3331e82d6e793c359`, `49/49` entries including all `36` Stage 2 `$WT` files) and Stage 2 QA `gi070-l2-l3-independent-qa/QA_MANIFEST.json` (`0fdf803fa493c46aa11060398b850faeddad7ca2b3e6795d90c0ca05d160076a`) remain completely unmodified (`0` product code drift).
   - Main repository `go-backend/`, `backend/`, `frontend/` clean (`git status --short` empty); `0` lingering `gi070` Docker containers on host.
3. **Spec & Secret-Leak Audit**:
   - Inspected `playwright.gi070.config.ts` (`workers: 1`, `retries: 0`, `trace: 'off'`, `video: 'off'`, `screenshot: 'only-on-failure'`, `Desktop Chrome`) and `retrieval-mode-cas.spec.ts` (real Chromium browser interactions against real Go + PG backend, with only the single intentional `503 UNKNOWN_COMMIT` `PUT` interception via `page.route` in `E2E-05`).
   - Secret scan across all `15` author files and all `14` QA files confirmed `0` literal JWTs, `0` ephemeral passwords, `0` DSN credentials in logs/summaries, and `0` bcrypt hashes in logs/summaries.

## 2. Independent Live Headless Chromium E2E Execution (`E2E-01`..`E2E-06`)

Executed via `/usr/bin/python3 -I gi070-l3-e2e-independent-qa/run_qa_l3_e2e.py` using `/home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node` and `PLAYWRIGHT_BROWSERS_PATH=/home/yuanhuan/.cache/graphinsight-playwright-browsers` against QA's own isolated disposable stack:
- **QA Disposable PostgreSQL Container**: `gi070-qa-l3-pg-bd3d4e5ecefa` (`d4bd7248621bd2c5419b7f3d9fdd9c37b4023124cec79a52b39b69fbe7e4cbf3`), image `cache.qs.al/library/postgres:16-alpine@sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e`, `--memory=256m --cpus=1`, bound `127.0.0.1:32784` -> `5432/tcp`, preflighted empty (`qa-l3-preflight.json`).
- **Go Gateway & Non-Mutating Frontend Bundle**:
  - Built `$WT/go-backend/cmd/api` (`-buildvcs=false`) into `/tmp/gi070-qa-l3-run-bd3d4e5ecefa/go-api`; ran in empty `/tmp` workdir with scrubbed env (`RBAC_AUTHZ_MODE=go_db`, `RBAC_ENFORCE_BUSINESS_API=true`, `RBAC_ENABLE=true`, `RETRIEVAL_MODE_READ_GATE_OPEN=true`, `RETRIEVAL_MODE_WRITE_GATE_OPEN=true`, `NEO4J_URI=bolt://127.0.0.1:1`, `PYTHON_BACKEND_BASE_URL=http://127.0.0.1:1`) on `127.0.0.1:43061`.
  - Executed `tsc -p tsconfig.app.json --noEmit --incremental false`, `tsc -p tsconfig.node.json --noEmit --incremental false`, and `vite build --outDir /tmp/gi070-qa-l3-run-bd3d4e5ecefa/dist` with `VITE_API_BASE_URL=same-origin` (`12858` modules transformed; confirmed `dist_parity_with_wt_dist: true` file-for-file SHA-256 parity while keeping `$WT/frontend/dist` untouched), served by an unmodified copy of `serve-dist.mjs` on `127.0.0.1:55075`.
- **Playwright Results (`qa-playwright-e2e.stdout`, `qa-e2e-results.json`)**: Exit **`0`**, **`6/6` passed (`5.9s`, `5934.425ms` JSON duration, `0` failed, `0` skipped, `0` flaky)**:
  1. `E2E-01 Real Login (040.01) + Authoritative GET + R1 DOM Isolation`: **passed** (`1.6s`) — real login (`admin_a@example.invalid`), redirected to `/admin/dashboard`, `/admin/config?tab=1` fetched `/api/v1/admin/config/retrieval` (without `mode`) + `/api/v1/admin/config/retrieval/mode` (`id=101, value='keyword', version=7`, no `description`), neither `SECRET_DESCRIPTION_PROBE_NEVER_IN_DOM` nor `NON_CANONICAL_PROBE_NEVER_IN_DOM` present in HTTP payloads or DOM.
  2. `E2E-02 Full-Page Reset & Other-Field Isolation (C06/C07)`: **passed** (`289ms`) — dirtied `问答模型`, drafted `'hybrid'` in `检索模式`, clicked `重置更改`, verified `已重置其他配置的未保存更改；检索模式独立保存`, `问答模型` reverted to `'synthetic-model'`, `RRF K` stayed `'60'`, `检索模式` draft `'hybrid'` preserved, `0` `PUT` requests sent.
  3. `E2E-03 Normal Explicit CAS Save (C02, v7 -> v8)`: **passed** (`184ms`) — clicked `保存检索模式`, real `PUT` returned `200`, `value='hybrid'`, `version=8`, `Cache-Control: no-store`, matching 32-hex trace header/JSON, UI updated to `hybrid (version 8)` and save button disabled.
  4. `E2E-04 Real Multi-Writer 409 VERSION_CONFLICT Recovery (C03, v8 -> v9 -> v10)`: **passed** (`602ms`) — `admin_b@example.invalid` updated via real HTTP `PUT` (`v8 -> v9`, `graph_hybrid`), Tab 1 stale `PUT` returned `409 VERSION_CONFLICT` + auto `GET` (`v9`), UI preserved local draft `'vector'` and blocked save until clicking `确认使用最新基线覆盖保存`, then saved `v9 -> v10` (`vector`).
  5. `E2E-05 Controlled UNKNOWN_COMMIT + Explicit Discard Draft Dialog (C05)`: **passed** (`517ms`) — single `PUT` intercepted via `page.route` to `503 UNKNOWN_COMMIT`, UI retained draft `'keyword'` + warning banner, clicked `丢弃本键草稿` -> confirmation modal `丢弃检索模式草稿` -> `确认丢弃本地草稿` -> fresh `GET` restored `vector (version 10)` while preserving `保存结果待核实`.
  6. `E2E-06 Real Multi-Tab Browser storage Event Session Switch (C09/R3)`: **passed** (`1.6s`) — drafted `'hybrid'` in Tab 1, logged in `admin_b` in Tab 2 and updated `localStorage.setItem('admin_token', tokenB)` -> cross-tab `StorageEvent` cleared Tab 1 draft and reloaded `vector (version 10)` under User B; removing `admin_token` in Tab 2 navigated Tab 1 to `/admin/login`.

## 3. Read-Only PG Audit Verification (`E2E-07`, `qa-pg-audit-summary.json`)

- `audit_verified: true`:
  - `public.admin_configs` row `101`: `category='retrieval'`, `key='mode'`, `value='vector'`, `version=10`, `updated_by=7`.
  - `public.admin_logs` (`action='update' AND resource='config' AND resource_id='101' AND status='success'`): exact **`3`** rows:
    1. `id=902`: `user_id=7`, `operator_id=7`, `trace_id="911d0ab13c64018df6d6ea1f850c8c06"`, `details={"category":"retrieval","key":"mode","version_before":7,"version_after":8}`
    2. `id=904`: `user_id=8`, `operator_id=8`, `trace_id="9aab7786073ba91763140cb5786379bb"`, `details={"category":"retrieval","key":"mode","version_before":8,"version_after":9}`
    3. `id=905`: `user_id=7`, `operator_id=7`, `trace_id="f50c60797f8b7ee1d3d95b58f5702a54"`, `details={"category":"retrieval","key":"mode","version_before":9,"version_after":10}`
  - All `3` rows have lowercase 32-hex `trace_id`, `tenant_id=null`, `ip_address=null`, `user_agent=null`, and strict 4-key `details` without free-text `value` or `description`.

## 4. Cleanup & QA Artifact Bindings

- **Post-Cleanup Absence (`qa-l3-post-cleanup.json`)**:
  - Container `gi070-qa-l3-pg-bd3d4e5ecefa` (`d4bd7248621bd2c5419b7f3d9fdd9c37b4023124cec79a52b39b69fbe7e4cbf3`): `container_absent: true` across both `name` and `id` queries (`0` `gi070` containers on host).
  - Go gateway PID `2633928` (`returncode: 0`, `absent: true`), `serve-dist.mjs` PID `2634024` (`returncode: -15`, `absent: true`), and `/tmp/gi070-qa-l3-run-bd3d4e5ecefa` (`tmp_root_absent: true`) all cleaned up.
- **`QA_MANIFEST.json`**: `2485` bytes, `14` entries, SHA-256 `f2ea8ac8e137af475f0664f13b04144c56cf0caed8ae0228be27d6640e80f966`.

## 5. Explicit Unverified & Acceptance Boundaries

- **Bounded Verdict**: `PASS_BOUNDED_STAGE3_L3_BROWSER_E2E` certifies ONLY Stage 3 live headless Chromium Playwright E2E (`E2E-01`..`E2E-06`) + read-only PG audit (`E2E-07`) against the isolated disposable loopback PG + Go + `serve-dist` stack in `$WT`.
- **UNVERIFIED / NOT_CLOSED**:
  - `E2E-05` `503 UNKNOWN_COMMIT` was simulated via a single `page.route` `PUT` interception (keeping PG at `v10`).
  - Neo4j (`bolt://127.0.0.1:1`), Milvus, live Python backend runtime (`http://127.0.0.1:1`), and §7.3 external C-AUTH/C-API/C-DATA/C-OPS production closure proofs (ingress proxy header/path ordering, production PostgreSQL role privileges, writer draining, rollback verification) remain **UNVERIFIED / NOT_CLOSED**.
  - Production `config.Load()` defaults remain fail-closed (`RetrievalModeReadGateOpen=false`, `RetrievalModeWriteGateOpen=false`); independent QA sign-off does not replace final `gi_nonauthor_reviewer` acceptance or main-branch merge admission.
