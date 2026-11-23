# GI-WO-070.01 单键 CAS纵向合同 V2：绑定原稿的最小完整修订

版本 `GI070-SINGLE-KEY-CAS-20261122-CANDIDATE-2`；状态 `AUTHOR_CANDIDATE / NOT_RUN / NOT_READY / PENDING_INDEPENDENT_ACCEPTANCE`。本次角色仅修订作者，真实作者实例 `a123495c6a8d4ceb0`（协调方本轮明确映射），作者交接标识 `gi070-single-key-cas-v2-author-20261122`；不借用原作者 `a5b2a9851ec917a30` 的身份，不签 QA/reviewer/owner receipt。

##1. 精确绑定、替换范围与未变范围

本 V2 是**绑定原稿的修订合同，不是可脱离原稿使用的节选**。必须共同交付以下不可变输入：

- `prep08/GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_20261122.md`，20701 bytes，SHA-256 `b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b`。原稿不得修改；下述行号指该准确版本。
- 原稿第5行绑定的正式订单105610 bytes / `5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc`，正式 API75901 bytes / `fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df`；正式需求 GI-R-08 与正式 F-U01-03。V2 不修改这些共享源。

有限优先级为：本 V2 **明确替换的范围** → 原稿其余原文；这只是作者候选内部的组合规则，不建立全配置 source-of-truth，不凌驾已签正式合同或已有限采用的 core/reader。正式承载源仍须由责任实例版本化落版、相关 owner 签收及非作者独立接受，不能靠本稿生效。

| 原稿位置 | V2 精确处理 | 修订来源 |
|---|---|---|
| 第16行 Content-Type 要求 |仅媒体类型/参数部分由§2补全；JSON对象、严格字段/整数词法及其余请求规则保留 | 独立 QA Q3 |
| 第18行成功 DTO 与第37–40行客户端行为 | DTO的 wire 白名单保留；新增§3运行时验证；客户端/UI段由§4完整替换 | 独立 QA Q1/Q2 |
| 第31行“唯一…wire缺口”段的 S0 未决映射 |由§5给出可供 C-AUTH/C-API独立签收的单一确定候选；未签边界不变 | 实际配置 guard/JWT/store及正式§2.1/2.2研究 |
| 第51行 UI writer 闭包 | 增补初始化/reset/reload隔离，见§4；旧入口闭包责任全部保留 | Q1及实际源码 |
| 第64行配套候选 oracle | 原组全部保留，并加入§6；不是新增正式required case | Q1–Q3及S0映射 |
| 第65行最后一句及第66行执行状态 | 当前环境授权和分层准入由§7/§8替换；历史执行事实不追改 | 最新 AUTHORIZATION 新节 |
| 第10/18/35/37–40/62行相关读安全、trace、audit与客户端范围 | §9分别补定集合省略、可信trace转换、session失效及RowsAffected；§9明确范围优先于前文 | reviewer R1–R3及audit实施差异 |

未明确替换内容全部继承，特别包括：仅 `retrieval/mode`、四个精确小写值、只展示持久设置不承诺运行生效；权威单项 GET/PUT；raw int4版本、无upsert、事务锁/条件更新、同值也+1；原子成功审计字段；409/确定失败/UNKNOWN_COMMIT服务端边界；所有已知writer闭包、角色/可见性/唯一性证据、停写/排空/安全回滚；不新增DDL、endpoint、命令ID、ledger、查账或幂等协议。GET/PUT仍 `Cache-Control: no-store`。原稿行33–35的版本耗尽顺序明确保持：合法行先比较expected，不同409；匹配最大版才503。失败无成功审计，不断言拒绝审计为零。

独立 QA 输入为 `GI070_SINGLE_KEY_CAS_QA_20261122.md`，实例 `ae23cf539a777bbe9`，结论 REQUEST_CHANGES。本稿响应其发现，不声称该 QA 已接受 V2。原稿非作者 reviewer `a89cc828af8aa0212` 的 `GI070_SINGLE_KEY_CAS_REVIEW_20261122.md` 已由协调方转发并实际读取，结论 REQUEST_CHANGES；§9响应R1管理读旁路、R2 trace信任转换、R3会话代次及审计影响行数。发现集合保持开放，不把 Q1–Q3当作穷尽，也不声称reviewer已接受V2。

##2. PUT媒体类型（补全 Q3）

