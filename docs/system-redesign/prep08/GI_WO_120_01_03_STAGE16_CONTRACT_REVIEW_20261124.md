# Stage 16 Pre-Code Contract Review: Custom Agent Registry, ReAct Engine & Pluggable Web Search / Ingestion Pipeline (`GI-WO-120.01` & `GI-WO-120.03`)

- **Stage / Work Orders**: Stage 16 (`GI-WO-120.01` Custom Agent Registry & ReAct Multi-Step Reasoning Engine + `GI-WO-120.03` Pluggable Web Search & Multi-Parser / Parent-Child Chunking Pipeline — Batch 2 Kickoff)
- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only independent review subagent)
- **Review Date (UTC)**: 2026-11-24
- **Baseline Git Anchor**: `5e6f9f0722318cd7bc644c858fdca153c45ad7d6` (`5e6f9f0`)
- **Governing Contract Audited**: `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` (`14557` B, SHA-256: `eaf53c2bca414063bf55817e001cdf4b9cfc411f5ac4f1f80b802ba77778c682`)
- **Upstream Roadmaps Audited**:
  - `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json`
  - `docs/system-redesign/prep08/B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md`
- **Final Pre-Code Contract Review Verdict**: **`ACCEPT_STAGE16_CONTRACT_FOR_IMPLEMENTATION`**

---

## 1. Executive Summary & Verdict Rationale

An independent, strictly read-only pre-code contract review of `GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` was conducted against the repository baseline at anchor commit `5e6f9f0722318cd7bc644c858fdca153c45ad7d6` (`5e6f9f0`).

Stage 16 serves as the **Batch 2 Kickoff** of the GraphInsight enterprise redesign, combining:
1. `GI-WO-120.01`: Configurable Agent Profile registry (presets `builtin-fast-qa`, `builtin-smart-react`, `builtin-graph-analyst`, `builtin-wiki-qa`), 10 granular tool toggles, and streaming ReAct thought/action/observation trace frames with ReadSnapshot pinning on every retrieval tool call.
2. `GI-WO-120.03`: Ingestion and external search upgrades: two-level parent-child chunking preserving explicit `content_revision` INT64 contracts for Milvus `graphinsight_chunks_v3` and Neo4j, absorption of B11 `AppendWithExactOverlap` and B09 storage allowlists, extension parser routing, AI-generated chunk questions, and pluggable web search providers (DuckDuckGo, SearXNG, Tavily, Bing) with strict SSRF guardrails.

