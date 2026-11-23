# GI070 CAS PG fixture 单次会话生命周期合同候选

版本：GI070-CAS-PG-FIXTURE-LIFECYCLE-20261122-CANDIDATE1。
作者实例：`a984c685e81ea8ab8`。状态：`CANDIDATE / NOT_IMPLEMENTED / NOT_RUN / INDEPENDENT_REVIEW_PENDING`。本文不授予实施或业务测试准入，作者不自批。不修改既有 health runner。

##1. 来源、适用边界与准入

来源均为 `docs/system-redesign/prep08/`：

- `AUTHORIZATION_AND_DISPATCH.md` 的2026-11-22开发隔离授权节：新建独占可丢弃资源，不使用共享dev/凭据，不发布、不commit/push、不联网安装。
- `GI070_SINGLE_KEY_CAS_EXECUTION_QA_PLAN_V2_20261122.md`：§2准确runner绑定、§3超时及最终化、§4独立observer、§5 U01/U02私有ACK seam。
- `GI_WO_070_01_SINGLE_KEY_CAS_VERTICAL_CONTRACT_V2_20261122.md`：仅经独立签收的准确组合版本可成为实际业务执行输入；本文不能替代产品合同。
- `GI070_CAS_DEV_ENV_INDEPENDENT_REVIEW_20261122.md` 的E1–E3：创建响应丢失恢复、归属与policy验收分离、源码可取回。
- `gi070-cas-dev-env-20261122/revision-v2/`：仅复用已记录资源限制及健康经验；bridge不证明出站隔离，health退出清理策略不适用于本fixture。

仅设计一个固定GI070测试命令的单次会话runner。L1目标是合成真实PG直调adapter；不启动应用、浏览器、Neo4j、Milvus或模型，不实现通用任务平台。L2实际HTTP/PORT资格另签。临时fixture身份不是产品JWT/RBAC验证，不得关闭生产认证或设置生产proof来获得PASS。

启动前manifest必须填入：已签合同/QA计划版本与hash、实现head/base/测试SHA与组合源码hash、固定命令的绝对路径/argv/hash、fixture DDL/数据hash、driver/hook路径行号/hash、本合同批准版本、runner源码快照hash、环境owner及执行QA/接管owner实际实例ID、资源名称/nonce/标签、会话和保留期限。任一消费seam缺绑定的用例BLOCKED_RUNNER_BINDING。不得现场修改等待时间、自动重跑或随意替换命令。作者、QA、reviewer不同实例。

##2. 最小资源机制与秘密

###2.1 容器与网络

使用现有完整image ID，`--pull=never`；本候选首选PG16镜像 `sha256:81e77a4833487b8132fe4b00bedd39dc3f74b8641e387f19312a48f7de218c2e`，启动前重新核本地ID、入口及PGDATA。不拉镜像或安装依赖。

PG单独容器：非root postgres、非privileged、只读rootfs、cap-drop ALL、no-new-privileges、1CPU、768MiB memory且memory-swap相等、96 PID；PGDATA挂载点 `/var/lib/postgresql/data` 为512MiB tmpfs，实际PGDATA子目录 `/var/lib/postgresql/data/pgdata`；socket/tmp分别8MiB/16MiB tmpfs，shm16MiB；local日志1MiB×2。实际检查写入manifest。不使用host业务挂载、host PID/network、Docker socket容器挂载、named volume、`--rm`或容器内无条件timeout。无自动restart。

新建唯一随机名 **Docker internal bridge network**，完整network ID及run/author标签入账。PG不publish端口，只接该网络。actor/observer固定测试进程运行于同任务新容器、只接该internal network，不得加入默认bridge或第二网络；测试运行器镜像须是本地已准入且含固定命令及依赖的准确ID，当前不存在则该执行BLOCKED，不安装补齐。控制器仅用精确容器ID的exec/私有stdin控制，宿主不开放PG listener。测试源码只允许经清单hash核验后复制进独占容器tmpfs，不挂共享工作区；复制及运行前后摘要留证。

internal network是所选无外部路由机制，不宣称抵御宿主root/Docker管理员或所有宿主路径。实际准入须核internal=true、准确成员、无published ports/额外网卡，并在测试容器验证外网/宿主网关预定探针不可达；仅离线配置检查不证明实际出站deny。不向外网发送业务或秘密，探针只用预定无敏感目标。失败则不执行业务，按最终化处理。控制器/宿主仍有宿主网络，禁止其运行业务actor或外部调用。

