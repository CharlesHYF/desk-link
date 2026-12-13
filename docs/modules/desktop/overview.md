# 桌面应用总览（desktop）
> 模块职责：DeskLink 桌面窗口，用 Wails v3 承载 Vue 3 + TypeScript 界面
> 负责人：Claude Opus 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：经 Wails 绑定 DeskService 调用本机 desk-link 服务的 LocalService 与 ConnectionService，见 `desk-service.md`
> 需求来源：docs/prd.md 1 形态、3.3 至 3.14 的界面部分

## 当前状态
界面从本地 Vue 原型迁移而来，交互逻辑与状态以原型为准，视觉可以重新设计。Wails 窗口内的账号、本机名称与系统、tailnet IP、设备列表、登录、退出登录、被控开关、连接、剪贴板同步与文件传输已接入 DeskService（见 `desk-service.md`），浏览器开发模式仍使用模拟实现；仍是模拟数据的字段与后台缺口见下文"已知缺口"；`/installer` 与 `/uninstaller` 页面在 Wails 安装器窗口内已接入真实的 InstallerService；部署与系统权限经 `setup.Service` 真实检测；连接记录、局域网连接开关、桌面设置与诊断导出已接入真实服务；原型控制台已移除。

## 目录结构
```text
apps/desktop/
  assets.go               内嵌 frontend/dist，供 Go 入口读取
  cmd/desklink/main.go    Wails 应用入口，创建主窗口
  cmd/desklink/main_window.go  主窗口参数：固定 1200 x 780，禁止调整大小、最大化与全屏
  cmd/desklink-connect/   无界面控制端连接命令，用于真机实测
  internal/moonlight/     定位 Moonlight、独立配置目录、pair 与 stream 命令
  internal/connector/     四步连接流程、失败文案与会话结束清理
  internal/deskservice/   Wails 服务 DeskService，转交本机服务数据并推送事件，见 desk-service.md
  internal/clipboard/     本机剪贴板读写与同步 Agent，见 clipboard.md
  internal/transfer/      文件扫描、逐个上传与进度计算，见 file-transfer.md
  internal/quality/       画质可选项、三档预设与 Moonlight 参数的纯计算，见 quality.md
  internal/capability/    控制端主屏与硬件解码能力查询，见 streaming.md
  internal/streaming/     画质 Wails 服务、画质设置存储与中继降档，见 streaming.md
  internal/update/        自动更新的 Wails 服务、本机会话探测与平台安装器选择，见 update.md
  frontend/
    src/
      assets/             品牌图标、字体与许可文件
      components/         CH UI 组件库（Ch*）与应用组件 DeskStatePane、DeskQualityPicker、DeskBrandLogo、DeskPermissionList
      constants/          选项与导航配置
      router/             路由表（hash 模式）
      services/           数据源入口、模拟实现、安装器真实适配器（modules/installer.ts）、桌面真实适配器（modules/desk.ts）、部署权限 Wails 绑定实现（modules/wails.ts）、画质 Wails 绑定实现（modules/quality.ts）、本机服务 ConnectRPC 客户端（modules/local.ts）与设置 Wails 实现（modules/settings.ts）
      store/              界面数据 deskData、界面状态 prototypeState、部署与权限状态 setupState、画质状态 qualityState（modules/quality.ts）、设置状态 settingsState（modules/settings.ts）、权限引导状态 permissionGuideState（modules/permissionGuide.ts）
      style/              组件库样式、设计令牌与 desk-app.css
      types/              类型定义
      utils/              工具函数，含画质展示格式化 streamQuality.ts 与设备转换 deskDevice.ts
      views/              页面
    tests/                Vitest 单元测试
```

## 窗口外观
主窗口与安装器窗口都使用 Wails 的系统原生标题栏，`views/Shell/index.vue` 不再渲染模拟的红绿灯、Windows 标题栏按钮与窗口外圆角、阴影，main、bare、installer、banner 四种布局的界面铺满原生窗口内容区，浏览器开发模式同样不渲染模拟窗口框。窗口标题由 Go 入口设置，不随路由变化。

画质折叠行与中继提示的收起过渡依赖 `.desk-expand` 的 `grid-template-rows` 过渡，收起时内容节点必须保留在 DOM 中，根因与用例见 `test_cases/desktop/regression/quality_collapse_test_cases.md`。

## 页面
| 路由 | 页面 | 说明 |
| --- | --- | --- |
| `/onboarding` | 首次启动引导 | macOS：欢迎、部署、系统权限、登录 Tailscale、允许被控、完成，登录步骤接入真实 desk-link 服务；unsupported 时去掉部署步骤，权限页只显示无需授权说明。`?step=deploy` 直接定位到部署步骤；见下文"首次启动引导与账号登录" |
| `/devices` | 设备列表 | 本机卡片固定第一位；已登录显示同账号设备、搜索与在线离线筛选，未登录只显示登录引导与设备 ID 连接入口；连接进度遮罩，详见下文设备页一节 |
| `/connect-code` | 设备 ID 连接 | 先输入伙伴的设备 ID（允许空格，输满 9 位才能连接），再在弹窗中输入验证码或固定密码；验证码错误或过期时弹窗保持打开并显示提示，设备 ID 不存在、对方离线、未开启远程协助与版本不兼容时关闭弹窗在页面提示；最近连接只列出设备 ID 对端并去重，最多 5 条 |
| `/records` | 连接记录 | 侧边导航第三项，布局 main；按方向与结果筛选，清空需二次确认，见下文"连接记录页" |
| `/stream/:deviceId` | 串流中 | 会话面板、画质、显示器、文件传输 |
| `/settings/:section` | 设置 | 通用、网络（账号登录与退出已接入真实服务）、被控、画质、剪贴板与文件、更新、诊断、关于（网络唤醒与防窥已推迟到后续版本，见 decisions.md 31，没有设置分组）；通用、被控、诊断已接入真实设置与诊断导出，见下文"设置页数据接入" |
| `/control-banner` | 被控提示条 | 布局 banner，由被控提示窗口加载；Shell 不渲染导航、横幅与对话框，见下文"被控提示条页面" |
| `/installer` | 安装向导 | 四步：欢迎与许可、安装位置、安装进度、完成，由 Windows 安装器窗口加载 |
| `/uninstaller` | 卸载向导 | 三步：确认、卸载、完成，由 Windows 安装器以 `--uninstall` 加载 |

路由用 hash 模式：Wails 资源服务只对根路径回退到 index.html，history 模式下刷新子路由会得到 404。

