# Stage 11 Step 11A-2 Pre-Code Non-Author Contract Review — `GI-WO-070.02` (`Audit & Trace`)

- **Verdict**: **`CHANGES_REQUIRED`**
- **Reviewer Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, strictly read-only on all code, worktrees, formal ledgers, and Docker/DB)
- **Review Date (UTC)**: `2026-11-23`
- **Audited Contract**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_20261123.md` (`39492` bytes, `281` lines, SHA-256 `3a371afec2182e700b815935203f1a439d213b3136abb4193eadb0882d0efa09`)
- **Baseline Isolated Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `142` `git status --porcelain=v1` entries)
- **Planned `$WT11` Isolation Status**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` confirmed **ABSENT** (zero premature worktree creation or code edits in Step 11A)

---

## 1. Authoritative Input Parity & Frozen Boundary Audit

All `37/37` pinned entries in Section 1 of the contract (`28` Section 1.1 authoritative specs + `$WT10` baseline files and `9` Section 1.2 Stage 2-4 frozen files) were independently verified byte-for-byte on `yuanhuan@10.200.37.122`:

| Check Scope | Count Verified | Mismatches | Observed Result |
|---|---:|---:|---|
| Section 1.1 Specs & `$WT10` Files (`LIFECYCLE_AUDIT_CONTRACT.md` `cda282f0...`, `FAILURE_FIXTURES.json` `554efb54...`, `DEVELOPMENT_ACCEPTANCE_ORDERS.json` `5efc7bf3...`, `API_DATA_CONTRACT.md` `0824fc56...` + `24` `$WT10` files) | `28` | `0` | Exact byte count and SHA-256 parity across all `28` rows |
| Section 1.2 Stage 2-4 Frozen Files (`config_offline_reader.go`, `config_authz_facts.go`, `retrieval_mode_cas.go`, `retrieval_mode_input.go`, `client_test.go`, `identity-client-offline.test.cjs`, `admin_identity_contract_test.go`, `configs.go`, `rbac_seed.go`) | `9` | `0` | Exact SHA-256 parity on `$WT10` preserved |
| Isolation & Read-Only Hygiene (`$WT11` absence, `main` code cleanliness) | Checked | `0` | `$WT11` absent; `main` `go-backend`/`backend`/`frontend` dirty count `= 0` |

Cross-checks of the architectural boundaries established in `$WT10`:
- **Python 7-Route Internal Inventory (`check_python_internal_route_inventory_unit.py`)**: Verified unchanged (`7` routes); no Python public admin/business routers are proposed.
- **Stage 2-4 Frozen `configs.go` & `retrieval_mode_cas.go` Preservation (`§3.3`, `§3.4`)**: Keeping `configs.go` (`dbbf4490...`) and `retrieval_mode_cas.go` (`0b692e62...`) byte-identical via additive `configs_audited.go` and an optional `adminConfigAuditedStore` hook in `admin_config_native.go` is sound, preserves `client_test.go` (`db8a5bca...`), and respects the `F-U01-03` (`BLOCKED_DECISION`) boundary cleanly.
- **Stage 6-10 Lock Order Extension (`§3.1`)**: Placing append-only `audit_event_ledger` and `audit_event_consumptions` (`actor_id` deliberately without FK to `admin_users`) strictly after `admin_users -> business -> admin_logs` creates zero AB-BA cycles with Stage 6-10 workflows.
- **QA Trace Unit & Cost Summary Compatibility (`§5.2`)**: Preserving positional `qa_trace_service.create_trace(db, QATraceCreate(...))`, `generation_snapshot["reasoning_profile"]`, `generation_snapshot["usage"]`, and bounded retry (`max_attempts=2`, returning immediately on non-`None` mock/item return) + `diagnostic_trace_drop_count` cleanly aligns with `check_docqa_reasoning_profile_unit.py`, `check_qa_cost_summary_unit.py`, and `LIFECYCLE_AUDIT_CONTRACT.md` line `45`.

