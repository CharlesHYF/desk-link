# 控制端与被控端接口（proto / tailnet 接口）
> 模块职责：定义并实现两台 DeskLink 之间（含将来的手机控制端）的 ConnectRPC 接口，经 tailnet 监听，按 WhoIs 或会话令牌鉴权
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/proto（接口定义）、apps/host-service/internal/remoteapi（服务端实现）
> 关联表：无
> 关联服务：packages/core/tailnet（WhoIs 与监听）、packages/core/ports（监听端口）、apps/host-service/internal/session（会话与令牌）
> 需求来源：docs/prd.md 3.0 整体架构、3.4 同账号连接、3.15 手机控制端接口预留、第 4 章安全底线

## 当前状态
HostInfoService 与 SessionService 已实现；SessionService 中依赖其他模块的能力（连接码与固定密码校验、Sunshine 配对提交、切换显示器、防窥）通过接口注入，未接入时对应调用返回 `Unimplemented`。其中连接码与固定密码校验已由 `connectcode.Manager` 接入（见 docs/modules/host-service/connect-code.md），拒绝本机确认与超时分别返回 `PermissionDenied` 与 `DeadlineExceeded`；切换显示器已接入：daemon 定位到 Sunshine 时注入 `hostinfo.Switcher` 作为会话操作器，tailnet 接口与局域网接口共用，防窥仍返回 `Unimplemented`；Sunshine 配对提交已接入：daemon 定位到 Sunshine 时（`DESKLINK_SUNSHINE_BIN` 为开发覆盖，已部署的 macOS 与已安装的 Windows 自动定位内置 Sunshine）注入自动配对提交器，`RequestSession` 返回 Sunshine 证书指纹，会话结束时关闭 Sunshine 串流；没有定位到时 `SubmitPairingPin` 仍返回 `Unimplemented`。WakeService 只有接口定义与鉴权，方法返回 `Unimplemented`，网络唤醒推迟到后续版本（decisions.md 31）。ClipboardService 与 FileService 的处理器已实现，依赖 `ClipboardRelay` 与 `FileReceiver` 接口注入：`Dependencies.Clipboard` 或 `Files` 为 nil 时对应服务仍返回 `Unimplemented`，daemon 已接线（见 clipboard-sync.md 与 file-receive.md）；`FileService.Download` 本次不做，保持 `Unimplemented`（决定 40）。接口包名 `desklink.v1`，向后兼容只加不改（决定 34）。`FileService` 已新增 `PrepareUpload` 与 `FileInfo.transfer_id`。

## 总览
```ascii
控制端 / 手机端                         被控端 desk-link
+--------------+   tailnet   +--------------------------------------------+
| ConnectRPC   | ----------> | :47980  authInterceptor                    |
| 客户端       |             |   |  WhoIs 同账号?  会话令牌有效?          |
+--------------+             |   v                                        |
                             | HostInfoService  SessionService  其余服务  |
                             +--------------------------------------------+
```

### 目录结构
```text
packages/proto/desklink/v1/
  host_info.proto  session.proto  clipboard.proto  file.proto  wake.proto  接口定义
apps/host-service/internal/
  remoteapi/       鉴权拦截器、服务实现、路由与服务循环
  session/         当前会话与会话令牌
  hostinfo/        设备信息快照、被控开关与变化通知
```

## 监听与传输
### 功能描述
host-service 启动 tailnet 节点后，在节点的 tailnet 地址上监听 TCP 47980（`ports.RemoteAPIPort`，避开 Sunshine 标准端口组），同时接受 HTTP/1.1 与 HTTP/2。tailnet 接口为明文（WireGuard 已加密）；局域网接口（`LANRemoteAPIAddress`）同一处理器改走 TLS 1.3，见 docs/modules/host-service/connect-code.md。双向流（`ClipboardService.Sync`）需要 HTTP/2，一元与服务端流两者都可以。

监听在节点启动后立即建立，不等待登录，也不随"允许被远程控制"开关起停：关闭被控后接口仍然应答，`GetHostInfo` 返回 `is_remote_control_allowed=false` 供设备列表显示"不接受远程控制"，`RequestSession` 返回 `FailedPrecondition`。PRD 3.7 要求关闭被控时不监听的是 Sunshine 转发端口，由端口转发任务负责。

