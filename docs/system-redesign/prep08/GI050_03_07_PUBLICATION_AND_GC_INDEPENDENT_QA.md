# Stage 8 Step 8C Independent QA Report — `GI-WO-050.03`..`GI-WO-050.07` (Publication & Multi-Leg GC)

- **QA Verdict**: **`PASS_BOUNDED_STAGE8_050_03_07_PUBLICATION_GC`**
- **Role / Agent**: Independent QA (`gi_independent_qa`, `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Target Worktree (`$WT8`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-publication-gc` (detached `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `117` git status entries)
- **QA Evidence Directory (`$QA8`)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-03-07-qa-evidence-20261122/`
- **QA Manifest**: [`QA_MANIFEST.json`](/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-03-07-qa-evidence-20261122/QA_MANIFEST.json) (`15` entries, `2298` bytes, SHA-256 `d25d8e2a409ff58aa6cf97892268418224ba392731655165e3669495eac29d1f`, `MISMATCHES=[]`)
- **Cleanup Proof**: [`qa-cleanup-proof.json`](/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi050-03-07-qa-evidence-20261122/qa-cleanup-proof.json) (`561` bytes, SHA-256 `99e782731e5c30f265ec79b535cfa49b2fcf887e70adb49214d5c7017137ea5c`, `ok: true`)

---

## 1. Host Preflight, Bindings & Integrity Verification

### 1.1 Preflight & Post-QA Hygiene Proof

| Check | Result | Artifact |
|---|---|---|
| Host Preflight | `ok: true` (`0` `gi0` containers/networks, `0` lingering processes, `0` `/tmp/gi050*` leftovers) | `qa-host-preflight.json` |
| Post-QA Cleanup & Secret Scan | `ok: true` (`0` `gi0` containers/networks, `0` lingering processes, `0` `/tmp/gi050*` leftovers, `gateway_stderr_bytes: 0`, `race_warnings_found: []`, `secret_scan_hits: []`, `13/13` Stage 8 + `9/9` frozen files intact) | `qa-cleanup-proof.json` |

### 1.2 Authoritative Bindings & Parity (`integrity-verification.json`)

| Artifact | Bytes | SHA-256 | Match |
|---|---:|---|---|
| Contract V2 (`GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_V2_20261122.md`) | `29618` | `4a9d8aab8e0b087824192e3196308b46b8e58cdfc643cfdfcb00b08946f37ced` | `true` |
| Pre-Code Review V2 (`GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_REVIEW_V2_20261122.md`) | `7412` | `bc17bfb9770b7e404fb97b9766885d436801493c52fd64e698e65d7d87072c0b` | `true` |
| Author Delivery (`GI050_03_07_PUBLICATION_AND_GC_IMPLEMENTATION_DELIVERY.md`) | `10097` | `a37f17d008f4620da576d6825ff1896a7bba0f726ab5240a2e7009c172dfc465` | `true` |
| Author Manifest (`gi050-03-07-author-evidence-20261122/MANIFEST.json`) | `13767` | `e218f5e9fce64d3ad76ee7ced4d94039f004ac3d525208a3fffa64ba0179fb78` | `true` |

- `manifest_entry_checks`: `32/32` `ok: true` (`2` contract inputs, `13` Stage 8 deliverables + `$WT7` base check on modified files, `9` Stage 2–4 frozen overlay files identical `$WT7 == $WT8`, `8` author evidence logs).
- `$WT8` vs `$WT7` non-ignored file delta (excluding `.git` worktree pointer and gitignored `logs/`): exact `13` Stage 8 deliverables (`wt8_vs_wt7_delta_matches_13: true`).
- Git worktree isolation: `$WT8=117`, `$WT7=107`, `$WT6=98`, `$WT5=88`, `$WT4=52`, `$WT3=38`, main `go-backend`/`backend`/`frontend` clean (`""`).

---

## 2. Offline Verification (`$WT8`)

### 2.1 Boundary Guards (`qa-python-unified-boundary-guards.log` & `qa-main-head-migration-cleanup-direct.log`)

- `tests/run_unified_boundary_guards.py` inside `$WT8`: **`SUMMARY total=30 failed=1`** — all `29` non-baseline cases `[OK]` (including `runtime_config_boundary`, `route_mounts`, `internal_inventory`, `job_worker`, `m5_build_graph_revision`, `m5_wave3_handoff`, `rbac_catalog_parity`), with **ONLY** pre-existing `[FAIL] migration_cleanup exit=1` (`check_test_stack_reindex.py` & `check_test_stack_services.py`), reproduced identically on `main HEAD` (`MAIN_DIRECT_MC_EXIT=1`).

### 2.2 Python Offline Unit, Rollback & AST Suites

| Suite | Result | Log |
|---|---|---|
| `tests/run_migration_rollback_smoke.py` | **PASS** — `SUMMARY total=13 failed=0`, `CHECK_MIGRATE_PUBLICATION_AND_GC_ROLLBACK_OK` (`EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| `tests/check_publication_and_gc_unit.py` | **PASS** (`CHECK_PUBLICATION_AND_GC_UNIT_OK`, `EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| `tests/check_m5_build_graph_revision.py` | **PASS** (`passed=23 failed=0`, `EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| `tests/check_m5_wave3_handoff.py` | **PASS** (`EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| `tests/check_job_fencing_unit.py` | **PASS** (`JOB_FENCING_UNIT_OK`, `EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| `tests/check_job_worker_unit.py` | **PASS** (`JOB_WORKER_UNIT_OK`, `EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| `tests/check_internal_delegation_unit.py` | **PASS** (`INTERNAL_DELEGATION_UNIT_OK`, `EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| `tests/check_document_registry_tombstone_unit.py` | **PASS** (`DOCUMENT_REGISTRY_TOMBSTONE_UNIT_OK`, `EXIT=0`) | `qa-python-offline-units-and-smoke.log` |
| Stage 8 Python AST Isolation Selfcheck | **PASS** — `STAGE8_PY_AST_SELFCHECK files=7 test_files=3 db_findings=0 real_findings=0 port_findings=0` | `qa-python-stage8-ast-selfcheck.log` |

### 2.3 Frontend Offline & Triple `tsc` (`qa-frontend-offline-and-tsc.log`)

- `tests/identity-client-offline.test.cjs`: `11/11` PASS (`EXIT_IDENTITY=0`).
- `tests/retrieval-mode-cas-offline.test.cjs`: `5/5` PASS (`EXIT_CAS=0`).
- `tsc -p tsconfig.json / tsconfig.app.json / tsconfig.node.json --noEmit --incremental false`: all `EXIT=0`; shared `frontend/node_modules/.tmp/tsconfig.{app,node}.tsbuildinfo` timestamps untouched (`Nov 22 16:35`).

### 2.4 Go `-race` Full Offline Suite (`qa-go-test-race-offline.log`)

- Command: `go test -v -race -count=1 ./...` (real-PG DSN env vars unset)
- Result: `GO_OFFLINE_EXIT=0`, `ok_pkgs=8`, `no_test=4`, `pass=1102`, `skip=18` (`12` `TestP6*` + `6` Real-PG L2 suites), `fail=0`, `0` `DATA RACE`.

---

## 3. Disposable `postgres:16-alpine` Migrations, Schema Check & Real-PG L2 Suites

### 3.1 Stage 4–8 Migration Cycles, `m5a_schema_check.py` & PG Negative Constraints (`qa-pg16-migrations-cycle.log`)

- Exercised `migrate --dry-run -> migrate -> idempotent migrate -> rollback --dry-run -> rollback -> idempotent rollback -> re-migrate` across all 5 scripts (`migrate_add_auth_version.py`, `migrate_add_job_auth_version.py`, `migrate_document_upload_staging.py`, `migrate_job_fencing_epoch.py`, `migrate_publication_and_gc.py`) after `migrate_chunk_revisions.py --action migrate`: all exited `0` (`QA_STAGE8_PG16_MIGRATIONS_OK`).
- `admin/m5a_schema_check.py chunk_revisions`: `✓ schema structure validation passed` (`EXIT=0`, `chunk_revisions` unchanged).
- Negative PG constraint checks (`8/8` passed):
  - `23514` (`check_violation`): `chk_pub_manifest_state`, `chk_pub_gc_ledger_leg`, `chk_pub_gc_ledger_status`, `chk_pub_gc_ledger_attempts_non_negative`.
  - `23505` (`unique_violation`): `uq_pub_manifest_kb_doc_gen`, `uq_pub_manifest_kb_doc_idem`, `uq_doc_pub_kb_doc`, `uq_pub_gc_ledger_manifest_leg`.

### 3.2 All `6/6` Real-PG Go `-race` L2 Suites (`qa-l2-real-pg-all6.log`)

Executed against 6 isolated PG16 databases (`L2_ALL6 passes=6 skips=0 fails=0`, `EC_1..EC_6=0`, `0` `DATA RACE`):

| Suite | Duration | Subtests / Outcome |
|---|---:|---|
| `TestAuthVersionL2RealPG` | `23.28s` | **PASS** (`7/7` subtests `L2_01`–`L2_07`) |
| `TestDocumentLifecycleL2RealPG` | `3.36s` | **PASS** (`0` skip, `0` fail) |
| `TestInternalDelegationL2RealPG` | `0.18s` | **PASS** (`0` skip, `0` fail) |
| `TestRetrievalModeL2RealPG` | `0.27s` | **PASS** (`2/2` subtests) |
| `TestJobFencingL2RealPG` | `0.24s` | **PASS** (`0` skip, `0` fail) |
| `TestPublicationAndGCL2RealPG` | `0.24s` | **PASS** (`0` skip, `0` fail) |

---

## 4. Live Compiled `-race` Go Gateway + `publication_service` + PG16 Adversarial Probes (`P1`–`P6`)

Executed against compiled `-race` Go binary (`127.0.0.1:38471`), Python `publication_service` + `JobService`, and disposable `postgres:16-alpine` (`127.0.0.1:50375`). Gateway stdout (`qa-go-gateway.stdout`, `10866` B) logged all HTTP & internal delegation checks cleanly; gateway stderr (`qa-go-gateway.stderr`) was **`0` bytes** (`0` `DATA RACE`). Structured results saved in `qa-live-publication-probes.json` (`LIVE_QA8_PROBES_OK`):

| Probe | Status | Verified Adversarial Assertions |
|---|---|---|
| **`P1_atomicity_receipt_and_idempotency`** | `ok: true` | Injectable `before_commit_hook` fault rolled back all 4 writes (`document_publications`, `publication_manifests` remained `ready`, `admin_job_targets` remained `running`, `0` audit rows). Rejected `7` bad receipt mutations (`wrong_kb`, `wrong_doc`, `wrong_gen`, `wrong_epoch`, `wrong_digest`, `graph_unreadable`, `unverified_graph_ns`) vs passing positive control. Duplicate `idempotency_key` replay returned exact `(job_id, target_id, publication_ref, generation)` with `replayed=true`; conflicting digest raised `IdempotencyConflictError` with `0` extra mutations. |
| **`P2_auth_version_barrier_and_live_go_401`** | `ok: true` | Revocation-first raised `AuthorizationRevokedError` with `0` writes; concurrent `Barrier(2)` `commit_publication` vs PG `auth_version` bump serialized cleanly (`revoked`), and stale `av=1` JWT against live Go `GET /api/v1/admin/documents/doc-p2b/publication` returned `401 TOKEN_REVOKED`. |
| **`P3_fencing_stale_partial_and_selective_retry`** | `ok: true` | `write_revisions_fenced` rejected stale `expected_source_version` and tombstoned `doc-tomb` (`0` `chunk_revisions` rows); unconfigured optional `vector` published cleanly (`vector_status='skipped'`); multi-target `{doc-p3a, doc-p3b}` publish `A` kept parent `running`; required `graph` failure blocked publish; advanced `chunk_revisions` rejected stale commit (`RevisionDigestMismatchError`) while live Go `GET /publication` returned `stale=true` on `g1`; selective `:retry` (`doc-p3b`) left `doc-p3a` (`succeeded`, `publication_ref`) untouched. |
| **`P4_cancel_vs_publish_barrier_and_orders`** | `ok: true` | Cancel-first yielded `S={}, C={doc-p4a, doc-p4b}` and `commit_publication` raised `JobCancelledError`. Publish-first yielded `S={doc-p4a}, C={doc-p4b}` with `outcome='partial_success'` (`status='cancelled'`), repeat `:cancel` idempotent `200`. Concurrent `Barrier(2)` Go HTTP `:cancel` vs `commit_publication` serialized with `0` deadlocks (`cancel_status=200`, `pub="committed"`). |
| **`P5_pin_gc_dual_and_7_blockers`** | `ok: true` | All `7` single-blocker checks (`NOT_RETIRED_OR_CURRENT`, `RETENTION_NOT_EXPIRED`, `legal_hold` & `history_hold` -> `HOLD_ACTIVE`, `ACTIVE_READER_PIN`, `LIVE_JOB_TARGET`, `LIVE_STAGING_BINDING` via schema-valid `'staged'`/`'bound'` `document_upload_stagings`, and `PG_UNAVAILABLE` fail-closed) yielded `0` deletes. Dual pin-vs-GC barrier (`pin` first -> `ACTIVE_READER_PIN`; `GC` first -> `PIN_STATE_INVALID`) verified cleanly; cleared retired `g1` purged (`full_purged=true`). |
| **`P6_multileg_gc_and_live_go_http`** | `ok: true` | Multi-leg partial failures (`file=done, graph=pending, vector=pending` then `file=done, graph=done, vector=failed`), rerun skipped already-done legs (`calls3=[["vector","vec_p6_g1"]]`) -> `state='purged', full_purged=true`; 3rd rerun on `'purged'` returned `replayed=true, deleted_calls=0`; sibling `g2` untouched `'published'`; missing & incomplete manifests performed `0` deletes. Live `-race` Go `GET /publication` hid `'staging'` (`404 PUBLICATION_NOT_FOUND`), returned `stale=false` matching Python digest then `stale=true` after advancing `chunk_revisions`, and enforced `tombstone=404`, `unauth=401`, `cross_scope=403`, `unknown_sub=404`, `post=405`, `archived_kb=409`. |

---

## 5. QA Evidence Manifest (`15/15` Verified on Disk, `MISMATCHES=[]`)

| File | Bytes | SHA-256 |
|---|---:|---|
| `integrity-verification.json` | `11308` | `1251672dc717b8e519bbf358c7cd953de495707b3b64025305c195a4933f934f` |
| `qa-cleanup-proof.json` | `561` | `99e782731e5c30f265ec79b535cfa49b2fcf887e70adb49214d5c7017137ea5c` |
| `qa-frontend-offline-and-tsc.log` | `5153` | `044945720431492ea260e8e84a26543389e3e81df6ea17814dd5bf906fbd1613` |
| `qa-go-gateway.stderr` | `0` | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |
| `qa-go-gateway.stdout` | `10866` | `67bc5f70d44e0f368badec7631eb524430af898a1782cbf0f080e3c8fdf495a6` |
| `qa-go-test-race-offline.log` | `194509` | `598ce4fcb65a8cb0b79307fe08d98b39f2175cb20f684ce99f15522adc569647` |
| `qa-host-preflight.json` | `189` | `3b13f1b2bddc330ef2e4e3b3df5e525ddd3a1ae812886ba7460e194ff3ea3b44` |
| `qa-l2-real-pg-all6.log` | `2827` | `490114724ea9161028fc9d7bb5298bb5a898bfb7405290036a8a3f9ca30ba7c3` |
| `qa-live-publication-probes.json` | `2999` | `abd87afa8aa4c373520c4d4bbce647192da9abeb0fe78d7740073f69c2ea6db7` |
| `qa-main-head-migration-cleanup-direct.log` | `1506` | `8985f244f270e7f2024848360e254c7af79d8c9b53698546e39d660ffb162ff8` |
| `qa-pg16-migrations-cycle.log` | `34046` | `819add498fb713b6108570a0d524082100ad9632fddaf4250f861fe3a97e40cf` |
| `qa-python-offline-units-and-smoke.log` | `36169` | `384d2181a41caac241bb7e6a7e2d52a95bb50278ac8421d1a170fb5cdb93d64a` |
| `qa-python-stage8-ast-selfcheck.log` | `91` | `ae456a063aec134cfd538fd8430b4ed95e68c69520dd6422610d02cc0e049828` |
| `qa-python-unified-boundary-guards.log` | `76497` | `416b21def510b46d5b1f91f918818661b4362397c5c0053c7fead44350bd2ea3` |
| `run_qa8_live_probes.py` | `62478` | `fd384c66058b19f0f4e55c15885a681d995076f2fc6edcc77683d6b0a6da30ef` |

---

## 6. Explicit `NOT_PROVED` Perimeter (Per Contract §6)

1. **Live external Neo4j / Milvus server mutation and query execution**: Stage 8 verifies the PG publication state machine, leg readability/GC adapters with injectable leg stores/probes, and live Go HTTP gateway `GET /api/v1/admin/documents/{doc_id}/publication`.
2. **`GI-WO-055.01..03`** (end-to-end Cypher/vector retrieval query gates and `F-P06` shared-entity source-attribution projection — scheduled Stage 9).
3. **`GI-WO-060.01..06`** (DocQA persistent `generations` + `stream_events` + SSE revocation cutoff) and **`GI-WO-070.02`** (business audit fail-closed).
4. **Formal `C-PUB` / `C-JOB` / `C-CAP` owner SLA load benchmarks**, offline-skipped **`TestP6*`** (`12` tests without `GI_P6_PG_DSN`), **pre-existing `main HEAD` `CASE migration_cleanup` defect**, and **§7.3 production closure**.
