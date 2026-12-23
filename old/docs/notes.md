# 笔记

## 需求确认记录
设备主人于 2026-12-04 确认以下结论。设备主人授权：细节由执行方调研决定，标"调研决定"的数值依据见下一节。

| 轮次 | 问题 | 结论 | 落点 |
| --- | --- | --- | --- |
| 1 | 支持哪些平台 | 1.0 只做 macOS 与 Windows，双向互控；Linux 与手机 App 不做，但预留手机控制端接口 | prd.md 1、2、3.15 |
| 1 | 技术栈 | Go + Wails v3（最新稳定版）+ Vue 3 + TypeScript；组件复用 ch-template；ConnectRPC + Protobuf | prd.md 1 形态、decisions.md 11 |
| 1 | 网络方案 | 内嵌 tsnet，官方账号登录；不做 Headscale 与自建中继；关闭 tsnet 日志上传 | prd.md 3.3、3.13、decisions.md 3、4 |
| 1 | Sunshine 怎么用 | 维护分支；独立实例 `desk-link-sunshine`，只监听 127.0.0.1 | prd.md 3.1 组件隔离、decisions.md 5 |
| 1 | 端口冲突怎么办 | 弹性端口；对端始终看到标准端口；控制端回环转发，端口变化不重新配对 | prd.md 3.13、验收 13 至 15 |
| 1 | Moonlight 怎么集成 | 打包 moonlight-qt，独立进程加命令行启动；记录 GPL 义务，建议法律审阅 | prd.md 3.0、风险表、decisions.md 2 |
| 1 | 安装、卸载、更新 | Windows 自研安装器、离线打包、规范卸载；macOS DMG + 首次部署；随 DeskLink 统一更新，会话中延迟安装 | prd.md 3.1、3.11、decisions.md 8 |
| 1 | 签名公证 | 不做；做打开指引与更新后重新授权检测 | prd.md 3.1、3.2、decisions.md 7 |
| 2 | 登录后的连接方式 | 同账号设备自动出现，免 IP 免 PIN；WhoIs 校验；自动配对；无人值守，有被控提示与本地断开 | prd.md 3.3、3.4、3.7 |
| 2 | 未登录的连接方式 | IP + 6 位临时码（每次连接后刷新）+ 可设固定密码；说明只限局域网或公网 IP | prd.md 3.5 |
| 2 | 临时码是否要本机确认 | 交执行方决定：临时码需本机确认（30 秒超时拒绝，可关），固定密码不确认 | prd.md 3.5、decisions.md 9 |
| 2 | 跨账号长期共享 | 1.0 不做，用连接码 | prd.md 2 Out of Scope |
| 2 | 直连与中继 | Tailscale 自动；界面显示直连/中继与延迟；中继自动降到流畅档 | prd.md 3.3、3.6 |
| 2 | 画质 | 三档预设加自定义，档位数值交执行方决定（设备主人此前倾向 15/30/60 Mbps） | prd.md 3.6 |
| 2 | "延迟几乎为 0" | 改成可测目标并定义测量方法 | prd.md 3.6、验收 16 |
| 2 | 功能清单 | 多显示器、剪贴板、文件传输、网络唤醒、防窥、被控端安全、权限引导、诊断、设置 | prd.md 3.6 至 3.14 |
| 2 | 防窥做法 | Windows 虚拟显示器 + 关物理屏；macOS 先预研两条路线再定 | prd.md 3.10、decisions.md 待定项 |
| 2 | macOS 被控延迟优化 | 在 Sunshine 分支里逐项做，前后对比测量 | prd.md 3.12、验收 19 |
| 2 | 不做的事 | AI 助手（彻底移除）、自建中继、Linux、手机 App、跨账号共享、签名、自有账号、遥测 | prd.md 2 Out of Scope、decisions.md 10、12 |
| 3 | 参考产品 | 设备列表与连接流程参考 Parsec；登录参考 Tailscale 官方登录；设置参考 Raycast；界面组件用 ch-template | 下方调查记录 R1 至 R3；原型由单独的 Vue 原型维护 |
| 4 | macOS 卸载方式 | 不做应用内卸载菜单；删除 DeskLink.app 即卸载，应用包外的服务监视应用包，等待期后确认没有其他副本再清理全部服务、文件与各用户数据；放回或移动则不删 | prd.md 3.1 macOS 卸载、验收 3、4、decisions.md 8 |
| 4 | 画质选项依据 | 按目标设备现算：被控端上报每块显示器与编码器能力，与控制端屏幕和解码能力取交集；不可用项置灰写原因；三档预设自适应并显示具体数值，默认码率随分辨率与帧率变化；中继仍强制流畅。是否超出原生分辨率与能力探测方式交执行方按对用户最方便且可行的方式决定 | prd.md 3.6 能力上报、可选项的计算、预设档位，3.15 GetHostInfo 与 WatchHostInfo，验收 17 至 17d，decisions.md 13 至 15 |
| 4 | 文档形式 | 本项目文档为普通 Markdown，不采用 charles-prd 规范，不做静态 HTML 原型与 PDF | README.md 协作约定 |

## 调查记录
2026-12-04 查证。链接均实际打开过，打不开的已注明。

### 参考产品
| 编号 | 内容 | 来源 | 结论 |
| --- | --- | --- | --- |
| R1 | Parsec 的电脑列表与连接 | https://support.parsec.app/hc/en-us/articles/32381268136596-Unable-To-See-a-Computer-in-the-Computers-Tab | 列表包含本机、同账号电脑与被分享的电脑；本机卡片是"分享"，其他是"连接"；被控端需开启 Hosting。DeskLink 设备列表照此组织：本机置顶、同账号自动出现、对方关闭被控时不可连 |
| R1b | Parsec 防窥与虚拟显示器 | https://support.parsec.app/hc/en-us/articles/4421515077773-Privacy-Mode、https://support.parsec.app/hc/en-us/articles/360054478211-Parsec-Virtual-Displays | 页面对抓取返回 403，只读到搜索摘要：防窥依赖 Parsec 虚拟显示驱动。Windows 防窥方案据此确定，细节以实现时验证为准 |
| R2 | Tailscale 登录 | https://login.tailscale.com/start、https://tailscale.com/kb/1013/sso-providers | 支持 Google、Microsoft、GitHub、Apple 与自定义 OIDC，不支持邮箱注册。DeskLink 只放一个"登录 Tailscale"按钮，跳浏览器 |
| R3 | Raycast 设置窗口 | https://manual.raycast.com/settings | 左侧分组（通用、快捷键、高级、关于等），通用里有开机启动、菜单栏图标。DeskLink 设置分组照此组织 |

