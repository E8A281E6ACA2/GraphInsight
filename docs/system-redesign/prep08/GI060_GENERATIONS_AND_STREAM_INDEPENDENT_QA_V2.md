# Stage 10 V2 Independent QA Re-Verification Report — `GI-WO-060.01`..`GI-WO-060.06`

- **Verdict**: `FAIL` (`FAIL_STAGE10_V2_BLOCKER_10D_02_HTTP_CANCEL_NOT_TERMINATED`)
- **Role**: Independent QA Subagent (`gi_independent_qa`)
- **Timestamp (UTC)**: `2026-11-22T19:58:40Z`
- **Isolated Target Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `142` `git status --porcelain=v1` entries)
- **V2 QA Evidence Directory (`$QA10V2`)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi060-qa-evidence-20261122-v2/`
- **V2 Cleanup Proof**: `$QA10V2/qa-cleanup-proof.json` (`398` B, SHA-256 `93c8c6be49a0c8bb09e8f468ebee7a223fc03a79d6cb8d6d43b5a037c3d404d7`, `ok: true`)
- **V2 QA Manifest**: `$QA10V2/QA_MANIFEST.json` (`2606` B, SHA-256 `4e025769d75fa8fee14fba8b901ed54d3a303b7e9da2b2f576ec7c516bae3176`, `15/15` verified entries)

---

## 1. Failure Finding Causing `FAIL` Verdict (`BLOCKER-10D-02` Residual on HTTP `:cancel`)

- **Required Acceptance Criterion**: Direct `POST /api/v1/docqa/generations/{id}:cancel` (and Python `cancel_generation`) with a revoked JWT / deactivated principal on an **untouched `'running'` generation** terminates the DB row to `state='failed', error_code='AUTHORIZATION_REVOKED'` + single `failed` event while returning `401 TOKEN_REVOKED`, and leaves an already-`'completed'` generation intact (`0` `23505`).
- **Observed Behavior on Live Compiled `-race` `cmd/api` + PG16 (`$QA10V2/qa-live-generations-probes.json`, `g4_revocation_permit_quarantine`)**:
  - Direct store-level Go `adminstore.Client.CancelGeneration` (`TestGenerationsAndStreamL2RealPG` Step 7) and Python `generation_service.cancel_generation` (`py_cancel_untouched_running_converged_state: "failed"`, `py_cancel_untouched_running_error_code: "AUTHORIZATION_REVOKED"`, `py_cancel_completed_inactive_preserved: "completed"`) **PASS**.
  - **HOWEVER**, live HTTP `POST /api/v1/docqa/generations/{gen_hcan_id}:cancel` with a revoked JWT (`auth_version` bumped `1 -> 2` in PG16 while `gen_hcan_id` is an untouched `'running'` generation) returned `401 TOKEN_REVOKED` (`http_cancel_untouched_status: 401`, `http_cancel_untouched_error_code: "TOKEN_REVOKED"`) **WITHOUT terminating the DB row**:
    - `"http_cancel_untouched_db_state_after": "running"`
    - `"http_cancel_untouched_db_error_code_after": null`
    - `"http_cancel_untouched_terminal_events_after": 0`
  - **Root Cause**: `handlers.go:149` wraps `/api/v1/docqa/generations/` in `guard.wrap("qa:ask", ...)` (`authz_middleware.go:74 -> 253 -> 258`), and `generations_native.go:356` also calls `resolveLiveCaller` before routing `:cancel`. Both reject `401 TOKEN_REVOKED` before `genStore.CancelGeneration` (`generations_native.go:376`) executes, leaving the untouched `'running'` generation non-terminal (the exact HTTP-edge gap noted in `GI060_GENERATIONS_AND_STREAM_INDEPENDENT_REVIEW.md:90`).

---

## 2. Authoritative Input Bindings, V1 Immutability & V2 Integrity

- **V2 Manifest & Delta (`integrity-verification.json`)**: `36/36` V2 author manifest checks passed (`Author Delivery V2` `12303` B `2d69a15b2cfacbbe887c868a1a352a04be007142883babc1a43802ad3af467f3`; `Author Manifest V2` `12780` B `babc2d5de6e484d28286e297c344b8b68f6797028eecd901b513483db4b1580f`; `Contract V3` `27435` B `ae1b53b4...`; `Review V3` `4067` B `fbd32590...`).
- **Exact File Scope**: `$WT10` vs `$WT9` delta is `16/16` files (`7` updated in V2 + `9` unchanged Stage 10 files); `9/9` Stage 2–4 frozen files identical (`$WT9 == $WT10`, incl. `identity-client-offline.test.cjs`); `7`-route Python internal inventory untouched; V1 artifacts (`GI060_..._DELIVERY.md`, `GI060_..._QA.md`, `gi060-*-20261122/`) verified unmodified; main repo `go-backend/`/`backend/`/`frontend/` = `0` dirty entries.

---

## 3. All Other V2 Checks Verified Passing Post-Edit

- **`BLOCKER-10D-01` Closed (`G4`, `G6`)**: Live `-race` `cmd/api` SSE mid-stream revocation emitted ONLY persisted `sse_cutoff_events: ["started", "text_delta", "failed"]` with monotonic `sse_cutoff_ids: [1, 2, 3]`, `error_code: "AUTHORIZATION_REVOKED"` (zero synthetic `event: error`), matching DB `docqa_stream_events`; `TestGenerationSSERevocationEmitsPersistedFailedNotSyntheticError` passed under `-race` (covering writer-loop mid-queue cutoff & DB termination error fail-closed).
- **`ADV-10D-01` & `ADV-10D-02` Closed**: `generations_l2_realpg_test.go` index DDL updated to `(generation_id, quarantined, seq)`; `ComputeGenerationRequestFingerprint` (`SetEscapeHTML(false)`) matches Python `compute_request_fingerprint` on `"a < b & c > d"` (`ee34659d3b63bfa7463dece06fc213c38470b67a5775c464a182d1f65386e093`).
- **Offline Regression & Guards**:
  - `go test -v -race -count=1 ./...` (`qa-go-test-race-offline.log`): `8` ok, `4` `[no test files]`, `352` top-level / `1112` total `PASS`, `21` `SKIP` (`9` Real-PG L2 run below + `12` `TestP6*`), `0` fail, `0` `WARNING: DATA RACE`.
  - Frontend (`qa-frontend-offline-and-tsc.log`): `20/20` (`identity-client-offline` `11/11`, `retrieval-mode-cas-offline` `5/5`, `generation-epoch-offline` `4/4`) + triple `tsc --noEmit --incremental false` (`0/0/0`), `.tsbuildinfo` untouched.
  - Python (`qa-python-offline-units-and-smoke.log`, `qa-python-stage10-ast-selfcheck.log`, `qa-python-unified-boundary-guards.log`): `run_migration_rollback_smoke.py` `14/14`, all `13` unit scripts `EXIT=0`, AST selfcheck `files=6 test_files=3 db_findings=0 real_findings=0 port_findings=0`, unified boundary guards `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`).
- **Disposable PG16 Part A (`qa-pg16-migrations-and-constraints.log`, `qa-l2-real-pg-all9.log`)**: Full 6-migration cycle + `m5a_schema_check.py chunk_revisions` + reverse rollback + re-migrate passed (`PG16_V2_MIGRATIONS_OK`); ALL `9/9` Real-PG Go `-race` L2 tests (`TestAuthVersionL2RealPG`..`TestGenerationsAndStreamL2RealPG`) **`PASS=9 SKIP=0 FAIL=0`**, `0` `DATA RACE`.
- **Live Probes `G1`–`G6` (`qa-live-generations-probes.json`, `qa-go-gateway.stderr` = `0` B, `GW_EXIT=0`, `0` `DATA RACE`)**: `G1` (`201/200/409/regenerate/400 SCOPE_INVALID/401`), `G2` (`[401,400,403,404,400]`, SSE `[3,4,5,6]`, `410`, `500 STREAM_INTEGRITY_ERROR`, `STREAM_PERSIST_FAILED`), `G3` (`NO_PROGRESS_TIMEOUT`, `DEADLINE_EXCEEDED`, `GENERATION_LOST`, barrier `1` terminal), `G5` (`ADV-9D-01` `0` leaked pins), `G6` (`generation-epoch` + slow-client/revocation `-race`).

---

## 4. Explicit `NOT_PROVED` Perimeter (§6)

1. Live external LLM vendor streaming API calls and un-deliverable OS TCP kernel socket bytes flushed prior to `SenderPermit` / `Write()` cutoff (`§A4`).
2. Formally signed `C-CAP` (`N-030.02`: frozen `T_auth`, slow-client buffer limit `B`, `no_progress` / `absolute_deadline` / retention windows & clock tolerance) owner receipts.
3. `GI-WO-070.02` (business audit fail-closed + trace continuity) and live Chromium Playwright UI E2E for Stage 10 stream UI.
4. Offline-skipped `TestP6*` (`12` tests), pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production acceptance.

---

## 5. Hygiene & Post-Cleanup Proof

- `$QA10V2/qa-cleanup-proof.json` (`398` B, SHA-256 `93c8c6be49a0c8bb09e8f468ebee7a223fc03a79d6cb8d6d43b5a037c3d404d7`) verified `ok: true` (`0` `gi0*` containers/networks, `0` `/tmp/gi060*`, `0` lingering procs, `0` secret findings, `16/16` Stage 10 + `9/9` frozen + V1 artifacts intact).
- `$QA10V2/QA_MANIFEST.json` (`2606` B, SHA-256 `4e025769d75fa8fee14fba8b901ed54d3a303b7e9da2b2f576ec7c516bae3176`) verified `15/15` entries.
