# GI-WO-070.01 离线reader V2：结果集与生命周期定点修订

日期：2026-11-21。版本：`GI070-OFFLINE-READER-AUTHDATA-20261121-2`。

##1.准确对象、责任及状态

本实例为协调方实际续派C-AUTH/C-DATA专项owner，对本文件列明的内部reader合同作窄采用决定，不冒充历史owner、C-API或独立评审实例。实际实例ID由协调方登记。

精确继承 `GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_20261121.md`，16534 bytes，SHA-256 `6809a8342474405412a7fea81b4c6c8e676356d996d72e45f39d743b96045011`。原件冻结不改。本V2仅替换其§5的结果集收敛顺序、两段调用生命周期，并展开§7离线验收映射；其余SQL/键域、实际类型/时间精度、无production proof、同RR及输出限制全部沿用，不重审已接受核心/组合。当前所消费API基线仍是 `c859a84125dcb966da061531aa453adbbb899158652f2d62656bdaaf5729375a`，本次不改API。

协调方消息转交：原QA `ae63e2744f3ab6437`要求上述两项定点澄清；原reviewer `a9dd2eb602a2ff249`建议限定采用、无核心新语义阻塞，但同样要求额外result set在显式Close前检查，并保留metadata仅条件防错。两者针对原件，不是V2已接受。本次不以reviewer的限定建议绕过QA未关闭问题。

状态分别为：**专项owner内容采用：ADOPTED_BOUNDED_READER_V2；独立QA/reviewer：PENDING_ON_EXACT_V2；C-API窄落版与工程准入：PENDING**。不造测试PASS、不改READY、不授予自己编码或运行权限。

##2.单结果集的准确观察与收敛顺序

每阶段只允许一个结果集。所有观察在同一事务、同一Rows对象上进行；不能在Close后声称排除了后续结果集。

1. QueryContext成功取得Rows，核Columns顺序/数量与允许的DatabaseTypeName；metadata未知/不符失败。它只是返回值条件防错，不证明真实schema、域/分区/约束/可见性、服务器执行或完整性。
2. 循环Next，逐行Scan，保留原始物理行。Scan/Next异常不得标Complete；清理仍执行。
3. 首个结果集Next返回false，先检查Rows.Err。非nil立即记失败，不继续解释空域或分类。无错时，**在调用者显式Close之前调用NextResultSet**：
 - true：存在额外结果集，立即记失败；不Scan额外集、不拼入当前阶段、不继续下一个授权查询；Close清理。
 - false且随后的Rows.Err非nil：结果集切换/尾部失败，记失败。
 - false且Rows.Err为nil：在database/sql接口所能观察的范围内没有后续结果集，才可进入成功收敛。
4. 所有路径均收敛调用显式Rows.Close，记录其返回错误，再检查Rows.Err；任一错误保留阶段Failed，不覆盖先前错误，不泄漏行值。只在单结果集检查、扫描/EOF和收敛均成功后标Complete。

database/sql可能在EOF自动Close；不要求底层Close恰好两次，也不要求Close后Rows仍可操作。若驱动实现了driver.RowsNextResultSet，database/sql会按HasNextResultSet处理EOF，允许调用者在显式Close前观察额外集；未来离线fake须真实实现该接口覆盖此路径。若驱动不实现多结果集接口，EOF后的自动Close与NextResultSet=false只表示接口未暴露后续集，**不是物理协议/服务器无后续结果集的证明**。本切片不补造这种证明，也不把这个接口条件升级为production完整性。

Close提前发生、ctx取消或扫描失败时，阶段已失败，不能用其后的NextResultSet=false恢复Complete。可观察性丢失即不再宣称完整排除额外集。对失败清理无需强行NextResultSet遍历所有后续结果集；Close即可，但失败不可逆。首集Err、切换Err、Close错误分别留有无敏感数据的诊断类别。

##3.两段内部生命周期：最小状态机与固定oracle

此状态机仅属于一个包内reader session，不是通用线程框架。session绑定创建它的ctx和同一*sql.Tx；方法不接收可替换的ctx/tx作为正常输入。调用者只能通过包内session方法驱动，未来生产调用点仍不在本切片内。测试需覆盖错配时可观察的包内守卫，不为测试新增生产注入接口。

状态：`Starting`（Begin/S0运行）、`Paused`（S0完整唯一active，等待scope准入）、`Reading`（一次关系读取进行中）、`Finished`（读及Commit调用成功，只有暂定观察）、`Rejected`（身份拒绝）、`Failed`、`Aborted`。后三者及Finished为终态。零值/缺失session不可用。

