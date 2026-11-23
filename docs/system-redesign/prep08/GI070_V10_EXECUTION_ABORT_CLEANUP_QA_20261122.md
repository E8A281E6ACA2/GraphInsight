# GI070 V10真实预检失败/只读现场/清场独立QA

2026-11-22；实际QA `ae23cf539a777bbe9`；执行 `a984c685e81ea8ab8`，接管 `graphinsight-0d`。只读审查，不重跑命令。

## 输入与结论

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/runtime-ready-v10/`。

- `takeover-cleanup/cleanup-record.json`23664 bytes / SHA-256 `3c843fa67ab1e9aecf99a0d75b7c2932fe22123ba8015c75a723a54cee8e8352`，实算与交接一致。
- `execution-after-new-admission/execution-result.json`3144 bytes / SHA `cfcfe1bf36dbe35fad52f61b0412d209578f4398db248e2e2e9bac60ba1a5b41`。
- 独立断言实际argv准入hash为 `622ba3ab1784bfea79cf5495ec753eb547f7c36624403fe992e1dd83cc74cd02`，该文件suite_sha256与suite-READY实算一致；case-1/state.json与执行result.state一致，清理四ID与原intent逐项相同；raw SQL输出JSON与readonly_db_observation汇总一致。exit0，仅标准库，不执行资源操作。

**结论：CONFIRMED_V10_PRE_BUSINESS_PREFLIGHT_ABORT / EXACT_CLEANUP_EVIDENCE_ACCEPTABLE；只读数据库观测可有限接受，事务SQL证明仍缺输入原文。** 唯一真实suite exit1在T PG-only network-probe预检，未开actor/O业务通道，后3session NOT_RUN，CAS0。清理成功不使预检/业务通过，无L1闭环/CLOSED/HTTP F-U01-03 PASS。

## 已执行与未执行分开

执行result如实保留前两次argparse exit2：一次协调派发排版、一次作者重复拼接，声明均无资源；当前材料未附这两次原stderr，只作交接记录，不把它们合并为真实资源重试。唯一实际带资源命令exit1、safe_error DOCKER_EXIT_1、raw_stderr NOT_RECORDED，**不猜T身份查询/权限/网络/文件或Commit具体失败原因**。

case-1确有self-check-T/O、acl-check.json文件，执行方记录stdin delivery/hash/stat/selfcheck/fixture/roles/ACL已达；本QA未全量重算这些ACL列或独立复跑selfcheck，不能把文件存在单独等同全部预检PASS。T pg-check artifact stat exit1明确No such file；不补跑失败probe，不用artifact缺失推断是查询前还是事务提交后出错。真实路由/A1scope、T/O身份只读Commit门仍未通过取证。

## 活库现场与oracle范围

35步安全输出有argv、exit、stdout/stderr/utc；先核P/T/O/N完整ID、精确name、run `c3fdeef3e27e9e94aa5a828a`、author标签；top T/O仅sleep，P为postgres。清理前P活态，固定目标P容器exec-i，`env -i`加任务setup的PGPASSFILE路径、psql -X -w -h127.0.0.1 -Ugi070_setup -dgi070_fixture -qAt ON_ERROR_STOP=1 -f-，exit0/stderr空，未输出秘密值。读取身份是任务bootstrap/setup，**不是T/O最小权限或实际CAS连接身份验证**。

raw输出与批准种子有限字段匹配：
- target恰id101/retrieval/mode/keyword/v7、updated_by NULL、flags false；
- S102 retrieval/rrf_k=60/v1、S103 system/fixture_marker=synthetic/v1，updated_by NULL；
- audit仅seed900 fixture_seed/fixture/success/details精确字符串{}，actor/resource_id/trace NULL；新success计数0；
- other_clients=[]。

**证据缺口：SQL实际stdin文本没有归档，也无固定SQL文件/摘要绑定。** argv是`-f -`，stdout能核结果，但本输入不能独立核BEGIN READ ONLY/隔离级别/具体SELECT过滤域、other_clients过滤谓词及COMMIT，故不将“只读TCP事务已完整结束”或“全库无其他事务”作为已证事实。需要已有安全SQL来源/确切输入记录作补充；不要求重跑资源或恢复已删库，不以猜测补齐。other_clients=[]只按执行方输出域观察，不能在缺SQL时推广为全部PG会话/事务均无在途。

没有O initial baseline、未执行CAS阶段/最终oracle，因此本次是种子期望字段核对，**不是完整before-after哨兵digest证明**；updated_at等未输出列不在已验证集合。清理记录自身也明确这一边界，无降标PASS。

## 停止与最终不存在

先停止T、O，再P，均exit0，后inspect running=false；T/O exit137是sleep占位终止，不是业务actor正常成功；P exit0。再T rm、O rm、P rm，均归属复核后exit0。N删除前members={}，随后rm0。每个容器完整IDinspect为明确No such container，网络为明确not found，各有完整ID ls exit0/stdout空/stderr空；run标签volume ls同样空。与此前只存exit的微预检不同，这份原始安全输出足以独立支持记录时点准确资源不存在及无本标签卷残留。

未按前缀/prune删共享资源，未删除PG迫使业务锁收敛；业务actor尚未启动且T/O先停。不过缺只读SQL文本的事务证明不因容器删除被追溯补全。原state保持QUARANTINED_RETAINED，接管处置另记录，不抹exit1。

任务临时passfile/PGDATA依冻结资源方案是容器私有tmpfs；实际容器停止删除支持其生命周期结束，**不作宿主内存/介质法证擦除或未知副本销毁保证**。无用户真实业务数据或生产库写入取证。

## 实际动作与下一门

QA只Read/JSON安全摘要/python3 -I hash及对应断言exit0；唯一新写本记录。没有运行Docker/psql/PG/probe/浏览器/网络，不读.env/凭据、不触共享dev、无安装/commit/push。Neo4j/Milvus/Go/Python业务运行态未取证，生产未验收。

后续诊断/新重跑须独立准确源/准入，不以历史离线PASS绕过本次真实预检失败。建议先保留本失败原因限制，并补已有只读SQL原文/摘要来源，再由原reviewer核证，不用临时重跑或修改expected补验收。
