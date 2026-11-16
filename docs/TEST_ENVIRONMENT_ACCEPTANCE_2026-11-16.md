# 测试环境整治与 M5 状态核实（2026-11-16）

这是本次范围的最新证据入口。旧路线、Backlog、知识库规划及 M5 历史报告中日期早于本记录的“当前”只描述当时基线；原始历史记录保留，不据此认定本轮通过。运行方法见 [环境说明](TEST_ENVIRONMENT.md)。

## 代码与证据身份

初始 HEAD：`007ae3cd926de42dcaea4f3fac1f85d01606c924`。测试栈实现提交：`36c8d721a12e2c11383df2d392a268ffc8316d88`（`test(infra): add disposable repeatable regression stack`）。正式双轮测试 HEAD：`ed5de1cebdb0cbdf9146ab1f92a0dbb71f14944a`（含首轮文档同步），两轮 `dirty=false`。本记录最终补齐结果属于后续纯文档提交，不改变已测试代码。早期探索批次按其 `summary.json` 的真实 HEAD/dirty 追溯，不冒充最终双轮。未 push。

| 批次 / 入口 | 退出码与数量 | 证据位置 | 结论 |
| --- | --- | --- | --- |
| `scripts/test-stack.sh --profile offline --repeat 2`，`20261116t031011-959abd` | 两轮 exit 0；每轮 5 个 M5 脚本通过，0 失败、0 跳过；A 148 / B0 242 个原生检查标记，dual-write 23 / revision 23 / Gate 0 14 个断言或场景 | `artifacts/tests/offline/20261116t031011-959abd-batch.json`，每轮 `logs/` | 隔离测试通过；SQLite + Neo4j/Milvus 替身，不是三引擎生产取证 |
| 首次 `full --repeat 2`，`20261116t031626-ae4140` | 总 exit 1；首轮 stack-up exit 124（镜像下载超时），第二轮排查时中断；业务 E2E 未执行，不计通过 | `artifacts/tests/full/20261116t031626-ae4140-batch.json`、两轮 `summary.json` | 失败/未执行保留；首轮 cleanup 容器/卷/网络零残留 |
| `go test -json ./internal/adminstore ./internal/httpserver -run 'Test(Reindex\|GroupReindex\|EnqueueReindex\|AdminJobCreateRoute\|WriteAdminJobMutation)' -count=1` | exit 0，24 passed / 0 failed / 0 skipped（含子用例）；存储替身 | `artifacts/tests/go-contract/20261116/results.jsonl` | Go 入口与去重合同隔离验证，不是 P6 真 PG 集成 |
| nvm Node 22.22.2 `npm run build`（代码 `36c8d72`） | exit 0 | `artifacts/tests/frontend-build/20261116/build-final.log`、`summary.json` | 构建通过，不是业务验收 |
| `backend/.venv/bin/python backend/tests/check_e2e_preflight_unit.py`（正式双轮子步骤） | 每轮 exit 0，5 passed / 0 failed / 0 skipped | 正式两轮 `logs/preflight-negative-contracts.log` | 缺 ID、空目录、无关 active、归档 KB 拒绝，目标 active 接受 |
| 完整栈探索通过，`20261116t034822-82d6b5` | exit 0；E2E 8 passed / 0 failed / 0 skipped，重索引真实三引擎对齐、重提交复用、清理通过 | `artifacts/tests/full/20261116t034822-82d6b5-1/summary.json`、`logs/reindex-live.log`、`logs/real-service-readback.log`、`secret-scan.log` | 证明专用栈链路；之后补充严格 KB 选择、版本记录、Go 合同及自动脱敏门禁，需正式双轮复验 |
| `scripts/test-stack.sh --profile full --repeat 2`，正式批次 `20261116t035738-0d6f24`，HEAD `ed5de1c` | 总 exit 0；两轮各 exit 0，35 个步骤通过、0 失败、0 跳过；各轮 E2E 8/0/0，Go 24/0/0，KB 合同 5/0/0，M5 五脚本均 exit 0 | [批次摘要](../artifacts/tests/full/20261116t035738-0d6f24-batch.json)、[第一轮](../artifacts/tests/full/20261116t035738-0d6f24-1/summary.json)、[第二轮](../artifacts/tests/full/20261116t035738-0d6f24-2/summary.json) | 独立干净栈连续执行通过；真实三引擎、Go/Python 已取证，模型为本地 HTTP 替身；责任签认与生产验收仍待确认 |

