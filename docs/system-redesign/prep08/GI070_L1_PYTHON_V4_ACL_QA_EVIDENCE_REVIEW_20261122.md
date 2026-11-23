# GI070 Python V4 ACL独立QA证据窄复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`，作者 `a984c685e81ea8ab8`。只读不重跑。

准确证据根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-v4-independent-qa-20261122/`。manifest.json **3606 bytes / SHA-256 `3ceb5be615bc1f8e3211a9bfff389394c2f44129fcc96c53d231a01752d368d8`**，本review实算24/24登记对象bytes/hash一致。独立新增test_acl_independent.py SHA `1f409472ed33b694425127f175b7aeaabe27305640b3c20c5292a0982912021e`已完整读取。源绑定acl6528 bytes / `038b011e69e0512be9f81cc476641cc221ff989511657a5b41d2705daea7ba89`与已静态审V4一致，不将未知新源继承结果。

**结论：ACCEPT_BOUNDED_ACL_V4_INDEPENDENT_QA_EVIDENCE。原V3 ACL三项完整性FAIL在该准确V4离线验证范围核销。** 原V3失败记录仍准确保留，不改写历史；联合runner容器PG*继承环境P1仍开放，不因此准真实执行。

- 原三FAIL断言未删：tables/scope/sequences合法首项重复代替漏项均应拒绝；V4重新执行正确拒绝。
- 新独立测试逐roles/columns/tables/sequences/scope核missing/duplicate/unknown/key类型/bool被int替代/row extra/集合tuple，35变异；members8类型/值反例、顶层缺/extra2及baseline1，共46断言场景，嵌在4顶层方法内，不再次累计成独立测试方法。
- 日志本次静态读取：旧独立10、counterexamples4、V3独立7、新ACL4各OK/exit0，合计25独立顶层；作者E2E7 OK仅补充复跑，不计入25，不代独立端到端。execution明确injected transport，没有真实Docker/PG。
- baseline helper来自作者，只作输入构造；独立恶意变异及assertRaises验证真实keyed完整域，而非相信作者预期布尔值。现有完整集合/唯一/严格类型检查与测试方向匹配，无需再退QA新增无消费者矩阵。

有限接受不证明实际catalog SQL/ACL GRANT/sequence/FK、PG事务/锁/ACK、网络路由、UID、真实Go/Python执行或生产。Python V4仅ACL局部修改，runner/transport仍V3，故本实例联合环境继承P1不核销；原作者V5修后交新hash与独立QA。

本次Read断言/RESULT/execution，python3 -I核24对象和日志方法计数，exit0；reviewer运行测试0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push，真实栈未取证，生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V4_ACL_QA_EVIDENCE_REVIEW_20261122.md`。
