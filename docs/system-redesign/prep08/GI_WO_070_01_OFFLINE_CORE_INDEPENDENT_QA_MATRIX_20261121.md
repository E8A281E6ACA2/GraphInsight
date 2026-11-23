# GI-WO-070.01 无接线纯分类核心：独立 QA设计评估与最小矩阵

日期：2026-11-21。
状态：`INDEPENDENT_QA_BOUNDED_DESIGN_RECOMMENDATION_NOT_ADMISSION`。
独立 QA 实例 ID：`ae63e2744f3ab6437`（按本次协调消息登记）。

本文固化本实例已完成的只读评估，不重新研究、不执行测试，不修改 owner 原件、正式合同、fixture、receipt 或 READY。此次仅新增本文，创建前已确认目标不存在。作者与 reviewer 实例的独立性及实际登记由协调方核对，本文不编造其 ID。本结论不冒充工程准入、合同签收、实施授权或平台批准。

##1. 准确输入与版本

所有路径均相对 `/home/yuanhuan/projects/GraphInsight/`。摘要为实际核对的原始文件 SHA-256，不做换行或编码归一化。

|输入|SHA-256|
|---|---|
|`docs/system-redesign/prep08/GI_WO_070_01_OFFLINE_CORE_OWNER_DECISION_20261121.md`|`72965c8144ccb472f2fe10ce554502dec5cf40ca2386e9ac91f98c3f08212af6`|
|`docs/system-redesign/requirements-release/DEVELOPMENT_ACCEPTANCE_ORDERS.json`|`5efc7bf39e53bd0139437b4cb9c78302e21db1951a5f8ac37a4fbd8473355adc`|
|`docs/system-redesign/API_DATA_CONTRACT.md`|`2eaef3bf9b88b60a6d825e30da55ce513c919281c316f469ea30bc7f7e4ba335`|
|`docs/system-redesign/prep08/AUTHZ_DATA_COMPLETENESS_DECISION_20261121.md`|`f614c9720c760602f2ec21e7b2fa567c10b69b2294986cd394441aed758f30b5`|
|`docs/system-redesign/prep08/AUTHZ_DATA_COMPLETENESS_DECISION_V2_20261121.md`|`1ed5d59b768b1a31bd8324b806b94ab119e305fdbc4a6c565f29cdbf3d911020`|
|`docs/system-redesign/prep08/AUTHZ_DATA_COMPLETENESS_DECISION_V3_20261121.md`|`082a965ce774cedf33d60b4447f914e2644370668dc27a4176d7612b972b01b7`|
|`docs/system-redesign/prep08/CONTROL_OWNER_DECISIONS_V3_20261121.md`|`9fd9d6a2cbff8ca046050c736442b521afa68fd4871dcd08f25b7aa4ef26a9c8`|
|`docs/system-redesign/prep08/CONFIG_MODE_SNAPSHOT_DECISION_V4_20261121.md`|`df2605841b538c9a56d143c46bfda7dca7920c8bb7865bbeaffa12dfe6d60cdf`|

owner 对象为 **17,425 bytes**，审查前后摘要及字节数一致。源码工作区锚为 `5291ecd81c22c1c639e126c4aee85dd0a83551aa`，不将该源码提交号冒充未提交 owner 文档或本文的交付版本。

另实际读取 `/home/yuanhuan/projects/GraphInsight/AGENTS.md`、`docs/ENGINEERING_WORKFLOW.md`、`docs/system-redesign/FAILURE_FIXTURES.json` 的 F-U01-03 段，以及 `docs/system-redesign/prep08/OWNER_DECISION_COORDINATOR_DISPOSITION_20261121.md`。这些辅助输入本轮未计算独立摘要，不借用历史摘要冒充本次核对。正式订单读取重点为 GI-WO-070.01 第1819–1893行；API 候选读取重点为配置追加 §2.1–2.4及其候选/签收边界。

##2. 独立结论及发现

**建议仅继续“无接线、无数据库的离线验收资产准备”；owner 当前准确版本需修订，不能作为无问题的冻结验收基线。** 本实例最初给出有界测试准备 READY 建议且未发现核心语义阻塞，但漏检了下述 oracle 错误；保留该事实，不把 reviewer发现追记为本实例独立发现。这不是正式 GI-WO-070.01 READY、合同签收、实施授权或工程准入，也不是测试 PASS。

###2.1 reviewer 后续发现与本实例纠偏（本文尚未摘要交接冻结）

协调方后续消息转述原 reviewer 的具体发现：owner 第86–90行基例只有 D31=read，表中每行独立变更；仅将 P 切为 write 而不增加唯一 write目录时，目标目录缺失，正确结果是 INDETERMINATE，不是 DENY。依据为已读 API 第210/216行及 Authz V3 §2.4第44–46行。本实例确认这一推导，并承认原 QA 回复及原第1组未明确两个目标目录前提，未发现 owner 此处错误。

