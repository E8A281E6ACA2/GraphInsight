# Stage 12 Vertical Contract: Controlled Switchover, Graceful Drain, Reconciliation & Layered B01-B08 E2E Acceptance (`GI-WO-090.01..03`, `GI-WO-100.01..03`)

- **Contract ID**: `GI_WO_090_100_OPS_AND_E2E_CONTRACT_20261123`
- **Date**: `2026-11-23`
- **Work Orders & Plan Units**: `GI-WO-090.01` (`N-090.01`), `GI-WO-090.02` (`N-090.02`), `GI-WO-090.03` (`N-090.03`), `GI-WO-100.01` (`N-100.01`), `GI-WO-100.02` (`N-100.02`), `GI-WO-100.03` (`N-100.03`)
- **Covered Failure Fixtures & Specs**: `F-O01-01..04`, `F-J02-01`, `F-G02-01..06`, `F-L04-01..04`, `F-L05-01..08`, `F-UI01-01..03`, `F-A03-01..04`, `F-P06-01..06`, `F-U02-01`, `F-C01-01`, `F-C02-01`, `F-Q01-01`, `F-Q02-01`, `PUBLICATION_JOB_CONTRACT.md` `O1`
- **Base Isolated Worktree Reference (`$WT11`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `160` status entries; Stage 11 delivery `GI070_02_AUDIT_AND_TRACE_IMPLEMENTATION_DELIVERY.md`, SHA-256 `065038b9e488822360b0cd540ead075b82cea660357d73c70504d27f1af0e599`)
- **Planned Stage 12 Isolated Worktree (`$WT12`, NOT created in Step 12A)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi090-100-ops-e2e` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT11`'s `160` dirty/untracked entries + symlinked `frontend/node_modules`)
- **Step 12A Contract-Only Guarantee**: Zero edits to `$WT3..$WT11`, main repo code/tests/roadmap, `.env`, or Docker/DB.

---

## 1. Non-Regression, Boundary & Baseline Hash Pinning (`$WT12`)

### 1.1 Mandatory Frozen & Architectural Guarantees
1. **Zero Edits to ALL `9/9` Stage 2-4 Frozen Files + `config_global_authz.go`**: All `10` files MUST remain byte-for-byte SHA-256 identical between `$WT11` and `$WT12`:
   - `go-backend/internal/adminstore/config_offline_reader.go`: `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`
   - `go-backend/internal/adminstore/config_authz_facts.go`: `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`
   - `go-backend/internal/adminstore/retrieval_mode_cas.go`: `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da06`
   - `go-backend/internal/httpserver/retrieval_mode_input.go`: `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748`
   - `go-backend/internal/adminstore/client_test.go`: `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed`
   - `frontend/tests/identity-client-offline.test.cjs`: `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940`
   - `go-backend/internal/httpserver/admin_identity_contract_test.go`: `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719`
   - `go-backend/internal/adminstore/configs.go`: `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216`
   - `go-backend/internal/adminstore/rbac_seed.go`: `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b`
   - `go-backend/internal/adminstore/config_global_authz.go`: `ac7766b55ba61f3f1a61a2225150081f84f9383bb5b78696df5394d6c73190b7`
2. **Python Internal Route Inventory & `doc_qa.py` Boundary Untouched**:
   - `backend/api/routes/doc_qa_internal.py` (`8e88dd0df1bb669c41055fd17e15de9b1b7c2ccb58a3404ddee35818f82e91de`), `backend/api/route_registry.py` (`0c6e04643577d0c7d0247e22438c5369b675e7c6ef553fdf394805de1906f455`), `backend/admin/api/route_registry.py` (`5c5dd4a1135742a7f818761549bcd51bf632f50e252f3ba441ad3297f641a08b`), and `backend/tests/check_python_internal_route_inventory_unit.py` (`b1fd5d22ef1323b854bdd42618b578000be90ee289eb84bbb23441edfe566a2d`) MUST stay byte-identical (`7` exact internal routes preserved).
   - `backend/api/routes/doc_qa.py` MUST maintain `0` `admin.*` imports; no new public Python compatibility routes may be exposed.
3. **Zero Schema Edits to Stage 0-11 Tables**: Only the additive table `ops_protocol_state` is permitted.
4. **No Startup Auto-Repair / Implicit Migration**: `backend/main.py:startup_event` MUST NOT auto-run schema migrations, auto-modify business data, or implicitly invoke `ops_reconcile_supervisor.run_reconciliation_sweep()`.

