# GI070 单既有键 CAS 独立 QA记录

日期：2026-11-22。QA 实际实例 ID：`ae23cf539a777bbe9`（协调方本轮明确交接）；当前协调主会话 `graphinsight-0d`。作者实例由协调方交接为 `a5b2a9851ec917a30`，不是本 QA。本记录不冒签 reviewer、owner receipt 或工程准入，不继承历史 PASS。

##1. 范围、身份与结论

先读 AGENTS.md，从正式 GI-WO-070.01、GI-R-08 和 F-U01-03 独立推导，再对照单键候选及现有 ConfigPage/adminService/configs.go。只审 `retrieval/mode` 的 GET→CAS→原子成功审计及 UI 保存/恢复合同；不扩配置产品范围，不重审已采纳 core/reader，不将它们当本键授权证据。

**结论：REQUEST_CHANGES（合同验收冻结前需最小补订）；不是实现测试 FAIL，也不是生产验收。** 单键选择、正常/异常/并发/未知提交主要方向可实施；尚有两个 UI/客户端验收 oracle 缺口（Q1、Q2），不能直接冻结为完整纵向验收设计。另有 Q3 协议小缺口，应一并补清。本文未修改候选、正式合同或业务代码。

候选保持 `NOT_READY` 合理；正式工单 `implementation_authorized=false`、`HOLD_NOT_AUTHORIZED` 未改变。生产认证 wire、可信 trace、部署 writer 闭包、实际 PG 条件是明确未完成的接线/开门条件，不因本 QA 提出新发现；**不把这些生产证据反向作为纯离线 adapter/UI 切片的统一实施前置**。离线切片仍须单独获得范围、所消费合同与测试设计的版本化准入。

##2. 输入版本与字节核验

工作树 HEAD：`5291ecd81c22c1c639e126c4aee85dd0a83551aa`。输入为本地工作树字节，不等于都已进入该提交或可取回交接。路径相对于 `/home/yuanhuan/projects/GraphInsight/`；长度为原始 bytes，摘要为 SHA-256。

| 输入 | bytes | SHA-256 |
|---|---:|---|
| AGENTS.md |14791 | e1b809fef9ef455f941af81f446dfc9d31c22c570834e18d582481e71b239696 |
| docs/system-redesign/prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md |20701 | b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b |
| docs/system-redesign/requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json |105610 |5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc |
| docs/system-redesign/requirements-release/FORMAL_REQUIREMENTS.md |13561 |1ec7014f21ec3ede0083e8fef31061a79938dee3bace66524c50d87a7235a7e1 |
| docs/system-redesign/FAILURE_FIXTURES.json |477326 |554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e |
| docs/system-redesign/API_DATA_CONTRACT.md |75901 | fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df |
| docs/system-redesign/prep08/CONFIG_CAS_SCHEMA_PREFLIGHT_20261121.md |3954 | e28e09394d98574d377ba86002ab3f7b074f4fcbde3f162cd3859750bd7cfb68 |
| docs/system-redesign/prep08/QA_070_01_WRITER_INVENTORY.md |13924 | a63ab859ae521b7d55f0355839b4c2602b8db266d8fe55997659d1cce4708623 |
| frontend/src/pages/Admin/ConfigPage.tsx |105752 | a65e72ec08e585e1fe8c5cf2cc08f3417b5b23d4ac058ca0309844ad59aa9a2f |
| frontend/src/services/adminService.ts |30415 | ce7a2ee4a1bf2aaea6d121677a31ae83a6d1b34ae7ffef63b9acf22c190c4100 |
| frontend/src/types/admin.ts |18098 |94b0dbaa11c4466d3bdefaecc9eb77859e41cea7f53cc262af70964e798d4d0c |
| go-backend/internal/adminstore/configs.go |16742 | de03f0c5028a72defb0b6a69261cbf82f061ebdca3855a7e15a719e0ff6737fe |
| go-backend/internal/httpserver/admin_config_native.go |38522 |31bddaf748686ed1d0d06407574aa709551aecaf283a14f5681be3a7626d703d |
| go-backend/internal/httpserver/response.go |1292 |49db89b4077132ca828ed6e8987fdf038cb3fd3e984ffe346dc675c0e1d87e0d |
| go-backend/internal/httpserver/middleware.go |3012 | e488bc972cc101417f0abd3340f16ec301600bd3bd1cf511c9a666703e5d737f |
| backend/admin/init_default_configs.py |15990 |177a66d9ada5164f6c8698446fe10e7fc0249be8d3346030d66458d8e14b8604 |
| backend/services/runtime_config.py |12087 |4a7cf038b5d498d36c69b5a78f1839315c31fd57f50a11f5adaab58a24877a62 |

