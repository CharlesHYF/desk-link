# 连接计划不按防窥虚拟显示器计算回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 传给 Moonlight 的 `--resolution` 超过被控端物理显示器原生分辨率 | 被控端为 Windows、主屏 1920x1080，控制端原生 3024x1964，界面防窥开关打开后连接 | `BuildConnectQuality` 取内存中的防窥标记，`quality.Resolve` 按虚拟显示器计算，分辨率上限取控制端原生；被控端未实现防窥，实际串流的是物理主屏 |
| R-02 | 会话状态沿用错误的防窥标记 | 同上连接后会话中保存档位 | `plan.IsPrivacyMode` 为 true，`WatchSession`、`SetSessionPreset` 与中继监视按虚拟显示器重算 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| CP-01 | 防窥开关打开，先 `GetQualityOptions`，保存 hd 档位后 `BuildConnectQuality` | `Selection` 分辨率不超过 1920x1080，`IsPrivacyMode` 为 false | `internal/streaming/service_test.go` 的 `TestBuildConnectQuality_PrivacyOn_UsesPhysicalDisplay` |
| CP-02 | 已保存的显示器为 `virtual-privacy` | `DisplayID` 为空，`IsPrivacyMode` 为 false，分辨率不超过主屏原生 | `TestBuildConnectQualityUsesPhysicalDisplayForVirtualDisplay` |
| CP-03 | 内存中的显示器为 `virtual-privacy`（无会话时切换） | 同 CP-02 | `TestBuildConnectQualityUsesPhysicalDisplayForMemoryVirtualDisplay` |
| CP-04 | 用连接计划执行 `WatchSession` 后保存档位，请求带防窥标记 | 会话状态 `IsPrivacyMode` 为 false，重新串流的分辨率不超过 1920x1080 | `TestSetSessionPresetAfterWatchSessionUsesPhysicalDisplay` |
| CP-05 | 内存显示器为物理显示器且界面防窥标记为 true | 连接计划 `IsPrivacyMode` 为 false | `TestBuildConnectQualityReadsDisplayFromMemoryThenStore` |
| CP-06 | 防窥开关打开时连接前预览 | `GetQualityOptions` 仍返回 `virtual-privacy` 与 `isVirtualDisplay` 为 true，行为不变 | `TestGetQualityOptionsAppendsVirtualDisplayInPrivacyMode` |