### 技术事实
| 编号 | 内容 | 来源 | 结论与用到的地方 |
| --- | --- | --- | --- |
| T1 | Sunshine 端口与配置项 | https://docs.lizardbyte.dev/projects/sunshine/latest/md_docs_2configuration.html、https://docs.lizardbyte.dev/projects/sunshine/v0.18.0/about/advanced_usage.html | `port` 默认 47989，取值 1029 到 65514；推导：TCP 47984(-5)、47989(0)、47990 管理网页(+1)、48010(+21)，UDP 47998(+9)、47999(+10)、48000(+11)。另有 `bind_address`、`address_family`、`origin_web_ui_allowed`。用于 prd.md 3.13 |
| T2 | Sunshine 配对接口 | https://raw.githubusercontent.com/LizardByte/Sunshine/master/src/confighttp.cpp | `/api/pin`：GET 列出待配对请求，POST 提交 `pairing_id`、`pin`（4 位数字）、`name`（1 到 128 字节），DELETE 取消。用于 prd.md 3.4 |
| T3 | Moonlight 命令行 | https://github.com/moonlight-stream/moonlight-qt/blob/master/app/cli/commandlineparser.cpp | `pair --pin`；`stream` 支持 `--resolution`、`--fps`、`--bitrate`、`--display-mode`、`--quit-after` 等；码率 500 到 500000 Kbps、帧率 10 到 480，越界只告警。用于 prd.md 3.6 |
| T4 | macOS 上游问题 | https://github.com/LizardByte/Sunshine/issues/2745、https://github.com/LizardByte/Sunshine/issues/2272、https://github.com/LizardByte/Sunshine/pull/5267 | #2745 macOS 被控请求 120 fps 只跑到 90（VideoToolbox 受限）；#2272 Ventura 上硬件编码初始化失败回落软件编码（已由 #2485 修复）；#5267 ScreenCaptureKit + VideoToolbox 高帧率路径，上游未合并、改走另一方案。说明 macOS 编码与帧节奏是优化重点，用于 prd.md 3.12 |
| T5 | Sunshine macOS 源码 | https://github.com/LizardByte/Sunshine/tree/master/src/platform/macos | `vt_encoder.mm`、`display.mm`、`sc_capture.mm` 等存在。抓取时页面显示的仓库归属疑似已更名，引用前再确认 |
| T6 | App Nap 与活动声明 | https://developer.apple.com/documentation/foundation/processinfo/beginactivity(options:reason:)、https://developer.apple.com/documentation/foundation/processinfo/activityoptions | `beginActivity` 返回令牌；选项 `userInitiated`、`latencyCritical`、`idleDisplaySleepDisabled`、`idleSystemSleepDisabled`。用于 prd.md 3.12 |
| T7 | tsnet 与对端状态 | https://pkg.go.dev/tailscale.com/tsnet、https://pkg.go.dev/tailscale.com/ipn/ipnstate | `Server` 有 `Dir`、`Hostname`、`Ephemeral`、`AuthKey`、`ControlURL`、`Logf`，`LocalClient()` 是方法；`PeerStatus.CurAddr` 为当前直连地址，`Relay` 为 DERP 区域。用于 prd.md 3.3。源码核实（tailscale.com v1.102.4 `wgengine/magicsock/endpoint.go` populatePeerStatus）：`Relay` 是对端的归属区域，直连时也有值；`CurAddr` 只在有发包记录且当前走可信直连地址时才有值，信任期 6.5 秒，所以空闲的直连会暂时显示为空，判定细节见 docs/modules/core/tailnet.md |
| T8 | 关闭日志上传 | https://tailscale.com/docs/features/logging | `TS_NO_LOGS_NO_SUPPORT` 关闭遥测；代价是放弃 Tailscale 的技术支持。Go 侧有 `envknob.SetNoLogsNoSupport()`（非稳定接口）。用于 prd.md 3.13。源码核实（v1.102.4 `tsnet/tsnet.go` startLogger）：tsnet 的日志器不检查该环境变量，需要同时调用 `logtail.Disable()` 才不会缓冲与上传，单元测试已对照验证 |
| T9 | DERP 区域 | https://tailscale.com/kb/1232/derp-servers | 有香港、东京区域；多数区域至少 3 台服务器。用于中继说明 |
| T10 | Wails v3 | https://github.com/wailsapp/wails/releases、https://raw.githubusercontent.com/wailsapp/wails/v3.1.0/v3/go.mod | v3.0.0（2026-10-26）、v3.1.0 为最新稳定（2026-11-01）；go.mod 要求 Go 1.26。用于 decisions.md 11 |
| T11 | ConnectRPC | https://connectrpc.com/docs/go/getting-started | 轻量库，同时兼容浏览器与 gRPC。用于 prd.md 3.15 |
| T12 | GPL 单纯聚合 | https://www.gnu.org/licenses/gpl-faq.html#MereAggregation（官网抓取失败，从镜像 https://ftp.gwdg.de/pub/gnu/www/licenses/gpl-faq.html 读到） | 单纯聚合指两个程序并排放在同一介质上，GPL 对另一个程序没有影响；合成为一个更大的程序则不同。用于风险表，发布前以官网原文为准 |
| T13 | Windows 虚拟显示驱动 | https://learn.microsoft.com/en-us/windows-hardware/drivers/display/indirect-display-driver-model-overview | IDD 是用户态驱动模型，适用于远程串流与虚拟显示器。用于 prd.md 3.10 |
| T14 | 抓屏排除窗口 | https://developer.apple.com/documentation/screencapturekit/sccontentfilter/init(display:excludingwindows:) | 可创建"抓取整个显示器但排除指定窗口"的过滤器，macOS 12.3 起。用于 macOS 防窥路线 B |
| T15 | 网络唤醒 | https://en.wikipedia.org/wiki/Wake-on-LAN | 魔术包 6 个 0xFF 加 16 次 MAC，共 102 字节，通常 UDP 广播到端口 7 或 9。用于 prd.md 3.9 |
| T16 | Windows 卸载注册表项 | https://learn.microsoft.com/en-us/windows/win32/msi/uninstall-registry-key | `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\<产品>`，含 DisplayName、DisplayVersion、Publisher、UninstallString、InstallLocation（图标项 DisplayIcon 为通行做法，此文档未列）。用于 prd.md 3.1 |
| T17 | Gatekeeper"仍要打开" | https://support.apple.com/guide/mac-help/open-a-mac-app-from-an-unknown-developer-mh40616/mac | 系统设置 → 隐私与安全性 → 仍要打开 → 输入密码；按钮只在尝试打开后约一小时内可用。用于 prd.md 3.1 |
| T18 | SmartScreen"仍要运行" | https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation | 未签名应用显示"Windows 已保护你的电脑"，用户需选"仍要运行"；Windows 11 的智能应用控制可能直接拦截未签名文件（见风险）。用于 prd.md 3.1 |
| T20 | Sunshine 能否提供显示器与编码能力 | https://raw.githubusercontent.com/LizardByte/Sunshine/master/src/nvhttp.cpp、https://raw.githubusercontent.com/LizardByte/Sunshine/master/src/confighttp.cpp | `/serverinfo` 只有编码格式位掩码 `ServerCodecModeSupport`（H.264、HEVC、AV1 及 10 位、4:4:4 标志）与 `MaxLumaPixelsHEVC`，没有显示器列表、显示模式与刷新率；管理接口 `/api/*` 中也没有显示器或编码能力查询（`/api/config` 只返回配置文件值）。所以显示器由 desk-link 问系统，编码上限由 Sunshine 分支扩展探测。用于 prd.md 3.6、decisions.md 15 |
| T21 | Moonlight 默认码率算法 | https://raw.githubusercontent.com/moonlight-stream/moonlight-qt/master/app/settings/streamingpreferences.cpp | `getDefaultBitrate`：分辨率系数按像素数插值（360p 1、480p 2、720p 5、1080p 10、1440p 20、4K 40），帧率系数 ≤60 时为 fps/30，>60 时为 √(fps/60)×60/30，4:4:4 时分辨率系数乘 2，结果 ×1000 Kbps。用于 prd.md 3.6 默认码率 |
| T22 | 系统显示器接口 | https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-querydisplayconfig、https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-enumdisplaysettingsexw、https://developer.apple.com/documentation/coregraphics/cgdisplaycopyalldisplaymodes(_:_:) | QueryDisplayConfig 返回活动显示路径与模式，配合 DisplayConfigGetDeviceInfo 取显示器名称等信息；EnumDisplaySettingsEx 从 0 递增序号列出全部模式，含宽、高、刷新率；CGDisplayCopyAllDisplayModes 返回显示器支持的全部模式（Apple 页面抓取只拿到标题，内容按接口文档常识，实现时核对）。HDR 状态在 Windows 用高级色彩信息查询、在 macOS 用屏幕扩展动态范围能力，具体接口实现时查证 |
| T23 | 编码器能力查询 | https://developer.apple.com/documentation/videotoolbox/vtcopyvideoencoderlist(_:_:)、https://docs.nvidia.com/video-technologies/video-codec-sdk/13.0/nvenc-video-encoder-api-prog-guide/index.html | VideoToolbox 可列出编码器及其是否硬件加速（Apple 页面只拿到标题）；NVENC 提供 `NvEncGetEncodeCaps` 查询能力，但各厂商接口不同，所以采用试建编码会话的统一探测方式 |
| T19 | 串流延迟公开数据 | 未找到可信的一手测量 | Moonlight 统计叠加层（Ctrl+Alt+Shift+S）可显示主机处理、网络、解码延迟，但没有找到可引用的局域网实测数字。prd.md 的延迟目标是项目目标值，必须实测修正 |
| T24 | Windows DisplayConfig 与模式枚举 | https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-querydisplayconfig、https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-displayconfiggetdeviceinfo、https://learn.microsoft.com/en-us/windows/win32/api/wingdi/ns-wingdi-displayconfig_get_advanced_color_info、https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-enumdisplaysettingsexw | `QDC_ONLY_ACTIVE_PATHS` 只取活动路径，镜像显示器共享同一源，按 GDI 名去重；`DisplayConfigGetDeviceInfo` 请求类型 1、2、3、9 对应源名称、目标名称、首选模式、高级色彩信息；`advancedColorSupported` 直接映射为 HDR 支持；`EnumDisplaySettingsEx` 不加 `EDS_RAWMODE`，序号从 0 递增至返回 0。Windows 实现只做了交叉编译与 vet，未在真机运行。用于 docs/modules/core/display.md |
| T25 | macOS CoreGraphics 与 NSScreen | https://developer.apple.com/documentation/coregraphics/cgdisplaycopyalldisplaymodes(_:_:)、https://developer.apple.com/documentation/appkit/nsscreen/maximumpotentialextendeddynamicrangecolorcomponentvalue | `CGDisplayCopyAllDisplayModes` 带 `kCGDisplayShowDuplicateLowResolutionModes` 才列出高分屏的全部缩放模式；镜像从属显示器由 `CGDisplayMirrorsDisplay` 判断并跳过；名称取 `NSScreen.localizedName`；HDR 只能取到"潜在"动态范围，所以支持与开启取同一值。Apple 文档页面抓取只拿到标题，接口行为以本机实测为准。用于 docs/modules/core/display.md |
| T26 | Sunshine output_name 取值格式 | desk-link-sunshine 分支源码（提交 89be477e）：`src/video.cpp`、`src/display_device.cpp:932-948`、`src/platform/macos/display.mm:45-58`，及其依赖 libdisplaydevice 标签 v2026.1008.124543 的 `src/windows/win_display_device_general.cpp:86-110`、`src/windows/win_api_layer.cpp:564-602`、`405-431` | Windows 只接受 libdisplaydevice 的 `{uuid}` 设备 ID，传 `\\.\DISPLAYn` 会映射为空并静默回落默认显示器；设备 ID 由 EDID 与实例 ID 稳定部分做 SHA1 UUID 得到；macOS 直接传十进制 CGDirectDisplayID，解析失败回落主屏。本机阅读源码得出，未在 Windows 真机与 Sunshine 实际生成的 ID 对比。用于 decisions.md 30、docs/modules/host-service/hostinfo.md |
| T27 | moonlight-common-c 编码位 | moonlight-common-c 的 `SCM_*` 常量（具体文件未联网核对，来源为 docs/modules/host-service/hostinfo.md 调研依据） | `ServerCodecModeSupport` 位：H264 为 0x1，HEVC 为 0x100，HEVC_MAIN10 为 0x200，AV1_MAIN8 为 0x10000，AV1_MAIN10 为 0x20000，4:4:4 位忽略。用于 `sunshine.ParseCodecModeSupport`，见 docs/modules/host-service/hostinfo.md |
| T28 | moonlight-qt 串流命令行参数 | https://github.com/moonlight-stream/moonlight-qt/blob/master/app/cli/commandlineparser.cpp | `stream` 的 `--resolution <宽>x<高>`、`--fps`、`--bitrate`（Kbps）、`--video-codec`（auto、H.264、HEVC、AV1）、`--hdr` 与 `--no-hdr` 成对出现；本次环境无法联网重新核对源文件，`--video-codec` 取值写法与 `--hdr` 成对出现仍待真机确认。用于 docs/modules/desktop/moonlight.md 串流参数 |
| T29 | 控制端硬件解码查询 | Apple VideoToolbox 的 `VTIsHardwareDecodeSupported` 与 Microsoft Media Foundation 的 `MFTEnumEx` 接口文档（页面链接未联网核对，来源为 docs/modules/desktop/streaming.md 调研依据） | macOS 用 `VTIsHardwareDecodeSupported(CMVideoCodecType)` 依次检查 H.264、HEVC、AV1，AV1 的 FourCC 用字面值 `av01`；Windows 用 `MFTEnumEx(MFT_CATEGORY_VIDEO_DECODER, MFT_ENUM_FLAG_HARDWARE, 输入类型)`，调用方逐个 Release `IMFActivate` 并 `CoTaskMemFree` 数组。本机 macOS 实跑返回三种格式；Windows 只做了 `GOOS=windows go vet`，未在真机运行。用于 docs/modules/desktop/streaming.md |

