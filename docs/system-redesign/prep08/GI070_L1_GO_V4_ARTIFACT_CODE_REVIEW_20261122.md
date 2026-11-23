# GI070 GoV4同body文件seam非作者复核

2026-11-22；reviewer `a89cc828af8aa0212`，作者 `a901819fbf4349c6a`。只读不建宿主/work，不运行binary/DB。

源码根 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/go-backend/internal/adminstore/`。

|文件|bytes|SHA-256|
|---|---:|---|
|gi070_fixture_command_test.go|13737|97fc646959ed9bcd939fe710518b02b096a8b0f4ca574f9b1a4a48cf94da375b|
|gi070_fixture_pgcheck_test.go|6184|62590345798bb9a3d5a62f28d8a93f01f532071fe0109c144b152b2b5624d63c|
|gi070_fixture_files_test.go|2137|4716de87f32c5e57a1ef3555242b5805c2c47a64685cb374c8d1546f90b67340|
|gi070_fixture_files_offline_test.go|4357|ef6ddf31d1f278581d35f7eb290fac55c15857cb931cdf5c26c652aa66413633|

归档worktree内 `docs/system-redesign/prep08/gi070-cas-l1-binary-source-v4-20261122/manifest.json`SHA `5582b3769e92e53900e4578324e3f9a45b18d113c3284d59aff676bd6a3a9bc5`，本次26/26对象大小/hash匹配。

**结论：STATIC_ACCEPT_BOUNDED_V4_ARTIFACT_DELTA，独立QA待结果。** 未发现必须退作者的新增阻断；不从作者173含父PASS或此前V3局部PASS继承新源接受，不准真实执行。

- 固定gi070PGCheck wrapper只注入`/work/gi070-pg-check.json`真实store，WithStore与wrapper共用同一PG只读identity/Commit→store→connected body，不新增CLI路径选项/任意store接口。CLI真实入口仍固定，不因测试seam绕PG目标白名单。
- 文件helper从command拆到test-only同包文件，无产品源变化；snapshot先删准确旧artifact/.new，0600 O_EXCL写新temp，检查short write、Sync、Close，rename后才成功；失败清理temp，清理失败安全分类，不伪connected。append路径也检查short write但不删除旧日志，正确保留历史。
- PG identity/Commit失败在store前返回、零connected；store错误零connected。stdout短写返回错误，H须消费命令exit0及完整帧后才读artifact，即使artifact已成功生成也不能因输出错而通关。只读身份事务已经Commit的事实不被后续文件失败倒改，亦不是CAS提交证明。
- 删除旧artifact在store阶段；若查询/Commit先失败，旧artifact可能仍在，但此前review已明确可信固定binary模型下H不读失败命令artifact即可，不要求为安全额外pre-remove。不能据旧artifact存在单独判失败或放宽H gate。
- 作者fake检查CommitACK→create/write/sync/close/rename→connected及create/write/short/sync/close/rename故障、真实tempdir0600、append短写，有针对性；独立QA仍需重建断言及T/O两个身份/错误序列，不直接复跑作者数字当独立覆盖。

范围：固定可信binary/私有tmpfs内准确文件，不抗恶意同UID替换/symlink攻击或宿主root；真实UID、镜像、PG/schema/ACL/路由/最终化尚未取证。实际H命令非零/timeout不得读artifact，run/role/server_addr归属核验必须保持。V6准入snapshot/source/build未修问题不由此delta核销。

另本轮先完成V6独立FAIL确认，报告 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V6_QA_FAILURE_CONFIRMATION_20261122.md`；返回引用可变测试仅证明边界，不夸称真实psql竞态执行。

本次Read源码、python3 -I摘要/归档，exit0；reviewer测试0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实栈未取证、生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_GO_V4_ARTIFACT_CODE_REVIEW_20261122.md`，未改被审源/QA预期。
