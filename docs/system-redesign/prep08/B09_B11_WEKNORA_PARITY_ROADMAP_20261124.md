# GraphInsight B09–B11: WeKnora 0.9.0 Parity + Graph-Native Master Roadmap

- **Roadmap ID**: `GI-B09-B11-WEKNORA-PARITY-20261124`
- **Baseline Commit**: `ff5f5efd997ecab25bc1189c4f426d5ccb869eb9` (`ff5f5ef` — Stage 2–12 `B01–B08` consolidated, `30/30` unified guards, `16/16` rollback smoke, `9/9` Go `-race`, `22/22` frontend + `0/0/0` `tsc`)
- **Machine-Readable Source of Truth**: `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json` (`46232` B, SHA-256 `461654dcb991d166d1ed56a3028a640e8765a11eabe89c5e26bdbc89a8dfb67a`)
- **Product Direction**: Absorb WeKnora 0.9.0 product UX, Multi-Model Hub, ReAct Agent + MCP, Parent-Child Ingestion, Developer/IM Ecosystem, Wiki, Artifacts, Automations, Shared Spaces & Long-Term Memory onto GraphInsight's hardened Go Control Plane + Python Capability Plane + Graph-Native (`Neo4j` + `Milvus graphinsight_chunks_v3` + `PG16`) architecture—without replacing GraphInsight or breaking any B01–B08 invariant.

---

## 1. Read-Only Architecture & Gap Assessment (`HEAD ff5f5ef`)

### 1.1 Verified Backend & Frontend Anchors
- **Go Control Plane (`go-backend/internal/httpserver/` & `adminstore/`)**: Owns all external HTTP routes (`handlers.go`), JWT + `auth_version` + `go_db` RBAC (`19` permissions across `super_admin`, `project_admin`, `operator`, `viewer` in `rbac_seed.go`), KB scope middleware (`qa_scope.go`), Stage 6 document staging + Stage 8 publication manifests (`documents_native.go`, `publication_native.go`), Stage 9 `ReadSnapshot` (`read_snapshot.go` enforcing `delete_epoch` non-resurrection), Stage 10 Persist-Before-Send generation SSE (`generations_native.go`: `/api/v1/docqa/generations*`), Stage 11 fail-closed audit ledger + redaction (`admin_audit_native.go`, `audit_ledger.go`, `audit_redact.go`), and Stage 12 ops freeze + separate-budget drain (`ops_lifecycle.go`, `server.go`).
- **Python Capability Plane (`backend/`)**: Runs `22` ORM tables in `backend/admin/models.py`, signed internal delegation (`api/internal_delegation.py`), parsers (`NativeDocumentParser`, `MinerUDocumentParser`, `DocumentParserManager` in `services/document_parser.py`), job executor (`services/job_runtime.py`), and **exactly `7` internal routes** locked by `check_python_internal_route_inventory_unit.py`: `/api/internal/docqa`, `/api/internal/docqa/deep-research`, `/api/internal/docqa/health`, `/api/internal/docqa/retrieval-diagnostics`, `/api/internal/nl2cypher`, `/api/internal/vector/delete-doc`, and `/api/internal/jobs/wake`.
- **Boundary Guards (`backend/tests/run_unified_boundary_guards.py`)**: All `30/30` cases currently green on `HEAD ff5f5ef`.
- **Frontend (`frontend/`)**: React 19 + Vite 7 + MUI 7 + Cytoscape + `3d-force-graph` (`package.json`), routing `/admin/login`, `/admin/register`, `/workspace` (`DocChatPanel`, `MainWorkspace`, `RightPanel`), and `/admin/*` (`AdminLayout.tsx` 5 nav groups). Critical UX/infra gaps observed directly on disk:
  1. `frontend/index.html` still has `<title>frontend</title>` and `/vite.svg`, while `frontend/src/index.css:1` and `frontend/src/styles/adminTheme.css:1` import `fonts.googleapis.com` externally (network stall risk in air-gapped environments).
  2. No standalone `/chat` multi-session workbench; `DocChatPanel.tsx` lacks persistent `chat_sessions`/`chat_messages`, Stage 10 `/api/v1/docqa/generations` cursor reconnect UI, `@` KB/doc picker, and citation-driven 2D/3D graph subgraph highlighting.
  3. `ConfigPage.tsx` (`admin_configs`) only manages single-slot config categories (`ai_service`, `embedding`, `vector_store`, `neo4j`, `nl2cypher`, `retrieval/mode`) with no multi-provider hub (`LLM`/`Embedding`/`Rerank`/`VLM`/`ASR`) or per-KB/per-chat binding.
  4. `KnowledgeBasePage.tsx` lacks chunking strategy/overlap live preview, `chunk_revisions` inspector drawer, and clear publication manifest version badges.
  5. Stage 11 `/api/v1/admin/audit/events*` (trace search, spill status, global replay) and Stage 12 `ops_protocol_state` (`write_freeze`, switchover/reconcile) have zero UI exposure.
  6. Zero Agent/ReAct engine, zero MCP client/outbound server, zero parent-child chunking/multi-parser router/web search, zero scoped API keys/embed widget/IM webhooks, zero Wiki/Artifacts/Scheduled Automations, and zero Shared Spaces/Long-Term Memory.

### 1.2 Alignment with Deferred `B09–B11` Backlog (`BEHAVIORS.json`)
- **`B09`**: Storage provider allowlist policy (N-075) -> absorbed into GI-WO-110.04 & GI-WO-120.03
- **`B10`**: Embed origin allowlist & HTTP CSP headers (N-075) -> absorbed into GI-WO-130.01
- **`B11`**: Exact text chunk overlap merge AppendWithExactOverlap (N-080) -> absorbed into GI-WO-120.03

---

## 2. Boundary & Invariant Preservation Plan (Stage 13–22 Mandatory Guardrails)

1. **Go Control-Plane Ownership & Python Internal Capability Boundary**:
   - Every external client, UI, API key, embed widget, MCP client, and IM webhook MUST enter exclusively through Go (`go-backend/internal/httpserver/`). Python remains strictly internal (`PUBLIC_BUSINESS_ROUTES_ENABLED=false`, `PUBLIC_ADMIN_ROUTES_ENABLED=false`).
   - **Two Authorized Extension Patterns for Python AI Logic**:
     - *Pattern A (Interactive / Streaming Capabilities)*: Add `/api/internal/...` routers under `backend/api/route_registry.py` (`INTERNAL_CAPABILITY_ROUTERS`) protected by Stage 4 `verify_delegation_live` (`X-Go-Internal-Token` + Go `/api/v1/internal/delegation/verify`), **paired in the same Work Order** with updating `EXPECTED_INTERNAL_PATHS` in `backend/tests/check_python_internal_route_inventory_unit.py`.
     - *Pattern B (Background / Scheduled Jobs)*: Dispatch via Go -> PG `admin_jobs` + existing `POST /api/internal/jobs/wake` -> `backend/services/job_runtime.py:execute_job` under Stage 7 epoch fencing and Stage 12 drain/freeze (`0` new HTTP routes needed).