候选第5行已声明的工单/API bytes/hash，以及 schema preflight/writer inventory 摘要均与本轮实算一致。后两者本轮仅核摘要，不宣称独立重验其全量历史结论。协调方交接的候选20701 bytes/hash 与本轮实算一致；交接身份及“无在途作者”不是通过前提。

##3.具体发现与最小修订

### Q1（阻塞完整 UI 合同冻结）：全页 reset 与在飞编辑未纳入单键状态机

证据：候选37–40行只锁“该字段保存操作”，规定成功清草稿、失败/未知保留草稿；51行枚举旧写联动但未覆盖现有 `ConfigPage.tsx:631–646 handleReset`。该函数从 `configs` 分类快照重建**整个** formValues，并清空整个 dirtyFields；`buildFormValuesFromConfigs:247` 对本键还会缺省 keyword。首次初始化 `:417–429`也整表重建。单独 CAS 后分类快照未必已更新。

可复现的合同歧义：GET=keyword/v7，草稿 hybrid，PUT 已发；此时全页 reset 清草稿并恢复分类旧值，随后 UNKNOWN 或200抵达。或者 PUT 在飞期间选择 vector，200按“清草稿”抹掉后编辑。这些行为都可能满足“最多一条在飞”，却违反用户意图/未知结果保留，或用非权威分类/default 覆盖单键状态。候选未说明 reset 是明确允许丢弃的动作、是否在保存中禁用、是否清除 UNKNOWN 标记。

最小修订：明确单键状态独立于整页初始化/reset；全页 reset 不从分类/default 重建本键、不解除 UNKNOWN、不产生 PUT。单键若允许丢弃草稿，定义显式动作及待核实提示保留规则。选择最简单的在飞期间禁用本键选择与会影响本键的 reset，或明确定义请求草稿快照/编辑代际且200只清该次已提交草稿；无需新增服务端协议。

冻结用 oracle：以受控 Promise 屏障停住 PUT，依次触发 reset、改变选择、其他字段保存/Neo4j 成功后的 reload；分别释放200、409、UNKNOWN及网络错误。逐步比较本键持久快照、草稿、未知标记、按钮和 HTTP调用；不得出现分类旧值/default伪装权威、静默丢后编辑、未决写被reset认成失败/成功；其他字段流程仍可工作。此项可纯离线验证。

### Q2（阻塞客户端成功/未知 oracle 冻结）：未给出“可验证成功回执”的关联断言

证据：候选18行定义白名单 DTO，40行把“残缺成功响应”归未知，但未冻结一个**形状完整而与本次命令矛盾**的200如何分类；64行也未列这类输入。现有 `adminService.ts:206–229 extractApiData` 基本只检测 data 是否存在，TS `ConfigItem`不是运行时校验且 `updated_at` 当前不能表示合同允许的 null。

例：本次发 hybrid/expected=7，返回 HTTP200、code200、合法目标 DTO，却 value=keyword、version=7（或9）；仅按字段类型校验仍会清草稿、显示保存成功。该回执无法满足本候选“该次 CAS 恰一更新、version+1、RETURNING”事实，属于不能证实本次保存的结果，不能误判确定成功。

