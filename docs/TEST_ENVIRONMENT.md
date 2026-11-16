# 独立测试环境执行说明（2026-11-16）

本次状态与证据统一引用 [测试环境验收记录](TEST_ENVIRONMENT_ACCEPTANCE_2026-11-16.md)。历史 `artifacts/tests/legacy-root-logs/` 只保留追溯价值，不能证明当前代码通过。

## 入口与资源边界

```bash
# 先安装 backend/requirements.txt 到 backend/.venv，frontend 执行 npm ci，
# 并用 nvm Node 22.22.2 安装专用浏览器缓存：
# cd frontend && PLAYWRIGHT_BROWSERS_PATH="$HOME/.cache/graphinsight-playwright-browsers" npx playwright install chromium-headless-shell
scripts/test-stack.sh --profile full --repeat 2

# 不连接真实数据库的 M5 合同检查（不能替代 full 验收）
scripts/test-stack.sh --profile offline --repeat 2
```

入口不会调用 `scripts/dev-backend.sh`，不加载 `logs/dev/runtime.env`，不读取仓库 `.env`。`docker-compose.test.yml` 与 dev 编排完全分离；每轮项目名是 `gi-test-<UTC批次>-<轮次>`。每轮生成新 UUID 知识库、测试管理员凭证、JWT secret、独立网络和三个非 external 卷。默认完整入口禁止跳过或复用既有服务，不按端口杀进程。

| 资源 | 专用位置 / 标识 | 端口与回收 |
| --- | --- | --- |
| PostgreSQL 16 | 数据库 `gi_test`、用户 `gi_test`、项目私有 `postgres` 卷 | 容器 5432，宿主随机空闲回环端口 |
| Neo4j 5.26.26 | 数据库 `neo4j`、项目私有 `neo4j` 卷 | 容器 7474/7687，宿主随机空闲回环端口 |
| Milvus 2.5.4 | 独立实例 `default` DB、`gi_test_chunks_v3` collection，项目私有 `milvus` 卷；嵌入 etcd | 容器 19530/9091，宿主随机空闲回环端口 |
| Python / Go / Vite | 每轮代码快照运行；Go 编译到本轮目录；Vite cache 独立 | 宿主随机空闲端口，全部监听 127.0.0.1 |
| 模型与 embedding | 本地固定 HTTP 替身，4 维向量，无外部模型调用 | 宿主随机空闲回环端口；不证明模型质量 |
| 上传 / 解析 / 媒体 | 本轮 `runtime/storage/documents|parsed|media` | 清理时移除整个运行目录 |

实际九个端口、环境标识和存储路径记录在每轮 `summary.json`，不能从旧日志推断。端口分配后若被抢占应失败，不能借用已有服务。三镜像均从 `cache.qs.al` 拉取并在 Compose 固定 digest；`image-inventory.log` 记录解析摘要，`fresh-services.log` 记录服务实际版本。镜像下载、依赖缓存是可复用基础设施缓存；业务数据库、collection 和文件数据每轮重建。Playwright 使用专用缓存避免其它项目安装时回收浏览器；Vite cache 仍每轮独立。

## 完整执行链

1. 从 Git 跟踪文件及未忽略的新代码建立快照，跳过所有 `.env*`；以 SHA-256 清单保留代码身份，记录 HEAD 与 dirty 标识。
2. 验证 Python 导入、专用 KB 负向合同、Docker/Compose、nvm Node 版本和浏览器可启动性。
3. 运行五项 M5 合同脚本：A backfill、B0 worker、dual-write、build_graph revision、Gate 0 coverage。数据库为脚本专用 SQLite，Neo4j/Milvus 使用替身；复用已有 Python socket 网络护栏并保存加载/违规记录，非回环连接或命中真实服务端口拒绝表即失败。其余回环端口允许；原生扩展与子进程自带网络栈不在护栏覆盖内。
4. 验证同名项目没有资源，启动专用三引擎；在建表前验证 PG 无业务表、Neo4j 零节点、Milvus 零 collection、三个文件目录为空。
5. 使用现有模型建表、现有 RBAC seed 与两项 M5 迁移准备空库。重复运行 `seed_e2e_local_stack.py` 验证专用 KB 幂等；调用现有 `ensure_collection` 预建专用 v3 collection、索引及 INT64 revision 字段；不做共享旧库迁移。
6. 编译 Go 并执行定向 Go 路由/去重合同测试（要求非零用例、零 skip）；启动模型替身、Python 与 Go；真实 HTTP 登录、自证依赖连接，验证错误 KB ID 预检必须 exit 1，正确 KB ID 必须 exit 0。
7. 重索引实证：上传专用文件 → 建图 → SQL 夹具标 stale → Go `reindex-chunks` → worker 收敛 → 三引擎 revision/text 一致 → 相同 targets 重提交复用 job → dry-run 后删除自身文件。
8. 执行全部 8 个 Playwright 用例，UI 登录必跑、禁止 retry，任何失败/skip/flaky 或用例数量漂移均失败。后台任务查询及问答追踪也显式使用专用 KB。随后验证 job 终态、QA trace 的 `llm_success`、文件元数据与图/向量清理结果；降级回答不能当模型调用通过。
9. 无论成功失败都停止本轮子进程组、归档应用/Compose 日志、删除本轮项目与卷，按项目 label 核对容器/网络/卷零残留；清理失败使总入口非零。运行目录被移除，证据保留。

E2E 必须配置 `E2E_KB_ID`；种子、HTTP 预检、业务主流程及布局测试使用同一 ID。已有其它 active KB 不能满足专用 KB 前置条件。独立运行 `frontend/tests/run_admin_e2e.sh` 时仍需自行提供测试环境与专用 KB，不会自动创建环境，也不能作为隔离证明。

## 必跑、可选与产物

`full` 中五项 M5 合同、KB 负向合同、服务自证、真实重索引及 8 项 E2E 均必跑。`offline` 是独立合同测试类型，只能报告其自身结果；它不把 full 的未执行用例算成跳过或通过。性能、soak、真实商业模型、共享数据 C3 全量扫描、v2/v3 迁移、Chunk 编辑/rollback UI 均不属于本轮完成证明，详见验收记录。

```text
artifacts/tests/
  legacy-root-logs/                    # 保留历史，不覆盖
  full|offline/<批次>-batch.json        # 实际总入口、轮次退出码
  full|offline/<批次>-<轮次>/
    summary.json                       # 提交号、环境、步骤退出码、计数、原因与清理
    source-manifest.json               # 实际执行的源文件 SHA-256
    logs/                              # 各步骤、服务及 Compose 日志
    application/                       # 应用自身生成的日志
    e2e/results.json                    # 逐用例状态与错误
    e2e/html/                          # HTML 报告
    e2e/attachments/                   # 失败截图/上下文
  frontend-build/<批次>/
  go-contract/<批次>/
```

严格模式不录制可能含登录载荷的 trace/video；凭证不进入命令行，归档时脱敏凭证、JWT 与 bcrypt hash。入口在清理后自动执行现有 `check_artifact_secrets.py` 门禁，失败使总入口非零。产物本身受 `.gitignore` 忽略；提交文档只引用非敏感摘要和路径。分发归档前仍应对待分发文件执行该门禁。

共享 dev/生产未获本入口授权，禁止把已有环境 `.env` 或连接串传入该栈。若后续需操作共享环境，另提具体对象、写入范围及恢复方案。