2. **Stage 2–4 `9/9` Frozen Files & Additive RBAC Discipline**:
   - Frozen untouched: `go-backend/internal/adminstore/config_offline_reader.go`
   - Frozen untouched: `go-backend/internal/adminstore/config_authz_facts.go`
   - Frozen untouched: `go-backend/internal/adminstore/retrieval_mode_cas.go`
   - Frozen untouched: `go-backend/internal/httpserver/retrieval_mode_input.go`
   - Frozen untouched: `go-backend/internal/adminstore/client_test.go`
   - Frozen untouched: `frontend/tests/identity-client-offline.test.cjs`
   - Frozen untouched: `go-backend/internal/httpserver/admin_identity_contract_test.go`
   - Frozen untouched: `go-backend/internal/adminstore/configs.go`
   - Frozen untouched: `go-backend/internal/adminstore/rbac_seed.go`
   - Batch 1 uses the existing `19` RBAC permissions (`super_admin`, `project_admin`, `operator`, `viewer`). Any new Batch 2–3 permissions (e.g., `agent:*`, `mcp:*`, `space:*`, `apikey:*`) MUST be added via a dedicated additive Stage 16+ RBAC migration + additive `rbac_extensions.go` and verified by `check_rbac_catalog_parity.py`, keeping `rbac_seed.go` untouched.
   - Stage 9/10/12 parity files (`config_global_authz.go`, `quality_evaluator.py`, `frontend/src/services/generationSession.ts`, `frontend/src/services/docQa.ts`) remain preserved; new chat/agent UI composes above `generationSession.ts` without breaking its pure state-machine contract.
3. **Reversible Dual-Dialect Migrations (`PG16` + `SQLite`)**:
   - Every new table ships with an idempotent `--action migrate` / `--action rollback` script (`BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` on PG16, `INTEGER PRIMARY KEY AUTOINCREMENT` on SQLite), explicit `CHECK` constraints, registration in `backend/tests/run_migration_rollback_smoke.py` (`16` -> `17+`), and strict SQLite dialect fail-closed guards in `check_migration_cleanup_guards.py`.
4. **Fail-Closed Audit (`audit_event_ledger`) & Zero Secret Leaks**:
   - Provider keys, MCP tokens, IM webhook secrets, and scoped API keys (`SHA-256` hashed at rest) MUST use envelope encryption / hashing, NEVER return plaintext in GET APIs, and pass `backend/core/redaction.py` + `go-backend/internal/adminstore/audit_redact.go`.
   - Every mutating Go endpoint enforces `OpsWriteFreezeGuard`, writes `same_tx` success audit events, and emits `emitAuditRejection` + durable JSONL spill on authz/freeze/validation rejections.
5. **`ReadSnapshot` Pinning & Graph-Native Dual Projection**:
   - Every retrieval path (`/chat`, ReAct tools `search_kb`/`read_doc`/`query_graph`/`nl2cypher`, Wiki compiler, Outbound MCP, REST API keys, Shared Spaces) MUST open & verify `ReadSnapshot` (`publication_manifests.delete_epoch == knowledge_base_documents.delete_epoch`) and close pins cleanly.
   - Neo4j graph + Milvus `graphinsight_chunks_v3` (explicit INT64 `content_revision`) remain co-primary projections; vector search never replaces graph evidence.
6. **Continuous CI/Guard Gates**:
   - At every stage boundary: `run_unified_boundary_guards.py` `100%` green (`0` failures), `run_migration_rollback_smoke.py` `100%` green, `go test -race -count=1 ./...` `0` races, Go L2 Real-PG `-race` suites green, and frontend triple `tsc --noEmit --incremental false` (`0/0/0`, `0` `.tsbuildinfo`).

---

## 3. Cross-Batch Dependency DAG & Stage Execution Sequence

```mermaid
flowchart TD
  GI_WO_110_01["GI-WO-110.01 (Stage 13): Unified Workspace Navigation Shell, Bra..."]
  GI_WO_110_02["GI-WO-110.02 (Stage 14): Standalone Multi-Session AI Chat Workbe..."]
  GI_WO_110_03["GI-WO-110.03 (Stage 13): Multi-Model Management Hub"]
  GI_WO_110_04["GI-WO-110.04 (Stage 14): Enhanced Knowledge Base & Document Gove..."]
  GI_WO_110_05["GI-WO-110.05 (Stage 15): Enterprise Audit Ledger & Ops Control UI"]
  GI_WO_120_01["GI-WO-120.01 (Stage 16): Custom Agent Registry & ReAct Multi-Ste..."]
  GI_WO_120_02["GI-WO-120.02 (Stage 17): MCP Client Service & Tool Governance"]
  GI_WO_120_03["GI-WO-120.03 (Stage 16): Pluggable Web Search & Multi-Parser / P..."]
  GI_WO_120_04["GI-WO-120.04 (Stage 18): Batch 2 Frontend Studio"]
  GI_WO_130_01["GI-WO-130.01 (Stage 19): Scoped API Keys, REST API Playground & ..."]
  GI_WO_130_02["GI-WO-130.02 (Stage 20): Outbound MCP Server Endpoint, CLI Contr..."]
  GI_WO_130_03["GI-WO-130.03 (Stage 21): Wiki KB Mode, Artifacts Center & Schedu..."]
  GI_WO_130_04["GI-WO-130.04 (Stage 22): Shared Spaces"]
  GI_WO_110_01 --> GI_WO_110_02
  GI_WO_110_01 --> GI_WO_110_03
  GI_WO_110_01 --> GI_WO_110_04
  GI_WO_110_03 --> GI_WO_110_04
  GI_WO_110_01 --> GI_WO_110_05
  GI_WO_110_02 --> GI_WO_120_01
  GI_WO_110_03 --> GI_WO_120_01
  GI_WO_120_01 --> GI_WO_120_02
  GI_WO_110_05 --> GI_WO_120_02
  GI_WO_110_03 --> GI_WO_120_03
  GI_WO_110_04 --> GI_WO_120_03
  GI_WO_120_01 --> GI_WO_120_04
  GI_WO_120_02 --> GI_WO_120_04
  GI_WO_120_03 --> GI_WO_120_04
  GI_WO_110_05 --> GI_WO_130_01
  GI_WO_120_01 --> GI_WO_130_01
  GI_WO_120_02 --> GI_WO_130_02
  GI_WO_130_01 --> GI_WO_130_02
  GI_WO_120_01 --> GI_WO_130_03
  GI_WO_120_03 --> GI_WO_130_03
  GI_WO_120_04 --> GI_WO_130_03
  GI_WO_110_04 --> GI_WO_130_04
  GI_WO_120_01 --> GI_WO_130_04
  GI_WO_130_03 --> GI_WO_130_04
```