---

## 2. Blocking Findings (`CHANGES_REQUIRED`)

### `BLOCKER-11A-01` — Cross-Scope Audit Leak & Non-Global Privilege Escalation on `/api/v1/admin/audit/events*` (`§4.3` lines `210-213`)

**Evidence & Root Cause**:
1. Contract `§4.3` lines `210-213` specify:
   - `GET /api/v1/admin/audit/events`: `withRouteOwner("go-native", guard.wrap("logs:read", ...))`; *"if `kb_id != ""` enforces stage-2 `guard.checkPermissionWithScope(r, "logs:read", ...)` via `kbStore`"*.
   - `GET /api/v1/admin/audit/events/status`: `withRouteOwner("go-native", guard.wrap("logs:read", ...))`.
   - `POST /api/v1/admin/audit/events/replay`: `withRouteOwner("go-native", guard.wrap("logs:clean", ...))`.
2. In `$WT10/go-backend/internal/adminstore/client.go:830-848` (`evaluatePermissionBindings`), whenever the scope map passed to `CheckPermissionWithAuthVersion` is empty (`!hasAnyScope(scope)` at lines `839-841`), the store returns `Allowed: true, Reason: "allowed_without_scope"` for **any** binding carrying the permission code regardless of `scope_type` (`global`, `tenant`, `project`, or `kb`). Meanwhile `$WT10/go-backend/internal/adminstore/rbac_seed.go` grants `logs:read` to scoped roles such as `project_admin`.
3. Under the current specification:
   - Any non-global (`tenant`/`project`/`kb`-scoped) `logs:read` caller sending `GET /api/v1/admin/audit/events` **without** `kb_id` / `X-KB-ID` / `X-Tenant-ID` / `X-Project-ID` passes `guard.wrap("logs:read", ...)`, skips the `if kb_id != ""` stage-2 check, and queries **all** global, cross-tenant, cross-project, and cross-KB rows in `audit_event_ledger` (compare `admin_qa_traces_native.go`, which explicitly blocks unscoped global trace listing via `authorizeQAKBScopedRequest`).
   - Any non-global `logs:read` or `logs:clean` caller can likewise access `GET /api/v1/admin/audit/events/status` (leaking global `last_gap_event_id`, `last_gap_trace_id`, and global spill counters) or trigger process-global `POST /api/v1/admin/audit/events/replay` across all tenants/KBs.
   - When `kb_id != ""`, `§4.3` also omits: (a) rejecting conflicting `X-KB-ID` header vs `?kb_id=` query (`400 KB_CROSS_SCOPE`) and conflicting `tenant_id`/`project_id` vs resolved KB parent scope, and (b) fail-closed handling if `kbStore == nil` or `kbStore.GetKnowledgeBase` fails (never falling back to an unverified `x-kb-id`-only scope check).

**Required Contract Fix (`BLOCKER-11A-01`)**:
1. Require **strictly global-only** permission resolution (mirroring `$WT10/go-backend/internal/httpserver/retrieval_mode_http.go`: `AuthorizeGlobalConfigWithAuthVersion` + rejecting explicit `X-KB-ID`/`X-Tenant-ID`/`X-Project-ID` scope headers/query params with `400 SCOPE_INVALID`) on:
   - `GET /api/v1/admin/audit/events/status` (`logs:read` global binding only), and
   - `POST /api/v1/admin/audit/events/replay` (`logs:clean` global binding only).
   Fail closed (`503`/`403`) whenever `adminStore == nil` or the global-authz capability is absent in `RBACEnforceBusinessAPI=true` mode.
