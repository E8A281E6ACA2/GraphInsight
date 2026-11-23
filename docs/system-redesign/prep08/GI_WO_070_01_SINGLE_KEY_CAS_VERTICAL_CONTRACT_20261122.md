# GI-WO-070.01：单既有配置键 GET → CAS → 成功审计纵向合同候选

版本 `GI070-SINGLE-KEY-CAS-20261122-CANDIDATE-1`，状态 `AUTHOR_CANDIDATE / NOT_RUN / NOT_READY`。作者标识 `gi070-single-key-cas-author-20261122`（本次实际配置/C-API/C-DATA/C-AUDIT专项作者，协调方映射真实实例，不是历史 owner）。本文提出决定，不签 QA、review、receipt 或工程准入。

基线：`requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json`1819–1893（105610 bytes，SHA-256 `5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc`）、`FORMAL_REQUIREMENTS.md` GI-R-08、`FAILURE_FIXTURES.json` F-U01-03；`API_DATA_CONTRACT.md`（75901 bytes，SHA-256 `fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df`）§2.1–2.4。沿用 `CONTROL_WORK_ORDER_REMEDIATION_V2_20261121.md` §3 的单键方向及 `CONFIG_CAS_SCHEMA_PREFLIGHT_20261121.md`（`e28e09394d98574d377ba86002ab3f7b074f4fcbde3f162cd3859750bd7cfb68`）、`QA_070_01_WRITER_INVENTORY.md`（`a63ab859ae521b7d55f0355839b4c2602b8db266d8fe55997659d1cce4708623`）的约束，不把旧候选中的列表版号、command/intent/ledger、全配置迁移纳入。本稿若被采用，只补该键的§2.3 GET/PUT、§2.4消费者及相应验证边界；不重定§2.1/2.2、040身份、其他配置或任何已有限采用切片。正式承载源及优先级仍须另行版本化签收。

## 决定一：只选 `retrieval/mode`

- `backend/admin/init_default_configs.py:140–147` 已声明非敏感种子，来源 `DOCQA_RETRIEVAL_MODE`，源码默认 `keyword`；`backend/admin/services/config_service.py:329–334`另有同键缺省定义。`ConfigPage.tsx:1423–1437`现有选择值 `keyword | vector | hybrid | graph_hybrid`，`admin_config_native.go:910–916` 已承认 `retrieval` 类别。选择此键而非 V2 举例的 `rrf_k`，因为已有完整选择域，不需要新增数值上下限产品决策。只证明**源码候选存在**，不证明目标 PG 有行、历史值合格或种子已执行。
- 沿用现有四个**精确小写**选择值，仅允许改该行的 `value`。不改 `backend/services/runtime_config.py:13–30,95–105` 的 DB/环境/缺省与规范化逻辑，不改 `retrieval_orchestrator.py:138–189,846–850` 的 mode override、回退、图谱/向量行为。管理 GET读的是持久化设置而非有效运行模式；200只说“配置已保存”，不说“已经生效”，不承诺即时、重启、跨进程时序。闭门不能用初始化来救缺行。实际行若为旧 API 接受的非规范字符串（含非公开内容），不输出、不静默规范化、不覆盖；若届时确需迁移此类值，须另行决定映射或保留原值并继续只读，不在本单作产品选择。预期合格数据路径不需要新增产品语义。

## 决定二：现有单项路径、权威版本、恢复及原子审计

**方法与门序。** 唯一权威 URL 为 `GET /api/v1/admin/config/retrieval/mode`，同 URL `PUT` 写。按基线先 mode → S0/active → scope → 完整 global-only 授权（GET 固定 `config:read`，PUT 固定 `config:write`）→ 本键 handler；无上游 ALLOW 则下游配置查询、CAS 和成功审计为零。识别别名/解码/trim 后可能落到同键的旧路径，不得落回 legacy writer；非规范拼写若不规范跳转到同一安全 handler，则拒绝404 `NOT_FOUND`，不得为 PUT 做自动重定向重送。候选只读门不成立或写门关闭时，适用方法经授权后503 `ADMIN_STORE_UNAVAILABLE`，不尝试存取或解析 PUT body；不把现有 permissive 路由当安全默认。权威 GET/PUT 响应 `Cache-Control: no-store`。

