# GI-WO-070.01 无接线授权分类核心：C-AUTH/C-DATA 专项裁决建议

日期：2026-11-21。状态：`OWNER_DESIGN_RECOMMENDATION_PENDING_INDEPENDENT_QA_REVIEW`。

本实例依据本次实际专项派单提出窄范围设计签收建议，不冒充 Authz V3 原作者、既有 owner 签收人或平台账户。实例 ID由协调方依据实际调度记录登记；本文件不编造 ID。作者、后续 QA、reviewer 必须是不同实例。本文件没有独立 QA/reviewer结论，不签发 receipt，不变更正式 READY，不授予本实例编码权限。

##1.结论与准确基线

**可以在正式 GI-WO-070.01 内形成有独立价值的无接线纯核心，但仅建议接受为待独立复核的内部子切片，不是正式070.01 完成或当前即可编码的裁定。**价值在于把完整物理行上的关联、异常优先级、非目标例外与时间比较固定为可离线反例验证的确定性分类；未来可信 adapter 必须复用同一分类规则，不能另写一个宽松授权器。本切片没有可用的生产授权入口，不能靠合成 facts 开启配置读写。

正式订单 `docs/system-redesign/requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json` 第1819–1893行：标题仍为“配置写→版本冲突/脱敏”，必需 case仍为 `F-U01-03`，层级与状态不改。其 direct dependencies 为 N-010.04/N-020.01/N-030.01/N-010.01；父包仅导航。拆出内部算法不删除这些正式依赖，不替代 required CAS 验收。订单当前原始 SHA-256：`5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc`。

实际读取并核对的设计输入：

|输入（仓库相对路径）|SHA-256|
|---|---|
|`docs/system-redesign/API_DATA_CONTRACT.md`|`2eaef3bf9b88b60a6d825e30da55ce513c919281c316f469ea30bc7f7e4ba335`|
|`docs/system-redesign/prep08/AUTHZ_DATA_COMPLETENESS_DECISION_V3_20261121.md`|`082a965ce774cedf33d60b4447f914e2644370668dc27a4176d7612b972b01b7`|
|`docs/system-redesign/prep08/CONTROL_OWNER_DECISIONS_V3_20261121.md`|`9fd9d6a2cbff8ca046050c736442b521afa68fd4871dcd08f25b7aa4ef26a9c8`|
|`docs/system-redesign/prep08/CONFIG_MODE_SNAPSHOT_DECISION_V4_20261121.md`|`df2605841b538c9a56d143c46bfda7dca7920c8bb7865bbeaffa12dfe6d60cdf`|

另读 AGENTS.md、ENGINEERING_WORKFLOW.md、DEVELOPMENT_PLAN.md 对应前置、OWNER_DECISION_COORDINATOR_DISPOSITION_20261121.md 全文，以及 Authz V3 明确继承的 V2/V1分类条款。协调文件接受的是后续合同修订的设计输入，不是正式合同签收。API 配置追加区 §2.1–2.4仍明确候选性质；040有效身份签收明确不含配置，不借用其 receipt 或 wire。

##2. 精确输入、输出与信任边界

以下为内部语义接口建议，不是 HTTP/JSON DTO、新万能 service 或现有接口事实。

###2.1纯分类的输入

`classifyConfigFacts(facts, fixedPermission) -> Classification`。

- `fixedPermission`只能由服务端静态调用点选择 `config:read` 或 `config:write`；建议用两个内部常量/封闭枚举，不支持任意 permission 字符串、caller scope、caller clock 或 CheckPermission结果。其它值为 INDETERMINATE，不作权限扩展。
- facts绑定一次内部读取上下文、认证后的正整数 U、同一 S0 权威有限带时区时刻 t0、该次 P；不是调用者任意填写的身份/时间。S0 唯一 active 主体的建立属于 adapter/认证层，不在本切片实现；输入缺失、归属不符或不确定为 INDETERMINATE，不猜401。
- B 原始物理行序列：`id,user_id,role_id,scope_type,tenant_id,project_id,kb_id,expires_at`。
- R 原始物理行序列：`id`。
- E 原始物理行序列：`id,role_id,permission_id`。
- D/S4 与 D/S4b 两份原始物理行序列：各为 `id,code`。不得预先去重、仅传 grant、折叠 NULL/空串、清洗 scope/code、过滤过期或转成只保留赢家的 map；同一物理行在 S4 和 S4b 各出现一次不是目录重复。
- 各字段必须能区分 SQL NULL、合法值和解码/类型失败；不能以零值替代失败。expiry 的语义域为 SQL NULL、有限带时区时刻、不可解析/无穷/无时区等非法状态；不要求本切片猜 PG 原始文本格式。adapter 的实际类型与精度映射以后签收，不引入新的 timestamp wire parser。
- 按 S0/S1/S2/S3/S4/S4b 保留阶段状态、精确谓词/键域及同一内部读取关联。阶段为完整成功、由前一完整阶段证明空键域而跳过、失败或不完整；缺失/未知默认不完整。跳过须指明前序完成及空键域，不能把未读当空。S4及始终包含 P 的 S4b目标目录检查不得因无绑定而省略。

