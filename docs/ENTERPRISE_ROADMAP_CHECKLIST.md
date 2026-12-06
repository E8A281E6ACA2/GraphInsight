# GraphInsight 企业级改造执行清单（Step-by-Step）

## 2026-12-07 通用强类型本体、MinerU 预解析直导、多模态资产、通用时空插件、联邦桥接与外延服务化（WP1–WP6）

- **工程定位（100% 通用产品内核）**：所有新增 PG 表结构、Go 控制面、Python 抽取与分块均不硬编码任何垂直行业词表；垂直领域通过 KB 级自定义本体、`chunking_profile_json` 与 `normalizer_plugin_json` 外部注入。
- **WP1 强类型原子本体与防扁平化**（本地提交 `608fe77`）：新增 `migrate_typed_ontology_and_events.py`（`kb_ontology_profiles`、`kb_knowledge_events`、`kb_entity_attributes`、`kb_fact_measurements` 及 `knowledge_bases` 扩展列，已应用于 PG16 `:5434`）、`validate_atomic_ontology_schema`（禁止复合类名与裸 `entity`，强制谓词端点闭合）、`validate_typed_extraction` / `sanitize_typed_extraction`（连续原文子串、220 字软上限、DAG 无环）、`TypedOntologyExtractor`（阿里云百炼/OpenAI JSON Mode、限流、预算熔断、1-shot 修复与 Batch JSONL）及 Go `/api/v1/admin/ontologies*` 控制面。
- **WP2 MinerU 4.2.1 只读预解析直导与首页专抽**（本地提交 `608fe77`）：新增 `migrate_chunk_provenance_and_frontmatter.py`、`StructuredChunker.chunk_blocks`（按 KB `chunking_profile_json` 驱动层标识与参考文献截断，保留 `section_path`/`page_idx`/`block_indices`/`bbox_json`/`text_layer`/`image_sources`）、`mineru_bundle_importer.py`（SHA-256 校验、零重复 OCR、`import_mineru_bundle` 任务）与 `frontmatter_extractor.py`（`primary_org` 原文必现与 `(name, primary_org)` 人物消歧）。
- **WP3–WP5 多模态、通用时空插件与受控联邦桥接**（本地提交 `ced3d43`）：新增 `migrate_media_assets.py` / `migrate_spatiotemporal_norms.py` / `migrate_federation_bridge.py`（已应用于 PG16 `:5434`）；`vlm_media_aligner.py` 强制文本模型（如 `qwen-flash`）禁传 `image_url`，`MediaService` 与 `/api/media/*` 补齐 160×160 `.webp` 缩略图缓存；`spatiotemporal_normalizer.py` 提供 `NormalizerDictionaryPlugin` 外部词典槽位；`scope_contract.py`、`scope.go` 与 `federation_bridge_service.py` 实现 `kb_kind="federation_bridge"` 多库读取校验及 `origin != 'model_candidate'` 入图门禁。
- **WP6 Go 网关外延服务化**（本地提交 `972eafe`、`4d10c36`）：新增 `/api/v1/graph/subgraph`（硬限 `max_nodes<=200` / `max_edges<=400`）、`/api/v1/graph/expand`（硬限 `+20`）、`/api/v1/retrieval/evidence-pack`（复用已有 Python 内部 `/api/internal/docqa/retrieval-diagnostics`，保持 10 条内部路由清单不变），全部受 Scoped API Key 与联邦权限约束。
- **验证事实**：Go `go test -race ./...` 全通、Python `check_batch1_wp1_wp2_unit.py`（6/6）、`check_batch2_wp3_wp4_wp5_unit.py`（4/4）、`run_unified_boundary_guards.py`（30/30）、前端 `node --test`（68/68）+ `tsc`/`vite build` 均通过；并通过 `agriheritage-ai`（WP7）完成 5434/7688/8081/8010 真机联调（3 库创建、753 实体/546 关系/189 事件/43 缩略图、Scoped API Key 200/403 验证通过）。未执行 `git push`。

## 2026-11-24 B09–B11 对标 WeKnora 0.9.0 与图谱原生优势三批次总任务拆解规划（Stage 13–22 / 13 张工单已审校定稿，待用户拍板启动）

- 规划与独立审校产物（基于整合基线 `HEAD ff5f5ef`，`0` 源码修改、`0` 线上环境扰动）：
  - **三批次架构与研发总纲**：[B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md](system-redesign/prep08/B09_B11_WEKNORA_PARITY_ROADMAP_20261124.md)（`488` 行、`51192` B，SHA-256 `f36946b178b81678b0ca83b854cf0d39145fdb119de97a72819d0393dadc367f`）
  - **结构化工单台账与有向无环图（DAG）**：[B09_B11_WORK_ORDERS_20261124.json](system-redesign/prep08/B09_B11_WORK_ORDERS_20261124.json)（`686` 行、`46232` B，`13` 张工单、`24` 条依赖边、Stage 13–22 无环拓扑，SHA-256 `461654dcb991d166d1ed56a3028a640e8765a11eabe89c5e26bdbc89a8dfb67a`）
  - **非作者独立审校通过（`ACCEPT_ROADMAP_FOR_USER_APPROVAL`）**：[B09_B11_WEKNORA_PARITY_ROADMAP_REVIEW_20261124.md](system-redesign/prep08/B09_B11_WEKNORA_PARITY_ROADMAP_REVIEW_20261124.md)（`83` 行、`14025` B，SHA-256 `3277aead3f7504b2a79cbd30d402a2fb3fba4ef4563cdb1ba5c3f992d4524a0a`），确认覆盖全部 `B09–B11` 延后项与 WeKnora `0.9.0` 能力、Markdown 与 JSON `100%` 一致（0 失配）、保留全部 `9/9` Stage 2–4 冻结文件、Python `7` 内部路由扩展机制及 `30/30` 门禁守卫，并锁定 7 条前置合同硬条件（`ADV-P2-01..07`）。
- 三批次 13 张工单排期摘要：
  - **第一批（Stage 13–15，`GI-WO-110.01..05`）**：统一工作台壳/双栏品牌登录/本地零外链字体与 `icon.png`/`Ctrl+K`、独立多会话 `/chat` 工作台（接通 Stage 10 Go 持久化 SSE 流 + `@` 范围 + **2D/3D 图谱引用联动高亮**）、多模型管理中心（LLM/Embedding/Rerank/VLM/ASR + 加密密钥 + 一键测通）、知识库治理升级（分块预览/切片明细/版本状态/回收站恢复）、审计台账与 `write_freeze` 运维控制台。
  - **第二批（Stage 16–18，`GI-WO-120.01..04`）**：自定义 Agent 与 10 工具 ReAct 多步推理引擎（`ReadSnapshot` 逐跳绑定）、MCP 客户端接入与工具级权限治理（SSRF/超时/审计）、可插拔联网检索与多解析器/父子分块管道（吸收 `B09`/`B11`）、第二批前端 Studio（Agent 11 节编辑器 + MCP 工具箱 + ReAct 推理轨迹）。
  - **第三批（Stage 19–22，`GI-WO-130.01..04`）**：作用域 API Key/REST Playground/CSP 网页嵌入（吸收 `B10`）、对外 MCP Server + CLI + 签名 IM Webhook 适配（企微/飞书/钉钉/Slack）、Wiki 知识库模式 + Artifacts 产物中心 + HITL 定时自动化、跨空间邀请共享（扩展 `ReadSnapshot` ACL）与跨会话长期记忆中心。

## 2026-11-23 GI-WO-090.01..03 & GI-WO-100.01..03 Stage 12 受控切换、分预算优雅排空、失败对账监管、跨阶段全链路验收与 B01–B08 分层交付总结（隔离 worktree + 一次性 PG16 + 编译态 `-race` 网关 V2 闭环通过，待 §7.3/真机外连/签收证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi090-100-ops-e2e`（`$WT12`，detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT11` 160 项 overlay + Stage 12 净增/改动 `38` 个文件），`$WT12` 共 `174` 项状态；保持 `$WT3`（38）、`$WT4`（52）、`$WT5`（88）、`$WT6`（98）、`$WT7`（107）、`$WT8`（117）、`$WT9`（130）、`$WT10`（142）、`$WT11`（160）、主仓源码目录、`9` 个 Stage 2–4 冻结文件、`config_global_authz.go`、Python 7 条内部路由清单、`doc_qa.py` 零 `admin.*` 导入及 3 个 §1.2b 只读基线文件（合计 `17/17` 校验项）SHA-256 零漂移。
- 合同与核心机制闭环：
  - 新增协议状态表与双端可逆迁移（`backend/admin/migrate_ops_control_plane.py` + `models.py:AdminOpsProtocolState`）：新增 `ops_protocol_state`（PG16 `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` / SQLite `INTEGER PRIMARY KEY AUTOINCREMENT`），幂等置入 `'default'` 初始行并支持 `--action migrate|rollback`；注册为 `run_migration_rollback_smoke.py` Case `#16`（`16/16` 全通）。
  - 受控切换、写冻结与回切门禁（`GI-WO-090.01`：`ops_switchover_service.py` + `ops_lifecycle.go` + `handlers.go` + `server.go` + `retrieval_mode_http.go` + `main.py`）：`OPS_STARTUP_READONLY=true` 时跳过 `init_db()` DDL/DML 并仅执行只读 `validate_startup_protocol_compatibility`；`compute_frozen_state_digest` 排除 `ops_protocol_state` / `audit_event_ledger` / `audit_event_consumptions` / `admin_logs`；`request_protocol_rollback` 拒绝直接旧版本回切（`ROLLBACK_REQUIRES_FREEZE_RECONCILE_REBUILD`）并强制 `freeze -> reconcile/rebuild -> digest_verify` 顺序；`OpsWriteFreezeGuard`（放行 11 条真实只读/会话/回放 `POST` 并冻结 `POST /api/v1/admin/auth/register` 为 `503 WRITE_FROZEN`，DB 故障 fail-closed `503 WRITE_FREEZE_UNAVAILABLE`）与 Go/Python 对称写保护在 Rank-0 锁序（`ops_protocol_state` 先于 `admin_users`）下运行。
  - 分预算优雅排空与反孤儿租约失效（`GI-WO-090.02`：`config.go` + `app.go:ShutdownWithBudgets` + `server.go:BeginDrain/Drain/ShutdownWithBudgets` + `generations_native.go:drainCh` + `ops_drain_service.py` + `job_service.py`）：HTTP 排空超时不再挤压生成/worker 独立排空预算（`F-O01-03`）；`SIGTERM` 通过 `drainCh` 即刻退出活跃 SSE 并先排空执行器、`InvalidateActiveLeasesOnDrain` / `graceful_drain_worker_and_close` 再按 Stage 7/10 锁序将超时任务重设为 `'pending'`（升 `claim_epoch`）或将未终态生成终止为 `failed`/`GENERATION_LOST`，最后才释放存储依赖并由 Fencing 拦截迟到外部写入（`F-O01-04`）。
  - 显式部分失败监督对账（`GI-WO-090.03`：`ops_reconcile_supervisor.py`）：`run_reconciliation_sweep` 绝不隐式接入 `startup_event`，按顺序协调 Stage 7 超时租约、Stage 10 超时生成、Stage 6 孤儿暂存、Stage 8 `'retired'` 与部分失败 `'cleaning'` 清单多腿 GC（`§P1a` 重验防 hold/pin 破坏）及可选 Stage 11 拒绝溢出回放并记录脱敏汇总审计；二/三次重跑严格幂等 `0` 破坏。
  - 跨端恢复防复活修复（QA V1 `BLOCKER-12C-01/02` -> V2 闭环）：在 Go `adminstore/read_snapshot.go:OpenReadSnapshot` 与 Python `services/read_snapshot.py:open_read_snapshot`（正常 `document_publications` 路径、`manifest_ids` 历史回放路径及 `AllowedDocumentSnapshot.delete_epoch`）双端强验 `manifest.delete_epoch == document.delete_epoch`，彻底封堵 `delete -> restore` 在显式重建发布前复活旧图谱的跨阶段缺陷。
  - 跨阶段 E2E 与容量/质量基线（`GI-WO-100.01..03`：`ops_e2e_l2_realpg_test.go` + `check_ops_and_e2e_unit.py` + `frontend/tests/e2e-journey-state-offline.test.cjs` + [V2 分层交付结论](system-redesign/prep08/GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_V2_20261123.md)）：完成 `F-O01-01..04`、`F-UI01-01..03` 全链路正向与 4 分支故障恢复、`F-Q01-01`/`F-Q02-01`（6 题质量基线 `1.0`，显式保留 `"threshold_signoff_status": "UNSIGNED_NOT_CLAIMED_PASSED"`）及三层结论划分。
- 实测与三方证据（QA V1 在跨端 E2E 真实 PG16 精准捕获 `read_snapshot.py` 缺口后经 V2 一次性修复并通过全部复验；V1 全量文件原样保留；宿主机 `0` `gi*` 容器/网络/进程、`/tmp/gi12*` = `0`、live `cmd/api` `stderr` `0` B、`0` 密钥/金丝雀泄漏）：
  - 合同与三轮编码前复核：V1 [合同](system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_20261123.md)（`6e45e996...`）与 V2 [合同](system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_V2_20261123.md)（`ab7b0da7...`）经 V1/V2 退修迭代至 V3 [合同](system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_V3_20261123.md)（`cdf19012...`），获 V3 [复核通过](system-redesign/prep08/GI_WO_090_100_OPS_AND_E2E_CONTRACT_REVIEW_V3_20261123.md)（`3d5aecc9...`，`ACCEPT_GI_WO_090_100_CONTRACT_FOR_STAGE12B_IMPLEMENTATION`）。
  - 作者 V2 交付 & 独立 QA V2 & 非作者最终复核：Go `-race` 离线 `9/9` 包 PASS（`0` race）；Python 回滚冒烟 `16/16`、Stage 12 单元 `CHECK_OPS_AND_E2E_UNIT_OK`、Stage 5–11 单元 `11/11`、AST 15 项 0 异常、`run_unified_boundary_guards.py` `29/30`（仅主仓 `HEAD` 既有 `CASE migration_cleanup`；另有主仓 `HEAD` 既有 `check_docqa_reasoning_profile_unit.py` 与 `check_graph_extract_reasoning_profile_unit.py` 在 `main`/`WT12` 均同返 `EXIT=1`）；前端 `22/22`（`20` + `7` 新增旅程状态前 22 用例）与三套 tsconfig `--noEmit --incremental false`（`0/0/0`，`0` `.tsbuildinfo`）；一次性 PG16 完成 Stage 4–12 8 套迁移幂等/回滚/再迁移、全部 Real-PG Go `-race` L2（`17` 顶层 + `9` 子测试 PASS、`SKIP=0 FAIL=0 RACES=0`）、live `-race` `cmd/api`（`gw_exit=0`、`stderr=0` B、`write_freeze`/`SIGTERM`/防恢复复活 `py_resurrected_current=false` & `py_resurrected_replay=false` & `old_blocked_after_rebuild=true`）及 3 轮监督 GC 与容量/质量探针。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[V1 交付](system-redesign/prep08/GI090_100_OPS_AND_E2E_IMPLEMENTATION_DELIVERY.md) `4babed62...`、[V2 交付](system-redesign/prep08/GI090_100_OPS_AND_E2E_IMPLEMENTATION_DELIVERY_V2.md) `2917863d...`、[V2 分层结论](system-redesign/prep08/GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_V2_20261123.md) `0763e3ab...`，V2 `MANIFEST.json` `76` 项 `57dcbbe1...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[QA V1](system-redesign/prep08/GI090_100_OPS_AND_E2E_INDEPENDENT_QA.md) `FAIL` `13818cbd...`、[QA V2](system-redesign/prep08/GI090_100_OPS_AND_E2E_INDEPENDENT_QA_V2.md) `PASS_BOUNDED_STAGE12_090_100_OPS_E2E`，`27f6cc8f...`，`QA_MANIFEST.json` `14` 项 `69ba44c7...`，`qa-cleanup-proof.json` `8c7d457e...` `ok: true`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[最终复核](system-redesign/prep08/GI090_100_OPS_AND_E2E_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE12_090_100_OPS_E2E`，`5aa79253...`）。
- **B01–B08 总工程未验证/待批边界（`NOT_PROVED` / `HOLD` — [V2 分层交付结论](system-redesign/prep08/GI100_B01_B08_LAYERED_DELIVERY_CONCLUSION_V2_20261123.md)）**：真实外连 Neo4j / Milvus / 商业 LLM 服务、实时 Chromium 浏览器端到端（`F-UI01` 目前覆盖前端离线状态机 + Go/Python 真实 PG 协议集成）、正式签认 `C-CAP` / `C-QUALITY` / `C-AUDIT` / `C-OPS` / `C-LIFE` 生产参数与 Owner 签字单、共享开发/生产库切换、全量合入主分支 / `git commit` / `git push`、主仓 `HEAD` 既有 3 项历史单测基线缺陷（`CASE migration_cleanup`、`check_docqa_reasoning_profile_unit.py`、`check_graph_extract_reasoning_profile_unit.py`）、延后范围 `B09–B11` 及 §7.3 生产闭合均显式留待您审批授权后执行。

## 2026-11-23 GI-WO-070.02 Stage 11 业务动作 fail-closed 审计、拒绝耐久缓冲与跨面 trace 贯通（隔离 worktree + 一次性 PG16 + 编译态 `-race` 网关一次通过，待 `090.x`/`100.x`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi070-02-audit-trace`（`$WT11`，detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT10` 142 项 overlay + Stage 11 非忽略净增/改动 `40` 个文件），`$WT11` 共 `160` 项状态；保持 `$WT3`（38）、`$WT4`（52）、`$WT5`（88）、`$WT6`（98）、`$WT7`（107）、`$WT8`（117）、`$WT9`（130）、`$WT10`（142）、主仓源码目录、`go-backend/internal/adminstore/config_global_authz.go`、`doc_qa.py` 零 `admin.*` 导入、Python 7 条内部路由清单及 `9` 个 Stage 2–4 冻结文件 SHA-256 零漂移。
- 合同与核心机制闭环：
  - 新增双表与双端可逆迁移（`backend/admin/migrate_audit_event_ledger.py` + `models.py`）：在不动 `admin_logs` 结构前提下新增 `audit_event_ledger`（`AdminAuditEventLedger`）与 `audit_event_consumptions`（`AdminAuditEventConsumption`，含 `UNIQUE(consumer_id, event_id)` 单次效果锁），采用可空无 FK `actor_id`（避免未知/已删主体拒绝审计触发 `23503`），迁移脚本显式区分 PG16 `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` 与 SQLite `INTEGER PRIMARY KEY AUTOINCREMENT` 并带 `5` 项 PG `CHECK` 约束；注册为 `run_migration_rollback_smoke.py` Case `#15`（`15/15` 通过）。
  - 同事务 fail-closed 审计与幂等消费（`F-U01-01`）：在 Go（`adminstore/audit_ledger.go`、`document_staging.go` 含失败 `rollbackArtifact`、`jobs.go`、`reindex_queue.go`、`generations.go` 含撤权取消 `terminateLockedGenWithFailureTx`、`knowledge_bases.go` `SupportsSameTXKBAudit()` + 归档/删除幂等 no-op 保护、`rbac_bindings.go`、`users.go`、`configs_audited.go`）与 Python（`audit_ledger_service.py`、`publication_service.py` 含 `reconcile_manifest_gc`、`generation_service.py` 含 `_terminate_locked_gen_with_failure`）严格按全局锁序在同 PG 事务写入 `audit_event_ledger`（`ON CONFLICT (event_id) DO NOTHING`）与 `ConsumeAuditEventOnce`；审计 `INSERT` 注入故障/撤权后整笔业务写 `100%` 回滚且无泄漏暂存/发布/生成。
  - 三层独立拒绝耐久缓冲与范围隔离查询（`F-U02-01` & `BLOCKER-11A-V2-01`）：Go `RejectionAuditRecorder` 在独立 TX 持久化拒绝审计（`persisted_db`）；PG 不可达时经 `sync.Mutex` + 固定 sidecar `<spillPath>.lock`（`0600` POSIX `flock`）`fsync` 追加到 `0600` JSONL 缓冲（默认 `4 MiB` / `64 KiB`）；PG 与溢出同时不可用时保持请求 fail-closed 拒绝（`401`/`403`/`400`）并递增 `DurabilityGapCount` + 发射 `AUDIT_DURABILITY_GAP` 告警（不伪造留痕）；进程重启后 `ReplayDurableSpill` 幂等补写并把断尾/畸形行迁入 `<spillPath>.quarantine`（防止后续 `O_APPEND` 断尾粘连）再原子 `.tmp` 替换整理。新增 `GET /api/v1/admin/audit/events/status` 与 `POST /api/v1/admin/audit/events/replay` 走专用 `AuthorizeGlobalAuditWithAuthVersion`（仅全局 `logs:read`/`logs:clean` + 活 `auth_version`，不改 `config_global_authz.go`）；`GET /api/v1/admin/audit/events` 合并 header/query `X-KB-ID` 进 Case A 并校验 `400 KB_CROSS_SCOPE`，Case B 严格按 `scope_type`（`global`/`tenant`/`project`/`kb`）交集过滤防越权读取。
  - 跨语言脱敏与诊断 Trace 连续性（`adminstore/audit_redact.go` + `backend/core/redaction.py` + `core/logger.py` + `doc_qa.py` + `qa_trace_runtime.py`）：统一 `` 锚定敏感键/正则脱敏并保结构字段，消除 `core/logger.py` `value[:2]***` 与 `doc_qa.py` 原始提问日志泄漏；`RequestLogging` 透传 `X-Trace-Id`；`qa_trace_runtime.py` 带 `max_attempts=2` 有界重试并在落盘失败时显式累计 `diagnostic_trace_drop_count`（`DIAGNOSTIC_TRACE_DROPPED`），在 `audit_event_ledger`/`admin_logs`/`admin_qa_traces`/溢流与网关日志实现 `TOKEN_CANARY`/`PROMPT_CANARY` 零命中。
- 实测与三方证据（所有一次性 PG16 容器、进程与 Stage 11 `/tmp/gi070-02*` 清零，`3` 段 live 网关 `stderr` 均 `0` B，0 密钥/金丝雀泄漏）：
  - 合同与三轮编码前复核：V1 [合同](system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_20261123.md)（`3a371afe...`）与 V2 [合同](system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V2_20261123.md)（`c89d4f38...`）经 V1/V2 退修关闭 `BLOCKER-11A-01..03` 及 `BLOCKER-11A-V2-01` 后定稿 V3 [合同](system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_V3_20261123.md)（`4c2c0559...`），获 V3 [复核通过](system-redesign/prep08/GI_WO_070_02_AUDIT_AND_TRACE_CONTRACT_REVIEW_V3_20261123.md)（`5f1c6d43...`，`ACCEPT_GI_WO_070_02_CONTRACT_FOR_STAGE11B_IMPLEMENTATION`）。
  - 作者交付 & 独立 QA & 非作者复核：Go `-race` 离线全套通过（`8` 包 ok、`360` 顶层 / `1120` 含子测试 PASS、`23` 跳、`0` 失败、`0` DATA RACE）；Python 回滚冒烟 `15/15`（含 `MIGRATE_AUDIT_EVENT_LEDGER_ROLLBACK_UNIT_OK`）、Stage 11 与回归 `12/12`、AST 自检 `files=13 db_findings=0 real_findings=0 admin_import_findings=0`、`run_unified_boundary_guards.py` `29/30`（唯一失败仍为主仓 `HEAD` 既有 `CASE migration_cleanup`；另有主仓既有 `check_docqa_reasoning_profile_unit.py` 缺 `scope` 参数三端同错）；前端 `20/20` + 三套 tsconfig `--noEmit --incremental false`（`0/0/0`）；一次性 PG16 完成核心 8 迁移幂等/`23514`（5/5）/`23505`（2/2）/回滚/再迁移、全部 Real-PG Go `-race` L2（`Test.*L2RealPG` `11/11` 与 `./internal/httpserver -run 'L2'` `15/15`，`SKIP=0 FAIL=0 RACES=0`）；独立 QA 3 阶段编译态 `-race` 网关（`stderr` `0` B）+ PG16 实测闭环 `F-U01-01`、`F-U02-01`（PG 断连 `108` 有效 + `1` 断尾隔离 `.quarantine` + 重启/手动幂等补写 + 双故障 `AUDIT_DURABILITY_GAP`）、`/api/v1/admin/audit/events*` 全局与分区权限矩阵及跨面 `trace_id`。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[Stage 11 交付](system-redesign/prep08/GI070_02_AUDIT_AND_TRACE_IMPLEMENTATION_DELIVERY.md) `065038b9...`，`MANIFEST.json` `80` 项 `57dda025...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[独立 QA](system-redesign/prep08/GI070_02_AUDIT_AND_TRACE_INDEPENDENT_QA.md) `PASS_BOUNDED_STAGE11_070_02_AUDIT_TRACE`，`85efa534...`，`QA_MANIFEST.json` `22` 项 `c0f7e195...`，`qa-cleanup-proof.json` `1369fdbc...` `ok: true`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI070_02_AUDIT_AND_TRACE_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE11_070_02_AUDIT_TRACE`，`8e5a1d20...`）。
- 未验证与未关闭边界（`NOT_PROVED`）：外部远程 SIEM / WORM 存储及已签收 `C-AUDIT`/`C-OPS` 保留策略（`T_audit`）、非 `retrieval_mode` 通用 `admin_configs` `expected_version` CAS（`F-U01-03`）、物理磁盘断电模拟、`GI-WO-090.01..03`（受控迁移切换、优雅排空与失败对账监管）与 `GI-WO-100.01..03`（全链路验收与分层交付总结）、离线跳过 `TestP6*`（`12` 项）、主仓 `HEAD` 既有 `CASE migration_cleanup` 与 `check_docqa_reasoning_profile_unit.py` 基线失败、以及 §7.3 生产闭合均未验证；未执行 `git commit`/`push` 或合入主干。