只在 mode→S0→scope→完整global授权→本键相应门均通过后检查媒体类型和body；门关闭优先503 `ADMIN_STORE_UNAVAILABLE`，不解析body。该阶段失败不查配置行、不CAS、不写成功审计。

确定候选：只接受一个 `Content-Type` field instance，语法可由标准媒体类型解析器完整解析，主类型/子类型按媒体类型规则大小写不敏感且为 `application/json`；参数只允许**无参数**或**一个** `charset` 参数，其名字大小写不敏感、解析后的值大小写不敏感等于 `utf-8`（合法 quoted-string形式同样可接受）。允许标准解析器接受的分隔空白；不对参数值额外trim。必须在丢失重复信息前拒绝重复参数（即使同值），不能仅凭fold后的参数map证明无重复。JSON正文须为有效UTF-8。

缺失、空值、多个field instances、comma-merged多媒体类型、语法错误、`text/plain`、`application/*+json`、非UTF-8 charset、未知/重复参数或正文非法UTF-8，一律 HTTP400、`data={"error_code":"INVALID_BODY"}`、`message="请求体错误"`，沿原稿错误壳；不引入415或新错误码。媒体类型合法不放宽原稿单JSON对象、重复/未知字段、大小写和整数字面量规则。不得照搬现有未检查Content-Type的decoder就声称符合。

##3. 单键专用 DTO、运行时解码与可验证成功（补全 Q2）

不把 TypeScript静态类型当运行时证据。未来在现有 `types/admin.ts` 与 `adminService.ts` 内定义该单键的窄类型和decoder，继续共享apiClient；不全局改其它ConfigItem消费者。单键 `updated_at: string | null`，`updated_by?: number`，其余按原稿白名单：`id,category,key,value,is_sensitive,is_encrypted,version` 必有；`description`不得出现。wire字段仍 `version`，不新增raw_version。

运行时必须核对HTTP status、envelope和DTO，而不是只调用现有 `extractApiData<T>` 后断言类型：

1. 成功必须HTTP200与envelope `code===200`一致；`message`为该方法原稿约定成功消息，`data`是非数组对象，envelope必有有效UTC RFC3339 `timestamp`。不容许把HTTP200/code503判成功，也不把缺失/字符串code视作200。
2. DTO无白名单外字段；`category==="retrieval"`、`key==="mode"`、两个flags均严格false；`value`在四值内；`id`、可选`updated_by`为正的JS安全整数，`version`为 `1..2147483647` 整数。`updated_by`不存在可表示SQL NULL，不接受null、0或字符串；`updated_at`只接受null或有效RFC3339时间字符串。不得用Date自动纠正无效日期或丢弃字段后接受错误对象。
3. 响应trace按原稿挂载边界校验：有非空 `X-Trace-Id` 时envelope必须同值；无/空头时字段须缺失而非null。正式挂载常规请求的trace必须由可信接线保证，缺有效trace的成功回执不能当可验证成功。客户端校验一致性不证明非秘密/可信产生，也不赋予trace命令ID语义。
4. **PUT关联断言**基于发出时冻结快照：`returned.id===GET基线.id`，`returned.value===sent.value`，`returned.version===sent.expected_version+1`；类别/键也必须同目标。客户端不自行+1作为下次写基线，这里的+1仅用于核验回执。匹配最大版不可能有成功回执。若应用确有服务端可信当前主体ID上下文，还校验`updated_by`与之相等；没有该上下文时不自行解JWT/读传播头制造身份，actor正确性留给服务端和PG oracle。正式接线仍必须保证服务端actor来自可信S0。
5. GET的正常响应也需同样形状/trace校验后才授予编辑基线。失败时不制造默认行/版本，不授予写能力。GET仅展示当前行，不认证某次PUT的结果。GET跨已结束编辑轮次可读新权威行；PUT回执的id则必须等于本次所消费GET行。

发出PUT后，缺字段、错类型/flags/目标/id/value/version、非法时间、HTTP/envelope矛盾、trace矛盾或任何不能验证的“成功”响应，**统一进入客户端“保存结果待核实”**；保留本次草稿、不清dirty、不显示成功、不自动重放。不能因为形状完整就当确定失败，也不能因随后GET同值/新版本补判原命令成功。这个客户端结果不是新服务端error_code。GET响应不可验证只归读取失败/禁写，不制造写入UNKNOWN。

