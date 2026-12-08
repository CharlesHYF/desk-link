# 诊断包单元测试用例
> 测试代码：`apps/host-service/internal/diagnostics/collector_test.go`、`archive_test.go`，接入测试在 `internal/daemon/apiservers_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/diagnostics/... ./internal/daemon/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DG-001 | P0 | 压缩包包含全部部分 | 假数据源，60 条记录，服务与 Sunshine 目录各有 .log | Export | 含 manifest、ports、tailnet、connection-records（50 条）、两个 logs 条目；Sunshine 目录的 .conf 不收录；文件名为 desklink-diagnostics-20261208-102030.zip；账号与 IP 已掩码；对端只有名称与链路类型 | 与预计一致 | Pass | TestExportBuildsArchiveWithAllParts |
| DG-002 | P0 | 验收 27：条目中搜不到敏感内容 | 日志写入邮箱、tailnet IP、临时码、固定密码 | 解压全部条目搜索 | 完整邮箱、完整 tailnet IP、临时码、固定密码、对端 IP 与直连端点都搜不到 | 与预计一致 | Pass | TestExportArchiveContainsNoSecrets |
| DG-003 | P1 | 日志里设备名与回环地址保持 | 日志含 work-mac 与 127.0.0.1:47980 | Export | 原样保留 | 与预计一致 | Pass | TestExportKeepsDeviceNamesAndLoopbackInLogs |
| DG-004 | P0 | 单个日志超过 10 MB 只保留末尾 | 日志为 5 MiB a、10 MiB b、5 MiB c | Export | 条目长度等于 MaxLogBytes，不含 a，以 c 结尾 | 与预计一致 | Pass | TestExportKeepsOnlyLastMaxLogBytes |
| DG-005 | P0 | 7 天前的日志不收录 | 修改时间 18 天前的 .log | Export | 不在 logs 条目中 | 与预计一致 | Pass | TestExportSkipsLogsOlderThanRetention |
| DG-006 | P0 | 部分读取失败导出仍成功 | tailnet、端口、Sunshine 版本、系统信息都返回错误 | Export | 导出成功，manifest.errors 含四项原因，其余条目仍在 | 与预计一致 | Pass | TestExportRecordsErrorsAndContinuesWhenPartsFail |
| DG-007 | P1 | 日志目录无法读取 | 日志目录是普通文件 | Export | 导出成功，errors 非空 | 与预计一致 | Pass | TestExportRecordsErrorWhenLogDirectoryIsUnreadable |
| DG-008 | P1 | 没有任何数据来源 | Options 为空 | Export | 导出成功，文件名格式正确 | 与预计一致 | Pass | TestExportWorksWithoutAnySources |
| DG-009 | P1 | ctx 已取消 | 已取消的 ctx | Export | 返回 context.Canceled | 与预计一致 | Pass | TestExportReturnsErrorWhenContextIsCancelled |
| DG-010 | P0 | 条目写入时脱敏 | 无 | AddText 与 AddJSON 含邮箱、code、password | 内容已脱敏 | 与预计一致 | Pass | TestArchiveBuilderRedactsTextAndJSON |
| DG-011 | P0 | 日志末尾截取 | 短文件与长文件 | readFileTail | 短文件全读，长文件只取末尾，缺失文件报错 | 与预计一致 | Pass | TestReadFileTail 系列三个用例 |
| DG-012 | P0 | 接入后 LocalService.ExportDiagnostics 返回压缩包 | 起服务，日志目录含一份 .log | ExportDiagnostics | archive 非空且是合法 zip，文件名符合格式，含 manifest、tailnet 与日志条目 | 与预计一致 | Pass | TestRunExportDiagnosticsReturnsRedactedArchive |
