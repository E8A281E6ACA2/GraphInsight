# GI070 单键CAS L0：有界离线实施准入

决定：`AUTHORIZED_BOUNDED_L0_IMPLEMENTATION`。协调方 `graphinsight-0d`依据当前用户条件式实施授权作有界激活：原reviewer已接受本页范围（4676 bytes / SHA256 `89ac7b9a3db38a83245fec20cbe9a05cd9bf4166997d01904c58c99d696052fb`），原QA与reviewer分别实际接受准确正式承载追加。开发者仅可实施以下L0边界，不继承任何测试PASS。对应正式GI-WO-070.01的一张有界实现切片，不改变整单HOLD/required fixture状态。

##准确输入与已完成证据

- 基线HEAD `5291ecd81c22c1c639e126c4aee85dd0a83551aa`；原工作区改动保留。
- V120701 bytes / `b2d4108f47eed473c0befd0a9fd08a091c4e4910e850d0433d7f2fe91b9aef2b`；V234118 bytes / `847910bba68875a6ad30d62eabaac73cd22a6ffc852aba7158d0efd77c39cb79`。采用V2明确替换优先，其余继承V1。
- 专项owner `afb7a73e169c886dc`有限采用，登记 `GI070_SINGLE_KEY_CAS_OWNER_ADOPTION_CAPTURE_20261122.md`；原owner已核忠实性，不伪造生产proof。
- 独立QA `ae23cf539a777bbe9`：`GI070_SINGLE_KEY_CAS_V2_QA_20261122.md`9279 bytes / `b8ca05a026d229254c4589598decd2189d8b829186ae6bcbd74a1126f1dd804d`，设计级接受、Q1-Q3设计核销，非运行PASS。
- 原非作者reviewer `a89cc828af8aa0212`：`GI070_SINGLE_KEY_CAS_V2_REVIEW_20261122.md`11214 bytes / `5d6d0e7609d1728f41c0f510cc8074a8c58de50b3f467a602f172b6c3b9eecb0`，R1-R3设计核销，离线/合成PG输入有限接受。
- 执行设计V214549 bytes / `2c05f1dca0196c0353325fda576a874c6cae4d43a7bcd271783e4bb2c33bbd3b`，与其绑定DRAFT1共同使用。
- 正式API已窄追加至82781 bytes / `0824fc5626f7c14409840fa293c74c28ebd54805f6eac41f2656b69409b904ab`；旧75901前缀仍 `fd0562e327d6482b0b9f02e292aef2b01ca2237b24923cb8925e858e495172df`，追加6880 bytes / `5c3babc5a232548e286f8ed47708479fb31d68a79de20ee37aba4a544e0e4b1b`，协调方实算前缀/大小/hash断言exit0。原reviewer `ACCEPT_BOUNDED_CARRIER_APPEND`及原QA同结论已实际返回，分别见FORMAL_CARRIER_REVIEW与FORMAL_CARRIER_QA记录；本页据此和非作者范围接受由协调方激活。开发实际实例 `a901819fbf4349c6a`已派隔离worktree，须先核base再改，接口交原QA独立执行；非作者reviewer仍为 `a89cc828af8aa0212`。

##实施最小边界

新开发实例在独立checkout/worktree核base后工作；不改主目录未提交业务文件、不复用或清理旧作者工作区、不commit/push、不改共享refs。开发实例须在激活及派发后登记真实ID。

L0只实施以下实际消费者所需部分，避免再拆无消费者proof函数：
1. 在现有Go配置包内实现该单键raw行分类、白名单DTO、版本/四值/flags验证；为后续现有handler消费提供窄接口，严格JSON与Content-Type解析可在现有httpserver包内新增目标专用函数及离线测试，不改变实际路由挂载。
2. 同现有adminstore复用database/sql事务的**未接线CAS adapter**：显式可信合成actor/trace输入，READ COMMITTED、锁前测试hook仅测试层、FOR UPDATE、无upsert、条件UPDATE/RETURNING、同tx audit并检查RowsAffected()==1、一次COMMIT，未知提交不被cleanup倒改。正常返回/错误不泄露原值或SQL错误。不能伪造production proof或绕过授权并接生产Client.New。
3. 附目标旧writer与集合读取护栏的最小差异设计/测试；若修改既有普通方法会在未接线阶段改变运行行为，则本L0先不改这些方法，作为下个接线切片待办明确列出，不声称闭包完成。

不实施UI/共享session、S0生产guard、公开路由/middleware接线、实际PG schema/角色/seed、生产proof发行器或环境控制器。对它们的正式合同已明确，不把生产证据反向作为L0统一前置。无真实DB/网络/listener/浏览器/外部模型调用。环境health runner的退修不阻塞本L0，但任何后续PG执行必须先通过其资源准入。

##测试及验收

先读包init/TestMain及依赖避免启动副作用。Go工具链使用本地，GOTOOLCHAIN=local、GOPROXY=off、GOSUMDB=off、-mod=readonly和独立cache；不下载。scripted-driver测试只证明SQL交互/状态边界，不证明真实PG锁原子性。

开发自测覆盖正常/同值、缺行、非法flags/value/version、最大版/冲突优先、UPDATE返回异常、audit Exec/nil/RowsAffected0/2/error、commit unknown与回滚、严格输入及无原值泄露。独立QA从已冻结计划另构测试，开发不得改QA预期；原非作者reviewer核代码与真实执行证据，发现退作者。报告绑定完整源hash/差异/base、命令exit及环境、成功/失败/未运行；编译不等于功能PASS。

本地交付包含源码/patch/摘要和可取回归档，不修改正式fixture/订单授权字段或将required F-U01-03标PASS。真实PG、HTTP、UI及生产闭环仍NOT_RUN/未验收。

##激活与回滚

激活依据为原reviewer正式窄追加与本准入范围实际接受、原QA承载定点接受；协调方已作上述有界决定并派开发。实施原文范围不变，激活差异再交原非作者定点确认；如发现扩大范围或新增阻断，暂停实际消费者并修订，不能借激活覆盖问题。作者/QA/reviewer分实例登记。L0回滚只撤独立候选新增/差异，不运行数据库迁移，不动主目录/他人资源。用户开发环境常设许可不被解释为生产发布/commit/push授权。
