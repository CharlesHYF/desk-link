# 控制端连接服务（connection）
> 模块职责：控制端本机的 ConnectionService 服务端实现，向被控端申请会话、开启回环转发、生成并转交配对 PIN、维护心跳与结束清理
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无，设备记录保存在本机 JSON 文件
> 关联服务：实现 `desklinkv1connect.ConnectionServiceHandler`（接口见 docs/modules/proto/connection-api.md），调用被控端 `SessionService`（见 docs/modules/proto/remote-api.md），回环转发见 docs/modules/core/ports.md，daemon 注册见本文 daemon 接入一节
> 需求来源：docs/prd.md 3.4 同账号连接与自动配对、3.13 回环端口变化不重新配对

## 总览
```ascii
+----------+  ConnectRPC  +-----------+  SessionService  +----------+
| 桌面应用 | -----------> |  Service  | ---------------> | 被控端   |
+----------+              +-----------+   (经 tailnet)   +----------+
                            |   |   |
          FindPeer / Dial   |   |   |  Open / Close
         +------------------+   |   +------------------+
         v                      | 读写                 v
   +-----------+                v               +-----------+
   | tailnet   |          +-----------+          | 回环转发  |
   | 节点      |          | 设备记录  |          | 管理器    |
   +-----------+          | JSON 文件 |          +-----------+
                          +-----------+
```

- 只有控制端的 desk-link 服务持有 tsnet 节点，所以连接编排放在这里，桌面应用只经本机 ConnectRPC 调用。
- 同一设备同一时刻只保留一个连接；重复连接先按 EndConnection 清理旧连接再重建。
- 同一设备的 ConnectDevice 与 EndConnection 由设备级锁串行，不同设备互不阻塞；PairDevice 不持有设备锁，所以等待配对期间仍可 EndConnection。

## 依赖注入
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/connection` |
| 构造 | `func NewService(options Options) (*Service, error)`，`Peers` 或 `Loopback` 为空返回 `ErrInvalidOptions` |
| 关闭 | `func (service *Service) Close(ctx context.Context)`，结束全部连接并拒绝后续 ConnectDevice，daemon 退出时调用 |
| 对端目录 | `PeerDirectory`：`FindPeer`、`GetStatus`、`Dial`，`*tailnet.Node` 已满足 |
| 回环转发 | `LoopbackForwarder`：`Open(deviceID, remoteAddress, previousBase)`、`Close(deviceID)`，`*ports.LoopbackManager` 已满足 |

`Options`：

| 字段 | 默认 | 说明 |
| --- | --- | --- |
| Peers | 必填 | 对端目录 |
| Loopback | 必填 | 回环转发 |
| StatePath | 空 | 设备记录 JSON 文件路径，为空时只在内存中保存 |
| Resolver | 同一 tailnet 加局域网的组合解析器 | `DeviceResolver.ResolveDevice(ctx, deviceCode)`：按 9 位设备 ID 查找被控端地址，先查同一 tailnet 在线对端（逐个调用 `GetDeviceIdentity`，需要 `Peers` 实现 `ListPeers`），再经 UDP 47980 局域网广播查找；不做跨账号解析，跨账号以后新增实现即可，见 docs/modules/host-service/connect-code.md |
| NewSessionClient | tailnet 地址经 `Peers.Dial` 访问 `http://<peer>:ports.RemoteAPIPort`，其余地址访问 `https://<peer>:ports.RemoteAPIPort` 且只信任指纹等于入参 `fingerprint` 的证书 | 按对端地址与用户核对过的证书指纹创建 SessionService 客户端，测试用于指向假被控端 |
| NewHostInfoClient | 经 `Peers.Dial` 访问 `http://<peer>:ports.RemoteAPIPort`，只走 tailnet，与 SessionService 的 tailnet 客户端共用同一个传输 | 按对端 tailnet 地址创建 HostInfoService 客户端 |
| PairingTimeout | 70 秒 | PairDevice 等待上限：被控端排队最长 30 秒、30 秒配对锁，再留 10 秒余量 |
| Logger | 丢弃日志 | 日志输出 |
| Recorder | nil | 连接记录写入，`records.Store` 满足，为 nil 时不记录，见 `docs/modules/host-service/records.md` |
| Links | nil | 对端链路快照，`tailnet.LinkMonitor` 满足，用于判定连接记录的链路，为 nil 时经 tailnet 的记录链路为未知 |

