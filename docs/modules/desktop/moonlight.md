# Moonlight 管理与连接流程（desktop / moonlight、connector）
> 模块职责：在桌面应用的 Go 侧于用户会话内启动 Moonlight，完成自动配对与串流，并在会话结束时清理服务端连接
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：本机 desk-link 服务的 `ConnectionService`（见 `docs/modules/proto/connection-api.md`）
> 需求来源：docs/prd.md 3.0 整体架构、3.4 同账号连接与自动配对

## 当前状态
Go 侧能力与无界面命令 `desklink-connect` 已完成，用于两台真机实测。Wails 界面的连接已由 `DeskService.runConnect` 调用 `connector.Connector`，并把 `Stage` 转换为连接进度事件，见 `desk-service.md`。

Moonlight 必须在用户会话里启动，desk-link 服务以系统身份运行，不启动 Moonlight，所以这部分放在桌面应用而不是 host-service。

## 目录结构
```text
apps/desktop/internal/moonlight/moonlight.go   Options、Locate、内置位置查找、Launcher、EnsureConfigDir、Pair
apps/desktop/internal/moonlight/process.go     Stream（含 extraArgs）、StreamProcess（Wait、Stop）
apps/desktop/internal/connector/connector.go   Stage、Connector、WithQuality、ActiveConnection（含 Restream、RestreamWithSwitch、退出检查）
apps/desktop/internal/connector/failure.go     ConnectError、Reason、失败文案
apps/desktop/cmd/desklink-connect/main.go      无界面控制端命令
```

## 总览
```ascii
+-----------+  Connect   +-----------+  ConnectDevice 等  +--------------------+
| 界面或    | ---------> | Connector | -----------------> | ConnectionService  |
| 命令行    |            |           |                    | (本机 desk-link)   |
+-----------+            +-----------+                    +--------------------+
                               |
                               | Pair、Stream
                               v
                         +-----------+   pair / stream   +-----------+
                         | Launcher  | ----------------> | Moonlight |
                         +-----------+                   +-----------+
```
Moonlight 的工作目录为 DeskLink 独立配置目录。

## 独立配置目录
### 功能描述
DeskLink 使用自己的 Moonlight 配置，不读写用户自己安装的 Moonlight 配置。`EnsureConfigDir` 创建目录并写入空文件 `portable.dat`，Moonlight 以该目录为工作目录启动，看到 `portable.dat` 后把配置保存在工作目录里。`Pair` 与 `Stream` 每次启动前都会调用它，所以首次连接不需要单独初始化。它同时在当前平台的配置文件 `[General]` 中写入两项固定设置（已有其他键时保留原内容与行尾，同名键改为固定值）：`language=3` 使用简体中文界面，决定见 `docs/decisions.md` 第 64 条；`mdns=false` 关闭 Moonlight 的局域网发现，避免启动时监听 UDP 5353 触发 Windows 防火墙与 macOS 本地网络权限弹窗，决定见第 61 条。

### 路径
| 项 | 值 |
| --- | --- |
| 配置目录 | `os.UserConfigDir()/DeskLink/moonlight`，目录权限 0700 |
| 标记文件 | 配置目录下的 `portable.dat`，空文件，已存在时不改动 |
| 工作目录 | 与配置目录相同，`exec.Cmd.Dir` 设为该目录 |

macOS 实测（2026-12-10）：Moonlight 6.2.0 识别 `portable.dat`，配置写在 `<配置目录>/moonlight-stream.com/Moonlight.ini`，运行日志为配置目录下的 `Moonlight-<时间戳>.log`。Windows 按 Qt 规则写在 `<配置目录>/Moonlight Game Streaming Project/Moonlight.ini`，`ReconcileHost` 两个位置都核对。

## 串流前核对已保存的主机（2026-12-10 起）
### 功能描述
Moonlight 的 `pair` 与 `stream` 命令先按地址在已保存的主机中查找，找到后只轮询该主机的唯一标识。所有被控端 Sunshine 都叫 `DeskLink`，控制端又都经 `127.0.0.1:<端口>` 回环转发访问；同一端口换成另一台被控端，或被控端重装后 Sunshine 唯一标识变化，Moonlight 会一直记录 "Found unexpected PC" 并等待旧标识上线，直到超时退出，表现为连接后几秒到十几秒就断开，配对则会打到旧主机上提示 PIN 错误。