## 2026-11-23 GI-WO-060.01..06 Stage 10 持久化 DocQA 生成状态机、Persist-Before-Send SSE 重放、租约监管与流中/HTTP `:cancel` 撤权切断（隔离 worktree + 一次性 PG16 + 编译态 `-race` 网关 V3 闭环通过，待 `070.02`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi060-generations-stream`（`$WT10`，detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT9` 130 项 overlay + Stage 10 精确 `16` 个新增/改动文件），`$WT10` 共 `142` 项状态；保持 `$WT3`（38）、`$WT4`（52）、`$WT5`（88）、`$WT6`（98）、`$WT7`（107）、`$WT8`（117）、`$WT9`（130）、主仓源码目录、`go-backend/internal/httpserver/authz_middleware.go`、Python 7 条内部路由清单及 `9` 个 Stage 2–4 冻结文件 SHA-256 零漂移。
- 合同与核心机制闭环：
  - 新增 2 表与双端可逆迁移（`backend/admin/migrate_generations_and_streams.py`）：在 `models.py` 新增 `docqa_generations` 与 `docqa_stream_events`（唯一终态部分索引 `uq_docqa_stream_events_single_terminal` 与 `(generation_id, quarantined, seq)` 查询索引 `ix_docqa_stream_events_gen_seq`），严格按子先于父顺序支持 PG16 与 SQLite 幂等 `--action migrate|rollback`；保留 `auth_version` / `deleted_at` / `kb_id` / `stream_id` / `no_progress_deadline` / `absolute_deadline` / `retention_until` 与 `request_fingerprint` 确定性校验。
  - Persist-Before-Send 流重放、租约监管与撤权切断（`go-backend/internal/adminstore/generations.go` + `go-backend/internal/httpserver/generations_native.go` + `backend/services/generation_service.py`）：
    - `POST /api/v1/docqa/generations` 先验活主体与 KB 范围，按 `(principal_id, kb_id, idempotency_key)` 与 `SetEscapeHTML(false)` 规范 JSON `SHA-256` 指纹实现幂等创建/重放与参数冲突 `409 IDEMPOTENCY_CONFLICT`；通过 `adminstore` 与 `middleware.go` `*statusRecorder.Unwrap()`/`resolveHTTPFlusher` 支持原生 Go SSE 流 `GET /api/v1/docqa/generations/{id}/events?last_seq=`；过保留期优先返回 `410 STREAM_EXPIRED`，越界/负数 `last_seq` 返回 `400 INVALID_LAST_SEQ`。
    - Decoupled writer `deliveredCursor` 与 `SenderPermit`（`generations_native.go`）在每次 `Write()`/`Flush()` 前及 `rescan()` 时核验 `TerminateRevokedGeneration`（DB 失败时 fail-closed 不伪造帧）并严格发射已持久化单调 `id:<seq>
event: failed`（`error_code: "AUTHORIZATION_REVOKED"`，零合成 `event: error` 帧）；HTTP `POST /api/v1/docqa/generations/{id}:cancel` 通过 `buildDocQAGenerationItemEntrypoint`（`TerminateRevokedOnly: true`）与路由内 `terminateRevokedCancelInRouter` 确保已签名但已被撤权或停用主体的 `:cancel` 请求先在 `admin_users -> docqa_generations` 锁序下将未终态自身任务原子收敛为 `state='failed'` / `error_code='AUTHORIZATION_REVOKED'` 并唤醒 SSE 读者，再返回 `401 TOKEN_REVOKED`；伪造/过期/缺少 Token（0 DB 写）、跨主体撤权 `:cancel`（0 存在性泄漏与 0 写）、缺失 `qa:ask` 权限的活跃主体（`403`）及已终态行均保持不可篡改与零 `23505`。
  - `ADV-9D-01` `ReadSnapshot` 绑定与前端多租户状态隔离（`generation_service.py:run_generation_with_read_snapshot` + `reap_expired_generations_once` + `frontend/src/features/docqa/generationState.ts`）：流式 DocQA 全程持有 `ReadSnapshot` 读 pin 至并发 `v2` 发布并经 `finally:` 释放（`active_pins_after=0`），超时监管在非终端卡死时推进 `NO_PROGRESS_TIMEOUT`；前端隔离 `(principal, kb_id, request_epoch)`、`lastSeq` 单调去重、切换主体/KB 重置及终态仅接受一次结果。
- 实测与三方证据（V1 交付 & QA 通过主路径后由非作者 Review V1 提出 `BLOCKER-10D-01/02` 与 `ADV-10D-01..03` 退修；V2 关闭 `BLOCKER-10D-01`、`ADV-10D-01..03` 及存储层 `CancelGeneration`，QA V2 精准拦截 HTTP `:cancel` 入口后由 V3 闭环，V1/V2 全量历史文件原样保留；所有一次性 PG16 容器、进程及 `/tmp/gi060*` 清零，`qa-go-gateway.stderr` `0` B，0 密钥泄漏）：
  - 合同与三轮编码前复核：V1 [合同](system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_20261122.md)（`f1ac39d0...`）与 V2 [合同](system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V2_20261122.md)（`c771c735...`）经 V1/V2 退修后迭代至 V3 [合同](system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_V3_20261122.md)（`ae1b53b4...`）并获 V3 [复核通过](system-redesign/prep08/GI_WO_060_GENERATIONS_AND_STREAM_CONTRACT_REVIEW_V3_20261122.md)（`fbd32590...`，`ACCEPT_GI_WO_060_CONTRACT_FOR_STAGE10B_IMPLEMENTATION`）。
  - 作者 V3 交付 & 独立 QA V3 & 非作者复核 V2：Go 离线 `-race` 全套通过（`8` 包 ok、`353` 顶层 / `1113` 含子测试 PASS、`22` env-gated/RealPG SKIP、`0` 失败、`0` DATA RACE）；Python 回滚冒烟 `14/14`（含 `MIGRATE_GENERATIONS_AND_STREAMS_ROLLBACK_UNIT_OK`）、Stage 5–10 单元与边界脚本 `14/14` 通过、AST 自检 `files=6 db_findings=0 real_findings=0`、`run_unified_boundary_guards.py` `29/30`（唯一失败仍为主仓 `HEAD` 既有 `CASE migration_cleanup`）；前端 `20/20`（`generation-epoch` `4/4` + `identity-client` `11/11` + `retrieval-mode-cas` `5/5`）与三套 tsconfig `--noEmit --incremental false`（`0/0/0`，0 `.tsbuildinfo`）；一次性 PG16 完成核心迁移幂等/回滚/再迁移（Stage 4–10 + `chunk_revisions` `7/7` 及额外 `6/6`）、全量 Real-PG Go `-race` L2（`Test.*L2RealPG` + `TestStage10HTTPCancelRevocationL2RealPG`：`PASS=10 SKIP=0 FAIL=0 RACES=0`）；独立 QA 编译态 `-race` Go 网关（`GW_EXIT=0`、`qa-go-gateway.stderr` `0` B）+ PG16 验证 `BLOCKER-10D-01` SSE 撤销收敛 `[started, text_delta, failed]`、`BLOCKER-10D-02` live HTTP `:cancel` `11` 场景矩阵 `(a)-(i)` 全通、`G1`–`G3`、`ADV-10D-02` `<>&` 指纹一致性、`ADV-9D-01` 读 pin 保护与监管收割。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[V1 交付](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_IMPLEMENTATION_DELIVERY.md) `1ab933b2...`、[V2 交付](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_IMPLEMENTATION_DELIVERY_V2.md) `2d69a15b...`、[V3 交付](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_IMPLEMENTATION_DELIVERY_V3.md) `2f0ff1ff...`，V3 `MANIFEST.json` `37` 项 `33633171...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[QA V1](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_INDEPENDENT_QA.md) `12c99bbd...`、[QA V2](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_INDEPENDENT_QA_V2.md) `2762bb8d...`、[QA V3](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_INDEPENDENT_QA_V3.md) `PASS_BOUNDED_STAGE10_060_GENERATIONS_STREAM`，`24a36f8a...`，`QA_MANIFEST.json` `17` 项 `484ad5b7...`，`qa-cleanup-proof.json` `e363da5d...` `ok: true`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[Review V1](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_INDEPENDENT_REVIEW.md) `CHANGES_REQUIRED` `c3d5355e...`、[Review V2](system-redesign/prep08/GI060_GENERATIONS_AND_STREAM_INDEPENDENT_REVIEW_V2.md) `ACCEPT_BOUNDED_STAGE10_060_GENERATIONS_STREAM`，`daa4cfc9...`）。
- 未验证与未关闭边界（`NOT_PROVED`）：真实外连 LLM 供应商流式调用与 OS 内核在 `SenderPermit`/`Write()` 截断前已刷出字节之传输层行为、`C-CAP`（`N-030.02`：`T_auth`/慢客户端缓冲 `B`/`no_progress`/`absolute_deadline`/保留窗与时钟容差）正式 Owner 签收单、`GI-WO-070.02`（业务动作 fail-closed 审计与 trace 连续性）、`GI-WO-090.01..03` / `GI-WO-100.01..03`（受控切换、优雅排空与全链路交付总结）、Stage 10 前端实时 Chromium Playwright E2E、离线跳过 `TestP6*`（`12` 项）、主仓 `HEAD` 既有 `CASE migration_cleanup` 基线失败、历史 Stage 1/2 脚本（`migrate_admin_log_audit_fields.py`、`migrate_add_is_encrypted.py`）PG 持锁重跑问题，以及 §7.3 生产闭合均未验证；未执行 `git commit`/`push` 或合入主干。

## 2026-11-23 GI-WO-055.01..03 Stage 9 图谱/检索发布与授权读门、`ReadSnapshot` pin 保护、`F-P06` 来源投影与四维引用基线（隔离 worktree + 一次性 PG16 + 编译态网关有界通过，待 `060.x`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi055-read-gates`（`$WT9`，detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT8` 117 项 overlay + Stage 9 精确 `15` 个新增/改动文件），`$WT9` 共 `130` 项状态；**Stage 9 零新增数据库表迁移**（直接复用 Stage 8 `document_publications` / `publication_manifests` / `publication_reader_pins`），保持 `$WT3`（38）、`$WT4`（52）、`$WT5`（88）、`$WT6`（98）、`$WT7`（107）、`$WT8`（117）、主仓源码目录及 `9` 个 Stage 2–4 冻结文件 SHA-256 零漂移。
- 合同与核心机制闭环：
  - `ReadSnapshot` 与短期读 pin 保护（`backend/services/read_snapshot.py` + `go-backend/internal/adminstore/read_snapshot.go`）：按 `§P1a` 锁序（`admin_users -> knowledge_base_documents -> document_publications -> publication_manifests -> publication_reader_pins`）在 PG16 `clock_timestamp()` + `FOR UPDATE` 下获取有限 TTL 读 pin 并从已提交 `chunk_revision_set_json`（无 JSON 时回退 `chunk_revisions`）绑定权威 chunk 版本，确保未提交 `g+1` 暂存零泄漏、`retired` 历史回放仅在非 `cleaning`/`purged` 时可 pin、空发布库返回合法空快照；`verify_read_snapshot_active` / `VerifyReadSnapshotActive` 复核 `auth_version`、`deleted_at` 与有效未过期 pin，任一失效整请求失败退出（`401 TOKEN_REVOKED` / `404` / `503 SNAPSHOT_EXPIRED`）绝不混入 `g+1`；`close_read_snapshot` 幂等释放后 GC 方可推进。
  - 跨语言 §P4 来源属性投影与 `F-P06` 六分支闭环（`backend/services/graph_source_projection.py` + `go-backend/internal/graph/{source_projection.go,types.go}`）：彻底忽略不可信全局 `Entity`/`Relation` 缓存属性，仅保留命中 `ReadSnapshot` `(kb_id, doc_id, generation)` 的 `SourceFact`，严格按 UTF-8 `(document_id, generation, source_fact_id)` 确定性裁决单值首项与去重排序多值集合、隐藏 0-fact 实体/关系并重算 schema 计数；Go 与 Python 在全部 `6` 条 `F-P06` 分支及 `3` 组逆序排列下实现字节级投影一致。
  - Go 图读面接入（`httpserver/graph_read_gate.go` + `handlers.go`）：在不破坏 12 方法 `graphService` 接口与 7 参测试调用方前提下通过 `attributedGraphReadService`（无归属接口且非空读门时 fail-closed `503 GRAPH_ATTRIBUTION_UNAVAILABLE`）与变参 `snapshotStores` 接入 `/api/graph/schema`、`/api/expand`（清除悬垂边并重算 `Stats`）及 `/api/node/{id}`（即使 `ErrNodeNotFound` 也先复核 `VerifyReadSnapshotActive`，隐匿节点返 `404 NODE_NOT_FOUND`）；`vector_status='skipped'` 不阻塞图探索。
  - Python 检索/DocQA 门控与四维引用/六题质量评估（`retrieval_orchestrator.py`、`doc_qa_service.py`、`quality_evaluator.py`）：`filter_candidates_by_read_snapshot` 在融合前、`rerank` 前、`[:top_k]` 前及 `rerank` 后丢弃暂存/未版本/过期 `r1`/越权候选并重算 `entity_names`；`DocQAService` 在 `_normalize_conversation_history` 之前运行 `filter_history_by_read_snapshot`（排除已撤权多轮历史 `q4`），仅序列化投影后实体/关系入 prompt，在 `skipped_llm_not_configured` 早退前、LLM 前与返回前核验快照，且全数 `except Exception` 降级块透传 `DelegationVerificationError` / `ReadSnapshotError` / `PublicationError`；`verify_citation_dimensions` 严格分离 `resource_exists` / `version_matches` / `authorized` / `evidence_supported` 四维，`evaluate_fixed_quality_suite` 全分母保留 6 题（`q1..q6`）并明确输出 `threshold_signoff_status: "UNSIGNED_NOT_CLAIMED_PASSED"`。
- 实测与三方证据（一次通过，所有一次性 PG16 容器、Go/Python 进程及 `/tmp/gi055*` 清零，`qa-go-gateway.stderr` `0` B，0 密钥泄漏）：
  - 合同与双轮编码前复核：V1 [合同](system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_20261122.md)（`af1b192d...`）经 V1 [退修清单](system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_REVIEW_20261122.md)（`2807862f...`，`CHANGES_REQUIRED`，`BLOCKER-9A-01..03` + `ADV-9A-01..02`）修订为 V2 [合同](system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_V2_20261122.md)（`0bc6998f...`）并获 V2 [复核通过](system-redesign/prep08/GI_WO_055_READ_GATES_AND_PROJECTION_CONTRACT_REVIEW_V2_20261122.md)（`87a597b6...`，`ACCEPT_GI_WO_055_CONTRACT_FOR_STAGE9B_IMPLEMENTATION`）。
  - 作者交付 & 独立 QA & 非作者复核（全部实测基于 `$WT9`）：Go `-race` 离线全套 `8/8` 测试包通过（`347` 顶层 / `1107` `PASS`、`20` 跳过（`12` `TestP6*` + `8` Real-PG L2）、`0` 失败、`0` `DATA RACE`）；Python 离线 `11/11` 全部通过（含 `run_migration_rollback_smoke.py` `13/13`、`check_read_gates_and_projection_unit.py` 跨端一致、`check_quality_baseline_unit.py`、`check_m5_build_graph_revision.py` `23/23`）、`run_unified_boundary_guards.py` `29/30`（唯一失败仍为主仓 `HEAD` 既有 `CASE migration_cleanup`）、Stage 9 AST 自检 `files=7 test_files=2 db_findings=0 real_findings=0 port_findings=0`；前端 `11/11` + `5/5` + 三套 tsconfig `--noEmit --incremental false` 通过；一次性 PG16 完成迁移校验与全部 `8/8` Go `-race` Real-PG 测试（含 `TestReadGatesAndProjectionL2RealPG` 与 `TestLiveRaceHTTPGraphGatewayRealPG`，`SKIP=0`/`FAIL=0`）；独立 QA 编译态 `-race` Go 网关 + PG16 + Python Stage 9 服务对抗探针 `R1`–`R6` 全通。非作者复核附注 `ADV-9D-01..03`（`/api/docqa` 在线路由将于 Stage 10 接入、共享库 L2 test 清理、Neo4j 离线探针边界）。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[Stage 9 交付](system-redesign/prep08/GI055_READ_GATES_AND_PROJECTION_IMPLEMENTATION_DELIVERY.md) `8d10f85a...`，`MANIFEST.json` `1e307fed...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[独立 QA](system-redesign/prep08/GI055_READ_GATES_AND_PROJECTION_INDEPENDENT_QA.md) `PASS_BOUNDED_STAGE9_055_READ_GATES_PROJECTION`，`c7910f8d...`，`QA_MANIFEST.json` 15 项 `a56b9dc1...`，`qa-cleanup-proof.json` `8008b56a...`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI055_READ_GATES_AND_PROJECTION_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE9_055_READ_GATES_PROJECTION`，`f0949ae9...`）。
- 未验证与未关闭边界（`NOT_PROVED`）：真实外连 Neo4j / Milvus / LLM 供应商调用、正式签收 `C-CAP`（`N-030.02`）与 `C-QUALITY`（`N-030.03`）门限 receipt（`threshold_signoff_status: "UNSIGNED_NOT_CLAIMED_PASSED"`）、`GI-WO-060.01..06`（持久化 DocQA 生成与流中 SSE 撤权切断）、`GI-WO-070.02`（业务审计 fail-closed）、离线跳过的 `TestP6*`（`12` 项）、主仓 `HEAD` 既有 `CASE migration_cleanup` 及 §7.3 生产闭合均未验证；未执行 `git commit`/`push` 或合入主干。

## 2026-11-22 GI-WO-050.03..07 Stage 8 版本化发布暂存、可读性收据、唯一提交点、取消仲裁与 Pin 保护多腿 GC（隔离 worktree + 一次性 PG16 + 编译态网关有界通过，待 `055.x`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi050-publication-gc`（`$WT8`，detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT7` 107 项 overlay + Stage 8 精确 `13` 个新增/改动文件），`$WT8` 共 `117` 项状态；保持 `$WT3`（38）、`$WT4`（52）、`$WT5`（88）、`$WT6`（98）、`$WT7`（107）、主仓源码目录及 `9` 个 Stage 2–4 冻结文件 SHA-256 零漂移，`admin_jobs` / `knowledge_base_documents` / `document_upload_stagings` / `chunk_revisions` 原表结构零修改（`m5a_schema_check.py chunk_revisions` 通过）。
- 合同与核心机制闭环：
  - 新增 4 表与双端可逆迁移（`backend/admin/migrate_publication_and_gc.py`）：在 `models.py` 以无 ORM `CheckConstraint` + 可移植 `func.now()` + 双端部分唯一索引 `uq_pub_manifest_kb_doc_idem` 新增 `document_publications`、`publication_manifests`、`publication_reader_pins`、`publication_gc_ledger`，严格按子先于父顺序支持 PG16/SQLite 幂等 `--action migrate|rollback`。
  - 受保护 revision 推进与版本化发布（`GI-WO-050.03..05`）：`chunk_revision_lifecycle.py` 暴露同事务连接复用的 `write_revisions_on_connection`（字符串化 `source_version`），由 `publication_service.write_revisions_fenced` 严格按 §P1a 锁序核验 `auth_version`、target 有效租约与文档 `delete_epoch`/`source_version` 后才推进 `current`；`stage_publication_manifest` 分配独立隔离命名空间并保持 `'staging'` 不可见；`record_readability_receipt` 强验必需 `graph` 腿并显式标记未配置可选 `vector` 腿为 `skipped`/`unavailable`；`commit_publication` 先锁 `admin_users` 复核 `auth_version` 后检 `idempotency_key` 幂等重放（摘要冲突拒绝），校验活 `chunk_revisions` 双语规范 UTF-8 码点排序 SHA-256 `revision_digest`，单事务原子完成退位旧发布、晋升新发布、更新指针、完成单个 target 与写入 `admin_logs` 审计，并在提交后聚合父任务。
  - 取消仲裁、Pin 保护与多腿 GC 对账（`GI-WO-050.06..07`）：`CancelJob` 与 `commit_publication` 共用 §P1a 锁序（`admin_jobs` -> `admin_job_targets`）实现取消优先拒绝发布、发布优先 `partial_success` 保留已发布 target 的确定性序列化（0 死锁）；`acquire_reader_pin` 仅放行 `published`/`retired`；`claim_manifest_for_gc` 严格核验非 current 指针、无 `legal_hold`/`history_hold`、保留期已满、0 有效未释 pin、无活 `admin_job_targets(pending/running)` 与 `document_upload_stagings(staged/bound)` 绑定且 PG 可核实后独占置 `'cleaning'` 并递增 `cleaning_epoch`；`reconcile_manifest_gc` 对 `file`/`graph`/`vector` 精确按 key 清理、跳过已 `done` 腿、已 `purged` 三次重跑幂等 0 删除且全腿完成后才置 `full_purged=true`。
  - Go 读门路由（`adminstore/publication.go` + `httpserver/publication_native.go` + `handlers.go`）：挂载 `GET /api/v1/admin/documents/{doc_id}/publication`（先过 `guard.allowRequest kb:read` 与 `auth_version` 再判 `503` nil store 与 `resolveAuthorizedKBForRequest`），屏蔽墓碑与 `'staging'` 清单（`404 PUBLICATION_NOT_FOUND`）并实时比对跨端 `revision_digest` 输出 `stale`。
- 实测与三方证据（一次通过，所有一次性 PG16 容器、Go/Python 进程及 `/tmp/gi050*` 清零，`qa-go-gateway.stderr` `0` B，0 密钥泄漏）：
  - 合同与双轮编码前复核：V1 [合同](system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_20261122.md)（`dfe0c957...`）经 V1 [退修清单](system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_REVIEW_20261122.md)（`37431dd5...`，`CHANGES_REQUIRED`，`BLOCKER-8A-01..04` + `ADV-8A-01..02`）修订为 V2 [合同](system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_V2_20261122.md)（`4a9d8aab...`）并获 V2 [复核通过](system-redesign/prep08/GI_WO_050_03_07_PUBLICATION_AND_GC_CONTRACT_REVIEW_V2_20261122.md)（`bc17bfb9...`，`ACCEPT_GI_WO_050_03_07_CONTRACT_FOR_STAGE8B_IMPLEMENTATION`）。
  - 作者交付 & 独立 QA & 非作者复核（全部实测基于 `$WT8`）：Go `-race` 离线全套 `8/8` 测试包通过（`1102` PASS、`18` env-gated PG 跳过、`0` 失败、`0` `DATA RACE`）；Python 回滚冒烟 `13/13`（含 `CHECK_MIGRATE_PUBLICATION_AND_GC_ROLLBACK_OK`）、`run_unified_boundary_guards.py` `29/30`（唯一失败仍为主仓 `HEAD` 既有 `CASE migration_cleanup`）、Stage 8 与回归单元 `7/7` 通过、Stage 8 AST 自检 `files=7 test_files=3 db_findings=0 real_findings=0 port_findings=0`；前端 `11/11` + `5/5` + 三套 tsconfig `--noEmit --incremental false` 通过；一次性 PG16 完成 `chunk_revisions` + `5` 个 Stage 4–8 迁移脚本迁移/回滚/再迁移、`m5a_schema_check.py` 与 `8/8` `23514`/`23505` 负向校验、全部 `6/6` Real-PG Go `-race` L2（`TestAuthVersionL2RealPG` 7/7、`TestDocumentLifecycleL2RealPG`、`TestInternalDelegationL2RealPG`、`TestRetrievalModeL2RealPG` 2/2、`TestJobFencingL2RealPG`、`TestPublicationAndGCL2RealPG`，`SKIP=0`/`FAIL=0`）；独立 QA 编译态 `-race` Go 网关 + `publication_service` + PG16 对抗探针 `P1`–`P6` 全通。非作者复核附注 `NOTE-8D-01`（`publication_gc_ledger` 在排他锁后访问无死锁风险）与 `NOTE-8D-02`（以合同 V2 §6 `NOT_PROVED` 为准）。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[Stage 8 交付](system-redesign/prep08/GI050_03_07_PUBLICATION_AND_GC_IMPLEMENTATION_DELIVERY.md) `a37f17d0...`，`MANIFEST.json` `e218f5e9...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[独立 QA](system-redesign/prep08/GI050_03_07_PUBLICATION_AND_GC_INDEPENDENT_QA.md) `PASS_BOUNDED_STAGE8_050_03_07_PUBLICATION_GC`，`33987650...`，`QA_MANIFEST.json` 15 项 `d25d8e2a...`，`qa-cleanup-proof.json` `99e78273...`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI050_03_07_PUBLICATION_AND_GC_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE8_050_03_07_PUBLICATION_GC`，`010586a2...`）。
- 未验证与未关闭边界（`NOT_PROVED`）：真实外连 Neo4j / Milvus 变更与查询执行、`GI-WO-055.01..03`（端到端图谱/向量读门接入与 `F-P06` 共享实体来源属性投影）、`GI-WO-060.01..06`（DocQA 持久化生成与撤权 SSE 切断）、`GI-WO-070.02`（业务审计 fail-closed）、正式 `C-PUB`/`C-JOB`/`C-CAP` SLA 压测、离线跳过的 `TestP6*` 真实 PG 跑、主仓 `HEAD` 既有 `CASE migration_cleanup` 及 §7.3 生产闭合均未验证；未执行 `git commit`/`push` 或合入主干。

## 2026-11-22 GI-WO-050.01..02 Stage 7 任务/Target 单调 fencing epoch、严格 DB 时钟租约、过期回收与冻结批量聚合（隔离 worktree + 一次性 PG16 + 编译态网关有界通过，待 `050.03..07`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi050-job-fencing`（`$WT7`，detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT6` 98 项 overlay + Stage 7 精确 `16` 个新增/改动文件），`$WT7` 共 `107` 项状态；保持 `$WT3`（38）、`$WT4`（52）、`$WT5`（88）、`$WT6`（98）、主仓源码目录及 `9` 个 Stage 2–4 冻结文件 SHA-256 零漂移。
- 合同与核心机制闭环：
  - Schema 与可逆迁移（`GI-WO-050.01..02`）：`backend/admin/models.py` 为 `AdminJob` 新增无单列索引且带 `server_default=text(...)` 的 `claim_epoch`/`run_round`/`version`/`cancel_requested`（无 ORM `CheckConstraint` 以保障 SQLite 回滚），并新增 `AdminJobTarget`（`admin_job_targets`）；`backend/admin/migrate_job_fencing_epoch.py` 提供 PG16/SQLite 幂等 `--action migrate|rollback`；Go `adminstore/jobs.go` 将 `4` 个字段置于 `jobColumns` 中 `targets_hash` 之前（守住 `jobs_test.go` 列序），并同步 `internal_delegation_l2_pg_test.go` DDL。
  - PG 时钟严格 fencing 与恢复（`F-J01` / `F-J02`）：PG 路径统一使用 `clock_timestamp()`（SQLite 单元使用可注入时钟），`claim_job`/`claim_job_target` 原子递增 `claim_epoch` 并校验 `cancel_requested = FALSE`；心跳 `renew_job_lease`/`renew_job_target_lease` 严格校验 `clock_timestamp() < claim_expires_at`（`P == L` 更新 `0` 行并置位 `lease_lost_event` 停止续租）；`recover_stale_running_jobs_once` 与 `reclaim_expired_targets_once` 按 `FOR UPDATE SKIP LOCKED` 与 `claim_expires_at <= clock_timestamp()` 回收重入队，绝不回退 `claim_epoch`；`finish_job_fenced` / `fail_job_fenced` / `finish_job_target_fenced` / `fail_job_target_fenced` 及 `_schedule_retry` 均受条件 SQL CAS 保护，`abandoned_ev` 隔离迟到超时线程而不阻塞 `P < L` 合法失败写回；`reindex_queue.go` 与 `services/reindex_queue.py` 重置路径清除 `cancel_requested = FALSE` 并递增 `run_round`/`version`。
  - 冻结批量 Targets、选择性重试与幂等取消（`J2` / `J2a` / `F-J04-01..05`）：`build_graph` 显式拒绝 `doc_ids: []`/`[" "]`/`null`（`400 INVALID_BODY` + `EMPTY_DOC_IDS_NOT_ALLOWED`，0 建行，绝不返回 `409`），保留省略 `doc_ids` 与既有冒烟脚本兼容，非空 `doc_ids` 去重后在同事务冻结写入 `admin_job_targets` 且禁止后续扩批；`AggregateJobTargets` 严格遵循 §P1a 锁序（`admin_jobs` -> `admin_job_targets ORDER BY kb_id, doc_id`）计算 `{total, succeeded_ids, failed_ids, cancelled_ids, skipped_noop_ids, outcome}`；`RetryJob` 支持可选 `target_doc_ids` 并同事务回写 parent/selected targets 为 `pending`（claim 前绝不提前置 `running`，超限 `400 JOB_MAX_RETRIES_REACHED`）；`CancelJob` 支持 target 级取消与幂等重复取消（含混合 `failed` 父任务下已取消 target 重复取消 `200`）。
- 实测与三方证据（V1 QA 拦截 `job_service.py` line 22 `execute_job` 导入合并回归并完成 V2 最小修复后全通；所有一次性容器、Go/Python 进程及 `/tmp/gi050*` 清零，`qa-go-gateway.stderr` `0` B，0 密钥泄漏）：
  - 合同与双轮编码前复核：V1 [合同](system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_20261122.md)（`1ae6b81c...`）经 V1 [退修清单](system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_CONTRACT_REVIEW_20261122.md)（`fe22db1d...`，`CHANGES_REQUIRED`，识别 `BLOCKER-7A-01..04` + `ADV-7A-01..03`）修订为 V2 [合同](system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_AND_RECOVERY_CONTRACT_V2_20261122.md)（`9c7923fc...`）并获 V2 [复核通过](system-redesign/prep08/GI_WO_050_01_02_JOB_FENCING_CONTRACT_REVIEW_V2_20261122.md)（`24299f21...`，`ACCEPT_GI_WO_050_01_02_CONTRACT_FOR_STAGE7B_IMPLEMENTATION`）。
  - 作者交付、QA 闭环与非作者复核（全部实测基于最终 `$WT7` 状态）：Go `-race` 离线全套 `8/8` 测试包通过（`340` 顶层 + `760` 子测试 = `1100` PASS、`17` env-gated PG 跳过、`0` 失败）；Python 迁移回滚冒烟 `12/12`（含 `MIGRATE_JOB_FENCING_EPOCH_ROLLBACK_UNIT_OK`）、Python 单元 `7/7`、`check_runtime_config_boundary_unit.py` 通过（`RUNTIME_CONFIG_BOUNDARY_UNIT_OK`）、`run_unified_boundary_guards.py` `29/30`（`[OK] runtime_config_boundary`，唯一失败仍为主仓 `HEAD` 既有 `CASE migration_cleanup`）、Stage 7 AST 自检 `files=9 test_files=4 db_findings=0 real_findings=0 port_findings=0`；前端 `11/11` + `5/5` + 三套 tsconfig `--noEmit --incremental false` 通过；一次性 PG16 完成 `4` 个迁移脚本完整迁移/回滚/再迁移及 `7/7` `23514`/`23505` 负向约束校验、全部 `5/5` Real-PG Go `-race` L2（含 `TestJobFencingL2RealPG` 与更新 DDL 后的 `TestInternalDelegationL2RealPG`，`SKIP=0`/`FAIL=0`）；独立 QA 编译态 `-race` Go 网关 + `JobService` + PG16 对抗探针 `J1`–`J6` 全通。非作者复核附注 `ADV-7D-01`（`schemas/jobs.py` `max_retries` `le=10` 与 Go `le=20` 上界差异）与 `ADV-7D-02`（主仓 `CASE migration_cleanup`）。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[V1 交付](system-redesign/prep08/GI050_01_02_JOB_FENCING_IMPLEMENTATION_DELIVERY.md) `8325bf3a...`、[V2 修复交付](system-redesign/prep08/GI050_01_02_JOB_FENCING_IMPLEMENTATION_DELIVERY_V2.md) `ccf3981a...`、`MANIFEST.json` `654c45d8...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[V1 QA FAIL 留存](system-redesign/prep08/GI050_01_02_JOB_FENCING_INDEPENDENT_QA.md) `8c100254...`、[V2 独立 QA](system-redesign/prep08/GI050_01_02_JOB_FENCING_INDEPENDENT_QA_V2.md) `PASS_BOUNDED_STAGE7_050_01_02_JOB_FENCING` `87fc05a5...`、`QA_MANIFEST.json` 17 项 `93389463...`、`qa-cleanup-proof.json` `bda0386b...`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI050_01_02_JOB_FENCING_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE7_050_01_02_JOB_FENCING` `b1d57f5e...`）。
- 未验证与未关闭边界（`NOT_PROVED`）：`JOB_CLAIM_OWNER_DECISION_V2` 所要求之 SQL 谓词与 WAL commit 完成瞬时之间任意内核/虚机停顿下的严格 `C < L`、跨故障查明未知提交/回滚结果的持久化操作台账、`GI-WO-050.03..050.07`（版本化图谱/向量发布暂存、真实 Neo4j/Milvus 外部写隔离与可读性收据、`F-P01..06` 唯一发布指针提交、取消与发布提交仲裁、多腿物理 GC 对账）、正式 `C-JOB`/`C-DATA` 签收、离线跳过的 `TestP6*` 真实 PG 跑、主仓 `HEAD` 既有 `CASE migration_cleanup` 及 §7.3 生产闭合均未验证；未执行 `git commit`/`push` 或合入主干。

## 2026-11-22 GI-WO-045.01..03 Stage 6 文档可发现暂存、持久幂等绑定、清理器互斥与墓碑/零字节读门（隔离 worktree + 一次性 PG16 + 编译态网关有界通过，待 `050.x`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi045-doc-lifecycle`（detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT5` 88 项 overlay + Stage 6 精确 `7` 新增 / `7` 修改共 `14` 项），`$WT6` 共 `98` 项状态；保持 `$WT3`（38）、`$WT4`（52）、`$WT5`（88）、主仓源码目录及 `9` 个 Stage 2–4 冻结文件 SHA-256 零漂移。
- 合同与核心机制闭环：
  - 可发现暂存与故障排查安全（`GI-WO-045.01`）：落盘 `.staging/<staging_id>/{payload.bin,manifest.json}`（`manifest.json` 仅记录 `idempotency_key_sha256` 等脱敏元数据，不落原始密钥/JWT/宿主路径）；PG `REVOKE INSERT` / `docker pause` 断连下扫描清点 fail-closed（0 误删），恢复并越过 `5m` 保护宽限期后精确回收孤儿暂存目录。
  - PG 可逆迁移与防并发互斥（`GI-WO-045.02`）：`backend/admin/migrate_document_upload_staging.py` 为 `document_upload_stagings`（`state` / `state_epoch >= 1` 约束与部分唯一索引 `uq_doc_upload_staging_kb_idem_bound`）及 `knowledge_base_documents` Tombstone 列提供幂等 `--action migrate|rollback` 与 SQLite 测试兼容，且 `knowledge_base_documents` 零墓碑二级索引；`BindStagedDocument` 采用 staging 行 `FOR UPDATE` + 严格按 `doc_idem -> doc_sha` 获取咨询锁 + `23505` 冲突恢复，配合 `materializeExclusiveDocumentFile` 回滚清场与 `ReconcileStagedOrphans` / `ClaimStagingForCollection` 双向竞态保护（cleaner 先占 `collectible` 则绑定返回 `409 STAGING_NOT_BINDABLE`，绑定先落 `'bound'` 则跳过清理）。
  - 墓碑优先清理与零字节防 TOCTOU 读门（`GI-WO-045.03`）：Go `DeleteDocument` / `ClearDocuments` 与 `MarkDocumentStatus` 均强守 Tombstone 边界，Python `services/document_registry.py` 默认过滤已墓碑文档（`include_deleted=False`），`RestoreTombstonedDocument` 保留递增 `version` 与 `delete_epoch`；`buildNativeDocumentReadHandler` + `readVerifiedDocumentBytes` 校验读权、`auth_version` 及物理文件完整性（篡改返回 `503 DOCUMENT_INTEGRITY_ERROR`，0 字节回退泄漏，响应强制 `Cache-Control: no-store`、`X-Content-Type-Options: nosniff` 与 `X-Document-SHA256`）。
- 实测与三方证据（所有一次性 PG16 容器、Go/Python 进程及 `/tmp/gi045*` 均已清零，`qa-go-gateway.stderr` `0` B，0 密钥/JWT 泄漏）：
  - 合同与双轮编码前复核：[Stage 6 合同 Rev 2](system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_20261122.md)（`6f5600d1...`，402 行）经 V1 [退修清单](system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_REVIEW_20261122.md)（`CHANGES_REQUIRED`）与 V2 [复核报告](system-redesign/prep08/GI_WO_045_DOCUMENT_LIFECYCLE_CONTRACT_REVIEW_V2_20261122.md)（`fea9dad0...`，`ACCEPT_GI_WO_045_CONTRACT_FOR_STAGE6B_IMPLEMENTATION`）。
  - 作者交付 & 独立 QA & 非作者复核：Go `-race` 离线全套 `8/8` 测试包通过（`338` 顶层 + `754` 子测试 = `1092` PASS、`16` env-gated PG 跳过、`0` 失败）；Python 回滚冒烟 `11/11`（含 `MIGRATE_DOCUMENT_UPLOAD_STAGING_ROLLBACK_UNIT_OK`）、Stage 6 与回归单元 `6/6`、AST 自检 `files=6 test_files=3 db_findings=0 real_findings=0`、`run_unified_boundary_guards.py` `29/30`（唯一失败仍为主仓 `HEAD` 既有 `CASE migration_cleanup`）；前端 `11/11` + `5/5` + 三套 tsconfig `--noEmit --incremental false` 通过；一次性 PG16 完成 3 个脚本完整迁移/回滚/再迁移及 `23514`/`23505` 校验、全部 `4` 组 Real-PG Go `-race` L2（`TestAuthVersionL2RealPG` 7/7、`TestDocumentLifecycleL2RealPG`、`TestInternalDelegationL2RealPG`、`TestRetrievalModeL2RealPG` 2/2，`SKIP=0`/`FAIL=0`）；独立 QA 编译态 `-race` Go 网关 + PG16 + Python `services.document_registry` 对抗探针 `Q1`–`Q6` 全通。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[Stage 6 交付](system-redesign/prep08/GI045_DOCUMENT_LIFECYCLE_IMPLEMENTATION_DELIVERY.md) `ec588147...`，`MANIFEST.json` `193cf24b...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[独立 QA](system-redesign/prep08/GI045_DOCUMENT_LIFECYCLE_INDEPENDENT_QA.md) `PASS_BOUNDED_STAGE6_045_DOC_LIFECYCLE`，`e38a52ab...`，`QA_MANIFEST.json` 14 项 `3fc0a09d...`，`qa-cleanup-proof.json` `a9842447...`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI045_DOCUMENT_LIFECYCLE_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE6_045_DOC_LIFECYCLE`，`7004498f...`）。
- 未验证与未关闭边界：`F-L04` 多腿部分物理 GC 重试台账 / `full_purged`（`GI-WO-050.07`）、`F-L05` 分布式 restore-hold 外部 I/O 监管器、S3/外部对象存储适配器、`GI-WO-050.03`..`050.06` 版本化图谱/向量读门、`TestP6*` 真实 PG 跑、真实外连 Neo4j/Milvus/LLM 服务、正式 `C-LIFE`/`C-DATA` SLA 压测、主仓 `HEAD` 既有 `CASE migration_cleanup` 基线缺陷、§7.3 生产闭合仍未验证；未执行 `git commit`/`push` 或合入主干。

## 2026-11-22 GI-WO-040.03 Stage 5 Go↔Python 签名服务委托、双平面隔离与实时撤权核验（隔离 worktree + 实时 Go/Python/PG16 有界通过，待 `060.05`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi040-03-delegation`（detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 `$WT4` 52 文件 overlay + Stage 5B 42 个新增/改动文件），保持 `$WT3`（38）、`$WT4`（52）、主仓业务目录、`9` 个 Stage 2–4 冻结文件及 Python `7` 条内部路由清单（`check_python_internal_route_inventory_unit.py`）SHA-256 零漂移，且 `check_migration_cleanup_guards.py` 禁止的 Go→Python 鉴权回退标记为 `0`。
- 合同与核心机制闭环：
  - 双边密钥隔离与严格 JWS 契约：`INTERNAL_SERVICE_SECRET` 与 `ADMIN_SECRET_KEY` 强制分离（缺失或相等在 `INTERNAL_AUTH_ENFORCE=true` 下 fail-closed `503 INTERNAL_AUTH_UNAVAILABLE`）；Schemas A/B/C（`internal_delegation` / `internal_service` / `internal_verifier`）启用严格非布尔正整数校验、`now >= exp` 无时钟宽限拒绝、`scope_hash` + `route` + `method` + `X-Trace-Id` 绑定及 `system:` 命名空间隔离。
  - 全链路头/体清理与多 KB 一致窄化：Go `proxy/client.go`、`orchestrator_handlers.go`、`docqa_native.go`、`nl2cypher_native.go`、`documents_native.go`、`admin_qa_diagnostics_native.go`、`admin_jobs_native.go` 强制剥离客户 `Authorization`（含覆盖 `PYTHON_BACKEND_FORWARD_AUTH=true`）与伪造 `X-Go-*`/`x-auth-*`，重写窄化请求体 `kb_id`/`kb_ids` 并保留 `document_ids`，剥离冲突作用域 query 参数；Python `operator_id_from_headers` 仅取自已校验 `delegation.uid`，`vector/delete-doc` 强制 `resolve_request_scope` 与非空 `tenant_id`/`project_id`；`GET /api/docqa/health` 未鉴权时不再自签发 `system` 令牌（`401 MISSING_USER_CONTEXT`）。
  - 实时核验与双平面后台任务：`POST /api/v1/internal/delegation/verify` 挂载于 Go 网关（经 `VerifyUserDelegation` 单 `REPEATABLE READ READ ONLY` 事务重验用户状态、`auth_version`、exact `rbac_seed.go` 权限码及 KB 作用域）；`admin_jobs` 新增无索引 `requested_auth_version` 与 `execution_plane`（位于 `targets_hash` 之前，配 `--action migrate|rollback` 可逆脚本 `migrate_add_job_auth_version.py`），公开 HTTP 创建/重试强剥伪造键并成对写入 `(requested_by, requested_auth_version)`，`JobService.run_job` 与 `job_runtime.py` 在 `job_claim` 及 `pre_doc_graph`/`pre_graph_write`/`pre_projection_write` 执行点前实时复核并在撤权或宕机时 fail-closed 标记非可重试 `failed`（`AUTHORIZATION_REVOKED`）且绝不回退 `system`，`SYSTEM_GOVERNANCE_ENABLED=false` 阻断系统维护执行。
