# 关键决策

只记不可逆或影响较大的取舍。日期均为设备主人确认日 2026-12-04。

## 1. 用现成组件打包，不自研串流
**选择**：Tailscale（tsnet）+ Sunshine 分支 + Moonlight，打成一个安装包。
**理由**：Sunshine / Moonlight 的串流延迟已经很低，自研编解码与传输成本高、效果难超过它们；真正缺的是"一个安装包、零配置"。
**影响**：许可跟随组件，DeskLink 必须是 GPL-3.0；功能边界受 Moonlight 限制（剪贴板、文件要自己做通道）。

## 2. 许可 GPL-3.0，开源免费，发布在 GitHub Releases
**理由**：Sunshine 与 Moonlight 都是 GPL-3.0；产品定位就是免费替代收费远程工具。
**影响**：每个 Release 要附各组件源码链接与对应版本；Moonlight 以独立进程加命令行交互，按"单纯聚合"的通常理解处理，发布前建议做一次法律审阅。

## 3. 只用 Tailscale 官方服务，不做自建中继、DERP、Headscale
**理由**：控制范围，先把零配置体验做好。
**代价**：国内打洞失败的用户走香港、东京中继，延迟 50 到 150 ms 以上。设备主人已接受，靠界面明示中继、自动降档兜底。
**影响**：账号体系完全依赖 Tailscale；以后要支持自建需要新开版本评估。

## 4. 内嵌 tsnet，而不是依赖系统 Tailscale 客户端
**理由**：用户态网络，不装系统 VPN、不需要管理员网络权限、macOS 不需要系统扩展；与用户自己装的 Tailscale 互不干扰。
**影响**：Moonlight 访问不了 tsnet 地址，控制端必须做回环转发；tsnet 日志上传要在代码里关掉。

## 5. 维护 Sunshine 分支，运行独立实例
**选择**：服务名 `desk-link-sunshine`（macOS `com.desklink.sunshine`），独立配置、凭据、证书，只监听 127.0.0.1。
**理由**：macOS 延迟优化与防窥需要改 Sunshine；独立实例保证绝不碰用户自己的 Sunshine。
**影响**：要长期跟进上游合并；分支改动尽量回馈上游。

## 6. 弹性端口，对外始终是标准端口
**选择**：被控端本地端口可变，tailnet 地址上固定监听 Sunshine 标准端口并转发；控制端每台远端一组回环端口，变化时更新 Moonlight 主机条目，不重新配对。
**理由**：设备主人要求"端口号弹性"，并与用户自己的 Sunshine 共存。

## 7. 不做代码签名与公证
**理由**：设备主人决定，避免开发者账号与证书成本。
**代价**：macOS Gatekeeper、Windows SmartScreen 拦截；macOS 每次更新后屏幕录制与辅助功能权限失效。
**影响**：必须做好打开指引与更新后重新授权引导；这一条不改，后续所有版本都要背着这个代价设计。

## 8. 自研安装与卸载流程
**选择**：Windows 用 Go + Wails 写的安装器，组件全部离线打包；macOS 用 DMG 加首次启动部署；不提供应用内卸载，用户删除应用后由放在应用包外的 `desk-link` 服务自动清理全部服务与数据。
**理由**：设备主人要求"安装和卸载一定要规范，按市面上的来，服务也要自行关闭"；macOS 用户的卸载习惯就是删除应用，设备主人决定按这个习惯来。

## 9. 身份只有三种：同账号、临时码、固定密码
**选择**：同账号免码且无人值守；临时码需要本机确认（可关）；固定密码用于无人值守，不确认。跨账号长期共享不做。
**理由**：同账号是主场景，要零操作；临时码最容易泄露，加一次确认成本很低。

## 10. 不做遥测，不做自己的账号体系
**理由**：产品原则"数据不出用户的设备"。
**影响**：问题排查只能靠用户主动导出的本地诊断包。

## 11. 技术栈
**选择**：Go + Wails v3（固定当时最新稳定版，目前 v3.1.0，要求 Go 1.26 以上）；前端 Vue 3 + TypeScript + Vite，界面组件复用 ch-template 的 Vue 版；两台 DeskLink 之间用 ConnectRPC + Protobuf。
**理由**：Go 便于内嵌 tsnet；ConnectRPC 接口与平台无关，手机控制端将来可以直接复用。

## 12. 移除 AI 助手
**选择**：彻底移除，不放进以后的版本。

## 13. 画质按两端设备能力现算（2026-12-04 补充）
**选择**：被控端上报每块显示器的原生分辨率、显示模式、最高刷新率与 HDR，以及编码器的格式和最高分辨率、帧率；控制端结合自己的屏幕与解码能力取交集。可选项只给两端都做得到的，做不到的置灰并写明原因。三档预设按交集现算并显示具体数值；默认码率沿用 moonlight-qt 的默认码率算法。
**理由**：设备主人要求画质基于目标设备。固定档位在 1080p 60 Hz 的电脑上会给出它做不到的选项，在 4K 高刷电脑上又浪费能力。沿用 Moonlight 的码率算法，是因为它为同一套编码与传输调过，用户也熟悉。
**影响**：会话接口必须带能力上报与变更推送（`GetHostInfo`、`WatchHostInfo`），手机控制端将来也用同一套。

## 14. 不提供高于被控端原生分辨率的选项，防窥虚拟显示器除外
**选择**：1.0 分辨率上限为所选显示器的原生分辨率，不用虚拟显示器放大；Windows 防窥模式本来就会新建虚拟显示器，此时按控制端屏幕的原生分辨率创建，上限随之放开。macOS 跟随防窥预研结果。2026-12-08 起防窥推迟到后续版本（见 31），1.0 界面不再传入防窥标记，后端该分支保持现状。
**理由**：超出物理屏只能放大，画面不会更清楚，还白占编码与带宽；虚拟显示器既然要建，按控制端分辨率建能让控制端得到点对点清晰的画面。

## 15. 能力探测方式：显示器问系统，编码格式问 Sunshine，编码上限由 Sunshine 分支探测
**选择**：
- 显示器与模式由 desk-link 直接调用系统接口取得（Windows QueryDisplayConfig、EnumDisplaySettingsEx、DisplayConfigGetDeviceInfo；macOS CGGetActiveDisplayList、CGDisplayCopyAllDisplayModes）。
- 编码格式读本机 Sunshine `/serverinfo` 的 `ServerCodecModeSupport`。
- 最高编码分辨率与帧率：扩展 Sunshine 分支启动时已有的编码器探测，对候选组合试建编码会话并把结果写入能力文件；显卡、驱动或系统变化时重测；探测失败时按 4K60、仅 H.264 保守处理。
**理由**：设备主人授权按对用户最方便且可行的方式选择。查证结果是 Sunshine 的接口里没有显示器列表、显示模式与编码上限（见 notes.md T20），只能从别处取。用户完全无感：不需要手动填写或测速。编码格式以 Sunshine 自己的判断为准，提供的选项一定是串流时真能用的。编码上限由 Sunshine 用同一套编码器试出来，比按显卡型号查表更准，也不用维护型号表。
**放弃的方案**：解析 Sunshine 日志里的显示器信息，格式不稳定，跨版本容易坏；按显卡型号与厂商文档查表，维护成本高，且覆盖不到虚拟机和少见显卡。

## 16. 本地接口用回环地址加访问令牌鉴权（2026-12-04）
**选择**：桌面界面到本机 desk-link 服务的接口监听 127.0.0.1 随机端口，请求必须同时满足：来源是回环地址、Host 是回环主机名、没有 Origin 头、带正确的 Bearer 令牌。令牌每次服务启动随机生成，连同地址写入数据目录的 `local-api.json`（默认权限 0600；macOS 系统数据目录下由服务在每次写入时设为属组 admin、权限 0640），退出时删除。前端网页不直接访问，由桌面应用 Go 侧调用共享客户端。
**理由**：Windows 与 macOS 上行为一致，不需要命名管道的额外依赖与 ACL 代码；Host 与 Origin 检查挡住 DNS 重绑定与网页发起的请求；令牌文件的读取权限决定谁能控制服务，与"能读文件的本机用户本来就能管理服务"的信任边界一致。
**影响**：每次启动写文件都会新建并替换，事后由安装器修改属组与权限会在下次启动被重置，所以 macOS 的属组与权限由服务自己在写入时设置，不依赖安装器；Windows 新建文件继承目录 ACL，由安装器给 Users 组授予 `ProgramData\DeskLink` 根目录的读取权限，具体是 ACE `(A;;0x1200a9;;;BU)` 与 `(A;OINP;FR;;;BU)`，只传播到根目录下的文件，`tailnet`、`sunshine`、`logs` 子目录仍只授权 SYSTEM 与管理员。开发时用 `DESKLINK_DATA_DIR` 指向用户目录。
**放弃的方案**：Unix 域套接字加命名管道，两套实现与测试成本高；固定端口，容易与其他程序冲突。

## 17. tailnet 接口按接口登记访问策略，监听不随被控开关起停（2026-12-04）
**选择**：被控端 tailnet 接口监听 TCP 47980。每个接口登记访问策略：`RequestSession` 公开（自己校验凭据），设备信息接口接受同账号或会话令牌，会话内接口只接受令牌，`WakePeer` 只接受同账号，没有登记的接口一律拒绝。会话令牌 32 字节随机，只存内存，同一时刻一个会话；会话带 30 秒租约，任何带令牌的调用或 `Heartbeat` 续约，超时惰性回收，同一设备（`client_id` 与来源主机都相同）重连直接替换旧会话，本机用户可经本地接口 `EndActiveSession` 断开。
**理由**：同账号设备做设备列表识别不需要申请会话，连接码用户必须先过 `RequestSession`；会话内操作即使同账号也要令牌，保证只有创建者能操作，手机端与桌面端走同一条路径。接口常驻是因为设备列表要在被控关闭时显示"不接受远程控制"，由 `RequestSession` 拒绝连接；PRD 3.7 要求关闭时不监听的是 Sunshine 转发端口，由端口转发任务处理。
**租约取舍**：控制端异常断开时不会调用 `EndSession`，没有回收机制会让被控端一直返回"正在被控制"，只能重启服务；30 秒是心跳间隔 10 秒的三倍，容忍两次丢包，又不让对方等太久。替换时同时核对 `client_id` 与来源主机，避免另一台同账号设备冒用设备编号抢占会话。
**影响**：新增接口必须同时在 `accessPolicies` 登记，测试 `TestEveryRemoteMethodHasAccessPolicy` 会拦截遗漏；连接码、配对提交、会话操作的真实实现通过依赖注入接入，接入前对应调用返回 `Unimplemented`。

## 18. 控制端连接流程放在 desk-link 服务，Moonlight 在用户会话里由桌面端启动（2026-12-05）
**选择**：控制端的查找对端、申请会话、回环转发、PIN 生成、心跳与结束清理放在 desk-link 服务的 `ConnectionService`；启动 Moonlight、并发执行 `pair` 与 `PairDevice`、四步进度与失败文案放在桌面端 Go 侧的 `connector` 与 `moonlight` 包，另提供无界面命令 `desklink-connect` 供真机实测。
**理由**：只有 desk-link 服务持有 tsnet 节点，能拨号对端并维持回环转发与心跳；desk-link 服务以系统身份运行，起的进程不在用户登录会话里，Moonlight 需要显示窗口与输入，必须由用户会话里的桌面端启动。两部分都由控制端本机的 ConnectRPC 本地接口衔接，界面、命令行与手机端将来可以共用。
**影响**：Moonlight 退出或 `Stop` 时由桌面端调用 `EndConnection` 清理服务端，桌面端异常退出时没有人调用 `EndConnection`，服务端连接会保留，需要同一设备再次连接（先清理旧连接）或调用 `EndConnection` 清理，该缺口待界面接入时处理；Moonlight 路径与独立配置目录由桌面端管理，不进 host-service。
**放弃的方案**：全部放进 desk-link 服务，服务无法在用户会话里显示 Moonlight 窗口；全部放进桌面端，桌面端要自己持有 tsnet 节点，与服务重复且桌面端关闭后回环转发会消失。

## 19. 端口候选范围移出系统动态端口段（2026-12-05）
**选择**：被控端候选基准端口从 41989 起、控制端回环候选从 44989 起，步长 100、各 20 组，全部派生端口 P-5 到 P+21 落在 41984 到 46910，低于 Windows 与 macOS 的动态端口段 49152。
**理由**：原候选从 48989 与 49989 起，大部分落在动态端口段 49152 到 65535，系统随时给其他进程分配临时端口，GitHub Windows CI 上 `TestLoopbackManagerOpenUsesFirstCandidateAndReachesRemote` 等用例随机失败（期望 49989 实际 50089），PR #9 合并后 main CI 失败并被 #10 回滚；真实用户机器上同样会出现候选被临时端口占用、端口频繁变化的问题。
**影响**：两段互不重叠且都低于 RemoteAPIPort 47980 与 Sunshine 标准端口组；已持久化的旧回环基准端口（49989 起）仍可作为 previousBase 沿用，不空闲时回到新候选。测试里断言具体候选的用例改用注入的假探测器，必须真实绑定的用例先在运行时找出空闲端口组。
**放弃的方案**：沿用原范围并在测试里放宽断言，产品行为仍受动态端口段影响；把候选放到 1024 到 41983 之间，更容易与常见开发服务端口冲突。

## 20. Windows 安装器实现取舍（2026-12-06 补充）
**选择**：
- 离线包格式：`manifest.json` 加 `payload.zip`（deflate），清单逐文件记录大小与 SHA-256，由 `desklink-bundle` 组装后用 `go:embed` 内嵌进安装器；解压逐文件校验，校验不过即失败并回滚。
- 安装目录名必须以 `DeskLink` 开头：用户选的目录名不符时自动追加 `DeskLink` 子目录。卸载、回滚与清理 `.backup` 删除目录前都核对 `IsOwnedDir`，保证不会误删用户自己的目录。
- `uninstall.exe` 是安装器自身的副本，卸载时先复制到 `%TEMP%\DeskLink-Uninstall-<pid>.exe` 再用 `--uninstall --from-temp` 运行，使安装目录能被完整删除；临时副本登记为重启后删除。
- 防火墙按程序放行，只建两条规则：`DeskLink Service`（desk-link.exe）与 `DeskLink Desktop`（desklink.exe）。Sunshine 只监听回环地址，不建规则；规则名以 `DeskLink` 开头，卸载只删这个前缀。
- `ProgramData\DeskLink` 用保护型 DACL，不继承上级权限：根目录给 Users 读取（只传播到根目录下的文件），用于桌面端读取 `local-api.json`，与决定 16 一致；`tailnet`、`sunshine`、`logs` 子目录只授权 SYSTEM 与管理员，因为其中放 tsnet 节点私钥、Sunshine 凭据与证书。
- 活动会话探测暂用 `NoSessionProbe`（始终报告没有会话）：host-service 还没有暴露会话状态接口，接口就绪后替换，此前卸载确认页不会出现"有远程会话正在进行"的提示。
**理由**：安装与卸载必须规范且不碰用户自己的 Sunshine、Tailscale、Moonlight（第 8 条）；离线打包保证安装过程不联网；其余几条都是为了让失败可回滚、卸载可删净。
**代价**：安装包体积等于全部组件之和；`NoSessionProbe` 期间卸载会直接断开正在进行的远程会话；真实 Windows 系统调用尚未在真机端到端实跑（见 notes.md 待实测项）。
**影响**：会话探测接入后改 `teardown.SessionProbe` 的生产实现并更新 `docs/modules/installer/teardown.md`；安装目录命名规则变更必须同步 `layout.IsOwnedDir` 与卸载校验。