`ReconcileHost(ctx, address)` 在每次连接申请到会话后、配对与串流前执行：

1. 通过 `http://<address>/serverinfo` 读取被控端当前的 `uniqueid`，上限 5 秒。
2. 删除 `[hosts]` 中任一保存地址等于 `address`、但 `uuid` 不同的主机，其余主机重新从 1 编号并更新 `size`，先写临时文件再替换。
3. `uuid` 相同的主机把 `manualaddress` / `manualport` 改为 `address`。
4. 解码该主机的 `srvcert`，仅 PEM 类型为 `CERTIFICATE` 且 X.509 证书可解析时返回已保存配对证书；空 PEM 模板、截断或无效证书均视为未配对。配对轮询使用同一判定。
5. 保存了证书时，再用 `[General]` 中的 `certificate`、`key`、`uniqueid` 经 `https://<地址>:<端口-5>/serverinfo` 核验：被控端出示的证书必须与 `srvcert` 一致，响应 `PairStatus=1` 才算已配对；被控端返回 401/403、TLS 拒绝客户端证书、证书不一致或 `PairStatus` 不为 1 时按未配对返回；网络错误时只记录 Warn 日志，按配置判断。被控端撤销或禁用配对后 Moonlight 会报未配对，而 DeskLink 与 Moonlight 配置仍显示已配对，这一步让三方状态以被控端为准。

连接器据此处理：被控端记录已配对、但 Moonlight 没有当前被控端的配对证书时，先调用 `ForgetPairing`、结束本次会话，再重新调用一次 `ConnectDevice` 取得 PIN 并走自动配对。读取 serverinfo 或配置失败只记录 Warn 日志，按被控端记录继续连接。连接失败时记录失败阶段与原因。

## Locate
### 功能描述
返回 `Options{BinaryPath, ConfigDir}`。可执行文件路径按下表顺序确定，`Locate()` 签名不变，当前程序路径由内部 `locateBinary` 通过 `os.Executable()` 取得并传给 `locateBinaryIn`。

| 顺序 | 来源 | 说明 |
| --- | --- | --- |
| 1 | 环境变量 `DESKLINK_MOONLIGHT_BIN` | 非空时直接使用，不检查文件是否存在 |
| 2 | Windows 内置位置 | `<desklink.exe 所在目录>\moonlight\Moonlight.exe`，安装器放置的位置，文件存在才使用 |
| 2 | macOS 内置位置 | 当前程序位于 `<X>.app/Contents/MacOS/<程序名>` 时为 `<X>.app/Contents/Resources/Moonlight.app/Contents/MacOS/Moonlight`，文件存在才使用；程序不在应用包内（例如 `bin/desklink`）时跳过 |
| 3 | macOS 系统安装位置 | `/Applications/Moonlight.app/Contents/MacOS/Moonlight`，文件存在才使用 |
| 3 | Windows 系统安装位置 | `%ProgramFiles%\Moonlight Game Streaming\Moonlight.exe`，文件存在才使用；`ProgramFiles` 为空时跳过这一步，仍可使用第 2 步的内置位置 |
| 3 | 其他系统 | 没有内置位置与系统安装位置 |

`os.Executable()` 失败时按当前程序路径为空处理，跳过第 2 步。

### 异常
| 错误 | 触发条件 |
| --- | --- |
| `ErrMoonlightNotFound` | 环境变量为空且内置位置与系统安装位置都不存在；错误信息列出查过的全部路径，`ProgramFiles` 为空时注明已跳过系统安装位置 |

