# Stage 10 Vertical Contract V3 — `GI-WO-060.01`..`GI-WO-060.06`: Persistent DocQA Generation Lifecycle, Persist-Before-Send Stream Replay, Stale-Lease Supervisor Takeover, Revocation/Cancel SSE Cutoff, `ADV-9D-01` ReadSnapshot Wiring & Frontend `(principal, kb_id, request_epoch)` Isolation

- **Contract ID**: `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V3_20261122`
- **Revision Lineage**: Supersedes V2 (`25892` B, `c771c735b32a1119874d8f584fbc794637a561bee9958bbbeb048054235eebf4`), resolving `BLOCKER-10A-V2-01` (restoring exact 64-hex SHA-256 of `$WT9/frontend/tsconfig.app.json`) and `BLOCKER-10A-V2-02` (restoring normative `CompleteGenerationFenced` specification + preserving `'failed'` alongside `'completed'`/`'cancelled'` in `CancelGeneration`) from V2 Review (`GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_REVIEW_V2_20261122.md`, `6314` B, SHA-256 `b38bda54fccbc7d9e5bc260981675b132464885c85f1951da943a311093d8d98`). All prior V1/V2 contracts and reviews remain unmodified on disk.
- **Date**: `2026-11-22`
- **Work Orders Covered**: `GI-WO-060.01`..`GI-WO-060.06` (`F-G02-01..06`, `F-G03-01..05`, `F-G04-01`, `F-G05-01..05`, `F-A02`, `§A1`–`§A5`, `§G1`–`§G2`, `SR-003`, `ADV-9D-01`).
- **Base Isolated Worktree Reference (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `130` status entries; Stage 9 accepted via `GI055_READ_GATES_AND_PROJECTION_INDEPENDENT_REVIEW.md` `f0949ae9...`).
- **Target Isolated Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + exact copy of `$WT9`'s `130` status entries).

---

## 1. Authoritative Inputs & Pinned File Hashes (Verified at V2 Freeze)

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
| `$WT9/go-backend/internal/httpserver/qa_scope.go` | `11677` | `e95cd259f47af06c3679ec6fa3a4d1b57937d29865cad1a104d888caeaedcb16` |
| `$WT9/frontend/src/services/docQa.ts` | `2251` | `6ecaa4e69925fa6cfa16a94325b0b36a6c3e5795bfa04b046d20ee6f38613035` |
| `$WT9/frontend/src/services/kbScope.ts` | `971` | `32fda02062a9e2fdb9be08a5c334854715f0e6cb0386fc178942352fc0cd2411` |
| `$WT9/frontend/src/services/adminSession.ts` | `2111` | `ab29a30bb3ed35112a918f209d1b96fdf28706d4ac081d3ac9fece4dd7b22357` |
| `$WT9/frontend/src/services/api.ts` | `2070` | `c51597daf9442458102581f3123bfdf1dc05cd2f9e4f4bdb74f9649188cd03bf` |
| `$WT9/frontend/tsconfig.app.json` | `732` | `922bc5bfb41bdc0768023b2487d54b3ae23c587d999024d4f32cde879ae6f4d8` |
| `$WT9/frontend/package.json` | `2098` | `948e25a57053c80c43c1f9a52c15edca299bfe6ebe24c88185f14a1e4b92b988` |

Frozen invariants carried forward unchanged:
- Keep Python's `7`-route internal route inventory (`check_python_internal_route_inventory_unit.py`) untouched (ALL new public HTTP generation endpoints live in Go).
- Do NOT alter existing tables (`admin_users`, `admin_jobs`, `knowledge_base_documents`, `chunk_revisions`, `document_publications`, `publication_manifests`, `publication_reader_pins`, etc.).
- `9/9` Stage 2–4 frozen files (including `frontend/tests/identity-client-offline.test.cjs`) MUST remain byte-for-byte identical between `$WT9` and `$WT10`.
- `$WT3..$WT9` and main repo business code directories MUST remain untouched.

---

## 2. Additive Schema & Reversible Dual-Dialect Migration (`BLOCKER-10A-03` & `10A-04` Columns Added)

