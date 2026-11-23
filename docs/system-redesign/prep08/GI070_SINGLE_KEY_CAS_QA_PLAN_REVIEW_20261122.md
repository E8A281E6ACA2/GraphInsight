# GI070 单键 CAS 执行 QA计划非作者审查

日期：2026-11-22。实际 reviewer 实例 `a89cc828af8aa0212`；计划作者/独立 QA 实例 `ae23cf539a777bbe9`，协调实例 `graphinsight-0d`。本次只审 QA设计，不重审 V1，不预测或核销尚未交付的 V2。

## 准确输入与设计级结论

审查对象绝对路径：`/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_EXECUTION_QA_PLAN_20261122.md`。

-版本：`GI070-EXECUTION-QA-PLAN-20261122-DRAFT-1`。
- 实测 **18524 bytes**，SHA-256 **`62b40f83fc3fc0980a4824b35530dfd7b7e51a07de3639abbed7434d426b4dbf`**。
- 当前 HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`；审查绑定工作区字节而非仅 HEAD。
- 对照已经读取的正式 F-U01-03：`/home/yuanhuan/projects/GraphInsight/docs/system-redesign/FAILURE_FIXTURES.json:6551–6593`，477326 bytes，SHA-256 `554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e`。本轮未重新计算该正式源摘要，沿本 reviewer 前次准确读取记录，不冒称本轮重验。

**结论：DESIGN_ACCEPTABLE_WITH_EXECUTION_FREEZE（设计准备可继续）。没有发现需要退回重构矩阵的阻断性设计错误。** V2 的 Q1–Q3/R1–R3 留槽合理，不因尚未填入最终协议而机械阻断设计准备；对应测试执行前必须冻结，不允许运行时临时选预期。这不是测试 PASS、合同准入、工程 READY、环境已就绪或生产验收。

## 核对结果

| 范围 |具体判断 |
|---|---|
| 正常与非法输入 | P01/P02/P06/P07、H01–H03 覆盖持久GET、正常/同值写、缺行、raw NULL/flags异常、版本耗尽、严格JSON/媒体类型；正常PG保留真实约束，无法表达的坏行移至L0或独立降级schema，不把改坏正常schema当真实合同证明。 |
| 并发 | P03/P04 要求双方先抵达取锁前屏障，只放胜者并确认COMMIT ACK后再放败者；独立复位反序，符合正式fixture。P05真实等待是补充，明确不能替代正式双顺序；禁止sleep猜顺序正确。 |
| 原子审计与失败 | P08–P11区分更新失败、审计失败、非恰一audit、BEGIN/锁错误。P09用独立观察连接核对持久行/audit，P10检查影响行数，不仅检查Exec error；故障DDL仅合成库、单列副作用，无可靠seam记BLOCKED_TEST_SEAM，不编造原子性证据。 |
| COMMIT知识边界 | U01/U02明确区分数据库真实状态与adapter可见信息；U03不允许从deferred rollback、清理或后续GET推断确定未提交。L0错误模拟不冒充PG丢ACK，L1缺可靠代理记NOT_RUN，不牵连已经具备资格的其他测试。 |
| 客户端恢复 | C01–C10/H08覆盖禁写基线、冲突草稿、未知持续、坏成功回执、编辑/reset、旧联动、乱序和会话代次；不自动重放、不用GET相同值归因。V2冻结后按修法落实具体断言，当前留槽不是豁免。 |
|证据层级 | L0/L1/L2/L3不互相冒充。尤其L1不是F-U01-03整体通过；替身guard的HTTP+PG须先确认正式端口资格，否则仅补充测试。未要求无关Neo4j/Milvus/Python服务统一前置，也不要求合成PG先证明所有历史生产writer闭包。 |
| 清理与中止 | 第42–43行有有界超时/actor join、无法确认停止则隔离保留、不归池不复用；第120行要求正式oracle和清场齐备才登记PASS，符合正式fixture的停止/保留约束。 |

## 执行冻结时必须落实的具体事项（不是改预期）

以下是已有设计要求的可执行展开，由 QA/runner 作者在后续交接中提供，不由 reviewer代改计划；缺失时只阻塞实际消费该项的用例。

1. **U01可靠丢ACK seam**（第67、71行）：给出代理/driver所在边界和事件序列。可用真实底层提交成功后向adapter隐藏结果的受控包装，但必须明确这证明“真实PG已提交、adapter丢失确认”，不冒称TCP网络断链实验。observer知道真实提交不等于adapter知道；不能把真实成功返回值透传给待测业务后再伪造未知。脚本直接返回错误而未驱动真实PG提交只能算L0。
2. **U02 未提交终态证明**（第68行）：独立连接暂时读到v7/audit0本身不能排除原事务仍在途。执行记录须补交易生命周期证据：代理在COMMIT发送前截断且实际终止底层事务，或其他可证明的事务未提交终态，再用observer验证；这份测试私有证据不得馈入adapter帮助其返回确定失败。无法证明终态就只可记录“observer当时未见提交”，不得声称U02真实未提交已取证。此要求不改变既定UNKNOWN预期。
3. **锁前屏障与等待观察**（P03–P05）：冻结hook位置在Begin之后/取锁之前的准确源码锚、双arrival和放行记录；若用PG视图观察P05等待，应记录目标backend/事务对应关系及所需角色权限，避免凭进程在跑就称在等锁。正式双顺序不依赖P05可执行。
4. **清场顺序**（第39、43、118行）：先停止/隔离actors，在资源仍可读时比较非目标与旧audit哨兵并归档摘要，最后删除独占资源；删除后只能核验资源不存在，不能再比较被删库内行。异常/abort也保留检查结果与未检查原因。join上界、责任实例、精确清理标签/路径必须由runner合同填实。
5. **独立oracle不能由同一实现重造**：锁/UPDATE/audit/COMMIT事件须标来源（测试hook、driver观察、PG observer或HTTP捕获）。RETURNING及handler返回值不能代替持久观察；脚本期望SQL不能独自证明PG执行；正式HTTP响应不能由测试端根据adapter枚举拼接。第41、59、75行已有相应原则，runner需要逐项对应。

以上不增加正式required IDs，不要求为本次QA设计先启动资源，不把尚未存在的runner当测试失败。实现或V2变化后应按影响更新准确输入/预期，不继承本设计接受为自动测试接受。

## 执行记录与未验证边界

本次工具入口：Read完整目标QA计划；`wc -c`、`sha256sum`、`git rev-parse HEAD`，均exit0。未运行测试、构建、服务、真实PG、浏览器或任何故障注入。

- 隔离测试：NOT_RUN，0项；无数据库/外部服务替身运行。
- 真机：PG/Neo4j/Milvus、Go/Python运行态均未取证，写入范围零。
-生产：未验收。已验证仅为静态oracle、证据资格及可执行准备设计；真实seam、锁、回滚、ACK丢失和清场均未执行。
- 未读凭据/env、未联网安装、未触碰共享dev、未commit/push。
- 唯一新写文件：`/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_SINGLE_KEY_CAS_QA_PLAN_REVIEW_20261122.md`。未修改被审QA计划、合同、业务代码或其预期；后续如runner无法满足上述证明，退QA补设计/报告NOT_RUN，不由reviewer降标。
