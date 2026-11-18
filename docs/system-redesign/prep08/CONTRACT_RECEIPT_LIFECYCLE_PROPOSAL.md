# 正式源合同 Receipt 生命周期提案

日期：2026-11-19。作者：本会话正式源合同架构作者角色；平台原生作者/QA/reviewer 实例 ID 尚未核验，不能以角色别名冒充 nativeID。状态：`PROPOSED / UNSIGNED / NOT_READY / NOT_RUN`。本文件仅提方案；不修改任何正式 source、fixture、生成视图或 checker，不签收任何合同，不将任何工单改为 READY。

##1. 问题与目的

当前正式 source validator `design_model.validate()`仅支持 `DRAFT_NOT_SIGNED` / `receipt=null`；没有设计签收 validator，也没有已证明存在的 READY gate。负向 guard 拒绝非空 receipt。不得从 prep08 工作材料推断正式 gate 已存在。本文只提出未来机制，不改变此事实。

建议只增加**设计阶段静态合同签收 receipt**。它不证明代码实现、运行状态、部署准入，不是 READY、implementation 或 test 授权。消费者仍须独立满足本单所有证据。若未来要有 READY gate，必须作为单独正式 source、schema、owner、测试和运行验证交付，不得声称本提案或现有 `design_model.validate()` 已提供该 gate。

##2. 建议的状态机与确定性规则

以下状态、字段和迁移均为 proposal，未获批准、未实现：

| 当前状态 |事件/条件 | 新状态 | consumer 可引用 |
|---|---|---|---|
| 无历史 | 新 receipt通过全部验证，独立 reviewer结论 `APPROVED_FOR_DESIGN_RECEIPT` | `DESIGN_SIGNED` | 是，仅设计证据 |
| 无历史 | reviewer结论 `CHANGES_REQUIRED` | 不创建 receipt；工作审查结论保持 `CHANGES_REQUIRED` | 否 |
| 无历史 | reviewer结论 `REJECTED` | 不创建 receipt，阻塞 | 否 |
| `DESIGN_SIGNED` | 任一绑定输入、consumer set 或 schema 不一致 |计算态 `STALE` | 否 |
| `DESIGN_SIGNED` | 经核验的授权签署者提交含理由的撤销事件 | `REVOKED` | 否，立即阻断 |
| `DESIGN_SIGNED` | `validation_time >= expires_at` |计算态 `EXPIRED` | 否 |
| `STALE`/`EXPIRED`/`REVOKED` | 新输入经独立审查签收 | 新 receipt ID 的 `DESIGN_SIGNED` |仅新记录 |
| 任意状态 | 未知事件、非法迁移、重复 ID、手改状态字段 | 验证失败 `BLOCKED` | 否 |

- 唯一权威状态为按合同排序、连续 sequence 的 append-only `receipt_history` event；每事件含 `event_id`、`receipt_id`、`event_type`、`resulting_status`、`previous_event_sha256`，首事件 previous 为 null，后续链接前一事件的 canonical event digest。无事件时不存在 receipt。签收 event 的 `resulting_status` 必须为 `DESIGN_SIGNED`；撤销 event 必为 `REVOKED`；`CHANGES_REQUIRED`/`REJECTED`只能存在于审查记录，绝不可作为 receipt event。顶层 receipt `status`不是独立事实，必须等于针对完整历史重放所得当前状态；不一致即 BLOCKED，禁止修一处来覆盖历史。`current_design_receipt_id` 必须等于重放后唯一一个未撤销、未过期、未 stale 且输入匹配的签收 receipt ID；若没有则必须为 null。多于一个当前有效者、非 null 指向旧状态、或 null但有唯一有效签收均 BLOCKED。consumer只能引用此唯一 current receipt。
-结论枚举仅 `APPROVED_FOR_DESIGN_RECEIPT`、`CHANGES_REQUIRED`、`REJECTED`。只有第一项可产生 receipt。`CHANGES_REQUIRED` 后由原作者修订，绑定新准确输入 SHA，再由同一 reviewer复核；仍需修改则继续退回。作者不得签 reviewer 位；reviewer 无法复核时必须由独立治理流程记录替换，不得声称为同一 reviewer。
- `IMPLEMENTATION_SIGNED`、`READY`、`TEST_PASSED`、`RUN_ACCEPTED` 均不属于设计 receipt 状态，不能生成或推导。implementation receipt、测试验收、运行闭环、逐单 READY gate 须有未来独立获批的正式 source、schema、owner、测试和运行验证；其存在性及运行态当前未证明。
- 任一 source、正文、fixture、producer scope、consumer 集合或 schema version 改变，receipt计算为 `STALE`。consumer 新增不得继承旧签收；移除也须重签。直接依赖须与 source 两侧登记精确一致；conditional dependency只是适用条件，不是 direct receipt 的替代。旧 consumer ledger 引用 stale/revoked/expired receipt 一律 `BLOCKED`，保留旧引用和原因，不自动改指新记录；恢复须新 receipt 加 consumer 显式更新并重验。
- 撤销是 append-only `REVOKED`事件，保留原签收。引用解析沿 receipt 引用图即时传播 `BLOCKED_REVOKED_DEPENDENCY` 至直接及传递 consumer，不静默更换引用。
-过期策略及其批准必须作为独立 governance policy source版本化，包含 policy ID/version、有效期上限、批准人凭证、批准事件 digest、批准时间和生效时间；receipt绑定该精确 policy digest。签收前须检查策略批准链有效。默认 `expires_at` RFC3339 UTC 且 `validation_time >= expires_at`即过期；`NO_EXPIRY`仅在 policy 明文允许时接受。验证输入 manifest 必须冻结单一 `validation_time`、policy source SHA、可信时钟来源/取值记录；同一验证批次所有 receipt 共用该时间，禁止按 receipt 分别取当前时钟。缺策略、批准、时间或 trust evidence 一律 BLOCKED。过期保留历史并须新 ID 重签。

