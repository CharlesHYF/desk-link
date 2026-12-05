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
Moonlight 访问不了 tsnet 地址，控制端为每台远端设备在 127.0.0.1 开一组转发，用 `127.0.0.1:<回环基准端口>` 启动 Moonlight。回环端口组与 Sunshine 同偏移：回环 L-5、L、L+21 转发到远端 tailnet 地址的 47984、47989、48010，L+9、L+10、L+11 转发到 47998、47999、48000（UDP）。L+1 不转发，也不要求空闲。

候选回环基准端口从 44989 起每次加 100，共 20 个（到 46889），覆盖 44984 到 46910，与被控端候选不重叠且低于动态端口段 49152。优先沿用上次的基准端口，被占用时在候选中另找一组；探测空闲后绑定仍失败（被抢占）时排除该组并重选。已绑定的端口被自己的其他设备占用时视为不空闲，所以每台设备拿到不同的端口组。

### 接口信息
| 项 | 值 |
| --- | --- |
| 构造 | `func NewLoopbackManager(config LoopbackConfig) (*LoopbackManager, error)` |
| 开启 | `func (manager *LoopbackManager) Open(deviceID string, remoteAddress netip.Addr, previousBase int) (LoopbackForward, error)` |
| 关闭与查询 | `Close(deviceID)`、`CloseAll()`、`List()` |
| 候选 | `func LoopbackCandidateBases() []int`、`func SelectPortSetFrom(previousBase int, candidateBases []int, isFree func(PortSet) bool) (PortSet, error)` |
| 探测 | `func IsForwardPortSetFree(portSet PortSet) bool`，只检查需要转发的端口 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| deviceID | string | 是 | 非空 | 远端设备标识，同一设备只保留一组转发 |
| remoteAddress | netip.Addr | 是 | 有效地址 | 远端 tailnet IP |
| previousBase | int | 否 | 0 表示无记录 | 上次使用的回环基准端口，由调用方持久化 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| DeviceID、RemoteAddress | 同入参 | - |
| PortSet | PortSet | 回环端口组，`PortSet.Base` 即 Moonlight 使用的端口 |
| IsReused | bool | 是否沿用了 previousBase，供设置页"是否沿用上次"显示 |
| error | error | 入参缺项为 `ErrInvalidForwardConfig`；20 个候选都不可用为 `ErrNoFreePortSet` |

同一设备再次 `Open`：远端地址不变直接返回现有转发；地址变了先关闭旧转发，沿用它的回环端口重开，使 Moonlight 主机条目的端口不变。端口真正变化时，由调用方更新 Moonlight 主机条目地址（实机验证见 docs/prd.md 验收标准 14、15，本模块不涉及 Moonlight）。

## 转发行为
| 项 | 行为 |
| --- | --- |
| TCP | 每个连接单独拨号目标，双向复制；一方结束后半关闭另一方写入；目标不可达时关闭客户端连接 |
| UDP | 按客户端地址各开一个到目标的上游连接，回包写回该客户端；无数据超过空闲时间后回收会话，期间有任一方向数据则续期 |
| 关闭 | `Close` 关闭监听与全部活动连接，等待协程退出 |
| 附加延迟 | 本机回环实测中位附加延迟远低于 1 ms，测试上限 2 ms，见 `TestForward*MedianOverheadWithinBudget` |

## 测试
单元测试在 `packages/core/ports/*_test.go`，用例清单见 `test_cases/core/unit/ports_test_cases.md`，候选端口范围的回归用例见 `test_cases/core/regression/port-candidates-dynamic-range.md`。

测试约定：断言选中具体候选的用例用注入的假探测器判断空闲；必须真实绑定的用例先在运行时找出空闲端口组再使用，不假设固定端口空闲；公共的标准端口组起点 `testFirstBase` 取 20000，低于全部系统动态端口段。

## RemoteAPIPort
`ports.RemoteAPIPort`（47980）是 DeskLink ConnectRPC 接口在被控端 tailnet 地址上的监听端口，固定不随 Sunshine 基准端口变化，控制端与手机端按这个端口连接。它不在 Sunshine 的端口组（TCP 47984、47989、47990、48010，UDP 47998 至 48000）内，也不在候选基准端口 41989 到 46889 的范围内。