## 设备页
### 功能描述
`/devices` 只从 `@/store` 读取数据，需求来源 PRD 3.3 与 3.4：
- 挂载时 `startDevicePolling()`，卸载时 `stopDevicePolling()`；列表来自 `deskData.devices`，用 `filterDeskDevices` 按设备名与 DNS 名过滤，再按在线、离线标签筛选
- 未登录（`prototypeState.isSignedIn` 为 false）只显示本机卡片与"未登录 Tailscale"提示框，提示框内放"去登录"（`/onboarding`）与"用设备 ID 连接"（`/connect-code`）两个按钮，不渲染"我的设备"标题、搜索框、设备网格与空列表
- 设备列表完成首次读取前（`deskStatus.isDevicesLoaded` 为 false，读取成功或失败都算完成，退出账号后重置）显示"正在加载设备"，不显示空列表原文，避免用户误以为账号下没有设备（2026-12-10 起）。
- 已登录且列表为空且无列表错误时显示 PRD 空列表原文；有列表错误（`deskStatus.devicesError`）时在列表上方显示"无法连接 Tailscale 服务器，设备列表可能不是最新的"与原始错误，并保留上次列表；服务不可用（`isServiceAvailable` 为 false）时显示 `serviceMessage`
- "我的设备"标题栏右侧、搜索框左边有刷新图标按钮，悬停提示"刷新"（2026-12-12 起）。点击后调用 `refreshDevices()` 立即重新读取设备列表与在线状态，不新增数据通道，轮询照常进行。刷新期间图标用全局 `desk-spin` 动画持续旋转并禁用按钮，处理函数同时检查刷新中标记，连点只发起一次读取；旋转至少保持 `MIN_REFRESH_SPIN_MS`（500 ms），读取完成且达到最短时长后才停止，避免一闪而过。读取结束后 `deskStatus.devicesError` 非空视为失败：保留原列表，`toast.error('刷新失败，请稍后重试')`，列表上方的错误提示照常显示；成功不提示。系统开启"减少动态效果"（`prefers-reduced-motion: reduce`）时 `desk-spin` 不旋转，改为在按钮左侧显示"刷新中"文字，刷新结束后隐藏，两种状态都只用 CSS 切换。用例见 `test_cases/desktop/unit/devices_connect_test_cases.md` DV-011 至 DV-016
- 设备卡片显示设备名、在线状态与 `buildLinkText` 文案；中继卡片用警告色，悬停提示 PRD 原文；`isLinkKnown` 为 false 显示"检测中"；`os` 为 `unknown` 显示通用设备图标并隐藏系统文字；在线设备主按钮"连接"调用 `connectDevice`，离线设备没有任何操作（网络唤醒推迟到后续版本，`DeskDevice` 没有 `canWake` 与 `wakeRelayName` 字段）
- 本机卡片显示"本机"标签与 `deskData.localMachine` 的名称、tailnet IP；"允许被远程控制"开关调用 `requestRemoteControlAllowed`，"缺少权限，不能被控制"标签点击调用 `openPermissionGuide` 打开权限引导，失败时 store 回滚开关，卡片提示"设置失败：原因"
- 本机卡片显示 3-3-3 分组的设备 ID 与"复制并分享"按钮（文案"DeskLink 设备 ID：541 995 352，验证码：PC4WKYFT"，仅使用固定密码时只含设备 ID）；验证码默认明文，眼睛图标切换显示与隐藏，刷新按钮手动换码，标注"每次远控结束后自动更换"；验证方式为仅使用固定密码时不显示验证码；固定密码一行下方是"验证方式"入口，弹窗三选一，没有固定密码时只能选仅使用临时验证码（2026-12-12，原"临时连接码"一栏作废）。用例见 `test_cases/desktop/unit/device_code_ui_test_cases.md`
- 本机卡片不显示证书指纹。（作废，2026-12-10：本机卡片默认收起的"连接详情"与连接码页引导核对指纹的提示，见 docs/decisions.md 第 59 条。）设备 ID 连接页只在对方证书与上次连接时不同时警告，说明可能是对方重装或有人冒充，用户选"仍然连接"才信任新证书。用例见 `test_cases/desktop/regression/local_fingerprint_collapse_test_cases.md`

### 连接进度
`ConnectOverlay` 不再自带计时，四步（检查网络、验证身份、配对、启动画面）由 `deskStatus.connect` 驱动：

| `connect.status` | 界面 |
| --- | --- |
| running（含 idle） | `stage` 之前的步骤为完成，`stage` 为进行中，其后为待处理；按钮"取消"调用 `cancelConnect` 后关闭遮罩 |
| failed | `stage` 对应步骤标红，提示框显示后台 `message`（为空时用该步骤默认文案）；按钮"重试"调用 `retryConnect`，"关闭"只关闭遮罩 |
| success | 四步全部完成，遮罩通知设备页，页面设置 `prototypeState.streamLinkMode` 为该设备 `linkMode` 并跳转 `/stream/:deviceId` |
| idle 且 `reason` 为 `cancelled` | 直接关闭遮罩，不显示失败 |

失败提示的容器始终保留在 DOM 中，只切换 `is-open`，以保留收起动画（见 `test_cases/desktop/regression/quality_collapse_test_cases.md` Q-03）。用例见 `test_cases/desktop/unit/devices_connect_test_cases.md`，未登录展示与按钮位置的回归用例见 `test_cases/desktop/regression/devices_signed_out_test_cases.md`。

## 界面数据源
### 功能描述
页面与组件只从 `@/store` 读取数据。`main.ts` 先用 `router.resolve` 解析打开时的地址（不触发导航与守卫），在安装路由、应用挂载前调用 `store/modules/desk.ts` 的 `loadDeskData()`；安装器与卸载器窗口（`layout` 为 `installer`）没有桌面应用的后端接口，跳过这一步，Shell 也不订阅连接确认请求、不启动更新监视、本机状态轮询与启动检查（2026-12-10 起）。`loadDeskData()`：读取快照写入响应式对象 `deskData`，读取本机状态，并订阅全部 `desk:*` 事件；连接、登录等运行状态写入响应式对象 `deskStatus`。数据源接口 `DeskDataSource` 定义在 `src/types/modules/desk.ts`，入口 `src/services/index.ts` 的 `deskDataSource` 在每次调用与订阅时才选择实现（Wails 在页面脚本之后才注入 environment）：
- environment 已注入则用 `services/modules/desk.ts`；页面由 Wails 原生窗口承载但尚未注入时等待 `wails:runtime-config-ready`；其余情况使用 `services/modules/mock.ts` 的 `mockDeskDataSource`
- 真实实现用 `@wailsio/runtime` 的 `Call.ByName` 调用 `deskservice.DeskService`，用 `Events.On` 订阅 `desk:*` 事件，不生成绑定代码；方法名、事件名与字段名见 `desk-service.md`

### 接口信息
| 项 | 值 |
| --- | --- |
| 快照 | `DeskDataSource.loadSnapshot(): Promise<DeskSnapshot>` |
| 本机与设备 | `getLocalStatus()`、`listPeerLinks()` |
| 登录与被控 | `startLogin()`、`openLoginPage()`、`logout()`、`setRemoteControlAllowed({isAllowed})`；权限的检测与打开系统设置不在 `DeskDataSource`，统一经 `DeskSetupSource`，见"部署与权限数据源"一节 |
| 连接 | `connectDevice({deviceId, deviceName})`、`cancelConnect()`、`endConnection()`、`endActiveSession()` |
| 诊断 | `exportDiagnostics()` 调用 `DeskService.ExportDiagnostics`，返回 `{filePath, isCancelled}` |
| 剪贴板 | `getClipboardState()`、`setClipboardSyncEnabled(isEnabled)` |
| 文件传输 | `pickFilesToSend(isDirectory)`、`sendFiles(deviceId, paths)`、`cancelTransfer(transferId)`、`getReceiveDirectory()`、`pickReceiveDirectory()` |
| 事件订阅 | `onNodeState`、`onServiceStatus`、`onConnectProgress`、`onConnectFinished`、`onSessionEnded`、`onActiveSession`（`desk:active-session`，载荷 `{hasActiveSession, clientName, sessionId}`）、`onClipboardState`、`onClipboardSynced`、`onClipboardSkipped`、`onTransferStarted`、`onTransferProgress`、`onTransferFinished`，返回取消订阅函数 |
| store 动作 | `loadDeskData`、`refreshLocalStatus`、`refreshDevices`、`startDevicePolling`、`stopDevicePolling`、`startLocalStatusPolling`、`stopLocalStatusPolling`、`startLogin`、`reopenLoginPage`、`logout`、`setRemoteControlAllowed`、`connectDevice`、`retryConnect`、`cancelConnect`、`endConnection`、`endActiveSession`、`exportDiagnostics`、`startActiveSessionWatch`、`loadConnectionRecords`、`loadRecentConnectionRecords`、`clearConnectionRecords`、`saveLanConnectAllowed`、`refreshClipboardState`、`setClipboardSyncEnabled`、`pickFilesToSend`、`sendFiles`、`cancelTransfer`、`getReceiveDirectory`、`pickReceiveDirectory` |

### 字段来源
Wails 窗口内 `loadDeskSnapshot` 先构造空快照再合并真实字段，不调用 `mockDeskDataSource.loadSnapshot`；浏览器开发模式全部来自模拟数据：