最小修订：冻结单键专用 DTO 的 nullable 类型与运行时解码；成功要求可信 HTTP200与envelope code一致、字段白名单/目标/flags/枚举/版本/时间合法，PUT还要求 `returned.value == sent.value`、`returned.version == expected_version+1`，同一 GET 行 id 保持一致。actor 在有可信主体上下文时核对，否则留给服务端/PG oracle，不能从客户端伪造头认定。响应不一致或不可验证按未知处理，不清草稿、不重放。trace按既定挂载边界检查，不用trace充当命令ID。

冻结用 oracle：完整合法回执、缺字段、null/错类型、错目标/id、错误flags、错值、旧/跳跃版本、HTTP/code矛盾各一组；只有完整且与请求关联成立的回执进入成功。之后 GET看到同值/新版仍不得为原命令补判成功。此项可纯离线验证。

### Q3（小修，协议冻结时关闭）：非 JSON Content-Type 的精确结果未定义

候选16行要求 `Content-Type: application/json` 并列举语法/字段错误统一400，但没有明确缺失、text/plain、application/json; charset=utf-8、不支持参数的处理；现有 decoder `admin_config_native.go:312–317` 不检查媒体类型。两个合理实现可分别返回400或415，造成异常 oracle 分歧。

最小修订：明定允许的媒体类型/参数及缺失/不支持时 status/error_code/message；可沿用400 INVALID_BODY以不引入新错误，也可由C-API选择415，但必须单一版本冻结。保持门关闭优先于body解析，拒绝时目标行查询/CAS/成功审计为零。无需新增产品功能或数据库。

##4. 已独立核对、可保留的合同内容与验收 oracle

以下是静态判断与未来测试输入，不是已执行用例：

| 类别 | 独立推导的可验证结果 |
|---|---|
| 范围 | 正式070.01唯一required为F-U01-03；parent依赖只导航；qa_trace_runtime不是强制改动。现有种子/UI已有四值，选单非敏感键不要求新增数值域。GET展示持久值而非承诺运行生效合理。 |
| 正常读写 | 合成keyword/v7 GET返回raw版、无成功审计；PUT hybrid/7仅更新value/actor/time/version，200须在明确COMMIT后，行v8且恰一success审计7→8，同可信actor/trace；同值PUT同样+1。无description/秘密投影。 |
| 输入异常 | 未授权/门关闭零配置调用；开门且授权后非法字段/重复字段/尾随JSON/大小写变体/缺version/字符串、bool、小数、指数、0、负值、超过int4上限均400且不查行。精确重复/字段大小写不能靠现有Go默认decoder实现。 |
| 数据异常 | 权威零行404无insert；NULL/非正版本、非法历史value、非false flags、重复/唯一性不可证或存储失败503且不回填、不泄露；int4最大版GET可读，匹配PUT503；最大版与较小expected不等仍按先冲突比较409。 |
| 并发 | F-U01-03要求双独立复位，屏障在锁前；A提交后放B及反向各恰一200、一409，版本只7→8，败者和再次stale零覆盖/零成功审计；捕获顺序、行/audit及实际HTTP。候选63行没有把stub当PG通过，符合正式fixture。 |
|事务故障 | 锁后UPDATE返回非恰一/非法RETURNING、audit INSERT失败均回滚、不发COMMIT、无持久成功变更；现有audit helper不检查RowsAffected，后续必须补该单键所需的恰一证明，不能原样复用就宣称满足。 |
| 未知提交 | COMMIT已尝试但缺成功且无权威未提交证据→UNKNOWN；实际提交/未提交两故障分支UI均无成功、保草稿、不重放；后续GET只确认当前设置，不归因原命令。不要求引入ledger或命令查询。 |
| 写入口/保存联动 |失焦、全量保存、模型与检索保存、AI/embedding/vector-store/parser连接测试、获取模型的saveDirty联动都不能写本键；直接旧store/create/delete/upsert/混批需重复保护，混批整体零SQL/零成功审计，其他字段原流程保留。现有源码确有这些旁路，候选承认是拟整改而非已关闭。 |
| UI恢复 | loading/404/503不伪造keyword/v1写基线；冲突保草稿，重读显示当前值/版后显式新提交；初读和恢复重试只GET；乱序旧读不能替换新状态；成功之后下一次编辑重新GET。需在Q1/Q2补清后冻结完整oracle。 |

