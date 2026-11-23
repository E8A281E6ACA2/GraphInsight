# GI070 PythonV11与GoV5安全诊断联合静态复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，Python作者 `a984c685e81ea8ab8`，Go作者 `a901819fbf4349c6a`。只读受隔离worktree，不复制绕权限、不执行真实资源。

准确根 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v11/`。

|文件|bytes|SHA-256|
|---|---:|---|
|diagnostic.py|1390|0790e90299e7b0e4cbbcaa11de5f92aa15a5348389f3e7a13f1f7d8bd2685335|
|transport.py|7158|4b062d105974a8f815b8d264ddff6b2a6db80a55dd0a6c70367e0355309edd50|
|runner.py|32275|c1b6d0120de5dc94a64404cf651572d5ab5d94cbbc3b96cbbe312fb8f948d0f5|

共享schema直接读取GoV5既有归档 `gi070-cas-l1-binary-source-v5-20261122/diagnostic-schema.json`SHA `24706148d36794fa7ff8bc96ad70a4fbae7681f5a2dbc6ef23c5622a2200a34d`，未要求跨区写/拷贝。GoV5单独review已写 `GI070_L1_GO_V5_SAFE_DIAGNOSTIC_REVIEW_20261122.md`，本结论不自动接受尚未实跑的联合QA。

**STATIC_ACCEPT_BOUNDED_V11_DIAGNOSTIC_DELTA，原QA实际联合样本待核。** 没有发现这次固定安全诊断增量必须退作者的静态阻断；作者87 fake不代独立接受/执行准入。

- _fixed_pgcheck严格匹配完整CID、无stdin/privateFalse/userNone、固定binary argv及T/O两个passfile；不接受包含network-probe字样的任意命令。只有该调用exit1进入diagnostic.project，其他exit2/nonzero仅UNCLASSIFIED，timeout仅CLIENT_UNCERTAIN，不输出异常原文。
- project只接受bytes0<len≤256、严格UTF8、一条newline且无CR、精确protocol/phase/error集合；duplicate、unknown、额外字段、非法枚举/格式均转固定UNCLASSIFIED及计数，不持久stderr原bytes/decoder异常。phase/error集合与GoV5 schema逐项一致，无旧code别名。
- 真正Go发射器只输出安全Phase/Code，不Unwrap原message/SQLSTATE/DSN/path；H不根据分类推定根因或原操作已提交，仅记录诊断。成功wire不变，失败仍抛TransportError，runner在读PG artifact前止步。不会为调试放宽ACL/readonly/角色。
- generic exec/secret/actor/observer stderr不落原文；fixed PGCheck成功后也不以stderr文本判成功。channels stderr仍DEVNULL，诊断不是全业务日志平台。private payload只在stdin，ledger保存argv及安全分类，不能扩为原始错误dump。
- run_fixed finally在finalize后写safe-command-ledger，即便预业务失败也保留准确安全分类，补此前失败只留DOCKER_EXIT_1缺口。此写失败会导致异常/信号恢复未完成，应在未来失败记录明确，不据finally存在就声称任何磁盘故障均保存成功；不需要为此新建日志平台。真实成功/失败后原state及保留规则仍按旧合同。

##独立QA最小条件

应直接消费实际GoV5 emitter产生的原bytes到实际project，再经固定exec分流及runner failure finally核ledger；覆盖合法三字段、旧code/重复/多行/超长/秘密前后缀/其他命令伪诊断、exit2/timeout、cleanup主phase不覆盖。只手拼合法JSON或复跑作者87不等联合边界。任何坏诊断仍失败且不读artifact，不能把UNCLASSIFIED记作通过。

准确新Go binary/source/build/runtime及PythonV11必须联合绑定并获新工程决定后才可真实诊断/执行，旧V10失败许可不复用。当前不恢复其丢失stderr，不判其实际原因；真实ACL/catalog/PG预检失败后再用新诊断取证才能定。无新网络/host sink/产品源改动。

本次Read/rg及python3 -I摘要exit0；reviewer测试0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实栈未自行取证，生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V11_SAFE_DIAGNOSTIC_REVIEW_20261122.md`。
