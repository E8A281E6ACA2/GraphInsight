# Stage 12 Vertical Contract V2: Controlled Switchover, Graceful Drain, Reconciliation & Layered B01-B08 E2E Acceptance (`GI-WO-090.01..03`, `GI-WO-100.01..03`)

- **Contract ID**: `GI_WO_090_100_OPS_AND_E2E_CONTRACT_V2_20261123`
- **Revision Lineage**: Supersedes V1 (`GI_WO_090_100_OPS_AND_E2E_CONTRACT_20261123.md`, `30622` B, `197` lines, SHA-256 `6e45e9960b8cdb60b17d1f09a8779ae3d32ab33f1c024c60dcecc7b0c5e7b617`), closing ALL `3` blockers (`BLOCKER-12A-01..03`) and ALL `3` advisories (`ADV-12A-01..03`) from V1 Review (`GI_WO_090_100_OPS_AND_E2E_CONTRACT_REVIEW_20261123.md`, SHA-256 `24857370845f3315faee88b9e5aaafc7438481cbc1da6dad9e7bddc4977653fc`). Both V1 artifacts remain untouched on disk.
- **Date**: `2026-11-23`
- **Work Orders & Plan Units**: `GI-WO-090.01` (`N-090.01`), `GI-WO-090.02` (`N-090.02`), `GI-WO-090.03` (`N-090.03`), `GI-WO-100.01` (`N-100.01`), `GI-WO-100.02` (`N-100.02`), `GI-WO-100.03` (`N-100.03`)
- **Covered Failure Fixtures & Specs**: `F-O01-01..04`, `F-J02-01`, `F-G02-01..06`, `F-L04-01..04`, `F-L05-01..08`, `F-UI01-01..03`, `F-A03-01..04`, `F-P06-01..06`, `F-U02-01`, `F-C01-01`, `F-C02-01`, `F-Q01-01`, `F-Q02-01`, `PUBLICATION_JOB_CONTRACT.md` `O1`
- **Base Isolated Worktree Reference (`$WT11`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `160` status entries; Stage 11 delivery `065038b9e488822360b0cd540ead075b82cea660357d73c70504d27f1af0e599`)
- **Planned Stage 12 Isolated Worktree (`$WT12`, NOT created in Step 12A)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi090-100-ops-e2e` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact `$WT11` `160`-entry overlay + symlinked `frontend/node_modules`)
- **Step 12A Contract-Only Guarantee**: Zero edits to `$WT3..$WT11`, main repo code/tests/roadmap, `.env`, or Docker/DB.

### V1 Review Closure Map
- **`BLOCKER-12A-01` (Drain Lease Invalidation & Lock Order)**: Closed in §3.1 & §3.2 (`admin_jobs` `status='pending'` + `admin_job_targets` `state='pending'` with `claim_epoch = claim_epoch + 1`, `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `version = COALESCE(version,1)+1`, `error_message = 'DRAIN_TIMEOUT'` under exact Stage 7 lock order `admin_jobs -> admin_job_targets ORDER BY kb_id ASC, doc_id ASC`; `docqa_generations` owned `'running'` transitioned cleanly via `terminateLockedGenWithFailureTx` / `_terminate_locked_gen_with_failure` to `state='failed'`, `error_code='GENERATION_LOST'`, `generation_epoch = generation_epoch + 1`, single terminal `'failed'` stream event under exact Stage 10 lock order `admin_users ORDER BY id ASC -> docqa_generations ORDER BY generation_id ASC`).
- **`BLOCKER-12A-02` (`write_freeze` Enforcement, PG-Down Fail-Closed, Rank-0 Lock Order & `main.py` Startup Gate)**: Closed in §2.1–§2.3 (`ops_protocol_state` seeded idempotently with `'default'` in migration; Rank-0 lock discipline before `admin_users -> business -> admin_logs -> audit_event_ledger -> audit_event_consumptions`; `OpsWriteFreezeGuard` wired in `handlers.go` `registerRoutes`/`registerRoutesForServer` + `adminstore` mutating writers + Python `job_service`/`publication_service`/`generation_service`; fail-closed `503 WRITE_FREEZE_UNAVAILABLE` + `RecordRejectionAudit` on `adminStore == nil`/DB failure/missing row when `OpsWriteFreezeCheckEnabled=true`; `backend/main.py` `startup_event` gates off `init_db()` and calls read-only `validate_startup_protocol_compatibility()` under `OPS_STARTUP_READONLY=true`).
- **`BLOCKER-12A-03` (Supervisor Partial GC Retry on `state='cleaning'`)**: Closed in §4.1 (`ops_reconcile_supervisor.run_reconciliation_sweep(db, *, cleaner_id, system_principal_id, system_auth_version, ...)` queries `state IN ('retired', 'cleaning')`; `'retired'` runs `claim_manifest_for_gc(...) -> reconcile_manifest_gc(...)`; `'cleaning'` re-locks in Stage 8 `§P1a` order, re-verifies zero holds/pins/retention/live targets/active stagings (`F-L04-02..04`, `F-L05`), preserves/claims authoritative `cleaning_epoch`, and resumes `reconcile_manifest_gc(...)`).
- **`ADV-12A-01..03`**: Closed in §1.2a vs §1.2b + §6 (`Editable Stage 12 Targets` separated from `Read-Only Baseline Dependencies` and synchronized with §6), §3.1 (`generationStreamHub.Drain(genCtx)` closes internal `drainCh` observed inside `handleDocQAGenerationEventsSSE`; `registerRoutes` variadic signature preserved via `registerRoutesForServer`), and §1.1 #5 (`check_migration_cleanup_guards.py` SQLite isolation + dialect gate compliance).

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
4. **No Startup Auto-Repair / Implicit Migration**: When `OPS_STARTUP_READONLY=true` (`O1`), `backend/main.py:startup_event` MUST NOT invoke `init_db()` or auto-modify business data, and MUST NEVER invoke `ops_reconcile_supervisor.run_reconciliation_sweep()`.
5. **`check_migration_cleanup_guards.py` Compliance (`ADV-12A-03`)**: Every new Stage 12 Python test calling `create_engine(` or `Base.metadata.create_all(` (`check_migrate_ops_control_plane_rollback_unit.py`, `check_ops_and_e2e_unit.py`) MUST pin a temporary `GRAPHINSIGHT_BACKEND_ENV_FILE`, set `ADMIN_DATABASE_URL` to an explicit `sqlite:///` temporary file URL, enforce `if engine.dialect.name != "sqlite": raise SystemExit(9)`, and contain zero bare `DATABASE_URL` literals so `run_unified_boundary_guards.py` introduces `0` new `migration_cleanup` failures (`29/30` pre-existing baseline only).

