# Stage 11 Step 11A-4 Pre-Code Non-Author Contract V2 Review — `GI-WO-070.02` (`Audit & Trace`)

- **Verdict**: **`CHANGES_REQUIRED`**
- **Reviewer Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, strictly read-only on all code, worktrees, formal ledgers, and Docker/DB)
- **Review Date (UTC)**: `2026-11-23`
- **Audited Contract V2**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V2_20261123.md` (`52416` bytes, `322` lines, SHA-256 `c89d4f38876e5d27066fe259489970480ba57c627625d4b899bc8b3ea6d3751e`)
- **Preserved Prior Artifacts (Verified Untouched)**:
  - V1 Contract: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_20261123.md` (`39492` bytes, `281` lines, SHA-256 `3a371afec2182e700b815935203f1a439d213b3136abb4193eadb0882d0efa09`)
  - V1 Review: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_REVIEW_20261123.md` (`17256` bytes, `106` lines, SHA-256 `2ffdfab8a0500aa1c15d73a6bf8552e37fdebe863fc267c3d9a18ea80aa3735e`)
- **Baseline Isolated Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `142` `git status --porcelain=v1` entries)
- **Planned `$WT11` Isolation Status**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` confirmed **ABSENT** (zero premature worktree creation or code edits)

---

## 1. Authoritative Input Parity & V1 Finding Closure Ledger

All `37/37` Section 1 pinned hashes (`28` Section 1.1 specs + `$WT10` baseline files and `9` Section 1.2 Stage 2-4 frozen files) matched disk byte-for-byte with `0` mismatches, `$WT11` remains absent, `$WT10` stays at `142` entries, and `main` `go-backend`/`backend`/`frontend` dirty count is `0`.

| V1 Finding | Status in V2 | Exact Verification Evidence |
|---|---|---|
| `BLOCKER-11A-01` | **NOT CLOSED (`BLOCKER-11A-V2-01`)** | V2 `§4.3` line `241` directs `/status` & `/replay` to call `AuthorizeGlobalConfigWithAuthVersion` with `"logs:read"` / `"logs:clean"`, which unconditionally returns `503 AUTHZ_POLICY_UNAVAILABLE` under `config_global_authz.go:199-201` + frozen `config_authz_facts.go:21-24, 132`; plus `Case A`/`Case B` scope-hierarchy & header-coalescing flaws at lines `245-249`. |
| `BLOCKER-11A-02` | **CLOSED** | V2 `§4.1` (`lines 202-207`) + `§4.2` (`lines 215-228`) + `OV11-03` cleanly define non-replaced `<spillPath>.lock` sidecar `flock`, quarantine out of active `spillPath` into `<spillPath>.quarantine` (`0600` + `f.Sync()` + parent dir `fsync`), zero torn tail left in `spillPath`, and per-committed-batch atomic `os.Rename` compaction. |
| `BLOCKER-11A-03` | **CLOSED** | V2 `§2.1-§2.3` (`lines 84-142`) branch DDL cleanly (`BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` on PG16 vs `INTEGER PRIMARY KEY AUTOINCREMENT` on SQLite 3.45.1, PG inserts omitting `id`); `§3.3` (`lines 171-182`) & `OV11-02` cover `terminateLockedGenWithFailureTx` / `_terminate_locked_gen_with_failure`, idempotent no-op skip guards (`TombstoneDocument`, `CancelJob`, `ArchiveKnowledgeBase`, `DeleteKnowledgeBase`), same-TX KB `admin_logs` + `RecordAuditEventTx` via `kbSameTXAuditedStore` skipping duplicate post-commit `recordKBAudit` (`lines 230, 331, 362, 393`), and `reconcile_manifest_gc`. |
| `ADV-11A-01` | **CLOSED** | V2 `§5.1` (`lines 258-276`) prohibits `doc_qa.py` from importing `admin.*` (preserving `check_runtime_config_boundary_unit.py:92-95`), cites exact lines `131, 168, 310`, anchors key-prefix regex with `\b`, protects structural ledger columns, and enforces valid JSON serialization after redaction. |
| `ADV-11A-02` | **CLOSED** | V2 `§4.3` (`line 232, 238`) + `OV11-03` / `OV11-05` specify `503 ADMIN_STORE_UNAVAILABLE` when `adminAuditLedgerStore` is absent (keeping `fakeAdminLogStore` compatibility) and pin live/L2 security assertions to `RBACEnforceBusinessAPI=true, RBACAuthzMode="go_db"`. |

---

