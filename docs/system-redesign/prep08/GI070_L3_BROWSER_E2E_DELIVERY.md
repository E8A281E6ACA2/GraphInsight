# GI-WO-070.01 Stage 3 Live Headless Browser Playwright E2E Delivery (`GI-WO-040.01` + `GI-WO-070.01`)

- **Date (UTC)**: 2026-11-22
- **Author / Operator Identity**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Detached Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (`HEAD` detached at `5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Evidence Directory**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-l3-e2e-author-evidence-20261122`
- **Author Evidence Manifest**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-l3-e2e-author-evidence-20261122/MANIFEST.json` (`15` entries, `3699` bytes, SHA-256 `ae62420d8825e7f266ce74acc2068b6879b375907d90f4b9782c09859832dc70`)

## 1. Scope, Files Added & Product Code Immutability

- **Product Code Changes**: **None** (`0` Go/TypeScript product source files in `$WT` were modified after Stage 2 Repair Loop 1; all `6` live browser E2E scenarios and `E2E-07` PG audit verification passed against the unmodified Stage 2 Go gateway + Vite frontend bundle).
- **Files Added in `$WT/frontend/tests/e2e/`**:
  - `frontend/tests/e2e/playwright.gi070.config.ts` (`723` bytes, SHA-256 `f07f143b59a53839bce5e91aa340e865618bda4749eb64092849cf7ddac7c263`): `workers: 1`, `retries: 0`, `timeout: 90_000`, `expect.timeout: 15_000`, `trace: 'off'`, `video: 'off'`, `screenshot: 'only-on-failure'`, `Desktop Chrome`, `no webServer`.
  - `frontend/tests/e2e/retrieval-mode-cas.spec.ts` (`14894` bytes, SHA-256 `045e649b6fc20f18eddacf310075d7f47301e08bd1e9cb63dc79bdb7d4b68ddb`): `test.describe.serial` executing `E2E-01`..`E2E-06` in a real Chromium browser context.
- **Note on `E2E-02` Field Selection**:
  - In `ConfigPage.tsx:1844-1851`, the `RRF K` field has a pre-existing `onBlur={() => handleSaveField('retrieval', 'rrf_k', 'retrieval_rrf_k')}` auto-save handler. Without modifying `ConfigPage.tsx`, `E2E-02` exercises the `问答模型` clear button (`#model-strategy button` index `1`, which uses `onMouseDown={(event) => event.preventDefault()}` + `handleFormChange('ai_service_model', '')` without triggering `onBlur`) to put `'synthetic-model'` into `dirtyFields`, changes `检索模式` `<select>` to `'hybrid'`, clicks `重置更改`, asserts `已重置其他配置的未保存更改；检索模式独立保存`, confirms `问答模型` reverted to `'synthetic-model'`, `RRF K` stayed `'60'`, `检索模式` remained `'hybrid'`, and `0` `PUT` requests were emitted to either `/api/v1/admin/config/retrieval/mode` or `/api/v1/admin/config/ai_service/model`.

## 2. Isolated Disposable Stack & Runner (`run_l3_e2e.py`)

- Runner script: `run_l3_e2e.py` (`21696` bytes, SHA-256 `e9cbe3ad5493f443d8130be63cf78e73900cd2ea4bd642e26bc1a31024e21e75`)
- **Disposable PostgreSQL Container**: `gi070-l3-pg-1f2b3268a416` (`5fc4f6d74170c614855a80742a11561fd737eed8f09681c16156e7a80796aa56`), image `cache.qs.al/library/postgres:16-alpine@sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e`, `--memory=256m --cpus=1`, ephemeral loopback port and in-memory-only password/JWT secret.
- Seeded schema matching `backend/admin/models.py`, `users.go`, `config_global_authz.go`, and `retrieval_mode_cas.go`: `admin_users` (`id=7` `admin_a@example.invalid`, `id=8` `admin_b@example.invalid`, ephemeral in-memory bcrypt hashes), `admin_roles`, `admin_permissions`, `admin_role_permissions`, `admin_user_role_bindings`, `admin_configs` (`101` `'retrieval'/'mode'` `'keyword'` v7 with `'SECRET_DESCRIPTION_PROBE_NEVER_IN_DOM'`, `102` `'retrieval'/'rrf_k'` `'60'`, `103` `' Retrieval '/' Mode '` `'vector'` with `'NON_CANONICAL_PROBE_NEVER_IN_DOM'`, `104` `'ai_service'/'model'` `'synthetic-model'`), and `admin_logs` (`900` seed row).
- Compiled `$WT/go-backend/cmd/api` with `-buildvcs=false` to `/tmp/gi070-l3-run-<nonce>/go-api` and ran with empty `/tmp` working dir, scrubbed environment (`RBAC_AUTHZ_MODE=go_db`, `RBAC_ENFORCE_BUSINESS_API=true`, `RBAC_ENABLE=true`, `RETRIEVAL_MODE_READ_GATE_OPEN=true`, `RETRIEVAL_MODE_WRITE_GATE_OPEN=true`, `NEO4J_URI=bolt://127.0.0.1:1`, `PYTHON_BACKEND_BASE_URL=http://127.0.0.1:1`), verified `/health` HTTP `200`.
- Built `$WT/frontend` with `VITE_API_BASE_URL=same-origin` (`✓ 12858 modules transformed.`, `✓ built in 11.56s`, `frontend-build.stdout` `3102` bytes, SHA-256 `07f13de8c829d008631b534631819a4d27fdbb9058ec41849b4f4a80c5fb3320`) and served via `node scripts/serve-dist.mjs` proxying `/api/*` to the Go gateway.

## 3. Exact Playwright (`E2E-01`..`E2E-06`) & PG Audit (`E2E-07`) Outcomes

- **Playwright Run**: `/home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node ./node_modules/@playwright/test/cli.js test -c tests/e2e/playwright.gi070.config.ts` (`PLAYWRIGHT_BROWSERS_PATH=/home/yuanhuan/.cache/graphinsight-playwright-browsers`)
  - Exit: `0` (`6 passed`, `0 failed`, `0 skipped`, `5.8s`, `e2e-results.json` `duration: 5827.85ms`, `9490` bytes, SHA-256 `11ed701408c74022b54c1cde076ac134d4c86e6b0041b5a8c4a98af64dd4e2ac`)
  - `E2E-01 Real Login (040.01) + Authoritative GET + R1 DOM Isolation`: **passed** (`1506ms`) — real `/admin/login` as `admin_a@example.invalid`, `/admin/config?tab=1` verified `GET /api/v1/admin/config/retrieval` omitted `"mode"` and both `"SECRET_DESCRIPTION_PROBE_NEVER_IN_DOM"` and `"NON_CANONICAL_PROBE_NEVER_IN_DOM"` were absent from API payloads and `document.body.innerText`; UI displayed `当前已保存设置：keyword (version 7) · 仅展示持久化设置，不承诺运行态已生效`.
  - `E2E-02 Full-Page Reset & Other-Field Isolation (C06/C07)`: **passed** (`298ms`) — cleared `问答模型` (`synthetic-model` -> `''`), set `检索模式` draft to `'hybrid'`, clicked `重置更改`, verified `已重置其他配置的未保存更改；检索模式独立保存`, `问答模型` reverted to `'synthetic-model'`, `RRF K` remained `'60'`, `检索模式` stayed `'hybrid'`, and `0` `PUT` requests sent.
  - `E2E-03 Normal Explicit CAS Save (C02, v7 -> v8)`: **passed** (`140ms`) — clicked `保存检索模式`, verified real `PUT /api/v1/admin/config/retrieval/mode` payload `{value:'hybrid',expected_version:7}`, HTTP `200`, `Cache-Control` `no-store`, matching 32-hex `X-Trace-Id` & JSON `trace_id`, `data={id:101,value:'hybrid',version:8}` (no `description`), UI `当前已保存设置：hybrid (version 8)`, and `保存检索模式` disabled afterward.
  - `E2E-04 Real Multi-Writer 409 VERSION_CONFLICT Recovery (C03, v8 -> v9 -> v10)`: **passed** (`617ms`) — refreshed (`v8`), drafted `'vector'`, `admin_b@example.invalid` updated via real HTTP `PUT` (`v8 -> v9`, `graph_hybrid`), Tab 1 `PUT` returned `409 VERSION_CONFLICT` + auto `GET` (`v9`), UI displayed `配置版本已变更：当前权威值 graph_hybrid (v9)，本地草稿 vector。` preserving `'vector'` with `保存检索模式` disabled until clicking `确认使用最新基线覆盖保存`, then saved `v9 -> v10` (`vector`).
  - `E2E-05 Controlled UNKNOWN_COMMIT + Explicit Discard Draft Dialog (C05)`: **passed** (`490ms`) — refreshed (`v10`), drafted `'keyword'`, single `PUT` intercepted via `page.route` to `503 UNKNOWN_COMMIT`, UI displayed `保存结果待核实（上次保存结果未能核实，草稿已保留；可先刷新查看当前设置，确认后才可另发新命令）`, clicked `丢弃本键草稿` -> dialog `丢弃检索模式草稿` -> `仅丢弃本地草稿，不代表上次保存失败或成功` -> `确认丢弃本地草稿`, fresh real `GET` restored `vector (version 10)` while preserving the `保存结果待核实` warning.
  - `E2E-06 Real Multi-Tab Browser storage Event Session Switch (C09/R3)`: **passed** (`1538ms`) — refreshed (`v10`), drafted `'hybrid'` in Tab 1, opened Tab 2 on `/admin/config?tab=1`, obtained real `admin_b` JWT via `POST /api/v1/admin/auth/login`, wrote `localStorage.setItem('admin_token', tokenB)` in Tab 2 -> genuine cross-tab `StorageEvent` cleared Tab 1's `'hybrid'` draft and reloaded `vector (version 10)` under User B; then `localStorage.removeItem('admin_token')` in Tab 2 navigated Tab 1 to `/admin/login`.
- **`E2E-07` Read-Only PG Audit Verification (`pg-audit-summary.json`, `1439` bytes, SHA-256 `d0b9ba1986be121b1de28a99e6a02eee82ee9b7b91df4f9b46cd6e2963a8509e`)**:
  - Verified (`audit_verified: true`): `admin_configs` row `101` final state is `value='vector'`, `version=10`, `updated_by=7`; `admin_logs` has exact `3` `action='update', resource='config', resource_id='101', status='success'` rows:
    1. `id=902`: `user_id=7`, `operator_id=7`, `7 -> 8`, `trace_id=0a2a88f9c6e68465195a63728137fb2b`
    2. `id=904`: `user_id=8`, `operator_id=8`, `8 -> 9`, `trace_id=b83c72e6c1b462b2ee2a6c3762913321`
    3. `id=905`: `user_id=7`, `operator_id=7`, `9 -> 10`, `trace_id=28267fe5b6b1b64d852b3cdd2d44813f`
  - All `3` rows have 32-hex lowercase `trace_id`, `tenant_id=null`, `ip_address=null`, `user_agent=null`, and `details` JSON strictly equal to `{category, key, version_before, version_after}` (zero `value`/`description`).

## 4. Cleanup, Secret Scan & Isolation Verification

- Preflight check (`l3-pg-preflight.json`, `341` bytes, SHA-256 `c368abe82e82ecce4dea71e9ca5439cc864b2e0df12e2b8f66459e838aeccc8c`): `exit: 0`, `stdout: ""`.
- Post-cleanup absence proof (`l3-pg-post-cleanup.json`, `1364` bytes, SHA-256 `46f8f06b8b0ec7251ca8a67e622d35a48fd338b00dcf1721c01f9a0801b20bf8`):
  - Container `gi070-l3-pg-1f2b3268a416` / `5fc4f6d74170c614855a80742a11561fd737eed8f09681c16156e7a80796aa56` removed (`container_absent: true` across both `name=^/...$` and `id=...` queries).
  - Go gateway child PID `2605871` (`returncode: 0`, `absent: true`) and `serve-dist.mjs` child PID `2605881` (`returncode: -15`, `absent: true`) both terminated and absent.
  - Ephemeral `/tmp/gi070-l3-run-*` removed (`tmp_root_absent: true`).
- Secret-leak scan across all archived files in `$EV3_DIR`: `0` matches for ephemeral PG/user/JWT secrets or Bearer tokens.
- Main repository (`go-backend/`, `backend/`, `frontend/`), `.claude/worktrees/agent-*` source worktrees, and Stage 2 `gi070-l2-l3-author-evidence-20261122/MANIFEST.json` (`59afc48d5cbf714657484fd20737c8cbe04c6b94eaf3c8b3331e82d6e793c359`) remain completely unmodified.
- **Unverified Boundaries Retained**: `E2E-05` `UNKNOWN_COMMIT` was simulated on one `PUT` via `page.route` (keeping PG at `v10`); Neo4j (`bolt://127.0.0.1:1`), Milvus, Python backend (`http://127.0.0.1:1`), and §7.3 production deployment closure remain unverified/open.
