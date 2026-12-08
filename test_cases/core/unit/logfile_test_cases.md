# 日志文件单元测试用例
> 测试代码：`packages/core/logfile/logfile_test.go`
> 执行命令：`cd packages/core && go test ./logfile/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| LF-001 | P0 | 跨日自动切换文件 | 注入时钟 | 12-08 写一条后把时钟拨到 12-09 再写一条 | 生成 desk-link-2026-12-08.log 与 desk-link-2026-12-09.log，各含一条 | 与预计一致 | Pass | TestDailyWriterSwitchesFileAcrossDays |
| LF-002 | P0 | 打开时删除过期文件 | 目录含 8 天前、7 天前、其他前缀、非 .log 文件 | NewDailyWriter | 只删除 8 天前的同名前缀文件，其余保留 | 与预计一致 | Pass | TestNewDailyWriterRemovesFilesOlderThanRetention |
| LF-003 | P1 | 目录不存在时创建 | 多级不存在目录 | NewDailyWriter | 目录被创建 | 与预计一致 | Pass | TestNewDailyWriterCreatesMissingDirectory |
| LF-004 | P1 | 空目录或空前缀被拒绝 | 无 | 空参数 | 返回错误 | 与预计一致 | Pass | TestNewDailyWriterRejectsEmptyArguments |
| LF-005 | P0 | 写失败不 panic | 打开后删除目录并跨日 | Write | 返回错误，不 panic | 与预计一致 | Pass | TestWriteReturnsErrorWhenDirectoryIsRemoved |
| LF-006 | P0 | ListRecent 只返回近期 .log | 修改时间 2 天前与 8 天前的 .log、1 天前的 .txt | ListRecent(since 为 7 天前) | 只返回 2 天前的 .log | 与预计一致 | Pass | TestListRecentReturnsOnlyFilesModifiedAfterSince |
| LF-007 | P1 | 目录不存在返回空列表 | 目录不存在 | ListRecent | 空列表且无错误 | 与预计一致 | Pass | TestListRecentReturnsEmptyForMissingDirectory |
