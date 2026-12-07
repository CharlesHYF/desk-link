# 局域网转发条件与会话结束取消配对回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
Sunshine 一启动就在 0.0.0.0 上转发标准端口，不看被控开关与 tailnet 登录状态，开关切换时也不关闭转发；会话结束后 Sunshine 里的配对保留，连过一次的控制端可以不经 RequestSession 直接用 Moonlight 连接。

## 根因
`hostStream.Start` 无条件调用局域网转发，只判断 `IsLANForwardingEnabled`；转发只启动不关闭；`HandleSessionEnd` 只关闭串流，没有调用 Sunshine 的取消配对接口。

## 修复
转发的启停统一由 `reconcileForwarding` 按被控开关与 tailnet 登录状态判定，开关变化时重新判定；会话结束后取消该控制端的配对，Sunshine 启动后清理全部遗留配对。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-LAN-001 | 开关开启并启动服务，再通过本地接口关闭、重新开启被控开关 | 局域网转发始终不关闭 | 关闭时停止局域网转发，重新开启后恢复 | TestLANForwardingFollowsRemoteControlSwitch |
| RG-LAN-002 | 被控开关文件为关闭，服务启动且 tailnet 为 Running 并有 IPv4 | 局域网转发已启动 | 局域网与 tailnet 转发都不启动 | TestForwardingIsNotStartedWhenRemoteControlIsDisabledAtStartup |
| RG-LAN-003 | tailnet 转发已启动后关闭被控开关 | tailnet 转发不关闭 | tailnet 转发关闭 | TestTailnetForwardingStopsWhenRemoteControlIsDisabled |
| RG-LAN-004 | `IsLANForwardingEnabled` 为 false，tailnet 要求登录 | 不启动局域网转发 | 启动局域网转发 | TestLANForwardingStartsWithoutLoginEvenWhenLANSettingIsOff |
| RG-LAN-005 | 同上设置，随后 tailnet 登录进入 Running | 无 | 关闭局域网转发 | TestLANForwardingStopsAfterLoginWhenLANSettingIsOff |
| RG-LAN-006 | Sunshine 里有同名与不同名的已配对客户端，会话经 EndSession 结束 | 不取消任何配对 | 只取消同名客户端 | TestSessionEndUnpairsSessionClientOnly |
| RG-LAN-007 | 会话结束时查询已配对客户端失败 | 无 | 记录告警，串流仍已关闭，不取消配对 | TestSessionEndKeepsRunningWhenListingPairedClientsFails |
| RG-LAN-008 | 服务启动 Sunshine | 遗留配对保留 | 调用一次取消全部配对 | TestSunshineStartClearsStalePairings |

测试代码：`apps/host-service/internal/daemon/hoststream_policy_test.go`、`apps/host-service/internal/daemon/hoststream_test.go`。
