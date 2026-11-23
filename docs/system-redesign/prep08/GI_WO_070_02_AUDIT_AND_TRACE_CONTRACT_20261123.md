# Stage 11 Vertical Contract -- `GI-WO-070.02`: Business Action Fail-Closed Audit, Durable Rejection Buffer & Trace Continuity

- **Contract ID**: `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_20261123`
- **Date**: `2026-11-23`
- **Work Order & Plan Unit**: `GI-WO-070.02` (`N-070.02`: business action -> fail-closed audit & trace integration), `GI-R-08`
- **Covered Failure Fixtures & Spec Sections**: `F-U01-01`, `F-U02-01`, `LIFECYCLE_AUDIT_CONTRACT.md` `U1`, and explicit scope-boundary alignment for `F-U01-03` (`N-070.01`)
- **Base Isolated Worktree Reference (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `142` status entries; Stage 10 accepted via `GI060_GENERATIONS_AND_STREAM_IMPLEMENTATION_DELIVERY_V3.md`)
- **Planned Stage 11 Isolated Worktree (`$WT11`, NOT created during Step 11A-1)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT10` dirty/untracked set)
- **Step 11A-1 Contract-Only Guarantee**: Zero edits to `$WT3..$WT10`, main repo source/tests/roadmap/formal ledgers, `.env`, or Docker/DB.

### Mandatory Non-Regression & Freeze Guarantees
1. **Zero Edits to ALL `9/9` Stage 2-4 Frozen Files**: Every Stage 11 change MUST keep all `9` frozen files byte-for-byte identical between `$WT10` and `$WT11`.
2. **Zero Changes to Python's `7`-Route Internal Inventory**: `backend/api/routes/doc_qa_internal.py`, `backend/api/route_registry.py`, `backend/admin/api/route_registry.py`, and `backend/tests/check_python_internal_route_inventory_unit.py` MUST remain untouched (`7` exact internal routes preserved).
3. **Zero Schema Edits to `admin_logs` or Prior Stage Tables**: `admin_logs`, `admin_qa_traces`, and all Stage 0-10 tables keep identical columns, constraints, and indexes. `audit_event_ledger` and `audit_event_consumptions` are strictly additive.
4. **Backwards-Compatible `businessPermissionGuard` Hooks**: `newBusinessPermissionGuard`, `wrap`, `allowRequest`, `allowRequestWithScope`, `checkPermissionWithScope`, `auditDenied`, and `auditDeniedWithScope` MUST keep their exact signatures and add strictly nil-safe optional audit-ledger/spill interfaces so zero existing Stage 2-10 unit/HTTP mocks break.

---

## 1. Authoritative Inputs, Pinned `$WT10` File Hashes & `9/9` Frozen Parity Ledger

### 1.1 Authoritative Specifications & `$WT10` Baseline Files (Verified on Disk)

| File | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/LIFECYCLE_AUDIT_CONTRACT.md` | `7622` | `cda282f0e7d584bbbbf4e6a6c6146fac2ed2111a68149c8f70bebc89a612ff2a` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json` | `105610` | `5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc` |
| `docs/system-redesign/API_DATA_CONTRACT.md` | `82781` | `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab` |
| `$WT10/backend/admin/models.py` | `28226` | `c48c022409a3666fdf3e4aaa82e12d10ad72310f1a85059005e94c98382d481d` |
| `$WT10/backend/core/logger.py` | `8465` | `a384b164ab47fe26cd691c6c598fff69ea7d8005916f133345f7c297b27d7572` |
| `$WT10/backend/services/qa_trace_runtime.py` | `3282` | `d08dc98d989299d48a334a00ac53b882321f967e7051b67f3a10b24ce7ec8ca1` |
| `$WT10/backend/admin/services/qa_trace_service.py` | `11102` | `0406f18548a2e76e10e7157fdb9b2343cdedc6bd798a454bae5623a2c4baabb7` |
| `$WT10/backend/services/publication_service.py` | `54904` | `eb7a9ae6edb6fc0af923affe2efb2e7d81e65dd1d045c36c35e98bfd8c1c3e99` |
| `$WT10/backend/services/generation_service.py` | `38866` | `e605c4ad6b40c45e9d56d142cf23b53db66f6e6c58d1f717aab88045ea344fd1` |
| `$WT10/backend/api/routes/doc_qa.py` | `16103` | `1c1abd448d0e8a02fff1b62e307170ac89d06ecdde2951b8d9dd14b62ea9cb3b` |
| `$WT10/backend/tests/run_migration_rollback_smoke.py` | `3146` | `0c1a16c42d898c6c7f2c8b13c3f4eb188d9e5b0af49b6ec7d3a8ed174993f93b` |
| `$WT10/backend/tests/check_python_internal_route_inventory_unit.py` | `1557` | `b1fd5d22ef1323b854bdd42618b578000be90ee289eb84bbb23441edfe566a2d` |
| `$WT10/go-backend/internal/config/config.go` | `7746` | `78e646876b4ddf2e30f1bcac33e4d63d4f12f575fee6db2c27023bc239b75de0` |
| `$WT10/go-backend/internal/adminstore/client.go` | `33285` | `6be21a9183704933da575b65756a02b092edf896107b7b2c354afcab27215533` |
| `$WT10/go-backend/internal/adminstore/logs.go` | `18096` | `431e754b14a84f91b09f86a893b474aed19e9ee05603168356181d3d0dff9d00` |
| `$WT10/go-backend/internal/adminstore/document_staging.go` | `28484` | `3094269b93d83a5142d9b6b01053a628b8bb751aba3a64fe94384bd07a3224a9` |
| `$WT10/go-backend/internal/adminstore/jobs.go` | `48167` | `1ebb7f8431403bce53d6e3a1c61d313593aaeab55fb80ace7adb73fc46eb4153` |
| `$WT10/go-backend/internal/adminstore/generations.go` | `42249` | `4fc02f57ea3243f4cdce692fe34d3e88f9475b12e47939ddc463cb65e1407f97` |
| `$WT10/go-backend/internal/adminstore/knowledge_bases.go` | `23007` | `dd00bb8a28af19ad9a14b4389579964d96ce54300e9a4ca1211663067bb81bae` |
| `$WT10/go-backend/internal/httpserver/authz_middleware.go` | `14967` | `a4efb280da878ffeec474aed472fa996b49127478d27b3611af883ad49f8d27d` |
| `$WT10/go-backend/internal/httpserver/admin_config_native.go` | `40299` | `8733495f2543609a02c39fda98b215fdd829186c879a1e4d4c469b3b0e857517` |
| `$WT10/go-backend/internal/httpserver/admin_logs_native.go` | `11249` | `0b98225be8981e6c5db0853573c65766df6e9f5ac9a77302ad1cca4bf8ad1b2e` |
| `$WT10/go-backend/internal/httpserver/generations_native.go` | `26876` | `15219dff4bf912042d055785400c629cab11a522826b8255b51ec78d7eae4734` |
| `$WT10/go-backend/internal/httpserver/qa_scope.go` | `11677` | `e95cd259f47af06c3679ec6fa3a4d1b57937d29865cad1a104d888caeaedcb16` |
| `$WT10/go-backend/internal/httpserver/handlers.go` | `84069` | `bd25ce291e8817a4aa2f6bc067fba5dcebf1ae85133ecba0f6d1553c3ceb7b8a` |
| `$WT10/go-backend/internal/httpserver/middleware.go` | `3243` | `cff51bafa2f54175c82fec7f0b0dfa3683c0a1ded5ca7d397c6ca8ad4a34e86c` |
| `$WT10/go-backend/internal/httpserver/server.go` | `3405` | `152dbea19ab1c14fdbee716928c6a2d1ab526505f29cf0dc364c70fc5e5e999b` |

### 1.2 Pinned `9/9` Stage 2-4 Frozen Files (MUST Remain Byte-Identical in `$WT11`)

| File | Frozen SHA-256 |
|---|---|
| `go-backend/internal/adminstore/config_offline_reader.go` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` |
| `go-backend/internal/adminstore/config_authz_facts.go` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` |
| `go-backend/internal/adminstore/retrieval_mode_cas.go` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` |
| `go-backend/internal/httpserver/retrieval_mode_input.go` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` |
| `go-backend/internal/adminstore/client_test.go` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` |
| `frontend/tests/identity-client-offline.test.cjs` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` |
| `go-backend/internal/httpserver/admin_identity_contract_test.go` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` |
| `go-backend/internal/adminstore/configs.go` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` |
| `go-backend/internal/adminstore/rbac_seed.go` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` |

