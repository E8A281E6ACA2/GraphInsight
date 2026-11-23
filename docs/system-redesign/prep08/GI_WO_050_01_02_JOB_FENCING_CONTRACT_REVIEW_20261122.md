# Stage 7 Step 7A Pre-Code Independent Non-Author Contract Review (`GI-WO-050.01` + `050.02`)

- **Review Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, strictly read-only audit; zero changes to code, tests, `$WT6`, `$WT5`, `$WT4`, `$WT3`, formal specs, or Docker/DB)
- **Date**: `2026-11-22`
- **Contract Under Review**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_20261122.md` (`28183` bytes, `239` lines, SHA-256 `1ae6b81c294953372f0c486681d7d41b370ba9422222506b89c99ee4f35e550b`)
- **Final Verdict**: `CHANGES_REQUIRED`

---

## 1. Authoritative Input & Pinned Hash Verification

All `16/16` pinned spec and `$WT6` files in Section 1 of the contract match raw filesystem byte counts and SHA-256 digests (`MISMATCH_COUNT: 0`):
- `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md`: `18548` B / `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc`
- `docs/system-redesign/prep08/JOB_CLAIM_OWNER_DECISION_V2_20261121.md`: `23423` B / `b8e29eb1cae767756a71af31e1a1be9588201867c37603cc82d57cdd98bfcb64`
- `docs/system-redesign/FAILURE_FIXTURES.json`: `477326` B / `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e`
- `docs/system-redesign/NEW_TASKS.json`: `124531` B / `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b`
- `$WT6` `12/12` code/test/migration files (`models.py`, `job_service.py`, `migrate_job_worker_lease.py`, `migrate_add_job_auth_version.py`, `run_migration_rollback_smoke.py`, `check_job_worker_unit.py`, `check_jobs_api.py`, `jobs.go`, `jobs_test.go`, `reindex_queue.go`, `admin_jobs_native.go`, `admin_jobs_native_test.go`): `12/12` exact byte and SHA-256 match.

---

## 2. Compliance Checks Passed (`PASS` Sections)

1. **`JOB_CLAIM_OWNER_DECISION_V2` & Bounded `NOT_PROVED` Discipline (Section 2)**:
   - Correctly disclaims strict WAL-commit-instant `C < L` under post-predicate kernel/hypervisor freeze, durable operation-ID lookup ledger for client-unknown transactions, `GI-WO-050.03..07` external publication/storage fencing, and formal `C-JOB`/`C-DATA` owner signoffs, keeping them mandatory in `NOT_PROVED`.
   - Correctly pairs strict `clock_timestamp() < claim_expires_at` (`P < L`) for renewal/fenced-finish against `claim_expires_at <= clock_timestamp()` (`L <= P`) for reclaim so boundary `P == L` is partitioned without gap or resurrection.
2. **Global Lock Order & DB Clock Model (Section 4)**:
   - `admin_jobs` (`ORDER BY id ASC`) -> `admin_job_targets` (`ORDER BY kb_id ASC, doc_id ASC`) -> `knowledge_base_documents` (`ORDER BY kb_id ASC, doc_id ASC`) conforms to `PUBLICATION_JOB_CONTRACT.md` §P1a.
   - PostgreSQL `clock_timestamp()` (post-lock evaluation) + injectable SQLite clock helper cleanly address `F-J01-02`.
3. **Go `jobColumns` Ordering & HTTP Error Mapping (Sections 3.1, 6.5)**:
   - Placing additive columns before `targets_hash` preserves `jobs_test.go:140` (`last == "targets_hash"`).
   - Preserving `404 NOT_FOUND`, `400 INVALID_BODY` (never `409`), `400 INVALID_JOB_STATUS`, and `400 JOB_MAX_RETRIES_REACHED` aligns with `admin_jobs_native_test.go` (`no 409`) and `check_jobs_api.py`.

---

## 3. Blocking Contract Findings (`CHANGES_REQUIRED`)

### `BLOCKER-7A-01`: Missing DDL & Test Scanner Alignment for `admin_jobs` (`internal_delegation_l2_pg_test.go`, `jobs_test.go`, `models.py` `server_default` & ORM CheckConstraint Guard)
Inspecting `$WT6` uncovered three immediate breakage points if Section 3 is implemented as written:
1. **`delegationL2JobTablesDDL` in `$WT6/go-backend/internal/httpserver/internal_delegation_l2_pg_test.go:24-48`**:
   - This hardcoded PG16 L2 DDL creates `public.admin_jobs` WITHOUT `claim_epoch`, `run_round`, `version`, or `cancel_requested`, and `TestInternalDelegationL2RealPG` (`lines 216-364`) immediately executes `store.CreateJob`, `store.RetryJob`, `store.CreateSystemMaintenanceJob`, and `store.EnqueueReindexChunks` (all using `RETURNING` + `jobColumns`).
   - Because `OV7-07` mandates **"all `5` Real-PG Go `-race` L2 suites (`0` skip, `0` fail)"**, omitting `internal_delegation_l2_pg_test.go` from Section 1/Section 3 guarantees `TestInternalDelegationL2RealPG` fails with PostgreSQL SQLSTATE `42703` (`column "claim_epoch" does not exist`). Section 3 MUST explicitly authorize/require updating `delegationL2JobTablesDDL` in `$WT7` (and verifying `internal_delegation_l2_pg_test.go` against the 4 columns).
2. **`populatedJobScanner.Scan` in `$WT6/go-backend/internal/adminstore/jobs_test.go:195-214`**:
   - `populatedJobScanner.Scan` handles only `*int`, `*string`, `*sql.NullString`, `*sql.NullInt64`, `*sql.NullTime`, and `*time.Time`, returning `errNotReady` in `default:`. Adding `claim_epoch` (`*int64`) or `cancel_requested` (`*bool`) to `scanJobItem` breaks `TestScanJobItemReadsTargetsHash` and `TestScanJobItemKeepsNullTargetsHash` unless Section 3.1/tests explicitly specify `populatedJobScanner` updates (e.g., `case *int64:` / `case *bool:` or `sql.NullInt64`/`sql.NullBool`).
3. **SQLAlchemy `server_default` and `ADV-6A-04` Rollback Compatibility in `$WT6/backend/admin/models.py:167-199`**:
   - Existing tests (`build_graph_shadow_retry_driver.py:398`, `m5_wave3_handoff_driver.py:604`) and `backend/services/reindex_queue.py:314` run raw SQL `INSERT INTO admin_jobs (...)` omitting the 4 new `NOT NULL` columns on ORM-created tables. Section 3.1 MUST explicitly require `server_default=text("0")` / `text("1")` / `text("false")` on `AdminJob`'s SQLAlchemy `Column(...)` declarations (not just Python `default=`) AND explicitly forbid putting SQLAlchemy `CheckConstraint`s on `AdminJob` ORM metadata (so `Base.metadata.create_all()` SQLite DBs can drop the 4 columns cleanly on rollback per `ADV-6A-04`, which `check_migrate_job_fencing_epoch_rollback_unit.py` MUST verify).

### `BLOCKER-7A-02`: `reindex_queue` Reset Path Leaves `cancel_requested = TRUE` Permanently Unclaimable
- In `$WT6/go-backend/internal/adminstore/reindex_queue.go:309-356` (`resetReindexJob`) and `$WT6/backend/services/reindex_queue.py:166-197` (`_reset_failed_job`, `_reset_cancelled_job`), resetting a `cancelled` or `failed` `reindex_chunks` job back to `status = 'pending'` does NOT touch `cancel_requested`, `run_round`, or `version`.
- Under Contract Section 5.1, `claim_job` requires `cancel_requested = FALSE`. Any `reindex_chunks` job cancelled after Stage 7 (`cancel_requested = TRUE`) and later reset via `ReindexOutcomeReset` / `ReindexOutcomeRetried` will stay stuck in `pending` forever (`cancel_requested = TRUE`) unless both Go `resetReindexJob` and Python `_reset_failed_job` / `_reset_cancelled_job` explicitly reset `cancel_requested = FALSE` and bump `run_round = COALESCE(run_round, 1) + 1`, `version = COALESCE(version, 1) + 1` (while preserving `claim_epoch`). Section 5 / Section 6 MUST explicitly bind this fix into `$WT7` (`services/reindex_queue.py` + `adminstore/reindex_queue.go`).

### `BLOCKER-7A-03`: Public `/api/jobs/build-graph` (`buildPublicGraphBuildJobCreateRequest`) Converts Omitted `doc_ids` Into Explicit `[]`
- In `$WT6/go-backend/internal/httpserver/admin_jobs_native.go:894-906` (`buildPublicGraphBuildJobCreateRequest`), `docIDs := make([]string, 0, len(payload.DocIDs))` unconditionally writes `"doc_ids": docIDs` into `jobPayload` even when the JSON body omits `"doc_ids"` (`payload.DocIDs == nil`, as exercised in `orchestrator_handlers_test.go:254, 292, 342, 351`).
- Contract Section 6.1 (`lines 168-169`) inspects whether `payload` has key `"doc_ids"` OR `publicGraphBuildPayload.DocIDs != nil` and rejects any supplied empty slice with `400 INVALID_BODY`. Leaving `admin_jobs_native.go:906` unchanged turns every omitted-`doc_ids` request on `/api/graph/build` / `/api/jobs/build-graph` into `"doc_ids": []`, breaking omitted-`doc_ids` compatibility and existing `orchestrator_handlers_test.go` tests! Section 6.1 MUST explicitly specify that `buildPublicGraphBuildJobCreateRequest` omits `"doc_ids"` from `jobPayload` whenever `payload.DocIDs == nil` (while still rejecting invalid/null/empty explicit `"doc_ids"` before `CreateJob`), AND that `buildPublicGraphBuildJobCreateRequest` deduplicates non-empty `doc_ids` identically to `CreateJob`.

### `BLOCKER-7A-04`: Target-Level Failure/Aggregation/Auto-Retry Fencing & Worker Unit Test Alignment
1. **Batch Parent Finish vs Target Aggregation & `fail_job_target_fenced` (Sections 5.4, 6.2)**:
   - Section 5.4 names `finish_job_fenced`, `fail_job_fenced`, and `finish_job_target_fenced`, but omits `fail_job_target_fenced` (or target failure semantics on `finish_job_target_fenced`) and does not specify how `JobService.run_job` avoids calling parent `finish_job_fenced` (`status='succeeded'`) or parent `fail_job_fenced` (`status='failed'`) when `admin_job_targets` exist (where parent terminal state MUST be derived solely by `AggregateJobTargets` in `§P1a` lock order, e.g., preserving `{A=succeeded, B=failed}` -> `status='failed', outcome='partial_success'`).
   - Also, for `JobService._schedule_retry` (`job_service.py:630-660`) and `JobExecutionTimeoutError`: Section 5.4 MUST pin that `_schedule_retry`'s background transition (`failed -> pending`) validates `status == 'failed' AND retry_count == retry_attempt AND cancel_requested = FALSE AND version == expected_version` under row lock (bumping `run_round`/`version`, preserving `claim_epoch`, never overwriting a manual `:retry` or `:cancel`), and that on `JobExecutionTimeoutError` (`fail_job_fenced`), `lease_lost_event.set()` halts the abandoned `ThreadPoolExecutor` thread's `verify_checkpoint` without bypassing `fail_job_fenced`'s own `(claim_epoch, claimed_by, clock_timestamp() < claim_expires_at)` SQL CAS.
2. **Existing Python Unit Mock Alignment (`backend/tests/check_job_worker_unit.py:1199-1232, 1301-1308`)**:
   - `_check_run_next_pending_job_once`, `_check_run_next_pending_job_once_when_empty`, and `_check_recover_stale_running_jobs_once` mock `AdminJob` with `SimpleNamespace(id, status, job_type, claim_expires_at, created_at)` only (no `cancel_requested`, `claim_epoch`, `version`, or `db.execute(text(...))`). Section 5 / Section 7 MUST explicitly cover updating these unit mocks in `check_job_worker_unit.py` alongside `job_service.py` (preserving full assertion rigor).

---

## 4. Non-Blocking Advisories (Incorporate in Same Revision)

1. **`ADV-7A-01` (Duplicate Target-Scoped Cancel on Mixed-Failure Parent)**: In Section 6.4, when a parent job is already `status = 'failed'` (e.g., `{A=failed, B=cancelled}`), clarify whether a repeat `POST :cancel` specifying `target_doc_ids: ["B"]` returns `200` idempotently (requested targets already `'cancelled'`) while whole-job `POST :cancel` (empty `target_doc_ids`) on `failed`/`succeeded` still returns `400 INVALID_JOB_STATUS` (`ErrJobInvalidTransition`).
2. **`ADV-7A-02` (Python `AdminJobTarget` / `schemas/jobs.py` Alignment)**: Note explicitly whether `backend/admin/schemas/jobs.py` (`JobItem`) and `_to_item` in `job_service.py` gain additive `claim_epoch`, `run_round`, `version`, `cancel_requested`, `targets`, and `target_summary` fields to match Go's `JobItem` projection (Section 6.5).
3. **`ADV-7A-03` (`CreateJob` on Legacy `clear_kb` / `reindex` vs `build_graph`)**: Explicitly confirm in Section 6.1 that `admin_job_targets` creation and `doc_ids` validation apply specifically to `job_type == "build_graph"` (not `clear_kb` or `reindex`, which do not carry `doc_ids`).

---

## 5. Required Next Step

Return `GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_20261122.md` to `gi_operator` for a surgical V2 revision resolving `BLOCKER-7A-01`..`BLOCKER-7A-04` (and incorporating `ADV-7A-01`..`ADV-7A-03`), then re-submit V2 for pre-code review before creating `$WT7` or starting Stage 7B coding.
