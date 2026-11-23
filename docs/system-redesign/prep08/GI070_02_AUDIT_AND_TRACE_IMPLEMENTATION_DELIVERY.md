# Stage 11 Step 11B Implementation & Author Verification Delivery (`GI-WO-070.02`)

- **Work Order**: `GI-WO-070.02` (`N-070.02`: Business Action Fail-Closed Audit, Durable Rejection Buffer & Trace Continuity)
- **Contract V3**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md` (`55540` B, SHA-256 `4c2c055991cb67ab23738866c73d7eed48b1286b799f8d3d730147c7204943c2`)
- **Pre-Code Review V3**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_REVIEW_V3_20261123.md` (verdict `ACCEPT_GI_WO_070_02_CONTRACT_FOR_STAGE11B_IMPLEMENTATION`, SHA-256 `5f1c6d43f8ebcfdf1afda7494cc60084193a8c993fcac8593930349af68776fb`)
- **Isolated Worktree (`$WT11`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + `$WT10` overlay)
- **Evidence Directory & Manifest**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-02-author-evidence-20261123/MANIFEST.json` (`15196` B, SHA-256 `57dda025781d25712e82b646773add905c65d58f043cdb73b179168f4d224861`)

---

## 1. Implementation Summary

### 1.1 Schema, Reversible Migration & Idempotency (`audit_event_ledger` + `audit_event_consumptions`)
- Added ORM models `AdminAuditEventLedger` and `AdminAuditEventConsumption` in `backend/admin/models.py` without modifying `admin_logs` or prior tables.
- Added dialect-branched `backend/admin/migrate_audit_event_ledger.py` (`BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` on PostgreSQL 16 vs `INTEGER PRIMARY KEY AUTOINCREMENT` on SQLite; all 5 `CHECK` constraints `ck_audit_event_ledger_{outcome,source_plane,delivery_mode,scope_type}` and `ck_audit_event_consumptions_outcome`; reversible `--action migrate|rollback` and `--dry-run`).
- Registered Case `#15` (`migrate_audit_event_ledger`) in `backend/tests/run_migration_rollback_smoke.py` via `backend/tests/check_migrate_audit_event_ledger_rollback_unit.py`.

### 1.2 Same-Transaction Fail-Closed Audit & Consumer Guard (`F-U01-01`)
- **Go Control Plane (`go-backend/internal/adminstore/`)**:
  - `audit_ledger.go`: `RecordAuditEventTx`, `ClaimAuditEventConsumptionTx`, `ConsumeAuditEventOnce`.
  - `configs_audited.go` + `admin_config_native.go`: `adminConfigAuditedStore` (`CreateConfigWithAudit`, `UpdateConfigWithAudit`, `DeleteConfigWithAudit`, `BatchUpdateConfigsWithAudit` with `ConfigAuditContext`) wired without editing frozen `configs.go`.
  - `document_staging.go` (`BindStagedDocument`, `TombstoneDocument`, `RestoreTombstonedDocument`), `jobs.go` (`CreateJob`, `CreateSystemMaintenanceJob`, `RetryJob`, `CancelJob`), `reindex_queue.go`, `generations.go` (`terminateLockedGenWithFailureTx` with `Outcome: "failed"`, `CreateOrGetGeneration`, `CancelGeneration`), `knowledge_bases.go` (same-TX `insertKBAuditTx` + `SupportsSameTXKBAudit()` + idempotent `KBStatusArchived` no-op guard `ADV-11A-V2-02`), `rbac_bindings.go`, `users.go`, `documents_native.go` (`TraceID` propagation on upload bind).
- **Python Worker Plane (`backend/`)**:
  - `admin/services/audit_ledger_service.py`: `record_audit_event_tx`, `claim_audit_event_consumption_tx`, `consume_audit_event_once`.
  - `services/publication_service.py`: same-TX audit in `commit_publication` (`pub_commit:{manifest_id}` with job/doc tenant+project) and final purge in `reconcile_manifest_gc` (`pub_gc_purge:{manifest_id}:{cleaning_epoch}` with KB tenant+project; skipped on `replayed=True`).
  - `services/generation_service.py`: same-TX audit + `try/except: db.rollback(); raise` in `create_or_get_generation`, `cancel_generation`, and `terminate_revoked_generation` / `_terminate_locked_gen_with_failure`.

