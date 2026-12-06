# desk-link 后台服务总览（host-service）
> 模块职责：desk-link 后台服务进程的启动、运行与退出，启动并持有内嵌 tailnet 节点
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：tailnet 节点来自 packages/core/tailnet，端口选择调用 packages/core/ports，后续接入 ConnectRPC（packages/proto）与端口转发
> 需求来源：docs/prd.md 3.0 整体架构中的 desk-link 服务

## 当前状态
启动时用标准基准端口推导端口组，创建并启动内嵌 tailnet 节点（见 docs/modules/core/tailnet.md），记录节点状态变化，之后阻塞到收到停止信号，退出前停止节点。ConnectRPC 接口实现、端口转发、自动配对、剪贴板与文件通道、防窥与唤醒在后续任务接入，尚未实现。

## 目录结构
```text
apps/host-service/
  cmd/desk-link/main.go           进程入口，按第一个参数分发子命令，无参数或 run 时调用 daemon.Run
  internal/daemon/daemon.go       服务运行主流程、tailnet 节点接口与应用包监视接口
  internal/daemon/options.go      数据目录、设备名与应用包监视等默认运行配置
  internal/daemon/daemon_test.go  运行主流程单元测试
  internal/daemon/options_test.go 默认运行配置单元测试
  internal/deploy/command.go      install、pause-watch、resume-watch 的参数解析、系统与权限校验
  internal/deploy/install.go      部署流程：校验应用包、清理残留、复制程序、写 plist、加载服务
  internal/deploy/pause.go        暂停与恢复应用包监视
  internal/appwatch/              应用包删除监视（见 appwatch.md）
  internal/cleanup/               卸载清理执行器（见 cleanup.md）
```

## 子命令
### 功能描述
`desk-link` 可执行文件按第一个参数分发子命令，桌面应用（`apps/desktop/internal/setup`）按本表调用，命令名与参数名不得改动。

| 子命令 | 参数 | 行为 | 退出码 |
| --- | --- | --- | --- |
| 无参数或 `run` | 无 | 运行后台服务，等价于 LaunchDaemon 的启动命令 | 正常停止 0，运行失败 1 |
| `version` | 无 | 向标准输出打印一行 `version.Get()` | 0 |
| `install` | `--app-bundle <路径>`（必填）、`--allow-missing-sunshine`（可选） | 部署后台服务，见下文"部署流程" | 成功 0，失败 1，参数错误 2 |
| `pause-watch` | `--minutes N`（默认 15，超过 30 按 30 处理） | 写入暂停监视标记，暂停期内不判定应用包被删除 | 成功 0，失败 1，参数错误 2 |
| `resume-watch` | 无 | 删除暂停监视标记 | 成功 0，失败 1，参数错误 2 |
| 其他 | 无 | 向标准错误打印用法 | 2 |

子命令分发与服务接入：

```ascii
+------------------------------+
| cmd/desk-link main.dispatch  |
+------------------------------+
    |                 |                        |
    | 无参数或 run    | version                | install / pause-watch / resume-watch
    v                 v                        v
+-------------+   +-------------------+   +----------------------+
| daemon.Run  |   | deploy.           |   | deploy.RunCommand    |
|             |   | WriteVersion      |   +----------------------+
+-------------+   +-------------------+       |        |
    |    |                                    |        | pause-watch / resume-watch
    |    +--> tailnet 节点                    |        v
    |                                         |   deploy.PauseWatch / ResumeWatch
    | goroutine                               |   (写入或删除 watch-pause.json)
    v                                         | install
AppWatch.Run = appwatch.Watcher               v
    |                                    deploy.Install
    | OnConfirmDelete
    v
cleanup.Run (非残留模式)
```

图注：左列是 LaunchDaemon 启动的常驻进程，AppWatch 只在已部署的服务程序中创建；右列是管理员权限下的一次性命令，`install` 会在发现旧残留时以残留模式调用 `cleanup.Run`。

