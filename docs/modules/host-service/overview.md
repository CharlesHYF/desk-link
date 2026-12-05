# desk-link 后台服务总览（host-service）
> 模块职责：desk-link 后台服务进程的启动、运行与退出，启动并持有内嵌 tailnet 节点与本机 Sunshine，并启动 tailnet 接口与本地接口两个 ConnectRPC 服务，以及 Windows 服务运行方式
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：tailnet 节点来自 packages/core/tailnet，端口选择调用 packages/core/ports，ConnectRPC 接口见 docs/modules/proto/remote-api.md 与 local-api.md，Sunshine 实例管理见 docs/modules/core/sunshine.md，自动配对见 pairing.md，控制端连接见 connection.md
> 需求来源：docs/prd.md 3.0 整体架构中的 desk-link 服务、3.1 Windows 安装(服务启动类型自动)

## 当前状态
同一个二进制既能当被控端也能当控制端。启动时用标准基准端口推导端口组，创建并启动内嵌 tailnet 节点（见 docs/modules/core/tailnet.md），启动 tailnet 接口（节点 tailnet 地址上的 TCP 47980）与本地接口（127.0.0.1 随机端口，写 `local-api.json` 发现文件，同一端口提供 LocalService 与 ConnectionService），配置了 Sunshine 二进制时再启动本机 Sunshine，tailnet 进入 Running 后开始被控端端口转发，记录节点状态变化，之后阻塞到收到停止信号，退出前依次停接口、端口转发、Sunshine 与节点。剪贴板与文件通道、防窥与唤醒在后续任务接入，尚未实现。

## 目录结构
```text
apps/host-service/
  cmd/desk-link/main.go           进程入口，经 winservice.Run 解析默认配置，监听 SIGINT 与 SIGTERM 并调用 daemon.Run
  internal/daemon/daemon.go       服务运行主流程与 tailnet 节点接口
  internal/daemon/apiservers.go   启动与停止 tailnet 接口和本地接口，注册 ConnectionService 与会话结束处理
  internal/daemon/hoststream.go   被控端串流：启动 Sunshine、端口转发、配对提交器、证书指纹与关闭串流
  internal/remoteapi/             tailnet 接口：鉴权拦截器与各服务实现
  internal/localservice/          本地接口 LocalService 实现
  internal/connection/            本地接口 ConnectionService 实现，见 connection.md
  internal/pairing/               被控端自动配对提交器，见 pairing.md
  internal/session/               当前会话、令牌与租约回收
  internal/hostinfo/              设备信息快照、被控开关（持久化）与变化通知
  internal/daemon/options.go      数据目录、设备名等默认运行配置
  internal/daemon/daemon_test.go  运行主流程单元测试
  internal/daemon/options_test.go 默认运行配置单元测试
  internal/daemon/hoststream_test.go 被控端串流接线单元测试
  internal/winservice/winservice_windows.go       Windows 服务运行方式，向 SCM 报告状态
  internal/winservice/winservice_other.go         非 Windows 平台直接执行
  internal/winservice/winservice_windows_test.go  Windows 服务处理器测试
```

## 运行配置
### 功能描述
`daemon.DefaultOptions` 解析 tailnet 节点配置：

| 配置 | 来源 |
| --- | --- |
| 数据目录 | 环境变量 `DESKLINK_DATA_DIR`；否则 Windows 为 `%ProgramData%\DeskLink`，macOS 为 `/Library/Application Support/DeskLink`，其他系统为用户配置目录下的 `DeskLink` |
| tsnet 状态目录 | 数据目录下的 `tailnet` 子目录 |
| 设备名 | 环境变量 `DESKLINK_HOSTNAME`；为空时用电脑名 |
| tailnet 接口监听地址 | `:47980`（`ports.RemoteAPIPort`），在节点 tailnet 地址上监听 |
| 本地接口发现文件 | 数据目录下的 `local-api.json` |
| Sunshine 可执行文件 | 环境变量 `DESKLINK_SUNSHINE_BIN`（绝对路径），为空时不启动 Sunshine，`SubmitPairingPin` 保持返回 `Unimplemented`，与未接入前一致 |
| Sunshine 配置目录 | 数据目录下的 `sunshine` 子目录，必须满足 `sunshine.NewLayout` 的隔离要求（路径中有以 DeskLink 开头的目录名），用 `DESKLINK_DATA_DIR` 覆盖数据目录并要启动 Sunshine 时，路径里要带这样的目录名 |
| 控制端设备记录 | 数据目录下的 `connections.json`，为空时只保存在内存 |

