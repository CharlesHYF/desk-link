# 文件传输对话框取消与剩余时间回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Windows 上取消选择文件或接收目录对话框时界面提示"选择文件失败: cancelled by user" | 在 Windows 打开选择对话框后点击取消 | Wails v3.1.0 在 Windows 取消时返回 `cfd.ErrorCancelled`("cancelled by user")，macOS 返回 nil，deskservice 只处理了 macOS 路径 |
| R-02 | 某个文件失败或取消后，后续文件的剩余时间被放大，整批结束时剩余时间不为 0 | 两个 1 MiB 文件，第一个读取失败，第二个发送完成 | `progressReporter` 只把失败文件已发送字节计入累计，未发送字节仍算在本批剩余字节里 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 选择文件对话框返回 `cancelled by user` 错误 | `PickFilesToSend` 返回非 nil 空切片且无错误 | `apps/desktop/internal/deskservice/transfer_test.go` TestPickFilesToSendReturnsEmptySliceWhenWindowsDialogCancelled |
| C-02 | 选择接收目录对话框返回 `cancelled by user` 错误 | `PickReceiveDirectory` 返回当前目录，不调用 SetReceiveDirectory，无错误 | `apps/desktop/internal/deskservice/receivedir_test.go` TestPickReceiveDirectoryKeepsCurrentWhenWindowsDialogCancelled |
| C-03 | 其他对话框错误 | 仍返回错误 | `transfer_test.go` TestPickFilesToSendReportsDialogErrors、`receivedir_test.go` TestPickReceiveDirectoryReportsErrors |
| C-04 | 第一个文件读取失败，第二个文件发送完成 | 第二个文件 done 事件的 `remainingSeconds` 为 0 | `apps/desktop/internal/transfer/sender_test.go` TestSenderExcludesFailedFileBytesFromRemainingSeconds |
