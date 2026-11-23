# GI-WO-040.01 前端执行门禁诊断（2026-11-21）

状态：`BLOCKED_TOOL_VALIDATOR`。这是诊断记录，不是实现完成、测试通过或工程验收。

## 实际观察

- 原前端作者实例 `a1a3dcdbf57c142e3` 恢复后确认：十文件候选继续冻结，未改设置、未重新执行命令、未启动验证。
- 已有拒绝发生于 `source /home/yuanhuan/.nvm/nvm.sh && nvm use '22.22.2' && node -v && npm -v`，工具在进入shell前以无法证明worktree边界为由拒绝；没有shell exit code。
-只读定位本机CLI入口，其真实文件为 `/home/yuanhuan/.npm-global/lib/node_modules/@anthropic-ai/claude-code/bin/claude.exe`。诊断性字节搜索在该已安装程序内发现相同的 `which can't be verified to stay inside the worktree` 和 `Run git directly with literal arguments` 文案。这证明程序包含对应内建诊断文案；未反编译或修改程序，不能据此宣称已定位内部完整调用链。
-仅解析用户settings的顶层键和hook事件名，不输出env或permission值。用户settings无hooks或worktree键；项目settings.json及settings.local.json不存在。未改任何配置。
- 已加载的配置参考没有提供允许worktree中的source/nvm通过该校验器、同时保持同一隔离边界的受支持开关。上述观察没有证实可在本会话内修复此限制。

##处理决定与边界

保留工具拒绝，不通过主会话、其它智能体、绝对路径Node、包装脚本、其它执行工具或关闭隔离来重新执行被拒动作。不将已经获得的业务测试授权误写为缺少用户授权，也不重复索要同一授权。

前端build、typecheck、11项离线测试仍为 `NOT_RUN`，不是FAIL或PASS；静态QA和review结论不升级为运行验收。Go既有离线结果不因本诊断扩大适用范围。

后续实际执行需要宿主提供保持隔离的受支持工具链初始化路径或修正校验器；当前未发生该修正。不得因本记录新增实现准入、变更registry/ledger/READY或声明生产闭环。

本次诊断命令均exit0；未触碰共享dev、数据库、凭据或外部计费服务，未commit/push、部署或发布。未新建提交；候选既有起点为 `5291ecd81c22c1c639e126c4aee85dd0a83551aa`。
