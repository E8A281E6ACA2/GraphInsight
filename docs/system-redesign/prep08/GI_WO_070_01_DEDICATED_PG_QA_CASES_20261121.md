# GI-WO-070.01 专用 PG：独立 QA 最小 case 清单

2026-11-21。独立 QA 实例：`ae63e2744f3ab6437`。
状态：`FROZEN_QA_CASE_DESIGN_NOT_RUN_NOT_EXECUTION_OR_ENGINEERING_ADMISSION`。

## 准确对象与边界

仓库根：`/home/yuanhuan/projects/GraphInsight/`。

- owner计划：`docs/system-redesign/prep08/GI_WO_070_01_DEDICATED_PG_EVIDENCE_PLAN_20261121.md`，18209 bytes，SHA-256 `c9d06ff465f2a59089f818acd4c3e3842e274defa10660b2786eb9f72fec634d`。本实例已实际读取并核对该准确版本，给限定计划接受；协调方转交原reviewer同样限定接受，不等于实际case通过或执行授权由QA签发。
- reader：`docs/system-redesign/prep08/gi070-offline-reader-evidence-20261121/author-fixed/config_offline_reader.go`，17689 bytes，SHA-256 `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`。
- 核心保持原样：SHA-256 `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`。

本文只冻结本实例已给出的15组最小真实变体及证据判据，不新增产品合同或改预期。环境实例 `aa04dac6225e6cbb4`负责资源准备；实际独立QA须由本实例按此清单读取原始证据并执行获准测试，环境执行者自测不替代独立QA。harness及资源manifest尚待交接，本次不运行或编写测试资产、不启动PG。用户允许的一次性本机专用PG范围不扩大为共享dev、下载、生产部署或proof发行。

##15组最小变体与 oracle（全部 NOT_RUN）

|ID|最小真实输入/操作|准确 oracle 与必要证据|
|---|---|---|
|PG01|正常catalog/角色核对；NULL归属、重复PK、重复edge、孤儿引用四类独立试写|正常fixture整数NOT NULL/PK/FK/edge unique实际有效且validated，角色/关系/列OID及权限可追溯；四类试写分别由真实约束拒绝并rollback。失败事务不继续reader；仅证明本fixture。|
|PG02|read路径存在；write目录唯一存在但无write边|均最多获得TentativeReadObservation及Commit接口ack；实际数据分别有/无P路径。直接核心始终INDETERMINATE，不能把观察当授权ALLOW/DENY或填proof。|
|PG03|零主体、唯一inactive、唯一active、两物理行跨username/email匹配同subject|前二IdentityRejected，唯一合法active暂停后可继续，两匹配Unavailable且不择一；拒绝/失败无S1/Commit。跨标识匹配可在两列各自unique仍有效时构造。|
|PG04|完整无B；有B/R但E空；独立缺P fixture|前二仍查S4/S4b目标P，只有完整无B才跳S2/S3；缺PUnavailable，不当DENY。保存精确SQL/参数/阶段调用序列。|
|PG05|NULL、有限/偏移时区等价、timestamptz p=0/3/6、±infinity、timestamp无时区|保存catalog类型/typmod、driver metadata和值及reader状态；有限瞬间与实际返回精度保持。P路径无穷拒绝；TIMESTAMP metadata拒绝；NULL不变零值。按实际入库值而非输入文本猜舍入。|
|PG06|合法global/tenant/project/kb；nullable UNIQUE允许的NULL重复及NULL/空串逻辑等价重复|正常局部仅非grant观察；P相关逻辑重复Unavailable。记录真实unique允许这些物理行的事实，不声称unique保证合同逻辑唯一。|
|PG07|独立去FK/PK/edge unique/目录unique，造悬空、重复物理ID、重复可达edge、同code多ID|各按已接受reader检查Unavailable；实际unsafe DDL差异完整，正常fixture不被削弱。关联FK依赖按下文闭包处理。|
|PG08|合法non-P边；仅non-P role binding逻辑重复；重复non-P edge|前二可读观察且不误杀binding例外；重复可达edge仍Unavailable。P及全部可达code目录闭包完整，不用标签猜非目标。|
|PG09|独立去归属NOT NULL，实际NULL行被精确WHERE漏掉|owner原始行确认NULL存在，reader等值读取可能漏行；catalog标unsafe。即使有正常Commit观察，proof仍false，直接核心INDETERMINATE。不要求reader感知隐藏行。|
|PG10|RLS隐藏B102；独立撤SELECT权限|前者owner与reader同谓词对照证明严格子集，保留policy/角色/RLS状态；可读观察不证明完整。后者Query失败Unavailable且无后续Commit。reader非owner、无BYPASSRLS及owner成员资格。|
|PG11|A完成S0暂停；B删edge成功提交；A继续；全新C读取|A见旧edge，C见删除后完整空E；同PID/Tx关联、S0已完成、B成功提交、A继续及C新事务顺序均留事件证据。无可靠同连接关联则证据不足，不用HTTP顺序/旁路SHOW代替。|
|PG12|独立相同BeginTx选项的SHOW探针并尝试UPDATE|真实RR/read-only及UPDATE被拒绝，独立rollback；明确这是独立探针，不伪造reader内部额外SQL。reader调用记录另证其选项及同Tx绑定。|
|PG13|Paused取消、终态重复readRelations、重复Abort|取消被观察后不发S1/Commit；终态动作零新增Query/Commit，Abort幂等。区分session显式清理与stdlib自动rollback，不要求底层清理两次。|
|PG14|writer持目标表ACCESS EXCLUSIVE锁；确认本测试reader S1确在等锁后取消原ctx；解锁后新session恢复|以pg_stat_activity/pg_locks及本测试PID关联确认阻塞后再取消，不sleep猜时点。Unavailable，无后续Query/Commit；记录有界等待/取消截止、锁事务释放及actor收敛。新session重新全量读可恢复。|
|PG15|正常Commit；提交前已观察取消；真实Commit错误/未知可达性|nil只记接口ack，前置取消无Commit。只有可靠同步seam证明确已进入Commit，才可记录真实Commit错误/未知；无seam则对应子项BLOCKED/NOT_RUN，不把query失败改名Commit失败，不造真实未知PASS。只读未知仍Unavailable，不是配置UNKNOWN_COMMIT。|

