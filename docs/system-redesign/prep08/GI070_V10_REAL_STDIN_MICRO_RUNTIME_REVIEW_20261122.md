# GI070 V10真实stdin微验证及新suite工程建议

2026-11-22；reviewer真实实例 `a89cc828af8aa0212`，执行作者 `a984c685e81ea8ab8`，协调/接管 `graphinsight-0d`。只读证据，不重跑、不生成批准。

##准确证据

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/`。

stdin-micro-preflight-52980aa4c02e83a8a66fcf1d/result.json **20197 bytes / `05a032e892b679531a8bb163ec98570cdd8944b8ade91f67796cf4b73dfd5871`**。同目录synthetic-binary33 bytes / `3f2663c30a96c67372f980ba00114d14b57930f80264d8b28b57cbcc458b3b9b`，synthetic-run.json43 / `0f6ae78f44e7ad8e6b251bd09985b886b2839360dd3fdc487f3b52e4fb6b44ee`，均与三对象manifest及result逐项一致。

transport准确V10 SHA `4460af36bd12cf38ef0c46cbe8b413c587503bd6880efc32a80d44e47d76ef78`；runtime-preparation-v10 INDEX1590 / `d8a97da1aa0cd6e9ed47c3028b357011c23fa87f225b9410a64f43adf612f6f9`，其219登记对象hash本次再核一致。旧V9源/批准及失败记录不改。

##结论

**ACCEPT_BOUNDED_REAL_STDIN_MICRO_EVIDENCE；建议在原QA实际证据接受及准确新工程决定后，可安排V10固定四session受控L1取证。** 本次证据解决真实镜像中readonlyrootfs下固定stdin落盘的兼容性问题，不等于大binary执行、PG/ACL/route/CAS已验证；不可复用旧V9批准或自动重跑。

##能力核验

准确微容器ID `152dedb75dae8103186110e08e4568dfaacdca5fce6e860872265595ef8e9483`，name/run/author/image匹配；policy实际记录none network、user70:70、readonly rootfs、cap-dropALL/nnp、1CPU/256MiB无额外swap/PID64、限日志、仅任务tmpfs且无业务bind。两次固定目标delivery exit0，argv为准确V10脚本、--user70:70/private stdin，无Docker cp/外部目标；payload不出argv/ledger。

实际stat/hash读回分别555:70:70:33和444:70:70:43、SHA与源完全相同，两模式验证到位。内容未执行，入口仅sleep；无PG/psql/schema/fixture/业务actor，不能把固定文件名gi070-fixture当实际binary已执行。小payload成功不证明实际14MiB ELF和全部工具链性能，但已排除旧Docker archive/cp API的该操作兼容机制；更大真实binary/hash/自检在新suite安全预检阶段验证，不再需要无关静态合同。

##清场证据范围

同完整ID破坏动作前inspect、stop0、再次inspect0、rm0、inspect1、exact-ID listing0及随后all-container exact-ID listing0、run-label volume listing0均有命令账。result记EXACT_CONTAINER_ABSENT_NO_TASK_VOLUMES，准确新existence源码只有NoSuch+成功空listing才给absent，因此可接受执行者经该门确认本资源删除；但持久命令账仅exit、未保存最终NoSuch/空stdout原文，reviewer不冒称独立读到了完整absence返回内容或重连daemon确认。建议后续清理记录保存安全的absence分类/计数，避免依赖汇总布尔，不要求重跑已清理资源。

任务临时文件随tmpfs容器停止删除销毁，非秘密测试内容无额外擦除要求。无业务哨兵，不适用不能记哨兵PASS。协调报告的准备SyntaxError未启动资源应作为准备历史另存，当前result未含该原log，本review不把转交当原始执行证据。

##runtime更新与执行建议边界

V10候选固定新transport，GoV4 binary/source/build/fixture和实际UID引用不改，四run/runtime引用更新并绑定同精确Python组合。219对象包含准备文件/源/归档，不是219项测试；suite仍NOT_READY，先前V10独立6方法精确shell仅局部接受，真实微证据也不是整controllerQA重跑。

在原QA核本微记录、协调确认唯一执行/接管、签准确READY suite/root及新hash-pinned决定后，可固定normal-A/normal-B/U01/U02四个全新独占session受控运行。安全预检先核实际大binary交付/ELF/env-i、PG身份/ACL/P地址归属/route；任何失败停、不自动retry，实际日志/命令exit及原失败保留。业务结果、10s/30s、OSwait/backend终态、observer归档及精确清场仍按原合同；预检失败不能以本review接受跳过，未知/迟到资源保留交接管。

该建议仅L1合成PG，不等HTTP/正式F-U01-03整体/生产。源码、manifest或执行root变化须影响复核；本页不创建授权、不主动运行资源。

本次Read和python3 -I摘要/219对象/安全policy核验，exit0；reviewer执行0测试，无构建/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实PG业务仍未验收，生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_V10_REAL_STDIN_MICRO_RUNTIME_REVIEW_20261122.md`。
