# GI070 PG fixture 单次执行绑定补充

版本 `GI070-PG-FIXTURE-BINDING-20261122-S1`；作者实例 `a984c685e81ea8ab8`；`CANDIDATE / NOT_IMPLEMENTED / NOT_RUN / NONAUTHOR_REVIEW_PENDING`。消费生命周期V2（18075 bytes，SHA-256 `5dfd9d44e97ac308917dd9d4f3d4801ab37387dcb0a3383ad31f823836352a4e`）、其 `GI070_CAS_PG_FIXTURE_LIFECYCLE_V2_REVIEW_20261122.md` §runner槽位及执行QA计划V2。仅收窄固定接口；V1/V2原件保留。以下是后续实现输入，不是实际源码/fixture准入或自批。

##1. 安全结果与独立映射

沿用逐行JSON≤1KiB、run/严格递增seq、已登记actor/backend_pid、未知字段关门。T新增 `phase=adapter_result`，仅允许字段：`run,seq,actor,backend_pid,phase,outcome,code,error_code,id,version,value_tag,trace_id`。`outcome`枚举success/conflict/unavailable/unknown/definite_failure；code为adapter实际安全结果码（不是伪造HTTP status），error_code为合同固定枚举或null；id/version为实际DTO的整数或null。`value_tag`只能为fixture预登记枚举keyword/hybrid/vector或null，不输出任意配置值。trace_id仅批准格式的本次生成trace或null，不接受外来凭据形字符串。适用字段必须全给，缺失用null；success若DTO缺项/不合法须如实标协议失败，不自行补期望。错误不得含DSN、SQL原文、完整异常。actor_done与adapter_result分开，进程exit0不代表CAS成功。PRIVATE_ACK事件独立，不回灌adapter。

O固定输出 `phase=observation`，公共字段 `run,seq,actor,backend_pid,phase,stage,round,winner`；安全内容字段 `target_count,id,version,value_tag,updated_by,success_audit_count,audit_digest,sentinel_digest,object_set_digest`，均来自固定只读SQL的实际结果，不能返回自称PASS。摘要为规范化批准列集合的SHA-256；排序/NULL/时间规范化规则及允许列在fixture manifest固定。target不唯一等异常保留实际count及null字段，不能择一补结果。O独立backend_pid不冒充actor PID；H将事件按run/round/actor、hook连接登记及PG PID关联，保存来源。QA独立比较T实际outcome/DTO、真实driver事件和O持久结果；O摘要不能取代需要逐字段核对的目标/audit事实，audit规范化安全投影另存白名单证据。observed trace与actor trace对应；不输出完整配置/description。L1无HTTP证据，L2另签。

##2. P03/P04 阶段只读观察

在O控制op中只增加 `observe-stage`，输入严格为 `{run,seq,op,actor,round,winner}`，actor固定all，round为批准轮次1/2，winner为A/B；其余op保持V2。H仅在两actor锁前arrival已登记、胜者已放行并取得真实Commit明确ACK、败者尚未release时发送该op。O开独立只读事务，对固定目标/成功audit执行批准SELECT并结束事务；不写库、不复位fixture、不解锁/释放actor、不修改epoch，不把阶段观察当最终哨兵检查。

O回传stage=winner_committed的上述实际投影。H交QA固定比较：唯一目标v8及胜者value/actor、一条匹配成功audit；通过后才release败者。观察错误/不符/超时立即abort，不释放败者、不自动重跑。阶段查询包含在胜者完成/COMMIT观测10秒上界内，不能另加10秒或延长计划；manifest固定局部statement/lock超时小于该上界。第二轮只在上一轮actors终止并完成该轮批准观察后，用新fixture交换先后。`observe-final`仍仅在全部actor停止、事务终态及未决create终结后执行最终目标与非目标/旧audit哨兵核验；join失败时O可存活，但禁stage/final通过判定，保持隔离保留。

##3. 文件、binary与无秘密网络探针

仅复用既有完整PG16镜像ID及H/P/T/O，不新增Go镜像。镜像postgres的实际数值UID/GID须由owner在无网络、无PG、无秘密的限定预检中读取`id -u postgres`/`id -g postgres`，写入manifest后供所有create argv使用；当前不臆填数值。P的PGDATA挂载及T/O镜像VOLUME覆盖路径保持V2有限tmpfs。`/work`以`uid=<实际>,gid=<实际>,mode=0700,size=64MiB,exec,nosuid,nodev`挂载；`/run/gi070`以同UID/GID、mode0700、size1MiB、noexec挂载。P socket/PGDATA权限亦按实际UID/GID明确挂载，不靠root业务进程修权限。

docker cp前宿主私有输出中binary固定mode0555、无秘密manifest/fixture0444；cp后在准确T/O容器核owner/mode及SHA，允许复制件为root所有但必须postgres可读/可exec且不可写，目标父目录由postgres拥有。若实际cp保留模式不符则关门清理，不以root运行actor补救。secret writer以对应非root UID在其自有目录写0600文件，输入关闭/join/权限核验先于binary运行。静态编译准确package/工具链/独立GOCACHE/GOMODCACHE固定，GOPROXY=off/GOSUMDB=off/GOTOOLCHAIN=local/CGO_ENABLED=0、`-mod=readonly`；容器无连接self-check先行，失败不执行业务。

固定binary另有一次性 `network-probe`，不读passfile、不初始化adapter、不开SQL事务，仅做TCP connect；输出白名单`run,probe,target_class,result,errno_class`，不输出秘密或原始异常。先核P在N内`gi070-pg:5432`连接成功；再对manifest预定数值地址外部目标和N宿主网关的固定端口探测，短deadline、无payload，记录实际地址/端口与路由/成员配置。地址不得来自env或用户输入，外部目标不得为模型/计费端点。DNS解析失败、probe缺失、connection_refused/单纯timeout均不能单独证明出站deny；须结合真实internal=true、无第二接口/host publish及实际路由/安全失败原因判定。若不能可靠区分网络关门与目标不可用，报告EGRESS_UNPROVEN、阻塞消费出站隔离的真实执行，不冒充物理deny；不扩大为网络平台。owner在执行manifest固定两个无敏感探针目标、超时及判据，经QA/reviewer核后才运行。internal机制不抵抗宿主管理员。

##4. 实现值与责任交接

不得在本文虚构不存在源码行号、DDL或grant。runner实施owner（环境实例 `a984c685e81ea8ab8`）交付H状态/固定命令、资源UID/ID/网络/探针、复制与通道/清理、snapshot/hash及离线fake证据；业务/fixture作者由协调方具名后填入准确DDL/数据/角色GRANT（含SELECT FOR UPDATE、UPDATE/RETURNING、audit INSERT/sequence）及adapter/test binary源码hash、hook/ACK wrapper行号/hash。执行QA实例由协调方具名，独立核P03/04阶段及终态SQL映射、outcome/DTO/audit预期、权限和10s/30s；非作者reviewer核准确版本。任一实际消费槽位未填即该用例BLOCKED_RUNNER_BINDING，特别是U01/U02 seam不能靠环境owner代造。此补充不追加生产认证/proof、L2、其他DB或通用任务平台前置。

当前仅写此短补充，无控制器编码、环境启动、业务执行、旧runner修改、共享dev、凭据env、外部计费或commit/push。待原reviewer定点复核，不继承静态接受为真实CAS PASS。
