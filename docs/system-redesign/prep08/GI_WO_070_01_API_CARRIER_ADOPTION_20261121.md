# GI-WO-070.01 C-API承载源窄采用确认与精确追加候选

2026-11-21。候选版本：`GI070-API-CARRIER-20261121-CANDIDATE-1`。

##1. 实际责任、准确输入与结论

本实例是本次实际委派的C-API承载源专项owner，新实例，不冒充历史owner；实际实例ID由协调方按调度记录映射登记，本文件不猜造。职责仅为确认070固定config read/write无接线纯facts分类的正式API承载边界、给出精确追加文本并负责后续获准落版；不是C-AUTH/C-DATA内容owner、独立QA/reviewer或工程准入批准者。

已读AGENTS.md、API_DATA_CONTRACT.md、V2及其§2.4正式源最小修改建议、独立QA矩阵。实际核对原始字节如下，路径均相对 `/home/yuanhuan/projects/GraphInsight/`，不做编码或换行归一化。

|输入|bytes|SHA-256|
|---|---:|---|
|`docs/system-redesign/API_DATA_CONTRACT.md`|66159|`2eaef3bf9b88b60a6d825e30da55ce513c919281c316f469ea30bc7f7e4ba335`|
|`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_CORE_OWNER_DECISION_V2_20261121.md`|18173|`f30b2a31abb4fb9d8fa5190d276f69b99688ac7d2cfe14424150a7477d000532`|
|`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_CORE_INDEPENDENT_QA_MATRIX_20261121.md`|13029|`a306187d805a9102c106e9c63052783afcbeac9eb86e23f7db1a69372660ab75`|
|V2绑定前版 `docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_CORE_OWNER_DECISION_20261121.md`|17425|`72965c8144ccb472f2fe10ce554502dec5cf40ca2386e9ac91f98c3f08212af6`|

**本实例承载边界决定：CONFIRMED_NARROW_CARRIER_SCOPE；追加候选待非作者接受，未正式落版。** V2所采用的是内部分类条件，不是配置HTTP协议；按下述严格隔离追加，不修改API wire或040身份边界，未发现该窄采用存在wire修改或专项职责冲突。C-AUTH/C-DATA专项owner负责V2§2–4的内容签收及其明确继承部分，本实例只负责该内容在API源内的窄例外承载，不替其签其它职责。

协调方在本次任务中实际转交：原reviewer `a9dd2eb602a2ff249` 已对准确V2（18173 bytes / `f30b2a31abb4fb9d8fa5190d276f69b99688ac7d2cfe14424150a7477d000532`）关闭两项语义/采用设计缺陷；原QA `ae63e2744f3ab6437` 已实际复核同一V2，write闭包修正、16矩阵采用、有限优先级及消费相位无新oracle阻塞，属限定设计接受。这是协调方转交的实际结论，不是本实例独立重做QA，也不改写冻结矩阵中当时未接受V2的历史状态；二者均未据此接受本文件尚待审查的精确API追加差异。无需重开全设计或重派QA；请原QA/reviewer核本候选准确bytes/hash和§3追加文本后记录各自结论。

##2. 落版锚、保留字节与生效门

采用V2§2.4的四个语义限定，但不在原段中插字、不改写原文：将§3代码块内全部内容作为唯一追加段，放在上述准确API基线第258行段落结束之后的EOF，保留现有66159字节为逐字节前缀。追加的新锚为 `### GI070-OFFLINE-API-01纯分类窄采用例外`；其第3段精确限定原第188、190、254、258行，避免移动或覆盖旧锚。代码围栏和本候选§1/2/4不进入正式API。

当前只创建本候选，正式API一个字节未改。未来仅在本精确追加差异经非作者QA/reviewer独立接受后，由承载源责任实例执行正式追加，并登记准确前后摘要、原前缀一致性及实际评审证据。若基线摘要变化，先核影响并重绑，不能盲追加或沿用旧接受。正式追加与逐单工程准入分别记录；任何本实例确认、设计接受或文档落版均不授编码READY。现有授权不扩大到实现、运行或发布；不重启receipt设计或全域签收。

##3. 精确API追加文本候选（仅以下代码块内容）