拒绝审计在候选中明确另签，本轮只断言失败无**成功**审计，不臆定拒绝审计行数必须0，也不把拒绝审计策略另造为本键纯离线实现的大前置。

##5. 分层准入，不混用证据

1. **合同修订/离线切片**：关闭Q1/Q2并冻结Q3，版本化输入、所消费直接依赖/收据和验收设计，逐单授权后可做内存/SQL交互替身、共享apiClient mock、无浏览器UI状态测试。不接正式listener、不连配置PG、不借历史reader授权。mock只能证明输入映射、调用序列和UI状态；本轮未运行这些测试。
2. **正式F-U01-03真实PG端口**：仍为 `PORT_WITH_REAL_PG / BLOCKED_DECISION / NOT_RUN`，未来需一次性PG、准确runner/端口、锁前屏障、双顺序提交、事务/audit持久结果、隔离及停止/join/泄漏保留/finalization证据。不得以离线PASS替代。真实PG oracle不是纯离线单元编码先连接生产PG的要求。
3. **生产接线/写门**：须签准确配置路径的S0认证wire、可信mode/scope/global grant与actor/trace，实际主库可见性/唯一约束/int4及flags、表/角色/触发器/所有者旁路、全部writer排空和安全回滚。现有Trace仅trim/生成且对非空请求头不回写trim值，不保证非秘密或100字符可存，不能当可信审计来源的运行证明；候选已将此留作接线证据，不重开core/reader。生产证据缺失时关门，不允许回退legacy writer。

##6. 环境授权交接说明

本记录完成前，协调方通知真实用户已将独占合成PG/专用开发资源的常设授权写入 `AUTHORIZATION_AND_DISPATCH.md` 新节。本QA将该通知仅作为新授权交接背景，不据此启动资源（本次用户给本QA的任务仍明确只读且禁止启动）。**不将CAS PG的逐次用户许可列为待解决合同缺口**；上节的准确合同、工程准入、隔离资源/停止清场和实际PG证据条件仍需分别满足。本文不核签该新授权文件、不改变历史合同摘要，也未执行相关资源动作。

##7. 实际执行与未运行边界

-只执行本地只读定位、Read、git rev-parse和目标QA路径status，以及标准库hash/JSON解析。`python -I`首次探测exit127（系统无python命令）；改用 `python3 -I`，hash/bytes计算及两个正式JSON解析exit0（`JSON_PARSE_OK=2`）。前者不是被测业务失败，后者不是业务用例PASS。
-业务隔离测试：**未运行，0个业务用例取证**；未使用测试数据库或业务外部服务替身。未运行前端构建/TypeScript/Go/Python业务测试；仅文档只读审查，没有代码变更，未宣称构建或TS无新增错误。
- 真机：真实PG、Neo4j、Milvus、Go/Python运行态均**未取证**，未连接、未写入；未启动服务、数据库、浏览器，未触碰共享dev。
- 未读.env或凭据，未联网/安装、commit/push。没有PR head/base或合并候选测试SHA；上列HEAD仅工作树来源锚。
-仅新写本QA记录。未更改候选/业务/正式工单/fixtures/READY；没有生产闭环或CLOSED结论。已知风险是合同oracle仍有上述缺口，以及生产接线证据未具备；修订后应对准确新字节复核，不继承本版结论为通过。
