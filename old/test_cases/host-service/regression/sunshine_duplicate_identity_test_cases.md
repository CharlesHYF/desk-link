# 同一客户端证书重复配对记录回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 证据 | 根因 |
| --- | --- | --- | --- |
| R-01 | Mac 控制 Windows 时 GameStream HTTPS 认证失败（401） | Windows Sunshine 日志 14:25:02 `Client certificate identity is not enabled`；14:33 配对表中同一 SHA256 证书有两条 Enabled=True 记录、两个 UUID | Windows 内置 Sunshine v2026.914.233613（提交 63d35f7）`add_authorized_client` 每次配对都追加记录，`is_client_enabled` 在同一证书匹配到第二条时返回 false；DeskLink 没有处理同一客户端再次配对的情况 |
| R-02 | 连接码会话沿用同账号已授权的证书时，结束后撤销了同账号授权 | 源码：上游 #5737 之后 Sunshine 删除旧记录换新编号，`sessionPairingTracker` 把新编号当作本会话新增 | 会话配对归属只按编号对比，没有按证书识别同一身份 |
| R-03 | 14:13 提交 PIN 报 `Client.Timeout exceeded while awaiting headers` | Mac desklink.log 14:13:18 | 已确认机制：Sunshine `/api/pin` 等配对全部完成或 10 秒上限后才响应，DeskLink 管理接口超时也是 10 秒，两者同时到期时看不到 Sunshine 的结果。是否为 14:13 当次的唯一原因未确认，缺少当时的 Sunshine 线程与请求日志 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| DI-01 | 同账号会话中同一证书再次配对（旧版追加） | 同一证书只剩一条启用记录，保留提交前的编号 | `apps/host-service/internal/daemon/hoststream_identity_test.go` `TestRepeatedPairingWithSameCertificateLeavesSingleEnabledIdentity` |
| DI-02 | 连接码会话沿用同账号证书（新版替换） | 会话结束不取消任何配对 | `TestCodeSessionReusingAccountIdentityKeepsItAfterEnd` |
| DI-03 | 连接码会话同名不同证书 | 会话结束取消本次新增编号 | `TestCodeSessionNewIdentityIsStillRevokedAtEnd` |
| DI-04 | 启动时已有历史重复记录 | 取消后加入的重复编号 | `TestSunshineStartRemovesLegacyDuplicateIdentities` |
| DI-05 | 历史重复记录混合启用与禁用 | 只保留禁用记录，不恢复授权 | `TestSunshineStartKeepsDisabledDuplicateIdentityRejected` |
| DI-06 | 同名不同证书、同公钥不同证书、无法解析的证书 | 不合并 | `packages/core/sunshine/paired_identity_test.go` |
| DI-07 | `/api/pin` 响应慢于通用请求超时 | 按 Sunshine 返回的结果判定，调用方期限仍生效 | `packages/core/sunshine/client_test.go` `TestSubmitPinWaitsForPairingCompletionBeyondClientTimeout`、`TestSubmitPinStillHonorsCallerDeadline` |

## 复现测试先失败的记录
- 还原 `hoststream.go`、`hoststream_pairing.go` 并去掉 `hoststream_identity.go` 后，DI-01、DI-02、DI-04 失败。
- 还原 `packages/core/sunshine/client.go` 后，DI-07 第一条失败。

## 未验证
- 真实 Windows Sunshine 63d35f7 上连续两次同证书配对后认证通过、重启后仍通过：需要负责人实机验证。
- 并发配对由 `pairing.Submitter` 的配对锁串行化，本次没有新增并发用例；异常退出后由下次启动的整理覆盖。
