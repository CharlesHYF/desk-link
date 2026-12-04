# 桌面应用总览（desktop）
> 模块职责：DeskLink 桌面窗口，用 Wails v3 承载 Vue 3 + TypeScript 界面
> 负责人：Claude Opus 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：后续通过 Wails 绑定调用本机 desk-link 服务
> 需求来源：docs/prd.md 1 形态、3.3 至 3.14 的界面部分

## 当前状态
界面从本地 Vue 原型迁移而来，交互逻辑与状态以原型为准，视觉可以重新设计。数据全部来自模拟数据源，没有真实网络请求；原型控制台已移除。

## 目录结构
```text
apps/desktop/
  assets.go               内嵌 frontend/dist，供 Go 入口读取
  cmd/desklink/main.go    Wails 应用入口，创建 1200 x 780 主窗口
  cmd/desklink-connect/   无界面控制端连接命令，用于真机实测
  internal/moonlight/     定位 Moonlight、独立配置目录、pair 与 stream 命令
  internal/connector/     四步连接流程、失败文案与会话结束清理
  frontend/
    src/
      assets/             品牌图标、字体与许可文件
      components/         CH UI 组件库（Ch*）与应用组件 DeskStatePane、DeskQualityPicker、DeskBrandLogo
      constants/          选项与导航配置
      router/             路由表（hash 模式）
      services/           界面数据源入口与模拟实现
      store/              界面数据 deskData 与界面状态 prototypeState
      style/              组件库样式、设计令牌与 desk-app.css
      types/              类型定义
      utils/              工具函数，含画质规则 streamQuality.ts
      views/              页面
    tests/                Vitest 单元测试
```

## 页面
| 路由 | 页面 | 说明 |
| --- | --- | --- |
| `/onboarding` | 首次启动引导 | 欢迎、登录 Tailscale、系统权限、允许被控、完成 |
| `/devices` | 设备列表 | 本机卡片、同账号设备、连接进度 |
| `/connect-code` | 连接码连接 | 对方 IP 加临时码或固定密码 |
| `/stream/:deviceId` | 串流中 | 会话面板、画质、显示器、防窥、文件传输 |
| `/settings/:section` | 设置 | 通用、网络、被控、画质、防窥、剪贴板与文件、唤醒、更新、诊断、关于 |
| `/installer`、`/uninstaller` | 安装器与卸载器界面 | Windows 安装器后续复用这两个页面 |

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
| installTasks、uninstallTasks | InstallTask[] | 安装与卸载步骤 |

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
- 实现调用本机 desk-link 服务的 `DeskDataSource`
- 用 wails3 CLI 生成 `build/` 打包配置，产出 macOS DMG 与 Windows 安装包

## 测试
单元测试在 `apps/desktop/frontend/tests/`，用例清单见 `test_cases/desktop/unit/frontend_test_cases.md`。
