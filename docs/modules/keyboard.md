# 键位转换
> 模块职责：不管对方是什么系统，都按手上这台电脑的习惯使用快捷键
> 代码位置：`apps/remote-control/src/key_habits.rs`、`mac_keys.rs`、`mac/viewer.rs`、`window/input.rs`

## 规则
- 转换在控制端完成，发出去的按键格式不变，旧版本的被控端也能用。
- 两边系统相同时按键原样发送。
- 单独按住的修饰键原样发送，和其他键组成下面表格里的快捷键时才转换。
- 表里没有写 Shift 的快捷键可以同时按着 Shift，例如 Command+Shift+左方向键会选中到行首。
- 菜单里点选发送的快捷键不再转换。

DeskLink 自己的快捷键先处理，不会发给对方，见 [Mac 使用指南](../guides/macos.md)。

## Mac 控制 Windows
| 在 Mac 上按 | Windows 收到 | 作用 |
| --- | --- | --- |
| Command 加字母、数字、符号等其他键 | Ctrl 加同一个键 | 复制、粘贴、新标签页等 |
| Command 加鼠标点击 | Ctrl 加点击 | 多选 |
| Command+Tab | Alt+Tab | 切换窗口，按住 Command 时可以用方向键和 Esc |
| Command+Q | Alt+F4 | 退出 |
| Command+M、Command+H | Win+下方向键 | 最小化，最大化的窗口会先还原 |
| Command+空格 | Win+S | 搜索 |
| 单独按 Command | Win 键 | 打开开始菜单 |
| Command 加左、右方向键 | Home、End | 到行首、行尾 |
| Command 加上、下方向键 | Ctrl+Home、Ctrl+End | 到开头、结尾 |
| Option 加左、右方向键 | Ctrl 加左、右方向键 | 按词移动 |
| Option 加退格、向前删除 | Ctrl 加退格、Delete | 按词删除 |
| Shift+Command+Z | Ctrl+Y | 重做 |
| Shift+Command 加 3、4、5 | Win+Shift+S | 截图 |
| Option+Command+Esc | Ctrl+Shift+Esc | 任务管理器 |
| Control 加左、右方向键 | Ctrl+Win 加左、右方向键 | 切换桌面 |
| Control 加上方向键 | Win+Tab | 查看所有窗口 |
| Control+空格 | Win+空格 | 切换输入法 |

其余 Control 和 Option 的组合分别按 Ctrl 和 Alt 发送，所以 Control+C 也能复制。

Win+E、Win+D 这类没有对应按法的快捷键，从会话菜单的 "发送快捷键" 里点选。

会话菜单里的 "使用 Mac 的快捷键习惯" 默认打开。关掉后按位置发送：Command 是 Win 键，Control 是 Ctrl，Option 是 Alt。

## Windows 控制 Mac
| 在 Windows 上按 | Mac 收到 | 作用 |
| --- | --- | --- |
| Ctrl 加其他键 | Command 加同一个键 | 复制、粘贴、新标签页等 |
| Alt+Tab | Command+Tab | 切换应用，按住 Alt 时可以用方向键和 Esc |
| Alt+F4 | Command+Q | 退出 |
| Win+下方向键 | Command+M | 最小化 |
| 单独按 Win、Win+S | Command+空格 | 搜索 |
| Home、End | Command 加左、右方向键 | 到行首、行尾 |
| Ctrl+Home、Ctrl+End | Command 加上、下方向键 | 到开头、结尾 |
| Ctrl 加方向键 | Option 加方向键 | 按词、按段移动 |
| Ctrl 加退格、Delete | Option 加退格、向前删除 | 按词删除 |
| Alt 加左、右方向键 | Command 加左、右方括号 | 后退、前进 |
| Ctrl+Tab | Control+Tab | 切换标签页 |
| Ctrl+Y | Shift+Command+Z | 重做 |
| Ctrl+H | Option+Command+F | 查找和替换，避免变成隐藏应用 |
| Win+Shift+S | Shift+Command+5 | 截图 |
| Ctrl+Shift+Esc | Option+Command+Esc | 强制退出应用 |
| Ctrl+Win 加方向键 | Control 加方向键 | 切换桌面、查看窗口 |
| Win+Tab | Control 加上方向键 | 调度中心 |
| Ctrl+空格、Win+空格 | Control+空格 | 切换输入法 |

其余 Win 和 Alt 的组合分别按 Control 和 Option 发送，所以在 Mac 的终端里中断命令按 Win+C。

Win+L 由 Windows 自己处理，不会发给对方。

## 按键顺序
同一个按键动作里，先按下新的修饰键，再松开旧的。顺序反过来时，Windows 会把单独按一下 Alt 当成打开菜单，把单独按一下 Shift 当成切换中英文。

失去焦点、放开键鼠、断开时，对方按住的键全部松开。

## 怎样测试
- 单元测试在 `key_habits.rs`，表格里的每一项都要有一条，并检查松开后没有键还按着。
- 菜单里写的 Windows 按法用同一套规则核对，保证按下和点选得到相同结果。