###2.1 确定性摘要与 validate 算法（proposal）

所有摘要算法须在未来批准后由 source validator 实现，本提案不宣称已实现：

1. 输入锁定为同一 Git tree/input manifest，列明每个 source path、blob SHA、schema version、policy source SHA、trust-store/trust-anchor set SHA、撤销信息快照 SHA、可信时间来源及唯一 UTC `validation_time`；此 manifest digest 是每份 QA/reviewer decision 的绑定输入。任何证据无法冻结或时间不可证明则 BLOCKED。解析 JSON 时拒重复 key。closed schema `v1` 拒绝未知字段；必填字段不得缺失/空值，拒 `UNKNOWN`、`TBD`、`EXAMPLE-ONLY`、`<...>` 等 placeholder；列表不许重复 ID。兼容旧数据仅允许 `receipt:null`，不允许缺失或任意非空旧 receipt 自动转换。
2. canonical JSON 使用 RFC8785 JCS，UTF-8、无 BOM、无尾换行；拒 NaN/Infinity。digest 为 canonical bytes 的 SHA-256，小写64位 hex。路径限仓库相对 POSIX 路径且解析不得越界。合同正文绑定原始文件字节 SHA-256，不做换行归一化。
3. `contract_entry_digest` 对象精确定义为 `{schema_version, contract_id, title, document, owner_role, producer_unit, producer_work_package, consumer_work_packages, consumer_units}`，consumer 数组按 UTF-8 字节序排序。字段来自 `CONTRACT_OWNERS.json` 单一对应条目；排除 status、receipt、历史/current pointer、implementation_authorized，避免自哈希。
4. `fixture_snapshot_digest` 对象为 `{fixture_schema_version, fixtures:[{fixture_id,path,raw_file_sha256}]}`，按 fixture_id 字节序排列；fixture source 的原始字节单独 SHA-256。必须在签收前冻结 snapshot，排除 receipt/history/本次签收记录。无 fixture 时必须有显式空数组及获批 fixture_policy，不可省略。
5. `receipt_payload_digest` 投影必须闭合包含所有影响判定的值，精确定义为 `receipt_id, kind, schema_version, contract_id, contract_entry_digest, contract_document_path, contract_document_sha256, producer_unit, producer_scope, consumer_units, consumer_work_packages, fixture_snapshot_digest, signed_at, expiry_policy, expires_at, owner_role_binding, author_role_binding, qa_role_binding, reviewer_role_binding, owner_evidence, author_evidence, qa_evidence, reviewer_evidence, qa_conclusion, reviewer_conclusion, qa_input_manifest_digest, reviewer_input_manifest_digest, responsibility, open_items, implementation_authorized, execution`。review conclusion、签署人、时间、范围、evidence reference、凭证摘要、policy批准摘要均必须被摘要覆盖，任何审查结论不得位于 digest 外。receipt payload 内每个 role evidence 都包含凭证 envelope 的完整字段与凭证字节 SHA-256。receipt_digest 不覆盖自身、事件链和 current pointer；事件链 event digest覆盖 `event_type, resulting_status, receipt_id, receipt_payload_digest, signer_role, signer_credential_digest, event_time, reason, previous_event_sha256`。独立角色签名必须各自签署同一个 receipt_payload_digest，并用事件分别证明具体角色与结论；reviewer 的批准签名同时覆盖 reviewer conclusion=`APPROVED_FOR_DESIGN_RECEIPT`、所审输入 manifest digest 和最终 payload digest。这样不得在摘要外更改结论/签名主体。摘要不循环引用签名字段：payload 包含证据与签名材料的 hash，不含对 payload digest 的签名值本身；event digest 再承诺 payload digest 与签名凭证摘要。
6. 身份凭证 envelope 提案字段为 `{credential_format, issuer, subject, subject_key_id, issued_at, not_before, expires_at, credential_sha256, signature_algorithm, signed_payload_digest, transparency_inclusion_proof_ref, revocation_status_ref, trust_anchor_id, trust_anchor_sha256, identity_mapping_ref}`。允许的具体格式/算法、CMS/JWS profile、签名域分隔、透明度日志 operator/key、inclusion/consistency proof、吊销 API 响应格式与 freshness、trust anchor 生命周期/轮换/撤销，必须由未来版本化 identity policy source逐项白名单定义；不得由此文件臆定标准 profile 或外部可信根。验证需从 receipt签名追到组织批准的 trust anchor，验证签名、subject映射、证书有效期、日志证明、吊销状态及响应新鲜度。未知 issuer/algorithm/key/anchor、没有可达且已批准 trust anchor、透明度或吊销来源不可达/过期、subject mapping不明确一律 `BLOCKED_IDENTITY_UNVERIFIED`。alias 和 `credential_ref`仅定位证据，不构成身份证明。
+7.角色绑定由经过批准的 identity policy定义 canonical `subject_id`。author、QA、reviewer 必须同时满足各自角色授权；三者 subject_id 两两不等，凭证公钥/subject key不得共用。owner 可以与 author相同，但不能与 QA/reviewer 相同；owner若执行签署 event则使用自己的角色授权，并另留审计绑定。QA不得 author/reviewer兼任；reviewer不得 author/QA兼任。任何冲突或无法从 trust chain导出稳定 subject_id均 fail closed。每个 role decision签署角色、主体、输入 manifest digest、decision enum、时间和 receipt payload digest，所有签名/decision evidence均进入 digest闭环。
8. deterministic validate 顺序固定：冻结并核对 manifest及可信 validation_time/policy/trust snapshot →解析/重复键 → closed schema与版本 → 字段/枚举/placeholder/唯一性 → registry、producer、consumer/direct dependency集合 → 正文及 fixture原始 SHA、entry digest → 按批准 profile验证签名链、trust anchor、透明度、吊销快照及角色绑定 → 验证所有 author/QA/reviewer/owner decisions与payload digest互相闭合 → 按 sequence重放事件并核撤销/过期 → 顶层 status/current pointer唯一规范 → 返回 `VALID_DESIGN_RECEIPT` 或确定性 `BLOCKED_*`。任何差异 fail closed；不得自动规范化源数据后接受。
7. 正负 fixtures 必须保留 expected canonical bytes、digest 与字段清单。用于 receipt 测试的 test-only fixture 在算快照前剔除 receipt 字段；不得把 receipt 自身纳入被哈希对象。schema migration 必须显式从旧版到新版逐版本迁移，保留原摘要/原始版本；降级只允许在未有新版本 receipt 时，或按正式迁移方案封存新记录并保持其不可消费，绝不以重算改写历史签收。