确定失败只消费可验证且来自可信端口的原稿错误组合（包括409 VERSION_CONFLICT、400 INVALID_BODY、404 NOT_FOUND、503 ADMIN_STORE_UNAVAILABLE及按已签前置wire的明确拒绝）；HTTP/错误壳矛盾、代理残缺错误不能据此断言未提交。服务端503 UNKNOWN_COMMIT始终未知。普通共享错误日志路径当前会输出对象；本单键未来必须在进入日志/错误归一化前去掉请求体、响应原值和底层异常细节，只保留必要安全status/error_code/trace，不能把新增decoder的错误对象携带原始配置值。

##4. ConfigPage/adminService完整替换客户端段（补全 Q1/Q2）

###4.1 单键状态与旧表单隔离

该字段独立显式保存，最小状态为：权威快照（或无）、草稿（或无）、本次编辑GET基线、读请求代际、是否PUT在飞、保存结果待核实标记。无需创建全页状态框架或服务端协议。

-该字段不再由 `buildFormValuesFromConfigs` 的分类快照/default赋值，不依赖分类`configs`、初始`formValues.retrieval_mode='keyword'`或dirtyFields作权威。首次 `useEffect`、全页reset、`loadConfigs`、其他字段保存/连接测试后reload都不得重建或清除此键的独立状态。页面不以keyword作为已加载值；无权威GET时显示loading/empty/error且禁写。
- 打开现有区域或开始一轮编辑前，独立单项GET绕过cachedGetData；仅最新读代际可更新状态。开始新读立即废止旧编辑基线；迟到读及前一挂载回调不得覆盖新状态。PUT在飞不发该键GET；来自其它字段的reload只继续加载其它字段，不触发该键刷新/清理。页面卸载后忽略回调，取消请求不作为服务端未提交证据；重新挂载只GET，不从持久化草稿/缓存自动PUT。
- 原 `configApi.update`及普通写入口显式拒绝本键；移除旧失焦写，排除 `handleSaveAll`、全量dirty计数、`saveDirtyAiServiceFields` 和所有save/test联动；其它字段流程不变。独立单键dirty不能被全页 `setDirtyFields(new Set())`清掉。
- 全页reset**仅重置其它字段**，按钮/消息明确“已重置其他配置的未保存更改；检索模式独立保存”，不能宣称“所有更改”。即便本键在飞/未知，全页reset仍可服务其它字段，但对本键严格无操作、零PUT、不清UNKNOWN、不回填分类/default。全页初始化/reload同理。

###4.2 保存在飞与显式丢弃

选择最简单规则：本键PUT在飞期间禁用本键选择、保存、刷新/重读与本键丢弃草稿动作；事件处理也必须检查在飞状态，不能只禁用DOM。其它字段的选择/保存/reset/test仍可用且不触及本键。最多一条该键PUT在飞；不因失焦、双击、重渲染或连接测试额外发请求。发出前冻结本次GET行id/version、提交value及当前草稿；不允许在飞编辑，故不需要“清哪一代后编辑”的歧义。

非在飞时允许本键显式“丢弃本键草稿”：这是有明确文案/确认的用户动作，不是全页reset的副作用；清草稿与本键dirty、撤销当前编辑基线，然后只发权威GET。若读取失败继续禁写；不以旧分类值或default替代。若有UNKNOWN，确认文案必须说明“仅丢弃本地草稿，不代表上次保存失败或成功”；UNKNOWN标记保留，GET只展示当前值。未知时也可选择不丢弃，按下节保草稿恢复。

###4.3结果与恢复

- 可验证200：更新已保存展示为返回值/版本，清本次草稿/dirty及编辑基线，显示“配置已保存”（不承诺已生效），解除在飞；**下一轮编辑先新GET**，不直接拿PUT回执再写。
- 可验证409：解除在飞，保留草稿，作废旧编辑基线；重新GET并同时展示当前权威值/版本和草稿。GET失败/404保持禁写，重试只GET；成功后仅用户看见并显式确认新命令才可消费该GET版本提交，不在点击保存时偷换未展示基线。
- 可验证确定失败：解除在飞，保草稿、不显示成功、旧基线作废；允许修正输入和只GET恢复，新的写入前仍须得到/展示新权威基线并明确确认。旧无version客户端开门后400，门关503，无降级。
- UNKNOWN_COMMIT、PUT发出后的超时/断连、不可验证中间层结果或§3不合格回执：解除在飞但保草稿及UNKNOWN提示，旧基线作废、不自动重放。恢复按钮只GET，展示“当前设置”，不把同值、版本前进或一般审计归因原操作。拿到新基线并显式确认可另发新命令；提示保留“上次保存结果未能核实”，即使新命令成功也只能归因新命令，不篡改旧命令历史。不添加历史查账功能。
- 重载/登录/重新挂载只GET、零自动PUT；不要求新增跨会话未知记录存储。当前挂载内的全页reset、其他字段reload和单键丢弃均不能解除UNKNOWN；新挂载也不得声称原操作已失败/成功。

