# macOS 核心服务退出后频繁唤醒与重复告警回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 用户退出 DeskLink 后，`launchctl print system/com.desklink.core` 的 runs 每 15 秒加 1（实机 25 分钟内到 156） | 应用放在 `~/Documents` 下，部署后退出 DeskLink，观察 runs 与 `/Library/Logs/DeskLink/desk-link.log` | core plist 的 `StartInterval` 为 15 秒，launchd 每 15 秒拉起 core 执行卸载维护检查，检查完正常退出 |
| R-02 | 每次唤醒都记一条 WARN"切换事件监视路径失败，由轮询兜底"，error 为 `operation not permitted` | 同上 | 维护检查也打开应用包父目录做 kqueue 监视，root 进程没有访问文稿目录的隐私授权；常驻模式下同一路径重复失败也重复告警 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 生成 core plist | `StartInterval` 为 300 秒 | `packages/core/macdeploy/plist_test.go` `TestCorePlistDeclaresDemandActivationWithoutUnconditionalKeepAlive` |
| C-02 | 维护检查 | 不调用信号源 `Watch`，只轮询 | `apps/host-service/internal/appwatch/watcher_test.go` `TestWatcherMaintenanceDoesNotWatchAppPath` |
| C-03 | 同一路径监视连续失败 | 只记录一条 WARN | `TestWatcherLogsWatchFailureOncePerPath` |
| C-04 | 应用包被删除 | 维护检查仍按轮询发现并在等待期满后清理 | `TestWatcherPollingFindsRemovalWithoutEvents` 及现有维护测试 |

## 复现测试先失败的记录
- C-02 修复前失败：`Should be empty, but was [.../Applications/DeskLink.app]`。
- C-03 修复前失败：WARN 记录了 3 次。
- C-01 修复前失败：plist 中为 `<integer>15</integer>`。

## 升级
已安装用户升级后，桌面端按服务版本不一致判定需要重新部署，部署时重写 plist，新间隔随之生效。
