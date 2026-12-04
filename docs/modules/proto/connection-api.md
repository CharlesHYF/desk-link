# 控制端连接编排接口（proto / ConnectionService）
> 模块职责：定义控制端桌面界面调用本机 desk-link 服务发起连接、配对、断开与删除配对记录的 ConnectRPC 接口，并约定连接失败原因的返回方式
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/proto（接口定义）、packages/core/localapi（客户端）、apps/host-service（服务端实现，属后续任务）
> 关联表：无
> 关联服务：packages/core/tailnet（FindPeer、Dial）、packages/core/ports（回环转发）、SessionService（被控端会话与配对 PIN 提交）
> 需求来源：docs/prd.md 3.4 同账号连接、3.13 端口与网络

## 当前状态
接口定义、生成代码与带令牌的客户端 `localapi.NewConnectionClient` 已完成；服务端实现与业务流程属于后续任务，实现前对这四个方法调用只会得到 `Unimplemented`。接口包名 `desklink.v1`，向后兼容只加不改。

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
```

## 鉴权方式
`ConnectionService` 只在控制端本机回环地址上提供，与 `LocalService` 挂在同一个监听端口，经同一个 `Guard`（回环、Host、Origin、Bearer 令牌四层检查，见 `local-api.md`），共用本机访问令牌。令牌缺失或错误返回 HTTP 401，客户端表现为 `Unauthenticated`。

## 接口一览
所有方法在 `desklink.v1.ConnectionService` 下，均为一元调用。`device_id` 一律是对端的 Tailscale StableNodeID，取自 `LocalService.ListPeerLinks` 的 `device_id` 或 `tailnet.PeerInfo.DeviceID`。

| 方法 | 说明 |
| --- | --- |
| ConnectDevice | 向被控端申请会话并准备本机回环转发，返回 Moonlight 应连接的本机地址，尚未配对时同时生成 PIN |
| PairDevice | 把 ConnectDevice 生成的 PIN 交给被控端，由被控端代为提交给 Sunshine |
| EndConnection | 结束与指定设备的连接并释放回环转发，幂等 |
| ForgetPairing | 删除本机保存的该设备配对记录 |

## ConnectDevice
### 功能描述
发起一次连接。服务端查找对端、向被控端申请会话、为该设备准备本机回环转发，把 Moonlight 需要的地址与配对状态一次返回。同一设备已有回环转发时复用，`is_loopback_reused` 为 true。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |
| quality_preset | QualityPreset | 否 | 取值见 `session.proto`，UNSPECIFIED 由服务端取默认档 | 画质预设 |

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| session_id | string | 被控端返回的会话 ID |
| moonlight_address | string | 形如 `127.0.0.1:<回环基准端口>`，Moonlight 连接这个地址 |
| loopback_base_port | uint32 | 本机回环基准端口 |
| is_loopback_reused | bool | 复用了该设备已有的回环转发 |
| is_paired | bool | 本机与该设备已经配对过 |
| pairing_pin | string | 仅 `is_paired` 为 false 时有值，4 位数字，输入 Moonlight 的配对界面 |
| device_name | string | 对端设备显示名 |
| certificate_fingerprint | string | 被控端 Sunshine 证书指纹，Sunshine 接入前为空 |

## PairDevice
### 功能描述
把 ConnectDevice 生成的 PIN 交给被控端。用户在 Moonlight 输入 PIN 后调用，服务端经 `SessionService.SubmitPairingPin` 转交，等待配对完成。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空，且该设备有进行中的 ConnectDevice | 对端 StableNodeID |

### 返回
空消息，成功表示配对完成。

## EndConnection
### 功能描述
结束与指定设备的连接，结束被控端会话并释放本机回环转发。幂等：没有连接、已经结束或重复调用都返回成功。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |

### 返回
空消息。

## ForgetPairing
### 功能描述
删除本机保存的该设备配对记录，下次 ConnectDevice 时 `is_paired` 为 false 并重新生成 PIN。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| device_id | string | 是 | 非空 | 对端 StableNodeID |

### 返回
空消息。

## 错误码与 ConnectFailure 约定
### 功能描述
业务失败以 connect 错误返回，错误详情携带 `ConnectFailure`（`desklink.v1.ConnectFailure`），界面按 `reason` 显示文案，不解析错误信息字符串。入参错误、内部错误等与业务原因无关的失败不带 `ConnectFailure`。

### ConnectFailure 字段
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| reason | ConnectFailureReason | 失败原因 |
| busy_client_name | string | 仅 reason 为 `CONNECT_FAILURE_REASON_PEER_BUSY` 时有值，来自被控端 `SessionBusyDetail.active_client_name` |

### ConnectFailureReason 取值
| 取值 | 含义 | 建议的 connect 错误码 | 界面文案对应（PRD 3.4） |
| --- | --- | --- | --- |
| `CONNECT_FAILURE_REASON_UNSPECIFIED` | 未指定，不应出现在失败详情里 | - | - |
| `CONNECT_FAILURE_REASON_PEER_OFFLINE` | 对端设备不在线 | `Unavailable` | "设备不在线" |
| `CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED` | 被控端没有开启允许被远程控制 | `FailedPrecondition` | "没有开启允许被远程控制" |
| `CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH` | 不属于同一个 Tailscale 账号 | `PermissionDenied` | "不属于当前账号，请改用连接码连接" |
| `CONNECT_FAILURE_REASON_PEER_BUSY` | 被控端已有其他控制端在使用 | `Aborted` | "正在被 {busy_client_name} 控制" |
| `CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING` | 被控端缺少串流所需的系统权限 | `FailedPrecondition` | "对方缺少系统权限" |
| `CONNECT_FAILURE_REASON_PAIRING_TIMEOUT` | 配对 PIN 在时限内没有完成配对 | `DeadlineExceeded` | "配对超时，请重试" |

### 其他错误码
| 错误码 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `InvalidArgument` | device_id 为空 | 内部错误，不展示 |
| `NotFound` | 对端列表里没有该设备（`tailnet.ErrPeerNotFound`） | 界面刷新设备列表 |
| `Unauthenticated` | 本机访问令牌缺失或错误 | 重新读取发现文件 |
| `Unavailable` | tailnet 节点未启动 | 界面显示服务启动中并重试 |

### 被控端忙的传递路径
```ascii
被控端 RequestSession                控制端 ConnectDevice
  Aborted + SessionBusyDetail  --->    解析详情
  (active_client_name)                 返回 Aborted + ConnectFailure
                                       (PEER_BUSY, busy_client_name)
```

## 测试
客户端测试在 `packages/core/localapi/localapi_test.go`，用例清单见 `test_cases/core/unit/localapi_test_cases.md`（LP-022 至 LP-024）。接口方法的服务端行为测试随服务端实现任务补充。
