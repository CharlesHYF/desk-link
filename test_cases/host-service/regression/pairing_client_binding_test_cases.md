# PIN 提交给其他客户端待配对请求回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-11

## 问题
被控端 Sunshine 同时存在多个基线之后的新待配对请求时（并发连接、同名客户端、取消后重试、旧请求未清理），`pickPairingID` 只取列表中最后一个，PIN 可能提交给其他 Moonlight 客户端的请求。本次 Moonlight 随后在 challenge 校验阶段报 Incorrect PIN，或等待到配对超时。Moonlight 6.2.0 发送的客户端名固定为 roth，名称无法区分客户端。

## 根因
控制端没有把自己的 Moonlight uniqueid 交给被控端，被控端也没有读取 Sunshine 待配对请求的客户端标识，选择规则只依赖出现顺序。

## 修复
- 控制端配对前读取 DeskLink 独立 Moonlight 配置 `[General] uniqueid`，没有时预先写入，经 `PairDevice.client_unique_id` 与 `SubmitPairingPin.client_unique_id` 传给被控端。
- 被控端读取 `GET /api/pin` 的 `unique_id`，只选相同 uniqueid 的请求，没有就继续等待直到超时，不回退到其他客户端的请求。
- 任一方缺少 uniqueid 时按旧规则取最后一个新请求并记录 WARN；选中时记录候选摘要，不记录 PIN。

## 用例
| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | A、B 两个控制端并发，B 的请求排在最后 | A 提交到 A 的请求，B 提交到 B 的请求 |
| R-02 | 同名 roth 的三个请求 b1、a、b2，控制端为 A | 只提交 a |
| R-03 | 只有 B 的请求，控制端为 A | 不提交，配对超时 |
| R-04 | A 取消后重试，B 的请求已在基线里，A 的新请求随后出现 | 重试提交到 A 的新请求 |
| R-05 | 基线里有 A 的旧请求，随后出现 A 的新请求 | 只提交新请求 |
| R-06 | Sunshine 不返回 unique_id | 取最后一个新请求，记录 WARN `Sunshine 待配对请求没有 unique_id` |
| R-07 | 控制端没有提供 uniqueid | 取最后一个新请求，记录 WARN `控制端没有提供 Moonlight uniqueid` |
| R-08 | 选中请求时 | 日志含 `client_unique_id`、`selected_pairing_id`、`rule=unique_id` 与候选 `pairing_id/unique_id/地址`，不含 PIN |
| R-09 | 控制端配置已有 uniqueid | 原样返回，不改写配置 |
| R-10 | 控制端配置没有 uniqueid | 生成 Moonlight 格式的值并写入 `[General]`，再次读取相同 |
| R-11 | 控制端 PairDevice | 请求带 uniqueid；读取失败时带空值且配对照常进行 |
| R-12 | 被控端 SubmitPairingPin、控制端 PairDevice 转发 | uniqueid 去空白后原样传到下一层 |

测试代码：
- `apps/host-service/internal/pairing/pairing_test.go`：`TestSubmitPairingPinBindsConcurrentClientsByUniqueID`、`TestSubmitPairingPinSelectsSameUniqueIDAmongSameNamedClients`、`TestSubmitPairingPinNeverFallsBackToOtherClientRequest`、`TestSubmitPairingPinRetriesAfterCancelWithoutTakingOtherClientRequest`、`TestSubmitPairingPinSkipsBaselineRequestOfSameClient`、`TestSubmitPairingPinFallsBackWhenSunshineHasNoUniqueID`、`TestSubmitPairingPinFallsBackWhenClientUniqueIDMissing`、`TestSubmitPairingPinLogsCandidateSummaryWithoutPin`。
- `apps/desktop/internal/moonlight/client_identity_test.go`、`apps/desktop/internal/connector/connector_test.go`（`TestConnectSendsMoonlightUniqueIDWithPairDevice`、`TestConnectPairsWithoutUniqueIDWhenMoonlightIdentityUnreadable`）。
- `apps/host-service/internal/remoteapi/session_service_test.go`（`TestSubmitPairingPinForwardsClientUniqueID`）、`apps/host-service/internal/connection/service_test.go`（`TestPairDeviceForwardsClientUniqueID`）。

## 复现测试先失败的记录
在只改了函数签名的实现上，pairing 包 7 个用例失败（R-01 至 R-04、R-06 至 R-08）；桌面端 `EnsureClientUniqueID` 未定义导致 moonlight 包编译失败，`TestConnectSendsMoonlightUniqueIDWithPairDevice` 失败（收到空 uniqueid）。修复后全部通过。

## 未覆盖
- 上游 Sunshine（Windows 当前交付版本）不返回 `unique_id`，只能按旧规则选择；绑定生效依赖 DeskLink 的 Sunshine 分支在两端交付。
- 该修复不能证明实机 Incorrect PIN 的根因就是 PIN 错绑，需实机按采集步骤核对 `selected_pairing_id` 与 Moonlight 日志中的 uniqueid。
