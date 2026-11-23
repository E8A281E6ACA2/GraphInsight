# Stage 6 Step 6C Independent QA Report — GI-WO-045 (Document Lifecycle, Staging & Tombstone Safety)

- **QA Verdict**: **`PASS_BOUNDED_STAGE6_045_DOC_LIFECYCLE`**
- **Audit Scope**: Independent QA verification of Stage 6 Step 6B (`GI-WO-045.01`..`045.03`) implementation inside isolated worktree `$WT6` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi045-doc-lifecycle`, detached `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `98` status entries) and live adversarial probes `Q1`–`Q6` against compiled Go `-race` gateway, Python `services.document_registry`, and disposable PG16.
- **Evidence Directory**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi045-qa-evidence-20261122/`
- **QA Manifest**: [`QA_MANIFEST.json`](/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi045-qa-evidence-20261122/QA_MANIFEST.json) (`14` entries, `2150` bytes, SHA-256 `3fc0a09db6e0de95d3ba18d6af89ba8f5f4b0b67a78b3312cf180b36132e76c1`)

---

## 1. Host Preflight, Author Bindings & Integrity Verification

### 1.1 Host Preflight & Teardown Hygiene Proof

| Check Artifact | Verified Result |
|---|---|
| `qa-host-preflight.json` | `ok: true` — `docker_gi04: []`, `lingering_processes: []`, `tmp_gi045_leftovers: []` |
| `qa-cleanup-proof.json` | `ok: true` — `docker_ps_filter_gi04: []`, `lingering_processes: []`, `tmp_gi045_leftovers: []`, `gateway_stderr_bytes: 0`, `race_warnings_found: []`, `post_qa_wt6_stage6_files_checked: 14`, `post_qa_wt6_stage6_failures: []`, `post_qa_frozen_files_checked: 9`, `post_qa_frozen_failures: []`, `secret_scan_hits: []` |

### 1.2 Authoritative Bindings (`integrity-verification.json`)

| Artifact | Bytes | SHA-256 | Match |
|---|---:|---|---|
| Contract Rev 2 (`GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_20261122.md`) | `55404` | `6f5600d1ad5d1a24272fa42b4ec26fdf196c5956d5fdd543ed259f08276ec0fc` | `true` |
| Pre-Code Review V2 (`GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_REVIEW_V2_20261122.md`) | `5353` | `fea9dad0d80b91f0aacaaf839d4d3ab57ba1fbbc90c0a4ec786775dab3e360b1` | `true` |
| Author Delivery (`GI045_DOCUMENT_LIFECYCLE_IMPLEMENTATION_DELIVERY.md`) | `11387` | `ec5881474acd97f3f15620a42016e3d05419067682cd0f278aa84bd8d5ec5a0f` | `true` |
| Author Manifest (`gi045-author-evidence-20261122/MANIFEST.json`) | `17583` | `193cf24bdd241a319432fc8c100195cac5c1df4f3d49ad52842f445d67041939` | `true` |

- `stage6_files`: `14/14` matched `MANIFEST.json` pre-QA (`integrity-verification.json`) and post-QA (`qa-cleanup-proof.json`), and matched `$WT6` vs `$WT5` git status delta `100%` (`wt6_vs_wt5_matches_manifest: true`).
- `author_logs_verification`: `19/19` author command & hygiene logs matched (`all_ok: true`).
- Git worktree isolation (unchanged pre-QA and post-QA):
  - `$WT6` (`antigravity-gi045-doc-lifecycle`): `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `wt6_status_count=98`
  - `$WT5` (`antigravity-gi040-03-delegation`): `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `wt5_status_count=88`
  - `$WT4` (`antigravity-gi040-02-auth-version`): `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `wt4_status_count=52`
  - `$WT3` (`antigravity-gi070-l2-l3`): `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `wt3_status_count=38`
  - Main repo (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`): `go-backend/`, `backend/`, `frontend/` status `""` (clean).

### 1.3 Stage 2–4 Frozen Overlay Parity (`9/9` Identical between `$WT5` and `$WT6`)

