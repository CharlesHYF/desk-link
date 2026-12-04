# desk-link 后台服务单元测试用例
> 测试代码：`apps/host-service/internal/daemon/daemon_test.go`、`options_test.go`
> 执行命令：`cd apps/host-service && go test ./... -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| HS-001 | P0 | 取消 ctx 后服务退出 | 假节点 | 启动 Run 后取消 ctx | 2 秒内返回 nil，日志含"desk-link 服务已启动"与"desk-link 服务已停止" | 与预计一致 | Pass | - |
| HS-002 | P0 | 停止时关闭 tailnet 节点 | 假节点 | 启动 Run 后取消 ctx | 节点 Start 与 Stop 各调用一次 | 与预计一致 | Pass | TestRunStopsWhenContextCanceled |
| HS-003 | P0 | 配置与日志传给节点 | 假节点工厂 | Run 传入设备名与状态目录 | 工厂收到相同配置，Logger 为 Run 的 logger | 与预计一致 | Pass | TestRunPassesConfigAndLoggerToTailnetNode |
| HS-004 | P0 | 状态事件写日志且不含登录链接 | 假节点推送 needs-login、AuthURL、登录完成、running、错误 | Run | 日志含状态、"tailnet 需要登录"、"tailnet 登录完成"与错误文案，不含登录链接 | 与预计一致 | Pass | TestRunLogsTailnetStateWithoutLoginURL |
| HS-005 | P0 | 创建节点失败 | 工厂返回错误 | Run | 返回包装错误，文案含"创建 tailnet 节点失败" | 与预计一致 | Pass | TestRunReturnsErrorWhenNodeCreationFails |
| HS-006 | P0 | 启动节点失败 | 节点 Start 返回错误 | Run | 返回包装错误，不调用 Stop | 与预计一致 | Pass | TestRunReturnsErrorWhenNodeStartFails |
| HS-007 | P1 | 订阅状态失败 | 节点 WatchState 返回错误 | Run | 返回包装错误，已启动的节点被停止 | 与预计一致 | Pass | TestRunStopsNodeWhenWatchStateFails |
| HS-008 | P1 | 停止节点失败 | 节点 Stop 返回错误 | 取消 ctx | Run 仍返回 nil，日志含"停止 tailnet 节点失败" | 与预计一致 | Pass | TestRunLogsStopFailureAndStillReturnsNil |
| HS-009 | P1 | 事件流提前结束 | 节点关闭事件 channel | Run | ctx 取消前不退出，取消后返回 nil | 与预计一致 | Pass | TestRunWaitsForCancelWhenEventStreamEnds |
| HS-010 | P0 | 环境变量覆盖默认配置 | 设置 DESKLINK_DATA_DIR 与 DESKLINK_HOSTNAME | DefaultOptions | 状态目录为数据目录下的 tailnet，设备名取环境变量 | 与预计一致 | Pass | options_test.go |
| HS-011 | P1 | 设备名默认取电脑名 | DESKLINK_HOSTNAME 为空 | DefaultOptions | 设备名等于 os.Hostname | 与预计一致 | Pass | options_test.go |
| HS-012 | P2 | 数据目录系统默认位置 | 未设置 DESKLINK_DATA_DIR | getDataDir | macOS 为 /Library/Application Support/DeskLink，Windows 为 ProgramData 下的 DeskLink | 与预计一致 | Pass | options_test.go |
