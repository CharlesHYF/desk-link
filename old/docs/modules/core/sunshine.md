# Sunshine 实例管理模块（sunshine）
> 模块职责：管理 DeskLink 自己的 Sunshine 实例：独立配置目录与凭据、写入配置、启动停止与健康检查，并提供调用 Sunshine 接口的客户端
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（共享库，被 host-service 引用）
> 关联表：无
> 关联服务：host-service 在启动 desk-link-sunshine 时调用 Manager，在自动配对与客户端管理时调用 Client
> 需求来源：docs/prd.md 3.1 组件隔离、3.4 自动配对、3.13 端口与网络、4 安全与隐私底线

## 总览
```ascii
+-------------+  Start/Stop/Health  +-----------+  spawn  +-------------------+
| host-service| ------------------> | Manager   | ------> | Sunshine 二进制   |
+-------------+                     +-----------+         | 127.0.0.1:P, P+1  |
       |                                  |               +-------------------+
       |  /serverinfo /api/pin            | 读写
       |  /api/clients/*                  v
       |                        +--------------------+
       +----> Client ---------> | DeskLink 配置目录  |
                                | sunshine.conf 等   |
                                +--------------------+
```

- 本模块不读写用户自己的 Sunshine：配置目录必须位于名称以 DeskLink 开头的目录之下，Sunshine 的全部状态文件都用该目录下的绝对路径，子进程的 HOME 与 XDG 目录也重定向到该目录。
- 本模块不按进程名查找或结束进程，只停止自己启动的子进程。
- 暂用上游 Sunshine 发行版二进制做集成，Sunshine 分支另立任务；二进制路径由调用方传入。