### 执行方决定的数值
| 数值 | 决定 | 依据 |
| --- | --- | --- |
| 画质三档 | 高清 = 原生分辨率加最高共同帧率；均衡 = 低一级、不低于 1080p、最高 60 fps（默认）；流畅 = 再低一级、不高于 1080p、最高 60 fps | 档位随设备变化（设备主人要求）；均衡默认兼顾跨网直连的常见上行带宽 |
| 默认码率 | 沿用 moonlight-qt 默认码率算法，限制在 1 到 150 Mbps；均衡与高清同分辨率时取 60% | 见 T21；1080p60 = 20、1440p60 = 40、4K60 = 80 Mbps，与设备主人此前倾向的 15/30/60 同量级 |
| 中继码率上限 | 10 Mbps | 中继服务器面向众多用户共享，带宽有限；待实测后修正 |
| 高于原生分辨率 | 不提供，Windows 防窥虚拟显示器除外 | 放大不增加清晰度只增加开销；虚拟显示器本就要新建 |
| 能力变化推送 | 控制端 2 秒内更新可选项 | 切屏或插拔后用户立刻会看画质选项 |
| 自定义码率上限 | 150 Mbps | 设备主人此前确认；Moonlight 接受到 500 Mbps，远程桌面场景 150 已足够 |
| 端口候选 | 被控端 41989 起每次加 100 共 20 个（到 43889）；控制端回环 44989 起每次加 100 共 20 个（到 46889） | 避开 Sunshine 默认 47989 给用户自己的 Sunshine；全部派生端口 P-5 到 P+21 低于系统动态端口段 49152；两组区间不重叠；步长 100 保证 P-5 到 P+21 不跨组 |
| 链路刷新 | 每 5 秒读状态与测延迟，显示最近 3 次中位数 | 既能及时反映直连/中继切换，又不产生明显流量 |
| 配对锁超时 | 30 秒 | Moonlight 配对通常数秒完成，30 秒足够且不长时间阻塞下一个请求 |
| 临时码 | 6 位，成功连接后刷新，不按时间过期 | 电话报码时不因过期重来；安全靠本机确认与限速 |
| 输错限制 | 同一来源 5 次锁 5 分钟；全局 1 小时 20 次暂停连接码连接并刷新 | 6 位码共一百万种组合，此限速下暴力破解不可行 |
| 本机确认超时 | 30 秒按拒绝 | 足够在场的人点击，不在场时不让请求悬挂 |
| 固定密码 | 8 到 64 位，含字母与数字，argon2id 哈希存储 | 常见口令下限；固定密码用于无人值守，风险高于临时码 |
| 剪贴板 | 文本 1 MB、PNG 图片 16 MB，300 ms 去抖 | 覆盖日常文本与截图；更大内容用文件传输 |
| 文件传输 | 单次 1000 个文件，不限总大小但先查空间，不做断点续传 | 覆盖常见批量传输；断点续传复杂度高，1.0 不做 |
| 唤醒等待 | 120 秒，端口 9 与 7 各发一次 | 多数电脑从睡眠或关机唤醒到网络在线在两分钟内；7 与 9 是常用端口 |
| 防窥断开恢复 | 3 秒内恢复物理屏 | 避免网络断开后本地一直黑屏 |
| 连接记录 | 180 天或 5000 条 | 足以回溯半年内的异常访问，本地占用很小 |
| 更新检查 | 每 24 小时及每次启动 | 不频繁请求 GitHub，又能在一天内发现新版本 |
| macOS 删除后清理等待期 | 60 秒，之后查找废纸篓外的副本再清理 | 覆盖误删后立即放回的时间；用 Spotlight 查副本排除"只是移动了位置"，所以等待期不需要很长 |
| Moonlight 独立配置目录 | 目录为 `<用户配置目录>/DeskLink/moonlight`，里面放空文件 `portable.dat`，并把它设为 Moonlight 进程的工作目录 | 目的是不读写用户自己安装的 Moonlight 配置；做法依据 moonlight-qt 的便携模式约定（工作目录里有 `portable.dat` 时配置保存在该目录），此约定本次没有联网核对上游源码，实现在 `apps/desktop/internal/moonlight/moonlight.go`，是否生效以真机实测为准，见下方待实测与 `test_cases/desktop/manual/same_account_auto_pair.md` M-012 |
| 配对 PIN 由控制端服务生成 | 控制端 desk-link 服务用 `crypto/rand` 生成 4 位数字（补零），连同回环地址在 `ConnectDevice` 返回，未配对时才生成 | Moonlight `pair --pin` 要求控制端自己持有 PIN；放在服务而不是界面，是因为 PIN 要同时交给 `PairDevice` 转交被控端，界面与命令行共用一份逻辑；实现见 `apps/host-service/internal/connection/pin.go`，格式要求见 T2 |
| 待配对请求只取基线之后新出现的最后一个 | RequestSession 时被控端记录 Sunshine 里已有的 pairing_id 作为该会话的基线；被控端轮询 `GET /api/pin`，取不在基线且没提交过的最后一个 `pairing_id`，提交前先记录，最多保留 64 个；基线缺失时把拿锁后第一次成功查询的结果作为基线 | 所有控制端经转发后在 Sunshine 看来都来自 127.0.0.1，无法按来源区分；控制端并发启动 Moonlight pair 与 PairDevice，PairDevice 往往先到，Sunshine 里留着上一次放弃的请求时，拿锁后立即查询只会看到旧请求，PIN 会提交给它；基线必须在 Moonlight 启动之前记录，而 ConnectDevice 返回之后控制端才启动 Moonlight，所以放在 RequestSession，不改 proto 与控制端；拿锁时记录基线会把先到的新请求当成旧请求导致超时，所以不采用；实现见 `apps/host-service/internal/pairing/pairing.go`，用例 PR-005、PR-006、PR-018 至 PR-029，回归用例 RG-STALE-001 至 RG-STALE-005 |
| 串流应用名 Desktop | `moonlight stream <地址> Desktop` | 与 Sunshine 默认应用列表里的桌面应用同名；Sunshine 分支改了应用名时需要同步 `moonlight.DefaultAppName`，真机实测时确认能按此名启动 |
| Wails v3 服务生命周期与打开浏览器 | `DeskService` 实现 `ServiceStartup(ctx, application.ServiceOptions) error` 与 `ServiceShutdown() error`；事件经 `app.Event.Emit(name, payload)` 推送，浏览器经 `app.Browser.OpenURL(url)` 打开，二者由 `cmd/desklink/main.go` 的 `appBridge` 在应用创建后接入 | 依据 Wails v3.1.0 源码：`pkg/application/services.go` 的 `ServiceStartup`、`ServiceShutdown` 接口说明（启动按注册顺序，ctx 在关闭前取消，关闭按相反顺序，且已启动的服务必收到关闭通知）；`pkg/application/event_manager.go` 的 `Emit`；`pkg/application/browser_manager.go` 的 `OpenURL`，macOS 下由 `internal/browser/browser_darwin.go` 执行 `open <地址>`，不限制协议，所以 `x-apple.systempreferences:` 地址可用；`internal/generator/collect/service.go` 的忽略名单包含 `ServiceStartup`，生命周期方法不会生成前端绑定。macOS 系统设置隐私页地址取 `Privacy_ScreenCapture` 与 `Privacy_Accessibility`，真机是否直达对应页面待实测 |

## 待实测（M? 实测后修正）
- 串流延迟目标：Windows 被控 15 ms、macOS 被控 25 ms，以及端到端延迟的首轮基线。
- 自动配对耗时（首次 8 秒、再次 4 秒）与成功率。
- 切换显示器、中继降档时重启串流的黑屏时长（目标 5 秒内）。
- Tailscale 官方中继的实际可用带宽，决定中继码率上限 10 Mbps 是否要调整。
- Sunshine 分支编码上限探测的耗时与准确性（试建会话的组合是否足够，是否会误判）。
- 千兆局域网文件传输速度目标 50 MB/s。
- macOS 防窥开关生效时间（2 秒）与对延迟的影响（2 ms）。
- Windows 防火墙对 tsnet 打洞流量的行为：是否需要为 DeskLink 程序加入站规则才能直连。
- Moonlight 修改主机地址（端口变化）后是否保持配对：回环端口被占用换端口后，Moonlight 是否仍认为已配对，对应 `test_cases/desktop/manual/same_account_auto_pair.md` M-010。
- Moonlight 独立配置目录：`portable.dat` 加工作目录是否让 Moonlight 使用 DeskLink 自己的配置、是否不影响用户自己的 Moonlight，两个平台分别验证，对应同一文档 M-012；结论写回本文件并修正 `docs/modules/desktop/moonlight.md`。
- Windows 11 智能应用控制开启时，未签名安装器是否被直接拦截，以及对应的引导文案。
- desk-link-sunshine 服务入口 `sunshinesvc.exe` 与配置参数在 Sunshine 分支中的实际形式，决定 `ServiceSpec.BinaryPath` 与 `Args` 的取值。
- 按程序放行的入站规则能否消除 tsnet 首次监听时的 Windows 防火墙弹窗（安装时已创建规则的前提下，用未放行与已放行两种状态各测一次首次启动）。
- `LaunchUnelevated` 在 UAC 提权账号与登录账号不同时的行为：桌面 Shell 属于登录用户，预期以登录用户启动，需在标准用户经管理员账号提权的场景实测；同时实测 `FindWindowSW` 经 IDispatch 调用是否可用，以及带参数时没有 explorer.exe 退回路径的影响。
- `winsys` 在真实 Windows 上的全部集成用例（`winsys_windows_test.go` 与 `winservice_windows_test.go`）：本次只在 macOS 上做了 Windows 交叉编译与 go vet，没有在 Windows 上实跑。

