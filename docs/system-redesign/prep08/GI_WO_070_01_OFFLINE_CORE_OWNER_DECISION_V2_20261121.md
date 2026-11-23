# GI-WO-070.01 离线分类核心 V2：专项 owner 窄签收及退修处理

2026-11-21。版本：`GI070-OFFLINE-AUTHDATA-20261121-V2`。

##1. 身份、版本和三种状态

本实例为协调方实际委派的 C-AUTH/C-DATA 专项 owner，现对下述实际负责的纯分类语义作**明确窄签收决定：ADOPTED_BY_ASSIGNED_C_AUTH_C_DATA_OWNER**。这不是原Authz owner的追认，也不冒称C-API/C-AUDIT/C-OPS或平台身份。实际实例ID由协调方按调度记录登记，本文件不猜造。

- **owner决定**：本V2 §2–4列明的授权/数据条件分类、内部输入输出、异常/expiry及合成oracle在本专项范围内采用，不再仅以“将来可能采用候选”表述。
- **独立评审**：`PENDING_INDEPENDENT_QA_AND_REVIEW_ON_V2`。前版QA实例 ae63e2744f3ab6437的有界READY建议及reviewer a9dd2eb602a2ff249的CHANGES_REQUIRED均由协调方消息转交，原结果由协调方保管。本V2不冒称其已复核或实跑。
- **正式落版/工程准入**：`PENDING_FORMAL_NARROW_ADOPTION_AND_ENGINEERING_ADMISSION`。本次只签自己负责的准确范围；不改正式源、receipt、direct dependencies、fixture或READY，不自批准入或编码。用户已有授权不等于本实例通过本工单就绪门。

前版冻结保留：`GI_WO_070_01_OFFLINE_CORE_OWNER_DECISION_20261121.md`，17425 bytes，SHA-256 `72965c8144ccb472f2fe10ce554502dec5cf40ca2386e9ac91f98c3f08212af6`。本V2为完整适用的增量修订，须与该准确前版一并交接。其§2输入/相位/输出、§3算法、§4前置映射、§6复用/排除范围继续采用，但状态以本节为准，§5整表以本V2 §4取代；read→write变体以本V2准确数据为准。不存在跨版本继承PASS。

基线API：`docs/system-redesign/API_DATA_CONTRACT.md`，SHA-256 `2eaef3bf9b88b60a6d825e30da55ce513c919281c316f469ea30bc7f7e4ba335`。正式070.01仍按订单SHA `5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc`，必需F-U01-03与真实PG/CAS范围不动。040身份有效签收不包含配置，不借用。

##2. 精确采用条款、冲突优先级和责任界限

###2.1 本专项唯一消费语义

本V2及其准确绑定的前版，是**本专项离线核心的C-AUTH/C-DATA窄采用决定**，不是全配置source-of-truth。采用以下准确段落中与纯算法有关的部分：

1. API追加§2.2第210行：S0主体U/t0作为认证层提供的前置、B/R/E/D精确投影与闭包键域、不丢物理行及空域跳过条件；不实现身份认证/事务查询。
2. 第212、216、218、220行：目录合法性、全部可达结构检查、S4b code与ID唯一对应、P相关binding逻辑重复、非P role binding逻辑重复例外、scope与expiry和三值分类。
3. 第214行：同RR内读取/证明/暂定分类、正常COMMIT明确成功才准消费、失败/未知/ROLLBACK丢弃本次facts、新请求全量重读。采用为**接口相位不变量和合成反例条件**，不宣称核心能生成真实证明或执行COMMIT。
4. Authz V1 §3.4的局部scope对应ID/纯空白及有限带时区expiry细则，经Authz V3的明确继承链保留；采用不等于接受V1被V2/V3替换掉的旧非目标edge重复例外。
5. Control V3 §1的异常优先和global-only原则、§4.1的成功变更审计与拒绝审计区分仅作为纯函数无副作用边界；不签其HTTP或审计实施合同。

