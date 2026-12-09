# Sunshine 托盘与业务通知回归用例
> 创建日期：2026-12-09
> 修改日期：2026-12-09

## 问题
DeskLink 自带的 Sunshine 默认启用托盘。进入等待 PIN 的配对流程时可显示 `Incoming Pairing Request`，点击该通知打开 `/pin`。未选手柄驱动时，托盘更新驱动状态可显示 `Choose a Gamepad Driver`，点击该通知打开 `/config#gamepad_driver`。串流开始、暂停和应用停止各自发出对应的状态通知。

## 根因
`packages/core/sunshine/config.go` 渲染 `sunshine.conf` 时没有覆盖 `system_tray`，沿用上游默认值。运行版本 63d35f702ee9e362e43263742981836ec0710384 的 `config.cpp:890` 记录默认值。`nvhttp.cpp:1007` 调用配对通知，`system_tray.cpp:490` 与 `:880` 分别注册驱动设置页与配对页的点击回调。Windows 日志 `sunshine.log:490`、`:494` 记录了打开 `/config#gamepad_driver` 与 `/pin`。

## 修复
`RenderConfig` 与 `RenderConfigWithOutput` 为自有实例固定写入 `system_tray = disabled`，运行版本的 `to_bool` 将该值解析为 `false`。Sunshine 读取配置后关闭托盘通知。

## 复现测试输出摘录
用 Go overlay 仅移除 `system_tray` 配置项后运行复现测试，以下四项检查均失败。四项都报告 `does not contain "system_tray = disabled\n"`。摘录省略了配置内容与临时文件路径。

```text
--- FAIL: TestRenderConfigDisablesSystemTray (0.00s)
--- FAIL: TestRenderConfigDisablesSystemTrayWithOutputName (0.00s)
--- FAIL: TestWriteConfigPersistsSystemTrayDisabled (0.00s)
--- FAIL: TestWriteConfigWithOverrideDisablesSystemTray (0.00s)
```

移除 overlay 后，同一组测试通过。原始日志见调查目录 `implementation-evidence/sunshine-managed-notify/before.txt` 和 `after.txt`。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-TRAY-001 | RenderConfig 渲染 | 无 system_tray 行，Sunshine 取默认 true | 恰好一行 `system_tray = disabled` | TestRenderConfigDisablesSystemTray |
| RG-TRAY-002 | 指定输出显示器渲染 | 同上 | system_tray 与 output_name 同时存在 | TestRenderConfigDisablesSystemTrayWithOutputName |
| RG-TRAY-003 | 渲染后核对管理接口配置 | 兼容性检查，预期通过 | port、bind_address、origin_web_ui_allowed、credentials_file 保持，无 web_ui_ 开头项、预发布通知项与手柄项 | TestRenderConfigKeepsManagementAPIReachable |
| RG-TRAY-004 | WriteConfig 写入配置文件 | 文件无该行 | 文件含 `system_tray = disabled` | TestWriteConfigPersistsSystemTrayDisabled |
| RG-TRAY-005 | WithConfigFile 覆盖路径后 WriteConfig（Windows 服务模式） | 文件无该行 | 覆盖路径文件含该行 | TestWriteConfigWithOverrideDisablesSystemTray |

测试代码：`packages/core/sunshine/config_test.go`。

## 未验证
单元测试只证明配置文件内容。无托盘模式下启动、配对、串流、停止是否全部正常，以及是否确实不再出现 Sunshine 通知，须在真实 macOS 与 Windows 上实机验收，本任务未执行，由负责人统一安装验证。被控指示完整性审查的缺口清单见 `docs/modules/core/sunshine.md` 的"无托盘模式"一节。
