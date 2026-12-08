# 卸载未保留数据时清理各用户 AppData\Local\DeskLink 回归用例
> 被测代码：`apps/installer/internal/winsys/winsys.go`(BuildUserAppDataDirs)、`apps/installer/internal/winsys/system_windows.go`(UserAppDataDirs)、`apps/installer/internal/teardown/steps.go`(listDataDirs、runRemoveData)
> 执行命令：`cd apps/installer && go test ./internal/winsys/winsysfake ./internal/teardown -run "TestBuildUserAppDataDirs|TestRunRemovesUserLocalAppData|TestRunKeepsUserLocalAppData|TestRunReportsLeftoverWhenUserAppDataListFails|TestRunKeepDataWithUserAppDataListFailure|TestRunWithCancelledContextRemoveDataLeftover" -v -count=1`，Windows 专属用例 `go test ./internal/winsys -run TestUserAppDataDirsReturnsOnlyExistingDirectories -v` 仅在 Windows 运行
> 根因：桌面端日志在 `%LOCALAPPDATA%\DeskLink\logs`，但 `UserAppDataDirs` 只拼接 `AppData\Roaming\DeskLink`，卸载引擎的 listDataDirs 与 runRemoveData 从不处理 Local 目录，未勾选保留数据时日志(含未脱敏邮箱与 IP)残留，卸载报告也不提示
> 复现方式：修复前 `BuildUserAppDataDirs` 不存在导致跨平台用例无法编译，leftover 文案用例因缺少 `%LOCALAPPDATA%\DeskLink` 失败；修复后全部通过。teardown 删除与保留两个用例只依赖 fake 的目录列表，修复前也通过，作为保护用例

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| REG-LOCALAPPDATA-001 | P0 | 用户配置目录下 Roaming 与 Local 的 DeskLink 都存在 | 一个用户配置目录，下有 `AppData\Roaming\DeskLink` 与 `AppData\Local\DeskLink` | BuildUserAppDataDirs | 返回两个目录 | 已验证（macOS 实跑通过） | 通过 | TestBuildUserAppDataDirsReturnsRoamingAndLocalWhenBothExist |
| REG-LOCALAPPDATA-002 | P0 | 只存在其中一个目录 | 只创建 Roaming 或只创建 Local | BuildUserAppDataDirs | 只返回存在的那个目录 | 已验证（macOS 实跑通过） | 通过 | 边界，TestBuildUserAppDataDirsReturnsOnlyExistingDirectory |
| REG-LOCALAPPDATA-003 | P1 | 两个目录都不存在 | 用户配置目录下没有 DeskLink 目录 | BuildUserAppDataDirs | 返回空列表 | 已验证（macOS 实跑通过） | 通过 | 边界，TestBuildUserAppDataDirsReturnsEmptyWhenNoneExist |
| REG-LOCALAPPDATA-004 | P1 | 多个用户与空路径 | 两个用户配置目录，另含一个空路径 | BuildUserAppDataDirs | 每个用户的目录都被检查，空路径被跳过 | 已验证（macOS 实跑通过） | 通过 | 边界，TestBuildUserAppDataDirsCoversEveryProfileAndSkipsEmptyPath、TestBuildUserAppDataDirsUsesGivenExistenceCheck |
| REG-LOCALAPPDATA-005 | P0 | 未保留数据时删除 Local 目录 | fake 预置 Roaming 与 Local 两个用户目录，Local 下有 `logs\desklink.log`；KeepData=false | Run | 两个目录均不存在，报告无残留 | 已验证（macOS 实跑通过） | 通过 | TestRunRemovesUserLocalAppDataWhenNotKeepingData |
| REG-LOCALAPPDATA-006 | P0 | 保留数据时保留 Local 目录 | 同上；KeepData=true | Run | 两个目录都保留并出现在 Report.KeptDataDirs | 已验证（macOS 实跑通过） | 通过 | TestRunKeepsUserLocalAppDataWhenKeepingData |
| REG-LOCALAPPDATA-007 | P1 | 用户目录列出失败时残留与提示写明两个目录 | fake 的用户目录列出返回错误 | Run | 残留项与手动处理方法同时包含 `%APPDATA%\DeskLink` 与 `%LOCALAPPDATA%\DeskLink`；KeepData=true 时保留提示同样写明两个目录 | 已验证（macOS 实跑通过） | 通过 | 异常，TestRunReportsLeftoverWhenUserAppDataListFails、TestRunKeepDataWithUserAppDataListFailureDoesNotAskToDeleteData |
| REG-LOCALAPPDATA-008 | P1 | Windows 真实用户目录只返回已存在目录 | Windows 上用户配置目录下创建 Roaming 或 Local 的 DeskLink | UserAppDataDirs | 返回目录后缀为 `appdata\roaming\desklink` 或 `appdata\local\desklink` | 未验证（未在 Windows 实跑，由 CI 的 desklink-win runner 执行） | 未验证 | TestUserAppDataDirsReturnsOnlyExistingDirectories |
| REG-LOCALAPPDATA-009 | P1 | 卸载中途取消且未保留数据时残留提示写明两个目录 | ctx 已取消；KeepData=false；fake 预置 Local 目录 | Run | remove-data 残留的手动处理方法同时包含 `%APPDATA%\DeskLink` 与 `%LOCALAPPDATA%\DeskLink`，Local 目录未被删除 | 已验证（macOS 实跑通过，修复前失败） | 通过 | 异常，TestRunWithCancelledContextRemoveDataLeftoverMentionsBothUserDirs |