未登录时的局域网监听（PRD 3.5）已接入，同一个处理器挂在局域网监听器上，此时没有 WhoIs 结果，只能走 `RequestSession` 的连接码方式。连接码直连会话的 ClipboardService 与 FileService 由控制端经证书指纹 TLS 访问该局域网接口，规则与 SessionService 一致（decisions.md 51）。

### 接口信息
| 项 | 值 |
| --- | --- |
| 端口 | TCP 47980，`ports.RemoteAPIPort` |
| 协议 | Connect 协议（也兼容 gRPC、gRPC-Web），内容类型 `application/proto` 或 `application/json` |
| 路由 | `POST /<包名>.<服务名>/<方法名>`，例如 `/desklink.v1.HostInfoService/GetHostInfo` |
| 服务入口 | `remoteapi.NewHandler(Dependencies)` 创建处理器，`remoteapi.Serve(ctx, listener, handler)` 提供服务 |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 监听失败 | 节点未启动、端口被占用 | `daemon.Run` 返回"启动接口服务失败"并停止节点，入口以退出码 1 结束 |
| 服务循环出错 | 监听器被关闭 | 记录"tailnet 接口异常退出"，不影响本地接口 |

## 鉴权
### 功能描述
每个请求先经过鉴权拦截器。拦截器对请求的远端地址调用 `VerifySameAccount`（内部为 tsnet WhoIs），并读取请求头 `x-desklink-session-token` 校验会话令牌，然后按接口登记的策略放行。没有登记策略的接口一律拒绝。

| 策略 | 含义 | 适用接口 |
| --- | --- | --- |
| 公开 | 传输层不检查，由接口自己校验凭据 | `SessionService.GetDeviceIdentity`、`CreateAuthChallenge`、`RequestSession` |
| 同账号或令牌 | WhoIs 同账号，或令牌有效 | `HostInfoService.GetHostInfo`、`WatchHostInfo` |
| 令牌 | 令牌有效，且请求里的 `session_id` 与令牌对应的会话一致 | `SubmitPairingPin`、`SwitchDisplay`、`SetPrivacyMode`、`EndSession`、`Heartbeat`、`ClipboardService.Sync`、`FileService.PrepareUpload`、`Upload`、`Download` |
| 同账号 | 只接受 WhoIs 同账号 | `WakeService.WakePeer` |

设计取舍：
1. 会话内的操作即使是同账号也要出示令牌，保证只有创建会话的那一方能操作，且手机端与连接码方式走同一条路径。
2. `HostInfoService` 允许令牌，是因为连接码用户在 `RequestSession` 之后也要读取能力；设备列表识别对端时同账号设备不需要令牌。
3. `WakePeer` 发生在建立会话之前，调用方是同账号的另一台设备，不是连接码用户。
4. 令牌是 32 字节随机数的十六进制串，只存内存，同一时刻只有一个会话，会话结束、租约到期或服务重启即失效，比较用常量时间。
5. 令牌失效时已打开的流同步结束：靠令牌放行的流式调用（`WatchHostInfo` 带令牌且非同账号、`ClipboardService.Sync`、`FileService.Upload`、`Download`）在会话经 `EndSession`、本地 `EndActiveSession`、租约到期或同设备替换而结束时，context 立即取消，流以 `Unauthenticated` 结束。租约回收发生在下一次访问时，所以拦截器每秒调用一次 `GetActive` 触发回收。同账号靠 WhoIs 放行的 `WatchHostInfo` 不受会话结束影响。流式处理器必须在阻塞读写时同时监听 ctx。

### 返回
鉴权失败的 Connect 错误码：

| 情况 | 错误码 |
| --- | --- |
| 需要令牌而没有带或令牌无效；同账号或令牌都不满足 | `Unauthenticated` |
| 需要同账号而来源不是同账号；接口没有登记策略；`session_id` 与令牌不匹配 | `PermissionDenied` |

