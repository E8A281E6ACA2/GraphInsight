# GI070 GoV6新独立QA证据及V12受控取证建议

2026-11-22；reviewer真实实例 `a89cc828af8aa0212`，新独立QA `a5c95cd7ddd409994`，Go作者 `a901819fbf4349c6a`，operator `ac55883b287504c82`，artifact namespace/历史Python作者 `a984c685e81ea8ab8`，协调/接管 `graphinsight-0d`。只读，不重跑测试，不代协调授权。

##准确证据

根 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-v6-independent-qa-a5c95cd7ddd409994-20261122/`。

- manifest.json **11980 bytes / `28da78ec06a3a7acaf62d738dc637cc0afe1210f3350ce0920472400b97583a5`**，本次66/66登记对象bytes/hash匹配。
- RESULT.json3258 bytes / `bff09889c4cab30f228f27fbe8b4d9048d533e85633832fd333f44f9560444a1`。
- 新independent_v6_host_test.go5761 bytes / `4de5818eda517d0d0b37df7f47e2e2e6a82cb4a06faee59a717aed37ebe9a519`，本次完整读取。
-绑定GoV6归档manifest `84720396aae46f1ef52f393a3735cdb43f7a5f3609d291c11e572ca9af9ecc61`及binary `e96338b65a7eecea8e580675a03306a3f99b7b06a2d2a5e9a2999c5cd7e91857`，不借GoV5旧PASS。

##结论

**ACCEPT_BOUNDED_GO_V6_SUCCESSOR_INDEPENDENT_QA_EVIDENCE。** 未发现此最小SQL投影修订仍缺少必须退QA/作者的关键离线断言。原GoV6静态review的“新QA实际结果”条件已满足。

**建议协调方可据准确successor-bound V12候选另作新固定四session受控L1取证决定。** 本建议不生成APPROVED、不启动、不把mock称实际PG host()已证；角色/镜像/route/锁/ACK等按已审关门预检和本次真实观察验证，不新增无关全栈静态前置。旧V11批准与失败保留，不复用retry。

##断言及实际执行核验

本review解析完整independent.jsonl：107含父Test PASS、93叶、0FAIL，stderr0字节；execution记录本地Go1.22.12、CGO0/offline readonly/独立cache及实际exit0。新30叶+旧63叶在该准确快照实重跑，不叠加历史通过数；新QA不冒原ae23签名。20补齐base本地依赖/原module源有逐字绑定，未伪造下载依赖或改产品。

新测试精确比较完整SQL为host(inet_server_addr())固定六列；database/sql fake核READ ONLY事务及实际Query字符串。IPv4、IPv6及loopback纯IP成功时Commit1/store1/无rollback、原success wire逐字一致。CIDR/hostname/bracket/zone/port/空白/畸形地址均identity失败、Commit0/store0/零connected/Rollback1，safe phase/code/noUnwrap及三字段wire精确。故不是只测net.ParseIP helper或仅用字符串包含检查自称SQL契约完成。

10类固定身份/端口/库/readOnly/版本等反例与O角色匹配断言保留，不以host修放宽权限。identity/Commit/store/stdout短写/error逐项safe失败，无原PRIVATE或connected，提交事实不被文件/输出失败倒改。旧文件/诊断/取消等63叶准确回归未删，不将新作者报告当独立结果。

fake返回的ServerAddr人为纯IP，只证明新SQL绑定与程序合同，不证明PG实际host()输出；原V11事后192.../32是旧表达式诊断，不是V6实际成功。H仍必须核实际IP对应本次P，不因ParseIP合法就作归属证明。

##V12候选/身份迁移

本实例已另核map `7b1fd2c894c869ff1bc822bf8762329b44eab9fe7c02132ebdc01ca9933f06d0`及suite `ff07a12504567e9c511eb8b0b0773690537e5aa95ae888fc50e99107416cf064`。新QA又只读核每session29 build源/41Go-Python source引用一致，四runtime相较原候选只qa变化。PythonV11本轮仅hash核、未动态重测，此限制正确；Python源未改，既有精确诊断联合QA保留为其对应版本历史证据，不称新QA已全面重验Python。

source/runtime/binary/nonce/root未因身份迁移改变，旧候选保留无实际授权。新外部决定必须绑定新QA ID、operator/旧namespace、owner及新的suite hash/root；确认execution_root仍未使用并具名接管。READY-CANDIDATE文件名不代表自己批准。

建议一次四固定session安全预检→normal双顺序/U01/U02；实际新pure-IP/PG identity或任何预检失败停、不retry、不放宽role/readonly/ACL，不改oracle。保存准确SQL来源/hash、safe-command-ledger、实际输入/输出、OSwait/backend与observer证据及精确清理；未知/迟到/join失败保留交接管。L1结果不等公开HTTP/F-U01-03整体或生产闭环。

##动作与未验范围

Read断言/RESULT/execution及python3 -I66对象/实际计数，只读；初次按dict读取list-form manifest触发AttributeError后改按实际list核验，无执行副作用。reviewer测试0项，无编译/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实GoV6 PG/ACL/route/锁/ACK未取证，生产未验收。

仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_GO_V6_SUCCESSOR_QA_EXECUTION_RECOMMENDATION_20261122.md`。
