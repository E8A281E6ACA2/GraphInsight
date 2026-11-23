# Stage 11 Step 11A-6 Pre-Code Non-Author Contract V3 Review — `GI-WO-070.02` (`Audit & Trace`)

- **Verdict**: **`ACCEPT_GI_WO_070_02_CONTRACT_FOR_STAGE11B_IMPLEMENTATION`**
- **Reviewer Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, strictly read-only on all code, worktrees, formal ledgers, and Docker/DB)
- **Review Date (UTC)**: `2026-11-23`
- **Audited Contract V3**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md` (`55540` bytes, `331` lines, SHA-256 `4c2c055991cb67ab23738866c73d7eed48b1286b799f8d3d730147c7204943c2`)
- **Preserved Prior Artifacts (Verified Unmodified)**:
  - V1 Contract: `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_20261123.md` (`39492` B, SHA-256 `3a371afec2182e700b815935203f1a439d213b3136abb4193eadb0882d0efa09`)
  - V1 Review: `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_REVIEW_20261123.md` (`17256` B, SHA-256 `2ffdfab8a0500aa1c15d73a6bf8552e37fdebe863fc267c3d9a18ea80aa3735e`)
  - V2 Contract: `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V2_20261123.md` (`52416` B, SHA-256 `c89d4f38876e5d27066fe259489970480ba57c627625d4b899bc8b3ea6d3751e`)
  - V2 Review: `GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_REVIEW_V2_20261123.md` (`11486` B, SHA-256 `57bd17e5073fa92e4f728b959a8af7b01013198473bf4c493ac99c5881cdd3a6`)
- **Baseline Isolated Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `142` `git status --porcelain=v1` entries)
- **Planned `$WT11` Isolation Status**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace` confirmed **ABSENT** (zero premature worktree creation or code edits)

---

## 1. Authoritative Input Parity & Hygiene Verification

All `37/37` pinned entries in V3 Section 1 (`28` Section 1.1 authoritative specs + `$WT10` baseline files and `9` Section 1.2 Stage 2-4 frozen files) matched on-disk bytes and SHA-256 hashes identically (`0` mismatches). `$WT11` does not exist, `$WT10` stays untouched (`142` entries), and `main` `go-backend`/`backend`/`frontend` dirty count is `0`.

---

## 2. V2 Blocker & Advisory Closure Verification

