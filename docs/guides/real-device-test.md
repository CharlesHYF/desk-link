# 实机连接测试步骤
> 适用：Mac 控制 Windows、Windows 控制 Mac 两个方向的连接、首帧、输入与帧率测试。
> 失败或帧率异常时用 `tools/diagnostics/` 下的采集脚本导出证据包，脚本说明见 `docs/modules/tools/evidence-collection.md`。
> 待验证假设见 `docs/guides/forwarding-hypothesis.md`，本文的记录项用于补齐其中的未确认项。

## 成功标准
只有同时满足以下两条才算一次成功：
1. Moonlight 窗口出现被控端桌面的第一帧画面，且画面随被控端变化持续刷新。
2. 在控制端按键与移动鼠标，被控端有对应反应(例如在被控端记事本里打出字、鼠标指针跟随移动)。

以下任何一项单独出现都**不算成功**：两端服务在运行；界面显示 tailnet 直连；连接记录写着成功；被控端出现"正在被控"提示条；配对 PIN 被接受；Moonlight 进程或窗口已启动。连接记录的成功只表示连接申请被接受(`packages/proto/desklink/v1/local.proto:283-325` 的 result 枚举)，不代表首帧。

## 前置条件
1. 两台设备安装同一提交构建的 DeskLink，记下"关于"页的版本号。
2. 两台设备登录同一 tailnet，界面里能看到对端在线。
3. 被控端已授予屏幕采集与输入权限：macOS 在"系统设置 > 隐私与安全性"中给 DeskLink 内置 Sunshine 打开"屏幕与系统音频录制"和"辅助功能"；Windows 安装器已注册 desk-link 服务且服务在运行。
4. 准备一个计时器(手机秒表即可)，每次操作写下本机时间，精确到秒。时间窗口按两端各自的本地时间记录。
5. 被控端打开一个文本编辑器(macOS 文本编辑、Windows 记事本)放在主屏幕上，用于检查输入。

## 方向一：Mac 控制 Windows
| 步骤 | 操作 | 预期表现 |
| --- | --- | --- |
| 1 | 记下开始时间 T0。在 Mac 的设备列表里点击 Windows 设备的"连接" | 界面进入连接中状态 |
| 2 | 如出现配对 PIN，在 Windows 弹出的确认里核对设备名后同意 | Windows 出现"正在被控"提示条 |
| 3 | 等待 Moonlight 窗口打开，最多 60 秒 | 窗口出现 Windows 桌面画面，记下首帧时间 T1 |
| 4 | 在 Windows 记事本里点一下，然后在 Mac 键盘输入 `desklink-input-test` | 记事本出现同样的文字 |
| 5 | 移动鼠标画一个圈，再右键一次 | Windows 指针跟随移动，弹出右键菜单 |
| 6 | 按"帧率测量"一节读取并记录统计浮层，持续 60 秒 | 记录三组读数 |
| 7 | 结束串流，记下结束时间 T2 | Windows 提示条消失 |

## 方向二：Windows 控制 Mac
步骤与方向一相同，角色互换：在 Windows 的设备列表里连接 Mac，在 Mac 上确认，检查 Mac 文本编辑里的输入与指针。Mac 首次被控时如果系统弹出权限请求，按提示授权后从步骤 1 重新开始，并在记录里注明。

## 帧率测量
### 控制端：Moonlight 统计浮层
串流中按 **Ctrl+Alt+Shift+S** 打开或关闭统计浮层(macOS 键盘上是 Control+Option+Shift+S，不是 Command)。依据：moonlight-qt v6.2.0 `app/streaming/input/input.cpp:99` 与 `app/streaming/input/keyboard.cpp:199-202`。

每隔 20 秒对浮层截图或抄录以下各行(文字出自 moonlight-qt v6.2.0 `app/streaming/video/ffmpeg.cpp:917-961`)：

| 浮层行 | 含义 |
| --- | --- |
| Incoming frame rate from network | 从网络收到的帧率 |
| Decoding frame rate | 解码帧率 |
| Rendering frame rate | 渲染帧率 |
| Frames dropped by your network connection | 网络丢帧比例 |
| Frames dropped due to network jitter | 抖动丢帧比例 |
| Average network latency | 平均网络往返时延与波动 |

判读规则：
- Incoming 约 60，而 Decoding 或 Rendering 约 10：控制端解码或渲染的问题，重点看控制端 Moonlight 日志里的解码器与垂直同步行。
- Incoming 约 10：被控端编码采集或网络的问题，继续看被控端 Sunshine 日志与下面的网络检查。
- 两组网络丢帧比例超过 5%：先做 MTU 与分片检查。

### 被控端：Sunshine 日志
采集脚本会把时段内的以下各行汇总到证据包的 `metadata/stream-lines.txt`，每行带包内文件与行号：

| 日志行 | 含义 | 来源(Sunshine 63d35f7) |
| --- | --- | --- |
| `New streaming session started` | 收到 RTSP 会话 | `src/rtsp.cpp:703` |
| `CLIENT CONNECTED` | 客户端控制流连上 | `src/stream.cpp:776` |
| `Desktop resolution` / `Display refresh rate` | 被采集显示器的分辨率与刷新率(Windows) | `src/platform/windows/display_base.cpp:127`、`:132` |
| `Requested frame rate` | 客户端请求的帧率(Windows) | `src/platform/windows/display_base.cpp:136-138` |
| `Creating encoder` | 实际使用的编码器 | `src/video.cpp:2601` |
| `Streaming bitrate is` | 编码码率 | `src/video.cpp:2215` |
| `Minimum FPS target set to` | 画面静止时的最低帧率目标 | `src/video.cpp:2436` |
| `SCCapture stream configured` | macOS 采集的分辨率与帧率 | Mac Sunshine 分支 `src/platform/macos/sc_capture.mm:316` |