| 字段 | 来源 |
| --- | --- |
| account | 真实：`accountLoginName`、`tailnetName` |
| localMachine.name、os、tailnetIp | 真实：`hostname`、`os`、`tailscaleIps[0]` |
| localMachine.lanIp、connectCode、hasFixedPassword、certificateFingerprint | 空值，由 `loadConnectCodeInfo` 经连接码数据源写入 |
| 局域网连接码连接开关 `deskStatus.isLanConnectAllowed` | 真实：`GetConnectCodeInfo.isLanConnectAllowed`，修改经 `SetLANConnectAllowed` |
| 防窥模式开关 `deskStatus.isPrivacyModeEnabled` | 真实：`GetLocalStatus.isPrivacyModeEnabled`（缺省按关闭），修改经 `DeskService.SetPrivacyModeEnabled` |
| devices | 真实：`listPeerLinks` 经 `buildDeskDevice` 转换，节点未运行时为空 |
| 连接记录 `recordsState` | 真实：`LocalService.ListConnectionRecords`、`ClearConnectionRecords`，不属于 `DeskSnapshot` |
| releaseNotes | 空数组，暂无真实来源 |
| transfers | 空数组，由 `desk:transfer-*` 事件驱动，见"串流页剪贴板与文件传输"一节；原型的 `incomingFileNames` 与"模拟收到文件"已作废并删除 |
| controller | 空文案与安全默认值（displayText 为空、1080p、60 Hz、无 HDR、解码器为空），暂无真实来源 |
| streamStats | null，界面显示暂无数据，字段来源与显示规则见 `streaming.md` 的统计显示一节 |
| installTasks、uninstallTasks | 原型遗留，安装器页面已改用真实进度事件，不再读取 |

后台服务不可用时快照的真实字段为空，`refreshLocalStatus` 把 `deskStatus.isServiceAvailable` 置为 false 并记录原因。

后台服务晚于桌面应用启动时，收到 `desk:service-status` 的 `isAvailable` 为 true 后，store 调用 `refreshAfterServiceRecovered`：先 `refreshLocalStatus`，读取成功且 `nodeState` 为 `running` 时再 `refreshDevices`，使本机系统、名称与被控开关恢复为后台真实状态。

### 设备转换
`utils/deskDevice.ts` 的 `buildDeskDevice` 把 `PeerLinkRespVO` 转为 `DeskDevice`：

| kind | 转换结果 |
| --- | --- |
| offline | `isOnline=false` |
| direct | `linkMode=direct` |
| relay | `linkMode=relay`，`regionName` 取后台区域名 |
| peer-relay | `linkMode=relay`，`regionName=对等中继` |
| unknown | 在线，`isLinkKnown=false` |

后台不提供系统与显示器信息，`os` 为 `unknown`、`displays` 为空、`encoder` 取默认值。`buildLinkText` 返回 `直连 12 ms`、`中继·香港 86 ms`、`检测中`、`离线`；`sortDeskDevices` 在线在前、同组按名称排序；`filterDeskDevices` 按设备名与 `dnsName` 不区分大小写过滤。`DeskDevice` 为此新增 `dnsName`、`regionName`、`isLinkKnown` 三个字段。

`DeskDevice` 上的 `displays` 与 `encoder` 只保留给浏览器开发模式的模拟设备，画质与显示器列表不再读取它们，统一来自画质服务，见下文"画质数据源"。串流页的设备在 `deskData.devices` 中找不到时不再回退到第一台设备，直接 `router.replace('/devices')`；设置页画质区在设备列表为空时只显示空态提示，不渲染设备选择、显示器折叠行与画质选择器。串流画面只在 Moonlight 窗口中显示，串流页背景是 `MoonlightStatus` 说明（"画面在 Moonlight 窗口中显示"、设备名与当前显示器），不再绘制原型的模拟远端桌面；统计没有真实数据时显示"暂无数据"。

### 业务流程
```ascii
main.ts
  |
  +-- router.resolve(打开时的 hash)               installer 布局到此为止，直接挂载
  +-- loadDeskData()                              store/modules/desk.ts
  |     +-- 订阅五类 desk:* 事件
  |     +-- deskDataSource.loadSnapshot()         Wails 内为真实字段加空值，浏览器预览为模拟数据
  |     +-- refreshLocalStatus()                  写入 deskStatus、isSignedIn、被控状态
  |
  +-- createApp(App).use(ChUI).use(router).mount("#app")

页面挂载 --> startDevicePolling()  每 5 秒 refreshDevices()，未登录时跳过

Shell 挂载 --> startLocalStatusPolling()  每 2 秒 refreshLocalStatus()，installer 窗口不轮询
```
读取快照失败时仍读取本机状态，随后错误由 `main.ts` 记录并继续挂载。

### 本机状态读取时机
除 `loadDeskData`、登录完成、服务恢复可用与退出登录时各读取一次外，Shell 挂载后每 `LOCAL_STATUS_POLL_INTERVAL_MS`(2000 ms)读取一次本机状态，被控横幅随 `hasActiveSession` 更新，控制端在会话中途连上或断开时横幅随之出现或消失。上一次读取未结束时跳过本次；窗口布局为 `installer` 时不轮询，Shell 卸载时停止。后台没有推送会话变化的事件，所以只能轮询；设备列表轮询的间隔与条件不受影响。

### 真实数据源路径
```ascii
views/*.vue
  |  读取 deskData、deskStatus，调用 store 动作
  v
store/modules/desk.ts
  |  deskDataSource(每次调用时选择实现)
  v
services/index.ts --> Wails 窗口内 --> services/modules/desk.ts
  |                                      |  Call.ByName / Events.On
  |                                      v
  |                                   DeskService(Go)
  |                                      |  localapi 客户端 + 令牌
  |                                      v
  |                                   desk-link 服务(LocalService / ConnectionService)
  |
  +--> 浏览器开发模式 --> services/modules/mock.ts(全部为模拟数据)
```
登录、连接两条流程的时序见 `desk-service.md`，含 drawio 图的数据流总图见 `docs/diagrams/desktop-wiring.drawio`。

### 已知缺口
| 缺口 | 现状 | 影响 |
| --- | --- | --- |
| 设备系统与被控状态 | `PeerLink` 没有系统、是否允许被控、是否正在被控字段，`os` 为 `unknown`，不过滤只装 Tailscale 的设备 | 设备卡片使用通用图标，列表里可能出现不能被控制的对端，需 host-service 扩展，取舍见 `docs/decisions.md` 第 21 条 |
| 无真实来源的字段 | `controller`、`releaseNotes`、`streamStats` | Wails 窗口内为空值，串流统计显示暂无数据，对应后台接口随各自任务接入；文件传输与剪贴板同步已改为真实数据，不再是缺口 |
| 桌面端异常退出 | 正常退出由 `ServiceShutdown` 清理服务端连接，异常退出时无人调用 `EndConnection` | 服务端连接保留到同一设备再次连接或手动清理，见 `docs/decisions.md` 第 18 条 |