## 2. New Blocking Finding Introduced in V2 (`CHANGES_REQUIRED`)

### `BLOCKER-11A-V2-01` — `AuthorizeGlobalConfigWithAuthVersion` Breaks `/status` & `/replay` with Unconditional `503`, Plus `Case A`/`Case B` Scope Flaws (`§4.3` lines `239-250`, `OV11-05` line `320`)

**Evidence & Root Cause**:
1. **100% Guaranteed `503 AUTHZ_POLICY_UNAVAILABLE` on `/status` and `/replay` (`§4.3` line `241`)**:
   - Contract V2 `§4.3` line `241` mandates:
     > *"Mirror `retrieval_mode_http.go`: verify Bearer JWT + `AuthVersionEnforce`, call `AuthorizeGlobalConfigWithAuthVersion(ctx, claims.Subject, perm, scopeValid, check)` (`"logs:read"` for `/status`, `"logs:clean"` for `/replay`) inside a `REPEATABLE READ READ ONLY` TX..."*
   - Directly verified in `$WT10/go-backend/internal/adminstore/config_global_authz.go:199-201`:
     ```go
     if perm != string(configRead) && perm != string(configWrite) {
         return ConfigGlobalAuthzResult{Outcome: ConfigGlobalAuthzUnavailable}
     }
     ```
     and in Stage 2-4 **FROZEN** `$WT10/go-backend/internal/adminstore/config_authz_facts.go:21-24, 132`:
     ```go
     configRead configPermission = "config:read"
     configWrite configPermission = "config:write"
     ...
     if (p != configRead && p != configWrite) || c == nil || c.permission != p || ... {
         return configIndeterminate
     }
     ```
   - Because `config_authz_facts.go` MUST remain byte-identical (`298f6c85...`), `AuthorizeGlobalConfigWithAuthVersion` rejects `"logs:read"` and `"logs:clean"` unconditionally and returns `ConfigGlobalAuthzUnavailable` -> HTTP **`503 AUTHZ_POLICY_UNAVAILABLE`** on **every request**, including an authorized `super_admin`! (Notably, `OV11-05` line `320` omitted positive `200 OK` checks for `/status` and `/replay`.)
2. **Error-Code Parity Ambiguity (`§4.3` line `241`)**:
   - `retrieval_mode_http.go:236-238, 257-259` maps both missing `auth_version` and `ConfigGlobalAuthzIdentityRejected` to `401 INVALID_TOKEN`, whereas `authz_middleware.go:225` uses `401 TOKEN_REVOKED`. Contract V2 line `241` lists `401 TOKEN_REVOKED/INVALID_TOKEN` ambiguously without specifying which code corresponds to missing/mismatched `auth_version` vs invalid signature.
3. **`GET /api/v1/admin/audit/events` Scope-Coalescing & Binding-Hierarchy Bugs (`§4.3` lines `245-249`)**:
   - **Header-only `X-KB-ID` routing ambiguity (`lines 245-247`)**: `§4.3` must state explicitly that after rejecting header/query conflicts (`400 KB_CROSS_SCOPE`), effective `kb_id = coalesce(X-KB-ID header, ?kb_id= query)`, `tenant_id = coalesce(X-Tenant-ID, ?tenant_id=)`, and `project_id = coalesce(X-Project-ID, ?project_id=)` — so `X-KB-ID` header alone triggers **Case A** (not Case B).
   - **Binding-hierarchy cross-scope leak in Case B (`line 249`)**: In `admin_user_role_bindings` (`rbac_bindings.go:646-659`), a `project`-scoped binding stores both `tenant_id` and `project_id`, and a `kb`-scoped binding stores `tenant_id`, `project_id`, and `kb_id`. In `ResolveAuditReadScopesWithAuthVersion`:
     * Only bindings with `scope_type == 'tenant'` may populate `$t` (`tenant_id`); `project`/`kb` bindings MUST NOT contribute their parent `tenant_id` to `$t` (otherwise a `kb`-scoped caller would read sibling projects/KBs in that tenant!).
     * Only bindings with `scope_type == 'project'` may populate `(tenant_id, project_id)` pairs (matched as `(tenant_id = $ti AND project_id = $pi)` so cross-tenant identical `project_id` strings cannot leak).
     * Only bindings with `scope_type == 'kb'` may populate `(tenant_id, project_id, kb_id)` / `$k` (`kb_id`).
     * Clarify explicitly how `Case B` behaves when a non-global principal provides `?tenant_id=` or `?project_id=` query/header filters: reject with `403 PERMISSION_DENIED` unless the caller holds a binding authorized at (or strictly enclosing, for a `tenant` caller filtering a `project_id` within their authorized tenant) that scope — NEVER allow a `kb`-scoped caller passing `?tenant_id=...` to rely only on `$t` empty vs OR-predicate bypass.

