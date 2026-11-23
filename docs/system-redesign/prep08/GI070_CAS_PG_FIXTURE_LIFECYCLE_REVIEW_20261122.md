# GI070 PG fixture生命周期候选非作者审查

2026-11-22；真实reviewer `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`，协调 `graphinsight-0d`。只读候选，不重审health runner，不执行环境，不代独立QA。

##准确输入与结论

审查路径 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_PG_FIXTURE_LIFECYCLE_CONTRACT_20261122.md`：**12535 bytes**，SHA-256 **`6a02ad443a95e18b15766a6f50190330e51e7070325ac01379c255858c6a5089`**。本次完整Read，wc/sha256sum实算exit0。

**结论：REQUEST_CHANGES_FOR_MINIMAL_EXECUTABLE_TOPOLOGY；生命周期安全方向认可，设计准备可继续。** 不要求先建通用调度/备份平台，也不因固定测试binary尚未存在就否定准备；但以下拓扑/控制约束应由作者直接冻结，不能只把关键进程关系留给启动manifest临时决定。候选目前不是可执行L1环境准入，L0代码工作不受本结论阻塞。

## L1 — P1：actor隔离与observer存活所需的进程/容器拓扑未明确，可能无法兑现join失败策略

**锚：第28、34、47、63–67行。** 第28行允许actor/observer固定测试进程运行于“同任务新容器”，没有明确是否同一个测试容器/同一个固定命令进程。第65行却要求pause所有actor容器，而PG与独立observer继续运行；第66行又说“才恢复独立observer”。如果常见L1实现是单个Go测试进程内A/B goroutine和observer连接，pause该容器会一起停observer；如果多个容器，锁前屏障/driver私有事件怎样到控制器又未选定。不能一面允许任意布局，一面声称固定状态可执行。

**最小修订（作者可采用或给同样具体的等价方案）**：

- 明确PG容器P、固定actor-driver容器T、独立observer容器O、宿主控制器H。T可包含A/B两个受控actor，O独立进程/连接且不在T；H不运行adapter或持有业务actor连接，只管精确exec/stdin及安全事件。
- T/O仅接同一internal network；通过固定PG网络别名解析到P:5432，无host publish，无宿主直连PG。O以只读身份观察，setup由P内固定exec或独立已限定setup进程完成，不把bootstrap秘密给T/O。若选不同拓扑，精确写出同等隔离与可达关系。
- 最窄runtime方案可直接复用已核本地PG16完整image ID作为T/O的容器基础，覆盖entrypoint执行非PG的固定runner/等待进程，不在T/O初始化或启动PostgreSQL；不要求新Go镜像/新构建镜像。将宿主使用本地Go工具链离线编译的固定测试binary，经docker cp复制到本次独占可执行tmpfs，容器内核hash后运行（该binary目录不能用noexec；PGDATA/秘密目录仍可noexec）。固定binary若可CGO_ENABLED=0静态构建则优先该最小方案，须实际检查目标OS/arch及执行兼容；若依赖CGO/动态链接才具体登记缺少的运行库，不泛化为全平台准备前置。不装Go工具链进容器、不挂共享业务目录、不联网补依赖。测试源码无需全量复制，二进制及runner源码/构建命令/hash留档足够追溯；只有确需容器内读取的fixture文件按清单复制。镜像ID、UID、可执行tmpfs、binary/hash/argv及最小运行依赖在runner交付冻结。不存在binary是当前runner绑定槽位，不是另起平台项目的理由。
- 明确join失败时pause/disconnect的是T，不是O；O即使仍运行也只能保留连接/安全诊断，不作终态PASS，直到T停止及backend终态证明后才开始终态哨兵观测。“恢复observer”应区分恢复判定/开始终态查询，而不是暗示O与T一同暂停。

该修订只需几条固定关系，不需要新平台、每actor一套通用容器编排或动态任务API。退作者确认，不由reviewer改稿。

## L2 — P2：固定命令的stdin控制与秘密交接尚未区分，ACK私有事实的传递边界缺可执行约束

**锚：第18、28、36、47、80–81行。** 合同同时使用私有stdin交接密码、控制actor屏障，并要求ACK私有事实只给controller/observer；没有选固定控制通道、事件格式/输出白名单、UID文件布局与什么时候关闭secret stdin。实现可能把秘密/原始错误混入统一捕获，或把PRIVATE_COMMIT_CONFIRMED回灌adapter作为决策输入。单写“不泄露”不足以冻结固定runner输入输出。

**最小修订**：固定窄控制协议，不做任意hook：秘密只在准备期通过独立精确exec/stdin写入按UID隔离的tmpfs passfile，关闭该输入后再启动固定binary；屏障只允许枚举release/cancel等控制，事件只含run/actor/backend PID/阶段/序号和安全字段，stdout/stderr先白名单投影再归档，不记录DSN/秘密文件内容/完整异常。U01/U02底层事件只从测试driver发到控制器私有证据通道，adapter仅收到约定错误；observer独立PG读取而非由该事件替代实际持久oracle。准确路径/argv在runner交付冻结，但通道分离与受众规则应在本合同明确。无需命令ledger、生产proof或通用IPC平台。

## 已认可及无需扩大前置的部分

1. **internal网络可达性方向可行**：P与T/O同网络通过容器别名/容器端口直连，不依赖host published port；候选正确禁止宿主业务actor和第二网络。应以内部PG连接成功加外部/宿主非敏感探针失败取证，单独外网失败可能只是没有工具/DNS，不能冒充deny。探针固定安全目标和方法在执行manifest给出，不需向外部发秘密或联网装工具。
2. **tmpfs保留**：不使用--rm、不设PG内无条件timeout，deadline只QUIESCING，join不明暂停隔离actor而非停止PG；取证/归档完成前不停止PG，宿主重启/停止PG即EVIDENCE_LOST，合理。应保持资源owner具名与10分钟接管，不要求为合成库另造备份平台；不能把保留称持久保存。
3. **creation intent**：fsync意图、精确name/nonce/author/ID、禁止第二create、timeout即未决且不能固定等待后宣布absent，覆盖旧E1迟到边界。执行应同时保证新intent文件及父目录目录项耐久（文件fsync不足以保证新目录项），记录请求终态/最后扫描来源；若daemon终态不可证就保持未关闭，不要求在本单实现全局daemon调度器。排他锁/代次是本次控制器与接管的局部机制即可，禁止把heartbeat过期等于actor停止。
4. **停止及删前哨兵**：先join/终态、再可读PG内比较非目标和旧audit、归档后删T/O/P/network，符合正式QA最终化。失败保留不是生产闭环；取消不等于事务回滚，pause/disconnect不等于终态，合同已经正确区分。
5. **最小权限**：actor非owner/superuser，实际SELECT FOR UPDATE/UPDATE/RETURNING、audit INSERT及所需sequence权限须按准确DDL列齐；observer观察fixture和必要统计，不默认授全局管理角色。P05若统计权限无法最小化，可NOT_RUN，不妨碍P03/P04正式双顺序；终止backend只给环境owner且交叉核PID身份，避免PID复用误杀。
6. **ACK seam**：沿已审QA V2的真实Commit后隐藏确认、U02不发Commit且终止原事务，设计正确；未交付driver源码时该行NOT_RUN，不冒充TCP断链实验，不借cleanup倒改业务结局。L2端口及认证替身资格另签，不为L1加入生产JWT或全生产writer闭包。

## 最小返工及后续层级

请作者只补上述固定拓扑与窄控制通道，明确observer恢复含义；目录fsync/权限/探针作为runner绑定细项明确。独立QA据此核pause/disconnect范围、秘密通道、锁前事件与哨兵顺序。准确修后bytes/hash再交原reviewer定点复核。无需重复health remediation，也不扩大为通用环境controller产品。对本次人工可管理测试，H只需一条固定runner命令及finally、一个私有任务目录内的排他锁/nonce、创建intent和只含安全字段的事件文件；接管owner可由已具名协调/环境实例人工确认接管，heartbeat可作为辅助时间戳而非常驻watchdog。不要实现后台租约服务、通用actor调度、自动恢复或任意命令插件。15分钟/10分钟仅限制本次检查/接管，不需要为无人值守承诺新平台SLA。

离线controller状态/命令替身可在所消费合同和工程准入明确后实施；真实internal deny、pause/disconnect/backend终止、tmpfs及角色权限必须以后对独占资源取证。候选/静态接受/fake PASS均不能替代真实CAS或正式F-U01-03。

## 附：既有环境helper独立QA定点证据核验（不重审健康包）

本次另按协调要求只读 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-dev-env-independent-qa-20261122/`：

