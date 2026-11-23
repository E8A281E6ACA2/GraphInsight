# GI070 Python revision-live-v2原reviewer复核

2026-11-22；reviewer真实实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。仅静态读取，不运行真实资源/测试。

源码根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v2/`。

|文件|bytes|SHA-256|
|---|---:|---|
|runner.py|31018|020ec69ae0560197758b2b00d9ceca3f343ccefa50d80441a2612ec12ad536e2|
|transport.py|3265|1e4e0ac5076aa8b7fff8d08aef2aaaedc3d8e0d14cb706d847dee9fb50d3b27a|
|protocol.py|5642|7c8b02d15be5109722c85c209a0d14ae3d7cb414fcb0d6d7f1d9ee9e276295c9|
|phases.py|2519|bd849c407e6cfbe481c5862dceee34e969190a829e3c0af09e43ac7aa88d21f9|
|REVISION_MANIFEST.json|2943|32464fbfb4540c3887a515782b79c51f61d7acc34428e13e9dbfdd9762a6db09|

**结论：RV1/RV2及原公共管道改名修订代码级可核销，整体仍REQUEST_CHANGES_FOR_LIFECYCLE_INTEROP；不能完整live-ready。** 不以36作者PASS预设通过，旧失败保留，新V3另hash另审。

##原问题核对

- transport.existence:53–60对准确ID No-such文本仅返回absent；daemon/权限/错返回均unknown，runner.recover/remove在unknown保留，不再以任意exit1当不存在。保守文本不兼容可能多保留但不会假清场，响应RV1/PC3。
- protocol:64–68固定outcome/code/error_code映射、失败DTO全null，int4/JS域保留；阶段机继续拒早确认并约束Commit后结果，响应RV2。每个模式的实际独立QA仍待，不能用静态核销当运行PASS。
- 公共单次decode→Session→Actors→events链保留；run/mode/round/winner从同binary_manifest绑定、独立四会话suite、OSwait标志及CLEANED finalize幂等、无channel失败明确保留已有具体修正。没有生产proof。

##PV2-1 P1：正常O退出后再发cancel，可能破管导致每轮无法归档

runner.archive:393–399无条件先send O cancel再close stdin/wait，但准确冻结Go observer在输出final后立即从handler返回io.EOF并退出（gi070_fixture_observer_test.go:277–285）。当H收到final帧时O可能已经退出且stdin读端关闭，send cancel可能BrokenPipe；archive抛异常，finalize转QUARANTINED_RETAINED，不能归档/清场。反之若调度让写暂时成功，结果又依赖竞态，不是可靠固定接口。

最小修订：把final响应后的O正常终止协议固定为关闭输入并有界wait，或仅在仍明确需取消的异常阶段发送cancel；peer已经正常退出/EOF不应按丢业务结果处理。仍需核wait exit0及完整artifact，不能吞非零退出/部分输出。补独立无网络pipe：O写final后立即关闭stdin/退出，H archive成功；O非零/缺artifact保留。避免为此改Go“final后退出”成常驻新协议。

##PV2-2 P2：ACK case可能重复cancel已退出的T，需同一幂等退出规则

execute_round u01/u02:363先cancel，收齐done后stop_actor_process:373再次send cancel，然后close/wait。修后Go在第一个cancel结束reader并join退出，第二次send可能与已关闭stdin竞态而失败。normal单cancel也要允许合法EOF/退出与wait的顺序，不可用失效write掩盖backend事实。最小修订：本会话记cancel已发/控制通道关闭，并以close+wait统一结束；发送失败时区分已有完整done+正常退出与未知未停，后者保留隔离。补u01/u02完整pipe退出反例，不手工设done绕路径。

##仍非完整runner的具体面

- manifest坦白没有完整bootstrap+fixture/ACL+copy+network+Go artifact+cleanup的fake-subprocess E2E；前述互操作问题证明组件PASS不足。原作者继续实现一条正常和一条失败全链路fake，不新增通用平台。
- V2网络仍旧EGRESS_UNPROVEN关门，不能改称A1已满足；A1已由协调实际采用，V3实现应仅允许批准PG正对照+实际路由/拓扑，不执行旧external/host探针，保留HOST_PATH_UNPROVEN。
- 实际ACL catalog查询/预期hash、准确Go binary/artifact/DDL与manifest联合绑定未签，不伪填通过；只阻消费这些值的真实执行，不阻离线修订。
- OSwait是docker exec客户端退出证据，仍应结合PG PID/身份及容器内固定进程对应关系，不能凭宿主wait alone声称所有backend已消失。idle查询不是U02权威未提交证明，原私有driver证据仍必要。
- bootstrap失败前无业务库时保守保留不等故障清场已证；已ARCHIVED的部分删除中断及takeover恢复也须fake留证，未实际daemon/SIGKILL证明。

本review不要求增加host防火墙、生产JWT/全writer闭包或无关服务前置；只修准确H/O/T协议互操作及已授权交付面。

##动作边界

Read准确源/manifest及定位段、python3 -I bytes/hash，exit0；测试执行0项，无构建/SQL/网络/Docker/服务/浏览器。真实PG/Neo4j/Milvus/Go-Python运行态未取证，生产未验收；无凭据/env、共享dev、联网安装、commit/push。

唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_REVISION_LIVE_V2_REVIEW_20261122.md`；旧包/QA预期未改，退原作者在后续准确修订中解决PV2-1/2，QA独立复现验证。