- macOS 上 root 服务能否用 `tccutil reset` 清除指定应用的屏幕录制与辅助功能授权记录。
- 守护进程下 CoreGraphics 是否可用：被控端 host-service 以 LaunchAgent 或 LaunchDaemon 运行、无人登录或锁屏时，`display.List` 能否取到显示器、`NSScreen` 名称与 HDR；取不到时返回空切片。确认方法：真机无人登录与锁屏状态下读取 `GetHostInfo`。
- 切换显示器 5 秒恢复：`SwitchDisplay` 重启 Sunshine 后，从点击到串流画面恢复是否在 5 秒内，含端口组变化时转发重建的耗时。确认方法：两台真机各测 3 次，记录从调用到画面恢复的时间。
- 中继下重新协商黑屏时长：会话中直连变中继触发 `Restream` 时，Moonlight 重新协商到画面恢复的黑屏时长是否可接受。确认方法：用 Tailscale 强制中继的环境，记录降档重新串流的黑屏秒数。
- 编码器能力文件由 Sunshine 分支产出：`desklink-encoder-capabilities.json`（版本 1，limits 含宽、高、帧率）的写入方在 Sunshine 分支，本仓库只读取并在缺失时降级为 4K 60 fps。确认方法：Sunshine 分支接入后，在 NVIDIA、AMD、Intel 与 Apple 芯片机器上检查文件内容与降级日志。

## 调查记录：launchctl 权限（T1 macdeploy）
- 2026-12-05 在 macOS 26（Darwin 25.5.0）用普通用户（uid 501）实测：`launchctl print system/com.apple.syslogd` 退出码 0 并输出 `state = running`；`launchctl print system/com.desklink.core`（未加载）退出码 113，输出 `Could not find service "com.desklink.core" in domain for system`。
- 结论：普通用户可以查询 system 域服务，不会被权限拒绝，`QueryStatus` 直接用 `launchctl print system/<label>` 的退出码判断服务是否加载，不需要改用 `launchctl list`。
- 局限：`print` 退出码 0 只说明服务已加载，不说明进程在运行；"已加载但进程已退出"的情况由服务自己的 KeepAlive 处理，部署页不区分。

## 调查记录：TCC 权限检测、系统设置深链与管理员授权（T4 desktop setup）
- 屏幕录制：`CGPreflightScreenCaptureAccess()`（CoreGraphics，macOS 10.15 起）只返回当前进程是否已获授权，不弹系统框；`CGRequestScreenCaptureAccess()` 才会弹框，本项目不用。依据：本机 SDK 头文件 `CoreGraphics.framework/Headers/CGWindow.h:295` 声明 `bool CGPreflightScreenCaptureAccess(void) API_AVAILABLE(macos(10.15))`，cgo 编译与调用通过；函数不弹框的行为来自 Apple 文档，未单独在未授权环境验证。
- 辅助功能：`AXIsProcessTrusted()`（ApplicationServices，HIServices 子框架）只检测不弹框；`AXIsProcessTrustedWithOptions` 带 `kAXTrustedCheckOptionPrompt` 才会弹框，本项目不用。
- 系统设置深链：`x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture` 与 `?Privacy_Accessibility`，用 `open` 打开。这两个深链来自 Apple 文档与社区通行用法，macOS 13 起系统设置界面改版后是否仍直达对应页面、macOS 26 上的跳转效果均未在本机验证，见待实测。
- 管理员授权：`osascript -e 'do shell script ... with administrator privileges'` 弹出系统密码框，命令以 root 运行；用户点取消时 osascript 以退出码 1 结束，stderr 形如 `execution error: User canceled. (-128)`，据此识别取消。2026-12-05 本机用 `osascript -e 'error "User canceled." number -128'` 复现该输出与退出码 1；真实授权框点取消的输出未在本机点击验证。`quoted form of` 负责把路径按 shell 规则加引号，AppleScript 字符串层只需转义反斜杠与双引号。
- 本次实现于 2026-12-05 在 macOS 26（Darwin 25.5.0）本机编译运行 cgo 检测函数，单元测试断言两项返回 granted 或 missing；osascript 与 open 只在假 Runner 下验证参数，未在测试中真实执行。

## 待实测（T4 desktop setup）
- Sunshine 以 LaunchDaemon 运行时，屏幕录制与辅助功能授权被系统归到 Sunshine 还是 DeskLink.app，桌面应用的检测结果能否代表被控端实际状态；若不一致，需改为检测 Sunshine 或由服务回报。
- 未签名应用更新后，`CGPreflightScreenCaptureAccess` 与 `AXIsProcessTrusted` 是否立即返回 false（无需重启应用）。
- 系统设置深链在 macOS 26 上是否仍直达对应页面。
## 调查记录：卸载监视与清理（T2 appwatch 与 cleanup）
- mdfind：2026-12-05 在 macOS 26.5.1 用普通用户实测，`mdfind 'kMDItemCFBundleIdentifier == "com.apple.finder"'` 退出码 0 并返回 `/System/Library/CoreServices/Finder.app`；`com.desklink.app` 查询退出码 0 且无输出（本机未安装）；`mdutil -s /` 显示索引已开启。结论：未命中不是错误，退出码 0 加空输出按"没有副本"处理。
- mdfind 以 root 运行：未验证，缺少 root 执行条件。确认方法：在已部署的机器上用 `sudo mdfind 'kMDItemCFBundleIdentifier == "com.desklink.app"'` 对比普通用户的结果。设计上不依赖它：mdfind 失败或无结果时，`SystemCopyFinder` 仍始终扫描 `/Applications` 与每个用户的 `~/Applications`，所以 root 下 Spotlight 不可用只会少找到外置盘等位置的副本。
- 监视方式选择 kqueue 而不是 FSEvents：kqueue 用 `golang.org/x/sys/unix` 即可实现，不需要 cgo 与 CoreServices，交叉编译与测试都简单；FSEvents 需要 cgo 与运行循环。kqueue 对目录只报告"目录内容变化、目录自身被删除或重命名"，不报告具体文件名，所以信号只用来触发一次重新检查，具体判断仍读磁盘。实测（`go test ./internal/appwatch -run Kqueue -v`）删除应用包与在父目录创建应用包后信号在测试计时精度内（0.00s）到达。
- kqueue 的已知局限：已打开的目录描述符指向旧 inode，应用包被放回时是新 inode，所以每次状态回到 watching 或 Rewatch 后都会重新打开并监视；父目录被删除或不存在时没有事件，由 10 秒轮询兜底。启动时与轮询都会检查，所以关机期间被删除也不会漏掉。
- pkill：`man pkill` 写明退出码 0 为匹配到进程、1 为没有匹配、2 为参数错误，所以无匹配的 1 视为成功，其他退出码计入失败。
- launchctl bootout：2026-12-05 用普通用户（uid 501）对不存在的 `system/com.desklink.nonexistent` 实测，输出 `Boot-out failed: 1: Operation not permitted`，退出码 1，说明非 root 下"未加载"与"无权限"无法区分，退出码 1 因此按失败处理。root 下服务不存在时的退出码未验证，代码按退出码 3、113 或 stderr 含 `Could not find`、`No such process` 视为未加载，确认方法：在 root 下对不存在的标签执行 `launchctl bootout system/com.desklink.nonexistent` 并记录退出码与 stderr。
- tccutil reset：`man tccutil` 说明 `tccutil reset <服务> [<bundle_id>]` 只重置指定应用，服务名 `ScreenCapture` 与 `Accessibility` 的 root 下实际效果未验证，原因：本次未在有授权记录的机器上以 root 执行。确认方法：已授权的 DeskLink 部署机上以 root 执行两条命令后查看系统设置的屏幕录制与辅助功能列表。代码按 PRD 约定处理为失败只记日志、不计入失败步骤、不阻止移除自身。
- Info.plist 解析：只支持 XML 格式。二进制 plist 无法解析时，应用在位判定按"在位"处理，避免误删；Spotlight 返回的副本同样接受；目录扫描得到的副本拒绝。Wails 生成的 Info.plist 是 XML，如打包流程改为二进制格式，需要补充解析。

## 调查记录：前端 @wailsio/runtime 版本（T5 desktop frontend）
- 依赖 `@wailsio/runtime` 固定为 3.1.0（`apps/desktop/frontend/package.json`，锁文件记录来源 registry.npmjs.org 的 3.1.0 压缩包），与 `apps/desktop/go.mod` 中 `github.com/wailsapp/wails/v3 v3.1.0` 一致；npm 包自带的 package.json 写明 repository 目录为 wails 仓库 `v3/internal/runtime/desktop/@wailsio/runtime`，与 Go 端同源发布。
- `Call.ByName(methodName: string, ...args)` 在 3.1.0 的类型声明（`types/calls.d.ts`）中存在，方法名格式为 `package.struct.method`，T4 文档的完整绑定名即按此格式给出；调用失败时 Promise 拒绝，Go 返回的 error 文本在拒绝对象的 message 中。
- 该包导入时执行 `window._wails = window._wails || {}`（`dist/calls.js:16`），所以运行环境判断不能在静态导入该包之后再检测 `window._wails`；`wails.ts` 改为首次调用时动态导入。
- 2026-12-05 在本机用 vitest 模拟 `Call.ByName` 验证了绑定全名与参数；真实 Wails 窗口内的调用、取消授权时拒绝对象 message 是否恰为"已取消管理员授权"，未在真实窗口验证。

## 调查记录：Wails 运行环境检测时机（T5 desktop frontend）
- Wails v3.1.0 在 macOS 上于 `WebViewDidFinishNavigation` 钩子里注入 runtime.Core（`pkg/application/webview_window_darwin.go:1449-1454`），其中才执行 `window._wails=window._wails||{}`（`internal/runtime/runtime.go:9`），晚于 Vite 模块脚本执行，所以模块加载时检测 `window._wails` 在真实 macOS 窗口中恒为 false。
- WebView 创建时就注册了名为 external 的脚本消息通道（macOS `webview_window_darwin.go:193`，Linux `linux_cgo.go:1152`），页面脚本执行前 `window.webkit.messageHandlers.external` 已存在；Windows 对应 `window.chrome.webview`。
- `@wailsio/runtime` 的 Call 默认走 fetch 传输（`dist/runtime.js:105-127`），不依赖 `window._wails.invoke`，所以先于注入调用也可工作。
- 处理：`services/index.ts` 的 `deskSetupSource` 改为每次调用时重新检测（`window._wails`、`window.webkit.messageHandlers.external`、`window.chrome.webview` 任一存在即选 Wails 实现）。

