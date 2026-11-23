# GI070 环境V2原reviewer复核及L0激活差异核对

2026-11-22；实际reviewer `a89cc828af8aa0212`，环境作者 `a984c685e81ea8ab8`，协调 `graphinsight-0d`。原E1–E3提出者复核，不换审，不运行runner/测试/docker/psql；环境与L0激活分范围判定。

## A. 环境V2准确绑定

根绝对路径 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-dev-env-20261122/revision-v2/`。

|文件|bytes|SHA-256|
|---|---:|---|
|lifecycle.py|2836|8552587e26b3613e8502a60638b4ee7fadcdb93b45e995f2d559bbcd2e01ad31|
|pg_only_preflight_v2.py|10310|9a8d2ec7192e27df188ffafbe8ebb7029fe00ac3d15fe2b59d5684e5843c521e|
|test_lifecycle.py|2993|85433bef041220755fc3e10635decfc41ec56e6be6a5c5708981ac3944fa7f0e|
|offline-test-result.json|1079|5ff3ea9f152805528a8d9f9f592f8183aeeaed1d980b8b5e5ed97c101c87bf21|
|DELIVERY_V2.json|2443|b8f55a6629838abd46bedbf7dd116d72158a8259fa764607d89101517d495a7c|
|DELIVERY_V2_SHA256.json|1688|0073736335f8ee103e37a567d9b272ce453fb4972e7daba656d01ec6a4945e38|

根manifest全部15个登记对象实际hash匹配；两个run manifest及最后run source/SHA256.json的全部对象摘要匹配。原审核脚本另存archive-reviewed-v1/pg_only_preflight.py，10017 bytes / `dc3ab134086f00230ba765ede2aaccfb37af0a671d64432554a73a6f71162bf4`，与原审字节一致。

**结论：ACCEPT_BOUNDED_HEALTH_RUNNER_REMEDIATION。E1/E2在本次静态代码与helper测试证据层解决；E3按明确SOURCE_BYTES_UNAVAILABLE及新run源码快照策略解决交接缺口，不倒改历史失败为PASS。** 本结论仅适用健康runner；不能凭它启动CAS、建schema或判断真实业务原子性。后续PG任务仍有其准确合同/runner/角色/资源准入。

### E1 无cid恢复

`pg_only_preflight_v2.py:42,151–169`在create前固定name，finally不依赖cid调用恢复；失败登记精确name/run/author/id locator。`lifecycle.py:6–24`精确name搜索、要求至多1候选、完整ID、name/run/author及可用known_id一致，未启动容器显式rm。因此create成功但返回丢失/赋值前信号，不再当然跳过已存在资源；不确定归属绝不stop/rm。

helper测试覆盖无cid、模拟timeout/赋值前信号和daemon故障；不是whole-main真实信号或daemon异步create完成竞争测试。若daemon创建操作仍在途、资源尚未可见，单次空搜索不能证明未来不会出现；这属于尚未取证的daemon/控制面迟到边界，不可把本次helper PASS扩成所有create故障清理保证。需要此类严格故障保证的后续环境任务应提供命令终态/延迟复查或保留定位记录，不据此宣称宿主失效安全已证明。

### E2 ownership与policy分离

清理函数不再检查image/CPU/日志等policy；只检查独占身份后stop/rm。主runner的owned/policy仍用于健康验收，但finally不调用它。错误nonce/full ID不清理，policy失败仍清理的测试可观察到stop。AutoRemove异步采用有界重查，已停止未自动删除对象可rm；known_id改名也会最终报告retained，而不是误称无资源。

### E3 历史与源码快照

DELIVERY明确四个更早版本SOURCE_BYTES_UNAVAILABLE，不捏造历史重建；保留原包/旧失败。当前run前复制runner+lifecycle并在create前hash，最终manifest绑定快照。首个V2 run是10023字节runner / `f1568c358cc999e5edef4c75a4cc5d9d8572a6d1fef7cec9bead095ea23dcd23`，也已保留源码，不冒充当前10310字节runner；当前对应第二run。新快照策略不等于历史缺失源已找回。

## B.现有证据资格

- 作者离线记录：7个fake helper tests，exit0，保留stderr逐项ok。它们调用真实cleanup helper及fake transport，不运行daemon；timeout/signal测试是在测试内抛异常后手工调用helper，**不是完整main signal集成**，DELIVERY已准确限制。reviewer未重跑，不签独立QA运行PASS。
- `run-1c3374e8f2c13f94ed74f138/evidence.json`：20695 bytes / `32f4c1fda63f6f79434106b3775020d936f4ad1fd5a30f7177bec22d652f2464`。
- `run-40a407462ad0c654a1e7efde/evidence.json`：20876 bytes / `b817860f0e758db9779fed371169d7199d6c6fc6eb237741b6f98100eb1839f2`。
- 两次均记录runner exit0、psql PG16.16/gi070_health/transaction_read_only=on、精确资源恢复集合、container_absent=true、loopback connect_ex111。DELIVERY另列精确ID最终absence exit0。这是作者已有实测记录的静态核验，不是本review连接daemon重新取证。
- loopback publish、非root/只读rootfs/cap/CPU内存/pids/tmpfs/日志限制保留，无新增共享挂载或外部下载。密码经内存/stdin/子进程环境，未见证据输出原密码；不能抵抗宿主root/docker admin。bridge不等于出站deny，已显式列未证；不可复用此网络作为任意业务出站沙箱。
- CAS schema/fixtures、竞争/审计原子性/ACK及生产闭环全NOT_RUN/未验收。7项fake与两次health不是CAS或正式F-U01-03通过。

## C. L0激活页定点核对

读取 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_L0_IMPLEMENTATION_ADMISSION_20261122.md`，当前 **5467 bytes** / **`107c6827aa1915410c9b92191514b952adf96f8a3c76be045b83e22d713900cf`**。

**结论：ACTIVATION_SCOPE_UNCHANGED。** 对比本reviewer先前准确读取4853字节版本，变化集中于第3/13/36行：协调方登记carrier QA/review实际返回、依据原scope接受激活、开发真实实例 `a901819fbf4349c6a`及另核base/worktree。第15–32行实施最小边界和测试限制保持：仅未接线Go strict decode/raw分类/SQL adapter脚本驱动，禁止公开guard/UI/session/真实PG/网络/listener；普通方法运行行为不在L0改，仍留后续切片。未借环境修订扩大L0为真实PG任务，未改变整单HOLD/required fixture或继承运行PASS。

本结论不审开发尚未交付的源码，也不证明其worktree/base已实际核验；开发派单身份来自页内和协调交接。页内“环境health退修”反映旧状态，可由协调后续记录本次环境有限接受，不影响L0范围且不授予自动PG许可。

## D. 实际执行边界

本次Read代码/交付/测试源、标准库目录/hash/JSON解析及wc/sha256sum，未import执行被审代码。一次摘要脚本IndentationError退出，修正为只读表达式后核验成功exit0，未产生资源。未运行隔离测试（reviewer执行0项）、真实DB/服务/浏览器或构建；PG/Neo4j/Milvus/Go/Python运行态未自行取证，写入范围零。未读凭据/env、未触碰共享dev、未联网安装、未commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_DEV_ENV_V2_REVIEW_20261122.md`；原审/被审代码/证据和激活页均未修改。