## 配置目录布局
### 功能描述
`NewLayout(configDir)` 校验目录并返回各文件的绝对路径。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/sunshine` |
| 函数 | `func NewLayout(configDir string) (Layout, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| configDir | string | 是 | 绝对路径；路径中至少有一级目录名以 `desklink` 开头（不区分大小写）；不含 `..` | Windows `C:\ProgramData\DeskLink\sunshine`，macOS `/Library/Application Support/DeskLink/sunshine` |

### 返回
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| ConfigFile | `<dir>/sunshine.conf`，调用过 `WithConfigFile` 时为覆盖路径 | 启动 Sunshine 时作为位置参数传入 |
| StateFile | `<dir>/sunshine_state.json` | Sunshine 的 `file_state` 与 `credentials_file` |
| AppsFile | `<dir>/apps.json` | Sunshine 的 `file_apps` |
| KeyFile / CertFile | `<dir>/credentials/cakey.pem`、`cacert.pem` | Sunshine 的 `pkey` 与 `cert`，独立证书 |
| LogFile | `<dir>/sunshine.log` | Sunshine 的 `log_path` |
| InstanceFile | `<dir>/desklink-instance.json` | DeskLink 自己保存的 API 凭据与上次基准端口，权限 0600 |
| HomeDir | `<dir>/home` | 子进程的 HOME 与 XDG 目录 |

### 配置文件路径覆盖
`Layout.WithConfigFile(path)` 返回只改 `ConfigFile()` 的新布局：Windows 服务模式下 sunshinesvc 不转交参数，Sunshine 读 `<sunshine.exe 目录>\config\sunshine.conf`，所以 conf 要写到该处。`StateFile`、`AppsFile`、`KeyFile`、`CertFile`、`LogFile`、`InstanceFile` 与 `HomeDir` 仍在配置目录，conf 内这些键继续写绝对路径。`EnsureDirs` 同时创建 conf 所在目录。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrConfigDirInvalid` | 目录为空、不是绝对路径、含 `..` 或路径中没有 DeskLink 目录；`WithConfigFile` 的路径同样规则校验 | 调用方修正配置，不启动 |

## 写入配置
### 功能描述
`Layout.WriteConfig(base)` 在配置目录写入 `sunshine.conf`，所有路径项写绝对路径。写入先写临时文件再重命名，文件权限 0600，目录权限 0700。

### 配置项
| 配置项 | 值 | 作用 |
| --- | --- | --- |
| `port` | 基准端口 P | prd 3.13，由端口选择结果决定 |
| `bind_address` | `127.0.0.1` | 只监听回环地址 |
| `address_family` | `ipv4` | 不监听 IPv6 |
| `origin_web_ui_allowed` | `pc` | 管理网页只接受本机来源 |
| `upnp` | `off` | 不向路由器映射端口 |
| `ping_timeout` | `30000` | 启动会话等待 RTSP 握手完成、串流中等待客户端心跳的毫秒数。默认 10 秒，经 tailnet 回环转发时 RTSP 每个请求新建一条连接，往返 400 ms 以上的链路握手要 10 秒以上，超时后 Sunshine 丢弃启动会话，Moonlight 报"启动 RTSP handshake 失败: 错误 -1" |
| `sunshine_name` | `DeskLink` | 与用户自己的 Sunshine 区分主机名 |
| `system_tray` | `disabled` | 关闭自有实例的托盘与业务通知，见下文"无托盘模式" |
| `min_log_level` | `info` | 日志级别显式固定为 `info`（与上游默认值相同）；`debug` 虽能记录每个 HTTP 请求，但串流中逐条记录键盘、文字与鼠标输入，见下文"日志级别" |
| `file_state`、`credentials_file`、`pkey`、`cert`、`log_path`、`file_apps` | 配置目录下的绝对路径 | 独立状态、凭据、证书、日志 |
| `output_name` | 显示器 ID，仅 `RenderConfigWithOutput` 的 outputName 非空时写入 | 指定串流的显示器，含换行返回 `ErrConfigDirInvalid` |

### 日志级别
DeskLink 在自有实例的 `sunshine.conf` 中写入 `min_log_level = info`。2026-12-11 为定位双向连接失败，曾考虑提高级别让 Sunshine 记录每个 HTTP/HTTPS 请求，核实源码后结论是：没有一个级别能做到"记录每个请求"而不在串流中逐条记录用户输入，因此不提高级别，请求是否到达 Sunshine、是否有响应字节改由端口转发诊断日志判断（见 `docs/modules/core/ports.md` 的"转发诊断日志"）。

核实对象：macOS 内置分支 `/Library/CodeProject/desk-link-sunshine` master 提交 `89be477e`（下表"分支"），Windows 内置上游提交 `63d35f70`（下表"上游"，用 `git show 63d35f70:<路径>` 读取）。

| 级别 | 取值 | 实际输出 | 依据 |
| --- | --- | --- | --- |
| verbose | 0 | 在 debug 基础上每个视频帧、音频包、控制心跳各一行 | 分支 `src/stream.cpp:1905`（Sent Frame seq）、`:1975`（Audio）、`:1194`（IDX_PERIODIC_PING）；上游 `src/stream.cpp:1825` |
| debug | 1 | nvhttp 与 confighttp 每个请求打印方法、路径、全部请求头与全部查询参数；同时串流中每个输入包打印一段，含键盘键码、Unicode 文字内容、鼠标坐标 | 见下文 |
| info | 2 | 上游默认值；不打印请求，只有启动、配对结果、会话起止等事件 | 分支 `src/config.cpp:877`（默认 2）、`:1983` 到 `:2007`（解析）；上游 `src/config.cpp:877`、`:1903` |

debug 级别的请求打印（两个版本相同）：
- nvhttp `print_req`：分支 `src/nvhttp.cpp:945` 到 `:962`，上游 `src/nvhttp.cpp:911` 到 `:928`。逐个打印请求头与查询参数的原值，没有任何脱敏。`/pair` 由 `pair` 调用（分支 `src/nvhttp.cpp:1087`，上游 `:1041`），因此 `salt`、`clientcert`、`clientchallenge`、`serverchallengeresp`、`clientpairingsecret` 与 `uniqueid`、`devicename`、`phrase` 全部明文进入日志；`/launch` 与 `/resume` 的 `rikey`（串流输入加密密钥，分支 `src/nvhttp.cpp:492` 读取，上游 `:474`）同样明文进入日志。
- nvhttp 另把客户端证书以 PEM 原文打印一次：分支 `src/nvhttp.cpp:1020`，上游 `:981`。证书是公开信息。
- 响应体不打印：`plaincert`、`challengeresponse`、`pairingsecret` 只写入 XML 响应（分支 `src/nvhttp.cpp:776`、`:826`、`:861`），没有日志语句输出。
- PIN 不打印：PIN 只经 confighttp `/api/pin` 的 JSON 请求体传入（分支 `src/confighttp.cpp:1981` `savePin`，上游 `:1827`），请求体只被解析不被打印，`nvhttp::pin`（分支 `src/nvhttp.cpp:1152`）没有日志语句。
- confighttp `print_req`：分支 `src/confighttp.cpp:569` 到 `:584`，上游 `:516` 到 `:531`。打印请求头与查询参数，`Authorization` 头替换为 `CREDENTIALS REDACTED`；请求体不打印。

debug 级别的输入打印（不可接受的原因）：
- 每个输入包都调用 `input::print`：分支 `src/input.cpp:2225`，上游 `:2068`；控制流每个输入包另记 `type [IDX_INPUT_DATA]`（分支 `src/stream.cpp:1241`，上游 `:1213`）。
- 打印内容含键盘键码（分支 `src/input.cpp:548` 到 `:556`，上游 `:518`）、Unicode 文字原文（分支 `src/input.cpp:563` 到 `:568`，上游 `:534`）、鼠标相对位移与绝对坐标（分支 `:483`、`:496`，上游 `:453`、`:466`）。远程输入的密码会以键码或文字形式写入 `sunshine.log`，鼠标移动时每个事件一段日志。
- 视频只在 IDR 关键帧时记一行（分支 `src/video.cpp:2101`，上游 `:1856`），不是每帧刷屏，刷屏与隐私问题都来自输入打印。

若以后必须在 debug 级别排查，需先在分支中把 `input::print` 与 `IDX_INPUT_DATA` 两处改为 verbose 级别，再把本配置改为 `debug`；导出诊断包时配对参数与 `rikey` 由 `redact.RedactText` 替换为 `***`（见 `docs/modules/core/redact.md`），键码与文字无法可靠脱敏。

### 无托盘模式
DeskLink 在自有实例的 `sunshine.conf` 中固定写入 `system_tray = disabled`。运行版本的 `to_bool` 将该值解析为 `false`。

背景与依据（核查日期 2026-12-09，运行版本提交 63d35f702ee9e362e43263742981836ec0710384，原文见调查目录 `sunshine-notifications.md`）：
- `system_tray` 上游默认开启。托盘启用时，等待 PIN 的配对请求创建后可显示 `Incoming Pairing Request`，点击该通知打开 `/pin`。
- 托盘更新驱动状态时，若未选手柄驱动，可显示 `Choose a Gamepad Driver`，点击该通知打开 `/config#gamepad_driver`。串流开始、串流暂停和应用停止各自触发对应的状态通知。
- 保持不变：`port`、`bind_address`、`origin_web_ui_allowed`、`credentials_file` 等管理接口配置，DeskLink 仍经 `Client` 访问管理接口；不修改正式确认策略；不关闭系统 TCC 权限提示（提示中的 Sunshine 是真实采集程序身份，与托盘无关）；不安装或购买虚拟手柄驱动，也不配置手柄相关项。
- 关闭托盘后，必要的连接确认、正在被控提示和故障提示由 DeskLink 桌面应用提供，不再依赖 Sunshine 通知。

被控指示完整性审查（只依据已读到的文档与源码，未做实机验证）：
| 场景 | DeskLink 现有指示 | 结论 |
| --- | --- | --- |
| 会话进行中 | 提示条与托盘变色，见 `docs/modules/desktop/presence.md`，来源 `AddActiveSessionListener` | 已覆盖 |
| 临时码连接需本机确认 | 桌面端"允许 / 拒绝"确认窗，见 `docs/modules/desktop/overview.md` | 有缺口：调查结论称 Windows 上待确认请求无法实时送达前端（Wails 流式响应只在结束时交付），由确认事件推送任务修复，未修复前不得把它当作已可替代 Sunshine 的 Incoming Pairing Request |
| 同账号或固定密码连接 | 无确认，只有会话提示条，符合 PRD 3.4 | 已覆盖，本任务不扩大确认策略 |
| 会话结束、串流暂停 | 提示条关闭，没有单独的结束通知 | 缺口：原 Sunshine 的 Stream Paused、Application Stopped 通知消失后没有替代，是否补"连接已结束"提示需产品决定，未擅自新增 |
| 会话监听断开 | 监听断开按无会话处理，提示条会关闭，见 `apps/desktop/internal/deskservice/session_watch.go` | 缺口：服务重启期间若串流仍在，提示条会暂时消失，未确认实际是否发生 |
| Sunshine 启动失败或健康检查超时 | 错误经 desk-link 写日志并返回调用方 | 未确认桌面端是否有可见中文提示，确认方法是实机停掉 Sunshine 观察界面 |
| 虚拟手柄驱动缺失 | 无 | 产品范围为键鼠远程桌面，不安装驱动；若后续需要手柄，另行设计提示 |

上述缺口只记录，不静默删除任何安全相关提示：本任务只关闭 Sunshine 自带通知，未改动任何 DeskLink 提示。无托盘模式下的启动、配对、串流、停止需实机验收，由负责人统一安装验证，本任务未执行。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| base | int | 是 | 1029 到 65514（`ports.DerivePortSet` 的范围） | 基准端口 |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ports.ErrBaseOutOfRange` | base 超出范围 | 包装返回，调用方用 `errors.Is` 判断 |
| `ErrConfigDirInvalid` | 配置路径含换行等无法写入配置的字符 | 同上 |

## 编码能力
### 功能描述
`ParseCodecModeSupport(mask)` 把 serverinfo 的 `ServerCodecModeSupport` 解析为 `[]CodecMode{Codec, Supports10Bit}`，Codec 取 `H.264`、`HEVC`、`AV1`，按此顺序排列。位定义按 moonlight-common-c：H264 为 0x1，HEVC 为 0x100，HEVC_MAIN10 为 0x200，AV1_MAIN8 为 0x10000，AV1_MAIN10 为 0x20000；4:4:4 位忽略；只有 MAIN10 位时也视为支持该格式；mask 为 0 返回空。

`ReadEncoderLimits(path)` 读取配置目录下的 `desklink-encoder-capabilities.json`（路径由 `Layout.EncoderCapabilityFile()` 给出），格式：

```text
{"version":1,"probed_at":"RFC3339","limits":[{"width":3840,"height":2160,"max_fps":120}]}
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrCapabilityUnavailable` | 文件不存在、JSON 损坏、version 不是 1、limits 为空或含 0 值 | 调用方按 4K 最高 60 fps 兜底并记录日志 |

## 切换输出显示器
### 功能描述
`Manager.SetOutputName(ctx, displayID)` 改写配置中的 `output_name`：Sunshine 运行中时先 `Stop` 再 `Start` 使其生效，未运行时只按上次端口重写配置，后续 `Start` 沿用该值。重启使用脱离调用方取消的 ctx（上限为停止与启动超时之和），新显示器启动失败时回滚为原显示器并再次启动；重启可能换端口组，调用方需读取 `PortSet`。取值格式与依据见 docs/modules/host-service/hostinfo.md 的调研依据。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrConfigDirInvalid` | displayID 含换行 | 不改配置，不重启 |
| 停止或启动失败 | 重启过程出错 | 包装返回，配置已保留新值 |

## 凭据
### 功能描述
`Layout.LoadOrCreateInstance()` 读取 `desklink-instance.json`，不存在时生成用户名 `desklink` 与 32 位随机十六进制密码并保存，之后复用。凭据只用于 DeskLink 访问本机 Sunshine 管理接口，不对外展示，不写入日志。

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| Username | string | 管理接口用户名 |
| Password | string | 管理接口密码 |
| LastBase | int | 上次成功启动使用的基准端口，0 表示没有记录 |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 包装后的 IO 或解析错误 | 文件无法读写、JSON 损坏、用户名或密码为空 | 返回错误，不覆盖损坏文件 |

## 启动、停止与健康检查
### 功能描述
`Manager` 管理一个 Sunshine 子进程。

### 接口信息
| 项 | 值 |
| --- | --- |
| 构造 | `func NewManager(options Options) (*Manager, error)` |
| 启动 | `func (manager *Manager) Start(ctx context.Context) (ports.PortSet, error)` |
| 停止 | `func (manager *Manager) Stop(ctx context.Context) error` |
| 健康检查 | `func (manager *Manager) CheckHealth(ctx context.Context) error` |
| 状态 | `func (manager *Manager) IsRunning() bool`、`PortSet() (ports.PortSet, bool)` |
| 客户端 | `func (manager *Manager) NewClient() (*Client, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| Options.BinaryPath | string | 是 | 绝对路径，文件存在且不是目录 | Sunshine 可执行文件 |
| Options.ConfigDir | string | 是 | 同配置目录布局 | 独立配置目录 |
| Options.ConfigFile | string | 否 | 同 `WithConfigFile`，为空沿用 `ConfigDir/sunshine.conf` | 覆盖 sunshine.conf 的位置，Windows 服务模式指向 sunshine.exe 目录下的 config |
| Options.StartTimeout | time.Duration | 否 | 默认 90 秒 | 等待健康检查通过的上限；Sunshine 完成编码器探测后才监听，实机 Windows x64 探测约 35 秒（2026-12-10 由 30 秒调整） |
| Options.StopTimeout | time.Duration | 否 | 默认 10 秒 | 等待进程退出的上限，超时强制结束 |
| Options.IsPortSetFree | func(ports.PortSet) bool | 否 | 默认 `IsPortSetFree` | 端口探测，测试时注入 |
| Options.CandidateBases | []int | 否 | 为空时使用 `ports.CandidateBases()` | 候选基准端口；测试注入低于各系统临时端口段的候选，避免其他进程的出站连接占用测试端口 |
| Options.ServiceControl | ServiceControl | 否 | nil 为子进程模式，非 nil 为服务模式 | 见下文"服务模式" |

### 业务流程
```ascii
Start(ctx)
  |
  +-- 已在运行 -----------------------------------------> ErrAlreadyRunning
  |
  +-- 创建配置目录，读取或生成凭据
  +-- ports.SelectPortSetFrom(LastBase, CandidateBases, IsPortSetFree) --失败--> 包装 ErrNoFreePortSet
  +-- WriteConfig(base)
  +-- 执行 `sunshine <conf> --creds <user> <pass>` --失败--> ErrCredentialsFailed
  +-- 启动 `sunshine <conf>`，环境重定向 HOME 与 XDG
  +-- 每 200 毫秒请求 /serverinfo
  |     +-- 返回 200 ---------------------------------> 记录 LastBase，返回端口组
  |     +-- 进程提前退出 -----------------------------> ErrProcessExited
  |     +-- 超过 StartTimeout 或 ctx 取消 ------------> 结束进程，ErrStartTimeout
```

- 工作目录与凭据核验：`--creds` 与正式启动的子进程工作目录都是 `filepath.Dir(Options.BinaryPath)`，Sunshine 按相对路径 `SUNSHINE_ASSETS_DIR` 查找 `assets`（macOS .app 为 `../Resources/assets`，Windows 为 `assets`），依据见 `docs/notes.md`。Sunshine 在 `Failed to apply config` 时退出码仍为 0，所以 `--creds` 执行后 Manager 还要核验 `credentials_file` 存在且非空，否则返回 `ErrCredentialsFailed: 凭据文件未生成: <脱敏输出>`；输出里的密码替换为 `***`。
- 启动命令的参数顺序固定为配置文件路径在前，`--creds <用户名> <密码>` 在后：Sunshine 遇到第一个 `--` 参数后把其余参数作为命令参数，配置文件必须先出现才能让 `--creds` 写入我们自己的凭据文件。
- `Stop`：Windows 直接结束进程；其他系统先发 SIGTERM，超过 StopTimeout 再强制结束。没有运行时返回 `ErrNotRunning`。
- `CheckHealth`：进程已退出返回 `ErrProcessExited`；`/serverinfo` 不通或状态码不是 200 返回 `ErrUnhealthy`。
- 端口探测 `IsPortSetFree`：对整组 TCP 在 127.0.0.1 上监听并尝试连接、对 UDP 在 127.0.0.1 上监听，任何一个失败即视为不空闲。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrBinaryInvalid` | 二进制路径为空、非绝对路径、不存在或是目录 | 构造 Manager 时返回 |
| `ErrAlreadyRunning` | 重复启动 | 调用方先 Stop |
| `ports.ErrNoFreePortSet` | 上次与全部候选端口组都不空闲 | 设置页提示"找不到可用端口"，本机不可被控 |
| `ErrCredentialsFailed` | `--creds` 命令失败，或退出码为 0 但凭据文件未生成或为空，错误信息包含命令输出（不含密码） | 返回错误，不启动 |
| `ErrProcessExited` | 启动期间或健康检查时进程已退出 | 调用方记录日志并决定是否重启 |
| `ErrStartTimeout` | 超时内健康检查未通过 | 已结束子进程后返回 |
| `ErrNotRunning` | 未启动时 Stop | 调用方忽略或记录 |
| `ErrUnhealthy` | 健康检查请求失败或状态码非 200 | 调用方决定是否重启 |

## 服务模式
### 功能描述
安装与部署注册的 `desk-link-sunshine` 系统服务（macOS `com.desklink.sunshine`，Windows 经 `sunshinesvc.exe` 把 `sunshine.exe` 拉进用户会话）自己不带 `sunshine.conf`。服务注册为手动启动：desk-link 先选好端口、写好 `sunshine.conf`，再启动该服务；退出或关闭被控时停止该服务。`Options.ServiceControl` 非 nil 时 Manager 进入服务模式，每次启动按"停止残留、执行 --creds、启动服务"的顺序执行，为 nil 时保持子进程行为（`DESKLINK_SUNSHINE_BIN` 开发覆盖走子进程模式）。

### 接口信息
| 项 | 值 |
| --- | --- |
| 接口 | `type ServiceControl interface { Start(ctx context.Context) error; Stop(ctx context.Context) error }` |
| macOS 实现 | `func NewLaunchdServiceControl(label string, plistPath string) ServiceControl` |
| Windows 实现 | `func NewWindowsServiceControl(name, binaryPath string) ServiceControl`，非 Windows 构建的所有方法返回 `ErrServiceUnsupported` |
| 可选方法 | 实现可提供 `Name() string`，Manager 用它给错误信息带上服务名，缺省为 `desk-link-sunshine` |

- `Start`：等到服务进入运行状态或 ctx 到期。`Stop`：服务已停止时返回 nil。
- launchd `Start`：`launchctl kickstart system/<label>`；错误被判定为服务未加载（退出码 3、5、113，或 stderr 含 `Could not find`、`No such process`，与 `macdeploy.IsServiceNotLoaded` 同一规则）时，先 `launchctl bootstrap system <plistPath>` 再 kickstart 一次；之后每 200 毫秒执行 `launchctl print system/<label>` 直到输出出现 `pid = N`。
- launchd `Stop`：`launchctl kill SIGTERM system/<label>`，服务未加载或没有进程时直接返回 nil；否则轮询 `launchctl print` 直到没有 pid 或服务已卸载。命令通过 `macdeploy.CommandRunner` 注入，等待上限为 ctx 与 30 秒中较短者。
- Windows `Start`：用 `golang.org/x/sys/windows/svc/mgr` 连接服务控制管理器，服务正在停止时先等到 Stopped，已是 Running 直接返回，否则 Start 并轮询到 Running。`Stop`：已是 Stopped 返回 nil，否则发送 `svc.Stop` 并轮询到 Stopped。

Windows 停止前核验 SCM 注册的程序和现场进程路径均为已安装的 wrapper。服务处于停止中时等待 SCM 确认，返回错误时保留完整原因。

### 业务流程
```ascii
Start(ctx)
  |
  +-- 已在运行 -----------------------------------------> ErrAlreadyRunning
  +-- 创建配置目录，读取或生成凭据
  +-- ports.SelectPortSetFrom(LastBase, CandidateBases, IsPortSetFree) --失败--> 包装 ErrNoFreePortSet
  +-- WriteConfig(base)  ------------------------失败--> 返回，不调用 ServiceControl
  +-- ServiceControl.Stop  清掉上次残留 ---------失败--> ErrServiceControlFailed
  +-- BinaryPath 非空时执行 --creds ------------失败--> ErrCredentialsFailed，不调用 Start
  |     工作目录为可执行文件目录，之后核验凭据文件非空，为空同样失败
  +-- ServiceControl.Start ---------------------失败--> ErrServiceControlFailed
  +-- 每 200 毫秒请求 /serverinfo
  |     +-- 返回 200 ---------------------------------> 记录 LastBase，返回端口组
  |     +-- 超过 StartTimeout -----> ServiceControl.Stop，ErrStartTimeout
  |     +-- ctx 取消 --------------> ServiceControl.Stop，返回 ctx 错误
```

- macOS 的 sunshine plist `RunAtLoad` 与 `KeepAlive` 均为 false，服务只加载不自启，`kill SIGTERM` 后不会被 launchd 拉起，由 desk-link 手动启停，见 `docs/modules/core/macdeploy.md`。
- `sunshine.conf` 与子进程模式写在同一路径 `Layout.ConfigFile()`；macOS 服务的启动参数必须指向该文件，Windows 的 sunshinesvc 不转交参数，改由 `WithConfigFile` 把该路径设为 Sunshine 自己读取的位置。
- 服务模式下 Manager 在 `ServiceControl.Stop` 之后、`ServiceControl.Start` 之前执行一次 `sunshine <conf> --creds <用户名> <密码>`，写入 `sunshine.conf` 中 `credentials_file` 指向的状态文件，服务读取同一份配置，管理接口才能通过 Basic 认证；Manager 仍不直接启动 Sunshine 进程。
- 凭据在旧实例停止之后写入，避免旧实例退出时保存的状态覆盖新凭据；`--creds` 失败时返回包装了 `ErrCredentialsFailed` 的错误（密码替换为 `***`），不调用 `ServiceControl.Start`，Manager 保持未运行，可以重试。
- `Options.BinaryPath` 在服务模式下用于执行 `--creds`：非空时要求绝对路径、文件存在且不是目录，否则返回 `ErrBinaryInvalid`；为空时不报错，但会跳过 `--creds` 直接启动服务，管理接口无法通过认证，自动配对会被 Sunshine 拒绝。子进程模式规则不变，仍必填。
- `Stop`：调用 `ServiceControl.Stop`，受 `StopTimeout` 限制（超时返回包装的 `context.DeadlineExceeded`）；没有成功启动时返回 `ErrNotRunning`；无论成功与否 Manager 都回到未运行。
- `CheckHealth`：服务模式没有子进程句柄，只请求 `/serverinfo`，不通返回 `ErrUnhealthy`。`IsRunning` 反映 Manager 是否成功启动过服务且没有被 Stop，不代表服务当前存活。
- 服务模式没有子进程输出尾部，启动超时的错误信息改为指向日志：`<ErrStartTimeout>: 服务 <名称> 在 <StartTimeout> 内没有通过健康检查，请查看 Sunshine 服务日志 <Layout.LogFile()>`。如果停止服务也失败，错误里追加该失败原因。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrServiceControlFailed` | 清残留 Stop 或 Start 失败，或 Manager.Stop 时服务控制失败；同时包装底层错误 | 写配置失败不会走到这里；Start 失败后 Manager 回到未运行，可重试 |
| `ErrCredentialsFailed` | 服务启动前 `--creds` 失败，错误信息包含命令输出（不含密码） | 不调用 `ServiceControl.Start`，Manager 保持未运行，可重试 |
| `ErrStartTimeout` | 超时内健康检查未通过，已调用 Stop | 查看 Sunshine 服务日志 |
| `ErrServiceUnsupported` | 非 Windows 构建调用 `NewWindowsServiceControl` 的方法 | 调用方按平台选择实现 |
| `ErrBinaryInvalid` | 服务模式下 BinaryPath 非空但无效 | 构造 Manager 时返回 |

## Sunshine 接口客户端

macOS 已部署实例在主控台用户的 Aqua 会话中运行。root 管理程序包、启动目标、端口和 HTTPS 信任证书，实际状态读写与原生权限留在 Sunshine 用户进程。具体 UID、目录和迁移规则见 `docs/modules/core/macdeploy.md`，进程重启及接入就绪规则见 `docs/modules/host-service/overview.md`。以下原有 system 服务模式说明保留用于记录旧版 macOS 部署；Windows 服务不采用用户会话改动。

维护分支的 `GET /api/permissions` 返回 `permissions`，每一项提供 `id`、`status`、`required`、`verifiable`、`requestable`。DeskLink 选取 `screen_recording` 和 `input`，分别判定必需状态。确认项目需要申请后用 `POST /api/permissions/request` 传对应 ID；`status:true` 表示已发起，授权由新的 GET 验证。两个端点复用回环、Basic 认证和证书固定，禁止把 HTTP 404 或无法验证的状态当作通过。原生客户端不发送 Origin/Referer；Sunshine 的浏览器 CSRF 校验保持原样。

### 功能描述
`Client` 只访问本机回环地址上的 Sunshine：`/serverinfo` 走 `http://127.0.0.1:P`，管理接口走 `https://127.0.0.1:P+1` 并带 Basic 认证。管理接口的证书由 Sunshine 自签，客户端不关闭校验，而是核对服务端证书与配置目录里的 `cacert.pem` 完全一致。

### 接口信息
| 方法 | 对应接口 | 说明 |
| --- | --- | --- |
| `GetServerInfo(ctx) (ServerInfo, error)` | `GET /serverinfo` | 主机名、版本、编码能力位掩码、配对数、当前串流 |
| `ListPendingPairings(ctx) ([]PendingPairing, error)` | `GET /api/pin` | 待配对请求，响应里的 `id` 即后续 POST 使用的 `pairing_id`；同时读取 `address` 与 `unique_id`（发起配对的 Moonlight uniqueid，只有 DeskLink 的 Sunshine 分支返回，上游为空） |
| `SubmitPin(ctx, request SubmitPinRequest) error` | `POST /api/pin` | 提交 `pairing_id`、`pin`、`name` |
| `ListClients(ctx) ([]PairedClient, error)` | `GET /api/clients/list` | 已配对客户端 |
| `UnpairClient(ctx, uuid string) error` | `POST /api/clients/unpair` | 忘记一个客户端 |
| `UnpairAllClients(ctx) error` | `POST /api/clients/unpair-all` | 忘记全部客户端 |
| `CloseApp(ctx) error` | `POST /api/apps/close` | 结束正在进行的串流，不带请求体；会话结束时由 desk-link 服务调用，没有串流时 Sunshine 也返回成功 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| SubmitPinRequest.PairingID | string | 是 | 非空 | 来自 ListPendingPairings |
| SubmitPinRequest.PIN | string | 是 | 恰好 4 位数字 | Sunshine 要求 |
| SubmitPinRequest.Name | string | 是 | 1 到 128 字节 | 客户端名 |
| uuid | string | 是 | 非空 | 来自 ListClients |

### 返回
| 类型 | 字段 |
| --- | --- |
| ServerInfo | Hostname、AppVersion、UniqueID、HTTPSPort、ServerCodecModeSupport、MaxLumaPixelsHEVC、PairStatus、CurrentGame、State |
| PendingPairing | PairingID、Name |
| PairedClient | Name、UUID |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrInvalidPin` | PIN 不是 4 位数字 | 调用前拦截，不发请求 |
| `ErrInvalidArgument` | PairingID、Name、uuid 不合法 | 同上 |
| `ErrAPIRejected` | HTTP 状态码非 2xx，或响应体 `status` 为 false（`CloseApp` 同样沿用 `validateAdminStatus` 校验） | 包装接口路径与状态码，不含密码 |
| `ErrUnexpectedResponse` | `GET /api/pin` 响应为空、不是 JSON、缺少 `pairings` 数组或元素缺少 `id` | 不当作没有待配对请求，包装原因返回，提交器按瞬时错误重试并在超时时附带该原因 |
| `ErrCertificateMismatch` | 管理接口证书与 `cacert.pem` 不一致，或证书文件不存在 | 视为不是我们的实例，拒绝请求 |

### 待实测
- `POST /api/apps/close` 的请求体与响应字段来自上游文档，`CloseApp` 不带请求体，只按状态码与 `status` 字段判定，发布 Sunshine 分支前用真实二进制验证会话结束后串流确实被关闭。
- `GET /api/pin` 已按真实响应核对：`{"pairings":[{"address","id","name"}]}`，客户端只解析 `pairings` 数组里的 `id`，不再兼容顶层数组与 `pairing_id`；`POST /api/pin` 请求体仍用 `pairing_id`（依据 Sunshine `confighttp.cpp` 的 getPendingPairings 与 savePin，以及 Windows 实测响应）。单元测试通过不等于配对成功，成功须以 Moonlight 握手与首帧为准，仍需实机验收。`/api/clients/list` 的字段名仍待真实二进制核对。
- `sunshine <conf> --creds <user> <pass>` 的参数顺序与 `bind_address`、`origin_web_ui_allowed` 的实际行为按上游文档与源码结构确定，同样需要真实二进制验证。

## 测试
单元测试在 `packages/core/sunshine/*_test.go`，用例清单见 `test_cases/core/unit/sunshine_test_cases.md` 与 `sunshine_service_control_test_cases.md`，服务模式写配置先于启动服务的回归见 `test_cases/core/regression/sunshine_service_config_order.md`，托盘关闭的回归见 `test_cases/core/regression/sunshine_system_tray_disabled.md`。启动与停止用测试二进制自身冒充 Sunshine（按 Sunshine 的命令行约定解析参数、在 P 与 P+1 上提供 `/serverinfo` 与管理接口），不依赖真实 Sunshine。

### desk-link 服务如何选择启动模式
desk-link 服务启动时由 `apps/host-service/internal/daemon` 的 `resolveSunshineLaunch` 选择：已部署的 macOS（当前程序等于 `macdeploy.Layout.HelperBinary()`，且 `macdeploy.ResolveSunshineExecutable` 能从 `layout.SunshineAppBundle()` 解析出可执行文件，先取约定名 `sunshine`，不存在时读 `Info.plist` 的 `CFBundleExecutable`）用 `NewLaunchdServiceControl(macdeploy.SunshineLabel, layout.SunshinePlist())`，Windows 安装目录下存在 `sunshine\sunshine.exe` 时用 `NewWindowsServiceControl("desk-link-sunshine", wrapperPath)`，两者都以服务模式启动；`DESKLINK_SUNSHINE_BIN` 与 macOS 应用包内直接运行用子进程模式，应用包内同样按 `Contents/Resources/Sunshine.app` 调用 `ResolveSunshineExecutable` 解析。完整规则见 docs/modules/host-service/overview.md。

### Windows 服务启动方式（T4 installer）
Windows 安装器把 `desk-link-sunshine` 注册为手动启动（SCM 按需启动），安装流程只启动 `desk-link`。`sunshine.conf` 只由 `desk-link` 写入，所以由 `desk-link` 写好配置后启动、退出前停止该服务，开机不自启。服务名不变，程序路径改为 `sunshine\tools\sunshinesvc.exe`、服务不再带参数，conf 的目标位置为 `sunshine\config\sunshine.conf`（`Options.ConfigFile` 非空时 Manager 用 `Layout.WithConfigFile` 覆盖，daemon 在 Windows 服务模式下传入），见 `docs/modules/installer/layout.md` 与 `docs/decisions.md` 第 32 条。

### 服务模式启动时序图（M1 集成 T6）
下图是服务模式 `Manager.Start` 与退出时 `Manager.Stop` 的先后关系，函数名与上文业务流程一致，取舍见 docs/decisions.md 第 29 条。

```ascii
host-service      Manager             配置目录          ServiceControl        Sunshine 服务
     |  Start(ctx)  |                     |                    |                    |
     |------------->|                     |                    |                    |
     |              |  SelectPortSet      |                    |                    |
     |              |  (探测端口)         |                    |                    |
     |              |-------+             |                    |                    |
     |              |<------+             |                    |                    |
     |              |  WriteConfig        |                    |                    |
     |              |-------------------->|                    |                    |
     |              |  Stop(清掉残留)     |                    |                    |
     |              |------------------------------------------>|                   |
     |              |  执行 --creds       |                    |                    |
     |              |  (BinaryPath 非空时)|                    |                    |
     |              |  核验凭据文件       |                    |                    |
     |              |-------------------->|                    |                    |
     |              |  Start(启动服务)    |                    |                    |
     |              |------------------------------------------>|  kickstart/Start  |
     |              |                     |                    |------------------->|
     |              |  每 200 毫秒 GET /serverinfo (健康检查)    |                    |
     |              |-------------------------------------------------------------->|
     |  端口组      |  200 通过，记录 LastBase                  |                    |
     |<-------------|                     |                    |                    |
     |              |                     |                    |                    |
     |  Stop(ctx)   |  退出或关闭被控时   |                    |                    |
     |------------->|  Stop(停止服务)     |                    |                    |
     |              |------------------------------------------>|  SIGTERM/svc.Stop |
     |              |                     |                    |------------------->|
```

- 写配置在启动服务之前：服务只读 `sunshine.conf`，先启动会读到过期端口。
- Windows 的服务启动链如下图：sunshinesvc 不转交参数，Sunshine 无参数时读取自己目录下的 `config\sunshine.conf`，所以 `Layout.WithConfigFile` 把 conf 写到该处，其余状态文件仍在数据目录，见 `docs/decisions.md` 第 32 条。

```ascii
+----------------------------------+
| SCM Start desk-link-sunshine     |
| sunshine\tools\sunshinesvc.exe   |
+----------------------------------+
      |  工作目录设为 sunshine\
      v
+----------------------------------+
| 在用户会话启动 Sunshine.exe      |
| 无参数                           |
+----------------------------------+
      |  读取
      v
+----------------------------------+
| sunshine\config\sunshine.conf    |
+----------------------------------+
      |  file_state、credentials_file、pkey、cert、log_path、file_apps
      v
+----------------------------------+
| ProgramData\DeskLink\sunshine\   |
| 绝对路径，不依赖工作目录         |
+----------------------------------+
```
- `--creds` 在停止残留之后、启动服务之前执行，失败返回 `ErrCredentialsFailed` 且不调用 `ServiceControl.Start`。
- 健康检查超时或 ctx 取消时 Manager 调用 `ServiceControl.Stop` 后返回错误，回到未运行。