###2.2 身份与秘密交接

仅用随机临时bootstrap/setup、actor、observer登录；不读取env/默认DSN/pgpass。bootstrap仅由环境owner持有，在该新库安装批准fixture并授予明确权限，setup不执行actor逻辑。actor非superuser/owner、无CREATEDB/CREATEROLE/BYPASSRLS，只获得合同要求表列上的精确权限。observer仅fixture与指定pg_catalog/统计视图所需SELECT，不能业务写。终止backend权限只由环境owner持有；PID与run/application_name/连接身份交叉核验，不授给actor。若adapter实际权限要求与此不符，先修订合同，不能临时升权。

随机秘密经控制器私有stdin写入对应容器tmpfs的0600文件，目录0700，按UID隔离；不同身份不共用passfile。容器内设置最小清洁环境、显式目标/库/用户、psql -X、受控PGPASSFILE，禁止默认service/fallback。秘密不进argv、Docker Config.Env、标签、报告、连接字符串或日志；归档仅角色与脱敏连接属性。控制器短时内存/子进程环境不抵抗宿主管理员读取。observer和actor不能读取setup秘密。退出后清理每个准确秘密路径，容器删除销毁tmpfs；隔离保留期间秘密继续受权限控制，不声称已销毁。

##3. 状态、时间与事件

状态固定：`INTENT_DURABLE -> CREATED -> HEALTHY -> FIXTURE_READY -> RUNNING -> QUIESCING -> ACTORS_STOPPED -> OBSERVED -> ARCHIVED -> CLEANED`。
异常终态为 `QUARANTINED_RETAINED` 或 `RESOURCE_UNCERTAIN_RETAINED`，均非PASS。

执行前固化会话deadline；候选值为会话最长15分钟、隔离保留首个接管确认期限10分钟（均为测试资源管理值，非产品SLA，批准前可审订）。到deadline只触发QUIESCING，**不自动停止PG或删库**。

按QA计划V2固定：双arrival每轮10秒，放行actor完成/COMMIT观测10秒；取消后每actor join10秒，总join30秒。连接局部lock_timeout/statement_timeout必须小于actor完成10秒且执行前具体绑定，不能现场调大或改共享PG。任一超时abort且不自动重跑，结果分类依实际COMMIT_ATTEMPT，不一律UNKNOWN。

U01/U02只在已审测试driver/Tx.Commit包装实现。私有底层Commit成功或Rollback/事务终止事件仅给测试控制器与独立observer，不进adapter/HTTP错误或业务proof。U01是真实PG提交后受控隐藏ACK，不声称网络断链；U02必须有不发COMMIT和原事务终止证据，旧值观察不足。清理不能倒改Commit结局。未有准确seam则对应行NOT_RUN。

##4. 创建响应丢失、迟到创建与异常接管

创建任何network/container前，以0700任务目录、0600日志持久记录并fsync intent：类型、随机唯一名、nonce、author、批准image、预定关系、创建顺序及完整请求摘要。创建命令必须唯一且无并行重试。成功取得完整ID后先归属核验再写receipt。开始业务前必须无未决create。

客户端timeout/信号/输出丢失不代表daemon未创建。按精确name查询，核nonce/author；取回完整ID。归属只依准确name、完整ID（已知时必须一致）、nonce及author，不依image/CPU合格；policy失败仍可清理本任务资源。标签/ID不一致绝不停止。只用本intent名称，不按公共前缀或全局prune。

**迟到创建的选择**：超时intent永不自动宣告ABSENT/CLEANED，也不发第二create。持久进入RESOURCE_UNCERTAIN_RETAINED，由接管owner使用原精确intent持续核对。即使一时查无资源也不能证明未来无迟到；需要创建请求已确定终止/daemon状态经授权确认且最终精确扫描完成，才能关闭intent。daemon恢复或迟到对象出现，核归属后沿最终化处理；不能仅等待固定秒数后当作安全。无法取得确定证据就保留未关闭记录，不伪造清场。