阶段/事务及数据源“证明”不是上述字段就能自证的事实。为了离线覆盖失败，测试可合成各状态；这些输入都标注 synthetic，仅证明条件算法，绝不是权威读证明。

###2.2事务相位与输出：不把纯结果当授权能力

`Classification`仅为三值 `ALLOW | DENY | INDETERMINATE`，不返回坏行、角色/目录细节、配置值、HTTP envelope、trace或审计。允许包内诊断枚举，但不是新增对外机器错误码。输出不包含可回灌的授权 token。

必须区分**事务内暂定分类**与**允许消费的授权结论**，以保持 API §2.2“读取、证明和分类同一RR事务内，且收到正常COMMIT明确成功才可消费”不变：

1.未来 adapter 在同一只读 RR事务内完成 S0–S4b、证据验证和纯分类。此时分类只是暂定值，不可调用配置下游；本切片不实现事务。
2.只有未来可信 adapter 收到该同一事务正常 COMMIT 明确成功，才能交付内部 `CompleteCommittedFacts/decision`受控引用，将暂定 ALLOW/DENY作为可消费结论。该引用绑定 U/P/t0、不可变原始 facts 与分类、一次请求/读取上下文，不能用跨请求缓存、字符串ID相等或序列化副本重建。分类发生在事务内，不移到 COMMIT之后；也不要求 COMMIT 后重新查询。
3. adapter 的失败出口为 `Unavailable`（缺阶段、扫描/迭代/close失败、权威/可见性/非空物理证据缺失、快照不一致、ROLLBACK、COMMIT失败/未知等），不交付完整引用；统一授权 INDETERMINATE，丢弃全部本次facts。合成输入中的 pending/failed/unknown/rolled-back commit 状态也必须使“消费检查”不可获得 ALLOW/DENY。pending 状态下可以测试暂定分类，但不能报告有效授权。
4. 本切片仅实现建议中的纯条件分类及离线相位反例，不实现上述引用的真实发行/证明验证、RR、COMMIT或 production adapter。不能新增一个 public `complete=true, committed=true` 构造器伪装完成边界。未来 production 路径只准可信内部 adapter产生受控引用；HTTP/header/query/JSON不能构造，测试工厂仅在测试范围，不进入生产入口。

所谓“完整且确认commit的facts证明”**只能来自未来经过独立审查和环境取证的可信 adapter**：证明精确键域、同一快照、EOF/Scan/迭代/关闭正常、权威源和实际有效读角色可见性、PK/物理行定位、归属键全域非空整数证据以及字节比较；并明确收到同事务COMMIT成功。纯函数只能检查已交付行中的矛盾与状态，无法发现被隐藏/省略的行或证明数据库提交。即使客户端发送全部正确字段、hash、snapshot ID或“commit成功”，也不构成上述证据。没有可信 adapter 时无可消费的生产授权，不能以离线核对代替。

###2.3 外围响应不在切片内

DENY 与 INDETERMINATE 分别承接候选403 PERMISSION_DENIED与503 AUTHZ_POLICY_UNAVAILABLE的策略含义，不实现/签收 HTTP wire。身份失败、GET DTO/缺行/store错误、trace、mode、scope transport/middleware优先级全不由此函数输出。只读授权 COMMIT未知不是配置写 UNKNOWN_COMMIT。

##3. 算法裁决与已存在语义

采用 API 配置追加 §2.2、Authz V3 §2.1–2.4及其明确继承的V2/V1，不新发明集合语义：

