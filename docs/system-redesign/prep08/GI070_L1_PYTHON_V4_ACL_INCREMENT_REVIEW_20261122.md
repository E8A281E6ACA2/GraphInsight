# GI070 Python V4 ACL定点增量复核

2026-11-22；reviewer `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。只读，不运行。

准确根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v4/`：acl.py6528 bytes / `038b011e69e0512be9f81cc476641cc221ff989511657a5b41d2705daea7ba89`，test_acl_complete.py2298 / `7205eb5ecf5aa6c76f7dff71163e2e2b1647599219349ecd9f185274490fb8b4`；runner31839 / `db623d849d5812618343f0d2e862494e6e77144e450492b833ba658533a97df8`和transport3265 / `1e4e0ac5076aa8b7fff8d08aef2aaaedc3d8e0d14cb706d847dee9fb50d3b27a`保持V3。

**结论：ACL完整性修订静态接受，整体联合runner仍REQUEST_CHANGES。** V4 key validation对roles/columns/tables/sequences/scope逐组采用精确字段集、list/dict类型、严格str键、bool权限、唯一性、批准键域及完整集合；members严格int0拒bool。原三类重复首项替漏项将被拒绝，不再依赖SQL看似unique，符合原QA断言。无需改原FAIL，待原QA准确快照运行再登记运行核销。

尚未解决本实例V3联合发现：runner/transport没有容器binary `env -i`清洁环境，GoV3拒PG*环境且PG镜像含默认PGDATA等，真实PG-only正对照/actor/observer会拒绝运行。V4仅修ACL，未覆盖该源；不可把ACL通过改写成完整GoV3/Python联合可运行。退原作者最小清洁exec修订，保留Go白名单，不增加共享env读取或放松安全要求。

本次Read ACL修订段、python3 -I摘要exit0；无测试/编译/SQL/网络/Docker/服务/浏览器，reviewer执行0项，真实栈未取证、生产未验收。无凭据/env、共享dev、安装、commit/push。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V4_ACL_INCREMENT_REVIEW_20261122.md`，未改被审源/QA。
