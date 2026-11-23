# GI-WO-040.02 Vertical Contract: Transactional `auth_version` + Immediate Token Revocation

- **Work Order**: `GI-WO-040.02` (`N-040.02`: 权限变更 → 有效撤权版本)
- **Date (UTC)**: 2026-11-22
- **Author / Operator**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Target Worktree Baseline**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` (`$WT`, `HEAD` detached at `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, extending accepted `GI-WO-040.01` + `GI-WO-070.01`)
- **Governance Boundary**: This document is a bounded engineering vertical slice specification under existing isolated `B01`–`B08` prep/work scope (`DEPENDENCY_GAP_AUDIT_040_02.md` read-only baseline). It does **NOT** modify `ORDER_EXECUTION_LEDGER.json`, `DEVELOPMENT_ACCEPTANCE_ORDERS.json`, `NEW_TASKS.json`, or `CONTRACT_OWNERS.json`, does **NOT** substitute for formal `C-AUTH` / `C-DATA` owner signoffs or receipts, and does **NOT** claim production closure.

---

## 1. Lineage & Exact Source Bindings

`GI-WO-040.02` closes the authorization-version split documented in `AUTH_GENERATION_CONTRACT.md` §A1 ("权限绑定/用户禁用与 `auth_version` 更新同事务；当前 `logout` 仅审计和客户端清 token，不称旧 token 已撤销") and `DEPENDENCY_GAP_AUDIT_040_02.md` (physical version model/lock order, session/token versioning, disabled-user and revocation cutoff for Go synchronous requests).

| Source Anchor | Bytes | SHA-256 |
|---|---:|---|
| `docs/system-redesign/AUTH_GENERATION_CONTRACT.md` | `10211` | `9fa26e8c8bcd2f9447f0ecd37089765ee1342d861154155a7573793277557d75` |
| `docs/system-redesign/API_DATA_CONTRACT.md` | `82781` | `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab` |
| `docs/system-redesign/PUBLICATION_JOB_CONTRACT.md` | `18548` | `085bbed30db301ddb7049da607bd66b06b71cfec1720cd74f7af8bbc3bae87cc` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `docs/system-redesign/prep08/DEPENDENCY_GAP_AUDIT_040_02.md` | `8566` | `31783b77d3c551363654cd0dd7a767c41439e6e67b34b626716c22fe5cddc9d0` |
| `$WT/go-backend/internal/config/config.go` | `6239` | `9267698c0f76198e4291198a776ee6633fc2e7437c0815e2012df81c3333c3eb` |
| `$WT/go-backend/internal/authz/client.go` | `260` | `171058a56db1e8249066b383090d46932616aed6c1d7ae379caad160cb13744b` |
| `$WT/go-backend/internal/httpserver/admin_jwt.go` | `4008` | `1e5ce9c1194e4acbacf9d48a1d1c805cd7272ec337bfad7b4ad79192db540e6e` |
| `$WT/go-backend/internal/httpserver/admin_auth_native.go` | `11759` | `d5454ed2f45d006d5585f9cec3ce9e9a8a61e243f122870c5683b4308825b682` |
| `$WT/go-backend/internal/httpserver/authz_middleware.go` | `11948` | `198f22062e27804ee16c38a04db1a7ca1817d345b731e7a6a6e4df145fb9afca` |
| `$WT/go-backend/internal/httpserver/handlers.go` | `74526` | `ae692dce4d3f3dbc16ed7449f1e5aa868e8b30583776a74216aa1753ab104779` |
| `$WT/go-backend/internal/httpserver/knowledge_bases_business.go` | `5347` | `785f4cb48bab0429fa8396f05bf96bbd265856a63ef77c2de43be2fc55a42216` |
| `$WT/go-backend/internal/httpserver/retrieval_mode_http.go` | `11193` | `3129308d510ab02770d20f32ff6680fe5e9a88d81999cf7d9e463663a15ee4c3` |
| `$WT/go-backend/internal/httpserver/admin_identity_contract_test.go` | `14470` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` |
| `$WT/go-backend/internal/httpserver/admin_control_plane_routes_test.go` | `190395` | `d0bad78faece702354a2481fdc20fa2b3933c524f81b7c720388f9c3c309a665` |
| `$WT/go-backend/internal/httpserver/retrieval_mode_l2_pg_test.go` | `20127` | `77d5ba9a07e89df90b53347874a616ba49c515a7e5feebe164d3acd0070a6d1d` |
| `$WT/go-backend/internal/adminstore/client.go` | `27601` | `62298b66c97cb873bd9242e58d59969a9dcebbd50bfe13f8251d365659412169` |
| `$WT/go-backend/internal/adminstore/users.go` | `37075` | `8c2bafb65c844639c59ea00ade4af243dcde7dea51ccb998369aebaaece20003` |
| `$WT/go-backend/internal/adminstore/rbac_bindings.go` | `8807` | `a238bfc2f8981e87423589f60b215dc030353b37129746c98b66f9f5c21c7269` |
| `$WT/go-backend/internal/adminstore/config_global_authz.go` | `6869` | `d91bce7309457b2b8333f2661c3c0839ffe76cd13d8c46e07cf370a940c9fd8f` |
| `$WT/go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` |
| `$WT/go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` |
| `$WT/backend/admin/models.py` | `13032` | `b73061738f7de4f4ebef45d62b0e4ed93690717178d51efa0fe5ec2b2e362391` |
| `$WT/backend/admin/migrate_add_login_count.py` | `3005` | `19bc084374de6403f7774b7221acd9412cd6a709dcc1fe6f809c73ab05ca469f` |
| `$WT/backend/admin/migrate_job_worker_lease.py` | `6776` | `c200be16e444c3adf6827198e7a60475b8386bafabe2606ff8e0979431891f5b` |
| `$WT/backend/tests/run_migration_rollback_smoke.py` | `2510` | `18e93387c8763cec714f7df8a24539adac936963276fe8f2a87ab8d90d039ca3` |
| `$WT/backend/tests/run_unified_boundary_guards.py` | `15506` | `a8f7c39b168ecbdf8199b77e89d0a333f08b231497b512ddd77be1cadeefbbe9` |
| `$WT/backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` |

---

## 2. Physical Schema & Additive Migration Contract

### 2.1 `admin_users.auth_version` Definition
- **Table**: `public.admin_users` (existing table; NO new session/denylist table is introduced).
- **Column**: `auth_version BIGINT NOT NULL DEFAULT 1` (PostgreSQL `bigint` / SQLAlchemy `BigInteger`, `nullable=False`, `server_default=text("1")`, `default=1`).
- **PostgreSQL Check Constraint**: `CONSTRAINT chk_admin_users_auth_version_positive CHECK (auth_version >= 1)`.
- **Explicit Index Prohibition**: **NO secondary index** may be declared on `admin_users.auth_version` in either `backend/admin/models.py` or `backend/admin/migrate_add_auth_version.py` (preserving SQLite `ALTER TABLE ... DROP COLUMN auth_version` rollback compatibility; primary-key `id` lookups already serve all `auth_version` reads/locks).
- **Monotonicity Invariant**: `auth_version` starts at `1` on row insertion and increments strictly via server-side SQL `auth_version = auth_version + 1` on security-relevant mutations. Values are NEVER decremented, reset to `1`, or reused.
- **Model Alignment (`$WT/backend/admin/models.py`)**: `AdminUser` adds:
  - `auth_version = Column(BigInteger, nullable=False, server_default=text("1"), default=1)`
  - `__table_args__ = (CheckConstraint("auth_version >= 1", name="chk_admin_users_auth_version_positive"),)` (using explicit `text` / `CheckConstraint` imports).
- **Go DTO Isolation (`$WT/go-backend/internal/adminstore/client.go`)**:
  - `UserItem` adds `AuthVersion int64 ` + "`json:"-"`" + ` so `auth_version` is never serialized into external `UserItem` JSON projections (preserving `identityUserGolden` and `TestIdentity040DTOGolden` byte-for-byte).

