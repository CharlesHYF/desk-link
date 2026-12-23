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
apps/desktop/internal/moonlight/moonlight.go   Options、Locate、内置位置查找、Launcher、EnsureConfigDir
apps/desktop/internal/moonlight/pairing.go     Pair：按 Moonlight 配对协议与被控端配对，写入主机条目并核验
apps/desktop/internal/moonlight/client_identity.go  读取或生成 Moonlight 客户端证书与私钥
apps/desktop/internal/moonlight/process.go     Stream（含 extraArgs）、StreamProcess（Wait、Stop、日志监视）
apps/desktop/internal/moonlight/logwatch.go    Moonlight 日志查找与增量读取、配对与串流失败标记、StreamFailure
apps/desktop/internal/moonlight/preflight.go   CheckStreamReady 串流前预检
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
                         +-----------+      stream       +-----------+
                         | Launcher  | ----------------> | Moonlight |
                         +-----------+                   +-----------+
                               |
                               | 配对协议 (HTTP/HTTPS, Moonlight 客户端身份)
                               v
                         +------------------+
                         | 被控端 Sunshine  |
                         +------------------+
```
Moonlight 的工作目录为 DeskLink 独立配置目录。2026-12-13 起 `Pair` 不再启动 `Moonlight pair`，由 `Launcher` 直接与被控端完成配对（决定 81），见"静默配对"一节。

## 独立配置目录
### 功能描述
DeskLink 使用自己的 Moonlight 配置，不读写用户自己安装的 Moonlight 配置。`EnsureConfigDir` 创建目录并写入空文件 `portable.dat`，Moonlight 以该目录为工作目录启动，看到 `portable.dat` 后把配置保存在工作目录里。`Pair` 与 `Stream` 每次执行前都会调用它，所以首次连接不需要单独初始化。它同时在当前平台的配置文件 `[General]` 中写入三项固定设置（已有其他键时保留原内容与行尾，同名键改为固定值）：`language=3` 使用简体中文界面，决定见 `docs/decisions.md` 第 64 条；`mdns=false` 关闭 Moonlight 的局域网发现，避免启动时监听 UDP 5353 触发 Windows 防火墙与 macOS 本地网络权限弹窗，决定见第 61 条；`confwarnings=false`（2026-12-12 起）关闭串流开始时的配置警告提示（如"所选分辨率高于显示器"），决定见第 76 条。`connwarnings` 保持 Moonlight 默认开启，串流窗口内的网络不佳提示对用户有用。

### 路径
| 项 | 值 |
| --- | --- |
| 配置目录 | `os.UserConfigDir()/DeskLink/moonlight`，目录权限 0700 |
| 标记文件 | 配置目录下的 `portable.dat`，空文件，已存在时不改动 |
| 工作目录 | 与配置目录相同，`exec.Cmd.Dir` 设为该目录 |

macOS 实测（2026-12-10）：Moonlight 6.2.0 识别 `portable.dat`，配置写在 `<配置目录>/moonlight-stream.com/Moonlight.ini`，运行日志为配置目录下的 `Moonlight-<时间戳>.log`。Windows 按 Qt 规则写在 `<配置目录>/Moonlight Game Streaming Project/Moonlight.ini`，`ReconcileHost` 两个位置都核对。

## 串流前核对已保存的主机（2026-12-10 起）
### 功能描述
Moonlight 的 `stream` 命令（以及 2026-12-13 前使用的 `pair` 命令）先按地址在已保存的主机中查找，找到后只轮询该主机的唯一标识。所有被控端 Sunshine 都叫 `DeskLink`，控制端又都经 `127.0.0.1:<端口>` 回环转发访问；同一端口换成另一台被控端，或被控端重装后 Sunshine 唯一标识变化，Moonlight 会一直记录 "Found unexpected PC" 并等待旧标识上线，直到超时退出，表现为连接后几秒到十几秒就断开，配对则会打到旧主机上提示 PIN 错误（`pair` 命令已不再使用）。

`ReconcileHost(ctx, address)` 在每次连接申请到会话后、配对与串流前执行：

1. 通过 `http://<address>/serverinfo` 读取被控端当前的 `uniqueid`，上限 5 秒。
2. 删除 `[hosts]` 中任一保存地址等于 `address`、但 `uuid` 不同的主机，其余主机重新从 1 编号并更新 `size`，先写临时文件再替换。
3. `uuid` 相同的主机把 `manualaddress` / `manualport` 改为 `address`。
4. 解码该主机的 `srvcert`，仅 PEM 类型为 `CERTIFICATE` 且 X.509 证书可解析时返回已保存配对证书；空 PEM 模板、截断或无效证书均视为未配对。配对轮询使用同一判定。
5. 保存了证书时，再用 `[General]` 中的 `certificate`、`key`、`uniqueid` 经 `https://<地址>:<端口-5>/serverinfo` 核验：被控端出示的证书必须与 `srvcert` 一致，响应 `PairStatus=1` 才算已配对；被控端返回 401/403、TLS 拒绝客户端证书、证书不一致或 `PairStatus` 不为 1 时按未配对返回；网络错误时只记录 Warn 日志，按配置判断。被控端撤销或禁用配对后 Moonlight 会报未配对，而 DeskLink 与 Moonlight 配置仍显示已配对，这一步让三方状态以被控端为准。