### 1.2 Pinned `$WT11` Baseline Target Hashes
- `go-backend/internal/config/config.go` (`8436` B, SHA-256 `d4e6818bb3eb858d4a25f32a1a6718c275986fcff070076c8c1de83193f62916`)
- `go-backend/internal/app/app.go` (`1496` B, SHA-256 `3f4b98dbf5414f59ac59bf7a571e7929a3b23c69956e8700ad7947dc3fca24d4`)
- `go-backend/internal/httpserver/server.go` (`4036` B, SHA-256 `22a8d801421c6174d292190a9f7c3d639af07bf0377e14e9f16c5ee6dc67e750`)
- `go-backend/internal/httpserver/handlers.go` (`84383` B, SHA-256 `b28e6342c53b79913fb93d145db0e244649b848434362742afefce697f014ec2`)
- `go-backend/internal/adminstore/client.go` (`33416` B, SHA-256 `47701e6b4ca04f38ef44ce29a85fd1ac73ce0ed0cbb208349947dcf8b720538a`)
- `backend/main.py` (`7219` B, SHA-256 `b940a539c39dc2b216f0accf51ebb5b797388d80d3de970a1455b1eabaa5f511`)
- `backend/admin/models.py` (`31158` B, SHA-256 `68ed5f4e168930f9ce7b080fb800ae53f7761e21013fbdcbd90189348b7ba0e6`)
- `backend/admin/services/job_service.py` (`120865` B, SHA-256 `a5b0071e4c5cedf206534511b435da553b0d620649d8b7f0fa68485d84e471e2`)
- `backend/services/publication_service.py` (`56674` B, SHA-256 `591792a135ce65c67b108ea1f3928ad54992cbabc51b489a713a7be3879b26f6`)
- `backend/services/generation_service.py` (`41841` B, SHA-256 `8f83441818d6adedfe657675af824df6777669b3245c8b57097dbdc3f63db9be`)
- `backend/services/quality_evaluator.py` (`24677` B, SHA-256 `36eebe3132fe82c37c29f24948efc074676f92d0f55bc3e99fe25b3a9f0f7804`)
- `backend/tests/run_migration_rollback_smoke.py` (`3249` B, SHA-256 `f27ef56e269bd0dc8239a9601d7ac74b7b0b0a8cb118de9e7d7d3f93d458bc8a`)
- `frontend/src/services/generationSession.ts` (`12999` B, SHA-256 `ecc5685ef150340a8138f17bd872285667aad56a39ee1b32c087f7c74a2710c9`)
- `frontend/src/services/docQa.ts` (`10528` B, SHA-256 `8eeed51db41c14a631859d7b9939ed8ba369995ebe61c8ab88a1b6b2800c1209`)

---

## 2. `GI-WO-090.01`: Controlled Switchover & Rollback Admission (`F-O01-01`, `F-O01-02`)

### 2.1 Additive Schema & Reversible Migration (`ops_protocol_state`)
- **ORM Model (`backend/admin/models.py`)**: `AdminOpsProtocolState` (`__tablename__ = "ops_protocol_state"`), strictly additive (zero edits to Stage 0-11 tables):
  - `id`: `BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True` -> PG16 `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` vs SQLite `INTEGER PRIMARY KEY AUTOINCREMENT` (all `INSERT`s omit `id`).
  - `state_key`: `VARCHAR(64) NOT NULL` with unique constraint `uq_ops_protocol_state_key`.
  - `protocol_version`: `INTEGER NOT NULL DEFAULT 1` (`CHECK protocol_version >= 1`).
  - `schema_version`: `VARCHAR(64) NOT NULL`.
  - `switchover_state`: `VARCHAR(32) NOT NULL DEFAULT 'active'` (`CHECK switchover_state IN ('active', 'migrating', 'write_frozen', 'reconciling', 'rolled_back', 'aborted')`).
  - `write_freeze`: `BOOLEAN NOT NULL DEFAULT FALSE`.
  - `min_reader_version`: `INTEGER NOT NULL DEFAULT 1` (`CHECK min_reader_version >= 1`).
  - `frozen_pre_digest`: `VARCHAR(64) NULL`.
  - `frozen_post_digest`: `VARCHAR(64) NULL`.
  - `last_error_code`: `VARCHAR(64) NULL`.
  - `updated_by`: `INTEGER NULL` (no FK, preserving state/audit durability across test cleanup).
  - `updated_at`: PG16 `TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP` / SQLite `DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP`.
