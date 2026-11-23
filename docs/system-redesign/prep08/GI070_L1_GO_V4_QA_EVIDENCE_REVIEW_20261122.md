# GI070 GoV4同body文件独立QA证据复核

2026-11-22；reviewer `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`。只读不重跑。

准确根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-go-v4-independent-qa-20261122/`。manifest **10601 bytes / SHA-256 `f8c6582f1cb34d4bd3e1a4dbe3f9fd2ce42e1731e3049df94bae826a2096a300`**，本次65/65登记对象bytes/hash实算匹配。对应冻结command `97fc646959ed9bcd939fe710518b02b096a8b0f4ca574f9b1a4a48cf94da375b`、pgcheck `62590345798bb9a3d5a62f28d8a93f01f532071fe0109c144b152b2b5624d63c`及files实现 `4716de87f32c5e57a1ef3555242b5805c2c47a64685cb374c8d1546f90b67340`，不继承给后续版本。

**结论：ACCEPT_BOUNDED_GO_V4_SAME_BODY_QA_EVIDENCE。** 原先真实执行前所需artifact交互补证在离线同body及H失败门范围已足，建议接受该准确测试层离线交付；不等公开/work实际成功、PG真机或完整联合suite验收。

- 本review解析最终日志：独立52含父PASS/43叶、零FAIL；普通组合225含父/203叶、零FAIL；execution/RESULT记exit0。203已包含独立43，不叠加。早轮42/202不与final累计。
- 完整读独立文件fault源，实际WithStore body核Commit1后才remove/create/write/Sync/Close/rename/connected；open/write/short/sync/close/rename失败无connected、旧file/temp失效；stdout短/error返回错误，不将已有artifact当命令成功。Commit错不store不输出。真实t.TempDir核0600及替换/临时文件消失，不在宿主建立/work。
- 对O身份成功及十字段等补证按最终完整清单记录，公开wrapper仍静态绑定固定/work closure，动态同body与公开路径实测严格区分。没有要求增CLI任意store/path或修改产品代码。
- H test使用冻结V6 runner SHA `4d27d5f1b3cd3839e08e5c06166a659d2da0a2acd099e5b09dd0871a6deed960`，注入非零/timeout后read_private_json0，1方法两子场景实际OK。只证明失败命令不消费旧artifact，不覆盖V6准入/source/TOCTOU实际FAIL；不能跨版本将该局部PASS写成V8执行入口已验。

在可信固定binary模型下，这已满足“Commit及artifact成功后才connected、H只有本次命令成功才读”的可隔离证据要求，无需强加敌对binary/任意host隔离或额外pre-remove协议。实际获准执行前仍需镜像/UID/path/ELF、PG身份与server_addr归属、ACL/route/事务和最终化实证；当前真正schema/PG锁/ACK/CAS及F-U01-03未通过。

另协调方新转UID70/GID70元数据预检仅属镜像身份来源，待V8实际组合审查定点核原证据，本报告未读取或擅称已复核其清场，更不称CAS真机取证。

本次Read断言/RESULT/H失败源，python3 -I核65对象与计数，exit0；reviewer测试0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实栈未取证、生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_V4_QA_EVIDENCE_REVIEW_20261122.md`。