控制器正常退出/异常和信号均走finally最终化，但不假设SIGKILL可捕获。独立接管owner执行前具名确认能读取无秘密intent和使用本地Docker；控制器每5秒更新无秘密heartbeat。接管只在确认旧控制器停止/被隔离后获得唯一处置权（同私有目录排他锁及owner代次），不得双控制器并行操作。heartbeat陈旧本身不是actor已停证明。无法证明独占接管则仅报警保留，不删。

##5.失败、隔离、恢复与最终清理

正常及abort统一顺序：

1. 停止生产者，使测试epoch失效，禁止新的actor；取消调用并按10s/30s join。
2. 确认所有具名actor进程停止及本任务backend/事务终态。可由owner对准确actor容器执行停止、对核准backend终止，记录命令与结果；不得靠删除PG逼出join成功。
3. **join失败/终态不明**：先pause全部本任务actor容器，核State.Paused及准确ID，再断开其internal network连接并核成员。PG与独立observer容器继续运行；不停止PG、不删容器、不复用fixture。无法pause或断网则标隔离未证，保留整个资源及未知事务边界，接管owner处理，不能报已隔离。暂停/断网不等于事务终态，不能进入OBSERVED/PASS。
4. 恢复处置只能由唯一owner先确保actor不可能再执行（停止准确容器并核进程/连接），必要时准确终止其backend；确认无未决创建和actor后，才恢复独立observer。不得重新放行旧epoch或继续原业务case，不自动重跑。
5. 在PG仍存活可读时比较非目标S、旧audit哨兵及新增对象，归档实际SQL/摘要、事件来源、事务结局及未验证项。哨兵比较失败/不可读仍归档失败原因且不PASS，不改expected。observer结束、join及秘密处理均留证。
6. 完成证据清单、源码/fixture/hash/commands/exit与最终化状态后，才能删除。本候选保守规则：未完成必需取证不自动销毁库，进入保留待决；破坏性放弃未取证库需协调方另行明确决定并记录数据损失。
7.先停止/删除actor及observer准确容器，再停止PG（此刻tmpfs将丢失，必须在证据完成之后），删除PG容器，最后核internal network仅本任务且无成员后按完整ID删除。各步重核name/nonce/author/完整ID；即使资源policy不合格也不阻止归属充分的清理。确认每个ID不存在、私有秘密路径消失，记录cleanup exit与未关闭intent。

保留不是无人管理常驻：由manifest中的接管owner持续负责，每10分钟登记存活/资源限额/未决项与下一期限。超时没有接管确认时停止新任务并向协调方报告准确资源，不自动删除未取证库。tmpfs不能跨PG停止、容器重建或宿主重启保存；此情况下报告EVIDENCE_LOST/未验收，绝不从丢失数据补造哨兵结果。无需为本单引入备份平台或持久卷。

##6. 最小离线验收与真实证据边界

可用fake Docker/进程/时钟/PG transport独立验证：

- 每类create前intent落盘，响应丢失/timeout/赋值前signal后精确恢复；迟到create保持未决，禁止自动重试及假清场。
- image/资源policy失败仍按归属清理；标签/ID/name不符绝不stop/rm；daemon失败保留定位证据。
- 状态与顺序：未join禁止observer终态判定与PG停止；observer/归档失败禁止自动删除；pause/disconnect失败不称隔离；actor未停不报ACTORS_STOPPED。
-10s/30s边界与COMMIT分类，ACK私有事件不可泄漏给adapter；owner锁/代次防双接管；heartbeat过期不直接删除；每run源码先快照hash。
- 故障含控制器在每个状态退出、创建迟到、清理失败、秘密交接失败、证据写入失败；仅固定命令，无任意hook。

离线替身不证明真实网络deny、Docker pause/backend终止、PG物理事务、权限闭包或tmpfs行为；这些须在经审runner及fixture准入后对本任务资源做最小真实取证，并分别登记命令/exit、实际版本和未覆盖项。不得因本候选文档或fake PASS宣称CAS/F-U01-03/生产通过。

##7. 当前事实与交接

本交付只写合同候选，未编码控制器、修改health runner、启动资源、创建schema或执行业务oracle。无共享dev、凭据env、外部计费、部署发布、commit/push。候选机制及15分钟/10分钟管理值均待非作者QA/reviewer检查，尤其迟到create终结证据、独占接管、真实internal网络可达性和actor终止取证。审查未签收前不得用本文件宣布工单READY或实施已获准。
