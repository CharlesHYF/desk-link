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

- 登录项只在开机自启开关 `isLaunchAtLogin` 开启时存在。`Presence.Start` 按启动时读到的设置同步一次，之后每次设置保存成功（`OnChange`）再同步一次：开启时幂等注册，目标内容与现有内容一致时不写入，可执行文件路径变化（例如应用被移动）时覆盖；关闭时删除 plist 或 Run 值，不存在视为成功。
- 开发构建（版本为 `dev` 或以 `-dev` 结尾）既不注册也不删除，避免开发时改动已安装版本的登录项。
- 注册或删除失败（路径为空、目录不可写、注册表拒绝）只记 Warn 日志，不影响启动与设置保存，下次启动或保存时再同步。
- 登录项启动带 `--background`，主窗口一律以隐藏状态创建，只常驻托盘或菜单栏；不带参数的普通启动正常显示。macOS 删除 plist 不卸载本次登录已加载的 launchd 作业，作业没有 `KeepAlive`，下次登录不再加载。

```ascii
启动
  |
  +-- 参数含 --background? --否--> 显示主窗口
  |是
  +-- 主窗口隐藏创建，只常驻托盘

Start / 设置保存
  |
  +-- 开发构建? --是--> 跳过
  |否
  +-- isLaunchAtLogin? --是--> Register(当前可执行文件)
  |否
  +-- Unregister()
```

### 与后台服务的区别
开机自启开关只控制桌面应用（界面与托盘）的登录项，不影响 desk-link 后台服务：

| 平台 | 后台服务的开机启动 | 依据 |
| --- | --- | --- |
| macOS | `/Library/LaunchDaemons/com.desklink.core.plist` 的 `RunAtLoad` 为 true，系统启动即运行；Sunshine 由 core 按需加载到用户会话 | `packages/core/macdeploy/plist.go` `writeDaemonEntries` |
| Windows | 服务 `desk-link` 自动启动，`desk-link-sunshine` 手动启动并由 `desk-link` 启停 | `docs/modules/installer/layout.md` 服务定义 |

所以关闭开机自启后本机仍可被远程控制，只是登录后没有托盘图标，被控提示条由下次打开的桌面应用显示。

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

## 明确退出与普通打开

