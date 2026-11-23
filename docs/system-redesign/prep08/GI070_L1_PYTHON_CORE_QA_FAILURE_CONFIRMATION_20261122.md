# GI070 Python离线核心独立QA失败确认

2026-11-22；reviewer真实实例 `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`，原作者 `a984c685e81ea8ab8`。只读核失败断言/日志及冻结源码，不改预期、不运行测试或环境。

##准确证据

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-independent-qa-20261122/`。

|文件|bytes|SHA-256|
|---|---:|---|
|binding.json|520|bfe7d8f8b72c2019704f4033ddccec346232deff29eb4bc15e42b2efe8b6df79|
|test_independent.py|4354|a12f3d0bc2d62e37cf5dc7db8c92ec20c13abf4ba308aeb4e1de5fdc1f0fb9ac|
|execution.json|237|49aade2a1246f35fa174f8ee5313a011b1574b5f99010a3df726756788e812b3|
|run1.log|2846|a792c6e4612673474b5b60744db172008b7408a4e9b17a7a62608f4dec2694b5|
|manifest.json|1212|794c09711446d9e2f64680136c35f0294c2a1546dfc1c997a258917eadfed1a8|

本次实算所列摘要及三个source_snapshot与原冻结源码一致；manifest列出的八对象实际bytes/hash与记录一致。controller11610 / `70d372b218b43bf3ec52bc1911791fdbe738f6965d7e5c0f8264b69fd2941a1b`，protocol5042 / `52cff15902e3c541173ca8ada7e53f5cde92cd42d17cb1dbf309970db0e63332`，channels1711 / `d4127af63043ac10942517c1d7d244bd3ec188c8bad206836ae1a938c46aa9ea`。不是未知新版本失败。

##确认结论

**CONFIRMED_BOUNDED_IMPLEMENTATION_FAILURES / REQUEST_CHANGES保持。** 实际QA记录为python3 -I -B最小semantic fake，exit1，12顶层中9 PASS/3 FAIL；日志三处均为期望拒绝但未抛异常，不是导入/准备失败或与合同相反的预期。作者29 PASS不得覆盖。新修订必须保留原包/日志，原QA按原断言重跑，原reviewer核新hash；本确认不预报修后通过。

1. **known ID改名假清理**：test68–73创建已知完整network ID后仅改name，设置ARCHIVED以独立隔离cleanup前置，期待保留/抛错。源码recover只按旧name空查即None，cleanup跳过并CLEANED，与本review原PC3相符。测试用network而非PG仍有效：设计要求每类resource完整ID最终不存在，不能因对象改名而抹掉创建账。最小修正核known full ID及删除后双定位；归属不符保留，禁止按猜测新name误删。
2. **成功DTO version越int4**：test33–35输入version2147483648。已接受V1/V2定义raw/wire版本1..2147483647，S1 adapter_result是实际DTO而非任意整数，协议需拒绝超域；源码dto只用integer(min1)，确实未设上界。本断言有合同来源，不是QA临时给协议新增不相关产品限制。
3. **成功DTO id越JS安全整数**：test36–38输入9007199254740992。V2§3明确ID/updated_by为正JS安全整数，L0分类器也按此域；S1要求success DTO合法。Python任意大int不会自动变安全，因此只验正数不足。QA拒绝预期正确，实施域遗漏确证。

两项域反例在protocol单元层直接送adapter_result，不要求先arrival/commit，这里是有意隔离纯字段校验；一旦原PC1补阶段状态机，测试仍应在合法前序下确认边界，不能以新增阶段拒绝遮住域检查。相同域校验应适用于O投影的id/updated_by/version及success必要字段；异常target count时保留实际count、nullable字段按既定规则，不能把错误观察补期望。错误outcome/code/error_code组合仍需原PC1修，三项实际FAIL并非此前所有静态发现穷尽。

##范围与下一步

上述均离线核心实际实现失败，可用fake修复验证，无需live Docker/PG。原PC2 Pipe/Session单次解码与事件联动尚未被本12项运行覆盖，仍开放，不能仅关闭这三FAIL就宣称核心已完成。revision-live-v1若补literal transport/编排，须按真实新增源码范围独立审查，仍不授权真实资源或用plan-only自报真机。

本次Read测试源/执行/log/binding并python3 -I只读摘要，exit0；未重新运行测试或修改文件，reviewer隔离执行0项。PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收，无凭据/env读取、服务/DB/浏览器启动、共享dev、联网安装、commit/push。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_CORE_QA_FAILURE_CONFIRMATION_20261122.md`。
