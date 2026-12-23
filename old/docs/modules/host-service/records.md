# 连接记录（records）
> 模块职责：保存本机每次连接申请（成功或失败）的记录，提供按方向与结果筛选的查询和一键清空，并在被控会话结束时补全时长与断开原因
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service（`internal/records`、`internal/localservice/records.go`），采集点在 `internal/remoteapi`、`internal/connection`、`internal/session`
> 关联表：无，记录保存在数据目录的 `connection-records.json`
> 关联服务：本地接口 `ListConnectionRecords`、`ClearConnectionRecords`（见 docs/modules/proto/local-api.md），被控侧采集见 docs/modules/proto/remote-api.md 的 RequestSession，控制侧采集见 connection.md
> 需求来源：docs/prd.md 3.7 被控端安全的连接记录

## 总览
```ascii
被控侧                                 控制侧
+----------------------+               +----------------------+
| remoteapi            |               | connection.Service   |
| RequestSession       |               | ConnectDevice        |
+----------------------+               +----------------------+
   | Append(成功/失败)                    | Append(成功/失败)
   | MarkRecord(会话,记录)                | 连接释放时 Finish
   v                                      v
+----------------------------------------------------------+
| records.Store                                            |
| <dataDir>/connection-records.json                        |
+----------------------------------------------------------+
   ^ Finish                               ^ List / Clear
   | session.Manager 结束处理函数         | localservice
```

- 被控侧：`RequestSession` 每次有效申请记一条 CONTROLLED 记录，成功的记录标记为进行中并经 `Manager.MarkRecord` 登记到会话；会话结束（远端 EndSession、租约过期、同设备替换、本机断开、关闭被控、服务退出）时，`session.Manager` 的结束处理函数调用 `Store.HandleSessionEnd` 补全记录。
- 控制侧：`ConnectDevice` 每次有效发起记一条 CONTROL 记录，成功的记录保存在连接对象上，连接释放时补全。
- 只存在本机，不上传；记录里没有连接码、密码、令牌、密钥的字段。

## 存储格式
文件为 JSON，整文件原子替换（同目录临时文件，写入、`chmod 0600`、`fsync` 后 `rename`，Windows 上改名被占用时最多重试 2 秒），目录权限 0700，权限与数据目录里其他设置文件一致：

```json
{
  "version": 1,
  "records": [
    {
      "record_id": "9f3c...",
      "started_at_unix_ms": 1786000000000,
      "direction": 2,
      "peer_name": "home-pc",
      "method": 1,
      "link": 1,
      "region_name": "",
      "duration_ms": 0,
      "is_in_progress": true,
      "result": 1,
      "end_reason": 0
    }
  ]
}
```

枚举按 `local.proto` 的数值保存，取值见 docs/modules/proto/local-api.md。`version` 不等于 1 按损坏处理。

## 保留策略
| 规则 | 说明 |
| --- | --- |
| 保留期限 | 常量 `MaxRecordAge`，180 天，开始时间早于它的记录在每次写入与启动加载时删除 |
| 保留条数 | 常量 `MaxRecordCount`，5000，清理期限之后仍超出时保留开始时间最新的 5000 条 |
| 清空 | `Clear()` 删除全部记录，PRD 只要求一键清空，不提供单条删除 |
| 排序 | `List` 按开始时间倒序，开始时间相同时后写入的在前 |

## 异常处理
| 场景 | 处理 |
| --- | --- |
| 文件不存在 | 从空列表开始 |
| 文件损坏（JSON 无法解析或版本不符） | 记录错误日志，文件改名为 `connection-records.json.corrupt` 保留，从空列表开始，服务启动不失败 |
| 文件无法读取（权限、是目录等） | `records.New` 返回错误，daemon 记录告警并改用内存存储，本次运行的记录不落盘，服务启动不失败 |
| 保存失败 | `Append`、`Finish`、`Clear` 返回错误，内存里的变更保留，调用方只记录日志，不影响连接结果 |
| 启动时残留进行中的记录 | 上次运行异常退出没有机会补全，加载时一律结束为 NETWORK_LOST，时长保持 0（结束时间未知） |
| 结束时记录已被清空或已过期 | `Finish` 返回 `ErrRecordNotFound`，会话结束处理函数忽略该错误 |

