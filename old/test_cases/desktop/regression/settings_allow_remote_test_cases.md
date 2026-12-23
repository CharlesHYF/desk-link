# 设置页被控开关调用后台回归用例
> 创建日期：2026-12-07

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 设置页关闭允许本机被远程控制后，界面显示已关闭，本机 desk-link 服务仍允许被控，下次刷新本机状态开关又变回开启 | 打开设置页被控设置，关闭"允许本机被远程控制"开关，再触发一次本机状态刷新 | `HostSection` 的 `ChSwitch` 用 `v-model` 直接绑定 `prototypeState.isAllowRemote`，只改前端状态，没有经 `@/store` 的 `setRemoteControlAllowed` 调用 DeskService |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| SA-01 | 开关为开启，点击关闭 | `deskDataSource.setRemoteControlAllowed` 以 `{ isAllowed: false }` 调用 1 次，`prototypeState.isAllowRemote` 与 `deskStatus.isRemoteControlAllowed` 为 false，开关 `aria-checked` 为 false，`toast.info` 提示"已关闭被控，其他设备将无法连接本机" | `tests/views/hostSection.test.ts` |
| SA-02 | 开关为关闭，点击打开 | 以 `{ isAllowed: true }` 调用 1 次，两处状态为 true，`toast.success` 提示"已允许本机被远程控制" | `tests/views/hostSection.test.ts` |
| SA-03 | 数据源 reject `Error("后台不可用")` | `prototypeState.isAllowRemote`、`deskStatus.isRemoteControlAllowed` 与开关 `aria-checked` 回滚为原值，`toast.error` 提示"设置失败：后台不可用"，不调用 `toast.info` | `tests/views/hostSection.test.ts` |
| SA-04 | 关闭被控成功 | 展开区 `desk-expand` 去掉 `is-open`，随 `prototypeState.isAllowRemote` 收起 | `tests/views/hostSection.test.ts` |

## 复现测试先失败的记录
- SA-01、SA-02、SA-03 在修复前失败：`expected "spy" to be called 1 times, but got 0 times`。
- SA-04 在修复前已通过，作为防回退用例保留。
