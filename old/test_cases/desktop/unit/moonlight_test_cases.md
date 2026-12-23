# Moonlight 管理与连接流程单元测试用例
> 测试代码：`apps/desktop/internal/moonlight/`、`apps/desktop/internal/connector/`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test -race ./internal/...`
> 修改日期：2026-12-13

**作废说明**：MO-007、MO-008、MO-010 作废（2026-12-13，决定 81）：`Pair` 不再执行 `Moonlight pair`，改由 DeskLink 按配对协议完成，替代用例为 MO-048 至 MO-059。MO-009、MO-021 继续有效。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MO-001 | P0 | 环境变量指定 Moonlight 路径 | 设置 DESKLINK_MOONLIGHT_BIN | 调用 Locate() | BinaryPath 为环境变量值，不检查文件存在 | 与预计一致 | Pass | TestLocateUsesBinaryFromEnv（`moonlight_test.go`） |
| MO-002 | P0 | 配置目录位置 | HOME 等指向临时目录 | 调用 Locate() | ConfigDir 为 UserConfigDir/DeskLink/moonlight | 与预计一致 | Pass | TestLocateBuildsConfigDirUnderUserConfigDir（`moonlight_test.go`） |
| MO-003 | P0 | 按平台默认位置查找与找不到 | 注入系统名、环境变量与文件检查 | macOS 与 Windows 存在、不存在，Windows 缺 ProgramFiles，Linux | 存在返回默认路径；其余返回 ErrMoonlightNotFound | 与预计一致 | Pass | TestLocateBinaryInPlatformDefaults（`moonlight_test.go`） |
| MO-004 | P1 | 环境变量优先于默认位置 | 环境变量非空且默认位置不存在 | 调用 locateBinaryIn | 返回环境变量值 | 与预计一致 | Pass | TestLocateBinaryInPrefersEnvOverDefault（`moonlight_test.go`） |
| MO-005 | P0 | EnsureConfigDir 写出 portable.dat | 配置目录不存在 | 连续调用两次 | 目录与空文件 portable.dat 存在，重复调用不报错 | 与预计一致 | Pass | TestEnsureConfigDirWritesEmptyPortableFile（`moonlight_test.go`） |
| MO-006 | P1 | EnsureConfigDir 目录不可创建 | 配置目录的父路径是普通文件 | 调用 EnsureConfigDir | 返回错误 | 与预计一致 | Pass | TestEnsureConfigDirFailsWhenParentIsFile（`moonlight_test.go`） |
| MO-007（作废） | P0 | pair 参数与工作目录 | 假 Moonlight 记录参数与 cwd | Pair(地址 127.0.0.1:47989，PIN 4821) | 参数为 pair、地址、--pin、4821，工作目录为配置目录，portable.dat 已写出 | 与预计一致 | Pass | TestPairPassesArgumentsAndRunsInConfigDir（`moonlight_test.go`） |
| MO-008（作废） | P0 | pair 失败且不泄露 PIN | 假 Moonlight 退出码 1 并输出含 PIN 的文本 | Pair | 返回 ErrPairFailed，含退出码，错误信息不含 PIN，保留其余输出 | 与预计一致 | Pass | TestPairReturnsErrPairFailedWithoutLeakingPin（`moonlight_test.go`） |
| MO-009 | P0 | pair 启动失败 | 可执行文件不存在 | Pair | 返回 ErrStreamLaunchFailed，错误信息不含 PIN | 与预计一致 | Pass | TestPairReturnsLaunchFailedWhenBinaryMissing（`moonlight_test.go`） |
| MO-010（作废） | P1 | pair 被取消 | 假 Moonlight 一直不退出，ctx 200 毫秒超时 | Pair | 返回 context.DeadlineExceeded 并终止进程 | 与预计一致 | Pass | TestPairStopsWhenContextCanceled（`moonlight_test.go`） |
| MO-011 | P0 | stream 参数与工作目录 | 假 Moonlight 记录参数与 cwd | Stream(地址，DefaultAppName) | 参数为 stream、地址、Desktop、--display-mode windowed、--capture-system-keys always，工作目录为配置目录 | 与预计一致 | Pass | TestStreamPassesArgumentsAndRunsInConfigDir（`process_test.go`） |
| MO-012 | P0 | stream exec 失败 | 可执行文件不存在 | Stream | 返回 ErrStreamLaunchFailed，句柄为 nil | 与预计一致 | Pass | TestStreamReturnsLaunchFailedWhenBinaryMissing（`process_test.go`） |
| MO-013 | P0 | stream 观察期内非零退出 | 假 Moonlight 立即以退出码 3 退出 | Stream | 返回 ErrStreamLaunchFailed，句柄为 nil | 与预计一致 | Pass | TestStreamReturnsLaunchFailedWhenExitsNonZeroWithinGrace（`process_test.go`） |
| MO-014 | P1 | stream 观察期内零退出 | 假 Moonlight 立即以退出码 0 退出 | Stream 后 Wait | Stream 不报错，Wait 返回 nil | 与预计一致 | Pass | TestStreamAcceptsZeroExitWithinGrace（`process_test.go`） |
| MO-015 | P1 | 观察期之后的非零退出不算启动失败 | 假 Moonlight 运行 600 毫秒后以退出码 3 退出 | Stream 后 Wait | Stream 成功，Wait 返回 ExitError 且退出码为 3 | 与预计一致 | Pass | TestStreamIgnoresNonZeroExitAfterGrace（`process_test.go`） |
| MO-016 | P1 | 观察期内取消 | 假 Moonlight 一直不退出，观察期 5 秒，ctx 200 毫秒超时 | Stream | 返回 context.DeadlineExceeded，进程被终止 | 与预计一致 | Pass | TestStreamStopsWhenContextCanceledDuringGrace（`process_test.go`） |
| MO-017 | P0 | Stop 终止进程 | 假 Moonlight 一直不退出，另一个 goroutine 在 Wait | Stop | Wait 返回 nil，进程已退出，再次 Stop 不报错 | 与预计一致 | Pass | TestStopTerminatesRunningProcess（`process_test.go`） |
| MO-018 | P1 | Stop 强制结束忽略 SIGTERM 的进程 | 假 Moonlight 忽略 SIGTERM | Stop | 等待结束时长后强制结束，进程非成功退出（Windows 跳过） | 与预计一致 | Pass | TestStopKillsProcessThatIgnoresTerminate（`process_test.go`） |
| MO-019 | P2 | 进程已退出后 Stop | 进程已正常退出 | Stop | 立即返回 nil | 与预计一致 | Pass | TestStopAfterProcessExitedReturnsImmediately（`process_test.go`） |
| MO-020 | P2 | 默认观察时长与应用名 | - | NewLauncher | 观察时长 3 秒，DefaultAppName 为 Desktop | 与预计一致 | Pass | TestLauncherDefaultsMatchSpecification（`process_test.go`） |
| MO-021 | P1 | pair 时配置目录不可创建 | 配置目录的父路径是普通文件 | Pair | 返回错误且不是 ErrPairFailed，不含 PIN，Moonlight 进程未被启动 | 与预计一致 | Pass | TestPairFailsWithoutLaunchingWhenConfigDirUnavailable（`moonlight_test.go`） |
| MO-022 | P1 | stream 时配置目录不可创建 | 配置目录的父路径是普通文件 | Stream | 返回错误且不是 ErrStreamLaunchFailed，句柄为 nil，Moonlight 进程未被启动 | 与预计一致 | Pass | TestStreamFailsWithoutLaunchingWhenConfigDirUnavailable（`process_test.go`） |
| MO-023 | P2 | 用户配置目录不可取得 | 环境变量已指定 Moonlight 路径，HOME 与 XDG_CONFIG_HOME 为空（Windows 跳过） | Locate | 返回错误，Options 为零值 | 与预计一致 | Pass | TestLocateReturnsErrorWhenUserConfigDirUnavailable（`moonlight_test.go`） |
| MO-024 | P0 | Windows 内置位置优先于系统位置缺失 | 安装目录下有 moonlight\Moonlight.exe，系统位置没有 | locateBinaryIn("windows", 安装目录下的 desklink.exe) | 返回内置路径 | 与预计一致 | Pass | TestLocateBinaryInFindsWindowsBundledNextToExecutable（`moonlight_test.go`） |
| MO-025 | P0 | Windows ProgramFiles 为空仍找到内置位置 | 同上，ProgramFiles 为空 | locateBinaryIn | 返回内置路径 | 与预计一致 | Pass | TestLocateBinaryInFindsWindowsBundledWhenProgramFilesEmpty（`moonlight_test.go`） |
| MO-026 | P0 | macOS 应用包内 Moonlight.app | 当前程序为 X.app/Contents/MacOS/desklink，Resources 下有 Moonlight.app，系统位置也存在 | locateBinaryIn("darwin", ...) | 返回应用包内路径 | 与预计一致 | Pass | TestLocateBinaryInFindsMacOSBundledInsideAppBundle（`moonlight_test.go`） |
| MO-027 | P1 | macOS 程序不在应用包内跳过内置位置 | 当前程序为 bin/desklink，旁边有同构目录 | locateBinaryIn | 不使用内置路径，回退系统位置 | 与预计一致 | Pass | TestLocateBinaryInIgnoresMacOSExecutableOutsideAppBundle（`moonlight_test.go`） |
| MO-028 | P0 | 内置位置缺失回退系统安装 | 内置路径不存在，系统位置存在 | locateBinaryIn("windows", ...) | 返回系统安装路径 | 与预计一致 | Pass | TestLocateBinaryInFallsBackToSystemInstallWhenBundledMissing（`moonlight_test.go`） |
| MO-029 | P1 | 内置位置优先于系统安装位置 | 两处都存在 | locateBinaryIn | 返回内置路径 | 与预计一致 | Pass | TestLocateBinaryInPrefersBundledOverSystemInstall（`moonlight_test.go`） |
| MO-030 | P1 | 环境变量优先于内置位置 | 环境变量非空且内置位置存在 | locateBinaryIn | 返回环境变量值 | 与预计一致 | Pass | TestLocateBinaryInEnvOverridesBundled（`moonlight_test.go`） |
| MO-031 | P0 | 全部缺失返回 ErrMoonlightNotFound 并列出路径 | Windows 与 macOS 各一组，内置与系统位置都不存在 | locateBinaryIn | errors.Is 匹配 ErrMoonlightNotFound，信息含内置路径与系统路径 | 与预计一致 | Pass | TestLocateBinaryInListsEveryCheckedPathWhenNotFound、TestLocateBinaryInListsMacOSPathsWhenNotFound（`moonlight_test.go`） |
| MO-032 | P1 | ProgramFiles 为空且全部缺失 | Windows，内置位置不存在 | locateBinaryIn | 返回 ErrMoonlightNotFound，信息注明 ProgramFiles 为空 | 与预计一致 | Pass | TestLocateBinaryInReportsSkippedProgramFilesWhenNotFound（`moonlight_test.go`） |
| MO-033 | P2 | 当前程序路径未知 | 当前程序路径为空，系统位置存在 | locateBinaryIn | 跳过内置位置，返回系统路径 | 与预计一致 | Pass | TestLocateBinaryInSkipsBundledWhenExecutableUnknown（`moonlight_test.go`） |
| MO-034 | P0 | 配置改为简体中文界面 | 独立配置已有 language=1 与 mdns=false | EnsureConfigDir | `[General]` 中 language 改为 3，mdns 保持 false；新建配置时写入 language=3 与 mdns=false | 与预计一致 | Pass | TestEnsureConfigDirOverridesLanguageWithSimplifiedChinese、TestEnsureConfigDirDisablesMdnsInNewSettings（`preferences_test.go`） |
| CN-001 | P0 | 未配对时四步进度顺序 | 假服务端 is_paired 为 false，PIN 4821 | Connect | 进度依次为检查网络、验证身份、配对、启动画面；Pair 参数为地址与 PIN，Stream 参数为地址与 Desktop；PairDevice 调用 1 次，未调用 EndConnection | 与预计一致 | Pass | TestConnectReportsFourStagesInOrderWhenUnpaired（`connector_test.go`） |
| CN-002 | P0 | 已配对跳过配对阶段 | 假服务端 is_paired 为 true | Connect | 进度为检查网络、验证身份、启动画面；不调用 Moonlight pair 与 PairDevice | 与预计一致 | Pass | TestConnectSkipsPairingWhenAlreadyPaired（`connector_test.go`） |
| CN-003 | P2 | 进度回调为 nil | - | Connect(report 为 nil) | 不 panic，连接成功 | 与预计一致 | Pass | TestConnectAcceptsNilReporter（`connector_test.go`） |
| CN-004 | P0 | Moonlight 配对失败取消 PairDevice | Moonlight pair 返回 ErrPairFailed，PairDevice 阻塞到 ctx 结束 | Connect | PairDevice 的 ctx 被取消；返回配对阶段的 ConnectError；EndConnection 调用 1 次；不调用 Stream | 与预计一致 | Pass | TestConnectCancelsPairDeviceAndEndsConnectionWhenMoonlightPairFails（`connector_test.go`） |
| CN-005 | P0 | PairDevice 失败取消 Moonlight 配对 | PairDevice 返回 PAIRING_TIMEOUT 详情，Moonlight pair 阻塞到 ctx 结束 | Connect | Moonlight 配对的 ctx 被取消；原因为配对超时；EndConnection 调用 1 次 | 与预计一致 | Pass | TestConnectCancelsMoonlightPairAndEndsConnectionWhenPairDeviceFails（`connector_test.go`） |
| CN-006 | P0 | 配对需要两侧都成功 | PairDevice 暂不返回 | Connect | PairDevice 返回前不调用 Stream；放行后连接成功 | 与预计一致 | Pass | TestConnectRequiresBothPairingSidesToSucceed（`connector_test.go`） |
| CN-007 | P0 | 配对总时长上限 | 总时长设为 100 毫秒，两侧都阻塞 | Connect | 返回配对阶段的配对超时；EndConnection 调用 1 次 | 与预计一致 | Pass | TestConnectReturnsPairingTimeoutWhenDeadlineExceeded（`connector_test.go`） |
| CN-008 | P1 | 默认配对上限为 70 秒 | - | New | pairingTimeout 为 70 秒 | 与预计一致 | Pass | TestPairingTimeoutDefaultIsSeventySeconds（`connector_test.go`） |
| CN-009 | P0 | ConnectDevice 失败的六种原因 | ConnectDevice 返回带 ConnectFailure 详情的错误 | 离线、关闭被控、账号不一致、正被控、缺权限、配对超时 | Stage、Reason 与文案逐条匹配 PRD 表；EndConnection 各调用 1 次 | 与预计一致 | Pass | TestConnectMapsConnectDeviceFailuresToMessages（`connector_test.go`） |
| CN-010 | P0 | Moonlight 启动失败文案 | Stream 返回 ErrStreamLaunchFailed | Connect | 启动画面阶段，文案为画面组件启动失败；EndConnection 调用 1 次 | 与预计一致 | Pass | TestConnectReturnsLaunchFailedMessageWhenStreamFails（`connector_test.go`） |
| CN-011 | P1 | 设备名取自 ConnectDevice 响应 | 响应 device_name 为办公室电脑，PairDevice 返回正被控 | Connect | 文案为 办公室电脑 正在被 客厅电脑 控制 | 与预计一致 | Pass | TestConnectUsesDeviceNameFromResponseWhenPairDeviceFails（`connector_test.go`） |
| CN-012 | P1 | 响应没有设备名时用设备 ID | 响应 device_name 为空，PairDevice 返回关闭被控 | Connect | 文案中的设备名为 device_id | 与预计一致 | Pass | TestConnectUsesDeviceIDWhenResponseHasNoDeviceName（`connector_test.go`） |
| CN-013 | P1 | 错误没有详情 | ConnectDevice 返回无详情的 Unavailable | Connect | 原因为未知，文案为连接失败请重试；EndConnection 调用 1 次 | 与预计一致 | Pass | TestConnectReturnsUnknownReasonWhenErrorHasNoDetail（`connector_test.go`） |
| CN-014 | P1 | 调用方取消 | ConnectDevice 期间取消 ctx | Connect | 返回包装 context.Canceled 的普通错误，不是 ConnectError；仍调用 EndConnection | 与预计一致 | Pass | TestConnectReturnsCancelErrorWhenContextCanceled（`connector_test.go`） |
| CN-015 | P0 | Moonlight 退出后清理 | 连接成功，Moonlight 运行中 | Wait | 退出前 Wait 不返回、不调用 EndConnection；退出后调用 EndConnection 1 次且设备 ID 正确 | 与预计一致 | Pass | TestWaitEndsConnectionAfterMoonlightExits（`connector_test.go`） |
| CN-016 | P1 | Wait 合并进程与清理错误 | 进程退出错误与 EndConnection 错误同时存在 | Wait | 返回错误同时包含两者 | 与预计一致 | Pass | TestWaitReturnsProcessAndEndConnectionErrors（`connector_test.go`） |
| CN-017 | P0 | Stop 终止并清理 | 连接成功 | 连续调用 Stop 两次 | 进程被终止，EndConnection 只调用 1 次 | 与预计一致 | Pass | TestStopTerminatesMoonlightAndEndsConnectionOnce（`connector_test.go`） |
| CN-018 | P1 | Wait 与 Stop 并发 | Wait 在等待 | 同时调用 Stop | Wait 返回 nil，EndConnection 只调用 1 次 | 与预计一致 | Pass | TestWaitAndStopTogetherEndConnectionOnce（`connector_test.go`） |
| CN-019 | P1 | 适配器 Stream 失败返回 nil 句柄 | 可执行文件不存在 | NewMoonlightRunner(...).Stream | 返回 ErrStreamLaunchFailed，句柄接口值为 nil | 与预计一致 | Pass | TestMoonlightRunnerReturnsNilHandleWhenStreamFails（`connector_test.go`） |
| CN-020 | P2 | 步骤名称 | - | Stage.String() | 依次为检查网络、验证身份、配对、启动画面 | 与预计一致 | Pass | TestStageStringsMatchProgressNames（`connector_test.go`） |
| CN-021 | P0 | Moonlight 配对成功但 PairDevice 失败 | Moonlight pair 先返回成功，PairDevice 随后返回 PAIRING_TIMEOUT 详情 | Connect | 配对阶段的 ConnectError，原因为配对超时；进度止于配对；不调用 Stream；PairDevice 只调用 1 次；EndConnection 调用 1 次且设备 ID 正确 | 与预计一致 | Pass | TestConnectEndsConnectionWhenMoonlightPairSucceedsButPairDeviceFails（`connector_test.go`） |
| CN-022 | P0 | PairDevice 成功但 Moonlight 配对失败 | PairDevice 先返回成功，Moonlight pair 随后返回 ErrPairFailed | Connect | 配对阶段的 ConnectError，原因为配对失败，错误链含 ErrPairFailed；不调用 Stream；EndConnection 调用 1 次 | 与预计一致 | Pass | TestConnectEndsConnectionWhenPairDeviceSucceedsButMoonlightPairFails（`connector_test.go`） |
| CN-023 | P1 | 配对成功后串流启动失败 | 未配对，两侧配对成功，Stream 返回 ErrStreamLaunchFailed | Connect | 启动画面阶段的 ConnectError；进度四步齐全；Moonlight pair 与 PairDevice 各只调用 1 次；EndConnection 调用 1 次 | 与预计一致 | Pass | TestConnectEndsConnectionWithoutRepairingWhenStreamFailsAfterPairing（`connector_test.go`） |
| CN-024 | P0 | Moonlight 串流中异常退出 | 连接成功，Moonlight 以 exit status 139 退出 | Wait | Wait 返回含退出状态的错误且不含清理失败；EndConnection 调用 1 次，由服务端释放本次会话的回环转发端口 | 与预计一致 | Pass | TestWaitEndsConnectionWhenMoonlightCrashesDuringStream（`connector_test.go`） |
| CN-025 | P1 | 异常退出后再 Stop | Moonlight 已异常退出且 Wait 已清理 | 调用 Stop | Stop 返回 nil，EndConnection 仍只调用 1 次 | 与预计一致 | Pass | TestStopAfterMoonlightCrashDoesNotEndConnectionAgain（`connector_test.go`） |
| CN-026 | P1 | 清理失败时不重复调用 | Moonlight 正常退出，EndConnection 返回 Unavailable | Wait 后再 Stop | 两次都返回含 结束连接失败 的错误；EndConnection 只调用 1 次 | 与预计一致 | Pass | TestWaitReportsEndConnectionErrorEvenWhenProcessExitedCleanly（`connector_test.go`） |
| CN-027 | P1 | 适配器 Pair 委托启动器 | 可执行文件不存在 | NewMoonlightRunner(...).Pair | 返回 ErrStreamLaunchFailed，错误信息不含 PIN | 与预计一致 | Pass | TestMoonlightRunnerPairReturnsLaunchFailedWhenBinaryMissing（`connector_test.go`） |
| CN-028 | P0 | Moonlight 配置目录不可创建 | 已配对，真实适配器的配置目录不可创建 | Connect | 启动画面阶段的 ConnectError，原因为未知，不是 ErrStreamLaunchFailed；进度止于启动画面；EndConnection 调用 1 次且设备 ID 正确 | 与预计一致 | Pass | TestConnectEndsConnectionWhenMoonlightConfigDirUnavailable（`connector_test.go`） |
| FL-001 | P0 | 失败文案对照 PRD 表 | - | 七种原因、补充的配对被拒绝、未知原因与正被控无名称 | 文案逐条与文案表一致 | 与预计一致 | Pass | TestBuildFailureMessageMatchesPRDTable（`failure_test.go`） |
| FL-002 | P0 | 解析 ConnectFailure 详情 | 错误被外层包装 | parseConnectFailure | 取得原因与 busy_client_name | 与预计一致 | Pass | TestParseConnectFailureReadsDetailFromWrappedError（`failure_test.go`） |
| FL-003 | P1 | 忽略无关错误 | 普通错误、带其他类型详情的 connect 错误、nil | parseConnectFailure | 返回 nil | 与预计一致 | Pass | TestParseConnectFailureIgnoresOtherErrors（`failure_test.go`） |
| FL-004 | P1 | 接口原因转换 | - | convertReason | 六个取值与未指定都转换到对应 Reason | 与预计一致 | Pass | TestConvertReasonMapsEveryReason（`failure_test.go`） |
| FL-005 | P2 | 已是 ConnectError 的错误不重复包装 | 错误链里已有 ConnectError | newConnectError | 返回原来的 ConnectError | 与预计一致 | Pass | TestNewConnectErrorKeepsExistingConnectError（`failure_test.go`） |
| FL-006 | P2 | ConnectError 保留底层错误 | - | errors.Is 与 Error() | 能匹配底层错误，Error() 等于文案 | 与预计一致 | Pass | TestConnectErrorUnwrapsCause（`failure_test.go`） |
| MO-020 | P0 | stream 追加额外参数 | 假 Moonlight 记录参数 | Stream(地址，DefaultAppName，--resolution 等画质参数) | 参数依次为 stream、地址、Desktop、两个固定参数，其后按顺序为全部额外参数 | 与预计一致 | Pass | TestStreamAppendsExtraArgsAfterAppName（`process_test.go`） |
| CN-029 | P0 | Connect 传递画质参数与 display_id | 假服务端已配对，假启动器支持 QualityRunner | Connect(WithQuality(选择，display-2)) | ConnectDevice 请求带 display_id 与档位枚举；Stream 收到 BuildMoonlightArgs 生成的参数；Selection() 为传入值 | 与预计一致 | Pass | TestConnectPassesQualityArgsAndDisplayID（`connector_test.go`） |
| CN-030 | P1 | 不传画质参数保持原行为 | 假服务端已配对 | Connect 不带选项 | 走 Stream 且没有额外参数，display_id 为空 | 与预计一致 | Pass | TestConnectWithoutQualityKeepsPlainStream（`connector_test.go`） |
| CN-031 | P0 | Restream 停旧启新且不重新配对 | 未配对连接成功后 | Restream(新选择) | 旧进程 Stop 一次；新进程用新参数在同一地址启动；配对只发生 1 次；不调用 EndConnection；期间 Wait 不返回；Stop 后 Wait 返回并清理一次 | 与预计一致 | Pass | TestRestreamStopsOldProcessAndStartsNewWithoutPairing（`connector_test.go`） |
| CN-032 | P0 | Restream 新进程启动失败 | 启动器返回错误 | Restream | 返回错误，Wait 返回并调用 EndConnection 一次 | 与预计一致 | Pass | TestRestreamFailureEndsConnection（`connector_test.go`） |
| CN-033 | P1 | Stop 之后 Restream | 连接已 Stop | Restream | 返回 ErrConnectionStopped | 与预计一致 | Pass | TestRestreamAfterStopReturnsError（`connector_test.go`） |
| CN-034 | P1 | 启动器不支持追加参数 | 启动器只实现 MoonlightRunner | Connect(WithQuality) | 启动画面阶段失败，错误链含 ErrQualityUnsupported | 与预计一致 | Pass | TestConnectWithQualityFailsWhenRunnerCannotAppendArgs（`connector_test.go`） |
| CN-035 | P0 | Moonlight 自行退出后 Restream | Moonlight 自行退出且 Wait 已清理会话 | Restream | 返回 ErrConnectionStopped，不启动新进程，不再次调用 EndConnection | 与预计一致 | Pass | TestRestreamAfterMoonlightExitedReturnsError（`connector_test.go`） |
| MO-035 | P0 | 写入关闭启动配置警告 | 新配置、已有其他键、已有 language | EnsureConfigDir | `[General]` 含 `confwarnings=false`，按键名顺序插入，保留其余键与行尾 | 与预计一致 | Pass | TestEnsureConfigDirDisablesMdnsInNewSettings 等（`preferences_test.go`） |
| MO-036 | P0 | 已有 [hosts] 无 [General] 两次写入 | 配置只有 [hosts] 小节 | 连续两次 EnsureConfigDir | 首部新增一次 [General] 固定设置，[hosts] 原样保留 | 与预计一致 | Pass | TestEnsureConfigDirTwiceKeepsHostsWhenGeneralMissing（`preferences_test.go`） |
| MO-037 | P0 | 预检通过 | 假被控端在线、承认配对、只有 Desktop、没有应用或 Desktop 在运行 | CheckStreamReady | 返回 nil；应用名忽略大小写 | 与预计一致 | Pass | TestCheckStreamReadyPassesWhenHostIdle、TestCheckStreamReadyPassesWhenTargetAppAlreadyRunning（`preflight_test.go`） |
| MO-038 | P0 | 预检：被控端不可达 | 地址上没有监听 | CheckStreamReady | ErrStreamUnavailable，文案为画面服务没有响应 | 与预计一致 | Pass | TestCheckStreamReadyFailsWhenHostUnreachable（`preflight_test.go`） |
| MO-039 | P0 | 预检：未配对 | Moonlight 只有空 PEM，或被控端拒绝客户端证书 | CheckStreamReady | ErrStreamUnavailable，文案为配对已失效 | 与预计一致 | Pass | TestCheckStreamReadyFailsWhenMoonlightHasNoCertificate、TestCheckStreamReadyFailsWhenHostRejectsPairing（`preflight_test.go`） |
| MO-040 | P0 | 预检：缺少目标应用 | applist 没有 Desktop | CheckStreamReady | ErrStreamUnavailable，文案指出缺少 Desktop | 与预计一致 | Pass | TestCheckStreamReadyFailsWhenTargetAppMissing（`preflight_test.go`） |
| MO-041 | P0 | 预检：被控端运行其他应用 | currentgame 为其他应用编号或未知编号 | CheckStreamReady | ErrStreamUnavailable，文案带应用名或"其他应用"，不启动 Moonlight | 与预计一致 | Pass | TestCheckStreamReadyFailsWhenOtherAppRunning、TestCheckStreamReadyFailsWhenUnknownAppRunning（`preflight_test.go`） |
| MO-042 | P1 | 预检：本机缺少 Moonlight | 可执行文件不存在 | CheckStreamReady | ErrStreamLaunchFailed，不访问被控端 | 与预计一致 | Pass | TestCheckStreamReadyReportsLaunchFailureWhenMoonlightMissing（`preflight_test.go`） |
| MO-043 | P0 | 串流日志标记映射 | - | 各错误码的 Connection terminated、阶段 failed、launch/resume 请求失败或超时；错误码 0、serverinfo 超时、SDL 初始化失败 | 前者映射为对应中文文案，后者不识别 | 与预计一致 | Pass | TestParseStreamFailureMapsMoonlightMarkers（`logwatch_test.go`） |
| MO-044 | P0 | 串流中出现中断标记 | 假 Moonlight 写入 Connection terminated: -101 后停住 | Stream 后 Wait | Moonlight 被结束，Wait 返回 ErrStreamTerminated 与网络不佳文案 | 与预计一致 | Pass | TestStreamEndsMoonlightWhenLogShowsConnectionTerminated（`stream_logwatch_test.go`） |
| MO-045 | P0 | 观察期内出现阶段失败 | 假 Moonlight 写入 RTSP handshake failed 后停住 | Stream | 返回 ErrStreamTerminated 与建立画面连接失败文案，不是 ErrStreamLaunchFailed | 与预计一致 | Pass | TestStreamReturnsFailureWhenLogShowsErrorDuringLaunchGrace（`stream_logwatch_test.go`） |
| MO-046 | P1 | 用户先关掉错误对话框 | 假 Moonlight 写入中断标记后自行退出，轮询尚未执行 | Stream 后 Wait | 退出时补读日志，Wait 返回对应文案 | 与预计一致 | Pass | TestStreamReportsFailureWhenUserClosesErrorDialogBeforePoll（`stream_logwatch_test.go`） |
| MO-047 | P1 | 正常结束标记 | 假 Moonlight 写入 Connection terminated: 0 后停住 | Stream，300 毫秒后 Stop | 不结束 Moonlight；Stop 后 Wait 返回 nil | 与预计一致 | Pass | TestStreamKeepsRunningAfterGracefulTerminationLog（`stream_logwatch_test.go`） |
| MO-048 | P0 | 配对成功且不启动 Moonlight | 配置已有客户端证书、私钥与 uniqueid；假被控端按协议响应，PIN 一致 | Pair(假被控端地址，PIN) | 返回 nil；假 Moonlight 未被启动（没有启动记录）；被控端记录的是已有客户端证书；全部配对请求的 uniqueid 为配置中的值；主机条目的 manualaddress、manualport、hostname、uuid 正确，size=1；readPairingIdentity 读回被控端证书，isPaired 与 HTTPS 核验均通过 | 与预计一致 | Pass | TestPairSavesServerCertificateWithoutLaunchingMoonlight（`pairing_test.go`） |
| MO-049 | P0 | 首次使用生成客户端证书 | 配置文件不存在 | Pair | [General] 写入 @ByteArray 格式的证书与 PKCS#8 私钥及 uniqueid；证书 CN 与签发者为 NVIDIA GameStream Client、v3、序列号 0、SHA256WithRSA、RSA 2048、有效期 20 个 365 天、自签名；被控端记录该证书；再次读取不重新生成；配置文件权限 0600（Windows 除外） | 与预计一致 | Pass | TestPairGeneratesClientIdentityWhenSettingsMissing（`pairing_test.go`） |
| MO-050 | P1 | 客户端证书无法解析 | [General] 的 certificate 与 key 为无效内容，uniqueid 已有 | Pair | 重新生成证书并配对成功，uniqueid 保持不变 | 与预计一致 | Pass | TestPairRegeneratesUnreadableClientIdentity（`pairing_test.go`） |
| MO-051 | P0 | PIN 错误 | 被控端提交的 PIN 与本机不同 | Pair | ErrPairFailed，说明为 PIN 不一致，错误信息不含任一 PIN；发送 unpair 1 次；被控端未记录客户端；不写入证书；不启动 Moonlight | 与预计一致 | Pass | TestPairReportsIncorrectPin（`pairing_test.go`） |
| MO-052 | P0 | 某阶段 paired=0 | 假被控端在第 1 到第 5 阶段之一返回 paired=0 | Pair | ErrPairFailed，说明为第 N 阶段失败；第 1 阶段不发送 unpair，其余阶段发送 1 次；不写入证书 | 与预计一致 | Pass | TestPairReportsStageFailureWhenServerReturnsUnpaired（`pairing_test.go`） |
| MO-053 | P0 | 被控端正在处理其他配对 | 第 1 阶段 status_code 为 409 或 503，或 paired=1 但不出示证书 | Pair | ErrPairFailed，说明为被控端正在处理另一个配对请求；只有不出示证书时发送 unpair；不写入证书 | 与预计一致 | Pass | TestPairReportsAlreadyPairingWhenServerBusy（`pairing_test.go`） |
| MO-054 | P0 | 被控端签名被篡改或 HTTPS 证书不一致 | 第 3 阶段签名被篡改；或 HTTPS 出示与第 1 阶段不同的证书 | Pair | ErrPairFailed，说明分别为签名校验失败、证书不一致；签名失败时不发送客户端密钥；不写入证书 | 与预计一致 | Pass | TestPairRejectsTamperedServerSignature、TestPairRejectsHTTPSCertificateDifferentFromPlainCert（`pairing_test.go`） |
| MO-055 | P0 | 旧证书不当作本次成功 | 配置已有同一被控端的旧证书，PIN 错误 | Pair | 返回 ErrPairFailed | 与预计一致 | Pass | TestPairDoesNotTreatStaleCertificateAsSuccess（`pairing_test.go`） |
| MO-056 | P0 | 替换旧条目 | 两种布局的配置都有同一被控端旧条目，当前布局另有同一地址的其他被控端与其他地址的无关被控端 | Pair | 同一被控端旧条目与同一地址的其他被控端条目被删除，无关条目保留，新条目在末尾，size=2；被控端证书为本次配对的证书 | 与预计一致 | Pass | TestPairReplacesStaleEntriesOfSameServerAndAddress（`pairing_test.go`） |
| MO-057 | P0 | 写入后被控端不承认 | HTTPS serverinfo 返回 PairStatus 0 | Pair | ErrPairFailed，说明为被控端不承认刚完成的配对；刚写入的主机条目被删除 | 与预计一致 | Pass | TestPairRemovesEntryWhenServerDoesNotConfirmPairing（`pairing_test.go`） |
| MO-058 | P0 | 日志与错误不含 PIN 与私钥 | 捕获全部 slog 输出 | 首次配对成功后再用错误 PIN 配对 | 日志与错误信息都不含 PIN、PRIVATE KEY 标记与私钥内容片段 | 与预计一致 | Pass | TestPairDoesNotLogPinOrPrivateKey（`pairing_test.go`） |
| MO-059 | P1 | 配对被取消与被控端无响应 | 被控端第 1 阶段一直不响应，ctx 200 毫秒超时；或 serverinfo 返回 503 | Pair | 前者返回 context.DeadlineExceeded 且不是 ErrPairFailed，不写入证书；后者返回 ErrPairFailed，说明为配对请求没有得到被控端响应 | 与预计一致 | Pass | TestPairStopsWhenContextCanceled、TestPairReportsFailureWhenServerInfoUnavailable（`pairing_test.go`） |
| MO-060 | P1 | Qt INI 值的写法 | - | encodeQtByteArrayValue、encodeQtStringValue | 控制字符、NUL 后的数字、0x7F 以上字节、引号与反斜杠按 Qt 规则转义，含 = ; , 或首尾空格时加引号，字符串以 @ 开头时写成 @@；写出的 @ByteArray 经 decodeQtByteArray 还原为原始字节 | 与预计一致 | Pass | TestEncodeQtByteArrayValueMatchesQtAndRoundTrips、TestEncodeQtStringValueFollowsQtRules（`pairing_test.go`） |
| MO-061 | P2 | 输出日志只保留最新 10 个 | 目录里已有 12 个 DeskLink 输出日志 | Stream（假 Moonlight 以 1 退出） | 只保留 10 个，最旧的被删除 | 与预计一致 | Pass | TestStreamKeepsLatestOutputLogsOnly（`moonlight_test.go`） |
| CN-036 | P0 | 预检失败文案 | 启动器返回 *StreamFailure | Connect | 启动画面阶段失败，原因 ReasonStreamFailed，文案取 StreamFailure.Message，EndConnection 调用 1 次 | 与预计一致 | Pass | TestConnectShowsPreflightMessageWhenStreamUnavailable（`connector_test.go`） |
| CN-037 | P0 | 串流中断文案透传 | 进程 Wait 返回 *StreamFailure | ActiveConnection.Wait | 错误文本等于 StreamFailure.Message，会话清理 1 次 | 与预计一致 | Pass | TestActiveConnectionWaitReturnsStreamFailureMessage（`connector_test.go`） |
