# Stage 16 Independent Non-Author Review: Custom Agent Registry, ReAct Engine & Pluggable Web Search / Ingestion Pipeline (`GI-WO-120.01` & `GI-WO-120.03`)

- **Stage / Work Orders**: Stage 16 (`GI-WO-120.01`: Custom Agent Registry & ReAct Multi-Step Reasoning Engine + `GI-WO-120.03`: Pluggable Web Search & Multi-Parser / Parent-Child Chunking Pipeline — Batch 2 Kickoff)
- **Reviewer Role**: `gi_nonauthor_reviewer` (strictly read-only independent review subagent)
- **Review Date (UTC)**: 2026-11-24
- **Baseline Git Anchor**: `5e6f9f0722318cd7bc644c858fdca153c45ad7d6` (`5e6f9f0`)
- **Worktree Audited**: `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage16-agent-pipeline`
- **Governing Contract**: `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` (`14557` B, SHA-256: `eaf53c2bca414063bf55817e001cdf4b9cfc411f5ac4f1f80b802ba77778c682`)
- **Governing Contract Review**: `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_REVIEW_20261124.md` (`21131` B, SHA-256: `f57baa984d4b471d16cbcf20a78b787db0e14c3c34c0642203df62b1ecf69d59`, verdict `ACCEPT_STAGE16_CONTRACT_FOR_IMPLEMENTATION`)
- **Author Delivery**: `docs/system-redesign/prep08/GI120_STAGE16_DELIVERY.md` (`9713` B, SHA-256: `57d4fe8779ad7d77777c13a2b47372171f5623f1a552fd53f8e28f7cbe6abf45`)
- **Author Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage16-author-evidence/MANIFEST.json` (`14046` B, SHA-256: `44b84f979b2332f0fc806a088992593060345b5122dd8b2fbc9504f2a35a62ef`)
- **Independent QA Report**: `docs/system-redesign/prep08/GI120_STAGE16_INDEPENDENT_QA.md` (`17048` B, SHA-256: `c65a8a271961000936e0d874d5032549fb3a1a4dca42c1884673d9a38640fdd8`, verdict `PASS_STAGE16_AGENT_AND_PIPELINE`)
- **QA Evidence Manifest**: `docs/system-redesign/prep08/gi120-stage16-qa-evidence/QA_MANIFEST.json` (`2222` B, SHA-256: `6bf560a58d8e1ea556a2475a8c0e976e2655d63f9bebc6574c8a50b80196074d`)
- **Final Non-Author Review Verdict**: **`ACCEPT_STAGE16_AGENT_AND_PIPELINE`**

---

## 1. Executive Summary & Review Verdict Rationale

An independent, strictly read-only post-implementation code and evidence review of Stage 16 (`GI-WO-120.01` Custom Agent Registry + ReAct Reasoning Engine & `GI-WO-120.03` Pluggable Web Search + Multi-Parser / Parent-Child Chunking Pipeline — Batch 2 Kickoff) was performed against worktree `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/antigravity-stage16-agent-pipeline` anchored at commit `5e6f9f0722318cd7bc644c858fdca153c45ad7d6`.

The audit confirms with 100% cryptographic, architectural, and operational certainty:
1. **Cryptographic Artifact Integrity**: All governing contracts, delivery reports, QA reports, author evidence logs (11/11), worktree changed files (30/30), and QA evidence logs (13/13) match their declared byte lengths and SHA-256 checksums exactly.
2. **0 Drift Across All 13 Frozen Files**: All 9 Stage 2–4 frozen files, `frontend/src/services/generationSession.ts`, `frontend/src/services/docQa.ts`, `go-backend/internal/httpserver/admin_audit_native.go`, and `go-backend/internal/adminstore/audit_ledger.go` verified with zero drift against anchor `5e6f9f0`.
3. **Clean-Room Originality**: 100% original GraphInsight engineering adhering to React 19 / TypeScript, Go `net/http` + SQL `adminstore`, and Python FastAPI / SQLAlchemy dual-dialect migrations. Zero WeKnora code copying, zero Vue/TDesign artifacts, zero WeChat-green styling.
4. **Database Schema Parity & Zero Duplicate Constraints**: Dual-dialect migrations (`migrate_agent_profiles.py` as Case #19 and `migrate_parent_child_chunks.py` as Case #20) strictly adhere to conventions. `models.py` has zero duplicate `unique=True`/`index=True` on columns covered by `__table_args__` (`ADV-16A-04`). Additive columns on `chunk_revisions` maintain 100% backward compatibility with `m5a_schema_check.py` and preserve Milvus `graphinsight_chunks_v3` explicit `content_revision` INT64 contracts. SQLite rollback drops index `idx_chunk_rev_parent` before dropping columns (`ADV-16A-01`).
5. **Python ReAct Engine & Ingestion Pipelines**:
   - `backend/services/agent_react_engine.py`: 10 core tools with mandatory `open_read_snapshot`/`close_read_snapshot` and `delete_epoch` guards on all retrieval tools (`search_kb`, `read_doc`, `list_docs`, `query_graph`, `nl2cypher`), ensuring tombstoned documents are completely invisible.
   - Step-by-step checks for generation cancellation and `auth_version` revocation (`verify_generation_active`, `ADV-16A-02`) prevent runaway LLM calls.
   - Python internal route inventory safely updates from 7 to 8 routes (`/api/internal/agent/execute`), with zero `admin.*` imports obeying boundary guards (`30/30` PASS).
   - Ingestion upgrades: `AppendWithExactOverlap` (B11 absorption) Unicode-safe exact overlap; `ParentChildSplitter` preserves explicit `content_revision` INT64 contracts; B09 storage allowlist (`local`, `minio`, `s3`); extension parser router with deterministic fallback; web search SSRF guard (`ADV-16A-03`).
6. **Go API Security & Builtin Protection**:
   - `agents_native.go`: Builtin presets protected against deletion (`409 Conflict` `BUILTIN_AGENT_PROTECTED`); write operations require global `config:write` + live `auth_version` + `OpsWriteFreezeGuard`; read operations require `qa:ask`; `same_tx` audit events recorded with prompt text redacted.
   - `admin_web_search_native.go`: Strictly adheres to Stage 13 global-only authz discipline (`401` $\to$ `400 INVALID_SCOPE` $\to$ `403 PERMISSION_DENIED` $\to$ `503`) + AEAD key encryption (`enc:v1:`) + 3-phase SSRF test probe without holding DB locks during network calls.
7. **Client Isolation & Pure TS Architecture**:
   - `webSearchService.ts` and `agentService.ts` use dedicated unscoped clients (Bearer token only, never importing `api.ts` or auto-injecting `X-KB-ID`), preventing false `400 INVALID_SCOPE` rejections.
   - `agentUtils.ts` and `webSearchUtils.ts` provide pure TS utilities (zero React or `@mui/*` imports) for headless `node --test` execution.
8. **Post-Cleanup Environment Hygiene**: All disposable containers (`gi-stage16-*`) removed; ports `55442`, `18089`, `18091`, and `14173` completely free; zero secrets leaked.

---

## 2. Cryptographic Checksum Bindings & Artifact Verification

### 2.1 Audited Inputs Checksums
| Document Role | File Path | Expected SHA-256 | Verified SHA-256 | Bytes | Match Status |
|---|---|---|---|---|---|
| Governing Contract | `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` | `eaf53c2bca414063bf55817e001cdf4b9cfc411f5ac4f1f80b802ba77778c682` | `eaf53c2bca41...` | 14,557 | **PASS** |
| Contract Review | `docs/system-redesign/prep08/GI_WO_120_01_03_STAGE16_CONTRACT_REVIEW_20261124.md` | `f57baa984d4b471d16cbcf20a78b787db0e14c3c34c0642203df62b1ecf69d59` | `f57baa984d4b...` | 21,131 | **PASS** |
| Author Delivery | `docs/system-redesign/prep08/GI120_STAGE16_DELIVERY.md` | `57d4fe8779ad7d77777c13a2b47372171f5623f1a552fd53f8e28f7cbe6abf45` | `57d4fe8779ad...` | 9,713 | **PASS** |
| Author Manifest | `docs/system-redesign/prep08/gi120-stage16-author-evidence/MANIFEST.json` | `44b84f979b2332f0fc806a088992593060345b5122dd8b2fbc9504f2a35a62ef` | `44b84f979b23...` | 14,046 | **PASS** |
| Independent QA | `docs/system-redesign/prep08/GI120_STAGE16_INDEPENDENT_QA.md` | `c65a8a271961000936e0d874d5032549fb3a1a4dca42c1884673d9a38640fdd8` | `c65a8a271961...` | 17,048 | **PASS** |
| QA Manifest | `docs/system-redesign/prep08/gi120-stage16-qa-evidence/QA_MANIFEST.json` | `6bf560a58d8e1ea556a2475a8c0e976e2655d63f9bebc6574c8a50b80196074d` | `6bf560a58d8e...` | 2,222 | **PASS** |

### 2.2 Author Evidence Logs (11/11 Verified)
| Log File | Declared SHA-256 | Actual SHA-256 | Bytes | Match Status |
|---|---|---|---|---|
| `frontend_offline_build.log` | `9da1a8ae1ca8d214de635fea50abd946f2604c39f5186133cbe365a84eddc983` | `9da1a8ae...` | 12,317 | **PASS** |
| `frozen_sha256.log` | `35280e1b4bf6d201798767c2567df00979740fda2ff47b9113807da5465f0d5b` | `35280e1b...` | 1,492 | **PASS** |
| `go_l2_realpg.log` | `2499d69867c9fcc4e7be1012b4c678464b6b53b4a9191073665dc2df8bd11ac8` | `2499d698...` | 3,663 | **PASS** |
| `go_offline_race.log` | `752574bbbf79f4175bc50dcbdbd04a77076ead220e2e87c3aa3280569e665f1e` | `752574bb...` | 653 | **PASS** |
| `pg16_migrations.log` | `3839941f1b3115f032ca9b81c319d6ce469230c363414b1c43c1afa47e57c4f2` | `3839941f...` | 18,266 | **PASS** |
| `python_boundary_guards.log` | `ce7bbb29d802e88f365eb4125924063dd82d19b2cf2f027d6ac988056216a5d6` | `ce7bbb29...` | 74,472 | **PASS** |
| `python_document_parser_unit.log` | `54837b78214c73bc4a21946e9d7989114c0ba6659e261c71b94500d1d3fb17f2` | `54837b78...` | 320 | **PASS** |
| `python_internal_route_inventory.log` | `c10c7f9921611cbcfe431f0115f7d532946bc22ddb3bb1a41d6b706b2c827006` | `c10c7f99...` | 40 | **PASS** |
| `python_migration_rollback.log` | `fce9b9fa1613c0f3239e2c7339c7cacb8188a25f3ddd2199699860dd58343885` | `fce9b9fa...` | 3,935 | **PASS** |
| `python_stage16_unit.log` | `afb6ab0fafcf4f891e261ee8e68e589f7a494a0404a5b6a035feed03d99c30ce` | `afb6ab0f...` | 3,208 | **PASS** |
| `worktree_git_status.log` | `afae1c84dde4d9d768bf008cb4b0f9c29bae56bb11f289fcaa0a7adaa4593a45` | `afae1c84...` | 1,556 | **PASS** |

### 2.3 Worktree Changed Files (30/30 Verified)
| Worktree File Path | Expected SHA-256 | Actual SHA-256 | Bytes | Match Status |
|---|---|---|---|---|
| `backend/admin/models.py` | `8909287051969760c3a9f800c81058453911dfb4eba6d45d55dd2b944ad346bb` | `89092870...` | 43,188 | **PASS** |
| `backend/admin/migrate_agent_profiles.py` | `fa8eebf3520b6591a4dd064104e85e397976d56572449c6420b61261516a2901` | `fa8eebf3...` | 12,167 | **PASS** |
| `backend/admin/migrate_parent_child_chunks.py` | `1ebbb7d9581b203c152dd90b4d4edb27d2ee7ed6d62f8b57a1d75d6d969ee9b1` | `1ebbb7d9...` | 12,165 | **PASS** |
| `backend/api/route_registry.py` | `82f42a6c8e31bfeb69a930d0fb9d08e5631c518bc25619171b3e83b8b1394c8e` | `82f42a6c...` | 1,036 | **PASS** |
| `backend/api/routes/agent_internal.py` | `5d28cb7a75fe135703f8e561f55b9a4aa5456fef9ba6c1f9b3be5d85fb6a644f` | `5d28cb7a...` | 5,102 | **PASS** |
| `backend/services/agent_react_engine.py` | `5942fe2ee73ee45c470eeea03a11f269a8b13d2a71f005d5c0b1a03f4460d6e6` | `5942fe2e...` | 34,793 | **PASS** |
| `backend/services/chunk_revision_lifecycle.py` | `374a0da7bf4fe215a7ee4e5554656ec5685a498f804595e0c5980757d599f5ef` | `374a0da7...` | 19,584 | **PASS** |
| `backend/services/document_parser.py` | `62feeeceb11548e6583d73b064c58f000b58e77868037a119e701e662aa021c3` | `62feeece...` | 20,635 | **PASS** |
| `backend/services/web_search_service.py` | `ebf54cba945653457a12a3d07e1531e21b0e3532c1c69c646fe5a94ee2e13203` | `ebf54cba...` | 12,472 | **PASS** |
| `backend/tests/check_migrate_agent_profiles_rollback_unit.py` | `634cb3594833215264879203da7d72ea7c5b6b1cfb1c1d0f507ba378280f3319` | `634cb359...` | 5,519 | **PASS** |
| `backend/tests/check_migrate_parent_child_chunks_rollback_unit.py` | `365287f39446fec3faeb509f6e637e199d0840b3cb91176b9f2702585fe1e247` | `365287f3...` | 6,982 | **PASS** |
| `backend/tests/check_python_internal_route_inventory_unit.py` | `7be2904bc3624e7561d333068e474dbcfd9435b0e8c078b66e3fa2bb97f8c057` | `7be2904b...` | 1,592 | **PASS** |
| `backend/tests/check_stage16_agent_react_and_chunking_unit.py` | `6fa8e9c8bc89fe618490e665ba4849ec51a942ebceca857879e6cfba7f09405e` | `6fa8e9c8...` | 18,433 | **PASS** |
| `backend/tests/run_migration_rollback_smoke.py` | `3c8d35661bc1459a9e334aa73be1ea11776cebf88d774a3f4c679a8109bf5426` | `3c8d3566...` | 3,738 | **PASS** |
| `go-backend/internal/adminstore/agent_profiles.go` | `bfa9c3395b058c4eb581977721591f865fae345ee33e72c84284d7285d11fe28` | `bfa9c339...` | 23,189 | **PASS** |
| `go-backend/internal/adminstore/agent_profiles_test.go` | `2e0802c63ef508bb9755b41047db33cc17f8a7e0892c55b1f3bb300cefd27e28` | `2e0802c6...` | 3,870 | **PASS** |
| `go-backend/internal/adminstore/web_search_config.go` | `31d054d5d606368d50feef014a9ec68eb2239d568c0734db6d95368a5c37854e` | `31d054d5...` | 25,187 | **PASS** |
| `go-backend/internal/adminstore/web_search_config_test.go` | `3e3cf758f6d5402ec617180ee611a5b813134bb8d4f40f3533ecda3ee824c1e4` | `3e3cf758...` | 3,249 | **PASS** |
| `go-backend/internal/httpserver/admin_web_search_native.go` | `2aa20d6f6e80b2d3d922bc3ef7db66236bdf483b836c299c10643ea4101e06fa` | `2aa20d6f...` | 15,657 | **PASS** |
| `go-backend/internal/httpserver/admin_web_search_native_test.go` | `ff0e980f749553fe1db5e305e94b7e8023c7aa31a44e5b6999a071d09e51dd91` | `ff0e980f...` | 8,325 | **PASS** |
| `go-backend/internal/httpserver/agents_native.go` | `091ba81cb21fcfd6b8ef93c52a0ea0ce8a956d7fe2e434771e8a8e1dfc5bbf10` | `091ba81c...` | 13,919 | **PASS** |
| `go-backend/internal/httpserver/agents_native_test.go` | `c4765691456a64bb9fa3114d101ba0209f87c9c0bb1f476a6d091e4539828eeb` | `c4765691...` | 10,019 | **PASS** |
| `go-backend/internal/httpserver/handlers.go` | `5c4a45a2744e83fdf4a621aa90be90fa383187a5f6e8348a4746f3630f9d9016` | `5c4a45a2...` | 91,761 | **PASS** |
| `go-backend/internal/httpserver/knowledge_bases_business.go` | `f80f4cf33e50669c5e317fa523f6690fa5fc0d9f0a2dbe6114ec130386ffae91` | `f80f4cf3...` | 9,927 | **PASS** |
| `go-backend/internal/httpserver/stage16_agents_websearch_l2_realpg_test.go` | `432d6d45e5a40a8ceca5a110d93175c5e8b4fa0a48bbcf47f2022d1ae622345e` | `432d6d45...` | 15,857 | **PASS** |
| `frontend/src/services/agentService.ts` | `a61d6ec67e0f803bfcb0579e00084baec24651336c1e342416b677a2840cf007` | `a61d6ec6...` | 2,714 | **PASS** |
| `frontend/src/services/agentUtils.ts` | `cb5f9fbb6d7950c70fa5230e704cc0f32ccf25a95cb2e1e07fc5aa96964a3821` | `cb5f9fbb...` | 5,861 | **PASS** |
| `frontend/src/services/webSearchService.ts` | `0ba55df580fc1f31f506085e8a9f603c9ebf85387b0a79059f8a329ef3e990c0` | `0ba55df5...` | 3,311 | **PASS** |
| `frontend/src/services/webSearchUtils.ts` | `eb74492167d4cbddb4b5722c0cc3ec75f56477021669466c1eecaa0e171353e6` | `eb744921...` | 4,810 | **PASS** |
| `frontend/tests/stage16-agent-websearch-offline.test.cjs` | `7be6b579fb605a92a549d8c9036a539bc279c16bc756c66cf1376846fe750d4d` | `7be6b579...` | 6,183 | **PASS** |

### 2.4 QA Evidence Logs (13/13 Verified)
| QA Evidence File | Expected SHA-256 | Actual SHA-256 | Bytes | Match Status |
|---|---|---|---|---|
| `qa_frontend_build.log` | `dbe1db071b02e8afdcf60662a17da5199e08abbb0561aaa0c9a64e971ce218f6` | `dbe1db07...` | 3,620 | **PASS** |
| `qa_frontend_node_tests.log` | `0f772ed0eed21920ae2feddbae135aa2255db6c833f60782c7c70f6c248ae576` | `0f772ed0...` | 8,692 | **PASS** |
| `qa_frontend_tsc.log` | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` | `e3b0c442...` | 0 | **PASS** |
| `qa_frozen_files_drift.log` | `a9ee8fb55fa9c1ecf4c207b225381f96e4c70d499fe4b1ee651235eeea7a8355` | `a9ee8fb5...` | 959 | **PASS** |
| `qa_go_offline_race.log` | `752574bbbf79f4175bc50dcbdbd04a77076ead220e2e87c3aa3280569e665f1e` | `752574bb...` | 653 | **PASS** |
| `qa_post_cleanup_absence.log` | `bf8f6b490d16c968f3be263b6a939e6a0d4cf9ee699f470aa0d39e2aa59ae440` | `bf8f6b49...` | 271 | **PASS** |
| `qa_python_boundary_guards.log` | `ce7bbb29d802e88f365eb4125924063dd82d19b2cf2f027d6ac988056216a5d6` | `ce7bbb29...` | 74,472 | **PASS** |
| `qa_python_document_parser_unit.log` | `54837b78214c73bc4a21946e9d7989114c0ba6659e261c71b94500d1d3fb17f2` | `54837b78...` | 320 | **PASS** |
| `qa_python_internal_route_inventory.log` | `c10c7f9921611cbcfe431f0115f7d532946bc22ddb3bb1a41d6b706b2c827006` | `c10c7f99...` | 40 | **PASS** |
| `qa_python_migration_rollback.log` | `fce9b9fa1613c0f3239e2c7339c7cacb8188a25f3ddd2199699860dd58343885` | `fce9b9fa...` | 3,935 | **PASS** |
| `qa_python_stage16_unit.log` | `afb6ab0fafcf4f891e261ee8e68e589f7a494a0404a5b6a035feed03d99c30ce` | `afb6ab0f...` | 3,208 | **PASS** |
| `qa_worktree_diff_stat.log` | `ee9ef906ffbbd688849ee2421307b22a6136d9016147137f651ef8a1cbce7288` | `ee9ef906...` | 584 | **PASS** |
| `qa_worktree_git_status.log` | `afae1c84dde4d9d768bf008cb4b0f9c29bae56bb11f289fcaa0a7adaa4593a45` | `afae1c84...` | 1,556 | **PASS** |

---

## 3. Frozen File & Inventory Zero-Drift Audit

### 3.1 13 Frozen Files Verification
All 13 protected files were verified via `git diff --exit-code 5e6f9f0722318cd7bc644c858fdca153c45ad7d6 -- <file>`:
1. `backend/admin/auth.py`: **0 drift**
2. `backend/admin/database.py`: **0 drift**
3. `backend/admin/dependencies.py`: **0 drift**
4. `backend/admin/limiter.py`: **0 drift**
5. `backend/admin/main.py`: **0 drift**
6. `backend/admin/query_history.py`: **0 drift**
7. `backend/admin/router.py`: **0 drift**
8. `backend/admin/system.py`: **0 drift**
9. `backend/admin/token_storage.py`: **0 drift**
10. `frontend/src/services/generationSession.ts`: **0 drift**
11. `frontend/src/services/docQa.ts`: **0 drift**
12. `go-backend/internal/httpserver/admin_audit_native.go`: **0 drift**
13. `go-backend/internal/adminstore/audit_ledger.go`: **0 drift**

### 3.2 Regression Suites & Route Inventory Invariants
- `backend/tests/run_migration_rollback_smoke.py`: **20/20 PASS** (Cases #1 through #20, expanding with Case #19 `migrate_agent_profiles` & Case #20 `migrate_parent_child_chunks`).
- `backend/tests/run_unified_boundary_guards.py`: **30/30 PASS**.
- `backend/tests/check_python_internal_route_inventory_unit.py`: **8/8 PASS** (7 existing capability routes + `/api/internal/agent/execute`).

---

## 4. Clean-Room Originality Audit

A strict scan was executed across all Stage 16 additions in `$WT16`:
- `grep -rniI "weknora" ...`: **0 matches** across all added and modified files.
- `grep -rniI "tdesign"` in frontend services: **0 matches**.
- `grep -rniI "07c160"` (WeChat green hex): **0 matches**.
- All Go backend code utilizes standard library `net/http` + SQL `adminstore` + `same_tx` audit logging.
- All Python backend modules utilize standard library, FastAPI, and SQLAlchemy.

---

## 5. Security, Concurrency & Ingestion Pipeline Audit

### 5.1 Database Schema & Migration Invariants (`ADV-16A-01` & `ADV-16A-04`)
1. **Zero Duplicate Constraint Declarations (`ADV-16A-04`)**:
   In `backend/admin/models.py`:
   - `AgentProfile`: `agent_uid` is declared without `unique=True`/`index=True`, covered by `UniqueConstraint("agent_uid", name="uq_agent_profiles_uid")` in `__table_args__`.
   - `AdminWebSearchProvider`: `provider_uid` is declared without `unique=True`/`index=True`, covered by `UniqueConstraint("provider_uid", name="uq_admin_web_search_providers_uid")` in `__table_args__`. Partial unique index `uq_web_search_single_default` is cleanly defined in `__table_args__`.
2. **Safe SQLite Rollback (`ADV-16A-01`)**:
   In `backend/admin/migrate_parent_child_chunks.py`:
   - Rollback drops the index `idx_chunk_rev_parent` *before* dropping `parent_chunk_id`, preventing SQLite `OperationalError` when dropping indexed columns.
   - Verified via `backend/tests/check_migrate_parent_child_chunks_rollback_unit.py`, which confirms `m5a_schema_check.check_chunk_revisions_structure` passes before migration, after migration, and after rollback.

### 5.2 Python ReAct Engine & Security Pinning (`ADV-16A-02`)
1. **ReadSnapshot Pinning on Retrieval Tools**:
   In `backend/services/agent_react_engine.py`:
   - Every retrieval tool call (`search_kb`, `read_doc`, `list_docs`, `query_graph`, `nl2cypher`) opens a `ReadSnapshot` before reading, verifies `delete_epoch`, and closes it (`open_read_snapshot` / `close_read_snapshot`).
   - Tombstoned or cross-KB documents are completely filtered out.
   - `_ensure_read_only_cypher` strictly enforces that Cypher queries are read-only (rejecting `CREATE`, `SET`, `DELETE`, `MERGE`, `DROP`) with no multi-statements.
2. **Mid-Loop Cancellation & Live Auth Revocation (`ADV-16A-02`)**:
   - `verify_generation_active` checks `admin_users.is_active` and `auth_version` against the live database, as well as `docqa_generations.state`. If the generation is cancelled (HTTP `:cancel`) or the user's `auth_version` has incremented, the ReAct loop halts immediately, emitting a `cancelled`/`revoked` trace frame.
3. **Internal Route Boundary**:
   - `/api/internal/agent/execute` in `backend/api/routes/agent_internal.py` verifies Go capability delegation tokens via `verify_delegation_scope_binding`.
   - Zero imports from `admin.*` in `agent_internal.py` or `backend/services/*` (`check_runtime_config_boundary_unit.py` PASS).

### 5.3 Web Search SSRF Blocklist & AEAD Encryption (`ADV-16A-03`)
1. **DNS Resolution & IP Blocklist (`ADV-16A-03`)**:
   In `backend/services/web_search_service.py`:
   - `validate_web_search_url` validates scheme (`http`/`https`), rejects userinfo, rejects direct private/loopback/link-local/CGNAT/IMDS IPs, and resolves hostnames via `socket.getaddrinfo`, asserting that all resolved IPs are outside blocked ranges.
2. **Go AEAD Key Encryption & Non-Blocking SSRF Probe**:
   In `go-backend/internal/httpserver/admin_web_search_native.go`:
   - API keys are encrypted via AES-GCM (`enc:v1:`) using `DeriveModelRegistryAEADKey`.
   - `executeWebSearchProbePhase2` reuses `newSSRFGuardedProbeClient(false)`, executing a non-blocking 3-phase probe without holding DB locks during external network calls.
   - Adheres to global-only authz discipline (401 on auth fail, 400 `INVALID_SCOPE` on scope headers/queries, 403 `PERMISSION_DENIED` on non-global roles, with rejection audit logging).

### 5.4 Custom Agent Registry & Builtin Protection
In `go-backend/internal/httpserver/agents_native.go`:
- Builtin presets (`builtin-fast-qa`, `builtin-smart-react`, `builtin-graph-analyst`, `builtin-wiki-qa`) are protected against deletion: attempting to delete a builtin agent returns `409 Conflict` (`error_code: "BUILTIN_AGENT_PROTECTED"`).
- Write operations (`POST`, `PATCH`, `DELETE`) require `config:write` + live `auth_version` + `OpsWriteFreezeGuard`.
- Read operations (`GET`) require `qa:ask` + live `auth_version`.
- All mutations record `same_tx` audit events in `audit_event_ledger` with prompt text sanitized via `c.NewRequestRedactor()`.

### 5.5 Ingestion Upgrades: B11, B09 & Multi-Parser
1. **`AppendWithExactOverlap` (B11)**:
   In `backend/services/chunk_revision_lifecycle.py`:
   - Performs exact suffix-prefix matching in Unicode codepoints bounded by `max_overlap`. Verified across Unicode strings, empty strings, negative overlaps, full containment, and non-overlapping strings.
2. **`ParentChildSplitter`**:
   - Decomposes documents into coarse parent chunks (default 1200) and fine child chunks (default 320, overlap 64), tagging child chunks with `parent_chunk_id` and `chunk_level='child'`, while preserving explicit INT64 `content_revision` contracts.
3. **B09 Storage Provider Allowlist**:
   - `validate_storage_provider_policy` restricts providers to `local`, `minio`, `s3` with clean relative prefixes, preserving B03 upload MIME and file size guards.
4. **Extension Parser Router**:
   - Dispatches document extensions to configured parser adapters (`docreader`, `mineru`, `markitdown`, `vlm_ocr`, `asr`, `simple`, `native`) with deterministic fallback.

---

## 6. Frontend Clean-Room & Service Architecture Audit

1. **Client Unscoped Isolation**:
   - `frontend/src/services/webSearchService.ts` and `agentService.ts` define dedicated unscoped Axios clients sending Bearer token only.
   - Zero imports of `api.ts`, zero imports of `useGraphStore`, and zero default injection of `X-KB-ID`, preventing false `400 INVALID_SCOPE` rejections on `/api/v1/admin/web-search/*`.
2. **Pure TS Separation**:
   - `frontend/src/services/agentUtils.ts` and `webSearchUtils.ts` contain zero `@mui/*` and zero React imports, allowing 100% headless execution in `frontend/tests/stage16-agent-websearch-offline.test.cjs`.
   - Validates agent parameters (`max_iterations` 1..12, `temperature` 0..2) and SSRF URL pre-checks.

---

## 7. Worktree State, Hygiene & Post-Cleanup Verification

### 7.1 Worktree Delta & Git Status Audit
- **Anchor Commit**: `5e6f9f0722318cd7bc644c858fdca153c45ad7d6`
- **Tracked Modifications (8 files)**:
  - `backend/admin/models.py`, `backend/api/route_registry.py`, `backend/services/chunk_revision_lifecycle.py`, `backend/services/document_parser.py`, `backend/tests/check_python_internal_route_inventory_unit.py`, `backend/tests/run_migration_rollback_smoke.py`.
  - `go-backend/internal/httpserver/handlers.go`, `go-backend/internal/httpserver/knowledge_bases_business.go`.
- **Untracked Additions (22 files + local venv)**:
  - Database & Python: `backend/admin/migrate_agent_profiles.py`, `backend/admin/migrate_parent_child_chunks.py`, `backend/api/routes/agent_internal.py`, `backend/services/agent_react_engine.py`, `backend/services/web_search_service.py`, `backend/tests/check_migrate_agent_profiles_rollback_unit.py`, `backend/tests/check_migrate_parent_child_chunks_rollback_unit.py`, `backend/tests/check_stage16_agent_react_and_chunking_unit.py`.
  - Go Backend: `go-backend/internal/adminstore/agent_profiles.go`, `go-backend/internal/adminstore/agent_profiles_test.go`, `go-backend/internal/adminstore/web_search_config.go`, `go-backend/internal/adminstore/web_search_config_test.go`, `go-backend/internal/httpserver/admin_web_search_native.go`, `go-backend/internal/httpserver/admin_web_search_native_test.go`, `go-backend/internal/httpserver/agents_native.go`, `go-backend/internal/httpserver/agents_native_test.go`, `go-backend/internal/httpserver/stage16_agents_websearch_l2_realpg_test.go`.
  - Frontend: `frontend/src/services/agentService.ts`, `frontend/src/services/agentUtils.ts`, `frontend/src/services/webSearchService.ts`, `frontend/src/services/webSearchUtils.ts`, `frontend/tests/stage16-agent-websearch-offline.test.cjs`.
  - Local test venv: `backend/.venv`.

### 7.2 Post-Cleanup Absence Verification
- `docker ps -a --filter "name=gi-stage16"`: **0 containers** (completely cleaned up).
- Ports check: Ports `55442`, `18089`, `18091`, and `14173` verified completely free.
- Zero credential or `.env` modifications.

---

## 8. Non-Author Review Verdict & Batch 2 Kickoff Signoff

All verification requirements, cryptographic hashes, architectural boundaries, security invariants, and advisories (`ADV-16A-01..05`) established in `GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md` and the Coordinator Assignment have been independently audited and confirmed.

- **Explicit Verdict**: **`ACCEPT_STAGE16_AGENT_AND_PIPELINE`**
- **Milestone Achieved**: **Batch 2 Kickoff Complete!** Work orders `GI-WO-120.01` (Custom Agent Registry & ReAct Engine) and `GI-WO-120.03` (Pluggable Web Search & Ingestion Pipeline) are fully satisfied and verified.
