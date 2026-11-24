# Stage 16 Isolated Implementation Delivery (`GI-WO-120.01` & `GI-WO-120.03`)

- **Generated (UTC)**: `2026-11-24T01:00:53Z`
- **Baseline Git Anchor**: `5e6f9f0722318cd7bc644c858fdca153c45ad7d6` (`5e6f9f0`)
- **Worktree**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage16-agent-pipeline`
- **Governing Contract**: `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` (`sha256:eaf53c2bca414063bf55817e001cdf4b9cfc411f5ac4f1f80b802ba77778c682`)
- **Contract Review**: `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_REVIEW_20261124.md` (`sha256:f57baa984d4b471d16cbcf20a78b787db0e14c3c34c0642203df62b1ecf69d59`, `ACCEPT_STAGE16_CONTRACT_FOR_IMPLEMENTATION`)
- **Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage16-author-evidence/MANIFEST.json` (`sha256:44b84f979b2332f0fc806a088992593060345b5122dd8b2fbc9504f2a35a62ef`)

## 1. Scope Implemented

1. **ORM & Reversible Dual-Dialect Migrations (`Cases #19 & #20`)**:
   - `backend/admin/models.py`: Added `AgentProfile` (`agent_profiles`) & `AdminWebSearchProvider` (`admin_web_search_providers`) using `BigInteger().with_variant(Integer, "sqlite")` and zero duplicate `index=True`/`unique=True` (`ADV-16A-04`).
   - `backend/admin/migrate_agent_profiles.py` & `backend/tests/check_migrate_agent_profiles_rollback_unit.py` (`Case #19`): PG16/SQLite DDL + idempotent seeding of 4 builtin presets (`builtin-fast-qa`, `builtin-smart-react`, `builtin-graph-analyst`, `builtin-wiki-qa`) + clean rollback.
   - `backend/admin/migrate_parent_child_chunks.py` & `backend/tests/check_migrate_parent_child_chunks_rollback_unit.py` (`Case #20`, `ADV-16A-01`): Additive `parent_chunk_id`, `chunk_level`, `generated_questions_json` + `idx_chunk_rev_parent` on `chunk_revisions` + `admin_web_search_providers` (`uq_web_search_single_default`). Rollback drops `idx_chunk_rev_parent` before dropping columns and passes `m5a_schema_check.check_chunk_revisions_structure`.
2. **Python ReAct Engine, 8th Internal Route, B09+B11 & Multi-Parser**:
   - `backend/services/agent_react_engine.py`: 10 tools (`search_kb`, `read_doc`, `list_docs`, `query_graph`, `nl2cypher`, `web_search`, `think`, `plan`, `ask_user`, `review_history`), mandatory `open_read_snapshot` / `close_read_snapshot` & tombstoned doc exclusion, safe `{{question}}`/`{{kb_ids}}`/`{{current_date}}` interpolation, bounded `max_iterations` (`1..12`), per-tool timeout (`<=10s`), `verify_generation_active` mid-loop cancel & `auth_version` hook (`ADV-16A-02`), zero `admin.*` imports.
   - `backend/api/routes/agent_internal.py` + `backend/api/route_registry.py` + `backend/tests/check_python_internal_route_inventory_unit.py` (`ADV-16A-05`): Mounted `/api/internal/agent/execute` (`8/8` internal route inventory).
   - `backend/services/web_search_service.py`: `duckduckgo`, `searxng`, `tavily`, `bing` adapters with DNS `socket.getaddrinfo` SSRF IP blocklist (`ADV-16A-03`), `<=10s` timeout, `<=10` results, snippet sanitization.
   - `backend/services/chunk_revision_lifecycle.py` & `backend/services/document_parser.py`: B11 `AppendWithExactOverlap`, `ParentChildSplitter`, `generate_chunk_questions_heuristic_or_llm`, `write_parent_child_revisions_on_connection` (preserving base 23-column compatibility), per-extension parser routing, and B09 `validate_storage_provider_policy`.