**请求。** PUT `Content-Type: application/json`，例如 `{"value":"hybrid","expected_version":7}`。只接受单个完整 JSON 对象，字段各恰一次且按字面区分大小写：`value` 为上述四值之一的 JSON string；`expected_version` 是十进制 JSON 整数字面量 `1..2147483647`，不接收字符串、null、缺省、布尔、小数或指数表示；拒绝重复/未知字段（包括 body 的 id、description、category、key、actor）、尾随第二个 JSON 值等。错误统一400 `INVALID_BODY`，不查目标行。不支持 `If-Match`、query version 或隐式默认；旧 `description` 写能力不迁移到这一单键。`raw version` 是 PG `admin_configs.version` 原始 `integer`（int4）列，wire 响应字段仍叫 `version`（JSON number、TS 安全整数），不是新增 `raw_version` 字段；客户端只从成功权威 GET 的同一行取 `expected_version`，不用分类列表、`/all`/缓存/默认值或自行 +1。成功 PUT 回执可更新已保存展示，不授权下一次跳过 GET 获取写基线。服务端以实际谓词比较，不声称能证明一个整数在客户端的来源。

**响应。**复用 `response.go::WriteJSON`：`application/json; charset=utf-8`，`{code,message,data,timestamp,trace_id?}`，`code`=HTTP status，`timestamp` 为 UTC RFC3339；`trace_id`取响应 `X-Trace-Id`，空/无则省略而非 null。常规 `Trace` middleware 对已有 header 去首尾空格、缺失/空时生成，再设置响应头，所以正式挂载的常规请求必须有 trace；审计使用同一个有效值。接线需证明 ingress/middleware产出的 trace 非秘密、可安全记录且可存入现有 `admin_logs.trace_id`（ORM String(100)），不能用 trace认证或定位原命令；无可用 trace 不进入 CAS。下表错误 `data` **只有** `{"error_code":"…"}`，无原始错误、值、版本、actor 或 PG细节。成功 `data` 白名单：`id` 正整数、`category:"retrieval"`、`key:"mode"`、`value` 四值之一、`is_sensitive:false`、`is_encrypted:false`、`updated_by` 为正整数或省略（SQL NULL）、`updated_at` 为 RFC3339 时间字符串或 null（SQL NULL），`version` 如上；不投影自由文本 `description`（原 DTO 可选）。GET 与 PUT 成功用同形状；PUT 的值/actor/时间/版本来自 `RETURNING`，只能在确认提交后展示。现有源码依据：`admin_config_native.go:219–235,259–317`、`configs.go:16–27,124–157,276–340`；旧 GET 的 `COALESCE`/`LIMIT1` 和旧 PUT 的无条件写/缺行创建都不是本候选实现。

| 经适用前置后的分支 | HTTP / `data.error_code` | `message` |
|---|---|---|
| GET 合格持久化行 |200 / 成功 DTO | 获取成功 |
| PUT 恰一更新 + 成功审计，COMMIT 明确确认 |200 / 成功 DTO | 更新成功 |
| GET 或 PUT 权威确认零行 |404 `NOT_FOUND` | 配置不存在 |
| PUT body 非法 |400 `INVALID_BODY` | 请求体错误 |
| PUT 当前合格行的 raw version 不等于 expected |409 `VERSION_CONFLICT` | 配置版本已变更 |
| GET 存储/行状态不可证明；PUT 存储、审计、版本耗尽或其他确定的提交前失败；对应门关闭 |503 `ADMIN_STORE_UNAVAILABLE` | 配置数据服务不可用 |
| PUT 已尝试 COMMIT，未收到成功且无权威未提交证明 |503 `UNKNOWN_COMMIT`（仍能响应时） | 保存结果待核实 |
| 已授权 writer 对本键 POST create、DELETE 或 batch（第3节） |409 `CONFIG_CAS_REQUIRED` | 此配置仅支持带版本的单项更新 |

接线继承基线§2.1/2.2候选的 mode/授权证据缺失503 `AUTHZ_POLICY_UNAVAILABLE`、scope400 `INVALID_SCOPE`、完整无 grant403 `PERMISSION_DENIED`。**唯一不从源码替历史合同拍定的 wire 缺口**：该配置路由的 S0认证拒绝 wire（缺失、无效、过期、主体缺失/inactive、重复/存储不可判定对应的正式 status/error_code/消息映射），须 C-AUTH/C-API 针对准确路径签收；未签不能接生产 guard，不把040 登录/其他路由的 wire照搬。本文提供本键、数据字段、成功审计既有枚举和新业务错误的单一候选，无须另选其值。拒绝审计不在本稿签收范围，不断言有/无或影响；失败不得冒充**成功**审计。

