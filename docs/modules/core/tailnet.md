# tailnet 节点模块（tailnet）
> 模块职责：封装内嵌 tsnet 节点，提供启动停止、Tailscale 登录登出、状态事件、同账号核验与对端链路类型
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（共享库，被 host-service 引用）
> 关联表：无
> 关联服务：host-service 启动并持有节点；后续 ConnectRPC 服务调用 `VerifySameAccount`，设备列表调用 `LinkMonitor`
> 需求来源：docs/prd.md 3.3 账号与设备列表、3.13 不上传日志、第 4 章安全与隐私底线

## 总览
### 模块边界
所有真实网络操作都经 `Backend` 接口完成。`tsnetBackend` 是唯一的真实实现，其余代码只依赖接口，单元测试用假后端覆盖全部分支。

```ascii
+--------------+     +--------+     +-----------+     +------------+
| host-service | --> | Node   | --> | Backend   | --> | tsnet      |
| daemon.Run   |     |        |     | (接口)    |     | LocalAPI   |
+--------------+     +--------+     +-----------+     +------------+
                         ^                |
                         |                | 单元测试替换
+--------------+         |                v
| LinkMonitor  | --------+          +-----------+
| 每 5 秒刷新  |                    | fake 后端 |
+--------------+                    +-----------+
```

### 目录结构
```text
packages/core/tailnet/
  tailnet.go            Node：生命周期、登录登出、状态读取、事件订阅
  backend.go            Backend 与 EventStream 接口、LoginState 与 StateEvent
  state.go              ipn 状态与通知到 StateEvent 的转换
  identity.go           VerifySameAccount：WhoIs 同账号核验
  listen.go             Listen：在 tailnet 地址上监听
  transport.go          Dial、ListenPacket：拨号与监听 UDP，使 *Node 满足 ports.Transport
  peer.go               FindPeer：按设备 ID 查找对端；ListPeers：列出全部对端
  link.go               ClassifyLink、区域名、LatencyTracker
  monitor.go            LinkMonitor：周期读取对端状态并 ping
  tsnet_backend.go      tsnet 真实后端与 DisableLogUpload
  *_test.go             单元测试与假后端
```

## 创建与启动节点
### 功能描述
`NewTSNetNode` 创建真实节点，`NewNode` 用于注入后端。`Start` 启动 tsnet 后立即返回，不等待登录；未登录时节点停在 `needs-login`，由状态事件通知界面。

节点是独立 tsnet 节点：状态目录由 DeskLink 指定，与用户自己安装的 Tailscale 互不影响，管理后台里显示为另一台设备。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/tailnet` |
| 创建 | `func NewTSNetNode(config Config) (*Node, error)`、`func NewNode(config Config, backend Backend) (*Node, error)` |
| 启停 | `func (node *Node) Start(ctx context.Context) error`、`func (node *Node) Stop() error` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| Config.Hostname | string | 是 | 去掉首尾空白后非空 | 本机在 tailnet 中的设备名，默认取电脑名 |
| Config.StateDir | string | 是 | 非空 | tsnet 状态目录，保存登录凭据，tsnet 创建时权限为 0700 |
| Config.ControlURL | string | 否 | - | 为空使用 Tailscale 官方控制服务器 |
| Config.Logger | *slog.Logger | 否 | - | 为空使用 `slog.Default()` |
| backend | Backend | 是（NewNode） | 不为 nil | 后端实现 |

### 返回
| 情况 | 返回值 |
| --- | --- |
| 创建成功 | `*Node`，创建时不联网 |
| 配置缺项 | `ErrInvalidConfig`（包装，`errors.Is` 判断） |
| 重复 Start | `ErrAlreadyStarted` |
| Start 失败 | 包装后端错误，节点保持未启动 |
| Stop | 未启动或重复调用返回 nil；后端关闭失败返回包装错误 |

### 业务流程
```ascii
Start
  |
  +-- 已启动 --------------------------> ErrAlreadyStarted
  |
  +-- DisableLogUpload() (见下节)
  |
  +-- tsnet.Server.LocalClient() 启动节点
  |     +-- 失败 -----------------------> 返回错误，保持未启动
  |
  +-- 标记已启动，返回 nil
        tsnet 内部：无登录凭据时自动申请登录链接，状态 needs-login
