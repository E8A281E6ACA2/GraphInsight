# GI070 V6准入独立反例确认（原审查补充）

2026-11-22；reviewer `a89cc828af8aa0212`，QA `ae23cf539a777bbe9`。补充本实例 `GI070_L1_PYTHON_V6_ADMISSION_CODE_REVIEW_20261122.md`，不覆盖原件。

准确证据根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-v6-independent-qa-20261122/`。manifest4189 bytes / `d46a8af7ef8f1d72b1b0d7c8016042f4bb8cf4e123459f5631255b5e7afd86f9`，本次28/28对象bytes/hash实算匹配。完整读取test_binding_counterexamples.py及窄失败log/RESULT；源码绑定为原runner32166 / `4d27d5f1b3cd3839e08e5c06166a659d2da0a2acd099e5b09dd0871a6deed960`和admission6192 / `dbee6f616f05185f6d06d35d147c834c152c828e553b5bf3743a241c5348832c`。

**CONFIRMED_A6_1_A6_2；REQUEST_CHANGES保持。** 两项原QA反例有准确契约依据，不是新增敌对代码防护或降标：

1. source_binding仅任意Python test源即可通过，独立测试要求拒绝而未抛，实际FAIL；准确Go组合及构建来源是本L1执行绑定所消费必需，不因binary已有hash就可省略。
2. validate_suite返回的fixture路径仍可变，QA在临时文件解除readonly并换字节，admitted manifest再次读取得新字节，原expected bytes不符，实际FAIL。该测试只证明**返回引用可变**，不是实际Docker/psql期间竞态实跑；原静态bootstrap在hash后晚读路径说明其执行后果，二者证据层级分开。更晚rehash不能消除hash后再次使用窗口，需准确冻结/同bytes消费或执行前明确拒绝。

其余6项PASS（5拒绝+1四Session fake activation）只证明已覆盖路径，不能覆盖这两反例。整体8顶层6PASS/2FAIL exit1如实保留；准备期7 PermissionError为QA临时fixture复用错误，后改独立temp目录而未改预期，原log保留，不混作实现FAIL。未因反例修改实现或伪APPROVED记录，全部合成记录仅tempdir。

退原作者V7修准确source/build清单和私有执行快照，退原QA在新版本保留原期望重测；不得仅删反例/换approval字符串绕过。正常fake4suite通过不能据此宣布真实运行就绪。

Read+python3 -I摘要只读exit0；一次猜测test_independent.py不存在后准确定位counterexample源。reviewer无测试/构建/SQL/网络/Docker/服务/浏览器、凭据env、共享dev、安装、commit/push；真实栈未取证、生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V6_QA_FAILURE_CONFIRMATION_20261122.md`。
