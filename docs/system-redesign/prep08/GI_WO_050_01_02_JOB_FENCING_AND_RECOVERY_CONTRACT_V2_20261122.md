# Stage 7 Vertical Contract V2 — `GI-WO-050.01` + `GI-WO-050.02`: Job/Target Claim, Monotonic Fencing Epoch, Strict DB-Clock Lease Renewal, Expiry Recovery & Frozen Batch Targets

- **Contract ID**: `GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_V2_20261122`
- **Revision Lineage**: Supersedes V1 (`GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_20261122.md`, SHA-256 `1ae6b81c294953372f0c486681d7d41b370ba9422222506b89c99ee4f35e550b`), resolving all 4 blockers (`BLOCKER-7A-01`..`BLOCKER-7A-04`) and 3 advisories (`ADV-7A-01`..`ADV-7A-03`) from V1 Pre-Code Review (`GI_WO_050_01_02_JOB_FENCING_CONTRACT_REVIEW_20261122.md`, `11799` B, SHA-256 `fe22db1dbdde3c7bdf36ef0ca731ffee570079e8b695fd48399447c1b6f9b05a`). Both V1 artifacts remain unmodified on disk.
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-050.01` (pending -> valid claim / strict renewal), `GI-WO-050.02` (expiry / timeout -> invalidation, monotonic epoch reclaim & retry isolation) + frozen `admin_job_targets` batch substrate & parent aggregation (`J1`/`J2`/`J2a`, `F-J01`, `F-J02`, `F-J04-01..05`).
- **Base Isolated Worktree Reference (`$WT6`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi045-doc-lifecycle` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `98` status entries; Stage 6 accepted via `GI045_DOCUMENT_LIFECYCLE_INDEPENDENT_REVIEW.md` `7004498f...`).
- **Target Isolated Worktree (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT6`'s `98` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at V2 Freeze)

All bytes/SHA-256 digests below were measured directly on `yuanhuan@10.200.37.122:/home/yuanhuan/projects/GraphInsight`:

| File | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` |
| `docs/system-redesign/prep08/JOB_CLAIM_OWNER_DECISION_V2_20261121.md` | `23423` | `b8e29eb1cae767756a71af31e1a1be9588201867c37603cc82d57cdd98bfcb64` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `$WT6/backend/admin/models.py` | `15771` | `9c28be6d224cc0eec56ff3f15132a3cbdfd8ded54f98b6c161ac23c223654995` |
| `$WT6/backend/admin/schemas/jobs.py` | `1969` | `db82d62574df8543b65d46793dfcdbed756c75e3bc1499a4dd2b2eefdf01fa8a` |
| `$WT6/backend/admin/services/job_service.py` | `49006` | `07fd923c9be9b5b426b0794d33c6027e01034f9b3b8c2dbe6c5e60ac86a310e8` |
| `$WT6/backend/admin/migrate_job_worker_lease.py` | `6776` | `c200be16e444c3adf6827198e7a60475b8386bafabe2606ff8e0979431891f5b` |
| `$WT6/backend/admin/migrate_add_job_auth_version.py` | `6956` | `562f0bc3b3ce6a369014ab67b5cda21d99732e7d2795fbcee757977f0bfbe68a` |
| `$WT6/backend/services/reindex_queue.py` | `18391` | `213819e8b2b76e1aac60da1fb4b6b6c9e64cf72c41a74f8b047bf3c7562c0970` |
| `$WT6/backend/tests/run_migration_rollback_smoke.py` | `2829` | `c1f01588c39b8ae300ffc0994bf03c1c5acd672fcae453768febb6c24c1911b2` |
| `$WT6/backend/tests/check_job_worker_unit.py` | `9087` | `004783e0b40c10153b92eee4444dc103e649e1c8902ce6d80fb7f36083df0198` |
| `$WT6/backend/tests/check_jobs_api.py` | `6572` | `e3b228907a0c70cc817b2371f85eca33fea96ad279784d6df18420f601cdabe2` |
| `$WT6/go-backend/internal/adminstore/jobs.go` | `25307` | `a95b8b01e1e7f8b6df1fd36f806dfb4f305cdc18250a94cba07eeed8701b935a` |
| `$WT6/go-backend/internal/adminstore/jobs_test.go` | `7704` | `d4098deede171b62c3f1912e04874e8e19a3336c7b23ba1377643ff426faf419` |
| `$WT6/go-backend/internal/adminstore/reindex_queue.go` | `16564` | `15a00e6e2d67a95f1871a62125013fb1a21c7e9241ddef6be2048006df94ceff` |
| `$WT6/go-backend/internal/httpserver/admin_jobs_native.go` | `40882` | `cf1064dd9b8f56f43cb1d6179aad182685622a45da6b1d8573fecb3088338fa4` |
| `$WT6/go-backend/internal/httpserver/admin_jobs_native_test.go` | `18544` | `888b51fdc7d872a5d304069c5fd94300d456fe741bd74620a305ba5298b44c4c` |
| `$WT6/go-backend/internal/httpserver/internal_delegation_l2_pg_test.go` | `14280` | `8a938ea199f43342adef1a7a16960dd990bc0701a314a2cf5f03b4cd16c4b7a4` |
| `$WT6/go-backend/internal/httpserver/orchestrator_handlers_test.go` | `62991` | `67b25ad6df22477838f82a32a3c803e0b21dbd1e63a626f390f49b8ba7b12a95` |

Frozen invariants carried forward unchanged:
- `9/9` Stage 2–4 frozen files (`config_offline_reader.go`, `config_authz_facts.go`, `retrieval_mode_cas.go`, `retrieval_mode_input.go`, `client_test.go`, `identity-client-offline.test.cjs`, `admin_identity_contract_test.go`, `configs.go`, `rbac_seed.go`) MUST remain byte-for-byte identical between `$WT6` and `$WT7`.
- `$WT3`, `$WT4`, `$WT5`, `$WT6`, and main repo business code directories (`go-backend/`, `backend/`, `frontend/`) MUST remain untouched.

---

## 2. Explicit `JOB_CLAIM_OWNER_DECISION_V2` & Bounded Scope Contract

Per `JOB_CLAIM_OWNER_DECISION_V2_20261121.md`, **strict WAL-commit-instant `C < L` enforcement** under arbitrary post-SQL-predicate kernel/hypervisor pauses cannot be guaranteed purely by intra-transaction SQL row predicates, and **unknown committed vs rolled-back transaction outcomes** require an external durable operation-identity ledger out of `N-050.01` scope.

Therefore Stage 7 implements and proves **bounded PostgreSQL row-locked DB-time predicate fencing**:
1. Single-row / `FOR UPDATE` locking + PostgreSQL authoritative `clock_timestamp()` (`P < L` strictly checked inside SQL `UPDATE ... WHERE` for renewal and completion; `L <= P` for expiry reclaim) + monotonic persisted `claim_epoch` + `claimed_by` CAS + `cancel_requested = FALSE` guard.
2. On `0`-row CAS loss on heartbeat/checkpoint/finish, or heartbeat `lease_lost_event` signaling a lost lease/reclaim, the running worker aborts fail-closed without writing back succeeded completion or scheduling auto-retries (`STOP / LEASE_LOST`).
3. Stage 7 deliverables, QA reports, Non-Author Review, and Checklist entries MUST explicitly list the following in **`NOT_PROVED`**:
   - Strict WAL commit-instant `C < L` under arbitrary kernel/VM freeze between SQL statement evaluation (`P`) and WAL commit completion (`C`) — `JOB_CLAIM_OWNER_DECISION_V2` item 1 (`C-OPS` / formal `N-020.02`/`N-030.01` signoff pending);
   - Durable operation-ID lookup ledger for client-unknown transaction commit/rollback outcomes;
   - `GI-WO-050.03..050.07` (versioned graph/vector publication staging, Neo4j/Milvus external write fencing/readability receipt, `F-P01..06` unique publication commit pointer swap, cancel-vs-publish commit arbitration, partial physical GC reconciliation);
   - Formal `C-JOB` / `C-DATA` owner signoff receipts and §7.3 production acceptance.

---

## 3. Schema, Test DDL & Reversible Migration (`BLOCKER-7A-01` Closed)

### 3.1 Additive Columns on `admin_jobs` (`backend/admin/models.py`)

Add 4 columns to `AdminJob` (`backend/admin/models.py`) satisfying ALL three rollback & raw-SQL compatibility constraints (`BLOCKER-7A-01`):
1. **NO single-column SQLAlchemy `index=True`** on these 4 columns (preserving SQLite `ALTER TABLE ... DROP COLUMN` rollback compatibility).
2. **NO SQLAlchemy `CheckConstraint` declarations inside `AdminJob` ORM metadata** (per `ADV-6A-04`: `Base.metadata.create_all()` on SQLite must NOT attach table-level check constraints referencing dropped columns; PG `CHECK` constraints are created and dropped strictly by `migrate_job_fencing_epoch.py`).
3. **Explicit `server_default=text(...)` on EVERY `NOT NULL` column** so existing raw SQL `INSERT INTO admin_jobs (...)` statements that omit the new columns (e.g., `services/reindex_queue.py:314`, `build_graph_shadow_retry_driver.py:398`, `m5_wave3_handoff_driver.py:604`) succeed on both ORM-created SQLite tables and PG tables:
   - `claim_epoch = Column(BigInteger, nullable=False, default=0, server_default=text("0"))` + PG `CHECK (claim_epoch >= 0)` named `chk_admin_jobs_claim_epoch_non_negative`
   - `run_round = Column(Integer, nullable=False, default=1, server_default=text("1"))` + PG `CHECK (run_round >= 1)` named `chk_admin_jobs_run_round_positive`
   - `version = Column(Integer, nullable=False, default=1, server_default=text("1"))` + PG `CHECK (version >= 1)` named `chk_admin_jobs_version_positive`
   - `cancel_requested = Column(Boolean, nullable=False, default=False, server_default=text("false"))`

### 3.2 Go `jobColumns`, `scanJobItem`, `jobs_test.go` & `delegationL2JobTablesDDL` Alignment

- **`go-backend/internal/adminstore/jobs.go`**:
  - Place `claim_epoch`, `run_round`, `version`, `cancel_requested` inside `jobColumns` and `scanJobItem` strictly **before** `targets_hash`, preserving `jobs_test.go:140` (`last == "targets_hash"`).
  - Add JSON fields on `JobItem`: `ClaimEpoch int64`, `RunRound int`, `Version int`, `CancelRequested bool`, plus optional `Targets []JobTargetItem` & `TargetSummary *JobTargetSummary` populated on detail/target-aware responses.
- **`go-backend/internal/adminstore/jobs_test.go`**:
  - Update `populatedJobScanner.Scan` (`lines 195-214`) to handle `*int64` and `*bool` (preserving type-safe failure in `default:` for unexpected destination types) so `TestScanJobItemReadsTargetsHash`, `TestScanJobItemKeepsNullTargetsHash`, and column-count alignment assertions pass cleanly.
- **`go-backend/internal/httpserver/internal_delegation_l2_pg_test.go`**:
  - Update `delegationL2JobTablesDDL` (`lines 24-48`) in `$WT7` to include `claim_epoch BIGINT NOT NULL DEFAULT 0`, `run_round INTEGER NOT NULL DEFAULT 1`, `version INTEGER NOT NULL DEFAULT 1`, `cancel_requested BOOLEAN NOT NULL DEFAULT FALSE` (plus `chk_admin_jobs_*` constraints) so `TestInternalDelegationL2RealPG` executes `store.CreateJob`, `store.RetryJob`, `store.CreateSystemMaintenanceJob`, and `store.EnqueueReindexChunks` against real PG16 without SQLSTATE `42703`.

### 3.3 New Table `admin_job_targets` (`AdminJobTarget` in `backend/admin/models.py`)

Columns:
- `id`: PK (`SERIAL` PG / `INTEGER PRIMARY KEY AUTOINCREMENT` SQLite)
- `job_id`: `INTEGER NOT NULL REFERENCES admin_jobs(id) ON DELETE CASCADE`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `state`: `VARCHAR(20) NOT NULL DEFAULT 'pending'` (PG `CHECK (state IN ('pending','running','succeeded','failed','cancelled'))` named `chk_admin_job_targets_state`)
- `claim_epoch`: `BIGINT NOT NULL DEFAULT 0` (PG `CHECK (claim_epoch >= 0)` named `chk_admin_job_targets_claim_epoch_non_negative`)
- `attempt`: `INTEGER NOT NULL DEFAULT 0` (PG `CHECK (attempt >= 0)` named `chk_admin_job_targets_attempt_non_negative`)
- `claimed_by`: `VARCHAR(100) NULL`
- `claim_expires_at`: `TIMESTAMPTZ NULL`
- `last_heartbeat_at`: `TIMESTAMPTZ NULL`
- `source_version`: `BIGINT NULL`
- `delete_epoch`: `BIGINT NULL`
- `expected_current_version`: `BIGINT NULL`
- `publication_ref`: `VARCHAR(128) NULL`
- `no_op`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `result`: `TEXT NULL`
- `error_message`: `TEXT NULL`
- `started_at`: `TIMESTAMPTZ NULL`
- `finished_at`: `TIMESTAMPTZ NULL`
- `created_at`: `TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- `updated_at`: `TIMESTAMPTZ NOT NULL DEFAULT NOW()`

Constraints / Indexes:
- `UNIQUE (job_id, doc_id)` named `uq_admin_job_targets_job_doc`
- `INDEX (job_id, state)` named `ix_admin_job_targets_job_state`

### 3.4 Migration Script Contract (`backend/admin/migrate_job_fencing_epoch.py`)

- CLI matches `migrate_document_upload_staging.py` / `migrate_add_job_auth_version.py`: `--action migrate|rollback [--dry-run] [--database-url ...]`.
- Supports PG16 + SQLite dual-dialect; idempotent re-`migrate` & re-`rollback` (drops `admin_job_targets`, drops PG `chk_admin_jobs_*` constraints, drops the 4 columns from `admin_jobs`).
- `backend/tests/check_migrate_job_fencing_epoch_rollback_unit.py` MUST verify full PG/SQLite rollback from an ORM-created (`Base.metadata.create_all()`) DB containing raw-SQL inserts (proving zero leftover constraint/index blockers per `ADV-6A-04`), and register in `backend/tests/run_migration_rollback_smoke.py` (`12/12`).

---

## 4. Authoritative Global Lock Order & DB Clock Model

1. **Global Lock Order (`§P1a`)**: Multi-entity transactions acquire locks strictly in order:
   1. `admin_jobs` (`ORDER BY id ASC`)
   2. `admin_job_targets` (`ORDER BY kb_id ASC, doc_id ASC`)
   3. `knowledge_base_documents` (`ORDER BY kb_id ASC, doc_id ASC`, when referenced)
2. **Authoritative DB Clock**:
   - On PostgreSQL: ALL claim, renewal, expiry, reclaim, cancel, and finish SQL statements evaluate current time via PostgreSQL `clock_timestamp()` (not Python `datetime.utcnow()`, not transaction-frozen `now()`).
   - On SQLite unit tests: use an injectable UTC clock helper inside explicit SQLite transactions.
   - Normalize TZ comparison cleanly against PG `TIMESTAMPTZ` so boundary equality (`P == L`) evaluates deterministically without timezone drift.

---

## 5. Fencing State Machine, Concurrency, Timeout & Mock Alignment (`BLOCKER-7A-02`, `BLOCKER-7A-04` Closed)

### 5.1 Claim (`claim_job` & `claim_job_target`)

- **Parent Job Claim** (`JobService.claim_job` / `run_job`):
  - PG path locks candidate with `status = 'pending' AND cancel_requested = FALSE` (`FOR UPDATE SKIP LOCKED` or atomic conditional `UPDATE`), setting `status = 'running'`, `claim_epoch = COALESCE(claim_epoch,0) + 1`, `claimed_by = :worker_id`, `claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second')`, `last_heartbeat_at = clock_timestamp()`, `started_at = clock_timestamp()`, `finished_at = NULL`, `error_message = NULL`, `version = COALESCE(version,1) + 1`, `updated_at = clock_timestamp()`.
  - Removes the Stage <=6 `claim_expires_at < now` bypass on `status = 'pending'`; expired `running` rows become `pending` ONLY via explicit expiry reclaim (`5.3`).
  - Under barrier-synchronized competing `W1`/`W2`: exactly `1` winner receives `claim_epoch = prev + 1`; loser receives `None` / `0` rows, allocates no qualification, writes zero `job_started`, and runs `0` execution steps.
- **Target Claim** (`JobService.claim_job_target`):
  - Atomically claims `state = 'pending'` gated on parent `admin_jobs.status IN ('pending','running') AND admin_jobs.cancel_requested = FALSE`, incrementing `claim_epoch = COALESCE(claim_epoch,0) + 1` and `attempt = COALESCE(attempt,0) + 1`, setting `claimed_by`, `claim_expires_at`, `last_heartbeat_at`, `started_at`, `finished_at = NULL`.

### 5.2 Heartbeat Renewal (`renew_job_lease` & `renew_job_target_lease`)

- Atomic `UPDATE ... WHERE id=:id AND status='running' AND cancel_requested=FALSE AND claim_epoch=:epoch AND claimed_by=:worker_id AND claim_expires_at IS NOT NULL AND clock_timestamp() < claim_expires_at SET claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'), last_heartbeat_at = clock_timestamp(), updated_at = clock_timestamp()`.
- Strictly `< claim_expires_at` (`P < L`). At `P == L` or `P > L`, `0` rows affected -> returns `False` -> `_heartbeat_loop` IMMEDIATELY sets `lease_lost_event.set()` and exits cleanly.

### 5.3 Expiry Recovery / Reclaim (`recover_stale_running_jobs_once` & `reclaim_expired_targets_once`)

- Locks stale rows on PG via `SELECT id, claimed_by, claim_epoch, job_type FROM admin_jobs WHERE status = 'running' AND claim_expires_at IS NOT NULL AND claim_expires_at <= clock_timestamp() ORDER BY id ASC LIMIT 20 FOR UPDATE SKIP LOCKED`.
- Transitions row back to `status = 'pending'`, clears `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `finished_at = NULL`, increments `version = COALESCE(version,1) + 1`, **NEVER decrements `claim_epoch`**.
- Audits `job_requeued_stale_lease` with `{previous_claimed_by, expired_claim_epoch, recovered_at}`.
- `reclaim_expired_targets_once` locks in §P1a order (`admin_jobs` then `admin_job_targets ORDER BY kb_id, doc_id`) and performs the matching stale recovery on expired `running` targets (`<= clock_timestamp()`), preserving `claim_epoch` & `attempt`.

### 5.4 Fenced Finish, Target Failure, Aggregation Dispatch, Timeout & Auto-Retry (`BLOCKER-7A-04` Closed)

1. **Single-Job vs Batch-Target Finish/Fail Contract**:
   - **Non-target jobs (`0` rows in `admin_job_targets`)**:
     - `finish_job_fenced`: conditional `UPDATE admin_jobs SET status='succeeded', result=:res, error_message=NULL, claimed_by=NULL, claim_expires_at=NULL, last_heartbeat_at=clock_timestamp(), finished_at=clock_timestamp(), version=COALESCE(version,1)+1, updated_at=clock_timestamp() WHERE id=:id AND status='running' AND cancel_requested=FALSE AND claim_epoch=:epoch AND claimed_by=:worker_id AND claim_expires_at IS NOT NULL AND clock_timestamp() < claim_expires_at`. If `0` rows -> NO overwrite, audit `job_stale_finish_rejected`, skip `job_succeeded`.
     - `fail_job_fenced`: conditional `UPDATE admin_jobs SET status='failed', error_message=:msg, claimed_by=NULL, claim_expires_at=NULL, last_heartbeat_at=clock_timestamp(), finished_at=clock_timestamp(), version=COALESCE(version,1)+1, updated_at=clock_timestamp() WHERE id=:id AND status='running' AND cancel_requested=FALSE AND claim_epoch=:epoch AND claimed_by=:worker_id AND claim_expires_at IS NOT NULL AND clock_timestamp() < claim_expires_at`. If `0` rows -> NO mutation, NO `_write_back_terminal_failure`, NO auto-retry scheduling, audit `job_stale_failure_rejected`.
   - **Target-backed batch jobs (`> 0` rows in `admin_job_targets`)**:
     - Target execution MUST transition each target via `finish_job_target_fenced` (CAS on `state='running'`, `claim_epoch`, `claimed_by`, `clock_timestamp() < claim_expires_at`, parent `cancel_requested=FALSE`) or `fail_job_target_fenced` (same CAS -> `state='failed'`, clears target lease).
     - `JobService.run_job` / batch driver MUST NEVER bypass `AggregateJobTargets` by unconditionally marking the parent `succeeded` or `failed`: instead, once target step(s) finish, call `aggregate_job_targets(db, job_id)` in §P1a lock order so mixed results `{A=succeeded, B=failed}` derive parent `status='failed', outcome='partial_success'` while all-succeeded targets derive `status='succeeded'`.
2. **Execution Timeout (`JobExecutionTimeoutError`) & Abandoned Thread Protection (`F-J02-01`)**:
   - `lease_lost_event.set()` is raised ONLY when lease renewal actually fails (`0` rows) or when an abandoned `ThreadPoolExecutor` worker thread is being fenced off after timeout (`stop_event.set(); lease_lost_event.set(); heartbeat_thread.join(timeout=1)`).
   - **Critical ordering (`BLOCKER-7A-04`)**: On `JobExecutionTimeoutError`, `_execute_job_logic_with_guardrails` sets `lease_lost_event.set()` on the abandoned worker's `verify_checkpoint` closure (blocking late checkpoints/external steps in that abandoned thread) AFTER catching/raising timeout OR passes a distinct `abandoned_event`, so legitimate `fail_job_fenced` execution by the supervisor at `P < L` is NOT blocked by `lease_lost_event` and instead relies authoritatively on its own SQL CAS `(claim_epoch, claimed_by, cancel_requested=FALSE, clock_timestamp() < claim_expires_at)`.
   - Thus: (a) if the parent's lease is ALREADY expired/reclaimed by `W2/e2` (`P >= L` or `claim_epoch != e1`), `fail_job_fenced` affects `0` rows and leaves `W2/e2` untouched; (b) if `W1/e1`'s lease is still valid at timeout (`P < L`), `fail_job_fenced` records failure accurately and invalidates `e1`; and (c) when the delayed `ThreadPoolExecutor` thread later resumes, `abandoned_event` + fenced CAS block any late writes.
3. **Locked Auto-Retry CAS (`JobService._schedule_retry`)**:
   - The delayed `_runner()` MUST execute an atomic conditional `UPDATE admin_jobs ... WHERE id=:job_id AND status='failed' AND cancel_requested=FALSE AND retry_count=:retry_attempt AND version=:expected_version`, setting `status='pending'`, `claimed_by=NULL`, `claim_expires_at=NULL`, `last_heartbeat_at=NULL`, `started_at=NULL`, `finished_at=NULL`, `run_round=COALESCE(run_round,1)+1`, `version=version+1` (preserving monotonic `claim_epoch` and re-opening only failed targets if target-backed). If `0` rows match (because a human manually called `:retry` or `:cancel` in the meantime), abort auto-retry with zero mutation.
4. **`reindex_queue` Reset Path Alignment (`BLOCKER-7A-02`)**:
   - `go-backend/internal/adminstore/reindex_queue.go` (`resetReindexJob`) AND `backend/services/reindex_queue.py` (`_reset_failed_job`, `_reset_cancelled_job`) MUST explicitly set `cancel_requested = FALSE`, `run_round = COALESCE(run_round, 1) + 1`, `version = COALESCE(version, 1) + 1` (while preserving monotonic `claim_epoch`) so previously cancelled `reindex_chunks` jobs become claimable after reset.
5. **Existing Python Worker Unit Mock Alignment (`BLOCKER-7A-04`)**:
   - Update `backend/tests/check_job_worker_unit.py` (`_check_run_next_pending_job_once`, `_check_run_next_pending_job_once_when_empty`, `_check_recover_stale_running_jobs_once`) to match `cancel_requested`, `claim_epoch`, `version` / fenced query attributes cleanly without weakening any assertion, plus add a new comprehensive `backend/tests/check_job_fencing_unit.py`.

---

## 6. Frozen Batch Targets, Parent Aggregation, Selective Retry & Cancel (`BLOCKER-7A-03`, `ADV-7A-01..03` Closed)

### 6.1 Acceptance Validation & Canonical Frozen `admin_job_targets` Creation (`build_graph` Only — `ADV-7A-03`)

- **Scope (`ADV-7A-03`)**: `doc_ids` validation and `admin_job_targets` creation apply ONLY to `job_type == "build_graph"` (`clear_kb` and infrastructure `reindex` do not carry `doc_ids`).
- **Preserve Omitted `doc_ids` vs Reject Explicit `doc_ids: []` (`BLOCKER-7A-03`)**:
  - In `go-backend/internal/httpserver/admin_jobs_native.go`:
    - `buildPublicGraphBuildJobCreateRequest`: inspect `payload.DocIDs != nil`! When `payload.DocIDs == nil` (omitted in JSON, e.g., `orchestrator_handlers_test.go:254,292,342,351`), DO NOT inject `"doc_ids": []` into `jobPayload` (omit the `"doc_ids"` key). Wait: if JSON explicitly sent `"doc_ids": []` or `"doc_ids": [" "]` (raw JSON key `"doc_ids"` present -> non-nil slice or explicit check via raw map/custom decoder), reject empty slice BEFORE calling `CreateJob` with `400 INVALID_BODY` (`detail: "EMPTY_DOC_IDS_NOT_ALLOWED"`). And if `payload.DocIDs` has non-empty IDs, trim and deduplicate preserving first-seen canonical order!
    - Also handle `"doc_ids": null` cleanly (if someone sends explicit `"doc_ids": null` vs omitting `"doc_ids"`, inspect raw JSON keys in `POST /api/jobs/build-graph` or `admin_jobs_native.go` so `"doc_ids": null` or `"doc_ids": []` is distinguished cleanly from omitted key if present).
  - In `go-backend/internal/adminstore/jobs.go` (`CreateJob` when `req.JobType == "build_graph"`):
    - If `req.Payload` contains key `"doc_ids"`: validate it is an array of strings (reject non-array / null / `[]` / all-whitespace with `ErrJobValidation` BEFORE starting transaction / inserts — **0** `admin_jobs` and **0** `admin_job_targets` rows created!).
    - Trim and deduplicate `doc_ids` in first-seen canonical order, store normalized `doc_ids` in `payload["doc_ids"]`, require non-empty `KBID`, and inside the SAME PG transaction insert 1 `admin_job_targets` row per `doc_id` (`job_id, kb_id, doc_id, state='pending', claim_epoch=0, attempt=0`).
    - When `"doc_ids"` key is omitted (`nil`), preserve existing smoke compatibility (`check_jobs_api.py`, `check_build_graph_job_flow.py`, `orchestrator_handlers_test.go`) UNLESS `req.RejectIfResolvedEmptyDocIDs` is `true`, in which case resolve active non-deleted documents (`delete_epoch = 0 AND deleted_at IS NULL`) for `req.KBID` and reject with `ErrJobValidation` if `0` active documents exist (`F-J04-05` omitted-empty branch).
  - **Immutable Frozen Target Set (`F-J04-02..04`)**: NO API permits adding new `doc_id`s to an existing `job_id`'s `admin_job_targets` (`AddJobTargets` / batch expansion fails with `ErrJobValidation`, `"JOB_TARGETS_FROZEN"`).

### 6.2 Parent Aggregation (`AggregateJobTargets` in Go & Python)

- Locks `admin_jobs` (`id = :job_id`) first, then `SELECT ... FROM admin_job_targets WHERE job_id = :job_id ORDER BY kb_id ASC, doc_id ASC FOR UPDATE` (§P1a).
- No-op if `0` targets exist (non-target single job).
- Computes deterministic summary `{total, pending_ids, running_ids, succeeded_ids, failed_ids, cancelled_ids, skipped_noop_ids, no_op_count, counts, outcome}`:
  - Any target in `('pending', 'running')` -> keep parent non-terminal (`pending` if none have run/started and parent is `pending`, else `running`; `finished_at = NULL`, `outcome = "in_progress"`).
  - All targets terminal ->
    - `len(failed_ids) > 0` -> parent `status = 'failed'`, `outcome = "partial_success"` if `len(succeeded_ids) > 0` else `"failed"`.
    - else `len(cancelled_ids) > 0` -> parent `status = 'cancelled'`, `outcome = "partial_success"` if `len(succeeded_ids) > 0` else `"cancelled"`.
    - else (`len(succeeded_ids) == total`) -> parent `status = 'succeeded'`, `outcome = "no_op"` if `no_op_count == total` else `"succeeded"`.
- Stores summary in `admin_jobs.result` (`target_summary` + counts/IDs), clears parent lease when terminal (`claimed_by=NULL, claim_expires_at=NULL, finished_at=db_now`), increments `version = COALESCE(version,1) + 1`. Repeated calls are idempotent.

### 6.3 Target-Aware `RetryJob` (`F-J04-01`, Go & Python)

- `JobRetryRequest` gains `TargetDocIDs []string` (parsed optionally from `{ "target_doc_ids": [...] }` on `POST /api/v1/admin/jobs/{id}:retry`; empty body remains valid).
- Single TX (`admin_jobs` -> `admin_job_targets ORDER BY kb_id, doc_id`):
  - Re-checks `status IN ('failed', 'cancelled')`, `ExecutionPlane == 'user'`, `retry_count < max_retries` (`ErrJobMaxRetriesReached` -> `400 JOB_MAX_RETRIES_REACHED`, zero changes).
  - If `admin_job_targets` exist: validate requested `TargetDocIDs` (or all `('failed','cancelled')` if omitted) belong to `job_id` and are in `('failed','cancelled')` (reject `'succeeded'` or unknown doc ID with `ErrJobValidation`). Reset ONLY selected targets to `state='pending'`, clearing lease/timestamps/error/result while **preserving each target's `claim_epoch` & `attempt`** and leaving `'succeeded'` targets untouched.
  - Parent update in same TX: `retry_count += 1`, `run_round += 1`, `version += 1`, `status = 'pending'` (**NEVER `'running'` until claimed!**), `cancel_requested = FALSE`, clear leases/timestamps/error/result, **preserve parent `claim_epoch`**.

### 6.4 Target-Aware Idempotent `CancelJob` (`ADV-7A-01` Closed)

- `JobCancelRequest` gains `TargetDocIDs []string` (parsed optionally from `{ "target_doc_ids": [...] }` on `POST /api/v1/admin/jobs/{id}:cancel`; empty body supported).
- Single TX (`admin_jobs` -> `admin_job_targets ORDER BY kb_id, doc_id`):
  - **Duplicate whole-job cancel (`len(TargetDocIDs) == 0`)**: if `current.Status == 'cancelled'`, return current `JobItem` idempotently (`200 OK`, no state mutation). If `current.Status IN ('succeeded', 'failed')`, return `ErrJobInvalidTransition -> 400 INVALID_JOB_STATUS`.
  - **Target-scoped cancel (`len(TargetDocIDs) > 0`)**: validate all requested IDs belong to `job_id`. If all requested targets are already `'cancelled'` (even when another target is `'failed'` making parent `'failed'` — `ADV-7A-01`), return `200 OK` idempotently preserving target states! If requested targets are `'succeeded'`/`'failed'` and non-cancellable without any cancellable target, return `ErrJobInvalidTransition` unless already `'cancelled'`. For non-terminal targets (`pending`/`running`), transition them to `'cancelled'`, clear leases immediately, bump `version`, and run `AggregateJobTargets` (or set `cancel_requested = TRUE` when parent has no non-cancelled pending/running targets).
  - **Whole-job cancel (`len(TargetDocIDs) == 0`) on `pending`/`running`**: set `cancel_requested = TRUE`, transition all non-terminal targets to `'cancelled'` (preserving `'succeeded'`/`'failed'` targets), clear parent/target leases immediately, and run `AggregateJobTargets` (or mark `cancelled` if no targets).

### 6.5 HTTP Compatibility & Schema Alignment (`ADV-7A-02` Closed)

- Go `writeAdminJobMutationResult` preserves exact HTTP contracts from `admin_jobs_native_test.go` (`no 409`):
  - `ErrJobNotFound` -> `404 NOT_FOUND`
  - `ErrJobValidation` -> `400 INVALID_BODY`
  - `ErrJobInvalidTransition` -> `400 INVALID_JOB_STATUS`
  - `ErrJobMaxRetriesReached` -> `400 JOB_MAX_RETRIES_REACHED`
- Both Go `JobItem` (`jobs.go`) and Python `backend/admin/schemas/jobs.py` (`JobItem` + `_to_item` in `job_service.py`) expose additive optional fields (`claim_epoch`, `run_round`, `version`, `cancel_requested`, `targets`, `target_summary`) with defaults safe for existing rows and tests.

---

## 7. Observable Verification Matrix (`OV7-01` .. `OV7-07`)

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV7-01` | Migration, ORM Rollback & PG Constraints | `migrate_job_fencing_epoch.py` `--dry-run` -> `migrate` -> idempotent `migrate` -> `--dry-run` rollback -> `rollback` -> idempotent `rollback` -> re-`migrate` on PG16; `check_migrate_job_fencing_epoch_rollback_unit.py` verifying ORM `create_all()` + raw SQL inserts + clean SQLite rollback (`12/12` smoke); PG `23514`/`23505` negative tests. |
| `OV7-02` | `F-J01-01` Competing Claim & Reclaim | Barrier-synchronized `W1`/`W2` compete on `pending` job/target: `1` winner gets `claim_epoch = 1`, loser runs `0` steps; expire lease -> `reclaim` sets `pending` keeping `claim_epoch = 1` -> `W2` claims `claim_epoch = 2`; stale `W1` renew/finish update `0` rows. |
| `OV7-03` | `F-J01-02` Strict `P < L` Boundary | Separate PG16 `clock_timestamp()` baselines: `P < L` extends lease & `reclaim` skips `0`; `P >= L` (`P == L`) causes `renew` to update `0` rows (`lease_lost_event` set, heartbeat exits), `reclaim` succeeds (`epoch = 2`), stale `finish`/`fail` update `0` rows. |
| `OV7-04` | `F-J02-01` Timeout Isolation | Worker `W1/e1` stalls past timeout & lease expiry; `W2/e2` reclaims & finishes; delayed `W1/e1` wake-up hits `abandoned_event` & SQL CAS `0` rows, `0` mutations to `W2/e2`; plus legitimate `P < L` timeout CAS sets `failed`. |
| `OV7-05` | `F-J04-01` Selective Retry, Exhaustion & Repeat Cancel | `{A=succeeded, B=failed}` (`max_retries=R`): selective `:retry` (`target_doc_ids=["B"]`) bumps `(retry_count, run_round, version)`, sets `pending` (NOT `running`), preserves `A=succeeded`, increments `B.claim_epoch` ONLY after claim; `(R+1)`th retry returns `400 JOB_MAX_RETRIES_REACHED`; repeat `:cancel` returns `200` idempotently; cancelled `reindex_chunks` reset clears `cancel_requested=FALSE`. |
| `OV7-06` | `F-J04-02`, `03`, `05` Batch & Empty `doc_ids=[]` | Explicit `doc_ids: []` / `[" "]` & `RejectIfResolvedEmptyDocIDs` empty KB return `400 INVALID_BODY` (`0` DB rows); omitted `doc_ids` preserves `orchestrator_handlers_test.go` / `check_jobs_api.py`; duplicates deduplicated into frozen `admin_job_targets`; `{A=succeeded, B=failed, C=cancelled}` aggregates `status='failed', outcome='partial_success'`; batch expansion rejected. |
| `OV7-07` | Cross-Runtime Regression + Hygiene | Offline Go `-race` (`0` fail), Python units (`check_job_worker_unit.py` + `check_job_fencing_unit.py`), Stage 7 AST selfcheck (`db_findings=0 real_findings=0`), frontend offline + triple `tsc --noEmit --incremental false`, all `5` Real-PG Go `-race` L2 suites (including fixed `TestInternalDelegationL2RealPG`), live `-race` Go gateway ↔ Python `JobService` ↔ PG16 probes `J1`–`J6`, `0` lingering containers/procs/`/tmp/gi050*`. |