##3. Receipt结构建议：嵌入式当前指针 +追加历史

建议在 `CONTRACT_OWNERS.json` 合同条目使用类型化字段 `receipt_history: []`，保留既有 `status` 和旧 `receipt` 字段作为兼容迁移期的只读字段；新增 `current_design_receipt_id: null` 指向历史记录。不要另建顶层 registry：目前合同数少，嵌入便于单合同审阅、验证和 generator 使用，避免 registry 与 owner source 双主；历史 append-only 保证版本/撤销可追溯。若日后 receipt 数量增长，再迁移专门 registry，仍由合同 source 声明唯一引用，不复制状态。

迁移期规则：旧 `receipt` 必须严格保持 `null`；任何字符串、任意对象均拒绝，不作自动转换。`receipt_history` 缺省可只允许旧格式读入，空列表等价无 receipt；不得因为省略字段、空值或 `status` 文本推断签收。正式迁移完成后可在明确 schema version 下移除旧字段，禁止静默兼容宽松值。

##4.设计 receipt 必备字段与示例（纯提案，虚构值，不是正式 receipt）

有效设计 receipt 至少要有：稳定 `receipt_id`、`kind=DESIGN_CONTRACT`、状态、合同 ID、合同 source SHA-256、合同正文路径与 SHA-256、关联 producer unit / package、限定的 producer scope、明确 consumer set（直接消费者 ID，且与正式合同登记一致）、fixture SHA-256（及 fixture IDs/版本）、签收时间、具名 owner（人名或稳定 agent alias，身份来源/平台 nativeID需另核）、独立 QA 与 reviewer（具名且不同身份、不同于作者；各自范围、结论、绑定 SHA、日期；reviewer 遇 CHANGES_REQUIRED 后不得由作者代签）、QA test plan/执行状态与命令/exit/环境/输入版本，未运行边界必须明确 `NOT_RUN`，以及责任、未决项和变更/撤回理由。若测试未运行，设计 receipt仍可签收纯设计，但不得标注测试通过；测试状态不能由省略字段表示。