##5. 配置S0拒绝wire：实际来源与确定候选

###5.1研究结论，不冒称现有可信guard已满足

实际配置读handler `admin_config_native.go:65–74`调用 `guard.wrap("config:read",...)`，写handler同文件使用`config:write`；直接来源是 `authz_middleware.go`，不是040登录handler。其 `:104–125`先清传播头并extractBearer；enforce下无token `401 UNAUTHORIZED / 缺少认证凭证`；`:156–168` 验JWT失败 `401 INVALID_TOKEN` 或 `TOKEN_EXPIRED / Token 已过期或无效`；`:182–199` ErrUnauthorized映射`401 INVALID_TOKEN`，其它存储错误旧enforce分支为`503 AUTHZ_UNAVAILABLE / 授权服务不可用`，soft时还会放行。`:247–260`定义Bearer提取：trim整串、按首个空格分两段、scheme大小写不敏感，token再trim；提取失败走无凭据分支。

`admin_jwt.go:61–124`验证三段、HS256、签名、非空trim后sub、exp及过期；非法错误优先于最后过期判断。`adminstore/client.go:644–663`采用subject与email OR username匹配，零行/非active均ErrUnauthorized；但它 `ORDER BY/LIMIT1`，不能证明S0唯一，也不能直接用作新配置认证。已有限采用的无接线reader合同 `GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_20261121.md:28–34,66–68`明确S0按该映射全量读、不预筛active，内部subject不再trim/改大小写，IdentityRejected与Unavailable不签HTTP。

正式 `API_DATA_CONTRACT.md:196–214`规定 mode→S0→scope→授权，零行/唯一inactive401，多行/不可判定503，并要求RR全流程与明确COMMIT；`:200,210`仍明确配置S0 wire未签。故下表是**来源支持的配置专属候选映射**，不是照搬登录USER_DISABLED，不是已签040路由wire，更不是现有guard合规声明。

###5.2 唯一候选映射（供 C-AUTH/C-API 对准确字节分别签收）

适用GET/PUT准确路径 `/api/v1/admin/config/retrieval/mode`。每项错误沿原稿envelope，`data`仅`{"error_code":"..."}`；不含reason、subject、token、inactive原因、坏行或PG细节。401都带 `WWW-Authenticate: Bearer`；503不带该challenge。均no-store。同一trace规则，不因认证失败把未经安全处理的客户端trace当可信审计来源。

| mode通过后遇到的认证分支 | HTTP / error_code | 精确message | 后续调用边界 |
|---|---|---|---|
| Authorization缺失/空，或按既有extractBearerToken不能提取非空Bearer（包括错误scheme、缺token） |401 UNAUTHORIZED | 缺少认证凭证 | JWT验证、S0、授权及配置调用0 |
| 已提取token但结构/签名/alg/claim等验证失败（含缺失/非法sub/exp） |401 INVALID_TOKEN | Token 已过期或无效 | S0、授权及配置调用0 |
|其它JWT条件均通过，验证器明确errAdminJWTExpired |401 TOKEN_EXPIRED | Token 已过期或无效 | S0、授权及配置调用0 |
| 验证通过，权威完整S0读取0物理行 |401 INVALID_TOKEN | Token 已过期或无效 | S1–S4b及配置调用0 |
| 权威完整S0读取恰1行，ID合法且active明确false |401 INVALID_TOKEN | Token 已过期或无效 | S1–S4b及配置调用0 |
| S0匹配>=2行（无论active组合）；单行ID/active/t0非法；可见性/类型/来源/完整EOF/读取生命周期不可证、认证store缺失/错误 |503 AUTHZ_POLICY_UNAVAILABLE | 授权策略不可用 | 不进入scope/S1–S4b/配置；不伪装token失效 |

