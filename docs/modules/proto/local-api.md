# 桌面界面与本机服务的本地接口（proto / LocalService）
> 模块职责：定义并实现桌面界面调用本机 desk-link 服务的 ConnectRPC 接口，只在本机回环地址监听，用访问令牌鉴权
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/proto（接口定义）、packages/core/localapi（令牌、发现文件、请求校验、客户端）、apps/host-service/internal/localservice（服务端实现）
> 关联表：无
> 关联服务：桌面应用通过 `localapi.NewClient` 调用；host-service 调用 tailnet 节点与被控开关
> 需求来源：docs/prd.md 3.0 整体架构（界面 -> desk-link 服务）、3.3 账号与设备列表、3.7 允许被远程控制

## 当前状态
接口、服务端、客户端与鉴权已实现。桌面应用已经由 `apps/desktop/internal/deskservice` 接入客户端：DeskService 读取发现文件、调用 `localapi.NewClient` 与 `localapi.NewConnectionClient`，界面经 Wails 绑定使用，见 `docs/modules/desktop/desk-service.md`。

## 总览
```ascii
桌面应用 Go 侧                              desk-link 服务
+----------------+  127.0.0.1:随机端口   +-------------------------------+
| localapi.      | ------------------->  | Guard: 回环 + Host + Origin   |
| NewClient      |  Authorization:       |        + Bearer 令牌          |
+----------------+  Bearer <令牌>        |   |                           |
        ^                                |   v                           |
        |  读取                          | LocalService                  |
+----------------+  启动时写入           +-------------------------------+
| local-api.json | <---------------------+
+----------------+
```

### 目录结构
```text
packages/proto/desklink/v1/local.proto           接口定义
packages/core/localapi/discovery.go               令牌生成、发现文件读写删除
packages/core/localapi/guard.go                   请求校验中间件
packages/core/localapi/client.go                  带令牌的 LocalService 与 ConnectionService 客户端
apps/host-service/internal/localservice/          服务端实现
apps/host-service/internal/daemon/apiservers.go   监听、写发现文件与启停
```

## 鉴权方式
### 功能描述
本地接口不走 tailnet，也不使用 WhoIs，鉴权由四层检查组成，任一层不通过请求都不会到达处理器：

| 顺序 | 检查 | 防御对象 | 失败响应 |
| --- | --- | --- | --- |
| 1 | 连接的远端地址必须是回环地址 | 局域网或 tailnet 上的其他主机（即使监听地址被误改） | 403 |
| 2 | 请求头 Host 的主机名必须是 127.0.0.1、localhost 或 ::1 | DNS 重绑定：恶意网页把域名解析到 127.0.0.1 | 403 |
| 3 | 请求不能带 Origin 头 | 浏览器发起的跨域请求，原生客户端不会发送 Origin | 403 |
| 4 | `Authorization: Bearer <令牌>`，常量时间比较 | 本机上没有读取令牌权限的其他进程与网页 | 401 |

令牌与地址的传递：
1. 服务启动时生成 32 字节随机令牌（十六进制 64 字符），监听 `127.0.0.1:0` 取得系统分配的端口。
2. 把 `{"address":"127.0.0.1:<端口>","token":"<令牌>"}` 原子写入数据目录下的 `local-api.json`，文件权限默认 0600（macOS 系统数据目录为属组 admin 的 0640，见取舍第 3 条）；每次服务启动重新生成，服务退出时删除文件。
3. 桌面应用启动时读取该文件，创建客户端；服务重启后令牌变化，客户端收到 `Unauthenticated` 时重新读取文件。

### 取舍与已知边界
1. 不用 Unix 域套接字与命名管道：Windows 命名管道需要额外依赖与 ACL 处理，回环加令牌在两个系统上行为一致。
2. 浏览器前端不直接访问本地接口：Wails 前端发出的请求带 Origin，会被第 3 层拒绝；前端的数据经桌面应用 Go 侧调用 `localapi.Client` 后转交，令牌不暴露给网页脚本。
3. 令牌文件的读取权限决定谁能控制本机服务。服务以系统账户运行，桌面应用（普通用户）需要读取它。每次启动写文件都会新建文件再替换，之前设置的属组与权限不会保留，所以不能依赖安装器事后修改，改由服务自己在每次写入时设置：macOS 系统数据目录下属组设为 `admin`、权限 0640（`daemon.getLocalAPIAccess`，经 `Options.LocalAPIAccess` 传给 `localapi.WriteDiscoveryWithAccess`），在替换前完成，不存在权限错误的窗口；设置失败（例如属组不存在）时服务启动失败，不留下发现文件。覆盖了 `DESKLINK_DATA_DIR` 的开发环境保持 0600 只有所有者可读。Windows 不使用 Unix 权限位，新建文件继承目录 ACL，由安装器给"Users"组授予 `ProgramData\DeskLink` 目录的读取权限（PRD 3.1，属于安装器任务）。
4. 同一台电脑上已能读取令牌文件的用户，本来就能管理该服务，所以不再做更细的区分。