### 1.2 Pinned `$WT11` Baseline Files
#### 1.2a Editable Stage 12 Target Files (`$WT11`)
- `go-backend/internal/config/config.go` (`8436` B, SHA-256 `d4e6818bb3eb858d4a25f32a1a6718c275986fcff070076c8c1de83193f62916`)
- `go-backend/internal/app/app.go` (`1496` B, SHA-256 `3f4b98dbf5414f59ac59bf7a571e7929a3b23c69956e8700ad7947dc3fca24d4`)
- `go-backend/internal/httpserver/server.go` (`4036` B, SHA-256 `22a8d801421c6174d292190a9f7c3d639af07bf0377e14e9f16c5ee6dc67e750`)
- `go-backend/internal/httpserver/handlers.go` (`84383` B, SHA-256 `b28e6342c53b79913fb93d145db0e244649b848434362742afefce697f014ec2`)
- `go-backend/internal/httpserver/generations_native.go` (`28437` B, SHA-256 `2689969a39f229695c5bdd59831996d9ea33ae78b0a6d2490926bbec45e187b4`)
- `go-backend/internal/adminstore/client.go` (`33416` B, SHA-256 `47701e6b4ca04f38ef44ce29a85fd1ac73ce0ed0cbb208349947dcf8b720538a`)
- `go-backend/internal/adminstore/document_staging.go` (`31262` B, SHA-256 `dd4fc67de6e3dbaa103b9ff484b4d314af3f6e296dd3ea234201c03dcf14c065`)
- `go-backend/internal/adminstore/jobs.go` (`51072` B, SHA-256 `758ce1e9a94567b246847fb6dab7144051d2d8b8d15c34f5ada9c0f8888ef183`)
- `go-backend/internal/adminstore/generations.go` (`45422` B, SHA-256 `7129fbe48c545afdf7263a0992637cee1ac5929b320b47aeb7fd640ff057ca4e`)
- `go-backend/internal/adminstore/knowledge_bases.go` (`26251` B, SHA-256 `060ddf2010a32a1e48437df36c5dc5d2c279da812f2ee8e804b0ba8b14591401`)
- `go-backend/internal/adminstore/rbac_bindings.go` (`12248` B, SHA-256 `a5fee2ff46dfd80a1a975aa02e2b8bdb7d075e52678e400de5b84d1e43688ada`)
- `go-backend/internal/adminstore/users.go` (`44726` B, SHA-256 `339ed4f98b3b7b616d070dc58bc34c21086e2a8746917c3695b95cadcfd59ad7`)
- `go-backend/internal/adminstore/configs_audited.go` (`9982` B, SHA-256 `748494e39eefb8ed046983fd200871e8f4326e2eba8d5a6575d773bd10497428`)
- `backend/main.py` (`7219` B, SHA-256 `b940a539c39dc2b216f0accf51ebb5b797388d80d3de970a1455b1eabaa5f511`)
- `backend/admin/models.py` (`31158` B, SHA-256 `68ed5f4e168930f9ce7b080fb800ae53f7761e21013fbdcbd90189348b7ba0e6`)
- `backend/admin/services/job_service.py` (`120865` B, SHA-256 `a5b0071e4c5cedf206534511b435da553b0d620649d8b7f0fa68485d84e471e2`)
- `backend/services/publication_service.py` (`56674` B, SHA-256 `591792a135ce65c67b108ea1f3928ad54992cbabc51b489a713a7be3879b26f6`)
- `backend/services/generation_service.py` (`41841` B, SHA-256 `8f83441818d6adedfe657675af824df6777669b3245c8b57097dbdc3f63db9be`)
- `backend/tests/run_migration_rollback_smoke.py` (`3249` B, SHA-256 `f27ef56e269bd0dc8239a9601d7ac74b7b0b0a8cb118de9e7d7d3f93d458bc8a`)

#### 1.2b Read-Only Baseline Dependencies (`0` Edits in Stage 12)
- `backend/services/quality_evaluator.py` (`24677` B, SHA-256 `36eebe3132fe82c37c29f24948efc074676f92d0f55bc3e99fe25b3a9f0f7804`)
- `frontend/src/services/generationSession.ts` (`12999` B, SHA-256 `ecc5685ef150340a8138f17bd872285667aad56a39ee1b32c087f7c74a2710c9`)
- `frontend/src/services/docQa.ts` (`10528` B, SHA-256 `8eeed51db41c14a631859d7b9939ed8ba369995ebe61c8ab88a1b6b2800c1209`)

---

## 2. `GI-WO-090.01`: Controlled Switchover & Rollback Admission (`F-O01-01`, `F-O01-02`)