```

## 关闭日志上传
### 功能描述
节点启动前调用 `DisableLogUpload`，做两件事：设置 `TS_NO_LOGS_NO_SUPPORT=true`，并调用 `logtail.Disable()`。
源码核实结果：tsnet v1.102.4 的 `Server.startLogger` 没有检查 `TS_NO_LOGS_NO_SUPPORT`，只设环境变量不足以停止上传；`logtail.Disable()` 是进程级总开关，之后写入日志器的内容既不缓冲也不上传。
单元测试 `TestDisableLogUploadStopsLogtailBuffering` 对照验证：不调用 Disable 时 3 条日志被写入缓冲区，调用后为 0 条且无 HTTP 请求。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func DisableLogUpload()` |
| 调用时机 | `tsnetBackend.Start` 内部在启动 tsnet 之前调用，调用方不需要重复调用 |

## 登录与登出
### 功能描述
- `Login`：发起交互式登录。真实后端先把运行意图设为开启（退出登录后重新登录需要），再调用 LocalAPI `login-interactive`。登录链接不由 `Login` 返回，而是通过 `WatchState` 的 `AuthURL` 推送，界面用系统浏览器打开。
- `Logout`：调用 LocalAPI `logout`，清除本机登录凭据，状态回到 `needs-login`。
- 登录链接含一次性凭据，host-service 日志只记录"已生成登录链接"，不记录链接本身。
- 源码核实：tsnet v1.102.4 在 `UserLogf` 为 nil 时用标准库 `log.Printf` 输出，NeedsLogin 状态下每 5 秒打印一次完整登录链接(`tsnet/tsnet.go:1105-1114`、`1143-1145`)。真实后端因此设置了 `UserLogf`，丢弃含 `://` 的行，其余行转为 slog 调试日志。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func (node *Node) Login(ctx context.Context) error`、`func (node *Node) Logout(ctx context.Context) error` |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNotStarted` | 节点未启动 | 调用方先 Start |
| 包装的后端错误 | 控制服务器不可达、状态存储异常 | 调用方展示"无法连接 Tailscale 服务器" |

## 状态读取与状态事件
### 功能描述
- `GetStatus` 返回 `NodeStatus`：状态、登录链接、设备 ID、设备名、DNS 名、tailnet IP、账号登录名、tailnet 名称。未登录时只有状态与登录链接有值。
- `NodeStatus.DeviceID` 是本机的 Tailscale StableNodeID（取自 `Self.ID`），未登录时为空；全项目的设备 ID 一律取这个值。
- `WatchState` 返回 `<-chan StateEvent`。首个事件是当前状态（后端以 `NotifyInitialState` 订阅），之后每次状态、登录链接、登录完成或后端错误变化推送一条。ctx 取消或后端事件流结束时关闭 channel。输出队列容量 16，消费者过慢时转发协程会等待，不丢事件。

### 状态取值
| LoginState | 对应 ipn.State | 含义 |
| --- | --- | --- |
| `starting` | NoState、Starting | 正在启动或连接 |
| `needs-login` | NeedsLogin | 需要在浏览器中登录 |
| `needs-machine-auth` | NeedsMachineAuth | 等待管理员批准设备 |
| `running` | Running | 已登录并在线 |
| `stopped` | Stopped | 运行意图关闭 |
| 空字符串 | 其他 | 事件没有携带状态，或取值未知 |

### StateEvent 字段
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| State | LoginState | 空表示本次事件没有状态变化 |
| AuthURL | string | 非空表示需要用户打开这个链接登录 |
| IsLoginFinished | bool | 登录流程成功 |
| ErrMessage | string | 后端报告的错误 |