## 记录字段
| 字段 | 被控侧取值 | 控制侧取值 |
| --- | --- | --- |
| started_at_unix_ms | 失败为申请开始时刻，成功为会话建立时刻 | 同左 |
| direction | CONTROLLED | CONTROL |
| peer_name | 控制端上报的 `client_name`，为空时取来源 IP | 同账号取对端设备名，查找失败时取设备 ID；直连取对端 IP |
| method | 按 `auth_method`：同账号、临时码、固定密码 | 同账号连接为同账号，直连按 `auth_method` |
| link | 局域网入口为 LAN；tailnet 入口按链路快照取 DIRECT 或 RELAY，快照里找不到时为 UNSPECIFIED | 直连 IP 为 LAN；经 tailnet 按链路快照判定 |
| region_name | 中继时为区域名，其余为空 | 同左 |
| duration_ms | 会话结束时填写，失败与进行中为 0 | 同左 |
| is_in_progress | 成功且未结束为 true | 同左 |

缺少 `client_name` 或 `auth_method` 无效的申请不是有效的连接尝试，不记录；控制侧参数校验阶段的失败（`device_id` 为空、`peer_address` 不是 IP、凭据为空、指纹格式不对）同样不记录。

## 结果映射
被控侧按 `RequestSession` 返回的 Connect 错误码映射：

| 场景 | 错误码 | 结果 |
| --- | --- | --- |
| 成功 | 无 | SUCCESS |
| 临时码或固定密码不正确 | Unauthenticated | WRONG_PASSWORD |
| 本机用户拒绝、同账号核验不通过 | PermissionDenied | REJECTED |
| 本机确认超时 | DeadlineExceeded | TIMEOUT |
| 同来源输错过多、全局暂停 | ResourceExhausted | LOCKED |
| 被控开关关闭 | FailedPrecondition | PEER_UNAVAILABLE |
| 已被其他设备控制 | Aborted | PEER_UNAVAILABLE |
| Sunshine 或显示器不可用、其他内部错误 | Unavailable、InvalidArgument、Internal、Unimplemented 等 | PEER_UNAVAILABLE |

控制侧按 `ConnectFailure` 原因映射：

| 原因 | 结果 |
| --- | --- |
| ACCOUNT_MISMATCH | REJECTED |
| PAIRING_TIMEOUT | TIMEOUT |
| CREDENTIAL_REJECTED | 按错误码：Unauthenticated 为 WRONG_PASSWORD，ResourceExhausted 为 LOCKED，PermissionDenied 为 REJECTED，DeadlineExceeded 为 TIMEOUT |
| PEER_OFFLINE、REMOTE_CONTROL_DISABLED、PEER_BUSY、PEER_PERMISSION_MISSING、CERTIFICATE_UNVERIFIED、没有详情 | PEER_UNAVAILABLE |

## 断开原因映射
被控侧（`session.EndReason` 转换为 `ConnectionEndReason`）：

| 触发 | session.EndReason | 记录的断开原因 |
| --- | --- | --- |
| 控制端调用 EndSession | EndReasonControllerEnded | CONTROLLER_ENDED |
| 同一设备重连替换旧会话 | 替换处理函数，不经结束处理函数 | CONTROLLER_ENDED |
| 租约过期（`RunExpiryCheck` 或惰性回收） | EndReasonNetworkLost | NETWORK_LOST |
| 本机 `EndActiveSession` | EndReasonHostLocalEnded | HOST_LOCAL_ENDED |
| 服务退出 | EndReasonHostLocalEnded | HOST_LOCAL_ENDED |
| 被控开关关闭 | EndReasonRemoteControlDisabled | REMOTE_CONTROL_DISABLED |
| 未指定原因（`Manager.End`） | EndReasonUnspecified | HOST_LOCAL_ENDED |

控制侧（`releaseReason`）：

| 触发 | 断开原因 |
| --- | --- |
| 本机调用 EndConnection、重复连接先结束旧连接、服务关闭 | CONTROLLER_ENDED |
| 心跳返回令牌失效（Unauthenticated）或会话编号不匹配（PermissionDenied），即被控端已没有该会话 | HOST_LOCAL_ENDED |
| 心跳连续 3 次失败 | NETWORK_LOST |

控制端无法区分被控端是本机断开还是关闭了被控开关，所以统一记为 HOST_LOCAL_ENDED。