### 异常与错误码
| HTTP 状态 | 触发条件 | 客户端表现 |
| --- | --- | --- |
| 401 | 缺少、格式错误或错误的令牌 | Connect 错误码 `Unauthenticated`，客户端重新读取发现文件 |
| 403 | 来源非回环、Host 不在允许范围、带 Origin | Connect 错误码 `PermissionDenied` |

## 接口一览
所有方法在 `desklink.v1.LocalService` 下，入参为空消息的方法不再列字段。

| 方法 | 类型 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- | --- |
| GetLocalStatus | 一元 | 无 | `node`（NodeStatus）、`is_remote_control_allowed`、`has_active_session`、`active_client_name`、`is_privacy_mode_enabled` | 本机节点状态、被控开关、当前会话与防窥设置 |
| WatchNodeState | 服务端流 | 无 | state、auth_url、is_login_finished、error_message | 先推送当前状态，之后状态或登录链接变化时推送；流在调用方取消或节点事件流结束时关闭 |
| Login | 一元 | 无 | 空 | 发起 Tailscale 登录，登录链接经 WatchNodeState 的 auth_url 返回，界面用系统浏览器打开 |
| Logout | 一元 | 无 | 空 | 退出登录并清除凭据 |
| SetRemoteControlAllowed | 一元 | is_allowed | 空 | 设置允许被远程控制，立即反映到 `HostInfoService` 与 `RequestSession`，并通过 `WatchHostInfo` 推送 |
| SetPrivacyModeEnabled | 一元 | is_enabled | 空 | 设置被控时本机屏幕是否显示遮罩，保存在 `remote-control.json`，下一次会话生效；未接入设置返回 `Unimplemented`，保存失败返回 `Internal`，见 docs/modules/host-service/privacy-mode.md |
| EndActiveSession | 一元 | 无 | 空 | 本机用户断开当前会话，令牌立即失效，允许下一个会话，断开原因记为被控端本地断开；成功后刷新临时连接码并经 `WatchConnectRequests` 推送 `is_state_changed`；没有会话时返回 `NotFound` 且不刷新 |
| ListPeerLinks | 一元 | 无 | peer_links：name、dns_name、kind、region_name、latency_ms | 对端链路类型与最近延迟，取自链路监视器的最近快照，每 5 秒刷新 |

