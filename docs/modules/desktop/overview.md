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
  internal/deskservice/   Wails 服务 DeskService，转交本机服务数据并推送事件，见 desk-service.md
  frontend/
    src/
      assets/             品牌图标、字体与许可文件
      components/         CH UI 组件库（Ch*）与应用组件 DeskStatePane、DeskQualityPicker、DeskBrandLogo
      constants/          选项与导航配置
      router/             路由表（hash 模式）
      services/           数据源入口、模拟实现与安装器真实适配器（modules/installer.ts）
      store/              界面数据 deskData 与界面状态 prototypeState
      style/              组件库样式、设计令牌与 desk-app.css
      types/              类型定义
      utils/              工具函数，含画质规则 streamQuality.ts
      views/              页面
    tests/                Vitest 单元测试
```

## 窗口外观
主窗口与安装器窗口都使用 Wails 的系统原生标题栏，`views/Shell/index.vue` 不再渲染模拟的红绿灯、Windows 标题栏按钮与窗口外圆角、阴影，main、bare、installer 三种布局的界面铺满原生窗口内容区，浏览器开发模式同样不渲染模拟窗口框。窗口标题由 Go 入口设置，不随路由变化。

画质折叠行与中继提示的收起过渡依赖 `.desk-expand` 的 `grid-template-rows` 过渡，收起时内容节点必须保留在 DOM 中，根因与用例见 `test_cases/desktop/regression/quality_collapse_test_cases.md`。

## 页面
| 路由 | 页面 | 说明 |
| --- | --- | --- |
| `/onboarding` | 首次启动引导 | 欢迎、登录 Tailscale、系统权限、允许被控、完成 |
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
`.import-boundaries` 增加一条规则：`@wailsio/runtime` 只能被 `services/modules/installer` 与 `tests/` 引用；页面只经 `@/store` 取数据与调用动作。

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
- `prototypeState` 改为按业务拆分的界面状态，去掉原型阶段的 `viewState` 等模拟字段
- 实现调用本机 desk-link 服务的 `DeskDataSource`
- 清理原型阶段不再使用的 `TaskProgress` 组件与 `installTasks`、`uninstallTasks` 数据
- 用 wails3 CLI 生成 `build/` 打包配置，产出 macOS DMG 与 Windows 安装包

## 测试
单元测试在 `apps/desktop/frontend/tests/`，用例清单见 `test_cases/desktop/unit/frontend_test_cases.md`。
