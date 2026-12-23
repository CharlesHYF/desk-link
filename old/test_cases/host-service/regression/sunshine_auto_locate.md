# desk-link 服务无法自动定位内置 Sunshine 回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
安装或部署后的被控端没有 Sunshine，也没有自动配对。

## 根因
`DefaultOptions` 只在设置环境变量 `DESKLINK_SUNSHINE_BIN` 时才填 `SunshineBinaryPath`，macOS LaunchDaemon plist 与 Windows 服务都不设置该变量，`hostStream.isEnabled` 恒为 false。

## 修复
增加纯函数 `resolveSunshineLaunch`，按环境变量、macOS 已部署、macOS 应用包内、Windows 安装目录的优先级定位，已部署的 macOS 与 Windows 安装目录用服务模式，`Options.SunshineServiceControl` 经 `hostStream.createInstance` 传给 `sunshine.Options.ServiceControl`。

## 复现测试
| 编号 | 测试代码 | 断言 |
| --- | --- | --- |
| REG-001 | `apps/host-service/internal/daemon/options_test.go` 的 TestResolveSunshineLaunchUsesServiceModeWhenDarwinDeployed | 未设置环境变量、darwin 已部署且 Sunshine.app 存在时启用服务模式 |
| REG-002 | 同文件 TestResolveSunshineLaunchUsesServiceModeInWindowsInstallDir | 安装目录下存在 sunshine/sunshine.exe 时启用服务模式 |
| REG-003 | 同文件 TestResolveSunshineLaunchDisablesAndWarnsWhenNothingFound | 全部缺失时禁用并记录一条告警 |
| REG-004 | 同文件 TestSunshineConfigDirMatchesDarwinServiceConfigFile 与 TestSunshineConfigDirMatchesWindowsServiceConfigFile | SunshineConfigDir 与服务参数使用的 sunshine.conf 目录一致 |
| REG-005 | `apps/host-service/internal/daemon/hoststream_test.go` 的 TestHostStreamPassesServiceControlToSunshineOptions | 服务模式下 ServiceControl 透传且非 nil，子进程模式为 nil |