| GetConnectCodeInfo | 一元 | 无 | temporary_code、device_code、verification_mode、has_fixed_password、is_confirm_required、is_suspended、lan_ips、certificate_fingerprint、is_lan_connect_allowed | 连接码页面与设置读取状态，lan_ips 不含回环、链路本地、100.64.0.0/10 与 fd7a:115c:a1e0::/48 地址，按私网 IPv4（192.168、10、172.16）、其他 IPv4、ULA、其他 IPv6 排序，界面只取第一个；certificate_fingerprint 是局域网接口 TLS 证书的 SHA-256，大写十六进制，供控制端核对，局域网接口没有创建时为空；is_lan_connect_allowed 是否允许局域网连接码连接，默认 true；temporary_code 是 8 位临时验证码（2026-12-12 起，原 6 位数字连接码作废），device_code 是 9 位设备 ID，verification_mode 是验证方式（见 connect-code.md） |
| RefreshConnectCode | 一元 | 无 | temporary_code | 手动刷新临时验证码 |
| SetVerificationMode | 一元 | mode | 空 | 设置验证方式；没有固定密码时设为仅固定密码或均可返回 `FailedPrecondition`，UNSPECIFIED 返回 `InvalidArgument`，保存失败返回 `Internal`（2026-12-12 新增） |
| SetFixedPassword | 一元 | password | 空 | 设置或修改固定密码，不满足 8 到 64 位且含字母与数字时返回 `InvalidArgument` |
| ClearFixedPassword | 一元 | 无 | 空 | 清除固定密码 |
| SetConnectConfirmRequired | 一元 | is_required | 空 | 设置临时验证码连接是否需要本机确认 |
| ResumeConnectCode | 一元 | 无 | 空 | 设备主人手动恢复被全局暂停的连接码连接，并清空输错记录 |
| WatchConnectRequests | 服务端流 | 无 | request_id、source_host、expires_at_unix_ms、is_resolved、is_state_changed | 先推送等待中的确认请求，之后推送新请求与结束事件；临时码更换、全局暂停与恢复时推送 is_state_changed 为 true 的事件，界面据此重读状态；流在调用方取消时关闭 |
| VerifyConnectRequest | 一元，只读 | request_id | is_pending | 在主机连接码管理器内核验指定请求仍是当前请求、未答复且未过期。空编号返回 `InvalidArgument`，未知或已结束返回 `false`。只经本机认证接口，供答复失败后的重试核验 |
| RespondConnectRequest | 一元 | request_id、is_allowed | 空 | 提交本机用户的允许或拒绝，请求不存在、已答复或已过期时返回 `NotFound` |
| ListConnectionRecords | 一元 | direction、result、limit | records（ConnectionRecord 列表） | 按开始时间倒序返回连接记录，direction 与 result 为 UNSPECIFIED 表示不筛选，limit 为 0 表示全部；未接入记录存储返回 `Unimplemented` |
| ClearConnectionRecords | 一元 | 无 | 空 | 清空全部连接记录，不提供单条删除；保存失败返回 `Internal` |
| SetLANConnectAllowed | 一元 | is_allowed | 空 | 设置是否允许局域网连接码连接，持久化在 `connect-code.json`，保存后立即重新判定局域网接口与局域网转发；未接入连接码管理器返回 `Unimplemented` |
| WatchActiveSession | 服务端流 | 无 | has_active_session、client_name、session_id | 订阅时先推送当前状态，之后会话开始、结束、替换时各推送一次；订阅方读取过慢时丢弃旧状态，最后一条总是最新状态；流在调用方取消时关闭 |
| ExportDiagnostics | 一元 | 无 | archive、suggested_file_name | 导出诊断信息压缩包，服务端没有注入导出器时返回 `Unimplemented`，导出失败返回 `Internal` |

连接码接口的业务规则见 `docs/modules/host-service/connect-code.md`，未接入连接码管理器时这些方法返回 `Unimplemented`。

NodeStatus 字段：state（NodeState）、auth_url、hostname、dns_name、tailscale_ips、account_login_name、tailnet_name、device_id（本机 Tailscale StableNodeID），未登录时只有 state 与 auth_url 有值。
ListPeerLinks 的 PeerLink 字段新增 device_id（对端 StableNodeID），与 `ConnectionService` 的 `device_id` 对应，界面用它发起连接。两个字段均为只增不改的新增字段，旧客户端读到空字符串。LinkKind 取值 DIRECT、RELAY、PEER_RELAY、OFFLINE，UNSPECIFIED 表示暂时无法判断。

### 异常与错误码
| 错误码 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `Unavailable` | tailnet 节点未启动 | 界面显示服务启动中并重试 |
| `NotFound` | `EndActiveSession` 时没有进行中的会话（含已因租约到期回收） | 界面刷新状态，不报错 |
| `InvalidArgument` | `SetFixedPassword` 的密码不满足格式 | 界面在密码框下显示原因 |
| `Internal` | 节点操作失败（控制服务器不可达、状态存储异常），或被控开关文件写入失败 | 界面显示"无法连接 Tailscale 服务器"或"设置保存失败" |

`SetRemoteControlAllowed` 先把开关写入数据目录下的 `remote-control.json`（原子替换，权限 0600），写入成功后才更新内存并推送 `WatchHostInfo`；写入失败返回 `Internal`，开关保持原值。服务重启后读取该文件恢复开关，文件不存在时默认开启，内容损坏时服务启动失败并提示删除或修复该文件，不静默恢复为开启。

关闭时由被控端串流落实：保存后 1 秒内结束当前会话（断开原因 REMOTE_CONTROL_DISABLED）并停止 Sunshine 实例，重新开启时启动 Sunshine 并恢复转发，见 `docs/modules/host-service/records.md` 与 docs/decisions.md 第 52 条。

## macOS Sunshine 权限

以下方法位于同一套已有 `LocalService` 回环令牌校验中。tailnet 和局域网接口没有对应方法，客户端不提交进程路径、UID、任意 URL 或 Sunshine 认证材料。

