# 测试环境整治与 M5 状态核实（2026-11-16）

这是本次范围的最新证据入口。旧路线、Backlog、知识库规划及 M5 历史报告中日期早于本记录的“当前”只描述当时基线；原始历史记录保留，不据此认定本轮通过。运行方法见 [环境说明](TEST_ENVIRONMENT.md)。

## 代码与证据身份

初始 HEAD：`007ae3cd926de42dcaea4f3fac1f85d01606c924`。测试栈实现提交：`36c8d721a12e2c11383df2d392a268ffc8316d88`（`test(infra): add disposable repeatable regression stack`）。早期探索批次在初始 HEAD + dirty 工作树执行，各批次 `summary.json` 记录真实 HEAD/dirty，`source-manifest.json` 记录实际执行源码 SHA-256。未 push。最终连续两轮证据待下表补齐；探索轮不冒充最终代码双轮验收。

| 批次 / 入口 | 退出码与数量 | 证据位置 | 结论 |
| --- | --- | --- | --- |
| `scripts/test-stack.sh --profile offline --repeat 2`，`20261116t031011-959abd` | 两轮 exit 0；每轮 5 个 M5 脚本通过，0 失败、0 跳过；A 148 / B0 242 个原生检查标记，dual-write 23 / revision 23 / Gate 0 14 个断言或场景 | `artifacts/tests/offline/20261116t031011-959abd-batch.json`，每轮 `logs/` | 隔离测试通过；SQLite + Neo4j/Milvus 替身，不是三引擎生产取证 |
| 首次 `full --repeat 2`，`20261116t031626-ae4140` | 总 exit 1；首轮 stack-up exit 124（镜像下载超时），第二轮排查时中断；业务 E2E 未执行，不计通过 | `artifacts/tests/full/20261116t031626-ae4140-batch.json`、两轮 `summary.json` | 失败/未执行保留；首轮 cleanup 容器/卷/网络零残留 |
| `go test -json ./internal/adminstore ./internal/httpserver -run 'Test(Reindex\|GroupReindex\|EnqueueReindex\|AdminJobCreateRoute\|WriteAdminJobMutation)' -count=1` | exit 0，24 passed / 0 failed / 0 skipped（含子用例）；存储替身 | `artifacts/tests/go-contract/20261116/results.jsonl` | Go 入口与去重合同隔离验证，不是 P6 真 PG 集成 |
| nvm Node 22.22.2 `npm run build` | exit 0 | `artifacts/tests/frontend-build/20261116/build.log` | 构建通过，不是业务验收 |
| `backend/.venv/bin/python backend/tests/check_e2e_preflight_unit.py` | exit 0，5 passed / 0 failed / 0 skipped | 待最终入口归档 | 缺 ID、空目录、无关 active、归档 KB 拒绝，目标 active 接受 |
| 完整栈探索通过，`20261116t034822-82d6b5` | exit 0；E2E 8 passed / 0 failed / 0 skipped，重索引真实三引擎对齐、重提交复用、清理通过 | `artifacts/tests/full/20261116t034822-82d6b5-1/summary.json`、`logs/reindex-live.log`、`logs/real-service-readback.log`、`secret-scan.log` | 证明专用栈链路；之后补充严格 KB 选择、版本记录、Go 合同及自动脱敏门禁，需正式双轮复验 |
| 最终完整栈连续两轮（代码 `36c8d72`） | 待实跑 | 待归档 | 待验收 |

计数单位分开：M5 A/B0 的 ✓ 是脚本原生检查标记；Go 数量含子用例；Playwright 按 test case 计。不能把断言数量与用例数量相加宣称总通过数。

## 状态矩阵：实现、隔离、真实服务、待验收

所有行均关联上表代码身份及相应证据入口；“实现”指源码事实，不代表共享环境业务完成。待研发、运维、测试开发分别确认的事项见末节。