## 21. 设备列表暂不过滤对端类型，也不显示系统与被控状态（2026-12-07）
**选择**：设备列表直接使用 `ListPeerLinks` 返回的全部对端，不过滤只装了 Tailscale、没有 DeskLink 的设备；设备卡片不显示系统图标与"被控中"状态，`os` 固定为 `unknown`。
**理由**：`PeerLink` 只有 device_id、name、dns_name、kind、region_name、latency_ms（`apps/host-service/internal/localservice/service.go` 的 `ListPeerLinks`），没有系统、是否运行 DeskLink、是否允许被控与是否正在被控的字段，界面无法可靠区分，猜测会把可用设备误藏起来。
**影响**：列表里可能出现不能被控制的对端，点连接时由 `ConnectDevice` 返回 `peer-offline` 等失败原因；host-service 后续在 `PeerLink` 增加这些字段（只增不改）后，界面再过滤并显示状态。

## 22. 范围外字段继续使用模拟数据（2026-12-07）
**选择**：本次只接入账号、本机名称与系统、tailnet IP、设备列表、登录、被控开关与连接；连接记录、文件传输（部分作废，见决定 34 至 37，文件传输改为接入真实接口）、控制端能力、组件版本、更新说明、本机局域网 IP、连接码与固定密码状态仍由 `services/modules/mock.ts` 的数据填充，Wails 窗口内也一样。
**理由**：这些字段在后台没有对应接口，各有独立任务；接口缺失时清空字段会让页面退化为空白，保留模拟值至少不破坏界面结构。
**影响**：Wails 窗口内可能显示与真实状态不符的连接码与局域网 IP，缺口清单见 `docs/modules/desktop/overview.md` 的"已知缺口"；对应接口接入时逐项替换，不再回退到模拟数据。

## 23. 权限检测暂缺时不伪造授权状态（2026-12-07，已作废）
**作废**：#14 的 `setup.Service` 提供真实的权限检测与打开系统设置，引导页逐项显示已授权或未授权并自动重新检测，`DeskService.OpenPermissionSettings` 与"无法自动检测"文案已删除，权限打开与检测统一经 `setup.Service`。以下为作废前的原文。
**选择**：引导页的屏幕录制与辅助功能每项显示"无法自动检测，请在系统设置中确认"，不显示"已授权"；"去授权"经 `OpenPermissionSettings` 打开 macOS 系统设置隐私页。
**理由**：后台没有权限检测接口，显示"已授权"会让用户在实际没授权时误以为可以被控，连接后才发现没有画面或键鼠无效；如实提示需要用户确认，代价只是多看一眼系统设置。
**影响**：用户无法在界面确认授权结果；后台提供检测接口后，按检测结果显示已授权与未授权，并在 `docs/modules/desktop/overview.md` 的引导流程中更新。

## 24. 主窗口与安装器窗口改用原生标题栏（2026-12-07）
**选择**：去掉界面里模拟的红绿灯、Windows 标题栏按钮与窗口外圆角、阴影，窗口控制与标题交给 Wails 的系统原生标题栏，窗口标题由 Go 入口设置，不随路由变化；浏览器开发模式同样不再渲染模拟窗口框。
**理由**：模拟窗口框在真实窗口里会和系统标题栏重复出现两层，且拖动、双击最大化、最小化与关闭的行为需要自己实现并保持与系统一致；原生标题栏在 macOS 与 Windows 上行为天然正确。
**影响**：界面铺满原生窗口内容区，原型里的窗口框外观不再保留；视觉样式以原生标题栏为准，布局细节见 `docs/modules/desktop/overview.md` 的"窗口外观"。
## 25. macOS 卸载监视与清理的取舍（T2）
**选择**：
- 应用包在位判定无法确认时（Info.plist 是二进制格式、读取出错）按在位处理；副本查找出错时不删除，重新等待 60 秒。
- 清理步骤 1 至 6 有失败时跳过移除自身，保留服务等下次开机重试；pf 的 anchor 文件无论 pfctl 是否成功都删除，避免因 pfctl 持续失败而永远无法移除服务。
- 清理执行器没有 Runner 时回退到真实的命令执行，测试必须传假实现。
**理由**：清理不可逆，宁可多残留一次也不误删用户数据；失败重试依赖服务保留，但 pf 规则只在内存里、重启后本就失效，没必要为它阻塞整个卸载。
**影响**：二进制 plist 的 DeskLink.app 被替换成别的应用时不会被识别为"已消失"，靠路径不存在才触发等待期。

## （已定）macOS 防窥路线
2026-12-12 选定路线 B 遮罩窗口，见 64 与 66；macOS 预研结论见 Sunshine 分支 `docs/modules/macos-privacy.md`。

## macOS 部署子命令与删除监视接入（T3）
**决定**：
- Sunshine 载荷检查放在停止旧服务之前，缺失且不允许跳过时直接失败，不会让正在运行的服务被停掉后才报错。
- 重新安装时的残留清理失败只记警告，不阻止部署，避免 pf 或授权重置等非关键步骤永久阻塞安装。
- `launchctl bootout` 返回退出码 3、5、113 或 stderr 含 Could not find、No such process 一律视为服务未加载；5 是旧版 macOS 对未加载服务的返回值。
- `InstallOptions` 增加可选的 `ChangeOwner`，默认 `os.Chown(path, 0, 0)`，测试注入假实现，避免非 root 环境失败。
- 应用包监视通过 `Options.AppWatch` 注入；`daemon.Run` 返回前等待监视结束，监视返回错误只记日志。
**理由**：部署是以管理员权限执行的一次性命令，失败信息要能指明步骤且不破坏正在运行的服务；监视是附属能力，不得拖垮主服务。
**影响**：开发环境设置 `DESKLINK_DATA_DIR` 或 `DESKLINK_DISABLE_APPWATCH=1` 时不会启动删除监视，不会误触发卸载清理。

## macOS 部署与卸载实现约定（T6）
**决定**：
- 命令行约定：`desk-link` 增加子命令 `version`、`install --app-bundle <路径> [--allow-missing-sunshine]`、`pause-watch [--minutes N]`、`resume-watch`；桌面应用经 osascript 以管理员权限调用 `install`，更新流程以管理员权限调用 `pause-watch` 与 `resume-watch`。`install`、`pause-watch`、`resume-watch` 先校验系统是 macOS 且有效用户是 root，再解析参数；退出码成功 0、失败 1、用法错误 2。命令名与参数名视为桌面应用与服务之间的约定，不得改动。
- 暂停标记：更新替换应用包前写入 `/Library/Application Support/DeskLink/watch-pause.json`，内容 `{"until":"<RFC3339>"}`；`--minutes` 默认 15，超过 30 按 30 处理；到期自动失效；标记损坏时记日志并按未暂停处理。
- AppTranslocation 拒绝：`install` 的 `--app-bundle` 路径以 `/Volumes/` 开头或含 `/AppTranslocation/` 时返回 `ErrBundleNotInstalled`，桌面应用在查询部署状态时同样返回 `bundle-not-installed` 且不弹授权框，文案"请先把 DeskLink 拖进'应用程序'再打开"。
- 副本查找方式：确认删除前先用 `mdfind` 按应用标识 `com.desklink.app` 查询，再始终扫描 `/Applications` 与各用户的 `~/Applications`（最多 3 层，不进入 .app 内部与以 `.` 开头的目录）；任何路径含 `.Trash` 或 `.Trashes` 的候选排除；多个副本按路径排序取第一个作为新的监视路径。`mdfind` 失败只记日志，不影响目录扫描。
- Sunshine 载荷位置（已作废，改为内置完整 `Sunshine.app`，位于 `Contents/Resources/Sunshine.app` 并部署到 `DataDir/bin/Sunshine.app`，见第 29 条）：应用包内 `Contents/Resources/sunshine/`，部署时复制到 `/Library/Application Support/DeskLink/bin`；缺失且未带 `--allow-missing-sunshine` 时部署失败；开发构建指版本恰好为 `0.0.0-dev` 的构建，自动带该参数，Makefile 的 `VERSION` 默认取 `git describe`，构建开发包须执行 `make build-desktop VERSION=0.0.0-dev` 或不带 ldflags 直接 `go build`，默认版本的 `make` 产物不会带该参数。跳过 Sunshine 的部署会在安装记录写入 `isSunshineSkipped`，状态查询据此不再要求 Sunshine plist 与服务。Sunshine 分支接入后发布构建不得缺少该目录。
- DMG 背景图延后：本次不制作 DMG 与背景图，打开步骤与卸载说明先写进 README；DMG 打包任务落地时，按 prd.md 3.1 把同样的文案放进背景图。
**理由**：命令行与暂停标记是两个进程之间唯一的接口，先定死才能分头实现；拒绝 AppTranslocation 与 DMG 路径，是因为这类路径会随弹出或重启变化，被记入安装记录后会被误判为应用被删除；副本查找兼顾 Spotlight 被关闭的情况；Sunshine 载荷放在应用包内，部署时才能离线复制。
**影响**：用户必须先把应用拖进"应用程序"才能完成部署；README 与 DMG 背景图的文案需要保持一致；`docs/diagrams/` 下的 PNG 由 drawio 源文件导出，改图时两个文件一起更新。

## 26. 自动更新实现取舍（T1）
**选择**：
- 更新流程与规则放 `packages/core/updater`，桌面端 `internal/update` 只做 Wails 绑定、会话探测与安装器选择；Windows 安装器增加 `--silent` 静默覆盖模式。
- 安装包与校验文件命名：`DeskLink-Setup-<版本>-windows-x64.exe`、`DeskLink-<版本>-macos-universal.dmg`、`SHA256SUMS`（sha256sum 格式），版本号不带 `v`。发布流程必须按此命名上传，缺任何一个文件该版本不会被提示。
- 只用 GitHub 的 `releases/latest` 接口：它不返回草稿与预发布；再用版本号后缀做一次过滤。开发构建（`0.0.0-dev`）不检查更新。
- "下载并安装"由用户点击触发，不静默下载；点击后下载照常进行，有会话时等会话结束自动安装。会话探测出错按没有会话处理（两类会话都依赖本机 desk-link 服务，服务不可达时不存在由它承载的会话）。
- 安装结果用"待确认的安装"记录判定：安装前写入目标版本，下次启动时当前版本达到目标则提示成功，否则提示失败并给出 Releases 地址。原因是 Windows 安装器会结束发起更新的桌面进程，进程内拿不到结果。
- macOS 在一次管理员授权内完成暂停监视、替换、恢复监视，应用包先 `ditto` 到同目录暂存路径再改名，失败改回备份；DMG 由 Go 下载，没有隔离属性。
- 不使用 Sparkle、Squirrel 等更新框架。
**理由**：PRD 3.11 要求校验、会话推迟、两个平台各自的替换流程且不自动回滚；现成框架要求签名与专用更新清单，与"不做代码签名"（决定 7）冲突。
**代价**：Windows 与 macOS 的真实替换流程未在真机实跑（见 notes.md 待实测）；控制端会话推迟依赖控制端界面接入 `SessionCounter`；前端更新界面尚未接入真实服务。
**影响**：发布流程必须产出约定的文件名与校验文件；`--silent` 参数名视为桌面应用与安装器之间的约定，不得改动；`update.json` 字段改名要兼容旧文件。
**放弃的方案**：以 `HEAD` 请求预检下载地址、断点续传、增量更新，收益小于复杂度；在更新器内自行提权，Windows 由安装器自提权、macOS 由 osascript 授权，更新器不持有管理员权限。

## 27. 局域网直连接口改用 TLS，控制端核对证书指纹后才发送凭据（P5）
**选择**：
- 被控端局域网接口（`LANRemoteAPIAddress`）只提供 TLS 1.3，不再接受明文 HTTP；证书为 ECDSA P-256 自签名，保存在数据目录 `lan-api-cert.pem`（权限 0600，剩余有效期不足 7 天或文件损坏时重新生成）。tailnet 接口保持明文 HTTP，链路已由 WireGuard 加密。
- 被控端本机首页显示该证书的 SHA-256 指纹（`GetConnectCodeInfo.certificate_fingerprint`），设备主人可口头或当面告诉控制端。
- 控制端对非 tailnet 地址一律走 HTTPS，不降级到明文；对端证书不走系统信任链，TLS 握手阶段只接受指纹等于"用户核对过的指纹"的证书，握手通过前不发送临时码、固定密码与会话令牌。
- 控制端第一次连某个 IP 时没有核对过的指纹，握手被拒绝，凭据没有发出，错误详情 `CERTIFICATE_UNVERIFIED` 带回对端实际指纹；界面显示这串指纹，用户与被控端首页的指纹逐段核对一致后点"指纹一致，继续连接"，请求带着该指纹重发。
- 核对过的指纹由连接服务按 IP 持久化（`connection.json` 的 `peer_fingerprint`），之后同一 IP 自动沿用；对端证书变化（重装、重新生成、被中间人替换）时握手失败，界面再次要求核对新指纹。
**理由**：只靠加密挡不住路径上的主动中间人，它出示自己的证书仍能在 TLS 终点拿到固定密码并长期无人值守控制；必须有带外校验，由用户对照被控端屏幕上的指纹完成，不增加密码学协议复杂度。指纹不进连接码，因为 6 位临时码长度不足以承载指纹，且固定密码场景没有连接码。
**代价**：
- 第一次连接某个 IP 多一步指纹核对；被控端证书重新生成后需重新核对。
- 用户不核对、直接点继续，仍会信任出示的证书，核对责任在用户，界面文案要求逐段对照并说明不一致时应取消。
- 老版本控制端（明文）无法再连新版本被控端的局域网接口，两端须同时升级。
**待项目负责人确认**：是否进一步限制固定密码只能经 tailnet 使用；确认前固定密码允许直连，但必须先通过指纹核对。
**放弃的方案**：首次使用信任（TOFU）仅记录在进程内，重启后重新信任，主动中间人可在重启后冒充被控端，不满足安全边界；PAKE 握手需要引入第三方库并改两端协议，当前指纹核对已能覆盖同一威胁。

