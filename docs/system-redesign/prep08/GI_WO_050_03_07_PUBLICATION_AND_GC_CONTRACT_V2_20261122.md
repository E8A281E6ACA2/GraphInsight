# Stage 8 Vertical Contract V2 — `GI-WO-050.03`..`GI-WO-050.07`: Versioned Publication Staging, Readability Receipt, Unique Publication Commit, Cancel-vs-Publish Arbitration & Pin-Protected Multi-Leg GC Reconciliation

- **Contract ID**: `GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_V2_20261122`
- **Revision Lineage**: Supersedes V1 (`GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_20261122.md`, `24741` B, SHA-256 `dfe0c957394480831aa88003eaeff8925385ee12f69c89c08e3268920c3c8cfb`), resolving all 4 blockers (`BLOCKER-8A-01`..`BLOCKER-8A-04`) and 2 advisories (`ADV-8A-01`..`ADV-8A-02`) from V1 Pre-Code Review (`GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_REVIEW_20261122.md`, `11567` B, SHA-256 `37431dd575c691cea57f746495ac19b89f38c2fced22e24d2a24792a1ab809e4`). Both V1 artifacts remain unmodified on disk.
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-050.03` (versioned staging), `GI-WO-050.04` (readability receipt), `GI-WO-050.05` (fenced unique publication commit & `P1a` guarded revision write), `GI-WO-050.06` (cancel-vs-publish deterministic arbitration `F-J03`), `GI-WO-050.07` (pin-protected exclusive GC & multi-leg reconciliation `F-P05-04..12`, `F-L04-01..04`).
- **Base Isolated Worktree Reference (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` status entries; Stage 7 accepted via `GI050_01_02_JOB_FENCING_INDEPENDENT_REVIEW.md` `b1d57f5e...`).
- **Target Isolated Worktree (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT7`'s `107` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at V2 Freeze)

| File | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` |
| `docs/system-redesign/LIFECYCLE_AUDIT_CONTRACT.md` | `7622` | `cda282f0e7d584bbbbf4e6a6c6146fac2ed2111a68149c8f70bebc89a612ff2a` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `$WT7/backend/admin/models.py` | `18033` | `f2c85e8e67fb2993192c18b7502bea8b7569353a736934752a369920508e8ced` |
| `$WT7/backend/admin/services/job_service.py` | `120865` | `a5b0071e4c5cedf206534511b435da553b0d620649d8b7f0fa68485d84e471e2` |
| `$WT7/backend/services/chunk_revision_lifecycle.py` | `11199` | `d2aa92908712e386a513c90ffd30d32ba14178797c86034bc19429d748b0306e` |
| `$WT7/backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` |
| `$WT7/backend/tests/run_migration_rollback_smoke.py` | `2930` | `c88754f61972c5d819b8467723cab4e8745c0677864b75c873fa3c757e51fd25` |
| `$WT7/go-backend/internal/adminstore/jobs.go` | `48167` | `1ebb7f8431403bce53d6e3a1c61d313593aaeab55fb80ace7adb73fc46eb4153` |
| `$WT7/go-backend/internal/adminstore/document_registry.go` | `16069` | `8a5c69f99d4e6d3c89bfd1becd008bf8e3783e0b714ee0b07a8d534a7574bc70` |
| `$WT7/go-backend/internal/httpserver/handlers.go` | `79687` | `9461c546ece92f76a75af8efb1eea51de801b5dec5fbdfb2e12366d79d103c82` |
| `$WT7/go-backend/internal/httpserver/documents_native.go` | `73415` | `aa5c92a56bab9bf952f3404800312e9cfcb15e9c3352ab00fd620e2fa02addd8` |
| `$WT7/go-backend/internal/httpserver/document_scope_helpers.go` | `14460` | `1d3987bb625398e875298b6e753c3724ba2a4457ef093a8a75dc34b87796b023` |
| `$WT7/go-backend/internal/httpserver/admin_jobs_native.go` | `44860` | `d1800b363ce385883ac606b2528330df26e866102ab95aeb5cce07b757d74a87` |

Frozen invariants carried forward unchanged:
- `9/9` Stage 2–4 frozen files MUST remain byte-for-byte identical between `$WT7` and `$WT8`.
- Existing tables `admin_jobs`, `knowledge_base_documents`, `document_upload_stagings`, and `chunk_revisions` MUST NOT have columns or indexes modified or added in Stage 8 (preserving `m5a_schema_check.py`, `jobs_test.go`, `internal_delegation_l2_pg_test.go`, and all 12 prior migration rollback tests intact).
- `$WT3..$WT7` and main repo code directories MUST remain untouched.

---

## 2. Additive Schema & Reversible Migration (`BLOCKER-8A-04` Closed)

Add 4 new SQLAlchemy ORM models (`backend/admin/models.py`) obeying ALL dual-dialect SQLite `Base.metadata.create_all()` rules:
- **ZERO `CheckConstraint` declarations inside ORM `__table_args__`** (PG `CHECK` constraints are created and dropped strictly by `backend/admin/migrate_publication_and_gc.py`).
- **ALL `TIMESTAMPTZ` defaults in `models.py` MUST use `server_default=func.now()`** (NEVER PG-only `text("NOW()")`), and boolean/integer/text `server_default`s use SQLite+PG portable literals (`text("0")`, `text("1")`, `text("false")`, `text("true")`, `text("'staging'")`, etc.).
- **ALL partial unique indexes in `models.py`** specify BOTH `postgresql_where=text("idempotency_key IS NOT NULL")` AND `sqlite_where=text("idempotency_key IS NOT NULL")` (matching `DocumentUploadStaging`).
- In `backend/admin/migrate_publication_and_gc.py` (`--action migrate|rollback [--dry-run] [--database-url ...]`):
  - Map PostgreSQL `NOW()` vs SQLite `CURRENT_TIMESTAMP`.
  - Execute `--action rollback` in strict child-before-parent drop order: `publication_gc_ledger`, `publication_reader_pins`, `document_publications`, `publication_manifests`.
  - Support PG16 and SQLite idempotently across dry-run, forward migrate, repeat migrate, dry-run rollback, rollback, repeat rollback, and re-migrate.

### 2.1 `document_publications` (`DocumentPublication`)
- `id`: PK (`BIGSERIAL`/`SERIAL` PG / `INTEGER PRIMARY KEY AUTOINCREMENT` SQLite)
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `current_generation`: `BIGINT NOT NULL` (`CHECK (current_generation >= 1)`)
- `current_manifest_id`: `VARCHAR(128) NOT NULL`
- `current_source_version`: `BIGINT NULL`
- `current_delete_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (current_delete_epoch >= 0)`)
- `current_revision_digest`: `VARCHAR(64) NOT NULL`
- `version`: `INTEGER NOT NULL DEFAULT 1` (`CHECK (version >= 1)`)
- `updated_at`: `TIMESTAMPTZ NOT NULL` (`func.now()` ORM / `NOW()` PG / `CURRENT_TIMESTAMP` SQLite)
- Constraint: `UNIQUE (kb_id, doc_id)` named `uq_doc_pub_kb_doc`

