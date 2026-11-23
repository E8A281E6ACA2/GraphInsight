# GI-WO-070.01 专用PG取证最小计划

2026-11-21。状态：`OWNER_PLAN_ADOPTED_PENDING_ORIGINAL_QA_REVIEWER_ACCEPTANCE_AND_ENVIRONMENT_PREFLIGHT`。

##1.职责、准确对象与执行门

本实例为协调方实际续派C-AUTH/C-DATA专项owner，只负责本计划的测试数据/类型/可见性判据，不冒称历史owner或运维执行者。本次依据协调方转交的用户环境决定制定计划：只允许本机一次性独立PG实例/目录或容器、DB与测试角色，生成凭据和合成数据，仅用已有二进制/镜像，不下载、不读共享.env/凭据、不碰共享dev/其它服务、不部署生产接线。环境前置由另一实例核对；**本实例不启动PG、不执行DDL/测试/代码**。须原独立QA及reviewer接受本计划准确版本、环境负责人给出独立资源清单后才执行。不重开全合同落版链，本轮是真实测试取证，不是生产启用。

唯一reader对象：`docs/system-redesign/prep08/gi070-offline-reader-evidence-20261121/author-fixed/config_offline_reader.go`，17689 bytes，SHA-256 `04b51a8ed7c1a4f837cb0d99191cddb6b27b9faedd6b09f901e304f8bd6622bd`，已实际核对。读取其manifest与实现用于确定本测试调用/输出，不重审已接受结论。保持reader及已接受核心源码原样；测试harness绑定实际源码清单、Go/pgx版本与执行SHA/无提交快照摘要。不得为凑PASS改预期、设置生产proof标志或改reader。

##2.先核已有实现：可复用与禁止直接执行

已只读核对 `backend/admin/models.py` 的AdminUser/Rbac四表：整数ID、varchar目录与scope、nullable局部ID、timezone=True expiry、边组合唯一及nullable binding组合唯一可参考；这些是ORM声明，不是部署实况。`backend/admin/migrate_rbac_core.py`创建表后会seed并给首个用户授予super_admin/global，rollback会drop表，**不能用作本次只读取证准备入口**。`CONFIG_CAS_SCHEMA_PREFLIGHT_20261121.md`也明确初始化/迁移不等于只读preflight；CAS/config表不在本次范围。现有SQL无可直接安全复用的独立授权reader测试DDL，故下文仅定义合成测试schema，**不是生产迁移**。

最小投影表不包含密码、配置值、审计、Neo4j/Milvus或Python服务；不运行项目全量初始化。测试中不需要复制真实数据、用户、绑定或秘密。所有连接目标由环境负责人生成并核对专用实例标识；不接受默认DSN/fallback。

##3.资源与角色隔离（执行前登记）

协调方已转交环境实例 `aa04dac6225e6cbb4` 的实际只读前置：宿主仅psql16.15，无postgres/initdb/pg_ctl；Docker29.1.3可用，非root uid1004属于docker组。**本计划因此选定单独Docker容器/volume，不尝试宿主安装或下载**。仅用既存完整镜像ID `sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e`（linux/amd64），强制`--pull=never`；本机127.0.0.1随机独占端口，512m内存/1CPU/128pids限制，私有tmp密码文件。镜像尚未运行，PG服务器实际版本须启动后取证，不由标签/psql版本推定。环境执行责任为上述实例，原QA/reviewer接受本计划后才可启动；不重写部署脚本，不操作既有容器。

所有psql探针禁默认psqlrc（`-X`），使用显式生成连接参数和本次私有passfile；显式清除继承的PGHOST/PGPORT/PGDATABASE/PGUSER/PGPASSWORD/PGSERVICE/PGSERVICEFILE等连接来源，指定本次PGPASSFILE并限制文件权限，不回退共享service/passfile。Go/pgx连接同样显式绑定本次容器端口/DB/受限reader和禁外部连接配置的受控环境，不调用默认环境DSN。reader绝非容器bootstrap角色。

环境负责人登记：现有PG二进制/镜像准确版本/摘要；新唯一run目录、PGDATA、socket目录或容器名/volume、独立DB、端口（如确需TCP）、测试进程/cleanup owner。优先专用Unix socket、无非本机监听；如用容器须禁止自动pull、固定已有镜像、无共享挂载。不要把新DB放进已有共享PG当“独立实例”。仅本实例范围新建文件/进程/角色可清理，拒绝路径/端口冲突，不停别人的服务。

