# 弹性端口模块（ports）
> 模块职责：由基准端口推导 Sunshine 整组端口，选出全部空闲的一组，并负责被控端与控制端的端口转发
> 负责人：Claude Opus 5.5
> 所属应用：packages/core（共享库，被 host-service 引用）
> 关联表：无
> 关联服务：host-service 启动 desk-link-sunshine 前选择端口并在 tailnet 上转发；桌面端为远端设备开回环转发
> 需求来源：docs/prd.md 3.13 端口与网络、docs/notes.md 执行方决定的数值

## 推导端口组
### 功能描述
Sunshine 只配置一个基准端口 P，其余端口按固定偏移推导：TCP P-5、P、P+1、P+21；UDP P+9、P+10、P+11。P+1 是 Sunshine 管理网页端口，只在本机回环上监听，不转发。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/ports` |
| 函数 | `func DerivePortSet(base int) (PortSet, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| base | int | 是 | 1029 到 65514 | 基准端口，范围保证推导结果都落在 1024 到 65535 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| Base | int | 基准端口 |
| TCP | [4]int | P-5、P、P+1、P+21 |
| UDP | [3]int | P+9、P+10、P+11 |

示例：`DerivePortSet(47989)` 返回
```json
{
	"Base": 47989,
	"TCP": [47984, 47989, 47990, 48010],
	"UDP": [47998, 47999, 48000]
}
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrBaseOutOfRange` | base 小于 1029 或大于 65514 | 返回包装后的错误，调用方用 `errors.Is` 判断 |

## 候选基准端口
### 功能描述
被控端不使用 Sunshine 默认的 47989，给用户自己的 Sunshine 留位置。候选从 41989 起每次加 100，共 20 个，到 43889 为止；步长 100 保证相邻两组 P-5 到 P+21 不重叠，全部候选覆盖 41984 到 43910。全部候选低于 Windows 与 macOS 的动态端口段 49152，避免系统临时端口占用候选端口，原因见 docs/decisions.md 决定 19。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func CandidateBases() []int` |
| 常量 | `FirstCandidateBase = 41989`、`CandidateStep = 100`、`CandidateCount = 20`、`StandardBase = 47989` |

### 返回
按顺序排列的 20 个基准端口：41989、42089、42189 ... 43889。

## 选择端口组
### 功能描述
每次启动 desk-link-sunshine 前调用。上次使用的基准端口整组空闲就沿用，否则按候选顺序取第一组全部空闲的；全部不空闲时返回错误，设置页"网络"据此提示用户，本机不可被控。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func SelectPortSet(previousBase int, isFree func(PortSet) bool) (PortSet, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| previousBase | int | 否 | 0 表示没有上次记录；超出范围时忽略 | 上次写入 Sunshine 配置的基准端口 |
| isFree | func(PortSet) bool | 是 | 不为 nil | 判断整组 TCP 与 UDP 端口是否全部空闲，由调用方实现真实探测 |

`isFree` 由调用方注入，本模块只负责选择顺序，不直接占用端口，便于单元测试覆盖全部分支。

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| PortSet | PortSet | 选中的端口组 |
| error | error | 全部不空闲时为 `ErrNoFreePortSet` |

### 业务流程
```text
SelectPortSet(previousBase, isFree)
  |
  +-- previousBase 合法且 isFree(上次端口组) ---------> 返回上次端口组
  |
  +-- 依次检查 41989, 42089, ... 43889
  |     +-- isFree(候选端口组) ------------------------> 返回该候选
  |
  +-- 20 个候选都不空闲 -------------------------------> ErrNoFreePortSet
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrNoFreePortSet` | 上次端口组与 20 个候选都不空闲 | 设置页提示"找不到可用端口，请检查是否有其他程序大量占用 41984 到 43910 之间的端口"，本机不可被控 |

## 被控端转发
### 功能描述
在 tsnet 节点的 tailnet 地址上监听 Sunshine 标准端口（TCP 47984、47989、48010，UDP 47998、47999、48000），转发到本机回环上的实际端口，对端看到的永远是标准端口。管理网页端口 P+1 不转发。TCP 与 UDP 按偏移一一对应：标准 P-5、P、P+21 对应实际 P'-5、P'、P'+21，标准 P+9、P+10、P+11 对应实际 P'+9、P'+10、P'+11。关闭"允许被远程控制"时调用 `Close`，不再监听任何被控端口。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func StartHostForwarding(config HostForwardConfig) (*Forwarder, error)` |
| 辅助 | `BuildHostRoutes`、`ForwardedTCPPorts`（返回 P-5、P、P+21） |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| Tailnet | Transport | 是 | 不为 nil | tsnet.Server 直接满足；测试用假实现 |
| TailnetAddress | netip.Addr | 是 | 有效地址 | 本机 tailnet IP |
| ActualSet | PortSet | 是 | Base 不为 0 | Sunshine 实际端口组 |
| StandardSet | PortSet | 否 | 零值取 47989 端口组 | 对端看到的端口组，测试可改 |
| Options | ForwardOptions | 否 | 零值取默认 | TCP 拨号超时 5 秒、UDP 空闲回收 2 分钟 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| *Forwarder | 指针 | 调用 `Close` 停止全部监听、断开活动连接并等待协程退出，可重复调用 |
| error | error | 配置缺项返回 `ErrInvalidForwardConfig`；任一端口监听失败时回滚已开的监听并返回包装错误 |

### 业务流程
```ascii
对端 --> tailnet:47989 --> Forwarder --> 127.0.0.1:P'
对端 --> tailnet:47998 --> Forwarder --> 127.0.0.1:P'+9 (UDP)
```

## 控制端回环转发
### 功能描述
Moonlight 访问不了 tsnet 地址，控制端为每台远端设备在 IPv6 回环地址 `::1` 上开一组转发，用 `[::1]:<远端实际基准端口>` 启动 Moonlight。监听端口等于远端 Sunshine 实际使用的端口组 R（由会话申请响应的 `sunshine_actual_base_port` 给出）：R-5、R、R+21 转发到远端地址的 47984、47989、48010，R+9、R+10、R+11 转发到 47998、47999、48000（UDP）。R+1 不转发。

监听端口必须等于远端实际端口，因为 Sunshine 在 `/serverinfo` 的 `HttpsPort`、RTSP 地址与 RTSP SETUP 回复的 UDP 端口里上报的都是自己的实际端口，Moonlight 按上报的端口再次连接本机。监听在 `::1` 而不是 `127.0.0.1`，是因为两端的 Sunshine 通常选中同一个候选端口组，而本机 Sunshine 只监听 `127.0.0.1`，同号端口在 `::1` 上不冲突。决定见 `docs/decisions.md` 第 58 条。

> 作废（2026-12-10）：原方案在 `127.0.0.1` 上从 44989 起的候选端口组监听并持久化上次的回环基准端口，Moonlight 按远端上报的实际端口连回本机，配对第 5 步 HTTPS 握手失败。

### 接口信息
| 项 | 值 |
| --- | --- |
| 构造 | `func NewLoopbackManager(config LoopbackConfig) (*LoopbackManager, error)` |
| 开启 | `func (manager *LoopbackManager) Open(deviceID string, remoteAddress netip.Addr, remoteActualBase int) (LoopbackForward, error)` |
| Moonlight 地址 | `func (forward LoopbackForward) MoonlightAddress() string`，返回 `[::1]:<PortSet.Base>` |
| 关闭与查询 | `Close(deviceID)`、`CloseAll()`、`List()` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| deviceID | string | 是 | 非空 | 远端设备标识，同一设备只保留一组转发 |
| remoteAddress | netip.Addr | 是 | 有效地址 | 远端 tailnet IP 或局域网 IP |
| remoteActualBase | int | 是 | 1029 到 65514 | 远端 Sunshine 实际基准端口 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| DeviceID、RemoteAddress | 同入参 | - |
| PortSet | PortSet | 本机监听的端口组，等于远端实际端口组 |
| IsReused | bool | 设备已有地址与端口都相同的转发时为 true |
| error | error | 入参缺项为 `ErrInvalidForwardConfig`；端口超出范围为 `ErrBaseOutOfRange`；端口在 `::1` 上被占用（例如另一台实际端口相同的设备正在连接）为 `ErrLoopbackPortsInUse` |

同一设备再次 `Open`：地址与端口都不变时沿用现有转发；任一变化时先关闭旧转发再按新值重开。

## 转发行为
| 项 | 行为 |
| --- | --- |
| TCP | 每个连接单独拨号目标，双向复制；一方结束后半关闭另一方写入；目标不可达时关闭客户端连接 |
| UDP | 按客户端地址各开一个到目标的上游连接，回包写回该客户端；无数据超过空闲时间后回收会话，期间有任一方向数据则续期；本机套接字（监听与上游连接中的 `*net.UDPConn`）收发缓冲调到 4 MiB，超过系统上限时降到 1 MiB，tsnet 一侧的连接没有该接口，保持 netstack 默认 212 KiB |
| 关闭 | `Close` 关闭监听与全部活动连接，等待协程退出 |
| 附加延迟 | 本机回环实测中位附加延迟远低于 1 ms，测试上限 2 ms，见 `TestForward*MedianOverheadWithinBudget` |

## 测试
单元测试在 `packages/core/ports/*_test.go`，用例清单见 `test_cases/core/unit/ports_test_cases.md`，候选端口范围的回归用例见 `test_cases/core/regression/port-candidates-dynamic-range.md`。

测试约定：断言选中具体候选的用例用注入的假探测器判断空闲；回环转发用例先在运行时找出 `::1` 与 `127.0.0.1` 上都空闲的端口组；必须真实绑定的用例先在运行时找出空闲端口组再使用，不假设固定端口空闲；公共的标准端口组起点 `testFirstBase` 取 20000，低于全部系统动态端口段。

## RemoteAPIPort
`ports.RemoteAPIPort`（47980）是 DeskLink ConnectRPC 接口在被控端 tailnet 地址上的监听端口，固定不随 Sunshine 基准端口变化，控制端与手机端按这个端口连接。它不在 Sunshine 的端口组（TCP 47984、47989、47990、48010，UDP 47998 至 48000）内，也不在被控端候选基准端口 41989 到 43889 的范围内。
