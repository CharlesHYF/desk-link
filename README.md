<h1 align="center">DeskLink</h1>
<p align="center">Windows 和 macOS 之间的远程桌面，优先直连，不用注册账号，也不用自己搭服务器</p>

<div align="center">

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4) ![macOS](https://img.shields.io/badge/macOS-13%2B-000000) ![Rust](https://img.shields.io/badge/Rust-2024-CE422B) ![License](https://img.shields.io/badge/license-AGPL--3.0-blue)

</div>

## 简介
在外面用一台电脑控制家里的另一台，Windows 和 macOS 可以互相控制。两台电脑能直连就直连，连不通时走 Tailscale，画面和声音不经过别人的服务器。

基于开源项目 [remote-control](https://github.com/Peteroooooooo/remote-control) v1.3.6 修改，首页、连接方式、安装和更新都重新做过。

## 特性
- **自己的电脑**：配对一次，以后在 "我的设备" 里点一下就能控制。在 "设置" 里登录同一个 Tailscale 账号的电脑会自动加进来。
- **临时协助**：告诉对方设备 ID 和验证码就能连，对方不用点同意，协助结束后验证码作废。
- **固定密码**：设置后可以随时连回没有配对过的电脑，连续输错会暂停。
- **画面和声音**：硬件编码和解码，工具栏写明当前线路，网络变差时自动降低画质。
- **绕开代理软件**：电脑开着 Clash 等软件的 TUN 模式时，远程画面仍然直接从 Wi-Fi 或网线发送，可以在设置里关掉。
- **键盘快捷键**：按手上这台电脑的习惯使用，自动换成对方系统的。例如在 Mac 上按 Command+C，Windows 收到 Ctrl+C；在 Windows 上按 Alt+Tab，Mac 收到 Command+Tab。
- **文件**：自己的电脑之间有双栏的文件传输窗口，两边的文件夹都能浏览。也可以复制后直接粘贴，或把文件拖进远程画面。
- **锁屏和登录界面**：Windows 重启后没有登录也能连；Mac 锁屏后能连。
- **防窥**：控制自己的电脑时，那台电脑的屏幕变黑或显示动画、本机键鼠暂停，断开后锁屏。默认关闭。
- **应用内更新**：下载后核对签名，新版启动不了时退回旧版。
- **不收集数据**：没有遥测，日志和诊断包只存在本机。

## 截图
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/home-dark.png" />
  <img src="docs/images/home-light.png" width="800" alt="DeskLink 首页，左边是本设备的 ID 和验证码，右边输入对方的 ID 和验证码" />
</picture>

## 快速开始
### 安装
| 系统 | 要求 | 安装方式 |
| --- | --- | --- |
| Windows | 10 或 11，64 位 | 运行 `setup.exe`，选择安装位置，点一次管理员授权 |
| macOS | 13 或更高，Apple 芯片 | 打开 `dmg`，把 DeskLink 拖进 "应用程序"，按提示打开录屏和辅助功能两项权限 |

两个系统的安装包都没有付费签名，第一次打开会被拦下：
- **Windows** 提示 "已保护你的电脑" 时，点 "更多信息"，再点 "仍要运行"。
- **macOS** 在 "系统设置 → 隐私与安全性" 页面底部点 "仍要打开"。

安装包在 [Releases](https://github.com/CharlesHYF/desk-link/releases) 页面，每个版本的变化见 [更新记录](CHANGELOG.md)。

### 连接
1. 两台电脑都打开 DeskLink。
2. 在要控制的那台上，看 "远程协助" 页的设备 ID 和验证码。
3. 在自己这台上输入它们，点 "连接"。

自己的两台电脑可以在 "我的设备" 里点 "添加设备"，以后不用再输。

### 卸载
- **Windows**：在系统设置的应用列表里卸载，默认删除全部设置，可以选择保留。
- **macOS**：把应用拖进废纸篓，约一分钟后自动清理它留下的设置和登录项。

## 使用
### 在外面连回家
| 两边的网络 | 走哪条线路 |
| --- | --- |
| 同一个局域网 | 局域网直连 |
| 两边都有 IPv6，或路由器允许打洞 | 公网直连 |
| 直连不通 | Tailscale。已经装了官方客户端会直接用它，没装的在 "设置" 里登录一次 |

直连不通又没有 Tailscale 时会提示原因。程序不提供免费的画面中转。

### 会话中的快捷键
| 作用 | 在 Mac 上 | 在 Windows 上 |
| --- | --- | --- |
| 放开键盘和鼠标，再按一次恢复 | Ctrl + Command | Ctrl + Alt |

### 命令行
`desklink` 也能在终端里使用，`desklink --help` 列出全部命令。远程执行命令默认关闭，要在被控电脑的 "设置" 里打开 "允许远程命令"。

Claude Code 和 Codex 也能用这些命令操作你的其他电脑：在 "设置" 的 "AI 集成" 里点 "安装"，再新建一个对话。程序本身不带 AI 模型。操作对方窗口和截图只支持 Windows 被控端。

## 文档
| 文档 | 内容 |
| --- | --- |
| [安装与卸载](docs/modules/install.md) | 安装位置的要求、静默安装和卸载时清理什么 |
| [首页与电源操作](docs/modules/home.md) | 首页的页面，远程锁屏、重启和关机 |
| [远程协助](docs/modules/remote-assist.md) | 验证码、固定密码和设备 ID |
| [文件传输窗口](docs/modules/file-transfer.md) | 浏览两边的文件夹、双向传输和谁能浏览 |
| [会话里的文件](docs/modules/session-files.md) | 发送文件和粘贴大文件 |
| [防窥](docs/modules/privacy-screen.md) | 几种效果、什么时候遮住、什么时候锁屏 |
| [Mac 作为被控端](docs/modules/mac-host.md) | 锁屏、没有显示器和意外退出时怎么保持可用 |
| [键位转换](docs/modules/keyboard.md) | 两个系统的快捷键怎样对应 |
| [内置 Tailscale](docs/modules/tailnet.md) | 登录状态、自动找到自己的电脑 |
| [绕开代理软件](docs/modules/proxy-bypass.md) | 开着 Clash 的 TUN 模式时怎样直连 |
| [应用内更新](docs/modules/app-update.md) | 更新来源、签名核对和退回 |
| [诊断包](docs/modules/diagnostics.md) | 包含什么、去掉了什么 |
| [macOS 说明](docs/guides/macos.md) | 权限、按键对应和打包 |
| [真机验收](docs/guides/acceptance.md) | 要在真电脑上测的场景和达标线 |

## 开发
### 目录
```text
apps/remote-control/   Windows 和 macOS 桌面程序
apps/tailnet-helper/   内置 Tailscale 的后台程序，用 Go 编写
crates/                协议、网络、视频流、音频等公共模块
vendor/                带补丁的网络库，补丁说明在各自的 PATCHES.md
tools/                 虚拟机检查、清单签名等脚本
```

安卓、iOS、Linux 和自建中转的源码来自上游，保留但不修改，也不发布。

### 编译
需要 Rust、Go，在 Mac 上编译 Windows 版还需要 `mingw-w64` 和 `makensis`：

```bash
cargo build -p remote-control --bins
apps/tailnet-helper/build.sh darwin arm64 target/debug/tailnet-helper
apps/remote-control/macos/make-app.sh
```

生成的应用在 `target/macos/DeskLink.app`。Windows 安装包用 `apps/remote-control/windows/make-installer.sh` 生成，参数写在脚本开头。

### 测试
```bash
cargo test --locked -p rc-ident -p rc-proto -p rc-stream -p rc-net -p rc-node -p rc-viewer -p remote-control
```

`tools/` 里的 `vm_*.py` 在 Windows 测试虚拟机里检查安装、更新、远程协助和帧率，用法写在脚本开头。

## 贡献
开始前请看 [AGENTS.md](AGENTS.md)，里面有分支、提交和代码写法的约定。安全问题请按 [SECURITY.md](SECURITY.md) 私下报告。

## 许可证
[AGPL-3.0](LICENSE)。使用的第三方代码和许可见 [licenses.txt](apps/remote-control/assets/licenses.txt)，程序里也可以在 "设置" 中查看。
