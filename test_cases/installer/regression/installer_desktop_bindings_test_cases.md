# 安装器窗口调用桌面应用接口回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Windows 安装器日志反复出现 `Binding call failed: unknown bound method name`，涉及 `DeskService.GetLocalStatus`、`GetConnectRequests`、`GetClipboardState`，`setup.Service.GetDeployStatus`、`GetPermissionStatus`、`GetRuntimeRecoveryStatus`，`update.Service.GetUpdateStatus` | 在 Windows 上运行安装器完成一次安装，查看 `%TEMP%\DeskLink\setup-*.log` | `main.ts` 在挂载前无条件调用 `loadDeskData()`；应用在首个路由解析前挂载，Shell 读到的布局为默认的 `main`，安装器布局的判断全部失效，于是启动了本机状态轮询、连接确认请求订阅、更新监视与启动检查；Shell 对连接确认请求与更新监视也没有排除安装器布局 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 以 `#/installer` 启动界面 | 不调用 `loadDeskData` | `apps/desktop/frontend/tests/main.test.ts` |
| C-02 | 以 `#/uninstaller` 启动界面 | 不调用 `loadDeskData` | 同上 |
| C-03 | 以桌面主窗口地址启动 | 照常调用一次 `loadDeskData` | 同上 |
| C-05 | 本地没有引导完成标记、节点已运行时以 `#/devices` 启动 | 读取界面数据发生在首次路由判断之前，引导页守卫能用到读取后的节点状态，不误跳 `/onboarding` | `apps/desktop/frontend/tests/main.test.ts` |
| C-04 | Shell 以 installer 布局挂载 | 不订阅连接确认请求，不启动更新监视、本机状态轮询与启动检查 | `apps/desktop/frontend/tests/views/shell.test.ts` |

## 复现测试先失败的记录
- C-05 是独立验证发现的回归：先 `router.isReady()` 再读取界面数据时，读取时地址已被引导页守卫改为 `#/onboarding`，测试失败 `expected '#/onboarding' to be '#/devices'`。
- C-01、C-02、C-04 修复前失败：`expected "spy" to not be called at all, but actually been called 1 times`。

## 实机验证
- 待用修复版本重新安装 Windows 版后，确认安装器日志不再出现上述 ERROR。
