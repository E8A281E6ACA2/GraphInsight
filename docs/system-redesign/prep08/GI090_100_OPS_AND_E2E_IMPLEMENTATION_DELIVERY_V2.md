# Stage 12 (`GI-WO-090.01..03`, `GI-WO-100.01..03`) V2 Surgical Implementation & Verification Delivery

- **Stage / Work Orders**: Stage 12 Step 12B V2 (`GI-WO-090.01`, `GI-WO-090.02`, `GI-WO-090.03`, `GI-WO-100.01`, `GI-WO-100.02`, `GI-WO-100.03`)
- **Accepted Contract V3**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_V3_20261123.md` (`51696` B, SHA-256 `cdf19012eb2ff8a9b03b4163df3805c9f89d46d913499bb123538abe2b77fd7f`)
- **Accepted Review V3**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_REVIEW_V3_20261123.md` (`8867` B, SHA-256 `3d5aecc92e6f50f81c68181d81819031ed945a73c30f3e0027fc83d02f4fade28`, verdict `ACCEPT_GI_WO_090_100_CONTRACT_FOR_STAGE12B_IMPLEMENTATION`)
- **Independent QA V1 Input**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI090_100_OPS_AND_E2E_INDEPENDENT_QA.md` (`11302` B, SHA-256 `13818cbd70fa175ef4f842e7f239a3ab34bccf55292221570109259698abf8e4`, findings `BLOCKER-12C-01`, `BLOCKER-12C-02`)
- **Preserved Immutable V1 Delivery / Manifest**:
  - `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI090_100_OPS_AND_E2E_IMPLEMENTATION_DELIVERY.md` (`11831` B, SHA-256 `4babed629448ed23a4fe6a7d901108162a469bfafc93ef8dea1a8906a7abb646`)
  - `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi090-100-author-evidence-20261123/MANIFEST.json` (`16157` B, SHA-256 `e086a5223d172bf55e329a3b236414387c52c50619ff80b850c0b0946c5b5d2b`)
- **Isolated Worktree (`$WT12`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi090-100-ops-e2e` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact `$WT11` overlay + `38` Stage 12 deliverables)
- **Base Worktree (`$WT11`, Untouched)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (`160` status entries untouched)
- **V2 Evidence Manifest**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi090-100-author-evidence-20261123-v2/MANIFEST.json` (`18290` B, SHA-256 `57dcbbe1bc1110478913afa2c42bd5d972b0b92f518d416ab32922a85d52b6c1`)
- **Threshold Signoff Status**: `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"`

---

## 1. V2 Surgical Blocker Closures (`BLOCKER-12C-01`, `BLOCKER-12C-02`)

### 1.1 `BLOCKER-12C-01`: Python `open_read_snapshot` Non-Resurrection Parity (`backend/services/read_snapshot.py`)
- **Root Cause**: V1 fixed Go `go-backend/internal/adminstore/read_snapshot.go:OpenReadSnapshot` for `mr.DeleteEpoch != dm.DeleteEpoch`, while Python mirror `backend/services/read_snapshot.py:open_read_snapshot` still allowed a restored document (`delete_epoch=1`, `status='uploaded'`) to pin stale `delete_epoch=0` `publication_manifests` rows in both current (`kb_ids`) and historical replay (`manifest_ids`) resolution paths, and populated `AllowedDocumentSnapshot.delete_epoch` from `doc_row.delete_epoch` instead of `m.delete_epoch`.
- **V2 Code Fix (`backend/services/read_snapshot.py`, `21528` B, SHA-256 `00986348832409ca5b0eb0cb548b589b9576dd3918247cabca87da9e76fb2ed7`)**:
  - Current-publication loop (`L236-237`): Added `if int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0): continue`, matching Go `OpenReadSnapshot` so stale pre-delete manifests cannot populate `resolved_pairs`, `pin_ids`, or `allowed_docs`.
  - Historical `manifest_ids` replay loop (`L285-288`): Added `if int(m.delete_epoch or 0) != int(doc_row.delete_epoch or 0): raise SnapshotManifestInvalidError(...)`, rejecting stale pre-delete manifests explicitly on replay.
  - Snapshot DTO (`L349`): Changed `AllowedDocumentSnapshot.delete_epoch` to `int(m.delete_epoch or 0)` for exact Go parity (`go-backend/internal/adminstore/read_snapshot.go`).