|前态及动作|固定内部结果/状态|从该动作开始允许的后续SQL边界|
|---|---|---|
|Starting：Begin或S0失败/身份歧义|Unavailable，Failed|不读S1，不Commit；已成功Begin则一次Rollback清理|
|Starting：零主体或唯一inactive|IdentityRejected，Rejected|不读S1，不Commit；一次Rollback清理|
|Starting：完整唯一active|转Paused，返回内部session|尚不读S1，不Commit；所有Rows已收敛关闭|
|Paused：唯一合法ReadRelations，原ctx未取消|先转Reading再开始S1；按继承合同读取|仅本次一次S1–S4b；全部成功才可调用一次Commit，nil后Finished|
|Paused：Abort|Aborted；无事实输出|Query=0、Commit=0，一次Rollback清理|
|Paused：ctx已取消后ReadRelations|Unavailable，Failed|Query=0、Commit=0；尝试一次Rollback清理；不另建ctx继续|
|Paused：ctx取消后Abort|Aborted（清理）|Query=0、Commit=0；一次Rollback清理，ErrTxDone可作为已结束清理诊断|
|Reading：查询/扫描/结果集/关闭或关联失败|Unavailable，Failed|失败被观察后不再发后续Query，Commit=0；一次Rollback清理|
|Reading：ctx取消已观察到|Unavailable，Failed|观察取消后后续Query=0、Commit=0；关闭当前Rows并清理，不替换ctx|
|Finished/Failed/Rejected/Aborted：再次ReadRelations|内部InvalidLifecycle，不返回旧观察，不改变原终态|新增Query=0、Commit=0、Rollback=0；不得重新开始读取|
|任一终态：Abort，包括重复Abort|幂等无新动作；保留原终态及原清理结果|新增Query=0、Commit=0、Rollback=0；不把Finished改成失败或“已回滚”|
|Paused：内部session/context/tx关联缺失或错配|Unavailable/InvalidLifecycle，Failed|Query=0、Commit=0；仅对自己拥有的原事务作一次Rollback，不触碰传入的陌生事务|
|Reading：重复/重入ReadRelations或并发Abort|不可调用前提，内部InvalidLifecycle；不得启动第二操作|重复动作新增Query=0、Commit=0；不对正在使用的Rows/事务并发清理；原合法调用仍拥有清理责任|

最后一行不是承诺并发调度/抢占：接口要求顺序、单所有者使用；实现只需最小状态守卫与一次清理记录，不新增worker、锁框架或并发事务编排。独立测试采用包内受控重入seam/顺序状态注入验证不会产生第二次SQL，不把数据竞争运行当受支持调用。Abort在Reading中不能作为异步取消协议；要取消由原ctx，原调用在观察取消后负责关闭/清理。

取消检查点：合法ReadRelations入口、每次下一阶段Query前、每轮Next/Scan处理后及Commit前。ctx.Err已非nil则进入Failed，后续Query/Commit均零。取消若发生在检查与调用的竞态间，该调用仍必须携带原ctx，不能承诺“自取消物理瞬间起零driver调用”；应记录实际已发起操作及它的失败，在观察到取消后禁止继续。不得用新context补读或Commit。Commit已发起后取消/返回错误属commit unavailable/unknown，不能倒称Commit调用数为零；已Finished后ctx再取消不倒改此前观察。

Commit只可在Reading、所有阶段收敛成功、ctx未取消时调用一次：nil→Finished且仍仅TentativeReadObservation；任一错误→Failed、无成功facts。Commit尝试后不再次Commit，不用Rollback结果确认结局；可作一次最佳努力Rollback清理，ErrTxDone只说明sql.Tx接口已结束，不证明服务器commit/rollback。Commit错误/未知均无可消费引用。

清理幂等指session最多一次显式Rollback尝试、每个Rows最多一次显式收敛Close（database/sql自动Close不计人为第二动作）；记录原错误和清理错误，不用第二次调用覆盖失败。ctx取消时database/sql自身可能已rollback，显式Rollback得到ErrTxDone不构成新业务操作，fake不得要求底层Rollback恰好一次。所有“零”指本表相应非法/终态动作不新增调用，不抹去第一次合法读取已经发生的查询。

##4.离线验收采用：15组必要映射

协调方已转述原QA有15组异常矩阵，但本次未取得其可取回文件路径/准确摘要，不能冒称已逐字读取或绑定原报告。以下是专项owner据原合同及本次两项退修**明确采用的15组最小映射**，供原QA随后独立冻结用例；其实际QA报告应由协调方另行绑定，不以本表取代独立设计。