连接器据此处理：被控端记录已配对、但 Moonlight 没有当前被控端的配对证书时，先调用 `ForgetPairing`、结束本次会话，再重新调用一次 `ConnectDevice` 取得 PIN 并走自动配对。读取 serverinfo 或配置失败只记录 Warn 日志，按被控端记录继续连接。连接失败时记录失败阶段与原因。

## 串流前预检与日志监视（2026-12-12 起）
### 功能描述
Moonlight 6.2.0 命令行模式下，主窗口（`app/gui/main.qml:37-51`）、进度文案、错误对话框与"主机正在运行其他应用"的退出确认都没有参数或配置可以关闭，对话框关闭后以 0 退出。本轮不修改 Moonlight 源码（决定 76），改为 DeskLink 在启动前预检、在串流中读取日志，尽量不让 Moonlight 弹出对话框，并用 DeskLink 自己的中文提示代替。

### 串流前预检
`moonlightAdapter.StreamWithArgs` 在每次启动 `stream`（首次串流、`Restream`、`RestreamWithSwitch` 与被控端切换显示器后的重连）前调用 `Launcher.CheckStreamReady(ctx, address, appName)`，不通过时不启动 Moonlight，返回 `*StreamFailure`（`errors.Is(err, ErrStreamUnavailable)`），连接器按 `ReasonStreamFailed` 显示其文案。

| 顺序 | 检查 | 接口 | 失败文案 |
| --- | --- | --- | --- |
| 1 | 配置目录可创建、Moonlight 可执行文件存在 | 本机 | 配置目录错误原样返回；缺少可执行文件返回 `ErrStreamLaunchFailed`，文案为"画面组件启动失败" |
| 2 | 被控端在线可达 | `http://<address>/serverinfo` 读取 `uniqueid`，上限 5 秒 | 对方电脑的画面服务没有响应，请确认对方 DeskLink 正在运行后重试 |
| 3 | 本机已配对（证书判定） | Moonlight 配置中该 `uniqueid` 的有效 `srvcert` 与 `[General]` 客户端证书 | 本机与对方电脑的配对已失效，请重新连接以自动配对 |
| 4 | 被控端承认配对 | 用客户端证书经 `https://<地址>:<端口-5>/serverinfo`，被控端证书必须与 `srvcert` 一致且 `PairStatus=1` | 同上；网络错误按第 2 行文案 |
| 5 | 目标应用存在 | 同一 HTTPS 身份读取 `/applist`，`AppTitle` 忽略大小写等于 `appName` | 对方电脑没有可串流的应用 Desktop，请重新安装对方电脑上的 DeskLink |
| 6 | 被控端没有运行其他应用 | 第 4 步 serverinfo 的 `currentgame` 为 0 或等于目标应用 `ID` | 对方电脑正在串流应用 {名称}，请在对方电脑上结束后重试；应用编号不在列表中时为"正在串流其他应用" |

接口选择依据：这些正是 Moonlight 启动串流前自己检查的条件与数据来源（`app/cli/startstream.cpp` 的 `ComputerFound` 要求 `PS_PAIRED`、`getAppIndex` 按名称忽略大小写查找、`isNotStreaming` 与 `isStreamingApp` 判断 `currentGameId`），数据来自被控端 Sunshine 的 `serverinfo` 与 `applist`（desk-link-sunshine `src/nvhttp.cpp` 的 `serverinfo` 写入 `PairStatus`、`currentgame`，`applist` 写入 `AppTitle`、`ID`）。DeskLink 远程接口没有应用列表与当前应用字段，新增接口需要改 proto 与被控端，且结果仍取自同一 Sunshine，所以直接用 Moonlight 的客户端身份经回环地址访问。被控端运行其他应用时只提示，不代为结束（决定 76）。

