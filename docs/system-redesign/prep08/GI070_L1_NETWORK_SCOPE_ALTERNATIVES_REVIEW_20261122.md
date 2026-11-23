# GI070 L1网络验收最小范围及备选方案审查

2026-11-22；reviewer真实实例 `a89cc828af8aa0212`，probe候选作者 `a901819fbf4349c6a`，协调 `graphinsight-0d`。本页只给独立技术建议及必须显式变更的gate，不代协调方作范围决定、不代QA改预期、不运行网络。

##准确输入

直接只读受隔离worktree候选：
`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-binary-binding-20261122/GI070_CAS_L1_PROBE_CLASSIFICATION_PROPOSAL_20261122.md`

**6435 bytes / SHA-256 `f873ef5b734343690654e50df1a7ee908ed574e5140f7c135b5f6e7aae8ce544`**，本次实算一致。

对照已审生命周期V2第38行（18075 bytes / `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`）、执行绑定S1第23行（6997 bytes / `7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b`）。环境作者“路由+固定可信binary”方案来源是协调方本轮转交消息，未有另一个准确正式文档，故只比较该明确技术方向，不伪造其正式采用hash。

##结论：选路由+固定目标代码闭包；不选host sink/blocked枚举作为本次必要条件

**RECOMMEND_EXPLICIT_BOUNDED_NETWORK_CONTRACT_AMENDMENT。** 推荐最小方案足以支撑当前“可信固定测试代码、独占合成数据、不误连共享dev/外部计费、不出站秘密”的开发安全目标；但**不满足旧V2/S1字面上的host gateway不可达验收**，因此在准确修订、QA及协调工程决定完成前，旧gate仍未通过。不是把原未知改名PASS。

候选errno分类的技术警惕合理：refused/timeout/host-unreachable不证明deny，blocked仅特定syscall结果也不是全面隔离证明。但host sink引入未批准listener/额外地址所有权/线程回收与宿主路径，且常见internal bridge允许部分宿主路径；即使sink成功可达，也未必能满足现gate。对于本次固定可信binary它没有必要消费者，收益不足以扩充实现/资源准入。暂不采用sink、blocked枚举或共享防火墙改动，不因此否定未来确有更强威胁模型时单独采用。

##必须显式替换的准确条款

1. **生命周期V2第38行**“测试容器验证外网/宿主网关预定探针不可达；失败不执行业务”在本次固定L1范围替换为下面正向有限要求，不再要求主动触碰未知host端口或外部地址。
2. **S1第23行**固定external/gateway探针及EGRESS_UNPROVEN阻塞规则在同范围替换；旧结果仍保持原义，不重标历史PASS。Go既有network-probe若保留不得被H业务准入路径调用到任意外部/网关目标；可只运行新的固定PG连通自检或已有受审固定PG路径。若需要新增PG-only子模式，明确版本化极窄argv/协议，不为避免改Go而继续执行被新范围禁止的探针。
3. 同步Python network_preflight无条件EGRESS_UNPROVEN的gate：新gate只在下述目标闭包/拓扑/路由/秘密输入都证实后允许对应业务，不可简单删raise或把unproven当passed。H/P/T/O、角色、ACK、10s/30s、join/保留规则不变。

这是建议变更文本范围，原作者应出短准确amendment供QA/reviewer核及协调决定；本报告不直接修改已冻结合同。

##新有限gate必须保留的具体证明

###代码/输入目标闭包（主要防线）

- 固定hash的T/O binary与H controller源码/构建来源/argv已审，无任意command/SQL/target插件；业务数据库连接仅gi070-pg:5432、准确库与临时角色，禁默认env/service/DSN/fallback。PG连接解析必须实际解析到本任务P，核内部alias唯一、实际IP/network ID，避免仅同字符串便声称没有误连。
- 无外部模型/计费/HTTP客户端业务调用、网络安装；runtime秘密只有本合成fixture随机passfile，进入固定PG协议，不输出到stdout/日志/探针。H虽有宿主网络，不能作为业务actor或接收任意连接目标；Docker仅固定本地socket、精确本次资源操作。
- 每次代码/manifest/镜像/网络变化按影响重新核闭包；不把源hash或“可信”文字当防恶意代码沙箱。固定binary真实运行依然须独立QA/source review，不靠作者自报无外连。

###独占拓扑及有限路由证据（辅助防线）

- internal N及精确P/T/O成员、各仅N、无publish/host mode/第二网络、无业务host挂载；检查network ID/alias/IP及容器接口，不能只看create命令。
- T/O各自IPv4/IPv6实际路由、接口、相关policy routing/默认表信息及未覆盖项。只在可证明的地址族/表/预登记非直连目的范围声明无匹配路由；仅proc主表缺默认路由不证明所有policy routing、host路径或所有地址族隔离。若无法完全读取路由策略，不扩结论；固定目标代码闭包仍是本方案主要安全依据。
- 唯一主动连接正对照为批准P:5432，检查connect成功及绑定目标确为本次P，不发送秘密探针到外部/宿主未知服务。拒绝把缺工具/DNS错/refused/timeout当网络deny。

##允许的结论与残余风险

可登记“固定可信L1测试的连接目标/秘密使用受限，任务拓扑已核；指定非直连目标的已观察路由条件符合预期”。不得写“全面出站物理隔离”“host绝对不可达”或“敌对代码被沙箱阻断”。明确 **HOST_PATH_UNPROVEN / ADVERSARIAL_EGRESS_NOT_PROVEN**，旧external/gateway探针没有运行的部分NOT_RUN，不把该未知变成网络隔离PASS。

残余风险包括宿主root/Docker管理员、宿主直连服务/网关、DNS基础设施、路由/镜像/代码漂移、依赖或binary被替换。可通过准确源码/binary/hash、私有资源/秘密/无任意命令、限定生命周期降低本次风险；不新增host防火墙、不改共享网络或宣称消除全部风险。

如果协调方实际要求仍是未知/敌对代码也必须无法接触任意host，当前两方案都不能直接保证；需另行明确威胁模型和最小独占网络机制/授权，不能本review自己将当前可信固定L1升级或暗降。就已说明的本次开发安全目标，推荐明确采用上述有限修订，不选择新增host sink。

##实施与动作

原Go/Python冻结V2不改，现有缺陷修订与独立QA继续；网络增量只有准确短amendment/QA/reviewer及协调决定后才激活，不借本建议直接运行真实资源。本次Read候选及wc/sha256sum exit0，无测试/编译/探针/SQL/Docker/服务/浏览器动作。reviewer隔离执行0项，真实PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收；无凭据/env、共享dev、联网安装、commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_NETWORK_SCOPE_ALTERNATIVES_REVIEW_20261122.md`，未改任何被审稿或QA预期。
