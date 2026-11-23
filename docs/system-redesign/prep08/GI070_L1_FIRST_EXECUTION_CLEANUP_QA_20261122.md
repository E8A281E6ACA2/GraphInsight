# GI070 首次真实L1执行失败与接管清理独立QA

2026-11-22；实际QA实例 `ae23cf539a777bbe9`；执行 `a984c685e81ea8ab8`；接管责任 `graphinsight-0d`。只读既有取证，不重跑资源，不修源码，不代reviewer或工程方接受。

##1.绑定与结论

证据根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/runtime-preparation-v9/`。

| 输入 | bytes | SHA-256 |
|---|---:|---|
| execution-after-admission/execution-result.json |3058|4a9bb5ab98689b6bc5ce20f711a0372edfc00c57ce6dfe8c718404dfef96aef6|
| takeover-cleanup/cleanup-record.json |19974|aa6fb4864052fa600637e1e42c83faea828e53df47841eb4ea94d0005d566454|

本轮实算匹配。另核实际准入文件SHA `d28716cac91fe2e35e2fdf78afa7475f9d6e56135d3fb40b4948ce7f52b26f5e` 等于执行argv固定值；suite-READY SHA等于该准入的 `dce9992ed3a02ed64fa7466d7e940238119280831af14d718ff60e4fa2d553e1`。case-1/state.json SHA `70ae07916c36cc19d159ecd9f26cac50f215852ae961988ccb7093a893a920f3`及JSON内容与execution-result.finalization逐项相同；case-1全部11份实际Python源码摘要与准入source_hashes匹配；清理四ID与原intent一致。以上为只读标准库断言exit0，不是再次执行或重新批准。

**结论：CONFIRMED_PRE_BUSINESS_ABORT / CLEANUP_EVIDENCE_ACCEPTABLE_WITH_LIMITS。** 唯一suite实际exit1，case1在prepare_binary的docker cp失败，CAS业务尚未开始；后3session保持NOT_RUN。所给清理记录足以支持准确四资源已按归属停删且最终不存在的有界证据，不存在业务PASS、L1闭环或CLOSED结论。cp具体原因未取证；不从权限、UID、文件元数据或DOCKER_EXIT_1反推。

##2.失败边界与现场

- 执行记录固定argv仅一次，stage为bootstrap.prepare_binary→Transport.cp、safe_error DOCKER_EXIT_1；持久ledger未捕获daemon stderr。未具逐命令全量执行日志，不能独立重构失败cp的内部daemon原因或所有前置实际检查；记录“到达PG readiness”不是T/O PG正对照/路由/ACL已通过。
- 保留状态为QUARANTINED_RETAINED，所有create pending=false/request_terminal=true，epoch=false、NO_ACTOR_CHANNEL_PRE_BUSINESS；未声称失败当时物理隔离或自动清场成功。原state没有因接管删除改写为CLEANED，历史保持。
- 接管现场top仅见T/O的sleep、P的postgres；T/O /work目录stat实际700:70:70，未见fixture binary。两条ls命令存在 `/work/run.json2>/dev/null`缺空格，实际检查成run.json2，**不能用该条证明run.json不存在**，但不改变top/停止/精确ID取证。没有fixture SQL/role provision/actor-driver/O通道的已执行证据，故业务DDL/CAS/审计/哨兵一律未运行，不以没有业务日志单独证明全宿主无进程。

##3. 身份、终止与清理

33条清理步骤均只针对原intent登记ID；初始inspect分别核ID、精确name、run nonce `2087e8f8a2ec1473817380ac`、author标签。网络成员初始恰三容器，删除网络前members={}。不存在按公共前缀批删/prune或删其他资源的记录。

实际步骤顺序：T stop→O stop→P stop，均exit0并再inspect确认running=false；T/O容器最终exit137、P exit0，**137不是业务actor成功退出**，此处只是sleep占位容器被终止后的事实。然后T rm→O rm→P rm→N rm，均exit0，删除前重新核归属；不是删除PG来迫使在途CAS收敛，因为业务actor未启动且T/O已先停。无双轮/未知提交原事务需在本轮补造证明。

各rm后按完整IDinspect返回精确No such container或network not found，区别daemon/permission未知；证明范围限记录时点的这些ID不存在。最后本run标签volume ls exit0/空，支持本任务带标签volume未残留，**不等于全宿主卷为空**。无未决create记录，不能外推将来所有迟到创建均被穷尽。

哨兵：未创建，DDL未达，明确NOT_CREATED/不可比较；不存在“空库摘要即哨兵通过”。在此前提下本次清理是协调方明确接管的pre-business异常处置，不是普通业务通过后的完整观察流程；没有因缺哨兵而伪填PASS。

##4. 临时秘密与限制

执行记录仅bootstrap/setup任务秘密可能存在P私有文件/内存，T/O业务passfile尚未有取证。未读或要求输出值。记录容器均停止删除且无带标签卷，结合冻结资源设计的私有tmpfs，支持“任务容器tmpfs生命周期已结束”的处置；**不声称内存/底层宿主介质法证擦除，也未独立读取每个秘密路径证明不存在**。cleanup-record将secret_tmpfs标DESTROYED_WITH_STOPPED_REMOVED_CONTAINERS的口径应仅限这一生命周期含义，不能涵盖宿主副本、管理员内存读取等未验证面。

准备脚本SyntaxError exit1记录为no command executed，不能抹去，也不算清理资源命令失败；随后实际清理每条exit如上。host/env、daemon完整日志、退出时间窗口和真实网络deny未取证，不予推断。不能据首次失败后copy权限元数据直接批准重跑；诊断/修订/新执行须另准确授权/输入，本文未发起。

##5. 审计分类与本QA动作

-既有隔离/fake测试仍只证明各自准确源的合同，不能覆盖本次真实cp失败。
- 真机记录核验：本任务P/T/O/N创建后现场与停止删除，按执行方记录审查；QA自己本轮没有连接Docker或PG、没有写资源。Neo4j/Milvus、Go/Python应用运行态未取证。真实CAS双顺序、U01/U02、角色审计/哨兵、T/O PG正对照及网络A1scope均NOT_RUN/未验收。
-生产与正式HTTP F-U01-03未验收；不能使用CLOSED或“4session通过”。准确描述是一轮suite启动失败、3session未运行、异常接管清理证据有限接受。

工具仅Read/路径名称列举/python3 -I标准库hash/JSON断言，exit0；唯一新增本QA记录。不读.env或凭据、不重新执行Docker/服务/DB/浏览器、未触共享dev、无联网安装/commit/push。实际源基线仍此前绑定HEAD5291ecd，非本轮提交或发布。交原reviewer对准确证据再核，不以QA记录冒充平台审批。
