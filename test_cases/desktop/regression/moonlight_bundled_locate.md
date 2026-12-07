# Moonlight 内置位置找不到回归用例
> 创建日期：2026-12-07

## 现象
Windows 安装器把 Moonlight 放在 `<安装目录>\moonlight\Moonlight.exe`，`Locate()` 只查环境变量 `DESKLINK_MOONLIGHT_BIN` 与系统安装位置，返回 `ErrMoonlightNotFound`，控制端无法发起连接。
## 根因
`locateBinaryIn` 没有当前程序路径参数，无法推出安装目录，也就不会查内置位置；`ProgramFiles` 为空时还会在检查任何位置之前直接报错。
## 用例
| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | Windows，安装目录下有 `moonlight\Moonlight.exe`，系统位置没有 | 返回内置路径（修复前该用例无法通过：`locateBinaryIn` 不接收当前程序路径） |
| R-02 | Windows，`ProgramFiles` 为空，安装目录下有内置 Moonlight | 返回内置路径，不报错 |
| R-03 | macOS，程序位于 `X.app/Contents/MacOS/desklink`，`Resources/Moonlight.app` 存在 | 返回应用包内路径 |
| R-04 | 内置位置缺失，系统安装位置存在 | 返回系统安装路径 |
| R-05 | 全部缺失 | 返回 `ErrMoonlightNotFound`，信息列出内置与系统路径 |
测试代码：`apps/desktop/internal/moonlight/moonlight_test.go`，对应 `TestLocateBinaryInFindsWindowsBundledNextToExecutable`、`TestLocateBinaryInFindsWindowsBundledWhenProgramFilesEmpty`、`TestLocateBinaryInFindsMacOSBundledInsideAppBundle`、`TestLocateBinaryInFallsBackToSystemInstallWhenBundledMissing`、`TestLocateBinaryInListsEveryCheckedPathWhenNotFound`。