| File | Bytes | SHA-256 | Identical to `$WT5` |
|---|---:|---|---|
| `go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | `true` |
| `go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | `true` |
| `go-backend/internal/adminstore/retrieval_mode_cas.go` | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | `true` |
| `go-backend/internal/httpserver/retrieval_mode_input.go` | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | `true` |
| `go-backend/internal/adminstore/client_test.go` | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | `true` |
| `frontend/tests/identity-client-offline.test.cjs` | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | `true` |
| `go-backend/internal/httpserver/admin_identity_contract_test.go` | `14470` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | `true` |
| `go-backend/internal/adminstore/configs.go` | `18326` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | `true` |
| `go-backend/internal/adminstore/rbac_seed.go` | `5919` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` | `true` |

---

## 2. Independent Offline Verification Summary (`$WT6`)

| Suite | Result | Details & Evidence File |
|---|---|---|
| Go `-race` offline suite (`go test -v -race -count=1 ./...`) | **PASS** (`0` fail) | `qa-go-test-race-offline.log`: `8/8` test packages `ok` (`adminstore` `3.242s`, `config` `1.028s`, `contract` `1.025s`, `graph` `1.024s`, `httpserver` `13.254s`, `orchestrator` `1.106s`, `proxy` `1.023s`, `scope` `1.042s`; `4` `[no test files]`: `cmd/api`, `internal/app`, `internal/authz`, `internal/logger`). Counts: `338` top-level `PASS` + `754` subtest `PASS` = `1092` `PASS`, `16` `SKIP` (`12` `TestP6*` without `GI_P6_PG_DSN`, `TestAuthVersionL2RealPG`, `TestDocumentLifecycleL2RealPG`, `TestInternalDelegationL2RealPG`, `TestRetrievalModeL2RealPG`), `0` `FAIL`. |
| Python migration rollback smoke | **PASS** (`11/11`) | `qa-python-offline-units-and-smoke.log`: `tests/run_migration_rollback_smoke.py` `SUMMARY total=11 failed=0`, including `MIGRATE_DOCUMENT_UPLOAD_STAGING_ROLLBACK_UNIT_OK` (`3.9s`), `MIGRATE_ADD_AUTH_VERSION_ROLLBACK_UNIT_OK`, `MIGRATE_ADD_JOB_AUTH_VERSION_ROLLBACK_UNIT_OK`. |
| Python Stage 6 & regression unit suite | **PASS** (`6/6` exit `0`) | `qa-python-offline-units-and-smoke.log`: `check_document_registry_tombstone_unit.py` (`DOCUMENT_REGISTRY_TOMBSTONE_UNIT_OK`), `check_kb_migrations_smoke.py` (`exit=0`), `check_internal_delegation_unit.py` (`INTERNAL_DELEGATION_UNIT_OK`), `check_python_internal_route_inventory_unit.py` (`PYTHON_INTERNAL_ROUTE_INVENTORY_UNIT_OK`), `check_m5_build_graph_revision.py` (`passed=23 failed=0`), `check_m5_wave3_handoff.py` (`RESULT: PASS`). |
| Unified Python boundary guards | **29/30 PASS** (`1` pre-existing) | `qa-python-unified-boundary-guards.log`: `SUMMARY total=30 failed=1`. Only `CASE migration_cleanup` failed (`AssertionError` on `check_test_stack_reindex.py` & `check_test_stack_services.py`). Identical failure reproduced on `main` `HEAD` (`5291ecd81c22c1c639e126c4aee85dd0a83551aa`) in `qa-main-head-migration-cleanup-guard.log`. |
| Stage 6 Python AST guard selfcheck | **PASS** | `qa-python-stage6-ast-selfcheck.log`: `STAGE6_PY_AST_SELFCHECK files=6 test_files=3 db_findings=0 real_findings=0`. |
| Frontend offline tests & `tsc` | **PASS** (`0` fail) | `qa-frontend-offline-and-tsc.log`: `identity-client-offline.test.cjs` `11/11`, `retrieval-mode-cas-offline.test.cjs` `5/5`, `tsc -p tsconfig.json --noEmit --incremental false` (`EXIT_TSC_MAIN=0`), `tsconfig.app.json` (`EXIT_TSC_APP=0`), `tsconfig.node.json` (`EXIT_TSC_NODE=0`); `node_modules/.tmp/tsconfig.*.tsbuildinfo` mtimes untouched (`Nov 22 16:35`). |

---

## 3. Disposable PG16 Migrations & Real-PG Go L2 `-race` Verification

### 3.1 PG16 Migration & Rollback Cycles (`qa-pg16-migrations-cycle.log`)

Executed against disposable PG16 (`gi045-qa-pg-<suffix>`, cleaned up post-run):
- Completed full `migrate --dry-run` -> `migrate` -> idempotent re-`migrate` -> `rollback --dry-run` -> `rollback` -> idempotent `rollback` -> re-`migrate` cycles across `migrate_add_auth_version.py`, `migrate_add_job_auth_version.py`, and `migrate_document_upload_staging.py`.
- Verified `CHECK_0_TOMBSTONE_INDEXES_OK kb_doc_indexes=2` (zero secondary indexes referencing `delete_epoch` or `deleted_at` on `knowledge_base_documents`).
- Verified `SQLSTATE 23514` constraint rejections: `admin_users.auth_version=0`, `admin_jobs.execution_plane='root'`, `document_upload_stagings.state='invalid'`, `document_upload_stagings.state_epoch=0`, and `knowledge_base_documents.delete_epoch=-1`.
- Verified partial unique index `uq_doc_upload_staging_kb_idem_bound`: permitted multiple `'abandoned'` rows for identical `(kb_id, idempotency_key)` and rejected duplicate `'bound'` insertion (`SQLSTATE 23505`).

### 3.2 Real-PG Go L2 `-race` Suites (`qa-l2-real-pg-all4.log`)

| Go L2 Test | Duration | Result |
|---|---:|---|
| `TestAuthVersionL2RealPG` | `23.02s` (`7/7` subtests) | **PASS** (`0` skip, `0` fail) |
| `TestDocumentLifecycleL2RealPG` | `3.37s` | **PASS** (`0` skip, `0` fail) |
| `TestInternalDelegationL2RealPG` | `0.20s` | **PASS** (`0` skip, `0` fail) |
| `TestRetrievalModeL2RealPG` | `0.30s` (`2/2` subtests) | **PASS** (`0` skip, `0` fail) |
| **Package total (`internal/httpserver`)** | **`27.922s`** | **PASS (`SKIP=0`, `FAIL=0`)** |

---

## 4. Live Compiled `-race` Go Gateway + Adversarial Probes (`Q1`–`Q6`)

Topology (`qa-live-doc-lifecycle-probes.json`): live `env -i` compiled `-race` `go-api` (`127.0.0.1:54013`, `qa-go-gateway.stdout`, `qa-go-gateway.stderr` = `0` bytes / zero `DATA RACE`) <-> disposable PG16 (`127.0.0.1:45199`, removed post-run) <-> live Python `services.document_registry` (`GRAPHINSIGHT_BACKEND_ENV_FILE=/dev/null`).

| Probe Group | Result | Observed Assertions |
|---|---|---|
| **`Q1_outage_discovery_and_reconcile`** | `ok: true` | `REVOKE INSERT` on `document_upload_stagings` during live `POST /api/documents/upload` returned `503 ADMIN_STORE_UNAVAILABLE` and left `.staging/<staging_id>/{payload.bin,manifest.json}` intact; `manifest.json` contained zero raw `Idempotency-Key`, JWTs, or host paths (`idempotency_key_sha256` hashed). Under real `docker pause` PG outage, `ScanStagingManifests` discovered `1` manifest and `ReconcileStagedOrphans` performed `0` deletions. After PG unpause, `ReconcileStagedOrphans` skipped active manifest before `5m` grace (`0` deletions) and collected it after `6m` cutoff. |
| **`Q2_cleaner_vs_bind_protection`** | `ok: true` | Live `'bound'` staging (`q2-keep.txt`) survived `ReconcileStagedOrphans` `+2h` (`bound_skipped: 1`, `bound_collected: 0`, `bound_doc_still_active: true`). Cleaner-wins-first `ClaimStagingForCollection` (`state='collectible'`, `claimed: true`) rejected late `BindStagedDocument` with `ErrStagingNotBindable` (mapped by HTTP handler to `409 STAGING_NOT_BINDABLE`) with `cleaner_wins_doc_rows: 0`. Bind-wins-first left late `ClaimStagingForCollection` returning `claimed: false, err: nil`. |
| **`Q3_concurrent_idempotency_conflict_and_revocation`** | `ok: true` | `6`-way barrier-synchronized concurrent `(K, Q)` uploads all returned `200` (`fresh_count: 1`, `replay_count: 5`, single `doc_id`, `1` DB row). Conflict `(K, Q2)` returned `409 IDEMPOTENCY_CONFLICT` without mutating `S1`. Bumping `auth_version` in PG caused retry `(K, Q)` with prior JWT to return `401 TOKEN_REVOKED` with `revoked_leaked_doc_id: false`. |
| **`Q4_concurrent_same_filename_non_clobber`** | `ok: true` | Barrier-synchronized concurrent `alpha.txt` uploads (`H1 != H2`) both returned `200` with distinct `doc_id`s and distinct non-clobbering paths (`alpha_1795355377.txt` vs `alpha.txt`), and both `GET /content` responses matched exact SHA-256 (`content1_sha_match: true`, `content2_sha_match: true`). |
| **`Q5_tombstone_python_invis_v2_and_restore`** | `ok: true` | `DELETE` tombstoned `s1_doc` (`status='deleted'`, `deleted_at IS NOT NULL`, `delete_epoch=1`) with `admin_logs` audit; repeated `DELETE` returned idempotent `200` with `delete_epoch=1`; `GET /api/documents` excluded `s1_doc` and `GET /api/documents/{s1_doc}{,/content,/download}` returned `404 KB_NOT_FOUND` (`0` payload bytes); Python `document_registry.{get_document,get_documents,list_kb_documents}` excluded `s1_doc` with `include_deleted=False` and returned it with `include_deleted=True`; re-upload of identical content succeeded `200` at `version=2`; corrupted `.trash` failed `POST .../restore` with `503 DOCUMENT_INTEGRITY_ERROR`; valid `.trash` restored `200` preserving `delete_epoch=1`, re-enabling `GET /content` (`200`) and KB list visibility. |
| **`Q6_zero_byte_read_gate`** | `ok: true` | Cross-KB `GET /content` via `kb-beta` returned `403 PERMISSION_DENIED` and `GET /download` via `kb-alpha` returned `404 KB_NOT_FOUND`; revoked token returned `401 TOKEN_REVOKED`; authorized Bob `GET /content` & `/download` returned `200` with exact bytes, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `X-Document-SHA256`, `X-Document-Version: 1`; tampered physical disk file returned `503 DOCUMENT_INTEGRITY_ERROR` (`zero_secret_bytes_leaked: true`). |

---

## 5. QA Evidence Manifest (`14/14` Verified on Disk)

| File | Bytes | SHA-256 |
|---|---:|---|
| `integrity-verification.json` | `23846` | `3d320acdaabbeb5abde713149eddbc4f335f8abc4b91027f34ae667aa2999ef8` |
| `qa-cleanup-proof.json` | `474` | `a98424478ab65969fafdd3ac5ace328dfcee00b3c4f4c5fc4a2c537834e790d3` |
| `qa-frontend-offline-and-tsc.log` | `4996` | `e3bf3900e85cc86af6ced6460fad1905190ec6def30d0852934abfd86eb18b23` |
| `qa-go-gateway.stderr` | `0` | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |
| `qa-go-gateway.stdout` | `9575` | `1e56ee84828565ae437333e2978a1e2622dffbeccdd6e86f7fd8ec7b4490344f` |
| `qa-go-test-race-offline.log` | `190559` | `9485d4d1de90135c35d756ffb3acac610dd3f614fc51e0ea8b03e290359f58de` |
| `qa-host-preflight.json` | `96` | `79317b3a7999ec960321664962526dbff65d5e55dc7dc0e270290d0ae9707e47` |
| `qa-l2-real-pg-all4.log` | `2085` | `568a0fbf505f57fead4e7d39d5ec2245187abd81956a4aa4de0f975f4294f513` |
| `qa-live-doc-lifecycle-probes.json` | `3240` | `8bea1d7881655f4592a1c6050905ba3ce196053c67efcd24f9cb4f554ed3b6b8` |
| `qa-main-head-migration-cleanup-guard.log` | `1506` | `8985f244f270e7f2024848360e254c7af79d8c9b53698546e39d660ffb162ff8` |
| `qa-pg16-migrations-cycle.log` | `16161` | `952bb030a3196ab3f98819ba0d564c935693340060916fc1db53e073238a9b83` |
| `qa-python-offline-units-and-smoke.log` | `32869` | `e63c0e7a9c1334afafc0edfdb31f0de7c750dd9342ad52d746660804c6d7fd85` |
| `qa-python-stage6-ast-selfcheck.log` | `75` | `fd295d65f30b22121f64c3e2be9ca5cd97d0fe771b842b553665d00dd2d9f362` |
| `qa-python-unified-boundary-guards.log` | `76488` | `ebf46ddaccd037e4bf00f1e01f0679d4923fda2e1c1d54fafd4e0897940de0a3` |

---

## 6. Bounded Scope & `NOT_PROVED` Perimeter

This `PASS_BOUNDED_STAGE6_045_DOC_LIFECYCLE` verdict explicitly does **not** prove the following out-of-scope dimensions:
1. **`F-L04` multi-leg partial physical GC retry ledger / `full_purged`** (`GI-WO-050.07`) and `F-L05` distributed restore-hold external I/O supervisor.
2. **S3 / external object-store adapters** and **`GI-WO-050.03`..`050.06`** versioned graph/vector reader pins.
3. **Live external Neo4j / Milvus / LLM vendor execution** (live probes ran with `NEO4J_URI=bolt://127.0.0.1:1`, `PYTHON_BACKEND_BASE_URL=http://127.0.0.1:1`, `purge_graph=false`).
4. **Formal `C-LIFE` / `C-DATA` SLA load benchmarks** and production §7.3 closure.
5. **`TestP6*` Go real-PG tests** (`12` skipped in offline `-race` run without `GI_P6_PG_DSN`).
6. **Pre-existing `main HEAD` `CASE migration_cleanup` baseline defect** (`check_test_stack_reindex.py` & `check_test_stack_services.py` reproduced identically on `main` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`).