1.先检查输入/阶段适用性及完整性；验证所有 U可达 B→R、E→D 的物理身份与关联、E主键及 `(role_id,permission_id)`唯一性。role_id/permission_id单列重复不是重复边。目标P目录即使无binding也须唯一存在。
2. D code必须精确ASCII小写 `resource:action`，每段 `[a-z][a-z0-9_-]*`、总长≤100字节。S4b按P及所有已解析可达code验证准确唯一及ID对应。坏code、目录缺失/多重身份、悬空或任何可达重复edge优先于有效grant，一律INDETERMINATE。
3.只有完整边闭包证明role无P，才排除其binding的P特定scope/expiry语义分类；物理主键、归属、可达边/目录结构仍须验证。非P role的binding逻辑scope-key重复不污染P，但非P edge重复仍污染。这不是“忽略一切非目标数据”。解码失败不能通过该例外洗成非目标事实。
4. P相关binding逻辑键为 `(user_id,role_id,scope_type,tenant_id,project_id,kb_id)`；仅键比较中SQL NULL与零长度串同无值，不trim/不折叠大小写，expiry不属于键。不同物理行同键即INDETERMINATE，即使某行已过期。
5. P相关scope只取原始 `global/tenant/project/kb`。global三个局部ID只准NULL/零长度串；纯空白也不是空值。局部scope对应ID须非空非纯空白；另外两字段可承载上下文，但非空纯空白字段非法。这是继承Authz V1 §3.4，不是新设计。合法局部路径永远非global grant，不查局部资源，也不提升权限。
6. P相关expiry仅NULL或可解释有限带时区时刻；NULL永久有效，`expiry > t0`有效，`expiry <= t0`过期。不用系统当前时间、caller时间、宽限期、rounding或第二次取时；不在同次分类中把运行耗时带入。全体异常检查通过后才以至少一个有效global P路径得ALLOW，否则DENY。

**expiry边界已有被协调接受的候选设计依据**：Control V3 §1.1、Authz V1 §2/§3.4、V2 §3、V3 §3及API §2.2一致规定严格大于，同值过期；V3还给出自然过期新请求oracle。用户已授权对应合同修订，不需要新增产品语义决定；但这不等于配置合同已正式签收。精度截断、无时区补时区、无穷timestamp处理不能自由猜测：离线域按有限带时区精确时刻比较；未来PG类型/精度适配未签不得接线。没有证据支持撤权抢占在途请求、grant缓存TTL或read隐含write，均不实施。

##4.逐项消费前置，不以整包作门槛

|正式direct前置|纯切片实际消费的准确部分|本切片不消费及原因|
|---|---|---|
|N-010.04 / C-AUDIT（DEVELOPMENT_PLAN §N-010.04，API追加§2.4，Control V3 §4）|动作级责任边界：分类不是业务成功，不产生配置变更成功审计；拒绝审计保持NOT ASSERTED，不能泄密|不写审计、不决定拒绝审计字段/耐久转交/fail策略、不做CAS成功原子审计，故不需要这些运行机制来验证纯分类；正式070整单仍需该依赖|
|N-020.01 / C-DATA（计划§N-020.01，API追加§2.2）|B/R/E/D/S4b物理行投影、字段NULL/非法状态、关系/逻辑重复、完整域vs失败、t0/expiry、暂定分类及COMMIT成功消费边界|不消费配置version列、目标category/key、writer closure、真实schema/RLS/约束证据生产、迁移/DDL、PG事务实现；这些均属未来adapter/CAS启用门，不靠合成数据宣称完成|
|N-030.01（计划§N-030.01）|离线合成输入、无DB/服务/端口/出站/凭据，测试与真机分层，固定版本与命令/exit、可回滚无副作用边界|不启动临时真实PG、不测试Go/Python联调或监听、不用共享DSN；无需为纯函数建立真实栈。未来离线测试仍须独立QA冻结输入与资源范围，本实例不运行|
|N-010.01 / C-API（计划§N-010.01，API追加§2.2/§2.4）|输入输出边界、固定P、三值分类、授权策略与wire分离；保留既有API不变，不新增HTTP消费点|不消费GET path/DTO/trace及身份wire映射、PUT body/CAS响应；其未签不妨碍内部三值算法设计，但阻塞相应路由接线，不能借040身份签收代替|

这些是本专项对“消费哪些部分”的建议，不是宣告任何producer完成、豁免正式direct dependencies或重开收据链。C-AUTH为此窄算法提供专项语义输入，不偷偷改正式070 producer列表。须由后续准确版本的独立QA/reviewer确认子切片合同与冻结离线验收，再由协调方按实际权限决定逐单就绪/实施；本文件没有该决定。

##5. 正常、异常、恢复oracle（设计，全部未执行）

合成基例：U=7，P=read，t0=`2026-11-21T00:00:00Z`；B101=(7,role11,global,NULL,NULL,NULL,NULL)，R11，E201=(11,31)，D31=read，S4b准确对应；必要阶段完整，消费相位明确commit成功。下述每行独立变更，无隐含额外grant。

