# Stage 7 Step 7A.2 Non-Author Pre-Code Contract Review V2 (`GI-WO-050.01` + `GI-WO-050.02`)

- **Reviewer Role**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-22`
- **Target Contract V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_V2_20261122.md` (`31706` bytes, `242` lines, SHA-256 `9c7923fcf1166370de5018ded8c4d6943eb31ad38b7f0b5be22436d9466282c9`)
- **Preserved V1 Contract (Verified Unmodified)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_20261122.md` (`28183` bytes, `239` lines, SHA-256 `1ae6b81c294953372f0c486681d7d41b370ba9422222506b89c99ee4f35e550b`)
- **Preserved V1 Review (Verified Unmodified)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_CONTRACT_REVIEW_20261122.md` (`11799` bytes, `74` lines, SHA-256 `fe22db1dbdde3c7bdf36ef0ca731ffee570079e8b695fd48399447c1b6f9b05a`)
- **Isolated Base Reference (`$WT6`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi045-doc-lifecycle` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `98` status entries untouched)
- **Target Worktree (`$WT7`) Status**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (`EXISTS: NO` at pre-code review freeze)
- **Verdict**: **`ACCEPT_GI_WO_050_01_02_CONTRACT_FOR_STAGE7B_IMPLEMENTATION`**

---

## 1. Authoritative Input & Pinned Hash Parity (`20/20` Verified, `0` Mismatches)

All `20` files pinned in Section 1 of Contract V2 (`4` formal specification documents + `16` `$WT6` source/test files) were hashed directly on `yuanhuan@10.200.37.122` via `python3 -I` `hashlib.sha256`:

| File | Bytes | SHA-256 | Match |
|---|---:|---|---|
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` | `OK` |
| `docs/system-redesign/prep08/JOB_CLAIM_OWNER_DECISION_V2_20261121.md` | `23423` | `b8e29eb1cae767756a71af31e1a1be9588201867c37603cc82d57cdd98bfcb64` | `OK` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` | `OK` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` | `OK` |
| `$WT6/backend/admin/models.py` | `15771` | `9c28be6d224cc0eec56ff3f15132a3cbdfd8ded54f98b6c161ac23c223654995` | `OK` |
| `$WT6/backend/admin/schemas/jobs.py` | `1969` | `db82d62574df8543b65d46793dfcdbed756c75e3bc1499a4dd2b2eefdf01fa8a` | `OK` |
| `$WT6/backend/admin/services/job_service.py` | `49006` | `07fd923c9be9b5b426b0794d33c6027e01034f9b3b8c2dbe6c5e60ac86a310e8` | `OK` |
| `$WT6/backend/admin/migrate_job_worker_lease.py` | `6776` | `c200be16e444c3adf6827198e7a60475b8386bafabe2606ff8e0979431891f5b` | `OK` |
| `$WT6/backend/admin/migrate_add_job_auth_version.py` | `6956` | `562f0bc3b3ce6a369014ab67b5cda21d99732e7d2795fbcee757977f0bfbe68a` | `OK` |
| `$WT6/backend/services/reindex_queue.py` | `18391` | `213819e8b2b76e1aac60da1fb4b6b6c9e64cf72c41a74f8b047bf3c7562c0970` | `OK` |
| `$WT6/backend/tests/run_migration_rollback_smoke.py` | `2829` | `c1f01588c39b8ae300ffc0994bf03c1c5acd672fcae453768febb6c24c1911b2` | `OK` |
| `$WT6/backend/tests/check_job_worker_unit.py` | `9087` | `004783e0b40c10153b92eee4444dc103e649e1c8902ce6d80fb7f36083df0198` | `OK` |
| `$WT6/backend/tests/check_jobs_api.py` | `6572` | `e3b228907a0c70cc817b2371f85eca33fea96ad279784d6df18420f601cdabe2` | `OK` |
| `$WT6/go-backend/internal/adminstore/jobs.go` | `25307` | `a95b8b01e1e7f8b6df1fd36f806dfb4f305cdc18250a94cba07eeed8701b935a` | `OK` |
| `$WT6/go-backend/internal/adminstore/jobs_test.go` | `7704` | `d4098deede171b62c3f1912e04874e8e19a3336c7b23ba1377643ff426faf419` | `OK` |
| `$WT6/go-backend/internal/adminstore/reindex_queue.go` | `16564` | `15a00e6e2d67a95f1871a62125013fb1a21c7e9241ddef6be2048006df94ceff` | `OK` |
| `$WT6/go-backend/internal/httpserver/admin_jobs_native.go` | `40882` | `cf1064dd9b8f56f43cb1d6179aad182685622a45da6b1d8573fecb3088338fa4` | `OK` |
| `$WT6/go-backend/internal/httpserver/admin_jobs_native_test.go` | `18544` | `888b51fdc7d872a5d304069c5fd94300d456fe741bd74620a305ba5298b44c4c` | `OK` |
| `$WT6/go-backend/internal/httpserver/internal_delegation_l2_pg_test.go` | `14280` | `8a938ea199f43342adef1a7a16960dd990bc0701a314a2cf5f03b4cd16c4b7a4` | `OK` |
| `$WT6/go-backend/internal/httpserver/orchestrator_handlers_test.go` | `62991` | `67b25ad6df22477838f82a32a3c803e0b21dbd1e63a626f390f49b8ba7b12a95` | `OK` |

---

## 2. Verification of V1 Blocker Closures (`4/4` Closed)

| V1 ID | Contract V2 Resolution | Verification Notes | Status |
|---|---|---|---|
| `BLOCKER-7A-01` | §3.1 (`L64-L72`), §3.2 (`L75-L81`), §3.4 (`L116`), `OV7-01`/`OV7-07` | (1) `AdminJob` explicitly forbids single-column `index=True` and ORM `CheckConstraint`s (preserving SQLite `ALTER TABLE ... DROP COLUMN` rollback per `ADV-6A-04`) and mandates `server_default=text(...)` on all 4 new `NOT NULL` columns (`0`, `1`, `1`, `false`) so raw `INSERT INTO admin_jobs` calls across `$WT6` (`backend/services/reindex_queue.py:314`, `build_graph_shadow_retry_driver.py`, `m5_wave3_handoff_driver.py`, `p6_disposable_pg_driver.py`) succeed on ORM-created DBs; `check_migrate_job_fencing_epoch_rollback_unit.py` explicitly verifies `Base.metadata.create_all()` + raw SQL inserts + rollback (`12/12` in `run_migration_rollback_smoke.py`). (2) `jobs_test.go` (`L195-L214`) `populatedJobScanner.Scan` explicitly gains `*int64`/`*bool` while preserving type-safe `default:` failures. (3) `internal_delegation_l2_pg_test.go` (`L24-L48`) `delegationL2JobTablesDDL` explicitly gains the 4 columns + PG `chk_admin_jobs_*` constraints, verified across all `5` Real-PG L2 suites under `OV7-07`. Grep across `$WT6` confirms no other Go/Python test DDL creates `admin_jobs` with `jobColumns` incompatibility. | **CLOSED** |
| `BLOCKER-7A-02` | §5.4 item 4 (`L171-L172`), `OV7-05` | Both `go-backend/internal/adminstore/reindex_queue.go` (`resetReindexJob`) and `backend/services/reindex_queue.py` (`_reset_failed_job`, `_reset_cancelled_job`) are pinned in §1 and mandated to reset `cancel_requested = FALSE`, bump `run_round = COALESCE(run_round, 1) + 1` and `version = COALESCE(version, 1) + 1`, and preserve monotonic `claim_epoch`, making previously cancelled `reindex_chunks` jobs claimable on reset. | **CLOSED** |
| `BLOCKER-7A-03` | §6.1 (`L183-L190`), `OV7-06` | `buildPublicGraphBuildJobCreateRequest` (`admin_jobs_native.go:859`) explicitly checks `payload.DocIDs != nil` and omits `"doc_ids"` from `jobPayload` when `"doc_ids"` is omitted in JSON (preserving `orchestrator_handlers_test.go:254,292,342,351` and `check_jobs_api.py`), inspects raw JSON keys to distinguish explicit `"doc_ids": []` / `[" "]` / `"doc_ids": null` (rejected with `400 INVALID_BODY` before `CreateJob`), and trims/deduplicates non-empty `doc_ids` preserving canonical order. `CreateJob` additionally guards key presence, non-array/null/empty/whitespace values (`0` rows on failure), and optional `RejectIfResolvedEmptyDocIDs` (`F-J04-05`). | **CLOSED** |
| `BLOCKER-7A-04` | §5.4 items 1–3, 5 (`L158-L174`), `OV7-04`, `OV7-05`, `OV7-07` | (1) Introduces fenced target transitions (`finish_job_target_fenced` and `fail_job_target_fenced`) and prohibits target-backed jobs (`> 0` rows in `admin_job_targets`) from bypassing `aggregate_job_targets(db, job_id)` in §P1a order. (2) Locks `JobService._schedule_retry`'s delayed `_runner()` with an atomic CAS on `(id, status='failed', cancel_requested=FALSE, retry_count=:retry_attempt, version=:expected_version)`, reopening only failed targets when target-backed and aborting with zero mutation on `0` rows. (3) Separates `abandoned_event` (or post-exception closure signaling) on `JobExecutionTimeoutError` so the supervisor's legitimate `P < L` `fail_job_fenced` CAS is not short-circuited while expired/reclaimed workers fail CAS (`0` rows) and delayed threads cannot emit late checkpoints. (4) Explicitly scopes mock updates for `backend/tests/check_job_worker_unit.py` (`_check_run_next_pending_job_once`, `_check_run_next_pending_job_once_when_empty`, `_check_recover_stale_running_jobs_once`) without weakening assertions, plus new `check_job_fencing_unit.py`. | **CLOSED** |

---

## 3. Verification of Advisories (`3/3` Closed) & Non-Waiver Boundary

1. **`ADV-7A-01` (Closed — §6.4 `L218`, `OV7-05`)**: Target-scoped `:cancel` with `len(TargetDocIDs) > 0` explicitly checks all requested IDs belong to `job_id` and returns `200 OK` idempotently when all requested targets are already `'cancelled'`, even if another target is `'failed'` and parent `status == 'failed'`. Non-cancellable `'succeeded'`/`'failed'` targets without any cancellable target return `ErrJobInvalidTransition`.
2. **`ADV-7A-02` (Closed — §1 `L23`, §6.5 `L228`)**: `backend/admin/schemas/jobs.py` is pinned in §1, and both Go `JobItem` and Python `schemas/jobs.py` / `JobService._to_item` expose the additive fields (`claim_epoch`, `run_round`, `version`, `cancel_requested`, `targets`, `target_summary`) with defaults backward-compatible for legacy rows and unit tests.
3. **`ADV-7A-03` (Closed — §6.1 `L182`)**: Explicitly scopes `doc_ids` validation and `admin_job_targets` row creation strictly to `job_type == "build_graph"` (`clear_kb` and `reindex` unaffected).
4. **Non-Waiver Boundary (§2 `L45-L56`)**: Accurately carries forward all `JOB_CLAIM_OWNER_DECISION_V2_20261121.md` `NOT_PROVED` items (strict WAL-commit-instant `C < L` under arbitrary kernel/VM freeze, durable client-unknown outcome operation-ID ledger, `GI-WO-050.03..050.07` publication/staging/swap/GC, and formal `C-JOB`/`C-DATA` signoff).

---

## 4. Non-Blocking Stage 7B Implementation Notes

1. **`NOTE-7A-V2-01` (`admin_jobs_native.go` handler & response envelope)**: In `$WT6/go-backend/internal/httpserver/admin_jobs_native.go`, the public `/api/graph/build` handler is `buildNativeGraphBuildJobHandler` (`L662-L755`), which reads raw request bytes into `body` (`L686`) before decoding `publicGraphBuildPayload` (`L694-L696`) and returns `marshalAPIResponse(http.StatusBadRequest, ..., map[string]string{"error_code": "INVALID_BODY", ...})` (`L742-L747`). In `$WT7`, inspect raw JSON keys from `body` to catch explicit `"doc_ids": null` / `[]` / `[" "]` and include `"error_code": "INVALID_BODY"` alongside `"detail": "EMPTY_DOC_IDS_NOT_ALLOWED"` inside the error data map so both `admin_jobs_native_test.go` and §6.1 assertions hold simultaneously.
2. **`NOTE-7A-V2-02` (`§P1a` lock order on target operations)**: Ensure `claim_job_target`, `finish_job_target_fenced`, and `fail_job_target_fenced` (whenever they read/gate on `admin_jobs` inside a transaction) lock `admin_jobs` (`ORDER BY id ASC`) strictly **before** `admin_job_targets` (`ORDER BY kb_id ASC, doc_id ASC`), preventing cross-path lock-order inversion against `CancelJob`, `RetryJob`, and `AggregateJobTargets`.

---

## 5. Verdict & Audit Integrity Confirmation

- **Pre-Code Verdict**: **`ACCEPT_GI_WO_050_01_02_CONTRACT_FOR_STAGE7B_IMPLEMENTATION`**
- **Scope Integrity**: Strictly read-only audit; zero edits to V1 artifacts, `$WT3..$WT6`, main repo business source directories, `docs/ENTERPRISE_ROADMAP_CHECKLIST.md`, `.env`, or containers (`MAIN_CODE_STATUS: M docs/ENTERPRISE_ROADMAP_CHECKLIST.md`, `$WT6: 98` entries, `$WT7` not yet created).
