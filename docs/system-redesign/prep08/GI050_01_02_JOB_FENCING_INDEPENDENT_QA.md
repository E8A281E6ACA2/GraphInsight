# Stage 7 Step 7C Independent QA Report — GI-WO-050.01 + GI-WO-050.02 (Job/Target Fencing & Recovery)

- **QA Verdict**: **`FAIL`** (specifically **`FAIL_STAGE7_UNIFIED_GUARD_REGRESSION`** — Stage 7 introduced a regression in `tests/run_unified_boundary_guards.py` `CASE runtime_config_boundary`; all Stage 7 functional, fencing, PG16 migration, Go `-race` offline & L2 Real-PG, AST selfcheck, frontend offline/`tsc`, and live `J1`–`J6` probes passed)
- **Target Worktree (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (detached `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` git status entries)
- **Evidence Directory**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-01-02-qa-evidence-20261122/`
- **QA Manifest**: [`QA_MANIFEST.json`](/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-01-02-qa-evidence-20261122/QA_MANIFEST.json) (`15` entries, `2315` bytes, SHA-256 `c930119e032c0cd1f1514a63bb9035f0c05367443ba2791bdef4f3ff89e64d65`)
- **Cleanup Proof**: [`qa-cleanup-proof.json`](/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-01-02-qa-evidence-20261122/qa-cleanup-proof.json) (`500` bytes, SHA-256 `11bd4daacfd0c60d8ed960699a574d27a08e25141652a44fbfd476c7c60374ca`, `ok: true`)

---

## 1. Blocking QA Finding (Regression in `$WT7`)

- **Guard Regression (`CASE runtime_config_boundary`)**:
  - `tests/run_unified_boundary_guards.py` inside `$WT7` failed `2/30` (`SUMMARY total=30 failed=2`, `qa-python-unified-boundary-guards.log`):
    1. `CASE migration_cleanup`: pre-existing baseline failure on `check_test_stack_reindex.py` & `check_test_stack_services.py` (reproduced identically on `main HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `qa-main-head-migration-cleanup-guard.log`).
    2. **`CASE runtime_config_boundary` (NEW Stage 7 Regression, `exit=1`)**: `tests/check_runtime_config_boundary_unit.py:85` failed with `AssertionError: job_service should delegate runnable execution to job runtime` (`_assert("from services.job_runtime import execute_job" in job_source, ...)`).
  - **Root Cause**: `$WT7/backend/admin/services/job_service.py` line 22 combined the two `$WT6` import statements (`from services.job_runtime import execute_job` and `from services.job_runtime import JobAuthorizationRevokedError`) into `from services.job_runtime import JobAuthorizationRevokedError, execute_job`, breaking the literal substring boundary assertion.
  - **Baseline Parity Confirmation (`qa-runtime-config-boundary-comparison.log`)**: `tests/check_runtime_config_boundary_unit.py` passed on `main HEAD` (`RUNTIME_CONFIG_BOUNDARY_UNIT_OK`, `MAIN_EXIT=0`) and failed on `$WT7` (`WT7_EXIT=1`). Author evidence (`ov7_python_offline_suite.log` / `MANIFEST.json`) did not run `run_unified_boundary_guards.py` or `check_runtime_config_boundary_unit.py`.

---

## 2. Host Preflight, Author Bindings & Integrity Verification

### 2.1 Host Preflight & Teardown Hygiene Proof

| Check Artifact | Verified Result |
|---|---|
| `qa-host-preflight.json` | `ok: true` — `docker_gi0: []`, `lingering_processes: []`, `tmp_gi050_leftovers: []` |
| `qa-cleanup-proof.json` | `ok: true` — `docker_ps_filter_gi0: []`, `lingering_processes: []`, `tmp_gi050_leftovers: []`, `gateway_stderr_bytes: 0`, `race_warnings_found: []`, `post_qa_wt7_stage7_files_checked: 16`, `post_qa_wt7_stage7_failures: []`, `post_qa_frozen_files_checked: 9`, `post_qa_frozen_failures: []`, `secret_scan_hits: []` |

