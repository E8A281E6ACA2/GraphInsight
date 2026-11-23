# AGENTS.md

本文件是 GraphInsight 项目的协作与工程规范。所有 AI agent 和开发者在修改本仓库前都应先阅读本文件。

## 项目目标

GraphInsight 是知识图谱可视化与企业级后台管理系统。当前主线是把后台从“可用功能集合”升级为“可运营控制台”，重点包括权限、任务中心、知识库治理、问答质量、监控告警和交付质量。

相关规划文档：

1. `docs/ENTERPRISE_ADMIN_BLUEPRINT.md`
2. `docs/ENTERPRISE_ROADMAP_CHECKLIST.md`
3. `docs/ENTERPRISE_IMPLEMENTATION_BACKLOG.md`
4. `docs/ENTERPRISE_BACKEND_API_SPEC.md`

## WeKnora 对标与当前阶段

1. 在现有 GraphInsight 上吸收 WeKnora 的优秀功能、交互和工程经验；不以完整复刻、另建产品或整体替换为目标。
2. 优先复用现有身份/RBAC、Go 公开入口、Python 内部能力、任务体系和数据所有权。图谱构建、探索、实体关系及来源证据必须保留，不能用向量检索替代。
3. 当前推进功能覆盖核对、本期范围复核、需求与架构合同完善。需求研究、设计签收、业务实现和发布授权分别记录；文档合并、静态检查通过、分支建立都不构成业务编码或上线授权。
4. `docs/replication-analysis/` 是 WeKnora 来源研究，旧复刻 WBS 只作证据和遗漏排查；`docs/system-redesign/` 是 GraphInsight 整合设计，目录名不表示整体重写。使用最新修订与审查记录，不将历史候选任务原样下发。
5. 先核对用户可见功能与主要流程的覆盖，再复核本期范围；范围外功能只登记。所选工单的实施依赖必须补齐，全量内部源码和所有部署组合验证不作为无关局部工单的统一前置。

## 分支、工单与交接约束

详细角色安排、准入条件与交接字段见 `docs/ENGINEERING_WORKFLOW.md`。

