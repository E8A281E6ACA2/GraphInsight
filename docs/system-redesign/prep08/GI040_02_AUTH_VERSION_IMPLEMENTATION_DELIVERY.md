# GI-WO-040.02 Stage 4B Implementation & Verification Delivery

- **Work Order**: `GI-WO-040.02` (`N-040.02`: Transactional `admin_users.auth_version` + Immediate Server-Side Token Revocation)
- **UTC Completion Date**: `2026-11-22`
- **Operator**: `gi_operator` (`antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Authoritative Contract**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md` (SHA-256 `96c0b02cf13c1a8f8a7da39e3c2568d7e79e324406073dc3f692667790ba5006`)
- **Contract Review**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_CONTRACT_REVIEW_20261122.md` (SHA-256 `5d81b136337c9ffa7660fd3670e0d3e45ba1bc683b6e1efea920eb01ed6b7b0f`, Verdict `ACCEPT_GI_WO_040_02_CONTRACT_FOR_STAGE4B_IMPLEMENTATION`)
- **Isolated Implementation Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-02-auth-version` (`$WT4`, detached `HEAD` at base `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, Stage 2/3 `38`-file overlay copied cleanly; `frontend/node_modules` symlinked read-only; Stage 2/3 worktree `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi070-l2-l3` kept untouched at `38` overlay entries)
- **Evidence Manifest**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi040-02-author-evidence-20261122/MANIFEST.json` (SHA-256 `96c11ef49887045001a6c6fc2b8a43c12d0398fa3902c2006524d42a3756b3bc`, `11188` bytes)

---

## 1. Stage 4B Changed & Added Files Inside `$WT4` (21 Files)

| File (relative to `$WT4`) | Stage 4B Action | `git status` | Bytes | Verified SHA-256 |
|---|---|---|---:|---|
| `backend/admin/migrate_add_auth_version.py` | added (new) | `??` | `6311` | `635f3ce09953ca7b96f1e0f38f2f045f429545bd894128a3b92a90d8d96e127a` |
| `backend/admin/models.py` | modified | `M` | `13352` | `939d76d16c24587d411102eb2c7c2172c5e1cff81d24643c80ca4d6004699dca` |
| `backend/tests/check_migrate_add_auth_version_rollback_unit.py` | added (new) | `??` | `6765` | `dbad9520ee70aa77ea7ae5cad3cdb14e5c9f7aa0ea8fb77892ea00dece648956` |
| `backend/tests/run_migration_rollback_smoke.py` | modified | `M` | `2609` | `4c30f6c4e91bb185eccff7c1d1a9e73079a8faa35085703bc0e5e0a99eccef6a` |
| `go-backend/internal/config/config.go` | modified | `M` | `6344` | `8d29e505a8d4cd7bc4ed95bf077c92caa076472ce750ebfd5033625f1617c520` |
| `go-backend/internal/config/config_test.go` | modified | `M` | `2796` | `3ed9a01469b9d6d4aff079f03f506a27d5847417ef39eb9d912590b68b061373` |
| `go-backend/internal/authz/client.go` | modified | `M` | `381` | `31e5e067de998975460f72d392e496bb2c89575c5a1496f85e7ff8f2c2aa5a96` |
| `go-backend/internal/adminstore/client.go` | modified | `M` | `33285` | `6be21a9183704933da575b65756a02b092edf896107b7b2c354afcab27215533` |
| `go-backend/internal/adminstore/users.go` | modified | `M` | `43382` | `d73ad58a37dcd97d80556af5f926c8857eb16afc1fbe9dcbecc2119e40bcb805` |
| `go-backend/internal/adminstore/rbac_bindings.go` | modified | `M` | `10428` | `c1446180861ba08db007caf54f34fc46ca103a483d15abde466617faf51ad93c` |
| `go-backend/internal/adminstore/config_global_authz.go` | modified | `??` | `9748` | `ac7766b55ba61f3f1a61a2225150081f84f9383bb5b78696df5394d6c73190b7` |
| `go-backend/internal/httpserver/admin_jwt.go` | modified | `M` | `6131` | `e5b64422507e39f1d8c678d1954d1d023c213ceee8301129c66a657806e11124` |
| `go-backend/internal/httpserver/admin_auth_native.go` | modified | `M` | `15016` | `a02e3e2fc4db704b23367f562be0f43ff5b3d458ef3c5a68b194e1463de68530` |
| `go-backend/internal/httpserver/authz_middleware.go` | modified | `M` | `14403` | `9927012665a33ced8a55374b2135a153c5476304abfe8b323b46581482d41f75` |
| `go-backend/internal/httpserver/qa_scope.go` | modified | `M` | `11677` | `e95cd259f47af06c3679ec6fa3a4d1b57937d29865cad1a104d888caeaedcb16` |
| `go-backend/internal/httpserver/handlers.go` | modified | `M` | `79383` | `3f7a2ecd6d9985c26f5a454a4d36d147d6070c33b41332e2e61991c0b5d25e00` |
| `go-backend/internal/httpserver/knowledge_bases_business.go` | modified | `M` | `6788` | `52de79d8a95c12ca3b48abc018b38c368565b37754afc412bc52c0a63bc3e8b4` |
| `go-backend/internal/httpserver/retrieval_mode_http.go` | modified | `??` | `12216` | `26a15fdc017e817b102ccdd53715cdc5dd6ab71a9f4bb01bd98e9d2595521de0` |
| `go-backend/internal/httpserver/auth_version_http_test.go` | added (new) | `??` | `20857` | `8efca4ae76ffedadbf2974da23dc47ba8a1a5dcd540e2587ceb4691b1b08e7d5` |
| `go-backend/internal/httpserver/auth_version_l2_pg_test.go` | added (new) | `??` | `34292` | `f1bc052fc058f7b977ab298a6d8b51830cc96eecef40c6b9fceb826198c3e4f0` |
| `go-backend/internal/httpserver/retrieval_mode_l2_pg_test.go` | modified | `??` | `23441` | `29f287d50c0685bf2aa506e35bbc86a47829b42233ccd249236d9d62383b49bf` |

*Key Contract & Advisory Implementation Notes*:
- `ADV-4B-01`: `DeleteRbacBinding` (`rbac_bindings.go`) executes Step 1 MVCC `SELECT user_id FROM admin_user_role_bindings WHERE id = $1`, Step 2 `SELECT id FROM admin_users WHERE id = $1 FOR UPDATE` (`sql.ErrNoRows` -> `ErrRbacBindingNotFound`), Step 3 `DELETE ... RETURNING` (`sql.ErrNoRows` -> `ErrRbacBindingNotFound` with rollback and no bump), then bumps `auth_version + 1` and audits `"auth_version"`.
- `ADV-4B-02`: `BatchUpdateUserStatus`, `BatchDeleteUsers`, and `BatchResetUserPasswords` (`users.go`) acquire `admin_users` `FOR UPDATE` row locks via deterministic ascending sorted PK lookups before applying updates/deletes, keeping sorted result arrays and auditing `"auth_versions"`.
- `ADV-4B-03`: `handlers.go` wires `buildAdminProfileReadNativeHandlerWithConfig` on `/api/v1/admin/auth/profile` & `/api/v1/admin/auth/me` and `*WithConfig` on `/api/v1/admin/profile*`, explicitly maps `authz.ErrTokenRevoked` -> `401 + WWW-Authenticate: Bearer + TOKEN_REVOKED`, preserves `retrieval_mode_http.go` V2 §5.2 `401 INVALID_TOKEN` + nil-store precedence, and fails closed `503` on unversioned stores under active enforcement or versioned tokens.
- `ADV-4B-04`: `authz_middleware.go` propagates `authVersionCheck` via private request context so both `checkPermissionWithScope` and `qa_scope.go::authorizeQAEffectiveKBIDs` re-verify `auth_version` inside `REPEATABLE READ READ ONLY` transactions while keeping legacy `m4r1_*` / `orchestrator_handlers_test.go` synthetic-header unit mocks intact.

---

## 2. Preserved Frozen Files & Compatibility Anchors (100% Untouched)

| File (inside `$WT4`) | Bytes | Verified SHA-256 | Role |
|---|---:|---|---|
| `go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | Frozen Stage 0/1 |
| `go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | Frozen Stage 0/1 |
| `go-backend/internal/adminstore/retrieval_mode_cas.go` | `8600` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | Frozen Stage 2 |
| `go-backend/internal/httpserver/retrieval_mode_input.go` | `3321` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | Frozen Stage 2 |
| `go-backend/internal/adminstore/client_test.go` | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | Frozen (`TestBuildConfigWhere`) |
| `frontend/tests/identity-client-offline.test.cjs` | `9995` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | Frozen Stage 2 |
| `go-backend/internal/httpserver/admin_identity_contract_test.go` | `14470` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | Preserved `040.01` contract suite |
| `go-backend/internal/adminstore/configs.go` | `18326` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | Preserved Stage 2 (`buildConfigWhere`) |

---

## 3. Verification Results & Exact Commands

### 3.1 Go Offline Race Suite (`OV-03`)
- **Command**: `(cd "$WT4/go-backend" && /home/yuanhuan/.local/bin/go test -v -race -count=1 ./...)`
- **Exit Code**: `0`
- **Counts**: `327` passed, `14` skipped (`TestAuthVersionL2RealPG`, `TestRetrievalModeL2RealPG`, and 12 existing `GI_P6_PG_DSN`-gated tests), `0` failed.
- **Log**: `gi040-02-author-evidence-20261122/go_test_race_offline.log` (`187520` bytes, SHA-256 `2de36333fd18fd1e3a7a120da6b38a38c8e533ac9a9afe52708c76d6da5acc63`)

### 3.2 Python Migration Rollback Smoke & Boundary Guards (`OV-01`)
- **Rollback Smoke Command**: `(cd "$WT4/backend" && PYTHONUTF8=1 /home/yuanhuan/projects/GraphInsight/backend/.venv/bin/python tests/run_migration_rollback_smoke.py)`
  - **Exit Code**: `0` (`SUMMARY total=9 failed=0`; `migrate_add_auth_version` printed `MIGRATE_ADD_AUTH_VERSION_ROLLBACK_UNIT_OK` in `3.0s`)
  - **Log**: `gi040-02-author-evidence-20261122/python_rollback_smoke.log` (`1793` bytes, SHA-256 `c68d86c1293f188a408a79328faf740ea6f56a7ab57f651e36a4ccb19b8720be`)
- **Unified Boundary Guards Command**: `(cd "$WT4/backend" && PYTHONUTF8=1 /home/yuanhuan/projects/GraphInsight/backend/.venv/bin/python tests/run_unified_boundary_guards.py)`
  - **Exit Code**: `1` (`SUMMARY total=30 failed=1`, `29` passed, `1` failed)
  - **Exact Failure Detail**: `CASE migration_cleanup` failed on pre-existing untracked-vs-tracked baseline files `check_test_stack_reindex.py` and `check_test_stack_services.py` (identical failure reproduced directly on main repo `HEAD` via `tests/check_migration_cleanup_guards.py`, exit `1`). Neither file is touched by Stage 4B.
  - **Own-File Guard Verification**: Direct AST/isolation guard check on `backend/admin/migrate_add_auth_version.py` and `backend/tests/check_migrate_add_auth_version_rollback_unit.py` passed (`AUTH_VERSION_PYTHON_GUARD_SELFCHECK_OK files=2 db_findings=0 real_findings=0`, exit `0`).
  - **Logs**: `python_unified_boundary_guards.log` (`75803` bytes, SHA-256 `495c5d13ed0a3dfee8bbf49662a8508eb5446f3ecdc6b2f24ecd05bf84ba92e7`), `python_auth_version_guard_selfcheck.log` (`77` bytes, SHA-256 `b877ea4658f5d45628e12b4299172b52ba3547d61360cfa2736f37debfb43577`)

### 3.3 Frontend Node v22.22.2 Offline Suites & TypeScript (`OV-04`)
- **Commands**:
  - `(cd "$WT4/frontend" && /home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node tests/identity-client-offline.test.cjs)` -> `11/11` pass
  - `(cd "$WT4/frontend" && /home/yuanhuan/.nvm/versions/node/v22.22.2/bin/node tests/retrieval-mode-cas-offline.test.cjs)` -> `5/5` pass
  - `(cd "$WT4/frontend" && PATH="/home/yuanhuan/.nvm/versions/node/v22.22.2/bin:$PATH" /home/yuanhuan/.nvm/versions/node/v22.22.2/bin/npx tsc --noEmit)` -> exit `0`
- **Overall Exit Code**: `0`
- **Log**: `gi040-02-author-evidence-20261122/frontend_offline_and_tsc.log` (`4224` bytes, SHA-256 `7e3c1d5a670a9fe561989dc720631bc0788c233095a491592a1e79329c387c80`)

### 3.4 Disposable PostgreSQL 16 Real-DB Suite (`OV-02`, `OV-05`..`OV-12`, and `070.01` Compat)
- **Container Image**: `cache.qs.al/library/postgres:16-alpine@sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e` on `127.0.0.1:51663` (`--memory=256m --cpus=1`, ephemeral password masked in all logs)
- **`OV-02` PG16 Migration & Constraint Cycle**:
  - `--dry-run` preserved baseline (`OV02_DRY_RUN_PRESERVED_BASELINE=true`)
  - `--action migrate` added `auth_version BIGINT NOT NULL DEFAULT 1`, backfilled pre-existing user to `1` (`OV02_PREUSER_AUTH_VERSION=1`), and created `chk_admin_users_auth_version_positive`
  - `INSERT ... auth_version = 0` rejected by PG `CHECK` constraint (`OV02_CHECK_CONSTRAINT_REJECTED_ZERO=true`)
  - Second `--action migrate` idempotent exit `0`; `--action rollback --dry-run` preserved column (`OV02_ROLLBACK_DRY_RUN_PRESERVED_COLUMN=true`); `--action rollback` dropped constraint + column cleanly (`OV02_ROLLBACK_REMOVED_COL_AND_CONSTRAINT=true`); idempotent second rollback + re-migrate succeeded (`OV02_PG16_CYCLE_OK=true`)
- **`OV-05`..`OV-12` Go Real-PG L2 Suite**:
  - **Command**: `(cd "$WT4/go-backend" && GI_AUTH_VERSION_PG_DSN=<masked> /home/yuanhuan/.local/bin/go test -race -v -count=1 -run '^TestAuthVersionL2RealPG$' ./internal/httpserver)`
  - **Exit Code**: `0` (`7/7` subtests passed in `22.92s`, package `23.955s`):
    - `L2_01_OV05_RBAC_create_delete_and_idempotency`
    - `L2_02_OV06_UpdateUser_selective_bump`
    - `L2_03_OV07_ToggleUserStatus_and_reenable_cutoff`
    - `L2_04_OV08_self_service_logout_password_and_profile`
    - `L2_05_OV09_admin_ResetPassword_and_DeleteUser`
    - `L2_06_OV10_batch_ops_and_concurrent_deadlock_stress` (`0` PG `40P01` deadlocks across concurrent `[9,7,8]` vs `[7,9,8]` batch status/password/RBAC stress)
    - `L2_07_OV11_and_L2_08_OV12_retrieval_mode_legacy_cutoff_and_missing_column`
- **`TestRetrievalModeL2RealPG` (`070.01` + `040.02` Probe)**:
  - **Command**: `(cd "$WT4/go-backend" && GI070_L2_PG_DSN=<masked> /home/yuanhuan/.local/bin/go test -race -v -count=1 -run '^TestRetrievalModeL2RealPG$' ./internal/httpserver)`
  - **Exit Code**: `0` (`2/2` subtests passed, package `1.339s`), including `auth_version_revoked_and_missing_av_return_401_INVALID_TOKEN_with_zero_CAS_mutation` and `negative_pg_catalog_rls_fails_closed_503`
- **Log**: `gi040-02-author-evidence-20261122/pg16_disposable_verification.log` (`7409` bytes, SHA-256 `ed80557649c3d6af55279ebf4cea455811aa262ca1198805db864322f821e0c5`; verified zero plaintext passwords)

---

## 4. Cleanup, Isolation & Unverified Boundaries

- **Ephemeral Cleanup Proof** (`gi040-02-author-evidence-20261122/pg16_cleanup_proof.log`, `213` bytes, SHA-256 `1c27fe4bc4b893af07f76feec81b124fff7ec699de41efbdc23f302bf5137a83`):
  - `docker ps -aq --filter name=gi040-02-pg | wc -l` -> `0`
  - `/tmp/gi040-02-pg*` temp directories -> `0`
- **Repo / Worktree Isolation**:
  - Main repo code (`go-backend/`, `backend/`, `frontend/`), Stage 2/3 worktree (`antigravity-gi070-l2-l3`, `38` files), `agent-*` worktrees, formal JSON ledgers, and `docs/ENTERPRISE_ROADMAP_CHECKLIST.md` were not modified by Stage 4B.
- **Explicit Out-of-Scope / `NOT_PROVED` Boundaries**:
  - `GI-WO-040.03` (`N-040.03` worker/executor `T_auth` leases and Python internal enforcement) remains `NOT_PROVED`.
  - `GI-WO-060.05` (`F-A02` streaming mid-flight revocation) and `F-A04-04` / network isolation / Neo4j / Milvus / §7.3 closure remain `NOT_PROVED`.
  - Independent Non-Author QA + Review (`Step 4C`) pending Coordinator dispatch.