### 2.2 Reversible Migration & Guard Compliance (`backend/admin/migrate_add_auth_version.py`)
1. **CLI & Safety**: Follows `migrate_add_login_count.py` / `migrate_job_worker_lease.py` conventions: `--action migrate|rollback` (default `migrate`), `--dry-run`, `_safe_db_url` credential masking, explicit dialect gate `dialect in {"postgresql", "sqlite"}`.
2. **Migrate Action (Idempotent)**:
   - **PostgreSQL**:
     - If `admin_users.auth_version` absent: `ALTER TABLE admin_users ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1`.
     - Always normalize any NULL / `< 1` rows (`UPDATE admin_users SET auth_version = 1 WHERE auth_version IS NULL OR auth_version < 1`).
     - Ensure `chk_admin_users_auth_version_positive` exists via `pg_constraint`; if missing, `ALTER TABLE admin_users ADD CONSTRAINT chk_admin_users_auth_version_positive CHECK (auth_version >= 1)`.
   - **SQLite**:
     - If `admin_users.auth_version` absent: `ALTER TABLE admin_users ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1 CHECK (auth_version >= 1)` (verified compatible with SQLite 3.45.1 `DROP COLUMN`).
     - Normalize `UPDATE admin_users SET auth_version = 1 WHERE auth_version IS NULL OR auth_version < 1`.
3. **Rollback Action (Idempotent)**:
   - **PostgreSQL**: Drop `chk_admin_users_auth_version_positive` first if present (`ALTER TABLE admin_users DROP CONSTRAINT IF EXISTS chk_admin_users_auth_version_positive`), then if `auth_version` column exists execute `ALTER TABLE admin_users DROP COLUMN auth_version`.
   - **SQLite**: If `auth_version` column exists execute `ALTER TABLE admin_users DROP COLUMN auth_version` (succeeds because no secondary index or table-level multi-column constraint references `auth_version`).
4. **Paired Unit Test & Guard Compliance**:
   - Add `backend/tests/check_migrate_add_auth_version_rollback_unit.py` and register `SmokeCase("migrate_add_auth_version", "check_migrate_add_auth_version_rollback_unit.py", 120)` in `backend/tests/run_migration_rollback_smoke.py`.
   - Must satisfy `backend/tests/check_migration_cleanup_guards.py` and `run_unified_boundary_guards.py`: use `ADMIN_DATABASE_URL` (never bare `DATABASE_URL`), `GRAPHINSIGHT_BACKEND_ENV_FILE` pointing into `tempfile.TemporaryDirectory`, explicit `sqlite:///{db_path}`, UTF-8 `reconfigure` if printing non-ASCII, and explicit `env=` + `PYTHONUTF8="1"` on all `subprocess.run` calls.

---

## 3. Atomic Mutation-to-Version Matrix & Strict Lock Ordering

### 3.1 Transaction & Anti-Deadlock Lock Hierarchy
1. Every security-relevant RBAC/user/profile/auth mutation executes inside **one PostgreSQL transaction** (`BeginTx`).
2. **Global Lock Order**: Transactions MUST acquire row locks on `admin_users` (`SELECT ... FOR UPDATE`) **BEFORE** reading/inserting/updating/deleting `admin_user_role_bindings` or mutating `admin_users`.
3. **Multi-Row Ascending Lock Order**: Whenever a mutation touches multiple `admin_users` rows (`BatchUpdateUserStatus`, `BatchDeleteUsers`, `BatchResetUserPasswords`), `normalizeUserIDList` deduplicates positive IDs and sorts them in **strict ascending `admin_users.id` order**, filters out self IDs (`OperatorID`), and acquires `FOR UPDATE` locks in **ascending `id` order** (eliminating ABBA deadlocks under concurrent interleaved batches e.g. `[9,7,8]` vs `[7,9,8]`).
4. **Audit Trail**: Whenever `auth_version` is bumped, the bumped integer `auth_version` MUST be recorded in the corresponding `admin_logs.details` JSON in the **same transaction** (`"auth_version": newVersion`, or `"auth_versions"` map for batch operations).