### 2.1 Additive Schema, Explicit `'default'` Seed & Reversible Migration (`ops_protocol_state`)
- **ORM Model (`backend/admin/models.py`)**: `AdminOpsProtocolState` (`__tablename__ = "ops_protocol_state"`), strictly additive:
  - `id`: `BigInteger().with_variant(Integer, "sqlite"), primary_key=True, autoincrement=True` -> PG16 `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` vs SQLite `INTEGER PRIMARY KEY AUTOINCREMENT` (all `INSERT`s omit `id`).
  - `state_key`: `VARCHAR(64) NOT NULL` with unique constraint `uq_ops_protocol_state_key`.
  - `protocol_version`: `INTEGER NOT NULL DEFAULT 1` (`CHECK protocol_version >= 1`).
  - `schema_version`: `VARCHAR(64) NOT NULL DEFAULT 'stage12_ops_v1'`.
  - `switchover_state`: `VARCHAR(32) NOT NULL DEFAULT 'active'` (`CHECK switchover_state IN ('active', 'migrating', 'write_frozen', 'reconciling', 'rolled_back', 'aborted')`).
  - `write_freeze`: `BOOLEAN NOT NULL DEFAULT FALSE`.
  - `min_reader_version`: `INTEGER NOT NULL DEFAULT 1` (`CHECK min_reader_version >= 1`).
  - `frozen_pre_digest`: `VARCHAR(64) NULL`, `frozen_post_digest`: `VARCHAR(64) NULL`, `last_error_code`: `VARCHAR(64) NULL`.
  - `updated_by`: `INTEGER NULL` (no FK), `updated_at`: PG16 `TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP` / SQLite `DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP`.
- **Reversible Migration & Explicit `'default'` Seed (`backend/admin/migrate_ops_control_plane.py`)**:
  - Dual PG16/SQLite dialect (`--action migrate|rollback`, `--rollback`, `--dry-run`, `--database-url`).
  - `--action migrate` creates `ops_protocol_state` if absent AND idempotently seeds the `'default'` row (`INSERT ... ON CONFLICT (state_key) DO NOTHING`: `state_key='default'`, `protocol_version=1`, `schema_version='stage12_ops_v1'`, `switchover_state='active'`, `write_freeze=False`, `min_reader_version=1`).
  - `--action rollback` cleanly drops `ops_protocol_state` (`DROP TABLE IF EXISTS`).
  - Registered as **Case `#16`** (`migrate_ops_control_plane`) in `backend/tests/run_migration_rollback_smoke.py` via `backend/tests/check_migrate_ops_control_plane_rollback_unit.py` (`16/16`).

### 2.2 Rank-0 Lock Ordering & Fail-Closed `write_freeze` Policy (`BLOCKER-12A-02`)
1. **Strict Global Rank-0 Lock Order**:
   - `ops_protocol_state` (`state_key = 'default'`) is strictly **Rank 0**:
     - Business writers MUST either perform a short read-only pre-check **before** opening/acquiring any business TX lock, OR lock `ops_protocol_state` (`ORDER BY state_key ASC FOR UPDATE`) **strictly BEFORE** `admin_users` (Rank 1) -> business tables (`admin_jobs` -> `admin_job_targets`, `docqa_generations`, `document_publications` -> `publication_manifests` -> ..., `knowledge_bases`, `knowledge_base_documents`, `admin_configs`, `admin_user_role_bindings`) -> `admin_logs` -> `audit_event_ledger` -> `audit_event_consumptions`.
     - **Forbidden**: No code path may acquire any business or `admin_users` row lock and subsequently read/lock `ops_protocol_state` inside that same TX.
2. **Fail-Closed PG-Unavailable / Missing-Row Semantics**:
   - **Go (`OpsWriteFreezeCheckEnabled == true`)**: If `adminStore == nil`, DB query fails/times out, or `ops_protocol_state` table/`'default'` row is missing -> **FAIL CLOSED** (`ErrOpsWriteFreezeUnavailable`), HTTP guard returns `503 WRITE_FREEZE_UNAVAILABLE` and invokes `emitAuditRejection` (`RecordRejectionAudit` -> `StandaloneRejectionSink` Stage 11 durable spill -> `AUDIT_DURABILITY_GAP`). NEVER defaults to `'active'`. Only when `OpsWriteFreezeCheckEnabled == false` (default in legacy zero-value unit tests) is the write-freeze gate skipped.
   - **Python (`assert_writers_allowed(db, state_key="default", strict=None)`)**:
     - If `strict=True` or env `OPS_WRITE_FREEZE_ENFORCE=true`: fails closed with `WriteFreezeUnavailableError("WRITE_FREEZE_UNAVAILABLE")` on DB error, missing table, or missing `'default'` row, and `WriteFrozenError("WRITE_FROZEN")` whenever `write_freeze=True` or `switchover_state in ('migrating', 'write_frozen', 'reconciling', 'aborted')`.
     - If `OPS_WRITE_FREEZE_ENFORCE` is not set (preserving Stage 5-11 SQLite tests that omit `ops_protocol_state`): if `ops_protocol_state` table exists and row `state_key` exists with `write_freeze=True` or non-active `switchover_state` (`migrating`/`write_frozen`/`reconciling`/`aborted`), **STILL FAILS CLOSED** (`WriteFrozenError("WRITE_FROZEN")`); if table does not exist or DB error occurs on non-strict legacy unit setup, only missing-table/missing-row in non-strict mode permits legacy tests, whereas explicit DB exceptions still fail closed (`WriteFreezeUnavailableError`).

