# Stage 18 Architecture & Acceptance Contract (`GI-WO-120.04`)

- **Stage / Batch**: Stage 18 (`Batch 2 Finale`: Frontend Studio — 11-Section Agent Editor, MCP/WebSearch Toolbox, ReAct Timeline & KB Parent-Child/Parser Controls)
- **Work Order**: `GI-WO-120.04`
- **Repository Anchor (`HEAD`)**: `6d17c50c52d7f294c9af0f4ac1d42a65eebad0b1` (`6d17c50`)
- **Upstream Master Roadmap**: `B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md` & `B09_B11_WORK_ORDERS_20261124.json`
- **Clean-Room Originality Guarantee**:
  - **ZERO code copying from WeKnora**: 100% original React 19 + TypeScript + `@mui/material` components and pure TS utilities matching GraphInsight visual branding (`#0F5132` / `#1B7F79`, zero Vue/TDesign, zero external CDN/Google Fonts, clean natural UI copy without internal jargon).

---

## 1. Worktree Isolation & Zero Backend/Frozen Drift Guarantees

1. **Isolated Detached Worktree (`$WT18`)**:
   - Path: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage18-batch2-studio`
   - Base: `6d17c50c52d7f294c9af0f4ac1d42a65eebad0b1`
   - Symlink `frontend/node_modules` & `backend/.venv`.
2. **Zero Backend Changes**:
   - Entire `backend/` and `go-backend/` trees MUST have **0 diff lines** vs `6d17c50`.
   - All `13/13` frozen files (`9` Stage 2–4 frozen files + `generationSession.ts` + `docQa.ts` + `admin_audit_native.go` + `audit_ledger.go`) MUST remain byte-identical.
3. **Unscoped Client Parity**:
   - Continue using existing unscoped `agentService.ts`, `webSearchService.ts`, and `mcpService.ts` (Bearer token only, zero `api.ts`/`useGraphStore`/`X-KB-ID`).

---

## 2. Pure TS Helpers (`0` React / `@mui/*` Imports)

### `frontend/src/services/stage18StudioUtils.ts`
Must import zero React or MUI packages so `node --test` verifies every pure function offline:
1. **`AGENT_EDITOR_SECTIONS` (11 Sections)**:
   - Ordered array of 11 sections for the Agent Studio:
     `identity`, `model`, `prompts`, `mode`, `tools`, `knowledge_bases`, `web_search`, `mcp_servers`, `guardrails`, `output`, `preview`.
2. **`buildClonedAgentDraft(source: AgentProfileItem)`**:
   - Generates a safe custom clone payload (`is_builtin` never set; `agent_uid` cleared/auto-generated; `name` suffixed e.g. `"${source.name} (副本)"`; preserves `mode`, `model_uid`, `system_prompt`, `prompt_template`, `max_iterations`, `temperature`, `enabled_tools`, `kb_scope_ids`, `extra_config`).
3. **`extractAgentExtraSections(extraConfig)` & `mergeAgentExtraSections(base, updates)`**:
   - Safely persists `web_search_enabled`, `web_search_provider_uid`, `mcp_server_uids`, `output_format` (`markdown`/`structured_json`), `citation_style` inside `AgentProfileCreatePayload.extra_config` / `AgentProfileUpdatePayload.extra_config`.
4. **ReAct Timeline & Approval State Helpers**:
   - `AgentReActStep` interface (`step`, `kind`: `'thought' | 'action' | 'observation' | 'tool_error' | 'citation' | 'approval_required' | 'answer'`, `content`, `tool`, `metadata`, `timestamp`).
   - `parseReActFramesFromEvents(events)` safely extracts & sorts monotonic ReAct trace frames from stream events / assistant metadata.
   - `PendingMCPApprovalState` + `resolveScopeClearedApprovals(currentPrincipalEpoch, nextPrincipalEpoch, currentSessionUid, nextSessionUid, current)` returning `null` immediately whenever principal epoch OR active session UID changes!
5. **KB Parent-Child & Per-Extension Parser Profile Helpers**:
   - `ALLOWED_PARSER_ADAPTERS`: `['native', 'docreader', 'mineru', 'markitdown', 'simple', 'vlm_ocr', 'asr']`.
   - `EXTENSION_PARSER_DEFAULTS`: `.pdf`, `.docx`, `.pptx`, `.xlsx`, `.md`, `.txt`, `.png`, `.mp3`.
   - `validateParentChildAndParserConfig({ parentChildEnabled, parentChunkSize, childChunkSize, childOverlap, extensionParsers })`: enforces `parentChunkSize >= 256 && parentChunkSize <= 8192`, `childChunkSize >= 64 && childChunkSize < parentChunkSize`, `0 <= childOverlap < childChunkSize`, and every parser adapter in `ALLOWED_PARSER_ADAPTERS`.

---

## 3. UI Pages & Components (`GI-WO-120.04`)

### 3.1 `frontend/src/pages/Agents/AgentStudioPage.tsx` (`/admin/agents`)
- Wrapped in `<AdminLayout>`.
- **Left Panel**: Searchable list of builtin presets (`is_builtin=true` clearly badged; Delete button disabled/protected) & custom agents; "新建助手" button; "复制为自定义" (`Clone`) button calling `buildClonedAgentDraft` on any preset or custom agent.
- **Right Panel (11-Section Editor)**:
  1. **身份标识 (Identity)**: Name, Mode badge, Builtin/Enabled switches.
  2. **推理模型 (Model)**: Select enabled `llm` models from `modelService.listModels('llm')`.
  3. **提示词与模板变量 (Prompts & Vars)**: `system_prompt`, `prompt_template` with clickable variable chips (`{{question}}`, `{{kb_ids}}`, `{{current_date}}`).
  4. **推理模式 (Mode)**: `fast_qa`, `react`, `graph_analyst`, `wiki_qa`, `custom`.
  5. **内置工具权限 (10 Core Tools)**: Interactive toggle matrix using `AGENT_TOOL_DESCRIPTORS` (`search_kb`, `read_doc`, `list_docs`, `query_graph`, `nl2cypher`, `web_search`, `think`, `plan`, `ask_user`, `review_history`).
  6. **知识库范围 (Knowledge Bases)**: Multi-select authorized KBs (`kb_scope_ids`).
  7. **联网搜索接入 (Web Search)**: Toggle & select configured `WebSearchProviderItem` from `webSearchService.listProviders()`.
  8. **外部工具扩展 (MCP Servers)**: Select enabled `MCPServer`s from `mcpService.listServers()` (`extra_config.mcp_server_uids`).
  9. **护栏与预算上限 (Guardrails & Limits)**: `max_iterations` (`1..12`) slider & `temperature` (`0..2`) control.
  10. **输出格式规范 (Output)**: Citation & output style (`markdown`/`structured_json`) inside `extra_config`.
  11. **实时预览与保存 (Preview)**: Live interpolated prompt preview card + Save / Create / Delete actions via `agentService`.

### 3.2 `frontend/src/pages/Admin/ToolboxPage.tsx` (`/admin/toolbox`)
- Wrapped in `<AdminLayout>` with 2 clean MUI Tabs:
  1. **MCP 服务与工具治理 (MCP Servers & Tools)**:
     - Server list cards showing transport (`streamable_http` / `sse` / `stdio`), endpoint, `allow_private_hosts`, masked auth header indicator (`has_auth_headers`, `auth_headers_masked`), sync status badge, Create/Edit dialog (strictly write-only headers: blank preserves existing), Delete action.
     - "发现工具 (Discover Tools)" button invoking `mcpService.discoverTools(serverUid)`.
     - Discovered Tools table displaying `tool_name`, schema description, enable switch, and inline `permission_mode` select (`read_only`, `confirm_before_write`, `auto`) saving immediately via `mcpService.updateTool(...)`.
  2. **联网搜索引擎 (Web Search Providers)**:
     - Provider table/cards (`duckduckgo`, `searxng`, `tavily`, `bing`), write-only masked API key (`has_api_key`, `api_key_masked`), default switch, Create/Edit/Delete actions, and live "连通性测试 (Test)" button calling `mcp`/`webSearchService.testProvider(providerUid)` showing latency & status.

### 3.3 `frontend/src/components/ChatPanel/ReActTimeline.tsx` & `ChatWorkbenchPage.tsx`
- **`ReActTimeline.tsx`**:
  - Collapsible accordion/card timeline visualizing sequential `thought`, `action`, `observation`, `tool_error`, `citation`, and `approval_required` frames.
  - When a `confirm_before_write` pause (`approval_required`) arrives, displays an interactive confirmation card showing `server_uid`, `tool_name`, `args` preview, plus "批准执行" / "拒绝" buttons calling `mcpService.approveToolCall(...)`.
- **`ChatWorkbenchPage.tsx` Integration**:
  - Add Agent selector dropdown alongside Model selector (loading `agentService.listAgents(true)`), display `ReActTimeline` cleanly inside assistant turns / live stream, and automatically clear any `pendingApproval` state whenever active `selectedSessionUid` or `principalEpoch` changes!

### 3.4 `frontend/src/pages/Admin/KnowledgeBasePage.tsx`
- Extend the Chunking Strategy & Preview tab cleanly with:
  - **父子分层分段 (Parent-Child Chunking)** switch + `parent_chunk_size` / `child_chunk_size` / `child_overlap` controls.
  - **多解析器路由矩阵 (Per-Extension Parser Routing)** mapping `.pdf`, `.docx`, `.pptx`, `.xlsx`, `.md`, `.txt`, `.png`, `.mp3` -> `native | docreader | mineru | markitdown | simple | vlm_ocr | asr`.
  - Validated via `validateParentChildAndParserConfig(...)` before saving cleanly into existing KB `parser_profile` via `updateKBParserProfile(...)`.

### 3.5 Wiring, Copy Hygiene & Offline Tests
- Add `/admin/agents` (`AgentStudioPage`) and `/admin/toolbox` (`ToolboxPage`) routes in `App.tsx`, sidebar navigation items in `AdminLayout.tsx`, `CommandPalette` items in `commandPaletteUtils.ts`, and natural bilingual translations in `dictionaries.ts`.
- Add comprehensive `frontend/tests/stage18-batch2-studio-offline.test.cjs` verifying `stage18StudioUtils.ts`, unscoped service contracts, route wiring (`/admin/agents`, `/admin/toolbox`), and i18n completeness.

---

## 4. Verification Matrix
1. `frontend`: `node --test tests/*.test.cjs` (ALL PASS including `stage18-batch2-studio-offline.test.cjs`).
2. `frontend`: Triple TypeScript check (`npx tsc --noEmit --incremental false` on `tsconfig.json`, `tsconfig.app.json`, `tsconfig.node.json` -> `0/0/0` errors) + `npm run build` (`vite build` clean, 0 Google Fonts / legacy fonts).
3. Zero Drift: `0` diff lines across `backend/`, `go-backend/`, and all `13/13` frozen files vs `6d17c50`.
4. Full Cross-Layer Regression Verification in `$WT18`:
   - `run_migration_rollback_smoke.py` (`21/21` PASS)
   - `run_unified_boundary_guards.py` (`30/30` PASS)
   - `check_python_internal_route_inventory_unit.py` (`10/10` PASS)
   - `go test -race -count=1 ./...` (`9/9` PASS)
