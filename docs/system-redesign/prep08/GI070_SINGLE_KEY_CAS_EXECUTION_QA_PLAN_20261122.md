# GI070 单键 CAS 独立执行 QA计划

版本：`GI070-EXECUTION-QA-PLAN-20261122-DRAFT-1`。实际独立QA实例：`ae23cf539a777bbe9`；协调会话：`graphinsight-0d`。状态：`DESIGN_ONLY / PENDING_V2_FREEZE / NOT_RUN`。本计划仅由本QA撰写，不是作者自测、reviewer签收、实施授权或PASS。

##1. 输入、范围与冻结条件

仓库根 `/home/yuanhuan/projects/GraphInsight/`；来源HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`，实际输入为工作树字节。下列bytes/SHA-256本轮以 `python3 -I`标准库重新实算，exit0。

| 路径（相对仓库根） | bytes | SHA-256 |
|---|---:|---|
| docs/system-redesign/requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json |105610|5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc|
| docs/system-redesign/requirements-release/FORMAL_REQUIREMENTS.md |13561|1ec7014f21ec3ede0083e8fef31061a79938dee3bace66524c50d87a7235a7e1|
| docs/system-redesign/FAILURE_FIXTURES.json |477326|554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e|
| docs/system-redesign/prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md |20701|b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b|
| docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_QA_20261122.md |14710|7e0c0784f0d40f7ae618959e02289c1cb86714bb7d16d6f95ea503a5e09ede57|
| docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_REVIEW_20261122.md |16698|43a941d07db7e99517eb79307e7035a57781dbfbb9b4cc537a9760808aec0567|

设计依据：正式070.01第1819–1893行、GI-R-08第160–188行、F-U01-03第6551–6595行；源码与API输入摘要沿本QA记录第2节，仅作既有研究锚，不宣称本轮重新全量审查。V1 REQUEST_CHANGES保持；V2尚未交付，本计划不预判其修法。下列局部编号只是本计划测试行，不新增正式required case；唯一正式required仍为F-U01-03。

执行前登记准确V2 bytes/hash、采纳/收据范围、实现head/base/实际测试SHA、实际runner与环境版本。涉及Q1–Q3/R1–R3的结果必须与V2逐条冻结后再执行，不能用本计划替作者选择协议。V1已明确且V2未改变的oracle也需经差异核对；本计划不是自动准入。

##2. 分层端口与证据资格

| 层 | 输入/资源与可执行边界 | 能证明 |不能证明 |
|---|---|---|---|
| L0 离线解析/脚本驱动 | 无listener、无数据库；严格JSON/raw行分类；scripted database/sql驱动，可信actor/trace为合成输入 | 字段词法、调用次序、错误分类、无COMMIT/UNKNOWN映射 | PG锁与原子提交、生产可信身份 |
| L1 PG-only CAS adapter | 独占合成PG、准确schema及admin_configs/admin_logs映射；直接调用候选adapter，不运行公共HTTP guard |真实锁、条件UPDATE、提交与审计原子性、adapter结果 | HTTP status/envelope、真实认证scope、UI、正式F-U01-03整体通过 |
| L2 正式HTTP fixture | 满足冻结端口合同的实际Go HTTP handler/路由与真实独占PG；可信身份/传输替身明确登记；捕获实际请求/响应字节 | F-U01-03双顺序的实际HTTP/PG联动，且仅在全部正式oracle与清场证据齐备时可判该case | 替身之外生产认证、所有部署writer闭包、生产验收 |
| L3 UI离线矩阵 | 有类型service/API mock与可控Promise/会话代际，无浏览器和外部连接 | 当前组件/状态模型草稿、请求、未知/冲突恢复、晚到回执 | 浏览器端到端、真实PG/生产运行 |

L1不要求先证明所有历史部署writer闭包：本次合成实例无业务数据，无生产写者可达；仅证明本runner/PG角色/资源/出站独占且无其他actor即可。生产闭包、真实ingress、生产角色/可见性仍属实际公开接线/开门条件。L2若只使用HTTP handler测试服务器/替身guard，需先签其是否满足正式PORT端口，否则只能记“HTTP+PG补充测试”，不能自行改正式case资格。无需Neo4j/Milvus/模型/Python服务作为此adapter局部用例前置。

开发环境常设授权按协调方交接执行，不要求每次另请用户允许CAS PG；但准确合同、工程准入与资源隔离条件不取消。本计划任务本身不启动环境。

##3. 合成数据、观测与清理约束

- 每个场景用独立database或独立一次性实例；schema隔离只有在候选SQL的search_path与全部对象归属已证明时采用，禁止默认落public共享表。地址/容器/端口/资源标签须白名单；不读.env、共享dev DSN或凭据。由环境runner交接合成连接参数，不写入报告。
- 正常配置C：固定合成id=101、category=retrieval、key=mode、value=keyword、version=7、两flag=false、updated_by为合成种子actor或NULL、updated_at固定UTC或合法NULL。actor A=7、B=8均只在合成库存在；audit基线为空（或记录精确初始集合）；可信trace为受控合成值，实际生成策略待R2冻结。
- 草稿A=hybrid、B=vector。非目标哨兵S：retrieval/rrf_k=60及一个合法其他类别配置，记录全部字段摘要；无关admin_logs设一条合成哨兵，记录摘要。每轮比较非目标集合及audit旧集合不可修改/删除，新增审计只允许冻结合同规定的事件。
- schema取准确冻结来源，不臆造生产DDL。正常库保留真实int4/唯一约束/FK；NULL/重复等不能被合法schema表达的故障用L0 raw输入测试，或另隔离的明确降级schema测试关门，不能为造反例偷偷放松正常库。核验版本列PG类型/flags nullability/约束覆盖范围，写入scope仅合成C、预先声明的audit和测试故障对象。
- 每次记录单调事件序号、actor、阶段到达/放行、事务开始、锁前/锁后、UPDATE影响行数/RETURNING、audit影响行、COMMIT发起/ACK、HTTP输入输出；测试时钟控制envelope时钟或按RFC3339/关联谓词比较，不以动态时间字节相等为oracle。
- 屏障用channel/latch/显式测试钩子，禁止靠sleep猜顺序。超时只用于abort上界，其数值、actor join截止及清场责任人由runner合同冻结，未冻结不运行正式fixture。
- 正常/异常/abort统一finalizer：先停生产者、取消调用/失效epoch、逐actor join；无法确认停止则物理隔离并保留整个PG/namespace/替身，登记资源ID、迟到写与泄漏，不删、不归池、不供下一case复用。全部停止后才删除本case资源，核对哨兵摘要。非测试地址/非白名单出站/临时路径外写立即abort。同名重置只有前轮停止和隔离已证明后才能做。

##4. PG双顺序及事务故障矩阵

以下“success/conflict/unavailable/unknown”先表示adapter语义；只有L2才可要求实际HTTP映射。

| 行 | 层与操作 | 确定性预期/证据 |
|---|---|---|
| P01 正常 | L1：读C；A发送hybrid/7 | GET无audit；写返回C id不变、hybrid/v8、actor7，UPDATE仅四字段变化；COMMIT确认后才返回成功，恰一success审计7→8，details不含value/description |
| P02 同值 | 独立C，A写keyword/7 |仍v8、恰一success审计，不能优化为不写/不审计 |
| P03 A先 | A/B均携7到锁前屏障；两者arrival记录后只放A，确认A COMMIT ACK，再放B | A唯一成功hybrid/v8/actor7；B冲突，零覆盖/零success audit；一个成功事件且trace属于A；再次stale=7仍冲突 |
| P04 B先 | 全新复位C与audit，交换先后 | B唯一成功vector/v8/actor8；其他同P03。不得把P03后顺接作为独立复位 |
| P05 实际等待（补充） | A已持锁，放B发锁请求；确认其在等锁后放A完成 | B读到v8后冲突；无需靠sleep判等待，记录PG/钩子证据。此补充不能替代正式双顺序 |
| P06 缺行 | 全新空目标，GET及合法PUT | not-found；无目标insert/upsert、无success audit；哨兵不变 |
| P07 非法行/耗尽 | raw version NULL/0/负值、flag NULL/true、非法值分别；最大int4另列 | 非法unavailable无修复/原值输出；最大版GET可读，匹配PUT unavailable无UPDATE/audit；不匹配expected仍先冲突，不发生溢出或归1 |
| P08 UPDATE故障 | 锁后SQL错误、影响行0/多行、非法RETURNING（能在L0表达；L1只在专用故障夹具可实现时） | unavailable，回滚，COMMIT调用0；配置/audit持久集合不变；异常原值/PG错误不泄露 |
| P09 审计INSERT失败 | L1在合成audit表上使用明确限定本用例的失败触发或权限故障；正常基线先证明同角色可写 | UPDATE执行但audit失败，COMMIT未发，事务回滚后C仍keyword/v7、无success audit；通过独立观察连接读持久结果，不能只看返回错误 |
| P10 audit非恰一 | L0脚本报告0行/RowsAffected错误；若L1使用BEFORE INSERT RETURN NULL故障触发则独立用例登记DDL副作用 | 均不允许成功，回滚无COMMIT；证明新代码检查恰一，不是只检查Exec error |
| P11 BEGIN/读/锁失败 | 分别注入不可达/扫描错误/锁等待截止 | 无200/无success持久变更；禁止隐式retry/upsert；锁超时归类依冻结合同，不以超时当然UNKNOWN（尚未发COMMIT） |

P09/P10故障对象只在一次性合成库创建、与生产“无DDL变更”主张分开。若adapter不提供该层可靠故障端口，记录BLOCKED_TEST_SEAM，不用伪造数据库报错替代原子性证据。

### 提交未知：必须分开真实事实与客户端知识

- U01（实际已提交，ACK丢失）：在确定COMMIT已送达且数据库完成提交后，于测试传输/driver代理丢弃ACK。adapter收到错误，应unknown而不是确定回滚；独立观察连接看到C=v8及一success审计。该代理须显式交接，不默认真实断网时机能证明已提交。
- U02（实际未提交，但调用方无证明）：在COMMIT边界可控地使事务未提交且只向adapter暴露不确定错误；观察连接确认v7/audit0。adapter仍unknown，不能利用仅测试观察者知道的事实伪装业务确定失败。
- U03（权威未提交证明）：只有V2/adapter明确列出的权威证明类型才测确定unavailable；禁止根据deferred rollback返回、连接清理成功或后续GET值未变推断。
- 两个未知分支L3均保草稿、显示待核实、不自动重放；用户GET成功只表示现在。相同值/更大版/audit一般可见都不能把原结果归为成功。持久audit存在不是adapter可以从丢ACK中推出的事实。
-仅L0驱动模拟过U01/U02时只能报告UNKNOWN分类通过，不能称真实PG丢ACK取证；L1若缺可靠代理则该部分NOT_RUN，正常事务回滚证据不受牵连。

##5. HTTP/安全投影矩阵（精确wire待V2冻结）

L2每次捕获method、准确path、headers（脱敏）、原始body、status、Content-Type、Cache-Control、完整envelope字段集与trace关联；对错误data只允许冻结error_code，禁止值/版本/actor/PG错误泄露。HTTP返回必须来自实际handler而非测试将adapter enum自行拼装。

| 行 | 输入/步骤 | oracle |
|---|---|---|
| H01 正常/冲突 | GET C；PUT hybrid/7；重复stale=7；P03/P04经HTTP分别运行 | V1候选200/409 VERSION_CONFLICT、raw版及RETURNING字段；用V2最终wire确认。原子性和双顺序证据同P03/P04，缺任一不能判F-U01-03通过 |
| H02 严格body | 缺/字符串/null/bool/0/负/越界version，7.0、7e0；非法value/空/大小写；重复/未知/case变体字段、数组/null、尾随第二JSON | 开门且授权后400 INVALID_BODY；目标查询/锁/UPDATE/audit0；旧{value}明确拒绝，无legacy兼容降级 |
| H03 媒体类型 | 无Content-Type、text/plain、application/json、json+charset及非法参数 | Q3所选接受/拒绝集合、精确status/code/message待V2冻结，不能预设415或400；拒绝零目标访问 |
| H04 前置顺序 | mode缺证、无S0、inactive、scope异常、完整无grant、授权存储不可判；另测写门关闭+非法body | 按冻结mode→S0→scope→global授权→handler顺序，零配置调用。认证wire未冻结则只验证计数/顺序补充，不伪称正式HTTP fixture全通过；写门关闭不解析body，精确503以V2为准 |
| H05 写旁路 | canonical旧无version、trim/编码/别名、POST create、DELETE、混batch目标在首/中/末 | 不进legacy，混批整体零SQL/audit，哨兵不变；409 CONFIG_CAS_REQUIRED及别名404/同安全handler具体集合待冻结；不跟随PUT redirect重放 |
| H06 R1 管理读 | 非法value及description含独特合成秘密探针；flag异常；GET列表/类别/单项；分页目标跨页及搜索filter | 所有输出/诊断均不泄露探针；省略/安全投影/整批失败、total/页边界语义及getAll其他字段不受阻的实现选择待V2冻结。仅测真实已有路由，不虚构retrieval/all |
| H07 R2 trace/actor | 外来actor/tenant头；X-Trace-Id空/空白/超长/重复/凭据状/首尾空格，含认证失败路径 | 未可信头不能变actor；响应header/envelope/audit有效trace一致、可存储且不泄原头；V2选择服务端生成或可信ingress策略后冻结精确期望。不能仅“符合长度”就当非秘密 |
| H08 回执损坏 | transport替身返回200但缺字段/错id、target、flags、值、旧/跳版、HTTP/code不一致；时间nullable与错类型 | Q2决定完整成功校验与unknown分类；无假成功、无自动PUT。此行客户端/transport补充，不声称PG会正常生成这些错误DTO |

泄漏扫描范围含HTTP、捕获日志、UI、audit.details；不要将全量请求headers/error对象保存到报告。捕获器只保安全字段，秘密探针是纯合成且只报“命中次数”，不打印匹配内容。

##6. UI与service可执行状态矩阵

用可控Promise与HTTP请求计数器，保存每次状态快照及请求基线/草稿revision/session generation；不依赖浏览器。后续若需真实浏览器单列准入与证据。

| 行 | 操作序列 |预期/待冻结项 |
|---|---|---|
| C01 首载 | GET悬停→404/503；点击重试→合法C | 无fresh基线PUT0；loading/empty缺行/error明确，重试仅GET，取得合法C后才允许显式保存；其他字段可独立使用 |
| C02 正常 | GET7→编辑hybrid→保存悬停→双击/失焦/测试连接→合法200 | 最多一PUT，准确expected7，无自动其他目标PUT；成功显示8并按冻结草稿规则清理，下一轮编辑须GET，不用PUT回执替代写基线 |
| C03 冲突 | GET7/草稿hybrid→409→GET8/value vector | 草稿保留，当前持久值与草稿同时可辨；GET失败禁写；显式确认后才提交expected8新命令，不在保存瞬间静默换版 |
| C04 确定失败 |400/404/503发生于可知未提交边界 | 草稿不丢/不成功，恢复动作只GET或按冻结输入修正流程；不自动重放 |
| C05 未知 | UNKNOWN、PUT后网络错误、代理模糊错误、H08坏回执→GET同值/异值/更大版 | 待核实状态保持，无原命令归因；显式新命令先展示新基线再确认；reload/login只GET，无缓存/持久草稿自动PUT |
| C06 Q1 reset/编辑 | PUT在飞时reset、继续编辑；200/409/unknown分别迟到；其他配置reload/初始化晚到 | 禁用还是revision保留规则待V2；不得抹后编辑/用列表default当权威，reset不能把UNKNOWN转成功/失败；无隐式PUT |
| C07 所有旧联动 | 本键dirty，逐个失焦、saveAll、模型与检索保存、AI/embedding/vector-store/parser测试、fetchModels、Neo4j成功reload | 每种操作目标PUT0、其他键保留原流程和准确计数；全量dirty计数排除目标独立保存项；联动成功提示不声称本键已保存 |
| C08乱序读 | GET1悬停→GET2完成→GET1 success/error/finally分别抵达 |仅当前代次/序号可变state；旧finally不能清新loading，旧值不成为新基线 |
| C09 R3 会话隔离 | A的GET/PUT悬停，切B并取得B草稿，释放A的200/409/UNKNOWN/401/error/finally；另测unmount | 不改B草稿/错误/保存态/基线，旧401不清新session；B先fresh GET才可写；请求取消不被当服务端事务已回滚。准确代次规则待V2 |
| C10 R1 getAll | 分类响应缺目标或安全投影/失败，独立单项GET另返回成功/503；Promise完成顺序交错 | 按V2所选投影与加载策略，目标失败不能阻塞其他字段、分类响应不能覆盖独立本键，description探针不进UI |

##7. Q/R对照槽位与验收记录格式

| 问题 | V2需交付的确定输入 | 本计划关联 | 当前 |
|---|---|---|---|
| Q1 | reset/初始化、在飞编辑及成功清草稿的唯一规则 |C02/C06/C07|待V2，不核销|
| Q2 | 专用DTO、nullable、成功回执关联谓词与错误分类 |H08/C02/C05|待V2，不核销|
| Q3 | 接受媒体类型/参数与精确拒绝wire |H03|待V2，不核销|
| R1 | 所有管理读入口的目标投影/省略、分页total与独立加载 |H06/C10|待V2，不核销|
| R2 | trace信任转换、生成/入口/重复规则及失败wire |H07/P01|待V2，不核销|
| R3 | session代次/序号、旧401拦截和卸载 |C08/C09|待V2，不核销|

每行执行记录必须包含：需求/合同/fixture版本与输入hash、PR head/base与实际测试SHA（无PR写无）、实现/runner SHA、PG镜像digest与schema来源摘要、资源ID/隔离范围、合成fixture版本、命令与exit、实际输入输出/事件顺序、安全捕获文件摘要、预期比较结果、未覆盖边界、清场/join结果、责任人实例ID。失败不得改预期掩盖；修订代码/基线/配置后按影响重测，旧PASS不继承。

正式F-U01-03的PASS只在L2端口资格、P03/P04真实PG双顺序、stale/旧body兼容、实际HTTP/envelope、行/audit、无越界副作用与安全清场等正式断言全部具备后单独登记。L1单独通过须标“PG adapter通过，F-U01-03整体NOT_RUN/未满足”，L3通过不得替代L2。其他矩阵是本范围补充验证，不增required IDs，不创命令ledger/新endpoint/全配置CAS。

##8. 本次实际执行边界

本次仅Read非作者review、只读rg与Python3标准库bytes/hash和目标路径不存在检查，exit0；未重复审V1、未读取V2、不预测修订。只新写此计划，不改业务/合同/旧QA结论。

业务测试与环境动作：**NOT_RUN，0项执行结果**。无PG或外部替身启动；真实PG/Neo4j/Milvus、Go/Python运行态均未取证，写入范围零；未启动服务/浏览器，未读.env或凭据、联网安装、触碰共享dev、commit/push。此文不是实现验收、生产验收或资源已清场证明。