## 待实测（T5 desktop frontend）
- `Deploy` 取消授权时前端收到的错误文案是否恰为"已取消管理员授权"，需在真实窗口验证。
- macOS 未签名应用切换到系统设置后返回，window focus 事件是否稳定触发（兜底为每 2 秒轮询）。

## 调查记录：自动更新（T1 updater）
- GitHub `GET /repos/{owner}/{repo}/releases/latest` 返回最新的已发布、非草稿、非预发布 Release，没有 Release 时返回 404（依据 GitHub REST 文档，本次未实际请求线上仓库，单元测试用 httptest 模拟）。未认证请求有每小时 60 次的限额，每 24 小时一次远低于限额；403 与 429 在代码里提示"请求过于频繁"。
- 请求只带通用 User-Agent `DeskLink-Updater` 与 Accept 头，不带版本、设备或令牌信息，符合"不做遥测"（决定 10）。
- macOS 挂载与替换命令参考 `man hdiutil`（`attach -nobrowse -readonly -mountpoint`）与 `man ditto`；AppleScript 取消授权的输出沿用 T4 的 `-128` 判断。2026-12-07 只在假执行器下验证命令参数与顺序，未真实挂载 DMG。

## 待实测（T1 updater）
- Windows：真机上 `desklink-setup --silent` 只出现一次 UAC，覆盖安装后桌面应用被重新启动，失败时回滚并启动旧版本，下次启动提示"上次更新没有完成"。
- macOS：真机上 osascript 一次授权内完成 pause-watch、替换、resume-watch，更新后应用重新打开并进入"更新后重新授权"流程；`stat -f '%u:%g'` 与 `chown -R` 对 `/Applications` 下应用包属主的还原效果。
- macOS：应用包替换期间正在运行的旧进程退出是否稳定，`open -n` 延迟 1 秒是否足够。
- 真实 Release 上传 `SHA256SUMS` 与安装包后端到端更新一次，确认文件名约定与发布流程一致。

## 调查记录：Sunshine 服务模式（T1 core/sunshine）
- launchd 启动用 `launchctl kickstart system/<label>`，服务未加载时先 `launchctl bootstrap system <plist>`；停止用 `launchctl kill SIGTERM system/<label>` 并轮询 `launchctl print` 的 `pid = N` 行。未加载判定复用 `macdeploy.IsServiceNotLoaded`（退出码 3、5、113 与两段 stderr 文本）。2026-12-07 只在假 runner 下验证了命令参数与顺序，没有在真实 launchd 上执行。
- Windows 实现使用 `golang.org/x/sys/windows/svc/mgr`（`Connect`、`OpenService`、`Query`、`Start`、`Control(svc.Stop)`），`golang.org/x/sys` 由 indirect 改为 `packages/core/go.mod` 的直接依赖。本机是 macOS，只做了 `GOOS=windows GOARCH=amd64 go vet ./...`，没有在真实 Windows 服务上运行。

## 待实测（T1 core/sunshine 服务模式）
- macOS：真机上 `kickstart` 对已运行服务是否保持不重启、`bootstrap` 对已加载服务的返回码，以及 `launchctl print` 输出的 `pid = N` 行格式在目标系统版本上是否一致。
- 已解决：sunshine plist 已由部署侧改为 `RunAtLoad`、`KeepAlive` 均为 false，`kill SIGTERM` 后不会被 launchd 拉起，与手动启动模型一致，依据 `packages/core/macdeploy/plist.go` 的 `BuildSunshinePlist`（调用 `writeDaemonEntries(..., logFile, false)`）与 `plist_test` 的 IsFalse 断言。
- 已确定：服务模式下 `--creds` 由 desk-link 的 Manager 在每次启动服务前执行，顺序为停止残留、执行 `--creds`、启动服务，依据 `packages/core/sunshine/manager.go` 的 `startService`（约 445-457 行）；`BinaryPath` 为空时跳过，管理接口会无法鉴权。真机上服务读取该状态文件的效果仍需随 Windows 与 macOS 联调确认。
- Windows：真机上 `sunshinesvc.exe` 服务从 Stopped 到 Running 的耗时是否在默认 StartTimeout 30 秒内，Stop 后 `sunshine.exe` 是否随服务一起退出。

## 交付记录
暂无。