Add 2 ORM models (`backend/admin/models.py`, ZERO ORM `CheckConstraint`s, `server_default=func.now()` on timestamps, portable defaults, dual `postgresql_where`/`sqlite_where` on partial unique indexes) and matching `backend/admin/migrate_generations_and_streams.py` (`--action migrate|rollback [--dry-run] [--database-url ...]`, child `docqa_stream_events` dropped BEFORE `docqa_generations` on rollback):

### 2.1 `docqa_generations` (`DocQAGeneration`)
- `generation_id`: `VARCHAR(128) PRIMARY KEY`
- `stream_id`: `VARCHAR(128) NOT NULL UNIQUE` (`uq_docqa_gen_stream_id`)
- `parent_generation_id`: `VARCHAR(128) NULL` (tracks `regenerate=true` retry lineage cleanly without splicing old stream events)
- `attempt`: `INTEGER NOT NULL DEFAULT 1` (`CHECK (attempt >= 1)`)
- `is_regenerate`: `BOOLEAN NOT NULL DEFAULT FALSE` (`server_default=text("false")`)
- `principal_id`: `INTEGER NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE`
- `auth_version`: `BIGINT NOT NULL` (`CHECK (auth_version >= 1)`)
- `tenant_id`: `VARCHAR(100) NULL`
- `project_id`: `VARCHAR(100) NULL`
- `kb_id`: `VARCHAR(100) NOT NULL`
- `idempotency_key`: `VARCHAR(128) NULL` (blank/whitespace normalized to SQL `NULL`)
- `request_fingerprint`: `VARCHAR(128) NOT NULL`
- `state`: `VARCHAR(32) NOT NULL DEFAULT 'accepted'` (`CHECK (state IN ('accepted','running','completed','failed','cancelled'))`)
- `error_code`: `VARCHAR(64) NULL`
- `error_message`: `TEXT NULL`
- `generation_epoch`: `BIGINT NOT NULL DEFAULT 0` (`CHECK (generation_epoch >= 0)`)
- `claimed_by`: `VARCHAR(128) NULL`
- `lease_expires_at`: `TIMESTAMPTZ NULL`
- `last_progress_at`: `TIMESTAMPTZ NOT NULL` (`func.now()`)
- `no_progress_deadline`: `TIMESTAMPTZ NOT NULL` (initialized on create/claim; advanced ONLY when real persisted event progress commits, NOT by heartbeat renewal `F-G05-05`!)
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
- Constraints / Indexes:
  - Partial unique index `uq_docqa_gen_scope_idem` on `(principal_id, kb_id, idempotency_key)` `WHERE idempotency_key IS NOT NULL` (with both `postgresql_where` and `sqlite_where`)
  - Index `ix_docqa_gen_state_lease` on `(state, lease_expires_at, no_progress_deadline, absolute_deadline)`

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
  - Partial unique index `uq_docqa_stream_events_terminal` on `(stream_id)` `WHERE kind IN ('completed', 'failed', 'cancelled')` (`postgresql_where` + `sqlite_where`)
  - Index `ix_docqa_stream_events_gen_seq` on `(generation_id, quarantined, seq)`

Register `backend/tests/check_migrate_generations_and_streams_rollback_unit.py` in `run_migration_rollback_smoke.py` (`14/14` cases, complying with `check_migration_cleanup_guards.py` isolation rules).

---

## 3. Global Lock Order, Non-Terminal Guards, Reaper & `SenderPermit` (`BLOCKER-10A-01..04` Closed)

### 3.1 Lock Order & Non-Terminal Guard (`BLOCKER-10A-02`)
- **Strict Global Lock Order**: ALL state-changing transactions MUST lock strictly in ascending order:
  1. `admin_users` (`WHERE id = :principal_id ORDER BY id FOR UPDATE`)
  2. `docqa_generations` (`WHERE generation_id = :id ORDER BY generation_id FOR UPDATE` — and when locking multiple rows for a user in `TerminateRevokedGeneration`, always `ORDER BY generation_id ASC FOR UPDATE`)
  3. `docqa_stream_events` (inserts/updates ordered by `(stream_id, seq)` ONLY after locking parent `docqa_generations`)