### 业务流程
```ascii
请求到达
  |
  +-- VerifySameAccount(远端地址) --> isSameAccount (失败按 false，记录调试日志)
  +-- ValidateToken(请求头令牌) ----> session 或空
  |
  +-- 查接口策略
        +-- 未登记 ------------------------------> PermissionDenied
        +-- 公开 --------------------------------> 放行
        +-- 同账号或令牌 -- 都不满足 -------------> Unauthenticated
        +-- 令牌 ---------- 无有效令牌 -----------> Unauthenticated
        +-- 同账号 -------- 非同账号 -------------> PermissionDenied
        +-- 满足 --------------------------------> 附加调用方信息后进入处理器
```

## GetDeviceIdentity
### 功能描述
返回被控端 9 位设备 ID、凭据协议版本（挑战-响应为 2）与被控开关，控制端按设备 ID 在 tailnet 内查找对端时调用（2026-12-12 新增）。设备 ID 不是凭据，公开返回；没有接入凭据校验器时返回 `Unimplemented`。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| device_code | string | 9 位数字，首位不为 0 |
| auth_protocol_version | uint32 | 2 |
| is_remote_control_allowed | bool | 被控开关 |

## CreateAuthChallenge
### 功能描述
为一次临时验证码或固定密码校验创建一次性质询（2026-12-12 新增）。消息字段、算法、质询规则与威胁模型见 docs/modules/host-service/connect-code.md 的"挑战-响应协议"。

| 错误码 | 触发条件 | 文案 |
| --- | --- | --- |
| `FailedPrecondition` | 被控开关关闭 | 对方没有开启允许被远程控制 |
| `ResourceExhausted` | 来源被锁定、全部暂停、未使用质询超过上限 | 尝试次数过多，请 {m} 分钟后再试 / 对方已暂停验证码连接... / 对方正忙，请稍后再试 |
| `InvalidArgument` | `auth_protocol_version` 不是 2 | 双方 DeskLink 版本不兼容... |
| `Unimplemented` | 没有接入凭据校验器 | 不会在正常运行中出现 |

## RequestSession
### 功能描述
控制端申请会话。校验认证方式、被控开关与当前会话，通过后创建会话并返回会话令牌。同一时刻只允许一个会话；已有会话时，来自同一设备（`client_id` 相同且来源主机相同）的申请视为重连，直接替换旧会话，旧令牌立即失效，其他申请返回 `Aborted`。占用判断通过后、创建会话前，按 `display_id` 切换 Sunshine 的串流显示器，同一设备重连也会执行，其他设备被拒绝时不会切换。

### 接口信息
| 项 | 值 |
| --- | --- |
| 服务 | `desklink.v1.SessionService` |
| 方法 | `RequestSession`，一元调用，传输层公开 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| client_id | string | 否 | - | 控制端设备 ID，后续用于绑定配对记录 |
| client_name | string | 是 | 去掉首尾空白后非空 | 控制端名称，显示在被控端提示条与"正被 {名称} 控制" |
| auth_method | AuthMethod | 是 | SAME_ACCOUNT 或 CHALLENGE_RESPONSE；旧版 TEMPORARY_CODE、FIXED_PASSWORD 返回 `PermissionDenied`（版本不兼容） | UNSPECIFIED 返回 `InvalidArgument` |
| challenge_id | string | CHALLENGE_RESPONSE 必填 | 本来源未使用且未过期的质询 | 无论成败都被删除 |
| code_proof / password_proof | bytes | CHALLENGE_RESPONSE 至少一个 | 32 字节 | 计算方法见 connect-code.md |
| credential | string | 否 | 不再读取 | 旧版明文凭据字段，只为兼容保留编号 |
| quality_preset | QualityPreset | 否 | - | 请求的档位，被控端实现不读取该字段，只随请求发送 |
| display_id | string | 否 | - | 请求串流的显示器。非空时切换 Sunshine 到该显示器；留空且会话操作器支持切回主屏时切到主屏；没有注入会话操作器（没有配置 Sunshine）时不切换 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| session_id | string | 会话编号，会话内调用的请求体里带上 |
| session_token | string | 会话令牌，会话内调用放在请求头 `x-desklink-session-token` |
| sunshine_base_port | uint32 | Sunshine 标准基准端口 47989，控制端据此推导 tailnet 地址上的标准端口组 |
| certificate_fingerprint | string | Sunshine 证书 DER 的 SHA-256，小写十六进制且没有分隔符；没有配置 Sunshine、Sunshine 没有运行或读取证书失败时为空，不影响会话申请 |
| sunshine_actual_base_port | uint32 | 被控端 Sunshine 实际基准端口，Moonlight 收到的 HTTPS、RTSP 与 UDP 端口都由它推导，控制端在 `::1` 上监听同号端口；Sunshine 没有运行时为 0（2026-12-10 新增，见 docs/decisions.md 第 58 条） |

