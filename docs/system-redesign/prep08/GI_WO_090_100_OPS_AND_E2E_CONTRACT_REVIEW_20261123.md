# Stage 12 Pre-Code Non-Author Contract Review (`GI-WO-090.01..03`, `GI-WO-100.01..03`)

- **Reviewed Contract**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_20261123.md` (`30622` B, `197` lines, SHA-256 `6e45e9960b8cdb60b17d1f09a8779ae3d32ab33f1c024c60dcecc7b0c5e7b617`)
- **Base Worktree Audited (Read-Only)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (`$WT11`, `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `160` status entries; `$WT12` confirmed absent)
- **Review Date**: `2026-11-23`
- **Reviewer**: `gi_nonauthor_reviewer` (strictly read-only pre-code contract review)
- **Verdict**: **`CHANGES_REQUIRED`** (`3` blocking defects: `BLOCKER-12A-01`..`03`; `3` advisories: `ADV-12A-01`..`03`)

---

## 1. Baseline Hash, Worktree & Boundary Audit

1. **Section 1 Hash & Size Verification (`27/27` Exact Match)**:
   - All `9/9` Stage 2–4 frozen files + `go-backend/internal/adminstore/config_global_authz.go` (`ac7766b5...`), all `4/4` Python internal-route inventory files (`7` routes), and all `14/14` `$WT11` target sizes & SHA-256 digests match disk byte-for-byte (`TOTAL_CHECKED=27 MISMATCHES=0`).
   - `$WT12` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi090-100-ops-e2e`) does not exist; `$WT11` stays at `160` entries; main repository code (`go-backend backend frontend`) has `0` dirty entries.
2. **Honest `NOT_PROVED` / Layered Delivery Alignment (`GI-WO-100.01..03`, §5.2–§5.3)**:
   - Contract V1 cleanly separates Layer 1 (offline), Layer 2 (disposable PG16 + compiled `-race` `cmd/api` + isolated doubles, explicitly emitting `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"` and keeping failed/timed-out samples in latency/quality denominators), and Layer 3 (`NOT_PROVED` / `HOLD`: live external Neo4j/Milvus/LLM, live Chromium Playwright E2E, ALL unsigned `C-*` contracts in `DEVELOPMENT_ACCEPTANCE_ORDERS.json`, shared-dev/prod cutover, `git commit`/`push`/merge, pre-existing `main HEAD` failures, and deferred `B09`–`B11`). No false §7.3 closure is claimed.

---

## 2. Numbered Blockers (`CHANGES_REQUIRED`)

### `BLOCKER-12A-01`: Drain Lease Invalidation Orphans `running` Jobs/Targets/Generations & Lacks Global Lock Ordering (`GI-WO-090.02`, `F-O01-03`, `F-O01-04`, `F-J02-01`)
- **Defect 1 (Orphaned `admin_jobs` / `admin_job_targets` Violate Restart Recovery)**:
  - Contract §3.2 (line 126) specifies that on drain timeout (`not joined`) or `invalidate_owned_leases=True`, `ops_drain_service.py` increments `admin_jobs.claim_epoch` and `admin_job_targets.claim_epoch` while setting `claim_expires_at = NULL, claimed_by = NULL` — **without resetting `admin_jobs.status = 'pending'` / `admin_job_targets.state = 'pending'`**.
  - Verified directly in `$WT11/backend/admin/services/job_service.py`:
    - `claim_job` (`lines 1097, 1114`) only selects `status = 'pending'`.
    - `recover_stale_running_jobs_once` (`lines 765-767`) only recovers `WHERE status = 'running' AND claim_expires_at IS NOT NULL AND claim_expires_at <= clock_timestamp()`.
    - `reclaim_expired_targets_once` (`lines 902-904`) only reclaims `WHERE state = 'running' AND claim_expires_at IS NOT NULL AND claim_expires_at <= clock_timestamp()`.
  - Clearing `claim_expires_at = NULL` while leaving `status = 'running'` / `state = 'running'` creates permanently unrecoverable orphan rows that violate `GI-WO-090.02` (`"重启可恢复"`).