三类生成身份：setup_owner（仅此专用DB的建表/fixture写权限）；reader_login（LOGIN、NOSUPERUSER/NOCREATEDB/NOCREATEROLE/NOREPLICATION/NOBYPASSRLS、非表owner、无owner成员资格）；writer_login（仅本测试需要的合成并发更新，非超管）。若取消路径需backend终止，setup身份只对经run/application_name与pid双重确认的本测试backend操作，不授予reader kill其它backend权限。凭据随机生成，存run私有目录0600或进程内；DSN/password不进命令输出、归档或测试日志，归档仅无secret连接属性。setup PG自身需要的本机管理角色不等于reader有超管权限。

DB名/角色名/schema名带run随机后缀，由生成器安全引用标识符，不能SQL值拼表名。每个case独立schema，连接参数固定search_path为该fixture schema及pg_catalog，禁用多schema/public回退；同一case独立连接池、MaxOpenConns按并发需求显式设置，不在pool会话间泄漏search_path。unqualified reader SQL解析到哪个表须记录OID/namespace与reader有效身份。不得让reader有CREATE schema/table权限。

##4.最小正常schema：明确物理约束与类型

以下DDL是**计划模板**，`<fixture>`及生成角色为受控标识符，执行器需渲染后归档无secret版本。先创建空schema并设置受控search_path，再仅在本fixture建以下表。无分区、继承、view、触发器或函数，UTF8数据库；默认locale/collation及版本均记录，不假定为C。

```sql
CREATE TABLE admin_users (
 id integer PRIMARY KEY CHECK (id >0),
 username varchar(50) NOT NULL UNIQUE,
 email varchar(100) NOT NULL UNIQUE,
 is_active boolean NOT NULL
);
CREATE TABLE admin_roles (id integer PRIMARY KEY CHECK (id >0));
CREATE TABLE admin_permissions (
 id integer PRIMARY KEY CHECK (id >0),
 code varchar(100) NOT NULL UNIQUE
);
CREATE TABLE admin_role_permissions (
 id integer PRIMARY KEY CHECK (id >0),
 role_id integer NOT NULL REFERENCES admin_roles(id),
 permission_id integer NOT NULL REFERENCES admin_permissions(id),
 UNIQUE (role_id,permission_id)
);
CREATE TABLE admin_user_role_bindings (
 id integer PRIMARY KEY CHECK (id >0),
 user_id integer NOT NULL REFERENCES admin_users(id),
 role_id integer NOT NULL REFERENCES admin_roles(id),
 scope_type varchar(20) NOT NULL,
 tenant_id varchar(100), project_id varchar(100), kb_id varchar(100),
 expires_at timestamptz(6),
 UNIQUE (user_id,role_id,scope_type,tenant_id,project_id,kb_id)
);
```

不给scope/expiry增加会吞掉需要测试反例的CHECK；nullable binding UNIQUE故意保留既有模型式声明，不能声称它保证NULL/空串逻辑唯一。code UNIQUE的默认比较也不是reader精确字节闭包的替代证明。常规数据只用规范合法code和binding；异常值在独立fixture中另测。

setup_owner持有表；reader只获fixture USAGE及五表SELECT；writer只获明确指定表行所需UPDATE/DELETE/INSERT权限（无DDL），其它schema不给权限。正常fixture RLS关闭，reader不能是owner或BYPASSRLS。查询pg_class/pg_attribute/pg_constraint/pg_index/pg_roles/pg_policy确认关系OID、relkind、relrowsecurity/relforcerowsecurity、继承/分区为空、列attnotnull/类型/typmod、PK及validated约束、有效角色/成员关系；角色成员目录按实际PG版本读取。不把ORM或假查询记录当这些物理证据。

**物理不变量判据**：binding.user_id和edge.role_id为实际integer NOT NULL，覆盖本fixture的全部关系（无分区）；PK保证同ID物理身份；FK/边unique有效且已验证。用单独事务尝试NULL归属键、重复PK、重复边、孤儿引用，各须由真实约束拒绝并rollback；不在abort事务里继续reader。目录唯一约束只证明该fixture实际比较规则下唯一；按code原始字节的查询与数据观察另录。

合成基例：U7，username=`case_user_7`，email=`case7@example.test`，active=true；R11；D31=`config:read`与D32=`config:write`均唯一；E201=(11,31)；B101=(7,11,global,NULL,NULL,NULL,NULL)。读write时始终保留D32目录，不增加write edge；无目标目录反例独立列出。

##5.类型/精度与目录比较的真实观察

正常t0由reader S0原SQL statement_timestamp返回TIMESTAMPTZ；expiry不cast、不to_char，真实ColumnTypes与pg_attribute/format_type及atttypmod一起归档。基表timestamptz(6)只是**本fixture选择**；另建p=0、p=3 fixture并记录各自实际入库值，不能由输入文本猜PG如何舍入。reader必须保留数据库已返回的有限时刻，不修改精度；以setup直接读回值/epoch可解释表示和reader.Time瞬间比较。不使用UnixNano强缩PG宽年份范围。