切换显示器会让被控端停止再启动 Sunshine，目标显示器与当前串流显示器相同时直接成功、不重启。控制端对 `RequestSession` 与 `SwitchDisplay` 的单次调用上限是 80 秒（`connection.defaultDisplaySwitchTimeout`），覆盖 Sunshine 停止 10 秒、启动 30 秒、启动失败后回滚再启动 30 秒的最坏耗时并留 10 秒余量；上限过短会让控制端先超时，而被控端随后仍完成切换，两端显示器状态不一致。

创建会话成功后、返回响应前，已接入配对提交器时调用 `RecordExistingPairings` 记录 Sunshine 里已有的待配对请求，作为该会话的基线供 `SubmitPairingPin` 区分新旧请求；查询失败只记录日志，不影响会话申请，最多多等 2 秒。

### 业务流程
```ascii
RequestSession
  |
  +-- client_name 为空 -------------------------------> InvalidArgument
  |
  +-- 按 auth_method 校验申请人
  |     +-- SAME_ACCOUNT: 来源不是同账号 -------------> PermissionDenied
  |     +-- TEMPORARY_CODE / FIXED_PASSWORD（旧版控制端） -> PermissionDenied（版本不兼容，不计输错）
  |     +-- CHALLENGE_RESPONSE
  |     |     +-- 未接入凭据校验器 -------------------> Unimplemented
  |     |     +-- 质询无效或校验值不符、旧验证码 -----> Unauthenticated
  |     |     +-- 被锁定 -----------------------------> ResourceExhausted
  |     |     +-- 凭据不正确 -------------------------> Unauthenticated
  |     |     +-- 其他错误 ---------------------------> Internal
  |     +-- UNSPECIFIED -------------------------------> InvalidArgument
  |
  +-- 被控开关关闭 -----------------------------------> FailedPrecondition
  +-- 已有会话且已超过租约 ---------------------------> 先回收旧会话，继续创建
  +-- 已有会话且是同一设备重连 ----------------------> 替换旧会话，继续创建
  +-- 已有会话且是其他设备 --------------------------> Aborted，文案含当前控制端名称
  |
  +-- 应用 display_id
  |     +-- 未注入会话操作器 --------------------------> 跳过，不切换
  |     +-- display_id 非空 -> 切换到该显示器
  |     |     +-- 显示器不存在 -------------------------> InvalidArgument
  |     |     +-- 其他失败 -----------------------------> Unavailable
  |     +-- display_id 为空，操作器支持切回主屏 -> 切到主屏
  |     |     +-- 失败 ---------------------------------> Unavailable
  |     +-- display_id 为空，操作器不支持切回主屏 -----> 跳过，不切换
  |
  +-- 创建会话，返回令牌
```