1. `main` 保存已验收的稳定代码；本期计划使用 `integration/graphinsight-enhancement` 集成，沿用仓库既有 `integration/*` 命名，不并行维护同用途的 `develop`。分支名是约定，不证明分支已建立或代码已通过验收。
2. 工单分支使用 `<type>/<工单号小写>-<简短英文主题>`：`docs/` 用于需求/架构材料，`feat/` 用于功能，`fix/` 用于缺陷，`test/` 用于测试资产，`chore/` 用于工具和工程维护；如 `feat/n-050-01-job-claim`。工单号须对应正式登记范围，示例不授予实施授权。
3. 功能冻结后按已批准版本创建 `release/gi-v<版本号>`；紧急修复使用 `hotfix/<缺陷号>-<主题>`，从实际发布 tag/SHA 建立。无需长期 `test` 或 `review` 分支，测试与审查围绕 PR 和准确提交进行。
4. 创建集成分支前，由维护者核对 `main`、当前工作分支和已发布版本，记录纳入的提交及排除原因，确认起点 SHA。不得只因 `main` 是默认分支就认定其包含现有能力；不得擅自合并旧工作分支、重置/清理他人改动、清理既有 worktree 或重写共享分支历史。
5. 基线确认后工单分支从集成分支建立，发布修复从对应候选版本建立。并行工程师使用各自 checkout/worktree，不在同一工作目录轮流切分支；共享 schema、fixture、生成源和生成视图需指定修改责任人。
6. 工单就绪至少具备：已确认范围与需求版本、GraphInsight 复用位置、WeKnora 来源锚、正常/异常/恢复及界面预期、相关合同及已完成前置、验收输入/预期结果、迁移回滚和具名责任人。只阻塞消费未决技术问题的工单，不以泛化“待架构确认”阻塞无关工作。
7. 按用户最新决定，工程角色可由不同智能体承担，当前不要求人类工程师作为最终 reviewer。开发通过 PR 交付至集成分支，独立 QA 和非作者 reviewer 给出结论，总工程师依据版本化证据作工程准入与集成决定；总工程师亲自编写或修改的产物须由非作者独立复核，不能自批。该安排不等于批准当前业务编码、扩大产品范围、push、发布或部署。
8. 测试记录绑定需求/合同版本、PR head SHA、实际测试 SHA（含合并候选时的 base SHA）、环境和数据版本、命令/exit、已验证/未验证边界。代码、依赖、配置、基线或合并结果变化后，按影响重测并更新审查；旧 PASS 不自动继承。候选转 main 后需核对发布 SHA 与已测候选的一致性，最终产物关联源 SHA 与产物摘要。
9. 测试资产随功能 PR 提交，或以 `test/<工单号>-<主题>` 独立 PR 明确依赖和目标提交；不因单独测试分支通过就宣称集成版本通过。发布修复必须回流集成分支；main 上的紧急修复同步到所有仍受影响的活动版本。
10. main、集成和 release 分支应在托管平台设置 PR、必需检查、独立审查和禁止强推保护；文本约定不等于平台已配置。现有 CI 文件是否在实际托管平台执行、集成分支 push 检查及发布授权门是否有效，须由工程维护者取证；不得仅凭 YAML 存在宣称保护生效。智能体报告不冒充平台账户批准。
11. 分支/worktree 不隔离运行资源。测试须明确独立 PG、Neo4j、Milvus、文件目录、端口及外部模型预算；真实栈可使用现有 `scripts/test-stack.sh`，执行前核对其副作用和已授权范围。不自动启动共享 dev、调用外部计费服务或读共享凭据。
12. 正式需求、合同、工单和验收材料必须在评审前进入可取回的版本化交接：经审查的 Git 文件或带清单/摘要的归档。当前研究/设计目录受 ignore 规则影响，普通 `git status` 不能证明交付完整；不得全量强制加入 docs 或 study，须先筛选敏感信息、体积、正式文件及生成来源。
13. 每项交付登记不同的作者、QA 和 reviewer 智能体实例 ID、范围与版本。QA 从需求/合同独立设计测试，不只重复开发者用例；reviewer 不直接修被审查产物，退回作者修正再复核。总工程师不得通过改预期、降标准、隐去失败或重新派审来绕开未关闭问题；争议保留证据并交非作者专项复核。多智能体是流程分离，不保证消除同模型的共同盲点。
14. 不把角色安排当作实际派单或完成。当前准入审查与首批整改清单见 `docs/AGENT_TEAM_DISPATCH.md`；准备任务、工单就绪、实施授权、测试通过、审查通过和集成决定分开登记。既有授权内的研究和例行修正可持续推进，新增产品范围或尚未授权的实现/环境/发布动作不由总工程师自行扩权。

## 本地环境

前端必须使用 nvm 管理 Node.js。Vite 7 要求 Node `20.19+` 或 `22.12+`，本项目当前使用 Node `22.22.2`。

首次进入项目：

```bash
export NVM_DIR="$HOME/.nvm"
[ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh"
nvm install
nvm use
node -v
npm -v
```

期望版本：

```text
node v22.22.2
npm 10.x
```

不要在 `~/.npmrc` 中设置 `prefix` 或 `globalconfig`，这会和 nvm 冲突。可以保留 registry 镜像源。

## 常用命令

前端：

```bash
cd frontend
npm install
npm run build
npm run lint
npm run e2e:install
npm run e2e
```

前端 E2E 推荐使用项目脚本，它会优先检查后端健康，并自动补齐 Playwright 运行库：

```bash
ADMIN_TOKEN=*** ./frontend/tests/run_admin_e2e.sh
```

后端语法检查：

```bash
backend/.venv/bin/python -m py_compile backend/core/observability.py backend/api/routes/doc_qa.py
```

