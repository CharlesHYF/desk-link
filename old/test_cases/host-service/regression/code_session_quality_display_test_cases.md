# 连接码直连透传画质与显示器回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
连接码直连时用户选的显示器与画质被丢弃，被控端确认后切换显示器重启 Sunshine 时，控制端 40 秒超时先到，连接失败但被控端已开会话。

## 根因
`requestCodeSession` 不写入 DisplayId 且超时只覆盖本机确认；`ConnectByCode` 与 deskservice 连接码分支没有传入画质与显示器选项。

## 修复
写入去空白的 display_id，等待上限为确认窗口加 `displaySwitchTimeout`；`ConnectByCode` 接收 `ConnectOption`，deskservice 连接码分支同样传入 `connectOptions`。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-CDQ-001 | 直连 ConnectDevice 传 display_id 为 " display-2 " 与流畅档位 | 被控端收到的 display_id 为空 | 被控端收到 "display-2" 与同一档位 | TestConnectByCodeForwardsDisplayAndQuality |
| RG-CDQ-002 | 直连 ConnectDevice 不传 display_id | 无 | 被控端收到的 display_id 为空 | TestConnectByCodeKeepsDisplayEmptyWhenNotSelected |
| RG-CDQ-003 | 确认窗口 100ms、切换上限 5s，被控端处理 400ms | ConnectDevice 返回超时失败 | ConnectDevice 成功 | TestConnectByCodeWaitsForConfirmWindowPlusDisplaySwitch |
| RG-CDQ-004 | 确认窗口 100ms、切换上限 200ms，被控端一直阻塞 | 无 | 返回 Unavailable，上限仍生效 | TestConnectByCodeTimesOutAfterConfirmWindowPlusDisplaySwitch |
| RG-CDQ-005 | 默认配置下读取请求 ctx 剩余期限 | 约 40 秒 | 不小于确认窗口加切换上限减 5 秒 | TestConnectByCodeDefaultTimeoutCoversConfirmAndDisplaySwitch |
| RG-CDQ-006 | 被控端对不存在的显示器返回 InvalidArgument | 无 | ConnectDevice 透传 InvalidArgument | TestConnectByCodePassesThroughInvalidArgumentWhenDisplayRejected |
| RG-CDQ-007 | ConnectByDeviceCode 带 WithQuality(selection, "display-2") | 请求不含 display_id 与档位 | 请求含 display_id 与档位，Moonlight 参数等于 BuildMoonlightArgs | TestConnectByDeviceCodePassesQualityArgsAndDisplayID（2026-12-12 由 ConnectByCode 改名） |
| RG-CDQ-008 | ConnectByDeviceCode 不带选项 | 无 | 保持原始串流，请求不含 display_id 与档位 | TestConnectByDeviceCodeWithoutQualityKeepsPlainStream |
| RG-CDQ-009 | deskservice 连接码连接，BuildConnectQuality 成功 | ConnectByDeviceCode 收不到画质可选项 | ConnectByDeviceCode 收到 display-2 与画质 | TestConnectByDeviceCodeAppliesQualityArgsAndDisplay |
| RG-CDQ-010 | deskservice 连接码连接，BuildConnectQuality 失败 | 无 | 按默认画质连接，降级日志只记录一次 | TestConnectByDeviceCodeQualityBuildFailureConnectsWithDefaultsAndWarnsOnce |

测试代码：`apps/host-service/internal/connection/direct_test.go`、`apps/desktop/internal/connector/connector_test.go`、`apps/desktop/internal/deskservice/connect_test.go`。
