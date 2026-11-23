# GI070 V9 typed audit artifact及runtime联合非作者复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，Python作者 `a984c685e81ea8ab8`，Go作者 `a901819fbf4349c6a`，QA `ae23cf539a777bbe9`。只读不运行，不生成工程授权。

##准确身份

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/`。

- revision-live-v9/evidence.py3424 bytes / `5dafa309b89171402660347f07988e166c3218adeb86b446af6d0042bf980838`。
- revision-live-v9/oracle.py2793 bytes / `ff519071ee8a225e0243d73d468dcec4647f95fb9399a86ef25678dafb5e26d6`。
- inputs5549 / `aed0746dc3b156858e848717d5c8fd6eea6bf94b243f3f4bcfbdcb418882b811`、admission6639 / `bd323f7327971f21072094a552d50e1f00ce75e1ebc0bea00683e154d802a6d6`、runner32193 / `f1297b83a0f70cb92b8f4bbb2d1c9f1b8761749d3ab1ee6d1bc3cb3d0f27ce1a`未因本typed修订变化。
- runtime-preparation-v9/INDEX.json1859 bytes / `ce62ccf8338612fd10ec13107a6b964823c09575a6fc134db9b6c03364d78b49`。实际runtime manifest登记46对象本次逐项hash一致，四候选仍NOT_READY，无APPROVED。

##结论

**STATIC_ACCEPT_V9_TYPED_ARTIFACT_REPAIR；受控真实取证工程建议以原QA新联合结果实际接受为条件。** 原V8-J1类型冲突代码级核销，未发现需继续退作者的静态阻断。不能把作者已跑样本或本静态结论当独立QA PASS/真实suite准入；待原QA绑定同样实际Go三帧原bytes并记录结果后，建议协调方可据准确组合考虑一次固定四session的有界受控取证，而非再堆无关静态前置。

##typed边界核验

evidence只对**非seed audit.details**开放dict，精确四键，category/key严格string且固定retrieval/mode，version_before/after严格int（bool拒绝）、正int4域且+1。其他字段仍拒任意nested dict/list；seed900仍必须details为原始字符串"{}"且旧审计字段一致，不将其改成空object。oracle直接比较typed四键object，不再json.loads(dict)。这与准确GoV4 SafeSnapshot把新details转struct后真实JSON object相容，不改Go源/产品协议，不泛化为万能nested JSON放行。

作者test_go_serializer引用实际样本SHA `9fd6cd118b76ec9c8e592b4ec8b36a420f047a84e1a3e4055c3e53077ec2fa3b`及三帧3835 bytes / `a56f552f27c633278e21d1e3e9e933a2227e37e3d52c43887eb73ccfab7b3cd0`，直接json解原bytes逐帧evidence及normal-A oracle，不手拼lookalike；包含bool/null/extra/category坏域拒绝。这里只读取测试源，未重跑或把作者结果当独立确认；原QA需核实际Go生成源/捕获/原bytes与三帧，保留V8失败历史。

##V8准入独立证据补核

只读 `gi070-cas-l1-runner-v8-independent-qa-20261122/`，manifest4269 bytes / `807ae73f8395331734848d20aa487b1a4b0ca25b94c23eb87c541f42b6adf209`，本次28/28对象bytes/hash匹配。完整读single-buffer独立测试及RESULT：approval/suite/runtime原read_bytes第一次返回批准bytes、第二次若被读则返不一致bytes，实际每路径读取1次；新增Go files required及archive额外源缺build拒绝。private snapshot替换原fixture/config/binary后实际fake4session仍用批准副本，准确11顶层exit0记录范围可接受。

该证据足以有限核销原准入反例，非普遍OS竞态/恶意root保证；合成批准记录仅tempdir，不是实际授权。V9仅typed新源不可无条件继承V8全部组合PASS，新的实际QA联合样本仍须完成。

##runtime事实及后续门

V9 runtime引用精确V9 Python hash、已审GoV4源码/0555 binary `469219b28956bf62a3334399f66b2ee87753f2c303535a67829930440583b835`、四固定mode/round/winner及实际UID70/GID70来源，未新增业务网络/host sink。actual源码/build/archive与fixture仍按上次V8已核同源，新Python引用更新有hash绑定；无APPROVED，不能实际调用activate。

本实例上次已读取UID原始none网络镜像metadata结果及id输出，限UID/GID证据，不是PG/CAS取证；V9不将该小容器清场推广为四session清场。

准确V9 QA接受、协调确认接管责任及外部工程批准记录后，可将固定执行分为安全预检与业务观察：镜像内env/ELF/0555、PG角色/ACL/identity/P地址归属、实际路由是本次真实执行中必须验证的结果，不要求先在别处全做一遍才准准备。预检失败按既定关门/保留，不预填PASS；任一业务case失败真实留证、不自动重跑、不改预期。四session只L1，不声称HTTP/生产写门、全writer闭包或正式F-U01-03整体通过。

##实际动作

Read evidence/oracle/test源/INDEX及原V8独立断言，python3 -I核46+28对象与准确源hash，exit0。reviewer执行测试0项，无编译/SQL/网络/Docker/服务/浏览器、凭据env、共享dev、安装、commit/push。真实栈未自行取证、生产未验收。

仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_V9_TYPED_ARTIFACT_RUNTIME_REVIEW_20261122.md`，未改候选/runtime/QA预期，不生成READY或授权记录。