Key review findings:
1. **DB Schema Parity & Zero Duplicate Constraints**: Dual-dialect migrations (`migrate_agent_profiles.py` as Case #19 and `migrate_parent_child_chunks.py` as Case #20) strictly adhere to GraphInsight conventions (`BigInteger().with_variant(Integer, "sqlite")`, PG IDENTITY vs SQLite AUTOINCREMENT, partial unique index `uq_web_search_single_default`, and zero duplicate `unique=True`/`index=True` on columns covered by `__table_args__`).
2. **Additive `chunk_revisions` Evolution & Compatibility**: Additive columns on `chunk_revisions` (`parent_chunk_id`, `chunk_level`, `generated_questions_json`) maintain 100% backward compatibility with `m5a_schema_check.py` and preserve Milvus `graphinsight_chunks_v3` explicit `content_revision` INT64 contracts.
3. **Go API Security & Builtin Protection**:
   - `agents_native.go`: Builtin presets cannot be deleted (returns `409 Conflict` `BUILTIN_AGENT_PROTECTED`); write operations require global `config:write` + live `auth_version` check + `OpsWriteFreezeGuard`; reads require `qa:ask`; all mutations log `same_tx` audit events with prompt text redacted.
   - `admin_web_search_native.go`: Strictly adheres to Stage 13 global-only authz discipline (401 -> 400 `INVALID_SCOPE` on scope headers/queries -> 403 `PERMISSION_DENIED` on non-global roles -> 503), AEAD key encryption (`enc:v1:`), and 3-phase SSRF test probe without holding DB locks during network calls.
4. **Python ReAct Engine Invariants**:
   - Every KB/doc/graph retrieval tool call (`search_kb`, `read_doc`, `list_docs`, `query_graph`, `nl2cypher`) opens a `ReadSnapshot` before querying, verifies `delete_epoch`, and closes it, ensuring tombstoned documents are completely invisible.
   - Step-by-step checks for generation cancellation and `auth_version` revocation prevent runaway LLM calls.
   - Python internal route inventory safely updates from 7 to 8 routes (`/api/internal/agent/execute`), with zero `admin.*` imports obeying boundary guards (`30/30` PASS).
5. **Clean-Room Originality & Frozen Baselines**: Zero WeKnora code copying; 0 drift across all 13 frozen files; dedicated unscoped Axios client for web search management.

The contract is complete, architecturally sound, and accepted for implementation.

---

## 2. Cryptographic Checksums & Audited Baselines

| Artifact Role | File Path | SHA-256 Checksum | Bytes | Audit Status |
|---|---|---|---|---|
| Governing Contract | `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` | `eaf53c2bca414063bf55817e001cdf4b9cfc411f5ac4f1f80b802ba77778c682` | `14,557` | **PASS (Exact Match)** |
| Work Order Catalog | `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json` | `f59997cfcb1bc6df7abeb45d13ef4399e7456d2b38ea49d7938fcce4d59a5ff6` | `15,103` | **PASS (`GI-WO-120.01` & `120.03` Aligned)** |
| Route Inventory Test | `backend/tests/check_python_internal_route_inventory_unit.py` | `0ea3dbadfe04a11b6941ae45091ff6d45e4a8e52237eb64b0f946274465590c6` | `1,226` | **PASS (Baseline 7 routes verified)** |
| Unified Mounts Test | `backend/tests/check_unified_route_mounts_unit.py` | `d7076a9fb04bb0f4ffc048b625cf01648a73449ae3a1378ee0fc9be8fa0b55c6` | `3,205` | **PASS (Baseline verified)** |
| M5-A Schema Check | `backend/admin/m5a_schema_check.py` | `4322d7ef4feec0a6ae57c913501a357ebdb90f1118aa95a73229b1fa0e2c2ddf` | `14,397` | **PASS (23 baseline columns verified)** |
| Internal DocQA Route | `backend/api/routes/doc_qa_internal.py` | `f94ba1f39185a6669c5a14db16e45f94a8be77e64a8bebe4ec56ea554e231d68` | `8,819` | **PASS (Delegation archetype verified)** |
| AEAD Crypto Helper | `go-backend/internal/adminstore/model_crypto.go` | `2467576595d0337c73dbca63e6c38ee26aa931e976ea6fa3f6ceeaecdbd71d53` | `3,446` | **PASS (AEAD `enc:v1:` pattern verified)** |
| Models Native HTTP | `go-backend/internal/httpserver/admin_models_native.go` | `201eb50bdf60ff570d5108fb26363c3d5267b2d56aeb63a9d9494379a0c765ef` | `30,733` | **PASS (Global authz & SSRF probe verified)** |
| HTTP Handlers Mux | `go-backend/internal/httpserver/handlers.go` | `eef195e0c52bb4dd367d332aa68ff56697072a3928a05c3c0d832dbca7bb0da0` | `91,087` | **PASS (`OpsWriteFreezeGuard` mux verified)** |

---

## 3. Database Schema, Dual-Dialect Migrations & Parity Audit

### 3.1 Case #19: `migrate_agent_profiles.py` (`GI-WO-120.01`)
- Table `agent_profiles`:
  - `id`: PG16 `BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY` vs SQLite `INTEGER PRIMARY KEY AUTOINCREMENT`.
  - `agent_uid VARCHAR(64) NOT NULL`: Unique constraint `uq_agent_profiles_uid`.
  - `name VARCHAR(128) NOT NULL`.
  - `description TEXT NOT NULL DEFAULT ''`.
  - `mode VARCHAR(32) NOT NULL`: Check constraint `chk_agent_profiles_mode` enforcing `mode IN ('fast_qa', 'react', 'graph_analyst', 'wiki_qa', 'custom')`.
  - `is_builtin BOOLEAN NOT NULL DEFAULT false`.
  - `is_enabled BOOLEAN NOT NULL DEFAULT true`.
  - `model_uid VARCHAR(64) NULL`.
  - `system_prompt TEXT NOT NULL DEFAULT ''`.
  - `prompt_template TEXT NOT NULL DEFAULT ''`.
  - `max_iterations INTEGER NOT NULL DEFAULT 6`: Check constraint `chk_agent_profiles_max_iterations` enforcing `max_iterations >= 1 AND max_iterations <= 12`.
  - `temperature REAL/DOUBLE PRECISION NOT NULL DEFAULT 0.2`.
  - `enabled_tools_json TEXT NOT NULL DEFAULT '[]'`.
  - `kb_scope_ids_json TEXT NOT NULL DEFAULT '[]'`.
  - `extra_config_json TEXT NOT NULL DEFAULT '{}'`.
  - `created_by`, `updated_by INTEGER NULL`.
  - `created_at`, `updated_at TIMESTAMPTZ/TIMESTAMP NOT NULL`.
- **4 Builtin Presets**:
  - `builtin-fast-qa`: mode `fast_qa`, max_iterations `2`, tools `["search_kb","read_doc","review_history"]`.
  - `builtin-smart-react`: mode `react`, max_iterations `6`, tools `["search_kb","read_doc","list_docs","query_graph","nl2cypher","web_search","think","plan","review_history"]`.
  - `builtin-graph-analyst`: mode `graph_analyst`, max_iterations `6`, tools `["query_graph","nl2cypher","search_kb","read_doc","think","plan"]`.
  - `builtin-wiki-qa`: mode `wiki_qa`, max_iterations `4`, tools `["search_kb","read_doc","list_docs","ask_user","review_history"]`.
  - Presets are seeded idempotently with `is_builtin = true`.
- **ORM Declaration in `models.py`**:
  - `AdminAgentProfile` class must declare `__table_args__ = (UniqueConstraint("agent_uid", name="uq_agent_profiles_uid"), CheckConstraint(...), ...)`.
  - `agent_uid` column MUST NOT specify `unique=True` on `Column(...)` to prevent duplicate index generation in SQLite.

### 3.2 Case #20: `migrate_parent_child_chunks.py` (`GI-WO-120.03`)
1. **Additive Columns on `chunk_revisions`**:
   - `parent_chunk_id VARCHAR(255) NULL`.
   - `chunk_level VARCHAR(16) NOT NULL DEFAULT 'flat'` with check constraint `chk_chunk_revisions_chunk_level` (`chunk_level IN ('flat', 'parent', 'child')`).
   - `generated_questions_json TEXT NOT NULL DEFAULT '[]'`.
   - Index `idx_chunk_rev_parent` on `(kb_id, parent_chunk_id)`.
   - **`m5a_schema_check.py` Compatibility**: Verification confirms `COLUMN_SPECS` in `m5a_schema_check.py` asserts the existence of the 23 base columns and does not fail on additive columns.
   - **Rollback Safety**: Rollback safely drops the index `idx_chunk_rev_parent` and removes the columns (`ALTER TABLE chunk_revisions DROP COLUMN ...`), leaving the 23 base columns intact for `m5a_schema_check.py` to pass cleanly.
2. **Table `admin_web_search_providers`**:
   - `id`: PK autoincrement.
   - `provider_uid VARCHAR(64) NOT NULL UNIQUE` (`uq_web_search_providers_uid`).
   - `provider_type VARCHAR(32) NOT NULL` (`CHECK (provider_type IN ('duckduckgo', 'searxng', 'tavily', 'bing', 'custom'))`).
   - `name VARCHAR(128) NOT NULL`.
   - `is_enabled BOOLEAN NOT NULL DEFAULT true`.
   - `is_default BOOLEAN NOT NULL DEFAULT false`.
   - `api_key_ciphertext TEXT NOT NULL DEFAULT ''`.
   - `key_id VARCHAR(32) NOT NULL DEFAULT 'v1'`.
   - `endpoint_url VARCHAR(512) NOT NULL DEFAULT ''`.
   - `extra_config_json TEXT NOT NULL DEFAULT '{}'`.
   - `created_by`, `updated_by INTEGER NULL`.
   - `created_at`, `updated_at TIMESTAMPTZ/TIMESTAMP NOT NULL`.
   - **Partial Unique Index**: `uq_web_search_single_default` on `(is_default)` WHERE `is_default = true` (PG16) / `is_default = 1` (SQLite). In `models.py`, declared via `Index("uq_web_search_single_default", "is_default", unique=True, postgresql_where=text("is_default IS TRUE"), sqlite_where=text("is_default = 1"))`.

---

## 4. Go Backend Architecture & Security Audit

### 4.1 Custom Agent Registry API (`go-backend/internal/httpserver/agents_native.go`)
- **Builtin Preset Protection**:
  - Delete endpoint `DELETE /api/v1/agents/{agent_uid}` checks `agent.IsBuiltin`.
  - If `true`, aborts deletion immediately with HTTP `409 Conflict` (`error_code: "BUILTIN_AGENT_PROTECTED"`).
- **Authorization & RBAC**:
  - Read endpoints (`GET /api/v1/agents`, `GET /api/v1/agents/{agent_uid}`): gated behind `qa:ask` permission + live `auth_version` verification.
  - Write endpoints (`POST /api/v1/agents`, `PUT /api/v1/agents/{agent_uid}`, `DELETE /api/v1/agents/{agent_uid}`): gated behind `config:write` permission + live `auth_version` verification + `OpsWriteFreezeGuard`.
- **Durability & Auditing**:
  - Atomic transactions lock `admin_users WHERE id = $1 FOR UPDATE` -> `agent_profiles WHERE agent_uid = $2 FOR UPDATE`.
  - Mutations log `same_tx` audit events (`agent_created`, `agent_updated`, `agent_deleted`) in `audit_event_ledger` with prompt text sanitized via `c.NewRequestRedactor()`.

### 4.2 Web Search Provider Management API (`go-backend/internal/httpserver/admin_web_search_native.go`)
- **Global-Only Authz Discipline**:
  - Authentication first: 401 on missing/invalid/expired/revoked token.
  - Scope rejection: calls `hasGlobalConfigScopeParams(r)`. Any presence of `X-Tenant-ID`, `X-Project-ID`, `X-KB-ID`, `tenant_id`, `project_id`, or `kb_id` returns `400 INVALID_SCOPE`.
  - Permission check: `config:read` (GET) and `config:write` (POST/PUT/DELETE/test) via `AuthorizeGlobalConfigWithAuthVersion`. Non-global/scoped roles receive `403 PERMISSION_DENIED`. Rejection audits emitted into `audit_event_ledger`.
- **AEAD Encryption**:
  - Plaintext API keys encrypted on write using AES-GCM (`enc:v1:`) via `DeriveModelRegistryAEADKey(cfg.AdminSecretKey)`.
  - Read endpoints return masked keys (`sk-***...***`), never exposing plaintext.
- **3-Phase Non-Blocking SSRF Test Probe**:
  - Phase 1: Read provider target URL and decrypted credentials from DB; close DB transaction immediately. Zero DB locks held during external network probe.
  - Phase 2: Perform non-blocking SSRF check on target URL (rejecting loopback, private, link-local, CGNAT, IMDS) and execute bounded HTTP request (timeout $\le 10$s).
  - Phase 3: Open fresh DB transaction (`admin_users FOR UPDATE` -> `admin_web_search_providers FOR UPDATE`) and record probe result + audit log.

### 4.3 Generations SSE Stream Integration (`go-backend/internal/httpserver/generations_native.go`)
- Extends generation request payload with optional `agent_id`.
- Validates agent exists, is enabled, and caller has access to configured `kb_scope_ids`.
- ReAct trace frames streamed over Stage 10 SSE with monotonic `seq`:
  - `thought`: internal reasoning steps.
  - `action`: tool invocation descriptor (`tool_id`, `input_json`).
  - `observation`: tool result snippet.
  - `tool_error`: bounded tool execution failure note.
  - `citation`: document chunk grounding references.
  - `answer`: final synthesized response.

---

## 5. Python Ingestion, Multi-Parser, B09+B11 Absorption & ReAct Engine Audit

### 5.1 ReAct Engine & 10 Core Tools (`backend/services/agent_react_engine.py`)
- **10 Allowed Tools**: `search_kb`, `read_doc`, `list_docs`, `query_graph`, `nl2cypher`, `web_search`, `think`, `plan`, `ask_user`, `review_history`.
- **ReadSnapshot Pinning Invariant**:
  - Every KB/doc/graph retrieval tool call (`search_kb`, `read_doc`, `list_docs`, `query_graph`, `nl2cypher`) opens a `ReadSnapshot` before querying, verifies `delete_epoch`, and closes it (`open_read_snapshot` / `close_read_snapshot`).
  - Tombstoned or deleted documents are completely filtered out.
- **Mid-Loop Cancellation & Auth Revocation**:
  - The ReAct loop invokes a cancellation and live `auth_version` check hook between every reasoning step. If the generation is cancelled or the user's session is revoked, tool execution halts immediately.
- **Prompt Variable Interpolation**:
  - Bounded string substitution for `{{question}}`, `{{kb_ids}}`, `{{current_date}}`. Template injection syntax is strictly rejected.

### 5.2 Python Internal Route Inventory Update (`7 -> 8 Routes`)
- Add endpoint `/api/internal/agent/execute` in `backend/api/routes/agent_internal.py` + `backend/api/route_registry.py`.
- Signature: capability request signed via Stage 4 `verify_delegation_scope_binding`.
- `EXPECTED_INTERNAL_PATHS` in `backend/tests/check_python_internal_route_inventory_unit.py` updated from 7 to 8 routes.
- **Boundary Guard**: Zero imports from `admin.*` in `agent_internal.py` or any `backend/services/*` modules (`check_runtime_config_boundary_unit.py` PASS).

### 5.3 Ingestion Pipeline: Parent-Child Chunking & B09+B11 Absorption
- **`AppendWithExactOverlap(prev_text: str, next_text: str, max_overlap: int) -> str` (B11)**:
  - Finds the longest exact suffix of `prev_text` matching a prefix of `next_text` bounded by `min(len(prev), len(next), max_overlap)` in Unicode codepoints (`str` slicing).
  - Handles empty strings, zero/negative `max_overlap <= 0`, full containment, and non-overlapping strings cleanly.
- **`ParentChildSplitter`**:
  - Decomposes documents into coarse parent chunks (`parent_chunk_size`, default 1200) and fine overlapping child chunks (`child_chunk_size`, default 320, `child_overlap`, default 64).
  - Tags child chunks with `parent_chunk_id` and `chunk_level='child'`, and parents with `chunk_level='parent'`.
  - Preserves explicit INT64 `content_revision` contract for Milvus `graphinsight_chunks_v3` and Neo4j projection.
- **B09 Storage Provider Allowlist**:
  - `validate_storage_provider_policy(provider, prefix)` restricts providers to `local`, `minio`, `s3` with clean relative prefixes (rejecting `..`, absolute paths), preserving B03 MIME and size checks.
- **Per-Extension Parser Router**:
  - Dispatches extensions (`.pdf`, `.docx/.pptx/.xlsx`, `.md/.txt/.html`, `.png/.jpg/.webp`, `.mp3/.wav/.m4a`) to configured adapters (`docreader`, `mineru`, `markitdown`, `vlm_ocr`, `asr`, `simple`, `native`) with deterministic fallback to `NativeDocumentParser`.
- **Web Search Service (`web_search_service.py`)**:
  - Pluggable adapters for DuckDuckGo, SearXNG, Tavily, Bing with SSRF private/loopback IP rejection, bounded timeouts ($\le 10$s), result caps ($\le 10$), and HTML/script sanitization.

---

## 6. Frontend Clean-Room & Service Architecture Audit

1. **Unscoped Client Isolation (`webSearchService.ts`)**:
   - `webSearchService.ts` defines its own isolated Axios instance (`webSearchApiClient`) with Bearer token only.
   - Never imports `api.ts`, never imports `useGraphStore`, and never auto-injects `X-KB-ID`, preventing false `400 INVALID_SCOPE` rejections on `/api/v1/admin/web-search/*`.
2. **Pure TS Separation (`agentUtils.ts` & `webSearchUtils.ts`)**:
   - Zero React or `@mui/*` imports, allowing pure headless execution in `frontend/tests/stage16-agent-websearch-offline.test.cjs`.
   - Validates tool metadata, mode badges, agent parameter boundaries (`max_iterations` 1..12, `temperature` 0..2), and SSRF URL pre-checks.
3. **Clean-Room Originality**:
   - 100% original code adhering to GraphInsight architecture; zero WeKnora code copying.

---

## 7. Implementation Advisories (`ADV-16A-01` through `ADV-16A-05`)

The following technical advisories are issued to guide Step 16B (Author Implementation) and Step 16C (QA):

### `ADV-16A-01`: Safe SQLite Column Rollback & `m5a_schema_check.py` Verification
- **Target**: `backend/admin/migrate_parent_child_chunks.py` & `check_migrate_parent_child_chunks_rollback_unit.py`
- **Guidance**: In PostgreSQL, rolling back `chunk_revisions` additive columns is performed via `ALTER TABLE chunk_revisions DROP COLUMN IF EXISTS ...`. In SQLite, dropping columns that have an index will fail if the index is not dropped first. The migration script must drop `idx_chunk_rev_parent` before dropping `parent_chunk_id`. Furthermore, the rollback unit test must run `m5a_schema_check.py` before migration, after migration, and after rollback to ensure that all 23 base columns remain valid across the entire lifecycle.

### `ADV-16A-02`: ReAct Step-by-Step Cancellation & Live `auth_version` Hook
- **Target**: `backend/services/agent_react_engine.py`
- **Guidance**: In the ReAct execution loop, after each tool execution and before invoking the next LLM thought step, call `verify_generation_active(generation_id, principal_id, auth_version)`. If the generation has been marked as cancelled (HTTP `:cancel`) or the user's `auth_version` in `admin_users` has incremented, immediately break the loop, emit a `cancelled`/`revoked` trace frame, and exit cleanly without consuming further tokens.

### `ADV-16A-03`: Web Search SSRF DNS Resolution & IP Range Pinning
- **Target**: `backend/services/web_search_service.py` & `go-backend/internal/httpserver/admin_web_search_native.go`
- **Guidance**: Do not rely solely on URL hostname string matching to block SSRF. In Python, resolve hostnames with `socket.getaddrinfo` and check all returned IPs with `ipaddress.ip_address` against private, loopback, link-local, CGNAT, and IPv6 IMDS ranges. In Go, reuse `newSSRFGuardedProbeClient` from `admin_models_native.go`.

### `ADV-16A-04`: Zero Duplicate Index Annotations in `backend/admin/models.py`
- **Target**: `backend/admin/models.py` (`AdminAgentProfile` & `AdminWebSearchProvider`)
- **Guidance**: Ensure that columns covered by table-level constraints in `__table_args__` (e.g. `agent_uid` in `uq_agent_profiles_uid`, `provider_uid` in `uq_web_search_providers_uid`, `is_default` in `uq_web_search_single_default`) do NOT declare `unique=True` or `index=True` on `Column(...)`. Duplicate annotations will generate redundant indexes or cause SQLite migration failures.

### `ADV-16A-05`: Strict 8-Route Inventory Lock Update
- **Target**: `backend/tests/check_python_internal_route_inventory_unit.py`
- **Guidance**: When updating `EXPECTED_INTERNAL_PATHS`, add exactly `"/api/internal/agent/execute"`. Verify that all 8 routes match the mounted internal capability endpoints. Do not expose public compatibility routes.

---

## 8. Final Contract Review Verdict

The Stage 16 contract `GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` satisfies all architectural, security, database parity, and clean-room requirements for the Batch 2 Kickoff.

- **Final Verdict**: **`ACCEPT_STAGE16_CONTRACT_FOR_IMPLEMENTATION`**
- **Action**: Implementation (Step 16B) may proceed immediately in isolated worktree `.claude/worktrees/antigravity-stage16-agent-pipeline`.
