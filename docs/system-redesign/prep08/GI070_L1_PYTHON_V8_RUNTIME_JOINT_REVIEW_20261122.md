# GI070 V8源码及runtime准确联合非作者审查

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，Python作者 `a984c685e81ea8ab8`，Go作者 `a901819fbf4349c6a`，QA `ae23cf539a777bbe9`。只读，不生成授权，不启动suite或预检。

##准确身份与核验

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/`。

- revision-live-v8/inputs.py5549 bytes / `aed0746dc3b156858e848717d5c8fd6eea6bf94b243f3f4bcfbdcb418882b811`。
- revision-live-v8/admission.py6639 bytes / `bd323f7327971f21072094a552d50e1f00ce75e1ebc0bea00683e154d802a6d6`。
- revision-live-v8/runner.py32193 bytes / `f1297b83a0f70cb92b8f4bbb2d1c9f1b8761749d3ab1ee6d1bc3cb3d0f27ce1a`，与纠正后V7相同。
- runtime-preparation-v8/INDEX.json3304 bytes / `ef4a9b118e5f273d399a3d4167a9eee04f2e5119e1882b60d34f964b6ecbc7a6`；其SHA256_MANIFEST登记45对象本次hash逐项全部匹配。
- 准确runtime binary实际0555，SHA `469219b28956bf62a3334399f66b2ee87753f2c303535a67829930440583b835`，非此前0775原产物；未执行。

**结论：原A6绑定修订静态可核销，runtime材料可取回，但整体REQUEST_CHANGES_JOINT_ARTIFACT_TYPE，不建议当前生成APPROVED或启动四会话。** 新发现为真实成功路径类型不匹配，可离线修复，不要求先做无关真机研究。作者69 fake不预设通过。

##原A6-1/A6-2修订

Registry每路径一次read bytes，hash及JSON parse来自同buffer，approval/suite/runtime/UID/build/config采用同registry；不再旧read对象、另读hash。snapshot从registry复制已认证bytes为私有0700、0444/0555，返回执行路径重定向；runner只从该私有候选消费fixture/config/binary/source，原公开输入换字节不应被晚读进psql。遗留read/ref函数不是activate主验证路径，不因其存在单独判失败。

required新增files实现，build record与准确archive source集合/bytes/hash完全匹配并核组合摘要、binary/fixture关联。实际build-record-v8源26/26与已审GoV4 archive逐项相同，含files_test、本地依赖及go.mod/sum；原仅test.py替代Go闭包应拒绝。该archive是经工程review的准确导出清单，不等自动枚举全repo所有编译依赖；构建来源真实性仍由作者/QA实际记录及外部批准者承担，不要求新增签名/重建平台。

build-provenance如实记录实际go -C/output/cache及归一化固定argv、Go1.22.12和exit0，历史raw编译日志UNAVAILABLE未伪造；binary hash与record/archive一致。独立GoV4包编译/测试已另接受，不将其不同test binary hash冒充此实际产物复跑。

##V8-J1 P1：准确Go/Python成功audit artifact的details类型冲突

GoV4冻结 `gi070_fixture_observer_test.go`SHA `f2647a5785252e5f3082f2c09a0c8522c3d79241bf4cbb0628d78fc80dee5db9`，160–169行将DB details string严格解析后执行`r["details"] = details`，details为Go struct。gi070PrivateFile序列化完整snapshot时，该字段成为JSON **object**，不是string。

Python V8沿用evidence.py SHA `1621c760b5a13abe925ff7f647022c5776f92bc6e1691b75bf01391d2edca62d`，19–21行拒任何非str/int/bool/null字段，所以第一个新成功audit details object立即ROW_TYPE；oracle.py SHA `6492b7935ed388d19d6e537ae9dd8dc0a2dbc559bb0a7d2cb9f2102ee1c94785`第36行还对a['details']调用json.loads，同样要求string。初始seed细节为"{}"可过，真实normal/U01成功audit则不能archive，必保留失败。当前fake造string artifact因此全链fake PASS未覆盖真实序列化组合。

最小修订由双方具名owner选一种：Go安全校验后保留规范化JSON string；或Python evidence/oracle仅对audit.details接受准确四键object并严格类型/版本，同时保持seed规则。不能广泛允许任意嵌套object或绕artifact检查。选定后准确新hash及联合无网络测试：直接用实际Go observer安全投影/JSON序列化生成bytes→实际Python evidence+oracle解析，覆盖initial/stage/final和错details/extra/null/版本。不要再用作者手工拼同形字符串替代真实边界。当前无需运行PG就能证实/修复。

##runtime与UID事实

四配置为normal轮1胜A、normal轮2胜B、u01/u02各轮1胜A，run唯一；固定库/角色/A1/error全集、源与fixture/binary/schema引用完整。suite明确NOT_READY且无APPROVED，不因这次阅读自动激活。

原UID来源受隔离worktree `docs/system-redesign/prep08/gi070-image-metadata-preflight-20261122/result.json`与runtime origin副本逐字一致，SHA `9ac5daf5fbc744c02feda5ce09cd7b7f809a14335c2ef58123f810eb96354b24`。实际id-execution记录仅`docker start --attach`精确ID，exit0，输出uid70/gid70；result记录none网络、覆entrypoint无PG/psql/fixture、remove0/不存在inspect1及无任务volume。该absence1由作者描述解释，缺原始remove/absence命令捕获时不夸称本review独立重连daemon验证；可信保管的元数据结果可作为UID准备来源，不能作CAS真机。

##受控真实取证工程建议

先关闭V8-J1并取得新联合边界QA及V8原准入反例回归，再由协调方绑定精确snapshot/runtime/来源及接管责任决定是否创建外部APPROVED记录。当前不建议据static/fake直接开四suite。

镜像内env路径/0555 binary执行、PG默认/role/ACL、server_addr归属、实际routes、锁与原子审计/ACK属于获准固定L1执行时应观测的结果，不应再作为必须先完成的无限静态前置。可把首次受控运行拆成同任务安全预检阶段：失败关门/保留，所有actual/expected留证；不能预填PASS。仍只L1，不等HTTP/生产写门或F-U01-03整体。

##动作

Read inputs/admission/runtime/UID窄来源及既有Go/Python对应段，python3 -I摘要/45对象/26源等值/四配置核验，exit0；reviewer测试执行0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实PG/Neo4j/Milvus/Go-Python运行态未自行取证、生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V8_RUNTIME_JOINT_REVIEW_20261122.md`。
