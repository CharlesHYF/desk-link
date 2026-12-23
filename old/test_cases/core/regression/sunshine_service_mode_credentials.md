# Sunshine 服务模式启动前必须执行 --creds
## 背景
服务模式下 `Manager.launch` 直接进入 `startService`，跳过了 `writeCredentials`，`apps/` 下也没有其他位置执行 `sunshine <conf> --creds`，服务读取的状态文件里没有凭据。自动配对经 `callAdmin` 用 `desklink-instance.json` 的用户名和密码做 Basic 认证，Sunshine 不认这组凭据，管理接口全部被拒绝。修复后 `startService` 按 停止残留、执行 `--creds`、启动服务 的顺序执行。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | BinaryPath 非空时执行 --creds | 服务模式 Manager 带可执行文件路径调用 Start | 恰好一次 `<ConfigFile> --creds <用户名> <密码>` 调用；假 ServiceControl 在 stop 时替身调用记录数为 0，在 start 时为 1，即 --creds 发生在 stop 之后、start 之前 | TestServiceModeWritesConfigBeforeStartingService |
| R2 | --creds 失败不启动服务 | 替身对 --creds 返回非零退出码后调用 Start | 返回 ErrCredentialsFailed，错误信息不含密码；假 ServiceControl 只收到 stop；IsRunning 为 false；改回正常后可重新启动 | TestServiceModeDoesNotStartServiceWhenCredentialsFail |
| R3 | 清残留失败不执行 --creds | 假 Stop 返回错误后调用 Start | 返回 ErrServiceControlFailed，替身没有任何调用记录 | TestServiceModeSkipsCredentialsWhenStopResidueFails |
| R4 | BinaryPath 为空时跳过 --creds | 服务模式 Manager 不传 BinaryPath 调用 Start | 不执行 --creds，调用顺序 stop、start，服务正常启动 | TestServiceModeSkipsCredentialsWhenBinaryPathEmpty |
| R5 | 子进程模式不变 | 原有子进程用例 | 断言不改全部通过：先 --creds 再启动子进程 | TestStartRunsIsolatedLoopbackInstance、TestStartFailsWhenCredentialsCommandFails |

## 结论
服务模式的顺序固定为 探测端口、写配置、停止残留、执行 --creds、启动服务、健康检查；--creds 失败时 Manager 保持未运行并可重试，BinaryPath 为空时管理接口无法通过认证，调用方必须传入可执行文件路径。