- **Defect 2 (Orphaned `running` `docqa_generations` Rows)**:
  - Contract §3.1 (line 116) and §3.2 (line 126) increment `docqa_generations.generation_epoch` and clear `claimed_by = NULL, lease_expires_at = NULL` while leaving `state = 'running'`.
  - In `$WT11/go-backend/internal/adminstore/generations.go:731` (`ClaimGeneration`) and `backend/services/generation_service.py:541` (`claim_generation`), only `state == 'accepted'` is claimable, and `reap_expired_generations_once` (`generation_service.py:911-912`) checks `lease_expires_at <= clock_timestamp()`. Leaving `state = 'running'` with `lease_expires_at = NULL` makes the generation unclaimable and delays lease-expiry reaping until `no_progress_deadline`/`absolute_deadline`.
- **Defect 3 (Missing Stage 7 & Stage 10 Lock Ordering)**:
  - Neither `InvalidateActiveLeasesOnDrain` (§3.1) nor `ops_drain_service.py` (§3.2) specifies the global lock order before mutating rows: Stage 10 requires `admin_users ORDER BY id ASC` BEFORE `docqa_generations ORDER BY generation_id ASC` (`generations.go:331`, `generation_service.py:865`), and Stage 7 requires `admin_jobs` BEFORE `admin_job_targets ORDER BY kb_id ASC, doc_id ASC` (`jobs.go:617`).