### 串流期间的日志监视
`Stream` 启动进程后每 500 毫秒（`defaultLogPollInterval`）读取本次 Moonlight 进程的日志新增行：macOS 为工作目录中文件名时间戳不早于启动时刻的 `Moonlight-<秒>.log`（Moonlight 发行版写在 `Path::getLogDir()`，portable 模式即工作目录，`app/main.cpp:459-470`、`app/path.cpp:108`），Windows 为 DeskLink 重定向的 `Moonlight-desklink-<毫秒>.log`。匹配到下表的标记时记录失败、结束 Moonlight（会话已经结束，此时 Moonlight 只剩错误对话框），`Wait` 返回 `*StreamFailure`（`ErrStreamTerminated`），`DeskService` 把 `Error()` 作为 `desk:session-ended` 的 `errorMessage`，串流页提示"与 {设备名} 的连接已断开：{文案}"。启动观察期内出现标记时 `Stream` 直接返回该失败，不按"画面组件启动失败"处理。用户在轮询前自己关掉对话框使 Moonlight 退出时，退出前再读一次日志；被 `Stop` 结束的进程不再读。

| 日志标记 | 来源 | 界面文案 |
| --- | --- | --- |
| `Connection terminated: -100`（`ML_ERROR_NO_VIDEO_TRAFFIC`） | `app/streaming/session.cpp:98-106,136-138` | 没有收到对方电脑的画面数据，连接已中断，请重试 |
| `Connection terminated: -101`（`ML_ERROR_NO_VIDEO_FRAME`） | 同上 | 网络状况不佳，画面无法连续传输，连接已中断；可降低画质后重试 |
| `Connection terminated: -102`、`-103`（`UNEXPECTED_EARLY_TERMINATION`、`PROTECTED_CONTENT`） | 同上 | 对方电脑开始串流时出错，连接已中断；请关闭对方电脑上受版权保护的内容或重启对方电脑后重试 |
| `Connection terminated: -104`（`ML_ERROR_FRAME_CONVERSION`） | 同上 | 对方电脑画面编码出错，连接已中断；可关闭 HDR 或更换分辨率后重试 |
| `Connection terminated: <其他非 0>` | 同上 | 画面连接已中断（错误码 N），请重试；多次失败可导出诊断信息 |
| `Connection terminated: 0` | 正常结束 | 不处理 |
| 单独一行 `failed: <N>`（前一行为 `Starting <阶段>...`） | moonlight-common-c `src/Connection.c` 各阶段失败 | 建立画面连接失败（错误码 N），请重试；多次失败可导出诊断信息 |
| `"launch"` 或 `"resume"` `request failed with error`、`Aborting timed out request for .../launch?` 或 `/resume?` | `app/backend/nvhttp.cpp:536,551` | 对方电脑没有响应启动画面的请求，请重试；多次失败可导出诊断信息 |

错误码数值见 moonlight-common-c `src/Limelight.h` 的 `ML_ERROR_*`（-100 到 -104），本机核对的是 desk-link-sunshine 构建目录中同一子模块的头文件。`serverinfo` 等轮询请求的超时与失败不处理，Moonlight 不会因此结束会话。

被控端切换显示器重启 Sunshine 时，Moonlight 记录 `Connection terminated` 后停在对话框上；结束进程后 `ActiveConnection.Wait` 照常调用退出检查钩子，判定为切换显示器时在 5 秒期限内重新串流，不再等待用户点击对话框。

### 仍会出现的 Moonlight 界面
以下界面没有可匹配的日志或无法在启动前排除，Moonlight 对话框或窗口仍会出现：