以下示例只说明字段形状，所有名称、hash、ID均为占位，不可复制为 formal source、不可满足 validator：

```json
{
 "receipt_id": "EXAMPLE-ONLY-C-API-DESIGN-v1",
 "kind": "DESIGN_CONTRACT",
 "status": "DESIGN_SIGNED",
 "contract_id": "EXAMPLE-ONLY-C-API",
 "contract_source_sha256": "<64-hex-of-exact-contract-entry-and-schema-input>",
 "contract_document": "EXAMPLE-ONLY/API_DATA_CONTRACT.md",
 "contract_document_sha256": "<64-hex-of-exact-document>",
 "producer": {"unit_id": "EXAMPLE-ONLY-N-010.01", "scope": ["<explicit design boundary>"]},
 "consumers": ["EXAMPLE-ONLY-N-040.01"],
 "fixture_source_sha256": "<64-hex-of-exact-fixture-source>",
 "fixture_ids": ["EXAMPLE-ONLY-F-API01"],
 "signed_at": "<RFC3339 timestamp>",
 "owner": {"person_or_agent_alias": "<named owner>", "native_id": "UNKNOWN_NOT_VERIFIED"},
 "author": {"alias": "<named author>", "native_id": "UNKNOWN_NOT_VERIFIED"},
 "qa": {"alias": "<independent QA>", "identity_credential_ref": "<verifiable independent credential reference>", "conclusion": "DESIGN_SCOPE_REVIEWED", "input_sha256": "<64-hex>", "test_status": "NOT_RUN", "boundary": ["<what was reviewed>", "runtime behavior not established"]},
 "reviewer": {"alias": "<independent reviewer>", "identity_credential_ref": "<verifiable independent credential reference>", "conclusion": "APPROVED_FOR_DESIGN_RECEIPT", "input_sha256": "<64-hex>", "date": "<RFC3339 date>"}, 
 "responsibility": ["<owner accountability>"],
 "open_items": ["<explicit unresolved item>"],
 "implementation_authorized": false,
 "execution": "NOT_RUN"
}
```

`identity_distinct=true` 不构成证据，且不得进入正式 schema。CMS/JWS等格式名称、透明度来源或吊销 API 名称本身不代表可信；只有经版本化 governance identity policy显式批准 profile、trust anchor和验证材料后才可能接受。外部可信根未知/未批准时一律 `BLOCKED_IDENTITY_UNVERIFIED`。native ID unavailable 时必须有上述完整凭证信任链；alias+reference不够。本次 native ID、组织签名凭证、trust anchor、透明度证明和吊销快照均不可用，因此本次不能签收，不能填占位或假签名。示例全是 placeholder，永不可用于正式 source；日期用实际时间，不倒填。

##5. 校验器、生成视图及测试改动（仅规划）

### `design_model.validate`

