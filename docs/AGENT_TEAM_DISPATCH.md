# GraphInsight 智能体团队与首批任务

2026-11-18。总工程师为当前主智能体 `/root`，负责调度与工程准入。按用户要求，当前不配置人类工程师作为代码 reviewer。用户保留产品范围与授权决定，日常研究、修订和已授权范围内的工程协调由团队推进，不逐动作请求确认。

## 当前能派什么

结论：可以派准备整改任务；尚不能直接下发业务编码。当前最新独立深审为 [CHANGES_REQUIRED](system-redesign/coverage-audit/external-review/REVIEW_REPORT.md)，8 份需求和 30 张工单仍是待审/HOLD，具体字段与关键技术决策尚未冻结。17 包/51 单元是设计计划，不是可开工证明。

初审阻塞包括重试状态 oracle、正向贯通 case、配置 CAS 双写用例、GC 资格证据门、整父包硬依赖，以及入口分类、追溯和全局配置前置错误，详见历史 [CA-001–013](system-redesign/coverage-audit/external-review/FINDINGS.md)。本轮有界整改与非作者复核结果见下节；不沿用这些已修问题作为当前未关闭项。当前业务准入仍被具体 API/schema/物理机制、期限/容量/质量决策、逐操作需求冻结与工程基线/版本化交接等开放事项阻塞，只影响消费它们的工单。不以“没有把整个 WeKnora 看完”或签名数量本身作为统一阻塞理由。

## 实际已下发的准入审查

|实际实例|只读范围|当前结果|
|---|---|---|
|`/root/coverage_gate`|来源研究、覆盖和最新需求深审|已返回：可准备整改，业务编码不可直接下发|
|`/root/task_readiness`|N 单元、需求工单、合同与最新状态|已返回：准备工单可派，需求/合同及关键 oracle 尚未闭合|
|`/root/independent_process_review`|AGENTS 与工程流程中的职责分离|已返回：作者/QA/reviewer 分实例；本次新版协作规则另行复核|

三个实例均未改文件或执行应用测试。它们的准入审查不是修复任务完成证明。本文由总工程师编写，流程新版须经非作者复核；评审结果另记，本文不自称已批准。

## 常设角色与禁止交叉的职责

|角色|职责|同一交付的限制|
|---|---|---|
|总工程师|分解/排序、分配实例、核对依赖、汇总独立证据并作工程准入决定|不兼任自己编写产物的唯一审查者；不覆盖未关闭阻塞，不自行扩授权|
|需求智能体|来源反查、用户流程/界面/恢复、范围与复用映射|不把竞品发现自动纳入产品；不自行签收所写需求|
|架构智能体|提出并细化合同、兼容与迁移决策|由独立架构 reviewer 复核；现有待审机制不直接转实施|
|开发智能体|实现获授权的 READY 工单、自测、交付准确差异|不改需求来适配代码，不作独立 QA 或自审|
|QA 智能体|从需求独立设计/执行用例，核对预期和实际副作用|不修业务代码，不将开发自测复述成独立验证|
|review 智能体|从来源、合同、diff 和原始测试证据反查，给出可否准入结论|只读被审对象；发现退回作者，不边修边审或代填未运行证据|
|工程维护智能体|基线、材料版本、CI/保护、隔离资源与集成执行|实际合并/push/环境操作依各自授权，不因角色获得无限权限|

角色是职责，不意味着七个实例同时在线。目前最多总工程师加三个子智能体，可按“作者与测试设计→修订冻结→独立 QA/review→总控裁决”轮换。每张工单记录具体实例 ID，不能只写“需求工程师已签收”。review 尽量使用新的上下文，仅提供固定材料、原始证据和中性任务，不以作者结论作通过前提。

## 首批整改单与实际派发状态

本表是准备任务安排，不是新产品功能或业务开发准入，不复制 N 系列另造业务 DAG。PREP-01/02/03 的有界修订已分别获非作者复核：PREP-01 复核 CA-001–005/011/013，PREP-03 复核 CA-008–010/012 的设计修订，PREP-02 复核 CA-006/007 及正式工单必需 case 同步。因此 CA-001–013 所列本轮修订有对应有界复核证据；这不等于全部需求或技术合同签收。初审中另发现的重复关系防护与循环准入歧义，均由作者修正、原 reviewer 复核核销。PREP-04 与 PREP-05 的限定准备审查已通过；PREP-06 已由 `/root/readiness_final_review` 完成逐单独立审查：30/30 BLOCKED_FOR_IMPLEMENTATION_READINESS（不是所有准备工作停工），见 [PREP-06 报告](PREP06_READINESS_REVIEW.md)，冻结 SHA `0637c3ca77b3a68badd159181fc89b1841d85d3f6bd623fce2ea20e0894b2a8b`。30 张业务工单仍为 HOLD_NOT_AUTHORIZED/NOT_RUN，实施授权为 0。

