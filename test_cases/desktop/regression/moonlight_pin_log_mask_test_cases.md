# Moonlight 输出日志隐藏配对 PIN 回归用例
> 创建日期：2026-12-12

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | 开启 Moonlight 输出记录后，配对时 Moonlight 输出中的 PIN 原样写入配置目录的 `Moonlight-desklink-*.log`，诊断包与日志里出现 PIN 明文 | 开启输出记录，执行配对，让 Moonlight 输出含 PIN 的行 | `Pair` 只在返回的错误信息里把 PIN 替换为 `****`，写日志文件的写入器直接写原始输出 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 开启输出记录时配对，Moonlight 输出 `pairing with pin <PIN> rejected` | 日志文件内容为 `pairing with pin **** rejected`，不含 PIN 明文 | `apps/desktop/internal/moonlight/moonlight_test.go` `TestPairMasksPinInOutputLog` |
| C-02 | PIN 被拆在两次写入中 | 合并后的日志仍把 PIN 替换为 `****`，Flush 后写出剩余内容 | `TestPinMaskingWriterMasksPinSplitAcrossWrites` |

## 复现测试先失败的记录
修复前运行 `cd apps/desktop && go test ./internal/moonlight/ -run TestPairMasksPinInOutputLog`，输出：

- `"pairing with pin 4821 rejected" does not contain "pairing with pin **** rejected"`
- `"pairing with pin 4821 rejected" should not contain "4821"`，`Moonlight 输出日志不得出现配对 PIN 明文`

测试中的 4821 是测试用 PIN，不对应任何真实配对。
