# GI-WO-070.01 无接线 SQL reader：专项 owner 窄采用建议

日期2026-11-21。版本 `GI070-OFFLINE-READER-AUTHDATA-20261121-1`。

##1.决定、实际职责与边界

本实例续任协调方实际委派的C-AUTH/C-DATA专项owner，不冒充原owner或C-API。**采用下述内部SQL读取/类型映射的窄合同，建议作为下一离线切片；不是READY或实施准入。**须经独立QA/reviewer及C-API对应窄落版后，协调方另行决定准入。本次只新增本文件，不改正式源或代码，不重开receipt机制。

已读 `GI040070_BOUNDED_COMBINED_CANDIDATE_DECISION_20261121.md`，承认其 `ACCEPTED_BOUNDED_OFFLINE_CANDIDATE`，不重新审查已接受纯核心或组合。当前API原始SHA-256为 `c859a84125dcb966da061531aa453adbbb899158652f2d62656bdaaf5729375a`；其第260–272行现有纯核心窄采用**明确不包含reader/实际类型/PG事务**，不能直接拿旧准入编码。

独立价值：钉住查询不丢物理行、参数键域、SQL值解码与游标/事务失败的适配合同。下一切片仅以离线scripted database/sql driver验证这些控制流，另可离线调用本地pgx codec验证映射；不创建真实PG连接/DSN，不读配置或凭据，不调用生产Client.New，不接handler、mode、JWT、配置值或CAS。不是“用fake证明数据库”。

没有发现必须另裁的产品语义。缺少的是**真实来源类型、schema/比较/约束/可见性及事务证据**，不阻塞这一无接线条件适配器，但仍阻塞production reader/证明发行/配置接线。本决定将实际允许的类型明确限制，不猜部署类型，不把timestamp无时区解释成某默认时区。

##2.已读证据与适配位置

- `go-backend/go.mod`固定pgx/v5 v5.7.1、Go1.22；SHA `30a155b386a7de860e4844b1f5e8c63df637e433deb4c82f7e514417d140eda2`。
- `go-backend/internal/adminstore/client.go`，SHA `62298b66c97cb873bd9242e58d59969a9dcebbd50bfe13f8251d365659412169`：已有database/sql及pgx stdlib导入；findActiveUser的LIMIT1、userPermissionBindings的JOIN/COALESCE/expiry过滤不复用为reader。
- `jobs_test.go`，SHA `d4098deede171b62c3f1912e04874e8e19a3336c7b23ba1377643ff426faf419`的jobrecorder仅拒绝DB触达，不是多阶段读取模拟器；可沿用stdlib driver测试方式，但不能把现有用例当reader覆盖。另读client_test.go的通用权限测试，不继承其空scope/fail-open语义。
-只读组合快照 `/tmp/gi040070-combined-ada8c104-n56MS1/go-backend/internal/adminstore/config_authz_facts.go`了解接口，未改/重审。其context是同一内部指针，阶段包含ids/codes、EOF/scan/iterate/close以及authoritative/visible/physical/nonNullKeys/exactBytes条件；这些不是现存可信证明。
-读 `CONFIG_CAS_SCHEMA_PREFLIGHT_20261121.md`及既有Authz V3物理非空/可见性要求。ORM的timezone=True、CAS预检或成功EOF都不证明真实授权表类型/约束；不运行带清理/建表副作用的初始化或迁移。
- 使用已存在的本地模块目录 `/home/yuanhuan/go/pkg/mod/github.com/jackc/pgx/v5@v5.7.1/`，未下载：`stdlib/sql.go` SHA `f6edacfbbdb04eb11cc257df060b510d31dcef100f339890b5dfb47ca28c3975`；`pgtype/timestamptz.go` SHA `f9e4f78d43696081290b450983b95ea4e98e4046b392c381f3c0a6f5045e8913`；`pgtype/timestamp.go` SHA `73291b8248476c48cf1dae9ad034d327cbad9e5396583daa768b154765d08c9e`。

后续实现位置仅既有adminstore内部reader及同包离线测试；不新增通用service，不改已接受分类规则。生产构造/调用点不存在于本切片交付面。

##3.查询与参数：精确合同