### 状态同步规则
| 触发 | 行为 |
| --- | --- |
| 节点状态为 running 或 `isLoginFinished` | `isLoginPending=false`，刷新本机状态与设备 |
| `cancelLoginWait` | `isLoginPending=false`，`loginError` 清空，并使尚未返回的 `startLogin` 失败不再写入错误；不改 `nodeState`、`authUrl`，不调用 `logout`；跳过之后后台新推送的带 `errorMessage` 的 `desk:node-state` 仍写入 `loginError`，视为新事件 |
| 本机状态读取成功 | `isSignedIn` 等于 `nodeState==="running"`，`isAllowRemote`、`isBeingControlled`、`controllerName` 与本机状态一致 |
| `refreshDevices` 失败 | 保留上次列表，写入 `devicesError` |
| `setRemoteControlAllowed` 失败 | 回滚开关并抛出错误 |
| `desk:connect-finished` | 成功写 `success`，用户取消回到 `idle`，其余写 `failed` 与原因 |
| `desk:clipboard-state` | 写入 `deskClipboard` 的 `isEnabled`、`isSessionActive`、`isSupported`，并同步 `prototypeState.isClipboardSync` |
| `desk:clipboard-synced` | `deskClipboard.syncedNonce` 加 1，串流页据此闪烁剪贴板图标 |
| `desk:clipboard-skipped` | `deskClipboard.lastNotice` 取后台 message（为空取 `剪贴板内容过大，未同步`），`skippedNonce` 加 1，串流页 `toast.warning` 提示 |
| `setClipboardSyncEnabled` 失败 | 回滚 `deskClipboard.isEnabled` 与 `prototypeState.isClipboardSync` 并抛出错误，设置页 `toast.error('设置失败：<原因>')` |
| `desk:session-ended` | `connect.status` 回到 `idle`，`sessionEnded.nonce` 加 1 并写入 `sessionEnded.deviceId` 与 `sessionEnded.message`；原型的 `connectionLostNonce` 与模拟重连已作废并删除 |
| 串流页收到会话结束且设备为当前串流设备 | 原因为空 `toast.info('与 <设备名> 的连接已断开')`，非空 `toast.error('与 <设备名> 的连接已断开：<原因>')`，并跳转 `/devices`；用户主动断开期间收到的会话结束不重复提示 |
| 被控横幅点击"断开" | 经 `store.endActiveSession` 调用 `DeskService.EndActiveSession` 结束后台会话，调用期间按钮禁用；无论成败都刷新本机状态，横幅以刷新后的 `hasActiveSession` 为准，不乐观隐藏；成功 `toast.success('已断开 <控制端名称> 的远程控制')`，失败 `toast.error('断开失败：<原因>')` |
| 串流页点击"断开"或"放弃并断开" | 先 `await endConnection()`，成功后 `toast.info('已断开与 <设备名> 的连接')` 并跳转 `/devices`；失败 `toast.error('断开失败：<原因>')` 并留在串流页，可再次点击 |
| 串流页画质选项的 `selectedDisplayId` 变化 | 被控端拔掉正在串流的显示器并自动切回主屏时，`toast.info('被控端显示器已断开，已切换到 <显示器名>')`，显示器名按 id 在 `host.displays` 中查找，找不到时用显示器编号；以下情况不提示：选项首次加载（变化前后任一为 `DEFAULT_DISPLAY.id`）、变化前后任一为虚拟防窥显示器 `virtual-privacy`、用户经显示器面板切换期间（由 `changeMonitor` 自己提示 `已切换到 <显示器名>，画质选项已更新`）、设备不存在 |

`refreshDevices` 会保留上一轮同一设备已知的显示器与系统信息，使浏览器开发模式的模拟设备不因轮询丢失能力数据；真实服务下上一轮没有这些信息，该规则不生效。

### 浏览器开发模式
`mockDeskDataSource` 的登录在 3 秒后推送 `isLoginFinished`，连接按检查网络、验证身份、配对、启动画面四步推送进度；每种失败原因各有一台设备名以 `失败演示` 开头的模拟设备（设备 ID 为 `mock-fail-<reason>`），轮询刷新后出现在设备列表末尾。

### 画质数据源
画质可选项、预设、置灰原因与码率提示全部由 Go 的 `streaming.Service` 计算，前端只渲染返回值，不保留任何 TS 版计算，契约见 [streaming.md](streaming.md)。

| 层 | 文件 | 职责 |
| --- | --- | --- |
| 类型 | `types/modules/quality.ts` | 请求、响应与事件载荷（`QualityOptionsReqVO`、`SaveQualitySelectionReqVO`、`SwitchDisplayReqVO`、`DeviceReqVO`、`DefaultPresetReqVO`、`QualityOptionsRespVO` 及子结构、`RelayDowngradedRespVO`、`DirectRestoredRespVO`），字段与 Go 的 JSON 一一对应，分辨率为 `width`、`height` 数值 |
| 常量 | `constants/modules/quality.ts` | 绑定前缀 `github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming.Service`、三个事件名、码率偏高与中继文案 |
| 数据源 | `services/modules/quality.ts` | 用 `Call.ByName` 调用 `GetQualityOptions`、`StopWatchingHostInfo`、`SaveQualitySelection`、`GetDefaultPreset`、`SetDefaultPreset`、`SwitchDisplay`、`RestorePreset`，用 `Events.On` 订阅 `quality:options`、`quality:relay-downgraded`、`quality:direct-restored`；运行时按需加载 |
| 模拟 | `services/modules/mock.ts` 的 `mockQualityDataSource` | 浏览器预览用，静态返回 PRD 3.6 三组硬件的结果（`render-box` 为 4K 144 Hz 被控端加 1440p 120 Hz 控制端，`office-pc` 为 1440p 60 Hz 加 1080p 60 Hz 控制端且有两块显示器，`meeting-room` 为 1080p 且中继），保存与切换显示器只回填请求值 |
| 入口 | `services/index.ts` 的 `qualityDataSource` | 按现有 `resolveSource` 模式在每次调用与订阅时选择 Wails 或模拟实现 |
| 状态 | `store/modules/quality.ts` | `qualityState.devices[设备编号]` 保存最新选项、加载中、错误消息、中继锁定、中继提示与恢复按钮的档位；`qualityState.defaultPreset` 保存默认档位 |

状态动作与规则：

| 动作 | 说明 |
| --- | --- |
| `loadQualityOptions(deviceId, displayId?)` | 读取选项，未指定显示器沿用上次选中的显示器；请求不再带防窥标记（防窥推迟到后续版本，Go 侧取默认值 false）；失败写入 `errorMessage` 不抛出。有活动会话时 Go 按会话状态的显示器与防窥标记计算，见 [streaming.md](streaming.md) |
| `saveQualitySelection(deviceId, selection)`、`switchQualityDisplay(deviceId, displayId)` | 调用后用返回的选项替换该设备的选项，失败只记录错误并保留原选项 |
| `startQualityWatch()` | 订阅三个事件，多个调用方共用一组订阅，全部取消后才真正取消；`quality:options` 替换对应设备的选项，`relay-downgraded` 设置 `isRelayLocked` 与提示、清除恢复按钮并重新读取选项（Go 不会为降档推送 `quality:options`，重新读取后当前档位才变为流畅），`direct-restored` 解除锁定、记录 `restorePreset` 并重新读取选项以清除 `isRelay` |
| `acquireQualityDevice(deviceId)` | 登记设备的使用方，最后一个使用方释放后调用 `StopWatchingHostInfo` |
| `restoreQualityPreset(deviceId)` | 成功后清除恢复按钮与中继提示并重读选项，失败保留按钮并记录错误 |
| `loadDefaultPreset()`、`changeDefaultPreset(preset)` | 默认档位只存档位名（`hd`、`balanced`、`smooth`） |

界面接入：
- `DeskQualityPicker`（属性 `deviceId`、`compact`）挂载时订阅事件、登记设备并读取选项，卸载时全部释放；按 `presets` 以下拉框渲染三档加"自定义"（预设名称含分辨率、帧率与码率，分段标签在窄窗口中放不下），分辨率、帧率、编码、HDR 按 `isDisabled` 置灰并用提示显示 `reason`，码率滑块范围与步长取 `bitrate`，`bitrate.isHigh` 时显示"码率明显高于推荐值，可能超出网络带宽"，`adjustments` 逐条展示；`isRelay` 或收到降档事件时除流畅外的档位、自定义与全部详情选项不可选并显示"已切换到中继，画质降为流畅"；收到恢复直连事件后显示"恢复为 {原档位}"按钮；`isVirtualDisplay` 时目标显示"虚拟显示器（防窥）"并展开说明；任何选择变更调用保存，码率在松开滑块后保存；读取失败显示错误消息与重试按钮。
- 设备卡片"更多"菜单（仅在线设备）：显示器对话框列出 `host.displays` 的名称、原生分辨率、最高刷新率、HDR 与主屏，选择调用切换显示器，关闭时释放订阅；画质对话框打开 `DeskQualityPicker`。
- 串流页会话面板：状态栏显示当前档位与选择摘要，画质面板显示当前显示器，显示器面板列出显示器并点击切换，切换失败在面板显示原因，被控端自动切换显示器时提示"被控端显示器已断开，已切换到 <显示器名>"（规则见状态同步表），画质面板嵌入紧凑的 `DeskQualityPicker`。
- 设置页画质区：默认档位只提供流畅、均衡、高清，显示器标签在多于一块时展开，目标设备下嵌入 `DeskQualityPicker`。
- `utils/streamQuality.ts` 只保留展示格式化：`formatResolution`、`formatDisplayDetail`、`formatDisplayName`、`formatSelectionSummary`、`buildDisplayOptions`，以及被控端没有返回显示器列表时界面回退使用的 `DEFAULT_DISPLAY`（主屏 `m1`，只用于展示，不参与画质计算）。
- 串流页与设置页画质区在显示器列表为空时显示 `DEFAULT_DISPLAY`，串流页同步 `prototypeState.qualityMonitorId`；画质事件订阅失败时降级为只读取不接收推送。