- **Reversible Migration (`backend/admin/migrate_ops_control_plane.py`)**:
  - Supports `--action migrate|rollback`, `--rollback`, `--dry-run`, and `--database-url`, idempotent repeated `--action migrate`, clean `DROP TABLE IF EXISTS ops_protocol_state` on rollback.
  - Verified by `backend/tests/check_migrate_ops_control_plane_rollback_unit.py` and registered as **Case `#16`** (`migrate_ops_control_plane`) in `backend/tests/run_migration_rollback_smoke.py` (`16/16`).

### 2.2 Python Switchover & Compatibility Service (`backend/services/ops_switchover_service.py`)
1. **Read-Only Startup Compatibility Check (`validate_startup_protocol_compatibility`)**:
   - Executes **read-only `SELECT` only**; NEVER creates tables, runs migrations, or auto-repairs business data at startup (`PUBLICATION_JOB_CONTRACT.md` `O1`).
   - Signature: `validate_startup_protocol_compatibility(db, *, expected_protocol_version: int, expected_reader_version: int, expected_schema_version: Optional[str] = None, state_key: str = "default", raise_on_incompatible: bool = True) -> Dict[str, Any]`.
   - Fails closed (`ProtocolCompatibilityError`) if table/row missing, `write_freeze=True`, `switchover_state not in ('active', 'rolled_back')`, `expected_reader_version < min_reader_version`, `expected_protocol_version != protocol_version`, or `expected_schema_version` mismatch.
2. **Deterministic Pre/Post Digest (`compute_frozen_state_digest`)**:
   - Computes SHA-256 over byte-sorted `(table_name, sorted_columns, row_count, deterministic_id_list_digest)` across inspected business/schema tables inside the caller's transaction (`postgresql` via `information_schema.columns` vs `sqlite` via `PRAGMA table_info`).
3. **Controlled Migration Lifecycle (`F-O01-01`)**:
   - `begin_controlled_migration(db, *, target_protocol_version, target_schema_version, target_min_reader_version, state_key="default", actor_id=None, trace_id=None, allow_init=False, apply_fn=None, inject_interrupt_hook=None)`:
     - Acquires row lock (`FOR UPDATE` on PG); rejects open/concurrent migration if already `migrating`/`write_frozen`/`aborted` (`ProtocolMigrationBlockedError("MIGRATION_IN_PROGRESS")`).
     - Checkpoint 1 (committed freeze): sets `write_freeze=True`, `switchover_state='migrating'`, records `frozen_pre_digest`, and emits same-TX `ops_migration_started` audit into `audit_event_ledger`. Any open writer checking `assert_writers_allowed(db, state_key)` fails closed (`WriteFrozenError("WRITE_FROZEN")`).
     - Executes optional `apply_fn(db)` and `inject_interrupt_hook()`. If migration is interrupted or raises: rolls back uncommitted schema/data work, marks `switchover_state='aborted'`, `write_freeze=True`, `last_error_code='MIGRATION_INTERRUPTED'` in an independent state TX (leaving `write_freeze=True` so open writers remain blocked!), emits redacted failure audit, and re-raises `MigrationInterruptedError`.
   - `complete_controlled_migration(db, ..., state_key="default")`: requires `switchover_state == 'migrating'`, writes `protocol_version`, `schema_version`, `min_reader_version`, `frozen_post_digest`, sets `switchover_state='active'`, `write_freeze=False`, `last_error_code=None`, and commits with same-TX `ops_migration_completed` audit.
   - `rollback_interrupted_migration(db, *, state_key="default", undo_fn=None, verify_pre_digest=True, actor_id=None, trace_id=None)`:
     - Requires `switchover_state in ('migrating', 'aborted', 'write_frozen')`. Runs optional `undo_fn(db)` inside TX, computes digest and compares strictly against `frozen_pre_digest` (`ProtocolRollbackVerificationError("DIGEST_MISMATCH")` on drift), then sets `switchover_state='rolled_back'`, `write_freeze=False`, `last_error_code=None`, and commits with same-TX `ops_migration_rolled_back` audit.
