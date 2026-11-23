# GI070 CAS L0冻结源码非作者审查

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，开发作者 `a901819fbf4349c6a`，独立QA `ae23cf539a777bbe9`。本次静态代码审查，不修改源码/测试，不运行环境；不以作者45 PASS预设通过。

## 准确代码与输入

源码根绝对路径 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/`。实测HEAD/base `5291ecd81c22c1c639e126c4aee85dd0a83551aa`；git status仅四个新增未跟踪文件，无commit/PR head。以下均本次实算：

|相对源码根路径|bytes|SHA-256|
|---|---:|---|
|go-backend/internal/adminstore/retrieval_mode_cas.go|8600|0b692e62f724790e9f935aa010447b2b91ffa34967d6bfc26e2ea137b16da406|
|go-backend/internal/adminstore/retrieval_mode_cas_test.go|12664|189a13acd42a45f1ea5e9a353009ff6eb029582a42b14910622a909fc764ccf8|
|go-backend/internal/httpserver/retrieval_mode_input.go|3321|22cd9dbe57952eea43f9b5ab7b06393846527fe4cf8f4ea81b5879af55c78748|
|go-backend/internal/httpserver/retrieval_mode_input_test.go|2489|4522ec432a8d53342ad62f5393e131828e61d07c7cc5a65463ec91b433fec20f|

消费准入：主目录 `docs/system-redesign/prep08/GI070_CAS_L0_IMPLEMENTATION_ADMISSION_20261122.md`5467 bytes / `107c6827aa1915410c9b92191514b952adf96f8a3c76be045b83e22d713900cf`；V1+V2准确组合及API窄追加沿本实例前次接受，V2为34118 bytes / `847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79`，正式API82781 bytes / `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab`。独立QA计划V214549 bytes / `2c05f1dca0196c0353325fda576a874c6cae4d43a7bcd271783e4bb2c33bbd3b`，绑定DRAFT1；不要求本L0实现其真实PG/UI用例。

##结论

**STATIC_CODE_REVIEW_ACCEPTABLE_FOR_BOUNDED_L0 / INDEPENDENT_QA_PENDING。本次未发现可明确复现、必须退作者修复的正确性阻断项。**这是准确四文件的静态review结论，不是编译/独立QA运行PASS、工程整体验收或代码集成批准。独立QA若失败须保留原预期并退原作者，新hash后复核，不以本结论压过实际失败。

rg核符号引用仅新增定义及作者测试，未发现挂载旧路由/普通store调用；没有新增真实DB/环境controller/UI或生产proof。scope符合未接线L0。旧writer/集合护栏仍是后续实施差异，当前不宣称安全闭包完成。

##逐项核对

1. **nil/context与输入**：Get及CAS在I/O前检查nil ctx/receiver/db；CAS非法四值/版本400，合成actor ID和32小写hex trace未通过则503，无生产认证承诺。生产schema/可见性门不在此adapter自证，后续接线不得以构造器可调用冒充可信环境。
2. **SQL类型及安全行分类**：列投影无description/COALESCE/LIMIT，Scan到any保留NULL/类型；整数只取int/int32/int64，拒字符串/float，版本限制正int4，ID/actor限制JS安全整数，flags必须原始bool false。目标category/key/value精确，updated_by SQL NULL省略、updated_at SQL NULL为null；非NULL时间须time.Time且MarshalJSON可表达。pgx codec作者测试覆盖text/int4/bool，不等于真实PG类型证据。[]byte/text等不匹配会fail closed，不作隐式字符串化。
3. **读取生命周期**：readRetrievalModeRows观察Next/Scan、EOF Err、NextResultSet及其Err、显式Close及Err才分类complete；多行/额外集拒绝，零行仅完整后404。早失败defer Close清理不反向升级结果。它不自行发行真实完整性proof，schema/RLS等仍后续门。
4. **版本/CAS与RETURNING**：READ COMMITTED同tx取锁；先分类后比较，最大版stale仍409、匹配最大版503，零行不upsert。同值仍写。UPDATE按category/key/version谓词，仅改四字段；RETURNING再次完整分类，要求恰一、原ID、sent value、before+1及可信合成actor一致，失败在audit/Commit前回滚。
5. **审计**：同tx INSERT固定update/config/success、resource_id返行ID、两actor同源、tenant/IP/UA NULL；details只有category/key/version_before/after，无值/原错误。要求Exec无错、result非nil、RowsAffected()==1才Commit。database/sql可能把nil driver.Result包成非nil sql.Result，局部retrievalModeRowsAffected recover防止该异常panic穿出；任何RowsAffected panic都降为提交前503，不吞成成功，不需要扩大到全函数recover。该保护不能证明真实触发器没有额外事件，L0不作该主张。
6. **Commit与清理**：仅一处Commit；一旦调用返回任何错误均UNKNOWN，无自动重放；defer Rollback结果不覆盖所选结局。Commit error后database/sql Tx可能已done，不能要求一定再次调用底层driver.Rollback才能算清理。预提交失败仅无Commit+rollback清理，真实持久原子性仍未取证。
7. **媒体类型与JSON词法**：关闭门先返回、不触body；单Content-Type，先按引号/转义状态统计参数分隔符，再mime解析，拒重复同值/大小写参数及多field/comma形式，只允许JSON/唯一UTF8 charset。正文先utf8.Valid；Token逐键保留重复证据、case敏感、未知字段拒绝；expected_version要求原始1–9起始全数字，拒7.0/7e0/字符串/null/bool/越界，要求单完整对象及尾部EOF。Go JSON解码对合法转义键/值按解码字符串判断，没有引入case-fold或隐式版本默认。
8. **错误边界**：固定safe error只有status/code/message，坏行/驱动错误不包装/日志输出；失败返回零DTO，不能泄露探针。Parser io.ReadAll无新增请求体大小上限，当前合同未定义上限且未挂载HTTP，不以额外产品限制阻塞L0；将来实际listener需明确既有body大小门及超时，不能把本函数当资源防护器。

## 独立QA应覆盖的有影响边界（不替QA改预期）

作者测试对正常CAS/同值/最大/stale、audit nil/0/2/error及Commit unknown有scripted断言，仍不足独自证明整个L0。独立QA应依既定矩阵观察尤其：

- Get正常/缺行/存储错及rows Scan/Next/Close/额外resultset失败，非法updated_at/ID/actor/flags和RETURNING target/actor变化；不能仅测纯classifier便算读adapter完成。
- nil receiver、nil ctx及已取消ctx，输入非法时零I/O；audit nil包裹panic与RowsAffected异常不Commit。Commit错误且清理异常不倒改UNKNOWN。
-关闭门读取计数0；未知/重复/转义后的重复键、布尔/指数/overflow/第二JSON/读错误，媒体重复同值/quoted charset及非法UTF8；核safe error/零DTO不含探针。
- 包init/TestMain仍先检查，本review未执行包级go test，也不对未知包测试的副作用作保证。PGX离线codec只证明本地类型映射，不能冒充真实DB验证。

若QA发现有明确违反冻结合同的反例，实际FAIL优先，退作者修订；此处不是允许通过调整输入期望消除失败。无需生产JWT/ingress/全writer closure或无关全栈证明来执行无网络L0测试。

##归档交付定点补核

本报告交付前收到 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l0-source-20261122/`，四份源码归档大小/hash逐项与上表及冻结worktree一致。manifest.json3827 bytes / `51ccfb32f0cb17a3f8913925617fdab658dc973c60186fda121b7a70c7e701fa`；唯一可用source-v2.patch28806 bytes / `80a46362f0fa1fab4f1eb9c7bc1276ebaf08b04ac9394e6f2fda74392b8eb610`；patch-binding-v2.json304 bytes / `9cb60f6acae0442d5f7648a6bdbc70de5a0616b190ae95763749dbd6461bb49a`。补丁header仅四个new file mode100644、/dev/null新增到准确四路径；本review未应用补丁或重跑作者reverse check，其exit0仅作者绑定记录。source.patch/source-v1.patch保留为不可用历史，不得用于集成；这不改变生产源码hash。

