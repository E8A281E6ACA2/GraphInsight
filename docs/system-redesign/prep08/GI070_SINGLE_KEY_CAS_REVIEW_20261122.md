# GI070 单键 CAS 非作者架构／代码合同审查（2026-11-22）

## 身份、版本与结论

- 本次真实 reviewer 实例：`a89cc828af8aa0212`，新会话非作者；协调实例 `graphinsight-0d`。原作者真实实例 `a5b2a9851ec917a30`由协调消息及本次 session dispatch 映射，不冒充原 reviewer/owner；作者已结束的消息只用于角色绑定。
- 审查对象：`GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md`，`GI070-SINGLE-KEY-CAS-20261122-CANDIDATE-1`，实际读取 **20701 bytes**，SHA-256 **`b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b`**。与交接一致，不沿用任何历史 PASS。
- 实际源码基线 HEAD：`5291ecd81c22c1c639e126c4aee85dd0a83551aa`；审查包含工作区文件，HEAD不能代替下列 bytes/hash。既有未提交修改不归本 reviewer 所有。
- **结论：REQUEST_CHANGES（合同纵向整体暂不接受；不是否定单键方向）。**发现两个直接技术缺口和一个局部客户端恢复缺口。以下修订均可由专项作者直接给出候选，不应升级为无关全栈研究或泛化 owner 未定。
- **存在可独立准入的离线切片**：严格 body/版本解析、安全行分类、无接线 CAS事务 adapter 的 scripted-driver 合同测试、单字段 UI 状态机。须冻结各自消费合同和独立准入；本报告不是编码授权、receipt、READY 或测试 PASS。生产所需部署闭包、认证 wire、真实 PG 原子性不能由离线结果替代，也不应反过来统一阻塞不消费这些证明的离线实现。

路径均以仓库根 `/home/yuanhuan/projects/GraphInsight/` 为前缀；下列相对锚仅便于定位。

##发现及最小可执行修订

### R1 — P1：同一目标行的管理读旁路没有收口，历史非法值仍可泄露

**候选锚**：第10、14、18、33、37、62行。第10行承诺历史非规范字符串（可能含非公开内容）不输出，但仅规定权威单项 GET 的失败行为，未规定现有分页／类别读取对这同一行的安全投影。

**实际证据**：

- `go-backend/internal/httpserver/admin_config_native.go:78–107,259–283` 将列表、类别和普通单项结果直接输出。
- `go-backend/internal/adminstore/configs.go:88–121,159–168,438–467` 的列表／类别共用扫描器；只凭 `is_sensitive` 或 key 名启发式隐藏 value。`mode` 不命中秘密 key规则；`is_encrypted=true` 本身也不是该扫描器的隐藏条件。类别及列表仍返回 description，version仍 COALESCE。
- `frontend/src/services/adminService.ts:394–435` 的 getAll 实际请求 `/api/v1/admin/config/retrieval`，不是不存在的通用 retrieval/all；ConfigPage 初始加载仍会消费它。

**复现路径（静态推演，未运行）**：旧 API 已存 `retrieval/mode` 的非法字符串且 `is_sensitive=false` → 新权威 GET 拒绝503 → 已授权调用者通过类别 GET 或分页 GET取得原 value/description。UI 绕过缓存取 CAS 基线不修复服务器输出旁路；writer closure也不覆盖读泄漏。

**最小修订**：仅对目标键补全“所有管理输出入口”的规则，不改其他键或业务 runtime fallback。例如类别／列表中固定省略目标项，CAS 区域独立 GET；或对目标项复用同一合法性检查和成功白名单，非法则不输出原值/描述。作者须选择一种并规定分页 total、类别缺项及 UI 的预期；若选整批503，需同时解决 getAll 的 Promise.all使其他字段整体失败，不能违反第37行“本字段失败不阻塞其他字段”。按真实路由列离线用例，至少非法 value、敏感／加密标记异常、description 探针、类别和分页；不要凭空新增 `/retrieval/all` 服务端端口。本问题阻塞目标键管理读取／完整 UI 接线，不阻塞独立解析器和事务 adapter。

### R2 — P1：trace 的来源安全只写成待证明要求，当前 middleware 无法提供该保证

**候选锚**：第18、31、35、65行。候选正确禁止拿 trace 做认证或命令ID，也正确要求 response/audit 相同，但“接线证明 trace 非秘密且可入 String(100)”没有明确对不可信输入的处置规则，不能由当前 Trace 的非空性推出。

