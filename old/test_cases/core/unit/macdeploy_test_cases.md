# macOS 部署单元测试用例
> 被测代码：`packages/core/macdeploy/*.go`、`packages/core/version/version.go`，测试代码：同目录 `*_test.go`
> 执行命令：`cd packages/core && go test ./macdeploy ./version -race -v`
> 替身说明：状态查询用假 CommandRunner 与临时 root 目录；非 darwin 平台上 macOS 专属用例自动跳过，unsupported 用例只在非 darwin 平台执行

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MAC-001 | P0 | 相对路径 root 被拒绝 | - | `relative/root` | 返回 ErrPathInvalid | 与预计一致 | Pass | TestNewLayoutRejectsRelativeRoot |
| MAC-002 | P0 | 空 root 对应系统根 | - | `""` | 各方法返回 prd 约定的系统路径 | 与预计一致 | Pass | TestNewLayoutEmptyRootMeansSystemRoot |
| MAC-003 | P0 | 临时 root 前缀与绝对路径 | 临时目录 | 各路径方法 | 均为绝对路径且以 root 为前缀；SystemPath 还原系统路径 | 与预计一致 | Pass | TestLayoutPathsUseRootPrefix |
| MAC-004 | P1 | 用户数据路径 | - | `/Users/alice` | 返回五个路径（含 `Library/WebKit/com.desklink.app`）且都通过 ValidateOwnedPath | 与预计一致 | Pass | TestLayoutUserDataPaths |
| MAC-005 | P0 | 自有路径校验 | - | DeskLink 数据目录、com.desklink.app 缓存、大小写变体 | 通过 | 与预计一致 | Pass | TestValidateOwnedPath |
| MAC-006 | P0 | 非自有路径被拒绝 | - | `/Library/Application Support`、`/Applications/Sunshine.app`、含 `..`、相对、空、根 | 返回 ErrPathInvalid | 与预计一致 | Pass | 清理前校验 |
| MAC-007 | P0 | core plist 内容 | - | BuildCorePlist | 可被 encoding/xml 解析；Label、ProgramArguments、RunAtLoad、KeepAlive、日志路径与约定一致 | 与预计一致 | Pass | TestBuildCorePlist |
| MAC-008 | P0 | sunshine plist 内容 | - | BuildSunshinePlist | 同上，另有 WorkingDirectory | 与预计一致 | Pass | TestBuildSunshinePlist |
| MAC-009 | P0 | plist 不含测试 root | 临时 root | 两个 Build 函数 | 内容不含 root，含系统根路径 | 与预计一致 | Pass | TestBuildPlistOmitsTestRootPrefix |
| MAC-010 | P1 | plist 转义 | 路径含 `&`、`<`、`>` | writeDaemonEntries | 输出为 `&amp;` `&lt;` `&gt;`，解析回原值 | 与预计一致 | Pass | 异常输入 |
| MAC-011 | P0 | 未部署且无残留 | darwin，空 root | QueryStatus | not-deployed，HasResidue=false | 与预计一致 | Pass | |
| MAC-012 | P0 | 未部署有残留 | darwin，仅 DataDir 或仅 LogDir 存在 | QueryStatus | not-deployed，HasResidue=true | 与预计一致 | Pass | |
| MAC-013 | P1 | plist 缺失 | darwin，缺 sunshine plist | QueryStatus | not-deployed | 与预计一致 | Pass | |
| MAC-014 | P0 | 版本不同 | darwin，helper 输出 `0.9.0` | expected 1.0.0 | outdated，ServiceVersion=0.9.0 | 与预计一致 | Pass | |
| MAC-015 | P0 | helper 执行失败 | darwin，helper 返回错误 | QueryStatus | outdated，不返回 error | 与预计一致 | Pass | |
| MAC-016 | P0 | launchctl 非零退出 | darwin，core 或 sunshine 的 print 失败 | QueryStatus | stopped | 与预计一致 | Pass | |
| MAC-017 | P0 | 全部正常 | darwin，版本一致且 print 成功 | QueryStatus | ready，调用顺序为 helper version、print core、print sunshine | 与预计一致 | Pass | |
| MAC-018 | P1 | 非 darwin 平台 | 非 darwin | QueryStatus | unsupported | 未执行 | Skip | 当前在 macOS 上运行，用例按平台跳过 |
| MAC-019 | P1 | ExecRunner 输出与错误 | - | `echo hello`；`exit 3` 且 stderr 有内容；不存在的命令 | 返回 stdout；ExitError 含退出码 3 与 stderr；不存在的命令返回错误 | 与预计一致 | Pass | |
| MAC-020 | P0 | 安装记录往返 | 临时 root | 写入后读取 | 三个字段一致，JSON 字段为 appBundlePath、version、installedAt | 与预计一致 | Pass | |
| MAC-021 | P1 | 安装记录权限与临时文件 | 写入两次 | 读取目录 | 权限 0644，无 .part 残留，内容为最后一次 | 与预计一致 | Pass | |
| MAC-022 | P0 | 安装记录缺失或损坏 | 无文件；内容 `{broken` | ReadInstallRecord | 缺失返回 ErrRecordMissing；损坏返回非 ErrRecordMissing 的错误 | 与预计一致 | Pass | |
| MAC-023 | P0 | 暂停标记有效与过期 | 写入 5 分钟 | 4 分钟后、5 分钟后、1 小时后检查 | true、false、false | 与预计一致 | Pass | |
| MAC-024 | P0 | 暂停时长截断 | 写入 3 小时 | 29 分 59 秒、30 分 1 秒后检查 | true、false | 与预计一致 | Pass | MaxPauseDuration |
| MAC-025 | P1 | 暂停标记内容格式 | 写入 1 分钟 | 读取文件 | 仅含 `until`，RFC3339 | 与预计一致 | Pass | |
| MAC-026 | P0 | 非正时长 | - | 0、-1 分钟 | 返回错误，不生成文件 | 与预计一致 | Pass | 边界 |
| MAC-027 | P0 | 暂停标记缺失与损坏 | 无文件；`not json`、空、非法时间、`{}` | IsWatchPaused | 缺失 false 无错误；损坏 false 并返回错误 | 与预计一致 | Pass | |
| MAC-028 | P1 | 删除暂停标记 | 无文件；有文件 | RemovePauseMarker | 均不报错，删除后 IsWatchPaused 为 false | 与预计一致 | Pass | |
| VER-001 | P0 | 版本默认值 | - | Get() | `0.0.0-dev` | 与预计一致 | Pass | TestGetReturnsDevDefault |
| VER-002 | P0 | 链接参数注入 | 临时 main 程序 | `go build -ldflags "-X <包>.Version=9.8.7-test"` 后运行 | 输出 `9.8.7-test`，证明 Makefile 使用的变量名正确 | 与预计一致 | Pass | `bin/desk-link version` 待 host-service 实现后另行验证 |
