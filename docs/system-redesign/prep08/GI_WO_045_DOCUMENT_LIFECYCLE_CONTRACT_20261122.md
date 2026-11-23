# GI-WO-045 (`N-045.01` / `N-045.02` / `N-045.03`) Vertical Contract: Document Staging, Idempotent Binding, Tombstone-First Deletion & Authorized Metadata/Bytes Read Gate (Rev 2)

**Status**: `AUTHORED_FOR_STAGE6_INDEPENDENT_CONTRACT_REVIEW_V2` (Revises V1 to close `BLOCKER-6A-01`, `BLOCKER-6A-02`, and `ADV-6A-01`..`ADV-6A-04` per `GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_REVIEW_20261122.md`)  
**Work Orders**: `GI-WO-045.01` (`N-045.01` 写入中→可发现暂存), `GI-WO-045.02` (`N-045.02` 暂存→幂等绑定), `GI-WO-045.03` (`N-045.03` 引用→授权字节与状态)  
**Target Branch / Worktree Baseline**: Frozen `$WT5` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-03-delegation`, detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, Stage 5 `GI-WO-040.03` accepted)  
**Future Implementation Worktree Policy**: Stage 6 Step 6B MUST create a brand-new isolated detached worktree (`$WT6`) from `$WT5`; `$WT3`, `$WT4`, `$WT5`, and main repo source dirs remain 100% unmodified during Step 6A.

---

## 1. Lineage, Security/Lifecycle Gaps Closed & Explicit Scope Perimeter

### 1.1 Concrete Lifecycle & Security Gaps Closed by `GI-WO-045`

Inspection of frozen `$WT5` against `LIFECYCLE_AUDIT_CONTRACT.md` (§L1–§L3), `API_DATA_CONTRACT.md`, `NEW_TASKS.json` (`N-045.01`..`N-045.03`), and `FAILURE_FIXTURES.json` (`F-L01`..`F-L03`, `F-A03`, `F-A04`) establishes five concrete gaps in the current document pipeline:

1. **No discoverable staging on DB failure (`F-L01`)**: `saveUploadedDocument` (`go-backend/internal/httpserver/documents_native.go:392-516`) writes directly into `<kb_doc_root>/<filename>` and calls `os.Remove(target)` if `docStore.InsertDocument` fails. There is no durable `.staging/<staging_id>/` directory, no non-secret `manifest.json`, no PG `document_upload_stagings` state machine (`staged`/`bound`/`abandoned`/`collectible`/`collected`), and no fail-closed orphan reconciliation when PostgreSQL recovers after a partial failure.
2. **No persistent idempotent binding, exclusive target creation, or cleaner mutual exclusion (`F-L02`)**: `POST /api/documents/upload` has no `Idempotency-Key` support (`request_fingerprint` comparison, replay re-authorization, or conflict rejection) and no persistent `state` / `state_epoch` mutual exclusion between binding and orphan garbage collection. Current target file naming uses unsynchronized `os.Stat` without exclusive creation (`O_CREATE|O_EXCL` / `os.Link`), and `saveUploadedDocument` (`documents_native.go:480`) passes `operatorID := optionalIntHeader(r, "x-auth-user-id")` rather than preferring `resolveDelegationPrincipal(r, "kb:write")` when present.
3. **Hard-row deletion before trash/cleanup instead of tombstone-first gating (`F-L03`)**: `buildNativeDocumentDeleteHandler` (`documents_native.go:532-745`) moves the document file to `.trash` and purges Neo4j graph data **before** removing the row via `docStore.DeleteDocumentRow` (even when `soft_delete=true`), while `buildNativeDocumentRestoreHandler` (`documents_native.go:922-1097`) calls `DeleteDocumentRow` + `InsertDocument` (`version: 1`) rather than monotonically preserving `delete_epoch` in-place. `knowledge_base_documents` lacks `delete_epoch` and `deleted_at`, `MarkDocumentStatus` (`document_registry.go:311-369`) lacks a tombstone guard, and `backend/services/document_registry.py` (`get_document`, `get_documents`, `list_kb_documents`) does not filter out tombstoned documents.
4. **No authorized single-document metadata or byte-stream read gate (`F-L03`, `F-A03`, `F-A04`)**: `handlers.go:454-463` only handles `POST /api/documents/{doc_id}/restore` and `DELETE /api/documents/{doc_id}`; `GET /api/documents/{doc_id}`, `GET /api/documents/{doc_id}/content`, and `GET /api/documents/{doc_id}/download` all fall through to `405 Method not allowed` without enforcing `kb:read`, `auth_version` freshness, tombstone denial, path containment, or pre-stream SHA-256 + size integrity checks.
5. **`uq_kb_document_content_version` collision across tombstone + restore/re-upload (`models.py:258`)**: Keeping tombstoned rows in `knowledge_base_documents` (`status='deleted', deleted_at IS NOT NULL`) requires deterministic reconciliation with `UniqueConstraint("kb_id", "sha256", "version", name="uq_kb_document_content_version")` on restore and re-upload.

### 1.2 Explicit `NOT_PROVED` Out-of-Scope Perimeter

Stage 6 (`GI-WO-045.01`..`045.03`) explicitly bounds what is **NOT_PROVED** in this vertical slice (deferred to later stages):
- **`F-L04` Multi-leg partial physical GC retry ledger / `full_purged`**: Deferred to `GI-WO-050.07` (existing `.trash` TTL & best-effort vector cleanup remain intact without claiming multi-leg GC ledger convergence).
- **`F-L05` Distributed restore-hold vs cleaner external I/O supervisor**: Deferred to `GI-WO-050.07` / storage-adapter sign-off; Stage 6 restore validates `.trash` SHA-256 + size and updates the tombstoned PG row in-place.
- **S3 / external object-store adapters**: Staging and active documents remain bounded to local filesystem storage under `DocumentStoragePath` / `DocumentStorageFallbackPath`.
- **`GI-WO-050.03`..`050.06` versioned graph/vector publication & reader pins (`RA-02`/`RA-03`)**: Deferred; Stage 6 delivers document-level `delete_epoch`/`deleted_at` gating and SHA-256 verified file byte serving (`GET /api/documents/{doc_id}{,/content,/download}`).
- **`GI-WO-060.05` SSE mid-stream cutoff** (`F-A01`/`F-A02` streaming adapters), **live Neo4j/Milvus/LLM vendor integration**, formal **`C-LIFE`/`C-DATA` production SLA receipts**, and **production §7.3 deployment closure** remain `NOT_PROVED`.

### 1.3 Exact Source & Anchor Bindings (Verified Size + 64-Char SHA-256 on Disk)

| Anchor Root | Relative Path | Exact Bytes | Exact SHA-256 |
|---|---|---:|---|
| `docs/system-redesign` | `LIFECYCLE_AUDIT_CONTRACT.md` | `7622` | `cda282f0e7d584bbbbf4e6a6c6146fac2ed2111a68149c8f70bebc89a612ff2a` |
| `docs/system-redesign` | `API_DATA_CONTRACT.md` | `82781` | `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab` |
| `docs/system-redesign` | `NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `docs/system-redesign` | `FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `$WT5` | `go-backend/internal/adminstore/document_registry.go` | `16314` | `f1a25919bbede7e2e37c12d75c0062da8fad510fee1fe945959aa6e7139e83be` |
| `$WT5` | `go-backend/internal/adminstore/knowledge_bases.go` | `23007` | `dd00bb8a28af19ad9a14b4389579964d96ce54300e9a4ca1211663067bb81bae` |
| `$WT5` | `go-backend/internal/adminstore/client.go` | `33285` | `6be21a9183704933da575b65756a02b092edf896107b7b2c354afcab27215533` |
| `$WT5` | `go-backend/internal/httpserver/documents_native.go` | `54640` | `a3d8bc1a78ebae90a98c8c3615af810b43dd4b24d290bf428e8ec0d8645e7f24` |
| `$WT5` | `go-backend/internal/httpserver/document_scope_helpers.go` | `12421` | `cf7402e6ead1ebdb82bf9b7ea2b20153b06a3a0690f624114ce419711ac244d6` |
| `$WT5` | `go-backend/internal/httpserver/handlers.go` | `79517` | `c74ecaf4effb6748dcd0e45d19a87175f22b9fafbdb4e1a223947351a5cc1733` |
| `$WT5` | `go-backend/internal/httpserver/authz_middleware.go` | `14967` | `a4efb280da878ffeec474aed472fa996b49127478d27b3611af883ad49f8d27d` |
| `$WT5` | `go-backend/internal/httpserver/orchestrator_handlers_test.go` | `62991` | `67b25ad6df22477838f82a32a3c803e0b21dbd1e63a626f390f49b8ba7b12a95` |
| `$WT5` | `go-backend/internal/httpserver/auth_version_http_test.go` | `20857` | `8efca4ae76ffedadbf2974da23dc47ba8a1a5dcd540e2587ceb4691b1b08e7d5` |
| `$WT5` | `backend/admin/models.py` | `13547` | `a55bcf6f00a0e6306a13306adc5f4b8608e265558dab306cbc3028715e8030d8` |
| `$WT5` | `backend/admin/migrate_knowledge_base_tables.py` | `2815` | `e5d18f0d05d0ed6742ad347d4c26f7194d6c52339562240b65ded3555665bba1` |
| `$WT5` | `backend/admin/migrate_add_job_auth_version.py` | `6956` | `562f0bc3b3ce6a369014ab67b5cda21d99732e7d2795fbcee757977f0bfbe68a` |
| `$WT5` | `backend/services/document_registry.py` | `6624` | `f2df291616ba631c5bf7aacc13af248e45162aadcbaca252a6a3ec01c43b0add` |
| `$WT5` | `backend/services/chunk_projection_state.py` | `9420` | `8c04259de8e1bd37a283a74516427e6b2c8b366ae8941aaba614da6d6681db97` |
| `$WT5` | `backend/services/document_graph_service.py` | `96520` | `2e11587e143e5a2baea58af96318a5adc82dbd15fd39be626fe56de2f6009547` |
| `$WT5` | `backend/tests/run_migration_rollback_smoke.py` | `2716` | `4c0e9586f9d697b029c3ab77c33e61036698b0c570e967464a52dddc1f3f34f1` |
| `$WT5` | `backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` |
| `$WT5` | `backend/tests/check_kb_migrations_smoke.py` | `11190` | `b9fb748c6e5ad8a4105be4f6e0ecee9f61ce89f8512b057ddd0cc25bd4e71627` |
| `$WT5` | `backend/tests/check_migrate_add_job_auth_version_rollback_unit.py` | `5458` | `f8fa645e7b7f6604088cee3aadc000842a813b45e60f841e68d8abca935e443c` |
| `$WT5` | `backend/tests/m5_wave3_handoff_driver.py` | `36405` | `dbb527895625a63373f6ebeaaf9d3958c054410d2a32d33aba21a0027363c884` |
| `$WT5` | `backend/tests/m5a_backfill_driver.py` | `24929` | `cf1eafa262770601302b2bfd24737f70544c4afb8ae981413e7017e658d693e3` |
| `$WT5` | `backend/tests/b0_reindex_chunks_driver.py` | `40313` | `2e0c8e01a69b509492422be4588492011d2c492eb6337a1daea0dfefdabf653c` |
| `$WT5` | `backend/tests/check_m5_build_graph_revision.py` | `42423` | `62dcb81d80952cd8707156684c8e924f11d255533216c9c169f75f60ef47c1ab` |

---

## 2. Schema Extensions, `uq_kb_document_content_version` Reconciliation & Reversible Migration

### 2.1 New Table: `document_upload_stagings` (`backend/admin/models.py` + migration)

Add SQLAlchemy model `DocumentUploadStaging` (`__tablename__ = "document_upload_stagings"`):

| Column | PG Type / SQLite Type | Constraints & Defaults | Purpose |
|---|---|---|---|
| `id` | `INTEGER`/`SERIAL` PK | `primary_key=True` | Surrogate auto-increment PK (PG & SQLite `INTEGER PRIMARY KEY AUTOINCREMENT` compatible) |
| `staging_id` | `VARCHAR(64)` | `NOT NULL, UNIQUE` | Server-generated UUID identifying `<kb_doc_root>/.staging/<staging_id>/` |
| `kb_id` | `VARCHAR(100)` | `NOT NULL` | Target knowledge base ID |
| `tenant_id` | `VARCHAR(100)` | `NOT NULL` | Authoritative tenant ID copied from `knowledge_bases` |
| `project_id` | `VARCHAR(100)` | `NOT NULL` | Authoritative project ID copied from `knowledge_bases` |
| `principal_id` | `INTEGER` | `NULL` (`ForeignKey("admin_users.id", ondelete="SET NULL")` on PG) | Authenticated uploader `uid` (NEVER copied from raw caller headers) |
| `idempotency_key` | `VARCHAR(128)` | `NULL` | Normalized caller `Idempotency-Key` header (trimmed; empty treated as `NULL`) |
| `request_fingerprint` | `VARCHAR(64)` | `NOT NULL` | Hex SHA-256 of canonical `(kb_id, sanitized_filename, payload_sha256)` |
| `original_name` | `VARCHAR(255)` | `NOT NULL` | Sanitized client upload basename |
| `staged_rel_path` | `VARCHAR(500)` | `NOT NULL` | Safe relative staging path `.staging/<staging_id>/payload.bin` |
| `size` | `BIGINT` | `NOT NULL, DEFAULT 0` (`server_default=text("0")`) | Byte count of `payload.bin` |
| `sha256` | `VARCHAR(64)` | `NOT NULL` | Lowercase hex SHA-256 of `payload.bin` |
| `state` | `VARCHAR(20)` | `NOT NULL, DEFAULT 'staged'`, `CHECK (state IN ('staged','bound','abandoned','collectible','collected'))` | Durable lifecycle state |
| `state_epoch` | `BIGINT` | `NOT NULL, DEFAULT 1`, `CHECK (state_epoch >= 1)` | Monotonic transition fence (`binding` vs `cleaner`) |
| `bound_doc_id` | `VARCHAR(64)` | `NULL` | Bound `knowledge_base_documents.doc_id` when `state='bound'` (or winning doc on idempotent replay) |
| `cleaner_owner` | `VARCHAR(100)` | `NULL` | Exclusive cleaner worker owner token when `state IN ('collectible','collected')` |
| `created_at` | `TIMESTAMP WITH TIME ZONE` / `DATETIME` | `server_default=func.now()` (`DEFAULT CURRENT_TIMESTAMP`) | Creation timestamp for orphan grace-period gating |
| `updated_at` | `TIMESTAMP WITH TIME ZONE` / `DATETIME` | `server_default=func.now()` | Last transition timestamp |

Required indexes on `document_upload_stagings`:
1. `idx_doc_upload_staging_kb_state`: non-unique index on `(kb_id, state)`.
2. `uq_doc_upload_staging_kb_idem_bound`: partial unique index on `(kb_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND state = 'bound'`.
   - Supported natively on PostgreSQL 16 AND SQLite `3.45.1` (verified on host).
   - Ensures at most **one** `'bound'` staging row per `(kb_id, idempotency_key)` even under concurrent uploads (`F-L02-04`).

### 2.2 Additive Non-Indexed Columns on `knowledge_base_documents` (`ADV-6A-04`)

Add two **unindexed** columns on `KnowledgeBaseDocument` (`backend/admin/models.py:230-262`):

| Column | ORM Definition (`models.py`) | PG / SQLite DDL (`migrate_document_upload_staging.py`) | Secondary Indexes |
|---|---|---|---|
| `delete_epoch` | `Column(BigInteger, nullable=False, default=0, server_default=text("0"))` | `BIGINT NOT NULL DEFAULT 0`; PG named `chk_kb_documents_delete_epoch_nonneg CHECK (delete_epoch >= 0)`; SQLite inline column `CHECK (delete_epoch >= 0)` | **NONE (0 indexes)** |
| `deleted_at` | `Column(DateTime(timezone=True), nullable=True)` | `TIMESTAMP WITH TIME ZONE NULL` (PG) / `DATETIME NULL` (SQLite) | **NONE (0 indexes)** |

Design & compatibility rules (`ADV-6A-04`):
1. **No table-level `CheckConstraint` in `KnowledgeBaseDocument.__table_args__`**: Keeping the PG `CHECK (delete_epoch >= 0)` constraint in `migrate_document_upload_staging.py` (`ALTER TABLE ... ADD CONSTRAINT` on PG, inline column `CHECK` on SQLite `ADD COLUMN`, dropped explicitly before `DROP COLUMN` on PG) guarantees that DBs initialized via SQLAlchemy `Base.metadata.create_all()` on SQLite `3.45.1` have zero table-level constraint dependencies blocking `ALTER TABLE knowledge_base_documents DROP COLUMN delete_epoch`.
2. **0 secondary indexes + `server_default=text("0")`**: Preserves SQLite `DROP COLUMN` reversibility AND 100% compatibility with untouched M5 raw SQL drivers (`m5_wave3_handoff_driver.py:84`, `m5a_backfill_driver.py:124`, `b0_reindex_chunks_driver.py:113`, `check_m5_build_graph_revision.py:280`) that omit Stage 6 columns in `INSERT INTO knowledge_base_documents (...)`.
3. Extend `isValidDocumentStatus` (`document_registry.go:552`) to allow `"deleted"` (`DocumentStatusDeleted = "deleted"`).

### 2.3 Reconciling `uq_kb_document_content_version` (`(kb_id, sha256, version)`)

Because `knowledge_base_documents` enforces `UniqueConstraint("kb_id", "sha256", "version", name="uq_kb_document_content_version")` (`models.py:258`), Stage 6 MUST resolve all three upload/delete/restore combinations deterministically:

| Scenario | State in `knowledge_base_documents` | Authoritative Behavior |
|---|---|---|
| **1. Active duplicate upload** | Row exists in `kb_id` with same `sha256` and `deleted_at IS NULL AND LOWER(status) != 'deleted'` (checked *after* Step 2 idempotency check) | Reject duplicate upload (`ErrDocumentDuplicate`): legacy non-idempotent upload skips (`"相同内容已存在于该知识库"`), idempotent new-key upload marks staging `'abandoned'` and rejects (`409 DOCUMENT_DUPLICATE`), and **zero** duplicate active rows are created. |
| **2. Restore tombstoned doc (`POST /api/documents/{doc_id}/restore`)** | Row exists with `doc_id`, `kb_id`, `status = 'deleted'`, `deleted_at IS NOT NULL` | Execute **in-place UPDATE** on that exact row (`status = 'uploaded'`, `deleted_at = NULL`, `name = base(finalRelative)`, `relative_path = finalRelative`, `graph_status = 'pending'`, `vector_status = 'pending'`, `updated_by = operatorID`, `updated_at = NOW()`), **preserving `version` and monotonically preserving `delete_epoch` (never reset to `0`)** after verifying `.trash` file SHA-256 == `row.SHA256` AND size == `row.Size` (§5.2). Zero `uq_kb_document_content_version` violation! |
| **3. Fresh upload of `sha256` whose only prior row(s) are tombstoned** | Prior row(s) with `(kb_id, sha256)` exist, ALL having `deleted_at IS NOT NULL OR LOWER(status) = 'deleted'` | Inside `BindStagedDocument` PG transaction (serialized per `(kb_id, sha256)` via `pg_advisory_xact_lock`), compute `nextVersion = MAX(version) + 1`, insert new active row with `version = nextVersion`, leaving the historical tombstoned `doc_id` row untouched at `version = 1`! Zero `23505` conflict and zero tombstone resurrection. |

### 2.4 DB-First Rollout & Reversible Migration (`migrate_document_upload_staging.py`)

- **New script**: `backend/admin/migrate_document_upload_staging.py` following `migrate_add_job_auth_version.py` conventions:
  - CLI `--action {migrate,rollback}` (default `migrate`) and `--dry-run`.
  - Dialect whitelist `{"postgresql", "sqlite"}` (fail closed otherwise) and `_safe_db_url()` credential masking.
  - **`migrate`**:
    1. Idempotently creates `document_upload_stagings` table (if absent), `idx_doc_upload_staging_kb_state`, and partial unique index `uq_doc_upload_staging_kb_idem_bound`.
    2. Idempotently adds `delete_epoch` (`BIGINT NOT NULL DEFAULT 0`, PG named constraint `chk_kb_documents_delete_epoch_nonneg CHECK (delete_epoch >= 0)` / SQLite inline `CHECK (delete_epoch >= 0)`) and `deleted_at` (`TIMESTAMP WITH TIME ZONE NULL` / `DATETIME NULL`) to `knowledge_base_documents` (if `knowledge_base_documents` exists; normalize any `NULL` or `< 0` `delete_epoch` to `0`).
  - **`rollback`**:
    1. Drops partial index `uq_doc_upload_staging_kb_idem_bound` and `idx_doc_upload_staging_kb_state` if present, then `DROP TABLE IF EXISTS document_upload_stagings`.
    2. On `knowledge_base_documents` (if present): on PostgreSQL drops `chk_kb_documents_delete_epoch_nonneg` if present, then drops columns `deleted_at` and `delete_epoch` if present (on SQLite 3.45.1, `ALTER TABLE knowledge_base_documents DROP COLUMN ...` succeeds directly because both columns have **0 secondary indexes** and no table-level check constraint).
  - **Idempotence**: Re-running `migrate` or `rollback` twice succeeds with exit code `0`.
- **Unit & Smoke Wiring**:
  - Add `backend/tests/check_migrate_document_upload_staging_rollback_unit.py` (testing pre-existing rows survival, `--dry-run`, `migrate`, negative `CHECK` rejections on `state='bad'`, `state_epoch=0`, `delete_epoch=-1`, partial unique index enforcement allowing multiple `'abandoned'` rows for the same `(kb_id, idempotency_key)` while forbidding two `'bound'` rows, `0` secondary indexes on `delete_epoch`/`deleted_at`, idempotency, `rollback`, and re-`migrate`), strictly compliant with `check_migration_cleanup_guards.py` AST rules (`GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL`, `!= "sqlite"` dialect gate if an engine is built).
  - Register `"migrate_document_upload_staging"` as the **11th** case in `backend/tests/run_migration_rollback_smoke.py`.
- **Rollout Sequence**: DB migration (`migrate_document_upload_staging.py --action migrate`) MUST run before deploying the Stage 6 Go binary (`DocumentRegistry` queries reference `delete_epoch`/`deleted_at` and `document_upload_stagings`).

---

## 3. `GI-WO-045.01`: Discoverable Filesystem Staging & Fail-Closed Orphan Reconciliation

### 3.1 Per-KB Staging Directory Layout & Atomic Materialization

Inside each KB's contained storage root (`root, err := ensureKBDocumentRoot(cfg, kb)` via `document_scope_helpers.go`), Stage 6 introduces a dedicated `.staging/` namespace:

```
<DocumentStoragePath>/<kb.storage_prefix>/.staging/<staging_id>/
  ├── payload.bin       # Uploaded bytes, fsync'd & renamed atomically from payload.bin.tmp
  └── manifest.json     # Non-secret operational manifest, fsync'd & renamed atomically from manifest.json.tmp
```

Rules for staging materialization (`documents_native.go`):
1. **Path containment**: `staging_id` MUST be a server-generated UUID (`scope.NewUUID()`); `.staging` MUST NEVER appear in active document listings, and `ValidateDocumentRelativePath` / `sanitizeDocumentRelativeName` keeps normal uploaded document basenames safe.
2. **Atomic write & verification**:
   - Stream multipart bytes through `io.TeeReader` + `sha256.New()` into `payload.bin.tmp`, call `Sync()`, `Close()`, `os.Rename("payload.bin.tmp", "payload.bin")`, and `os.Stat("payload.bin")` to obtain exact `size` and `sha256`.
   - Write `manifest.json.tmp`, call `Sync()`, `Close()`, `os.Rename("manifest.json.tmp", "manifest.json")`.
3. **Zero-secret `manifest.json` schema**:
   ```json
   {
     "staging_id": "<uuid>",
     "kb_id": "kb-a",
     "tenant_id": "tenant-1",
     "project_id": "project-1",
     "principal_id": 7,
     "idempotency_key_sha256": "<optional 64-hex sha256 or empty>",
     "request_fingerprint": "<64-hex sha256>",
     "original_name": "alpha.txt",
     "size": 123,
     "sha256": "<64-hex sha256>",
     "created_at_unix": 1795350000
   }
   ```
   **FORBIDDEN fields**: raw `Idempotency-Key`, bearer/JWT tokens, passwords, internal secrets, and host absolute filesystem paths (`DocumentStoragePath` / `original_path` / `trash_path`) MUST NEVER be written to `manifest.json`.
4. **DB outage survivability (`F-L01-01`)**:
   - First persist the staging files (`payload.bin` + `manifest.json`) to `.staging/<staging_id>/`, THEN attempt `CreateDocumentStaging` in PG.
   - If `CreateDocumentStaging` or subsequent PG binding fails due to DB unavailability (`ADMIN_STORE_UNAVAILABLE`), DO **NOT** delete `<kb_doc_root>/.staging/<staging_id>/`! Leave the durable staged directory + `manifest.json` intact so `ScanStagingManifests` / `ReconcileStagedOrphans` discovers it independently without depending on the failed DB transaction.

### 3.2 `ScanStagingManifests` & Fail-Closed `ReconcileStagedOrphans` (`ADV-6A-02`)

1. **`ScanStagingManifests(cfg config.Config, kb adminstore.KnowledgeBaseItem) ([]StagingManifest, error)`**:
   - Enumerates `<kb_doc_root>/.staging/*/manifest.json` strictly from the filesystem without requiring PostgreSQL connectivity (`F-L01-01`: proves orphan discovery works while PG is completely offline).
2. **`ReconcileStagedOrphans(ctx context.Context, cfg config.Config, kb adminstore.KnowledgeBaseItem, store adminDocumentLifecycleStore, cleanerOwner string, gracePeriod time.Duration, now time.Time) (ReconcileReport, error)`**:
   - **Default Production Grace Period (`ADV-6A-02`)**: Production callers MUST supply a strictly positive default `gracePeriod` (`DocumentStagingGracePeriodDefault = 5 * time.Minute` when unspecified or `<= 0` in non-test entrypoints, while explicit unit/integration test helpers may pass `gracePeriod = 0` via an explicit test-mode call or parameter) so in-flight uploads between `manifest.json` write and `CreateDocumentStaging` commit are never collected prematurely.
   - **Pre-condition (Fail-Closed on DB Error)**: If `store == nil`, `store.GetDocumentStaging`, or `store.ClaimStagingForCollection` returns any DB/store connectivity error (`!errors.Is(err, ErrStagingNotFound)`), abort reconciliation immediately with **`0` filesystem deletions** (`F-L01-01`).
   - **Never delete live-bound staging (`F-L02-03`)**: If the PG row exists and `row.State == "bound"` (or `row.BoundDocID != nil`), NEVER claim or delete `<kb_doc_root>/.staging/<staging_id>/`.
   - **Orphan / Unrecorded `manifest.json` handling (`F-L01-01`, `ADV-6A-02`)**:
     - If PG is healthy (`CheckHealth` / `GetDocumentStaging` succeeds cleanly) and returns `ErrStagingNotFound` (staging failed before `CreateDocumentStaging` ever committed!) AND `now.Unix() - manifest.CreatedAtUnix >= int64(gracePeriod.Seconds())`:
       - Double-check **`document_upload_stagings`** to confirm no `'bound'` staging row exists matching **`manifest.StagingID`** (NEVER check `knowledge_base_documents` by `(kb_id, sha256)` alone, because an orphan staging directory left by a failed duplicate-content upload legitimately matches an older committed document's `sha256` and still needs collection!).
       - Delete `<kb_doc_root>/.staging/<staging_id>/` and record `collected_unrecorded_orphan` (`staging_id`).
     - If PG row exists in `state == "abandoned"` OR (`state == "staged"` AND `row.CreatedAt.Add(gracePeriod) <= now`):
       - **Atomic PG claim BEFORE `os.RemoveAll` (`F-L02-01`..`02`)**: Call `ClaimStagingForCollection(ctx, stagingID, kb.ID, cleanerOwner, cutoffTime)`:
         ```sql
         UPDATE document_upload_stagings
         SET state = 'collectible',
             state_epoch = state_epoch + 1,
             cleaner_owner = $2,
             updated_at = NOW()
         WHERE staging_id = $1
           AND kb_id = $3
           AND (
             state = 'abandoned'
             OR (state = 'staged' AND created_at <= $4)
           )
         RETURNING ...
         ```
       - If `ClaimStagingForCollection` updates `0` rows (e.g. concurrent `BindStagedDocument` transitioned `state` to `'bound'` first!), cleaner executes **`0` filesystem deletions** (`F-L02-03`).
       - Only after `ClaimStagingForCollection` commits `state='collectible'`, cleaner calls `os.RemoveAll(stagingDir)` and calls `CompleteStagingCollection(ctx, stagingID, claimed.StateEpoch)` (`UPDATE ... SET state = 'collected', state_epoch = state_epoch + 1, updated_at = NOW() WHERE staging_id = $1 AND state = 'collectible' AND state_epoch = $2`).

---

## 4. `GI-WO-045.02`: Single-Transaction Binding, `Idempotency-Key` & Mutual Exclusion

### 4.1 Upload Flow & Narrowed `adminDocumentLifecycleStore` Interface

Preserve existing 6-method `adminDocumentStore` (`go-backend/internal/httpserver/document_scope_helpers.go:17-24`) untouched so existing unit mocks (`fakeAdminDocumentStore` in `orchestrator_handlers_test.go`) compile without breaking legacy tests. Define an optional extended interface satisfied by `*adminstore.Client`:

```go
type adminDocumentLifecycleStore interface {
    adminDocumentStore
    CreateDocumentStaging(ctx context.Context, req adminstore.DocumentStagingCreateRequest) (adminstore.DocumentStagingItem, error)
    GetDocumentStaging(ctx context.Context, stagingID string) (adminstore.DocumentStagingItem, error)
    GetBoundStagingByIdempotencyKey(ctx context.Context, kbID string, idempotencyKey string) (adminstore.DocumentStagingItem, error)
    MarkDocumentStagingAbandoned(ctx context.Context, stagingID string, kbID string) error
    ClaimStagingForCollection(ctx context.Context, stagingID string, kbID string, cleanerOwner string, stagedCutoff time.Time) (adminstore.DocumentStagingItem, bool, error)
    CompleteStagingCollection(ctx context.Context, stagingID string, expectedEpoch int64) error
    BindStagedDocument(ctx context.Context, req adminstore.DocumentBindRequest) (adminstore.DocumentBindResult, error)
    TombstoneDocument(ctx context.Context, req adminstore.DocumentTombstoneRequest) (adminstore.DocumentRegistryItem, error)
    RestoreTombstonedDocument(ctx context.Context, req adminstore.DocumentRestoreRequest) (adminstore.DocumentRegistryItem, error)
}
```

Principal ID resolution for `principal_id` / `CreatedBy` / `UpdatedBy`:
- Prefer verified `principal, ok := resolveDelegationPrincipal(r, "kb:write")` (`principal.UserID > 0`), falling back to `optionalIntHeader(r, "x-auth-user-id")` ONLY when `resolveDelegationPrincipal` is unavailable in `RBACEnforceBusinessAPI=false` unit fixtures. (`clearPropagatedAuthContext` in `authz_middleware.go:158` already strips inbound `x-auth-user-id` before authentication.)

### 4.2 `Idempotency-Key` Semantics, Request Fingerprint & Response Matrix (`F-L02-04`..`06`, `ADV-6A-03`)

1. **Authorization BEFORE replay lookup (`F-L02-06`)**:
   - `buildNativeDocumentsUploadHandler` MUST execute `guard.allowRequest(w, r, "kb:write")` (verifying JWT + `auth_version` + `is_active`) AND `resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:write")` BEFORE parsing multipart files or querying `document_upload_stagings`.
   - Any revoked or unauthorized retry with a valid `Idempotency-Key` fails `401 TOKEN_REVOKED` / `403 KB_ACCESS_DENIED` with **`0` leaked document metadata**.
2. **Input constraints when `Idempotency-Key` is present**:
   - Trim whitespace; if non-empty and `len(key) > 128`, reject `400 INVALID_REQUEST`.
   - Require `len(files) == 1`; if `len(files) != 1`, reject `400 INVALID_REQUEST` (`"幂等上传仅支持单文件"`), preserving 1:1 mapping `(kb_id, idempotency_key) -> bound_doc_id`.
   - Compute canonical `request_fingerprint`:
     `sha256(kb.ID + "|" + sanitizedFilename + "|" + payloadSHA256)` (lowercase hex).
3. **Response Envelope Matrix (`ADV-6A-03`)**:
   - **Legacy Upload (no `Idempotency-Key`)**: Preserve `{kb_id, uploaded, skipped}` (`200 OK`, `TestOrchestratorUploadRoute` compatible) while staging each file in `.staging/<staging_id>/` and binding via `BindStagedDocument` (when `adminDocumentLifecycleStore` is available) or legacy `InsertDocument` fallback (when legacy unit test injects `fakeAdminDocumentStore`).
   - **Idempotent Upload (`Idempotency-Key` present)**:
     - Requires `adminDocumentLifecycleStore`; if absent, fail closed `503 ADMIN_STORE_UNAVAILABLE`.
     - Fresh bind success (`200 OK`): `{kb_id, uploaded: [docItem], skipped: [], idempotent_replay: false}`.
     - Idempotent replay (`200 OK`, matching `(kb_id, idempotency_key, request_fingerprint)`): `{kb_id, uploaded: [winningDocItem], skipped: [], idempotent_replay: true}`.
     - Failure paths return `WriteJSON` error responses (`data.error_code`): `409 IDEMPOTENCY_CONFLICT`, `409 STAGING_NOT_BINDABLE`, `409 DOCUMENT_DUPLICATE`, `503 ADMIN_STORE_UNAVAILABLE`.

### 4.3 `BindStagedDocument` Single-Transaction Lock Order & Exclusive Target Materialization (`BLOCKER-6A-01`, `BLOCKER-6A-02`)

Sequence when `adminDocumentLifecycleStore` is active:
1. Materialize `<kb_doc_root>/.staging/<staging_id>/payload.bin` + `manifest.json` (§3.1).
2. Insert durable staging row via `CreateDocumentStaging` (`state='staged', state_epoch=1`). If DB unavailable -> return `503 ADMIN_STORE_UNAVAILABLE`, leaving `.staging/<staging_id>/` intact on disk (`F-L01-01`).
3. Fast-path pre-check (if `Idempotency-Key != ""`): call `GetBoundStagingByIdempotencyKey(ctx, kb.ID, key)`. If already `'bound'`: mark candidate `S` `'abandoned'` via `MarkDocumentStagingAbandoned(S.StagingID, kb.ID)`, return replay (`200 OK`, `idempotent_replay: true`) on fingerprint match or `409 IDEMPOTENCY_CONFLICT` on mismatch.
4. **Inside `BindStagedDocument` (Single PG Transaction — Strict Lock & Check Order)**:
   - **Step 4.1 (Lock candidate staging row)**:
     `SELECT ... FROM document_upload_stagings WHERE staging_id = $1 AND kb_id = $2 FOR UPDATE`.
     If not found or `state != 'staged'` (e.g., `'collectible'`, `'collected'`, or `'abandoned'`) -> rollback and return `ErrStagingNotBindable` (`409 STAGING_NOT_BINDABLE`, **`0` live rows, `0` target file writes**, `F-L02-02`).
   - **Step 4.2 (`Idempotency-Key` serialization & bound-winner check BEFORE `(kb_id, sha256)` duplicate check — closes `BLOCKER-6A-01`)**:
     When `req.IdempotencyKey != ""`:
     - Acquire deterministic PG transaction advisory lock `pg_advisory_xact_lock(hashtext('doc_idem'), hashtext(kb_id || '|' || idempotency_key))` (strictly ordered **BEFORE** the `(kb_id, sha256)` lock to prevent lock-order deadlocks).
     - Re-query `SELECT staging_id, request_fingerprint, bound_doc_id FROM document_upload_stagings WHERE kb_id = $1 AND idempotency_key = $2 AND state = 'bound' LIMIT 1`:
       - If a `'bound'` winner `S1` exists (`S1` committed ahead of us under concurrent `(K, Q)` race!):
         - Update candidate `S` inside this TX (`UPDATE document_upload_stagings SET state = 'abandoned', state_epoch = state_epoch + 1, updated_at = NOW() WHERE staging_id = $1 AND state = 'staged' AND state_epoch = $2`), `tx.Commit()`, and:
         - If `S1.RequestFingerprint == req.RequestFingerprint` -> fetch `winningDoc` by `S1.BoundDocID` and return `DocumentBindResult{Replay: true, Document: winningDoc}` (`200 OK`, `idempotent_replay: true`, **`F-L02-04` satisfied cleanly with zero false `ErrDocumentDuplicate`**!).
         - Else -> return `ErrIdempotencyConflict` (`409 IDEMPOTENCY_CONFLICT`, `S1` untouched, `S` `'abandoned'`, `F-L02-05`).
   - **Step 4.3 (`(kb_id, sha256)` serialization & `uq_kb_document_content_version` resolution)**:
     - Acquire `pg_advisory_xact_lock(hashtext('doc_sha'), hashtext(kb_id || '|' || sha256))`.
     - Query existing `knowledge_base_documents WHERE kb_id = $1 AND sha256 = $2`:
       - If any matching row is active (`deleted_at IS NULL AND LOWER(status) != 'deleted'`) -> update candidate `S` to `state = 'abandoned', state_epoch = state_epoch + 1`, `tx.Commit()`, and return `ErrDocumentDuplicate`.
       - Else allocate `version = COALESCE(MAX(version), 0) + 1` (§2.3).
   - **Step 4.4 (Exclusive Target Materialization — closes `BLOCKER-6A-02`)**:
     - Prepare verified bytes from `payload.bin` into a private staged temp file inside `<kb_doc_root>`: `<kb_doc_root>/.mat-<uuid>.tmp` (stream `payload.bin` + verify `size == req.Size` & `sha256 == req.SHA256`, `Sync()`, `Close()`).
     - Allocate the final target path exclusively without overwriting any existing file (`os.Rename` MUST NEVER overwrite a target path):
       - Candidate sequence: `filename`, `renameDocumentWithStamp(filename, stamp)`, `renameDocumentWithStampIndex(filename, stamp, idx)` (`idx = 1, 2, ...`).
       - At each candidate `candidatePath`, attempt `os.Link(matTempPath, candidatePath)` (atomic hard-link within `<kb_doc_root>`; fallback `os.OpenFile(candidatePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)` + verified write if link unsupported).
       - If `errors.Is(err, os.ErrExist)`, advance to the next suffix candidate.
       - Once exclusive creation succeeds, remove `<kb_doc_root>/.mat-<uuid>.tmp`, record **`exclusivelyCreatedTargetPath = candidatePath`** and **`finalName = filepath.Base(candidatePath)`**.
   - **Step 4.5 (Insert Registry Row + Mark `'bound'` + Commit + Safe Cleanup)**:
     - Insert `knowledge_base_documents` using exact exclusively allocated `Name = finalName`, `RelativePath = finalName`, `Version = version`, `CreatedBy = req.PrincipalID`, `UpdatedBy = req.PrincipalID`.
     - Update `document_upload_stagings SET state = 'bound', state_epoch = state_epoch + 1, bound_doc_id = $docID, updated_at = NOW() WHERE staging_id = $stagingID AND state = 'staged' AND state_epoch = $expectedEpoch`.
     - Keep `uq_doc_upload_staging_kb_idem_bound` (`SQLSTATE 23505`) rollback + winner-lookup recovery as DB-level defense-in-depth.
     - **On ANY error prior to or during `tx.Commit()`**: execute `tx.Rollback()`, remove `.mat-<uuid>.tmp` if present, and execute `os.Remove(exclusivelyCreatedTargetPath)` **STRICTLY IF AND ONLY IF `exclusivelyCreatedTargetPath != ""`** (this invocation exclusively created that exact path — NEVER remove any other committed document's file!). Leave `.staging/<staging_id>/` intact or mark `'abandoned'` as applicable.

---

## 5. `GI-WO-045.03`: Tombstone-First Deletion, Restore & Authorized Read Gate

### 5.1 Tombstone-First `DELETE /api/documents/{doc_id}`, `DELETE /api/documents` & `MarkDocumentStatus` Guard (`ADV-6A-01`)

1. **`adminstore.Client.MarkDocumentStatus` Tombstone Guard (`ADV-6A-01`)**:
   - Reject `req.Status != nil && strings.EqualFold(strings.TrimSpace(*req.Status), "deleted")` with `ErrDocumentValidation` (tombstoning MUST happen strictly via `TombstoneDocument`).
   - Add `AND deleted_at IS NULL AND LOWER(status) <> 'deleted'` to `UPDATE knowledge_base_documents ... WHERE doc_id = $1 ... RETURNING ...`; return `ErrDocumentNotFound` on `sql.ErrNoRows` so stale background status writes cannot overwrite tombstones.
2. **`DELETE /api/documents/{doc_id}` (`buildNativeDocumentDeleteHandler`, `kb:delete`)**:
   - Authorizes caller (`guard.allowRequest(w, r, "kb:delete")` + `resolveAuthorizedKBForRequest(..., "kb:delete")`).
   - Loads document row via `docStore.GetDocument(ctx, docID)`. If `ErrDocumentNotFound` or `row.KBID != kb.ID` -> `404 KB_NOT_FOUND` (no cross-KB existence leak).
   - **Idempotency on already-tombstoned row**:
     - If `row.DeletedAt != nil || strings.EqualFold(row.Status, "deleted")`:
       - If `dryRun == true` -> `404 KB_NOT_FOUND`.
       - If `dryRun == false` and `softDelete == true` -> return `200 OK` idempotently (`"already_deleted": true`, `"delete_epoch": row.DeleteEpoch`) without incrementing `delete_epoch` (`F-L03` + `LIFECYCLE_AUDIT_CONTRACT.md` §L2).
       - If `dryRun == false` and `softDelete == false` (explicit hard delete after soft delete) -> purge `.trash`/graph/row (`DeleteDocumentRow`).
   - **Order of operations when `dryRun == false` and `softDelete == true` (`F-L03-01`..`02`)**:
     1. **FIRST (Authoritative PG Tombstone Transaction)**: When `docStore` implements `adminDocumentLifecycleStore`, execute `TombstoneDocument(ctx, DocumentTombstoneRequest{DocID: docID, KBID: kb.ID, OperatorID: operatorID, TraceID: traceID})` BEFORE any file move, graph purge, or vector cleanup:
        - Inside single PG transaction (`FOR UPDATE` on `knowledge_base_documents WHERE doc_id = $1 AND kb_id = $2`):
          - Sets `status = 'deleted'`, `deleted_at = NOW()`, `delete_epoch = delete_epoch + 1`, `updated_by = $operatorID`, `updated_at = NOW()`.
          - Inserts `admin_logs` audit row (`action = 'document_deleted'`, `resource = 'kb_document'`, `resource_id = docID`, `kb_id = kb.ID`, `tenant_id = kb.TenantID`, `project_id = kb.ProjectID`, `operator_id = operatorID`, `trace_id = traceID`, `status = 'success'`, `details = {"delete_epoch": newEpoch, "soft_delete": true}`) in the **exact same PG transaction** (`LIFECYCLE_AUDIT_CONTRACT.md` §U1).
          - If `TombstoneDocument` fails (e.g., DB outage), abort `503 ADMIN_STORE_UNAVAILABLE` with **`0` filesystem moves, `0` Neo4j deletes, `0` Milvus calls**!
     2. **SECOND**: Move active physical file to `.trash` (`softDeleteDocumentFile`, storing `delete_epoch` in `.trash/*.meta.json` and `GET /api/documents/deleted` items without exposing host paths).
     3. **THIRD**: Purge graph if `purge_graph=true` and execute best-effort `requestVectorCleanup`.
     4. Note: `DeleteDocumentRow` (physical `DELETE FROM knowledge_base_documents`) is executed **ONLY** when `softDelete == false` (or legacy `adminDocumentStore` test double in `TestOrchestratorDocumentsRoutes`).
   - Include `"delete_epoch": tombstonedRow.DeleteEpoch` in the `200 OK` JSON response.
3. **`DELETE /api/documents` (`buildNativeDocumentsClearHandler`, `kb:delete`)**:
   - When `dryRun == false` and `softDelete == true` and `docStore` implements `adminDocumentLifecycleStore`: for each active row returned by `listAllRegistryRows`, execute `TombstoneDocument` BEFORE `softDeleteDocumentFile` (only calling `DeleteDocumentRow` when `softDelete == false` or on legacy `adminDocumentStore` unit doubles).
   - `adminstore.ListDocumentsByKB` MUST filter `WHERE kb_id = $1 AND deleted_at IS NULL AND LOWER(status) <> 'deleted'` in both `COUNT(*)` and `SELECT ...` queries.

### 5.2 `POST /api/documents/{doc_id}/restore` — Exclusive Target Materialization & Size+SHA-256 Parity (`BLOCKER-6A-02`, `ADV-6A-03`)

When `docStore` implements `adminDocumentLifecycleStore`:
1. Enforce `guard.allowRequest(w, r, "kb:write")` + `resolveAuthorizedKBForRequest(..., "kb:write")`.
2. Locate `.trash/*.meta.json` matching `docID` and verify `meta.KBID == kb.ID`; verify trash file exists and compute `shaHex, size, err := hashFileContents(trashPath)`.
3. Query `row, err := docStore.GetDocument(r.Context(), docID)` and verify `row.KBID == kb.ID` and tombstoned (`row.DeletedAt != nil || strings.EqualFold(row.Status, "deleted")`).
4. **Integrity check BEFORE un-tombstoning (`ADV-6A-03`)**: Require **BOTH** `strings.EqualFold(shaHex, strings.TrimSpace(row.SHA256))` **AND** `size == row.Size` (if either mismatches -> fail closed `503 DOCUMENT_INTEGRITY_ERROR`, leaving tombstone & `.trash` intact!).
5. **Exclusive target path materialization BEFORE `tx.Commit()` (`BLOCKER-6A-02`)**:
   - Resolve intended relative path under `kb.StoragePrefix` (preserving validated `meta.RelativePath` relative directory when valid, else sanitized basename `meta.Name`).
   - Copy+fsync+SHA-verify `trashPath` into staged temp `<kb_doc_root>/.restore-<uuid>.tmp`.
   - Step collision candidates across `relBase`, `renameDocumentWithStamp(relBase, stamp)`, `renameDocumentWithStampIndex(relBase, stamp, idx)` via **exclusive** `os.Link(restoreTmpPath, candidateTargetPath)` (or `O_CREATE|O_EXCL`), advancing on `errors.Is(err, os.ErrExist)` so an existing active file at `targetPath` is **never** silently overwritten! Remove `.restore-<uuid>.tmp`, record `exclusivelyCreatedRestorePath = candidateTargetPath` and `finalRelative`.
6. **Single-TX Restore**: Execute `RestoreTombstonedDocument` updating `status = 'uploaded'`, `deleted_at = NULL`, `name = filepath.Base(finalRelative)`, `relative_path = finalRelative`, `graph_status = 'pending'`, `vector_status = 'pending'`, `updated_by = operatorID`, `updated_at = NOW()` (`WHERE doc_id = $1 AND kb_id = $2 AND (deleted_at IS NOT NULL OR LOWER(status) = 'deleted')`), writing `document_restored` audit to `admin_logs` in the same TX, and **monotonically preserving `delete_epoch` and `version`** (§2.3).
   - If TX fails: rollback and remove `exclusivelyCreatedRestorePath` **ONLY IF** this invocation exclusively created it (`trashPath` and `record.MetaPath` remain completely untouched for retry!).
   - After TX commits: remove `trashPath` and `record.MetaPath` best-effort (`_ = os.Remove(...)`).

### 5.3 Go-Native Authorized Document Metadata & Anti-TOCTOU Byte-Stream Read Gate (`ADV-6A-03`)

Mount three `GET` routes under `mux.HandleFunc("/api/documents/", ...)` in `go-backend/internal/httpserver/handlers.go:454` (keeping `/api/documents/deleted` and `/api/documents/upload` registered as exact patterns):
- `GET /api/documents/{doc_id}` -> sanitized document metadata JSON (`kb:read`)
- `GET /api/documents/{doc_id}/content` -> inline/raw verified file bytes (`kb:read`)
- `GET /api/documents/{doc_id}/download` -> attachment verified file bytes (`kb:read`, `Content-Disposition: attachment; filename="..."`)

Mandatory evaluation & fail-closed gate order inside `documentReadNativeHandler`:
1. **Authentication & `auth_version` FIRST (`auth_version_http_test.go:442`, `F-A04`)**:
   - Call `guard.allowRequest(w, r, "kb:read")` BEFORE checking subpath validity, KB existence, or tombstone state -> missing/invalid/expired/revoked (`TOKEN_REVOKED`) callers always fail `401` (`WWW-Authenticate: Bearer`) with `0` DB doc lookups and `0` bytes served.
2. **Authoritative KB scope & `kb:read` RBAC binding (`F-A04-02`)**:
   - Call `resolveAuthorizedKBForRequest(w, r, logger, guard, kbStore, "kb:read")` (`KB_SCOPE_REQUIRED` / `SCOPE_INVALID` / `KB_CROSS_SCOPE` / `404 KB_NOT_FOUND` / `409 KB_ARCHIVED` / `409 KB_INVALID_STATE` / `403 KB_ACCESS_DENIED`), keeping all `/api/documents*` read gates consistent.
3. **Subpath & `doc_id` parsing**:
   - Extract `{doc_id}` and optional suffix `/content` or `/download`. Any other subpath or empty/multi-segment `doc_id` returns `404 NOT_FOUND` (and non-`GET` methods on `/content` or `/download` return `405 Method not allowed`).
4. **Ownership & Tombstone Gate (`F-L03`, `F-A03`, `F-A04-03`)**:
   - Load `row, err := docStore.GetDocument(r.Context(), docID)`.
   - If `ErrDocumentNotFound` OR `row.KBID != kb.ID` OR `row.DeletedAt != nil` OR `strings.EqualFold(row.Status, "deleted")` -> return **`404 KB_NOT_FOUND`** (`0` metadata disclosed, `0` bytes read from disk!).
5. **Metadata response (`GET /api/documents/{doc_id}`)**:
   - Reuse sanitized DTO fields (`id`, `doc_id`, `kb_id`, `name`, `ext`, `mime_type`, `size`, `sha256`, `version`, `status`, `delete_epoch`, `graph_status`, `vector_status`, `relative_path`, `updated_at`, `created_at`) — NEVER emit host filesystem paths (`DocumentStoragePath`, `original_path`, `trash_path`).
6. **Verified Anti-TOCTOU Byte Serving (`GET /api/documents/{doc_id}/content` & `/download`, `ADV-6A-03`)**:
   - Resolve physical path strictly via `resolveDocumentPhysicalPath(cfg, kb, row.RelativePath)`.
   - `os.Stat` file (must exist, not a directory, and `info.Size() <= maxDocumentReadBytes` where `maxDocumentReadBytes = 64 << 20`, matching upload multipart form cap).
   - Read file bytes into a verified in-memory slice (with `io.LimitReader(f, maxDocumentReadBytes+1)`), computing `actualSHA256` and `actualSize` **BEFORE calling `w.WriteHeader(http.StatusOK)` or writing any bytes to `w`**.
   - **Pre-header integrity gate**: Verify `actualSize == row.Size` AND (when `row.SHA256 != ""`) `actualSHA256 == strings.ToLower(row.SHA256)`. On mismatch or oversized/unreadable file -> fail closed **`503 DOCUMENT_INTEGRITY_ERROR` with `0` document bytes written to `w`** (completely closing hash-vs-stream disk mutation TOCTOU within bounded `<= 64 MiB` document size).
   - Write security headers and write verified slice:
     - `Cache-Control: no-store`
     - `X-Content-Type-Options: nosniff`
     - `X-Document-SHA256: <row.SHA256>`
     - `X-Document-Version: <row.Version>`
     - `Content-Type`: safe MIME (`mime.TypeByExtension` / `row.MimeType` or `application/octet-stream`)
     - `Content-Disposition`: `attachment; filename="<sanitized-basename>"` on `/download` (stripping `"`/`\r`/`\n`/`/`/`\`), `inline; filename="<sanitized-basename>"` on `/content`.

### 5.4 Python Data-Plane Tombstone Gate (`backend/services/document_registry.py`)

Update `backend/services/document_registry.py` (`get_document`, `get_documents`, `list_kb_documents`):
- Add active-row predicate `KnowledgeBaseDocument.deleted_at.is_(None), func.lower(KnowledgeBaseDocument.status) != "deleted"` by default (`include_deleted: bool = False`, default `False`).
- Tombstoned documents immediately become invisible to `DocumentGraphService.build_graph`, worker `clear_kb` active listings, and any Python data-plane capability reading `document_registry` (`F-L03-01`..`02`).

---

## 6. Preserved Invariants & Compatibility Guardrails

Stage 6 Step 6B MUST preserve all prior Stage 2–5 contracts and invariants:
1. **Stage 2–5 Frozen Files (9 files)**: `go-backend/internal/adminstore/{config_offline_reader.go, config_authz_facts.go, retrieval_mode_cas.go, client_test.go, configs.go, rbac_seed.go}`, `go-backend/internal/httpserver/{admin_identity_contract_test.go, retrieval_mode_input.go}`, and `frontend/tests/identity-client-offline.test.cjs` MUST keep byte-for-byte identical SHA-256 checksums.
2. **Stage 5 Python Internal Route Inventory**: Exact 7 `/api/internal/*` paths in `check_python_internal_route_inventory_unit.py` remain unchanged (zero unauthenticated or public Python document routes).
3. **AST DB Isolation Compliance (`ADV-6A-04`)**: Every new Python migration/test script (`check_migrate_document_upload_staging_rollback_unit.py`, etc.) MUST pass `check_migration_cleanup_guards.py` AST rules (`GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL`, `!= "sqlite"` dialect fail-closed gate if an engine is constructed).
4. **M5 Raw SQL & P6 Parity**: `delete_epoch` (`server_default=text("0")`, 0 secondary indexes, no table-level `CheckConstraint` in `models.py`) and `deleted_at` (`NULL`, 0 secondary indexes) keep `m5_wave3_handoff_driver.py`, `m5a_backfill_driver.py`, `b0_reindex_chunks_driver.py`, and `check_m5_build_graph_revision.py` passing without edits.
5. **Existing Go Document Route Compatibility**: `TestOrchestratorDocumentsRoutes` (`orchestrator_handlers_test.go:364-505`), `TestOrchestratorUploadRoute` (`orchestrator_handlers_test.go:508`), and `auth_version_http_test.go:442` remain green.

---

## 7. Verification Oracles (`OV6-01`..`OV6-10`)

Every oracle below MUST pass inside isolated Stage 6 worktree (`$WT6`) against offline tests AND disposable `postgres:16-alpine` + compiled `-race` Go gateway (with zero edits to `$WT3`/`$WT4`/`$WT5`/main repo):

| Oracle | Fixture / Clause | Concrete Test Procedure | Pass Criteria |
|---|---|---|---|
| `OV6-01` | §2.4 Migration & Rollback (`PG16` + `SQLite`) | Run `check_migrate_document_upload_staging_rollback_unit.py` (SQLite, including `Base.metadata.create_all` bootstrap + SQLite `DROP COLUMN`), `run_migration_rollback_smoke.py` (`11/11`), and full `--dry-run` / `migrate` / idempotent / `CHECK` negative (`state='bad'`, `state_epoch=0`, `delete_epoch=-1`) / partial unique index (`uq_doc_upload_staging_kb_idem_bound`) / 0-index check / `rollback` / re-`migrate` on disposable `postgres:16-alpine`. | Exit `0`; both columns & `document_upload_stagings` cleanly dropped on rollback and restored on re-`migrate`; `uq_doc_upload_staging_kb_idem_bound` allows multiple `abandoned` rows and rejects duplicate `bound` rows. |
| `OV6-02` | `F-L01-01` (`N-045.01`) Staging & DB-Down Orphan Discovery | Upload through Go handler while PG staging/bind fails (`ADMIN_STORE_UNAVAILABLE`): verify `.staging/<staging_id>/payload.bin` + `manifest.json` remain intact with valid SHA-256 and **0 secrets/host paths**; run `ScanStagingManifests` with PG offline; run `ReconcileStagedOrphans` while PG still returns error -> `0` deletions; test positive default `gracePeriod` (`5m`) spares fresh in-flight manifests while `gracePeriod=0` / expired manifests collect unrecorded orphans (`document_upload_stagings` `staging_id` double-check only, even if an active doc shares `sha256`) and preserve `'bound'` staging digests. | Unbound orphan discovered with PG down, preserved on PG error (`delete=0`), collected deterministically after PG recovery; `manifest.json` secret-free; live-bound staging preserved. |
| `OV6-03` | `F-L02-01`..`03` & `BLOCKER-6A-02` Binding vs Cleaner & Exclusive File Creation | Real PG16 + `-race` Go tests: (a) Pause cleaner before `ClaimStagingForCollection` -> `BindStagedDocument` commits `'bound'` first -> cleaner `claimed=false`, `delete=0`; (b) `ClaimStagingForCollection` commits `'collectible'` first -> `BindStagedDocument` fails `409 STAGING_NOT_BINDABLE`, `0` `knowledge_base_documents` rows; (c) Concurrent same-filename different-SHA256 uploads (`H1 != H2`) produce distinct exclusive files (`alpha.txt` & `alpha_<stamp>_*.txt`) with zero silent overwrites, and injected TX failure removes ONLY caller's exclusively created target path without touching committed sibling files. | Zero dual-wins; zero active-file overwrites or sibling deletions on rollback. |
| `OV6-04` | `F-L02-04`..`06`, `F-API01` & `BLOCKER-6A-01` Idempotent Upload & Replay Auth | Against live `-race` Go + PG16: (a) Upload `S1` with `Idempotency-Key: K` + fingerprint `Q` -> bound `docID1`; (b) Sequential AND **barrier-synchronized concurrent** `(K, Q)` retries -> winner commits `docID1`, concurrent loser enters `BindStagedDocument`, serializes on `(kb_id, idempotency_key)` **before** `(kb_id, sha256)`, marks `S2` `'abandoned'`, and returns `200 OK` `{kb_id, uploaded:[docID1], skipped:[], idempotent_replay:true}` (`0` false `ErrDocumentDuplicate`, `COUNT(knowledge_base_documents)==1`); (c) Retry `(K, Q2)` -> `409 IDEMPOTENCY_CONFLICT`; (d) Revoke principal (`auth_version` bump) & retry `(K, Q)` -> `401 TOKEN_REVOKED`, `0` leaked metadata. | Deterministic sequential and concurrent replay (`1` live row), conflict rejection (`409`), revoked replay blocked (`401`), and zero orphan leakage. |
| `OV6-05` | §2.3 `uq_kb_document_content_version` Reconciliation | On PG16: (a) Active duplicate upload -> `ErrDocumentDuplicate`; (b) Tombstone `docID1` (`version=1, delete_epoch=1`), restore via `POST /api/documents/{docID1}/restore` -> updates in-place (`version=1, delete_epoch=1, status='uploaded', deleted_at=NULL`); (c) Tombstone `docID1` again (`delete_epoch=2`), then upload identical SHA-256 -> allocates `version=2` (`docID2`), coexisting cleanly with tombstoned `docID1` (`version=1`). | Zero `23505` constraint failures across restore and post-tombstone re-upload; monotonic `delete_epoch`. |
| `OV6-06` | `F-L03-01`..`02` & `ADV-6A-01` Tombstone-First Delete, Status Guard & Visibility | Against live `-race` Go + PG16: inject DB failure on `TombstoneDocument` -> assert `.trash` count `== 0`, active file untouched, Neo4j/vector cleanup calls `== 0`. Succeed `DELETE /api/documents/{docID}` -> verify PG `status='deleted', deleted_at IS NOT NULL, delete_epoch=1` + `admin_logs` `document_deleted` audit committed BEFORE file moves; repeated `DELETE` returns `200` idempotently without incrementing `delete_epoch`; `MarkDocumentStatus` on tombstoned row returns `ErrDocumentNotFound` (`0` status overwrite); `GET /api/documents`, `GET /api/documents/{docID}`, `/content`, `/download` immediately deny (`404 KB_NOT_FOUND`); Python `document_registry.{get_document,get_documents,list_kb_documents}` return empty. | Tombstone commits atomically with audit before external moves; stale status writes cannot mutate tombstones; all Go/Python active read paths immediately reject tombstoned docs. |
| `OV6-07` | `F-A04-01`..`04` & `ADV-6A-03` Authorized Metadata & Anti-TOCTOU Byte Gate | Against live `-race` Go + PG16 with KB-A (`B_SECRET` absent) and KB-B (`B_SECRET` bytes on disk): test `GET /api/documents/{docB}{,/content,/download}` with (a) no/revoked JWT (`401 TOKEN_REVOKED`), (b) spoofed `x-auth-user-id`/`X-Go-*` headers (`401`), (c) KB-A user requesting `kb_id=kb-b` (`403 KB_ACCESS_DENIED`), (d) KB-A user requesting `kb_id=kb-a` with `docB` ID (`404 KB_NOT_FOUND`), (e) authorized KB-B user requesting `/content` & `/download` (`200`, verified exact bytes buffered & hashed before headers, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `X-Document-SHA256`), (f) corrupt/size-mismatched file bytes on disk vs `row.SHA256`/`row.Size` (`503 DOCUMENT_INTEGRITY_ERROR`, **`0` response body bytes**). | Unauthorized/cross-KB/tombstoned/corrupt callers observe **`0` `B_SECRET` bytes**; valid authorized callers receive exact pre-verified bytes and headers. |
| `OV6-08` | §5.2 Restore Integrity, Collision & Tamper Rejection | Corrupt trash file bytes OR mismatch size for tombstoned `docID` and call `POST /api/documents/{docID}/restore` -> fails closed `503 DOCUMENT_INTEGRITY_ERROR`, tombstone remains `deleted` (`delete_epoch` unchanged); restore valid trash file -> succeeds (`status='uploaded'`, `delete_epoch` preserved, file SHA-256 verified, active reads re-enabled). | Tampered trash never restores; existing active files never overwritten; restore TX failures stay cleanly retryable. |
| `OV6-09` | §6 Regression & Boundary Parity | Run full `go test -race -count=1 ./...`, `run_migration_rollback_smoke.py` (`11/11`), `run_unified_boundary_guards.py` (all non-baseline guards PASS), Stage 6 AST isolation guard, `check_python_internal_route_inventory_unit.py`, and frontend `identity-client-offline` + `retrieval-mode-cas-offline` + `tsc`. | Zero regressions in `TestOrchestratorDocumentsRoutes`, `TestOrchestratorUploadRoute`, `auth_version_http_test.go:442`, or M5 drivers. |
| `OV6-10` | §6 Frozen-File Checksums & Hygiene | Verify all 9 Stage 2–5 frozen files in `$WT6` match `$WT5` SHA-256 identically; verify zero residual `gi045*`/`gi040*` containers, processes, `/tmp` leaks, or secrets in evidence logs. | `9/9` frozen hashes identical; clean workspace and container hygiene. |
