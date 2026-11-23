# Stage 10 Step 10A Pre-Code Contract Review (`GI-WO-060.01`..`GI-WO-060.06`)

- **Review ID**: `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_REVIEW_20261122`
- **Reviewed Contract**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_20261122.md` (`23135` bytes, `194` lines, SHA-256 `f1ac39d0454b57aae5931db26e8cefdf01a8ea88fa9eb6a6af5c474e7ca97c03`)
- **Reviewer Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Review Date (UTC)**: `2026-11-22`
- **Verdict**: **`CHANGES_REQUIRED`**

---

## 1. Section 1 Input Parity & Baseline Compatibility Checks

1. **Section 1 Pinned Inputs (`15/15` Exact Match)**:
   - Programmatic verification against disk (`$WT9` `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` + `/home/yuanhuan/projects/GraphInsight/docs/system-redesign`) confirmed `15/15` exact byte counts and SHA-256 digests (`0` mismatches):
     - `4` formal docs: `AUTH_GENERATION_CONTRACT.md` (`10211` B, `9fa26e8c...`), `API_DATA_CONTRACT.md` (`82781` B, `0824fc56...`), `FAILURE_FIXTURES.json` (`477326` B, `554efb54...`), `NEW_TASKS.json` (`124531` B, `2052eb40...`).
     - `11` `$WT9` files: `models.py` (`24027` B), `run_migration_rollback_smoke.py` (`3033` B), `doc_qa_internal.py` (`4437` B), `check_python_internal_route_inventory_unit.py` (`1557` B), `check_migration_cleanup_guards.py` (`50158` B), `handlers.go` (`83888` B), `docqa_native.go` (`16381` B), `docQa.ts` (`2251` B), `kbScope.ts` (`971` B), `adminSession.ts` (`2111` B), `package.json` (`2098` B).
2. **SQLite 3.45.1 / SQLAlchemy 2.0.23 / PG16 Compatibility Verified**:
   - Empirically verified on the host Python `.venv` (`SQLite 3.45.1`, `SQLAlchemy 2.0.23`) that `Index("uq_docqa_stream_events_terminal", "stream_id", unique=True, postgresql_where=text("kind IN ('completed', 'failed', 'cancelled')"), sqlite_where=text("kind IN ('completed', 'failed', 'cancelled')"))` alongside zero ORM `CheckConstraint`s and `server_default=text("false")` / `func.now()` is created and enforces single-terminal-event uniqueness cleanly on SQLite (`IntegrityError` on 2nd terminal event while allowing multiple `text_delta` rows).
   - `go-backend/go.mod` targets `go 1.22` (`go1.22.12 linux/amd64`); registering `/api/v1/docqa/generations` and prefix `/api/v1/docqa/generations/` before `/api/v1/admin/` in `handlers.go` causes zero route shadowing and complies with `check_migration_cleanup_guards.py:350` (`test_go_business_route_registration_stays_explicit`) and `check_python_internal_route_inventory_unit.py` (`7` Python internal routes unchanged).

---

## 2. Pre-Code Contract Blockers (`CHANGES_REQUIRED` Before Stage 10B)

### `BLOCKER-10A-01` — Replay Check Ordering Creates Cross-Principal `high_water_seq` Oracle & Masks Revocation (`§3.3` vs `F-G05-02`, `F-A02`)
- **Finding**: In `§3.3` (`GET /api/v1/docqa/generations/{id}/events?last_seq=N`), Step 1 validates `last_seq > high_water_seq` (`400 INVALID_LAST_SEQ`) **before** Step 2 checks principal ownership (`gen.principal_id == caller_uid`, `403 FORBIDDEN`) and live `admin_users` auth (`401 TOKEN_REVOKED`), and **before** Step 3 checks expiration/truncation (`410 STREAM_EXPIRED`).
- **Impact**:
  1. An unauthorized user `Q` probing `P`'s `generation_id` with varying `?last_seq=N` can distinguish `403 FORBIDDEN` vs `400 INVALID_LAST_SEQ`, leaking `P`'s private `high_water_seq` progress.
  2. A revoked principal (`auth_version` bumped) passing `?last_seq=999` receives `400` instead of `401 TOKEN_REVOKED`, violating `AUTH_GENERATION_CONTRACT.md` §A2.
  3. Expired/truncated streams could misclassify `last_seq` as `400` instead of `410 STREAM_EXPIRED`.
- **Required Fix**: Split purely syntactic parsing of `last_seq` (omitted -> `0`; blank `?last_seq=`, negative `-1`, or non-integer `"abc"` -> `400 INVALID_LAST_SEQ`, zero DB reads) from DB upper-bound checking (`last_seq > high_water_seq`), and mandate exact check order:
  1. Live auth check (`admin_users.is_active == TRUE` and `auth_version` -> `401 TOKEN_REVOKED`).
  2. Syntactic `last_seq >= 0` parse (`400 INVALID_LAST_SEQ`).
  3. Load `docqa_generations`, verify ownership (`gen.principal_id == caller_uid`, else `403 FORBIDDEN`; `404` if unknown) AND KB permission `qa:ask` on `gen.kb_id` (plus conflicting `X-KB-ID` rejection).
  4. Retention/truncation check (`retention_until <= db_now` or `last_seq < min_available_seq - 1` -> `410 STREAM_EXPIRED`).
  5. DB bounds check (`last_seq > high_water_seq` -> `400 INVALID_LAST_SEQ`).

### `BLOCKER-10A-02` — Missing Non-Terminal Guard, `ClaimGeneration` Auth Check & `ReapExpiredGenerationsOnce` AB-BA Lock Inversion (`§3`, `§3.2`, `§3.4` vs `§G1`, `F-G02`)
- **Finding**:
  1. **AB-BA Deadlock in `ReapExpiredGenerationsOnce` (§3.4 line 150)**: `ReapExpiredGenerationsOnce` currently specifies locking `docqa_generations` first (`FOR UPDATE SKIP LOCKED`) and `"checking admin_users first"` afterward. Acquiring `docqa_generations -> admin_users` inverts the global §3 lock order (`admin_users -> docqa_generations -> docqa_stream_events`), risking deadlocks with `TerminateRevokedGeneration`, `AppendStreamEventFenced`, and `CompleteGenerationFenced`.
  2. **Missing Non-Terminal Guard on Auth-Version Mismatch (§3.2 line 119 & §3.4 line 134)**: Both `AppendStreamEventFenced` and `CompleteGenerationFenced` state that on `admin_users.is_active == FALSE OR auth_version != gen.auth_version`, they transition `gen` to `state='failed', error_code='AUTHORIZATION_REVOKED'` + insert a `failed` event. Neither restricts that transition to `gen.state IN ('accepted', 'running')`. A late worker retry after a valid pre-revocation `completed`/`cancelled` commit would overwrite the legal terminal state (`§G1` violation) and fail with `23505` on `uq_docqa_stream_events_terminal`.
  3. **Missing Auth Check in `ClaimGeneration` (§3.2 line 116)**: `ClaimGeneration` does not lock `admin_users` first or fail closed with `failed / AUTHORIZATION_REVOKED` if the principal was revoked while the generation sat in `'accepted'` (`AUTH_GENERATION_CONTRACT.md` §A2 row `"作业领取/重试/恢复"`).
  4. **Deterministic Batch Locking (`TerminateRevokedGeneration`)**: When terminating multiple non-terminal generations of a principal, `docqa_generations` MUST be locked in `ORDER BY generation_id ASC`.
- **Required Fix**:
  - Have `ReapExpiredGenerationsOnce` scan expired `(generation_id, principal_id)` unlocked first (`ORDER BY generation_id ASC`), then lock per-candidate in strict order `admin_users -> docqa_generations` (`FOR UPDATE`), re-validating `state IN ('accepted', 'running')` and expiry inside the lock.
  - Guard revocation terminal writes in `ClaimGeneration`, `AppendStreamEventFenced`, `CompleteGenerationFenced`, `CancelGeneration`, and `ReapExpiredGenerationsOnce` with `IF gen.state IN ('accepted', 'running')` — never overwrite an existing terminal state or insert a 2nd terminal event.
  - Require `ClaimGeneration` to check `admin_users.is_active` and `auth_version` inside `admin_users -> docqa_generations` lock order.

### `BLOCKER-10A-03` — `regenerate=true` Idempotency/Retry Semantics, Blank Key NULL Normalization & Multi-KB/Read-Route Scope (`§2.1`, `§3.1`, `§4` vs `F-G04-01`)
- **Finding**:
  1. **Ambiguous `regenerate=true` Retry vs `attempt + 1` Linkage**: `docqa_generations` has no `parent_generation_id` column and `§3.1` does not specify how `POST /api/v1/docqa/generations` with `regenerate: true` preserves retry idempotency while finding `attempt + 1` (e.g., if a client passes a new `idempotency_key` `K2` with `regenerate: true`, how is the previous generation identified to increment `attempt`, and if a network retry resends `{idempotency_key: K1, regenerate: true}`, how is `G3` duplicate creation prevented?). Also, blank/empty `idempotency_key: ""` MUST explicitly normalize to SQL `NULL` (never `""`, which collides on `uq_docqa_gen_scope_idem`).
  2. **Single-KB vs `authorizeQAEffectiveKBIDs` Slice Mismatch**: `docqa_generations.kb_id` is a single `VARCHAR(100) NOT NULL`, whereas `authorizeQAEffectiveKBIDs` (`qa_scope.go`) accepts multi-KB `kb_ids`. Without an explicit `len(effectiveKBIDs) == 1` guard (`400 SCOPE_INVALID` on multi-KB), `kb_ids[1:]` could be silently dropped. Similarly, §4 must clarify that `GET /.../{id}`, `GET /.../events`, and `POST /.../{id}:cancel` check `checkPermissionWithScope(r, "qa:ask", kbScopeMap(kb))` against `gen.kb_id` (while rejecting conflicting `X-KB-ID` header/query when present—note `frontend/src/services/api.ts:27` automatically injects `X-KB-ID` from `activeKbId`—and permitting omitted `X-KB-ID` for headless/non-header callers).
- **Required Fix**:
  - Add additive optional `parent_generation_id` (`VARCHAR(128) NULL`) or exact `regenerate=true` contract rule: normalize blank `idempotency_key` to `NULL`; allow explicit `parent_generation_id` (verified owned by same `principal_id` and `kb_id`, setting `attempt = parent.attempt + 1`), AND if `regenerate=true` arrives with an `idempotency_key` already matching a `regenerate`-created row `(principal_id, kb_id, idempotency_key)` with matching fingerprint, replay idempotently (`replayed=true`) instead of spawning infinite `attempt + 1` duplicates; if rotating an earlier non-regenerate key, rotate `G_prev.idempotency_key = NULL` atomically inside the transaction.
  - Mandate `len(effectiveKBIDs) == 1` on `POST /api/v1/docqa/generations` (`400 SCOPE_INVALID` otherwise) and explicit KB permission + optional `X-KB-ID` consistency enforcement on all generation read/events/cancel routes.

### `BLOCKER-10A-04` — Missing `no_progress` Timeout (`F-G05-05`), Silent-Tail DB Polling / Missing-Terminal Guard (`F-G03`), and Finite Monotonic `SenderPermit` (`§A4`, `F-A02`)
- **Finding**:
  1. **`F-G05-05` Heartbeat-Without-Progress (`no_progress_timeout`) Missing**: `FAILURE_FIXTURES.json` `F-G05-05` requires two distinct deadline triggers (`"保持心跳但无进展触发no-progress；另轮持续有进展仍触发absolute deadline"`). Contract §2.1 & §3.4 include `lease_expires_at`, `last_progress_at`, and `absolute_deadline`, but lack a `RenewGenerationLeaseFenced` (heartbeat updating `lease_expires_at` ONLY, without advancing `last_progress_at`) and a `no_progress_deadline` / `no_progress_timeout` predicate in `ReapExpiredGenerationsOnce` (`last_progress_at + no_progress_timeout <= db_now` -> `NO_PROGRESS_TIMEOUT` vs `DEADLINE_EXCEEDED` vs `GENERATION_LOST`).
  2. **`F-G03` Silent-Tail Missed-Notification & Incomplete-Terminal Integrity (`AUTH_GENERATION_CONTRACT.md` lines 45–49)**: §3.3 should explicitly specify that live SSE tailing registers wakeup notifications + immediately re-scans `seq > cursor` from DB + runs a bounded DB poll interval so `seq 6` committed right after initial `H=5` with a dropped wakeup still replays cleanly, and that SSE EOF ONLY occurs on a **persisted terminal event** (never synthesizing a frame if `gen.state` is terminal in DB without a matching terminal row in `docqa_stream_events`, failing closed with `STREAM_INTEGRITY_ERROR`). Also specify explicit persist-failure error code (`STREAM_PERSIST_FAILED`) for `F-G05-04`.
  3. **`§A4` Bounded Monotonic `SenderPermit` (`F-A02-06`)**: Specify a concrete `SenderPermit` object (`principal_id`, `auth_version`, `generation_epoch`, `issued_at`, monotonic `deadline`, `evidence_manifest_digest`) checked at BOTH the LLM outbound dispatch gate and prior to every SSE frame `Write()`, failing closed when `now >= permit.deadline` (inclusive at exact `==` boundary) as well as on revoked `auth_version` (while retaining formally signed `C-CAP` `N-030.02` parameters & OS kernel bytes in §6 `NOT_PROVED`).

---

## 3. Non-Blocking Advisories (Stage 10B Implementation Hygiene)

1. **`ADV-10A-01` (Frontend `tsconfig.app.json` Constraints)**: `frontend/tsconfig.app.json` enforces `"verbatimModuleSyntax": true`, `"erasableSyntaxOnly": true`, `"strict": true`, `"noUnusedLocals": true`, and `"noUnusedParameters": true`. `frontend/src/services/generationSession.ts` and `docQa.ts` must use `import type` for type-only imports and avoid TS parameter properties or `enum`s, while coordinating `switchKb` / `logout` cleanly with `frontend/src/services/api.ts`'s `X-KB-ID` interceptor and `frontend/src/store/graphStore.ts`'s `activeKbId`/`selectedCitation`.
2. **`ADV-10A-02` (Persistence-Only L2 Cleanup Hygiene)**: Any new Go Real-PG L2 test (`go-backend/internal/httpserver/generations_l2_realpg_test.go`) should clean up its seeded rows (`t.Cleanup`) or scope IDs cleanly even beyond disposable PG16 QA containers.

---

## 4. Next Action

Revise the Stage 10 Vertical Contract as **V2** (`GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V2_20261122.md`) addressing `BLOCKER-10A-01` through `BLOCKER-10A-04` (keeping V1 and this V1 review unmodified on disk) and resubmit for Stage 10 Step 10A V2 pre-code review.
