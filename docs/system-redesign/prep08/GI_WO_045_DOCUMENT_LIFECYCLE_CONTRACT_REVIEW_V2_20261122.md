# Stage 6 Step 6A.2 Pre-Code Contract Re-Review V2 (`GI-WO-045.01`..`045.03`)

- **Review Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Target Contract (Rev 2)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_20261122.md`
  - **Verified Bytes / Lines**: `55404` bytes (`402` lines)
  - **Verified SHA-256**: `6f5600d1ad5d1a24272fa42b4ec26fdf196c5956d5fdd543ed259f08276ec0fc`
- **Preserved V1 Review (Untouched)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_REVIEW_20261122.md` (`13117` bytes, SHA-256 `61ba2d16495a07f3df9920ad40d9defe8bcbb821545a3f1fe7b3a74fecc1163f`)
- **Baseline Worktree (`$WT5`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-03-delegation` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `88` status entries, untouched)
- **Final Verdict**: **`ACCEPT_GI_WO_045_CONTRACT_FOR_STAGE6B_IMPLEMENTATION`**

---

## 1. Blocker & Advisory Closure Verification

### 1.1 Blocking Findings Verified Closed

1. **`BLOCKER-6A-01` — CLOSED (`§4.3` Step 4.1–4.5, `§7 OV6-04`)**:
   - Inside `BindStagedDocument`'s single PG transaction, right after locking candidate staging row `S` (`FOR UPDATE`, `state == 'staged'`) in Step 4.1, Step 4.2 now acquires `pg_advisory_xact_lock(hashtext('doc_idem'), hashtext(kb_id || '|' || idempotency_key))` **strictly before** `(kb_id, sha256)` serialization (`pg_advisory_xact_lock(hashtext('doc_sha'), ...)` in Step 4.3, eliminating cyclic lock inversion via deterministic lock hierarchy `S -> doc_idem -> doc_sha`).
   - Step 4.2 re-queries `document_upload_stagings` for `(kb_id, idempotency_key, state='bound')`: if a concurrent winner `S1` committed first, candidate `S` transitions to `'abandoned'`, commits, and returns `200 OK` (`idempotent_replay: true`, `S1.BoundDocID`) on fingerprint match (`F-L02-04`) or `409 IDEMPOTENCY_CONFLICT` on mismatch (`F-L02-05`) without hitting a false `ErrDocumentDuplicate`.
   - Step 4.5 preserves `uq_doc_upload_staging_kb_idem_bound` (`SQLSTATE 23505`) rollback + winner-lookup recovery as DB-level enforcement, and `OV6-04` adds barrier-synchronized concurrent `(K, Q)` testing.

2. **`BLOCKER-6A-02` — CLOSED (`§4.3` Step 4.4–4.5, `§5.2` Step 5–6, `§7 OV6-03`/`OV6-08`)**:
   - Both upload (`§4.3` Step 4.4) and restore (`§5.2` Step 5) now materialize verified bytes into private staging temps (`.mat-<uuid>.tmp` / `.restore-<uuid>.tmp`), allocate target paths strictly exclusively via `os.Link` (or `O_CREATE|O_EXCL` fallback) while stepping `renameDocumentWithStamp` / `renameDocumentWithStampIndex` on `os.ErrExist`, persist the exclusively allocated `relative_path` in PostgreSQL inside the binding/restore transaction, and **never** overwrite an active target file via `os.Rename`.
   - Rollback cleanup (`os.Remove(exclusivelyCreatedTargetPath)` / `os.Remove(exclusivelyCreatedRestorePath)`) is explicitly gated on non-empty exclusive-creation ownership (`!= ""`), guaranteeing a rolled-back transaction cannot delete a sibling document's committed file.

### 1.2 Advisories Verified Incorporated

- **`ADV-6A-01` (`§5.1` item 1, `OV6-06`)**: `adminstore.Client.MarkDocumentStatus` rejects `status == "deleted"` outside `TombstoneDocument` (`ErrDocumentValidation`) and adds `AND deleted_at IS NULL AND LOWER(status) <> 'deleted'` (`ErrDocumentNotFound` on tombstones).
- **`ADV-6A-02` (`§3.2`, `OV6-02`)**: Defines positive production default `DocumentStagingGracePeriodDefault = 5 * time.Minute` (`<= 0` defaulted in production callers, `0` allowed for explicit tests) and limits `ErrStagingNotFound` double-check strictly to `document_upload_stagings` `'bound'` records matching `manifest.StagingID` (never blocking orphan cleanup on `knowledge_base_documents` `sha256` matches).
- **`ADV-6A-03` (`§4.2`, `§5.2`, `§5.3`, `OV6-04`, `OV6-07`, `OV6-08`)**: Specifies `{kb_id, uploaded, skipped, idempotent_replay}` response envelope + `WriteJSON` error matrix; verifies both `shaHex == row.SHA256` and `size == row.Size` on restore; enforces bounded `<= 64 MiB` (`maxDocumentReadBytes`) in-memory read + SHA-256/size verification prior to `w.WriteHeader(http.StatusOK)` on `/content` and `/download`.
- **`ADV-6A-04` (`§2.2`, `§2.4`, `§6`, `OV6-01`)**: Prohibits table-level `CheckConstraint` in `KnowledgeBaseDocument.__table_args__` (preserving SQLite `3.45.1` `DROP COLUMN` after `Base.metadata.create_all`), mandates `check_migration_cleanup_guards.py` AST isolation rules, and tests `Base.metadata.create_all` + SQLite `DROP COLUMN` in `OV6-01`.

### 1.3 Anchor Integrity Re-Verification

- Programmatic re-check against `docs/system-redesign/*` and frozen `$WT5` confirms **`27/27` §1.3 anchor rows exact match (`0` mismatches)**.
- Frozen `$WT5` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `88` status entries) and V1 review remain untouched.

---

## 2. Final Verdict

**`ACCEPT_GI_WO_045_CONTRACT_FOR_STAGE6B_IMPLEMENTATION`**

`GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_20261122.md` (Rev 2) is accepted for Stage 6 Step 6B implementation inside a new isolated detached worktree (`$WT6`) branched from frozen `$WT5`.
