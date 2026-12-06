# 桌面应用总览（desktop）
> 模块职责：DeskLink 桌面窗口，用 Wails v3 承载 Vue 3 + TypeScript 界面
> 负责人：Claude Opus 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：后续通过 Wails 绑定调用本机 desk-link 服务
> 需求来源：docs/prd.md 1 形态、3.3 至 3.14 的界面部分

## 当前状态
界面从本地 Vue 原型迁移而来，交互逻辑与状态以原型为准，视觉可以重新设计。设备等界面数据来自模拟数据源，没有真实网络请求；`/installer` 与 `/uninstaller` 页面在 Wails 安装器窗口内已接入真实的 InstallerService，浏览器开发模式仍使用模拟实现；原型控制台已移除。

## 目录结构
```text
apps/desktop/
  assets.go               内嵌 frontend/dist，供 Go 入口读取
  cmd/desklink/main.go    Wails 应用入口，创建 1200 x 780 主窗口
  cmd/desklink-connect/   无界面控制端连接命令，用于真机实测
  internal/moonlight/     定位 Moonlight、独立配置目录、pair 与 stream 命令
  internal/connector/     四步连接流程、失败文案与会话结束清理
  internal/update/        自动更新的 Wails 服务、本机会话探测与平台安装器选择，见 update.md
  frontend/
    src/
      assets/             品牌图标、字体与许可文件
      components/         CH UI 组件库（Ch*）与应用组件 DeskStatePane、DeskQualityPicker、DeskBrandLogo
      constants/          选项与导航配置
      router/             路由表（hash 模式）
      services/           数据源入口、模拟实现、Wails 绑定实现与安装器真实适配器（modules/installer.ts）
      store/              界面数据 deskData、界面状态 prototypeState、部署与权限状态 setupState
      style/              组件库样式、设计令牌与 desk-app.css
      types/              类型定义
      utils/              工具函数，含画质规则 streamQuality.ts
      views/              页面
    tests/                Vitest 单元测试
```

## 页面
| 路由 | 页面 | 说明 |
| --- | --- | --- |
| `/onboarding` | 首次启动引导 | macOS：欢迎、部署、系统权限、登录 Tailscale、允许被控、完成；unsupported 时去掉部署步骤，权限页只显示无需授权说明。`?step=deploy` 直接定位到部署步骤 |
| `/devices` | 设备列表 | 本机卡片、同账号设备、连接进度 |
| `/connect-code` | 连接码连接 | 对方 IP 加临时码或固定密码 |
| `/stream/:deviceId` | 串流中 | 会话面板、画质、显示器、防窥、文件传输 |
| `/settings/:section` | 设置 | 通用、网络、被控、画质、防窥、剪贴板与文件、唤醒、更新、诊断、关于 |
| `/installer` | 安装向导 | 四步：欢迎与许可、安装位置、安装进度、完成，由 Windows 安装器窗口加载 |
| `/uninstaller` | 卸载向导 | 三步：确认、卸载、完成，由 Windows 安装器以 `--uninstall` 加载 |

路由用 hash 模式：Wails 资源服务只对根路径回退到 index.html，history 模式下刷新子路由会得到 404。

## 界面数据源
### 功能描述
页面与组件只从 `@/store` 读取数据。`store/modules/desk.ts` 在应用挂载前调用一次数据源，把结果写入响应式对象 `deskData`。数据源接口 `DeskDataSource` 定义在 `src/types/modules/desk.ts`，入口 `src/services/index.ts` 当前指向模拟实现 `src/services/modules/mock.ts`。

### 接口信息
| 项 | 值 |
| --- | --- |
| 接口 | `DeskDataSource.loadSnapshot(): Promise<DeskSnapshot>` |
| 入口 | `deskDataSource`（`src/services/index.ts`） |
| 读取 | `loadDeskData()`（`src/store/modules/desk.ts`），由 `main.ts` 在挂载前调用 |

### 返回
`DeskSnapshot` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| account | DeskAccount | 当前 Tailscale 账号与 tailnet 名称 |
| localMachine | LocalMachine | 本机名称、系统、IP、临时连接码、是否设置固定密码 |
| devices | DeskDevice[] | 同账号设备及其显示器与编码能力 |
| connectionRecords | ConnectionRecord[] | 连接记录 |
| transfers | TransferItem[] | 文件传输列表 |
| incomingFileNames | string[] | 模拟收到的文件名 |
| controller | ControllerCapability | 本机屏幕与解码能力 |
| componentVersions | ComponentVersion[] | 打包组件版本 |
| releaseNotes | string[] | 新版本更新说明 |
| installTasks、uninstallTasks | InstallTask[] | 原型阶段的安装与卸载步骤，安装器页面已改用真实进度事件，不再读取 |

### 业务流程
```text
main.ts
  |
  +-- loadDeskData()                    store/modules/desk.ts
  |     +-- deskDataSource.loadSnapshot()   services/index.ts -> modules/mock.ts
  |     +-- 写入 deskData，同步 prototypeState 的连接码与固定密码状态
  |
  +-- createApp(App).use(ChUI).use(router).mount("#app")
```
读取失败时仍挂载应用，并在控制台记录原因。