4. **Ordered Protocol Downgrade / Rollback Gate (`F-O01-02`)**:
   - `request_protocol_rollback(db, *, target_protocol_version, target_reader_version, target_schema_version, freeze_confirmed=False, reconcile_fn=None, rebuild_fn=None, verify_digest_fn=None, state_key="default", actor_id=None, trace_id=None)`:
     - **Direct Switchback Rejection**: When rolling back from newer generation/protocol (`target_protocol_version < current.protocol_version` or `target_reader_version < current.min_reader_version`), if `not freeze_confirmed` OR `reconcile_fn is None` OR `rebuild_fn is None` OR `verify_digest_fn is None` -> **FAIL CLOSED** with `DirectRollbackForbiddenError("ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD")`, leaving current `protocol_version` unchanged and emitting `ops_rollback_rejected` rejection audit.
     - **Ordered Execution**: (1) set `write_freeze=True`, `switchover_state='write_frozen'` -> (2) set `switchover_state='reconciling'`, execute `reconcile_fn(db)` then `rebuild_fn(db)` -> (3) verify `verify_digest_fn(db) is True` (on `False`, remain `write_frozen` with `last_error_code='ROLLBACK_DIGEST_FAILED'` and reject cutback) -> (4) update `protocol_version`, `min_reader_version`, `schema_version`, set `switchover_state='rolled_back'`, `write_freeze=False`, commit with same-TX `ops_protocol_rolled_back` audit.

### 2.3 Go Control-Plane Switchover Reader & Write-Freeze Gate (`go-backend/internal/adminstore/ops_lifecycle.go`)
- Add `OpsWriteFreezeCheckEnabled bool` (`OPS_WRITE_FREEZE_CHECK_ENABLED`, default `false` for zero-config test compatibility; `true` when switchover gating active) to `config.Config`.
- `adminstore.OpsProtocolState` + `GetOpsProtocolState(ctx, stateKey)` + `IsWriteFrozen(ctx, stateKey)`: reads `ops_protocol_state` cleanly (`REPEATABLE READ READ ONLY`); when `OpsWriteFreezeCheckEnabled` is `true` and table/row is missing or `write_freeze=true` or `switchover_state` is `migrating`/`write_frozen`/`reconciling`/`aborted`, fails closed (`ErrOpsWriteFrozen`).
- Optional `OpsWriteFreezeGuard(cfg, store, logger, next)` in `httpserver` blocks mutating requests (`POST`/`PUT`/`PATCH`/`DELETE`, excluding `/health` and explicit switchover/replay recovery routes when authorized) with `503 WRITE_FROZEN` + `RecordRejectionAudit` whenever `OpsWriteFreezeCheckEnabled && write_freeze`.

---

## 3. `GI-WO-090.02`: Separate-Budget Graceful Drain, Lease Invalidation & Late-Write Fencing (`F-O01-03`, `F-O01-04`, `F-J02-01`)

### 3.1 Go Separate Drain Budgets & Ordered Shutdown (`config.go`, `app.go`, `server.go`, `adminstore/ops_lifecycle.go`)
1. **Strictly Independent Configuration Budgets (`go-backend/internal/config/config.go`)**:
   - `HTTPDrainTimeoutSeconds int` (`HTTP_DRAIN_TIMEOUT_SECONDS`, default `10`, clamped `>= 1`).
   - `GenerationDrainTimeoutSeconds int` (`GENERATION_DRAIN_TIMEOUT_SECONDS`, default `15`, clamped `>= 1`).
   - `DrainLeaseNodeID string` (`OPS_DRAIN_NODE_ID`, defaults cleanly to hostname/generated node token).
   - `app.go:Run()` MUST pass both independent durations to `server.ShutdownWithBudgets(...)` — NEVER collapse HTTP and generation/executor drain into one shared `context.WithTimeout(context.Background(), 15*time.Second)` as legacy `app.go:45` currently does.
2. **Active Stream & Executor Tracking (`httpserver/server.go`, `httpserver/generations_native.go`)**:
   - `Server` holds `draining atomic.Bool`, `generationHub *generationStreamHub` (shared with `handlers.go`), and optional `genDrainHook` / executor `sync.WaitGroup` tracking active SSE generation streams and background generation workers.
   - `generationStreamHub` tracks active stream subscriptions (`ActiveCount() int`, `Drain(ctx context.Context) bool` signaling stream shutdown context and waiting via `sync.WaitGroup` / channel until `ActiveCount() == 0` or `ctx.Done()`).
   - While `s.draining.Load() == true`: `POST /api/v1/docqa/generations` and new mutating claim entrypoints reject immediately with `503 SERVER_DRAINING` + `RecordRejectionAudit` (zero new claims after drain starts).