输入仅内部已验证认证标识subject、固定P=read/write、ctx、受控事务依赖；不接受caller U、scope或时钟。subject对应既有email OR username映射，不trim/改大小写；实际数据库比较与唯一性不在离线自证。S0不解析JWT。所有表名/列名为代码常量，不由输入拼接；本切片SQL使用下列既有关系名，实际schema/search_path/权威实体定位仍未证明，生产不得据此开放。

SQL模板如下。`I(n)`不是SQL函数：展开为确定性升序去重域的`$k,...`参数列表；n=0时只按下述规则跳过或省去OR的ID分支，不生成空IN。仅占位符个数由键域生成，所有ID/code内容均绑定参数，不插值、不动态表名。不用数组参数以避免database/sql数组编码形成另一个未签边界。

|阶段|SQL投影及谓词|参数/完整域|
|---|---|---|
|S0|`SELECT id,is_active,statement_timestamp() AS t0 FROM admin_users WHERE email=$1 OR username=$1`|$1=内部subject。QueryContext遍历全部匹配物理行；不LIMIT、不预筛active，不QueryRow择一|
|S1|`SELECT id,user_id,role_id,scope_type,tenant_id,project_id,kb_id,expires_at FROM admin_user_role_bindings WHERE user_id=$1`|$1=唯一active主体U的int64。保留所有scope/expiry/重复行|
|S2|`SELECT id FROM admin_roles WHERE id IN (I(n))`|$1..$n=全部B引用的合法正整数role域；不因role查不到而缩域|
|S3|`SELECT id,role_id,permission_id FROM admin_role_permissions WHERE role_id IN (I(n))`|与S2相同role域，不筛目标permission|
|S4|`SELECT id,code FROM admin_permissions WHERE convert_to(code,'UTF8')=convert_to($1::text,'UTF8') OR id IN (I(n))`|$1=P，$2起全部E引用的合法正整数permission域。域空仅保留code分支|
|S4b|`SELECT id,code FROM admin_permissions WHERE convert_to(code,'UTF8') IN (I(n))`|每项占位符须具体写成`convert_to($k::text,'UTF8')`，绑定P加全部已唯一合法解析的可达code，升序去重；始终非空且含P|

S4/S4b使用bytea等值避免默认collation不精确；不cast目录列到text以掩盖citext/bpchar等类型。此模板只接受实际text/varchar列的条件合同；真实类型、编码转换语义、可见性未取证，不声称该表达式证明全库物理唯一或不会有隐藏行。任何SQL执行/转换失败关闭，不fallback为普通code等值。输出code保持原始解码内容，不trim/lower/前缀匹配。

无DISTINCT/JOIN/UNION/分页/LIMIT/缓存/过期过滤；行序不构成身份，保留物理结果序列。参数键集可去重，结果行不可去重。先检查输入/前一阶段完成，再解释基数。角色/目录缺失或多匹配是不可判定，不是空授权。

空域：仅S1成功完整且B为空，可将S2/S3标记EmptySkip(由S1证明空role域)。S1非空但role非法/悬空，不跳过。S3成功完整为空时S4仍验证P；S4b始终验证P，绝不跳过。任何读取错误、未知可见性不冒充“完整空”。异常已明确后可fail closed终止，不为构造全部facts继续查询；不存在找到grant的提前成功。

##4.实际Go/SQL类型映射及时间精度

选database/sql +既有pgx stdlib路径；不是另建原生pgx连接。reader在扫描前核对Columns顺序/数量和ColumnTypes.DatabaseTypeName：整数只准INT2/INT4/INT8，active只准BOOL，文本只准TEXT/VARCHAR，t0/expiry只准TIMESTAMPTZ。未知/缺失metadata、domain/citext/bpchar/其它类型保持Unavailable，不默默cast。metadata仅辅助防错，不是物理schema证明。`ScanType()==time.Time`不能区分TIMESTAMP与TIMESTAMPTZ，也不能证明有限。

严格无损值scanner接受pgx stdlib条件域：

