# GI-WO-040.01 本地源码交接索引

状态：`SOURCE_OVERLAY_HANDOFF / NOT_ACCEPTED`。本页记录实际可取回产物，不是完整工单、组合版本或生产验收。

## Go作者交接（已实际取回校验）

- 作者实例：`adff27b124b345cde`。
- 本地入口：`/tmp/gi-040-go-adff-handoff.LlfpGz/manifest.json`。
- Manifest SHA-256：`031cdfbb51bb4d1356daeb5f5860efca3d6b7afffadab9a10243675cd1c925b7`。
- 准确base：`5291ecd81c22c1c639e126c4aee85dd0a83551aa`。
- 导出`admin_auth_native.go`：11,759 bytes，`d5454ed2f45d006d5585f9cec3ce9e9a8a61e243f122870c5683b4308825b682`；目标相对路径`go-backend/internal/httpserver/admin_auth_native.go`。
- 导出`admin_identity_contract_test.go`：14,470 bytes，`ce9902c519d35c24875d0aa62b8d68f80e37b3305b665135fa0153cc2f54b719`；目标相对路径`go-backend/internal/httpserver/admin_identity_contract_test.go`。
- 两份patch亦由manifest绑定：`admin_auth_native.patch`2,035 bytes / `10f3de7ccb88e4896a6ef5702afc101b12b31b8200c4c2d6213e59fcff2cd4d2`；`admin_identity_contract_test.patch`15,102 bytes / `8ccd003da8e02e371c6f321854d4bcdffd6b9806ff5845782f14157f98afd33f`。
- 协调方实际Read manifest，并用Python stdlib逐一验证四文件大小及SHA-256，4/4匹配，命令exit0；未执行交付代码。作者的导出命令/exit见manifest。新增文件no-index diff未显示数值exit，不能擅填0。

此前独立Go QA和review仍只适用于其实际绑定源码及离线边界；本次取回仅核字节，不产生新的测试PASS。`/tmp`不是持久归档或不可变保管；未提交Git，清理或重启后是否可取回不能保证。

## 前端与十二文件叠加交接

前端作者在自身worktree采用校验器明确建议的独立简单命令，完成 `/tmp/gi040-frontend-handoff-1ex2rh/manifest.json`，SHA-256 `1165fa580c64f3d90d2122c512e942c4490b13282441fa17a99b383dadc59f57`。准确base同上，十文件117,773 bytes；协调方实际取回，10/10源码大小/hash与2/2权威patch hash匹配，命令exit0。细目及作者命令记录见manifest。新增文件no-index diff的exit0是作者记录的工具完成结果，不由此推断底层Git无差异。

协调方只消费双方已导出文件，创建 `/tmp/gi040-combined-source-handoff-q0k9um91/`。其中`files/`保留十二个源码相对路径，`manifest.json` SHA-256 `aa1e84c7d73ec223633e5a1f6677e78412bfce18c4c2a42f6c2415f0db9e499a`；12/12复制后hash验证匹配，命令exit0。此为十二文件叠加交接，不是完整可运行源树、Git集成、合并候选或已测组合版本。未读取对方worktree Git状态，未代执行被拒的跨区Git或nvm操作。

## 未完成部分

独立QA实例 `aba48e759b1d7a6dc` 已交付 `/tmp/gi-wo-040-01-independent-qa-t5rPPscm/`：14项顶层测试设计，测试文件SHA-256 `2b56b2ef3cf1143f88647b371696102220f054fbdba3b75e31a47c7b12ebb479`，binding清单 `4a439b57a5b30c1d6db49286784c0f57e74d06b3ad0bacbd44e1937525816833`。全部NOT_RUN，测试资产语法及运行本身亦未验证。QA报告成功壳`data:null`可能被本人身份验证接受的静态问题（S09），已退原作者核合同并处理，未记作实跑FAIL。上述前端导出及十二文件叠加均为该发现修复前历史候选，不能当作问题已关闭；修订后须重新绑定受影响文件。

原作者已对S09作最小修正：`getCurrentUser()`在同步首页/返回之前调用既有`requireProfile`，仅`adminService.ts`变化。新文件32,959 bytes / `be7dfaab565b59014301fb96cece3ce14c609962395e1c0f5e47f046b3332d48`。增量交接`/tmp/gi040-frontend-me-fix-WKvjru/manifest.json` / `f9b69719cc8018e1cdacd579db0cfdc0cc97cc03585a0f1044372c8cc0a00250`；协调方实际核新源码大小/hash及两patch摘要匹配，exit0。旧交接未覆盖。新叠加`/tmp/gi040-source-overlay-s09-9cvzoxji/manifest.json` / `b1647ad68d5046122fc3da1236594877b5ffd60abc3d25c7ab06081b4fc22e41`，12/12大小/hash匹配，exit0，仍只是十二文件叠加，不是完整可运行源树。原reviewer `ae9a101cfa3e1e848` 与独立QA `aba48e759b1d7a6dc` 均已对上述新service摘要给出S09定点静态核销，未发现本增量的具体兼容回归；不等于完整UserItem schema校验、十文件全量验收或运行PASS。QA增量说明 `/tmp/gi040-s09-incremental-qa-20261121.txt` SHA-256 `c9bbb0d1a762e843725eed1df1e3774a127217421040e3cd0db4b4b814437d15`。旧QA资产绑定旧service，不能直接套到新版本或继承结论；运行解锁后需新建QA版本目录、重新绑定完整前端树及新service，保留S09预期及hash检查。