计数单位分开：M5 A/B0 的 ✓ 是脚本原生检查标记；Go 数量含子用例；Playwright 按 test case 计。不能把断言数量与用例数量相加宣称总通过数。

## 正式双轮的独立性与服务证据

正式两轮分别使用环境 `gi-test-20261116t035738-0d6f24-1` / `gi-test-20261116t035738-0d6f24-2`、不同 KB UUID、九个不同宿主回环端口及各自私有存储目录；完整值见各轮摘要。两份 `source-manifest.json` 完全一致，文件 SHA-256 均为 `4887bf8a9da795ad032f8c6f36c51edc62fa253365f6b6fefbcc82a2b629b131`。

下列相对证据均位于两个正式轮次目录，全部对应 HEAD `ed5de1c`；各步骤 exit 与预期值均记录在 `summary.json`：

| 证据 | 两轮实际结果 | 能证明的边界 |
| --- | --- | --- |
| `logs/fresh-services.log`，exit 0 | PostgreSQL 16.16 / Neo4j 5.26.26 / Milvus pkg/v2.5.4；`pg_tables=0 neo4j_nodes=0 milvus_collections=0 storage_files=0` | 各轮启动时为干净专用业务环境；不依赖上轮数据 |
| `logs/seed.log`、`logs/seed-idempotent.log`、`logs/preflight.log`，均 exit 0 | 同一轮专用 active KB seed 幂等且可访问 | 专用 KB 前置条件真实满足 |
| `logs/preflight-missing-kb.log`，exit 1（预期 1） | 指向不存在 KB 时明确失败 | 前置条件缺失不能被计为通过或跳过业务用例 |
| 五个 M5 `logs/check_*.log` 与 `network/`，均 exit 0 | 每轮原生检查 A148 / B0 242 / dual23 / revision23 / Gate0 14；网络护栏加载且无违规 | SQLite/替身合同通过；不冒充真实 backfill 或共享 Gate0 |
| `logs/reindex-live.log`，exit 0 | 真实 Go 入队、Python worker、PG/Neo4j/Milvus revision/text 对齐；每轮 aligned_chunks=1、重提同 job ID、queued_rows=1 | 专用栈真实重索引及任务幂等；stale 由 SQL 夹具制造，不证明编辑 API |
| `e2e/results.json`、`e2e/html/`、`logs/e2e.log`，exit 0 | 每轮 8 passed / 0 failed / 0 skipped / 0 flaky，逐项错误和原因在 JSON | 登录、后台浏览、上传→建图→问答→trace→删除、布局等现有必跑流程 |
| `logs/real-service-readback.log`，exit 0 | build/reindex job 均 succeeded 且有 trace_id；专用文档、图节点和向量行均清零 | 任务收敛与删除读回；问答以本地模型替身 `llm_success` 为门禁 |
| `logs/stack-down.log`、`logs/cleanup-{containers,volumes,networks}.log`，均 exit 0 | 容器/卷/网络零残留，`cleanup.errors=[]`、`runtime_removed=true` | 仅回收各轮专用资源；日志与报告保留 |
| `logs/artifact-secret-scan.log`，exit 0 | 每轮 findings=0 | 凭证/JWT/DSN/bcrypt 与本轮实际凭证扫描通过；HTML 仅豁免低置信赋值形态扫描 |

## 状态矩阵：实现、隔离、真实服务、待验收

所有行均关联上表代码身份及相应证据入口；“实现”指源码事实，不代表共享环境业务完成。待研发、运维、测试开发分别确认的事项见末节。

