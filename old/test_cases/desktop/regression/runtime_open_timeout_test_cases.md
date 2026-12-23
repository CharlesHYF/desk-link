# 打开应用时先提示后台服务超时再自行恢复回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Windows 刚打开 DeskLink，过一段时间提示后台服务超时，稍等又恢复 | Windows x64（g8e66022）重启后台服务后立即打开应用 | 后台服务等 Sunshine 健康检查通过后才报告运行中，实机用时约 40 秒（08:55:19 启动，08:55:59 已启动）；桌面恢复只等 25 秒，08:55:45 记录"恢复后台服务失败 … 等待后台恢复超时"，之后服务进入运行中，错误清除 |

实机证据（诊断包 `desklink-diagnostics-20261210-085628.zip`）：`logs/desk-link/desk-link.log` 与 `desktop/desklink.log` 中的上述时间点。

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 恢复等待时长 | 大于实测服务启动耗时，且不小于 Sunshine 启动上限 90 秒 | `apps/desktop/internal/presence/runtime_client_test.go` `TestRuntimeOpenTimeoutCoversCoreStartupWithSlowSunshine` |
| C-02 | 恢复失败后服务进入运行中 | 清除错误提示 | `TestRuntimeRestorePublishesFailureAndClearsItWhenRunning` |

## 复现测试先失败的记录
- C-01 修复前失败：`打开应用时等待后台恢复的时长短于实测服务启动耗时，会先显示超时再自行恢复`。