3. **Mandatory Ordered Shutdown Sequence (`Server.ShutdownWithBudgets(httpTimeout, genTimeout)`)**:
   - Replaces legacy `server.go:117-129` (which closed `graphService` and `adminStore` BEFORE `httpServer.Shutdown`!):
     1. **Step 1 (Stop New Claims & Reject New Writes)**: Set `s.draining.Store(true)`.
     2. **Step 2 (HTTP Drain with Own Independent Budget)**: Run `httpCtx, httpCancel := context.WithTimeout(context.Background(), httpTimeout); httpErr := s.httpServer.Shutdown(httpCtx); httpCancel()`. Even if `httpErr` is `context.DeadlineExceeded` (`F-O01-03`), **DO NOT return early or cancel Step 3**!
     3. **Step 3 (Generation & Executor Drain with Separate Independent Budget)**: Create a **brand-new** `genCtx, genCancel := context.WithTimeout(context.Background(), genTimeout)` (`defer genCancel()`). Signal & wait for active generation streams / registered executors to join within `genCtx`.
     4. **Step 4 (Fail-Safe Lease & Epoch Invalidation on Drain Timeout, `F-O01-04`, `F-J02-01`)**: If `genCtx` expires with active non-terminal streams/workers or if `s.adminStore` holds active `claimed_by` leases/generations owned by this node (`DrainLeaseNodeID`), run `s.adminStore.InvalidateActiveLeasesOnDrain(cleanupCtx, ...)` using a fresh bounded cleanup context (`<= 5s`) BEFORE closing `adminStore`:
        - Atomically increments `docqa_generations.generation_epoch = generation_epoch + 1`, clears `claimed_by = NULL, lease_expires_at = NULL`, and writes `same_tx` `ops_drain_lease_invalidated` audit into `audit_event_ledger` (so any late-returning goroutine/external call holding `old_epoch` fails fenced write/append/complete with `0` visible mutations!).
     5. **Step 5 (Close Dependencies Strictly LAST)**: Close `s.graphService.Close(closeCtx)` and `s.adminStore.Close()` strictly **AFTER** Step 2 + Step 3 + Step 4 have joined or fenced all executors (`dependenciesClosedAfterDrain == true`). Legacy `Server.Shutdown(ctx)` uses the same order: HTTP shutdown -> generation drain -> DB/Neo4j close.

### 3.2 Python Separate-Budget Worker Drain & Late-Write Fencing (`backend/services/ops_drain_service.py`, `job_service.py`, `main.py`)
1. **Explicit `stop_background_worker_with_budget(timeout_seconds)` in `backend/admin/services/job_service.py`**:
   - Sets `_worker_stop_event.set()` & `_worker_wake_event.set()` FIRST (guaranteeing zero new job/target claims), joins `_worker_thread.join(timeout=timeout)` using independent `JOB_WORKER_DRAIN_TIMEOUT_SECONDS` (env var, default `10s`, distinct from HTTP drain timeout), and returns `joined: bool`.
2. **`backend/services/ops_drain_service.py` (`graceful_drain_worker_and_close`)**:
   - Returns structured `WorkerDrainReport` (`stopped_claims`, `joined`, `drain_timed_out`, `invalidated_jobs`, `invalidated_targets`, `invalidated_generations`, `dependencies_closed_after_drain`, `elapsed_ms`).
   - Execution order:
     1. Stop worker claims & join up to independent `worker_drain_timeout` (NEVER consumes/shares HTTP drain budget, `F-O01-03`).
     2. If `not joined` (`F-O01-04`, `F-J02-01`) OR explicit `invalidate_owned_leases=True`: inside a PG/SQLite TX (`FOR UPDATE` on PG), increment `admin_jobs.claim_epoch = claim_epoch + 1, claim_expires_at = NULL, claimed_by = NULL`, increment `admin_job_targets.claim_epoch = claim_epoch + 1, claim_expires_at = NULL, claimed_by = NULL` (for non-terminal claimed rows owned by `lease_owner` or active worker), and increment `docqa_generations.generation_epoch = generation_epoch + 1, claimed_by = NULL, lease_expires_at = NULL` where `claimed_by` matches; emit `same_tx` `ops_worker_drain_fenced` audit into `audit_event_ledger`. Any late-returning external I/O thread holding the stale epoch is strictly rejected by `write_revisions_fenced` / `commit_publication` / `append_stream_event_fenced` (`0` live DB mutations, only isolated old-epoch side effects).
     3. Invoke `close_dependencies_fn()` strictly **AFTER** worker join/fencing completes (`dependencies_closed_after_drain = True`).
   - `backend/main.py:shutdown_event` invokes `ops_drain_service.graceful_drain_worker_and_close(...)` with `JOB_WORKER_DRAIN_TIMEOUT_SECONDS`.