| 项目 | 已实现（源码） | 本轮隔离测试 | 本轮真实服务 | 待验收 / 边界 |
| --- | --- | --- | --- | --- |
| 独立栈与统一入口 | `docker-compose.test.yml`、`scripts/test-stack.sh` / `test_stack.py` | offline 双轮及正式 full 内合同均通过 | 正式完整入口双轮 exit 0，清理零残留 | 技术执行条件满足；责任签认待确认，不能升级为生产 CLOSED |
| 专用 KB seed / 自证 / E2E | `seed_e2e_local_stack.py`、`check_e2e_preflight.py`、业务/后台/布局 spec；必须 E2E_KB_ID | 每轮 5 个 KB 负向/正向场景通过 | 正式双轮 seed + HTTP + E2E 各 8/0/0 | 没有可访问专用 active KB 必须失败，不能 skip |
| M5-A revision/backfill | `migrate_chunk_revisions.py`、`migrate_jobs_targets_hash.py`、`backfill_chunk_revisions.py`、`chunk_revision_lifecycle.py` | 每轮 A 148、revision 23；入口和 exit 见上表 | 正式双轮空 PG 建表/迁移及建图 revision 对齐通过；真实 backfill 未取证 | 共享 backfill、全 KB C3、v2/v3 迁移未取证 |
| M5-B0 worker / CAS | `job_runtime.py`、`chunk_projection_reindex.py`、`chunk_projection_state.py` | 每轮 B0 242；SQLite + 外部投影替身 | 正式双轮 `reindex-live` exit 0，双投影 indexed/1 且真实读回一致 | Chunk.text/revision 与向量投影；不包含实体/关系重新抽取 |
| Go 专用重索引 API | `admin_jobs_native.go` 的 `/api/v1/admin/jobs/reindex-chunks`、`adminstore/reindex_queue.go` | 每轮 Go 24；入队/作用域/目标合法性/去重合同 | 正式双轮 HTTP → worker → 三引擎与重提同 ID 验证通过 | 已实现专用入口；通用 job 白名单仍无 `reindex_chunks`，两者不能混同 |
| S1 dual-write / Gate 0 | `vector_store.py`、`report_m5_c3_inventory.py` | dual-write 23、Gate 0 14 | 本轮 S1 / 共享 Gate 0 未取证 | 测试栈只写自身 v3，未改共享 v2/v3、未进入 S2 |
| M5-B1 其余能力 | 本次静态核对未发现公开 Chunk 读/PATCH/rollback 或 `reindex-document` 路由；前端 JobType 含 `reindex_chunks` 但无创建界面 | 相关入口非生产完成证明 | 未取证 | 设计契约不等于实现；研发确认业务完成状态 |
| 知识库 M1–M4 | `KnowledgeBase/KnowledgeBaseDocument` 模型、Go KB 路由、scope helper 已存在 | 本轮只认明确执行过的测试 | 2026-09-29 历史验收保留，本轮不可直接沿用 | 全量双 KB 权限矩阵未重跑，不能从单 KB E2E 推断全量验收 |

## 历史 E2E 现象复核

原始 `artifacts/tests/legacy-root-logs/e2e/.e2e_run.log` 末尾为 `3 passed / 2 failed / 3 skipped`；其中一项错误是没有可访问 active KB，另一项为后台页面选择器失败。相邻历史日志存在不同结果甚至追加多段运行，不可取最后一个绿色摘要替代独立批次证据。

本轮静态确认旧种子与 E2E 均选择任意 active KB；已改为绑定相同 E2E_KB_ID，并以空目录、错误 ID、其它 active KB 等负向合同复现拒绝行为。正式双轮真实专用栈均为 8/0/0，未再出现缺 active KB 或旧后台选择器失败；错误 KB ID 的真实 HTTP 预检均按预期 exit 1。该结论只覆盖本次新建专用环境；共享 dev 账号与 KB 当前状态未取证，不据历史记录推断。

## 运行发现与处理

- 镜像：Docker Hub 直连失败，改从 `cache.qs.al` 拉取 PostgreSQL 16、Neo4j 5.26.26、Milvus 2.5.4；固定三镜像 digest，下载记录在 `artifacts/tests/image-pull/20261116/`。
- `20261116t034041-b53a11`：公共 Playwright 缓存被其它项目安装回收，browser 预检 exit 1，业务未执行。已使用 GraphInsight 专用缓存。
- `20261116t034350-916abb`：三引擎/空库/seed/HTTP 均通过，首次建图因空 Milvus 尚无 v3 collection 被版本守卫拒绝，reindex-live exit 1；资源清理通过。现复用 `ensure_collection` 在 worker 启动前建专用 v3 collection，随后探索轮通过。未削弱生产 schema 守卫。
- IDE Node prefix 抢占 nvm PATH：入口只在自身进程移除 prefix 并把 NVM_BIN 放首位，验证实际 Node 22.22.2。宿主 npm 实测 11.19.1，与 AGENTS.md 的期望 10.x 不同；本轮构建通过但未擅自变更全局 npm，保留环境差异供运维确认。

## 历史冲突修正与责任确认

