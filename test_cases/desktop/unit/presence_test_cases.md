# 被控提示、托盘与登录项单元测试用例
> 测试代码：`apps/desktop/internal/presence/`、`apps/host-service/internal/cleanup/users_test.go`、`apps/installer/internal/teardown/`、`apps/installer/internal/winsys/`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test -race ./internal/presence/...`，`cd apps/host-service && go test -race ./internal/cleanup/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PR-001 | P0 | 会话开始创建一次提示条且参数正确 | 假窗口工厂 | 一次有会话状态 | 创建 1 个窗口，URL 为 `/#/control-banner`，360 x 44，置顶、无边框、不出现在任务栏 | 与预计一致 | Pass | TestBannerCreatesWindowOnceWithRequiredSpec（`banner_test.go`） |
| PR-002 | P0 | 首次位置在主显示器顶部居中 | 工作区 1920 宽，Y 起点 25 | 一次有会话状态 | X 为 780，Y 为 33 | 与预计一致 | Pass | TestBannerFirstPositionIsTopCenterOfPrimaryScreen |
| PR-003 | P0 | 重复开始事件不重复创建 | 已有同会话编号的窗口 | 再次收到同编号有会话状态 | 窗口数仍为 1 且未关闭 | 与预计一致 | Pass | TestBannerDuplicateStartEventDoesNotCreateAnotherWindow |
| PR-004 | P0 | 会话结束关闭窗口 | 已有窗口 | 无会话状态 | 窗口已关闭 | 与预计一致 | Pass | TestBannerClosesWindowWhenSessionEnds |
| PR-005 | P0 | 会话进行中关闭请求被拒绝 | 已有窗口 | 模拟用户请求关闭 | 窗口保持打开 | 与预计一致 | Pass | TestBannerRejectsCloseRequestWhileSessionActive |
| PR-006 | P1 | 无窗口时收到无会话状态 | 无窗口 | 无会话状态 | 不创建、不报错 | 与预计一致 | Pass | TestBannerEndWithoutWindowDoesNothing |
| PR-007 | P1 | 拖动后的位置在下个会话保留 | 窗口被拖到 (100, 200) | 会话结束后新会话开始 | 新窗口创建在 (100, 200) | 与预计一致 | Pass | TestBannerKeepsDraggedPositionForNextSession |
| PR-008 | P1 | 会话编号变化时替换窗口 | 编号 1 的窗口在位置 (300, 40) | 直接收到编号 2 的有会话状态 | 旧窗口关闭，新窗口创建在 (300, 40) | 与预计一致 | Pass | TestBannerReplacesWindowWhenSessionChangesWithoutEndEvent |
| PR-009 | P2 | 取不到屏幕工作区 | 工作区为零值 | 有会话状态 | X 为 0，Y 为 8，不出现负坐标 | 与预计一致 | Pass | TestBannerFallsBackToOriginWhenScreenUnknown |
| PR-010 | P0 | 安装托盘显示空闲图标且断开菜单禁用 | 假托盘 | Install | 图标为空闲图标，断开菜单不可用，处理函数已提供 | 与预计一致 | Pass | TestTrayInstallShowsIdleIconWithEndSessionDisabled（`tray_test.go`） |
| PR-011 | P0 | 会话开始与结束切换图标 | 已安装托盘 | 有会话状态再无会话状态 | 先切到有会话图标并启用断开菜单、提示含控制端名称；再切回空闲图标并禁用 | 与预计一致 | Pass | TestTraySwitchesIconWithSessionState |
| PR-012 | P2 | 控制端名称为空 | 无 | 有会话状态但名称为空 | 提示文字为 DeskLink | 与预计一致 | Pass | TestTrayTooltipWithoutClientNameShowsAppName |
| PR-013 | P0 | 有会话时点击断开调用一次 EndActiveSession | 有会话 | EndSession | 假会话结束对象被调用 1 次 | 与预计一致 | Pass | TestTrayEndSessionCallsEnderOnceWhenSessionActive |
| PR-014 | P0 | 无会话时点击断开不调用 | 无会话 | EndSession | 调用 0 次 | 与预计一致 | Pass | TestTrayEndSessionDoesNothingWithoutSession |
| PR-015 | P1 | 会话结束后点击断开不调用 | 先有会话后结束 | EndSession | 调用 0 次 | 与预计一致 | Pass | TestTrayEndSessionDoesNothingAfterSessionEnded |
| PR-016 | P1 | 结束会话失败不崩溃 | 假会话结束对象返回错误 | EndSession | 不 panic，仍只调用 1 次 | 与预计一致 | Pass | TestTrayEndSessionFailureDoesNotPanic |
| PR-017 | P1 | 内嵌图标是两张不同的 PNG | 无 | LoadTrayIcons | 两个图标都以 PNG 签名开头且内容不同 | 与预计一致 | Pass | TestLoadTrayIconsReturnsDistinctPNGImages |
| PR-018 | P0 | 关闭到托盘开启时只隐藏 | isCloseToTray 为 true | 关闭请求 | 取消关闭，隐藏 1 次，不退出 | 与预计一致 | Pass | TestCloseToTrayHidesWindowWithoutQuitting（`window_test.go`） |
| PR-019 | P0 | 关闭到托盘关闭时退出 | isCloseToTray 为 false | 关闭请求 | 不取消关闭，退出 1 次，不隐藏 | 与预计一致 | Pass | TestCloseWithoutCloseToTrayQuitsApplication |
| PR-020 | P0 | 设置变更立即生效 | 初始开启 | ApplySettings 改为关闭再改回开启，分别关闭 | 变更后的第一次关闭请求按新值处理 | 与预计一致 | Pass | TestSettingsChangeTakesEffectOnNextClose、TestSettingsChangeBackToCloseToTrayHidesAgain |
| PR-021 | P0 | 托盘退出不被关闭到托盘拦截 | isCloseToTray 为 true | Quit 后关闭请求 | 退出 1 次，关闭请求放行，不隐藏 | 与预计一致 | Pass | TestQuitFromTrayIsNotInterceptedByCloseToTray |
| PR-022 | P1 | 显示主窗口 | 无 | ShowMainWindow | 窗口显示 1 次 | 与预计一致 | Pass | TestShowMainWindowShowsWindow |
| PR-023 | P0 | 后台启动是否显示主窗口 | 无 | 普通启动、后台启动 | 普通启动显示，后台启动不显示 | 与预计一致 | Pass | TestShouldShowMainWindow |
| PR-024 | P0 | macOS 写入 plist 且含 --background | 临时 HOME | Register | `Library/LaunchAgents/com.desklink.desktop.plist` 含 Label、可执行文件路径、`--background`、RunAtLoad | 与预计一致 | Pass | TestLaunchAgentRegistrarWritesPlistWithBackgroundArg（`loginitem_test.go`） |
| PR-025 | P0 | 重复注册不重复写入 | 已注册，文件时间回拨 1 小时 | 再次 Register | 文件修改时间不变 | 与预计一致 | Pass | TestLaunchAgentRegistrarIsIdempotent |
| PR-026 | P1 | 路径变化时覆盖 | 已注册 | 用新路径 Register | plist 含新路径，不含旧路径 | 与预计一致 | Pass | TestLaunchAgentRegistrarRewritesWhenExecutablePathChanged |
| PR-027 | P1 | 路径含 XML 特殊字符 | 无 | 路径含 `&`、`<`、`>` | 转义写入 | 与预计一致 | Pass | TestLaunchAgentRegistrarEscapesXMLInPath |
| PR-028 | P1 | 空路径与目录不可写 | 无 | 路径为空；HOME 是普通文件 | 分别返回 ErrExecutablePathEmpty、写入错误 | 与预计一致 | Pass | TestLaunchAgentRegistrarRejectsEmptyExecutablePath、TestLaunchAgentRegistrarReturnsErrorWhenHomeNotWritable |
| PR-029 | P0 | Windows 写入 Run 值 | 假注册表 | Register | `DeskLink` 值为 `"<exe>" --background`，写入 1 次 | 与预计一致 | Pass | TestRunKeyRegistrarWritesQuotedCommandWithBackgroundArg |
| PR-030 | P0 | Run 值重复注册不重复写入 | 已注册 | 再次 Register | 写入次数仍为 1；路径变化时再写 1 次 | 与预计一致 | Pass | TestRunKeyRegistrarIsIdempotent、TestRunKeyRegistrarUpdatesWhenPathChanged |
| PR-031 | P1 | 注册表读写失败 | 假注册表返回错误 | Register | 返回错误 | 与预计一致 | Pass | TestRunKeyRegistrarReturnsStoreErrors |
| PR-032 | P0 | 开发构建跳过同步 | 版本 `0.0.0-dev` 与 `dev` | SyncLoginItem 开启与关闭 | 不调用 Register 与 Unregister | 与预计一致 | Pass | TestSyncLoginItemSkipsDevBuild |
| PR-033 | P0 | 注册或移除失败只记日志 | 注册器返回错误 | SyncLoginItem 开启与关闭 | 不 panic，不影响调用方 | 与预计一致 | Pass | TestSyncLoginItemFailureOnlyLogsAndDoesNotPanic |
| PR-034 | P0 | 开关决定注册或移除、无注册器跳过 | 版本 1.0.0；注册器为空 | SyncLoginItem 开启；关闭 | 开启时 Register 1 次，关闭时 Unregister 1 次；空注册器不 panic | 与预计一致 | Pass | TestSyncLoginItemRegistersWhenEnabled、TestSyncLoginItemUnregistersWhenDisabled、TestSyncLoginItemWithoutRegistrarIsNoop |
| PR-035 | P1 | 解析 --background 参数与开发版本判断 | 无 | 多组参数与版本 | 仅精确匹配 `--background`；`dev` 与 `-dev` 后缀为开发版本 | 与预计一致 | Pass | TestParseBackgroundArg、TestIsDevVersion |
| PR-036 | P0 | Start 安装托盘、关闭处理并按默认设置移除登录项 | 全部假依赖，开机自启关闭 | Start | 托盘安装 1 次，空闲图标，关闭与重新打开处理函数已登记，不注册且 Unregister 1 次，登记 1 个会话监听方 | 与预计一致 | Pass | TestStartInstallsTrayAndRemovesLoginItemByDefault（`presence_test.go`） |
| PR-036A | P0 | 开机自启开启时 Start 注册登录项 | isLaunchAtLogin 为 true | Start | Register 1 次，不调用 Unregister | 与预计一致 | Pass | TestStartRegistersLoginItemWhenLaunchAtLoginEnabled |
| PR-036B | P0 | 移除 plist 与 Run 值 | 已注册 | Unregister 两次 | 登录项不存在，第二次也返回 nil；Run 值删除失败返回错误 | 与预计一致 | Pass | TestLaunchAgentRegistrarUnregisterRemovesPlist、TestRunKeyRegistrarUnregisterDeletesRunValue、TestRunKeyRegistrarUnregisterReturnsStoreError（`loginitem_test.go`） |
| PR-037 | P1 | 缺少依赖 | Options 为空 | NewPresence | 返回 ErrOptionsIncomplete | 与预计一致 | Pass | TestNewPresenceRejectsIncompleteOptions |
| PR-038 | P0 | 会话状态同时驱动提示条与托盘 | 已 Start | 会话开始再结束 | 提示条创建后关闭，托盘断开菜单先启用后禁用 | 与预计一致 | Pass | TestSessionStartAndEndDriveBannerAndTray |
| PR-039 | P0 | 设置保存后关闭行为立即变化 | 已 Start，开启关闭到托盘 | 关闭请求，保存为关闭，再关闭请求 | 第一次隐藏，第二次退出 | 与预计一致 | Pass | TestSettingsChangeAfterStartAppliesToWindowClose |
| PR-040 | P1 | Dock 重新打开与托盘打开显示主窗口，托盘退出 | 已 Start | 触发两个处理函数与托盘退出 | 显示 2 次；退出 1 次且后续关闭放行 | 与预计一致 | Pass | TestReopenAndTrayOpenShowMainWindow、TestTrayQuitQuitsEvenWhenCloseToTrayEnabled |
| PR-041 | P0 | 开发构建 Start 不改动登录项 | 版本 0.0.0-dev | Start | 不注册也不移除 | 与预计一致 | Pass | TestStartSkipsLoginItemForDevBuild |
| PR-042 | P0 | 清理删除每个用户的登录项 plist | 两个用户都有 plist 与无关 plist | removeUserData | 登录项 plist 被删除，无关 plist 保留，无失败 | 与预计一致 | Pass | TestRemoveUserDataDeletesLoginItemPlistOfEveryUser（`apps/host-service/internal/cleanup/users_test.go`） |
| PR-043 | P0 | 登录项 plist 不存在不报错 | 用户目录没有 plist | removeUserData | 无失败记录 | 与预计一致 | Pass | TestRemoveUserDataWithoutLoginItemPlistReportsNoFailure |
| PR-044 | P0 | 卸载删除当前用户与其他已加载用户的 Run 值 | 两个用户配置单元都有 DeskLink 值 | teardown.Run | 两处值都被删除，无残留 | 与预计一致 | Pass | TestRunRemovesEverythingWhenNotKeepingData（`apps/installer/internal/teardown/teardown_test.go`）、TestRegistryDeletesUserRunValueFromEveryHive（`winsysfake`） |
| PR-045 | P0 | Run 值不存在时卸载不报错 | 没有 Run 值 | teardown.Run | 无残留 | 与预计一致 | Pass | TestRunSucceedsWhenDesktopRunValueDoesNotExist（`leftover_test.go`） |
| PR-046 | P1 | Run 值删除失败时记残留且卸载项仍被删除 | 注入 registry.delete-user-run 错误 | teardown.Run | 残留 `登录项 DeskLink` 含手动操作，卸载项已删除 | 与预计一致 | Pass | TestRunReportsDesktopRunValueLeftoverWhenDeleteFails |
| PR-047 | P1 | 仅用户配置单元名被识别 | 用户 SID、_Classes、系统 SID、空串 | isLoadedUserHiveName | 只有用户 SID 为 true | 与预计一致 | Pass | TestIsLoadedUserHiveName（`apps/installer/internal/winsys/winsys_test.go`） |

## 未覆盖
- Wails 适配器（`WailsBannerFactory`、`WailsTrayView`、`WailsMainWindow`）与 Windows 注册表实现需要真实窗口系统与注册表，只做编译检查，手工验证项待补充到 `test_cases/desktop/manual/`。
- Windows 注册表真实实现 `DeleteUserRunValue` 只在 Windows 提权环境跑 `winsys_windows_test.go`，本机只做 `GOOS=windows` 编译与 vet。