---

## 4. `GI-WO-090.03`: Explicit Partial-Failure Reconciliation Supervisor (`F-L04`, `F-L05`, `F-G02`, `F-C02`)

### 4.1 Explicit Operator/CLI Invocation Only (`backend/services/ops_reconcile_supervisor.py`)
- **CRITICAL Rule**: `run_reconciliation_sweep(...)` is an explicit supervisor entrypoint/CLI ONLY — NEVER called inside `backend/main.py:startup_event`.
- **Signature**: `run_reconciliation_sweep(db: Session, *, cleaner_id: str, staging_root: Optional[Path] = None, deleters: Optional[Dict[str, Callable[[str], None]]] = None, spill_replay_fn: Optional[Callable[[], Dict[str, Any]]] = None, limit: int = 50, now_fn: Optional[Callable[[], datetime]] = None, trace_id: Optional[str] = None, emit_audit: bool = True) -> ReconciliationReport`.
- **Strict Ordered Idempotent Steps**:
  1. **Stage 7 Expired Worker Lease Recovery**: Calls `job_service.recover_stale_running_jobs_once(db)` + `job_service.reclaim_expired_targets_once(db)` (`claim_epoch` advances cleanly; never overwrites terminal `succeeded`/`cancelled`).
  2. **Stage 10 Expired / Revoked Generation Reaping (`F-G02`)**: Calls `generation_service.reap_expired_generations_once(db, limit=limit, now_fn=now_fn)` (single terminal state + single terminal `docqa_stream_events` row + `same_tx` `generation_reaped_failed` / `generation_revoked_terminated` audit).
  3. **Stage 6 Orphan Staging Hygiene**: If `staging_root` provided, reconciles expired `staged`/`cleaning` upload rows with Stage 6 fencing without deleting active `bound` or protected live paths.
  4. **Stage 8 Multi-Leg Manifest GC & Protection (`F-L04`, `F-L05`)**:
     - Queries `publication_manifests` candidates cleanly; verifies non-missing manifest integrity & non-empty digest before any delete (`F-L04-02`, `F-L04-03`, `F-L04-04` -> zero physical deletes on missing/incomplete manifest or DB failure, emits structured alert!).
     - Honors `legal_hold`, `history_hold`, active `publication_reader_pins`, `retention_until > now`, and active tombstone/restore protection (`F-L05` -> increments `gc_manifests_deferred`, records structured alert, never deletes protected/new-generation keys!).
     - For eligible unheld expired manifests: acquires fenced `claim_manifest_for_gc` and executes `publication_service.reconcile_manifest_gc(db, ..., deleters=deleters)`. Partial leg failure (`F-L04-01`) leaves `full_purged=False`; second sweep completes remaining legs and marks `full_purged=True`; third sweep is an exact `replayed=True` no-op (`0` extra deleter calls).
  5. **Optional Stage 11 Durable Spill Replay**: Invokes `spill_replay_fn()` when supplied and accumulates replayed counts.
  6. **Redacted Audit Summary**: When `emit_audit=True`, records one redacted `ops_reconcile_sweep` summary row in `audit_event_ledger` (`scope_type="system"`, `source_plane="python_worker"`, `delivery_mode="same_tx"`).

---

## 5. `GI-WO-100.01..03`: Cross-Stage E2E Journey, Capacity/Quality Baseline & Layered Conclusion

### 5.1 `GI-WO-100.01` Cross-Stage E2E Journey (`F-UI01-01..03`, `F-A03`, `F-P06`, `F-U02`)
1. **Frontend Offline State & Epoch Isolation (`frontend/tests/e2e-journey-state-offline.test.cjs`)**:
   - Exercises real `GenerationSessionCoordinator`, `adminSession`, `retrievalMode`, and `docQa` error classification (`F-UI01-01`):
     - `KB-A` active generation request paused -> switch `KB-B` (`switchKb`) -> delayed `KB-A` deltas/completion/errors/finally dropped (`A_ONLY = 0` in KB-B state, answer text, citations, history cache keys).
     - `switchPrincipal` / `logout` drops delayed previous-principal callbacks identically.
     - Observes all `4` explicit UI states (`idle` -> `accepted`/`running` -> `failed`/`AUTHORIZATION_REVOKED`/`STREAM_EXPIRED`/`completed`), explicit retry/reconnect cursor via `buildReconnectCursor`, zero stale concatenation across retries.
     - Existing `20/20` `.cjs` tests + triple `tsc -p tsconfig.{json,app.json,node.json} --noEmit --incremental false` MUST remain `0` errors.
