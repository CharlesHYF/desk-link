# Sunshine 实例管理模块（sunshine）
> 模块职责：管理 DeskLink 自己的 Sunshine 实例：独立配置目录与凭据、写入配置、启动停止与健康检查，并提供调用 Sunshine 接口的客户端
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（共享库，被 host-service 引用）
> 关联表：无
> 关联服务：host-service 在启动 desk-link-sunshine 时调用 Manager，在自动配对与客户端管理时调用 Client
> 需求来源：docs/prd.md 3.1 组件隔离、3.4 自动配对、3.13 端口与网络、4 安全与隐私底线

## 总览
```ascii
+-------------+  Start/Stop/Health  +-----------+  spawn  +-------------------+
| host-service| ------------------> | Manager   | ------> | Sunshine 二进制   |
+-------------+                     +-----------+         | 127.0.0.1:P, P+1  |
       |                                  |               +-------------------+
       |  /serverinfo /api/pin            | 读写
       |  /api/clients/*                  v
       |                        +--------------------+
       +----> Client ---------> | DeskLink 配置目录  |
                                | sunshine.conf 等   |
                                +--------------------+
```

- 本模块不读写用户自己的 Sunshine：配置目录必须位于名称以 DeskLink 开头的目录之下，Sunshine 的全部状态文件都用该目录下的绝对路径，子进程的 HOME 与 XDG 目录也重定向到该目录。
- 本模块不按进程名查找或结束进程，只停止自己启动的子进程。
- 暂用上游 Sunshine 发行版二进制做集成，Sunshine 分支另立任务；二进制路径由调用方传入。

