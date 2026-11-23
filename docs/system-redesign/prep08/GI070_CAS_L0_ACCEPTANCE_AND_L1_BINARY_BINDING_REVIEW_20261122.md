# GI070 L0本地接受忠实性及L1固定binary提案非作者复核

2026-11-22；实际reviewer `a89cc828af8aa0212`，L0接受记录作者/协调 `graphinsight-0d`，L1提案作者 `a901819fbf4349c6a`。两个范围分别判定，只读不改，不运行环境，不代QA/工程激活。

##A. L0本地接受记录

准确文件 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_L0_BOUNDED_ACCEPTANCE_20261122.md`，**3674 bytes / `34a1edc0f7b670bfbfb38003ec2b80833f2f2d6bf2899df8b17564774c539fc1`**，本次Read及实算。

**结论：ACCEPT_FAITHFUL_BOUNDED_LOCAL_ACCEPTANCE_RECORD。** 两生产源hash、四文件归档/source-v2.patch唯一可用、作者45含父事件及目标race、独立98+19=117合并叶、124含父记录、字段计数修订与原失败保留，均与本实例实际代码/QA证据及补证审查一致。明确NOT_INTEGRATED、无真实PG/HTTP/UI/生产证明、未改整单HOLD或required fixture；未把作者原包编译换称独立完整树QA。未发现协调方将自身接受记录伪装独立review或扩大范围。本记录对“异常/零额外写”的描述须始终理解为离线driver观察，不是生产零写证明，后文已有该边界。

本review仅核忠实性，不再执行测试，不自动批准合并/commit/push。应用补丁后仍按实际完整树/base核验；本地有界接受并非原包集成PASS。

##B. L1固定binary提案准确绑定

原提案保持在受隔离worktree，直接读取，无跨界复制要求：

`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-binary-binding-20261122/GI070_CAS_L1_BINARY_BINDING_PROPOSAL_20261122.md`

**10704 bytes / `fc8e8298749e1a3956dcd6d974dcdea8b2b51d60c50a67748fd32ba8857527cc`**。

消费已接受生命周期V218075 bytes / `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`及短补充6997 bytes / `7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b`；原提案第7行“补充待review”是成文时状态，本实例已另交短补充接受，不需要为此重写原件或继承尚未执行结果。

**结论：ACCEPT_FIXED_TEST_BINARY_IMPLEMENTATION_INPUT。** 足够作为单次固定test binary、test-only driver/observer及精确fixture实现输入；无需不存在源码行号/DDL脚本提前签，也不要求新Go镜像或平台。尚须独立QA期望及协调方单独实施准入，不直接允许真实PG业务运行。真实执行前准确DDL/grant/binary/driver/controller/manifest/seam与资源证据另核，不以此候选伪READY。

###TestMain/构建可执行性

实际核原worktree `go-backend/internal/adminstore/qa_traces_test.go`，SHA `2e4834165d45b98e50b8bfacb1818a29f9b3c5fe915beb20e3376b74ee09bf3e`，297–299行为TestMain仅os.Exit(m.Run())；rg包内唯一其他init锚为jobs_test.go的内存driver注册。首参数严格分派到固定self-check/actor-driver/observer/network-probe并直接Exit可保留普通m.Run路径，避免testing输出污染JSON协议。实施必须认识所有包init仍先于TestMain运行，不能用分派声称绕过init；当前所见注册driver无网络，不需另造可执行包。未知fixture子命令应fail closed，不退回任意testing flag/SQL执行；普通测试调用仍保留原行为并独立回归。

CGO0/offline/readonly/独立cache、固定包go test -c、ELF/static/hash及容器无秘密self-check与已接受镜像方案相容。实际依赖/镜像兼容留准确产物绑定，不假设编译成功等于PG执行成功。

###锁前driver与ACK

每actor固定专属连接，预Begin获取同连接backend PID；Begin后测试层SET LOCAL timeout，锁前SELECT包装屏障，未release不转发SQL，cancel不锁目标，能实现P03/P04。测试配置调用与adapter调用分开标来源，不能伪装production hook。cached pgx stdlib路径需在实现完整转发Conn/Tx/result/rows/cancel语义，unsupported path fail closed，不可丢结果集/Close错误；具体源码交付再审。

正常Commit/U01真实成功后私有确认及对adapter返回不确定错误、U02不发Commit而实际Rollback明确成功，知识边界与原QA一致。Rollback失败不生成终态，abort/retain；defer不能倒改UNKNOWN。真实同连接事务终结的记录需源码+事件核验，不从旧值观察自证。无需新增命令ID/ledger/生产proof。

###O观察及证据

O独立容器/角色/PG连接，stage先胜者真实Commit及固定只读查询/结束事务，再release败者，仍在原10秒窗；final先join/终态/未决create关闭。固定完整基数、audit安全逐字段证据和哨兵/object集合，规范化NULL/时间/排序+digest，读取/Close/Commit失败不complete，避免T输出或自称PASS替代持久事实。

提案第31行的O initial baseline可作为O启动时固定只读初始化阶段，在业务actor release前完成，不开放新任意control op；实现manifest须区分initial/stage/final允许SQL与事件stage，不能违反补充限定的运行期op。此为固定observer实现映射，不要求新合同轮次。U01/U02真实状态与adapter可见结果分别比较，graph_hybrid若不在当前value_tag允许集合则不静默加入。

###DDL/最小ACL

从既有models及迁移来源提取合成投影而非运行app init/dedup，保留消费字段int4/FK/unique/nullability/default/sequence，正常schema不为反例放松，方向正确。当前没有最终DDL可声称已审；实现交付SQL/hash及catalog实际核验是自然产物门，不是新的生产迁移项目。

actor只CONNECT/USAGE、配置所需SELECT及四列UPDATE、审计精确列INSERT和实际ID sequence USAGE，不给config INSERT/DELETE/audit UPDATE/DDL/owner。PG SELECT FOR UPDATE所需列UPDATE及RETURNING SELECT纳入，用户FK不需要给actor额外admin_users SELECT；完整默认/序列行为仍按实际DDL验证。observer只读、P05统计另批/可NOT_RUN、owner才可核身份终止backend，符合合成L1最小权限。column grants不冒充生产行级writer闭包。

##实现交接限制

固定test-only新增与TestMain最小分派可按单独准入实施；L0两生产源继续冻结，若确需改源先说明影响，不能默认为L1测试实现授权生产重构。H/P/T/O角色及秘密/运行通道不变，控制器不执行adapter业务逻辑，不绕过已接受生命周期。独立QA需具体核TestMain普通回归、DDL/ACL拒绝路径、driver转发/取消/额外集/部分读、U01/U02私有事实、O观察完整性，不以作者自测代独立QA。

##本次事实

Read两份被审文档、wc/sha256sum及rg/TestMain只读定位，均exit0。未运行构建/测试/容器/PG/服务/浏览器，reviewer隔离执行0项；真实PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收。未读凭据/env、未触共享dev、未联网安装、未commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_L0_ACCEPTANCE_AND_L1_BINARY_BINDING_REVIEW_20261122.md`；未改被审页、worktree或QA预期。
