# GI-WO-040.02 Stage 4 Step 4D Independent Non-Author Review (`auth_version` Vertical Slice)

- **Verdict**: **`ACCEPT_BOUNDED_STAGE4_040_02_AUTH_VERSION`**
- **Review Date (UTC)**: `2026-11-22`
- **Reviewer**: `gi_nonauthor_reviewer` (`antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Operator / Author**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Independent QA**: `gi_independent_qa` (`antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`)
- **Audit Scope**: Strictly read-only post-implementation code, test, manifest, hash, and evidence review of `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-02-auth-version` (`$WT4`, detached `HEAD` at `5291ecd81c22c1c639e126c4aee85dd0a83551aa`), without modifying source/test/worktree/ledger files or running Docker/SQL/builds/tests.

---

## 1. Executive Summary

The Stage 4B implementation in `$WT4` and Stage 4C independent verification in `GI040_02_AUTH_VERSION_INDEPENDENT_QA.md` satisfy every security, atomicity, lock-ordering, backward-compatibility, migration/rollback, and scope-honesty requirement of `GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md` and close all four pre-code advisories (`ADV-4B-01`..`ADV-4B-04`) from `GI_WO_040_02_AUTH_VERSION_CONTRACT_REVIEW_20261122.md`.

Zero blocking code, manifest, hash, isolation, secret-leak, or scope-honesty defects were identified.

---

## 2. Hash, Manifest & Isolation Verification

### 2.1 Governance, Contract, Delivery & QA Artifacts

| Artifact | Bytes | Verified SHA-256 | Integrity Check |
|---|---:|---|---|
| `GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md` | `40314` | `96c0b02cf13c1a8f8a7da39e3c2568d7e79e324406073dc3f692667790ba5006` | Untouched |
| `GI_WO_040_02_AUTH_VERSION_CONTRACT_REVIEW_20261122.md` | `20227` | `5d81b136337c9ffa7660fd3670e0d3e45ba1bc683b6e1efea920eb01ed6b7b0f` | Untouched |
| `GI040_02_AUTH_VERSION_IMPLEMENTATION_DELIVERY.md` | `14426` | `960e1280524b4bc40a3f0f884b55b5642977258c6b0e84d6a1acc3f13adeea8e` | Verified |
| `gi040-02-author-evidence-20261122/MANIFEST.json` | `11188` | `96c11ef49887045001a6c6fc2b8a43c12d0398fa3902c2006524d42a3756b3bc` | `21/21` + `6/6` + `2/2` + `7/7` matched |
| `GI040_02_AUTH_VERSION_INDEPENDENT_QA.md` | `13088` | `31b5598eab85d7c9ec15af7c3c7a2b0c38afbd26212125424a2f61c25f502f74` | Verified (`PASS_BOUNDED_STAGE4_040_02_AUTH_VERSION`) |
| `gi040-02-qa-evidence-20261122/QA_MANIFEST.json` | `2306` | `dd308ba5751ad4f639519d12fc78c85d6323e8d7466956c9c6f4e65c498344ad` | `15/15` matched |

### 2.2 Frozen Files, Compat Anchors & Stage 4B 21-File Diff (`$WT4` vs `$WT3`)
- **Frozen / Compatibility Files in `$WT4`** (`same_as_wt3=True` for all 9):
  - `go-backend/internal/adminstore/config_offline_reader.go`: `17689` B, `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`
  - `go-backend/internal/adminstore/config_authz_facts.go`: `10492` B, `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`
  - `go-backend/internal/adminstore/retrieval_mode_cas.go`: `8600` B, `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`
  - `go-backend/internal/httpserver/retrieval_mode_input.go`: `3321` B, `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748`
  - `go-backend/internal/adminstore/client_test.go`: `16501` B, `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed`
  - `frontend/tests/identity-client-offline.test.cjs`: `9995` B, `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940`
  - `go-backend/internal/httpserver/admin_identity_contract_test.go`: `14470` B, `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719`
  - `go-backend/internal/adminstore/configs.go`: `18326` B, `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216`
  - `go-backend/internal/adminstore/config_global_authz_test.go`: `9887` B, `21c9a1ab7aaf857497972da2a20851aa5e79febb122f073423111933ba9fbc66`
- **Stage 4B 21 Changed/Added Files (`$WT4` vs `$WT3`)**: All 21 code/test files in `MANIFEST.json` (`stage4b_changed_and_added_files`) matched exact bytes and SHA-256 on disk:
  - Python (4): `backend/admin/migrate_add_auth_version.py` (`635f3ce0...`), `backend/admin/models.py` (`939d76d1...`), `backend/tests/check_migrate_add_auth_version_rollback_unit.py` (`dbad9520...`), `backend/tests/run_migration_rollback_smoke.py` (`4c30f6c4...`).
  - Go Config & Authz (3): `go-backend/internal/config/config.go` (`8d29e505...`), `go-backend/internal/config/config_test.go` (`3ed9a014...`), `go-backend/internal/authz/client.go` (`31e5e067...`).
  - Go `adminstore` (4): `client.go` (`6be21a91...`), `users.go` (`d73ad58a...`), `rbac_bindings.go` (`c1446180...`), `config_global_authz.go` (`ac7766b5...`).
  - Go `httpserver` (10): `admin_jwt.go` (`e5b64422...`), `admin_auth_native.go` (`a02e3e2f...`), `authz_middleware.go` (`99270126...`), `qa_scope.go` (`e95cd259...`), `handlers.go` (`3f7a2ecd...`), `knowledge_bases_business.go` (`52de79d8...`), `retrieval_mode_http.go` (`26a15fdc...`), `auth_version_http_test.go` (`8efca4ae...`), `auth_version_l2_pg_test.go` (`f1bc052f...`), `retrieval_mode_l2_pg_test.go` (`29f287d5...`).
- **Worktree & Main Repo Isolation**:
  - `$WT3` (`antigravity-gi070-l2-l3`, `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa`, `38` porcelain entries) and Stage 2/3 author & QA manifests (`59afc48d...`, `0fdf803f...`, `ae62420d...`, `f2ea8ac8...`) are untouched.
  - Main repo `go-backend/`, `backend/`, `frontend/`, `docs/system-redesign/NEW_TASKS.json` (`2026-11-18`), and `docs/system-redesign/prep08/ORDER_EXECUTION_LEDGER.json` (`2026-11-18`) remain untouched (`docs/ENTERPRISE_ROADMAP_CHECKLIST.md` mtime `2026-11-22 16:47:18 +0800` predates Stage 4B); `.claude/worktrees/agent-*` remain untouched.
  - Direct `$WT3` vs `$WT4` tree walk (`64` entries) confirms the only differences outside the `21` Stage 4B files are `$WT4`'s `.git` pointer file, gitignored `logs/app.log` & `backend/logs/app.log` test logs, and Stage 3 `frontend/dist/*` build artifacts in `$WT3`.

---

## 3. Code-Level Security, Atomicity, Lock Order & Advisory Verification

### 3.1 `adminstore` Lock Ordering & Transactional Atomicity
- **`rbac_bindings.go`**:
  - `CreateRbacBinding` acquires `admin_users WHERE id = $1 FOR UPDATE` via `getRbacBindingUserForUpdate` strictly before role lookup, duplicate check (`findRbacBinding`), or insert into `admin_user_role_bindings`; idempotent duplicates return existing without bumping `auth_version`, while new inserts bump `auth_version + 1` and record `"auth_version"` in `admin_logs` inside the same tx.
  - `DeleteRbacBinding` implements **`ADV-4B-01`**: Step 1 non-locking `SELECT user_id FROM admin_user_role_bindings WHERE id = $1 LIMIT 1`, Step 2 `SELECT id FROM admin_users WHERE id = $1 FOR UPDATE` mapping `sql.ErrNoRows` -> `ErrRbacBindingNotFound`, Step 3 `DELETE ... RETURNING` mapping `sql.ErrNoRows` -> `ErrRbacBindingNotFound` with rollback and zero bump, then `bumpUserAuthVersionTx` + same-tx `"auth_version"` audit.
- **`users.go`**:
  - All 12 user/self-service methods project `auth_version` consistently into `UserItem.AuthVersion` (`json:"-"`) and perform state change + `auth_version + 1` + `"auth_version"` / `"auth_versions"` audit inside a single tx.
  - `LogoutAdminUserWithAuthVersion` locks active user `FOR UPDATE`, verifies `validateUserAuthVersion`, and only then bumps `auth_version + 1` (revoked tokens return `authz.ErrTokenRevoked` without advancing `auth_version`).
  - `ChangeProfilePasswordBySubjectWithAuthVersion` locks `FOR UPDATE`, runs `validateUserAuthVersion` strictly **before** `bcrypt.CompareHashAndPassword` and **before** `hashAdminUserPassword` (defeating password-oracle probing by revoked JWTs).
  - `UpdateUser` and `UpdateProfileBySubjectWithAuthVersion` selectively bump `auth_version + 1` iff `email` or `is_active` actually changes (`UpdateUser`) or `email` changes (`UpdateProfileBySubjectWithAuthVersion`).
  - `BatchUpdateUserStatus`, `BatchDeleteUsers`, and `BatchResetUserPasswords` implement **`ADV-4B-02`**: `normalizeUserIDList` deduplicates and sorts positive IDs ascending, skips `OperatorID`, and locks each row deterministically via ascending PK `SELECT ... WHERE id = $1 FOR UPDATE` queries before mutation (`0` ABBA deadlocks).
- **`client.go` & `config_global_authz.go`**:
  - `CheckPermissionWithAuthVersion` opens `sql.LevelRepeatableRead, ReadOnly: true`, validates `admin_users` (`id, is_active, auth_version`) even when `permission == ""` or `!c.rbacEnabled`, and reads RBAC bindings on the same tx snapshot (`userPermissionBindingsTx`).
  - `AuthorizedKBIDsWithAuthVersion` and `GetProfileStatsBySubjectWithAuthVersion` execute inside single `REPEATABLE READ READ ONLY` transactions.
  - `AuthorizeGlobalConfigWithAuthVersion` validates `pgAuthzAuthVersionCatalogVerifySQL` (`public.admin_users.auth_version` `attnotnull=true`, `atttypid='bigint'::regtype`) and `SELECT id, auth_version FROM public.admin_users WHERE id = $1 AND is_active = TRUE` on the same paused `s.tx` between `verifyPGAuthzCatalogInTx` and `s.readRelations()`, keeping `config_offline_reader.go` and `config_authz_facts.go` unmodified.

### 3.2 `httpserver`, Strict JWT Decoder & Complete Route Audit
- **`admin_jwt.go`**: `verify` decodes claims with `dec := json.NewDecoder(...); dec.UseNumber()` and `parseStrictPositiveInt64Claim` (`json.RawMessage` trimmed ASCII digits `'0'..'9'` + `strconv.ParseInt(..., 10, 64) >= 1`), rejecting floats (`1.5`, `1.0`), scientific notation (`1e2`), strings (`"1"`), booleans, `null`, `0`, negatives, and `int64` overflow (`9223372036854775808`).
- **`authz_middleware.go` & `qa_scope.go` (`ADV-4B-04`)**:
  - `allowGoDBRequest` immediately returns `401 TOKEN_REVOKED` when `g.cfg.AuthVersionEnforce && !claims.HasAuthVersion`.
  - When `check.Active()` (`AuthVersionEnforce || claims.HasAuthVersion`), nil store, unversioned store lacking `adminPermissionAuthVersionStore`, or store errors fail closed (`503 AUTHZ_UNAVAILABLE`) and `ErrTokenRevoked` / `ErrUnauthorized` fail closed (`401`), even if `RBACEnforceBusinessAPI == false` (closing both legacy soft-allow paths).
  - Unexported `authVersionCtxKey` is attached via `*r = *r.WithContext(withAuthVersionCheckContext(r.Context(), check))` so both Stage-2 `checkPermissionWithScope` and `qa_scope.go::authorizeQAEffectiveKBIDs` (`AuthorizedKBIDsWithAuthVersion`) enforce `auth_version` in Stage 2 while keeping `m4r1_*` / `orchestrator_handlers_test.go` synthetic-header fakes intact when context key is absent.
- **`handlers.go`, `admin_auth_native.go`, `knowledge_bases_business.go`, `retrieval_mode_http.go` (`ADV-4B-03`)**:
  - `authz.ErrTokenRevoked` wraps `authz.ErrUnauthorized` and is explicitly matched **before** `authz.ErrUnauthorized` across `writeAdminProfileMutationResult`, `writeAdminProfilePasswordResult`, `buildAdminProfileReadNativeHandlerWithConfig`, `buildAdminProfileStatsNativeHandlerWithConfig`, `buildAdminAuthLogoutNativeHandler`, `buildAdminAuthAuthorizeNativeHandler`, `allowGoDBRequest`, `authorizeQAEffectiveKBIDs`, and `buildWorkspaceKnowledgeBasesHandler`, emitting `401 + WWW-Authenticate: Bearer + TOKEN_REVOKED`.
  - `handlers.go:556-557` wires `buildAdminProfileReadNativeHandlerWithConfig(logger, cfg, ...)` and `buildAdminProfileHandler` wires all three `*WithConfig` handlers; `adminJWTSubjectFromRequest` expired-token `401 INVALID_TOKEN` compatibility (`TestIdentity040ProfileAliases`) and `buildAdminAuthLoginNativeHandlerWithSigner` (`TestIdentity040LoginErrorsAndRecovery`) are preserved.
  - `retrieval_mode_http.go` preserves V2 §5.2 closed enum (`401 INVALID_TOKEN` on missing/revoked/cross-uid `av`, `503 AUTHZ_POLICY_UNAVAILABLE` on unversioned/nil store or missing catalog column) and pre-JWT `store == nil` precedence.
  - Source grep across `$WT4/go-backend/internal/httpserver/*.go` confirms complete coverage of all authenticated Go HTTP routes; unauthenticated routes are strictly `/`, `/health`, `/api/v1/admin/monitor/health/simple`, `/api/nl2cypher/examples`, `/api/media/*`, unknown-route 404 stubs, and the public compatibility stubs in `public_compat_routes.go`.

---

## 4. Python Schema, Migration, Guard Honesty & Verification Evidence

### 4.1 Python Migration & Guard Compliance (`OV-01`, `OV-02`)
- `backend/admin/models.py` adds `auth_version` (`BigInteger`, `nullable=False`, `default=1`, `server_default="1"`) and `CheckConstraint("auth_version >= 1", name="chk_admin_users_auth_version_positive")` with **no secondary index**.
- `backend/admin/migrate_add_auth_version.py` handles PG (`ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1`, normalizes NULL/`<1`, adds `chk_admin_users_auth_version_positive`; rollback drops constraint before column) and SQLite (`ADD COLUMN ... CHECK (auth_version >= 1)`, `DROP COLUMN auth_version`), `--dry-run`, `_safe_db_url`, dialect whitelist `{"postgresql", "sqlite"}`, and UTF-8 output.
- `run_migration_rollback_smoke.py` passes `9/9` (`MIGRATE_ADD_AUTH_VERSION_ROLLBACK_UNIT_OK` in `3.0s` author / `3.1s` QA).
- **Guard Honesty**: Both Author and QA accurately report `run_unified_boundary_guards.py` `29/30` (`exit 1`) due solely to `CASE migration_cleanup` failing on pre-existing untouched `backend/tests/check_test_stack_reindex.py` and `backend/tests/check_test_stack_services.py` (files dated `2026-11-16`, `diff` between `$REPO` and `$WT4` for `check_migration_cleanup_guards.py` empty, and QA reproduced the identical `AssertionError` on clean main `HEAD` in `qa-main-head-migration-cleanup-guard.log`). Stage 4B Python files report `db_findings=0 real_findings=0` (`qa-python-auth-version-guard-selfcheck.log`).

### 4.2 Test, Live Gateway & Cleanup Verification (`OV-03`..`OV-12`)
- **Go Offline + `-race` (`OV-03`)**: `qa-go-test-race-offline.log` and `go_test_race_offline.log` independently verified: `8/8` packages `ok`, `327` top-level `PASS` + `754` nested subtest `PASS` = `1081` passed, `14` `SKIP` (DSN-gated PG L2 tests), `0` `FAIL`.
- **Frontend Offline & Strict `tsc` (`OV-04`)**: Node `v22.22.2` `identity-client-offline.test.cjs` (`11/11`) + `retrieval-mode-cas-offline.test.cjs` (`5/5`), `tsc -p tsconfig.app.json --noEmit --incremental false` (`exit 0`), `tsc -p tsconfig.node.json --noEmit --incremental false` (`exit 0`), `.tsbuildinfo` mtimes untouched.
- **Disposable PG16 (`OV-02`, `OV-05`..`OV-12`)**:
  - `qa-pg16-migration-cycle.log`: full `--dry-run`, `migrate`, `23514` `CHECK` rejection on `INSERT` & `UPDATE`, idempotent re-run, `rollback --dry-run`, `rollback`, idempotent rollback, re-migrate cycle verified (`postgres:16-alpine`).
  - `TestAuthVersionL2RealPG`: `7/7` subtests (`L2_01_OV05`..`L2_07_OV11_and_L2_08_OV12`) passed in `23.87s` (`0` fails, including `48`-goroutine interleaved `[9,7,8]` vs `[7,9,8]` vs `[8,9,7]` vs RBAC bind/delete deadlock stress and live `DROP COLUMN auth_version` `503` verification).
  - `TestRetrievalModeL2RealPG`: `2/2` subtests passed (`0.32s`).
  - Live `-race` Go gateway adversarial probes (`qa-live-gateway-adversarial-probes.json` `P1`..`P7`, `qa-go-gateway.stderr` = `0` bytes): verified claim keys `["av","exp","sub","uid"]` with zero `auth_version` leak in DTOs, cross-user `uid` spoofing rejected `401`, 9 malformed `av` vectors (`36/36` `401 INVALID_TOKEN`), legacy unversioned JWT cutoff, `CreateRbacBinding` and `Logout` revocation (including `0` CAS mutations and distinct 32-hex `X-Trace-Id` on `retrieval/mode`), and `24`-thread `Barrier` concurrency (`12` `DELETE /rbac/bindings/{id}` vs `12` `PUT /users/{id}`, `0` errors, `0` `40P01` deadlocks, `charlie.auth_version` `13 -> 37`).
- **Cleanup & Secret Scan**:
  - Preflight (`qa-pg-preflight.json`), post-author (`pg16_cleanup_proof.log`), and post-QA (`qa-cleanup-proof.json`) confirm `0` `gi040*` Docker containers, `0` lingering `graphinsight-gateway` processes, and `0` `/tmp/gi040*` leftovers.
  - Independent regex scan across `27` Author, QA, and `$WT4/logs/app.log` files found `SECRET_SCAN_COUNT=0` unmasked JWTs (`eyJ...`) or PG DSN credentials.

---

## 5. Final Verdict & Preserved `NOT_PROVED` Boundaries

- **Final Verdict**: **`ACCEPT_BOUNDED_STAGE4_040_02_AUTH_VERSION`**
- **Scope Statement**: This acceptance covers the bounded `GI-WO-040.02` (`N-040.02`) Go + PG16 + Python migration vertical slice inside `$WT4` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-02-auth-version`, base `5291ecd81c22c1c639e126c4aee85dd0a83551aa`).
- **Explicitly `NOT_PROVED` / Out of Scope**:
  - `GI-WO-040.03` (`N-040.03`): Worker/executor `T_auth` delegation leases, service-to-service `permit`/pin cutoff, and Python internal identity enforcement.
  - `GI-WO-060.05` (`F-A02`): Mid-flight SSE/streaming cancellation and `AUTHORIZATION_REVOKED` stream termination.
  - Live Neo4j (`NEO4J_URI=bolt://127.0.0.1:1`), live Milvus, live Python backend (`PYTHON_BACKEND_BASE_URL=http://127.0.0.1:1`), `F-A04-04` network isolation, Playwright browser revocation flows, shared dev runtime, and formal §7.3 production closure / `C-AUTH` / `C-DATA` owner receipts remain `NOT_PROVED`.
