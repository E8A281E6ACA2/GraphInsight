# GI070 L1固定runner设计定点QA

日期2026-11-22；实际独立QA实例 `ae23cf539a777bbe9`；设计作者 `a984c685e81ea8ab8`；协调 `graphinsight-0d`。仅静态设计核对，不修改设计、不运行环境、不代非作者reviewer或工程方激活。

## 输入与结论

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/`。本轮Read三份生命周期/补充文件，按本QA执行计划V2逐项对照；以下bytes/SHA-256本轮python3 -I标准库实算exit0：

| 文件 | bytes | SHA-256 |
|---|---:|---|
| GI070_CAS_PG_FIXTURE_LIFECYCLE_CONTRACT_20261122.md |12535|6a02ad443a95e18b15766a6f50190330e51e7070325ac01379c255858c6a5089|
| GI070_CAS_PG_FIXTURE_LIFECYCLE_CONTRACT_V2_20261122.md |18075|5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e|
| GI070_CAS_PG_FIXTURE_EXECUTION_BINDING_SUPPLEMENT_20261122.md |6997|7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b|
| GI070_SINGLE_KEY_CAS_EXECUTION_QA_PLAN_V2_20261122.md |14549|2c05f1dca0196c0353325fda576a874c6cae4d43a7bcd271783e4bb2c33bbd3b|

**结论：DESIGN_ACCEPTABLE_FOR_FIXED_L1_RUNNER_IMPLEMENTATION（固定runner实现设计级接受）。** V2及单次绑定补充解决了执行计划所消费的资源、阶段观察、结果捕获与最终化机制，未发现阻塞本次固定runner编码的具体设计冲突。此结论不是业务运行授权、源码/DDL验收、环境PASS、L1测试结果或生产签收；确切未实现值留实施manifest，不以此反复扩张合同前置。

V1仅作历史来源；当前执行以V2完整方案及S1补充明确扩展为准，不把V1已替换的共享actor/observer、heartbeat线程等旧选择重新施加。本QA不修改正式required case，L1 adapter真实PG证据仍不能直接当正式L2/HTTP F-U01-03整体通过。

## 可执行一致性核对

1. **observe-stage与final两门明确**：S1§2允许双actor锁前arrival后，仅胜者放行并获得真实COMMIT ACK、败者未release时由O独立只读观察v8/胜者value+actor/匹配success audit，比较通过才放败者。stage不要求actors全停，不被V2原先“终态观察需全停”误拦；也不授权最终哨兵判定。observe-final仍要求actors全停、原事务终态、未决create终结，隔离不充分时禁止stage/final通过判定。第二轮在上一轮actors终止且完成批准观察后新fixture复位，不能沿用脏轮次。
2. **10s/30s无暗增预算**：双arrival10秒；胜者完成、ACK及stage观察共用10秒，不再另加observer10秒；取消后每actor join10秒、总30秒。局部PG超时须小于完成预算，精确数值可留manifest，不能现场延时/自动重跑。15分钟会话和10分钟接管是资源管理值，不替代单case上界或产品SLA。
3. **实际结果与独立oracle分离**：T的adapter_result如实输出安全outcome/code/DTO（非HTTP status）；actor_done/exit0不能当成功。O独立PID/连接、固定只读SQL直接观察PG，不从T构造结果；stage/final安全投影、audit规范化白名单证据及摘要均须保留来源，摘要不可替代actor/trace/审计逐字段核对。run/round/actor/PID与hook/driver事件关联，manifest固定排序/NULL/时间及投影列即可，不要求此时虚构SQL源码。
4. **ACK私有事实正确**：U01真实底层Commit成功后包装隐藏ACK，私有确认仅测试控制器/证据路径知晓，adapter仍UNKNOWN；不是网络断链实验。U02必须证明未发COMMIT及原事务已终止，observer暂时旧值不充分。PRIVATE事实不回灌业务结果、token或proof；这些seam源码未有准确绑定就只阻塞U01/U02，不把P03/P04或纯runner准备全部拖住。
5. **停止→哨兵→归档→删除顺序**：超时先取消/join；失败只pause/disconnect T，不碰P/O，不把隔离当事务终态；无法核pause/网络断开则保留并记隔离未证。唯一接管者确认actor不再运行、backend终态、create结清后，才允许final。在PG仍活时比较目标/非目标/旧audit/新增对象并归档，再停O/T、最后P和N；哨兵/归档失败不自动销毁或判PASS。tmpfs丢失必须EVIDENCE_LOST，不补造结果。
6. **资源与秘密边界可落实**：P/T/O仅internal网络、无publish/第二接口；本地固定PG镜像复用T/O，不增Go镜像平台。静态离线binary经hash/owner/mode/self-check，exec工作tmpfs与noexec秘密tmpfs分离，secret exec关闭/join后才开控制通道。错误ownership不stop，policy失败不剥夺已充分证明归属的清理权限；迟到create不能凭一次空扫描结清。源码快照及intent fsync可形成可取回输入。

## 实施manifest必须填实的有限槽位

这些不是新增生产合同门，只是具体runner执行绑定；不阻塞不消费它们的局部编码：

- 准确H/binary源码hash、实际包/构建argv、hook位于Begin后取锁前的路径行号/hash、记录事件来源；T/O协议的field类型/空值合法组合、run/seq及PID注册以严格解码实现并离线反例验证，不能只写自称PASS。
- 合成fixture DDL/数据/角色GRANT、actor需要的锁/UPDATE RETURNING/audit INSERT与sequence权限、observer固定SQL及audit安全投影（含字段/actor/trace）；不存在的DDL/SQL不在本记录臆填。只要求本合成实例的最小角色隔离，不要求先证明所有生产部署writer闭包。
- 已有镜像实际UID/GID、tmpfs与cp后的权限/hash、准确资源ID/nonce、执行QA/接管责任ID，以及两处预定无敏感网络探针/超时/判据。随机secret不得写报告。
- U01/U02包装私有事件和adapter可见错误分离，实际事务终态可证明；缺可靠seam对应行NOT_RUN/BLOCKED_RUNNER_BINDING，不能降低预期。

真实网络拒绝、实际UID/权限/role、静态binary镜像内执行兼容、Docker pause/断网/backend终止、PG事务及tmpfs均**未取证**。internal=true、connect refused、DNS失败或timeout不能单独称物理出站deny；S1明确EGRESS_UNPROVEN则阻塞消费出站隔离的真实执行，本设计接受不替它填PASS。宿主管理员对内存/网络的能力不在本隔离保证内。

## 实际动作与未运行边界

只有定向find/Read及标准库摘要，exit0；新增本QA记录，旧V1/V2/S1/QA计划/源码不改。业务及环境测试NOT_RUN（0项）；未启动PG/Docker/服务/浏览器、未读.env/凭据、未联网安装、未触共享dev、未commit/push。PG/Neo4j/Milvus、Go/Python服务运行态无本轮取证，生产未验收。L0补证仍由原reviewer独立核，不由本runner设计接受替代。
