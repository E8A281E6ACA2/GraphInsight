# Stage 13 Pre-Code Contract V2 Independent Non-Author Review (`GI-WO-110.01` & `GI-WO-110.03`)

- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only against code, `.env*`, frozen files, live services, and `$WT3`–`$WT12`; `$WT13` confirmed absent)
- **Review Date (UTC)**: `2026-11-23`
- **Repository Anchor (`HEAD`)**: `ff5f5efd997ecab25bc1189c4f426d5ccb869eb9` (`ff5f5ef`)
- **Contract Audited (V2)**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI_WO_110_01_03_STAGE13_CONTRACT_V2_20261124.md` (`44283` B, `321` lines, SHA-256 `30e69d054ac03f5dfc0a014dc9264ef6f2978a7a78dba7bfbea3a739046e8481`)
- **Immutable Lineage Preserved**:
  - V1 Contract: `4b759e708a42d69be0a5626c4aab3d82d5be47f39ed299917254342d6a044099` (untouched)
  - V1 Review: `dd5584d789a3f00a418f948886b9010e82059217548ea893c6bc1a4732e4d0c6` (`CHANGES_REQUIRED`, untouched)
  - Master Roadmap & Review: `f36946b178b81678b0ca83b854cf0d39145fdb119de97a72819d0393dadc367f` & `3277aead3f7504b2a79cbd30d402a2fb3fba4ef4563cdb1ba5c3f992d4524a0a`
- **Verdict**: **`ACCEPT_STAGE13_CONTRACT_FOR_IMPLEMENTATION`**

---

## 1. Blocker & Advisory Closure Verification (`HEAD ff5f5ef`)

Every blocker (`BLOCKER-13A-01..03`) and advisory (`ADV-13A-01..03`) raised in V1 Review (`dd5584d7...`) was verified directly against `GI_WO_110_01_03_STAGE13_CONTRACT_V2_20261124.md` (`30e69d05...`) and `HEAD ff5f5ef`:

| Item | Verification Evidence & Codebase Alignment (`HEAD ff5f5ef`) | Status |
| --- | --- | --- |
| **`BLOCKER-13A-01`** | §3.2 (`L184-189`) & §4 (`L296`) remove non-existent `RegisterRedactionSecret` and forbid `RegisterSecret`/`UnregisterSecret` on the shared `c.Redactor()` singleton. Replaces it with `(r *AuditRedactor) CloneWithSecrets(secrets ...string) *AuditRedactor` + `(c *Client) NewRequestRedactor(secrets ...string) *AuditRedactor` cloning `r.snapshotSecrets()` into a request-local `NewAuditRedactor()` (`audit_redact.go:86-141`), plus full scrubbing of `plainKey`, `api_key_encrypted`, `Authorization`, `x-api-key`, URL query/userinfo, and echoed response bodies, tested with a concurrent `-race` test in `audit_redact_test.go`. | **CLOSED** |
| **`BLOCKER-13A-02`** | §3.4 (`L238-260`) & §3.5 (`L280-281`) align `/api/v1/admin/models*` directly with `retrieval_mode_http.go:190-290` **without `guard.wrap(...)`** (compatible with `check_rbac_catalog_parity.py`) behind mockable `modelConfigAuthzStore` / `modelPrincipalAuthClassifier` / `opsWriteFreezeChecker` / `modelRegistryStore` interfaces. Enforces strict precedence: `503 AUTHZ_POLICY_UNAVAILABLE` -> `401` (`UNAUTHORIZED`/`INVALID_TOKEN`/`TOKEN_EXPIRED`/`TOKEN_REVOKED`, matching `admin_audit_native.go:207-229` & `RecordRejectionAudit`) **before** scope checks -> `hasGlobalConfigScopeParams(r)` (`retrieval_mode_http.go:385-403`) checking ALL `3` headers (`X-Tenant-ID`, `X-Project-ID`, `X-KB-ID`) & ALL `3` query params (`tenant_id`, `project_id`, `kb_id`) -> `400 INVALID_SCOPE` -> `403 PERMISSION_DENIED` on scoped/non-global roles -> `503 WRITE_FROZEN`. In §3.5 (`L281`), `modelService.ts` mandates an unscoped admin Axios client matching `adminService.ts:69-107` `apiClient` (never `services/api.ts`, avoiding `X-KB-ID` injection from `/workspace`). | **CLOSED** |
| **`BLOCKER-13A-03`** | §3.3 (`L194-223`) & §4 (`L300, L317`) mandate the 3-phase `POST /api/v1/admin/models/{model_uid}/test` lifecycle: Phase 1 (Auth + Freeze precheck + short non-locking read + AEAD decrypt + ephemeral redactor + SSRF & credential-query rejection/stripping); Phase 2 (`10s` HTTP probe with **zero open DB TX / row lock**, `net.Dialer.Control` connect-time IP check, `CheckRedirect` returning `http.ErrUseLastResponse`, `io.LimitReader(1<<20)`, `*url.Error` URL stripping + `RedactText`, canonical messages with zero raw upstream body reflection); Phase 3 (Freeze re-check + `admin_users FOR UPDATE` auth_version verification + `admin_model_configs ORDER BY category ASC, id ASC FOR UPDATE` returning `404 MODEL_NOT_FOUND` on concurrent delete + `admin_logs` + `RecordAuditEventTx` `same_tx`). | **CLOSED** |
| **`ADV-13A-01`** | §2.2 (`L89-90`), §2.4 (`L123`), §3.5 (`L278-279`) isolate pure helpers (`localeUtils.ts`, `dictionaries.ts`, `commandPaletteUtils.ts`, `modelUtils.ts`) with zero `@mui/*` / `react` / `react-router-dom` / `axios` imports so `stage13-shell-models-offline.test.cjs` executes cleanly via `typescript.transpileModule` under Node.js. | **CLOSED** |
| **`ADV-13A-02`** | §3.1 (`L161-168`) mandates `GRAPHINSIGHT_BACKEND_ENV_FILE` pointing to a real temp file inside `TemporaryDirectory`, `ADMIN_DATABASE_URL`, zero bare `DATABASE_URL`, `engine.dialect.name != "sqlite"` gate, Case `#17` in `run_migration_rollback_smoke.py`, and zero `index=True`/`unique=True` divergence on `AdminModelConfig` (`models.py`). | **CLOSED** |
| **`ADV-13A-03`** | §2.1 (`L77-85`) & §3.4 (`L269-275`) target all 4 observed Google-font references on `HEAD ff5f5ef` (`adminTheme.ts:28-50`, `DocChatPanel.tsx:576`, `index.css:1,4`, `adminTheme.css:1`) and specify fail-closed Python `AESGCM` decoding (`SHA256` prefix + unpadded base64url + 12-byte nonce, never returning `"enc:v1:..."` raw). | **CLOSED** |

---

## 2. Clean-Room & Frozen Anchor Checklist (`HEAD ff5f5ef`)

- **Clean-Room Originality**: 100% original React 19 + MUI + Go `net/http` + `database/sql` + Python migrations; zero WeKnora source, Vue/TDesign UI, or schema copying.
- **Frozen Anchors & Guards**: `9/9` Stage 2–4 frozen files, `config_global_authz.go`, `rbac_seed.go`, `rbac_seed_parity_test.go`, `authz_service.py`, `7`-route Python `/api/internal/*` inventory (`check_python_internal_route_inventory_unit.py`), `generationSession.ts`, `docQa.ts`, and `30/30` unified boundary guards preserved completely intact.
- **Intra-Stage Ordering & `preferred_home_path`**: `GI-WO-110.01` executes before `GI-WO-110.03` (`ADV-P2-03`); `preferred_home_path` stays `'/admin/dashboard' | '/workspace'` in Stage 13 (`ADV-P2-02`); all `5` `adminAuth.ts` exports stubbed by `identity-client-offline.test.cjs` preserved.
- **Workspace Hygiene**: `$WT13` remains absent; V1 Contract & Review hashes unchanged; zero legacy root-directory paths.

---

## 3. Verdict

- **Verdict**: **`ACCEPT_STAGE13_CONTRACT_FOR_IMPLEMENTATION`**
- **Next Gate**: Chief Engineer may now create isolated worktree `$WT13` (`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage13-shell-models`) from `HEAD ff5f5efd997ecab25bc1189c4f426d5ccb869eb9` and dispatch Stage 13 implementation strictly bound to V2 Contract (`30e69d054ac03f5dfc0a014dc9264ef6f2978a7a78dba7bfbea3a739046e8481`).
