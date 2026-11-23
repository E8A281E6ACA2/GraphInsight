# Stage 8 Vertical Contract — `GI-WO-050.03`..`GI-WO-050.07`: Versioned Publication Staging, Readability Receipt, Unique Publication Commit, Cancel-vs-Publish Arbitration & Pin-Protected Multi-Leg GC Reconciliation

- **Contract ID**: `GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_20261122`
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-050.03` (versioned staging), `GI-WO-050.04` (readability receipt), `GI-WO-050.05` (fenced unique publication commit & `P1a` guarded revision write), `GI-WO-050.06` (cancel-vs-publish deterministic arbitration `F-J03`), `GI-WO-050.07` (pin-protected exclusive GC & multi-leg reconciliation `F-P05-04..12`, `F-L04-01..04`).
- **Base Isolated Worktree Reference (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` status entries; Stage 7 accepted via `GI050_01_02_JOB_FENCING_INDEPENDENT_REVIEW.md` `b1d57f5e...`).
- **Target Isolated Worktree (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT7`'s `107` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at Freeze)

All byte counts and SHA-256 digests measured directly on `yuanhuan@10.200.37.122:/home/yuanhuan/projects/GraphInsight`:

| File | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` |
| `docs/system-redesign/LIFECYCLE_AUDIT_CONTRACT.md` | `7622` | `cda282f0e7d584bbbbf4e6a6c6146fac2ed2111a68149c8f70bebc89a612ff2a` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `$WT7/backend/admin/models.py` | `18033` | `f2c85e8e67fb2993192c18b7502bea8b7569353a736934752a369920508e8ced` |
| `$WT7/backend/admin/services/job_service.py` | `120865` | `a5b0071e4c5cedf206534511b435da553b0d620649d8b7f0fa68485d84e471e2` |
| `$WT7/backend/services/chunk_revision_lifecycle.py` | `11199` | `d2aa92908712e386a513c90ffd30d32ba14178797c86034bc19429d748b0306e` |
| `$WT7/backend/tests/run_migration_rollback_smoke.py` | `2930` | `c88754f61972c5d819b8467723cab4e8745c0677864b75c873fa3c757e51fd25` |
| `$WT7/go-backend/internal/adminstore/jobs.go` | `48167` | `1ebb7f8431403bce53d6e3a1c61d313593aaeab55fb80ace7adb73fc46eb4153` |
| `$WT7/go-backend/internal/adminstore/document_registry.go` | `16069` | `8a5c69f99d4e6d3c89bfd1becd008bf8e3783e0b714ee0b07a8d534a7574bc70` |
| `$WT7/go-backend/internal/httpserver/handlers.go` | `79687` | `9461c546ece92f76a75af8efb1eea51de801b5dec5fbdfb2e12366d79d103c82` |
| `$WT7/go-backend/internal/httpserver/documents_native.go` | `73415` | `aa5c92a56bab9bf952f3404800312e9cfcb15e9c3352ab00fd620e2fa02addd8` |
| `$WT7/go-backend/internal/httpserver/admin_jobs_native.go` | `44860` | `d1800b363ce385883ac606b2528330df26e866102ab95aeb5cce07b757d74a87` |

Frozen invariants carried forward unchanged:
- `9/9` Stage 2–4 frozen files MUST remain byte-for-byte identical between `$WT7` and `$WT8`.
- Existing tables `admin_jobs`, `knowledge_base_documents`, and `chunk_revisions` MUST NOT have columns or indexes added in Stage 8 (preserving `m5a_schema_check.py`, `jobs_test.go`, `internal_delegation_l2_pg_test.go`, and all 12 prior migration rollback tests intact).
- `$WT3..$WT7` and main repo code directories MUST remain untouched.

---

## 2. Additive Schema & Reversible Migration (`backend/admin/migrate_publication_and_gc.py`)

Add 4 new ORM models (`backend/admin/models.py`, ZERO ORM `CheckConstraint` declarations on `Base.metadata` so SQLite `create_all()` rollback stays clean; explicit `server_default=text(...)` on every `NOT NULL` defaulted column) and matching PG16 + SQLite migration script `backend/admin/migrate_publication_and_gc.py` (`--action migrate|rollback [--dry-run] [--database-url ...]`):

### 2.1 `document_publications` (`DocumentPublication`)
- `id`: PK (`SERIAL` PG / `INTEGER PRIMARY KEY AUTOINCREMENT` SQLite)
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `current_generation`: `BIGINT NOT NULL CHECK (current_generation >= 1)`
- `current_manifest_id`: `VARCHAR(128) NOT NULL`
- `current_source_version`: `BIGINT NULL`
- `current_delete_epoch`: `BIGINT NOT NULL DEFAULT 0 CHECK (current_delete_epoch >= 0)`
- `current_revision_digest`: `VARCHAR(64) NOT NULL`
- `version`: `INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1)`
- `updated_at`: `TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- Constraint: `UNIQUE (kb_id, doc_id)` named `uq_doc_pub_kb_doc`

### 2.2 `publication_manifests` (`PublicationManifest`)
- `manifest_id`: `VARCHAR(128) PRIMARY KEY`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `generation`: `BIGINT NOT NULL CHECK (generation >= 1)`
- `job_id`: `INTEGER NULL REFERENCES admin_jobs(id) ON DELETE SET NULL`
- `target_claim_epoch`: `BIGINT NOT NULL DEFAULT 0 CHECK (target_claim_epoch >= 0)`
- `worker_id`: `VARCHAR(100) NULL`
- `source_version`: `BIGINT NULL`
- `delete_epoch`: `BIGINT NOT NULL DEFAULT 0 CHECK (delete_epoch >= 0)`
- `expected_current_generation`: `BIGINT NOT NULL DEFAULT 0 CHECK (expected_current_generation >= 0)`
- `chunk_revision_set_json`: `TEXT NOT NULL DEFAULT '{}'`
- `revision_digest`: `VARCHAR(64) NOT NULL`
- `config_version`: `VARCHAR(128) NULL`
- `graph_namespace`: `VARCHAR(128) NOT NULL`
- `vector_namespace`: `VARCHAR(128) NULL`
- `file_key`: `VARCHAR(255) NOT NULL`
- `graph_required`: `BOOLEAN NOT NULL DEFAULT TRUE`
- `vector_required`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `graph_status`: `VARCHAR(32) NOT NULL DEFAULT 'pending'` (`pending|ready|failed`)
- `vector_status`: `VARCHAR(32) NOT NULL DEFAULT 'pending'` (`pending|ready|failed|skipped|unavailable`)
- `readability_receipt_json`: `TEXT NULL`
- `state`: `VARCHAR(32) NOT NULL DEFAULT 'staging'` (`CHECK (state IN ('staging','ready','published','retired','failed','cleaning','purged'))` named `chk_pub_manifest_state`)
- `idempotency_key`: `VARCHAR(128) NULL`
- `legal_hold`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `history_hold`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `retention_until`: `TIMESTAMPTZ NULL`
- `retired_at`: `TIMESTAMPTZ NULL`
- `cleaning_claimed_by`: `VARCHAR(100) NULL`
- `cleaning_epoch`: `BIGINT NOT NULL DEFAULT 0 CHECK (cleaning_epoch >= 0)`
- `full_purged`: `BOOLEAN NOT NULL DEFAULT FALSE`
- `gc_legs_json`: `TEXT NULL`
- `created_at`: `TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- `updated_at`: `TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- Constraints / Indexes:
  - `UNIQUE (kb_id, doc_id, generation)` named `uq_pub_manifest_kb_doc_gen`
  - Partial unique index `uq_pub_manifest_kb_doc_idem ON publication_manifests (kb_id, doc_id, idempotency_key) WHERE idempotency_key IS NOT NULL`
  - Index `ix_pub_manifest_kb_doc_state ON publication_manifests (kb_id, doc_id, state)`

### 2.3 `publication_reader_pins` (`PublicationReaderPin`)
- `pin_id`: `VARCHAR(128) PRIMARY KEY`
- `manifest_id`: `VARCHAR(128) NOT NULL REFERENCES publication_manifests(manifest_id) ON DELETE CASCADE`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `doc_id`: `VARCHAR(64) NOT NULL`
- `generation`: `BIGINT NOT NULL CHECK (generation >= 1)`
- `reader_id`: `VARCHAR(128) NOT NULL`
- `expires_at`: `TIMESTAMPTZ NOT NULL`
- `released_at`: `TIMESTAMPTZ NULL`
- `created_at`: `TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- Index: `ix_pub_pin_manifest_active ON publication_reader_pins (manifest_id, released_at, expires_at)`

### 2.4 `publication_gc_ledger` (`PublicationGCLedger`)
- `id`: PK (`SERIAL` PG / `INTEGER PRIMARY KEY AUTOINCREMENT` SQLite)
- `manifest_id`: `VARCHAR(128) NOT NULL REFERENCES publication_manifests(manifest_id) ON DELETE CASCADE`
- `leg`: `VARCHAR(32) NOT NULL CHECK (leg IN ('file','graph','vector'))`
- `artifact_key`: `VARCHAR(255) NOT NULL`
- `status`: `VARCHAR(32) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','done','failed','skipped'))`
- `attempts`: `INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0)`
- `last_error`: `TEXT NULL`
- `updated_at`: `TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- Constraint: `UNIQUE (manifest_id, leg)` named `uq_pub_gc_ledger_manifest_leg`

### 2.5 Migration Rollback Smoke Registration
- Add `backend/tests/check_migrate_publication_and_gc_rollback_unit.py` verifying dry-run, forward, idempotent forward, dry-run rollback, rollback, idempotent rollback, re-migrate on both SQLite (`Base.metadata.create_all()` + raw SQL) and PG16, plus dependency ordering (`publication_gc_ledger`/`publication_reader_pins` dropped before `publication_manifests`/`document_publications`). Register in `run_migration_rollback_smoke.py` (`13` total cases).

---

## 3. Global Lock Order (`§P1a`) & Fail-Closed Boundaries

All multi-table transactions across Go and Python MUST acquire row locks strictly in ascending order:
1. `admin_users` (`ORDER BY id ASC`)
2. `admin_jobs` (`ORDER BY id ASC`)
3. `admin_job_targets` (`ORDER BY kb_id ASC, doc_id ASC`)
4. `knowledge_base_documents` (`ORDER BY kb_id ASC, doc_id ASC`)
5. `document_publications` (`ORDER BY kb_id ASC, doc_id ASC`)
6. `publication_manifests` (`ORDER BY manifest_id ASC`)
7. `publication_reader_pins` / `publication_gc_ledger` (`ORDER BY pin_id ASC` / `ORDER BY id ASC`)
8. `document_upload_stagings` (`ORDER BY staging_id ASC`) when checking live bindings during GC claim.

Authoritative PG `clock_timestamp()` is used for all lease validity (`clock_timestamp() < claim_expires_at`), pin expiry (`expires_at > clock_timestamp()`), and GC retention eligibility (`retention_until <= clock_timestamp()`) predicates on PostgreSQL (with an injectable UTC clock helper for SQLite unit tests).

---

## 4. Python Publication, Arbitration & GC Service (`backend/services/publication_service.py`)

### 4.1 `write_revisions_fenced` (`§P1a`, `F-P03-02`, `F-P03-03`)
- Reuses `chunk_revision_lifecycle` canonical chunk normalization & `chunk_revisions` CAS logic on the SAME DB connection/TX (exposing `write_revisions_on_connection` helper inside `chunk_revision_lifecycle.py` without changing existing `write_revisions_for_build_graph` behavior!).
- Strictly acquires locks BEFORE inserting/advancing any `chunk_revisions` row:
  1. When `execution_plane == 'user'` (or operator UID supplied): locks `admin_users` row (`is_active = TRUE`, `auth_version == expected_auth_version`).
  2. Locks `admin_jobs` (`id = job_id`, `cancel_requested = FALSE`) -> `admin_job_targets` (`job_id, kb_id, doc_id`: `state = 'running'`, `claim_epoch == target_claim_epoch`, `claimed_by == worker_id`, `clock_timestamp() < claim_expires_at`).
  3. Locks `knowledge_base_documents` (`kb_id, doc_id`: `deleted_at IS NULL`, `delete_epoch == expected_delete_epoch`, `version == expected_source_version`).
- On any mismatch: rolls back entire TX (`0` `chunk_revisions` inserted, `0` current revisions moved).

### 4.2 `stage_publication_manifest` (`GI-WO-050.03`)
- Computes canonical `revision_digest` (`sha256` of sorted `chunk_id:content_revision` map).
- Allocates monotonic `generation = MAX(generation) + 1` per `(kb_id, doc_id)` with isolated `graph_namespace = f"gi_pub_{kb_id}_{doc_id}_g{generation}_e{target_claim_epoch}"`, `vector_namespace = ...`, `file_key = ...`.
- Records manifest in `state = 'staging'` (never overwrites existing `'published'` generation, invisible to all readers).

### 4.3 `record_readability_receipt` (`GI-WO-050.04`, `F-P01-02`, `F-P04-01`, `F-P04-02`)
- Locks `publication_manifests` (`state = 'staging'`), validates exact receipt tuple:
  - `(receipt.kb_id, receipt.doc_id, receipt.generation, receipt.target_claim_epoch, receipt.revision_digest) == (manifest.kb_id, manifest.doc_id, manifest.generation, manifest.target_claim_epoch, manifest.revision_digest)`.
  - Required `graph` leg MUST declare physical `graph_namespace` readable (`probe_readable == True` and `artifact_key == manifest.graph_namespace` and `verified_count > 0` / declared artifacts present); if missing or failed -> mark `graph_status = 'failed'`, `state = 'failed'`, and reject transition to `'ready'`.
  - Optional `vector` leg: if `vector_required == False` and vector leg unconfigured/empty, explicitly record `vector_status = 'skipped'` (or `'unavailable'`), NEVER `'ready'`; if `vector` leg declares a specific artifact (e.g., `vector-2`) that is absent from `verified_artifacts` -> mark failed & reject (`F-P01-02`).
  - Only when required legs pass AND receipt identity matches all fields -> transition `state = 'ready'`, persist `readability_receipt_json`.

### 4.4 `commit_publication` (`GI-WO-050.05`, `F-P01-01..05`, `F-P02-01`, `F-P03-01`, `F-J03`)
- Single atomic PG TX following §P1a lock order:
  1. **Replay Fast-Path (`F-P02-01`)**: check existing `publication_manifests` matching `(kb_id, doc_id, idempotency_key)` where `state IN ('published', 'retired')` — wait: check BEFORE locking or after locking `admin_jobs -> admin_job_targets` if replay target already has `publication_ref`: if manifest with matching `(kb_id, doc_id, idempotency_key)` already reached `'published'` and matches `manifest_id`/`revision_digest`, return existing `{job_id, target_id, publication_ref, generation, replayed: True}` with `0` mutations and `0` extra external writes.
  2. Lock `admin_users` (`is_active=TRUE`, `auth_version == expected_auth_version`, fail `AUTHORIZATION_REVOKED` on mismatch `F-P01-04/05`).
  3. Lock `admin_jobs` (`cancel_requested = FALSE`) -> `admin_job_targets` (`state = 'running'`, `claim_epoch == target_claim_epoch`, `claimed_by == worker_id`, `clock_timestamp() < claim_expires_at`).
  4. Lock `knowledge_base_documents` (`deleted_at IS NULL`, `delete_epoch == expected_delete_epoch`, `version == expected_source_version`).
  5. Lock `document_publications` (`kb_id, doc_id`): check `current_generation == expected_current_generation`; also verify current `chunk_revisions` digest for `(kb_id, doc_id)` matches `manifest.revision_digest` (`F-P03-01`: if `chunk_revisions` moved ahead, reject commit leaving prior `g0` untouched!).
  6. Lock `publication_manifests` (`ORDER BY manifest_id ASC` covering prior published manifest + target `'ready'` manifest): verify target manifest `state == 'ready'` and `readability_receipt_json` passes all identity/required-leg checks.
  7. Execute all 4 authoritative writes in SAME TX:
     - Demote prior `'published'` manifest -> `state = 'retired'`, `retired_at = db_now`, `retention_until = db_now + retention_interval`
     - Promote target manifest -> `state = 'published'`
     - Upsert `document_publications` -> `current_generation = generation`, `current_manifest_id = manifest_id`, `current_source_version = source_version`, `current_delete_epoch = delete_epoch`, `current_revision_digest = revision_digest`, `version = version + 1`
     - Update ONLY this `admin_job_targets` row -> `state = 'succeeded'`, `publication_ref = manifest_id`, `finished_at = db_now`, `claimed_by = NULL`, `claim_expires_at = NULL` (NEVER marking multi-target parent `admin_jobs` `'succeeded'` directly!)
     - Insert audit row `action = 'publication_committed'` into `admin_logs`.
  8. Support an injectable test hook `before_commit_hook()` right before PG `COMMIT` so `F-P01-01` proves full 4-way rollback (`0` changes to pointer, manifest, target, audit).
  9. After TX commit, call `aggregate_job_targets(db, job_id)` so parent `admin_jobs` state updates cleanly without skipping still-running targets (`F-P01-03`).

### 4.5 Cancel-vs-Publish Arbitration (`GI-WO-050.06`, `F-J03-01`, `F-J03-02`)
- Because `CancelJob` (Stage 7) and `commit_publication` (Stage 8) both lock `admin_jobs` (`id = job_id`) first and `admin_job_targets` (`ORDER BY kb_id, doc_id`) second:
  - Cancel commits first -> `cancel_requested=TRUE`, targets `'cancelled'`; waiting `commit_publication` wakes, sees `cancel_requested=TRUE` / `target.state='cancelled'`, rolls back with `PUBLICATION_CANCELLED` (`S={}, C={A,B}`).
  - Publish(A) commits first -> `A` becomes `state='succeeded'`, `g1` published; waiting `CancelJob` wakes, cancels ONLY remaining non-terminal `B`, preserves `A`, aggregates parent to `status='cancelled', outcome='partial_success', S={A}, C={B}`.

### 4.6 Reader Pin & Exclusive Multi-Leg GC Reconciliation (`GI-WO-050.07`, `F-P05-04..12`, `F-L04-01..04`)
- `acquire_reader_pin(db, manifest_id, reader_id, ttl_seconds, now_fn=...)`:
  - Locks `publication_manifests` (`FOR UPDATE`). Rejects if manifest missing or `state NOT IN ('published', 'retired')` (explicitly rejecting `'staging'`, `'failed'`, `'cleaning'`, `'purged'`). Inserts `publication_reader_pins` row (`expires_at = db_now + ttl`).
- `release_reader_pin(db, pin_id)`: sets `released_at = db_now`.
- `claim_manifest_for_gc(db, manifest_id, cleaner_id, now_fn=...)`:
  - Acquires locks strictly in §P1a order (`document_publications` -> `publication_manifests FOR UPDATE` -> `publication_reader_pins` -> `document_upload_stagings`) and fails closed (`claimed=False, reason=...`, `0` deletes) unless ALL checks hold:
    1. Manifest exists & `gc_legs_json` parses cleanly with non-empty `file`, `graph`, `vector` leg descriptors (`F-L04-02`, `F-L04-03`).
    2. Manifest `state == 'retired'` (`not 'cleaning'`, not current `document_publications.current_manifest_id` `F-P05-06`).
    3. `legal_hold == FALSE` (`F-P05-08`) and `history_hold == FALSE` (`F-P05-09`).
    4. `retention_until IS NOT NULL AND retention_until <= db_now` (`F-P05-11`).
    5. `COUNT(*) FROM publication_reader_pins WHERE manifest_id=:id AND released_at IS NULL AND expires_at > db_now == 0` (`F-P05-10`).
    6. `0` live non-collectible `document_upload_stagings` rows referencing same active document generation/upload binding (`F-P05-07` — explicit check on `state IN ('staged','binding')` or `bound_doc_id == doc_id AND bound_generation == generation` / explicit `live_binding_ref`).
    7. PG transaction healthy (`F-L04-04` / `F-P05-12`).
  - On pass: updates manifest `state = 'cleaning'`, `cleaning_claimed_by = cleaner_id`, `cleaning_epoch = cleaning_epoch + 1`, `full_purged = FALSE`; inserts `publication_gc_ledger` rows (`pending`) for `file`, `graph`, `vector` (idempotent if already present); returns `{claimed: True, cleaning_epoch, legs}`. Note: once `state = 'cleaning'`, concurrent `acquire_reader_pin` fails closed (`F-P05-05`), and if `acquire_reader_pin` committed first, `claim_manifest_for_gc` sees active pin and rejects (`F-P05-04`).
- `reconcile_manifest_gc(db, manifest_id, cleaner_id, cleaning_epoch, deleters, fail_after_leg=None)`:
  - Iterates ledger legs in `'pending'` or `'failed'` status (`leg IN ('file','graph','vector')`), skips `'done'`/`'skipped'` legs idempotently (`F-L04-01`), calls strictly scoped `deleters[leg](leg_artifact_key)` (never global `kb_id` wipe!), then inside fenced TX verifying `manifest.state == 'cleaning' AND manifest.cleaning_epoch == cleaning_epoch AND manifest.cleaning_claimed_by == cleaner_id` updates ledger leg `status = 'done'` (or records `'failed'` + `last_error` keeping `full_purged = FALSE`).
  - Only when ALL 3 legs (`file`, `graph`, `vector`) are in `('done', 'skipped')` does the ledger update set `manifest.full_purged = TRUE`, `manifest.state = 'purged'`.

---

## 5. Go Store & Native Read API (`go-backend/internal/adminstore/publication.go`, `httpserver/publication_native.go`, `handlers.go`)

- **Store (`publication.go`)**:
  - `GetCurrentPublication(ctx, kbID, docID)`: returns ONLY `'published'` pointer (`document_publications` JOIN `publication_manifests` JOIN `knowledge_base_documents WHERE deleted_at IS NULL`), NEVER returning `'staging'`/`'failed'` manifests; dynamically computes `Stale: current_revision_digest != live chunk_revisions digest` (`F-P03-01` stale disclosure) and exposes `GraphStatus`, `VectorStatus` (`skipped`/`unavailable` disclosure `F-P04-01`), `Generation`, `ManifestID`.
  - `AcquireReaderPin`, `ReleaseReaderPin`, `ClaimManifestForGC`: Go equivalents matching exact §P1a lock order and PG `clock_timestamp()` predicates for cross-runtime `TestPublicationAndGCL2RealPG`.
- **HTTP Handler (`publication_native.go` + `handlers.go`)**:
  - Register `mux.HandleFunc("/api/v1/admin/documents/", ...)` right BEFORE `buildUnknownAdminHandler()` (`handlers.go:608`) without touching Stage 6 `/api/documents/` routes!
  - `GET /api/v1/admin/documents/{doc_id}/publication` guarded by `guard.allowRequest(w, r, "kb:read")` (`auth_version` checked!) + `resolveAuthorizedKBForRequest(...)`:
    - `401 TOKEN_REVOKED` when user revoked (`F-P01-04/05`)
    - `403` / `404 KB_NOT_FOUND` on cross-KB, missing doc, tombstoned doc, or unpublished doc (when only `'staging'` exists, returns `404` / never leaks `staging` content!)
    - `200` JSON with `current_generation`, `current_manifest_id`, `graph_status`, `vector_status`, `stale`, `revision_digest`.

---

## 6. Explicit `NOT_PROVED` Perimeter

Stage 8 deliverables, QA reports, Non-Author Review, and Checklist MUST explicitly state in `NOT_PROVED`:
1. Live external Neo4j / Milvus server mutation and query execution (Stage 8 tests PG publication state machine, leg readability/GC adapters with injectable fake leg stores/probes, and live Go HTTP gateway `GET /publication`).
2. `GI-WO-055.01..03` (end-to-end Cypher/vector retrieval query gates & `F-P06` shared-entity source-attribution projection — scheduled Stage 9).
3. `GI-WO-060.01..06` (DocQA persistent `generations` + `stream_events` + SSE revocation cutoff) and `GI-WO-070.02` (business audit fail-closed).
4. Formal `C-PUB` / `C-JOB` / `C-CAP` owner SLA load benchmarks, offline-skipped `TestP6*`, pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production closure.

---

## 7. Observable Verification Matrix (`OV8-01` .. `OV8-07`)

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV8-01` | Migration, ORM Rollback & PG Constraints | `migrate_publication_and_gc.py` full migrate/rollback/re-migrate on SQLite & PG16; `check_migrate_publication_and_gc_rollback_unit.py` in `run_migration_rollback_smoke.py` (`13/13`); PG `23514`/`23505` negative tests; `m5a_schema_check.py chunk_revisions` unchanged & passing. |
| `OV8-02` | `F-P01-01/02/04/05` & `F-P02-01` | Pre-commit fault rollback (`0/4` writes); `7` bad receipt cases rejected + positive control committed; barrier-synchronized `commit_publication` vs `auth_version` revocation in BOTH commit orders + live Go `GET /publication` `401` after revocation; duplicate `idempotency_key` returns identical `{job_id, target_id, publication_ref, generation}` with `0` extra writes. |
| `OV8-03` | `F-P01-03`, `F-P03-01/02/03`, `F-P04-01/02` | Multi-target `{A,B}` commits `A` leaving parent `running`, `B` fails -> `partial_success`, retry only `B` (`A` `0` external writes); `write_revisions_fenced` rejects stale `source_version` / deleted doc (`0` chunk_revisions inserted); advanced `chunk_revisions` rejects stale `g1` publish while `g0` reads `stale=true`; required `graph` failure blocks publish while unconfigured optional `vector` publishes `vector_status='skipped'`. |
| `OV8-04` | `F-J03-01`, `F-J03-02` Cancel vs Publish | Barrier-synchronized `CancelJob` vs `commit_publication(A)` on `{A,B}` in BOTH lock orders (`0` deadlocks): cancel-first -> `S={}, C={A,B}`, publish rejected; publish-first -> `S={A}, C={B}, outcome='partial_success'`, repeat cancel identical. |
| `OV8-05` | `F-P05-04..12` Pin vs GC & Single-Blocker Isolation | Dual barrier order (`pin` first -> GC blocked `0` deletes; `GC` first -> new `pin` rejected); all `7` single-blocker tests (`current`, `live_binding`, `legal_hold`, `history_hold`, `active_pin`, `retention_unexpired`, `PG_unavailable`) force `0` deletes. |
| `OV8-06` | `F-L04-01..04` Partial Multi-Leg GC & Live Read API | Graph delete ok + ledger commit fail, file delete fail, vector delete ok -> `full_purged=false`; rerun converges all 3 `done` & `full_purged=true`; 3rd rerun `0` extra deletes; sibling `g2` untouched; missing/incomplete manifest `0` deletes; live `-race` Go `GET /api/v1/admin/documents/{doc_id}/publication` hides `'staging'`, exposes `'published'` + `stale`, enforces RBAC/`auth_version`/tombstone. |
| `OV8-07` | Full Regression & Hygiene | Go `-race` offline (`0` fail), `run_unified_boundary_guards.py` `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`), Stage 8 AST selfcheck (`db_findings=0 real_findings=0`), frontend offline + triple `tsc --noEmit --incremental false`, ALL `6/6` Real-PG Go `-race` L2 suites (`SKIP=0 FAIL=0`), `9/9` frozen files unchanged, `0` containers/procs/`/tmp/gi050*`. |
