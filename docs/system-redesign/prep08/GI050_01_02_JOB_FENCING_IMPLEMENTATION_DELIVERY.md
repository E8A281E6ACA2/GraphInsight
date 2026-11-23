# Stage 7 Step 7B Implementation Delivery — `GI-WO-050.01` + `GI-WO-050.02` (Job/Target Fencing, DB-Clock Lease, Expiry Recovery & Frozen Batch Targets)

- **Role / Operator**: Author (`gi_operator`, `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Authorization**: Contract V2 (`GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_V2_20261122.md`, `31706` B, SHA-256 `9c7923fcf1166370de5018ded8c4d6943eb31ad38b7f0b5be22436d9466282c9`) & Review V2 (`GI_WO_050_01_02_JOB_FENCING_CONTRACT_REVIEW_V2_20261122.md`, `11540` B, SHA-256 `24299f21c3ec36cd78b4329e750051b6cc6817ec712a2638bf4d69e6f0a9d4ad`, Verdict `ACCEPT_GI_WO_050_01_02_CONTRACT_FOR_STAGE7B_IMPLEMENTATION`).
- **Target Worktree (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (detached from `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` git status entries vs `98` in `$WT6`, zero edits to `$WT3..$WT6` or main repo business code).
- **Evidence Bundle (`$EVID`)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-01-02-author-evidence-20261122/` ([`MANIFEST.json`](/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-01-02-author-evidence-20261122/MANIFEST.json)).

---

## 1. Delivered Implementation Scope (`$WT7`)

### 1.1 Schema, ORM, Reversible PG16/SQLite Migration & Test DDL
- `backend/admin/models.py`: Added `claim_epoch`, `run_round`, `version`, `cancel_requested` on `AdminJob` (strictly NO `index=True`, NO ORM `CheckConstraint`, explicit `server_default=text(...)` so raw SQL `INSERT INTO admin_jobs` omitting new columns succeeds seamlessly) plus new `AdminJobTarget` model (`admin_job_targets`, `uq_admin_job_targets_job_doc`, `ix_admin_job_targets_job_state`).
- `backend/admin/migrate_job_fencing_epoch.py`: Dual-dialect (PostgreSQL + SQLite) reversible migration/rollback CLI (`--action migrate|rollback [--dry-run] [--database-url ...]`) with PG named check constraints (`chk_admin_jobs_claim_epoch_non_negative`, `chk_admin_jobs_run_round_positive`, `chk_admin_jobs_version_positive`, `chk_admin_job_targets_state`, `chk_admin_job_targets_claim_epoch_non_negative`, `chk_admin_job_targets_attempt_non_negative`).
- `backend/tests/check_migrate_job_fencing_epoch_rollback_unit.py` + `backend/tests/run_migration_rollback_smoke.py` (`12/12 PASS`).
- `go-backend/internal/httpserver/internal_delegation_l2_pg_test.go`: Updated `delegationL2JobTablesDDL` with fencing columns, constraints, and `admin_job_targets`.

### 1.2 Fencing Epoch, Strict DB Clock, Timeout Isolation & Batch Target Lifecycle
- `backend/admin/schemas/jobs.py` & `go-backend/internal/adminstore/jobs.go`: Added additive optional fencing fields (`claim_epoch`, `run_round`, `version`, `cancel_requested`, `targets`, `target_summary`); preserved `targets_hash` as final column of `jobColumns`; updated `jobs_test.go` (`populatedJobScanner` `*int64` / `*bool`).
- `backend/services/reindex_queue.py` & `go-backend/internal/adminstore/reindex_queue.go`: Reset paths (`_reset_failed_job`, `_reset_cancelled_job`, `resetReindexJob`) now clear `cancel_requested = FALSE` and bump `run_round + 1`, `version + 1` while preserving monotonic `claim_epoch`.
- `backend/admin/services/job_service.py`:
  - PG `clock_timestamp()` + `FOR UPDATE SKIP LOCKED` CTE claim (`claim_job`, `claim_job_target`), strict `P < L` (`clock_timestamp() < claim_expires_at`) lease renewal (`renew_job_lease`, `renew_job_target_lease`) with immediate `lease_lost_event` exit on `0` rows, `<= clock_timestamp()` expiry reclaim (`recover_stale_running_jobs_once`, `reclaim_expired_targets_once`) preserving monotonic `claim_epoch`, fenced completion/failure CAS (`finish_job_fenced`, `fail_job_fenced`, `finish_job_target_fenced`, `fail_job_target_fenced`).
  - `BLOCKER-7A-04` timeout ordering: `_execute_job_logic_with_guardrails` uses dedicated `abandoned_event` to fence off delayed worker threads without prematurely setting `lease_lost_event`, allowing legitimate `P < L` `fail_job_fenced` SQL CAS evaluation while rejecting stale post-expiry timeouts (`0` rows).
  - Locked `_schedule_retry` CAS matching `(status='failed', cancel_requested=FALSE, retry_count, version)` while keeping 3-arg compatibility with `build_graph_shadow_retry_driver.py`.
  - Target-backed batch `run_job` driving `claim_job_target` -> fenced target finish/fail -> §P1a `aggregate_job_targets` (`admin_jobs -> admin_job_targets ORDER BY kb_id, doc_id`), plus `NOTE-7A-V2-02` §P1a ordering across Go and Python `RetryJob` / `CancelJob` / `AggregateJobTargets`.
- `go-backend/internal/httpserver/admin_jobs_native.go`:
  - Preserved `NOTE-7A-V2-01` HTTP semantics (`400 {"error_code":"INVALID_BODY","detail":"EMPTY_DOC_IDS_NOT_ALLOWED"}` on explicit `doc_ids: []` / `[" "]` / `null` on both `/api/graph/build` and `/api/v1/admin/jobs/build-graph`; never HTTP 409).
  - Preserved omitted `doc_ids` compatibility (`orchestrator_handlers_test.go`, `check_jobs_api.py`) while deduplicating non-empty `doc_ids` and hydrating frozen `admin_job_targets`.
  - Added optional `{"target_doc_ids": [...]}` parsing on `:retry` / `:cancel` and `ADV-7A-01` idempotent repeat target/whole-job cancellation.

---

## 2. Verification Matrix (`OV7-01` .. `OV7-07`)

| Check | Outcome | Evidence Log |
|---|---|---|
| `OV7-01` PG16 Migration Lifecycle, ORM `create_all()` Rollback, `23514`/`23505` Constraints | **PASS** (`7/7` negative checks + ORM/legacy PG16) | `ov7_01_pg_migration_and_constraints.log` |
| Python Migration Rollback Smoke (`12/12`) + Offline Suite (`check_job_worker_unit`, `check_job_fencing_unit`, `check_internal_delegation_unit`, `check_document_registry_tombstone_unit`, `check_build_graph_shadow_retry`, `check_m5_wave3_handoff`) | **PASS** (`12/12` + `6/6` suites) | `ov7_python_offline_suite.log` |
| Go `-race` Full Offline Suite (`./...`) | **PASS** (all packages green, `0` fail) | `ov7_go_offline_race.log` |
| All 5 Real-PG Go `-race` L2 Suites (`TestJobFencingL2RealPG`, `TestDocumentLifecycleL2RealPG`, `TestInternalDelegationL2RealPG`, `TestAuthVersionL2RealPG`, `TestRetrievalModeL2RealPG`) | **PASS** (`5 PASS, 0 SKIP, 0 FAIL`) | `ov7_l2_realpg_5suites.log` |
| Live `-race` Go Gateway ↔ Python `JobService` ↔ PG16 Probes (`J1`–`J5` + `J6` `check_jobs_api.py`) | **PASS** (`J1`..`J5` + `JOBS_API_SMOKE_OK`) | `ov7_live_cross_runtime_probes.log`, `ov7_live_go_gateway_race.log` |
| Stage 7 AST Guard Selfcheck (`db_findings=0 real_findings=0`) | **PASS** | `ov7_ast_selfcheck.log` |
| Frontend Offline (`11/11` + `5/5`) + Triple `tsc --noEmit --incremental false` | **PASS** | `ov7_frontend_offline_and_tsc.log` |
| Frozen `9/9` File Hash Parity + Teardown & Secret Hygiene (`0` races, `0` containers, `0` procs, `0` `/tmp/gi050*`, `0` secret hits) | **PASS** | `ov7_hygiene_and_parity.log` |

---

## 3. Explicit `NOT_PROVED` Boundaries (Per Contract §2)

The following items are **explicitly NOT proved** by Stage 7 (`GI-WO-050.01` + `GI-WO-050.02`) and remain deferred:
1. Strict WAL commit-instant `C < L` enforcement under arbitrary kernel/VM pauses occurring between SQL predicate evaluation (`P`) and WAL commit completion (`C`) (`JOB_CLAIM_OWNER_DECISION_V2` item 1; `C-OPS` / formal `N-020.02` / `N-030.01` signoff pending).
2. Durable external operation-ID lookup ledger for client-unknown transaction commit/rollback outcomes.
3. `GI-WO-050.03..050.07` (versioned graph/vector publication staging, Neo4j/Milvus external write fencing and readability receipt, `F-P01..06` unique publication commit pointer swap, cancel-vs-publish commit arbitration, partial physical GC reconciliation).
4. Formal `C-JOB` / `C-DATA` owner signoff receipts and §7.3 production acceptance.
