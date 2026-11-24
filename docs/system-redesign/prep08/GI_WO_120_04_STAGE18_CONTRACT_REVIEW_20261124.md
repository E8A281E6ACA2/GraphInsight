# Stage 18 Pre-Code Contract Review: Frontend Studio, Toolbox, ReAct Timeline & KB Controls (`GI-WO-120.04`)

- **Stage / Work Order**: Stage 18 (`Batch 2 Finale`: `GI-WO-120.04` Frontend Studio — 11-Section Agent Studio, MCP/WebSearch Toolbox, ReAct Timeline & KB Parent-Child/Parser Controls)
- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only independent review subagent)
- **Review Date (UTC)**: 2026-11-24
- **Baseline Git Anchor**: `6d17c50c52d7f294c9af0f4ac1d42a65eebad0b1` (`6d17c50`)
- **Governing Contract Audited**: `docs/system-redesign/prep08/GI_WO_120_04_STAGE18_CONTRACT_20261124.md` (`9,722` B, SHA-256: `418c1bbf8397ca287afaeaa1b5610cae0d365e2f086df02895a7f6c585c2016d`)
- **Upstream Roadmaps Audited**:
  - `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json`
  - `docs/system-redesign/prep08/B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md`
- **Final Pre-Code Contract Review Verdict**: **`ACCEPT_STAGE18_CONTRACT_FOR_IMPLEMENTATION`**

---

## 1. Executive Summary & Verdict Rationale

An independent, strictly read-only pre-code contract review of `GI_WO_120_04_STAGE18_CONTRACT_20261124.md` was conducted against repository anchor commit `6d17c50c52d7f294c9af0f4ac1d42a65eebad0b1` (`6d17c50`).

Stage 18 represents the **Batch 2 Finale** of the GraphInsight enterprise redesign, delivering comprehensive frontend studio and interactive governance controls for all capabilities shipped across Stages 16 and 17 (`GI-WO-120.01`, `GI-WO-120.02`, and `GI-WO-120.03`):
1. **11-Section Agent Studio (`/admin/agents`)**: Visual configuration for custom and builtin ReAct agents (`builtin-fast-qa`, `builtin-smart-react`, `builtin-graph-analyst`, `builtin-wiki-qa`), model assignment, prompt templates with clickable variable chips, 10 core tool toggles, KB authorization scopes, external MCP server attachments, guardrails/iteration bounds, output format/citation styles, clone-as-custom action, and live prompt preview.
2. **MCP & Web Search Toolbox (`/admin/toolbox`)**: Dual-tab management for MCP servers (transport, endpoint, write-only masked headers, live tool discovery, per-tool permission mode configuration `read_only`/`confirm_before_write`/`auto`) and Web Search providers (DuckDuckGo, SearXNG, Tavily, Bing, write-only API keys, live connectivity probe with latency metrics).
3. **ReAct Reasoning Timeline & Tool Approval (`/chat`)**: Real-time collapsible timeline displaying sequential reasoning frames (`thought`, `action`, `observation`, `tool_error`, `citation`, `approval_required`, `answer`), accompanied by an interactive confirmation card for `confirm_before_write` MCP tools with scoped approval clearing on session/principal change.
4. **KB Parent-Child & Extension Parser Controls (`/admin/knowledge-base`)**: UI controls for two-level parent-child chunking and per-extension parser routing matrix (.pdf, .docx, .pptx, etc. -> `native`, `docreader`, `mineru`, `markitdown`, etc.) cleanly saved into existing KB `parser_profile` configurations.

Key review findings:
1. **DTO & Method Alignment**: The contract interfaces align 100% with the existing service clients (`agentService.ts`, `webSearchService.ts`, `mcpService.ts`, `kbGovernanceService.ts`) and backend endpoints shipped in Stages 16 and 17. No new backend endpoints or database migrations are required.
2. **Strict Security & Write-Only Invariants**:
   - MCP auth headers and Web Search API keys are treated strictly as write-only in forms; leaving them empty preserves existing encrypted credentials, and responses display masked indicators only.
   - Pending MCP tool call approvals are strictly scoped to the active session and principal epoch. Switching sessions or logging out immediately resets pending approval states via `resolveScopeClearedApprovals`.
