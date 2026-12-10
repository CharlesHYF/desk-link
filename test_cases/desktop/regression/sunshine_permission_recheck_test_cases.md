# 系统设置已授权但界面仍显示未授权回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 在系统设置中给 Sunshine 打开屏幕录制与辅助功能后，DeskLink 授权引导仍显示两项未授权 | 打开被控开关，授权引导出现后点"去授权"，在系统设置中勾选 Sunshine，回到 DeskLink | 运行中的 Sunshine 读不到之后授予的权限，两项一直返回 denied；服务端只在录屏已授予后才提示重启，`restart` 动作在两项都为 denied 时被拒绝，界面没有任何途径让 Sunshine 重新检查 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| PR-01 | 临时检查中两项仍为 denied 时发起 restart | 重启 Sunshine，启动次数加 1 | `apps/host-service/internal/daemon/sunshine_permissions_test.go` 的 `TestRestartRechecksWhenRunningSunshineStillReportsDenied` |
| PR-02 | 权限已就绪时发起 restart | 拒绝，不重启 | 同文件 `TestRestartIsRejectedWhenHostIsReady` |
| PR-03 | 引导中去系统设置授权后窗口获得焦点 | 发起 restart，新进程读到授权后自动允许被控并关闭引导 | `apps/desktop/frontend/tests/store/permissionGuide.test.ts` |
| PR-04 | 没有去系统设置时窗口获得焦点 | 不发起 restart | 同上 |
| PR-05 | 去一次系统设置后同时收到 focus 与 visibilitychange | 只发起一次 restart | 同上 |
| PR-06 | 首次引导权限步骤中去系统设置授权后窗口获得焦点 | 发起 restart | `apps/desktop/frontend/tests/views/onboarding.test.ts` |
| PR-07 | 权限列表仍有未授权项 | 显示"已在系统设置授权，重新检查"，点击发起 restart | 同上 |
| PR-08 | 重新授权弹框打开期间窗口获得焦点 | 先调用去系统设置后的复查 | `apps/desktop/frontend/tests/views/shell.test.ts` |

## 复现测试先失败的记录
- PR-01 修复前失败：`restart` 返回权限操作不可用。
- PR-03、PR-05 修复前失败：回到窗口后没有发起 restart。
- PR-06、PR-08 在独立验证指出遗漏后补充，补实现前失败：引导页与重新授权弹框回到窗口只刷新状态。

## 实机验证
- 2026-12-10 本机：授权后查询两项为 denied，执行 `launchctl kickstart -k gui/501/com.desklink.sunshine` 后两项为 granted、`isHostReady` 为 true。修复版本的引导自动复查待安装后确认。