| Stage | Work Orders | Batch | Exit Gate |
|---|---|---|---|
| `Stage 13` | `GI-WO-110.01`, `GI-WO-110.03` | Batch 1 | Unified shell + zero-CDN assets + encrypted multi-model hub |
| `Stage 14` | `GI-WO-110.02`, `GI-WO-110.04` | Batch 1 | /chat Stage 10 SSE workbench + Graph citation highlighting + KB chunk/publication/recycle UI |
| `Stage 15` | `GI-WO-110.05` | Batch 1 | Batch 1 complete: Audit ledger + replay + Ops freeze/switchover UI |
| `Stage 16` | `GI-WO-120.01`, `GI-WO-120.03` | Batch 2 | ReAct multi-step SSE engine + ReadSnapshot pinning + parent-child chunking/multi-parser/web search |
| `Stage 17` | `GI-WO-120.02` | Batch 2 | MCP client registry + SSRF/timeout/permission governance + audit |
| `Stage 18` | `GI-WO-120.04` | Batch 2 | Batch 2 complete: 11-section Agent studio + MCP/WebSearch toolbox + chat reasoning timeline |
| `Stage 19` | `GI-WO-130.01` | Batch 3 | Scoped API keys + REST playground + CSP/B10-compliant embeddable widget |
| `Stage 20` | `GI-WO-130.02` | Batch 3 | Outbound MCP server + CLI + signed IM webhook adapters |
| `Stage 21` | `GI-WO-130.03` | Batch 3 | Wiki KB mode + Artifacts center + HITL scheduled AI automations |
| `Stage 22` | `GI-WO-130.04` | Batch 3 | Batch 3 complete: Invite-based Shared Spaces + cross-session user memory |

---

## 4. Detailed Work Order Breakdown (`13` Work Orders Across `3` Batches)

### Batch 1: Product Shell, Multi-Session Chat & B01-B08 UI Exposure (`Stage 13, Stage 14, Stage 15`)