**Required Contract Fix (`BLOCKER-11A-V2-01`)**:
1. Replace the `AuthorizeGlobalConfigWithAuthVersion` call on `/status` and `/replay` in `§4.3` line `241` with a dedicated additive global audit authz helper on `*adminstore.Client` (e.g., `AuthorizeGlobalAuditWithAuthVersion(ctx, subject, perm, scopeValid, check)` in `audit_ledger.go`, leaving `config_global_authz.go` and frozen `config_authz_facts.go` untouched) that opens a single `REPEATABLE READ READ ONLY` TX, verifies active user + `AuthVersionCheck` (`findActiveUserTx`), rejects any non-empty scope param (`x-tenant-id`/`x-project-id`/`x-kb-id` or `tenant_id`/`project_id`/`kb_id`) with `400 SCOPE_INVALID`, reads `userPermissionBindingsTx`, and allows **only** unexpired `PermissionCode == perm && ScopeType == "global"` (rejecting `tenant`/`project`/`kb`-scoped roles with `403 PERMISSION_DENIED` and fail-closed `503` when `db == nil` or `!c.rbacEnabled` under `go_db` enforcement). State exact `401` codes (`INVALID_TOKEN` vs `TOKEN_REVOKED`) explicitly, and add positive `200 OK` global-role assertions alongside `400`/`401`/`403`/`503` in `OV11-05` (`line 320`).
2. Fix `GET /api/v1/admin/audit/events` (`lines 245-249`) to: (a) define effective `kb_id`/`tenant_id`/`project_id` as coalesced `(header, query)` after conflict check (`400 KB_CROSS_SCOPE`) so header-only `X-KB-ID` executes Case A; and (b) specify exact `scope_type`-partitioned matching in `ResolveAuditReadScopesWithAuthVersion` (`scope_type='tenant'` -> `tenant_id`, `scope_type='project'` -> `(tenant_id, project_id)` pair, `scope_type='kb'` -> `(tenant_id, project_id, kb_id)`) plus fail-closed `403 PERMISSION_DENIED` if requested `tenant_id`/`project_id` filters exceed the caller's authorized bindings.

---

## 3. Non-Blocking Advisories (Recommended in V3)

1. **`ADV-11A-V2-01` (Spill `maxLineBytes` Zero-Value Default in `§4.1` line `202` / `205`)**:
   - Like `AuditRejectionSpillMaxBytes` defaulting to `10485760` (`10 MiB`) when `AuditRejectionSpillPath != ""`, explicitly specify that `AuditRejectionSpillMaxLineBytes` defaults to `65536` whenever unset/zero (`== 0`, while treating negative values as disabled/fail-closed if configured), so unit/L2 configs setting only `AuditRejectionSpillPath` do not trigger `len(line) > 0` (`Step 3 AUDIT_DURABILITY_GAP`).
2. **`ADV-11A-V2-02` (`ArchiveKnowledgeBase` Idempotency Check)**:
   - Verified `$WT10/go-backend/internal/adminstore/knowledge_bases.go:458-515`: `ArchiveKnowledgeBase` currently updates `archived_at = NOW()` even when `current.Status == KBStatusArchived`. When adding V2's `§3.3` line `178` no-op skip guard (`if current.Status == KBStatusArchived`), commit and return `current` without updating `archived_at` or emitting duplicate audit, verifying existing KB tests pass unchanged.

---

## 4. Formal Governance Boundary (`DEVELOPMENT_ACCEPTANCE_ORDERS.json` & `FAILURE_FIXTURES.json`)

As in V1 Review, closing `BLOCKER-11A-V2-01` in V3 authorizes only isolated-worktree Stage 11B engineering implementation (`$WT11`), without altering formal governance statuses in `DEVELOPMENT_ACCEPTANCE_ORDERS.json` (`GI-WO-070.02`: `implementation_authorized: false`, `release_gate: "HOLD_NOT_AUTHORIZED"`, `C-AUDIT: DRAFT_NOT_SIGNED`) or `FAILURE_FIXTURES.json` (`F-U01-01`, `F-U02-01`, `F-U01-03`: `design_status: "BLOCKED_DECISION"`, `execution: "NOT_RUN"`).
