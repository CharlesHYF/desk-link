# 连接码直连画质降级日志回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 用连接码连接 192.168.37.128 时，桌面端日志每次连接记 WARN"构建连接画质失败，按默认画质连接 … error=对方设备不在线" | 两端未登录 tailnet，Mac 用连接码连接 Windows，查看 `~/Library/Logs/DeskLink/desklink.log` | 连接码直连以 IP 作设备 ID，`BuildConnectQuality` 经本机服务 `GetPeerHostInfo` 查对端，服务端 `FindPeer` 只按 tailnet StableNodeID 匹配，必然返回对方设备不在线；模块文档约定此时按默认画质连接，属于预期情况却记成 WARN |
| R-02 | 01:19:12 与 01:19:13 各一条 | 同上 | 两次连接尝试：首次因证书未核对失败，用户确认后再次提交，每次构建一次；不是同一次连接重复构建。首次信任证书后首次连接只有一次尝试（见 `connect_code_first_use_trust_test_cases.md`） |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | IPv4、IPv6、tailnet IP 作设备 ID 构建连接画质 | 返回 `ErrConnectQualityUnavailable`，不查询对端设备信息 | `apps/desktop/internal/streaming/service_test.go` `TestBuildConnectQualityReturnsUnavailableForIPAddressWithoutQueryingPeer` |
| C-02 | 连接码直连拿到 `ErrConnectQualityUnavailable` | 按默认画质连接，只记一条 INFO，不记 WARN | `apps/desktop/internal/deskservice/connect_test.go` `TestConnectByDeviceCodeQualityUnavailableLogsInfoInsteadOfWarn`（2026-12-12 由 `TestConnectByCodeQualityUnavailableLogsInfoInsteadOfWarn` 改名） |
| C-03 | 其他构建失败 | 仍记一条 WARN 并按默认画质连接 | `TestConnectByDeviceCodeQualityBuildFailureConnectsWithDefaultsAndWarnsOnce` |

## 复现测试先失败的记录
- C-01、C-02 修复前编译失败：`undefined: deskservice.ErrConnectQualityUnavailable`、`undefined: ErrConnectQualityUnavailable`。

## 已知遗留
- 实机日志 01:19:24 与 01:22:37 另有 `Binding call failed: Bound method returned an error: 对方设备不在线`，来自串流期间界面按 IP 读取画质可选项，原因相同（本机服务不支持按 IP 读取对端设备信息），本次不处理。