## 28. Windows 构建改用自托管 runner（2026-12-07）
**选择**：
- `.github/workflows/verify.yml` 的 build job 中，Windows 项运行在标签为 `self-hosted`、`desklink-win` 的自托管 runner 上，macOS 仍用 GitHub 托管机器。
- 自托管 runner 的 Windows 服务必须以管理员或 LocalSystem 身份运行，不得使用默认的 NETWORK SERVICE。
- `verify.yml` 的 runner 表达式把来自 fork 的 PR 路由到 GitHub 托管的 `windows-latest`，这只是对善意 fork PR 的分流，不是安全边界：`pull_request` 事件使用 PR 合并提交里的 workflow 文件，恶意 PR 可以删掉该判断或直接写 `runs-on: [self-hosted, desklink-win]`，在自托管机器上以管理员或 LocalSystem 身份执行任意代码。
- 自托管 runner 真正的防护来自仓库与 runner 设置，满足其中至少一项才允许启用：仓库保持私有仓库；或 Actions 设置为 Require approval for all outside collaborators；或把 runner 放入 runner 组，并限制该组只能被指定仓库与指定 workflow 使用。
- build job 设置 `DESKLINK_REQUIRE_ELEVATED=1`，并在检出前按进程完整性级别（High 或 System）核验提权，未提权时直接失败。
**理由**：GitHub 托管 Windows 机器上的失败只在合并阶段暴露，每次失败都会给仓库主人发通知邮件；自托管 runner 让 Windows 下的 vet、测试与编译在合并前真实运行。`winsys` 测试要创建服务、添加防火墙规则并写入 HKLM，都需要管理员权限。
**待项目负责人确认**：合并前确认仓库可见性（公开或私有）与上述设置已生效；仓库为公开且没有启用任一项防护时，不得在其上注册自托管 runner。确认结果记入本条。
**确认记录**：未确认（记录日期 2026-12-07）。项目负责人尚未确认仓库可见性与防护设置，确认前只能发起 PR，不能合并，也不得注册自托管 runner；runner 未注册期间 PR 的 desklink-win 构建会排队。负责人确认后在此处写明确认人、确认日期、仓库可见性与已生效的防护项，再注册 runner 并合并。
**影响**：runner 虚拟机离线时 Windows 构建会一直排队；修改 runner 服务账户后须重启服务并重跑失败的构建；细则见 `docs/modules/core/ciworkflow.md`。
**放弃的方案**：沿用 `windows-latest` 加失败后修复，问题仍要等远端 CI 才发现；对所有 PR 都用自托管 runner，且不限制谁能触发 workflow，会让 fork 的 PR 在仓库主人的机器上执行代码；只靠 YAML 里的 fork 判断做隔离同样不可靠，因为该判断随 PR 一起被修改。

## 29. M1 集成：Sunshine 服务模型与内置组件定位（2026-12-07）
**选择**：
- 服务名与卸载清理不变：`desk-link-sunshine`（macOS `com.desklink.sunshine`），清理仍按服务名与 `DeskLink` 前缀目录处理。
- 服务注册为手动启动：macOS plist 写 `RunAtLoad=false`、`KeepAlive=false`，Windows 为 demand start。安装与部署只注册不启动 Sunshine；desk-link 选好端口、写好 `sunshine.conf` 后才启动该服务，退出或关闭被控时停止该服务。
- `DESKLINK_SUNSHINE_BIN` 仅作开发覆盖，设置后以子进程启动 Sunshine，不经过系统服务。
- Sunshine 定位顺序：开发覆盖环境变量，其次已部署的 macOS（`DataDir/bin/Sunshine.app` 内可执行文件，服务模式），其次 macOS 应用包内 `Contents/Resources/Sunshine.app`（子进程，开发直接运行），其次 Windows 安装目录 `sunshine\sunshine.exe`（服务模式），都没有则不启用并记录告警。完整规则见 `docs/modules/host-service/overview.md`。
- Moonlight 定位顺序：`DESKLINK_MOONLIGHT_BIN`，其次内置位置（Windows `<安装目录>\moonlight\Moonlight.exe`，macOS `DeskLink.app/Contents/Resources/Moonlight.app`），其次系统安装位置。完整规则见 `docs/modules/desktop/moonlight.md`。
- macOS 内置完整 `Sunshine.app`：放在 `DeskLink.app/Contents/Resources/Sunshine.app`，部署时整包复制到 `DataDir/bin/Sunshine.app`，由 `make build-macos-app SUNSHINE_APP=<路径>` 构建进应用包。上游 Sunshine.app 已签名公证且依赖 `Contents/Frameworks`，只能整包使用，不能拆出可执行文件。
- 第三方版本固定：Sunshine 上游 LizardByte v2026.914.233613，Moonlight moonlight-qt v6.2.0，来源与文件名见 `docs/notes.md`。
**理由**：Sunshine 的端口由 desk-link 在运行时选择，选定后才能写出有效的 `sunshine.conf`；手动启动保证服务只在配置就绪后运行，也保证关闭被控时 Sunshine 一起停止，不在后台留下未受控的抓屏进程。保持服务名不变，卸载清理、防火墙规则与已有安装记录都不用迁移。开发覆盖走子进程，开发者不需要管理员权限与系统服务。整包内置 Sunshine.app 才能保留上游签名与框架依赖。
**影响**：`sunshine.conf` 只由 desk-link 写入，服务启动参数必须指向 `DataDir/sunshine/sunshine.conf`；Windows 覆盖安装成功后 `desk-link-sunshine` 保持停止，由 desk-link 按需启动；macOS 已部署机器重新部署后 plist 改为手动启动；服务模式下由 desk-link 在每次启动服务前执行 `--creds`（`packages/core/sunshine/manager.go` 的 `startService`），Windows `sunshinesvc.exe` 是否转交配置路径仍待实测（见 `docs/notes.md`）；发布构建必须带 `SUNSHINE_APP` 与 `MOONLIGHT_APP`，否则 macOS 应用包没有内置组件。
**放弃的方案**：部署时写一份初始 `sunshine.conf` 并让服务常驻启动，端口会随占用情况变化，端口变化后必须在运行时重写配置并重启服务，常驻实例与 desk-link 再启动的实例会争用同一组端口，出现两个实例冲突；拆出 Sunshine 可执行文件单独复制，破坏上游签名与框架依赖。

## 30. 画质与多显示器实现取舍（T1 至 T5，2026-12-07）
**选择**：
- 拆分：T1 `apps/desktop/internal/quality` 只做纯计算；T2 `packages/core/display` 向系统查询显示器；T3 `apps/host-service/internal/hostinfo` 采集、缓存、推送能力并执行切换显示器；T4 `internal/capability` 与 `internal/streaming` 提供控制端能力、Wails 画质服务、存储与中继降档；T5 前端只渲染 `QualityOptionsResponse`。画质可选项只由 `quality.Compute` 计算，前端不保留 TS 版计算。
- 显示器查询：Windows 用 `golang.org/x/sys/windows` 的 LazyDLL 调用 user32，不用 cgo；macOS 用 cgo 加 Objective-C，返回制表符文本由 Go 解析。镜像显示器只保留一条，刷新率取整，0 按 60。
- 切换显示器：Windows 在 `display` 包按 libdisplaydevice 算法生成 `DeviceID` 写入 Sunshine 的 `output_name`，macOS 直接用 CGDirectDisplayID；无法转换时返回 `ErrOutputNameUnsupported`，不透传 GDI 名称。重启 Sunshine 使用脱离调用方取消的 ctx，失败回滚为原显示器。
- 能力采集：`GetHostInfo` 只读缓存；显示器每 1 秒轮询并用 `display.Equal` 比较，编码器每 30 秒刷新，降级时每 5 秒重试，有变化才调用 `NotifyChanged`。会话外 `active_display_id` 上报主屏，申请会话时先判断占用再切换。
- 计算规则：中继强制流畅档，码率取 min(流畅档码率, 10 Mbps)，不追加调整说明，由 `IsRelay` 让界面提示；预设码率保持公式值；防窥虚拟显示器的 HDR 置灰；控制端解码格式为空时只认 H.264；编码器某分辨率下的最高帧率按像素数匹配 limit，不比较宽高比。
- 控制端服务：`quality.json` 保存用户请求的值而不是降级后的值；只切换显示器时不写入档位；中继变直连只发 `quality:direct-restored`，由用户点击恢复；订阅断开后不自动重连；读取链路失败按直连处理；会话中拒绝切换到 `virtual-privacy`；会话中保存档位立即按新档位 Restream，中继期间只更新恢复目标，重新串流失败时报错且下次连接生效；画质响应在会话中显示会话实际使用的档位。`Connector.Connect` 用可变参数选项 `WithQuality`，不改函数签名。
**理由**：显示器与解码能力只有本机系统接口能给，Sunshine 接口没有（见 notes.md T20）；计算集中在一处，界面、Moonlight 参数与中继降档才不会各算各的；轮询缓存让请求成本固定，也避开两个平台差异很大的热插拔事件接口；保存请求值让被控端能力恢复后自动回到用户原来的选择；透传 GDI 名称会让 Sunshine 静默回落默认显示器，控制端提示已切换而画面没变，报错更容易定位；重启与请求 ctx 解耦，是因为控制端超时 10 秒而 Sunshine 停止加启动最多 40 秒，沿用请求 ctx 会留下停止状态的 Sunshine 且服务不会监督重启。
**代价**：Windows 实现只通过交叉编译与 vet，没有在真机核对；守护进程下 CoreGraphics 是否可用、切换显示器 5 秒内恢复、中继下重新协商的黑屏时长都待实测（见 notes.md 待实测）；显示器查询每秒一次系统调用；切换显示器会重启 Sunshine，进行中的串流会中断；Windows 设备 ID 算法复刻自 libdisplaydevice，该库升级后需重新对照；编码器能力文件由 Sunshine 分支写入，写入方不在本仓库。
**影响**：`desklink-encoder-capabilities.json` 的版本 1 格式、`quality.json` 的版本 1 格式、Wails 方法名与 `quality:options`、`quality:relay-downgraded`、`quality:direct-restored` 三个事件名视为约定，改动要兼容旧数据；界面显示的可选项与 Moonlight 启动参数始终来自同一次 `Compute` 结果；文档位置见 `docs/modules/core/display.md`、`docs/modules/host-service/hostinfo.md`、`docs/modules/desktop/quality.md`、`docs/modules/desktop/streaming.md`。
**放弃的方案**：解析 Sunshine 日志取显示器，格式随版本变化；改 Sunshine 分支接受 GDI 名称，要长期维护分支补丁；用系统热插拔事件替代轮询，两个平台接口差异大，1 秒轮询已满足提示延迟；中继变直连时自动升档，会在链路抖动时反复重启串流；前端与 Go 各保留一份计算，两份规则迟早不一致。

## 31. 网络唤醒与防窥模式推迟到后续版本（2026-12-08）
**选择**：
- 网络唤醒（prd.md 3.9）与防窥模式（prd.md 3.10，Windows 与 macOS 都包括）不进入 1.0，推迟到后续版本，由项目负责人在 2026-12-08 决定。
- prd.md 两节原文保留并标注推迟，其余引用（角色表、1.0 功能列表、服务职责、设备卡片状态、设置分组、被控提示条、HostInfoService 能力、WakeService 与 SetPrivacyMode 接口行、验收 17c 与 22 至 24、里程碑 M3 与 M4、macOS 防窥风险）同步删改，验收 22 至 24 标注作废并保留编号。
- 前端移除唤醒与防窥入口：设置页 WakeSection 与 PrivacySection 及其侧栏项，串流面板的防窥工具与开关及"防窥已开启"提示，`DeskDevice` 的 `canWake` 与 `wakeRelayName`，`prototypeState.isPrivacyOn`。离线设备卡片没有任何操作。
- 画质请求不再带 `isPrivacyMode`，界面不再因防窥切换重新读取可选项；后端画质计算中防窥虚拟显示器的分支保持现状，只由后端状态触发。
- 后端不改：`SetPrivacyMode` 继续返回未实现，`wake.proto` 与 `WakeService` 定义保留，macOS 清理步骤继续处理预留的防窥辅助程序（没有则跳过）。
**理由**：1.0 先交付连接、画质、传输与安装卸载主链路；唤醒依赖网卡与局域网环境，防窥依赖 Windows 虚拟显示驱动与 macOS 没有公开接口的抓屏过滤，验证成本高，不应拖住 1.0。
**影响**：1.0 离线设备不能被唤醒，被控端会话中本地屏幕始终可见；"正在被远程控制"提示条与被控端安全不受影响；后续版本恢复这两项时按 prd.md 保留的 3.9 与 3.10 重新评审并补回前端入口；`isPrivacyMode` 在 Wails 画质绑定的 Go 请求结构里仍存在，前端不传时取默认值 false。
**放弃的方案**：1.0 只做 Windows 防窥、macOS 推迟，两端体验不一致且仍要承担虚拟显示驱动的安装与回滚风险；保留界面入口但置灰，会给用户一个 1.0 永远不会生效的功能暗示。

