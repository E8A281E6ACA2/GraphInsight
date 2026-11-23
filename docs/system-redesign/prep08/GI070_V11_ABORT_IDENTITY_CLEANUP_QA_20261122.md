# GI070 V11真实预检失败、事后身份与清理独立QA

2026-11-22；实际QA `ae23cf539a777bbe9`；operator `ac55883b287504c82`，产物author namespace `a984c685e81ea8ab8`，接管 `graphinsight-0d`。只读核验，不运行资源。

## 精确输入

证据根 `/home/yuanhuan/projects/GraphInsight/.claude/worktrees/agent-a901819fbf4349c6a/docs/system-redesign/prep08/gi070-cas-l1-runner-20261122/runtime-ready-v11/`。

`takeover-cleanup-evidence/result.json`1475 bytes，实算SHA-256 `6d01a2171415c2e4c8814bf6e423568b5129b09f6ca7568fe21ce46f8cfa73d6`与交接一致。完整读取operator execution-result/safe-result-summary，SQL源、actor identity结果及37条actions安全输出。逐项核safe summary登记state/ledger/ACL/selfcheck文件SHA实际匹配。

**结论：CONFIRMED_V11_PRE_BUSINESS_IDENTITY_PREFLIGHT_ABORT / ACCEPT_BOUNDED_POSTFAILURE_READONLY_AND_EXACT_CLEANUP。** 原exit1及QUARANTINED_RETAINED不改，后3NOT_RUN、CAS0；事后只读字段和清理可以接受为本次独立证据，绝非原probe成功、O baseline或业务PASS。

## 实际诊断与事后SQL

原唯一真实argv绑定V11外部准入hash `f02e5688a76a8c228b269d520bc24183dae2b2112710ca7a215c28498da48a7f`。safe ledger核到固定T PGCheck exit1、GI070-DIAG-1 / PG_IDENTITY / IDENTITY_MISMATCH，严格投影rejected_count0，不是未分类DOCKER_EXIT。原raw stderr未归档、未输出不安全字段。该诊断只说明身份验证分支拒绝，不自行定位哪个字段。

本次事后取证SQL已归档且有执行前source记录：

- setup-readonly.sql900 bytes SHA `07523516162080a5703639091bba3f3234b8de9c9f7047964b53246a7c336fa5`；`ON_ERROR_STOP on; BEGIN READ ONLY`，读取数据库/setup身份/serveraddr/port/version_num/read_only、所有admin_configs批准列、所有admin_logs批准列、pg_stat_activity其他client backend谓词，最后COMMIT。
- actor-postfailure-identity.sql184 bytes SHA `7a8e412fbd405d4310afe612629da41e6bc5f0b5199deec4345a4a09a883fd17`；同BEGIN READ ONLY，固定current_database/user/inet_server_addr::text/port/server_version/read_only，COMMIT。

两SQL本轮实算匹配源记录；actions中setup与T exec均TCP/对应私有passfile路径、明确主机/库/角色、exit0/stderr空；stdout含BEGIN与COMMIT，actor结果与单独result逐字一致。未读取秘密值。与V10缺SQLstdin原文相比，这次具可取回SQL源码/摘要及对应输出，但不能追溯补V10。

setup结果：gi070_fixture/gi070_setup/127.0.0.1/32/5432/160016/on；target101keyword/v7/updated_byNULL，S102 rr f_k=60/v1及S103 fixture_marker=synthetic/v1，audit仅900 fixture_seed/fixture/details字符串{} /success；other_clients=[]。注意此SQL没有flags/updated_at/trace等所有合同列，未验证列不扩大；无O initial，不是完整before-after/digest。other_clients查询排除当前pid且限client backend，可据其域说明当时无其他client会话，不外推所有后台事务。

事后T身份为 `gi070_fixture|gi070_actor|192.168.16.2/32|5432|16.16|on`，确为同任务T角色新只读连接，不是setup代替actor，也不是原失败probe原字段重建。同SQL的inet::text带/32，与冻结Go identity验证使用net.ParseIP裸地址的要求存在明确表示风险；原safe PG_IDENTITY与该事后字段一致地支持调查此风险，**尚不能据新连接输出认定原probe唯一根因已经直接重放证实**。不放宽host/身份白名单，不自行修或重probe；新SQL host投影候选需另准确版本/独立离线测试与执行准入。

##终止、归属与精确清场

37条actions有utc/argv/exit/stdout/stderr。T/O top仅sleep，P为postgres；检查完整ID/name/run `adbc04d903559fb0a835c83f`/namespace标签后，先事后只读取证，再T stop、O stop、P stop均exit0且再inspect running=false；T/O exit137非业务成功，P退出结果仅终止事实。再逐个归属复核T/O/P rm0；网络members={}后rm0。每个容器明确No such container及同完整ID listing0/空，N明确notfound及exactIDlisting0/空，run标签卷listing0/空。足以核记录时点准确资源不存在/无本标签卷残留，不泛化未标卷/全宿主。

业务actor通道未开始，不将sleep终止当CAS任务收敛；临时任务passfile/PGDATA的容器tmpfs生命周期随停删结束，不作宿主内存/介质法证擦除。原state及exit保留，清理结果另记，无重试probe或suite记录。

## 边界与本轮动作

真实交付/selfcheck/DDL/角色/ACL阶段与诊断有记录；不等于PG-only gate成功、A1路由通过或双顺序/U01U02/audit事务通过。事后SQL只读事实不是原业务oracle。正式HTTP F-U01-03、生产闭环仍未验收，不能CLOSED。

本QA仅Read、python3 -I stdlib长度/hash/JSON关联断言，exit0；唯一新写本记录。不执行Docker/PG/network/probe/服务/浏览器，不读.env/凭据、不触共享dev、无安装/commit/push。交原reviewer核准确证据及根因链边界，不授权再运行。