macOS 系统目录需要 root 写权限，开发时用 `DESKLINK_DATA_DIR` 指向用户目录。

`Options` 中对应的字段是 `SunshineBinaryPath`、`SunshineConfigDir`、`ConnectionStatePath`；另有 `NewSunshine` 与 `StartHostForwarding` 两个注入点，为 nil 时分别创建真实的 Sunshine 子进程管理器与调用 `ports.StartHostForwarding`，测试用假实现替换。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/daemon` |
| 函数 | `func DefaultOptions() (Options, error)` |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 解析数据目录失败 | Windows 上 `ProgramData` 为空，或其他系统取不到用户配置目录 | 入口记录"解析 desk-link 运行配置失败"并以退出码 1 结束 |
| 读取电脑名失败 | 未设置 `DESKLINK_HOSTNAME` 且 `os.Hostname` 失败 | 同上 |

## 运行主流程
### 功能描述
`daemon.Run` 启动服务并阻塞到 ctx 取消，取消后依次停止接口、被控端端口转发、Sunshine 与 tailnet 节点，记录停止日志并返回 nil。入口把系统信号转换为 ctx 取消，并经 winservice.Run 调用 daemon.Run。tailnet 节点通过 `Options.NewTailnetNode` 注入，为 nil 时创建真实 tsnet 节点，测试传入假节点。

节点未登录时服务照常运行，状态停在 `needs-login`，等待界面调用登录。登录链接含一次性凭据，不写入日志。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func Run(ctx context.Context, logger *slog.Logger, options Options) error` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| ctx | context.Context | 是 | 不为 nil | 取消时服务退出 |
| logger | *slog.Logger | 是 | 不为 nil | 输出启动与停止日志，同时传给 tailnet 节点 |
| options | Options | 是 | TailnetConfig 的设备名与状态目录非空 | 运行配置，通常来自 `DefaultOptions` |

### 返回
| 情况 | 返回值 |
| --- | --- |
| ctx 被取消 | nil（节点停止失败只记录日志，不改变返回值） |
| 推导标准端口组失败 | 包装后的错误，文案"推导标准端口组失败" |
| 创建节点失败（含配置缺项） | 包装后的错误，文案"创建 tailnet 节点失败" |
| 启动节点失败 | 包装后的错误，文案"启动 tailnet 节点失败"，不调用 Stop |
| 订阅状态失败 | 包装后的错误，文案"订阅 tailnet 状态失败"，已启动的接口服务与节点会被停止 |
| 启动接口服务失败 | 包装后的错误，文案"启动接口服务失败"，节点会被停止 |

