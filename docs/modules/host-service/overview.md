# desk-link 后台服务总览（host-service）
> 模块职责：desk-link 后台服务进程的启动、运行与退出，启动并持有内嵌 tailnet 节点，并启动 tailnet 接口与本地接口两个 ConnectRPC 服务
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：tailnet 节点来自 packages/core/tailnet，端口选择调用 packages/core/ports，ConnectRPC 接口见 docs/modules/proto/remote-api.md 与 local-api.md，端口转发后续接入
> 需求来源：docs/prd.md 3.0 整体架构中的 desk-link 服务

## 当前状态
启动时用标准基准端口推导端口组，创建并启动内嵌 tailnet 节点（见 docs/modules/core/tailnet.md），启动 tailnet 接口（节点 tailnet 地址上的 TCP 47980）与本地接口（127.0.0.1 随机端口，写 `local-api.json` 发现文件），记录节点状态变化，之后阻塞到收到停止信号，退出前先停接口再停节点。端口转发、自动配对、剪贴板与文件通道、防窥与唤醒在后续任务接入，尚未实现。

## 目录结构
```text
apps/host-service/
  cmd/desk-link/main.go           进程入口，解析默认配置，监听 SIGINT 与 SIGTERM 并调用 daemon.Run
  internal/daemon/daemon.go       服务运行主流程与 tailnet 节点接口
  internal/daemon/apiservers.go   启动与停止 tailnet 接口和本地接口
  internal/remoteapi/             tailnet 接口：鉴权拦截器与各服务实现
  internal/localservice/          本地接口 LocalService 实现
  internal/session/               当前会话、令牌与租约回收
  internal/hostinfo/              设备信息快照、被控开关（持久化）与变化通知
  internal/daemon/options.go      数据目录、设备名等默认运行配置
  internal/daemon/daemon_test.go  运行主流程单元测试
  internal/daemon/options_test.go 默认运行配置单元测试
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

macOS 系统目录需要 root 写权限，开发时用 `DESKLINK_DATA_DIR` 指向用户目录。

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
`daemon.Run` 启动服务并阻塞到 ctx 取消，取消后停止 tailnet 节点、记录停止日志并返回 nil。入口把系统信号转换为 ctx 取消。tailnet 节点通过 `Options.NewTailnetNode` 注入，为 nil 时创建真实 tsnet 节点，测试传入假节点。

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
  +-- DefaultOptions()                     失败 --> 记录日志, 退出码 1
  |
  +-- signal.NotifyContext(SIGINT, SIGTERM)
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
        +-- startAPIServers: 节点实现 ServiceNode 时     失败 --> 返回错误, 节点被停止
        |     tailnet 接口 node.Listen(:47980)
        |     本地接口 127.0.0.1:0 + 写 local-api.json
        |     defer 先取消并等待两个服务退出
        |
        +-- node.WatchState(ctx)               失败 --> 返回错误, 节点被停止
        |
        +-- 记录"desk-link 服务已启动"
        |
        +-- 记录状态事件直到 ctx 取消
        |     (事件流提前结束时继续等待 ctx 取消)
        |
        +-- 记录"desk-link 服务已停止" --> 返回 nil
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 推导标准端口组失败 | `ports.DerivePortSet` 返回错误，正常情况下不会发生 | `Run` 返回错误，入口记录"desk-link 服务异常退出"并以退出码 1 结束 |
| 创建或启动 tailnet 节点失败 | 配置缺项、状态目录不可写、tsnet 启动失败 | 同上 |

## 测试
单元测试在 `apps/host-service/internal/daemon/` 下的 `daemon_test.go`、`options_test.go` 与 `apiservers_test.go`，用例清单见 `test_cases/host-service/unit/daemon_test_cases.md`。接口服务的测试见 `remote_api_test_cases.md` 与 `local_api_test_cases.md`。
