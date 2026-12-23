# Moonlight 按地址找到旧主机导致账号直连失败回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 账号直连 Mac 远程 Windows 失败，Windows 远程 Mac 连接后十几秒断开；局域网直连到虚拟机配对提示 PIN 错误 | 控制端 Moonlight 已保存过某台被控端，随后被控端重装（Sunshine 唯一标识变化）或同一回环端口分给了另一台被控端，再发起连接 | Moonlight `stream` / `pair` 按地址 `127.0.0.1:<端口>` 找到已保存的旧主机，只轮询旧唯一标识，日志反复出现 `Found unexpected PC "DeskLink" looking for "DeskLink"`，直到超时退出；被控端记录仍为已配对，不会重新配对 |

实机证据：
- Mac `~/Library/Application Support/DeskLink/moonlight/Moonlight-1796864192.log`（08:56 Mac 远程 Windows）：`Found unexpected PC "DeskLink" looking for "DeskLink"`，之后无串流记录。
- 同目录 `Moonlight.ini`：主机 2 保存 `manualaddress=127.0.0.1`、`manualport=44989`、`uuid=2D13ECCB-...`；主机 1 保存 `manualaddress=::1`、`manualport=41989`、`uuid=1DBBFE82-...`（虚拟机当前 Sunshine 唯一标识）。
- `Moonlight-1796866101.log`（09:28 局域网直连虚拟机）：配对请求发往 `[::1]:41989`，返回 `Incorrect PIN`。

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 同一地址保存了唯一标识不同的旧主机 | 删除旧主机，其余主机重新编号，报告未配对 | `apps/desktop/internal/moonlight/hosts_test.go` `TestReconcileHostRemovesStaleEntryAtSameAddress` |
| C-02 | 同唯一标识的主机保存在旧地址 | 保留配对证书，手动地址改为当前地址 | `TestReconcileHostKeepsPairedEntryAndPointsItToCurrentAddress` |
| C-03 | 同唯一标识的主机没有证书 | 报告未配对 | `TestReconcileHostReportsUnpairedWhenEntryHasNoCertificate` |
| C-04 | 没有 Moonlight 配置文件 | 报告未配对，不报错 | `TestReconcileHostWithoutSettingsFileReportsUnpaired` |
| C-05 | serverinfo 不可用 | 返回错误 | `TestReconcileHostFailsWhenServerInfoUnavailable` |
| C-06 | Windows 配置位置与 CRLF 换行 | 按原换行写回 | `TestReconcileHostHandlesWindowsLayoutAndCRLF` |
| C-07 | 被控端记录已配对但 Moonlight 没有配对 | 忘记配对、结束会话、重新申请会话并用新 PIN 配对后串流 | `apps/desktop/internal/connector/connector_test.go` `TestConnectRepairsWhenMoonlightHasNoPairingForHost` |
| C-08 | 未配对的连接 | 配对前先核对主机 | `TestConnectChecksMoonlightHostBeforePairing` |
| C-09 | 核对失败 | 按被控端记录继续串流 | `TestConnectStreamsWhenMoonlightHostCheckFails` |

## 复现测试先失败的记录
- C-01 至 C-06 修复前编译失败：`launcher.ReconcileHost undefined`。
- C-07 修复前失败：`should have 2 item(s), but has 1`，只申请了一次会话，没有忘记配对。
