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
**选择**：1.0 分辨率上限为所选显示器的原生分辨率，不用虚拟显示器放大；Windows 防窥模式本来就会新建虚拟显示器，此时按控制端屏幕的原生分辨率创建，上限随之放开。macOS 跟随防窥预研结果。
**理由**：超出物理屏只能放大，画面不会更清楚，还白占编码与带宽；虚拟显示器既然要建，按控制端分辨率建能让控制端得到点对点清晰的画面。

## 15. 能力探测方式：显示器问系统，编码格式问 Sunshine，编码上限由 Sunshine 分支探测
**选择**：
- 显示器与模式由 desk-link 直接调用系统接口取得（Windows QueryDisplayConfig、EnumDisplaySettingsEx、DisplayConfigGetDeviceInfo；macOS CGGetActiveDisplayList、CGDisplayCopyAllDisplayModes）。
- 编码格式读本机 Sunshine `/serverinfo` 的 `ServerCodecModeSupport`。
- 最高编码分辨率与帧率：扩展 Sunshine 分支启动时已有的编码器探测，对候选组合试建编码会话并把结果写入能力文件；显卡、驱动或系统变化时重测；探测失败时按 4K60、仅 H.264 保守处理。
**理由**：设备主人授权按对用户最方便且可行的方式选择。查证结果是 Sunshine 的接口里没有显示器列表、显示模式与编码上限（见 notes.md T20），只能从别处取。用户完全无感：不需要手动填写或测速。编码格式以 Sunshine 自己的判断为准，提供的选项一定是串流时真能用的。编码上限由 Sunshine 用同一套编码器试出来，比按显卡型号查表更准，也不用维护型号表。
**放弃的方案**：解析 Sunshine 日志里的显示器信息，格式不稳定，跨版本容易坏；按显卡型号与厂商文档查表，维护成本高，且覆盖不到虚拟机和少见显卡。

## 16. macOS 卸载监视与清理的取舍（T2）
**选择**：
- 应用包在位判定无法确认时（Info.plist 是二进制格式、读取出错）按在位处理；副本查找出错时不删除，重新等待 60 秒。
- 清理步骤 1 至 6 有失败时跳过移除自身，保留服务等下次开机重试；pf 的 anchor 文件无论 pfctl 是否成功都删除，避免因 pfctl 持续失败而永远无法移除服务。
- 清理执行器没有 Runner 时回退到真实的命令执行，测试必须传假实现。
**理由**：清理不可逆，宁可多残留一次也不误删用户数据；失败重试依赖服务保留，但 pf 规则只在内存里、重启后本就失效，没必要为它阻塞整个卸载。
**影响**：二进制 plist 的 DeskLink.app 被替换成别的应用时不会被识别为"已消失"，靠路径不存在才触发等待期。

## 待定：macOS 防窥路线
预研完成后在这里补记选择了虚拟显示器（私有接口）还是遮罩窗口加抓屏排除，以及理由。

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
- Sunshine 载荷位置：应用包内 `Contents/Resources/sunshine/`，部署时复制到 `/Library/Application Support/DeskLink/bin`；缺失且未带 `--allow-missing-sunshine` 时部署失败；开发构建指版本恰好为 `0.0.0-dev` 的构建，自动带该参数，Makefile 的 `VERSION` 默认取 `git describe`，构建开发包须执行 `make build-desktop VERSION=0.0.0-dev` 或不带 ldflags 直接 `go build`，默认版本的 `make` 产物不会带该参数。跳过 Sunshine 的部署会在安装记录写入 `isSunshineSkipped`，状态查询据此不再要求 Sunshine plist 与服务。Sunshine 分支接入后发布构建不得缺少该目录。
- DMG 背景图延后：本次不制作 DMG 与背景图，打开步骤与卸载说明先写进 README；DMG 打包任务落地时，按 prd.md 3.1 把同样的文案放进背景图。
**理由**：命令行与暂停标记是两个进程之间唯一的接口，先定死才能分头实现；拒绝 AppTranslocation 与 DMG 路径，是因为这类路径会随弹出或重启变化，被记入安装记录后会被误判为应用被删除；副本查找兼顾 Spotlight 被关闭的情况；Sunshine 载荷放在应用包内，部署时才能离线复制。
**影响**：用户必须先把应用拖进"应用程序"才能完成部署；README 与 DMG 背景图的文案需要保持一致；`docs/diagrams/` 下的 PNG 由 drawio 源文件导出，改图时两个文件一起更新。