3. **Go Control & Business APIs**:
   - `go-backend/internal/adminstore/agent_profiles.go` + `go-backend/internal/httpserver/agents_native.go`: `/api/v1/agents*` (`GET` behind `guard.wrap("qa:ask")` + `VerifyPrincipalLiveAuth`; `POST/PATCH/DELETE` behind global `config:write` + `OpsWriteFreezeGuard`, builtin delete returns `409 Conflict` `BUILTIN_AGENT_PROTECTED`, redacted `same_tx` audit).
   - `go-backend/internal/adminstore/web_search_config.go` + `go-backend/internal/httpserver/admin_web_search_native.go`: `/api/v1/admin/web-search/providers*` reusing AEAD crypto, masking, SSRF `newSSRFGuardedProbeClient`, and 3-phase non-blocking `/test` probe.
   - `go-backend/internal/httpserver/knowledge_bases_business.go` & `handlers.go`: Added `ValidateKBParserRoutingConfig` & wired routes cleanly.
4. **Frontend Services & Offline Tests**:
   - `frontend/src/services/agentUtils.ts`, `webSearchUtils.ts` (`0` React/`@mui/*` imports), unscoped Bearer-only `agentService.ts` & `webSearchService.ts` (zero `api.ts`/`useGraphStore`/`X-KB-ID`), `frontend/tests/stage16-agent-websearch-offline.test.cjs`.

## 2. Verification Matrix Results (All Post-Final-Edit)

| Check | Result | Evidence Log |
|---|---|---|
| Python Migration Rollback Smoke | **20/20 PASS** (`exit 0`) | `python_migration_rollback.log` |
| Python Unified Boundary Guards | **30/30 PASS** (`exit 0`) | `python_boundary_guards.log` |
| Python Internal Route Inventory | **8/8 PASS** (`exit 0`) | `python_internal_route_inventory.log` |
| Python Stage 16 ReAct/Chunking/SSRF Unit | **PASS** (`STAGE16_AGENT_REACT_AND_CHUNKING_UNIT_OK`, `exit 0`) | `python_stage16_unit.log` |
| Python Document Parser Unit | **PASS** (`DOCUMENT_PARSER_UNIT_OK`, `exit 0`) | `python_document_parser_unit.log` |
| Frontend Offline + `tsc --noEmit` + `npm run build` | **35/35 PASS**, `0` TS errors, `vite build` clean (`exit 0`) | `frontend_offline_build.log` |
| Go Offline `-race` (`go test -race -count=1 ./...`) | **ALL PACKAGES PASS** (`exit 0`) | `go_offline_race.log` |
| Disposable PG16 (`gi-stage16-pg16`, `:55442`) Migrations + Go L2 `-race` | **PASS=15 SKIP=0 FAIL=0** (`TestStage16AgentsAndWebSearchL2RealPG` PASS, container & port cleanly removed) | `pg16_migrations.log`, `go_l2_realpg.log` |
| 13 Frozen Files Drift Check | **0 drift** (`13/13` exact baseline SHA-256 parity) | `frozen_sha256.log` |

## 3. Worktree File Checksums

