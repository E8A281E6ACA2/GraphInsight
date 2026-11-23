# Stage 10 Independent QA Report — `GI-WO-060.01`..`GI-WO-060.06` (Persistent DocQA Generations, Stream Replay & Epoch Isolation)

- **Verdict**: `PASS_BOUNDED_STAGE10_060_GENERATIONS_STREAM`
- **Role**: Independent QA Subagent (`gi_independent_qa`)
- **Timestamp (UTC)**: `2026-11-22T19:28:30Z`
- **Isolated Target Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `142` `git status --porcelain=v1` entries)
- **QA Evidence Directory (`$QA10`)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi060-qa-evidence-20261122/`
- **QA Cleanup Proof**: `$QA10/qa-cleanup-proof.json` (`395` bytes, SHA-256 `334d119c5e645cde46bb8ee48e97920dd9c0e7d2f107bdb5dc029b6bac7ba48d`, `ok: true`)
- **QA Manifest**: `$QA10/QA_MANIFEST.json` (`2600` bytes, SHA-256 `76b098b11698d4ede88515f3a605bca23052097bb83c06c38bf4362ebba34a01`, `15/15` verified entries)

---

## 1. Authoritative Input Bindings & Worktree Integrity

All authoritative bindings, Stage 10 deliverables, frozen parity invariants, and worktree isolation boundaries were verified before and after live PG16/gateway execution:

| Artifact | Bytes | SHA-256 | Result |
|---|---:|---|---|
| `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V3_20261122.md` | `27435` | `ae1b53b4be4d9c18b59513608cd5363b19cf0327983f7cd5180db70b1487a48a` | VERIFIED |
| `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_REVIEW_V3_20261122.md` | `4067` | `fbd32590950e24d1ef8121594784f1f1ac1e9e86c1ef77f1c43745e294352e40` | VERIFIED |
| `GI060_GENERATIONS_AND_STREAM_IMPLEMENTATION_DELIVERY.md` | `12032` | `1ab933b21e5545bbbde7ad4b3c29b10ec1e529e92aa8b9f855a0f5590e599eca` | VERIFIED |
| `gi060-author-evidence-20261122/MANIFEST.json` | `12492` | `84da7a6cc37917bd05b2927dc402e9513fa01881a9802757403be8124b4c334e` | VERIFIED (`35/35`) |

- **Manifest & Delta Integrity**: Recomputed byte sizes and SHA-256 digests across all `35/35` author manifest entries (`2` contract inputs, `16` Stage 10 deliverables including `middleware.go` `Unwrap()`, `9` Stage 2–4 frozen files matching byte-for-byte `$WT9 == $WT10` incl. `identity-client-offline.test.cjs`, and `8` author logs) with `0` mismatches (`integrity-verification.json`, re-checked in `qa-cleanup-proof.json`).
- **Route Inventory & Worktree Isolation**: `check_python_internal_route_inventory_unit.py` and `backend/api/routes/doc_qa_internal.py` remain byte-for-byte identical between `$WT9` and `$WT10` (`7` routes untouched). `git status --porcelain=v1` counts: `wt10=142`, `wt9=130`, `wt8=117`, `wt7=107`, `wt6=98`, `wt5=88`, `wt4=52`, `wt3=38`, main repo `go-backend`/`backend`/`frontend` = `0` dirty entries.

---

## 2. Independent Verification Results (`OV10-01` .. `OV10-07` & Probes `G1`..`G6`)

### 2.1 Offline Regression, AST Isolation & Boundary Guards (`OV10-06`, `OV10-07`)
- **Go Offline `-race` Suite** (`qa-go-test-race-offline.log`): `env -u DATABASE_URL ... go test -v -race -count=1 ./...` exited `0`: `8` packages `ok`, `4` `[no test files]`, `351` top-level `--- PASS:` (`1111` total `PASS` lines including subtests), `21` `SKIP` (`9` Real-PG L2 suites run separately in §2.2 + `12` `TestP6*` requiring `GI_P6_PG_DSN`), `0` fail, `0` `WARNING: DATA RACE`.
- **Frontend Offline & Triple `tsc`** (`qa-frontend-offline-and-tsc.log`): `identity-client-offline.test.cjs` `11/11` (`EXIT=0`), `retrieval-mode-cas-offline.test.cjs` `5/5` (`EXIT=0`), `generation-epoch-offline.test.cjs` `4/4` (`EXIT=0`, `20/20` total); `tsc -p tsconfig.json`, `tsconfig.app.json`, and `tsconfig.node.json` (`--noEmit --incremental false`) all exited `0`; `tsconfig.*.tsbuildinfo` mtimes untouched (`Nov 22 16:35`).
- **Python Offline Units & Rollback Smoke (`14/14` scripts)** (`qa-python-offline-units-and-smoke.log`): All `14` scripts exited `0`:
  - `tests/run_migration_rollback_smoke.py`: `SUMMARY total=14 failed=0` (incl. `CHECK_MIGRATE_GENERATIONS_AND_STREAMS_ROLLBACK_OK`)
  - `tests/check_generation_lifecycle_unit.py`: `GENERATION_LIFECYCLE_UNIT_OK`
  - `tests/check_migrate_generations_and_streams_rollback_unit.py`: `CHECK_MIGRATE_GENERATIONS_AND_STREAMS_ROLLBACK_OK`
  - `tests/check_python_internal_route_inventory_unit.py`: `PYTHON_INTERNAL_ROUTE_INVENTORY_UNIT_OK`
  - Plus `check_read_gates_and_projection_unit.py`, `check_quality_baseline_unit.py`, `check_retrieval_orchestrator_unit.py`, `check_runtime_config_boundary_unit.py`, `check_internal_delegation_unit.py`, `check_publication_and_gc_unit.py`, `check_m5_build_graph_revision.py` (`passed=23 failed=0`), `check_job_fencing_unit.py`, `check_job_worker_unit.py`, `check_document_registry_tombstone_unit.py` (all `*_OK`).
- **Stage 10 AST Isolation Selfcheck** (`qa-python-stage10-ast-selfcheck.log`): `STAGE10_PY_AST_SELFCHECK files=6 test_files=3 db_findings=0 real_findings=0 port_findings=0`.
- **Unified Boundary Guards vs `main HEAD`** (`qa-python-unified-boundary-guards.log`, `qa-main-head-migration-cleanup-direct.log`): `$WT10` ran `SUMMARY total=30 failed=1` (`29/30` `[OK]`, ONLY `[FAIL] migration_cleanup exit=1`); direct execution on `main HEAD` reproduced identical pre-existing `check_test_stack_reindex.py` / `check_test_stack_services.py` errors (`MAIN_DIRECT_MC_EXIT=1`).

### 2.2 Disposable `postgres:16-alpine` Part A: 6-Migration Cycles, PG Constraints & All `9/9` Go `-race` L2 Tests (`OV10-01`, `OV10-07`)
- **Migrations & Negative Constraints** (`qa-pg16-migrations-and-constraints.log`): Against fresh isolated `postgres:16-alpine` `qa_mig_db` (`GRAPHINSIGHT_BACKEND_ENV_FILE=/dev/null`):
  - Executed forward migrate across all `6` Stage 4–10 scripts + `migrate_chunk_revisions.py` + `admin/m5a_schema_check.py chunk_revisions` (`✓ schema structure validation passed`), full reverse-order rollback across all `6` Stage 4–10 scripts (`docqa_stream_events` before `docqa_generations`), and re-migration cleanly.
  - Verified PG `23514` (`docqa_generations_bad_state`, `docqa_generations_attempt_0`, `docqa_stream_events_seq_0`, `docqa_stream_events_bad_kind`), PG `23505` (`uq_docqa_stream_events_terminal` blocking a 2nd terminal event on the same stream, `uq_docqa_stream_events_stream_seq`, `uq_docqa_gen_scope_idem`), and blank `idempotency_key` normalized to `NULL` permitting multiple `NULL`-key generations (`PG_NULL_IDEM_MULTI_OK`).
- **All `9/9` Real-PG Go `-race` L2 Suites** (`qa-l2-real-pg-all9.log`): Executed each test against its own isolated PG16 database under `-race -count=1`:
  - `TestAuthVersionL2RealPG` (`22.76s`), `TestDocumentLifecycleL2RealPG` (`3.35s`), `TestInternalDelegationL2RealPG` (`0.19s`), `TestRetrievalModeL2RealPG` (`0.27s`), `TestJobFencingL2RealPG` (`0.25s`), `TestPublicationAndGCL2RealPG` (`0.26s`), `TestReadGatesAndProjectionL2RealPG` (`0.21s`), `TestLiveRaceHTTPGraphGatewayRealPG` (`0.28s`), `TestGenerationsAndStreamL2RealPG` (`0.38s`)
  - Result: **`PASS=9 SKIP=0 FAIL=0`**, `0` `WARNING: DATA RACE`.

### 2.3 Live Compiled `-race` `cmd/api` Gateway + `generation_service` + PG16 Adversarial Probes (`G1`–`G6`)
Recorded in `$QA10/qa-live-generations-probes.json` (`QA10_LIVE_PROBES_ALL_OK`), `$QA10/qa-go-gateway.stdout`, and `$QA10/qa-go-gateway.stderr` (`0` bytes, `GW_EXIT=0`, `0` `DATA RACE`):
- **`G1` (`F-G04-01`, `BLOCKER-10A-03`)**: Live `POST /api/v1/docqa/generations`: create (`201`) + same `(principal, kb, K, fingerprint)` replay (`200`, `replayed=true`, same `generation_id`/`stream_id`); conflicting fingerprint -> `409 IDEMPOTENCY_CONFLICT`; `regenerate=true` rotates/links `parent_generation_id`, `attempt=2`, distinct `stream_id`, and idempotent retry (`replayed=true`); multi-KB `POST` -> `400 SCOPE_INVALID`; revoked user replaying `K` -> `401 TOKEN_REVOKED` (`0` old content).
- **`G2` (`F-G03`, `F-G05-01..04`, `BLOCKER-10A-01`)**: Live `GET /api/v1/docqa/generations/{id}/events`: exact check order `401 -> 400 syntax -> 403/404 -> 410 STREAM_EXPIRED -> 400 last_seq > high_water_seq` (`[401, 400, 403, 404, 400]`, blocking `high_water_seq` oracle for `Q`); live SSE `?last_seq=2` via `middleware.go::Unwrap()` + `resolveHTTPFlusher` caught `seq 3..5` plus missed-notification `seq 6` `completed` (`[3, 4, 5, 6]`, `0` dupes, `0` `X_ONLY`); truncated & retention-expired streams -> `410 STREAM_EXPIRED`; missing terminal event -> `500 STREAM_INTEGRITY_ERROR`; persist-before-send DB failure -> `StreamPersistError` (`0` delta bytes emitted, `state='failed'`, `error_code='STREAM_PERSIST_FAILED'`).
- **`G3` (`F-G02-01..06`, `F-G05-05`, `BLOCKER-10A-02`)**: `renew_generation_lease_fenced` extended `lease_expires_at` without advancing `no_progress_deadline`, hitting `NO_PROGRESS_TIMEOUT`; active progress hit `DEADLINE_EXCEEDED`; expired lease hit `GENERATION_LOST`; valid finish won reaper (`0` reaper rows); `cancel_generation` preserved `completed`/`failed`/`cancelled`; concurrent barrier (`complete_generation_fenced` vs `cancel_generation`) completed with `0` deadlocks and `barrier_terminal_count=1`.
- **`G4` (`F-A02`, `§G1`/`§A4`)**: Monotonic `SenderPermit` cut off cleanly at `now >= deadline_monotonic` (`105.0` and `105.5`); live `-race` `cmd/api` SSE stream hit by mid-stream `auth_version` bump emitted `["started", "text_delta", "error"]` (`AUTHORIZATION_REVOKED`) and exited (`0` post-cutoff frames), transitioning generation to `state='failed', error_code='AUTHORIZATION_REVOKED'` (not `"REVOKED"`); `terminate_revoked_generation(..., quarantine_after_seq=1)` quarantined tail `seq=2`; `:cancel` returned `401 TOKEN_REVOKED` without masking failure; completed-before-revocation stayed `completed` while replay returned `401`.
- **`G5` (`ADV-9D-01`)**: `run_generation_with_read_snapshot` bound Stage 9 PG16 `ReadSnapshot` (`evidence_manifest_json` included only `doc-g5-pub`, `0` `SECRET1`), released all `publication_reader_pins` in `finally` (`pins_unreleased_after_finally=0`), and aborted cleanly on pin expiry (`SNAPSHOT_EXPIRED`) and document tombstone (`DOCUMENT_TOMBSTONED`).
- **`G6` (`GI-WO-060.06` & Slow-Client `-race`)**: `generation-epoch-offline.test.cjs` (`4/4` pass) + `TestGenerationSSEMissedNotifySlowClientAndPermitCutoff` under `-race` passed cleanly (`0` `DATA RACE`), alongside live `-race` `cmd/api` SSE (`qa-go-gateway.stderr` = `0` B).

---

## 3. Explicit `NOT_PROVED` Perimeter (§6)

1. Live external LLM vendor streaming API calls and un-deliverable OS TCP kernel socket bytes flushed prior to `SenderPermit` / `Write()` cutoff (`§A4`).
2. Formally signed `C-CAP` (`N-030.02`: frozen `T_auth`, slow-client buffer limit `B`, `no_progress` / `absolute_deadline` / retention windows & clock tolerance) owner receipts.
3. `GI-WO-070.02` (business audit fail-closed + trace continuity) and live Chromium Playwright UI E2E for Stage 10 stream UI (`Stage 10B/10C` tests TS via `node:test` + triple `tsc`).
4. Offline-skipped `TestP6*` (`12` tests skipped because `GI_P6_PG_DSN` unset), pre-existing `main HEAD` `CASE migration_cleanup` failure (`check_test_stack_reindex.py`, `check_test_stack_services.py`), and §7.3 production acceptance.

---

## 4. Hygiene & Post-Cleanup Proof

- `$QA10/qa-cleanup-proof.json` (`395` B, SHA-256 `334d119c5e645cde46bb8ee48e97920dd9c0e7d2f107bdb5dc029b6bac7ba48d`) verified `ok: true`: `0` `gi0*` Docker containers, `0` `gi0*` Docker networks, `0` `/tmp/gi060*` leftover files, `0` lingering `gi060`/`cmd/api` processes, `0` static secret findings across `$QA10`, `35/35` author manifest items intact (`0` errors), and clean git isolation (`wt10=142`, `wt9=130`, `main_code_entries=0`).
- `$QA10/QA_MANIFEST.json` (`2600` B, SHA-256 `76b098b11698d4ede88515f3a605bca23052097bb83c06c38bf4362ebba34a01`) verified `15/15` entries (`sha256` + `bytes`).