准确设计源绑定沿前版表：Authz V3 SHA `082a965ce774cedf33d60b4447f914e2644370668dc27a4176d7612b972b01b7`；Control V3 SHA `9fd9d6a2cbff8ca046050c736442b521afa68fd4871dcd08f25b7aa4ef26a9c8`；Mode V4 SHA `df2605841b538c9a56d143c46bfda7dca7920c8bb7865bbeaffa12dfe6d60cdf`。协调接受与本次窄签收不是同一状态。

###2.2 有限冲突优先级

只在本专项实际采用范围内依次适用：本V2明确更正/边界 → 前版未被本V2替换部分 → 上述API准确段落 → Authz V3明确增量 →其继承的V2 →仍未替换的V1。Control V3仅作为不冲突的总原则；不能用它的宽泛“无关”或重复候选集合语义放宽Authz V3。具体冲突处理：

- V1 §3.2曾允许非目标edge逻辑重复不影响P，**不采用**；按Authz V2 §1与V3 §2.3/2.4，任何可达edge重复均INDETERMINATE。
- Control V3 §1.1有关等价重复可能按集合处理的候选，不用于覆盖已明确的物理/逻辑重复检查。
- V1/V2“事务成功结束”不得解释为ROLLBACK/关闭即可；本切片采用API第214行明确正常COMMIT成功门。
- V1 §3.4局部字段/有限带时区细则在未被V3替换处继续采用；不发明新的timestamp字符串格式、时区默认或PG精度舍入。
- Mode V4**不消费也不替换本核心条款**；其只在API188行列明的来源/构造证明范围有候选效力，本V2不扩张。

此优先级是专项owner对自己范围的明确采用，不自行推翻API190/254/258行对正式发布的门槛；正式文件的例外须由源责任人按下节最小修改落版并接受。本V2没有自动令其它候选或API全篇生效。

###2.3 已负责签收与仍需谁处理

C-AUTH/C-DATA专项owner在本次明确接受：固定P、完整物理行/阶段失败表示、结构与scope/expiry分类、三值输出、暂定与消费分离、16组合成oracle。未发现需产品另裁的核心语义。

不需要C-API为离线函数杜撰HTTP wire，也不要求全API或整个070所有依赖先完成。本切片无HTTP、JWT解析、配置读写、审计写入、mode、PG适配实现，故不签这些责任。C-AUDIT拒绝审计仍NOT ASSERTED；不伪造其责任签收。

**明确的剩余责任动作**：由协调方指定API_DATA_CONTRACT承载源的C-API责任实例，仅确认下列“离线核心例外采用标记”不改变现有API wire/040边界，并负责其正式落版；C-DATA/C-AUTH的内容签收由本专项决定提供，无需重找原owner冒签。该动作不是新增产品语义问题，也不要求重启receipt发行链。独立QA/reviewer针对本V2准确摘要出结论后，协调方另作工程准入判断。本实例不兼任独立评审或READY批准者。

###2.4 API正式源所需的最小修改建议（本次不执行）

仅对当前SHA版本的管理配置追加区补充一段有版本号的窄采用声明，并在以下位置限定原先全称“未来/未签”的解释，不改正文算法或旧身份合同：

- 第188行后：追加“GI070-OFFLINE-AUTHDATA-20261121-V2仅采用§2.2中本决定§2.1逐项列明的纯分类语义，冲突按本决定§2.2有限优先级；不改变本行Mode V4替换范围”。
- 第190行后：追加“例外登记：上述纯分类范围已由本次实际委派C-AUTH/C-DATA专项owner明确采用；准确文件路径/bytes/SHA及独立评审结论按真实记录填入。正式窄声明在源责任人落版及所需独立接受后才在正式源层生效，其余配置合同及跨候选优先级保持待签。”不删除190行一般门槛。
- 第254行末：补充“此处配置专属source-of-truth/owner仍待签仅针对未被上述明确窄采用覆盖的范围；离线核心不证明真实schema/事务/完整性，不开放配置读写”。
- 第258行末：补充“全API候选未接受不等于离线核心语义尚无人负责；本次窄owner采用、独立评审及逐单工程准入分别登记，不以040身份签收代替”。