### 1.2 `BLOCKER-12C-02`: Regression Tests + Real-PG16 Cross-Runtime Verification
- **`backend/tests/check_read_gates_and_projection_unit.py` (`30348` B, SHA-256 `58606c646b5cbbebbce6a5c834cbb75f9076a5e225d1a545ccc63c203755c9c4`)**:
  - Updated/added assertions verifying `open_read_snapshot` excludes stale `delete_epoch=0` manifests after restore (`allowed_docs == {}`, `len(pin_ids) == 0`) and raises `SnapshotManifestInvalidError` when replaying `manifest_ids=[m2_stage.manifest_id]` under `doc_row.delete_epoch == 1`.
- **`backend/tests/check_ops_and_e2e_unit.py` (`36134` B, SHA-256 `99636a386779d4a2e9994ae70bced4210015c0057574ea53a6dfb539af57a4d1`)**:
  - Added `_test_restore_non_resurrection_delete_epoch(Session)` exercising `publish (delete_epoch=0) -> tombstone delete (delete_epoch=1) -> restore (status='uploaded', deleted_at=None, delete_epoch=1) -> open_read_snapshot non-resurrection (current empty + replay SnapshotManifestInvalidError) -> rebuild & commit at delete_epoch=1 -> new readable while old remains blocked`.
- **Cross-Runtime Live PG16 Proof**:
  - `py_pg16_ops_baseline.log`: `"pg_dialect": "postgresql"`, `"py_resurrected_current": false`, `"py_resurrected_replay": false`, `"old_blocked_after_rebuild": true`.
  - `cmd_api_live_probes.log`: Live compiled `-race` `cmd/api` `upload -> DELETE -> RESTORE` followed immediately by Python `open_read_snapshot`: `py_resurrected_current=false py_resurrected_replay=false`, `gw_exit=0`, `stderr_bytes=0`.

---

## 2. Complete Stage 12 Deliverables (`38` Files: `36` V1 + `2` V2 Surgical)
- All `36` V1 deliverables (`GI-WO-090.01..03`, `GI-WO-100.01..02`, Go `ops_lifecycle.go`, `server.go`, `handlers.go`, `generations_native.go`, `retrieval_mode_http.go`, `read_snapshot.go`, `ops_e2e_l2_realpg_test.go`, Python `migrate_ops_control_plane.py`, `ops_switchover_service.py`, `ops_drain_service.py`, `ops_reconcile_supervisor.py`, `job_service.py`, `publication_service.py`, `generation_service.py`, `main.py`, `check_migrate_ops_control_plane_rollback_unit.py`, `run_migration_rollback_smoke.py`, Frontend `e2e-journey-state-offline.test.cjs`) remain verified alongside V2 updates to `backend/services/read_snapshot.py`, `backend/tests/check_read_gates_and_projection_unit.py`, and `backend/tests/check_ops_and_e2e_unit.py`. Exact per-file byte sizes and SHA-256 digests are recorded in `gi090-100-author-evidence-20261123-v2/MANIFEST.json`.

---

## 3. Boundary, Freeze Parity & Workspace Hygiene (`0` Violations)
- **Frozen & Read-Only Parity (`17/17` Identical)**: All `9/9` Stage 2–4 frozen files, `config_global_authz.go`, `4` Python `/api/internal/*` route inventory files, `quality_evaluator.py`, `generationSession.ts`, and `docQa.ts` verified SHA-256 identical between `$WT11` and `$WT12` (`FROZEN_PARITY_17_OF_17=PASS`).
- **V1 Immutable Artifacts**: All V1 delivery/conclusion/QA/manifest artifacts confirmed SHA-256 untouched (`V1_ARTIFACTS_UNTOUCHED=PASS`).
- **`doc_qa.py` Boundary**: `STAGE12_AST_PARSE_OK count=14 DOC_QA_ADMIN_IMPORTS=0`, `STAGE12_CLEANUP_AST_FINDINGS=0 files=4`.
- **Workspace & Process Hygiene**: `STAGE12_CONTAINERS=NONE`, `STAGE12_PROCS=NONE`, `WT11_STATUS=160`, `WT12_STATUS=174`, `MAIN_CODE_DIRTY=0`, `TSBUILDINFO=0`, `$WT12/{logs,go-backend/logs,backend/logs}/app.log` size=`0` B.