## 调查记录：sunshinesvc 参数转交与上游压缩包结构（T4 installer，2026-12-07）
- 已核实（2026-12-08，依据见下方 devtest-fixes T2 调查记录）：sunshinesvc.exe 不把命令行参数转交给 sunshine.exe，`CreateProcessAsUserW` 的命令行只有程序名 `Sunshine.exe`。原记录：本次环境拒绝了对 raw.githubusercontent.com 的下载请求，没有读到上游 `tools/sunshinesvc.cpp`，也没有下载 Sunshine-Windows-AMD64-lite.zip（v2026.914.233613）与 moonlight-qt v6.2.0 便携包，所以 moonlight-qt 便携包的目录结构未确认。
- 部分确认：本机另一个会话的临时目录里有一份 `Sunshine-Windows-AMD64-lite.zip`（38060196 字节，条目日期 2026-09-15，文件名不含版本，无法证明就是 v2026.914.233613），`unzip -l` 列表显示：全部内容在顶层目录 `Sunshine/` 下，`Sunshine/sunshine.exe` 在该目录根，`Sunshine/tools/` 下有 `audio-info.exe`、`dxgi-info.exe`、`sunshinesvc.exe`，根目录没有 `sunshinesvc.exe`，另有 `assets/`、`scripts/`、`zlib1.dll`。因此 `-sunshine-dir` 要指向解压出的 `Sunshine` 子目录，而不是压缩包解压位置；本次未执行其中任何程序。
- 已核实（不转交成立）：`desk-link-sunshine` 服务参数里的 sunshine.conf 路径从未传到 sunshine.exe，Sunshine 读的是自己目录下 `config\sunshine.conf`，desk-link 写入的端口、凭据与只监听回环地址的设置全部不生效；已改为服务不带参数，conf 的目标位置为 `<sunshine.exe 目录>\config\sunshine.conf`，desk-link 经 `daemon.Options.SunshineConfigFile`、`sunshine.Options.ConfigFile` 与 `Layout.WithConfigFile` 写到该位置，见 `docs/decisions.md` 第 32 条。
- 已核实（按自身所在目录定位成立）：sunshinesvc.exe 把当前目录设为自身路径去掉文件名与所在目录后的目录，再以相对名 `Sunshine.exe` 启动；它放在 `sunshine\` 根目录时当前目录变成安装根目录，找不到 Sunshine.exe。已改为安装到 `sunshine\tools\sunshinesvc.exe`，去掉两级后正是 `sunshine.exe` 所在目录，与上游压缩包的 `tools\` 布局一致。
- 已执行的确认方法：读上游分支 `tools/sunshinesvc.cpp`、`src/platform/windows/misc.cpp`、`src/config.cpp`，行号见下方 devtest-fixes T2 调查记录；真机 `sc start desk-link-sunshine` 后 session 1 出现 sunshine.exe 与 30 秒健康检查仍需手工实跑，步骤见 `test_cases/installer/manual/windows_sunshine_service_launch.md`。
- 已做的兼容（2026-12-08 更新）：`desklink-bundle` 统一把 sunshinesvc.exe 登记到 `sunshine/tools/sunshinesvc.exe`，`-sunshine-dir` 下 `tools\` 与根目录两处来源都接受，两处都有时以 `tools\` 为准，根目录来源不再在包内 `sunshine/` 根目录留一份；两处都没有时报错并写明查过的路径。`-moonlight-dir` 仍要求根目录直接有 Moonlight.exe，便携包若多一层顶层目录，需把该子目录作为参数传入。
- 推荐版本已写入 `desklink-bundle -h` 与 `docs/modules/installer/payload.md`：Sunshine LizardByte v2026.914.233613（Sunshine-Windows-AMD64-lite.zip）、Moonlight moonlight-qt v6.2.0。
## 调查记录：sunshinesvc 查找 sunshine.exe 与参数转交（devtest-fixes T2，2026-12-08）
- 依据源码：`/Library/CodeProject/desk-link-sunshine`（Sunshine 分支，提交 89be477e），只读源码，没有执行任何程序。
- 工作目录：`tools/sunshinesvc.cpp:378-390` 的 `main` 取 `GetModuleFileNameW` 得到的路径，循环两次（382 行）各去掉最后一级，再 `SetCurrentDirectoryW`（388 行）；注释（379 行）写明去掉的是文件名和最后一个文件夹。sunshinesvc.exe 在 `sunshine\tools\` 下，工作目录就是 `sunshine\`。
- 启动方式：`tools/sunshinesvc.cpp:298` 为 `CreateProcessAsUserW(console_token, L"Sunshine.exe", nullptr, ...)`，应用名为相对名、命令行为空，靠当前目录查找 `Sunshine.exe`，服务参数（`ServiceMain` 收到的 argv）没有任何转交。`main` 唯一识别的参数是 `--terminate <pid>`（373 行），用于向 Sunshine 发送 Ctrl-C。
- 配置位置：`src/platform/windows/misc.cpp:168-172` 的 `appdata()` 为 `sunshine.exe` 所在目录下的 `config`；`src/config.cpp:883` 把默认 `config_file` 设为 `appdata()/sunshine.conf`，`src/config.cpp:2099-2104` 在不存在时创建 `config` 目录与空 conf。所以无参数启动的 Sunshine 读 `<sunshine.exe 目录>\config\sunshine.conf`。
- 结论：旧布局下 sunshinesvc.exe 在 `sunshine\` 根目录，工作目录变成安装根目录，`Sunshine.exe` 找不到，服务 Args 里的 conf 路径即使存在也不会被使用。修正见 `docs/decisions.md` 第 32 条。
- 未确认：真实 SCM 启动后 session 1 出现 sunshine.exe、30 秒内健康检查通过，需要 Windows 真机，步骤见 `test_cases/installer/manual/windows_sunshine_service_launch.md`。
- 已验证（自动测试）：`sunshineLaunch.ConfigFile` 经 `buildDefaultOptions`、`hostStream.createInstance` 传给 `sunshine.NewManager`，Manager 用 `Layout.WithConfigFile` 生成布局；服务模式启动时 conf 写在覆盖路径，状态与凭据文件仍在数据目录，见 `TestCreateInstanceWritesWindowsServiceConfigToSunshineExeDirectory`、`TestServiceModeWritesConfigToConfigFileOverride`。
## 调查记录：Sunshine.app 可执行文件名（T2 macOS 内置 Sunshine.app）
- 未确认：2026-12-07 计划下载 LizardByte/Sunshine v2026.914.233613 的 `Sunshine-macOS-arm64.dmg`，用 `hdiutil attach -nobrowse -readonly` 挂载后执行 `plutil -extract CFBundleExecutable raw -o - /Volumes/<卷名>/Sunshine.app/Contents/Info.plist` 读取，但当前执行环境拒绝了 `gh release view` 与 `curl` 的网络请求，没有取得 DMG，也没有实跑上述命令，所以没有任何命令输出可作依据。
- 暂定值：`macdeploy.SunshineExecutableName = "sunshine"`，来源是对上游构建目标名的推测，不是查证结果。
- 降级方案（已实现）：部署时先检查 `Sunshine.app/Contents/MacOS/sunshine` 是否存在，不存在则执行 `plutil -extract CFBundleExecutable raw -o - <Info.plist>` 取实际名称，经 `Layout.WithSunshineExecutable` 写入 Sunshine plist；名称为空、含 `/` 或对应文件不存在时返回 `ErrSunshineExecutableMissing`，该检查位于停止旧服务之前。
- 确认方法：在可联网的 macOS 上执行 `hdiutil attach -nobrowse -readonly -mountpoint <空目录> Sunshine-macOS-arm64.dmg` 后读取上面的 `CFBundleExecutable` 并 `ls Sunshine.app/Contents/MacOS`，把输出写回本节，必要时修改 `SunshineExecutableName` 与 `docs/modules/core/macdeploy.md`。
- 其他未验证项：DataDir/bin/Sunshine.app 整包复制后在真实机器上 `codesign --verify --deep --strict` 是否通过，以及 root 以 LaunchDaemon 方式启动公证应用包内可执行文件是否被 Gatekeeper 拦截，本次只用假 Sunshine.app 验证了符号链接、权限与目录结构被保留。

## 2026-12-07 desk-link 服务自动定位内置 Sunshine
- 根因：`DefaultOptions` 只在设置 `DESKLINK_SUNSHINE_BIN` 时启用 Sunshine，LaunchDaemon plist 与 Windows 服务都不设置该变量，安装或部署后的被控端没有 Sunshine 与自动配对。
- 修复：按平台自动定位，规则与优先级见 docs/modules/host-service/overview.md；复现测试见 `test_cases/host-service/regression/sunshine_auto_locate.md`。
- 未验证：Windows 安装目录下 `sunshine\sunshine.exe` 的存在以及 macOS 已部署后 `launchctl` 实际拉起 Sunshine 的端到端效果，本次只用注入的路径与假服务控制验证了定位与选项透传。

## 第三方组件固定版本（M1 集成 T6，2026-12-07）
| 组件 | 上游 | 版本 | 文件 |
| --- | --- | --- | --- |
| Sunshine | LizardByte/Sunshine | v2026.914.233613 | macOS `Sunshine-macOS-arm64.dmg`，Windows `Sunshine-Windows-AMD64-lite.zip` |
| Moonlight | moonlight-stream/moonlight-qt | v6.2.0 | macOS 使用官方 `Moonlight.app`，Windows 使用便携包 |

- 查证结论不在此重复：Windows 压缩包结构与 `sunshinesvc.exe` 参数转交见上文"调查记录：sunshinesvc 参数转交与上游压缩包结构（T4 installer，2026-12-07）"，macOS `Sunshine.app` 可执行文件名见"调查记录：Sunshine.app 可执行文件名（T2 macOS 内置 Sunshine.app）"，服务模式的 launchd 与 SCM 行为见"调查记录：Sunshine 服务模式（T1 core/sunshine）"。
- 未确认：以上两个版本的实际下载包未在本任务内取得，T2 与 T4 记录的环境都拒绝了网络请求；版本号来自任务约定，不是本次下载核对的结果。确认方法：在可联网机器上下载两个文件，核对 `Sunshine-macOS-arm64.dmg` 内 `Sunshine.app` 的 `CFBundleShortVersionString` 与压缩包文件名，把输出补写到本节。
- 服务模型取舍见 `docs/decisions.md` 第 29 条。

## 待实测项：被控开关停启 Sunshine 与连接记录（T1 host-security-settings，2026-12-08）
- 未验证：关闭被控开关后 `sunshine.Manager.Stop` 再 `Start` 在 macOS LaunchDaemon 与 Windows 服务模式下的耗时与端口组是否变化，本次只用假实例验证了调用顺序、会话 1 秒内结束与转发重建。确认方法：真机开启被控后会话中关闭开关，记录会话结束与 Sunshine 进程消失的时间，再开启后核对转发端口与实际端口组一致。
- 未验证：被控端 `RequestSession` 记录的链路类型依赖 `tailnet.LinkMonitor` 的 5 秒快照，快照里没有对端时链路为 UNSPECIFIED，界面应显示为空而不是直连。确认方法：真机同账号连接后读取 `ListConnectionRecords` 的 `link` 与 `region_name`。
- 未确认：服务异常退出后残留的进行中记录按 NETWORK_LOST 结束且时长为 0，PRD 没有规定这种记录的展示，界面可显示"时长未知"。

## 待实测项：权限引导、提示条与连接记录页（T5 host-security-settings，2026-12-08）
- 未验证：权限引导在真机 macOS 上的完整流程。单元测试用假检测结果模拟"两项变为已授权"，没有走真实的系统设置授权与窗口焦点回切。确认方法：真机缺权限时打开本机卡片开关，按提示在系统设置勾选两项后回到 DeskLink，观察引导自动关闭且开关变为开启。
- 未验证：`/control-banner` 页面 `--wails-draggable: drag` 在 Wails 无边框窗口内是否整条可拖动、断开按钮是否不触发拖动。单元测试只核对样式声明。确认方法：Go 侧创建提示窗口后真机拖动整条与点击断开。
- 未验证：连接记录页与 `ListConnectionRecords` 的真实联调。单元测试用假 `fetch` 核对请求体与枚举转换。确认方法：真机产生一次成功与一次密码错误的连接后打开 `/records`，核对时间、链路与时长。
- 未确认：protojson 在 Connect JSON 下省略默认值，`isLanConnectAllowed` 为 false 时字段缺失，前端按缺省 false 解析；若 host-service 配置了输出默认值则两种写法都能解析。确认方法：抓取 `GetConnectCodeInfo` 响应体。
## 调查记录：Sunshine --creds 工作目录与 assets 查找方式（devtest-fixes T1，2026-12-08）
- 现象：`sunshine <conf> --creds <用户名> <密码>` 在 `file_apps` 不存在时输出 `Failed to apply config` 但退出码为 0，`credentials_file` 没有生成，之后子进程模式启动时替身与真实 Sunshine 都读不到凭据。
- 依据：分支 `/Library/CodeProject/desk-link-sunshine` 的 `src/config.cpp:1860-1868` 在 `file_apps` 不存在时执行 `fs::copy_file(SUNSHINE_ASSETS_DIR "/apps.json", stream.file_apps)`，复制失败抛出文件系统异常，由上层打印 `Failed to apply config`。`SUNSHINE_ASSETS_DIR` 是编译期字符串，经 `cmake/compile_definitions/common.cmake:202-205` 写入编译定义，没有定义时默认 `assets`（`common.cmake:53-54`），因此按进程工作目录解析。
- macOS .app 构建：`cmake/compile_definitions/macos.cmake:8-10` 把 `SUNSHINE_ASSETS_DIR_DEF` 设为 `../Resources/assets`，相对 `Sunshine.app/Contents/MacOS`（可执行文件目录）解析为 `Contents/Resources/assets`，所以工作目录取可执行文件目录即可，不需要改成 `Contents/Resources`。Homebrew 构建（`macos.cmake:5-6`）用安装前缀绝对路径，不受工作目录影响。
- Windows：`cmake/compile_definitions/windows.cmake` 没有覆盖该变量，`unix.cmake:8-9` 的前缀拼接只对非 Apple 的 unix 生效，保持默认 `assets`；`cmake/packaging/windows.cmake:46-48` 把 assets 安装到 `sunshine.exe` 同级的 `assets` 目录，工作目录取可执行文件目录即可。
- 主进程同样受影响：`src/confighttp.h:26` 的 `WEB_DIR`、`src/process.h:30` 的默认应用图片、`src/process.cpp:612,623` 的应用图片、`src/platform/windows/display_vram.cpp:39` 的着色器目录都按同一相对路径读取，所以 `spawn` 的工作目录一并改为可执行文件目录；conf 中的路径（`credentials_file`、`file_apps`、`log_path`、证书）均为绝对路径，不依赖工作目录。
- 未验证：上游发布包（LizardByte v2026.914.233613 的 `Sunshine.app` 与 Windows lite 压缩包）的编译定义没有读取，上述结论来自本仓库依赖的分支源码；确认方法：真机在 `Contents/MacOS` 之外的目录执行 `Sunshine.app/Contents/MacOS/sunshine <conf> --creds u p`，确认 `credentials_file` 生成。

## 调查记录：文件日志与 core.log 中 MallocStackLogging 提示（devtest-fixes T4，2026-12-08）
- 日志现状：`apps/host-service/cmd/desk-link/main.go` 与 `apps/desktop/cmd/desklink/main.go` 原先只写 stderr。Windows 服务没有 stderr 去处，`C:\ProgramData\DeskLink\logs` 为空；macOS 由 plist 的 `StandardErrorPath` 写入 `core.log`，没有轮转。现改为 run 模式写 `desk-link.log`、桌面应用写 `desklink.log`，均 5 MiB 轮转保留 3 个备份，设计见 `docs/modules/core/logging.md`。
- MallocStackLogging 来源核查：在仓库内搜索 `MallocStackLogging`、`MALLOC_STACK` 与 `EnvironmentVariables` 均无命中；`BuildCorePlist` 与 `BuildSunshinePlist`（`packages/core/macdeploy/plist.go`）只写 Label、ProgramArguments、RunAtLoad、KeepAlive、WorkingDirectory、StandardOutPath、StandardErrorPath，没有 `EnvironmentVariables` 键。结论：来源不是 plist，不修改 `plist.go`，`plist_test` 增加断言防止今后写入该环境。
- 环境继承路径：launchd 起 LaunchDaemon 时只带 plist 声明的环境与系统默认环境，所以该提示更可能来自 launchd 域内的环境（例如曾执行 `sudo launchctl setenv MallocStackLogging 1`），或来自在 Xcode、带 `MallocStackLogging` 的终端里手动启动的进程。desk-link 启动 Sunshine 子进程时 `packages/core/sunshine/manager.go:505` 用 `os.Environ()` 继承自身环境，`ExecRunner` 执行 `launchctl`、`plutil` 等命令同样继承，因此环境里有该变量时每个子进程退出时都会向 stderr 打印提示。
- 未确认：本机没有已部署的 `com.desklink.core`（`launchctl print system/com.desklink.core` 返回 Could not find service），`/Library/Logs/DeskLink/core.log` 不存在，`launchctl getenv MallocStackLogging` 为空，所以没有取得提示的原始输出与真实来源。确认方法：在出现提示的机器上执行 `sudo launchctl print system | grep -i malloc`、`launchctl getenv MallocStackLogging`、`ps eww -p $(pgrep -x com.desklink.core) | tr ' ' '\n' | grep -i malloc`。若变量来自 launchd 域，用 `sudo launchctl unsetenv MallocStackLogging` 清除；若来自启动方式，改用不带该变量的终端启动。
- 日志内容检查：服务与桌面现有 `logger` 调用的字段只含错误、路径、端口、会话 ID、主机名，没有连接码、固定密码、Sunshine 密码与令牌。
- tsnet 日志已被接管：`packages/core/tailnet/tsnet_backend.go:54` 设置了 `UserLogf: newUserLogf(config.Logger)`，`:60-72` 丢弃含 `://` 的行，一次性登录链接不会写入日志文件；tsnet v1.102.4 的 `Logf` 为 nil 时 `tsLogf` 直接返回（`tsnet.go:829-831`），不走标准库 `log`。该包无需为本任务再改。

