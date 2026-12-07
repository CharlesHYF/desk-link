# DeskService 单元测试用例
> 测试代码：`apps/desktop/internal/deskservice/`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test -race ./internal/deskservice/`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DS-001 | P0 | 发现文件缺失 | 读取发现文件返回不存在 | GetLocalStatus | 返回 未连接到 DeskLink 后台服务，请确认服务已启动，不发起调用 | 与预计一致 | Pass | TestGetLocalStatusWithoutDiscoveryFileReturnsUnavailable、TestMissingDiscoveryFileOnDiskReturnsUnavailable（`client_test.go`） |
| DS-002 | P0 | Unauthenticated 后重读发现文件重试一次 | 第一份令牌返回 Unauthenticated，第二份成功 | GetLocalStatus | 读取两次发现文件，返回成功结果 | 与预计一致 | Pass | TestUnauthenticatedRereadsDiscoveryAndRetriesOnce（`client_test.go`） |
| DS-003 | P0 | 重试后仍失败 | 客户端一直返回 Unauthenticated | GetLocalStatus | 调用两次后返回未连接错误 | 与预计一致 | Pass | TestRetryableErrorAfterRetryReturnsUnavailable（`client_test.go`） |
| DS-004 | P1 | 连接被拒绝重试 | 第一次返回 Unavailable 包装的拨号失败 ECONNREFUSED | ListPeerLinks | 重读发现文件并重试成功 | 与预计一致 | Pass | TestConnectionRefusedRetriesOnce、TestPlainConnectionRefusedErrorIsRetryable（`client_test.go`） |
| DS-005 | P1 | 其他错误不重试 | 返回 Internal | GetLocalStatus | 原样返回，只调用一次 | 与预计一致 | Pass | TestOtherErrorsAreReturnedWithoutRetry（`client_test.go`） |
| DS-006 | P1 | 重试时发现文件已消失 | 第一次失败后发现文件不可读 | GetLocalStatus | 返回未连接错误，不再调用 | 与预计一致 | Pass | TestDiscoveryDisappearsDuringRetryReturnsUnavailable（`client_test.go`） |
| DS-007 | P1 | 客户端缓存 | 连续两次调用 | GetLocalStatus、ListPeerLinks | 只读取一次发现文件 | 与预计一致 | Pass | TestClientsAreCachedBetweenCalls（`client_test.go`） |
| DS-008 | P0 | NodeState 全部取值转换 | 全部枚举与越界值 | convertNodeState | starting、needs-login、needs-machine-auth、running、stopped，其余 unknown | 与预计一致 | Pass | TestConvertNodeState（`client_test.go`） |
| DS-009 | P0 | LinkKind 全部取值转换 | 全部枚举与越界值 | convertLinkKind | direct、relay、peer-relay、offline，其余 unknown | 与预计一致 | Pass | TestConvertLinkKind（`client_test.go`） |
| DS-010 | P1 | 系统名、步骤、失败原因转换 | 全部取值 | convertOS、convertStage、convertReason | 与契约取值一致，未知值为 unknown | 与预计一致 | Pass | TestConvertOS、TestConvertStage、TestConvertReason（`client_test.go`） |
| DS-011 | P0 | ListPeerLinks 无对端 | 服务返回空列表 | ListPeerLinks | 返回非 nil 空切片，序列化为 [] | 与预计一致 | Pass | TestListPeerLinksWithoutPeersReturnsEmptySlice（`client_test.go`） |
| DS-012 | P1 | 返回结构字段转换 | 完整节点与对端数据 | GetLocalStatus、ListPeerLinks | 字段逐项对应，os 取注入系统名转换 | 与预计一致 | Pass | TestGetLocalStatusConvertsFields、TestListPeerLinksConvertsFields、TestGetLocalStatusWithoutNodeUsesUnknownState（`client_test.go`） |
| DS-013 | P0 | JSON 字段名与事件名契约 | 序列化全部返回结构 | json.Marshal | 键名与契约一致，事件名常量与契约一致 | 与预计一致 | Pass | TestLocalStatusJSONFieldNames、TestEventJSONFieldNames、TestEventNameConstants（`client_test.go`） |
| DS-014 | P1 | 默认客户端对真实 ConnectRPC 服务可用 | httptest 服务加发现文件 | GetLocalStatus、ServiceStartup | 带令牌调用成功，节点状态流推送事件；令牌更新后重试成功 | 与预计一致 | Pass | TestDefaultClientsWorkAgainstRealServer、TestDefaultClientsRereadTokenAfterServiceRestart（`client_test.go`） |
| DS-015 | P1 | 数据目录解析 | 注入系统名与环境变量 | getDataDirIn、GetDataDir | 环境变量优先，Windows、macOS、其他系统各自规则，错误透传 | 与预计一致 | Pass | `datadir_test.go` |
| DS-016 | P0 | 每条流消息推送 node-state | 假流推送四条消息 | ServiceStartup | 按顺序推送四条 desk:node-state，载荷字段对应 | 与预计一致 | Pass | TestWatchEmitsNodeStateForEveryMessage（`watch_test.go`） |
| DS-017 | P0 | 流出错推送不可用并重连 | 第一次流出错，第二次正常 | ServiceStartup | 依次推送 node-state、isAvailable=false、isAvailable=true、node-state，等待 1 秒 | 与预计一致 | Pass | TestWatchStreamErrorEmitsUnavailableAndReconnects（`watch_test.go`） |
| DS-018 | P0 | 退避翻倍并以 10 秒封顶 | 连续七次建流失败 | ServiceStartup | 等待 1、2、4、8、10、10、10 秒，只推送一次不可用 | 与预计一致 | Pass | TestWatchBackoffDoublesAndCapsAtTenSeconds（`watch_test.go`） |
| DS-019 | P1 | 收到消息后退避重置 | 两次失败、一次带消息后断开 | ServiceStartup | 等待 1、2、1 秒 | 与预计一致 | Pass | TestWatchBackoffResetsAfterMessageReceived（`watch_test.go`） |
| DS-020 | P1 | 流正常结束与发现文件缺失 | 流立即结束；发现文件不可读后恢复 | ServiceStartup | 推送不可用，恢复后推送可用 | 与预计一致 | Pass | TestWatchNormalStreamEndEmitsUnavailable、TestWatchWithoutDiscoveryEmitsUnavailableThenRecovers（`watch_test.go`） |
| DS-021 | P0 | ServiceShutdown 后循环退出且不再推送 | 监视运行中 | ServiceShutdown 后继续推送消息 | 在限定时间返回，事件数与建流次数不再增加 | 与预计一致 | Pass | TestServiceShutdownStopsLoopAndSuppressesEvents、TestServiceShutdownDuringBackoffDoesNotEmit（`watch_test.go`） |
| DS-022 | P1 | 应用上下文取消与 panic | 取消启动 ctx；建流 panic | ServiceStartup | 循环退出；panic 被捕获，任务结束 | 与预计一致 | Pass | TestServiceStartupContextCancelStopsLoop、TestWatchLoopRecoversFromPanic（`watch_test.go`） |
| DS-023 | P0 | StartLogin 后第一个非空 authUrl 打开浏览器一次 | 监视运行中 | StartLogin 后依次收到空 authUrl、链接 a、链接 b | 浏览器只打开链接 a 一次；StartLogin 之前的链接不打开 | 与预计一致 | Pass | TestStartLoginOpensFirstAuthURLOnce（`service_test.go`） |
| DS-024 | P0 | OpenLoginPage | 已收到链接 a、b；未收到链接 | OpenLoginPage | 重新打开 b；没有链接时返回 还没有登录链接，请先点击登录 Tailscale | 与预计一致 | Pass | TestOpenLoginPageReopensLatestURL、TestOpenLoginPageWithoutURLReturnsError、TestOpenLoginPageReturnsBrowserError、TestOpenLoginPageWithoutBrowserReturnsError（`service_test.go`） |
| DS-025 | P1 | StartLogin 失败与 Logout | Login 失败；Logout 成功或失败 | StartLogin、Logout | 失败时不自动打开浏览器；Logout 成功清除链接，失败保留 | 与预计一致 | Pass | TestStartLoginFailureDoesNotArmBrowser、TestStartLoginWithoutServiceReturnsUnavailable、TestLogoutClearsLatestURL、TestLogoutFailureKeepsLatestURL（`service_test.go`） |
| DS-026 | P1 | SetRemoteControlAllowed | 传入 true、false | SetRemoteControlAllowed | 值原样转交，错误透传 | 与预计一致 | Pass | TestSetRemoteControlAllowedForwardsValue、TestSetRemoteControlAllowedReturnsError（`service_test.go`） |
| DS-027 | P0 | 作废：DeskService.OpenPermissionSettings 已删除，权限打开与检测统一经 setup.Service，见 apps/desktop/internal/setup 的测试 | macOS、Windows、Linux 与未知取值 | OpenPermissionSettings | macOS 两个取值打开对应隐私页，其余返回错误且不打开 | - | 作废 | TestOpenPermissionSettings、TestOpenPermissionSettingsReturnsBrowserError（`service_test.go`） |
| DS-028 | P0 | 连接进度与成功结束 | 未配对设备 | ConnectDevice | 依次推送 network、identity、pairing、streaming，再推送 isSuccess=true 并带设备名；已配对设备没有 pairing | 与预计一致 | Pass | TestConnectDeviceEmitsProgressAndSuccess、TestConnectDevicePairedSkipsPairingStage（`connect_test.go`） |
| DS-029 | P0 | 会话结束推送 session-ended | 连接成功后 Moonlight 退出 | 进程退出（正常与退出码非零） | 推送 desk:session-ended，退出错误写入 errorMessage，清理服务端会话，可再次连接 | 与预计一致 | Pass | TestConnectDeviceEmitsSessionEndedWhenMoonlightExits、TestConnectDeviceSessionEndedCarriesExitError（`connect_test.go`） |
| DS-030 | P0 | ConnectError 转为 reason 与 message | 服务端返回各失败原因 | ConnectDevice | stage、reason 对应，message 等于 ConnectError.Message | 与预计一致 | Pass | TestConnectDeviceMapsConnectErrors、TestConnectDevicePeerOfflineMessageText（`connect_test.go`） |
| DS-031 | P1 | Moonlight 错误与其他错误 | 配对被拒绝、无法启动、未知错误、启动器创建失败 | ConnectDevice | pairing-failed、moonlight-launch-failed、unknown，启动器创建失败推送 moonlight-launch-failed | 与预计一致 | Pass | TestConnectDeviceMapsMoonlightErrors、TestConnectDeviceUnexpectedErrorUsesUnknownReason、TestConnectDeviceRunnerCreationFailureEmitsLaunchFailed（`connect_test.go`） |
| DS-032 | P0 | 并发第二次调用 | 第一次连接阻塞；会话进行中；八个并发调用 | ConnectDevice | 后续调用返回 已有连接正在进行，并发时恰好一个成功 | 与预计一致 | Pass | TestConnectDeviceSecondCallReturnsBusy、TestConnectDeviceDuringSessionReturnsBusy、TestConnectDeviceConcurrentCallsAllowExactlyOne（`connect_test.go`） |
| DS-033 | P1 | 入参与发现文件校验 | 设备 ID 为空；发现文件不可读 | ConnectDevice | 返回对应错误，不推送事件，失败后不残留占用 | 与预计一致 | Pass | TestConnectDeviceRejectsEmptyDeviceID、TestConnectDeviceWithoutDiscoveryReturnsUnavailable（`connect_test.go`） |
| DS-034 | P0 | CancelConnect | 连接阻塞中 | CancelConnect | 推送 reason=cancelled，只推送一次，清理服务端会话，占用释放后可再次连接 | 与预计一致 | Pass | TestCancelConnectEmitsCancelledAndReleases、TestCancelConnectTwiceEmitsOnce（`connect_test.go`） |
| DS-035 | P1 | CancelConnect 无连接或已有会话 | 无连接；会话进行中 | CancelConnect | 返回 nil，不推送事件，不终止会话 | 与预计一致 | Pass | TestCancelConnectWithoutConnectionReturnsNil、TestCancelConnectDuringSessionDoesNothing（`connect_test.go`） |
| DS-036 | P0 | EndConnection | 会话进行中；无会话；连接中；清理失败 | EndConnection | 终止 Moonlight 并推送 session-ended；无会话与连接中返回 nil；清理失败返回错误 | 与预计一致 | Pass | TestEndConnectionStopsSessionAndEmitsSessionEnded、TestEndConnectionWithoutSessionReturnsNil、TestEndConnectionWhileConnectingReturnsNil、TestEndConnectionReturnsCleanupError（`connect_test.go`） |
| DS-037 | P1 | ServiceShutdown 结束连接与会话 | 连接中；会话进行中 | ServiceShutdown | 取消连接或终止 Moonlight，清理服务端会话，不再推送事件 | 与预计一致 | Pass | TestServiceShutdownEndsSessionWithoutEvents、TestServiceShutdownCancelsConnectingWithoutEvents（`connect_test.go`） |
| DS-038 | P0 | 节点未启动的 Unavailable 不重试 | 服务返回 Unavailable(非拨号失败) | GetLocalStatus | 原样返回，只调用一次、只读一次发现文件 | 与预计一致 | Pass | TestNodeNotStartedUnavailableIsReturnedWithoutRetry、TestDefaultClientsRefusedConnectionReturnsUnavailable（`client_test.go`） |
| DS-039 | P0 | 界面连接应用画质参数 | 注入假 SessionQuality，计划为流畅档、display-2 | ConnectDevice | ConnectDeviceRequest 的 displayId 为 display-2、qualityPreset 为 SMOOTH，Moonlight 收到 quality.BuildMoonlightArgs(selection) 的参数，不走无参数串流 | 与预计一致 | Pass | TestConnectDeviceAppliesQualityArgs（`connect_test.go`），回归说明见 `test_cases/desktop/regression/desktop_quality_wiring_test_cases.md` |
| DS-040 | P0 | 连接成功后启动会话监视 | 注入假 SessionQuality，WatchSession 阻塞到 ctx 取消 | ConnectDevice 成功后 Moonlight 退出 | WatchSession 以连接得到的 ActiveConnection 与 plan 被调用一次；Moonlight 退出后 watch ctx 已取消，且推送 desk:session-ended 前 WatchSession 已返回 | 与预计一致 | Pass | TestConnectDeviceStartsSessionWatch（`connect_test.go`） |
| DS-041 | P0 | 画质构建失败仍可连接 | BuildConnectQuality 返回错误 | ConnectDevice | 连接成功，不传 WithQuality（走无参数串流，displayId 为空），WatchSession 仍被调用且 plan 为零值 | 与预计一致 | Pass | TestConnectDeviceQualityBuildFailureStillConnects（`connect_test.go`） |
| DS-042 | P1 | 未注入画质服务时保持原行为 | Options.Quality 为 nil | 全部既有连接用例 | 既有用例断言不变且全部通过，不启动会话监视 | 与预计一致 | Pass | 既有 `connect_test.go` 全部用例 |
