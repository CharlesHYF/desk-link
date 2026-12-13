# 诊断包单元测试用例
> 测试代码：`apps/host-service/internal/diagnostics/collector_test.go`、`archive_test.go`，接入测试在 `internal/daemon/apiservers_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/diagnostics/... ./internal/daemon/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DG-001 | P0 | 压缩包包含全部部分 | 假数据源，60 条记录，服务与 Sunshine 目录各有 .log | Export | 含 manifest、ports、tailnet、connection-records（50 条）、两个 logs 条目；Sunshine 目录的 .conf 不收录；文件名为 desklink-diagnostics-20261208-102030.zip；账号与 IP 已掩码；对端只有名称与链路类型 | 与预计一致 | Pass | TestExportBuildsArchiveWithAllParts |
| DG-002 | P0 | 验收 27：条目中搜不到敏感内容 | 日志写入邮箱、tailnet IP、临时码、固定密码 | 解压全部条目搜索 | 完整邮箱、完整 tailnet IP、临时码、固定密码、对端 IP 与直连端点都搜不到 | 与预计一致 | Pass | TestExportArchiveContainsNoSecrets |
| DG-003 | P1 | 日志里设备名与回环地址保持 | 日志含 work-mac 与 127.0.0.1:47980 | Export | 原样保留 | 与预计一致 | Pass | TestExportKeepsDeviceNamesAndLoopbackInLogs |
| DG-004 | P0 | 单个日志超过 10 MB 只保留末尾 | 日志为 10 MiB 的 a 行加不足 10 MiB 的 c 行 | Export | 截断点所在的 a 行被丢弃，条目只含完整 c 行且不超过 MaxLogBytes | 与预计一致 | Pass | TestExportKeepsOnlyLastMaxLogBytes |
| DG-005 | P0 | 7 天前的日志不收录 | 修改时间 18 天前的 .log | Export | 不在 logs 条目中 | 与预计一致 | Pass | TestExportSkipsLogsOlderThanRetention |
| DG-006 | P0 | 部分读取失败导出仍成功 | tailnet、端口、Sunshine 版本、系统信息都返回错误 | Export | 导出成功，manifest.errors 含四项原因，其余条目仍在 | 与预计一致 | Pass | TestExportRecordsErrorsAndContinuesWhenPartsFail |
| DG-007 | P1 | 日志目录无法读取 | 日志目录是普通文件 | Export | 导出成功，errors 非空 | 与预计一致 | Pass | TestExportRecordsErrorWhenLogDirectoryIsUnreadable |
| DG-008 | P1 | 没有任何数据来源 | Options 为空 | Export | 导出成功，文件名格式正确 | 与预计一致 | Pass | TestExportWorksWithoutAnySources |
| DG-009 | P1 | ctx 已取消 | 已取消的 ctx | Export | 返回 context.Canceled | 与预计一致 | Pass | TestExportReturnsErrorWhenContextIsCancelled |
| DG-010 | P0 | 条目写入时脱敏 | 无 | AddText 与 AddJSON 含邮箱、code、password | 内容已脱敏 | 与预计一致 | Pass | TestArchiveBuilderRedactsTextAndJSON |
| DG-011 | P0 | 日志末尾截取 | 短文件与长文件 | readFileTail | 短文件全读，长文件只取末尾并丢弃不完整首行，缺失文件报错 | 与预计一致 | Pass | TestReadFileTail 系列用例 |
| DG-014 | P0 | ports.json 的 is_reused_previous 取自实例的沿用上次记录 | 实例报告沿用、回退、基准恰为 41989 但未沿用、Sunshine 未运行、实例不支持报告 | GetPortsInfo | 仅沿用且已运行时为 true | 与预计一致 | Pass | TestStreamPortsSourceUsesInstanceLastBaseReport、TestStreamPortsSourceTreatsInstanceWithoutReportAsNotReused |
| DG-012 | P0 | 接入后 LocalService.ExportDiagnostics 返回压缩包 | 起服务，日志目录含一份 .log | ExportDiagnostics | archive 非空且是合法 zip，文件名符合格式，含 manifest、tailnet 与日志条目 | 与预计一致 | Pass | TestRunExportDiagnosticsReturnsRedactedArchive |
| DG-013 | P0 | 验收 27：截断点落在凭据或 IP 中间不泄露片段 | 日志含 code=654321 与 100.64.1.23，截断大小从 1 遍历到全长 | readFileTail 后 RedactText | 内容不含 654321、4.1.23、1.23 | 与预计一致 | Pass | TestReadFileTailCutInsideSecretsNeverLeaksFragments |
| DG-015 | P0 | sunshine_version 取自运行中 Sunshine 的 serverinfo | 未运行、返回 appversion、请求失败、客户端不支持 serverinfo | newSunshineVersionReader | 未运行返回空串无错误；读到版本原样返回；失败与不支持返回错误 | 与预计一致 | Pass | TestNewSunshineVersionReaderReadsServerInfoVersion |
| DG-016 | P0 | 接线后 manifest.json 含 Sunshine 版本 | 串流实例返回 appversion 2026.914.0 | newDiagnosticsCollector 后 Export | manifest.json 的 sunshine_version 为 2026.914.0 | 与预计一致 | Pass | TestNewDiagnosticsCollectorFillsSunshineVersion |
| DG-017 | P0 | 日志目录含轮转备份时一并收录 | 日志目录含 desk-link.log、desk-link.log.1、core.log、notes.txt，内容含邮箱 | Export | 含 desk-link.log、desk-link.log.1、core.log 条目，不含 notes.txt；备份内邮箱已脱敏 | 与预计一致 | Pass | TestExportIncludesRotatedLogBackups |
| DG-018 | P0 | 接线后 LocalService.ExportDiagnostics 采集 GetLogDir 目录 | 设置 DESKLINK_DATA_DIR，其下 logs 含 desk-link.log 与 desk-link.log.1，设备记录文件在另一个目录 | ExportDiagnostics | 压缩包含 logs/desk-link/desk-link.log 与 desk-link.log.1 | 与预计一致 | Pass | TestRunExportDiagnosticsReturnsRedactedArchive |
| DG-019 | P0 | 传给诊断包的 LogDir 等于 GetLogDir | 设置 DESKLINK_DATA_DIR，不配置 ConnectionStatePath | newDiagnosticsCollector 后 Export | GetLogDir 为 DESKLINK_DATA_DIR 下 logs，压缩包含其中的 desk-link.log | 与预计一致 | Pass | TestNewDiagnosticsCollectorUsesGetLogDir |
| DG-020 | P0 | Sunshine debug 日志中的配对参数在诊断包中被替换 | Sunshine 配置目录的 sunshine.log 含 `salt -- <值>`、`clientpairingsecret -- <值>`、`rikey -- <值>` | Export | logs/sunshine/sunshine.log 不含三个明文值，含 `salt -- ***`，`uniqueid` 与 `DESTINATION :: /pair` 保留 | 与预计一致 | Pass | TestExportMasksPairingParametersInSunshineDebugLog，安全回归 |
| DG-021 | P0 | 连接路径写入 connection-paths.json 且 IP 被掩码 | 假路径来源含 tailnet 直连（端点 203.0.113.5:41641）与局域网通道（192.168.1.41）两条 | Export | 两条按原顺序写入；peer_address 与 endpoint 末段为 x；channel、tailnet_link、endpoint_family、endpoint_scope 保留；全文不含 192.168.1.41 | 与预计一致 | Pass | TestExportWritesConnectionPathsWithMaskedAddresses |
| DG-022 | P1 | 没有路径来源时写入空列表 | Options.Paths 为 nil | Export | connection-paths.json 为 `[]`，manifest 无错误 | 与预计一致 | Pass | TestExportWritesEmptyConnectionPathsWithoutSource、TestExportBuildsArchiveWithAllParts |
