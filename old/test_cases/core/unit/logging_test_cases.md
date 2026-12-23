# 轮转日志单元测试用例
> 测试代码：`packages/core/logging/list_test.go`（轮转与目录解析的用例在同目录 `rotate_test.go`、`logdir_test.go`、`logging_test.go`）
> 执行命令：`cd packages/core && go test ./logging/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| LG-001 | P0 | 匹配 .log 与 .log.N 并排序 | 目录含 desk-link.log、desk-link.log.1、desk-link.log.2、core.log、desklink.log.10，修改时间均在 since 之后 | ListRecentLogFiles | 返回五个文件的完整路径，按路径排序 | 与预计一致 | Pass | TestListRecentLogFilesMatchesLogAndRotatedBackups |
| LG-002 | P0 | 其他名称跳过 | 目录含 notes.txt、.log.bak、.log.、.log.1.gz、无扩展名文件、名为 nested.log 的子目录 | ListRecentLogFiles | 返回空列表 | 与预计一致 | Pass | TestListRecentLogFilesSkipsOtherNames |
| LG-003 | P0 | 早于或等于 since 的文件跳过 | 修改时间早于、等于、晚于 since 的 .log 与一个早于 since 的 .log.1 | ListRecentLogFiles | 只返回晚于 since 的文件 | 与预计一致 | Pass | TestListRecentLogFilesSkipsFilesNotNewerThanSince |
| LG-004 | P0 | 目录不存在返回空列表 | 不存在的目录 | ListRecentLogFiles | 返回非 nil 空列表，无错误 | 与预计一致 | Pass | TestListRecentLogFilesReturnsEmptyWhenDirectoryMissing |
| LG-005 | P1 | 路径是文件时返回错误 | 路径指向普通文件 | ListRecentLogFiles | 返回错误 | 与预计一致 | Pass | TestListRecentLogFilesReturnsErrorWhenPathIsFile |
