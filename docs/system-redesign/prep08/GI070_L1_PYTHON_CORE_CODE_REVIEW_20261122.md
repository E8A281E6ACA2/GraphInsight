# GI070 L1 Python离线核心非作者代码审查

2026-11-22；实际reviewer `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`，独立QA `ae23cf539a777bbe9`。只读源码/作者测试及manifest，不运行代码/环境，不替独立QA签PASS。

##准确范围

源码根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/`。

|文件|bytes|SHA-256|
|---|---:|---|
|controller.py|11610|70d372b218b43bf3ec52bc1911791fdbe738f6965d7e5c0f8264b69fd2941a1b|
|protocol.py|5042|52cff15902e3c541173ca8ada7e53f5cde92cd42d17cb1dbf309970db0e63332|
|channels.py|1711|d4127af63043ac10942517c1d7d244bd3ec188c8bad206836ae1a938c46aa9ea|
|test_runner.py|9969|d942777d43123ab39fa656cee2e689fe92f0624d0421fdb8909e3026b5d2519d|
|IMPLEMENTATION_MANIFEST.json|3026|08330bdbf40e77c046a06821c1daed461c013cf2d548e8c96c140cb1a1e281d9|
|SHA256_MANIFEST.json|782|46ab88643b9498db66952d8aa912a92a694b561632c2c3788f96e67bb2bcd9c8|
|author-test-result.json|3008|f637cd2dd7cbe00a2788835df3cf646f27fe575307698595639da0d6fce7a3d3|

消费已接受生命周期V2及S1，按其准确hash见manifest；不是生产控制器审查。**结论：REQUEST_CHANGES_FOR_OFFLINE_CORE。** 以下均能在离线fake/本地pipe层修复验证，不需真实PG或新平台；不能以“未提供live transport”掩盖现有核心的状态/协议错误。作者29项fake PASS不预设通过。

##PC1 P1：未验证阶段顺序即可接受伪提交/完成事件，进而放行败者

`protocol.py:49–89`只验证事件形状/身份/seq，`controller.py:143–153`遇private_commit_confirmed直接加入committed，不要求该actor已release/有commit_attempt/处于合法事务阶段，也不拒重复arrival/done等语义顺序。静态反例：T在任何放行之前发送合法seq的A private_commit_confirmed；随后A/B arrival，release_winner(A)后observe_stage发现A已committed即可查询并放败者。所谓“真实Commit ACK后stage”并未由核心状态验证。另actor_result允许success code503、unknown且error_code空、任意正版本超int4等组合，无法保证按S1“非法阶段/字段关门”。独立业务比较器应核结果，但不能替代控制器的事件阶段防线。

最小修订：本次固定A/B状态转换表，arrival→released→commit_attempt→private确认/adapter_result→actor_done的允许组合按normal/U01/U02区分；不把真实成功私有确认推断为adapter success。释放前私有确认/完成、非法重复/阶段及不一致结果码/枚举/DTO范围应协议失败、取消且不release败者。运行mode/case属于固定manifest输入，不增加通用状态平台。补逆序/重复/伪早ACK及坏outcome组合的独立fake测试。

##PC2 P1：真实Pipe消费与Session事件状态脱节，fake测试绕过已实现边界

`channels.py:15–38`在Pipe.receive内decoder.read并仅更新Pipe.done；`Session.accept`才调用Session._event维护arrivals/committed/events。没有任何已实现路径将Pipe收到的合法T事件送到Session._event。若调用Session.accept再次喂同一行，会在同一个decoder上seq重复失败。`observe_stage/final`直接channel.receive返回对象，也不把其来源统一归档。作者fake channel直接返回仅stage/round/winner的dict，测试手工设置arrivals/committed/done，因而不能发现这一真实核心组合问题。

最小修订：明确唯一解码/dispatch入口（例如Pipe只返回经一次解码事件，由Session统一接收派发；或注入Session事件sink），禁止二次decoder消费；所有T/O合法事件经同一路径保留身份/seq和状态记录。用无网络本地pipe/可控进程替身验证完整arrival→release→commit→stage，不手工赋Session内部set。EOF/坏JSON/超时应沿该组合路径撤销epoch并取消，不只抛ChannelError给未来调用者猜。仍可无live Docker。

##PC3 P1：known ID被改名后仅按旧name查找，会假报CLEANED且遗留资源

`controller.py:113–121,192–207` recover按name查询，若无结果且pending=false即None，不检查已有完整ID；cleanup跳过该对象并最终CLEANED。反例：已创建P的准确ID存在但名称被改，name搜索空→P跳过→可能清理其他对象并标CLEANED。旧环境helper已明确known ID remains要保留，当前实现退化。

最小修订：name未找到仍核已知完整ID是否存在；发现改名/归属变化则保留并报定位，不擅删未知身份。所有删除后按完整ID和精确name验证消失；network成员及label完整ID同理。补已知P/T/O/N改名、name消失但ID仍存、delete返回成功但ID残留的fake断言。

##已实现与尚未交付须分开

现有durable intent/fsync、单create/pending、exact ownership、关闭CLI、资源限制argv、T-only quarantine方向合理。但Docker里的--exact-name/--labels-json/exec-private/exec-channel是semantic fake协议，不是可运行Docker CLI；manifest已坦白，无live subprocess/启动bootstrap/fixture/self-check/probe/权限验收/audit白名单实际取回、信号finally、接管loader、PG终态核验。不能把这些描述成完整固定runner交付，须由原作者继续按既有授权范围实施并冻结交审；不要求另创平台或生产合同。

baseline artifact只做类型校验并默认round1/winnerA喂临时校验，不是完整observer baseline oracle；其可信取回/安全投影仍待实现。最终backend_terminal/compare是外部注入证据门，不能在live实现简单传True。O进程join/退出及秘密处理尚未落实，真实清理之前必须实现。资源创建/运行manifest的完整绑定与policy验收也仍未交，不能当前构造Session就视为具备HEALTHY/FIXTURE_READY。

`Pipe.join`的actor_done只是一条语义消息，不足证明OS线程/进程及backend终态；当前合同另有backend_terminal门，但未来真实transport必须提供准确join与事务证据。stderr未消费可能导致未来子进程管道阻塞，live transport交付时须有不持久化原文的限量排空/计数。此处登记为未交付事项，不声称当前已经安全。

##准入状态与动作

仅有界离线Python实现已获派单；本结论不撤销无关Go L1开发或既有L0接受，不因上述问题要求真实环境取证来修fake。修订退原作者，独立QA应设计上述反例，不改预期迁就代码。待实际新hash及QA证据复核才可接受此核心；整体runner仍需完成上述未交付面。

本次Read、python3 -I目录及bytes/hash只读，exit0。未运行测试/构建/真实DB/服务/浏览器；reviewer隔离执行0项，PG/Neo4j/Milvus/Go-Python运行态未取证、生产未验收。未读凭据/env、未触共享dev、未联网安装、未commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_CORE_CODE_REVIEW_20261122.md`。
