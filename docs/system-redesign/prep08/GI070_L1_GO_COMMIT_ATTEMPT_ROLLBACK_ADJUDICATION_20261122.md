# GI070 Go commit_attempt事件失败的Rollback专项裁定

2026-11-22；非作者reviewer实际实例 `a89cc828af8aa0212`，开发 `a901819fbf4349c6a`，独立QA `ae23cf539a777bbe9`。只读争议断言/源码/合同，不运行测试、不改预期或源码。

##准确争议输入

原QA源：`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-go-v2-independent-qa-20261122/snapshot/internal/adminstore/independent_revision_qa_test.go`。

作者诊断拷贝：`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-go-dependency-diagnosis-20261122/complete-snapshot/internal/adminstore/independent_revision_qa_test.go`。

两者本次实算均 **3156 bytes / SHA-256 `fe3b7dcc7414731f472a28f442c7a7f97c5b5ddeef157b94411ea8e077662a15`**，诊断确实使用同一争议断言，不冒充另一版本。第10行TestIndependentV2CommitEventFailures的commit_attempt分支要求`len(base.calls)==0`；private_commit_confirmed分支仅要求总call1及不确定错误。

准确待审driver V2：`go-backend/internal/adminstore/gi070_fixture_driver_test.go`5267 bytes / `0057bab21bbe8c980effea8826e9a86c359217cd3cf3d9dc1d6ecb68efcb57cd`，先前已完整读取并绑定；158–183行commit_attempt emit失败调用一次base.Rollback，返回gi070TransportFailure，未调用base.Commit。

合同/原发现来源：冻结CAS要求确定提交前失败整笔rollback，Commit已尝试后不可由cleanup倒改结局；本实例GB2原文是“提交前所需事件发送失败应阻止后续SQL/Commit”，不是禁止必要事务清理。V2代码review明确说明commit_attempt写失败不底层Commit、Rollback清理且adapter已调用Tx.Commit所以UNKNOWN，未给予adapter测试私有权威未提交证明。

##明确裁定

**QA_ASSERTION_TOO_STRONG：禁止底层Commit是正确预期；禁止任何底层调用、连必要Rollback也禁止，不符合合同。** 原QA应保留失败并修订该计数断言，原开发不应删Rollback迁就测试。

1. `commit_attempt`是test wrapper准备转发底层提交前的事件，不是数据库COMMIT事实。该写失败后不得新发锁/UPDATE/成功审计/底层Commit，且应取消会话。
2. 已Begin的真实事务可能持有锁及配置/审计尚未提交变更，必须通过Rollback或等效可证明的清理释放，不能因为日志写失败故意遗留事务。Rollback属于清理不是新的业务写/提交，原合同/GB2允许且要求它。当前V2 `calls=[rollback]`与“Commit0、必要Rollback1”相容。
3. production adapter已调用外层Tx.Commit，wrapper返回不明错误，对adapter应UNKNOWN；控制器可有私有“底层未Commit并尝试Rollback”事实，不能经错误对象回灌或用defer成功称原命令确定失败。Rollback失败也不能造终态确认。
4. 私有确认写失败发生在真实base.Commit成功之后，必须保持UNKNOWN，不再底层Rollback掩盖真实提交。两分支不能用总calls统一标准。

##退QA的最小修订与保留证据

仅将commit_attempt的`len(base.calls)==0`改为具体断言底层Commit次数0、Rollback清理恰1（当前设计），无重复清理，并保持非nil/合成不明返回及取消/零后续业务操作断言。private_commit_confirmed分支应具体检查恰一次Commit且Rollback0，不只总calls1。可加Rollback返回错误的分支，仍无底层Commit/无伪确认/UNKNOWN。

这是依据既有合同纠正测试过强假设，不是降低业务标准或重派审。保留旧3156字节测试、失败日志/exit1及本裁定理由；新QA版本/摘要独立复跑，不能回写旧FAIL或以裁定直接记PASS。若修后发现调用顺序/结果不合，仍退原作者修。

作者diagnosis/commands记录缺base包的snapshot编译阻塞与补齐后进入该断言实际FAIL；本review只读取窄diagnosis/命令及对应函数，不重读全输出、不把作者诊断代原QA重跑。依赖准备BLOCKED与已进入case的FAIL分开，不将缺包误述为业务代码编译缺陷，也不据作者诊断自动宣布独立全包通过。

##动作边界

Read/rg准确函数，python3 -I摘要/窄JSON读取，exit0；未执行测试/编译/SQL/网络/Docker/服务/浏览器，reviewer隔离执行0项。真实PG/Neo4j/Milvus/Go-Python运行态未取证、生产未验收。无凭据/env、共享dev、联网安装、commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_COMMIT_ATTEMPT_ROLLBACK_ADJUDICATION_20261122.md`，不改作者或QA文件。下一步退原QA按该合同裁定修测试并保留原失败，不由reviewer代改。
