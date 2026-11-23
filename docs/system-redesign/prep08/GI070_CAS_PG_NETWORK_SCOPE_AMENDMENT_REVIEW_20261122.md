# GI070 固定L1网络范围A1非作者定点复核

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`，协调 `graphinsight-0d`。只读，不改QA预期，不运行网络/容器。

准确输入 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_PG_NETWORK_SCOPE_AMENDMENT_20261122.md`：**3718 bytes / SHA-256 `fe572520fea6dbdc4a6846ee24ff5821bf83229259db87995a32d5ee3faaaf4f`**，完整Read及wc/sha256sum实算exit0。

##结论

**ACCEPT_BOUNDED_NETWORK_AMENDMENT_AS_IMPLEMENTATION_INPUT。** 内容忠实响应本实例网络备选审查的最小方案；明确替换旧gate，不暗把未知当deny。须原QA接受及协调方明确采纳才生效，本review不代采纳/实际网络或PG正对照验收。

- 精确引用生命周期V2第38行18075 bytes / `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`与S1第23行6997 bytes / `7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b`，只替换该L1网络准入段，原件保留，其他gate不变。
- 威胁模型仅可信固定binary/合成fixture的误连和秘密出站防护；不对敌对任意代码、宿主root/管理员作隔离承诺。固定目标/身份、清洁环境、禁fallback与无外部业务代码路径需真实源码/binary/manifest核验，不采H布尔自证。
- H核精确P/T/O及单internal网络、无publish/host业务挂载、实际IPv4/IPv6路由/接口与预登记非直连数值目标纯本地匹配；无证据则UNPROVEN，不造默认。T/O正向对照实际连接批准PG并做最小只读查询，不能仅配置检查算通过。
- 明确取消未知外部/宿主主动探针，不增sink/listener/errno协议，不把冻结Go probe的unproven/connect_failed作为deny成功。新TRUSTED_FIXED_L1_EGRESS_SCOPE_VERIFIED状态与HOST_PATH_UNPROVEN、非全面物理deny并存；不是CAS PASS或production proof。

##实施时必须保持的有限解释（非新增合同轮次）

1. `gi070-pg`实际解析/连接IP必须对应本任务P的准确N端点及唯一alias，不仅比较字符串；PG正向对照结果应绑定本次P/库/角色。DNS行为不外推成全面出站隔绝，也不把embedded DNS当白名单外业务调用。
2. 路由读取不得仅用proc主表缺default就声称所有policy routing均已查。实现应固定实际可读取表/接口/地址族与未覆盖项；在足以验证本次有限无额外路由门之前保持UNPROVEN。路由目标仅本地匹配不发包，不为填目标新增未知服务探针。
3. H实际执行入口必须删去/绕过旧external/gateway network-probe调用，而不是只改变其输出解释。新PG正对照可由固定专用路径实现，准确源码/argv留交付manifest；不能偷偷运行旧探针后说没有访问外部。
4. 实际增加route/network/连接目标、binary或配置变化按影响复核；本有限接受不批准真实资源执行，也不使Python/Go既有待修问题自动核销。

无需新Go镜像、host防火墙或共享网络策略；该修订不扩大为网络平台。剩余宿主路径、管理员、依赖/代码漂移风险明确存在，不能在执行报告省略HOST_PATH_UNPROVEN。

本次review执行测试0项，未构建/运行代码、SQL、网络、Docker、服务或浏览器；PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收。无凭据/env读取、共享dev、联网安装、commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_PG_NETWORK_SCOPE_AMENDMENT_REVIEW_20261122.md`，未改被审稿或源码。