## 调查记录：macOS Sunshine 权限接口候选（2026-12-09）

- 权限开发验收使用 DeskLink Sunshine 维护提交 `89be477e5caeb6724b6ba83e515d7134b36dde9e`。该提交的 `src/confighttp.cpp:2114`、`:2155` 实现管理端 `GET /api/permissions` 与 `POST /api/permissions/request`，历史安装版本 `63d35f702ee9e362e43263742981836ec0710384` 缺少这些接口。旧包返回 HTTP 404 时需更新内置 Sunshine。Windows 继续使用现有组件基线。
- 在指定提交清洁工作树构建完整 Runtime 安装目录，包含 Frameworks 与 PlugIns。经开发 ad-hoc 签名后，暂存目录与解压副本均通过 `codesign --verify --deep --strict`，实际执行 `Sunshine --help` 成功。归档 `Sunshine-89be477e-macos-arm64-dev.zip` 的 SHA-256 为 `159ad3964ab179035c9dfaa969cc5296b1daa5110d70cb53cd7a2cbdd941cf12`，签名后主程序 SHA-256 为 `2f5dc055ecc230efe1f01c384e4ca8829c86d12174841c110988e990f02dba1b`。本次工作记录保存在仓库外的 `sunshine-candidate-build.md` 与 `sunshine-candidate-evidence/`。
- 当前归档供 macOS 26.5.1 arm64 本地开发验收，已核查依赖的最低系统版本为 macOS 26.0。完整发布包需要重建符合目标兼容系统的依赖并使用正式签名。本地运行冒烟只确认了动态库加载，真实权限申请、采集及键鼠输入为单独验收项。

## 调查记录：UDP 转发突发丢包（2026-12-10）

- 被控端转发器从本机 Sunshine 读取视频包的上游套接字原先使用系统默认接收缓冲，Windows 默认 64 KiB。Sunshine 发送关键帧时短时间内连续发出数百个包，转发协程来不及读取时内核直接丢弃，Moonlight 表现为成批丢包与卡顿，码率越高突发越大。
- 本机实验（macOS 26.5.1，`packages/core/ports` 转发器，目标端一次连续发出 3000 个 1200 字节数据报，客户端接收缓冲 8 MiB，3 轮）：默认缓冲只收到 1282、2885、1304 个；把转发器本机套接字收发缓冲调到 4 MiB 后 3 轮均收到 3000 个。实验代码未提交，结论用于确定缓冲大小。
- tsnet 一侧的 UDP 连接由 gVisor netstack 提供，默认接收缓冲 212 KiB（`gvisor.dev/gvisor/pkg/tcpip/stack/stack_options.go` 的 `DefaultBufferSize`），`gonet.UDPConn` 不提供调整接口，本次未修改。Windows 实机上调大缓冲后的卡顿变化需由负责人按实验清单 E1、E2 测量。

## 调查记录：视频分包超过 tailnet MTU（2026-12-10）

- tailscale v1.102.4 的虚拟网卡 MTU 固定为 1280（`net/tstun/mtu.go` 的 `safeTUNMTU`），tsnet 内的 gVisor netstack 对超过 MTU 的 IPv4 包分片（`pkg/tcpip/network/ipv4/ipv4.go` 的 `handleFragments`）。
- Moonlight 6.2.0 偏好分包为 0 时使用 1392 字节（`app/streaming/session.cpp`），STREAM_CFG_AUTO 下只有判定为远程网络才降到 1024（moonlight-common-c `src/Connection.c`）。DeskLink 让 Moonlight 连接 `[::1]`，按本地网络处理，保持 1392。
- Sunshine 每个视频分片的 UDP 负载为分包大小加 RTP 头 16 字节，启用加密时再加 32 字节前缀（DeskLink Sunshine 分支 `src/stream.cpp` 的 `blocksize` 与 `video_packet_enc_prefix_t`）。1392 加开销后约 1468 字节，超过 1280，每个视频包被拆成两个分片；任一分片丢失整包作废，经中继或无线网络时丢包率接近翻倍，表现为卡顿与花屏后的模糊。
- moonlight-qt `app/cli/commandlineparser.cpp` 的 `stream` 支持 `--packet-size`，小于 1024 报错。DeskLink 固定传 1024，开销后最多 1120 字节，不再分片。实机效果需按实验清单 E1、E4 对比。
## 调查记录：首次连接时的 Moonlight 网络权限弹窗（2026-12-10）

- moonlight-qt v6.2.0 `app/backend/computermanager.cpp`：`enableMdns` 为真时创建 `QMdnsEngine::Server` 与 `Browser`；`app/settings/streamingpreferences.cpp` 中键名为 `mdns`（`SER_MDNS`），默认 true；`stream` 命令行没有关闭它的参数。CLI 的 `pair` 与 `stream` 经 `ComputerSeeker` 使用 `ComputerManager`。
- moonlight-common-c `src/VideoStream.c`、`src/AudioStream.c` 的接收 socket 绑定在 `LocalAddr`（到被控端路由的本地地址），DeskLink 连接 `[::1]` 时即 `::1`。
- 安装器只为 `desk-link.exe` 与 `desklink.exe` 添加防火墙规则（`apps/installer/internal/layout/layout.go` 的 `FirewallRules`）。首次连接时的防火墙弹窗推测来自 Moonlight 的 mDNS 监听，未在 Windows 实机确认；处理方式见 `docs/decisions.md` 第 61 条，实机确认项为实验清单 C1。

## 调查记录：高延迟链路 RTSP 握手失败（2026-12-11）

- Sunshine 分支 `src/rtsp.cpp` `session_raise`：收到 `/launch` 后按 `config::stream.ping_timeout` 设定启动会话过期，默认 10 秒（`src/config.cpp`），配置项 `ping_timeout` 单位毫秒；同一个值也用于串流中等待客户端心跳。
- 实机：macOS 控制端连接 Windows 被控端，链路直连约 440 ms，RTSP 每个请求耗时 1 到 6 秒，握手约 11 秒后失败，失败步骤不固定；被控端日志出现 "Initial Ping Timeout"。
- 决定：DeskLink 自有实例写入 `ping_timeout = 30000`。取 30 秒能覆盖 440 ms 链路下约 20 秒的握手；会话结束由 DeskLink 主动关闭，客户端异常消失时 Sunshine 多保留 20 秒会话，影响可接受。

## 调查记录：双向连接失败是否出在转发链路（2026-12-13）

- 此前"证据指向转发链路而不是 Sunshine"的结论证据不足，已改写为待验证假设，逐条事实与引用见 `docs/guides/forwarding-hypothesis.md`。
- 现状：支持事实 5 条、反驳事实 5 条、未确认 4 项。Windows 控制 Mac 方向的失败在 Mac Sunshine 管理接口与配对一侧；Mac 控制 Windows 方向的 HTTPS 响应没有按时回到 Moonlight，但现有日志区分不了转发回程丢失与 Sunshine 单线程排队。
- 后续复现按 `docs/guides/real-device-test.md` 执行，失败时两端用 `tools/diagnostics/` 的采集脚本按同一时间窗口导出证据包；脚本说明见 `docs/modules/tools/evidence-collection.md`。

## 调查记录：跨账号连接的 Tailscale 条款与可行性（2026-12-12）

- 核对方式：用 curl 取回官方页面 HTML 抽取原文核对，搜索摘要只作线索；本记录不构成法律意见。
- 服务条款 https://tailscale.com/terms （最后更新 2026-08-25）：2.1 限定 "solely for your own personal use or internal business purposes"；2.3 不得 "commercially exploit any part of the Services"，不得 "sell, resell, rent or lease use of the Services"；条款没有关于 auth key 分发或嵌入 tsnet 的专门条目。定价页 FAQ 写明 Personal 计划只适用于非商业用途。
- 可复用 auth key：https://tailscale.com/kb/1085/auth-keys 提醒可复用 key 被盗后很危险；标签文档建议终端设备用用户身份认证，且设备不能同时带标签与用户身份。不买服务器时无法为每台新设备自动发放一次性 key，OAuth 设备发放流程需要后端完成授权码交换，且只在单个 tailnet 内有效。
- 设备共享 https://tailscale.com/docs/features/sharing ：所有计划可用；接收方须登录 Tailscale 账号接受邀请；带标签的设备不能跨 tailnet 共享；共享设备默认隔离，不能主动发起连接，双向访问需要互相共享。
- 代码现状：`packages/core/tailnet/identity.go:45`、`:58`、`:63` 拒绝本机带标签、来源带标签与来源为他人共享的设备，任一跨账号方案都要改写该核验。
- 结论用于决定 79；共享节点跨 NAT 的直连与 DERP 行为官方未说明，未实测。
## 调查记录：macOS 防窥遮罩现状核实（2026-12-12）