### 构建内置 Moonlight
macOS 用 `make build-macos-app MOONLIGHT_APP=<Moonlight.app 路径>` 把整个 Moonlight.app 复制到 `DeskLink.app/Contents/Resources/Moonlight.app`，步骤见 `test_cases/desktop/manual/build_macos_app.md`。Windows 由安装器把 Moonlight 放进 `<安装目录>\moonlight\`。

## 命令行
### 功能描述
| 方法 | 命令 | 说明 |
| --- | --- | --- |
| `Pair(ctx, address, pin)` | `<bin> pair <address> --pin <pin>` | 启动前删除配置中同一被控端标识的旧条目；运行中每 200 毫秒先检查 Moonlight 日志，出现配对失败标记时终止进程并返回 `ErrPairFailed`，再检查配置，被控端证书写入后终止进程并返回成功；进程自行退出时同样先看日志标记，再以配置中是否有新证书判定结果 |
| `Stream(ctx, address, appName, extraArgs)` | `<bin> stream <address> <appName> --display-mode windowed --capture-system-keys always [extraArgs...]` | 返回 `*StreamProcess`，默认应用名常量 `DefaultAppName = "Desktop"`；两个固定参数让串流以窗口模式启动，并在鼠标已捕获、窗口有焦点时把 Win 与 Command 等系统键发给被控端（决定 64）；`extraArgs` 按顺序追加在固定参数之后，可为 nil |

Moonlight 6.2.0 配对成功与失败都弹出需要点击的提示并以 0 退出，所以 `Pair` 不以退出码判断成功，也不等待用户关闭提示。启动前删除旧条目是因为 Moonlight 保存了旧证书时会提示"已经配对"并且不提交 PIN，被控端会一直等到配对超时。PIN 只通过命令行参数传递，不写日志；`Pair` 失败时错误信息里附带的 Moonlight 输出会把 PIN 替换为 `****`。

#### 配对失败日志标记（2026-12-12 起）
Moonlight 配对失败后停在需要点击的错误对话框上，不会自行退出，配置里也不会出现证书，旧实现要等满 70 秒配对期限才报超时。`Pair` 按下表读取本次 Moonlight 进程的日志：macOS 为工作目录中文件名时间戳不早于进程启动时刻的 `Moonlight-<秒>.log`，Windows 为 DeskLink 重定向标准输出与标准错误的 `Moonlight-desklink-<毫秒>.log`。日志标记优先于证书判定，即使配置中出现有效证书也判定失败。

| 日志标记 | 来源（moonlight-qt 6.2.0） | 说明 |
| --- | --- | --- |
| `Failed pairing at stage #N` | `app/backend/nvpairingmanager.cpp` 第 1 到第 5 阶段 | 配对在第 N 阶段失败 |
| `Incorrect PIN` | 同上 | 配对 PIN 与被控端不一致 |
| `MITM detected` | 同上 | 被控端证书签名校验失败 |
| `Server likely already pairing` | 同上 | 被控端正在处理另一个配对请求 |
| `"pair" request failed with error` | `app/backend/nvhttp.cpp` | 配对请求没有得到被控端响应 |

源码核实：Moonlight 只在第 5 阶段 HTTPS `pairchallenge` 成功后才把被控端证书交给 `NvComputer` 并写入 `[hosts]`（`nvpairingmanager.cpp:370`、`computermanager.cpp:615-619`），第 5 阶段失败时配置中只有空 PEM 模板，详见 `test_cases/desktop/regression/moonlight_pair_stage_failure_test_cases.md`。

### 返回与异常
| 错误 | 触发条件 |
| --- | --- |
| `ErrStreamLaunchFailed` | `Stream` 的 exec 失败，或进程启动后 3 秒内以非零状态退出；`Pair` 的 exec 失败也包装它 |
| `ErrPairFailed` | `Pair` 进程退出时配置中没有被控端证书，信息含退出码（非零时）与前 512 字节输出；或日志出现配对失败标记，信息为标记对应的中文说明，不含 PIN |
| `context` 错误 | 调用方取消 ctx：`Pair` 终止命令，`Stream` 在启动观察期内终止进程 |

`Stream` 在 3 秒观察期内以退出码 0 结束视为正常，返回的句柄 `Wait` 立即返回。观察期结束后进程继续运行，退出不再算启动失败。`Stream` 启动的进程不随 ctx 取消结束，只由 `Stop` 或用户关闭窗口结束。

### 串流参数
画质参数由 `quality.BuildMoonlightArgs` 生成，经 `extraArgs` 传给 `stream`，DeskLink 不修改 Moonlight 的设置文件。