远端调用的单次超时分两档，均不对外暴露为选项：

| 调用 | 超时 | 理由 |
| --- | --- | --- |
| 申请会话 `RequestSession`、切换显示器 `SwitchDisplay` | 80 秒 | 两者都可能让被控端重启 Sunshine（`display_id` 为空时同样切回主屏）：停止 10 秒加一次正常启动（实测编码器探测约 35 秒），再留余量；启动上限为 90 秒，启动失败后回滚再启动的最坏耗时超过 80 秒，此时控制端先报超时，被控端的重启与请求 ctx 解耦继续完成；10 秒会在被控端完成切换前先超时，两端显示器状态不一致 |
| 拨号探测、心跳、结束会话、读取设备信息 | 10 秒 | 不触发 Sunshine 重启 |
| 连接码直连申请会话 | 120 秒 | 本机确认窗口 40 秒（`codeConfirmTimeout`，覆盖被控端 30 秒本机确认）加 80 秒显示器切换上限；被控端确认通过后才切换显示器，两段串行发生，等待上限不得小于两者之和 |

## ConnectDevice
### 功能描述
查找并探测对端，申请被控端会话，开启回环转发，尚未配对时生成 PIN，启动心跳。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 去掉首尾空白后非空 | 对端 StableNodeID |
| quality_preset | QualityPreset | 否 | 无 | 原样传给 RequestSession |
| display_id | string | 否 | 去掉首尾空白后原样透传 | 开始串流的显示器，为空时被控端用主屏；被控端返回 `InvalidArgument`（显示器不存在）时原样返回，不附带 ConnectFailure；连接码直连（`peer_address` 非空）同样生效 |

### 返回
| 字段 | 取值 |
| --- | --- |
| session_id | 被控端返回的会话 ID |
| moonlight_address | `[::1]:<PortSet.Base>`，`PortSet` 等于对端 Sunshine 实际端口组（2026-12-10 起，见 docs/decisions.md 第 58 条） |
| loopback_base_port | `PortSet.Base` |
| is_loopback_reused | `LoopbackForward.IsReused` |
| is_paired | 设备记录中的 `is_paired` |
| pairing_pin | 仅 `is_paired` 为 false 时有值，4 位数字，`crypto/rand` 生成并补零 |
| device_name | `PeerInfo.Name` |
| certificate_fingerprint | 被控端 `RequestSessionResponse.certificate_fingerprint` 原样透传 |

### 业务流程
```ascii
+----------+     +----------+     +----------+     +----------+
| 校验参数 | --> | 查找并   | --> | 读取本机 | --> | 清理旧   |
|          |     | 探测对端 |     | 节点状态 |     | 连接     |
+----------+     +----------+     +----------+     +----------+
                                                        |
                                                        v
+----------+     +----------+     +----------+     +----------+
| 启动心跳 | <-- | 生成 PIN | <-- | 开启回环 | <-- | 申请会话 |
| 返回结果 |     | 保存端口 |     | 转发     |     |          |
+----------+     +----------+     +----------+     +----------+
```

1. 查找对端：`FindPeer` 失败、`IsOnline` 为 false、没有 IPv4 地址，或探测拨号 `tcp <peer>:RemoteAPIPort` 失败，一律返回 `Unavailable` 加 `PEER_OFFLINE`。
2. 读取本机 `NodeStatus`：`DeviceID` 作 `client_id`，`Hostname` 作 `client_name`；读取失败返回 `Unavailable`，`DeviceID` 为空（未登录）返回 `FailedPrecondition`，都不带 `ConnectFailure`。
3. 同设备已有连接时先清理（等同 EndConnection），再调用远端 `RequestSession(auth_method=SAME_ACCOUNT)`。
4. 以会话响应的 `sunshine_actual_base_port` 调用 `Loopback.Open`；该值为 0 时对远端 `EndSession` 并返回 `FailedPrecondition`（对方串流服务没有运行）；`::1` 上端口被占用返回 `FailedPrecondition`；其他失败尽力对远端 `EndSession` 并返回 `Internal`。
5. 仅 `is_paired` 为 false 时生成 PIN；对端实际端口变化不清除 `is_paired`。原来保存 `loopback_base` 的步骤作废（2026-12-10 起，见 docs/decisions.md 第 58 条）。
6. 登记连接并启动心跳协程，返回结果。