|准备交付|作者实例|非作者 reviewer 与准确结论|证据|
|---|---|---|---|
|PREP-01 覆盖与追溯|`/root/coverage_repair`|`/root/prep01_review`：有界源码/结构修订通过|[独立复核](system-redesign/coverage-audit/PREP01_INDEPENDENT_REVIEW.md)，含冻结摘要及重复边防护核销|
|PREP-02 需求与工单|`/root/task_readiness`|`/root/prep02_review`：PASS_BOUNDED_REQUIREMENT_REPAIR|[独立复核](system-redesign/requirements-release/PREP02_INDEPENDENT_REVIEW.md)，含原时序歧义与最终核销|
|PREP-03 验收设计|`/root/qa_contract_repair`|`/root/prep03_review`：PASS_BOUNDED_DESIGN_REPAIR|[独立复核](system-redesign/revision-audit/PREP03_INDEPENDENT_REVIEW.md)；其工单待同步事项由 PREP-02 最终版本补足|
|协作规则|`/root`|`/root/workflow_review_v2`：PASS_BOUNDED_WORKFLOW_REVIEW|[独立复核](AGENT_WORKFLOW_REVIEW.md)，初次审查摘要只覆盖该次冻结快照；本派单表状态后续更新另作记录|
|PREP-04 架构决策登记|`/root/prep04_arch_decisions`|`/root/prep04_05_review`：PASS_BOUNDED_ARCHITECTURE_REGISTER_REVIEW|[PREP-04/05 独立复核](PREP04_05_INDEPENDENT_REVIEW.md)；8 项 ADR 仍 OPEN/UNSIGNED，不是技术选型批准|
|PREP-05 工程基线审计|`/root/prep05_baseline`|`/root/prep04_05_review`：PASS_BOUNDED_BASELINE_AUDIT_REVIEW；报告 SHA `d3e49faabb60a151eb8266bcb8b06d6dad423d50db2c6e92f8f7593193018ac5`|[PREP-04/05 独立复核](PREP04_05_INDEPENDENT_REVIEW.md)；生产基线、实时远端、材料交接和平台门禁仍未知|

最终受限文档检查：`build_requirements.py --check`、`generate_design.py --check`、`check_design.py` 与 `git diff --check` 均 exit 0；17包/51单元、38父意图/148case、28负向文档输入拒绝，实施放行仍为0。148case是未来验收设计，不是业务测试通过数。应用/隔离测试未运行，Neo4j/Milvus/Go/Python真机未取证，生产未验收，未触碰共享dev、提交或push。PREP-05 审计已独立复核，但正式材料版本化交接仍未完成；本机报告存在不等于远端可取回。

|ID / 角色|精确范围与产物|验收判据与依赖|
|---|---|---|
|PREP-01 需求覆盖作者|CA-001–005/011/013：纠正 HTTP/route/注册/wrapper 分类，多对多来源映射，上传残留与合并行为，B02 主证据与 OOS 分离；统一当前摘要|来源逐边回查；保留 ID 迁移与历史口径；删反向边/误标定义应被拒绝；范围不扩。需 reviewer 读源复核|
|PREP-02 需求合同作者|CA-006/007：逐操作补本期正常/异常/恢复与 UI；去除整包硬前置，拆全局配置与 KB 资源授权前置|具体字段/状态/动作可验；050.01仅消费真实单元祖先/合同凭证；有权限无 KB 可访问全局配置；消费 PREP-01 的相关来源修订|
|PREP-03 QA 设计作者|CA-008–010/012：修 retry pending→claim running 屏障；完整正向旅程；登录分支、配置双写 CAS、GC pin/hold/cleaning 资格 case 和工单绑定|同步生成源和派生视图；每项承诺有确切 oracle；正向旅程保留文档/job/target/revision/publication/citation/trace 关联；未知字段不虚构已冻结|
|PREP-04 架构作者|按实际消费单元列 schema/Go-Python 权威提交、图与向量代际、委托时限、生成运行器及 API/迁移取舍|每项有方案、取舍、兼容/回滚、阻塞消费者与可验证判据；独立架构审查后记录准确版本；不使用总工程师或用户的伪造签名|
|PREP-05 工程维护作者|核本地 main 与候选 HEAD 差异、实际发布依据、文档 ignore/归档清单、CI 与保护现状|记录确定 SHA/摘要和未知；先只读与形成方案，不清旧分支/worktree、不自动 fetch/push 或改平台设置；正式材料可取回后才能作为开发输入|
|PREP-06 独立准备度审查者|非作者审 PREP-01–05，逐条核 CA 发现与全部 30 张本期工单|CA 核销表、未决项到消费单元映射、逐单 READY/BLOCKED 与证据；允许局部通过，但不得自动授予业务实现。已形成30单报告，均列具体合同/前置/oracle/交接缺口；不据此禁止无关准备工作|

PREP-04 架构决策提案和 PREP-05 工程基线只读审计均已完成作者稿及非作者限定复核；结论只确认登记册/审计报告可作准备输入，不批准技术合同、生产基线或业务编码。PREP-01/02/03 已完成当前有界作者与独立复核。PREP-06 的逐单独立报告已形成；本轮按用户授权继续准备补齐，不编码。下列补充材料仍待独立 QA/review，不能以静态检查通过替代合同签收或逐单重判。共享生成源、FAILURE_FIXTURES 和 JSON 只由指定作者修改，总控串行整合生成视图并固定摘要。QA 设计作者不能作为自己设计的唯一独立验收者，须由另一个 QA/reviewer 检查预期，后续应用测试再次指定非开发实例。

