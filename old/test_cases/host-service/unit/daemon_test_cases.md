# desk-link 后台服务单元测试用例
> 测试代码：`apps/host-service/internal/daemon/daemon_test.go`、`options_test.go`、`hoststream_test.go`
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
| HS-013 | P0 | 环境变量与默认路径 | 设置 DESKLINK_DATA_DIR 与 DESKLINK_SUNSHINE_BIN | DefaultOptions | SunshineBinaryPath 取环境变量，SunshineServiceControl 为 nil，SunshineConfigDir 为数据目录下的 sunshine，ConnectionStatePath 为数据目录下的 connections.json | 与预计一致 | Pass | options_test.go |
| HS-014 | P1 | 未设置 Sunshine 环境变量 | DESKLINK_SUNSHINE_BIN 为空，测试程序不在已部署或安装路径 | DefaultOptions | SunshineBinaryPath 为空 | 与预计一致 | Pass | TestDefaultOptionsLeavesSunshineBinaryEmptyWithoutEnvironment |
| HS-015 | P0 | 未配置 Sunshine 时配对保持未实现 | SunshineBinaryPath 为空，假 Sunshine 工厂 | Run 后申请会话并 SubmitPairingPin | `Unimplemented`，证书指纹为空，没有创建或启动 Sunshine | 与预计一致 | Pass | TestSubmitPairingPinIsUnimplementedWithoutSunshineBinary |
| HS-016 | P0 | 配置后经注入的提交器配对成功 | 假 Sunshine 申请会话时没有待配对请求，之后出现一个 | 申请会话后 SubmitPairingPin(4321) | 成功，假 Sunshine 收到 pairing_id、PIN 与客户端名；工厂收到二进制路径与配置目录 | 与预计一致 | Pass | TestSubmitPairingPinSucceedsThroughInjectedSubmitter |
| HS-017 | P0 | 证书指纹填充 | 配置文件含一张 PEM 证书 | RequestSession | certificate_fingerprint 等于证书 DER 的 SHA-256 小写十六进制 | 与预计一致 | Pass | TestRequestSessionReturnsSunshineCertificateFingerprint |
| HS-018 | P0 | Sunshine 启动失败不影响服务 | 假 Sunshine Start 返回错误 | Run，申请会话，SubmitPairingPin，推送 Running 事件 | 服务照常运行，日志含"启动 Sunshine 失败"，配对 `Unavailable`，指纹为空，不转发 | 与预计一致 | Pass | TestSunshineStartFailureKeepsServiceRunningAndPairingUnavailable |
| HS-019 | P1 | Sunshine 创建失败不影响服务 | 工厂返回错误 | Run | 日志含"创建 Sunshine 实例失败"，仍可申请会话 | 与预计一致 | Pass | TestSunshineCreateFailureKeepsServiceRunning |
| HS-020 | P0 | Running 且有 IPv4 后才转发 | Sunshine 已启动，假节点状态依次为未登录、Running 只有 IPv6、Running 有 100.64.0.5 | 每步推送状态事件 | 前两步不转发；第三步转发一次，参数为节点、IPv4 地址与 Sunshine 实际端口组；再推事件不重复转发；退出时顺序为转发关闭、Sunshine 停止 | 与预计一致 | Pass | TestHostForwardingStartsOnlyAfterTailnetRunningWithIPv4 |
| HS-021 | P1 | 转发启动失败后重试 | 转发工厂第一次返回错误 | 推送两次 Running 事件 | 第一次日志含"启动被控端端口转发失败"，第二次转发成功 | 与预计一致 | Pass | TestHostForwardingRetriesAfterStartFailure |
| HS-022 | P0 | 远端结束会话关闭串流 | 已有会话 | EndSession | 假 Sunshine 的 CloseApp 恰好一次 | 与预计一致 | Pass | TestSessionEndedByRemoteCloseStreaming |
| HS-023 | P0 | 本机断开关闭串流 | 已有会话 | 本地接口 EndActiveSession | CloseApp 恰好一次 | 与预计一致 | Pass | TestSessionEndedLocallyClosesStreaming |
| HS-024 | P0 | 租约过期定时回收并关闭串流 | 假时钟，会话管理器注册结束处理函数 | 时钟推进 31 秒，RunExpiryCheck 间隔 5 毫秒 | 会话被回收，CloseApp 恰好一次 | 与预计一致 | Pass | TestExpiredSessionClosesStreamingThroughEndHandler |
| HS-025 | P1 | 关闭串流失败只记录日志 | CloseApp 返回错误；Sunshine 尚未启动 | HandleSessionEnd | 不 panic，日志含"关闭 Sunshine 串流失败"或"Sunshine 不可用" | 与预计一致 | Pass | TestHandleSessionEndLogsFailureWithoutPanic |
| HS-054 | P0 | 会话结束时汇总两组转发的流量 | tailnet 与局域网转发都支持流量汇总 | HandleSessionEnd | 先 tailnet 后局域网各调用一次 LogTrafficSummary，reason=session_end | 与预计一致 | Pass | TestHandleSessionEndLogsTrafficSummaryOfBothForwardings |
| HS-055 | P1 | 转发不支持汇总时跳过 | tailnet 转发只实现 Close | HandleSessionEnd | 不调用汇总也不关闭转发 | 与预计一致 | Pass | TestHandleSessionEndSkipsForwardingWithoutSummary |
| HS-026 | P1 | 证书指纹读取失败 | Sunshine 没有运行；证书文件不存在；文件不含 CERTIFICATE | GetCertificateFingerprint | 均返回错误 | 与预计一致 | Pass | TestGetCertificateFingerprintReportsErrors |
| HS-027 | P1 | 未配置二进制时串流为空操作 | SunshineBinaryPath 为空 | Start、HandleTailnetEvent、Stop | 无任何调用，配对提交器与证书来源为 nil | 与预计一致 | Pass | TestHostStreamIsInertWithoutSunshineBinary |
| HS-028 | P0 | 应用包监视随服务启动并随 ctx 退出 | 注入假 AppWatch，阻塞到 ctx 取消 | 启动 Run 后取消 ctx | AppWatch.Run 被调用一次，取消后 Run 等待其退出再返回 nil | 与预计一致 | Pass | TestRunStartsAppWatchAndWaitsForItToExit |
| HS-029 | P0 | 应用包监视出错不拖垮服务 | 假 AppWatch.Run 立即返回错误 | 启动 Run | 100 毫秒内 Run 不退出，日志含"应用包监视异常退出，服务继续运行"，取消后返回 nil 且节点被停止 | 与预计一致 | Pass | TestRunKeepsRunningWhenAppWatchFails |
| HS-030 | P1 | 未注入监视时不启动 | Options.AppWatch 为 nil | 启动并取消 Run | 服务正常启动与退出 | 与预计一致 | Pass | TestRunWithoutAppWatchStartsNothing |
| HS-031 | P0 | 设置 DESKLINK_DATA_DIR 时不监视 | 设置 DESKLINK_DATA_DIR | DefaultOptions | AppWatch 为 nil | 与预计一致 | Pass | TestDefaultOptionsDisablesAppWatchWithDataDirOverride |
| HS-032 | P0 | DESKLINK_DISABLE_APPWATCH=1 时不监视 | 设置该环境变量为 1 | DefaultOptions | AppWatch 为 nil | 与预计一致 | Pass | TestDefaultOptionsDisablesAppWatchWithDisableEnv |
| HS-033 | P1 | 当前程序不是已部署服务程序时不监视 | 未设置两个环境变量，测试程序不在 HelperBinary 路径 | DefaultOptions | AppWatch 为 nil | 与预计一致 | Pass | TestDefaultOptionsSkipsAppWatchWhenNotRunningFromHelperPath |
| HS-034 | P0 | 创建监视的系统与路径条件 | 临时目录布局 | createAppWatch 传入 darwin 与 HelperBinary、windows、linux、应用包内路径 | 仅 darwin 且路径等于 HelperBinary 时返回非 nil | 与预计一致 | Pass | TestCreateAppWatchRequiresDarwinAndHelperPath |
| HS-035 | P0 | 环境变量优先 | 环境变量设置 /opt/sunshine/sunshine，同时已部署的 Sunshine 存在 | resolveSunshineLaunch(darwin, HelperBinary) | BinaryPath 为环境变量值，ServiceControl 为 nil | 与预计一致 | Pass | TestResolveSunshineLaunchPrefersEnvironmentOverride |
| HS-036 | P0 | darwin 已部署启用服务模式 | 未设置环境变量，当前程序等于 HelperBinary，SunshineBinary 存在 | resolveSunshineLaunch(darwin, HelperBinary) | BinaryPath 为 SunshineBinary，ServiceControl 非 nil，ServiceName 为 com.desklink.sunshine | 与预计一致 | Pass | TestResolveSunshineLaunchUsesServiceModeWhenDarwinDeployed |
| HS-037 | P1 | darwin 已部署但缺 Sunshine.app | 当前程序等于 HelperBinary，SunshineBinary 不存在 | resolveSunshineLaunch | 不启用，日志含 SunshineBinary 路径 | 与预计一致 | Pass | TestResolveSunshineLaunchDisablesWhenDarwinDeployedWithoutSunshineApp |
| HS-038 | P0 | darwin 应用包内启用子进程模式 | 当前程序为 X.app/Contents/Resources/desk-link，包内 Sunshine 可执行文件存在 | resolveSunshineLaunch(darwin, 应用包内路径) | BinaryPath 为包内可执行文件，ServiceControl 为 nil | 与预计一致 | Pass | TestResolveSunshineLaunchUsesSubprocessInsideAppBundle |
| HS-039 | P1 | 应用包规则的边界 | 程序名不是 desk-link、不在 Resources、不在 .app 内、系统为 linux | resolveSunshineLaunch | 均不启用 | 与预计一致 | Pass | TestResolveSunshineLaunchIgnoresPathsOutsideAppBundle |
| HS-040 | P0 | windows 安装目录启用服务模式 | 当前程序目录下存在 sunshine/sunshine.exe | resolveSunshineLaunch(windows, 安装目录下的 desk-link.exe) | BinaryPath 为该 sunshine.exe，ServiceControl 非 nil，ServiceName 为 desk-link-sunshine | 与预计一致 | Pass | TestResolveSunshineLaunchUsesServiceModeInWindowsInstallDir |
| HS-041 | P0 | 全部缺失时禁用并告警 | darwin 已部署、windows 安装目录、linux 都没有 Sunshine | resolveSunshineLaunch | 不启用，恰好一条 Warn，日志含查过的路径 | 与预计一致 | Pass | TestResolveSunshineLaunchDisablesAndWarnsWhenNothingFound |
| HS-042 | P2 | 当前程序路径为空 | 未设置环境变量，路径为空 | resolveSunshineLaunch | 返回错误 | 与预计一致 | Pass | TestResolveSunshineLaunchRejectsEmptyExecutablePathWithoutOverride |
| HS-043 | P0 | macOS 部署配置目录一致 | darwin 系统数据目录 | getDataDirForSystem 与 sunshine.NewLayout | 配置目录等于 macdeploy Layout.SunshineConfigDir，sunshine.conf 等于 SunshineConfigFile | 与预计一致 | Pass | TestSunshineConfigDirMatchesDarwinServiceConfigFile |
| HS-044 | P0 | Windows 配置目录一致 | ProgramData 为临时目录 | getDataDirForSystem 与 sunshine.NewLayout | 配置目录为 ProgramData/DeskLink/sunshine，sunshine.conf 在其下 | 与预计一致 | Pass | TestSunshineConfigDirMatchesWindowsServiceConfigFile |
| HS-045 | P0 | 服务控制透传 | Options.SunshineServiceControl 非 nil | hostStream.Start | 传给 sunshine.Options.ServiceControl 的是同一个对象 | 与预计一致 | Pass | TestHostStreamPassesServiceControlToSunshineOptions |
| HS-046 | P0 | 子进程模式服务控制为 nil | Options.SunshineServiceControl 为 nil | hostStream.Start | sunshine.Options.ServiceControl 为 nil | 与预计一致 | Pass | TestHostStreamLeavesServiceControlNilInSubprocessMode |
| HS-047 | P1 | 环境变量覆盖时 DefaultOptions 不带服务控制 | 设置 DESKLINK_SUNSHINE_BIN | DefaultOptions | SunshineServiceControl 为 nil | 与预计一致 | Pass | TestDefaultOptionsKeepsServiceControlNilWithEnvironmentOverride |
| HS-048 | P0 | 本地接口读写接收目录 | 配置了控制端设备记录文件路径 | 经本地传输接口 GetReceiveDirectory、SetReceiveDirectory(相对路径)、SetReceiveDirectory(绝对路径) | 初始为空；相对路径 InvalidArgument；设置后读回绝对路径 | 与预计一致 | Pass | TestStartAPIServersLocalInterfaceReadsAndWritesReceiveDirectory |
| HS-049 | P0 | 本地传输接口校验访问令牌 | 服务已启动 | 用错误令牌调用 GetReceiveDirectory | Unauthenticated | 与预计一致 | Pass | TestStartAPIServersLocalTransferRejectsWrongToken |
| HS-050 | P0 | tailnet 接口完成 PrepareUpload 与 Upload | 接收目录已设置，假节点同账号 | RequestSession 后 PrepareUpload，再 Upload 一个 5 字节文件 | 返回 saved_path 位于接收目录，文件内容为 hello | 与预计一致 | Pass | TestStartAPIServersRemoteInterfaceReceivesUploadedFile |
| HS-051 | P0 | tailnet 接口的 ClipboardService 已接线 | 会话已建立 | 带令牌打开 Sync 后关闭请求端 | 流正常结束为 io.EOF，不是 Unimplemented | 与预计一致 | Pass | TestStartAPIServersRemoteClipboardIsImplemented |
| HS-052 | P1 | 未配置控制端设备记录文件路径时文件接收保持未实现 | ConnectionStatePath 为空 | PrepareUpload | Unimplemented | 与预计一致 | Pass | TestStartAPIServersWithoutConnectionStatePathLeavesFilesUnimplemented |
| HS-053 | P0 | 默认配置推导接收目录记录文件路径 | 设置 DESKLINK_DATA_DIR | DefaultOptions 后调用 getReceiveDirectoryPath | 为数据目录下的 receive-dir.json | 与预计一致 | Pass | options_test.go |
