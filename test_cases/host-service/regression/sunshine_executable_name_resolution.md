# desk-link 定位 Sunshine 时与部署共用可执行文件名解析回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
Sunshine.app 的可执行文件名不是默认的 sunshine 时，部署成功且 plist 正确，desk-link 却记录"没有找到内置 Sunshine"，被控端串流与自动配对静默失效。

## 根因
可执行文件名有两份解析实现：部署侧读取 Info.plist 的 CFBundleExecutable，运行时侧固定拼默认名 sunshine，两者在上游名称不是 sunshine 时结果不一致。

## 修复
新增 `macdeploy.ResolveSunshineExecutable` 作为唯一解析入口，`internal/deploy` 与 `internal/daemon` 共用；`resolveSunshineLaunch` 增加 `resolveExecutable` 注入参数，daemon 不再引用默认名常量。

## 复现测试
| 编号 | 测试代码 | 断言 |
| --- | --- | --- |
| REG-001 | `apps/host-service/internal/daemon/options_test.go` 的 TestResolveSunshineLaunchUsesServiceModeWhenDeployedExecutableIsRenamed | 已部署的 Sunshine.app 内只有非默认名称时，启用服务模式，BinaryPath 为 Contents/MacOS 下该名称，ServiceName 为 SunshineLabel，日志无"没有找到内置 Sunshine" |
| REG-002 | 同文件 TestResolveSunshineLaunchUsesSubprocessInsideAppBundleWithRenamedExecutable | 应用包内 Sunshine.app 只有非默认名称时，以子进程模式定位 |
| REG-003 | 同文件 TestResolveSunshineLaunchSharesExecutableResolutionWithDeploy | 用真实文件与共享解析函数，已部署目录下的 CFBundleExecutable 名称被定位 |
| REG-004 | `packages/core/macdeploy/sunshine_executable_test.go` | 默认名存在、fallback 成功、名称非法、文件不存在或为目录、plutil 失败五类情况 |
| REG-005 | `apps/host-service/internal/deploy/install_test.go` 现有用例 | 部署行为与错误不变，不修改断言 |

## 验证命令
- `cd apps/host-service && go test ./internal/daemon/ -run ResolveSunshineLaunch -count=1`
- `cd packages/core && go test ./macdeploy/ -count=1`
- `cd apps/host-service && go test ./internal/deploy/ -count=1`