### 1.3 3-Tier Rejection Durability & HTTP Audit Endpoints (`F-U02-01`)
- **3-Tier Rejection Sink (`audit_ledger.go`, `config.go`, `authz_middleware.go`, `server.go`)**:
  - Tier 1 `persisted_db`: independent PG TX.
  - Tier 2 `buffered_spill`: POSIX `<spillPath>.lock` sidecar `flock` + `f.Sync()` JSONL bounded by `AuditRejectionSpillMaxBytes` (`4 MiB` default when `<= 0`) & `AuditRejectionSpillMaxLineBytes` (`64 KiB` default when `<= 0`).
  - Tier 3 `AUDIT_DURABILITY_GAP`: increments `DurabilityGapCount`, invokes `AlertHook`, logs redacted `AUDIT_DURABILITY_GAP` on dual failure.
  - `ReplayDurableSpill` quarantines malformed/oversized lines to `<spillPath>.quarantine` (`TORN_SPILL_RECORD_SKIPPED`) and atomically compacts via `<spillPath>.tmp` `os.Rename`; invoked best-effort on server startup in `server.go`.
  - Rejection emission wired across `authz_middleware.go` (all guard/scope denials), `qa_scope.go`, `generations_native.go`, `admin_config_native.go`, `retrieval_mode_http.go`, and `admin_audit_native.go`.
- **Dedicated Audit Endpoints (`admin_audit_native.go`, `handlers.go`)**:
  - `GET /api/v1/admin/audit/events`, `GET /api/v1/admin/audit/events/status`, `POST /api/v1/admin/audit/events/replay` mounted before `buildUnknownAdminHandler()`.
  - `/status` (`logs:read`) and `/replay` (`logs:clean`) use dedicated `AuthorizeGlobalAuditWithAuthVersion` (never `AuthorizeGlobalConfigWithAuthVersion`; frozen `config_global_authz.go` & `config_authz_facts.go` untouched), reject scoped params `400 SCOPE_INVALID`, deny non-global `403 PERMISSION_DENIED`.
  - `/events` enforces header-vs-query conflict `400 KB_CROSS_SCOPE`, explicit coalescing (`X-KB-ID` routes into Case A `kbStore.GetKnowledgeBase` + stage-2 `checkPermissionWithScope`), and Case B `ResolveAuditReadScopesWithAuthVersion` with strict `scope_type` partitioning (`global`, `tenant`, `project`, `kb`) and SQL `scope_type` filtering. Nil store fails closed `503 ADMIN_STORE_UNAVAILABLE`.

### 1.4 Symmetric Redaction & Diagnostic Trace Continuity (`U1`)
- `go-backend/internal/adminstore/audit_redact.go` (`AuditRedactor`) & `backend/core/redaction.py` (stdlib-only, zero `admin.*` imports): `\b`-anchored secret/key regexes, prompt/answer length+sha256 placeholders, structural column preservation, numeric-safe keys preserved.
- `backend/core/logger.py`: removed `val[:2]***val[-2:]` partial leakage; full `[REDACTED]` in `JSONFormatter` and `TextFormatter`.
- `backend/api/routes/doc_qa.py`: zero `admin.*` imports; scrubbed `payload.question` & `item` logs.
- `backend/services/qa_trace_runtime.py` + `backend/admin/services/qa_trace_service.py`: scrubs `question`, `answer_preview`, `*_snapshot`, `error_message`; bounded retry (`max_attempts=2`) + `diagnostic_trace_drop_count` & `DIAGNOSTIC_TRACE_DROPPED`.
- `go-backend/internal/httpserver/middleware.go`: includes `trace_id` in `RequestLogging` without query/body leakage.

---