| 界面 | 出现时机 | 说明 |
| --- | --- | --- |
| Moonlight 主窗口与进度文案（"正在连接""正在启动"） | 每次 `stream` | `main.qml` 总会显示，无参数关闭；2026-12-13 起配对不再启动 Moonlight，配对时不出现 |
| 配对窗口的 PIN 提示（作废，2026-12-13） | 不再出现 | 配对改由 DeskLink 完成，见下节与决定 81 |
| 配对成功提示（作废，2026-12-13） | 不再出现 | 同上 |
| "Failed to connect to X"、"Computer X has not been paired"、"Failed to find application X"、"Quitting app failed" | 预检通过后被控端状态又变化 | CLI 只弹框不写日志；预检已覆盖启动时的状态 |
| 其他应用运行中的退出确认 | 预检通过后、Moonlight 读取主机状态前被控端启动了其他应用 | 同上 |
| `Host returned error: ...`（被控端 launch 返回非 200） | 被控端拒绝启动串流 | `GfeHttpResponseException` 不写日志 |
| 启动参数校验错误（解码器不支持、4K 以上 H.264 等，`session.cpp:1222-1243`） | 画质参数与本机解码能力不符 | 只弹框；画质计算已按本机能力限制可选项 |
| "Unable to initialize video decoder"（`session.cpp:2222`） | 串流中解码器初始化失败 | 只弹框 |
| 串流窗口内的连接质量提示（`connwarnings`） | 网络不佳 | 有意保留 |

### 配对窗口中的 PIN
现状（2026-12-13 起）：配对全程不启动 Moonlight，控制端屏幕上不出现任何 Moonlight 窗口，PIN 只在 DeskLink 进程内存中参与密钥计算，不写入命令行参数、日志、错误信息与配置文件（决定 81，取代决定 76 中"配对窗口中的 PIN 仍会出现"这一部分）。

作废（2026-12-13）：`moonlight pair` 在 `CliPair.qml:12` 显示"请在 {主机} 上输入 '{PIN}'"，PIN 为明文，窗口从显示到 DeskLink 检测到新证书后结束进程通常持续数秒；输出摘要与输出日志把 PIN 替换为 `****`。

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
| `Pair(ctx, address, pin)` | 不启动进程（2026-12-13 起） | 由 DeskLink 按 Moonlight 配对协议完成，见"静默配对"一节。作废：`<bin> pair <address> --pin <pin>`，按日志失败标记与配置中的新证书判定结果 |
| `Stream(ctx, address, appName, extraArgs)` | `<bin> stream <address> <appName> --display-mode windowed --capture-system-keys always [extraArgs...]` | 返回 `*StreamProcess`，默认应用名常量 `DefaultAppName = "Desktop"`；两个固定参数让串流以窗口模式启动，并在鼠标已捕获、窗口有焦点时把 Win 与 Command 等系统键发给被控端（决定 64）；`extraArgs` 按顺序追加在固定参数之后，可为 nil |

以下两段与"配对失败日志标记"一节描述 2026-12-13 之前的 `Pair`，已作废。Moonlight 6.2.0 配对成功与失败都弹出需要点击的提示并以 0 退出，所以 `Pair` 不以退出码判断成功，也不等待用户关闭提示。启动前删除旧条目是因为 Moonlight 保存了旧证书时会提示"已经配对"并且不提交 PIN，被控端会一直等到配对超时。PIN 只通过命令行参数传递，不写日志；`Pair` 失败时错误信息里附带的 Moonlight 输出会把 PIN 替换为 `****`。开启 Moonlight 输出日志时，写入 `Moonlight-desklink-*.log` 的输出同样经 `pinMaskingWriter` 把 PIN 替换为 `****`，跨两次写入的 PIN 也会替换（2026-12-12 修复，此前日志文件保留 PIN 明文，回归用例见 `test_cases/desktop/regression/moonlight_pin_log_mask_test_cases.md`）。

#### 配对失败日志标记（2026-12-12 起，2026-12-13 作废）
`Pair` 不再读取 Moonlight 日志；`logwatch.go` 中的识别函数与下表保留给日志诊断，不参与配对判定。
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
| `ErrStreamLaunchFailed` | `Stream` 的 exec 失败，或进程启动后 3 秒内以非零状态退出；`Pair` 在本机找不到 Moonlight 可执行文件时也返回它，不向被控端发起配对 |
| `ErrPairFailed` | `Pair` 配对没有成功，信息为"静默配对"一节失败表中的中文说明，不含 PIN。作废（2026-12-13）：进程退出时没有证书或日志出现失败标记 |
| `context` 错误 | 调用方取消 ctx：`Pair` 停止当前配对请求并返回包装的 ctx 错误，`Stream` 在启动观察期内终止进程 |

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
| `Wait() error` | 阻塞到进程退出；日志出现串流失败标记时返回 `*StreamFailure`（`ErrStreamTerminated`），正常退出与被 `Stop` 终止返回 nil，其余返回退出错误 |
| `Stop() error` | 先请求正常结束（macOS 发 SIGTERM，Windows 直接结束进程），3 秒内未退出则强制结束；可重复调用 |

