# 快捷方式含中文路径回归用例
> 被测代码：`apps/installer/internal/winsys/shortcut_windows.go`(Create、parseIconLocation、checkHResult)
> 执行命令：`cd apps/installer && go test ./internal/winsys -run "TestShortcut|TestParseIconLocation|TestCheckHResult" -v -count=1`(仅 Windows)
> 根因：原实现用 WScript.Shell 的 IWshShortcut.Save，内部把路径转换为系统 ANSI 代码页，代码页为 1252 的系统上中文字符变成 "?"，报 Unable to save shortcut；卸载快捷方式名 "卸载 DeskLink.lnk" 与含中文的安装目录都会受影响。修复改用 IShellLinkW + IPersistFile 的 Unicode 接口
> 复现方式：新增用例在 ANSI 代码页非 936 的 Windows 上，修复前的提交失败，修复后通过；中文代码页系统不复现

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| REG-LNK-001 | P0 | 文件名与父目录含中文 | 临时目录下尚无 "子目录" | Create，Path 为 "子目录\卸载 DeskLink.lnk"，目标目录与参数含中文，IconPath 为 "cmd.exe,0" | 返回 nil，文件存在；Load 后参数与输入一致、图标索引为 0，目标与图标路径忽略大小写后以输入的相对路径结尾(规避临时目录 8.3 短名与长名差异)；Delete 两次均为 nil，文件不存在 | 未确认，需在 Windows 实跑 | 未确认 | TestShortcutSavesNonAnsiPathAndTarget |
| REG-LNK-002 | P1 | 同路径覆盖且空字段不设置 | 已创建带参数的快捷方式 | 同路径再次 Create，Arguments 为空 | 返回 nil，目标为新值，参数为空 | 未确认，需在 Windows 实跑 | 未确认 | 边界，TestShortcutOverwritesExistingFileAndSkipsEmptyFields |
| REG-LNK-003 | P1 | 父目录路径被文件占用 | 父目录位置是一个普通文件 | Create | 返回错误且含 "创建快捷方式目录失败" | 未确认，需在 Windows 实跑 | 未确认 | 异常，TestShortcutCreateFailsWhenParentIsFile |
| REG-LNK-004 | P1 | 图标位置拆分 | 无 | 带索引、非零索引、负索引、无逗号、逗号后非数字、路径含逗号 | 路径与索引按规则拆开，无有效索引时索引为 0 | 未确认，需在 Windows 实跑 | 未确认 | 边界，TestParseIconLocationSplitsPathAndIndex |
| REG-LNK-005 | P1 | E_ACCESSDENIED 映射 | 无 | checkHResult 传入 0、1、0x80070005、0x80004005 | 成功码返回 nil；0x80070005 经 mapAccessDenied 满足 errors.Is ErrAccessDenied；其他失败码不满足 | 未确认，需在 Windows 实跑 | 未确认 | 异常，TestCheckHResultMapsAccessDenied |