| File | Bytes | SHA-256 |
|---|---|---|
| `backend/admin/models.py` | 43188 | `8909287051969760c3a9f800c81058453911dfb4eba6d45d55dd2b944ad346bb` |
| `backend/admin/migrate_agent_profiles.py` | 12167 | `fa8eebf3520b6591a4dd064104e85e397976d56572449c6420b61261516a2901` |
| `backend/admin/migrate_parent_child_chunks.py` | 12165 | `1ebbb7d9581b203c152dd90b4d4edb27d2ee7ed6d62f8b57a1d75d6d969ee9b1` |
| `backend/api/route_registry.py` | 1036 | `ad2322782ff62c0b1351450c4481456fcf2ff863f001ec24abde075d15985b79` |
| `backend/api/routes/agent_internal.py` | 5102 | `c56b15de0fdec2cad2d03eead4031b008813cb92e86b1954817da9dbec742687` |
| `backend/services/agent_react_engine.py` | 34793 | `af053884420505bf44b4479076eea9d28cc6b07f54417851d4acf16efda8758f` |
| `backend/services/chunk_revision_lifecycle.py` | 19584 | `381af059316674806fda89e3cf120f502dc4384cc58bc48535f01719c9de7c88` |
| `backend/services/document_parser.py` | 20635 | `6620e6a4580027f6634611b024362f67b1a1c04ba2f855edc5c0eb89d6b3101e` |
| `backend/services/web_search_service.py` | 12472 | `1b5f3417c049bcffb45b923ebbefa23ec80403e97aae95f27caa9e74e07b870c` |
| `backend/tests/check_migrate_agent_profiles_rollback_unit.py` | 5519 | `1de700eb2a4b344499a75f10e661876a2d1e07bb7db6ce57c8165d82f0fd2b6e` |
| `backend/tests/check_migrate_parent_child_chunks_rollback_unit.py` | 6982 | `584dfd1e0d68cad49a772e180b27fbdfc3ce5515fddbd23ea9c98cda23f3f060` |
| `backend/tests/check_python_internal_route_inventory_unit.py` | 1592 | `8b4879f29ddd63a20e966c5398e6d4f65ba703e656b7d539b2697bf97b8208a3` |
| `backend/tests/check_stage16_agent_react_and_chunking_unit.py` | 18433 | `555a67ca6baff1f436070a0f7779c79e90137e611070a3b8b30065c2a5c57548` |
| `backend/tests/run_migration_rollback_smoke.py` | 3738 | `2ecd1a79fd3c62bc5fc5e9202b9f7ebb0921629fd150a092352c07f1557308ea` |
| `go-backend/internal/adminstore/agent_profiles.go` | 23189 | `b4f26405ec30a5e6fb2856392efd8e436adc1bb723e5431dd24a7395dd9c98c3` |
| `go-backend/internal/adminstore/agent_profiles_test.go` | 3870 | `eca9db321f7865d12d2dd97c88d589a1fa25ddb9cede7f69899a4e447dbaa3d4` |
| `go-backend/internal/adminstore/web_search_config.go` | 25187 | `aee73f9bdfed8b5ca466d6bb3eef71ed4e49bf241167d473c4cbf685b1d2e20f` |
| `go-backend/internal/adminstore/web_search_config_test.go` | 3249 | `583cc13854a5d05e506e0912f491194ca7fdb57f012ca5311b9f04d4d049286a` |
| `go-backend/internal/httpserver/admin_web_search_native.go` | 15657 | `80f04d783fd5c3662a4111a78511bf9ea5dd467e17f524f998c366300a758d6e` |
| `go-backend/internal/httpserver/admin_web_search_native_test.go` | 8325 | `3e2044051b3c6b7b4e19dd1f9cba1782c69e67ede7f14141a96b88d0d8b495df` |
| `go-backend/internal/httpserver/agents_native.go` | 13919 | `37c0ec37226abc1a9bbb9c2420d8bf2b8d731f3eac7f847e81b3b9c0102708e7` |
| `go-backend/internal/httpserver/agents_native_test.go` | 10019 | `2a21728c2062ddf93f67e8fe2cc408075b0a623ecd4c50aed1d8f2eba371cb4d` |
| `go-backend/internal/httpserver/handlers.go` | 91761 | `576ba908d4e76a8ee7427a0e2bd51a1683dbce5a7a3f8a7df060b06fa1d62b62` |
| `go-backend/internal/httpserver/knowledge_bases_business.go` | 9927 | `6d828cf18f502f45d954bba3c65fc71e7ef668d5d51cc504501f2f0db629d0df` |
| `go-backend/internal/httpserver/stage16_agents_websearch_l2_realpg_test.go` | 15857 | `be9345c6b27395c45fea8f5abba0effb64ff65ab5a0cc4d4028333f26d904e91` |
| `frontend/src/services/agentService.ts` | 2714 | `85f1a65fb28e05570b04931f0af81d63b22c65b1b430fc9273d07211d9c846b1` |
| `frontend/src/services/agentUtils.ts` | 5861 | `9a1c1016f13b0516365dc8e84689e5399d724ba08a3d7fe4662c73180d9f5658` |
| `frontend/src/services/webSearchService.ts` | 3311 | `2e131f2c1576f60482cde27de1bff3fcc66735953bb6322dd4ae2df2fdf9c235` |
| `frontend/src/services/webSearchUtils.ts` | 4810 | `4a88fdd76614424b027d83b2bb3e9bbc21839398758f70b0705d5afe6a01e714` |
| `frontend/tests/stage16-agent-websearch-offline.test.cjs` | 6183 | `2558a797cf554e25a229bb5f104565d08a408115cc796e1e1ba06ce83a39c6f7` |
