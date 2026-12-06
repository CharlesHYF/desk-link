# 安装所需磁盘空间回归用例
> 被测代码：`apps/installer/internal/setup/setup.go`(RequiredInstallBytes)、`steps.go`(checkSpace、writeUninstallEntry)、`apps/installer/internal/app/service.go`(GetInstallInfo、ValidateInstallDir)
> 执行命令：`cd apps/installer && go test ./internal/setup ./internal/app -race -v`
> 根因：安装写入磁盘的字节数是"组件包解压大小 + uninstall.exe 副本大小"，原实现的磁盘检查、目录校验、卸载项大小只计组件包，安装器大于 64 MiB 时检查通过但复制中途空间耗尽，被归为"复制程序文件失败"而不是"磁盘空间不足"
> 复现方式：新增用例在修复前的提交上失败，修复后通过

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| REG-SIZE-001 | P0 | 大安装器副本计入磁盘检查 | SelfExePath 为 100 MiB 稀疏文件，可用空间为 RequiredBytes + 64 MiB | Run | InstallError 步骤为 check-space，errors.Is ErrDiskInsufficient，Reason 为磁盘空间不足；安装目录与数据目录未创建 | 与预计一致 | Pass | TestRunDiskInsufficientCountsUninstallerCopy |
| REG-SIZE-002 | P0 | 磁盘检查边界含 uninstall.exe | SelfExePath 为 1 MiB 文件 | 可用空间为所需 - 1 与恰为所需(RequiredBytes + 文件大小 + 64 MiB)各 Run 一次 | 前者失败且错误含所需与可用字节数，安装目录未创建；后者安装成功 | 与预计一致 | Pass | TestRunDiskBoundaryIncludesSelfExeSize |
| REG-SIZE-003 | P0 | 卸载项大小含 uninstall.exe | SelfExePath 为 1 MiB 文件 | Run | EstimatedSizeKB 等于 (RequiredBytes + 文件大小) / 1024 | 与预计一致 | Pass | TestRunWritesUninstallEntrySizeIncludingSelfExe |
| REG-SIZE-004 | P1 | SelfExePath 文件不存在 | SelfExePath 指向不存在的文件 | Run | 在 check-space 失败，不是 ErrDiskInsufficient，Reason 不是磁盘空间不足，安装目录未创建 | 与预计一致 | Pass | 异常，TestRunFailsWhenSelfExeFileMissing |
| REG-SIZE-005 | P1 | SelfExePath 为空 | SelfExePath 为空 | Run | 在 check-space 失败，不是 ErrDiskInsufficient，安装目录未创建 | 与预计一致 | Pass | 异常，TestRunFailsWhenSelfExePathMissing |
| REG-SIZE-006 | P0 | RequiredInstallBytes 求和 | 组件包 10 MiB，SelfExePath 为 1 MiB；另一例组件包大小为负数 | RequiredInstallBytes | 返回 11 MiB；负数按 0 计，返回 1 MiB | 与预计一致 | Pass | 边界，TestRequiredInstallBytesAddsSelfExeSize |
| REG-SIZE-007 | P1 | RequiredInstallBytes 异常 | SelfExePath 为空或文件不存在 | RequiredInstallBytes | 返回错误，不含 ErrDiskInsufficient，不存在时 errors.Is os.ErrNotExist | 与预计一致 | Pass | 异常，TestRequiredInstallBytesFailsWithoutReadableSelfExe |
| REG-SIZE-008 | P0 | ValidateInstallDir 计入 uninstall.exe | SelfExePath 为 1 MiB 文件 | 可用空间依次为 RequiredBytes + 64 MiB、RequiredBytes + 文件大小 + 64 MiB - 1、RequiredBytes + 文件大小 + 64 MiB | IsEnough 依次为 false、false、true | 与预计一致 | Pass | 边界，TestValidateInstallDirRequiresSafetyMargin |
| REG-SIZE-009 | P1 | ValidateInstallDir 读取不到安装器大小 | SelfExePath 指向不存在的文件 | ValidateInstallDir | err 为空，ErrorMessage 非空，IsEnough 为 false | 与预计一致 | Pass | 异常，TestValidateInstallDirReportsMissingSelfExe |
| REG-SIZE-010 | P0 | GetInstallInfo 所需空间含 uninstall.exe | SelfExePath 为 1 MiB 文件 | GetInstallInfo | RequiredBytes 等于组件包解压大小 + 文件大小 | 与预计一致 | Pass | TestGetInstallInfoRequiredBytesIncludesSelfExe |
| REG-SIZE-011 | P1 | GetInstallInfo 读取不到安装器大小 | SelfExePath 指向不存在的文件 | GetInstallInfo | 返回错误 | 与预计一致 | Pass | 异常，TestGetInstallInfoFailsWhenSelfExeMissing |
