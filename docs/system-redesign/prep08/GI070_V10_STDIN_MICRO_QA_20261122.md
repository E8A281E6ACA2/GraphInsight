# GI070 V10 stdin微预检独立QA

2026-11-22；实际QA `ae23cf539a777bbe9`；执行作者 `a984c685e81ea8ab8`。本轮只读、不重跑资源。

## 输入与结论

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/stdin-micro-preflight-52980aa4c02e83a8a66fcf1d/`。
`result.json`20197 bytes，实算SHA-256 `05a032e892b679531a8bb163ec98570cdd8944b8ade91f67796cf4b73dfd5871`匹配。SHA256_MANIFEST.json中两合成文件与result摘要全部实算匹配：binary33 bytes/`3f2663c30a96c67372f980ba00114d14b57930f80264d8b28b57cbcc458b3b9b`，run43 bytes/`0f6ae78f44e7ad8e6b251bd09985b886b2839360dd3fdc487f3b52e4fb6b44ee`。

**结论：ACCEPT_BOUNDED_STDIN_DELIVERY_MICRO_EVIDENCE_WITH_CLEANUP_DETAIL_LIMIT。** 可支持V10准确transport在该固定镜像/readonlyroot/tmpfs条件下的两固定目标stdin交付兼容性门已取得真实记录；不是CAS/完整suite/production PASS。真实新suite仍需准确新输入和独立工程执行准入，旧V9批准不跨hash继承。

## 核对结果

- result绑定transport SHA `4460af36bd12cf38ef0c46cbe8b413c587503bd6880efc32a80d44e47d76ef78`，与已独立离线核的V10源相符。命令序列21项，无docker cp，两个交付exec-i/private_stdin、固定长度/hash/mode参数，后stat/sha256sum均exit0。实际汇总stat分别555:70:70:33和444:70:70:43，hash与本轮实算源字节一致；没有执行这些合成文件。
- 实际policy完整ID/name/run/author相符，固定image `81e77a...`、user70:70、network none、readonlyroot=true、Privileged=false、capdropALL、no-new-privileges、1CPU/256MiB无额外swap/PID64、无Binds/AutoRemove，/work64MiB rw exec tmpfs与PGDATA覆盖1MiB noexec tmpfs。该环境是sleep占位，不是PG或业务binary运行，不能据此声称PG身份/ACL/网络A1范围已取证。
- 两份payload实际字节未出现在result文本；日志仅记录argv/exit/private_stdin，不保存stdin内容。两个源文件是显式合成内容，不是用户秘密。未读任何.env/共享凭据。
- 准确容器ID `152dedb75dae8103186110e08e4568dfaacdca5fce6e860872265595ef8e9483`，记录先inspect归属，再stop5秒exit0、inspect0、rm0，之后完整IDinspect1、完整ID ls0、再次ls0、run标签volume ls0；顺序合理，无批删或重试。

##证据限制与历史保留

本result的commands仅argv/exit/private_stdin，没有对应stdout/stderr或stop后完整inspect内容。因此“明确NoSuch文本、IDls输出空、卷输出空、running=false”在本输入中是执行方cleanup汇总，**QA不能从exit1或exit0单独重新计算这些输出事实**。可接受为执行方记录的有界处置，不冒称与此前逐条raw输出清理同等的独立可重算证明。如后续需强清场关闭，应补该次原始安全输出（不能重新破坏性执行或伪补）；当前记录不提示实际残留，也不因证据粒度不足要求重跑微测。

协调方说明前inline SyntaxError发生于资源动作前；当前目录result未记该错误原文/exit，本QA保留为交接历史说明，**未独立核其原日志**，不把它改为微执行业务失败或隐藏为零错误。原copy微失败和首suite失败保持原证据，不回填其daemon细节。stdin成功仅验证新交付机制，不使历史FAIL变PASS。

真实镜像内len/hash/mode适配已由这次记录支持，但完整binary ELF/selfcheck、PG正向身份query、路由、ACL、双顺序/U01U02/哨兵/事务终态仍未运行。无生产闭环、HTTP F-U01-03或CLOSED结论。tmpfs停止删除属于资源生命周期处置，非介质法证擦除证明。

工具仅Read及python3 -I标准库hash/JSON核对，exit0；唯一新写本QA记录。未运行Docker/PG/服务/浏览器/网络probe、未联网安装、触碰共享dev、commit/push。待原reviewer核准确边界后，由协调方决定下一单授权，不由QA启动suite。