## 配置目录布局
### 功能描述
`NewLayout(configDir)` 校验目录并返回各文件的绝对路径。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/sunshine` |
| 函数 | `func NewLayout(configDir string) (Layout, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| configDir | string | 是 | 绝对路径；路径中至少有一级目录名以 `desklink` 开头（不区分大小写）；不含 `..` | Windows `C:\ProgramData\DeskLink\sunshine`，macOS `/Library/Application Support/DeskLink/sunshine` |

### 返回
| 方法 | 路径 | 说明 |
| --- | --- | --- |
| ConfigFile | `<dir>/sunshine.conf` | 启动 Sunshine 时作为位置参数传入 |
| StateFile | `<dir>/sunshine_state.json` | Sunshine 的 `file_state` 与 `credentials_file` |
| AppsFile | `<dir>/apps.json` | Sunshine 的 `file_apps` |
| KeyFile / CertFile | `<dir>/credentials/cakey.pem`、`cacert.pem` | Sunshine 的 `pkey` 与 `cert`，独立证书 |
| LogFile | `<dir>/sunshine.log` | Sunshine 的 `log_path` |
| InstanceFile | `<dir>/desklink-instance.json` | DeskLink 自己保存的 API 凭据与上次基准端口，权限 0600 |
| HomeDir | `<dir>/home` | 子进程的 HOME 与 XDG 目录 |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrConfigDirInvalid` | 目录为空、不是绝对路径、含 `..` 或路径中没有 DeskLink 目录 | 调用方修正配置，不启动 |

## 写入配置
### 功能描述
`Layout.WriteConfig(base)` 在配置目录写入 `sunshine.conf`，所有路径项写绝对路径。写入先写临时文件再重命名，文件权限 0600，目录权限 0700。

### 配置项
| 配置项 | 值 | 作用 |
| --- | --- | --- |
| `port` | 基准端口 P | prd 3.13，由端口选择结果决定 |
| `bind_address` | `127.0.0.1` | 只监听回环地址 |
| `address_family` | `ipv4` | 不监听 IPv6 |
| `origin_web_ui_allowed` | `pc` | 管理网页只接受本机来源 |
| `upnp` | `off` | 不向路由器映射端口 |
| `sunshine_name` | `DeskLink` | 与用户自己的 Sunshine 区分主机名 |
| `file_state`、`credentials_file`、`pkey`、`cert`、`log_path`、`file_apps` | 配置目录下的绝对路径 | 独立状态、凭据、证书、日志 |
| `output_name` | 显示器 ID，仅 `RenderConfigWithOutput` 的 outputName 非空时写入 | 指定串流的显示器，含换行返回 `ErrConfigDirInvalid` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| base | int | 是 | 1029 到 65514（`ports.DerivePortSet` 的范围） | 基准端口 |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ports.ErrBaseOutOfRange` | base 超出范围 | 包装返回，调用方用 `errors.Is` 判断 |
| `ErrConfigDirInvalid` | 配置路径含换行等无法写入配置的字符 | 同上 |

## 编码能力
### 功能描述
`ParseCodecModeSupport(mask)` 把 serverinfo 的 `ServerCodecModeSupport` 解析为 `[]CodecMode{Codec, Supports10Bit}`，Codec 取 `H.264`、`HEVC`、`AV1`，按此顺序排列。位定义按 moonlight-common-c：H264 为 0x1，HEVC 为 0x100，HEVC_MAIN10 为 0x200，AV1_MAIN8 为 0x10000，AV1_MAIN10 为 0x20000；4:4:4 位忽略；只有 MAIN10 位时也视为支持该格式；mask 为 0 返回空。

`ReadEncoderLimits(path)` 读取配置目录下的 `desklink-encoder-capabilities.json`（路径由 `Layout.EncoderCapabilityFile()` 给出），格式：

```text
{"version":1,"probed_at":"RFC3339","limits":[{"width":3840,"height":2160,"max_fps":120}]}
```

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrCapabilityUnavailable` | 文件不存在、JSON 损坏、version 不是 1、limits 为空或含 0 值 | 调用方按 4K 最高 60 fps 兜底并记录日志 |

## 切换输出显示器
### 功能描述
`Manager.SetOutputName(ctx, displayID)` 改写配置中的 `output_name`：Sunshine 运行中时先 `Stop` 再 `Start` 使其生效，未运行时只按上次端口重写配置，后续 `Start` 沿用该值。重启使用脱离调用方取消的 ctx（上限为停止与启动超时之和），新显示器启动失败时回滚为原显示器并再次启动；重启可能换端口组，调用方需读取 `PortSet`。取值格式与依据见 docs/modules/host-service/hostinfo.md 的调研依据。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrConfigDirInvalid` | displayID 含换行 | 不改配置，不重启 |
| 停止或启动失败 | 重启过程出错 | 包装返回，配置已保留新值 |

## 凭据
### 功能描述
`Layout.LoadOrCreateInstance()` 读取 `desklink-instance.json`，不存在时生成用户名 `desklink` 与 32 位随机十六进制密码并保存，之后复用。凭据只用于 DeskLink 访问本机 Sunshine 管理接口，不对外展示，不写入日志。

### 返回
| 字段 | 类型 | 说明 |
| --- | --- | --- |
| Username | string | 管理接口用户名 |
| Password | string | 管理接口密码 |
| LastBase | int | 上次成功启动使用的基准端口，0 表示没有记录 |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 包装后的 IO 或解析错误 | 文件无法读写、JSON 损坏、用户名或密码为空 | 返回错误，不覆盖损坏文件 |

## 启动、停止与健康检查
### 功能描述
`Manager` 管理一个 Sunshine 子进程。

### 接口信息
| 项 | 值 |
| --- | --- |
| 构造 | `func NewManager(options Options) (*Manager, error)` |
| 启动 | `func (manager *Manager) Start(ctx context.Context) (ports.PortSet, error)` |
| 停止 | `func (manager *Manager) Stop(ctx context.Context) error` |
| 健康检查 | `func (manager *Manager) CheckHealth(ctx context.Context) error` |
| 状态 | `func (manager *Manager) IsRunning() bool`、`PortSet() (ports.PortSet, bool)` |
| 客户端 | `func (manager *Manager) NewClient() (*Client, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| Options.BinaryPath | string | 是 | 绝对路径，文件存在且不是目录 | Sunshine 可执行文件 |
| Options.ConfigDir | string | 是 | 同配置目录布局 | 独立配置目录 |
| Options.StartTimeout | time.Duration | 否 | 默认 30 秒 | 等待健康检查通过的上限 |
| Options.StopTimeout | time.Duration | 否 | 默认 10 秒 | 等待进程退出的上限，超时强制结束 |
| Options.IsPortSetFree | func(ports.PortSet) bool | 否 | 默认 `IsPortSetFree` | 端口探测，测试时注入 |

### 业务流程
```ascii
Start(ctx)
  |
  +-- 已在运行 -----------------------------------------> ErrAlreadyRunning
  |
  +-- 创建配置目录，读取或生成凭据
  +-- ports.SelectPortSet(LastBase, IsPortSetFree) --失败--> 包装 ErrNoFreePortSet
  +-- WriteConfig(base)
  +-- 执行 `sunshine <conf> --creds <user> <pass>` --失败--> ErrCredentialsFailed
  +-- 启动 `sunshine <conf>`，环境重定向 HOME 与 XDG
  +-- 每 200 毫秒请求 /serverinfo
  |     +-- 返回 200 ---------------------------------> 记录 LastBase，返回端口组
  |     +-- 进程提前退出 -----------------------------> ErrProcessExited
  |     +-- 超过 StartTimeout 或 ctx 取消 ------------> 结束进程，ErrStartTimeout
```

- 启动命令的参数顺序固定为配置文件路径在前，`--creds <用户名> <密码>` 在后：Sunshine 遇到第一个 `--` 参数后把其余参数作为命令参数，配置文件必须先出现才能让 `--creds` 写入我们自己的凭据文件。
- `Stop`：Windows 直接结束进程；其他系统先发 SIGTERM，超过 StopTimeout 再强制结束。没有运行时返回 `ErrNotRunning`。
- `CheckHealth`：进程已退出返回 `ErrProcessExited`；`/serverinfo` 不通或状态码不是 200 返回 `ErrUnhealthy`。
- 端口探测 `IsPortSetFree`：对整组 TCP 在 127.0.0.1 上监听并尝试连接、对 UDP 在 127.0.0.1 上监听，任何一个失败即视为不空闲。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrBinaryInvalid` | 二进制路径为空、非绝对路径、不存在或是目录 | 构造 Manager 时返回 |
| `ErrAlreadyRunning` | 重复启动 | 调用方先 Stop |
| `ports.ErrNoFreePortSet` | 上次与全部候选端口组都不空闲 | 设置页提示"找不到可用端口"，本机不可被控 |
| `ErrCredentialsFailed` | `--creds` 命令失败，错误信息包含命令输出（不含密码） | 返回错误，不启动 |
| `ErrProcessExited` | 启动期间或健康检查时进程已退出 | 调用方记录日志并决定是否重启 |
| `ErrStartTimeout` | 超时内健康检查未通过 | 已结束子进程后返回 |
| `ErrNotRunning` | 未启动时 Stop | 调用方忽略或记录 |
| `ErrUnhealthy` | 健康检查请求失败或状态码非 200 | 调用方决定是否重启 |

## Sunshine 接口客户端
### 功能描述
`Client` 只访问本机回环地址上的 Sunshine：`/serverinfo` 走 `http://127.0.0.1:P`，管理接口走 `https://127.0.0.1:P+1` 并带 Basic 认证。管理接口的证书由 Sunshine 自签，客户端不关闭校验，而是核对服务端证书与配置目录里的 `cacert.pem` 完全一致。

### 接口信息
| 方法 | 对应接口 | 说明 |
| --- | --- | --- |
| `GetServerInfo(ctx) (ServerInfo, error)` | `GET /serverinfo` | 主机名、版本、编码能力位掩码、配对数、当前串流 |
| `ListPendingPairings(ctx) ([]PendingPairing, error)` | `GET /api/pin` | 待配对请求，取得 `pairing_id` |
| `SubmitPin(ctx, request SubmitPinRequest) error` | `POST /api/pin` | 提交 `pairing_id`、`pin`、`name` |
| `ListClients(ctx) ([]PairedClient, error)` | `GET /api/clients/list` | 已配对客户端 |
| `UnpairClient(ctx, uuid string) error` | `POST /api/clients/unpair` | 忘记一个客户端 |
| `UnpairAllClients(ctx) error` | `POST /api/clients/unpair-all` | 忘记全部客户端 |
| `CloseApp(ctx) error` | `POST /api/apps/close` | 结束正在进行的串流，不带请求体；会话结束时由 desk-link 服务调用，没有串流时 Sunshine 也返回成功 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| SubmitPinRequest.PairingID | string | 是 | 非空 | 来自 ListPendingPairings |
| SubmitPinRequest.PIN | string | 是 | 恰好 4 位数字 | Sunshine 要求 |
| SubmitPinRequest.Name | string | 是 | 1 到 128 字节 | 客户端名 |
| uuid | string | 是 | 非空 | 来自 ListClients |

### 返回
| 类型 | 字段 |
| --- | --- |
| ServerInfo | Hostname、AppVersion、UniqueID、HTTPSPort、ServerCodecModeSupport、MaxLumaPixelsHEVC、PairStatus、CurrentGame、State |
| PendingPairing | PairingID、Name |
| PairedClient | Name、UUID |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrInvalidPin` | PIN 不是 4 位数字 | 调用前拦截，不发请求 |
| `ErrInvalidArgument` | PairingID、Name、uuid 不合法 | 同上 |
| `ErrAPIRejected` | HTTP 状态码非 2xx，或响应体 `status` 为 false（`CloseApp` 同样沿用 `validateAdminStatus` 校验） | 包装接口路径与状态码，不含密码 |
| `ErrCertificateMismatch` | 管理接口证书与 `cacert.pem` 不一致，或证书文件不存在 | 视为不是我们的实例，拒绝请求 |

### 待实测
- `POST /api/apps/close` 的请求体与响应字段来自上游文档，`CloseApp` 不带请求体，只按状态码与 `status` 字段判定，发布 Sunshine 分支前用真实二进制验证会话结束后串流确实被关闭。
- 上游 Sunshine 当前版本 `GET /api/pin` 与 `/api/clients/list` 的响应字段名未能联网核对，客户端对 `GET /api/pin` 采用宽松解析：顶层数组，或对象中第一个元素带 `pairing_id` 的数组字段。发布 Sunshine 分支前用真实二进制跑一遍。
- `sunshine <conf> --creds <user> <pass>` 的参数顺序与 `bind_address`、`origin_web_ui_allowed` 的实际行为按上游文档与源码结构确定，同样需要真实二进制验证。

## 测试
单元测试在 `packages/core/sunshine/*_test.go`，用例清单见 `test_cases/core/unit/sunshine_test_cases.md`。启动与停止用测试二进制自身冒充 Sunshine（按 Sunshine 的命令行约定解析参数、在 P 与 P+1 上提供 `/serverinfo` 与管理接口），不依赖真实 Sunshine。
