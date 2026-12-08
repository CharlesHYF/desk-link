# Sunshine.app 无法整包部署回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
部署读取应用包内 `Contents/Resources/sunshine/` 目录并复制到 `DataDir/bin/sunshine`，上游 Sunshine.app 已签名公证并依赖 `../Frameworks`，真实应用包无法按该方式部署，复制出的可执行文件找不到 Frameworks。

## 根因
部署流程假设载荷是一个自包含的目录，没有按应用包整体处理 Contents/MacOS、Contents/Frameworks、相对符号链接与 _CodeSignature。

## 修复
载荷来源改为 `<应用包>/Contents/Resources/Sunshine.app`，整包复制到 `DataDir/bin/Sunshine.app` 并保留符号链接、权限与目录结构；Sunshine plist 指向包内可执行文件，RunAtLoad 与 KeepAlive 为 false。

## 复现测试
| 编号 | 测试代码 | 断言 |
| --- | --- | --- |
| REG-001 | `apps/host-service/internal/deploy/install_test.go` 的 TestInstallCopiesSunshineAppBundleReplacingOldBin | 部署后 SunshineBinary 存在且可执行，旧 DataDir/bin 内容被替换 |
| REG-002 | 同文件 TestInstallPreservesSunshineSymlinks | Frameworks 相对符号链接目标不变且可解析 |
| REG-003 | 同文件 TestInstallWritesSunshinePlistThatOnlyLoads | plist 指向包内可执行文件且 RunAtLoad 与 KeepAlive 为 false |
| REG-004 | `apps/desktop/internal/setup/deploy_test.go` 的 TestDeployRejectsReleaseBundleWithoutSunshineApp | 发布版本缺 Sunshine.app 时不调用 osascript |
