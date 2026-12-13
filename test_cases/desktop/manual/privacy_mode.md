# 被控端防窥模式两台真机实测步骤
> 用途：两台真机上验证 PRD 3.10 防窥模式与验收标准 23、24，覆盖 `docs/modules/host-service/privacy-mode.md` 与 Sunshine 分支 `docs/modules/macos-privacy.md`、`docs/modules/windows-privacy.md` 描述的行为
> 类型：手工实测，没有对应的自动化测试代码；单元测试用例见 `test_cases/host-service/unit/privacy_mode_test_cases.md` 与 `test_cases/desktop/unit/frontend_test_cases.md` FE-113 至 FE-119

## 前置条件
- 两台电脑，被控端分别用 macOS 14 及以上与 Windows 10 2004 及以上各测一遍，控制端任意系统。
- 被控端安装包含本次 Sunshine 分支改动的 DeskLink（macOS `bin/DeskLink.app`，Windows 安装版），同账号或连接码能正常连接、串流有画面。
- 被控端在设置页"被控"分区确认"允许本机被远程控制"为开。
- 被控端旁边放一台手机，用于拍摄物理屏与记录时间。

## 用例
| 测试编号 | 测试用例 | 操作步骤 | 预计结果 | 实际结果 | 是否通过 |
| --- | --- | --- | --- | --- | --- |
| PMM-001 | 默认关闭 | 首次安装后打开设置页"被控"分区 | "防窥模式"开关为关闭；控制端发起连接后被控端物理屏照常显示桌面 | | |
| PMM-002 | 开启后物理屏遮罩 | 被控端打开"防窥模式"；控制端发起远程控制 | Moonlight 出画面后 2 秒内被控端每块物理屏变黑并显示"远程协助进行中"；控制端画面完整，看不到黑色遮罩 | | |
| PMM-003 | 远程操作不受影响 | 控制端移动鼠标、点击菜单、拖动窗口、打字 | 控制端画面与操作正常；被控端物理屏始终为黑屏，看不到窗口内容与菜单栏内容 | | |
| PMM-004 | 控制端主动断开 | 控制端关闭 Moonlight 窗口或点"断开" | 被控端物理屏 3 秒内恢复桌面 | | |
| PMM-005 | 被控端本机断开 | 被控端点"正在被远程控制"提示条或托盘的"断开" | 被控端物理屏 3 秒内恢复 | | |
| PMM-006 | 网络中断 | 会话中拔掉控制端网线或关闭其 Wi-Fi | 被控端物理屏在会话超时后恢复（预计 35 秒以内），记录实际秒数 | | |
| PMM-007 | 强制结束 desk-link 服务 | 会话中，macOS 执行 `sudo launchctl kill SIGKILL system/com.desklink.core`；Windows 管理员终端执行 `taskkill /F /IM desk-link.exe` | 物理屏在串流断开后 5 秒内恢复；服务被系统重新拉起后再次连接正常（Windows 没有自动拉起时执行 `sc start desk-link`） | | |
| PMM-008 | 强制结束 Sunshine | 会话中，macOS 执行 `pkill -9 -f Sunshine.app/Contents/MacOS`；Windows 执行 `taskkill /F /IM sunshine.exe` | 物理屏 1 秒内恢复；Sunshine 重启后再次连接，遮罩按设置重新出现 | | |
| PMM-009 | 关闭开关后再连接 | 断开后在设置页关闭"防窥模式"，再次连接 | 被控端物理屏照常显示 | | |
| PMM-010 | 会话中切换开关 | 会话中在被控端设置页切换"防窥模式" | 本次会话不变，下一次会话按新设置生效 | | |
| PMM-011 | 多显示器 | 被控端接两块显示器，开启防窥后连接 | 两块物理屏都变黑；控制端串流所选显示器画面完整 | | |
| PMM-012 | 本地输入 | 防窥中在被控端本机动鼠标、按键 | 遮罩不消失；本地输入照常作用到系统（与远程输入共用） | | |
| PMM-013 | 重启后保留 | 开启防窥后重启被控端电脑 | 设置页"防窥模式"仍为开启 | | |

## 记录要求
- PMM-002、PMM-004、PMM-006、PMM-007、PMM-008 用手机录像，记录从操作到物理屏变化的秒数。
- 失败时导出被控端诊断包，Sunshine 日志中搜索 `DeskLink privacy`，desk-link 日志中搜索 `防窥`。