```markdown

### GI070-OFFLINE-API-01纯分类窄采用例外

版本：`GI070-OFFLINE-AUTHDATA-20261121-V2`。本条仅用于GI-WO-070.01固定 `config:read` / `config:write`、无接线、无数据库的内部facts纯分类切片，不签收全040、全070或全配置合同，不以040身份有效签收代替配置责任签收。C-AUTH/C-DATA内容窄采用由本次实际委派的专项owner决定提供：`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_CORE_OWNER_DECISION_V2_20261121.md`，18173 bytes，SHA-256 `f30b2a31abb4fb9d8fa5190d276f69b99688ac7d2cfe14424150a7477d000532`；其准确绑定前版为同目录 `GI_WO_070_01_OFFLINE_CORE_OWNER_DECISION_20261121.md`，17425 bytes，SHA-256 `72965c8144ccb472f2fe10ce554502dec5cf40ca2386e9ac91f98c3f08212af6`，仅继承未被V2替换的部分。独立QA矩阵为同目录 `GI_WO_070_01_OFFLINE_CORE_INDEPENDENT_QA_MATRIX_20261121.md`，13029 bytes，SHA-256 `a306187d805a9102c106e9c63052783afcbeac9eb86e23f7db1a69372660ab75`，其§3全部16组与§3.1证据边界均为本切片验收输入，不表示已经执行。C-API承载源责任实例仅确认此处不改wire并负责获准落版；其实际实例ID由协调方映射登记，不冒充历史owner或C-AUDIT/C-OPS签收。

本条仅对追加前API基线（66159 bytes，SHA-256 `2eaef3bf9b88b60a6d825e30da55ce513c919281c316f469ea30bc7f7e4ba335`）第188、190、254、258行作下述范围解释：§2.2中V2§2.1逐项列明的纯分类条件由该专项owner明确采用；“未来/未签/候选均不生效”的一般门槛不否定这项已发生的内容窄采用。本条在承载源责任实例落版且准确追加差异取得所需非作者独立接受后，才在正式承载源层生效；其余配置专属source-of-truth、owner签收、跨候选正式优先级和全API独立接受仍保持原门槛。第188行Mode V4有限替换范围完全不变，不能借本条扩张。第1–176行及所有原配置正文逐字保留，未被本条指明的范围无任何替换。

唯一采用范围是V2§2–4及其准确继承的纯分类语义：固定P；内部U/t0与上下文前置；B/R/E/D-S4/D-S4b无损物理行、精确键域与阶段状态；完整结构闭包、目录code/ID对应、重复检查及已证明non-P role的binding逻辑重复例外；global-only、scope/expiry；`ALLOW | DENY | INDETERMINATE`；暂定与可消费分离。S0认证、真实读取及证明只作为未来可信adapter前置，不由纯函数实现。失败、不完整、COMMIT pending/failed/unknown或ROLLBACK均不得产生可消费ALLOW/DENY；失败后只能以新请求新上下文全量重建facts，不复用失败facts或自动重放配置写。合成complete/committed、JSON、标签、hash或ID均不能自证真实完整性/同事务/COMMIT成功，亦不构成可回灌授权token；纯函数不能识别内容相同但来源虚假的facts，真实可信来源与受控引用发行不在本切片内。

跨候选仅在上述实际采用范围内依V2§2.2有限优先级：V2明确更正/边界 → 前版未替换部分 → V2§2.1所指API准确段落 → Authz V3明确增量 →其继承的V2 →仍未替换的V1。Control V3仅提供不冲突的总原则，不能放宽Authz V3的物理/逻辑重复检查；任何可达edge重复仍INDETERMINATE，不能借旧V1非目标edge例外或Control候选集合语义放行。正常COMMIT明确成功门不能被“事务结束”、ROLLBACK或关闭替代。Mode V4不消费或替换本核心语义，仅保留原第188行的来源/构造证明候选范围。本优先级不裁决未消费的其它候选冲突，也不发布全配置source-of-truth。

本条不产生任何method/path、DTO、HTTP status、error_code、envelope、trace或身份错误映射；不得将纯分类值直接当作已签配置wire。配置GET/PUT、调用方scope传输、mode启动链、身份认证实现、PG/RR/真实COMMIT、schema/约束/可见性证明、CAS/DB/迁移、writer closure、配置I/O、审计或运行部署合同均不由本条签收或实现。C-AUDIT拒绝审计仍NOT ASSERTED。正式GI-WO-070.01订单及所有direct dependencies、F-U01-03真实PG/CAS必需范围、F-API01-02身份/API/UI范围、fixture、registry、ledger、receipt与READY均不改变；不宣告任一producer整体完成。

原QA/reviewer对准确V2的限定设计结论、对本条准确追加差异的独立接受、正式落版和逐单工程准入必须分别登记，不跨版本继承PASS，不以owner窄采用或文档落版自批READY。纯离线条件/oracle仅证明拟验证的合同边界，不证明真实schema、事务、权限闭环或生产验收。
```

##4. 实际操作与未验证边界

创建前已确认本目标不存在；本次仅新增此文件，不覆盖已有文件。未改正式API、fixture、registry、ledger、READY或代码；不运行测试、build、generator或服务，不连接数据库、不读.env或共享凭据、不触碰共享dev，无commit/push。静态bytes/hash核对使用 `python3 -I`，exit0；首次 `python -I` 因环境无该命令exit127，未执行读取或写入，随后改用python3，不涉及应用失败。隔离测试未运行（0次，无数据库或外部服务替身）；PG/Neo4j/Milvus及Go/Python运行态与写入未取证，生产未验收。主要风险是把内容窄采用、合成facts或设计接受误报为真实证明/全单READY，本文明确排除。本文无提交号，交接版本以原始bytes/hash报告；独立接受仍待原QA/reviewer核本文件，不自批。