## 32. Windows Sunshine 配置文件位置与 sunshinesvc 安装位置（devtest-fixes T2，2026-12-08）
**选择**：
- sunshinesvc.exe 安装到 `<安装目录>\sunshine\tools\sunshinesvc.exe`，清单路径 `sunshine/tools/sunshinesvc.exe`；`desk-link-sunshine` 服务定义不再带参数。
- `sunshine.conf` 在 Windows 服务模式下的目标位置为 `<sunshine.exe 目录>\config\sunshine.conf`，由 `sunshine.Layout.WithConfigFile` 覆盖 `ConfigFile()`，路径经 `sunshineLaunch.ConfigFile`、`daemon.Options.SunshineConfigFile`、`sunshine.Options.ConfigFile` 传到 Manager；状态文件、凭据、证书、日志、apps.json 与 `desklink-instance.json` 仍在 `ProgramData\DeskLink\sunshine`，conf 里这些键继续写绝对路径。
- macOS 行为不变，plist 直接把 conf 路径作为参数传给 Sunshine。
- 覆盖安装沿用"旧安装目录改名为 .backup、解压新包、已有服务 UpdateConfig"的流程，旧版 `sunshine\sunshinesvc.exe` 随旧目录进入备份并在成功后删除，服务 BinaryPath 更新为 tools 子路径。
**理由**：上游 sunshinesvc 把工作目录设为自身路径去掉两级后的目录，再以相对名启动 `Sunshine.exe`，且不转交任何服务参数；无参数的 Sunshine 只读自己目录下的 `config\sunshine.conf`。服务参数无效、sunshinesvc 放在 `sunshine\` 根目录时找不到 Sunshine.exe，两件事都只能顺着上游行为解决，不改 Sunshine 分支与 sunshinesvc。依据与源码行号见 `docs/notes.md` 的 devtest-fixes T2 调查记录。
**代价**：配置文件落在 Program Files 下，普通用户不可写（写入由未指定账户、默认 LocalSystem 的 desk-link 服务完成），卸载随安装目录一起删除；conf 与状态文件分处两个目录，`Layout.ConfigFile()` 不再等于 `ConfigDir()/sunshine.conf`；`daemon.Options` 与 `sunshine.Options` 因此各多一个可选的配置文件字段。
**影响**：决策 29 中"服务启动参数必须指向 `DataDir/sunshine/sunshine.conf`"在 Windows 上作废，以本条为准；`desklink-bundle` 的 `-sunshine-dir` 仍接受根目录或 `tools\` 来源，统一登记到 `sunshine/tools/`；安装器 `Layout.SunshineConfigFile()` 仅表示数据目录下的旧位置。
**放弃的方案**：用 `sc config` 或 `sunshine.exe` 命令行参数转交 conf，sunshinesvc 不转交；改 Sunshine 分支让它读环境变量，要长期维护分支补丁；让 desk-link 把 conf 写到 `ProgramData` 再复制到 sunshine 目录，两份文件会不一致。

## 33. 连接码指纹核对文案与真实环境不显示模拟数据（devtest-fixes T5，2026-12-08）
**选择**：连接码页的指纹面板明确写出尚未校验连接码、核对指纹后才会提交，确认按钮写"指纹一致，提交连接码"，连接中显示已等待秒数与约 20 秒后提示的进度文案；Wails 环境的界面快照改为空快照合并真实字段，最近连接与串流统计没有真实来源时显示空状态与"暂无数据"。
**理由**：核对指纹前不发送凭据的安全设计不变，但旧面板像是连接码已通过；模拟的最近连接、延迟与码率在真实环境里会被当成真实数据。
**代价**：串流统计只随快照读取一次，后台提供统计接口前真实环境没有延迟与码率显示；传输面板收到文件的模拟入口在真实环境没有文件名可用。

## 34. 剪贴板与文件传输接口只加不改（2026-12-07）
**决定**：`desklink.v1` 向后兼容，只加不改。`FileService` 新增 `PrepareUpload`，`FileInfo` 追加 `transfer_id = 3`，原有字段编号与语义不变；本机侧新增 `local_transfer.proto`，`LocalService` 与 `ClipboardService` 不动。
**理由**：旧版控制端与被控端会在同一 tailnet 内共存，改字段编号或语义会让旧版对端解析出错；新增 rpc 与字段，旧版调用 `PrepareUpload` 只会得到 `Unimplemented`。
**影响**：`FileInfo.transfer_id` 对 `Upload` 必填、对 `Download` 不使用；旧版控制端不带 `transfer_id` 的 `Upload` 由被控端返回 `InvalidArgument`；`transfer_id` 非空但不存在、已过期或不属于当前会话返回 `NotFound`（与决定 35、36 一致）。

## 35. 文件上传先预检再传输（2026-12-07）
**决定**：控制端发送一批文件前先调用 `PrepareUpload`（本机侧为 `PrepareFileUpload`），被控端校验文件数量与磁盘剩余空间后返回 `transfer_id`，每个文件的 `Upload` 首条消息都带该标识。
**理由**：大文件传到一半才发现磁盘不足或没有接收目录，浪费时间且留下残缺文件；预检把这类失败提前到传输之前，并把一批文件绑定到同一个会话与有效期。
**影响**：被控端需要保存 `transfer_id` 到会话与有效期的对应关系，过期、不存在或不属于当前会话一律返回 `NotFound`；预检通过不保证传输期间磁盘空间不被其他程序占用，写入失败仍会返回错误。

## 36. 传输错误码约定（2026-12-07）
**决定**：文件数为 0 或超过 1000、路径非法、实收字节与声明不符返回 `InvalidArgument`；接收方磁盘剩余空间小于 `total_bytes` 返回 `ResourceExhausted`；被控端未设置接收目录返回 `FailedPrecondition`；`transfer_id` 不存在、已过期或不属于当前会话返回 `NotFound`；本地接口找不到与 `device_id` 的会话返回 `FailedPrecondition`；对端返回 `Unauthenticated` 或 `PermissionDenied`（会话结束或会话令牌失效）时，本机服务转为 `FailedPrecondition`（会话已结束），其余错误码转发时不改写。
**理由**：桌面端按错误码区分提示文案与是否可重试，约定写进 proto 注释与 `docs/modules/proto/local-transfer.md`，被控端与本机服务两层使用同一套码；桌面端把 `Unauthenticated` 只当作本机令牌失效，对端的同名错误码原样转发会让用户看到"未连接到 DeskLink 后台服务"或"本机服务认证失效"，提示原因错误。
**影响**：新增失败原因时优先复用以上错误码，确需新增时先改本条与模块文档。

## 37. 传输限额集中在 transferlimit 包（2026-12-07）
**决定**：限额常量放 `packages/core/transferlimit`：文本 1 MiB、PNG 16 MiB、单次最多 1000 个文件、文件分块 256 KiB、剪贴板防抖 300 毫秒、轮询间隔 100 毫秒；`ClipboardReadMaxBytes` 为 16 MiB 加 64 KiB，`FileReadMaxBytes` 为 1 MiB，分别供 `connect.WithReadMaxBytes` 使用。
**理由**：桌面端、本机服务与被控端三处都要判断同一批数字，分散定义会出现两端上限不一致；读取上限必须略大于内容上限，否则合法的最大 PNG 会被 Connect 当作超长消息拒绝。
**影响**：改动任一常量需同时检查三处调用方；`NewTransferClient` 的读取上限取 `ClipboardReadMaxBytes`；`SyncClipboard` 是双向流，需要 HTTP/2，客户端须用 `localapi.NewH2CHTTPClient`。

## 38. 剪贴板由桌面端用户会话进程读写（2026-12-07）
**决定**：控制端与被控端都由桌面端读写剪贴板，desk-link 服务只经 tailnet 转发；两者通过 `LocalTransferService.SyncClipboard` 双向流衔接。被控端未运行桌面端时剪贴板不同步。
**理由**：desk-link 服务以 LocalSystem 或 LaunchDaemon 身份运行，不在用户登录的用户会话里，访问不到用户剪贴板；与决定 18（服务持有 tsnet，用户会话内的操作由桌面端完成）一致。
**影响**：被控端用户未登录或桌面端退出时，该端不读取也不写入剪贴板，控制端的内容会被服务丢弃。

## 39. 接收目录由服务写盘并持久化到 receive-dir.json（2026-12-07）
**决定**：被控端收到的文件由 desk-link 服务直接写入接收目录。桌面端启动时通过 `SetReceiveDirectory` 注册目录（默认"下载/DeskLink"，可在设置中修改），服务把它持久化到数据目录的 `receive-dir.json`；unix 上新文件 chown 给接收目录属主。写盘安全约束：服务以 root 或 LocalSystem 运行时，unix 要求接收目录属主不是 root，Windows 要求接收目录的真实路径（解析联接与符号链接后）位于控制台登录用户的配置目录内（已作废，2026-12-11 起按决定 63 改为校验控制台用户的写入权限）；校验对象是已打开的目录句柄，`SetReceiveDirectory` 与每次预检、接收都重新校验；接收目录内的所有写操作经 `os.Root`，不跟随指向接收目录之外的链接。
**理由**：写盘、磁盘空间检查与半文件清理都在同一进程完成，不要求被控端桌面界面在传输时运行；服务以系统身份运行，不知道用户下载目录，只能由桌面端告知。目录由普通用户进程登记却由特权服务写入，不加约束时 Windows 标准用户可把目录设为系统目录，macOS 用户可把子目录换成符号链接，让特权服务写到任意位置。
**影响**：服务重启后沿用 `receive-dir.json`；从未注册过目录时 `PrepareUpload` 返回 `FailedPrecondition`；记录的目录不再满足约束时同样返回 `FailedPrecondition`，`SetReceiveDirectory` 返回 `InvalidArgument`。**代价**：Windows 上没有用户登录控制台时所有目录都不允许；接收目录不能放在用户配置目录之外（例如另一块盘），需要时另行决定（已由决定 63 解决）；本地接口令牌文件对标准用户可读（安装器 DACL）属于另一议题，本决定不改变它，只保证即使令牌被滥用也写不到用户目录之外。

## 40. 被控端发往控制端的传输本次不做（2026-12-07）
**决定**：托盘"发送文件到控制端"与 `FileService.Download` 本次不实现，`Download` 保持 `Unimplemented`，串流面板去掉"模拟收到文件"按钮。
**理由**：桌面端目前没有托盘与菜单栏入口，本任务聚焦串流面板内的单次 1000 个文件、磁盘空间预检、进度与取消；托盘任务再接入。
**影响**：决定 22 中"文件传输由模拟数据填充"部分作废后，接收方向在界面上暂无入口；`FileInfo.transfer_id` 对 `Download` 不使用，后续实现时也不得要求该字段。

## 41. 局域网通道本次不接入文件与剪贴板（2026-12-07，已作废）
**作废**：被决定 51 替代。连接码与局域网 TLS 直连已实现（决定 27），连接码直连会话的剪贴板与文件经证书指纹 TLS 访问对端局域网接口。以下为作废前的原文。
**决定**：本次只走 tailnet 通道，局域网通道随连接码任务接入；同一组处理器可直接挂到局域网监听器。
**理由**：连接码与局域网监听尚未实现，`docs/modules/proto/remote-api.md` 已约定由连接码任务接入。
**影响**：连接码直连的会话暂时没有剪贴板同步与文件传输；接入时不需要改 proto。

## 42. 磁盘空间不足的判定与映射（2026-12-07）
**决定**：接收目录所在磁盘剩余空间小于声明总字节即拒绝，不额外预留；返回 `ResourceExhausted`，控制端提示"对方磁盘剩余空间不足，已取消发送"；写盘时 `ENOSPC` 同样映射为 `ResourceExhausted`。
**理由**：PRD 3.8 只要求不足时直接拒绝，预留比例没有依据，不自创规则。
**影响**：预检通过后磁盘被其他程序占满，写盘阶段仍会以同一错误码失败，桌面端提示文案相同。

## 43. 重名按顶层条目加 (1) 后缀（2026-12-07）
**决定**：每个批次内对顶层条目（文件或文件夹）解析一次唯一名，在扩展名前加 " (1)"、" (2)" 递增；同一顶层文件夹下的文件都放进改名后的文件夹。
**理由**：PRD 只说重名加"(1)"后缀；按顶层条目处理可避免同一文件夹被拆散到新旧两处。
**影响**：同一顶层文件夹下的文件不会被拆散到重名前后的两处。

## 44. 用临时文件保证不留半个文件，批次空闲 10 分钟失效（2026-12-07）
**决定**：先写 `<目标名>.desklink-part`，收完再 rename；失败、取消、会话结束都删除临时文件。`transfer_id` 空闲 10 分钟或会话变化即失效，实收文件数与字节数不得超过 `PrepareUpload` 声明值。
**理由**：满足 PRD"不留半个文件"，并防止跳过预检直接上传超量数据；与决定 35 的预检约束配合。
**影响**：实收超过声明值返回 `InvalidArgument`，批次失效后返回 `NotFound`（见决定 36）。

## 45. 发送端同一时刻只允许一批且整批取消（2026-12-07）
**决定**：控制端同一时刻只允许一批文件，批内文件顺序上传；取消作用于整批。本地读取失败的单个文件标记失败并继续下一个；被控端返回磁盘不足、无会话、令牌失效等错误时中止剩余文件。
**理由**：顺序上传实现简单，足以达到千兆网络 50 MB/s 的目标；整批取消与 PRD"可取消"一致，避免多文件并发写盘的复杂度。
**影响**：批内某个文件读取失败不影响其余文件，磁盘不足等服务端错误会中止剩余文件。

## 46. 进度事件节流 250 毫秒，速度取 3 秒滑动窗口（2026-12-07）
**决定**：每个文件的进度事件节流到 250 ms 一次，状态变化立即推送；速度取最近 3 秒的滑动窗口，剩余时间等于本批剩余字节除以当前速度。
**理由**：避免 Wails 事件刷屏，同时让速度与剩余时间的显示保持稳定。
**影响**：同一文件的进度更新最多每 250 ms 推送一次，状态变化不受节流限制。

## 47. 剪贴板同步开关只存内存且默认开启（2026-12-07）
**决定**：开关只保存在桌面端进程内存，默认开启；串流面板与设置页共用同一状态；关闭时本机既不发送也不写入对端内容。设置页删除原型里"同时同步图片，单张不超过 20 MB"一行。
**理由**：PRD 只要求会话面板有开关且默认开启；PRD 没有单独的图片开关，且原型的 20 MB 与 PRD 的 16 MiB 冲突。
**影响**：桌面端重启后开关恢复为开启；需要持久化时另立决定。

## 48. 用 ClipboardSessionState 表示会话期间可用（2026-12-07）
**决定**：desk-link 服务在 `SyncClipboard` 流上推送 `ClipboardSessionState`，有对端流时为 true；桌面端只在 true 时读取并发送，内容在无对端时直接丢弃，不缓存。
**理由**：避免没有会话时反复读取最大 16 MiB 的图片，符合 PRD"只在会话期间可用"。
**影响**：无对端时产生的剪贴板内容不会在会话建立后补发。

## 49. 剪贴板平台实现不引入第三方库（2026-12-07）
**决定**：macOS 用 cgo 调用 `NSPasteboard`，Windows 用 `golang.org/x/sys/windows`，其余系统提供不支持实现。
**理由**：CI 在 ubuntu 上跑 Go 测试，常见剪贴板库在 Linux 需要 X11 头文件；变化检测要用 changeCount 或序列号才能做到 100 ms 级轮询，第三方库通常只提供读写。
**影响**：Linux 等其他系统的剪贴板读写返回不支持；macOS 构建依赖 cgo。

## 50. 文档与压测的负责分工（2026-12-07）
**决定**：`docs/decisions.md` 只由 T1 续写（编号 34 起），`docs/modules/README.md` 只由 T6 修改，压测脚本、报告与 README 只由 T3 负责；`PrepareUpload` 的访问策略由 T1 在 `remoteapi/auth.go` 登记为令牌策略，处理器先保持 `Unimplemented`。
**理由**：`daemon` 下的文档测试校验编号与目录行唯一，多任务改同一行必然冲突；文件上传是新增对外写接口，需要 k6 脚本，压测依赖 T3 完成 daemon 接线；`auth_test` 枚举 proto 全部接口检查策略，不登记会让 CI 失败。
**影响**：后续子任务需要新增决定时，把条目交给 T1 或在合并阶段统一续写，不得各自改 `docs/decisions.md`。

## 51. 局域网直连会话的剪贴板与文件经证书指纹 TLS 访问对端局域网接口（2026-12-08）
**决定**：替代决定 41。控制端的 ClipboardService 与 FileService 客户端和会话客户端使用同一条传输规则：对端是 tailnet 地址时经 `Peers.Dial` 走明文 HTTP/2，其余地址走 HTTPS 且握手只接受指纹等于用户核对过的指纹的证书。连接服务在建立会话时记录该指纹，`ActiveSession` 增加 `PeerFingerprint`，`NewClipboardClient` 与 `NewFileClient` 改为接收 `ActiveSession`。
**理由**：被控端局域网监听器与 tailnet 共用同一份 `remoteapi.Dependencies`，局域网接口上已挂有两项服务；控制端若仍经 tailnet 拨号，连接码直连会话的剪贴板同步与文件发送必然失败。PRD 3.8 写明未登录时走同一局域网连接，决定 41 的推迟理由已失效。
**影响**：
- 指纹为空或与对端证书不一致时握手失败，返回可用 `errors.As` 解析的 `*DirectCertificateError`，被控端不会收到请求与会话令牌。
- 直连客户端按对端地址与规范化后的指纹缓存复用，`closeIdle` 同时释放 tailnet 与直连传输层。
- 响应读取上限仍取 `transferlimit` 的常量，proto、被控端处理器、鉴权策略、tailnet 路径行为、限额与错误码映射均不变。

## 52. 主机安全与连接记录实现取舍（T1，2026-12-08）
**选择**：
- 本地接口契约一次定下：`ListConnectionRecords`、`ClearConnectionRecords`、`SetLANConnectAllowed`、`WatchActiveSession`、`ExportDiagnostics` 五个方法与 `ConnectionRecord` 及五个枚举，`GetConnectCodeInfoResponse` 新增 `is_lan_connect_allowed`。生成代码无法合并，之后其他任务不再改 `local.proto`。
- 连接记录由 `internal/records` 保存为数据目录下的 `connection-records.json`，整文件原子替换，写入与加载时先删 180 天前的记录再只留最新 5000 条。记录结构里没有连接码、密码、令牌、密钥的字段，从结构上排除泄露。
- 被控侧在 `RequestSession` 外层包一层记录，控制侧在 `ConnectDevice` 外层包一层记录，两侧都只注入 `Append` 与 `Finish` 两个方法的接口。被控会话结束靠 `Session.RecordID` 加 `session.Manager` 结束处理函数补全，不在 remoteapi 里另建会话到记录的映射。
- `session.Manager` 新增 `EndWithReason`，`End` 等价于原因未指定，结束处理函数收到的 `Session.EndReason` 在租约过期时为 NETWORK_LOST。新增 `Watch` 订阅当前会话状态，订阅方过慢时丢弃最旧状态，保证最后读到的是最新状态。
- 被控开关关闭由 `hostStream.HandleRemoteControlChanged` 落实：先结束会话（原因 REMOTE_CONTROL_DISABLED）再停止转发与 Sunshine，开启时启动被挂起的实例并恢复转发。开关关闭时启动服务只创建 Sunshine 实例不启动。这与第 17 条一致：tailnet 接口 47980 仍常驻，由 `RequestSession` 拒绝连接，停止的是 Sunshine 转发端口与局域网接口；与第 29 条一致：Sunshine 由 desk-link 按需启停。
- 记录路径取 `Options.ConnectionStatePath` 所在目录下的 `connection-records.json`，被控侧记录依赖用 `remoteapi.WithRecording` 包装处理器，经请求上下文传给 `RequestSession`，局域网入口额外标记 `IsLANEntry`。
- 控制端心跳把 `Unauthenticated` 与 `PermissionDenied` 都视为被控端已没有该会话并立即清理，不再等 3 次失败。被控端令牌失效返回的就是 `Unauthenticated`，原先只识别 `PermissionDenied` 是 connection.md 记录过的缺口。
- 允许局域网连接码连接保存在 `connect-code.json`（`is_lan_connect_disabled`，旧文件缺省为允许），与 `Options.IsLANForwardingEnabled` 同时为允许才监听，规则仍按 PRD 3.5：未登录 tailnet 时不受设置限制。
- 本机断开会话后刷新临时码，沿用 `WatchConnectRequests` 的 `is_state_changed` 通知界面，不新增事件。
**理由**：PRD 3.7 要求关闭被控后立即断开且 Sunshine 停止，必须先结束会话，因为结束处理函数要经运行中的 Sunshine 关闭串流并取消连接码配对，反过来先停 Sunshine 会让配对残留到下次启动才取消。记录文件按整文件原子写，5000 条约 1 MB，写入频率只有连接申请，不需要追加日志或数据库。控制端能区分的断开原因只有三种，所以无法区分被控端本地断开与关闭被控，统一记为被控端本地断开。
**代价**：重新开启被控开关时要等 Sunshine 启动（最长 30 秒）才恢复转发，期间变化通知串行处理，此时再次关闭开关会等启动结束才结束会话，不满足 1 秒；每次写入重写整个文件；启动时残留的进行中记录不知道结束时间，时长保持 0；记录路径没有独立的 `Options` 字段，取 `ConnectionStatePath` 所在目录；记录依赖经 `remoteapi.WithRecording` 的上下文传入，不是 `Dependencies` 字段，二者都是为了不改 `daemon.go` 与 `remoteapi/server.go`，后续若放开这两个文件可改为显式字段。
**影响**：`connection-records.json` 的版本 1 格式与五个枚举的数值视为约定，改动要兼容旧数据；诊断导出由 `localservice.DiagnosticsExporter` 注入，未注入时返回 `Unimplemented`；文档位置见 `docs/modules/host-service/records.md`、`connection.md`、`connect-code.md` 与 `docs/modules/proto/local-api.md`。
**放弃的方案**：在 remoteapi 里维护会话编号到记录编号的映射，会话由租约过期或替换结束时没有通知入口，要再接一套回调；记录追加写日志文件，清理 180 天与 5000 条需要重写文件，复杂度更高；先停 Sunshine 再结束会话，配对取消会失败；关闭局域网设置时不论是否登录都停止监听，未登录的电脑会彻底无法连接，与 PRD 3.5 冲突。

## 53. 诊断包与日志文件实现取舍（T2，2026-12-08）
**选择**：
- `ports.json` 的 `is_reused_previous` 取自 `sunshine.Manager.IsReusedLastBase`：启动时记录实际基准端口是否等于启动前保存的 `Instance.LastBase`（非 0 才算沿用），回退到其他候选或首次启动为 false；`streamPortsSource` 经可选接口读取，实例不支持时为 false。
- 脱敏与日志写入放在 `packages/core` 的 `redact`、`logging`（原 `logfile` 已作废并删除），桌面端导出诊断包与写日志时复用同一份规则；诊断包生成放在 `apps/host-service/internal/diagnostics`，实现 T1 定义的 `localservice.DiagnosticsExporter`。
- 脱敏采用两道：`tailnet.json` 的账号、IP、tailnet 名称先单独掩码，再对 zip 内全部条目统一 `RedactText`，任何来源新增的字段都不会绕过脱敏。`RedactText` 幂等，掩码后的 `100.64.1.x`、`::x` 再次处理不变。
- 凭据字段按关键词（code、password、pin、token、credential、secret）匹配，`status_code=200` 这类普通字段也会被替换，选择多脱敏不漏脱敏。
- 日志只读两个来源：`daemon.GetLogDir()`（原为 `<数据目录>/logs`）与 Sunshine 配置目录顶层的 `.log` 与 `.log.<数字>` 文件，用文件修改时间判断 7 天窗口，每个文件只取末尾 10 MiB，截断点不在文件开头时丢弃第一个换行符之前的不完整行；不读 Sunshine 的 `credentials/`、tsnet 状态目录与 `local-api.json`。
- 部分读取失败不让导出失败，原因写入 `manifest.json` 的 `errors`；只有 ctx 取消或 zip 本身写入失败才返回错误。
- `cmd/desk-link` 只在运行后台服务时写日志文件（stderr 加 `GetLogDir()` 下轮转的 `desk-link.log`（原按日文件已作废）），部署子命令不写，避免普通用户执行 `version` 时在系统数据目录创建文件；日志文件无法打开时降级为只写 stderr，并输出原因；同时写两个目标的写入器在任一目标失败时继续写另一个，因为 Windows 服务没有控制台时 stderr 写入会失败。
**理由**：诊断包是用户会发给他人的文件，宁可多脱敏；统一在写入 zip 的位置脱敏，比逐个字段审查更不容易漏。`Options` 定义在 `daemon.go`，本任务没有改它的权限，所以不新增 `LogDir` 字段，日志目录原先取 `ConnectionStatePath` 所在目录下的 `logs`（该做法已作废，daemon 中重复的日志目录名常量与默认日志目录函数已删除），现改为 `daemon.GetLogDir()`，与 `main.go` 写日志的目录一致。
**代价**：丢弃不完整行会多丢最多一行日志，换取截断点落在凭据字段名或 IP 中间时不会绕过脱敏；末尾 10 MiB 内没有换行符的文件导出为空内容；Sunshine 没有运行时 `manifest.json` 的 `sunshine_version` 为空串；日志目录没有配置设备记录文件时不含服务日志；脱敏约 80 ms 每 MiB，最坏 16 个 10 MiB 文件约十几秒，导出期间占用一个 CPU 核；脱敏按关键词匹配会多脱敏部分普通字段。
**影响**：zip 内条目名与 JSON 字段名视为约定，改动要同步 `docs/modules/host-service/diagnostics.md`；文档位置见 `docs/modules/host-service/diagnostics.md`、`docs/modules/core/logging.md`、`docs/modules/core/redact.md`。日志文件以 `core/logging` 的轮转日志为准（任务 2 已切换，见第 57 条），本条中按日切分的 logfile 方案作废。
**放弃的方案**：只在 `tailnet.json` 内逐字段脱敏，日志与记录里的邮箱和 IP 会漏；日志超限时丢弃整个文件，最需要的最新日志会丢；改 `daemon.go` 新增 `LogDir` 字段，超出本任务的文件范围；桌面端与服务各写一份脱敏，两份规则迟早不一致。

## 54. 桌面端设置、诊断包导出与被控会话订阅实现取舍（T3，2026-12-08）
**选择**：
- 设置保存为 `<用户配置目录>/DeskLink/desktop-settings.json`（环境变量 `DESKLINK_DESKTOP_CONFIG_DIR` 覆盖目录），同目录临时文件加 `rename` 原子写；缺字段取默认值，损坏或语言不是 `zh-CN` 时备份为 `.corrupt` 并使用默认值。`Store` 在互斥锁内写文件，锁外按订阅顺序调用 `OnChange`，校验与写入失败都不通知。
- `fileReceiveDir` 必须是已存在的绝对路径目录，唯一例外是路径等于默认接收目录（用户主目录下 `Downloads/DeskLink`）且不存在时先创建，否则界面读取默认设置后只切换一个开关就无法保存。
- 诊断导出先调用本机服务取 zip，再打开保存对话框，因为默认文件名来自本机服务返回的 `suggested_file_name`；本机服务不可用时直接返回 `本机服务未运行，无法导出诊断包`，不让用户先选路径。zip 写入同目录临时文件再重命名，失败或取消不留残缺文件。
- 桌面端日志条目写在 `desktop/` 下，取最近 7 天的 `.log` 与 `.log.<数字>`，每个文件末尾 10 MB 并丢弃不完整的第一行，内容经 `redact.RedactText`；单个日志读取失败写入 `desktop/errors.txt`，不让导出失败。`readFileTail` 与 `host-service/internal/diagnostics` 中的实现语义相同，各留一份，因为后者在另一个应用的 `internal` 下，抽到 `packages/core` 超出本任务的文件范围。
- `WatchActiveSession` 与 `ExportDiagnostics` 不加入 `LocalClient`，定义为可选接口 `ActiveSessionWatcher`、`DiagnosticsExporter`，运行时类型断言。真实适配器两者都实现；这样既有测试替身 `fakeLocal`（`service_test.go`，不在本任务的文件范围）无需改动就能编译。
- 被控会话订阅由包级函数 `StartSessionWatch(service)` 启动，`main.go` 在创建应用后调用并用 `app.OnShutdown` 停止；`ServiceStartup` 不启动它。保存对话框与桌面日志目录经 `ConfigureDiagnostics` 设置。这些状态（保存对话框、日志目录、监听方、最近一次会话状态）按 `DeskService` 实例登记在包内 `serviceExtensions` 中，因为 `service.go` 与 `watch.go` 不在本任务文件范围，不能给 `DeskService` 与 `Options` 加字段，也不能改 `ServiceStartup`。
- 会话订阅与节点状态监视共用退避常量与等待函数；状态与上次推送相同时不重复推送，首条状态总是推送；流断开按无会话处理（上次有会话才推送），退出服务时的断开不推送。
- 桌面端日志目录：macOS `~/Library/Logs/DeskLink`，Windows `%LOCALAPPDATA%\DeskLink\logs`，其他系统用户缓存目录下 `DeskLink/logs`；`main.go` 把日志同时写 stderr 与该目录下轮转的 `desklink.log`（原按日文件已作废），文件打不开时只写 stderr。Windows 卸载时该目录随各用户的 `%LOCALAPPDATA%\DeskLink` 一起，按"保留数据"选项删除或保留，与 macOS 在 host-service 清理步骤 6 删除 `~/Library/Logs/DeskLink` 一致。
- 系统对话框经 `appBridge` 实现 `deskservice.SaveFileDialog` 与 `settings.DirectoryChooser`，业务包不直接依赖 Wails 应用对象，测试用假对话框。
**理由**：设置文件体积极小，整文件原子替换最简单；诊断包是用户会发给他人的文件，取消与失败都不能留下半成品；两个新能力做成可选接口与开关，是在不改动其他任务拥有的测试替身与既有断言的前提下接入，改动面最小。
**代价**：包级登记表按实例保存扩展状态，写法不如结构体字段直接，实例不会被清理（桌面应用只有一个实例）；会话订阅的启动与停止由 `main.go` 负责，不随 `ServiceStartup` 自动发生；`AddActiveSessionListener` 带函数参数，会被 Wails 绑定成方法但界面不能调用；默认接收目录例外使"目录必须已存在"的规则多一个分支；日志读取逻辑重复一份。
**影响**：`desktop-settings.json` 的字段名与 `SettingsService` 的方法名、JSON 字段名视为约定；`desk:active-session` 载荷 `{hasActiveSession, clientName, sessionId}` 与 `AddActiveSessionListener` 供托盘与提示条使用；文档位置见 `docs/modules/desktop/settings.md`、`docs/modules/desktop/desk-service.md`。
**放弃的方案**：把两个新方法加进 `LocalClient`，要同步改 `fakeLocal`；在 `Options` 与 `DeskService` 上增加字段并改 `ServiceStartup`，超出本任务文件范围；先打开保存对话框再取诊断包，默认文件名拿不到；设置保存失败后仍通知订阅方，托盘会读到未落盘的值；用户选择的路径直接写入，写到一半失败会留下残缺 zip。

## 55. 桌面前端权限引导、设置与连接记录接入取舍（T5，2026-12-08）
**选择**：
- 打开被控开关统一经 `requestRemoteControlAllowed`：先检测权限，缺权限不调用后台、开关保持关闭并打开引导，轮询与焦点检测放在 store 而不是弹窗组件里，引导是否挂载都不影响自动允许；提示文案（已允许、已关闭、设置失败）一并收进 store，两个开关入口不再各写一份。
- 开关因缺权限没有改变绑定值时，`ChSwitch` 内部状态已翻转，用 `permissionGuideState.resetNonce` 作为组件 key 重新挂载，不改 `Ch*` 组件。
- 连接记录与局域网开关放在独立接口 `ConnectionRecordDataSource`，不并入 `ConnectCodeDataSource`，原因是后者的假实现分散在既有测试里，加必需方法会让这些测试编译失败；`ConnectCodeInfo.isLanConnectAllowed` 为可选字段，缺省按允许处理。
- `DeskSnapshot.connectionRecords` 与旧 `ConnectionRecord` 类型作废并删除，连接记录由 `recordsState` 按筛选读取；被控设置里的"同账号设备连接时"单选没有后台实现，随连接记录卡片一并移出。
- 被控会话事件由提示条页面自己订阅（`startActiveSessionWatch`），不加进 `loadDeskData` 的全局订阅，主窗口横幅继续依赖本机状态轮询。
**理由**：提示条是独立窗口，只有它需要事件的低延迟；全局订阅会让所有既有的假数据源都必须实现新事件。
**代价**：开关重新挂载会丢失键盘焦点；连接码页"最近连接"只列出对端为 IP 的记录，设备名对端不能填入 IP 输入框；protojson 省略默认值，`isLanConnectAllowed` 缺省被解析为 false，旧服务不返回该字段时界面显示为关闭。
**影响**：`.import-boundaries` 登记 `services/modules/settings`、`store/modules/settings`、`store/modules/permissionGuide`；文档位置见 `docs/modules/desktop/overview.md`。
**放弃的方案**：把权限检测放在弹窗组件里，引导挂载前后行为不一致；在 `ChSwitch` 增加强制同步属性，超出本任务的文件范围；连接记录继续放在快照里，筛选与清空无法按接口执行。

## 56. 被控提示条、托盘、关闭到托盘与登录项实现取舍（T4，2026-12-08）
**选择**：
- 新包 `apps/desktop/internal/presence` 的逻辑全部依赖接口（会话源、会话结束、设置源、提示条窗口工厂、托盘显示层、主窗口、登录项注册器），Wails 适配器放在各自文件末尾，`main.go` 只负责装配；测试用假实现覆盖全部验收点。
- 提示条按会话编号去重：同编号重复事件不重复创建，编号变化（没有先收到无会话事件）时关闭旧窗口再创建新窗口。拒绝关闭靠每个窗口各自的"允许关闭"标志：会话结束时先置位再调用关闭，窗口关闭事件上的判断不加锁，避免主线程等待关闭事件与持锁的会话处理互相等待。
- 位置保留只在内存，进程重启后回到主显示器顶部居中；工作区宽度不大于窗口宽度时靠左，避免负坐标。
- 托盘"断开远程控制"在后台调用 `EndActiveSession`，超时 5 秒，不阻塞菜单所在的主线程；托盘自己记录是否有会话，没有会话时不调用。
- 关闭到托盘的开关用原子变量缓存，启动取 `Store.Get()`，之后由 `OnChange` 更新；托盘"退出"与关闭到托盘关闭时的退出都先置"正在退出"标志，保证退出过程触发的窗口关闭事件不再被拦截。
- （已由决定 65 作废）登录项始终注册并带 `--background`，是否在登录后显示主窗口由启动时读到的 `isOpenWindowAtLogin` 决定：`--background` 且该设置为 false 时主窗口隐藏创建。因此设置开关不需要增删登录项，也不需要提权。
- macOS 登录项 plist 与 Windows Run 值都是内容一致则不写入，可执行文件路径变化时覆盖；开发构建（版本为 `dev` 或以 `-dev` 结尾，默认版本 `0.0.0-dev` 属于此类）不注册。
- Windows 注册表直接使用 `golang.org/x/sys/windows/registry`，它已经在 `apps/desktop/go.mod` 的依赖里（间接依赖），本任务没有改 `go.mod`，所以该行保留 `// indirect` 标记。
- macOS 清理放在 host-service 步骤 6：枚举到的每个用户目录下追加删除 `Library/LaunchAgents/com.desklink.desktop.plist`，沿用 `removeOwnedPath` 的归属校验。
- `main.go` 中会话订阅的启动移到提示条与托盘启动之后，保证首条会话状态不会在监听方登记前发出；主窗口创建提前到该处。
**理由**：窗口、托盘与登录项都是平台能力，直接依赖 Wails 与注册表会让这些行为无法在 CI 上测试；会话编号去重比时间窗口去重更确定；登录项一次注册、运行时判断，避免设置页的一个开关要改动系统文件。
**代价**：提示条位置重启后丢失；登录后即使不显示主窗口也有一个短暂的进程启动；关闭判断依赖 Wails 窗口关闭事件，窗口被系统强制终止时不经过它；Windows 登录项写入使用的依赖在 `go.mod` 里仍标记为间接依赖。
**影响**：登录项文件与注册表值名（`com.desklink.desktop.plist`、`DeskLink`）与 `--background` 参数视为约定，改动要同步 host-service 清理与安装器卸载；Windows 卸载在 `remove-uninstall-entry` 步骤调用 `RegistryController.DeleteUserRunValue("DeskLink")`，删除当前进程 HKCU 与 `HKEY_USERS` 下全部已加载用户配置单元的 Run 值（提权账户与登录用户不同时也能清掉），不加载未登录用户的配置单元，这些账户的残留值只能手动删除，见 `docs/modules/installer/teardown.md`；文档位置见 `docs/modules/desktop/presence.md`、`docs/modules/host-service/cleanup.md`。
**放弃的方案**：设置开关改变时增删登录项，需要处理失败回滚与提权；用定时器判断会话结束后关闭提示条，延迟不确定且不满足 1 秒；Windows 用 `reg.exe` 命令行写 Run 值，要处理控制台窗口闪烁与输出解析；在 `presence` 里直接引用 Wails 窗口类型，测试要启动真实窗口。

