# GI070 V10固定stdin交付transport非作者复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。只读，不启动容器、不执行脚本/测试。

##准确绑定

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/`。

- revision-live-v10/transport.py **5819 bytes / `4460af36bd12cf38ef0c46cbe8b413c587503bd6880efc32a80d44e47d76ef78`**。
- test_delivery.py **2808 bytes / `9915314e0b9752650ddf26bab81f49442f5a08a919cc4a32f92c4dc7bf19e85f`**。
- runner32193 / `f1297b83a0f70cb92b8f4bbb2d1c9f1b8761749d3ab1ee6d1bc3cb3d0f27ce1a`未改。
- runtime-preparation-v10/INDEX.json1590 / `d8a97da1aa0cd6e9ed47c3028b357011c23fa87f225b9410a64f43adf612f6f9`，实际SHA256_MANIFEST登记219对象本次逐项hash一致；仅核其清单内容，不把对象数视作219项测试。suite仍NOT_READY，旧V9批准不能复用。

##结论

**STATIC_ACCEPT_BOUNDED_V10_STDIN_DELIVERY_DELTA，独立QA待实际结果。**未发现此精确固定路径/可信单写者模型下必须退作者的静态阻断；作者81 fake不代表脚本已在真实镜像运行或原cp失败已恢复。

1. cp兼容方法名不再调用Docker cp/archive API，仅准确两个/work目标与完整CID；空/过大/符号链接source拒绝，payload只通过private stdin，argv仅固定路径、长度/hash/mode，无payload/source路径/秘密内容。binary32MiB/run.json16KiB有限上限与当前14MiB binary相容。
2. `/bin/sh -ec <固定脚本> gi070-deliver <dest> <length> <digest> <mode>`中固定哨兵正确占$0，四参数分别$1..$4，均有引号，不拼入shell源码。非root `--user70:70`显式执行，保持容器readonly/cap/no-new-privileges，利用已归该UID的/work tmpfs，不提权/chown/共享挂载。
3. final和.upload先拒已有普通文件及symlink，noclobber独占创建tmp后才关闭-C允许cat重开；EXIT trap仅删除本次准确tmp，不删除已有final/其他artifact。长度/hash后chmod0555/0444，再检查final不存在才rename，成功后撤trap。当前设计可信单写者/交付前无业务actor，不要求敌对同UID文件竞态防护；不能外推为通用安全上传器。
4. 成功后独立stat核mode/UID/GID/长度、sha256sum核hash+准确路径；不匹配抛错，runner不会进入self-check/fixture。rename后readback失败可能保留final，只能按失败会话最终化处置，不自动重试或谎称temp清理等于成功。
5.交付前目标已有则在trap安装前失败，不误删它；cat/长度/hash/chmod/rename失败trap清本次tmp，若清理失败仅能retain，不能当前fake异常码推断实际无残留。runtime需继续固定70/GID70实际来源，不把此hardcode升级为支持任意UID的通用函数。
6. existence新增准确NoSuch小写分类并要求成功exact-ID ls空才absent；daemon/权限/格式异常仍unknown，不再因大小写误报已删除为RETAINED，也不因任意exit1假清理。完整ID残留返回present。

##独立QA/真实验证的最小边界

作者test_delivery的short/failure/exists仅fake返回exit1，**不证明shell本身**执行了noclobber/trap/原目标保护。原QA应在无Docker/无秘密的本地等价临时目录/受控shell或精确脚本分析seam核实际脚本文本：binary和runjson两模式、已有final/temp/symlink不删除、短stdin/错误hash清临时、成功长度/hash/mode、argv quote/$0位置；或明确其只能fake覆盖，后续获准单次微验证再取真机。不能仅检查mock exit便宣称脚本兼容通过，不需要扩成新大合同。

与GoV4相容：产物仍固定/work/gi070-fixture及/work/run.json，0555/0444、后续env-i四入口及PG-only/body artifact规则不改。先前suite FAIL及微copy FAIL保留；新transport解决的是交付机制候选，不证明真实PG/ACL/锁/ACK。独立QA及精确执行记录/新批准后才可安排最小微验证或suite，无须降低readonly/caps，也不能拿旧批准重跑。

本次Read源码/测试/INDEX、python3 -I摘要/219对象核验，exit0；reviewer测试0项，无SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实栈未取证、生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_V10_STDIN_DELIVERY_CODE_REVIEW_20261122.md`。