## 本机断开与被控开关
- `LocalService.EndActiveSession` 以 EndReasonHostLocalEnded 结束会话，成功后调用 `connectcode.Manager.RefreshCode`，该刷新经 `WatchConnectRequests` 推送 `is_state_changed`；没有会话仍返回 `NotFound`，不刷新临时码。
- 被控开关关闭由 `hostStream.HandleRemoteControlChanged` 落实：先以 EndReasonRemoteControlDisabled 结束当前会话（结束处理函数先补全记录，再请求 Sunshine 关闭串流并取消连接码配对），然后停止 tailnet 转发、局域网转发、局域网接口与 Sunshine 实例；重新开启时启动被挂起的 Sunshine 并恢复转发。开关保存后到会话结束只经过一次变化通知，测试要求 1 秒内。取舍见 docs/decisions.md 第 52 条。

## 依赖注入
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/records` |
| 构造 | `func New(options Options) (*Store, error)`，`Options` 含 `Path`（为空只在内存）、`Now`、`Logger` |
| 写入 | `Append(record) (recordID, error)`、`Finish(recordID, endedAt, reason) error` |
| 查询 | `List(filter Filter, limit int) []Record`，limit 小于等于 0 表示全部 |
| 清空 | `Clear() error` |
| 被控侧接口 | `remoteapi.ConnectionRecorder`，经 `remoteapi.WithRecording(handler, RecordingOptions)` 附加到请求上下文，`Links` 提供链路快照，`IsLANEntry` 为 true 时链路固定为 LAN |
| 控制侧接口 | `connection.ConnectionRecorder`，经 `connection.Options.Recorder` 注入，`Links` 提供链路快照 |
| daemon | `apiservers.go` 的 `getConnectionRecordsPath` 取 `Options.ConnectionStatePath` 所在目录下的 `connection-records.json`，没有配置设备记录文件时只保存在内存；`apiservers.go` 创建存储并注入两侧 |

## 测试
测试代码在 `apps/host-service/internal/records/store_test.go`、`internal/remoteapi/session_service_test.go`、`internal/connection/service_test.go`、`direct_test.go`、`heartbeat_test.go`、`internal/session/manager_test.go`、`internal/localservice/records_test.go`、`internal/daemon/hoststream_policy_test.go`、`lanapi_test.go`，用例清单见 `test_cases/host-service/unit/records_test_cases.md` 与 `host_security_test_cases.md`。

## 前端接入
桌面前端经 `/api/local` 代理调用 `ListConnectionRecords`、`ClearConnectionRecords` 与 `SetLANConnectAllowed`，枚举字符串转为界面类型 `ConnectionRecordRespVO`；`/records` 页面按方向与结果筛选，清空需二次确认，失败记录时长为空，进行中显示"进行中"。规则见 `docs/modules/desktop/overview.md` 的"连接记录页"。

## 数据流图
```text
被控侧采集点                                   控制侧采集点
+----------------------------+                 +----------------------------+
| remoteapi RequestSession   |                 | connection.Service         |
|                            |                 | ConnectDevice              |
+----------------------------+                 +----------------------------+
   | Append -> 记录编号                           | Append -> 记录编号
   | Manager.MarkRecord(会话编号, 记录编号)       | 连接释放时 Finish
   v                                              v
+----------------------------------------------------------------+
| records.Store                                                  |
| <数据目录>/connection-records.json                             |
+----------------------------------------------------------------+
   ^                                              |
   | HandleSessionEnd                             | List / Clear
   | HandleSessionReplaced                        v
+----------------------------+                 +----------------------------+
| session.Manager            |                 | LocalService               |
| 结束处理函数               |                 | ListConnectionRecords      |
+----------------------------+                 | ClearConnectionRecords     |
                                               +----------------------------+
                                                  |
                                                  | localproxy 转发 /api/local
                                                  v
                                               +----------------------------+
                                               | 前端连接记录页 Records     |
                                               | loadConnectionRecords      |
                                               | clearConnectionRecords     |
                                               +----------------------------+
```

- 被控侧 `Append` 失败只记 Warn 日志，不影响会话；会话在 `MarkRecord` 前已结束时，由 `RequestSession` 直接 `Finish`。
- 前端经桌面应用的 `localproxy` 同源转发调用本地接口，令牌只留在 Go 进程内，不经过 DeskService。