---

## 2. Additive Schema, Consumer Idempotency & Dual-Dialect Migration

### 2.1 `audit_event_ledger` (`AdminAuditEventLedger`)

Strictly additive table following Stage 6-10 migration parity rules (**ZERO ORM `CheckConstraint` declarations in `backend/admin/models.py`**; all `CHECK` constraints are created inside `backend/admin/migrate_audit_event_ledger.py` on both PostgreSQL 16 and SQLite 3.45.1):

| Column | PG16 / SQLAlchemy Type | Nullable / Default | Normative Semantics |
|---|---|---|---|
| `id` | `BIGINT GENERATED ALWAYS AS IDENTITY` / `BigInteger().with_variant(Integer, "sqlite")` | `NOT NULL`, `PRIMARY KEY` | Monotonic surrogate key. |
| `event_id` | `VARCHAR(128)` / `String(128)` | `NOT NULL` | Globally unique idempotency key per logical audit event (e.g. `doc_bind:<doc_id>`, `pub_commit:<manifest_id>`, `rej:<uuid>`). |
| `trace_id` | `VARCHAR(100)` / `String(100)` | `NULL` | Correlated HTTP/job `X-Trace-Id` value. |
| `actor_id` | `INTEGER` / `Integer` | `NULL` | **Deliberately NO `FOREIGN KEY` to `admin_users(id)`** so rejection audits for missing, deleted, or unknown principals never fail with PG SQLSTATE `23503`. |
| `actor_subject` | `VARCHAR(255)` / `String(255)` | `NULL` | Redacted principal handle (`email`/`username`/`anonymous`); never raw JWT or credential. |
| `actor_auth_version` | `BIGINT` / `BigInteger` | `NULL` | Observed JWT/DB `auth_version` when present. |
| `scope_type` | `VARCHAR(32)` / `String(32)` | `NOT NULL`, `DEFAULT 'global'` | `global` \| `tenant` \| `project` \| `kb` \| `system`. |
| `tenant_id` | `VARCHAR(100)` / `String(100)` | `NULL` | Target tenant scope. |
| `project_id` | `VARCHAR(100)` / `String(100)` | `NULL` | Target project scope. |
| `kb_id` | `VARCHAR(100)` / `String(100)` | `NULL` | Target knowledge base scope. |
| `action` | `VARCHAR(100)` / `String(100)` | `NOT NULL` | Canonical action (`document_bound`, `job_created`, `publication_committed`, `config_updated`, `authz_denied`, `auth_rejected`, etc.). |
| `resource` | `VARCHAR(100)` / `String(100)` | `NOT NULL` | Canonical resource (`kb_document`, `job`, `publication`, `docqa_generation`, `config`, `rbac_binding`, `kb_scope`, `auth_session`). |
| `resource_id` | `VARCHAR(128)` / `String(128)` | `NULL` | Stable target identifier. |
| `outcome` | `VARCHAR(32)` / `String(32)` | `NOT NULL` | `success` \| `denied` \| `denied_soft_allow` \| `rejected` \| `failed` \| `replayed`. |
| `error_code` | `VARCHAR(64)` / `String(64)` | `NULL` | Structured error code (`PERMISSION_DENIED`, `TOKEN_REVOKED`, `INVALID_TOKEN`, `KB_CROSS_SCOPE`, `CONFIG_CAS_REQUIRED`, etc.). |
| `source_plane` | `VARCHAR(32)` / `String(32)` | `NOT NULL`, `DEFAULT 'go_control'` | `go_control` \| `python_worker` \| `spill_replay`. |
| `delivery_mode` | `VARCHAR(32)` / `String(32)` | `NOT NULL`, `DEFAULT 'same_tx'` | `same_tx` \| `independent_tx` \| `spill_replay`. |
| `details_json` | `TEXT` / `Text` | `NOT NULL`, `DEFAULT '{}'` | Pre-redacted JSON object; ZERO secrets or full prompt/answer bodies. |
| `occurred_at` | `TIMESTAMPTZ` / `DateTime(timezone=True)` | `NOT NULL`, `server_default=func.now()` | Event origin timestamp (UTC). |
| `persisted_at` | `TIMESTAMPTZ` / `DateTime(timezone=True)` | `NOT NULL`, `server_default=func.now()` | Ledger row insertion timestamp (UTC). |