补充无歧义输入约束：Authorization多个field instances或单值comma-merged多凭据一律401 INVALID_TOKEN（同消息和challenge），在不可逆合并前检查；不是从`Header.Get`任选第一条。该防歧义收紧是新候选兼容决定，需C-AUTH/C-API明确接受，不宣称旧extractBearer已做到。单一Bearer但token畸形进入INVALID_TOKEN而非无凭据。JWT取得的已验证trim后subject作为内部原值传S0，S0不再规范化；email OR username按未来经证明的DB实际类型/相等语义执行，不能把客户端用户名或传播头当subject。

mode失败/不可证明仍先503 AUTHZ_POLICY_UNAVAILABLE，认证/S0为0；scope即使违规也必须等S0唯一合法active后才查。唯一active通过不是独立ALLOW：S0–S4b同RR读事务，scope合法后全量授权；最终读取/COMMIT失败按正式§2.2丢弃facts并503 AUTHZ_POLICY_UNAVAILABLE，不进入配置。拒绝分支清理不得用ROLLBACK伪造COMMIT；若本来不能完整确定S0基数即为503，不提前用遇到的inactive行返回401。上述表明确的零/唯一inactive拒绝不要求先进行授权查询。

本候选刻意把**认证存储不可判定**从旧通用guard的AUTHZ_UNAVAILABLE统一为配置候选AUTHZ_POLICY_UNAVAILABLE；这不是无差异复用，须在正式配置amendment逐项列明。旧guard的soft allow、通用CheckPermission、header传播actor、LIMIT1均不得带入。未知/不适用的source、重复认证header证据丢失或可信验证器构造条件不成立，不能开生产guard；这些是生产接线证明，不是合成adapter可自签的布尔值。

待签收内容是整张表、优先级、challenge、媒体类型及envelope关联，不再留“owner另选401码”的开放选项；owner若拒绝某项应提出有来源的更改并产生新版本，不能将本作者候选当owner签名。拒绝审计继续另签，本表只保证失败无配置成功审计，不承诺拒绝审计存在/不存在或其失败影响。

##6. 增补冻结用oracle（均NOT_RUN）

继承原稿第63–64行的真实PG与离线oracle，加入以下**非新增required case**候选：

- UI受控Promise把PUT停在在飞：尝试改选择、本键重读/丢弃/双击保存，应均不改变请求快照且只1 PUT；全页reset、首次分类初始化、其他字段save/test及Neo4j成功reload保持此键快照/草稿/unknown不变，其他字段正常。分别释放合格200、409、UNKNOWN、网络错误，逐步核对展示、草稿、dirty、按钮及调用记录；不出现默认keyword伪装权威或在飞编辑被吞。非在飞显式丢弃只GET；有unknown时丢弃后提示仍在。
- GET/PUT专用decoder：完整合格回执；缺字段、额外description、null/错类型、错flags/目标/id、错value、v7/v9回执对应sent v7、非法时间、HTTP/code/trace矛盾逐项独立输入。只有同GET id、同sent value且版本8的合格200清草稿。其它发出PUT后的不可验证结果均unknown；随后GET同值/新版不得补判旧命令。GET失败只禁写，不伪造写unknown。确定错误与不可信代理错误分别测试。
- 媒体类型：无参数JSON、大小写合法形式、UTF-8 charset/quoted值接受；缺失/空、非JSON、suffix JSON、charset错误、未知/重复参数、重复field instances/comma-merged、无效UTF-8逐项400 INVALID_BODY且零配置查询/CAS/成功审计。关闭门优先503，body不解析。另保留原稿所有JSON词法拒绝输入。
- S0表逐行映射及401challenge/503无challenge；Bearer提取失败与提取后无效区分；过期和非法组合按验证器实际优先级；重复Authorization不择一。零匹配、唯一inactive、多active/混合/全inactive、单行NULL/坏ID、后段读取错都独立测。多匹配+scope违规先503；唯一active+scope违规才400；任何拒绝配置调用/成功审计0，授权调用边界按表。不以mock证实真实JWT信任来源/DB可见性或完整匹配。

F-U01-03仍只有正式冻结范围，真实PG双顺序、锁前屏障、事务/audit持久证据与条件最终化不能用上述离线用例替代。QA须独立从正式要求设计补充输入，不只重复本作者清单。

