# 内置 Moonlight 关闭 mDNS 发现回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Windows 全新安装后首次连接弹出防火墙提示，macOS 弹出本地网络权限请求 | 安装后第一次配对或串流 | Moonlight 默认开启 mDNS，在全部网卡上监听 UDP 5353，安装器没有为 Moonlight 添加规则 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| MD-01 | 配置目录为空 | 写入 `[General]` 与 `mdns=false` | `apps/desktop/internal/moonlight/preferences_test.go` 的 `TestEnsureConfigDirDisablesMdnsInNewSettings` |
| MD-02 | 已有配置且 `mdns=true`、CRLF 行尾 | 只把该行改为 `mdns=false`，其余内容与行尾不变 | `TestEnsureConfigDirKeepsOtherSettingsWhenDisablingMdns` |
| MD-03 | 缺少键或缺少 `[General]`、已是 false | 分别插入键、补小节、不改动 | `TestDisableMdnsAddsKeyAndGeneralSection` |

## 复现测试先失败的记录
- MD-01 到 MD-03 在修复前失败：旧实现只写 `portable.dat`，不写 Moonlight 配置。

## 未验证
- Windows 与 macOS 实机首次连接不再出现网络权限弹窗，需按实验清单 C1 确认。
