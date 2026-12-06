<h1 align="center">DeskLink</h1>
<p align="center">一个安装包、零配置的 macOS 与 Windows 低延迟远程桌面</p>

<div align="center">

![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8) ![Wails](https://img.shields.io/badge/Wails-v3.1.0-red) ![Vue](https://img.shields.io/badge/Vue-3-42b883) ![CI](https://github.com/CharlesHYF/desk-link/actions/workflows/verify.yml/badge.svg) ![License](https://img.shields.io/badge/license-GPL--3.0-blue) ![Version](https://img.shields.io/badge/version-0.1.0-blue)

</div>

## 简介
DeskLink 把 Tailscale（内嵌 tsnet）、Sunshine 与 Moonlight 打包成一个桌面应用：两台电脑各装一次、登录同一个 Tailscale 账号，就能在设备列表里一键远程控制另一台，不需要配 IP、开端口或输 PIN。没有登录时也可以用 IP 加临时连接码连接局域网内的电脑。

当前状态：1.0 开发中，已完成工程结构与交付闸门，界面使用模拟数据。

## 特性
- 同账号设备自动出现，免 IP、免 PIN 一键连接，直连或中继自动选择
- 画质按两端显示器与编码能力现算，三档预设加自定义
- 与用户自己的 Sunshine、Tailscale、Moonlight 共存，端口冲突时自动换端口
- 剪贴板、文件传输、网络唤醒、防窥模式
- 没有自己的账号体系，没有遥测，诊断包只导出到本地

## 架构
| 组件 | 位置 | 职责 |
| --- | --- | --- |
| 桌面应用 | `apps/desktop` | Wails v3 窗口，界面为 Vue 3 + TypeScript |
| desk-link 服务 | `apps/host-service` | 后台常驻服务：内嵌 tsnet、ConnectRPC 接口、端口转发、自动配对 |
| Windows 安装器 | `apps/installer` | Go + Wails 写的安装与卸载程序 |
| 共享库 | `packages/core` | 各应用共用的 Go 代码，如弹性端口、Sunshine 实例管理 |
| 接口定义 | `packages/proto` | DeskLink 之间与手机端将来使用的 Protobuf 与 ConnectRPC 接口 |
| Sunshine 分支 | 独立仓库（后续接入） | 被控端抓屏、编码、注入键鼠 |
| Moonlight | 打包上游 moonlight-qt（后续接入） | 控制端解码与显示 |

Sunshine 分支不放在本仓库：它是 C++ 项目，构建链与发布节奏和 DeskLink 不同，后续以独立仓库维护，再以子模块或构建产物的方式接入。Moonlight 同样不内置源码，打包时使用固定版本的上游发布物。

### macOS 部署与卸载
首次启动部署流程与部署后的文件位置（[drawio 源文件](docs/diagrams/macos-deploy.drawio)）：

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
make run-desktop         # 构建前端并启动桌面应用
make run-host-service    # 前台运行 desk-link 服务
```

## 使用
### macOS 安装
DeskLink 没有开发者签名与公证，首次打开会被系统拦截，按下面的步骤放行。

1. 打开 DMG，把 DeskLink 拖进"应用程序"。必须先拖进"应用程序"再打开，不要直接在 DMG 里运行，否则部署会被拒绝。
2. 在"应用程序"里打开一次 DeskLink，系统提示"无法验证开发者"时点"完成"。
3. 打开"系统设置"，进入"隐私与安全性"。
4. 滚动到页面底部，点"仍要打开"。
5. 输入登录密码确认，DeskLink 随后启动。

"仍要打开"按钮只在尝试打开后约一小时内出现。超过一小时按钮消失时，重新尝试打开一次 DeskLink，再回到"隐私与安全性"页面底部操作。

首次启动会进入"部署"页，点"继续"后输入管理员密码，DeskLink 安装两个后台服务，随后进入权限引导与登录。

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

## 文档
- 产品需求、关键决策与调查记录：[docs/prd.md](docs/prd.md)、[docs/decisions.md](docs/decisions.md)、[docs/notes.md](docs/notes.md)
- 模块文档：[docs/modules/](docs/modules/)
- 架构图源文件与导出图：[docs/diagrams/](docs/diagrams/)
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
