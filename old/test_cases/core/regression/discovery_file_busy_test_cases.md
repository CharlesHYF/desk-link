# 发现文件在 Windows 上读写冲突回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
Windows 构建中 `TestRunKeepsRemoteSwitchOffAfterRestart`、`TestLANAPIKeepsCertificateAcrossRestarts`、`TestCodeSessionPairingIsRecordedAfterPinSubmission` 读取 `local-api.json` 时报 `The process cannot access the file because it is being used by another process`。桌面应用读取发现文件时同样会遇到。

## 根因
服务写发现文件时先写 `.new` 再改名覆盖。Windows 上改名期间读取方打开文件被拒绝，读取方打开文件期间改名也被拒绝。Windows 11 ARM64 虚拟机上并发读写 300 次，读取失败 11 次，写入失败 73 次。

## 修复
`ReadDiscovery` 读取与 `WriteDiscoveryWithAccess` 改名失败时，在 2 秒内每 10 毫秒重试一次；文件不存在时不重试，立即返回。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-DISCOVERY-BUSY-001 | 一个协程循环写发现文件，同时读取 300 次 | Windows 上读取报文件被占用，写入报拒绝访问 | 读写全部成功，读取内容与写入一致 | TestDiscoveryReadAndWriteSucceedWhileOtherSideIsBusy |
| RG-DISCOVERY-BUSY-002 | 服务重启前后读取发现文件 | Windows 上偶发读取失败 | 读取成功 | TestRunKeepsRemoteSwitchOffAfterRestart、TestLANAPIKeepsCertificateAcrossRestarts、TestCodeSessionPairingIsRecordedAfterPinSubmission |

测试代码：`packages/core/localapi/localapi_test.go`、`apps/host-service/internal/daemon/`。
