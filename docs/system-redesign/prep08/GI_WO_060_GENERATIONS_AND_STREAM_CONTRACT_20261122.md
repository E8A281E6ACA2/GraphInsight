# Stage 10 Vertical Contract — `GI-WO-060.01`..`GI-WO-060.06`: Persistent DocQA Generation Lifecycle, Persist-Before-Send Stream Replay, Stale-Lease Supervisor Takeover, Revocation/Cancel SSE Cutoff, `ADV-9D-01` ReadSnapshot Wiring & Frontend `(principal, kb_id, request_epoch)` Isolation

- **Contract ID**: `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_20261122`
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-060.01` (Ask -> idempotent generation identity & regenerate `F-G04-01`), `GI-WO-060.02` (running -> persist-before-send events `F-G05-04`), `GI-WO-060.03` (disconnect -> gap-free replay & bounded buffer `F-G03-01..05`, `F-G05-01..03`), `GI-WO-060.04` (lost lease / deadline -> single supervisor failure terminal `F-G02-01..03`, `F-G05-05`), `GI-WO-060.05` (revocation/cancel -> content cutoff & terminal `AUTHORIZATION_REVOKED`/`cancelled` `F-A02`, `F-G02-04..06`, plus `ADV-9D-01` ReadSnapshot integration), `GI-WO-060.06` (frontend `(principal, kb_id, request_epoch)` isolation & stream resume `§A5`/`SR-003`).
- **Base Isolated Worktree Reference (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `130` status entries; Stage 9 accepted via `GI055_READ_GATES_AND_PROJECTION_INDEPENDENT_REVIEW.md` `f0949ae9...`).
- **Target Isolated Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT9`'s `130` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at Freeze)

All byte counts and SHA-256 digests measured directly on `yuanhuan@10.200.37.122:/home/yuanhuan/projects/GraphInsight`:

| File | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/AUTH_GENERATION_CONTRACT.md` | `10211` | `9fa26e8c8bcd2f9447f0ecd37089765ee1342d861154155a7573793277557d75` |
| `docs/system-redesign/API_DATA_CONTRACT.md` | `82781` | `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `$WT9/backend/admin/models.py` | `24027` | `ec536e5d48e9cb63074360a3485ac8e71eeadf23b96d955c4872e5ca5e80cc81` |
| `$WT9/backend/tests/run_migration_rollback_smoke.py` | `3033` | `3ef4d6642048b7dd96b7a5d7e140ffb1b437380d5f2e9fc2dcdb7f68f28e442e` |
| `$WT9/backend/api/routes/doc_qa_internal.py` | `4437` | `8e88dd0df1bb669c41055fd17e15de9b1b7c2ccb58a3404ddee35818f82e91de` |
| `$WT9/backend/tests/check_python_internal_route_inventory_unit.py` | `1557` | `b1fd5d22ef1323b854bdd42618b578000be90ee289eb84bbb23441edfe566a2d` |
| `$WT9/backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` |
| `$WT9/go-backend/internal/httpserver/handlers.go` | `83888` | `a77638a2f56e2d013b86e89b59b3a37f90fbffed9673fc2293e17246b94f2721` |
| `$WT9/go-backend/internal/httpserver/docqa_native.go` | `16381` | `762b5e2b17e17eeac1dc4821fdbc12beb5e9ad5d0ec58d4ea586278555fd22d4` |
| `$WT9/frontend/src/services/docQa.ts` | `2251` | `6ecaa4e69925fa6cfa16a94325b0b36a6c3e5795bfa04b046d20ee6f38613035` |
| `$WT9/frontend/src/services/kbScope.ts` | `971` | `32fda02062a9e2fdb9be08a5c334854715f0e6cb0386fc178942352fc0cd2411` |
| `$WT9/frontend/src/services/adminSession.ts` | `2111` | `ab29a30bb3ed35112a918f209d1b96fdf28706d4ac081d3ac9fece4dd7b22357` |
| `$WT9/frontend/package.json` | `2098` | `948e25a57053c80c43c1f9a52c15edca299bfe6ebe24c88185f14a1e4b92b988` |

Frozen invariants carried forward unchanged:
- Keep Python's `7`-route internal route inventory (`check_python_internal_route_inventory_unit.py`) completely intact (ALL new public HTTP generation endpoints live in Go).
- Do NOT alter existing tables (`admin_users`, `admin_jobs`, `knowledge_base_documents`, `chunk_revisions`, `document_publications`, `publication_manifests`, `publication_reader_pins`, etc.).
- `9/9` Stage 2–4 frozen files (including `frontend/tests/identity-client-offline.test.cjs`) MUST remain byte-for-byte identical between `$WT9` and `$WT10`.
- `$WT3..$WT9` and main repo business code directories MUST remain untouched.