- 实测与三方证据（所有一次性 PG16 容器、Go/Python 进程及 `/tmp` 临时目录均已清零，0 密钥/JWT 泄漏）：
  - 合同与双轮编码前复核：[Stage 5 合同 V2](system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_20261122.md)（`f0fcf101...`，67/67 引用哈希校验通过）经 V1 [退修清单](system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_20261122.md)（`f6d0b0e5...`，`CHANGES_REQUIRED`）与 V2 [复核报告](system-redesign/prep08/GI_WO_040_03_INTERNAL_DELEGATION_CONTRACT_REVIEW_V2_20261122.md)（`9f7df37b...`，`ACCEPT_GI_WO_040_03_CONTRACT_FOR_STAGE5B_IMPLEMENTATION`）。
  - 作者交付 & 独立 QA & 非作者复核：Go `-race` 离线全套 `8/8` 包 `1088` 项通过（`15` env-gated PG 用例跳过、`0` 失败）；Python 委托/路由/worker 单元 `5/5`、迁移回滚冒烟 `10/10`、`Stage 5B` AST 隔离自检（`files=25 db_findings=0 real_findings=0 go_authz_no_py_authorize=PASS`）及 `run_unified_boundary_guards.py` `29/30`（唯一失败仍为主仓 `HEAD` 既有 `check_test_stack_{reindex,services}.py`）；前端 Node `v22.22.2` `11/11` + `5/5` + 双 `tsc --noEmit` 通过；一次性 PG16 完成迁移/CHECK `23514` 负向/回滚/再迁移及 `TestInternalDelegationL2RealPG` / `TestAuthVersionL2RealPG` `7/7` / `TestRetrievalModeL2RealPG` `2/2`；独立 QA `-race` Go 网关 ↔ `uvicorn` Python ↔ PG16 实时跨运行时对抗探针 `A1`..`A6` 全通（`0` `DATA RACE`）；非作者复核附注 `OBS-5D-01` 仅提示 `check_internal_delegation_unit.py` 某测试 stub 缺 `targets` 非致命日志，生产代码不受影响。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[Stage 5 交付](system-redesign/prep08/GI040_03_INTERNAL_DELEGATION_IMPLEMENTATION_DELIVERY.md) `8aa4b738...`，`MANIFEST.json` 63 项 `89414406...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[独立 QA](system-redesign/prep08/GI040_03_INTERNAL_DELEGATION_INDEPENDENT_QA.md) `PASS_BOUNDED_STAGE5_040_03_DELEGATION`，`acfdfe56...`，`QA_MANIFEST.json` 18 项 `e046e263...`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI040_03_INTERNAL_DELEGATION_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE5_040_03_DELEGATION`，`c87e938f...`）。
- 未验证与未关闭边界：`GI-WO-060.05`（`F-A02` 流式 SSE 中断）、`C-CAP` SLO 负载与分布式时钟、A4 已刷入底层 socket 字节不可撤回边界、真实外连 Neo4j/Milvus/LLM 服务、`TestP6*` 真实 PG 跑、`F-A04-04` 网络/mTLS 隔离、Stage 5 态浏览器 E2E、§7.3 生产闭合及 `C-AUTH`/`C-CAP` 正式签收 receipt 仍未验证 / NOT `CLOSED`；未执行 `git commit`/`push` 或合入主干。

## 2026-11-22 GI-WO-040.02 Stage 4 `auth_version` 同事务撤权与即时失效（隔离 worktree + 一次性 PG16 + 编译态网关有界通过，待 `040.03`/`060.05`/§7.3 证明）

- 隔离工作树与基线保护：新建独立分离 worktree `.claude/worktrees/antigravity-gi040-02-auth-version`（detached `HEAD 5291ecd81c22c1c639e126c4aee85dd0a83551aa` + 复制 Stage 2/3 38 文件 overlay + Stage 4B 21 个新增/改动文件），冻结 Stage 2/3 worktree `.claude/worktrees/antigravity-gi070-l2-l3`（38 项）、主仓源码、6 个冻结核心文件及 `admin_identity_contract_test.go` / `configs.go`（`buildConfigWhere`）SHA-256 全量零漂移。
- 合同与实现闭环：
  - Schema & 可逆迁移：`backend/admin/models.py` 为 `admin_users` 新增无二级索引 `auth_version BIGINT NOT NULL DEFAULT 1`；`backend/admin/migrate_add_auth_version.py` 支持 PG `chk_admin_users_auth_version_positive`（`CHECK (auth_version >= 1)`）与 SQLite 幂等迁移/回滚，配 `check_migrate_add_auth_version_rollback_unit.py` 并入 `run_migration_rollback_smoke.py`。
  - 同事务版本与反死锁锁序：`rbac_bindings.go`（`CreateRbacBinding` / `DeleteRbacBinding`）与 `users.go`（`UpdateUser`、`ToggleUserStatus`、`DeleteUser`、`ResetUserPassword`、批量状态/删/重密、自服务 `Logout`/`ChangePassword`/`UpdateProfile`）统一按 `admin_users` 升序 `id` `FOR UPDATE` 先锁后改、同事务 `auth_version + 1` 并记入 `admin_logs.details`；`UserItem.AuthVersion` 带 `json:"-"` 不改 `040.01` JSON golden。
  - 严格 JWT 与全链路生效：`admin_jwt.go` 使用 `UseNumber()` + 正整数解码（`sub`/`uid`/`av`/`exp`）；`config.Load()` 默认 `AUTH_VERSION_ENFORCE=true`；`CheckPermissionWithAuthVersion` / `AuthorizedKBIDsWithAuthVersion` / `AuthorizeGlobalConfigWithAuthVersion` 在单 `REPEATABLE READ READ ONLY` 事务校验（`retrieval/mode` 保留 V2 §5.2 `INVALID_TOKEN` + `WWW-Authenticate: Bearer`，其余受保护面返回 `401 TOKEN_REVOKED`，且 `RBACEnforceBusinessAPI=false` 不得软放行）。
- 实测与三方证据（所有一次性 PG16 容器与网关进程均已清零，0 密钥/JWT 泄漏）：
  - 合同与编码前复核：[Stage 4 合同](system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_VERTICAL_CONTRACT_20261122.md)（`96c0b02c...`）经 [合同审查](system-redesign/prep08/GI_WO_040_02_AUTH_VERSION_CONTRACT_REVIEW_20261122.md)（`5d81b136...`，`ACCEPT_GI_WO_040_02_CONTRACT_FOR_STAGE4B_IMPLEMENTATION`）。
  - 作者交付 & 独立 QA：Go `-race` 离线全套 `8/8` 包（QA `1081` 项通过、`14` env-gated PG 用例跳过、`0` 失败）；Python 回滚冒烟 `9/9` 通过（`MIGRATE_ADD_AUTH_VERSION_ROLLBACK_UNIT_OK`）；`run_unified_boundary_guards.py` `29/30` 通过，唯一失败 `CASE migration_cleanup` 为主仓 `HEAD` 既有 `check_test_stack_reindex.py` / `check_test_stack_services.py` 复现，本次 Stage 4B Python 文件 AST/隔离自检 `db_findings=0 real_findings=0`；前端 Node `v22.22.2` `11/11` + `5/5` + 双 tsconfig `--noEmit` 通过；一次性 `postgres:16-alpine` 完成 `OV-02` 迁移/约束/回滚/再迁移、`TestAuthVersionL2RealPG` `7/7`、`TestRetrievalModeL2RealPG` `2/2`；独立 QA `-race` 编译态 Go 网关对抗探针 `P1`..`P7`（含跨用户 `uid` 冒充、36 次 `"av"` 类型篡改、无 `"av"` 旧 token、`logout`/RBAC 撤权全链路失效、`threading.Barrier(24)` 并发锁序压测 `0` `40P01` 死锁与 `charlie.auth_version` `13 -> 37`）全通。
  - 角色与文件：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[Stage 4 交付](system-redesign/prep08/GI040_02_AUTH_VERSION_IMPLEMENTATION_DELIVERY.md) `960e1280...`，`MANIFEST.json` `96c11ef4...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[独立 QA](system-redesign/prep08/GI040_02_AUTH_VERSION_INDEPENDENT_QA.md) `PASS_BOUNDED_STAGE4_040_02_AUTH_VERSION`，`31b5598e...`，`QA_MANIFEST.json` 15 项 `dd308ba5...`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI040_02_AUTH_VERSION_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE4_040_02_AUTH_VERSION`，`6de93b53...`）。
- 未验证与未关闭边界：`GI-WO-040.03`（`N-040.03` 长期执行委托 / `T_auth` / Python 内部服务鉴权）、`GI-WO-060.05`（`F-A02` 流式生成撤权中断）、`F-A04-04`（Python 内部端口隔离）、Playwright 撤权 UI 联动、Neo4j/Milvus、§7.3 外部/生产闭合及 `C-AUTH`/`C-DATA` 正式签收 receipt 仍未验证 / NOT `CLOSED`；未执行 `git commit`/`push` 或合入主干。

## 2026-11-22 GI-WO-040.01 + GI-WO-070.01 Stage 3 无头浏览器 Playwright E2E 与真实 PG 审计闭环（隔离栈有界通过，待 §7.3 生产证明）

- 隔离运行环境：沿用 Stage 2 已验收 worktree `.claude/worktrees/antigravity-gi070-l2-l3`（业务源码 `0` 漂移，新增 `frontend/tests/e2e/playwright.gi070.config.ts` `f07f143b...` 与 `retrieval-mode-cas.spec.ts` `045e649b...`）；本地 Chromium 无头浏览器 + `serve-dist.mjs`（`VITE_API_BASE_URL=same-origin`）+ 新编 Go 网关（`127.0.0.1`、`NEO4J_URI=bolt://127.0.0.1:1`、`PYTHON_BACKEND_BASE_URL=http://127.0.0.1:1`，测试显式开启 `RETRIEVAL_MODE_READ_GATE_OPEN=true` / `RETRIEVAL_MODE_WRITE_GATE_OPEN=true` / `RBAC_AUTHZ_MODE=go_db` / `RBAC_ENFORCE_BUSINESS_API=true`）+ 一次性合成 `postgres:16-alpine`。
- 实跑结果（作者 `5.8s` `6/6` 与独立 QA `5.9s` `6/6` 双跑全通、`0` flaky/`0` skip，容器 `gi070-l3-pg-1f2b3268a416` 与 `gi070-qa-l3-pg-bd3d4e5ecefa` 及进程均已清理、0 密钥/JWT 泄漏）：
  - `E2E-01`..`E2E-04`：真实 `/admin/login`（`040.01`）→ `/admin/config?tab=1` 首载权威 `GET`（`v7 keyword`）与 R1 DOM/payload 隔离 → `重置更改` 隔离不发 `PUT` → `v7→v8` 显式 CAS 保存（`no-store`、32-hex trace 一致、无 `description`）→ 真实双写者并发 `409 VERSION_CONFLICT` 恢复保存（`v8→v9→v10` `vector`）。
  - `E2E-05`..`E2E-07`：`503 UNKNOWN_COMMIT`（单次 `page.route` PUT 拦截）后显式丢弃草稿弹窗保留待核实提示并重读权威 `v10`；真实双标签页 Chromium `StorageEvent` 切号丢弃未保存草稿并重读新主体、跨标签页登出跳转 `/admin/login`；只读 PG 审计实查 `admin_configs` row `101` 为 `vector/v10/updated_by=7` 及 `admin_logs` 恰 `3` 条（`7→8`、`8→9`、`9→10`）严格 4 键 `details` 成功审计。
