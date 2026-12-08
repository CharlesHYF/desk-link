# 保存的显示器不存在时连接失败回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 保存过的副屏被拔掉或改编号后，该设备每次连接都失败 | 选择 display-2 并保存，被控端拔掉该显示器后再连接 | `streaming.Service.BuildConnectQuality` 返回保存的原始编号，`quality.findDisplay` 虽已回退到活动显示器，编号仍经 `connector.WithQuality` 发给被控端，`applyRequestedDisplay` 对不存在的显示器返回 InvalidArgument 不建立会话 |
| R-02 | `desklink-connect -display` 指定不存在的显示器时同样连接失败 | `desklink-connect -display display-9` | `cmd/desklink-connect/main.go` 把 `-display` 原始值传给 `WithQuality` 与 `WatchParams` |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| CD-01 | 被控端只有 display-1（ActiveDisplayId）与 display-2，quality.json 保存 display-9 | `plan.DisplayID` 为 display-1，quality.json 里保存的显示器仍为 display-9 | `internal/streaming/service_test.go` 的 `TestBuildConnectQualityFallsBackWhenSavedDisplayMissing` |
| CD-02 | 内存状态里的显示器为 display-9 | `plan.DisplayID` 为 display-1 | `internal/streaming/service_test.go` 的 `TestBuildConnectQualityFallsBackWhenMemoryDisplayMissing` |
| CD-03 | 请求为空、请求存在、请求不存在 | 分别返回空、原值、options.Display 的编号 | `internal/streaming/service_test.go` 的 `TestBuildConnectDisplayID` |
| CD-04 | 虚拟显示器转防窥与已有显示器读取 | 断言不变并通过 | `TestBuildConnectQualityReadsDisplayFromMemoryThenStore`、`TestBuildConnectQualityConvertsVirtualDisplayToPrivacyMode`、`TestBuildConnectQualityConvertsSavedVirtualDisplayToPrivacyMode` |

## 复现测试先失败的记录
- CD-01 至 CD-03 在修复前失败：`expected: "display-1"`、`actual  : "display-9"`。
