# Windows 安装器入口与 InstallerService 单元测试用例
> 被测代码：`apps/installer/cmd/desklink-setup/main.go`、`apps/installer/internal/app/service.go`、`relaunch.go`，测试代码：`main_test.go`、`service_test.go`
> 执行命令：`cd apps/installer && go test ./cmd/desklink-setup ./internal/app -race -v`
> 说明：磁盘文件放在 `t.TempDir()`，系统状态用 `winsysfake`，组件包用假实现，事件用记录型 Emitter 收集；异步结果用 `require.Eventually` 等待

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| APP-001 | P0 | 解析合法参数 | - | 无参数、空列表、--uninstall、--uninstall --from-temp、--from-temp --uninstall | 依次为安装、安装、卸载、临时副本卸载、临时副本卸载，无错误 | 与预计一致 | Pass | TestParseLaunchMode |
| APP-002 | P0 | 未知参数报错 | - | --silent、--uninstall --silent、单独 --from-temp、位置参数 | 返回包装 errUnknownArgument 的错误 | 与预计一致 | Pass | TestParseLaunchModeRejectsInvalidArguments |
| APP-003 | P1 | 日志文件名 | 固定时间 2026-12-04 09:08:07 | 安装、卸载、临时副本卸载 | setup-20261204-090807.log、uninstall-20261204-090807.log、同前 | 与预计一致 | Pass | TestBuildLogFileName |
| APP-004 | P1 | 窗口加载的页面地址 | - | 三种模式 | /#/installer、/#/uninstaller、/#/uninstaller | 与预计一致 | Pass | TestBuildPageURL |
| APP-005 | P0 | 是否需要提权 | - | windows 未提权、windows 已提权、darwin 未提权 | true、false、false | 与预计一致 | Pass | TestShouldElevate |
| APP-006 | P0 | 全新安装读取安装信息 | 注册表没有卸载项 | GetInstallInfo | IsUpgrade 为 false、PreviousVersion 为空，DefaultInstallDir 为 ProgramFiles\DeskLink，RequiredBytes 与组件清单来自组件包 | 与预计一致 | Pass | TestGetInstallInfoFreshInstall |
| APP-007 | P0 | 已安装时读取安装信息 | 预置卸载项 DisplayVersion 1.0.0 与 InstallLocation | GetInstallInfo | IsUpgrade 为 true，PreviousVersion 为 1.0.0，DefaultInstallDir 为已有安装目录 | 与预计一致 | Pass | TestGetInstallInfoWhenInstalledReportsUpgrade |
| APP-008 | P1 | 没有组件包 | Payload 为空，PayloadError 为 ErrBundleMissing | GetInstallInfo | 错误同时满足 ErrPayloadUnavailable 与 ErrBundleMissing | 与预计一致 | Pass | TestGetInstallInfoFailsWithoutPayload |
| APP-009 | P0 | 读取许可文本 | 假组件包含 sunshine 许可 | GetLicenseText product、sunshine、missing | 依次返回产品 GPL-3.0 全文、Sunshine 许可、ErrComponentNotFound | 与预计一致 | Pass | TestGetLicenseText |
| APP-010 | P0 | 校验目录归一化与空间 | 可用空间 1 TiB，再改为所需空间减 1 字节 | ValidateInstallDir D:\Apps | NormalizedPath 为 D:\Apps\DeskLink；前者 IsEnough 为 true，后者为 false，ErrorMessage 都为空 | 与预计一致 | Pass | TestValidateInstallDirNormalizesAndChecksSpace |
| APP-011 | P1 | 空间判断含 64 MiB 余量 | 可用空间等于所需空间，再加 64 MiB | ValidateInstallDir | 前者 IsEnough 为 false，后者为 true | 与预计一致 | Pass | TestValidateInstallDirRequiresSafetyMargin |
| APP-012 | P0 | 非法目录 | - | 空串、相对路径、盘符根、含 .. 、网络路径 | 不返回 error，ErrorMessage 非空，IsEnough 为 false | 与预计一致 | Pass | TestValidateInstallDirRejectsInvalidPaths |
| APP-013 | P0 | 覆盖安装不能换目录 | 已安装在默认目录 | ValidateInstallDir D:\Apps，再传已有目录 | 前者 ErrorMessage 为"已安装在其他位置，覆盖安装必须使用原安装目录"；后者无错误且空间足够 | 与预计一致 | Pass | TestValidateInstallDirRejectsOtherLocationWhenInstalled |
| APP-014 | P0 | 安装成功 | 假组件包含四个组件文件 | Install 默认目录并创建桌面快捷方式 | 推送多条 installer:progress，最后一条为 start-services、done、100；installer:finished 的 IsSuccess 为 true、LogPath 为注入值；桌面程序已写入安装目录 | 与预计一致 | Pass | TestInstallSuccessPushesProgressAndFinished |
| APP-015 | P0 | 安装失败 | 创建服务注入错误 | Install | installer:finished 的 IsSuccess 为 false，Reason 含"服务创建失败"，FailedStepID 为 register-services，LogPath 为注入值；已写入的文件被回滚 | 与预计一致 | Pass | TestInstallFailurePushesReasonStepAndLogPath |
| APP-016 | P1 | 安装目录无效 | - | Install 相对路径 | Install 返回 nil，结束事件 IsSuccess 为 false，Reason 含"安装目录无效" | 与预计一致 | Pass | TestInstallFailureForInvalidDirectoryPushesReason |
| APP-017 | P0 | 非 Windows 平台安装 | SystemError 为 ErrUnsupportedPlatform | Install | 结束事件 IsSuccess 为 false，Reason 为"仅支持 Windows"，LogPath 为注入值 | 与预计一致 | Pass | TestInstallFailsOnUnsupportedPlatform |
| APP-018 | P0 | 并发控制 | 组件包解压阻塞中 | 再次 Install、Uninstall | 都返回 ErrBusy；放行后第一次安装成功，之后 Uninstall 不再返回 ErrBusy | 与预计一致 | Pass | TestInstallRejectsConcurrentSecondCall |
| APP-019 | P1 | 应用退出取消安装 | 组件包解压阻塞中 | ServiceShutdown | 安装被取消，结束事件 IsSuccess 为 false 且 Reason 非空 | 与预计一致 | Pass | TestShutdownCancelsRunningInstall |
| APP-020 | P0 | 读取卸载信息 | 已安装；探测器返回有会话与无会话 | GetUninstallInfo | HasActiveSession 分别为 true 与 false，InstallDir 为已有安装目录 | 与预计一致 | Pass | TestGetUninstallInfoReportsSessionAndDir |
| APP-021 | P0 | 卸载推送残留与保留的数据目录 | 已安装；desk-link 服务删除注入错误；数据目录有文件 | Uninstall KeepData=true | uninstaller:finished 的 IsSuccess 为 true，KeptDataDirs 含数据目录，Leftovers 含 desk-link 服务且项目、原因、手动处理方法都非空；数据文件保留；有 uninstaller:progress | 与预计一致 | Pass | TestUninstallPushesLeftoversAndKeptDataDirs |
| APP-022 | P0 | 不是 DeskLink 安装目录 | 没有安装标记文件 | Uninstall | 结束事件 IsSuccess 为 false，Reason 含"不是 DeskLink 的安装目录"，Leftovers 为空切片而非 nil | 与预计一致 | Pass | TestUninstallWithoutInstallMarkerPushesFailure |
| APP-023 | P0 | 非 Windows 平台卸载 | SystemError 为 ErrUnsupportedPlatform | Uninstall | 结束事件 IsSuccess 为 false，Reason 为"仅支持 Windows" | 与预计一致 | Pass | TestUninstallFailsOnUnsupportedPlatform |
| APP-024 | P0 | 以普通权限启动主应用 | 已安装 | LaunchDesktop | 注入的启动函数收到 Layout.DesktopExe 且无参数 | 与预计一致 | Pass | TestLaunchDesktopStartsInstalledDesktopUnelevated |
| APP-025 | P1 | 安装后启动用所选目录 | 安装到自选目录成功 | LaunchDesktop | 启动的路径在所选目录下 | 与预计一致 | Pass | TestLaunchDesktopAfterInstallUsesChosenDirectory |
| APP-026 | P1 | 启动失败 | 启动函数返回错误 | LaunchDesktop | 返回该错误 | 与预计一致 | Pass | TestLaunchDesktopPropagatesLaunchError |
| APP-027 | P1 | 目录选择与退出 | 注入选择函数与退出函数；另一个服务未注入 | BrowseInstallDir、Quit | 返回所选目录、退出函数调用一次；未注入时 BrowseInstallDir 返回错误、Quit 不 panic | 与预计一致 | Pass | TestBrowseInstallDirAndQuitUseInjectedActions |
| APP-028 | P0 | 判断卸载程序是否在安装目录内 | - | 安装目录内路径、正反斜杠与大小写混用、临时目录路径、名称前缀相同的兄弟目录 | 依次为 true、true、false、false | 与预计一致 | Pass | TestIsInsideInstallDir |
| APP-029 | P1 | 临时副本路径 | - | 进程号 4321 | 文件名为 DeskLink-Uninstall-4321.exe | 与预计一致 | Pass | TestBuildTempCopyPathIncludesProcessID |
| APP-030 | P0 | 复制自身到临时目录 | 临时目录已有同名旧文件 | CopySelfToTemp | 副本内容等于自身并覆盖旧文件；源文件不存在时返回错误 | 与预计一致 | Pass | TestCopySelfToTempCopiesAndOverwrites |
| APP-031 | P1 | 解析卸载程序所属安装目录 | 有卸载项；无卸载项但同目录有标记文件；两者都没有 | ResolveSelfInstallDir | 依次取卸载项登记目录、自身所在目录、未找到 | 与预计一致 | Pass | TestResolveSelfInstallDirPrefersRegistryThenMarker |
| APP-032 | P1 | 查询可用空间失败 | 可用空间查询返回错误 | ValidateInstallDir D:\Apps | 不返回 error，NormalizedPath 为 D:\Apps\DeskLink，ErrorMessage 含"可用空间失败"与底层原因，IsEnough 为 false，FreeBytes 为 0 | 与预计一致 | Pass | TestValidateInstallDirReportsFreeSpaceQueryFailure |
| APP-033 | P1 | 未注入启动函数 | 已安装；服务未配置 LaunchProcess | LaunchDesktop | 返回错误，不启动任何进程 | 与预计一致 | Pass | TestLaunchDesktopFailsWithoutLaunchAction |
| APP-034 | P1 | 会话探测失败按无会话处理 | 已安装；探测器返回错误 | GetUninstallInfo | 不返回 error，HasActiveSession 为 false，InstallDir 为已有安装目录 | 与预计一致 | Pass | TestGetUninstallInfoTreatsProbeFailureAsNoSession |
| APP-035 | P1 | 组件包缺失时读取许可文本 | 服务未注入 payload，PayloadError 为 ErrBundleMissing | GetLicenseText product | 返回错误，同时匹配 ErrPayloadUnavailable 与 ErrBundleMissing | 与预计一致 | Pass | TestGetLicenseTextFailsWithoutPayload |
| APP-036 | P1 | 不支持的平台读取卸载信息 | 系统操作接口创建失败，错误为 ErrUnsupportedPlatform | GetUninstallInfo | 返回错误，同时匹配 ErrSystemUnavailable 与 ErrUnsupportedPlatform | 与预计一致 | Pass | TestGetUninstallInfoFailsOnUnsupportedPlatform |
| APP-037 | P0 | 退出时等待安装结束 | 安装进行中，结束事件推送耗时 300ms | ServiceShutdown | 返回时结束事件已推送；之后 Install 与 Uninstall 返回 ErrShuttingDown | 与预计一致 | Pass | TestShutdownWaitsForRunningInstallToFinish |
| APP-038 | P0 | 退出时等待卸载结束 | 卸载进行中，结束事件推送耗时 300ms | ServiceShutdown | 返回时结束事件已推送 | 与预计一致 | Pass | TestShutdownWaitsForRunningUninstallToFinish |
| APP-039 | P1 | 退出等待超时 | 卸载进行中且长时间不结束，ShutdownTimeout 为 50ms | ServiceShutdown | 超过上限后返回，不阻塞窗口关闭 | 与预计一致 | Pass | TestShutdownGivesUpAfterTimeout |
| APP-040 | P1 | 不支持的平台与未注入系统接口时读取安装信息 | 组件包可用；系统操作接口创建失败为 ErrUnsupportedPlatform，或根本未注入 | GetInstallInfo | 返回错误并匹配 ErrSystemUnavailable；前者同时匹配 ErrUnsupportedPlatform | 与预计一致 | Pass | TestGetInstallInfoFailsOnUnsupportedPlatform、TestGetInstallInfoFailsWithoutInjectedSystem |
| APP-041 | P0 | 目录校验拒绝非空的已有目录 | 无已有安装；Documents/DeskLinkNotes 下已有 my-notes.txt | ValidateInstallDir | 不返回 error，ErrorMessage 等于 reasonDirNotEmpty，NormalizedPath 为该目录，IsEnough 为 false | 与预计一致 | Pass | TestValidateInstallDirRejectsNonEmptyExistingDir |
| APP-042 | P0 | 目录校验接受空目录与不存在的目录 | 无已有安装；一个已存在的空目录，一个不存在的目录 | ValidateInstallDir | ErrorMessage 为空，NormalizedPath 正确，IsEnough 为 true | 与预计一致 | Pass | 边界，TestValidateInstallDirAcceptsEmptyAndMissingDir |
| APP-043 | P0 | 已有安装且目录相同时不报非空 | 已安装且安装目录含文件 | ValidateInstallDir 传入已有安装目录 | ErrorMessage 为空，IsEnough 为 true | 与预计一致 | Pass | TestValidateInstallDirAllowsNonEmptyDirWhenSameInstallExists |
| APP-044 | P0 | 安装拒绝非空的已有目录 | 无已有安装；Documents/DeskLinkNotes 下已有 my-notes.txt | Install 传入该目录 | 结束事件 IsSuccess 为 false，Reason 等于 reasonDirNotEmpty，FailedStepID 为空，LogPath 为日志路径；my-notes.txt 内容不变且目录只有该文件 | 与预计一致 | Pass | TestInstallRejectsNonEmptyExistingDir |
| APP-045 | P0 | 静默覆盖安装沿用原目录 | 已安装 1.0.0，组件包 1.2.0 | UpgradeSilently | IsSuccess 为 true；卸载项版本 1.2.0，InstallLocation 不变；桌面程序已被新文件覆盖 | 与预计一致 | Pass | TestUpgradeSilentlyOverwritesExistingInstallInPlace |
| APP-046 | P0 | 静默覆盖保持桌面快捷方式现状 | 分别有、没有桌面快捷方式 | UpgradeSilently | 有则保留，没有则不新建 | 与预计一致 | Pass | TestUpgradeSilentlyKeepsDesktopShortcutState |
| APP-047 | P0 | 没有已有安装时静默更新失败 | 未安装 | UpgradeSilently | IsSuccess 为 false，Reason 等于 reasonNoExisting，没有写入任何安装文件 | 与预计一致 | Pass | TestUpgradeSilentlyFailsWithoutExistingInstall |
| APP-048 | P0 | 静默更新失败回滚到旧版本 | 已安装 1.0.0，创建服务失败 | UpgradeSilently | IsSuccess 为 false，Reason 含服务创建失败；卸载项仍为 1.0.0，旧文件还原 | 与预计一致 | Pass | TestUpgradeSilentlyRollsBackToOldVersionOnFailure |
| APP-049 | P1 | 静默更新与其他任务互斥 | 已有任务占用 | UpgradeSilently | IsSuccess 为 false，Reason 含 ErrBusy 文案 | 与预计一致 | Pass | TestUpgradeSilentlyRejectsConcurrentTask |
| APP-050 | P0 | 命令行参数 --silent | - | parseLaunchMode | --silent 为静默覆盖安装；与 --uninstall 或 --from-temp 同时出现报 errUnknownArgument；日志文件名为 setup-<时间>.log | 与预计一致 | Pass | TestParseLaunchMode、TestParseLaunchModeRejectsInvalidArguments、TestBuildLogFileName（apps/installer/cmd/desklink-setup） |