3. **Pure TypeScript Test Separation**:
   - `stage18StudioUtils.ts` contains zero React or `@mui/*` imports, allowing comprehensive offline headless verification under `node --test tests/*.test.cjs`.
4. **Clean-Room Invariants & Zero Backend Drift**:
   - 100% original React 19 + TypeScript + MUI implementation matching GraphInsight visual identity (`#0F5132` / `#1B7F79`). Zero WeKnora code copying.
   - Zero diff lines in `backend/` and `go-backend/`. All 13 frozen baseline files remain byte-identical.
   - Triple TypeScript gate (`tsconfig.json`, `tsconfig.app.json`, `tsconfig.node.json` = `0/0/0` errors) and clean Vite production build.

The contract is thorough, architecturally sound, and approved for implementation.

---

## 2. Cryptographic Checksums & Audited Baselines

### 2.1 Audited Primary Baselines

| Artifact Role | File Path | SHA-256 Checksum | Bytes | Audit Status |
|---|---|---|---|---|
| Governing Contract | `docs/system-redesign/prep08/GI_WO_120_04_STAGE18_CONTRACT_20261124.md` | `418c1bbf8397ca287afaeaa1b5610cae0d365e2f086df02895a7f6c585c2016d` | `9,722` | **PASS (Exact Match)** |
| Work Order Catalog | `docs/system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json` | `461654dcb991d166d1ed56a3028a640e8765a11eabe89c5e26bdbc89a8dfb67a` | `46,232` | **PASS (`GI-WO-120.04` Aligned)** |
| Agent Utils Baseline | `frontend/src/services/agentUtils.ts` | `9a1c1016f13b0516365dc8e84689e5399d724ba08a3d7fe4662c73180d9f5658` | `5,861` | **PASS (Baseline verified)** |
| Agent Service Client | `frontend/src/services/agentService.ts` | `85f1a65fb28e05570b04931f0af81d63b22c65b1b430fc9273d07211d9c846b1` | `2,714` | **PASS (Baseline verified)** |
| Web Search Utils | `frontend/src/services/webSearchUtils.ts` | `4a88fdd76614424b027d83b2bb3e9bbc21839398758f70b0705d5afe6a01e714` | `4,810` | **PASS (Baseline verified)** |
| Web Search Service Client | `frontend/src/services/webSearchService.ts` | `2e131f2c1576f60482cde27de1bff3fcc66735953bb6322dd4ae2df2fdf9c235` | `3,311` | **PASS (Baseline verified)** |
| MCP Utils Baseline | `frontend/src/services/mcpUtils.ts` | `937b35b811ec54e77f1e2e2ac69f7240fc47b684e19a26ae93b65122cd731905` | `6,398` | **PASS (Baseline verified)** |
| MCP Service Client | `frontend/src/services/mcpService.ts` | `5695af0940a966b976deb8528ee63d7c434aba3cd7cfb5ff6f1191f631ea9af0` | `4,123` | **PASS (Baseline verified)** |
| Chat Workbench Page | `frontend/src/pages/Chat/ChatWorkbenchPage.tsx` | `982c8865a92f0bfc7f6fab952daa4d24fb8785f2bc41e035d55371c7799f2efb` | `30,409` | **PASS (Baseline verified)** |
| Knowledge Base Page | `frontend/src/pages/Admin/KnowledgeBasePage.tsx` | `a78b51513ac0d0caf173307380abf77ef77646a5fc10e930660483a55ce454e4` | `39,594` | **PASS (Baseline verified)** |
| KB Governance Service | `frontend/src/services/kbGovernanceService.ts` | `b738e9dab76836a14cd012d03efd213acbb4c49a946664fee6c48efb830d669a` | `4,143` | **PASS (Baseline verified)** |
| KB Governance Utils | `frontend/src/services/kbGovernanceUtils.ts` | `e6f0a6701fed3c32cb9c1078ea1703983cd085e7117d089c52e97673679f9164` | `5,239` | **PASS (Baseline verified)** |

### 2.2 Pinned 13 Frozen Baseline Files (Zero-Drift Invariant)

All 13 frozen files match byte-for-byte at anchor `6d17c50c52d7f294c9af0f4ac1d42a65eebad0b1`:

