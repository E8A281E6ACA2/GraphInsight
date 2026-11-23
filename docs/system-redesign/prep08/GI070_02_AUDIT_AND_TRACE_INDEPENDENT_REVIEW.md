# Stage 11 (`GI-WO-070.02`) Independent Non-Author Post-Implementation Review

- **Stage / Work Order**: Stage 11 (`GI-WO-070.02` — Business Action Fail-Closed Audit, Durable Rejection Buffer & Trace Continuity)
- **Target Worktree (`$WT11`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Authoritative Contract V3**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md` (`55540` B, `331` lines, SHA-256 `4c2c055991cb67ab23738866c73d7eed48b1286b799f8d3d730147c7204943c2`)
- **Accepted Pre-Code Review V3**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_REVIEW_V3_20261123.md` (`6493` B, `39` lines, SHA-256 `5f1c6d43f8ebcfdf1afda7494cc60084193a8c993fcac8593930349af68776fb`, verdict `ACCEPT_GI_WO_070_02_CONTRACT_FOR_STAGE11B_IMPLEMENTATION`)
- **Review Date**: 2026-11-23
- **Reviewer Identity**: `gi_nonauthor_reviewer` (read-only non-author review agent; `0` `/root*` identity reuse; `0` edits to source, tests, worktrees, author evidence, or QA evidence; `0` Docker/SQL/build/business-test invocations)
- **Final Verdict**: **`ACCEPT_BOUNDED_STAGE11_070_02_AUDIT_TRACE`**

---

## 1. Executive Summary & Verdict Rationale

Independent read-only inspection of all `$WT11` source changes (`40` non-ignored files vs `$WT10`), all Stage 11 authoritative artifacts (`Contract V3`, `Review V3`, Operator Delivery, Author `MANIFEST.json` `80/80` hashes, Independent QA Report, `QA_MANIFEST.json` `22/22` hashes, `qa-cleanup-proof.json`, and `qa-live-audit-trace-probes.json`), and raw Go/Python/PG16/frontend/gateway evidence logs confirms that Stage 11 satisfies `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md` (`OV11-01`..`OV11-07`) with **zero open blockers**.

All pre-code V2 fixes (`BLOCKER-11A-V2-01` dedicated global audit authz without touching `config_global_authz.go` or frozen `config_authz_facts.go`; `X-KB-ID` coalescing into Case A; strict `scope_type` partitioning in `ResolveAuditReadScopesWithAuthVersion`; dual-dialect PG16 `IDENTITY` vs SQLite `AUTOINCREMENT` DDL; 3-tier rejection durability with `<spillPath>.lock`, `fsync`, `<spillPath>.quarantine`, and per-batch atomic compaction; deterministic `TOKEN_CANARY`/`PROMPT_CANARY` redaction; bounded QA trace retry + `diagnostic_trace_drop_count`) are faithfully implemented, exercised against real PG16 under `-race` and a live `cmd/api` gateway, and verified without host leakage.

---

## 2. Authoritative Artifact Hashes, Worktree Delta & Parity Checks

### 2.1 Stage 11 Artifact Inventory (Observed Directly on Disk)

| Artifact | Path (under `docs/system-redesign/prep08/`) | Bytes | Lines | SHA-256 | Notes |
|---|---|---:|---:|---|---|
| Contract V3 | `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md` | `55540` | `331` | `4c2c055991cb67ab23738866c73d7eed48b1286b799f8d3d730147c7204943c2` | Authoritative contract |
| Pre-Code Review V3 | `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_REVIEW_V3_20261123.md` | `6493` | `39` | `5f1c6d43f8ebcfdf1afda7494cc60084193a8c993fcac8593930349af68776fb` | `ACCEPT_GI_WO_070_02_CONTRACT_FOR_STAGE11B_IMPLEMENTATION` |
| Operator Delivery | `GI070_02_AUDIT_AND_TRACE_IMPLEMENTATION_DELIVERY.md` | `10202` | `73` | `065038b9e488822360b0cd540ead075b82cea660357d73c70504d27f1af0e599` | Declares `40` `$WT11` deliverables |
| Author Manifest | `gi070-02-author-evidence-20261123/MANIFEST.json` | `15196` | `369` | `57dda025781d2712e82b646773add905c65d58f043cdb73b179168f4d224861` | `80/80` entries verified (`mismatches=[]`) |
| QA Report | `GI070_02_AUDIT_AND_TRACE_INDEPENDENT_QA.md` | `11656` | `75` | `85efa534e07005202252d4fa3286970fee81ec0ceb694685c0480c1f87cc1fa7` | `PASS_BOUNDED_STAGE11_070_02_AUDIT_TRACE` (`gi_independent_qa (antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e)`) |
| QA Manifest | `gi070-02-qa-evidence-20261123/QA_MANIFEST.json` | `7269` | `142` | `c0f7e1950aa6c8ad5f6e3dfad841a55832405cac74c9e5f30d295a798c8f98e6` | `22/22` entries verified (`mismatches=[]`) |
| QA Cleanup Proof | `gi070-02-qa-evidence-20261123/qa-cleanup-proof.json` | `203` | `8` | `1369fdbce80de76a343f55e3edc458a8f536c36169bb4ec6a7c6a9ea26f69943` | `ok: true`, `gi_containers: []`, `gi_networks: []`, `tmp_stage11_gi070_02: []`, `historical_tmp_gi0_preserved_count: 28`, `lingering_procs: []` |
| QA Live Probes JSON | `gi070-02-qa-evidence-20261123/qa-live-audit-trace-probes.json` | `1580` | `60` | `5233fbbc9e495411fa88eceff1586f9d0d6f979572cad90860a689b51e6c25e2` | `QA11_LIVE_PROBES_ALL_OK: true` |

### 2.2 Worktree Isolation, Frozen Files & Static Boundary Parity

- **Git Worktree Counts**: `$WT10` (`antigravity-gi060-generations-stream`) = `142` status entries (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`); `$WT11` (`antigravity-gi070-02-audit-trace`) = `160` status entries (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`); main repo code dirty entries (`go-backend backend frontend`) = `0`. Exact `$WT11` vs `$WT10` delta = `40` files matching `MANIFEST.json` deliverables `1:1`.
- **Stage 2–4 Frozen Files + Global Config Authz + 7-Route Inventory**: All `9/9` Stage 2–4 frozen files, `go-backend/internal/adminstore/config_global_authz.go` (`ac7766b5...`), and the `4` Python internal-route inventory files are byte-identical between `$WT10` and `$WT11` (`FROZEN_AND_GLOBAL_CFG_MISMATCHES: []`).
- **Python Boundary Discipline**: `backend/core/redaction.py` and `backend/core/logger.py` use stdlib only with zero `admin.*` imports; `backend/api/routes/doc_qa.py` has zero `admin.*` imports (verified statically by `check_audit_and_trace_unit.py` AST walk and `check_runtime_config_boundary_unit.py`).
- **Role Separation & Identity Check**: `grep -rnE '/root|root@'` across all Stage 11 delivery, QA, author manifest, and QA evidence files returned `NO_ROOT_MATCH`.

---

## 3. Code & Architecture Audit Findings (`OV11-01` .. `OV11-06`)

### 3.1 `OV11-01`: Dual-Dialect Additive Schema & Migration Parity
- `backend/admin/models.py` adds `AdminAuditEventLedger` (`audit_event_ledger`) and `AdminAuditEventConsumption` (`audit_event_consumptions`) leaving `admin_logs` and all Stage 1–10 tables untouched.
- `backend/admin/migrate_audit_event_ledger.py` cleanly branches DDL by dialect: PostgreSQL emits `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` and `TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP`, while SQLite emits `id INTEGER PRIMARY KEY AUTOINCREMENT` and `DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP`; `actor_id` is nullable without FK to `admin_users`; all `5` `CHECK` constraints (`ck_audit_event_ledger_{outcome,source_plane,delivery_mode,scope_type}`, `ck_audit_event_consumptions_outcome`), unique constraints, and indexes are created idempotently and dropped in reverse order on `--rollback`.
- Verified in QA PG16 log (`qa-pg16-migrations-and-constraints.log`): Stage 4–11 + `chunk_revisions` forward migrate x2 idempotent pass, `pg_get_constraintdef` inspection, `PG_23514` (`5/5` rejected invalid enum values) + `PG_23505` (`event_id` and `(consumer_id, event_id)` uniqueness), reverse rollback across all stages, re-migrate, plus `run_migration_rollback_smoke.py` (`15/15` pass, `failed=0`).

### 3.2 `OV11-02`: Same-TX Fail-Closed Audit & Single-Effect Consumer Idempotency (`F-U01-01`)
- **Go Store (`$WT11/go-backend/internal/adminstore/`)**:
  - `audit_ledger.go:409-485`: `RecordAuditEventTx` inserts via `INSERT INTO audit_event_ledger (...) VALUES (...) ON CONFLICT (event_id) DO NOTHING RETURNING id` (omitting `id` so PG `GENERATED ALWAYS AS IDENTITY` succeeds); `ClaimAuditEventConsumptionTx` / `ConsumeAuditEventOnce` gates side effects atomically inside the same `sql.Tx` and rolls back both claim and effect on error.
  - Authoritative mutations verified in same `tx` prior to `tx.Commit()`: `document_staging.go` (`BindStagedDocument`, `TombstoneDocument`, `RestoreTombstonedDocument`—with `BindStagedDocument`'s `defer` invoking `tx.Rollback()` + `rollbackArtifact()` when `RecordAuditEventTx` fails), `jobs.go` (`CreateJob`, `CreateInternalDelegatedJob`, `RetryJob`, `CancelJob`—with idempotent early returns at lines `821` and `921` emitting `0` spurious rows), `reindex_queue.go`, `generations.go` (`CreateOrGetGeneration`, `terminateLockedGenWithFailureTx` recording `generation_revoked_terminated` / `generation_reaped_failed`, and `CancelGeneration` returning `gen, ErrAuthVersionRevoked` after committing revoked termination), `knowledge_bases.go` (`SupportsSameTXKBAudit` + `insertKBAuditTx` emitting `admin_logs` + `audit_event_ledger` inside TX, avoiding duplicate post-commit `recordKBAudit` in `admin_knowledge_bases_native.go`, and skipping audit on idempotent `ArchiveKnowledgeBase` / `DeleteKnowledgeBase` no-op paths), `rbac_bindings.go`, `users.go` (`insertUserAuditLog`, `insertAuthAuditLog`), and `configs_audited.go` (`Create/Update/Delete/BatchUpdateConfigWithAudit` preserving `configs.go` and `retrieval_mode_cas.go` untouched).
- **Python Store & Services**:
  - `audit_ledger_service.py` mirrors dual-dialect `ON CONFLICT DO NOTHING RETURNING id` (`_has_returning_id_support`) and transactional `consume_audit_event_once`.
  - `publication_service.py` commits `commit_publication` and `reconcile_manifest_gc` (`line 1427`, `pub_gc_purge:<manifest_id>:<epoch>`) inside the same DB transaction (`db.commit()`), keeping `replayed` early-returns side-effect-free.
  - `generation_service.py` emits `generation_created`, `generation_cancelled`, and `_terminate_locked_gen_with_failure` (`generation_revoked_terminated` / `generation_reaped_failed`) inside the generation state transition transaction.

### 3.3 `OV11-03`: 3-Tier Rejection Durability, Torn-Tail Quarantine & Per-Batch Compaction (`F-U02-01`)
- `audit_ledger.go` implements strict 3-tier rejection recording (`RecordRejectionAudit`) without downgrading HTTP denial codes:
  1. `persisted_db`: independent non-blocking PG transaction (`source_plane="go_control"`, `delivery_mode="independent_tx"`).
  2. `buffered_spill`: sidecar `flock` (`<spillPath>.lock`, `0o600`, `syscall.LOCK_EX`), quota defaults (`4194304` B / `65536` B when `<= 0`), redacted JSONL `O_APPEND` + `f.Sync()` + parent directory `fsync`.
  3. `AUDIT_DURABILITY_GAP`: increments `DurabilityGapCount` and emits structured `slog.Error` alert `AUDIT_DURABILITY_GAP` on dual fault (`DB down` + spill failure/quota exceeded/unconfigured path).
- `ReplayDurableSpill` (`batchSize=100`, `source_plane="spill_replay"`, `delivery_mode="spill_replay"`): separates unparseable/oversized lines into `<spillPath>.quarantine` (`f.Sync()` + dir `fsync` + `TORN_SPILL_RECORD_SKIPPED` warning), inserts valid batches idempotently (`ON CONFLICT (event_id) DO NOTHING`), and atomically compacts `<spillPath>` after each committed batch via `<spillPath>.tmp` + `Sync()` + `os.Rename` + dir `fsync`.
- Live PG16 + `cmd/api` gateway probes (`qa-live-probes-runner.py` Phases `1`, `1b`, `2`) proved PG-down spill (`401`, `3+` lines + `105` valid + `1` torn tail), dual-fault `AUDIT_DURABILITY_GAP` (`401`, `gap_count=1,2`), startup multi-batch replay (`108` replayed, `1` quarantined in `.quarantine`, `0`-byte compacted spill), idempotent duplicate skip, and clean post-quarantine `O_APPEND` replay (`remaining_lines=0`), all with `0`-byte gateway `.stderr`.

### 3.4 `OV11-04` & `OV11-05`: Zero-Canary Redaction, QA Trace Continuity & Fail-Closed Audit Endpoints
- **Symmetric Redaction (`audit_redact.go`, `core/redaction.py`, `core/logger.py`, `logs.go`, `doc_qa.py`, `middleware.go`)**: Sensitive keys redact to `"[REDACTED]"`; prompt/answer keys redact to `"[REDACTED_TEXT len=<N> sha256=<12hex>]"`; inline patterns scrub `Bearer`, compact JWT, `\b`-anchored key prefixes, URI credentials, inline assignments, and runtime-registered secrets while preserving structural columns (`event_id`, `trace_id`, `resource_id`, etc.) and numeric token counters (`prompt_tokens`). `SensitiveDataFilter` emits full `[REDACTED]` (no `[:2]***[-2:]` leakage) in both `JSONFormatter` and `TextFormatter`. `doc_qa.py` no longer passes raw `"question": payload.question` or `"item": item`. `RequestLogging` logs `"trace_id"` without query strings or bodies.
- **QA Trace Continuity (`qa_trace_runtime.py`, `qa_trace_service.py`)**: Retries `qa_trace_service.create_trace(db, payload)` up to `max_attempts=2`, scrubs snapshots/error/question/answer before persistence and inside `QATraceService.create_trace`, and increments `diagnostic_trace_drop_count` + logs `"DIAGNOSTIC_TRACE_DROPPED"` when dropped (verified in `check_audit_and_trace_unit.py` and QA PG16 trigger test `trace_drop_count=1`).
- **Fail-Closed `/api/v1/admin/audit/events*` (`admin_audit_native.go`, `audit_ledger.go`)**:
  - Dedicated `AuthorizeGlobalAuditWithAuthVersion` enforces active user, live `auth_version` (`401 TOKEN_REVOKED` vs `INVALID_TOKEN`/`TOKEN_EXPIRED`/`UNAUTHORIZED`), and unexpired global `logs:read`/`logs:clean` binding (`403 PERMISSION_DENIED` for scoped `project_admin`/`kb_admin`, `400 SCOPE_INVALID` on scope headers/queries, `503 ADMIN_STORE_UNAVAILABLE` if store nil, **`200 OK`** for `super_admin`).
  - `GET /api/v1/admin/audit/events` explicitly coalesces `effKB`, `effTenant`, `effProject`: header-only `X-KB-ID` routes into Case A (`kbStore.GetKnowledgeBase` -> `404 KB_NOT_FOUND` / `400 KB_CROSS_SCOPE` / Stage-2 `checkPermissionWithScope` -> `403 PERMISSION_DENIED` / strict `kb_id` filter); Case B (`effKB == ""`) runs `ResolveAuditReadScopesWithAuthVersion` strictly partitioning `global`, `tenant`, `(tenant, project)`, and `(tenant, project, kb)` bindings (`kb`-only callers filtering `?tenant_id=`/`?project_id=` or out-of-scope filters receive `403 PERMISSION_DENIED`). Every denial emits `RecordRejectionAudit` and sets `X-GraphInsight-Route-Owner: go-native` + `X-Trace-Id`.

---

## 4. Verification Evidence & Pre-Existing Baseline Accountability (`OV11-07`)

| Suite / Gate | Observed Result | Notes |
|---|---|---|
| Go offline `-race` (`go test -race -count=1 ./...`) | **PASS** (`adminstore`, `config`, `contract`, `graph`, `httpserver`, `orchestrator`, `proxy`, `scope` all `ok`; `0` failures) | Real-PG L2 tests skip offline when `GRAPHINSIGHT_L2_PG_DSN` unset |
| Go Real-PG16 `-race` L2 (`qa-l2-real-pg-all11.log` + `qa-go-test-httpserver-l2-realpg.log`) | **PASS** (`11/11` L2 suites + `15/15` `httpserver` tests; **`SKIP=0`**, **`FAIL=0`**) | Includes new `TestAuditAndTraceL2RealPG` + all Stage 2–10 L2 suites |
| Python Stage 11 & Migration Units | **PASS** (`check_audit_and_trace_unit.py`, `check_migrate_audit_event_ledger_rollback_unit.py`, `run_migration_rollback_smoke.py` `15/15`, `check_qa_cost_summary_unit.py`, `check_python_internal_route_inventory_unit.py`, `check_runtime_config_boundary_unit.py`, `check_generation_lifecycle_unit.py`, `check_publication_and_gc_unit.py`, etc.) | AST check `PYTHON_STAGE11_AST_0_FINDINGS` |
| Python Unified Boundary Guards (`run_unified_boundary_guards.py`) | **`29/30` PASS; `1/30` FAIL (`migration_cleanup`)** | Pre-existing `main HEAD` baseline failure in untouched `check_test_stack_reindex.py`/`check_test_stack_services.py` verified by `qa-main-head-migration-cleanup-direct.log`; `0` Stage 11 regressions |
| `check_docqa_reasoning_profile_unit.py` | **FAIL (pre-existing `main HEAD` baseline)** | `87f5c125...` byte-identical across `main HEAD`, `$WT10`, and `$WT11`; fails with `TypeError: handle_doc_qa() missing 1 required keyword-only argument: 'scope'` from Stage 9 signature change |
| Frontend Offline + `tsc` (`qa-frontend-offline-and-tsc.log`) | **PASS** (`20/20` TAP tests pass, `fail=0, skip=0`; `TSC_JSON_OK`, `TSC_APP_OK`, `TSC_NODE_OK`, `NO_TSBUILDINFO`) | Zero untracked `.tsbuildinfo` artifacts |
| Live PG16 + `cmd/api` Gateway Probes (`qa-live-audit-trace-probes.json`) | **PASS** (`QA11_LIVE_PROBES_ALL_OK: true`, `canary_hits` = `0` across `ledger`, `admin_logs`, `qa_traces`, `spill`, `.quarantine`; gateway `.stderr` = `0` bytes across Phases `1`/`1b`/`2`) | Dedicated disposable PG16 only |

---

## 5. Explicit `NOT_PROVED` Perimeter (Preserved Unaltered)

1. **External Remote SIEM / WORM / Retention Signoff (`C-AUDIT` / `C-OPS`)**: Production `T_audit` retention schedule, external SIEM shipping, and hardware WORM storage remain outside Stage 11 scope.
2. **Generic Config `expected_version` CAS (`F-U01-03` Beyond `retrieval/mode`)**: `retrieval/mode` CAS (`retrieval_mode_cas.go`) remains intact and verified; generic non-`retrieval_mode` `admin_configs` `expected_version` CAS still awaits `C-API`/`C-DATA` owner signoff and is not claimed proved here.
3. **Physical Storage Power-Loss**: Durable spill crash recovery proves POSIX `flock` + `f.Sync()` + dir `fsync` + `<spillPath>.quarantine` + atomic `os.Rename` under real PG16 tests, not storage controller firmware power-loss.
4. **Live External LLM / Production / Shared-Dev Traffic**: All checks used disposable PG16 containers, local HTTP/Python test harnesses, and synthetic `TOKEN_CANARY`/`PROMPT_CANARY` strings; zero real secrets or shared-dev databases were touched.

---

## 6. Final Verdict

**`ACCEPT_BOUNDED_STAGE11_070_02_AUDIT_TRACE`** — Stage 11 (`GI-WO-070.02`) implementation, tests, evidence manifests, and independent QA verification in `$WT11` satisfy all normative invariants and acceptance criteria of `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md` within the declared `NOT_PROVED` boundary, with zero blockers and zero worktree or frozen-file regressions.
