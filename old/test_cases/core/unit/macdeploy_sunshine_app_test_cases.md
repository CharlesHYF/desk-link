# macdeploy 内置 Sunshine.app 单元测试用例
> 被测代码：`packages/core/macdeploy/macdeploy.go`、`layout.go`、`plist.go`，测试代码：`layout_test.go`、`plist_test.go`
> 执行命令：`cd packages/core && go test ./macdeploy -race -v`
> 替身说明：Layout 用空 root 与临时 root；plutil 校验在没有 plutil 的系统上跳过

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MSA-001 | P0 | Sunshine.app 路径 | 空 root | SunshineBinDir、SunshineAppBundle、SunshineBinary | 依次为 DataDir/bin、DataDir/bin/Sunshine.app、Sunshine.app/Contents/MacOS/SunshineExecutableName | 与预计一致 | Pass | TestNewLayoutEmptyRootMeansSystemRoot |
| MSA-002 | P0 | 新路径带 root 前缀 | 临时 root | 各路径方法含 SunshineAppBundle | 均为绝对路径且以 root 为前缀 | 与预计一致 | Pass | TestLayoutPathsUseRootPrefix |
| MSA-003 | P1 | 可执行文件名覆盖 | 空 root | WithSunshineExecutable("Sunshine") | SunshineBinary 使用新名称，SunshineAppBundle 不变，原布局不受影响 | 与预计一致 | Pass | TestSunshineBinaryUsesExecutableOverride |
| MSA-004 | P0 | 常量约定 | - | SunshineBundleRelativePath、SunshineExecutableName | 相对路径为 Contents/Resources/Sunshine.app；可执行文件名非空且不含 `/` | 与预计一致 | Pass | TestSunshineBundleRelativePathIsInsideAppBundle |
| MSA-005 | P0 | Sunshine plist 参数与不自启 | 空 root | BuildSunshinePlist | ProgramArguments 为 Sunshine.app 内可执行文件与 sunshine.conf；RunAtLoad 与 KeepAlive 为 false | 与预计一致 | Pass | TestBuildSunshinePlist |
| MSA-006 | P0 | core plist 不变 | 空 root | BuildCorePlist | RunAtLoad 与 KeepAlive 仍为 true | 与预计一致 | Pass | TestBuildCorePlist |
| MSA-007 | P0 | plist 通过 plutil 校验 | 系统有 plutil | 两个 plist 内容 | `plutil -lint` 退出码 0 | 与预计一致 | Pass | TestBuildPlistPassesPlutilLint |
| MSA-008 | P1 | plist 内路径不含测试 root | 临时 root | 两个 Build 函数 | 内容不含 root，含 Sunshine.app 内可执行文件的系统路径 | 与预计一致 | Pass | TestBuildPlistOmitsTestRootPrefix |