`install`、`pause-watch`、`resume-watch` 先校验系统与权限再解析参数：非 macOS 返回"仅支持 macOS"，有效用户不是 root 返回"需要管理员权限"。`pause-watch` 与 `resume-watch` 供更新流程在替换应用包前后以管理员权限调用，更新器本身不在本模块范围。

### 部署流程
```ascii
+------------+   +------------+   +------------+   +------------+
| 1 校验应用 |-->| 2 检查     |-->| 3 清理残留 |-->| 4 bootout  |
| 包与载荷   |   | Sunshine   |   | (按需)     |   | 两个服务   |
+------------+   +------------+   +------------+   +------------+
                                                         |
+------------+   +------------+   +------------+         v
| 8 bootstrap|<--| 7 写安装   |<--| 6 写 plist |<--+------------+
| 两个服务   |   | 记录删标记 |   | 建目录     |   | 5 复制程序 |
+------------+   +------------+   +------------+   +------------+
```

1. 校验 `--app-bundle`：必须是绝对路径、以 `.app` 结尾；路径以 `/Volumes/` 开头或含 `/AppTranslocation/` 返回 `ErrBundleNotInstalled`（文案"请先把 DeskLink 拖进'应用程序'再打开"），避免 DMG 弹出或系统随机转移路径被误判为删除；`Contents/Info.plist` 的 `CFBundleIdentifier` 必须是 `com.desklink.app`，否则返回 `ErrBundleInvalid`。
2. 检查 `<应用包>/Contents/Resources/sunshine/`：缺失且未带 `--allow-missing-sunshine` 返回 `ErrSunshinePayloadMissing`；带该参数则记警告并跳过 Sunshine 的复制、plist 与加载。该检查放在停止旧服务之前，避免失败时已停掉正在运行的服务。
3. 残留检测：服务程序或 desk-link plist 缺失而数据目录或日志目录存在时，以残留模式调用 `cleanup.Run`；清理中的失败步骤只记警告，不阻止部署。
4. 对 Sunshine 与 desk-link 两个 label 执行 `launchctl bootout system/<label>`，未加载（退出码 3、5、113，或 stderr 含 Could not find、No such process）视为成功。
5. 复制 `HelperSource`（默认当前可执行文件，即应用包内的 desk-link）到 `HelperBinary`：先写同目录临时文件，权限 0755，所有者 root:wheel，再重命名。
6. 删除旧的 Sunshine 程序目录后复制应用包内的 sunshine 目录，保留文件权限与符号链接。
7. 创建日志目录与 Sunshine 配置目录，用 `macdeploy.BuildCorePlist` 与 `BuildSunshinePlist` 写入两个 plist（权限 0644，所有者 root:wheel）。
8. 写入安装记录（应用包路径、`version.Get()`、安装时间，跳过 Sunshine 时还写入 `isSunshineSkipped: true`，供 `macdeploy.QueryStatus` 不再要求 Sunshine plist 与服务），删除暂停标记，再依次 `launchctl bootstrap system <plist>`：先 Sunshine 后 desk-link。

