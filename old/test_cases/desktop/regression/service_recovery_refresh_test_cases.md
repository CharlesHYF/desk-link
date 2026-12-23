# 后台服务恢复可用后重新读取本机状态回归用例
> 创建日期：2026-12-07

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 桌面应用先于后台服务启动时，Windows 上引导页显示 macOS 权限步骤，本机卡片被控开关与后台实际状态相反 | 先启动桌面应用，再启动后台服务，Go 侧推送 `desk:service-status` 的 `isAvailable` 为 true 与 `needs-login` 节点状态 | `handleServiceStatus` 只写 `isServiceAvailable` 与 `serviceMessage`，`handleNodeState` 只在 `running` 或登录完成时刷新本机状态，首次 `getLocalStatus` 失败后的降级值 `os` 为 `unknown`、名称为空、被控开关为 false 不会被更新 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| SR-01 | 首次 `getLocalStatus` 抛错，之后返回 `needs-login`、`os` 为 `windows`、主机名 `WIN-PC`、允许被控；推送 `isAvailable` 为 true 与 `needs-login` 节点状态 | `getLocalStatus` 共调用 2 次，`localMachine.os` 为 `windows`，`localMachine.name` 为 `WIN-PC`，`isRemoteControlAllowed` 与 `isServiceAvailable` 为 true | `tests/store/desk.test.ts` |
| SR-02 | 恢复后 `getLocalStatus` 返回 `running` | 调用 `listPeerLinks` 一次并写入设备列表 | `tests/store/desk.test.ts` |
| SR-03 | 恢复后 `getLocalStatus` 返回 `needs-login` | 不调用 `listPeerLinks` | `tests/store/desk.test.ts` |
| SR-04 | 恢复后重新读取本机状态失败，且此前 `nodeState` 为 `running` | 不调用 `listPeerLinks`，`isServiceAvailable` 为 false 并记录失败原因 | `tests/store/desk.test.ts` |
| SR-05 | 推送 `isAvailable` 为 false | 不调用 `getLocalStatus` 与 `listPeerLinks`，只写 `isServiceAvailable` 与 `serviceMessage` | `tests/store/desk.test.ts` |

## 复现测试先失败的记录
- SR-01 在修复前失败：`expected "spy" to be called 2 times, but got 1 times`。
- SR-02 在修复前失败：`expected "spy" to be called 1 times, but got 0 times`。
- SR-04 在修复前失败：`expected true to be false`。
- SR-03、SR-05 在修复前已通过，作为防回退用例保留。