### 业务流程
```text
main
  |
  +-- winservice.Run("desk-link", run)
        |
        +-- run(ctx): DefaultOptions()     失败 --> 记录日志, 返回错误, 退出码 1
              |
              +-- signal.NotifyContext(ctx, SIGINT, SIGTERM)
              |
              +-- daemon.Run(ctx, logger, options)
                    |
                    +-- ports.DerivePortSet(StandardBase)  失败 --> 返回错误, 入口以退出码 1 结束
                    |
                    +-- 创建 tailnet 节点                  失败 --> 返回错误
                    |
                    +-- node.Start(ctx)                    失败 --> 返回错误
                    |
                    +-- defer node.Stop()
                    |
                    +-- newHostStream, defer stream.Stop()   先停转发再停 Sunshine
                    |
                    +-- startAPIServers: 节点实现 ServiceNode 时     失败 --> 返回错误, 节点被停止
                    |     会话管理器 SetEndHandler(关闭串流) + RunExpiryCheck(5 秒)
                    |     tailnet 接口 node.Listen(:47980), 注入配对提交器与证书指纹
                    |     本地接口 127.0.0.1:0 + 写 local-api.json, LocalService 与 ConnectionService 共用令牌
                    |     defer 先取消并等待两个服务退出, 再关闭 ConnectionService
                    |
                    +-- stream.Start(ctx): 配置了 Sunshine 二进制时启动 Sunshine, 失败只记录日志
                    |
                    +-- node.WatchState(ctx)               失败 --> 返回错误, 节点被停止
                    |
                    +-- 记录"desk-link 服务已启动"
                    |
                    +-- 记录状态事件直到 ctx 取消, 每个事件后检查是否可以开始端口转发
                    |     (事件流提前结束时继续等待 ctx 取消)
                    |
                    +-- 记录"desk-link 服务已停止" --> 返回 nil
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 推导标准端口组失败 | `ports.DerivePortSet` 返回错误，正常情况下不会发生 | `Run` 返回错误，入口记录"desk-link 服务异常退出"并以退出码 1 结束 |
| 创建或启动 tailnet 节点失败 | 配置缺项、状态目录不可写、tsnet 启动失败 | 同上 |

## 被控端串流
### 功能描述
`hostStream`（`internal/daemon/hoststream.go`）负责被控端串流的全部接线，没有配置 `SunshineBinaryPath` 时所有方法都不做任何事，配对提交器与证书指纹来源为 nil。

1. 启动：`Options.NewSunshine`（默认 `sunshine.NewManager`）按 `SunshineBinaryPath` 与 `SunshineConfigDir` 创建实例并 `Start`，得到 Sunshine 实际使用的端口组。创建或启动失败只记录错误日志，服务继续运行；此后配对返回 `Unavailable`，证书指纹为空，不会转发。
2. 转发：每收到一个 tailnet 状态事件，若 Sunshine 已启动且尚未转发，就调用 `GetStatus`；状态为 Running 且有 IPv4 地址时，调用 `ports.StartHostForwarding`，参数为节点 Transport、该 IPv4 地址与 Sunshine 实际端口组。启动转发失败只记录错误日志，下一个状态事件再重试。
3. 配对：`pairing.NewSubmitter` 的客户端来源每次从当前 Sunshine 实例取客户端（Sunshine 重启后端口会变），注入 `remoteapi.Dependencies.Pairing`。
4. 证书指纹：读取 Sunshine 配置目录里的证书，取第一张 CERTIFICATE 的 DER 计算 SHA-256，小写十六进制且没有分隔符，注入 `remoteapi.Dependencies.Certificate`，`RequestSession` 返回给控制端核对。读取失败只记录告警，响应里指纹为空。
5. 结束串流：daemon 给会话管理器注册结束处理函数，会话经 `EndSession`、租约过期回收或本机 `EndActiveSession` 结束时，在锁外各调用一次，请求 Sunshine `POST /api/apps/close`（`sunshine.Client.CloseApp`，5 秒超时），失败只记录日志。同一设备重连替换旧会话不触发。租约过期由 `RunExpiryCheck` 每 5 秒主动回收，不依赖下一次访问。
6. 退出：先关闭端口转发再停止 Sunshine（最多等待 15 秒），失败只记录日志。

### 返回与错误
| 情况 | 行为 |
| --- | --- |
| 没有配置 `DESKLINK_SUNSHINE_BIN` | 不启动 Sunshine 与转发，`SubmitPairingPin` 返回 `Unimplemented`，`certificate_fingerprint` 为空 |
| Sunshine 创建或启动失败 | 日志"创建 Sunshine 实例失败"或"启动 Sunshine 失败"，服务继续运行，`SubmitPairingPin` 返回 `Unavailable` |
| tailnet 未进入 Running 或没有 IPv4 地址 | 不转发，等待后续状态事件 |
| 启动转发失败 | 日志"启动被控端端口转发失败"，下一个状态事件重试 |
| CloseApp 失败或 Sunshine 不可用 | 日志告警，不影响会话结束 |

## 启动与停止顺序图
### 功能描述
下图是 `daemon.Run` 加入 Sunshine 与被控端转发后的启动和停止顺序，函数名与 `internal/daemon/daemon.go`、`hoststream.go` 一致。

```ascii
启动(自上而下)                                       停止(ctx 取消后, 自下而上)
+------------------------------+                     +------------------------------+
| createTailnetNode            |                     | 1. stopAPIServers            |
| node.Start                   |                     |    取消并等待两个接口服务    |
+------------------------------+                     +------------------------------+
               |                                                    ^
               v                                                    |
+------------------------------+                     +------------------------------+
| newHostStream                |                     | 2. stream.Stop               |
| (无 Sunshine 二进制则空操作) |                     |    先关转发, 再停 Sunshine   |
+------------------------------+                     +------------------------------+
               |                                                    ^
               v                                                    |
+------------------------------+                     +------------------------------+
| startAPIServers              |                     | 3. node.Stop                 |
| 注册会话结束处理 + 两个接口  |                     |    停止 tailnet 节点         |
+------------------------------+                     +------------------------------+
               |
               v
+------------------------------+
| stream.Start                 |
| 启动 Sunshine, 失败只记日志  |
+------------------------------+
               |
               v
