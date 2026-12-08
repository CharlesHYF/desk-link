# 日志目录路径是普通文件时 Windows 上被当成目录不存在回归用例
> 创建日期：2026-12-09

## 现象

`logging.ListRecentLogFiles` 收到的路径是普通文件时，Windows 上静默返回空列表且不报错。诊断导出的 `addLogs` 因此没有写入 `manifest.Errors`，`TestExportRecordsErrorWhenLogDirectoryIsUnreadable` 在 Windows 构建任务上失败。

## 根因

原实现先调 `os.ReadDir(directory)`，再用 `os.IsNotExist(err)` 判定目录不存在。Windows 上对普通文件做 `ReadDir` 时，`FindFirstFile(<path>\*)` 返回 `ERROR_PATH_NOT_FOUND`，`os.IsNotExist` 对它返回 true，路径是文件被误判为目录缺失。CI 的 Go 测试循环在 `apps/host-service` 失败后即退出，`packages/core` 的同类用例此前没有跑到。

## 修复

- `packages/core/logging/list.go`：先调 `os.Stat(directory)`，不存在返回空列表，其他 Stat 错误与非目录都返回错误；之后 `ReadDir` 的错误一律按错误返回，不再用 `os.IsNotExist` 吞掉。
- 测试断言不变，目录不存在仍返回空列表。

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | Windows 上 `directory` 是普通文件 | 返回错误，不返回空列表 |
| R-02 | Windows 上 `LogDir` 指向普通文件执行诊断导出 | `manifest.errors` 非空 |
| R-03 | `directory` 不存在 | 返回非 nil 空列表且无错误 |

对应 Go 测试：

- `packages/core/logging/list_test.go` 的 `TestListRecentLogFilesReturnsErrorWhenPathIsFile`（R-01、R-03 由同文件 `TestListRecentLogFilesReturnsEmptyWhenDirectoryMissing` 覆盖）。
- `apps/host-service/internal/diagnostics/collector_test.go` 的 `TestExportRecordsErrorWhenLogDirectoryIsUnreadable`（R-02）。

测试代码与被测源码同目录，Go 测试位置遵循语言约定。