任一步失败立即返回带"部署失败"前缀的中文错误，已复制的新文件保留，下次部署覆盖。覆盖安装（更新）走同一流程。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrUsage` | 未知子命令、缺少 `--app-bundle`、参数解析失败、多余位置参数 | 打印用法，退出码 2 |
| 仅支持 macOS | 非 darwin 系统执行部署子命令 | 退出码 1 |
| 需要管理员权限 | 有效用户不是 root | 退出码 1 |
| `ErrBundleNotInstalled` | 应用包在 `/Volumes/` 或 `/AppTranslocation/` 下 | 退出码 1，提示拖进"应用程序" |
| `ErrBundleInvalid` | 路径不是绝对 `.app` 路径，或 bundle id 不是 `com.desklink.app` | 退出码 1 |
| `ErrSunshinePayloadMissing` | 应用包缺少 sunshine 目录且未允许跳过 | 退出码 1，尚未停止旧服务 |
| 卸载旧服务失败 | bootout 返回"未加载"以外的错误 | 退出码 1，尚未复制文件 |
| 复制、写入或加载失败 | 磁盘、权限或 launchctl 错误 | 退出码 1，已复制的文件保留 |

## 运行配置
### 功能描述
`daemon.DefaultOptions` 解析 tailnet 节点配置：

| 配置 | 来源 |
| --- | --- |
| 数据目录 | 环境变量 `DESKLINK_DATA_DIR`；否则 Windows 为 `%ProgramData%\DeskLink`，macOS 为 `/Library/Application Support/DeskLink`，其他系统为用户配置目录下的 `DeskLink` |
| tsnet 状态目录 | 数据目录下的 `tailnet` 子目录 |
| 设备名 | 环境变量 `DESKLINK_HOSTNAME`；为空时用电脑名 |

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
`daemon.Run` 启动服务并阻塞到 ctx 取消，取消后等待应用包监视结束、停止 tailnet 节点、记录停止日志并返回 nil。入口把系统信号转换为 ctx 取消。tailnet 节点通过 `Options.NewTailnetNode` 注入，为 nil 时创建真实 tsnet 节点，测试传入假节点。

节点未登录时服务照常运行，状态停在 `needs-login`，等待界面调用登录。登录链接含一次性凭据，不写入日志。

应用包删除监视通过 `Options.AppWatch`（接口 `Run(ctx) error`）注入，为 nil 时不监视。`DefaultOptions` 在以下条件全部满足时创建 `appwatch.Watcher`，其 `OnConfirmDelete` 调用 `cleanup.Run`（非残留模式）：

- 系统是 macOS。
- `os.Executable()` 等于 `Layout.HelperBinary()`，即当前进程是已部署的服务程序。
- 未设置 `DESKLINK_DATA_DIR`。
- 未设置 `DESKLINK_DISABLE_APPWATCH=1`。

`Run` 与 tailnet 并行在独立 goroutine 中启动监视；监视返回错误只记日志，服务继续运行。清理流程最后的 `launchctl bootout` 会终止本进程；清理有失败项时不执行 bootout，服务继续运行，下次开机再判定。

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
| 订阅状态失败 | 包装后的错误，文案"订阅 tailnet 状态失败"，已启动的节点会被停止 |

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
        +-- node.WatchState(ctx)               失败 --> 返回错误, 节点被停止
        |
        +-- AppWatch 不为 nil --> goroutine 运行 AppWatch.Run(ctx)
        |                          返回错误只记日志, 服务继续运行
        |
        +-- 记录"desk-link 服务已启动"
        |
        +-- 记录状态事件直到 ctx 取消
        |     (事件流提前结束时继续等待 ctx 取消)
        |
        +-- 等待 AppWatch 结束
        |
        +-- 记录"desk-link 服务已停止" --> 返回 nil
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 推导标准端口组失败 | `ports.DerivePortSet` 返回错误，正常情况下不会发生 | `Run` 返回错误，入口记录"desk-link 服务异常退出"并以退出码 1 结束 |
| 创建或启动 tailnet 节点失败 | 配置缺项、状态目录不可写、tsnet 启动失败 | 同上 |
| 应用包监视返回错误 | 监视器内部错误，或卸载清理有失败步骤 | 记录"应用包监视异常退出，服务继续运行"，服务不退出 |
| 创建应用包监视失败 | `DefaultOptions` 创建监视器时布局或程序路径解析失败 | `DefaultOptions` 返回错误，入口退出码 1 |

## 测试
单元测试在 `apps/host-service/internal/daemon/daemon_test.go` 与 `options_test.go`，用例清单见 `test_cases/host-service/unit/daemon_test_cases.md`。部署子命令的测试在 `apps/host-service/internal/deploy/` 下的 `command_test.go`、`install_test.go`、`pause_test.go`，全部使用临时目录布局、假命令执行器与假 root 判定，用例清单见 `test_cases/host-service/unit/deploy_test_cases.md`。
