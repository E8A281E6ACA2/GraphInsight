# GI070 正式API窄追加定点QA及L0资产准备

2026-11-22；实际独立QA实例 `ae23cf539a777bbe9`；协调 `graphinsight-0d`。只核正式承载差异与已接受组合一致性，不重审旧API/core/reader，不冒签owner/reviewer或工程激活。

##1. 实测绑定

根路径 `/home/yuanhuan/projects/GraphInsight/`，文件均为工作树字节，非PR/已提交交付。下表由本轮python3 -I标准库重算，exit0：

| 对象 | bytes | SHA-256 |
|---|---:|---|
| docs/system-redesign/API_DATA_CONTRACT.md整体 |82781|0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab|
|该文件byte[0:75901]旧前缀 |75901|fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df|
|该文件byte[75901:]追加 |6880|5c3babc5a232548e286f8ed47708479fb31d68a79de20ee37aba4a544e0e4b1b|
| prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md |20701|b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b|
| prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md |34118|847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79|
| prep08/GI070_SINGLE_KEY_CAS_FORMAL_CARRIER_DELIVERY_20261122.md |6357|5cf27b1da5ab52093112d2e00d825aa7d0f1bf61ee2798b013dc18f985d6acb7|
| prep08/GI070_SINGLE_KEY_CAS_FORMAL_CARRIER_REVIEW_20261122.md |4943|d4972cc92da35e854554d0e0433ed1d6af8a5fe9ecfac0f8845eb1b749571a94|
| prep08/GI070_SINGLE_KEY_CAS_EXECUTION_QA_PLAN_V2_20261122.md |14549|2c05f1dca0196c0353325fda576a874c6cae4d43a7bcd271783e4bb2c33bbd3b|

prep08表项完整前缀为docs/system-redesign/。前缀摘要等于本QA先前已核的旧API整体摘要，assert通过，确认旧75901字节未变；V1/V2仍原摘要。原QA/计划记录不覆盖、不回标新API摘要。

##2.结论及定点核对

**ACCEPT_BOUNDED_CARRIER_APPEND（承载差异级静态QA接受）。** 新追加第290–309行与本QA已接受V1+V2组合的有限范围、优先级及预期一致，未发现新的承载阻塞。不是业务测试PASS、owner原始receipt、完整订单READY或生产签收；协调方依独立准入材料另作实际激活决定。

核对事项：

1.仅retrieval/mode，准确引用V1+V2，不脱离V1使用V2；V2§9明确更正→§2–5→所需未替换V1定义，与组合规则一致。§6–8导航/oracle/准入未被升级成测试事实。
2. raw正int4、四值、严格JSON/媒体类型、DTO/回执id/value/version+1、无upsert/无版本降级均保留；Q1–Q3修订未缩水。
3. S0专属wire及challenge/重复Authorization拒绝不覆盖040；trace转换早于mode是安全响应窄例外，不改变后续授权顺序。随机失败无trace且零下游，未误写为旧时间fallback。
4. 非权威集合固定省略目标，COUNT/SELECT共同排除且分页前完成，其他字段不被目标异常拖垮；准确/retrieval路由，不造/all。
5. session晚到与旧401/所有共享更改仍按完整V2守卫；必须消费S09修后组合并回归，不继承旧PASS。旧PUT清共享缓存反例仍有效，不因承载简写免除。
6. 同tx原子成功审计与RowsAffected恰一、可信actor/trace及NULL字段未改变；拒绝审计仍不作存在/失败策略断言。实际PG事务、角色/触发器/所有writer闭包未被文档接受伪装已证实。
7.订单implementation、required case、direct dependencies/fixture/receipt/READY未被本次差异改写；纯离线切片不等生产证据，合成PG不要求先完成全生产闭包。

owner来源仍是承载明确标识的协调方转交，不是本QA取得原签；本次接受只确认如实承载和内容一致性，不补造原始采用收据。review结论与本定点判断一致，但本QA实际独立核摘要/差异，未以reviewer接受代替核验。

##3. L0独立输入/断言资产准备

仅新建 `docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_L0_QA_CASES_20261122.json`：11194 bytes，SHA-256 `84e5d728d2e97d3d481bab3f97e689861fe6be89079e181921d416faedc6a9e6`。本轮仅标准库JSON解析/摘要，exit0；**不是测试执行**。

该JSON是供稳定实现接口绑定的详细独立输入/断言资产，不是假装已有可调用Go API或已实现runner。implementation_binding/runner_binding均null；未臆造函数签名、错误类型或源码锚。收到稳定接口后另建独立Go测试/harness版本，不改原预期绕过失败。

包含5组严格body输入（每条独立展开）、3组媒体类型/门优先级、4组raw分类/基数/版本上限，以及10组未接线database/sql adapter脚本场景：正常/同值、stale/缺行、Begin/锁/UPDATE失败、audit Exec/nil/RowsAffected0/2/error、Commit未知及清理错误。断言有调用次序/参数/同tx审计、错误映射、失败零Commit、无upsert/COALESCE、RETURNING关联及敏感字段不泄露。禁止只比较测试自造expected输出；需要真实调用被测实现和独立driver记录、意外调用失败、脚本耗尽检查。

资产的status/error_code仅纯映射预期，不代表实际HTTP执行；脚本Commit错误仅adapter知识边界，不证明真实PG提交/回滚。数据库约束无法表达的坏raw类型用纯分类或Scan错误，不改schema造证据。部分动态输入展开放在harness绑定阶段登记精确数量，目前不报用例通过数。

已收到协调消息称L0准入范围由非作者reviewer接受；本QA不冒充重新审过该准入文件，不据此自行激活实现。稳定接口到达后可按实际范围准备独立执行测试，无需等生产/PG环境；实际执行仍绑定准确实现/runner/toolchain及协调工程准入。

##4. 实际动作与未运行边界

Read正式追加、交付及review记录；python3 -I读取字节、核前缀及hash并解析新QA JSON，均exit0。只新写本QA载体及L0输入资产，不改正式API/V1/V2/旧计划/业务代码。

业务执行NOT_RUN（0项业务结果），未编译/构建/运行Go或TS；未启动数据库、服务、浏览器；PG/Neo4j/Milvus、Go/Python运行态均未取证，写入零。未读.env/凭据、联网安装、触碰共享dev、commit/push，无生产闭环。环境健康、静态hash及JSON解析均不计为CAS验收。