### 异常与错误码
| 错误码 | 触发条件 | 界面文案对应（PRD 3.4） |
| --- | --- | --- |
| `InvalidArgument` | client_name 为空、auth_method 未指定、display_id 指定的显示器不存在 | 内部错误，不展示 |
| `PermissionDenied` | 同账号方式但来源不是同账号 | "不属于当前账号，请改用设备 ID 和验证码连接" |
| `PermissionDenied` | 旧版控制端用明文 TEMPORARY_CODE 或 FIXED_PASSWORD | "双方 DeskLink 版本不兼容，请把本机 DeskLink 升级到最新版本后再连接" |
| `Unauthenticated` | 验证码或固定密码不正确、验证码已过期、质询已失效 | "验证码错误，还可以再试 {n} 次"等，见 connect-code.md |
| `ResourceExhausted` | 来源被锁定或验证码连接被暂停 | "尝试次数过多，请 {m} 分钟后再试" |
| `PermissionDenied` | 临时码连接时本机拒绝 | "对方拒绝了连接请求" |
| `DeadlineExceeded` | 临时码连接时本机 30 秒无响应 | "对方没有响应，请让对方点击'允许'" |
| `FailedPrecondition` | 对方关闭了允许被远程控制 | "没有开启允许被远程控制" |
| `Aborted` | 对方已有其他设备的会话，且未超过租约 | "正在被 {另一设备名} 控制" |
| `Unavailable` | 切换到 display_id 指定的显示器或主屏失败，例如 Sunshine 没有运行、重启失败、显示器无法转换为 Sunshine 的输出名 | 内部错误，不展示 |
| `Unimplemented` | 连接码或固定密码校验器未注入（daemon 已注入，仅测试装配可能出现） | 不会在正常运行中出现 |

`Aborted` 错误附带 `SessionBusyDetail`（`desklink.v1.SessionBusyDetail`）作为 connect 错误详情，字段 `active_client_name` 是占用被控端的控制端名称，控制端据此填入 `ConnectFailure.busy_client_name`，不必解析错误文案。`SessionBusyDetail` 是只增不改的新增消息，旧控制端忽略详情，仍按错误码与文案处理。

对方缺少系统权限的判断（PRD 3.4）依赖权限检测任务，接入后在被控开关检查之后增加，返回 `FailedPrecondition` 并在错误信息里写明缺少的权限；控制端也可以先读 `GetHostInfo` 的 `permissions` 判断。

## SubmitPairingPin
### 功能描述
控制端把自己生成的 4 位 PIN 与客户端名交给被控端，由被控端代为提交给本机 Sunshine（PRD 3.4 第 2 步）。配对串行化与 30 秒超时由提交器实现（见 docs/modules/host-service/pairing.md），daemon 配置了 Sunshine 二进制时用 `pairing.NewSubmitter` 注入；没有配置时保持未接入，返回 `Unimplemented`。提交器把 `session_id` 对应的基线之后新出现的待配对请求作为提交对象，不会把 PIN 提交给申请会话之前就存在的旧请求。

### 接口信息
| 项 | 值 |
| --- | --- |
| 方法 | `SubmitPairingPin`，一元调用，策略为令牌 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| session_id | string | 是 | 与令牌对应的会话一致 | 否则 `PermissionDenied` |
| pin | string | 是 | 恰好 4 个 ASCII 数字 | Sunshine 要求的格式，否则 `InvalidArgument` |
| client_name | string | 是 | 去掉首尾空白后非空 | 提交给 Sunshine 的客户端名 |

### 返回
空消息。错误码映射：

| 错误码 | 触发条件 |
| --- | --- |
| `PermissionDenied` | session_id 与令牌对应的会话不一致 |
| `InvalidArgument` | PIN 不是 4 位数字、客户端名为空，或提交器返回 `pairing.ErrInvalidPairingRequest` |
| `DeadlineExceeded` | 提交器返回 `pairing.ErrPairingTimeout`：拿到配对锁后 30 秒内没有出现待配对请求或提交没有完成 |
| `Unavailable` | 其余提交失败，包括 Sunshine 没有运行或启动失败（`pairing.ErrSunshineUnavailable`）与 Sunshine 拒绝 |
| `Unimplemented` | 没有配置 Sunshine 二进制，未接入提交器 |

## SwitchDisplay、SetPrivacyMode、EndSession 与 Heartbeat
### 功能描述
会话内操作，都要求令牌，且 `session_id` 与令牌对应的会话一致。