Python 边界门禁 `backend/tests/run_unified_boundary_guards.py` 的解释器探测规则（2026-10-24 修复）：

1. 优先 `GUARD_PYTHON` 显式覆盖；该路径不存在时报错，不静默降级。
2. 未设置时按序探测 `backend/.venv/bin/python`（POSIX）→ `backend/.venv/Scripts/python.exe`（Windows），只有存在才使用。
3. 两者都不存在才回退当前解释器，并在 stderr 打出已探测路径（回退前提是已安装 `backend/requirements.txt`）。

```bash
# Linux / macOS
backend/.venv/bin/python backend/tests/run_unified_boundary_guards.py

# Windows（cmd）
backend\.venv\Scripts\python.exe backend\tests\run_unified_boundary_guards.py

# 指定独立 venv（不依赖仓库内 backend/.venv）
set GUARD_PYTHON=C:\path\to\venv\Scripts\python.exe
python -u backend\tests\run_unified_boundary_guards.py
```

解释器探测自身的离线契约（纯 stdlib、临时目录，不触碰真实 venv）：

```bash
python -u backend/tests/check_guard_python_resolution_unit.py
```

探测只判断候选路径**存在性**。若 `backend/.venv` 的解释器与其已装包不一致（例如 3.13 解释器 + cp311 扩展，会报 `No module named pydantic_core._pydantic_core`；SQLAlchemy 2.0.23 在 3.13 上还会触发 `TypingOnly` 断言），门禁会以该 venv 运行并失败——此时需重建 venv，不要靠升级依赖绕过。

后端接口烟测需要先启动统一后端，并确保 Go 网关可访问。默认入口以 `logs/dev/runtime.env` 中的 `GO_BASE_URL` 为准。

```bash
scripts/dev-backend.sh up
backend/.venv/bin/python backend/tests/run_unified_boundary_guards.py
backend/.venv/bin/python backend/tests/run_backend_smoke_suite.py
backend/.venv/bin/python backend/tests/verify_admin_authz.py
backend/.venv/bin/python backend/tests/check_documents_soft_delete_flow.py
backend/.venv/bin/python backend/tests/check_jobs_api.py
backend/.venv/bin/python backend/tests/check_job_reindex_and_observability.py
backend/.venv/bin/python backend/tests/check_qa_traces_api.py
```

## Git 提交规范

提交信息使用 Conventional Commits 风格：

```text
type(scope): subject
```

允许的 `type`：

1. `feat`：新增功能
2. `fix`：修复问题
3. `docs`：文档变更
4. `refactor`：重构，不改变外部行为
5. `test`：测试相关
6. `chore`：工具、依赖、杂项维护
7. `build`：构建系统或依赖变更
8. `ci`：CI 配置变更
9. `perf`：性能优化

示例：

```text
feat(admin): add qa quality metrics
fix(frontend): use same-origin api base
docs(enterprise): update sprint acceptance record
chore: sync project updates
```

提交要求：

1. 一个提交只表达一个清晰意图。
2. 不提交密钥、token、密码、数据库 dump、日志大文件。
3. 不把格式化、重构、功能改动混在同一个提交里。
4. 数据库结构变更必须带迁移脚本和回滚说明。
5. 企业级改造相关变更要同步更新 `docs/ENTERPRISE_ROADMAP_CHECKLIST.md` 或对应验收文档。

## 代码质量底线

为了避免代码逐渐失控，修改时遵守以下规则：

