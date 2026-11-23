# GI070 L1 固定测试基础设施实施范围

协调实例 `graphinsight-0d`，本页只登记测试基础设施编码，不授真实CAS执行或生产准入。用户开发隔离环境常设许可按AUTHORIZATION_AND_DISPATCH.md执行；本单测试实现仍消费准确已审设计。

## Python控制器：已派有界离线实现

作者 `a984c685e81ea8ab8`，独占 `gi070-cas-l1-runner-20261122/`；只改新Python协议/控制器及fake测试，不改已验health包、L0产品源、Go binary或DDL。依据生命周期V2（18075 bytes / `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`）及短执行绑定补充（6997 bytes / `7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b`），原QA设计级接受及原reviewer `11c9d2b72369ba1b7e6c663c7ef1116444c228c63137c845f914d64e9df5af15`有限接受均已实际交付。

仅固定H/P/T/O单会话runner及严格JSONL/intent/ownership/finalization，离线fake transport/进程/时钟验证。阶段不启动容器、PG或真实业务；不得将plan-only或fake通过说成真机runner已验证。真实入口待源码、测试binary/DDL、角色及资源manifest由独立QA/reviewer核后另记执行决定。

## Go binary/DDL：已据实际独立结论有界激活

作者拟由 `a901819fbf4349c6a`承担；准确提案位于其独立worktree：`docs/system-redesign/prep08/gi070-cas-l1-binary-binding-20261122/GI070_CAS_L1_BINARY_BINDING_PROPOSAL_20261122.md`，10704 bytes / `fc8e8298749e1a3956dcd6d974dcdea8b2b51d60c50a67748fd32ba8857527cc`。主目录同名空目录不是交付。跨worktree Write曾被拒绝，后续直接只读该worktree，不复制绕过限制。

原QA `ae23cf539a777bbe9`已给 `DESIGN_ACCEPTABLE_FOR_BOUNDED_TEST_IMPLEMENTATION`，原reviewer亦实际接受提案为固定测试实现输入，见 `GI070_CAS_L0_ACCEPTANCE_AND_L1_BINARY_BINDING_REVIEW_20261122.md`（7094 bytes / `e15690186e22bb30ded756093d2b4d355a70f44d5e4c3f7e3ab3cf7d3be1502c`）。协调方据这两项实际结论激活 `AUTHORIZED_BOUNDED_TEST_BINARY_IMPLEMENTATION`，仅离线编码/编译/无DB测试，不启动真实环境，只限test-only TestMain固定分流、driver测试包装、独立observer和合成fixture；L0两产品源hash保持不变，普通go test不启动资源，不能自扩production proof、HTTP/UI或生产写门。

## Go V4 文件证据窄补：已明确派发

协调方已向原Go作者 `a901819fbf4349c6a` 明确下发 `AUTHORIZED_BOUNDED_TEST_V4_IMPLEMENTATION`：仅测试层固定公开PGCheck wrapper与同body WithStore、0600文件写入/短写/Sync/Close/rename故障及原子替换验证。真实路径保持 `/work/gi070-pg-check.json`，不新增任意路径参数，不在宿主创建共享 `/work`；两L0产品源不变。旧V3归档保留，动态同body fake与公开wrapper静态核验分别报告，准确新hash交原QA/reviewer复核。该派发仅离线编码和测试，不授权真实PG/Docker执行。

Python V6的非零/超时停止读取artifact与同run新鲜性边界由原作者只读核明，正交原reviewer按可信固定binary模型判断是否另需最小修订；未因此自行改变冻结版本或宣布真实执行通过。

##交付与验收约束

作者、QA `ae23cf539a777bbe9`、reviewer `a89cc828af8aa0212`分实例。冻结源码、独立快照测试、实际命令exit及可取回manifest分别登记；发现退原作者，旧失败不覆盖，标准不迁就代码。接口新增须双方确认并版本化，秘密/运行事件通道分开，不靠互相传消息扩授权。无commit/push/发布、共享dev/凭据、外部计费或网络安装。后续真实PG必须独立核安全预检、固定命令、hook/ACK、角色/网络/UID和清理取证，L1不冒正式HTTP F-U01-03通过。