Constraints & Indexes (defined identically in `migrate_audit_event_ledger.py` and ORM `models.py` for non-CHECK items):
- `uq_audit_event_ledger_event_id`: `UNIQUE (event_id)`
- `ix_audit_event_ledger_trace_occurred`: `(trace_id, occurred_at)`
- `ix_audit_event_ledger_action_outcome`: `(action, outcome, occurred_at)`
- `ix_audit_event_ledger_scope_occurred`: `(kb_id, resource, occurred_at)`
- `ix_audit_event_ledger_actor_occurred`: `(actor_id, occurred_at)`
- Migration-level `CHECK` constraints (`migrate_audit_event_ledger.py` only):
  - `ck_audit_event_ledger_outcome`: `outcome IN ('success', 'denied', 'denied_soft_allow', 'rejected', 'failed', 'replayed')`
  - `ck_audit_event_ledger_source_plane`: `source_plane IN ('go_control', 'python_worker', 'spill_replay')`
  - `ck_audit_event_ledger_delivery_mode`: `delivery_mode IN ('same_tx', 'independent_tx', 'spill_replay')`
  - `ck_audit_event_ledger_scope_type`: `scope_type IN ('global', 'tenant', 'project', 'kb', 'system')`

### 2.2 `audit_event_consumptions` (`AdminAuditEventConsumption`) -- Consumer Idempotency (`F-U01-01`)

Guarantees `"event E per consumer_id yields strictly ONE terminal effect"` even across duplicate delivery or crash replay:
- `id`: `BIGINT GENERATED ALWAYS AS IDENTITY` / `BigInteger().with_variant(Integer, "sqlite")`, `PRIMARY KEY`
- `consumer_id`: `VARCHAR(128) NOT NULL`
- `event_id`: `VARCHAR(128) NOT NULL`
- `outcome`: `VARCHAR(32) NOT NULL DEFAULT 'applied'` (migration `CHECK` `ck_audit_event_consumptions_outcome`: `outcome IN ('applied', 'skipped')`)
- `effect_hash`: `VARCHAR(64) NULL`
- `consumed_at`: `TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP` (`DateTime(timezone=True)`, `server_default=func.now()`)
- `uq_audit_event_consumptions_consumer_event`: `UNIQUE (consumer_id, event_id)`
- `ix_audit_event_consumptions_event_id`: `(event_id)`

### 2.3 Reversible Dual-Dialect Migration (`backend/admin/migrate_audit_event_ledger.py`)

- CLI flags match sibling `migrate_*.py` scripts: `--database-url`, `--dry-run`, `--rollback`.
- `--rollback` drops `audit_event_consumptions` then `audit_event_ledger` via `DROP TABLE IF EXISTS` without altering `admin_logs`, `admin_qa_traces`, or any Stage 0-10 table.
- Added as Case `#15` (`migrate_audit_event_ledger`) in `backend/tests/run_migration_rollback_smoke.py` backed by `backend/tests/check_migrate_audit_event_ledger_rollback_unit.py` (`SUMMARY total=15 failed=0`).

---

## 3. Fail-Closed Same-TX Mutation Audit & Consumer Idempotency (`F-U01-01`)

### 3.1 Global Lock Order Extension (Zero AB-BA Cycles)
Every Stage 11 transaction preserves the Stage 6-10 strict global lock order and places append-only audit tables strictly **last**:
1. `admin_users` (`SELECT ... FOR UPDATE` when principal/auth_version lock is required)
2. Business parent & child tables (`knowledge_bases` -> `knowledge_base_documents` / `document_upload_stagings` -> `admin_jobs` -> `admin_job_targets` -> `doc_chunk_revisions` -> `publication_manifests` -> `document_publications` -> `docqa_generations` -> `docqa_stream_events`, or `admin_configs`, or `admin_user_role_bindings`)
3. Audit sink tables **LAST**: `admin_logs` -> `audit_event_ledger` (`INSERT ... ON CONFLICT (event_id) DO NOTHING RETURNING id`) -> `audit_event_consumptions` (`INSERT ... ON CONFLICT (consumer_id, event_id) DO NOTHING RETURNING id`).

Append-only audit inserts never lock or modify `admin_users` or business rows, guaranteeing zero AB-BA deadlocks with Stage 6-10 workflows.

### 3.2 Same-TX Fail-Closed Helpers (`audit_ledger.go` & `audit_ledger_service.py`)