- **Strict Non-Terminal Guard**: Inside EVERY mutating helper (`ClaimGeneration`, `RenewGenerationLeaseFenced`, `AppendStreamEventFenced`, `CompleteGenerationFenced`, `CancelGeneration`, `TerminateRevokedGeneration`, `ReapExpiredGenerationsOnce`), revocation/failure termination MUST check `IF gen.state IN ('accepted', 'running')` before updating state or inserting a `failed` event — **NEVER overwriting an already-`completed`/`cancelled`/`failed` generation or hitting `23505` on `uq_docqa_stream_events_terminal`!**

### 3.2 `CreateOrGetGeneration` & `regenerate=true` (`BLOCKER-10A-03`)
- Locks `admin_users` (`is_active=TRUE AND auth_version==expected_auth_version` -> `401 TOKEN_REVOKED`) BEFORE inspecting or returning any existing generation.
- Normalizes `idempotency_key = strings.TrimSpace(raw)` so blank `""` becomes SQL `NULL` (never stored as `""`).
- Computes canonical SHA-256 `request_fingerprint` over normalized `{kb_id, question, top_k, reasoning_profile, conversation_history}`.
- **Non-regenerate (`regenerate == false`)**: if non-empty `(principal_id, kb_id, idempotency_key)` exists -> same `request_fingerprint` returns existing `{generation_id, stream_id, attempt, state, replayed: true}` (`F-G04-01`); diff `request_fingerprint` -> `409 IDEMPOTENCY_CONFLICT` (`0` mutations).
- **`regenerate == true` Retry & Rotation (`BLOCKER-10A-03`)**:
  - If optional `parent_generation_id` is supplied: load parent (`docqa_generations`), verify `parent.principal_id == caller_uid AND parent.kb_id == kb_id` (`403`/`404` otherwise), and set `attempt = parent.attempt + 1`.
  - If non-empty `idempotency_key` matches an existing row `existing`:
    - If `existing.is_regenerate == true`: check `request_fingerprint`; matching -> return `{generation_id: existing.generation_id, stream_id: existing.stream_id, attempt: existing.attempt, state: existing.state, replayed: true}` (idempotent retry of lost regenerate response without spawning `G3` duplicate!), conflicting -> `409 IDEMPOTENCY_CONFLICT`.
    - If `existing.is_regenerate == false` (client reused old Ask key `K` with `regenerate: true`): atomically clear `existing.idempotency_key = NULL` inside the TX, set `parent_generation_id = existing.generation_id`, `attempt = existing.attempt + 1`, `is_regenerate = true`, and insert brand-new `(generation_id, stream_id, attempt)` preserving `existing`'s events untouched and zero delta splicing!

### 3.3 `ClaimGeneration`, Heartbeat vs Progress & Persist-Before-Send (`BLOCKER-10A-02` & `10A-04`)
- **`ClaimGeneration`**: locks `admin_users -> docqa_generations`. If revoked (`!is_active || auth_version != gen.auth_version`) while `gen.state == 'accepted'`, terminates `state='failed', error_code='AUTHORIZATION_REVOKED'`, bumps `generation_epoch += 1`, inserts single `failed` event, returns `ErrAuthRevoked`. If `state == 'accepted'`, transitions `running`, `generation_epoch += 1`, sets `claimed_by`, `lease_expires_at = db_now + lease_ttl`, `last_progress_at = db_now`, `no_progress_deadline = db_now + no_progress_ttl`.
- **`RenewGenerationLeaseFenced` (`BLOCKER-10A-04`, `F-G05-05`)**: extends `lease_expires_at = db_now + lease_ttl` ONLY (requires `state='running'`, matching `(generation_epoch, claimed_by)`, valid auth, `db_now < lease_expires_at AND db_now < no_progress_deadline AND db_now < absolute_deadline`). **Deliberately does NOT advance `last_progress_at` or `no_progress_deadline`** so heartbeating without real persisted event progress triggers `NO_PROGRESS_TIMEOUT`!
- **`AppendStreamEventFenced`**: locks `admin_users -> docqa_generations`:
  - Checks `admin_users.is_active && auth_version == gen.auth_version`: if revoked and `gen.state IN ('accepted','running')`, terminates `state='failed', error_code='AUTHORIZATION_REVOKED'`, `generation_epoch += 1`, inserts single `failed` event, raises `ErrAuthRevoked` (`0` content deltas persisted/sent!).
  - Checks `state == 'running'`, `(generation_epoch, claimed_by)`, `db_now < lease_expires_at`, `db_now < no_progress_deadline`, `db_now < absolute_deadline`. On failure -> `0` rows inserted into `docqa_stream_events` (`ErrGenerationLost`).
  - Inserts next monotonic `seq` with `quarantined = FALSE`, advances `last_progress_at = db_now` and `no_progress_deadline = min(absolute_deadline, db_now + no_progress_ttl)`, extends `lease_expires_at = db_now + lease_ttl`. On DB persist error (`F-G05-04`) -> sends `0` bytes and terminates generation with `error_code = 'STREAM_PERSIST_FAILED'`, single `failed` event.

