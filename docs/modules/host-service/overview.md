# desk-link 后台服务总览（host-service）
> 模块职责：desk-link 后台服务进程的启动、运行与退出骨架，以及 Windows 服务运行方式
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：后续接入 tsnet、ConnectRPC（packages/proto）与端口转发，端口选择调用 packages/core/ports
> 需求来源：docs/prd.md 3.0 整体架构中的 desk-link 服务、3.1 Windows 安装（服务启动类型"自动"）

## 当前状态
只有进程骨架：启动时用标准基准端口推导端口组并记录日志，之后阻塞到收到停止信号。tsnet 组网、ConnectRPC 接口实现、端口转发、自动配对、剪贴板与文件通道、防窥与唤醒在后续任务接入，尚未实现。

## 目录结构
```text
apps/host-service/
  cmd/desk-link/main.go          进程入口，经 winservice.Run 调用 daemon.Run，并监听 SIGINT 与 SIGTERM
  internal/daemon/daemon.go      服务运行主流程
  internal/daemon/daemon_test.go 运行主流程单元测试
  internal/winservice/winservice_windows.go       Windows 服务运行方式，向 SCM 报告状态
  internal/winservice/winservice_other.go         非 Windows 平台直接执行
  internal/winservice/winservice_windows_test.go  Windows 服务处理器测试
```

## 运行主流程
### 功能描述
`daemon.Run` 启动服务并阻塞到 ctx 取消，取消后记录停止日志并返回 nil。入口把系统信号转换为 ctx 取消，并经 `winservice.Run` 调用它，前台运行的行为与此前一致。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/daemon` |
| 函数 | `func Run(ctx context.Context, logger *slog.Logger) error` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| ctx | context.Context | 是 | 不为 nil | 取消时服务退出 |
| logger | *slog.Logger | 是 | 不为 nil | 输出启动与停止日志 |

### 返回
| 情况 | 返回值 |
| --- | --- |
| ctx 被取消 | nil |
| 推导标准端口组失败 | 包装后的错误，文案"推导标准端口组失败" |

### 业务流程
```text
main
  |
  +-- winservice.Run("desk-link", run)
        |
        +-- run(ctx): signal.NotifyContext(ctx, SIGINT, SIGTERM) --> daemon.Run(ctx, logger)
              |
        +-- ports.DerivePortSet(StandardBase)  失败 --> 返回错误, 入口以退出码 1 结束
        |
        +-- 记录"desk-link 服务已启动"
        |
        +-- 阻塞到 ctx 取消
        |
        +-- 记录"desk-link 服务已停止" --> 返回 nil
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 推导标准端口组失败 | `ports.DerivePortSet` 返回错误，正常情况下不会发生 | `Run` 返回错误，入口记录"desk-link 服务异常退出"并以退出码 1 结束 |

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
| run 返回错误 | 主流程失败 | 不上报 stopped，以 Win32 退出码 1 退出，SCM 记录失败 |
| run 迟迟不返回 | 收到停止请求后 run 没有响应 ctx 取消 | 一直等待，由 SCM 在超时后强制结束进程 |

### 已知限制
- running 在 run 启动后立即上报，没有等 tsnet 等组件就绪，后续接入这些组件时再评估是否增加就绪回调。
- 服务方式运行时进程没有控制台，当前日志写到 stderr 看不到，后续接入文件日志（`C:\ProgramData\DeskLink\logs`）后才能排查服务内部错误。

## 测试
单元测试在 `apps/host-service/internal/daemon/daemon_test.go` 与 `apps/host-service/internal/winservice/winservice_windows_test.go`，用例清单见 `test_cases/host-service/unit/daemon_test_cases.md` 与 `test_cases/host-service/unit/winservice_test_cases.md`。Windows 服务处理器的测试只在 Windows 上编译。