协调方已退 owner V2：无 write edge 得 DENY 的变体须明确唯一 write目录及完整 S4/S4b闭包；另保留缺目标目录得 INDETERMINATE。本文未读取、未接受任何 owner V2准确字节或摘要，待其交接后按影响复核。协调方另告知 owner 窄采用/优先级仍需补；本实例不以测试准备建议代替该 owner责任或编码准入。上述事项未关闭前，不宣称当前 owner 原版本可直接冻结为无缺陷验收基线。

1. **结构异常优先有效 grant：确定。** owner §3.1–3.3、§5 明确：可达悬空、重复 edge、坏目录及读取不完整不能被有效 grant 抵消，应为 INDETERMINATE。
2. **非目标 binding 重复例外：确定且范围正确。** 必须先完整证明 role 无 P；只豁免其 P 特定 scope/expiry语义和 binding逻辑 scope-key 重复，不豁免物理身份、归属、解码及可达闭包。
3. **非目标 edge 重复不例外。** 对象符合 Authz V3 和 API §2.2，未错误沿用 Authz V1 曾有的较宽松示例。
4. **expiry=t0 确定为过期。** 严格 >t0 才有效，NULL 永久有效；固定同一次 S0 的 t0，不依运行耗时、系统当前时间或宽限期。
5. **完整性及事务成功证明边界明确。** 合成状态只能验证条件算法，不能证明权威源、可见性、隐藏行不存在或实际 COMMIT 成功。
6. **暂定结果不可消费。**事务内可暂定 ALLOW/DENY；pending、失败、未知、rollback 均不能消费。真实受控引用发行不在切片内，不能用布尔字段自证。
7. **正常/异常/恢复语义足够确定，例表尚需展开。** 恢复为新上下文重建全部 facts，不拼接失败结果、不修复数据、不自动重放配置写。
8. **无接线、无 DB 的可测试性成立。**关系、重复、scope、时间、阶段状态和合成相位均可离线验证；真实 PG、完整 HTTP wire、mode 启动链不是这部分不消费能力的统一前置。

正式订单仍要求 F-U01-03；其真实 PG CAS竞争、旧版本、脱敏与审计验收不被本切片覆盖，对象对此没有偷换。正式 direct dependencies 不被本建议删除或宣告完成。

owner §5 的主要遗漏是覆盖展开，而非产品规则缺失：正常单列重复的反误杀、非目标例外的反向破坏、三类局部 scope细则、时间等价表示、S4b 缺行/错配，以及 ALLOW/DENY 两种暂定结果的完整相位组合，尚未逐项列明。后续离线验收冻结应补齐下表，不能把概括行直接当成完整执行的测试集。

##3. 最小独立用例矩阵：16组，全部未执行

以下从需求/合同独立展开，不是正式 fixture 增补、实现指令或执行结果。G 表示完整有效 global P 路径；除明确变化外，其余条件完整正常。每组中的变体应分别断言，不能只任选一个代表。ALLOW/DENY 为纯分类值；合成消费相位通过不等于真实生产授权成立。