| 参数 | 写法与取值 | 来源 |
| --- | --- | --- |
| `--resolution` | `<宽>x<高>`，如 `2560x1440` | 生效选择的分辨率 |
| `--fps` | 整数，如 `60`；Moonlight 接受 10 到 480，越界只告警 | 生效选择的帧率 |
| `--bitrate` | 整数 Kbps，如 `30000` 表示 30 Mbps；Moonlight 接受 500 到 500000 | 生效选择的码率乘 1000 取整 |
| `--video-codec` | `auto`、`H.264`、`HEVC`、`AV1` | 生效选择的编码格式，空值按 `auto` |
| `--hdr` 或 `--no-hdr` | 开关型参数，二选一 | 生效选择的 HDR |
| `--packet-size` | 整数字节，Moonlight 要求不小于 1024 | 固定 1024，保证视频包不超过 tailnet MTU，见 `docs/modules/desktop/quality.md` |

依据：`docs/notes.md` 调查记录 T3 与 `docs/prd.md` 3.6 引用的 moonlight-qt `app/cli/commandlineparser.cpp`。本次实现环境无法联网重新核对该源文件，`--video-codec` 的取值写法与 `--hdr`、`--no-hdr` 成对出现这两点沿用 `docs/modules/desktop/quality.md` 的结论，仍待真机实测确认。

### StreamProcess
| 方法 | 说明 |
| --- | --- |
| `Wait() error` | 阻塞到进程退出；正常退出与被 `Stop` 终止返回 nil，其余返回退出错误 |
| `Stop() error` | 先请求正常结束（macOS 发 SIGTERM，Windows 直接结束进程），3 秒内未退出则强制结束；可重复调用 |

## 连接流程
### 功能描述
`Connector.Connect(ctx, deviceID, requestedName, report)` 完成一次连接，`report` 在每步开始时被调用（可为 nil）。`requestedName` 是界面传入的设备名，为空时使用 `deviceID`。步骤对应 PRD 3.4 第 6 条的四步进度。

| Stage | 进度文案 | 触发时机 |
| --- | --- | --- |
| `StageCheckNetwork` | 检查网络 | 调用 `ConnectDevice` 之前 |
| `StageVerifyIdentity` | 验证身份 | `ConnectDevice` 成功之后 |
| `StagePairing` | 配对 | `is_paired` 为 false 时，开始配对之前 |
| `StageStartStream` | 启动画面 | 调用 `Stream` 之前 |

### 画质参数
`Connect(ctx, deviceID, requestedName, report, options...)` 的可选项 `WithQuality(selection, displayID)` 设置画质：

- `ConnectDevice` 请求带上 `display_id`，并把档位转换为 `quality_preset`（hd 对应 HIGH，balanced、smooth 同名，custom 为未指定）。
- `Stream` 阶段改用 `StreamWithArgs`，把 `quality.BuildMoonlightArgs(selection)` 追加到命令行。
- 不传 `WithQuality` 时行为不变，仍是 `Stream(address, appName)`，`deskservice` 现有调用不受影响。
- 传了 `WithQuality` 而启动器没有实现 `QualityRunner` 时返回 `ErrQualityUnsupported`，`NewMoonlightRunner` 返回的适配器实现了它。

### 业务流程
```ascii
Connect
  |
  +-- report(CheckNetwork)
  +-- ConnectDevice(device_id) --失败--> EndConnection, 返回 ConnectError
  +-- report(VerifyIdentity)
  |
  +-- is_paired == false ?
  |     +-- report(Pairing)
  |     +-- 并发: Moonlight pair 与 PairDevice (上限 70 秒)
  |           二者都成功才继续, 任一失败(含超时与调用方取消)取消另一方
  |           --> ForgetPairing(回滚 is_paired) --> EndConnection, 返回 ConnectError
  |
  +-- report(StartStream)
  +-- Stream(address, "Desktop") --失败--> EndConnection, 返回 ConnectError
  |
  +-- 返回 ActiveConnection
```

### 配对并发规则
- Moonlight `pair` 与 `PairDevice` 同时发起：Moonlight 等被控端 Sunshine 收到 PIN，`PairDevice` 让被控端提交 PIN，二者缺一不可
- 先返回错误的一方决定失败原因，另一方随即被取消，取消带来的错误不覆盖原因
- 总时长上限 70 秒（`pairingTimeout`，覆盖被控端 30 秒配对窗口加网络往返），超过后取消两方，失败原因为配对超时
- 调用方取消 ctx 时返回包装了 `context.Canceled` 的普通错误，不是 `ConnectError`

