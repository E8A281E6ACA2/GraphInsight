# GI070 PG fixture固定执行绑定补充非作者复核

2026-11-22；reviewer真实实例 `a89cc828af8aa0212`，补充作者 `a984c685e81ea8ab8`，协调 `graphinsight-0d`。定点核短补充，不重复health/全生命周期审查，不代QA或工程激活。

##准确组合

根绝对目录 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/`。

- 本次完整读取并实算 `GI070_CAS_PG_FIXTURE_EXECUTION_BINDING_SUPPLEMENT_20261122.md`：**6997 bytes**，SHA-256 **`7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b`**，版本GI070-PG-FIXTURE-BINDING-20261122-S1。
- 生命周期V2准确18075 bytes / `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`；V1历史12535 bytes / `6a02ad443a95e18b15766a6f50190330e51e7070325ac01379c255858c6a5089`不修改。
- 本实例V2有限设计接受记录 `GI070_CAS_PG_FIXTURE_LIFECYCLE_V2_REVIEW_20261122.md`7231 bytes / `c0309c0b47c81b844d258385022ef14b5140bfbcb0669689b5428f056dfb3a95`。本补充只收窄此前runner槽位，明确新增observe-stage，不重写产品CAS合同或QA期望。

##结论

**ACCEPT_FIXED_RUNNER_IMPLEMENTATION_INPUT。** 与生命周期V2组合后，足以派发固定H/P/T/O runner及固定binary接口的有界实现；未发现需再开合同轮次的具体阻断性矛盾。无需为了尚未编写的源码行号、UID值、DDL/grant、探针地址而追加无消费者泛化机制。准确实现值须在交付manifest及QA/reviewer复核填实，不能用本次静态接受代替。

这只是实施输入可用性判断，不自行批准实际业务/PG执行，不宣告fixture READY、正式F-U01-03或生产通过。协调方另记实施准入/派单，环境owner不能代造业务ACK wrapper或扩大为通用平台。

##定点核验

1. **阶段observer可执行**：第13–15行新增窄observe-stage，胜者真实Commit ACK后且败者仍锁前停住时，由O独立只读事务核胜者目标/成功audit；属于既定10秒完成观测窗口，不加新上界。通过才release败者，失败abort；observe-final仍限全部actor/事务/未决create终结，解决原V2仅final无法满足P03/P04阶段oracle的问题。O不放行actor、不复位fixture、不从T返回值生成持久事实。
2. **结果及独立证据**：T的adapter_result与actor_done/PRIVATE事件分离，显式outcome、实际安全码、DTO关联字段；成功缺项不能补期望，exit0不等成功。O直接查P返回实际count/字段及独立摘要，异常不择一；audit安全投影另存，摘要不代替所需逐字段事实。L1 code不是伪造HTTP；L2端口仍另签。seq/PID/run/actor对应及白名单限长约束保留，不回灌私有提交事实。
3. **文件与执行权限**：UID/GID仅准入预检读取，不虚构数值；/work exec与秘密noexec分离、0700父目录、binary0555/manifest0444、秘密0600。docker cp root owner可接受的前提是准确postgres用户可读/执行、文件不可写并hash相同；不以root actor补救。/work由postgres拥有意味着其可替换目录项，不是防恶意actor的不可篡改沙箱；当前固定可信binary+复制前后hash范围合理，不额外要求抗宿主/恶意任意命令模型。
4. **镜像与构建最小化**：复用本地PG镜像，CGO0离线固定package/readonly/独立cache、先无连接self-check，不需要新Go镜像或容器内安装。P/T/O的tmpfs/VOLUME覆盖及无业务挂载继承V2，具体create argv在runner交付核验。二进制不存在不构成无限平台前置，而是明确实施产物。
5. **网络不假证**：第23行有内部P:5432成功正对照，外部数值目标与宿主网关无payload，拒把DNS/缺工具/refused/timeout单独当deny。结合真实internal/路由/接口/成员证据，无法可靠判别即EGRESS_UNPROVEN并阻对应真实执行，不默认用固定timeoutPASS。当前不发真实探针，不读取env或模型端点，也不引入网络平台。
6. **责任与绑定**：环境作者只负责H及资源/通道/清理，业务fixture作者另具名负责准确schema/数据/grant、adapter/binary和hook/ACK；QA独立比较结果/权限/10s/30s。真实网络、权限、pause/backend终态及ACK源码必须消费前复核，不由此静态产物假证。

##实现交接注意（不新增合同门）

- 固定事件解码应按当前case/mode核字段：success/error的null/必有规则、round/winner与backend登记、O的实际target/audit安全字段不可由H静默补默认；不输出任意value/description/原错误。U01/U02不得错误要求“adapter success”或公开真实private事实。
- T/O运行时通过本合同已固定枚举op，不接任意SQL/package/path。manifest具体值不代表允许operator临时换命令；更换版本按影响复核。
- 内部探针与self-check可以作为runner资源预检，不能因此自动继续业务：准确业务fixture/hook/权限/QA及资源准入齐备后才运行。join不明保留PG的规则保持，固定binary/控制器实现不能重新引入health --rm或无条件timeout。

##动作与未验边界

Read完整补充、wc/sha256sum，exit0；reviewer未运行测试/构建/网络探针/服务/DB/浏览器，隔离测试执行0项。真实PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收。无凭据/env读取、共享dev、联网安装、commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_PG_FIXTURE_EXECUTION_BINDING_REVIEW_20261122.md`；不改被审补充、V1/V2或QA预期。
