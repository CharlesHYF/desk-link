# 诊断包导出与被控会话订阅单元测试用例
> 测试代码：`apps/desktop/internal/deskservice/`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test -race ./internal/deskservice/...`

## 诊断包导出
| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| DG-001 | P0 | 用户取消保存对话框 | 假本地客户端返回诊断包，假对话框返回空串 | ExportDiagnostics | isCancelled 为 true、filePath 为空；输出目录没有任何文件 | 与预计一致 | Pass | TestExportDiagnosticsCancelledWritesNothing（`diagnostics_test.go`） |
| DG-002 | P0 | 合并本机服务条目与脱敏的桌面端日志 | 日志目录含当天日志（有邮箱与 code=123456）、10 天前的日志、非 .log 文件 | ExportDiagnostics | 目标 zip 含本机服务全部条目与 `desktop/<当天日志>`；邮箱变为 a***@example.com，123456 不出现；旧日志与非日志文件不导出；不残留临时文件 | 与预计一致 | Pass | TestExportDiagnosticsMergesServiceArchiveAndRedactedDesktopLogs（`diagnostics_test.go`） |
| DG-003 | P1 | 保存对话框默认值 | HOME 下有 Desktop 目录；本机服务建议文件名 desklink-diagnostics-20261208.zip | ExportDiagnostics | 对话框默认目录为桌面，默认文件名为建议文件名 | 与预计一致 | Pass | TestExportDiagnosticsDialogOptions（`diagnostics_test.go`） |
| DG-004 | P1 | 覆盖已有文件 | 目标路径已有文件 | ExportDiagnostics | 导出成功，目标为新 zip | 与预计一致 | Pass | TestExportDiagnosticsOverwritesExistingFile（`diagnostics_test.go`） |
| DG-005 | P0 | 本机服务未运行 | 发现文件读取失败 | ExportDiagnostics | 返回错误文案 `本机服务未运行，无法导出诊断包`，不打开保存对话框 | 与预计一致 | Pass | TestExportDiagnosticsServiceUnavailable（`diagnostics_test.go`） |
| DG-006 | P0 | 真实连接被拒绝按未运行处理 | 发现文件指向已关闭的端口 | ExportDiagnostics | 返回 ErrDiagnosticsServiceUnavailable，不打开保存对话框 | 与预计一致 | Pass | TestExportDiagnosticsRefusedConnectionReturnsStoppedMessage（`client_test.go`） |
| DG-007 | P1 | 本机服务返回其他错误 | 服务端返回 Internal | ExportDiagnostics | 返回包装错误，错误码仍为 Internal，不打开保存对话框 | 与预计一致 | Pass | TestExportDiagnosticsServiceError（`diagnostics_test.go`） |
| DG-008 | P0 | 失败不留残缺文件 | 返回的诊断包不是 zip；目标目录不存在 | ExportDiagnostics | 分别返回 `解析本机服务诊断包失败`、`创建诊断包临时文件失败`；输出目录无文件 | 与预计一致 | Pass | TestExportDiagnosticsFailuresLeaveNoFile（`diagnostics_test.go`） |
| DG-009 | P1 | 保存对话框出错或缺失 | 对话框返回错误；未注入对话框 | ExportDiagnostics | 分别返回包装了原错误的错误、errSaveDialogUnavailable | 与预计一致 | Pass | TestExportDiagnosticsDialogErrors（`diagnostics_test.go`） |
| DG-010 | P1 | 单个日志不可读不让导出失败 | 一个日志权限为 000（Windows 跳过） | ExportDiagnostics | 导出成功，可读日志在 desktop/ 下，不可读日志不在，`desktop/errors.txt` 记录该文件 | 与预计一致 | Pass | TestExportDiagnosticsRecordsUnreadableDesktopLog（`diagnostics_test.go`） |
| DG-011 | P1 | 日志目录不存在 | 删除日志目录 | ExportDiagnostics | 导出成功，只含本机服务条目 | 与预计一致 | Pass | TestExportDiagnosticsWithoutDesktopLogDirStillExports（`diagnostics_test.go`） |
| DG-012 | P0 | 末尾截取与不完整行 | 文件超过上限；没有换行符的长文件；文件不存在 | readFileTail | 超限时只取末尾并丢弃不完整的第一行；没有换行符时为空；不存在返回错误 | 与预计一致 | Pass | TestReadFileTailDropsPartialFirstLine（`diagnostics_test.go`） |
| DG-013 | P2 | 建议文件名只保留文件部分 | 含路径、空串、空白 | getSuggestedFileName | 去掉目录部分；空与空白用 desklink-diagnostics.zip | 与预计一致 | Pass | TestGetSuggestedFileName（`diagnostics_test.go`） |
| DG-014 | P0 | 默认客户端对真实服务导出 | 真实 ConnectRPC 服务端实现 ExportDiagnostics 与 WatchActiveSession | ExportDiagnostics | 默认文件名取服务端 suggested_file_name，目标 zip 含服务端条目 | 与预计一致 | Pass | TestDefaultClientsWatchSessionAndExportDiagnosticsAgainstRealServer（`client_test.go`） |
| DG-015 | P0 | 桌面端日志目录含轮转备份时一并导出 | 日志目录含 desklink.log、desklink.log.2、desklink.log.bak，内容含邮箱 | ExportDiagnostics | desktop/ 下含 desklink.log 与 desklink.log.2，不含 .log.bak；备份内邮箱已脱敏 | 与预计一致 | Pass | TestExportDiagnosticsIncludesRotatedDesktopLogBackups（`diagnostics_test.go`）；日志目录解析由 `packages/core/logging` 的 `TestDesktopLogDirPerPlatform` 等覆盖 |
| DG-016 | P0 | Moonlight 日志中的配对参数在导出时被替换 | Moonlight-1796975029.log 含 getservercert、pairchallenge、serverchallengeresp 三条请求 URL | ExportDiagnostics | desktop/moonlight/Moonlight-1796975029.log 不含 salt、clientchallenge、serverchallengeresp 明文，含 `&salt=***&clientcert=***`，uniqueid、uuid、devicename 保留 | 与预计一致 | Pass | TestExportDiagnosticsMasksMoonlightPairingParameters，安全回归 |

## 被控会话订阅
| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| SW-001 | P0 | 开始与结束各推送两次 | 假流，已登记监听方 | 推送会话开始、会话结束 | 监听方与 `desk:active-session` 事件各收到两次，载荷依次为有会话（含控制端名与会话 ID）、无会话 | 与预计一致 | Pass | TestSessionWatchPushesStartAndEndToListenersAndEvents（`session_watch_test.go`） |
| SW-002 | P0 | 事件载荷字段名 | 无 | 序列化 ActiveSessionState | JSON 字段为 hasActiveSession、clientName、sessionId | 与预计一致 | Pass | TestActiveSessionEventPayloadJSONFieldNames（`session_watch_test.go`） |
| SW-003 | P1 | 相同状态不重复推送 | 假流 | 连续推送两条相同状态，再推送会话 ID 不同的状态 | 只推送两次：首次与会话替换 | 与预计一致 | Pass | TestSessionWatchSkipsRepeatedState（`session_watch_test.go`） |
| SW-004 | P0 | 流断开按无会话处理并重连 | 假流，会话进行中 | 第一条流以错误结束，重连后新流推送新会话 | 依次收到有会话、无会话、新会话；订阅调用至少两次；首次重连等待 1 秒 | 与预计一致 | Pass | TestSessionWatchReconnectsAfterStreamEnds（`session_watch_test.go`） |
| SW-005 | P1 | 本机服务不可用时退避 | 发现文件读取失败，之后恢复 | 启动服务 | 等待时长 1、2、4、8 秒翻倍，期间不订阅；恢复后订阅成功 | 与预计一致 | Pass | TestSessionWatchBacksOffWhileServiceUnavailable（`session_watch_test.go`） |
| SW-006 | P1 | 监听方 panic 不影响订阅 | 一个监听方 panic，另一个正常 | 推送开始与结束 | panic 被记录，另一个监听方仍收到两次 | 与预计一致 | Pass | TestSessionWatchKeepsPublishingAfterListenerPanic（`session_watch_test.go`） |
| SW-007 | P1 | 客户端不支持订阅时结束循环 | 本地客户端没有 WatchActiveSession | StartSessionWatch 后立即停止 | 不推送事件，不无限重试 | 与预计一致 | Pass | TestSessionWatchStopsWhenClientCannotWatch（`session_watch_test.go`） |
| SW-008 | P0 | ServiceStartup 不启动会话订阅 | 未调用 StartSessionWatch | 启动服务 | 节点状态订阅照常，被控会话订阅调用为 0，既有节点状态监视测试不受影响 | 与预计一致 | Pass | TestServiceStartupDoesNotStartSessionWatch（`session_watch_test.go`） |
| SW-009 | P1 | 关闭服务后不再推送 | 假流，会话进行中 | ServiceShutdown | 事件数不变，退出造成的断开不推送无会话 | 与预计一致 | Pass | TestSessionWatchStopsPublishingAfterShutdown（`session_watch_test.go`） |
| SW-010 | P0 | 默认客户端订阅真实服务 | 真实 ConnectRPC 服务端 | 启动服务 | 收到 `desk:active-session` 事件，载荷与服务端消息一致 | 与预计一致 | Pass | TestDefaultClientsWatchSessionAndExportDiagnosticsAgainstRealServer（`client_test.go`） |