历史nvm/source拒绝未通过重试或关闭隔离处理。用户明确要求用自行安装的Node并选择22后，原worktree对nvm安装的22.22.2可执行文件的直接调用正常获准。作者在独立复制的本地依赖上完成TypeScript `tsc -b`、Vite build及11/11作者服务mock测试，均exit0；日志`/tmp/gi040-frontend-validation-YFsfUb/{typecheck.log2,build.log2,tests.log2}`。协调方取回核三日志摘要匹配，未将空typecheck输出当作独立exit证明；exit来自实际作者执行记录。

独立QA新建`/tmp/gi040-independent-qa-run-ANRCx5bS/`，保留旧原件与测试预期，仅在新binding绑定新service。实跑14/14独立测试及复跑11/11作者测试均exit0；真实Axios链使用内存transport，session用受控时钟。S09在修后版本实际通过，修前仍只有静态发现。`EXECUTION-REPORT.txt` SHA-256 `8d8f17d0ff7326b4b2aaa73a112ec6b686036e6925b603c6f1eef9f875b81326`；新`binding.json` `0546692eb5534ec11a9aba88de32928039131bd77c7aef4ebf5fa8b2dd8c2723`。QA源hash执行后未变，准备阶段Python缩进错误exit1已保留，实际测试无失败；原始TAP在工具记录，报告不伪称原始日志。

补充离线矩阵及既有回归已完成：独立QA本人DTO矩阵16/16、exit0，Go作者精确选择的既有回归9/9、exit0；增量归档`docs/system-redesign/prep08/gi040-offline-evidence-increment-20261121/`共11件，清单SHA-256 `077f7c285d3682464d5d91702a98cd5e020621a6dd6969956d7cf4532f25c82a`。协调方及原reviewer均核10/10清单一致、exit0。reviewer已读取实际断言/harness/报告，确认补齐service/session nullable/home证据缺口，无新增退修项；不是DOM或严格全字段schema验证。首页缺省/null/空串用例初态均dashboard，不能宣称穷举workspace初态。Go九例不等于全包，enforce=false的soft allow仅风险观察，不是四配置安全目标通过。原41件归档未覆盖。

组合运行NOT_RUN；十二文件叠加未作完整源树集成。React组件/浏览器、Profile草稿及RBAC页面交互、跨标签storage实际顺序、真实Go/Python/API/数据库均未取证。完整F-API01-02保持BLOCKED_DECISION / NOT_RUN，生产未验收。原非作者reviewer `ae9a101cfa3e1e848` 已实际核报告、binding、独立断言、作者build/TAP及当前十文件与package摘要，给出“足以支持准确版本作为GI-WO-040.01有界前端离线候选”的限定建议，未发现需继续退回作者的范围内代码问题；不是集成决定。tsc补项已完成：`/tmp/gi040-frontend-validation-YFsfUb/tsc-execution-record.json` SHA-256 `205ada1f75bb28756e6f0fa9650ce8be61aa2e020e9c11e538d894d740e84d2b`，实际shell即时捕获`ACTUAL_TSC_EXIT=0`，前后十文件摘要一致；原reviewer已定点确认该证据补齐空日志缺口。准确口径为Node22.22.2执行`tsc -b frontend` project-build检查exit0，可能复用隔离build-info，不是强制clean全量编译。repo内筛选归档已完成：`docs/system-redesign/prep08/gi040-offline-evidence-20261121/`，41个普通文件，`SHA256SUMS`覆盖其余40件，清单SHA-256 `73a72ea5f657561819aa1a6c47a1d8d05907e40b428b4fb3f8e0d818b16ce65d`。组装QA已核副本与原件一致，协调方独立运行`sha256sum --check SHA256SUMS`，40/40 OK、exit0；包含明确tsc执行记录。它是repo内本地可取回包，未git add/commit，不是Git版本化、不可变发行或完整可运行树。`/tmp`历史路径不作为唯一保管入口。

本页由总工程师记录；独立QA已对修前版本及含S09作者修订的版本作限定口径复核，其后本页只追加原QA/reviewer实际结论，不将口径复核扩为源码或工程验收。未创建提交、push或发布，未触碰共享dev/凭据/外部计费服务；真实PG/Neo4j/Milvus及Go/Python运行态本轮未取证，生产未验收。
