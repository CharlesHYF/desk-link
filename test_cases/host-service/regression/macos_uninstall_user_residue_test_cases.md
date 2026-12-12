# macOS 卸载用户目录残留与符号链接越界删除回归用例
> 创建日期：2026-12-13

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 删除 DeskLink.app 自动清理后 `~/Library/WebKit/com.desklink.app` 残留，内含界面 localStorage | 打开过 DeskLink 的用户删除应用，等待清理完成后 `ls ~/Library/WebKit/com.desklink.app`；2026-12-13 在开发机上确认该目录存在且含 `WebsiteData` | Wails v3 在 macOS 使用默认 `WKWebViewConfiguration`，网站数据写入 `~/Library/WebKit/<bundle id>`；`packages/core/macdeploy/layout.go` 的 `UserDataPaths` 只列出 Application Support、Caches、Logs、Preferences 四项 |
| R-02 | 用户把 `~/Library/Application Support` 换成指向其他目录的符号链接时，以 root 运行的清理删除了链接目标下的 `DeskLink` 目录 | 见 RM-02 | `cleanup.removeOwnedPath` 只按字符串校验路径归属后调用 `os.RemoveAll`，父目录中的符号链接会被跟随 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| RM-01 | 用户目录有 `Library/WebKit/com.desklink.app/WebsiteData` 与其他应用的 WebKit 目录 | DeskLink 的删除，其他应用的保留，无失败 | `apps/host-service/internal/cleanup/residue_test.go` 的 `TestRegressionRemoveUserDataDeletesWebKitWebsiteData` |
| RM-02 | `Library/Application Support` 是指向主目录外 `victim` 的符号链接，`victim/DeskLink/important.txt` 存在 | `important.txt` 保留，记录失败，其他用户路径照常删除 | 同文件 `TestRegressionRemoveUserDataDoesNotFollowSymlinkedParentDirectory` |
| RM-03 | `UserDataPaths` 列表 | 含 `Library/WebKit/com.desklink.app`，全部通过归属校验 | `packages/core/macdeploy/layout_test.go` 的 `TestLayoutUserDataPaths` |

测试只使用 `t.TempDir()` 下的部署根目录与用户目录，不碰真实用户目录。

## 复现测试先失败的记录
- RM-01 在修复前失败：`directory ".../Users/alice/Library/WebKit/com.desklink.app" exists`。
- RM-02 在修复前失败：`unable to find file ".../victim/DeskLink/important.txt"`，且 `Should NOT be empty, but was []`（没有记录失败）。

执行命令：`cd apps/host-service && go test ./internal/cleanup -run Regression -v`
