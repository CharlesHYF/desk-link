# 本机状态定期刷新回归用例
> 创建日期：2026-12-07

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 控制端在会话中途连上或断开时，Shell 被控横幅不会出现或消失 | 应用启动后让后台产生或结束一个活动会话，不做任何操作等待 | `hasActiveSession` 只在 `loadDeskData`、登录完成、服务恢复和退出登录时经 `refreshLocalStatus` 读取；`startDevicePolling` 只刷新设备列表且只在设备页挂载期间运行，后台没有推送会话变化的事件 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| LP-01 | 调用 `startLocalStatusPolling` 后后台返回 `hasActiveSession=true`，推进一个间隔，再返回 false 并推进一个间隔 | `isBeingControlled` 先变 true 且 `controllerName` 同步，随后变 false | `tests/store/desk.test.ts` 的"会话中途开始与结束时被控状态随之更新" |
| LP-02 | 推进不足一个间隔，再推进到间隔 | 不足时不调用 `getLocalStatus`，到点调用 1 次，再过一个间隔共 2 次 | `tests/store/desk.test.ts` 的"间隔不足时不请求，到点每次请求一次" |
| LP-03 | 上一次 `getLocalStatus` 未返回，推进三个间隔 | 只调用 1 次；返回后再推进一个间隔恢复为第 2 次 | `tests/store/desk.test.ts` 的"上一次请求未返回时不发起第二次请求，返回后恢复" |
| LP-04 | `getLocalStatus` 第一次 reject，推进两个间隔 | 调用 2 次，说明失败后刷新标记已复位，第二次成功后 `isServiceAvailable` 为 true | `tests/store/desk.test.ts` 的"请求失败后下一次触发仍继续请求" |
| LP-05 | 开始后立即 `stopLocalStatusPolling`，推进五个间隔 | 不调用 `getLocalStatus` | `tests/store/desk.test.ts` 的"停止后不再请求" |
| LP-06 | 连续两次 `startLocalStatusPolling`，推进一个间隔，停止后再推进三个间隔 | 只调用 1 次，停止后不再增加 | `tests/store/desk.test.ts` 的"重复开始只建立一个定时器" |
| LP-07 | 挂载 main 或 bare 布局的 Shell，随后卸载 | 挂载时 `startLocalStatusPolling` 调用 1 次，卸载时调用 `stopLocalStatusPolling` | `tests/views/shell.test.ts` 的"main 布局挂载时启动本机状态轮询，卸载时停止"与"bare 布局挂载时启动本机状态轮询，卸载时停止" |
| LP-08 | 挂载 installer 布局的 Shell | 不调用 `startLocalStatusPolling`，调用 `stopLocalStatusPolling` | `tests/views/shell.test.ts` 的"installer 布局不启动本机状态轮询并保持停止" |

## 复现测试先失败的记录
- LP-01 至 LP-08 在修复前失败：9 个用例失败，原因是 `TypeError: startLocalStatusPolling is not a function`，store 没有本机状态轮询，Shell 也不启动。