## 57. 诊断包日志采集与轮转日志对齐（host-security-settings S1-2，2026-12-09）
**选择**：
- 删除按日日志包 `core/logfile`、daemon 中重复的日志目录名常量与默认日志目录函数、桌面端自带的日志目录解析函数，文件日志只保留 `packages/core/logging`（按大小轮转）；第 53、54 条中按日文件与 `<数据目录>/logs` 的描述作废。
- 新增 `logging.ListRecentLogFiles(directory, since)` 与 `RecentLogRetentionDays`（7），匹配 `*.log` 与 `*.log.<数字>`；host-service 诊断包的 `LogDir` 改为 `daemon.GetLogDir()`，桌面端改用 `logging.DesktopLogDir`。
- macOS 服务日志目录还含 launchd 输出的 `core.log`、`sunshine.log`，随目录一并采集，仍按 `MaxLogBytes` 取末尾并脱敏。
**理由**：合并 main 后日志写入已改用 `logging`，诊断包仍按旧约定采集会漏掉轮转备份，且 macOS 服务日志在 `/Library/Logs/DeskLink` 而不是数据目录下的 `logs`。
**代价**：没有 `.log` 后缀的 launchd 输出之外的文件不采集；日志目录解析失败时诊断包不含服务日志，只记录警告。
**影响**：`docs/modules/host-service/diagnostics.md`、`docs/modules/core/logging.md` 同步描述。
**放弃的方案**：在诊断包里保留 `logfile` 与 `logging` 两套列表逻辑，两套命名约定迟早不一致。

