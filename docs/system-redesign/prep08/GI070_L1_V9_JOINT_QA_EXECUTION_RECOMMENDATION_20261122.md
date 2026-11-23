# GI070 V9联合独立证据及固定四session取证建议

2026-11-22；reviewer真实实例 `a89cc828af8aa0212`，独立QA `ae23cf539a777bbe9`，环境执行作者 `a984c685e81ea8ab8`，协调/已指定接管实例 `graphinsight-0d`。本页是非作者工程建议，不是执行批准记录，不自行调用activate。

##准确证据

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-v9-independent-qa-20261122/`。

manifest **4232 bytes / SHA-256 `b9146d02e7bbe04209e05c2b66812bba71142a67f8ba249076e74859e19c0bb1`**，本次28/28对象bytes/hash实算一致。实际Go三帧 **3835 bytes / `a56f552f27c633278e21d1e3e9e933a2227e37e3d52c43887eb73ccfab7b3cd0`**直接保留/消费，生成来源manifest在同包保管，本review不冒称重跑Go生成器。

准确Python evidence3424 / `5dafa309b89171402660347f07988e166c3218adeb86b446af6d0042bf980838`、oracle2793 / `ff519071ee8a225e0243d73d468dcec4647f95fb9399a86ef25678dafb5e26d6`与本实例V9静态review一致。runtime-preparation-v9 INDEX1859 / `ce62ccf8338612fd10ec13107a6b964823c09575a6fc134db9b6c03364d78b49`及其四候选按本实例上一份46对象核验版本，不引入新配置。

##结论

**ACCEPT_BOUNDED_V9_TYPED_DETAILS_JOINT_QA_EVIDENCE；原V8-J1在准确联合字节边界核销。** 本实例上一份V9报告提出的“新联合QA实际接受”条件已满足。没有新增具体静态阻断需要继续退作者。

**建议协调方可为该准确组合创建外部、hash-pinned、仅固定四session的受控L1真实取证决定，并安排安全预检→业务观察；本建议不等已授权/已经执行/测试PASS。** 不需要为镜像内PG/UID/ACL/routes/锁/ACK这些待观察事实在别处再起一套无消费者静态前置。真实取证的结果可能失败，必须如实归档并按既定最终化保留，不改oracle或自动重跑。

##实际QA核对

完整读取独立test_joint_details_independent.py、RESULT/execution及日志：5个顶层方法实际OK/exit0，无FAIL或准备错误。实际initial/winner_committed/final三帧逐帧evidence+normal-A artifact oracle通过，seed details类型str、新audit类型dict显式核对。9恶意变异包括nested category、extra/missing、bool前后版本、int4 overflow、非+1、8→9错原版本、wrong key均拒绝；新audit string、seed dict、其他字段nested均拒绝。未用人工lookalike替代Go实际序列化输出，也未扩大任意nested允许范围。

9变异/其他反例不与5顶层方法重复累计。原V8实际ROW_TYPE失败保留；通过只对新源/样本，不把它说成过去V8已可用。QA实际runtime只读validate_runtime/hash/build/UID引用通过，未activate或生成批准；本review不将其自述运行扩大为真实环境观察。原准入同buffer/私有snapshot证据已有准确有限接受，不需本次typed小改重审全历史。

##建议工程决定的准确边界

- 四个全新独占N/P/T/O session，按normal-A轮1、normal-B轮2、U01-A、U02-A固定顺序；每轮不同run/私有目录/合成库，不与共享dev连接、不调用外部模型或计费、不新增产品协议/HTTP/UI。
- 环境执行者a984、独立QA ae23、非作者reviewer本实例、协调/接管graphinsight-0d角色分别登记。批准文件绑定实际执行root、准确READY suite/runtime引用、完整source_hashes及审批来源；由协调方依据实际接受另写，不由runner/作者自造。当前候选NOT_READY/无APPROVED事实不能回写为“此前已授权”。
- 初次获准执行时明确核env/ELF/0555、UID/镜像/无持久卷、PG登录/实际ACL/catalog、P alias与server_addr归属、路由/A1有限scope及HOST_PATH_UNPROVEN。任何预检失败关门，不能以“代码审已过”跳过；只有预检通过才进入相应业务case。
- QA观测真实锁前屏障、双顺序、target/audit原子结果、U01/U02私有事实与业务UNKNOWN分离、旧audit/非目标哨兵；结果绑定actual source/binary/fixture/命令exit和事件来源。L1不冒HTTP端口/F-U01-03整体或生产闭环。
-10秒/30秒、取消/OSwait/backend终态、observer证据/归档后删除，迟到create/无法join/归属不明保留并交具名接管，不靠停止PG伪造终态或丢失tmpfs后补证。不可自动调大超时、改预期或重试掩失败。
-代码/依赖/配置/批准root或合并结果变化，按影响更新hash/重测；旧QA和本建议不跨版本自动生效。用户常设开发资源许可不是发布/生产/commit/push许可。

##动作与未验事实

本次Read/标准库hash核验，exit0；reviewer未重跑测试/生成批准/编译/执行SQL/网络/Docker/服务/浏览器，执行0项。PG/Neo4j/Milvus/Go-Python运行态未自行取证，真实四session尚NOT_RUN，生产未验收。无凭据/env、共享dev、安装、commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_V9_JOINT_QA_EXECUTION_RECOMMENDATION_20261122.md`。不改被审源/QA预期；协调方是否实际发出外部工程决定须另登记，本页不代其授权。