1. 先读现有实现，再改代码。优先复用项目已有的服务、schema、响应结构和权限依赖。
2. 改动要小而完整。不要顺手做无关重构。
3. 不新增“临时万能函数”“大而全 service”“随手复制的分支逻辑”。重复出现三次以上再抽象。
4. 后台 API 使用 `/api/v1/admin/*`，业务 API 使用 `/api/*`。
5. 后台写操作必须有鉴权、审计字段和可追踪 `trace_id`。
6. 重操作优先进入任务中心，不让前端依赖长请求等待。
7. 响应体保持统一：`code`、`message`、`data`、`timestamp`、`trace_id`。
8. 错误要返回明确类型和状态码，不吞异常，不只写 `except Exception: pass`。
9. 新增配置项要考虑脱敏、默认值、环境变量来源和后台展示。
10. 新增前端页面要接入现有 `AdminLayout`、`adminService`、`types/admin.ts`，不要绕过统一 API 客户端。

## 后端规范

1. 路由层只做参数转换、权限声明和响应包装。
2. 业务逻辑放到 `backend/admin/services` 或 `backend/services`。
3. 数据访问放到已有 CRUD 层或服务层，不在路由里堆 SQL。
4. Pydantic schema 要放到对应 `schemas` 模块，避免在多个文件重复定义接口形状。
5. 权限使用 `require_admin_permission` 或 `require_permission`，不要手写 token 解析。
6. 日志使用 `get_logger()`，敏感信息必须脱敏。
7. 后端变更至少做语法检查；涉及接口时补充 smoke 脚本或更新已有脚本。

## 前端规范

1. TypeScript 类型先放到 `frontend/src/types`，API 调用统一放到 `frontend/src/services`。
2. 管理后台页面保持操作型界面风格：信息密度适中、状态明确、按钮行为可预期。
3. 不在组件里硬编码接口 base URL，统一使用 `API_BASE_URL` 和已有 axios client。
4. 不在 UI 中展示完整 token、api key、password。
5. 新增后台模块要考虑 loading、empty、error、success 四种状态。
6. 提交前运行 `npm run build`。如果只改样式或文档，也至少确认 TypeScript 没有新增错误。

## 文档与验收

企业级改造每完成一个阶段或 backlog 项，必须更新对应文档：

1. 路线状态：`docs/ENTERPRISE_ROADMAP_CHECKLIST.md`
2. Backlog 状态：`docs/ENTERPRISE_IMPLEMENTATION_BACKLOG.md`
3. API 变化：`docs/ENTERPRISE_BACKEND_API_SPEC.md`
4. 验收记录：`docs/ENTERPRISE_SPRINT*_ACCEPTANCE.md`
5. 发布说明：参考 `docs/ENTERPRISE_RELEASE_TEMPLATE.md`

文档要写事实状态，不写“计划已完成”这种无法验证的表述。

## 安全规则

1. 不读取、输出、提交 `.env` 中的敏感值。
2. 不把用户 token、管理员密码、API key 写入文档、日志或测试输出。
3. 涉及删除、清空、重建的功能必须支持确认、dry-run 或可恢复策略中的至少一种。
4. 权限绕过只能用于本地诊断脚本，不能进入生产路由。

## 工作流

建议每次开发按以下顺序推进：

1. 读规划和相关代码。
2. 明确最小交付面。
3. 小步修改。
4. 本地验证。
5. 更新文档状态。
6. 按提交规范提交。

## 审计与交付汇报口径

涉及后台任务、知识库索引或企业级 backlog 时，交付汇报必须把以下三类证据分开写：

1. 隔离测试：说明测试使用的数据库、外部服务替身和通过数量；隔离测试只能证明代码合同与状态机，不得表述为生产闭环。
2. 真机取证：分别记录真实 Neo4j、Milvus、Go/Python 运行态和写入范围；未实际连接或未写入时必须明确写“未取证”。
3. 生产闭环：只有在真机取证、任务状态收敛、重跑幂等和文档验收记录均具备后，才可使用 CLOSED；否则使用 CLOSED_DEGRADED、待取证或未验收。

审计人员话术至少包含：提交号、测试入口与 exit code、已验证边界、未验证边界、已知风险、是否 push，以及是否触碰共享 dev。不得把 mock、静态检查、构建或服务健康检查单独表述为已完成生产验收。