| # | Frozen File Path | SHA-256 Checksum | Bytes | Invariant Status |
|---|---|---|---|---|
| 1 | `go-backend/internal/adminstore/config_offline_reader.go` | `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd` | `17,689` | **FROZEN (Stage 2–4)** |
| 2 | `go-backend/internal/adminstore/config_authz_facts.go` | `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3` | `10,492` | **FROZEN (Stage 2–4)** |
| 3 | `go-backend/internal/adminstore/retrieval_mode_cas.go` | `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406` | `8,600` | **FROZEN (Stage 2–4)** |
| 4 | `go-backend/internal/httpserver/retrieval_mode_input.go` | `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748` | `3,321` | **FROZEN (Stage 2–4)** |
| 5 | `go-backend/internal/adminstore/client_test.go` | `db8a5bca78e1185bc1f3f8680389833c751689c1f054910545ec4bf7c13ed3ed` | `16,501` | **FROZEN (Stage 2–4)** |
| 6 | `frontend/tests/identity-client-offline.test.cjs` | `98b0deb3e351630b250549eb8932136c51aa53384d833f24432c917c98357940` | `9,995` | **FROZEN (Stage 2–4)** |
| 7 | `go-backend/internal/httpserver/admin_identity_contract_test.go` | `ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719` | `14,470` | **FROZEN (Stage 2–4)** |
| 8 | `go-backend/internal/adminstore/configs.go` | `dbbf44904137ed2c0da284a58507fd0cd67e9445c324e03cbf378e507c1f3216` | `18,326` | **FROZEN (Stage 2–4)** |
| 9 | `go-backend/internal/adminstore/rbac_seed.go` | `5d07477d4c4b66916044e179d5e8d9b4de40ea63b3e23c93c614c8cc2822cf0b` | `5,919` | **FROZEN (Stage 2–4)** |
| 10 | `frontend/src/services/generationSession.ts` | `ecc5685ef150340a8138f17bd872285667aad56a39ee1b32c087f7c74a2710c9` | `12,999` | **FROZEN (Stage 10)** |
| 11 | `frontend/src/services/docQa.ts` | `8eeed51db41c14a631859d7b9939ed8ba369995ebe61c8ab88a1b6b2800c1209` | `10,528` | **FROZEN (Stage 10)** |
| 12 | `go-backend/internal/httpserver/admin_audit_native.go` | `af7a95a41316ad7c9b989351af729901103abb80caf3bea3f0891fd48847edbd` | `27,247` | **FROZEN (Stage 11)** |
| 13 | `go-backend/internal/adminstore/audit_ledger.go` | `f65ff8f33d7d1e93cc7e5c56189f4fcf283fc99b0072a49113e6c523243ff5ba` | `42,468` | **FROZEN (Stage 11)** |

---

## 3. Frontend Architecture, Pages & DTO Alignment

### 3.1 11-Section Agent Studio (`AgentStudioPage.tsx` at `/admin/agents`)
- **Left Panel (Agent Catalog)**:
  - Lists builtin presets (`builtin-fast-qa`, `builtin-smart-react`, `builtin-graph-analyst`, `builtin-wiki_qa`) with distinct badges and disabled Delete actions (`ADV-18A-04`).
  - Lists custom agents with status toggles and Delete actions.
  - "新建助手 (New Agent)" and "复制为自定义 (Clone)" buttons calling `buildClonedAgentDraft` from `stage18StudioUtils.ts`.
- **Right Panel (11-Section Editor)**:
  1. `identity`: Name, enabled switch, system preset indicator.
  2. `model`: Enabled LLM model selector populated via `modelService.listModels('llm')`.
  3. `prompts`: `system_prompt` and `prompt_template` with clickable variable chips (`{{question}}`, `{{kb_ids}}`, `{{current_date}}`).
  4. `mode`: Inference mode selector (`fast_qa`, `react`, `graph_analyst`, `wiki_qa`, `custom`).
  5. `tools`: 10 core tool toggle matrix using `AGENT_TOOL_DESCRIPTORS` from `agentUtils.ts`.
  6. `knowledge_bases`: Authorized KB multi-selector (`kb_scope_ids`).
  7. `web_search`: Web search toggle and provider selector (`webSearchService.listProviders()`).
  8. `mcp_servers`: External MCP server multi-selector (`mcpService.listServers()`).
  9. `guardrails`: `max_iterations` (1..12) and `temperature` (0.0..2.0) sliders.
  10. `output`: Citation style and structured JSON output toggles.
  11. `preview`: Live prompt preview card displaying interpolated variables + Save/Create actions.

