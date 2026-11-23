# GI070 单键CAS 执行QA计划 V2

版本 `GI070-EXECUTION-QA-PLAN-20261122-V2`；实际QA作者 `ae23cf539a777bbe9`，非业务作者。状态 `DESIGN_FROZEN_TO_CONTRACT_V2 / RUNNER_BINDING_PENDING / NOT_RUN`。设计预期冻结不等于runner准入或测试PASS。

##1. 不可变输入及有限优先级

根 `/home/yuanhuan/projects/GraphInsight/`。本计划绑定下列实算bytes/SHA-256，HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`仅来源锚：

| prep08文件（除标明外均在docs/system-redesign/prep08） | bytes | SHA-256 |
|---|---:|---|
| GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md |20701|b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b|
| GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md |34118|847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79|
| GI070_SINGLE_KEY_CAS_EXECUTION_QA_PLAN_20261122.md |18524|62b40f83fc3fc0980a4824b35530dfd7b7e51a07de3639abbed7434d426b4dbf|
| GI070_SINGLE_KEY_CAS_QA_PLAN_REVIEW_20261122.md |6885|41fa7310fd6882def0704f7d7d226e2638c70d42f3ffbae59fff48108ff1ee8f|
| ../requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json |105610|5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc|
| ../requirements-release/FORMAL_REQUIREMENTS.md |13561|1ec7014f21ec3ede0083e8fef31061a79938dee3bace66524c50d87a7235a7e1|
| ../FAILURE_FIXTURES.json |477326|554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e|

本V2是绑定DRAFT1的执行细化：DRAFT1 L0–L3分层、P01–P11/U01–U03/H01–H08/C01–C10矩阵、合成C/S及全部负断言保留；下述明确细化/替换对应留槽。旧原件不覆盖。组合合同V2优先级仅按其§1；不修改正式required case。唯一正式required仍F-U01-03；本计划局部编号不是新增required。

##2. 层级与执行前最低绑定

L0无PG解析/脚本驱动、L1独占真实PG直调CAS adapter、L2实际HTTP handler+真实PG正式fixture候选、L3无浏览器UI/service替身分别登记。L1不证明HTTP/真实认证，不得判正式F-U01-03整体PASS；L2使用替身guard或测试服务器时，需先签PORT资格，否则只报HTTP+PG补充。生产writer/ingress闭包不是合成PG adapter统一前置；合成角色/地址/数据/进程须独占，无共享dev可达。无需无关Neo4j/Milvus/模型服务。

执行前runner manifest必须填实：实现head/base/测试SHA、完整组合源码hash、实际命令、runner/测试文件hash、PG镜像digest、真实DDL来源、隔离地址/资源标签、测试hook源码路径+行号/hash、driver包装源码路径/hash、责任实例及回收方式。不存在实现时不能臆造源码锚；任一消费该seam的用例在manifest未提供前保持BLOCKED_RUNNER_BINDING，不“先跑再补证”。开发资源常设授权不替代合同/工程准入。

共享前端必须从S09 overlay起步：service32959 bytes SHA `be7dfaab565b59014301fb96cece3ce14c609962395e1c0f5e47f046b3332d48`，manifest SHA `b1647ad68d5046122fc3da1236594877b5ffd60abc3d25c7ab06081b4fc22e41`。独立worktree组合后重新hash；不能从旧主目录覆盖修后service/session；重跑原040 session/错误/S09 data:null预期，不继承旧PASS。

##3.资源、测试数据与有界终止

继承DRAFT1 C=id101/retrieval/mode/keyword/v7/flags=false，A=7/hybrid、B=8/vector，独立无业务数据PG；非目标S及旧audit合成哨兵摘要在执行前归档。真实schema不为NULL/重复反例放松；不合法schema可表达输入在L0，或独立降级schema关门用例明确标注，不充正常PG证明。

本计划固定runner等待上界（只约束测试，不新增产品SLA）：barrier双arrival每轮10秒；获放行actor的完成/COMMIT观测10秒；取消后每actor join10秒，总join上界30秒；任一超时abort，不自动重跑。实际若需变更，先版本化计划/runner并review，不能现场调大等待把失败藏掉。PG锁/statement超时由runner以合成连接局部配置登记且必须小于actor完成上界，不能改共享PG配置。超时分类依COMMIT是否已经尝试，不一律UNKNOWN。

责任：执行QA实例负责判定/证据归档；环境runner具名实例负责实际资源创建、取消、backend终止及删除。执行manifest缺责任ID、精确清理标签/路径或终止权限证明即不得启动该用例。

最终化严格顺序：停止生产者/失效epoch→取消调用并join全部actors→无法join则物理隔离且保留整个资源、不删不复用→确认停止后，在库仍存在且可读时由observer比较非目标与旧audit哨兵、归档摘要和新增对象集合→完成证据清单→最后删除独占资源→确认资源不存在。abort同流程；无法比对必须记录未检查原因且不得判PASS。删除库后不能声称又比较了库内摘要。

##4. 双顺序、锁屏障与独立持久oracle

P03/P04的hook固定语义：**BeginTx READ COMMITTED成功之后、对目标发出任何SELECT FOR UPDATE或条件UPDATE之前**发arrival并停住。不能把锁后hook当锁前。actor A/B均到达后先放一方；胜者必须完成唯一COMMIT且收到明确ACK，observer已验证持久v8/胜者value+actor/成功audit，再放败者。第二轮在前轮actors终止后使用全新C/audit复位，交换先后。败者409及再次stale=7均零覆盖/零success audit；旧{value}经实际HTTP400。

事件来源逐条标注：arrival/release来自测试hook；Begin/锁SQL/UPDATE/audit/Commit调用次序来自recording driver；真实事务/持久值/audit由独立PG observer；HTTP原始status/envelope来自实际handler捕获；不由同一adapter返回值重造“实际HTTP”。COMMIT ACK来自真实driver调用返回，不是handler200替代。事件带run_id/actor/连接backend PID/序号，run_id仅测试元数据不新增业务命令协议。

P05若执行真实等锁补充，映射A/B backend PID到准确连接；observer使用pg_stat_activity/pg_locks/pg_blocking_pids等实际可用视图证明确切B被A阻塞，记录查询与最小权限。权限/映射不足则P05 NOT_RUN，不影响满足资格的P03/P04；不得靠sleep或“请求仍未返回”断言锁等待。

每轮最终持久oracle：C恰一行、id101、version8、胜者value/actor，其他元数据变化仅合同四字段；恰一新success audit，resource_id="101"、action update/resource config/status success、user_id=operator_id胜者、tenant/IP/UA NULL、trace同胜者响应、details严格键和7→8，不含value/description。失败可能有拒绝审计，按另签策略观察不要求一律0，绝不混作成功。

P09真实audit INSERT故障须独立库故障触发器或明确专用权限seam，记录测试DDL副作用；事务回滚后observer仍C=v7/audit无新success。P10补全Exec error/nil result/RowsAffected0、2、error均L0零Commit+Rollback；RowsAffected1才进入Commit。真实PG验证持久结果，不用RowsAffected单独冒充物理闭包。

##5. U01/U02 ACK边界冻结

### U01：真实PG提交成功，但adapter没有确认

在测试专用driver/Tx.Commit包装边界：record COMMIT_ATTEMPT→实际调用真实底层Commit→底层明确成功后仅向测试控制器记录PRIVATE_COMMIT_CONFIRMED→向待测adapter返回合成transport错误（不返回真实成功）。确认observer已见v8及一audit；adapter/UI仍UNKNOWN，无重放。该私有成功事实不进业务错误对象/决策接口。若包装无法可靠隐藏底层成功，阻塞此行，不能仅在200之后改UI错误。

准确报告用语：“真实PG提交成功后受控隐藏ACK”，**不是TCP网络断链实验**。只用脚本返回错误未真实Commit是L0，不是U01真实PG取证。共享生产driver不加故障开关。

### U02：真实未提交终态，但adapter无法证明

同一Commit包装拦截发起，记录COMMIT_ATTEMPT，但**不将COMMIT SQL发给PG**；调用底层Rollback完成且由控制器确认该原事务已终止，再向adapter返回同类不确定transport错误。必要时专用连接关闭/backend终止作为补强，登记实际driver保证与事件；底层rollback/终止的私有确定事实绝不暴露给adapter。observer在确认终态后验证C=v7且无success audit。

仅observer暂时见旧值不足以证明U02：必须同时有“不发COMMIT+原事务终止”的可靠driver生命周期证据；不能用pg_stat_activity一时idle或后续普通Rollback清理替代。若拿不到底层事务终态，报告仅“当时未见提交”，U02不通过/NOT_RUN，不擅断真实未提交。

U01/U02都保持业务UNKNOWN。U03仅V2明确支持的权威未提交证明才归确定失败；未列证据种类不发明新协议。deferred cleanup不能倒改Commit结局。U01/U02钩子/driver位置、其私有事件与业务可见信息在执行前必须经非作者review确认；本计划不宣称已存在seam。

##6. Q1–Q3具体冻结（替换DRAFT1对应留槽）

- **Q1/C02/C06**：全页reset只改其他字段、文案明确检索模式独立保存；PUT悬停时程序触发本键选择/保存/刷新/丢弃均被handler挡住，PUT始终1、GET0，草稿/基线不变。其他字段reset/save/test/reload可运行且对本键无操作。释放200清该次草稿/基线；409/确定失败保草稿废旧基线；UNKNOWN保草稿/提示废旧基线。非在飞丢弃要确认且仅GET，UNKNOWN文案保留不归因；失败不回填keyword/default。
- **Q2/H08**：基线id101/v7，sent hybrid。唯一合法PUT成功应HTTP/code200、message更新成功、完整字段合法、id101/value hybrid/version8、trace与头一致，updated_at合法RFC3339或null、updated_by省略或正安全整数；可信当前actor可得时再比actor7。独立反例id102、keyword、v7/v9、flags true、updated_by:null、额外description、非法时间、缺/字符串code、错message、trace不一致各UNKNOWN。GET同样坏DTO只读失败/禁写，不造写UNKNOWN。成功也必须下一轮GET，不直接复用回执。
- **Q3/H03**：接受一个field的application/json（媒体类型大小写不敏感）、无参数或唯一charset=utf-8（名字/值大小写不敏感，合法quoted同样可）；拒绝缺/空、重复field、comma合并、text/plain、suffix JSON、非utf8、未知/重复参数、无效UTF8，400 INVALID_BODY/message请求体错误，查询/锁/写/audit0。合法媒体类型仍须原严格JSON；关闭门先503且body读取次数0。需要测试重复同值参数，不让map折叠掩盖。

##7. R1–R3及S0/trace具体冻结

**R1/H06/C10**：合法及非法目标均从集合固定省略。分页filter仅命中目标时items=[]/total0；target位于页首/尾/跨页时COUNT与SELECT都先排除且total准确；类别无mode。目标NULL/非法flag和值/description探针不得进入普通scanner或响应/日志，其他类别正常、getAll不因目标坏行失败。独立单项GET仍按行分类503，绝不用类别缺项填keyword/v1。

**R2/H07**：可控随机源固定16bytes→预先独立计算32小写hex，测试每请求调用一次；外来空/长/重复/凭据状trace均被丢弃，认证失败也不回显。转换必须先于通用Trace/日志/mode/S0，后改请求头不能改私有context、envelope/audit。随机失败先503 ADMIN_STORE_UNAVAILABLE/message配置数据服务不可用、无trace头/字段、JWT/S0/配置0，不启用时间fallback；已生成时401/403/400/404/409/503与成功均同context trace。日志探针计数0。

**R3/C08/C09**：A请求悬停，切B取得GET并编辑或发B PUT；释放A GET/PUT200、400、409、UNKNOWN、401、网络error、finally全部不得改B状态/dirty/saving/session/**共享缓存**。A→B→A旧代次仍无效；同token重登录也无复活；卸载旧回调无更新。旧401在共享拦截器清session之前守卫，不能组件catch补救。当前S09成功拦截器非GET会clearAdminReadCache，后续实现需加入新规则的最小兼容保护并回归040原用例，不能称overlay原样已满足。跨tab仅离线事件模拟，不声称真实浏览器顺序。

**S0新增矩阵**（身份端口替身只证明mapping，非生产JWT/可见性）：

| 输入 | 精确结果/计数 |
|---|---|
| mode不可证，即使token/scope坏 |503 AUTHZ_POLICY_UNAVAILABLE/授权策略不可用，JWT/S0/配置0；受控trace仍有，随机失败例外更早 |
| 缺/空Authorization、错误scheme、Bearer无token |401 UNAUTHORIZED/缺少认证凭证，JWT/S0/授权/配置0 |
| 重复Authorization实例（含同值）、合并多凭据 |401 INVALID_TOKEN/Token 已过期或无效，验证前拒绝不择一 |
| Bearer x、坏签名+过期、非法sub/exp |401 INVALID_TOKEN/同消息，S0/配置0 |
|其它验证全合法，exp等于或早于固定now |401 TOKEN_EXPIRED/同消息，S0/配置0 |
| S0完整零行或唯一合法ID且inactive |401 INVALID_TOKEN/同消息，S1–S4b/配置0 |
| S0>=2（全inactive/混合/全active）、坏ID/NULL active、读取中断/EOF不完整/存储缺失 |503 AUTHZ_POLICY_UNAVAILABLE/授权策略不可用，scope/授权/配置0 |
| 多S0+坏scope；唯一active+坏scope |前者503 policy不可用；后者400 INVALID_SCOPE（精确scope消息按既有组合合同），配置0 |
|唯一active/scope合法，完整无grant；RR结束/COMMIT不明 |403 PERMISSION_DENIED；后者503 AUTHZ_POLICY_UNAVAILABLE，均配置0 |

401均WWW-Authenticate: Bearer，503不带challenge；全部no-store，data仅error_code；响应trace受R2控制。过期优先级以实际验证器顺序独立核对，合成secret仅测试生成不入报告。坏Authorization多个实例的计数捕获必须在合并前。

##8.证据准入与当前状态

每行记录DRAFT1规定的合同/fixture/hash、实际测试SHA/命令/exit、环境/schema/数据版本、actual/expected、事件来源、资源副作用/哨兵摘要、最终化结果、未覆盖边界及实例责任。PASS须独立observer和实际HTTP证据，不能由实现返回值自行重建oracle。runner未绑定只阻塞消费该seam的行，不阻塞无关L0准备；不新增required IDs。

本版本所有业务矩阵 **NOT_RUN**。真实PG锁/审计/ACK、Go/Python运行态、Neo4j/Milvus及浏览器均未取证，写入零；无构建/TS检查。当前仅Read/标准库输入hash与manifest解析，无服务/数据库启动、凭据/.env读取、外网安装、共享dev、commit/push。只新写计划V2及V2 QA记录，旧计划/报告保持。计划V2须非作者review；静态合同接受和设计冻结均不等于生产签收或正式F-U01-03通过。
