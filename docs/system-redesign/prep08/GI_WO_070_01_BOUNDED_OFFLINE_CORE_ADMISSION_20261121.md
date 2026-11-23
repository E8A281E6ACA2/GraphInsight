# GI-WO-070.01纯分类核心有界实施准入

决定：`AUTHORIZED_BOUNDED_OFFLINE_IMPLEMENTATION`，仅以下内部纯分类切片；不等于正式070.01 READY、完成、集成或生产验收。总工程师依据用户既有对应合同修订、逐单就绪后实施与隔离测试授权作出本决定；本准入记录须由非作者独立核范围，发现问题暂停受影响实施。

## 已实际闭合输入

- 实际C-AUTH/C-DATA专项owner：`a5a7ba46ca284d4cd`。V2 `GI_WO_070_01_OFFLINE_CORE_OWNER_DECISION_V2_20261121.md`：18173 bytes / SHA-256 `f30b2a31abb4fb9d8fa5190d276f69b99688ac7d2cfe14424150a7477d000532`；明确继承前版未替换部分，不沿用前版write目录错误oracle。
- 独立QA：`ae63e2744f3ab6437`，矩阵 `GI_WO_070_01_OFFLINE_CORE_INDEPENDENT_QA_MATRIX_20261121.md`：13029 bytes / `a306187d805a9102c106e9c63052783afcbeac9eb86e23f7db1a69372660ab75`。其已实际接受准确V2的纯分类语义与全部16组矩阵，未执行业务测试。
- 非作者reviewer：`a9dd2eb602a2ff249`，已在准确V2关闭原write目录/S4/S4b oracle及窄采用优先级设计缺陷，未代授准入。保留原CHANGES_REQUIRED与QA漏检历史，不以重新派审绕过。
- 实际C-API专项承载owner：`a4f5357d057df698f`。其准确候选9297 bytes / `7fc4c88ce111e649ff25407eb87a6858031f03a444cccc217d1e9c79fea2c406` §3已分别被上述QA/reviewer限定接受，并实际追加。
- 当前API：70790 bytes / `c859a84125dcb966da061531aa453adbbb899158652f2d62656bdaaf5729375a`。原66159 bytes / `2eaef3bf9b88b60a6d825e30da55ce513c919281c316f469ea30bc7f7e4ba335`逐字节前缀不变，追加4631 bytes / `5fdcb3e5e038e0a3283c76888f810081f6dc1d74d38bdba0634acd1a9f3bf9d3`。原QA/reviewer已实际独立核对候选围栏内字节=append、after=before+append、唯一新锚，均静态exit0；不冒充应用测试。实际证据在 `gi070-api-carrier-adoption-evidence-20261121/`。

## 最小实施范围

从已核本地源码起点 `5291ecd81c22c1c639e126c4aee85dd0a83551aa` 建独立工单worktree/checkout，先核实际base，禁止动用户主目录未提交改动、旧工作区或共享refs；不stash/reset/clean，不commit/push。

仅在 `go-backend/internal/adminstore/` 新增最小未导出纯函数、必要无损facts类型与同包测试，实施V2实际采用的固定config:read/write、U/P/t0/读取上下文、B/R/E/D-S4/S4b原始物理序列、NULL/合法/非法及阶段状态、结构闭包、重复、non-target binding例外、global-only scope与expiry和三值暂定分类。复用现有包，不接通用CheckPermission，不新增通用授权service。

生产proof发行器、受控引用构造器、adapter、RR/COMMIT、真实完整性/可见性证明均不实现；纯函数不产生生产可消费授权。暂定ALLOW/DENY对应pending/failed/unknown/rollback的8个不可消费反例可由测试内合同模型验证，明确不是生产消费门测试。不得为测试制造public complete/committed自证入口。时间用已类型化的有限带时区瞬间/明确非法状态，不能引入未签PG timestamp解析或精度策略。

四项正式direct依赖按V2§3及前版§4逐项有界消费，未消费持久审计、PG加载/证明、配置wire或真实栈的部分不伪造完成，也不机械阻塞纯逻辑。正式订单、全部direct dependencies及required F-U01-03保持不变。

允许独立临时cache下Go标准库离线测试：`GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off`、`-mod=readonly`，先检查包init/TestMain无资源副作用，仅选择本切片测试。禁止下载依赖、DB/网络/实际监听、共享dev、凭据/.env、外部计费。开发者用例与独立QA的16组展开分别设计，作者不得改QA预期绕过失败。

##交付与保留门禁

作者提供准确源码/差异/hash及实际命令exit；原独立QA在独立快照设计执行同包测试，原reviewer只读审查，不修被审产物，发现退作者后按影响复测。新代码不能继承040或设计静态PASS；当前该切片实现/测试仍NOT_IMPLEMENTED / NOT_RUN。

不授权路由/中间件接线、配置读写/CAS/version/迁移/schema/seed、模式snapshot、审计写入、身份实现/撤权、真实PG/Neo4j/Milvus/Go/Python运行服务、浏览器/端口、部署发布。无集成分支或发布决定，不修改fixture/registry/ledger/receipt/正式READY。生产未验收。