不改API第1–176行、配置wire、正式订单/fixtures/required CAS case或READY。上述文字由C-API承载源责任实例核对落版，届时绑定本V2最终原始摘要；本文件不填写不存在的独立PASS，不宣称最小修改已完成。

##3. 精确输入输出与前置消费（确认不扩大）

纯函数语义仍为 `classifyConfigFacts(facts, fixedPermission) -> ALLOW | DENY | INDETERMINATE`；固定P仅read/write。facts保留B/R/E/D-S4/D-S4b原始物理序列、NULL/合法/解码失败区别、内部U/P/t0/上下文关联及阶段完整/证实空域跳过/失败/不完整状态；非法t0或归属不符为INDETERMINATE。不接收caller scope/clock，不输出HTTP/配置值/秘密/可回灌授权token。

分类在未来adapter同一RR事务内暂定；只有未来可信adapter验证完整读取/可见性/物理证据并收到同事务COMMIT明确成功，才能交付不可客户端构造的内部可消费引用。slice、complete/committed布尔值、JSON、ID字符串或合成测试工厂不能自证完整性/提交；未来实现须以受审的内部边界保证，不在本切片实现证明发行器。失败/不完整输入和COMMIT pending/failed/unknown/rollback均不得产生可消费ALLOW/DENY。本切片只验证纯条件和相位约束，不执行数据库事务。

前置逐项保持前版§4准确映射：N-010.04仅消费无成功变更审计/拒绝审计未断言的责任边界，不消费持久审计；N-020.01消费原始行/NULL/闭包/重复/t0与相位，不消费PG实现/配置version/writer closure；N-030.01消费无DB/出站/端口/凭据的离线隔离与证据分层，不消费真实栈；N-010.01消费内部输入输出与策略/wire分离，不消费任何未签配置HTTP。正式070依赖一个不删，不宣称任一producer整体完成。

复用位置仍限 `go-backend/internal/adminstore/`中的最小内部纯函数/facts及同包测试；不新增万能service，不接通用CheckPermission。`client.go`的LIMIT1、INNER JOIN/COALESCE/expiry过滤结果不能作为无损facts加载器。不改路由、模式snapshot、CAS、审计、schema、seed或绑定归一化。

##4. 合成验收oracle（取代前版§5，均未执行）

本次已实际读取并采用独立QA矩阵 `docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_CORE_INDEPENDENT_QA_MATRIX_20261121.md`，13029 bytes，SHA-256 `a306187d805a9102c106e9c63052783afcbeac9eb86e23f7db1a69372660ab75`。**其§3的16组及§3.1证据边界全部纳入本窄owner接受的验收输入，不删减、不以以下补充表替代。**其中code精确格式/100与101字节边界、行序排列不变、同输入重复分类不变、非法fixedPermission及缺失/错配上下文均须逐变体断言。物理ID只在各自关系内比较，不将不同表相同数值ID当冲突；纯函数不能识别内容完全相同但来源虚假的facts，来源不可构造性只由未来接口/调用路径审查证明。

QA矩阵§2.1明确保留原QA漏检和reviewer发现的历史，并说明未接受本V2；本owner采用其设计输入不等于QA已接受本V2或已执行测试。以下为本次退修准备的具体补充oracle表，与QA矩阵共同使用，编号不对应QA组号。

