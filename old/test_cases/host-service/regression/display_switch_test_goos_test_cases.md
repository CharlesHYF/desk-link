# 切换显示器测试依赖运行平台回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
Windows CI runner 上 `TestActiveDisplayIsPrimaryOutsideSession` 失败，报错原文：`当前为 Windows，显示器 "2" 没有可用的 libdisplaydevice 设备 ID "": 显示器 ID 无法转换为 Sunshine 输出名`。macOS 本机同一用例通过。

## 根因
该用例用 `NewSwitcher(provider, &fakeOutputController{})` 创建切换器，没有传 GOOS，`Switcher.goos` 取默认值 `runtime.GOOS`。Windows 上 `resolveOutputName` 要求 `Display.DeviceID` 是 libdisplaydevice 的 `{uuid}` 格式，而 `newTestDisplay` 构造的显示器没有 DeviceID，`SwitchDisplay` 返回 `ErrOutputNameUnsupported`。生产代码行为正确，缺陷在测试依赖运行平台。

## 修复
只改测试：`TestActiveDisplayIsPrimaryOutsideSession` 与 `newTestSwitcher` 都用 `WithSwitcherGOOS("darwin")` 固定 GOOS；不改生产代码，不改任何断言。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-DSG-001 | 在 Windows 运行，或把该用例的切换器改为 `WithSwitcherGOOS("windows")` 后执行 `cd apps/host-service && go test ./internal/hostinfo/ -run TestActiveDisplayIsPrimaryOutsideSession -v` | SwitchDisplay 返回含 `没有可用的 libdisplaydevice 设备 ID` 的错误，用例失败 | 固定 darwin，任何平台通过：会话中活动显示器为 "2"，会话结束后回到主屏 "1" | TestActiveDisplayIsPrimaryOutsideSession |
| RG-DSG-002 | 在 `internal/hostinfo` 的测试中检索 `NewSwitcher(` 调用 | 两处依赖 runtime.GOOS 或赋值字段 | 每个调用都用 `WithSwitcherGOOS` 显式固定 GOOS | switcher_test.go 中全部 NewSwitcher 调用 |
| RG-DSG-003 | `cd apps/host-service && GOOS=windows go vet ./internal/hostinfo/...` | 无 | 通过 | 无 |

测试代码：`apps/host-service/internal/hostinfo/switcher_test.go`。Windows 分支行为由同文件 `resolveOutputName` 表驱动用例覆盖，保持不变。
