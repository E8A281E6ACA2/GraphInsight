# GI-WO-040.02 Stage 4 Step 4C Independent QA Report (`auth_version` Vertical Slice)

- **Date (UTC)**: `2026-11-22`
- **QA Role**: `gi_independent_qa` (`antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Verdict**: **`PASS_BOUNDED_STAGE4_040_02_AUTH_VERSION`**
- **Target Worktree (`$WT4`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-02-auth-version` (detached `HEAD` at `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `52` changed/untracked entries including Stage 2/3 `38`-file overlay + Stage 4B changes)
- **Contract Audited**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md` (`40314` bytes, SHA-256 `96c0b02cf13c1a8f8a7da39e3c2568d7e79e324406073dc3f692667790ba5006`)
- **Contract Review Audited**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_CONTRACT_REVIEW_20261122.md` (`20227` bytes, SHA-256 `5d81b136337c9ffa7660fd3670e0d3e45ba1bc683b6e1efea920eb01ed6b7b0f`, `ACCEPT_GI_WO_040_02_CONTRACT_FOR_STAGE4B_IMPLEMENTATION`)
- **Author Delivery Audited**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI040_02_AUTH_VERSION_IMPLEMENTATION_DELIVERY.md` (`14426` bytes, SHA-256 `960e1280524b4bc40a3f0f884b55b5642977258c6b0e84d6a1acc3f13adeea8e`)
- **Author Manifest Audited**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi040-02-author-evidence-20261122/MANIFEST.json` (`11188` bytes, SHA-256 `96c11ef49887045001a6c6fc2b8a43c12d0398fa3902c2006524d42a3756b3bc`)
- **QA Evidence Directory (`$QA4`)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi040-02-qa-evidence-20261122` (`QA_MANIFEST.json`: `15` entries, `2306` bytes, SHA-256 `dd308ba5751ad4f639519d12fc78c85d6323e8d7466956c9c6f4e65c498344ad`)

---

## 1. Isolation, Hash & Immutability Verification

1. **Worktree & Main Repo Isolation (`integrity-verification.json`, `qa-cleanup-proof.json`)**:
   - `$WT4` confirmed detached at `5291ecd81c22c1c639e126c4aee85dd0a83551aa` (`52` status lines).
   - Stage 2/3 worktree `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (`$WT3`) confirmed untouched (`38` overlay files; `49/49` entries in `gi070-l2-l3-author-evidence-20261122/MANIFEST.json` SHA-256 `59afc48d5cbf714657484fd20737c8cbe04c6b94eaf3c8b3331e82d6e793c359` verified `36/36` product files + `13/13` author logs).
   - Prior QA manifests (`gi070-l2-l3-independent-qa/QA_MANIFEST.json` `0fdf803fa493...` and `gi070-l3-e2e-independent-qa/QA_MANIFEST.json` `f2ea8ac8e137...`) verified unmodified.
   - Main repository `go-backend/`, `backend/`, `frontend/` (`HEAD = 5291ecd81c22c1c639e126c4aee85dd0a83551aa`) confirmed clean (`git status --short` empty); `.claude/worktrees/agent-*` confirmed free of Stage 4 modifications.
2. **Stage 4B Manifest Re-Verification (Pre-QA & Post-QA)**:
   - `stage4b_changed_and_added_files`: **`21/21`** bytes and SHA-256 matched before and after all QA executions.
   - `evidence_logs`: **`7/7`** author logs matched.
   - `preserved_frozen_files` (`6/6` exact match) & `preserved_compat_anchors` (`2/2` exact match):

| File (relative to `$WT4`) | Role | Bytes | Verified SHA-256 |
|---|---|---:|---|
| `go-backend/internal/adminstore/config_offline_reader.go` | Frozen | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` |
| `go-backend/internal/adminstore/config_authz_facts.go` | Frozen | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` |
| `go-backend/internal/adminstore/retrieval_mode_cas.go` | Frozen | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` |
| `go-backend/internal/httpserver/retrieval_mode_input.go` | Frozen | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` |
| `go-backend/internal/adminstore/client_test.go` | Frozen | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` |
| `frontend/tests/identity-client-offline.test.cjs` | Frozen | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` |
| `go-backend/internal/httpserver/admin_identity_contract_test.go` | Compat Anchor | `14470` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` |
| `go-backend/internal/adminstore/configs.go` | Compat Anchor | `18326` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` |

---

## 2. Independent Verification Runs (`$WT4` Offline, Disposable PG16 & Live Go Gateway)

| Suite / Check | Exact Command / Setup | Exit | Observed Result Summary | QA Evidence File |
|---|---|---:|---|---|
| Go offline + `-race` suite | `(cd "$WT4/go-backend" && /home/yuanhuan/.local/bin/go test -v -race -count=1 ./...)` | `0` | `8/8` packages `ok`; `327` top-level `PASS` + `754` subtest `PASS` = `1081` passed; `14` `SKIP` (`12` `TestP6*` + `TestAuthVersionL2RealPG` + `TestRetrievalModeL2RealPG` without DSN); `0` fail | `qa-go-test-race-offline.log` (`187520` B) |
| Python migration rollback smoke (`SQLite`) | `(cd "$WT4/backend" && PYTHONUTF8=1 .../backend/.venv/bin/python tests/run_migration_rollback_smoke.py)` | `0` | `9/9` cases passed (`migrate_add_auth_version` printed `MIGRATE_ADD_AUTH_VERSION_ROLLBACK_UNIT_OK`); `0` fail | `qa-python-rollback-smoke.log` (`1793` B) |
| Python unified boundary guards (`$WT4`) | `(cd "$WT4/backend" && PYTHONUTF8=1 GUARD_PYTHON=.../backend/.venv/bin/python .../python tests/run_unified_boundary_guards.py)` | `1` | `29/30` passed; `1` failed (`CASE migration_cleanup`) | `qa-python-unified-boundary-guards.log` (`75365` B) |
| Main `HEAD` `migration_cleanup` baseline parity | `(cd .../GraphInsight/backend && PYTHONUTF8=1 .../backend/.venv/bin/python tests/check_migration_cleanup_guards.py)` | `1` | Reproduced identical `AssertionError` on pre-existing `check_test_stack_reindex.py` & `check_test_stack_services.py` (`git status` on those files + `check_migration_cleanup_guards.py` in `$WT4` is clean) | `qa-main-head-migration-cleanup-guard.log` (`1506` B) |
| Stage 4B Python guard & AST isolation self-check | `check_migration_cleanup_guards.{_db_isolation_findings,_real_disposable_findings}` + 7 non-engine cleanup tests on `$WT4` (`migrate_add_auth_version.py`, `check_migrate_add_auth_version_rollback_unit.py`, `models.py`) | `0` | `files=3 db_findings=0 real_findings=0 other_cleanup_guards=7/7` | `qa-python-auth-version-guard-selfcheck.log` (`102` B) |
| Frontend offline tests & strict TypeScript | Node `v22.22.2` `tests/identity-client-offline.test.cjs` + `tests/retrieval-mode-cas-offline.test.cjs`; `tsc -p tsconfig.app.json --noEmit --incremental false` & `tsc -p tsconfig.node.json --noEmit --incremental false` | `0` | `identity-client`: `11/11` pass; `retrieval-mode-cas`: `5/5` pass; `tsc` app & node exit `0`; `node_modules/.tmp/*.tsbuildinfo` mtimes untouched (`Nov 22 16:35`) | `qa-frontend-offline-and-tsc.log` (`4800` B) |
| Disposable PG16 migration & constraint cycle (`OV-02`) | Fresh `postgres:16-alpine@sha256:81e77a...` (`gi040-02-qa-pg-afe4a254`, `127.0.0.1:39201`), `GRAPHINSIGHT_BACKEND_ENV_FILE=<empty.env>`, `migrate_add_auth_version.py` | `0` | `--dry-run` no-op (`col=False con=False`); `migrate` added `auth_version` + `chk_admin_users_auth_version_positive` + backfilled `premig=1`; `INSERT`/`UPDATE ... auth_version=0` rejected (`23514`); idempotent `migrate`; `rollback --dry-run` no-op; `rollback` dropped constraint + column; idempotent `rollback`; re-`migrate` restored cleanly | `qa-pg16-migration-cycle.log` (`5211` B) |
| Go Real-PG L2 `TestAuthVersionL2RealPG` | `GI_AUTH_VERSION_PG_DSN=<masked> go test -v -race -count=1 -run '^TestAuthVersionL2RealPG$' ./internal/httpserver` | `0` | `7/7` subtests passed (`L2_01_OV05`..`L2_07_OV11_and_L2_08_OV12`, `23.87s`, pkg `24.909s`, `0` fail, `0` skip) | `qa-auth-version-l2-pg.log` (`1409` B) |
| Go Real-PG L2 `TestRetrievalModeL2RealPG` | `GI070_L2_PG_DSN=<masked> go test -v -race -count=1 -run '^TestRetrievalModeL2RealPG$' ./internal/httpserver` | `0` | `2/2` subtests passed (`0.32s`, pkg `1.342s`, `0` fail, `0` skip) | `qa-retrieval-mode-l2-pg.log` (`559` B) |

---

## 3. Live Compiled Go Gateway (`-race`) & Adversarial Probes Against Disposable PG16

Executed against a fresh compiled binary (`/tmp/gi040-qa-.../graphinsight-gateway`, built with `go build -race ./cmd/api` from `$WT4/go-backend`), launched from an empty working directory with scrubbed `env -i` (explicit `NEO4J_URI=bolt://127.0.0.1:1`, `NEO4J_CONFIG_SOURCE=env`, `PYTHON_BACKEND_BASE_URL=http://127.0.0.1:1`, `AUTH_VERSION_ENFORCE=true`, `RBAC_AUTHZ_MODE=go_db`, `RBAC_ENFORCE_BUSINESS_API=true`, `RETRIEVAL_MODE_READ_GATE_OPEN=true`, `RETRIEVAL_MODE_WRITE_GATE_OPEN=true`) connected to disposable PG16 container `gi040-02-qa-pg-3b661c61` (`127.0.0.1:32965`):

1. **`P1_register_and_login_zero_leak`**: `POST /api/v1/admin/auth/register` (`200`) and `POST /api/v1/admin/auth/login` (`200`) issued HS256 JWT with exact claims `["av", "exp", "sub", "uid"]` (`av=1`); `data.user` in register, login, and `POST /api/v1/admin/users` responses did NOT contain `auth_version` or `authVersion`.
2. **`P2_pre_revocation_access`**: Valid versioned JWT returned `200` on `/api/v1/admin/auth/me`, `/api/v1/admin/users`, `/api/knowledge-bases`, and `GET /api/v1/admin/config/retrieval/mode`.
3. **`P3_cross_user_uid_spoofing`**: Validly signed JWT carrying Bob's `sub` (`bob@example.invalid`) and Bob's live `av=2` paired with Alice's `uid=1` rejected `401 TOKEN_REVOKED` on `/api/v1/admin/auth/me`, `/api/v1/admin/users`, `/api/knowledge-bases`, and `POST /api/v1/admin/auth/logout`, and `401 INVALID_TOKEN` on `GET /api/v1/admin/config/retrieval/mode`.
4. **`P4_jwt_av_claim_tampering`**: All 9 malformed/tampered `"av"` vectors (`1.5`, `1.0`, `1e2`, `"1"`, `true`, `null`, `0`, `-1`, `9223372036854775808`) on validly signed JWTs rejected `401 INVALID_TOKEN` across all 4 endpoints (`36/36` HTTP requests).
5. **`P5_missing_av_legacy_jwt`**: Legacy HS256 JWTs omitting `"av"` (both with `uid` and without `uid`) under `AUTH_VERSION_ENFORCE=true` rejected `401 TOKEN_REVOKED` on `/api/v1/admin/auth/me`, `/api/v1/admin/users`, `/api/knowledge-bases`, and `401 INVALID_TOKEN` on `GET /api/v1/admin/config/retrieval/mode`.
6. **`P6a_create_rbac_binding_revocation`**: Bob logged in (`av=2`, passed `200` on `/me` & `/api/knowledge-bases`); Alice executed `POST /api/v1/admin/rbac/bindings` (`viewer`, `global`, `200`, PG `bob.auth_version` `2 -> 3`); replaying Bob's pre-mutation JWT returned `401 TOKEN_REVOKED` on `/me`, `/api/knowledge-bases`, and `POST /api/v1/admin/auth/logout` with PG `bob.auth_version` remaining `3`.
7. **`P6b_logout_revocation_and_cas_zero_mutation`**: Alice called `POST /api/v1/admin/auth/logout` (`200`, PG `alice.auth_version` `1 -> 2`); replaying Alice's pre-logout JWT returned `401 TOKEN_REVOKED` on `/api/v1/admin/auth/me`, `/api/v1/admin/users`, `/api/knowledge-bases`, and `POST /api/v1/admin/auth/logout` (PG `alice.auth_version` stayed `2`, zero spurious increment), AND returned `401 INVALID_TOKEN` + `WWW-Authenticate: Bearer` + distinct 32-hex `X-Trace-Id` headers on `GET` and `PUT /api/v1/admin/config/retrieval/mode` with `admin_configs` remaining untouched (`value='keyword'`, `version=1`).
8. **`P7_concurrent_delete_binding_vs_update_user`**: Using `threading.Barrier(24)`, `12` concurrent `DELETE /api/v1/admin/rbac/bindings/{id}` + `12` concurrent `PUT /api/v1/admin/users/{charlie_id}` (unique emails + `full_name`) executed against the live `-race` Go gateway + PG16 with `0` HTTP errors, `0` PG `40P01` deadlocks, `0` `-race` warnings (`qa-go-gateway.stderr` = `0` bytes), `0` remaining bindings, and deterministic monotonic `charlie.auth_version` (`13 -> 37`, expected `37`).

---

## 4. Cleanup, Secret Scan & Explicit Out-of-Scope Boundaries

- **Cleanup Proof (`qa-cleanup-proof.json`)**:
  - `docker ps -a --filter name=gi040`: `[]` (`0` containers; preflight `qa-pg-preflight.json` also `[]`).
  - `pgrep -af graphinsight-gateway`: `[]` (`0` lingering Go processes/listeners).
  - `/tmp/gi040-qa-s4_*` / `/tmp/gi040-qa-qa4c_*` / `/tmp/.gi040_qa_*`: `[]` (`0` scratch leftovers).
  - Secret scan across all masked QA logs in `$QA4`: `0` unmasked JWT (`eyJ...`) or PG DSN password hits.
- **Explicit Out-of-Scope / `NOT_PROVED` Boundaries**:
  - **`GI-WO-040.03` (`N-040.03`)**: Worker/executor `T_auth` delegation leases, service-to-service `permit`/pin cutoff, and Python internal identity enforcement are NOT part of `GI-WO-040.02` and are `NOT_PROVED`.
  - **`GI-WO-060.05` (`F-A02`)**: Mid-flight SSE/streaming generation cancellation and `AUTHORIZATION_REVOKED` stream termination are `NOT_PROVED`.
  - **Shared Dev / Live Neo4j / Milvus / Python Runtime & §7.3 Closure**: Verified with `NEO4J_URI=bolt://127.0.0.1:1` and `PYTHON_BACKEND_BASE_URL=http://127.0.0.1:1`; live Neo4j, Milvus, Python internal runtime, Playwright UI flows against live revocation, and formal §7.3 closure remain `NOT_PROVED`.