#### `GI-WO-110.01` — Unified Workspace Navigation Shell, Branded Login Portal & Local Asset Cleanup
- **Batch / Stage Target**: `Batch 1` / `Stage 13`
- **Dependencies**: `None` (Batch 1 Root)
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 AppShell + Branded Login Showcase + i18n + Cmd+K Search Palette
- **Objective**: Eliminate external Google Fonts stalls and generic 'frontend' metadata, deliver a WeKnora-grade split showcase login portal, unify /chat, /workspace, and /admin/* under one persistent navigation shell with Ctrl+K command palette and 6-locale Chinese-first i18n.
- **Go Backend Targets**:
  - go-backend/internal/httpserver/admin_auth_native.go (preserve login/me/auth_version DTO; support preferred_home_path=/chat default)
  - go-backend/internal/adminstore/users.go (default preferred_home_path normalization support for /chat)
- **Python Backend Targets**:
  - None (zero new internal routes; UI shell consumes existing Go control-plane endpoints)
- **Frontend Targets**:
  - frontend/index.html (set GraphInsight title, local icon.png favicon, zero external CDN links)
  - frontend/public/icon.png (local brand asset replacing /vite.svg reference)
  - frontend/src/index.css & frontend/src/styles/adminTheme.css (remove blocking fonts.googleapis.com @import, bundle local font stack / @fontsource fallback)
  - frontend/src/i18n/* (6-locale bundle with zh-CN default + runtime language switcher)
  - frontend/src/pages/Admin/LoginPage.tsx & AdminAuthLayout.tsx (branded left showcase + auth card)
  - frontend/src/components/Layout/UnifiedShell.tsx & CommandPalette.tsx (collapsible unified nav + Ctrl+K quick jump across KBs/chats/routes)
  - frontend/src/App.tsx & utils/adminAuth.ts (route /chat + /workspace + /admin/* seamlessly)
- **DB Migrations**:
  - None required unless preferred_home_path default update in additive migration
- **Security & Architecture Invariants**:
  - Zero external CDN requests at page load (air-gap / offline safe)
  - Preserve Stage 2/4 auth_version & adminAuth.ts epoch clearing on logout/principal switch
  - Zero changes to frozen frontend/tests/identity-client-offline.test.cjs
- **Acceptance Criteria**:
  - index.html title is GraphInsight with local icon.png and 0 requests to fonts.googleapis.com / fonts.gstatic.com
  - Ctrl+K palette navigates across /chat, /workspace, and authorized /admin/* routes; 6 locales toggle cleanly
  - triple tsc --noEmit --incremental false = 0/0/0 and existing 22+ frontend tests remain green
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: unified shell, login portal, i18n, Ctrl+K, asset cleanup. DEFERRED_TO_LATER_WOS: standalone /chat engine (GI-WO-110.02), multi-model UI (GI-WO-110.03).

#### `GI-WO-110.02` — Standalone Multi-Session AI Chat Workbench & 2D/3D Graph Citation Linkage
- **Batch / Stage Target**: `Batch 1` / `Stage 14`
- **Dependencies**: `GI-WO-110.01`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Multi-Session Chat Workbench + @Mention Context + Source Citation + Graph Highlight
- **Objective**: Make /chat the primary post-login AI workbench backed by persistent chat_sessions and chat_messages, consuming Stage 10 Go /api/v1/docqa/generations Persist-Before-Send SSE with last_seq cursor resume, :cancel, regenerate, @ KB/document scope selector, citation drawer, and live 2D/3D graph subgraph highlighting.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/chat_sessions.go (CRUD for chat_sessions & chat_messages scoped by user_id + kb_ids, linked to generation_id)
  - go-backend/internal/httpserver/chat_sessions_native.go (/api/v1/chat/sessions, /api/v1/chat/sessions/{id}/messages, OpsWriteFreezeGuard + same_tx audit)
  - go-backend/internal/httpserver/generations_native.go (bind optional session_id on POST /api/v1/docqa/generations while preserving Stage 10 stream/cancel/resume semantics)
  - go-backend/internal/httpserver/handlers.go (register /api/v1/chat/sessions* behind guard.wrap('qa:ask'))
- **Python Backend Targets**:
  - backend/admin/models.py (ChatSession, ChatMessage ORM definitions)
  - Reuse existing /api/internal/docqa and /api/internal/docqa/deep-research without breaking 7-route inventory
- **Frontend Targets**:
  - frontend/src/pages/Chat/ChatWorkbenchPage.tsx (session sidebar, message timeline, regenerate, stream stop)
  - frontend/src/components/ChatPanel/ScopeMentionPicker.tsx (@ KB & document mention selector feeding active kb_id / doc_ids)
  - frontend/src/components/ChatPanel/CitationGraphDrawer.tsx (citation snippets + click-to-highlight entities/edges in 2D/3D GraphCanvas)
  - frontend/src/services/chatSessionService.ts (bridges persistent chat sessions with frozen generationSession.ts SSE coordinator)
- **DB Migrations**:
  - backend/admin/migrate_chat_sessions.py (--action migrate/rollback creating chat_sessions & chat_messages with PG16 IDENTITY & SQLite parity + rollback smoke case)
- **Security & Architecture Invariants**:
  - Every session/message strictly scoped to owner user_id + authorized kb_ids via Go authz middleware (fail-closed cross-user / cross-KB)
  - Never modify frozen frontend/src/services/generationSession.ts or docQa.ts; compose above them cleanly
  - All mutations emit same_tx audit_event_ledger + OpsWriteFreezeGuard protection
- **Acceptance Criteria**:
  - Refreshing browser mid-stream resumes from last_seq via GET /api/v1/docqa/generations/{id}/events without duplicate chunks
  - Clicking stop invokes POST :cancel and cleans active session stream cleanly; clicking citation entity highlights Neo4j subgraph
  - Go L2 Real-PG test proves cross-user / cross-KB session read/write denial and auth_version revocation mid-stream
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: session persistence, Stage 10 SSE workbench, @ KB/doc scope, citation-to-graph highlight. DEFERRED_TO_LATER_WOS: ReAct multi-step tool trace UI (GI-WO-120.04).

#### `GI-WO-110.03` — Multi-Model Management Hub (LLM / Embedding / Rerank / VLM / ASR)
- **Batch / Stage Target**: `Batch 1` / `Stage 13`
- **Dependencies**: `GI-WO-110.01`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Model Management (Chat/Embedding/Rerank/VLM/ASR + Live Probe)
- **Objective**: Replace single-slot admin_configs model settings with a multi-provider, multi-model registry supporting LLM, Embedding, Rerank, VLM, and ASR categories, envelope-encrypted credentials with Stage 11 redaction, live connectivity testing, and per-KB / per-chat model selection.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/model_registry.go (model_providers & model_configs CRUD, AES-GCM envelope encryption using dedicated key derivation, masked secret DTOs)
  - go-backend/internal/httpserver/admin_models_native.go (/api/v1/admin/models, /api/v1/admin/models/providers, /api/v1/admin/models/{id}:probe under config:read/config:write + OpsWriteFreezeGuard)
  - go-backend/internal/httpserver/handlers.go (register /api/v1/admin/models*)
- **Python Backend Targets**:
  - backend/admin/models.py (ModelProvider, ModelConfig ORM tables)
  - backend/api/routes/model_probe_internal.py + api/route_registry.py (/api/internal/models/probe signed by Stage 4 delegation for live LLM/Embedding/Rerank/VLM/ASR check; update check_python_internal_route_inventory_unit.py)
  - backend/services/runtime_config.py (resolve model_id -> provider credentials cleanly with fallback to legacy admin_configs/env)
  - backend/core/redaction.py (register dynamic provider secret values in redaction registry before external HTTP calls)
- **Frontend Targets**:
  - frontend/src/pages/Admin/ModelsPage.tsx (provider cards, category tabs LLM/Embedding/Rerank/VLM/ASR, one-click latency/model probe)
  - frontend/src/services/modelService.ts (typed DTOs; masked api_key_preview never echoes plaintext after save)
  - frontend/src/pages/Admin/ConfigPage.tsx (preserve retrieval/mode CAS isolation while linking model hub)
- **DB Migrations**:
  - backend/admin/migrate_model_registry.py (--action migrate/rollback creating model_providers & model_configs with CHECK constraints on model_type + rollback smoke)
- **Security & Architecture Invariants**:
  - Zero plaintext API keys ever returned in GET responses, Go/Python logs, or audit_event_ledger (Stage 11 redaction invariant)
  - ConfigPage retrieval/mode CAS semantics & frozen retrieval_mode_cas.go remain 100% untouched
  - Live probe targets validated against SSRF / private metadata endpoints before outbound request
- **Acceptance Criteria**:
  - CRUD + live probe verified for LLM, Embedding, Rerank, VLM, and ASR entries with masked response and zero secrets in audit_event_ledger
  - Per-KB and per-chat model selection overrides default runtime model cleanly
  - check_python_internal_route_inventory_unit.py & unified boundary guards pass 100%
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: multi-model registry, encrypted keys, live probe, per-KB/chat binding. DEFERRED_TO_LATER_WOS: multimodal VLM/ASR parser invocation inside ingestion (GI-WO-120.03).

#### `GI-WO-110.04` — Enhanced Knowledge Base & Document Governance UI
- **Batch / Stage Target**: `Batch 1` / `Stage 14`
- **Dependencies**: `GI-WO-110.01`, `GI-WO-110.03`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 KB Document Governance + Chunk Inspector + Chunking Preview
- **Objective**: Expose Stage 5 chunk_revisions, Stage 6 upload staging, Stage 7 background jobs, and Stage 8 publication manifests & tombstone recycle bin in an interactive governance UI with chunking strategy/size/overlap configuration, live chunk preview, and document restore.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/document_chunks.go (read-only chunk_revisions list/detail filtered by ReadSnapshot / kb_id + doc_id)
  - go-backend/internal/httpserver/documents_native.go (GET /api/documents/{doc_id}/chunks + GET /api/v1/admin/knowledge-bases/{kb_id}/publications summary)
  - go-backend/internal/httpserver/knowledge_bases_business.go (validate & persist parser_profile chunk_size/chunk_overlap/strategy + model bindings)
- **Python Backend Targets**:
  - backend/api/routes/doc_qa_internal.py or chunk preview helper via /api/internal/documents/preview-chunks (update route inventory) or deterministic dry-run job preview
  - Ensure B09 storage provider policy validation on KB storage_prefix/provider metadata when configured
- **Frontend Targets**:
  - frontend/src/pages/Admin/KnowledgeBasePage.tsx (tabs: Active Docs + Publication Manifest Badges, Chunking Strategy Config + Live Preview Dialog, Chunk Inspector Drawer, Tombstone Recycle Bin & Restore button, Live Job Progress bar)
  - frontend/src/services/documents.ts (chunks listing, preview, publication status, delete/restore helpers)
- **DB Migrations**:
  - None required for core tables (leverages existing knowledge_bases.parser_profile, chunk_revisions, document_publications, publication_manifests, document_upload_stagings)
- **Security & Architecture Invariants**:
  - Chunk listing respects Stage 9 ReadSnapshot / delete_epoch invariants — deleted documents never surface stale chunks
  - Restored documents display graph_status='pending' / requires rebuild badge matching Stage 12 non-resurrection invariant
  - Dry-run chunk preview performs zero writes to PG, Neo4j, or Milvus
- **Acceptance Criteria**:
  - User can configure chunk size/overlap, preview split chunks prior to commit, inspect current/historical chunk_revisions + Neo4j/Milvus projection status, and delete/restore documents from recycle bin
  - Live build/reindex job progress updates cleanly via polling /api/v1/admin/jobs
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: chunking config/preview, chunk inspector, publication badges, recycle bin/restore, job progress. DEFERRED_TO_LATER_WOS: parent-child two-level chunking & AI question generation (GI-WO-120.03).

#### `GI-WO-110.05` — Enterprise Audit Ledger & Ops Control UI
- **Batch / Stage Target**: `Batch 1` / `Stage 15`
- **Dependencies**: `GI-WO-110.01`
- **WeKnora 0.9.0 Parity Reference**: GraphInsight Enterprise Operations Console (Stage 11 + Stage 12 UI Surface)
- **Objective**: Expose Stage 11 fail-closed audit ledger, durable rejection spill status, global replay trigger, and Stage 12 ops_protocol_state write_freeze/switchover governance inside the Admin Console.
- **Go Backend Targets**:
  - go-backend/internal/httpserver/admin_audit_native.go (keep existing /api/v1/admin/audit/events, /status, /replay + global-only authz intact)
  - go-backend/internal/httpserver/ops_control_native.go (expose read-only GET /api/v1/admin/ops/status and admin-gated POST /api/v1/admin/ops/write-freeze / /reconcile under OpsWriteFreezeGuard exemption for ops control + global super_admin authz + same_tx audit)
  - go-backend/internal/httpserver/handlers.go (register /api/v1/admin/ops/*)
- **Python Backend Targets**:
  - Optional /api/internal/ops/reconcile signed internal trigger wrapping ops_reconcile_supervisor.run_reconciliation_sweep (or executed via admin_jobs reconcile job type)
- **Frontend Targets**:
  - frontend/src/pages/Admin/AuditLedgerPage.tsx (filter by trace_id, action, outcome, source_plane, kb_id; spill status card; global-admin replay button)
  - frontend/src/pages/Admin/OpsControlPage.tsx (display ops_protocol_state switchover_state, write_freeze banner, protocol/schema versions, explicit confirmation dialog for maintenance freeze/reconcile)
  - frontend/src/pages/Admin/LogsPage.tsx & MonitorPage.tsx (cross-link to Audit Ledger & Ops Status)
  - frontend/src/services/auditOpsService.ts (typed wrappers for /api/v1/admin/audit/events* & /api/v1/admin/ops/*)
- **DB Migrations**:
  - None (reads existing audit_event_ledger, audit_event_consumptions, ops_protocol_state)
- **Security & Architecture Invariants**:
  - Preserve Stage 11 global-only authz on /events/status and /events/replay; scoped operators see only authorized KBs in /events
  - Ops status & unfreeze routes remain reachable while write_freeze=true (deadlock-free recovery)
  - All audit detail payloads strictly pass Stage 11 redaction (0 raw secret exposure)
- **Acceptance Criteria**:
  - Audit Ledger UI filters by trace_id across Go/Python planes, displays spill_pending_lines, and global super_admin executes replay with idempotent consumption check
  - Ops Control UI reflects live write_freeze state and refuses unauthorized non-global toggles with 403 + rejection audit
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: Stage 11 audit ledger + replay UI and Stage 12 ops freeze/reconcile UI. DEFERRED_TO_LATER_WOS: scheduled AI automations (GI-WO-130.03).

### Batch 2: ReAct Agent Engine, MCP & Advanced Ingestion (`Stage 16, Stage 17, Stage 18`)

#### `GI-WO-120.01` — Custom Agent Registry & ReAct Multi-Step Reasoning Engine
- **Batch / Stage Target**: `Batch 2` / `Stage 16`
- **Dependencies**: `GI-WO-110.02`, `GI-WO-110.03`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Custom Agents + Builtin Presets + ReAct Multi-Step Reasoning Engine
- **Objective**: Introduce configurable Agent profiles (presets FastQA, SmartReasoning/ReAct, GraphAnalyst, WikiQA), prompt template variables, 10 granular tool toggles (search_kb, read_doc, list_docs, query_graph, nl2cypher, web_search, think, plan, ask_user, review_history), and streaming ReAct thought/action/observation frames over Stage 10 Go SSE with ReadSnapshot pinning on every retrieval tool call.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/agent_profiles.go (agent_profiles CRUD + builtin preset protection)
  - go-backend/internal/httpserver/agents_native.go (/api/v1/agents, /api/v1/agents/{id}, OpsWriteFreezeGuard + same_tx audit)
  - go-backend/internal/httpserver/generations_native.go (accept optional agent_id + tool approval/resume callbacks; stream structured thought/action/observation/tool_error/citation frames on docqa_stream_events)
  - go-backend/internal/httpserver/handlers.go (register /api/v1/agents* behind qa:ask / config:write)
- **Python Backend Targets**:
  - backend/admin/models.py (AgentProfile ORM table)
  - backend/services/agent_react_engine.py (bounded max-step ReAct loop, prompt variable interpolation, 10 tool implementations; every KB/doc/graph retrieval tool opens and verifies ReadSnapshot before reading PG/Neo4j/Milvus)
  - backend/api/routes/agent_internal.py + api/route_registry.py (/api/internal/agent/execute signed via Stage 4 verify_delegation_live; update check_python_internal_route_inventory_unit.py)
- **Frontend Targets**:
  - frontend/src/services/agentService.ts (Agent profile DTOs + stream event types matching Stage 10 cursor model)
- **DB Migrations**:
  - backend/admin/migrate_agent_profiles.py (--action migrate/rollback creating agent_profiles + idempotent 4 builtin presets + rollback smoke case)
- **Security & Architecture Invariants**:
  - Every retrieval tool (search_kb, read_doc, list_docs, query_graph, nl2cypher) MUST enforce Go-authorized kb_ids + ReadSnapshot delete_epoch guard + ReadSnapshotClose
  - Builtin presets cannot be deleted (HTTP 409); prompt inputs redacted in audit_event_ledger via Stage 11 redact_prompt_text
  - Bounded max_iterations, per-tool timeout, and Stage 10 cancel/auth_version revocation check between every ReAct step
- **Acceptance Criteria**:
  - ReAct loop executes multi-step thought -> query_graph/search_kb -> observation -> grounded answer streamed over Stage 10 SSE with monotonic seq & last_seq reconnect
  - Tombstoned or cross-KB documents remain invisible to all 10 tools
  - Go L2 Real-PG & Python unit suites prove mid-ReAct :cancel and auth_version revocation halt tool execution immediately
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: agent_profiles registry, 4 builtin presets, ReAct engine + 10 core tools, ReadSnapshot per tool call, SSE trace frames. DEFERRED_TO_LATER_WOS: external MCP tool discovery (GI-WO-120.02), web_search provider backends (GI-WO-120.03), 11-section UI editor (GI-WO-120.04).

#### `GI-WO-120.02` — MCP Client Service & Tool Governance
- **Batch / Stage Target**: `Batch 2` / `Stage 17`
- **Dependencies**: `GI-WO-120.01`, `GI-WO-110.05`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 MCP Service Management + Per-Tool Approval Governance
- **Objective**: Add an MCP client service enabling admins to register external MCP servers (stdio/SSE/Streamable-HTTP policy-gated), discover tools dynamically, configure per-tool permission policies (read_only / confirm_before_write / auto), and execute remote tools inside ReAct under SSRF, timeout, and fail-closed audit guardrails.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/mcp_registry.go (mcp_servers, mcp_tools CRUD + encrypted auth headers)
  - go-backend/internal/httpserver/mcp_admin_native.go (/api/v1/admin/mcp/servers*, /:discover-tools, /:approve-tool-call under OpsWriteFreezeGuard + audit)
  - go-backend/internal/httpserver/handlers.go (register /api/v1/admin/mcp/*)
- **Python Backend Targets**:
  - backend/admin/models.py (MCPServer, MCPTool ORM tables)
  - backend/services/mcp_client_service.py (MCP transport adapter, strict URL/IP SSRF validator blocking loopback/link-local/RFC1918 unless explicitly allowlisted, response size cap, timeout)
  - backend/services/agent_react_engine.py (integrate MCP tools; pause generation awaiting human approval when policy is confirm_before_write)
  - backend/api/routes/mcp_internal.py + api/route_registry.py (/api/internal/mcp/discover & /api/internal/mcp/invoke behind verify_delegation_live; update inventory unit)
- **Frontend Targets**:
  - frontend/src/services/mcpService.ts (typed MCP server/tool DTOs consumed in GI-WO-120.04)
- **DB Migrations**:
  - backend/admin/migrate_mcp_registry.py (--action migrate/rollback creating mcp_servers & mcp_tools with CHECK constraints on transport & permission_mode + rollback smoke)
- **Security & Architecture Invariants**:
  - MCP auth headers/tokens envelope-encrypted at rest and never exposed in GET responses or audit_event_ledger
  - Strict SSRF blocklist (169.254.0.0/16, metadata endpoints, raw local sockets) + explicit stdio disablement or admin-only allowlist
  - confirm_before_write tools fail closed without executing until explicit signed user approval
- **Acceptance Criteria**:
  - MCP tool discovery persists tool schemas & default read_only policy; confirm_before_write pauses ReAct stream until approved or rejected
  - SSRF private/metadata URLs rejected with rejection audit event in audit_event_ledger
  - Timeout/malformed MCP payload degrades safely as tool observation error without crashing worker or leaking credentials
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: inbound MCP client, tool governance, confirm_before_write gate, SSRF guardrails. DEFERRED_TO_LATER_WOS: Toolbox UI (GI-WO-120.04), outbound GraphInsight MCP server (GI-WO-130.02).

#### `GI-WO-120.03` — Pluggable Web Search & Multi-Parser / Parent-Child Chunking Pipeline
- **Batch / Stage Target**: `Batch 2` / `Stage 16`
- **Dependencies**: `GI-WO-110.03`, `GI-WO-110.04`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Parent-Child Chunking + DocReader/Multi-Parser Routing + AI Question Gen + Web Search Providers
- **Objective**: Upgrade ingestion and external search: add two-level parent-child chunking (compatible with chunk_revisions & Milvus graphinsight_chunks_v3 explicit content_revision), absorb B11 AppendWithExactOverlap and B09 storage allowlist, add per-extension parser routing (DocReader/MinerU/MarkItDown/Simple/VLM-OCR/ASR), optional AI-generated chunk questions, and pluggable web_search providers.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/web_search_config.go (web search provider config CRUD with masked API key)
  - go-backend/internal/httpserver/admin_web_search_native.go (/api/v1/admin/web-search/providers + test endpoint)
  - go-backend/internal/httpserver/knowledge_bases_business.go (parser routing matrix & parent-child chunking profile validation)
- **Python Backend Targets**:
  - backend/services/document_parser.py (ParentChildSplitter, B11 AppendWithExactOverlap helper, DocReader/MarkItDown/MinerU/VLM/ASR/Simple extension router, B09 storage provider allowlist guard)
  - backend/services/chunk_revision_lifecycle.py & backend/services/document_graph_service.py (store parent_chunk_id/chunk_level in chunk_revisions + AI-generated questions as searchable vector/graph augmentation while preserving Neo4j/Milvus v3 content_revision INT64 contract)
  - backend/services/web_search_service.py (pluggable providers e.g. DuckDuckGo/Bing/Tavily/SearXNG with SSRF & timeout guardrails wired into agent_react_engine.py web_search tool)
- **Frontend Targets**:
  - frontend/src/services/webSearchService.ts (typed provider DTOs consumed in GI-WO-120.04)
- **DB Migrations**:
  - backend/admin/migrate_parent_child_chunks.py (--action migrate/rollback adding parent_chunk_id, chunk_level, generated_questions_json to chunk_revisions & web_search_providers table + rollback smoke)
- **Security & Architecture Invariants**:
  - Milvus graphinsight_chunks_v3 explicit INT64 content_revision & Neo4j projection parity remain 100% intact (B11 exact overlap tested via pure unit checks)
  - B09 storage allowlist validates provider/type explicitly without relaxing B03 upload MIME/size enforcement
  - Web search fetcher enforces SSRF blocklist, domain/rate caps, and prompt redaction
- **Acceptance Criteria**:
  - Parent-child ingestion indexes child chunks in Milvus v3 + links parent context cleanly; AppendWithExactOverlap passes Unicode/empty/negative/overflow unit tests
  - Extension parser router dispatches PDF/Office/Markdown/Image/Audio to configured adapter with deterministic fallback
  - Web search provider returns sanitized snippets to web_search tool with encrypted credentials masked
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: parent-child chunking, B09+B11 absorption, multi-parser router, chunk question gen, web search backend. DEFERRED_TO_LATER_WOS: UI settings forms (GI-WO-120.04).

#### `GI-WO-120.04` — Batch 2 Frontend Studio (Agent 11-Section Editor, MCP/WebSearch Toolbox & ReAct Timeline)
- **Batch / Stage Target**: `Batch 2` / `Stage 18`
- **Dependencies**: `GI-WO-120.01`, `GI-WO-120.02`, `GI-WO-120.03`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Agent 11-Section Editor + MCP Toolbox UI + ReAct Reasoning Trace Timeline
- **Objective**: Deliver the complete Batch 2 product UI: 11-section Agent configuration studio, MCP & Skills Toolbox management page, Web Search configuration UI, parent-child/parser routing controls in KB settings, and live collapsible ReAct thought/action/observation timeline + tool approval modal inside /chat.
- **Go Backend Targets**:
  - None beyond Batch 2 APIs (minor OpenAPI/DTO alignment if required)
- **Python Backend Targets**:
  - None (all execution remains behind Go API gateway)
- **Frontend Targets**:
  - frontend/src/pages/Agents/AgentStudioPage.tsx (11-section editor: Identity, Model, Prompts/Vars, Mode, Tools, Knowledge Bases, Web Search, MCP Servers, Guardrails/Limits, Output, Preview)
  - frontend/src/pages/Admin/ToolboxPage.tsx (MCP server cards, discovered tools table, per-tool policy selector, Web Search providers tab)
  - frontend/src/components/ChatPanel/ReActTimeline.tsx (collapsible thought -> tool call -> observation cards + confirm_before_write interactive approval prompt inside ChatWorkbenchPage)
  - frontend/src/pages/Admin/KnowledgeBasePage.tsx (parent-child & per-extension parser profile controls)
- **DB Migrations**:
  - None
- **Security & Architecture Invariants**:
  - Secrets/headers in MCP & WebSearch forms strictly write-only / masked
  - Agent & Toolbox state scoped to active principal/KB epochs; switching user clears cached tool approvals immediately
- **Acceptance Criteria**:
  - 11-section Agent editor creates/updates/clones custom agents and guards builtin presets from deletion
  - /chat renders real-time ReAct reasoning timeline with tool arguments/citations and interactive confirm_before_write approval
  - triple tsc --noEmit --incremental false = 0/0/0 and offline unit suites pass
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: full Batch 2 frontend studio & timeline. DEFERRED_TO_LATER_WOS: API keys, embed widget, Wiki, Shared Spaces (Batch 3).

### Batch 3: External Ecosystem, Wiki, Automations, Artifacts & Collaboration (`Stage 19, Stage 20, Stage 21, Stage 22`)

#### `GI-WO-130.01` — Scoped API Keys, REST API Playground & Embeddable Web Chat Widget (B10 CSP)
- **Batch / Stage Target**: `Batch 3` / `Stage 19`
- **Dependencies**: `GI-WO-110.05`, `GI-WO-120.01`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 API Key Access + OpenAPI Playground + Embeddable Web Widget + B10 Embed Origin/CSP
- **Objective**: Enable programmatic external integration via scoped hashed API keys bound to auth_version, RBAC permissions, KB scope, and rate limits; add an interactive REST API Playground and an embeddable Web Chat Widget enforcing B10 Origin allowlist and strict HTTP Content-Security-Policy frame-ancestors.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/api_keys.go (api_keys CRUD: SHA-256 token hash, key_prefix, scoped kb_ids/agent_id/permissions, expires_at, revoked_at, auth_version)
  - go-backend/internal/httpserver/api_keys_native.go (/api/v1/admin/api-keys* + token issuance shown once + immediate revocation)
  - go-backend/internal/httpserver/authz_middleware.go (authenticate X-API-Key / Bearer gi_live_* tokens in Go gateway without relaxing user JWT auth_version checks)
  - go-backend/internal/httpserver/embed_csp.go (B10 NormalizeOrigin + fail-closed HTTP Content-Security-Policy frame-ancestors header middleware for /embed/* and widget endpoints)
- **Python Backend Targets**:
  - backend/admin/models.py (ScopedAPIKey, EmbedWidgetConfig ORM tables)
  - None for public routes (external API callers always enter via Go gateway)
- **Frontend Targets**:
  - frontend/src/pages/Admin/DeveloperPortalPage.tsx (API key lifecycle UI, copy-once modal, interactive REST API Playground, embed snippet generator & Origin allowlist editor)
  - frontend/src/pages/Embed/EmbedChatWidget.tsx (lightweight scoped widget view served under B10 CSP headers)
- **DB Migrations**:
  - backend/admin/migrate_api_keys_and_embed.py (--action migrate/rollback creating api_keys & embed_widget_configs with partial unique indexes & rollback smoke)
- **Security & Architecture Invariants**:
  - API keys stored exclusively as SHA-256 hash; plaintext shown once at creation and zero plaintext in logs/audit_event_ledger
  - B10 NormalizeOrigin rejects wildcard root domains, mismatched ports, invalid IPv6, and malformed inputs fail-closed; sets strict frame-ancestors CSP
  - API key queries enforce explicit ReadSnapshot + scoped kb_ids + per-key rate limiting
- **Acceptance Criteria**:
  - Scoped API key accesses authorized /api/docqa and /api/v1/docqa/generations within its kb_ids and fails closed 403 outside scope or 401 immediately upon revocation
  - Embed widget enforces exact Origin allowlist and returns Content-Security-Policy frame-ancestors header
  - Playground executes live sanitized test requests without leaking credentials
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: scoped API keys, REST playground, B10-compliant embed widget. DEFERRED_TO_LATER_WOS: outbound MCP server & IM webhooks (GI-WO-130.02).

#### `GI-WO-130.02` — Outbound MCP Server Endpoint, CLI Contract & IM Webhook Integration Framework
- **Batch / Stage Target**: `Batch 3` / `Stage 20`
- **Dependencies**: `GI-WO-120.02`, `GI-WO-130.01`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Outbound MCP Server + CLI + IM Bot Connectors (WeCom/Feishu/DingTalk/Slack)
- **Objective**: Expose GraphInsight's KB search, ReadSnapshot-pinned retrieval, and Neo4j graph query tools as an authenticated outbound MCP Server endpoint through Go, ship a thin CLI wrapper contract, and add an IM Webhook adapter framework (WeCom, Feishu, DingTalk, Slack) with cryptographic signature verification and replay protection.
- **Go Backend Targets**:
  - go-backend/internal/httpserver/mcp_outbound_native.go (/api/v1/mcp SSE/Streamable-HTTP server endpoint gated by Scoped API Key / JWT + ReadSnapshot)
  - go-backend/internal/httpserver/im_webhooks_native.go (/api/v1/webhooks/im/{provider} verifying HMAC signatures, timestamp window, and nonce replay idempotency before dispatching chat generation)
  - go-backend/internal/adminstore/im_channels.go (im_webhook_channels CRUD with encrypted signing secrets + bound agent_id/kb_ids)
- **Python Backend Targets**:
  - backend/admin/models.py (IMWebhookChannel ORM table)
  - backend/services/im_adapters/* (stateless payload normalization & reply formatting for WeCom/Feishu/DingTalk/Slack behind Go internal delegation)
- **Frontend Targets**:
  - frontend/src/pages/Admin/IntegrationsPage.tsx (IM channel binding UI, webhook callback URLs, outbound MCP endpoint copy + CLI usage guide)
- **DB Migrations**:
  - backend/admin/migrate_im_channels.py (--action migrate/rollback creating im_webhook_channels & webhook_nonces + rollback smoke)
- **Security & Architecture Invariants**:
  - Outbound MCP server tools ALWAYS open ReadSnapshot and obey API key/user kb_ids (never expose raw Neo4j driver directly)
  - IM webhooks verify provider-specific cryptographic signature + timestamp skew + nonce uniqueness before any agent/LLM invocation (fail-closed 401 + rejection audit)
  - Channel signing secrets encrypted at rest and never printed or echoed
- **Acceptance Criteria**:
  - Standard MCP client connects via Scoped API Key and invokes search_kb & query_graph respecting ReadSnapshot isolation
  - Tampered/replayed IM webhook signatures fail closed 401 with audit_event_ledger record; valid signed events return grounded replies
  - CLI contract supports non-interactive login/API-key auth, KB upload, build-graph polling, and ask/mcp smoke
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: outbound MCP server, IM webhook framework + UI, CLI spec. DEFERRED_TO_LATER_WOS: Wiki/Artifacts/Automations (GI-WO-130.03).

#### `GI-WO-130.03` — Wiki KB Mode, Artifacts Center & Scheduled AI Automations
- **Batch / Stage Target**: `Batch 3` / `Stage 21`
- **Dependencies**: `GI-WO-120.01`, `GI-WO-120.03`, `GI-WO-120.04`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Wiki Mode + Artifacts Showcase + Scheduled AI Workflows
- **Objective**: Add Wiki KB mode (LLM-compiled interlinked wiki pages synthesized from ReadSnapshot-pinned sources plus interactive Wiki + Neo4j concept graph view), a versioned Artifacts Center (generated markdown reports, tables, charts, HTML previews), and Scheduled AI Automations cleanly separated from Stage 7 admin_jobs with fencing leases and human-in-the-loop approval gates.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/wiki_artifacts_automations.go (wiki_pages, generated_artifacts, ai_automations, automation_runs stores)
  - go-backend/internal/httpserver/wiki_artifacts_native.go (/api/v1/kbs/{id}/wiki*, /api/v1/artifacts*, /api/v1/automations* + HITL approve/reject run endpoints under OpsWriteFreezeGuard + audit)
- **Python Backend Targets**:
  - backend/admin/models.py (WikiPage, GeneratedArtifact, AIAutomation, AutomationRun ORM tables)
  - backend/services/wiki_compiler.py (ReadSnapshot-pinned synthesis of KB docs + Neo4j entities into interlinked wiki pages via admin_jobs job_type='compile_wiki')
  - backend/services/automation_scheduler.py (cron/interval dispatcher respecting ops_protocol_state write_freeze, lease fencing, and HITL pending_approval state)
- **Frontend Targets**:
  - frontend/src/pages/Wiki/WikiKBPage.tsx (hierarchical wiki tree, markdown + citation viewer, Wiki-to-Graph concept explorer)
  - frontend/src/pages/Artifacts/ArtifactsCenterPage.tsx (filterable cards + sandboxed HTML/table/document preview)
  - frontend/src/pages/Automations/AutomationsPage.tsx (schedule builder, run history, pending human approval inbox)
- **DB Migrations**:
  - backend/admin/migrate_wiki_artifacts_automations.py (--action migrate/rollback creating wiki_pages, generated_artifacts, ai_automations, automation_runs + rollback smoke)
- **Security & Architecture Invariants**:
  - Wiki compilation & AI automations open ReadSnapshot against current delete_epoch; deleted docs trigger wiki stale/rebuild badge without resurrecting deleted claims
  - Automation runs that invoke external webhooks/MCP write tools MUST halt in pending_approval until signed human approval (never bypass write_freeze)
  - HTML/SVG artifact preview renders inside sandboxed iframe (sandbox='' / no same-origin script execution)
- **Acceptance Criteria**:
  - Compiling a KB produces interlinked wiki_pages with source citations and interactive graph edges; deleting a source doc marks affected wiki pages stale
  - Artifacts Center stores and previews agent-generated tables/reports safely inside sandboxed viewer
  - Scheduled automation acquires fenced lease, skips cleanly under write_freeze, and requires HITL approval for write actions
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: Wiki KB mode, Artifacts Center, HITL Scheduled AI Automations. DEFERRED_TO_LATER_WOS: Shared Spaces & cross-session memory (GI-WO-130.04).

#### `GI-WO-130.04` — Shared Spaces (Invite-Code Collaboration) & Cross-Session Long-Term Memory
- **Batch / Stage Target**: `Batch 3` / `Stage 22`
- **Dependencies**: `GI-WO-110.04`, `GI-WO-120.01`, `GI-WO-130.03`
- **WeKnora 0.9.0 Parity Reference**: WeKnora 0.9.0 Shared Spaces (Invite Collaboration) + User Long-Term Memory
- **Objective**: Deliver cross-workspace Shared Spaces (invite-code membership, role-bounded KB & Agent sharing extending Stage 2/9 scope_type and ReadSnapshot ACL without altering frozen core auth files) and Cross-Session Long-Term Memory with full user inspection, approval, editing, archiving, and GDPR/audit-safe export.
- **Go Backend Targets**:
  - go-backend/internal/adminstore/shared_spaces.go (shared_spaces, space_members, space_invites, space_resources, user_memories CRUD)
  - go-backend/internal/httpserver/spaces_memory_native.go (/api/v1/spaces*, /api/v1/spaces/join, /api/v1/memories* + /memories:export behind authz + OpsWriteFreezeGuard + same_tx audit)
  - go-backend/internal/httpserver/qa_scope.go & go-backend/internal/adminstore/read_snapshot.go (additive space ACL resolver extending authorized kb_ids when space membership is active and non-revoked)
- **Python Backend Targets**:
  - backend/admin/models.py (SharedSpace, SpaceMember, SpaceInvite, SpaceResource, UserMemory ORM tables)
  - backend/services/memory_service.py (opt-in memory candidate extraction stored as pending_review or active per user policy, injected into chat/agent context under strict user_id + kb isolation)
  - backend/services/read_snapshot.py (verify space grant validity alongside delete_epoch when snapshot is opened via space context)
- **Frontend Targets**:
  - frontend/src/pages/Spaces/SharedSpacesPage.tsx (space directory, invite-code generator/redeemer, member role management, shared KB/Agent picker)
  - frontend/src/pages/Profile/MemoryCenterPage.tsx (inspect, approve, edit, archive, delete, and export long-term memories)
- **DB Migrations**:
  - backend/admin/migrate_spaces_and_memory.py (--action migrate/rollback creating shared_spaces, space_members, space_invites, space_resources, user_memories + rollback smoke)
- **Security & Architecture Invariants**:
  - Invite codes hashed/bounded by expiry & max_uses; joining/leaving/revoking space membership immediately invalidates cached ReadSnapshot & generation streams (auth_version / grant check)
  - Stage 2-4 frozen 9/9 files stay untouched; space scope extends additive ACL resolver without introducing default-KB fallback
  - Cross-session memory is strictly private per user_id (never shared across space members) and user-controllable (approve/archive/delete/export)
- **Acceptance Criteria**:
  - User B redeems invite code to access User A's shared KB/Agent in read-only or contributor role; revoking User B immediately blocks subsequent queries & generations
  - Memory Center allows inspecting, approving, editing, archiving, and exporting JSON memories with zero cross-user leakage
  - All Stage 2-12 + B09-B11 boundary guards & Real-PG L2 isolation tests pass 100%
- **Scope Boundary (`deferred_vs_in_scope`)**: IN_SCOPE: Shared Spaces with invite ACL + Long-Term Memory Center. EXPLICITLY_OUT_OF_SCOPE: breaking changes to Stage 2-4 frozen contracts or external multi-region federation.
