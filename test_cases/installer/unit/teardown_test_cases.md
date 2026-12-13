# Windows 卸载引擎单元测试用例
> 被测代码：`apps/installer/internal/teardown/teardown.go`、`steps.go`、`session.go`，测试代码：`teardown_test.go`、`leftover_test.go`
> 执行命令：`cd apps/installer && go test ./internal/teardown -race -v`
> 说明：磁盘文件放在 `t.TempDir()`，系统状态用 `winsysfake`；占用错误通过注入 `Options.RemoveAll` 模拟

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| TDN-001 | P0 | 不保留数据的完整卸载 | 已安装环境：两个服务、两条规则、卸载项、三个快捷方式、安装目录、DataDir、用户 AppData\DeskLink | KeepData=false | 服务、规则、卸载项、快捷方式、进程都不存在；安装目录、DataDir、AppData\DeskLink、开始菜单目录被删除；Leftovers 为空；各步骤依 UninstallSteps 顺序上报，virtual-display 为 skipped，其余为 done | 与预计一致 | Pass | TestRunRemovesEverythingWhenNotKeepingData |
| TDN-002 | P0 | 系统调用顺序 | 同 TDN-001 | KeepData=false | 调用记录依次为：结束进程、停止与删除 desk-link-sunshine、停止与删除 desk-link、列出规则与逐条删除、删除三个快捷方式、删除卸载项、列出界面缓存目录、列出用户目录 | 与预计一致 | Pass | TestRunCallsSystemInDocumentedOrder |
| TDN-003 | P0 | 保留数据 | 同 TDN-001 | KeepData=true | DataDir 与 AppData\DeskLink 内文件仍在并写入 KeptDataDirs；安装目录与服务被删除；remove-data 为 skipped；Leftovers 为空 | 与预计一致 | Pass | TestRunKeepsDataWhenRequested |
| TDN-004 | P0 | 不触碰其他产品的组件 | 预置 SunshineService、Tailscale 服务，Tailscale-In、Sunshine Gamestream、desklink lowercase 规则，用户自己的 Program Files\Sunshine 目录 | KeepData=false | 这些服务、规则、目录全部保留且服务仍在运行；调用记录里没有针对它们的操作 | 与预计一致 | Pass | TestRunNeverTouchesOtherProductsComponents |
| TDN-005 | P0 | 缺少安装标记 | 安装目录没有 desklink-install.json | Run | 返回 ErrNotDeskLinkInstall；没有任何系统调用与 RemoveAll 调用；服务与数据仍在 | 与预计一致 | Pass | TestRunRejectsDirectoryThatIsNotDeskLinkInstall |
| TDN-006 | P0 | 安装标记是目录 | desklink-install.json 是一个目录 | Run | 同 TDN-005 | 与预计一致 | Pass | 同上 |
| TDN-007 | P0 | 目录名不属于 DeskLink | 布局为空（安装目录为空串） | Run | 同 TDN-005 | 与预计一致 | Pass | 同上 |
| TDN-008 | P1 | 依赖接口不完整 | Dependencies.Files 为 nil | Run | 返回普通 error（不是 ErrNotDeskLinkInstall），没有系统调用，安装目录仍在 | 与预计一致 | Pass | TestRunRejectsIncompleteDependencies |
| TDN-009 | P1 | 卸载开始前 ctx 已取消 | ctx 已取消 | Run | 没有任何系统调用与删除；除 virtual-display 外每个步骤各一条残留，原因为"卸载已取消，该步骤没有执行"且 ManualAction 非空；全部步骤上报 skipped | 与预计一致 | Pass | TestRunWithCancelledContextRecordsLeftoversWithoutDeleting |
| TDN-010 | P0 | 会话探测的三种结果 | 探测器返回 true、false、出错、默认探测器、nil | CheckActiveSession | 依次得到 true、false、false、false、false，error 始终为 nil | 与预计一致 | Pass | TestCheckActiveSession |
| TDN-011 | P0 | 服务删除失败后继续 | desk-link-sunshine 的 Delete 注入错误 | KeepData=false | 残留恰好一条：服务 desk-link-sunshine，ManualAction 为"以管理员身份运行 sc delete desk-link-sunshine"；desk-link 服务、规则、安装目录、数据、卸载项仍被删除；sunshine 步骤 failed，其余 done | 与预计一致 | Pass | TestRunContinuesAfterServiceDeleteFails |
| TDN-012 | P1 | 停止服务失败仍删除 | desk-link 的 Stop 注入错误 | KeepData=false | Delete 成功，没有残留，服务被删除 | 与预计一致 | Pass | TestRunDeletesServiceEvenWhenStopFails |
| TDN-013 | P1 | 停止与删除都失败 | desk-link 的 Stop 与 Delete 都注入错误 | KeepData=false | 残留 Reason 同时包含两个错误，ManualAction 为 sc delete desk-link | 与预计一致 | Pass | TestRunReportsBothErrorsWhenStopAndDeleteFail |
| TDN-014 | P0 | 防火墙规则删除失败后继续 | DeskLink Service 的 Delete 注入错误 | KeepData=false | 残留一条，ManualAction 为"在 Windows 防火墙高级设置中删除规则 DeskLink Service"；另一条规则被删除；安装目录被删除 | 与预计一致 | Pass | TestRunContinuesAfterFirewallRuleDeleteFails |
| TDN-015 | P1 | 防火墙规则列表失败后继续 | ListNames 注入错误 | KeepData=false | 残留一条，ManualAction 说明删除名称以 DeskLink 开头的入站规则；安装目录被删除 | 与预计一致 | Pass | TestRunContinuesAfterFirewallListFails |
| TDN-016 | P1 | 结束进程失败后继续 | TerminateUnderDir 注入错误 | KeepData=false | 残留一条，ManualAction 指向任务管理器；服务与安装目录仍被删除 | 与预计一致 | Pass | TestRunContinuesAfterProcessTerminateFails |
| TDN-017 | P1 | 卸载项删除失败后继续 | DeleteUninstallEntry 注入错误 | KeepData=false | 残留"卸载项 DeskLink"，ManualAction 含注册表路径；数据目录被删除 | 与预计一致 | Pass | TestRunContinuesAfterUninstallEntryDeleteFails |
| TDN-018 | P0 | 占用文件登记重启后删除 | 整体删除安装目录与 sunshinesvc.exe 都返回占用错误 | KeepData=false | RebootRequired 为 true；残留一条，Item 为该文件，ManualAction 为"重启电脑后自动删除"；登记顺序为文件、tools 目录、sunshine 目录、安装目录；其他文件已删除；服务、卸载项、数据继续处理 | 与预计一致 | Pass | TestRunSchedulesLockedFileForRebootDelete |
| TDN-019 | P1 | 重启后删除也登记失败 | ScheduleDeleteOnReboot 注入错误，desklink.exe 占用 | KeepData=false | RebootRequired 为 false；残留 ManualAction 为"关闭占用它的程序后手动删除 <路径>"；没有登记记录 | 与预计一致 | Pass | TestRunReportsManualActionWhenRebootScheduleFails |
| TDN-020 | P0 | 卸载程序自身在安装目录内 | SelfExePath 为安装目录内的 uninstall.exe | KeepData=false | 自身文件不被删除，登记重启后删除，其他文件已删除；登记顺序为自身、安装目录；RebootRequired 为 true | 与预计一致 | Pass | TestRunSchedulesSelfExeInsideInstallDirWithoutDeletingIt |
| TDN-021 | P1 | 卸载程序自身在安装目录外 | SelfExePath 在临时目录 | KeepData=false | 与正常卸载一致：无残留、无登记、RebootRequired 为 false | 与预计一致 | Pass | TestRunIgnoresSelfExeOutsideInstallDir |
| TDN-022 | P1 | 数据目录内文件被占用 | DataDir 整体删除与 settings.json 返回占用错误 | KeepData=false | 登记顺序为文件、DataDir；AppData\DeskLink 与安装目录仍被删除；RebootRequired 为 true | 与预计一致 | Pass | TestRunSchedulesLockedDataFileForRebootDelete |
| TDN-023 | P0 | 不属于 DeskLink 的数据目录 | UserAppDataDirs 返回名为 Roaming 的目录 | KeepData=false | 该目录及内容保留，残留 Item 为"数据目录 <路径>"；DataDir 与 AppData\DeskLink 被删除 | 与预计一致 | Pass | TestRunSkipsDataDirectoryNotOwnedByDeskLink |
| TDN-024 | P1 | 用户目录列表失败 | UserAppDataDirs 注入错误 | KeepData=false | 残留一条，ManualAction 含 %APPDATA%\DeskLink；DataDir 被删除，用户目录保留 | 与预计一致 | Pass | TestRunReportsLeftoverWhenUserAppDataListFails |
| TDN-025 | P0 | 步骤之间取消 | 删除 sunshine 服务完成后取消 ctx | KeepData=false | desk-link 服务、规则、安装目录保留；残留七条，包含 desk-link 服务、程序目录、界面缓存、数据目录 | 与预计一致 | Pass | TestRunStopsRemainingStepsWhenContextCancelledMidway |
| TDN-026 | P1 | 删除文件过程中取消 | 删除第一个文件时取消 ctx，SelfExePath 在安装目录内 | KeepData=false | 残留含"目录 <安装目录>"；自身文件保留；不登记重启后删除 | 与预计一致 | Pass | TestRunStopsDeletingTreeWhenContextCancelledDuringFileRemoval |
| TDN-027 | P0 | 保留数据且用户目录列表失败 | UserAppDataDirs 注入错误 | KeepData=true | Leftovers 为空，不出现删除指令；KeptDataDirs 只含 DataDir；DataDir 与 AppData\DeskLink 仍在；remove-data 为 skipped | 与预计一致 | Pass | TestRunKeepDataWithUserAppDataListFailureDoesNotAskToDeleteData |
