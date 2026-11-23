# GI070 GoV6纯host IP SQL增量非作者复核

2026-11-22；reviewer `a89cc828af8aa0212`，原作者 `a901819fbf4349c6a`。只读不执行PG或测试。

准确归档根 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-binary-source-v6-20261122/`。manifest7226 bytes / `84720396aae46f1ef52f393a3735cdb43f7a5f3609d291c11e572ca9af9ecc61`，29/29源对象bytes/hash本次匹配。

pgcheck6437 bytes / `ee88f31a81103c27e5b4017159a80b2614e27da0d8815fa0673681e77b8427e6`；新ip_contract1292 / `cc144ca033d67d726d3f8a7fd473a23a9539f152b555168b863c5c05e2fa4256`。与冻结V5同文件逐行diff仅SQL一处：`inet_server_addr()::text`改`host(inet_server_addr())`，不动纯IP验证、角色/库/端口/只读/Commit门、成功artifact/wire及诊断分类。

**STATIC_ACCEPT_BOUNDED_GO_V6_HOST_PROJECTION_FIX，独立QA待实际增量。** 与上份V11实际事后T字段192.168.16.2/32及net.ParseIP纯IP谓词不兼容链一致，是最小投影修正，不是解析任意CIDR或放宽白名单。host(inet)对IPv4/IPv6提供不带前缀地址的SQL语义与下游合法纯IP目标契约相容；SQL实际执行结果仍待新获准取证，不能称V6已真机通过。

新离线测试确核SQL包含host且不含旧::text，对纯IPv4、IPv6/loopback接受、CIDR各种前缀/非法/空白/bracket拒绝；net.ParseIP反例说明旧文本不满足契约。这是类型/词法合同，不证明PG当前返回值或server_addr属于任务P；后者仍H核精确N端点。原V11事后只读查询不冒原probe字段，更不冒V6已执行。

准确新binary/build/runtime与Python安全诊断组合须重新绑定，原V5/V11失败、SQL来源与清场证据保留；独立QA新快照复测后协调方另作工程决定，不复用原批准retry。无需新增生产合同/权限提权/网络平台。

本次Read新contract源、python3 -I29对象/hash/一表达式diff，exit0；reviewer测试0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push，真实CAS未验收、生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_GO_V6_HOST_IP_SQL_REVIEW_20261122.md`。
