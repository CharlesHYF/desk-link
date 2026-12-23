# Sunshine 服务模式与服务控制单元测试用例
> 被测代码：`packages/core/sunshine/manager.go`、`service_control.go`、`service_control_windows.go`、`service_control_other.go`，测试代码：`packages/core/sunshine/manager_test.go`、`service_control_test.go`
> 执行命令：`cd packages/core && go test ./sunshine -race -v -run 'ServiceMode|Launchd|WindowsServiceControl|NewManager'`
> 替身说明：Manager 用例用假 ServiceControl 记录调用顺序，并在 Start 时用测试二进制冒充服务进程；launchd 用例用假 CommandRunner 断言 launchctl 参数；Windows 服务控制只做 `GOOS=windows go vet`，真机行为见 `docs/notes.md` 待实测

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| SVC-001 | P0 | 写配置先于启动服务 | 服务模式，BinaryPath 为空 | Start | 调用顺序为 stop、start；Start 时 sunshine.conf 已存在且 port 为探测结果；不执行 `--creds`；记录 LastBase | 与预计一致 | Pass | TestServiceModeWritesConfigBeforeStartingService |
| SVC-002 | P0 | 写配置失败不启动服务 | 配置文件位置被目录占用 | Start | 返回错误；服务控制没有任何调用；Manager 未运行 | 与预计一致 | Pass | TestServiceModeDoesNotStartServiceWhenWriteConfigFails |
| SVC-003 | P0 | 服务 Start 失败 | 假服务 Start 返回错误 | Start，再改为成功后重试 | 返回的错误同时满足 ErrServiceControlFailed 与底层错误并含服务名；Manager 未运行；重试成功 | 与预计一致 | Pass | TestServiceModeStartFailureIsWrappedAndStateResets |
| SVC-004 | P1 | 清残留失败 | 假服务 Stop 返回错误 | Start | 返回 ErrServiceControlFailed；只调用了 stop，没有 start | 与预计一致 | Pass | 异常 |
| SVC-005 | P0 | 健康检查超时停止服务 | 假服务不启动任何进程，StartTimeout 600ms | Start | 返回 ErrStartTimeout，信息含服务名、"查看 Sunshine 服务日志"与日志路径；调用顺序 stop、start、stop；不记录 LastBase | 与预计一致 | Pass | TestServiceModeHealthTimeoutStopsServiceAndExplainsLogs |
| SVC-006 | P1 | 启动期间 ctx 取消 | 同上，ctx 400ms | Start | 返回 context.DeadlineExceeded，同样调用 stop | 与预计一致 | Pass | TestServiceModeHonorsContextCancel |
| SVC-007 | P1 | 重复启动 | 已启动 | 再次 Start | 返回 ErrAlreadyRunning，不再调用服务控制 | 与预计一致 | Pass | - |
| SVC-008 | P1 | 服务退出后健康检查 | 启动成功后替身进程退出 | CheckHealth | 返回 ErrUnhealthy | 与预计一致 | Pass | 服务模式没有子进程句柄 |
| SVC-009 | P0 | 停止服务 | 已启动 | Stop，再 Stop | 第一次调用服务 Stop 并回到未运行；第二次返回 ErrNotRunning | 与预计一致 | Pass | - |
| SVC-010 | P1 | 停止失败 | 假服务 Stop 返回错误 | Stop | 返回 ErrServiceControlFailed 与底层错误；Manager 回到未运行 | 与预计一致 | Pass | 异常 |
| SVC-011 | P1 | 停止受 StopTimeout 限制 | 假服务 Stop 阻塞到 ctx 结束，StopTimeout 300ms | Stop | 3 秒内返回 context.DeadlineExceeded | 与预计一致 | Pass | 边界 |
| SVC-012 | P0 | 服务模式的二进制校验 | 服务模式 | BinaryPath 为空；不存在；相对路径；ConfigDir 非 DeskLink | 空路径通过；不存在与相对路径返回 ErrBinaryInvalid；目录不合法返回 ErrConfigDirInvalid | 与预计一致 | Pass | - |
| SVC-013 | P0 | 子进程模式保持不变 | ServiceControl 为 nil | BinaryPath 为空 | 返回 ErrBinaryInvalid；原有子进程用例（SUN-036 至 SUN-053）断言不改仍通过 | 与预计一致 | Pass | 向后兼容 |
| SVC-014 | P0 | launchd 启动已加载服务 | 假 runner，print 返回含 pid | Start | 依次执行 `kickstart system/<label>`、`print system/<label>`，不 bootstrap | 与预计一致 | Pass | - |
| SVC-015 | P0 | launchd 服务未加载 | kickstart 首次返回退出码 113 | Start | 依次执行 kickstart、`bootstrap system <plist>`、kickstart、print | 与预计一致 | Pass | - |
| SVC-016 | P1 | launchd 加载失败与其他启动错误 | bootstrap 失败；kickstart 返回 Operation not permitted | Start | 前者返回包装错误且不再 kickstart；后者不 bootstrap | 与预计一致 | Pass | 异常 |
| SVC-017 | P1 | launchd 等待 pid 出现 | print 前两次无 pid，第三次有 | Start | 共 1 次 kickstart 加 3 次 print 后成功 | 与预计一致 | Pass | - |
| SVC-018 | P1 | launchd 启动等待到期 | print 一直无 pid，ctx 50ms | Start | 返回 context.DeadlineExceeded | 与预计一致 | Pass | 异常 |
| SVC-019 | P0 | launchd 停止 | print 先有 pid 后无 pid | Stop | 依次执行 `kill SIGTERM system/<label>`、print、print 后返回 nil | 与预计一致 | Pass | - |
| SVC-020 | P0 | launchd 服务未加载或没有进程 | kill 返回 113 或 3 | Stop | 返回 nil，不执行 print | 与预计一致 | Pass | 已停止时 Stop 返回 nil |
| SVC-021 | P1 | launchd 停止后服务被卸载 | kill 成功，print 返回 113 | Stop | 返回 nil | 与预计一致 | Pass | - |
| SVC-022 | P1 | launchd 停止失败 | kill 返回 Operation not permitted；print 一直有 pid 且 ctx 50ms；print 返回无关错误 | Stop | 分别返回包装错误、context.DeadlineExceeded、包装错误 | 与预计一致 | Pass | 异常 |
| SVC-023 | P2 | launchd 服务名 | - | NewLaunchdServiceControl 后取 Name | 等于 label | 与预计一致 | Pass | 用于错误信息 |
| SVC-024 | P1 | 非 Windows 构建的 Windows 服务控制 | 非 Windows 平台 | Start、Stop | 均返回 ErrServiceUnsupported | 与预计一致 | Pass | Windows 构建下跳过，改由 `GOOS=windows go vet` 覆盖编译 |