### 3.2 Complete 14-Operation Mutation Matrix

| Operation (`adminstore`) | Lock Order & Atomicity Rule | `auth_version` Bump Rule | Audit (`admin_logs.details`) & Edge Semantics |
|---|---|---|---|
| `CreateRbacBinding` (`rbac_bindings.go`) | Lock `SELECT username, email FROM admin_users WHERE id = $1 FOR UPDATE` **first** (`ErrRbacUserNotFound` if missing) -> resolve role (`ErrRbacRoleNotFound`) -> `findRbacBinding`. | **No bump** if existing duplicate binding found (idempotent no-op commit). **Bump `+1`** (`UPDATE admin_users SET auth_version = auth_version + 1, updated_at = NOW() WHERE id = $1 RETURNING auth_version`) iff new row inserted into `admin_user_role_bindings`. | `"auth_version": newVersion` added to `rbac_binding_create` audit details on new insert. |
| `DeleteRbacBinding` (`rbac_bindings.go`) | Step 1: look up `user_id` of binding (`SELECT user_id FROM admin_user_role_bindings WHERE id = $1`, `ErrRbacBindingNotFound` if absent). Step 2: lock `SELECT id FROM admin_users WHERE id = $1 FOR UPDATE` **before** deleting binding. Step 3: `DELETE FROM admin_user_role_bindings WHERE id = $1 RETURNING ...` — if concurrent tx already deleted the row (`sql.ErrNoRows`), return `ErrRbacBindingNotFound` and rollback (no spurious bump). | **Bump `+1`** iff `DELETE ... RETURNING` actually removed 1 row. | `"auth_version": newVersion` added to `rbac_binding_delete` audit details. |
| `UpdateUser` (`users.go`) | Lock `SELECT email, is_active FROM admin_users WHERE id = $1 FOR UPDATE` **first** (`ErrUserNotFound` if missing) -> optional email uniqueness check (`ErrUserConflict`) -> `UPDATE admin_users ... RETURNING ...`. | **Bump `+1` iff** `($7 IS NOT NULL AND $7 IS DISTINCT FROM current.is_active)` **OR** `($2 IS NOT NULL AND $2 IS DISTINCT FROM current.email)`. Updating only `full_name`, `phone`, `department`, `avatar`, or setting identical `email`/`is_active` **MUST NOT** bump `auth_version`. | Include `"auth_version": user.AuthVersion` in `user_update` audit details when bumped. |
| `ToggleUserStatus` (`users.go`) | Self-check (`ErrUserSelfOperation`), then lock `SELECT id FROM admin_users WHERE id = $1 FOR UPDATE` -> `UPDATE admin_users SET is_active = NOT is_active, auth_version = auth_version + 1, updated_at = NOW() WHERE id = $1 RETURNING ..., auth_version`. | **Always bump `+1`**. | `"auth_version": user.AuthVersion` in `user_toggle_status` details. |
| `DeleteUser` (`users.go`) | Self-check (`ErrUserSelfOperation`), lock `SELECT id FROM admin_users WHERE id = $1 FOR UPDATE` -> if `SoftDelete`: `UPDATE admin_users SET is_active = false, auth_version = auth_version + 1, updated_at = NOW() WHERE id = $1 RETURNING auth_version`; if hard delete: `DELETE FROM admin_users WHERE id = $1 RETURNING id`. | **Bump `+1`** on `SoftDelete == true`. Hard delete removes the row entirely (rejected on all subsequent lookups). | On soft delete, include `"auth_version": newVersion` in `user_delete` details. |
| `ResetUserPassword` (`users.go`) | Lock `SELECT id FROM admin_users WHERE id = $1 FOR UPDATE` -> `UPDATE admin_users SET password_hash = $2, auth_version = auth_version + 1, updated_at = NOW() WHERE id = $1 RETURNING username, auth_version`. | **Always bump `+1`**. | `"auth_version": newVersion` in `user_reset_password` details. |
| `BatchUpdateUserStatus` (`users.go`) | `normalizeUserIDList` sorts `ids` ascending; separate self ID (`SkippedSelfIDs`). Acquire row locks in strict ascending `id` order (`FOR UPDATE`) -> update matching rows (`is_active = $2, updated_at = NOW(), auth_version = CASE WHEN is_active IS DISTINCT FROM $2 THEN auth_version + 1 ELSE auth_version END`). | **Bump `+1` per row iff** `is_active IS DISTINCT FROM $2` (`UpdatedIDs` / `NotFoundIDs` / `SkippedSelfIDs` preserve sorted ascending ID compatibility). | Include `"auth_versions": map[string]int64` (for bumped rows) in `user_batch_status` details. |
| `BatchDeleteUsers` (`users.go`) | Sorted ascending non-self `ids`; lock target `admin_users` rows in **ascending `id` order** `FOR UPDATE` -> if `SoftDelete`: set `is_active = false, auth_version = auth_version + 1`; else hard-delete row -> preserve ascending `DeletedIDs` / `NotFoundIDs` / `SkippedSelfIDs`. | **Bump `+1`** per matched row when `SoftDelete == true`. | Include `"auth_versions"` map when `SoftDelete == true` in `user_batch_delete` details. |
| `BatchResetUserPasswords` (`users.go`) | Sorted ascending non-self `ids`; lock target `admin_users` rows in **ascending `id` order** `FOR UPDATE` -> update `password_hash = $2, auth_version = auth_version + 1, updated_at = NOW()`. | **Always bump `+1`** per matched row. | Include `"auth_versions"` map in `user_batch_reset_password` details. |
| `LogoutAdminUser` (`users.go`) | Inside tx, lock active user `FOR UPDATE` **first** (`WHERE (email = $1 OR username = $1) AND is_active = TRUE ORDER BY id ASC LIMIT 1` -> `authz.ErrUnauthorized` if missing/inactive). Validate caller's `AuthVersionCheck`: if mismatched `uid`/`av` or missing required `av`, return `authz.ErrTokenRevoked` and rollback **without bumping `auth_version`**. Otherwise bump `auth_version = auth_version + 1`. | **Bump `+1` iff** caller passes identity + `AuthVersionCheck` validation. Revoked callers MUST NOT advance `auth_version`. | `"auth_version": newVersion` in `logout` audit details; closes `AUTH_GENERATION_CONTRACT.md` §A1 gap so logout immediately invalidates the old bearer token server-side. |
| `ChangeProfilePasswordBySubject` (`users.go`) | Inside tx, lock active user `FOR UPDATE` **first** (`ErrUnauthorized` if missing/inactive). Validate caller's `AuthVersionCheck` **BEFORE** `bcrypt.CompareHashAndPassword` -> if stale/mismatched, return `authz.ErrTokenRevoked` immediately (prevents password-oracle probing on revoked tokens). Verify old password (`ErrUserPasswordMismatch`), then update `password_hash` + bump `auth_version = auth_version + 1`. | **Bump `+1` iff** auth version check + old password check succeed. | `"auth_version": newVersion` in `profile_change_password` details. |
| `UpdateProfileBySubject` (`users.go`) | Inside tx, lock active user `FOR UPDATE` **first** (`ErrUnauthorized` if missing/inactive). Validate caller's `AuthVersionCheck` -> `authz.ErrTokenRevoked` on mismatch. Check email uniqueness (`ErrUserConflict`), update fields, and bump `auth_version + 1` **iff** `$2 IS NOT NULL AND $2 IS DISTINCT FROM current.email`. | **Bump `+1` iff** `email` actually changed (`full_name`/`phone`/`avatar`/`preferred_home_path` alone do NOT bump). | `"auth_version": user.AuthVersion` in `profile_update` details when bumped. |
| `LoginAdminUser` (`users.go`) | Scans `auth_version` into `UserItem.AuthVersion`. Updates `last_login`, `last_login_ip`, `login_count`. | **No bump**. | Preserves existing login audit semantics. |
| `CreateUser` & `RegisterAdminUser` (`users.go`) | Insert into `admin_users` using `auth_version` default `1` and scan `auth_version` into `UserItem.AuthVersion` via `RETURNING`. | Initial **`auth_version = 1`**. | Existing `user_create` / `register` audit semantics preserved. |

