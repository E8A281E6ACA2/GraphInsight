# GI-WO-040.01 有界本地实施准入

决定：`AUTHORIZED_BOUNDED_IMPLEMENTATION`，仅本页列举切片；不是完整工单READY、已验收、集成或发布决定。依据用户对对应正式合同修改、逐单准入后实施和隔离测试的明确授权，以及独立准入实例 `a2f71a94e5fdf537a` 对当前版本给出的 `READY_FOR_BOUNDED_IMPLEMENTATION` 建议，总工程师准许开始以下工作。

## 输入与依赖切片消费

- API合同：66,159字节，SHA-256 `2eaef3bf9b88b60a6d825e30da55ce513c919281c316f469ea30bc7f7e4ba335`，仅040身份条款。
- 已有效本地设计交接000002：16,334字节，SHA-256 `5e7911f9e96e5a4360b89e90e91d70fe9a9e7c929ad8632edd4c0f61c336de22`。接受N-010.01消费的C-API S01–S06、N-010.02消费的C-AUTH S07–S08、N-020.01消费的C-DATA S09–S11，仅用于本单离线实现；不宣布producer或父合同全域完成。
- N-030.01离线环境当前决定：9,000字节，SHA-256 `f5b80e9314b8e7ee2b096161070c5701308cf0142253aeebd76f3e2d9fddaabe`，及实例 `a0113712ec101807d` 独立QA、`a7e7f22b3b7e8533c` 非作者审查的有界结论。
- C-CTX040消费决定：13,780字节，SHA-256 `336160db438e2b4d63ac383e6990d1c18593dcd26c059c96423a1db8c8962a09`，及 `a87359654258c7108` QA、`ae15e3290e1e0c757` reviewer的有界结论；不新增DAG边。
- 正式fixture设计源：`2f28b04d2a190633708e33f910ad67aa9348e5a469efc445c8d1ef257ce61e7d`；视图：`554efb54b371659f31ef227221652f8d464cf11656ddeecff2f90d7744351e5e`。原独立QA `af91e0a42b1809d91`、reviewer `abf0f3a331ea4d410` 已按准确版本核销三项发现。完整F-API01-02继续BLOCKED_DECISION / NOT_RUN，不能由本实施子范围代替。

## 执行边界

本地代码候选起点为已检查的 `5291ecd81c22c1c639e126c4aee85dd0a83551aa`。保留主目录全部用户未提交变更、历史refs/worktrees；不得stash/reset/clean或合并旧分支。实现者使用独立checkout/worktree，先核实际base，不在共享目录轮流切分支。本次只允许建立本地隔离工单工作区/分支，不commit/push。

允许：现有040身份路由的已签wire/DTO/null/empty兼容及客户端错误分类、登录/Profile/RBAC已签状态机与请求代际隔离、对应离线测试资产；最小可控signer接缝不改变生产签发语义。实现前先读现状，已满足的合同不无意义重写。

允许无数据库、无实际监听端口、无网络的Go标准库testing/httptest及合成store离线单测；独立临时目录/cache，禁止自动下载依赖。生产store事务/持久层/数据库schema不改；真实PG回滚不由fake证明。前端使用nvm Node22.22.2，可在本地依赖齐备时构建/类型检查；浏览器实际执行须另核资源条件，不自动下载。

未签空白/Unicode边界、未列本人helper wire、storage/me严格事件顺序及audit精确枚举不由开发者猜；仅阻消费该语义的分支。补充严格JSON/全管理路由收紧不静默纳入正式要求。040.02/.03、070配置/CAS、session撤权、DDL/迁移/backfill、真实服务/DB/监听器、共享dev/凭据/模型/外部计费、部署发布均排除。

##交付与审查

实现者提交本地准确差异、输入版本、实际测试命令/exit和未验证边界；不创建提交。另派独立QA与非作者代码reviewer，问题退回作者，变更后按影响重测。任何失败不得改预期绕过。总工程师所写本准入记录另由非作者核验；若发现真实授权或范围缺陷，立即暂停受影响实施。

registry/ledger的历史字段不在本页伪造更新；本页是当前明确子范围工程决定，不是旧全工单状态的隐式改写。无既成测试PASS或生产验收声明；不授权commit/push或部署。