|输入|纯分类/消费预期|
|---|---|
|完整基例；P改write但只有read边|分别ALLOW、DENY；read不隐含write|
|无binding且前序证实空键域；P目录仍唯一|DENY；S2/S3可有证据地跳过，P目录不得省略|
|基例另加不同role的合法局部P及过期global P|ALLOW；仅剩后二者DENY|
|仅global P，expiry分别<t0、=t0、>t0、NULL|DENY、DENY、ALLOW、ALLOW；>的例子可用t0+1s，不假设数据库最小tick|
|基例加P相关坏scope/矛盾global局部ID/非法expiry|INDETERMINATE，即使已有grant|
|基例加同逻辑B不同物理ID，NULL改空串且expiry=t0|INDETERMINATE，不先删过期行|
|基例加完整非P role，其B逻辑scope-key重复但物理ID各异|read ALLOW；把该role的非P edge重复则INDETERMINATE|
|基例加可达悬空/坏code/重复edge；或S4b发现域外同code另ID|INDETERMINATE，不以“非P”排除|
|目标目录缺失，哪怕无binding；物理ID重复；归属不符|INDETERMINATE，不当作无grant|
|基例但任一必需阶段缺失/截断/失败、混读、证据缺失；空slice但完整性未知|INDETERMINATE；不得报告完整DENY或授权ALLOW|
|暂定ALLOW或DENY后commit pending/failed/unknown/rollback|无可消费ALLOW/DENY，消费检查INDETERMINATE；不是配置写UNKNOWN_COMMIT|
|仅caller JSON声称complete/committed，或旧请求句柄/ID字符串|不能构造可信生产输入；无授权能力，不以字符串相同放行|
|失败后以新的合成读取上下文重建全部facts、t0及commit成功；G存在/完整无边|分别ALLOW/DENY；不得复用失败部分facts或自动重放配置写|
|自然过期：独立A/B合成上下文，t0(A)<expiry<=t0(B)|A ALLOW、B DENY；这只测时间条件，不声称真实RR/COMMIT证据|

所有用例要求确定性、无I/O、无配置值读取/写入及成功变更审计调用；不新增UI。恢复指新输入重新分类，不修复坏行、不补global、不补目录、不fallback。正式F-U01-03真实PG竞争/旧version验收保持NOT_RUN，不被此表覆盖。

##6.复用位置、未决与交付边界

复用目标限正式订单已有 `go-backend/internal/adminstore/`责任域，未来选一个内部纯分类函数及最小facts类型，测试同包；不新增通用授权service，不改通用CheckPermission。最终具体文件由实施交接确定，本次不创建代码文件。

静态代码核对：`go-backend/internal/adminstore/client.go` 的 RbacBinding/RbacRole/RbacPermission可参考现有命名与time类型，但外部DTO不能无损表示所有NULL/解析失败，也不含阶段/证明，不直接冒充facts。该文件findActiveUser（644–663行）LIMIT1、userPermissionBindings（666–705行）INNER JOIN/COALESCE/expiry过滤不可作为本核心加载器。不为复用而保留其信息损失。`rbac_bindings.go`只作既有mutation边界定位，不调用其scope归一化作为存量事实分类。

**本次未发现必须另发明的核心分类产品语义，故不以泛化“待架构确认”否决纯逻辑切片。**仍开放而本切片不消费的是可信adapter的实际证明/构造与请求绑定实现、PG类型精度/可见性/物理约束实证、正式配置wire、mode启动入口、CAS/目标键/writer closure/审计与迁移。它们不得因本裁决变READY；后续若实现者需要新语义而非此处既有条件，退回具体差异，不能自行补齐。接受本建议也不签收整个API SHA或070整单。

本次唯一新增此文件；未改正式源、fixture、registry、ledger、READY、代码或既有文件，未重开receipt发行链。工作区只读HEAD短锚=`5291ecd`；本文件未提交，不以该源码提交号冒充本文件交付版本。

验证/审计：仅只读文档/代码、文件hash及字节核对；未运行应用、build、generator或测试，测试入口/exit不适用。一次`python`只读JSON检查因解释器不存在exit127、另一次`python3 -I`只读片段语法错误exit1，均非测试结果。隔离测试0次，无数据库或外部服务替身执行；真实PG/Neo4j/Milvus/Go/Python运行态与写入均未取证；生产未验收。无真实DB/服务/监听/凭据/.env/共享dev/外部计费操作，无commit/push/发布。已知风险是候选算法被误当完整授权或误用客户端自证，本文件的无接线、暂定/消费分离及未来可信adapter门禁止此用法。准确原始bytes/hash随交接回复提供，QA/reviewer仍待独立结论。
