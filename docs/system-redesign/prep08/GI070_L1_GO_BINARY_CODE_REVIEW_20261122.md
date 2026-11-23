# GI070 L1固定Go测试层源码非作者审查

2026-11-22；实际reviewer `a89cc828af8aa0212`，作者 `a901819fbf4349c6a`，QA `ae23cf539a777bbe9`。只读静态审查，不执行SQL/网络/Docker或测试，不以作者报告预设PASS。

##准确版本

根 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/go-backend/internal/adminstore/`。

|文件|bytes|SHA-256|
|---|---:|---|
|gi070_fixture_command_test.go|11609|cb3b71a58f899a4e13487cace121f10fc55d4a40ae6352485d41bfbc4aba7767|
|gi070_fixture_driver_test.go|4969|4a87c21633f948f8694e01c0fa8a7ac35c510d96a703d330715e9862fb054dc3|
|gi070_fixture_observer_test.go|9339|f2647a5785252e5f3082f2c09a0c8522c3d79241bf4cbb0628d78fc80dee5db9|
|gi070_fixture_offline_test.go|5767|ce02b3e9ebe6b55263ac885f62a7433a066185979ab275d85010eab35948fdb3|
|testdata/gi070_l1_fixture.sql|3694|82509c7c27cd2d63bb3306929f7621ab778d0736ffe67ada608f259928bade8a|
|qa_traces_test.go|7625|bcd7b1904e418cc4b7b837f7e6527efb5d58e7e958c9a776f2fbf653ef05995c|

本次实算全部与冻结交接一致。L0 adapter仍8600 bytes / `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`未改。消费已接受L1 binary提案10704 bytes / `fc8e8298749e1a3956dcd6d974dcdea8b2b51d60c50a67748fd32ba8857527cc`、生命周期V2+S1及独立QA设计，非生产proof范围。

**结论：REQUEST_CHANGES。**以下具体问题均可离线测试修复，不需真实PG或生产闭包。不因新测试层范围狭窄放宽严格协议和取消/证据可靠性要求。

##GB1 P1：T收到cancel不会退出控制读取，关闭/EOF策略可能挂住join

`gi070_fixture_command_test.go:386–410`，cancel handler仅调用cancel()并return nil，gi070ReadControls继续Scanner.Scan等待下条stdin。若H发送已批准cancel并保持管道打开以收尾，两个adapter即便都返回且actor_done发出，T仍不会到wg.Wait或退出；只有stdin EOF才进入join。15分钟context也不会唤醒阻塞的Scanner，取消无响应，join依赖额外未约定EOF/stop而非固定cancel语义。O cancel则立即io.EOF，两端不一致。

最小修订：T cancel进入终态并结束控制循环后有界join；禁止取消后再次release。若需要actor定向取消，必须明确当前全局ctx取消对应all，不能接受actor=A却暗中取消B后继续指令。用可控reader保持打开且注入cancel，证明无需EOF即完成/进入明确join错误；普通EOF仍取消。不能用关闭PG逼退或延长上界。

##GB2 P1：安全事件写失败被吞，ACK/arrival/result证据不可靠时仍可执行/提交

`command_test.go:339–340,370–383`所有emit.send错误均被忽略，driver的emit签名func(string)没有传播错误能力。arrival写失败后仍可因release channel已关闭而转发锁SQL；commit_attempt发送失败仍调用底层Commit，private确认/result/done写失败也没有cancel或明确失败终态。控制器将缺失日志视为等待/不明，但测试binary本身继续执行，违反协议失败关门和实际事件来源可追溯的设计。

最小修订：emit错误传递到driver/actor控制并使会话取消；提交前所需事件发送失败应阻止后续SQL/Commit。底层Commit后确认/结果输出失败不能把已提交事实说成回滚，需保留不明/失败并终止，不吞错误返回成功。用失败writer在arrival、commit_attempt、private确认、adapter_result逐点注入，核底层调用次数/无错误原文/退出及未知事实；无需真实PG。

##GB3 P2：严格JSON仍接受case变体及未终止行，违反固定协议词法

`command_test.go:44–95,236–274`用DisallowUnknownFields解struct，但encoding/json匹配struct字段大小写不敏感：`Run/SEQ/Op/Actor`会被接受；`run`与`Run`能同时出现且token重复检查认为不同键。S1要求精确字段集、未知/重复关门，Python端也按精确集合，Go这侧并非同一协议。Scanner还会把EOF前无换行的最后token当一行执行，故不完整行可能release actor，而Python协议要求逐行且完整终止。

最小修订：control/manifest按精确允许键及语义重复校验，先保留原字段名再映射struct；对原协议要求的newline完整行执行，EOF部分行拒绝并取消。补case混合/同义case重复、合法JSON但末行无newline、未知/重复键的离线断言。不能修改QA期望为接受。

##已核合理部分与仍需交付验证

- TestMain实际diff仅三行非flag首参数分派，普通无位置参数/测试flags继续m.Run；固定命令自身拒未知子命令，无init资源启动新增。所有包init仍先于TestMain，不声称已独立回归普通包。
- driver包装转发真实Rows/Result而非buffer假造，锁前精确SELECT屏障在底层Query前，取消不转发；BEGIN后局部timeout。U01真实Commit nil才私有确认并返回合成不明，U02不Commit且Rollback成功才私有终态，错误不伪确认；这些主线与合同一致。实现emit修订不得把私有事实回灌adapter。
- O独立连接/PID、RR只读事务、完整结果集/Close/Commit后出snapshot，初始baseline/stage/final及旧audit/非目标摘要比较，audit完整allowlist和details类型投影合理。结果由SQL读取不是T自报。观察失败不生成完整digest；实际catalog类型/视图权限仍须真实PG后续取证。
- 合成SQL保留int4/unique/FK/NULL/default/serial，actor配置SELECT+四列UPDATE、audit指定列INSERT/sequence USAGE，observer只读，不给无关users读或owner。NOLOGIN角色需owner另配临时登录/准确继承或固定角色LOGIN，脚本已明确，不能仅执行DDL就声称T/O可登录。实际GRANT/sequence/FOR UPDATE可用性尚未执行，不能当已证；不要求生产schema全等。
- 固定network probe把失败报unproven不假deny，PG成功/外网失败的判断留H及manifest；不以进程exit0当探针策略通过。Passfile路径固定且私有，真实清洁env/UID/PG设置仍交付门。
- 作者离线测试目前多为直接helper调用，未覆盖以上完整cancel持续stdin/失败writer/精确case词法，需原QA独立断言。现有测试的有限通过不能抹掉这些静态反例。

##作者归档补核

交付前收到受隔离worktree内 `docs/system-redesign/prep08/gi070-cas-l1-binary-source-20261122/manifest.json`，本次实算SHA `66ff3ac38941c226fde1fa7dccaec60d94198fd08b8b666d76ea64b922eb1efe`。直接在该目录只读核10/10归档文件大小/hash与manifest及上述冻结源一致，未复制绕过权限。combined_source_sha256 `5d4484f98c79e8bfbce1cf74401799a629a803b841fc46e1ecf522f3072e7658`是作者组合标识，本review核逐对象，不冒称已独立重演未说明算法的组合摘要。

作者记录target两包56含父、新L1共11含父、完整adminstore149含父PASS，及CGO0编译/宿主self-check；均为作者证据，不当独立覆盖或真实PG/镜像兼容PASS，也不能覆盖GB1–GB3。manifest自述无SQL/ACL/容器/ACK实证准确。其self-check命令文字写作`--run012...`无分隔，与实际解析器预期`--run <nonce>`不符；这是报告命令转录需作者核日志澄清，不能直接推断已执行错误命令后仍exit0。本review没有重跑binary/应用patch。

##执行与边界

Read六文件、git diff TestMain及python3 -I摘要，均只读exit0。未运行测试/构建/SQL/网络/Docker，reviewer隔离执行0项。真实PG/Neo4j/Milvus/Go-Python服务未取证，生产未验收。未读凭据/env、未触共享dev、未联网安装、未commit/push。

仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_BINARY_CODE_REVIEW_20261122.md`，未修改冻结worktree源码/DDL/QA预期。发现退原作者，准确新hash后与独立QA结论一起复核；不阻塞无关L0已接受交付。
