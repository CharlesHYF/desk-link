# 被控提示、托盘与登录项（desktop / presence）
> 模块职责：会话期间显示正在被控提示条，托盘与菜单栏图标随会话变色并提供断开入口，管理主窗口关闭到托盘与用户级登录项
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：会话状态来自 `DeskService.AddActiveSessionListener`，断开调用 `DeskService.EndActiveSession`，设置来自 `settings.Store`；提示条页面 `/#/control-banner` 由前端实现
> 需求来源：docs/prd.md 3.7 正在被远程控制提示与本地断开、3.14 通用分组

## 目录结构
```text
apps/desktop/internal/presence/presence.go          Presence：装配与会话分发，依赖接口定义
apps/desktop/internal/presence/banner.go            Banner：提示条窗口创建、关闭、位置保留，Wails 窗口适配
apps/desktop/internal/presence/tray.go              Tray：图标切换、断开菜单，Wails 托盘适配
apps/desktop/internal/presence/window.go            WindowLifecycle：关闭到托盘、退出、后台启动显示判断，Wails 主窗口适配
apps/desktop/internal/presence/icons.go             内嵌 icons/tray-idle.png 与 icons/tray-active.png
apps/desktop/internal/presence/loginitem.go         登录项写入逻辑、--background 参数解析
apps/desktop/internal/presence/loginitem_darwin.go  macOS 注册器
apps/desktop/internal/presence/loginitem_windows.go Windows 注册器（HKCU Run）
apps/desktop/internal/presence/loginitem_other.go   其他系统空实现
```

## 总览
```ascii
+---------------------+  AddActiveSessionListener  +----------+
| DeskService         | -------------------------> | Presence |
| (WatchActiveSession)| <------------------------- |          |
+---------------------+     EndActiveSession       +----------+
                                                     |  |  |
                         会话状态                    |  |  +--> WindowLifecycle --> 主窗口 Hide / Quit
                  +----------------------------------+  |         ^ OnChange(settings.Store)
                  v                                     v
            +----------+                          +----------+
            | Banner   |                          | Tray     |
            | 提示条   |                          | 图标/菜单|
            +----------+                          +----------+
```
业务逻辑只依赖接口，不依赖 Wails 具体类型，Wails 适配器（`WailsBannerFactory`、`WailsTrayView`、`WailsMainWindow`）与接口放在同一文件末尾，由 `cmd/desklink/main.go` 装配。

## 依赖接口
| 接口 | 方法 | 真实实现 |
| --- | --- | --- |
| ActiveSessionSource | `AddActiveSessionListener(func(deskservice.ActiveSessionState))` | `*deskservice.DeskService` |
| ConnectRequestSource | `AddConnectRequestListener(func())`、`GetConnectRequests()` | `*deskservice.DeskService` |
| SessionEnder | `EndActiveSession(ctx) error` | `*deskservice.DeskService` |
| SettingsSource | `Get() settings.Settings`、`OnChange(func(settings.Settings))` | `*settings.Store` |
| BannerWindowFactory | `GetPrimaryWorkArea() ScreenArea`、`CreateBannerWindow(BannerWindowSpec) BannerWindow` | `WailsBannerFactory` |
| TrayView | `Install`、`SetIcon`、`SetTooltip`、`SetEndSessionEnabled` | `WailsTrayView` |
| MainWindow | `Show`、`Hide`、`SetCloseHandler`、`SetReopenHandler` | `WailsMainWindow` |
| LoginItemRegistrar | `Register(executablePath) error` | `LaunchAgentRegistrar`（macOS）、`RunKeyRegistrar`（Windows） |