### 异常与错误码
| 触发条件 | connect 错误码 | ConnectFailure.reason | 说明 |
| --- | --- | --- | --- |
| device_id 为空 | `InvalidArgument` | 无 | |
| 服务已 Close | `Unavailable` | 无 | |
| FindPeer 失败、对端离线、拨号失败 | `Unavailable` | `PEER_OFFLINE` | |
| 远端 `FailedPrecondition` | `FailedPrecondition` | `REMOTE_CONTROL_DISABLED` | 被控端没有开启允许被远程控制 |
| 远端 `PermissionDenied` | `PermissionDenied` | `ACCOUNT_MISMATCH` | 不属于同一 Tailscale 账号 |
| 远端 `Aborted` | `Aborted` | `PEER_BUSY` | `busy_client_name` 取错误详情 `SessionBusyDetail.active_client_name`，没有详情时为空 |
| 远端 `Unavailable`、`DeadlineExceeded` 或非 connect 的网络错误 | `Unavailable` | `PEER_OFFLINE` | |
| 远端其余错误码 | `Internal` | 无 | 不附原因 |
| 回环转发失败、PIN 生成失败 | `Internal` | 无 | 回环失败时已通知远端结束会话 |

`PEER_PERMISSION_MISSING` 目前没有对应的远端错误来源，本模块不产生；`UNSPECIFIED` 不会出现在失败详情里。

## PairDevice
### 功能描述
把 ConnectDevice 生成的 PIN 交给被控端，被控端代为提交给 Sunshine，成功后记录该设备已配对。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |

### 返回
空消息。

### 业务流程
1. 该设备没有连接返回 `FailedPrecondition`。
2. 记录中已配对直接返回成功，不调用远端。
3. 没有可用 PIN（例如连接后调用了 ForgetPairing）返回 `FailedPrecondition`，需要重新连接。
4. 以 `PairingTimeout` 为上限调用远端 `SubmitPairingPin(session_id, pin, client_name)`，会话令牌放请求头 `x-desklink-session-token`；连接在等待期间被结束时立即中止并返回 `FailedPrecondition`。
5. 成功后保存 `is_paired=true` 并清除内存中的 PIN；保存失败只记录日志，不影响本次结果。
6. `is_paired` 在被控端接受 PIN 后即写入，此时控制端的 Moonlight 配对可能尚未成功；Moonlight 配对失败、超时或调用方取消时，控制端 `Connector` 先调用 `ForgetPairing` 把记录回滚为 false，再调用 `EndConnection`，否则下次 `ConnectDevice` 会因 `is_paired=true` 跳过配对而无法串流。

### 异常与错误码
| 触发条件 | connect 错误码 | ConnectFailure.reason |
| --- | --- | --- |
| device_id 为空 | `InvalidArgument` | 无 |
| 没有连接或没有可用 PIN | `FailedPrecondition` | 无 |
| 远端 `DeadlineExceeded` 或本地等待超时 | `DeadlineExceeded` | `PAIRING_TIMEOUT` |
| 远端 `Unavailable` | `Unavailable` | 无 |
| 其余远端错误 | `Internal` | 无 |
| 调用方取消请求 | `Canceled` | 无 |

超时失败后 PIN 仍保留，用户可以重试 PairDevice。

## EndConnection
### 功能描述
停止心跳、尽力调用远端 `EndSession`（失败只记日志）、关闭回环转发。未知设备直接成功。请求指定会话编号时，在同一设备锁内核对当前会话，编号不同表示原会话已经结束，返回成功并保留替代会话。旧客户端没有发送编号时仍按设备结束当前连接。device_id 为空返回 `InvalidArgument`。

