# GI070 L1 Go binary V2原reviewer代码复核

2026-11-22；真实reviewer `a89cc828af8aa0212`，原作者 `a901819fbf4349c6a`，独立QA `ae23cf539a777bbe9`。只读，不运行测试/SQL/网络/Docker，不修改源码或预期。

##准确输入

源码根绝对路径 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/go-backend/internal/adminstore/`。

|文件|bytes|SHA-256|
|---|---:|---|
|gi070_fixture_command_test.go|14492|0a46436995a6c9328c5276e01ff3bcae00d6f7f2056680eed95cd7dfe7f86fdd|
|gi070_fixture_driver_test.go|5267|0057bab21bbe8c980effea8826e9a86c359217cd3cf3d9dc1d6ecb68efcb57cd|
|gi070_fixture_offline_test.go|10196|d6a9ccfb0ac08199b1956ccca3e8bf95381c1c854cff95bcd6a3d5dbcf316482|
|gi070_fixture_observer_test.go|9339|f2647a5785252e5f3082f2c09a0c8522c3d79241bf4cbb0628d78fc80dee5db9|
|qa_traces_test.go|7625|bcd7b1904e418cc4b7b837f7e6527efb5d58e7e958c9a776f2fbf653ef05995c|
|testdata/gi070_l1_fixture.sql|3694|82509c7c27cd2d63bb3306929f7621ab778d0736ffe67ada608f259928bade8a|

本次实算与交接一致，L0 adapter仍8600 bytes / `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`。受隔离worktree内 `docs/system-redesign/prep08/gi070-cas-l1-binary-source-v2-20261122/manifest.json`5238 bytes / `eb55e99a8bfc739ad12271b03fee0c8ef53461ca2e37355242c8548bda2832c4`，10/10归档源对象bytes/hash与记录一致；无跨界复制或补丁应用。旧版本保留。

##结论

**STATIC_V2_REMEDIATION_ACCEPTABLE_FOR_BOUNDED_TEST_BINARY / INDEPENDENT_QA_PENDING。** GB1–GB3所列具体代码问题已见可对应修正；原QA缺newline/case/round:null反例在新逻辑中应拒绝，不需改变原断言。未发现必须继续退作者的新增静态阻断。不等于实际独立QA通过、真实PG/DDL/ACL/镜像执行可用或L1整体验收；原QA新快照实际结果仍须核验，FAIL优先并退作者。

##逐项复核

###GB1 cancel/openpipe

command:456–488 cancel all立即取消ctx并返回io.EOF结束读取；gi070CancellableControls:524–543拥有closeable runtime stdin，ctx取消时关闭reader并至多1秒join读goroutine，不再等待宿主主动EOF。actor后续wg有界等待，事件错误经fail取消ctx同样唤醒reader。cancel定向actor不再隐式取消全部而继续读，协议明确只all。

作者新增io.Pipe保持写端打开的cancel测试、空闲reader ctx取消以及writer失败触发reader退出，针对原反例，而非仅直接调用cancel闭包。当前helper先要求io.Closer，生产os.Stdin满足；非closeable任意reader fail closed，不绕开阻塞语义。真正OS进程/PG连接终止仍属后续环境controller职责，不能用此helper退出自动证明真实backend终态。

###GB2事件写失败

driver emit改为func(string) error，arrival/released失败都在转发目标SQL前返回；actor实际emit包装fail会取消会话。commit_attempt失败不调用底层Commit，做Rollback清理并返回不确定错误；因production adapter已经调用Tx.Commit，返回UNKNOWN符合调用方知识边界，不声称其已收到权威未提交证明。底层Commit成功而private确认写失败同样不确定，不被defer改成rollback；U01/U02原知识分离保持。

result发送失败进入fail，done失败也取消，普通writer的短写被gi070Emitter显式识别。新增测试在arrival、commit_attempt/private确认/result及公开锁前路径注入失败writer，观察零锁SQL/底层commit或rollback选择与控制读取消。作者result测试只验证send错误，不等于完整actor集成已测，因此仍由独立QA确认真实错误传播；静态调用链现已不吞这些关键错误。

self-check/network-probe输出还有直接Encoder写未检查的路径，但它们不产生adapter写或Commit；H按完整白名单读取并对缺响应关门，不以exit0当成功，当前不作为延伸阻断。真实资源准入时仍核H的EOF/坏回执处理。

###GB3 strict词法及原QA反例

gi070Strict现在以反射得到准确json tag集合，拒大小写变体/未知键、显式null，token pass仍捕获原始重复键；不会被struct大小写匹配吞掉。control先要求4或6字段与必有run/seq/op/actor，round/winner成对且非null，角色/阶段另核。因此round:null、Run、actor/Actor双键、无换行末行均拒绝，handler不应被调用。

CompleteLines明确EOF部分行PARTIAL_LINE，长度按含newline≤1024，Scanner不再执行未终止token。合法完整行后EOF仅表示正常控制输入结束并取消，不把残缺JSON补齐。现有observer也使用相同严格decoder与readControls，因此共享修正不只保护T。manifest/审计details的明确null也被拒，对这些固定非null结构符合当前fixture定义，不改变产品DTO nullable规则。

##未变化范围及后续证据

observer、TestMain窄分派及合成SQL/ACL原hash保持，原review有关真实grant/NOLOGIN秘密供给、O完整持久观察、固定probe unproven边界仍成立。driver仍原样转发Rows/Result/可选NamedValue/Ping/Reset，不buffer结果，不改L0接口或发行proof。包init与普通测试flags不新增资源启动；实际普通包回归不能由源码阅读替代。

独立QA原包依赖BLOCKED与stdlib精确函数反例FAIL必须分开；新包/缓存可用性若仍阻塞，只能报告真实阻塞及已运行边界，不凭作者PASS或本review静态接受覆盖。QA若补最小提取测试，必须证明提取准确源hash及函数依赖，不悄悄更换实现。完整fixture测试binary组合最终仍需普通包编译/目标测试及固定self-check精确argv证据，真实PG另门。

##本次事实

Read改动段、driver/新测试源，rg定位及python3 -I摘要/归档逐项核验，exit0。未执行代码/测试/编译/SQL/容器/网络，reviewer隔离执行0项；PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收。无凭据/env、共享dev、联网安装、commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_BINARY_V2_CODE_REVIEW_20261122.md`。旧REQUEST_CHANGES作为准确历史保留；本结论仅覆盖当前准确V2源码，不跨hash继承。