## 提示条窗口
| 项 | 值 |
| --- | --- |
| 页面 | `/#/control-banner` |
| 窗口名 | `control-banner` |
| 大小 | 360 x 44 |
| 属性 | 无边框、始终置顶、不可缩放、Windows 不出现在任务栏 |
| 首次位置 | 主显示器工作区顶部居中，离顶部 8 像素；工作区宽度不大于窗口宽度或取不到时靠左 |
| 拖动 | 页面用 `--wails-draggable` 实现，Go 侧不处理拖动事件 |
| 位置保留 | 会话结束关闭窗口前读取当前位置，本次进程内下一个会话在该位置创建，重启后恢复默认位置 |
| 关闭 | 窗口关闭事件上登记判断，会话进行中拒绝一切关闭请求；会话结束时先允许关闭再调用关闭，在 1 秒内完成 |
| 防窥抓屏排除 | 由防窥任务负责，本模块不实现 |

会话状态处理：

| 收到状态 | 当前窗口 | 动作 |
| --- | --- | --- |
| 有会话，会话编号 A | 无 | 创建窗口 |
| 有会话，会话编号 A | 编号 A 的窗口 | 不重复创建 |
| 有会话，会话编号 B | 编号 A 的窗口 | 关闭 A 的窗口并创建 B 的窗口，位置沿用 A |
| 无会话 | 有窗口 | 记录位置并关闭 |
| 无会话 | 无 | 不做任何事 |

## 托盘与菜单栏
| 项 | 值 |
| --- | --- |
| 图标 | 空闲 `icons/tray-idle.png`（灰色），有会话 `icons/tray-active.png`（橙色），44 x 44 PNG，`go:embed` 内嵌 |
| 提示文字 | 空闲或控制端名称为空显示 `DeskLink`，有会话显示 `DeskLink -- {控制端名称} 正在控制本机` |
| 菜单 | 打开 DeskLink、断开远程控制、分隔线、退出 DeskLink |
| 打开 DeskLink | 还原、显示并聚焦主窗口 |
| 断开远程控制 | 无会话时禁用；点击后在后台调用一次 `EndActiveSession`，超时 5 秒，失败只记 Error 日志 |
| 退出 DeskLink | 先标记退出再退出应用，退出过程中的窗口关闭请求不再被关闭到托盘拦截 |

## 关闭到托盘
| 条件 | 主窗口关闭请求的处理 |
| --- | --- |
| 正在退出 | 放行 |
| `isCloseToTray` 为 true | 取消关闭，只隐藏窗口，应用常驻托盘 |
| `isCloseToTray` 为 false | 退出应用 |

- 开关值启动时取 `Store.Get()`，之后随 `OnChange` 更新，保存设置后的下一次关闭请求立即按新值处理。
- macOS 的 `ApplicationShouldTerminateAfterLastWindowClosed` 为 false，隐藏或关闭窗口不退出应用。
- 点击 Dock 图标（`ApplicationShouldHandleReopen`）与托盘"打开 DeskLink"都显示并聚焦主窗口；Wails 默认只在没有可见窗口时处理 Dock 点击，提示条可见时不会显示主窗口，所以这里单独处理。

## 临时码连接确认

- 确认流报告待确认请求时，`Presence` 用 `application.InvokeAsync` 安排窗口更新。主线程读取当前请求，并检查窗口退出标记与应用上下文。已解决、已过期的请求不会触发窗口显示。
- 主窗口在前台时直接呈现确认框。处于最小化或隐藏状态时，还原并显示主窗口，再请求焦点。Windows 未授予焦点时，任务栏闪烁并显示中文标题"DeskLink - 有人请求控制这台电脑"，用户可切换到该窗口操作。请求结束后清除标题和闪烁。
- 窗口显示使用现有主窗口与托盘处理，窗口关闭行为仍由用户设置决定。前台恢复后界面读取当前请求，处理详情见 `overview.md`。

