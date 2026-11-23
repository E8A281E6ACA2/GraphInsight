# GI070 Python revision-live-v1原reviewer复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。只读不运行。根目录 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v1/`。

##准确绑定

|文件|bytes|SHA-256|
|---|---:|---|
|runner.py|23620|448fa43ec2b04ae915c5c73974c21f87942b6fa65aeb390ac4edb709c21a756c|
|protocol.py|5545|365018c825784eeeb43135b6f549f671fbde868e5b23b83564de6a0e76776350|
|phases.py|2189|8e3b1460250b68db473ce81f961ca85d0e86118e909c001baccfa43dae08ccfd|
|transport.py|2739|01273a2201a842c97dae8473167dae65f950bdca4827333affb202748ca6d8e6|
|channels.py|1711|d4127af63043ac10942517c1d7d244bd3ec188c8bad206836ae1a938c46aa9ea|
|REVISION_MANIFEST.json|2889|d4a2b27ec49b47f1004de78fe7ba72a53cbc742d17345ffb3026bdfb96bccc2e|
|test_revision.py|8767|5096e21376f6d6e57e3825f94790ab89233bedf8f74f77a84446a49be8bda29f|

本次实算与交接一致。旧失败包不改、不继承作者20 PASS。**结论：REQUEST_CHANGES，主要旧路径得到修订但PC3仍不完整，真实执行继续关闭。**

##原发现状态

- **PC1早ACK/阶段及QA数值域：设计/代码修正可见，待独立QA。** Actors状态机拒释放前确认、重复arrival和done-before-result；正常success需私有确认，u01/u02确认后只能unknown；protocol加入int4版本/JS安全ID及O updated_by同域。作者测试经合法前序再测越界，不靠阶段失败遮域，正确。尚不能核销全部严格结果组合，见下条。
- **PC2单次解码联动：代码级已修主路径，待独立QA。** Pipe只decode一次，Session.receive统一进Actors、ack/done/events；execute_round对T/O都走receive，实际匿名pipe测试不再全靠手工填set。这足以响应原组合断点。作者测试预填未来合法事件且compare传True，只证明调度/解码联动，不证明真实放行时序或业务oracle；需独立QA按已冻结期望测试。
- **PC3改名：成功inspect分支已修，但不确定inspect仍会假清理，不能完整核销。**

##RV1 P1：任意inspect非零被当不存在，daemon故障可假CLEANED

runner.py:145–154、361–377：name扫描为空后，已知ID inspect只有returncode0才retained，其他任何非零都当不存在；删除后同样returncode非零就当ID已消失。Docker非零不只No such object，也包括daemon不可达/权限/协议错误；transport.command(check=False)保留非零并不分类。反例：find返回空，随后known-ID inspect遇daemon错误exit1，即recover返回None；所有资源如此或仅剩该资源时cleanup可CLEANED。

最小修订：literal transport提供“权威不存在/存在/不可判定”三态，只有确认准确object不存在才允许跳过；daemon/权限/无法解析统一retain，不依据通用非零清场。错误原文不归档，可在内存安全分类。补name空+ID inspect daemon/权限失败、rm后inspect失败和真正不存在的独立fake。不能仅复跑rename成功inspect反例。

##RV2 P2：outcome/error_code关系仍可矛盾，私有确认后允许确定失败

protocol.py:64–69只约束部分code和error非空，仍接受conflict/409/error_code=UNKNOWN_COMMIT、unknown/503/error_code=VERSION_CONFLICT，以及success以外携非空DTO；error_codes由manifest可任填。phases.py:28–34在normal已private_commit_confirmed后允许unavailable/definite_failure，未强制已尝试Commit后不得报告确定未提交。S1及冻结CAS结果是有限明确枚举，不能仅正数/集合成员。

最小修订：按固定成功/409冲突/503不可用/503未知/400或404确定失败映射约束code+error_code+DTO-null组合；确认后正常只success或允许的unknown，不将私有事实推导业务success；Commit attempted但无确认仍只能unknown或明确协议错误。补合法前序的矛盾组合，实际失败关门取消，不靠比较器lambda兜底。

##真实执行尚缺的具体面（原作者继续，不算本轮完整交付）

manifest已诚实列NOT_LIVE_READY，CLI关闭，正确。literal Docker argv替代旧semantic flags、private stdin及stderr不持久化已有源码，但不等完整可跑：

1. **run/mode/round联动**：Session随机run与固定binary_manifest hash可能不一致；Actors从顶层manifest.get(mode)读而load_manifest不允许mode键，实际u01/u02模型会默认为normal。须从同一准确binary manifest验证/绑定run/mode/round/winner，不能两个来源默默默认。run_fixed固定A单轮，P04全新fixture/反序及U01/U02专门调度未实现；其execute_round等private_commit_confirmed在u02永远等不到，不可通用复用。
2. **OS/事务终态及O退出**：done语义事件+pg_stat_activity无活跃事务不足证明actor进程停止；现有execute_round在T仍控制读循环时即可final/archive，cleanup才停止T/O。O final输出/证据写完可能随后退出失败，H未wait/join。必须在终态哨兵前真实停止/有界join、准确PID/连接归属核验；不拿idle/缺行当原操作权威未提交证明。U02终态仍由私有driver生命周期证据承担。
3. **失败清场**：bootstrap在network_preflight故意EGRESS_UNPROVEN后未open_channels，finalize.quiesce返回False且无隔离/保留终态更新；仍可留运行P/T/O而状态未明确retained。应明确资源定位/接管/保留原因，绝不在未取证时自动删PG。正常cleanup后finally又执行finalize也应幂等，不能CLEANED被改QUIESCING/QUARANTINED；这些须原作者继续实现测试。
4. **policy/真实探针/权限**：尚缺完整tmpfs/UID/模式/network成员路由/实际GRANT与fixture校验，probe当前有意失败，不是网络deny已证。需固定无敏感探针判据及准入后实测；不要求现在联网取证来修离线。
5. **安全artifact**：O绑定/证据schema准确Go组合、只读列/规范化器及限量输出需独立QA/reviewer核，当前archive外部比较器/manifest不是自证。秘密SQL传递/临时passfile准确清理、真实信号接管/late-create终态仍须交付验证。

以上未完成面不是新增生产JWT/全writer闭包等统一前置；就是已授权固定H/P/T/O runner本身交付，不应仅以manifest写“未实现”永久缩成fake核心完成。

##本次边界

Read runner/protocol/phases/transport/channels/manifest/测试源，python3 -I bytes/hash，均exit0；未执行代码/测试/SQL/网络/Docker，reviewer隔离执行0项。真实PG/Neo4j/Milvus/Go-Python运行态未取证、生产未验收；无凭据/env读取、共享dev、联网安装、commit/push。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_REVISION_LIVE_V1_REVIEW_20261122.md`，未改原件/QA预期。退原作者修RV1/RV2并继续具体缺面，新hash及原QA结果再复核。