- 角色与证据：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`（[Stage 3 交付](system-redesign/prep08/GI070_L3_BROWSER_E2E_DELIVERY.md) `eae91abf...`，`MANIFEST.json` 15 项 `ae62420d...`）；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`（[独立 QA](system-redesign/prep08/GI070_L3_BROWSER_E2E_INDEPENDENT_QA.md) `PASS_BOUNDED_STAGE3_L3_BROWSER_E2E`，`174a81f1...`，`QA_MANIFEST.json` 14 项 `f2ea8ac8...`）；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`（[非作者复核](system-redesign/prep08/GI070_L3_BROWSER_E2E_INDEPENDENT_REVIEW.md) `ACCEPT_BOUNDED_STAGE3_L3_BROWSER_E2E`，`178fbff5...`）。
- 未验证与未关闭边界：`E2E-05` 使用单次 `page.route` 拦截；Neo4j、Milvus、Python 运行态、§7.3 外部 C-AUTH/C-API/C-DATA/C-OPS 生产闭合证据（默认 `RETRIEVAL_MODE_*_GATE_OPEN=false`）、主干合并及 `git commit`/`push` 均未执行 / NOT `CLOSED`。

## 2026-11-22 GI-WO-070.01 Stage 2 Go L2 HTTP+PG 接线与前端 L3 集成（隔离 worktree + 一次性专用 PG 有界通过，待浏览器 E2E 与 §7.3 生产证明）

- 独立实现 worktree：`.claude/worktrees/antigravity-gi070-l2-l3`（detached `5291ecd81c22c1c639e126c4aee85dd0a83551aa`，叠加已验 `040.01` + `070.01` 基线并保持 `config_offline_reader.go` `04b51a8e...`、`config_authz_facts.go` `298f6c85...`、`retrieval_mode_cas.go` `0b692e62...`、`retrieval_mode_input.go` `22cd9dbe...`、`client_test.go` `db8a5bca...` 与 `identity-client-offline.test.cjs` `98b0deb3...` 原封不动；主仓业务源码及 6 个既有 `agent-*` worktree 未改）。
- 角色与交付：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`；作者/Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`；独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`；非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`。首轮审查发现 `BLOCKER-R2-01`（点段/双斜杠变体路径绕过 `RetrievalModeTraceGuard` 致 `301` 回显 `X-Trace-Id`）并返回 `CHANGES_REQUIRED`（`d45cdfee...`）；第 1 轮修复通过 `path.Clean` 封堵并对齐 `configs.go` `LOWER(BTRIM(...))` 排除谓词后重新冻结。
- 隔离测试与构建（全部在修复后最终源码重跑）：
  - Go `-race` 全量测试：`324` 顶层 / `1055` 含子测试 `PASS`、`0` 失败、`13` 跳过（含 `TestRetrievalModeL2RealPG` 未设 DSN 时跳过）；
  - 前端（Node `v22.22.2`）：`identity-client-offline.test.cjs` `11/11` `PASS`、`retrieval-mode-cas-offline.test.cjs` `5/5` `PASS`、`qa-frontend-probes.test.cjs` `3/3` `PASS`、`tsc --noEmit` + `vite build` `exit 0`。
- 一次性专用 PG L2 取证：作者（容器 `gi070-l2-pg-36aeac9287e4`）与独立 QA（容器 `gi070-qa-pg-65739f1c6e87`）均独立实跑 `TestRetrievalModeL2RealPG` `2/2` `PASS`（含事务内 PG catalog/RLS/NOT-NULL 校验 `verifyPGAuthzCatalogInTx`、RLS 破坏关门 `503`、并发 HTTP CAS 竞态、R1 跨页与大小写/空白排除、R2 服务端 trace 入库、H05 batch 拦截），QA 另增 17 项 Go/PG 负向探针全通；容器清理与宿主机 `0` 残留均已核验。
- 默认关门与证据索引：`config/config.go` 新增 `RetrievalModeReadGateOpen` / `RetrievalModeWriteGateOpen`（环境变量 `RETRIEVAL_MODE_READ_GATE_OPEN` / `RETRIEVAL_MODE_WRITE_GATE_OPEN` 默认均为 `false` fail-closed）。详见 [Stage 2 交付](system-redesign/prep08/GI070_L2_L3_IMPLEMENTATION_DELIVERY.md)（SHA-256 `36eb09cf...`、`MANIFEST.json` 49 项 `59afc48d...`）、[独立 QA](system-redesign/prep08/GI070_L2_L3_INDEPENDENT_QA.md)（`PASS_BOUNDED_STAGE2_L2_L3_OFFLINE_AND_DISPOSABLE_PG`，`28677e38...`、`QA_MANIFEST.json` 23 项 `0fdf803f...`）及 [非作者复核](system-redesign/prep08/GI070_L2_L3_INDEPENDENT_REVIEW.md)（`ACCEPT_BOUNDED_STAGE2_L2_L3_FOR_NEXT_STAGE`，`8a339ec9...`）。
- 未验证与未关闭边界：真实浏览器 Playwright E2E 与跨标签页 `storage` 时序、Neo4j、Milvus、Python 运行态、§7.3 外部 C-AUTH/C-API/C-DATA/C-OPS 生产闭合证据、主干集成与 `git commit`/`push` 均未执行 / NOT `CLOSED`。

## 2026-11-22 V14 固定对象集合四场 L1 专用 PG 受控执行通过（Antigravity 接管，有界 L1 取证）

- 接管记录：[Antigravity 接管记录](system-redesign/prep08/CHIEF_ENGINEER_TAKEOVER_20261122_ANTIGRAVITY.md)（SHA-256 `275324443070b2be41f02638b8e71f5cc4db69110d6285946789aa2b7aa539be`）；真实四方独立会话绑定：总工程师 `antigravity:c6ab8d1d-0141-49d7-a3f2-3eac23b6a263`、非作者 Reviewer `antigravity:42a8b6b6-e5d2-40a5-8109-9e782dcbaaf5`、受控执行 Operator `antigravity:d87734f5-a228-4242-be8d-6939558b48fa`、独立 QA `antigravity:fcedd2b9-4b44-4afb-859a-457efa82ee5e`。
- 执行前接管侧车 `GI070_L1_V14_ANTIGRAVITY_TAKEOVER_SIDECAR_20261122.json`（`ad70819f3f44b24a339760b80d3cdfb61c6fb56d5baf5b8cd36f997fc3442c4e`）与任务单 `V14_ANTIGRAVITY_CONTROLLED_EXECUTION_TASK.md`（`b3bf8984a12bdae80a9448833ff996a87d027466308367473aaa3b8c6163213e`）获 [接管独立复核](system-redesign/prep08/V14_ANTIGRAVITY_TAKEOVER_INDEPENDENT_REVIEW.md)（`815274b1134293c61348ec3309a84be62f968991654e120e441555c64a036363`）`ACCEPT_BOUNDED_V14_ANTIGRAVITY_TAKEOVER_FOR_EXECUTE_ONCE` 后打开 `EXECUTE_ONCE`。
- 绑定冻结 V14 批准 `GI070_L1_V14_CONTROLLED_EXECUTION_ADMISSION_20261122.json`（`5efb250887f5124be900f7a849d116bbdd339879f5db788bc6d0c49787377351`）与 Suite `suite-READY-CANDIDATE.json`（`cc2490e0273c6a2ae4f15a1ad8f9aec28a317f14719c994f0195cd25eedff867`）单次执行（无重试），`runner.py` 实测 `exit 0`；16/16 执行前与执行后 Docker 资源 absence 检查均 `exit 0` 空输出。
- 4 场专用合成 PostgreSQL 测试（`case-1` `normal/1/A`、`case-2` `normal/2/B`、`case-3` `u01/1/A`、`case-4` `u02/1/A`）全部到达 `CLEANED`（`cleanup_errors: []`，`T=0`/`O=0`，`P_SETUP` known-backend `count=0`，11 个固定 `public` 对象 `baseline == final`、`secret-cleanup.json` 已移除私有文件）。
- 证据链核验：[执行结果](system-redesign/prep08/V14_CONTROLLED_EXECUTION_RESULT.md)（`c83e4b05f22947ee0bef617a4983a4e1fc88401fe8bdd023d00d234aca453c0b`）与 `MANIFEST.json`（`141` 项，SHA-256 `2769f4e780709a188c729f52b9f3a79538855fec44cc1a4e7c835edef20ea169`）经 [独立 QA](system-redesign/prep08/V14_CONTROLLED_EXECUTION_INDEPENDENT_QA.md)（`PASS_BOUNDED_FOUR_CASE_L1_SYNTHETIC_PG`，SHA-256 `3dad4cecd241df00ab41b54f2c11c4aedafea0e82329673f8888daae7005ece5`，`QA_MANIFEST.json` 6 项 `316f2a7aafba4dcd92dae26eb124945a5bafcd10d3f8279ec0e1f2a3101d2481`）与 [非作者复核](system-redesign/prep08/V14_CONTROLLED_EXECUTION_INDEPENDENT_REVIEW.md)（`ACCEPT_BOUNDED_V14_FOUR_CASE_L1_PG_EVIDENCE`，SHA-256 `e693e416c566d82a33dbc8d39fa9175bf1a9dca756a94566a09b9ffe034830e8`）通过；原 V12/V13 失败产物与冻结文件未修改。
- 明确边界：仅完成**专用合成 PG-only L1 并发/CAS/UNKNOWN_COMMIT adapter 取证**；`admin_config_native.go` / `configs.go` HTTP+PG L2 接线、`ConfigPage.tsx` L3 UI 集成、Neo4j/Milvus、B01–B08 整包完成及生产闭环仍未验证 / NOT `CLOSED`；未执行 `git commit`/`push` 或触碰共享 dev。

## 2026-11-22 V13 实际重跑与 V14 对象合同整改（进行中）

- 用户报告平台放行/更换账号后，原operator恢复原范围准备，未再收到拒绝。V13新绑定及准确批准/sidecar获独立QA/reviewer接受后单次真实执行 exit1：T/O实际wait均0，首normal/A在观察产物归档 `OBJECT_PRIVATE` 失败，后三场NOT_RUN，原批准不重用。
- 原O三帧initial/stage/final已取回，确认固定fixture的合法索引 `uq_admin_config_category_key` 被Python对象规则错拒。实际事件/最终帧、退出码均有证据；这不等完整四场L1通过。[V13独立复核](system-redesign/prep08/V13_CONTROLLED_EXECUTION_INDEPENDENT_REVIEW.md)核执行33/33及清理13/13对象；T/O/P/N按准确ID清理，原始absence输出已保留，原失败state不改。
- V14首修复独立QA116项通过，但同一reviewer新增四项全三帧一致污染反例全部错误接受：缺失、重复、额外对象、错kind。现状态[REQUEST_CHANGES](system-redesign/prep08/V14_OBJECT_CONTRACT_REPAIR_INDEPENDENT_REVIEW.md)，不以旧PASS核销。已退原作者新revision精确固定11对象/name-kind/完整性/唯一性，原QA及reviewer继续独立复验，尚无新真实执行批准。
- 总工程师 `/root` 继续实际调度；不受影响的准备队列已盘点，不自行标业务READY。不commit/push、共享dev、外部计费或生产动作。Neo4j/Milvus/HTTP/UI/生产未验收。

## 2026-11-22 当前会话 V12 受控执行与修复（进行中）

- 当前协调 `/root`、执行/修复作者 `/root/v12_operator_takeover`、独立 QA `/root/v12_independent_qa`、非作者 reviewer `/root/v12_takeover_review` 已实际绑定；文件派单完成通信恢复，历史实例不冒签。准确批准与 sidecar 获非作者复核后执行一次 V12，runner exit1，首 normal/A 在 `ACTOR_OS_EXIT` 失败，后三场 NOT_RUN；原批准不重用。
- 原始证据 28/28 摘要由独立 QA/reviewer 核对。T/O 实际 PG identity、ACL、route 已有产物；取回原 O initial/winner_committed 两帧显示目标 v7/keyword→v8/hybrid 与匹配 audit901，缺 final/完整事件，L1 未验收。详情见 [执行结果](system-redesign/prep08/V12_CONTROLLED_EXECUTION_RESULT.md)、[独立 QA](system-redesign/prep08/V12_EXECUTION_FAILURE_INDEPENDENT_QA.md)、[非作者复核](system-redesign/prep08/V12_CONTROLLED_EXECUTION_INDEPENDENT_REVIEW.md)。
- 现场按准确 ownership 停止/删除 T/O/P，再删除空 N，人工清理另记，原失败 state 不改。原 absence 输出未全部单独归档的边界保留，不能用历史 ledger exit 冒完整字节级复核。[取证与清理](system-redesign/prep08/V12_TAKEOVER_FORENSICS_CLEANUP_RESULT.md)获独立有界接受。
- reviewer 确认 Go 测试 fixture 的 cancel/EOF 与 ctx cancellation 存在源码可证竞态；是否为此次唯一根因未证。现派新作者离线最小修复及安全退出/事件证据补强，冻结后需独立回归/复核、新 nonce/root/批准，不能放宽 exit0 或重试原运行。未 commit/push、未触共享 dev，Neo4j/Milvus/HTTP/UI/生产未验收。
- 后到修复已冻结，[独立离线 QA](system-redesign/prep08/V12_OFFLINE_REPAIR_INDEPENDENT_QA.md)实测 Go 165 叶/189 含父、Python109项均 exit0，旧V6 helper独立反例 exit1保留。该结论不覆盖真实PG重跑；[非作者修复复核](system-redesign/prep08/V12_OFFLINE_REPAIR_INDEPENDENT_REVIEW.md)已核110/110作者证据及195/195独立QA证据，有界接受离线修复。
- 新版运行绑定准备在执行者侧被自动安全检查拒绝，理由仅为“possible cybersecurity risk”，见 [阻塞记录](system-redesign/prep08/V13_RUNTIME_PREPARATION_TASK_BLOCKED.md)。未换实例/主会话重做该动作，未创建新真实执行批准或重跑；最终受控验收仍未完成。

##2026-11-22 新总工程师接续：单键CAS合同修订与开发隔离环境

- `retrieval/mode`纵向候选V1为20701 bytes / `b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b`。新独立QA `ae23cf539a777bbe9`给出REQUEST_CHANGES：全页reset/在飞编辑隔离、成功回执与请求关联校验、Content-Type精确分支。V1与原发现保留，新作者 `a123495c6a8d4ceb0`已接V2修订；非作者reviewer `a89cc828af8aa0212`亦返回REQUEST_CHANGES：所有管理读取入口目标键安全投影、服务端trace信任转换及会话代次隔离；均已交V2作者修订，未核销，不放行实现。
- 用户最新明确要求将真实CAS数据库等开发环境纳入工程约束、不再逐次申请。新来源及有界配套解释见[持续授权](system-redesign/prep08/AUTHORIZATION_AND_DISPATCH.md)2026-11-22节；非作者 `afb7a73e169c886dc`对解释范围和历史标题作限定复核，无上述范围内实质阻断，不冒称用户身份认证或环境验收。只覆盖新建独占合成资源、loopback、限资源和准确清理；不授权共享dev/凭据、外部计费、发布或commit/push，业务准入仍独立。
- 环境作者 `a984c685e81ea8ab8`已交专用PG-only runner：实际PG16.16健康只读探针exit0，五次尝试原始失败/成功与准确容器清理记录保留；协调方核交付清单12/12 SHA一致exit0。非作者环境审查尚未返回，这不是CAS业务PASS。合同V2已交34118 bytes / `847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79`，原QA与reviewer均设计级有限接受并核销其对应设计发现，专项owner有限采用（不签生产证明）。正式API窄追加至82781 bytes / `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab`，旧75901前缀不变，原reviewer接受准确追加；协调方已核摘要/前缀exit0。L0范围已由非作者接受、承载亦获原QA定点接受，协调方已激活仅未接线Go解析/raw分类/安全DTO/sql adapter离线切片，开发实例 `a901819fbf4349c6a`在独立detached worktree核准确base5291ecd后实施，稳定接口已交独立QA；已交四新增文件冻结候选，生产源hash见实际派单记录；协调方核归档4/4大小/hash一致exit0，作者两个包编译及目标自测6顶层+39子=45 PASS记录，-race目标重跑均exit0（非全包测试），原reviewer静态有限接受准确代码；独立QA在两源最小stdlib快照最终98叶/102含父PASS、exit0，协调方核20/20归档摘要及日志计数一致exit0。原reviewer要求并已核销19叶补证，准确合并117叶/124含父PASS、exit0，协调方核增量15/15清单与日志一致exit0。协调方已接受准确L0本地离线切片，见[有界接受](system-redesign/prep08/GI070_CAS_L0_BOUNDED_ACCEPTANCE_20261122.md)，口径另交非作者核；不是完整包独立集成或正式F-U01-03通过，不继承作者PASS。固定L1 runner设计组合已获原QA/reviewer有限接受，环境作者仅获Python控制器离线实现，不启真实业务；Go binary/DDL绑定提案已由原QA/reviewer设计级接受，协调方仅激活测试层离线实现，源码仍待冻结。Python首版离线核心独立QA实际12顶层9通过/3失败、exit1，原reviewer确认重命名误CLEANED和DTO超域失败均有合同依据；后续Python各版已修事件阶段/Pipe联动、inspect不确定性和结果域，原QA继而复现并推动修复终态pipe竞态与ACL重复漏项；V4 ACL独立25顶层/35变异子场景通过，仍为局部证据。V5容器env隔离独立3顶层通过；GoA1V3独立31叶/普通包组合181叶通过，原reviewer分范围接受。网络A1已显式采用可信固定binary+PG白名单/拓扑路由的有限模型，保留HOST_PATH_UNPROVEN，不按旧强gate暗记PASS。PythonV6固定执行准入入口及GoV4文件证据窄补正在独立验证/实施，其后V8修认证字节/完整构建，V9修实际Go审计details序列化，原QA与reviewer均按准确组合闭合静态与离线问题；实际UID70/GID70及只读runtime bundle已准备。协调方外部hash-pinned准入后唯一真实四session命令首轮exit1，prepare_binary docker cp失败，详细daemon stderr未持久捕获，不推断根因。PG准备达到readiness但fixture/actor/O业务未启动，后3session NOT_RUN；原finalize保留P/T/O/N，由主会话核准确身份后委托环境作者按T/O→P→N精确清理，精确清理已完成，cleanup记录 `aa6fb4864052fa600637e1e42c83faea828e53df47841eb4ea94d0005d566454`经协调核一致；原QA和非作者reviewer均接受业务前失败分类及准确ID清场，33步含T/O/P停止删除、空N删除/not-found及本run卷空，原保留state不覆盖。T/O退出137非业务正常，哨兵未创建不记PASS，run.json2现场拼接瑕疵明确限制。单次无网络copy微预检实际复现readonly-rootfs guard拒绝，copy exit1；准确资源已stop/rm，原not-found大小写断言误报保留，后补完整ID不存在及本run卷空证据。独立QA已接受微复现兼容性失败与清场，明确不回填原suite缺失stderr。原作者正实施新固定exec-stdin文件交付，不降readonly/caps；未接受新transport或重跑suite。旧失败保留，无CAS用例通过或L1业务验收。其后V10 exec-stdin精确shell及真实none-net两目标微验证获原QA/reviewer有界接受，新外部批准仅绑定V10四新session。唯一实际资源尝试exit1，已过交付/selfcheck/fixture/ACL，T PG-only network-probe失败，无安全错误阶段明细不猜根因；actor/O业务通道未开、CAS0、后3NOT_RUN。两次argparse exit2无资源动作单列。fixture已创建，主会话已委托本任务固定只读目标/audit/哨兵/事务取证后精确清理，结果待交；失败后精确清理已获独立QA/reviewer有界接受；数据库SQL stdin未绑定的历史证据限制保留，不将other_clients输出扩为全库终态证明。Go测试V5及PythonV11固定安全诊断已实现并获静态有限接受，仅{protocol,phase,error}白名单，无原PG错误/秘密；当前独立QA正核实际Go emitter字节与H联合消费。V11实际28源/build/binary/UID及四新nonce候选已在允许worktree交付，随后原QA完成Go独立63叶及实际Go emitter→H联合离线验证，原reviewer核93/93 QA对象、45/45 runtime后有限接受。原环境作者因API轮次上限停止，接续operator `ac55883b287504c82`另行具名，旧author仅冻结产物/ownership命名空间。V11新READY四nonce绑定已核17引用一致，主会话创建新批准摘要 `f02e5688a76a8c228b269d520bc24183dae2b2112710ca7a215c28498da48a7f`及operator sidecar，已派一次受控诊断执行，失败不自动重试。实际结果待返回，不预报根因或业务通过。不是整单READY。环境runner独立review要求修create响应丢失清理、ownership/policy分离及旧源码不可重建边界，已退原作者，后续PG使用前须核销，不阻塞无环境L0准备。当前CAS业务测试未运行、生产未验收；新环境工作不借用已结束reader PG授权。详见[实际派单记录](system-redesign/prep08/GI070_SINGLE_KEY_CAS_SESSION_DISPATCH_20261122.md)。

##2026-11-22 GI-WO-070.01 专用PG取证（已执行范围接受，非整单验收）

- 用户另行授权一次性本机专用PG，实际PostgreSQL16.16/UTF8，独立容器、volume、DB及受限测试角色，仅loopback，无下载或共享dev。冻结reader `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`及core摘要未变。
- 原独立QA首轮41叶通过/1跳过、exit0；针对原reviewer三项缺口仅重跑PG01/05/07/09/10，21叶通过、exit0，不累计为净新增覆盖。记录真实RR同PID/Tx快照、锁等待取消与恢复、metadata/时间值、约束/权限/RLS反例；最终52个schema/260张合成表，730项catalog检查无差异。原始与事后重建/后取探针明确分层。
- 原reviewer `a9dd2eb602a2ff249` 已实际关闭DDL/参数转录、catalog核销及时间metadata三项补证缺口，仅接受已执行范围。PG15真实Commit错误/未知仍BLOCKED / NOT_RUN，未测unsafe依赖组合单列；没有生产proof、配置接线或CAS验收。
- [真实PG本地证据](system-redesign/prep08/gi070-dedicated-pg-evidence-20261122/ARCHIVE_SUMMARY.json)共182件，清单摘要`bd7088926d0a08c348e7fd747f234cffc75aafd8e693a9a4df4db5e2713f7f50`，协调方核181/181大小/hash一致、exit0。未Git版本化，不含秘密或连接描述。
- 环境责任实例 `aa04dac6225e6cbb4` 已按准确ID优雅停止并移除专用容器和唯一volume，原loopback端口拒绝连接；逐一删除6份本次生成秘密文件。清理脚本exit0，记录摘要`f8bed5114c1d1f8feac34eb2dada2f771975008a7c15a929564aff56688c713a`，后续独立归档不改旧包。未prune、未触碰其它资源、未commit/push或部署。正式070及生产仍未验收。

##2026-11-21 GI-WO-070.01 reader（有界实施，修后独立QA已复验）

- 已按准确reader V1/V2、独立15组矩阵及C-API实际窄追加完成[reader实施准入](system-redesign/prep08/GI_WO_070_01_BOUNDED_OFFLINE_READER_ADMISSION_20261121.md)，不继承纯核心准入。当前API75901 bytes / `fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df`，旧正文前缀不改。
- 作者`aa7e288a86fb528c1`已完成无接线database/sql reader；原reviewer发现合法不可比较Context触发panic，独立QA实际复现原版108叶107通过/1失败、exit1，失败不删除。原作者修后reader摘要`04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`；开发者race运行18顶层/201子测试通过、exit0，原reviewer已定点核销代码问题，原独立QA修后实际135叶通过、exit0（原冻结108＋补充17＋本地pgx codec10），旧107/1失败保留。codec与database/sql全流程证据分层；原reviewer已实际核修后QA断言和执行结果，建议有限接受该准确reader作为有界离线候选，无必须补测的关键缺口，不以作者PASS代替。证据归档`gi070-offline-reader-evidence-20261121/`共45件，清单摘要`d0d8b0d2a972ba7c0388cd3f5f7a0739a5c29de9492fdc3f43f0ac95485b5a82`；协调方核44/44大小及摘要一致、exit0。归档中review待返回为冻结历史，原件不覆盖；本条登记后到实际结论。
- 所有调用只经过离线scripted driver；metadata、codec、只读RR选项和Commit nil观察不构成真实PG/schema/事务或生产proof。真实DB/网络/端口/配置接线/CAS仍排除，正式case及生产未验收。未commit/push，未触碰共享dev。

##2026-11-21 GI-WO-070.01纯分类核心（有界离线候选，未集成）

- 准入仅覆盖无接线、无数据库的包内纯facts分类，见 [有界准入](system-redesign/prep08/GI_WO_070_01_BOUNDED_OFFLINE_CORE_ADMISSION_20261121.md)。实际C-AUTH/C-DATA owner、C-API承载owner及原独立QA/reviewer已分别完成准确版本窄采用、正式追加及实际差异复核；不等于全配置合同或正式070 READY。
- 作者 `ada8c104352e8ccbf` 在准确base `5291ecd81c22c1c639e126c4aee85dd0a83551aa` 的独立worktree仅新增`config_authz_facts.go`及同包测试。产品摘要`298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`。开发者精确文件切片289叶通过、exit0；独立QA `ae63e2744f3ab6437` 的独立文件切片201叶通过、exit0，其中191分类、10测试内相位模型。两套数量不相加为唯一用例数，不宣称全矩阵组合穷举。
- 非作者reviewer `a9dd2eb602a2ff249` 已核实际代码及独立断言/执行证据，建议有限接受，无需退修的关键缺口。记录、源码和日志已本地归档 [070离线证据](system-redesign/prep08/gi070-offline-core-evidence-20261121/EXECUTION_SUMMARY.json)，33件，协调方核摘要清单32/32一致。未Git版本化或不可变签发。
- 包级编译兼容已补齐：作者按工具支持的分步命令将8个既有缓存模块复制至独立cache，禁止下载；在`./internal/adminstore`包路径仅运行`^TestGI070OfflineCoreDeveloper$`，289叶通过、actual exit0。原reviewer已核实际记录及当前源码摘要，关闭包级编译兼容缺口。原空cache缺依赖exit1及命令语法历史保留；这不是全包测试通过，也不是独立QA重跑。生产adapter、可信proof、RR/COMMIT、配置路由/CAS/审计、真实PG及F-U01-03均未验收，测试内COMMIT模型不能证明真实事务。未commit/push、部署或触碰共享dev，生产未验收。

##2026-11-21 GI-WO-040.01 有界实施候选（未验收）

当前明确授权见 [有界实施准入](system-redesign/prep08/GI_WO_040_01_BOUNDED_IMPLEMENTATION_ADMISSION_20261121.md)：只允许040身份/API/UI切片的本地实现与隔离验证，不是全工单READY。以下2026-11-18“实施授权0/未实施”是当日历史状态，不再用作本切片当前状态；其它工单门禁不因此解除。

- Go作者实例 `adff27b124b345cde` 已形成二文件候选；独立QA `a9925c4b599d646af` 的临时源码快照内，独立测试3组/37子用例、开发者测试6组/52子用例均exit0；非作者reviewer `ac3ae2cbba0e69e61` 给出有界无新增可行动问题结论。该证据仅覆盖fake store、httptest与离线签发/DTO合同，不证明真实PG事务或完整Go/Python集成。
- 前端作者实例 `a1a3dcdbf57c142e3` 已形成十文件冻结候选；原静态QA `a4bb15c6913e58e08`、reviewer `ae9a101cfa3e1e848` 已对报告问题的准确修订作有界静态复核。早前build/typecheck/11项离线测试因工具校验器为NOT_RUN，见 [历史诊断](system-redesign/prep08/GI_WO_040_01_TOOL_VALIDATOR_DIAGNOSIS_20261121.md)。用户明确选择nvm安装的Node22.22.2后，原worktree直接调用该可执行文件获准，作者已实际完成TypeScript检查、Vite生产构建及11/11服务mock离线测试，均exit0；源码摘要未变。日志在`/tmp/gi040-frontend-validation-YFsfUb/`。这是隔离作者验证，不是独立QA、浏览器或生产验收；独立QA随后实际执行真实Axios拦截器及session测试14/14通过（含S09），独立本人DTO矩阵再增16/16通过，并独立复跑作者11/11通过，均exit0；证据分别归档于`gi040-offline-evidence-20261121`及`gi040-offline-evidence-increment-20261121`。另有Go作者精确选定9项既有httpserver回归9/9通过，非全包。均为隔离离线/内存或fake边界，不覆盖React页面/浏览器、真实API/PG或完整权限集成。
- 候选起点均为 `5291ecd81c22c1c639e126c4aee85dd0a83551aa`；未创建新提交、未push或纳入集成分支。双方作者已导出本地源码，协调方已核十二文件叠加交接；它不是完整可运行树。独立QA的14项拦截器/session测试及16项DTO矩阵已实际通过，S09修后亦实跑通过；此前NOT_RUN及静态核销仅为历史阶段，不代表当前运行状态。准确040＋070组合快照已完成所选离线回归并获限定接受，见[组合候选工程登记](system-redesign/prep08/GI040070_BOUNDED_COMBINED_CANDIDATE_DECISION_20261121.md)，不是Git集成、完整schema或正式整单验收。准确入口和边界见 [源码交接索引](system-redesign/prep08/GI_WO_040_01_SOURCE_HANDOFF_INDEX_20261121.md)。
-真实PG/Neo4j/Milvus及Go/Python运行态本轮未取证；完整F-API01-02保持BLOCKED_DECISION / NOT_RUN，生产未验收。不触碰共享dev、凭据或外部计费，不部署发布。S2 V12 HOLD/NO_CODE及C-CTX源冻结不变。

##2026-11-18 PREP-06后续开发前准备（进行中，未实施）

用户重申固定WeKnora版本同硬件/模型/语料/负载下可重复实测的容量/体验/质量目标，不以小团队或小内存为约束，不扩大B01–B08。新增 [PREP-07入口](system-redesign/prep07/STATUS.md)、[30单矩阵](system-redesign/prep07/30_ORDER_READINESS_MATRIX.md)、身份/API/配置提案、发布/撤权/生成/GC机制验证设计及容量/模型和统计补充。旧D1–D8候选入口已标覆盖关系。作者稿、独立QA、review和原作者退修分开登记，见[审查记录](system-redesign/prep07/REVIEW_RECORD.md)。当前部分文档有界复核、整体CHANGES_REQUIRED，不是技术批准。30 BLOCKED、0 READY、合同receipt/实施授权0；应用/隔离/容量/质量/模型/机制实验均NOT_RUN，真实PG/Neo4j/Milvus/Go/Python未取证、生产未验收。未启动服务、压测、模型调用、触碰共享dev、commit或push。新交接按准确版本另行取回核验，不继承旧包PASS。

## 2026-11-18 对标能力整合设计更新（未实施）

产品定位由用户确认：在现有 GraphInsight 上吸收腾讯 WeKnora 的功能、交互与工程经验，不完整复刻、不另建独立产品、不整体替换。身份/RBAC、Go 公开入口、Python 内部能力、任务体系和数据所有权优先复用；图谱构建、探索及实体关系证据必须保留，不能用向量替代。

[整合设计入口](system-redesign/INDEX.md) 已补现状/复用矩阵、唯一发布提交与 fencing、撤权全链路、生成失联终结、删除回收合同、合同 owner、容量与质量计划；17 个工作包细分为 51 个状态/失败窗口验收单元，当前范围适用 12 包/45 单元，B09/B10/B11 延期。任务正文与 DAG 由同一 JSON 生成，条件分支只作静态结构验证。

本条只登记设计文档修订，所有技术选型/合同仍待审、个人签收凭证为 0、业务实施准入为 0。未修改业务源码、执行应用/隔离测试、连接 Neo4j/Milvus/Go/Python 或触碰共享 dev；生产未验收，不改变下列历史阶段状态。实际检查与未验证边界见 [本轮交付记录](system-redesign/DESIGN_REVISION_ACCEPTANCE_2026-11-18.md)。

最近核实：2026-11-16。历史清单更新时间：2026-06-13。
当前范围的代码提交、测试入口、退出码与证据统一见 [测试环境整治验收记录](TEST_ENVIRONMENT_ACCEPTANCE_2026-11-16.md)。以下早期阶段勾选是历史基线，不能直接证明本次隔离栈、当前共享环境或对标功能已经验收；业务状态待研发确认，环境事实由运维核对，测试结论由测试开发确认。

本轮测试环境技术证据：`scripts/test-stack.sh --profile full --repeat 2` 在干净 HEAD `ed5de1cebdb0cbdf9146ab1f92a0dbb71f14944a`（实现 `36c8d72`）连续两轮 exit 0，各轮 E2E 8/0/0、真实 PG/Neo4j/Milvus 重索引通过且资源零残留。[批次证据](../artifacts/tests/full/20261116t035738-0d6f24-batch.json)。文档已同步；人工责任签认及生产验收仍待确认。
执行方式：按阶段推进，阶段内项目全部打勾后再进入下一阶段。

## 阶段 0：基线冻结与规范统一

- [x] 冻结当前 API 清单并生成接口基线文档。
- [x] 统一接口分层规则：`/api` 业务、`/api/v1/admin` 后台。
- [x] 统一错误码、响应格式、追踪字段（`trace_id`）。
- [x] 建立发布模板（变更说明、回滚说明、影响范围）。

## 阶段 1：身份与权限（企业入口）

- [x] 定义角色模型：`super_admin`、`project_admin`、`operator`、`viewer`。
- [x] 完成资源级权限：租户/项目/知识库三级授权。
- [x] 后台关键接口接入鉴权中间件。
- [x] 增加“权限变更审计日志”。
- [x] 完成权限回归测试（越权访问、最小权限、撤权生效）。

## 阶段 2：知识库管理（P0/P1）

- [x] 单文档删除（文件 + 图谱联动清理）。
- [x] 全量清空知识库（文件 + 图谱联动清理）。
- [x] 前端文档面板增加删除按钮与全量清空按钮。
- [x] 增加“软删除”与恢复窗口（P1）。
- [x] 增加 dry-run 删除预览（P1）。
- [x] 删除后自动回归校验（文档数、图节点数、关系数）。

## 阶段 3：任务中心（核心运营能力）

- [x] 建图任务异步化（创建任务、排队、执行、重试、取消）。
- [x] 建立任务状态机：`pending/running/succeeded/failed/cancelled`。
- [x] 后台任务面板：过滤、重试、失败原因、耗时统计。
- [x] 抽取日志与任务记录绑定（按 `job_id` 聚合）。
- [x] 失败任务自动重试策略（指数退避）。

## 阶段 4：问答中心与模型中心

- [x] 文档问答健康检查接口：`/api/docqa/health`。
- [x] 模型连通性测试（按模型与网关分组展示）。
- [x] 问答质量看板：命中率、引用率、失败率、延迟分布。
- [x] 问答链路追踪：问题 -> 检索片段 -> 模型响应。

## 阶段 5：监控与告警

- [x] 统一指标采集：API 错误率、建图成功率、问答可用率。
- [x] 日志分级与告警策略（error/warn 级别路由）。
- [x] 健康检查分层：系统、数据库、图数据库、模型网关。
- [x] 异常告警通道（邮件/IM Webhook）。
- [x] 建立 SLO 看板（P50/P95/P99）。

## 阶段 6：稳定性与交付质量

- [x] 后端关键路径自动化测试（上传、建图、删除、问答）。
- [x] 前端核心流程 E2E（上传->建图->问答->删除）稳定实跑通过。
- [x] 压测报告（建图并发、问答并发、查询并发）。
- [x] 生成运维手册（排障、回滚、应急流程）。
- [x] 生成上线验收清单并固化到 CI。

## 每阶段通用验收标准（DoD）

- [ ] 功能验收：需求闭环可演示。
- [ ] 回归验收：既有能力不回退。
- [ ] 观测验收：日志可追踪，异常可定位。
- [ ] 安全验收：权限覆盖、敏感数据脱敏。
- [ ] 文档验收：接口文档、变更记录、操作手册齐全。

## 建议迭代节奏（可直接执行）

1. 第 1-2 周：阶段 0 + 阶段 1
2. 第 3-4 周：阶段 2 + 阶段 3
3. 第 5-6 周：阶段 4 + 阶段 5
4. 第 7-8 周：阶段 6 + 全链路验收

## 当前优先级（下一步）

1. 在 CI 手动入口复跑完整 `release-acceptance`，确认新增数据库迁移回滚烟测与远端环境结果一致。
2. 基于发布基线继续扩展容量上限与 soak 测试。（2026-09-30 已跑通 release soak 3 轮并落档，遗留：并发
   4→8→16 递增 capacity 矩阵、带真实 embedding/LLM 配置的同口径复跑。）
3. 执行代码版本级回滚演练并写入发布记录。（2026-09-30 已实跑并落档，见"版本级回滚演练"一节；遗留项是
   把 soft 授权模式腿固化进 CI，并把回滚下限写入运维手册回滚章节。）
4. 继续推进高价值控制面细节 Go 原生化，但不再恢复 Python public business/admin surface。

## 最新联调记录（2026-09-30，Release Gate R1 项3/项4：回滚演练与 soak）

- [x] 演练口径：夹具只在当前版本用真实 HTTP API 建立一次（第二个 KB + 仅绑 `viewer@kb-b` 的低权限用户），
  探针断言在回滚前后完全不变，全程本地隔离栈（独立 Postgres + 一次性网关容器），未触碰生产、未 force push。
- [x] 版本身份链已做实：`git archive <sha>` 取提交态源树 → 容器内 `GOOS=linux CGO_ENABLED=0 go build` →
  宿主 `sha256sum` → `docker run` 一次性容器 → `docker top` 核对实际进程路径，避免"跑的不是那个版本"的伪证。
- [x] enforce（`RBAC_AUTHZ_MODE=go_db`）结果：`4f4f205` 15/15、`78b1f28` 15/15、`45db134` 15/15、
  `a053532` 6/15（9 条失败）；恢复态对常驻网关复探 15/15。
- [x] soft（`local_jwt_soft` + `RBAC_ENFORCE_BUSINESS_API=false`）结果：`4f4f205` 15/15、`78b1f28` 15/15、
  `45db134` 14/15（伪造 `x-auth-user-name` 未认证请求返回 200，即 `78b1f28` 关闭的旁路）、`a053532` 5/15。
- [x] 回滚下限判定：**代码级可回滚下限 = `78b1f28`**；`a053532`（pre-M4-R1 基线）与 `45db134` 均不可作为回滚目标。
  只跑 enforce 会误判 `45db134` 安全，必须 enforce + soft 双模式各一腿。
- [x] 迁移状态：11 表 schema 在 `a053532` 与 `4f4f205` 两个二进制间可直接互用，八条腿零 DDL、网关零 ERROR，
  即本段改造代码回滚与库表回滚解耦，无需 down-migration。
- [x] `a053532` 失败根因（源码级）：该版本 `go-backend` 中 `KB_SCOPE_REQUIRED|KB_CROSS_SCOPE|KB_ACCESS_DENIED`
  命中 0 条（`45db134`/`78b1f28` 各 34 条），且 Go 网关未注册 `/api/knowledge-bases`，
  回滚等于同时砍掉 KB 目录链路与全部作用域守卫。
- [x] 恢复动作核验：一次性容器 `docker ps -a --filter name=gi-drill-gw` 计数 0；常驻网关 `RestartCount=0`、
  Cmd 未变；仓库数据文件与临时 worktree 未被改写。
- [x] 完整记录见 [docs/ENTERPRISE_VERSION_ROLLBACK_DRILL_2026_09_30.md](ENTERPRISE_VERSION_ROLLBACK_DRILL_2026_09_30.md)。
- [x] soft 模式腿已固化成可重复执行器并接入 CI：`backend/tests/run_rollback_matrix.sh`（缺 enforce 或
  soft 任一腿即 `MATRIX_PREREQ_INVALID` 拒跑）+ `backend/tests/run_rollback_leg.sh`（单腿起停，
  非法授权环境变量与模式错配均 exit 2）+ `rollback-matrix` job（`workflow_dispatch`）。
  本地实跑 3 版本 × 2 模式：`legs=6 legs_passed=5 legs_failed=1`，唯一失败仍是
  `45db134/soft` 的 `forged_identity_header_rejected status=200`，同版本 enforce 腿 401（§10）。
  CI 首跑仍待 `workflow_dispatch`（本机 `gh` 未登录），不以本地结果冒充 CI 结果。
- [x] 回滚 state 文件保护：`run_rollback_drill.py` 拒绝仓库内路径、以 `0o600` 写入并回读校验，
  打印 `STATE_FILE_PROTECTED ... posix_enforced=`；`.gitignore` 兜底挡 `*drill_state*.json`。
  矩阵结束后复核容器 0 个、演练端口无监听、`git status` 无 state 残留。
- [x] soak/capacity 阈值与参数在执行前落档声明，执行后未回改：`preset=release`、`rounds=3`、
  `requests=20`、`concurrency=4`、`max_error_rate=0.0`（与发布验收同口径，不放宽）、
  `max_p95_ms=0`（沿用既有"0 即关闭"口径，本轮不新增延迟门禁）。
- [x] release soak 实跑全绿：360 请求（6 用例 × 20 × 3 轮）零失败，`SOAK_SUMMARY rounds=3 failed_rounds=0`，
  `route_owner_check=true`；表内数值逐个与 `summary.json` 复核一致。最慢一环是 `docqa-health`
  （p50 270-350ms，串到 Python 能力层），`docqa` 轮1 p95=310ms 后收敛到 85-90ms（热身效应）。
- [x] 已写明容量结论的边界：隔离栈未配置 embedding/LLM，`docqa` 返回 200 但检索为空（`citations=0`），
  故本轮 p95 不代表真实模型生成时延；`graph-build` 走"提交即取消"，只测任务受理路径。
  带模型的容量口径需在配置真实模型凭据的栈上另跑一轮且先声明阈值。
- [x] soak 运行器可跨平台复跑：`backend/tests/run_perf_soak.py` 不再硬依赖 `backend/.venv/bin/python`
  （缺失时回退当前解释器，可用 `--python`/`SOAK_PYTHON` 指定），子进程输出按 UTF-8 捕获。

## Release Gate R2 整改记录（2026-09-30，上级 6 项）

- [x] CI 敏感信息输出/上传整改：Playwright 在 CI 关闭 trace/video；scrub 覆盖
  `frontend/playwright-report`（HTML 报告会复制 trace，只清 `test-results` 原件无效）；新增
  `backend/tests/check_artifact_secrets.py` 作为上传前门禁，命中即 `clean=false` 且不发布产物；
  `release-acceptance` 不再整文件 `cat logs/dev/runtime.env`，只回显 `*_BASE_URL`，并由
  `check_dev_runtime_defaults.py` 断言该文件不得含其它键；两处失败消息不再回显带口令 DSN。
- [x] Python/Go RBAC 权限目录精确对账：`backend/tests/check_rbac_catalog_parity.py`（16 条检查，
  进统一边界守卫套件 `total=15 failed=0`）与 `go-backend/internal/adminstore/rbac_seed_parity_test.go`
  （4 个测试，反向读 Python 种子，缺源文件即 `t.Fatalf`）双向覆盖 `graph:admin` 只授 super_admin 且
  强制于 `/api/query`、预留 `kb:review/kb:manage/kb:publish` 注册但不授予不强制；两侧均做负向注入自证。
- [x] 无 LLM 口径收敛：回滚探针逐腿打印 `NOTE main_docqa_scope=link_smoke_only llm_configured=0`，
  所有 `docqa` 判据只声明为"检索/引用链路 smoke"，不宣称问答质量；回滚矩阵不产出性能判据。
- [x] 临时性能阈值落档：`docs/ENTERPRISE_PERF_SOAK_2026_09_30.md` §6 台账写明 CI `llm_disabled`
  档 `max_p95_ms=3000`、`llm_configured` 档 `20000` 均为临时值及其依据与复审触发；
  `max_error_rate=0.0` 长期不放宽；阈值均在执行前声明，未在结果出来后回改。
- [x] 新增限制记录：`go-backend` 含 Linux 专属调用（`syscall.Statfs`），`GOOS=windows` 编译失败，
  候选版本二进制必须在 Linux 构建；本地 Windows 以桩二进制验证执行器起停与前置校验 6 个用例。
- [ ] 遗留：CI `rollback-matrix` 与 `release-acceptance` 的 `workflow_dispatch` 首跑取证（受本机 `gh`
  未登录阻塞）；把回滚下限 `78b1f28` 写入 `ENTERPRISE_OPERATIONS_RUNBOOK.md` 回滚章节；
  配置真实 embedding/LLM 后按新声明口径复跑 soak 与 4→8→16 capacity 矩阵。
- [ ] 遗留：并发 4→8→16 的 capacity 递增矩阵，用于定位真实上限（当前只有并发 4 单点）。

## Release Gate R2 跟进（2026-10-01，任务 #31：secret scan 正样本自检与范围排除）

- [x] 开工前先测基线：用 HEAD 规则跑形状矩阵，11 条正样本 6 条 MISS（其中 1 条为探针 bcrypt
  样本自身长度缺陷），真实规则盲区 5 条——§9.10 记录的 3 条全部实测复现，另确认下划线后缀键
  （`SECRET_KEY=`）为同类变体、JSON 引号键（`{"password": "..."}`）为评审未记录的新盲区。
- [x] 规则层修复：键锚点去 `\b` 改"前缀段 + 凭据后缀白名单（`_key/_hash/_token/_value/_secret`）"，
  键后与值前各允许可选引号；值字符集放回 `;{}`；结构性/调用表达式误报改由值首段字面量表与
  「点分标识符紧跟左括号」判别承接。pass/fail 判据未变（仍 `findings=0` 放行），未放宽验收阈值。
- [x] 误报修复从"全局放宽字符集"改为"扫描范围"：新增 `DEFAULT_SHAPE_EXCLUDES`
  （playwright-report/、test-results/、node_modules/、dist/、build/、`*.min.js`、`*.min.css`、`*.map`），
  排除只关闭赋值形状一档，字面值与 jwt/dsn/bcrypt 照常扫；`--exclude` / `--no-default-excludes`
  可控，SUMMARY 增 `shape_scanned_files`/`shape_excluded_files`/`exclude_rules` 并逐次打印排除 NOTE。
- [x] 正样本自检套件 `backend/tests/check_artifact_secrets_selftest.py`：43 项断言全绿（初版 42 项，
  第 43 项是 §9.11.2 那次 CI 变红后补的步骤名回显守卫），逐样本单文件
  单进程；负向对照（把扫描器形状循环去势）→ `assertions=37 failed=14` 变红，sha256 逐字节还原后复绿，
  证明"门禁永远干净"这种失效无法躲过自检。
- [x] 接线与取证：`run_unified_boundary_guards.py` 新增 case `secret_scanner_selftest`
  （本地复跑 `SUMMARY total=16 failed=0`）；`ci.yml` `backend-scripts` py_compile 清单加入该文件；
  CI 实际扫描范围（playwright-report/test-results/artifacts/logs/dev）新旧均 `findings=0`。
- [x] 出口恢复后补证（2026-10-02）：github.com 仍只解析到被丢包的 `20.205.243.166`（4 次 ls-remote
  均 21s 超时），改走 GitHub 官方 SSH-over-443 入口 fast-forward push 9 笔——推送前远端
  `main=cae11831`（经 `merge-base --is-ancestor` 验证为首父），推送后远端 `main=c9433ef`
  与本地 HEAD 逐字节一致；未 force、未改 hosts、未关证书校验、未改 `remote.origin.url`。
  push 档 CI run#36937457198 结论 success，并以 `commits/c9433ef/check-suites` 独立复核 Actions
  = completed/success；CI 日志含 `SECRET_SCAN_SELFTEST_SUMMARY assertions=42 failed=0 result=pass`、
  `[OK] secret_scanner_selftest`、`SUMMARY total=16 failed=0`，与本地计数一致。详见报告 §9.11.1。
- [x] dispatch 实跑暴露并闭环一次**我自己引入的回归**（2026-10-02，报告 §9.11.2）：触发 run#36939737132
  （headSha=`0c18cb6`）取新 SUMMARY 取值，结果 step 16 报 `findings=7 result=fail`、产物被 withhold。
  根因是自检套件的**步骤名里写了样本凭据字面量**，而 release-acceptance 会把守卫 stdout 落成
  `artifacts/release-acceptance/acceptance-summary.log`——该路径在扫描范围内，于是门禁判红自己的夹具。
  修复按 TDD：先加第 43 条 `label_echo_guard`（旧标签下实测红 `assertions=43 failed=1`）→ 再把标签去
  凭据化（样本仍写临时文件喂扫描器，断言语义不变）→ 复跑 `43/0`、守卫 `16/0`、守卫 stdout 落盘复扫
  `findings=0`。复现取证：沙箱重跑旧自检并按 CI 参数扫其 stdout，7 条 `match_sha256`
  与该 run 逐条相同（口径为整段 `match.group(0)` 取哈希，见 check_artifact_secrets.py:184）。
- [x] dispatch 绿态取证（2026-10-02，报告 §9.11.2）：修复推送 `f41f4ef` 后重新触发 run#36942264746
  （`run_release_acceptance=true`）→ 结论 **success**，step 16
  `SECRET_SCAN_SUMMARY paths=4 files=6 shape_scanned_files=5 shape_excluded_files=1 exclude_rules=8
  credential_env_vars=2 allowed_fixtures=3 findings=0 result=pass`，同 job
  `assertions=43 failed=0`、`SUMMARY total=16 failed=0`。新 SUMMARY 三键的 CI 实跑取值至此闭合。
- [ ] 遗留（绿态运行新暴露，需授权后动 workflow）：step 16 打印
  `SECRET_SCAN_NOTE env_var_unset name=ADMIN_TOKEN`——该 step 请求三个 `--secret-env-var`，
  实际只有 2 个有值参与字面值比对，即"本轮注入 admin token 不得进产物"这条在该 step 上未真正生效。
  属 CI 凭据注入时机 / step 顺序问题，修复会改变 CI 判定面，未擅自改动。
  同口径的另一条未覆盖：CI 没有 `--no-default-excludes`（全量赋值形状）step，
  排除范围与赋值形状层的联合效果目前只在本地自检矩阵成立。

## 最新联调记录（2026-09-28，M4-R1 步骤 3：前端调用方迁移）

- [x] 后端新增业务面 KB 目录 `GET /api/knowledge-bases`（`knowledge_bases_business.go`）：仅认证 + `AuthorizedKBIDs(subject, "graph:read")` 计算集合，再由 `adminstore.ListAuthorizedKnowledgeBases` 按集合取 active KB 行；无授权→空集合，不放大。
- [x] `handlers.go` 已在 `registerNativeGraphRoutes` 旁挂载 `/api/knowledge-bases`；新增 `knowledge_bases_business_test.go` 覆盖 global/仅 project 集合/未认证/过期/授权服务不可用/空集合/405 七类用例，`go test ./...` 全绿（Docker golang:1.24.13-bookworm）。
- [x] 前端新增 `KnowledgeBaseSelector`（workspace TopBar）+ `kbService.ts` 目录拉取；`graphStore` 新增 `activeKbId`（持久化 + 切库重置视图）；`api` 拦截器为所有 `/api/*` 注入 `X-KB-ID`；`docQa.ts`/`graphService.ts` 在 body 显式携带 `kb_id`；DocQA/Cypher 无 `activeKbId` 时本地拦截不发请求。
- [x] E2E `business-docqa-flow.spec.ts` 已改为先进入 workspace 并选定一个测试 `kb_id`（浏览器注入 + request 上下文 `X-KB-ID`），确保带作用域发起。
- [x] 真实统一活栈验收通过（2026-09-29，M4 关闭）：`npm run e2e`（Playwright）5 passed / 3 skipped / PW_EXIT=0，业务全链路 upload→build→ask→trace→delete（3.8m）通过，3 个 skip 为需真实密码的 UI 登录用例；Go 套件（Docker golang:1.24.13-bookworm）`BUILD/VET/gofmt/TEST` 全 0，8 包全 ok；`run_unified_boundary_guards.py` total=14 failed=0；`check_m4r1_scope_guards_unit.py` passed=15 failed=0；活栈 `check_dual_kb_blackbox.py` passed=15 failed=0、`check_kb_scope_isolation.py` passed=54 failed=0；`check_migration_cleanup_guards.py` 通过（含新增 KB strict 静态回归守卫）。
- [x] 复跑前提（2026-09-29 复核确认全量复跑同计数，并记录三条前置条件）：① 管理库须存在至少一个 active KB，缺数据时先跑 `backend/scripts/seed_e2e_local_stack.py` 播种（KB 目录为空会导致业务 E2E 在 resolveTestKbId 直接失败）；② Go 网关与 Python 能力层（8001）必须同时在线——Go `/health` 中 `python_backend.connected=true` 仅代表代理客户端初始化成功、不探测上游，不能当作 Python 存活证据；Python worker 未起时 `build_graph` 任务会停留 pending 并使 E2E 超时；③ 3 个 skip 用例需要真实 admin 密码，token 注入用例已覆盖认证路径。另：Windows 检出为 CRLF（core.autocrlf），容器内 `gofmt -l` 会对全量 Go 文件伪报，以 LF 规范化检出为准（入库已由 `.gitattributes` 统一 LF）。
- [x] M4 结论口径更新：KB 作用域 strict 已正式启用（契约 §2.11 D4 满足：双 KB 黑盒全通过 + 全部调用方显式携带 kb_id 且缺 scope 负向测试在位）。代码中不存在 `KB_SCOPE_ENFORCE` 开关或 default KB 兜底，strict 为唯一形态，并由 `check_migration_cleanup_guards.py` 静态守卫防削弱。

## 最新联调记录（2026-06-08）

- [x] 修复 Go 统一响应信封细节：成功响应在 `data=nil` 时仍显式返回 `data: null`，前端统一解析不再因缺少 `data` 字段报错；已通过 `go test ./internal/httpserver ./internal/config` 回归。
- [x] 修复浏览器同源联调与 Node 侧 E2E 地址语义混用：业务 E2E 现明确区分 `VITE_API_BASE_URL=same-origin` 与 `ADMIN_BASE_URL` / `E2E_API_BASE_URL`。
- [x] 修复 Playwright 自定义 `E2E_BASE_URL` 时的前端启动端口错位，`http://localhost:1234` 浏览器 QA 端口已重新实跑通过。
- [x] 删除无引用的前端遗留管理服务 `frontend/src/services/adminApi.ts`，管理后台服务入口继续收敛到 `frontend/src/services/adminService.ts`。
- [x] Linux / Windows 前端 E2E 包装脚本与发布验收包装脚本已统一成“浏览器 `same-origin`、Node 侧 `ADMIN_BASE_URL` / `E2E_API_BASE_URL`”语义，避免再次混用。
- [x] 当日复验通过：`frontend npx tsc --noEmit -p tsconfig.json`、`frontend npm run build`、`backend/tests/run_unified_boundary_guards.py`、`backend/tests/run_backend_smoke_suite.py --include unified_mode --include go_orchestrated --include documents --include jobs_api --include reindex_obs --include qa_traces --include qa_cost_unit`、`frontend/tests/run_admin_e2e.sh`、`backend/tests/run_release_acceptance.sh --skip-boundary-guards --skip-backend-smoke --skip-perf-probe`、`backend/tests/run_release_acceptance.sh --skip-perf-probe`；结果分别为 `2 passed, 1 skipped` 与两次 `ACCEPTANCE_SUMMARY failures=0`。

## 最新联调记录（2026-06-09）

- [x] 补齐第一条可实跑的数据库迁移回滚链：`backend/admin/migrate_job_worker_lease.py` 现已支持 `--dry-run` 与 `--action rollback`。
- [x] 新增隔离 SQLite 单测 `backend/tests/check_migrate_job_worker_lease_rollback_unit.py`，覆盖 `dry-run -> migrate -> rollback dry-run -> rollback -> rollback 再执行一次`，结果 `MIGRATE_JOB_WORKER_LEASE_ROLLBACK_UNIT_OK`。
- [x] 第二批数据库迁移回滚链已补齐：`backend/admin/migrate_admin_log_audit_fields.py`、`backend/admin/migrate_add_login_count.py`、`backend/admin/migrate_add_is_encrypted.py` 现已支持 `--dry-run` 与 `--action rollback`。
- [x] 第二批隔离 SQLite 单测已通过：`backend/tests/check_migrate_admin_log_audit_fields_rollback_unit.py`、`backend/tests/check_migrate_add_login_count_rollback_unit.py`、`backend/tests/check_migrate_add_is_encrypted_rollback_unit.py`，结果分别为 `MIGRATE_ADMIN_LOG_AUDIT_FIELDS_ROLLBACK_UNIT_OK`、`MIGRATE_ADD_LOGIN_COUNT_ROLLBACK_UNIT_OK`、`MIGRATE_ADD_IS_ENCRYPTED_ROLLBACK_UNIT_OK`。
- [x] 配置级回滚演练再次实跑通过：`backend/tests/run_config_rollback_drill.py` 输出 `ROLLBACK_DRILL_SUMMARY result=pass`，并生成 `artifacts/rollback-drill/config-rollback-2026-06-09-final/summary.json`。
- [x] 完整发布验收再次实跑通过：`backend/tests/run_release_acceptance.sh --fail-fast` 输出 `ACCEPTANCE_SUMMARY failures=0`；期间发现前端业务 E2E 首页入口断言过于脆弱，已在 `frontend/tests/e2e/business-docqa-flow.spec.ts` 修正并重跑通过。

## 最新联调记录（2026-06-10）

- [x] 第三批数据库迁移回滚链已补齐：`backend/admin/migrate_rbac_core.py`、`backend/admin/migrate_jobs_table.py`、`backend/admin/migrate_qa_traces_table.py` 现已支持 `--dry-run` 与 `--action rollback`。
- [x] 第三批隔离 SQLite 单测已补齐：`backend/tests/check_migrate_rbac_core_rollback_unit.py`、`backend/tests/check_migrate_jobs_table_rollback_unit.py`、`backend/tests/check_migrate_qa_traces_table_rollback_unit.py`。
- [x] 数据库迁移回滚统一烟测入口已新增：`backend/tests/run_migration_rollback_smoke.py` 会串行执行当前 7 条迁移回滚单测。
- [x] 发布验收入口已挂接迁移回滚烟测：`backend/tests/run_release_acceptance.sh` 与 `backend/tests/run_release_acceptance.ps1` 默认会执行 `migration-rollback-smoke` 步骤，避免发布前只测在线链路、不测迁移可回退性。

## 最新联调记录（2026-06-13）

- [x] CI 后端边界编译清单已同步当前真实 Python internal capability 文件，移除已退役 `documents` / `graph_build` 路由文件引用。
- [x] Python internal `nl2cypher` 边界守卫已调整为环境无关契约测试，不再要求本机必须配置 AI API Key 才能通过统一边界守卫。
- [x] 新增 [docs/BACKEND_BOUNDARY_FINAL.md](BACKEND_BOUNDARY_FINAL.md)，冻结当前 Go 默认外部入口、Python internal capability、退役 Python public surface、本地 Docker PG 与验收守卫。
- [x] 运维手册与发布前 smoke 清单已更新到当前运行口径：端口可回退，真实地址读 `logs/dev/runtime.env`，本地管理库默认 Docker PostgreSQL。
- [x] 本轮复验通过：`backend/tests/run_unified_boundary_guards.py` 输出 `SUMMARY total=12 failed=0`；`go test ./internal/httpserver ./internal/config` 通过；`frontend npm run build` 通过；`frontend/tests/e2e/admin-core.spec.ts` 输出 `4 passed`。

## 最新联调记录（2026-06-06）

- [x] `scripts/dev-backend.sh` 默认 unified 运行态复核通过：`logs/dev/backend.env` 写入 `RBAC_AUTHZ_MODE=go_db`，且不再写入任何 Python public compat 开关。
- [x] 修复 unified 启动链路中的管理库配置漂移：`scripts/dev-backend.sh` 现在会为 `logs/dev/backend.env` 及 Python/Go 进程显式注入 `ADMIN_DATABASE_URL`，避免 Python worker 回退到占位默认库并导致任务长期停留在 `pending`。
- [x] 新增并验证 `backend/tests/check_dev_runtime_defaults.py`，同时确认 `logs/dev/runtime.env`、Python `/health` 与 Go `/health` 中的 `authz/python_backend/orchestrator` 边界信息一致。
- [x] `backend/tests/check_dev_runtime_defaults.py` 已扩大覆盖：默认 unified 运行态必须写出非占位 `ADMIN_DATABASE_URL`，防止任务 worker 与 admin DB 配置再次漂移。
- [x] 运行态 smoke 通过：`backend/tests/run_backend_smoke_suite.py --include dev_runtime_defaults --include go_orchestrated --include python_public_removed --include unified_mode`，`SUMMARY total=4 failed=0`。
- [x] Python public runtime 已进一步收口：业务侧公开 `/api/*` 路由已全部移除；管理侧公开 compat 已移除，仅保留 `internal wake`；Go 已原生接手的公开入口均已从 Python 运行面与源码面删除，对应临时 legacy 承接层也已删除。
- [x] Go authz 边界已进一步固定：Python `/api/v1/admin/auth/authorize` 兼容路由已从源码与运行态删除；Go `RBAC_AUTHZ_MODE` 仅保留本地 `go_db` / `local_jwt_soft` 语义，并在配置加载时将非法 mode 回退为 `go_db`。
- [x] 更宽运行态 smoke 通过：`backend/tests/run_backend_smoke_suite.py --include dev_runtime_defaults --include go_orchestrated --include python_public_removed --include authz --include unified_mode --include jobs_api`，`SUMMARY total=6 failed=0`。
- [x] 默认 unified 深链路 smoke 基线已扩大到入口契约、静态 guard 与审计校验：`backend/tests/run_backend_smoke_suite.py` 当前包含 `dev_runtime_defaults`、`migration_cleanup_guards`、`go_orchestrated`、`nl2cypher_contract`、`nl2cypher_post_contract`、`nl2cypher_audit_contract`、`docqa_post_contract`、`docqa_audit_contract`、`deep_research_post_contract`、`deep_research_audit_contract`、`docqa_health_contract`、`python_public_removed`、`authz`、`unified_mode`、`documents`、`jobs_api`、`reindex_obs`、`qa_traces`、`qa_cost_unit`、`docqa_full_chain` 共 20 个 case，用于固定 Go 外部入口、Python capability plane、静态迁移清理守卫与审计边界。
- [x] 定向链路复核通过：`check_job_reindex_and_observability.py`、`check_qa_traces_api.py`、`check_docqa_full_chain.py` 均在默认 `Go(8081) -> Python(8001)` unified 运行态下返回成功，证明 Go 控制面、Python capability plane 与 Python worker 执行边界可运行。
- [x] Go/Python internal contract 已进一步固定：业务 capability 入口现在要求 `X-Go-Orchestrator + X-Trace-Id`；`X-Go-Proxy` 仅用于 `jobs/wake` 这类内部控制信号。验证通过：`check_unified_backend_mode.py`、`check_go_orchestrated_routes.py`、`check_nl2cypher_go_contract.py`、`check_docqa_internal_route_unit.py`、`check_nl2cypher_internal_route_unit.py`、`go test ./internal/httpserver`。
- [x] `POST /api/nl2cypher` 外部入口已继续收紧：Go 现在先校验 JSON 请求体与 `natural_language` 非空，再决定是否转发到 Python `/api/internal/nl2cypher`；验证通过：`check_nl2cypher_post_go_contract.py`、`go test ./internal/httpserver -run 'TestNL2CypherRouteRejectsInvalidJSONBeforeUpstream|TestNL2CypherRouteRejectsBlankNaturalLanguageBeforeUpstream'`。
- [x] `POST /api/nl2cypher`、`POST /api/docqa` 与 `POST /api/docqa/deep-research` 入口审计已收口到 Go：坏请求会在 Go 入口直接拒绝并写入 `admin_logs`，成功转发后的业务审计也由 Go 负责，Python 保留 capability 执行与 `qa_traces`；验证通过：`check_nl2cypher_audit_go_contract.py`、`check_docqa_post_go_contract.py`、`check_docqa_audit_go_contract.py`、`check_deep_research_post_go_contract.py`、`check_deep_research_audit_go_contract.py` 及 `go test ./internal/httpserver` 相关用例。
- [x] `GET /api/docqa/health` 也已从通用编排收口为显式 Go 入口：Go 现在先校验 `probe_llm` 查询参数，再转发到 Python `/api/internal/docqa/health`；验证通过：`check_docqa_health_go_contract.py`、`go test ./internal/httpserver -run TestDocQAHealthRejectsInvalidProbeLLMBeforeUpstream`。
- [x] Python 公开业务路由与 Go 管理控制面命名已对齐当前运行边界：Python 仅保留 `/api/internal/*` capability 与 `/api/internal/jobs/wake`；已退役的 `/api/internal/documents*` 与 `/api/internal/graph/build` 不再保留为默认 runtime 或诊断入口。Go 管理路由装配与测试已按 control plane / python wake 语义收口，并通过 `check_unified_route_mounts_unit.py`、`check_docqa_internal_route_unit.py`、`check_nl2cypher_internal_route_unit.py`、`go test ./internal/httpserver` 复验。
- [x] CI 已固化两层后端门禁：默认 `backend-unified-guards` job 使用 `backend/.venv` 执行 `backend/tests/run_unified_boundary_guards.py`，防止公开路由回退；手动 `backend-release-smoke` job 已复用 `backend/tests/run_release_acceptance.sh --skip-frontend-e2e --skip-perf-probe`，通过统一发布验收入口对外部 Go 网关执行后端发布级 smoke。
- [x] Linux / WSL 发布验收入口已补齐：`backend/tests/run_release_acceptance.sh` 默认使用 `backend/.venv`、Go `8081` 与统一边界守卫，并可串联后端 smoke、前端业务 E2E 和性能探针；PowerShell 版也已补充 `.venv/bin/python` 识别。
- [x] 前端业务主流程 E2E 已纳入统一发布验收 CI 手动入口：`release-frontend-e2e` 复用 `backend/tests/run_release_acceptance.sh --skip-boundary-guards --skip-backend-smoke --skip-perf-probe`，确保发布态前端主链路默认仍经 Go 网关。
- [x] 完整发布链路已纳入 CI 手动入口：`release-acceptance` 复用 `backend/tests/run_release_acceptance.sh --fail-fast`，串联统一边界守卫、后端 smoke、前端业务 E2E 与性能探针。
- [x] 发布级性能基线已补齐：`docs/ENTERPRISE_PERFORMANCE_BASELINE.md` 记录只读探针 `20 requests / concurrency 4` 与发布路径探针 `5 requests / concurrency 2`，覆盖 `query`、`docqa`、`graph-build`，两轮 `error_rate=0`。
- [x] 发布记录模板与回滚检查项已固化：`docs/ENTERPRISE_RELEASE_TEMPLATE.md` 和 `docs/ENTERPRISE_OPERATIONS_RUNBOOK.md` 现已覆盖统一发布验收入口、Go/Python 边界验收、性能基线与回滚后最小验证动作。
- [x] Linux 本地完整发布验收已实跑通过：`backend/tests/run_release_acceptance.sh --fail-fast` 输出 `ACCEPTANCE_SUMMARY failures=0`，覆盖统一边界守卫、20-case 后端 smoke、前端业务 E2E 与发布性能探针。
- [x] Python 实现层边界已继续收口一轮：`nl2cypher_service`、`neo4j_service`、`job_service`、`qa_trace_service`、`monitor_service` 的运行态配置读取开始统一改用 `services/runtime_config.py`，不再直接依赖 `admin.services.config_service`；新增守护 `check_runtime_config_boundary_unit.py` 并通过 `run_unified_boundary_guards.py` 与定向 smoke 复验。
- [x] `docqa` capability route 已继续收口：QA trace 写入改走 `services/qa_trace_runtime.py`，`api/routes/doc_qa.py` 不再直接 import admin QA trace schema/service；验证通过 `check_docqa_reasoning_profile_unit.py`、`run_unified_boundary_guards.py` 与 DocQA/QA trace 定向 smoke。
- [x] Python route 层 admin 依赖继续收口：`api/routes/doc_qa_internal.py` 的 DB dependency 改走 `services/runtime_db.py`；退役 documents route 源码实现已删除，文档治理 public owner 固定在 Go；`check_runtime_config_boundary_unit.py` 已覆盖该边界，复验 `run_unified_boundary_guards.py` 输出 `SUMMARY total=12 failed=0`。
- [x] Python job worker 职责继续拆分：新增 `services/job_runtime.py` 承接 `build_graph`、`clear_kb`、`reindex` 执行实现，`admin/services/job_service.py` 保留任务状态机、lease、heartbeat、retry 与审计；`check_runtime_config_boundary_unit.py` 已守护该边界。
- [x] Python 退役建图路由源码继续清理：`api/routes/graph_build.py` 已删除，`check_migration_cleanup_guards.py` 已加入回归守护，防止 Python graph build route 实现重新出现。
- [x] Python admin route registry 边界已继续固定：`admin/api/route_registry.py` 只允许挂载 `jobs_endpoints.internal_router`，不得重新导入或挂载 `auth/config/logs/monitor/profile/qa_traces/rbac/users` 等 public admin endpoint router；`check_migration_cleanup_guards.py` 已加入静态守护。
- [x] Python admin endpoint 源码语义已标记：`admin/api/endpoints/{auth,config,jobs,logs,monitor,profile,qa_traces,rbac,users}.py` 均声明 `PYTHON_PUBLIC_ADMIN_API_RETIRED = True`，明确 public admin API 已由 Go 接管；除 `jobs.py` 的 internal wake 外不得新增 Python internal admin router。
- [x] job/worker 抽离后复验通过：`run_unified_boundary_guards.py` 输出 `SUMMARY total=12 failed=0`，定向 `jobs_api`、`reindex_obs`、`qa_cost_unit`、`unified_mode` smoke 输出 `SUMMARY total=4 failed=0`。
- [x] 本轮后端定向 smoke 通过：`backend/tests/run_backend_smoke_suite.py --include dev_runtime_defaults --include go_orchestrated --include nl2cypher_contract --include nl2cypher_post_contract --include nl2cypher_audit_contract --include docqa_health_contract --include unified_mode --include jobs_api --include reindex_obs --include qa_traces --include qa_cost_unit` 输出 `SUMMARY total=11 failed=0`。
- [x] 前端业务 E2E 已适配异步建图任务中心：提交建图任务后轮询任务终态，不再依赖旧同步按钮文案。
- [x] 发布性能探针已修正 `graph-build` 副作用：probe job 提交后自动取消，避免污染后续 Python worker 队列。
- [x] 已补最小 soak/capacity 执行入口：`backend/tests/run_perf_soak.py` 复用 `run_perf_probe.py` 做多轮批次验证，产出 `summary.json` 与每轮报告，作为容量趋势与长稳观察起点。
- [x] 已补 soak/capacity 与回滚演练记录模板：`docs/ENTERPRISE_PERF_SOAK_TEMPLATE.md`、`docs/ENTERPRISE_ROLLBACK_DRILL_TEMPLATE.md`，用于固定参数矩阵、结果落档与回滚演练记录。
- [x] 已补正式 `release` soak 落档与最小回滚验证记录：`docs/ENTERPRISE_PERF_SOAK_2026_06_07.md`、`docs/ENTERPRISE_ROLLBACK_MIN_VERIFY_2026_06_07.md`，说明 soak 已从脚本入口推进到事实记录，回滚最低验证动作已实跑可用。
- [x] 已补更高并发 `capacity` 观察记录并修复运行态误报：`docs/ENTERPRISE_CAPACITY_OBSERVATION_2026_06_07.md` 记录了 `docqa-health` 的 Python internal 限流误伤、修复动作与复验结果，说明当前容量观察瓶颈已从“错误 429”回到“真实延迟趋势”。
- [x] 已完成一轮真实配置回滚演练并落档：`docs/ENTERPRISE_CONFIG_ROLLBACK_DRILL_2026_06_07.md` 记录了“错误 Python 上游配置 -> `docqa health` 返回 `502` -> 恢复正确配置 -> 最小验收通过”的全过程，说明发布级回滚不再只停留在模板和最小验证。

## 最新联调记录（2026-05-26）

- [x] 使用 Neo4j `127.0.0.1:7474/7687`、Python `8001`、Go 隔离端口 `18081` 完成运行态验收；Python 与 Go `/health` 均返回 `neo4j.connected=true`。
- [x] 完整后端 smoke 通过：`backend/tests/run_backend_smoke_suite.py --base-url http://127.0.0.1:18081`，`SUMMARY total=7 failed=0`，覆盖 authz、documents、jobs_api、reindex_obs、qa_traces、qa_cost_unit、docqa_full_chain。
- [x] 前端业务 E2E 通过：`frontend/tests/run_admin_e2e.ps1 -AdminBaseUrl http://127.0.0.1:18081 -E2ESpec business-docqa-flow.spec.ts`，`1 passed`。
- [x] 修复运行态暴露的两个迁移残留：`/api/nl2cypher/status` 改用当前 `admin.services.config_service`；文档文件级删除/恢复在 `purge_graph=false` 时不再强依赖 Neo4j。
- [x] `backend/tests/run_backend_preflight.ps1` 在默认 `8081` 被非 GraphInsight 进程占用时明确失败并提示端口冲突；隔离端口验收需显式传入 `-BaseUrl http://127.0.0.1:18081`，避免掩盖默认入口不可用。
- [x] 验证通过：`go test ./...`。
- [x] 验证通过：`backend/.venv/bin/python -m py_compile` 覆盖本轮触达的 Python 文件。
- [x] 后续已在 2026-06-07 补齐发布级性能基线、统一发布验收 CI 手动入口与本地完整发布验收；阶段 6 已完成当前交付基线，容量上限与更大范围回滚演练转为后续增强项。

## 最新联调记录（2026-05-11）

- [x] 稳定化前端业务主流程 E2E 用例：`frontend/tests/e2e/business-docqa-flow.spec.ts` 覆盖上传 -> 建图 -> 问答 -> QA trace -> 删除，并增加 Go route owner 断言与测试文档自清理。
- [x] 新增 E2E 验收入口：`npm run e2e:business`，并为 `frontend/tests/run_admin_e2e.ps1` / `frontend/tests/run_admin_e2e.sh` 增加 `E2E_SPEC=business-docqa-flow` 单独执行能力。
- [x] 补齐阶段 5 统一指标与日志分级：`/api/v1/admin/monitor/metrics/unified` 纳入 logs 指标，新增 `/api/v1/admin/monitor/log-severity`，并将 error/warn 日志阈值纳入 `/api/v1/admin/monitor/alerts/check`。
- [x] Go 默认入口补齐新监控路由：`/api/v1/admin/monitor/log-severity` 已纳入 Go 原生 owner，并接入 `monitor:read` 权限回归。
- [x] Go 默认入口收口：`/api/v1/admin` 与未知 `/api/v1/admin/*` 由 Go 统一返回 `go-native` owner 的 404，不再落入 `/api/v1/**` legacy Python 代理；提交 `f324b71 fix(go): own unknown admin routes`。
- [x] 验证通过：`backend/.venv/bin/python -m py_compile backend/admin/services/monitor_service.py backend/admin/api/endpoints/monitor.py`。
- [x] 验证通过：`go test ./...`。
- [x] 验证通过：`frontend npm run build`。
- [x] 当前本地后端/Go 服务未启动，本轮未实跑 `npm run e2e:business`；前端业务主流程 E2E 已在 2026-05-26 的 Neo4j 可用联调环境中补充跑通。
- [x] 后续已在 2026-06-07 补齐发布级性能基线、统一发布验收 CI 手动入口与本地完整发布验收；阶段 6 已完成当前交付基线，容量上限与更大范围回滚演练转为后续增强项。

## 最新联调记录（2026-05-06）

- [x] 新增 `docs/GO_PYTHON_DELIVERY_CLOSURE_CHECKLIST.md`，明确 Go / Python 拆分已进入工程交付收尾阶段。
- [x] 新增 `docs/ENTERPRISE_OPERATIONS_RUNBOOK.md`，固化本地启动顺序、分层排障顺序、Neo4j 凭据漂移诊断与最小回滚思路。
- [x] 新增 `docs/ENTERPRISE_GO_LIVE_ACCEPTANCE_CHECKLIST.md`，固化发布阻断项、主链路验收、控制面验收、观测验收与文档验收清单。
- [x] 修复 Go 配置回退边界：从 `backend/.env` 继承共享配置时跳过 Python 监听端口 `API_HOST/API_PORT`，避免 Go 误占 `8001`。
- [x] 执行 `go test ./internal/config ./internal/httpserver/...`，确认配置加载与 Go 路由层回归通过。
- [x] 补充 Go route owner 回归：已知 admin 模块现由 Go 原生持有 owner；未知 `/api/v1/admin/*` 已在 2026-05-11 收口到 Go 兜底；非 admin 的未知 `/api/v1/**` 兼容代理已移除，`/api/media/**` 与公开媒体代理兼容入口也已收口到 Go。
- [x] 前端业务主流程 E2E 验收入口已补齐，并已在 2026-05-26 的 Neo4j 可用联调环境实跑通过；后续已在 2026-06-07 补齐发布级性能基线、统一发布验收 CI 手动入口与本地完整发布验收，阶段 6 已完成当前交付基线。

## 最新联调记录（2026-04-21）

- [x] 执行 `backend/tests/check_job_reindex_and_observability.py`
- [x] 验证任务链路：创建 reindex 任务 -> 终态 -> job 日志聚合
- [x] 验证监控链路：`/monitor/performance`、`/monitor/slo`、`/monitor/alerts/check`

## 最新联调记录（2026-04-29）

- [x] 执行 `frontend` 生产构建，确认问答追踪后台页面可打包通过。
- [x] 执行 `backend/admin/migrate_qa_traces_table.py`，确认 `admin_qa_traces` 表已创建。
- [x] 通过管理员 token 触发 `/api/docqa` 与 `/api/docqa/deep-research`。
- [x] 验证失败场景也会写入 `admin_qa_traces`，并可通过 `/api/v1/admin/qa-traces` 列表与详情接口查询。
- [x] 新增 `backend/tests/run_backend_smoke_suite.py`，统一串行执行权限、文档治理、任务中心、监控与问答追踪烟测。
- [x] 实跑 `backend/tests/run_backend_smoke_suite.py`，5 条关键链路全部通过。
- [x] 新增 `backend/tests/check_docqa_full_chain.py`，串行验证上传 -> 建图 -> 问答 -> 追踪 -> 删除主链路。
- [x] 实跑 `backend/tests/check_docqa_full_chain.py`，`qwen-flash` 作为默认模型通过主链路验收。
- [x] 修复 OpenAI/httpx 客户端继承空代理环境变量导致的 `Connection error`：新增 `HTTP_CLIENT_TRUST_ENV=false` 默认策略，并统一收敛到 LLM/OpenAI 客户端工厂。
- [x] 修复后再次实跑 `backend/tests/check_docqa_full_chain.py` 与 `run_backend_smoke_suite.py --include docqa_full_chain`，问答追踪 `generation_snapshot.mode=llm_success`。
- [x] 新增 `backend/tests/run_backend_preflight.ps1`，提供 Windows 本地发布前一键校验入口。
- [x] 实跑 `backend/tests/run_backend_preflight.ps1`，自动完成启动、健康检查、smoke suite 与收尾清理。
- [x] 新增 Playwright 前端 E2E 骨架：`frontend/playwright.config.ts`、`frontend/tests/e2e/admin-core.spec.ts`、`frontend/tests/run_admin_e2e.sh`。
- [x] 增强 `frontend/tests/run_admin_e2e.sh`：WSL 下自动下载 Playwright 运行库（`libnspr4` / `libnss3` / `libasound2t64|libasound2`）并自动解析 Windows 后端宿主机地址。
- [x] 实跑 `ADMIN_TOKEN=*** ./frontend/tests/run_admin_e2e.sh`，`authenticated admin can browse core admin pages` 通过，配置中心/任务中心/问答追踪导航链路验证完成。
- [x] 前端业务主流程 E2E（上传 -> 建图 -> 问答 -> 删除）已补齐；2026-05-26 在 Go `18081` 联调环境实跑 `business-docqa-flow.spec.ts` 通过，`1 passed`。

## 最新联调记录（2026-04-30）

- [x] 按 `nvm use` 切换到 Node `22.22.2` 后，实跑 `frontend` 生产构建通过，确认 `任务中心 / 问答追踪 / 系统监控` 页面可打包交付。
- [x] 抽样验证 `/api/v1/admin/jobs`、`/api/v1/admin/qa-traces`、`/api/v1/admin/monitor/*` 返回结构与前端类型定义一致。
- [x] 补充任务中心高风险交互：`清库任务` 新增显式确认弹窗，并在页面中明确提示当前执行语义为“全局清库”，不受列表筛选条件限制。
- [x] 新增 `docs/ENTERPRISE_PRE_RELEASE_SMOKE_CHECKLIST.md`，固化发布前固定 smoke 清单，并挂接到发布模板。
- [x] 新增 `docs/GO_PYTHON_HYBRID_BOUNDARY.md`，明确当前执行口径为“Go 业务编排层 + Python AI 能力层”，并列出后续改造缺口。
- [x] 新增 `docs/GO_DEFAULT_ENTRY_EXECUTION_PLAN.md`，把“Go 成为默认外部入口”拆成阶段、文件改动点、验证矩阵与回滚方案。

## 最新联调记录（2026-05-01）

- [x] 将 `backend/tests/run_backend_smoke_suite.py` 及其默认调用脚本的 `ADMIN_BASE_URL` 从 Python `8001` 切换到 Go `8081`。
- [x] 重写 `backend/tests/run_backend_preflight.ps1`：先确保 Python 能力层可用，再确保 Go 外部网关可用，并先执行 `go-backend/scripts/smoke_orchestrated_routes.py` 后再执行完整 smoke suite。
- [x] 为 `go-backend/scripts/smoke_orchestrated_routes.py` 增加管理员账号密码登录回退，避免本地 preflight 依赖手工准备 token。
- [x] 将 `frontend/tests/run_admin_e2e.sh` 默认健康检查目标切换到 Go `8081`，并保留通过显式环境变量覆盖的能力。

## 最新联调记录（2026-05-02）

- [x] 修复 `go-backend/internal/config` 本地环境加载：Go 启动时优先读取 `go-backend/.env`，缺失时回退到 `backend/.env`，避免本地 Go 与 Python Neo4j 配置源分裂。
- [x] 补齐 Go 编排路由缺口：新增 `GET /api/documents/deleted`、`POST /api/documents/{doc_id}/restore`，保证文档治理 smoke 可完整经过 Go。
- [x] `documents` 读路径继续下沉到 Go 原生：`GET /api/documents`、`GET /api/documents/deleted` 已直接读取 `DOCUMENT_STORAGE_PATH` 与回收站元数据，不再转发 Python 内部能力接口。
- [x] 修复统一运行态文档目录漂移：Go 从 `backend/.env` 回退读取相对路径时已按 env 文件目录归一，`scripts/dev-backend.sh` 也显式对齐 Go/Python 的 `DOCUMENT_STORAGE_PATH`、`MEDIA_STORAGE_PATH`，避免上传与删除落到不同目录。
- [x] `documents` 单文档写路径继续下沉到 Go 原生：`POST /api/documents/upload`、`DELETE /api/documents/{doc_id}`、`POST /api/documents/{doc_id}/restore` 已改由 Go 直接处理文件目录、回收站元数据与单文档图谱删除，文档治理 smoke 与 `DOCQA_FULL_CHAIN_OK` 已在统一运行态复验通过。
- [x] 使用隔离端口完成 Go 默认入口预检：`run_backend_preflight.ps1 -BaseUrl http://127.0.0.1:18082 -Include docqa_full_chain -KeepServer`，验证 Go `/health` 中 `neo4j.connected=true`。
- [x] 在 Go 默认入口下实跑完整主链路：上传文档 -> 发起建图 -> 等待任务成功 -> 发起问答 -> 校验 QA trace -> 删除文档，输出 `DOCQA_FULL_CHAIN_OK`。
- [x] 定位并修复本机 Neo4j Desktop 凭据漂移问题：将数据库实际密码重新对齐到 `backend/.env`，确保“新 Python 进程”和“新 Go 进程”都能直接通过 `bolt://127.0.0.1:7687` 验证连接。
- [x] 使用全新进程再次预检 `http://127.0.0.1:18085`，确认 Go `/health` 返回 `neo4j.connected=true`，且 Go 原生 `POST /api/query` 返回 `200`。
- [x] 额外实跑 `documents` 软删除 smoke，确认新 Python `8001` 与新 Go `18085` 组合下 `DOCUMENTS_SOFT_DELETE_FLOW_OK`。

## 最新联调记录（2026-06-07）

- [x] 继续收紧 Go/Python 内部头语义：`X-Go-Orchestrator` 专用于业务能力编排，`X-Go-Proxy` 仅保留给 `POST /api/internal/jobs/wake` 这类控制面信号，避免继续混用。
- [x] `DELETE /api/documents` 已下沉到 Go 原生执行：Go 直接完成 dry-run、软删除、回收站元数据、整库图谱清空与删除后校验，不再默认调用 Python `/api/internal/documents`。
- [x] `POST /api/graph/build` 已并回 Go 原生任务入口：公开路径继续保持不变，但现在由 Go 直接创建 `build_graph` 任务、支持幂等回放并唤醒 Python worker，不再默认调用 Python `/api/internal/graph/build`。
- [x] `MODEL-001` 已继续打通到建图执行链：`graph_extract` 与 `graph_extract_complex` 默认档位现已可在后台配置，并由 Go 注入任务 payload、Python worker 传递到实体/关系抽取执行层。
- [x] 定向回归通过：`go test ./internal/graph ./internal/httpserver/...`、`backend/.venv/bin/python backend/tests/check_unified_route_mounts_unit.py`、`backend/.venv/bin/python backend/tests/check_docqa_internal_route_unit.py`、`backend/.venv/bin/python backend/tests/check_nl2cypher_internal_route_unit.py`。

## 最新联调记录（2026-06-21）

- [x] `RAG-001` 上游解析质量治理已完成阶段 A/B 基础落地：新增文档解析器抽象、原生解析器兼容迁移、MinerU HTTP sidecar adapter、任务级 `parser_provider` 灰度参数、失败回退 native，以及 `Document/Chunk/Milvus` parser metadata 写入。
- [x] 后台配置中心已新增 `document_parser` 配置分类与“文档解析 / MinerU”表单分区，Go 控制面新增 `POST /api/v1/admin/config/test/document_parser`，支持 native 可用性检查和 MinerU `/health` 探测。
- [ ] 结构化 chunk、知识库治理解析状态展示、任务解析阶段展示与 QA trace parser metadata 展示尚未完成，不能标记为最终交付闭环。

## 阶段状态快照（2026-04-27）

- [x] 阶段 0 已完成：接口分层、统一响应、`trace_id`、发布模板。
- [x] 阶段 1 已完成：RBAC、资源级授权、权限审计、权限回归。
- [x] 阶段 2 已完成：硬删除、软删除、恢复、dry-run、删除后校验。
- [x] 阶段 3 已完成：任务中心、状态机、重试、取消、job 日志聚合。
- [x] 阶段 4 已完成：`docqa/health`、模型连通性测试、问答质量看板、问答链路追踪已落地。
- [x] 阶段 5 已完成：健康检查、告警、SLO、统一指标快照、日志分级统计与 error/warn 告警路由已落地。
- [x] 阶段 6 已完成当前发布基线：后端自动化测试、运维手册、上线验收清单、前端业务 E2E、发布级 smoke、完整发布链路与发布级性能基线均已落档；容量上限与长稳 soak 测试作为后续增强。

## M5 Chunk Revision 历史快照（2026-10-02，含后续历史补记）

2026-11-16 核实：专用 `POST /api/v1/admin/jobs/reindex-chunks` 已在 Go 实现，不能再将整个 B1 描述为未开工；Chunk 读/PATCH/rollback 与 reindex-document 不据此视为实现。代码、隔离结果、真实服务与待验收项分别见 [最新 M5 矩阵](TEST_ENVIRONMENT_ACCEPTANCE_2026-11-16.md#状态矩阵实现隔离真实服务待验收)。以下记录保留历史事实。

- [x] M5-B0 Python `reindex_chunks` worker 已实现：job 接线、四道 current 复核、Neo4j/Milvus 投影、CAS 状态回写、文档级聚合和失败分流均已落地。
- [x] B0 SQLite 隔离矩阵通过；唯一临时 v3 collection 已完成真实 Neo4j/Milvus 读回和三类资源清理复核。
- [x] Milvus v3 临时契约已验证：`content_revision` 必须是显式 `INT64`，实际 upsert 数量/状态不匹配不得标记 `indexed`。
- [ ] 共享生产 v3 collection 迁移尚未执行；共享 v2 collection 禁止修改。
- [ ] 共享 KB 的 C3 数据治理（blocked/orphan/unrecoverable/scope 冲突）尚未逐 KB 清单化并处置。
- [x] 2026-10-03 已生成共享 KB C3 只读 inventory（1 个 KB，五类清单均为 0）；这不是处置完成，且共享读取仍落在无 `content_revision` 的 v2 collection，生产 gate 继续 OPEN。
- [ ] M5-B1 其余能力与共享部署待验收；“Go API 全部保持冻结”是 2026-10-02 历史决策，后续专用提交端点已实现（最新证据见上）。
- [ ] 当前不宣布共享生产 `CLOSED`；验收记录见 `docs/ENTERPRISE_SPRINT_M5B0_ACCEPTANCE_2026-10-02.md`。
- [x] M5-A/B0 dry-run contract v1 已落地并由 SQLite 验收覆盖；真实共享迁移前仍必须保持 `writes=0` 预览边界。
- [x] 2026-10-04 Gate 0 全量覆盖证据合同已实现（`report_m5_c3_inventory.py`：六项覆盖计数、
  omitted/failed 逐项原因、active/archived/deleting/soft-deleted/unregistered 纳入策略、
  FULL/PARTIAL/FAILED fail-closed verdict、Milvus collection 只读分类、before/after 零写对账、
  SCOPE_SLICE 封顶）；隔离验收 `check_m5_c3_inventory.py` 与 `check_m5_gate0_coverage.py`
  通过。仅为隔离合同实现（Gate 0 contract implementation complete），共享生产 Gate 0 仍 OPEN，
  未授权不写共享 dev/v2/v3。
- [x] 2026-10-04（审计修订 2）Gate 0 证据合同按审计退回意见整改：五类证据源全部改为显式
  `value/ok/reason`（权限/连接/SQL/缺表/统计不可读不再折算 0）；before/after 任一 degraded
  reason 强制 `FAILED` + exit 2 + `writes=UNVERIFIED_EVIDENCE`；resolved current collection
  缺失即 FAILED；`configured_raw` 与 `resolved` 名称分离报告；显式非敏感 environment_id
  （`GRAPHINSIGHT_ENVIRONMENT_ID`）且 PG 正式运行缺失拒 FULL；负向测试扩至"四源分别失败
  且前后值等价 0"矩阵 + scope_unresolved 仍被探测场景（12 场景全绿）。同时修正文档中
  ~~"所有异常均 fail-closed"~~与 worktree 清洁状态的过度表述。仍为隔离层，Gate 0 保持 OPEN。
- [x] 2026-10-04（审计修订 3，"条件通过"整改）environment_id 校验改严格白名单
  （非法输入整体拒绝为 INVALID 并 fail-closed，废除清洗拼接策略，杜绝 URI 凭据片段
  经部分剥离泄露）；复核指引修正为肯定式句型排除法（"所有异常[均]"命中允许存在于
  废除/修正语境）；Backlog 第一版条目标注历史版本口径；场景矩阵扩至 13（新增
  environment_id 非法值 CLI 级 fail-closed 场景）。隔离验收 13/13 全绿；
  共享生产 Gate 0 仍 OPEN，合并暂缓、dual-write 冻结不变。
- [x] 2026-10-04（审计修订 4，P1 strip 绕过整改）`resolve_environment_id` 废除 `.strip()`
  前置处理，改为**原始值直接严格匹配**：仅空值记 MISSING，含任何前导/尾随/内部非法
  字符（含空白/控制字符）一律 INVALID 并 fail-closed（FAILED + exit 2 +
  `UNVERIFIED_EVIDENCE`）；契约测试与 CLI 场景 14 钉死五个边界值（`" prod"`、
  `"prod "`、`"\tprod"`、`"prod\n"`、`"   "`）全部拒绝且原值零泄露；删除未使用且异常
  静默折 0 的 `_count_rows()`；复核 grep 门禁从宽泛词排除收紧为结构性规则（删除线
  引用/自免疫提述两种合法形式，见验收记录 §5.1）。隔离验收 14/14 全绿；
  共享生产 Gate 0 仍 OPEN，合并暂缓、dual-write 冻结不变。

## 阶段 13（Batch 1: 产品外壳、零 CDN 认证门户、命令面板与多模型管理中枢，2026-11-24）

- [x] **`GI-WO-110.01` 统一工作区导航外壳、品牌化登录门户与本地静态资源整洁化**：
  - 彻底移除 `fonts.googleapis.com` 与 `fonts.gstatic.com` 外网 CDN 字体依赖，清除 `Work Sans` 与 `Space Grotesk` 离线阻塞隐患。
  - 新增本地品牌矢量图标 `/favicon.svg` 与位图图标 `/icon.png`，根治浏览器 `icon.png` 404 错误。
  - 落地双栏自适应响应式登录/注册门户（`AdminAuthLayout.tsx`、`LoginPage.tsx`、`RegisterPage.tsx`），展现 GraphInsight 图谱与混合 RAG 原生能力。
  - 实现纯 TypeScript 无 UI 依赖轻量中英双语国际化机制（`localeUtils.ts` + `index.ts`），经 headless Node 测试用例覆盖。
  - 实现 `Ctrl+K` 全局极速命令面板（`commandPaletteUtils.ts` + `CommandPalette.tsx`），打通全部已上线模块导航与 `/admin/models` 路由。
- [x] **`GI-WO-110.03` 企业级多模型管理中枢（LLM / Embedding / Rerank / VLM）**：
  - 新增 `admin_model_configs` 数据库表，PG16/SQLite 双方言支持，登记为回滚冒烟测试第 17 项用例。
  - 落地基于 AES-256-GCM 的模型凭据对称封套加密（`enc:v1:`）与密钥安全派生机制。
  - 解决 `BLOCKER-13A-01`：在 `audit_redact.go` 中新增 `CloneWithSecrets` 与 `NewRequestRedactor` 请求级局部脱敏器，杜绝全局并发竞争。
  - 解决 `BLOCKER-13A-02`：模型控制面直接遵循 `retrieval_mode_http.go` 原生规范，前置校验 401，严控 3 Header / 3 Query 全局作用域，前台 `modelService.ts` 保持纯净未加域。
  - 解决 `BLOCKER-13A-03`：`POST /api/v1/admin/models/{model_uid}/test` 拆分为三阶段非阻塞执行，第二阶段 HTTP 探活全程零锁库、零占事务，严格受控 10 秒超时与 IP 固定。
  - 前端落地 Material UI 模型配置台（`ModelsPage.tsx`），支持分类筛选、脱敏掩码显示、默认模型一键设定与连通性探活。
- [x] **治理与多角色审计矩阵**：
  - 契约冻结：`GI_WO_110_01_03_STAGE13_CONTRACT_V2_20261124.md`（SHA-256: `30e69d054ac03f5dfc0a014dc9264ef6f2978a7a78dba7bfbea3a739046e8481`）。
  - 契约评审：`GI_WO_110_01_03_STAGE13_CONTRACT_REVIEW_V2_20261124.md`（SHA-256: `3691fd6c42f5182a52e48318920c1effa214a0dc2ecaca27885df395d89733e4`，结论 `ACCEPT_STAGE13_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI110_STAGE13_DELIVERY.md`（SHA-256: `1ab0f2178b1a2dbf9e2cd653fffb3777e39c9494769b172590787dc2b69e6c07`）。
  - 独立 QA 验收：`GI110_STAGE13_INDEPENDENT_QA.md`（SHA-256: `3d370b89d8663ece9dba181e5c3613e098ae441229d8b73517c5431cfaca3146`，结论 `PASS_STAGE13_SHELL_AND_MODELS`）。
  - 独立非作者评审：`GI110_STAGE13_INDEPENDENT_REVIEW.md`（SHA-256: `a1859d19afee55659375e8acfd6552b6f60a9baa86b060802acc7e0c95b0e910`，结论 `ACCEPT_STAGE13_SHELL_AND_MODELS`）。
  - 现网部署热更新：`10.200.37.122:8011` 前端与 `:8081` Go API 网关已成功热重载并完成端到端探活。

## 阶段 14（Batch 1: 多会话 AI 问答工作台与知识库切片治理，2026-11-24）

- [x] **`GI-WO-110.02` 独立多会话 AI 问答工作台（`/chat`）与 2D/3D 图谱引用联动**：
  - 数据库层新增 `chat_sessions` 与 `chat_messages` 双方言（PG16/SQLite）表及可逆迁移脚本 `backend/admin/migrate_chat_sessions.py`，登记为回滚冒烟第 18 项用例（`18/18 PASS`）。
  - Go 控制面落地 `chat_sessions.go` 与 `chat_sessions_native.go`，实现严格属主隔离（`callerID == owner_user_id`）、实时 `auth_version` 校验、`generation_id` 事务内属主校验（`ADV-14A-04`）、`OpsWriteFreezeGuard` 防护与 `same_tx` 审计事件。
  - 前端在完整保留 `generationSession.ts` 与 `docQa.ts` 零修改的前提下，构建 `chatSessionService.ts`、`ScopeMentionPicker.tsx`（`@` 知识库/文档范围选择器）、`CitationGraphDrawer.tsx`（引用实体点击与 2D/3D 图谱高亮下钻）及 `ChatWorkbenchPage.tsx`（`/chat` 路由与 `Ctrl+K` 命令面板联动）。
- [x] **`GI-WO-110.04` 增强知识库治理、切片审查与纯 Go 实时分块预览**：
  - 保持 Python `7/7` 内部路由零膨胀，在 Go 控制面实现纯原生分块预览端点 `POST /api/v1/admin/knowledge-bases/preview-chunks`（支持 `fixed` / `paragraph` / `markdown` / `regex` 策略）及发布汇总端点 `GET /api/v1/admin/knowledge-bases/{kb_id}/publications`。
  - 在 `documents_native.go` 与 `document_chunks.go` 落地 `GET /api/documents/{doc_id}/chunks`（受 `kb:read` + `OpenReadSnapshot`/`CloseReadSnapshot` 读快照及软删除隔离保护）。
  - 前端升级 `KnowledgeBasePage.tsx` 为三栏治理工作台：活动文档与切片审查抽屉、分块策略配置与实时高亮预览、回收站一键恢复与清理。
- [x] **治理与多角色审计矩阵**：
  - 契约冻结：`GI_WO_110_02_04_STAGE14_CONTRACT_20261124.md`（SHA-256: `2027837f2d45ca3bc88829963f9feff23f3f8f46c7557cc9504d2220ff0b5881`）。
  - 契约评审：`GI_WO_110_02_04_STAGE14_CONTRACT_REVIEW_20261124.md`（SHA-256: `2e97cd18600f801e8306717b77f5acde547f410e3bef16c087bdab653394ba71`，结论 `ACCEPT_STAGE14_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI110_STAGE14_DELIVERY.md`（SHA-256: `8698f7839dcab8c574d3cf415b9eee7854a65cbf1e9576b076e3d5f70dbdad4f`）。
  - 独立 QA 验收：`GI110_STAGE14_INDEPENDENT_QA.md`（SHA-256: `af3d6131b73d2ed31ac9133c87bad5a3fc7ade2a531707e7958c2d7eba6690f9`，结论 `PASS_STAGE14_CHAT_AND_KB`）。
  - 独立非作者评审：`GI110_STAGE14_INDEPENDENT_REVIEW.md`（SHA-256: `da06ca47a228cc1e45d1eb2c56332ca13dc34130dd6479f0990755f6f8bc81b3`，结论 `ACCEPT_STAGE14_CHAT_AND_KB`）。

## 阶段 15（Batch 1 收官: 企业级审计账本与运维写冻结控制管理台，2026-11-24）

- [x] **`GI-WO-110.05` 企业审计账本与运维写冻结控制管理台（`/admin/audit` & `/admin/ops`）**：
  - Go 控制面扩展 `ops_lifecycle.go`（`GetOpsProtocolStatus`、`SetOpsWriteFreezeWithAudit`）与 `ops_control_native.go`（`GET /api/v1/admin/ops/status`、`POST /api/v1/admin/ops/write-freeze`）。
  - 在 `handlers.go` 的 `isOpsWriteFreezeExemptPOSTPath` 中豁免 `/api/v1/admin/ops/write-freeze`，并免除 `checkOpsWriteAllowed` 检查，确保全局写冻结开启后管理员依然可无死锁一键解冻恢复；严格按照 `401 -> 400 INVALID_SCOPE -> 403 PERMISSION_DENIED + 拒绝审计 -> 503` 全局鉴权规范执行，修改操作经 `same_tx` 脱敏写入 `audit_event_ledger`。
  - 保持全部 13 项冻结文件（9 项 Stage 2–4 核心文件 + `generationSession.ts` + `docQa.ts` + `admin_audit_native.go` + `audit_ledger.go`）及 `backend/` 目录零变更，Python `7/7` 内部能力路由与 `18/18` 迁移回滚用例零破坏。
  - 前端落地纯 TS 助手 `auditOpsUtils.ts`、未加域专用客户端 `auditOpsService.ts`（严禁注入 `X-KB-ID`）、审计账本控制台 `AuditLedgerPage.tsx`（多维检索 + Durable Spill 状态卡 + 全局重放按钮，作用域管理员优雅降级 `403`）、运维控制台 `OpsControlPage.tsx`（实时写冻结告警 + 需输入 `FREEZE`/`UNFREEZE` 二次确认弹窗）以及 `LogsPage` / `MonitorPage` / `CommandPalette` 交叉导航入口。
- [x] **治理与多角色审计矩阵（Batch 1 全面收官）**：
  - 契约冻结：`GI_WO_110_05_STAGE15_CONTRACT_20261124.md`（SHA-256: `6654818cf793013d527c8cd531bbfe7a4b30e4297b7f6765c30e5ca90d0e0d73`）。
  - 契约评审：`GI_WO_110_05_STAGE15_CONTRACT_REVIEW_20261124.md`（SHA-256: `fcca7c800b4e578ae2e035430294ee0f22a65ec3fd0ab1e6eae041381b0e19b0`，结论 `ACCEPT_STAGE15_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI110_STAGE15_DELIVERY.md`（SHA-256: `fb9d58c53bc2b9fae60f9fda804b1d40cf7c84293d7e2d16da89efece985c0d7`）。
  - 独立 QA 验收：`GI110_STAGE15_INDEPENDENT_QA.md`（SHA-256: `3c175f19015cac137b60595bd9d9ab7a4f90af5d6113a7e40a1a2e7c9d295133`，结论 `PASS_STAGE15_AUDIT_AND_OPS`）。
  - 独立非作者评审：`GI110_STAGE15_INDEPENDENT_REVIEW.md`（SHA-256: `e990a9778f7bf955b00b88a228d8ad80445a33ba52b93254702aed031994db9a`，结论 `ACCEPT_STAGE15_AUDIT_AND_OPS`）。

## 阶段 16（Batch 2 启幕: 自定义 Agent 注册表、ReAct 推理引擎、联网搜索与父子分段管道，2026-11-24）

- [x] **`GI-WO-120.01` 自定义 Agent 注册表与 ReAct 多步推理引擎**：
  - 数据库层新增 `agent_profiles`（PG16/SQLite 双方言可逆迁移 `migrate_agent_profiles.py`，登记为回滚冒烟第 19 号用例），幂等预置 `builtin-fast-qa`、`builtin-smart-react`、`builtin-graph-analyst`、`builtin-wiki-qa` 四大内置预设；删除内置预设严格返回 `409 Conflict`（`BUILTIN_AGENT_PROTECTED`）。
  - Go 控制面落地 `agent_profiles.go` 与 `agents_native.go`，读写分别接入 `qa:ask`（含 live `auth_version`）与全局 `config:write` + `OpsWriteFreezeGuard` + `same_tx` 脱敏审计。
  - Python 服务层新增 `agent_react_engine.py` 与 `/api/internal/agent/execute`（`agent_internal.py`），内部能力路由安全由 `7` 条升级至 `8` 条（`8/8 PASS`），零 `admin.*` 导入，10 项 ReAct 工具全部在知识库/文档/图谱读取前强制打开 `ReadSnapshot` 读快照、过滤 `delete_epoch` 与软删墓碑，并在每步循环间检查取消/撤权钩子。
- [x] **`GI-WO-120.03` 可插拔联网搜索与多解析器 / 父子分层分段管道**：
  - 数据库层通过 `migrate_parent_child_chunks.py`（第 20 号回滚用例）为 `chunk_revisions` 增量扩展 `parent_chunk_id`、`chunk_level` 与 `generated_questions_json`（兼顾 `m5a_schema_check` 与 Milvus `content_revision` INT64 契约，SQLite 回滚先删索引再删列），并创建 `admin_web_search_providers`（单默认部分唯一索引 + AES-256-GCM 密文）。
  - Python 管道落地 `ParentChildSplitter`、B11 `AppendWithExactOverlap`（Unicode 代码点精确后缀-前缀合并）、按扩展名多解析器路由与 B09 `validate_storage_provider_policy`、及 `web_search_service.py`（`duckduckgo`/`searxng`/`tavily`/`bing` + DNS `socket.getaddrinfo` SSRF 阻断）。
  - Go 控制面落地 `web_search_config.go` 与 `admin_web_search_native.go`（复用 Stage 13 AEAD、脱敏及三阶段零锁库 SSRF 探活），并在 `knowledge_bases_business.go` 新增 `ValidateKBParserRoutingConfig`。
  - 前端新增纯 TS 助手（`agentUtils.ts`、`webSearchUtils.ts`）与未加域客户端（`agentService.ts`、`webSearchService.ts`）。
- [x] **治理与多角色审计矩阵**：
  - 契约冻结：`GI_WO_120_01_03_STAGE16_CONTRACT_20261124.md`（SHA-256: `eaf53c2bca414063bf55817e001cdf4b9cfc411f5ac4f1f80b802ba77778c682`）。
  - 契约评审：`GI_WO_120_01_03_STAGE16_CONTRACT_REVIEW_20261124.md`（SHA-256: `f57baa984d4b471d16cbcf20a78b787db0e14c3c34c0642203df62b1ecf69d59`，结论 `ACCEPT_STAGE16_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI120_STAGE16_DELIVERY.md`（SHA-256: `57d4fe8779ad7d7777c13a2b47372171f5623f1a552fd53f8e28f7cbe6abf45`）。
  - 独立 QA 验收：`GI120_STAGE16_INDEPENDENT_QA.md`（SHA-256: `c65a8a271961000936e0d874d5032549fb3a1a4dca42c1884673d9a38640fdd8`，结论 `PASS_STAGE16_AGENT_AND_PIPELINE`）。
  - 独立非作者评审：`GI120_STAGE16_INDEPENDENT_REVIEW.md`（SHA-256: `f0aa84a003513a0d5060c68d46b341b419c7e324802a719de5e603df631cff14`，结论 `ACCEPT_STAGE16_AGENT_AND_PIPELINE`）。

## 阶段 17（Batch 2: MCP 客户端服务与工具治理，2026-11-24）

- [x] **`GI-WO-120.02` MCP 客户端服务与外部工具权限治理**：
  - 数据库层新增 `mcp_servers` 与 `mcp_tools`（双方言可逆迁移 `migrate_mcp_registry.py`，登记为回滚冒烟第 21 号用例 `21/21 PASS`，严格先删子表再删主表且 `migrate` 回退路径对齐 `ADMIN_DATABASE_URL`）。
  - Go 控制面落地 `mcp_registry.go` 与 `mcp_admin_native.go`，实现全局鉴权隔离（`401 -> 400 INVALID_SCOPE -> 403 -> 503`）、`OpsWriteFreezeGuard`、AEAD 认证头加密（`enc:v1:`）与掩码输出、`stdio` 默认禁用（`400 STDIO_TRANSPORT_DISABLED`）、云元数据 Link-Local（`169.254.0.0/16` / `fe80::/10`）永久硬阻断（含拒绝审计 `mcp_ssrf_rejected`），以及三阶段无锁库工具发现（`POST /api/v1/admin/mcp/servers/{uid}/discover-tools`）与人工审批令牌签发（`POST /api/v1/admin/mcp/tool-calls/approve`）。
  - Python 服务层落地 `mcp_client_service.py`（DNS + IP SSRF 校验、`<= 1 MiB` 响应封顶、超时降级、单次 HMAC 审批验证）及 `/api/internal/mcp/discover` & `/api/internal/mcp/invoke`（内部路由安全扩容至 `10/10 PASS`，零 `admin.*` 导入）；`agent_react_engine.py` 对 `confirm_before_write` 高危写工具强制 fail-closed 暂停（`approval_required` / `awaiting_approval`）等待有效签名批准。
  - 前端新增纯 TS 助手 `mcpUtils.ts` 与未加域专用客户端 `mcpService.ts`（`37/37` 单测全过）。
- [x] **治理与多角色审计矩阵**：
  - 契约冻结：`GI_WO_120_02_STAGE17_CONTRACT_20261124.md`（SHA-256: `856c38d128d55206a9a37f1522dd3928e2b57621fc360d7a6af070c6d2b190bd`）。
  - 契约评审：`GI_WO_120_02_STAGE17_CONTRACT_REVIEW_20261124.md`（SHA-256: `32a407e907007c6df15ae9ca8d403c5d5f9b8d22b10126dccdb4d27a7b7f7ca4`，结论 `ACCEPT_STAGE17_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI120_STAGE17_DELIVERY.md`（SHA-256: `363afa4ffc8fa22a050d91ab23ee62b5d4d9e077d1fe9ceb17c925db8f1cb676`）。
  - 独立 QA 验收：`GI120_STAGE17_INDEPENDENT_QA.md`（SHA-256: `cdd371921830f54536efeee275a208f30eb530dd5ceb28686b54453fb22e6cfc`，结论 `PASS_STAGE17_MCP_GOVERNANCE`）。
  - 独立非作者评审：`GI120_STAGE17_INDEPENDENT_REVIEW.md`（SHA-256: `e4d08680d0e9877eeed9475d80850f91556d3408991f93a3d4b9e2c82d119f38`，结论 `ACCEPT_STAGE17_MCP_GOVERNANCE`）。

## 阶段 18（Batch 2 收官: Batch 2 前端工作室全套界面集成，2026-11-24）

- [x] **`GI-WO-120.04` 11 分区 Agent 工作室、MCP/联网搜索工具箱、ReAct 推理时间线与知识库父子分段/解析器配置**：
  - 落地纯 TS 工具库 `stage18StudioUtils.ts`（零 React/`@mui/*` 依赖，覆盖 11 分区定义、克隆助手生成、`extra_config` 无损合并、ReAct 轨迹聚合、`resolveScopeClearedApprovals` 会话/主号切换即刻清空高危审批态，以及父子分段尺寸/多解析器矩阵边界校验）。
  - 落地 `/admin/agents` **11 分区 Agent 工作室（`AgentStudioPage.tsx`）**：左侧列表展示并保护四大内置预设（禁用删除 + 提示）与一键“复制为自定义”；右侧涵盖身份、推理模型、提示词模板变量、模式、10 工具开关矩阵、知识库作用域、联网搜索、MCP 服务、护栏预算、输出格式与实时预览保存。
  - 落地 `/admin/toolbox` **MCP 与联网搜索工具箱（`ToolboxPage.tsx`）**：双页签集中管控 MCP 服务连接（只写掩码认证头、一键发现工具、行内 `read_only`/`confirm_before_write`/`auto` 策略切换）及联网搜索引擎配置与连通性测试。
  - 升级 `/chat`（`ChatWorkbenchPage.tsx` + `ReActTimeline.tsx`）：支持助手选择、可折叠 `thought`/`action`/`observation`/`tool_error`/`citation`/`approval_required` 推理时间线，以及 `confirm_before_write` 交互审批卡，且切换会话/主号时强制清空待审批状态。
  - 升级 `/admin/knowledge-base`（`KnowledgeBasePage.tsx`）：接入父子两级分段参数与按文件扩展名解析器路由矩阵（无损合并保存至 `parser_profile`）。
  - 全程保持 `backend/` 与 `go-backend/` **零改动**、全部 13 项冻结文件 SHA-256 零漂移，三重 `tsc` **`0/0/0`**、`vite build` 干净完成（零外网 CDN/字体泄漏）。
- [x] **治理与多角色审计矩阵（Batch 2 全面收官）**：
  - 契约冻结：`GI_WO_120_04_STAGE18_CONTRACT_20261124.md`（SHA-256: `418c1bbf8397ca287afaeaa1b5610cae0d365e2f086df02895a7f6c585c2016d`）。
  - 契约评审：`GI_WO_120_04_STAGE18_CONTRACT_REVIEW_20261124.md`（SHA-256: `5f76e9a5f959fa1926ebeac5b722af0b33c795d31cc805da27bb3941404fc9b6`，结论 `ACCEPT_STAGE18_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI120_STAGE18_DELIVERY.md`（SHA-256: `59e9c3a4d144bf42e7585e3aaa97dee4b49e59e28ba8052f160f0b3c97b48f02`）。
  - 独立 QA 验收：`GI120_STAGE18_INDEPENDENT_QA.md`（SHA-256: `03ce901c4ff54f51de7f663470f7e454e3ee79ae1999d6a58c3972e4ee48066e`，结论 `PASS_STAGE18_BATCH2_STUDIO`）。
  - 独立非作者评审：`GI120_STAGE18_INDEPENDENT_REVIEW.md`（SHA-256: `38c5a10706aac23f5903be481d29edecccfb75ab48af7b79b8fff14adae58ac3`，结论 `ACCEPT_STAGE18_BATCH2_STUDIO`）。

## 阶段 19（Batch 3 启幕: 作用域 API Key、REST 接口调试台与 B10 CSP 嵌入式问答组件，2026-11-24）

- [x] **`GI-WO-130.01` 作用域 API Key、REST Playground 与嵌入式问答组件（B10 Origin/CSP 治理）**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_api_keys_and_embed.py`（使用 `ADMIN_DATABASE_URL`，已接入第 22 号回滚用例）中落地 `api_keys` 与 `embed_widget_configs` 及 PG16/SQLite 双方言部分唯一索引（`uq_api_keys_active_name`、`uq_embed_widgets_active_slug`）与约束。
  - Go 控制面落地 `api_keys.go`（`gi_live_<32hex>` 仅存小写 SHA-256 哈希，明文仅创建时展示一次并由 `audit_redact.go` `gi[-_]live` + `NewRequestRedactor` 全链路脱敏）、`api_key_auth.go`（`X-API-Key` / `Bearer gi_live_*` 鉴权、撤销/过期/拥有者 `auth_version` 校验、`APIKeyRateLimiter` 每分钟限流 `429 RATE_LIMITED`、`EnforceAPIKeyKBScope` fail-closed 跨库阻断 `403 API_KEY_SCOPE_DENIED` 与 `docqa`/`generations` `ReadSnapshot` 绑定）、`embed_csp.go`（B10 `NormalizeOrigin`、`BuildFrameAncestorsCSP` 与无凭据信息泄露的 `/api/v1/embed/widgets/*`、`/embed/*` `frame-ancestors` + `X-Content-Type-Options: nosniff`）以及 `api_keys_native.go`（全局未加域鉴权 + `OpsWriteFreezeGuard` + 5 路径 SSRF 白名单 REST Playground）。
  - 前端落地纯 TS 助手 `developerPortalUtils.ts`、客户端 `developerPortalService.ts`、开放平台控制台 `DeveloperPortalPage.tsx`（密钥管理与一次性复制提示弹窗、内存暂态调试台、Embed 白名单配置）与独立轻量嵌入组件 `EmbedChatWidget.tsx`（`/embed/:widgetUid`）及离线单测 `stage19-developer-embed-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 19）**：
  - 契约冻结：`GI_WO_130_01_STAGE19_CONTRACT_20261124.md`（SHA-256: `06f2c2f6d9b58cd5c63ce8948b66a214264bf291086c799c1ea1a90f605f9606`）。
  - 契约评审：`GI_WO_130_01_STAGE19_CONTRACT_REVIEW_20261124.md`（SHA-256: `0a664197c86a171fdb532826b9885287ed5d612872ce122a8b3a44b35a99203a`，结论 `ACCEPT_STAGE19_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI130_STAGE19_DELIVERY.md`（SHA-256: `527cf0df7028e734a3fbfa4f16cae5688b455eab944a8717632c053d40d3d4d1`）。
  - 独立 QA 验收：`STAGE19_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `027e6cc3f064903614e13a5e8e5f7b6b953058523fa73328a5ad5a41ef5efcda`，结论 `PASS_STAGE19_APIKEYS_AND_EMBED`）。
  - 独立非作者评审：`GI_WO_130_01_STAGE19_CODE_REVIEW_20261124.md`（SHA-256: `81a566f01c6e998fce9fce16984bc2ab378a196c2ed759590d20016f3c525606`，结论 `ACCEPT_STAGE19_APIKEYS_AND_EMBED`）。

## 阶段 20（对外 MCP 服务契约、无依赖 CLI 工具与企业 IM 签名 Webhook 集成，2026-11-24）

- [x] **`GI-WO-130.02` 对外 MCP Server 端点、薄 CLI 工具契约与企业 IM 机器人接入框架**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_im_channels.py`（使用 `ADMIN_DATABASE_URL`，登记为第 23 号回滚用例）中新增 `im_webhook_channels`（含 `(provider, name)` 在 `deleted_at IS NULL` 下的双方言部分唯一索引 `uq_im_channels_active_name`）与 `webhook_nonces`（重放保护唯一索引 `uq_webhook_nonces_provider_channel_hash`）。
  - Go 控制面新增 `im_channels.go`（Webhook 签名密钥经 `EncryptModelAPIKey` AES-256-GCM 密文落盘、读接口脱敏预览、原子 `RecordWebhookNonceOnce` 防重放）、`mcp_outbound_native.go`（`/api/v1/mcp` 支持 POST JSON-RPC 2.0 与 GET SSE，提供 `list_knowledge_bases`、`search_kb` 及严格禁用任意 Cypher 注入 `400 RAW_CYPHER_FORBIDDEN` 的 `query_graph`，强制 `EnforceAPIKeyKBScope` + `ReadSnapshot` 读快照校验）与 `im_webhooks_native.go`（全局未加域渠道管理 `/api/v1/admin/im/channels*` + 严格按“启用校验 -> `±300s` 时间戳窗口 -> 常量时间签名对比 -> 原子 Nonce 落库”四步顺序的入站端点 `/api/v1/webhooks/im/{provider}/{channel_uid}`，失败即写入脱敏拒绝审计）。
  - Python 无状态适配与 CLI 层新增 `backend/services/im_adapters/`（零 `admin.*` 导入、零新增 FastAPI 路由，维持 `10/10` 内部路由清单）与零第三方依赖的 `scripts/gi_cli.py`（配合 `docs/CLI_CONTRACT.md` 支持非交互认证、知识库上传、构图轮询、问答与 MCP 探测）。
  - 前端新增纯 TS 助手 `integrationsUtils.ts`、未加域客户端 `integrationsService.ts`、三页签开放集成管理台 `IntegrationsPage.tsx`（`/admin/integrations`、侧边栏 `nav.item.integrations`）及离线单测 `stage20-integrations-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 20）**：
  - 契约冻结：`GI_WO_130_02_STAGE20_CONTRACT_20261124.md`（SHA-256: `15998848a6fd209f7da07a0e75f636dff2e74b79ee561d13b6a41f4783506206`）。
  - 契约评审：`GI_WO_130_02_STAGE20_CONTRACT_REVIEW_20261124.md`（SHA-256: `293572131a3b54504c3b19e0e80cb5d70b3de33c06109cf0b692fd36bfc2fb1a`，结论 `ACCEPT_STAGE20_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI130_STAGE20_DELIVERY.md`（SHA-256: `e7133283317d3f278f5b26aa5312b5c667929572f6efece6533d7bf32d6bb911`）。
  - 独立 QA 验收：`STAGE20_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `61bd347c7198b036c428d807c9b23c9e801299be815041d1de9af3b528c7e71e`，结论 `PASS_STAGE20_MCP_IM_CLI`）。
  - 独立非作者评审：`GI_WO_130_02_STAGE20_CODE_REVIEW_20261124.md`（SHA-256: `da6a5a029b8d4b2c5901afa35574886c39528c478534d923831f7c20c888a98a`，结论 `ACCEPT_STAGE20_MCP_IM_CLI`）。

## 阶段 21（知识库维基模式、沙盒制品中心与人工审批自动化编排，2026-11-24）

- [x] **`GI-WO-130.03` Wiki 知识库模式、安全沙盒制品中心与 HITL 定时 AI 自动化**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_wiki_artifacts_automations.py`（使用 `ADMIN_DATABASE_URL`，登记为第 24 号回滚用例）中落地 `wiki_pages`、`generated_artifacts`、`ai_automations` 与 `automation_runs`，涵盖双方言部分唯一索引（`uq_wiki_pages_active_kb_slug`、`uq_ai_automations_active_name`）及类型/状态约束（`ck_generated_artifacts_type`、`ck_ai_automations_schedule_type`、`ck_automation_runs_status`）。
  - Go 控制面落地 `wiki_artifacts_automations.go` 与 `wiki_artifacts_native.go`：Wiki 编译与阅读强制 `ReadSnapshot` 固定并追踪每篇源文档的 `delete_epoch`（`source_epochs_json`），源文档删除或版本推进自动标记 `is_stale=true` 且绝不复活已删声明；Artifacts 全量返回 `X-Content-Type-Options: nosniff` 及所有权隔离；AI 自动化严格执行原子租约栅栏（`AcquireAutomationLease` / `lease_epoch++` / `409 LEASE_HELD`）、双路写冻结拦截（HTTP `OpsWriteFreezeGuard` 返回 `503` 与后台调度记录 `skipped_write_freeze`）以及写动作强制 `pending_approval` + SHA-256 审批令牌与不可绕过写冻结的人工审批接口。
  - Python 无状态领域模块新增 `backend/services/wiki_compiler.py` 与 `backend/services/automation_scheduler.py`（零 `admin`/`fastapi`/`sqlalchemy` 导入、零新增 FastAPI 路由，维持 `10/10` 内部路由契约）。
  - 前端新增纯 TS 助手 `stage21WorkspaceUtils.ts`、客户端 `stage21WorkspaceService.ts`、三大工作台 `WikiKBPage.tsx`（`/admin/wiki`）、`ArtifactsCenterPage.tsx`（`/admin/artifacts`，HTML/SVG 严格运行于 `<iframe sandbox="" referrerPolicy="no-referrer">` 无脚本沙盒内）与 `AutomationsPage.tsx`（`/admin/automations`，含人工待批收件箱）及离线测试 `stage21-wiki-artifacts-automations-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 21）**：
  - 契约冻结：`GI_WO_130_03_STAGE21_CONTRACT_20261124.md`（SHA-256: `8b5db257f5695bd4027c7cfc44fe4a6a73d38e24d5962059fda1f0d8c94f5b44`）。
  - 契约评审：`GI_WO_130_03_STAGE21_CONTRACT_REVIEW_20261124.md`（SHA-256: `ed33e5f7e4f8d769545aedfb9ce61903236b449ab524efa4c572faa3f6c828a2`，结论 `ACCEPT_STAGE21_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI130_STAGE21_DELIVERY.md`（SHA-256: `113851ec1a50e02b8ec128d150be66acc8e8cd478beef02dbefe37d60aa56e37`）。
  - 独立 QA 验收：`STAGE21_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `d01a22434bb5ef14841d0b95fa6ab337641afbf059fb5602fba4d5c40be2fb6d`，结论 `PASS_STAGE21_WIKI_ARTIFACTS_AUTOMATIONS`）。
  - 独立非作者评审：`GI_WO_130_03_STAGE21_CODE_REVIEW_20261124.md`（SHA-256: `6d075654d7ff898658501b8685fb46f71ec2072ecb8ffb4a6a2bd36f9588a8b7`，结论 `ACCEPT_STAGE21_WIKI_ARTIFACTS_AUTOMATIONS`）。

## 阶段 22（Batch 3 收官: 共享协作空间与跨会话长期记忆中心，2026-11-24）

- [x] **`GI-WO-130.04` 共享空间（邀请码协同 ACL）与跨会话长期记忆中心**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_spaces_and_memory.py`（使用 `ADMIN_DATABASE_URL`，登记为第 25 号回滚用例）中落地 `shared_spaces`、`space_members`、`space_invites`、`space_resources` 与 `user_memories`，含双方言部分唯一索引（`uq_shared_spaces_active_owner_name`、`uq_space_resources_active_unique`）、仅存储 SHA-256 哈希邀请码（`uq_space_invites_code_hash`）及全套约束。
  - Go 控制面新增 `shared_spaces.go`（`gi_inv_` 邀请码一次展示与 `audit_redact.go` / `NewRequestRedactor` 全链路脱敏、原子 `used_count < max_uses` 兑码、实时 `RevokeSpaceMember` 递进 `grant_version++`、严格按 `user_id` 隔离的个人长期记忆 CRUD 与 JSON 导出）及对 `read_snapshot.go` / `qa_scope.go` 的纯增量扩展（零触碰 13 项冻结文件、零默认 KB 回退、撤权即刻返回 `403 KB_ACCESS_DENIED`），并上线 `spaces_memory_native.go`（`/api/v1/spaces*`、`/api/v1/memories*` 及带 `X-Content-Type-Options: nosniff` 的 `/api/v1/memories:export`，全面受 `OpsWriteFreezeGuard` 保护）。
  - Python 服务层新增无状态 `backend/services/memory_service.py`（零 `admin`/`fastapi`/`sqlalchemy` 导入、零新增路由维持 `10/10` 清单）并在 `backend/services/read_snapshot.py` 增量补充 `verify_space_grant_snapshot`。
  - 前端新增纯 TS 助手 `stage22CollaborationUtils.ts`、客户端 `stage22CollaborationService.ts`、协作空间控制台 `SharedSpacesPage.tsx`（`/admin/spaces`，含一次性邀请码复制弹窗）与个人记忆中心 `MemoryCenterPage.tsx`（`/admin/memories`，含严格个人私有提示、审核/归档/编辑/删除/JSON 导出）及离线测试 `stage22-spaces-memory-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 22 · Batch 3 全面收官）**：
  - 契约冻结：`GI_WO_130_04_STAGE22_CONTRACT_20261124.md`（SHA-256: `ed646d149596ee095bfbab4cd5ab65e6c5c2b9a1a615537180b5171b97da740e`）。
  - 契约评审：`GI_WO_130_04_STAGE22_CONTRACT_REVIEW_20261124.md`（SHA-256: `5ddd83b91a62213a28587a92bddd2e4bc928b253bc960537faf9a797c613da3d`，结论 `ACCEPT_STAGE22_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI130_STAGE22_DELIVERY.md`（SHA-256: `83a43aa4e5af2e452fcffaf6d779b68cd67a60e5aab1eea7b195cb9a21d8cd01`）。
  - 独立 QA 验收：`STAGE22_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `00439bf5969d7b718f93217739114ae1aea61be93c93700f46e7bed4531f3d4a`，结论 `PASS_STAGE22_SPACES_AND_MEMORY`）。
  - 独立非作者评审：`GI_WO_130_04_STAGE22_CODE_REVIEW_20261124.md`（SHA-256: `e25b00be6e448c54be7bb87268fe91f264d1a8dd9e6e428275f4f50b31769018`，结论 `ACCEPT_STAGE22_SPACES_AND_MEMORY`）。

## 阶段 23（Batch 4 启幕: 可插拔文档解析引擎中心 — 本地私有 / 云端 API 与单文件对比，2026-11-24）

- [x] **`GI-WO-140.01` 独立文档解析引擎中心（MinerU 本地私有化 / 云端 API / 降级策略与对比）**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_parser_engines.py`（使用 `ADMIN_DATABASE_URL`，登记为第 26 号回滚用例）中落地 `admin_parser_engines`，幂等预置 `builtin-native-default`（受 `409 CANNOT_DELETE_BUILTIN_ENGINE` 保护），包含双方言部分唯一索引（`uq_admin_parser_engines_active_name`、`uq_admin_parser_engines_single_default`）及模式/策略/超时约束。
  - Go 控制面落地 `parser_engines.go`（密钥经 `EncryptModelAPIKey` AES-256-GCM 密文落盘、空白保留原密文、`clear_api_key` 显式清除、单事务切换默认引擎）与 `admin_parsers_native.go`（`/api/v1/admin/parsers*` 全局未加域鉴权 `400 INVALID_SCOPE` + `OpsWriteFreezeGuard` + 模式感知 SSRF 校验：`cloud_api` 严禁内网/回环，`local_self_hosted` 允许局域网但无条件封禁 `169.254.169.254` / `fe80::/10` 等元数据地址，零 `docker.sock` 或宿主机 shell 执行，并提供 `<= 2 MiB` 有界单文件对比 `/compare` 及 `fallback_native`/`strict_fail` 策略）。
  - Python 与部署层新增纯标准库无状态助手 `backend/services/parser_registry_helper.py`（零 `admin`/`fastapi`/`sqlalchemy` 导入，维持 `10/10` 内部路由清单）与独立私有部署模板 `docker/docker-compose.parser-mineru.yml`。
  - 前端新增纯 TS 助手 `parserEngineUtils.ts`、未加域客户端 `parserEngineService.ts`、三页签控制台 `ParserEnginesPage.tsx`（`/admin/parsers`：引擎管理、单文件实时对比、Docker Compose 部署指南）及离线单测 `stage23-parser-center-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 23）**：
  - 契约冻结：`GI_WO_140_01_STAGE23_CONTRACT_20261124.md`（SHA-256: `a2a4241b12bbc88f0069c78652d946acd489f662abe2a33b55e03a34fec44ee5`）。
  - 契约评审：`GI_WO_140_01_STAGE23_CONTRACT_REVIEW_20261124.md`（SHA-256: `a75587eadbf3b2150f29a210b37240cf5264ca75b98d33e016aaead99f5352f0`，结论 `ACCEPT_STAGE23_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI140_STAGE23_DELIVERY.md`（SHA-256: `4a6d27bc240336892f6cd028a4a8f98b000e01f03e63859384cfd6c64ff75cf9`）。
  - 独立 QA 验收：`STAGE23_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `f48a693d20105ca8909d196119ead7952b52348a228dd562fdde89956ad840aa`，结论 `PASS_STAGE23_PARSER_CENTER`）。
  - 独立非作者评审：`GI_WO_140_01_STAGE23_CODE_REVIEW_20261124.md`（SHA-256: `f5a0affa923c2d2780188223e2cbe27b6a5bc08ed3c6f99b717cda4a744853e0`，结论 `ACCEPT_STAGE23_PARSER_CENTER`）。

## 阶段 24（Ed25519 离线商业授权引擎与只读宽限期治理，2026-11-24）

- [x] **`GI-WO-140.02` Ed25519 离线商业授权、功能开关与配额引擎**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_license_state.py`（使用 `ADMIN_DATABASE_URL`，登记为第 27 号回滚用例）中落地 `system_license_state`（含 `uq_system_license_state_key` 单态唯一约束及版本/宽限期检查约束）。
  - Go 控制面落地 `license_engine.go`（标准库 `crypto/ed25519` 离线验签 `GI1.<payload>.<sig>`，运行态仅含公钥零私钥，支持 `GRAPHINSIGHT_LICENSE_PUBLIC_KEY`、主机指纹防迁移、`unlicensed -> active -> grace_readonly -> expired` 生命周期与配额/特性判定）及独立签发工具 `cmd/licensegen/main.go`（`keygen` / `sign` / `verify`）。
  - Go 接口层落地 `admin_license_native.go`：公开 `GET /api/v1/system/license` 仅透出无敏版本与功能开关（零令牌/零客户名/零指纹 + `X-Content-Type-Options: nosniff`），管理接口 `/api/v1/admin/license*` 执行全局未加域鉴权（`400 INVALID_SCOPE`）与 `GI1.*` 审计全链路脱敏，且续期激活 `/activate` 豁免宽限期与写冻结死锁。
  - 前端新增纯 TS 助手 `licenseUtils.ts`、未加域客户端 `licenseService.ts`、授权许可工作台 `LicensePage.tsx`（`/admin/license`：设备指纹复制、实时配额进度条、功能开关矩阵、离线预检与激活）及离线单测 `stage24-license-engine-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 24）**：
  - 契约冻结：`GI_WO_140_02_STAGE24_CONTRACT_20261124.md`（SHA-256: `da8d6ab1391f0f402ca33853d67d56c2eeaf299042a967a475df1d64e6a23bf0`）。
  - 契约评审：`GI_WO_140_02_STAGE24_CONTRACT_REVIEW_20261124.md`（SHA-256: `366f5e945f2e405e73e08ed373102403523924d8db28c125015fadb057378863`，结论 `ACCEPT_STAGE24_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI140_STAGE24_DELIVERY.md`（SHA-256: `d33c14309764526d3668e3a403cf2a48b02dc600439d5830c70b6126ed0335b0`）。
  - 独立 QA 验收：`STAGE24_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `354882c82038bf60c7eceadb98940ab418cbf85ba80bcd46da36e7f4ca574ca6`，结论 `PASS_STAGE24_LICENSE_ENGINE`）。
  - 独立非作者评审：`GI_WO_140_02_STAGE24_CODE_REVIEW_20261124.md`（SHA-256: `91e5f44fcdea35fce9598312694cb8b64d027d62fadc40ed4f9f6c6db3a210d0`，结论 `ACCEPT_STAGE24_LICENSE_ENGINE`）。

## 阶段 25（动态白标 OEM 品牌管理与 SVG 安全净化中心，2026-11-24）

- [x] **`GI-WO-140.03` 动态白标 OEM 品牌设置（自定义 Logo / Favicon / 配色与嵌入式组件继承）**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_branding_config.py`（使用 `ADMIN_DATABASE_URL`，登记为第 28 号回滚用例）中落地 `system_branding_configs`（单态唯一约束 `uq_system_branding_key`）。
  - Go 控制面落地 `branding_config.go`（分级容量上限、光栅/ICO 魔数校验、严苛 `#RRGGBB` 色彩校验与 fail-closed SVG XSS 净化：阻断 `<script>`、`<foreignObject>`、`<iframe>`、`on*=` 事件及外部链接）与 `admin_branding_native.go`（公开无敏 `/api/v1/public/branding*` 在输出 SVG 时强制下发 `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` + `nosniff`；管理端 `/api/v1/admin/branding*` 强制全局未加域鉴权 `400 INVALID_SCOPE`、`OpsWriteFreezeGuard` 及 Stage 24 `white_label` 授权门禁 `403 LICENSE_FEATURE_DISABLED` / `403 LICENSE_READONLY_GRACE`）。
  - 前端新增纯 TS 助手 `brandingUtils.ts`、未加域客户端 `brandingService.ts`、全局上下文 `BrandingContext.tsx`（实时同步 `document.title`、Favicon 与 CSS 品牌色变量）、白标管理台 `BrandingPage.tsx`（`/admin/branding`），并在 `AdminAuthLayout`、`AdminLayout`、`TopBar` 与 `EmbedChatWidget` 完成全链路动态品牌继承及离线单测 `stage25-whitelabel-branding-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 25）**：
  - 契约冻结：`GI_WO_140_03_STAGE25_CONTRACT_20261124.md`（SHA-256: `63ed348202fd66047fbae22b8f2f6d18c1b7106dac73dd67f5ea741545212430`）。
  - 契约评审：`GI_WO_140_03_STAGE25_CONTRACT_REVIEW_20261124.md`（SHA-256: `68a71822b2540e7cec226b386ddd686f1dd278e27e5b5ee3a46f578bef1cd9d6`，结论 `ACCEPT_STAGE25_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI140_STAGE25_DELIVERY.md`（SHA-256: `144dd52e1ee56547cae37491ace6da76e81a2837883723328226f9c87cc655c0`）。
  - 独立 QA 验收：`STAGE25_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `a013b08a0efa803510735d611388beaf48b3677214b29e80b3a89fe0cc8f6eb1`，结论 `PASS_STAGE25_WHITELABEL_BRANDING`）。
  - 独立非作者评审：`GI_WO_140_03_STAGE25_CODE_REVIEW_20261124.md`（SHA-256: `57f9e62ba6efe52bd5f1884ab69c0d80ae0cb0b2bc66d89724d431e0add443eb`，结论 `ACCEPT_STAGE25_WHITELABEL_BRANDING`）。

## 阶段 26（Batch 4 收官: 工作台/管理中心双模式导航、快速上手引导与召回测试/切片微调，2026-11-24）

- [x] **`GI-WO-140.04` 导航双模式精简、3 步引导卡、在线召回测试台与单切片微调**：
  - 数据库层在 `backend/admin/models.py` 与可逆迁移 `backend/admin/migrate_chunk_overrides.py`（使用 `ADMIN_DATABASE_URL`，登记为第 29 号回滚用例）中落地 `chunk_overrides`（`uq_chunk_overrides_kb_doc_chunk`），全程零修改 `chunk_revisions` 表结构。
  - Go 控制面新增 `chunk_overrides.go`（`<= 64 KiB` 内容微调、`<= 20` 补充问法、`is_enabled` 启停与原文恢复）、增量扩展 `document_chunks.go`（平滑叠加切片微调态）及 `chunk_overrides_native.go`（`handlers.go` 在通用文档删除路由前优先匹配 `isChunkOverridePath`，确保 `DELETE /api/documents/{doc_id}/chunks/{chunk_id}` 仅清除切片覆盖绝不误删父文档，严格校验 `kb:write`、live `auth_version`、`X-KB-ID`、`OpsWriteFreezeGuard` 及不可变审计留痕）。
  - 前端新增纯 TS 助手 `stage26UxRecallUtils.ts`，升级 `AdminLayout.tsx` 为「工作台 / 管理中心」双模式侧边栏切换器（缩短同屏导航长度并精简分组文案），在 `DashboardPage.tsx` 新增可关闭的「3 步快速开始」引导卡，并在 `KnowledgeBasePage.tsx` 上线「在线召回测试」页签（对接 `/api/v1/admin/qa/retrieval-diagnostics` 展示多路召回分值）与切片审查抽屉内联微调/启停/恢复原文能力及离线单测 `stage26-ux-recall-chunks-offline.test.cjs`。
- [x] **治理与多角色审计矩阵（Stage 26 · Batch 4 全面收官）**：
  - 契约冻结：`GI_WO_140_04_STAGE26_CONTRACT_20261124.md`（SHA-256: `9a35f68263129166fca7a13dc6f8c3584b3574c6d65457f48241354611046bf7`）。
  - 契约评审：`GI_WO_140_04_STAGE26_CONTRACT_REVIEW_20261124.md`（SHA-256: `adbe0f46a569450185b213426159c1ba72b72e9fb7564d715e976864c66ed5c5`，结论 `ACCEPT_STAGE26_CONTRACT_FOR_IMPLEMENTATION`）。
  - 作者交付：`GI140_STAGE26_DELIVERY.md`（SHA-256: `4c003d6b4a1a4cf906e85737bab3899d745ee65f05dbfc6fbb2123f5af961ae6`）。
  - 独立 QA 验收：`STAGE26_INDEPENDENT_QA_REPORT_20261124.md`（SHA-256: `550a16df00e0c175145e4dd8dadd9f60954818c8c1defd8cba10ed9d29137b7d`，结论 `PASS_STAGE26_UX_RECALL_CHUNKS`）。
  - 独立非作者评审：`GI_WO_140_04_STAGE26_CODE_REVIEW_20261124.md`（SHA-256: `067f8f881920e96ca2dc89f3a0fed53d93c04bd6522611818d766f9f5e6b470a`，结论 `ACCEPT_STAGE26_UX_RECALL_CHUNKS`）。