| 项目 | 已实现（源码） | 本轮隔离测试 | 本轮真实服务 | 待验收 / 边界 |
| --- | --- | --- | --- | --- |
| 独立栈与统一入口 | `docker-compose.test.yml`、`scripts/test-stack.sh` / `test_stack.py` | 已跑 offline 双轮；full 不能用 offline 替代 | 探索轮通过，正式双轮待取证 | 真正验收须完整入口两轮全绿且清理零残留 |
| 专用 KB seed / 自证 / E2E | `seed_e2e_local_stack.py`、`check_e2e_preflight.py`、两个业务/布局 spec；必须 E2E_KB_ID | 5 个 KB 负向/正向场景通过 | 探索轮 seed + HTTP + E2E 通过 | 没有可访问专用 active KB 必须失败，不能 skip |
| M5-A revision/backfill | `migrate_chunk_revisions.py`、`migrate_jobs_targets_hash.py`、`backfill_chunk_revisions.py`、`chunk_revision_lifecycle.py` | A 148、revision 23；入口和 exit 见上表 | 探索轮空 PG 建表/迁移及建图 revision 对齐通过；真实 backfill 未取证 | 共享 backfill、全 KB C3、v2/v3 迁移未取证 |
| M5-B0 worker / CAS | `job_runtime.py`、`chunk_projection_reindex.py`、`chunk_projection_state.py` | B0 242；SQLite + 外部投影替身 | 探索轮 `reindex-live` exit 0，双投影 indexed/1 且真实读回一致 | Chunk.text/revision 与向量投影；不包含实体/关系重新抽取 |
| Go 专用重索引 API | `admin_jobs_native.go` 的 `/api/v1/admin/jobs/reindex-chunks`、`adminstore/reindex_queue.go` | Go 24；入队/作用域/目标合法性/去重合同 | 探索轮 HTTP → worker → 三引擎与重提同 ID 验证通过 | 已实现专用入口；通用 job 白名单仍无 `reindex_chunks`，两者不能混同 |
| S1 dual-write / Gate 0 | `vector_store.py`、`report_m5_c3_inventory.py` | dual-write 23、Gate 0 14 | 本轮 S1 / 共享 Gate 0 未取证 | 测试栈只写自身 v3，未改共享 v2/v3、未进入 S2 |
| M5-B1 其余能力 | 本次静态核对未发现公开 Chunk 读/PATCH/rollback 或 `reindex-document` 路由；前端 JobType 含 `reindex_chunks` 但无创建界面 | 相关入口非生产完成证明 | 未取证 | 设计契约不等于实现；研发确认业务完成状态 |
| 知识库 M1–M4 | `KnowledgeBase/KnowledgeBaseDocument` 模型、Go KB 路由、scope helper 已存在 | 本轮只认明确执行过的测试 | 2026-09-29 历史验收保留，本轮不可直接沿用 | 全量双 KB 权限矩阵未重跑，不能从单 KB E2E 推断全量验收 |

## 历史 E2E 现象复核

原始 `artifacts/tests/legacy-root-logs/e2e/.e2e_run.log` 末尾为 `3 passed / 2 failed / 3 skipped`；其中一项错误是没有可访问 active KB，另一项为后台页面选择器失败。相邻历史日志存在不同结果甚至追加多段运行，不可取最后一个绿色摘要替代独立批次证据。

本轮静态确认旧种子与 E2E 均选择任意 active KB；已改为绑定相同 E2E_KB_ID，并以空目录、错误 ID、其它 active KB 三种负向合同复现拒绝行为。探索轮真实专用栈 8/0/0，未再出现缺 active KB 或旧后台选择器失败；错误 KB ID 的真实 HTTP 预检按预期 exit 1。该结论只覆盖本次新建专用环境；共享 dev 账号与 KB 当前状态未取证，不据历史记录推断。正式代码连续两轮仍待最后复验。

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
| 环境健康与业务闭环混淆 | 分离 Docker/健康自证、三引擎读写、E2E、未验证边界 | 环境事实：运维；测试结论：测试开发待签认 |

本记录由协作代理依据实际代码与命令结果整理，不能冒充研发、运维或测试开发人员签字。历史 PR/push/远端 CI 状态本轮未查询，不作新的远端结论。

共享 dev 未启动、重启、迁移、清空、重建或写入；未操作生产。最终即使专用栈全绿，也只能认定本范围隔离回归基线，不能宣布共享生产 CLOSED。真实外部模型、对标腾讯知识库的功能覆盖与质量、性能容量、全量权限回归属于未验证边界。