### ActiveConnection
| 方法 | 说明 |
| --- | --- |
| `Wait() error` | 等待 Moonlight 退出，然后调用 `EndConnection`；返回进程退出错误与清理错误的合并结果 |
| `Stop() error` | 终止 Moonlight，然后调用 `EndConnection`，会话结束清理；可重复调用 |
| `Restream(ctx, selection) error` | 停止当前 Moonlight 进程，用新画质参数在同一回环地址重新启动 `stream`，不重新配对、不调用 `EndConnection`；重新串流期间 `Wait` 不返回，改为等待新进程 |
| `RestreamWithSwitch(ctx, selection, switchFn) error` | 会话中切换被控端显示器：先停止旧 Moonlight，再执行 `switchFn`（`SwitchPeerDisplay`，被控端重启完 Sunshine 才返回），最后用 `selection` 启动新 Moonlight；整个过程 `Wait` 不返回 |
| `SetExitChecker(checker)` | 注入退出检查钩子，`Wait` 在 Moonlight 自行退出时调用，未注入时保持直接结束 |
| `SetReconnectPolicy(deadline, retryInterval)` | 设置被控端切换后的重连期限与重试间隔，不大于 0 取默认值（5 秒与 500 毫秒），测试用 |
| `Selection() quality.Selection` | 当前串流使用的画质选择 |
| `DeviceID()`、`DeviceName()` | 对端设备 ID 与显示名；显示名优先取 `ConnectDevice` 响应的设备名，没有时取 `requestedName`，二者都为空时为设备 ID |

`Restream` 失败（旧进程已停止而新进程没有启动）时返回错误，`Wait` 随后返回并清理服务端会话；连接已结束（`Stop`，或 Moonlight 自行退出后 `Wait` 已清理会话）时调用返回 `ErrConnectionStopped`，不再启动新的 Moonlight；中继监视收到该错误时不发送 `quality:relay-downgraded`。`Restream` 与 `Stop` 串行执行。

`EndConnection` 只调用一次，`Wait` 与 `Stop` 同时调用也不会重复。清理使用独立于调用方 ctx 的 10 秒超时，因为会话结束时调用方的 ctx 可能已经取消。

### 会话中切换显示器
被控端 `SwitchDisplay` 会先停止再启动 Sunshine，Moonlight 串流随之中断，所以切换显示器无论画质选择是否变化都必须重新拉起 Moonlight。若先调用 `SwitchPeerDisplay` 再 `Restream`，Moonlight 在被控端重启期间退出，`Wait` 会判定会话结束并调用 `EndConnection`，之后的 `Restream` 只能返回 `ErrConnectionStopped`。`RestreamWithSwitch` 在 `controlMutex` 下先置 `isRestreaming` 并创建 `restreamDone`，再停止旧进程，所以旧进程退出不会结束会话。

| 情况 | 行为 |
| --- | --- |
| `switchFn` 成功 | 用 `selection` 启动新 Moonlight，更新 `Selection()`，返回 nil |
| `switchFn` 失败 | 被控端返回错误时已回滚原显示器；网络中断等无法确认被控端结果时，以被控端推送的 `active_display_id` 为准。用原画质重新启动 Moonlight，返回 `switchFn` 的错误，会话不结束 |
| 重新启动失败 | 返回错误（含 `switchFn` 错误），`Wait` 随后结束会话并调用 `EndConnection` |
| 连接已结束 | 返回 `ErrConnectionStopped`，不执行 `switchFn` |

被控端已重启完 Sunshine 时，调用方取消 ctx 也要拉起 Moonlight，所以重新启动使用 `context.WithoutCancel(ctx)`。

### 被控端自动切回主屏
被控端轮询发现串流显示器被拔掉时会自行切回主屏并重启 Sunshine，控制端没有发起任何调用。`Wait` 在 Moonlight 自行退出、没有在重新串流、也没有被 `Stop` 时，先调用 `SetExitChecker` 注入的钩子，再决定是否结束会话：

```ascii
Moonlight 退出 (非 Restream、非 Stop)
  |
  +-- 未注入钩子 --------------------------------------> 结束会话 (EndConnection)
  |
  +-- 调用钩子 (ctx 随 Stop 取消)
        |
        +-- 返回 false (用户关闭窗口、读取被控端失败) --> 立即结束会话，不增加延迟
        |
        +-- 返回 true + 新画质 (被控端串流显示器已变)
              |
              +-- 重连期限 5 秒内重试启动 Moonlight ----> 成功: Wait 继续等待新进程
              +-- 期限内仍失败 ------------------------> 结束会话 (EndConnection)
```