核实对象为 Sunshine 分支 master `925dc085` 与 desk-link main `f3e78d91`，结论用于决定 68 至 70。
- 触发：遮罩只由 Sunshine 配置 `desklink_privacy_mode` 打开（`src/config.h:148-149`，默认 false 见 `src/config.cpp:778-779`，解析见 `src/config.cpp:1773-1774`）。ScreenCaptureKit 抓屏开始时在 `captureVideo` 中先显示遮罩再建过滤器（`src/platform/macos/sc_capture.mm:245-246`），过滤器用 `initWithDisplay:excludingWindows:` 排除遮罩（同文件 264 行），抓屏对象释放时安排 5 秒后移除（同文件 122 行）。AVFoundation 回退路径无法排除窗口，按未防护上报并不显示遮罩（`src/platform/macos/display.mm:572-573`）。
- 窗口：`NSWindow` 无边框、`CGShieldingWindowLevel`、黑色不透明、`ignoresMouseEvents = YES`、加入所有空间（`src/platform/macos/desklink_privacy_overlay.mm:33-72`）。只覆盖被抓屏的那一个显示器。
- 线程：创建与销毁经 `dispatch_async` 与 `dispatch_after` 投递到主队列（同文件 86-105 行），主线程 3 秒无响应按失败处理（`MAIN_THREAD_TIMEOUT`），移除宽限 5 秒（`HIDE_GRACE_PERIOD`）。
- DeskLink 是否调用：desk-link 写入的 `sunshine.conf` 没有 `desklink_privacy_mode`，而且写入 `system_tray = disabled`（`packages/core/sunshine/config.go:80`）。上游 `src/main.cpp:152-162` 在托盘关闭时只调用 `shutdown_event->view()` 等待退出，不运行主线程事件循环，主队列任务永远不执行，即使打开配置，遮罩也会在 3 秒后超时失败。结论：1.0 现有版本中 DeskLink 从未启用遮罩，配置路径在 DeskLink 部署下也不可用。
- Sunshine 在 macOS 以 LaunchAgent 运行在用户的 Aqua 会话（`packages/core/macdeploy/plist.go:79`），可以创建窗口。
- 补齐：未启用托盘时运行 CFRunLoop（Sunshine 分支 `src/platform/macos/desklink_main_loop.mm`）；遮罩覆盖所有 `NSScreen`；新增运行时接口供 desk-link 按会话设置。

## 调查记录：Windows 防窥原型（2026-12-12）

- 环境：Windows 虚拟机 10.0.26300 ARM64，显示适配器 Microsoft Basic Render Driver，单显示器 1024x768；原型用 Go 编写，经计划任务以交互方式在会话 1 运行，只在临时目录操作，运行后退出并删除计划任务，未修改系统设置。
- DDA 可用：`DuplicateOutput` 返回 0。场景 A 白色背景无遮罩，三种抓屏（DDA、BitBlt、BitBlt+CAPTUREBLT）平均亮度 255。场景 B 遮罩不设排除：三种抓屏平均亮度 31.4（黑色 86.3%，白字 11.1%）。场景 C 设置 `WDA_EXCLUDEFROMCAPTURE`：`SetWindowDisplayAffinity` 返回 1、`GetLastError` 为 0、读回 0x11，三种抓屏平均亮度 255.0；去掉 `WS_EX_LAYERED` 的变体结果相同。
- 输入穿透：带 `WS_EX_TRANSPARENT` 时 `WindowFromPoint` 返回下层窗口，模拟点击下层收到 1 次、遮罩 0 次；不带该样式的对照组遮罩收到点击。
- 进程被 `TerminateProcess` 结束后恢复：DDA 首次抓到无遮罩帧 31.4 ms 与 16.7 ms（第 3、4 轮），BitBlt 76.1 ms 与 43.3 ms；以 50 ms 间隔采样的上限 46.5 至 218 ms。
- 创建窗口、设置排除并显示：3.0、3.8、9.8 ms。抓屏性能：第 2 轮无遮罩 46.0 fps、平均 16.15 ms、最大 32.67 ms，有排除遮罩 47.3 fps、16.65 ms、33.63 ms；第 3、4 轮同样没有可测差异，虚拟机本身帧率波动较大。
- 第 1 轮无效：背景窗口被遮挡，一次点击落到资源管理器列表，已丢弃。
- 未验证：物理显示器上肉眼可见效果、多显示器、独立显卡、在 Sunshine 进程内运行、安全桌面。原型源码与原始输出不随仓库提交。

## 调查记录：Moonlight 配对协议与主机条目格式（2026-12-13）

用 `gh api "repos/moonlight-stream/moonlight-qt/contents/<路径>?ref=v6.2.0"` 读取源码，Qt 写入 INI 的规则读取 qt/qtbase 6.8 分支 `src/corelib/io/qsettings.cpp`，被控端行为读取 LizardByte/Sunshine `v2026.914.233613` 的 `src/nvhttp.cpp`。结论用于决定 81。
- 哈希与密钥：被控端 `appversion` 主版本不小于 7 用 SHA-256，否则 SHA-1（`app/backend/nvpairingmanager.cpp:209-225`）；盐 16 字节，AES 密钥为盐加 PIN 的哈希前 16 字节（同文件 227-231）；加解密为 AES-128-ECB 且不填充（同文件 55-106）。第 230 行经 `constData()` 构造，哈希前 16 字节含 0 时 Moonlight 的密钥会被截断，Sunshine 用完整哈希（Sunshine `src/nvhttp.cpp:738`），DeskLink 按完整哈希实现。
- 第 1 阶段：HTTP `pair` 带 `devicename=roth&updateState=1&phrase=getservercert&salt=<十六进制>&clientcert=<证书 PEM 的十六进制>`，不设请求期限（`nvpairingmanager.cpp:233-237`）；`paired` 不为 1 判失败且不发 unpair（239-243）；`plaincert` 为空判为被控端正在配对并发 unpair（245-250）。上游 Sunshine 对同一 `uniqueid` 已有会话返回 `status_code` 409，会话已满返回 503（Sunshine `src/nvhttp.cpp:990-999`），Moonlight 对非 200 抛异常（`app/backend/nvhttp.cpp:353-388`）。
- 第 2、3 阶段：`clientchallenge` 为加密的 16 字节随机挑战（`nvpairingmanager.cpp:265-278`）；解密 `challengeresponse` 后前一个哈希长度为服务端响应，其后 16 字节为服务端挑战（280-291）；`serverchallengeresp` 为对"服务端挑战 + 客户端证书签名 + 16 字节客户端密钥"的哈希补齐到 32 字节后加密（287-302）；`pairingsecret` 前 16 字节为服务端密钥，其余为签名，用被控端证书公钥按 SHA-256 校验，失败记 `MITM detected`（311-328、150-178）；本地按"随机挑战 + 被控端证书签名 + 服务端密钥"计算的哈希与服务端响应不一致即 `Incorrect PIN`（330-339）。
- 第 4、5 阶段：`clientpairingsecret` 为客户端密钥加上用客户端私钥按 SHA-256 的签名（341-349、180-198）；最后经 HTTPS 发送 `phrase=pairchallenge`，只接受第 1 阶段出示的证书（358-368、`nvhttp.cpp:435-455`）；第 2 到第 5 阶段 `paired` 不为 1 时都发 unpair；成功后才保存证书（370）。上游 Sunshine 没有 `/unpair` 路由，返回 404（`src/nvhttp.cpp:1710-1720`）。
- 请求参数：每个请求带 `uniqueid=<客户端 uniqueid>&uuid=<随机 16 字节十六进制>`，Sunshine 主机使用真实 uniqueid（`nvhttp.cpp:496-498`、`app/backend/nvcomputer.cpp:202`）；单个请求上限 5 秒（`nvpairingmanager.cpp:12`）。
- 客户端身份：`[General]` 的 `certificate`、`key`、`uniqueid`（`app/backend/identitymanager.cpp:11-13`）；RSA 2048（35）、X.509 v3、序列号 0、有效期 `60*60*24*365*20` 秒（52-60）、CN 与签发者为 `NVIDIA GameStream Client`、SHA-256 签名（64-73）；私钥用 `PEM_write_bio_PrivateKey` 写成 PKCS#8（77）；缺失或无法解析时重新生成（116-127）；uniqueid 为 64 位随机数的十六进制（138-151）。
- 主机条目：键名 `hostname`、`uuid`、`manualaddress`、`manualport`、`srvcert` 等（`nvcomputer.cpp:10-24`），加载时缺失的键取默认值，端口默认 47989（26-41），`srvcert` 为证书 PEM 的 `QByteArray`（93）。`[hosts]` 按 `uuid` 载入（`app/backend/computermanager.cpp:170-185`），`stream` 按名称、uuid 或任一地址匹配主机（`app/backend/computerseeker.cpp:50-66`），添加主机时按 uuid 取出已保存证书做 HTTPS serverinfo（`computermanager.cpp:860-878`），`stream` 要求 `PS_PAIRED`（`app/cli/startstream.cpp:82-93`）。存在 `[hostsbackup]` 时 Moonlight 优先读取它（`computermanager.cpp:170-176`），DeskLink 不写该小节。
- Qt 写法：`QByteArray` 写成 `@ByteArray(...)`（`qsettings.cpp:383`），以 `@` 开头的字符串前面再补 `@`（402）；`iniEscapedString` 对 `\0`、`\a` 等控制字符、引号与反斜杠转义，`@ByteArray` 中 0x7F 以上字节写成 `\x` 十六进制，十六进制转义后紧跟的十六进制数字也转义，值含 `;`、`,`、`=` 或首尾有空格时整体加引号（593-668）。
- 未确认：Moonlight 是否接受 DeskLink 写入的主机条目直接串流、首次由 DeskLink 生成的客户端证书在 macOS SecureTransport 与 Windows 上能否被 Moonlight 加载，都需两台真机实测。