- 整数：nil→Null，int64→Value原值；其它源类型（包括浮点、数字字符串）→DecodeFailure/失败，禁止截断、Atoi/平台int溢出。正整数/归属检查仍由关系验证执行。
- 布尔：bool；nil或其它类型不构成active；不接受字符串true/数字1。
- 文本：nil→Null，string→原值；需要支持driver合法[]byte时立即拷贝后转string，不保留RawBytes生命周期；不得把nil转空串或归一化。非法编码/扫描失败不能洗成non-target。
- 时间采用严格自定义sql.Scanner边界：在TIMESTAMPTZ metadata下，nil→TimeNull；time.Time→FiniteZoned，保留瞬间，去除monotonic部分可用Round(0)，可转UTC但不变瞬间；精度不得修改。精确字符串`infinity`/`-infinity`→对应Infinity状态，不当NULL或time.Time极值；其它string/[]byte/类型→DecodeFailure，不新增通用文本日期parser。nil的t0非法，expiry NULL合法。
- 本地pgx v5.7.1的stdlib对TimestampOID和TimestamptzOID均经相应pgtype.Value交付：NULL为nil，有限为time.Time，无穷为上述string。因此TIMESTAMP无时区即使交付time.Time也必须由metadata拒绝/标Unzoned，不能凭time.Time.Location补时区。pgtype.Timestamptz.Valid=false是NULL；Valid=true/Finite是有限，InfinityModifier其它两值是无穷。直接把`*time.Time`/sql.NullTime用作expiry会把无穷变扫描错误，无法表达所需状态，不采用。
- pgtype.Timestamptz.Scan支持nil/string/time.Time，但为避免接受任意时间文本，本reader不直接把它的宽string parser当输入规范；codec测试可验证它及stdlib的上述输出。pgx解码失败可能在Rows.Next/Rows.Err出现，不保证都由Scan报告。

**精度选择明确且不猜部署**：本地pgx二进制timestamptz以自2000年起微秒解码，有限输出以time.Time保存；它的写入编码可截断到微秒，但本reader不写/不复用编码器改变读取值。reader不Round/Truncate到秒、毫秒或微秒，不用UnixNano覆盖PG宽年份范围。t0与expiry只用Time.Equal/Before/After比较瞬间，等值过期。离线条件域接受有限time.Time实际给出的精度；包含亚微秒fake值时必须原样保留和精确比较，不能冒称此值曾由PG生成。实际TIMESTAMPTZ(p)的p/typmod、PG取整及历史存储精度未知；database/sql的ColumnTypePrecisionScale在该pgx实现只支持numeric，不能拿它证明timestamp精度。未来真实部署需单独类型/typmod证据；本切片既不假设p=6，也不通过cast timestamptz(p)修复。无时区、无穷或非法t0均不可产生有效暂定授权。

已识别的Infinity/Unzoned作为非法语义状态保留给既有核心按适用关系分类；真正DecodeFailure/扫描失败使阶段Failed，不能借non-P例外绕过。身份/t0或必需字段不可解释均关闭，不回显原始坏值。

##5.事务、游标、scope暂停点和失败

同一次调用：`BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly:true})` → S0 →身份基数/active合法性 →**内部scope准入暂停点**→ S1→S2→S3→S4→S4b →事务内可选暂定结构分类 →正常Commit。所有QueryContext只用同一*sql.Tx，不能回退db.Query或重开连接拼结果。pgx stdlib BeginTx确实把这两个选项映射为RepeatableRead/ReadOnly；fake只证明选项被传入，不证明服务器执行。

scope暂停点采用包内两段式生命周期，不接caller header解析：BeginIdentity完成S0后持有同一事务状态；只有未来可信请求编排已通过scope时才调用ReadRelations，未继续则Abort/Rollback。本离线测试可直接驱动两段调用并断言顺序，不把一个public scopePassed=true标记当production来源证明。不得在S0前检查caller scope，也不得在暂停期间并发或重入。零主体/唯一inactive输出内部IdentityRejected（不签HTTP wire）；多主体、ID/active/t0非法或读取失败Unavailable，均不读S1。只有唯一active才能建立U，S0空匹配不需要凭空生成t0。多行S0不能选唯一active；各行t0若不一致亦失败。

每个阶段：QueryContext错误→Failed；核metadata→逐行Next/Scan，逐字段保留状态和所有重复行→Next自然结束后检查Rows.Err→显式Close并检查返回错误→再次检查Rows.Err，全部正常才标Complete。不能只defer Close、不检查其错误。database/sql可能在EOF自动关闭并在Err保存close失败，故同时观察Err和显式Close；不要求底层Close一定被调用两次。异常早退仍Close并收集清理错误；close错误不覆盖原失败，不泄漏数据值。未知/额外result set拒绝（本合同每阶段单一结果集），不吞尾部错误。