重连期限 `defaultReconnectDeadline` 取 PRD 3.6 的 5 秒重连目标；Sunshine 仍在启动、Moonlight 在 3 秒观察期内失败时，间隔 500 毫秒重试，剩余时间不足一个间隔就停止。重连期间 `Stop` 先取消生命周期 ctx，不必等满期限；重连与 `Restream`、`Stop` 共用 `controlMutex` 串行执行，放弃重连时在释放 `controlMutex` 前标记连接已结束。`Stop` 取消生命周期 ctx 后，迟到的钩子结果、重连启动、`installReconnected` 与 `Restream` 都先检查 ctx，已请求停止时不再启动 Moonlight；`moonlight.Launcher.Stream` 收到已取消的 ctx 时不启动进程，避免窗口弹出后又被关闭。钩子由 `streaming.Service.WatchSession` 注入，判定规则见 `streaming.md`。

### 回环地址与被控端端口组
`address` 是 `ConnectDevice` 返回的 `moonlight_address`，形如 `[::1]:<对端 Sunshine 实际基准端口>`（2026-12-10 起，原为 `127.0.0.1:<控制端回环基准端口>`，见 docs/decisions.md 第 58 条），取自控制端本机的 `LoopbackForward.PortSet.Base`（`apps/host-service/internal/connection/service.go:253`）。被控端重启 Sunshine 可能换端口组，但被控端把 tailnet 标准端口转发到本机实际端口（`packages/core/ports/host_forward.go` 的 `BuildHostRoutes`），并在重启后重建转发（见 `docs/modules/host-service/hostinfo.md` 第 5 条）。控制端地址不含被控端端口，所以重新启动 Moonlight 复用同一 `address`，不需要重新读取。

## 失败文案
### 功能描述
连接失败返回 `*ConnectError{Stage, Reason, Message, Cause}`，`Message` 可直接显示，`Cause` 保留底层错误供诊断，不显示。原因取自 `ConnectDevice` 或 `PairDevice` 错误详情里的 `ConnectFailure`，不解析错误字符串；Moonlight 侧的失败由 `moonlight` 包的错误决定。

`{设备名}` 优先取 `ConnectDeviceResponse.device_name`，未拿到时用 `requestedName`，再为空时用 `device_id`。`ConnectDevice` 自身失败时还没有响应，所以这一步的文案使用 `requestedName`，为空时使用 `device_id`。

### 文案表
| Reason | 来源 | Stage | 文案 |
| --- | --- | --- | --- |
| `ReasonPeerOffline` | `PEER_OFFLINE` | 检查网络 | {设备名} 已离线；按 IP 直连（`ConnectByCode`）时改为 `BuildDirectUnreachableMessage`：连接不到 {IP}。请确认对方电脑已打开 DeskLink，并且两台电脑在同一局域网 |
| `ReasonRemoteControlDisabled` | `REMOTE_CONTROL_DISABLED` | 验证身份 | {设备名} 没有开启'允许被远程控制' |
| `ReasonAccountMismatch` | `ACCOUNT_MISMATCH` | 验证身份 | {设备名} 不属于当前账号，请改用连接码连接 |
| `ReasonPeerBusy` | `PEER_BUSY` | 验证身份 | {设备名} 正在被 {另一设备名} 控制；`busy_client_name` 为空时为"正在被其他设备控制" |
| `ReasonPeerPermissionMissing` | `PEER_PERMISSION_MISSING` | 验证身份 | {设备名} 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权 |
| `ReasonPairingTimeout` | `PAIRING_TIMEOUT` 或 70 秒总时长耗尽 | 配对 | 自动配对超时，请重试；多次失败可导出诊断信息 |
| `ReasonMoonlightLaunchFailed` | `ErrStreamLaunchFailed` | 启动画面 | 画面组件启动失败，请重新安装 DeskLink 或导出诊断信息 |
| `ReasonPairingFailed` | `ErrPairFailed`（PRD 未列出，本任务补充） | 配对 | 自动配对失败，请重试；多次失败可导出诊断信息 |
| `ReasonUnknown` | 没有可识别的详情，如 tailnet 未启动 | 当前步骤 | {设备名} 连接失败，请重试；多次失败可导出诊断信息 |

