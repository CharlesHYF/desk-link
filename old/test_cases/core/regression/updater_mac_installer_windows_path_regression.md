# macOS 更新安装测试在 Windows 构建任务中失败回归用例
> 创建日期：2026-12-07

## 现象

`.github/workflows/verify.yml` 的 build 任务在 windows-latest 上对 `go.work` 的每个模块依次执行 `go vet ./... && go test ./...`，`bash -e` 在 `apps/desktop` 失败后退出，排在后面的 `packages/core` 从未在 Windows 上跑过测试。`packages/core/updater` 的 `TestMacInstallerReplacesBundleAndRelaunches` 存在同根因断言：

```text
assert.Contains(t, scriptText, filepath.Join(mountPoint, "DeskLink.app"))
```

## 根因

`mountPoint` 来自 `t.TempDir()`，Windows 上形如 `C:\Users\...`。`buildReplaceScript` 经 `escapeAppleScriptString` 把 `\` 转义为 `\\`，脚本文本里不会出现原始路径，断言必然失败。

## 修复

- `packages/core/updater/mac_installer_test.go`：断言改为 `escapeAppleScriptString(filepath.Join(mountPoint, "DeskLink.app"))`，生产代码不变。
- 新增 `TestMacInstallerEscapesBackslashesInWindowsStylePaths`，用 Windows 风格路径直接调用 `buildReplaceScript`，在任何平台都能验证转义行为。

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | Windows 风格源路径传入 `buildReplaceScript` | 脚本含 `SOURCE='C:\\Users\\...\\DeskLink.app'`，不含单反斜杠原路径 |
| R-02 | `Install` 流程的脚本断言按转义后的路径比对 | 在 Windows 与 POSIX 上都通过 |

测试代码：`packages/core/updater/mac_installer_test.go`，Go 测试与被测源码同目录。