*Note on `scanUserItem` consistency*: Every `SELECT ... FROM admin_users` / `UPDATE admin_users ... RETURNING ...` feeding `scanUserItem` or `scanLoginUserItem` (`client.go::ListUsers`, `client.go::GetActiveUserBySubject`, `users.go::LoginAdminUser`, `RegisterAdminUser`, `CreateUser`, `UpdateUser`, `ToggleUserStatus`, `UpdateProfileBySubject`) MUST project `auth_version` consistently.

---

## 4. JWT Claims, Strict Decoder & Enforcement Matrix

### 4.1 Token Issuance (`go-backend/internal/httpserver/admin_jwt.go` & `admin_auth_native.go`)
- Add `issueAdminJWTWithAuthVersion(subject string, userID int64, authVersion int64, secret string, expiresAt time.Time) (string, error)`:
  - Validates `strings.TrimSpace(subject) != ""`, `userID >= 1`, `authVersion >= 1`.
  - Emits HS256 JWT payload `{"sub": subject, "uid": userID, "av": authVersion, "exp": expiresAt.Unix()}`.
- Preserve `issueAdminJWT(subject, secret, expiresAt)` (`sub`, `exp`) and `buildAdminAuthLoginNativeHandlerWithSigner(..., signer func(string, string, time.Time) (string, error))` unchanged for `040.01` tests.
- Production `buildAdminAuthLoginNativeHandler`:
  - When `user.ID > 0 && user.AuthVersion >= 1`: signs via `issueAdminJWTWithAuthVersion(user.Email, int64(user.ID), user.AuthVersion, cfg.AdminSecretKey, expiresAt)`.
  - When `user.AuthVersion <= 0` (e.g., legacy `040.01` `fakeAdminUserStore` in unit tests):
    - If `cfg.AuthVersionEnforce == true`: **fail closed** HTTP `503` `TOKEN_ISSUE_FAILED` (never mint unversioned JWT under active enforcement).
    - If `cfg.AuthVersionEnforce == false`: fallback to `issueAdminJWT(user.Email, cfg.AdminSecretKey, expiresAt)` (keeps `TestIdentity040DefaultSigner` green).

### 4.2 Strict JWT Claims Verification (`adminJWTVerifier.verify`)
`adminJWTClaims` expands to `Subject string`, `ExpiresAt time.Time`, `UID int64`, `HasUID bool`, `AuthVersion int64`, `HasAuthVersion bool`.
Payload decoding MUST use `dec := json.NewDecoder(bytes.NewReader(payloadBytes)); dec.UseNumber()` and `json.RawMessage` inspection for `"uid"` and `"av"`:
- If `"av"` is present in JSON (including `null`, `"1"`, `true`, `1.5`, `1.0`, `1e2`, `0`, `-1`), the trimmed raw token MUST consist strictly of ASCII digits `'0'..'9'`, parse via `strconv.ParseInt(..., 10, 64)`, and satisfy `>= 1`. Otherwise return `errAdminJWTInvalid` (`401 INVALID_TOKEN`).
- Same strict positive base-10 integer rule applies whenever `"uid"` is present in JSON.
- Existing `sub` non-empty and `exp > now()` (`errAdminJWTExpired`) checks remain unchanged.

