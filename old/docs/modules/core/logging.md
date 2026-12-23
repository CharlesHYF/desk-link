# 轮转日志模块（logging）
> 模块职责：为服务与桌面应用提供带大小轮转的文件日志、日志目录解析，以及打开失败时降级为 stderr
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（共享库，被 host-service 与 desktop 引用）
> 关联表：无
> 关联服务：host-service 的 run 模式写 `desk-link.log`，桌面应用写 `desklink.log`
> 需求来源：devtest-fixes 问题 4，Windows 服务没有 stderr 去处，`C:\ProgramData\DeskLink\logs` 为空

## 轮转文件
### 功能描述
`RotatingFile` 是并发安全的 `io.WriteCloser`，以追加方式写入日志文件。写入内容会让文件超过 `maxBytes` 且当前文件非空时先轮转：删除 `x.log.N`，把 `x.log.(N-1)` 依次改名为 `x.log.N`，再把 `x.log` 改名为 `x.log.1` 并新建 `x.log`。单次写入大于上限时写入空文件，不拆分。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/packages/core/logging` |
| 构造 | `func NewRotatingFile(path string, maxBytes int64, maxBackups int) (*RotatingFile, error)` |
| 默认值 | `DefaultMaxLogBytes` 5 MiB，`DefaultMaxLogBackups` 3 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| path | string | 是 | 非空 | 日志文件路径，目录不存在时按 0755 创建，文件权限 0644，Windows 忽略权限位 |
| maxBytes | int64 | 是 | 大于 0 | 单个文件轮转上限 |
| maxBackups | int | 是 | 不小于 0 | 保留备份个数，0 表示轮转时直接丢弃旧内容 |

### 业务流程
```ascii
Write(content)
   |
   v
+------------------------------------+
| 已关闭则返回 ErrRotatingFileClosed |
+------------------------------------+
   |  未关闭
   v
+----------------------------------------+
| 当前大小 + 内容 > 上限，且当前文件非空 |
+----------------------------------------+
   |  否 --> 直接追加写入
   |  是
   v
+--------------------------------+
| 关闭 x.log，删除 x.log.N       |
| x.log.(N-1) 依次改名为 x.log.N |
| x.log 改名为 x.log.1           |
+--------------------------------+
   |
   v
+-----------------------+
| 新建 x.log 并追加写入 |
+-----------------------+
```

### 异常与错误码
| 场景 | 处理 |
| --- | --- |
| 路径为空、maxBytes 不大于 0、maxBackups 为负 | `NewRotatingFile` 返回错误 |
| 目录无法创建或文件无法打开 | `NewRotatingFile` 返回包装错误 |
| 轮转中改名或删除失败 | 重新打开原文件，`Write` 返回错误，调用方（slog）丢弃该条日志，阻塞解除后下一次写入重新轮转并恢复 |
| 关闭后写入 | 返回 `ErrRotatingFileClosed` |

## 日志器与降级
### 功能描述
`NewLogger(file, alsoStderr)` 创建 TextHandler 日志器：file 为 nil 时只写 stderr，alsoStderr 为 true 时同时写 file 与 stderr。`OpenLogger(logDir, fileName, alsoStderr)` 打开 `<logDir>/<fileName>`，失败时降级为只写 stderr，并在 stderr 记录一条"打开日志文件失败"警告，进程不退出；返回的 `io.Closer` 在退出前关闭文件，降级时为空操作。

### 使用方
| 进程 | 调用 | 是否同时写 stderr |
| --- | --- | --- |
| desk-link run | `OpenLogger(daemon.GetLogDir(), "desk-link.log", false)` | 否，launchd 已把 stderr 写入无轮转的 core.log，再写会重复 |
| desk-link version、install 等子命令 | `NewLogger(nil, false)` | 只写 stderr，供终端查看 |
| 桌面应用 | `OpenLogger(DesktopLogDir(...), "desklink.log", true)` | 是，开发时终端可见 |

## 日志目录
### 接口信息
`func DesktopLogDir(goos string, home string, localAppData string) (string, error)` 解析桌面应用日志目录。服务日志目录由 `daemon.GetLogDir()` 解析。

### 日志目录表
| 进程 | 系统 | 目录 | 文件 |
| --- | --- | --- | --- |
| 桌面应用 | macOS | `~/Library/Logs/DeskLink` | desklink.log |
| 桌面应用 | Windows | `%LOCALAPPDATA%\DeskLink\logs` | desklink.log |
| 桌面应用 | 其他 | `$XDG_CACHE_HOME` 或 `~/.cache` 下的 `DeskLink/logs` | desklink.log |
| 服务 | macOS | `/Library/Logs/DeskLink`（`macdeploy.Layout.LogDir`，与 plist 中 core.log 同目录） | desk-link.log |
| 服务 | Windows | `C:\ProgramData\DeskLink\logs`（数据目录下 logs，与安装器 `layout.LogDir` 一致） | desk-link.log |
| 服务 | 其他 | 数据目录下的 `logs` | desk-link.log |
| 服务 | 设置了 `DESKLINK_DATA_DIR` | `$DESKLINK_DATA_DIR/logs` | desk-link.log |

日志文件位置一览（macOS 与 Windows 同构）：

```ascii
服务（系统身份运行）
 +-- macOS    /Library/Logs/DeskLink/desk-link.log
 |            同目录 core.log、sunshine.log 是 launchd 输出，不轮转
 +-- Windows  C:\ProgramData\DeskLink\logs\desk-link.log

桌面应用（登录用户身份运行）
 +-- macOS    ~/Library/Logs/DeskLink/desklink.log
 +-- Windows  %LOCALAPPDATA%\DeskLink\logs\desklink.log
```

### 异常与错误码
| 场景 | 处理 |
| --- | --- |
| Windows 缺少 LOCALAPPDATA 或 ProgramData | 返回错误，入口降级为只写 stderr 并记录警告 |
| macOS 与其他系统缺少主目录 | 返回错误，同上 |

## 近期日志文件列表
### 功能描述
`ListRecentLogFiles(directory, since)` 供诊断包导出使用，返回目录顶层修改时间晚于 `since` 的日志文件完整路径。匹配 `*.log` 与轮转备份 `*.log.<数字>`（如 `desk-link.log.1`），其他扩展名（`.txt`、`.log.bak`、`.log.1.gz`）与子目录跳过；结果按路径排序；目录不存在返回空列表且不报错，其他读取失败返回包装错误。时间窗天数为常量 `RecentLogRetentionDays`（7），由调用方以导出时间为基准换算 `since`。

### 使用方
| 调用方 | 目录 | 说明 |
| --- | --- | --- |
| host-service 诊断包 | `daemon.GetLogDir()`、Sunshine 配置目录 | macOS 服务日志目录还含 launchd 输出的 `core.log`、`sunshine.log`，一并采集 |
| 桌面端诊断导出 | `DesktopLogDir(runtime.GOOS, home, LOCALAPPDATA)` | `desklink.log` 及其轮转备份 |

## 日志内容约束
日志不得记录连接码、固定密码、Sunshine 密码、令牌与登录链接；记录失败原因时只写错误，不写命令行参数与请求体。

## 测试
`packages/core/logging` 下 `rotate_test.go`、`logdir_test.go`、`logging_test.go`、`list_test.go`（用例清单见 `test_cases/core/unit/logging_test_cases.md`），`apps/host-service/internal/daemon/logdir_test.go`，`apps/host-service/cmd/desk-link/main_test.go`。回归说明见 `test_cases/core/regression/service_desktop_file_log.md`。
