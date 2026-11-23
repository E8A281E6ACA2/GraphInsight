# Stage 6 Step 6A Pre-Code Non-Author Contract Review (`GI-WO-045.01`..`045.03`)

- **Review Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Target Contract**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_20261122.md`
  - **Verified Bytes / Lines**: `50084` bytes (`381` lines)
  - **Verified SHA-256**: `dcc6dffeafa74adf6c0fdeb27d6b08ff8b1adfb2452e68c67a8e179e1d42dd3f`
- **Baseline Worktree (`$WT5`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-03-delegation` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, untouched)
- **Verdict**: **`CHANGES_REQUIRED`**

---

## 1. Anchor Integrity & Baseline Verification Summary

Programmatic SHA-256 and byte-count verification against `docs/system-redesign/*` and frozen `$WT5` confirmed **`27/27` anchor rows exact match (`0` mismatches)**:
- Spec anchors verified: `LIFECYCLE_AUDIT_CONTRACT.md` (`7622` B), `API_DATA_CONTRACT.md` (`82781` B), `NEW_TASKS.json` (`124531` B), `FAILURE_FIXTURES.json` (`477326` B).
- Code & test anchors verified: all `23` `$WT5` Go and Python files listed in §1.3 match exact disk bytes and SHA-256 checksums.

### What Passed Pre-Code Contract Review
1. **Schema & M5 Compatibility (§2)**:
   - `document_upload_stagings` schema and partial unique index `uq_doc_upload_staging_kb_idem_bound` on `(kb_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND state = 'bound'` are natively supported by both PostgreSQL 16 and SQLite `3.45.1`.
   - Adding unindexed (`0` secondary indexes) `delete_epoch` (`BIGINT NOT NULL DEFAULT 0`, `CHECK >= 0`) and `deleted_at` (`NULL`) on `knowledge_base_documents` preserves SQLite `DROP COLUMN` reversibility and keeps M5 raw SQL `INSERT` drivers (`m5_wave3_handoff_driver.py:84`, `m5a_backfill_driver.py:124`, `b0_reindex_chunks_driver.py:113`, `check_m5_build_graph_revision.py:280`) compatible without edits.
   - `uq_kb_document_content_version` (`(kb_id, sha256, version)`) reconciliation covers active duplicates (`ErrDocumentDuplicate`), in-place tombstone restore (preserving `version` and monotonically preserving `delete_epoch`), and post-tombstone re-upload (`MAX(version) + 1`).
   - Preserving the 6-method `adminDocumentStore` interface (`document_scope_helpers.go:17-24`) behind an optional `adminDocumentLifecycleStore` extension protects existing mocks (`fakeAdminDocumentStore` in `orchestrator_handlers_test.go:55-109`).
2. **`GI-WO-045.01` Staging & Fail-Closed Reconciliation (§3)**:
   - `.staging/<staging_id>/{payload.bin, manifest.json}` atomic tmp+fsync+rename write, zero-secret `manifest.json` schema (no raw `Idempotency-Key`, JWTs, or host absolute paths), PG-down survivability (`F-L01-01`), PG-offline `ScanStagingManifests`, fail-closed abort (`0` deletions) on DB errors, and `'bound'` protection + atomic `ClaimStagingForCollection` (`F-L02-01`..`03`) are sound (with minor precision advisory `ADV-6A-02` below).
3. **Authorization & Tombstone-First Gate (§4.2, §5)**:
   - Authorization-before-replay (`guard.allowRequest` + `resolveAuthorizedKBForRequest` before multipart parsing or `document_upload_stagings` lookup) cleanly closes `F-L02-06`.
   - Tombstone-first `DELETE` (PG `TombstoneDocument` + `admin_logs` audit in same TX before `.trash`/Neo4j/vector moves), idempotent repeated `DELETE` without incrementing `delete_epoch`, `ListDocumentsByKB` active filtering, Python `document_registry.{get_document, get_documents, list_kb_documents}` tombstone filtering, and the `GET /api/documents/{doc_id}{,/content,/download}` evaluation gate (`guard.allowRequest` -> `resolveAuthorizedKBForRequest` -> `404 KB_NOT_FOUND` on cross-KB/tombstone -> `503 DOCUMENT_INTEGRITY_ERROR` with `0` bytes on SHA-256/size mismatch) satisfy `F-L03`, `F-A03`, `F-A04`, and `auth_version_http_test.go:442`.
4. **Honest Scope & Oracles (§1.2, §6–§7)**:
   - §1.2 cleanly places `F-L04` multi-leg GC ledger/`full_purged`, `F-L05` distributed restore-hold supervisor, S3 adapters, `GI-WO-050.03`..`050.07`, `GI-WO-060.05` SSE cutoff, and live Neo4j/Milvus/LLM vendor proofs inside `NOT_PROVED`.

---

## 2. Blocking Findings (Must Fix Before Stage 6B Implementation)

