# Stage 7 Step 7D Non-Author Independent Code, Test & Evidence Review (`GI-WO-050.01` + `GI-WO-050.02`)

- **Reviewer Role**: Independent Strictly Read-Only Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Date**: `2026-11-22`
- **Verdict**: **`ACCEPT_BOUNDED_STAGE7_050_01_02_JOB_FENCING`**
- **Target Worktree (`$WT7`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi050-job-fencing` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `107` git status entries vs `98` in `$WT6`, exact `16`-file Stage 7 delta)

---

## 1. Authoritative Bindings, Lineage & Worktree Isolation (`0` Mismatches)

### 1.1 Governance, Author & QA Artifact Bindings

| Artifact | Bytes | SHA-256 | Verified |
|---|---:|---|---|
| Contract V2 (`GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_V2_20261122.md`) | `31706` | `9c7923fcf1166370de5018ded8c4d6943eb31ad38b7f0b5be22436d9466282c9` | `OK` |
| Pre-Code Review V2 (`GI_WO_050_01_02_JOB_FENCING_CONTRACT_REVIEW_V2_20261122.md`) | `11540` | `24299f21c3ec36cd78b4329e750051b6cc6817ec712a2638bf4d69e6f0a9d4ad` | `OK` (`ACCEPT_GI_WO_050_01_02_CONTRACT_FOR_STAGE7B_IMPLEMENTATION`) |
| Author Delivery V1 (`GI050_01_02_JOB_FENCING_IMPLEMENTATION_DELIVERY.md`) | `7711` | `8325bf3aee291829900fca27764fdf5e3315248dc4ec0cd1fbced13d5cc7d755` | `OK` |
| Author Delivery V2 (`GI050_01_02_JOB_FENCING_IMPLEMENTATION_DELIVERY_V2.md`) | `4325` | `ccf3981a2364bbddc31b433d73b0345f546c624d6d952281aa332b7226f68e37` | `OK` |
| Author Manifest V2 (`gi050-01-02-author-evidence-20261122-v2/MANIFEST.json`) | `12922` | `654c45d804a325b98cc045ca42f87dd8e7f52e95a56b1c9ce51a6a8c59b245d0` | `OK` (`23/23` referenced files match) |
| QA V1 Preserved Fail Record (`GI050_01_02_JOB_FENCING_INDEPENDENT_QA.md`) | `15852` | `8c10025415bb3550a75bd19314e3cd23118d088fa9afe2a5b244bc8849978263` | `OK` (`FAIL_STAGE7_UNIFIED_GUARD_REGRESSION`) |
| QA V2 Post-Repair Report (`GI050_01_02_JOB_FENCING_INDEPENDENT_QA_V2.md`) | `16050` | `87fc05a5ac9e7c42bdba614cf6b85182f4b6e2be74c52aeaf1fb547e01552c45` | `OK` (`PASS_BOUNDED_STAGE7_050_01_02_JOB_FENCING`) |
| QA V2 Manifest (`gi050-01-02-qa-evidence-20261122-v2/QA_MANIFEST.json`) | `2628` | `93389463ead2a1111e046e07a975277fb4e4d93155250e511cacf9749e623474` | `OK` (`17/17` QA V2 artifacts match) |
| QA V2 Cleanup Proof (`gi050-01-02-qa-evidence-20261122-v2/qa-cleanup-proof.json`) | `601` | `bda0386b911389e978130fcefd13b20a372793a6e3c27640402c81e71aeaa792` | `OK` (`ok: true`) |

### 1.2 `$WT7` vs `$WT6` Exact Delta (`16` Files) & Stage 2–4 Frozen Parity (`9/9`)

| `$WT7` File | Kind | Bytes | SHA-256 |
|---|---|---:|---|
| `backend/admin/migrate_job_fencing_epoch.py` | NEW | `11571` | `34db8166e8abf2097c7f7574c47f4a63350b8d0ea79afdd8b96e5df116ed5986` |
| `backend/admin/models.py` | MOD | `18033` | `f2c85e8e67fb2993192c18b7502bea8b7569353a736934752a369920508e8ced` |
| `backend/admin/schemas/jobs.py` | MOD | `3149` | `9650324a7da84c74be0969f07e919ce8ff5d1467dbed9ae600a31ac48e088eba` |
| `backend/admin/services/job_service.py` (V2 Repaired) | MOD | `120865` | `a5b0071e4c5cedf206534511b435da553b0d620649d8b7f0fa68485d84e471e2` |
| `backend/services/reindex_queue.py` | MOD | `18655` | `de4b4b954ebe750942530a7a548621ffa32d763ce32f5c99ee2ed8e527d0d294` |
| `backend/tests/check_job_fencing_unit.py` | NEW | `24000` | `0a84e2d1663e188955cf8f94495424caff505f9c485a73809c0d5c575aab6463` |
| `backend/tests/check_job_worker_unit.py` | MOD | `9502` | `24f83c8c0237bd95e8ae4201b166b0bd6fd4b67846180b55e2423b71f0c11178` |
| `backend/tests/check_migrate_job_fencing_epoch_rollback_unit.py` | NEW | `10027` | `e5613f3f823b3bf4c4f6c789b5654bedc5e026d5e1c6043cd41dd3920623b885` |
| `backend/tests/run_migration_rollback_smoke.py` | MOD | `2930` | `c88754f61972c5d819b8467723cab4e8745c0677864b75c873fa3c757e51fd25` |
| `go-backend/internal/adminstore/jobs.go` | MOD | `48167` | `1ebb7f8431403bce53d6e3a1c61d313593aaeab55fb80ace7adb73fc46eb4153` |
| `go-backend/internal/adminstore/jobs_test.go` | MOD | `7761` | `9a36f0fd54ced9d126f00b232550aea74d0a9563b954d4acfcf7171b34779f1f` |
| `go-backend/internal/adminstore/reindex_queue.go` | MOD | `16792` | `1cfd0aeab44045331cd83c986df181716ad0d65f265b4c1c1a268472896cf75f` |
| `go-backend/internal/httpserver/admin_jobs_native.go` | MOD | `44860` | `d1800b363ce385883ac606b2528330df26e866102ab95aeb5cce07b757d74a87` |
| `go-backend/internal/httpserver/admin_jobs_native_test.go` | MOD | `25932` | `d5ec570875e18cb545fd112c3d044e561e263d46f83404ff96465333b3dfb5cc` |
| `go-backend/internal/httpserver/internal_delegation_l2_pg_test.go` | MOD | `15887` | `30914ad37b05a6ed2ac7d48e399f797c756f2fe52ac83a2187d2f334dbad9b9b` |
| `go-backend/internal/httpserver/job_fencing_l2_realpg_test.go` | NEW | `15917` | `e8d785ef2167b30ce9443064697a620333c7b4e691b57f8267dad10ca0635107` |

- **Stage 2–4 Frozen Parity (`9/9` Identical `$WT6 == $WT7`)**: `config_offline_reader.go`, `config_authz_facts.go`, `retrieval_mode_cas.go`, `retrieval_mode_input.go`, `client_test.go`, `identity-client-offline.test.cjs`, `admin_identity_contract_test.go`, `configs.go`, `rbac_seed.go` (`FROZEN_MISMATCH: 0`).
- **Worktree Isolation**: `$WT6` (`98`), `$WT5` (`88`), `$WT4` (`52`), `$WT3` (`38`), and main repo business code dirs (`go-backend/`, `backend/`, `frontend/`) remain completely unmodified (`M docs/ENTERPRISE_ROADMAP_CHECKLIST.md` only on main repo).
- **Role Separation & No `/root*` Fabrication**: Verified `author_identity` (`gi_operator`), `qa_identity` (`gi_independent_qa`), and reviewer (`gi_nonauthor_reviewer`) remained cleanly separated; grep across Stage 7 tests and QA probe scripts (`job_fencing_l2_realpg_test.go`, `check_job_fencing_unit.py`, `check_migrate_job_fencing_epoch_rollback_unit.py`, `run_qa2_live_probes.py`) found `NO_ROOT_IDENTITY_MATCHES`.

---

## 2. Direct Code & SQL Audit Against Contract V2

1. **Schema, ORM & Reversible Migration (`BLOCKER-7A-01`, `ADV-7A-02` Closed)**:
   - `$WT7/backend/admin/models.py`: Adds `claim_epoch` (`server_default=text("0")`), `run_round` (`server_default=text("1")`), `version` (`server_default=text("1")`), and `cancel_requested` (`server_default=text("false")`) on `AdminJob` with zero single-column `index=True` and zero ORM `CheckConstraint`s (`ADV-6A-04`), plus `AdminJobTarget` (`uq_admin_job_targets_job_doc`, `ix_admin_job_targets_job_state`).
   - `$WT7/backend/admin/migrate_job_fencing_epoch.py` + `check_migrate_job_fencing_epoch_rollback_unit.py` + `run_migration_rollback_smoke.py` (`12/12`): Clean dual-dialect PG16/SQLite migrate, idempotent re-run, PG constraint creation/drop (`chk_admin_jobs_*`, `chk_admin_job_targets_*`, `uq_admin_job_targets_job_doc`), and clean rollback verified on ORM `Base.metadata.create_all()` + raw SQL inserts.
   - `$WT7/go-backend/internal/adminstore/jobs_test.go` (`L197-L200`) & `$WT7/go-backend/internal/httpserver/internal_delegation_l2_pg_test.go` (`L18-L80`): `populatedJobScanner.Scan` handles `*int64`/`*bool`; `delegationL2JobTablesDDL` includes all 4 `admin_jobs` fencing columns and `admin_job_targets`.
   - `$WT7/backend/admin/schemas/jobs.py` & `job_service.py:_to_item` (`L300-L339`): Expose `claim_epoch`, `run_round`, `version`, `cancel_requested`, `targets`, and `target_summary` with legacy-safe defaults.
2. **DB-Clock Claim, Strict `P < L` Renewal, `L <= P` Recovery & Timeout/Retry Isolation (`BLOCKER-7A-02`, `BLOCKER-7A-04` Closed)**:
   - `job_service.py`: `claim_job` (`L1078-L1209`) & `claim_job_target` (`L1210-L1331`) claim strictly from `status='pending' AND cancel_requested=FALSE` (`FOR UPDATE SKIP LOCKED` on PG, parent `admin_jobs` locked `FOR UPDATE` before `admin_job_targets` per `NOTE-7A-V2-02` / `§P1a`), monotonically incrementing `claim_epoch` and removing the stale-running bypass during claim.
   - `renew_job_lease` (`L1332-L1400`), `renew_job_target_lease` (`L1401-L1497`), `_finish_or_fail_job_fenced` (`L1498-L1603`), and `_finish_or_fail_job_target_fenced` (`L1677-L1811`): All evaluate strict `clock_timestamp() < claim_expires_at` (`P < L`) on PG alongside `claim_epoch`, `claimed_by`, and parent `cancel_requested = FALSE`; `_heartbeat_loop` (`L2501-L2543`) immediately sets `lease_lost_event` and exits on `0`-row renewal failure.
   - `recover_stale_running_jobs_once` (`L752-L887`) & `reclaim_expired_targets_once` (`L888-L1055`): Evaluate `claim_expires_at <= clock_timestamp()` (`L <= P`) with `FOR UPDATE SKIP LOCKED` and `§P1a` parent-first lock ordering, requeue to `pending` while bumping `version` and **never** decrementing `claim_epoch`.
   - `_execute_job_logic_with_guardrails` (`L2646-L2700`) & `_run_target_backed_job` (`L2363-L2500`): Timeout sets dedicated `abandoned_ev` (isolated from `lease_lost_event`) so legitimate `P < L` `fail_job_fenced`/`fail_job_target_fenced` evaluates authoritative SQL CAS while delayed threads cannot checkpoint/commit; target-backed jobs derive parent终态 strictly via `aggregate_job_targets` (`_aggregate_targets_in_tx`, `L1862-L1920`).
   - `_schedule_retry` (`L1973-L2132`): Delayed `_runner()` locks `admin_jobs` `FOR UPDATE` and validates `(status='failed', cancel_requested=FALSE, retry_count, version)` CAS before resetting only failed targets and bumping `run_round`/`version` (preserving monotonic `claim_epoch`).
   - `reindex_queue.py` (`L170-L189`) & `reindex_queue.go` (`L325-L356`): Explicitly clear `cancel_requested = FALSE` and bump `run_round`/`version` on reset.
   - `check_job_worker_unit.py` (`L24-L261`): Preserves all existing worker assertions cleanly alongside new `claim_epoch`/`version`/`cancel_requested` checks.
3. **Go Control Plane, Frozen Batch Targets, Empty `doc_ids`, Selective Retry & Cancel (`BLOCKER-7A-03`, `ADV-7A-01`, `ADV-7A-03`, `NOTE-7A-V2-01` Closed)**:
   - `jobs.go`: Places the 4 fencing columns strictly before `targets_hash` in `jobColumns` (`L44-L66`) and `scanJobItem` (`L1149-L1153`); scopes `doc_ids` validation + `admin_job_targets` creation strictly to `build_graph` (`L367-L468`); preserves omitted `doc_ids` compatibility unless `RejectIfResolvedEmptyDocIDs` resolves `0` active docs; rejects explicit empty/whitespace/`null` `doc_ids` with `ErrJobValidation` (`EMPTY_DOC_IDS_NOT_ALLOWED`, `0` DB rows); freezes target expansion (`AddJobTargets`, `L478`); implements target-aware `RetryJob` (`L580-L760`, resetting only selected failed/cancelled targets, preserving target `claim_epoch`/`attempt`, returning `pending` and `400 JOB_MAX_RETRIES_REACHED`) and idempotent `CancelJob` (`L762-L980`, including `ADV-7A-01` repeat target-scoped `:cancel` returning `200 OK` on mixed `failed` parent).
   - `admin_jobs_native.go`: Distinguishes omitted vs explicit `doc_ids` via raw JSON map decoding (`L720-L785`), emits `"error_code": "INVALID_BODY"` + `"detail": "EMPTY_DOC_IDS_NOT_ALLOWED"` (`NOTE-7A-V2-01`, `no 409`), and wires optional `target_doc_ids` on `:retry` / `:cancel`.
4. **Surgical V2 Repair (`CASE runtime_config_boundary` Closed)**:
   - `$WT7/backend/admin/services/job_service.py` (`L22-L23`) split `from services.job_runtime import JobAuthorizationRevokedError, execute_job` into two lines (`from services.job_runtime import execute_job` / `from services.job_runtime import JobAuthorizationRevokedError`), resolving the V1 QA failure (`check_runtime_config_boundary_unit.py:85`) without altering any other file (`other15_mismatch_count=0`).

---

## 3. Verification Evidence Consistency & Explicit `NOT_PROVED` Bounds

### 3.1 Post-Repair Fresh Evidence (QA V2 + Author V2)
All QA V2 and Author V2 checks executed cleanly **after** the surgical `job_service.py` repair (`120865` B, `a5b0071e...`):
- **Python Boundary & Units**: `check_runtime_config_boundary_unit.py` PASS (`WT7_EXIT=0`, matching `main HEAD`); `run_unified_boundary_guards.py` `SUMMARY total=30 failed=1` (`[OK] runtime_config_boundary`, ONLY pre-existing `main HEAD` baseline `CASE migration_cleanup` verified identically failing on `5291ecd81c22c1c639e126c4aee85dd0a83551aa`); `run_migration_rollback_smoke.py` `12/12` PASS; `check_job_fencing_unit.py` / `check_job_worker_unit.py` / `check_internal_delegation_unit.py` / `check_document_registry_tombstone_unit.py` / `check_python_internal_route_inventory_unit.py` / `check_m5_build_graph_revision.py` (`23/23`) / `check_m5_wave3_handoff.py` ALL PASS; AST selfcheck `STAGE7_PY_AST_SELFCHECK files=9 test_files=4 db_findings=0 real_findings=0 port_findings=0`.
- **Frontend & TypeScript**: `identity-client-offline.test.cjs` (`11/11`) + `retrieval-mode-cas-offline.test.cjs` (`5/5`) + triple `tsc --noEmit --incremental false` (`tsconfig.json`, `tsconfig.app.json`, `tsconfig.node.json`) PASS with shared `node_modules/.tmp` timestamps preserved (`Nov 22 16:35`).
- **Go `-race` Offline & Real-PG L2 Suites**: Offline `go test -v -race -count=1 ./...` `1100 PASS, 17 SKIP (12 TestP6* + 5 L2 RealPG), 0 FAIL`, `0` data race. All `5/5` Real-PG PG16 `-race` L2 suites (`TestJobFencingL2RealPG`, `TestDocumentLifecycleL2RealPG`, `TestInternalDelegationL2RealPG`, `TestAuthVersionL2RealPG` `7/7`, `TestRetrievalModeL2RealPG` `2/2`) PASS (`passes=5 skips=0 fails=0`).
- **PG16 Migration Cycle & Live Probes (`J1`–`J6`)**: PG16 migrate/idempotent/rollback/re-migrate PASS + `0` redundant indexes on `admin_jobs` + DB defaults `(0, 1, 1, False)` + `7/7` negative `23514`/`23505` constraint checks PASS. Live compiled `-race` Go gateway (`127.0.0.1:43673`, `0`-byte `stderr`) + `JobService` + PG16 (`127.0.0.1:37365`) probes `J1`–`J6` (including `check_jobs_api.py` live smoke) all returned `ok: true` (`LIVE_QA7_V2_PROBES_OK`). Post-QA cleanup proof `ok: true` (`0` `gi0` containers/networks, `0` lingering processes, `0` `/tmp/gi050*`, `0` secret scan hits).

### 3.2 Non-Blocking Advisories for Future Hygiene
1. **`ADV-7D-01` (`schemas/jobs.py` parity)**: `$WT7/backend/admin/schemas/jobs.py` (`L17-L21`) narrowed Python `JobCreateRequest.max_retries` from `le=20` to `le=10` and omitted `max_length=100` on scope strings while Go (`jobs_test.go:73`) enforces `max_retries <= 20`. Non-blocking in Stage 7 (public creation flows through Go), but restore `le=20` and `max_length=100` in future schema parity cleanup.
2. **`ADV-7D-02` (Baseline `CASE migration_cleanup`)**: Pre-existing `main HEAD` failure in `check_migration_cleanup_guards.py:883` (`check_test_stack_reindex.py` / `check_test_stack_services.py`) remains outside Stage 7 scope and unmodified.

### 3.3 Explicit `NOT_PROVED` Boundaries (Preserved per Contract §2 & `JOB_CLAIM_OWNER_DECISION_V2`)
1. Strict WAL-commit-instant `C < L` enforcement under arbitrary kernel/hypervisor pauses between SQL predicate evaluation (`P`) and WAL commit completion (`C`) (`JOB_CLAIM_OWNER_DECISION_V2` item 1; `C-OPS` / formal `N-020.02` / `N-030.01` signoff pending).
2. Durable external operation-ID lookup ledger for client-unknown transaction commit/rollback outcomes.
3. `GI-WO-050.03..050.07` (versioned graph/vector publication staging, Neo4j/Milvus external write fencing/readability receipt, `F-P01..06` unique publication commit pointer swap, cancel-vs-publish commit arbitration, partial physical GC reconciliation).
4. Formal `C-JOB` / `C-DATA` owner signoff receipts and §7.3 production acceptance.
5. `TestP6*` Go Real-PG suite (`12` skipped without `GI_P6_PG_DSN`).