NULL、有限带偏移文本入库、等价时区瞬间、±infinity分别检查驱动真实返回值和reader状态。timestamp without time zone独立fixture预期metadata拒绝，即便driver返回time.Time。SQL无法合法存储的非法timestamp文本/类型值应由PG拒绝并rollback；不得称reader扫描到了该非法值。非法codec/尾部close错误等PG不能稳定构造的输入保留既有离线测试边界，不强行改schema制造“真实覆盖”。

expiry=t0精确边界：真实reader内部S0的t0不能由caller强塞；**不要求用墙钟sleep凑相等**。常规集成以远过去/未来与NULL验证；精确等于比较保留已接受纯核心oracle。若另用同一只读RR SQL探针 `SELECT statement_timestamp() AS t0, statement_timestamp() AS expiry`证明同语句时钟相同，标为PG时钟探针，不冒充reader在S1读取了动态t0的binding。不得改reader查询或写入t0到只读事务来造PASS。

reader目录SQL使用原始 `convert_to(code,'UTF8')` bytea等值。测试合法大小写不同/尾空格code的字节查询观察，坏code实际reader按已有code规则拒绝；另录NULL、byte-length及UTF8编码。无需安装citext/其它扩展；若测试已有非确定collation只能在环境确已存在且明确批准的fixture中做，不下载locale/扩展。记录UTF8与列TEXT/VARCHAR类型，不声称convert_to排除了RLS/域外ID冲突。

##6.异常fixture与RLS反例：必须独立，不弱化正常schema

异常case各自新schema复制列定义并**明确只移除所需约束**，清单标expected-unsafe；不能在正常fixture临时drop共享约束，也不能因DDL故意变坏就当正常schema验证失败。允许的反例：去FK造悬空、去PK造重复ID、去edge UNIQUE造重复可达edge、去目录UNIQUE造同code多ID、去归属NOT NULL造等值谓词看不见的NULL行。其它约束保持并记录；不使用CAS/config表。

RLS fixture保留正常物理约束，由setup_owner创建并启用RLS，对reader只可见指定行，例如bindings策略 `USING (id <>102)`，在B101有效global之外放B102（语义畸形或该主体额外路径）被隐藏。setup独立COUNT/原始行与reader有效角色同谓词结果比较；证明本测试role看到了严格子集。记录pg_policy和实际角色、relrowsecurity；不是凭一条“visible=true”自报。正常fixture关闭RLS/无视图/无成员绕过的可见性结论只覆盖本测试关系和查询域。

关键反例的**预期不是强迫reader察觉隐藏行**：reader本来不生产schema/RLS/约束证明。NULL归属键被WHERE漏掉、RLS隐藏B102时，reader可能返回看似完整的TentativeReadObservation及commitAckObserved=true；这是预期揭示的边界。它所有权威/可见/物理proof条件仍false，直接分类必须INDETERMINATE，不得补true获得生产ALLOW。独立preflight证据将fixture标unsafe。若测试harness错误宣称这个观察证明真实完整性，case失败。

##7.最小验收矩阵（执行前由原QA独立冻结）