##7. 分层准入与最新环境授权

1. **未接线离线实现**：准确组合合同和所消费直接依赖获得所需有限采用/独立QA/reviewer结论及逐单工程准入后，可实现严格decoder、请求/错误映射、单键状态机、SQL交互recording替身。无公开listener、无真实配置I/O；注入的S0/ALLOW/trace仅synthetic，不能生成生产授权。生产writer闭包/真实mode来源/真实角色可见性不作为这些不消费生产事实的局部实现无限前置。已有core/reader有限接受不重审、不升级成新切片接受。
2. **专用真实PG开发验证**：最新 `AUTHORIZATION_AND_DISPATCH.md:11–26`已覆盖旧逐次环境许可限制，不再另等用户为一次性独占合成PG反复授权；但精确合同、fixture映射、非作者QA设计、逐单工程准入与隔离/副作用/停止清场仍须具备。PG切片可以用测试注入的主体/模式边界，清楚标记非生产guard，验证CAS与审计事务；不能将其结果外推为真实认证、运行态闭包或生产准入。环境准备可按现有授权先行，不等于本作者任务启动环境。
3. **可信guard生产接线/开放写门**：C-AUTH/C-API明确签配置S0及本键wire；C-DATA/C-AUDIT签真实数据/事务/事件；C-OPS与各writer owner证明mode来源/listener、主体/trace、scope传输、RR全量可见性与明确COMMIT、角色独占和writer排空、实际主库唯一约束/int4/flags、回滚构建及SHA。缺任何被消费的真实证明则关相应读/写门，不回落legacy/soft。不让合成complete/committed或UI PASS代替这些证明。真实PG开发PASS也不是生产闭环。

本V2不改正式订单 `implementation_authorized=false`、HOLD_NOT_AUTHORIZED、F-U01-03 BLOCKED_DECISION/NOT_RUN或READY；未签收不等于永远不能做任何离线任务，而是只拦消费该未决合同的切片，逐单登记准确范围与版本。

##8. 作者交付事实、仍待审与证据口径

本次仅新写本V2；未改原稿、正式API/工单/fixture、schema、业务源码或其它共享材料。不产生receipt/READY，不替原QA/reviewer签结论。必须把原稿+V2的准确bytes/hash交原QA `ae23cf539a777bbe9`与原reviewer `a89cc828af8aa0212`，等待其对新组合版本结论；本次已收到并在§9逐项响应reviewer原稿发现，后续新发现仍须保留并修订，不因本稿已出就忽略。C-AUTH/C-API等owner待签，不伪签。

