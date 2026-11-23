# Stage 7 Vertical Contract — `GI-WO-050.01` + `GI-WO-050.02`: Job/Target Claim, Monotonic Fencing Epoch, Strict DB-Clock Lease Renewal, Expiry Recovery & Frozen Batch Targets

- **Contract ID**: `GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_20261122`
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-050.01` (pending -> valid claim / strict renewal), `GI-WO-050.02` (expiry / timeout -> invalidation, monotonic epoch reclaim & retry isolation) + frozen `admin_job_targets` batch substrate & parent aggregation (`J1`/`J2`/`J2a`, `F-J01`, `F-J02`, `F-J04-01..05`).
- **Base Isolated Worktree Reference (`$WT6`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi045-doc-lifecycle` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `98` status entries; Stage 6 accepted via `GI045_DOCUMENT_LIFECYCLE_INDEPENDENT_REVIEW.md` `7004498f...`).
- **Target Isolated Worktree (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (to be created from detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT6`'s `98` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at Freeze)

All bytes/SHA-256 digests below were measured directly on `yuanhuan@10.200.37.122:/home/yuanhuan/projects/GraphInsight`:

| File | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` |
| `docs/system-redesign/prep08/JOB_CLAIM_OWNER_DECISION_V2_20261121.md` | `23423` | `b8e29eb1cae767756a71af31e1a1be9588201867c37603cc82d57cdd98bfcb64` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `$WT6/backend/admin/models.py` | `15771` | `9c28be6d224cc0eec56ff3f15132a3cbdfd8ded54f98b6c161ac23c223654995` |
| `$WT6/backend/admin/services/job_service.py` | `49006` | `07fd923c9be9b5b426b0794d33c6027e01034f9b3b8c2dbe6c5e60ac86a310e8` |
| `$WT6/backend/admin/migrate_job_worker_lease.py` | `6776` | `c200be16e444c3adf6827198e7a60475b8386bafabe2606ff8e0979431891f5b` |
| `$WT6/backend/admin/migrate_add_job_auth_version.py` | `6956` | `562f0bc3b3ce6a369014ab67b5cda21d99732e7d2795fbcee757977f0bfbe68a` |
| `$WT6/backend/tests/run_migration_rollback_smoke.py` | `2829` | `c1f01588c39b8ae300ffc0994bf03c1c5acd672fcae453768febb6c24c1911b2` |
| `$WT6/backend/tests/check_job_worker_unit.py` | `9087` | `004783e0b40c10153b92eee4444dc103e649e1c8902ce6d80fb7f36083df0198` |
| `$WT6/backend/tests/check_jobs_api.py` | `6572` | `e3b228907a0c70cc817b2371f85eca33fea96ad279784d6df18420f601cdabe2` |
| `$WT6/go-backend/internal/adminstore/jobs.go` | `25307` | `a95b8b01e1e7f8b6df1fd36f806dfb4f305cdc18250a94cba07eeed8701b935a` |
| `$WT6/go-backend/internal/adminstore/jobs_test.go` | `7704` | `d4098deede171b62c3f1912e04874e8e19a3336c7b23ba1377643ff426faf419` |
| `$WT6/go-backend/internal/adminstore/reindex_queue.go` | `16564` | `15a00e6e2d67a95f1871a62125013fb1a21c7e9241ddef6be2048006df94ceff` |
| `$WT6/go-backend/internal/httpserver/admin_jobs_native.go` | `40882` | `cf1064dd9b8f56f43cb1d6179aad182685622a45da6b1d8573fecb3088338fa4` |
| `$WT6/go-backend/internal/httpserver/admin_jobs_native_test.go` | `18544` | `888b51fdc7d872a5d304069c5fd94300d456fe741bd74620a305ba5298b44c4c` |

Frozen invariants carried forward unchanged:
- `9/9` Stage 2–4 frozen files (`config_offline_reader.go`, `config_authz_facts.go`, `retrieval_mode_cas.go`, `retrieval_mode_input.go`, `client_test.go`, `identity-client-offline.test.cjs`, `admin_identity_contract_test.go`, `configs.go`, `rbac_seed.go`) MUST remain byte-for-byte identical between `$WT6` and `$WT7`.
- `$WT3`, `$WT4`, `$WT5`, `$WT6`, and main repo business code directories (`go-backend/`, `backend/`, `frontend/`) MUST remain untouched.

---

## 2. Explicit `JOB_CLAIM_OWNER_DECISION_V2` & Bounded Scope Contract

Per `JOB_CLAIM_OWNER_DECISION_V2_20261121.md`, **strict WAL-commit-instant `C < L` enforcement** under arbitrary post-SQL-predicate kernel/hypervisor pauses cannot be guaranteed purely by intra-transaction SQL row predicates, and **unknown committed vs rolled-back transaction outcomes** require an external durable operation-identity ledger out of `N-050.01` scope.

Therefore Stage 7 implements and proves **bounded PostgreSQL row-locked DB-time predicate fencing**:
1. Single-row / `FOR UPDATE` locking + PostgreSQL authoritative `clock_timestamp()` (`P < L` strictly checked inside SQL `UPDATE ... WHERE` for renewal and completion; `L <= P` for expiry reclaim) + monotonic persisted `claim_epoch` + `claimed_by` CAS + `cancel_requested = FALSE` guard.
2. On timeout or `0`-row CAS loss on heartbeat/checkpoint/finish, the running worker sets an in-process `lease_lost_event` and aborts without writing back completion or scheduling auto-retries (`STOP / LEASE_LOST` fail-closed boundary).
3. Stage 7 deliverables, QA reports, Non-Author Review, and Checklist entries MUST explicitly list the following in **`NOT_PROVED`**:
   - Strict WAL commit-instant `C < L` under arbitrary kernel/VM freeze between SQL statement evaluation (`P`) and WAL commit completion (`C`) — `JOB_CLAIM_OWNER_DECISION_V2` item 1 (`C-OPS` / formal `N-020.02`/`N-030.01` signoff pending);
   - Durable operation-ID lookup ledger for client-unknown transaction commit/rollback outcomes;
   - `GI-WO-050.03..050.07` (versioned graph/vector publication staging, Neo4j/Milvus external write fencing/readability receipt, `F-P01..06` unique publication commit pointer swap, cancel-vs-publish commit arbitration, partial physical GC reconciliation);
   - Formal `C-JOB` / `C-DATA` owner signoff receipts and §7.3 production acceptance.

---

## 3. Schema & Reversible Dual-Dialect Migration (`backend/admin/migrate_job_fencing_epoch.py`)

### 3.1 Additive Columns on `admin_jobs`

Add 4 columns to `AdminJob` (`backend/admin/models.py`) WITHOUT single-column SQLAlchemy `index=True` (preserving SQLite `ALTER TABLE ... DROP COLUMN` rollback compatibility):
- `claim_epoch`: `BIGINT NOT NULL DEFAULT 0` + PG `CHECK (claim_epoch >= 0)` named `chk_admin_jobs_claim_epoch_non_negative`
- `run_round`: `INTEGER NOT NULL DEFAULT 1` + PG `CHECK (run_round >= 1)` named `chk_admin_jobs_run_round_positive`
- `version`: `INTEGER NOT NULL DEFAULT 1` + PG `CHECK (version >= 1)` named `chk_admin_jobs_version_positive`
- `cancel_requested`: `BOOLEAN NOT NULL DEFAULT FALSE`

**Go `jobColumns` Alignment Invariant**:
- `go-backend/internal/adminstore/jobs_test.go:140` enforces `last == "targets_hash"`.
- Therefore `jobColumns` and `scanJobItem` in `go-backend/internal/adminstore/jobs.go` MUST place `claim_epoch`, `run_round`, `version`, `cancel_requested` **before** `targets_hash` (with `targets_hash` remaining last!).

### 3.2 New Table `admin_job_targets` (`AdminJobTarget` in `backend/admin/models.py`)

Columns:
- `id`: PK (`SERIAL` PG / `INTEGER PRIMARY KEY AUTOINCREMENT` SQLite)
- `job_id`: `INTEGER NOT NULL REFERENCES admin_jobs(id) ON DELETE CASCADE`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `state`: `VARCHAR(20) NOT NULL DEFAULT 'pending'` (`CHECK (state IN ('pending','running','succeeded','failed','cancelled'))` named `chk_admin_job_targets_state`)
- `claim_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (claim_epoch >= 0)` named `chk_admin_job_targets_claim_epoch_non_negative`)
- `attempt`: `INTEGER NOT NULL DEFAULT 0` (`CHECK (attempt >= 0)` named `chk_admin_job_targets_attempt_non_negative`)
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

### 3.3 Migration Script Contract (`backend/admin/migrate_job_fencing_epoch.py`)

- CLI matches `migrate_document_upload_staging.py` / `migrate_add_job_auth_version.py`: `--action migrate|rollback [--dry-run] [--database-url ...]`.
- Supports PostgreSQL and SQLite dialects cleanly; re-running `migrate` is idempotent (only adds missing columns/constraints/table); re-running `rollback` drops `admin_job_targets`, drops the 4 `admin_jobs` CHECK constraints + 4 columns cleanly, and is idempotent when already absent.
- `run_migration_rollback_smoke.py` adds `check_migrate_job_fencing_epoch_rollback_unit.py` (total `12` smoke cases).

---

## 4. Authoritative Global Lock Order & DB Clock Model

1. **Global Lock Order (`§P1a`)**: Whenever a transaction touches multiple entities, locks MUST be acquired strictly in order:
   1. `admin_jobs` (`ORDER BY id ASC`)
   2. `admin_job_targets` (`ORDER BY kb_id ASC, doc_id ASC`)
   3. `knowledge_base_documents` (`ORDER BY kb_id ASC, doc_id ASC`, when referenced)
   Never acquire `admin_job_targets` first and then `admin_jobs`.
2. **Authoritative DB Clock**:
   - On PostgreSQL (`dialect == "postgresql"`): ALL claim, renewal, expiry, reclaim, cancel, and finish SQL statements compute current DB time via PostgreSQL `clock_timestamp()` (not `datetime.utcnow()` and not `now()` which freezes at transaction start).
   - On SQLite unit tests (`sqlite` lacks `clock_timestamp()`): use a single injectable UTC clock helper (`db_now_fn`, defaulting to `datetime.now(timezone.utc)` naive-UTC ISO compatible with existing SQLite DateTime columns) inside explicit SQLite transaction blocks.
   - Normalized comparison: always ensure timezone-naive UTC / PG `TIMESTAMPTZ` parity (`AT TIME ZONE 'UTC'` / timezone-aware Python datetime vs PG `timestamptz`) so boundary equality (`P == L`) evaluates deterministically without tz-mismatch bugs.

---

## 5. Fencing State Machine & Concurrency Semantics (`GI-WO-050.01` + `050.02`)

### 5.1 Claim (`claim_job` & `claim_job_target`)

- **Parent Job Claim** (`JobService.claim_job(db, job_id, worker_id, lease_seconds)` and `run_job`):
  - PG path: `SELECT id FROM admin_jobs WHERE id = :id AND status = 'pending' AND cancel_requested = FALSE FOR UPDATE SKIP LOCKED`, or atomic single `UPDATE admin_jobs SET status='running', claim_epoch = COALESCE(claim_epoch,0) + 1, claimed_by = :worker_id, claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'), last_heartbeat_at = clock_timestamp(), started_at = clock_timestamp(), finished_at = NULL, error_message = NULL, version = COALESCE(version,1) + 1, updated_at = clock_timestamp() WHERE id = :id AND status = 'pending' AND cancel_requested = FALSE RETURNING ...`.
  - Crucial guard: remove Stage <=6's dangerous `(AdminJob.claim_expires_at.is_(None)) | (AdminJob.claim_expires_at < now)` bypass on `status = 'pending'`! Instead, require `status = 'pending'` AND `cancel_requested = FALSE` (reclaim explicitly resets expired `running` rows back to `pending` and clears lease fields).
  - Under barrier-synchronized competing `W1`/`W2`: exactly `1` winner receives `claimed_epoch = prev + 1`; loser sees `None` / `0` rows, allocates no qualification, writes zero audit `job_started`, and runs zero execution logic.
- **Target Claim** (`JobService.claim_job_target(db, job_id, doc_id, worker_id, lease_seconds)`):
  - Locks parent `admin_jobs` (`id = :job_id`) first only when validating parent eligibility (`parent.status IN ('pending','running') AND NOT parent.cancel_requested`), or atomic `UPDATE admin_job_targets` gated by `EXISTS (SELECT 1 FROM admin_jobs j WHERE j.id = admin_job_targets.job_id AND j.status IN ('pending','running') AND j.cancel_requested = FALSE)` where `state = 'pending'`.
  - Sets `state='running'`, `claim_epoch = COALESCE(claim_epoch,0) + 1`, `attempt = COALESCE(attempt,0) + 1`, `claimed_by = :worker_id`, `claim_expires_at = db_now + lease`, `last_heartbeat_at = db_now`, `started_at = db_now`, `finished_at = NULL`, `error_message = NULL`.

### 5.2 Heartbeat Renewal (`renew_job_lease` & `renew_job_target_lease`)

- Atomic `UPDATE admin_jobs SET claim_expires_at = clock_timestamp() + (:lease_seconds * INTERVAL '1 second'), last_heartbeat_at = clock_timestamp(), updated_at = clock_timestamp() WHERE id = :id AND status = 'running' AND cancel_requested = FALSE AND claim_epoch = :epoch AND claimed_by = :worker_id AND claim_expires_at IS NOT NULL AND clock_timestamp() < claim_expires_at`.
- **Boundary strictness (`JOB_CLAIM_OWNER_DECISION_V2` & `F-J01-02`)**: condition is strictly `< claim_expires_at` (`P < L`). When `P == L` or `P > L`, update affects `0` rows.
- **`0`-row behavior**: `renew_job_lease` returns `False`. `_heartbeat_loop` IMMEDIATELY sets `lease_lost_event.set()` and returns (never retries on lost qualification). Worker checks `lease_lost_event.is_set()` at execution guardrails and aborts fail-closed without calling finish or scheduling auto-retry.
- Identical contract applies to `renew_job_target_lease(db, job_id, doc_id, worker_id, claim_epoch, lease_seconds)`.

### 5.3 Expiry Recovery / Reclaim (`recover_stale_running_jobs_once` & `reclaim_expired_targets_once`)

- On PG, locks stale rows using `SELECT id, claimed_by, claim_epoch, job_type FROM admin_jobs WHERE status = 'running' AND claim_expires_at IS NOT NULL AND claim_expires_at <= clock_timestamp() ORDER BY id ASC LIMIT 20 FOR UPDATE SKIP LOCKED`. (Note: inclusive `<=` so expiry instant `L` is collectible immediately at `L` while renewal `<` rejects at `L` — crisp disjoint partition with zero ambiguity!).
- Transitions row back to `status = 'pending'`, clears `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `finished_at = NULL`, increments `version = COALESCE(version,1) + 1`, and **NEVER decrements or clears `claim_epoch`** (next claim will produce `old_epoch + 1`).
- Audits `job_requeued_stale_lease` with `{previous_claimed_by, expired_claim_epoch, recovered_at}`.
- `reclaim_expired_targets_once`: acquires locks in §P1a order (`admin_jobs` then `admin_job_targets ORDER BY kb_id, doc_id`), transitions expired `running` targets (`claim_expires_at <= clock_timestamp()`) to `state='pending'`, clears lease fields, preserves `claim_epoch` & `attempt`.

### 5.4 Fenced Finish & Failure Write-Back (`finish_job_fenced`, `fail_job_fenced`, `finish_job_target_fenced`)

- **Finish**: Replaces Stage <=6's unfenced `latest.status = JOB_STATUS_SUCCEEDED` ORM mutation! Must execute conditional CAS `UPDATE admin_jobs SET status='succeeded', result=:res, error_message=NULL, claimed_by=NULL, claim_expires_at=NULL, last_heartbeat_at=clock_timestamp(), finished_at=clock_timestamp(), version=COALESCE(version,1)+1, updated_at=clock_timestamp() WHERE id=:id AND status='running' AND cancel_requested=FALSE AND claim_epoch=:epoch AND claimed_by=:worker_id AND claim_expires_at IS NOT NULL AND clock_timestamp() < claim_expires_at`.
- **On `0` rows affected**:
  - Do NOT overwrite `result`/`status`/`error_message`.
  - Write best-effort non-mutating audit `job_stale_finish_rejected` with `{attempted_worker_id, attempted_claim_epoch}`.
  - Skip `_write_job_log(..., action="job_succeeded")`.
- **Exception / Timeout Path (`fail_job_fenced`)**:
  - Replaces Stage <=6's unfenced `failed.status = JOB_STATUS_FAILED` in `except Exception`!
  - First stop heartbeat thread (`stop_event.set(); heartbeat_thread.join(timeout=1)`).
  - Execute conditional CAS `UPDATE admin_jobs SET status='failed', error_message=:msg, claimed_by=NULL, claim_expires_at=NULL, last_heartbeat_at=clock_timestamp(), finished_at=clock_timestamp(), version=COALESCE(version,1)+1, updated_at=clock_timestamp() WHERE id=:id AND status='running' AND cancel_requested=FALSE AND claim_epoch=:epoch AND claimed_by=:worker_id AND claim_expires_at IS NOT NULL AND clock_timestamp() < claim_expires_at`.
  - If `0` rows affected (because lease expired, another worker reclaimed with `epoch+1`, or job was cancelled): **ZERO** mutation to `admin_jobs`, **ZERO** auto-retry scheduling, **ZERO** `_write_back_terminal_failure`, audit `job_stale_failure_rejected`.
  - On genuine execution timeout (`JOB_EXECUTION_TIMEOUT_SECONDS`), set `lease_lost_event` and only attempt `fail_job_fenced` for this exact `(worker_id, claim_epoch)`. If the timed-out worker thread subsequently wakes up from a stalled I/O call (`F-J02-01`), both its checkpoint hook and `finish_job_fenced`/`fail_job_fenced` reject with `0` rows affected without disturbing `epoch+1`.

---

## 6. Frozen Batch Targets, Parent Aggregation, Selective Retry & Cancel (`J2` / `J2a` / `F-J04-01..05`)

### 6.1 Acceptance Validation & Canonical Frozen `admin_job_targets` Creation

- **Explicit Empty `doc_ids: []` Rejection (`F-J04-05`, Go `adminstore/jobs.go` & `admin_jobs_native.go`)**:
  - In `POST /api/v1/admin/jobs/build-graph` and `POST /api/jobs/build-graph` (and `adminstore.CreateJob`):
    - Inspect whether `"doc_ids"` was explicitly supplied (`payload` has key `"doc_ids"` OR `publicGraphBuildPayload.DocIDs != nil`).
    - If supplied: MUST be a non-empty JSON/string array containing at least one non-empty trimmed string; if `[]`, all-whitespace `[" "]`, or wrong type -> fail BEFORE database transaction with `ErrJobValidation` (`400 INVALID_BODY`, `detail: "EMPTY_DOC_IDS_NOT_ALLOWED"`), inserting **0** `admin_jobs` and **0** `admin_job_targets` rows.
    - Deduplicate trimmed `doc_ids` preserving first-seen canonical order, write deduplicated slice back into frozen `payload["doc_ids"]`, require non-empty `KBID`, and inside the SAME `CreateJob` PG transaction insert 1 row per unique `doc_id` into `admin_job_targets` (`job_id, kb_id, doc_id, state='pending', claim_epoch=0, attempt=0`) ordered cleanly.
  - **Compatibility with existing omitted-`doc_ids` smoke tests (`check_jobs_api.py`, `check_build_graph_job_flow.py`)**: when `"doc_ids"` key is omitted (`nil`), preserve existing smoke acceptance unless `req.RejectOmittedEmptyDocIDs` is `true` (when `true`, resolve active non-deleted docs in `kb_id` and reject with `ErrJobValidation` if `0` active docs exist — proving `F-J04-05` omitted-empty branch without breaking `check_jobs_api.py`).
  - **No Post-Accept Target Set Expansion (`F-J04-02..04`)**: there is NO public or internal API to append new `doc_id`s to an existing `job_id`'s `admin_job_targets`; any `AddJobTargets` / batch-expansion call returns `ErrJobValidation` (`JOB_TARGETS_FROZEN`).

### 6.2 Parent Aggregation (`AggregateJobTargets` in Go & Python)

- Locks `admin_jobs` (`id = :job_id`) first, then `SELECT ... FROM admin_job_targets WHERE job_id = :job_id ORDER BY kb_id ASC, doc_id ASC FOR UPDATE` (strict §P1a order).
- If `len(targets) == 0`: no-op (single-job legacy lifecycle applies unchanged).
- Computes deterministic summary fields from targets:
  - `total`, `pending_ids`, `running_ids`, `succeeded_ids`, `failed_ids`, `cancelled_ids`, `skipped_noop_ids`, `no_op_count`
- Transition & outcome rules:
  - If any target is in `('pending', 'running')`: parent remains non-terminal (`pending` if none have run yet or awaiting first claim, otherwise `running`; `finished_at = NULL`), `outcome = "in_progress"`.
  - When ALL targets are in terminal states `('succeeded', 'failed', 'cancelled')`:
    - If `len(failed_ids) > 0`: parent `status = 'failed'`, `outcome = "partial_success"` if `len(succeeded_ids) > 0` else `"failed"`.
    - Else if `len(cancelled_ids) > 0`: parent `status = 'cancelled'`, `outcome = "partial_success"` if `len(succeeded_ids) > 0` else `"cancelled"`.
    - Else (`len(succeeded_ids) == total`): parent `status = 'succeeded'`, `outcome = "no_op"` if `no_op_count == total` else `"succeeded"`.
  - Writes summary object (`total, succeeded_ids, failed_ids, cancelled_ids, skipped_noop_ids, no_op_count, counts, outcome`) into `admin_jobs.result` (merged without dropping `runtime` if present) and bumps `version = COALESCE(version,1) + 1`, `finished_at = db_now`.
  - Repeated calls on an already-aggregated parent are idempotent (preserve same `status` and target counts).

### 6.3 Target-Aware `RetryJob` (`F-J04-01`, Go `adminstore/jobs.go` + `JobService.retry_job`)

- `JobRetryRequest` gains optional `TargetDocIDs []string` (exposed optionally via JSON body `{ "target_doc_ids": [...] }` on `POST /api/v1/admin/jobs/{id}:retry`; empty/invalid body tolerates empty-body `POST` callers like `check_jobs_api.py`).
- Single transaction (locking `admin_jobs` then `admin_job_targets`):
  - Re-validates parent `status IN ('failed', 'cancelled')` (`ErrJobInvalidTransition` otherwise) and `ExecutionPlane == 'user'` on public route.
  - Enforces `retry_count < max_retries`; if `retry_count >= max_retries`, returns `ErrJobMaxRetriesReached` (`400 JOB_MAX_RETRIES_REACHED`) with zero changes to `retry_count`, `run_round`, `claim_epoch`, `status`, or targets.
  - When `admin_job_targets` exist for `job_id`:
    - If `TargetDocIDs` provided: deduplicate trimmed IDs; validate EVERY requested ID belongs to `job_id` AND has `state IN ('failed', 'cancelled')` (reject missing or `'succeeded'` target with `ErrJobValidation`, zero changes).
    - If `TargetDocIDs` omitted: select all targets currently in `('failed', 'cancelled')`; if none exist, return `ErrJobInvalidTransition`.
    - Reset ONLY selected targets to `state = 'pending'`, `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `finished_at = NULL`, `error_message = NULL`, `result = NULL` — **preserving each target's `claim_epoch` and `attempt` and NEVER modifying already-`succeeded` targets**.
  - Update parent `admin_jobs` in the SAME transaction:
    - `retry_count = retry_count + 1`
    - `run_round = COALESCE(run_round, 1) + 1`
    - `version = COALESCE(version, 1) + 1`
    - `status = 'pending'` (**NEVER `'running'` until worker claims!** `F-J04-01`)
    - `cancel_requested = FALSE`
    - `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `finished_at = NULL`, `error_message = NULL`, `result = NULL`
    - **NEVER resets or decrements `claim_epoch`**.

### 6.4 Target-Aware Idempotent `CancelJob` (`F-J04-01`, Go `adminstore/jobs.go` + `JobService.cancel_job`)

- `JobCancelRequest` gains optional `TargetDocIDs []string` (optional JSON body `{ "target_doc_ids": [...] }` on `POST /api/v1/admin/jobs/{id}:cancel`; empty body supported identically for `check_jobs_api.py`).
- Single transaction (locking `admin_jobs` then `admin_job_targets`):
  - If `current.Status == 'cancelled'` AND `TargetDocIDs` is empty (or all requested targets are already `'cancelled'`): **return stable current `JobItem` idempotently (`200 OK`)** without erroring (`F-J04-01` duplicate cancel), preserving target sets and auditing `job_cancel_idempotent` or no-op. (Note: `check_jobs_api.py` accepts `200` on cancel and handles already-terminal `400`; `succeeded` and `failed` parent jobs still return `ErrJobInvalidTransition -> 400 INVALID_JOB_STATUS`!).
  - If `TargetDocIDs` omitted on `pending`/`running` job: sets `cancel_requested = TRUE`, cancels all non-terminal targets (`pending`/`running` -> `state = 'cancelled'`, clears `claimed_by`/`claim_expires_at`, preserves `succeeded`/`failed` targets), clears parent `claimed_by`/`claim_expires_at`, bumps `version`, and derives parent终态 via aggregation rules (`cancelled`, or `failed` with cancelled set preserved if a target had already failed; `finished_at = db_now`).
  - If `TargetDocIDs` provided: validates all IDs belong to `job_id`, cancels non-terminal matching targets (`succeeded`/`failed` targets untouched), clears active target leases immediately, bumps parent `version`, and runs `AggregateJobTargets` (so if all targets are now terminal, parent reaches `cancelled`/`failed`, otherwise stays `running`).

### 6.5 HTTP Compatibility & `GET /api/v1/admin/jobs/{id}` Projection

- `writeAdminJobMutationResult` preserves exact HTTP status/error_code contracts pinned by `admin_jobs_native_test.go`:
  - `ErrJobNotFound` -> `404 NOT_FOUND`
  - `ErrJobValidation` -> `400 INVALID_BODY` (with optional `"detail"` such as `"EMPTY_DOC_IDS_NOT_ALLOWED"` or `"JOB_TARGETS_FROZEN"` without altering `"error_code": "INVALID_BODY"` and NEVER returning `409`)
  - `ErrJobInvalidTransition` -> `400 INVALID_JOB_STATUS`
  - `ErrJobMaxRetriesReached` -> `400 JOB_MAX_RETRIES_REACHED`
- `JobItem` JSON gains additive read fields: `claim_epoch`, `run_round`, `version`, `cancel_requested`, and (when targets exist / requested on detail) optional `targets: []JobTargetItem` + `target_summary`.

---

## 7. Observable Verification Matrix (`OV7-01` .. `OV7-07`)

Implementation in `$WT7` MUST prove all 7 rows before Stage 7 closure:

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV7-01` | Migration & Rollback + PG Constraints | `migrate_job_fencing_epoch.py` `--dry-run` -> `migrate` -> idempotent `migrate` -> `--dry-run` rollback -> `rollback` -> idempotent `rollback` -> re-`migrate` on disposable PG16 + `12/12` rollback smoke + SQLSTATE `23514` (`claim_epoch=-1`, `run_round=0`, `version=0`, invalid target `state='bogus'`, `attempt=-1`) & `23505` duplicate `(job_id, doc_id)`. |
| `OV7-02` | `F-J01-01` Competing Claim & Reclaim | Barrier-synchronized dual workers `W1`/`W2` compete on `pending` job/target: exactly `1` winner gets `claim_epoch = 1`, loser runs `0` steps; advance/expire lease -> `reclaim` sets `pending` keeping `claim_epoch = 1` -> `W2` claims `claim_epoch = 2`; stale `W1` `renew_job_lease` and `finish_job_fenced` both update `0` rows & leave `W2`'s row intact. |
| `OV7-03` | `F-J01-02` Strict `P < L` Boundary | Separate baselines against real PG `clock_timestamp()`: before `L` (`P < L`), `W1` extends lease & `reclaim` skips (`0`); at `P == L` (`clock_timestamp() >= L` / expired `claim_expires_at = clock_timestamp()`), `renew_job_lease` returns `0` rows/`False`, heartbeat exits + sets `lease_lost_event`; `reclaim` succeeds (`epoch = 2`); stale `W1` finish/fail returns `0` rows. |
| `OV7-04` | `F-J02-01` Timeout Isolation | Worker `W1/e1` paused past execution timeout & lease expiry; `W2/e2` reclaims & finishes; delayed `W1/e1` wake-up fails checkpoint & fenced write-back with `0` DB mutations to `W2/e2`'s succeeded row/result. |
| `OV7-05` | `F-J04-01` Selective Retry & Exhaustion & Repeat Cancel | Frozen `{A=succeeded, B=failed}` (`max_retries=R`): selective `:retry` (`target_doc_ids=["B"]`) bumps `(retry_count, run_round, version)` in 1 TX, sets parent & `B` to `pending` (NOT `running`), preserves `A=succeeded`, increments `B.claim_epoch` ONLY after worker claims; `(R+1)`th retry returns `400 JOB_MAX_RETRIES_REACHED` with counters unchanged; duplicate `:cancel` on `{B}` / cancelled job returns stable `200`. |
| `OV7-06` | `F-J04-02`, `03`, `05` Batch & Empty `doc_ids=[]` | Explicit `doc_ids: []` (and whitespace `[" "]`, and explicit `RejectOmittedEmptyDocIDs` empty-KB test) rejected with `400 INVALID_BODY` (`0` DB rows created); duplicate `doc_ids: ["d2","d1","d2"]` deduplicated into frozen `admin_job_targets` (`total=2`); `{A=succeeded, B=failed, C=cancelled}` aggregates to `status='failed'`, `outcome='partial_success'`, exact IDs & counts, idempotent on re-run; batch expansion rejected (`0` rows added). |
| `OV7-07` | Cross-Runtime Regression + Hygiene | Offline Go `-race` (`0` fail), Python units + Stage 7 AST selfcheck (`db_findings=0 real_findings=0`), frontend offline + triple `tsc --noEmit --incremental false`, all `5` Real-PG Go `-race` L2 suites (`0` skip, `0` fail), live `-race` Go gateway ↔ Python `JobService` ↔ PG16 probes `J1`–`J6` (including Stage 5 `auth_version` revocation -> `AUTHORIZATION_REVOKED`), `0` lingering containers/processes/`/tmp/gi050*`. |