## ForgetPairing
### 功能描述
把设备记录中的 `is_paired` 置为 false。device_id 为空返回 `InvalidArgument`，设备没有记录时也成功。

## GetPeerHostInfo
### 功能描述
经 tailnet 调用对端 `HostInfoService.GetHostInfo`，原样返回对端设备信息快照。该设备有活动连接时在请求头附带会话令牌，没有连接时不带令牌（被控端按同账号 WhoIs 鉴权）。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 去掉首尾空白后非空 | 对端 StableNodeID |
| require_active_session | bool | 否 | 无 | 为 true 时先向被控端发送一次心跳核验会话仍有效，再读取快照 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| host_info | HostInfo | 对端返回的快照，含 displays、encoder 与 active_display_id |

### 异常与错误码
| 情况 | 错误码 | 说明 |
| --- | --- | --- |
| device_id 为空 | `InvalidArgument` | 无 |
| 对端不存在、离线或拨号失败 | `Unavailable` | 附带 ConnectFailure `PEER_OFFLINE` |
| 对端返回错误 | 与对端相同 | 保留原错误码，消息前加"对端返回错误" |
| 网络调用失败（拨号失败、连接中断等客户端生成的错误，connect.IsWireError 为假） | `Unavailable` | 附带 ConnectFailure `PEER_OFFLINE` |
| 调用方取消 | `Canceled` | 无 |
| `require_active_session` 为 true 且该设备没有连接 | `FailedPrecondition` | 无 |
| `require_active_session` 为 true 且心跳返回 `Unauthenticated` 或 `PermissionDenied` | `FailedPrecondition` | 按心跳得知会话结束的规则释放连接，记录断开原因为被控端本地断开 |
| `require_active_session` 为 true 且心跳因其他原因失败 | `Unavailable` | 不释放连接 |

## WatchPeerHostInfo
### 功能描述
经 tailnet 订阅对端 `HostInfoService.WatchHostInfo`，先转发对端当前快照，之后每次对端推送更新就转发一次。调用方取消或对端流正常结束时本流结束并返回成功；对端流以错误结束时按 GetPeerHostInfo 的规则返回错误。入参与鉴权同 GetPeerHostInfo。

## SwitchPeerDisplay
### 功能描述
要求对端切换串流显示器：用该设备活动连接的 `session_id` 与会话令牌调用对端 `SessionService.SwitchDisplay`。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 去掉首尾空白后非空 | 对端 StableNodeID |
| display_id | string | 是 | 去掉首尾空白后非空 | 目标显示器 ID，取自 HostInfo.displays |

### 返回
空消息。

### 异常与错误码
| 情况 | 错误码 | 说明 |
| --- | --- | --- |
| device_id 或 display_id 为空 | `InvalidArgument` | 无 |
| 该设备没有活动连接 | `FailedPrecondition` | 没有会话令牌，不调用对端 |
| 对端返回错误 | 与对端相同 | 显示器不存在为 `NotFound`，切换失败为 `Unavailable` |

## 连接记录
`ConnectDevice`（含 `peer_address` 直连）每次有效发起记一条 CONTROL 记录：参数校验通过后才算有效尝试，之后无论成败都记录。失败按 `ConnectFailure` 原因映射结果，成功的记录标记为进行中，保存在连接对象的 `recordID` 上；连接释放时（`releaseConnection`）补全时长与断开原因：

| 释放原因 | 断开原因 |
| --- | --- |
| `releaseByCaller`（EndConnection、重复连接、服务关闭） | CONTROLLER_ENDED |
| `releaseByHeartbeat`（心跳返回令牌失效或会话编号不匹配，被控端已没有该会话） | HOST_LOCAL_ENDED |
| `releaseByHeartbeatFailure`（心跳连续 3 次失败） | NETWORK_LOST |

映射表、字段取值与保留策略见 `docs/modules/host-service/records.md`。记录失败只写日志，不影响连接结果。

## 连接路径
### 走哪条通道（2026-12-12 按代码核实）
控制端只按 `ConnectDeviceRequest.peer_address` 与对端地址段决定通道，不探测、不回退：