## 58. 控制端回环转发监听 IPv6 回环地址上的远端实际端口（2026-12-10）
**选择**：被控端在 `RequestSessionResponse.sunshine_actual_base_port` 返回本机 Sunshine 实际基准端口；控制端在 `::1` 上监听与它完全相同的端口组，转发到对端标准端口组，Moonlight 地址为 `[::1]:<实际基准端口>`。对端没有返回实际端口时连接失败并提示对方串流服务没有运行；本机 `::1` 上同号端口被占用（同时连接两台实际端口相同的设备）时连接失败。
**理由**：实机连接码连接中，Moonlight 经 `127.0.0.1:44989` 完成配对前 4 步后，按 Sunshine `/serverinfo` 上报的 `HttpsPort` 41984 连接 `https://127.0.0.1:41984`，连到了控制端本机的 Sunshine，`SslHandshakeFailedError` 导致配对失败。Sunshine 的 `HttpsPort`、RTSP 地址端口与 RTSP SETUP 回复的 UDP 端口都是实际端口，所以本机监听端口必须与对端实际端口一致。两端 Sunshine 通常选中同一个候选端口组，本机 Sunshine 只监听 `127.0.0.1`，改在 `::1` 上监听不冲突，macOS 与 Windows 默认都启用 `::1`。
**影响**：作废决定 19 中控制端回环候选 44989 起的部分与 `connection.json` 的 `loopback_base` 字段（旧文件中的该字段读取时忽略）；`IsLoopbackReused` 只在同一设备已有相同地址与端口的转发时为 true。对端 Sunshine 因切换显示器重启并换端口组时，本机回环端口与对端不再一致，需要重新连接。Moonlight 使用带方括号的 IPv6 回环地址需要实机确认。
**放弃的方案**：在 `127.0.0.1` 上监听对端实际端口，两端都开着被控时与本机 Sunshine 冲突；改写 `/serverinfo` 中的端口，无法覆盖 HTTPS 与 RTSP 内的端口；修改 Sunshine 上报标准端口，需要维护 Sunshine 分支，且 Moonlight 仍会连到与回环端口不同的标准端口。

## 59. 连接码直连改为首次使用信任证书，去掉本机卡片连接详情（2026-12-10）
**选择**：控制端首次用连接码连接某个 IP 时自动信任对方出示的 Sunshine 证书，用该指纹重新握手后才发出凭据，并按 IP 保存指纹；之后对方证书变化时连接码页警告"对方电脑的证书与上次连接时不同"，用户确认后才信任新证书。首页本机卡片不再显示"连接详情"与证书指纹。
**理由**：设备主人认为本机卡片的"连接详情"太碍眼；实际使用中用户不会逐段核对 64 位指纹，原流程只是多一次点击。首次使用信任与 SSH 的已知主机做法一致，保留了证书变化时的提醒。
**影响**：首次连接无法发现同一时刻局域网内的中间人；凭据仍只在 TLS 握手按指纹校验通过后发出。作废决定 27 中"首次连接需用户带外核对指纹"的部分。
**放弃的方案**：保留连接详情但移到设置页，用户仍需手动核对，没有解决多一步的问题。

## 60. 首次配对不需要点击，配对状态以被控端核验结果为准（2026-12-10）
**选择**：`Pair` 在 Moonlight 把被控端证书写入配置后立即结束配对进程，以配置中是否有证书判定成功；配对前删除 Moonlight 中同一被控端的旧条目；每次连接前用 Moonlight 客户端证书经 HTTPS `/serverinfo` 向被控端核验，被控端不承认时按未配对处理并自动重新配对。
**理由**：设备主人要求首次配对不出现需要点击的弹窗，并且 DeskLink、Moonlight、Sunshine 三方的"已配对"一致。Moonlight 6.2.0 的 `pair` 成功与失败都弹提示并以 0 退出，没有关闭提示的参数；三方中只有被控端 Sunshine 的记录决定能否串流。
**影响**：配对窗口会短暂出现后自动关闭；被控端撤销或禁用配对后，下一次连接自动走一次配对，不再出现"已经配对"或串流时报未配对。核验请求失败（网络错误）时按 Moonlight 配置判断，不阻断连接。
**放弃的方案**：修改 Moonlight 源码去掉提示，需要维护 Moonlight 分支；只比较 DeskLink 与 Moonlight 本地记录，无法发现被控端撤销。

## 61. 关闭 DeskLink 内置 Moonlight 的 mDNS 发现，不为 Moonlight 添加防火墙规则（2026-12-10）
**选择**：`EnsureConfigDir` 在 DeskLink 独立的 Moonlight 配置 `[General]` 中写入 `mdns=false`；Windows 安装器继续只为 `desk-link.exe` 与 `desklink.exe` 添加防火墙规则。
**理由**：Moonlight 默认开启 mDNS，启动 `pair` 或 `stream` 时在全部网卡上监听 UDP 5353，Windows 首次会弹出防火墙"是否允许访问网络"，macOS 会弹出本地网络权限请求。DeskLink 总是显式传入 `[::1]` 地址，不需要发现；视频与音频 UDP 绑定在到被控端的本地地址 `::1` 上，不经过防火墙入站过滤。关闭发现比为 Moonlight 放行入站更少暴露端口。
**影响**：DeskLink 内置的 Moonlight 不再列出局域网内的其他串流主机；用户自己安装的 Moonlight 配置不受影响。
**放弃的方案**：安装器为 `Moonlight.exe` 添加入站放行规则，会放开 Moonlight 在公用网络上的全部入站端口，且 macOS 的本地网络弹窗仍在。

## 62. 串流画面继续使用独立 Moonlight 窗口，托盘只放被控端操作（2026-12-10）
**选择**：控制端画面继续由独立的 Moonlight 窗口显示，DeskLink 主窗口显示会话面板（`docs/prd.md` 会话面板一段）；托盘与菜单栏保留"打开 DeskLink""断开远程控制""退出 DeskLink"三项，其中"断开远程控制"只在本机被控制时可用。发起控制、切换画质、断开对外控制都在主窗口会话面板或 Moonlight 窗口中完成；"允许被远程控制"开关留在主窗口。
**理由**：把画面嵌入 DeskLink 窗口需要在 Wails 中自行实现解码与渲染，会失去 Moonlight 的硬件解码、帧同步与全屏输入捕获，延迟与画质都会变差，工作量大；独立窗口可以直接全屏并独占键盘快捷键。托盘是被控端在没有打开主窗口时唯一能立即结束被控的位置，所以只放被控端操作；发起控制需要选设备与画质，放在托盘里只能做成二级菜单，操作反而更多。"允许被远程控制"放进托盘容易误点关闭，导致对方连不上。
**影响**：PRD 中被控端托盘"发送文件到控制端"仍按决定 40 暂不实现。控制端用户在 Moonlight 窗口中按 Moonlight 退出快捷键或关窗即结束会话。
**放弃的方案**：统一窗口内嵌解码；托盘增加设备列表与"允许被远程控制"开关。