### 串流页剪贴板与文件传输
需求来源 `docs/prd.md` 3.8。Go 侧见 `clipboard.md`、`file-transfer.md`，方法名与事件载荷见 `desk-service.md`。

| 状态 | 位置 | 说明 |
| --- | --- | --- |
| 剪贴板 | `deskClipboard`：`isEnabled`、`isSessionActive`、`isSupported`、`lastNotice`、`syncedNonce`、`skippedNonce` | `loadDeskData` 读取一次 `getClipboardState`，之后由 `desk:clipboard-state` 更新；`prototypeState.isClipboardSync` 与 `isEnabled` 同步写入，设置页与串流页读同一个值 |
| 传输批次 | `deskTransferBatches`：`transferId`、`deviceId`、`status`（`running`、`done`、`cancelled`、`failed`、`rejected`）、`message`、`fileCount`、`failedCount` | `desk:transfer-started` 建批次，新批次排在最前；最多保留 20 个批次，超出时先删最旧的已结束批次，进行中的不删 |
| 传输文件行 | `deskData.transfers`：`transferId`、`fileId`、`name`、`relativePath`、`sizeBytes`、`sentBytes`、`percent`、`bytesPerSecond`、`remainingSeconds`、`status`（`queued`、`running`、`done`、`failed`、`cancelled`）、`message` | started 建 `queued` 行；progress 更新字节、百分比（`done` 为 100）、速度、剩余时间（-1 表示无法估算）与状态，找不到行时忽略；finished 汇总整批结果，仍是 `queued` 或 `running` 的行按整批结果收尾（`cancelled` 为已取消，其余为失败，message 取整批文案） |
| 结束提示 | `deskTransferNotice`：`nonce`、`status`、`message`、`fileCount`、`failedCount` | 每次 `desk:transfer-finished` 加 1，串流页据此提示：`done` 为 `toast.success('已发送 N 个文件')`，`cancelled` 为 `toast.info(原因)`，其余为 `toast.error(原因)` |

界面行为：
| 位置 | 行为 |
| --- | --- |
| 串流页剪贴板图标 | 删除 5 秒一次的模拟闪烁；收到 `desk:clipboard-synced` 闪烁 900 毫秒；收到 `desk:clipboard-skipped` 提示 `剪贴板内容过大，未同步`；提示文案保持 `剪贴板同步中` 与 `剪贴板同步已关闭`；图标旁有同步开关（`data-testid="stream-clipboard-switch"`，`aria-label` 为 `剪贴板同步`），切换调用 `setClipboardSyncEnabled`，与设置页共用 `prototypeState.isClipboardSync`，成功 `toast.success('已开启剪贴板同步')` 或 `toast.info('已关闭剪贴板同步')`，失败回滚并 `toast.error('设置失败：<原因>')`，当前系统不支持时开关禁用 |
| 文件传输面板拖放区 | 带 `data-file-drop-target` 属性，提示 `拖到这里发送到对方的 下载/DeskLink 文件夹`；浏览器上传与"模拟收到文件"已删除 |
| 发送文件、发送文件夹 | 调用 `pickFilesToSend(false|true)`，用户取消（空数组）不发送，否则 `sendFiles(当前设备, 路径)`；失败 `toast.error('发送失败：<原因>')`；已有批次进行中或选择对话框打开时两个按钮禁用 |
| 传输列表 | 按批次分组，批次头显示状态、文件数与"取消"按钮（仅进行中，调用 `cancelTransfer`，失败 `toast.error('取消失败：<原因>')`）；文件行显示名称、大小、百分比、进度条与状态，进行中再显示速度与剩余时间，失败与取消显示后台 message；批次有 message（含 `rejected`）时显示在批次头下；一批最多显示 50 个文件，超过时按进行中、失败或取消、排队、已完成的优先级挑选并按批内原始顺序渲染，其余显示"另有 N 个文件未显示"（详见 `file-transfer.md` 前端显示上限） |
| 中继提示 | `prototypeState.streamLinkMode` 为 `relay` 时显示 `当前为中继连接，传输速度可能较慢` |
| 设置页剪贴板与文件 | 开关描述 `串流时双向同步复制的文字与 PNG 图片`，切换调用 `setClipboardSyncEnabled`，成功 `toast.success` 或 `toast.info`，失败回滚并 `toast.error`；当前系统不支持时开关禁用；"同时同步图片"行已删除（PRD 没有该开关，图片上限 16 MB）；"收到的文件保存到"显示 `getReceiveDirectory`，未设置显示 `尚未设置`，"更改"调用 `pickReceiveDirectory` 后重新读取并刷新，读取失败时显示选择结果；`收到文件后打开所在文件夹` 保持原型状态 |

格式化函数在 `src/utils/transfer.ts`：`formatBytes`（小于 1 KB 显示整数字节，其余保留一位小数，0 与非法值为 `0 B`）、`formatSpeed`（0 或未知为 `--`）、`formatRemainingTime`（负数为 `--`，其余为 `N 秒`、`M 分 S 秒`、`H 小时 M 分`）、`calculatePercent`。

浏览器开发模式的模拟：发送路径名为 `项目资料` 的文件夹展开为 3 个文件，含 `mock-too-many` 的路径超过 1000 个而报错，含 `mock-disk-full` 的路径以 `local-N` 批次推送 `rejected`；传输按 8 MB 每秒、250 毫秒一次推进，可取消，会话结束时以 `会话已结束，传输中断` 中断；会话期间每 5 秒推送一次剪贴板同步，每第三次推送超限未同步。

### 访问边界
`.import-boundaries` 约束下列规则，由 `make lint` 检查：
- `services/modules/mock` 只能被 `src/services/index.ts` 与 `tests/` 引用
- `services/modules/wails` 只能被 `src/services/index.ts` 与 `tests/` 引用
- `services/modules/quality` 只能被 `src/services/index.ts` 与 `tests/` 引用
- `services/modules/local` 只能被 `src/services/index.ts` 与 `tests/` 引用
- `services/modules/settings` 只能被 `src/services/index.ts` 与 `tests/` 引用
- `store/modules/settings` 与 `store/modules/permissionGuide` 只能被 `src/store/index.ts` 与 `tests/` 引用，页面一律从 `@/store` 引用
- `@/services` 只能被 `src/store/modules/desk.ts`、`src/store/modules/quality.ts`、`src/store/modules/settings.ts`、`src/store/modules/setup.ts`、`src/store/modules/update.ts`、`src/services/` 与 `tests/` 引用
- `@wailsio/runtime` 只能被 `services/modules/installer`、`services/modules/desk`、`services/modules/wails`、`services/modules/update`、`services/modules/quality`、`services/modules/settings` 与 `tests/` 引用

## 首次启动引导与账号登录
### 功能描述
引导页与设置页网络分区的登录、退出登录、权限与被控开关只经 `@/store` 的动作与状态，不再有模拟计时。需求来源：`docs/prd.md` 3.2、3.3 登录小节。

### 引导流程
| 步骤 | 行为 |
| --- | --- |
| 登录 | 主按钮"登录 Tailscale"调用 `startLogin`，之后显示"请在浏览器中完成登录"与"重新打开登录页"（`reopenLoginPage`）；`deskStatus.nodeState` 变为 `running` 自动进入下一步；`deskStatus.loginError` 或异常消息显示在错误区，点"重试"再次登录；`needs-machine-auth` 显示"等待 tailnet 管理员批准本设备"；`isServiceAvailable` 为 false 时登录按钮置灰并显示 `serviceMessage`；次要入口"不登录，用设备 ID 连接"先调用 `cancelLoginWait` 清除本次等待与错误再跳转 `/connect-code`，之后重新进入引导页登录步骤显示可点击的"登录 Tailscale"，不退出账号，旧浏览器随后完成登录时仍按 `running` 同步 |
| 欢迎、部署、系统权限 | 步骤顺序与权限真实检测见下文"部署与权限数据源"的引导流程；权限由 `setup.Service` 检测，打开系统设置经 setup store 的 `openPermissionSettings(kind)`，失败写入 `setupState.permissionError` 并在权限页显示，不再显示"无法自动检测" |
| 允许被控 | 开关调用 `requestRemoteControlAllowed`（`store/modules/permissionGuide.ts`）；macOS 缺屏幕录制或辅助功能权限时不调用后台，开关保持关闭并打开 Shell 挂载的权限引导；Windows 或权限齐全时调用 `setRemoteControlAllowed`，失败时 toast 提示，开关由 store 回滚，详见下文"被控权限引导" |
| 完成 | 点"进入设备列表"跳转 `/devices` |