---

## 2. Additive Schema & Reversible Dual-Dialect Migration (`backend/admin/migrate_generations_and_streams.py`)

Add 2 ORM models (`backend/admin/models.py`, ZERO ORM `CheckConstraint`s, `server_default=func.now()` on timestamps, portable defaults, dual `postgresql_where`/`sqlite_where` on ALL partial unique indexes) and matching migration script `backend/admin/migrate_generations_and_streams.py` (`--action migrate|rollback [--dry-run] [--database-url ...]`, child `docqa_stream_events` dropped BEFORE `docqa_generations` on rollback):

### 2.1 `docqa_generations` (`DocQAGeneration`)
- `generation_id`: `VARCHAR(128) PRIMARY KEY`
- `stream_id`: `VARCHAR(128) NOT NULL UNIQUE` (`uq_docqa_gen_stream_id`)
- `attempt`: `INTEGER NOT NULL DEFAULT 1` (`CHECK (attempt >= 1)`)
- `principal_id`: `INTEGER NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE`
- `auth_version`: `BIGINT NOT NULL` (`CHECK (auth_version >= 1)`)
- `tenant_id`: `VARCHAR(100) NULL`
- `project_id`: `VARCHAR(100) NULL`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `idempotency_key`: `VARCHAR(128) NULL`
- `request_fingerprint`: `VARCHAR(128) NOT NULL`
- `state`: `VARCHAR(32) NOT NULL DEFAULT 'accepted'` (`CHECK (state IN ('accepted','running','completed','failed','cancelled'))`)
- `error_code`: `VARCHAR(64) NULL`
- `error_message`: `TEXT NULL`
- `generation_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (generation_epoch >= 0)`)
- `claimed_by`: `VARCHAR(128) NULL`
- `lease_expires_at`: `TIMESTAMPTZ NULL`
- `last_progress_at`: `TIMESTAMPTZ NULL`
- `absolute_deadline`: `TIMESTAMPTZ NOT NULL`
- `evidence_manifest_json`: `TEXT NULL`
- `final_answer`: `TEXT NULL`
- `final_citations_json`: `TEXT NULL`
- `retention_until`: `TIMESTAMPTZ NULL`
- `min_available_seq`: `INTEGER NOT NULL DEFAULT 1` (`CHECK (min_available_seq >= 1)`)
- `trace_id`: `VARCHAR(100) NULL`
- `created_at`: `TIMESTAMPTZ NOT NULL` (`func.now()`)
- `updated_at`: `TIMESTAMPTZ NOT NULL` (`func.now()`)
- `finished_at`: `TIMESTAMPTZ NULL`
- Indexes / Constraints:
  - Partial unique index `uq_docqa_gen_scope_idem` on `(principal_id, kb_id, idempotency_key)` `WHERE idempotency_key IS NOT NULL`
  - Index `ix_docqa_gen_state_lease` on `(state, lease_expires_at, absolute_deadline)`

### 2.2 `docqa_stream_events` (`DocQAStreamEvent`)
- `id`: PK (`BIGSERIAL` PG / `INTEGER PRIMARY KEY AUTOINCREMENT` SQLite)
- `generation_id`: `VARCHAR(128) NOT NULL REFERENCES docqa_generations(generation_id) ON DELETE CASCADE`
- `stream_id`: `VARCHAR(128) NOT NULL`
- `seq`: `INTEGER NOT NULL` (`CHECK (seq >= 1)`)
- `kind`: `VARCHAR(32) NOT NULL` (`CHECK (kind IN ('started','text_delta','citation','completed','failed','cancelled'))`)
- `payload_json`: `TEXT NOT NULL DEFAULT '{}'`
- `generation_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (generation_epoch >= 0)`)
- `quarantined`: `BOOLEAN NOT NULL DEFAULT FALSE` (`server_default=text("false")`)
- `created_at`: `TIMESTAMPTZ NOT NULL` (`func.now()`)
- Constraints / Indexes:
  - `UNIQUE (stream_id, seq)` named `uq_docqa_stream_events_stream_seq`
  - Partial unique index `uq_docqa_stream_events_terminal` on `(stream_id)` `WHERE kind IN ('completed', 'failed', 'cancelled')` (**database-enforced at-most-one terminal event per stream!**)
  - Index `ix_docqa_stream_events_gen_seq` on `(generation_id, quarantined, seq)`

