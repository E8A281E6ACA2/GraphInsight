# GI070 GoV2裁定后独立QA证据非作者复核

2026-11-22；实际reviewer `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`，作者 `a901819fbf4349c6a`。不运行测试或binary。

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-go-v2-adjudicated-independent-qa-20261122/`。manifest.json本次实算10430 bytes / `66e1d171e3aa79b1083287df8c623abecd04ec64dfc206d81f76fe782c2b8d79`，**66/66登记对象bytes/hash实算匹配**。绑定冻结V2 command `0a46436995a6c9328c5276e01ff3bcae00d6f7f2056680eed95cd7dfe7f86fdd`、driver `0057bab21bbe8c980effea8826e9a86c359217cd3cf3d9dc1d6ecb68efcb57cd`及对应observer/DDL/TestMain/L0，不包含当前A1 V3新command。

**结论：ACCEPT_BOUNDED_GO_V2_OFFLINE_QA_EVIDENCE。GB1–GB3在准确V2静态修订及独立实际证据范围可核销，建议接受此有界测试层V2离线交付；不跨源接受V3，不等L1真机/全合同验收。**

##裁定应用

Read assertion-change及原/新争议函数：原3156字节测试hash `fe3b7dcc7414731f472a28f442c7a7f97c5b5ddeef157b94411ea8e077662a15`保留。新函数hash由assertion-change绑定 `98b8a3473689482ec26fa7ecaaca969eba4337087857d398d6792a11f84fa325`，commit_attempt仅将错误“总calls0”改为精确[rollback]并要求不确定错误；private确认后精确[commit]、不确定错误，符合正式裁定SHA `701ac460d2b4c05a02a95a7f539dc37878df4f94a3a84ad577eb3677ed4ce895`。未删Rollback泄事务，未改生产源码，不是降标。原FAIL/BLOCKED及依赖准备失败不回写PASS。

##独立执行及准备边界

- 本review解析final日志：independent-final23含父Test PASS/19叶/0FAIL；ordinary-final180含父/165叶/0FAIL。execution final_runs均exit0；两者重叠，不累计成184独立用例。旧10/13及156/170为早轮，不与final相加。
- 新独立断言覆盖原case/newline/round:null、io.Pipe cancel无需EOF、ctx取消join、arrival/released writer失败零目标query、Commit事件前后精确底层调用/UNKNOWN；另有可选driver转发和O坏审计字段断言。不是仅作者既有测试重跑。
- base11个本地依赖文件补齐明确记录，不伪造下载/module metadata；准确冻结源及普通包组合在本次snapshot验证，scope较最小函数提取更完整，但不等整repo集成候选或所有原QA计划已全覆盖。
- CGO0编译exit0；selfcheck输出run/GOOS/GOARCH/GI070-S1及binary hash `f2742b81f05cf204a3042b0d5b44557a70b385d69b7f69cd66204ff846dc1203`，坏run和未知命令exit2且stdout0。该binary先于最后新增独立测试编译，报告已限定其准确binary，不冒称最终全部test源重建产物。
- O完整读事务/Close/额外结果集/Commit失败及真正stage/final仍非穷尽独立覆盖；真实SQL/ACL/PG/ACK未执行。这些在实际L1资源执行前继续消费精确QA与fixture证据，不把本次离线范围泛化为生产。

生产未验收，F-U01-03整体未通过。原active worktree因另授权A1已漂移不构成V2快照失败，也不能用V2 PASS替A1新源；准确新组合必须单独审查。

本次Read窄报告/执行/争议源、python3 -I核66对象及叶计数，exit0。reviewer运行测试0项，无SQL/网络/Docker/服务/浏览器、凭据/env、共享dev、安装、commit/push。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_V2_ADJUDICATED_QA_EVIDENCE_REVIEW_20261122.md`。
