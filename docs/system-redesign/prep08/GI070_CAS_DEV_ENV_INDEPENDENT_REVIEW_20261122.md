# GI070 CAS 开发环境 runner 非作者审查

2026-11-22；实际 reviewer `a89cc828af8aa0212`，环境作者 `a984c685e81ea8ab8`，协调方 `graphinsight-0d`。仅静态读取交付和已有证据，不执行 runner/docker/psql，不启动环境，不复审业务合同。

## 准确交付及结论

根目录 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-dev-env-20261122/`。

|文件|bytes|SHA-256|
|---|---:|---|
|pg_only_preflight.py|10017|dc3ab134086f00230ba765ede2aaccfb37af0a671d64432554a73a6f71162bf4|
|DELIVERY.json|3217|0619eec0ab1632b6d16b5d49d09d636da9cc561b1591c37764e6b5444ead1739|
|DELIVERY_SHA256.json|1379|9236473e3768d76719318118d2126f45e8bbe9736f8f27923fc40ef85e063f3e|

**结论：REQUEST_CHANGES（runner异常路径需修；既有健康证据可保留，但不是CAS验证）。** 根manifest全部13个登记对象实际hash一致；根manifest不自含hash正常。当前成功run绑定当前脚本摘要；四个旧run绑定不同旧脚本hash，原始旧脚本未随包提供，不能独立重建历史执行源码。未篡改旧exit或抹掉失败。

##具体发现及最小修订

### E1 P1 — create结果丢失可遗留没有生命周期截止的容器

`pg_only_preflight.py:43–49,84–103,147–156`：`cid = command(create).stdout.strip()`仅在命令返回并成功解析后赋值。Docker已经create成功但客户端超时/信号/输出丢失时，cid仍None，finally完全跳过资源查找和清理。该阶段容器还未start，内部120秒timeout不会运行，`--rm`也不清除从未启动的容器。已有唯一name/run/author标签足以做受限恢复定位，不必扩大扫描或清理范围。

最小修订：create前记录预定name/run；finally不依赖cid存在，按精确name+run+author查找本次资源、核验归属后清理；无法证明归属/daemon不可达则明确报告资源可能遗留、精确定位字段和保留状态，不写已清场。新增离线命令替身覆盖create已发生但返回丢失、create抛超时、信号发生于赋值前；不得借此删除未知资源。

### E2 P2 — 清理用完整运行态验收当所有权判据，配置异常可能阻止停止独占资源

第51–58、121–132、151行：`owned()`同时验证id/标签和image；此外解析整个host/mounts。若资源配置验证失败或运行期间发现image不符（应关门），finally再次调用同一函数会抛错，跳过stop。安全的归属核验与健康/配置验收应分离：仅精确id/name/run/author确认是本次独占资源后即可停止；不因不合格CPU/image等条件而失去清理能力。不能反过来移除归属校验或按通用前缀清理。

最小修订：分离ownership及resource-policy验证，清理只消费足以确认本次资源的ownership；独占证据不足则保留并报告。通过离线替身测试policy失败仍清理、标签不符绝不停止。当前已成功run不因此失效；异常清理覆盖仍缺。

### E3 P2 — 不保留旧runner源码，失败历史只能核对证据不能重建

五份run manifest中的旧四个脚本摘要分别是 `0d17ce9c20f516250c2f3b7fd2bba31a95d1f6f3ae12d54d38a04b74d9381a27`、`3c529e69d6ba3fa685fc0ac9dcaaae11b74a674c8859bc5c9f372d6ee62fdf0c`、`52a4a9b69c3153a0dd117078593fcbfbf0ecb4860fd69851a59acd2015a71cad`、`4697b5f00f4507f36ef1c1db99cfe30f81ecdc7929bd75aa8b6867ac4c3bb762`，包内仅当前runner。准确hash不能还原缺失bytes。

最小修订：可取回则按hash归档旧脚本并脱敏审查；不可取回则显式登记SOURCE_BYTES_UNAVAILABLE，不伪造回填或声称历史源码可重演。以后每run开始即快照准确脚本，manifest绑定快照而不是可覆盖路径。该项不阻止承认当前脚本对应的单次健康记录。

## 五次实际run核对

实际为**五次运行、四次exit1、一次exit0**，不是五次全部失败。另有pre-run模板/目录探测错误仅文字记载，缺原始执行记录，不当成已独立取证。

|run后缀|evidence bytes / SHA-256|记录结果|
|---|---|---|
|1654562f9b1189d0ff5321c2|50888 /0f27713487f6243e468e7f84963bc00f9df57189a93495928796ca014bfa54c3|exit1，readiness截止；当次记录container absent|
|481022efad0b6c8ead3592ad|27738 /32ad887d2715c10a9c1efc0e08b8e687c73c49955aa1ae1c69946a9377e335ff|psql健康exit0，但清理AssertionError使runner exit1；当次未证清场|
|b3b59a38b7c0e71e7ec93884|6953 /410522373b09d61d4925663c36e745daacaebc6647404e6842cb3ddfb8ec8071|exit1，Docker local日志max-file=1不兼容，bootstrap失败；当次记录absent|
|bdb352dd68ce0b5c50e3d3ec|27731 /367ff79e94c38a2e45e8821cadc92c9adb5be6b5f1d6e290a5f3b30f9b7aca8a|runner exit0，PG16.16/current db/user/transaction_read_only=on；absent，端口connect_ex111|
|e3275ca2b3831113b1cd6e3c|50889 / f687cdf40417749620a9cd83a4c0560a071ac8655b38d5ed215539dde7914f08|exit1，readiness截止；当次记录absent|

DELIVERY另记录五个精确container ID最终ls exit0/absent，其中包含清理失败run；这是作者事后证据，不改其原exit1，本review未连接daemon重验。各run SHA256_MANIFEST的evidence digest均与实际相符。

## 安全及能力边界

- 当前脚本固定本地Docker socket和命令路径、最小环境、不pull、不挂host目录、精确随机标签；PG以postgres用户、只读rootfs、cap-drop/no-new-privileges、1CPU、768MiB内存/无额外swap、pids96、限量tmpfs和日志、loopback动态端口运行。当前成功证据有相应inspect及psql记录，不等于主机独占或所有异常均可靠。
- 密码随机生成，经stdin和临时子进程环境传递，不出现在argv/证据；不读Config.Env，bootstrap诊断替换密码。未发现交付文件有真实密码输出。secret_storage的memory/stdin描述应理解为也含子进程环境，并非抵抗宿主root/docker管理员读取。whole HostConfig/Labels持久输出对本次新建合成容器未发现秘密，但建议最小字段白名单，避免以后label带秘密或将通用command捕获扩至有敏感输出命令。
- `--network=bridge`加loopback publish限制入站，**不是出站deny**。本健康镜像/固定命令不调用外部模型，但不能据此声称网络物理隔离；后续执行不可信业务/出站敏感测试需独立网络策略。本交付不提供CAS adapter可复用的常驻库，runner结束即删库；升级环境必须另有准确范围。
- `--rm`/内部120秒timeout不保证宿主SIGKILL/daemon失败清理；作者已列未验证，不视为已证明。当前没有signal/timeout故障注入测试，需按E1/E2补离线异常覆盖，真实故障实验另记录。
- SELECT version/current_database/current_user/data_directory/transaction_read_only仅证明健康及只读session；无admin_configs/admin_logs schema、双顺序竞争、审计原子性或ACK丢失。**CAS NOT_RUN，正式F-U01-03 NOT_RUN，生产未验收。**

## 本次执行边界

只读Read及python3 -I标准库解析/摘要；未import或执行被审runner。目录枚举最初三次命令因误写maxdepth参数失败，随后标准库枚举成功；两个多行摘要脚本IndentationError、一个表达式SyntaxError，均未写文件或执行环境命令；后续简化脚本成功完成digest和证据核对。不把这些本review工具失败混入作者run历史。

本review运行隔离测试0项，PG/Neo4j/Milvus/Go/Python运行态均未自行取证，资源写入零；未启动服务/浏览器、未读凭据/env、未联网安装、未触碰共享dev、未commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_DEV_ENV_INDEPENDENT_REVIEW_20261122.md`；发现退环境作者修订，不修改被审runner或证据。