默认基例 G：U=7，P=read，t0=`2026-11-21T00:00:00Z`；B101=(7,11,global,NULL,NULL,NULL,NULL)，R11，E201=(11,31)，S4原始行D31=(31,config:read)，S4b查询code域{config:read}，返回D31。必要阶段完整、内部关联相同；只有明确写“可消费”才额外假设可信adapter收到同事务COMMIT成功。每组变体相互独立，未提及grant不暗加。S4/S4b必须按各变体精确键域同步调整：S4谓词P或全部可达permission IDs；S4b域为P加全部已解析可达codes，不以额外返回行充数。

|组|准确输入/变体|暂定分类及消费oracle|
|---|---|---|
|01 双权限独立|G按read；另一个独立write变体保持B/R/E201不变，P改write，S4按`code=write OR id IN {31}`返回唯一D31及唯一D32=(32,config:write)，S4b域{read,write}各返回对应一行，不增write edge|read ALLOW，write DENY。再使独立write路径B102→R12→E202(12,32)完整且global则write ALLOW；若只保留write路径并按read域验证read目录，read DENY。read/write不相互隐含|
|02目标目录必需|G删除D31；以及组01的write无edge变体删除D32，S4/S4b按域完整返回实际剩余行；另测无binding且P目录也缺失|全部INDETERMINATE，不是DENY；修复了前版把缺write目录误判DENY的问题|
|03 完整空域|删B，S1完整空、依赖阶段记录由S1证实空域跳过，S4/S4b仍有唯一P；或保留B/R而完整E为空|DENY；把任何“完整空”改为未读/失败/不知可见性则INDETERMINATE|
|04 正常单列重复|G新增E202=(11,32)及D32并完整S4b，两edge共用role_id但组合不同；另变体新增R12/B102及E202=(12,31)，共用permission_id但组合不同，B102不与B101同逻辑键|均read ALLOW；不得把单列重复误判重复edge|
|05 P绑定逻辑重复|G加B102同U/role/scope/局部键，物理ID不同；NULL局部ID改零长度串、expiry设t0；另测两独立role合法global路径|前者INDETERMINATE，即使过期；后者ALLOW|
|06 non-target例外及反向破坏|G加R12、仅有E202=(12,32)与完整唯一D32，并为R12加两条scope-key相同但物理ID不同、解码成功的B；其role已完整证明无read。独立破坏：两B物理ID相同；任一必需字段解码失败；复制可达E202为不同物理ID同组合|正常例外read ALLOW；三种破坏分别INDETERMINATE。若改P=write则该role的binding逻辑重复不再例外，INDETERMINATE|
|07 全部结构异常优先|G另加可达B悬空role、edge悬空permission、物理R/D/E ID重复、归属键类型失败/不符、非规范/NULL code；各自独立|全部INDETERMINATE，不能借已有G或“非P”排除；仅属于另一主体的关系由完整键域排除，不把它塞进本facts当无关行|
|08 global原值细则|G的scope分别NULL、空、GLOBAL、带填充或未知；global任一局部ID为非空值/纯空白；对照三ID各为NULL或空串|异常均INDETERMINATE；对照ALLOW，不trim、不自动转global|
|09 tenant/project/kb合法与畸形|分别只保留一个P局部binding，scope精确tenant/project/kb，对应ID分别tenant_id/project_id/kb_id为非空非纯空白。其它两字段可为NULL/空或非空非纯空白上下文。分别把对应ID改NULL、空、纯空白；或把任意其它字段改非空纯空白|合法分别DENY；每种畸形INDETERMINATE。加独立G时合法局部不污染ALLOW，畸形仍INDETERMINATE；不做局部资源查找|
|10 expiry边界与非法|仅G的expiry依次NULL、t0-1s、t0、t0+1s、不可解析、无时区、正/负无穷；有限合法输入不做舍入|依次ALLOW、DENY、DENY、ALLOW、INDETERMINATE、INDETERMINATE、INDETERMINATE；同值即过期，无宽限|
|11 时区等价及非法t0|t0为00:00Z，expiry为同一瞬间08:00+08:00；另变体expiry=08:00:01+08:00。独立t0缺失、不可解释、无时区、无穷，即使expiry NULL或已看到G|等价瞬间DENY，晚1秒ALLOW；各非法t0 INDETERMINATE。按瞬间比较，不比字符串；不指定PG精度转换|
|12 S4b缺行/错配|G在S4正常，S4b完整域{read}却缺read；返回code=read但ID不等S4的31；同code多ID；若G加非P D32，S4b域{read,write}遗漏write；S4b未读完|分别INDETERMINATE，不能以S4已有grant提前放行|
|13 完整性失败矩阵|分别在S0/S1/S2/S3/S4/S4b失去必需阶段完成、精确谓词/键域、同上下文、EOF/Scan/迭代/close成功或权威可见/非空物理证据；S2/S3只有已证空域才能跳过|每种适用失败INDETERMINATE；空slice或有效G均不弥补。不把合成状态视作真实证明|
|14 两种暂定结果×四相位|用完整G得到暂定ALLOW；另用组01完整write目录但无write edge得到暂定DENY。分别配pending、failed、unknown、rollback，共8子例；另各配正常COMMIT明确成功对照|8子例一律不可消费ALLOW/DENY，消费检查INDETERMINATE；成功对照才能分别消费ALLOW/DENY。纯分类在COMMIT前已执行；不对失败事务再次消费旧facts，不输出配置写UNKNOWN_COMMIT|
|15 自证拒绝与恢复|caller JSON/布尔complete+committed/字符串ID/旧引用不能构造可信输入。失败后新请求用新上下文、全量重建事实/阶段和新t0、正常COMMIT成功；独立恢复变体有G或完整无edge。仅换标签但复用失败部分facts作负例|自证/旧引用无授权能力；新完整上下文分别可消费ALLOW/DENY；只改标签仍不可消费。无自动配置写重放、补目录或补global|
|16 自然过期及恢复|A/B独立合成上下文，均完整且各自commit成功，固定expiry满足t0(A)<expiry<=t0(B)，无其它grant；A已完成分类后不再取系统时间。后续新C恢复为有效expiry并重新完整取证|A ALLOW，B DENY；C按新facts/t0独立分类。离线仅验证条件，不证明真实新事务/RR并发/提交顺序，不承诺抢占在途A|

