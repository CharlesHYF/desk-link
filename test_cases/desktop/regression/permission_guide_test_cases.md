# 权限缺失时打开被控开关的权限引导回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | macOS 缺少屏幕录制或辅助功能权限时，在本机卡片打开"允许被远程控制"，界面提示"已允许本机被远程控制"，开关显示已开启，但本机实际无法被控，也没有任何授权引导（负责人 2026-12-08 实测） | 屏幕录制与辅助功能都未授权，在设备页本机卡片点击"允许被远程控制"开关 | `LocalMachineCard` 与设置页 `HostSection` 的开关直接调用 `setRemoteControlAllowed(true)` 并提示成功，没有先检测权限；"缺少权限，不能被控制"标签是不可点击的 `ChTag` |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| PG-01 | 两项权限缺失，点击本机卡片开关 | `deskDataSource.setRemoteControlAllowed` 未被调用，不出现"已允许本机被远程控制"，出现权限引导弹窗（含条目名 DeskLink），开关 `aria-checked` 为 false | `tests/views/permissionGuide.test.ts`、`tests/views/localMachineCard.test.ts` |
| PG-02 | 引导打开后两项变为已授权，窗口获得焦点 | 自动以 `{ isAllowed: true }` 调用一次，依次提示"可以被远程控制了"与"已允许本机被远程控制"，引导关闭，开关变为开启，无需刷新页面 | `tests/views/permissionGuide.test.ts`、`tests/store/permissionGuide.test.ts` |
| PG-03 | 引导打开期间只推进 `PERMISSION_POLL_MS` | 到点检测一次，授权通过后同 PG-02；上一次检测未返回时不叠加检测 | `tests/views/permissionGuide.test.ts`、`tests/store/permissionGuide.test.ts` |
| PG-04 | 点"暂不授权" | 引导关闭，开关保持关闭，之后授权通过也不调用后台、不提示已允许，轮询与焦点监听已停止 | `tests/views/permissionGuide.test.ts`、`tests/store/permissionGuide.test.ts` |
| PG-05 | 点"缺少权限，不能被控制"标签 | 标签是 `type="button"` 的原生按钮，点击打开同一引导；不记录待允许，授权通过后只提示"可以被远程控制了"，不调用后台 | `tests/views/permissionGuide.test.ts`、`tests/views/localMachineCard.test.ts` |
| PG-06 | Windows（两项权限为不需要）或权限已授权时点击开关 | 直接以 `{ isAllowed: true }` 调用，提示"已允许本机被远程控制"，不出现引导 | `tests/views/permissionGuide.test.ts`、`tests/views/localMachineCard.test.ts`、`tests/store/permissionGuide.test.ts` |
| PG-07 | 设置页被控设置缺权限时打开开关 | 同 PG-01，开关保持关闭，引导打开 | `tests/views/hostSection.test.ts` |
| PG-08 | 关闭开关 | 直接调用 `{ isAllowed: false }` 并提示已关闭，不检测权限 | `tests/store/permissionGuide.test.ts`、`tests/views/localMachineCard.test.ts` |
| PG-09 | 打开开关时后台保存失败 | 提示"设置失败：后台不可用"，开关回滚 | `tests/store/permissionGuide.test.ts`、`tests/views/localMachineCard.test.ts` |
| PG-10 | 引导页复用 `DeskPermissionList` | 每项显示"未授权"与"在系统设置的列表中勾选 DeskLink"，去授权按钮按类型打开系统设置，行为与既有引导页用例一致 | `tests/views/onboarding.test.ts` |

## 复现测试先失败的记录
- 实现前运行 `npx vitest run tests/views/permissionGuide.test.ts`：PG-01 失败于 `expected "setRemoteControlAllowed" to not be called at all, but actually been called 1 times`；PG-02 至 PG-05 因没有权限引导弹窗与标签是 `SPAN` 而失败（`expected null not to be null`、`expected 'SPAN' to be 'BUTTON'`）。
- PG-06 在实现前已通过，作为防回退用例保留。