## 静默配对（2026-12-13 起）
### 功能描述
`Pair(ctx, address, pin)` 不启动 Moonlight，用 Moonlight 自己的客户端身份在 Go 里完成 moonlight-qt 6.2.0 的配对协议，再把被控端证书写入 DeskLink 独立 Moonlight 配置的主机条目，之后 `stream` 直接视为已配对。协议与配置格式的源码依据见 `docs/notes.md` 的"Moonlight 配对协议与主机条目格式"调查记录。签名、返回的错误与调用方不变。

### 步骤
1. `EnsureConfigDir`；Moonlight 可执行文件不存在时返回 `ErrStreamLaunchFailed`。
2. 读取当前平台配置 `[General]` 的 `certificate`、`key`：缺失或无法解析时按 Moonlight 的格式生成（RSA 2048、自签名、CN 与签发者为 `NVIDIA GameStream Client`、序列号 0、SHA-256 签名、有效期 20 个 365 天，私钥为 PKCS#8 PEM）并以 Qt `@ByteArray(...)` 写法写入；`uniqueid` 经 `EnsureClientUniqueID` 读取或生成，连接器交给被控端的也是这个值。
3. 经 HTTP 读取 `serverinfo` 的 `uniqueid`、`hostname`、`appversion`；`appversion` 主版本不小于 7 时用 SHA-256，否则用 SHA-1。
4. 按五个阶段经 HTTP 发送 `pair`：`getservercert`（带 16 字节盐与客户端证书 PEM 的十六进制，等待被控端提交 PIN，只受调用方 ctx 限制）、`clientchallenge`、`serverchallengeresp`、`clientpairingsecret`，再用客户端证书经 HTTPS（端口为 HTTP 端口减 5）发送 `phrase=pairchallenge`，HTTPS 只接受第 1 阶段出示的被控端证书。第 2 到第 5 阶段每个请求上限 5 秒，与 Moonlight 相同。AES-128-ECB 密钥为盐加 PIN 的哈希前 16 字节。
5. 删除各配置文件中同一被控端 `uuid` 的旧条目与当前平台配置中同一地址上其他被控端的条目，在 `[hosts]` 末尾写入 `hostname`、`manualaddress`、`manualport`、`srvcert`、`uuid`，重新编号并更新 `size`，先写临时文件再替换。
6. 用现有 `verifyServerPairing` 经 HTTPS 读取 `serverinfo`，被控端必须出示同一证书并返回 `PairStatus=1`；任何失败都删除刚写入的条目并返回 `ErrPairFailed`。

### 失败原因
全部包装 `ErrPairFailed`，连接器按现有规则映射为 `pairing-failed`，没有新增对外错误码；调用方取消或配对总时限到期时返回 ctx 错误，连接器照旧映射为配对超时。

| 情况 | 判定 | 错误信息中的说明 | 是否发送 unpair |
| --- | --- | --- | --- |
| PIN 错误 | 第 3 阶段后本地按随机挑战计算的哈希与被控端返回的不一致 | 配对 PIN 与被控端不一致 | 是 |
| 被控端拒绝 | 某阶段 `paired` 不为 1；或 `status_code` 不为 200 | 配对在第 N 阶段失败；被控端拒绝第 N 阶段请求（状态码 N） | `paired` 不为 1 且不是第 1 阶段时发送 |
| 签名校验失败 | 第 3 阶段 `pairingsecret` 的签名不能用被控端证书公钥校验 | 被控端证书签名校验失败 | 是 |
| 证书不一致 | 第 5 阶段 HTTPS 出示的证书与第 1 阶段不同 | 被控端 HTTPS 证书与配对时出示的证书不一致，疑似中间人 | 否 |
| 被控端正在与别的客户端配对 | 第 1 阶段 `status_code` 为 409 或 503，或 `paired=1` 但没有证书 | 被控端正在处理另一个配对请求 | 只有没有证书时发送 |
| 没有响应 | 请求出错或第 2 到第 5 阶段 5 秒内没有响应 | 配对请求没有得到被控端响应 | 否 |
| 写入后不承认 | 第 6 步核验失败 | 被控端不承认刚完成的配对 | 否 |