|文件|bytes|SHA-256|
|---|---:|---|
|execution.json|1249|9f6aa0d8e15c5dbedbcb20c51775881dc4ee5196065997ee8d8a06702aab1101|
|test_independent_lifecycle.py|4422|a76eed2d51529196d5be13680d83dba9c38cde6efd6e86e8e14014221b8149bd|
|independent.log|1147|77b166e945d6e0c6e21dea9568602ccfc917d30467cc9ed434d943bbc7f862c5|
|author.log|727|fbb2c8bc218324b62231fe7811b6aff1239c77c950382a9db3b8212fac4c4f7b|
|RESULT.txt|2715|f7aac917b218638d1716dfb9ce74ec87fa5e82161480e75f32eb793e23ccfb65|

source_snapshot三个对象大小/hash与execution绑定逐项实算一致，其中lifecycle仍2836 bytes / `8552587e26b3613e8502a60638b4ee7fadcdb93b45e995f2d559bbcd2e01ad31`，不以未知新源码继承PASS。独立测试源确有10个方法（含subtests），断言覆盖精确name/邻居隔离、身份各字段/known ID不符、policy失败仍清理、daemon发现/inspect/stop错误保留、歧义、stop后归属变化禁止rm、移除截止不假absent、known ID改名保留；预期不只是复述作者七项。保留日志分别10/10和7/7、exit0，准备IndentationError exit1如实登记，未改预期隐藏失败。

**证据级结论：ACCEPT_BOUNDED_INDEPENDENT_HELPER_QA_EVIDENCE。** 足以有限接受该准确cleanup helper的独立fake验证记录，不是本review重新执行，也不证明真实Docker filter语义、create异步迟到、完整main/signal、真实隔离或CAS。与新生命周期合同的creation intent/actor拓扑工作不同，不因旧helper通过而免除本报告L1/L2返工。未要求QA重复健康环境或放下优先L0业务。

##实际执行边界

仅Read、wc/sha256sum，未运行代码/测试/真实DB/服务/浏览器；隔离测试0项，PG/Neo4j/Milvus/Go/Python运行态未取证，生产未验收。未读凭据/env、未触碰共享dev、未联网安装、未commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_PG_FIXTURE_LIFECYCLE_REVIEW_20261122.md`，未改被审候选或QA预期。
