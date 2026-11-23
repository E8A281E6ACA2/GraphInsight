# GI070 GoV5固定PGCheck安全诊断非作者复核

2026-11-22；reviewer `a89cc828af8aa0212`，作者 `a901819fbf4349c6a`。只读不执行PG/测试。

准确归档 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-binary-source-v5-20261122/manifest.json`7588 bytes / `f9a85a6b7b48e455417be473b8f074674951333c772250173ca9e30363093b9e`。28/28源码对象bytes/hash本次实算匹配；组合作者标识 `9efa30da4053486f77ac127bd57738ea28acf9add93d8af77934f20ebb56a244`，本review逐对象核验不假称重建binary。直接读取同worktree实际diagnostics/pgcheck/files/command及离线断言。

共享diagnostic-schema.json SHA `24706148d36794fa7ff8bc96ad70a4fbae7681f5a2dbc6ef23c5622a2200a34d`，精确protocol/phase/error，GI070-DIAG-1、单UTF8行≤256 bytes，配置exit2不改，仅固定network-probe runtime exit1。

**STATIC_ACCEPT_BOUNDED_GO_V5_SAFE_DIAGNOSTIC_DELTA，独立QA及PythonV11精确联合待核。** 不恢复原V10丢失stderr，不提供新真实执行许可。

- PG_BEGIN/QUERY_SCAN/IDENTITY/COMMIT及文件Remove/Create/Write/Sync/Close/Rename/STDOUT分支都生成固定phase；PG SQLSTATE仅内存映射成AUTH/DB/PRIVILEGE/SERVER_REJECTED，不输出原SQLSTATE、message/detail、网络地址、路径或DSN。
- 安全错误只持Phase/Code，Error为固定sentinel，无Unwrap；仅SHORT_WRITE对io.ErrShortWrite保留Is语义，不泄原err。Query/文件已包装phase不会被上层ARTIFACT_WRITE覆盖。
- cleanup失败不覆盖已有主phase；files defer内`if err==nil`位于err!=nil分支，实际上不可达，因此不生成次级cleanup诊断。按schema“主错误保留、任意失败不消费artifact”可接受，不应据此声称temp一定清成功。后续整体保留/清场仍必要，无需为了诊断保留原始cleanup err。
- Commit错误仅诊断PG_COMMIT，不改变PGCheck失败；后续file/stdout失败不倒改已经成功的只读Commit事实。CAS adapter/生产源未被该诊断改写。
- CLI只在network-probe runtime e!=nil时向stderr发固定对象、exit1；成功stdout原wire不改，不让配置错误或其他actor/observer错误原文落诊断。encoder诊断输出失败不进一步打印原err，H须缺/坏诊断保持unknown，不把未记录当成功。
- 当前phase/code来自固定内部调用，结构字段虽导出但不存在外来构造入口；不泛化为任意外来safe.Phase可信。作者测试随机探针覆盖PG/network/文件/错误字符串无泄漏、单行/字段集及cleanup主phase，非独立QA或实际环境结果。

PythonV11需严格匹配同schema，仅准确PGCheck exit1接纳，其他stderr/未知/重复/oversize不保存原文，不读失败artifact；独立联合必须使用实际Go emitter字节而非只手拼JSON。真实失败原因有新诊断后才可判，不根据分类候选预报当前根因。

本次Read+python3 -I摘要/28对象/rg emission边界，exit0；reviewer测试0项，无SQL/网络/Docker/服务/浏览器、凭据env、共享dev、安装、commit/push。真实业务未验收，生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_V5_SAFE_DIAGNOSTIC_REVIEW_20261122.md`。