## 2. Boundary & Freeze Verification (`0` Violations)
- **All `9/9` Stage 2-4 frozen files + `config_global_authz.go` + Python `7`-route internal inventory (`4` files)**: byte-for-byte SHA-256 identical between `$WT10` and `$WT11` (`MISMATCH_COUNT=0`). Exact hashes recorded in `MANIFEST.json`.
- **Stage 11 AST & boundary check**: `PYTHON_STAGE11_AST_0_FINDINGS` across all 13 Python files; `doc_qa.py`, `core/redaction.py`, and `core/logger.py` have `0` `admin.*` imports.
- **Main repo & `$WT3..$WT10`**: clean (`MAIN_CODE_CLEAN`, zero source/test edits in main repo or prior worktrees; all prior V1/V2/V3 contracts & reviews untouched).

---

## 3. Post-Final-Edit Verification Results
1. **Go offline `-race`**: `go test -race -count=1 ./...` -> PASS (`adminstore` `3.276s`, `config` `1.024s`, `contract` `1.023s`, `graph` `1.024s`, `httpserver` `2.842s`, `orchestrator` `1.114s`, `proxy` `1.024s`, `scope` `1.035s`; `0` fail, `0` race; log `go_offline_race.log`).
2. **Real PG16 Go `-race` L2 (`cache.qs.al/library/postgres:16-alpine`)**: `GRAPHINSIGHT_L2_PG_DSN`, `GI_AUTH_VERSION_PG_DSN`, `GI070_L2_PG_DSN` all active -> `go test -race -v -count=1 ./internal/httpserver -run "L2"` -> PASS (`30.030s`, `10/10` L2 suites + `5` NL2Cypher tests passed, `SKIP=0`, `FAIL=0`, `0` race; log `go_l2_realpg_race.log`).
3. **PG16 Migration Idempotency & Rollback**: `migrate` x2 -> `rollback` -> `migrate` against PG16 verified `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` and all 5 `CHECK` constraints (`pg16_migrate_*.log`, `pg16_rollback.log`, `pg16_schema_verify.log`).
4. **Live Compiled `-race` `cmd/api` Probes**: Phase A (PG unreachable -> `401` + `503` buffered to JSONL spill -> torn tail appended) -> Phase B (restart against PG16 -> startup auto-replay + `.quarantine` + HTTP global/tenant/project/kb/revoked matrix + `409 CONFIG_CAS_REQUIRED` + `201` secret redaction + `POST /events/replay`) -> PASS (`cmd_api_live_probes.log`, `pg16_live_canary_scan.log`: `ledger_count=10 canary_ledger=0 canary_admin_logs=0`, `0` data race).
5. **Python Offline & PG16 Checks**:
   - `run_migration_rollback_smoke.py`: `SUMMARY total=15 failed=0` (`py_rollback_smoke.log`).
   - Unit suites: `check_audit_and_trace_unit.py`, `check_python_internal_route_inventory_unit.py`, `check_runtime_config_boundary_unit.py`, `check_publication_and_gc_unit.py`, `check_generation_lifecycle_unit.py`, `check_qa_cost_summary_unit.py` -> ALL PASS (`py_audit_trace_unit.log`, etc.).
   - `run_unified_boundary_guards.py`: `29/30` passed; `1` pre-existing `main HEAD` failure in `CASE migration_cleanup` (`check_test_stack_reindex.py` and `check_test_stack_services.py` only; `py_unified_guards.log`).
   - Python PG16 probe: `PYTHON_PG16_PROBE_OK ledger_id=1` (`py_pg16_probe.log`).
6. **Frontend Offline & Typecheck**: `node --test tests/*.test.cjs` -> `20/20` passed (`frontend_all_offline.log`); triple `npx tsc -p tsconfig.{json,app.json,node.json} --noEmit --incremental false` -> `0/0/0` (`frontend_tsc_*.log`).
7. **Cleanup Verified**: `gi070-pg16-verify` stopped/removed (`NO_STAGE11_CONTAINERS`), `cmd/api` stopped (`NO_CMD_API_PROCS`), `/tmp/gi070-api*` and `/tmp/gi070-live-spill*` removed, `$WT11/tmp` removed, `$WT11/{backend/logs,logs}/app.log` truncated to `0` B.

---

## 4. Explicit `NOT_PROVED` Perimeter
1. External remote SIEM / WORM log sinks and production `T_audit` retention signoff (`C-AUDIT` / `C-OPS`).
2. Generic non-`retrieval_mode` `admin_configs` `expected_version` CAS (`F-U01-03` beyond Stage 2 `retrieval/mode`).
