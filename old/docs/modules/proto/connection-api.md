# 控制端连接编排接口（proto / ConnectionService）
> 模块职责：定义控制端桌面界面调用本机 desk-link 服务发起连接、配对、断开与删除配对记录的 ConnectRPC 接口，并约定连接失败原因的返回方式
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/proto（接口定义）、packages/core/localapi（客户端）、apps/host-service/internal/connection（服务端实现）
> 关联表：无
> 关联服务：packages/core/tailnet（FindPeer、Dial）、packages/core/ports（回环转发）、SessionService（被控端会话与配对 PIN 提交）
> 需求来源：docs/prd.md 3.4 同账号连接、3.13 端口与网络

## 当前状态
接口定义、生成代码、带令牌的客户端 `localapi.NewConnectionClient` 与服务端实现均已完成：七个方法由 desk-link 服务的 `apps/host-service/internal/connection` 实现，桌面端经 `apps/desktop/internal/connector` 调用。接口包名 `desklink.v1`，向后兼容只加不改。

## 总览
```ascii
+--------------------+          +--------------------+          +--------------------+
| 桌面应用 Go 侧     |          | ConnectionService  |          | SessionService     |
| NewConnection-     | -------> | 与 LocalService    | -------> | 被控端             |
| Client             |          | 同端口             |          +--------------------+
+--------------------+          +--------------------+                                
```

### 目录结构
```text
packages/proto/desklink/v1/connection.proto    接口定义
packages/proto/desklink/v1/session.proto       SessionBusyDetail
packages/core/localapi/client.go               NewConnectionClient
apps/host-service/internal/connection/         服务端实现
apps/desktop/internal/connector/               桌面端调用与失败文案
```

## 鉴权方式
`ConnectionService` 只在控制端本机回环地址上提供，与 `LocalService` 挂在同一个监听端口，经同一个 `Guard`（回环、Host、Origin、Bearer 令牌四层检查，见 `local-api.md`），共用本机访问令牌。令牌缺失或错误返回 HTTP 401，客户端表现为 `Unauthenticated`。

## 接口一览
所有方法在 `desklink.v1.ConnectionService` 下，除 WatchPeerHostInfo 是服务端流外均为一元调用。`device_id` 一律是对端的 Tailscale StableNodeID，取自 `LocalService.ListPeerLinks` 的 `device_id` 或 `tailnet.PeerInfo.DeviceID`。

| 方法 | 说明 |
| --- | --- |
| ConnectDevice | 向被控端申请会话并准备本机回环转发，返回 Moonlight 应连接的本机地址，尚未配对时同时生成 PIN |
| PairDevice | 把 ConnectDevice 生成的 PIN 交给被控端，由被控端代为提交给 Sunshine |
| EndConnection | 结束与指定设备的连接并释放回环转发，幂等 |
| ForgetPairing | 删除本机保存的该设备配对记录 |
| GetPeerHostInfo | 经 tailnet 读取对端设备信息快照 |
| WatchPeerHostInfo | 服务端流，先推送对端当前设备信息，之后每次变化推送一次 |
| SwitchPeerDisplay | 要求对端切换串流显示器，需要该设备有活动连接 |

## ConnectDevice
### 功能描述
发起一次连接。服务端查找对端、向被控端申请会话、为该设备准备本机回环转发，把 Moonlight 需要的地址与配对状态一次返回。同一设备已有回环转发时复用，`is_loopback_reused` 为 true。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |
| quality_preset | QualityPreset | 否 | 取值见 `session.proto`，UNSPECIFIED 由服务端取默认档 | 画质预设 |
| peer_address | string | 否 | 非空时必须是 IP 地址，此时按连接码直连，`device_id` 取同一个 IP | 直连地址，见下文"连接码直连" |
| peer_device_code | string（字段号 8） | 否 | 去掉空格后为 9 位数字且首位不为 0，否则 `InvalidArgument` | 对方设备 ID，非空时按设备 ID 连接，`device_id` 取去掉空格后的设备 ID，见下文"设备 ID 连接"（2026-12-12 新增） |
| auth_method | AuthMethod | 否 | 不再读取 | 2026-12-12 起直连与设备 ID 连接一律走挑战-响应 |
| credential | string | 设备 ID 连接与直连时必填 | 非空 | 用户输入的临时验证码或固定密码，只在本机派生校验值，不发给被控端 |
| peer_certificate_fingerprint | string | 否 | 为空或 64 位十六进制（大小写、冒号、短横线、空白不敏感），其余返回 `InvalidArgument` | 用户确认信任的对端证书指纹；为空时沿用本机保存的同一 IP 的指纹，本机也没有时信任首次握手出示的证书（2026-12-10 起） |
| display_id | string（字段号 7） | 否 | 取自 HostInfo.displays，空串表示对端主屏 | 开始串流的显示器，对端返回显示器不存在时本方法返回 `InvalidArgument` |

