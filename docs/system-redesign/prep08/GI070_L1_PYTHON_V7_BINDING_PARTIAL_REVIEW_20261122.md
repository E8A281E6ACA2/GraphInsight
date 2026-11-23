# GI070 Python V7绑定增量部分复核与冻结身份差异

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。只读，不执行准入或资源。

准确根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v7/`。

- inputs.py4487 bytes / `cad1e7c8ae94c956b3795b0ea2b43bc649c9c2649832be9116f261a761788849`，与交接一致。
- admission.py6345 bytes / `b1ceea117bb498695a82223cc14ec319e6de764b62f3a58ae3e26a00d961ceaa`，与交接一致。
- **runner当前实测32193 bytes / `f1297b83a0f70cb92b8f4bbb2d1c9f1b8761749d3ab1ee6d1bc3cb3d0f27ce1a`，不是交接32341 / `48b208ebc2a76724e51e4b2f618d480ea7d4d137381863a89d9334b91787b7e3`。** 已通知协调方，未自行认定哪个版本正确或要求覆盖旧源。当前未找到所述PG artifact pre-rm，不核其缺失分支或假称已审交接runner。

**结论：PARTIAL_REQUEST_CHANGES；原A6两项有明显实质改进，但当前不能完整核销/执行。** 原作者66 fake不预设通过，待准确冻结确认及以下剩余修订。

交付前协调方明确纠正并确认作者已停写：当前32193/f1297b...才是实际冻结，48b...是移除非必需pre-rm前的历史交接；inputs/admission未变。本报告全程读取的runner即32193当前版本，没有读取或混用48b版本。删除非必需pre-rm不改变既定可信binary“本次命令成功+完整connected后才读artifact”门，不作为新放宽或独立缺陷。以下read/hash及required/build问题仍适用于准确当前组合，需新V8修，不在V7边审边改。

##A6-1：数据快照解决大部分原路径消费，但准入元数据read/hash仍分离

inputs.load_bound一次read bytes并hash、snapshot为binary/fixture/config/schema和source逐对象复制私有0700根下0444/0555，返回重定向的执行路径；批准fixture原路径在返回后换字节不会直接影响快照。这是原独立FAIL的正确修复方向，不因snapshot引入宿主私有写就当真实资源执行。

然而admission:26–41,78–98仍read(path)解析一次，另digest(path)再读取；ref先read后hash，validate_runtime又read。批准文件/suite/runtime的**实际解析对象与hash认证的bytes仍可能不是同一版本**。例如suite先解析含不同execution_root的瞬时版本，随后换回批准hash字节，suite_sha检查可通过但对象来自先前版本。下游runtime同样可先解析非批准配置再核另一bytes，snapshot只冻结了已接受m引用内容，不能反向修复其来源认证。

最小修订：所有hash-bound JSON（approval、suite、runtime、UID等）用一次load_bound得到准确bytes再严格parse；返回解析对象及必要已核bytes，不在ref后另read。approval自身按CLI pin核hash后再解析。工程记录hash不是在另一时间验证“这个路径曾有正确内容”。补两个可控read替换反例，保持原路径swap反例，不需要敌对宿主/root防护或真实psql。

##A6-2：required/build组合增强，但新Go文件不能被分类清单漏掉

inputs.build_binding核准确record字段、required类别/path、各source map、组合digest及binary hash对应、fixture hash相同，原“任意test.py即可通过”应被拒绝。外部构建record仍是工程真实性输入，不自造编译完成证明。

REQUIRED当前未列GoV4新实际执行body `gi070_fixture_files_test.go`，该文件实现公开privateFile/真实store；也未约束record必须覆盖编译整个adminstore包及其本地依赖全部执行源码。files列表允许额外源是对的，但只有required基础集合不等完整构建闭包。准确源/构建manifest需要由批准记录绑定且外部review完整清单，不允许以少数required就称全部编译来源。建议最小加入当前明确消费的files实现类别，且build record直接绑定完整已验归档source列表/组合（允许既有测试/本地依赖自然存在），不要为此新增重建平台或将每个未来文件变生产合同。

##快照交付注意

snapshot当前在验证成功后创建于execution parent的私有目录，不自动清理失败中途快照；内容无秘密，需归档定位及任务私有失败回收，不能prune他人目录。source map复制后build_binding又读取原路径，若期间有源变化应拒绝且不构造Transport，方向fail closed；实际执行必须不再解析copy中仍指原路径的build_binding来绕回原源。具体runner身份未确认，本次不声称已检查完整执行调用链或预删除固定路径。

无真实工程批准/UID证据仍NOT_READY；本review不提供APPROVED记录，不把私有snapshot/hash当用户授权。联合真实运行仍需准确Go/Python版本、ACL/路由/PG正对照及最终化门。

本次Read inputs/admission、rg runner定位及python3 -I摘要，exit0；reviewer测试0项，无编译/SQL/网络/Docker/服务/浏览器、凭据env、共享dev、安装、commit/push。真实栈未取证、生产未验收。仅新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V7_BINDING_PARTIAL_REVIEW_20261122.md`，未改被审源/QA。
