# 被控横幅断开调用后台回归用例
> 创建日期：2026-12-07

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 本机被远程控制时点击横幅的"断开"，界面提示已断开，但控制端仍在控制本机 | 让后台有活动会话使横幅出现，点击横幅"断开"，再触发一次本机状态刷新 | `Shell/index.vue` 的 `disconnectController` 只把 `prototypeState.isBeingControlled` 置为 false 并 `toast.success`，`LocalService.EndActiveSession` 没有接入 `LocalClient`、`DeskService`、数据源与 store，后台会话与 Sunshine 串流未结束 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| EA-01 | `isBeingControlled` 为 true，点击横幅"断开" | store 的 `endActiveSession` 调用 1 次，`toast.success` 提示"已断开 <控制端名称> 的远程控制" | `tests/views/shell.test.ts` 的"被控横幅断开按钮调用 store 的 endActiveSession 一次" |
| EA-02 | `endActiveSession` reject `Error("服务未响应")` | `toast.error` 调用 1 次且包含"服务未响应"，不调用 `toast.success`，`isBeingControlled` 保持 true | `tests/views/shell.test.ts` 的"断开失败时显示错误原因且不显示成功提示" |
| EA-03 | `endActiveSession` 尚未返回 | 断开按钮带 `disabled`，再次点击不重复调用，返回后按钮恢复可点 | `tests/views/shell.test.ts` 的"断开调用进行中按钮禁用且不重复调用" |
| EA-04 | store 的 `endActiveSession` 成功，刷新后 `hasActiveSession` 为 false | 先调用数据源 `endActiveSession` 再调用 `getLocalStatus`，`isBeingControlled` 为 false | `tests/store/desk.test.ts` 的"成功后先调用数据源再刷新本机状态，横幅取刷新后的会话状态" |
| EA-05 | 数据源 reject `Error("断开失败")`，后台仍有会话 | 仍调用 `getLocalStatus`，抛出原错误，`isBeingControlled` 保持 true 且 `controllerName` 不变 | `tests/store/desk.test.ts` 的"数据源失败时仍刷新本机状态并抛出原错误，后台仍有会话时保持被控" |
| EA-06 | Wails 数据源调用 `endActiveSession` | 以方法名 `EndActiveSession` 调用 DeskService，无参数 | `tests/services/desk.test.ts` 的"endActiveSession 调用 EndActiveSession 并按位置传参" |
| EA-07 | 浏览器模拟数据源调用 `endActiveSession` | 模拟本机状态 `hasActiveSession` 为 false，`activeClientName` 为空 | `tests/services/desk.test.ts` 的"endActiveSession 清除模拟本机状态的会话标记" |
| EA-08 | 后台 `EndActiveSession` 成功 | `DeskService.EndActiveSession` 返回 nil，后台被调用 1 次 | `internal/deskservice/service_test.go` 的 `TestEndActiveSessionCallsLocalService` |
| EA-09 | 后台返回 `CodeNotFound`(没有会话) | 返回 nil，界面只刷新状态不报错 | `internal/deskservice/service_test.go` 的 `TestEndActiveSessionTreatsNotFoundAsSuccess` |
| EA-10 | 后台返回 `CodeInternal` | 原样返回同一个错误，错误码保持 `CodeInternal` | `internal/deskservice/service_test.go` 的 `TestEndActiveSessionReturnsOtherErrorsUnchanged` |

## 复现测试先失败的记录
- EA-01 至 EA-07 在修复前失败：前端 7 个用例失败，原因是 `endActiveSession` 在 store、数据源与 Shell 中均未实现，断开按钮不调用后台。
- EA-08 至 EA-10 在修复前编译失败：`fix.service.EndActiveSession undefined`。
