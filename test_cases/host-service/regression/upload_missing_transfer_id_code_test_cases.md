# 缺少 transfer_id 的 Upload 错误码文档不一致回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
决定 27 写旧版控制端不带 `transfer_id` 的 `Upload` 由被控端按 `NotFound` 处理，实现与单测返回的却是 `InvalidArgument`，`file.proto` 注释也没有写空值的错误码。

## 根因
空 `transfer_id` 属于请求格式错误，`remoteapi.FileService.Upload` 按决定 29 返回 `InvalidArgument`；决定 27 与 `file.proto` 注释没有同步，实现本身无误。

## 修复
实现不动。决定 27 改为空 `transfer_id` 返回 `InvalidArgument`，非空但不存在、已过期或不属于当前会话返回 `NotFound`；`FileInfo.transfer_id` 注释补充 "Upload 时为空返回 InvalidArgument"，Go 与 TypeScript 生成代码随 `make proto` 更新。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-UPLOADID-001 | 发送 Upload，首条 FileInfo 的 transfer_id 为空 | 实现返回 InvalidArgument，决定 27 写 NotFound | 实现不变，文档写 InvalidArgument | TestUploadRejectsEmptyTransferID |
| RG-UPLOADID-002 | 检查 decisions.md 决定 27 | 出现 "按 NotFound 处理" | 写明 InvalidArgument，NotFound 仅用于 transfer_id 非空但无效 | grep -n "InvalidArgument" docs/decisions.md |
| RG-UPLOADID-003 | 检查生成代码注释 | 无空值说明 | file.pb.go 与 file_pb.ts 含 "Upload 时为空返回 InvalidArgument" | make proto-check |

复现命令：`cd apps/host-service && go test ./internal/remoteapi -run '^TestUploadRejectsEmptyTransferID$' -count=1 -v`，预期输出 `--- PASS`。

测试代码：`apps/host-service/internal/remoteapi/file_service_test.go`。