**C-DATA / C-AUDIT。** 不改 schema。只有权威主库读取及可见性、实际 `(category,key)` 唯一约束（覆盖目标行/分区、等值语义）、配置和审计表/角色已证明，才接受 GET 的零/一行分类。行须精确同键、字段类型合法、`is_sensitive` 与 `is_encrypted` 原始值均明确 false、`value` 属四值、raw `version` 非 NULL 且为正 int4；不使用 COALESCE、不取任意第一行、不对异常值回填/修复、不得记录原值。正版本达到 int4 最大值仍可读，不再可写；匹配该版本的 PUT503，不绕回1。未证实实际适用 int4 列则关门，不猜一个更宽兼容类型。

PUT 在同一 PG `READ COMMITTED` 写事务按键读锁 (`FOR UPDATE`，完成唯一性检查后分类)；缺行404，异常503，合法但不等409，无成功审计。匹配且可递增时执行 `UPDATE ... WHERE category=$1 AND key=$2 AND version=$expected RETURNING ...`，只改 `value, updated_by, updated_at, version=version+1`，恰一行且返回值符合合同才继续；锁后不符合恰一不是可回退 upsert 的信号，回滚并503；即便同值 PUT也按一次新命令递增并审计。复用 `configs.go:330–334,595–619` 同 `tx` INSERT，要求恰一成功审计行，再一次 COMMIT。沿用 `admin_logs`：`action='update'`, `resource='config'`, `status='success'`, `resource_id` 为返回行 `id` 的十进制字符串；`user_id=operator_id` 均为可信 S0 主体，`tenant_id=NULL`，`trace_id` 同有效响应 trace，`details`仅 `{category:"retrieval",key:"mode",version_before:<int>,version_after:<int>}`。本键 `ip_address,user_agent=NULL`（不采客户端自报；不改变其它写者字段）；不放值、描述、凭据、原请求/转发头。不得复用当前从头取 actor/tenant 的 `buildConfigMutationRequest`作为信任源。审计 INSERT失败时不发 COMMIT，回滚整笔；COMMIT 若发起后不明确，只做连接/事务清理，不用清理结果冒称回滚。成功审计和版本应一起提交或一起未提交；无额外审计池/补写/outbox、不给 trace 命令 ID语义。

**ConfigPage / adminService。**该字段独立显式保存：打开现有区域或开始编辑前走独立单项 GET；其加载/404缺行/503失败不阻塞其他字段，未取得合法 fresh 基线不允许提交。持久值和草稿分开；提交锁住该字段保存操作、最多一条在飞，不随失焦或连接测试发送。一次明确保存消费当前展示的 GET 基线（不能在保存时悄悄换成没给用户看过的新版本）；丢弃乱序旧读响应。本键使用独立有类型的单项 get/CAS 方法，仍走共享 `apiClient`，绕过 `cachedGetData`，在错误归一化中保留可信 HTTP status、`data.error_code`、trace，不能凭中文消息分支、不打印请求体。普通配置 `configApi.update` 保持原签名但显式拒绝把目标键送入普通写路径。

- 成功（200）：确认持久成功、显示返回值/版本、清草稿；另一轮编辑须再 GET。409：保留草稿，重新 GET 后同时展示权威当前值/版本与草稿，显式确认才提交新命令；失败/404 保持禁写，重试按钮只发 GET。确定的失败：不清草稿、不显示成功，可修正输入或只 GET 恢复，重新确认前不再写。旧客户端 PUT 缺 expected 在开门后400，无降级；门关闭时503（仍无写）。
- `UNKNOWN_COMMIT`、发出 PUT 后网络超时/断连、无法验证的中间层错误或残缺成功响应：显示“保存结果待核实”，不自动重放、不清草稿。可 GET 查看**现在**的设置，值相同、版本前进或看到一般审计都不能归因原命令；原状态保持未知。操作者拿到新的权威值/版本并显式确认后可另发新命令（若此前事务仍在途，新的 CAS仍以比较结果为准）。重载/重新登录只重新 GET，绝不从缓存或持久化草稿自动发 PUT。没有命令级查账新协议。

## 决定三：writer 闭包与安全回滚

同一目标键以实际 store归一化与 PG 等值语义界定，不能靠 UI 或 URL 字符串过滤替代 store/部署约束。以下是逐条拟处置，不是运行态闭包证明。