Sunshine 默认 info 级别不输出每帧编码耗时(`src/stream.cpp:1532` 为 debug)，编码帧率以浮层的 Incoming 为准。

### 控制端：Moonlight 日志
同样汇总到 `stream-lines.txt`：`Video stream is WxHxFPS`(实际协商的分辨率与帧率)、`Video bitrate`、`Using custom packet size`、`V-sync`、`SLVideo video decoder chosen` 或 `FFmpeg-based video decoder chosen`(moonlight-qt v6.2.0 `app/streaming/session.cpp:302`、`:309`、`:324`、`:354`、`:698`、`:1660`)。

### 被控端显示器
Windows 串流时记录 Sunshine 实际采集的显示器：
1. 看 `stream-lines.txt` 的 `Desktop resolution` 与 `Display refresh rate`。
2. 看证据包 `system/displays.txt`：适配器名为 `Microsoft Basic Display Adapter` 或含 `Virtual`、`Indirect` 字样时是虚拟或基本显示器；`@ 1 Hz` 表示系统只报告了 1 Hz 刷新率。此前有一次 Windows 日志显示 1024x768、1 Hz 的显示器，出现同样组合时在记录里注明。
3. 被控端接了多台显示器时，在记录里写明 Moonlight 显示的是哪一台。

## 网络检查(只读，不改配置)
### 往返时延与丢包
- 浮层的 Average network latency 与两组丢帧比例。
- 被控端连接页显示的链路类型(直连、中继、局域网)，和连接记录里的 link 字段一致(`local.proto` 中 1 直连、2 中继、3 局域网)。

### MTU 与分片
tailnet 虚拟网卡 MTU 为 1280(见 `docs/notes.md` "视频分包超过 tailnet MTU")。ICMP 负载加 28 字节报头即 IP 包长，1252 对应 1280，1372 对应 1400：

```bash
# macOS：-D 设置不分片
ping -D -s 1252 -c 50 <对端 tailnet 100.x 地址>
ping -D -s 1372 -c 50 <对端 tailnet 100.x 地址>
```

```powershell
# Windows：-f 设置不分片
ping -f -l 1252 -n 50 <对端 tailnet 100.x 地址>
ping -f -l 1372 -n 50 <对端 tailnet 100.x 地址>
```

判读：1252 全通、1372 全部失败是正常现象(说明 1280 上限生效)；1252 也有丢包时，丢包率就是链路本身的丢包率。注意 DeskLink 内嵌 tsnet，系统本身没有到 100.x 的路由；本机没有另外运行系统版 Tailscale 客户端时，两种大小都会超时，这不是 MTU 结论，在记录里写"系统无 tailnet 路由"，改为对对端局域网地址执行同样的命令，检查底层网络的 MTU。

### 吞吐采样(macOS)
DeskLink 的 tailnet 流量以 WireGuard UDP 包走物理网卡(通常是 `en0`)。串流前后各执行一次并记下时间：

```bash
netstat -ib -I en0
```

两次的 Ibytes 与 Obytes 相减，再除以间隔秒数，得到平均收发字节每秒；乘 8 换成比特每秒，与 Moonlight 的 `Video bitrate` 对比。

## 失败时导出证据
1. 记下失败现象和对应的本机时间。时间窗口从步骤 1 前 1 分钟开始，到失败后 1 分钟结束；超过 10 分钟的测试只取失败前后各 5 分钟。
2. Mac 上在终端执行(不需要 sudo；需要连接记录时可加 sudo，脚本会写明读不到的项)：

   ```bash
   bash tools/diagnostics/collect-evidence-macos.sh --start "2026-12-11 15:43:40" --end "2026-12-11 15:46:40"
   ```

   也可以用 `--minutes 15` 采集最近 15 分钟。证据包默认写到桌面，文件名形如 `DeskLink-macOS-evidence-<主机名>-<开始>-<结束>.zip`。
3. Windows 上在 PowerShell 执行(不需要管理员；需要 ProgramData 下的连接记录时用管理员 PowerShell)：

   ```powershell
   powershell -NoProfile -ExecutionPolicy Bypass -File tools\diagnostics\collect-evidence-windows.ps1 -Start "2026-12-11 15:43:40" -End "2026-12-11 15:46:40"
   ```

   也可以用 `-Minutes 15`。证据包默认写到桌面，文件名形如 `DeskLink-Windows-evidence-<计算机名>-<开始>-<结束>.zip`。
4. 两端用同一时间窗口各导出一个 zip，连同测试记录(每步时间、浮层截图、ping 与 netstat 输出)一起交回。脚本运行结束时会打印 zip 的路径与 SHA-256，一并附上。
5. 证据包已脱敏，但仍请在交回前打开 `metadata/collection-status.json` 看一眼有哪些项读不到。

## 测试记录模板
```text
方向：Mac 控制 Windows / Windows 控制 Mac
DeskLink 版本：
T0 点击连接：      T1 首帧：      T2 结束：
首帧：出现 / 未出现      键盘输入：正常 / 无反应      鼠标：正常 / 无反应
浮层第 1 组(Incoming / Decoding / Rendering / 网络丢帧 / 抖动丢帧 / 时延)：
浮层第 2 组：
浮层第 3 组：
链路类型：直连 / 中继 / 局域网
ping 1252：      ping 1372：
netstat -ib 两次读数与时间：
被控端显示器(名称、分辨率、刷新率、是否虚拟)：
证据包文件名与 SHA-256：
```
