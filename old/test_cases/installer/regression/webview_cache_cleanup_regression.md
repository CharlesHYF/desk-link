# 卸载后 WebView2 用户数据目录残留回归用例
> 创建日期：2026-12-12
> 被测代码：`apps/installer/internal/winsys/winsys.go`(IsWebViewDataDirName、BuildUserWebViewDataDirs、CollectDescendantPIDs)、`apps/installer/internal/winsys/system_windows.go`(UserWebViewDataDirs)、`apps/installer/internal/winsys/process_windows.go`(TerminateUnderDir)、`apps/installer/internal/teardown/steps.go`(runRemoveWebViewCache)、`apps/installer/cmd/desklink-setup/main.go`(buildWebViewDataDir、removeWebViewDataDir)
> 执行命令：`cd apps/installer && go test ./internal/winsys ./internal/teardown ./cmd/desklink-setup -run Regression -v -count=1`；Windows 专属用例 `go test ./internal/winsys -run "TestTerminateUnderDir|TestUserWebViewDataDirs" -v`
> 根因：Wails v3.1.0 未设置 `WebviewUserDataPath` 时把 WebView2 用户数据放在 `%APPDATA%\<exe 文件名>`（`internal/webview2/pkg/edge/chromium.go` 的 `dataPath := filepath.Join(os.Getenv("AppData"), currentExeName)`），桌面端、安装器与每次卸载的临时副本各产生一个目录；卸载引擎只处理 `%APPDATA%\DeskLink` 与 `%LOCALAPPDATA%\DeskLink`；`TerminateUnderDir` 只按映像路径结束安装目录下的进程，系统目录下的 `msedgewebview2.exe` 子进程不结束，可能占用这些目录

## 修复前实测残留
2026-12-12 在 Windows 11 ARM64 虚拟机（多次安装与卸载过开发版本）只读列出 `%APPDATA%` 下的目录：`desklink.exe`、7 个 `DeskLink-Setup-<版本>.exe`、12 个 `DeskLink-Uninstall-<pid>.exe`、1 个 `uninstall.exe`。

| 测试编号 | 优先级 | 测试用例 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| REG-WEBVIEW-001 | P0 | 识别 DeskLink 程序的 WebView2 目录名 | `desklink.exe`、`DeskLink-Uninstall-4321.exe`、`DeskLink-Setup-1.0.0-x64.exe`；`DeskLink`、`uninstall.exe`、`my-desklink.exe` | 前三个是，后三个不是 | 修复前失败，修复后通过 | 通过 | TestRegressionIsWebViewDataDirName |
| REG-WEBVIEW-002 | P0 | 枚举各用户 Roaming 下的目录 | 两个用户，含 Local 下同名目录、同名普通文件、`uninstall.exe` 目录 | 只返回 Roaming 下三个 DeskLink 目录 | 修复前失败，修复后通过 | 通过 | TestRegressionBuildUserWebViewDataDirsListsOwnedRoamingDirs |
| REG-WEBVIEW-003 | P0 | 结束界面进程的 WebView2 子进程 | 快照：桌面端 10，子进程 20，孙进程 21、22 | 返回 20、21、22 | 修复前失败，修复后通过 | 通过 | TestRegressionCollectDescendantPIDsIncludesWebViewChildren |
| REG-WEBVIEW-004 | P0 | 不结束卸载程序自身、复用进程号与时间未知的进程 | 自身 40 是根的子进程；50 创建早于父进程；60 时间未知 | 返回空 | 修复前后都通过 | 通过 | 保护用例，TestRegressionCollectDescendantPIDsSkipsSelfSubtreeAndReusedParentPID |
| REG-WEBVIEW-005 | P0 | 不保留数据时删除界面缓存 | KeepData=false，预置 `Roaming\desklink.exe\EBWebView` | 目录不存在，无残留 | 修复前失败，修复后通过 | 通过 | TestRegressionRunRemovesWebViewCacheWhenNotKeepingData |
| REG-WEBVIEW-006 | P0 | 保留数据时仍删除界面缓存 | KeepData=true | 界面缓存删除且不在 KeptDataDirs，`%APPDATA%\DeskLink` 保留 | 修复前失败，修复后通过 | 通过 | TestRegressionRunRemovesWebViewCacheWhenKeepingData |
| REG-WEBVIEW-007 | P0 | 安装器 WebView2 目录放在临时目录并按进程区分 | TEMP、进程号 4321 | `<TEMP>\DeskLink\webview2-4321` | 修复前失败，修复后通过 | 通过 | TestRegressionWebViewDataDirIsPerProcessUnderTemp |
| REG-WEBVIEW-008 | P1 | 窗口关闭后删除被占用时重试 | 前两次删除返回占用错误 | 第三次删除成功，等待两次 | 修复前失败，修复后通过 | 通过 | TestRegressionRemoveWebViewDataDirRetriesWhileLocked、TestRegressionRemoveWebViewDataDirReturnsLastErrorAfterAttempts |
| REG-WEBVIEW-009 | P0 | 真实进程树 | Windows：目录内外各一个复制的 cmd.exe 运行 ping | 目录内 cmd 与其 ping 被结束，目录外两者仍运行 | 2026-12-12 虚拟机实跑通过 | 通过 | TestTerminateUnderDirEndsProcessesInsideDirectoryAndTheirChildren |

## 复现测试先失败的记录
修复前（只有接口桩）运行上面的执行命令：
- REG-WEBVIEW-001：`desklink.exe` 等返回 false，`Should be true`。
- REG-WEBVIEW-002：`elements differ`，返回空列表。
- REG-WEBVIEW-003：`[]uint32{0x14, 0x15, 0x16}` 与 `nil` 不一致。
- REG-WEBVIEW-005、006：`Should be false`，`Roaming\desklink.exe` 仍存在。
- REG-WEBVIEW-007、008：返回空路径；删除函数未被调用，`expected: 3 actual: 0`。