来源HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`仅是研究工作树锚，不是PR head/base或实际测试SHA。实际执行是本地Read/rg/git rev-parse与标准库摘要/正式JSON解析；有定位命令因不存在的候选glob exit2，修正路径后完成来源定位，不是业务测试失败。摘要/长度与正式JSON解析结果随交付报告绑定；没有Go/Python/前端业务测试、构建或TypeScript检查，不能声称TS无新增错误。本文仅文档候选，未改变TS源码。

隔离业务测试：未运行，0个业务用例，无测试DB/服务替身执行证据。真机：真实PG、Neo4j、Milvus、Go/Python运行态与写入均未取证。生产：未验收，无CLOSED结论。未启动环境/服务/浏览器，未读.env/共享凭据，未触碰共享dev，未联网安装、commit或push。用户专用PG持续授权与本作者不启动环境的任务限制分别保留。

##9. 非作者review退修的有界补订（R1–R3与audit）

本节在明确范围内优先于原稿及本稿前文，特别替换原稿第18行把当前Trace行为作为本键来源的描述、补足第35行audit恰一证据及§3/§4的会话条件。不是全局配置/trace/session协议重写。

###9.1 R1：所有管理读取入口固定省略目标项

确定选择**固定省略**，不让历史非法value/description通过旁路输出，也不因本键非法让整批失败。仅权威单项GET可以按原稿完整行分类和白名单输出本键；其它管理集合读取，无论目标行是否合法，均省略该项，不输出其value、description、flags或合成version。其它键按原行为，不更改业务runtime fallback。

准确已有入口为：`GET /api/v1/admin/config`分页及过滤列表、`GET /api/v1/admin/config/retrieval`类别；以及任何现有聚合/别名/代理实际能投影目标行的管理入口。`adminService.ts:394–405`的getAll实际消费类别 `/retrieval`，**不新增也不假设存在 `/retrieval/all`**。权威单项的非规范别名按原稿拒绝或进同一安全handler，禁止落回普通GetConfigItem输出。Python管理入口若实际仍可达也执行同一省略/退役闭包，不把源码退役等于运行态安全。

列表必须在COUNT和SELECT的共同谓词里排除目标键，并在分页LIMIT/OFFSET前生效，`total`为排除后的可返回项数；不能先取一页再丢目标造成total错误或空洞。类别map没有`mode`项；其他检索字段和getAll其余分类正常，不因本键缺行/非法而503。排除在读取value/description并交普通扫描器**之前**实现，避免目标NULL/非法flag导致共享scanner失败，不读取后再回填空字符串。目标识别与writer闭包使用同一已证明的store归一化/PG相等语义，不能仅靠wire精确字符串遗漏等价目标；目标不确定/路由未证明则该管理接线不开放，不能泄露后再修。仅集合过滤不赋予任何伪CAS版本；ConfigPage本键只依赖独立GET，缺项不是keyword默认信号。

源码锚：`configs.go:76–121,159–168`目前COUNT/分页和类别共用ListConfigs，`admin_config_native.go:78–107,259–283`输出普通结果；现状未实现本规则。未来最小实施面增加本键集合排除谓词和安全投影，不能只改UI。所有未来新增/实际发现可输出目标的管理入口也须纳入相同闭包，但不扩展为所有键治理。

增补离线oracle：合法目标也固定省略；目标非法value、description探针、is_sensitive/is_encrypted为true/NULL/坏类型分别输入类别与分页；目标不进入普通scanner或响应/日志，其余字段仍可读；COUNT与SELECT同排除条件、第一页/后页total一致，getAll Promise.all不被此键失败拖垮。测试实际 `/retrieval`，不是虚构端口。权威GET遇异常仍503无原值；管理列表/类别不得输出description探针。

###9.2 R2：服务端生成单一opaque trace，忽略所有外来trace

确定采用最窄信任转换，不采信任何外来 `X-Trace-Id`，即使看似合法或由自称ingress的客户端提供也忽略，不回显/不记录丢弃值。对本键准确路径及可能映射到它的管理别名，在**通用Trace/访问日志/认证/mode拒绝前**的受控入口剥离所有外来trace field instances，然后用crypto/rand读取16 bytes并编码32个小写hex字符。生成一次，存服务端私有context；response header、envelope与成功audit只消费同一context值，不再取原请求头。若兼容旧内部代码需要请求头，先删除外来所有实例再设置该新值，但header本身不成为认证或可信来源。原稿trace可选的wire形状可保留给非正式挂载替身；正式本键挂载的所有正常生成响应均有同一非空32字节trace。

不得用现有 `newTraceID()`随机失败后的时间fallback冒充此规则。随机生成失败时在进入mode/S0/配置前503 ADMIN_STORE_UNAVAILABLE / 配置数据服务不可用，移除响应trace头、envelope省略trace，零认证/授权/配置/CAS/成功审计；不回显客户端trace、不以旧header或时间戳补救。已生成后任何结果，包括401/403/400/404/409/503，都只使用该受控trace。生成的trace不是凭据/权限、命令ID或提交证明，长度确定32<100，供现有admin_logs列存储；响应验证器按§3验证相同值，不由客户端生成/指定。

这要求挂载顺序明确、通用Trace不能在受控转换前回显输入，访问日志/错误日志不能先捕获原头；若现有共享middleware顺序做不到，须以本键/目标别名的最小路由包装调整并独立测试，不改其它路由trace契约。管理集合响应已省略目标行，不借本节重写全局trace行为。生产listener/代理需证明不会在转换后覆写响应头或把原trace重新注入可信context。此证明是生产gate；离线可测试随机源和上下文消费，不需先起真实栈。对应§5表的认证拒绝也适用此规则，不能只保护CAS成功路径。

增补oracle：外来空白、超长、重复、多值、凭据状trace及外来actor/tenant注入，均无原值进入response/envelope/audit/日志；401等拒绝也不回显。可控随机源给固定16bytes，核response/audit同一32hex、header改写不改变context、无直接header actor来源。随机源失败零下游且省略trace；审计参数确为context值。实际ingress顺序仍单独取证。

###9.3 R3：消费040 S09修后service/session，按会话代次失效所有异步结果

来源与集成底线：主目录旧 `adminService.ts` / `adminSession.ts`只作历史差异研究，**不能覆盖已验040身份修复**。最终本键实施必须消费 `GI_WO_040_01_SOURCE_HANDOFF_INDEX_20261121.md:26–36` 的S09修后前端service/session组合，service为32959 bytes / SHA-256 `be7dfaab565b59014301fb96cece3ce14c609962395e1c0f5e47f046b3332d48`；修后overlay manifest `b1647ad68d5046122fc3da1236594877b5ffd60abc3d25c7ab06081b4fc22e41`。repo筛选归档 `prep08/gi040-offline-evidence-20261121/`与增量包是取回入口；/tmp历史overlay不是唯一保管点。该索引记录有界离线接受，不是完整树已集成；未来实施须从实际可取回清单核验service/session准确字节并在独立worktree叠加本键改动，记录组合manifest/head。不能从此旧主目录全量复制共享client、缓存或session实现回去。

本键局部恢复规则：请求在发送时绑定当前本地session generation、该会话凭据快照、挂载代次和请求序号；GET基线、草稿、unknown与PUT快照均属于该会话代次。token/主体变化、登出/重登、同tab显式切换或跨tab storage事件使当前代次立即失效；即使切回相同token文本也不能让旧代次复活。卸载另使挂载代次失效。不记录凭据快照，不把它变成新服务端字段。

新代次先清除旧会话的本键值/草稿/unknown/错误和在飞显示，不展示A的数据给B，并禁写直至B取得自己的权威GET；不把清本地状态当成A事务已取消/回滚。旧GET/PUT的success、400/409/UNKNOWN/401/error和finally都须在任何状态/缓存/dirty/saving更改前校验所属代次与请求序号；不匹配则只清理该旧调用的局部资源，不改B状态，也不解除B在飞。读取代际仍按§4控制同会话乱序。旧PUT可能服务器提交但客户端不得把回执归给B；B只取得自己的新GET再显式操作，不能重放A。

新方法仍共享040修后apiClient和session设施，新增必要窄请求元数据并复用其有效代次机制。错误拦截必须在clearAdminSession/共享inflight失效/首页状态变更之前确认该401属于**当前同一会话代次及凭据**；旧401不得清新会话。若现有设施不足，只作与040兼容的最小补丁并回归其原预期，不能在组件catch里才吞掉已发生的session清除，也不能通过不共享客户端绕过040合同。所有异步状态更新含finally均要受守卫，不单拦200。真实浏览器跨tab顺序仍需后续取证，不以离线合成事件声称已验证。

增补离线oracle：A的GET与PUT各停屏障，切B并取得GET/编辑或发B的PUT，释放A的GET、PUT200/409/UNKNOWN/401和finally；B基线/草稿/错误/saving/session均不变，旧401不clear B，新会话首次写前只有B权威GET。A→B→A仍忽略第一代A；卸载后所有回调无状态写。按040修后准确组合重跑其session、认证错误和S09 data:null拒绝用例，不修改旧预期降标准；新组合结论不继承旧PASS。

###9.4 审计恰一行：落实到实际driver结果

原稿同tx INSERT要求保留，补明确实施差异：现有 `configs.go:595–619 insertConfigAuditLog`丢弃Exec结果，不能原样调用即声称满足。本键使用目标专用薄封装或在不改变其它调用语义的最小复用中取得该INSERT的 `sql.Result`，要求Exec无错误、结果非nil、`RowsAffected()`无错误且严格等于1，才发唯一一次COMMIT。0、>1、nil结果、RowsAffected不支持/错误都视作确定提交前失败，回滚并503 ADMIN_STORE_UNAVAILABLE；配置更新和成功审计均不得持久化。不新增审计表/池或补写协议。

scripted-driver oracle逐项观察Exec错误、nil结果、RowsAffected=0/2/错误→零Commit及Rollback清理；RowsAffected=1才允许Commit；Commit明确成功后200，Commit错误/不明仍UNKNOWN，defer清理不改变结局。真实PG仍须独立核提交后恰一audit和行版本，并证明触发器/角色等不造成额外成功事件；RowsAffected单独不证明生产物理闭包。