| 条件 | 通道 | 依据 |
| --- | --- | --- |
| `peer_address` 为空（同账号按设备连接） | tailnet：会话请求经 `Peers.Dial`，回环转发用 `Loopback`（tsnet 拨号） | `service.go:287` 分支到 `connectByDevice`；`connectByDevice` 固定用 `service.loopback` |
| `peer_address` 非空，且地址落在 `100.64.0.0/10` 或 `fd7a:115c:a1e0::/48` | tailnet：连接码或固定密码的会话请求同样经 `Peers.Dial` 走明文 HTTP，回环转发用 `Loopback` | `remote_client.go:223` 地址段、`:229` `isTailnetAddress`、`:203` 选客户端；`direct.go:48` `pickLoopback` |
| `peer_address` 非空，且地址不在上述地址段 | DeskLink 局域网通道：会话请求直接拨 `https://<IP>:47980` 并校验证书指纹，回环转发用 `DirectLoopback`（`ports.LocalTransport`，普通套接字拨号） | `remote_client.go:207`；`direct.go:49` 到 `:53`；`daemon/apiservers.go:665` 创建 `DirectLoopback` |

- `peer_address` 只由桌面端 `Connector.ConnectByCode` 填写（`apps/desktop/internal/connector/connector.go:252`），即用户在"连接码连接"里输入对方 IP；同账号设备列表发起的连接一律为空。
- 局域网通道并不要求对方真在同一局域网：用户输入公网 IP 且被控端端口可达时同样按局域网通道连接，`endpoint_scope` 会记为 `public`。
- 被控端侧：局域网接口（`:47980` TLS）与局域网 Sunshine 端口转发由 `shouldForwardOnLAN`（`daemon/hoststream.go:631` 到 `:637`）决定，没有 tailnet 节点或未登录时总是开启，已登录时取"允许局域网连接码连接"设置（`daemon/hoststream.go:352`，`Options.IsLANForwardingEnabled` 默认 true，`daemon/options.go:143`）；调用点 `daemon/hoststream.go:515`（局域网接口）与 `:554`（局域网转发）。

tailnet 通道的链路类型取 `tailnet.LinkMonitor` 每 5 秒一次的快照，判定规则在 `packages/core/tailnet/link.go:80` `ClassifyLink`：ping 结果有 `Endpoint` 为直连，有 `PeerRelay` 为对端中继，有 `DERPRegionCode` 为 DERP 中继；ping 失败时退回对端状态的 `CurAddr`（直连端点）、`PeerRelay`、`Relay`（DERP 区域，必须有 `LastWrite` 才算正在使用）。字段出处为 tailscale.com v1.102.4 `ipn/ipnstate/ipnstate.go:265` 到 `:272`（`PeerStatus.CurAddr`、`Relay`、`PeerRelay`、`LastWrite`）与 `:727` 到 `:753`（`PingResult.Endpoint`、`PeerRelay`、`DERPRegionCode`）。

### 记录内容
每次有效发起（参数校验通过后）在结果确定时记录一次，连接释放时再记录一次，写入服务日志并保留在内存中最近 `MaxPathCount`（20）条，经 `Service.ListConnectionPaths` 供诊断包 `connection-paths.json` 导出。实现见 `path.go`。

| 字段 | 取值 |
| --- | --- |
| `stage` | `connected` 发起成功、`failed` 发起失败、`changed` 会话期间链路变化、`released` 连接释放 |
| `peer_name` | 与连接记录相同：同账号为设备名，局域网通道为对方 IP |
| `peer_address` | 控制端拨号的对端地址：局域网通道为用户输入的 IP，tailnet 为对端 tailnet IP，查找对端失败时为空 |
| `channel` | `lan` 或 `tailnet` |
| `tailnet_link` | 只在 tailnet 通道有值：`direct`、`relay`（DERP）、`peer-relay`、`offline`、`unknown`（没有快照或快照里找不到该对端） |
| `relay_region` | 只在 DERP 中继时有值，区域显示名 |
| `endpoint` | 数据实际发往的地址：局域网通道为对方 IP，tailnet 直连为 WireGuard 端点 `ip:port`，中继时为空 |
| `endpoint_family` | `ipv4` 或 `ipv6`，IPv4 映射的 IPv6 地址按 `ipv4` 记 |
| `endpoint_scope` | 按 `net/netip` 判定：`loopback`（`IsLoopback`）、`link-local`（`IsLinkLocalUnicast`）、`private`（`IsPrivate`，即 10/8、172.16/12、192.168/16、fc00::/7）、`shared`（100.64.0.0/10 运营商级 NAT）、`public`（其余 `IsGlobalUnicast`）、`unknown` |