- **Go (`go-backend/internal/adminstore/audit_ledger.go`)**:
  - `RecordAuditEventTx(ctx context.Context, tx *sql.Tx, req AuditEventRequest) (inserted bool, err error)`:
    1. Normalizes defaults (`SourcePlane="go_control"`, `DeliveryMode="same_tx"`, `ScopeType=resolved`, non-empty `EventID`), then runs `Redactor.RedactAuditRequest(&req)` **before** any DB SQL or logging.
    2. Invokes optional fault-injection hook (from context or `*Client` test hook) **before** executing SQL so `F-U01-01` tests can deterministically inject audit `INSERT` failure prior to commit.
    3. Executes `INSERT INTO audit_event_ledger (...) VALUES (...) ON CONFLICT (event_id) DO NOTHING RETURNING id`.
    4. `sql.ErrNoRows` => returns `(false, nil)` (idempotent replay of same `event_id`). Any non-nil DB error => returns `(false, err)`, forcing the caller's `defer rollbackUnlessCommitted(tx)` to **roll back the entire authoritative business mutation**.
  - `ClaimAuditEventConsumptionTx(ctx context.Context, tx *sql.Tx, consumerID, eventID, outcome string, effectHash *string) (claimed bool, err error)` and `ConsumeAuditEventOnce(ctx, consumerID, eventID, applyFn)`: executes `INSERT INTO audit_event_consumptions (...) ON CONFLICT (consumer_id, event_id) DO NOTHING RETURNING id`; runs `applyFn(ctx, tx)` **only** when `claimed == true`, guaranteeing single terminal effect per `(consumer_id, event_id)`.
- **Python (`backend/admin/services/audit_ledger_service.py`)**:
  - `record_audit_event_tx(db: Session, ..., before_insert_hook=None) -> bool`: uses `sqlalchemy.dialects.postgresql.insert` / `sqlite.insert(...).on_conflict_do_nothing(index_elements=["event_id"]).returning(AdminAuditEventLedger.id)`, **never commits or opens an inner independent commit**, and raises on fault/error so the enclosing business transaction rolls back cleanly.
  - `claim_audit_event_consumption_tx(db: Session, consumer_id: str, event_id: str, ...)` & `consume_audit_event_once(...)`: matching dual-dialect `ON CONFLICT (consumer_id, event_id) DO NOTHING RETURNING id` single-effect guard.

### 3.3 Authoritative Mutations Wired Same-TX (`0` Business Commits Without Audit)

| Plane & Module | Mutations Wired Same-TX Before `Commit()` | Fail-Closed Rollback Behavior |
|---|---|---|
| Go `document_staging.go` | `BindStagedDocument` (fresh bind only, `!Replay`), `TombstoneDocument`, `RestoreTombstonedDocument` | On `RecordAuditEventTx` failure: TX rolls back; `BindStagedDocument` runs `rollbackArtifact()` so no bound doc, staging transition, or dangling file persists. |
| Go `jobs.go` | `CreateJob`, `CreateSystemMaintenanceJob`, `RetryJob`, `CancelJob` | Called inside existing `tx` alongside `insertJobAuditLog` prior to `tx.Commit()`; failure rolls back `admin_jobs` & `admin_job_targets`. |
| Go `generations.go` | `CreateOrGetGeneration` (`!Replay`), `CancelGeneration` (transitioned), `TerminateRevokedGeneration` (each terminated row) | Called inside existing `tx` prior to `tx.Commit()`; failure rolls back `docqa_generations` & `docqa_stream_events`. |
| Go `knowledge_bases.go` | `CreateKnowledgeBase`, `UpdateKnowledgeBase`, `ArchiveKnowledgeBase`, `DeleteKnowledgeBase` (on state change) | Called inside `tx` prior to `tx.Commit()`; failure rolls back `knowledge_bases`. |
| Go `rbac_bindings.go` & `users.go` | `CreateRbacBinding`, `DeleteRbacBinding`, `CreateUser`, `UpdateUser`, `ResetUserPassword`, `ToggleUserStatus`, `DeleteUser`, `BatchUpdateUserStatus`, `BatchDeleteUsers`, `BatchResetUserPasswords`, `ChangeProfilePasswordBySubjectWithAuthVersion` | Called inside existing `tx` alongside `insertRbacBindingAuditLog` / `insertUserAuditLog` / `insertAuthAuditLog` prior to `tx.Commit()`; failure rolls back user/RBAC/auth_version changes. |
| Go `configs_audited.go` + `admin_config_native.go` | `CreateConfigWithAudit`, `UpdateConfigWithAudit`, `DeleteConfigWithAudit`, `BatchUpdateConfigsWithAudit` (invoked via optional `adminConfigAuditedStore` interface on `*adminstore.Client`; legacy `adminConfigStore` mocks fall back cleanly) | Runs `admin_configs` + `admin_logs` + `RecordAuditEventTx` in **one** TX while leaving frozen `configs.go` (`dbbf4490...`) and `retrieval_mode_cas.go` (`0b692e62...`) byte-identical. |
| Python `publication_service.py` | `commit_publication` (before `before_commit_hook` & `db.commit()`), `reconcile_manifest_gc` (when finalizing/quarantining/completing GC) | Any exception rolls back `document_publications`, `publication_manifests`, `admin_job_targets`, and `admin_logs`. |
| Python `generation_service.py` | `create_or_get_generation` (fresh insert), `cancel_generation` (transition), `terminate_revoked_generation` (terminated rows) | Failure rolls back `docqa_generations` & `docqa_stream_events`. |

### 3.4 `F-U01-03` Scope Boundary & Stage 2 CAS Parity Clarification
- `retrieval/mode` CAS (`PUT /api/v1/admin/config/retrieval/mode` via `retrieval_mode_http.go` + frozen `retrieval_mode_cas.go`) already implements `expected_version` CAS with same-TX `admin_logs`, and `admin_config_native.go` rejects non-CAS `retrieval_mode` writes with `409 CONFIG_CAS_REQUIRED` (Stage 11 also audits those rejections).
- Generic non-`retrieval_mode` config writes (`admin_config_native.go` -> `CreateConfigWithAudit` / `UpdateConfigWithAudit`) remain `BLOCKED_DECISION` with respect to `expected_version` CAS semantics (`F-U01-03` requires formal `C-API`/`C-DATA` owner signoff on `expected_version` field, conflict `status`/`error_code`, and optional compatibility policy) and Stage 11 explicitly does **not** fabricate CAS or treat `version + 1` in frozen `configs.go` as proved CAS.