+------------------------------+
| node.WatchState              |
| 事件循环 logTailnetEvents    |
+------------------------------+
               |
               | 每个状态事件
               v
+------------------------------+
| stream.HandleTailnetEvent    |
| Running 且有 IPv4 且未转发:  |
| ports.StartHostForwarding    |
+------------------------------+
```

## 本地接口的连接服务
本地接口的 mux 除 LocalService 外还注册 `connection.NewService`（见 connection.md）：`Peers` 为 tailnet 节点，`Loopback` 为 `ports.NewLoopbackManager`（传输层为同一节点），`StatePath` 为 `ConnectionStatePath`。两个服务共用同一个 `localapi.NewGuard` 令牌，无令牌或令牌错误一律被校验中间件拒绝（HTTP 401），请求不会进入服务。`ServiceNode` 因此包含 `connection.PeerDirectory` 与 `ports.Transport`。退出时本地接口服务停止后调用 `Service.Close` 结束进行中的连接并通知被控端，再关闭全部回环转发。

`LocalService.GetLocalStatus` 返回 `node.device_id`（本机 StableNodeID，未登录时为空），`ListPeerLinks` 的每条链路返回 `device_id`，供界面把设备与 ConnectionService 的 `device_id` 对应。

## Windows 服务运行方式
### 功能描述
安装器创建的 `desk-link` 服务由 SCM 启动。SCM 要求服务进程在启动后尽快调用 `StartServiceCtrlDispatcher` 并报告 running，否则安装最后一步"启动服务"会超时失败。`winservice.Run` 负责这件事：被 SCM 启动时按服务方式运行，否则直接以前台方式运行，所以同一个可执行文件既能被 SCM 托管，也能在命令行里调试。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/winservice` |
| 函数 | `func Run(name string, run func(ctx context.Context) error) error` |
| Windows 实现 | `winservice_windows.go`，基于 `golang.org/x/sys/windows/svc` |
| 其他平台实现 | `winservice_other.go`，直接执行 `run(context.Background())` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| name | string | 是 | 非空 | 服务名，当前为 `desk-link`；独占进程的服务 SCM 不校验它 |
| run | func(ctx context.Context) error | 是 | 不为 nil | 服务主流程，ctx 取消后应尽快返回 |

### 返回
| 情况 | 返回值 |
| --- | --- |
| 前台运行 | `run` 的返回值 |
| 服务方式运行并正常停止 | nil |
| 无法判断是否由 SCM 启动 | 错误"检测是否由服务控制管理器启动失败" |
| 与 SCM 通信失败 | 错误"以 Windows 服务方式运行失败" |

### 业务流程
```text
SCM 启动进程
  |
  +-- svc.IsWindowsService() == true --> svc.Run --> Execute
  |
  +-- svc.IsWindowsService() == false --> 直接 run(context.Background())   前台运行

Execute:
  上报 start-pending
  启动 goroutine 执行 run(ctx)
  上报 running，接受 Stop 与 Shutdown
  循环等待:
    Interrogate        --> 回报当前状态
    Stop 或 Shutdown   --> 上报 stop-pending(等待提示 30 秒) --> cancel ctx --> 等待 run 返回 --> 上报 stopped --> 退出码 0
    run 自行返回       --> 成功: 上报 stopped；失败: 以退出码 1 退出，由 SCM 记录
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| run 返回错误 | 主流程失败，含解析运行配置失败 | 不上报 stopped，以 Win32 退出码 1 退出，SCM 记录失败 |
| run 迟迟不返回 | 收到停止请求后 run 没有响应 ctx 取消 | 一直等待，由 SCM 在超时后强制结束进程 |

### 已知限制
- running 在 run 启动后立即上报，没有等 tailnet 节点与接口服务就绪，后续再评估是否增加就绪回调。
- 服务方式运行时进程没有控制台，当前日志写到 stderr 看不到，后续接入文件日志（`C:\ProgramData\DeskLink\logs`）后才能排查服务内部错误。

## 测试
单元测试在 `apps/host-service/internal/daemon/` 下的 `daemon_test.go`、`options_test.go`、`apiservers_test.go` 与 `hoststream_test.go`，以及 `apps/host-service/internal/winservice/winservice_windows_test.go`，用例清单见 `test_cases/host-service/unit/daemon_test_cases.md` 与 `test_cases/host-service/unit/winservice_test_cases.md`。接口服务的测试见 `remote_api_test_cases.md` 与 `local_api_test_cases.md`。Windows 服务处理器的测试只在 Windows 上编译。