### 4.3 Configuration Flag (`go-backend/internal/config/config.go`)
- Add `AuthVersionEnforce bool` to `config.Config`.
- `config.Load()` sets `AuthVersionEnforce: envBoolOrDefault("AUTH_VERSION_ENFORCE", true)`.
- Zero-value `config.Config{}` leaves `AuthVersionEnforce == false` so existing unit tests using zero-value `config.Config` + `fakeAdminUserStore` + `issueAdminJWT` continue passing unmodified.
- **Mode Boundary**: `RBAC_AUTHZ_MODE=go_db` is required for DB-backed revocation enforcement (`local_jwt_soft` is non-authoritative local dev mode only).

### 4.4 Canonical Enforcement & Error Code Precedence

`adminstore.AuthVersionCheck`: `{Enforce bool, HasUID bool, UID int64, HasAuthVersion bool, AuthVersion int64}`.

| Condition (Evaluated in Order) | General Auth/RBAC/KB Routes (`guard`, `/auth/*`, `/profile*`, `/api/knowledge-bases`) | `/api/v1/admin/config/retrieval/mode` (V2 §5.2 Closed Enum Exception) |
|---|---|---|
| 1. Missing/malformed `Authorization: Bearer` header | `401` + `WWW-Authenticate: Bearer` + `UNAUTHORIZED` | `401` + `WWW-Authenticate: Bearer` + `UNAUTHORIZED` |
| 2. Invalid JWT signature / header / `sub` / malformed `uid` or `av` | `401` + `WWW-Authenticate: Bearer` + `INVALID_TOKEN` | `401` + `WWW-Authenticate: Bearer` + `INVALID_TOKEN` |
| 3. Expired JWT (`exp <= now`) | `401` + `TOKEN_EXPIRED` (`guard`, `/knowledge-bases`) or `INVALID_TOKEN` on `adminJWTSubjectFromRequest` routes (`/auth/me`, `/auth/profile`, `/profile*`, `/auth/logout`, `/auth/change-password`, `/auth/authorize` — preserving `TestIdentity040ProfileAliases`) | `401` + `WWW-Authenticate: Bearer` + `TOKEN_EXPIRED` |
| 4. Structurally valid JWT **omits `av`** while `AuthVersionEnforce == true` | `401` + `WWW-Authenticate: Bearer` + `TOKEN_REVOKED` (short-circuits before store fallback) | `401` + `WWW-Authenticate: Bearer` + `INVALID_TOKEN` |
| 5. Nil store / DB error / missing `auth_version` column / DB `auth_version < 1` (when `AuthVersionEnforce == true` **OR** `claims.HasAuthVersion == true`) | `503` fail closed (`AUTHZ_UNAVAILABLE` on guard/`/authorize`/`/knowledge-bases`; `ADMIN_STORE_UNAVAILABLE` on `/auth/*` & `/profile*`; **NEVER** falls back to `RBACEnforceBusinessAPI=false` soft-allow) | `503 AUTHZ_POLICY_UNAVAILABLE` |
| 6. DB user missing OR `is_active == false` | `401` + `WWW-Authenticate: Bearer` + `INVALID_TOKEN` (note: `/profile` mutation/password handlers return `401 UNAUTHORIZED` via `writeAdminProfileMutationResult`/`writeAdminProfilePasswordResult` on `authz.ErrUnauthorized`) | `401` + `WWW-Authenticate: Bearer` + `INVALID_TOKEN` |
| 7. Active DB user found, `(claims.HasAuthVersion \|\| check.Enforce)` and (`db.auth_version != claims.AuthVersion` **OR** (`claims.HasUID && db.id != claims.UID`)) | `401` + `WWW-Authenticate: Bearer` + `TOKEN_REVOKED` (`authz.ErrTokenRevoked` — **NEVER** falls back to soft-allow even if `RBACEnforceBusinessAPI=false`) | `401` + `WWW-Authenticate: Bearer` + `INVALID_TOKEN` |
| 8. Token lacks `av` while `AuthVersionEnforce == false` | Legacy compat path (verifies active user in DB in `go_db`; supports `040.01` unit mocks) | Legacy compat only when `AuthVersionEnforce == false` |

---

## 5. Consistent Snapshot & Full Go Route Coverage

### 5.1 Single-Transaction `REPEATABLE READ READ ONLY` Authz Readers (`adminstore`)
To prevent time-of-check to time-of-use (TOCTOU) races between reading `admin_users.auth_version` and reading RBAC bindings/KB parent scopes:
1. **`CheckPermissionWithAuthVersion(ctx, subject, permission, scope, check AuthVersionCheck) (authz.CheckResult, error)`**:
   - When `permission == ""`: MUST STILL validate caller identity + `AuthVersionCheck` against DB when `check.Enforce || check.HasAuthVersion` (never short-circuit `"permission_not_required"` past revocation!).
   - Opens one `REPEATABLE READ READ ONLY` transaction (`BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})`).
   - Queries `SELECT id, username, email, is_active, auth_version FROM admin_users WHERE email = $1 OR username = $1 ORDER BY id ASC LIMIT 1` inside that transaction:
     - `sql.ErrNoRows` or `!active` -> returns `authz.ErrUnauthorized`.
     - `auth_version < 1` -> returns internal error (`503`).
     - `(check.Enforce || check.HasAuthVersion)` and (`auth_version != check.AuthVersion` or (`check.HasUID && id != check.UID`)) -> returns `authz.ErrTokenRevoked`.
   - If `!c.rbacEnabled` -> commits read-only tx and returns `Allowed: true, Reason: "rbac_disabled"` (only after passing `AuthVersionCheck`!).
   - Queries `admin_permissions JOIN admin_role_permissions JOIN admin_roles JOIN admin_user_role_bindings` inside the **same** `REPEATABLE READ READ ONLY` transaction, commits, and evaluates `evaluatePermissionBindings(...)`.
   - Existing `CheckPermission(ctx, subject, permission, scope)` delegates to `CheckPermissionWithAuthVersion(..., AuthVersionCheck{})` (compat when unversioned).

