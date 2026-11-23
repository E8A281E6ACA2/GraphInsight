# GI070 L0独立QA实际证据非作者复核

2026-11-22；实际reviewer `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`，开发 `a901819fbf4349c6a`。不运行测试/环境、不改QA预期或源码。

##绑定与实际结果

证据根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l0-independent-qa-20261122/`。

|文件|bytes|SHA-256|
|---|---:|---|
|binding.json|858|2d3a059973c8c28f99dc0470decc687e6db7cd642714a7cc1b2ef7836240d436|
|execution.json|1484|d68b5d8d7012fc0ec28894ba4d6011f4530da220ea8639927acf16285d1f153b|
|manifest.json|3000|ba7fd618be21f8ca0ebe1eea71c27db1e3897345b58e8f4c35800576fb99d299|
|RESULT.txt|4595|8df706f26043afbcd3ce5535962eb2ad5cb3b28fb22600821f1830a1f97f64a3|
|run5.jsonl|80163|e4c87f2f581de0d956098468a4e474b2296887f166e157c9ed3cea7afa94840b|

manifest登记对象全部本次实算匹配。两份生产快照分别8600 bytes / `0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406`、3321 bytes / `22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748`，等于冻结开发源码。cases.json11194 bytes / `84e5d728d2e97d3d481bab3f97e689861fe6be89079e181921d416faedc6a9e6`绑定存在；不是其所有分组都执行。

本review静态解析run5：102个有Test的PASS事件，按无子路径计98叶，零fail；两个最小包均PASS。execution final_run记录exit0、Go1.22.12、本地工具链/offline proxy/-mod=readonly/独立cache。顶层pass_test_events_including_parents=95是run4历史摘要，不能替代final_run102，也不代表新增失败。原模块仅复制两份生产源+独立测试，**不是原包或完整树集成**；作者另有包级编译/自测不能替代独立组合验证。

**结论：ACCEPT_RECORDED_98_CASE_RESULTS_WITH_QA_SUPPLEMENT_REQUIRED。** 已执行结果可接受为准确有限证据；不是实现缺陷复现。但尚有两个小型关键断言缺口，建议退原QA补测后再登记“本L0独立验收完成”。不要求生产proof/真实PG，不推翻已通过98叶，也不以先前静态代码接受覆盖遗漏。

##字段计数修订：允许，非降标准

逐行比较保留run3测试源与当前independent_qa_test.go，唯一文本差异为len(m)!=9改为!=8。冻结V1成功白名单九个可能字段中updated_by在SQL NULL时省略，updated_at仍必须存在且null，所以实际八字段正确；当前仍显式断言updated_by不在map。原count9与同时要求updated_by省略矛盾。修订符合合同且未改生产两源/正式QA期望，不构成绕失败。run3四个合法投影失败及旧harness/误重定向日志保留；不把它们称实现FAIL，也不抹掉历史。

##应退原QA的小范围补充

### QEV1：RETURNING关联拒绝路径未独立执行

当前SQL矩阵只wrongversion，RESULT明确未测wrong id/actor/value；这些是V2已冻结的提交前关键关联，不能靠作者同类测试或本review静态读代码算独立执行。补独立driver返回合法形状但ID改变、actor改变/NULL、value为另一合法值，分别断言503、零audit/零Commit、rollback、零DTO。可以复用当前内存driver，不需要真实PG，也不需新合同。

### QEV2：成功审计精确字段/错误payload与生命周期关键边界断言不足

当前Exec断言仅检查SQL含INSERT/NULL、四参数及details长度/两个版本，未独立断言details的category/key值、SQL action/resource/status及tenant/IP/UA全NULL。因此若实现把事件写成错误枚举、仅任意一列NULL或details换错键，现有独立测试仍可能通过。补按冻结合同核这些具体SQL/参数映射和同tx序列。现有driver确在同一conn记录，仍应检查锁→更新→审计→Commit顺序而不只是最后一个事件是Commit。

同时用现有driver扩两个无需环境的关键失败：额外result set不得成功/Commit，rollback返回错误不得把Commit error的UNKNOWN或预提交错误改成成功；补nil ctx/receiver与非法输入的零I/O，属于已冻结准入最低边界。QA可按实际test seam分别实现，不要求全取消竞态穷尽。失败safe断言应同时检查零DTO/固定message无PRIVATE，不能只查Error()字符串；源码目前静态看来正确，测试补证不意味着已发现实现bug。

这些补充是既定合同的可执行独立观察，不改预期、不新增required ID。若补测实际FAIL退原开发作者；若只是harness错误保留旧版本并由非作者核实修订，不将标准改成接受错误。

##现有断言可保留及边界

已读三份独立测试，覆盖四值/raw基数/NULL/flags/版本上界、Get查询/晚EOF/Close错误、CAS缺行/重复/stale/最大、nil audit/affected0/2/error/Commit未知、媒体/JSON矩阵及关闭门bomb reader零读取。非仅重跑作者45记录，有独立driver与输入来源。未强求全部JSON资产行覆盖的表述诚实；本次补充只针对L0关键已实现分支，不要求UI/guard/PG fixture或生产writer闭包。

实际command/exit为QA记录，reviewer未复跑；manifest/hash能绑定文件，不独立证明整个宿主环境无其他进程。本review可接受其明确无网络、无原包init、最小stdlib模块范围，不扩张为原包集成PASS。后续叠加/依赖/base变化仍须组合检查和影响重测。

##本次动作

Read报告/绑定/测试源，python3 -I stdlib实算manifest、日志计数及run3差异，均只读exit0；初次目录枚举包含cache造成输出过大，未执行/导入cache内容。reviewer隔离测试0项；真实PG/Neo4j/Milvus/Go/Python服务运行态均未取证，生产未验收。未读凭据/env、未启动服务/DB/浏览器、未触共享dev、未联网安装、未commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_L0_QA_EVIDENCE_REVIEW_20261122.md`。