### 设备 ID 连接
`peer_device_code` 非空时按设备 ID 在局域网（UDP 发现）与同一 tailnet 内查找对端地址，之后的步骤与下面的直连相同，本机记录键、`PairDevice`、`EndConnection` 与心跳都用 9 位设备 ID；证书指纹按设备 ID 保存。解析接口 `DeviceResolver`、"设备 ID 不存在"与"对方离线"的区分、挑战-响应算法见 docs/modules/host-service/connect-code.md。

- 找不到且本机没见过该设备 ID 返回 `DEVICE_NOT_FOUND`；找不到但见过、或对方局域网接口未监听返回 `PEER_OFFLINE`；对方关闭被控返回 `REMOTE_CONTROL_DISABLED`；对方没有 `CreateAuthChallenge` 或协议版本不是 2 返回 `INCOMPATIBLE_VERSION`。
- 设备 ID 连接的失败文案由本模块给出（不含设备名占位），见下文失败原因表。

### 连接码直连
`peer_address` 非空时跳过 tailnet 设备查找与探测拨号，先调用 `CreateAuthChallenge`，在本机用 `credential` 计算校验值后向 `peer_address:RemoteAPIPort` 调用 `RequestSession`，控制端不需要登录 tailnet，界面不再提供这个入口（2026-12-12 起）。`device_id` 取 IP，之后的 `PairDevice`、`EndConnection` 与心跳都以这个 IP 作为设备 ID，配对记录也按 IP 保存。

- 地址在 100.64.0.0/10 或 fd7a:115c:a1e0::/48 内时经 tailnet 拨号并使用 tailnet 回环转发，其余地址（局域网或公网）直接拨号并使用本机网络栈的回环转发。
- 非 tailnet 地址走 TLS 1.3，握手只接受指纹等于 `peer_certificate_fingerprint`（为空时取本机保存的该 IP 已核对指纹）的证书；两者都没有时先握手取得对端指纹，再用该指纹重新握手后发出凭据（首次使用信任，2026-12-10 起）；不一致时握手失败，校验值与会话令牌都不会发出，返回 `CERTIFICATE_UNVERIFIED`，详情 `peer_certificate_fingerprint` 为对端实际出示的指纹。握手成功后本机保存该指纹，下次同一 IP 自动沿用。
- `display_id` 与 `quality_preset` 与同账号连接一样生效：`display_id` 去掉首尾空白后写入 `RequestSession`，为空时被控端用主屏；被控端返回 `InvalidArgument`（显示器不存在）时原样返回 `InvalidArgument`，不附带 ConnectFailure。
- 申请会话的等待上限为 120 秒：本机确认窗口 40 秒（覆盖被控端 30 秒的本机确认）加显示器切换上限 80 秒。被控端确认通过后才会切换显示器并可能重启 Sunshine，只等 40 秒会让控制端先超时而被控端已开会话。
- 控制端未登录 tailnet 时，`client_id` 取 `desklink-` 加电脑名，`client_name` 取电脑名。
- 凭据类失败（码或密码错误、来源被锁定、被控端拒绝、确认超时）统一返回 `CREDENTIAL_REJECTED`，connect 错误码沿用被控端返回的 Unauthenticated、ResourceExhausted、PermissionDenied、DeadlineExceeded，错误信息保留被控端文案并由界面原样显示。

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| session_id | string | 被控端返回的会话 ID |
| moonlight_address | string | 形如 `[::1]:<对端 Sunshine 实际基准端口>`，Moonlight 连接这个地址（2026-12-10 起，见 docs/decisions.md 第 58 条） |
| loopback_base_port | uint32 | 本机回环监听的基准端口，等于对端 Sunshine 实际基准端口 |
| is_loopback_reused | bool | 复用了该设备已有的回环转发 |
| is_paired | bool | 本机与该设备已经配对过 |
| pairing_pin | string | 仅 `is_paired` 为 false 时有值，4 位数字，由桌面应用经 `moonlight pair --pin` 传给 Moonlight，用户不需要输入 |
| device_name | string | 对端设备显示名 |
| certificate_fingerprint | string | 被控端 Sunshine 证书 DER 的 SHA-256；被控端没有配置 Sunshine、Sunshine 没有运行或读取失败时为空 |
| can_end_by_session_id | bool | 本机核心支持按会话编号核对 EndConnection，旧核心返回默认 false |