## 登录项
| 平台 | 位置 | 内容 |
| --- | --- | --- |
| macOS | `~/Library/LaunchAgents/com.desklink.desktop.plist` | `Label` 为 `com.desklink.desktop`，`ProgramArguments` 为当前可执行文件（DeskLink.app 内）与 `--background`，`RunAtLoad` 为 true |
| Windows | `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 的 `DeskLink` 值 | `"<当前 exe 路径>" --background` |
| 其他 | 无 | 空实现 |

- 应用启动时 `Presence.Start` 幂等注册：目标内容与现有内容一致时不写入，可执行文件路径变化（例如应用被移动）时覆盖。
- 开发构建（版本为 `dev` 或以 `-dev` 结尾）跳过注册，避免开发时把临时二进制写进用户登录项。
- 注册失败（路径为空、目录不可写、注册表拒绝）只记 Warn 日志，不影响启动。
- 登录项始终注册，是否在登录后显示主窗口由 `isOpenWindowAtLogin` 决定：参数含 `--background` 且该设置为 false 时主窗口以隐藏状态创建，只常驻托盘；为 true 或不带参数时正常显示。

```ascii
启动
  |
  +-- 参数含 --background? --否--> 显示主窗口
  |是
  +-- isOpenWindowAtLogin? --是--> 显示主窗口
  |否
  +-- 主窗口隐藏创建，只常驻托盘
```

## 卸载清理
| 平台 | 清理 |
| --- | --- |
| macOS | host-service 清理执行器步骤 6 在每个用户目录下同时删除 `Library/LaunchAgents/com.desklink.desktop.plist`，见 `docs/modules/host-service/cleanup.md` |
| Windows | 安装器卸载删除当前用户与已加载用户配置单元的 Run `DeskLink` 值，见 `docs/modules/installer/teardown.md` |

## 异常与边界
| 情况 | 行为 |
| --- | --- |
| 依赖缺失 | `NewPresence` 返回 `ErrOptionsIncomplete`，`main.go` 记 Error 日志，应用继续运行但没有提示条与托盘 |
| 获取可执行文件路径失败 | 记 Warn 日志，登录项不注册 |
| 获取主显示器工作区失败 | 提示条靠左（X 取 0）、顶部留 8 像素 |
| 会话流断开 | `DeskService` 按无会话推送，提示条关闭、托盘切回空闲 |
| 重复的相同状态 | `DeskService` 已去重，提示条再按会话编号去重 |
| 点击断开时会话刚好结束 | 托盘记录的状态为无会话则不调用；已调用时后台返回 NotFound 由 `EndActiveSession` 按成功处理 |

## 测试
用例见 `test_cases/desktop/unit/presence_test_cases.md`，执行 `cd apps/desktop && go test -race ./internal/presence/`。


## 数据流图
```text
会话状态路径
+---------------------------+  WatchActiveSession (流)  +-----------------------------+
| LocalService              | ------------------------> | DeskService                 |
| session.Manager.Watch     |                           | watchActiveSessionOnce      |
+---------------------------+                           | publishActiveSession        |
                                                        +-----------------------------+
                                                           |                        |
                                                           | AddActive              | emit
                                                           | SessionListener        | desk:active-session
                                                           v                        v
                                                +-------------------+     +--------------------+
                                                | Presence          |     | 前端 ControlBanner |
                                                | handleSession     |     | 提示条页面         |
                                                +-------------------+     +--------------------+
                                                   |             |
                                                   v             v
                                           +-------------+  +-------------+
                                           | Banner      |  | Tray        |
                                           | 提示条窗口  |  | 图标、提示  |
                                           +-------------+  +-------------+

断开路径
+-------------------------+     +-------------------------+
| 提示条 endActiveSession |     | 托盘 "断开远程控制"     |
+-------------------------+     +-------------------------+
            |                               |
            +---------------+---------------+
                            v
              +-----------------------------+
              | DeskService.EndActiveSession|
              +-----------------------------+
                            |
                            v
              +-----------------------------+
              | LocalService                |
              | EndActiveSession            |
              +-----------------------------+
                            | sessions.EndWithReason(EndReasonHostLocalEnded)
                            v
              +-----------------------------+
              | refreshCodeAfterLocalEnd    |
              | RefreshCode 刷新临时码      |
              +-----------------------------+
```

- 会话结束后 host-service 再推送无会话状态，`Presence` 关闭提示条并把托盘切回空闲，断开动作本身不直接操作窗口。
- 提示条页面自己也订阅 `desk:active-session`，用于显示控制端名称，断开请求进行中按钮禁用。
