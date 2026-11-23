# GI-WO-070.01 无接线读取观察有界实施准入

决定：`AUTHORIZED_BOUNDED_OFFLINE_READER_IMPLEMENTATION`。依据用户既有对应正式合同修订、逐单就绪后实施及隔离测试授权，仅放行本页reader切片，不是整070 READY、集成或生产批准。本页为总工程师工程决定，须非作者独立核范围后实际派作者；不得自批。

##准确输入与已完成前置

- C-AUTH/C-DATA专项owner `a5a7ba46ca284d4cd`：reader V1 `GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_20261121.md`，16534 bytes / `6809a8342474405412a7fea81b4c6c8e676356d996d72e45f39d743b96045011`；V2 `GI_WO_070_01_OFFLINE_READER_OWNER_DECISION_V2_20261121.md`，13125 bytes / `ba0e104d2b96451f3de7c6a0bd118777e74bf234a8e5a7408f57d31084bdd474`。V2仅替换结果集顺序、生命周期并展开验收，其余V1继承。
- 原独立QA `ae63e2744f3ab6437` 已在V2关闭结果集与生命周期两发现，冻结 `GI_WO_070_01_OFFLINE_READER_QA_MATRIX_20261121.md`，10976 bytes / `bbad840166a7c0c6f342bd0fb445c58ae2bf3e962dfd86269628c5cb2e12cc30`；全部15组及观察层级为验收输入，当前未执行。
- 原非作者reviewer `a9dd2eb602a2ff249` 已对准确V2给限定采用建议，未覆盖或抹去QA原发现。
- C-API承载owner `a4f5357d057df698f` 的候选9009 bytes / `7e464a68b2b496bab82cb18b4b04d2d68c51f2c9a0680472d5b908e64a9b654b` 已由原QA/reviewer分别接受；精确追加5111 bytes / `64a4c2b17cf1ca69a5f80eb844bbd2d647bffb07ffbc2d5c5f63c150bec0221b`已落版，二者又分别实际核after=before+append、前缀不变、唯一锚，静态exit0。
- 当前正式API75901 bytes / `fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df`；原70790 bytes / `c859a84125dcb966da061531aa453adbbb899158652f2d62656bdaaf5729375a`保留。证据 `gi070-reader-api-adoption-evidence-20261121/`。采用与优先级仅限新增reader锚，不改040及纯核心。

##实施输入与最小改动

作者使用独立checkout/worktree，实际源码base核为 `5291ecd81c22c1c639e126c4aee85dd0a83551aa`；另外以准确冻结导出复用已接受纯核心 `config_authz_facts.go`（10492 bytes / `298f6c853d33a43b7625c1fe71c0ca28c08e3fd15645e45c70ed79925bc6bbf3`）及其开发者测试（20651 bytes / `f8388968bbcb5c1bf35e42fbde1104f80206cd3f2c3015e6f9742e6efdb4253b`），来源 `gi070-offline-core-evidence-20261121/`内已核副本。不得用旧base合同替代本页准确文档，不擅改已接受核心。

仅在 `go-backend/internal/adminstore/` 新增最小未导出database/sql reader/session、字段scanner及对应测试。函数接受调用方提供的 `*sql.DB`，本切片仅测试driver创建的DB，不能调用生产Client.New或创建真实DSN/连接。固定read/write，按V1精确S0–S4b SQL/参数/metadata读取；S0后暂停，不解析caller header或创造scope证明。单所有者两段生命周期、原ctx/同Tx、read-only RR BeginTx选项、NextResultSet在显式Close前、错误与清理保留、取消检查点、终态重复调用的零新增SQL边界均按V2实施，不引入通用worker/锁框架。

输出仅IdentityRejected、Unavailable或TentativeReadObservation；Commit nil只记接口ack。不得自置authoritative/visible/physical/nonNullKeys或完整exactBytes证明，不发行proof、可消费引用/token或生产reader入口；观察直接交现有核心应INDETERMINATE。synthetic补证明仅在_test.go内拷贝做合同测试，不能增加生产fillProofFlags接缝。metadata/codec均不证明真实schema、typmod、可见性或服务器提交。

##实际验证与职责

作者测试和原独立QA分别设计。reader全流程必须经过真实database/sql及测试driver，记录SQL、绑定参数、BeginTx选项、Rows/RowsNextResultSet、Commit/Rollback；scanner/helper及本地pgx codec测试分层标注，不冒充全流程。覆盖15组及V2各生命周期/取消/结果集变体，不能改QA预期绕失败；新代码不得继承纯核心或040 PASS。

允许使用本机已存在模块复制到独立cache，`GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off`、`-mod=readonly`、独立buildcache/tmp，禁止下载或修改go.mod/sum。执行前核包init/TestMain副作用，仅选本切片测试；不运行可能触发真实资源的其它用例。作者交实际文件hash、差异、命令exit及失败历史，原QA独立快照验证，原reviewer只读审查，发现退作者修正。

禁止真实PG/DB、网络/监听、凭据/.env、共享dev、外部计费、路由/guard接线、配置读写/CAS/迁移/schema/seed、mode、生产身份/审计、部署发布；不commit/push、清理他人工作或改共享refs。正式070依赖、F-U01-03/F-API01-02、fixture/registry/ledger/receipt/READY保持不变。当前reader实现与测试仍NOT_IMPLEMENTED / NOT_RUN；生产未验收。