| 方法 | 入参 | 行为 | 错误码 |
| --- | --- | --- | --- |
| `SwitchDisplay` | session_id、display_id（非空） | 转交会话操作器切换串流显示器，被控端会重启 Sunshine，控制端调用上限 80 秒 | 空 display_id 为 `InvalidArgument`；显示器不存在 `NotFound`；其余失败 `Unavailable`；未接入 `Unimplemented` |
| `SetPrivacyMode` | session_id、is_enabled | 转交会话操作器开关防窥 | 注入的操作器（`hostinfo.Switcher`）始终返回防窥未实现（防窥推迟到后续版本，见 decisions.md 31），接口返回 `Unimplemented`，未注入操作器时同为 `Unimplemented`；接口层对操作器返回的其他错误仍映射为 `Unavailable`，当前实现不会触发 |
| `EndSession` | session_id | 结束会话，令牌立即失效，允许下一个会话 | 会话已不存在 `NotFound`（令牌已失效时在鉴权阶段为 `Unauthenticated`） |
| `Heartbeat` | session_id | 续约会话租约，返回租约秒数 | 会话已被回收时在鉴权阶段为 `Unauthenticated` |

`SwitchDisplay`、`SetPrivacyMode`、`EndSession` 的返回是空消息；`Heartbeat` 返回 `lease_seconds`。

### 会话租约与异常断开回收
控制端崩溃、断网或被强制结束时不会调用 `EndSession`，被控端用租约回收这类会话（PRD 3.11 会话结束含异常断开）：

1. 租约时间 30 秒（`session.DefaultLeaseDuration`）。创建会话与每次令牌校验通过（任何带有效令牌的调用，包括 `Heartbeat`）都会把租约重置为 30 秒。
2. 控制端在会话期间每 10 秒（租约的三分之一）调用一次 `Heartbeat`，即使画面串流正常也要发送，因为串流走 Sunshine 协议，不经过 ConnectRPC。
3. 超过 30 秒没有任何带令牌的调用，会话在下一次访问时被惰性回收：令牌失效，`RequestSession` 可以创建新会话，本地接口的 `GetLocalStatus` 不再显示会话。只读的 `GetActive` 不会续约。
4. 同一设备崩溃重启后立即重连，不必等待租约到期：`client_id` 与来源主机都相同时直接替换旧会话。`client_id` 为空或来源主机无法判断时不替换，避免另一台同账号设备冒用设备编号抢占会话。
5. 本机用户也可以经本地接口 `EndActiveSession` 主动断开当前会话，见 local-api.md。

回收清理会话记录与令牌，并触发会话结束处理：`session.Manager.SetEndHandler` 注册的函数在 `EndSession`、租约过期回收、本机 `EndActiveSession` 三种情况下于锁外各调用一次，同一设备重连替换旧会话不触发。daemon 注册的处理函数调用 Sunshine `CloseApp`（`POST /api/apps/close`）结束串流，失败只记录日志，不影响会话结束；没有配置 Sunshine 二进制时不注册处理函数。租约过期由 `Manager.RunExpiryCheck` 每 5 秒主动回收，串流不会因为没人再访问接口而一直保留。处理函数在 `CloseApp` 之前关闭 Sunshine 的会话防窥开关，移除被控端物理屏遮罩，见 docs/modules/host-service/privacy-mode.md。

## 其他服务
| 服务 | 方法 | 策略 | 当前行为 |
| --- | --- | --- | --- |
| HostInfoService | GetHostInfo、WatchHostInfo | 同账号或令牌 | 已实现，详见 host-info.md |
| ClipboardService | Sync（双向流） | 令牌 | 已实现，接入转发器后校验并转交控制端内容，未接入返回 `Unimplemented` |
| FileService | PrepareUpload、Upload（客户端流） | 令牌 | 已实现，接入接收器后预检与接收文件，未接入返回 `Unimplemented`，详见 file-receive.md |
| FileService | Download（服务端流） | 令牌 | 通过鉴权后返回 `Unimplemented`，被控端发往控制端延后（决定 40） |
| WakeService | WakePeer | 同账号 | 通过鉴权后返回 `Unimplemented`；网络唤醒推迟到后续版本（decisions.md 31），1.0 不调用 |

