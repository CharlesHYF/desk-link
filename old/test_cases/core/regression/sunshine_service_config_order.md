# Sunshine 服务模式必须先写配置再启动服务

## 背景
安装与部署注册的 `desk-link-sunshine` 系统服务单独启动时没有 `sunshine.conf`，Sunshine 会用默认端口与用户自己的目录，违反独立实例的隔离要求。选定的模型是服务注册为手动启动，由 desk-link 选好端口、写好 `sunshine.conf` 后再启动服务。如果顺序反了，或配置写失败后仍然启动服务，服务会读到旧配置或缺失配置。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | 启动服务时配置已就绪 | 假 ServiceControl 在 Start 时读取 sunshine.conf | 文件已存在，`port` 等于端口探测结果，`bind_address` 为 127.0.0.1；调用顺序 stop、start | TestServiceModeWritesConfigBeforeStartingService |
| R2 | 写配置失败不启动服务 | 配置文件位置被目录占用后调用 Start | 返回错误，假 ServiceControl 没有收到任何调用 | TestServiceModeDoesNotStartServiceWhenWriteConfigFails |
| R3 | 清残留失败不启动服务 | 假 Stop 返回错误后调用 Start | 返回 ErrServiceControlFailed，只调用了 stop | TestServiceModeClearsResidueFailureBlocksStart |
| R4 | 健康检查超时不留下运行中的服务 | 假服务启动后不监听端口 | 返回 ErrStartTimeout 并调用了 stop | TestServiceModeHealthTimeoutStopsServiceAndExplainsLogs |
| R5 | 没有服务控制时行为不变 | 原有子进程用例 | 断言不改全部通过；BinaryPath 为空仍返回 ErrBinaryInvalid | manager_test.go 原有用例、TestNewManagerWithoutServiceControlStillRequiresBinary |

## 结论
服务模式的顺序固定为 探测端口、写配置、清残留、启动服务、健康检查；任何一步失败都不会进入后续步骤，超时与取消都会停止服务。