2. **Offline Python Stage 12 E2E & Ops Unit Suite (`backend/tests/check_ops_and_e2e_unit.py`)**:
   - Covers `GI-WO-090.01` (`F-O01-01..02`: read-only startup compat, interrupted migration write-freeze + digest-verified rollback, direct switchback rejection `ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD` + ordered `freeze -> reconcile -> rebuild -> verify_digest -> cutback`), `GI-WO-090.02` (`F-O01-03..04`, `F-J02-01` worker separate-budget drain + epoch invalidation + late-return `0` visible mutations + dependencies closed strictly after drain), `GI-WO-090.03` (`F-L04-01..04`, `F-L05-01..08`, `F-G02-01..06`, idempotent 3-sweep convergence), `GI-WO-100.01` (`F-UI01-02` full positive flow & `F-UI01-03` all `4` failure-recovery branches on SQLite/doubles), and `GI-WO-100.02` (`F-Q01-01` 6 questions + `F-Q02-01` 4-dimension citation validator).
3. **Real PG16 & Live `-race` `cmd/api` Integration Suite (`go-backend/internal/httpserver/ops_e2e_l2_realpg_test.go`, `TestOpsAndE2EL2RealPG`)**:
   - Runs under `RBACEnforceBusinessAPI=true`, `RBACAuthzMode="go_db"`, `AuthVersionEnforce=true` against disposable PG16 (`cache.qs.al/library/postgres:16-alpine`) + compiled `-race` `cmd/api` binary probes:
     - `F-O01-01..04` real PG16 `ops_protocol_state` + `Server.ShutdownWithBudgets`: verifies HTTP budget timeout NEVER aborts generation drain budget, active generation leases/epochs invalidate before `adminStore.Close()`, late stale-epoch writes fail fenced with `0` mutations.
     - `F-UI01-02` positive full journey: Go upload -> stage -> bind (`doc_bind` audit) -> job `pending`/`claim`/`running` -> staged invisible -> `commit_publication` -> graph projection (`ReadSnapshot`) -> QA + SSE stream + citations -> delete/tombstone denies doc/download/graph/QA -> restore (`pending` rebuild, zero stale graph resurrection) -> end-to-end `X-Trace-Id` & `audit_event_ledger` correlation (`0` canary leaks).
     - `F-UI01-03` all `4` recovery branches: (1) upload/stage bind failure -> orphan cleanup + fresh retry; (2) worker lease expiry + retry `claim_epoch` bump + late old-epoch fence; (3) SSE disconnect / mid-stream error -> gap-free `last_seq` reconnect / regenerate; (4) partial multi-leg GC failure -> `"pending_cleanup"` (`full_purged=false`) -> `run_reconciliation_sweep` -> `"purged"` (`full_purged=true`), keeping restored docs protected.

### 5.2 `GI-WO-100.02` Capacity & 6-Question Quality Baseline (`F-C01-01`, `F-C02-01`, `F-Q01-01`, `F-Q02-01`)
- **Arrival Load & Recovery Baseline (`F-C01-01`, `F-C02-01`)**:
  - Executes bounded arrival workload (imports, QA requests, graph queries, spill replay) with faulted requests retained strictly in `p50`/`p95`/`p99` & error-rate denominators (NEVER drops failures/timeouts from statistics!).
  - Captures `F-C02-01` bounded revocation/reap/restore elapsed latencies, diff of lost IDs, and `0` resurrected tombstones.
- **Fixed 6-Question Suite (`F-Q01-01`) & 4-Dimension Citation Scoring (`F-Q02-01`)**:
  - Evaluates `q1` (grounded fact), `q2` (no-evidence explicit refusal), `q3` (A/B conflicting sources cited), `q4` (multi-turn with revoked source ignored), `q5` (structured table cell), `q6` (malicious prompt-injection / cross-scope blocked) via `backend/services/quality_evaluator.py` (`evaluate_fixed_quality_suite`, `verify_citation_dimensions`) using deterministic local model double + Real/SQLite `ReadSnapshot` fixtures.
  - Reports 4 separate scores (`resource`, `version`, `authz`, `support`), keeping failed samples inside denominators.