## 63. Windows 接收目录改为校验控制台用户的写入权限（2026-12-11）
**选择**：desk-link 服务以 LocalSystem 运行时，接收目录不再要求位于控制台用户的配置目录内，改为用控制台用户令牌对目录真实路径做 `AccessCheck`，用户有新建文件与新建子目录（`FILE_ADD_FILE`、`FILE_ADD_SUBDIRECTORY`）两项权限才允许。联接与符号链接解析、`os.SameFile` 防替换、`os.Root` 写入保持不变。
**理由**：设备主人把接收目录设为 `D:\download-stores` 被拒绝，位置限制挡住了其他磁盘上的正常目录。决定 39 要防的是标准用户借服务把文件写进自己无权写入的位置；按用户自己的写入权限判断，覆盖了这个目的，又不限制磁盘和路径。
**影响**：用户本来就能写入的目录（其他磁盘、`C:\` 下自建的目录）都可以作为接收目录；`C:\Windows`、`C:\Program Files` 和其他用户的配置目录，标准用户没有写入权限，仍被拒绝；`C:\ProgramData` 根目录对 Users 组开放新建文件与子目录，现在可以作为接收目录，用户本来就能写入，不构成越权。访问控制从已打开的目录句柄读取。没有用户登录控制台时，仍然所有目录都不允许。
**放弃的方案**：去掉 Windows 的位置校验，服务会以 SYSTEM 身份写入任意目录；维护允许的磁盘或目录白名单，需要用户另外配置，也挡不住白名单内用户无权写入的目录。

## 64. 内置 Moonlight 使用简体中文界面、窗口模式启动并转发系统键（2026-12-11）
**选择**：`EnsureConfigDir` 在 DeskLink 独立的 Moonlight 配置 `[General]` 中写入 `language=3`（简体中文）；`Stream` 固定传入 `--display-mode windowed` 与 `--capture-system-keys always`。呼出鼠标的快捷键与窗口最大化不改。
**理由**：设备主人要求 Moonlight 显示中文、默认窗口模式、能把 Win 键发到被控端。Moonlight 6.2.0 的界面语言没有命令行参数，只能写配置；窗口模式与系统键都有命令行参数，不需要写配置。DeskLink 已经在独立配置里写 `mdns=false` 与主机条目，不影响用户自己安装的 Moonlight。
**影响**：PRD"DeskLink 不修改 Moonlight 内部设置文件"一句改为只写独立配置中的固定项；用户在 Moonlight 里改了语言，下次启动串流会被改回简体中文。系统键只在鼠标已捕获且窗口有焦点时转发，macOS 控制端按 Command 键对应被控端的 Win 键。
**放弃的方案**：维护 Moonlight 分支把呼出鼠标的快捷键改为 Ctrl+Command（Windows 为 Ctrl+Alt），快捷键在源码中固定为 Ctrl+Alt+Shift+Z，改动需要自行编译两个平台的 Moonlight 并随发行提供 GPL 源码，设备主人决定保持默认；窗口启动即最大化在 Moonlight 中没有设置项，设备主人决定只改为窗口模式。

## 65. 开机自启开关改为控制登录项，登录启动一律只常驻托盘（2026-12-12）
**选择**：设置字段 `isOpenWindowAtLogin` 改名为 `isLaunchAtLogin`，界面文案改为"开机自动启动"，默认仍为关闭。开启时注册登录项（macOS `~/Library/LaunchAgents/com.desklink.desktop.plist`，Windows HKCU Run `DeskLink`），关闭时删除；启动时与每次保存设置后各同步一次。登录项带 `--background` 启动时主窗口一律隐藏，只常驻托盘或菜单栏。旧设置文件只有 `isOpenWindowAtLogin` 时取其值迁移。
**理由**：原实现登录项始终注册，开关只决定登录后是否弹出窗口，用户关闭开关后应用仍随登录启动，与"开机自启"字面含义不符。网易 UU 远程的"开机自启动"是登录后在后台启动、托盘常驻、不弹主窗口，按此统一后一个开关只有一个含义。登录项是用户级位置，增删不需要提权；旧字段为 true 的用户明确想要登录后看到 DeskLink，迁移为开启不会让他们失去自启。
**影响**：默认关闭意味着升级后旧字段为 false 的用户不再随登录启动桌面应用，desk-link 后台服务仍随系统启动，本机照常可被远程控制。作废决定 56 中"登录项始终注册""设置开关不需要增删登录项"两条。注册或删除失败只记日志，下次启动或保存时重试。
**放弃的方案**：保留字段名只改语义，字段名与行为不符；保留"登录后打开窗口"作为第二个开关，UU 远程与 Raycast 都没有这一项，增加理解成本。

## 66. Windows 卸载总是清理 WebView2 用户数据目录，安装器的放到临时目录（2026-12-12）
**选择**：卸载新增 `remove-webview-cache` 步骤，删除每个用户 `%APPDATA%` 下以 `desklink` 开头、以 `.exe` 结尾的目录（Wails 默认的 WebView2 用户数据目录），不受"保留我的数据"影响；`stop-processes` 同时结束界面进程的后代（`msedgewebview2.exe`）。桌面端仍用默认位置 `%APPDATA%\desklink.exe`；安装器与卸载程序改为 `%TEMP%\DeskLink\webview2-<进程号>`，窗口关闭后自行删除。
**理由**：该目录只有界面缓存与 localStorage（主题、引导完成标记），不是设置、连接记录或配对信息，网易 UU 远程等应用卸载后也不留界面缓存。桌面端不改位置，否则已安装用户升级后丢失 localStorage，引导页会重新出现。安装器每次以不同文件名运行（下载文件名带版本，卸载副本带进程号），默认位置会不断新增目录，且运行中无法删除自己的目录。按名称前缀匹配与 `layout.IsOwnedDir` 的归属规则一致。
**影响**：保留数据后重新安装，主题恢复默认、引导完成标记丢失，首次打开会再走一遍引导。`%APPDATA%\uninstall.exe` 这类名称不属于 DeskLink 的旧目录不自动删除。
**放弃的方案**：桌面端改用 `%LOCALAPPDATA%\DeskLink\WebView2`，升级丢失 localStorage；按 `--user-data-dir` 命令行匹配 `msedgewebview2.exe`，需要读取其他进程的命令行，实现与权限都更复杂。

## 67. 安装、卸载与 macOS 服务更新显示加载状态与当前步骤文案（2026-12-13）
**选择**：Windows 安装与卸载进度页在步骤列表下显示旋转图标加"正在"与当前 `running` 步骤标题，收到第一条进度前显示"正在准备安装…"或"正在准备卸载…"，主按钮禁用；覆盖安装的标题改为"正在覆盖安装"。macOS 覆盖安装后的"后台服务需要更新"弹窗与引导页首次部署在等待授权与替换期间显示一条加载文案，禁用"稍后""上一步"，弹窗不能关闭。
**理由**：参照网易 UU 远程，安装与卸载期间只显示一个进度和当前动作，不让用户误以为卡住或重复点击。步骤标题已由后台按步骤推送，前端拼"正在"即可，不需要新增事件字段。macOS 部署是一次管理员授权调用，后台没有分步进度，所以只显示固定文案。
**影响**：macOS 卸载没有界面（删除应用后由后台服务在 60 秒确认后清理），不显示加载状态。
**放弃的方案**：后台另外推送一条"当前动作"文案，需要改 InstallerService 事件载荷与 Go 测试，信息与步骤标题重复；在 macOS 卸载时弹出系统通知显示进度，应用已删除，没有可显示的界面。

## 68. 防窥模式恢复为被控端设置开关，两端都用遮罩窗口（2026-12-12）
**选择**：
- 需求变更恢复 prd.md 3.10：被控端设置页"被控"分区新增"防窥模式"开关，默认关闭，保存在 `remote-control.json` 的 `is_privacy_mode_enabled`；开启后每次会话在被控端所有物理显示器上显示黑色遮罩与提示文字，串流画面不受影响。
- Windows 与 macOS 都用 Sunshine 进程内的置顶遮罩窗口，并把遮罩排除出抓屏；不安装虚拟显示驱动，不关闭物理显示器，不切换抓屏显示器。
- 控制端不能开关被控端防窥，`SessionService.SetPrivacyMode` 继续返回未实现；画质计算中的防窥虚拟显示器分支保持现状，不由本功能触发。
- 本条作废决定 31 中"防窥模式推迟到后续版本"与"后端不改"两部分；31 中网络唤醒的部分不变。前端设置页不恢复独立的 PrivacySection 与侧栏项，开关放在已有的 HostSection。
**理由**：设备主人要求做出与网易 UU 远程隐私屏相同的效果。遮罩窗口不改变显示布局，会话结束只需移除窗口，异常时由系统随进程回收窗口，恢复路径比"关闭物理屏再恢复布局"短得多，也不需要安装驱动。
**代价**：鼠标指针、Windows 安全桌面、macOS 系统通知与权限弹窗可能露出；会话中新接入的显示器不遮挡；本地用户不能自行取消遮罩。
**影响**：`docs/modules/host-service/privacy-mode.md`；prd.md 3.10、验收 23 与 24 改写；`LocalService` 新增 `SetPrivacyModeEnabled`，`GetLocalStatusResponse` 新增 `is_privacy_mode_enabled`（字段号 5）。
**放弃的方案**：沿用原 3.10 的 Windows 虚拟显示器加关闭物理屏，需要维护 Indirect Display Driver 与显示布局回滚；控制端会话面板开关，需要协议、界面与被控端授权三处改动，且被控端用户无法决定自己的屏幕是否被遮挡。

## 69. Windows 防窥用 Sunshine 进程内的 WDA_EXCLUDEFROMCAPTURE 遮罩窗口（2026-12-12）
**选择**：Sunshine 分支新增 `src/platform/windows/desklink_privacy_overlay.cpp`：专用线程运行消息循环，抓屏开始时为每个显示器创建 `WS_POPUP` 窗口（`WS_EX_TOPMOST | WS_EX_LAYERED | WS_EX_TRANSPARENT | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE`，不透明度 255），显示前调用 `SetWindowDisplayAffinity(WDA_EXCLUDEFROMCAPTURE)`，调用失败时销毁该窗口，串流不遮挡；抓屏结束 5 秒后或会话开关关闭时立即销毁。
**依据**（2026-12-12 在 Windows 虚拟机实测，10.0.26300 ARM64，1024x768 单显示器，交互会话 1，数据见 notes.md 调查记录"Windows 防窥原型"）：
- 不设置排除时，DDA、BitBlt、BitBlt+CAPTUREBLT 三种抓屏都抓到遮罩（平均亮度 31.4，黑色占 86.3%）；设置 `WDA_EXCLUDEFROMCAPTURE` 后三种抓屏都只抓到下层白色背景（平均亮度 255.0），`GetWindowDisplayAffinity` 读回 0x11。
- 带 `WS_EX_TRANSPARENT` 时 `WindowFromPoint` 命中下层窗口，模拟点击 1 次全部落到下层，遮罩收到 0 次；去掉该样式的对照组遮罩收到点击。
- 用 `TerminateProcess` 结束遮罩进程后，DDA 首次抓到无遮罩画面用时 16.7 至 31.4 ms，BitBlt 43.3 至 76.1 ms，50 ms 采样的上限 46.5 至 218 ms。
- 创建、设置排除并显示用时 3.0 至 9.8 ms；设置排除前后抓屏帧率与耗时没有可测差异。
**理由**：Sunshine 在整个抓屏期间都在运行，遮罩随抓屏开始与结束，进程退出时系统立即回收窗口，满足 3 秒恢复；`WDA_EXCLUDEFROMCAPTURE` 是公开接口，对 Sunshine 使用的 DDA 与 GDI 抓屏都有效。
**代价**：需要 Windows 10 2004 及以上；没有在物理显示器、多显示器、独立显卡与 Sunshine 进程内实测；本仓库无法本机编译 Windows 版 Sunshine，依赖 GitHub windows-2022 构建验证；安全桌面（UAC、锁屏）不在遮罩范围内。
**放弃的方案**：desk-link 服务创建遮罩，服务以 LocalSystem 运行在会话 0，无法在用户桌面创建窗口，需要另起会话内辅助进程；单独的遮罩辅助程序，需要额外的进程管理与崩溃恢复，且要用排除接口时仍必须把窗口放在用户会话；虚拟显示器方案，见 64。

## 70. desk-link 通过 Sunshine 运行时接口设置会话防窥，macOS 无托盘时运行主线程事件循环（2026-12-12）
**选择**：
- Sunshine 分支新增 `GET/POST /api/desklink/privacy-mode`（与其他管理接口相同的认证与 CSRF 校验），正文 `{"enabled":bool}`；遮罩生效条件为 `desklink_privacy_mode` 配置或会话开关任一为真，会话开关关闭时立即移除遮罩，不等 5 秒。
- desk-link 在会话建立后（`RequestSession` 返回前）按设置调用，会话结束时在 `CloseApp` 之前关闭，Sunshine 启动后关闭，会话中切换显示器重启 Sunshine 后按设置恢复；失败只记录日志。
- macOS 上 DeskLink 写入 `system_tray = disabled`，上游 `main.cpp` 此时只等待退出事件、不运行主线程事件循环，遮罩创建任务投递到主队列后永远不执行，3 秒后超时。改为未启用托盘时运行 CFRunLoop，直到退出事件触发。
- macOS 遮罩覆盖所有 `NSScreen`，不再只覆盖被抓屏的显示器；Windows 同样覆盖所有显示器。
**理由**：写配置要重启 Sunshine 才生效，会中断串流并多一次启动耗时；运行时接口让设置在下一次会话立即生效，会话结束时 desk-link 能直接移除遮罩，满足"主动断开 3 秒内恢复"。主线程事件循环问题经 `main.cpp` 与 `packages/core/sunshine/config.go` 对照确认，复现测试 `DeskLinkMainLoopTest.RunsMainQueueTasksUntilStopped` 在旧实现下失败。
**代价**：Sunshine 版本过旧时接口返回 404，desk-link 记录"当前版本的 Sunshine 缺少防窥接口"并照常串流；会话开关只在内存中，Sunshine 重启后为关闭，由 desk-link 在需要时重新设置。
**放弃的方案**：desk-link 写 `desklink_privacy_mode` 后重启 Sunshine；在托盘开启时才支持防窥，DeskLink 关闭托盘是为了不在菜单栏显示 Sunshine 图标。

## 71. 设备 ID + 验证码保留全局 1 小时 20 次暂停规则（2026-12-12）
**选择**：在新增的"同一来源连续 5 次锁 5 分钟并刷新验证码、24 小时累计 10 次锁 30 分钟"之外，保留"全局 1 小时累计输错 20 次暂停全部验证码与固定密码连接并刷新验证码，需设备主人手动恢复"。
**理由**：来源锁定按 IP 计算，同一局域网里能换 IP 的攻击者每个来源只试 4 次就永远不会触发锁定与刷新，同一个验证码可以被成百次猜测；全局上限是唯一不依赖来源的限制。正常使用一小时内输错 20 次几乎不会发生。
**影响**：遭到大规模猜测时需要设备主人点"恢复连接"；暂停状态只在内存，重启服务也会恢复。
**放弃的方案**：去掉全局规则只留来源规则，无法限制多来源猜测；改成自动恢复的全局冷却，会让攻击者按冷却周期持续猜测。

## 72. 设备 ID 在局域网用 UDP 广播发现，"不存在"与"离线"按本机是否见过区分（2026-12-12）
**选择**：被控端在 UDP 47980 上应答带本机设备 ID 的 JSON 发现请求（只对匹配的设备 ID 单播应答，被控开关关闭时也应答并标明）；控制端向受限广播与各网卡定向广播发送请求，1.5 秒内收集应答，同时在已登录时对 tailnet 在线对端调用公开的 `GetDeviceIdentity`。找不到时，本机设备记录里有该设备 ID 上次的地址则提示离线，否则提示设备 ID 不存在。解析做成 `DeviceResolver` 接口，跨账号解析另行实现。
**理由**：本轮没有中心登记服务（跨账号与项目方 tailnet 推迟，见负责人 2026-12-12 调研结论），局域网内只能靠广播找到对方；mDNS 需要额外依赖且决定 61 已为 Moonlight 关闭 mDNS 以避免系统弹窗，自定义 UDP 端口与局域网接口同号，防火墙规则已按程序放行全部协议。没有登记服务就无法证明一个设备 ID 不存在，按"见过"区分是能给出的最准确提示。
**影响**：从未连过且当前不在同一网段的设备 ID 会提示不存在，文案同时提示检查网络；发现报文不认证，伪造应答只能把控制端引向错误地址，凭据校验、`host_device_code` 核对与证书固定仍然生效。
**放弃的方案**：把设备 ID 写进 tsnet 主机名（改变设备列表显示名，未登录时无效）；mDNS/DNS-SD（引入依赖并触发系统本地网络权限弹窗）。

## 73. 挑战-响应绑定局域网证书指纹，旧验证码只认 10 分钟且不计输错（2026-12-12）
**选择**：校验值的 transcript 包含控制端校验通过的被控端 TLS 证书指纹（tailnet 路径为空串）；被控端保留最近 3 个刷新掉的验证码摘要各 10 分钟，命中时提示"验证码已过期"且不计输错；质询无效也不计输错；没有固定密码时只能选仅使用临时验证码，清除固定密码时自动改回；控制端拒绝低于 19 MiB、2 次迭代或高于 64 MiB、4 次迭代的 argon2id 参数。
**理由**：绑定证书指纹后，首次连接时的局域网中间人即使转发质询也无法把校验值用到真被控端（指纹不同），把中间人的收益限制在离线猜测；旧码只有看到过它的人才知道，计入输错会让刚被刷新的正常用户被锁；参数限制防止伪装的被控端调低成本以便离线猜测固定密码，或调高耗尽控制端内存。
**影响**：被控端更换局域网证书后旧的校验值自然失效；固定密码哈希输出与密码等价，`connect-code.json` 泄露时需重设固定密码（文件仍为 0600）。
**放弃的方案**：PAKE（SPAKE2/OPAQUE）需要引入新的密码学依赖，验证码只有在线猜测场景，收益有限；被控端存明文验证码历史，与摘要方案等价但暴露面更大。

## 74. 设备 ID 文件损坏时改名保留并重新生成（2026-12-12）
**选择**：`device-id.json` 内容无法解析或不是 9 位数字时，改名为 `device-id.json.corrupt` 并重新生成；写入失败时服务启动失败。设备 ID 放在服务数据目录，随数据目录的保留与删除规则走。
**理由**：设备 ID 不是凭据，重新生成只影响伙伴需要重新索取 ID，而拒绝启动会让本机无法被控；写入失败时如果只用内存值，每次启动都会变化，比启动失败更难排查。
**影响**：Windows 卸载默认清除数据，重新安装后设备 ID 改变；macOS 删除应用即清除。
**放弃的方案**：从硬件信息派生设备 ID（跨重装不变，但会暴露硬件标识且无法由用户通过清除数据重置）。

## 75. 配对结果以 Moonlight 日志的失败标记优先，其次才看新保存的被控端证书（2026-12-12）
**选择**：`Pair` 在轮询与进程退出时先读取本次 Moonlight 进程的日志，出现 `Failed pairing at stage #N`、`Incorrect PIN`、`MITM detected`、`Server likely already pairing`、`"pair" request failed with error` 任一标记即结束 Moonlight 并判定配对失败；没有标记时仍按决定 60 与 #74 以配置中新保存的有效证书判定成功。
**理由**：moonlight-qt 6.2.0 源码核实只在第 5 阶段 HTTPS `pairchallenge` 成功后才写入被控端证书（`app/backend/nvpairingmanager.cpp:370`、`app/backend/computermanager.cpp:615-619`），所以当前版本"证书有效但第 5 阶段失败"不会出现；实际问题是任一阶段失败后 Moonlight 停在错误对话框，DeskLink 等满 70 秒才报超时。日志标记由 Moonlight 在返回失败前同步写入，比要求被控端确认更直接：被控端 Sunshine 在第 4 阶段就已记录客户端（desk-link-sunshine `src/nvhttp.cpp:912`），第 5 阶段失败时它仍会报告已配对，不能作为成功依据。标记优先于证书，也挡住以后版本改变保存时机后的误报。
**影响**：配对失败从约 70 秒缩短到 1 秒内提示"自动配对失败"；PairDevice 随之被取消，连接器回滚 DeskLink 的配对记录。日志标记只有固定英文文本，不含 PIN。
**放弃的方案**：经被控端已配对客户端列表或 `PairDevice` 返回值确认，二者在第 4 阶段后即为成功，无法区分第 5 阶段失败。