### 2.2 `publication_manifests` (`PublicationManifest`)
- `manifest_id`: `VARCHAR(128) PRIMARY KEY`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `generation`: `BIGINT NOT NULL` (`CHECK (generation >= 1)`)
- `job_id`: `INTEGER NULL REFERENCES admin_jobs(id) ON DELETE SET NULL`
- `target_claim_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (target_claim_epoch >= 0)`)
- `worker_id`: `VARCHAR(100) NULL`
- `staging_id`: `VARCHAR(64) NULL` (optional Stage 6 staging correlation ID for `F-P05-07` live-binding guard; no FK/change to `document_upload_stagings`)
- `source_version`: `BIGINT NULL`
- `delete_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (delete_epoch >= 0)`)
- `expected_current_generation`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (expected_current_generation >= 0)`)
- `chunk_revision_set_json`: `TEXT NOT NULL DEFAULT '{}'`
- `revision_digest`: `VARCHAR(64) NOT NULL`
- `config_version`: `VARCHAR(128) NULL`
- `graph_namespace`: `VARCHAR(128) NOT NULL`
- `vector_namespace`: `VARCHAR(128) NULL`
- `file_key`: `VARCHAR(255) NOT NULL`
- `graph_required`: `BOOLEAN NOT NULL DEFAULT TRUE`
- `vector_required`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `graph_status`: `VARCHAR(32) NOT NULL DEFAULT 'pending'` (`CHECK (graph_status IN ('pending','ready','failed'))`)
- `vector_status`: `VARCHAR(32) NOT NULL DEFAULT 'pending'` (`CHECK (vector_status IN ('pending','ready','failed','skipped','unavailable'))`)
- `readability_receipt_json`: `TEXT NULL`
- `state`: `VARCHAR(32) NOT NULL DEFAULT 'staging'` (`CHECK (state IN ('staging','ready','published','retired','failed','cleaning','purged'))` named `chk_pub_manifest_state`)
- `idempotency_key`: `VARCHAR(128) NULL`
- `legal_hold`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `history_hold`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `retention_until`: `TIMESTAMPTZ NULL`
- `retired_at`: `TIMESTAMPTZ NULL`
- `cleaning_claimed_by`: `VARCHAR(100) NULL`
- `cleaning_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (cleaning_epoch >= 0)`)
- `full_purged`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `gc_legs_json`: `TEXT NULL`
- `created_at`: `TIMESTAMPTZ NOT NULL`
- `updated_at`: `TIMESTAMPTZ NOT NULL`
- Constraints / Indexes:
  - `UNIQUE (kb_id, doc_id, generation)` named `uq_pub_manifest_kb_doc_gen`
  - Partial unique index `uq_pub_manifest_kb_doc_idem ON publication_manifests (kb_id, doc_id, idempotency_key) WHERE idempotency_key IS NOT NULL`
  - Index `ix_pub_manifest_kb_doc_state ON publication_manifests (kb_id, doc_id, state)`

### 2.3 `publication_reader_pins` (`PublicationReaderPin`)
- `pin_id`: `VARCHAR(128) PRIMARY KEY`
- `manifest_id`: `VARCHAR(128) NOT NULL REFERENCES publication_manifests(manifest_id) ON DELETE CASCADE`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `generation`: `BIGINT NOT NULL` (`CHECK (generation >= 1)`)
- `reader_id`: `VARCHAR(128) NOT NULL`
- `expires_at`: `TIMESTAMPTZ NOT NULL`
- `released_at`: `TIMESTAMPTZ NULL`
- `created_at`: `TIMESTAMPTZ NOT NULL`
- Index: `ix_pub_pin_manifest_active ON publication_reader_pins (manifest_id, released_at, expires_at)`

### 2.4 `publication_gc_ledger` (`PublicationGCLedger`)
- `id`: PK (`BIGSERIAL`/`SERIAL` PG / `INTEGER PRIMARY KEY AUTOINCREMENT` SQLite)
- `manifest_id`: `VARCHAR(128) NOT NULL REFERENCES publication_manifests(manifest_id) ON DELETE CASCADE`
- `leg`: `VARCHAR(32) NOT NULL` (`CHECK (leg IN ('file','graph','vector'))`)
- `artifact_key`: `VARCHAR(255) NOT NULL`
- `status`: `VARCHAR(32) NOT NULL DEFAULT 'pending'` (`CHECK (status IN ('pending','done','failed','skipped'))`)
- `attempts`: `INTEGER NOT NULL DEFAULT 0` (`CHECK (attempts >= 0)`)
- `last_error`: `TEXT NULL`
- `updated_at`: `TIMESTAMPTZ NOT NULL`
- Constraint: `UNIQUE (manifest_id, leg)` named `uq_pub_gc_ledger_manifest_leg`

### 2.5 Migration Rollback Smoke Registration & Test Isolation Guard (`ADV-8A-02`)
- Add `backend/tests/check_migrate_publication_and_gc_rollback_unit.py` verifying dry-run, forward, idempotent forward, dry-run rollback, rollback (clean SQLite from `Base.metadata.create_all()` + raw SQL inserts), idempotent rollback, re-migrate, plus child-before-parent drop order, and register in `run_migration_rollback_smoke.py` (`13/13`).
- Every new Python test script under `backend/tests/` constructing engines (`create_engine`/`SessionLocal`/`Base.metadata.create_all`) MUST set `GRAPHINSIGHT_BACKEND_ENV_FILE` + explicit `ADMIN_DATABASE_URL` + explicit `engine.dialect.name != "sqlite"` guard per `check_migration_cleanup_guards.py:804-885`.

---

## 3. Global Lock Order (`§P1a`), Clock & Canonical `revision_digest` (`BLOCKER-8A-03` Closed)

1. **Global Lock Order (`§P1a`)**: All multi-table transactions acquire row locks strictly in ascending order:
   1. `admin_users` (`ORDER BY id ASC`)
   2. `admin_jobs` (`ORDER BY id ASC`)
   3. `admin_job_targets` (`ORDER BY kb_id ASC, doc_id ASC`)
   4. `knowledge_base_documents` (`ORDER BY kb_id ASC, doc_id ASC`)
   5. `document_publications` (`ORDER BY kb_id ASC, doc_id ASC`)
   6. `publication_manifests` (`ORDER BY manifest_id ASC`)
   7. `publication_reader_pins` / `publication_gc_ledger` (`ORDER BY pin_id ASC` / `ORDER BY id ASC`)
   8. `document_upload_stagings` (`ORDER BY staging_id ASC`) when checking live bindings during GC claim.
2. **Authoritative DB Clock**: PG paths use `clock_timestamp()` (`< claim_expires_at`, `expires_at > clock_timestamp()`, `retention_until <= clock_timestamp()`); SQLite tests use an injectable UTC clock helper.
3. **Cross-Runtime Canonical `revision_digest` (`BLOCKER-8A-03`)**:
   - Both Python (`publication_service.py`) and Go (`adminstore/publication.go`) MUST compute live document `revision_digest` using the exact same byte algorithm:
     - Query `SELECT chunk_id, content_revision FROM chunk_revisions WHERE kb_id = :kb_id AND doc_id = :doc_id AND revision_status = 'current' ORDER BY chunk_id ASC`.
     - If `len(rows) > 0`: format canonical ASCII/UTF-8 payload `"\n".join(f"{chunk_id}:{int(content_revision)}")` (newline-separated, no trailing newline) and take lowercase hex `sha256`.
     - **Empty-row rule**:
       - `stage_publication_manifest` and `commit_publication` MUST reject (`EmptyChunkRevisionsError` / `400/409`) whenever `len(rows) == 0` unless an explicit non-empty `revision_set` was committed; `compute_revision_digest([])` yields `""` (empty string sentinel, NEVER matching a real digest).
       - In Go `GetCurrentPublication`: if live `'current'` `chunk_revisions` rows exist (`len(rows) > 0`), `Stale = (liveDigest != published.CurrentRevisionDigest)`. If `len(rows) == 0` (`liveDigest == ""`), treat as `Stale = true` (`"current"` missing or emptied).

---

## 4. Python Publication, Arbitration & GC Service (`backend/services/publication_service.py`)

### 4.1 `write_revisions_fenced` (`§P1a`, `F-P03-02`, `F-P03-03`, `ADV-8A-01`)
- Add shared helper `write_revisions_on_connection(conn, *, kb_id, tenant_id, project_id, doc_id, chunks, source_version="", ...)` inside `backend/services/chunk_revision_lifecycle.py` (no nested `engine.begin()`, keeping `write_revisions_for_build_graph` intact). Coerce integer `expected_source_version` to `str(expected_source_version)` when writing `chunk_revisions.source_version` (`VARCHAR(100)`).
- Acquire locks strictly in §P1a order BEFORE calling `write_revisions_on_connection`:
  1. When `execution_plane == 'user'` (or `operator_id` supplied): lock `admin_users` (`is_active = TRUE`, `auth_version == expected_auth_version`).
  2. Lock `admin_jobs` (`id = job_id`, `cancel_requested = FALSE`) -> `admin_job_targets` (`state = 'running'`, `claim_epoch == target_claim_epoch`, `claimed_by == worker_id`, `clock_timestamp() < claim_expires_at`).
  3. Lock `knowledge_base_documents` (`deleted_at IS NULL`, `delete_epoch == expected_delete_epoch`, `version == expected_source_version`).
- Any violation rolls back entire TX (`0` `chunk_revisions` rows inserted, `0` `current` moves).

### 4.2 `stage_publication_manifest` (`GI-WO-050.03`)
- Queries current `'current'` rows in `chunk_revisions` for `(kb_id, doc_id)`; rejects if empty (`len(rows) == 0`) or digest mismatches supplied chunk set. Computes canonical `revision_digest` (`§3.3`).
- Allocates monotonic `generation = MAX(generation) + 1` per `(kb_id, doc_id)` with isolated `graph_namespace = f"gi_pub_{kb_id}_{doc_id}_g{generation}_e{target_claim_epoch}"`, `vector_namespace = ...`, `file_key = ...`, and optional `staging_id`.
- Persists `publication_manifests` in `state = 'staging'` (never overwrites existing `'published'` generation, invisible to readers).

### 4.3 `record_readability_receipt` (`GI-WO-050.04`, `F-P01-02`, `F-P04-01`, `F-P04-02`)
- Locks `publication_manifests` (`state = 'staging'`), verifies exact tuple:
  - `(receipt.kb_id, receipt.doc_id, receipt.generation, receipt.target_claim_epoch, receipt.revision_digest) == (manifest.kb_id, manifest.doc_id, manifest.generation, manifest.target_claim_epoch, manifest.revision_digest)`.
  - Required `graph` leg MUST declare physical `graph_namespace` readable (`probe_readable == True`, `artifact_key == manifest.graph_namespace`, verified artifact present); if failed/missing -> set `graph_status = 'failed'`, `state = 'failed'`, reject transition to `'ready'`.
  - Optional `vector` leg: if `vector_required == False` and vector leg unconfigured/empty, explicitly record `vector_status = 'skipped'` (or `'unavailable'`), NEVER `'ready'`; if `vector` leg claims a physical artifact (e.g., `vector-2`) absent from verified physical artifacts -> mark failed & reject (`F-P01-02`).
  - Only when identity & required legs pass -> `state = 'ready'`, persist `readability_receipt_json`.

### 4.4 `commit_publication` (`GI-WO-050.05`, `BLOCKER-8A-02` Closed)
- Single atomic PG TX following §P1a lock order cleanly (re-authorizing BEFORE replay check per `F-P01-04/05` & `F-P02-01`):
  1. Lock `admin_users` (`is_active = TRUE`, `auth_version == expected_auth_version`; fail closed `AUTHORIZATION_REVOKED` on mismatch — applies to BOTH fresh commit and idempotent replay!).
  2. Lock `admin_jobs` (`id = job_id`) -> `admin_job_targets` (`job_id, kb_id, doc_id`).
  3. Lock `knowledge_base_documents` (`kb_id, doc_id`: `deleted_at IS NULL`, `delete_epoch == expected_delete_epoch`, `version == expected_source_version`).
  4. **Check `idempotency_key` Replay (`F-P02-01`)**: look up existing manifest for `(kb_id, doc_id, idempotency_key)`:
     - If found with `state IN ('published', 'retired')` AND `(manifest_id == target_manifest_id)` AND `(revision_digest == target_revision_digest)`: verify target already succeeded (`publication_ref == manifest_id`) and return existing `{job_id, target_id, publication_ref, generation, replayed: True}` cleanly with `0` mutations and `0` external writes!
     - If found with conflicting `manifest_id`, `revision_digest`, or `state == 'failed'`: raise `IDEMPOTENCY_CONFLICT` (`0` mutations).
  5. Verify active lease & non-cancelled eligibility on locked `admin_jobs` (`cancel_requested == FALSE`) & `admin_job_targets` (`state == 'running'`, `claim_epoch == target_claim_epoch`, `claimed_by == worker_id`, `clock_timestamp() < claim_expires_at`).
  6. Lock `document_publications` (`kb_id, doc_id`): check `current_generation == expected_current_generation`; compute live canonical `chunk_revisions` digest (`§3.3`) and require non-empty AND equal to `manifest.revision_digest` (`F-P03-01`: if moved, reject keeping prior `g0` untouched!).
  7. Lock `publication_manifests` (`ORDER BY manifest_id ASC` covering prior `'published'` manifest if any + target manifest): verify target `state == 'ready'` and valid readability receipt.
  8. Execute 4 atomic writes in same TX (`before_commit_hook()` injectable immediately before `COMMIT` for `F-P01-01`):
     - Demote prior `'published'` manifest -> `state = 'retired'`, `retired_at = db_now`, `retention_until = db_now + retention_interval`
     - Promote target manifest -> `state = 'published'`
     - Upsert `document_publications` -> `current_generation`, `current_manifest_id`, `current_source_version`, `current_delete_epoch`, `current_revision_digest`, `version += 1`
     - Update ONLY this `admin_job_targets` row -> `state = 'succeeded'`, `publication_ref = manifest_id`, `finished_at = db_now`, clear lease (NEVER marking multi-target parent `admin_jobs` `'succeeded'`!)
     - Insert audit row `action = 'publication_committed'` into `admin_logs`.
  9. Post-commit, call `aggregate_job_targets(db, job_id)` (`F-P01-03`).

### 4.5 Cancel-vs-Publish Arbitration (`GI-WO-050.06`, `F-J03-01`, `F-J03-02`)
- Identical §P1a lock order (`admin_jobs` -> `admin_job_targets`) between `CancelJob` and `commit_publication`:
  - Cancel first -> publish sees `cancel_requested=TRUE`/target `'cancelled'` -> rollback (`S={}, C={A,B}`).
  - Publish(A) first -> `A` `'succeeded'`, `g1` published -> `CancelJob` cancels ONLY non-terminal `B`, preserves `A`, aggregates parent `status='cancelled', outcome='partial_success', S={A}, C={B}`.

### 4.6 Reader Pin & Exclusive Multi-Leg GC Reconciliation (`GI-WO-050.07`, `BLOCKER-8A-01` & `BLOCKER-8A-04` Closed)
- `acquire_reader_pin(db, manifest_id, reader_id, ttl_seconds, now_fn=...)`: locks `publication_manifests FOR UPDATE`, allows pin ONLY when `state IN ('published', 'retired')` (rejects `'staging'`, `'failed'`, `'cleaning'`, `'purged'`), inserts bounded finite `publication_reader_pins`.
- `release_reader_pin(db, pin_id)`: sets `released_at = db_now`.
- `claim_manifest_for_gc(db, manifest_id, cleaner_id, now_fn=...)`: locks strictly in §P1a order (`document_publications` -> `publication_manifests FOR UPDATE` -> `publication_reader_pins` -> `admin_job_targets` -> `document_upload_stagings`) and fails closed (`claimed=False`, `0` deletes) unless ALL hold:
  1. Manifest exists & `gc_legs_json` parses cleanly with non-empty `file`, `graph`, `vector` artifact keys (`F-L04-02`, `F-L04-03`).
  2. Manifest `state == 'retired'` and `document_publications.current_manifest_id != manifest_id` (`F-P05-06`).
  3. `legal_hold == FALSE` (`F-P05-08`) and `history_hold == FALSE` (`F-P05-09`).
  4. `retention_until IS NOT NULL AND retention_until <= db_now` (`F-P05-11`).
  5. `0` active unreleased unexpired rows in `publication_reader_pins` (`released_at IS NULL AND expires_at > db_now`, `F-P05-10`).
  6. **Schema-Valid Live-Binding Guard (`BLOCKER-8A-01`)**: `0` rows in `admin_job_targets` where `(kb_id = manifest.kb_id AND doc_id = manifest.doc_id AND state IN ('pending', 'running')) OR publication_ref = manifest.manifest_id` (Wait: allow `publication_ref` ONLY if target already terminal `'succeeded'` and superseded? Better: `state IN ('pending', 'running')` OR explicit active upload `document_upload_stagings` rows matching **`state = 'staged'` on same `kb_id` + (`staging_id = manifest.staging_id` or `staged_rel_path = manifest.file_key`), OR `state = 'bound'` matching `(staging_id = manifest.staging_id OR staged_rel_path = manifest.file_key)` where `bound_doc_id = manifest.doc_id`**!). Note carefully: because `file_key` and `staging_id` are unique per generation/upload (`staged_rel_path` / `staging_id`), `g1` overwriting or retiring `g0` does NOT leave `g0`'s retired `file_key` matched by `g1`'s binding, whereas any live upload/staging referencing `g0`'s `staging_id`/`file_key` (`state IN ('staged', 'bound')`, valid per `chk_doc_upload_staging_state`!) cleanly blocks GC (`F-P05-07`) with ZERO non-existent columns!
  7. PG transaction healthy (`F-L04-04` / `F-P05-12`).
- On pass: updates manifest `state = 'cleaning'`, `cleaning_claimed_by = cleaner_id`, `cleaning_epoch += 1`, `full_purged = FALSE`; seeds `publication_gc_ledger` legs (`pending`) (`file`, `graph`, `vector`).
- `reconcile_manifest_gc(db, manifest_id, cleaner_id, cleaning_epoch, deleters, fail_after_leg=None)` (**`BLOCKER-8A-04` Idempotent Rerun Fixed**):
  - First locks `publication_manifests`: if `manifest.state == 'purged' AND manifest.full_purged == TRUE`, return idempotently (`{full_purged: True, state: 'purged', deleted_calls: 0, replayed: True}`)!
  - Otherwise requires `state == 'cleaning' AND cleaning_epoch == cleaning_epoch AND cleaning_claimed_by == cleaner_id`. Iterates ledger legs in `'pending'`/`'failed'` status, skips `'done'`/`'skipped'`, invokes scoped `deleters[leg](artifact_key)`, re-verifies fencing before updating each leg ledger row (`'done'` or `'failed'`), and sets `full_purged = TRUE, state = 'purged'` ONLY when ALL 3 legs are in `('done', 'skipped')`.

---

## 5. Go Store & Native Read API (`BLOCKER-8A-03` & `BLOCKER-8A-04` Closed)

- **`go-backend/internal/adminstore/publication.go`**:
  - `GetCurrentPublication(ctx, kbID, docID)`: returns `'published'` pointer (`document_publications` JOIN `publication_manifests` JOIN `knowledge_base_documents WHERE deleted_at IS NULL`); returns `ErrPublicationNotFound` if unpublished (including when only `'staging'`/`'failed'` exist!) or tombstoned. Computes live canonical `revision_digest` (`§3.3`) and sets `Stale = (liveDigest == "" || liveDigest != current_revision_digest)`.
  - `AcquireReaderPin`, `ReleaseReaderPin`, `ClaimManifestForGC` matching exact PG schema and §P1a lock order.
- **`go-backend/internal/httpserver/publication_native.go` & `handlers.go`**:
  - Define `adminPublicationStore` interface + `asAdminPublicationStore(store interface{}) adminPublicationStore` (keeping existing `registerAdminControlPlaneRoutesWithContext` callers untouched).
  - Register `mux.HandleFunc("/api/v1/admin/documents/", buildNativeDocumentPublicationHandler(logger, guard, asAdminKBStore(adminStore), asAdminDocumentStore(adminStore), asAdminPublicationStore(adminStore)))` right BEFORE `mux.HandleFunc("/api/v1/admin/", buildUnknownAdminHandler())` (`handlers.go:608`).
  - Route & Failure Contract (`BLOCKER-8A-04`):
    - Strictly accept `GET /api/v1/admin/documents/{doc_id}/publication` (`isValidSingleDocID(docID)`):
      - Any other path under `/api/v1/admin/documents/...` -> `404 NOT_FOUND` (with `withRouteOwner("go-native", ...)`).
      - Non-`GET` method on matching path -> `405 Method Not Allowed`.
      - Wait: follow `guard.allowRequest(w, r, "kb:read")` (`401 TOKEN_REVOKED` / `403` on revoked/unauthorized caller) FIRST, then `if kbStore == nil || docStore == nil || pubStore == nil` -> `503 ADMIN_STORE_UNAVAILABLE`.
      - Use `resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:read")` (matching `buildNativeDocumentReadHandler`: enforces scoped `kb:read`, rejects `archived`/`deleting` KBs with `409 KB_ARCHIVED`/`KB_INVALID_STATE`, cross-scope `403`, missing KB `404 KB_NOT_FOUND`).
      - Check document existence (`!isDocumentRowTombstoned` and `row.KBID == kb.ID`) -> `404 KB_NOT_FOUND` on missing/tombstoned/wrong-KB doc; `ErrPublicationNotFound` (e.g. only `'staging'` exists) -> `404 PUBLICATION_NOT_FOUND` (zero `'staging'` leakage!).
      - Success -> `200` JSON with `current_generation`, `current_manifest_id`, `graph_status`, `vector_status`, `stale`, `revision_digest`.

