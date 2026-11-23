# Stage 8 Step 8D Independent Non-Author Code, Test & Evidence Review — `GI-WO-050.03`..`GI-WO-050.07`

- **Review Verdict**: **`ACCEPT_BOUNDED_STAGE8_050_03_07_PUBLICATION_GC`**
- **Role / Reviewer**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-23`
- **Target Worktree (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (detached `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `117` status entries)
- **Base Reference (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (detached `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` status entries)

---

## 1. Authoritative Bindings, Hash Parity & Role/Worktree Isolation

All governance documents, manifests, Stage 8 deliverables, Stage 2–4 frozen overlay files, and QA evidence files were independently verified on disk via read-only `python3 -I` `hashlib.sha256`:

### 1.1 Governance, Author & QA Artifact Bindings (`MISMATCH = 0`)

| Artifact | Path | Bytes | SHA-256 | Parity |
|---|---|---:|---|---|
| Accepted Contract V2 | `docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_V2_20261122.md` | `29618` | `4a9d8aab8e0b087824192e3196308b46b8e58cdfc643cfdfcb00b08946f37ced` | **MATCH** |
| Pre-Code Review V2 | `docs/system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_REVIEW_V2_20261122.md` | `7412` | `bc17bfb9770b7e404fb97b9766885d436801493c52fd64e698e65d7d87072c0b` | **MATCH** (`ACCEPT`) |
| Author Delivery | `docs/system-redesign/prep08/GI050_03_07_PUBLICATION_AND_GC_IMPLEMENTATION_DELIVERY.md` | `10097` | `a37f17d008f4620da576d6825ff1896a7bba0f726ab5240a2e7009c172dfc465` | **MATCH** |
| Author Manifest | `docs/system-redesign/prep08/gi050-03-07-author-evidence-20261122/MANIFEST.json` | `13767` | `e218f5e9fce64d3ad76ee7ced4d94039f004ac3d525208a3fffa64ba0179fb78` | **MATCH** (`23/23` paths checked, `0` mismatch) |
| QA Report | `docs/system-redesign/prep08/GI050_03_07_PUBLICATION_AND_GC_INDEPENDENT_QA.md` | `14323` | `339876508f27bf82671c106de08f2fda3c7fda86b7ba3bacb335efe8a23976ae` | **MATCH** (`PASS_BOUNDED_STAGE8_050_03_07_PUBLICATION_GC`) |
| QA Manifest | `docs/system-redesign/prep08/gi050-03-07-qa-evidence-20261122/QA_MANIFEST.json` | `2298` | `d25d8e2a409ff58aa6cf97892268418224ba392731655165e3669495eac29d1f` | **MATCH** (`15/15` entries, `0` mismatch) |
| QA Cleanup Proof | `docs/system-redesign/prep08/gi050-03-07-qa-evidence-20261122/qa-cleanup-proof.json` | `561` | `99e782731e5c30f265ec79b535cfa49b2fcf887e70adb49214d5c7017137ea5c` | **MATCH** (`ok: true`) |

### 1.2 `$WT8` Stage 8 File Delta (`13/13` Verified, Exact `$WT7` vs `$WT8` Delta)

`WT7_vs_WT8_EXACT_13_REL = True` (`0` unapproved file edits outside the `13` Stage 8 deliverables; `9/9` Stage 2–4 frozen overlay files verified byte-for-byte identical between `$WT7` and `$WT8`):

| File (under `$WT8`) | Change | Bytes | SHA-256 |
|---|---|---:|---|
| `backend/admin/models.py` | modified | `24027` | `ec536e5d48e9cb63074360a3485ac8e71eeadf23b96d955c4872e5ca5e80cc81` |
| `backend/admin/migrate_publication_and_gc.py` | added | `15060` | `bcf21bccae54e9c31c93c658c29d343e0c11f4a2b5255830ea2c1430c8da85b2` |
| `backend/services/chunk_revision_lifecycle.py` | modified | `12058` | `56cbfc0ba8a6e8b6a4b4930f7cb084284efa3fbcdd53747ce3e08191bfee3230` |
| `backend/services/publication_service.py` | added | `54904` | `eb7a9ae6edb6fc0af923affe2efb2e7d81e65dd1d045c36c35e98bfd8c1c3e99` |
| `backend/tests/check_migrate_publication_and_gc_rollback_unit.py` | added | `11837` | `c8a996a43410f7a5084b821de0b434be9ebef8293d8985e829757b3a489f2ecf` |
| `backend/tests/run_migration_rollback_smoke.py` | modified | `3033` | `3ef4d6642048b7dd96b7a5d7e140ffb1b437380d5f2e9fc2dcdb7f68f28e442e` |
| `backend/tests/check_publication_and_gc_unit.py` | added | `27063` | `c5d4923f54c216b1be32a632c2fa03cbd1197bc85e36b90d892362c835f93e2e` |
| `go-backend/internal/adminstore/publication.go` | added | `16391` | `935cb45bb28fa539d5379c8272a6575d1424caa629bf9e93a2c90b0dfd5edd5e` |
| `go-backend/internal/adminstore/publication_test.go` | added | `924` | `9cf4751b58d6e21710391ffff29cc127aefad854ee358f7f64c4f392c9997e17` |
| `go-backend/internal/httpserver/publication_native.go` | added | `3368` | `d22a6fe73a3c58676fef7eafac67779d0c2d4411a8acd441f44b71b8d06aa126` |
| `go-backend/internal/httpserver/publication_native_test.go` | added | `9203` | `7315f4bda65593a71bd3fa47ea646f198caefd9581eb5f8a8edb579af35e0b34` |
| `go-backend/internal/httpserver/handlers.go` | modified | `79885` | `db0de85e959a1fb141316ee994f266a04ef4a97c06c3e98cecf657debbe56dfb` |
| `go-backend/internal/httpserver/publication_l2_realpg_test.go` | added | `13383` | `b46f2e39e22faa19e41a0a49a799eb5db4751c8d0d928bdb7fdfa3ec1835a1c2` |

### 1.3 Role Separation, Identity Audit & Worktree Isolation

- **Worktrees intact**: `antigravity-gi050-publication-gc=117`, `antigravity-gi050-job-fencing=107`, `antigravity-gi045-doc-lifecycle=98`, `antigravity-gi040-03-delegation=88`, `antigravity-gi040-02-auth-version=52`, `antigravity-gi070-l2-l3=38`.
- **Main repo code directories untouched**: `git status --short -- go-backend backend frontend docs/ENTERPRISE_ROADMAP_CHECKLIST.md` shows solely `M docs/ENTERPRISE_ROADMAP_CHECKLIST.md`.
- **Role / Identity Separation**: Author (`gi_operator`, `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`), Independent QA (`gi_independent_qa`, `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`), Non-Author Reviewer (`gi_nonauthor_reviewer`). Full scan of all `13` Stage 8 deliverables, `run_qa8_live_probes.py`, Delivery, and QA Report confirmed `ROOT_IDENTITY_HITS = []` (zero `/root*` identity spoofing).

---

## 2. Independent Code & Contract V2 Compliance Audit

1. **Additive Schema & Dual-Dialect Migration (`models.py`, `migrate_publication_and_gc.py`) — PASS**:
   - Four additive tables (`document_publications` / `DocumentPublication`, `publication_manifests` / `PublicationManifest`, `publication_reader_pins` / `PublicationReaderPin`, `publication_gc_ledger` / `PublicationGCLedger`) leave `admin_jobs`, `knowledge_base_documents`, `document_upload_stagings`, and `chunk_revisions` completely unaltered (`m5a_schema_check.py chunk_revisions` passes on PG16).
   - Zero ORM `CheckConstraint` declarations in `models.py`; all `TIMESTAMPTZ` defaults use `server_default=func.now()`, and `uq_pub_manifest_kb_doc_idem` defines both `postgresql_where=text("idempotency_key IS NOT NULL")` and `sqlite_where=text("idempotency_key IS NOT NULL")` (`BLOCKER-8A-04`).
   - `migrate_publication_and_gc.py` supports PG `NOW()` vs SQLite `CURRENT_TIMESTAMP`, PG `CHECK`/`UNIQUE` creation via `_ensure_pg_checks`, idempotent dry-run/forward/re-migrate, and strict child-before-parent drop order (`publication_gc_ledger` -> `publication_reader_pins` -> `document_publications` -> `publication_manifests`).

2. **Cross-Runtime Canonical `revision_digest` & Fenced Revision Writes (`chunk_revision_lifecycle.py`, `publication_service.py`, `publication.go`) — PASS**:
   - `compute_revision_digest` (`publication_service.py:140-153`, `key=lambda item: item[0].encode("utf-8")`) and `ComputeRevisionDigest` (`publication.go:70-88`, `sorted[i].ChunkID < sorted[j].ChunkID`) both sort `(chunk_id, content_revision)` pairs in memory by UTF-8 bytes, eliminating PostgreSQL collation divergence (`NOTE-8A-V2-01`), format `\n`-joined `chunk_id:revision`, and return `""` when empty (`BLOCKER-8A-03`).
   - `write_revisions_on_connection` (`chunk_revision_lifecycle.py:70-208`) operates on caller's open connection without nested `engine.begin()`, coerces `source_version` to string (`ADV-8A-01`), and preserves `write_revisions_for_build_graph` unchanged. `write_revisions_fenced` locks `admin_users -> admin_jobs -> admin_job_targets -> knowledge_base_documents` in `§P1a` order before writing `chunk_revisions`.

3. **Staging, Readability Gate, 4-Way Atomic Commit & Cancel Arbitration (`publication_service.py`) — PASS**:
   - `stage_publication_manifest` (`L377-487`) rejects empty `chunk_revisions` (`EmptyChunkRevisionsError`), rejects supplied digest mismatches, honors `idempotency_key` conflict/replay, and creates isolated `state='staging'` manifests.
   - `record_readability_receipt` (`L501-622`) locks manifest `FOR UPDATE`, verifies exact `(kb_id, doc_id, generation, target_claim_epoch, revision_digest)` tuple, enforces required `graph` probe verification, and records unconfigured optional `vector` as `skipped`/`unavailable` (never `ready`) while rejecting claimed-but-unverified optional `vector` artifacts (`F-P01-02`).
   - `commit_publication` (`L637-869`) strictly follows `§P1a` lock order (`admin_users` -> `admin_jobs` -> `admin_job_targets` -> `knowledge_base_documents` -> `document_publications` -> `publication_manifests` -> `chunk_revisions`), re-authorizes `is_active`/`auth_version` BEFORE `idempotency_key` replay (`BLOCKER-8A-02`), verifies live lease / non-cancellation / `expected_current_generation` / canonical `chunk_revisions` digest parity / readiness, executes 4-way atomic commit + `AdminLog` (`publication_committed`) + injectable `before_commit_hook`, and aggregates parent post-commit (`aggregate_job_targets`).
   - Cancel-vs-Publish (`F-J03-01/02`) shares identical `admin_jobs -> admin_job_targets` (`ORDER BY kb_id ASC, doc_id ASC FOR UPDATE`) lock ordering with `job_service.py:cancel_job` (`L2908-2963`) and `jobs.go:CancelJob` (`L753-845`).

4. **Reader Pins & Exclusive Multi-Leg GC Reconciliation (`publication_service.py`, `publication.go`) — PASS**:
   - `acquire_reader_pin` / `AcquireReaderPin` lock manifest `FOR UPDATE` and allow pins only in `state IN ('published', 'retired')`.
   - `claim_manifest_for_gc` (`L976-1194`) and `ClaimManifestForGC` (`publication.go:273-482`) verify `gc_legs_json`, `state == 'retired'` & not current pointer, `legal_hold == FALSE`, `history_hold == FALSE`, `retention_until <= clock_timestamp()`, zero unreleased/unexpired `publication_reader_pins`, zero `admin_job_targets` in `('pending', 'running')` (`NOTE-8A-V2-02`), and zero matching `document_upload_stagings` in valid `state IN ('staged', 'bound')` (`BLOCKER-8A-01`), failing closed on any active guard or DB error.
   - `reconcile_manifest_gc` (`L1197-1408`) replays idempotently with `0` deletes when already `state == 'purged' AND full_purged == True`, validates `(state='cleaning', cleaning_epoch, cleaning_claimed_by)` before and after every leg deleter, and marks `state='purged', full_purged=True` only when all `3` legs reach `('done', 'skipped')`.

5. **Go Native Read API & Auth Ordering (`handlers.go`, `publication_native.go`, `publication.go`) — PASS**:
   - `/api/v1/admin/documents/` is registered in `handlers.go:607` right before `/api/v1/admin` / `/api/v1/admin/`.
   - `buildNativeDocumentPublicationHandler` (`publication_native.go:45-100`) parses strictly `/api/v1/admin/documents/{doc_id}/publication`, restricts to `GET` (`405`), executes `guard.allowRequest(w, r, "kb:read")` BEFORE the `nil`-store `503` check (`NOTE-8A-V2-02`), enforces scoped KB & active-KB rules via `resolveAuthorizedKBForRequest` (`403`/`404`/`409`), hides tombstoned/missing/wrong-KB docs (`404 KB_NOT_FOUND`), hides unpublished/`staging`-only manifests (`404 PUBLICATION_NOT_FOUND`), and computes live `stale` via `GetCurrentPublication`.

---

## 3. Non-Blocking Observations (`NOTE-8D-01`..`02`)

1. **`NOTE-8D-01` (GC Claim `publication_gc_ledger` Write Position vs `§P1a` #7/#8)**: Both `claim_manifest_for_gc` (`publication_service.py:1152-1184`) and `ClaimManifestForGC` (`publication.go:406-471`) lock/scan `document_upload_stagings` (`#8`) before reading/upserting `publication_gc_ledger` (`#7`). This does **not** create a deadlock cycle because `publication_manifests` (`#6`) is already exclusively locked `FOR UPDATE` beforehand, `reconcile_manifest_gc` always locks `publication_manifests` (`#6`) before `publication_gc_ledger`, and upload/staging handlers never touch `publication_*` tables.
2. **`NOTE-8D-02` (Author `§4` vs Contract V2 `§6` `NOT_PROVED` Framing)**: Author Delivery (`§4`) phrased its `NOT_PROVED` list using operational/Stage-9 notes, whereas QA Report (`§6`) and this review adhere strictly to Contract V2 `§6`. In addition, Go L2 real-PG `TestPublicationAndGCL2RealPG` exercises `GetCurrentPublication`, `AcquireReaderPin`/`ReleaseReaderPin`, and a 2-goroutine `ClaimManifestForGC` barrier race, while the multi-order `auth_version` / `CancelJob` barriers, `before_commit_hook` fault injection, 7 single-blocker isolations, and partial-leg crash recovery were executed live against PG16 + compiled `-race` Go gateway via `run_qa8_live_probes.py` (`P1`–`P6`) and SQLite unit tests (`check_publication_and_gc_unit.py`).

---

## 4. Independent Verification of Raw Test & Probe Evidence

All raw QA logs and structured JSON proofs match QA Report claims without discrepancy:

- **Python Offline & Rollback (`qa-python-offline-units-and-smoke.log`)**: `run_migration_rollback_smoke.py` `SUMMARY total=13 failed=0` (`CHECK_MIGRATE_PUBLICATION_AND_GC_ROLLBACK_OK`), plus `check_publication_and_gc_unit.py`, `check_m5_build_graph_revision.py` (`passed=23 failed=0`), `check_m5_wave3_handoff.py`, `check_job_fencing_unit.py`, `check_job_worker_unit.py`, `check_internal_delegation_unit.py`, and `check_document_registry_tombstone_unit.py` all `EXIT=0`.
- **Unified Boundary Guards (`qa-python-unified-boundary-guards.log`, `qa-main-head-migration-cleanup-direct.log`)**: `SUMMARY total=30 failed=1`, ONLY pre-existing `main HEAD` `[FAIL] migration_cleanup` (`check_test_stack_reindex.py` & `check_test_stack_services.py`), reproduced directly on `main HEAD`.
- **Stage 8 AST Isolation Selfcheck (`qa-python-stage8-ast-selfcheck.log`)**: `STAGE8_PY_AST_SELFCHECK files=7 test_files=3 db_findings=0 real_findings=0 port_findings=0`.
- **Go Offline `-race` (`qa-go-test-race-offline.log`)**: `ok` across `8` test packages (`4` `[no test files]`), `1102` `--- PASS:`, `18` `--- SKIP:` (`12` `TestP6*` + `6` Real-PG L2 suites), `0` `--- FAIL:`, `0` `DATA RACE`.
- **Frontend Offline & Triple `tsc` (`qa-frontend-offline-and-tsc.log`)**: `11/11` (`EXIT_IDENTITY=0`), `5/5` (`EXIT_CAS=0`), `tsc -p tsconfig.json` / `tsconfig.app.json` / `tsconfig.node.json --noEmit --incremental false` all `EXIT=0`; `.tmp/tsconfig.*.tsbuildinfo` mtimes untouched (`Nov 22 16:35`).
- **PG16 Migrations & Constraints (`qa-pg16-migrations-cycle.log`)**: `QA_STAGE8_PG16_MIGRATIONS_OK`, `m5a_schema_check.py chunk_revisions` `exit=0`, `8/8` PG negative checks (`4` `23514` + `4` `23505`).
- **All `6/6` Real-PG Go `-race` L2 Suites (`qa-l2-real-pg-all6.log`)**: `EC_1..EC_6=0` (`PASS=6 SKIP=0 FAIL=0`).
- **Live `-race` Go Gateway + PG16 Probes `P1`–`P6` (`qa-live-publication-probes.json`, `qa-go-gateway.stdout`, `qa-go-gateway.stderr`)**: `P1`..`P6` all `ok: true`; `qa-go-gateway.stderr` `0` bytes (`0` race warnings).
- **Hygiene (`qa-host-preflight.json`, `qa-cleanup-proof.json`)**: `ok: true` (`0` `gi0` containers/networks, `0` lingering processes, `0` `/tmp/gi050*` leftovers, `secret_scan_hits: []`).

---

## 5. Explicit `NOT_PROVED` Perimeter (Per Contract V2 §6)

1. **Live external Neo4j / Milvus server mutation and query execution**: Stage 8 proves PG publication state machine, leg readability/GC adapters via injectable leg stores/probes, and live Go HTTP gateway `GET /api/v1/admin/documents/{doc_id}/publication`.
2. **`GI-WO-055.01..03`** (end-to-end Cypher/vector retrieval query gates and `F-P06` shared-entity source-attribution projection — scheduled Stage 9).
3. **`GI-WO-060.01..06`** (DocQA persistent `generations` + `stream_events` + SSE revocation cutoff) and **`GI-WO-070.02`** (business audit fail-closed).
4. **Formal `C-PUB` / `C-JOB` / `C-CAP` owner SLA load benchmarks**, offline-skipped **`TestP6*`** (`12` tests without `GI_P6_PG_DSN`), **pre-existing `main HEAD` `CASE migration_cleanup` defect**, and **§7.3 production closure**.

---

## 6. Final Verdict

- **Verdict**: **`ACCEPT_BOUNDED_STAGE8_050_03_07_PUBLICATION_GC`**
