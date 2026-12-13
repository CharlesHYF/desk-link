# Moonlight 日志记录与诊断包收集回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-13

**作废说明**：C-01 作废（2026-12-13，决定 81）：`Pair` 不再启动 Moonlight，没有配对输出可记录，测试已删除；C-03 改为经 `Stream` 新建输出日志，测试改名为 `TestStreamKeepsLatestOutputLogsOnly`。

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | Windows 上 `%APPDATA%\DeskLink\moonlight` 没有任何 `Moonlight-*.log`，配对失败时无法查看 Moonlight 一侧的原因 | Windows 控制端连接对端，配对失败后打开 Moonlight 配置目录 | Moonlight 6.2.0 在 Windows 上只在标准错误未被重定向时才写日志文件，DeskLink 配对时把输出接到内存缓冲、串流时接到空设备 |
| R-02 | 诊断包不含 Moonlight 日志，macOS 上已有的 `Moonlight-*.log` 也要用户手动找 | 任一平台导出诊断包 | 诊断包只收集桌面端与服务日志目录 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 开启输出记录时执行配对，Moonlight 输出 `Incorrect PIN` 后退出 | 配置目录出现 `Moonlight-desklink-<毫秒时间戳>.log` 且含该输出，错误信息仍带输出末尾 | `apps/desktop/internal/moonlight/moonlight_test.go` `TestPairWritesMoonlightOutputToLogFileWhenOutputLogged` |
| C-02 | 开启输出记录时启动串流 | 串流进程的输出写入同目录日志文件 | `apps/desktop/internal/moonlight/process_test.go` `TestStreamWritesMoonlightOutputToLogFileWhenOutputLogged` |
| C-03 | 目录里已有 12 个 DeskLink 输出日志 | 新建一次后只保留最新 10 个，最旧的被删除 | `TestStreamKeepsLatestOutputLogsOnly`（2026-12-13 改为经 `Stream` 新建日志） |
| C-04 | 导出诊断包 | 最近 7 天的 `Moonlight-*.log` 脱敏后写入 `desktop/moonlight/`，`Moonlight.ini` 等配置文件不导出 | `apps/desktop/internal/deskservice/diagnostics_test.go` `TestExportDiagnosticsIncludesRedactedMoonlightLogs` |

## 复现测试先失败的记录
- C-01：`Should NOT be empty, but was []`，`应写出 Moonlight 输出日志`。
- C-02：`Condition never satisfied`。
- C-04：`Should be true`，`追加 Moonlight 日志`。