### 引导完成标记与路由守卫
- 本地存储键 `desklink.onboarding.completed`（常量 `ONBOARDING_COMPLETED_KEY`，由 `router/index.ts` 导出）由引导页写入，写入时机：点"进入设备列表"、"不登录，用设备 ID 连接"；权限页的"暂不授权"只进入登录步骤，不写入
- `router.beforeEach` 对 `/` 与 `/devices`：无完成标记且 `deskStatus.nodeState` 不是 `running` 时重定向到 `/onboarding`；`/installer`、`/uninstaller` 及其他路由不受影响
- 本地存储不可用（读取抛出异常）时视为已完成，避免进入设备列表后被循环跳回引导页

### 设置页账号
| 状态 | 显示 |
| --- | --- |
| `nodeState` 为 `running` | `deskData.account.email`、`tailnetName` 与本机 tailnet IP；"退出登录"二次确认文案为"退出后同账号设备将无法免码连接本机，正在进行的会话会断开"，确认后调用 `logout`，失败时 toast 提示并保留确认框 |
| 其他 | "未登录"；"登录 Tailscale"调用 `startLogin` 并提示"请在浏览器中完成登录"，登录失败时 toast 提示原因，后台服务不可用时置灰 |

用例见 `test_cases/desktop/unit/onboarding_login_test_cases.md`。

## 部署与权限数据源
### 功能描述
macOS 需要先部署两个后台服务（DeskLink 服务、DeskLink Sunshine）并授予屏幕录制与辅助功能权限。前端通过 `DeskSetupSource`（`src/types/modules/setup.ts`）读写，后端接口与绑定名以 `docs/modules/desktop/setup.md` 为准。

### 数据源选择
`src/services/index.ts` 导出 `deskSetupSource`，每次调用时重新检测环境：存在 `window._wails`、`window.webkit.messageHandlers.external`（macOS/Linux WebView）或 `window.chrome.webview`（Windows）任一项即运行在 Wails 中，用 `services/modules/wails.ts`，否则用 `services/modules/mock.ts` 的 `mockDeskSetupSource`。不在模块加载时一次性判断，因为 macOS 的 `window._wails` 在页面加载完成后才注入。`deskDataSource` 的选择逻辑独立，见"界面数据源"一节。更新数据源 `updateDataSource` 同样按环境选择 Wails 实现或模拟实现，见 [update.md](update.md)。

| 方法 | Wails 绑定（前缀 `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.`） | 返回 |
| --- | --- | --- |
| `getDeployStatus()` | `GetDeployStatus` | `DeployStatusRespVO` |
| `deploy()` | `Deploy` | `DeployStatusRespVO`，取消授权时拒绝并携带"已取消管理员授权" |
| `getPermissionStatus()` | `GetPermissionStatus` | `PermissionStatusRespVO` |
| `openPermissionSettings(request)` | `OpenPermissionSettings` | 无，`request.kind` 为 `screen-recording` 或 `accessibility` |
| `acknowledgeReauth()` | `AcknowledgeReauth` | 无（Go 侧只返回 error，Wails 响应体为空），store 在确认成功后调用 `refreshPermissionStatus` 重新检测 |

- `wails.ts` 在每次调用时才动态加载 `@wailsio/runtime`：该包导入时会执行 `window._wails = window._wails || {}`，静态导入会让浏览器预览也被误判为 Wails 环境。
- `mockDeskSetupSource` 默认是 `unsupported` 且两项权限 `not-required`，浏览器预览不出现部署与权限界面。`createMockDeskSetupSource(options)` 可模拟 not-deployed -> ready、权限 missing -> granted、取消授权与重新授权。
- `.import-boundaries` 限制 `services/modules/wails` 只能被 `services/index.ts` 与 `tests/` 引用；`@/services` 另允许 `store/modules/setup.ts` 引用。

### 界面状态
`store/modules/setup.ts` 导出响应式 `setupState` 与计算属性 `isHostReady`。

| 名称 | 说明 |
| --- | --- |
| `deployStatus`、`permissionStatus` | 最近一次查询结果，初始为 unsupported 与 not-required |
| `isDeploying`、`deployError` | 部署进行中与失败文案（取消授权时为"已取消管理员授权"） |
| `permissionError` | 权限检测或打开系统设置失败的文案 |
| `isServiceUpdateOpen`、`isReauthOpen` | 两个启动弹窗是否打开 |
| `isHostReady` | 屏幕录制与辅助功能都是 granted 或 not-required |

动作：`loadDeployStatus`、`runDeploy`（进行中重复调用被忽略）、`refreshPermissionStatus`、`openPermissionSettings(kind)`、`acknowledgeReauth`（成功后重新检测权限，失败时保留状态并记录 `permissionError`）。动作内部捕获错误并写入 `deployError` 或 `permissionError`，不向页面抛出。

### 引导流程
```ascii
欢迎 --> 部署(仅 macOS) --> 系统权限 --> 登录 --> 允许被控 --> 完成
            |                  |
            | 继续=runDeploy    | 去授权=openPermissionSettings
            | ready 后自动前进  | 窗口 focus / visibilitychange / 每 2 秒 刷新
```

- 部署页："继续"触发 `runDeploy`，进行中按钮显示加载；取消授权显示"已取消管理员授权，点继续重试"；其他失败显示"部署失败：原因"；`bundle-not-installed` 显示后端 message 并禁用继续；状态已是 ready 时继续直接前进，不再弹授权框。
- 权限页：每项显示已授权或未授权，缺权限时显示要勾选的条目 `settingsEntryName`；进入页面时检测一次，之后每 `PERMISSION_POLL_MS`（2000 毫秒）检测一次，离开页面清除计时器；窗口 focus 与 `visibilitychange`（可见时）在引导页存在期间都会检测；两项通过显示"可以被远程控制了"，否则按钮为"暂不授权"，可跳过。
- 本机卡片：`isHostReady` 为 false 时显示"缺少权限，不能被控制"，该标签是原生按钮，点击打开权限引导，见下文"被控权限引导"。
- 逐项权限列表（状态标签、"去授权"按钮、"在系统设置的列表中勾选 <settingsEntryName>"提示）抽为全局组件 `DeskPermissionList`，引导页与权限引导弹窗共用，在 `main.ts` 注册。

### 启动检查
在 `views/Shell/index.vue` 挂载时执行（Shell 是应用根视图，不放进路由守卫，避免阻塞首屏）：

1. 并行调用 `loadDeployStatus` 与 `refreshPermissionStatus`，不串行等待，两个调用都是本机进程内调用，远小于验收要求的 10 秒。
2. `unsupported`：结束，不显示任何部署与权限界面。
3. `not-deployed` 或 `bundle-not-installed`：当前不在引导页时 `router.replace` 到 `/onboarding?step=deploy`；`bundle-not-installed` 时部署页显示后端文案（请先把 DeskLink 拖进应用程序再打开）并禁用继续。
4. `outdated` 或 `stopped`：打开 `ServiceUpdateDialog`"后台服务需要更新"，"立即更新"触发 `runDeploy`（一次授权完成替换），成功后关闭。`setupState.isDeploying` 期间"立即更新"显示加载，"稍后"禁用，隐藏关闭按钮且点遮罩不关闭，`data-testid="service-update-progress"` 显示"正在更新后台服务，请在系统授权框中输入本机密码"；引导页"部署后台服务"一步同样禁用"上一步"并显示 `deploy-progress`"正在部署后台服务，请在系统授权框中输入本机密码"。macOS 卸载没有界面入口（删除应用后由后台服务清理），不需要加载状态。
5. `isReauthRequired` 为 true：打开 `ReauthDialog`"更新后需要重新授权"，文案写明先移除旧的 DeskLink 条目再重新添加并勾选；"去授权"打开屏幕录制设置，"稍后"调用 `acknowledgeReauth` 并关闭；弹窗打开期间窗口重新获得焦点会重新检测，授权恢复后自动关闭。
6. 查询失败不阻塞界面，错误写入 `deployError` 或 `permissionError`。

