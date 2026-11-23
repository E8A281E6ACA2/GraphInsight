# Stage 10 Step 10A V2 Pre-Code Contract Review (`GI-WO-060.01`..`GI-WO-060.06`)

- **Review ID**: `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_REVIEW_V2_20261122`
- **Reviewed Contract (V2)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V2_20261122.md` (`25892` bytes, `196` lines, SHA-256 `c771c735b32a1119874d8f584fbc794637a561bee9958bbbeb048054235eebf4`)
- **Prior Baseline (Untouched)**:
  - V1 Contract: `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_20261122.md` (`23135` bytes, SHA-256 `f1ac39d0454b57aae5931db26e8cefdf01a8ea88fa9eb6a6af5c474e7ca97c03`)
  - V1 Review: `GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_REVIEW_20261122.md` (`12964` bytes, SHA-256 `2e5dd5b50f8f7f619d3c58a97941f9743bce810d317fe9c56aeeb2107e292658`)
- **Reviewer Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`)
- **Review Date (UTC)**: `2026-11-22`
- **Verdict**: **`CHANGES_REQUIRED`**

---

## 1. V1 Blocker Resolution Verification (`BLOCKER-10A-01`..`04` & `ADV-10A-01`..`02`)

1. **`BLOCKER-10A-01` (Resolved)**: `§3.4` now splits syntactic `last_seq >= 0` validation from DB `high_water_seq` bounds and mandates strict order `401 live auth -> 400 syntactic last_seq -> 404/403 ownership + optional conflicting X-KB-ID (400 KB_CROSS_SCOPE matching scope.go) + KB qa:ask -> 410 retention/truncation -> 400 last_seq > high_water_seq`.
2. **`BLOCKER-10A-02` (Mostly Resolved — see `BLOCKER-10A-V2-02` below)**: `ReapExpiredGenerationsOnce` (`§3.5`) now uses an unlocked expired-candidate scan followed by per-candidate `admin_users -> docqa_generations` (`ORDER BY generation_id ASC FOR UPDATE`) locking, eliminating the AB-BA deadlock; `ClaimGeneration`, `AppendStreamEventFenced`, and `TerminateRevokedGeneration` enforce non-terminal `IF gen.state IN ('accepted','running')` guards and `admin_users -> docqa_generations` lock order.
3. **`BLOCKER-10A-03` (Resolved)**: `§2.1`, `§3.2`, and `§4` add `parent_generation_id`, `is_regenerate`, blank `idempotency_key` -> SQL `NULL` normalization, idempotent replay for `is_regenerate == true` vs atomic rotation of prior non-regenerate key, `len(effectiveKBIDs) == 1` (`400 SCOPE_INVALID` on multi-KB), and KB `qa:ask` + `X-KB-ID` consistency on `{id}`, `:cancel`, and `/events`.
4. **`BLOCKER-10A-04` (Resolved)**: `§2.1`, `§3.3`–`§3.6` add `RenewGenerationLeaseFenced` + `no_progress_deadline` -> `NO_PROGRESS_TIMEOUT` vs `DEADLINE_EXCEEDED` vs `GENERATION_LOST`; immediate post-subscribe DB rescan + bounded DB polling fallback + persisted-terminal EOF (`STREAM_INTEGRITY_ERROR`, `STREAM_PERSIST_FAILED`); and explicit monotonic `SenderPermit` (`now >= permit.Deadline`).
5. **`ADV-10A-01` & `ADV-10A-02` (Resolved)**: `§4` specifies `t.Cleanup` row cleanup in `TestGenerationsAndStreamL2RealPG`; `§5` adheres to `tsconfig.app.json` (`verbatimModuleSyntax`, `erasableSyntaxOnly`, `strict`) and coordinates with `api.ts` + `useGraphStore`.

---

## 2. V2 Audit Findings Requiring Revision (`BLOCKER-10A-V2-01`..`02`)

### `BLOCKER-10A-V2-01` — Section 1 Pinned SHA-256 Truncation (`$WT9/frontend/tsconfig.app.json`)
- **Finding**: Section 1 (`line 32`) pins `$WT9/frontend/tsconfig.app.json` (`732` bytes) with a **63-character** truncated hash:
  - Contract V2 (`line 32`): `922bc5bfb41bdc0768023b2487d54b3ae23c587d999024d4f32cde879ae6f4d` (`63` chars — missing trailing `8`)
  - Actual Disk (`$WT9/frontend/tsconfig.app.json`): `922bc5bfb41bdc0768023b2487d54b3ae23c587d999024d4f32cde879ae6f4d8` (`64` chars)
  All other `17/18` Section 1 hashes match disk byte-for-byte.
- **Required Fix**: Correct line 32 to the exact 64-hex-character SHA-256 `922bc5bfb41bdc0768023b2487d54b3ae23c587d999024d4f32cde879ae6f4d8`.

### `BLOCKER-10A-V2-02` — `CompleteGenerationFenced` Normative Specification Omitted in V2 (`§3.3`–`§3.5`) & `CancelGeneration` `'failed'` Preservation
- **Finding**: While `CompleteGenerationFenced` is referenced in `§3.1` (`line 108`) and `§3.6` (`line 153`), V1's normative `CompleteGenerationFenced` specification was accidentally dropped during the V2 rewrite of `§3.3`–`§3.5`. Stage 10B lacks an explicit V2 specification of `CompleteGenerationFenced`'s lock order, non-terminal revocation guard, deadline checks (`lease_expires_at`, `no_progress_deadline`, `absolute_deadline`), terminal column updates (`final_answer`, `final_citations_json`, `finished_at`, `generation_epoch += 1`), and single `kind='completed'` event insertion.
- Additionally, `§3.5` (`CancelGeneration`, `line 146`) handles `completed` and `cancelled` idempotently but should explicitly specify `if gen.state == 'failed' -> preserve/return 'failed' idempotently` as well.
- **Required Fix**: Restore the complete normative `CompleteGenerationFenced` section in `§3.3` (or `§3.5`) with:
  1. Lock order `admin_users -> docqa_generations -> docqa_stream_events`.
  2. Revocation guard: if `!is_active || auth_version != gen.auth_version`, ONLY if `gen.state IN ('accepted', 'running')` transition to `state='failed', error_code='AUTHORIZATION_REVOKED'`, `generation_epoch += 1`, insert single `kind='failed'` event, and return `ErrAuthRevoked`; if already terminal (`completed`/`failed`/`cancelled`), preserve existing terminal state (`0` mutations, `0` new events) and reject cleanly.
  3. Fencing & deadline guard: require `gen.state == 'running'`, matching `(generation_epoch, claimed_by)`, `db_now < lease_expires_at AND db_now < no_progress_deadline AND db_now < absolute_deadline` (otherwise `ErrGenerationLost`, `0` mutations).
  4. Commit `state='completed'`, `final_answer`, `final_citations_json`, `finished_at=db_now`, `last_progress_at=db_now`, `updated_at=db_now`, `generation_epoch += 1`, and single `kind='completed'` `docqa_stream_events` row in the same transaction.
  5. In `CancelGeneration`, explicitly include `failed` alongside `completed`/`cancelled` as preserved idempotent terminal states.

---

## 3. Next Action

Publish **Contract V3** (`GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V3_20261122.md`) fixing `BLOCKER-10A-V2-01` (exact 64-char SHA-256 on `tsconfig.app.json`) and `BLOCKER-10A-V2-02` (normative `CompleteGenerationFenced` spec + `CancelGeneration` `'failed'` preservation), keeping V1, Review V1, V2, and this V2 Review unmodified on disk.