作者selftest日志35577 bytes / `10f967656d674d9cf8eec7d9602cb8fce8d4b56c10b57fa124bf0b2029745def`，race日志35586 bytes / `4ac2c1749f9ffeb2e4eedcabc52897584b0deb26abaaad3d87593107461a2bd2`。静态JSON解析各45个Test pass records、无fail记录；45包含6顶层+39子测试，并非45独立叶测试。初次nil-result作者测试事件预期修订已在manifest登记：database/sql包裹nil Result后panic发生在driver RowsAffected事件前，源码recover使其503且不Commit，因此删该不存在事件与实际实现相符，不是改正式QA/合同预期。该初次失败不因最终日志无fail而抹去；独立QA矩阵仍独立，当前待其实际结果。本review不把作者selftest/race采为独立QA通过。

## 执行事实与交付边界

实际工具：Read四文件、只读git rev-parse/status、rg定义引用与测试锚、python3 -I标准库摘要；均exit0。未运行测试/构建/服务/DB/浏览器，reviewer隔离测试执行0项；作者45 PASS未由本review复跑或采作独立QA结果。真实PG/Neo4j/Milvus/Go/Python运行态未取证，生产未验收。

未读凭据/env、未触碰共享dev、未联网安装、未commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_L0_CODE_REVIEW_20261122.md`，未修源码/测试/QA预期。后续实际独立QA结果/完整导出归档/差异或hash变化须再作影响复核；不能仅凭本静态接受宣称交付已完成。