明确退出结束本次系统运行内的 DeskLink 后台业务。运行意图、停止结果和下次开机策略见 [后台服务退出设计](../host-service/overview.md#明确退出和按需恢复)。

### 入口与 Wails 生命周期

| 入口 | 处理 |
| --- | --- |
| macOS 应用菜单"退出 DeskLink"与 `Cmd+Q` | 用带 `CmdOrCtrl+q` 的普通菜单项替换默认 Quit role，保留其余菜单项和角色。菜单回调只受理 `RequestQuit`，由后台协调器执行停止。 |
| macOS Dock 内建"退出" | 通过经验证的原生 Quit Apple Event 来源识别明确退出，受理同一 `RequestQuit`。 |
| 托盘菜单"退出 DeskLink" | 同一个 `RequestQuit` 入口。 |
| 主窗口关闭，`isCloseToTray=false` | `WindowClosing` hook 立即 `event.Cancel()`，受理 `RequestQuit` 并返回。退出期间的重复关闭继续取消。到最终退出阶段才放行 Wails 自身的关闭。 |
| 主窗口关闭，`isCloseToTray=true` | 取消关闭并隐藏主窗口，保留本次运行，不进入退出协调。 |
| 首次部署页取消并退出 | 进入退出协调。仅当平台检查确认没有安装、已加载的服务或受管残留时，完成桌面自有资源清理后退出。 |
| 安装或更新结束桌面进程 | 维护入口声明维护原因，仍按各自已有流程交接与重开，保留后台运行意图。 |
| 操作系统注销、关机、外部终止或崩溃 | 只执行系统退出允许的本地清理。系统服务自身处理系统停止，保持正常开机与崩溃恢复策略。 |

基线中，`main.go` 将托盘、窗口关闭和更新的退出回调都接到 `appBridge.Quit`。`presence/window.go` 当前在不关闭到托盘时直接调用 Quit。Wails 3.1.0 的 macOS 默认 `AppMenu` 使用 Quit role 和 `CmdOrCtrl+q`。`application_darwin_delegate.m` 的 `applicationShouldTerminate:` 同步调用 `application_darwin.go` 的 Go 回调和 `Options.ShouldQuit`。窗口关闭经 `webview_window_darwin.m` 的 `windowShouldClose:` 或 `webview_window_windows.go` 的 `WM_CLOSE` 到 `WindowClosing`。 [Apple 终止回调](https://developer.apple.com/documentation/appkit/nsapplicationdelegate/applicationshouldterminate%28_%3A%29?language=objc) [Apple DTS Dock 退出调用链](https://developer.apple.com/forums/thread/809062)

Darwin 原生接缝只处理本进程应用级 dispatcher 的 `(aevt,quit)`。在 AppKit 已注册处理器后，通过 `AEGetEventHandler` 保存既有回调与引用值，再用 `AEInstallEventHandler` 安装包装。读取失败或未找到可链回的原处理器时保留系统默认行为并记录来源不可核验。包装从收到的事件复制 class、ID、`why?` 和系统只读的 `keyActualSenderAuditToken`。在同一线程用值保存当前调用的来源，原样将事件、应答描述符和引用值传给原处理器一次，原样返回其值并恢复线程上前次来源。跨回调只保留具体值，事件描述符仅在其作用域内使用。实现无需替换 Wails 或修改其他 Apple Event。 [Apple Event Manager](https://developer.apple.com/documentation/applicationservices/apple_event_manager)

`ShouldQuit` 先读取明确的 `closing` 或安装更新原因并按已有终止门控放行。系统的 `kAEShutDown`、`kAERestart` 和 `kAEReallyLogOut` 以及独立的 `kAEQuitAll` 分支保留系统结束语义。仅存在完整 Quit 事件且无系统或未知 reason、发送方待核验时，回调复制值并取消本次默认关闭。后台用事件的 audit token 核验实测系统发送方的 Apple 代码签名要求和标识，匹配才受理 `RequestQuit`。候选未通过核验则按原生结束门控结束，不记录明确停止意图。缺少原始事件的回调保持原生关闭行为。主线程不等待签名核验、HTTP 或后台停止结果。 [Apple currentAppleEvent 的有效范围](https://developer.apple.com/documentation/foundation/nsappleeventmanager/currentappleevent.md)

隔离探针在当前 macOS 取得 AppKit 的应用级原处理器，并用构造的 Quit 事件链回真实处理器。`applicationShouldTerminate:` 同步执行一次，能读取线程内来源，返回取消后线程来源恢复。另七条构造事件核对传给原处理器的引用值、应答、错误返回及四种 SDK reason 和未知来源。原始日志见调查目录 `lifecycle-evidence/quit-chain-appkit.log`。真实 Dock 菜单需在产品验收确认事件字段、实际 audit token 和发送方签名要求。另四次隔离记录只操作应用菜单或快捷键。

Windows `application_windows.go` 的应用窗口过程在默认处理前调用 `Windows.WndProcInterceptor`。`WM_QUERYENDSESSION` 只记录系统正在询问。拦截 `WM_ENDSESSION` 时，`wParam=FALSE` 清除此标记并消费该条消息，防止 Wails 对取消通知也调用 `Quit`。`wParam=TRUE` 记录系统结束原因并继续原生流程。取消和确认路径均不受理明确的停止操作。 [Microsoft WM_ENDSESSION](https://learn.microsoft.com/en-us/windows/win32/shutdown/wm-endsession)

`RequestQuit` 原子地把桌面状态从 `running` 置为 `quitting`，同一时刻只执行一次退出尝试。这个状态立即关闭发起连接、文件发送、自动重连和后台激活入口，并由排队的确认窗等原生更新在执行时复核。Wails `application.go` 的 `cleanup` 先取消应用上下文，再通过 `InvokeSync` 执行 `OnShutdown`、`ServiceShutdown` 和窗口销毁。退出协调器必须在这之前完成网络控制和等待，使用独立且有界的退出上下文。只有停止核验通过才把状态置为 `closing` 并用 `application.InvokeAsync` 提交平台退出。`OnShutdown` 与 `ServiceShutdown` 只取消本地资源并消费已有结果，主线程不等待 HTTP 请求、服务退出、文件传输或需要主线程回调的 goroutine。即使 Wails 因系统原因直接进入 cleanup，也保持这个约束。

### 退出顺序与完成条件

1. 前 8 秒作为桌面清理预算。阻止新任务及重连，主动关闭剪贴板、传输及节点、会话、确认请求订阅中阻塞的读写，并停止由现有 `ActiveConnection` 持有的 Moonlight。正常结束当前控制会话只执行一次，Moonlight 用启动时保存的进程句柄，宽限后仅针对该句柄强制结束并核实，错误或超时记录为不完整。Moonlight 在进程句柄确认结束前保留实际停止结果。桌面退出的清理等待有期限。取消后台订阅的修复见 `clipboard-stop` 和 `confirm-event-delivery`。
2. 本地工作完成或到达预算后，桌面 Go 用已认证的生命周期接口向当前 core 提交停止请求，由 core 终止被控会话、传输、自有 Sunshine、转发与内嵌 tsnet。桌面的等待只读取当前操作结果和 OS 状态，不触发激活。明确记录持有的实例身份。首次部署取消且核验从未安装时，后台停止阶段记录为无需执行。其他情况下未找到旧发现文件或不能连接时只读复核，未经核验的缺失、超时或换代记为 `unverified` 或失败。
3. 每次尝试的桌面总预算初定 45 秒，后段留给 core（最多 30 秒）、只读停止核验与界面退出。仅当每个必需阶段成功且服务进程身份和系统状态核验通过，报告全部停止并退出。失败或超时进入 `quit-failed`，窗口继续响应，显示未确认停止的阶段和自有实例，并提供"重试退出"。失败状态保持后台自动重连和新业务暂停。错误日志只使用操作编号、阶段和摘要。并发 Quit 共用当前尝试的预算和结果。

原生退出准备通过 Go 包函数执行。Wails 的业务对象仅保留框架生命周期方法和既有业务调用。Moonlight 进程退出与本机会话状态分别核验。普通关闭或 Wait 并发时共享首次本机结束调用。明确退出发生临时错误后，只有本机核心在建立会话时确认支持按编号结束，才重新发送匹配原会话的请求。已取得本次可信核心停止结果并核实进程退出时，可证明本机连接和转发已释放。远端本身仍按原有会话结束通知和租约清理，不重新启动业务。

用户点"重试退出"时复用已经核验的阶段。原 core 仍能联系且结果尚未确定时，核对原操作，必要时以同一请求编号重传。若旧 core 已退出且其停止结果失败或未能确认，桌面最多发起一次平台激活，在 5 秒内核验新 core 的发现记录和原操作身份。新的请求绑定新实例并关联旧操作，只调用认证状态读取和 `StopRuntime`。服务已可核验停止时只重试未完成的桌面阶段。身份不匹配、无法核实原停止已受理或超过预算时，窗口保留真实失败状态。结果接受当前尝试的实例、请求和操作编号，仍须核对相关新旧进程及服务的 OS 状态。如果后台安装仍在且已被动核验停止，首次退出联系不到 core 时保持被动。用户点"重试退出"后才短期激活。若后台仍待清理，绑定原停止操作。若是同次系统运行中先前已成功停止，认证端核验原成功和启动代次，重新执行一次仅清理的停止并产生本次结果。该入口不会调用普通打开恢复，也无需关闭当前桌面实例。 [停止重试契约](../proto/local-api.md#安装态运行生命周期)

macOS 在最终核验期间可能短暂启动安装检查进程。先核对原停止实例的身份与结果，再在剩余预算内只读复查系统进程状态。出现新 PID 时继续核验其退出或仅执行安装维护的状态。缺少发现文件不足以确认新进程的用途。 明确打开或重试可以连接正在运行的维护进程。重试先核验上次停止进程已离开。自动登录启动和健康查询不发送激活连接。 [卸载维护](../host-service/overview.md#macos-明确退出后的卸载维护)

### 普通打开与后台启动

无 `--background` 的普通启动、用户点托盘"打开 DeskLink"、macOS 收到明确的 `ApplicationShouldHandleReopen` 时才可执行一次恢复流程。`--background` 来自现有登录项。该次启动不显示主窗口，只读取状态。窗口获焦、确认请求唤起窗口、状态轮询、权限检查和重连均只使用现有已运行的端点。恢复过程和安装状态见 [部署与恢复](setup.md#普通打开恢复)。退出开始后，同一桌面实例拒绝恢复。即使退出从原生菜单发起，排队的确认窗口更新、Dock 重新打开和托盘打开也都复核同一退出状态。已显示的确认提示随清空快照移除。另一个明确打开的桌面实例如果遇到 core 正在停止，等待旧实例结束后才可尝试恢复，整个等待受恢复预算限制。恢复预算为 120 秒：core 等 Sunshine 健康检查通过（上限 90 秒）后才报告 `running`，实测 Windows x64 从服务启动到 `running` 约 40 秒；原先 25 秒的预算会先提示后台超时再自行恢复（2026-12-10 调整）。
