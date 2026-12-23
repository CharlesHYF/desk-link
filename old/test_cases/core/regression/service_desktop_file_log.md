# 服务与桌面应用写入带轮转的文件日志
## 现象
Windows 服务运行时 `C:\ProgramData\DeskLink\logs` 为空，无法排查问题；macOS 的 `core.log` 由 launchd 重定向 stderr 得到，没有轮转，会无限增长。桌面应用的日志只在终端可见。

## 根因
`apps/host-service/cmd/desk-link/main.go` 与 `apps/desktop/cmd/desklink/main.go` 用 `slog.NewTextHandler(os.Stderr, nil)` 创建日志器，没有文件输出，也没有大小限制。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | 超过上限产生备份 | maxBytes 为 10，写入 10 字节后再写 3 字节 | 生成 x.log.1 含前 10 字节，x.log 含后 3 字节 | TestRotatingFileRotatesWhenExceedingMaxBytes |
| R2 | 备份个数受限 | maxBackups 为 2，连续写入 4 段内容 | 不存在 x.log.3，x.log.1 与 x.log.2 为较新的两段，最旧的被删除 | TestRotatingFileKeepsAtMostMaxBackups |
| R3 | 不保留备份 | maxBackups 为 0 | 轮转后没有 x.log.1，x.log 只含新内容 | TestRotatingFileDropsOldContentWithoutBackups |
| R4 | 并发安全 | 8 个 goroutine 各写 50 行 | 无写入错误，目录文件数不超过 maxBackups+1 | TestRotatingFileIsSafeForConcurrentWrites |
| R5 | 目录与参数 | 目录不存在、路径为目录、参数非法、关闭后写入 | 自动创建目录；其余返回错误 | TestNewRotatingFileCreatesMissingDirectory 等 |
| R6 | 桌面日志目录 | darwin、windows、其他系统、缺少 LOCALAPPDATA 或主目录 | 目录符合 `docs/modules/core/logging.md` 日志目录表，缺少依赖时返回错误 | TestDesktopLogDirPerPlatform 等 |
| R7 | 服务日志目录 | windows、darwin、其他系统、设置 DESKLINK_DATA_DIR | Windows 为 ProgramData\DeskLink\logs，macOS 等于 `Layout.LogDir`，覆盖时为其下 logs | TestGetLogDirForSystemWindowsUsesProgramData 等 |
| R8 | 服务 run 写文件 | DESKLINK_DATA_DIR 指向临时目录，initLogger 传 run | 日志与 slog 默认日志器输出都写入 `<目录>/logs/desk-link.log`；version 子命令不创建日志目录 | TestInitLoggerWritesRunLogToLogDirectory、TestInitLoggerSetsDefaultLogger、TestInitLoggerSkipsFileForOtherCommands |
| R9 | 打开失败降级 | 日志目录路径的上级是普通文件 | 日志器降级为只写 stderr，stderr 含"打开日志文件失败"警告，进程不退出，日志器可用 | TestOpenLoggerFallsBackToStderrWhenDirectoryUnavailable、TestInitLoggerFallsBackWhenLogDirectoryUnavailable |

## 预期
`go test ./packages/core/... ./apps/host-service/...` 在 macOS 与 Windows runner 均通过；R1 至 R9 在修复前因缺少 `logging` 包与 `initLogger` 无法编译，修复后通过。桌面应用入口 `initLogger` 只做装配，目录解析与降级由 R5 至 R9 覆盖。
