# Stage 10 Independent Non-Author Post-Implementation Code, Test & Evidence Review — `GI-WO-060.01`..`GI-WO-060.06`

- **Verdict**: **`CHANGES_REQUIRED`**
- **Reviewer Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, strictly read-only on code, tests, worktrees, author/QA artifacts, and Docker/DB)
- **Review Date (UTC)**: `2026-11-22`
- **Target Isolated Worktree (`$WT10`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi060-generations-stream` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `142` `git status --porcelain=v1` entries)
- **Baseline Reference Worktree (`$WT9`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi055-read-gates` (`HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `130` `git status --porcelain=v1` entries)
- **Author Identity Recorded**: `gi_operator (antigravity:d87734f5-a228-4242-be8d-6939558b48fa)`
- **QA Identity Recorded**: `gi_independent_qa` (`PASS_BOUNDED_STAGE10_060_GENERATIONS_STREAM`)

---

## 1. Authoritative Bindings, Hash Parity & Worktree Isolation

All Stage 10 authoritative contracts, manifests, worktree diffs, frozen files, and cleanup proofs were independently re-verified via read-only inspection on `yuanhuan@10.200.37.122`:

| Artifact | Bytes | Lines | SHA-256 | Audit Result |
|---|---:|---:|---|---|
| `docs/system-redesign/AUTH_GENERATION_CONTRACT.md` | `10211` | `71` | `9fa26e8c8bcd2f9447f0ecd37089765ee1342d861154155a7573793277557d75` | VERIFIED |
| `docs/system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V3_20261122.md` | `27435` | `200` | `ae1b53b4be4d9c18b59513608cd5363b19cf0327983f7cd5180db70b1487a48a` | VERIFIED |
| `docs/system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_REVIEW_V3_20261122.md` | `4067` | `31` | `fbd32590950e24d1ef8121594784f1f1ac1e9e86c1ef77f1c43745e294352e40` | VERIFIED |
| `docs/system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_IMPLEMENTATION_DELIVERY.md` | `12032` | `93` | `1ab933b21e5545bbbde7ad4b3c29b10ec1e529e92aa8b9f855a0f5590e599eca` | VERIFIED |
| `docs/system-redesign/prep08/gi060-author-evidence-20261122/MANIFEST.json` | `12492` | `246` | `84da7a6cc37917bd05b2927dc402e9513fa01881a9802757403be8124b4c334e` | VERIFIED (`35/35`, `0` mismatches) |
| `docs/system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_INDEPENDENT_QA.md` | `11721` | `74` | `12c99bbdc6549d7caa1fded64becee200b03cd856cb6de2752e1666ac235ca28` | VERIFIED |
| `docs/system-redesign/prep08/gi060-qa-evidence-20261122/QA_MANIFEST.json` | `2600` | `82` | `76b098b11698d4ede88515f3a605bca23052097bb83c06c38bf4362ebba34a01` | VERIFIED (`15/15`, `0` mismatches) |
| `docs/system-redesign/prep08/gi060-qa-evidence-20261122/qa-cleanup-proof.json` | `395` | `14` | `334d119c5e645cde46bb8ee48e97920dd9c0e7d2f107bdb5dc029b6bac7ba48d` | VERIFIED (`ok: true`) |
| `docs/system-redesign/prep08/gi060-qa-evidence-20261122/qa-live-generations-probes.json` | `1864` | `73` | `613def61d3d17bf24d545e2a53cb8454e71c01d6240795450da9fd3b85ba5bed` | VERIFIED |

### `$WT10` vs `$WT9` Exact `16`-File Delta (`git status --porcelain=v1`)

| Kind | Path (`$WT10`) | Bytes | Lines | SHA-256 |
|---|---|---:|---:|---|
| `NEW` | `backend/admin/migrate_generations_and_streams.py` | `11732` | `311` | `90a77db5a2e19454270daddf48d0e527bab8814803d446dcba10a1ef3ddd76c2` |
| `MOD` | `backend/admin/models.py` | `28226` | `566` | `c48c022409a3666fdf3e4aaa82e12d10ad72310f1a85059005e94c98382d481d` |
| `NEW` | `backend/services/generation_service.py` | `38895` | `1015` | `6926c33bc2a31bfb251ec5d771544323a373fc32e6bc663628366a6c1ad7c657` |
| `NEW` | `backend/tests/check_generation_lifecycle_unit.py` | `19706` | `318` | `11759c1cfd66c2c46dcb4c3c8e962d16d57cca9edcea345b7e4d6d2e60643209` |
| `NEW` | `backend/tests/check_migrate_generations_and_streams_rollback_unit.py` | `10653` | `242` | `80dc5313360daa56bb2986aef8c37c58818dbfca8a9fc891f496788803e95f36` |
| `MOD` | `backend/tests/run_migration_rollback_smoke.py` | `3146` | `82` | `0c1a16c42d898c6c7f2c8b13c3f4eb188d9e5b0af49b6ec7d3a8ed174993f93b` |
| `MOD` | `frontend/src/services/docQa.ts` | `10528` | `357` | `8eeed51db41c14a631859d7b9939ed8ba369995ebe61c8ab88a1b6b2800c1209` |
| `NEW` | `frontend/src/services/generationSession.ts` | `12999` | `452` | `ecc5685ef150340a8138f17bd872285667aad56a39ee1b32c087f7c74a2710c9` |
| `NEW` | `frontend/tests/generation-epoch-offline.test.cjs` | `12353` | `346` | `af73a35e3b48426b5999fb6cbe8d8aba6b0b929b8557aa026bfe4a0bb915252e` |
| `NEW` | `go-backend/internal/adminstore/generations.go` | `41846` | `1275` | `c05419e879bdb2d79dde071eafb0b47584a5b8b8bffa2e215e485c9531ee4298` |
| `NEW` | `go-backend/internal/adminstore/generations_test.go` | `1286` | `35` | `986d7693388866901fa74d95cd42eec953775db64908b4e77ff1b807ac755f2d` |
| `NEW` | `go-backend/internal/httpserver/generations_l2_realpg_test.go` | `18819` | `405` | `1928df8d109df10dbd56cab4f6db86755440c175b55a9b08adb52f6f7e1f89cf` |
| `NEW` | `go-backend/internal/httpserver/generations_native.go` | `21129` | `657` | `777b3b4361d94d23b29b8f6e5f0e4796d6653ead642772a5ad398f99255bf8ab` |
| `NEW` | `go-backend/internal/httpserver/generations_native_test.go` | `25078` | `620` | `0c6f553397cdaa64b2ded747dc651fc9d30b3a866d005b272d8d725b889d6c70` |
| `MOD` | `go-backend/internal/httpserver/handlers.go` | `84069` | `2160` | `bd25ce291e8817a4aa2f6bc067fba5dcebf1ae85133ecba0f6d1553c3ceb7b8a` |
| `MOD` | `go-backend/internal/httpserver/middleware.go` | `3243` | `114` | `cff51bafa2f54175c82fec7f0b0dfa3683c0a1ded5ca7d397c6ca8ad4a34e86c` |

- **Worktree Isolation & Parity**:
  - `git status --porcelain=v1` counts verified cleanly: `antigravity-gi070-l2-l3=38`, `antigravity-gi040-02-auth-version=52`, `antigravity-gi040-03-delegation=88`, `antigravity-gi045-doc-lifecycle=98`, `antigravity-gi050-job-fencing=107`, `antigravity-gi050-publication-gc=117`, `antigravity-gi055-read-gates=130`, `antigravity-gi060-generations-stream=142`, all anchored on `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`; main repo `go-backend`/`backend`/`frontend` dirty entries = `0`.
  - `9/9` Stage 2–4 frozen files (including `frontend/tests/identity-client-offline.test.cjs`) match byte-for-byte (`FROZEN_MISMATCH=[]`).
  - Python `7`-route internal inventory files (`backend/api/routes/doc_qa_internal.py`, `backend/tests/check_python_internal_route_inventory_unit.py`, `backend/api/route_registry.py`) match byte-for-byte between `$WT9` and `$WT10` (`INV_MISMATCH=[]`).
  - Role/Identity separation check: `0` `/root`, `root@`, or `antigravity-root` hits across Stage 10 reports, manifests, and all `16` `$WT10` delta files (`ROOT_IDENTITY_HITS=[]`).

---

## 2. Blocking Findings Requiring Code & QA Fixes (`CHANGES_REQUIRED`)

### `BLOCKER-10D-01` (Critical — Mid-Stream Revocation SSE Frame Emits Synthetic `event: error` Without `seq` Instead of Persisted `event: failed`, Plus Unchecked DB Error & Writer-Cutoff Gap)
- **Contract Basis**:
  - `AUTH_GENERATION_CONTRACT.md` §G1 (`line 33`): *"事件 kind 为 started/text_delta/citation/completed/failed/cancelled ... 终结状态与终结事件同事务。撤权唯一合法结果为 state=failed、event.kind=failed、error_code=AUTHORIZATION_REVOKED（记录与事件 payload 一致）；不新增 REVOKED/revoked 状态或事件。"*
  - `Contract V3` §3.4 (`lines 137–138`): Live SSE tailing *"terminates the SSE stream cleanly ONLY after reading a persisted terminal event (`completed|failed|cancelled`)"* and must *"never synthesize a fake terminal event"* (`STREAM_INTEGRITY_ERROR` is the sole synthesized non-terminal integrity failure when DB state is terminal without a terminal event row).
  - `Contract V3` §3.5 (`line 151`) & `OV10-05` (`line 198`): `TerminateRevokedGeneration` persists `state='failed'`, `error_code='AUTHORIZATION_REVOKED'`, and a single `kind='failed'` event row (`error_code='AUTHORIZATION_REVOKED'`).
- **Observed Code & Live QA Mismatch**:
  - `$WT10/go-backend/internal/adminstore/generations.go:409-423, 1031-1044` (`TerminateRevokedGeneration` -> `terminateLockedGenWithFailureTx`) correctly inserts a persisted `kind='failed'` row into `docqa_stream_events` with monotonic `seq` and `payload_json = {"error_code":"AUTHORIZATION_REVOKED","message":"authorization revoked mid-generation"}`.
  - However, in `$WT10/go-backend/internal/httpserver/generations_native.go:564-574`:
    1. Line `566` executes `_, _ = genStore.TerminateRevokedGeneration(context.Background(), callerID, gen.GenerationID, &cursor)`, discarding both the return slice and any DB error.
    2. Lines `567-571` completely ignore the persisted `kind='failed'` row and instead synthesize an unpersisted `sseOutboundFrame{event: "error", dataJSON: "{\"error_code\":\"AUTHORIZATION_REVOKED\",\"message\":\"authorization revoked\"}", isError: true}` with `seq = 0` (omitting `id: <seq>` and diverging from the persisted `message`).
    3. Even when a worker, reaper, or prior `TerminateRevokedGeneration` call has ALREADY committed `state='failed'` and a persisted `kind='failed'` row to `docqa_stream_events`, `rescan()` checks `VerifyPrincipalLiveAuth` at line `564` before `FetchGenerationStreamSlice` at line `575`, causing SSE to suppress the persisted `id: <seq>\nevent: failed` event and emit synthetic `event: error`.
    4. Because line `566` ignores the DB error (`_`), a transient DB write failure in `TerminateRevokedGeneration` still causes line `567` to emit `"AUTHORIZATION_REVOKED"` confirmation to the client despite zero persisted DB termination (contrary to `AUTH_GENERATION_CONTRACT.md` §G1 *"终结状态与终结事件同事务"* / *"不虚构已确认撤权"*).
    5. On the writer goroutine (`generations_native.go:644-649`), if `VerifyPrincipalLiveAuth` detects revocation right before `w.Write(frame)` for an already-queued `started`/`text_delta`/`citation` frame, `cancelStream(); break` cuts off output cleanly (`0` post-revocation bytes), yet exits without calling `TerminateRevokedGeneration` or emitting the persisted `failed` event (leaving `docqa_generations` in `'running'` until a worker/reaper runs). Furthermore, `cursor` in `rescan()` (`line 584`) advances when enqueueing into `frameCh` rather than when frames pass the writer's final `permit.Check` + `VerifyPrincipalLiveAuth` gate (`lines 640-650`).
  - Live QA evidence directly confirms the wire mismatch: `$QA10/qa-live-generations-probes.json` (`G4`) and `GI060_GENERATIONS_AND_STREAM_INDEPENDENT_QA.md:56` record `"sse_cutoff_event": ["started", "text_delta", "error"]` (explicitly asserted in `$QA10/run_qa10_live_probes.py:613`), whereas `frontend/tests/generation-epoch-offline.test.cjs:316` tested `id: 1\nevent: failed\ndata: {"error_code":"AUTHORIZATION_REVOKED"...}` (while `docQa.ts:291` / `generationSession.ts:376` added `|| ev.kind === 'error'` workarounds).
- **Required Fix**:
  - Persist `TerminateRevokedGeneration` checking the returned error explicitly (do NOT fabricate `"AUTHORIZATION_REVOKED"` if persistence fails — fail closed), track delivered `seq` cleanly, then read from `FetchGenerationStreamSlice` and emit the persisted `id: <seq>\nevent: failed` terminal frame (`{"error_code":"AUTHORIZATION_REVOKED",...}`) before closing SSE cleanly (both in `rescan()` and when writer-loop `VerifyPrincipalLiveAuth` trips at `lines 644-649`).
  - Update `generations_native_test.go` (`fakeGenHTTPStore.TerminateRevokedGeneration` inserting the `kind='failed'` row), `generations_l2_realpg_test.go` (asserting `event: failed` + `id:` + `AUTHORIZATION_REVOKED`), and QA probe `G4` (`run_qa10_live_probes.py:613` asserting `["started", "text_delta", "failed"]` with monotonic `id:` matching DB `docqa_stream_events`).

### `BLOCKER-10D-02` (High — `CancelGeneration` / `cancel_generation` Returns `401` Before Invoking Non-Terminal Revocation Termination When Called With Revoked `ExpectedAuthVer` or Inactive Principal)
- **Contract Basis**:
  - `Contract V3` §3.5 (`line 150`) & `AUTH_GENERATION_CONTRACT.md` §G1 (`line 35`): *"`CancelGeneration`: if `admin_users` revoked -> invoke revocation termination ONLY when `gen.state IN ('accepted', 'running')` (so cancel NEVER masks revocation, and already-terminal states never trigger `23505`!), and return `401 TOKEN_REVOKED`"*
- **Observed Code & QA Coverage Gap**:
  - In Go (`$WT10/go-backend/internal/adminstore/generations.go:923-958`), lines `927-929` return `ErrAuthVersionRevoked` when `!callerActive || (req.ExpectedAuthVer != nil && callerAV != *req.ExpectedAuthVer)` **before** locking `docqa_generations` at line `931`. Consequently, lines `947-952` (`terminateLockedGenWithFailureTx(..., "AUTHORIZATION_REVOKED", ...)`) are unreachable whenever a caller presents a revoked `ExpectedAuthVer` (e.g., `1` when DB is `2`) or is deactivated (`is_active = false`).
  - Identically in Python (`$WT10/backend/services/generation_service.py:723-747`), `_assert_user_active_auth(caller, expected_auth_version)` at line `724` raises `AuthorizationRevokedError` **before** `_lock_generation` at line `726`, making lines `739-747` unreachable for a revoked `expected_auth_version` or inactive user.
  - At the HTTP edge (`generations_native.go:356` & `authz_middleware.go:74`), `guard.wrap("qa:ask", ...)` and `resolveLiveCaller` also return `401 TOKEN_REVOKED` before calling `CancelGeneration`, so a direct `POST /api/v1/docqa/generations/{id}:cancel` using a revoked JWT while `gen` is still `'accepted'` or `'running'` leaves the DB row non-terminal instead of terminating it `'failed' / 'AUTHORIZATION_REVOKED'`. (QA probe `G4` in `run_qa10_live_probes.py:636` tested `:cancel` only on `gen_r_id` after the SSE stream had already terminated it at line `611`, leaving this branch untested.)
- **Required Fix**:
  - In both `adminstore.Client.CancelGeneration` (`generations.go:923-958`) and `generation_service.cancel_generation` (`generation_service.py:723-747`), lock `admin_users` FIRST -> lock `docqa_generations` -> check `NOT_FOUND` / `FORBIDDEN` (`gen.PrincipalID != callerID`) / `KB_CROSS_SCOPE`; then if `!callerActive || callerAV != gen.AuthVersion || (ExpectedAuthVer mismatched)`, invoke `terminateLockedGenWithFailureTx` / `_terminate_locked_gen_with_failure` ONLY when `gen.State IN ('accepted', 'running')`, commit, and return `ErrAuthVersionRevoked` (`401 TOKEN_REVOKED`) (preserving already-terminal rows with `0` `23505` errors). Also verify/test a revoked-token `CancelGeneration` / `cancel_generation` call against an untouched `'running'` generation (plus HTTP `:cancel` behavior if `guard` / handler triggers revocation cleanup).

---

## 3. Non-Blocking Advisories

1. **`ADV-10D-01` (`generations_l2_realpg_test.go:94-95` Test DDL Index Column Drift)**: `generationsL2PGDDL` creates `ix_docqa_stream_events_gen_seq` on `(generation_id, seq)` rather than `(generation_id, quarantined, seq)` as specified in `Contract V3` §2.2 (`line 95`), `models.py:565`, and `migrate_generations_and_streams.py:251`. (Does not invalidate `OV10-01` because `qa-pg16-migrations-and-constraints.log` executed `migrate_generations_and_streams.py` directly on PG16; align test DDL in `$WT10`.)
2. **`ADV-10D-02` (Cross-Language Request Fingerprint Escaping for `<`, `>`, `&`)**: Go `ComputeGenerationRequestFingerprint` (`adminstore/generations.go:223`) uses `encoding/json.Marshal` (which escapes `<`, `>`, `&` as `\u003c`, `\u003e`, `\u0026`), whereas Python `compute_request_fingerprint` (`generation_service.py:178`) uses `json.dumps(..., ensure_ascii=False)` (literal `<`, `>`, `&`). Safe today when Python only consumes Go-created rows, but `json.Encoder` with `SetEscapeHTML(false)` in Go would guarantee exact cross-language SHA-256 parity on HTML characters.
3. **`ADV-10D-03` (`run_generation_with_read_snapshot` Post-Snapshot Metadata Commit)**: `generation_service.py:948-953` writes `evidence_manifest_json` without re-checking `user.is_active`/`auth_version` inside that short TX; mitigated immediately by `permit.check(db)` at line `967` prior to `produce_fn`, and `publication_reader_pins` are reliably released in `finally:` (`lines 1009-1015`).

---

## 4. Verified Passing Components & Evidence Summary (Subject to §2 Remediation)

Aside from `BLOCKER-10D-01` and `BLOCKER-10D-02`, the remainder of `$WT10` and `$QA10` verification is thorough and authentic:
- **Schema & Dual-Dialect Reversible Migration (`OV10-01`)**: `backend/admin/models.py` adds `DocQAGeneration` and `DocQAStreamEvent` cleanly with `0` ORM `CheckConstraint`s, `server_default=func.now()`, and dual `postgresql_where`/`sqlite_where` partial indexes (`uq_docqa_gen_scope_idem`, `uq_docqa_stream_events_terminal`). `migrate_generations_and_streams.py` enforces PG/SQLite `CHECK` constraints, drops `docqa_stream_events` before `docqa_generations` on rollback, passed `run_migration_rollback_smoke.py` (`14/14` cases), and verified PG16 `23514` / `23505` + `NULL` `idempotency_key` (`qa-pg16-migrations-and-constraints.log`).
- **Idempotency, Regenerate Lineage & Check Ordering (`OV10-02`, `OV10-03`)**: `CreateOrGetGeneration` (`G1`) properly handles `201`/`200 replayed=true`/`409 IDEMPOTENCY_CONFLICT`/`400 SCOPE_INVALID`/blank->`NULL`/`regenerate=true` rotation + retry; `GET /events` enforces `401 -> 400 syntax -> 403/404 -> 400 KB_CROSS_SCOPE -> 410 STREAM_EXPIRED -> 400 last_seq > high_water_seq` (`G2`), missed-notification immediate `rescan()` + `50ms` fallback ticker, bounded slow-client `frameCh` disconnect, `STREAM_PERSIST_FAILED` (`0` bytes), and `STREAM_INTEGRITY_ERROR` (`500`).
- **AB-BA Lock Order, Reaper, `SenderPermit` & `ADV-9D-01` (`OV10-04`, `OV10-05`)**: Unlocked scan -> `admin_users -> docqa_generations` lock order prevents AB-BA deadlocks; `RenewGenerationLeaseFenced` preserves `no_progress_deadline` (`NO_PROGRESS_TIMEOUT` vs `DEADLINE_EXCEEDED` vs `GENERATION_LOST`); monotonic `SenderPermit` (`now >= deadline`) and `run_generation_with_read_snapshot` (`G5`, `0` leaked pins in `finally`, `SNAPSHOT_EXPIRED`, `DOCUMENT_TOMBSTONED`) are solid.
- **Frontend Epoch Isolation (`OV10-06`)**: `generationSession.ts` + `docQa.ts` + `generation-epoch-offline.test.cjs` (`4/4` pass; `identity-client-offline.test.cjs` `11/11` untouched; `retrieval-mode-cas-offline.test.cjs` `5/5`; triple `tsc --noEmit --incremental false` exit `0`) verify `(principalEpoch, principalId, kbId, requestEpoch)` isolation cleanly.
- **Regression Suites & Clean Cleanup (`OV10-07`)**: Go `-race -count=1 ./...` (`0` fail, `0` data race), all `9/9` Real-PG Go `-race` L2 suites (`PASS=9 SKIP=0 FAIL=0`), Python Stage 10 AST selfcheck (`db_findings=0 real_findings=0 port_findings=0`), unified boundary guards (`29/30`, reproducing only pre-existing `main HEAD` `CASE migration_cleanup` on `check_test_stack_reindex.py`/`check_test_stack_services.py`), `qa-go-gateway.stderr` (`0` bytes), and `qa-cleanup-proof.json` (`ok: true`, `0` residual containers/procs/tmp files).

---

## 5. Explicit `NOT_PROVED` Perimeter (§6)

1. Live external LLM vendor streaming API calls and un-deliverable OS TCP kernel socket bytes flushed prior to `SenderPermit` / `Write()` cutoff (`§A4`).
2. Formally signed `C-CAP` (`N-030.02`: frozen `T_auth`, slow-client buffer limit `B`, `no_progress` / `absolute_deadline` / retention windows & clock tolerance) owner receipts.
3. `GI-WO-070.02` (business audit fail-closed + trace continuity) and live Chromium Playwright UI E2E for Stage 10 stream UI (`Stage 10B/10C` verified TS via `node:test` + triple `tsc`).
4. Offline-skipped `TestP6*` (`GI_P6_PG_DSN` unset), pre-existing `main HEAD` `CASE migration_cleanup`, and §7.3 production acceptance.