Register `backend/tests/check_migrate_generations_and_streams_rollback_unit.py` in `run_migration_rollback_smoke.py` (`14/14` total cases, verifying dry-run, forward, idempotent, rollback from ORM `create_all()`, child-before-parent drop order, and full `check_migration_cleanup_guards.py` isolation!).

---

## 3. Global Lock Order, DB Clock & State Transitions (§G1, §G2, §A2, §A4)

1. **Global Lock Order**: Every state-changing PG/SQLite transaction MUST acquire locks strictly in order:
   1. `admin_users` (`WHERE id = :principal_id FOR UPDATE` / `ORDER BY id`)
   2. `docqa_generations` (`WHERE generation_id = :id FOR UPDATE` / `ORDER BY generation_id`)
   3. `docqa_stream_events` (inserts/updates ordered by `(stream_id, seq)` AFTER locking parent generation!)
   Because revocation (`TerminateRevokedGeneration`), completion (`CompleteGenerationFenced`), event append (`AppendStreamEventFenced`), cancel (`CancelGeneration`), and supervisor takeover (`ReapExpiredGenerationsOnce`) all share this exact lock order, deadlocks are structurally impossible and **at most ONE terminal state + ONE terminal event** can ever commit!
2. **PG Clock**: PG uses `clock_timestamp()` (`clock_timestamp() < lease_expires_at`, `clock_timestamp() < absolute_deadline`, `retention_until <= clock_timestamp()`); SQLite unit tests accept an injectable UTC clock.

### 3.1 Idempotent Ask & Regenerate (`GI-WO-060.01`, `F-G04-01`)
- **`CreateOrGetGeneration` (`POST /api/v1/docqa/generations`)**:
  - Locks `admin_users` (`is_active == TRUE AND auth_version == expected_auth_version` -> `401 TOKEN_REVOKED` BEFORE checking or returning any existing idempotency match!).
  - Computes canonical SHA-256 `request_fingerprint` over normalized `{kb_id, question, top_k, reasoning_profile, conversation_history}`.
  - When `regenerate == False` and `idempotency_key` non-empty:
    - If matching `(principal_id, kb_id, idempotency_key)` exists:
      - If `request_fingerprint` differs -> `409 IDEMPOTENCY_CONFLICT` (`0` mutations).
      - Else return existing `{generation_id, stream_id, attempt, state, replayed: true}` cleanly (`F-G04-01`).
  - When creating fresh OR `regenerate == True` (explicitly clears/rotates prior idempotency or generates new `(generation_id, stream_id, attempt + 1)` with unique new `idempotency_key` suffix / NULL): never splices deltas from any previous `stream_id` (`F-G04-01`).

### 3.2 Persist-Before-Send Event Writer (`GI-WO-060.02`, `F-G05-04`)
- **`ClaimGeneration`** (`accepted` -> `running`, `generation_epoch += 1`, sets `claimed_by`, `lease_expires_at`).
- **`AppendStreamEventFenced`** (for `started`, `text_delta`, `citation`):
  - Acquires `admin_users` -> `docqa_generations` locks in order.
  - Checks `admin_users.is_active == TRUE AND admin_users.auth_version == gen.auth_version` (on mismatch: transitions `gen` via revocation failure `state='failed', error_code='AUTHORIZATION_REVOKED'` + single `failed` event + `generation_epoch += 1` + raises `ErrAuthRevoked`, emitting `0` content!).
  - Requires `gen.state == 'running'`, `gen.generation_epoch == expected_epoch`, `gen.claimed_by == worker_id`, `db_now < gen.lease_expires_at`, `db_now < gen.absolute_deadline`. On `0`-row/expired/lost-epoch mismatch, fails cleanly with `0` inserts into `docqa_stream_events` (`ErrGenerationLost`).
  - Allocates next monotonic `seq = COALESCE(MAX(seq), 0) + 1`, inserts event with `quarantined = FALSE`, updates `gen.last_progress_at = db_now`, optionally extends lease, commits BEFORE returning event to SSE sender (`F-G05-04`: on simulated DB persist failure, `0` bytes ever emitted and supervisor/fail path terminates generation `'failed'`).