---

## 4. Independent-TX Rejection Audit, Durable Spill Buffer & `AUDIT_DURABILITY_GAP` (`F-U02-01`)

### 4.1 3-Tier Rejection Audit State Machine (`persisted_db` -> `buffered_spill` -> `AUDIT_DURABILITY_GAP`)

`Client.RecordRejectionAudit(ctx context.Context, req AuditEventRequest) RejectionAuditOutcome` NEVER joins a caller's rolled-back business transaction and NEVER relaxes or suppresses the HTTP denial (`401`/`403`/`400`/`409`/`503`):

1. **Step 0 -- Mandatory Pre-Sink Redaction & Event ID**: Assign `EventID` (`"rej-" + randomHex16` when empty), set `DeliveryMode = "independent_tx"`, and execute `Redactor.RedactAuditRequest(&req)` **before** touching DB, spill file, or logger.
2. **Step 1 -- Independent PG Transaction (`State = "persisted_db"`)**:
   - If `c != nil && c.db != nil` and DB sink is healthy: open a brand-new `tx, err := c.db.BeginTx(ctx, nil)` (independent of any business TX), invoke `RecordAuditEventTx(ctx, tx, req)`, and `tx.Commit()`.
   - If `Commit()` succeeds: return `RejectionAuditOutcome{State: "persisted_db", EventID: req.EventID, TraceID: req.TraceID}`.
3. **Step 2 -- Durable Local JSONL Spill Buffer (`State = "buffered_spill"`)**:
   - Entered whenever primary PG DB is `nil`/unavailable or Step 1 fails (`BeginTx`/`Exec`/`Commit`/fault hook).
   - Configured via `config.Config`: `AuditRejectionSpillPath` (`AUDIT_REJECTION_SPILL_PATH`, empty by default in zero-value unit-test `Config{}` so legacy tests never create disk artifacts unless configured; explicitly set in server runtime & Stage 11 tests) and `AuditRejectionSpillMaxBytes` (`AUDIT_REJECTION_SPILL_MAX_BYTES`, default `10485760` = 10 MiB when path is non-empty).
   - Under process-wide `sync.Mutex` + POSIX advisory `syscall.Flock(fd, LOCK_EX)`:
     * If `spillPath == ""` or `spillMaxBytes <= 0` or `fileStat.Size() + len(line) > spillMaxBytes` or `OpenFile(O_CREATE|O_WRONLY|O_APPEND, 0600)` fails -> treat durable spill as **unavailable** and jump to Step 3 (`AUDIT_DURABILITY_GAP`).
     * Serialize one compact redacted JSON line terminated by `\n` (fields: `schema_version: 1`, `event_id`, `trace_id`, `actor_id`, `actor_subject`, `actor_auth_version`, `scope_type`, `tenant_id`, `project_id`, `kb_id`, `action`, `resource`, `resource_id`, `outcome`, `error_code`, `source_plane`, `details`, `occurred_at`).
     * Execute full write AND **`f.Sync()` (`fsync`)** BEFORE releasing `flock`/mutex! Only after `f.Sync()` succeeds does it increment `SpillBufferedCount`, emit redacted `slog.Warn("audit rejection buffered to durable spill", ...)`, and return `State = "buffered_spill"`.
4. **Step 3 -- Dual-Sink Failure (`State = "AUDIT_DURABILITY_GAP"`, `GapAlertEmitted = true`)**:
   - Entered when **both** DB sink AND durable spill buffer fail (or spill buffer disabled/full/unwritable).
   - **Never** returns `200 OK` or fakes `persisted_db` / `buffered_spill`.
   - Atomically increments `DurabilityGapCount` (`atomic.Int64`), records `lastGapEventID` / `lastGapTraceID` / `lastGapAt` / `lastGapReason` in `AuditObservabilitySnapshot`, invokes optional registered `AlertHook(AuditDurabilityAlert)`, and emits structured redacted `slog.Error("AUDIT_DURABILITY_GAP", "alert_code", "AUDIT_DURABILITY_GAP", "event_id", ..., "trace_id", ..., "action", ..., "error_code", ..., "gap_count", ...)`.

### 4.2 Crash-Safe Idempotent Spill Replay (`Client.ReplayDurableSpill`)

On startup, periodic admin action, or `POST /api/v1/admin/audit/events/replay`:
- Acquires the spill mutex + `flock`, reads `spillPath` line-by-line:
  * Valid `\n`-terminated JSON lines are replayed in bounded batches into PG `audit_event_ledger` with `delivery_mode = "spill_replay"` via `RecordAuditEventTx` (`ON CONFLICT (event_id) DO NOTHING`).
  * Any incomplete trailing line lacking `\n` (crash-torn tail) or malformed line is NOT silently swallowed as replayed: logged with structured warning (`TORN_SPILL_RECORD_SKIPPED`) and preserved/quarantined without aborting replay of valid complete records.
- Replays are **100% idempotent**: re-running `ReplayDurableSpill` produces `0` duplicate rows in `audit_event_ledger`.
- Only after PG `tx.Commit()` succeeds does replay compact `spillPath` via write-to-temp (`0600`) -> `f.Sync()` -> `os.Rename(tmp, spillPath)` -> parent dir `fsync`!

### 4.3 HTTP Rejection Wiring & Native Audit Endpoints