2. On `GET /api/v1/admin/audit/events`:
   - Enforce `X-KB-ID` header vs `?kb_id=` query conflict rejection (`400 KB_CROSS_SCOPE`), plus `tenant_id`/`project_id` query vs header/KB parent consistency.
   - When `kb_id != ""`: resolve authoritative `(kb_id, tenant_id, project_id)` from `kbStore.GetKnowledgeBase` fail-closed (`503` if `kbStore == nil`/DB error, `404` if missing, never unverified bare `kb_id`) before calling `guard.checkPermissionWithScope(r, "logs:read", ...)`.
   - When `kb_id == ""`: NEVER allow an unrestricted unscoped query for non-global roles — require either an authorized **`global`** `logs:read` binding, OR intersect SQL `WHERE` predicates strictly with the caller's authorized `{tenant_id | project_id | kb_id}` scopes (rejecting with `403 PERMISSION_DENIED` if requested filters lie outside or caller has no matching scope).
   - Emit redacted `RecordRejectionAudit` on every `400`/`401`/`403`/`503` rejection branch of these three routes.

---

### `BLOCKER-11A-02` — Torn-Tail / Malformed Spill Preservation Inside Active `O_APPEND` `spillPath` & Compaction/Lock Ambiguity (`§4.2` lines `198-202`)

**Evidence & Root Cause**:
1. Contract `§4.1` line `187-188` appends new redacted JSON lines directly onto `spillPath` via `OpenFile(O_CREATE|O_WRONLY|O_APPEND, 0600)`.
2. Contract `§4.2` line `200` states: *"Any incomplete trailing line lacking `\n` (crash-torn tail) or malformed line is NOT silently swallowed as replayed: logged with structured warning (`TORN_SPILL_RECORD_SKIPPED`) and preserved/quarantined without aborting replay of valid complete records."* Line `202` then compacts `spillPath` via `tmp` -> `f.Sync()` -> `os.Rename(tmp, spillPath)`.
3. Leaving *"preserved/quarantined"* unspecified allows an implementation to preserve the torn/malformed trailing line **inside active `spillPath`**:
   - The very next `RecordRejectionAudit` Step 2 (`O_APPEND`) then appends its valid JSON line directly onto the end of that non-`\n`-terminated torn fragment, **corrupting/fusing the newly emitted rejection audit event** while permanently leaking `spillMaxBytes` quota and keeping `remaining_lines > 0`.
4. Additionally, line `199` states valid lines are replayed `"in bounded batches"` while line `202` states `"Only after PG tx.Commit() succeeds does replay compact spillPath"` without defining compaction when Batch 1 commits and Batch 2 fails, and POSIX `flock` on an `os.Rename`-replaced `spillPath` inode can race across multi-process openers unless lock acquisition uses an un-replaced sidecar `<spillPath>.lock`.

**Required Contract Fix (`BLOCKER-11A-02`)**:
1. Explicitly require torn/malformed lines to be **quarantined OUT of active `spillPath`** into a dedicated sidecar quarantine file (e.g., `<spillPath>.quarantine`, opened `0600`, written, `f.Sync()`ed + parent dir `fsync`) prior to or atomically with `spillPath` compaction, so compacted `spillPath` retains **strictly zero torn or malformed bytes** (only un-replayed valid `\n`-terminated records, or `0` bytes when all valid lines committed).
2. Explicitly specify per-committed-batch compaction (each committed PG batch atomically rewrites `tmp` with only the remaining valid `\n`-terminated lines not yet committed, leaving failed-batch valid lines intact in `spillPath` for retry) and lock coordination via a stable sidecar `<spillPath>.lock` (`0600`) paired with process-wide `sync.Mutex`.

---

### `BLOCKER-11A-03` — Same-TX Audit Omissions on Revoked-Cancel Transitions, Post-Commit Handler `RecordBusinessAudit` Duplication & SQLite `IDENTITY` DDL (`§2.1-§2.2`, `§3.3`)

