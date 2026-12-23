# 日志列表测试在 Windows 上创建末尾带点文件名失败回归用例
> 创建日期：2026-12-09

## 现象

`TestListRecentLogFilesSkipsOtherNames` 在 Windows 构建任务上失败：`assert.Empty` 发现 `ListRecentLogFiles` 返回了 1 条路径。macOS 与 Linux 上同一用例通过。

## 根因

问题在测试数据，生产代码没有缺陷。用例用 `os.WriteFile` 创建名为 `desk-link.log.` 的文件，Windows 会去掉路径最后一段末尾的点，实际创建的是 `desk-link.log`，它匹配 `logFileNamePattern`（`\.log(\.[0-9]+)?$`），因此被列出。CI 的 Go 测试循环在 `apps/host-service` 失败后即退出，`packages/core` 的这个用例此前没有在 Windows 上跑到。

## 修复

- `packages/core/logging/list_test.go`：`TestListRecentLogFilesSkipsOtherNames` 的文件名列表去掉 `desk-link.log.`，其余文件名与 `nested.log` 目录不变。
- 新增 `TestLogFileNamePatternMatchesOnlyLogAndNumberedBackups`，直接对 `logFileNamePattern` 做字符串匹配，不创建文件，所有平台都运行，末尾带点的命名由它覆盖。
- 不改 `packages/core/logging/list.go`。

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | 文件名 `desk-link.log.` | 不匹配 |
| R-02 | 文件名 `desk-link.log.bak` | 不匹配 |
| R-03 | 文件名 `desk-link.log.1.gz` | 不匹配 |
| R-04 | 文件名 `logfile` | 不匹配 |
| R-05 | 文件名 `desk-link.log` | 匹配 |
| R-06 | 文件名 `desk-link.log.12` | 匹配 |
| R-07 | 目录内只有非日志文件与 `nested.log` 目录 | 返回空列表 |

对应 Go 测试：

- `packages/core/logging/list_test.go` 的 `TestLogFileNamePatternMatchesOnlyLogAndNumberedBackups`（R-01 至 R-06）。
- `packages/core/logging/list_test.go` 的 `TestListRecentLogFilesSkipsOtherNames`（R-07）。

测试代码与被测源码同目录，Go 测试位置遵循语言约定。