## PairDevice
### 功能描述
把 ConnectDevice 生成的 PIN 交给被控端。桌面应用拿到 PIN 后与 `moonlight pair --pin` 并发调用，服务端经 `SessionService.SubmitPairingPin` 转交给被控端并等待配对完成，全程不需要用户输入。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空，且该设备有进行中的 ConnectDevice | 对端 StableNodeID |

### 返回
空消息，成功表示配对完成。

## EndConnection
### 功能描述
结束与指定设备的连接，结束被控端会话并释放本机回环转发。指定会话编号时，原会话已结束或已被替换均返回成功，保留该设备上的新会话。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID 或直连地址 |
| session_id | string（字段号 2） | 否 | 非空时与 ConnectDevice 返回值精确比较 | 按当前设备上的会话编号结束，保留空值的既有按设备清理行为 |

### 返回
空消息。桌面只有在原连接收到 `can_end_by_session_id=true` 时，才在明确退出重试中重新发送带编号的请求。旧核心不会收到无编号的失败重传。

## ForgetPairing
### 功能描述
删除本机保存的该设备配对记录，下次 ConnectDevice 时 `is_paired` 为 false 并重新生成 PIN。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |

### 返回
空消息。

## GetPeerHostInfo
### 功能描述
经 tailnet 读取对端设备信息快照，有活动连接时附带会话令牌。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| host_info | HostInfo | 对端设备信息，字段见 host-info.md |

对端不存在或离线返回 `Unavailable` 并附带 `PEER_OFFLINE`，对端返回的错误保留原错误码。

## WatchPeerHostInfo
### 功能描述
服务端流，先推送对端当前设备信息，之后每次对端推送更新就转发一次，调用方取消或对端流结束时结束。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |

### 返回
流中每条消息含 `host_info`（HostInfo）。错误码同 GetPeerHostInfo。

## SwitchPeerDisplay
### 功能描述
要求对端切换串流显示器，使用该设备活动连接的会话令牌。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |
| display_id | string | 是 | 非空 | 目标显示器，取自 HostInfo.displays |

### 返回
空消息。该设备没有活动连接返回 `FailedPrecondition`，对端返回的错误保留原错误码（显示器不存在为 `NotFound`）。

## 错误码与 ConnectFailure 约定
### 功能描述
业务失败以 connect 错误返回，错误详情携带 `ConnectFailure`（`desklink.v1.ConnectFailure`），界面按 `reason` 显示文案，不解析错误信息字符串。入参错误、内部错误等与业务原因无关的失败不带 `ConnectFailure`。

### ConnectFailure 字段
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| reason | ConnectFailureReason | 失败原因 |
| busy_client_name | string | 仅 reason 为 `CONNECT_FAILURE_REASON_PEER_BUSY` 时有值，来自被控端 `SessionBusyDetail.active_client_name` |