- **`authz_middleware.go` (strictly additive & nil-safe on `businessPermissionGuard`)**:
  - Preserves existing `businessPermissionGuard` struct & method signatures; asserts optional `auditRejectionLedgerWriter` on `g.adminStore` plus fallback spill writer from `g.cfg.AuditRejectionSpillPath` so even `g.adminStore == nil` (`503 AUTHZ_UNAVAILABLE`) executes the 3-tier rejection pipeline (`persisted_db` -> `buffered_spill` -> `AUDIT_DURABILITY_GAP`).
  - Covers all `allowRequestWithScope` / `allowGoDBRequest` / `allowLocalJWTSoftRequest` / `checkPermissionWithScope` denial branches: missing token (`401 UNAUTHORIZED`), invalid/expired JWT (`401 INVALID_TOKEN`/`TOKEN_EXPIRED`), missing `auth_version` claim (`401 TOKEN_REVOKED`), `authz.ErrTokenRevoked` (`401 TOKEN_REVOKED`), `authz.ErrUnauthorized` (`401 INVALID_TOKEN`), `!result.Allowed` (`403 PERMISSION_DENIED` + `denied_soft_allow`), store unavailable (`503 AUTHZ_UNAVAILABLE`), and stage-2 `checkPermissionWithScope` failures.
- **Route-Level Rejections**: `qa_scope.go` (`writeQAScopeRejectionAudit`, `writeQAAuthzRejectionAudit`), `generations_native.go` (`resolveLiveCaller` `401`/`503`, `403 FORBIDDEN`, `400 KB_CROSS_SCOPE`/`SCOPE_INVALID`), `admin_config_native.go` (`409 CONFIG_CAS_REQUIRED`, `409 CONFIG_ALREADY_EXISTS`, `400 INVALID_BODY`), and nil-safe optional hook on `retrieval_mode_http.go` (`401`/`403`/`400`/`409`).
- **Go Native Audit Query & Status Routes (`admin_audit_native.go`, mounted in `handlers.go` before `/api/v1/admin/`)**:
  - `GET /api/v1/admin/audit/events`: `withRouteOwner("go-native", guard.wrap("logs:read", ...))`; supports filters (`trace_id`, `event_id`, `action`, `outcome`, `resource`, `kb_id`, `actor_id`, `page`, `page_size`); if `kb_id != ""` enforces stage-2 `guard.checkPermissionWithScope(r, "logs:read", ...)` via `kbStore`.
  - `GET /api/v1/admin/audit/events/status`: `withRouteOwner("go-native", guard.wrap("logs:read", ...))`; returns non-secret `AuditObservabilitySnapshot` (`spill_buffered_count`, `spill_replayed_count`, `durability_gap_count`, `spill_pending_lines`, `last_gap_event_id`, `last_gap_trace_id`, `last_gap_at`).
  - `POST /api/v1/admin/audit/events/replay`: `withRouteOwner("go-native", guard.wrap("logs:clean", ...))`; runs `ReplayDurableSpill(r.Context())` and returns `{replayed_count, duplicate_skipped, torn_skipped, remaining_lines}`.

---

## 5. Deterministic Redaction & Diagnostic Trace Continuity (`F-U01-01`, `LIFECYCLE_AUDIT_CONTRACT.md` `U1`)

### 5.1 Shared Go + Python Deterministic Secret & Prompt/Answer Redaction

Implemented symmetrically in `go-backend/internal/adminstore/audit_redact.go` and `backend/core/redaction.py`:
- **Sensitive Credential Keys (case-insensitive match -> `"[REDACTED]"`)**: `token`, `secret`, `password`, `passwd`, `pwd`, `api_key`, `apikey`, `authorization`, `cookie`, `set-cookie`, `credential`, `private_key`, `access_key`, `refresh_token`, `session_id`, `signature`, `bearer`, `dsn`, `admin_secret_key`, `token_canary`.
- **Prompt / Answer / Body Keys (never stored plaintext in ordinary logs, `admin_logs`, `audit_event_ledger`, spill JSONL, or `admin_qa_traces` -> `"[REDACTED_TEXT len=<N> sha256=<12hex>]"`)**: `question`, `prompt`, `answer`, `answer_preview`, `final_answer`, `conversation_history`, `messages`, `raw_text`, `content`, `context`, `chunks`, `document_text`, `snippet`, `prompt_canary`.
- **Inline Pattern Scrubbing (applied recursively to every string field, log message, exception text, error summary, and JSON payload)**:
  - `Bearer <token>` (`(?i)Bearer\s+[A-Za-z0-9._\-~+/]+=*`) -> `"Bearer [REDACTED]"`
  - Compact JWS/JWT (`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`) -> `"[REDACTED_JWT]"`
  - Key prefixes (`(?i)(?:sk|pk|api|tok|sec|key)[-_][A-Za-z0-9_-]{8,}`) -> `"[REDACTED_SECRET]"`
  - URI embedded credentials (`(?i)(postgres(?:ql)?|neo4j|bolt|redis|https?)://[^:\s/@]+:[^@\s]+@`) -> `"$1://[REDACTED]:[REDACTED]@"`
  - Inline canary/key-value assignments (`(?i)(token_canary|prompt_canary|password|secret|api_key|authorization)\s*[:=]\s*([^\s,;'"}\]]+)`) -> `"$1=[REDACTED]"`
  - Explicit runtime-registered secrets (non-empty strings `>= 8` chars such as configured `AdminSecretKey`, `AIAPIKey`, `InternalServiceToken`, and test-registered canary values) -> exact replacement `"[REDACTED]"`.
- **Mandatory Hardening of Existing Loggers & Sinks**:
  - `backend/core/logger.py` (`SensitiveDataFilter`): MUST replace `f"{value[:2]}***{value[-2:]}"` with full `"[REDACTED]"` (eliminating partial prefix/suffix leakage) and recursively scrub `record.getMessage()`, `record.context` (dicts, lists, strings), AND `exception` text in both `JSONFormatter` and `TextFormatter`.
  - `backend/api/routes/doc_qa.py`: MUST remove raw `"question": payload.question` (lines `168`, `309`) and unsanitized exception/item strings from `logger.*` `context`, replacing them with redacted length/hash metadata (`question_len`, `question_sha256_prefix`).
  - `go-backend/internal/adminstore/logs.go` (`RecordBusinessAudit`): MUST scrub `req.Details` and `req.ErrorMessage` with the Go redactor before inserting into `admin_logs`.
  - `go-backend/internal/httpserver/middleware.go` (`Trace` & `RequestLogging`): `RequestLogging` logs `"trace_id", w.Header().Get(traceHeader)` alongside `method`, `path` (path only, never query string secrets or request/response bodies), `status`, `duration_ms`, and `remote_addr`.

