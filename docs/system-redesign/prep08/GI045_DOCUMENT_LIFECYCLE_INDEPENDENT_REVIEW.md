# Stage 6 Step 6D — Independent Non-Author Post-Implementation Code, Test & Evidence Review (`GI-WO-045.01`..`045.03`)

- **Review Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, strictly read-only audit; zero source/test/worktree/author/QA/Docker/DB modifications)
- **Date**: 2026-11-22
- **Target Worktree (`$WT6`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi045-doc-lifecycle` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Prior Stage Worktree (`$WT5`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-03-delegation` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Final Verdict**: `ACCEPT_BOUNDED_STAGE6_045_DOC_LIFECYCLE`

---

## 1. Authoritative Inputs & Integrity / Hash Bindings Verified

All authoritative artifacts were verified read-only on `yuanhuan@10.200.37.122` with exact byte counts and SHA-256 digests:

| Artifact | Path | Bytes | Verified SHA-256 | Match |
| --- | --- | ---: | --- | --- |
| Contract Rev 2 | `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_20261122.md` | 55404 | `6f5600d1ad5d1a24272fa42b4ec26fdf196c5956d5fdd543ed259f08276ec0fc` | Exact (`402` lines) |
| Pre-Code Review V2 | `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_REVIEW_V2_20261122.md` | 5353 | `fea9dad0d80b91f0aacaaf839d4d3ab57ba1fbbc90c0a4ec786775dab3e360b1` | Exact (`ACCEPT_GI_WO_045_CONTRACT_FOR_STAGE6B_IMPLEMENTATION`) |
| Author Delivery | `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI045_DOCUMENT_LIFECYCLE_IMPLEMENTATION_DELIVERY.md` | 11387 | `ec5881474acd97f3f15620a42016e3d05419067682cd0f278aa84bd8d5ec5a0f` | Exact |
| Author Manifest | `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi045-author-evidence-20261122/MANIFEST.json` | 17583 | `193cf24bdd241a319432fc8c100195cac5c1df4f3d49ad52842f445d67041939` | Exact (`20` log/hygiene entries + `14` `stage6_files` verified `err=0`) |
| QA Report | `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI045_DOCUMENT_LIFECYCLE_INDEPENDENT_QA.md` | 15622 | `e38a52abbc21786555d666c7653d1d9d1e37caacb67307ead8bbab605c13875f` | Exact (`PASS_BOUNDED_STAGE6_045_DOC_LIFECYCLE`) |
| QA Manifest | `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi045-qa-evidence-20261122/QA_MANIFEST.json` | 2150 | `3fc0a09db6e0de95d3ba18d6af89ba8f5f4b0b67a78b3312cf180b36132e76c1` | Exact (`14/14` Stage 6 entries verified `err=0`) |

### 1.1 Stage 6 Delta (`$WT5` -> `$WT6`) & Frozen File Parity

Git status isolation across worktrees and main repo was independently verified:
- `$WT6`: `98` status entries (`$WT5` overlay + `14` Stage 6 files).
- `$WT5`: `88` status entries; `$WT4`: `52`; `$WT3`: `38`.
- Main repo: `MAIN_CODE_STATUS: []` (only pre-existing `M docs/ENTERPRISE_ROADMAP_CHECKLIST.md`, zero Stage 6 contamination).
- **Exact `$WT5` -> `$WT6` delta**: `7` added + `7` modified source/test files (`0` removals, `0` unmanifested changes):

| File | Delta vs `$WT5` | Bytes | Verified SHA-256 |
| --- | --- | ---: | --- |
| `backend/admin/migrate_document_upload_staging.py` | Added | 11178 | `d6930663cd05177823f0dff6790da6d05aef642ad1f57b8905846b9dbb9bc106` |
| `backend/admin/models.py` | Modified | 15771 | `9c28be6d224cc0eec56ff3f15132a3cbdfd8ded54f98b6c161ac23c223654995` |
| `backend/services/document_registry.py` | Modified | 7335 | `4a0ce240c69e85526125b24dd2744a317a1316a00e1d8ee19c2f533959fc6881` |
| `backend/tests/check_document_registry_tombstone_unit.py` | Added | 4705 | `9397a5897dae28b51b0591c542d9205dfe6bd62ca61cab9363f9dd1e810cdcad` |
| `backend/tests/check_migrate_document_upload_staging_rollback_unit.py` | Added | 13005 | `86f40b0ce7c14970bf939ecf2eef392a42d04e640d6be15fce9e2cba32297d98` |
| `backend/tests/run_migration_rollback_smoke.py` | Modified | 2829 | `c1f01588c39b8ae300ffc0994bf03c1c5acd672fcae453768febb6c24c1911b2` |
| `go-backend/internal/adminstore/document_registry.go` | Modified | 16069 | `8a5c69f99d4e6d3c89bfd1becd008bf8e3783e0b714ee0b07a8d534a7574bc70` |
| `go-backend/internal/adminstore/document_staging.go` | Added | 28484 | `3094269b93d83a5142d9b6b01053a628b8bb751aba3a64fe94384bd07a3224a9` |
| `go-backend/internal/httpserver/document_lifecycle_http_test.go` | Added | 35892 | `584f89c5be11cf62e2e3c3b9c41ed4432ecd9bd9cc7702b756f84de2e37de744` |
| `go-backend/internal/httpserver/document_lifecycle_l2_pg_test.go` | Added | 19049 | `3b25d64e1fe5130411ba8200ffe2bd90203dee30d3897c926d6ab123bb76a091` |
| `go-backend/internal/httpserver/document_scope_helpers.go` | Modified | 14460 | `1d3987bb625398e875298b6e753c3724ba2a4457ef093a8a75dc34b87796b023` |
| `go-backend/internal/httpserver/document_staging_fs.go` | Added | 20054 | `d3dab1f7734a7de8732c4f60e4b77471e8ad79fe16d402fbc14fd601bf6e4f14` |
| `go-backend/internal/httpserver/documents_native.go` | Modified | 73415 | `aa5c92a56bab9bf952f3404800312e9cfcb15e9c3352ab00fd620e2fa02addd8` |
| `go-backend/internal/httpserver/handlers.go` | Modified | 79687 | `9461c546ece92f76a75af8efb1eea51de801b5dec5fbdfb2e12366d79d103c82` |

- **Stage 2–4 Frozen Files Parity**: `9/9` checked (`$WT5 == $WT6` exact SHA-256 parity, `mismatches: []`), including `configs.go`, `config_offline_reader.go`, `config_authz_facts.go`, `retrieval_mode_cas.go`, `retrieval_mode_input.go`, `client_test.go`, `rbac_seed.go`, `admin_identity_contract_test.go`, `identity-client-offline.test.cjs`. Also verified `backend/tests/check_python_internal_route_inventory_unit.py` unchanged between `$WT5` and `$WT6`.

---

## 2. Independent Code Audit Against Contract Rev 2 (`GI-WO-045.01`..`045.03`)

### 2.1 Pre-Code Blockers & Advisories Verification

1. **`BLOCKER-6A-01` (Deadlock-Free Two-Lock Order in `BindStagedDocument`) — CLOSED**:
   - In `$WT6/go-backend/internal/adminstore/document_staging.go` (`BindStagedDocument`, lines `326–565`), the transaction locks staging row `S` `FOR UPDATE` (`358–367`), acquires the idempotency advisory lock `pg_advisory_xact_lock(hashtext('doc_idem'::text), hashtext(kbID + "|" + idemKey))` FIRST (`374`), queries/handles any `'bound'` winner (`375–417`), and only then acquires the content advisory lock `pg_advisory_xact_lock(hashtext('doc_sha'::text), ...)` (`421`).
   - Subsequent active `(kb_id, sha256)` check (`428–468`), target file materialization (`req.MaterializeTarget(ctx)`, `474–482`), and registry insert + staging transition to `'bound'` with `23505` rollback + `recoverIdempotentConflictOrReplay` (`496–565`) enforce serializable single-winner idempotent binding without SQL deadlocks.
2. **`BLOCKER-6A-02` (Exclusive Materialization & Caller-Scoped Rollback Cleanup) — CLOSED**:
   - In `$WT6/go-backend/internal/httpserver/document_staging_fs.go` (`materializeExclusiveDocumentFile`, line `382`), target placement attempts `os.Link` first with an exclusive `os.OpenFile(O_CREATE|O_EXCL|O_WRONLY)` fallback and bounded stamped filename collision retries, never truncating or overwriting existing siblings.
   - `createdTargetPath` is returned and unlinked on DB/TX failure strictly for the caller's newly created path in `BindStagedDocument` (`document_staging.go`), `saveUploadedDocument` (`documents_native.go:805–807`), and `buildNativeDocumentRestoreHandler` (`documents_native.go:1150–1152`, `1238–1240`), leaving sibling files intact.
3. **`ADV-6A-01` (`MarkDocumentStatus` Tombstone Protection) — CLOSED**:
   - `go-backend/internal/adminstore/document_registry.go` (`MarkDocumentStatus`) rejects status `"deleted"` (`ErrDocumentValidation`) and gates updates with `deleted_at IS NULL AND LOWER(status) <> 'deleted'`.
4. **`ADV-6A-02` & `ADV-6A-03` (Orphan Discovery & Production 5-Minute Grace Clamp) — CLOSED**:
   - `ReconcileStagedOrphans` (`document_staging_fs.go:250`) keys discovery off `document_upload_stagings` by `staging_id` only (`325–341`, never falsely sparing an unrecorded staging artifact when an active document shares `sha256`), fails closed on DB errors, and clamps `gracePeriod <= 0` to `5m` (`ReconcileStagedOrphansForTest` at `:266` allows `0` grace solely in tests).
5. **`ADV-6A-04` (SQLite ORM `create_all` Rollback Compatibility) — CLOSED**:
   - `backend/admin/models.py` adds `delete_epoch` (`BigInteger`, `nullable=False`, `default=0`, `server_default=text("0")`) and `deleted_at` (`DateTime(timezone=True)`, `nullable=True`) to `KnowledgeBaseDocument` without a SQLite-blocking `CheckConstraint`, while `backend/admin/migrate_document_upload_staging.py` applies `chk_kb_documents_delete_epoch_nonneg` cleanly on PostgreSQL and inline on SQLite migrations. `_test_orm_create_all_rollback_compatibility()` in `check_migrate_document_upload_staging_rollback_unit.py` verifies clean rollback on ORM-created SQLite DBs.

### 2.2 Vertical Slice Invariants (`OV6-01`..`OV6-07`)

- **`OV6-01`/`OV6-02` (Discoverable Staging & Fail-Closed Cleaner)**:
  - `WriteStagedUploadFile` (`document_staging_fs.go:86`) writes secret-free `StagingManifest` JSON (`ScanStagingManifests` `:203` discovers `.staging/*/manifest.json` offline without raw `Idempotency-Key`, JWTs, or host filesystem paths).
  - `ClaimStagingForCollection` and `CompleteStagingCollection` enforce DB-backed `state_epoch` mutual exclusion against `BindStagedDocument`.
- **`OV6-03`/`OV6-04` (Auth-First Idempotent Upload)**:
  - Upload checks `guard.allowRequest(w, r, "kb:write")` BEFORE reading/staging/idempotency lookup; `auth_version` revocation returns `401 TOKEN_REVOKED` with zero leaked `doc_id`/metadata. Same-key same-fingerprint returns `200 idempotent_replay=true`; same-key different-fingerprint returns `409 IDEMPOTENCY_CONFLICT`; distinct-key identical active content returns `409 DOCUMENT_DUPLICATE`.
- **`OV6-05`/`OV6-06` (Tombstone-First Delete, Python Data-Plane Hiding, Versioned Restore & Re-Upload)**:
  - `buildNativeDocumentDeleteHandler` (`documents_native.go:828`) and `buildNativeDocumentsClearHandler` (`documents_native.go:973`) commit `TombstoneDocument` (`deleted_at = NOW(), delete_epoch = delete_epoch + 1`, plus `document_deleted` audit in the same TX) BEFORE moving physical files to `.trash` (recording `DeleteEpoch` in trash metadata) or calling graph/vector cleanup. Repeated soft-delete is idempotent (`already_deleted: true`).
  - `ListDocumentsByKB` (`document_registry.go`) and Python `backend/services/document_registry.py` (`get_document`, `get_documents`, `list_kb_documents`) exclude `deleted_at IS NOT NULL OR LOWER(status) = 'deleted'` by default (`include_deleted=False`).
  - `buildNativeDocumentRestoreHandler` (`documents_native.go:1044`) validates tombstoned status (`409 DOCUMENT_NOT_DELETED`), verifies trash file `size` + `sha256` (`503 DOCUMENT_INTEGRITY_ERROR` on mismatch), materializes exclusively, invokes `RestoreTombstonedDocument` (preserving `version` and `delete_epoch`, auditing `document_restored`), and unlinks `.trash` files only after TX commit. Re-uploading identical bytes after tombstone increments `version = maxVer + 1`.
- **`OV6-07` (Authorized Zero-Byte Anti-TOCTOU Read Gate)**:
  - `buildNativeDocumentReadHandler` (`documents_native.go:245`) enforces `guard.allowRequest(w, r, "kb:read")` (`:257`), `resolveAuthorizedKBForRequest` (`:265`), `404 KB_NOT_FOUND` on tombstoned or cross-KB document IDs (`:277`), and `readVerifiedDocumentBytes` (`document_staging_fs.go:528`), which rejects symlinks (`Lstat` + `EvalSymlinks`), bounds buffer reads to `64 MiB`, and verifies `size` + `sha256` BEFORE writing HTTP headers (`Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `X-Document-SHA256`, `X-Document-Version`), returning `503 DOCUMENT_INTEGRITY_ERROR` with `0` leaked bytes on corruption.

### 2.3 Security & Identity Hygiene Audit

- Static scan across all `14` Stage 6 files, Author delivery/manifest, and QA report/manifest found `0` `/root` path impersonations or secret leaks.
- `document_lifecycle_http_test.go` contains `0` `t.Skip`/`TODO`/`FIXME` statements. `document_lifecycle_l2_pg_test.go` contains only the standard real-PG DSN environment guard (`TestDocumentLifecycleL2RealPG`), which executed and passed in real-PG QA (`qa-l2-real-pg-all4.log`).

---

## 3. Independent Verification of QA Evidence (`gi045-qa-evidence-20261122`)

All raw QA logs and JSON proof artifacts in `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi045-qa-evidence-20261122` were inspected directly and match `GI045_DOCUMENT_LIFECYCLE_INDEPENDENT_QA.md`:

1. **`qa-go-test-race-offline.log` (`190559` B, `2916` lines)**: `0` failures (`fails: 0`), all `8` Go packages with tests pass under `-race` (`adminstore 3.242s`, `config 1.028s`, `contract 1.025s`, `graph 1.024s`, `httpserver 13.254s`, `orchestrator 1.106s`, `proxy 1.023s`, `scope 1.042s`). Exactly `16` PG-gated tests skipped in offline `-race`: the `4` Stage 2–6 L2 suites (`TestAuthVersionL2RealPG`, `TestDocumentLifecycleL2RealPG`, `TestInternalDelegationL2RealPG`, `TestRetrievalModeL2RealPG`) plus `12` pre-existing `TestP6*` PG-gated tests.
2. **`qa-l2-real-pg-all4.log` (`2085` B)**: All `4` real-PG16 L2 suites ran unskipped and passed (`TestAuthVersionL2RealPG` 7/7 subtests `23.02s`, `TestDocumentLifecycleL2RealPG` `3.37s`, `TestInternalDelegationL2RealPG` `0.20s`, `TestRetrievalModeL2RealPG` 2/2 subtests `0.30s`; total `27.922s`).
3. **`qa-pg16-migrations-cycle.log` (`16161` B)**: Full PG16 lifecycle (`dry-run` -> `migrate` -> idempotent `migrate` -> `rollback --dry-run` -> `rollback` -> idempotent `rollback` -> re-`migrate`) across `migrate_add_auth_version.py`, `migrate_add_job_auth_version.py`, and `migrate_document_upload_staging.py`, plus `CHECK_0_TOMBSTONE_INDEXES_OK` (`kb_doc_indexes=2`), negative `CHECK` rejections (`23514`), partial unique index `uq_doc_upload_staging_kb_idem_bound` multi-abandoned + single-bound (`23505`), ending `QA_PG16_MIGRATIONS_CYCLE_OK`.
4. **`qa-python-stage6-ast-selfcheck.log` (`75` B)**: `STAGE6_PY_AST_SELFCHECK files=6 test_files=3 db_findings=0 real_findings=0`.
5. **`qa-python-offline-units-and-smoke.log` (`32869` B)**: All passed `EXIT=0` (`run_migration_rollback_smoke.py` `total=11 failed=0`, `check_document_registry_tombstone_unit.py`, `check_kb_migrations_smoke.py`, `check_internal_delegation_unit.py`, `check_python_internal_route_inventory_unit.py`, `check_m5_build_graph_revision.py` `23/23`, `check_m5_wave3_handoff.py`).
6. **`qa-python-unified-boundary-guards.log` (`76488` B) & `qa-main-head-migration-cleanup-guard.log` (`1506` B)**: `29/30` boundary suites passed (`SUMMARY total=30 failed=1`, with `vector_write_contract` passing `72/72` and pre-existing `SKIP C26`); the single failure (`CASE migration_cleanup`) is proven identical to untouched main `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` (`check_test_stack_reindex.py` & `check_test_stack_services.py` verified byte-identical between main HEAD and `$WT6`).
7. **`qa-frontend-offline-and-tsc.log` (`4996` B)**: `identity-client-offline.test.cjs` (`11/11`), `retrieval-mode-cas-offline.test.cjs` (`5/5`), and `tsc --noEmit` (`tsconfig.json`, `tsconfig.app.json`, `tsconfig.node.json`) all exited `0`.
8. **`qa-live-doc-lifecycle-probes.json` (`3240` B), `qa-go-gateway.stdout` (`9575` B), `qa-go-gateway.stderr` (`0` B)**: All `6` live gateway + PG16 (`port 45199` / Go `54013`) probes `Q1..Q6` passed cleanly with zero stderr errors (`Q1` outage discovery & 5m grace reconcile; `Q2` cleaner-vs-bind mutual exclusion; `Q3` 6-way concurrent `(K, Q)` idempotency (`1` fresh / `5` replay / single `doc_id`) + `409 IDEMPOTENCY_CONFLICT` + `401 TOKEN_REVOKED`; `Q4` concurrent same-filename non-clobbering; `Q5` tombstone delete, Python data-plane invisibility `6/6`, v2 re-upload, corrupt trash `503 DOCUMENT_INTEGRITY_ERROR`, valid restore preserving `delete_epoch=1`; `Q6` cross-KB `403`/`404`, revoked `401`, anti-TOCTOU headers, tampered disk `503` with `zero_secret_bytes_leaked: true`).
9. **`qa-host-preflight.json` & `qa-cleanup-proof.json`**: Clean preflight and teardown (`docker_ps_filter_gi04: []`, `lingering_processes: []`, `tmp_gi045_leftovers: []`, `gateway_stderr_bytes: 0`, `race_warnings_found: []`, `secret_scan_hits: []`, `14/14` Stage 6 hashes and `9/9` frozen hashes re-verified post-QA).

---

## 4. Explicit Bounded Scope & Non-Blocking Residual Observations

1. **Live Gateway Probe Boundaries**: QA live Go gateway probes ran against an ephemeral PG16 database and local document storage without live Neo4j/Milvus containers (`purge_graph=false` or best-effort vector cleanup endpoint unreachable); graph/vector side behaviors are covered via Go unit/L2 tests (`countingGraphService`, `stubGraphService`) and Python unit tests (`check_document_registry_tombstone_unit.py`, `check_internal_delegation_unit.py`, `check_m5_*`).
2. **Pre-Existing Baseline Skips / Failure Outside Stage 6 Scope**: Offline `go test -race ./...` skips `12` pre-existing `TestP6*` PG-gated tests (beyond the `4` L2 PG suites verified in `qa-l2-real-pg-all4.log`), `run_unified_boundary_guards` hits the pre-existing `migration_cleanup` failure on `check_test_stack_reindex.py`/`check_test_stack_services.py` on main `HEAD`, and `vector_write_contract` logs pre-existing `[SKIP] C26`. None are caused by or regressed by Stage 6.

---

## 5. Final Verdict

`ACCEPT_BOUNDED_STAGE6_045_DOC_LIFECYCLE`

All Stage 6 (`GI-WO-045.01`..`045.03`) implementation files, migrations, unit tests, PG16 L2 concurrency tests, live Go gateway probes, frozen-file parity checks, and teardown hygiene meet Contract Rev 2 and pre-code review requirements with zero Stage 6 blockers or unverified gaps inside the bounded scope.
