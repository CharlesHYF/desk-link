# Sunshine 实例管理单元测试用例
> 被测代码：`packages/core/sunshine/*.go`，测试代码：`packages/core/sunshine/*_test.go`
> 执行命令：`cd packages/core && go test ./sunshine -race -v`
> 替身说明：启动与停止类用例用测试二进制自身冒充 Sunshine（`fakesunshine_test.go`），按 `sunshine <配置文件> [--creds 用户名 密码]` 解析参数，在配置的 bind_address 的 port 与 port+1 上提供 serverinfo 与管理接口

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| SUN-001 | P0 | 配置目录位于 DeskLink 目录下 | - | `<tmp>/DeskLink/sunshine`、`desklink`、`DeskLink-data` | 创建成功，目录被清理为规范路径 | 与预计一致 | Pass | TestNewLayout |
| SUN-002 | P0 | 拒绝用户自己的 Sunshine 目录 | - | `<tmp>/.config/sunshine`、`<tmp>/Sunshine/config` | 返回 ErrConfigDirInvalid | 与预计一致 | Pass | 不读写用户自己的 Sunshine |
| SUN-003 | P1 | 拒绝空、相对、含 .. 的目录 | - | `""`、`DeskLink/sunshine`、`.../DeskLink/../sunshine` | 返回 ErrConfigDirInvalid | 与预计一致 | Pass | 异常 |
| SUN-004 | P1 | Windows 风格路径判定 | - | `C:\ProgramData\DeskLink\sunshine` | 识别为 DeskLink 目录；`C:\Program Files\Sunshine\config` 不是；含 .. 被识别 | 与预计一致 | Pass | TestHasInstanceSegmentAcceptsWindowsPath |
| SUN-005 | P0 | 各状态文件都在配置目录内且是绝对路径 | - | 标准配置目录 | 配置、状态、应用列表、证书、日志、实例、HOME 路径均以配置目录为前缀 | 与预计一致 | Pass | 独立配置与证书 |
| SUN-006 | P0 | 渲染配置写入 port 与回环限制 | - | base = 48989 | 含 `port = 48989`、`bind_address = 127.0.0.1`、`address_family = ipv4`、`origin_web_ui_allowed = pc`、`upnp = off`，不含 0.0.0.0 | 与预计一致 | Pass | prd 3.1、3.13、4 |
| SUN-007 | P0 | 渲染配置路径项为绝对路径 | - | base = 48989 | `file_state`、`credentials_file`、`pkey`、`cert`、`log_path`、`file_apps` 均为配置目录下路径 | 与预计一致 | Pass | 状态不落到用户目录 |
| SUN-008 | P1 | 基准端口越界 | - | base = 0、1028、65515 | 返回 ports.ErrBaseOutOfRange | 与预计一致 | Pass | 边界 |
| SUN-009 | P2 | 路径含换行 | 配置目录含换行 | base = 48989 | 返回 ErrConfigDirInvalid | 与预计一致 | Pass | 防止注入配置项 |
| SUN-010 | P0 | 写入配置创建目录并原子替换 | - | 先写 48989 再写 49089 | 配置为 49089；无 .part 残留；证书目录与 HOME 目录存在；文件权限 0600 | 与预计一致 | Pass | Windows 不校验权限 |
| SUN-011 | P1 | 端口非法时不写文件 | - | base = 80 | 返回 ErrBaseOutOfRange，配置文件不存在 | 与预计一致 | Pass | 异常 |
| SUN-012 | P0 | 首次生成凭据并复用 | 实例文件不存在 | 连续读取两次 | 用户名 desklink，密码 32 位十六进制，两次相同，权限 0600 | 与预计一致 | Pass | 独立凭据 |
| SUN-013 | P1 | 不同实例密码不同 | - | 两个配置目录 | 密码不相同 | 与预计一致 | Pass | 随机性 |
| SUN-014 | P1 | 保存上次基准端口 | - | LastBase = 49189 | 重新读取后端口与密码保持 | 与预计一致 | Pass | - |
| SUN-015 | P1 | 实例文件损坏 | 文件内容为损坏 JSON、缺用户名、缺密码、空文件、类型错误、数组、只有端口 | 读取实例 | 返回错误且文件内容不被覆盖 | 与预计一致 | Pass | 异常 |
| SUN-016 | P1 | 端口组空闲 | 候选端口空闲 | 整组端口 | 返回 true | 与预计一致 | Pass | - |
| SUN-017 | P0 | 端口组中有端口被占用 | 回环 TCP、通配地址 TCP、回环 UDP 分别被占用 | 整组端口 | 返回 false，释放后恢复 true | 与预计一致 | Pass | 通配地址占用靠连接探测覆盖 |
| SUN-018 | P0 | 获取 serverinfo | 测试服务端返回 Sunshine 形态 XML | GET /serverinfo | 解析主机名、版本、编码位掩码、配对状态等字段 | 与预计一致 | Pass | prd 3.6 |
| SUN-019 | P1 | serverinfo 失败 | HTTP 500、XML 状态码 404、非 XML | GET /serverinfo | 返回错误；前两种为 ErrAPIRejected | 与预计一致 | Pass | 异常 |
| SUN-020 | P1 | serverinfo 连接失败与取消 | 服务端已关闭；服务端挂起且 ctx 超时 | GET /serverinfo | 返回错误；超时为 context.DeadlineExceeded | 与预计一致 | Pass | 异常 |
| SUN-021 | P0 | 提交 PIN 的请求内容 | HTTPS 测试服务端 | PairingID、PIN 0427、名称含中文 | POST /api/pin，JSON 含 pairing_id、pin、name，带 Basic 认证 | 与预计一致 | Pass | prd 3.4 |
| SUN-022 | P0 | 提交 PIN 参数校验 | - | PIN 3 位、5 位、含字母、为空、带换行；PairingID 空；名称空、129 字节、43 个汉字 | 返回 ErrInvalidPin 或 ErrInvalidArgument，不发送请求 | 与预计一致 | Pass | 异常 |
| SUN-023 | P1 | 提交 PIN 边界 | - | 名称 1 字节、128 字节、42 个汉字 | 提交成功 | 与预计一致 | Pass | 边界 |
| SUN-024 | P0 | 接口拒绝 | 状态码 400、401；响应 status 为 false、"false"、"False" | 提交 PIN | 返回 ErrAPIRejected，错误信息含状态码或原因，不含密码 | 与预计一致 | Pass | 异常 |
| SUN-025 | P1 | 成功响应的 status 变体 | status 为 true、"true"、缺省、空体、非 JSON | 忘记全部客户端 | 视为成功 | 与预计一致 | Pass | 响应字段未能联网核对，见模块文档待实测 |
| SUN-026 | P0 | 获取待配对请求 | 响应为真实格式单个请求、旧请求在前新请求在后的两个请求、空数组 | GET /api/pin | 按响应顺序取出 id 与 name；`{"pairings":[]}` 返回空列表 | 与预计一致 | Pass | TestListPendingPairings，契约为 `{"pairings":[{"id","name"}]}` |
| SUN-027 | P0 | 待配对响应不符合契约 | 空体、非法 JSON、非 JSON、缺 pairings、pairings 为 null 或非数组、顶层数组、旧字段 pairing_id、元素缺 id | GET /api/pin | 均返回 ErrUnexpectedResponse，不返回列表，也不是 ErrAPIRejected | 与预计一致 | Pass | TestListPendingPairingsRejectsUnexpectedResponses，异常 |
| SUN-027A | P0 | 待配对请求被接口拒绝 | 业务 status 为 false、字符串 false、状态码 401、500 | GET /api/pin | 均返回 ErrAPIRejected，不返回列表 | 与预计一致 | Pass | TestListPendingPairingsReportsAPIRejection，异常 |
| SUN-028 | P0 | 获取已配对客户端 | 响应含两个客户端 | GET /api/clients/list | 返回名称与 uuid；空列表返回空 | 与预计一致 | Pass | - |
| SUN-029 | P0 | 忘记一个与全部客户端 | - | uuid = u-1；全部 | POST /api/clients/unpair 带 uuid；POST /api/clients/unpair-all | 与预计一致 | Pass | prd 3.4 |
| SUN-030 | P1 | uuid 为空 | - | uuid = "" | 返回 ErrInvalidArgument，不发送请求 | 与预计一致 | Pass | 异常 |
| SUN-031 | P0 | 管理接口证书与配置目录证书不一致 | 证书文件换成另一张证书 | 任意管理接口调用 | 返回 ErrCertificateMismatch，服务端没有收到请求 | 与预计一致 | Pass | 凭据不发给非本实例 |
| SUN-032 | P1 | 证书文件缺失或不含证书 | 删除证书文件；写入非 PEM 内容 | 任意管理接口调用 | 返回 ErrCertificateMismatch，服务端没有收到请求 | 与预计一致 | Pass | 异常 |
| SUN-033 | P1 | 管理接口凭据错误 | 服务端返回 401 | 任意管理接口调用 | 返回 ErrAPIRejected 且含 401 | 与预计一致 | Pass | 异常 |
| SUN-034 | P0 | 按端口组创建客户端 | 基准端口 P | NewClientForPorts | serverinfo 地址 `http://127.0.0.1:P`，管理地址 `https://127.0.0.1:P+1`，证书为配置目录证书 | 与预计一致 | Pass | 只访问回环 |
| SUN-035 | P0 | 构造 Manager 校验 | - | 二进制为空、相对路径、不存在、目录；配置目录不属于 DeskLink、为空 | 返回 ErrBinaryInvalid 或 ErrConfigDirInvalid；合法参数填充默认超时 | 与预计一致 | Pass | 异常 |
| SUN-036 | P1 | 构造 Manager 不产生文件 | - | 合法参数 | 配置目录仍不存在 | 与预计一致 | Pass | - |
| SUN-037 | P0 | 启动独立回环实例 | 替身 ok；调用者 HOME 指向空目录 | Start | 返回选中端口组；配置含 port、bind_address、origin_web_ui_allowed；先执行 `<conf> --creds 用户名 密码` 再执行 `<conf>`；子进程 HOME 与 XDG_CONFIG_HOME 指向配置目录；调用者 HOME 保持为空；健康检查通过 | 与预计一致 | Pass | prd 3.1 组件隔离 |
| SUN-038 | P0 | 实例只监听回环 | 启动成功 | 连接 127.0.0.1 的 P 与 P+1 | 均可连接（替身按 bind_address 监听） | 与预计一致 | Pass | 配置 bind_address 的效果由真实 Sunshine 验证 |
| SUN-039 | P0 | 记录并沿用上次端口 | - | 启动、停止、再启动 | 实例文件记录基准端口；第二次端口组相同；凭据不变 | 与预计一致 | Pass | 配对不失效 |
| SUN-040 | P1 | 上次端口不空闲 | LastBase = 51000 不空闲 | Start | 选中候选端口 | 与预计一致 | Pass | - |
| SUN-041 | P0 | 重复启动 | 已在运行 | Start | 返回 ErrAlreadyRunning，原进程不受影响 | 与预计一致 | Pass | 异常 |
| SUN-042 | P0 | 没有可用端口 | 全部端口组不空闲 | Start | 返回 ports.ErrNoFreePortSet，不写配置 | 与预计一致 | Pass | prd 3.13 |
| SUN-043 | P0 | 写入凭据命令失败 | 替身 creds-fail，输出含密码 | Start | 返回 ErrCredentialsFailed，信息含原因但不含密码，不启动进程 | 与预计一致 | Pass | 异常 |
| SUN-044 | P0 | 进程启动即退出 | 替身 exit | Start | 返回 ErrProcessExited，信息含进程输出；Stop 返回 ErrNotRunning | 与预计一致 | Pass | 异常 |
| SUN-045 | P0 | 启动超时 | 替身 silent，StartTimeout 600ms | Start | 返回 ErrStartTimeout，进程被结束 | 与预计一致 | Pass | 异常 |
| SUN-046 | P1 | 启动期间 ctx 取消 | 替身 silent，ctx 400ms 超时 | Start | 返回 context.DeadlineExceeded，进程被结束 | 与预计一致 | Pass | 取消发生在凭据或健康检查阶段都返回 ctx 错误 |
| SUN-047 | P0 | 正常停止 | 运行中 | Stop | 进程退出、端口释放；之后 CheckHealth、Stop、NewClient 返回 ErrNotRunning，PortSet 第二个返回值 false | 与预计一致 | Pass | - |
| SUN-048 | P0 | 进程忽略 SIGTERM | 替身 ignore-term，StopTimeout 500ms | Stop | 等待超时后强制结束并返回 nil | 与预计一致 | Pass | Windows 跳过 |
| SUN-049 | P1 | 停止时 ctx 取消 | 替身 ignore-term，StopTimeout 1 分钟，ctx 300ms | Stop | 提前强制结束并返回 nil | 与预计一致 | Pass | Windows 跳过 |
| SUN-050 | P0 | 运行中崩溃 | 启动成功后进程退出 | IsRunning、CheckHealth、NewClient、再次 Start | IsRunning 为 false，CheckHealth 与 NewClient 返回 ErrProcessExited，可直接重新启动 | 与预计一致 | Pass | - |
| SUN-051 | P1 | 崩溃后 Stop | 进程已崩溃 | Stop | 返回 nil | 与预计一致 | Pass | - |
| SUN-052 | P0 | 端到端客户端调用 | 启动替身并 NewClient | GetServerInfo、ListPendingPairings、SubmitPin、ListClients、UnpairClient、UnpairAllClients | 每个调用结果正确，PIN 提交内容被替身收到；未知 pairing_id 返回 ErrAPIRejected | 与预计一致 | Pass | prd 3.4 |
| SUN-053 | P1 | 错误密码 | 启动成功 | 用错误密码的客户端调用 | 返回 ErrAPIRejected | 与预计一致 | Pass | 异常 |
| SUN-054 | P0 | 结束串流 | 管理接口返回 `{"status":true}` | CloseApp | 发出 POST /api/apps/close，不带请求体，带 Basic 认证 | 与预计一致 | Pass | TestCloseAppSendsPostWithoutBody |
| SUN-055 | P1 | 结束串流被拒绝 | 返回 `{"status":false}`；返回 500 | CloseApp | 均返回 ErrAPIRejected | 与预计一致 | Pass | TestCloseAppReportsRejection，异常 |
| SUN-056 | P0 | 端到端结束串流 | 启动替身并 NewClient | CloseApp | 替身收到一次 POST /api/apps/close 并返回成功 | 与预计一致 | Pass | TestCloseAppReachesFakeSunshine（client_test.go） |
| SUN-057 | P0 | 解析编码格式位掩码 | 无 | 仅 H.264、H.264 加 HEVC Main10、AV1 Main8、AV1 Main10、只有 MAIN10 位、含 4:4:4 位 | 按 H.264、HEVC、AV1 顺序返回，10 位标记正确，4:4:4 位被忽略 | 与预计一致 | Pass | TestParseCodecModeSupport（codec_test.go） |
| SUN-058 | P0 | mask 为 0 | 无 | ParseCodecModeSupport(0) | 返回空列表 | 与预计一致 | Pass | TestParseCodecModeSupport（codec_test.go） |
| SUN-059 | P0 | 读取能力文件 | 写入合法能力文件 | ReadEncoderLimits | 返回文件中的全部分辨率帧率上限 | 与预计一致 | Pass | TestReadEncoderLimitsReturnsLimits（capability_test.go） |
| SUN-060 | P0 | 能力文件不可用 | 文件不存在、JSON 损坏、版本为 2、limits 为空、缺少 limits、宽高或帧率为 0 | ReadEncoderLimits | 均返回 ErrCapabilityUnavailable | 与预计一致 | Pass | TestReadEncoderLimitsReportsUnavailable，异常 |
| SUN-061 | P1 | 能力文件路径 | 无 | Layout.EncoderCapabilityFile | 位于配置目录下，文件名 desklink-encoder-capabilities.json | 与预计一致 | Pass | TestEncoderCapabilityFileUsesConfigDir |
| SUN-062 | P0 | 写入输出显示器 | 无 | RenderConfigWithOutput 传入显示器 ID；传入空串 | 非空时写入 output_name 行，空串时不写 | 与预计一致 | Pass | TestRenderConfigWithOutputWritesOutputName、TestRenderConfigWithoutOutputOmitsOutputName（config_test.go） |
| SUN-063 | P0 | 输出显示器含换行 | 无 | RenderConfigWithOutput 传入含换行的 ID | 返回 ErrConfigDirInvalid，不写配置 | 与预计一致 | Pass | TestRenderConfigWithOutputRejectsNewline，异常 |
| SUN-064 | P0 | 运行中切换显示器 | Sunshine 替身运行中 | SetOutputName("69733250") | 配置写入 output_name，进程重启（共 4 次调用），健康检查通过 | 与预计一致 | Pass | TestSetOutputNameRestartsRunningInstance（manager_test.go） |
| SUN-065 | P0 | 未运行时切换显示器 | Sunshine 未启动 | SetOutputName 后再 Start | 只改配置不启动进程，后续启动沿用 output_name | 与预计一致 | Pass | TestSetOutputNameOnlyWritesConfigWhenNotRunning |
| SUN-066 | P1 | 切换显示器含换行 | 无 | SetOutputName 传入含换行的 ID | 返回 ErrConfigDirInvalid | 与预计一致 | Pass | TestSetOutputNameRejectsNewline，异常 |
| SUN-067 | P0 | 调用方 ctx 已取消仍完成重启 | Sunshine 替身运行中 | 用已取消的 ctx 调用 SetOutputName | 返回成功，Sunshine 仍在运行且健康检查通过 | 与预计一致 | Pass | TestSetOutputNameRestartsEvenWhenCallerContextIsCanceled，异常 |
| SUN-068 | P0 | 新显示器启动失败回滚 | Sunshine 替身运行中，新显示器下端口检查失败 | SetOutputName("bad-display") | 返回含"已恢复原显示器"的错误，Sunshine 重新运行，配置不含新值 | 与预计一致 | Pass | TestSetOutputNameRollsBackWhenRestartFails，异常 |
| SUN-069 | P0 | 关闭托盘 | 无 | RenderConfig、RenderConfigWithOutput 渲染 | 含且只含一行 `system_tray = disabled`，与 output_name 并存 | 与预计一致 | Pass | TestRenderConfigDisablesSystemTray、TestRenderConfigDisablesSystemTrayWithOutputName |
| SUN-070 | P0 | 关闭托盘不影响管理接口 | 无 | RenderConfig 渲染 | port、bind_address、origin_web_ui_allowed、credentials_file 保持；无 web_ui_ 开头项与手柄项 | 与预计一致 | Pass | TestRenderConfigKeepsManagementAPIReachable |
| SUN-071 | P0 | 写入文件含关闭托盘 | 无 | WriteConfig 与覆盖路径下 WriteConfig | 写入的配置文件含 `system_tray = disabled` | 与预计一致 | Pass | TestWriteConfigPersistsSystemTrayDisabled、TestWriteConfigWithOverrideDisablesSystemTray |
| SUN-072 | P0 | 日志级别固定为 info | 无 | RenderConfigWithOutput 渲染，outputName 为空与非空 | 含且只含一行 `min_log_level = info`，不出现 debug 与 verbose | 与预计一致 | Pass | TestRenderConfigWritesInfoLogLevel |
| SUN-073 | P1 | 写入文件含日志级别 | 无 | WriteConfig | 写入的配置文件含 `min_log_level = info` | 与预计一致 | Pass | TestWriteConfigPersistsInfoLogLevel |