### 2.3 Python Switchover Service, `main.py` Startup Gate & Open Writer Wiring
1. **`backend/services/ops_switchover_service.py`**:
   - **Read-Only Startup Check (`validate_startup_protocol_compatibility`)**: Executes `SELECT` ONLY (zero DDL/DML/migrations/auto-repair). Checks `ops_protocol_state` (`switchover_state in ('active', 'rolled_back')`, `not write_freeze`, `expected_reader_version >= min_reader_version`, `expected_protocol_version == protocol_version`, optional `expected_schema_version` match); fails closed (`ProtocolCompatibilityError`) when incompatible or missing.
   - **`backend/main.py:startup_event` Gate (`O1`)**: When `OPS_STARTUP_READONLY=true` (`os.getenv("OPS_STARTUP_READONLY", "false")`), `startup_event` **skips `init_db()` completely** (zero `Base.metadata.create_all`, zero `_ensure_admin_config_unique_key` DML/DDL!) and instead opens a read-only session to run `validate_startup_protocol_compatibility(...)` (aborting startup on incompatibility without mutating DB). Legacy `OPS_STARTUP_READONLY=false` preserves dev/unit defaults while keeping `backend/tests/` offline tests intact.
   - **Deterministic Digest & Controlled Migration (`F-O01-01`)**: `compute_frozen_state_digest(db)` computes sorted SHA-256 over table schemas + row counts + ordered ID digests. `begin_controlled_migration(...)` acquires Rank-0 lock on `ops_protocol_state`, rejects concurrent open migration (`ProtocolMigrationBlockedError("MIGRATION_IN_PROGRESS")`), freezes writes (`write_freeze=True`, `switchover_state='migrating'`), stores `frozen_pre_digest`, commits checkpoint + `ops_migration_started` ledger event, runs `apply_fn` + `inject_interrupt_hook`; on interruption/exception, rolls back uncommitted business work, transitions `switchover_state='aborted'`, `write_freeze=True`, `last_error_code='MIGRATION_INTERRUPTED'`, keeps all open writers blocked, and emits redacted failure audit. `complete_controlled_migration(...)` verifies `'migrating'`, updates version + `frozen_post_digest`, clears `write_freeze=False`, sets `'active'`. `rollback_interrupted_migration(...)` executes `undo_fn`, verifies `compute_frozen_state_digest(db) == frozen_pre_digest` (`ProtocolRollbackVerificationError("DIGEST_MISMATCH")` on mismatch), clears `write_freeze=False`, sets `'rolled_back'`.
   - **Ordered Downgrade Gate (`F-O01-02`)**: `request_protocol_rollback(...)` rejects direct switchback whenever `not freeze_confirmed` or `reconcile_fn is None` or `rebuild_fn is None` or `verify_digest_fn is None` (`DirectRollbackForbiddenError("ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD")`, emitting `ops_rollback_rejected`). Only runs `freeze_writes` (`'write_frozen'`) -> `reconcile_fn` + `rebuild_fn` (`'reconciling'`) -> `verify_digest_fn` (`True` required; stays `'write_frozen'` on `False`) -> commit downgraded version & `'rolled_back'`, `write_freeze=False`, `ops_protocol_rolled_back` audit.
2. **Wired Open Writers (`BLOCKER-12A-02`)**:
   - **Python**: Call `assert_writers_allowed(db)` BEFORE acquiring business locks in `job_service.py` (`create_job`, `claim_job`, `claim_job_target`, `run_next_pending_job_once`, `run_job`), `publication_service.py` (`write_revisions_fenced`, `stage_publication_manifest`, `commit_publication`), and `generation_service.py` (`create_or_get_generation`, `claim_generation`, `append_stream_event_fenced`, `complete_generation_fenced`, `cancel_generation`).
   - **Go (`adminstore/ops_lifecycle.go` + `httpserver/handlers.go` + `server.go`)**:
     - `adminstore`: `checkOpsWriteAllowed(ctx)` invoked (when `c.opsWriteFreezeCheckEnabled`) before opening TX in mutating store methods (`BindStagedDocument`, `TombstoneDocument`, `RestoreTombstonedDocument`, `CreateJob`, `CreateSystemMaintenanceJob`, `RetryJob`, `CancelJob`, `CreateOrGetGeneration`, `CancelGeneration`, `CreateKnowledgeBase`, `UpdateKnowledgeBase`, `ArchiveKnowledgeBase`, `DeleteKnowledgeBase`, `CreateRbacBinding`, `DeleteRbacBinding`, `CreateConfigWithAudit`, `UpdateConfigWithAudit`, `DeleteConfigWithAudit`, `BatchUpdateConfigsWithAudit`, `CreateUser`, `UpdateUser`, `ToggleUserStatus`, `DeleteUser`) — leaving frozen `configs.go` and `retrieval_mode_cas.go` untouched!
     - `httpserver`: `OpsWriteFreezeGuard(cfg, store, logger, next)` wired both in `server.go:New` (under `Trace` so `X-Trace-Id` is active) and around mutating route registrations in `registerRoutes` / `registerRoutesForServer` (`handlers.go`, deduplicated via a request-context marker so nested wrapping never double-audits): when `cfg.OpsWriteFreezeCheckEnabled` is `true`, rejects mutating `POST`/`PUT`/`PATCH`/`DELETE` routes (incl. `PUT /api/v1/admin/config/retrieval/mode` and `:cancel`) BEFORE route handlers run (`503 WRITE_FROZEN` or `503 WRITE_FREEZE_UNAVAILABLE` + `emitAuditRejection` -> `RecordRejectionAudit` / `StandaloneRejectionSink` spill fallback). Explicitly exempt ONLY: `GET`/`HEAD`/`OPTIONS`, `/health`, read-only query POSTs (`/api/graph/query`, `/api/v1/graph/query`, `/api/qa`, `/api/nl2cypher/generate`, `/api/nl2cypher/execute`), auth session endpoints (`/api/v1/auth/login`, `/api/v1/auth/logout`, `/api/v1/auth/register`), and `/api/v1/admin/audit/events/replay` (which runs its own JWT + global `logs:clean` authz).

---