上述补充表在收到QA矩阵落盘通知前已起草；现已实际读取并准确绑定QA矩阵，采用其全部16组而不是只采用本表概括。本表仅保留具体数据与退修对照，不冒称独立QA产物；后续QA仍应自行设计反例。全组无配置I/O、无审计/路由/监听/UI，正式F-U01-03竞争测试仍NOT_RUN。

##5.发现逐项处理与交付审计

- reviewer发现1：接受。前版仅D31时P改write缺目标目录，应INDETERMINATE。本V2组01明确D32及S4/S4b完整域、无write edge，才得DENY；组02保留缺目标目录独立反例。
- reviewer发现2：接受。§1区分实际专项owner采用、独立评审、工程准入；§2给消费条款、跨候选有限优先级、责任边界及API188–190/254/258的最小窄落版建议。未假称C-API已签或整个API已接受，明确由协调方指定C-API承载源责任实例完成有限确认，不要求整包签收或重启receipt链。
- QA覆盖意见：接受为展开不足而非新增产品缺失；§4补足双权限、单列重复、例外破坏、三类局部scope、时间合法性/时区、S4b、8个失败相位及恢复/自然过期。全为设计，未实跑。

只新增本V2，前版冻结不改。不修改正式源/fixture/registry/ledger/READY/代码，不运行测试/build/generator/runtime，不连接PG/Neo4j/Milvus、不启动Go/Python/服务/监听，不读.env或凭据，不触碰共享dev或外部计费，无commit/push/发布。文件hash核对为静态操作，不是应用测试。隔离测试未运行，真机运行与写入未取证，生产未验收。已知风险仍为把合成输入当真实证明或把owner采用冒充工程READY；本V2明确禁止。