|ID|fixture/操作|准确判据及证据层级|
|---|---|---|
|PG01|独立资源与正常物理catalog核对、真实约束拒绝试写|目标实例/DB/目录/角色符合授权；归属NOT NULL/PK/FK/unique实际有效；失败试写独立rollback。只证明本fixture|
|PG02|基例read、write均有唯一目录|两者可得暂定读取观察，真实Commit返回nil；read有路径/write无路径的数据准确。**直接核心仍INDETERMINATE**因proof未发行，不把reader输出当ALLOW|
|PG03|S0零、唯一inactive、两物理行跨username/email匹配同subject|分别IdentityRejected、IdentityRejected、Unavailable；拒绝/失败后无S1/Commit。重复匹配可用各自unique合法的交叉标识实现，不必删unique|
|PG04|完整无B；有B/R但E空；删除P目录的独立unsafe fixture|前二仍验证P，S2/S3仅按完整空域跳过；缺P则Unavailable不当DENY；Query序列通过测试harness记录，不在生产加审计|
|PG05|NULL与有限expiry，偏移时区等价，p=0/3/6，±infinity，timestamp无时区|metadata与catalog吻合；有限值原精度/瞬间保持；infinity按既有语义拒绝P路径，timestamp metadata拒绝；NULL不变零值|
|PG06|正常scope局部与global；nullable UNIQUE允许的同逻辑B NULL/空串重复|reader按现有规则局部仅为非grant观察；P相关逻辑重复必须Unavailable。约束允许逻辑重复的事实不得隐去|
|PG07|独立去FK/PK/edge unique/目录unique反例|分别悬空、重复物理ID、重复可达edge、同code多ID均按已接受reader结构检查Unavailable；不是修改正常schema来绕约束|
|PG08|可达非目标边/role例外|唯一合法非P边可读；仅nonP role的B逻辑重复例外不被误杀；重复非P edge仍Unavailable。数据目录闭包完整|
|PG09|去归属NOT NULL反例/NULL行不可见|catalog明确unsafe；等值读取可漏行但不获proof；直接核心INDETERMINATE。不要求reader替代全表约束取证|
|PG10|RLS隐藏行/SELECT权限撤销两个独立fixture|隐藏行以owner与reader对照确证；可读观察不等于完整；权限撤销则Query失败Unavailable、无后续Commit|
|PG11|单事务RR快照|A完成S0暂停，writer B删除edge并commit，A继续应仍见旧edge，独立新session C应见删除后空E；记录同一*sql.Tx、后端pid、实际RR/read-only及B提交顺序，不以HTTP顺序推断|
|PG12|只读真实约束|独立探针tx用相同BeginTx选项，`SHOW transaction_isolation`/`transaction_read_only`，尝试本测试表UPDATE必须拒绝并rollback；探针标独立，不冒充reader内部多发SQL。reader trace另证其使用该选项和单Tx|
|PG13|暂停后ctx取消、重复readRelations/Abort及清理|取消被观察后不再发S1/Commit；终态重复动作零新增Query/Commit，Abort幂等；通过调用计数/明确测试连接记录，不把PG自动rollback强要求底层两次|
|PG14|实际查询中取消|本测试writer持有目标表ACCESS EXCLUSIVE锁，reader S1等待；setup在pg_stat_activity/locks确认本测试pid等待后cancel原ctx；期望Unavailable、无后续Query/Commit、锁释放后新session正常；不sleep猜取消时点|
|PG15|正常commit、提交前取消、真实提交错误/未知可达性|正常nil只记接口确认。提交前取消无Commit；若用仅本测试连接终止注入commit竞态，记录是否实际进入Commit及观测，不把query阶段失败称commit失败。没有可靠commit边界seam则该子项BLOCKED/NOT_RUN，保留既有离线分支证据，不造真实未知提交PASS|

PG11使用暂停点本身固定S0已建立快照，不改reader源码。为观察后端pid/Tx设置，测试连接建立时在同一固定*sql.Conn记录pid与application_name，reader使用该连接对应的受控连接池/测试包装；实现方案由QA/harness作者冻结，不得把另一个pool借来的连接误称同Tx。若必须测试内driver透明包装，仅记录/同步不更改SQL、参数或事务语义，归档包装源码及开销，独立review确认。无可靠同连接关联则PG11证据不足，不能用旁路SHOW代替。

PG15读事务无业务写：commit未知也只读Unavailable，不产生配置UNKNOWN_COMMIT。不要向reader添加proof constructor或配置写。真实PG通常无法稳定注入每个Scan/Close/多结果集尾错；这些项明确仍仅离线验证，不拿健康检查或真实DB连通补齐。

##8.取证产物、失败处理与清理

执行记录绑定计划bytes/hash、准确reader/核心/harness摘要、PG/pgx/Go版本、实例资源与数据fixture版本、catalog/DDL原始无secret结果、命令及exit、逐case PASS/FAIL/BLOCKED/NOT_RUN、SQL参数合成数据与错误类别。PG日志仅此专用实例并先脱敏；不输出DSN/password或外部主体资料。区分reader暂定观察、测试探针、物理catalog、writer提交与fake旧证据，不混用。

真实运行前若已有二进制/镜像缺失或资源无法隔离，HOLD对应执行，禁止自动下载/借共享PG。case失败保持失败，固定实际reader不动；需要修复另行回作者并按影响复核，不能调预期掩盖。新资源cleanup先核run标记、实例pid/容器与绝对路径，仅停本次进程/删本次目录或容器/volume；保留脱敏证据后清理，记录失败与遗留，不广域pkill/docker prune，不触碰别的schema/DB。

**可证明**：准确reader在本测试PG版本、schema/types/typmod/角色及合成数据上的真实读取/元数据/时间、RR/read-only与可控取消行为；实际本fixture物理约束、RLS裁剪反例、收到commit接口结果的边界。**不能证明**：生产schema/RLS/分区/约束或数据质量、跨部署writer closure、真实可信proof发行、配置路由/CAS/审计、Go/Python全栈、生产授权闭环或全环境兼容。成功也不宣布正式070完成/READY/CLOSED。

本次仅制定计划与静态读取/hash核对，未启动PG、未执行DDL/代码/测试、未使用网络/下载/共享凭据或环境，未改正式源/READY，未commit/push。隔离测试未执行；真实PG/Neo4j/Milvus/Go/Python运行与写入在本实例均未取证，生产未验收。下一步仅送原QA/reviewer及环境负责人按上述范围接受后执行。