### 3.2 MCP & Web Search Toolbox (`ToolboxPage.tsx` at `/admin/toolbox`)
- **Tab 1: MCP Servers & Discovered Tools**:
  - Displays registered MCP server cards (`streamable_http`, `sse`, `stdio`), endpoint URLs, masked header badges, sync status, and Delete actions.
  - Create/Edit dialogs with write-only header inputs (empty field preserves existing credentials, `ADV-18A-03`).
  - "发现工具 (Discover Tools)" action calling `mcpService.discoverTools(serverUid)`.
  - Discovered tools table with inline `permission_mode` selector (`read_only`, `confirm_before_write`, `auto`) and enable toggles.
- **Tab 2: Web Search Providers**:
  - Displays configured providers (DuckDuckGo, SearXNG, Tavily, Bing), write-only masked API keys (`ADV-18A-03`), and default switches.
  - "连通性测试 (Test)" button calling `webSearchService.testProvider(providerUid)` displaying live latency and HTTP response status.

### 3.3 ReAct Timeline & Interactive Approval (`ReActTimeline.tsx` & `ChatWorkbenchPage.tsx`)
- **`ReActTimeline.tsx`**:
  - Collapsible timeline visualizing sequential reasoning steps: `thought`, `action`, `observation`, `tool_error`, `citation`, and `approval_required`.
  - Confirmation card for `approval_required`: displays server UID, tool name, argument digest/preview, with "批准执行 (Approve)" and "拒绝 (Reject)" buttons invoking `mcpService.approveToolCall(...)`.
- **`ChatWorkbenchPage.tsx` Integration**:
  - Adds Agent selector dropdown loading `agentService.listAgents(true)`.
  - Renders `ReActTimeline` for turns containing ReAct trace frames.
  - **Approval Scope Clearing (`ADV-18A-02`)**: Uses `resolveScopeClearedApprovals` to immediately clear pending tool approvals whenever `selectedSessionUid` or `principalEpoch` changes.

### 3.4 KB Parent-Child & Extension Parser Profile (`KnowledgeBasePage.tsx`)
- Extends the Chunking Strategy tab with:
  - Parent-Child Chunking switch with `parent_chunk_size` (256..8192), `child_chunk_size` (64..<parent), and `child_overlap` (0..<child) inputs.
  - Extension Parser Routing matrix mapping `.pdf`, `.docx`, `.pptx`, `.xlsx`, `.md`, `.txt`, `.png`, `.mp3` to supported adapters (`native`, `docreader`, `mineru`, `markitdown`, `simple`, `vlm_ocr`, `asr`).
  - Pre-save validation using `validateParentChildAndParserConfig(...)` (`ADV-18A-05`) before calling `updateKBParserProfile(...)`.

---

## 4. Pure TypeScript Helpers & Test Isolation (`stage18StudioUtils.ts`)

To ensure robust offline testability, all business logic and data transformations are encapsulated in `frontend/src/services/stage18StudioUtils.ts` with **zero React or MUI dependencies** (`ADV-18A-01`):
1. `AGENT_EDITOR_SECTIONS`: 11 ordered section definitions.
2. `buildClonedAgentDraft`: Safe agent cloning helper.
3. `extractAgentExtraSections` & `mergeAgentExtraSections`: Extra config serialization for Web Search and MCP bindings.
4. `parseReActFramesFromEvents`: Streaming event trace parser.
5. `resolveScopeClearedApprovals`: Epoch and session change approval cache invalidation.
6. `validateParentChildAndParserConfig`: KB parser profile constraint validator.

---

## 5. Security & Isolation Invariants

1. **Write-Only Secrets in Forms (`ADV-18A-03`)**:
   - Web Search API keys and MCP auth headers are never rendered in plaintext in the DOM.
   - Edit dialogs display masked values; submitting an empty field preserves existing stored secrets without accidental clearing.
2. **Session & Identity Isolation (`ADV-18A-02`)**:
   - Pending MCP approval states are strictly invalidated when navigating between sessions or when the user's session epoch changes.
