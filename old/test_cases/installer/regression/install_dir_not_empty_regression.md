# 全新安装拒绝非空安装目录回归用例
> 被测代码：`apps/installer/internal/setup/setup.go`(Run、ValidateFreshInstallDir)、`apps/installer/internal/app/service.go`(ValidateInstallDir、buildInstallFailure)
> 执行命令：`cd apps/installer && go test ./internal/setup ./internal/app -race -v`
> 根因：`layout.NormalizeInstallDir` 对最后一级以 DeskLink 开头的目录原样使用，全新安装不检查目录是否已有内容，`prepareInstallDir` 直接把文件解压进去；卸载对整个安装目录执行 removeTree，安装前就在 D:\DeskLink 或 D:\Documents\DeskLinkNotes 里的用户文件被永久删除
> 复现方式：新增用例在修复前的提交上失败(Run 返回成功，路径是文件时错误为复制失败而不是 ErrInstallDirNotEmpty)，修复后通过

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| REG-DIR-001 | P0 | 全新安装拒绝已有用户文件的目录 | 注册表无记录；`Documents/DeskLinkNotes` 下已有 `my-notes.txt`，以该目录为安装目录 | setup.Run | errors.Is ErrInstallDirNotEmpty；my-notes.txt 仍在且内容不变；目录下没有 desklink-install.json 与 uninstall.exe；调用记录只有注册表读取，无服务、防火墙、注册表写入 | 与预计一致 | Pass | TestRunRejectsNonEmptyExistingInstallDir |
| REG-DIR-002 | P0 | 目录内已有 desklink-install.json 也拒绝 | 注册表无记录；安装目录内只有 desklink-install.json | setup.Run | errors.Is ErrInstallDirNotEmpty，不写入程序文件 | 与预计一致 | Pass | 边界，TestRunRejectsExistingInstallDirContainingMarkerFile |
| REG-DIR-003 | P0 | 安装路径是普通文件 | 注册表无记录；安装目录路径上是一个文件 | setup.Run | errors.Is ErrInstallDirNotEmpty，文件内容不变 | 与预计一致 | Pass | 异常，TestRunRejectsInstallDirThatIsAFile |
| REG-DIR-004 | P0 | 已存在的空目录与不存在的目录仍可安装 | 注册表无记录；目录为空，或目录不存在 | setup.Run | 安装成功 | 与预计一致 | Pass | 边界，TestRunInstallsIntoExistingEmptyDir、TestRunInstallsIntoMissingInstallDir |
| REG-DIR-005 | P0 | 覆盖安装行为不变 | 注册表有记录且目录相同，目录内有旧版本文件 | setup.Run | 安装成功，IsUpgrade 为 true | 与预计一致 | Pass | TestRunUpgradeIntoNonEmptyDirStillSucceeds |
| REG-DIR-006 | P0 | 目录校验提示非空 | 注册表无记录；目录已存在且非空 | ValidateInstallDir | error 为空，ErrorMessage 等于 reasonDirNotEmpty，NormalizedPath 正确 | 与预计一致 | Pass | TestValidateInstallDirRejectsNonEmptyExistingDir |
| REG-DIR-007 | P1 | 目录校验不误报 | 空目录；或已有安装且目录相同(非空) | ValidateInstallDir | ErrorMessage 为空 | 与预计一致 | Pass | 边界，TestValidateInstallDirAcceptsEmptyAndMissingDir、TestValidateInstallDirAllowsNonEmptyDirWhenSameInstallExists |
| REG-DIR-008 | P0 | 安装结束事件给出可读原因 | 注册表无记录；目录已存在且非空 | Install | IsSuccess 为 false，Reason 等于 reasonDirNotEmpty，用户文件不变 | 与预计一致 | Pass | TestInstallRejectsNonEmptyExistingDir |
