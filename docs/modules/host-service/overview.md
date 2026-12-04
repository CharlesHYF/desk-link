# desk-link 后台服务总览（host-service）
> 模块职责：desk-link 后台服务进程的启动、运行与退出骨架
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：后续接入 tsnet、ConnectRPC（packages/proto）与端口转发，端口选择调用 packages/core/ports
> 需求来源：docs/prd.md 3.0 整体架构中的 desk-link 服务

## 当前状态
只有进程骨架：启动时用标准基准端口推导端口组并记录日志，之后阻塞到收到停止信号。tsnet 组网、ConnectRPC 接口实现、端口转发、自动配对、剪贴板与文件通道、防窥与唤醒在后续任务接入，尚未实现。

## 目录结构
```text
apps/host-service/
  cmd/desk-link/main.go          进程入口，监听 SIGINT 与 SIGTERM 并调用 daemon.Run
  internal/daemon/daemon.go      服务运行主流程
  internal/daemon/daemon_test.go 运行主流程单元测试
```

## 运行主流程
### 功能描述
`daemon.Run` 启动服务并阻塞到 ctx 取消，取消后记录停止日志并返回 nil。入口把系统信号转换为 ctx 取消。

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
  +-- signal.NotifyContext(SIGINT, SIGTERM)
  |
  +-- daemon.Run(ctx, logger)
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

## 测试
单元测试在 `apps/host-service/internal/daemon/daemon_test.go`，用例清单见 `test_cases/host-service/unit/daemon_test_cases.md`。