日志消息为 `记录连接路径`，字段同上表，`connected`、`changed` 与 `released` 为 INFO，`failed` 为 WARN 并附 `error`。日志与诊断包只含地址与链路类型，不含连接码、固定密码、会话令牌、PIN 与 tailnet 认证密钥；诊断包导出时 IP 末段按 `redact.RedactText` 替换为 `x`，`endpoint_family` 与 `endpoint_scope` 保留。示例（脱敏后）：

```text
level=INFO msg=记录连接路径 stage=connected peer_name=home-pc peer_address=100.64.0.x channel=tailnet tailnet_link=direct relay_region="" endpoint=203.0.113.x:41641 endpoint_family=ipv4 endpoint_scope=public
level=INFO msg=记录连接路径 stage=connected peer_name=192.168.1.x peer_address=192.168.1.x channel=lan tailnet_link="" relay_region="" endpoint=192.168.1.x endpoint_family=ipv4 endpoint_scope=private
```

### 会话期间的链路变化
tailnet 通道的连接建立后，`watchPathChanges`（`path.go`）每 2 秒（`defaultPathWatchInterval`）读一次链路快照，与上一次记录的链路对比，下列情况记一条 `changed`，其余不记：

- `tailnet_link` 在 `direct`、`relay`、`peer-relay`、`offline` 之间变化，含建立时为 `unknown`、之后首次取到快照。
- DERP 中继区域变化。
- 直连端点的 `endpoint_family` 或 `endpoint_scope` 变化（例如从公网端点换到局域网端点）；同一范围内只换端口或换地址不记。

快照暂时找不到该对端（`unknown`）不算变化，避免快照刷新失败时成对记录；局域网通道不经 tailnet，不监视。监视协程在连接释放时退出，`released` 一条总在最后。快照本身每 5 秒刷新一次，记录的变化时间最多滞后约 7 秒。桌面端中继监视（`docs/modules/desktop/streaming.md`）独立运行，用于界面提示，不写这里的记录。

```text
level=INFO msg=记录连接路径 stage=changed peer_name=home-pc peer_address=100.64.0.x channel=tailnet tailnet_link=relay relay_region=东京 endpoint="" endpoint_family="" endpoint_scope=""
```

### 会话 tsnet UDP 统计
tailnet 会话建立时读取一次本机 tsnet 内置 gVisor netstack 的 UDP 累计计数，连接释放并关闭回环转发后再读一次，记录差值：

| 字段 | 含义 |
| --- | --- |
| `udp_packets_received` | netstack 收到的 UDP 数据报数 |
| `udp_receive_buffer_errors` | 因套接字接收缓冲满被丢弃的 UDP 数据报数，即控制端回环转发从 tsnet 读视频回程不够快时丢的包 |
| `udp_packets_sent`、`udp_packet_send_errors` | netstack 发出的 UDP 数据报数与发送失败数 |
| `dropped_packets` | netstack 丢弃的全部数据包数 |

日志消息为 `记录会话 tsnet UDP 统计`，`udp_receive_buffer_errors`、`udp_packet_send_errors` 或 `dropped_packets` 大于 0 时为 WARN，否则 INFO；局域网通道、会话开始时没读到计数时不记录，结束时读取失败记一行 INFO 说明跳过。计数是本机 netstack 的合计，同时有多个 tailnet 会话时差值包含其他会话。

```text
level=WARN msg="记录会话 tsnet UDP 统计" peer_name=home-pc udp_packets_received=60000 udp_receive_buffer_errors=840 udp_packets_sent=3000 udp_packet_send_errors=0 dropped_packets=2
```

