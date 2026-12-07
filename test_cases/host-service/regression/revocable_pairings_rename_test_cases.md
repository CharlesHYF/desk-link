# 待取消配对记录在 Windows 上保存失败回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
Windows 构建中 `TestStartRevokesRecordedPairingsBeforeServing` 等待"取消后清空记录"超时：被控端已取消残留配对，但记录文件里的编号没有删掉，下次启动会重复处理。

## 根因
`saveLocked` 先写临时文件再改名覆盖记录文件。Windows 上其他进程正打开记录文件时，改名覆盖返回 `Access is denied`。在 Windows 11 ARM64 虚拟机上一边循环读取文件一边保存 1000 次，776 次失败。

## 修复
改名失败时在 2 秒内每 10 毫秒重试一次，超过时限仍失败才返回错误。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-REVOKE-RENAME-001 | 一个协程循环读取记录文件，同时添加并删除记录各 200 次 | Windows 上 Add 或 Remove 返回 `Access is denied` | 全部保存成功，结束后文件只剩 uuid-seed | TestRevocablePairingStoreSavesWhileFileIsBeingRead |
| RG-REVOKE-RENAME-002 | 记录里有 uuid-leftover 与 uuid-already-gone，启动服务后轮询记录文件 | Windows 上记录文件一直不清空，等待超时 | 取消 uuid-leftover 后记录文件清空 | TestStartRevokesRecordedPairingsBeforeServing |

测试代码：`apps/host-service/internal/daemon/revocable_pairings_test.go`。
