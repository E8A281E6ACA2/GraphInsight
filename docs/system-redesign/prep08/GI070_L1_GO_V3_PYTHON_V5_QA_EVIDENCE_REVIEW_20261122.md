# GI070 GoV3与PythonV5独立QA证据分范围复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`。只读，不重跑测试或环境。

##准确证据与判定

证据根均为 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/`。

1. `gi070-cas-l1-go-v3-independent-qa-20261122/manifest.json`：9960 bytes / `53a78b486f1c55c95c97b948f9671bdfc0d39d42e18954bb083fc1c756845f0c`，本次**62/62**登记对象bytes/hash实算一致。准确command `03dfc4520b4d3b4119f0ff2ff741c31e1e1a0d2f47883e9b2bfa3a592073703b`、pgcheck `5bae9dfef802738978d3f548d50956acb67c782ce20aa2836a8c8f62e0fc1526`绑定，不从V2自动继承。
2. `gi070-cas-l1-runner-v5-independent-qa-20261122/manifest.json`：2707 bytes / `11e59c06fc50670fb09e53a977163b911636c4bafeeb86c4d23e08cf70881d7b`，本次**18/18**登记对象bytes/hash匹配，transport3539 / `0ef25500315ff60b738a0c7771d70d37c833ac96b63600904062c9346040be5f`与本实例静态修订核验相同。

**结论：ACCEPT_BOUNDED_GO_V3_AND_PYTHON_V5_OFFLINE_QA_EVIDENCE，分范围接受，不构成联合controller live-ready或执行准入。** 未发现需否定已执行结果的断言错误；真实执行前须补下面最小交互证据，不增加通用平台或无关生产前置。

##GoV3实际证据

本review独立解析JSONL：独立39含父PASS/31叶、零FAIL；普通包201含父/181叶、零FAIL；execution/RESULT记exit0。181包含独立31，不相加。V2裁定后原测试在V3准确snapshot重跑，不是借旧PASS。CGO0构建/self-check0、坏argv2为QA记录的离线产物证据，不是镜像/PG兼容验证。

已完整读新增independent_pgonly_qa_test.go：真实database/sql fake核固定只读SQL、identity成功/错user/Commit错、失败无connected输出、PGDATA/PGSERVICE/PGHOST/PGPASSFILE提前拒绝、external/gateway字段和库/身份白名单拒绝；十字段artifact测试实际调用同privateFile在tempdir并核0600，不只是检查结构常量。其底层连接fake借用作者输入构造，独立断言明确；不是独立所有driver路径实现。

##PythonV5实际证据

完整读取3方法独立测试：四入口exec/channel捕获准确Docker literal argv，容器ID后env-i仅PATH/HOME/LC_ALL再固定binary；PG*镜像毒化模型不落入有效环境。psql不重写；真实本地匿名pipe验证返回通道字节，无Docker/subprocess spawn。报告及execution记3顶层exit0，不把四子路径或作者53方法当额外独立数量。

此证据足以局部核销容器环境继承P1的源码/argv错误，不证明真实镜像内env路径、UID/ELF或完整H/T/O运行。V5缺真实run-suite入口/准确执行准入绑定已另列V6任务，此处不接受V5整controller。

##真实执行前必须补的有限交互证据

1. **PGCheck实际公开路径的artifact/connected顺序**：现独立artifact仅tempdir helper，未执行hardcoded /work成功路径。需在新准确组合中以无网络注入db/文件或任务私有文件根seam核真实PGCheck入口：T和O身份分别成功，Commit成功且0600十字段artifact落盘后才connected；artifact写/权限失败和stdout短写不假connected。可作为V6联合fake一部分，不要求现在真实PG。
2. **旧artifact误消费防线**：不要求每次错误都删成功历史数据，但H必须只在本次命令exit0且完整connected帧后读取，artifact run/role/目标匹配；失败时旧artifact不能替新结果通关。用已有旧artifact+新查询/Commit/写失败反例核H/Go组合即可，无需为了测试新增产品清理协议。
3. **真实资源准入预检**：经明确授权后实际核env路径/clean环境、Go ELF/self-check、PG查询身份与server_addr归属本任务P、UID/权限、路由及ACL，才能记A1有限scope满足。仍保留HOST_PATH_UNPROVEN，不以false timeout/refused或hash代实际正对照。
4. **V6入口独立接受**：无准确执行准入文件/组合hash/四会话绑定必须零Docker，固定Transport/oracle，不允许任意比较器或换approval字符串自批。当前两份局部PASS不能替未来入口测试。

这些是新真实执行会消费的必要交互，不撤销当前有限PASS，也不要求将GoV3独立测试扩成全服务。真实SQL/ACL/锁/ACK、生产/F-U01-03依旧未验收。

##本次动作

Read两RESULT、独立测试源；python3 -I验证manifest全部对象与Go叶计数，exit0。reviewer运行测试0项，无编译/SQL/网络/Docker/服务/浏览器、凭据env、共享dev、安装、commit/push。真实PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_V3_PYTHON_V5_QA_EVIDENCE_REVIEW_20261122.md`，未改源码/QA预期。