- **Required V2 Fix**:
  1. In `ops_drain_service.py` for non-terminal claimed `admin_jobs` / `admin_job_targets`: lock `admin_jobs` -> `admin_job_targets (ORDER BY kb_id ASC, doc_id ASC)`, set `status = 'pending'` / `state = 'pending'`, `claim_epoch = claim_epoch + 1`, `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `version = COALESCE(version, 1) + 1`, so restart cleanly re-claims at the bumped `claim_epoch` while stale-epoch external threads are fenced (`0` mutations).
  2. In both `adminstore.InvalidateActiveLeasesOnDrain` and `ops_drain_service.py` for owned non-terminal `running` `docqa_generations`: acquire `admin_users (ORDER BY id ASC)` -> `docqa_generations (ORDER BY generation_id ASC)` and transition owned `running` rows via `terminateLockedGenWithFailureTx` / `_terminate_locked_gen_with_failure` (`state = 'failed'`, `error_code = 'GENERATION_LOST'`, `generation_epoch = generation_epoch + 1`, `claimed_by = NULL`, `lease_expires_at = NULL`, terminal `failed` `docqa_stream_events` row, and `same_tx` audit) — or leave/reset strictly unstarted `'accepted'` rows as `'accepted'` with bumped epoch.

---

### `BLOCKER-12A-02`: `GI-WO-090.01` `write_freeze` Writer Wiring Missing, PG-Unavailable Fail-Closed Ambiguity, `ops_protocol_state` Lock Order Unpinned, and `main.py` Startup `init_db()` Conflict (`F-O01-01`, `O1`)
- **Defect 1 (No Open Go or Python Writers Wired to Enforce `write_freeze`)**:
  - §2.2 (line 81) introduces `assert_writers_allowed(db, state_key)`, and §2.3 (line 94) mentions *"Optional `OpsWriteFreezeGuard(cfg, store, logger, next)` in `httpserver`"*, yet **zero** concrete existing writers are specified to check `write_freeze`:
    - Neither `job_service.py` (`create_job`, `claim_job`, `run_next_pending_job_once`, `run_job`), `publication_service.py` (`write_revisions_fenced`, `stage_publication_manifest`, `commit_publication`), nor `generation_service.py` (`create_or_get_generation`, `claim_generation`, `append_stream_event_fenced`, `complete_generation_fenced`) is specified to call `assert_writers_allowed(db)`, and `publication_service.py` / `generation_service.py` are not even listed in §6 deliverables.
    - Labeling `OpsWriteFreezeGuard` `"Optional"` in `httpserver` without pinning wiring inside `handlers.go` (`registerRoutes`) / `server.go` (`New`) AND without `adminstore` write-path `IsWriteFrozen` enforcement leaves both direct `registerRoutes`-mounted tests and open background/store writers able to mutate during `write_freeze = true` (`F-O01-01`: `"阻止开放writer"`).
- **Defect 2 (Authz Order, Exempt Routes & PG-Down / Nil-Store Fail-Closed Unspecified)**:
  - §2.3 line 94 exempts *"explicit switchover/replay recovery routes when authorized"*, which mixes pre-auth HTTP middleware with authorization (Go exposes zero switchover HTTP routes, and pre-auth middleware cannot evaluate `"when authorized"` before `guard.wrap` / `AuthorizeGlobalAuditWithAuthVersion`).
  - §2.3 line 93 specifies `ErrOpsWriteFrozen` only when *"table/row is missing or `write_freeze=true` or `switchover_state` is ..."*, without specifying fail-closed behavior when `OpsWriteFreezeCheckEnabled == true` and **`adminStore == nil` or PG query fails/times out** (likewise in Python `assert_writers_allowed(db)` on DB failure/missing table). Must explicitly fail closed (`503 WRITE_FREEZE_UNAVAILABLE` / `ADMIN_STORE_UNAVAILABLE` + `RecordRejectionAudit` falling back to spill), NEVER fail open.
- **Defect 3 (`ops_protocol_state` Lock Rank Unpinned)**:
  - No lock rank is defined for `ops_protocol_state` relative to `admin_users`, `admin_jobs`, `docqa_generations`, `publication_manifests`, and `audit_event_ledger`. Any writer locking business rows first and then checking/locking `ops_protocol_state` risks AB-BA deadlocks with `begin_controlled_migration` / `request_protocol_rollback`.
- **Defect 4 (`backend/main.py` Startup `init_db()` Violates §1.1 #4 / `O1`)**:
  - Contract §1.1 #4 prohibits `backend/main.py:startup_event` from auto-running schema migrations or auto-modifying business data, yet `$WT11/backend/main.py:156` unconditionally calls `init_db()`, which executes `Base.metadata.create_all(bind=engine)` (auto-creating `ops_protocol_state` if added to `models.py`!) and `_ensure_admin_config_unique_key()` (`DELETE FROM admin_configs ...` + `CREATE UNIQUE INDEX ...`). Contract §2.2 also specifies `validate_startup_protocol_compatibility` without wiring/gating it in `startup_event` or replacing/gating `init_db()`.
- **Required V2 Fix**:
  1. Make `OpsWriteFreezeGuard` non-optional when `OpsWriteFreezeCheckEnabled=true`, specify exact placement in `handlers.go` (`registerRoutes`) + `server.go`, specify exact exempt routes (e.g. `/health`, `/api/v1/admin/audit/events/replay` which still passes through its handler authz), and require fail-closed `503` + `RecordRejectionAudit` when `store == nil` or PG query fails. Wire `IsWriteFrozen` / `assert_writers_allowed` explicitly into open Go (`adminstore` mutations or `httpserver`) and Python (`job_service.py`, and if applicable `publication_service.py` / `generation_service.py` with explicit opt-in/table-presence guard matching `OpsWriteFreezeCheckEnabled` so prior Stage 4–11 offline tests stay green when no freeze is active, failing closed whenever `write_freeze=true` or switchover enforcement is enabled).
  2. Pin `ops_protocol_state` as **Rank 0** (checked read-only before `BEGIN` / any `FOR UPDATE` row lock, or locked strictly before `admin_users -> business tables -> audit_event_ledger`).
  3. Explicitly define how `backend/main.py:startup_event` avoids auto-DDL/auto-DML (`init_db()` gated off under controlled startup mode) and calls read-only `validate_startup_protocol_compatibility` under an explicit opt-in/env flag (preserving existing offline FastAPI import/route tests).

---

### `BLOCKER-12A-03`: `GI-WO-090.03` Reconciliation Supervisor Fails on Partial GC Retry (`state='cleaning'`, `F-L04-01`)
- **Exact Defect in Contract V1**:
  - §4.1 Step 4 (line 144) asserts: *"For eligible unheld expired manifests: acquires fenced `claim_manifest_for_gc` and executes `publication_service.reconcile_manifest_gc(db, ..., deleters=deleters)`. Partial leg failure (`F-L04-01`) leaves `full_purged=False`; second sweep completes remaining legs and marks `full_purged=True`; third sweep is an exact `replayed=True` no-op."*
  - Verified directly in `$WT11/backend/services/publication_service.py:1072`: `claim_manifest_for_gc` explicitly rejects any manifest with `str(manifest.state) != "retired"` (`reason="NOT_RETIRED_OR_CURRENT"`).
  - After Sweep #1 claims a retired manifest (`state='cleaning'`, `cleaning_epoch=1`, `cleaning_claimed_by=cleaner_id`) and suffers a partial failure in `reconcile_manifest_gc`, the manifest remains in **`state='cleaning'`**, NOT `'retired'`. Therefore, Sweep #2 calling `claim_manifest_for_gc` will always fail with `NOT_RETIRED_OR_CURRENT` and never finish `F-L04-01`! Conversely, calling `reconcile_manifest_gc` on `'cleaning'` rows without re-checking holds/pins/targets/stagings would violate `F-L05` if a restore/hold occurred after Sweep #1.
- **Required V2 Fix**:
  - Explicitly specify per-state handling in `ops_reconcile_supervisor.py` Step 4:
    1. `state == 'retired'`: call `publication_service.claim_manifest_for_gc(...)`, then `reconcile_manifest_gc(...)` if claimed.
    2. `state == 'cleaning'` with `full_purged == False`: in Stage 8 `P1a` lock order (`document_publications -> publication_manifests -> publication_reader_pins -> admin_job_targets -> document_upload_stagings`), re-verify zero `legal_hold`/`history_hold`, zero active `publication_reader_pins`, `retention_until <= now`, zero live `AdminJobTarget`, and zero matching `staged`/`bound` `document_upload_stagings` (deferring with alert on any protection hit per `F-L05`), then resume `reconcile_manifest_gc` using the active `(cleaning_claimed_by == cleaner_id, cleaning_epoch)` (or authorized orphan takeover bumping `cleaning_epoch` while preserving `done`/`skipped` `publication_gc_ledger` legs).
    3. `state == 'purged'` with `full_purged == True`: skip / verify `replayed=True` with `0` extra deleter calls.

---

## 3. Non-Blocking Advisories (Fix in V2 Together with Blockers)

1. **`ADV-12A-01` (§1.2 vs §6 Deliverable Classification Consistency)**:
   - Section 1.2 mixes unmodified read-only baseline dependencies (`backend/services/quality_evaluator.py`, `frontend/src/services/generationSession.ts`, `frontend/src/services/docQa.ts`) with Stage 12 editable targets, and omits `publication_service.py` / `generation_service.py` from §6. Split §1.2 into *Read-Only Baseline Dependencies* vs *Editable Stage 12 Targets* and align §6 with whichever Python/Go writers enforce `write_freeze` in `BLOCKER-12A-02`.
2. **`ADV-12A-02` (`generationStreamHub` Drain Signal & `registerRoutes` Signature Compatibility)**:
   - Because `net/http.Server.Shutdown(httpCtx)` returning `context.DeadlineExceeded` (`F-O01-03`) does NOT cancel active handler `r.Context()` in Go, specify in §3.1 that `generationStreamHub.Drain(genCtx)` closes an internal drain signal (`drainCh`) observed inside `handleDocQAGenerationEventsSSE` (`generations_native.go`) so active SSE handlers terminate cleanly within `genCtx`.
   - Explicitly preserve `registerRoutes(...)`'s existing variadic signature (`30+` test callers in `go-backend/internal/httpserver/*_test.go`), passing Server drain/freeze hooks via an internal `registerRoutesForServer(...)` helper, and note backwards-compatible `Server.Shutdown(ctx)` behavior (`server_test.go` / `app_test.go` added cleanly).
3. **`ADV-12A-03` (`check_migration_cleanup_guards.py` SQLite Isolation & Dialect Gate Compliance)**:
   - Remind Step 12B in §1.1 that any new `backend/tests/check_*.py` calling `create_all(` or `create_engine(` (`check_migrate_ops_control_plane_rollback_unit.py`, `check_ops_and_e2e_unit.py`) MUST pin a real temporary `GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL` (`sqlite:///`), an `engine.dialect.name != "sqlite"` fail-closed gate, and zero bare `DATABASE_URL` literals so `run_unified_boundary_guards.py` introduces zero new `migration_cleanup` violations.

---

## 4. Verdict

**`CHANGES_REQUIRED`** — Revise the Stage 12 Vertical Contract as V2 (keeping V1 `6e45e996...` and this V1 Review unmodified on disk) to close `BLOCKER-12A-01`, `BLOCKER-12A-02`, and `BLOCKER-12A-03` plus `ADV-12A-01..03`.