## 3. `GI-WO-090.02`: Separate-Budget Graceful Drain, Lease Invalidation & Late-Write Fencing (`F-O01-03`, `F-O01-04`, `F-J02-01`)

### 3.1 Go Separate Drain Budgets, `generationStreamHub.Drain` & Ordered Shutdown (`config.go`, `app.go`, `server.go`, `handlers.go`, `generations_native.go`, `ops_lifecycle.go`)
1. **Strictly Independent Configuration Budgets (`config.go`)**:
   - `HTTPDrainTimeoutSeconds int` (`HTTP_DRAIN_TIMEOUT_SECONDS`, default `10`, clamped `>= 1`).
   - `GenerationDrainTimeoutSeconds int` (`GENERATION_DRAIN_TIMEOUT_SECONDS`, default `15`, clamped `>= 1`).
   - `DrainLeaseNodeID string` (`OPS_DRAIN_NODE_ID`, defaults to hostname/instance token).
   - `app.go:Run()` passes `time.Duration(cfg.HTTPDrainTimeoutSeconds)*time.Second` and `time.Duration(cfg.GenerationDrainTimeoutSeconds)*time.Second` independently to `server.ShutdownWithBudgets(httpTimeout, genTimeout)` — NEVER one shared `15*time.Second` context!
2. **Backwards-Compatible `registerRoutes` + Active Stream `drainCh` (`ADV-12A-02`)**:
   - Preserve `registerRoutes(...)`'s exact existing variadic signature for all `30+` existing test callers. Add internal `registerRoutesForServer(..., serverHooks)` sharing the `generationStreamHub` and `draining` flag created/owned by `New(cfg, logger)` (`server.go`).
   - `generationStreamHub` maintains `drainCh chan struct{}` (`sync.Once` closed on `BeginDrain()`) + `activeStreams sync.WaitGroup` (`TrackStream() func()`). Inside `handleDocQAGenerationEventsSSE` (`generations_native.go`), the `select` loop observes `<-hub.DrainSignal()` (alongside `streamCtx.Done()`, `wakeCh`, `ticker.C`) so active SSE handlers terminate cleanly inside `genCtx` even when `httpServer.Shutdown(httpCtx)` exhausted `httpTimeout` (`F-O01-03`: Go's `httpServer.Shutdown` does NOT cancel `r.Context()`!).
   - While `draining.Load() == true`: new `POST /api/v1/docqa/generations` and new claim mutations fail closed `503 SERVER_DRAINING` + `emitAuditRejection` (`RecordRejectionAudit` / `StandaloneRejectionSink` spill fallback).
3. **Mandatory Ordered Shutdown (`Server.ShutdownWithBudgets(httpTimeout, genTimeout)`)**:
   - Fixes legacy `server.go:117-129` (which closed `graphService` and `adminStore` BEFORE `httpServer.Shutdown`):
     1. **Step 1 (Mark Draining)**: `s.draining.Store(true)` (zero new claims).
     2. **Step 2 (HTTP Drain on Own Budget)**: `httpCtx, httpCancel := context.WithTimeout(context.Background(), httpTimeout); httpErr := s.httpServer.Shutdown(httpCtx); httpCancel()`. Even if `httpErr == context.DeadlineExceeded` (`F-O01-03`), MUST continue to Step 3!
     3. **Step 3 (Generation Drain on Separate Independent Budget)**: Create fresh `genCtx, genCancel := context.WithTimeout(context.Background(), genTimeout)` (`defer genCancel()`); run `genDrained := s.generationHub.Drain(genCtx)` (which closes `drainCh` and waits on `activeStreams` up to `genCtx`).
     4. **Step 4 (Fail-Safe Non-Orphaning Lease Invalidation under Stage 10 Lock Order, `BLOCKER-12A-01`)**: If `!genDrained` OR owned non-terminal `docqa_generations` exist for `DrainLeaseNodeID`, invoke `s.adminStore.InvalidateActiveLeasesOnDrain(cleanupCtx, s.cfg.DrainLeaseNodeID)` BEFORE closing `adminStore`:
        - **Stage 10 Lock Order**: Locks `admin_users ORDER BY id ASC FOR UPDATE` **BEFORE** `docqa_generations ORDER BY generation_id ASC FOR UPDATE` (plus `ops_protocol_state` Rank 0 read-only/first if checked).
        - For owned non-terminal `state = 'running'` rows: transitions strictly via **`terminateLockedGenWithFailureTx`** (`state = 'failed'`, `error_code = 'GENERATION_LOST'`, `error_message = 'draining generation timed out before completion'`, `generation_epoch = generation_epoch + 1`, `claimed_by = NULL`, `lease_expires_at = NULL`, single persisted `kind = 'failed'` row in `docqa_stream_events` honoring `uq_docqa_stream_events_terminal`, and `same_tx` audit into `audit_event_ledger` with `Outcome: "failed"`!).
        - For owned unstarted `state = 'accepted'` rows: resets `claimed_by = NULL, lease_expires_at = NULL, generation_epoch = generation_epoch + 1` (reclaimable while stale-epoch callers are fenced out!).
     5. **Step 5 (Close Dependencies Strictly LAST)**: Close `s.graphService.Close(...)` and `s.adminStore.Close()` strictly **AFTER** Step 2 + Step 3 + Step 4 (`dependenciesClosedAfterDrain == true`). Legacy `Server.Shutdown(ctx)` follows the exact same order (HTTP shutdown -> generation drain -> DB/Neo4j close). Add `server_test.go` unit tests proving Step 2 timeout still executes Step 3 & Step 5 ordering.

### 3.2 Python Separate-Budget Worker Drain & Non-Orphaning Lease Reset (`ops_drain_service.py`, `job_service.py`, `main.py`)
1. **`backend/admin/services/job_service.py` (`stop_background_worker_with_budget`)**:
   - Sets `_worker_stop_event.set()` & `_worker_wake_event.set()` FIRST (zero new job/target claims), calls `_worker_thread.join(timeout=timeout)` using independent `JOB_WORKER_DRAIN_TIMEOUT_SECONDS` (env var, default `10s`, distinct from HTTP budget), returns `joined: bool` (`stop_background_worker()` delegates to it).
2. **`backend/services/ops_drain_service.py` (`graceful_drain_worker_and_close`)**:
   - Returns `WorkerDrainReport` (`stopped_claims`, `joined`, `drain_timed_out`, `invalidated_jobs`, `invalidated_targets`, `invalidated_generations`, `dependencies_closed_after_drain`, `elapsed_ms`).
   - Exact ordered steps:
     1. Stop worker claims & join up to independent `worker_drain_timeout` (never shares HTTP drain budget, `F-O01-03`).
     2. If `not joined` (`F-O01-04`, `F-J02-01`) OR `invalidate_owned_leases=True`:
        - **Stage 7 Lock Order (`admin_jobs -> admin_job_targets ORDER BY kb_id ASC, doc_id ASC`)**:
          - Target rows (`admin_job_targets` where `state = 'running'` and owned/expired): reset `state = 'pending'`, `claim_epoch = claim_epoch + 1`, `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `error_message = 'DRAIN_TIMEOUT'` (matching exact Stage 7 `models.py` column names so `claim_job_target` re-claims cleanly at bumped `claim_epoch`!).
          - Job rows (`admin_jobs` where `status = 'running'` and owned/expired): reset `status = 'pending'`, `claim_epoch = claim_epoch + 1`, `claimed_by = NULL`, `claim_expires_at = NULL`, `last_heartbeat_at = NULL`, `started_at = NULL`, `version = COALESCE(version, 1) + 1`, `error_message = 'DRAIN_TIMEOUT'` (matching exact `models.py` column names so `claim_job` re-claims cleanly on restart!).
        - **Stage 10 Lock Order (`admin_users ORDER BY id ASC -> docqa_generations ORDER BY generation_id ASC`)**:
          - Owned `state = 'running'` rows: terminate cleanly via `generation_service._terminate_locked_gen_with_failure(db, gen, db_now, error_code="GENERATION_LOST", error_message="worker drain timeout")` (`state = 'failed'`, single terminal `'failed'` stream event, `generation_epoch = generation_epoch + 1`, `same_tx` audit); unstarted `'accepted'` rows bump `generation_epoch` and clear `claimed_by`/`lease_expires_at`.
        - Record `same_tx` `ops_worker_drain_fenced` audit into `audit_event_ledger`. Late-returning external threads holding stale epochs are rejected by `write_revisions_fenced` / `commit_publication` / `append_stream_event_fenced` (`0` live DB mutations, only isolated old-epoch side effects).
     3. Invoke `close_dependencies_fn()` strictly **AFTER** Step 2 (`dependencies_closed_after_drain = True`).
   - `backend/main.py:shutdown_event` calls `ops_drain_service.graceful_drain_worker_and_close(...)` cleanly.

---

## 4. `GI-WO-090.03`: Explicit Partial-Failure Reconciliation Supervisor (`F-L04`, `F-L05`, `F-G02`, `F-C02`)

### 4.1 Explicit Invocation & Resumable `state IN ('retired', 'cleaning')` GC (`ops_reconcile_supervisor.py`, `BLOCKER-12A-03`)
- **Explicit Invocation Only**: `run_reconciliation_sweep(...)` is invoked ONLY via operator/supervisor entrypoint or CLI — **NEVER** implicitly inside `backend/main.py:startup_event`.
- **Exact Signature**:
  `run_reconciliation_sweep(db: Session, *, cleaner_id: str, system_principal_id: int, system_auth_version: int, staging_root: Optional[Path] = None, deleters: Optional[Dict[str, Callable[[str], None]]] = None, spill_replay_fn: Optional[Callable[[], Dict[str, Any]]] = None, limit: int = 50, orphan_grace_seconds: int = 0, now_fn: Optional[Callable[[], datetime]] = None, trace_id: Optional[str] = None, emit_audit: bool = True) -> ReconciliationReport`
- **Ordered Idempotent Sweep**:
  1. **Stage 7 Lease Recovery**: `job_service.recover_stale_running_jobs_once(db)` + `job_service.reclaim_expired_targets_once(db)` (strict `admin_jobs -> admin_job_targets` lock order; terminal states preserved).
  2. **Stage 10 Generation Reaping (`F-G02`)**: `generation_service.reap_expired_generations_once(db, limit=limit, now_fn=now_fn)` (strict `admin_users -> docqa_generations` lock order; single terminal state + single terminal stream event).
  3. **Stage 6 Orphan Staging Hygiene**: If `staging_root` provided, reconciles expired un-bound `staged`/`cleaning` upload rows cleanly using Stage 6 fencing without modifying active `bound` or protected live paths.
  4. **Stage 8 Multi-Leg GC Reconciliation (`state IN ('retired', 'cleaning')`, `F-L04`, `F-L05`)**:
     - Queries `publication_manifests` where `state IN ('retired', 'cleaning')` (`ORDER BY manifest_id ASC`, skipping `'purged'` / `full_purged=True` unless validating replay).
     - **Case A (`state == 'retired'`)**: Invokes `publication_service.claim_manifest_for_gc(db, manifest_id=..., cleaner_id=cleaner_id, now_fn=now_fn)`. If `claimed=True`, runs `publication_service.reconcile_manifest_gc(db, manifest_id=..., cleaner_id=cleaner_id, cleaning_epoch=claim_res["cleaning_epoch"], deleters=deleters, now_fn=now_fn)`. If `claimed=False`, classifies deferred reason (`HOLD_ACTIVE`, `ACTIVE_READER_PIN`, `RETENTION_NOT_EXPIRED`, `NOT_RETIRED_OR_CURRENT`, `INVALID_GC_LEGS`, `MISSING_GC_LEG_KEY`, etc.), increments `gc_manifests_deferred`, and appends structured alert (`0` deletes!).
     - **Case B (`state == 'cleaning'` and `full_purged == False` — Partial-Failure Resume, `F-L04-01`)**: Does **NOT** call `claim_manifest_for_gc` (which requires `state=='retired'`). Instead opens a TX acquiring Stage 8 `§P1a` lock order (`document_publications -> publication_manifests -> publication_reader_pins -> admin_job_targets -> document_upload_stagings`):
       - Re-verifies ALL eligibility & protection invariants: `not legal_hold`, `not history_hold`, `current_manifest_id != manifest_id`, zero active `publication_reader_pins`, `retention_until <= db_now`, zero live `pending`/`running` `AdminJobTarget`, zero `staged`/`bound` `document_upload_stagings` for `(kb_id, doc_id)`, and valid `gc_legs_json` (`F-L04-02`, `F-L04-03`, `F-L05` -> defers with alert and executes `0` deletes if any protection triggers!).
       - Preserves authoritative `cleaning_epoch` if `cleaning_claimed_by == cleaner_id` (or performs fenced takeover `cleaning_epoch += 1, cleaning_claimed_by = cleaner_id` when taking over an orphaned cleaner), commits/releases lock, and calls `publication_service.reconcile_manifest_gc(db, manifest_id=..., cleaner_id=cleaner_id, cleaning_epoch=active_epoch, deleters=deleters, now_fn=now_fn)` which visits ONLY incomplete legs (`done`/`skipped` legs remain `0` extra deleter calls!).
     - **Case C (`state == 'purged'` and `full_purged == True`)**: Skips without extra deleter calls (`0` extra mutations).
  5. **Optional Stage 11 Spill Replay**: Runs `spill_replay_fn()` when supplied and accumulates counts.
  6. **Redacted Summary Audit**: When `emit_audit=True`, records redacted `ops_reconcile_sweep` via `admin.services.audit_ledger_service.record_audit_event_tx` (`actor_id=system_principal_id`, `actor_auth_version=system_auth_version`, `scope_type="system"`, `source_plane="python_worker"`, `delivery_mode="same_tx"`), keeping `doc_qa.py` free of `admin.*` imports.

---

## 5. `GI-WO-100.01..03`: Cross-Stage E2E Journey, Capacity/Quality Baseline & Layered Conclusion

### 5.1 `GI-WO-100.01` Cross-Stage E2E Journey (`F-UI01-01..03`, `F-A03`, `F-P06`, `F-U02`)
1. **Frontend Offline State & Epoch Isolation (`frontend/tests/e2e-journey-state-offline.test.cjs`)**:
   - Exercises real `GenerationSessionCoordinator`, `adminSession`, `retrievalMode`, and `docQa` error classification (`F-UI01-01`):
     - `KB-A` active generation request paused -> switch `KB-B` (`switchKb`) -> delayed `KB-A` deltas/completion/errors/finally dropped (`A_ONLY = 0` in KB-B state, answer text, citations, history cache keys).
     - `switchPrincipal` / `logout` drops delayed previous-principal callbacks identically.
     - Observes all `4` UI states (`idle` -> `accepted`/`running` -> `failed`/`AUTHORIZATION_REVOKED`/`STREAM_EXPIRED`/`completed`), explicit retry/reconnect cursor via `buildReconnectCursor`, zero stale concatenation across retries.
     - Existing `20/20` `.cjs` tests + triple `tsc -p tsconfig.{json,app.json,node.json} --noEmit --incremental false` MUST remain `0` errors.
2. **Offline Python Stage 12 E2E & Ops Unit Suite (`backend/tests/check_ops_and_e2e_unit.py`)**:
   - SQLite-isolated per `check_migration_cleanup_guards.py` (§1.1 #5): temporary `GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL="sqlite:///..."`, `if engine.dialect.name != "sqlite": raise SystemExit(9)`.
   - Covers `GI-WO-090.01` (`F-O01-01..02`: read-only startup compat, interrupted migration write-freeze blocking `job_service`/`publication_service`/`generation_service` + digest-verified rollback, direct switchback rejection `ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD` + ordered `freeze -> reconcile -> rebuild -> verify_digest -> cutback`), `GI-WO-090.02` (`F-O01-03..04`, `F-J02-01` worker separate-budget drain + non-orphaning `pending` reset / `GENERATION_LOST` termination + late-return `0` mutations + dependencies closed strictly after drain), `GI-WO-090.03` (`F-L04-01..04`, `F-L05-01..08`, `F-G02-01..06`, partial `'cleaning'` resume & 3-sweep convergence), `GI-WO-100.01` (`F-UI01-02` positive flow & `F-UI01-03` all `4` failure-recovery branches), and `GI-WO-100.02` (`F-Q01-01` 6 questions + `F-Q02-01` 4-dimension citation scoring).
3. **Real PG16 & Live `-race` `cmd/api` Integration Suite (`go-backend/internal/httpserver/ops_e2e_l2_realpg_test.go`, `TestOpsAndE2EL2RealPG`, plus `server_test.go` / `app_test.go`)**:
   - Runs under `RBACEnforceBusinessAPI=true`, `RBACAuthzMode="go_db"`, `AuthVersionEnforce=true` against disposable PG16 (`cache.qs.al/library/postgres:16-alpine`) + compiled `-race` `cmd/api` binary probes:
     - `server_test.go` / `app_test.go`: unit proofs of `ShutdownWithBudgets` (HTTP timeout still runs `generationHub.Drain(genCtx)` via `drainCh`, closes dependencies strictly LAST; `OpsWriteFreezeGuard` returns `503 WRITE_FROZEN` / `503 WRITE_FREEZE_UNAVAILABLE` + `RecordRejectionAudit`).
     - `F-O01-01..04` real PG16 `ops_protocol_state` + `Server.ShutdownWithBudgets` + `InvalidateActiveLeasesOnDrain`: verifies HTTP budget timeout never aborts generation drain budget, active `running` generations terminate cleanly with `GENERATION_LOST` + `same_tx` audit (`Outcome: "failed"`) before `adminStore.Close()`, late stale-epoch writes fail fenced with `0` mutations.
     - `F-UI01-02` positive full journey: Go upload -> stage -> bind (`doc_bind` audit) -> job `pending`/`claim`/`running` -> staged invisible -> `commit_publication` -> graph projection (`ReadSnapshot`) -> QA + SSE stream + citations -> delete/tombstone denies doc/download/graph/QA -> restore (`pending` rebuild, zero stale graph resurrection) -> end-to-end `X-Trace-Id` & `audit_event_ledger` correlation (`0` canary leaks).
     - `F-UI01-03` all `4` recovery branches: (1) upload/stage bind failure -> orphan cleanup + fresh retry; (2) worker lease expiry + retry `claim_epoch` bump + late old-epoch fence; (3) SSE disconnect / mid-stream error -> gap-free `last_seq` reconnect / regenerate; (4) partial multi-leg GC failure -> `"pending_cleanup"` (`full_purged=false`, `state='cleaning'`) -> `run_reconciliation_sweep` -> `"purged"` (`full_purged=true`), keeping restored docs protected.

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
- **Layer 1 (Offline Verification)**: Go `-race`, Python migration rollback `16/16`, Stage 5-12 Python unit & AST suites (`run_unified_boundary_guards.py` `29/30` baseline only), Frontend offline `.cjs` (`20+` existing + `e2e-journey-state-offline.test.cjs`) + triple `tsc --noEmit --incremental false`.
- **Layer 2 (Disposable PG16 + Live `-race` `cmd/api` + Isolated Doubles)**: All Stage 2-12 Real-PG `-race` L2 suites (`SKIP=0`, `FAIL=0`, `0` race), PG16 `migrate` x2 -> `rollback` -> `migrate`, compiled `-race` `cmd/api` probes (`F-O01`, `F-UI01`, `F-U02`, trace continuity, zero canary), capacity/6-question baseline with `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"`.
- **Layer 3 (Explicit `NOT_PROVED` / `HOLD` Perimeter)**:
  1. External live Neo4j / Milvus / external LLM provider benchmarks & live Chromium Playwright browser E2E; unsigned `C-CAP`, `C-QUALITY`, `C-AUDIT`, `C-OPS`, `C-LIFE`, `C-UI`, `C-AUTH`, `C-PUB`, `C-JOB`, `C-GEN`.
  2. Shared-dev / production deployment cutover, `git commit` / `git push` / branch merge (explicitly withheld / unauthorized).
  3. Pre-existing `main HEAD` baseline issues outside B01-B08 (`check_docqa_reasoning_profile_unit.py` missing `scope` kwarg in test; `run_unified_boundary_guards.py` `CASE migration_cleanup` `check_test_stack_reindex.py` & `check_test_stack_services.py`).
  4. Deferred backlog units `B09`-`B11` (`N-075`, `N-080`).

---

## 6. Planned `$WT12` Deliverables & Explicit `NOT_PROVED` Summary
| Layer | Planned `$WT12` Editable & New Files (Step 12B Only — Zero Edits in Step 12A; Read-Only §1.2b Untouched) |
|---|---|
| Python Schema, Ops & Writer Freeze | `backend/admin/models.py`, `backend/admin/migrate_ops_control_plane.py`, `backend/services/ops_switchover_service.py`, `backend/services/ops_drain_service.py`, `backend/services/ops_reconcile_supervisor.py`, `backend/admin/services/job_service.py`, `backend/services/publication_service.py`, `backend/services/generation_service.py`, `backend/main.py` |
| Python Stage 12 Tests | `backend/tests/check_migrate_ops_control_plane_rollback_unit.py`, `backend/tests/run_migration_rollback_smoke.py` (`16/16`), `backend/tests/check_ops_and_e2e_unit.py` |
| Go Config, Lifecycle, Freeze & Drain | `go-backend/internal/config/config.go`, `go-backend/internal/app/app.go`, `go-backend/internal/adminstore/ops_lifecycle.go`, `go-backend/internal/adminstore/{client,document_staging,jobs,generations,knowledge_bases,rbac_bindings,users,configs_audited}.go`, `go-backend/internal/httpserver/{server,handlers,generations_native}.go` |
| Go & Frontend Stage 12 Tests | `go-backend/internal/adminstore/ops_lifecycle_test.go`, `go-backend/internal/app/app_test.go`, `go-backend/internal/httpserver/{server_test,ops_e2e_l2_realpg_test}.go`, `frontend/tests/e2e-journey-state-offline.test.cjs` |
| Delivery & Conclusion Reports | `docs/system-redesign/prep08/GI090_100_OPS_AND_E2E_IMPLEMENTATION_DELIVERY.md`, `docs/system-redesign/prep08/gi090-100-author-evidence-20261123/MANIFEST.json`, `docs/system-redesign/prep08/GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_20261123.md` |

Explicitly `NOT_PROVED` in Stage 12 until external/prod signoff: live external Neo4j/Milvus/LLM & live Chromium E2E, signed thresholds (`C-CAP`/`C-QUALITY`/`C-OPS`/`C-AUDIT`), shared-dev/prod cutover, pre-existing `main HEAD` failures outside B01-B08, and deferred `B09`-`B11`.