### 访问边界
`.import-boundaries` 约束两条规则，由 `make lint` 检查：
- `services/modules/mock` 只能被 `src/services/index.ts` 与 `tests/` 引用
- `@/services` 只能被 `src/store/modules/desk.ts` 与 `tests/` 引用

接入真实接口时只新增一个 `DeskDataSource` 实现并替换 `services/index.ts` 的导出，页面不改。

## 部署与权限数据源
### 功能描述
macOS 需要先部署两个后台服务（DeskLink 服务、DeskLink Sunshine）并授予屏幕录制与辅助功能权限。前端通过 `DeskSetupSource`（`src/types/modules/setup.ts`）读写，后端接口与绑定名以 `docs/modules/desktop/setup.md` 为准。

### 数据源选择
`src/services/index.ts` 导出 `deskSetupSource`，每次调用时重新检测环境：存在 `window._wails`、`window.webkit.messageHandlers.external`（macOS/Linux WebView）或 `window.chrome.webview`（Windows）任一项即运行在 Wails 中，用 `services/modules/wails.ts`，否则用 `services/modules/mock.ts` 的 `mockDeskSetupSource`。不在模块加载时一次性判断，因为 macOS 的 `window._wails` 在页面加载完成后才注入。`deskDataSource` 仍是模拟数据，不受影响。更新数据源 `updateDataSource` 同样按环境选择 Wails 实现或模拟实现，见 [update.md](update.md)。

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
- 本机卡片：`isHostReady` 为 false 时显示"缺少权限，不能被控制"。

### 启动检查
在 `views/Shell/index.vue` 挂载时执行（Shell 是应用根视图，不放进路由守卫，避免阻塞首屏）：

1. 并行调用 `loadDeployStatus` 与 `refreshPermissionStatus`，不串行等待，两个调用都是本机进程内调用，远小于验收要求的 10 秒。
2. `unsupported`：结束，不显示任何部署与权限界面。
3. `not-deployed` 或 `bundle-not-installed`：当前不在引导页时 `router.replace` 到 `/onboarding?step=deploy`；`bundle-not-installed` 时部署页显示后端文案（请先把 DeskLink 拖进应用程序再打开）并禁用继续。
4. `outdated` 或 `stopped`：打开 `ServiceUpdateDialog`"后台服务需要更新"，"立即更新"触发 `runDeploy`（一次授权完成替换），成功后关闭。
5. `isReauthRequired` 为 true：打开 `ReauthDialog`"更新后需要重新授权"，文案写明先移除旧的 DeskLink 条目再重新添加并勾选；"去授权"打开屏幕录制设置，"稍后"调用 `acknowledgeReauth` 并关闭；弹窗打开期间窗口重新获得焦点会重新检测，授权恢复后自动关闭。
6. 查询失败不阻塞界面，错误写入 `deployError` 或 `permissionError`。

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
| 安装进度 | 按 `installer:progress` 显示步骤状态；失败时显示原因与诊断日志路径，可重试或退出 |
| 完成 | 立即启动 DeskLink 默认勾选，点完成调用 `LaunchDesktop`（普通权限）后退出；启动失败时显示原因并停留 |

### 卸载向导
| 步骤 | 内容 |
| --- | --- |
| 确认 | "保留我的数据（设置、连接记录、配对信息）"默认不勾选；有活动会话时显示"有一个远程会话正在进行，卸载会立即断开它"，勾选确认后才能卸载 |
| 卸载 | 按 `uninstaller:progress` 显示步骤状态 |
| 完成 | 列出残留项的项目、原因与手动处理方法，需要重启时提示，保留数据时列出数据目录；前置校验失败时显示原因与日志路径 |

### 访问边界
`.import-boundaries` 增加一条规则：`@wailsio/runtime` 只能被 `services/modules/installer`、`services/modules/wails` 与 `tests/` 引用；页面只经 `@/store` 取数据与调用动作。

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

## Moonlight 管理与连接流程
Go 侧在用户会话里启动 Moonlight，调用本机 desk-link 服务的 `ConnectionService` 完成连接，详见 `moonlight.md`。界面尚未接入，当前通过 `desklink-connect` 命令实测。

## 后续任务
- 界面数据源接入 `internal/connector`，用四步进度与失败文案替换模拟的连接过程
- 用 Wails 原生窗口替换 Shell 中模拟的窗口外框与红绿灯
- `prototypeState` 改为按业务拆分的界面状态，去掉原型阶段的 `viewState` 等模拟字段
- 实现调用本机 desk-link 服务的 `DeskDataSource`（部署与权限数据源已接入 Wails 绑定）
- 清理原型阶段不再使用的 `TaskProgress` 组件与 `installTasks`、`uninstallTasks` 数据
- 用 wails3 CLI 生成 `build/` 打包配置，产出 macOS DMG 与 Windows 安装包

## 测试
单元测试在 `apps/desktop/frontend/tests/`，用例清单见 `test_cases/desktop/unit/frontend_test_cases.md`。