---

## 4. Post-Final-Edit V2 Verification Matrix (`gi090-100-author-evidence-20261123-v2/`)
1. **Go Offline Full `-race`** (`go test -race -count=1 ./...`, `go_offline_race.log`): **PASS** (`adminstore` `3.773s`, `app` `1.023s`, `config` `1.025s`, `contract` `1.024s`, `graph` `1.026s`, `httpserver` `13.423s`, `orchestrator` `1.115s`, `proxy` `1.024s`, `scope` `1.032s`; `cmd/api`, `authz`, `logger` `[no test files]`; `0` fail, `0` data races, `RC=0`).
2. **Go Real-PG16 `-race` L2 Suite** (`go test -race -v -count=1 ./internal/httpserver -run "L2|TestLiveRaceHTTPGraphGatewayRealPG"`, `go_l2_realpg_race.log`): **PASS** (`32.979s`, `17` top-level tests across `12` Real-PG16 suites + `5` NL2Cypher tests, `9` subtests, `SKIP=0`, `FAIL=0`, `0` races, `RC=0`).
3. **PG16 Stage 4–12 Migrations** (`pg16_migrate_1.log`, `pg16_migrate_2_idem.log`, `pg16_schema_verify.log`, `pg16_rollback.log`, `pg16_migrate_3_reapply.log`): **PASS** across all `8` migrations (`migrate` x2 -> schema/`CHECK`/`UNIQUE`/`IDENTITY`/`'default'` verify -> reverse `rollback` -> re-`migrate`, `RC=0`).
4. **Compiled `-race` `cmd/api` Live Binary Probes Against PG16** (`cmd_api_live_probes.log`): **PASS** (`CMD_API_V2_LIVE_PROBES_OK gw_exit=0 stderr_bytes=0 py_resurrected_current=false py_resurrected_replay=false gen_state=failed err=GENERATION_LOST epoch=2 ev_cnt=1 aud_cnt=1 canary_ledger=0 canary_admin_logs=0`, `RC=0`).
5. **Python Offline & PG16 Checks**:
   - `run_migration_rollback_smoke.py` (`py_rollback_smoke.log`): `SUMMARY total=16 failed=0` (`RC=0`).
   - `check_ops_and_e2e_unit.py` (`py_ops_e2e_unit.log`): `CHECK_OPS_AND_E2E_UNIT_OK` (`RC=0`).
   - Stage 5–11 Python units (`11/11`, `py_stage5_11_units.log`): **ALL PASS** (`READ_GATES_AND_PROJECTION_UNIT_OK` through `DOCUMENT_REGISTRY_TOMBSTONE_UNIT_OK`, `RC=0`).
   - `run_unified_boundary_guards.py` (`py_unified_guards.log`): `SUMMARY total=30 failed=1` (ONLY pre-existing `main HEAD` `CASE migration_cleanup` on `check_test_stack_reindex.py` & `check_test_stack_services.py`; `0` Stage 12 findings).
   - Python PG16 live probes + 6-Q quality & capacity baseline (`py_pg16_ops_baseline.log`): `PYTHON_PG16_OPS_AND_BASELINE_OK` (`py_resurrected_current=false`, `py_resurrected_replay=false`, `old_blocked_after_rebuild=true`; `capacity_probe`: `total_requests=40, error_count=2, error_rate=0.05, p50_ms=0.443, p95_ms=25.001, p99_ms=25.001`; `quality_suite`: `6/6`, `dimension_rates=1.0`, `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"`, `RC=0`).
6. **Frontend Offline & Triple `tsc`** (`frontend_all_offline.log`, `frontend_tsc.log`): `node --test tests/*.test.cjs` -> `# tests 22, # pass 22, # fail 0`; `tsconfig.{json,app.json,node.json} --noEmit --incremental false` -> `0/0/0` errors, `TSBUILDINFO=0`, `RC=0`.
