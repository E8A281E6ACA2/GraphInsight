# GI-WO-070.01 离线 reader：独立 QA 定点复核与最小矩阵

日期：2026-11-21。独立 QA 实例：`ae63e2744f3ab6437`。
状态：`BOUNDED_READER_DESIGN_ACCEPTANCE_TESTS_NOT_RUN_NOT_ADMISSION`。

##1. 准确输入及结论

仓库根目录：`/home/yuanhuan/projects/GraphInsight/`。

|输入（相对仓库根）|bytes|SHA-256|
|---|---:|---|
|`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_20261121.md`|16534|`6809a8342474405412a7fea81b4c6c8e676356d996d72e45f39d743b96045011`|
|`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_V2_20261121.md`|13125|`ba0e104d2b96451f3de7c6a0bd118777e74bf234a8e5a7408f57d31084bdd474`|

本实例已实际读取上述准确版本，V2 bytes/hash核对一致。V2仅替换V1 §5结果集顺序和两段生命周期并展开验收映射；其余按准确V1继承。API消费基线按合同为 `c859a84125dcb966da061531aa453adbbb899158652f2d62656bdaaf5729375a`，不在本轮重新审查已接受纯分类核心/组合。本文独立形成自己的矩阵及结论，不以owner采用替代QA接受。

**有界设计接受建议：原QA两项发现已由V2给出确定、可离线验证的oracle；未发现新的必需owner语义阻塞。**仅针对无接线reader条件适配、recording-driver验收设计；不是READY、编码/运行授权、正式C-API落版接受或工程准入。C-API reader窄条款与独立review仍须各自登记。

##2. 原发现、修订及真实database/sql边界

###2.1结果集检查顺序

原QA发现：V1先显式Close再要求排除额外结果集，可能把已关闭当成无后续集合，oracle不完整。

V2 §2现固定：首集Next=false → Rows.Err → 在调用者显式Close前NextResultSet → 再查Err → Close及Err收敛，全部正常才能Complete。额外集合即使为空也失败，不扫描/拼接第二集；切换错、首集错、清理错均不恢复成功。

本次仅静态读取本机 `/home/yuanhuan/.local/go/src/database/sql/sql.go` 第3010–3131行：Next遇EOF时，仅在driver实现RowsNextResultSet且HasNextResultSet=true时保留Rows供切换；否则可自动Close。NextResultSet对closed Rows返回false；切换错误保留到Err。该实际实现与V2区分“调用者显式Close前检查”及“EOF自动Close”一致。测试必须让额外集合driver真实实现RowsNextResultSet，不能把直接Close后返回false当排除证明。无多结果接口时只证明database/sql接口未暴露额外集，不证明物理协议。

###2.2 生命周期及取消

原QA发现：重复ReadRelations、重复Abort、上下文错配及暂停取消后的继续没有确定结果。

V2 §3现明确Starting/Paused/Reading及Finished/Rejected/Failed/Aborted终态，终态再次读取为InvalidLifecycle且无新增Query/Commit/Rollback；Abort幂等；错配只清理自有事务；Reading重入不得启动第二操作，原合法调用继续拥有清理责任。测试使用顺序/受控重入seam，不将并发数据竞争当受支持输入，不要求新增并发框架。

暂停ctx已取消后继续：Unavailable/Failed，零Query/Commit并尝试一次显式清理。每阶段前、迭代处理后及Commit前观察取消后停止。检查与调用之间的竞态不承诺物理取消瞬间零driver调用，原ctx必须继续传递。Commit已发起后取消不倒称Commit次数为零。

静态读取同一stdlib文件第2199–2212行确认Tx.awaitDone会因ctx取消自动rollback；因此不要求底层Rollback恰好一次，显式Rollback可得到ErrTxDone。这与V2区分session显式一次尝试和stdlib自动清理相容。fake取消用受控通知/屏障，不靠sleep等待猜顺序；实际测试实现及执行尚未发生。

##3. 最小独立矩阵：15组，全部NOT_RUN

每项故障在适用的S0/S1/S2/S3/S4/S4b分别展开；正常控制输入、错误注入点、实际调用序列和禁止副作用必须分别记录。本矩阵保留原QA独立15组的关注面，不要求与owner §4组号相同；括号给出owner V2映射，防止被其重编号遗漏。