### 5.2 QA Diagnostic Trace Redaction & Bounded Drop Accounting (`qa_trace_runtime.py` & `qa_trace_service.py`)

To satisfy `LIFECYCLE_AUDIT_CONTRACT.md` line 45 (*"Diagnostic traces must not mask dropped traces as complete evidence -> bounded retry / drop counter"*) AND `F-U01-01` zero-canary leakage WITHOUT breaking existing unit tests:
1. **Unit-Test Signature & Telemetry Parity**:
   - `record_qa_trace(...)` MUST keep calling `qa_trace_service.create_trace(db, QATraceCreate(...))` with `(db, payload)` positional arguments (preserving `tests/check_docqa_reasoning_profile_unit.py`).
   - `generation_snapshot["reasoning_profile"]`, `generation_snapshot["usage"]` (needed by `tests/check_qa_cost_summary_unit.py`), `retrieval_snapshot["scope"]`, `model`, `top_k`, `latency_ms`, `retrieval_count`, and `citation_count` remain intact.
2. **Trace Content Redaction**:
   - Before constructing `QATraceCreate` (and enforced inside `QATraceService.create_trace` as defense-in-depth), `question` and `answer_preview` are transformed to `"[REDACTED_TEXT len=<N> sha256=<12hex>]"` (or `None` if `answer_preview` empty), and `retrieval_snapshot` / `generation_snapshot` / `response_snapshot` / `error_message` pass through `redact_structure(...)` / `redact_text(...)` so zero `TOKEN_CANARY`, `PROMPT_CANARY`, JWT, or raw prompt/answer prose reaches `admin_qa_traces` or logs.
3. **Bounded Retry & Non-Masking Drop Metrics**:
   - `record_qa_trace` attempts `qa_trace_service.create_trace` up to `max_attempts = 2` (1 retry on `None` return or exception; if attempt 1 returns a non-`None` object such as a `QATraceItem` or test `MagicMock`, returns immediately without extra call).
   - If all bounded attempts fail (`None` or exception): increments thread-safe runtime counter `diagnostic_trace_drop_count`, updates `last_dropped_trace_id` / `last_drop_error`, logs redacted warning `"DIAGNOSTIC_TRACE_DROPPED"` with `trace_id`, `qa_type`, `drop_count`, and exposes `get_diagnostic_trace_metrics()` (`reset_diagnostic_trace_metrics_for_test()` for isolated unit testing). Never falsely reports diagnostic trace persistence when dropped.

---

## 6. Stage 11 File Plan (`$WT11`) & Explicit `NOT_PROVED` Perimeter

### 6.1 Planned `$WT11` Deliverables (Step 11B Only -- Zero Changes in Step 11A-1)

| Layer | File | Action | Notes |
|---|---|---|---|
| Python Migration & ORM | `backend/admin/models.py`, `backend/admin/migrate_audit_event_ledger.py`, `backend/tests/check_migrate_audit_event_ledger_rollback_unit.py`, `backend/tests/run_migration_rollback_smoke.py` | Modify / Create | Additive `AdminAuditEventLedger` + `AdminAuditEventConsumption`; reversible PG16+SQLite migration (`15/15` smoke cases); `admin_logs` & prior tables untouched. |
| Python Redaction, Audit & Trace | `backend/core/redaction.py`, `backend/core/logger.py`, `backend/admin/services/audit_ledger_service.py`, `backend/services/publication_service.py`, `backend/services/generation_service.py`, `backend/services/qa_trace_runtime.py`, `backend/admin/services/qa_trace_service.py`, `backend/api/routes/doc_qa.py` | Create / Modify | Same-TX audit + single-effect consumer guard; deterministic redaction; bounded retry + `diagnostic_trace_drop_count`; `7`-route internal inventory untouched. |
| Go Store & Redaction/Spill | `go-backend/internal/config/config.go`, `go-backend/internal/adminstore/audit_redact.go`, `go-backend/internal/adminstore/audit_ledger.go`, `go-backend/internal/adminstore/configs_audited.go`, `go-backend/internal/adminstore/logs.go`, `go-backend/internal/adminstore/document_staging.go`, `go-backend/internal/adminstore/jobs.go`, `go-backend/internal/adminstore/generations.go`, `go-backend/internal/adminstore/knowledge_bases.go`, `go-backend/internal/adminstore/rbac_bindings.go`, `go-backend/internal/adminstore/users.go` | Create / Modify | Same-TX `RecordAuditEventTx`; 3-tier rejection audit + `fsync` JSONL spill + crash-safe `ReplayDurableSpill` + `AUDIT_DURABILITY_GAP`; `9/9` frozen files untouched (`configs.go` & `retrieval_mode_cas.go` preserved via `configs_audited.go`). |
| Go HTTP & Tests | `go-backend/internal/httpserver/middleware.go`, `go-backend/internal/httpserver/authz_middleware.go`, `go-backend/internal/httpserver/qa_scope.go`, `go-backend/internal/httpserver/generations_native.go`, `go-backend/internal/httpserver/admin_config_native.go`, `go-backend/internal/httpserver/retrieval_mode_http.go`, `go-backend/internal/httpserver/admin_audit_native.go`, `go-backend/internal/httpserver/handlers.go`, `go-backend/internal/adminstore/audit_ledger_test.go`, `go-backend/internal/httpserver/admin_audit_native_test.go`, `backend/tests/check_audit_and_trace_unit.py` | Create / Modify | Trace continuity, nil-safe rejection hooks on `businessPermissionGuard`, `/api/v1/admin/audit/events*`, Real-PG L2 `F-U01-01` & `F-U02-01` tests. |