这些服务在接口里已经固定消息结构（剪贴板内容类型与大小上限写在 proto 注释，文件按相对路径与分块传输），后续任务只加不改，原有字段编号与语义不变，见决定 34。

### FileService 补充
| 接口 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| PrepareUpload | `session_id`、`file_count`、`total_bytes` | `transfer_id` | 控制端发送一批文件前调用，被控端校验文件数量与磁盘剩余空间 |
| Upload | 首条 `FileInfo`（含 `transfer_id`，必填），其后为分块 | `saved_path` | `transfer_id` 来自 `PrepareUpload` |
| Download | `relative_path` | 首条 `FileInfo`，其后为分块 | 不使用 `FileInfo.transfer_id` |

错误码：文件数为 0 或超过 1000、路径非法、实收字节与声明不符返回 `InvalidArgument`；剩余空间小于 `total_bytes` 返回 `ResourceExhausted`；未设置接收目录返回 `FailedPrecondition`；`transfer_id` 不存在、已过期或不属于当前会话返回 `NotFound`，见决定 35 与 36。

### FileService 处理器行为
| 方法 | 行为 |
| --- | --- |
| PrepareUpload | 先要求 `session_id` 与令牌对应的会话一致，否则 `PermissionDenied`；再转交 `FileReceiver.PrepareUpload` |
| Upload | 首条消息必须是带非空 `transfer_id` 的 `file_info`，否则 `InvalidArgument`；之后只接受分块，收到 `file_info` 返回 `InvalidArgument`；用令牌对应的会话编号调用 `FileReceiver.ReceiveFile`，一次调用只传一个文件；读取上限 `transferlimit.FileReadMaxBytes` |
| Download | 保持 `Unimplemented` |

接收器错误到 Connect 错误码的映射：

| 接收器错误 | 错误码 | 文案 |
| --- | --- | --- |
| `ErrUploadInvalid` | `InvalidArgument` | 接收器给出的原因 |
| `ErrInsufficientSpace` | `ResourceExhausted` | 含需要与可用字节 |
| `ErrReceiveDirectoryNotSet` | `FailedPrecondition` | 被控端尚未设置文件接收目录 |
| `ErrTransferNotFound` | `NotFound` | 接收器给出的原因 |
| 已是 Connect 错误（流读取失败等） | 原样返回 | 原文案 |
| 调用取消或超时 | `Canceled`、`DeadlineExceeded` | 原因 |
| 其余 | `Internal` | 接收文件失败 |

### ClipboardService 处理器行为
`Sync` 是双向流，策略为令牌，读取上限 `transferlimit.ClipboardReadMaxBytes`（16 MiB 加 64 KiB 协议余量）。处理器在独立协程里读取控制端消息，所以会话结束取消 ctx 时不会卡在阻塞读取上，流以 `Unauthenticated` 结束（见"鉴权"第 5 条）。

1. 收到的每条消息先用 `transferlimit.ValidateClipboardSize` 校验，文本超过 1 MiB、PNG 超过 16 MiB 或类型未指定的消息被丢弃并记调试日志，不断开流；超过读取上限的消息由 Connect 拒绝并结束流。
2. 合法消息经 `ClipboardRelay.ServeRemote` 的 `receive` 回调交给转发器，转发器通过 `send` 回调向控制端发送内容；处理器对 `send` 加锁，转发器可以并发调用。
3. 控制端关闭发送端时 `receive` 返回 `io.EOF`；ctx 取消时 `receive` 返回 ctx 错误，转发器应返回。转发器返回 `nil` 或 `context.Canceled` 时处理器正常结束，返回其他错误时映射为 `Internal`。
4. 转发器把内容送到本机桌面端（决定 38），本机服务侧的转发实现见 clipboard-sync.md。

## 测试
测试代码在 `apps/host-service/internal/remoteapi/*_test.go`、`session/manager_test.go`、`hostinfo/provider_test.go`、`daemon/hoststream_test.go`，用例清单见 `test_cases/host-service/unit/remote_api_test_cases.md`。压测见 `test_cases/stress/`。
