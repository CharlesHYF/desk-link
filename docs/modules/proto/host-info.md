# 设备信息接口（proto / HostInfoService）
> 模块职责：定义被控端设备信息与串流能力的 Protobuf 与 ConnectRPC 接口，并维护生成代码
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/proto（共享库，被 host-service 与桌面应用引用）
> 关联表：无
> 关联服务：host-service 后续实现服务端，控制端与将来的手机端调用
> 需求来源：docs/prd.md 3.15 手机控制端接口预留、3.6 串流与画质中的能力上报

## 当前状态
HostInfoService 的服务端已在 host-service 实现：提供者 `hostinfo.Provider` 返回设备名、系统、被控开关（开关持久化到数据目录，重启后保持）、显示器、编码器与 `active_display_id`，`permissions` 与 `features` 服务端尚未填充，始终为空或 UNSPECIFIED。显示器来自系统查询（`display.List`，每秒轮询并缓存，查询失败保留上一次结果），编码格式来自 Sunshine `/serverinfo`、分辨率帧率上限来自能力文件，`active_display_id` 为当前串流显示器。SessionService、ClipboardService、FileService、WakeService 的接口见 remote-api.md，本地接口见 local-api.md，手机端接入见 mobile-client.md。`active_display_id` 字段（编号 8）由服务端按当前会话与显示器缓存填充，空值条件见下表；控制端的画质计算见 `docs/modules/desktop/quality.md`。接口包名 `desklink.v1`，向后兼容只加不改。

## 目录结构
```text
packages/proto/
  buf.yaml                            模块、lint 与兼容性检查配置
  buf.gen.yaml                        代码生成配置，插件版本固定
  desklink/v1/*.proto                 接口定义，host_info、session、clipboard、file、wake、local
  gen/go/desklink/v1/                 Go 消息与 ConnectRPC 代码
  gen/ts/desklink/v1/                 TypeScript 消息代码
```

## GetHostInfo
### 功能描述
获取被控端当前的设备信息与串流能力快照。

### 接口信息
| 项 | 值 |
| --- | --- |
| 服务 | `desklink.v1.HostInfoService` |
| 方法 | `GetHostInfo`，一元调用 |
| 传输 | ConnectRPC，监听在被控端 tailnet 地址的 TCP 47980 上，鉴权见 remote-api.md |

### 入参要求
`GetHostInfoRequest` 没有字段。

### 返回
`GetHostInfoResponse.host_info` 为 `HostInfo`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| device_name | string | 设备名 |
| os | OperatingSystem | WINDOWS 或 MACOS，UNSPECIFIED 表示未知 |
| is_remote_control_allowed | bool | 是否允许被控 |
| permissions | HostPermissions | 屏幕录制与辅助功能的授权状态，取值 GRANTED、DENIED、NOT_REQUIRED（当前系统不需要该权限） |
| features | HostFeatures | 是否支持防窥、是否可代发唤醒包（网络唤醒与防窥推迟到后续版本，见 decisions.md 31，1.0 两项恒为 false） |
| displays | repeated Display | 每块显示器的编号、名称、是否主屏、原生模式、全部显示模式、最高刷新率、是否开启 HDR；来自系统显示器查询的缓存，首次查询完成前或一直查询失败时为空列表 |
| encoder | Encoder | 编码器支持的格式（H264、HEVC、AV1 及是否支持 10bit）与各分辨率下的最高帧率；格式来自 Sunshine `/serverinfo`，上限来自能力文件。不会为空：没有配置 Sunshine、Sunshine 没有运行或 `/serverinfo` 读取失败时格式只有 H264 且不支持 10bit，能力文件不可用时上限按 4K 60 fps 兜底 |
| active_display_id | string | 当前串流（会话中）或将要串流的显示器编号：会话中且串流显示器仍在显示器列表中时为该显示器，其余情况为主屏编号（没有标记主屏时取第一块），显示器列表为空时为空串 |

### 异常与错误码
| 错误码 | 触发条件 |
| --- | --- |
| `Unauthenticated` | 来源不是同账号，且没有携带有效的会话令牌 |
| `Internal` | 设备信息提供者读取失败 |

鉴权由 remote-api.md 的拦截器完成：同一 Tailscale 账号（WhoIs）或有效会话令牌即可调用。

## WatchHostInfo
### 功能描述
先推送一次当前信息，之后在显示器插拔或模式变化、HDR 开关、会话中切换显示器时推送更新后的完整快照。

### 接口信息
| 项 | 值 |
| --- | --- |
| 方法 | `WatchHostInfo`，服务端流 |

### 入参要求
`WatchHostInfoRequest` 没有字段。

### 返回
流中每条 `WatchHostInfoResponse.host_info` 都是完整 `HostInfo`，字段含义同 `GetHostInfo`；调用方用最新一条替换本地状态。

### 异常与错误码
错误码同 `GetHostInfo`，鉴权失败时流立即以 `Unauthenticated` 结束；调用方取消请求或连接断开时流结束，调用方按需重新订阅。变化通知合并：连续多次变化只保证最后一条快照到达。

## 生成代码
修改 `.proto` 后执行 `make proto` 重新生成，生成代码随提交；`make proto-check` 重新生成并确认提交的生成代码没有过期。生成代码不手改。

## 测试
接口定义本身由 `make proto-check`（lint 加生成代码一致性）保证。服务端行为的测试在 `apps/host-service/internal/remoteapi/hostinfo_service_test.go` 与 `auth_test.go`，用例见 `test_cases/host-service/unit/remote_api_test_cases.md`。
