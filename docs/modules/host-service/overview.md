# desk-link 后台服务总览（host-service）
> 模块职责：desk-link 后台服务进程的启动、运行与退出，启动并持有内嵌 tailnet 节点与本机 Sunshine，并启动 tailnet 接口与本地接口两个 ConnectRPC 服务，转发剪贴板与文件传输，以及 Windows 服务运行方式
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：tailnet 节点来自 packages/core/tailnet，端口选择调用 packages/core/ports，ConnectRPC 接口见 docs/modules/proto/remote-api.md 与 local-api.md，Sunshine 实例管理见 docs/modules/core/sunshine.md，自动配对见 pairing.md，控制端连接见 connection.md，连接码与固定密码见 connect-code.md，剪贴板与文件转发见 clipboard-sync.md
> 需求来源：docs/prd.md 3.0 整体架构中的 desk-link 服务、3.1 Windows 安装(服务启动类型自动)

## 当前状态
同一个二进制既能当被控端也能当控制端。启动时用标准基准端口推导端口组，创建并启动内嵌 tailnet 节点（见 docs/modules/core/tailnet.md），启动 tailnet 接口（节点 tailnet 地址上的 TCP 47980）与本地接口（127.0.0.1 随机端口，写 `local-api.json` 发现文件，同一端口提供 LocalService 与 ConnectionService），配置了 Sunshine 二进制时再启动本机 Sunshine，tailnet 进入 Running 后开始被控端端口转发，记录节点状态变化，之后阻塞到收到停止信号，退出前依次停接口、端口转发、Sunshine 与节点。剪贴板同步与文件上传已接入：被控端文件接收器 `internal/filerecv`、tailnet 接口的 FileService 与 ClipboardService 处理器、剪贴板转发中枢 `internal/clipboardsync`、本地接口 LocalTransferService（`internal/localtransfer`）与控制端文件转发都已接入 daemon，本地接口同一端口同时提供 LocalService、ConnectionService 与 LocalTransferService，详见 clipboard-sync.md。防窥与唤醒在后续任务接入，尚未实现。

