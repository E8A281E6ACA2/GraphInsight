# GI-WO-070.01 reader C-API承载源窄采用追加候选

2026-11-21。版本：`GI070-READER-API-CARRIER-20261121-CANDIDATE-1`。状态：`FROZEN_CANDIDATE_PENDING_INDEPENDENT_APPEND_ACCEPTANCE`。收到准确独立QA矩阵后一次冻结；不等于追加已接受或获准执行。

##1. 实际责任、准确来源与当前确认

本实例续任实际委派的reader C-API承载专项owner，实际实例ID由协调方映射，不猜造或冒充历史owner；负责承载边界确认与后续获准追加，不代替C-AUTH/C-DATA内容签收、独立评审或工程准入。已读AGENTS.md、准确reader V1/V2及当前API相关条款。

|实际核对的输入（路径相对 `/home/yuanhuan/projects/GraphInsight/`）|bytes|SHA-256|
|---|---:|---|
|`docs/system-redesign/API_DATA_CONTRACT.md`|70790|`c859a84125dcb966da061531aa453adbbb899158652f2d62656bdaaf5729375a`|
|`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_20261121.md`|16534|`6809a8342474405412a7fea81b4c6c8e676356d996d72e45f39d743b96045011`|
|`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_V2_20261121.md`|13125|`ba0e104d2b96451f3de7c6a0bd118777e74bf234a8e5a7408f57d31084bdd474`|

本实例确认：以下最小reader专项承载范围不改变040身份或配置wire，不扩写既有纯核心采用。reader内容由实际C-AUTH/C-DATA专项owner负责；本实例只确认新增独立条款可承载其无接线条件合同。未发现此范围需改wire或与旧核心职责冲突。

已实际读取并核对独立矩阵 `docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_READER_QA_MATRIX_20261121.md`，10976 bytes，SHA-256 `bbad840166a7c0c6f342bd0fb445c58ae2bf3e962dfd86269628c5cb2e12cc30`。其§3全部15组和§3.1观察层级纳入本候选，不以owner V2§4映射替代。矩阵载明原QA `ae63e2744f3ab6437` 已接受准确reader V2的有界设计、关闭两发现且无新必需owner语义阻塞；协调方亦转交该结论及原reviewer `a9dd2eb602a2ff249` 对V2的限定建议。以上是设计结论，不是本追加候选或实际差异已审。本候选现一次冻结，交原QA/reviewer核准确摘要及§3文本，无须重派QA或重开全设计；冻结本身不是可执行追加授权。

##2. 精确落版位置和生效门

拟在准确70790字节API基线EOF（现第272行段落后）追加§3围栏内部文本，不含围栏。保留全部旧70790字节为逐字节前缀；新锚 `GI070-OFFLINE-READER-API-01无接线读取观察窄采用` 独立于旧 `GI070-OFFLINE-API-01纯分类窄采用例外`。旧条款不重排、不删改、不借040签收；reader例外仅属新增离线观察合同，不把旧核心排除生产reader的边界改为已经生产签收。

本次已补准确QA矩阵绑定并冻结，仍须由原QA/reviewer接受准确候选及追加文本；承载源责任实例依协调执行决定另行落版并留前后摘要/前缀证据，实际差异再独立核。基线漂移须停并按影响重绑。候选、内容采用、独立接受、正式落版与逐单工程准入分别登记，不授编码READY，不重开旧receipt链。

##3. 精确最小API追加文本候选（仅以下围栏内部文本，一次冻结）

