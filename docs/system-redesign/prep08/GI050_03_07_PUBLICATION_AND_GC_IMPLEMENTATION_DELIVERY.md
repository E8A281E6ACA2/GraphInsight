# Stage 8 Step 8B Implementation Delivery — `GI-WO-050.03`..`GI-WO-050.07`

- **Role / Operator**: Author (`gi_operator`, `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Accepted Contract V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_V2_20261122.md` (`29618` B, SHA-256 `4a9d8aab8e0b087824192e3196308b46b8e58cdfc643cfdfcb00b08946f37ced`)
- **Accepted Contract Review V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_REVIEW_V2_20261122.md` (`7412` B, SHA-256 `bc17bfb9770b7e404fb97b9766885d436801493c52fd64e698e65d7d87072c0b`, verdict `ACCEPT_GI_WO_050_03_07_CONTRACT_FOR_STAGE8B_IMPLEMENTATION`)
- **Isolated Detached Worktree (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (base `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, overlay from `$WT7`)
- **Evidence Directory (`$EVID`)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-03-07-author-evidence-20261122/` ([`MANIFEST.json`](/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-03-07-author-evidence-20261122/MANIFEST.json))
- **Timestamp (UTC)**: `2026-11-22T16:24:57Z`

---

## 1. Stage 8 Code & Test Deliverables (`$WT8`, `13` Files)

| File | Change | Bytes | SHA-256 |
|---|---|---:|---|
| `backend/admin/models.py` | modified | 24027 | `ec536e5d48e9cb63074360a3485ac8e71eeadf23b96d955c4872e5ca5e80cc81` |
| `backend/admin/migrate_publication_and_gc.py` | added | 15060 | `bcf21bccae54e9c31c93c658c29d343e0c11f4a2b5255830ea2c1430c8da85b2` |
| `backend/services/chunk_revision_lifecycle.py` | modified | 12058 | `56cbfc0ba8a6e8b6a4b4930f7cb084284efa3fbcdd53747ce3e08191bfee3230` |
| `backend/services/publication_service.py` | added | 54904 | `eb7a9ae6edb6fc0af923affe2efb2e7d81e65dd1d045c36c35e98bfd8c1c3e99` |
| `backend/tests/check_migrate_publication_and_gc_rollback_unit.py` | added | 11837 | `c8a996a43410f7a5084b821de0b434be9ebef8293d8985e829757b3a489f2ecf` |
| `backend/tests/run_migration_rollback_smoke.py` | modified | 3033 | `3ef4d6642048b7dd96b7a5d7e140ffb1b437380d5f2e9fc2dcdb7f68f28e442e` |
| `backend/tests/check_publication_and_gc_unit.py` | added | 27063 | `c5d4923f54c216b1be32a632c2fa03cbd1197bc85e36b90d892362c835f93e2e` |
| `go-backend/internal/adminstore/publication.go` | added | 16391 | `935cb45bb28fa539d5379c8272a6575d1424caa629bf9e93a2c90b0dfd5edd5e` |
| `go-backend/internal/adminstore/publication_test.go` | added | 924 | `9cf4751b58d6e21710391ffff29cc127aefad854ee358f7f64c4f392c9997e17` |
| `go-backend/internal/httpserver/publication_native.go` | added | 3368 | `d22a6fe73a3c58676fef7eafac67779d0c2d4411a8acd441f44b71b8d06aa126` |
| `go-backend/internal/httpserver/publication_native_test.go` | added | 9203 | `7315f4bda65593a71bd3fa47ea646f198caefd9581eb5f8a8edb579af35e0b34` |
| `go-backend/internal/httpserver/handlers.go` | modified | 79885 | `db0de85e959a1fb141316ee994f266a04ef4a97c06c3e98cecf657debbe56dfb` |
| `go-backend/internal/httpserver/publication_l2_realpg_test.go` | added | 13383 | `b46f2e39e22faa19e41a0a49a799eb5db4751c8d0d928bdb7fdfa3ec1835a1c2` |

---

## 2. Implemented Capabilities & Review V2 Guardrail Adherence

1. **Additive Schema & Child-Before-Parent Reversible Migration (`backend/admin/models.py`, `backend/admin/migrate_publication_and_gc.py`)**:
   - Added `DocumentPublication`, `PublicationManifest` (including nullable `staging_id`), `PublicationReaderPin`, and `PublicationGCLedger` with zero ORM `CheckConstraint` declarations, portable `server_default=func.now()` / `text(...)`, and dual `postgresql_where`/`sqlite_where` on partial unique index `uq_pub_manifest_kb_doc_idem`.
   - Zero changes to `admin_jobs`, `knowledge_base_documents`, `document_upload_stagings`, or `chunk_revisions` columns/indexes (`m5a_schema_check.py chunk_revisions` passes on PG16).
   - `--action rollback` drops indexes first and drops child tables strictly before parent (`publication_gc_ledger` -> `publication_reader_pins` -> `document_publications` -> `publication_manifests`).

2. **Canonical Cross-Runtime Digest & Fenced Publication (`NOTE-8A-V2-01`)**:
   - `compute_revision_digest` in Python (`services/publication_service.py`) and `ComputeRevisionDigest` in Go (`internal/adminstore/publication.go`) both sort `(chunk_id, content_revision)` in memory in UTF-8 byte order (`key=lambda item: item[0].encode("utf-8")` / `sort.Slice`) and return `""` when empty.
   - `write_revisions_on_connection` added inside `backend/services/chunk_revision_lifecycle.py` with explicit string coercion for `source_version` (`write_revisions_for_build_graph` unchanged); `write_revisions_fenced` acquires `§P1a` locks (`admin_users` -> `admin_jobs` -> `admin_job_targets` -> `knowledge_base_documents`) and uses `.populate_existing().with_for_update()` on PG16.
   - `stage_publication_manifest`, `record_readability_receipt` (strict tuple & required graph + optional/required vector leg checks), `commit_publication` (`admin_users` lock + `auth_version` check BEFORE `idempotency_key` replay, 4-way atomic commit + `before_commit_hook` + post-commit `aggregate_job_targets`), and `§P1a` cancel-vs-publish arbitration verified cleanly.

3. **Pin-Protected Multi-Leg GC & Live-Binding Guard (`NOTE-8A-V2-02`)**:
   - `acquire_reader_pin` / `release_reader_pin` and `claim_manifest_for_gc` enforce `§P1a` lock order, `clock_timestamp()` retention & pin checks on PG16, `legal_hold`/`history_hold`, strict `admin_job_targets.state IN ('pending', 'running')` (so retired generation's old `succeeded` target never blocks GC), and `document_upload_stagings.state IN ('staged', 'bound')` matching `staging_id`/`file_key`.
   - `reconcile_manifest_gc` executes idempotent per-leg deletion reconciliation with fencing re-checks before/after each leg and idempotent `state == 'purged' AND full_purged == True` replay.

4. **Go Native Publication Read Endpoint (`internal/adminstore/publication.go`, `internal/httpserver/publication_native.go`, `handlers.go`)**:
   - Registered `/api/v1/admin/documents/` before `/api/v1/admin` / `/api/v1/admin/` unknown handlers.
   - Enforces `guard.allowRequest(w, r, "kb:read")` FIRST (before `nil` store `503`), then `resolveAuthorizedKBForRequest`, active/non-tombstoned document verification, and `GetCurrentPublication` (zero `'staging'` leakage, live `stale` computation).

---

## 3. Verification Summary (All Executed Post-Final Edit)

| Verification Suite | Result | Evidence Artifact |
|---|---|---|
| Python Offline Suites (`run_migration_rollback_smoke.py` `13/13`, `check_publication_and_gc_unit.py`, `check_m5_build_graph_revision.py` `23/23`, `check_job_fencing_unit.py`, `check_job_worker_unit.py`, `check_internal_delegation_unit.py`, `check_document_registry_tombstone_unit.py`) | **PASS** (`13/13` rollback + all offline unit suites, `EXIT=0`) | `stage8_python_offline.log` |
| `backend/tests/run_unified_boundary_guards.py` | **`SUMMARY total=30 failed=1`** (ONLY pre-existing `main HEAD` `[FAIL] migration_cleanup`; all `29` remaining cases `[OK]`) | `stage8_unified_boundary_guards.log` |
| Stage 8 AST Isolation Selfcheck | **PASS** (`STAGE8_AST_CHECK db_findings=0 real_findings=0`) | `stage8_ast_selfcheck.log` |
| Go Offline `-race` Suite (`go test -race -count=1 ./...`) | **PASS** (all packages `ok`, `0` fail, `0` data race) | `stage8_go_offline_race.log` |
| Frontend Offline & Triple Typecheck (`identity-client-offline.test.cjs` `11/11`, `retrieval-mode-cas-offline.test.cjs` `5/5`, `tsc -p tsconfig.json`, `tsconfig.app.json`, `tsconfig.node.json` `--noEmit --incremental false`) | **PASS** (`11/11`, `5/5`, `0` TS errors) | `stage8_frontend_offline_and_tsc.log` |
| Disposable `postgres:16-alpine` Part A (All 5 Stage 4–8 PG16 migrations idempotent migrate/rollback/re-migrate, `m5a_schema_check.py chunk_revisions`, PG `23514`/`23505` checks, ALL `6/6` Go `-race` Real-PG L2 suites) | **PASS** (`PASS=6 SKIP=0 FAIL=0`: `TestAuthVersionL2RealPG`, `TestDocumentLifecycleL2RealPG`, `TestInternalDelegationL2RealPG`, `TestJobFencingL2RealPG`, `TestRetrievalModeL2RealPG`, `TestPublicationAndGCL2RealPG`) | `stage8_pg16_partA.log` |
| Disposable `postgres:16-alpine` Part B (`OV8-01..05`, `Publish(A)-first` + `Cancel` `partial_success`, `threading.Barrier` Cancel-vs-Publish, PG16 `clock_timestamp()` pin/retention, `threading.Barrier` GC claim, `fail_after_leg='file'` crash recovery + idempotent rerun, live `-race` Go HTTP `404`/`200`/`stale=true`/`tombstone 404`/`auth_version 401 TOKEN_REVOKED`) | **PASS** (`PG16_PART_B_EVID_ALL_PASS`) | `stage8_pg16_partB.log` |
| Hygiene & Parity Audit | **PASS** (`wt7_status_count=107`, `wt8_status_count=117`, `main_repo_code_dirty=''`, `frozen_mismatch_count=0` (`9/9`), `docker_gi0_count=0`, `tmp_gi050_count=0`, `lingering_proc_count=0`) | `stage8_hygiene_and_parity.log` |

---

## 4. Explicit `NOT_PROVED` Boundary (§6)

1. **Real external Neo4j / Milvus distributed two-phase readability probes**: Step 8B verifies the physical artifact probe gate and ledger persistence against injected `verified_artifacts` and live PG16/SQLite barriers; live end-to-end Neo4j/Milvus projection probe requires unified disposable multi-store stack integration.
2. **Strict WAL commit-instant `C < L` under arbitrary kernel/VM freeze**: Between SQL statement evaluation (`clock_timestamp()`) and WAL commit completion (pending formal `N-020.02` / `N-030.01` acceptance).
3. **Automatic background cron cleaner daemon loop / worker polling loop**: `claim_manifest_for_gc` and `reconcile_manifest_gc` are implemented and verified deterministically and under barrier races; background scheduler daemon integration is outside Step 8B.
4. **React UI publication-status / stale-revision indicator**: Backend Go read API `GET /api/v1/admin/documents/{doc_id}/publication` is implemented and verified; frontend UI components were not modified.
5. **Formal `C-JOB` / `C-DATA` / `C-OPS` owner signoff receipts and section 7.3 production acceptance**.