2. **`AuthorizedKBIDsWithAuthVersion(ctx, subject, check AuthVersionCheck, permissions ...string) ([]string, bool, error)`**:
   - Opens one `REPEATABLE READ READ ONLY` transaction verifying `admin_users (id, is_active, auth_version)` against `check`, then queries `admin_user_role_bindings` + `knowledge_bases` parent scopes in the **same** snapshot before committing.
   - `AuthorizedKBIDs` delegates with `AuthVersionCheck{}`.

3. **`AuthorizeGlobalConfigWithAuthVersion(ctx, subject, perm, scopeValid, check AuthVersionCheck) ConfigGlobalAuthzResult`** (`config_global_authz.go`):
   - Extends `evaluateGlobalConfigAuthzWithVerifier` inside the **existing** `REPEATABLE READ READ ONLY` `s.tx` (preserving `config_offline_reader.go` and `config_authz_facts.go` 100% unmodified):
     - S0 (`beginConfigOfflineIdentity`) opens `s.tx` and locks snapshot on unique active `admin_users`.
     - After `scopeValid()` and `verifyPGAuthzCatalogInTx`, when `check.Enforce || check.HasAuthVersion`:
       - Verify inside `s.tx` that `admin_users.auth_version` column exists in `public.admin_users` (`attnotnull = true`, `atttypid = 'bigint'::regtype` / `'int8'::regtype`), else `s.abort()` -> `ConfigGlobalAuthzUnavailable` (`503`).
       - Query `SELECT id, auth_version FROM public.admin_users WHERE id = $1 AND is_active = TRUE` inside the **same `s.tx`**; if `sql.ErrNoRows`, `auth_version < 1`, `(check.HasUID && id != check.UID)`, or `auth_version != check.AuthVersion`, call `s.abort()` and return `ConfigGlobalAuthzIdentityRejected` (mapped by `retrieval_mode_http.go` to `401 INVALID_TOKEN` per V2 §5.2).
     - Then `s.readRelations()` reads RBAC tables and commits the **same** `s.tx`.

### 5.2 Optional Versioned Store Interfaces (Preserving Legacy Mock Tests)
All HTTP routes use optional versioned Go interfaces via type assertion so existing `040.01` tests using `fakeAdminUserStore`, `fakeRbacBindingStore`, etc. with zero-value `config.Config{}` and `issueAdminJWT` continue compiling and passing unmodified:
- `adminPermissionAuthVersionStore`: `CheckPermissionWithAuthVersion(...)`
- `adminProfileAuthVersionStore`: `GetActiveUserWithAuthVersion(...)`, `UpdateProfileBySubjectWithAuthVersion(...)`, `ChangeProfilePasswordBySubjectWithAuthVersion(...)`
- `adminProfileStatsAuthVersionStore`: `GetProfileStatsWithAuthVersion(...)`
- `adminAuthVersionStore`: `LogoutAdminUserWithAuthVersion(...)`, `ChangeProfilePasswordBySubjectWithAuthVersion(...)`, `CheckPermissionWithAuthVersion(...)`
- `workspaceKBAuthVersionStore`: `AuthorizedKBIDsWithAuthVersion(...)`
- `retrievalModeAuthzVersionStore`: `AuthorizeGlobalConfigWithAuthVersion(...)`

Whenever `cfg.AuthVersionEnforce == true` OR `claims.HasAuthVersion == true`:
- Nil store OR store lacking the corresponding `*WithAuthVersion` interface MUST fail closed with `503` (never degrade to legacy unversioned store calls!).
- Only when `!cfg.AuthVersionEnforce && !claims.HasAuthVersion` may a handler fall back to the legacy unversioned interface.

### 5.3 Complete Enumeration of Authenticated Go HTTP Surfaces

| Route Pattern(s) | Handler / Guard (`httpserver`) | Auth Version Verification Mechanism |
|---|---|---|
| `/api/v1/admin/auth/login`, `/api/v1/admin/auth/register` | `admin_auth_native.go` | Unauthenticated credential endpoints; `login` populates `UserItem.AuthVersion` and issues `uid`+`av` JWT; `register` creates initial row at `auth_version=1`. |
| `/api/v1/admin/auth/logout` | `buildAdminAuthLogoutNativeHandler` | Validates JWT (`adminJWTClaimsFromRequest`), checks `AuthVersionEnforce`/`HasAuthVersion`, calls `LogoutAdminUserWithAuthVersion` (verifies & bumps `+1` atomically; revoked returns `401 TOKEN_REVOKED` without bump). |
| `/api/v1/admin/auth/profile`, `/api/v1/admin/auth/me` | `buildAdminProfileReadNativeHandlerWithConfig` | Validates JWT (preserving expired -> `INVALID_TOKEN` for `TestIdentity040ProfileAliases`), verifies `uid`+`av` via `GetActiveUserWithAuthVersion` (`401 TOKEN_REVOKED` on stale `av`/`uid` or enforced missing `av`). |
| `/api/v1/admin/auth/change-password` | `buildAdminAuthChangePasswordNativeHandler` | Validates JWT, calls `ChangeProfilePasswordBySubjectWithAuthVersion` (verifies `uid`+`av` inside tx BEFORE old password check, bumps `+1` on success). |
| `/api/v1/admin/auth/authorize` | `buildAdminAuthAuthorizeNativeHandler` | Validates JWT, checks `AuthVersionCheck`, calls `CheckPermissionWithAuthVersion` (`401 TOKEN_REVOKED` on mismatch). |
| `/api/v1/admin/profile`, `/api/v1/admin/profile/`, `/api/v1/admin/profile/stats`, `/api/v1/admin/profile/password` | `buildAdminProfileHandler` (`handlers.go`) | Validates JWT with `cfg`, checks `uid`+`av` in `GetActiveUserWithAuthVersion`, `GetProfileStatsWithAuthVersion`, `UpdateProfileBySubjectWithAuthVersion`, `ChangeProfilePasswordBySubjectWithAuthVersion`. |
| `/api/v1/admin/config/retrieval/mode` | `buildRetrievalModeNativeHandler` (`retrieval_mode_http.go`) | Preserves `RetrievalModeTraceGuard` + S0 JWT check; calls `AuthorizeGlobalConfigWithAuthVersion` in same RR `READ ONLY` tx (`401 INVALID_TOKEN` on revoked/missing `av` per V2 §5.2; `503 AUTHZ_POLICY_UNAVAILABLE` if store/schema missing). |
| All `guard.wrap` / `guard.allowRequestWithScope` routes: `/api/query`, `/api/graph/schema`, `/api/expand`, `/api/node/`, `/api/docqa`, `/api/docqa/deep-research`, `/api/docqa/health`, `/api/nl2cypher`, `/api/nl2cypher/status`, `/api/graph/build`, `/api/documents`, `/api/documents/deleted`, `/api/documents/`, `/api/documents/upload`, `/api/monitor/orchestrator`, `/api/v1/admin/monitor/{stats,health,performance,metrics/unified,qa,slo,log-severity,alerts/check}`, `/api/v1/admin/jobs*`, `/api/v1/admin/knowledge-bases*`, `/api/v1/admin/qa-traces*`, `/api/v1/admin/qa/retrieval-diagnostics`, `/api/v1/admin/config*` (except `retrieval/mode`), `/api/v1/admin/logs*`, `/api/v1/admin/rbac/*`, `/api/v1/admin/users*` | `businessPermissionGuard` (`authz_middleware.go`) | In `allowGoDBRequest`, verifies `adminJWTVerifier` + `AuthVersionCheck`, calls `CheckPermissionWithAuthVersion`. Stores `authVersionCheck` in request context (optional) so stage-2 `checkPermissionWithScope` re-verifies scoped RBAC + `auth_version` when present while preserving `m4r1_*` synthetic-header unit tests when absent. `TOKEN_REVOKED` and `INVALID_TOKEN` NEVER fall back to soft-allow. |
| `/api/knowledge-bases` | `buildWorkspaceKnowledgeBasesHandler` (`knowledge_bases_business.go`) | Verifies JWT + `AuthVersionCheck` and calls `AuthorizedKBIDsWithAuthVersion` in one RR `READ ONLY` tx (`401 TOKEN_REVOKED` on mismatch or enforced missing `av`). |
| Explicitly unauthenticated routes (by design) | `handlers.go` | `/`, `/health`, `/api/v1/admin/monitor/health/simple`, `/api/nl2cypher/examples`, `/api/media/*`, unknown-route 404 stubs. |

