# GI070单次微copy失败机制及清场证据复核

2026-11-22；reviewer `a89cc828af8aa0212`，环境作者 `a984c685e81ea8ab8`。只读，不重放cp或启动容器。

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/copy-micro-preflight-5d1ed294ef45ed799d0d1aa7/`。

|证据|bytes|SHA-256|
|---|---:|---|
|preflight.json|32112|a0d635dc81e022af5f7af732e3a3b634684703332a442d9c80fae7d9c2d1ab58|
|final-absence-and-cause.json|1821|fd96663d740ca4ad8b4b0222f6f94fb488f010f6b5f90cac40ca47a2580dc6f3|
|synthetic-copy|26|30c19b64d71ee90163d4e97703a3dd69eb96a09b2ded69c37ec63ed45feee04b|

实际诊断transport `copy-diagnostic-v1/transport.py` SHA `a27fa34dff8bd1de8ffbc988b518011efd35dbb2513c6ebd821e41b8f2a6d00e`，本次源码读取/hash与交接一致。

**结论：接受本微预检的有界失败机制及最终不存在证据；原suite仍FAIL，cp根因不能写成已恢复原stderr。**

- create记录仅none网络、UID70/GID70、readonly rootfs/cap-drop/no-new-privileges/资源限额、/work rw exec tmpfs及PGDATA覆盖tmpfs、入口sleep；未启动PG/psql/binary或传秘密。实际inspect和/work700:70:70一致，原copy_attempts=1/exit1，无重试。
- 微诊断补充报告安全daemon错误为`container rootfs is marked read-only`，与该readonlyrootfs+work tmpfs组合中Docker cp受rootfs保护的兼容性机制相符。原preflight cp账仅UNCLASSIFIED_REDACTED，精确句子来源是作者后续安全补充，不冒称本review看到了独立原始stderr流，更不能倒填成第一次suite丢失stderr。该机制足以指导替代copy工具验证，不证明所有同类环境或其他root cause均排除。
- 原cleanup记录RETAINED/AssertionError保留；其前面stop0、inspect running=false、rm0已发生，随后准确ID inspect1返回小写`error: no such object`，旧大小写assert误判。补充只读exact-ID inspect同样明确notfound、container ls exact full ID exit0空、本run label volume ls0空，不是将任意exit1当不存在。可接受该准确微容器最终已删除、无本run卷，不延伸为全宿主无资源。
-诊断transport仅固定binary/run.json目标、完整CID，stderr仅内存分类，不持久原文/source pathname/秘密。当前分类词表未识别`rootfs is marked read-only`而得到UNCLASSIFIED是诊断覆盖缺项，不是原失败被吞成成功。安全兜底拒绝仍成立；若以后加词类需新hash，不能动态原文全量输出。未复核其4fake日志为独立QA，不虚称已运行。

建议后续固定exec-i非root stdin写/tmpfs再长度/hash/mode/rename为合理最小候选，保持readonly/caps/固定路径，待新源码与独立QA审查后再决定有界微验证或新suite，不据本报告自行授权。复制机制失败不涉及业务CAS/ACL/锁/审计，不能称真机闭环。

本次Read窄记录/transport、python3 -I摘要，exit0；reviewer测试0项，无SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。原suite业务NOT_RUN，生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_COPY_MICRO_FAILURE_CAUSE_CLEANUP_REVIEW_20261122.md`。