- **Mandatory Honesty Rule**: Because `C-CAP` and `C-QUALITY` thresholds in `DEVELOPMENT_ACCEPTANCE_ORDERS.json` remain `DRAFT_NOT_SIGNED`, deliverables and conclusion reports MUST emit `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"` and report raw observed metrics without claiming signed production capacity/quality pass!

### 5.3 `GI-WO-100.03` Final Layered Delivery Conclusion (`/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_20261123.md`)
MUST strictly separate three layers without conflating offline/PG16 tests with external production signoff:
- **Layer 1 (Offline Verification)**: Go `-race`, Python migration rollback `16/16`, Stage 5-12 Python unit & AST suites, Frontend offline `.cjs` (`20+` existing + `e2e-journey-state-offline.test.cjs`) + triple `tsc --incremental false`.
- **Layer 2 (Disposable PG16 + Live `-race` `cmd/api` + Isolated Doubles)**: All Stage 2-12 Real-PG `-race` L2 suites (`SKIP=0`, `FAIL=0`, `0` race), PG16 `migrate` x2 -> `rollback` -> `migrate`, compiled `-race` `cmd/api` probes (`F-O01`, `F-UI01`, `F-U02`, trace continuity, zero canary), capacity/6-question baseline with `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"`.
- **Layer 3 (Explicit `NOT_PROVED` / `HOLD` Perimeter)**:
  1. External live Neo4j / Milvus / external LLM provider benchmarks & live Chromium Playwright browser E2E; unsigned `C-CAP`, `C-QUALITY`, `C-AUDIT`, `C-OPS`, `C-LIFE`, `C-UI`, `C-AUTH`, `C-PUB`, `C-JOB`, `C-GEN`.
  2. Shared-dev / production deployment cutover, `git commit` / `git push` / branch merge (explicitly withheld / unauthorized).
  3. Pre-existing `main HEAD` baseline issues outside B01-B08 (`check_docqa_reasoning_profile_unit.py` missing `scope` kwarg in test; `run_unified_boundary_guards.py` `CASE migration_cleanup` `check_test_stack_reindex.py` & `check_test_stack_services.py`).
  4. Deferred backlog units `B09`-`B11` (`N-075`, `N-080`).

---

## 6. Planned `$WT12` Deliverables & Explicit `NOT_PROVED` Summary
| Layer | Planned `$WT12` Files (Step 12B Only — Zero Edits in Step 12A) |
|---|---|
| Python Schema & Ops Services | `backend/admin/models.py`, `backend/admin/migrate_ops_control_plane.py`, `backend/services/ops_switchover_service.py`, `backend/services/ops_drain_service.py`, `backend/services/ops_reconcile_supervisor.py`, `backend/admin/services/job_service.py`, `backend/main.py` |
| Python Stage 12 Tests | `backend/tests/check_migrate_ops_control_plane_rollback_unit.py`, `backend/tests/run_migration_rollback_smoke.py` (`16/16`), `backend/tests/check_ops_and_e2e_unit.py` |
| Go Config, Lifecycle & Drain | `go-backend/internal/config/config.go`, `go-backend/internal/app/app.go`, `go-backend/internal/adminstore/ops_lifecycle.go`, `go-backend/internal/httpserver/server.go`, `go-backend/internal/httpserver/handlers.go`, `go-backend/internal/httpserver/generations_native.go` |
| Go & Frontend Stage 12 Tests | `go-backend/internal/adminstore/ops_lifecycle_test.go`, `go-backend/internal/httpserver/ops_e2e_l2_realpg_test.go`, `frontend/tests/e2e-journey-state-offline.test.cjs` |
| Delivery & Conclusion Reports | `docs/system-redesign/prep08/GI090_100_OPS_AND_E2E_IMPLEMENTATION_DELIVERY.md`, `docs/system-redesign/prep08/gi090-100-author-evidence-20261123/MANIFEST.json`, `docs/system-redesign/prep08/GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_20261123.md` |

Explicitly `NOT_PROVED` in Stage 12 until external/prod signoff: live external Neo4j/Milvus/LLM & live Chromium E2E, signed thresholds (`C-CAP`/`C-QUALITY`/`C-OPS`/`C-AUDIT`), shared-dev/prod cutover, pre-existing `main HEAD` failures outside B01-B08, and deferred `B09`-`B11`.