| 方法 | 请求字段 | 响应字段 | 行为 |
| --- | --- | --- | --- |
| `GetSunshinePermissionStatus` | 空 | 实例状态、录屏及键鼠项、`is_host_ready`、`is_restart_required`、已检查的 Sunshine 签名身份 | 返回当前检查结果，不启动进程或请求授权 |
| `UpdateSunshinePermissionCheck` | 操作枚举 `START`、`CANCEL`、`RESTART` | 当前检查状态及检查有效期 | 开始、结束短时检查，或在确需重启时重启已核验的实例；并发开始共用同一次检查，取消重复请求安全 |
| `RequestSunshinePermission` | 权限枚举 `SCREEN_RECORDING` 或 `INPUT` | `is_requested` | 只对当前必需、可验证且可申请的未授权项发起操作，随后重新读取真实状态 |

每项记录原始状态 `granted`、`denied`、`not_determined`、`on_use` 或 `unknown`，以及 `is_required`、`is_requestable`、`is_verifiable`。无 GUI 会话、未部署、开关关闭、检查期限届满、旧版接口未提供、依赖不可达与状态无法解析分别返回明确状态。无效枚举或不支持的动作返回 `InvalidArgument`，其他平台返回 `Unimplemented`，已退出、未验证实例或不满足动作条件时返回 `FailedPrecondition`，实际临时通信失败返回 `Unavailable`。缺少旧接口时不回退到 DeskLink 的权限。

后端只使用已核验实例的 127.0.0.1 管理 HTTPS，复用原有 Basic 认证和固定证书校验。GET `/api/permissions` 要求返回 `permissions` 数组。POST `/api/permissions/request` 发送 `application/json` 与固定的 `{"id":"screen_recording"}` 或 `{"id":"input"}`；该维护版允许不携带浏览器 Origin/Referer 的认证原生客户端，原浏览器 CSRF 策略保留。仅接受 JSON 布尔值 `status:true` 作为已发起，绝不据此修改授权状态。未知值、HTTP 404、权限拒绝、TLS 或身份校验失败都追踪为实际错误。

验证覆盖真实本地鉴权、两项独立状态及拒绝、请求后复查、进程代次变化、失效实例和非 macOS 兼容。新接口及写操作用隔离的本地服务起监听执行压测，注入固定权限与进程假实现，避免重复调起系统授权。k6 验证认证合法/拒绝、GET 与写操作的预期结果、通过率和有界响应时间，命令与输出归档到 `test_cases/stress/`。

## 连接记录与会话订阅
### 枚举
| 枚举 | 取值 |
| --- | --- |
| ConnectionDirection | UNSPECIFIED（筛选时表示不限）、CONTROL（我控制别人）、CONTROLLED（别人控制我） |
| ConnectionMethod | UNSPECIFIED、SAME_ACCOUNT（同账号）、TEMPORARY_CODE（临时码）、FIXED_PASSWORD（固定密码） |
| ConnectionLink | UNSPECIFIED、DIRECT（直连）、RELAY（中继，带区域名）、LAN（局域网） |
| ConnectionResult | UNSPECIFIED（筛选时表示不限）、SUCCESS、WRONG_PASSWORD（密码错误）、REJECTED（被拒绝）、TIMEOUT（超时）、PEER_UNAVAILABLE（对方不可用）、LOCKED（被锁定） |
| ConnectionEndReason | UNSPECIFIED（进行中或失败）、CONTROLLER_ENDED（控制端断开）、HOST_LOCAL_ENDED（被控端本地断开）、NETWORK_LOST（网络中断）、REMOTE_CONTROL_DISABLED（关闭被控） |

### ConnectionRecord
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| record_id | string | 记录编号 |
| started_at_unix_ms | int64 | 开始时间，Unix 毫秒 |
| direction | ConnectionDirection | 方向 |
| peer_name | string | 对端设备名，没有设备名时为 IP |
| method | ConnectionMethod | 认证方式 |
| link | ConnectionLink | 链路 |
| region_name | string | 中继区域名，非中继为空 |
| duration_ms | int64 | 会话持续时间，失败与进行中为 0 |
| is_in_progress | bool | 会话是否仍在进行 |
| result | ConnectionResult | 结果 |
| end_reason | ConnectionEndReason | 断开原因，进行中与失败为 UNSPECIFIED |