### 6.2 Explicit `NOT_PROVED` Perimeter

1. **External Remote SIEM / WORM Log Sinks & Retention Signoff (`C-AUDIT` / `C-OPS`)**: Production `T_audit` retention schedule, external SIEM shipping, and hardware WORM storage remain `BLOCKED_DECISION` / outside Stage 11 local + disposable PG16 + local JSONL spill scope.
2. **Generic Config `expected_version` CAS (`F-U01-03` Beyond Stage 2 `retrieval_mode`)**: `retrieval/mode` CAS is already verified in Stage 2 (`retrieval_mode_cas.go`); generic non-`retrieval_mode` `admin_configs` `expected_version` CAS policy still requires formal `C-API`/`C-DATA` owner signoff and is NOT inferred or claimed proved by Stage 11.
3. **Real Hardware Disk Power-Loss Beyond POSIX `fsync` & Disposable PG16 Container**: Crash replay (`ReplayDurableSpill`) proves POSIX `flock` + `f.Sync()` + atomic temp-file `os.Rename` + torn-tail resilience in Go/PG16 tests, not physical storage controller firmware power-loss.
4. **Live External LLM / Production Data Flows**: Only disposable PG16 + local HTTP/Python test harnesses and synthetic probes (`TOKEN_CANARY`, `PROMPT_CANARY`) are exercised; zero real secrets or shared dev databases are touched.

---

## 7. Observable Verification Matrix (`OV11-01` .. `OV11-07`)

| ID | Target Invariant / Fixture | Required Proof & Exact Verification Criterion |
|---|---|---|
| `OV11-01` | Additive Schema & Dual-Dialect Migration Parity | `check_migrate_audit_event_ledger_rollback_unit.py` + `run_migration_rollback_smoke.py` (`15/15` exit `0`) + disposable PG16 upgrade/rollback/re-upgrade check verifying `audit_event_ledger` (`actor_id` nullable without FK), `audit_event_consumptions`, all `CHECK` constraints (`ck_audit_event_*`), unique keys, and indexes match `models.py` with `0` changes to `admin_logs` or prior tables. |
| `OV11-02` | `F-U01-01` Same-TX Fail-Closed Audit & Single-Effect Idempotency (Real PG16 `-race`) | Real PG16 Go + Python fault injection prior to `Commit()` on document bind (including `rollbackArtifact` verification), tombstone/restore, job create/cancel, generation create/cancel, KB mutation, RBAC/user mutation, config write (`configs_audited.go`), and `commit_publication`: injected audit `INSERT` error forces `100%` business rollback (`0` committed business rows). Replaying identical `event_id` into `RecordAuditEventTx` yields `1` row; consuming `event E` twice under `(C, E)` via `ConsumeAuditEventOnce` yields `effect_count == 1`. |
| `OV11-03` | `F-U02-01` Independent-TX Rejection Audit, Durable Spill & `AUDIT_DURABILITY_GAP` (Real PG16 `-race`) | (a) Authz denial (`401`/`403`/`400`) rolls back business TX while independent rejection row persists in PG16 `audit_event_ledger` across store reopen. (b) Primary PG audit DB down/closed -> HTTP still denies (`401`/`403`), spill JSONL writes & `fsync`s 1 redacted line; after restart + `ReplayDurableSpill`, PG has `1` row (`delivery_mode='spill_replay'`) and second replay inserts `0` duplicates; torn-tail tolerance test passes. (c) Dual fault (DB down AND spill unwritable/full/disabled) -> HTTP STILL denies, `DurabilityGapCount` increments, and structured `AUDIT_DURABILITY_GAP` alert log emits with `0` fake persistence claims. |
| `OV11-04` | `F-U01-01` Zero-Canary Redaction Across Logs, Audit & QA Traces | End-to-end probe sending synthetic `TOKEN_CANARY` (in `Authorization: Bearer ...` / config / errors) and `PROMPT_CANARY` (in DocQA `question` / `answer` / snapshot): grep/SQL inspection confirms `0` hits of raw `TOKEN_CANARY` or `PROMPT_CANARY` across Go `slog`, Python `logger`, `admin_logs`, `audit_event_ledger`, spill JSONL, and `admin_qa_traces` (including `doc_qa.py`, `qa_trace_runtime.py`, and `qa_trace_service.py`). |
| `OV11-05` | QA Trace Continuity, Drop Accounting & HTTP Route Surface | `record_qa_trace` bounded retry (`max_attempts=2`) + `diagnostic_trace_drop_count` increment on DB failure verified by Python unit test; `check_docqa_reasoning_profile_unit.py` & `check_qa_cost_summary_unit.py` pass unchanged; Go `GET /api/v1/admin/audit/events`, `/status`, `POST /replay` enforce `logs:read`/`logs:clean` + `auth_version` + `X-GraphInsight-Route-Owner: go-native` + `X-Trace-Id` continuity + KB scope checks. |
| `OV11-06` | `9/9` Stage 2-4 Frozen Parity & `7`-Route Python Inventory | Byte-for-byte SHA-256 verification confirms `9/9` Stage 2-4 frozen files match Section 1.2 identically and `check_python_internal_route_inventory_unit.py` passes (`7` exact internal routes). |
| `OV11-07` | Full Regression & Clean Host Hygiene | `go test -race -count=1 ./...` (`0` fail), ALL Real-PG Go `-race` L2 suites (`SKIP=0 FAIL=0`), Python unit + `run_unified_boundary_guards.py` (`0` Stage 11 regressions), Stage 11 AST/hygiene check, `0` leaked Docker containers/procs/tmp artifacts. |