**实际证据**：`go-backend/internal/httpserver/middleware.go:26–35` 对任意非空客户端 `X-Trace-Id`只做 TrimSpace 后回显；不限制长度、字符、重复实例，也不保证非秘密。非空值不会重新写回请求头，因此带首尾空格时 response 值与直接取请求头的后续逻辑还可能不同。`response.go:41–49` 从响应头取 trace；旧 mutation request 则从请求头取。`backend/admin/models.py:80` 为 String(100)。任意客户端字符串即使语法合法也不能证明不是凭据；超长字符串会让合法 CAS 到审计步骤才失败。

**最小修订**：为本键准确选择 trace入口策略。最窄候选是由受控服务端为该路由生成 opaque trace，忽略客户端 trace（包括重复/空白/超长/凭据状内容），在可信上下文存单一有效值，response header/envelope/audit 均消费它；不记录被丢弃原值。若保留可信 ingress 值，则必须冻结谁剥离外部头、如何认证 ingress、长度/字符/重复规则及失败 wire，不能仅验证“像 trace”便声称非秘密。在正式挂载的认证失败前也须考虑回显，不能只在成功审计前处理。具体生产 ingress证明仍是接线 gate，选择/离线实现规则本身不必等待真实栈。补外来 actor/tenant/trace 注入、请求与响应同值、审计同值及无原始头输出的离线测试。

**边界**：本发现不是要求新 trace 命令协议，不重审所有既有路由，也不是声称当前实现已违反一个已签新协议；它指出候选未冻结可实现的信任转换，因此不能当成仅剩 S0 wire 一项待决。

### R3 — P2：客户端乱序规则没有覆盖会话代次及旧写回执

**候选锚**：第37–40行。丢弃“乱序旧读”不足以保证 GET 基线、草稿、PUT结果属于同一当前会话；重登后仅 GET也没有规定如何使在途旧调用失效。

**实际证据**：`frontend/src/services/adminService.ts:71–99` 在发送时读取当前 localStorage token，401 时无请求代次检查便 clearAdminSession；`frontend/src/services/adminSession.ts:7–49` 使用共享 inflight promise；`frontend/src/pages/Admin/ConfigPage.tsx:405–453,483–525` 异步结果直接写状态，没有 session epoch/unmount失效保护。SPA 或跨 tab 的身份切换不保证该组件始终先卸载。

**失败窗口**：A 的 GET／PUT 在途，token/主体切成 B，B 已开始编辑；A 的晚到成功清 B 草稿或成为 B 的 GET 写基线，晚到失败/finally 改 B 的错误／saving 状态。即使服务器始终正确鉴权，客户端显示和下一条命令语义仍会跨会话串用；旧401还可能清掉新会话。

**最小修订**：限定本键请求携带本地 session generation + 请求序号；基线/草稿/结果绑定当前代次，主体／token变化和卸载使旧代次失效。旧 success/error/finally 不更新新状态，重新取得权威 GET 前不可写。新方法在共享 apiClient 的错误拦截处应避免旧请求401清除新会话（可用准确 token/代次匹配，不改变认证 API、JWT 撤销或全局 session 产品范围）。独立离线测试晚到 GET、PUT200/409/UNKNOWN/401、finally 与用户草稿变化；如允许 PUT 中继续编辑，还需绑定提交草稿 revision，避免清除提交后新草稿。本问题阻塞完整 UI 恢复切片，不阻塞纯服务端 CAS。

## 已核对且不列为缺陷的关键设计