### 3.4 Exact Replay Check Ordering, Silent-Tail Polling & Terminal EOF (`BLOCKER-10A-01` & `10A-04`)
- **`GET /api/v1/docqa/generations/{id}/events?last_seq=N`** MUST execute checks in this exact non-leaking order (`BLOCKER-10A-01`):
  1. **Live Principal Auth**: lock/verify `admin_users.is_active == TRUE AND auth_version` (`401 TOKEN_REVOKED` BEFORE parsing `last_seq` or touching `docqa_generations`!).
  2. **Syntactic `last_seq` Parse**: omitted -> `0`; blank `""`, negative `-1`, non-integer -> **`400 INVALID_LAST_SEQ`** (0 DB generation reads).
  3. **Existence, Ownership & Scope (`BLOCKER-10A-03`)**: load `docqa_generations`: unknown ID -> `404 NOT_FOUND`; `gen.principal_id != caller_uid` -> **`403 FORBIDDEN`** (`F-G05-02` `Q` probing `P` gets `403`, never `high_water_seq`!); if `X-KB-ID` header/query provided and `!= gen.kb_id` -> `400 KB_CROSS_SCOPE`; verify KB `qa:ask` scope permission on `gen.kb_id` (`checkPermissionWithScope(r, "qa:ask", kbScopeMap(kb))`).
  4. **Retention & Truncation**: if `(gen.retention_until IS NOT NULL AND gen.retention_until <= db_now)` OR `(last_seq < gen.min_available_seq - 1)` -> **`410 STREAM_EXPIRED`** (`F-G05-03`, 0 fabricated deltas).
  5. **Upper-Bound Cursor**: fetch `high_water_seq = COALESCE(MAX(seq), 0) FROM docqa_stream_events WHERE stream_id = :sid AND quarantined = FALSE`; if `last_seq > high_water_seq` -> **`400 INVALID_LAST_SEQ`**.
- **Missed-Notification Recovery & Persisted Terminal EOF (`BLOCKER-10A-04`)**:
  - Live SSE tailing registers wakeup subscriber FIRST, IMMEDIATELY executes a fresh DB rescan (`seq > cursor AND quarantined = FALSE ORDER BY seq ASC`) catching any event committed concurrently (`F-G03` `seq 6` after initial `H=5`), runs a bounded DB poll ticker (`e.g. 50ms`) as fallback if wakeups are dropped, deduplicates strictly by `seq > cursor`, and terminates the SSE stream cleanly ONLY after reading a **persisted terminal event** (`completed|failed|cancelled`).
  - If `docqa_generations.state IN ('completed','failed','cancelled')` in DB while NO non-quarantined terminal event exists in `docqa_stream_events`: never synthesize a fake terminal event — fail closed emitting error **`STREAM_INTEGRITY_ERROR`** and closing stream!
- **Bounded Slow-Client Queue `B` (`F-G05-01`)**: uses bounded channel capacity `max_queue` (`default 64`, configurable for adversarial overflow tests): slow client overflow closes its SSE writer cleanly without OOM or blocking persistence, allowing seamless reconnect resume from `last_seq` with `0` gaps/dupes.

