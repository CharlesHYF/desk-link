# macOS 说明
Mac 版和 Windows 版是同一个程序、同一套协议，Mac 专用的代码在 `apps/remote-control/src/mac/`。需要 macOS 13 或更高，支持 Apple 芯片和 Intel。

## 权限
只有这台 Mac 要被别人控制时才需要，控制别的电脑不用开：

| 权限 | 用途 |
| --- | --- |
| 录屏与系统录音 | 采集画面和系统声音 |
| 辅助功能，macOS 27 里叫 "设备控制" | 操作键盘和鼠标 |
| 本地网络 | 在局域网里找到并直连其他电脑 |

首页会提示缺哪一项，并打开对应的系统设置页面。开了录屏权限后要退出再打开一次应用。

- **权限跟着签名走**。临时签名每次打包都不一样，换一个包就可能要重新授权。开关开着却没有效果时，在授权提示里点 "遇到问题？"，用 "重置此项" 清掉旧记录再授权。
- macOS 15 起，系统会定期再次询问是否继续允许录屏，程序不能关掉这个提示。
- 通过 ssh 启动的程序拿不到录屏权限，远程调试时用 `open` 启动应用。

## 按键对应
快捷键都按手上这台电脑的习惯使用，DeskLink 会换成对方系统的。下面是常用的，完整的对照表见 [键位转换](../modules/keyboard.md)。Mac 控制 Mac 时按键原样传递。

### Mac 控制 Windows
| 在 Mac 上按 | Windows 收到 |
| --- | --- |
| Command 加字母、数字等 | Ctrl 加同一个键 |
| Command+Tab | Alt+Tab |
| Command+Q | Alt+F4 |
| Command 加左、右方向键 | Home、End |
| Option 加左、右方向键 | Ctrl 加左、右方向键 |
| 单独按 Command | Win 键 |

Win+E、Win+D 这类快捷键在会话菜单的 "发送快捷键" 里点选。会话菜单里的 "使用 Mac 的快捷键习惯" 关掉后，Command 一律按 Win 键发送。

### Windows 控制 Mac
| 在 Windows 上按 | Mac 收到 |
| --- | --- |
| Ctrl 加字母、数字等 | Command 加同一个键 |
| Alt+Tab | Command+Tab |
| Alt+F4 | Command+Q |
| Home、End | Command 加左、右方向键 |
| Ctrl 加左、右方向键 | Option 加左、右方向键 |
| 单独按 Win 键 | 打开聚焦搜索 |
| Win 加其他键 | Control 加同一个键 |

### 会话窗口自己的快捷键
| 按键 | 作用 |
| --- | --- |
| 只按 Control + Command 再松开 | 放开键盘和鼠标，再按一次或点画面恢复 |
| Control + Command + F | 全屏 |
| Control + Command + 退格 | 发送 Ctrl+Alt+Del |
| Control + Command + W | 断开 |

会话窗口在最前面时，本机的系统快捷键暂停，切到别的窗口就恢复。

## 一直在线
设置里的 "登录后自动上线" 默认打开：登录后在菜单栏里启动，意外退出会自动重新打开，从菜单栏退出则不会。锁屏、没有显示器和意外退出时的处理见 [Mac 被控端](../modules/mac-host.md)。

下面两种情况系统不允许远程控制：
- 开机后还没有登录过，磁盘处于加密状态。
- 注销后停在登录窗口。

## 数据位置
设备密钥、设备列表、设置和日志在 `~/Library/Application Support/com.charleshyf.desklink`。把应用拖进废纸篓约一分钟后，这些内容和登录项会自动清理。

## 编译与打包
```bash
cargo build -p remote-control --bins
apps/tailnet-helper/build.sh darwin arm64 target/debug/tailnet-helper
apps/remote-control/macos/make-app.sh
open target/macos/DeskLink.app
```

`make-app.sh` 默认用临时签名，不使用钥匙串。发布时做两个文件：

```bash
apps/remote-control/macos/make-dmg.sh target/macos/DeskLink.app DeskLink.dmg
ditto -c -k --norsrc --noextattr --keepParent target/macos/DeskLink.app DeskLink.zip
```

- **dmg** 给用户下载，打开后把图标拖到 "应用程序"。窗口的背景和图标位置在 `macos/dmg/`，改动后要在 Mac 上运行一次 `macos/dmg/layout.sh` 重新生成 `DS_Store`，它会短暂打开访达窗口。
- **zip** 给应用内更新用。`ditto` 的两个参数去掉扩展属性，避免解压后签名失效。

调试时可以直接运行 `target/debug/desklink`，但会话窗口和被控都要从应用包里的程序启动。

## 不支持
- 作为被控端时不支持虚拟手柄，也不能用 `desklink shot` 和 `desklink ui` 操作界面。
- 文字清晰模式（4:4:4）作为被控端时只有 Apple 芯片支持，Intel 用 4:2:0。
