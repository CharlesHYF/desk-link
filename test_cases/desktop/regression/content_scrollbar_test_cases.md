# 主窗口内容区滚动条回归用例
> 创建日期：2026-12-12
> 修改日期：2026-12-12

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | 主窗口内容区在内容超出高度时显示系统滚动条，占用约 15 px 宽度，与固定窗口的设计不符 | 窗口高度小于页面内容高度时打开设备、被控或设置页 | `.shell__content` 为 `overflow-y: auto`，未隐藏滚动条 |

## 用例

| 编号 | 场景 | 期望 | 验证方式 |
| --- | --- | --- | --- |
| C-01 | 浏览器开发模式（Chromium，与 Windows WebView2 同内核），视口 1000x320，依次打开 `#/devices`、`#/settings`、`#/host` | `.shell__content` 的 `offsetWidth - clientWidth` 为 0，`scrollHeight` 大于 `clientHeight` 时 `scrollTop` 可设置为非 0 | 2026-12-12 实测：三个页面滚动条占宽均为 0，`scrollHeight` 330、`clientHeight` 320，`scrollTop` 可到 10；临时恢复 `scrollbar-width: auto` 与 `::-webkit-scrollbar` 后占宽为 15，与修复前一致 |
| C-02 | macOS 桌面应用（WKWebView） | 内容区不显示滚动条，触控板与滚轮仍可滚动 | 手工确认，jsdom 不计算滚动条，未写自动化测试 |