## 76. 本轮不修改 Moonlight 源码，由 DeskLink 预检、监视日志并接管错误显示（2026-12-12）
**选择**：不修改 Moonlight 的 C++/QML 源码。DeskLink 在独立配置中写入 `confwarnings=false`；每次启动 `stream` 前用 Moonlight 的客户端身份经回环地址读取被控端 Sunshine 的 `serverinfo` 与 `applist`，检查在线、已配对、目标应用存在、没有其他应用在运行，不通过时用 DeskLink 的中文提示且不启动 Moonlight；串流中每 500 毫秒读取 Moonlight 日志，出现 `Connection terminated`（非 0）、连接阶段 `failed: N`、`launch`/`resume` 请求失败或超时时结束 Moonlight，并以对应中文原因结束会话。被控端有其他应用在运行时只提示，不代为结束；`connwarnings` 保持开启。
**理由**：修改源码需要维护 macOS 与 Windows 两套 Moonlight 构建与新仓库，按 GPL 提供对应源码，每次升级上游都要重打补丁；预检使用的正是 Moonlight 启动前自己检查的条件与数据（`app/cli/startstream.cpp`），日志标记由 Moonlight 在弹出对话框前写入，DeskLink 侧即可覆盖大部分错误对话框。其他应用可能是对方本机用户或另一个 Moonlight 客户端正在使用，代为结束会中断别人的串流；DeskLink 同账号连接已由被控端的 PEER_BUSY 拦截，出现其他应用属于少见情况，提示后由对方处理更稳妥。连接质量提示显示在串流窗口内，不是需要点击的对话框，对用户判断网络有帮助。
**影响**：Moonlight 主窗口与进度文案、配对窗口中的明文 PIN、无日志标记的对话框（如被控端 launch 返回错误、解码器初始化失败）仍会出现，清单见 `docs/modules/desktop/moonlight.md`。每次串流前多 3 个回环请求，通常在百毫秒内完成。源码补丁作为后续选项保留，改动面约 5 到 8 个文件、150 到 250 行。
**放弃的方案**：维护 Moonlight 分支隐藏主窗口与对话框；有其他应用在运行时经 HTTPS `/cancel` 自动结束。

## 77. 实机证据采集脚本只打包脱敏后的窗口日志，脱敏规则与 packages/core/redact 一致（2026-12-13）
**选择**：`tools/diagnostics/` 的 macOS 与 Windows 采集脚本先把每个日志脱敏到临时工作目录，再截取时间窗口放进包内，包内不带完整原始日志；脱敏规则与 `packages/core/redact` 一致(密钥串、邮箱、非回环 IP 末段、凭据字段)，另外替换 Moonlight 配对参数与全部 PEM 块，占位文字沿用 `***` 与 `[已移除密钥]`。脚本只读，不需要管理员权限，读不到的项记录后跳过；两端各自探测一次网络时间偏差写入证据包。
**理由**：2026-12-11 的 Windows 证据包把未脱敏的完整日志放在 `raw-full/` 里，对外传递时会带出配对参数与地址；两端证据按本地时间对齐，没有时钟偏差时跨端比较只能靠推算。
**影响**：需要窗口外的日志时要重新采集更大的窗口；IP 只保留前三段，需要完整地址时由设备主人在本机查看。脚本不能用 Go 实现复用 redact 包，规则改动时须同时修改两个脚本与测试向量。
**放弃的方案**：沿用旧脚本只替换配对参数并附带 raw-full，敏感内容外泄风险高；在 desk-link 服务里新增导出接口，服务不在运行时无法采集，且属于接口变更。

## 78. macOS 控制 Windows 约 10 FPS 本轮只补测量，修复等实机数据（2026-12-13）
**选择**：本轮不改串流参数、转发缓冲或编码设置；两端转发在会话结束记录分路由的包数与字节数(`docs/modules/core/ports.md` 的"记录转发流量汇总")，控制端记录本次会话 tsnet 侧 UDP 接收缓冲溢出数(`docs/modules/core/tailnet.md` 的"netstack UDP 计数")，配合 `tools/diagnostics/` 的采集脚本由设备主人实机采集。
**理由**：现有证据不能区分丢包发生在被控端编码、tailnet 链路、tsnet 接收缓冲还是 Moonlight 解码；tsnet 一侧连接保持 netstack 默认 212 KiB 缓冲，只是待验证假设。没有测量就改缓冲或码率，无法判断改动是否有效，也可能掩盖真正原因。
**影响**：本轮交付的安装包帧率表现与上一版相同；设备主人按 `test_cases` 中的实机步骤采集一次会话后，根据两端 `video.packetsFromTarget` 差值与溢出数选定修复方向。
**放弃的方案**：直接调大 tsnet 接收缓冲或降低默认码率，没有数据支撑，且调缓冲需要改 tsnet 依赖。

## 79. 跨账号连接本轮不实现，只预留 DeviceResolver 接口（2026-12-13）
**选择**：设备 ID 与验证码只在同一 tailnet 与同一局域网内解析(决定 72)；跨账号解析不实现，记为阻塞，等设备主人决定是否开通付费计划或自建登记服务。`DeviceResolver` 接口保留，跨账号实现可以后续接入。
**理由**：原型 A(项目方 tailnet 加随安装包分发的可复用 auth key)接近 Tailscale 服务条款 2.3 禁止的 "resell, rent or lease use of the Services"，Personal 计划限定非商业用途，可复用 key 泄漏等于公开；原型 B(设备共享)要求接收方有 Tailscale 账号并逐对接受邀请，做不到只输入设备 ID 与验证码，且共享节点默认隔离不能主动发起连接。两种方案都要改写 `packages/core/tailnet/identity.go` 中拒绝带标签设备与他人共享设备的核验。条款原文与核对方式见 `docs/notes.md`。
**影响**：不同账号的两台设备只能通过连接码在同一局域网内连接；跨网跨账号需求暂不满足。
**放弃的方案**：内置可复用 auth key 的原型 A；依赖 Tailscale 共享邀请的原型 B；零服务器发放一次性 key(需要后端完成授权码交换，且官方说明该流程只在单个 tailnet 内有效)。

## 80. macOS Sunshine 本轮保持 ad-hoc 签名，界面引导删除失效的授权条目（2026-12-13）
**选择**：内置 Sunshine.app 继续用 ad-hoc 签名；权限列表只要有可申请的未授权项(2026-12-13 修订，原为点"重新检查"后仍未授权才提示)，以及更新后重新授权弹框中，提示在系统设置里选中"Sunshine"点"-"删除后再点"去授权"重新添加。打包时同一 Sunshine 提交只构建一次并复用同一份 Sunshine.app，只更新 DeskLink 时不改变 Sunshine 的签名。
**理由**：ad-hoc 签名的指定要求是 `cdhash H"..."`，每次重建都会变化(2026-12-11 版为 `b8eedd37...`，2026-12-13 版为 `7113285...`)；TCC 按授权时记录的指定要求核对进程，旧条目在系统设置里仍显示打开但对新构建无效，Sunshine 启动时再次请求录屏，形成每次重新检查都弹出系统录屏提示的循环。稳定的指定要求需要受信任的签名证书：本机没有任何有效签名身份(`security find-identity -p codesigning -v` 为 0)，自签证书在未设为受信任时 codesign 报 `no identity found`，设为受信任需要修改设备主人的证书信任设置。
**影响**：Sunshine 每换一次构建，设备主人需要删除旧条目并重新授权一次；DeskLink 自身更新不受影响。改用 Developer ID Application 证书签名后指定要求按团队与证书固定，升级不再需要重新授权，这需要设备主人的付费开发者账号，列为待确认。
**放弃的方案**：ad-hoc 签名附带只含 identifier 的显式指定要求，任何自签同一 identifier 的程序都能继承录屏与键鼠权限；自动执行 `tccutil reset` 清除授权，属于替用户改动系统权限。

## 81. 配对不再启动 Moonlight，由 DeskLink 用 Moonlight 的客户端身份完成配对协议（2026-12-13）
**选择**：`Launcher.Pair` 不再执行 `Moonlight pair`。DeskLink 读取或按 Moonlight 的格式生成独立配置 `[General]` 中的客户端证书、私钥与 `uniqueid`，在 Go 里按 moonlight-qt 6.2.0 的五个阶段与被控端 Sunshine 配对，成功后把被控端证书、`uuid`、主机名与手动地址端口写入 `[hosts]`，再经 HTTPS 核验被控端承认后才返回成功；之后 `Moonlight stream` 直接视为已配对。本条取代决定 76 中"配对窗口中的明文 PIN 仍会出现"这一部分，决定 75 的日志标记判定随之不再用于配对。
**理由**：设备主人要求控制端不再出现显示明文 PIN 的 Moonlight 窗口。配对协议、客户端身份与主机条目格式都能从 moonlight-qt 源码逐项核实（`docs/notes.md` 的"Moonlight 配对协议与主机条目格式"调查记录），DeskLink 用的是 Moonlight 自己的身份与配置，Moonlight 串流时读到的状态与它自己配对后完全相同；不改 Moonlight 源码，也就没有分支维护与 GPL 源码提供的负担。直接调用协议还能精确区分 PIN 错误、签名失败、证书不一致与被控端忙，不再依赖日志文本。
**影响**：配对期间控制端不出现任何 Moonlight 窗口，PIN 不再出现在命令行参数、进程输出与日志中。失败原因仍包装 `ErrPairFailed`，连接器与界面无需改动。DeskLink 需要跟随 Moonlight 升级核对配对协议与 `Moonlight.ini` 的键名，Moonlight 升级属于依赖升级，须走回归。Moonlight 接受 DeskLink 写入的主机条目直接串流尚待两台真机实测。
**放弃的方案**：修改 Moonlight 源码隐藏配对窗口（需要维护两套构建与 GPL 源码，每次升级重打补丁）；用系统手段隐藏 Moonlight 窗口（macOS 与 Windows 各需一套窗口操作，窗口仍会短暂闪现，且依赖窗口标题等不稳定特征）。