### 2.2 Authoritative Bindings (`integrity-verification.json`)

| Artifact | Bytes | SHA-256 | Match |
|---|---:|---|---|
| Contract V2 (`GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_V2_20261122.md`) | `31706` | `9c7923fcf1166370de5018ded8c4d6943eb31ad38b7f0b5be22436d9466282c9` | `true` |
| Pre-Code Review V2 (`GI_WO_050_01_02_JOB_FENCING_CONTRACT_REVIEW_V2_20261122.md`) | `11540` | `24299f21c3ec36cd78b4329e750051b6cc6817ec712a2638bf4d69e6f0a9d4ad` | `true` |
| Author Delivery (`GI050_01_02_JOB_FENCING_IMPLEMENTATION_DELIVERY.md`) | `7711` | `8325bf3aee291829900fca27764fdf5e3315248dc4ec0cd1fbced13d5cc7d755` | `true` |
| Author Manifest (`gi050-01-02-author-evidence-20261122/MANIFEST.json`) | `13821` | `f793518a97d87ee5f800b8d00dbe2d2c956ffb085c4f6df1cbc97692063dec08` | `true` |

- `manifest_entry_checks`: `27/27` (`16` Stage 7 deliverables + `2` contract/review bindings + `9` author logs + frozen parity) matched `ok: true`; `$WT7` vs `$WT6` delta matched exact `16` Stage 7 files (`16/16` re-verified post-QA).
- Git isolation (unchanged pre-QA and post-QA): `$WT7` (`107`), `$WT6` (`98`), `$WT5` (`88`), `$WT4` (`52`), `$WT3` (`38`), main repo `go-backend/`/`backend/`/`frontend/` clean (`""`).

### 2.3 Stage 2–4 Frozen Overlay Parity (`9/9` Identical between `$WT6` and `$WT7`)