1. **正式范围与复用**：正式070.01工单1819–1893行以版本冲突／secret 泄漏为失败窗，direct dependencies 是 N-010.04/N-020.01/N-030.01/N-010.01，父包只导航。候选选既有 retrieval/mode、保留 runtime_config 的业务 fallback、避免改 qa_trace_runtime.py、无新增 endpoint/DDL，方向合理。API §2.3/2.4 当前明确仍有候选/未签内容，不能因本稿给出了候选 wire 就视为正式采用。
2. **版本比较**：int4 正数和 wire JSON number 可相容；严格拒绝指数/小数/重复字段是明确可离线实现的新增规则，不能直接复用现有只 Decode 一次的 decodeAdminConfigPayload。raw NULL 不 COALESCE、缺行不 upsert、最大版本只读、同值 PUT递增、409不泄漏版本，均与 preflight/正式候选相容。
3. **事务与审计**：READ COMMITTED + 同键 FOR UPDATE 后条件 UPDATE 可实现 A/B只一方成功；正式 F-U01-03 的屏障必须在取锁前，候选已说明双顺序。配置更新和现有 admin_logs INSERT 同 tx 可复用；可信 actor、NULL tenant/IP/UA、details仅键和版本，消除了旧 builder 信任头的问题。旧 helper `configs.go:595–619`只检查 Exec error、不检查 RowsAffected，因此“恰一审计”需实际修改该 helper 或使用目标键专用薄封装，不能原样调用即宣称满足。该要求候选已给出，属于明确实施差异，不另列未决产品决策。post-COMMIT 错误不得由 deferred Rollback变成确定回滚。
4. **writer closure**：目标键的 create/delete/batch/store/helper、Python upsert／读物化／初始化、启动清重、cleanup_users 元数据和审计改写均已纳入，未发现可据本次源码检查断言的漏项。Python CRUD 实际会 commit；不能仅退役公共 router 就算不可写。当前通用 store/helper 没有护栏是待实现差异，不是合同自相矛盾。独占候选进程角色、真实 owner/继承权限、触发器/视图等证据仍属部署闭包，不应要求无关键全部迁移，更不应靠临时未批准 DDL伪造闭包。
5. **认证**：当前 `authz_middleware.go:104–145,156–216` 会清外来 auth头并在成功后传播结果，但仍有 soft 分支、现有 scope选择器和旧拒绝 wire；不能原样 wrap 就视为候选 mode→S0→scope→global-only guard。候选已明确这些接线前置和 S0 wire 缺口，故不重复作为新发现。准确配置路径认证 mapping仍需冻结；不要求为了离线解析/adapter先完成所有身份路由改造。
6. **UNKNOWN**：保持未知、重读只说明现在、不可自动重放、另起新 CAS，正确；不需要新增 ledger/receipt/command ID。

## gate 分层及可独立放行切片

|切片|可执行最小边界与准入输入|不得声称|
|---|---|---|
|严格 body/raw行分类|采用第16/18/33行；纯输入测试四值、整数词法、重复/未知字段、NULL/flags/最大值、DTO安全投影|HTTP生产挂载、安全认证、真实数据库类型证明|
|无接线 CAS事务 adapter|采用第35行；注入 database/sql scripted driver，观察 Begin/锁/条件写/RETURNING/审计/RowsAffected/Commit；预提交失败零Commit、Commit不明 UNKNOWN；可信 actor/trace作为显式测试输入而非伪造生产 proof|真实锁竞争、PG原子性、部署角色闭包；不调用生产 Client.New、不读DSN|
|目标键旧writer护栏|冻结归一化/目标匹配及错误；离线检验 create/delete/batch/helper 调用，混批在任何SQL前拒绝；其他键保留原行为|真实部署所有writer均已停止|
|UI离线替身|先修R1相关读取消费及R3；使用合成会话/GET/PUT结果验证草稿、冲突和未知；不启动浏览器/真实服务|浏览器E2E、生产会话安全或原操作归因|
|真实PG／公共路由／切流|准确合同/fixture及直接前置先冻结；之后分别证明真实类型/唯一性/可见性/两顺序CAS/审计回滚，认证与trace安全链、实际writer闭包及兼容回退|不能由以上离线PASS自动推导|

不要求 Neo4j/Milvus、外部模型或无关图谱工作成为此单键局部实现统一前置；只有具体消费者确实依赖时才加证据。生产写门的真实 PG／writer closure 与可隔离 adapter 的实现 gate 分开登记。

协调方已传达用户关于独占合成真实 CAS PG 等开发环境无需逐次许可的新决定；本次另读取 AUTHORIZATION_AND_DISPATCH.md 新节，仅记录其声明及边界，不冒充直接收到原始用户对话或完成该节的授权复核。**旧“真实 CAS PG 一律再请用户授权”不作为本技术审查阻塞理由**。环境权限不代替合同READY/精确资源准入；本 reviewer 的当前任务仍不运行服务/DB/浏览器，无本次环境动作。

建议作者最小返工包：R1管理读安全投影/省略规则 + R2 trace信任转换规则 + R3会话代次恢复规则；补审计helper影响行数的复用差异说明；将第66行“原 reviewer”映射为本次真实新实例的交接，不要求恢复已结束历史实例。回交新 bytes/hash，独立QA按新版本补用例，本 reviewer仅复核影响及原结论是否保持，不重开无关全栈。

## 准确输入清单（bytes / SHA-256）