计数来源：`tailnet.Node.GetNetstackUDPStats`（`packages/core/tailnet/netstack_stats.go`）经 `tsnet.Server.Sys()` 取 `*netstack.Impl`，读它的 `ExpVar()` 中 `counter_udp_receive_buffer_errors` 等键（tailscale.com v1.102.4 `wgengine/netstack/netstack.go:2216`、`:2340` 到 `:2349`）。tailscale 没有其他公开接口暴露该计数，tailscaled 只把它注册为 `expvar` 的 `netstack`（`cmd/tailscaled/netstack.go:37`），tsnet 不注册；`tsnet.Server.Sys` 注释注明不是稳定接口（`tsnet/tsnet.go:2247`），升级 tailscale 后取不到时只跳过统计，不影响连接。

## 心跳
- 间隔：首次未知时 10 秒；每次心跳成功后取远端 `lease_seconds` 的三分之一，租约为 0 时沿用上次间隔。
- 请求：带 `session_id` 与请求头 `x-desklink-session-token`，单次超时 10 秒。
- 会话结束判定：远端返回 `Unauthenticated`（令牌失效）或 `PermissionDenied`（会话编号与令牌不匹配）立即判定；其余错误连续 3 次失败判定，成功一次清零计数。
- 判定后清理该连接：从内存移除并关闭回环转发，不再通知远端（对端已拒绝或不可达）。仅当它仍是该设备的当前连接时才关闭回环转发，避免旧连接的清理误关新连接的转发。
- 心跳协程由连接自己的 context 控制，EndConnection、Close 或判定会话结束时退出。

## 存储
JSON 文件，路径由 `Options.StatePath` 指定：

```json
{
  "devices": {
    "<device_id>": {
      "is_paired": true
    }
  }
}
```

| 字段 | 说明 |
| --- | --- |
| is_paired | 本机与该设备是否已经配对 |

旧版本写入的 `loopback_base` 字段读取时忽略，下次写入时去掉（2026-12-10 起，见 docs/decisions.md 第 58 条）。

- 写入：同目录创建临时文件，写入、`chmod 0600`、`fsync` 后 `rename` 覆盖；失败时删除临时文件，原文件不变。目录权限 0700。
- 读取：首次访问时加载并缓存在内存；文件不存在按空处理；内容损坏时记录日志并按空处理，不阻塞连接，下次写入会用有效内容覆盖。
- 并发：全部读写由同一把互斥锁保护。

## 连接时序与心跳
### 功能描述
控制端一次完整连接涉及 ConnectDevice、PairDevice、心跳与 EndConnection，下图按时间从上到下，PairDevice 与 Moonlight `pair` 命令的并发由桌面端 `Connector` 负责（见 docs/modules/desktop/moonlight.md）。

```ascii
Connector      ConnectionService       被控端 SessionService       LoopbackManager
    |                  |                         |                        |
    | ConnectDevice    |                         |                        |
    |----------------->| FindPeer、探测拨号      |                        |
    |                  | GetStatus(client_id)    |                        |
    |                  | RequestSession          |                        |
    |                  |------------------------>|                        |
    |                  |<------------------------| session_id、token      |
    |                  | Open(deviceID, remote, remoteActualBase)         |
    |                  |------------------------------------------------->|
    |                  | 未配对时生成 PIN                                 |
    |                  | 启动心跳协程                                     |
    |<-----------------| moonlight_address、pairing_pin、is_paired        |
    |                  |                         |                        |
    | PairDevice       | (is_paired 为 false 才调用)                      |
    |----------------->| SubmitPairingPin(session_id, pin, client_name)   |
    |                  |------------------------>|                        |
    |                  |<------------------------| 成功                   |
    |<-----------------| 保存 is_paired=true     |                        |
    |                  |                         |                        |
    |                  | Heartbeat(session_id)   | 每 lease/3 秒一次      |
    |                  |------------------------>|                        |
    |                  |<------------------------| lease_seconds          |
    |                  |                         |                        |
    | EndConnection    |                         |                        |
    |----------------->| 停止心跳                |                        |
    |                  | EndSession              |                        |
    |                  |------------------------>|                        |
    |                  | Close(deviceID)         |                        |
    |                  |------------------------------------------------->|
    |<-----------------| 成功                    |                        |
```