## 被控权限引导
### 功能描述
权限缺失时打开被控开关，原先会直接调用后台并提示"已允许本机被远程控制"，开关看似打开而实际无法被控。现在设备页本机卡片、设置页被控设置、首次启动引导页的"允许本机被远程控制？"步骤的开关都改为调用 `requestRemoteControlAllowed(isAllowed)`（`store/modules/permissionGuide.ts`），缺权限时不调用后台、开关保持关闭并弹出权限引导；引导页在 Shell 的 `bare` 布局下渲染，复用 Shell 挂载的 `PermissionGuideDialog`，不再单独挂载。需求来源：`docs/prd.md` 3.2 与负责人 2026-12-08 实测反馈，用例见 `test_cases/desktop/regression/permission_guide_test_cases.md`。

### 状态
| 字段 | 含义 |
| --- | --- |
| `permissionGuideState.isOpen` | 权限引导弹窗是否打开 |
| `permissionGuideState.pendingAllow` | 引导由打开开关触发，授权完成后需要自动允许被控 |
| `permissionGuideState.resetNonce` | 因缺权限没有改变开关值时加 1，开关组件以它为 key 重新挂载，回到与状态一致的关闭外观 |

### 流程
```ascii
开关 --> requestRemoteControlAllowed(isAllowed)
          |
          +-- 关闭 --> setRemoteControlAllowed(false)
          |
          +-- 打开 --> refreshPermissionStatus
                        |
                        +-- isHostReady(含 Windows 不需要) --> setRemoteControlAllowed(true) + "已允许本机被远程控制"
                        |
                        +-- 缺权限 --> 不调用后台，pendingAllow=true，打开引导
                                        |
                                        | 每 PERMISSION_POLL_MS 轮询 + 窗口 focus / 页面回到前台立即检测
                                        v
                                    两项通过 --> "可以被远程控制了"，pendingAllow 时 setRemoteControlAllowed(true)，关闭引导
                                    "暂不授权" / 关闭按钮 / Esc --> 关闭引导，开关保持关闭，不提示已允许
```
- `openPermissionGuide()` 只打开引导（本机卡片标签调用），不记录 `pendingAllow`，打开时立即检测一次，授权完成后只提示"可以被远程控制了"，不改开关。
- 轮询与焦点监听由 store 在引导打开时登记、关闭时取消，不依赖弹窗组件是否挂载；上一次检测未返回时不叠加新的检测。
- 修改开关失败时提示 `设置失败：<原因>`，开关由 `setRemoteControlAllowed` 回滚。
- `PermissionGuideDialog` 挂在 Shell，`banner` 布局不渲染。

## 连接记录页
### 功能描述
`/records` 展示本机的连接申请记录，来源 `LocalService.ListConnectionRecords`，经 `services/modules/local.ts` 的 `localConnectionRecordDataSource` 调用，枚举字符串转为界面类型 `ConnectionRecordRespVO`。需求来源：`docs/prd.md` 3.7、3.14。

### ConnectionRecordRespVO
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `recordId` | string | 记录编号 |
| `startedAt` | number | 开始时间，Unix 毫秒 |
| `direction` | `control` / `controlled` | 本机控制其他设备 / 被其他设备控制 |
| `peerName` | string | 对端设备名，没有设备名时为 IP |
| `method` | `same-account` / `temporary-code` / `fixed-password` / `unknown` | 认证方式 |
| `linkKind` | `direct` / `relay` / `lan` / `unknown` | 链路 |
| `regionName` | string | 中继区域名，非中继时为空 |
| `durationMs` | number | 会话时长，失败与进行中为 0 |
| `isInProgress` | boolean | 是否进行中 |
| `result` | `success` / `wrong-password` / `rejected` / `timeout` / `peer-unavailable` / `locked` | 结果 |
| `endReason` | `controller-ended` / `host-local-ended` / `network-lost` / `remote-control-disabled` / `none` | 断开原因 |

### 页面规则
- 表格列：时间（本地时间，精确到秒，`YYYY-MM-DD HH:mm:ss`）、方向、对端、方式、链路（直连 / 中继 · 区域 / 局域网）、时长、结果、断开原因。
- 时长：结果不是成功时为空，进行中显示"进行中"，其余按"X 小时 Y 分"、"X 分 Y 秒"、"X 秒"显示。
- 筛选：方向（全部、控制其他设备、被其他设备控制）与结果（全部与六种结果）经接口筛选，选择全部时请求不带对应字段；较早发出的请求晚返回时丢弃。
- 清空：点"清空记录"弹出确认框，确认后调用 `ClearConnectionRecords`，成功后列表变空并提示"已清空连接记录"，失败提示错误原文并保留列表；列表为空时按钮禁用。
- 空列表与读取失败用 `DeskStatePane` 的空状态与错误状态。
- 设备 ID 连接页的"最近连接"读取 `direction=control`、`result=success` 的记录，只列出对端为 9 位设备 ID 的记录并去重，点击填入设备 ID。

## 设置页数据接入
### 设置服务
设置经 `services/modules/settings.ts` 调用 `SettingsService`（服务名 `github.com/CharlesHYF/desk-link/apps/desktop/internal/settings.SettingsService`，契约见 `settings.md`）：`GetSettings`、`SaveSettings(request)`、`ChooseFileReceiveDir`。类型 `SettingsRespVO`、`SettingsSaveReqVO` 字段为 `isLaunchAtLogin`、`isCloseToTray`、`language`（只有 `zh-CN`）、`fileReceiveDir`。浏览器开发模式由 `mockSettingsDataSource` 提供。

`store/modules/settings.ts`：
| 动作 | 行为 |
| --- | --- |
| `loadSettings` | 读取并写入 `settingsState.settings`，失败记录 `errorMessage` |
| `saveSettings(changes)` | 与当前值合并为全量请求，先写入界面，失败时回滚界面值并 `toast.error(错误原文)`，返回是否成功 |
| `chooseFileReceiveDir` | 打开目录选择框，所选目录非空时保存为 `fileReceiveDir`；用户取消不保存也不提示，失败 `toast.error(错误原文)` |

### 分区内容
| 分区 | 内容 |
| --- | --- |
| 通用 | 开机时打开 DeskLink 窗口（默认关）；关闭窗口时（最小化到菜单栏或托盘 / 退出，标签随系统）；本机设备名（只读，来自本机状态 `hostname`）；外观（沿用主题逻辑）；语言（只有简体中文）。"启动时最小化到菜单栏"与 English 选项已作废并删除 |
| 被控 | 允许被远程控制（走权限引导）；固定密码设置与清除；临时码连接需本机确认；文件接收目录（显示路径与"更改"）；允许局域网验证码连接（`SetLANConnectAllowed`，失败回滚）；防窥模式（`SetPrivacyModeEnabled`，默认关闭，失败回滚，见 docs/modules/host-service/privacy-mode.md）。原有"同账号设备连接时"单选（无后台实现）与连接记录卡片已移出，连接记录见 `/records` |
| 诊断 | 内容固定，没有勾选项；说明"导出的压缩包只保存在本机，不会自动上传"；导出中显示不确定进度，成功显示返回的 `filePath` 并 `toast.success`，用户取消不提示，失败 `toast.error(错误原文)` |

## 临时码连接确认

主窗口先订阅 `desk:connect-requests`，再通过 `GetConnectRequests` 读取启动时已有的待确认请求。窗口获得焦点或恢复可见时补读，旧序号的事件和查询结果不会覆盖新状态。断线时清除旧确认框，重连后用后台补推恢复有效请求。连接码状态变化时刷新本机卡片。

