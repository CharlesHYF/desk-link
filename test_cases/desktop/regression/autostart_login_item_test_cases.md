# 开机自启开关不控制登录项回归用例
> 创建日期：2026-12-12

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 开机自启开关关闭时应用仍在登录后启动，开关只决定登录后是否显示主窗口 | 设置页关闭开关后注销重新登录，托盘图标仍出现；检查 `~/Library/LaunchAgents/com.desklink.desktop.plist` 或 HKCU Run `DeskLink` 值仍存在 | `apps/desktop/internal/presence/presence.go` 的 `Start` 无条件调用 `RegisterLoginItem`，`LoginItemRegistrar` 没有移除方法，设置变更只更新关闭到托盘；`ShouldShowMainWindow` 用 `isOpenWindowAtLogin` 决定后台启动是否显示窗口 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| RA-01 | 开机自启关闭，Start | 不生成登录项 plist | `apps/desktop/internal/presence/autostart_repro_test.go` 的 `TestRegressionStartDoesNotRegisterLoginItemWhenAutostartDisabled` |
| RA-02 | 开机自启关闭，已存在旧登录项，Start | 旧 plist 被删除 | 同文件 `TestRegressionStartRemovesExistingLoginItemWhenAutostartDisabled` |
| RA-03 | 开启后 Start，保存关闭，再保存开启 | 依次存在、删除、重新生成 | 同文件 `TestRegressionAutostartToggleRegistersAndRemovesLoginItem` |
| RA-04 | 登录项后台启动 | 不显示主窗口 | 同文件 `TestRegressionLoginStartAlwaysHidesMainWindow` |
| RA-05 | 旧设置文件只有 `isOpenWindowAtLogin` | 迁移为 `isLaunchAtLogin` 同值 | `apps/desktop/internal/settings/store_test.go` 的 `TestNewStoreMigratesLegacyOpenWindowAtLoginToLaunchAtLogin` |

测试只写入 `t.TempDir()` 下的临时主目录，Windows Run 值用 `fakeRunStore` 内存实现，不改动真实登录项。

## 复现测试先失败的记录
- RA-01、RA-02 在修复前失败：`file ".../Library/LaunchAgents/com.desklink.desktop.plist" exists`。
- RA-03 在修复前失败：保存关闭后 `Expected error with "file does not exist" in chain but got nil`。
- RA-04 在修复前失败：`isOpenWindowAtLogin` 为 true 时后台启动返回显示，`Should be false`。

执行命令：`cd apps/desktop && go test ./internal/presence -run Regression -v`
