# GI070 Python V5容器内清洁exec定点复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。只读，不执行代码/命令。

准确根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v5/`：transport.py **3539 bytes / `0ef25500315ff60b738a0c7771d70d37c833ac96b63600904062c9346040be5f`**，test_clean_exec.py **1874 bytes / `4482fb4ca3d656efe1a530a558e13fa86e9b50980ace2d36fe08646548637607`**。本次实算一致；runner31839 / `db623d849d5812618343f0d2e862494e6e77144e450492b833ba658533a97df8`、acl6528 / `038b011e69e0512be9f81cc476641cc221ff989511657a5b41d2705daea7ba89`、protocol5642 / `7c8b02d15be5109722c85c209a0d14ae3d7cb414fcb0d6d7f1d9ee9e276295c9`、oracle2805 / `6492b7935ed388d19d6e537ae9dd8dc0a2dbc559bb0a7d2cb9f2102ee1c94785`未随此env修订改变。

**结论：STATIC_ACCEPT_V5_CLEAN_EXEC_REMEDIATION，原容器PG*继承环境P1代码级核销，待原QA独立实际测试。**不能把作者53顶层或此窄接受当真实GoV3/Python运行成功。

- transport.binary_args只识别准确固定`/work/gi070-fixture`第一argv，不用shell模糊匹配；exec/channel均在Docker container ID后插入`/usr/bin/env -i`及唯一PATH/HOME/LC_ALL，再放固定binary argv。清洁的是容器进程环境，不仅宿主Docker CLI环境；因此PG镜像默认PGDATA/PG_MAJOR不会传入GoV3。
- rg检查runner全部binary入口：self-check、PG-only network-probe经d.exec；actor-driver/observer经d.channel。没有发现runner用d.command或shell绕过binary_args调用固定binary。d.command仍低层能力，不能对任意未审调用者声称无旁路；当前固定可信runner入口闭包满足本次威胁模型。
- bootstrap/psql/PG健康检查不是固定Go binary，不被env-i误清，不改变PG进程初始化所需非秘密设置。PG角色秘密仍私有passfile/stdin，不新增PGPASSWORD环境或argv密钥。后续不得通过改Go拒PG*检查来迁就镜像。
- 作者测试核四入口精确literal argv顺序、仅三白名单环境变量及非binary psql不改；poisoned-runtime fake证明缺clean前缀会失败。独立QA应以同样真实argv边界检查而不是仅调用binary_args后自称容器实际验证。

仍未取证：准确PG镜像`/usr/bin/env`路径/权限、Go ELF执行兼容、PG查询/ACL/路由/P归属、真实控制器最终化。env-i引入的固定工具路径应在单独获准无秘密preflight核，不需要现在启动环境，也不要求安装新工具/镜像。GoV3 artifact和A1范围仍独立验证，HOST_PATH_UNPROVEN保留，CLI real activation继续关闭。

本次Read两源、python3 -I摘要与rg调用定位，exit0；reviewer执行测试0项，无构建/SQL/网络/Docker/服务/浏览器、凭据env、共享dev、安装、commit/push。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V5_CLEAN_EXEC_REVIEW_20261122.md`，未改被审源或QA预期。