| 已知入口／来源 |该键的处置与证据 |
|---|---|
| Go 普通 PUT、`UpdateConfig` 含缺行 auto-create、`createConfigInTransaction`及无已证调用者的 `upsertConfigInTransaction` | handler只走目标 CAS；在旧 store 写入口及可复用事务 helper 拒绝该键，包括经 normalize/trim 后命中，禁止直接调用绕过。查明全部引用，禁止此键走任何 create/upsert helper。 |
| Go `CreateConfig`、`DeleteConfig`、`BatchUpdateConfigs` | POST/DELETE/批量命中本键都返回表中409；batch 在任何 SQL/成功审计前检查整个请求，混合批次整体拒绝、不静默跳过；未命中保持旧行为。store 重复保护不能只靠 handler。 |
| Go verified-save（`admin_config_model_connection.go:277–311`）及其它 probe | 已见 Neo4j 写死 `neo4j` + uri/user/password/database，与目标不同；其它 probe 用准确部署调用/路由证明不触及，通用旧 store 的拒绝也必须覆盖；不运行外部探测来证明。 |
| `ConfigPage`旧失焦、`handleSaveAll`、`saveDirtyAiServiceFields` | 移除目标键旧失焦提交，排除全量保存/计数及共享 saveDirty 列表（模型与检索保存、AI/embedding/vector-store/document-parser 等测试前保存的间接调用一并隔离）；只从行内确认走 CAS。别的字段保留原流程。旧页面/脚本要升级或只读，不允许双轨、版本协商降级或代理自动重试。 |
| Python 公共 config退役 handler、CRUD create/update/delete/batch、service set/upsert/create/update/batch/delete | 源码退役不等于部署停止；明确排空旧 route/脚本和进程。通用 Python 写边界对该键拒绝（混批不部分写目标；运行许可须证明无绕途）；无实际调用则以部署及数据角色证据证明不可达/不可写，不接新 Python 写端口。 |
| Python `get_config_item` 默认物化、`init_default_configs.py` | 命中该键缺行不触发 insert、也不提供伪 `ConfigItem`/版本给管理 CAS；运行态业务只读 fallback 保持，`runtime_config._load_category` 本就只读。默认初始化若将触及目标表，必须停用/排除本键并取证，不可在回滚窗口重新启用来补种。 |
| `migrate_ai_service_config.py`、`migrate_add_is_encrypted.py` | 前者源码仅 rename `openai`→`ai_service` 与相应插入，不应触及 `retrieval/mode`，仍以准确版本/权限证明；后者涉及共享列（回滚会 drop version），本窗口停用、不执行或回退该脚本。 |
| `database.py::init_db/_ensure_admin_config_unique_key` 启动清重/建索引及 `cleanup_users.py` | 前者可能删目标重复行，后者可能改该行 `updated_by` 并改成功审计 `user_id`，不是无关；须证明这些操作对目标与审计物理不可达，或停用并排空。若当前启动必经破坏性修复且无法隔离，不切流；不改业务默认值。 |
|其它部署写者（历史二进制、别名/兼容代理、后台/cron、人工 SQL、第三方、DB角色/所有者、触发器/可写视图等） | 按准确构建/路由和凭据所属角色列实证，迁移进唯一 CAS 或停用/隔离并验证不能写该行（含 insert/delete、搬移主键、元数据、改审计）。读角色、已停实例身份不得仍能旁路；唯一 CAS 写身份须由受控候选进程独占，不能把同角色发给旧 writer，不能只靠撤表级 GRANT 后仍继承 owner/绕行。按部署证明真实约束/可见性和隔离；不能不经批准临时加 RLS/触发器等来替代证据。任一未证、漂移或排不空则关门。 |

切换顺序：先拦住该键旧入口和真实写者并排空在途、证明运行身份/路由/PG 数据条件；保持读与写门分离；部署只认候选协议的后端和更新 UI，旧客户端接受明确失败；核算实际门/可回退产物 SHA 后才允许打开目标写门。未完成期间不得让该键回退到旧写。回滚先停新写、排空或隔离在途，记录当前行 raw version 与审计事实及未决结果；保留行、版本、审计，不降版本、不从备份覆盖活跃行、不恢复无版本入口、软授权或旧脚本。只退到经验证仍维护拒绝旧写和上述授权条件的构建；没有兼容构建或未能收敛在途时继续停写（安全读可独立成立才读）。业务确需恢复一个旧值，须在获准恢复后由操作者读最新权威版本并显式 CAS，有新版本/新审计，不是版本回退。