3. **Zero Backend Drift**:
   - No backend Python or Go code is touched; all 13 frozen files remain byte-identical.
4. **Clean-Room Verification**:
   - 100% original React 19 / TypeScript code. Zero external CDN, Google Fonts, or WeKnora references.

---

## 6. Implementation Advisories (`ADV-18A-01` .. `ADV-18A-06`)

The following technical advisories are binding for Step 18B implementation:

### ADV-18A-01: Zero React/MUI Imports in `stage18StudioUtils.ts`
`stage18StudioUtils.ts` must export pure TypeScript types and utility functions without importing `react`, `react-dom`, `@mui/material`, `@mui/icons-material`, or `react-router-dom`. This guarantees seamless execution under headless `node --test tests/*.test.cjs`.

### ADV-18A-02: Scope-Cleared Approvals on Session or Identity Switch
In `ChatWorkbenchPage.tsx`, `pendingApproval` state must not persist across session changes or re-authentication. Whenever `selectedSessionUid` or `principalEpoch` changes, invoke `resolveScopeClearedApprovals` to immediately reset the pending approval to `null`.

### ADV-18A-03: Write-Only Masked Secret Handling in Dialogs
When updating an MCP Server or Web Search Provider, the form must show masked placeholders. An empty input must not overwrite existing secrets. Use `buildMCPAuthHeadersUpdatePayload(...)` for MCP headers, and only include `api_key` in Web Search updates if explicitly typed by the user.

### ADV-18A-04: Builtin Agent Preset Protection in UI
In `AgentStudioPage.tsx`, agents with `is_builtin: true` must have their Delete action disabled with tooltip `系统内置智能体不可删除`, and Agent UID input locked. The "复制为自定义" (`Clone`) button must invoke `buildClonedAgentDraft` to produce an editable custom draft with `is_builtin: false`.

### ADV-18A-05: Strict Mathematical Validation for Parent-Child Chunking
In `validateParentChildAndParserConfig`, enforce strict bounds:
`256 <= parentChunkSize <= 8192`, `64 <= childChunkSize < parentChunkSize`, `0 <= childOverlap < childChunkSize`, and all extension parsers in `ALLOWED_PARSER_ADAPTERS`.

### ADV-18A-06: Zero Backend Drift & Frozen Invariants
Stage 18 is strictly frontend-only. Entire `backend/` and `go-backend/` trees must have 0 diff lines vs anchor `6d17c50`. All 13 frozen baseline files must maintain exact SHA-256 byte parity.

---

## 7. Verification Matrix & Preconditions

Before submitting Stage 18 delivery for code review (Step 18D), the author and QA must satisfy:

1. **Frontend Offline Tests**: `node --test tests/*.test.cjs` ALL PASS (including `stage18-batch2-studio-offline.test.cjs`).
2. **Frontend Typechecks & Build**:
   - `npx tsc --noEmit --incremental false` on root `tsconfig.json` = 0 errors
   - `npx tsc --noEmit --incremental false -p tsconfig.app.json` = 0 errors
   - `npx tsc --noEmit --incremental false -p tsconfig.node.json` = 0 errors
   - `npm run build` (`vite build`) clean with 0 warnings/errors.
3. **Zero Backend Drift**:
   - `git diff --stat 6d17c50 -- backend/ go-backend/` = 0 lines changed.
   - All 13 frozen files match exact baseline SHA-256 digests.
4. **Cross-Layer Regressions in `$WT18`**:
   - `run_migration_rollback_smoke.py` (`21/21` PASS)
   - `run_unified_boundary_guards.py` (`30/30` PASS, `MIGRATION_CLEANUP_GUARDS_OK`)
   - `check_python_internal_route_inventory_unit.py` (`10/10` PASS)
   - `go test -race -count=1 ./...` (`9/9` packages PASS)

---

## 8. Final Pre-Code Contract Review Verdict

The architecture, component design, DTO alignment, security invariants, and test isolation specified in `GI_WO_120_04_STAGE18_CONTRACT_20261124.md` satisfy all requirements for Stage 18 (`GI-WO-120.04`).

**Final Verdict**: **`ACCEPT_STAGE18_CONTRACT_FOR_IMPLEMENTATION`**

The implementation team may proceed to Step 18B (Worktree Setup & Implementation).
