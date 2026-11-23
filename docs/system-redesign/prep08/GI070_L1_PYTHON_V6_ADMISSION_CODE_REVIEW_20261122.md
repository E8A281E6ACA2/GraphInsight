# GI070 Python V6执行准入接线非作者代码审查

2026-11-22；reviewer实际实例 `a89cc828af8aa0212`，作者 `a984c685e81ea8ab8`。只读，不启动真实资源。

根 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/revision-live-v6/`。

|文件|bytes|SHA-256|
|---|---:|---|
|runner.py|32166|4d27d5f1b3cd3839e08e5c06166a659d2da0a2acd099e5b09dd0871a6deed960|
|admission.py|6192|dbee6f616f05185f6d06d35d147c834c152c828e553b5bf3743a241c5348832c|
|test_admission.py|4995|b0a6df1356cebc78aab71b374100b55f21f670f04870cca480f6d14740f6bf30|

本次完整Read admission/测试源、runner激活段及摘要实算。**结论：REQUEST_CHANGES_FOR_EXECUTION_BINDING；不得生成实际执行批准记录或启动suite。** 当前入口比V5具体，固定四会话/Transport/oracle、明确hash-pinned外部工程决定及无批准早拒方向正确，作者61 fake PASS不等完整接线验证。

##A6-1 P1：校验的字节与随后使用字节不一致，存在执行绑定TOCTOU

admission.read先解析文件，ref/validate_suite随后另读digest；runtime/config也分别read/hash，未对同一bytes核hash后再解码。runner.run_suite/Session还重新从可替换路径读取binary_manifest，bootstrap先hash fixture，待创建/启动四资源及binary准备后才Path(fixture).read_bytes交psql，copy_binary亦hash路径后再由docker cp读取。readonly只检查文件写位，不限制父目录可替换或运行中chmod；这不是不可变输入证明。

具体反例：已准fixture hash检查通过后、P/T/O创建期间替换fixture路径内容，bootstrap交psql的就是新SQL，原批准hash未覆盖；或准入文件解析旧内容后hash新内容，校验所引用hash与真正消费内容可分离。不能声称“篡改零Docker”覆盖该窗口。

最小修订：每个JSON ref一次读取bytes，先对这些bytes核批准hash再严格解码；冻结私有只读执行快照（批准源文件/fixture/config/binary等）并从该快照消费，不从原可替换路径重复读。fixture把已核bytes直接送固定stdin；binary复制从已绑定私有快照，复制后hash仍保留。执行前完成四套快照/核验再构造Transport；遇快照/源变化零Docker。不是要求抵抗宿主root，只消除普通并行作者/文件替换导致误运行。补可控读/替换时点的fake，不能只改approval字符串或只在prepare里多hash一次。

##A6-2 P2：source_binding只需任意非空字典，不能自动证明准确Go组合来源

admission:62–65只核每个任意路径hash，无必要源码集合/组合manifest映射；作者test_admission用test文件自身作source_binding即可完全通过。approval.source_hashes只覆盖当前Python非test源，并不把binary构建来源/Go adapter/driver/observer/DDL与具体已验归档关联起来。因此当前strict validation“通过”只能说明批准文档引用了一些源，不能说明四套完整source-fixture绑定已验证。

最小修订：runtime引用准确已review的联合源码/构建manifest，核必要固定Go文件集合、各hash及binary hash/构建来源对应关系；不要求运行不存在构建器或生产签名系统。若这一步明确由外部工程批准者人工验manifest承担，需在批准记录schema中精确绑定该构建/源码manifest并使runner验证该引用，而不是用任意非空source_binding自称完成。测试补漏driver/换observer、binary归档不匹配、仅test.py source map等拒绝；受批准完整fixture引用不得被省略。

##范围与责任边界

- activation在validate_suite返回前不构造Transport，缺文件/错误hash/PENDING及篡改runtime的已有测试确实验证早拒；但只覆盖静态输入变异，不代A6-1竞态。
- execution_root不存在、四种mode/round/winner/run唯一、UID OBSERVED准确image、固定库/角色、error全集/A1范围、证据schema与角色分离已有明确检查。UID JSON字样本身是外部证据输入，不是runner独立观测；必须有可取回实际预检来源，不由fake记录自批。
- 外部批准path+hash是可信工程输入，不是密码学身份验证。调用者可自造同结构文件不代表获用户授权；本runner不得自行生成批准，本review也不提供APPROVED记录。工程方应绑定真实QA/reviewer结论和批准实例，不以validator接受合成fixture视为真授权。
- private binary0555等readonly要求合理，当前实际0775产物尚不就绪，合法任务私有副本应在准入前生成并hash；不可静默chmod他人工作产物。
- 固定oracle及finally保留继承原生命周期；源码/DDL/ACL/路由/镜像UID、PG-only公开artifact成功/失败旧证据防线仍需准确联合fake和获准真实预检，不能凭CLI存在就认为可跑。V5 cleanexec局部及V4 ACL局部接受不覆盖V6新gate。

##实际动作

Read、rg定位和python3 -I摘要，exit0；reviewer测试0项，无构建/SQL/网络/Docker/服务/浏览器/凭据env/共享dev/安装/commit/push。真实栈未取证，生产未验收。唯一新写 `/home/yuanhuan/projects/GraphInsight/docs/system-redesign/prep08/GI070_L1_PYTHON_V6_ADMISSION_CODE_REVIEW_20261122.md`；退原作者修，独立QA保留原期望及失败，新hash再核。