`unpair` 与 Moonlight 的做法一致，被控端 Sunshine 上游没有对应接口时返回 404，结果只记 Debug 日志。PIN 只用于计算密钥；网络错误不带请求地址；私钥只写入配置文件（权限 0600），不进入日志与错误信息。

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
  |     +-- 并发: Launcher.Pair 与 PairDevice (上限 70 秒)
  |           二者都成功才继续, 任一失败(含超时与调用方取消)取消另一方
  |           --> ForgetPairing(回滚 is_paired) --> EndConnection, 返回 ConnectError
  |
  +-- report(StartStream)
  +-- Stream(address, "Desktop") --失败--> EndConnection, 返回 ConnectError
  |
  +-- 返回 ActiveConnection
```

### 配对并发规则
- `Launcher.Pair` 与 `PairDevice` 同时发起：`Pair` 的第 1 阶段等被控端 Sunshine 收到 PIN，`PairDevice` 让被控端提交 PIN，二者缺一不可（2026-12-13 起 `Pair` 不再启动 Moonlight）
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
| `ReasonPeerOffline` | `PEER_OFFLINE` | 检查网络 | {设备名} 已离线；设备 ID 连接时 {设备名} 为 3-3-3 分组的设备 ID。（作废，2026-12-12：按 IP 直连时的 `BuildDirectUnreachableMessage`） |
| `ReasonDeviceNotFound` | `DEVICE_NOT_FOUND` | 检查网络 | 设备 ID {设备名} 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网 |
| `ReasonIncompatibleVersion` | `INCOMPATIBLE_VERSION` | 验证身份 | 对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接 |
| `ReasonRemoteControlDisabled` | `REMOTE_CONTROL_DISABLED` | 验证身份 | {设备名} 没有开启'允许被远程控制' |
| `ReasonAccountMismatch` | `ACCOUNT_MISMATCH` | 验证身份 | {设备名} 不属于当前账号，请改用设备 ID 和验证码连接 |
| `ReasonPeerBusy` | `PEER_BUSY` | 验证身份 | {设备名} 正在被 {另一设备名} 控制；`busy_client_name` 为空时为"正在被其他设备控制" |
| `ReasonPeerPermissionMissing` | `PEER_PERMISSION_MISSING` | 验证身份 | {设备名} 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权 |
| `ReasonPairingTimeout` | `PAIRING_TIMEOUT` 或 70 秒总时长耗尽 | 配对 | 自动配对超时，请重试；多次失败可导出诊断信息 |
| `ReasonMoonlightLaunchFailed` | `ErrStreamLaunchFailed` | 启动画面 | 画面组件启动失败，请重新安装 DeskLink 或导出诊断信息 |
| `ReasonPairingFailed` | `ErrPairFailed`（PRD 未列出，本任务补充） | 配对 | 自动配对失败，请重试；多次失败可导出诊断信息 |
| `ReasonStreamFailed` | `*moonlight.StreamFailure`：串流前预检失败或启动观察期内日志出现失败标记（2026-12-12 起） | 启动画面 | 取 `StreamFailure.Message`，见"串流前预检与日志监视" |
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
下图把四步进度与 Moonlight 进程的生命周期放在同一条时间线上：配对由 DeskLink 自己完成，不启动 Moonlight（2026-12-13 起，此前为一次性的 `pair` 命令，已作废），`stream` 是长期进程，会话清理由 `ActiveConnection` 在 Moonlight 退出或 `Stop` 时触发。

```ascii
步骤进度              ConnectionService 调用              Moonlight 进程
--------              ----------------------              --------------
[1/4] 检查网络        ConnectDevice
[2/4] 验证身份        (ConnectDevice 成功, 得到 address、pin、is_paired)
                      |
                      +-- is_paired 为 false:
[3/4] 配对            PairDevice  <--- 并发, 上限 70 秒 --->  Launcher.Pair (不启动 Moonlight)
                      |                                       |
                      +-- 二者都成功才继续, 任一失败取消另一方, 配对请求随之结束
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
Go 测试与源码同目录。配对用 `pairing_test.go` 中按协议行为的假被控端 Sunshine 验证，同时断言没有启动 Moonlight。Moonlight 用 `TestMain` 重入当前测试二进制模拟，ConnectionService 用假实现，都不依赖真实 Moonlight。用例清单见 `test_cases/desktop/unit/moonlight_test_cases.md`，执行 `cd apps/desktop && go test -race ./internal/...`。

## 后续任务
- 真机实测 `portable.dat` 的识别方式与 Moonlight 命令行参数在两个平台上的行为