所有reader全流程用例须穿过真实database/sql层与测试专用driver接口，捕获ConnBeginTx/QueryerContext、Rows/RowsNextResultSet、Tx Commit/Rollback；不接网络。仅直接Scan helper的测试只能补充字段单元覆盖，不能冒充事务/游标全流程。无需下载新依赖。

|组|必须覆盖的输入/注入|固定oracle|
|---|---|---|
|01事务选项/绑定|BeginTx失败；成功时RR/read-only选项；同session全部Query使用同Tx|失败无S0/Commit；成功仅证明选项/调用绑定，不证明服务器RR|
|02 S0基数|零/唯一inactive/唯一active/多active/active混合、坏ID/active/t0|按§3身份结果；多行不择一；失败/拒绝无S1/Commit|
|03 两段停止|Paused后不继续而Abort、重复Abort|无S1/Commit；最多一次显式清理，幂等|
|04 生命周期|完成/Abort/失败/拒绝后再次ReadRelations、Reading重入|InvalidLifecycle，新增Query/Commit=0；不重发旧观察|
|05关联错配|零值session、缺失/错误context或tx关联|失败无Query/Commit；仅清理自有原事务，不碰陌生事务|
|06取消|Paused取消后继续；各阶段前/迭代中/Commit前观察取消；Commit调用后取消另测|按§3检查点停止；取消观察后零后续Query/Commit，调用已发起不伪称零|
|07 SQL/参数|S0–S4b模板、所有域、无过滤/无去重原行|精确参数域，保留物理重复；失败不以grant早退成功|
|08 空域跳过|完整S1空；S3完整空；前置失败/非法role不算空|仅S2/S3证实空域可跳，S4/S4b仍读P|
|09 metadata|数量/顺序、未知类型、TIMESTAMP伪time.Time、允许类型|条件错误Unavailable；不cast/补时区，不宣称schema证明|
|10 原始字段|NULL/空串、int64与非法数字文本/浮点、文本拷贝、坏解码|无损状态；DecodeFailure不能被non-P例外掩盖|
|11 时间codec|NULL/有限/±infinity、t0非法、时区等价、微秒及fake亚微秒|继承原稿映射，保留精度，等值过期；codec离线测试单列，不冒充DB|
|12 Query/Scan/迭代错误|逐S0–S4b注入Query错误、Scan错误、Next decode失败及Rows.Err|该阶段Failed，后续Query/Commit=0，清理不改原失败|
|13 多结果集/尾部错误|首集EOF正常且HasNextResultSet=true；NextResultSet错误；单集false正常；首集Err与提前Close|额外集或切换错Failed；显式Close前检查；不扫描第二集；提前关闭不恢复Complete|
|14 Close/自动清理|Close失败；EOF自动Close错由Err暴露；ctx取消自动rollback、重复Abort|Failed且无后续Commit；不要求底层Close/Rollback重复；保留清理错误|
|15 提交/输出边界|Commit nil/错误/未知；读取中失败不Commit；成功观察缺证明标志|nil仍暂定；错误无成功facts；proof标志不自置true，不能产生可消费引用；新调用不得重用失败facts|

每组变体逐项断言，后续QA可补强，不得降标准。metadata及fake成功的证据层级保持原稿；不创造全栈门槛或production proof。所有结果均NOT_RUN，本V2不是15组已通过。

##5.逐项处理与交付边界

- QA问题1及reviewer同点：§2将NextResultSet及其Err放在调用者显式Close之前，区分database/sql自动关闭，明确接口未暴露不等于物理证明。
- QA问题2：§3固定两段状态、重复调用、取消、错配和清理幂等；以小状态守卫而非并发框架解决；明确零调用的时间边界。
- QA15组：§4给出可执行采用映射，要求driver穿过database/sql而非helper假覆盖；原QA准确报告仍待协调方绑定及独立冻结。
- reviewer保留项：metadata始终仅条件防错，不作为真实schema/可见性证明；不以reviewer限定建议宣布QA问题已独立关闭。

正式API/代码/fixture/READY均不动。C-API窄落版及非作者QA/reviewer必须绑定本V2准确bytes/hash后另行登记，旧结论不跨版本继承。本次未跑测试、build、runtime、DB、下载、监听、外部服务；未读.env/凭据，未碰共享dev，无commit/push/发布。隔离测试未执行、真实栈与写入未取证、生产未验收。