阶段失败/身份拒绝/未通过scope/ctx取消→终止下游，Rollback清理；记录rollback结果但不把成功rollback当commit。发生COMMIT调用前错误不尝试Commit。完整读取后**可以仅测试真实接口的Commit调用分支**：nil记`commit_ack_observed`，任何错误（含ErrTxDone/取消）记`commit_unavailable`；若不能确知服务器结局记unknown，不猜成功、不以SQLSTATE/错误文本推导配置提交。无论是否能细分failed/unknown均Unavailable，丢弃facts。Commit之后不以Rollback nil或查询相同值“确认”提交，不重试Commit、不重开事务补读、不自动重放写。

##6.输出生命期、阶段上下文及不能跨越的证明边界

内部输出为 `IdentityRejected | Unavailable | TentativeReadObservation`，不是授权能力。TentativeReadObservation最多包含拷贝的原始行、各阶段域和操作观察、内部上下文及可选暂定Classification；**无CompleteCommittedFacts、proof构造器或可消费引用**。

同调用产生一个内部读取context/指针，绑定U/P/t0；每个阶段指向同一context，保留其精确ids/codes与状态。S0的认证匹配参数subject另存内部操作记录，完成后阶段ids={U}；不能把该stage.ids误称SQL S0按U查询。S1={U}，S2/S3=role域，S4.ids=edge permission域且codes={P}，S4b.codes=P及可达code域。EmptySkip明确关联S1证实空域。context指针相同只证明本实现编排，不证明数据库同快照；不暴露subject/坏行至HTTP或日志。

**与已接受核心的连接限制**：reader只能据自身操作设置eof/scanned/iterated/closed和阶段域；不得将authoritative/visible/physical/nonNullKeys设true，也不得把SQL中bytea比较升级为完整exactBytes/物理证明。生产相关证明条件保持unknown/false；直接喂给既有核心因此可得INDETERMINATE，这是正确而非待修缺陷。离线组合测试若要测暂定ALLOW/DENY，只能在测试内拷贝observations并显式注入synthetic条件；不能增加生产“fillProofFlags”函数。其结论标synthetic，不能绕过核心/原准入。

事务内的可选暂定分类属于局部观察；本切片不建立可消费结果。Commit nil后输出仍为TentativeReadObservation，`commit_ack_observed`只是调用返回事实，不证明schema/可见性或可信COMMIT链。真实完整性证明缺失不因fake nil消失。Commit错误/未知/rollback不返回成功facts，最多返回无行的失败阶段诊断；局部数据丢弃。成功观察也只供该次离线调用/测试检查，不缓存、不跨请求复用、不序列化成凭证；future生产若需要可信读取和分类生命周期须另行合同/证据，不能复用本观察作授权。

##7.最小离线验收与后续窄落版

独立QA至少冻结：精确SQL/参数与全部物理重复保留；S0零/一inactive/一active/多active或混合、t0坏；两段scope停止后零S1；同Tx和RR/read-only选项；空域跳过与P目录始终读取；每阶段Query/metadata/Next解码/Scan/Err/Close/额外result set失败；后段失败不消费先前grant；S4/S4b非目标及目录重复/缺行；NULL/空文本/非法整数类型；TIMESTAMPTZ有限/NULL/±infinity、TIMESTAMP metadata拒绝、同瞬间异时区/等值过期/亚微秒不截断；Commit nil/错误/未知及Rollback清理；未注入证明的facts始终不能生产授权。fake失败注入覆盖控制流，pgx codec离线测试覆盖实际类型变换，二者不可互相冒充。

正式源最小新增是一个**独立reader窄采用条款**，绑定本文件准确摘要、内部SQL/类型/事务观察合同及无production proof边界；原纯核心GI070-OFFLINE-API-01不扩写为已签真实reader。由协调方派C-API承载责任实例确认不改wire并落版，独立QA/reviewer接受准确版本后另行准入。保留真实schema/权限/visibility/COMMIT证据、scope传输与身份wire、配置接线、CAS及正式070必需F-U01-03全部未验收。无需重新审已接受纯核心/组合，无需把全部真实栈当本离线切片统一前置。

本次仅只读材料及静态hash，未执行应用/服务/测试/build、DB、下载或网络；未读.env/凭据，未启动监听，未碰共享dev，无commit/push/发布。隔离测试未执行、真实PG/Neo4j/Milvus/Go/Python运行态及写入未取证，生产未验收。实际完成的是本专项owner有界设计决定，非代码交付或正式READY。
