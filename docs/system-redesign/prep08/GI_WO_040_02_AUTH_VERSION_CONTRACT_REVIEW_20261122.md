# GI-WO-040.02 Independent Non-Author Pre-Code Contract Review (Stage 4 Step 4A.2)

- **Verdict**: `ACCEPT_GI_WO_040_02_CONTRACT_FOR_STAGE4B_IMPLEMENTATION`
- **Review Date (UTC)**: 2026-11-22
- **Reviewer**: `gi_nonauthor_reviewer` (`antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Author / Operator**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Reviewed Target**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md`
  - **Bytes**: `40314`
  - **SHA-256**: `96c0b02cf13c1a8f8a7da39e3c2568d7e79e324406073dc3f692667790ba5006`
- **Target Worktree Baseline**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (`$WT`, detached `HEAD` at `5291ecd81c22c1c639e126c4aee85dd0a83551aa`)
- **Audit Mode**: Strictly read-only inspection (no source/test/contract mutations, no Docker/DB queries, no builds/tests executed; only file reads, `stat`/`sha256sum`, `git status`/`rev-parse`, and in-memory stdlib SQLite `3.45.1` DDL syntax verification).

---

## 1. Executive Summary

`GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md` defines a cohesive, well-scoped vertical contract for `GI-WO-040.02` (`N-040.02`: transactional `admin_users.auth_version` and immediate server-side JWT revocation) extending the accepted `GI-WO-040.01` + `GI-WO-070.01` baseline at `$WT` commit `5291ecd81c22c1c639e126c4aee85dd0a83551aa`.

Across all five mandatory audit dimensions — (1) Atomicity & Lock Ordering, (2) `040.01` & `070.01` Compatibility, (3) Fail-Closed & Snapshot Consistency, (4) Schema / SQLite + PG Migration / Rollback & Python Guard Compliance, and (5) Scope Honesty & Verifiability — **zero blocking contract defects were found**.

Four concrete non-blocking implementation advisories (`ADV-4B-01` through `ADV-4B-04`) are recorded in §4 for `gi_operator` during Stage 4B implementation and `gi_independent_qa` / `gi_nonauthor_reviewer` during Step 4C verification.

---

## 2. Independent Hash & Baseline Integrity Verification

### 2.1 Reviewed Contract & Worktree Baseline
- Target contract bytes (`40314`) and SHA-256 (`96c0b02cf13c1a8f8a7da39e3c2568d7e79e324406073dc3f692667790ba5006`) matched verbatim.
- `$WT` `HEAD` verified at `5291ecd81c22c1c639e126c4aee85dd0a83551aa` with zero uncommitted changes beyond the accepted Stage 2/Stage 3 worktree state.

### 2.2 Full Verification of §1 Source Anchors & §6 Preserved Files (32 Unique Files)
All 28 Source Anchors cited in contract §1 and all 6 Preserved Files cited in contract §6 (32 unique files total; `config_offline_reader.go` and `config_authz_facts.go` appear in both tables) were independently recomputed on disk and matched **100% byte-for-byte and SHA-256**:

| File (relative to repo `$REPO` or `$WT`) | Bytes | Verified SHA-256 | Role |
|---|---:|---|---|
| `$REPO/docs/system-redesign/AUTH_GENERATION_CONTRACT.md` | `10211` | `9fa26e8c8bcd2f9447f0ecd37089765ee1342d861154155a7573793277557d75` | §1 anchor |
| `$REPO/docs/system-redesign/API_DATA_CONTRACT.md` | `82781` | `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab` | §1 anchor |
| `$REPO/docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` | §1 anchor |
| `$REPO/docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` | §1 anchor |
| `$REPO/docs/system-redesign/prep08/DEPENDENCY_GAP_AUDIT_040_02.md` | `8566` | `31783b77d3c551363654cd0dd7a767c41439e6e67b34b626716c22fe5cddc9d0` | §1 anchor |
| `$WT/go-backend/internal/config/config.go` | `6239` | `9267698c0f76198e4291198a776ee6633fc2e7437c0815e2012df81c3333c3eb` | §1 anchor |
| `$WT/go-backend/internal/authz/client.go` | `260` | `171058a56db1e8249066b383090d46932616aed6c1d7ae379caad160cb13744b` | §1 anchor |
| `$WT/go-backend/internal/httpserver/admin_jwt.go` | `4008` | `1e5ce9c1194e4acbacf9d48a1d1c805cd7272ec337bfad7b4ad79192db540e6e` | §1 anchor |
| `$WT/go-backend/internal/httpserver/admin_auth_native.go` | `11759` | `d5454ed2f45d006d5585f9cec3ce9e9a8a61e243f122870c5683b4308825b682` | §1 anchor |
| `$WT/go-backend/internal/httpserver/authz_middleware.go` | `11948` | `198f22062e27804ee16c38a04db1a7ca1817d345b731e7a6a6e4df145fb9afca` | §1 anchor |
| `$WT/go-backend/internal/httpserver/handlers.go` | `74526` | `ae692dce4d3f3dbc16ed7449f1e5aa868e8b30583776a74216aa1753ab104779` | §1 anchor |
| `$WT/go-backend/internal/httpserver/knowledge_bases_business.go` | `5347` | `785f4cb48bab0429fa8396f05bf96bbd265856a63ef77c2de43be2fc55a42216` | §1 anchor |
| `$WT/go-backend/internal/httpserver/retrieval_mode_http.go` | `11193` | `3129308d510ab02770d20f32ff6680fe5e9a88d81999cf7d9e463663a15ee4c3` | §1 anchor |
| `$WT/go-backend/internal/httpserver/admin_identity_contract_test.go` | `14470` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | §1 anchor |
| `$WT/go-backend/internal/httpserver/admin_control_plane_routes_test.go` | `190395` | `d0bad78faece702354a2481fdc20fa2b3933c524f81b7c720388f9c3c309a665` | §1 anchor |
| `$WT/go-backend/internal/httpserver/retrieval_mode_l2_pg_test.go` | `20127` | `77d5ba9a07e89df90b53347874a616ba49c515a7e5feebe164d3acd0070a6d1d` | §1 anchor |
| `$WT/go-backend/internal/adminstore/client.go` | `27601` | `62298b66c97cb873bd9242e58d59969a9dcebbd50bfe13f8251d365659412169` | §1 anchor |
| `$WT/go-backend/internal/adminstore/users.go` | `37075` | `8c2bafb65c844639c59ea00ade4af243dcde7dea51ccb998369aebaaece20003` | §1 anchor |
| `$WT/go-backend/internal/adminstore/rbac_bindings.go` | `8807` | `a238bfc2f8981e87423589f60b215dc030353b37129746c98b66f9f5c21c7269` | §1 anchor |
| `$WT/go-backend/internal/adminstore/config_global_authz.go` | `6869` | `d91bce7309457b2b8333f2661c3c0839ffe76cd13d8c46e07cf370a940c9fd8f` | §1 anchor |
| `$WT/go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | §1 & §6 preserved |
| `$WT/go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | §1 & §6 preserved |
| `$WT/go-backend/internal/adminstore/retrieval_mode_cas.go` | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | §6 preserved |
| `$WT/go-backend/internal/httpserver/retrieval_mode_input.go` | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | §6 preserved |
| `$WT/go-backend/internal/adminstore/client_test.go` | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | §6 preserved |
| `$WT/frontend/tests/identity-client-offline.test.cjs` | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | §6 preserved |
| `$WT/backend/admin/models.py` | `13032` | `b73061738f7de4f4ebef45d62b0e4ed93690717178d51efa0fe5ec2b2e362391` | §1 anchor |
| `$WT/backend/admin/migrate_add_login_count.py` | `3005` | `19bc084374de6403f7774b7221acd9412cd6a709dcc1fe6f809c73ab05ca469f` | §1 anchor |
| `$WT/backend/admin/migrate_job_worker_lease.py` | `6776` | `c200be16e444c3adf6827198e7a60475b8386bafabe2606ff8e0979431891f5b` | §1 anchor |
| `$WT/backend/tests/run_migration_rollback_smoke.py` | `2510` | `18e93387c8763cec714f7df8a24539adac936963276fe8f2a87ab8d90d039ca3` | §1 anchor |
| `$WT/backend/tests/run_unified_boundary_guards.py` | `15506` | `a8f7c39b168ecbdf8199b77e89d0a333f08b231497b512ddd77be1cadeefbbe9` | §1 anchor |
| `$WT/backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` | §1 anchor |

---

## 3. Five-Dimension Checklist Audit

### Dimension 1 — Atomicity & Lock Ordering (`§3`)
**Result: PASS**
- **Complete mutation inventory**: Source grep of all `INSERT INTO admin_*` / `UPDATE admin_*` / `DELETE FROM admin_*` in `$WT/go-backend/internal/` confirms every SQL mutation touching `admin_users` or `admin_user_role_bindings` resides exclusively in `users.go` and `rbac_bindings.go` and maps 1:1 to the 14 operations in contract §3.2 (`rbac_seed.go` only upserts static seed roles/permissions; Python public `/api/v1/admin/*` endpoints remain retired with `PYTHON_PUBLIC_ADMIN_API_RETIRED = True` across `auth.py`, `users.py`, `rbac.py`, `profile.py`, enforced by `check_migration_cleanup_guards.py`).
- **Same-transaction atomicity**: Every security-relevant RBAC, status, password, email-profile, or logout mutation bumps `auth_version = auth_version + 1` and inserts `admin_logs` (`"auth_version"` / `"auth_versions"` in `details`) inside the same PostgreSQL `BeginTx` transaction.
- **No lock-order inversion**:
  - `CreateRbacBinding` locks `admin_users WHERE id = $1 FOR UPDATE` before reading/inserting `admin_user_role_bindings` and bumps only on actual new insert (duplicate binding remains an idempotent no-op without bump).
  - `DeleteRbacBinding` uses a non-locking MVCC `SELECT user_id FROM admin_user_role_bindings WHERE id = $1` (Step 1), locks `admin_users WHERE id = $1 FOR UPDATE` (Step 2) before `DELETE FROM admin_user_role_bindings WHERE id = $1 RETURNING ...` (Step 3), preserving the strict `admin_users` -> `admin_user_role_bindings` lock hierarchy and avoiding spurious bumps when a concurrent transaction already deleted the binding (`ErrRbacBindingNotFound`) — see `ADV-4B-01`.
  - Multi-row batches (`BatchUpdateUserStatus`, `BatchDeleteUsers`, `BatchResetUserPasswords`) normalize/deduplicate/sort `ids` ascending via `normalizeUserIDList`, strip `OperatorID`, and lock in strict ascending `admin_users.id` order to eliminate ABBA deadlocks (`OV-10`) — see `ADV-4B-02`.
- **Self-service security hardening**: `ChangeProfilePasswordBySubject` validates caller `AuthVersionCheck` inside the `FOR UPDATE` transaction **before** `bcrypt.CompareHashAndPassword` (preventing password-oracle probing with a revoked JWT). `LogoutAdminUser` validates `AuthVersionCheck` before bumping `auth_version + 1` (so a revoked token fails `401 TOKEN_REVOKED` without advancing `auth_version`).

### Dimension 2 — `040.01` & `070.01` Compatibility (`§2.1`, `§4.1`, `§4.3`, `§4.4`, `§5.2`, `§6`)
**Result: PASS**
- **Frozen Stage 0/1/040 files preserved**: §6 keeps `config_offline_reader.go`, `config_authz_facts.go`, `retrieval_mode_cas.go`, `retrieval_mode_input.go`, `client_test.go`, and `identity-client-offline.test.cjs` untouched.
- **Wire & DTO stability**: `UserItem.AuthVersion` uses `json:"-"`, keeping `identityUserGolden` and `TestIdentity040DTOGolden` byte-for-byte identical.
- **Zero-value `config.Config{}` isolation & optional interfaces**: `config.Load()` defaults `AuthVersionEnforce` via `envBoolOrDefault("AUTH_VERSION_ENFORCE", true)` while zero-value `config.Config{}` leaves `AuthVersionEnforce == false`. Existing `040.01`/`070.01` unit suites using `issueAdminJWT` + zero-value `config.Config{}` + legacy fakes (`fakeAdminUserStore`, `fakeWorkspaceKBStore`, `fakeQAScopeStore`, etc.) and `TestRetrievalModeL2RealPG` (`l2PGSchemaDDL` without `auth_version`) remain compatible without modifying `admin_identity_contract_test.go`.
- **Signer & error-code contract preservation**: `buildAdminAuthLoginNativeHandlerWithSigner` and `issueAdminJWT` remain intact (`TestIdentity040LoginErrorsAndRecovery`); `adminJWTSubjectFromRequest` expired-token `401 INVALID_TOKEN` mapping on `/auth/me`, `/auth/profile`, `/profile*`, `/auth/logout`, `/auth/change-password`, `/auth/authorize` stays intact (`TestIdentity040ProfileAliases`); and `/api/v1/admin/config/retrieval/mode` maintains V2 §5.2's closed error-code enum (`UNAUTHORIZED`, `TOKEN_EXPIRED`, `INVALID_TOKEN`, `INVALID_SCOPE`, `PERMISSION_DENIED`, `AUTHZ_POLICY_UNAVAILABLE`). See `ADV-4B-03` for handler wiring and `retrieval_mode_http.go` nil-store precedence details.

### Dimension 3 — Fail-Closed & Snapshot Consistency (`§4.2`, `§4.4`, `§5`)
**Result: PASS**
- **Strict claim parser (`§4.2`)**: Using `json.NewDecoder(...); dec.UseNumber()` with `json.RawMessage` ASCII-digit base-10 positive integer checks (`>= 1`) cleanly defeats Go `float64` coercion (`1.0`, `1e2`), fractional floats (`1.5`), strings (`"1"`), booleans, `null`, `0`, and negative numbers on both `"uid"` and `"av"`.
- **Bypass closure in `allowGoDBRequest` (`§4.4`, `§5.1`)**: Contract explicitly fixes two potential bypasses observed in current `$WT` code:
  1. `authz_middleware.go:169-200`: When `RBACEnforceBusinessAPI == false`, `allowGoDBRequest` currently soft-allows nil `adminStore` (`go_db_store_unavailable_soft_allow`) and generic errors (`go_db_error_soft_allow`). §4.4 rows 5 & 7 explicitly forbid soft-allow on `TOKEN_REVOKED`, `INVALID_TOKEN`, nil/unversioned store, or DB/schema errors whenever `AuthVersionEnforce || claims.HasAuthVersion`.
  2. `CheckPermissionWithAuthVersion` with `permission == ""` or `!c.rbacEnabled`: §5.1 mandates verifying `admin_users (id, is_active, auth_version)` before returning `permission_not_required` or `rbac_disabled`.
- **Single `REPEATABLE READ READ ONLY` snapshots**:
  - `CheckPermissionWithAuthVersion` and `AuthorizedKBIDsWithAuthVersion` verify `admin_users` (`id, is_active, auth_version`) and read RBAC/KB tables inside one `REPEATABLE READ READ ONLY` transaction.
  - `AuthorizeGlobalConfigWithAuthVersion` integrates cleanly inside `evaluateGlobalConfigAuthzWithVerifier`'s existing paused `s.tx` between `verifyPGAuthzCatalogInTx` and `s.readRelations()` (including `public.admin_users.auth_version` `pg_attribute` `attnotnull`/`int8` catalog verification), leaving `config_offline_reader.go` and `config_authz_facts.go` unmodified.
- **Complete Go route audit (`mux.Handle*` in `$WT/go-backend/internal/httpserver`)**: Every authenticated Go route in `handlers.go` is covered in §5.3 (`guard`-wrapped business/admin routes, `/api/knowledge-bases`, `/api/v1/admin/config/retrieval/mode`, `/api/v1/admin/auth/*`, `/api/v1/admin/profile*`). Intentionally unauthenticated routes are `/`, `/health`, `/api/v1/admin/monitor/health/simple`, `/api/nl2cypher/examples`, `/api/media/*`, unknown-route stubs, plus the 4 public compatibility stubs in `public_compat_routes.go:24-27` (`/api/client-logs`, `/api/proxy-media`, `/api/proxy-image`, `/api/video-thumbnail`). See `ADV-4B-04` regarding Stage-2 `qa_scope.go` snapshot consistency.

### Dimension 4 — Schema, Migration, Rollback & Python Guard Compliance (`§2`, `§7.1`)
**Result: PASS**
- **Additive schema & no secondary index**: Adding `admin_users.auth_version BIGINT NOT NULL DEFAULT 1` with PG check constraint `chk_admin_users_auth_version_positive` and prohibiting any secondary index ensures SQLite rollback compatibility. Independently tested on remote host with stdlib `python3 -I` SQLite `3.45.1`: `ALTER TABLE admin_users ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1 CHECK (auth_version >= 1)` followed by `ALTER TABLE admin_users DROP COLUMN auth_version` succeeds cleanly and restores exact baseline columns.
- **Python guard compliance**: `backend/admin/migrate_add_auth_version.py`, `backend/tests/check_migrate_add_auth_version_rollback_unit.py`, and registration in `backend/tests/run_migration_rollback_smoke.py` align with `check_migration_cleanup_guards.py` and `run_unified_boundary_guards.py` (`ADMIN_DATABASE_URL`, `GRAPHINSIGHT_BACKEND_ENV_FILE` under `TemporaryDirectory`, explicit `sqlite:///{db_path}`, dialect whitelist `{"postgresql", "sqlite"}`, `_safe_db_url`, `PYTHONUTF8="1"`).
- **Pre-cutover vs post-cutover rollback safety (`§7.1`)**: Correctly mandates `ADMIN_SECRET_KEY` rotation / session drain before disabling `AUTH_VERSION_ENFORCE` or dropping `auth_version` post-cutover so previously revoked, non-expired JWTs cannot regain validity.

### Dimension 5 — Scope Honesty & Verifiability (`§0`, `§7.2`, `§8`)
**Result: PASS**
- Governance boundary explicitly leaves formal ledgers (`ORDER_EXECUTION_LEDGER.json`, `DEVELOPMENT_ACCEPTANCE_ORDERS.json`, `NEW_TASKS.json`, `CONTRACT_OWNERS.json`) untouched and makes no false claim of formal `C-AUTH`/`C-DATA` owner closure.
- `§7.2` honestly marks `GI-WO-040.03` (`N-040.03` worker/executor `T_auth` leases & Python internal enforcement), `GI-WO-060.05` (`F-A02` streaming mid-flight revocation), `F-A04-04`/network isolation/Neo4j/Milvus/§7.3 closure, and frontend UI feature redesign as out-of-scope / `NOT_PROVED`.
- `OV-01`..`OV-12` define concrete, deterministic unit, SQLite rollback, PG16 DDL/constraint, Node offline, and 8 L2 disposable-PG verification oracles (`L2-01`..`L2-08`).

---

## 4. Non-Blocking Stage-4B Implementation & Step-4C Advisories

1. **`ADV-4B-01` (`DeleteRbacBinding` concurrent hard-delete edge in `rbac_bindings.go`)**:
   In `DeleteRbacBinding` Step 2 (`SELECT id FROM admin_users WHERE id = $1 FOR UPDATE`), explicitly map `sql.ErrNoRows` -> `ErrRbacBindingNotFound` (in addition to Step 3 `DELETE ... RETURNING`) so a concurrent `DeleteUser(SoftDelete=false)` between Step 1 and Step 2 returns `404` rather than `503`.
2. **`ADV-4B-02` (Deterministic ascending row-lock order in batch operations)**:
   Do not rely on `SELECT ... WHERE id = ANY($1) ORDER BY id ASC FOR UPDATE` alone if PostgreSQL chooses `Sort -> LockRows -> BitmapHeapScan` (locking in heap page order rather than `id` order). Acquire `FOR UPDATE` row locks deterministically in ascending `targetIDs` order (e.g., an ascending PK loop over sorted non-self `targetIDs`) before/while applying batch updates (`OV-10`).
3. **`ADV-4B-03` (`§4.4` handler precedence, wiring, and `ErrTokenRevoked` mappings)**:
   - Wire `buildAdminProfileReadNativeHandlerWithConfig(logger, asAdminProfileStore(adminStore), cfg)` in `handlers.go:559-560` and `1682` (preserving `buildAdminProfileReadNativeHandler` if retained), and pass `cfg` / `AuthVersionCheck` through `Logout`, `ChangePassword`, `Authorize`, and `/api/v1/admin/profile*`.
   - Explicitly handle `errors.Is(err, authz.ErrTokenRevoked)` -> `401 + WWW-Authenticate: Bearer + TOKEN_REVOKED` in `writeAdminProfileMutationResult` & `writeAdminProfilePasswordResult` (`handlers.go:1822-1854`), `buildAdminAuthLogoutNativeHandler`, `buildAdminAuthAuthorizeNativeHandler`, `buildAdminProfileReadNativeHandler*`, `buildAdminProfileStatsNativeHandler`, and `buildWorkspaceKnowledgeBasesHandler`.
   - Preserve existing pre-JWT `store == nil` checks in `retrieval_mode_http.go:189` (`nil_authz_store` -> `503 AUTHZ_POLICY_UNAVAILABLE` in `retrieval_mode_http_test.go:294`) and `/auth/*` & `/profile*` (`503 ADMIN_STORE_UNAVAILABLE`), while ensuring unversioned `kbStore` (lacking `workspaceKBAuthVersionStore`) when `AuthVersionEnforce || claims.HasAuthVersion` returns `503 AUTHZ_UNAVAILABLE` on `/api/knowledge-bases`.
4. **`ADV-4B-04` (Stage-2 `qa_scope.go` snapshot parity with `checkPermissionWithScope`)**:
   Stage-1 `guard.wrap` already runs `CheckPermissionWithAuthVersion` before reaching `qa_scope.go::authorizeQAEffectiveKBIDs` (`/api/docqa`, `/api/docqa/deep-research`, `/api/nl2cypher`). For strict parity with `checkPermissionWithScope` (§5.3), optionally propagate `authVersionCheck` from `r.Context()` into `authorizeQAEffectiveKBIDs` via an optional `*WithAuthVersion` interface (failing closed if violated, while keeping `qaScopeAuthorizer` & existing `m4r1_*` / `orchestrator_handlers_test.go` fakes passing when `authVersionCheck` is absent from context).

---

## 5. Final Verdict & Scope Statement

- **Verdict**: **`ACCEPT_GI_WO_040_02_CONTRACT_FOR_STAGE4B_IMPLEMENTATION`**
- **Contract Status**: Accepted for Stage 4B implementation inside `$WT` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3`, base `5291ecd81c22c1c639e126c4aee85dd0a83551aa`), subject to `OV-01`..`OV-12`, §6 frozen file hashes, and advisories `ADV-4B-01`..`ADV-4B-04`.
- **Remaining Unproved / Out of Scope**: `GI-WO-040.03` (`N-040.03` `T_auth`/Python internal enforcement), `GI-WO-060.05` (`F-A02` streaming cancellation), `F-A04-04`/network isolation/Neo4j/Milvus/shared dev, §7.3 closure, and formal `C-AUTH`/`C-DATA` owner receipts remain `NOT_PROVED`.
