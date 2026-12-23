# 双击安装目录内的卸载程序打开安装界面回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
在 `C:\Program Files\DeskLink` 里双击 `uninstall.exe`，打开的是安装界面而不是卸载界面。从"应用和功能"或开始菜单的"卸载 DeskLink"进入时正常。

## 根因
`uninstall.exe` 是安装器的副本，`parseLaunchMode` 只按命令行参数判定模式。卸载项与快捷方式会带 `--uninstall`，用户直接双击时没有参数，按安装模式启动。

## 修复
`run` 用 `layout.IsUninstallerExe` 判断自身文件名是否为 `uninstall.exe`（不区分大小写），是则没有参数时也进入卸载模式；`--silent` 不能用于卸载程序；带参数时的行为不变。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-UNINSTALLER-001 | 从卸载程序启动，不带参数 | 安装模式 | 卸载模式 | TestParseLaunchModeTreatsUninstallerWithoutArgumentsAsUninstall |
| RG-UNINSTALLER-002 | 从卸载程序启动并带 `--silent` | 静默覆盖安装 | 报参数错误 | TestParseLaunchModeRejectsSilentForUninstaller |
| RG-UNINSTALLER-003 | 文件名为 `Uninstall.EXE`、安装包、卸载临时副本 | 无判定 | 只有 uninstall.exe（不区分大小写）判定为卸载程序 | TestIsUninstallerExeMatchesFileNameIgnoringCase |
| RG-UNINSTALLER-004 | 手工：安装后在安装目录双击 uninstall.exe | 打开安装界面 | 打开卸载界面 | 手工验证 |

测试代码：`apps/installer/cmd/desklink-setup/main_test.go`、`apps/installer/internal/layout/layout_test.go`。
