# GI070 网络范围短修订定点QA

2026-11-22；实际独立QA `ae23cf539a777bbe9`，作者 `a984c685e81ea8ab8`。仅静态判据核对，不启动资源。

输入 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_CAS_PG_NETWORK_SCOPE_AMENDMENT_20261122.md`：本轮实算3718 bytes / SHA-256 `fe572520fea6dbdc4a6846ee24ff5821bf83229259db87995a32d5ee3faaaf4f`，与交接一致。绑定生命周期V2第38行与执行绑定S1第23行，只替换物理deny/未知外部host主动探针门，其余生命周期、业务/秘密/权限门不变。

**结论：DESIGN_ACCEPTABLE_FOR_BOUNDED_NETWORK_SCOPE（短修订判据级接受）。** 明确更改安全目标与验证口径，而非将旧UNPROVEN暗改成PASS；未发现阻塞该固定可信binary范围采纳的oracle歧义。实际采纳由协调方登记，源码/真实环境符合性另核，本记录不自发授权运行。

核对要点：

- 信任假设限定源码/hash审查的固定测试binary，不声称敌对任意代码沙箱。业务连接精确gi070-pg:5432/gi070_fixture/actor或observer身份，P内setup只本PG；H不跑adapter。闭包要求实际源码独立核，不接受H自报布尔。
- cleanenv与显式连接配置/无service、默认DSN或fallback，可用源码审查、冻结argv/manifest及受控环境反例形成可验证oracle；不能仅看到显式host就认环境无其他影响。对应passfile不进报告。
- N internal、成员恰P/T/O、单网无publish/host业务挂载加实际接口/IPv4及IPv6路由，检查直连子网与无默认/额外外部路由；manifest数值非直连目标做本地路由匹配、无出站包。具体采集方法/路由表及policy-rule覆盖范围留runner manifest，若实际存在其他接口/路由/策略或证据缺失则失败/UNPROVEN，不能只解析一条主路由默认认为已证明。IPv6禁用须实际证据，不按缺工具推定。
- T/O连接批准PG的健康只读正对照验证连接对象、身份/库/版本，排除DNS/工具失败造成假隔离。正对照本身仅健康与目标正确，不是CAS/ACL/事务证明。
-取消未知host/external主动探针，不新增sink/listener/errno协议，不把旧network-probe connect_failed/unproven当成功。当前冻结runner若仍无条件执行旧probe并抛EGRESS_UNPROVEN，必须按采纳后的准确新源修订/复核，不能修改配置布尔绕过既有门或声称现源码已满足新目标。

残余风险如实保留：`HOST_PATH_UNPROVEN`；非物理全面deny；internal机制不抵抗宿主root/Docker管理员，直连宿主/桥接路径未被全面证明阻断；源码可信性、二进制替换/版本漂移、环境/路由变化会使既有证据失效需按影响重核。可信binary防误连闭包与Docker拓扑证据共同支撑有界范围，不能外推任意程序无法出站或生产网络安全。

只有第1–5项实际证据齐备并经QA/reviewer核后，才可登记 `TRUSTED_FIXED_L1_EGRESS_SCOPE_VERIFIED`；与HOST_PATH_UNPROVEN并列。当前所有实际网络/PG/UID/ACL/事务/ACK仍NOT_RUN或未取证，本静态接受绝非已验证范围状态，不新增required case/其他生产前置。

实际动作：Read与python3 -I标准库长度/hash，exit0；仅新写本QA记录。无Docker/PG/网络请求、listener、浏览器、凭据.env读取、共享dev、安装、commit/push。生产未验收；Go依赖BLOCKED及Python旧版REQUEST_CHANGES不被本修订核销。
