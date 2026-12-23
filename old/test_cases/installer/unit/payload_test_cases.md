# 离线组件包与组装工具单元测试用例
> 被测代码：`apps/installer/internal/payload/*.go`、`apps/installer/cmd/desklink-bundle/main.go`，测试代码：`payload_test.go`、`extract_test.go`、`main_test.go`
> 执行命令：`cd apps/installer && go test ./internal/payload ./cmd/desklink-bundle -race -v`
> 说明：组件包测试用 `fstest.MapFS` 与内存生成的 zip，不依赖真实二进制；测试函数名与用例主题对应，未写时为同名主题的测试

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PAY-001 | P0 | 打开齐全的组件包 | fstest.MapFS 含清单与 zip | Open(fsys) | 成功，Manifest 版本、组件与文件数正确 | 与预计一致 | Pass | - |
| PAY-002 | P0 | 缺 manifest.json | 只有 payload.zip | Open(fsys) | 返回 ErrBundleMissing | 与预计一致 | Pass | - |
| PAY-003 | P0 | 缺 payload.zip | 只有 manifest.json | Open(fsys) | 返回 ErrBundleMissing | 与预计一致 | Pass | - |
| PAY-004 | P1 | 空目录（只有 .gitkeep） | - | Open(fsys) | 返回 ErrBundleMissing | 与预计一致 | Pass | - |
| PAY-005 | P0 | 缺必需文件与组件 | 清单缺 sunshine.exe、Moonlight.exe 与两个组件 | Open(fsys) | 返回 ErrBundleIncomplete，信息列出全部缺项 | 与预计一致 | Pass | - |
| PAY-006 | P1 | 组件许可文件未登记到文件清单 | 清单缺 licenses/sunshine.txt | Open(fsys) | 返回 ErrBundleIncomplete，信息含该路径 | 与预计一致 | Pass | - |
| PAY-007 | P1 | 压缩包缺清单里的文件 | zip 缺 desk-link.exe | Open(fsys) | 返回 ErrBundleIncomplete，信息含 desk-link.exe | 与预计一致 | Pass | - |
| PAY-008 | P0 | 清单路径不安全 | 路径为 `../evil.exe`、`sunshine/../../evil.exe`、`/etc/passwd`、`C:/Windows/evil.exe`、含反斜杠、空 | Open(fsys) | 返回 ErrManifestInvalid | 与预计一致 | Pass | - |
| PAY-009 | P1 | 清单路径重复 | 两个条目同路径，或仅大小写不同 | Open(fsys) | 返回 ErrManifestInvalid | 与预计一致 | Pass | - |
| PAY-010 | P1 | 清单字段不合法 | 摘要格式错误、大小为负、缺版本、引用未知组件、组件 ID 重复 | Open(fsys) | 返回 ErrManifestInvalid | 与预计一致 | Pass | - |
| PAY-011 | P1 | 清单不是 JSON | `{not json` | Open(fsys) | 返回 ErrManifestInvalid | 与预计一致 | Pass | - |
| PAY-012 | P1 | payload.zip 不是 zip | `not a zip` | Open(fsys) | 返回 ErrPayloadInvalid | 与预计一致 | Pass | - |
| PAY-013 | P0 | 压缩包含逃出目录的条目名 | zip 里有 `../evil.txt` | Open(fsys) | 返回 ErrUnsafePath | 与预计一致 | Pass | - |
| PAY-014 | P0 | RequiredBytes | 齐全组件包 | RequiredBytes() | 等于全部文件大小之和 | 与预计一致 | Pass | - |
| PAY-015 | P0 | 读取产品许可证 | - | ProductLicenseText() | 返回 licenses/LICENSE 全文 | 与预计一致 | Pass | - |
| PAY-016 | P0 | 读取组件许可文本 | sunshine 与 desk-link 组件 | LicenseText(id) | 分别返回各自许可文件内容 | 与预计一致 | Pass | - |
| PAY-017 | P0 | 组件不存在 | - | LicenseText("ghost") | 返回 ErrComponentNotFound | 与预计一致 | Pass | - |
| PAY-018 | P1 | 组件没有许可文件 | moonlight 未登记 licenseFile | LicenseText("moonlight") | 返回 ErrLicenseMissing | 与预计一致 | Pass | - |
| PAY-019 | P1 | 许可文本被篡改 | zip 里 LICENSE 内容与清单摘要不符 | ProductLicenseText() | 返回 ErrChecksumMismatch | 与预计一致 | Pass | - |
| PAY-020 | P2 | Manifest 返回副本 | - | 修改返回值里的条目 | Bundle 内部清单不变 | 与预计一致 | Pass | - |
| PAY-021 | P1 | 内嵌目录没有组件包 | 仓库默认只有 .gitkeep | Embedded() | 返回 ErrBundleMissing | 与预计一致 | Pass | - |

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| EXT-001 | P0 | 正常解压且哈希一致 | 齐全组件包 | Extract(ctx, 临时目录, nil) | 全部文件写入对应相对路径，内容一致，返回路径均为绝对路径且在目标目录内 | 与预计一致 | Pass | - |
| EXT-002 | P1 | 不残留临时文件 | - | Extract 成功后遍历目标目录 | 没有 `.desklink-extract-` 开头的文件 | 与预计一致 | Pass | - |
| EXT-003 | P1 | 覆盖已存在的文件 | 目标已有旧 desklink.exe | Extract | 文件被新内容替换 | 与预计一致 | Pass | - |
| EXT-004 | P1 | 进度回调 | - | Extract(ctx, dir, onProgress) | written 单调不减，最后一次 written 与 total 都等于 RequiredBytes | 与预计一致 | Pass | - |
| EXT-005 | P0 | 篡改一个字节 | zip 内 desk-link.exe 内容与清单摘要不符 | Extract | 返回 ErrChecksumMismatch，信息含 desk-link.exe，目标位置不留该文件 | 与预计一致 | Pass | - |
| EXT-006 | P1 | 大小不符 | zip 内文件比清单多出内容 | Extract | 返回 ErrChecksumMismatch，信息含文件名 | 与预计一致 | Pass | - |
| EXT-007 | P0 | 失败时返回已写入路径 | 最后一个文件被篡改 | Extract | 返回 ErrChecksumMismatch，同时返回此前已写入的全部路径且文件存在 | 与预计一致 | Pass | - |
| EXT-008 | P0 | 拒绝 zip-slip 路径 | 清单条目路径为 `../evil.exe` | Extract(ctx, dir/DeskLink, nil) | 返回 ErrUnsafePath，上级目录没有 evil.exe | 与预计一致 | Pass | - |
| EXT-009 | P0 | 路径解析拒绝逃逸 | `../evil`、`a/../../evil`、`/abs/evil`、`C:/evil`、含反斜杠、空、`a//b` | resolveTargetPath | 全部返回 ErrUnsafePath；合法路径返回目标目录下的路径 | 与预计一致 | Pass | - |
| EXT-010 | P0 | 翻转压缩数据字节 | 直接翻转 payload.zip 内 desk-link.exe 压缩数据的每个字节 | Extract | 每个位置要么返回 ErrChecksumMismatch，要么仅翻转了无效填充位且解压内容不变 | 与预计一致 | Pass | 解码错误与 CRC 错误都归为 ErrChecksumMismatch |
| EXT-010 | P0 | ctx 已取消 | ctx 已取消 | Extract | 返回包装 context.Canceled 的错误，没有写入任何文件 | 与预计一致 | Pass | - |
| EXT-011 | P0 | 解压中途取消 | 进度回调里取消 ctx | Extract | 返回包装 context.Canceled 的错误，未写完全部文件，没有残留临时文件 | 与预计一致 | Pass | - |

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| BND-001 | P0 | 齐全输入生成可打开的包 | 临时目录里的全部必需文件与组件许可 | buildBundle(options) | payload.Open 成功，11 个文件，版本、组件、必需文件、组件归属、许可文本均正确，Extract 写出 11 个文件 | 与预计一致 | Pass | - |
| BND-002 | P1 | 组件目录里自动查找许可文件 | Sunshine 目录里有 LICENSE，未传 -sunshine-license | buildBundle | Sunshine 许可文本为该文件内容；Moonlight 没有许可文件，LicenseText 返回 ErrLicenseMissing | 与预计一致 | Pass | - |
| BND-003 | P1 | 输出可重现 | 相同输入 | 连续两次 buildBundle | 两次 payload.zip 字节完全相同 | 与预计一致 | Pass | - |
| BND-004 | P0 | 缺 Sunshine | 未指定 -sunshine-dir | buildBundle | 返回错误，列出 sunshine/tools/sunshinesvc.exe 与 sunshine/sunshine.exe 及 -sunshine-dir，不含 Moonlight；不创建输出目录 | 与预计一致 | Pass | - |
| BND-005 | P0 | 列出全部缺项 | 缺 Sunshine、Moonlight、桌面程序、后台服务、图标、许可证 | buildBundle | 错误信息包含每一个缺失的包内路径 | 与预计一致 | Pass | - |
| BND-006 | P1 | 版本不能为空 | -version 为空白 | buildBundle | 返回含 -version 的错误 | 与预计一致 | Pass | - |
| BND-007 | P0 | 缺项时退出码为 1 | 缺 Sunshine 与 Moonlight | run(args) | 退出码 1，标准错误列出缺项，标准输出为空 | 与预计一致 | Pass | - |
| BND-008 | P1 | 按参数组装成功 | 齐全输入 | run(args) | 退出码 0，输出含"已生成离线组件包"，manifest.json 与 payload.zip 存在 | 与预计一致 | Pass | - |
| BND-009 | P2 | 未知参数 | -unknown | run(args) | 退出码 2 | 与预计一致 | Pass | - |
| BND-010 | P0 | sunshinesvc.exe 只在 tools 下 | Sunshine 目录根没有 sunshinesvc.exe，tools/sunshinesvc.exe 存在 | buildBundle | 成功；清单含 sunshine/tools/sunshinesvc.exe，组件为 sunshine，大小与内容与 tools 下文件一致；包内 sunshine/ 根目录没有 sunshinesvc.exe | 与预计一致 | Pass | TestBuildBundleKeepsSunshineServiceFromToolsDir |
| BND-011 | P1 | 两处都有时以 tools 为准 | 根目录与 tools 下都有该文件且内容不同 | buildBundle | 清单中 sunshine/tools/sunshinesvc.exe 只有一条，内容取自 tools 下，不含 sunshine/sunshinesvc.exe | 与预计一致 | Pass | 边界，TestBuildBundlePrefersToolsSunshineServiceOverRootDir |
| BND-012 | P0 | 两处都没有 sunshinesvc.exe | 根目录与 tools 下都没有 | buildBundle | 返回错误，含 sunshine/tools/sunshinesvc.exe 以及已查找的 tools 与根目录两个磁盘路径；不创建输出目录 | 与预计一致 | Pass | 异常，TestBuildBundleReportsBothCheckedPathsWhenSunshineServiceMissing |
| BND-013 | P2 | 帮助文案写明推荐版本 | - | run(["-h"]) | 退出码 2，标准错误含 v2026.914.233613、Sunshine-Windows-AMD64-lite.zip、v6.2.0 | 与预计一致 | Pass | TestRunHelpMentionsRecommendedVersions |
| BND-014 | P0 | 只有根目录有 sunshinesvc.exe | 根目录有 sunshinesvc.exe，tools 下没有 | buildBundle | 成功；清单登记 sunshine/tools/sunshinesvc.exe，包内 sunshine/ 根目录不留一份 | 与预计一致 | Pass | TestBuildBundleRegistersRootSunshineServiceUnderToolsDir |
