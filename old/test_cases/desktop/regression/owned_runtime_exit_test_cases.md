# 明确退出后台业务回归

| 场景 | 期望 | 用例或核验 |
| --- | --- | --- |
| 主窗口关闭且托盘模式关闭 | 先取消系统窗口关闭；核验完成才退出 | `TestWindowCloseIsCancelledWhileQuitIsRequested` |
| 重复 Quit，随后停止失败 | 只发起一次停止，保留窗口并允许重试；已经核验的阶段不重复执行 | `TestQuitWaitsForVerifiedStopAndRetriesOnlyFailedStages` |
| 受理已完成但网络应答丢失 | 用当前实例、进程代次和原请求编号核验结果 | `TestRuntimeClientStopsOnLostResponseWithMatchingResult` |
| 文件仍是旧的成功结果 | 新操作继续等待真实证据，超时后不退出 | `TestRuntimeClientRefusesOldSuccessForDifferentStop` |
| 原 core 失败并已离开 | 用户重试只激活控制实例，关联前次操作，阻止业务启动 | `TestRuntimeClientExplicitRetryStartsOnlyReplacementStop` |
| 已停止的后台与同次系统运行中的后台桌面 | 首次关闭不唤醒，显式重试只启动控制进程并取得本次证据 | `TestRuntimeClientExplicitRetryCreatesFreshStopWhenCoreAlreadyIdle` |
| 安装维护有进程且没有发现记录 | 明确打开会连接固定 socket，重试只在原进程已离开后激活，移动副本要核对应用标识且位于废纸篓外 | `TestRuntimeRestoreActivatesMacMaintenanceWithoutDiscovery`、`TestRuntimeRetryDuringMacMaintenanceChecksPreviousProcessGeneration`、`TestRuntimeMacStartVerifiesMovedBundleOutsideTrash` |
| LocalSystem 的旧 PID 暂时不可读取 | 在退出期限内轮询。确认进程退出后继续 | `TestRuntimeClientWaitsForInaccessibleProcessToExit`，Windows 隔离实测 |
| WebView 直接请求停止 RPC | 拒绝且请求不转发 | `TestWebViewCannotForwardRuntimeStop` |
| 主窗口关闭同时有文件预检或连接 | 停止新任务，等待已开始操作真实停止或返回超时 | `PrepareQuit` 与现有桌面服务回归 |
| 首次部署取消、没有服务注册和部署残留 | 完成桌面资源清理，无需向不存在的后台提交停止 | `TestRuntimeClientVerifiesFirstDeploymentCancellationWithoutActivation` 及安装态验收 |
| Dock 退出与系统注销取消 | 可核验 Dock 操作进入明确退出。Windows 注销取消不停止业务 | Cocoa 原处理器链回探针、`TestWindowsQuitGateConsumesOnlyCancelledEndSession` 及安装态验收 |
| 窗口关闭到托盘、更新退出、系统重启 | 分别保留现场业务、按更新交接、按开机策略恢复 | `TestDetachedRelaunchPassesMaintenanceArgumentSeparately` 及安装态设备 |
| Wails 业务绑定暴露退出准备 | 原生退出包函数不出现在三个服务对象的导出方法集 | `TestNativeQuitActionIsOutsideBoundServices` |
| Moonlight 已结束但本机确认会话曾失败 | 仅对支持编号的本机核心补发原请求。已核验核心停止后复用证明，无重复停止 Moonlight | `TestRetryDesktopAfterTransientSessionError`、`TestRetryDesktopWithOlderCoreRequiresVerifiedLocalStop` |
| 退出时手动更新仍在检查 | 取消已发起检查并等待结束，随后拒绝新检查或更新 | `TestClosingCancelsAndWaitsForManualUpdateCheck`、`TestClosingRefusesNewUpdateTasks` |
| 明确打开的恢复被拒绝，随后成功 | 主窗口显示实际错误，后续恢复成功清除提示 | `TestRuntimeRestorePublishesFailureAndClearsItWhenRunning`、Shell 外壳单元测试 |