### 3.5 AB-BA Free Supervisor Reaper, Cancel & `SenderPermit` (`BLOCKER-10A-02` & `10A-04`)
- **`ReapExpiredGenerationsOnce`**:
  - Step 1 (UNLOCKED scan): `SELECT generation_id, principal_id FROM docqa_generations WHERE state IN ('accepted','running') AND (lease_expires_at <= clock_timestamp() OR no_progress_deadline <= clock_timestamp() OR absolute_deadline <= clock_timestamp()) ORDER BY generation_id ASC LIMIT 50`.
  - Step 2 (per candidate inside TX, strict `admin_users -> docqa_generations` lock order `FOR UPDATE`): re-verify `gen.state IN ('accepted','running')` AND at least one expiry predicate holds (`lease <= now OR no_progress <= now OR abs <= now`). Select deterministic `error_code` priority: (1) `!user.is_active || user.auth_version != gen.auth_version` -> `AUTHORIZATION_REVOKED`, (2) `abs <= now` -> `DEADLINE_EXCEEDED`, (3) `no_progress <= now` -> `NO_PROGRESS_TIMEOUT`, (4) `lease <= now` -> `GENERATION_LOST`. Set `state='failed'`, `error_code`, `generation_epoch += 1`, `finished_at=db_now`, insert single `kind='failed'` event. Zero AB-BA deadlocks; if worker committed `'completed'` before lock, re-check sees terminal state and affects `0` rows (`F-G02-03`).
- **`CompleteGenerationFenced`**: locks `admin_users -> docqa_generations -> docqa_stream_events` in strict global lock order:
  - Checks `admin_users.is_active == TRUE AND admin_users.auth_version == gen.auth_version`: if revoked and `gen.state IN ('accepted', 'running')`, sets `state='failed', error_code='AUTHORIZATION_REVOKED'`, `generation_epoch += 1`, `finished_at=db_now`, inserts single `kind='failed'` event (`error_code='AUTHORIZATION_REVOKED'`), and returns `ErrAuthRevoked` (never overwriting an already-terminal row or violating `uq_docqa_stream_events_terminal`).
  - Checks `gen.state == 'running'`, `gen.generation_epoch == expected_epoch`, `gen.claimed_by == worker_id`, `db_now < gen.lease_expires_at`, `db_now < gen.no_progress_deadline`, and `db_now < gen.absolute_deadline` (failing closed with `0` mutations / `ErrGenerationLost` on any mismatch).
  - Atomically sets `state='completed'`, persists `final_answer`, `final_citations_json`, `finished_at=db_now`, `last_progress_at=db_now`, `retention_until`, bumps `generation_epoch += 1`, and inserts single terminal `kind='completed'` event (`seq = max_seq + 1`, `quarantined = FALSE`) in the SAME transaction.
- **`CancelGeneration` & `TerminateRevokedGeneration`**: both lock `admin_users` FIRST -> `docqa_generations` (`ORDER BY generation_id ASC`) -> `docqa_stream_events`:
  - `CancelGeneration`: if `admin_users` revoked -> invoke revocation termination ONLY when `gen.state IN ('accepted', 'running')` (so cancel NEVER masks revocation, and already-terminal states never trigger `23505`!), and return `401 TOKEN_REVOKED`; if `gen.state IN ('completed', 'failed', 'cancelled')` -> preserve the existing terminal state idempotently (`completed` stays `completed`, `failed` stays `failed`, `cancelled` stays `cancelled`, `F-G02-04..06`, `0` second terminal events!); if `gen.state IN ('accepted', 'running')` -> set `state='cancelled'`, `finished_at=db_now`, `generation_epoch += 1`, insert single `cancelled` event.
  - `TerminateRevokedGeneration`: for non-terminal (`accepted`/`running`) rows of `principal_id`, set `state='failed', error_code='AUTHORIZATION_REVOKED'`, `generation_epoch += 1`, set `quarantined = TRUE` on any post-revocation deltas if flagged, and insert single `kind='failed'` event (`error_code='AUTHORIZATION_REVOKED'`, NEVER `"REVOKED"`!).
- **Monotonic `SenderPermit` (`§A4`, `F-A02`)**:
  - Concrete struct `SenderPermit{PrincipalID, AuthVersion, GenerationEpoch, IssuedAt, Deadline, EvidenceManifestDigest}` evaluated at (a) LLM outbound adapter call AND (b) right before EVERY SSE frame `Write()`. Rejects whenever `now >= permit.Deadline` (inclusive `>=`) OR `admin_users` revoked (`auth_version` bumped) OR `gen.state == 'failed' && error_code == 'AUTHORIZATION_REVOKED'`, writing `0` post-cutoff sensitive content frames!

