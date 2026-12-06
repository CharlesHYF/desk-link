# 桌面更新服务单元测试用例
> 被测代码：`apps/desktop/internal/update/*.go`，测试代码：同目录 `update_test.go`
> 执行命令：`cd apps/desktop && go test ./internal/update -race -v`（需先 `npm run build` 生成 `frontend/dist`）
> 替身说明：Release 来源、下载器与安装器用桩；本机会话探测用 httptest 承载真实的 ConnectRPC LocalService 处理器

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| UPDS-001 | P0 | 检查更新推送状态事件 | 假来源返回 1.1.0，当前 1.0.0 | CheckUpdate | 返回 available；事件 update:status 依次推送 checking、available；GetUpdateStatus 与返回值一致 | 与预计一致 | Pass | TestServiceCheckUpdatePushesStatusEvents |
| UPDS-002 | P1 | 没有事件接收方 | emitter 为 nil | CheckUpdate | 不报错 | 与预计一致 | Pass | TestServiceWorksWithoutEmitter |
| UPDS-003 | P0 | 开关与更新操作转发 | - | SetAutoCheck(false)、StartUpdate | 开关生效；没有新版本时返回 ErrNoUpdate | 与预计一致 | Pass | TestServiceSetAutoCheckAndStartUpdateDelegate |
| UPDS-004 | P0 | 应用启动即检查 | - | ServiceStartup | 状态在 5 秒内变为 available | 与预计一致 | Pass | TestServiceStartupChecksOnLaunch |
| UPDS-005 | P0 | 控制端会话计数接入探测 | - | Sessions.Begin | 探测报告有会话 | 与预计一致 | Pass | TestServiceSessionsCounterIsPartOfProbe |
| UPDS-006 | P0 | 读取被控端会话状态 | httptest 实现 LocalService，发现文件指向它 | LocalSessionProbe.HasActiveSession，has_active_session 分别为真与假 | 返回对应结果，请求带 Bearer 令牌 | 与预计一致 | Pass | TestLocalSessionProbeReadsHostSessionFromLocalAPI |
| UPDS-007 | P0 | 服务不可达或令牌错误 | 发现文件缺失、端口无服务、令牌错误 | HasActiveSession | 返回错误，不会被当作有会话 | 与预计一致 | Pass | TestLocalSessionProbeReportsUnreachableService |
| UPDS-008 | P0 | 按系统选择安装器 | - | windows、darwin（含取不到应用包与读取失败）、linux | Windows 用 WindowsInstaller；macOS 用 MacInstaller 并带应用包与服务程序路径；其他系统安装返回 ErrPlatformUnsupported | 与预计一致 | Pass | TestNewInstallerSelectsPlatformFlow |
| UPDS-009 | P1 | 数据目录解析 | 环境变量、各系统 | getDataDir | 环境变量优先；macOS 为系统数据目录；Windows 为 ProgramData 下 DeskLink，缺 ProgramData 报错 | 与预计一致 | Pass | TestGetDataDirPrefersEnvironmentOverride |
| UPDS-010 | P2 | 设置与缓存路径 | - | resolveStatePath、resolveCacheDir | 位于 DeskLink 目录，文件名 update.json、目录名 updates | 与预计一致 | Pass | TestResolveStateAndCacheLiveUnderDeskLinkDirectory |