| 文档冲突 | 修正口径 | 责任 |
| --- | --- | --- |
| 知识库规划首页“M1 未开始”与 P0 2026-09-29“M1–M4 已完成” | 标明两者历史日期；当前实现与本轮证据以本矩阵为准，不覆盖历史 | 业务完成状态：研发待确认 |
| P0 契约“待纳入 Git 审计链” | 当前文件已被 Git 跟踪；原记录作为历史，不再作为当前事实 | 研发 / 文档维护待确认 |
| 路线/Backlog “M5-B1 全冻结”与 Wave 8/9 专用 API 已实现 | 拆分“专用 reindex-chunks 已实现”和“Chunk 编辑、rollback、reindex-document 待验收/未实现” | 研发待确认 |
| 历史阶段 6 / 发布基线 done | 只指当次记录环境，不自动继承至本次隔离栈或腾讯知识库对标开发基线 | 测试开发待确认 |
| M5 设计 409 JOB_409 与实现 400 JOB_MAX_RETRIES_REACHED | 保留设计意图并标注源码当前错误映射；本次未更改生产契约 | 研发需确认是否调整契约或另立实现项 |
| 路线/Backlog 的旧机器绝对路径链接 | 可定位的五处引用改为相对路径；两份缺失历史报告明确标注缺失、未取证，保留历史描述 | 历史证据补档待原维护者确认 |
| 环境健康与业务闭环混淆 | 分离 Docker/健康自证、三引擎读写、E2E、未验证边界 | 环境事实：运维；测试结论：测试开发待签认 |

本记录由协作代理依据实际代码与命令结果整理，不能冒充研发、运维或测试开发人员签字。历史 PR/push/远端 CI 状态本轮未查询，不作新的远端结论。

## 已同步文档与剩余差异

本轮更新以下 11 份文档；均关联本记录的提交、入口、退出码和证据矩阵，历史正文保留：

1. [路线清单](ENTERPRISE_ROADMAP_CHECKLIST.md)：历史勾选边界、M5 专用 API 状态、正式双轮证据。
2. [实施 Backlog](ENTERPRISE_IMPLEMENTATION_BACKLOG.md)：新增 TEST-ENV-001，拆分技术通过与责任验收。
3. [测试环境说明](TEST_ENVIRONMENT.md)：独立资源、端口、执行链、必跑策略与归档。
4. [本验收记录](TEST_ENVIRONMENT_ACCEPTANCE_2026-11-16.md)：唯一当前矩阵、实际双轮结果、失败批次和未验证边界。
5. [知识库实施规划](KNOWLEDGE_BASE_CATALOG_IMPLEMENTATION_PLAN.md)：标注 2026-09-27 历史基线，纠正以旧缺口推断当前状态。
6. [知识库 P0 契约与缺口审计](KNOWLEDGE_BASE_P0_CONTRACT_AND_GAP_AUDIT.md)：历史 M1–M4 与本轮证据分开，纠正 Git 跟踪状态。
7. [后台 API 契约](ENTERPRISE_BACKEND_API_SPEC.md)：专用 reindex-chunks 与通用任务白名单的实际区别。
8. [M5 Chunk Revision 设计](ENTERPRISE_M5_CHUNK_REVISION_DESIGN.md)：实现/设计边界及 409/400 契约差异。
9. [M5 A/B 重索引依赖规划](ENTERPRISE_M5AB_REINDEX_DEPENDENCY_PLAN.md)：B1 已实现部分与剩余编辑能力拆分。
10. [Wave 4 历史审计包](ENTERPRISE_M5_WAVE4_AUDIT_PACKAGE_2026-10-05.md)：保留历史，链接最新状态。
11. [M5-B0 历史验收](ENTERPRISE_SPRINT_M5B0_ACCEPTANCE_2026-10-02.md)：保留历史，链接最新状态。

尚未解决的差异：历史 `ENTERPRISE_PERFORMANCE_BASELINE.md` 与 `ENTERPRISE_RELEASE_DRY_RUN_2026_06_07.md` 当前仓库缺失，需原维护者补档，不能作本轮证据；研发需确认重试上限错误的 409/JOB_409 设计与 400/JOB_MAX_RETRIES_REACHED 实现采用哪份契约；运维需确认宿主 npm 11.19.1 与约定 10.x 的差异；研发确认业务完成范围，运维确认环境事实，测试开发签认测试结论。技术证据和文档同步已完成，人工签认尚未完成。未实现或未取证的 Chunk 编辑/rollback、真实 backfill、共享 Gate0/S1/S2、全量权限和外部模型质量不得由本次结果代替。

共享 dev 未启动、重启、迁移、清空、重建或写入；未操作生产。最终即使专用栈全绿，也只能认定本范围隔离回归基线，不能宣布共享生产 CLOSED。真实外部模型、对标腾讯知识库的功能覆盖与质量、性能容量、全量权限回归属于未验证边界。
