# 被控端设备信息提供者单元测试用例
> 测试代码：`apps/host-service/internal/hostinfo/` 下的 `provider_test.go`、`switcher_test.go`；daemon 装配测试在 `apps/host-service/internal/daemon/apiservers_test.go`
> 执行命令：`cd apps/host-service && go test -race ./internal/hostinfo/... ./internal/daemon/... -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| HI-001 | P0 | 组装转换后的快照 | 假 DisplayLister 两块显示器，假 EncoderSource 含 HEVC 10 位 | Refresh 后 GetHostInfo | displays、encoder 与 active_display_id（主屏）均为转换结果 | 与预计一致 | Pass | TestGetHostInfoReturnsConvertedDisplaysEncoderAndActiveDisplay |
| HI-002 | P0 | 请求路径不查询系统 | 已 Refresh 一次 | 连续调用 GetHostInfo 五次 | DisplayLister 只被调用一次 | 与预计一致 | Pass | TestGetHostInfoDoesNotQueryDisplaysOnRequestPath |
| HI-003 | P0 | 显示器变化才通知 | 订阅变化 | 首次刷新、无变化刷新、新增显示器后刷新 | 首次与变化各通知一次，无变化不通知 | 与预计一致 | Pass | TestRefreshDisplaysNotifiesOnlyWhenChanged |
| HI-004 | P0 | 查询失败保留结果 | 已有缓存 | DisplayLister 返回错误后刷新 | 缓存不变，不通知 | 与预计一致 | Pass | TestRefreshDisplaysKeepsPreviousResultOnFailure，异常 |
| HI-005 | P0 | 轮询触发通知 | Run 间隔 10 毫秒 | 修改假列表 | 无变化期间无通知，变化后收到通知，ctx 取消后 Run 返回 | 与预计一致 | Pass | TestRunPollsDisplaysAndNotifiesChange |
| HI-006 | P0 | serverinfo 不可达 | EncoderSource 的 QueryCodecModes 返回错误 | refreshEncoder | codecs 仅 H.264 且无 10 位 | 与预计一致 | Pass | TestRefreshEncoderFallsBackToH264WhenServerInfoUnreachable，异常 |
| HI-007 | P0 | 能力文件缺失 | QueryEncodeLimits 返回 ErrCapabilityUnavailable | refreshEncoder | limits 为 3840 x 2160 x 60，codecs 保持 | 与预计一致 | Pass | TestRefreshEncoderUsesFourKSixtyWhenCapabilityFileMissing，异常 |
| HI-008 | P0 | 编码器变化才通知 | 订阅变化 | 刷新三次，第三次修改格式 | 首次与变化通知，无变化不通知 | 与预计一致 | Pass | TestRefreshEncoderNotifiesOnlyWhenChanged |
| HI-009 | P1 | 默认来源解析 | 假 serverinfo 与临时能力文件 | QueryCodecModes、QueryEncodeLimits | 解析掩码与能力文件 | 与预计一致 | Pass | TestSunshineEncoderSourceParsesServerInfoAndReadsCapabilityFile |
| HI-010 | P1 | 默认来源错误 | Sunshine 未运行、serverinfo 失败、没有路径 | QueryCodecModes、QueryEncodeLimits | 返回错误或 ErrCapabilityUnavailable | 与预计一致 | Pass | TestSunshineEncoderSourceReportsErrors，异常 |
| HI-011 | P0 | 切换到存在的显示器 | 两块显示器，当前主屏 | SwitchDisplay("2") | 调用 SetOutputName("2")，active_display_id 变为 2，通知一次 | 与预计一致 | Pass | TestSwitchDisplayAppliesOutputAndUpdatesActiveDisplay（switcher_test.go） |
| HI-012 | P0 | 切换到不存在的显示器 | 两块显示器 | SwitchDisplay("9") | 返回 ErrDisplayNotFound，不调用 SetOutputName | 与预计一致 | Pass | TestSwitchDisplayReturnsNotFoundForUnknownDisplay，异常 |
| HI-013 | P0 | 与当前相同直接成功 | 当前为主屏 | SwitchDisplay("1")，再连续两次切到 2 | 相同时不调用 SetOutputName 也不通知，重复切换只调用一次 | 与预计一致 | Pass | TestSwitchDisplaySucceedsWithoutRestartWhenSame |
| HI-014 | P1 | SetOutputName 失败 | 假控制器返回错误 | SwitchDisplay("2") | 返回错误，active_display_id 保持原值 | 与预计一致 | Pass | TestSwitchDisplayKeepsStateWhenOutputFails，异常 |
| HI-015 | P0 | 会话外上报主屏 | 已切换到显示器 2 | 会话检查函数先返回 true 再返回 false | 会话中为 2，会话外为主屏 | 与预计一致 | Pass | TestActiveDisplayIsPrimaryOutsideSession |
| HI-016 | P0 | 显示器被拔掉后切回主屏 | 当前串流显示器为 2 | 列表只剩显示器 1 后刷新 | 调用 SetOutputName("1")，active_display_id 为 1，只通知一次 | 与预计一致 | Pass | TestRemovedStreamDisplayFallsBackToPrimaryAndNotifiesOnce |
| HI-017 | P1 | 防窥模式保持未实现 | 无 | SetPrivacyMode | 返回 ErrPrivacyModeUnimplemented | 与预计一致 | Pass | TestSetPrivacyModeStaysUnimplemented |
| HI-018 | P0 | daemon 输出显示器控制器 | 实例为空、不支持切换、支持切换 | SetOutputName | 分别返回 errSunshineNotRunning、errOutputUnsupported、转发到实例 | 与预计一致 | Pass | TestStreamOutputControllerRoutesToSunshineInstance（apiservers_test.go） |
| HI-019 | P1 | 未配置 Sunshine 的装配 | Options 没有 Sunshine 二进制 | newProvider | 不创建切换器，编码器为仅 H.264 与 4K 60 fps | 与预计一致 | Pass | TestNewProviderSkipsSwitcherWithoutSunshine |
| HI-020 | P1 | 配置 Sunshine 的装配 | Options 配置二进制，Sunshine 未启动 | newProvider 后 Refresh | 创建切换器，编码器降级为仅 H.264 | 与预计一致 | Pass | TestNewProviderBuildsSwitcherAndEncoderSourceWithSunshine |
| HI-021 | P0 | 输出名按平台转换 | 无 | resolveOutputName 传入 macOS 十进制、macOS 非数字、Windows 带设备 ID、Windows 缺设备 ID、Windows 设备 ID 格式错误、其他系统 | 合法值返回，Windows 返回 DeviceID 而不是 GDI 名称，macOS 非数字与 Windows 缺失或格式错误返回 ErrOutputNameUnsupported | 与预计一致 | Pass | TestResolveOutputNameFollowsPlatformFormat（switcher_test.go），异常 |
| HI-022 | P0 | Windows 缺设备 ID 时不改配置 | 平台为 windows，显示器 ID 为 GDI 名称且没有 DeviceID | SwitchDisplay 到该显示器 | 返回 ErrOutputNameUnsupported，不调用 SetOutputName，active_display_id 保持主屏 | 与预计一致 | Pass | TestSwitchDisplayOnWindowsRejectsDisplayWithoutDeviceIDWithoutTouchingSunshine，异常 |
| HI-023 | P0 | 重启换端口组后重建转发 | 实例报告新端口组，已有转发 | SetOutputName | 更新 actualSet，关闭旧转发，按新端口组重建 | 与预计一致 | Pass | TestStreamOutputControllerRebuildsForwardingWhenPortSetChanges（apiservers_test.go） |
| HI-024 | P1 | 端口组不变不重建转发 | 实例报告原端口组 | SetOutputName | 不关闭转发也不新建 | 与预计一致 | Pass | TestStreamOutputControllerKeepsForwardingWhenPortSetUnchanged |
| HI-025 | P0 | 切换失败后仍同步端口组 | 实例返回错误但已按回滚配置换了端口组 | SetOutputName | 返回错误，actualSet 更新为新端口组 | 与预计一致 | Pass | TestStreamOutputControllerSyncsPortSetEvenWhenRestartFails，异常 |
| HI-026 | P0 | Windows 切换到非主屏传设备 ID | 平台为 windows，显示器 ID 为 GDI 名称并带 DeviceID | SwitchDisplay(`\\.\DISPLAY2`) | SetOutputName 收到副屏 DeviceID，active_display_id 为 GDI 名称，通知一次 | 与预计一致 | Pass | TestSwitchDisplayOnWindowsPassesDeviceIDOfNonPrimaryDisplay |
| HI-027 | P0 | Windows 切回主屏传主屏设备 ID | 已切到副屏 | SwitchToPrimaryDisplay | SetOutputName 依次收到副屏与主屏的 DeviceID | 与预计一致 | Pass | TestSwitchToPrimaryDisplayOnWindowsPassesPrimaryDeviceID |
| HI-028 | P0 | Windows 串流显示器被拔掉切回主屏 | 已切到副屏 | 列表只剩主屏后轮询 | SetOutputName 收到主屏 DeviceID，active_display_id 回到主屏 | 与预计一致 | Pass | TestRecoverMissingDisplayOnWindowsPassesPrimaryDeviceID |