### `BLOCKER-6A-01`: `BindStagedDocument` Transaction Order Breaks Concurrent Identical `(K, Q)` Idempotency Replay (§4.3 Step 4a vs `F-L02-04` & `OV6-04`)

- **Affected Clauses**: Contract §4.3 Step 4a (lines 260–274) and §7 `OV6-04` (line 375).
- **Root Cause**:
  In §4.3 Step 4a, `BindStagedDocument` instructs the transaction to:
  1. Lock candidate staging `S` (`FOR UPDATE`, `state == 'staged'`);
  2. Immediately check `knowledge_base_documents` for active `(kb_id, sha256)` rows (serialized via `pg_advisory_xact_lock` on `(kb_id, sha256)`) and fail with `ErrDocumentDuplicate` if any active row exists;
  3. Only *after* inserting into `knowledge_base_documents`, update `document_upload_stagings` to `state = 'bound'` and rely on `uq_doc_upload_staging_kb_idem_bound` (`SQLSTATE 23505`) to detect a concurrent idempotent winner.
- **Concrete Failure Under Concurrent `(K, Q)` Race (`OV6-04`)**:
  Suppose Request 1 (`S1`) and Request 2 (`S2`) arrive concurrently with the same `(kb_id, Idempotency-Key: K, request_fingerprint: Q)` (`sha256 = H1`). Neither observes a committed `'bound'` row during pre-check Step 3, so both reach `BindStagedDocument`:
  1. Request 1 acquires `pg_advisory_xact_lock(kb_id, H1)`, inserts `docID1`, binds `S1`, writes the target file, and commits.
  2. Request 2 unblocks on `pg_advisory_xact_lock(kb_id, H1)` and executes Step 4a's `(kb_id, sha256)` check **before** checking `(kb_id, idempotency_key)` `'bound'` or updating `document_upload_stagings`.
  3. Request 2 sees Request 1's active `docID1` (`H1`), marks `S2` `'abandoned'`, and returns **`ErrDocumentDuplicate` (`409`)** instead of hitting `23505` / returning **`200 OK` (`idempotent_replay: true`, `docID1`)**!
- **Required Contract Revision**:
  Inside `BindStagedDocument`, **immediately after locking `S` (`FOR UPDATE`) and BEFORE checking active `(kb_id, sha256)` duplicates**:
  - When `req.IdempotencyKey != ""`, serialize on `(kb_id, idempotency_key)` (acquiring any per-key advisory lock consistently *before* `(kb_id, sha256)` to avoid lock-order deadlocks) and query `document_upload_stagings WHERE kb_id = $1 AND idempotency_key = $2 AND state = 'bound' LIMIT 1`:
    - If a `'bound'` winner `S1` exists, mark `S` `'abandoned'` and return replay (`200`, `idempotent_replay: true` on matching `request_fingerprint`) or `ErrIdempotencyConflict` (`409 IDEMPOTENCY_CONFLICT` on fingerprint mismatch), **bypassing** the `(kb_id, sha256)` active-duplicate error against `S1`'s own committed document.
  - Keep `uq_doc_upload_staging_kb_idem_bound` (`SQLSTATE 23505`) rollback + winner lookup as DB-level enforcement.

### `BLOCKER-6A-02`: Non-Exclusive Target Materialization Allows Silent Active-File Overwrite & Rollback Deletion of Another Document's Bytes (§4.3 Step 4b & §5.2 Step 5–6)

- **Affected Clauses**: Contract §4.3 Step 4b (lines 269–274), §5.2 Step 5–6 (lines 312–313), and current `documents_native.go:432-445, 605-609`.
- **Root Cause**:
  1. Target filenames (`finalName` / `targetPath`) are currently chosen via unsynchronized `os.Stat(target)` before creation (`documents_native.go:432-445`), and §4.3 Step 4a only locks `(kb_id, sha256)` in PG.
  2. §4.3 Step 4b copies `payload.bin` -> `<targetPath>.tmp` and executes `os.Rename("<targetPath>.tmp", targetPath)` before `tx.Commit()`, with rollback handler `os.Remove(targetPath)`.
- **Concrete Failure Under Concurrent Different-Content Same-Name Uploads or Concurrent Restore**:
  - Suppose Thread 1 uploads `alpha.txt` (`sha256 = H1`) and Thread 2 concurrently uploads `alpha.txt` (`sha256 = H2 != H1`) to the same KB (no `Idempotency-Key`, or two distinct `Idempotency-Key`s).
  - Because `H1 != H2`, PG locks on `(kb_id, sha256)` do **not** serialize Thread 1 and Thread 2. Both see `os.Stat("<kb_doc_root>/alpha.txt")` = NotExist and both bind `relative_path = "alpha.txt"`.
  - Thread 2's `os.Rename(tmp, targetPath)` **silently overwrites** Thread 1's active `alpha.txt` bytes on disk with `H2`, permanently breaking `doc1`'s `sha256` integrity (`503 DOCUMENT_INTEGRITY_ERROR` on `GET /api/documents/{doc1}/content`)!
  - Worse, if Thread 2 fails `tx.Commit()` (or hits `23505`) and runs `os.Remove(targetPath)`, it **deletes Thread 1's committed file**!
  - Similarly, `POST /api/documents/{doc_id}/restore` (`documents_native.go:605-609`) uses non-exclusive `os.Stat` without an `idx` collision loop or exclusive link/create, risking collision with concurrent uploads/restores.
