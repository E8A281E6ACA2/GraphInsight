# GI070 copy微预检原因与清场独立QA

2026-11-22；实际QA `ae23cf539a777bbe9`；执行作者 `a984c685e81ea8ab8`。仅只读记录，不重跑Docker或改变原suite证据。

准确输入根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/copy-micro-preflight-5d1ed294ef45ed799d0d1aa7/`；`final-absence-and-cause.json`1821 bytes，实算SHA-256 `fd96663d740ca4ad8b4b0222f6f94fb488f010f6b5f90cac40ca47a2580dc6f3`，与交接一致。另只读preflight.json32112 bytes安全操作元数据，不读任何凭据。

**结论：ACCEPT_RECORDED_MICRO_COMPATIBILITY_FAILURE_AND_EXACT_CLEANUP。** 在记录的固定镜像/readonlyroot条件下，一次docker cp至rw /work tmpfs实际exit1，补充捕获的非秘密daemon错误为“container rootfs is marked read-only”。支持该操作类别存在readonlyroot兼容性拒绝，不支持关闭readonlyroot绕过约束。它是独立微复现，不是原suite缺失stderr的恢复：原suite失败具体daemon原因仍未取证，不回填。

原preflight步骤核对：network=none、固定image、uid/gid70、readonlyroot、capdrop/限CPU内存PID、/work rw tmpfs0700，stat700:70:70。原create/start/inspect归属name/run/author/完整ID相符；copy_attempts1，syntheticpayload26bytes未执行，未启动PG/fixture或网络probe。补充safe_error是执行方后续记录，原步骤仅stderr_class=UNCLASSIFIED_REDACTED；QA不称原cp原始stderr已有逐命令持久捕获。

清理原步骤：准确ID `cd7080ac7ecbea1d6ef0ff27f318dee8b35c0923f5add0199357b07d26be09ba` stop5秒exit0，后inspect running=false，再rm exit0。最终inspect实际lowercase“error: no such object:<同ID>”导致原大小写断言报错并保留cleanup=RETAINED；此历史不改写。补充只读记录再次精确ID inspect同notfound，且container ls id=<完整ID> exit0/空，排除仅靠错误码推不存在；本run标签volume ls exit0/空。可接受该时点准确任务容器不存在及无该标签卷残留，不表述全宿主卷为空，也不证明所有未来迟到创建。未发现额外破坏性清理命令或第二cp重试。

原清理断言错误不是资源真实残留的证据，也不是业务通过；微预检分类仍COPY_MICRO_FAILED_NOT_RETRIED。无业务DDL/哨兵创建，不能作CAS/事务/审计PASS。tmpfs随停止/删除结束，非秘密介质法证擦除结论。

新transport exec-i stdin交付尚未在本记录验证，待准确冻结源后另包离线fake测len/hash/mode/rename与错误处理；不因本次原因记录自动接受新实现，不改资源限额/readonlyroot或发起重跑。

本轮工具Read与python3 -I标准库hash/JSON安全摘要，exit0，唯一新增本QA记录；未运行Docker/PG/服务/浏览器、未读.env/凭据、未触共享dev、未联网安装/commit/push。真实PG/Neo4j/Milvus/Go/Python业务运行态未取证，生产及正式F-U01-03未验收。微预检真实记录和旧离线PASS分开，不转为生产闭环。
