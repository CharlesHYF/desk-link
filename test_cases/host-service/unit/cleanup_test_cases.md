# 卸载清理执行器单元测试用例
> 被测代码：`apps/host-service/internal/cleanup/*.go`，测试代码：同目录 `*_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/cleanup -race -v`
> 替身说明：命令用假 CommandRunner 记录，文件系统一律是临时根目录，不执行真实 launchctl、pkill、pfctl、tccutil，不触碰真实系统路径；root 用户下无法构造删除失败，对应用例自动跳过

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CLN-001 | P0 | 命令顺序与 PRD 3.1 第 5 条一致 | 完整部署 | Run | 命令依次为 pkill、bootout sunshine、bootout privacy、pfctl、tccutil ScreenCapture、tccutil Accessibility、bootout core，报告无失败 | 与预计一致 | Pass | TestRunExecutesCommandsInPRDOrder |
| CLN-002 | P0 | 文件删除与命令交错顺序 | 完整部署，命令执行前回调检查文件状态 | Run | pkill 前文件齐全；bootout sunshine 后才删其 plist；privacy 前数据与日志已删；pf 前防窥文件已删；tccutil 前 pf 文件与用户数据已删；bootout core 前自身 plist 与程序已删 | 与预计一致 | Pass | TestRunInterleavesFileRemovalWithCommandsInPRDOrder |
| CLN-003 | P0 | 所有 DeskLink 路径被删除，无关文件保留 | 完整部署，另有 Applications/Sunshine.app、用户的 Tailscale 与 Moonlight 配置、其他 LaunchDaemon、Shared 与无 Library 用户 | Run | 三个 plist 与服务程序、数据与日志目录、防窥文件、pf 文件、每个用户的四个 DeskLink 路径全部删除；无关文件全部保留 | 与预计一致 | Pass | TestRunRemovesAllDeskLinkPathsAndKeepsUnrelatedFiles |
| CLN-004 | P1 | 什么都没部署 | 空根目录 | Run | 无失败，不执行 pfctl，仍执行自身 bootout | 与预计一致 | Pass | TestRunWithNothingDeployedSucceedsWithoutPfctl |
| CLN-005 | P0 | 命令失败时继续并跳过自身移除 | bootout sunshine 返回退出码 5 | Run | 报告一条失败（步骤为移除 Sunshine 服务，可 errors.Is 到原错误）；privacy、pfctl、tccutil 仍执行；不执行 bootout core；自身 plist 与程序保留；数据与用户数据已删除 | 与预计一致 | Pass | TestRunContinuesAfterCommandFailureAndSkipsSelfRemoval |
| CLN-006 | P0 | 文件删除失败时继续并跳过自身移除 | 数据目录内有无写权限的子目录 | Run | 报告一条失败（删除数据与日志目录）；日志目录与用户数据仍被删除；不执行 bootout core | 与预计一致 | Pass | TestRunContinuesAfterFileRemovalFailureAndSkipsSelfRemoval，root 下跳过 |
| CLN-007 | P0 | 无匹配进程与服务未加载视为成功 | pkill 退出码 1；launchctl 退出码 113 与 3 | Run | 无失败，仍执行自身移除 | 与预计一致 | Pass | TestRunTreatsNoMatchAndNotLoadedAsSuccess |
| CLN-008 | P1 | pkill 其他退出码 | pkill 退出码 2 | Run | 报告一条失败（结束界面与 Moonlight），不执行 bootout core | 与预计一致 | Pass | TestRunRecordsPkillFailureOtherThanNoMatch |
| CLN-009 | P0 | tccutil 失败不进入失败步骤 | 两个 tccutil 命令都失败 | Run | 报告无失败，第二个 tccutil 仍执行，自身移除仍执行 | 与预计一致 | Pass | TestRunIgnoresTccutilFailureInReport |
| CLN-010 | P1 | pfctl 失败 | pfctl 退出码 1 | Run | 报告一条失败（清除 pf 规则），pf 文件仍被删除，不执行 bootout core | 与预计一致 | Pass | TestRunRecordsPfctlFailureButStillRemovesAnchorFile |
| CLN-011 | P0 | 残留模式 | IsResidueMode 为 true | Run | 不执行 pkill 与 bootout core，其余命令照常；自身 plist 与程序保留；数据与用户数据删除 | 与预计一致 | Pass | TestRunResidueModeSkipsPkillAndSelfRemoval |
| CLN-012 | P1 | 日志目录删除前的失败写入 Logger | pkill 退出码 2，传入文本 Logger | Run | Logger 输出包含失败步骤名；失败消息没有通过 logger 命令写出 | 与预计一致 | Pass | TestRunWritesFailureToLoggerBeforeLogDirRemoved |
| CLN-013 | P1 | 日志目录删除后的失败写入系统日志 | bootout privacy 失败 | Run | 执行 `logger -t desk-link <消息>`，消息含步骤名与标签；Logger 不再输出该消息 | 与预计一致 | Pass | TestRunWritesFailureToSystemLogAfterLogDirRemoved |
| CLN-014 | P2 | logger 命令失败时回退 | logger 命令也失败 | Run | 失败消息回退写入 Logger | 与预计一致 | Pass | TestRunFallsBackToLoggerWhenSystemLogCommandFails |
| CLN-015 | P0 | 路径校验拒绝非 DeskLink 路径 | Applications/Sunshine.app、Application Support/Tailscale、相对路径、含 .. 路径 | removeOwnedPath | 均返回 ErrPathInvalid，目录保留 | 与预计一致 | Pass | TestRemoveOwnedPathRejectsPathsOutsideDeskLink |
| CLN-016 | P1 | 路径不存在、目录树、符号链接 | 不存在路径；多层目录；名为 DeskLink 的符号链接指向无关目录 | removeOwnedPath | 不存在视为成功；目录树被删；只删链接，被指向目录保留 | 与预计一致 | Pass | TestRemoveOwnedPathTreatsMissingPathAsSuccess、TestRemoveOwnedPathDeletesDirectoryTree、TestRemoveOwnedPathDoesNotFollowSymlinkToForeignTarget |
| CLN-017 | P1 | 命令错误判断 | 退出码 113、3、stderr 含 Could not find、权限错误、普通错误、包装后的退出错误 | isServiceNotLoaded、isExitCode | 前三者为未加载；权限与普通错误不是；包装错误仍能取出退出码 | 与预计一致 | Pass | TestIsServiceNotLoaded、TestIsExitCodeUnwrapsWrappedErrors |
| CLN-018 | P0 | 枚举用户主目录 | alice 有 Library；bob 无；carol 的 Library 是文件；.localized 是文件 | listUserHomes | 只返回 alice；根目录不存在返回空；根路径是文件时返回错误 | 与预计一致 | Pass | TestListUserHomesReturnsOnlyDirectoriesWithLibrary、TestListUserHomesMissingRootReturnsEmpty、TestListUserHomesReportsUnreadableRoot |
| CLN-019 | P0 | 删除每个用户的 DeskLink 数据 | 两个用户各有 `UserDataPaths` 返回的全部 DeskLink 路径与 Tailscale、Moonlight 数据 | removeUserData | DeskLink 路径删除，其他保留，无失败；UsersRoot 不可读时记一条失败 | 与预计一致 | Pass | TestRemoveUserDataDeletesEveryUserDeskLinkPath、TestRemoveUserDataRecordsFailureWhenUsersRootUnreadable |
| CLN-020 | P2 | UsersRoot 默认值 | 未设置 UsersRoot | newCleaner | 取部署根目录下的 Users | 与预计一致 | Pass | TestNewCleanerDefaultsUsersRootUnderLayoutRoot |
| CLN-021 | P1 | pf anchor 目录无法检查 | /etc/pf.anchors 是普通文件，stat 返回非不存在错误 | Run | 报告一条失败（清除 pf 规则），不执行 pfctl 与 bootout core，用户数据仍被删除 | 与预计一致 | Pass | TestRunRecordsFailureWhenPacketFilterAnchorDirectoryIsNotReadable |
| CLN-022 | P0 | 删除 WebKit 网站数据 | 用户有 `Library/WebKit/com.desklink.app/WebsiteData` 与其他应用的 WebKit 目录 | removeUserData | DeskLink 的删除，其他应用的保留，无失败 | 与预计一致 | Pass | TestRegressionRemoveUserDataDeletesWebKitWebsiteData |
| CLN-023 | P0 | 用户目录中的符号链接父目录 | `Library/Application Support` 指向主目录外的 victim，victim 下有 `DeskLink/important.txt` | removeUserData | victim 内文件保留并记录失败，其他路径照常删除 | 与预计一致 | Pass | TestRegressionRemoveUserDataDoesNotFollowSymlinkedParentDirectory |