**Evidence & Root Cause**:
1. **Committed Revoked-Cancel Transitions Missing From `§3.3` (`lines 160, 165`)**:
   - In `$WT10/go-backend/internal/adminstore/generations.go:954-967`, when `CancelGeneration` detects `revoked && isNonTerminalGenState(gen.State)`, it calls `terminateLockedGenWithFailureTx(ctx, tx, &gen, "AUTHORIZATION_REVOKED", ...)` (`state = 'failed'`), executes `tx.Commit()` (`line 961`), and returns `(gen, ErrAuthVersionRevoked)`.
   - Likewise, `$WT10/backend/services/generation_service.py:743-748` calls `_terminate_locked_gen_with_failure` and executes `db.commit()` (`line 748`) before raising `AuthorizationRevokedError`.
   - Under `§3.3` lines `160` and `165` (`CancelGeneration (transitioned), TerminateRevokedGeneration (each terminated row)` / `cancel_generation (transition), terminate_revoked_generation (terminated rows)`), this committed `'accepted'`/`'running'` -> `'failed'` (`AUTHORIZATION_REVOKED`) transition inside `CancelGeneration` / `cancel_generation` does not go through `TerminateRevokedGeneration` / `terminate_revoked_generation` and would silently commit without same-TX ledger audit unless `RecordAuditEventTx` / `record_audit_event_tx` is wired explicitly in `terminateLockedGenWithFailureTx` / `_terminate_locked_gen_with_failure` (or explicitly in both revoked-termination callers without double-emitting). Note that the HTTP caller also separately records an independent-TX `rejected` (`401`) audit event upon receiving `ErrAuthVersionRevoked`, which is a distinct event from the committed generation state transition.
2. **Idempotent No-Op Transitions & Post-Commit Handler `RecordBusinessAudit` Duplication (`§3.3` lines `158-162`)**:
   - `§3.3` specifies `(!Replay)` on `BindStagedDocument` / `CreateOrGetGeneration` and `(on state change)` on `knowledge_bases.go`, but omits equivalent transition-only guards on idempotent early-return branches in `TombstoneDocument`, `RestoreTombstonedDocument`, and `CancelJob`.
   - Crucially, `$WT10/go-backend/internal/httpserver/admin_knowledge_bases_native.go:675-702` (`recordKBAudit`) currently emits `admin_logs` **post-commit** via `kbStore.RecordBusinessAudit(...)` after `CreateKnowledgeBase` / `UpdateKnowledgeBase` / `ArchiveKnowledgeBase` / `DeleteKnowledgeBase`. Contract `§3.3` must specify moving KB `admin_logs` + `RecordAuditEventTx` inside `knowledge_bases.go` TXs and disabling duplicate post-commit `recordKBAudit` mutations when the real store handles them same-TX (preserving backwards-compatible mock store calls in unit tests if needed).
3. **SQLite 3.45.1 Dialect DDL Mismatch (`§2.1` line `78`, `§2.2` line `114`)**:
   - Contract `§2.1` line `78` and `§2.2` line `114` list `BIGINT GENERATED ALWAYS AS IDENTITY / BigInteger().with_variant(Integer, "sqlite")`. Verified `$WT10/backend/.venv/bin/python` runs `sqlite3 = 3.45.1`, which rejects PostgreSQL `GENERATED ALWAYS AS IDENTITY` DDL syntax. `migrate_audit_event_ledger.py` must explicitly state dialect-branched DDL (`id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` on PG16 vs `id INTEGER PRIMARY KEY AUTOINCREMENT` on SQLite) and ensure PG inserts omit `id`.
   - Also sync `reconcile_manifest_gc` (`§3.3 line 164`) and revoked-cancel transitions into `OV11-02` (`line 276`).