| Finding ID | Prior Status | V3 Closure Status | Exact V3 Verification Evidence |
|---|---|---|---|
| `BLOCKER-11A-V2-01` Part 1 (Global `/status` & `/replay` Authz) | **OPEN (`503` breakdown)** | **CLOSED** | V3 `§4.3` (`lines 240-246`) & `OV11-05` (`line 329`) remove `guard.wrap` and `AuthorizeGlobalConfigWithAuthVersion` completely, keeping `config_global_authz.go` and frozen `config_authz_facts.go` (`298f6c85...`) untouched. Dedicated `AuthorizeGlobalAuditWithAuthVersion` in `audit_ledger.go` checks active user + `AuthVersionCheck` (`401 INVALID_TOKEN` / `TOKEN_EXPIRED` / `TOKEN_REVOKED`, missing header `401 UNAUTHORIZED`) and requires unexpired `PermissionCode == perm && ScopeType == "global" && TenantID == "" && ProjectID == "" && KBID == ""` in one `REPEATABLE READ READ ONLY` TX (`db == nil \|\| !c.rbacEnabled` -> `503 AUTHZ_POLICY_UNAVAILABLE`; non-global roles -> `403 PERMISSION_DENIED`; non-empty scope params -> `400 SCOPE_INVALID`), with positive `200 OK` checks for `super_admin` pinned in `OV11-05`. |
| `BLOCKER-11A-V2-01` Part 2 (`GET /events` Coalescing & Binding Partitioning) | **OPEN (scope ambiguity)** | **CLOSED** | V3 `§4.3` (`lines 248-259`) & `OV11-05` (`line 329`) check header-vs-query mismatches (`400 KB_CROSS_SCOPE`), coalesce `effKB`/`effTenant`/`effProject` (`X-KB-ID` alone routes into **Case A** fail-closed `kbStore.GetKnowledgeBase`), and in **Case B** strictly partition `ResolveAuditReadScopesWithAuthVersion` (`global`, `tenant` -> `Tenants`, `project` -> `(TenantID, ProjectID)`, `kb` -> `(TenantID, ProjectID, KBID)`) so `project`/`kb` bindings never populate `Tenants` and unauthorized `effTenant`/`effProject` filters fail closed with `403 PERMISSION_DENIED`. |
| `ADV-11A-V2-01` (Spill `maxLineBytes` Default) | **OPEN** | **CLOSED** | V3 `§4.1` (`lines 201-204, 207`) + `OV11-03` (`line 327`) explicitly default `AuditRejectionSpillMaxBytes` (`4194304` = `4 MiB`) and `AuditRejectionSpillMaxLineBytes` (`65536` = `64 KiB`) whenever configured `<= 0` while `AuditRejectionSpillPath != ""`, preventing false `len(line) > 0` Step 3 gaps. |
| `ADV-11A-V2-02` (`ArchiveKnowledgeBase` Idempotency) | **OPEN** | **CLOSED** | V3 `§3.3` (`line 177`) + `OV11-02` (`line 326`) explicitly add the early idempotent no-op return `if current.Status == KBStatusArchived { tx.Commit(); return current, nil }` in `knowledge_bases.go` without updating `archived_at` or emitting spurious audit. |
| `BLOCKER-11A-02`, `BLOCKER-11A-03`, `ADV-11A-01`, `ADV-11A-02` | **CLOSED in V2** | **REMAIN CLOSED** | Preserved intact in V3 (`§2.1-§2.3` dialect-branched `id` DDL, `§3.1` lock order, `§3.3` same-TX coverage + `kbSameTXAuditedStore`, `§4.1-§4.2` `<spillPath>.lock` + `<spillPath>.quarantine` + per-batch compaction, `§5.1-§5.2` `doc_qa.py` boundary & drop accounting). |

---

## 3. Bounded Acceptance Scope (`Stage 11B`) & Preserved Governance Boundaries

- **Engineering Authorization**: Contract V3 (`GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md`, SHA-256 `4c2c055991cb67ab23738866c73d7eed48b1286b799f8d3d730147c7204943c2`) is **ACCEPTED** solely as the pre-code technical contract for Stage 11B implementation inside isolated worktree `$WT11` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-02-audit-trace`).
- **Implementation Preconditions**: Step 11B MUST preserve all `9/9` Section 1.2 Stage 2-4 frozen files byte-for-byte, keep Python's `7`-route internal inventory unchanged with zero `admin.*` imports in `doc_qa.py`, pass `go test -race -count=1 ./...`, ALL Real-PG Go `-race` L2 suites (`SKIP=0 FAIL=0`), Python unit + `run_unified_boundary_guards.py` (`0` Stage 11 regressions), and Stage 11 AST/hygiene checks.
- **Formal Governance Boundary Unchanged**: This pre-code technical acceptance does **not** waive or alter `DEVELOPMENT_ACCEPTANCE_ORDERS.json` (`GI-WO-070.02`: `implementation_authorized: false`, `release_gate: "HOLD_NOT_AUTHORIZED"`, `C-AUDIT: DRAFT_NOT_SIGNED`), `FAILURE_FIXTURES.json` (`F-U01-01`, `F-U02-01`, `F-U01-03`: `design_status: "BLOCKED_DECISION"`, `execution: "NOT_RUN"`), or V3 `§6.2` `NOT_PROVED` items (remote SIEM/WORM/retention `T_audit`, generic config CAS beyond `retrieval_mode`, hardware disk power-loss, live production LLM flows).
