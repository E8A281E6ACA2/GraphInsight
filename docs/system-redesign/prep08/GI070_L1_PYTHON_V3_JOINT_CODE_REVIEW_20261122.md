# GI070 Python V3联合协议/ACL非作者审查

2026-11-22；reviewer `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。只读，不运行。根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v3/`。

准确源：runner31839 bytes / `db623d849d5812618343f0d2e862494e6e77144e450492b833ba658533a97df8`；acl6211 / `861a8e434b123124ee94f3db9f418ac2fe0e77d3de090a9c52d98b6990d8d3e7`；oracle2805 / `6492b7935ed388d19d6e537ae9dd8dc0a2dbc559bb0a7d2cb9f2102ee1c94785`；transport3265 / `1e4e0ac5076aa8b7fff8d08aef2aaaedc3d8e0d14cb706d847dee9fb50d3b27a`。本次实算一致。

**结论：REQUEST_CHANGES，PV2-1/2代码级修复，ACL完整性FAIL确证，另有真实GoV3联合执行阻塞。** 作者43 fake PASS不覆盖独立FAIL；旧V3保留，V4另审。

##ACL P1完整性缺口

acl.validate:45–56仅len tables6/sequences4/scope2及逐行合法性，没有核(role,table)/(role,sequence)/role的唯一完整键集合。重复合法第一项可以顶替漏掉的其他角色/表/sequence；未观察到的对象可能有危险权限，函数仍返回合规。columns段已经有seen/full-set，其他三段未保持同等完整性。

独立QA `gi070-cas-l1-runner-v3-independent-qa-20261122/test_v3_independent.py:13–21`正是复制合法首项替换三集合，期待ValueError，契约要求完整实际权限观察而非行数，断言成立。即便当前SQL看似天然唯一，也不能据此跳过artifact读取/完整性的验证；不将独立3FAIL改PASS或删测试。最小修复三个集合分别严格键域、唯一性及完整集合，类型/未知字段拒绝。无需真实PG。

##联合GoV3 P1：容器binary未使用清洁exec环境

GoV3 gi070Connection显式拒所有PG*环境（command:227–231）；当前PG镜像默认Config.Env有PGDATA/PG_MAJOR等，H的transport.exec/channel仅设置宿主Docker CLI ENV，没有对容器内exec环境做env -i。镜像环境仍被Docker exec继承。runner.network_preflight直接执行binary network-probe，故真实GoV3会先PG_ENV_FORBIDDEN退出，无法产生PG正对照artifact；T/O channel同样受影响。fake subprocess不模拟镜像继承环境所以全链PASS不能证明实际组合可跑。

最小修订：T/O固定binary全部入口使用固定`env -i`加必要PATH/HOME/LC_ALL等明确非PG配置（含self-check/PG正对照/actor/observer），passfile通过固定参数，不能为通过而放松Go禁环境。实际literal argv和fake镜像PGDATA反例、精确runtime env白名单应交QA核。宿主ENV与容器ENV严格区分，不读共享env。

##已修与其他边界

- O archive不再final后cancel，直接close/wait0再取artifact；T cancel_sent幂等后只close/wait，响应PV2-1/2。本次读取独立QA本地匿名pipe反例，O已关读端/T已cancel均通过路径设计，未自行重跑。
- A1仅PG十字段artifact、server_addr匹配本任务P/N端点、无外部Dial/host sink，方向与采用范围一致。Go source不自证IP归属，由H核正确；route/拓扑真实取证仍未执行。
- oracle固定胜者/两模式持久结果与旧audit/哨兵/artifact逐字段，避免任意True comparator替代业务事实。actual fixture/schema/ACL SQL仍未执行，不以文字或hash证明权限已核。
- literal四Session E2E fake是实现交互证据，不是真Docker/PG/route/UID/ACL/ACK；CLI关闭应保持至精确组合/独立QA/资源准入。

本次Read源码、QA窄断言及python3 -I摘要；一次猜测QA文件名Read不存在后按目录定位正确文件，无测试/编译/SQL/网络/Docker。reviewer执行0项，真实栈未取证、生产未验收，无凭据/env、共享dev、安装、commit/push。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V3_JOINT_CODE_REVIEW_20261122.md`。
