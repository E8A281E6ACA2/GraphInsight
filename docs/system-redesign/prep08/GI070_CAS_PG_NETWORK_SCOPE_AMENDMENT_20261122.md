# GI070 固定L1 runner网络范围短修订候选

版本 `GI070-NETWORK-SCOPE-20261122-A1`；作者实例 `a984c685e81ea8ab8`；状态 `CANDIDATE / NONAUTHOR_QA_REVIEW_PENDING / NOT_ADOPTED / NOT_RUN`。

本增量仅在原QA/reviewer核准确版本且协调方明确工程采纳后生效。准确消费生命周期V2（18075 bytes / SHA-256 `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`）第38行，以及执行绑定S1（6997 bytes / SHA-256 `7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b`）第23行：**仅将这两处要求外部/宿主探针证明物理出站deny、未证即阻塞本L1的网络准入段替换为下文；其他权限、协议、秘密、生命周期、合同及业务准入门不变。** 原文件保留，不将旧语义与本修订并用。

## 唯一替代判据

本次安全目标限定为：经源码/hash审查的**可信固定测试binary**在独占L1合成fixture中防止误连与秘密向非批准业务连接出站；不是敌对任意代码沙箱，也不证明所有宿主路径不可达或物理全面deny，不抵抗宿主root/Docker管理员。

1. T/O的业务连接白名单固定为 `gi070-pg:5432`、库 `gi070_fixture`、T身份 `gi070_actor` / O身份 `gi070_observer`，仅使用本任务临时随机秘密。P内setup只连本容器专用PG。H不运行adapter/持有actor业务连接，不读取共享凭据。binary准确源码及manifest绑定，不能以同名命令代替已审hash。
2. T/O最小清洁环境、显式主机/端口/库/身份/SSL与连接配置，禁默认DSN、service、环境host/passfile/fallback；秘密仅对应私有passfile，未批准地址/模型/外部服务代码路径不得存在于固定执行入口。该闭包须按实际binary来源独立核，不由H布尔自报。
3. H核准确本任务N为internal；成员恰为P/T/O；三个容器均仅N、无第二接口/额外网络/host模式、无published端口/无宿主业务挂载。H读取T/O各自实际IPv4与IPv6路由及接口安全投影，核与N子网一致、无默认/额外外部路由；对manifest中经核为非直连的数值目标地址进行纯本地路由匹配，必须无匹配路由。IPv6启用时同样核其非直连目标和路由，不能仅核IPv4就忽略IPv6；IPv6确禁用时留实际禁用/路由证据。没有可核目标/路由/接口证据则本门UNPROVEN，不补默认值。
4. 正向对照由T/O实际连接P的批准PG地址并完成最小健康只读查询，记录实际连接目标、身份/库和PG版本；不能以DNS失败、缺工具或配置internal=true替代。路由分析不向数值目标发包，也不访问未知共享dev。
5. **取消本次L1对未知外部/宿主端点的主动探针，不新增H sink/listener或Go errno协议。** 不消费冻结Go network-probe的`unproven/connect_failed`作为deny成功。上述拓扑、路由、白名单及正向对照全部有实际证据并经QA/reviewer核后，仅可登记 `TRUSTED_FIXED_L1_EGRESS_SCOPE_VERIFIED`。同时必须显式保留 `HOST_PATH_UNPROVEN` 与“非物理全面deny”的边界；该状态不是CAS PASS/生产proof。

若实际代码/配置需要白名单外连接、存在额外路由/网络，或正向对照/身份不符，本门失败并按原生命周期最终化/保留，不扩大范围。真实PG、UID、ACL、事务/ACK、哨兵与业务准入仍分别取证。本文不授权实际启动资源或运行未准业务。

##交付事实

仅新增本短修订；未改V1/V2/S1或runner冻结源，未新增网络请求/listener/容器/PG，未读凭据env、未触共享dev、无外部计费/commit/push。作者不自批；当前新判据不能自动PASS，待原QA/reviewer及协调方决定。