## 最小实施面、QA oracle 与准入

- 后续获准才改：Go既有配置路由/handler 中此键的鉴权后分流、严格输入与错误映射；`adminstore/configs.go` 的权威单项读、条件写和现有 audit INSERT、小范围旧入口护栏；`types/admin.ts`、`adminService.ts`、`ConfigPage.tsx` 对单一字段及现有批量/联动触发的收口。其他 writer以可证明的排空/拒绝为先；如确有必要触碰 Python writer 或运维路径，限于阻断该键且纳入准确准入差异，不改读者默认行为。不改 `qa_trace_runtime.py`，不拆无消费者 proof 函数，不添加新 endpoint、DDL、后台模型调用或新的全局写协议。
- **正式 required F-U01-03** 保持 `PORT_WITH_REAL_PG / BLOCKED_DECISION / NOT_RUN`。以后按正式 fixture 冻结：一次性真实 PG 中合成同键 `(version=7,value=keyword)`，A/B 的 `expected_version=7`、不同 actor 和 `hybrid/vector` 草稿。屏障在**获取目标行锁/条件更新前**，先放 A 到确证 COMMIT 再放 B，独立重置反序；每轮恰一200且版本8、胜者 value/actor 唯一，恰一成功审计对应 `7→8` 和胜者 trace；败者及再发 stale=7 均409无覆盖和成功审计，旧 `{value}`400；捕获实际 HTTP/envelope、行数、行/audit/顺序与无越界写，不能把 stub通过算成 PG oracle。守正式 case 的合成资源停止/隔离/清场规则。
- **配套候选、非新增 required case。** 安全前置拒绝零配置调用；正常 GET 给真实 raw 值/版且零成功审计；真实零行404 无插入，NULL/越界/异常 flag 或历史非法值失败无回填无泄露，合法最大版本拒再写；审计 INSERT 故障两者回滚且不发 COMMIT。对丢失 COMMIT ACK 分别模拟实际已提交/未提交：Oracle 都无成功 UI、无重放、保留草稿；若 SEPARATE GET 成功也只展示当前值。UI 离线替身分别覆盖 loading/404/503、初读及失败恢复只发 GET、同值 UNKNOWN仍未知、冲突保持草稿并用重读后的版本显式提交、旧无版本客户端/别名/混批不得写，以及所有 save/test 联动零目标 PUT。部署回滚验证旧写持续被拒，数据/版本/审计保留。离线 adapter/UI只能验证合同与状态转换，不能替代双顺序、锁、审计原子性、角色和切流证明。
- **正式直接依赖消费**：N-010.01/C-API 冻结本键 wire、兼容与身份映射；N-010.04/C-AUDIT 冻结上述成功事件和提交失败边界（拒绝审计仍另签）；N-020.01/C-DATA 冻结实际行/schema/锁/可见性及 PG事务证据；N-030.01 冻结 formal case 对端口、隔离和验收证据的映射。父包仅导航，GI-R-08追溯 BE-106/BE-353只作来源锚。安全接线还要 C-AUTH/C-API/C-OPS以真实构建证明可信 mode 来源与 listener、S0/transport scope、RR 完整/可见性及明确 COMMIT、可信主体/trace贯穿；C-OPS/C-DATA 和实际 writer owners 签本键运行态闭包及回滚。纯核心/reader及已清场的专用 RBAC-reader PG只保留原边界，不重审、不当生产授权或本键 PG证明，不借其授权发配置查询/写或启 listener。未满足任何实际消费门，不接公开路由/不开放写门；离线测试获逐单准入后仍不能转成真实配置 PG、浏览器或服务授权。
- 将本文准确字节交**原独立 QA 和原非作者 reviewer**，按实际实例 ID/范围/版本分别登记；他们独立给结论，工程方登记合同收据、冻结输入/期望和逐单准入，不能靠本文自批或继承旧 PASS。测试将另记合同/fixture、head/base/实际测试 SHA、命令和 exit、环境数据、已验/未验及资源责任人。当前仅本地静态研究，基线 HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`；没有业务测试或独立验收，没有 PG/Neo4j/Milvus 或 Go/Python运行态和写入取证，生产未验收。未改正式 API/工单/fixture/READY/代码，未触碰共享 dev/凭据，未运行数据库、浏览器或服务，未安装/联网/commit/push。