---

## 6. Explicit `NOT_PROVED` Perimeter

Stage 8 deliverables, QA reports, Non-Author Review, and Checklist MUST explicitly state in `NOT_PROVED`:
1. Live external Neo4j / Milvus server mutation and query execution (Stage 8 tests PG publication state machine, leg readability/GC adapters with injectable leg stores/probes, and live Go HTTP gateway `GET /publication`).
2. `GI-WO-055.01..03` (end-to-end Cypher/vector retrieval query gates & `F-P06` shared-entity source-attribution projection — scheduled Stage 9).
3. `GI-WO-060.01..06` (DocQA persistent `generations` + `stream_events` + SSE revocation cutoff) and `GI-WO-070.02` (business audit fail-closed).
4. Formal `C-PUB` / `C-JOB` / `C-CAP` owner SLA load benchmarks, offline-skipped `TestP6*`, pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production closure.

---

## 7. Observable Verification Matrix (`OV8-01` .. `OV8-07`)

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV8-01` | Migration, ORM Rollback & PG Constraints | `migrate_publication_and_gc.py` full migrate/rollback/re-migrate on SQLite (`Base.metadata.create_all()` + raw SQL) & PG16; `check_migrate_publication_and_gc_rollback_unit.py` in `run_migration_rollback_smoke.py` (`13/13`); PG `23514`/`23505` negative tests; `m5a_schema_check.py chunk_revisions` unchanged & passing. |
| `OV8-02` | `F-P01-01/02/04/05` & `F-P02-01` | Pre-commit fault rollback (`0/4` writes); `7` bad receipt cases rejected + positive control committed; barrier-synchronized `commit_publication` vs `auth_version` revocation in BOTH commit orders + live Go `GET /publication` `401` after revocation; duplicate `idempotency_key` replay re-authorizes user first, returns identical `{job_id, target_id, publication_ref, generation}` with `0` extra writes on matching digest and rejects conflicting digest. |
| `OV8-03` | `F-P01-03`, `F-P03-01/02/03`, `F-P04-01/02` | Multi-target `{A,B}` commits `A` leaving parent `running`, `B` fails -> `partial_success`, retry only `B` (`A` `0` external writes); `write_revisions_fenced` coerces `source_version` string and rejects stale `source_version` / deleted doc (`0` chunk_revisions inserted); advanced `chunk_revisions` rejects stale `g1` publish while `g0` reads `stale=true`; required `graph` failure blocks publish while unconfigured optional `vector` publishes `vector_status='skipped'`. |
| `OV8-04` | `F-J03-01`, `F-J03-02` Cancel vs Publish | Barrier-synchronized `CancelJob` vs `commit_publication(A)` on `{A,B}` in BOTH lock orders (`0` deadlocks): cancel-first -> `S={}, C={A,B}`, publish rejected; publish-first -> `S={A}, C={B}, outcome='partial_success'`, repeat cancel identical. |
| `OV8-05` | `F-P05-04..12` Pin vs GC & Single-Blocker Isolation | Dual barrier order (`pin` first -> GC blocked `0` deletes; `GC` first -> new `pin` rejected); all `7` single-blocker tests (`current`, `live_binding` via schema-valid `document_upload_stagings` `'staged'`/`'bound'` + `admin_job_targets`, `legal_hold`, `history_hold`, `active_pin`, `retention_unexpired`, `PG_unavailable`) force `0` deletes while superseded `g0` cleans cleanly once bindings/pins clear. |
| `OV8-06` | `F-L04-01..04` Partial Multi-Leg GC & Live Read API | Graph delete ok + ledger commit fail, file delete fail, vector delete ok -> `full_purged=false`; rerun converges all 3 `done` & `full_purged=true`; 3rd rerun on `'purged'` returns idempotently with `0` extra deletes; sibling `g2` untouched; missing/incomplete manifest `0` deletes; live `-race` Go `GET /api/v1/admin/documents/{doc_id}/publication` hides `'staging'`, exposes `'published'` + canonical cross-runtime `stale`, enforces `401`/`403`/`404`/`405`/`409`/`503`. |
| `OV8-07` | Full Regression & Hygiene | Go `-race` offline (`0` fail), `run_unified_boundary_guards.py` `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`), Stage 8 AST selfcheck (`db_findings=0 real_findings=0`), frontend offline + triple `tsc --noEmit --incremental false`, ALL `6/6` Real-PG Go `-race` L2 suites (`SKIP=0 FAIL=0`), `9/9` frozen files unchanged, `0` containers/procs/`/tmp/gi050*`. |