## 目录结构
```text
apps/host-service/
  cmd/desk-link/main.go           进程入口，按第一个参数分发子命令，无参数或 run 时经 winservice.Run 调用 daemon.Run
  internal/daemon/daemon.go       服务运行主流程、tailnet 节点接口与应用包监视接口
  internal/daemon/apiservers.go   启动与停止 tailnet 接口和本地接口，注册 ConnectionService、LocalTransferService 与会话结束处理
  internal/daemon/hoststream.go   被控端串流：启动 Sunshine、端口转发、配对提交器、证书指纹与关闭串流
  internal/daemon/hoststream_pairing.go 会话配对记录器：记录提交 PIN 新增的配对 UUID
  internal/daemon/revocable_pairings.go 待取消配对记录：把连接码会话新增的配对 UUID 保存到数据目录
  internal/remoteapi/             tailnet 接口：鉴权拦截器与各服务实现
  internal/localservice/          本地接口 LocalService 实现
  internal/connection/            本地接口 ConnectionService 实现，见 connection.md
  internal/pairing/               被控端自动配对提交器，见 pairing.md
  internal/connectcode/           临时连接码、固定密码、输错锁定与本机确认，见 connect-code.md
  internal/filerecv/              被控端文件接收器：接收目录记录与上传写盘，见 file-receive.md
  internal/clipboardsync/         剪贴板转发中枢与控制角色的 Sync 流控制器，见 clipboard-sync.md
  internal/localtransfer/         本地接口 LocalTransferService 实现，见 clipboard-sync.md
  internal/session/               当前会话、令牌与租约回收
  internal/hostinfo/              设备信息快照、被控开关（持久化）、显示器与编码能力轮询、切换显示器，见 hostinfo.md
  internal/daemon/options.go      数据目录、设备名、接口地址与应用包监视等默认运行配置
  internal/daemon/daemon_test.go  运行主流程单元测试
  internal/daemon/options_test.go 默认运行配置单元测试
  internal/daemon/hoststream_test.go 被控端串流接线单元测试
  internal/deploy/command.go      install、pause-watch、resume-watch 的参数解析、系统与权限校验
  internal/deploy/install.go      部署流程：校验应用包、清理残留、复制程序、写 plist、加载服务
  internal/deploy/pause.go        暂停与恢复应用包监视
  internal/appwatch/              应用包删除监视（见 appwatch.md）
  internal/cleanup/               卸载清理执行器（见 cleanup.md）
  internal/winservice/winservice_windows.go       Windows 服务运行方式，向 SCM 报告状态
  internal/winservice/winservice_other.go         非 Windows 平台直接执行
  internal/winservice/winservice_windows_test.go  Windows 服务处理器测试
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
2. 检查 `<应用包>/Contents/Resources/Sunshine.app`（目录）：缺失且未带 `--allow-missing-sunshine` 返回 `ErrSunshinePayloadMissing`；带该参数则记警告并跳过 Sunshine 的复制、plist 与加载。随后确认其 `Contents/MacOS/<macdeploy.SunshineExecutableName>` 存在；不存在时用 `plutil -extract CFBundleExecutable raw -o - <Info.plist>` 解析实际文件名并改用它生成 plist，仍找不到返回 `ErrSunshineExecutableMissing`。以上检查都放在停止旧服务之前，避免失败时已停掉正在运行的服务。
3. 残留检测：服务程序或 desk-link plist 缺失而数据目录或日志目录存在时，以残留模式调用 `cleanup.Run`；清理中的失败步骤只记警告，不阻止部署。
4. 对 Sunshine 与 desk-link 两个 label 执行 `launchctl bootout system/<label>`，未加载（退出码 3、5、113，或 stderr 含 Could not find、No such process）视为成功。
5. 复制 `HelperSource`（默认当前可执行文件，即应用包内的 desk-link）到 `HelperBinary`：先写同目录临时文件，权限 0755，所有者 root:wheel，再重命名。
6. 删除旧的 `<DataDir>/bin` 后把应用包内的 Sunshine.app 整包复制到 `<DataDir>/bin/Sunshine.app`，保留文件权限、符号链接（`Frameworks` 相对链接）与 `_CodeSignature` 目录结构，不得改动包内任何文件，否则签名失效。
7. 创建日志目录与 Sunshine 配置目录，用 `macdeploy.BuildCorePlist` 与 `BuildSunshinePlist` 写入两个 plist（权限 0644，所有者 root:wheel）；Sunshine plist 的 `RunAtLoad` 与 `KeepAlive` 为 false。
8. 写入安装记录（应用包路径、`version.Get()`、安装时间，跳过 Sunshine 时还写入 `isSunshineSkipped: true`，供 `macdeploy.QueryStatus` 不再要求 Sunshine plist 与服务），删除暂停标记，再依次 `launchctl bootstrap system <plist>`：先 Sunshine 后 desk-link；Sunshine 只加载不启动，由 desk-link 写好配置后启停。

任一步失败立即返回带"部署失败"前缀的中文错误，已复制的新文件保留，下次部署覆盖。覆盖安装（更新）走同一流程。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrUsage` | 未知子命令、缺少 `--app-bundle`、参数解析失败、多余位置参数 | 打印用法，退出码 2 |
| 仅支持 macOS | 非 darwin 系统执行部署子命令 | 退出码 1 |
| 需要管理员权限 | 有效用户不是 root | 退出码 1 |
| `ErrBundleNotInstalled` | 应用包在 `/Volumes/` 或 `/AppTranslocation/` 下 | 退出码 1，提示拖进"应用程序" |
| `ErrBundleInvalid` | 路径不是绝对 `.app` 路径，或 bundle id 不是 `com.desklink.app` | 退出码 1 |
| `ErrSunshinePayloadMissing` | 应用包缺少 `Contents/Resources/Sunshine.app`（不存在或不是目录）且未允许跳过 | 退出码 1，尚未停止旧服务 |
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
| tailnet 接口监听地址 | `:47980`（`ports.RemoteAPIPort`），在节点 tailnet 地址上监听 |
| 本地接口发现文件 | 数据目录下的 `local-api.json` |
| Sunshine 可执行文件与启动模式 | 按"Sunshine 定位规则与启动模式"小节的优先级定位：环境变量 `DESKLINK_SUNSHINE_BIN` 为开发覆盖，其余按平台自动定位内置 Sunshine；都找不到时不启动 Sunshine，`SubmitPairingPin` 保持返回 `Unimplemented`，与未接入前一致 |
| Sunshine 配置目录 | 数据目录下的 `sunshine` 子目录，必须满足 `sunshine.NewLayout` 的隔离要求（路径中有以 DeskLink 开头的目录名），用 `DESKLINK_DATA_DIR` 覆盖数据目录并要启动 Sunshine 时，路径里要带这样的目录名 |
| 控制端设备记录 | 数据目录下的 `connections.json`，为空时只保存在内存 |