## 执行前局部条件与证据纪律

1. **独立资源**：固定既存镜像、禁止pull；唯一容器/volume/DB/角色/绝对run路径、loopback独占端口、生成凭据私有保存及cleanup owner须在环境manifest明确。拒绝默认DSN/共享passfile/service/env回退，不输出密码/DSN。不操作现有共享PG。
2. **unsafe FK闭包**：造重复role/permission等ID时PK可能被FK依赖；不能盲目DROP PK CASCADE。仅在独立expected-unsafe fixture按反例所需精确移除依赖，归档全部实际差异，保留其余约束；不把DDL故意异常算正常schema失效。
3. **角色及对象定位**：核PUBLIC/schema权限、继承成员、reader非owner/NOBYPASSRLS及受控search_path实际解析OID。writer独立连接；reader无DDL/任意backend终止权限。取消/终止只限run与PID双确认目标。
4. **同PID/Tx事件**：冻结透明包装/固定连接关联方案及源码摘要。MaxOpenConns=1本身不是同Tx证明；旁路pool连接SHOW不冒称reader事务属性。包装只记录/同步，不改SQL/参数/事务语义。S0结束、B提交、A继续、C新事务需有确定事件顺序。
5. **PG14截止与清理**：冻结锁持有、等待确认、取消收敛的有界截止；超时保持失败/未取证，先释放本测试锁、停止actor后清理，不停别人的服务或广域prune。无法确认停止则保留并登记本次资源，不破坏性释放。
6. **PG15独立边界**：无可靠Commit seam只阻塞对应故障子项，不阻塞无关case；正常Commit不证明真实可信COMMIT链。不得通过修改reader添加production proof或任意故障入口来凑取证。
7. **准确执行记录**：绑定本清单/计划、reader/核心/harness摘要、PG/Go/pgx版本、资源及fixture版本、脱敏SQL/参数、catalog、命令/exit及逐变体PASS/FAIL/BLOCKED/NOT_RUN。区分driver操作、PG物理证据、独立探针、writer事件及既有离线fake证据，失败不改预期。

## 未可测项与本次实际动作

真实PG不能稳定注入的Scan/Close/多结果集尾错、非法driver类型继续仅用既有离线证据，不拿连通/健康替代。expiry=t0精确边界保留已接受核心oracle；不sleep造相等，不改reader查询或向只读事务写入t0。可另作同语句时钟探针，但不冒称reader binding取证。

不证明生产schema/分区/RLS/数据质量、跨部署writer closure、可信proof发行、配置路由/CAS/审计/wire、Go/Python全栈、生产授权闭环或全环境兼容；成功也不代表正式070完成、READY或CLOSED。

创建前确认本文不存在。本次只将既有QA判据固化为新文件，未启动PG/服务、编写或运行测试/DDL/build、访问DB/网络、读.env/凭据、修改源/READY或旧证据；无commit/push、共享dev操作。15组全部未执行，真实PG本轮未取证，生产未验收。后续环境harness到齐后独立QA按准确版本实际验证，不由环境执行者自测或owner采用替代。