---

## 6. Preserved Invariants & Compatibility Guarantees

1. **Zero Modification to Frozen Stage 0/1/040 Files** (byte counts and SHA-256 hashes MUST stay 100% identical):

| Preserved File | Bytes | Required SHA-256 |
|---|---:|---|
| `$WT/go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` |
| `$WT/go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` |
| `$WT/go-backend/internal/adminstore/retrieval_mode_cas.go` | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` |
| `$WT/go-backend/internal/httpserver/retrieval_mode_input.go` | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` |
| `$WT/go-backend/internal/adminstore/client_test.go` | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` |
| `$WT/frontend/tests/identity-client-offline.test.cjs` | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` |

2. **Wire & Contract Compatibility**:
   - `UserItem` JSON wire serialization (`TestIdentity040DTOGolden` / `identityUserGolden`) stays byte-for-byte identical (`AuthVersion` tagged `json:"-"`).
   - `buildAdminAuthLoginNativeHandlerWithSigner` and `issueAdminJWT` remain intact for `040.01` signer/timing contract tests (`TestIdentity040LoginInput`, `TestIdentity040LoginErrorsAndRecovery`).
   - `adminJWTSubjectFromRequest` expired-JWT mapping (`401 INVALID_TOKEN`) on `/api/v1/admin/auth/me`, `/api/v1/admin/auth/profile`, `/api/v1/admin/profile` stays intact (`TestIdentity040ProfileAliases`).
   - `/api/v1/admin/config/retrieval/mode` maintains V2 §5.2 closed error_code enum (`UNAUTHORIZED`, `TOKEN_EXPIRED`, `INVALID_TOKEN`, `INVALID_SCOPE`, `PERMISSION_DENIED`, `AUTHZ_POLICY_UNAVAILABLE`).
   - `buildConfigWhere` and `TestBuildConfigWhere` remain untouched.

---

## 7. Migration, Rollback & Explicit Out-of-Scope Boundaries

### 7.1 Pre-Cutover vs Post-Cutover Rollback Boundary
- **Pre-Cutover (Column Unused / `AUTH_VERSION_ENFORCE=false`)**: Rolling back via `backend/admin/migrate_add_auth_version.py --action rollback` cleanly drops `chk_admin_users_auth_version_positive` (PG) and `admin_users.auth_version` (PG & SQLite) with zero disruption to `040.01` compatibility.
- **Post-Cutover (After Enforced `auth_version` Revocations Have Occurred)**:
  - Disabling `AUTH_VERSION_ENFORCE=false` or running `--action rollback` on a live enforced deployment would drop DB-side revocation checks and allow previously revoked (not-yet-expired) JWTs to be accepted again.
  - Therefore, **any post-cutover downgrade/rollback MUST first rotate `ADMIN_SECRET_KEY`** (invalidating all outstanding signed JWTs globally) or drain/invalidate active sessions before setting `AUTH_VERSION_ENFORCE=false` or dropping `auth_version`.

### 7.2 Explicitly Out-of-Scope / `NOT_PROVED` Boundaries
- **`GI-WO-040.03` (`N-040.03`)**: Worker/executor `T_auth` delegation leases, service-to-service `permit`/pin cutoff, and Python internal identity enforcement are NOT implemented by `GI-WO-040.02`.
- **`GI-WO-060.05` (`F-A02`)**: Mid-flight SSE/streaming generation cancellation and `AUTHORIZATION_REVOKED` stream termination require `GI-WO-040.03` / `G1` lifecycle tables and are NOT proved here.
- **`F-A04-04` / Network Isolation**: Python internal service network isolation, Neo4j, Milvus, shared dev containers, and §7.3 formal production deployment closure remain `NOT_PROVED` and `NOT_ACCEPTED`.
- **Frontend UI Redesign**: Existing `040.01` `adminSession.ts` / `axios` interceptors already clear local session on `401` responses; no `RbacPage`/`UsersPage`/`ProfilePage` UI feature changes are part of `GI-WO-040.02`.