### 3.6 Python Generation Service & `ADV-9D-01` Live `ReadSnapshot` Integration (`backend/services/generation_service.py`)
- Executes full generation workflow in Python without modifying `check_python_internal_route_inventory_unit.py` (`7` routes untouched):
  - Claims `'accepted'`, acquires finite `SenderPermit` + Stage 9 `open_read_snapshot` (recording `evidence_manifest_json` + pins on `docqa_generations`), executes `verify_read_snapshot_active` + `SenderPermit.check(now)` pre-LLM & pre-delta, persists via `append_stream_event_fenced` / `complete_generation_fenced`, handles DB persist failure -> `STREAM_PERSIST_FAILED`, handles `AuthorizationRevokedError` -> `terminate_revoked_generation`, and ALWAYS calls `close_read_snapshot` in `finally`.

---

## 4. Go Native HTTP Generation Routes (`BLOCKER-10A-03` & `ADV-10A-02` Addressed)

- Register `/api/v1/docqa/generations` (`POST`) and `/api/v1/docqa/generations/` (`GET /{id}`, `POST /{id}:cancel`, `GET /{id}/events`) before `/api/v1/admin/` in `handlers.go` behind `guard.wrap("qa:ask", ...)`:
  - `POST /api/v1/docqa/generations`: enforces `resolveQARequestScope` + `authorizeQAEffectiveKBIDs` AND requires `len(effectiveKBIDs) == 1` (**rejects multi-KB requests with `400 SCOPE_INVALID`** per `BLOCKER-10A-03`).
  - `GET /{id}`, `POST /{id}:cancel`, `GET /{id}/events`: enforce `401` live `auth_version` first, ownership (`403`/`404`), conflicting `X-KB-ID` rejection (`400 KB_CROSS_SCOPE`, permitting omitted `X-KB-ID` for headless callers while compatible with `api.ts`'s injected `X-KB-ID`), and `guard.checkPermissionWithScope(r, "qa:ask", kbScopeMap(kb))`.
- Keep `docqa_native_test.go`, `docqa_native.go`, and `TestGenerationsAndStreamL2RealPG` (`t.Cleanup` row cleanup `ADV-10A-02`) clean.

---

## 5. Frontend `(principal, kb_id, request_epoch)` Epoch Isolation (`ADV-10A-01` Addressed)

- `frontend/src/services/generationSession.ts` (strictly adhering to `tsconfig.app.json` `"verbatimModuleSyntax": true`, `"erasableSyntaxOnly": true`, `"strict": true`, `"noUnusedLocals": true`, `"noUnusedParameters": true`):
  - Maintains immutable tuple `{ principalEpoch, principalId, kbId, requestEpoch }` + optional coordinator callbacks syncing cleanly with `useGraphStore` (`activeKbId`, `selectedCitation`) and `api.ts`'s `X-KB-ID` interceptor.
  - `switchPrincipal`, `switchKb`, `logout`: increment epoch BEFORE clearing scoped chat/citations/history/cache and aborting active `AbortController`s; drops ALL stale delayed responses, SSE events, `loading`, `error`, and `finally` callbacks (`0` `A` bytes written to `B`!).
  - Supports monotonic `seq` deduplication, gap-free reconnect (`last_seq`), and explicit `STREAM_EXPIRED` / `AUTHORIZATION_REVOKED` / `GENERATION_LOST` / `NO_PROGRESS_TIMEOUT` / `DEADLINE_EXCEEDED` terminal states.
- Expose typed helpers in `frontend/src/services/docQa.ts` (keeping existing exports intact), leave frozen `identity-client-offline.test.cjs` untouched, and add `frontend/tests/generation-epoch-offline.test.cjs`.

---

## 6. Explicit `NOT_PROVED` Perimeter

Stage 10 deliverables, QA reports, Non-Author Review, and Checklist MUST explicitly list in `NOT_PROVED`:
1. Live external LLM vendor streaming API calls and un-deliverable OS TCP kernel socket bytes flushed prior to `SenderPermit` / `Write()` cutoff (`§A4`).
2. Formally signed `C-CAP` (`N-030.02`: frozen `T_auth`, slow-client buffer limit `B`, `no_progress` / `absolute_deadline` / retention windows & clock tolerance) owner receipts.
3. `GI-WO-070.02` (business audit fail-closed + trace continuity) and live Chromium Playwright UI E2E for Stage 10 stream UI (`Stage 10B/10C` tests TS via `node:test` + triple `tsc`).
4. Offline-skipped `TestP6*`, pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production acceptance.

---

## 7. Observable Verification Matrix (`OV10-01` .. `OV10-07`)

| ID | Case / Fixture | Required Proof |
|---|---|---|
| `OV10-01` | Migration, ORM Rollback & DB Terminal Uniqueness | `migrate_generations_and_streams.py` full cycle on SQLite (`create_all()`) & PG16; `run_migration_rollback_smoke.py` (`14/14`); PG `23514` & `23505` incl. `uq_docqa_stream_events_terminal` blocking a 2nd terminal event & blank `idempotency_key` normalized to `NULL`. |
| `OV10-02` | `GI-WO-060.01` `F-G04-01` Idempotent Ask & Regenerate | Same `(principal, kb, K, fingerprint)` -> same `generation_id`/`stream_id`; diff fingerprint -> `409`; `regenerate=true` rotates/links `parent_generation_id` + retries idempotently (`attempt+1`, no splicing); multi-KB `POST` -> `400 SCOPE_INVALID`; revoked user `K` -> `401`. |
| `OV10-03` | `GI-WO-060.02/.03` `F-G03` & `F-G05-01..04` Replay & Buffer | Persist-before-send DB error (`STREAM_PERSIST_FAILED`) emits `0` bytes; check order `401 -> 400 syntax -> 403/404 -> 410 STREAM_EXPIRED -> 400 bounds` prevents `high_water_seq` oracle; `?last_seq=2` catches up missed-notification `seq 6` cleanly without cross-principal `X_ONLY`; `STREAM_INTEGRITY_ERROR` if missing terminal event; bounded buffer `B` drops slow consumer without OOM and resumes gap-free. |
| `OV10-04` | `GI-WO-060.04` `F-G02-01..06` & `F-G05-05` Reaper & Cancel | Unlocked scan -> `admin_users -> docqa_generations` lock order prevents AB-BA deadlock; barrier `cancel` vs `append`/`complete` serializes (`max 1` terminal); `RenewGenerationLeaseFenced` heartbeat without progress triggers `NO_PROGRESS_TIMEOUT` while active progress stops at `DEADLINE_EXCEEDED`; expired lease triggers `GENERATION_LOST`; valid finish wins reaper `0` rows. |
| `OV10-05` | `GI-WO-060.05` `F-A02` & `ADV-9D-01` Cutoff & `SenderPermit` | Mid-stream `auth_version` bump & expired monotonic `SenderPermit` (`now >= deadline`) cut off outbound LLM / SSE frames (`0` post-cutoff content), set `state='failed', error_code='AUTHORIZATION_REVOKED'` + single `failed` event (no `"REVOKED"`), quarantine tail deltas, cannot be masked by `:cancel`; completed-before-revocation stays `completed` while replay returns `401`; Python `generation_service` binds real PG16 `ReadSnapshot` and aborts cleanly on expiry/tombstone. |
| `OV10-06` | `GI-WO-060.06` Frontend Epoch Isolation | `frontend/tests/generation-epoch-offline.test.cjs` + triple `tsc --noEmit --incremental false` pass (`verbatimModuleSyntax` / `erasableSyntaxOnly`): paused `A` -> switch `KB B` / logout -> delayed `A` drops with `0` bytes in `B`, `seq` dedup works, `identity-client-offline.test.cjs` (`11/11`) untouched. |
| `OV10-07` | Full Regression & Clean Hygiene | `go test -race -count=1 ./...` (`0` fail), ALL `9/9` Real-PG Go `-race` L2 suites (`SKIP=0 FAIL=0`), `run_unified_boundary_guards.py` `29/30` (ONLY pre-existing `main HEAD` `CASE migration_cleanup`), `check_python_internal_route_inventory_unit.py` (`7` routes OK), Stage 10 AST selfcheck (`0` findings), `9/9` frozen files unchanged, `0` containers/procs/`/tmp/gi060*`, `qa-go-gateway.stderr` `0` B. |