### ConnectFailureReason 取值
界面文案以 `apps/desktop/internal/connector/failure.go` 的 `BuildFailureMessage` 为准，`{设备名}` 取 `device_name`，未拿到时用 `device_id`。

| 取值 | 含义 | 建议的 connect 错误码 | 界面文案 |
| --- | --- | --- | --- |
| `CONNECT_FAILURE_REASON_UNSPECIFIED` | 未指定，不应出现在失败详情里 | - | - |
| `CONNECT_FAILURE_REASON_PEER_OFFLINE` | 对端设备不在线：设备不在对端列表、标记离线、没有可用地址或探测拨号不通，都按不在线返回 | `Unavailable` | {设备名} 已离线 |
| `CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED` | 被控端没有开启允许被远程控制 | `FailedPrecondition` | {设备名} 没有开启'允许被远程控制' |
| `CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH` | 不属于同一个 Tailscale 账号 | `PermissionDenied` | {设备名} 不属于当前账号，请改用设备 ID 和验证码连接 |
| `CONNECT_FAILURE_REASON_PEER_BUSY` | 被控端已有其他控制端在使用 | `Aborted` | {设备名} 正在被 {busy_client_name} 控制；`busy_client_name` 为空时为 {设备名} 正在被其他设备控制 |
| `CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING` | 被控端缺少串流所需的系统权限；目前没有远端错误来源，本模块不产生 | `FailedPrecondition` | {设备名} 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权 |
| `CONNECT_FAILURE_REASON_PAIRING_TIMEOUT` | 配对 PIN 在时限内没有完成配对 | `DeadlineExceeded` | 自动配对超时，请重试；多次失败可导出诊断信息 |
| `CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED` | 连接码直连时凭据未通过、来源被锁定、被控端拒绝或确认超时 | `Unauthenticated`、`ResourceExhausted`、`PermissionDenied`、`DeadlineExceeded` | 原样显示被控端文案，没有文案时为"连接码或密码未通过校验，请确认后重试" |
| `CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED` | 连接码直连时对端证书指纹没有核对过，或与已核对的指纹不一致，凭据没有发出 | `FailedPrecondition` | 界面显示对端指纹并要求与被控端首页核对，一致后带着指纹重新连接 |
| `CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND` | 设备 ID 连接时局域网与 tailnet 内都找不到且本机没见过，或对方返回的设备 ID 与输入不同 | `NotFound` | 设备 ID {ID} 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网 |
| `CONNECT_FAILURE_REASON_INCOMPATIBLE_VERSION` | 对方 DeskLink 不支持挑战-响应 | `FailedPrecondition` | 对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接 |

### 其他错误码
| 错误码 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `InvalidArgument` | device_id 为空，或直连时 peer_address 不是 IP、peer_device_code 不是 9 位数字、credential 为空 | 内部错误，不展示 |
| `Unauthenticated` | 本机访问令牌缺失或错误 | 重新读取发现文件 |
| `Unavailable` | 没有 ConnectFailure 详情时表示 tailnet 节点未启动或本机状态读取失败，带 `PEER_OFFLINE` 详情时表示对端不在线 | 无详情时界面显示服务启动中并重试，有详情时按文案表显示 |

### 被控端忙的传递路径
```ascii
被控端 RequestSession                控制端 ConnectDevice
  Aborted + SessionBusyDetail  --->    解析详情
  (active_client_name)                 返回 Aborted + ConnectFailure
                                       (PEER_BUSY, busy_client_name)
```

## 测试
客户端测试在 `packages/core/localapi/localapi_test.go`，用例清单见 `test_cases/core/unit/localapi_test_cases.md`（LP-022 至 LP-024）。
服务端行为测试在 `apps/host-service/internal/connection`，用例清单见 `test_cases/host-service/unit/connection_test_cases.md`。
桌面端调用与失败文案测试在 `apps/desktop/internal/connector`，用例清单见 `test_cases/desktop/unit/moonlight_test_cases.md`。
本文档与实现一致性的回归测试为 `apps/host-service/internal/connection/connection_api_doc_test.go`，用例清单见 `test_cases/host-service/regression/connection_api_doc_test_cases.md`。