---

## 8. Verification & Acceptance Oracle Matrix (For Steps 4B & 4C)

Implementation (`4B`) and Independent QA + Non-Author Review (`4C`) MUST produce recorded command/exit/hash evidence for ALL rows below:

| Oracle ID | Layer / Environment | Required Assertion |
|---|---|---|
| `OV-01` | Python Migration Unit (`SQLite` + `run_migration_rollback_smoke.py`) | `check_migrate_add_auth_version_rollback_unit.py` verifies `--dry-run`, `migrate` (adds `auth_version BIGINT NOT NULL DEFAULT 1`, normalizes NULL/`<1`, idempotent re-run), and `rollback` (drops `auth_version`, leaves exact baseline columns); `run_unified_boundary_guards.py` exits `0`. |
| `OV-02` | Disposable PG Migration + Constraint Check | `migrate_add_auth_version.py --action migrate` against disposable PG16 creates `auth_version BIGINT NOT NULL DEFAULT 1` + `chk_admin_users_auth_version_positive` (`INSERT ... VALUES (..., 0)` fails check constraint), re-run is idempotent, `--action rollback` removes constraint + column cleanly. |
| `OV-03` | Go Offline Unit (`auth_version_http_test.go` + `go test -v -race -count=1 ./...`) | Strict JWT decoder rejects `av` as float (`1.5`, `1.0`), exp (`1e2`), string (`"1"`), bool, null, `0`, `-1`; rejects missing `av` under `AuthVersionEnforce=true` (`401 TOKEN_REVOKED`, or `401 INVALID_TOKEN` on `retrieval/mode`); nil/failing store fails closed `503` (never soft-allows); `RBACEnforceBusinessAPI=false` does NOT soft-allow `TOKEN_REVOKED`; all existing `040.01` + `070.01` tests stay `0` failures. |
| `OV-04` | Frontend Offline Regressions (`Node 22.22.2`) | `identity-client-offline.test.cjs` (`11/11`) and `retrieval-mode-cas-offline.test.cjs` (`5/5`) exit `0`; untouched `identity-client-offline.test.cjs` SHA-256 preserved. |
| `OV-05` | Disposable PG L2-01: RBAC Create/Delete vs Request | `CreateRbacBinding` (new insert -> bumps `+1`; duplicate -> idempotent no-bump) & `DeleteRbacBinding` (bumps `+1`; concurrent second delete -> `ErrRbacBindingNotFound`, no spurious bump). Stale `av` rejected `401 TOKEN_REVOKED` across `guard` routes and `/api/knowledge-bases`. |
| `OV-06` | Disposable PG L2-02: `UpdateUser` Selective Bump | Updating `full_name`/`phone`/`department`/`avatar` keeps `auth_version` unchanged (old JWT stays valid); changing `email` OR `is_active` bumps `auth_version + 1` in same tx and immediately invalidates old JWT. |
| `OV-07` | Disposable PG L2-03: `ToggleUserStatus` & Re-Enable Cutoff | Disabling user bumps `auth_version` and rejects old JWT (`401 INVALID_TOKEN`); re-enabling user bumps `auth_version` again and STILL rejects pre-disable JWT (`401 TOKEN_REVOKED`). |
| `OV-08` | Disposable PG L2-04: Self-Service (`Logout`, `ChangePassword`, `UpdateProfile`) | Valid token `/auth/logout` bumps `+1` and rejects reuse (`401 TOKEN_REVOKED`), while revoked caller on `/auth/logout` fails `401 TOKEN_REVOKED` WITHOUT bumping `auth_version`; `/auth/change-password` and `/profile/password` check `auth_version` BEFORE `bcrypt` (revoked + wrong/right old pw both return `401 TOKEN_REVOKED`); `/profile` email change bumps `+1`, non-email profile edits do not. |
| `OV-09` | Disposable PG L2-05: Admin `ResetPassword` & `DeleteUser` | `ResetUserPassword` bumps `+1` (old JWT -> `401 TOKEN_REVOKED`); soft `DeleteUser` bumps `+1` + `is_active=false`; hard `DeleteUser` deletes row (`401 INVALID_TOKEN`). |
| `OV-10` | Disposable PG L2-06: Batch Ops & Concurrent Ascending Lock Deadlock Stress | Concurrent `BatchUpdateUserStatus` (`[9,7,8]` vs `[7,9,8]`), `BatchDeleteUsers`, and `BatchResetUserPasswords` complete with `0` PostgreSQL deadlocks (`40P01`), selective bump on `is_active IS DISTINCT FROM`, sorted output IDs preserved, and `auth_version` audit trail verified. |
| `OV-11` | Disposable PG L2-07: `retrieval/mode` & `config_global_authz` | Stale/revoked `av` or missing `av` (under `AuthVersionEnforce=true`) on `GET|PUT /api/v1/admin/config/retrieval/mode` fails inside the single `REPEATABLE READ READ ONLY` tx with `401 INVALID_TOKEN` + `WWW-Authenticate: Bearer` (V2 §5.2 preserved) and `0` CAS DB mutations; missing `auth_version` column fails closed `503 AUTHZ_POLICY_UNAVAILABLE`. |
| `OV-12` | Disposable PG L2-08: Unversioned Legacy Token Cutoff & Audit Proof | Legacy HS256 JWT without `av` fails `401 TOKEN_REVOKED` (`401 INVALID_TOKEN` on `retrieval/mode`) when `AUTH_VERSION_ENFORCE=true`; every `auth_version`-bumping mutation writes matching `"auth_version"` / `"auth_versions"` in `admin_logs.details` inside the same transaction. |
