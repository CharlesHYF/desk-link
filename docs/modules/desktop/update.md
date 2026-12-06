# 桌面端自动更新接入（update）
> 模块职责：把 packages/core/updater 接入桌面应用，向前端提供更新状态与操作
> 所属应用：apps/desktop（`internal/update`）
> 关联库：packages/core/updater（流程与规则见 docs/modules/core/updater.md）
> 需求来源：docs/prd.md 3.11

## 功能描述
| 功能 | 说明 |
| --- | --- |
| Wails 绑定 | `GetUpdateStatus`、`CheckUpdate`、`StartUpdate`、`SetAutoCheck`，绑定名前缀 `github.com/CharlesHYF/desk-link/apps/desktop/internal/update.Service.` |
| 事件 | 状态变化时推送 `update:status`，载荷为 `updater.Status` |
| 启动与退出 | `ServiceStartup` 开始"启动检查加每 24 小时检查"，`ServiceShutdown` 停止后台任务 |
| 被控端会话探测 | `LocalSessionProbe` 读取 `local-api.json`，调用本地接口 `GetLocalStatus`，取 `has_active_session`；每次查询重新读文件，服务重启换令牌后仍可用 |
| 控制端会话探测 | `Service.Sessions`（`SessionCounter`）记录本机作为控制端的会话；控制端连接建立时 `Begin`，结束时调用返回的函数；与被控端探测用 `AnyProbe` 组合 |
| 平台安装器 | Windows 用 `WindowsInstaller`；macOS 用 `MacInstaller`，应用包路径取当前进程所在 `.app`，服务程序路径取 `macdeploy.Layout.HelperBinary()`；其他系统安装时返回 `ErrPlatformUnsupported` |

## 路径
| 项 | 位置 |
| --- | --- |
| 更新设置与待确认记录 | 用户配置目录 `DeskLink/update.json` |
| 下载缓存 | 用户缓存目录 `DeskLink/updates/<版本>/` |
| 本地接口发现文件 | 服务数据目录下 `local-api.json`，`DESKLINK_DATA_DIR` 可覆盖 |

## 前端接入
前端经 `src/services/index.ts` 的 `updateDataSource` 读取更新状态，Wails 环境下用 `services/modules/update.ts` 调用绑定并订阅 `update:status`，浏览器预览用 `createMockUpdateDataSource`。界面只经 `@/store` 的 `updateState` 与操作函数访问。

| 位置 | 行为 |
| --- | --- |
| Shell 内容区右上角（位于远程控制横幅下方，不遮挡横幅按钮） | 已发现新版本且流程未结束（available、downloading、waiting-session、installing、failed）时显示"有新版本 {版本号}"，点击打开更新弹窗 |
| 更新弹窗 `Shell/components/UpdateDialog` | 展示更新说明；available 时"下载并安装"调用 `StartUpdate`、"稍后"关闭弹窗；downloading 显示下载百分比；waiting-session 显示"会话结束后将自动安装更新"；failed 显示后端失败文案（含校验失败的"下载的更新文件校验失败，已删除，请稍后重试"）并提供"重试" |
| 设置页 `Settings/components/UpdateSection` | 显示当前版本与上次检查时间；"立即检查"调用 `CheckUpdate`；"自动检查更新"开关调用 `SetAutoCheck`；检查失败显示后端原因，没有检查错误时显示启动核对上次安装的结果提示 `installResultMessage`；"会话中推迟安装"为固定开启，不可关闭 |

关闭弹窗不会取消下载与等待会话结束，流程在后台继续。

## 已知缺口
- 控制端连接流程尚未接入桌面界面，`Service.Sessions.Begin` 暂无调用方，控制端会话中的推迟安装在界面接入后才生效（被控端会话已生效）。