- **Required Contract Revision**:
  - Require **exclusive target creation** (never `os.Rename` over an existing file) using `os.Link(verifiedTmpPath, targetPath)` or `os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)` (stepping `renameDocumentWithStamp` / `renameDocumentWithStampIndex` when `errors.Is(err, os.ErrExist)`), and ensure the **exact** exclusively allocated `finalName` is recorded in `knowledge_base_documents.relative_path` inside the binding/restore transaction before commit.
  - Ensure rollback/failure cleanup (`os.Remove(targetPath)`) executes **only if** the current attempt exclusively created `targetPath`, so a failed or rolled-back upload/restore can never remove another committed document's file.
  - Note also on `POST /api/documents/{doc_id}/restore`: align `relative_path` collision handling with the `stamp + idx` loop (preserving `meta.RelativePath` relative directory when valid, or validated basename).

---

## 3. Non-Blocking Advisories (Incorporate During Contract Revision / Step 6B)

1. **`ADV-6A-01` (Stale `MarkDocumentStatus` Tombstone Guard)**: Guard `adminstore.Client.MarkDocumentStatus` (`document_registry.go:320-369`) with `AND deleted_at IS NULL AND LOWER(status) <> 'deleted'` (returning `ErrDocumentNotFound` on tombstoned rows and rejecting non-tombstone `status = 'deleted'` mutations outside `TombstoneDocument`) so stale callers cannot overwrite tombstone state (`F-L03`).
2. **`ADV-6A-02` (`ReconcileStagedOrphans` Unrecorded-Orphan Double Check & Production Grace Period)**: In §3.2 (lines 187–189), clarify that the double-check on `ErrStagingNotFound` queries `document_upload_stagings` for a `'bound'` row matching **`staging_id`** (not `knowledge_base_documents` by `(kb_id, sha256)` alone, because an orphan staging directory created during a failed duplicate-content upload legitimately matches an *older* document's `sha256` and still needs cleanup). Also specify a strictly positive default production `gracePeriod` (e.g., `5 * time.Minute`) so in-flight uploads between `manifest.json` write and `CreateDocumentStaging` commit are never collected unless a test explicitly passes `gracePeriod = 0`.
3. **`ADV-6A-03` (DTO, Restore Size Parity & Anti-TOCTOU Read Integrity)**:
   - Keep `POST /api/documents/upload` `200 OK` replay payload backwards-compatible (`{kb_id, uploaded: [...], skipped: [], idempotent_replay: true}`), while ensuring `Idempotency-Key` failures (`409 IDEMPOTENCY_CONFLICT`, `409 STAGING_NOT_BINDABLE`, `409 DOCUMENT_DUPLICATE`, `503 ADMIN_STORE_UNAVAILABLE`) return `WriteJSON` error responses (`data.error_code`).
   - In §5.2 Step 4 (restore integrity check), check **both** `shaHex == strings.ToLower(row.SHA256)` **and** `size == row.Size` (matching §5.3 Step 6), and record `delete_epoch` in `.trash/*.meta.json` (and `GET /api/documents/deleted` items if helpful) without exposing host paths.
   - In §5.3 Step 6 (`/content` and `/download`), avoid hash-vs-send TOCTOU by reading/verifying into a bounded buffer (up to upload limit `64 MiB`) or verified single-pass spool before `w.WriteHeader(http.StatusOK)`.
4. **`ADV-6A-04` (SQLite `DROP COLUMN` vs Table-Level `CheckConstraint` & AST Isolation Rules)**: In `backend/admin/models.py`, avoid adding a table-level `CheckConstraint` in `KnowledgeBaseDocument.__table_args__` that could interfere with SQLite `3.45.1` `ALTER TABLE knowledge_base_documents DROP COLUMN delete_epoch` on DBs bootstrapped via `Base.metadata.create_all`; use inline column constraint on SQLite DDL + named `ALTER TABLE ... ADD CONSTRAINT` on PG (matching `migrate_add_job_auth_version.py` & `migrate_add_auth_version.py`), and ensure `check_migrate_document_upload_staging_rollback_unit.py` satisfies `check_migration_cleanup_guards.py` (`GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL`, `!= "sqlite"` gate if SQLAlchemy engine is used).

---

## 4. Verdict

**`CHANGES_REQUIRED`**

Revise `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_20261122.md` to resolve **`BLOCKER-6A-01`** and **`BLOCKER-6A-02`** (and incorporate **`ADV-6A-01`**..**`ADV-6A-04`** as appropriate), then re-submit for Stage 6 Step 6A.2 V2 contract re-review prior to Stage 6B implementation.