### 心跳失败分支
```ascii
runHeartbeat 每轮
  |
  +-- sendHeartbeat(单次超时 10 秒)
        |
        +-- 成功            --> failureCount 清零, 间隔取 lease_seconds / 3
        |
        +-- Unauthenticated / PermissionDenied --> 立即判定会话结束 --> releaseConnection(releaseByHeartbeat)
        |                      (令牌失效或 session_id 与令牌不匹配)
        |
        +-- 其他错误        --> failureCount 加 1
              |
              +-- 小于 3 次 --> 沿用间隔, 继续下一轮
              |
              +-- 达到 3 次 --> releaseConnection(releaseByHeartbeatFailure)

releaseConnection(releaseByHeartbeat)
  |
  +-- 取消连接 context, 从内存移除连接
  +-- 仅当它仍是当前连接: LoopbackForwarder.Close(deviceID)
  +-- 不调用 EndSession
```

- 被控端会话正常结束（EndSession、本机断开、关闭被控、租约过期）后令牌失效，Heartbeat 在鉴权阶段返回 `Unauthenticated`（`remoteapi/auth.go`）；控制端同时识别 `Unauthenticated` 与 `PermissionDenied` 为会话已结束并立即清理，断开原因记为 HOST_LOCAL_ENDED。被控服务重启后令牌全部失效，同样按此处理。
- 心跳判定会话结束后只清理控制端一侧：对端已拒绝或不可达，不再通知被控端。
- 被控端侧的收尾由租约过期回收完成：会话管理器 `RunExpiryCheck` 每 5 秒检查，过期后调用结束处理函数请求 Sunshine 关闭串流。

## daemon 接入
本地接口的 mux 在 LocalService 之外注册 `NewConnectionServiceHandler(connection.NewService(...))`：`Peers` 为 tailnet 节点（`daemon.ServiceNode` 要求节点同时满足 `PeerDirectory` 与 `ports.Transport`），`Loopback` 为 `ports.NewLoopbackManager(ports.LoopbackConfig{Tailnet: node})`，`StatePath` 为 `daemon.Options.ConnectionStatePath`（默认数据目录下的 `connections.json`）。与 LocalService 共用同一个 `localapi.NewGuard` 令牌，无令牌返回 HTTP 401。本地接口服务退出后 daemon 调用 `Service.Close` 结束进行中的连接，再调用 `LoopbackManager.CloseAll` 关闭全部回环转发。

被控端 `RequestSession` 返回 `Aborted` 时附带 `SessionBusyDetail`，`busy_client_name` 会被填充；`SubmitPairingPin` 把配对超时映射为 `DeadlineExceeded`，`ErrInvalidPairingRequest` 映射为 `InvalidArgument`，其余提交失败为 `Unavailable`。

## 按设备 ID 连接
`ConnectDevice` 的 `peer_device_code` 非空时按设备 ID 连接，完整流程、挑战-响应字段与算法见 docs/modules/host-service/connect-code.md。本模块负责的部分：

- 去掉空格后校验为首位非 0 的 9 位数字，不合格返回 `InvalidArgument`，不发出网络请求。
- 经 `Resolver` 查找地址；查不到时读取本机记录的 `last_address`，有记录返回 `PEER_OFFLINE`（曾经连上过），没有记录返回 `DEVICE_NOT_FOUND`。
- 被控端返回的 `host_device_code` 与输入不一致时按 `DEVICE_NOT_FOUND` 处理；凭据协议版本不是 2、验证方式无法识别或调用 `CreateAuthChallenge` 返回 `Unimplemented` 时返回 `INCOMPATIBLE_VERSION`。
- 连接成功后把解析到的地址写入该设备记录的 `last_address`，记录键为 9 位设备 ID。

## 测试
单元测试在 `apps/host-service/internal/connection/` 下，远端用 `httptest` 起假 SessionService，回环转发与对端目录用假实现，用例清单见 `test_cases/host-service/unit/connection_test_cases.md`。执行：`cd apps/host-service && go test -race ./internal/connection/...`。

### 连接码直连回归用例
回归用例说明见 `test_cases/host-service/regression/code_session_quality_display_test_cases.md`。
