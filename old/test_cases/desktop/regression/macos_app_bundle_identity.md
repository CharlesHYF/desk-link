# macOS 应用包签名与原生文件选择器回归

旧构建仅保留链接器对单个可执行文件的临时签名，应用包资源未被签名，且 `Info.plist` 缺少本地化声明。旧脚本组装的产物严格验签时报 `code has no resources but signature indicates they must be present`，原生选择器报告 `localization=en`、`prompt=Open`。

在 macOS 执行 `go test -count=1 -v ./packages/core/macdeploy -run '^TestBuildMacOSAppSignsBundleAndPreservesEmbeddedApps$'`。测试用真实的打包脚本、`codesign` 和 `plutil`，用专用 Mach-O 夹具替代 Go 编译输入以避免启动实际应用或服务。原生选择器通过 AppKit 构造，仅读取文案。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| MSI-01 | P0 | 应用包签名与标识 | macOS、命令行开发工具 | 缺省签名身份、带两个内置应用的构建 | 根包严格验签及指定代码要求通过，签名标识和 `CFBundleIdentifier` 都为 `com.desklink.app` | 验签与标识断言通过 | Pass | 本地 ad-hoc 签名未启用 Hardened Runtime |
| MSI-02 | P0 | 服务程序签名 | 同上 | 内置 `desk-link` | 服务程序严格验签通过，签名标识为 `com.desklink.core` | 验签与标识断言通过 | Pass | 独立检查服务程序的签名 |
| MSI-03 | P0 | 简体中文选择器与动态库加载 | 同上 | 签名后的 Mach-O 夹具、`-AppleLanguages '(zh-Hans)'` | 进程成功加载内置动态库，选择器默认显示"打开"，本地化与默认语言均为 `zh-Hans` | 原生选择器文案、语言字段及库返回值断言均通过 | Pass | 无需修改系统语言 |
| MSI-04 | P0 | 保留内置签名与链接 | 同上 | 两个内置应用夹具 | 内部代码及资源签名与来源一致，符号链接不变，两个应用分别严格验签通过 | 签名、文件内容与链接目标断言通过 | Pass | 用 `codesign` 校验复制后的完整应用包 |
| MSI-05 | P1 | 拒绝签名损坏的内置应用 | 已构建包、签名后添加资源的夹具 | 以该夹具重新构建 | 构建失败，保留上一次的有效应用包 | 构建报内置应用签名校验失败，原产物签名不变且仍通过严格验签 | Pass | 隔离目录内运行 |

手工构建及真实 Sunshine 动态库加载见 `test_cases/desktop/manual/build_macos_app.md`。Developer ID 签名需要已有身份，本地 ad-hoc 回归覆盖上述用例。
