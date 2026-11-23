# GI070 单键 CAS V1+V2组合非作者复核

日期2026-11-22；实际 reviewer `a89cc828af8aa0212`，V2作者 `a123495c6a8d4ceb0`，协调 `graphinsight-0d`。本实例为原V1发现提出者，不换审绕发现，不替专项owner签字。

## 准确绑定与结论

仓库根绝对路径 `/home/yuanhuan/projects/GraphInsight/`。

- 原稿 `docs/system-redesign/prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md`：20701 bytes，SHA-256 `b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b`，沿前次准确读取，未改。
- 本次完整读取并实算 V2 `docs/system-redesign/prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md`：**34118 bytes**，SHA-256 **`847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79`**。
- 正式API历史基线75901 bytes，SHA-256 `fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df`；正式工单及fixture仍沿V1审查精确输入。本报告不声称已审查正在另行追加的API承载差异；待其实际交付后定点核验旧前缀及追加范围，不要求作者并发改旧正文。
- 当前源码研究HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`。新引入040 S09源码按下列独立摘要绑定，不当主目录旧文件已集成。

**结论：BOUNDED_CONTRACT_ACCEPTABLE_FOR_OFFLINE_AND_SYNTHETIC_PG_IMPLEMENTATION_INPUT。** 原R1/R2/R3均已在设计合同层得到明确响应，可关闭其“缺少规则”发现；实际实现、回归和部署证明仍未执行，不能关闭为实现PASS。Q1–Q3也已给单一选择，没有发现继续阻塞下述有界实现输入的具体矛盾。正式API承载、专项采用收据和逐单工程准入仍分别登记；此结论不是owner receipt、READY、公开guard生产接线或生产写门批准。

## 原发现复核

### R1 管理读旁路：设计级解决

V2 §9.1固定省略全部非权威管理集合中的目标项，合法行亦省略；COUNT/SELECT同谓词且分页前过滤，不让非法目标进入普通scanner；明确真实类别/retrieval、分页及可能别名，不虚构/retrieval/all。与§4独立加载/reset隔离组合，可避免getAll的Promise.all被目标坏行拖垮，其他键仍旧流程；NULL flag/描述探针不再经旧DTO输出。目标识别依实际store/PG等值语义，不能只靠URL字符串，是合理生产闭包边界。

实施必须检查同一ListConfigs被其他消费者调用的影响，但本合同只移除该目标键，不要求重写全配置列表；类别缺项不得回填keyword。COUNT与SELECT并发下普通分页快照一致性没有升级为新全局协议，本次不额外要求全列表RR事务。

### R2 trace来源：设计级解决

§9.2已选外来trace全部忽略、受控入口crypto/rand16bytes→32小写hex、私有context唯一来源，覆盖认证拒绝和别名，位置在通用Trace/日志之前；随机失败无时间fallback，零下游、503且省略trace。该新“trace生成先于mode”失败分支是已明确的基础设施入口条件，不应按旧拒绝顺序机械认作S0提前运行。成功/错误壳和audit同context，长度适配String(100)，不赋命令ID语义。

实施不可只在CAS handler中处理（旧全局Trace已可能回显）；需准确挂载包装/跳过旧middleware的测试。随机源可替身测试不证明生产ingress顺序，生产listener仍须实际证据。

### R3 会话代次：设计级解决，但必须消费真实040组合，不覆盖回旧主目录

§9.3明确发送时凭据快照+session generation+挂载代次+请求序号；token/主体变化、登出/跨tab及A→B→A失效，旧success/error/finally/401均不改新状态，先于共享拦截器副作用判代次。新会话清旧草稿/unknown不代表旧事务回滚，正确。

实际取回并读取040 S09 source-overlay：

|以`docs/system-redesign/prep08/gi040-offline-evidence-20261121/source-overlay/`为根|bytes|SHA-256|
|---|---:|---|
|manifest.json|3202|b1647ad68d5046122fc3da1236594877b5ffd60abc3d25c7ab06081b4fc22e41|
|files/frontend/src/services/adminService.ts|32959|be7dfaab565b59014301fb96cece3ce14c609962395e1c0f5e47f046b3332d48|
|files/frontend/src/services/adminSession.ts|2111|ab29a30bb3ed35112a918f209d1b96fdf28706d4ac081d3ac9fece4dd7b22357|
|files/frontend/src/utils/adminAuth.ts|3150|a4d2d0791608f0d9ba93b3681bb317c3410779710877fac798645c5b0c2426c1|

边界核对：修后service有requestEpochs/401代次检查；session有token+epoch+generation及finally隔离，adminAuth有epoch与storage订阅；getCurrentUser使用requireProfile，S09非空profile预期不可删。这是复用基础，不是现成满足全部070要求：service成功拦截器目前所有非GET都会clearAdminReadCache，请求拦截器会取发送时当前token；070新方法须冻结/检查其本地快照，并在共享副作用前失效旧结果，不能只在组件catch做判断。storage现有处理只比较当前token，A→B→A快速切换可能需要070兼容窄补丁/事件代次递增，V2已经明确允许并要求对应测试，非未决选择。

因此本次接受的是“准确040基础+必要兼容增量”合同，不是四文件现状已满足070、不默认此前14/14或11/11 PASS继承新组合。实现应叠加完整manifest依赖（含adminAuth/types/页面等实际消费文件）并重新绑定组合，不能只复制service/session两文件漏依赖。真实浏览器跨tab另取证，不阻塞可控事件离线实现。

## Q1–Q3、新S0及原子审计

- **Q1**：§4明确在飞禁本键编辑/刷新/丢弃，事件处理也检查；全页reset仅其他字段，独立草稿不被初始化/reload覆盖；显式丢弃只GET且不解除UNKNOWN。无须实现并发编辑revision替代方案，不再有清草稿歧义。
- **Q2**：§3明确专用窄DTO、nullable、运行时校验和GET-id/sent-value/expected+1关联；坏PUT成功回执一律未知，GET坏响应仅禁写；错误归一化先脱敏。正式挂载有可信非空trace，替身可选形状不等于生产可缺trace。共享service不应只做TS断言。
- **Q3**：§2给单Content-Type、JSON/UTF-8及允许charset唯一参数、重复参数在折叠前拒绝、非法UTF-8/媒体类型统一400，门关闭优先且不解析body。标准mime参数map会丢重复，不能单用map来兑现；合同已提醒，属于明确实现工作。
- **S0**：§5从实际配置guard/JWT/S0 reader映射提出确定配置专属表，重复Authorization、缺失/畸形/过期、0行/唯一inactive、多行/不可判定均有status/code/message/challenge及零后续边界。当前admin_jwt.go:61–124的签名/claim验证后过期优先级来源相符，不把旧LIMIT1/soft/通用授权当成新S0。新503 AUTHZ_POLICY_UNAVAILABLE差异明确待正式采用，不能伪称现状。完整授权仍需S0–S4b RR及明确COMMIT；拒绝审计未签边界保留。
- **audit恰一**：§9.4明确取得sql.Result并检查非nil/RowsAffected()==1；0/2/错误不COMMIT。与现有同tx INSERT结构相容；不需要新outbox/表。RowsAffected不证明触发器零额外事件，真实PG观察/部署闭包继续保留，未用离线替身替代原子性。

##可实施的有限切片及不放行范围

本节是reviewer对合同可实施性的判断，不代工程准入动作。

1. **离线输入/输出层**：严格JSON/媒体类型、raw行分类、安全DTO decoder、错误映射与trace随机源/context规则；不接真实身份/公开路由。
2. **无接线SQL adapter/目标writer护栏**：scripted database/sql证明取锁/条件UPDATE/RETURNING/audit恰一/Commit与UNKNOWN调用顺序；集合过滤COUNT/SELECT和混批全拒绝；不执行生产Client.New、不拿合成ALLOW当授权proof。
3. **040修后基础上的070前端离线增量**：单字段状态机、目标联动隔离、代次/凭据快照/旧401副作用控制；准确叠加manifest后重跑040旧预期与070新矩阵，不仅测试孤立reducer。
4. **独占合成PG的adapter测试**：准确schema/角色/资源/故障seam冻结后可独立验证真实锁、条件UPDATE、审计失败回滚和提交未知；测试注入主体/trace明确标记。无须先关闭所有历史生产writer或启动Neo4j/Milvus，但不能算正式HTTP fixture整体通过。环境runner目前另有独立REQUEST_CHANGES，参见环境审查，不能以本合同接受抹掉runner问题。

暂不放行：生产guard挂载／真实mode和JWT信任构造、实际scope/ingress、配置PG主库可见性/唯一性/权限/所有writer闭包、生产切流回滚、正式F-U01-03整体PASS。QA计划已经有对应分层和执行槽位，V2冻结后独立QA须确认实际预期，reviewer不改其期望。

协调方传达专项owner `afb7a73e169c886dc`已有限采用组合，另有唯一API追加作者；这里只记录交接，不伪称本次已经审完该owner产物或正在写的正式API追加。追加到达后核前75901 bytes原样、有限采用优先级/范围、未准入边界及准确hash，再决定正式承载层结论。

## 执行QA V2定点复核（本报告交付前补入）

完整读取并实算：`GI070_SINGLE_KEY_CAS_V2_QA_20261122.md`，9279 bytes / `b8ca05a026d229254c4589598decd2189d8b829186ae6bcbd74a1126f1dd804d`；`GI070_SINGLE_KEY_CAS_EXECUTION_QA_PLAN_V2_20261122.md`，14549 bytes / `2c05f1dca0196c0353325fda576a874c6cae4d43a7bcd271783e4bb2c33bbd3b`。两者绝对父目录均为 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/`。