1. 引入显式 schema/version 与 receipt validator；禁止仅靠字段存在、`status` 字符串或 truthiness 接受。校验枚举、必需字段、SHA 格式/实算、合同 ID、producer/consumer 与 source registry 一致性、fixture ID/SHA绑定、有效历史唯一性、append-only 历史、签署人身份可验证及作者/QA/reviewer 身份两两独立。
2. `DESIGN_SIGNED`仅在 receipt 完整有效且所有 digest 与工作区输入匹配时有效；无 receipt 时仅 `DRAFT_NOT_SIGNED` + `receipt=null`通过。`CHANGES_REQUIRED`、`REVOKED`、`STALE` 均不得供 readiness gate 消费。有效设计 receipt 的输出只暴露 `design_receipt_valid=true`，始终 `implementation_authorized=false`；`resolve()` 不把 receipt 转换成实施授权。
3. 把“消费者收到 producer设计 receipt”与“消费者 READY”区分：receipt仅满足对应合同证据条件之一；每个 consumer仍须拥有自己的 QA/reviewer、全部 direct dependency receipt、完整验收输入/回滚/资源/工程 gate。该 checker目前是结构校验，不能冒充完整 READY gate，需由 order readiness checker 按版本化 receipt 引用及 consumer direct evidence 独立判定。
4. 增加旧字段迁移分支严格拒绝旧格式伪收据，负向错误信息可定位具体合同/receipt/字段；加入撤销、旧版本、错合同、source/fixture hash drift、消费者集合漂移、身份重合、reviewer CHANGES_REQUIRED、空测试声明、测试结果伪造等案例。

### `generate_design.py` /生成视图

`CONTRACT_OWNERS.md` 应展示有效设计 receipt ID、精确输入版本、签收人与QA/reviewer结论、测试状态/边界、当前状态；未签仍明确 `DRAFT_NOT_SIGNED`，历史撤销/过期/漂移显示不可消费原因。`DEVELOPMENT_PLAN.md`仍明确所有 work package/unit `PROPOSED_NOT_RELEASED`，列出“设计 receipt不是 READY/implementation authorization”；`RESOLVED_PLAN.json` 增加只读 receipt validity/consumer evidence 状态及显式 `implementation_authorized:false`。生成器不可签发 receipt、不生成身份、不改 order status。默认生成会覆盖整套视图，执行前需逐文件预览并核准差异。

### Fixtures / verify guards / contract tests

`FAILURE_FIXTURES.json`只在增加对应 receipt 生命周期负向场景时修改；fixture 的正式 source SHA随 receipt绑定将形成自指风险，应明确规范为 receipt绑定“用于该签收的 fixture snapshot SHA”，而非把 receipt 自身放进被哈希对象。source SHA计算必须定义 canonical serialization、字段投影及换行规则，避免嵌入 receipt 后循环摘要。

更新 `check_design.py::negative_checks`：现有 “receipt=imaginary receipt 必须拒绝”继续保留，新增一条明确有效的 fixture receipt通过设计合同验证（只能用 test-only fixture，不得插入正式源或赋予生产合同效力）；有效 receipt 的 `implementation_authorized`仍 false；任意/篡改/伪造 receipt 必拒绝。另建独立 receipt schema unit tests 覆盖状态机、digest、身份、历史与撤销。更新 generator golden/view tests及 `--check` drift 检查。正式源测试须证明30单 order ledger/readiness 数量和原始状态不变，不将任何单自动置 READY。

##6. 与正式订单 source 的关联及 Ready gate

`NEW_TASKS.json` 的 contract IDs / unit dependencies 与 `CONTRACT_OWNERS.json` producer/consumer声明是不同集合，未来 source owner 必须明确定义 direct contract dependencies 与 conditional dependencies 的映射及适用条件，不能假定两者等价。proposal规定 receipt consumer set 与 owner source直接消费者集精确匹配；条件依赖在条件触发时另由独立 gate处理，不宣称现行 validator 已处理。未来正式 order ledger 可只引用 receipt ID 和 digest；旧引用遇撤销/过期/stale 必须阻塞，consumer owner 显式更新。

目前 formal `design_model.validate()` 是 DRAFT/null 校验，不是 READY gate。prep08 `ORDER_EXECUTION_LEDGER.json` 是 author draft pending independent review，且 `contract_receipts` 当前为空；它不是已验收 formal source 或运行 gate。真正逐单 READY gate 若需建立，须独立批准 source/schema、指定 owner、独立 QA/reviewer、绑定准确 SHA 并运行验证。设计 receipt绝不使订单、implementation 或 test READY。

##7. 源改动文件集、责任与步骤

只有完成非作者 QA/reviewer 对本 proposal 的审查、正式 owner 批准 schema 后，才由唯一正式 source owner 发起单独变更：