macOS 系统目录需要 root 写权限，开发时用 `DESKLINK_DATA_DIR` 指向用户目录。

日志位置：run 模式（无参数或 `run`）经 `logging.OpenLogger` 把日志只写入轮转文件 `desk-link.log`，目录由 `daemon.GetLogDir` 解析：Windows 为 `C:\ProgramData\DeskLink\logs`，macOS 为 `/Library/Logs/DeskLink`（与 plist 中 core.log 同目录），设置 `DESKLINK_DATA_DIR` 时为其下 `logs`。单文件 5 MiB、保留 3 个备份；打开失败时降级为只写 stderr 并记录警告。`version`、`install` 等子命令只写 stderr。详见 `docs/modules/core/logging.md`。

`Options` 中对应的字段是 `SunshineBinaryPath`、`SunshineServiceControl`、`SunshineConfigDir`、`SunshineConfigFile`、`ConnectionStatePath`；另有 `NewSunshine` 与 `StartHostForwarding` 两个注入点，为 nil 时分别创建真实的 Sunshine 子进程管理器与调用 `ports.StartHostForwarding`，测试用假实现替换。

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
`daemon.Run` 启动服务并阻塞到 ctx 取消，取消后先等待应用包监视结束，再依次停止接口、被控端端口转发、Sunshine，最后停止 tailnet 节点，记录停止日志并返回 nil。入口把系统信号转换为 ctx 取消，并经 winservice.Run 调用 daemon.Run。tailnet 节点通过 `Options.NewTailnetNode` 注入，为 nil 时创建真实 tsnet 节点，测试传入假节点。

启动 tailnet 接口前创建设备信息提供者：先同步刷新一次显示器与编码能力，再随服务 ctx 启动轮询（显示器每 1 秒，编码能力每 30 秒），配置了 Sunshine 时把切换器作为会话操作器传给 tailnet 接口，细节见 hostinfo.md。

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
| 订阅状态失败 | 包装后的错误，文案"订阅 tailnet 状态失败"，已启动的接口服务与节点会被停止 |
| 启动接口服务失败 | 包装后的错误，文案"启动接口服务失败"，节点会被停止 |