## 同账号核验
### 功能描述
被控端对每个连接来源调用 `VerifySameAccount`，只有与本机登录同一个 Tailscale 账号才放行免码连接。任何无法确认的情况都按不通过处理（失败即拒绝）。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func (node *Node) VerifySameAccount(ctx context.Context, remoteAddr string) (PeerIdentity, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| remoteAddr | string | 是 | `ip:port` 形式 | 被控端接受的连接的远端地址，交给 LocalAPI WhoIs 解析 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| UserID | int64 | 对端所属用户 ID |
| LoginName | string | 对端账号登录名 |
| DisplayName | string | 对端账号显示名 |
| NodeName | string | 对端设备名 |

### 业务流程
```ascii
VerifySameAccount(remoteAddr)
  |
  +-- 节点未启动 ------------------------------> ErrNotStarted
  |
  +-- 读取本机状态
  |     +-- 没有 Self 或用户 ID 为 0 ---------> ErrNotLoggedIn
  |     +-- 本机带标签 -----------------------> ErrNotSameAccount
  |
  +-- WhoIs(remoteAddr)
  |     +-- 查不到节点 -----------------------> ErrPeerNotFound
  |     +-- 响应缺节点或缺用户资料 -----------> ErrNotSameAccount
  |
  +-- 对端带标签 ------------------------------> ErrNotSameAccount
  +-- 对端是他人共享的设备 (Sharer 非零且不等于 User) --> ErrNotSameAccount
  +-- 对端 User 不等于本机 Self.UserID --------> ErrNotSameAccount
  |
  +-- 返回 PeerIdentity
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNotStarted` | 节点未启动 | 拒绝连接 |
| `ErrNotLoggedIn` | 本机未登录 | 拒绝同账号连接，仍可用设备 ID 与验证码连接 |
| `ErrPeerNotFound` | 远端地址不属于 tailnet | 拒绝，按设备 ID 与验证码流程处理 |
| `ErrNotSameAccount` | 上述任一不通过条件 | 拒绝免码连接 |

## 在 tailnet 上监听
### 功能描述
`Listen` 在节点的 tailnet 地址上创建监听器，host-service 用它提供 ConnectRPC 接口。监听器由后端实现：真实 tsnet 后端调用 `tsnet.Server.Listen`，没有实现监听的后端（如单元测试的假后端）返回 `ErrListenUnsupported`。节点未登录时监听器仍可创建。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func (node *Node) Listen(network, address string) (net.Listener, error)` |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNotStarted` | 节点未启动 | 调用方先 Start |
| `ErrListenUnsupported` | 后端不支持监听 | 只会出现在测试后端 |
| 包装的后端错误 | 端口被占用、tsnet 内部错误 | 调用方记录并停止服务 |

## 在 tailnet 上拨号与监听 UDP
### 功能描述
`Dial` 经 tailnet 连接对端，`ListenPacket` 在本机 tailnet 地址上监听 UDP。两者与 `Listen` 一起使 `*Node` 满足 `ports.Transport`，控制端与被控端的端口转发（`ports.Forwarder`）直接把节点当作传输层使用。实现方式与 `Listen` 一致：先校验节点已启动，再对后端做可选接口断言，真实 tsnet 后端分别转调 `tsnet.Server.Dial` 与 `tsnet.Server.ListenPacket`。

tailnet 包不 import `ports`，避免反向依赖；`transport_test.go` 里的编译期断言 `var _ ports.Transport = (*Node)(nil)` 保证签名一致。

### 接口信息
| 项 | 值 |
| --- | --- |
| 拨号 | `func (node *Node) Dial(ctx context.Context, network string, address string) (net.Conn, error)` |
| 监听 UDP | `func (node *Node) ListenPacket(network string, address string) (net.PacketConn, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| ctx | context.Context | 是（Dial） | - | 取消或超时时中止拨号 |
| network | string | 是 | `tcp`、`udp` 等 net 包网络名 | 原样交给后端 |
| address | string | 是 | `host:port` | Dial 为对端 tailnet 地址与端口，如 `100.64.0.2:47989`；ListenPacket 为本机监听地址，如 `:47998` |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNotStarted` | 节点未启动 | 调用方先 Start |
| `ErrDialUnsupported` | 后端不支持拨号 | 只会出现在测试后端 |
| `ErrListenUnsupported` | 后端不支持监听 UDP | 只会出现在测试后端 |
| 包装的后端错误 | 对端不可达、端口被占用 | 调用方记录并按场景降级或报错 |

## 列出全部对端
### 功能描述
`ListPeers` 返回当前 tailnet 的全部对端（不含本机），字段与 `FindPeer` 的 `PeerInfo` 相同。只读取状态，不发起网络探测。host-service 的 tailnet 设备 ID 解析器用它逐个询问在线对端的 `GetDeviceIdentity`，见 docs/modules/host-service/connect-code.md。

| 项 | 值 |
| --- | --- |
| 函数 | `func (node *Node) ListPeers(ctx context.Context) ([]PeerInfo, error)` |
| 失败 | 节点未启动返回 `ErrNotStarted`；读取状态失败返回包装的后端错误 |

## 按设备 ID 查找对端
### 功能描述
`FindPeer` 在当前 tailnet 的对端列表中按设备 ID（Tailscale StableNodeID）查找一台对端，返回其名称、DNS 名、第一个 IPv4 tailnet 地址与在线状态。只读取状态，不发起网络探测，没有其他副作用。不匹配本机自己。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func (node *Node) FindPeer(ctx context.Context, deviceID string) (PeerInfo, error)` |
| 数据来源 | `Backend.GetStatus(ctx, true)` 的对端列表，按 `PeerStatus.ID` 精确匹配 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| deviceID | string | 是 | 去掉首尾空白后非空 | 对端的 Tailscale StableNodeID，与 `PeerLink.DeviceID`、proto 的 `device_id` 一致 |

### 返回
`PeerInfo`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| DeviceID | string | 对端 StableNodeID |
| Name | string | MagicDNS 短名，没有时用主机名 |
| DNSName | string | 完整 DNS 名，去掉末尾的点 |
| Address | netip.Addr | 对端第一个 IPv4 tailnet 地址；只有 IPv6 地址时为零值，调用方用 `Address.IsValid()` 判断 |
| IsOnline | bool | 对端是否在线（与控制服务器保持连接） |

### 业务流程
```ascii
FindPeer(deviceID)
  |
  +-- 节点未启动 ---------------------------> ErrNotStarted
  +-- deviceID 为空 ------------------------> ErrInvalidDeviceID
  |
  +-- 读取状态（含对端）-- 失败 ------------> 包装的后端错误
  |
  +-- 遍历对端，StableID 相等
  |     +-- 命中 ---------------------------> 返回 PeerInfo（离线对端也返回，IsOnline 为 false）
  |
  +-- 未命中 -------------------------------> ErrPeerNotFound
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNotStarted` | 节点未启动 | 调用方先 Start |
| `ErrInvalidDeviceID` | deviceID 为空或只有空白 | 调用方检查入参 |
| `ErrPeerNotFound` | 对端列表里没有该设备 | 界面提示设备已不在当前账号的 tailnet 中 |
| 包装的后端错误 | 读取状态失败 | 调用方展示"无法连接 Tailscale 服务器" |

## 对端链路类型与延迟
### 功能描述
设备列表需要显示"直连 12 ms"或"中继·香港 86 ms"。判定依据来自 Tailscale 源码（v1.102.4），不能只照字段名理解：

| 字段 | 源码位置 | 实际含义 |
| --- | --- | --- |
| `PeerStatus.CurAddr` | `wgengine/magicsock/endpoint.go` populatePeerStatus | 只在存在发包记录、且当前可信的最优 UDP 地址有效、且本次发送不再同时走中继时才有值 |
| `PeerStatus.Relay` | 同上，`derpRegionCodeOfIDLocked` | 对端的归属中继区域代码，无论当前走不走中继都有值 |
| `PeerStatus.PeerRelay` | 同上 | 走 Tailscale 对端中继时的地址，形如 ip:port:vni |
| `PeerStatus.LastWrite` | 同上 | 最近一次向该对端发包的时间，从未发包为零值 |
| `PingResult.Endpoint` | `wgengine/magicsock/magicsock.go` | 本次 disco ping 走直连时的地址 |
| `PingResult.DERPRegionCode` | 同上 | 本次 ping 走中继时的区域代码 |

据此 `ClassifyLink` 的判定顺序如下，PRD 3.3 中"CurAddr 非空即直连，否则看 Relay"需要补充"没有发包记录时 Relay 不代表正在中继"：

1. 对端离线：`offline`，忽略 ping。
2. ping 成功（`Err` 为空）时以 ping 为准：`Endpoint` 非空为 `direct`，`PeerRelay` 非空为 `peer-relay`，`DERPRegionCode` 非空为 `relay`。原因：最优 UDP 地址的信任期只有 6.5 秒（`trustUDPAddrDuration`），过期后状态里的 `CurAddr` 会暂时为空，仅凭状态会把空闲的直连误判成中继；ping 收到直连应答时会刷新信任期（`handlePongConnLocked`）。
3. 否则看状态：`CurAddr` 非空为 `direct`；`PeerRelay` 非空为 `peer-relay`；没有发包记录或没有 `Relay` 为 `unknown`；其余为 `relay`。

### 接口信息
| 项 | 值 |
| --- | --- |
| 判定 | `func ClassifyLink(peer ipnstate.PeerStatus, pingResult *ipnstate.PingResult) LinkInfo` |
| 区域名 | `func GetRegionName(regionCode string) string`，已收录 hkg、tok、sin、sfo、sea、lax、nyc、fra、lhr、syd，其余显示大写代码 |
| 延迟记录 | `LatencyTracker`：`Record`、`GetMedian`、`Retain`，每个对端保留最近 3 次，2 次时取平均，没有记录为 0 |
| 监视器 | `NewLinkMonitor(node, interval)`、`Refresh(ctx)`、`GetLinks()`、`GetRunningLinks(ctx)`、`Run(ctx, onUpdate)`；`GetRunningLinks` 在最近一次快照取自节点运行前时立即刷新，供设备列表在节点刚进入运行状态时读取 |

### 返回
`PeerLink`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| DeviceID | string | 对端的 Tailscale StableNodeID，与 `FindPeer` 的 deviceID 一致 |
| Name | string | MagicDNS 短名，没有时用主机名 |
| DNSName | string | 完整 DNS 名，去掉末尾的点 |
| Address | netip.Addr | 用于 ping 的对端地址，优先 IPv4；离线对端为零值 |
| Kind | LinkKind | `direct`、`relay`、`peer-relay`、`offline`、`unknown` |
| RegionCode、RegionName | string | 仅 `relay` 有值 |
| Endpoint | string | 仅 `direct` 有值 |
| Latency | time.Duration | 最近 3 次 ping 的中位数，没有成功 ping 时为 0 |

### 业务流程
```ascii
Refresh
  |
  +-- 读取状态（含对端）-- 失败 --> 返回错误，保留上一次快照
  |
  +-- 按设备名排序
  |
  +-- 对每个在线且有地址的对端并发 ping (超时 3 秒)
  |     +-- ping 失败 --> 视为没有 ping 结果，只按状态判定，不记录延迟
  |
  +-- ClassifyLink、记录延迟、取中位数
  |
  +-- Retain 清理已消失对端的延迟记录，保存并返回快照

Run: 立即 Refresh 一次，之后每 interval 一次；失败时记录日志并保留上一次快照
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNotStarted` | 节点未启动 | 调用方先 Start |
| 包装的后端错误 | 读取状态失败（如控制服务器不可达） | `Run` 记录日志并保留上一次列表，界面显示"无法连接 Tailscale 服务器，设备列表可能不是最新的" |

## netstack UDP 计数
### 功能描述
`Node.GetNetstackUDPStats` 读取 tsnet 内置 gVisor netstack 自启动以来的 UDP 累计计数（`NetstackUDPStats`：`PacketsReceived`、`ReceiveBufferErrors`、`PacketsSent`、`PacketSendErrors`、`DroppedPackets`），`Subtract` 计算两次读取的差值。控制端连接服务在会话开始与结束各读一次，记录本次会话 tsnet 侧接收缓冲溢出的数据报数，见 `docs/modules/host-service/connection.md` 的"会话 tsnet UDP 统计"。实现在 `netstack_stats.go`。

### 实现依据
- 经 `tsnet.Server.Sys()` 取 `tsd.System.Netstack`，断言为 `*netstack.Impl` 后读 `ExpVar()`，键名 `counter_udp_packets_received`、`counter_udp_receive_buffer_errors`、`counter_udp_packets_sent`、`counter_udp_packet_send_errors`、`counter_dropped_packets`（tailscale.com v1.102.4 `wgengine/netstack/netstack.go:2216`、`:2340` 到 `:2349`）。
- tailscale 没有暴露这些计数的公开接口；`tsnet.Server.Sys` 注明不是稳定接口（`tsnet/tsnet.go:2247`）。升级 tailscale 后类型或键名变化时返回 `ErrNetstackStatsUnavailable`，调用方跳过统计，不影响连接；升级时用 `netstack_stats_test.go` 与本机离线启动 tsnet 读取一次核对。

### 异常与错误码
| 错误 | 触发条件 |
| --- | --- |
| `ErrNotStarted` | 节点未启动 |
| `ErrNetstackStatsUnavailable` | 后端不是 tsnet（测试假后端）、`Sys()` 中没有 netstack、ExpVar 不是集合或缺少计数键 |

## 测试
单元测试在 `packages/core/tailnet/*_test.go`（监听见 `listen_test.go`，拨号与 UDP 监听见 `transport_test.go`，对端查找见 `peer_test.go`），用例清单见 `test_cases/core/unit/tailnet_test_cases.md`。真实 tsnet 后端需要 Tailscale 账号与网络，单元测试覆盖其配置构造、日志上传关闭与登录链接不进日志(用 testcontrol 控制服务器跑真实后端)，登录、WhoIs、ping 的真实行为需要实机验证。