- 必需：`docs/system-redesign/CONTRACT_OWNERS.json`（加入版本化 receipt schema/历史，填入的任何正式签收必须由实际具名责任人提交）；
- 必需：`docs/system-redesign/design_model.py`（schema、摘要、生命周期与语义校验）；`generate_design.py` 若数据接口需要修改；
- 必需生成视图：`CONTRACT_OWNERS.md`、`DEVELOPMENT_PLAN.md`、`RESOLVED_PLAN.json`；逐项 diff审批，不接受无关漂移；
- 必需验证：`check_design.py` 与独立 receipt schema/contract fixture tests；
- 条件：`FAILURE_FIXTURES.json`（只增加生命周期测试需求且先处理摘要自指规则）；正式 readiness/order ledger source仅在其 owner 同意 schema 后作为独立变更，不能由此提案自动编辑 PREP08执行台账；
- 文档交接：更新独立 QA/reviewer记录及验收状态；不得由作者自审。

顺序：冻结规范与 canonical digest → owner实名/身份映射 → 非作者QA构造独立正负例 → 非作者reviewer审查准确SHA → source owner修改正式source与 validator →生成前后 diff → fixture/schema/negative/generator/order-gate tests → reviewer复核最终head与测试SHA →仅记录实际有效 receipt → 按订单重算 READY。设计receipt状态更新绝不触发实施自动化。

##8. 回滚与风险

以 schema version 控制迁移；保留原 source 快照和旧生成视图 SHA。回滚时先将新 receipt 标记不可消费/移出当前指针，再恢复旧 validator 与旧视图；不得在新 validator 下删除审计历史，亦不得把曾签收的新版合同冒充旧版签收。若旧 checker 无法识别新字段，应先回滚为原 schema（仍保持全部 `DRAFT_NOT_SIGNED` / `receipt:null`），不复制/转写未知 receipt。任何 source/document/fixture hash 不匹配即 fail closed，影响直接 consumers，不能手动覆盖为有效。

主要风险是摘要定义不一致、receipt 与 fixture 循环引用、身份别名不可证明、生成视图漂移、receipt 状态误被实现系统当授权，以及将 producer receipt误作消费者 READY。通过严格 typed validator、canonicalization 契约、nativeID/身份替代证据规则、独立 order gate 和永久 false implementation authorization约束。

##9. 当前基线、准确输入摘要与 NOT_RUN

proposal revision 基于 HEAD `00b5eddc681c5b17dcafe801a2eabc9410cc7edd`（2026-11-19）；开始时已有用户改动，保持不动。修订本段时重新计算的精确 SHA-256：本提案不在自身内容中记录自身 SHA（避免自引用）；最终 SHA 在交付记录中给出。`CONTRACT_OWNERS.json` `bda012725040fc798deefb01d6638ee8b57501b84d5b7dad293db2eaeda0f516`；`design_model.py` `c9db5ada51dfbc552770d2bf2ff48c9de46537901e4da0ff09160a10ce93f1d4`；`NEW_TASKS.json` `2052eb403842497046ef779b5c0fd352ffaceed3f12e573b6fb2a1aa4b49b46b`；`FAILURE_FIXTURES.json` `8937fab9c52fbc6b6949d743b2aeff2c52a7829801f27465f5998026ecd91b5b`；`prep08/ORDER_EXECUTION_LEDGER.json` `c8fc113d1baffadda72cdba5ebb844c03484addcf16aa8310a4268dd1236ad42`。`generate_design.py`、`check_design.py` 不作为本次算法/验证输入。正式 validator现状仅 `DRAFT_NOT_SIGNED` / `receipt=null`；prep08 ledger 是草案、receipt 引用为空；未证明存在 READY gate。native ID、独立可核身份凭证、批准 trust anchor、透明度证明、吊销快照均不可用，本次不能签收，不生成 receipt 或假签名。

验证器、fixture、generator、tests、READY gate：`NOT_RUN`；不声称测试 exit code 或通过。30单不改，receipt 数为0，30单均 `DRAFT_NOT_SIGNED` / `receipt:null` / `implementation_authorized:false`，execution `NOT_RUN`；无 implementation/test/READY 授权。仅本提案文件有意修改；未触碰正式 source、fixture、生成视图、共享 dev/服务/凭据。提交后应记录该文件实际 SHA-256 与新 commit SHA，并交回同一 reviewer 对准确新 SHA复核；在其独立复核前保持 `PROPOSED / UNSIGNED / NOT_READY / NOT_RUN`。
