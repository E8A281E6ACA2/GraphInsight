# GI070 V10精确shell独立证据与单次微验证建议

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`，作者 `a984c685e81ea8ab8`。只读不重跑，不生成授权。

准确根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-v10-independent-qa-20261122/`。manifest **4363 bytes / SHA-256 `ca7c2e951b27736d24121463ff435ea8d9167fe5114160f5688312f25fd357d9`**，本次29/29登记对象bytes/hash匹配。测试冻结transport5819 / `4460af36bd12cf38ef0c46cbe8b413c587503bd6880efc32a80d44e47d76ef78`，不是原Docker cp实现；原suite及micro-cp失败不回写。

**ACCEPT_BOUNDED_V10_EXACT_SHELL_QA_EVIDENCE。** 本实例V10静态review提出的shell实际语义补证已满足，不需再为此新增泛化合同。建议协调方可另发准确单次none-network、无秘密、无PG/fixture/binary执行的exec-stdin微验证决定，确认实际镜像/非root/tmpfs工具兼容；本页不是该决定，不复用V9许可，也不建议直接重跑完整suite。

##断言与运行事实

完整读取两份独立测试源、RESULT及实际log：原5顶层和新1顶层均OK/exit0，共6，不把7新shell子场景重复算方法。实际/bin/sh执行transport生成的同一script原字节，只将dest位置参数映射QA temp根；$0/长度/hash/mode参数及脚本源码未另造。payload含NUL/nonUTF8/newline验证binary原bytes及0555，JSON路径验证0444。

7子场景核old final/old upload存在时失败且不删改旧内容；短stdin/同长度坏hash拒绝并清新tmp；PATH shim使chmod/mv真实exit73，EXIT trap清tmp，final不出现；成功JSON路径字节/mode正确。payload不在shell stdout/stderr或transport argv/ledger。新增过程是实际宿主shell及临时文件，不是mock简单返回exit1假证明trap；但仍非镜像工具/UID真实验证。

readback错误/交付错误抛失败，secret任意路径零command；absence准确小写NoSuch且exact-ID listing0空才absent，daemon或listing失败unknown、仍列ID present，断言符合前次清场教训。host stat70:70由fake模拟，不伪称QA宿主用户为70或镜像内身份已证。只读runtime-v10 INDEX仍NOT_READY、无APPROVED，不继承作者81或整个controller回归通过。

##建议微验证的最小范围

-仅一个新建任务标签/随机nonce的准确none-network容器，复用固定镜像，UID70:GID70、readonly rootfs、cap-drop/no-new-privileges、限CPU/memory/pids/log、/work有限rw tmpfs及PGDATA volume覆盖，入口sleep；不放松原安全设置。
-只送任务私有无秘密合成小bytes到两个批准目标之一/或明确批准两份不同固定文件，transport固定exec-i脚本，不Docker cp、不执行传入内容、不启动PG/psql/fixture、不调用suite。若工程决定只准一次传送则严格一次，不以失败自动retry。
- 实际核长度/hash/mode/UID与准确路径、工具可用性及源hash；原daemon失败机制是否被绕开只能就本次观察作有限结论，不推原suite已成功。失败保留安全分类/准确资源定位，未准重试不得重试。
- finally按精确ID/name/run/author核归属、stop/rm/notfound+exact-ID ls空及本run卷，保留所有command exit。无业务哨兵创建，写明不适用而不是PASS；秘密本次为零。
-取证后原QA/reviewer核实际微证据，再由协调方决定是否准备新完整suite准入/READY来源。任何源码/runtime改变须新hash，不让旧APPROVED自动授权新执行。

本次Read与python3 -I摘要/29对象核验exit0；reviewer执行测试0项，无SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实镜像微验证尚NOT_RUN，生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_V10_EXACT_SHELL_QA_MICRO_RECOMMENDATION_20261122.md`。
