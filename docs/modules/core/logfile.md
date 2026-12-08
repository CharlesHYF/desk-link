# 日志文件（logfile）
> 模块职责：按本地日期写入 `<前缀>-YYYY-MM-DD.log`，跨日自动切换，打开时清理过期文件，并列出近期日志文件
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（`logfile`），被 apps/host-service 的 `cmd/desk-link` 与诊断包生成使用，桌面端复用同一写入器
> 关联表：无
> 关联服务：诊断包读取见 docs/modules/host-service/diagnostics.md
> 需求来源：docs/prd.md 3.14 诊断包（日志保留最近 7 天）

## 功能描述
### NewDailyWriter
- 入参：`directory` 日志目录，`baseName` 文件名前缀，都不能为空；`NewDailyWriterWithClock` 另带 `now` 时钟，测试用它模拟跨日。
- 返回：`io.WriteCloser`；目录或前缀为空、目录无法创建、旧文件无法删除时返回错误。
- 目录不存在时以 0700 创建，Windows 继承父目录 ACL。
- 打开时删除同目录下文件名为 `<baseName>-YYYY-MM-DD.log` 且日期早于今天减 `RetentionDays`（7）天的文件，日期按文件名判定，其他前缀与文件名无法解析为日期的文件不动。

### Write
- 日期与当前文件不同时关闭旧文件、打开当天文件（追加，权限 0600）并再清理一次过期文件。
- 写入失败返回带 `%w` 的错误，不 panic；调用方（slog 处理器）丢弃该次日志。

### Close
关闭当前文件，重复关闭不报错。

### ListRecent
- 入参：`directory`、`since`。返回目录下修改时间晚于 `since` 的 `.log` 文件完整路径，按文件名排序，不递归。
- 目录不存在返回空列表，不报错。

## 常量
| 常量 | 值 | 说明 |
| --- | --- | --- |
| RetentionDays | 7 | 日志保留天数 |
| DirectoryMode | 0700 | 目录不存在时的创建权限 |

## 异常
| 场景 | 行为 |
| --- | --- |
| 日志目录被删除后继续写入 | 跨日换文件时打开失败，返回错误；同一天内已打开的文件继续写 |
| 日志文件无法打开 | `cmd/desk-link` 只向 stderr 输出原因并继续运行，日志只写 stderr |
