# GI070 单键CAS V2独立QA复核

日期2026-11-22；实际QA实例 `ae23cf539a777bbe9`，非作者；V2作者 `a123495c6a8d4ceb0`。协调会话 `graphinsight-0d`。仅静态合同复核，不改V1及原QA/review记录，不签owner/reviewer/生产准入。

##1. 输入及结论

根目录 `/home/yuanhuan/projects/GraphInsight/`；HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`仅工作树来源锚。所有下表本轮python3 -I标准库重算，exit0。

| 输入（相对根） | bytes | SHA-256 |
|---|---:|---|
| docs/system-redesign/prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md |34118|847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79|
| docs/system-redesign/prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md |20701|b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b|
| docs/system-redesign/requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json |105610|5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc|
| docs/system-redesign/requirements-release/FORMAL_REQUIREMENTS.md |13561|1ec7014f21ec3ede0083e8fef31061a79938dee3bace66524c50d87a7235a7e1|
| docs/system-redesign/FAILURE_FIXTURES.json |477326|554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e|
| docs/system-redesign/API_DATA_CONTRACT.md |75901|fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df|
| docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_QA_20261122.md |14710|7e0c0784f0d40f7ae618959e02289c1cb86714bb7d16d6f95ea503a5e09ede57|
| docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_REVIEW_20261122.md |16698|43a941d07db7e99517eb79307e7035a57781dbfbb9b4cc537a9760808aec0567|
| docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_EXECUTION_QA_PLAN_20261122.md |18524|62b40f83fc3fc0980a4824b35530dfd7b7e51a07de3639abbed7434d426b4dbf|
| docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_QA_PLAN_REVIEW_20261122.md |6885|41fa7310fd6882def0704f7d7d226e2638c70d42f3ffbae59fff48108ff1ee8f|
| docs/system-redesign/prep08/GI_WO_040_01_SOURCE_HANDOFF_INDEX_20261121.md |8479|e6a1ea943d64de1a92743a3585d8f23dc08e512c77c459cb6adf4c7979e3812a|

V2实算与交接一致。绑定的是V1+V2组合，不是只读V2即抛弃原稿。

**结论：DESIGN_ACCEPTABLE_WITH_LAYERED_ADMISSION（静态设计级接受）。Q1–Q3在本组合版本得到明确修订，设计缺口核销；R1–R3从独立QA视角具备可实施oracle，不代原reviewer签核销。未发现需再退作者的具体阻塞合同问题。** 此结论不是业务测试PASS、完整工单READY、receipt、正式合同生效或生产签收。V1 REQUEST_CHANGES仍保留为历史准确结论。

##2. 定点核销与新增规则复核

| 问题 | V2处理及独立判断 |
|---|---|
| Q1 | §4.1–4.3明确独立状态、全页reset只操作其他配置并改文案；在飞时选择/保存/刷新/丢弃均禁用且handler再检查；显式丢弃须确认且只GET，UNKNOWN保持。原先reset/后编辑歧义已消除，设计核销。 |
| Q2 | §3专用nullable DTO及运行时校验；HTTP/code/message/时间/trace、目标flags、字段白名单，PUT必须同GET id、同sent value、expected+1；坏回执按UNKNOWN，GET坏回执只读失败。明确不用回执授权下一次写，设计核销。 |
| Q3 | §2唯一Content-Type实例，JSON及至多一个utf-8 charset，重复参数必须保留证据后拒绝；其余400 INVALID_BODY、零配置查询；非法UTF-8也拒绝，门关闭先503。可形成唯一异常oracle，设计核销。 |
| R1 | §9.1固定省略所有非权威管理集合里的目标行，COUNT/SELECT共同谓词且分页前排除，非法目标不能进普通scanner；类别无mode不触发默认。精确已有/retrieval，非虚构/all；不拖垮getAll其他分类。解决V1安全读旁路，仍需实现/生产入口闭包取证。 |
| R2 | §9.2明确受控入口早于通用Trace/日志/mode/auth：丢弃所有外来trace，crypto/rand16bytes→32hex，私有context单一来源；随机失败先503且无trace/零下游。此条在明确范围内优先于§5的mode顺序，因此不是“mode必须先于随机生成”的自相矛盾。外来头修改不得改变audit trace；离线可验证，不以生产ingress证明统一阻塞其实现。 |
| R3 | §9.3绑定实际可取回S09修后overlay，session generation+凭据+挂载+序号，A→B→A不复活旧请求；旧success/error/finally与401均在任何共享状态变更前守卫。不是只在组件catch拦截。限定共享客户端最小兼容补丁、原040回归，具备可执行oracle。 |

### S0 wire独立反例推导

核对当前 `go-backend/internal/httpserver/admin_jwt.go:61–124`、`authz_middleware.go:247–260`，以及先前正式§2.1/2.2次序与reader边界，不重审core/reader：

- `Authorization: Basic x`、`Bearer`、仅空白按提取失败401 UNAUTHORIZED；`Bearer x`提取成功后验签失败401 INVALID_TOKEN，不能混为缺凭据。
- 两条Authorization（包括相同token）或合并多凭据按V2明确新增防歧义规则401 INVALID_TOKEN，不能Header.Get择一；mode缺证仍先503且JWT0。
- 坏签名同时过期是INVALID_TOKEN；签名/claim合法且exp等于验证时钟才TOKEN_EXPIRED。S0零行或唯一inactive也是INVALID_TOKEN，不借登录USER_DISABLED。
- 两匹配全inactive或active/inactive混合，即使scope坏，也503 AUTHZ_POLICY_UNAVAILABLE而非先401/400；唯一active且scope坏才400 INVALID_SCOPE。后段EOF失败/类型不明不能靠前行inactive提前拒绝。
-401精确message依§5表、带WWW-Authenticate: Bearer；503不带challenge，data仅error_code，无subject/细节。RR授权提交不明确仍不得进入配置事务。随机源失败则更早503 ADMIN_STORE_UNAVAILABLE、无trace、JWT/S0/配置0。

这些是版本化候选选择，有源码/正式约束来源且无内部冲突；仍待C-AUTH/C-API准确签收，不能称旧guard原样合规。

### 新增接口关联反例（非required IDs）

1. PUT收到合法目标但错误id/value/跳版/updated_by:null/非法日期/额外description，均不能清草稿；HTTP200/code503或trace矛盾仍UNKNOWN。GET同输入只失败禁写，不造写UNKNOWN。
2. 服务端随机失败响应虽然是可验证503 ADMIN_STORE_UNAVAILABLE且无trace，不把它误当成功trace缺失或UNKNOWN；只有成功必须有正式挂载有效trace。可验证失败与不可信代理503分开。
3. 分类目标非法而独立GET503：分类仍正常且无目标，其他字段正常；GET失败不能由分类缺项/default补基线。分页过滤仅目标得到items=[]/total0，不读取目标value/description。
4. 已生成trace后mode401/403/503均用同一context；外部header后来改写不改变envelope/audit，日志无原值。随机源失败先于mode，不能泄露原头。
5. A旧PUT成功经共享Axios响应拦截器时也不能清B的共享缓存；不仅组件state须守卫。当前S09 overlay的成功拦截器无会话门就clearAdminReadCache，因此需按V2§9.3最小补丁并回归，不是已有overlay天然满足新规则。

##3. 实际overlay与实施差异证据

本轮核repo内 `docs/system-redesign/prep08/gi040-offline-evidence-20261121/source-overlay/`：manifest.json3202 bytes / `b1647ad68d5046122fc3da1236594877b5ffd60abc3d25c7ab06081b4fc22e41`；files/frontend/src/services/adminService.ts32959 bytes / `be7dfaab565b59014301fb96cece3ce14c609962395e1c0f5e47f046b3332d48`；adminSession.ts2111 bytes / `ab29a30bb3ed35112a918f209d1b96fdf28706d4ac081d3ac9fece4dd7b22357`，与V2绑定相符。只核这些字节/manifest JSON，不冒称重验全部12文件或旧测试。

已Read修后service:73–105，旧401有epoch守卫，成功响应对非GET仍无代次门清缓存；V2明确要求所有共享变更先校验并允许最小补丁，因此这是后续实现必须覆盖的差异，不是合同漏项。§9.4也明确原audit helper缺RowsAffected，0/2/nil/错误均回滚零Commit，不能原样复用即宣称满足。

##4. 准入与执行边界

-离线实现：对所消费组合合同与直接依赖获得版本化采用/逐单工程准入后可做，生产writer闭包/真实ingress不是这些纯离线切片统一前置。QA静态接受不是实施授权。
- PG-only：独占合成库、准确runner/schema/副作用/最终化证明及工程准入；不用所有生产部署闭包作为adapter测试前置。不再将逐次PG用户许可列开放问题。
-正式F-U01-03：仍PORT_WITH_REAL_PG / BLOCKED_DECISION / NOT_RUN；实际HTTP端口资格、双顺序、锁/原子audit/无越界及清场全具备才单列判断。生产接线/全量角色与writer闭包、正式owner签收另门。

已新写执行计划V2落实本版本具体预期与计划review冻结要求，旧DRAFT1不动；执行计划本身仍须非作者复核及runner准确seam/源码锚交接。

实际工具仅Read/rg/find/git rev-parse、python3 -I标准库hash/manifest解析，exit0。隔离业务测试NOT_RUN（0项），真实PG/Neo4j/Milvus、Go/Python运行态均未取证，写入零；没有浏览器/服务启动、构建/TS检查、凭据/env读取、联网安装、共享dev、commit/push。无PR head/base或实际业务测试SHA；无生产闭环。只新写本V2 QA记录及V2执行计划，不改业务/合同/原记录。