|仓库根相对路径|bytes|SHA-256|
|---|---:|---|
|AGENTS.md|14791|e1b809fef9ef455f941af81f446dfc9d31c22c570834e18d582481e71b239696|
|docs/system-redesign/API_DATA_CONTRACT.md|75901|fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df|
|docs/system-redesign/requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json|105610|5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc|
|docs/system-redesign/FAILURE_FIXTURES.json|477326|554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e|
|docs/system-redesign/prep08/CONFIG_CAS_SCHEMA_PREFLIGHT_20261121.md|3954|e28e09394d98574d377ba86002ab3f7b074f4fcbde3f162cd3859750bd7cfb68|
|docs/system-redesign/prep08/QA_070_01_WRITER_INVENTORY.md|13924|a63ab859ae521b7d55f0355839b4c2602b8db266d8fe55997659d1cce4708623|
|docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_SESSION_DISPATCH_20261122.md|3159|3832f07a996562dc371e1c3be1090c5fdcf9e23bc0f4be17a5f041a63b3480fb|
|docs/system-redesign/prep08/AUTHORIZATION_AND_DISPATCH.md|6930|04b5b86335e2469c0844b462506a60d714d3af7b66634dac1dd2e44e759e7e74|
|go-backend/internal/adminstore/configs.go|16742|de03f0c5028a72defb0b6a69261cbf82f061ebdca3855a7e15a719e0ff6737fe|
|go-backend/internal/httpserver/admin_config_native.go|38522|31bddaf748686ed1d0d06407574aa709551aecaf283a14f5681be3a7626d703d|
|go-backend/internal/httpserver/authz_middleware.go|11948|198f22062e27804ee16c38a04db1a7ca1817d345b731e7a6a6e4df145fb9afca|
|go-backend/internal/httpserver/middleware.go|3012|e488bc972cc101417f0abd3340f16ec301600bd3bd1cf511c9a666703e5d737f|
|go-backend/internal/httpserver/response.go|1292|49db89b4077132ca828ed6e8987fdf038cb3fd3e984ffe346dc675c0e1d87e0d|
|frontend/src/services/adminService.ts|30415|ce7a2ee4a1bf2aaea6d121677a31ae83a6d1b34ae7ffef63b9acf22c190c4100|
|frontend/src/services/adminSession.ts|1817|5f4f8e3b60e2df88aeed3d384939256bb522edf0acae43e55f8585381dd85940|
|frontend/src/pages/Admin/ConfigPage.tsx|105752|a65e72ec08e585e1fe8c5cf2cc08f3417b5b23d4ac058ca0309844ad59aa9a2f|
|backend/admin/crud/config.py|6322|b9a0fa8995c8176601633acd9e66adf89ffeeedd3ec511ec8c924edce32673e5|
|backend/admin/services/config_service.py|53036|9e6022802eb9102daf6978a8b1a6b3da72ddb00a792d6ab4deae739840a168be|
|backend/admin/database.py|2736|1d6f401d4b06062967df0bc629baf9da069eee4405414000e8f8971ca8f8df1d|
|backend/admin/models.py|13032|b73061738f7de4f4ebef45d62b0e4ed93690717178d51efa0fe5ec2b2e362391|
|backend/services/runtime_config.py|12087|4a7cf038b5d498d36c69b5a78f1839315c31fd57f50a11f5adaab58a24877a62|

## 执行与证据边界

-只读证据入口：Read、rg/find、git rev-parse HEAD、wc -c、sha256sum、python3 -I stdlib bytes/hash清单。初次 `python -I` 因命令不存在 exit127；改用 python3 -I 后 exit0。路径探测 rg 的不存在文件/无匹配有 exit2/1，已用准确路径读取，不隐去为成功。未运行应用测试/构建/语法编译；不据文档检查声称 TypeScript无新增错误。
- 隔离测试：**NOT_RUN，0项**，无数据库/服务替身运行。本报告的离线测试均为建议输入，不是结果。
- 真机取证：真实 PG、Neo4j、Milvus、Go/Python运行态均**未取证**，写入范围为零；未启动浏览器、listener、共享 dev，无凭据/env读取、联网安装、commit/push。
-生产闭环：**未验收**。已验证边界仅为准确文档与源码静态合同对照；已知风险为上述读泄漏、trace来源和跨会话异步恢复缺口，以及仍待实际取证的schema/权限/部署闭包。
- 唯一新写文件为本审查记录；未修改候选、正式合同、工单、fixture或业务代码。审查记录自身不自含摘要，交付后由协调方取实际 bytes/hash归档。
