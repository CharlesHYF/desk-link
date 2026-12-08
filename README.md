<h1 align="center">DeskLink</h1>
<p align="center">一个安装包、零配置的 macOS 与 Windows 低延迟远程桌面</p>

<div align="center">

![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8) ![Wails](https://img.shields.io/badge/Wails-v3.1.0-red) ![Vue](https://img.shields.io/badge/Vue-3-42b883) ![CI](https://github.com/CharlesHYF/desk-link/actions/workflows/verify.yml/badge.svg) ![License](https://img.shields.io/badge/license-GPL--3.0-blue) ![Version](https://img.shields.io/badge/version-0.1.0-blue)

</div>

## 简介
DeskLink 把 Tailscale（内嵌 tsnet）、Sunshine 与 Moonlight 打包成一个桌面应用：两台电脑各装一次、登录同一个 Tailscale 账号，就能在设备列表里一键远程控制另一台，不需要配 IP、开端口或输 PIN。没有登录时也可以用 IP 加临时连接码连接局域网内的电脑。

当前状态：1.0 开发中，桌面应用窗口内的账号、设备列表、登录与连接已接入本机服务，连接记录等其余界面数据仍为模拟数据，剪贴板同步与文件传输已接入真实数据，浏览器预览模式全部使用模拟数据。

## 特性
- 同账号设备自动出现，免 IP、免 PIN 一键连接，直连或中继自动选择
- 画质按两端显示器与编码能力现算，三档预设加自定义
- 与用户自己的 Sunshine、Tailscale、Moonlight 共存，端口冲突时自动换端口
- 剪贴板、文件传输
- 没有自己的账号体系，没有遥测，诊断包只导出到本地
- 每 24 小时检查 GitHub Releases，更新包经 SHA-256 校验，DeskLink 与内置的 Sunshine、Moonlight 一起升级，串流中推迟到会话结束后安装

## 架构
| 组件 | 位置 | 职责 |
| --- | --- | --- |
| 桌面应用 | `apps/desktop` | Wails v3 窗口，界面为 Vue 3 + TypeScript |
| desk-link 服务 | `apps/host-service` | 后台常驻服务：内嵌 tsnet、ConnectRPC 接口、端口转发、自动配对 |
| Windows 安装器 | `apps/installer` | Go + Wails 写的安装与卸载程序 |
| 共享库 | `packages/core` | 各应用共用的 Go 代码，如弹性端口、Sunshine 实例管理 |
| 接口定义 | `packages/proto` | DeskLink 之间与手机端将来使用的 Protobuf 与 ConnectRPC 接口 |
| Sunshine | 上游 LizardByte v2026.914.233613，分支后续接入 | 被控端抓屏、编码、注入键鼠，macOS 内置完整 Sunshine.app，Windows 内置 lite 压缩包 |
| Moonlight | 上游 moonlight-qt v6.2.0 | 控制端解码与显示，macOS 内置 Moonlight.app，Windows 内置便携包 |

同账号设备的自动配对与串流路径如下，对应 [docs/prd.md](docs/prd.md) 3.4，可编辑源文件为 [docs/diagrams/auto-pair.drawio](docs/diagrams/auto-pair.drawio)：

![同账号自动配对与串流路径](docs/diagrams/auto-pair.png)

桌面界面经 Wails 绑定 DeskService 调用本机 desk-link 服务，服务状态与连接进度以 `desk:*` 事件推送回界面，数据流如下，可编辑源文件为 [docs/diagrams/desktop-wiring.drawio](docs/diagrams/desktop-wiring.drawio)，方法与事件见 [docs/modules/desktop/desk-service.md](docs/modules/desktop/desk-service.md)：

![桌面界面接入本机服务的数据流](docs/diagrams/desktop-wiring.png)

剪贴板同步与文件传输从控制端桌面端出发，经控制端 desk-link、tailnet 到被控端 desk-link 与桌面端，可编辑源文件为 [docs/diagrams/clipboard-file.drawio](docs/diagrams/clipboard-file.drawio)，模块文档见 [docs/modules/proto/local-transfer.md](docs/modules/proto/local-transfer.md)：

![剪贴板同步与文件传输的数据流](docs/diagrams/clipboard-file.png)

被控端上报显示器与编码能力，控制端据此计算画质可选项、在中继时降为流畅档，并生成 Moonlight 启动参数，流程如下，可编辑源文件为 [docs/diagrams/stream-quality.drawio](docs/diagrams/stream-quality.drawio)，模块说明见 [docs/modules/desktop/quality.md](docs/modules/desktop/quality.md) 与 [docs/modules/host-service/hostinfo.md](docs/modules/host-service/hostinfo.md)：

![被控端能力上报到控制端画质选择与 Moonlight 启动](docs/diagrams/stream-quality.png)

被控端安全包含被控开关关闭、会话期间的正在被控提示条与本地断开、连接记录写入三条流程，可编辑源文件为 [docs/diagrams/host-security.drawio](docs/diagrams/host-security.drawio)，模块说明见 [docs/modules/desktop/presence.md](docs/modules/desktop/presence.md)、[docs/modules/desktop/settings.md](docs/modules/desktop/settings.md)、[docs/modules/host-service/records.md](docs/modules/host-service/records.md) 与 [docs/modules/host-service/diagnostics.md](docs/modules/host-service/diagnostics.md)：

![被控端安全：开关关闭、提示条与本地断开、连接记录](docs/diagrams/host-security.png)

Sunshine 分支不放在本仓库：它是 C++ 项目，构建链与发布节奏和 DeskLink 不同，后续以独立仓库维护，再以子模块或构建产物的方式接入。Moonlight 同样不内置源码，打包时使用固定版本的上游发布物。

当前固定的第三方版本：Sunshine 上游 LizardByte v2026.914.233613（macOS `Sunshine-macOS-arm64.dmg`，Windows `Sunshine-Windows-AMD64-lite.zip`），Moonlight moonlight-qt v6.2.0，依据见 [docs/notes.md](docs/notes.md) 末尾。

`desk-link-sunshine` 服务注册为手动启动：desk-link 选好端口、写好 `sunshine.conf`、以 Sunshine 可执行文件所在目录为工作目录执行 `--creds` 并核验凭据文件后启动它，退出或关闭被控时停止它。Windows 由 `sunshine\tools\sunshinesvc.exe` 以 `sunshine\` 为工作目录在用户会话启动无参数的 `Sunshine.exe`，它读取 `sunshine\config\sunshine.conf`，conf 内的状态、凭据、证书与日志仍指向 `ProgramData\DeskLink\sunshine`。两个平台的启停流程如下，可编辑源文件为 [docs/diagrams/sunshine-service-model.drawio](docs/diagrams/sunshine-service-model.drawio)，取舍见 [docs/decisions.md](docs/decisions.md) 第 29 条：

![Sunshine 服务启停流程](docs/diagrams/sunshine-service-model.png)

### macOS 部署与卸载
首次启动部署流程、每次启动的部署状态判定（版本号相同时再比较服务程序 SHA-256，开发构建的版本号恒为 `0.0.0-dev`）与部署后的文件位置（[drawio 源文件](docs/diagrams/macos-deploy.drawio)）。服务日志为 macOS `/Library/Logs/DeskLink/desk-link.log`、Windows `C:\ProgramData\DeskLink\logs\desk-link.log`，桌面应用日志为 macOS `~/Library/Logs/DeskLink/desklink.log`、Windows `%LOCALAPPDATA%\DeskLink\logs\desklink.log`，轮转规则与降级见 [docs/modules/core/logging.md](docs/modules/core/logging.md)：

![macOS 首次启动部署](docs/diagrams/macos-deploy.png)

删除应用后的监视判定与清理步骤（[drawio 源文件](docs/diagrams/macos-uninstall.drawio)）：

![macOS 删除监视与清理](docs/diagrams/macos-uninstall.png)

## 快速开始
### 前置要求
- Go 1.26 或更高
- Node.js 24 与 npm
- macOS：Xcode 命令行工具（Wails 通过 cgo 链接 WebKit）
- Linux 开发机：`libgtk-4-dev`、`libwebkitgtk-6.0-dev`
- 可选：golangci-lint v2（`make verify` 检测到时执行，CI 必须执行）

### 安装与运行
```bash
git clone https://github.com/CharlesHYF/desk-link.git
cd desk-link
make setup               # 安装 pre-push 钩子
make frontend-install    # 安装桌面前端依赖
make frontend-dev        # 在浏览器中预览界面（模拟数据）
make run-desktop         # macOS 构建并打开 bin/DeskLink.app，其他系统运行 bin/desklink
make run-host-service    # 前台运行 desk-link 服务
```

`make run-desktop` 在 macOS 上先执行 `make build-macos-app`（未给 `SUNSHINE_APP` 时使用开发版本 `0.0.0-dev`），再用 `open bin/DeskLink.app` 启动，所以桌面应用始终在应用包内运行，能按应用包位置找到内置的 Sunshine.app 与 Moonlight.app。

### 构建 macOS 应用包
`make build-macos-app` 产出 `bin/DeskLink.app`，参数为空时跳过对应组件。`SUNSHINE_APP` 与 `MOONLIGHT_APP` 指向上游解压出的完整 `.app`，整包复制到 `Contents/Resources/Sunshine.app` 与 `Contents/Resources/Moonlight.app`，路径不存在或不以 `.app` 结尾时脚本退出非 0。

```bash
make build-macos-app SUNSHINE_APP=/path/to/Sunshine.app MOONLIGHT_APP=/path/to/Moonlight.app
make build-macos-app     # 不内置 Sunshine 与 Moonlight，以开发版本 0.0.0-dev 构建，用于界面与服务开发
```

不带 `SUNSHINE_APP` 时应用包以 `0.0.0-dev` 构建，部署时自动追加 `--allow-missing-sunshine`，可以完成部署但不启用被控端串流。发布构建必须同时带 `SUNSHINE_APP` 与 `MOONLIGHT_APP`，版本取 `git describe`，也可用 `VERSION=` 显式指定；显式给 `VERSION` 时始终使用该值。

Sunshine.app 取自上游 `Sunshine-macOS-arm64.dmg`（v2026.914.233613），Moonlight.app 取自 moonlight-qt v6.2.0；发布构建必须两个参数都带。验证步骤见 [test_cases/desktop/manual/build_macos_app.md](test_cases/desktop/manual/build_macos_app.md)。

### 构建 Windows 安装器
安装器内嵌离线组件包，先用 `make bundle` 组装组件包，再用 `make build-installer` 构建，顺序不能反。组件包需要已构建的 `desklink.exe`、`desk-link.exe`、图标，以及 Sunshine 分支与 Moonlight 的 Windows 程序目录。

```bash
make bundle BUNDLE_ARGS="-version 1.0.0 -desktop-exe bin/windows/desklink.exe -core-exe bin/windows/desk-link.exe -icon apps/desktop/frontend/src/assets/brand/export/desklink.ico -sunshine-dir <Sunshine 目录> -sunshine-version <版本> -moonlight-dir <Moonlight 目录> -moonlight-version <版本>"
make build-installer     # 构建前端并编译 bin/desklink-setup
```

`BUNDLE_ARGS` 的全部参数见 [docs/modules/installer/payload.md](docs/modules/installer/payload.md)。没有组装组件包时安装器可以编译，但安装页提示"没有可用的离线组件包"。

## 使用
### macOS 安装
DeskLink 没有开发者签名与公证，首次打开会被系统拦截，按下面的步骤放行。

1. 打开 DMG，把 DeskLink 拖进"应用程序"。必须先拖进"应用程序"再打开，不要直接在 DMG 里运行，否则部署会被拒绝。
2. 在"应用程序"里打开一次 DeskLink，系统提示"无法验证开发者"时点"完成"。
3. 打开"系统设置"，进入"隐私与安全性"。
4. 滚动到页面底部，点"仍要打开"。
5. 输入登录密码确认，DeskLink 随后启动。

"仍要打开"按钮只在尝试打开后约一小时内出现。超过一小时按钮消失时，重新尝试打开一次 DeskLink，再回到"隐私与安全性"页面底部操作。

首次启动会进入"部署"页，点"继续"后输入管理员密码，DeskLink 安装两个后台服务（`desk-link` 随开机自动启动，`desk-link-sunshine` 为手动启动，由 `desk-link` 在需要被控时启动），并把应用包内的 Sunshine.app 整包复制到 `/Library/Application Support/DeskLink/bin/Sunshine.app`，随后进入权限引导与登录。安装版与部署版不需要设置任何环境变量。

### macOS 更新
自动更新下载 DMG 并校验后，经一次管理员授权替换"应用程序"中的 DeskLink，替换期间暂停应用包删除监视，完成后自动重新打开，随后按"更新后需要重新授权"提示处理系统权限。DeskLink 必须在"应用程序"里才能更新。

### macOS 卸载
卸载：把 DeskLink 从'应用程序'中删除即可，后台服务与数据会在一分钟左右后自动清理。

删除后 60 秒内把应用放回原处或移到别的文件夹，不会触发清理，服务、数据与配对全部保留。

### macOS 权限
被控端需要两项系统权限，缺一项就不能被控。在"系统设置"的"隐私与安全性"中勾选 DeskLink：

| 权限 | 用途 |
| --- | --- |
| 屏幕录制 | 抓取被控端屏幕 |
| 辅助功能 | 注入键盘与鼠标，缺失时能看到画面但无法操作 |

回到 DeskLink 时会自动重新检测，不需要手动刷新。

因为没有签名，每次更新后系统会让旧授权失效，DeskLink 启动时弹出"更新后需要重新授权"。请先在"屏幕录制"与"辅助功能"列表里选中旧的 DeskLink 条目并点"-"移除，再重新勾选新的条目；旧条目不移除时勾选无效。

## Windows 安装
从 [GitHub Releases](https://github.com/CharlesHYF/desk-link/releases) 下载 `DeskLink-Setup-<版本>-windows-x64.exe`，双击运行。安装过程完全离线，不会联网下载任何组件。

![DeskLink Windows 安装与卸载主流程](docs/diagrams/installer-flow.png)

### SmartScreen 拦截时怎么办
DeskLink 没有做代码签名，Windows 首次运行时可能弹出"Windows 已保护你的电脑"：

1. 点击提示中的"更多信息"。
2. 窗口里出现"仍要运行"按钮，点击它。
3. 在"用户帐户控制"提示里点"是"，安装器需要管理员权限来创建服务和防火墙规则。

Windows 11 开启"智能应用控制"时，未签名文件可能被直接拦截，提示里没有"仍要运行"（依据 [docs/notes.md](docs/notes.md) T18，真机行为待实测）。这种情况下需要先在"Windows 安全中心 > 应用和浏览器控制 > 智能应用控制设置"里调整该功能，再重新运行安装器，调整前请先阅读微软的官方说明。截图与更详细的步骤见 [docs/guides/windows-install.md](docs/guides/windows-install.md)。

### 安装位置与更新
- 默认安装到 `C:\Program Files\DeskLink`，可以改位置；所选目录名必须以 `DeskLink` 开头，不是时安装器自动在其下追加 `DeskLink` 子目录。
- 已安装旧版时再运行新安装器即为覆盖安装，必须使用原安装目录，数据保留，失败会回滚到旧版本。
- 数据放在 `C:\ProgramData\DeskLink`，只有 SYSTEM 与管理员可以访问。
- 自动更新：DeskLink 启动时与之后每 24 小时检查一次最新正式版，设置里可关闭自动检查。点"下载并安装"后下载新安装包并核对同一 Release 的 `SHA256SUMS`，有会话时等会话结束再以 `desklink-setup --silent` 静默覆盖（UAC 一次）；安装失败保留旧版本并提示到 Releases 手动下载。

### 卸载
- 入口：设置 > 应用 > 已安装的应用 > DeskLink > 卸载，或开始菜单里的"卸载 DeskLink"。
- 确认页有"保留我的数据（设置、连接记录、配对信息）"选项，默认不勾选；勾选后保留 `C:\ProgramData\DeskLink` 与各用户的 `%APPDATA%\DeskLink`，重装后可以继续使用。
- 某一步没删干净时卸载会继续其余步骤，最后列出残留项目和手动处理方法；被占用的文件在下次重启时删除。

### 后台服务启动方式
安装器注册 `desk-link` 与 `desk-link-sunshine` 两个服务：`desk-link` 开机自动启动，`desk-link-sunshine` 为手动启动，安装器不启动它。`desk-link` 选好端口、写好 `sunshine.conf` 后启动它，退出或关闭被控时停止它，所以没有被控需求时 Sunshine 不会常驻。

### 不会动你自己的软件
安装与卸载只处理名字明确属于 DeskLink 的服务（`desk-link`、`desk-link-sunshine`）、名称以 `DeskLink` 开头的防火墙规则和 `DeskLink` 开头的目录。你自己安装的 Sunshine（服务名 `SunshineService`）、Tailscale、Moonlight 不会被修改、停止或删除。

## 文档
- 产品需求、关键决策与调查记录：[docs/prd.md](docs/prd.md)、[docs/decisions.md](docs/decisions.md)、[docs/notes.md](docs/notes.md)
- 模块文档：[docs/modules/](docs/modules/)，安装器总览与流程图见 [docs/modules/installer/overview.md](docs/modules/installer/overview.md)
- 架构图源文件与导出图：[docs/diagrams/](docs/diagrams/)
- Windows 安装指引：[docs/guides/windows-install.md](docs/guides/windows-install.md)
- 自动更新：[docs/modules/core/updater.md](docs/modules/core/updater.md)；发布 Release 时必须上传 `DeskLink-Setup-<版本>-windows-x64.exe`、`DeskLink-<版本>-macos-universal.dmg` 与 `SHA256SUMS`，版本号不带 `v`
- 测试用例：[test_cases/](test_cases/)
- 组件库改动记录：[docs/ch-ui-changes.md](docs/ch-ui-changes.md)
- 品牌资源生成：[tools/brand/README.md](tools/brand/README.md)

## 开发
### 项目结构
```text
apps/
  desktop/          Wails 桌面应用，前端在 frontend/
  host-service/     desk-link 后台服务
  installer/        Windows 安装器
packages/
  core/             共享 Go 库
  proto/            Protobuf 定义与生成代码
docs/modules/       模块文档，按应用分目录
test_cases/         测试用例文档，按应用与测试类型分目录
tools/brand/        品牌资源生成脚本与源文件
scripts/            规范校验、测试与 Git 钩子
go.work             Go 工作区，包含全部 Go 模块
```

各 Go 模块之间用 `replace` 指向仓库内路径，单独构建某个模块时不依赖 `go.work`。

### 常用命令
运行 `make` 查看全部命令。

```bash
make verify          # 交付闸门：增量规范校验 + 前端测试与构建 + Go vet / test / golangci-lint
make verify-all      # 全量规范校验 + 测试
make build           # 构建全部应用到 bin/
make bundle          # 组装 Windows 安装器的离线组件包，参数经 BUNDLE_ARGS 传入
make proto           # 修改 .proto 后重新生成 Go 与 TypeScript 代码
make proto-check     # 确认提交的生成代码没有过期
```

### Protobuf 生成代码
`packages/proto/gen/` 下的生成代码随仓库提交：Go 模块可以直接引用，不要求每台机器都装 buf 和插件，评审时也能看到接口变化。插件版本固定在 `packages/proto/buf.gen.yaml`，buf 版本固定在 `Makefile`，都通过 `go run` 与 `npx` 按版本拉取。CI 的"Protobuf 生成检查"会重新生成并在有差异时失败。

### CI
`.github/workflows/verify.yml` 在 push 与 PR 上运行：规范校验、提交信息扫描、Ubuntu 上的测试、Windows 与 macOS 上的编译和 Go 测试、Protobuf 生成检查，最后由 `ci` 汇总。`independent-verification` 校验非作者 agent 的独立验证证据。合并 `main` 的 ruleset 要求 `ci` 与 `independent-verification` 两项检查。

## 贡献
分支、提交与合并约定见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证
[GPL-3.0](LICENSE)。