|组|输入/独立变体|确定 oracle|
|---|---|---|
|1. 权限独立|首先明确 read与write各有唯一合法目录：D31=read、D32=write；对每次 P 独立形成完整 S4及 S4b精确闭包，不因增加目录而增加授权边。仅 read 边分别判 read/write；仅 write 边反向判定。另设切 P 后目标目录缺失的独立变体|两个目标目录均唯一且闭包完整时：只有 read边得 read ALLOW/write DENY；只有 write边得 write ALLOW/read DENY。目标目录缺失则 INDETERMINATE，即使没有该权限边；read/write互不隐含。此显式前提按 reviewer后续发现补齐，不代表 owner旧例正确。|
|2. 正常空域|无 B；有 B/R但完整 E为空；只有完整非 P 边|均 DENY。无 B 时可据前序完整空域证明跳过依赖阶段；仍验证 P目录。未读/失败不算完整空域。|
|3. 正常多路径|不同 role 的有效 G；同 role 的不同正常 permission 边；不同 role共享 permission ID|不因单列 role_id/permission_id 重复误判；有 G 则 ALLOW。|
|4. 局部 scope|tenant/project/kb 各合法；附带合法上下文 ID|单独存在 DENY；加 G 则 ALLOW；局部路径永不升级 global。|
|5. scope 异常|NULL、空、大小写/填充/未知 scope；global 带非空 ID；局部必需 ID 缺失/纯空白；其他局部字段纯空白|P相关变体单独存在及加 G 均 INDETERMINATE。|
|6. 时间边界|expiry 分别 <t0、=t0、>t0、NULL；不同带时区表示的同一时刻|依次 DENY、DENY、ALLOW、ALLOW；等价时刻判断一致。|
|7. 非法时间|P相关 expiry 无时区、不可解析、无穷；非法 t0|均 INDETERMINATE，不能按“已过期”处理。|
|8. binding 重复|P相关 B 不同物理 ID、NULL/空串等价键；expiry 相同/不同/已过期|均 INDETERMINATE；expiry 不参与逻辑键，不能先过滤过期行。|
|9. 非目标例外|G加完整无 P role 的 B逻辑重复；再分别引入同 B物理 ID 重复、解码失败、重复非 P edge|仅首项 ALLOW；后三项 INDETERMINATE。不能把解码失败洗成非目标事实。|
|10.结构损坏|B→R/E→D 悬空；非法 ID；归属错配；B/R/E/D 各自物理身份重复；edge组合重复|均 INDETERMINATE；加 G 不改变结论。|
|11.目录闭包|无 B 时 P 缺失/重复；非 P 坏 code；S4b 域外同 code另 ID、缺行/ID 不对应|均 INDETERMINATE；S4/S4b 同一物理行各出现一次正常，不算目录重复。|
|12. code 精确性|非 ASCII、大写、填充、格式错误；100/101字节边界|合法且≤100字节才可参与；非法为 INDETERMINATE。合法 code仍须满足其余完整性与关联条件。|
|13. 完整性状态|各必需阶段逐项缺失、失败、截断、扫描/迭代/关闭错误、混快照、证明缺失；非法跳过|均 INDETERMINATE；空 slice 或已找到 G 都不能替代完整性。|
|14.事务相位|暂定 ALLOW、DENY 分别配 pending/failed/unknown/rollback；正常成功对照|前四类无可消费 ALLOW/DENY，消费检查 INDETERMINATE；正常成功仅在合成模型内满足消费条件，不证明真实授权。|
|15. 恢复与自然过期|失败后全新上下文：修复后有 G/完整无 G/仍坏；独立 A/B 满足 t0(A)<expiry<=t0(B)|依次 ALLOW/DENY/INDETERMINATE；自然过期 A ALLOW、B DENY；不复用旧结论、失败 facts 或自动重放写。|
|16. 不变量|原始行顺序排列变化；相同输入重复分类；非法 fixedPermission；缺失/错配上下文|排序与重复调用不改结果；非法 fixedPermission、缺失或错配上下文 INDETERMINATE。|

全部离线变体要求确定性、无 I/O、无配置值读取/写入及配置变更成功审计调用；无 UI 新增。denial audit 不作存在/不存在或字段值断言。物理身份检查在各自关系内进行，不将不同表的相同数值 ID 当作冲突。

###3.1 不可用 fake 替代的边界

“客户端 JSON/旧句柄不能构造生产授权能力”需要区分证据方式：未来以接口可见性、调用路径及受控边界检查验证。不能要求纯函数识别一份内容完全相同但来源虚假的 facts，也不能发明生产注入入口来测试它。owner §2.2 已正确限定其能力。

合成 complete/committed、snapshot label、hash、请求 ID 或相位枚举，都不能证明实际数据源、完整扫描、可见性、同一 RR事务或 COMMIT 成功。离线模型对这些条件的分支覆盖不是生产受控引用发行的验收；后者须由未来可信 adapter 的独立审查与环境证据证明。

##4. 建议边界与后续复核

- 有界建议仅限继续纯分类离线资产准备；原有界 READY评估已被 §2.1后续 reviewer发现限定。owner旧例 oracle须改，窄采用/优先级须补；等待 owner新准确版本按影响复核，不把原结论跨版本继承。
-仍未 READY：生产 adapter、真实完整性证明、受控引用发行、RR/COMMIT、路由/wire、mode、CAS、迁移及正式整单验收；不能继承本建议作为准入。
- 离线验收输入、资源边界与预期仍需冻结，非作者 reviewer及协调方按各自权限作独立结论；本文不代替其角色。
- 后续 owner 有修订，必须绑定新的 bytes/hash，按影响重新核对合同、矩阵及边界；本版本结论不自动继承。不得通过降标准、隐藏失败或改变预期绕开问题。
-主要剩余风险是把 synthetic 条件满足误报为生产证明，或把本子切片冒充正式070.01完成。

##5. 实际执行及审计

本次评估仅只读文档、摘要、字节数及 Git HEAD。只读摘要/字节数/HEAD核对命令 exit0；这些不是业务测试结果。应用测试入口/exit不适用，全部矩阵为 NOT_RUN。

隔离测试0次，未使用数据库或外部服务替身；真实 PG、Neo4j、Milvus、Go/Python运行态与写入均未取证，生产未验收。不使用 CLOSED 表述。

未运行应用、服务、build、generator或测试；未读 `.env`、共享凭据，未启动监听、连接数据库、触碰共享 dev 或调用外部计费服务。无 commit/push、发布、部署。经协调方本次明确要求，仅将已完成结论固化为本新文件；未修改 owner 原件或任何正式状态。本文原始 bytes/hash 随交接回复报告，不把该摘要写回本文形成自指。