记录里没有连接码、密码、令牌、密钥。存储格式、保留策略与映射规则见 `docs/modules/host-service/records.md`。以上枚举与消息、五个新增方法、`is_lan_connect_allowed` 字段均为只增不改，旧客户端读到零值。

## 发现文件与客户端
### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/localapi` |
| 文件名 | `localapi.DiscoveryFileName`，即 `local-api.json`，位于数据目录 |
| 读取 | `func ReadDiscovery(path string) (Discovery, error)`，缺少地址或令牌返回 `ErrInvalidDiscovery` |
| 写入 | `func WriteDiscovery(path string, discovery Discovery) error`，原子替换，权限 0600 |
| 带权限写入 | `func WriteDiscoveryWithAccess(path string, discovery Discovery, access DiscoveryAccess) error`，替换前设置 `access.Mode` 与属组 `access.GroupName`，每次写入都重新设置 |
| 删除 | `func RemoveDiscovery(path string) error`，文件不存在不报错 |
| 令牌 | `func GenerateToken() (string, error)` |
| 校验 | `func NewGuard(token string, next http.Handler) http.Handler` |
| 客户端 | `func NewClient(httpClient *http.Client, discovery Discovery) desklinkv1connect.LocalServiceClient`，自动携带令牌 |
| 连接客户端 | `func NewConnectionClient(httpClient *http.Client, discovery Discovery) desklinkv1connect.ConnectionServiceClient`，自动携带令牌，与 LocalService 共用同一个监听端口与令牌，接口见 `connection-api.md` |

## 测试
测试代码在 `packages/core/localapi/localapi_test.go`、`apps/host-service/internal/localservice/connect_code_test.go`、`apps/host-service/internal/localservice/service_test.go`、`apps/host-service/internal/localservice/records_test.go`、`apps/host-service/internal/localservice/diagnostics_test.go`、`apps/host-service/internal/daemon/apiservers_test.go`，用例清单见 `test_cases/core/unit/localapi_test_cases.md` 与 `test_cases/host-service/unit/local_api_test_cases.md`。

## 安装态运行生命周期

本机启停由 `desklink.v1.RuntimeLifecycleService` 提供。服务复用 `127.0.0.1`、发现文件和 `localapi.NewGuard` 的回环、Host、Origin 与 Bearer 校验，由桌面 Go 原生客户端调用。`apps/desktop/internal/localproxy/proxy.go` 只放行 `/desklink.v1.LocalService/` 前缀并替渲染页面加令牌。生命周期接口使用独立服务名，使 `/api/local` 保持现有白名单，Windows WebView 与 macOS WebView 无法借代理调用这组接口。tailnet 与 LAN 的 mux 仅注册对端业务服务。原生激活 socket/pipe 只唤醒进程，所有启停命令经认证的 HTTP 接口提交。

| 方法 | 请求字段 | 响应与行为 |
| --- | --- | --- |
| `GetRuntimeStatus` | 空 | `instance_id`、`state`、当前操作摘要。实例编号由 core 启动时随机生成并持有。状态取 `waiting-for-auth`、`waiting-for-stop-retry`、`starting`、`running`、`stopping`、`stop-failed`、`failed`。等待停止重试时可读取原操作的实例、请求、操作编号及完成摘要。查询不延长认证期限、不改变状态。 |
| `StartRuntime` | `instance_id` | 只接受当前实例。认证成功且持久化 `active` 后受理并返回操作编号。`starting` 或 `running` 的重复请求返回同一次启动或已运行状态。`waiting-for-stop-retry`、`stopping` 或 `stop-failed` 返回 `FailedPrecondition`。 |
| `StopRuntime` | `instance_id`、`request_id`，显式重试时另带 `retry_of_instance_id`、`retry_of_operation_id`，或待机重试标记 `require_idle_stop` | 先持久化 `stopped`，再返回 `operation_id` 和受理状态，返回后异步停止。普通请求的重传不产生新的操作。相同请求编号的重传返回当前操作，已经有停止操作时拒绝另一个请求编号。失败后只有匹配最新未成功操作的显式重试可创建下一次尝试，重放旧重试请求不能重新执行。 |

`instance_id`、`operation_id` 使用固定长度的不透明随机编号。桌面 Go 为一次停止尝试生成 `request_id`，重复提交复用原值。仅接受约定长度与格式的编号，实例不匹配、操作不属于当前实例或重试条件不满足返回 `FailedPrecondition`，格式无效返回 `InvalidArgument`，运行意图未能持久化返回 `Internal`。响应中的受理状态表示已登记任务。桌面等待最终结果前保存所接收的实例、请求及操作编号。输入字段均用于识别任务，无路径、UID、PID、服务名或任意命令。

