# 诊断包（diagnostics）
> 模块职责：生成脱敏的诊断信息 zip，供界面导出，只保存到用户选择的位置，不上传
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service（`internal/diagnostics`，接入点 `internal/daemon/apiservers.go`）
> 关联表：无
> 关联服务：本地接口 `ExportDiagnostics`（见 docs/modules/proto/local-api.md），脱敏见 docs/modules/core/redact.md，日志文件与列表函数见 docs/modules/core/logging.md，连接记录见 records.md
> 需求来源：docs/prd.md 3.14 诊断包、第 4 节安全与隐私底线、验收 27

## 总览
```ascii
LocalService.ExportDiagnostics
          |
          v
+----------------------+   读取   +---------------------------+
| diagnostics.Collector| -------> | 端口 / tailnet / 连接记录 |
+----------------------+          | 日志目录 / Sunshine 目录  |
          |                       +---------------------------+
          | 每个条目写入前 redact.RedactText
          v
   zip 字节 + desklink-diagnostics-YYYYMMDD-HHMMSS.zip
```

## 功能描述
`Collector.Export(ctx)` 返回 zip 字节与建议文件名 `desklink-diagnostics-YYYYMMDD-HHMMSS.zip`（本地时间）。任一部分读取失败时在 `manifest.json` 的 `errors` 写明原因并继续，不整体失败；只有 ctx 取消或压缩包本身写入失败才返回错误。

## zip 结构
| 条目 | 内容 |
| --- | --- |
| manifest.json | `exported_at`（RFC 3339）、`desklink_version`（`packages/core/version`）、`sunshine_version`（取不到时为空串）、`system_name`、`system_version`、`errors`（字符串列表，无错误时为空列表） |
| ports.json | `base_port`（tailnet 对外基准端口，即标准基准端口）、`actual_set`（Sunshine 实际端口组，没有运行时为零值）、`is_reused_previous`（最近一次启动 Sunshine 时实际基准端口等于启动前保存的 `LastBase`，取自 `sunshine.Manager.IsReusedLastBase`；首次启动、回退到其他候选或 Sunshine 没有运行时为 false） |
| tailnet.json | `login_state`、`account`（经 MaskEmail）、`tailnet_name`（经 RedactText）、`tailnet_ips`（经 MaskIP）、`peers`（每个对端的 `name` 与 `link_kind`，不含对端 IP 与直连端点） |
| connection-records.json | 最近 `MaxRecordCount`（50）条连接记录，最新的在前 |
| connection-paths.json | 控制端最近 `connection.MaxPathCount`（20）条连接路径，最新的在前：每次发起成功、失败、会话期间链路变化与连接释放各一条，字段为 `recorded_at`、`stage`、`peer_name`、`peer_address`、`channel`（`lan` 或 `tailnet`）、`tailnet_link`、`relay_region`、`endpoint`、`endpoint_family`、`endpoint_scope`，取值见 `docs/modules/host-service/connection.md` 的"连接路径"；只保存在内存，服务重启后为空列表，同样内容也写在 `logs/desk-link/` 的 `记录连接路径` 日志里 |
| logs/desk-link/ | 服务日志目录（`daemon.GetLogDir()`）中最近 7 天修改过的 `desk-link.log` 及轮转备份 `desk-link.log.1..3`；macOS 该目录还含 launchd 输出的 `core.log`、`sunshine.log`，一并采集 |
| logs/sunshine/ | macOS 已登记用户会话只读取 `sunshine/runtime/sunshine.log`，沿固定目录描述符打开并核验普通文件、归属和链接数。Windows 与开发模式保留顶层 `.log` 与 `.log.<数字>`。均只采集最近 7 天修改的文件 |

系统版本：macOS 读 `sw_vers`（`-productName`、`-productVersion`，超时 5 秒），Windows 读注册表 `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion` 的 `ProductName`、`DisplayVersion` 与 `CurrentBuildNumber`，其他系统 `system_name` 写 `runtime.GOOS`、版本留空。

## 脱敏规则
全部条目内容（含 JSON）在写入 zip 前统一经 `redact.RedactText`，规则表见 docs/modules/core/redact.md；`tailnet.json` 的账号、tailnet IP 与名称另外先单独掩码，不依赖全文脱敏兜住。

| 内容 | 处理 |
| --- | --- |
| 账号邮箱 | `a***@example.com` |
| tailnet IP、公网 IP | 末段替换为 `x`，回环地址与端口号保持原样 |
| 连接路径的对端地址与直连端点 | IP 末段替换为 `x`，`endpoint_family` 与 `endpoint_scope` 保留，用于区分 IPv4/IPv6 与局域网/公网 |
| 设备名 | 保留 |
| 连接码、固定密码、令牌、凭据字段 | 值替换为 `***` |
| Moonlight 与 Sunshine 日志里的配对参数（`salt`、`clientcert`、`clientchallenge`、`serverchallengeresp`、`clientpairingsecret` 等）与 `rikey` | 值替换为 `***`，保留参数名与 `uniqueid`、`uuid`、`devicename`、`phrase` |
| PEM 私钥块、`tskey-`、`nodekey:`、`privkey:` | 整体替换为占位文字 |

Sunshine 自有实例日志级别固定为 `info`，不打印请求参数；以后若改为 `debug`，`logs/sunshine/` 中 `salt -- <值>` 这类行同样经上述规则替换，见 `TestExportMasksPairingParametersInSunshineDebugLog`。端口转发诊断日志（`TCP 转发连接已结束` 等）写在 `logs/desk-link/`，只含地址、字节数与耗时，IP 按上表掩码。