## desklink-connect 命令
### 功能描述
无界面的控制端命令，用于两台真机实测，不依赖 Vue 界面。

```text
desklink-connect -device <device_id> [-preset hd|balanced|smooth] [-display <显示器编号>] [-discovery <local-api.json 路径>] [-forget]
```

| 参数 | 说明 |
| --- | --- |
| `-device` | 必填，对端 StableNodeID，可由 `LocalService.ListPeerLinks` 获取 |
| `-discovery` | 本地接口发现文件路径；默认按 host-service 数据目录规则拼接：`DESKLINK_DATA_DIR` 优先，否则 Windows 为 `%ProgramData%\DeskLink`，macOS 为 `/Library/Application Support/DeskLink`，其他系统为用户配置目录下的 `DeskLink` |
| `-preset` | 画质档位，默认 `balanced`；只接受 hd、balanced、smooth，其他值退出码为 2 |
| `-display` | 开始串流的被控端显示器编号，默认对端主屏；经 `streaming.BuildConnectDisplayID` 处理后作为 `ConnectDevice` 的 `display_id` 发送，请求的显示器不存在时改发活动显示器或主屏 |
| `-forget` | 调用 `ForgetPairing` 删除该设备的配对记录后退出 |

启动前先用 `GetPeerHostInfo`、`ListPeerLinks` 与本机能力算出生效画质并打印（链路为中继时直接用流畅档，码率不超过 10 Mbps）；连接成功后按 2 秒间隔监视链路，直连变中继时自动重新串流并打印 `[事件] quality:relay-downgraded ...`，中继变直连只打印 `[事件] quality:direct-restored ...`，见 `streaming.md`。

输出：逐行打印 `[1/4] 检查网络` 到 `[4/4] 启动画面`；失败时在标准错误打印步骤与失败文案，并附底层详情；连接成功后等待 Moonlight 退出，收到 SIGINT 或 SIGTERM 时调用 `Stop` 后退出。退出码：成功 0，失败 1，缺少 `-device` 为 2。Moonlight 路径取 `Locate()`，开发时可用 `DESKLINK_MOONLIGHT_BIN` 覆盖。

## 进度与进程生命周期
### 功能描述
下图把四步进度与 Moonlight 进程的生命周期放在同一条时间线上：`pair` 是一次性命令，`stream` 是长期进程，会话清理由 `ActiveConnection` 在 Moonlight 退出或 `Stop` 时触发。

```ascii
步骤进度              ConnectionService 调用              Moonlight 进程
--------              ----------------------              --------------
[1/4] 检查网络        ConnectDevice
[2/4] 验证身份        (ConnectDevice 成功, 得到 address、pin、is_paired)
                      |
                      +-- is_paired 为 false:
[3/4] 配对            PairDevice  <--- 并发, 上限 70 秒 --->  moonlight pair <address> --pin <pin>
                      |                                       |
                      +-- 二者都成功才继续, 任一失败取消另一方, pair 命令随之结束
                      +-- 配对失败或取消: 先 ForgetPairing 回滚 is_paired, 再 EndConnection
                      |
[4/4] 启动画面        |                                       moonlight stream <address> Desktop
                      |                                       |
                      |                                       +-- 3 秒观察期内非零退出: ErrStreamLaunchFailed
                      |                                       +-- 观察期后继续运行, 画面出现
                      |
返回 ActiveConnection  |
                      |                                       Moonlight 退出: 用户关闭窗口
                      |                                       或 StreamProcess.Stop:
                      |                                         SIGTERM(Windows 直接结束), 3 秒未退出则强制结束
                      |
                      EndConnection (只调用一次, 独立 10 秒超时)
```

任一步骤失败都会先调用 `EndConnection` 再返回 `*ConnectError`，此时 `stream` 进程尚未启动或已被终止。

## 测试
Go 测试与源码同目录。Moonlight 用 `TestMain` 重入当前测试二进制模拟，ConnectionService 用假实现，都不依赖真实 Moonlight。用例清单见 `test_cases/desktop/unit/moonlight_test_cases.md`，执行 `cd apps/desktop && go test -race ./internal/...`。

## 后续任务
- 真机实测 `portable.dat` 的识别方式与 Moonlight 命令行参数在两个平台上的行为