```markdown

### GI070-OFFLINE-READER-API-01无接线读取观察窄采用

版本：`GI070-OFFLINE-READER-AUTHDATA-20261121-2`。本独立条款仅承载GI-WO-070.01固定 `config:read` / `config:write` 的无接线reader离线条件合同：真实database/sql接口上的读取操作观察、测试专用recording/scripted driver，以及已存在本地pgx v5.7.1 codec的离线映射验证；不创建真实PG连接/DSN，不调用生产Client.New，不接handler或配置guard。C-AUTH/C-DATA内容采用源为 `docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_20261121.md`（16534 bytes，SHA-256 `6809a8342474405412a7fea81b4c6c8e676356d996d72e45f39d743b96045011`）及同目录 `GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_V2_20261121.md`（13125 bytes，SHA-256 `ba0e104d2b96451f3de7c6a0bd118777e74bf234a8e5a7408f57d31084bdd474`）。C-API责任仅为承载边界确认及获准落版，实例身份由协调方映射；不替其它owner签收。

优先级仅限本reader切片：V2§2替换V1§5结果集收敛顺序，V2§3替换V1§5两段调用生命周期，V2§4展开V1§7离线验收映射；其余V1 SQL/键域、类型/精度、同事务选项、输出及无production proof限制全部继承。不是V2整篇替换V1，不重审或修改已接受纯核心/组合。既有 `GI070-OFFLINE-API-01` 的内容和有限优先级保持不变；本条不发布全配置source-of-truth，不覆盖未消费的Authz/Control/Mode候选或040合同。

采用V1§3的参数化S0–S4b SQL、完整键域与物理行保留规则，以及§4严格metadata/原始类型/时间映射：不用LIMIT、丢行JOIN、DISTINCT、提前grant成功或expiry过滤；仅已证完整空域可跳过依赖阶段，S4/S4b始终验证P。metadata只作条件防错，不能证明真实schema；TIMESTAMP不能凭time.Time补时区，NULL/空串/有限时间/无穷/解码失败不混同，不截断实际读取精度。bytea比较表达式仅为所列TEXT/VARCHAR条件模板，不证明真实列类型、比较语义、物理唯一性或无隐藏行。

单结果集观察严格按V2§2：首集Next结束先查Err；无错时在调用者显式Close前查NextResultSet及随后Err；额外集/切换错均Failed，不扫描或拼入第二集；最后显式Close并再查Err，只在全部观察成功后标Complete。database/sql可能自动Close；未暴露多结果集接口不证明物理协议无后续集。失败/提前关闭不能靠NextResultSet=false恢复完整性，清理错误不覆盖原错误。

两段session按V2§3绑定创建时ctx及同一Tx，使用RR/read-only BeginTx选项；S0完整唯一active后Paused，未来scope准入暂停点不实现caller header解析或生产scope证明。合法ReadRelations仅一次，失败/取消观察后不发后续Query/Commit；终态再次读取为InvalidLifecycle且不返回旧观察；Abort终态幂等。最小顺序单所有者状态守卫不承诺并发取消/重入框架；取消零调用边界以实际观察检查点为准，不抹去已发起操作。所有阶段成功且ctx未取消才可一次Commit；nil仅记调用ack，错误/未知无成功facts，Rollback清理不证明服务器结局、不重试Commit。recording driver须穿过database/sql接口覆盖结果集及生命周期，helper单元或codec测试不能冒充全流程。

输出仅 `IdentityRejected | Unavailable | TentativeReadObservation`，不是授权能力。reader不得将authoritative/visible/physical/nonNullKeys设true，不把SQL字节比较升级为完整exactBytes证明；不得生成CompleteCommittedFacts、proof构造器、生产可消费引用或回灌token。Commit nil后的观察仍仅暂定；未注入真实证明的输入不能生产授权，核心得到INDETERMINATE不是待绕过缺陷。测试若需暂定ALLOW/DENY，只在测试内拷贝观察并显式注入synthetic条件，不新增生产fillProofFlags路径，不缓存/跨请求复用/序列化观察为凭证。失败局部facts丢弃，新调用不复用失败facts。

本条不证明真实PG/schema/约束/可见性、RLS/分区、实际类型/typmod、服务器RR执行或可信COMMIT链；不发行生产proof、不构造生产reader或配置接线。真实DB连接、迁移、writer closure、CAS、配置I/O、mode、JWT/身份认证、caller scope传输、审计及method/path/DTO/HTTP/error/envelope/trace wire均不由本条签收、实现或运行。040及旧纯核心窄采用保持原字节和范围；F-U01-03真实PG/CAS必需验收、F-API01-02、正式订单及direct dependencies、fixture、registry、ledger、receipt、READY均不改变。准确独立QA验收输入为 `docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_READER_QA_MATRIX_20261121.md`，10976 bytes，SHA-256 `bbad840166a7c0c6f342bd0fb445c58ae2bf3e962dfd86269628c5cb2e12cc30`，其§3全部15组变体及§3.1观察层级一并采用，不以owner映射重编号删减或替代；全部NOT_RUN，不是测试结果。内容采用、准确候选独立接受、实际追加差异接受与工程准入分别登记；无业务编码、环境运行或发布授权，不自批READY或生产验收。
```

##4. 实际操作及边界

创建前确认目标不存在，仅新增本文件，未改正式API、旧候选、READY、fixture、registry、ledger或代码。静态bytes/hash核对 `python3 -I` exit0；未运行测试、服务、build、generator、DB或codec，无下载/外部服务、未读.env或凭据、未碰共享dev，无commit/push。隔离测试0次，无数据库或服务替身实际运行；真实PG/Neo4j/Milvus、Go/Python运行态及写入未取证，生产未验收。风险是把metadata、recording driver成功或Commit nil观察升级为生产证明，或把已绑定QA矩阵的冻结候选当独立追加接受/工程准入；以上均明确禁止。