## 以后每单如何放行

状态分别记录：PREPARING → READY_FOR_REVIEW → READY/BLOCKED；READY 只表示需求、合同、依赖和验收可执行。业务实施授权单列；授权后才进入 IN_PROGRESS → DEV_DONE → QA/REVIEW → ACCEPTED_FOR_INTEGRATION。QA 和 review 分别给 PASS/FAIL/BLOCKED，不能相互代替。真实集成和发布状态另记。

总工程师核对输入版本、作者/QA/reviewer 身份、原始命令和输出、未关闭发现及现有授权。两方结论冲突时保留分歧并追加非作者专项复核，不换审查者直到得到 PASS，也不改预期迁就实现。总工程师亲自改产物时回到作者角色，由其他实例复核后才能纳入。

代码阶段验收绑定准确 SHA、base、环境/数据/模型及产物摘要；准备阶段用准确文件摘要固定材料。合并带入额外变化须补相应回归。独立 worktree 不代表独立数据库；平台 PR 不能从本地文件报告推断。多智能体同模型仍有共同盲点，必须用来源反查、独立预期、真实执行和故障证据约束结论。

本轮角色安排不改变用户先前“暂不编码”要求；不新增强制人类工程师签字。产品范围新增、尚未批准的实现、共享环境、外部计费、发布/部署按用户已有或后续明确授权推进，不能由工程角色自行代授。

## PREP-06 后续补齐（2026-11-18）

具体明文任务见 [补齐派单](system-redesign/prep06-remediation/ASSIGNMENTS.md)。本节由总工程师 `/root` 更新，交非作者 `/root/prep06_arch_material_review` 核对，不自称已审通过。早先若干实例因派单不可读未产出材料，这些尝试不记完成；下表只登记实际交付作者。

|准备任务|作者|交付及当前边界|独立角色|
|---|---|---|---|
|控制面/用户流程补齐|`/root/control_contract_writer`|[控制面补充](system-redesign/prep06-remediation/CONTROL_REQUIREMENTS_SUPPLEMENT.md)，作者稿 SHA `2f5049eee681e1e6578a8f801f84f3862717dc1a2cb62d08e6441343de2ee34b`；覆盖040/045/060.06/070，新增协议与数值不自行批准|QA `/root/prep06_qa_independent`；review `/root/prep06_arch_material_review`|
|执行/数据/生成/回收合同补齐|`/root/prep06_completion`|[执行补充](system-redesign/prep06-remediation/EXECUTION_CONTRACT_SUPPLEMENT.md)，作者稿 SHA `aa3cad2229c410da1038d4caeab96e759025efd6b203ef87dabc1f5c41267e56`；21张执行链单的细节提案，未签收|同上，非作者只读复核，发现退回作者|
|候选材料包|`/root/handover_writer`|[清单/交接说明](system-redesign/prep06-remediation/HANDOVER_README.md)，349文件本地候选归档；不含后续补充稿，尚无持久交接位置|review核成员、摘要、引用例外和来源；独立结论后再做增量版本|

原30单与JSON仍HOLD/NOT_RUN、实施授权0。补充稿不会自动修改唯一任务源，不新造业务DAG；只有原合同owner按独立发现修订并形成准确版本凭证后，才能对受影响工单重判。严格租约COMMIT时间、晚到清理I/O、最终发送可观测截止、现有图/向量主键迁移、删除动态集合锁序、旧接口兼容及现实容量/质量参数仍须具体裁决，不能凭新文档数量关闭。

### 补充稿修订与独立复核

独立QA发现5项P1描述缺口：重放保留边界、命令耐久结果、GC后晚到写、配置CAS结果重放、浏览器prefix/cursor恢复。原作者分别修订；原QA `/root/prep06_qa_independent` 复核为 `PASS_BOUNDED_SUPPLEMENT_QA_REPAIR`，见[QA报告](system-redesign/prep06-remediation/QA_INDEPENDENT_REVIEW.md) SHA `fc328194d70d215d3a5b2ec3c89dbdf283fea2dc9fd54754e5bb83ef69bd24d6`。原架构reviewer `/root/prep06_arch_material_review` 复核同源3项及跨稿一致性，为 `PASS_BOUNDED_SUPPLEMENT_DESIGN_REPAIR_REVIEW`，见[独立报告](system-redesign/prep06-remediation/INDEPENDENT_REVIEW.md) SHA `5c55e162172335de2751aea539c59110b2abbad0eba50cd1d80adc5e4e070a73`。两结论只核销补充设计的描述缺口，不签收物理机制/参数，不改变原30单HOLD。

`/root/prep06_remaining_dispatch` 编写30单最终剩余缺口矩阵和后续准备任务（FINAL_READINESS_MATRIX），待非作者复核；`/root/handover_writer` 准备包含修订/审查/最终矩阵的第二版本地材料包，待独立重新取回核验。此处登记实际派发，不把尚未产出/审查的材料写为已完成。