### 3.3 Gap-Free Replay, Bounds & Bounded Slow-Client Queue (`GI-WO-060.03`, `F-G03-01..05`, `F-G05-01..04`)
- **`GET /api/v1/docqa/generations/{id}/events?last_seq=N`** (supports `Accept: text/event-stream` SSE & JSON cursor mode):
  1. Validates `last_seq` query parameter: MUST parse as non-negative integer `>= 0` (rejects negative `-1`, non-integer `"abc"`, or `last_seq > high_water_seq` with **`400 INVALID_LAST_SEQ`** and `0` model calls `F-G05-02`).
  2. Checks principal ownership (`gen.principal_id == caller_uid`, else `403 FORBIDDEN` `F-G05-02` `Q` reading `P`'s stream!) AND live `admin_users` (`is_active=TRUE`, `auth_version`, else `401 TOKEN_REVOKED`).
  3. Checks stream expiration/truncation: if `(gen.retention_until IS NOT NULL AND gen.retention_until <= db_now)` OR `(last_seq < gen.min_available_seq - 1)` -> returns **`410 STREAM_EXPIRED`** (`F-G05-03`, `0` fabricated deltas).
  4. Reads ONLY `quarantined = FALSE AND seq > last_seq` ordered by `seq ASC`, deduplicating strictly by `seq` across replay -> live tailing high-water boundary (`F-G03`).
  5. **Short-Lived Sender Permit Before Each SSE Frame (`§A4`)**: before writing each SSE frame to the HTTP response writer, re-verifies `admin_users.auth_version`/`is_active` AND `gen.state != 'failed' || gen.error_code != 'AUTHORIZATION_REVOKED'` AND `event.quarantined == FALSE` — if revoked mid-stream (`F-A02`), emits terminal `event: failed` (`error_code='AUTHORIZATION_REVOKED'`, or stops immediately with `0` post-revocation sensitive content frames) and closes SSE stream cleanly!
  6. **Bounded Slow-Client Queue `B` (`F-G05-01`)**: uses a bounded buffered channel of configurable size `max_queue` (`default 64`, query/header or test override for deterministic testing): overflow drops the slow subscriber connection cleanly with explicit slow-consumer notice without OOM or blocking persistence, allowing seamless reconnect resume via `?last_seq=...` without gaps or duplicate `seq`.

### 3.4 Stale-Lease Supervisor Takeover, Cancel & Revocation Serialization (`GI-WO-060.04`, `060.05`, `F-G02-01..06`, `F-G05-05`, `F-A02`)
- **`CompleteGenerationFenced`**: locks `admin_users` -> `docqa_generations`:
  - Checks `admin_users.is_active == TRUE AND admin_users.auth_version == gen.auth_version` (if revoked -> terminates `state='failed', error_code='AUTHORIZATION_REVOKED'` + single `failed` event, `generation_epoch += 1` `§G1`).
  - Checks `state == 'running'`, `generation_epoch == expected_epoch`, `claimed_by == worker_id`, `db_now < lease_expires_at`, `db_now < absolute_deadline` -> sets `state='completed'`, `final_answer`, `final_citations_json`, `finished_at=db_now`, `generation_epoch += 1`, inserts single `kind='completed'` event.
- **`CancelGeneration` (`POST /api/v1/docqa/generations/{id}:cancel`)**: locks `admin_users` -> `docqa_generations`:
  - If `admin_users` revoked -> if generation non-terminal, terminates `'failed'` / `'AUTHORIZATION_REVOKED'` first (never letting cancel mask revocation! `§G1`), and returns `401 TOKEN_REVOKED`.
  - If `gen.state == 'completed'` -> preserves `'completed'` idempotently (`F-G02-04..06`).
  - If `gen.state == 'cancelled'` -> returns stable `'cancelled'` idempotently.
  - If `gen.state IN ('accepted', 'running')` -> sets `state='cancelled'`, `finished_at=db_now`, `generation_epoch += 1`, inserts single `kind='cancelled'` event (`0` late deltas allowed afterward!).
- **`TerminateRevokedGeneration`** (explicit revocation hook invoked when `auth_version` bumps or user disabled): locks `admin_users` -> `docqa_generations` for all non-terminal generations of `principal_id`, sets `state='failed', error_code='AUTHORIZATION_REVOKED'`, `generation_epoch += 1`, quarantines any unsent/late tail deltas (`quarantined=TRUE`), and inserts single `kind='failed'` event (`error_code='AUTHORIZATION_REVOKED'`; NEVER `"REVOKED"` state/kind!).
- **`ReapExpiredGenerationsOnce`**: locks expired (`state IN ('accepted','running') AND (lease_expires_at <= clock_timestamp() OR absolute_deadline <= clock_timestamp())`) generations (`FOR UPDATE SKIP LOCKED`) checking `admin_users` first (`AUTHORIZATION_REVOKED` vs `DEADLINE_EXCEEDED` vs `GENERATION_LOST`), sets `state='failed'`, `generation_epoch += 1`, inserts single `kind='failed'` event. If valid worker won `'completed'` before reaper locked the row, reaper affects `0` rows (`F-G02-03`).

### 3.5 Python Generation Worker & `ADV-9D-01` Live `ReadSnapshot` Wiring (`backend/services/generation_service.py`)
- Executes live generation workflow end-to-end inside Python WITHOUT adding any new HTTP route to `check_python_internal_route_inventory_unit.py` (`7` routes untouched!):
  1. Claims `accepted` generation via `claim_generation(...)`.
  2. Opens real Stage 9 `ReadSnapshot` (`open_read_snapshot` with `operator_id`, `expected_auth_version`, `kb_ids`) -> persists `evidence_manifest_json` (`manifest_id`, `doc_id`, `generation`, `pin_ids`) onto `docqa_generations`.
  3. Runs Stage 9 gated retrieval / DocQA checkpoints (`verify_read_snapshot_active`), persisting `started` -> `text_delta` -> `citation` via fenced `append_stream_event_fenced` BEFORE completion, calls `complete_generation_fenced`, and ALWAYS releases `ReadSnapshot` pins in `finally` (`close_read_snapshot`). On mid-flight revocation (`AuthorizationRevokedError` / `TOKEN_REVOKED`) -> calls `terminate_revoked_generation`.

---

## 4. Go Native Generation HTTP Routes (`adminstore/generations.go`, `httpserver/generations_native.go`, `handlers.go`)

- Register `/api/v1/docqa/generations` (`POST` -> `CreateOrGetGeneration`) and `/api/v1/docqa/generations/` (`GET /.../events` SSE/JSON cursor replay, `GET /.../{id}` status, `POST /.../{id}:cancel`) cleanly BEFORE `/api/v1/admin/` fallback in `handlers.go` behind `guard.wrap("qa:ask", ...)` (`401 TOKEN_REVOKED` on revoked JWT, `403` on non-owner or unauthorized KB via `authorizeQAEffectiveKBIDs` / KB check).
- Keep all existing `/api/docqa`, `/api/docqa/deep-research`, and `/api/docqa/health` routes 100% compatible with existing tests (`docqa_native_test.go`, `check_internal_delegation_unit.py`).

---

## 5. Frontend `(principal, kb_id, request_epoch)` Epoch Isolation (`frontend/src/services/generationSession.ts`, `docQa.ts`)

1. Create `frontend/src/services/generationSession.ts` implementing `GenerationSessionController`:
   - Immutable active epoch state `{ principalEpoch, principalId, kbId, requestEpoch }`.
   - `switchPrincipal(nextPrincipalId)` and `switchKb(nextKbId)` and `logout()` MUST:
     1. Increment `principalEpoch` (on principal change/logout) / `requestEpoch`, invalidating all prior in-flight requests and SSE cursors FIRST.
     2. Abort registered `AbortController`s (best-effort network cancellation).
     3. Clear scoped chat messages, citations, conversation history (`filter/reset`), draft buffers, and generation caches (`0` bytes from `A` retained in `B`!).
   - `beginGeneration(question)` stamps `{ principalEpoch, principalId, kbId, requestEpoch }` on the request token; `acceptResponse(token, payload)`, `acceptStreamEvent(token, event)`, and `finishLoading(token)` drop stale callbacks silently whenever ANY component of `token` differs from current active state (`A` paused -> switch `KB B` or logout -> delayed `A` response/SSE/finally leaves `B` `0` dirty writes and `loading == false` untouched!).
   - Tracks `lastSeq` for gap-free SSE reconnect deduplicating duplicate `seq`, and exposes clean terminal statuses (`AUTHORIZATION_REVOKED`, `STREAM_EXPIRED`, `GENERATION_LOST`, `cancelled`).
2. Wire additive typed helpers into `frontend/src/services/docQa.ts` (preserving existing `askDocQa` / `DocQaCitation` / `DocQaResponse` exports!) without touching frozen `frontend/tests/identity-client-offline.test.cjs` or `kbScope.ts` exports.
3. Add standalone Node unit suite `frontend/tests/generation-epoch-offline.test.cjs` testing ALL `GI-WO-060.06` / `§A5` concurrency/epoch/resume scenarios.

---

## 6. Explicit `NOT_PROVED` Perimeter

Stage 10 deliverables, QA reports, Non-Author Review, and Checklist MUST explicitly state in `NOT_PROVED`:
1. Live external LLM vendor streaming API calls and un-deliverable OS TCP kernel socket bytes flushed prior to `Write()` cutoff (`§A4`).
2. Formally signed `C-CAP` (`N-030.02`: frozen `T_auth`, slow-client buffer limit `B`, retention window & clock tolerance) owner receipts.
3. `GI-WO-070.02` (business audit failure fail-closed + full trace continuity) and Stage 10 Playwright live browser UI E2E.
4. Offline-skipped `TestP6*`, pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production acceptance.

---

## 7. Observable Verification Matrix (`OV10-01` .. `OV10-07`)

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV10-01` | Migration, ORM Rollback & PG Constraints | `migrate_generations_and_streams.py` full dry-run/forward/idempotent/rollback/re-migrate on SQLite (`Base.metadata.create_all()`) & PG16; `check_migrate_generations_and_streams_rollback_unit.py` in `run_migration_rollback_smoke.py` (`14/14`); PG `23514` & `23505` incl. partial unique `uq_docqa_stream_events_terminal` blocking a 2nd terminal event. |
| `OV10-02` | `GI-WO-060.01` `F-G04-01` Ask Idempotency & Regenerate | Same `(principal, kb, K, fingerprint)` returns existing `generation_id`/`stream_id` (`replayed=true`); diff fingerprint -> `409 IDEMPOTENCY_CONFLICT`; `regenerate=true` allocates new `(generation_id, stream_id, attempt+1)` without splicing old deltas; revoked user on `K` -> `401 TOKEN_REVOKED`, `0` old content. |
| `OV10-03` | `GI-WO-060.02/.03` `F-G03` & `F-G05-01..04` Replay & Buffer | Persist-before-send DB fault sends `0` SSE bytes & terminates `failed`; `?last_seq=2` replays `3..6` gap-free & dedups across high-water live tail without cross-principal `X_ONLY`; invalid/negative/`> high_water` `last_seq` -> `400 INVALID_LAST_SEQ`; expired stream -> `410 STREAM_EXPIRED`; slow-client buffer `B` bounded & resumes gap-free. |
| `OV10-04` | `GI-WO-060.04` `F-G02-01..06` & `F-G05-05` Takeover vs Cancel/Complete | Barrier `cancel` vs `append`/`complete` (`cancel` first -> `cancelled` + `0` late append/finish; `complete` first -> preserved); expired lease / `absolute_deadline` supervisor takeover -> single `failed` (`GENERATION_LOST`/`DEADLINE_EXCEEDED`), stale worker append `0` rows; valid winner `completed` -> supervisor CAS `0` rows. |
| `OV10-05` | `GI-WO-060.05` `F-A02` & `ADV-9D-01` Revocation Cutoff + ReadSnapshot | Mid-stream `auth_version` bump -> `state='failed', error_code='AUTHORIZATION_REVOKED'` + single `failed` event (no `REVOKED` state/kind), quarantines tail deltas, cuts off SSE with `0` sensitive content frames; completed-before-revocation stays `completed` while replay returns `401`; cancel cannot mask revocation; Python `generation_service` runs with real Stage 9 `ReadSnapshot` (`evidence_manifest_json`) and aborts on pin expiry/tombstone. |
| `OV10-06` | `GI-WO-060.06` Frontend Epoch Isolation | `frontend/tests/generation-epoch-offline.test.cjs` + triple `tsc --noEmit --incremental false` pass: `A` paused -> switch `KB B` / user swap / logout -> delayed `A` response/SSE/finally drops silently with `0` `A` bytes in `B`'s store/chat/history/payload, resume deduplicates `seq`, `identity-client-offline.test.cjs` (`11/11`) untouched. |
| `OV10-07` | Full Regression & Clean Hygiene | `go test -race -count=1 ./...` (`0` fail), ALL `9/9` Real-PG Go `-race` L2 suites (`SKIP=0 FAIL=0`), `run_unified_boundary_guards.py` `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`), `check_python_internal_route_inventory_unit.py` (`7` routes OK), Stage 10 AST selfcheck (`0` findings), `9/9` frozen files unchanged, `0` containers/procs/`/tmp/gi060*`, `qa-go-gateway.stderr` `0` B. |
