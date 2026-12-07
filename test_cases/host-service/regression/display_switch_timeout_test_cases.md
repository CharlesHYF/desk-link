# 控制端切换显示器与申请会话超时过短回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
控制端对 SwitchDisplay 与 RequestSession 的单次超时是 10 秒，而被控端两个入口都可能重启 Sunshine，最坏耗时 70 秒。控制端先超时并映射为 PEER_OFFLINE，桌面端按切换失败处理并保留旧显示器，被控端随后切到新显示器，两端状态不一致。

## 根因
`SwitchPeerDisplay` 与 `requestSession` 共用 `remoteTimeout`(10 秒)，没有覆盖被控端停止 10 秒、启动 30 秒、回滚启动 30 秒的最坏耗时。

## 修复
新增 `displaySwitchTimeout`(默认 80 秒，即 70 秒加 10 秒余量)，`SwitchPeerDisplay` 与 `requestSession` 改用它；拨号探测、心跳、结束会话与读取设备信息继续用 `remoteTimeout`。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-DST-001 | remoteTimeout 设为 100ms、displaySwitchTimeout 设为 5s，假被控端 SwitchDisplay 处理 400ms | 返回 Unavailable(deadline_exceeded) | 切换成功，被控端收到 display_id | TestSwitchPeerDisplayWaitsLongerThanRemoteTimeout |
| RG-DST-002 | 同上，display_id 分别为空与 "2"，假被控端 RequestSession 处理 400ms | ConnectDevice 返回 Unavailable | ConnectDevice 成功，被控端收到的 display_id 与请求一致 | TestConnectDeviceWaitsLongerThanRemoteTimeoutForSlowRequestSession |
| RG-DST-003 | displaySwitchTimeout 设为 200ms，假被控端 SwitchDisplay 处理 600ms | 无 | 仍返回 Unavailable，上限生效 | TestSwitchPeerDisplayTimesOutAfterDisplaySwitchTimeout |
| RG-DST-004 | displaySwitchTimeout 设为 200ms，假被控端 RequestSession 一直阻塞到 ctx 取消 | 无 | ConnectDevice 返回 Unavailable，上限生效 | TestConnectDeviceReportsPeerOfflineWhenRequestSessionExceedsDisplaySwitchTimeout |
| RG-DST-005 | 用 NewService 创建服务，读取两个超时 | 无 displaySwitchTimeout | displaySwitchTimeout 等于 80 秒且不小于 70 秒，remoteTimeout 仍为 10 秒 | TestNewServiceCoversSunshineRestartWorstCase |

测试代码：`apps/host-service/internal/connection/peer_hostinfo_test.go`、`apps/host-service/internal/connection/service_test.go`。