本review的R1–R3判断来自前述独立合同/源码核对，不继承QA结论。计划V2已落实先前设计审查要求：锁前hook在Begin后且任何锁SQL前、独立observer、U01真实Commit后隐藏成功而非TCP断链、U02不发Commit且底层Rollback终态私有证明、先比较归档再删库、10秒/30秒有界join及缺seam仅阻相应用例。没有发现新的阻断性oracle冲突，**执行设计级接受，runner绑定仍待**；所定10秒是测试上界，不是产品SLA，超时按abort留证不现场放宽。

尤其计划第79行和QA第56/62行已明确旧PUT200经共享成功拦截器也不能清B缓存，补丁必须在clearAdminReadCache前，而非仅组件state守卫；与本报告独立读取S09 service:88–94一致。执行时应先为B填入可观测缓存，再放A旧PUT，检查B缓存与新请求/状态均不变；不能以缓存本来为空作为通过证据。此为既定“不改共享缓存”oracle的可观测展开，不改QA预期、不新增required case。旧401、A→B→A、同token重登和finally仍要分别测，不以一个success反例代表全矩阵。

## 执行事实

本次Read完整V2及040准确依赖、rg来源定位、wc/sha256sum/python3 -I摘要均只读；摘要命令exit0。未运行业务测试/构建/环境：隔离测试NOT_RUN/0项，真实PG/Neo4j/Milvus/Go/Python运行态均未取证，生产未验收。未读凭据/env、未启动服务/浏览器、未触碰共享dev、未联网安装、未commit/push。

唯一新写本记录 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_V2_REVIEW_20261122.md`；原V1报告保留，未修改V1/V2、QA预期、正式源或业务实现。
