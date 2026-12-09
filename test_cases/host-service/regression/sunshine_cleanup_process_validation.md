# Sunshine 卸载进程核验回归用例

Linux CI 的清理用例在临时目录内模拟 macOS 部署。旧部署调用系统服务卸载和进程核验两个步骤。测试模拟了 `launchctl`，原生进程检查仍会执行，并因缺少 macOS 检查能力而拒绝继续卸载，导致 14 个用例提前结束。现在临时部署用例为这两项提供明确的测试实现。生产仍使用原生进程检查，无法核验时保留部署文件以供重试。

| 用例 | 环境与输入 | 预期结果 |
| --- | --- | --- |
| `TestRunExecutesCommandsInPRDOrder` 等原有清理用例 | Linux 和 macOS，模拟命令与进程核验 | 原有命令顺序、删除范围和失败处理断言全部通过 |
| `TestRunPreservesFilesWhenLegacyProcessInspectionFails` | 已核验旧 system 作业卸载，但旧进程检查失败 | 上报原错误，保留 Sunshine plist、配置、安装记录、核心服务和日志 |
| `TestRunRequiresRegisteredSunshineJobVerificationBeforeLegacyProcesses` | 可信记录登记了用户会话，查询对应 GUI 作业返回 I/O 错误 | 上报查询错误，保留用户与系统作业文件，旧进程核验未被调用 |
| `TestRunPreservesDeploymentWhenLegacyProcessInspectionUnavailable` | Linux 或无 cgo 的 macOS，使用默认进程检查 | 返回 `ErrNoConsoleUser` 并保留部署文件，停止后续清理 |