确认框显示来源和剩余时间。点击允许或拒绝只提交一次。请求过期后自动关闭，超时结果由后台服务处理。主窗口还原、焦点受限时的任务栏提示和退出保护见 `presence.md`。

## 被控提示条页面
`/control-banner` 由被控提示窗口加载（窗口由 Go 侧创建）。Shell 识别 `layout: "banner"` 后只渲染页面内容，不渲染导航、被控横幅、更新按钮与全部对话框，不执行启动检查与确认请求订阅，仍同步本机状态。页面内容"正在被 <控制端名称> 远程控制 · 断开"，控制端名称来自 `deskStatus.activeClientName`，页面挂载时经 `startActiveSessionWatch` 订阅 `desk:active-session` 并在卸载时取消；整条使用 `--wails-draggable: drag`，断开按钮为 `no-drag`，点"断开"调用 `endActiveSession`，失败 `toast.error(错误原文)`。

## 安装器与卸载器数据源
### 功能描述
安装向导与卸载向导经 `@/store` 的动作函数调用 `InstallerDataSource`（`src/types/modules/desk.ts`），入口 `src/services/index.ts` 的 `installerDataSource` 按环境选择实现：
- Wails 窗口内使用 `services/modules/installer.ts`：原生层在页面导航完成后才注入 `window._wails.environment`，晚于页面脚本，因此 `services/index.ts` 在每次调用与订阅时才选择数据源；environment 已注入则用真实服务，页面由 Wails 原生窗口承载（存在 `chrome.webview` 或 `webkit.messageHandlers.external`）但尚未注入时等待 `wails:runtime-config-ready` 事件，其余情况使用模拟实现。真实服务用 `@wailsio/runtime` 的 `Call.ByName` 调用 `InstallerService`，用 `Events.On` 订阅事件，不生成绑定代码
- 浏览器开发模式（`make frontend-dev`）使用 `services/modules/mock.ts` 的 `mockInstallerDataSource`，按定时器模拟进度；目录含 fail 时模拟注册服务失败，盘符 Z: 模拟空间不足

服务方法、事件名与载荷见 `docs/modules/installer/overview.md` 的 InstallerService 一节。`@wailsio/runtime` 版本与 Wails v3.1.0 一致（3.1.0）。

### 安装向导
| 步骤 | 内容 |
| --- | --- |
| 欢迎与许可 | GPL-3.0 全文（`GetLicenseText("product")`）、所含组件及各自许可，勾选同意后才能下一步 |
| 安装位置 | 默认 `C:\Program Files\DeskLink`，可手输或点浏览；显示所需与可用空间，空间不足或目录无效时禁止下一步；创建桌面快捷方式默认勾选；覆盖安装时路径只读并显示旧版本 |
| 安装进度 | 标题全新安装为"正在安装"、覆盖安装为"正在覆盖安装"；按 `installer:progress` 显示步骤状态；执行期间主按钮禁用并显示"安装中…"，`data-testid="progress-caption"` 显示旋转图标与当前步骤文案：有 `running` 步骤时为"正在"加该步骤标题，尚无进度时为"正在准备安装…"；失败时去掉当前步骤文案，显示原因与诊断日志路径，可重试或退出 |
| 完成 | 立即启动 DeskLink 默认勾选，点完成调用 `LaunchDesktop`（普通权限）后退出；启动失败时显示原因并停留 |

### 卸载向导
| 步骤 | 内容 |
| --- | --- |
| 确认 | "保留我的数据（设置、连接记录、配对信息）"默认不勾选；有活动会话时显示"有一个远程会话正在进行，卸载会立即断开它"，勾选确认后才能卸载 |
| 卸载 | 按 `uninstaller:progress` 显示步骤状态；主按钮禁用并显示"卸载中…"；`progress-caption` 显示旋转图标与当前步骤文案，规则同安装向导，尚无进度时为"正在准备卸载…"；收到结束事件后进入完成页 |
| 完成 | 列出残留项的项目、原因与手动处理方法，需要重启时提示，保留数据时列出数据目录；前置校验失败时显示原因与日志路径 |

### 访问边界
访问边界规则见"界面数据源"一节，页面只经 `@/store` 取数据与调用动作。

## 品牌与设计令牌
- 主色品牌蓝 `#0168EF`，悬停与按下色见 `src/style/modules/tokens.css`，页面不写颜色值
- 间距令牌 `--desk-space-1` 到 `--desk-space-8`（4px 递增），动画时长 `--desk-d-fast` 150ms、`--desk-d` 220ms、`--desk-d-slow` 320ms，均在 `src/style/modules/desk-app.css`
- 品牌矢量稿与图标由 `tools/brand/build_brand.py` 生成，见 `tools/brand/README.md`
- 组件库相对 ch-template 的改动记录在 `docs/ch-ui-changes.md`

## 构建
| 命令 | 作用 |
| --- | --- |
| `make frontend-dev` | 浏览器中启动前端开发服务，使用模拟数据 |
| `make build-desktop` | 构建前端后编译 `bin/desklink` |
| `make run-desktop` | 构建并启动桌面应用 |

Go 入口用 `go:embed` 内嵌 `frontend/dist`，编译前必须先执行 `npm run build`。

日志位置：桌面应用经 `logging.OpenLogger` 同时写 stderr 与用户日志目录下的轮转文件 `desklink.log`，macOS 为 `~/Library/Logs/DeskLink`，Windows 为 `%LOCALAPPDATA%\DeskLink\logs`，单文件 5 MiB、保留 3 个备份；打开失败时降级为只写 stderr。详见 `docs/modules/core/logging.md`。

## Moonlight 管理与连接流程
Go 侧在用户会话里启动 Moonlight，调用本机 desk-link 服务的 `ConnectionService` 完成连接，详见 `moonlight.md`。界面已经由 DeskService 调用 `connector` 接入（见 `desk-service.md` 的连接时序），无界面的 `desklink-connect` 命令仍可用于真机实测。

## 后续任务
- `prototypeState` 改为按业务拆分的界面状态，去掉原型阶段的 `viewState` 等模拟字段
- 清理原型阶段不再使用的 `TaskProgress` 组件与 `installTasks`、`uninstallTasks` 数据
- 逐项消除"已知缺口"一节列出的模拟字段与后台接口缺口
- 用 wails3 CLI 生成 `build/` 打包配置，产出 macOS DMG 与 Windows 安装包

## 测试
单元测试在 `apps/desktop/frontend/tests/`，用例清单见 `test_cases/desktop/unit/frontend_test_cases.md`。

## 剪贴板与文件传输（Go 侧）
`deskservice` 在 `ServiceStartup` 时后台运行剪贴板 Agent（`internal/clipboard`，`main.go` 注入系统剪贴板实现，当前系统不支持时不启动），文件发送由 `internal/transfer` 完成，两者经 DeskService 的方法与 `desk:clipboard-*`、`desk:transfer-*` 事件暴露给界面，见 `clipboard.md`、`file-transfer.md` 与 `desk-service.md`。主窗口开启 Wails 文件拖放（`EnableFileDrop`），收到 `WindowFilesDropped` 且有活动连接时调用 `HandleFilesDropped` 发送给当前会话设备，没有活动连接时忽略；拖放目标元素需带 `data-file-drop-target` 属性。界面侧已接入：传输面板拖放区带该属性，数据流见"串流页剪贴板与文件传输"一节。

数据流总览如下，Agent 与 Sender 的细节见 `clipboard.md`、`file-transfer.md`，跨进程的完整数据流见 `docs/modules/proto/local-transfer.md`，可编辑的 drawio 图见 `docs/diagrams/clipboard-file.drawio`。
```ascii
+------------------+            +-----------------+               +----------------------+
| Vue 界面         | 方法调用   | DeskService     | 回环 + 令牌   | 本机 desk-link       |
| desk:clipboard-* |<---------->| clipboard.Agent |<------------->| LocalTransferService |
| desk:transfer-*  | 事件推送   | transfer.Sender |               |                      |
+------------------+            +-----------------+               +----------------------+
```