|组|独立输入/变体|确定oracle及禁止结果|
|---|---|---|
|01 SQL、参数与事务绑定（V2组01/07）|BeginTx失败；RR/read-only成功；subject含SQL标点；role/permission/code域乱序重复；所有阶段SQL及参数|Begin失败无S0/Commit；只绑定值不插值；键域升序去重、占位符连续准确；全部Query同Tx，不回退db.Query。记录选项仅证明调用，不证明服务器RR。|
|02 身份基数（02）|0、唯一inactive、唯一active、多active、active/inactive、全部inactive多行；同一物理主体仅返回一行对照|0/唯一inactive IdentityRejected；唯一合法active Paused；多物理行Unavailable，不选唯一active；拒绝/失败无S1/Commit。|
|03 身份坏值（02/09/11）|NULL/零/负/非法类型ID；NULL/字符串/数字active；NULL/无穷/非法t0；多行t0不一致|Unavailable，不建立可用U、不读S1；坏值不回显。S0零行无须生成t0。|
|04 scope暂停（03/06）|S0完成后Abort；不继续；取消后ReadRelations；取消后Abort；合法继续|暂停不读S1；Abort零Query/Commit；取消后继续Unavailable；合法继续仅同Tx进入一次Reading。无public scopePassed自证或header解析。|
|05 空域（08）|B完整空；E完整空；B非空但role非法/缺失；前序读取失败却返回空slice|仅B完整空可标S2/S3 EmptySkip并关联S1；S4/S4b始终验证P；非法/悬空/失败不算空，不依有效grant早退。|
|06 metadata（09）|列数/顺序错误、类型未知/缺失；INT2/4/8、BOOL、TEXT/VARCHAR、TIMESTAMPTZ对照；TIMESTAMP伪time.Time、domain/citext/bpchar|不允许类型Unavailable；不cast/补时区；ScanType不足以接受TIMESTAMP。metadata只是条件防错，不自证schema/visibility。|
|07 scanner（10）|int64/nil/数字串/浮点；文本NULL/空串/string/可变[]byte；坏编码/扫描失败；non-P字段解码失败|按V1严格域无损映射；[]byte拷贝后不受driver复用缓冲影响；NULL不变空串；非法类型/编码失败不能经non-P例外洗掉。|
|08 时间映射（09/11）|TIMESTAMPTZ有限/NULL/±infinity；任意日期文本/[]byte；TIMESTAMP time.Time；pgx codec离线变体|expiry NULL合法；无穷保留语义状态供核心按适用关系判；t0 NULL/无穷非法；任意日期文本不解析；TIMESTAMP拒绝。codec与recording-driver证据单列，不互相代替。|
|09 时间精度（11）|等于t0、异时区同瞬间、±1ns、微秒值、宽年份|不Round/Truncate精度，不经UnixNano窄化；等值过期。fake亚微秒值保持精度但不声称PG产生。实际部署typmod另取证，不阻塞本条件测试。|
|10逐阶段读取故障（12）|Query、Columns/ColumnTypes、Next非EOF、Scan、Err故障；后段故障前已取得G；原错误伴清理错误|阶段Failed，观察失败后无后续Query/Commit；保留原失败及清理类别，无坏值泄露，不继续凑齐facts。Next driver错误可通过Rows.Err呈现，不误算只覆盖Scan。|
|11 多结果集（13）|首集EOF且HasNextResultSet=true，第二集空/非空；NextResultSet错误；正常单集；首集Err/提前Close|额外集或切换错Failed，不扫描第二集、不发下一Query；检查在调用者显式Close前。单集自动Close允许，不据false自证协议；提前关闭/取消的失败不得恢复Complete。|
|12 Close与自动清理（14）|显式Close错误；EOF自动Close错误由Err暴露；ctx导致自动Close/rollback；原失败附清理错|任一可观察错误Failed，无后续Commit；最多一次显式Close/清理尝试，不要求底层Close两次或Rollback恰一次；ErrTxDone不等于服务器提交/回滚证明。|
|13目录及可达结构（07/08/12/15并继承V1）|缺P、S4坏code/重复ID或code、悬空role/permission、重复可达edge、S4b缺行/错ID/同code多ID；非P结构异常|不产生成功授权；已明确关联异常可fail closed停读，停止后不Commit。非P binding例外不豁免可达结构；保持纯核心既有规则，不重新设计分类。|
|14 提交及证明隔离（15）|完整fake读取Commit nil；Commit错误/未知/ErrTxDone；Commit前观察取消；发起后取消；未注入真实证明|nil最多Finished/TentativeReadObservation、commit_ack_observed；权威/可见性/物理/非空/exactBytes证明不自置true，直接核心仍INDETERMINATE。错误无成功facts、不重试Commit/补读/重放；测试内合成暂定ALLOW/DENY必须标synthetic，不建production proof发行器。|
|15 生命周期与恢复（04/05/06/15）|所有终态再ReadRelations；重复Abort；零值/缺失/错配session/context/tx；Reading受控重入/Abort；新调用恢复|终态再读InvalidLifecycle且不返回旧观察，新增Query/Commit/Rollback均零；终态Abort幂等保留原结果。错配无Query/Commit且仅清理自有原Tx；重入不启动第二操作/并发清理。失败后全新调用全量重读，不复用旧facts或换标签继续。|

###3.1 database/sql测试接入与观察层级

未来全流程测试通过真实database/sql + 测试专用driver，记录ConnBeginTx选项、QueryerContext/NamedValue、事务归属、Rows/RowsNextResultSet、Commit/Rollback。driver须明确单集/多集行为及metadata；取消测试区分session显式尝试与stdlib自动行为。只直接测试Scan helper不能替代全流程；Rows.Err是观测面，底层Next/Close注入与最终Err必须对应。

对无真实证明的正常输入，成功oracle只是完整的条件操作观察，不是生产授权。测试内注入synthetic证明可以组合验证既有核心暂定分类，但不得新增生产fillProofFlags、CompleteCommittedFacts或授权引用发行器。不要求真实PG/完整HTTP wire作为不消费这些能力的离线矩阵前置；也不以fake验证生产数据库隔离、可见性、实际列类型或COMMIT链。

##4. 实际行为与未执行边界

创建前确认本文不存在。此次仅新建本文；未修改owner V1/V2、正式API、纯核心、fixture、READY、收据或代码。没有编写测试、运行测试/应用/build/runtime/DB/服务，未下载依赖、读.env/凭据、启动监听或触碰共享dev，无commit/push。

实际操作为只读文档、bytes/hash及本机stdlib源码核对。一次定位命令同时搜索不存在的 `/usr/local/go/src/database/sql/sql.go` 返回exit2，存在的 `/home/yuanhuan/.local/go/src/database/sql/sql.go` 正常返回定位结果；随后Read精确段落。该路径探测问题不是测试失败。摘要/字节及目标不存在核对exit0。未运行Go工具或执行标准库代码。

15组全部NOT_RUN；隔离测试0次、无数据库或外部服务替身执行，真实PG/Neo4j/Milvus/Go/Python运行与写入未取证，生产未验收。未来实现/合同改变后按准确版本影响复核，本有界设计建议不自动继承或升级为实施准入。