桌面生命周期客户端读取安装态的可信发现文件，发送令牌前核实地址为 `127.0.0.1` 和有效端口，禁止跟随重定向。重新读取发现文件可恢复认证查询。普通停止重传保持原 `instance_id`。仅显式重试使用一个新的 `request_id`，`instance_id` 为受理本次停止的 core，`retry_of_instance_id` 和 `retry_of_operation_id` 指向上一尝试。

跨实例重试只在 `waiting-for-stop-retry` 受理。core 验证同次系统运行仍为 `stopped`，且受保护的运行意图中的上一停止操作与两个重试字段一致。已有对应的结果文件时，仅接受失败、超时或未确认的结果。结果缺失时使用已持久化的受理身份。原退出流程的桌面须以保存的旧实例与请求编号核对身份。重新打开的桌面仅在用户确认后提交认证状态所报告的待清理操作。旧成功、过时的关联、跨系统启动会话重放或已恢复业务均返回 `FailedPrecondition`。受理时持久化本次身份及上一操作关联，保留 `stopped`。新操作完成后替换固定结果文件，运行意图始终指向最近一次受理。

待机重试标记只允许在 `waiting-for-auth` 核对同次系统启动的 `stopped` 及对应的完整成功结果。该标记与旧失败关联字段互斥。旧成功仅证明允许重新停止。新实例实际核验残留采集及监听，生成自己的停止操作与结果。跨启动代次、未知记录或已恢复业务时拒绝。

未认证唤醒后的阶段只注册这组生命周期接口。在通过 `StartRuntime` 或可信系统启动策略进入业务后，再注册全部已有本地接口。控制监听从认证延续到启动与停止阶段。初始限制为 10 秒认证等待、最多 8 个并行短连接、请求体最多 4 KiB、读头 1 秒、请求读写各 2 秒，均受阶段总期限限制。请求处理后关闭连接，尽快释放其他控制请求的配额。提前关闭或超时释放句柄。限制作用于认证入口，不给原有文件、剪贴板或确认流增加读写期限。这个入口和认证等待日志不记录令牌、请求头或请求原文。

### 停止结果文件

`<DataDir>/runtime-stop-result.json` 由 core 写入受保护的固定目录，同目录原子替换，授权读范围与现有发现文件一致（macOS root:admin 0640，Windows SYSTEM/Administrators 写、既有 Users 读）。状态、清理结果和读取权限独立于核心运行意图文件。客户端应拒读解析失败、错误所有者或归属、符号链接/重解析点、超限或实例不匹配的文件。路径与安全属性由安装配置确定。 macOS 读取前核验固定目录及其父级为 root 所有且不可由非所有者写入。结果和发现文件允许 root 与 admin 组只读共享，接受更严格的私有读取模式。运行意图只允许 root 读取和写入。

记录包含格式版本、`instance_id`、`request_id`、`operation_id`、开始与结束时间、固定阶段名与结果、允许公开的错误摘要、已核验自有 PID/启动代次或服务状态。重试结果同时记录 `retry_of_instance_id` 和 `retry_of_operation_id`。结果区分 `succeeded`、`failed`、`timed-out`、`unverified`。退出应答丢失时，桌面用当次实例与请求编号匹配同一条结果，取得操作编号后也核对该编号。已有成功文件、旧进程记录、单纯缺少发现文件或 `exit 0` 均无法单独确认本次完成。桌面只在收到匹配的最终结果并被动核对相关实例及系统状态后报告已停止。 Windows 受限用户在服务仍退出时可能无法读取 LocalSystem 的进程创建时间。SCM 停止状态、已匹配的结果和 PID 代次核验仍须通过，短暂的权限拒绝在现有期限内重新查询。结果文件不携带 Bearer token、连接码、密码、PIN、完整命令行或证书材料。

验证应包含错误或缺失令牌、Origin/Host/回环拒绝、WebView 代理直接请求这组路由的拒绝且请求未到 core、tailnet/LAN 无挂载、Bootstrap 认证前访问业务失败及只读请求不能续期。另覆盖重复受理、错误实例、丢失应答、相同请求编号重放、旧结果拒绝、失败重试与 API 停止后可信读回。接口生成与并发阈值压测属于实现交付验证。
