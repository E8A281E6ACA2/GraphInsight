# GI070 V11真实identity预检失败/SQL来源/清场非作者复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，operator `ac55883b287504c82`，冻结artifact namespace/作者 `a984c685e81ea8ab8`，接管owner `graphinsight-0d`。只读，不重probe、不运行SQL，不改源或预期。

##准确证据

根 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/runtime-ready-v11/`。

|文件|bytes|SHA-256|
|---|---:|---|
|operator-execution-evidence/execution-result.json|962|8d7df05f60ce30c166a42c2df8b4e246ca9b344f6d14aaa7ddd76fd959a8b453|
|operator-execution-evidence/safe-result-summary.json|2333|8cad709b09105376284d38325c7ccb76a4d22a691600de9b071df9f82c9cc4a3|
|takeover-cleanup-evidence/result.json|1475|6d01a2171415c2e4c8814bf6e423568b5129b09f6ca7568fe21ce46f8cfa73d6|
|takeover-cleanup-evidence/actions.json|22533|50dcfc5c8a2853ce06da9f420b9c4373eca5833cef1a39c5f8f626d69895e84f|
|takeover-cleanup-evidence/setup-readonly.sql|900|07523516162080a5703639091bba3f3234b8de9c9f7047964b53246a7c336fa5|
|takeover-cleanup-evidence/actor-postfailure-identity.sql|184|7a8e412fbd405d4310afe612629da41e6bc5f0b5199deec4345a4a09a883fd17|

本次全部实算一致；safe summary引用的state/ledger/ACL/两个selfcheck五对象bytes/hash逐项匹配。SQL source sidecar分别绑定准确path/hash并注明postfailure，不冒当原Go probe输出。37个清理actions有argv/exit/安全stdout/stderr。

##结论

**ACCEPT_RECORDED_V11_IDENTITY_ABORT_AND_EXACT_CLEANUP；CIDR投影/纯IP谓词的不兼容已有强实证链，原suite仍FAIL/exit1。** 安全诊断真实工作不是业务预检通过；不预报后续GoV6修后PASS。

###原唯一suite事实

operator准确单次命令绑定新外部决定SHA `f02e5688a76a8c228b269d520bc24183dae2b2112710ca7a215c28498da48a7f`，exit1、无retry；state保留QUARANTINED_RETAINED，后3session NOT_RUN，actor/O业务通道未打开。safe ledger真实接纳GI070-DIAG-1 PG_IDENTITY/IDENTITY_MISMATCH、roleT、exit1、rejected_count0，证明新三字段边界及持久化路径有效，未输出原PG错误或秘密。该原诊断不含具体identity字段，不能仅凭枚举断言哪个字段错。

###事后独立SQL与根因边界

接管先归档固定SQL及hash再执行，改善V10缺stdin provenance的问题。setup-readonly.sql有ON_ERROR_STOP、BEGIN READ ONLY/COMMIT，固定三SELECT；第三条明确pg_stat_activity只看除自身client backend，并投影pid/user/db/state/是否xact，不是全库所有后台进程或所有历史事务。actions psql -f- exit0输出BEGIN/三JSON/COMMIT，当前目标v7/keyword、两seed sentinel及audit仅900，other_clients=[]。本次可依据准确SQL解释该时点client集合，但不能说整个事务史零写或补造O baseline前后digest。

事后T角色TCP SQL使用与GoV5相同六列表达式，BEGIN READ ONLY实际返回：gi070_fixture、gi070_actor、192.168.16.2/32、5432、16.16、on，exit0并COMMIT。这是**新的只读同角色诊断**，不是重跑network-probe、原probe原字节或其已执行成功的替代证据。

准确冻结GoV5 pgcheck SQL使用inet_server_addr()::text，而gi070CheckIdentity以net.ParseIP要求纯IP；/32 CIDR文本不被该API接受，故事后数据落入现有PG_IDENTITY拒绝谓词。其他返回身份字段在该查询中符合固定库/role/port/readOnly。由实际同表达式同角色输出+准确源码可确认此为本环境可触发的具体实现不兼容，足以派最小host(inet_server_addr()) SQL投影修订；仍不伪称原失败六列已被捕获，也不排除未记录原时点还有其他字段问题。无需升权或改白名单/角色来调通。

###精确清理

actions初始及每次破坏前inspect核准确完整P/T/O/N ID、run adbc04d903559fb0a835c83f及冻结author标签，新operator和旧namespace分别登记，不冒旧作者执行。safe top仅pid/comm；无业务actor进程证据与未开通道记录相符。

stop T→O→P均exit0，后各rm0；每ID后准确NoSuch及exact-ID listing0空，N删除前members={}、network rm0后notfound/IDls0空，本run卷ls0空。可接受这四准确任务资源已删除，不推广全宿主无资源。SQL观察在停P前完成；当前fixture预期字段一致不等全列哨兵比较，原失败保持。tmpfs随停止删除销毁，非全宿主秘密擦除声明。

##后续

GoV6应只修SQL host投影及IPv4/IPv6离线契约，保留严格纯IP/P归属/身份/只读/Commit门与成功wire；旧GoV5和失败证据保留，源码冻结后本review再核新hash及原QA结果。不得临时解析任意CIDR放宽目标、修改expected或重用旧APPROVEDretry。新精确组合/工程决定前无真实执行建议。

本次Read、python3 -I摘要/五引用/SQL与37actions窄核验exit0；reviewer测试0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实PG本次仅作者隔离初始化/只读诊断，CAS/锁/ACK业务NOT_RUN，Neo4j/Milvus/Go-Python服务未取证、生产未验收。

仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_V11_IDENTITY_ABORT_SQL_CLEANUP_REVIEW_20261122.md`。
