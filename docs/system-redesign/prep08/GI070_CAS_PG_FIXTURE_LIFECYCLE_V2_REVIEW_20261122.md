# GI070 PG fixture生命周期V2非作者复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`，协调 `graphinsight-0d`。原生命周期L1/L2发现提出者定点复核，不运行环境或替QA签测试。

##输入与结论

父目录 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/`。

- V1 `GI070_CAS_PG_FIXTURE_LIFECYCLE_CONTRACT_20261122.md`：12535 bytes / `6a02ad443a95e18b15766a6f50190330e51e7070325ac01379c255858c6a5089`，原件保留。
- 本次完整读取及实算V2 `GI070_CAS_PG_FIXTURE_LIFECYCLE_CONTRACT_V2_20261122.md`：**18075 bytes / `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`**。
- 原review `GI070_CAS_PG_FIXTURE_LIFECYCLE_REVIEW_20261122.md`10769 bytes / `5bd0f87c09b59c60c4609d795f82cda91f6cba5eb6b9d4793455b92650e69c70`，历史发现保留。
- V2引用本地CGO0编译记录 `gi070-cas-l0-source-20261122/cgo0-compilation-v1.json`，1266 bytes / `ac2d2b568b90882a78f4deb4c4390db27b6e92ee9b2d36724c006ba76639cc65`本次实算一致；只是作者编译记录，未读取/执行其临时binary，不证明未来fixture binary存在。

**结论：ACCEPT_MINIMAL_LIFECYCLE_V2_DESIGN_WITH_RUNNER_BINDING_PENDING。** V2是完整修订版，按第4行及完整重复结构解释为本次生命周期运行设计的最新文本；V1仅历史来源，不同时执行其被V2替换的模糊拓扑/heartbeat规则。原L1/L2及最小镜像方案设计问题已解决，未发现必须再增通用平台才可实施的缺口。此接受限离线controller/固定binary设计输入；不批准直接运行真实fixture、不签QA/READY/生产，不把health runner接受当CAS环境许可。

##固定binary与拓扑

V2第28–36行准确选择H/P/T/O及internal N：P唯一PG，T含A/B，O独立进程/容器/PG连接，H只管固定Docker控制。PG别名gi070-pg:5432使无publish情况下T/O可真实连接；H不承担业务连接。第79–80行仅pause/disconnect T，P/O继续，observer恢复指终态判定资格，不再与T共停。

三容器复用准确本地PG镜像，T/O覆盖entrypoint而不启动PG；覆盖镜像VOLUME避免匿名持久卷。宿主离线CGO0构建、docker cp至exec tmpfs、容器内hash及无连接self-check，能够避免新Go镜像/容器内装工具/共享业务挂载链。当前未有固定fixture binary是准确runner绑定槽位，不是新增全平台前置；后续仅实现此单次固定命令，不要求通用测试调度器。

##秘密、控制与私有ACK

第44–50行将secret-writer专用exec/stdin与运行期exec管道分开，关闭并join后才启动binary；角色passfile独占tmpfs，目录/文件权限与UID核验，T/O无bootstrap。运行期枚举控制、run/seq/阶段检查及限长JSON，输出先投影后持久，原stdout/stderr/DSN不归档，避免通用命令/原异常泄漏。

U01/U02仍分别真实Commit成功后隐藏确认、不发Commit并证明事务终态；测试driver私有事实只交H，adapter仅获合成不确定错误，O独立PG读取。未有精确源码seam不执行对应行；不声称TCP断链，不以cleanup改Commit结局，符合冻结QA。

##intent、保留与清场

第65行已加文件及父目录fsync，创建前intent、准确ID/name/nonce/author，迟到create始终未决、不得定时假absent/第二create。人工接管及私有目录排他锁/代次足够本次任务；阶段heartbeat仅辅助，无watchdog/租约服务，未过度平台化。

PG无--rm/无无条件timeout；deadline仅QUIESCING，join不明隔离T且保留P/O，停止PG前先终态/哨兵/归档。tmpfs不能跨停止/重启，丢失明确EVIDENCE_LOST，不强加备份平台。最小权限、backend身份交叉核验及原生角色fixture范围保留，实际grant/sequence权限待准确DDL绑定，不临时给actor superuser。

##runner实现前需精确展开的现有槽位（不是再次返工/新平台）

1. **binary结果可观测性**：第48行安全事件/错误分类须在runner源码明确表示adapter success/conflict/unavailable/unknown及安全DTO关联观测，不能只看commit_attempt或进程exit0当CAS结果。seq/actor/backend PID事件与底层连接对应，动态SQL/错误原文禁止。O返回的安全行/audit摘要按QA可比较，不能只给自称PASS布尔。第48行error允许安全分类字段，其他字段集合应在协议实现冻结，QA独立断言。
2. **阶段observer与终态观察区分**：QA V2 P03/P04先观察胜者持久状态再放败者，与本合同“所有actor停止后observe-final”不应混用。runner可将胜者后只读状态核验定义为已批准的阶段安全观察（非最终哨兵/PASS），或由H在不触adapter业务连接的前提下调O固定阶段查询；终态哨兵仍只在所有actor/未决创建终结后进行。不要为了此点放宽join失败可PASS。具体固定phase/op补在runner协议及QA映射冻结；若当前允许op只有observe-final不足表达阶段查询，先小范围版本化该op，不伪称已有可执行阶段oracle。
3. **非root文件写入**：Docker cp常默认root所有权，/work与/run/gi070的tmpfs UID/GID/mode、复制后binary可执行/配置可读、secret-writer mkdir/chmod权限须在create argv或精确预备步骤落实。不能仅看到--user postgres便假定可写所有挂载，也不能因此改成root业务actor。PG镜像VOLUME覆盖路径/size以及二进制总大小入manifest，不装运行库补救。
4. **本地构建与缓存**：CGO0命令需保留本地工具链/offline/-mod=readonly和独立cache的既有约束；目标package精确固定。ELF/static及镜像exec兼容先测，无秘密/PG连接；失败按准确归属清场或未决保留，不自动构建新镜像。
5. **网络证据**：固定二进制或镜像现有工具做可核验探针，既测P可达也测预定非敏感外网/宿主不可达，区分DNS/工具缺失与真实连接被阻；无出站证据则相应用例保持未证，不能配置internal=true即宣称物理deny。此机制不抗宿主管理员，候选已准确限制。

上述是作者/QA在runner交付必须提供的具体实现映射，不要求候选当前就有不存在源码的行号，也不将未消费真实网络/PG事实反向阻塞无环境L0。第2项如要实际执行P03/P04，必须先把窄阶段observer输入版本化冻结；本设计接受不能跳过该协议绑定。

##后续门与实际动作

可在所需独立QA设计与工程准入后实现固定离线controller及binary接口；真实环境使用前仍核准确runner/hook/driver/DDL/权限/资源/网络与停止取证，L1只证明adapter+PG，不等于L2 PORT、正式F-U01-03整体或生产闭环。无须无关Neo4j/Milvus/浏览器/生产JWT/全生产writer闭包作为此单次合成L1统一前置。

本次Read候选、python3 -I读取编译记录及wc/sha256sum实算，exit0；reviewer执行测试0项，未启动真实PG/Go/Python/Neo4j/Milvus/服务/浏览器，写入零，生产未验收。未读凭据/env、未触共享dev、未联网安装、未commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_PG_FIXTURE_LIFECYCLE_V2_REVIEW_20261122.md`，不改候选/QA预期。