### 业务流程
```text
main
  |
  +-- slog.SetDefault(logger), 创建 SIGINT 与 SIGTERM 信号 ctx
  |
  +-- dispatch(ctx, logger, args)
        |
        +-- 子命令 version, install, pause-watch, resume-watch --> deploy 处理, 返回对应退出码
        |
        +-- 其他子命令 --> 打印用法, 退出码 2
        |
        +-- 无参数或 run: runDaemon --> winservice.Run("desk-link", run)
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
                          +-- AppWatch 不为 nil --> goroutine 运行 AppWatch.Run(ctx)
                          |                          返回错误只记日志, 服务继续运行
                          |
                          +-- 记录"desk-link 服务已启动"
                          |
                          +-- 记录状态事件直到 ctx 取消, 每个事件后检查是否可以开始端口转发
                          |     (事件流提前结束时继续等待 ctx 取消)
                          |
                          +-- 记录"desk-link 服务已停止" --> 返回 nil
                          |
                          +-- 返回时 defer 先等待 AppWatch 结束, 再停止接口、端口转发、Sunshine 与 tailnet 节点
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 推导标准端口组失败 | `ports.DerivePortSet` 返回错误，正常情况下不会发生 | `Run` 返回错误，入口记录"desk-link 服务异常退出"并以退出码 1 结束 |
| 创建或启动 tailnet 节点失败 | 配置缺项、状态目录不可写、tsnet 启动失败 | 同上 |
| 应用包监视返回错误 | 监视器内部错误，或卸载清理有失败步骤 | 记录"应用包监视异常退出，服务继续运行"，服务不退出 |
| 创建应用包监视失败 | `DefaultOptions` 创建监视器时布局或程序路径解析失败 | `DefaultOptions` 返回错误，入口退出码 1 |

## 被控端串流
### 功能描述
`hostStream`（`internal/daemon/hoststream.go`）负责被控端串流的全部接线，没有配置 `SunshineBinaryPath` 时所有方法都不做任何事，配对提交器与证书指纹来源为 nil。

1. 启动：`Options.NewSunshine`（默认 `sunshine.NewManager`）按 `SunshineBinaryPath` 与 `SunshineConfigDir` 创建实例并 `Start`，得到 Sunshine 实际使用的端口组。创建或启动失败只记录错误日志，服务继续运行；此后配对返回 `Unavailable`，证书指纹为空，不会转发。
2. 转发：Sunshine 启动后、每个 tailnet 状态事件后、被控开关变化后各重新判定一次（`reconcileForwarding`）。被控开关关闭时 tailnet 转发与局域网转发都关闭，不在任何网卡上监听 Sunshine 标准端口；开关开启时，状态为 Running 且有 IPv4 地址就调用 `ports.StartHostForwarding`，参数为节点 Transport、该 IPv4 地址与 Sunshine 实际端口组，启动失败只记录错误日志，下一次判定再重试。局域网转发（`ports.StartLANForwarding`）在 tailnet 要求登录时一律开启，已登录时由 `IsLANForwardingEnabled`（允许局域网连接码连接）决定，启动中的过渡状态不改变现有转发。
3. 配对：`pairing.NewSubmitter` 的客户端来源每次从当前 Sunshine 实例取客户端（Sunshine 重启后端口会变），注入 `remoteapi.Dependencies.Pairing`。
4. 证书指纹：读取 Sunshine 配置目录里的证书，取第一张 CERTIFICATE 的 DER 计算 SHA-256，小写十六进制且没有分隔符，注入 `remoteapi.Dependencies.Certificate`，`RequestSession` 返回给控制端核对。读取失败只记录告警，响应里指纹为空。
5. 结束串流：daemon 给会话管理器注册结束处理函数，会话经 `EndSession`、租约过期回收或本机 `EndActiveSession` 结束时，在锁外各调用一次，请求 Sunshine `POST /api/apps/close`（`sunshine.Client.CloseApp`，5 秒超时），连接码与固定密码建立的会话还取消该会话提交 PIN 后新增的配对（`sessionPairingTracker` 对比提交前后的 `ListClients`，按 UUID 调用 `UnpairClient`，不按客户端名取消），失败只记录日志。取消配对后控制端不能绕过 `RequestSession` 直接用 Moonlight 连接，必须重新校验并配对；同账号会话保留配对。待取消的 UUID 在提交 PIN 后立即写入 `Options.RevocablePairingsPath`（数据目录下 `revocable-pairings.json`，权限 0600，为空时只保存在内存），取消成功后删除记录。同一设备重连替换旧会话不触发结束处理，改为触发替换处理函数（`SetReplaceHandler`），把旧连接码会话新增的配对并入新会话，新会话结束时一并取消。租约过期由 `RunExpiryCheck` 每 5 秒主动回收，不依赖下一次访问。
6. 启动只清理记录里的残留配对：Sunshine 就绪后、对外提供服务前，按 `revocable-pairings.json` 里的 UUID 取消仍存在的配对并删除记录，取消失败的记录保留；不取消记录之外的配对，因为控制端把已配对标记持久化在本地，取消全部配对会让同账号设备每次连接被 Sunshine 拒绝。记录文件损坏时改名为 `.corrupt` 保留，不取消任何配对。
7. 退出：接口服务停止后先结束进行中的会话（触发上述结束处理取消该会话新增的配对），再在停止转发与 Sunshine 前按记录清扫一次。
7. 退出：先关闭 tailnet 转发与局域网转发再停止 Sunshine（最多等待 15 秒），失败只记录日志。

### Sunshine 定位规则与启动模式
`resolveSunshineLaunch(goos, 当前程序路径, 环境变量读取, 文件存在检查, 可执行文件解析, macdeploy.Layout, logger)` 是纯函数，`DefaultOptions` 用真实参数调用，结果写入 `Options.SunshineBinaryPath` 与 `Options.SunshineServiceControl`。按下列优先级取第一个命中的规则：

| 优先级 | 条件 | 启动模式 | BinaryPath |
| --- | --- | --- | --- |
| 1 | `DESKLINK_SUNSHINE_BIN` 非空 | 子进程（开发覆盖） | 该环境变量的值 |
| 2 | darwin，当前程序等于 `layout.HelperBinary()`，且 `layout.SunshineAppBundle()` 能解析出可执行文件 | 服务，`sunshine.NewLaunchdServiceControl(com.desklink.sunshine, layout.SunshinePlist())` | `<layout.SunshineAppBundle()>/Contents/MacOS/<解析出的名称>` |
| 3 | darwin，当前程序位于 `<X>.app/Contents/Resources/desk-link`，且 `<X>.app/Contents/Resources/Sunshine.app` 能解析出可执行文件 | 子进程（开发直接运行应用包内服务） | `<X>.app/Contents/Resources/Sunshine.app/Contents/MacOS/<解析出的名称>` |
| 4 | windows，`<当前程序目录>\sunshine\sunshine.exe` 存在 | 服务，`sunshine.NewWindowsServiceControl("desk-link-sunshine")` | 该 `sunshine.exe` |
| 5 | 以上都不满足 | 不启用 | 空，记录一条 Warn 日志，写明系统、当前程序与查过的路径；自动配对保持 `Unimplemented` |

可执行文件解析：规则 2 与 3 的 `resolveExecutable` 在生产环境调用 `macdeploy.ResolveSunshineExecutable`（`macdeploy.ExecRunner`，超时 5 秒），与部署流程 `internal/deploy` 共用同一个函数，先取约定名称 `sunshine`，不存在时读取 `Info.plist` 的 `CFBundleExecutable`，daemon 不再写死默认名。解析失败记录一条 Warn 日志并继续后续规则，规则 5 的日志写明查过的路径，已部署规则记录 `layout.SunshineBinary()`，应用包内规则记录 `Sunshine.app` 路径。

服务名 `desk-link-sunshine` 在 daemon 包内定义常量，与安装器的 `ServiceSunshineName` 保持一致，host-service 不引用 `apps/installer`。`hostStream.isEnabled` 仍以 `SunshineBinaryPath` 非空判断。

服务模式下 Sunshine 由系统服务拉起，读取的 `sunshine.conf` 必须就是 desk-link 写入的那份，所以 `SunshineConfigDir`（数据目录下的 `sunshine`）要与部署侧一致：macOS 部署等于 `macdeploy.Layout.SunshineConfigDir()`（`/Library/Application Support/DeskLink/sunshine`），Windows 的状态与凭据目录等于 `%ProgramData%\DeskLink\sunshine`，而 `sunshine.conf` 由 `SunshineConfigFile` 指向 `<sunshine.exe 目录>\config\sunshine.conf`。设置 `DESKLINK_DATA_DIR` 会改变该目录，只用于开发的子进程模式。

Windows 的 sunshinesvc 不转交服务参数，Sunshine 无参数时读取 `<sunshine.exe 目录>\config\sunshine.conf`，所以规则 4 的定位结果带 `ConfigFile`（`sunshineLaunch.ConfigFile`）；其余状态与凭据文件仍在 `%ProgramData%\DeskLink\sunshine`。`ConfigFile` 经 `daemon.Options.SunshineConfigFile` 与 `sunshine.Options.ConfigFile` 传给 Manager，由 `hostStream.createInstance` 接线；macOS 与环境变量覆盖的子进程模式该值为空，行为不变。

### 返回与错误
| 情况 | 行为 |
| --- | --- |
| 没有定位到 Sunshine（环境变量为空且平台规则都不满足） | 日志告警并写明查过的路径，不启动 Sunshine 与转发，`SubmitPairingPin` 返回 `Unimplemented`，`certificate_fingerprint` 为空 |
| Sunshine 创建或启动失败 | 日志"创建 Sunshine 实例失败"或"启动 Sunshine 失败"，服务继续运行，`SubmitPairingPin` 返回 `Unavailable` |
| tailnet 未进入 Running 或没有 IPv4 地址 | 不转发，等待后续状态事件 |
| 启动转发失败 | 日志"启动被控端端口转发失败"，下一个状态事件重试 |
| CloseApp 失败或 Sunshine 不可用 | 日志告警，不影响会话结束 |

## macOS 采集进程与权限检查

core 按已登记的 Aqua 主控台用户启动 Sunshine。core 保持 system LaunchDaemon 职责，权限检查、采集、事件投递由 `gui/<UID>/com.desklink.sunshine` 内的实际 Sunshine 执行。core 将 GUI 会话变化、被控开关、权限检查请求和退出放到同一串行协调流程。没登录、注销或切换到其他用户时，暂停被控接入，关闭转发，结束当前被控会话并停止该实例，控制端功能和 tailnet 节点继续运行。UID 校验与迁移规则见 `docs/modules/core/macdeploy.md` 的"Sunshine 用户会话部署"。

已鉴权的本地权限请求可以启动三分钟的临时检查。关闭引导、显式取消、超过检查期限、用户会话离开或 core 退出时停止该临时实例。检查期间 Sunshine 只监听 127.0.0.1，禁止建立被控会话和局域网或 tailnet 串流转发，保持被控设置不变。普通读状态不启动 Sunshine 或 core。显示器或编码能力更新不改变检查期限。用户确认启用被控后，只有同一实例就绪且待撤销的临时配对逐一核实取消后，才启用远端接入和转发。撤销失败保留记录，接入关闭直到复核成功；设置从开启变为关闭时结束会话、停转发并停实例。普通打开恢复由 core 的统一激活入口负责，权限接口不触发或替代明确退出后的认证恢复。

Sunshine 管理 HTTPS 可达只说明可以检查权限。转发和接受新会话还要求当前活跃采集进程的必要可验证项已通过、服务端口健康且处于已确认的运行代次。当前代次在屏幕权限状态变化后报告需要重启，等待 Sunshine 自行切换 PID，或根据已认证的显式请求停止并重启自有实例。复核新活动 PID 和真实 GET 结果后才开放连接。权限撤销或查询失效时撤回接入就绪状态，不继续使用已失效的通过结果。

启动目标同时绑定已登记 UID、固定签名程序绝对路径、固定隔离配置绝对路径与启动身份。维护 Sunshine 在权限满足时会 fork 并由原进程保留为 supervisor，子进程可能进入不同进程组。跟踪 launchd job、父子进程关系与进程身份，补查重挂后仍匹配 UID、程序路径及配置参数的自有进程。先停止接入与转发，再停止 GUI job 及核实的自有实例，逐一核验 PID/启动时间已消失，未完成则返回错误并保留待停止实例。不得用全局 Sunshine 进程名选择停止目标。升级与清理也使用相同归属规则，更新本机别处安装的程序不在此流程内。依据为审定 Sunshine `89be477e` 的 `src/platform/macos/misc.mm:554`--`:609`。

已审定的 `89be477e` 开发产物提供两个权限接口。真实申请验收需核对系统条目为 Sunshine、POST 后复查、采集首帧、键盘鼠标和滚轮。该提交的 `src/main.cpp:151`--`:169` 表明禁用托盘时不执行主线程事件循环，`src/confighttp.cpp:2155`--`:2179` 的请求没有显式切换到主线程。完成真实无托盘申请前，记录申请已发起、未授权或不可用等实际状态；如果实验显示请求不工作，保留失败证据并评审 Sunshine 上游修改，不重新打开业务通知或假定系统已经授权。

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

## 剪贴板与文件传输
剪贴板转发见 `clipboard-sync.md`，文件接收见 `file-receive.md`，接口见 `docs/modules/proto/local-transfer.md` 与 `remote-api.md`，端到端数据流图见 `docs/diagrams/clipboard-file.drawio`。
```ascii
+----------------------+                +-------------------+                         +--------------------+
| 本地接口 127.0.0.1   | 剪贴板、上传   | clipboardsync     | ServeRemote、Receiver   | tailnet 接口 47980 |
| LocalTransferService |<-------------->| Hub 与 Controller |<----------------------->| ClipboardService   |
| localtransfer        | 接收目录读写   | filerecv 接收器   | Controller 打开 Sync    | FileService        |
+----------------------+                +-------------------+                         +--------------------+
```

## 测试
单元测试在 `apps/host-service/internal/daemon/` 下的 `daemon_test.go`、`options_test.go`、`apiservers_test.go` 与 `hoststream_test.go`，以及 `apps/host-service/internal/winservice/winservice_windows_test.go`，用例清单见 `test_cases/host-service/unit/daemon_test_cases.md` 与 `test_cases/host-service/unit/winservice_test_cases.md`。接口服务的测试见 `remote_api_test_cases.md` 与 `local_api_test_cases.md`。Windows 服务处理器的测试只在 Windows 上编译。部署子命令的测试在 `apps/host-service/internal/deploy/` 下的 `command_test.go`、`install_test.go`、`pause_test.go`，全部使用临时目录布局、假命令执行器与假 root 判定，用例清单见 `test_cases/host-service/unit/deploy_test_cases.md`。

### Sunshine 定位决策流程图（M1 集成 T6）
下图对应 `resolveSunshineLaunch` 的优先级判断，条件与表格一致，取舍见 docs/decisions.md 第 29 条。

```ascii
+------------------------------------+         +----------------------+
| DESKLINK_SUNSHINE_BIN 非空         | --是--> | 子进程模式(开发覆盖) |
+------------------------------------+         +----------------------+
                   | 否
                   v
+------------------------------------+         +---------------------------------------+
| darwin 且程序为 HelperBinary       |         | 服务模式 com.desklink.sunshine        |
| 且 DataDir/bin 下 Sunshine.app     | --是--> | BinaryPath 为解析出的可执行文件       |
| 能解析出可执行文件                 |         +---------------------------------------+
+------------------------------------+
                   | 否
                   v
+------------------------------------+         +-------------------------+
| darwin 且程序在应用包的            |         | 子进程模式(开发直接运行 |
| Resources/desk-link 且包内         | --是--> | 应用包内 Sunshine.app)  |
| Sunshine.app 能解析出可执行文件    |         +-------------------------+
+------------------------------------+
                   | 否
                   v
+------------------------------------+         +-----------------------------+
| windows 且程序目录下               |         | 服务模式 desk-link-sunshine |
| sunshine\sunshine.exe 存在         | --是--> | BinaryPath 为该 sunshine.exe|
+------------------------------------+         +-----------------------------+
                   | 否
                   v
+------------------------------------+
| 不启用 Sunshine，记录 Warn         |
| 自动配对保持 Unimplemented         |
+------------------------------------+
```