**Required Contract Fix (`BLOCKER-11A-03`)**:
1. Update `§3.3` (`lines 158-165`) and `OV11-02` (`line 276`) to wire same-TX audit on the committed revoked-termination branch of `CancelGeneration` / `cancel_generation` (e.g., inside `terminateLockedGenWithFailureTx` and `_terminate_locked_gen_with_failure`, shared cleanly with `TerminateRevokedGeneration` / `terminate_revoked_generation`), clarify state-transition-only emission on idempotent no-op branches (`TombstoneDocument`, `RestoreTombstonedDocument`, `CancelJob`, `ArchiveKnowledgeBase`, `DeleteKnowledgeBase`), and remove/deduplicate post-commit `recordKBAudit` DB mutation writes in `admin_knowledge_bases_native.go`.
2. Explicitly specify SQLite DDL `id INTEGER PRIMARY KEY AUTOINCREMENT` vs PostgreSQL `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` in `§2.1` / `§2.2` and `§2.3`, with PG `INSERT`s omitting `id`.

---

## 3. Non-Blocking Advisories (Recommended in Contract Revision)

1. **`ADV-11A-01` (`doc_qa.py` Boundary Rule, Exact Lines & Redaction Regex Precision)**:
   - Verified `$WT10/backend/tests/check_runtime_config_boundary_unit.py:92-95` forbids `backend/api/routes/doc_qa.py` from containing `admin.schemas.qa_traces` or `admin.services`. Keep shared Python redaction strictly under `backend/core/redaction.py` and trace drop metrics under `backend/services/qa_trace_runtime.py` so `doc_qa.py` never imports from `backend/admin/`.
   - Verified in `$WT10/backend/api/routes/doc_qa.py` that raw `"question": payload.question` is at lines `168` and `310` (Contract `§5.1` line `233` cited `168, 309`; line `309` is `context={`), and line `131` also logs `"item": item` in `_build_citations`.
   - In `§5.1` line `227`, anchor the key-prefix regex with a leading word boundary (`\b(?i)(?:sk|pk|api|tok|sec|key)[-_][A-Za-z0-9_-]{8,}` or Python `(?i)\b...`) AND apply regex/value scrubbing cleanly to `details`, messages, and actor/error text without corrupting legitimate non-secret identifiers in structural ledger columns (`event_id`, `trace_id`, `action`, `resource`, `resource_id`, `kb_id`, `tenant_id`, `project_id`), unless poisoned by an explicit canary/JWT/Bearer/DSN. Always JSON-encode redacted Go/Python `details` **before** persisting so `details_json` never stores malformed JSON.
2. **`ADV-11A-02` (Fail-Closed Store Behavior on New Endpoints & Test Harness Compatibility)**:
   - Verified `$WT10/go-backend/internal/httpserver/admin_control_plane_routes_test.go:3387-3446` (`fakeAdminLogStore`) implements `8` `adminLogStore` methods. Keeping `adminAuditLedgerStore` / `auditRejectionLedgerWriter` as strictly optional interfaces on `adminStore` preserves existing Go test compatibility; explicitly specify in `§4.3` that when `adminStore == nil` or lacks `adminAuditLedgerStore`, `/api/v1/admin/audit/events*` fails closed with `503 SERVICE_UNAVAILABLE` (`ADMIN_STORE_UNAVAILABLE`), and state `RBACEnforceBusinessAPI=true, RBACAuthzMode="go_db"` for live/L2 security assertions.

---

## 4. Formal Governance Boundary (`DEVELOPMENT_ACCEPTANCE_ORDERS.json` & `FAILURE_FIXTURES.json`)

This review evaluates strictly the Stage 11 vertical technical contract (`GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_20261123.md`). Revising the contract to close `BLOCKER-11A-01`..`03` and obtaining Step 11A-2 contract acceptance enables isolated-worktree engineering execution in Stage 11B (`$WT11`), **without** waiving or altering existing formal governance statuses in `DEVELOPMENT_ACCEPTANCE_ORDERS.json` (`GI-WO-070.02`: `implementation_authorized: false`, `release_gate: "HOLD_NOT_AUTHORIZED"`, `C-AUDIT: DRAFT_NOT_SIGNED`) or `FAILURE_FIXTURES.json` (`F-U01-01`, `F-U02-01`, `F-U01-03`: `design_status: "BLOCKED_DECISION"`, `execution: "NOT_RUN"`).
