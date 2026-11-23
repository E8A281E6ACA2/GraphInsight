# Stage 5 Step 5D Independent Non-Author Post-Implementation Review (`GI-WO-040.03` / `N-040.03`)

- **Review Role**: Independent Non-Author Reviewer (`gi_nonauthor_reviewer`, `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`)
- **Coordinator**: `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`
- **Author (`gi_operator`)**: `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`
- **Independent QA (`gi_independent_qa`)**: `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`
- **Audit Mode**: Strictly Read-Only Code, Evidence & Integrity Audit (no edits to audited files, no Docker/SQL/build/test execution)
- **Target Worktree (`$WT5`)**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-gi040-03-delegation` (`HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa`, detached, `88` status entries)
- **Final Verdict**: **`ACCEPT_BOUNDED_STAGE5_040_03_DELEGATION`**

---

## 1. Authoritative Input Bindings & Cryptographic Integrity Verification

All authoritative inputs, author manifests, QA manifests, worktree deliverables, and prior-stage frozen artifacts were independently verified on remote host `yuanhuan@10.200.37.122`:

| Artifact | Path | Bytes | Verified SHA-256 | Integrity |
| :--- | :--- | ---: | :--- | :--- |
| Accepted Contract V2 | `docs/system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md` | 58260 | `f0fcf1015df947d2344d1c05be9c78314a73b3decd97e1a65f5b2da80d01afd0` | EXACT MATCH |
| Pre-Code Review V2 | `docs/system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_V2_20261122.md` | 11535 | `9f7df37b32b4464996d1e806ec27a288370d6313c2711613f84d3558a88f17fc` | EXACT MATCH |
| Author Delivery | `docs/system-redesign/prep08/GI040_03_INTERNAL_DELEGATION_IMPLEMENTATION_DELIVERY.md` | 11773 | `8aa4b7383671dd66597b0e8df8b4c8d8940f70fb4cc4f1808bfee15a11df27eb` | EXACT MATCH |
| Author Evidence Manifest | `docs/system-redesign/prep08/gi040-03-author-evidence-20261122/MANIFEST.json` | 26677 | `894144064e2f34cec0befe7e6bb395a1a8a26a53355b195de8b073ed82cc1691` | `63/63` entries OK |
| Independent QA Report | `docs/system-redesign/prep08/GI040_03_INTERNAL_DELEGATION_INDEPENDENT_QA.md` | 15744 | `acfdfe564384fb8c9ab44225ff4c1ce0efd6c1b62abe9f1ceaace1178a00762b` | EXACT MATCH |
| Independent QA Manifest | `docs/system-redesign/prep08/gi040-03-qa-evidence-20261122/QA_MANIFEST.json` | 2766 | `e046e2636191e56eecc0aba7e3645d3325b21160921c5f2a951a1cef6326fb88` | `18/18` entries OK |

### 1.1 Worktree Isolation & Stage 2–4 Frozen File Parity

- **Main repository isolation**: `go-backend/`, `backend/`, and `frontend/` are completely clean (`""`). Only pre-existing `M docs/ENTERPRISE_ROADMAP_CHECKLIST.md` (`2026-11-22 18:21:16 +0800`, prior to Stage 5C QA) is modified.
- **Prior detached worktrees untouched**: `$WT3` (`38` entries) and `$WT4` (`52` entries) remain at `HEAD` `5291ecd81c22c1c639e126c4aee85dd0a83551aa` and unmodified; all 42 deliverables in `$WT5` (`88` entries) match `MANIFEST.json` and `integrity-verification.json` (`42/42`, 0 mismatches).
- **Stage 2–4 Frozen Files (`9/9` exact byte & SHA-256 parity between `$WT4` and `$WT5`)**:
  - `go-backend/internal/adminstore/config_offline_reader.go`: `17689` B (`04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`)
  - `go-backend/internal/adminstore/config_authz_facts.go`: `10492` B (`298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`)
  - `go-backend/internal/adminstore/retrieval_mode_cas.go`: `8600` B (`0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`)
  - `go-backend/internal/httpserver/retrieval_mode_input.go`: `3321` B (`22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748`)
  - `go-backend/internal/adminstore/client_test.go`: `16501` B (`db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed`)
  - `go-backend/internal/adminstore/configs.go`: `18326` B (`dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216`)
  - `go-backend/internal/adminstore/rbac_seed.go`: `5919` B (`5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b`)
  - `go-backend/internal/httpserver/admin_identity_contract_test.go`: `14470` B (`ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719`)
  - `frontend/tests/identity-client-offline.test.cjs`: `9995` B (`98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940`)

---

## 2. Independent Code & Contract V2 Conformance Audit

Audited all `42` Stage 5B source/test deliverables in `$WT5` (`8` new source/test files + `34` modified files relative to `$WT4`).

### 2.1 Stage 5B Added Source & Test Deliverables (Verified Exact SHA-256)

| File | Bytes | Verified SHA-256 | Role |
| :--- | ---: | :--- | :--- |
| `go-backend/internal/adminstore/delegation.go` | 8519 | `4f7184efe1440c34228b97c9b91bbd0be6de867ebaec858bb158317fba06b258` | Live delegation verification store (PG query + RBAC/KB checks) |
| `go-backend/internal/httpserver/internal_delegation.go` | 24154 | `5c25177040ae10d66772c166a34b0cba47bb639d30ad07b1d29f6511b439b666` | Schema A/B/C JWT sign/verify, scope hash, verify endpoint |
| `go-backend/internal/httpserver/internal_delegation_http_test.go` | 28184 | `bf13178d225b140d6962f22072978e3805f8b70a9fc331af011b56be7fbd36c9` | Offline HTTP unit suite (tokens, canonicalization, verify endpoint, jobs) |
| `go-backend/internal/httpserver/internal_delegation_l2_pg_test.go` | 14280 | `8a938ea199f43342adef1a7a16960dd990bc0701a314a2cf5f03b4cd16c4b7a4` | Real PG16 L2 test for delegation verify, job `auth_version` & planes |
| `backend/admin/migrate_add_job_auth_version.py` | 6956 | `562f0bc3b3ce6a369014ab67b5cda21d99732e7d2795fbcee757977f0bfbe68a` | `admin_jobs.requested_auth_version` & `execution_plane` migration |
| `backend/api/internal_delegation.py` | 28083 | `1b0f3184b6d0ae29b8104eebdd95108c0d521ec32fd74fb732468daf96848f27` | Python Schema A/B/C token verifier & live Go verifier client |
| `backend/tests/check_internal_delegation_unit.py` | 32268 | `b985b2e785ff135cecc3dc753484fa39e3f9100b536fe78265c06bc7be4b2a4b` | Offline unit suite covering all 7 internal routes, `pre_llm`, worker |
| `backend/tests/check_migrate_add_job_auth_version_rollback_unit.py` | 5458 | `f8fa645e7b7f6604088cee3aadc000842a813b45e60f841e68d8abca935e443c` | Migration idempotency & SQLite rollback unit test |

### 2.2 Key Contract V2 Invariants & Pre-Code V2 Closures Verified

1. **Key Separation & Strict JWT Parsing**:
   - Go `validateInternalAuthSecret` (`go-backend/internal/httpserver/internal_delegation.go:136`) and Python `validate_internal_secret` (`backend/api/internal_delegation.py:192`) fail closed (`503 INTERNAL_AUTH_UNAVAILABLE`) when `InternalServiceSecret`/`INTERNAL_SERVICE_SECRET` is empty or matches `AdminSecretKey`/`ADMIN_SECRET_KEY` (constant-time equality check).
   - Go `VerifyInternalToken` (`go-backend/internal/httpserver/internal_delegation.go:342`) and Python `decode_and_verify_internal_token` (`backend/api/internal_delegation.py:248`) require canonical base64url segments (`_b64url_decode_strict`), explicit `{"alg":"HS256","typ":"JWT"}`, `hmac.Equal` / `hmac.compare_digest`, strict positive integer claims (`uid`, `av`, `actor_uid` rejecting booleans, floats, strings, `<=0`), `"system:"` prefix partitioning per plane, and strict `now >= exp` rejection without clock-skew grace (`OV5-09`).
   - Exact parity of `InternalScopeHash` (`go-backend/internal/httpserver/internal_delegation.go:168`) and `compute_scope_hash` (`backend/api/internal_delegation.py:210`) verified on canonicalized `(tenant_id, project_id, sorted unique lowercase kb_ids)`.
2. **All 7 Internal Python Capability Routes + Go Verify Endpoint Protected**:
   - Static trust headers (`X-Go-Orchestrator`, `X-Go-Proxy`, `x-auth-user-id`, `x-kb-id`, etc.) are rejected (`401 MISSING_INTERNAL_TOKEN`) across all 7 `/api/internal/*` Python routes (`docqa`, `docqa/deep-research`, `docqa/health`, `docqa/retrieval-diagnostics`, `nl2cypher`, `vector/delete-doc`, `jobs/wake`) and Go `/api/v1/internal/delegation/verify`.
   - `buildInternalDelegationVerifyHandler` (`go-backend/internal/httpserver/internal_delegation.go:649`) authenticates Python Schema C tokens (`system:python-capability` / `system:delegation:verify`) and executes live PostgreSQL checks via `VerifyUserDelegation`.
   - `requestVectorCleanup` (`go-backend/internal/httpserver/documents_native.go:82`) resolves the `"kb:delete"` delegation principal (`resolveDelegationPrincipal`, `internal_delegation.go:76`) and mints a KB-scoped Schema A token for `POST /api/internal/vector/delete-doc`.
3. **Canonical Header/Body/Query Forwarding (`ADV-5B-01`, `ADV-5B-02`)**:
   - `go-backend/internal/proxy/client.go` strips inbound `Authorization` and `X-Go-Internal-Token` on `/api/internal/*` even when `PythonBackendForwardAuth=true`.
   - `go-backend/internal/httpserver/orchestrator_handlers.go` strips `Authorization`, removes query scope parameters via `stripScopeQueryParams` (`:406`), and rewrites JSON KB scope via `canonicalizeKBScopedBody` (`:423`) using `map[string]interface{}` so optional payload fields (e.g., `document_ids`) are preserved.
   - `go-backend/internal/httpserver/authz_middleware.go::clearPropagatedAuthContext` (`:158`) removes client-supplied `x-authz-*`, `x-auth-user-*`, and `X-Go-*` headers before setting verified principal context.
   - `backend/api/internal_access.py::operator_id_from_headers` (`:172`) trusts `request.state.delegation.uid` under `INTERNAL_AUTH_ENFORCE=true`, ignoring spoofed headers.
4. **`docqa/health` Non-Escalation & Pre-LLM Live Check (`BL-5A-01`, `BL-5A-02`, `OV5-06`)**:
   - Public `GET /api/docqa/health` rejects unauthenticated callers (`401 MISSING_USER_CONTEXT`) even when `RBACEnforceBusinessAPI=false`, while server-internal probes use `SignSystemServiceToken` (`Schema B`).
   - `probe_llm=true` requires live verification before LLM probe; `docqa`, `docqa/deep-research`, and `nl2cypher` call `verify_delegation_live` (`internal_delegation.py:702`) before LLM execution (`pre_llm`), failing closed with `401 TOKEN_REVOKED` on revocation and `503 AUTHZ_UNAVAILABLE` on verifier outage with `0` LLM calls.
5. **Dual Execution Plane & `admin_jobs` `auth_version` Binding (`OV5-07`, `OV5-08`)**:
   - `backend/admin/migrate_add_job_auth_version.py` adds nullable `requested_auth_version` and `execution_plane VARCHAR(32) NOT NULL DEFAULT 'user'` with `CHECK (execution_plane IN ('user', 'system'))` and `0` secondary indexes.
   - Public job ingress strips reserved payload keys (`stripReservedJobPayloadKeys` in `admin_jobs_native.go:963`, `sanitizePublicJobPayload` in `adminstore/jobs.go:166`), pins `execution_plane='user'`, and binds `(requested_by, requested_auth_version)` atomically against active `admin_users` across `CreateJob`, `RetryJob`, `EnqueueReindexChunks`, `resetReindexJob`, `create_job`, and `retry_job`. System maintenance jobs (`CreateSystemMaintenanceJob`, `create_system_maintenance_job`) remain server-only.
   - Executor checkpoints (`job_claim`, `pre_doc_graph`, `pre_graph_write`, `pre_projection_write`) in `job_service.py`, `job_runtime.py`, `document_graph_service.py`, and `chunk_projection_reindex.py` revoke immediately with `JobAuthorizationRevokedError`, skip retries (`not isinstance(exc, JobAuthorizationRevokedError)`), and obey `SYSTEM_GOVERNANCE_ENABLED=false` (`403 SYSTEM_GOVERNANCE_REVOKED` / failed system jobs with `0` executions).

---

## 3. Non-Blocking Observation (`OBS-5D-01`)

- **`check_internal_delegation_unit.py` test-stub key omission**: In `backend/tests/check_internal_delegation_unit.py:386`, the test stub for `write_back_job_failure` returns `{"doc_ids": [], "status": "failed"}` without `"targets"`, `"updated"`, and `"current_moved"`. In production (`backend/services/chunk_projection_state.py:155`), `write_back_job_failure` always initializes and returns `{"targets": ..., "updated": ..., "current_moved": ..., "doc_ids": [...]}`. During offline test 7 (`reindex_chunks` `pre_projection_write` revocation) recorded in `qa-python-offline-units-and-smoke.log`, `backend/admin/services/job_service.py:435` raised and logged a non-fatal `KeyError: 'targets'` traceback when constructing the optional `kb_chunk_reindex_failed` log entry (after `AdminJob.status='failed'` and `job_failed` audit had already committed at lines 810–824). Because production `write_back_job_failure` always returns those keys, there is **no production security or correctness impact**; completing the test stub dictionary (or defensive `.get(...)` lookup in `job_service.py:435-437`) is minor follow-up hygiene only.

---

## 4. Independent Verification of Raw QA Evidence

Cross-checked QA's raw artifacts in `docs/system-redesign/prep08/gi040-03-qa-evidence-20261122/`:

- **Preflight & Post-QA Cleanup**: `qa-host-preflight.json` (`ok: true`) and `qa-cleanup-proof.json` (`ok: true`, `docker_ps_filter_gi040: []`, `lingering_processes: []`, `tmp_stage5_leftovers: []`, `post_qa_wt5_deliverables_checked: 42`, `post_qa_wt5_failures: []`, `post_qa_frozen_failures: []`, `secret_scan_hits: []`).
- **Go Offline (`-race`)**: `qa-go-test-race-offline.log` — `top_pass=334, sub_pass=754, total_pass=1088, skips=15, fails=0` across `8/8` tested packages (`4` `[no test files]`), matching `qa-go-gateway.stderr` (`3` bytes, zero `DATA RACE`).
- **Go L2 Real PG16**:
  - `qa-internal-delegation-l2-pg.log`: `TestInternalDelegationL2RealPG` `PASS (0.18s)`
  - `qa-auth-version-l2-pg.log`: `TestAuthVersionL2RealPG` `7/7` subtests `PASS (23.86s)`
  - `qa-retrieval-mode-l2-pg.log`: `TestRetrievalModeL2RealPG` `2/2` subtests `PASS (0.28s)`
- **PG16 Migration Cycle**: `qa-pg16-migrations-cycle.log` — `VERIFY migrate_add_auth_version full cycle OK` and `VERIFY migrate_add_job_auth_version full cycle + 0 secondary indexes OK`.
- **Python Offline Units & Migration Rollback Smoke**: `qa-python-offline-units-and-smoke.log` — `INTERNAL_DELEGATION_UNIT_OK`, `DOCQA_INTERNAL_ROUTE_UNIT_OK`, `NL2CYPHER_INTERNAL_ROUTE_UNIT_OK`, `PYTHON_INTERNAL_ROUTE_INVENTORY_UNIT_OK`, `JOB_WORKER_UNIT_OK`, and `run_migration_rollback_smoke.py` `SUMMARY total=10 failed=0` (`EXIT=0`).
- **Python Boundary Guards & Stage 5B AST Self-Check**:
  - `qa-python-stage5b-guard-selfcheck.log`: `STAGE5B_PY_GUARD_SELFCHECK files=25 db_findings=0 real_findings=0 go_authz_no_py_authorize=PASS`.
  - `qa-python-unified-boundary-guards.log`: `SUMMARY total=30 failed=1`, where the sole failure is `check_migration_cleanup_guards.py` flagging pre-existing `check_test_stack_reindex.py` and `check_test_stack_services.py` on `MAIN_HEAD` (`5291ecd81c22c1c639e126c4aee85dd0a83551aa`), independently corroborated against `qa-main-head-migration-cleanup-guard.log` (`29/30` remaining boundary guards pass cleanly).
- **Live Cross-Runtime Go↔Python + PG16 Adversarial Probes (`qa-live-delegation-adversarial-probes.json`)**: All `A1`–`A6` probes `"ok": true` on isolated ports (`pg=40077`, `py=52787`, `go=55825`), verifying token/type forgery rejection, cross-route & cross-scope blocking, header sanitization & `uid` immunity (`has_authorization_at_python=false`, `delegation_uid=2`, `resolved_operator_id=2`, `qa_trace_operator_id=2`), multi-KB narrowing with preserved `document_ids` (`narrowed_kb_ids=["kb-a"]`, `preserved_document_ids=["doc-1"]`), `pre_llm` revocation (`401 TOKEN_REVOKED`) & outage (`503 AUTHZ_UNAVAILABLE`) with `extra_llm_calls=0`, job plane pinning & checkpoints (`exec_calls=0, post_rev_writes=0`), and `SYSTEM_GOVERNANCE_ENABLED=false` kill switch.
- **Frontend Offline & TypeScript Checks**: `qa-frontend-offline-and-tsc.log` — `11/11` + `5/5` passed (`EXIT_CAS=0`), `EXIT_TSC_APP=0`, `EXIT_TSC_NODE=0`.

---

## 5. Explicit Verified vs. Bounded-Unverified Scope

- **Verified**: Cryptographic separation and strict validation across Go and Python (`Schema A/B/C`), all 7 internal Python routes + Go delegation verify endpoint, canonical forwarding & body/query sanitization, `docqa/health` fail-closed non-escalation, `pre_llm` revocation/outage gating (`0` LLM calls), PG16 `admin_jobs` migration & dual-plane attribution/checkpoints, live Go↔Python↔PG16 adversarial probes (`A1`–`A6`), Stage 2–4 L2/offline regression suites, and zero leftover test processes/containers/secrets.
- **Explicit Unverified Boundaries**:
  - Live external Neo4j, Milvus, and real upstream LLM provider invocations were not exercised in Stage 5C live QA (Neo4j pointed to unroutable `127.0.0.1:1`; offline unit doubles used for graph/vector/LLM execution).
  - Headless browser Playwright L3 E2E (`WT3` scope) was not re-run in Stage 5C; frontend offline unit tests and `tsc` verified zero drift.
  - Pre-existing `MAIN_HEAD` baseline debt in `check_test_stack_reindex.py` and `check_test_stack_services.py` flagged by `check_migration_cleanup_guards.py` remains outside `GI-WO-040.03` scope.

---

## 6. Final Verdict

**`ACCEPT_BOUNDED_STAGE5_040_03_DELEGATION`**

Stage 5B implementation (`$WT5`) and Stage 5C independent QA evidence satisfy accepted Contract V2 (`GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md`) and Pre-Code V2 Review (`GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_V2_20261122.md`) within the stated bounded scope, with zero open blockers and zero Stage 2–4 frozen regressions (`OBS-5D-01` recorded as non-blocking test-stub hygiene).