不读取：连接码、固定密码哈希（`connect-code.json`）、`local-api.json` 令牌、tsnet 状态目录、Sunshine 凭据与证书私钥。读取范围只有上表的来源。用户会话日志缺失时略过，路径或文件核验失败时写入 manifest。

## 日志脱敏结果复用

`packages/core/redact.RedactText` 只按进程内固定正则、字符串和地址解析规则转换入参，结果不使用文件路径、时间或调用者。每次导出仍按原有保留期限和文件安全规则重新读取末尾字节，移除截断的首行。保留整个日志片段作为一次脱敏输入，跨行私钥与凭据沿用现有规则。

每个 Collector 在内存中用精确输入的 SHA-256 和字节长度查找脱敏结果。日志内容变化时重新计算。缓存只保留脱敏输出及索引，每项输入和输出至多 2 MiB，共 16 项和 16 MiB 输出，任一总上限将触发按加入顺序淘汰。元数据和归档仍按当次数据生成。原文仅由当次请求持有，缓存及进行中的索引不持有原文或其引用。

最多同时合并 4 组相同内容计算。后续请求可等候同内容的结果，取消时退出等候。计算请求取消时不写缓存，仍在等候的请求重新检查并可继续处理。超出单项限制的日志按原规则直接脱敏。读失败时保留既有错误报告，缓存不会提供未成功读取的日志。

## 上限常量
| 常量 | 值 | 说明 |
| --- | --- | --- |
| MaxLogBytes | 10 MiB | 每个日志文件只取末尾这么多字节，截断点不在文件开头时丢弃第一个换行符之前的不完整行 |
| MaxRecordCount | 50 | 连接记录条数 |
| logging.RecentLogRetentionDays | 7 | 日志时间窗，以导出时间为基准，按文件修改时间判断，列表函数为 `logging.ListRecentLogFiles` |

## 接线
- `daemon/apiservers.go` 的 `newDiagnosticsCollector` 创建 Collector，`Paths` 取本地接口的 `connection.Service` 并经 `localservice.WithDiagnostics` 注入；日志目录为 `daemon.GetLogDir()`，与 `cmd/desk-link` 写日志的目录是同一个：设置了 `DESKLINK_DATA_DIR` 时为其下 `logs`，macOS 为 `/Library/Logs/DeskLink`，Windows 为数据目录下 `logs`；目录解析失败时记录警告并不含服务日志。
- `cmd/desk-link/main.go` 运行后台服务时日志写入 `GetLogDir()` 下按大小轮转的 `desk-link.log`（备份 `desk-link.log.1..3`，见 `docs/modules/core/logging.md`），日志文件无法打开时只写 stderr。deploy 等一次性子命令不写日志文件。
- `sunshine_version` 经运行中 Sunshine 的 `/serverinfo` 读取 `appversion`，超时 2 秒；Sunshine 没有运行时为空串且不记录错误，读取失败时为空串并在 `errors` 记录原因。

## 异常
| 场景 | 行为 |
| --- | --- |
| tailnet 状态读取失败 | `tailnet.json` 仍写入（含对端），`errors` 记 `tailnet.json: ...` |
| 端口读取失败 | `ports.json` 写零值，`errors` 记 `ports.json: ...` |
| 某个日志文件读取失败 | 跳过该文件，`errors` 记条目名与原因 |
| 日志目录无法读取 | `errors` 记目录与原因 |
| 日志目录不存在 | 不报错，不含服务日志 |
| 系统信息读取失败 | 系统名称回退为 `macOS`、`Windows` 或 `runtime.GOOS`，版本留空，`errors` 记 `system: ...` |
| ctx 取消 | 返回错误，不生成压缩包 |

## 前端接入
设置页诊断分区调用 `DeskService.ExportDiagnostics`：内容固定，没有勾选项；导出中显示不确定进度，成功显示返回的 `filePath`，`isCancelled` 为 true 时不提示，失败提示错误原文。界面规则见 `docs/modules/desktop/overview.md` 的"设置页数据接入"。

## 导出流程图
```text
设置页诊断分区 exportDiagnostics
        |
        v
+-------------------------------+
| DeskService.ExportDiagnostics |
+-------------------------------+
        | 1. 调用本机服务 (callWithRetry)
        v
+-------------------------------+
| LocalService.ExportDiagnostics|
+-------------------------------+
        |
        v
+-------------------------------+     +-------------------------------+
| diagnostics.Collector.Export  | --> | 日志、端口、tsnet、连接记录   |
+-------------------------------+     +-------------------------------+
        | 每个条目写入前 redact.RedactText
        v
+-------------------------------+
| zip 字节 + 建议文件名         |
+-------------------------------+
        | 2. 返回 DeskService
        v
+-------------------------------+
| 保存对话框 ChooseSaveFile     |
+-------------------------------+
        | 路径为空: IsCancelled 为 true, 不写文件
        v
+-------------------------------+
| writeDiagnosticsArchive       |
| 复制 zip 条目, 追加 desktop/  |
| 日志 (redact.RedactText)      |
+-------------------------------+
        | 3. 同目录临时文件, rename 写盘
        v
用户选择的路径 (返回 filePath)
```

- 先取本机服务的诊断包，再弹保存对话框：建议文件名来自本机服务的返回值，本机服务连不上时不会弹出对话框。
- 桌面端只追加 `desktop/` 日志，不改动本机服务已写入的条目。
