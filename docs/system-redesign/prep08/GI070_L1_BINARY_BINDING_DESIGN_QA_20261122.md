# GI070 L1固定测试binary绑定设计QA

2026-11-22；实际独立QA实例 `ae23cf539a777bbe9`；作者 `a901819fbf4349c6a`。仅只读作者worktree设计文件及源码摘要，不复制其文件绕共享Write拒绝，不运行环境或修改预期。

## 输入与结论

准确输入绝对路径：`/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-binary-binding-20261122/GI070_CAS_L1_BINARY_BINDING_PROPOSAL_20261122.md`，实算10704 bytes / SHA-256 `fc8e8298749e1a3956dcd6d974dcdea8b2b51d60c50a67748fd32ba8857527cc`，与交接一致。

同worktree引用源实算：`go-backend/internal/adminstore/qa_traces_test.go`7513 bytes / `2e4834165d45b98e50b8bfacb1818a29f9b3c5fe915beb20e3376b74ee09bf3e`；`backend/admin/models.py`13032 bytes / `b73061738f7de4f4ebef45d62b0e4ed93690717178d51efa0fe5ec2b2e362391`。前者已在前次L0启动前核其TestMain仅os.Exit(m.Run())，本轮核摘要未变；不宣称重新全文件源码审查。

对照本QA计划V2（14549 bytes / `2c05f1dca0196c0353325fda576a874c6cae4d43a7bcd271783e4bb2c33bbd3b`）、生命周期V2（18075 bytes / `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`）及执行绑定S1（6997 bytes / `7dc30c26cee009466d3523774e6999d9616f63a37c13307537a65eb918e1896b`）的已核设计边界。

**结论：DESIGN_ACCEPTABLE_FOR_BOUNDED_TEST_IMPLEMENTATION。** 本提案可作为固定test-only binary实现的QA设计输入，未发现阻塞编码的具体oracle冲突；仍须原reviewer准确范围接受与协调方单独实现准入。非实际binary验收、非真实PG业务运行授权、非生产签收。L0最终117叶接受由独立既有记录承载，不扩展至L1。

## 定点核对及实施后必须独立验证的断言

1. **TestMain派发**：仅准确首参数self-check/actor-driver/observer/network-probe直派且直接exit，避免testing PASS混入JSONL；其他调用原样m.Run。实施后须验证普通go test及-test.*默认只跑原测试、绝不读passfile/manifest、开连接或探针；不认识/缺参数的固定命令安全拒绝，无任意command/package/SQL。self-check不读秘密、不连PG，network-probe仅预注册无秘密TCP目标。允许修改既有TestMain属于待准入的明确小面，不能用本提案声称已修改或已证无副作用。
2. **锁前与连接映射**：每actor专用连接，固定注册backend PID在同连接Begin前；READ COMMITTED Begin后局部timeout配置另标测试操作；精确SELECT FOR UPDATE转发前arrival和release/cancel，取消不送锁SQL。实施后以记录型driver/包装测试核原连接/PID、SQL/参数与阶段顺序；不得从DTO反造事件或改生产adapter接口。
3. **U01/U02**：U01底层Commit成功后才私有确认并隐藏ACK；底层失败不得归已提交分支。U02不调用底层Commit，实际Rollback nil才私有终态确认，Rollback失败abort/retain不出假终态。adapter均只见不确定错误、UNKNOWN且不重试，私有事实不回灌。实施测试分别验证底层调用次数/错误/失败路径，真实执行另证；不冒称真实TCP断链。
4. **O stage/final与结果**：独立进程/容器/role/backend，实际固定只读查询、完整基数与读事务明确Commit；读/Close/Commit失败不能出完整digest。P03/04胜者ACK→O stage比较→败者release，观察共用10秒；stage非最终PASS。final仍全actor停止/事务终态/create结清，join10秒各/总30秒，隔离不充分不得删PG。audit逐字段安全证据补充digest；原始秘密/错误stdout不可归档。
5. **DDL/最小权限**：提案明确是models/migration来源派生的待审合成投影，不执行init_db/清重或生产迁移。actor只消费锁/RETURNING列SELECT、四列UPDATE、audit指定列INSERT及实际sequence USAGE；无config INSERT/DELETE、audit改删/owner/superuser或不必要users SELECT。observer独立只读，终止权仅owner。实际PG对FOR UPDATE的UPDATE列权限及FK/sequence/默认值可用性必须由准确DDL/grant/catalog和正负测试证明，不能只凭此文字认定成立；无权限时不临时升权。该要求限本合成库，不新增全生产writer闭包前置。
6. **协议安全**：adapter_result是实际安全结果而非HTTP；固定tag允许集合不随意加入graph_hybrid。unexpected/partial行、错run/seq/PID、重复/未知键、超1KiB及EOF必须关门取消，不生成成功；实际宽度/field类型/nullable组合按生命周期S1实现并fake验证。O初始基线不能来自T输出，观察不含自称PASS。

## 留实施manifest的有限值

准确测试源/完整组合hash、派发与hook/ACK源码锚、实际cached pgx connector所支持接口及关闭生命周期、fixture SQL与observer列/SQL/规范化器、DDL约束/default/FK/sequence/grants、binary/toolchain/静态hash及容器UID/权限/self-check兼容、网络探针和责任人均尚待实际实现交接。仅阻塞消费相应槽位的执行，不要求为编码先起PG或补完无关生产合同。实际实现如改变提案接口/顺序需版本化复核，不能默改预期。

## 实际动作与边界

Read准确提案、python3 -I标准库摘要，exit0；仅新写本QA记录。无源码修改/复制、测试/构建、容器/PG/服务/浏览器、凭据.env/网络安装、共享dev、commit/push。业务及环境执行NOT_RUN；真实PG/网络/权限/UID、Go/Python服务运行态未取证，生产未验收。此静态可实施结论不自发激活test实现或真实运行。