| File | Bytes | SHA-256 | Identical to `$WT6` |
|---|---:|---|---|
| `go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | `true` |
| `go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | `true` |
| `go-backend/internal/adminstore/retrieval_mode_cas.go` | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | `true` |
| `go-backend/internal/httpserver/retrieval_mode_input.go` | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | `true` |
| `go-backend/internal/adminstore/client_test.go` | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | `true` |
| `frontend/tests/identity-client-offline.test.cjs` | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | `true` |
| `go-backend/internal/httpserver/admin_identity_contract_test.go` | `14470` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | `true` |
| `go-backend/internal/adminstore/configs.go` | `18326` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | `true` |
| `go-backend/internal/adminstore/rbac_seed.go` | `5919` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` | `true` |

---

## 3. Offline Verification Suites (`$WT7`)

| Suite | Result | Details & Evidence File |
|---|---|---|
| Go `-race` offline suite (`go test -v -race -count=1 ./...`) | **PASS** (`0` fail) | `qa-go-test-race-offline.log`: `8/8` test packages `ok` (`adminstore` `3.468s`, `config` `1.023s`, `contract` `1.026s`, `graph` `1.023s`, `httpserver` `13.278s`, `orchestrator` `1.113s`, `proxy` `1.026s`, `scope` `1.036s`; `4` `[no test files]`). `340` top-level `PASS` + `760` subtest `PASS` = `1100` `PASS`, `17` `SKIP` (`12` `TestP6*`, `5` DSN-gated L2 Real-PG tests), `0` `FAIL`. |
| Python migration rollback smoke | **PASS** (`12/12`) | `qa-python-offline-units-and-smoke.log`: `tests/run_migration_rollback_smoke.py` `SUMMARY total=12 failed=0`, including `MIGRATE_JOB_FENCING_EPOCH_ROLLBACK_UNIT_OK` (`3.9s`). |
| Python Stage 7 & regression units | **PASS** (`7/7` exit `0`) | `qa-python-offline-units-and-smoke.log`: `check_job_worker_unit.py`, `check_job_fencing_unit.py`, `check_internal_delegation_unit.py`, `check_document_registry_tombstone_unit.py`, `check_python_internal_route_inventory_unit.py`, `check_m5_build_graph_revision.py` (`passed=23 failed=0`), `check_m5_wave3_handoff.py`. |
| Unified Python boundary guards | **FAIL (`28/30`)** | `qa-python-unified-boundary-guards.log`: `SUMMARY total=30 failed=2`. Failed on baseline `migration_cleanup` (`qa-main-head-migration-cleanup-guard.log`) AND new Stage 7 regression **`runtime_config_boundary`** (`qa-runtime-config-boundary-comparison.log`). |
| Stage 7 Python AST guard selfcheck | **PASS** | `qa-python-stage7-ast-selfcheck.log`: `STAGE7_PY_AST_SELFCHECK files=9 test_files=4 db_findings=0 real_findings=0 port_findings=0`. |
| Frontend offline tests & `tsc` | **PASS** (`0` fail) | `qa-frontend-offline-and-tsc.log`: `identity-client-offline.test.cjs` `11/11`, `retrieval-mode-cas-offline.test.cjs` `5/5`, `tsc -p tsconfig.{json,app.json,node.json} --noEmit --incremental false` all exit `0`; `node_modules/.tmp/tsconfig.*.tsbuildinfo` mtimes untouched (`Nov 22 16:35`). |

---

## 4. Disposable PG16 Migrations & Real-PG Go L2 `-race` Suites

### 4.1 PG16 Migration & Rollback Cycles (`qa-pg16-migrations-cycle.log`)

Executed against disposable PG16 (`gi050-qa-pg-<suffix>`, removed post-run):
- Completed full `migrate --dry-run` -> `migrate` -> idempotent `migrate` -> `rollback --dry-run` -> `rollback` -> idempotent `rollback` -> re-`migrate` cycles across all 4 scripts (`migrate_add_auth_version.py`, `migrate_add_job_auth_version.py`, `migrate_document_upload_staging.py`, `migrate_job_fencing_epoch.py`).
- Verified `CHECK_0_FENCING_INDEXES_ON_ADMIN_JOBS_OK count=1` (zero secondary indexes on `claim_epoch`, `run_round`, `version`, `cancel_requested`) and `RAW_SQL_INSERT_DEFAULTS_OK id=2 defaults=(0, 1, 1, False)`.
- Verified `SQLSTATE 23514` constraint rejections: `chk_admin_jobs_claim_epoch_non_negative`, `chk_admin_jobs_run_round_positive`, `chk_admin_jobs_version_positive`, `chk_admin_job_targets_state`, `chk_admin_job_targets_claim_epoch_non_negative`, `chk_admin_job_targets_attempt_non_negative`, plus `SQLSTATE 23505` on `uq_admin_job_targets_job_doc`.

### 4.2 Real-PG Go `-race` L2 Suites (`qa-l2-real-pg-all5.log`)

All 5 Real-PG L2 tests ran against clean per-suite PG16 DBs with `SKIP=0`, `FAIL=0`:
- `TestJobFencingL2RealPG`: **PASS** (`0.25s`, `EC_1=0`)
- `TestDocumentLifecycleL2RealPG`: **PASS** (`3.40s`, `EC_2=0`)
- `TestInternalDelegationL2RealPG`: **PASS** (`0.17s`, `EC_3=0`)
- `TestAuthVersionL2RealPG`: **PASS** (`7/7` subtests, `23.20s`, `EC_4=0`)
- `TestRetrievalModeL2RealPG`: **PASS** (`2/2` subtests, `0.27s`, `EC_5=0`)

---

## 5. Live `-race` Go Gateway + Python `JobService` + PG16 Adversarial Probes (`J1`–`J6`)

Topology (`qa-live-job-fencing-probes.json`): live `env -i` compiled `-race` Go gateway (`127.0.0.1:55013`, `qa-go-gateway.stderr` = `0` bytes / zero `DATA RACE`) <-> live Python `JobService` <-> disposable PG16 (`127.0.0.1:47329`, removed post-run).

| Probe Group | Result | Observed Assertions |
|---|---|---|
| **`J1_barrier_claim_reclaim_and_stale_fence`** | `ok: true` | Barrier claim yielded strictly `1` job winner (`qa-W1`, `epoch=1`) and `1` target winner (`qa-W2`, `epoch=1`); expiry reclaim kept `claim_epoch=1`; `W2` reclaim bumped job & target to `claim_epoch=2`; stale `W1` `renew_job_lease`, `renew_job_target_lease`, `finish_job_fenced`, and `finish_job_target_fenced` (`epoch=1`) all returned `False` (`0` mutations to `W2`). |
| **`J2_pg_clock_boundary_and_heartbeat_exit`** | `ok: true` | Valid `P < L` `renew_job_lease` returned `True` (`reclaim_skipped_while_valid: 0`); exact boundary `P >= L` returned `False`, `_heartbeat_loop` exited cleanly and set `lease_lost_event`; `reclaim` preserved epoch -> next claim `epoch=2`; stale `finish_job_fenced`/`fail_job_fenced` affected `0` rows. |
| **`J3_timeout_isolation_and_legitimate_timeout`** | `ok: true` | Case A: delayed `W1/e1` after timeout + lease expiry vs `W2/e2` reclaim & finish returned `case_a_stale_fail_fenced_returned: [false]` and left parent `["succeeded", 2]`. Case B: legitimate `P < L` `JobExecutionTimeoutError` SQL CAS transitioned job cleanly to `failed`. |
| **`J4_batch_retry_max_cancel_and_auth_revoke`** | `ok: true` | Selective `:retry` (`target_doc_ids:["doc-b"]`) returned `200`, `["pending", 2, 1, 4]`, `doc-a` untouched `succeeded`, `doc-b` `pending` (`claim_epoch=1` -> `2` on claim); `(R+1)`th retry returned `400 JOB_MAX_RETRIES_REACHED` (`max_retries_counters_unchanged: true`); duplicate `:cancel` returned `[200, 200]`; PG `auth_version` bump revoked live Python checkpoint via `/api/v1/internal/delegation/verify` (`auth_revoke_exec_calls: 0`, `status: "failed"`, `TOKEN_REVOKED`). |
| **`J5_empty_doc_ids_dedup_mixed_and_reindex_reset`** | `ok: true` | Explicit `doc_ids: []` / `[" "]` / `null` on `/api/graph/build` & `/api/v1/admin/jobs/build-graph` returned `6x 400` (`INVALID_BODY` / `EMPTY_DOC_IDS_NOT_ALLOWED`, `0` DB rows); omitted `doc_ids` returned `201`; duplicates `["d2","d1","d2"]` deduplicated into `["d1","d2"]`; `{A=succeeded, B=failed, C=cancelled}` aggregated `status="failed", outcome="partial_success"`; `add_job_targets` expansion rejected; cancelled `reindex_chunks` reset cleared `cancel_requested=false` with monotonic `claim_epoch=3, run_round=2, version=3`. |
| **`J6_check_jobs_api_live_smoke`** | `ok: true` | `check_jobs_api.py` against live `-race` Go gateway exited `0` (`JOBS_API_SMOKE_OK`, `CREATE_JOB status=201`, `LIST_JOB status=200`, `GET_JOB status=200`, `CANCEL_JOB status=200`, `RETRY_JOB status=400`). |

---

## 6. QA Evidence Manifest (`15/15` Verified on Disk)

| File | Bytes | SHA-256 |
|---|---:|---|
| `integrity-verification.json` | `18778` | `9aefb468ea3317c8f19400caa4bf659890a6b9da2190041343eedd8951c1f75c` |
| `qa-cleanup-proof.json` | `500` | `11bd4daacfd0c60d8ed960699a574d27a08e25141652a44fbfd476c7c60374ca` |
| `qa-frontend-offline-and-tsc.log` | `4849` | `ac2afa898bfc3ec4d823d4ccad5aa59d8edf14399e2a8eb475a6989e02fc6993` |
| `qa-go-gateway.stderr` | `0` | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |
| `qa-go-gateway.stdout` | `10621` | `2866cc89949a7e95780ba0c7f93d726f55e50480313a2b1f71fe4a07d9be6655` |
| `qa-go-test-race-offline.log` | `193898` | `327354164350adec01153c0e2c39c074bbb8708989b2b8d9a5ee2dc47b908de0` |
| `qa-host-preflight.json` | `95` | `d95b185ef34ab0b534102055cbe4b6c1d9d5bc87f03df570a015ab6c34c586b5` |
| `qa-l2-real-pg-all5.log` | `2632` | `fc7e8710048a7bf83d2fce3f7067f145c20d505dda5065f539c15d6191396734` |
| `qa-live-job-fencing-probes.json` | `2762` | `94d9c96fdd0b28e1d1f58839f387407b3992522cc66fa7556d715aa935516622` |
| `qa-main-head-migration-cleanup-guard.log` | `1506` | `8985f244f270e7f2024848360e254c7af79d8c9b53698546e39d660ffb162ff8` |
| `qa-pg16-migrations-cycle.log` | `23418` | `dcbab7c173d757c88cd77e1a728c654b8bb8fc388aaa45e4c87cc1ac28342ba2` |
| `qa-python-offline-units-and-smoke.log` | `35538` | `bc25b20ee8927d0ad63a1d50c61091f74226b6babe1779663d6e654951c8e8ea` |
| `qa-python-stage7-ast-selfcheck.log` | `91` | `4b943ceaec8bc7a5245ed0fb919f330e3bd1d2290bb082832d5c7b59bc176dee` |
| `qa-python-unified-boundary-guards.log` | `77298` | `535007e616b1ccc79fd41e1cd6e5cfc1ffd4598f55cb22d0aa6f584abe6da298` |
| `qa-runtime-config-boundary-comparison.log` | `1004` | `5fefef8ad3af1585c8b30cafd89e92d4b2f6e8710b060a811c7b2bfaa206e1da` |

---

## 7. Bounded Scope & `NOT_PROVED` Perimeter (Per Contract §2)

Even after resolving the `CASE runtime_config_boundary` regression, the following boundaries remain **explicitly `NOT_PROVED`** by Stage 7 (`GI-WO-050.01` + `050.02`):
1. **Strict WAL commit-instant `C < L` enforcement** under arbitrary kernel/VM pauses between SQL predicate evaluation (`P`) and WAL commit completion (`C`) (`JOB_CLAIM_OWNER_DECISION_V2` item 1; `C-OPS` / formal `N-020.02` / `N-030.01` signoff pending).
2. **Durable external operation-ID lookup ledger** for client-unknown transaction commit/rollback outcomes.
3. **`GI-WO-050.03..050.07`** (versioned graph/vector publication staging, Neo4j/Milvus external write fencing and readability receipt, `F-P01..06` unique publication commit pointer swap, cancel-vs-publish commit arbitration, partial physical GC reconciliation).
4. **Formal `C-JOB` / `C-DATA` owner signoff receipts** and §7.3 production acceptance.
5. **`TestP6*` Go real-PG tests** (`12` skipped in offline `-race` run without `GI_P6_PG_DSN`).
6. **Pre-existing `main HEAD` `CASE migration_cleanup` baseline defect** (`check_test_stack_reindex.py` & `check_test_stack_services.py` on `main` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`).
