# GI070 单键CAS正式承载窄追加：作者交付记录

2026-11-22；真实承载作者实例 `a123495c6a8d4ceb0`。状态 `STATIC_APPEND_PREPARED / PENDING_INDEPENDENT_QA_REVIEW / NOT_READY / NOT_RUN`。本记录仅登记交付，不是owner原签、QA/reviewer结论、receipt或工程准入。唯一共享源修改是 `docs/system-redesign/API_DATA_CONTRACT.md` 尾部窄追加；不改旧前缀、正式工单implementation、fixture、源码。

##1. 准确交付摘要与前缀证据

路径以 `/home/yuanhuan/projects/GraphInsight/` 为根；摘要均SHA-256、bytes为原始文件字节。

|对象|bytes|SHA-256|
|---|---:|---|
| API_DATA_CONTRACT.md追加前完整旧前缀 |75901|fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df|
| API_DATA_CONTRACT.md追加后完整文件 |82781|0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab|
| 本次追加差异（从byte offset75901至EOF） |6880|5c3babc5a232548e286f8ed47708479fb31d68a79de20ee37aba4a544e0e4b1b|
| prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md（V1） |20701|b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b|
| prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md（V2） |34118|847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79|

实际先Read全量现有API并用 `python3 -I` stdlib核旧长度/hash及V2字节，exit0；再用Edit在唯一末尾段后追加。追加后 `python3 -I`读取新API，取 `b[:75901]` 验其SHA-256等于上表旧完整文件摘要，assert成功、exit0，输出 `PREFIX_UNCHANGED=75901`及新文件/追加差异摘要。因此本次旧前缀逐字未改，不是仅凭diff外观断言。V1/V2本阶段均未修改，先前已核V1原稿保持准确字节。

源HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`仅工作树研究锚；本次API字节在本地工作树，未commit。未宣称Git版本化、PR head/base、不可变发行或平台审批。本记录自身不自含摘要，由协调方按交付后实际字节取摘要归档。

##2. owner决定的原始交接来源及角色分离

本作者直接收到的来源是**协调方本轮任务通知转交**，其原话关键信息为：专项owner `afb7a73e169c886dc` 已返回 `ACCEPT_FOR_BOUNDED_IMPLEMENTATION`，绑定V1+V2准确hash；窄采用§5 S0 wire、§2–4、§9 safe read/trace/session/audit，含trace在mode前窄例外；不签生产proof/闭包/整单READY。协调方指定本作者是API共享源唯一修改者，其余实例只读，并要求本次静态准备保留仍待QA/review状态。

未收到可直接引用的owner原始签署文件或其全文摘要；本地定向查找也未发现该专项owner决定文件，本作者不补造其原签/文件/hash，不把转交消息写成亲自取得owner原文。承载源如实标注 `BOUNDED_OWNER_ACCEPTANCE_RELAYED`。若需owner原始独立收据，协调方须另行提供/归档；本记录不能替代。当前追加仅反映该明确转交内容，无超出通知的角色授权推断。

作者 `a123495c6a8d4ceb0`、QA `ae23cf539a777bbe9`、reviewer `a89cc828af8aa0212`均为本轮实际实例映射，不要求恢复已结束历史原实例。原稿QA/reviewer REQUEST_CHANGES已由V2响应；准确V2和本次追加的独立结论仍待登记，未预设PASS或冒签。owner内容接受、非作者接受、正式承载生效与逐单工程准入分别登记。

##3.采用与不采用条款

承载条款版本 `GI070-SINGLE-KEY-CAS-CARRIER-20261122-1`，锚 `GI070-SINGLE-KEY-CAS-API-01`。采用范围只限已有 `retrieval/mode`：

- V2§2–4：媒体类型/严格输入、DTO运行时解码与同id/value/version+1关联、独立UI保存/reset/在飞/冲突/未知恢复；按V2§1绑定V1对应目标/path/DTO/错误及所需事务/审计定义，不脱离V1使用V2。
- V2§5：配置专属S0确定wire表、优先级、challenge和重复认证头拒绝；不更改040身份路由，不互换登录USER_DISABLED或旧guard存储错误。
- V2§9：集合安全省略目标、分页total一致；服务端trace转换及mode之前的安全诊断窄例外；会话代次失效所有晚到结果；同tx audit INSERT恰一RowsAffected；消费040 S09修后service/session，不用旧主目录apiClient覆盖已验修复。
- 有限优先级：§9明确更正→§2–5对应内容→V1对应未替换定义。V2§1组合导航、§6候选oracle、§7–8准入/未运行边界不升级为整篇采用或测试通过。旧API“wire未定/未来采用”仅在此范围给出已发生内容窄接受例外，正式承载差异仍待非作者接受；其余状态不变。

不采用/不宣称完成：全配置source-of-truth；既有core/reader重审或生产proof；实际mode/ingress/listener、JWT可信配置、scope传输、PG类型/唯一性/RLS/可见性、RR真实COMMIT、CAS双顺序与审计原子性；全部writer/角色闭包、排空/切流/安全回滚；拒绝审计策略；全局trace/session新协议；命令ID/ledger/查账/幂等、DDL、新endpoint或其它产品范围。不改040.02/.03及其它域，不新增正式required case。

正式GI-WO-070.01订单的implementation_authorized、HOLD_NOT_AUTHORIZED、direct dependencies、F-U01-03/F-API01-02、fixture/registry/ledger/receipt/READY均未改。独立离线adapter/decoder/UI切片按消费合同逐单准入，不被无关生产proof无限阻塞；专用真实PG持续授权不等于合同准入或生产证明。本作者本次不启动资源。

##4. 待复核与实际执行边界

下一步由原QA/reviewer针对准确V1+V2及API新bytes/hash/6880字节追加差异给结论，专项owner原始交接可取回记录待协调方补充。若出现退修，保留失败/差异并产生准确新版本重审，不能跨hash继承owner/QA/reviewer结论，不以作者改预期或降标准绕过。

本次只执行本地Read/定向rg、Edit和 `python3 -I` stdlib摘要/长度前缀检查，摘要断言exit0；未运行generator、业务测试、前端build/TypeScript或Go/Python编译。隔离测试NOT_RUN，0个业务用例，无测试DB/替身执行；真实PG、Neo4j、Milvus、Go/Python运行态及写入均未取证；生产未验收。未启动环境/服务/浏览器，未读.env/凭据、未联网安装、未触碰共享dev、未commit/push。文档静态核验不冒称生产闭环或READY。
