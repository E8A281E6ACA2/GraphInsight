# GI-WO-040.03 Vertical Contract: Signed Go↔Python Service Identity, Revocable Short-Lived Delegation Permits & User/System Governance Separation

- **Work Order**: `GI-WO-040.03` (`N-040.03` — 请求授权 → 长期执行有效委托)
- **Stage / Role**: Stage 5 Step 5A (Rev 2) — Contract Authoring ONLY (`gi_operator`, `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`)
- **Date**: 2026-11-22
- **Revision Note**: Addresses `GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_20261122.md` (`BLOCKER-5A-01`..`BLOCKER-5A-05` and `ADV-5A-01`..`ADV-5A-02`).
- **Status**: `STAGE_5A_PROPOSED_VERTICAL_CONTRACT` (awaiting Independent Re-Review → Step 5B implementation → Step 5C verification; formal `C-AUTH`/`C-CAP` receipts and `ORDER_EXECUTION_LEDGER.json` readiness remain governed outside this vertical contract per `DEPENDENCY_GAP_AUDIT_040_03.md`)
- **Base Stage 4 Worktree (`$WT4`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-02-auth-version` (detached from `5291ecd81c22c1c639e126c4aee85dd0a83551aa` + accepted `GI-WO-040.02` overlay)

---

## 1. Lineage, Problem Statement & Exact Source Bindings

### 1.1 Concrete Security Gaps Closed by `GI-WO-040.03`

`GI-WO-040.02` (`admin_users.auth_version`, strict JWT `uid`/`av` verification, and single-snapshot `REPEATABLE READ READ ONLY` RBAC readers in `$WT4`) closed **human-ingress** revocation at Go HTTP entrypoints. Across the **Go → Python** internal boundary and long-running background workers, `$WT4` currently exhibits four concrete gaps against `AUTH_GENERATION_CONTRACT.md` (§A1, §A2, §A4) and `NEW_TASKS.json::N-040.03`:

1. **Unauthenticated static internal headers**: Python `/api/internal/*` routes rely on static header checks in `backend/api/internal_access.py`: `require_go_capability_request` checks `X-Go-Orchestrator == "graphinsight-go"` + non-empty `X-Trace-Id`, while `is_go_control_plane_request` checks `X-Go-Proxy == "graphinsight-go"`. Any caller reaching Python directly can spoof both headers.
2. **Raw human JWT, caller header leakage & narrowed body/query mismatch**:
   - `go-backend/internal/httpserver/orchestrator_handlers.go::buildForwardHeaders` copies `"Authorization": r.Header.Get("Authorization")`.
   - `go-backend/internal/httpserver/admin_qa_diagnostics_native.go::buildAdminRetrievalDiagnosticsHandler` and `go-backend/internal/httpserver/admin_jobs_native.go::nudgePythonJobWorker` copy `r.Header` wholesale onto internal requests forwarded via `proxy.Client.Capture`.
   - `go-backend/internal/proxy/client.go::Capture` only deletes `Authorization` when `!c.forwardAuth`, while `config.Load()` defaults `PYTHON_BACKEND_FORWARD_AUTH=true`.
   - `docqa_native.go` (`buildNativeDocQAHandler`, `buildNativeDeepResearchHandler`) and `nl2cypher_native.go` (`buildNativeNL2CypherGenerateHandler`) forward unmodified raw JSON `body` and `r.URL.RawQuery` even after Go narrows `effectiveKBIDs`, causing multi-source `KB_CROSS_SCOPE` conflicts in Python `resolve_request_scope` (`backend/services/scope_contract.py`).
3. **No mid-execution revocation check before sensitive model outbound or async worker writes**: Long-running DocQA/DeepResearch/NL2Cypher calls and polled `admin_jobs` (`build_graph`, `reindex_chunks`, `clear_kb`, `reindex` via `backend/admin/services/job_service.py` and `backend/services/job_runtime.py`) do not re-verify live user `is_active`, `auth_version`, RBAC role bindings, or KB scope before outbound LLM calls or irreversible Neo4j/Milvus/file mutations.
4. **No explicit non-spoofable user vs system governance separation**: Worker job wakeups (`POST /api/internal/jobs/wake`), user-originated background jobs (`admin_jobs.requested_by`), and system governance maintenance have no server-owned non-spoofable `execution_plane` marker, nor an auditable kill-switch or preservation of human origin (`actor_origin_uid`) required by `FAILURE_FIXTURES.json::F-A05-01..03`.

### 1.2 Relationship to Formal Dependency Audit (`DEPENDENCY_GAP_AUDIT_040_03.md`)

`DEPENDENCY_GAP_AUDIT_040_03.md` documents four open formal-program items (`Service identity and transport`, `T_auth and clock budget`, `Final transport semantics`, `Direct predecessor completion`). `GI-WO-040.03` defines the **bounded Go↔Python cryptographic identity, delegation token schema, single-snapshot verification API, worker/LLM checkpoint behavior, non-spoofable `execution_plane` boundary, and injectable clock/TTL knobs** so Stages 5B–5C can prove the auth-delegation mechanism offline and against disposable PostgreSQL without pre-claiming signed `C-CAP` SLO numbers, `G1`/`G2` streaming epoch machinery, or `A4` unrecoverable socket-byte bounds (all explicitly placed in §7.2 `NOT_PROVED`).

### 1.3 Exact Source & Anchor Bindings (Verified Size + SHA-256)

#### Formal Specifications & Stage 4–5 Records (`/home/yuanhuan/projects/GraphInsight/docs/...`)

| File | Bytes | SHA-256 |
|---|---|---|
| `docs/system-redesign/AUTH_GENERATION_CONTRACT.md` | `10211` | `9fa26e8c8bcd2f9447f0ecd37089765ee1342d861154155a7573793277557d75` |
| `docs/system-redesign/NEW_TASKS.json` | `124531` | `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b` |
| `docs/system-redesign/FAILURE_FIXTURES.json` | `477326` | `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e` |
| `docs/system-redesign/prep08/DEPENDENCY_GAP_AUDIT_040_03.md` | `9016` | `d5680fef1246cee5961416f67516fdfe51a7bca91cc55c8bdaab6931d6ad1102` |
| `docs/system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md` | `40314` | `96c0b02cf13c1a8f8a7da39e3c2568d7e79e324406073dc3f692667790ba5006` |
| `docs/system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_CONTRACT_REVIEW_20261122.md` | `20227` | `5d81b136337c9ffa7660fd3670e0d3e45ba1bc683b6e1efea920eb01ed6b7b0f` |
| `docs/system-redesign/prep08/GI040_02_AUTH_VERSION_IMPLEMENTATION_DELIVERY.md` | `14426` | `960e1280524b4bc40a3f0f884b55b5642977258c6b0e84d6a1acc3f13adeea8e` |
| `docs/system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_20261122.md` | `20301` | `f6d0b0e502f41a8779240cb598628b3d8de9c9a0a92c6bce1e7f1c2f5843198b` |

#### `$WT4` Go Anchors (`antigravity-gi040-02-auth-version`)

| File (`$WT4/...`) | Bytes | SHA-256 |
|---|---|---|
| `go-backend/internal/config/config.go` | `6344` | `8d29e505a8d4cd7bc4ed95bf077c92caa076472ce750ebfd5033625f1617c520` |
| `go-backend/internal/config/config_test.go` | `2796` | `3ed9a01469b9d6d4aff079f03f506a27d5847417ef39eb9d912590b68b061373` |
| `go-backend/internal/authz/client.go` | `381` | `31e5e067de998975460f72d392e496bb2c89575c5a1496f85e7ff8f2c2aa5a96` |
| `go-backend/internal/adminstore/client.go` | `33285` | `6be21a9183704933da575b65756a02b092edf896107b7b2c354afcab27215533` |
| `go-backend/internal/adminstore/client_test.go` | `16501` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` |
| `go-backend/internal/adminstore/config_offline_reader.go` | `17689` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` |
| `go-backend/internal/adminstore/config_authz_facts.go` | `10492` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` |
| `go-backend/internal/adminstore/config_global_authz.go` | `9748` | `ac7766b55ba61f3f1a61a2225150081f84f9383bb5b78696df5394d6c73190b7` |
| `go-backend/internal/adminstore/jobs.go` | `18979` | `f0e10f20e0ec7f4f6741b08d1357b0fdd8a8d40d40880a54c24912949974b1ed` |
| `go-backend/internal/adminstore/reindex_queue.go` | `15498` | `705273bad00976f990d1de5487ca2e171512a134013902b9708d976065cbd114` |
| `go-backend/internal/adminstore/jobs_test.go` | `7704` | `d4098deede171b62c3f1912e04874e8e19a3336c7b23ba1377643ff426faf419` |
| `go-backend/internal/adminstore/knowledge_bases.go` | `23007` | `dd00bb8a28af19ad9a14b4389579964d96ce54300e9a4ca1211663067bb81bae` |
| `go-backend/internal/adminstore/rbac_seed.go` | `5919` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` |
| `go-backend/internal/adminstore/users.go` | `43382` | `d73ad58a37dcd97d80556af5f926c8857eb16afc1fbe9dcbecc2119e40bcb805` |
| `go-backend/internal/httpserver/admin_jwt.go` | `6131` | `e5b64422507e39f1d8c678d1954d1d023c213ceee8301129c66a657806e11124` |
| `go-backend/internal/httpserver/admin_auth_native.go` | `15016` | `a02e3e2fc4db704b23367f562be0f43ff5b3d458ef3c5a68b194e1463de68530` |
| `go-backend/internal/httpserver/authz_middleware.go` | `14403` | `9927012665a33ced8a55374b2135a153c5476304abfe8b323b46581482d41f75` |
| `go-backend/internal/httpserver/authz_middleware_test.go` | `17487` | `e3d19e428529bf7cd375351e9ef46e9f1a594e7e00a00963b02a4e2fd337023a` |
| `go-backend/internal/httpserver/qa_scope.go` | `11677` | `e95cd259f47af06c3679ec6fa3a4d1b57937d29865cad1a104d888caeaedcb16` |
| `go-backend/internal/httpserver/server.go` | `3405` | `152dbea19ab1c14fdbee716928c6a2d1ab526505f29cf0dc364c70fc5e5e999b` |
| `go-backend/internal/httpserver/handlers.go` | `79383` | `3f7a2ecd6d9985c26f5a454a4d36d147d6070c33b41332e2e61991c0b5d25e00` |
| `go-backend/internal/httpserver/orchestrator_handlers.go` | `12667` | `9729d9b8ff2b02770a374eb88b751e93848ab7c5ff23b32319dea911b9e89ec5` |
| `go-backend/internal/httpserver/docqa_native.go` | `14706` | `1ac5213aaa4ca6db15364d5c9346d35a8638d748a408a4ab3031828d3d488a9f` |
| `go-backend/internal/httpserver/nl2cypher_native.go` | `8408` | `05ba0bcbc0944578323fe24abc6af5179a0c759dc45ca22a459a8e9b5cafee03` |
| `go-backend/internal/httpserver/documents_native.go` | `53791` | `859c3f4d11bc3c6a1870a61fe27cfc2dd927b81c67c9a512a9e3afb74c486cf1` |
| `go-backend/internal/httpserver/admin_qa_diagnostics_native.go` | `4930` | `d79843bd1c0cd074d4cd5210eb67d5ad4417c2313c8305b68d11683aef12096b` |
| `go-backend/internal/httpserver/admin_jobs_native.go` | `37776` | `9a91928abe684c6095ac660c21ded22df5f6eca9690b8b1c8b01de702a5abdf9` |
| `go-backend/internal/httpserver/orchestrator_handlers_test.go` | `62991` | `67b25ad6df22477838f82a32a3c803e0b21dbd1e63a626f390f49b8ba7b12a95` |
| `go-backend/internal/httpserver/admin_control_plane_routes_test.go` | `190395` | `d0bad78faece702354a2481fdc20fa2b3933c524f81b7c720388f9c3c309a665` |
| `go-backend/internal/orchestrator/client.go` | `6149` | `c5a54fdb9d3d2e695929b1a6d4152cdc7a47d239265c205755eb979ed9005e46` |
| `go-backend/internal/proxy/client.go` | `3557` | `b2d4aa184373b22993de16508d735731d979f8b41aeb8a43484c996d230e1fa7` |

#### `$WT4` Python Anchors (`antigravity-gi040-02-auth-version`)

| File (`$WT4/...`) | Bytes | SHA-256 |
|---|---|---|
| `backend/config.py` | `9989` | `095d1b360403c5880f3c00bae7e296ff770638a09b3d8c08f81e997fe4af0b95` |
| `backend/main.py` | `7219` | `b940a539c39dc2b216f0accf51ebb5b797388d80d3de970a1455b1eabaa5f511` |
| `backend/core/middleware.py` | `13238` | `c7b85cdbc6546d1dac0ab1bc2239ad91b6af4d154210823b090bb7e9ffde077c` |
| `backend/admin/models.py` | `13352` | `939d76d16c24587d411102eb2c7c2172c5e1cff81d24643c80ca4d6004699dca` |
| `backend/admin/migrate_add_auth_version.py` | `6311` | `635f3ce09953ca7b96f1e0f38f2f045f429545bd894128a3b92a90d8d96e127a` |
| `backend/api/internal_access.py` | `3506` | `ba3a8f10cb026c56c9fa48e1063f32dac478f5697d1194fbc701a381dc728599` |
| `backend/api/route_registry.py` | `949` | `0c6e04643577d0c7d0247e22438c5369b675e7c6ef553fdf394805de1906f455` |
| `backend/api/routes/doc_qa_internal.py` | `3526` | `78935d08163003c1153661ede5a1bbb5dc19f1e94fde8896ee39933c850e2e4f` |
| `backend/api/routes/nl2cypher_internal.py` | `820` | `6d7ef461e864367eb0df7b82f161a2c1386282a9492a12a5cc8fc2abd1209443` |
| `backend/api/routes/vector_internal.py` | `1432` | `299445f6afdbb21cf5c3460eed2ebce1d90f447dd17c7d92fb172eb7b4b808ed` |
| `backend/admin/api/route_registry.py` | `965` | `5c5dd4a1135742a7f818761549bcd51bf632f50e252f3ba441ad3297f641a08b` |
| `backend/admin/api/endpoints/jobs.py` | `1446` | `3bcb4dd41bc66a0ef3721cf6a7d9cd0b0b1b63455752b39df5fb9cb0472cb8e1` |
| `backend/admin/services/job_service.py` | `43560` | `0cc5999cc7b933265ab1bac7391d8ed6912b0fddc8280e9ec211d66c139aed7f` |
| `backend/services/scope_contract.py` | `11238` | `9cf9b62398370be4696f41b983fce82faf221ded91d9c57da7ab15d001bc38d3` |
| `backend/services/job_runtime.py` | `13109` | `8db30058544f2247a12b363bf82155727eb30ca4df05be3bd56f9e0ecca750a4` |
| `backend/services/doc_qa_service.py` | `48741` | `4c6e35f4613f7a1c1ccfe8b1be8b34c0e6563c77645d46b1936fe1490be3839a` |
| `backend/tests/check_python_internal_route_inventory_unit.py` | `1557` | `b1fd5d22ef1323b854bdd42618b578000be90ee289eb84bbb23441edfe566a2d` |
| `backend/tests/check_docqa_internal_route_unit.py` | `4030` | `7bdcd13e8e79d75fbe6bff2a3c5440455089808e9f190ac84e955719fae43712` |
| `backend/tests/check_nl2cypher_internal_route_unit.py` | `3235` | `474207b9d8121170f38a969fbc85d22a24988ea30311e354da45b7c4a57efd9e` |
| `backend/tests/check_migration_cleanup_guards.py` | `50158` | `eac92950b012ebe81e9047ce7dd07d43489512fe4ef3f77f41b3341260d76349` |
| `backend/tests/run_unified_boundary_guards.py` | `15506` | `a8f7c39b168ecbdf8199b77e89d0a333f08b231497b512ddd77be1cadeefbbe9` |
| `backend/tests/check_unified_backend_mode.py` | `8121` | `d28134ff6c639f241b82fab9ca84249f89352831bf74fb8f8d8d7624634aafc5` |
| `backend/tests/check_admin_public_routes_removed_unit.py` | `2169` | `0b802da71daa5ac4a5a04d0e58bd923801be459629d85f8812b1805f46e96dd7` |
| `backend/tests/check_unified_route_mounts_unit.py` | `3943` | `eae5e8c4feaab34c8742ee0c93490c10287bfbfc7c3f219fb7b10e47dd3bd518` |
| `backend/tests/check_rate_limit_exempt_unit.py` | `1979` | `93a82a8b402bb0adfb53db335177dc1ed78c8b28c156eef4d66cea0e8e17c08a` |
| `backend/tests/check_business_public_routes_removed_unit.py` | `2074` | `485fd62258da98ef0a13f527405e19015da27a447496c41c35e4d106143c181f` |
| `backend/tests/run_migration_rollback_smoke.py` | `2609` | `4c30f6c4e91bb185eccff7c1d1a9e73079a8faa35085703bc0e5e0a99eccef6a` |
| `backend/tests/p6_disposable_pg_driver.py` | `19607` | `2ef20b1287d70aa13f452dc057b699af349423b3723c9e3d76779b5ee1142fe8` |

---

## 2. Trust Architecture, Configuration Flags & Service Identity Separation

### 2.1 Cryptographic Realm & Key Separation

`GI-WO-040.03` enforces strict cryptographic separation between **external human session JWTs** and **internal Go↔Python service/delegation tokens**:

1. **Human User JWT Realm (Existing `GI-WO-040.02`)**:
   - Signed and verified with `ADMIN_SECRET_KEY` (`cfg.AdminSecretKey`) in `go-backend/internal/httpserver/admin_jwt.go`.
   - Claims: `sub`, `uid`, `av`, `exp`. Rejected if submitted in `X-Go-Internal-Token`.
2. **Internal Service & Delegation Realm (New `GI-WO-040.03`)**:
   - Signed and verified exclusively with **`INTERNAL_SERVICE_SECRET`** (`cfg.InternalServiceSecret` on Go; `settings.internal_service_secret` on Python).
   - Carried exclusively in header **`X-Go-Internal-Token`**. Raw `Authorization` MUST NOT be forwarded or accepted as internal authorization on Go ↔ Python hops.
   - **Key Separation Invariant**: When `InternalAuthEnforce == true`:
     - Empty or whitespace-only `INTERNAL_SERVICE_SECRET` MUST fail closed (`503 INTERNAL_AUTH_UNAVAILABLE`) — never silently signed with `""` or a hardcoded literal.
     - `INTERNAL_SERVICE_SECRET == ADMIN_SECRET_KEY` MUST fail closed (`503 INTERNAL_AUTH_UNAVAILABLE`) so a compromised human-session secret cannot forge internal delegation or system governance credentials, and a human JWT can never validate as an internal token.

### 2.2 Configuration Fields & Defaults (`go-backend/internal/config/config.go` & `backend/config.py`)

| Go Field (`config.Config`) | Python Field (`Settings`) | Env Var | `Load()` / `Settings()` Default | Bounds / Validation |
|---|---|---|---|---|
| `InternalAuthEnforce bool` | `internal_auth_enforce: bool` | `INTERNAL_AUTH_ENFORCE` | `true` (`envBoolOrDefault(..., true)`) | Zero-value Go `config.Config{}` in legacy struct-literal unit tests defaults `false`; `true` mandatory in runtime & Stage 5 acceptance. |
| `InternalServiceSecret string` | `internal_service_secret: str` | `INTERNAL_SERVICE_SECRET` | `""` | Must be non-empty and distinct from `ADMIN_SECRET_KEY` whenever `InternalAuthEnforce == true`. |
| `InternalDelegationTTLSeconds int` | `internal_delegation_max_ttl_seconds: int` | `INTERNAL_DELEGATION_TTL_SECONDS` | `60` | Bounded `1..300`; operational placeholder pending formal `C-CAP` `T_auth` signoff (§7.2). |
| `InternalClockSkewSeconds int` | `internal_clock_skew_seconds: int` | `INTERNAL_CLOCK_SKEW_SECONDS` | `5` | Bounded `0..10`s; applied ONLY to `iat`/`nbf` lower bound, NEVER extending `exp` (§3.3). |
| — | `go_internal_verify_url: str` | `GO_INTERNAL_VERIFY_URL` | `""` | Target Go URL (`.../api/v1/internal/delegation/verify`). When empty while active outbound/worker verification is triggered, fail closed (`503 AUTHZ_UNAVAILABLE`) unless an injected test verifier double is bound. |
| — | `internal_verify_timeout_ms: int` | `INTERNAL_VERIFY_TIMEOUT_MS` | `1500` | Bounded `100..10000` ms; timeout or non-200 aborts sensitive outbound/worker execution fail-closed. |
| `SystemGovernanceEnabled bool` | `system_governance_enabled: bool` | `SYSTEM_GOVERNANCE_ENABLED` | `true` | Authoritative kill-switch enabling explicit audited `plane="system"` governance operations (`F-A05-02`). |

### 2.3 Canonical Enforcement & Fail-Closed Precedence Matrix

1. **When `INTERNAL_AUTH_ENFORCE == true` (default runtime & required acceptance mode)**:
   - **Step 1 (Secret validation)**: Empty `INTERNAL_SERVICE_SECRET` or `INTERNAL_SERVICE_SECRET == ADMIN_SECRET_KEY` → HTTP `503` `INTERNAL_AUTH_UNAVAILABLE` (Go stops minting/verifying; Python rejects all `/api/internal/*`).
   - **Step 2 (Header presence)**: Missing or blank `X-Go-Internal-Token` → HTTP `401` `MISSING_INTERNAL_TOKEN` (even if static `X-Go-Orchestrator: graphinsight-go` or `X-Go-Proxy: graphinsight-go` is present).
   - **Step 3 (Signature & structural claims)**: Bad HS256 header/signature, `exp <= now` (`now >= exp`), `(exp - iat) > max_ttl_seconds`, non-empty `jti` missing, malformed `uid`/`av`, wrong `iss`/`aud`/`tok_type`, route/method mismatch, `X-Trace-Id` mismatch, or `scope_hash` mismatch → HTTP `401` (`INVALID_INTERNAL_TOKEN` / `INTERNAL_TOKEN_EXPIRED`) or `403` (`INTERNAL_TOKEN_FORBIDDEN` / `KB_CROSS_SCOPE`).
   - **Step 4 (Plane & permission gate)**: Token `plane` and `perm` MUST satisfy §4 for the target route; mismatches return HTTP `403` `FORBIDDEN`.
2. **Transitional Legacy Compatibility (`InternalAuthEnforce == false`)**:
   - Retained ONLY so pre-existing Go struct-literal unit tests (`config.Config{...}` with zero-value `bool`) that mock upstream servers without signing secrets stay deterministic.
   - Python `Settings` defaults `INTERNAL_AUTH_ENFORCE=true`; explicit `INTERNAL_AUTH_ENFORCE=false` MUST log a deprecation warning and is **invalid for production and Stage 5 `GI-WO-040.03` acceptance**.
   - Even when `InternalAuthEnforce == false`, Go handlers MUST NOT leak human `Authorization` or spoofed client `x-auth-*` / `X-Go-Internal-Token` headers (§6.2).

---

## 3. Wire Format, Strict Claims Schema & Decoder Rules

### 3.1 Wire Transport & Companion Headers

- Header: `X-Go-Internal-Token: <header_b64url>.<payload_b64url>.<sig_b64url>` (compact HS256 JWS, unpadded base64url).
- Required trace binding on capability routes and Go→Python / Python→Go internal calls:
  - `X-Trace-Id`: non-empty trace string; MUST equal token claim `tid`.
- Legacy transport markers `X-Go-Orchestrator: graphinsight-go` (`orchestrator/client.go`) and `X-Go-Proxy: graphinsight-go` (`proxy/client.go`) MAY continue as non-authoritative observability tags, **NEVER** sufficient credentials when `INTERNAL_AUTH_ENFORCE=true`.

### 3.2 Canonical JWT Header & Claim Schemas (`HS256`)

JWS header MUST be JSON object `{"alg":"HS256","typ":"JWT"}`. Any other `alg` (including `"none"` or `"RS256"`) MUST fail verification. All three schemas require non-empty string `jti` for structured audit correlation (`NOT_PROVED` stateful replay store in Stage 5B, mitigated via tight `exp`, `tid`/`route`/`method`/`scope_hash` binding, and live `VerifyUserDelegation`, §7.2).

#### Schema A — User-Plane Delegation Permit (`tok_type = "internal_delegation"`, `plane = "user"`)

Minted by Go after Go ingress JWT verification, `auth_version` check, RBAC permission check, KB scope resolution/narrowing, and body/query canonicalization (§6.2) succeed:

```json
{
  "iss": "graphinsight-go",
  "aud": "graphinsight-python",
  "tok_type": "internal_delegation",
  "plane": "user",
  "sub": "alice@example.com",
  "uid": 7,
  "av": 3,
  "perm": "qa:ask",
  "route": "/api/internal/docqa",
  "method": "POST",
  "scope": {
    "tenant_id": "",
    "project_id": "",
    "kb_ids": ["kb-a"]
  },
  "scope_hash": "<64-char-lowercase-sha256>",
  "tid": "trace-abc-123",
  "jti": "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d",
  "iat": 1763800000,
  "nbf": 1763800000,
  "exp": 1763800060
}
```

#### Schema B — System-Plane Governance Token (`tok_type = "internal_service"`, `plane = "system"`)

Minted by Go strictly for explicit system governance / internal server probe operations (`POST /api/internal/jobs/wake`, Go internal system `docqa/health` probe):

```json
{
  "iss": "graphinsight-go",
  "aud": "graphinsight-python",
  "tok_type": "internal_service",
  "plane": "system",
  "sub": "system:go-control-plane",
  "actor_uid": 7,
  "perm": "system:jobs:wake",
  "route": "/api/internal/jobs/wake",
  "method": "POST",
  "scope": { "tenant_id": "", "project_id": "", "kb_ids": [] },
  "scope_hash": "<64-char-lowercase-sha256-of-empty-scope>",
  "tid": "trace-wake-001",
  "jti": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
  "iat": 1763800000,
  "nbf": 1763800000,
  "exp": 1763800030
}
```

- **Human Attribution Invariant (`F-A05`)**: Optional `actor_uid` (strict positive int64) records which human operator triggered the Go write that woke the worker, strictly for audit attribution. It MUST NEVER authorize user-plane RBAC/KB scopes or allow a revoked user job to execute on the `system` plane.
- **Namespace Partition**: `plane == "system"` REQUIRES `strings.HasPrefix(sub, "system:")` (Python: `sub.startswith("system:")`). `plane == "user"` REJECTS any `sub` starting with `"system:"`.

#### Schema C — Python→Go Verifier Service Token (`tok_type = "internal_verifier"`, `plane = "system"`)

Minted by Python capability handlers and background worker when calling Go `POST /api/v1/internal/delegation/verify`:

- `iss`: `"graphinsight-python"`, `aud`: `"graphinsight-go"`, `tok_type`: `"internal_verifier"`, `plane`: `"system"`
- `sub`: `"system:python-capability"` or `"system:python-worker"`
- `perm`: `"system:delegation:verify"`
- `route`: `"/api/v1/internal/delegation/verify"`, `method`: `"POST"`
- `tid`, `jti` (mandatory non-empty), `iat`, `nbf`, `exp` (`exp - iat <= 30`s)

### 3.3 Strict Decoder & Scope Hash Rules (`BLOCKER-5A-01` Go/Python Canonical Parity)

1. **Constant-Time Verification**: `hmac.Equal` (Go) and `hmac.compare_digest` (Python) over exact ASCII `header_b64url + "." + payload_b64url`. Segment count MUST equal `3`; reject uncleaned/empty segments or padding ambiguity.
2. **Strict Positive Integer Parsing**:
   - Go uses `parseStrictPositiveInt64Claim`-style ASCII-digit inspection (`>= 1`; rejects `"7"`, `7.0`, `true`, `false`, `null`, `0`, `-1`).
   - Python MUST verify `isinstance(val, int) and not isinstance(val, bool) and val >= 1` for `uid`, `av`, `iat`, `nbf`, `exp`, and optional `actor_uid` (explicitly blocking Python's `isinstance(True, int) == True` coercion).
3. **Bounded TTL & Boundary Equality Rejection (`F-A01-04` alignment)**:
   - Require `iat <= exp`, `nbf <= exp`, and `(exp - iat) <= max_ttl_seconds`.
   - Require `now + skew >= iat` and `now + skew >= nbf`.
   - **Boundary Equality Rejects**: **`now >= exp` MUST FAIL (`INTERNAL_TOKEN_EXPIRED`)**. Clock skew MUST NEVER extend `exp`. Both Go and Python decoders accept an injectable `now` clock (`func() time.Time` / `Callable[[], float]`) for deterministic `t < exp`, `t == exp`, `t > exp` testing.
4. **Canonical `scope_hash` Derivation & Per-Route Parity (`BLOCKER-5A-01`)**:
   - Canonical formula in both Go and Python:
     `canonical = f"{tenant_id.strip().lower()}|{project_id.strip().lower()}|{','.join(sorted({k.strip().lower() for k in kb_ids if k.strip()}))}"`
     `scope_hash = sha256(canonical.encode("utf-8")).hexdigest()`
   - Python MUST bind `payload["route"] == request.url.path`, `payload["method"] == request.method.upper()`, `payload["tid"] == request.headers.get("X-Trace-Id", "").strip()`, and `hmac.compare_digest(payload["scope_hash"], expected_scope_hash)`, where `(tenant_id, project_id, kb_ids)` for `expected_scope_hash` is derived strictly per route class:
     - **Business & Diagnostics KB-Scoped Routes (`docqa`, `deep-research`, `nl2cypher`, `retrieval-diagnostics`)**: Python computes `target = resolve_request_scope(request, payload)` (`backend/api/internal_access.py:79-92` → `scope_contract.py`) and hashes `(target.tenant_id or "", target.project_id or "", target.kb_ids)`. Because `authorizeQAEffectiveKBIDs` (`qa_scope.go`) does not synthesize missing parent IDs from `knowledge_bases`, when an external caller omits `tenant_id`/`project_id`, Go signs `(TenantID="", ProjectID="", effectiveKBIDs)` and Python derives `("", "", target.kb_ids)` identically; when an external caller supplies `tenant_id`/`project_id`, `resolveQARequestScope` + `buildScopedForwardHeaders` preserve them on Go and `resolve_request_scope` reads the same headers on Python. **Prerequisites on Go (§6.2)**: Go MUST rewrite forwarded body `kb_id=nil`, `kb_ids=effectiveKBIDs` and strip conflicting query `kb_id`/`kb_ids`/`tenant_id`/`project_id` so multi-KB narrowing never collides in Python `scope_contract.py:_resolve_kb_ids` (`KB_CROSS_SCOPE`).
     - **`POST /api/internal/vector/delete-doc`**: Go `documents_native.go::buildVectorCleanupHeaders` sets authoritative `x-tenant-id: kb.TenantID`, `x-project-id: kb.ProjectID`, `x-kb-id: kb.ID`, while `VectorDeleteDocRequest` carries `{doc_id, kb_id}`. Python `internal_vector_delete_doc` (`backend/api/routes/vector_internal.py`) MUST invoke `target = resolve_request_scope(request, payload)` (which validates header `x-kb-id` == body `payload.kb_id`, rejecting conflicts with `KB_CROSS_SCOPE`, and extracts `target.tenant_id` / `target.project_id` from `x-tenant-id` / `x-project-id`), additionally requiring non-empty `target.tenant_id` and `target.project_id` when `INTERNAL_AUTH_ENFORCE=true`, and hashing `(target.tenant_id or "", target.project_id or "", target.kb_ids)` so Go and Python compute identical `scope_hash`.
     - **Global Non-KB Routes (`GET /api/internal/docqa/health`, `POST /api/internal/jobs/wake`)**: Hash empty scope `("", "", [])` (`canonical = "||"`, `sha256(b"||").hexdigest()`).

---

## 4. Complete 7-Route & Job Execution Plane Authorization Matrix

### 4.1 Codebase Permission Code Reconciliation (`go-backend/internal/adminstore/rbac_seed.go`)

`rbac_seed.go` defines the authoritative permission catalog for GraphInsight. To avoid broken RBAC mismatches against `check_rbac_catalog_parity.py`, `GI-WO-040.03` binds Python internal endpoints to the **exact permission codes enforced by Go handlers** (and **NEVER** invents `graph:query` or `document:delete`, neither of which exists in `rbac_seed.go`):

1. `POST /api/nl2cypher` → `POST /api/internal/nl2cypher`: Enforces **`"nl2cypher:use"`** (`handlers.go:421`, `nl2cypher_native.go`, `rbac_seed.go:36`), NOT `"graph:query"`.
2. `DELETE /api/documents/{doc_id}` → `POST /api/internal/vector/delete-doc`: Enforces **`"kb:delete"`** (`documents_native.go:519,527`, `rbac_seed.go:30`), NOT `"document:delete"`.
3. `GET /api/docqa/health` → `GET /api/internal/docqa/health`: Enforces **`"monitor:read"`** (`handlers.go:418`, `docqa_native.go:494`, `rbac_seed.go:41`), NOT `"qa:ask"`.

### 4.2 Authoritative 7-Route Python Internal Inventory Matrix (`BLOCKER-5A-01`, `BLOCKER-5A-04`)

The exact 7 paths locked by `backend/tests/check_python_internal_route_inventory_unit.py` (`EXPECTED_INTERNAL_PATHS`) remain unchanged (`0` routes added or removed on Python):

| # | Python Internal Route & Method | Go Caller & Public Route | Allowed `plane` | Required `perm` Claim | Required Scope & `scope_hash` | Go → Python Client, Body/Query & Verify Policy |
|---|---|---|---|---|---|---|
| 1 | `POST /api/internal/docqa` | `docqa_native.go::buildNativeDocQAHandler` (`POST /api/docqa`) | `user` | `"qa:ask"` | KB-scoped (`kb_ids` >= 1 via `authorizeQAEffectiveKBIDs`) | `orchestrator.Client`; Go rewrites body (`kb_id=nil`, `kb_ids=effectiveKBIDs`) & strips query scope; Python verifies token + `scope_hash` + live `verify(checkpoint="pre_llm")` before outbound LLM. |
| 2 | `POST /api/internal/docqa/deep-research` | `docqa_native.go::buildNativeDeepResearchHandler` (`POST /api/docqa/deep-research`) | `user` | `"qa:ask"` | KB-scoped (`kb_ids` >= 1 via `authorizeQAEffectiveKBIDs`) | `orchestrator.Client`; Go rewrites body (`kb_id=nil`, `kb_ids=effectiveKBIDs`) & strips query scope; Python verifies token + `scope_hash` + live `verify(checkpoint="pre_llm")` before retrieval/outbound LLM steps. |
| 3 | `GET /api/internal/docqa/health` | External `GET /api/docqa/health` (`docqa_native.go::buildNativeDocQAHealthHandler`) OR Go server-internal health prober | `user` (external) OR `system` (internal prober ONLY) | `"monitor:read"` (`user`) / `"system:docqa:health"` (`system`) | Global (`"" \| "" \| ""`) | **Strict non-escalation rule (`BLOCKER-5A-04`)**: External `/api/docqa/health` MUST ONLY mint `plane="user"` (`perm="monitor:read"`). Even under `RBACEnforceBusinessAPI=false`, unauthenticated external `/api/docqa/health` MUST NEVER mint `plane="system"` (`401 MISSING_USER_CONTEXT` when `InternalAuthEnforce=true`). Only Go server-internal probe helper (e.g. `probePythonDocQAHealthInternal`) may mint `plane="system"` (`perm="system:docqa:health"`). **When `probe_llm=true`**: `internal_doc_qa_health` (`doc_qa_internal.py:82` → `doc_qa_service.py:598`) MUST pass `verify(checkpoint="pre_llm")` (`user` `"monitor:read"` or `system` `"system:docqa:health"` with `SystemGovernanceEnabled=true`) BEFORE invoking `_request_llm_json`. Exempt from rate limit (`DEFAULT_RATE_LIMIT_EXEMPT_PATHS`). |
| 4 | `POST /api/internal/docqa/retrieval-diagnostics` | `admin_qa_diagnostics_native.go::buildAdminRetrievalDiagnosticsHandler` (`POST /api/v1/admin/qa/retrieval-diagnostics`) | `user` | `"qa:ask"` | KB-scoped (`kb_ids` >= 1 via `authorizeQAKBScopedRequest`) | `proxy.Client` (sanitized request, no user `Authorization`, query scope stripped, body `kb_id=nil`, `kb_ids=effectiveKBIDs`); Python verifies token + `scope_hash`. |
| 5 | `POST /api/internal/nl2cypher` | `nl2cypher_native.go::buildNativeNL2CypherGenerateHandler` (`POST /api/nl2cypher`) | `user` | `"nl2cypher:use"` | KB-scoped (`kb_ids` >= 1 via `authorizeQAEffectiveKBIDs`) | `orchestrator.Client`; Go rewrites body (`kb_id=nil`, `kb_ids=effectiveKBIDs`) & strips query scope; Python verifies token + `scope_hash` + live `verify(checkpoint="pre_llm")` before outbound LLM. |
| 6 | `POST /api/internal/vector/delete-doc` | `documents_native.go::requestVectorCleanup` (`DELETE /api/documents/{doc_id}`) | `user` | `"kb:delete"` | KB-scoped (`tenant_id=kb.TenantID`, `project_id=kb.ProjectID`, `kb_ids=[kb.ID]`) | `orchestrator.Client`; Python `internal_vector_delete_doc` runs `resolve_request_scope(request, payload)` (`tenant_id`/`project_id`/`kb_id` parity required) + verifies token + `scope_hash`. |
| 7 | `POST /api/internal/jobs/wake` | `admin_jobs_native.go::nudgePythonJobWorker` (`/api/v1/admin/jobs/*`, `/api/graph/build`, etc.) | `system` | `"system:jobs:wake"` | Global (`"" \| "" \| ""`; optional `actor_uid` audit-only) | `proxy.Client` (sanitized); wake ONLY signals worker loop and NEVER authorizes individual queued `admin_jobs` execution (§5.3). |

### 4.3 Non-Spoofable Job Execution Plane & Anti-Escalation Matrix (`BLOCKER-5A-02`, `F-A05`)

1. **Authoritative Server-Owned Column**: Add `execution_plane VARCHAR(20) NOT NULL DEFAULT 'user'` (plus PG check constraint `chk_admin_jobs_execution_plane CHECK (execution_plane IN ('user', 'system'))`, **NO secondary index**; SQLAlchemy `AdminJob` declares `server_default=text("'user'")` per `ADV-5A-01`).
2. **Public HTTP Input Stripping & Hardcoded `"user"` Plane**:
   - ALL public HTTP job creation/retry entrypoints (`admin_jobs_native.go` `/api/v1/admin/jobs/build-graph`, `/clear-kb`, `/reindex`, `/reindex-chunks`, `/:retry`, and `documents_native.go` `/api/graph/build`) MUST unconditionally delete reserved keys (`"plane"`, `"execution_plane"`, `"system_maintenance"`, `"requested_auth_version"`) from user-decoded JSON `payload` maps AND hardcode `ExecutionPlane = "user"` at `adminstore` ingress.
3. **Sole Trusted System-Maintenance Path**:
   - Only a dedicated non-HTTP server-side Go constructor (`adminstore.CreateSystemMaintenanceJob`, rejected for `build_graph` and `reindex_chunks`, and failing closed if `SystemGovernanceEnabled == false`) may persist `execution_plane = "system"` on `clear_kb` / `reindex`, optionally storing `requested_by = actorOriginUID` for audit attribution.
4. **Worker Plane Enforcement (`backend/admin/services/job_service.py`)**:

| `job_type` | Allowed `execution_plane` | Required `perm` (`rbac_seed.go`) | Missing `requested_by` / Revocation Behavior (`F-A05`) |
|---|---|---|---|
| `build_graph` | `"user"` ONLY (reject `"system"` → `INVALID_EXECUTION_PLANE`) | `"graph:build"` | Requires `requested_by >= 1` AND `requested_auth_version >= 1` under `INTERNAL_AUTH_ENFORCE=true`. `requested_by == NULL` fails closed; NEVER falls back to `"system"`. |
| `reindex_chunks` | `"user"` ONLY (reject `"system"` → `INVALID_EXECUTION_PLANE`) | `"kb:write"` | Same fail-closed user requirement; NEVER falls back to `"system"`. |
| `clear_kb` | `"user"` (HTTP default) OR `"system"` (server constructor ONLY) | `"kb:delete"` (`user`) / `"system:cleanup:execute"` (`system`) | `"user"` with `requested_by == NULL` fails closed (`NEVER` falls back to `"system"`). `"system"` requires `SYSTEM_GOVERNANCE_ENABLED=true` (`F-A05-02`) and preserves `actor_origin_uid = requested_by` (`F-A05-03`). |
| `reindex` | `"user"` (HTTP default) OR `"system"` (server constructor ONLY) | `"job:manage"` (`user`) / `"system:cleanup:execute"` (`system`) | Same plane separation & kill-switch enforcement (`kb_id` optional). |

---

## 5. Authoritative Revocation Verification Endpoint & Mid-Execution Checkpoints

### 5.1 Go Endpoint: `POST /api/v1/internal/delegation/verify`

Mounted explicitly on Go `mux` in `go-backend/internal/httpserver/handlers.go` (outside `/api/v1/admin/*` so it never collides with `/api/v1/admin/auth/authorize` or `buildUnknownAdminHandler`), wrapped with `withRouteOwner("go-native", ...)`:

1. **Caller Authentication**: Verifies `X-Go-Internal-Token` strictly under §2–§3 (`Schema C`: `iss="graphinsight-python"`, `aud="graphinsight-go"`, `tok_type="internal_verifier"`, `plane="system"`, `perm="system:delegation:verify"`, `route="/api/v1/internal/delegation/verify"`, `method="POST"`, matching `X-Trace-Id`, non-empty `jti`). Fails closed (`401`/`403`/`503`) on missing/invalid/expired tokens or unconfigured `InternalServiceSecret`; NEVER accepts human JWTs (`ADMIN_SECRET_KEY`) or static `X-Go-*` headers.
2. **Request JSON Schema**:
   - `plane`: `"user"` or `"system"` (required)
   - `uid`: `int64` (`>= 1`, required when `plane == "user"`)
   - `sub`: `string` (optional cross-check against `admin_users.username`/`email` when `plane == "user"`; required `"system:*"` when `plane == "system"`)
   - `av`: `int64` (`>= 1`, required when `plane == "user"` and `AuthVersionEnforce == true`)
   - `perm`: `string` (required; non-empty)
   - `kb_ids`: `[]string` (normalized lowercase deduplicated)
   - `tenant_id`, `project_id`: `string` (optional scope parent constraints)
   - `actor_origin_uid`: `*int64` (optional human origin attribution on `plane == "system"`; NEVER elevates `user` operations or satisfies `system` checks)
   - `job_id`: `*int64` (optional; for structured diagnostics/audit)
   - `checkpoint`: `string` (`"pre_llm"`, `"job_claim"`, `"pre_extract"`, `"pre_file_delete"`, `"pre_graph_clear"`, `"pre_projection_write"`, `"pre_index_ddl"`, `"job_pre_write"`)
   - `trace_id`: `string`
3. **Response Contract**:
   - **Caller / Verifier Outage**: HTTP `401`/`403` (bad caller token) or HTTP `503` `AUTHZ_UNAVAILABLE` (nil store, DB error, or invalid `InternalServiceSecret`).
   - **Authoritative Domain Decision**: HTTP `200` JSON `{"code": 200, "message": "ok", "data": {...}}` with fields: `valid` (`bool`), `error_code` (`""`, `"TOKEN_REVOKED"`, `"USER_INACTIVE"`, `"USER_NOT_FOUND"`, `"SUBJECT_MISMATCH"`, `"PERMISSION_DENIED"`, `"KB_NOT_FOUND"`, `"KB_ARCHIVED"`, `"KB_CROSS_SCOPE"`, `"KB_ACCESS_DENIED"`, `"MISSING_AUTH_VERSION"`, or `"SYSTEM_GOVERNANCE_REVOKED"`), `reason`, `plane`, `uid`, `auth_version`, `effective_kb_ids`.

### 5.2 Single-Transaction Snapshot Reader: `adminstore.Client::VerifyUserDelegation`

Executes inside ONE PostgreSQL **`sql.LevelRepeatableRead, ReadOnly: true`** transaction (`c.db.BeginTx(ctx, ...)`):

1. **System Plane (`req.Plane == "system"`)**:
   - Reject if `req.Sub` lacks `"system:"` prefix or is not an allowlisted system principal, or if `req.Perm` is not an allowlisted `"system:*"` capability (`"system:cleanup:execute"`, `"system:jobs:wake"`, `"system:docqa:health"`).
   - Check `SystemGovernanceEnabled`; if `false`, return `valid=false, error_code="SYSTEM_GOVERNANCE_REVOKED"` (`F-A05-02`).
   - If `len(req.KBIDs) > 0`, verify target KB exists (`knowledge_bases`) without substituting user identity.
2. **User Plane (`req.Plane == "user"`)**:
   - Require `req.UID >= 1`. Query `admin_users` by `id = $1`:
     `SELECT id, username, email, is_active, auth_version FROM admin_users WHERE id = $1`
   - `sql.ErrNoRows` → `valid=false, error_code="USER_NOT_FOUND"`.
   - `!isActive` → `valid=false, error_code="USER_INACTIVE"`.
   - **Subject parity (`ADV-5A-02`)**: If `req.Sub != ""`, match case-insensitively against unique `admin_users.username` OR `admin_users.email` (`!strings.EqualFold(req.Sub, username) && !strings.EqualFold(req.Sub, email)` → `valid=false, error_code="SUBJECT_MISMATCH"`), mirroring `admin_jwt.go` / `users.go` subject resolution.
   - Validate `auth_version` (using `validateUserAuthVersion`-aligned logic): if `!dbAuthVersion.Valid || dbAuthVersion.Int64 < 1` return store error (HTTP `503`); if `req.AuthVersion < 1` (when `AuthVersionEnforce`) → `MISSING_AUTH_VERSION` / `TOKEN_REVOKED`; if `dbAuthVersion.Int64 != req.AuthVersion` → `valid=false, error_code="TOKEN_REVOKED"`.
   - If `c.rbacEnabled == true` (default `go_db` runtime): load `c.userPermissionBindingsTx(ctx, tx, user.ID)` in the **same RR-RO transaction**.
     - If `len(req.KBIDs) == 0`: evaluate `evaluatePermissionBindings(bindings, req.Perm, scopeMap, c.failOpenWhenUnbound)`. Denied → `valid=false, error_code="PERMISSION_DENIED"`.
     - If `len(req.KBIDs) > 0`: for every `kbID` in `req.KBIDs`, read `knowledge_bases` inside the same RR-RO TX (`Missing → KB_NOT_FOUND`, `status != "active" → KB_ARCHIVED`, mismatched `tenant_id`/`project_id` → `KB_CROSS_SCOPE`), then evaluate `evaluatePermissionBindings(bindings, req.Perm, kbScopeMap, c.failOpenWhenUnbound)`. Any denied KB → `valid=false, error_code="KB_ACCESS_DENIED"`.
   - Commit read-only transaction before returning `valid=true`.

### 5.3 Interactive & Worker Checkpoints + Atomic Job Attribution (`BLOCKER-5A-03`, `BLOCKER-5A-04`)

1. **Interactive Python Capabilities (`docqa`, `deep-research`, `nl2cypher`, `docqa/health?probe_llm=true`)**:
   - **Pre-Execution Ingress**: Verify `X-Go-Internal-Token` signature, `now < exp`, `route`/`method`/`tid`, non-empty `jti`, `scope_hash`, `plane`, and `perm`.
   - **Pre-Model Outbound Checkpoint (`F-A01`)**: Immediately before dispatching outbound LLM requests (`docqa`, `deep-research`, `nl2cypher`, and `docqa/health` ONLY when `probe_llm=true`), Python invokes its injectable verifier (`POST /api/v1/internal/delegation/verify`, `checkpoint="pre_llm"`).
   - Verifier `valid == false` or `GO_INTERNAL_VERIFY_URL` error/timeout/5xx → abort fail-closed BEFORE outbound LLM call (`0` unauthorized model requests).
2. **Schema Placement & Atomic `(requested_by, requested_auth_version)` Attribution (`BLOCKER-5A-03`)**:
   - **`jobColumns` / `scanJobItem` Ordering (`go-backend/internal/adminstore/jobs.go`)**: Insert `requested_auth_version` and `execution_plane` immediately after `requested_by` and **BEFORE `targets_hash`**, keeping `targets_hash` (`*sql.NullString`) as the final column asserted by `go-backend/internal/adminstore/jobs_test.go:130-146::TestJobColumnsAndScanTargetsStayAligned`.
   - **Atomic Enqueue / Retry / Reset Pair**: On `CreateJob`, `EnqueueReindexChunks`, `RetryJob`, and `resetReindexJob` (`jobs.go`, `reindex_queue.go`):
     - When `AuthVersionEnforce == true` on a user-plane HTTP call (`admin_jobs_native.go`, `documents_native.go`), Go resolves `(OperatorID, OperatorAuthVersion)` atomically from verified caller `authVersionCheckFromContext` (failing closed `401 TOKEN_REVOKED` before mutation if absent).
     - `RetryJob` (`jobs.go:223`) and `resetReindexJob` (`reindex_queue.go:307-324`) MUST update `requested_by` AND `requested_auth_version` atomically as an indivisible pair whenever `OperatorID` / `OperatorAuthVersion` are updated (and reject updating `requested_auth_version` with `requested_by` left stale or vice versa), while preserving `ExecutionPlane = "user"`. Legacy offline/P6 callers with `AuthVersionEnforce == false` (`RequireAuthVersion == false`) may leave `requested_auth_version = NULL` without breaking `TestP6GoWrite*` (`ADV-5A-01`).
3. **In-Executor Mid-Flight Checkpoints (`job_service.py` → `job_runtime.py`, `BLOCKER-5A-04`)**:
   - Thread an optional injectable callback `verify_checkpoint: Optional[Callable[[str], None]] = None` from `JobService.run_job` → `_execute_job_logic_with_guardrails` → `execute_job` (`backend/services/job_runtime.py:90`) → each runner (`execute_build_graph`, `execute_clear_kb`, `execute_reindex_chunks`, `execute_reindex`), raising non-retriable `JobAuthorizationRevokedError` on denial/outage (`admin_jobs.status = "failed"`, `error_code = "AUTHORIZATION_REVOKED"`, `0` auto-retries):
     - **`job_claim`**: Before starting worker execution on claimed row.
     - **`execute_build_graph`**: Inside `DocumentGraphService.build_graph` via `verify_checkpoint("pre_extract")` prior to LLM extraction batches and prior to each document Neo4j/Milvus projection commit.
     - **`execute_clear_kb`**: `verify_checkpoint("pre_file_delete")` immediately before the `file_path.unlink()` loop (`job_runtime.py:254-265`), and `verify_checkpoint("pre_graph_clear")` immediately before `DocumentGraphService().clear_document_graph(kb_id)` (`job_runtime.py:271`).
     - **`execute_reindex_chunks`**: Inside `chunk_projection_reindex.reindex_chunks` via `verify_checkpoint("pre_projection_write")` immediately prior to Neo4j `MERGE` / Milvus `upsert` batches (`chunk_projection_reindex.py:226,376`).
     - **`execute_reindex`**: `verify_checkpoint("pre_index_ddl")` immediately prior to `DROP INDEX` / `CREATE FULLTEXT INDEX` (`job_runtime.py:315-316`).
     - **`job_pre_write`**: In `job_service.py` immediately prior to final `JOB_STATUS_SUCCEEDED` state commit.

---

## 6. Preserved Invariants, Header/Body/Query Canonicalization & Compatibility Guarantees

### 6.1 Preserved Route Surfaces, Frozen Files & Boundary Guards

1. **Exact 7-Path Python Internal Inventory**: `backend/tests/check_python_internal_route_inventory_unit.py` (`EXPECTED_INTERNAL_PATHS`) MUST remain identically the 7 `/api/internal/*` routes listed in §4.2.
2. **Zero Public Python Route Restoration**: `check_unified_route_mounts_unit.py`, `check_business_public_routes_removed_unit.py`, and `check_admin_public_routes_removed_unit.py` stay green; `POST /api/v1/internal/delegation/verify` lives on **Go** (`/api/v1/internal/*`), never Python.
3. **Zero Go→Python Authorize Hop Regression**: `backend/tests/check_migration_cleanup_guards.py::test_go_authz_does_not_call_python_authorize` (forbidding `PythonBackendBaseURL`, `/api/v1/admin/auth/authorize`, `X-Go-Authz` etc. in `go-backend/internal/authz/client.go`, `authz_middleware.go`, `server.go`) MUST pass unchanged.
4. **Rate-Limit Exemption**: `/api/internal/docqa/health` remains in `DEFAULT_RATE_LIMIT_EXEMPT_PATHS` (`backend/core/middleware.py` & `check_rate_limit_exempt_unit.py`).
5. **Stage 2 & P6 Compatibility (`ADV-5A-01`)**: `config_offline_reader.go`, `config_authz_facts.go`, `rbac_seed.go`, and `client_test.go` remain unmodified; Stage 4 `auth_version` invariants stay intact; `check_m5_p6_disposable_pg.py` stays green (`AdminJob.execution_plane` declares SQL `server_default=text("'user'")` so legacy `INSERT`s omitting `execution_plane` in `p6_disposable_pg_driver.py` succeed, zero secondary indexes on new columns, and `TestP6GoWrite*` uses non-enforcing `AuthVersionEnforce=false`).
6. **Guard Compliance for New Python Scripts (`ADV-5A-01`)**: Any new migration/test file under `backend/tests/check_*.py` building SQLAlchemy engines MUST comply with `check_migration_cleanup_guards.py` AST rules (`GRAPHINSIGHT_BACKEND_ENV_FILE`, `ADMIN_DATABASE_URL`, explicit `engine.dialect.name` guard, and non-shared container/port isolation for disposable PG checks).
7. **Boundary Guard Updates Scoped to Contract Migration**: `check_docqa_internal_route_unit.py`, `check_nl2cypher_internal_route_unit.py`, and `check_unified_backend_mode.py` must be updated in Step 5B so they test that `INTERNAL_AUTH_ENFORCE=true` rejects static headers alone (`401 MISSING_INTERNAL_TOKEN`) and accepts validly signed `X-Go-Internal-Token` tokens.

### 6.2 Strict Header, Body & Query Sanitization on Go → Python Internal Calls (`BLOCKER-5A-01`)

Before signing `X-Go-Internal-Token` and forwarding ANY Go request to Python `/api/internal/*`:

1. **Header Stripping**: Explicitly remove inbound client `Authorization`, `X-Go-Internal-Token`, `X-Go-Orchestrator`, `X-Go-Proxy`, `x-authz-permission`, `x-authz-reason`, `x-auth-user-id`, `x-auth-user-name`, and `x-auth-user-email` before setting Go-authoritative values and Go-signed `X-Go-Internal-Token`:
   - `orchestrator_handlers.go::buildForwardHeaders` & `buildScopedForwardHeaders` (remove `"Authorization": r.Header.Get("Authorization")`).
   - `admin_qa_diagnostics_native.go::buildAdminRetrievalDiagnosticsHandler` (construct sanitized headers instead of copying `r.Header`).
   - `admin_jobs_native.go::nudgePythonJobWorker` (construct clean `wakeReq` without copying `r.Header`).
   - `proxy/client.go::Capture` (unconditionally delete `Authorization` and client `X-Go-Internal-Token` when targeting `/api/internal/*`, overriding legacy `PYTHON_BACKEND_FORWARD_AUTH=true` while preserving `orchestrator/client_test.go` and `proxy/client_test.go`).
2. **Narrowed JSON Body Canonicalization (`docqa_native.go`, `nl2cypher_native.go`)**:
   - Mirror `admin_qa_diagnostics_native.go:81-83`: inside `buildNativeDocQAHandler`, `buildNativeDeepResearchHandler`, and `buildNativeNL2CypherGenerateHandler`, unconditionally rewrite forwarded payload `KBID = nil` and `KBIDs = effectiveKBIDs` and re-marshal `forwardBody` after `authorizeQAEffectiveKBIDs` succeeds (even when `ReasoningProfile` was already provided). Verified compatible with `orchestrator_handlers_test.go` (`TestDocQA*` / `TestDeepResearch*` / `TestOrchestratorNL2CypherRoutes`).
3. **Scoped Query Sanitization (`orchestrator_handlers.go`)**:
   - On KB-scoped internal forwards (`/api/internal/docqa`, `/api/internal/docqa/deep-research`, `/api/internal/nl2cypher`), strip `kb_id`, `kb_ids`, `tenant_id`, and `project_id` from forwarded `rawQuery` (preserving non-scope flags such as `probe_llm` on health routes) so Python `query_scope_map` (`backend/api/internal_access.py:58-65`) cannot raise `KB_CROSS_SCOPE` against Go's narrowed `effectiveKBIDs`.

---

## 7. DB-First Rollout, Migration CLI & Explicit `NOT_PROVED` Boundaries

### 7.1 Additive DB-First Migration & Rollout Sequence (`BLOCKER-5A-03`)

1. **Migration Script (`backend/admin/migrate_add_job_auth_version.py`)**:
   - Standard CLI matching `migrate_add_auth_version.py`: `--action migrate|rollback` and `--dry-run`.
   - `--action migrate`: idempotently adds `requested_auth_version BIGINT NULL`, `execution_plane VARCHAR(20) NOT NULL DEFAULT 'user'`, and PG check constraint `chk_admin_jobs_execution_plane CHECK (execution_plane IN ('user', 'system'))` (**NO secondary indexes**).
   - `--action rollback`: drops `chk_admin_jobs_execution_plane` (PG), `execution_plane`, and `requested_auth_version` cleanly.
   - Paired with `backend/tests/check_migrate_add_job_auth_version_rollback_unit.py` wired into `backend/tests/run_migration_rollback_smoke.py`.
2. **Strict DB-First Rollout Sequence**:
   - **Step 1**: Provision distinct `INTERNAL_SERVICE_SECRET` (`!= ADMIN_SECRET_KEY`) to Go & Python env config.
   - **Step 2 (DB First)**: Run `python backend/admin/migrate_add_job_auth_version.py --action migrate` against target PG **BEFORE** deploying the new Go binary that selects `requested_auth_version` and `execution_plane` in `jobColumns` (preventing SQLSTATE `42703`).
   - **Step 3**: Deploy Go binary (`jobColumns` + `POST /api/v1/internal/delegation/verify` + sanitized headers + `X-Go-Internal-Token`), then deploy/enable Python with `INTERNAL_AUTH_ENFORCE=true` and `GO_INTERNAL_VERIFY_URL`.
   - **Rollback**: Revert Python & Go binaries to pre-`040.03` versions BEFORE running `migrate_add_job_auth_version.py --action rollback`.

### 7.2 Explicitly Out-of-Scope / `NOT_PROVED` Boundaries

The following items are **NOT implemented, claimed, or proved** by `GI-WO-040.03` (Step 5A or planned Steps 5B–5C):

1. **Formal `C-AUTH` / `C-CAP` / `C-GEN` Personal Signoffs & Readiness Ledger**: Formal contract acceptance signatures and `ORDER_EXECUTION_LEDGER.json` readiness gating per `DEPENDENCY_GAP_AUDIT_040_03.md`.
2. **Signed Production `T_auth`, Lease & Queue Capacity Budgets (`C-CAP` / `N-030.02`)**: Default `60s` permit max TTL, `5s` skew, and `1500ms` verifier timeout are bounded engineering test defaults ONLY — NOT SLO-signed production values.
3. **Stateful Distributed `jti` Replay Store (`ADV-5A-02`)**: `jti` is mandatory for correlation/audit; stateful cross-node `jti` blacklisting/storage is out of scope of Stage 5B, mitigated via short `exp`, route/method/tid/`scope_hash` binding, and live `VerifyUserDelegation`.
4. **Generation Streaming Lifecycle (`G1` / `G2` / `N-060.*`)**: Multi-chunk SSE/stream persistence, `generation_epoch`, `StreamEvent` replay cursors, and supervisor takeover (`GENERATION_LOST`/`DEADLINE_EXCEEDED`).
5. **Physical OS/Socket Cancellation Proof Beyond Final Adapter Boundary (`A4` / `F-A01-03..08`)**: Already-flushed socket/vendor bytes cannot be atomically recalled once handed to the OS/external provider.
6. **Frontend Principal/KB/Request Epoch Isolation (`A5` / `SR-003`) & Multi-Node Distributed Clock Skew**: Verification targets single-host deterministic/injected clocks and offline/test LLM doubles.

---

## 8. Verification & Acceptance Oracle Matrix (`OV5-01`..`OV5-10`, For Steps 5B & 5C)

Every oracle ID below MUST be proved in Step 5B/5C across offline Go unit tests (`go test ./...`), Python boundary/unit suites (`run_unified_boundary_guards.py` under `netguard`, `run_migration_rollback_smoke.py`), and disposable `postgres:16-alpine` integration verification before `GI-WO-040.03` acceptance:

| Oracle ID | Failure Fixture / Clause | Setup & Trigger | Required Positive & Negative Assertions | Target Verification Layer |
|---|---|---|---|---|
| `OV5-01` | §A1 Static header rejection | Hit all 7 Python `/api/internal/*` routes & Go `POST /api/v1/internal/delegation/verify` with: (a) missing `X-Go-Internal-Token`, (b) static `X-Go-Orchestrator: graphinsight-go` / `X-Go-Proxy: graphinsight-go` only, (c) human JWT signed with `ADMIN_SECRET_KEY` placed in `X-Go-Internal-Token` or `Authorization`. | All rejected fail-closed (`401`/`403`: `MISSING_INTERNAL_TOKEN` / `INVALID_INTERNAL_TOKEN`); `0` capability/verify handlers execute. | Python unit (`TestClient`) + Go `httpserver` unit |
| `OV5-02` | §6.2 Header, body & query canonicalization | Send Go public requests across all forwarded routes carrying user `Authorization`, spoofed `X-Go-Internal-Token`/`x-auth-*`, AND send multi-KB narrowed requests (`kb_ids=["kb-a","kb-b"]` authorized only to `["kb-a"]`, including `?kb_ids=kb-a,kb-b`). | Upstream observes valid `X-Go-Internal-Token`, `Authorization == ""`, rewritten body (`kb_id` omitted, `kb_ids=["kb-a"]`), query scope stripped, `scope_hash` matching Python `resolve_request_scope`, and `0` `KB_CROSS_SCOPE` failures. | Go `httpserver` + Python `TestClient` integration |
| `OV5-03` | §3.3 Strict decoder & key separation | Feed tokens with `alg=none`, tampered HMAC, `InternalServiceSecret == AdminSecretKey`, empty secret (`InternalAuthEnforce=true`), missing `jti`, `exp - iat > max_ttl`, `bool` `True` for `uid`/`av`/`actor_uid` in Python, `uid <= 0`, `av <= 0`, mismatched `route`/`method`/`tid`, mismatched `scope_hash`, and `"system:"` sub on `plane="user"`. | Secret misconfig fails closed (`503 INTERNAL_AUTH_UNAVAILABLE`); all malformed/substituted tokens fail (`401`/`403`); strict non-bool int64 enforcement holds in both Go and Python. | Go unit + Python offline unit |
| `OV5-04` | §4 Complete 7-route perm, `vector/delete-doc` & `docqa/health` | Exercise all 7 routes: test exact `rbac_seed.go` perms (`nl2cypher:use`, `kb:delete`, `monitor:read`), `vector/delete-doc` header/body tenant+project+kb parity, unauthenticated `GET /api/docqa/health` under `RBACEnforceBusinessAPI=false`, internal `system:docqa:health`, and `probe_llm=true` revocation before `_request_llm_json`. | Exact RBAC perms enforced; `vector/delete-doc` rejects header/body KB mismatch (`KB_CROSS_SCOPE`); unauthenticated `/api/docqa/health` NEVER auto-mints `plane="system"` (`401`); `probe_llm=true` checks `pre_llm` before LLM probe. | Go `httpserver` + Python offline unit |
| `OV5-05` | §5.1–§5.2 Live PG verify & snapshot | Seed user (`uid`, `av=1`), KB, and RBAC binding in disposable `postgres:16-alpine`; verify `POST /api/v1/internal/delegation/verify` valid (`200 valid=true`), then mutate: (a) `is_active=false`, (b) `auth_version` bump, (c) RBAC delete/narrowing, (d) KB archived/wrong tenant, (e) case-folded `sub` mismatch. | Live DB check immediately returns `200 valid=false` (`USER_INACTIVE` / `TOKEN_REVOKED` / `PERMISSION_DENIED` / `KB_ACCESS_DENIED` / `KB_ARCHIVED` / `SUBJECT_MISMATCH`) inside single RR-RO snapshot; stale token succeeds `0` times after commit. | Go + disposable `postgres:16-alpine` integration |
| `OV5-06` | `F-A01` Pre-LLM fail-closed check | Configure `docqa` / `deep-research` / `nl2cypher` with an LLM test double capturing calls: (a) return `valid=false` (`TOKEN_REVOKED` / `KB_ACCESS_DENIED`) from verifier before LLM call, (b) return `503` / connection failure / timeout from verifier. | Requests abort fail-closed (`401`/`403` on revocation, `503 AUTHZ_UNAVAILABLE` on outage); captured outbound LLM call count `== 0`. | Python offline unit + Go↔Python HTTP integration |
| `OV5-07` | §5.3 In-executor job revocation & atomic reset | Enqueue `build_graph`/`clear_kb`/`reindex_chunks` with `(requested_by, requested_auth_version)`; test atomic `(requested_by, requested_auth_version)` reset on `RetryJob`/`resetReindexJob`; inject revocation at `job_claim`, `pre_extract`/`pre_file_delete`/`pre_projection_write`/`pre_index_ddl`, and `job_pre_write`. | Mid-flight revocation halts runner immediately BEFORE file unlink / Neo4j / Milvus writes, marks `admin_jobs.status = "failed"` (`AUTHORIZATION_REVOKED`, `0` auto-retries), preserves `requested_by`, writes `0` projection changes, and never leaves mismatched `(requested_by, requested_auth_version)`. | Python `job_service`/`job_runtime` + Go `adminstore` + disposable PG |
| `OV5-08` | `F-A05-01..03` Non-spoofable `execution_plane` & separation | Test: (a) HTTP `/api/v1/admin/jobs/*` payload attempting `"plane":"system"` / `"execution_plane":"system"` / `"system_maintenance":true` spoofing, (b) `user` job with `requested_by=NULL` or revoked user `build_graph`, (c) `CreateSystemMaintenanceJob` `clear_kb` succeeds with `actor_origin_uid` when `SYSTEM_GOVERNANCE_ENABLED=true` and halts (`SYSTEM_GOVERNANCE_REVOKED`) when `false`. | Public HTTP strips spoofed keys and always writes `execution_plane="user"`; `requested_by=NULL` user jobs fail closed and never escalate to `system`; `build_graph`/`reindex_chunks` reject `execution_plane="system"`; disabled `SystemGovernanceEnabled` executes `0` cleanup deletions. | Go + Python unit + disposable PG integration |
| `OV5-09` | `F-A01-03/04/05` Clock boundary & skew | Inject synthetic clock (`now`) into Go & Python decoders: test `now = exp - 1`, `now = exp`, `now = exp + 1`, and dropped notification delivery without permit extension. | Accepted strictly at `now < exp`; rejected at `now == exp` AND `now > exp` (`INTERNAL_TOKEN_EXPIRED`), proving `clock_skew` never extends `exp`. | Go unit + Python offline unit |
| `OV5-10` | §6.1 Regression, migration & P6 parity | Run `go test ./...` (`TestJobColumnsAndScanTargetsStayAligned`), `backend/tests/run_unified_boundary_guards.py` (with updated `docqa`/`nl2cypher` internal checks & AST guard compliance), `backend/tests/run_migration_rollback_smoke.py` (`migrate_add_job_auth_version.py`), `check_python_internal_route_inventory_unit.py`, `check_m5_p6_disposable_pg.py`, and SHA-256 check on Stage 2 frozen files. | All suites exit `0`; `targets_hash` remains final `jobColumns` field; `AdminJob` rollback drops `requested_auth_version` + `execution_plane` cleanly with `0` secondary indexes; exact 7 `/api/internal/*` paths & Stage 2 hashes unchanged. | Offline Go/Python CI + disposable PG (`P6`) |
