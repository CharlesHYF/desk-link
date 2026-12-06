# 设备页未登录展示与登录按钮位置回归用例
> 创建日期：2026-12-06

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| D-01 | 未登录时设备页仍显示"我的设备"标题、搜索框、设备网格与空列表 | `prototypeState.isSignedIn` 为 false 时打开 `/devices` | `views/Devices/index.vue` 的标题、搜索区与列表没有按登录状态分支，登录提示只是用 `.desk-expand` 折叠的一条附加提示，PRD 3.3 要求"未登录：设备列表区域显示登录引导和连接码入口" |
| D-02 | "去登录"按钮在提示框外面，没有连接码入口 | 同上 | 按钮写成 `ChAlert` 的兄弟节点，与提示文字分处两个 flex 子项；页面也没有"用连接码连接"入口。`ChAlert` 的默认插槽已可放任意内容，无需改组件，`docs/ch-ui-changes.md` 无需登记 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| R-01 | 未登录打开设备页 | 不渲染 `.devices__title`、"我的设备"文字、`.devices__search`、`.devices__grid` 与任何 `.device` 卡片，也不显示空列表文案；显示"未登录 Tailscale"、"去登录"与"用连接码连接" | `tests/views/devices.test.ts` |
| R-02 | 未登录打开设备页 | "去登录"与"用连接码连接"按钮都是 `.ch-alert` 的后代节点 | `tests/views/devices.test.ts` |
| R-03 | 点击两个按钮 | 分别跳转 `/onboarding` 与 `/connect-code` | `tests/views/devices.test.ts` |
| R-04 | 已登录打开设备页 | 不渲染登录引导与两个按钮，显示"我的设备" | `tests/views/devices.test.ts` |

## 复现测试先失败的记录
- R-01 在修复前失败：`AssertionError: expected true to be false`，`.devices__title` 在未登录时仍存在。
- R-02 在修复前失败：`AssertionError: expected false to be true`，`.ch-alert` 内找不到 `data-action="go-login"` 与 `data-action="go-connect-code"` 按钮。
- R-03 在修复前失败：`Cannot call trigger on an empty DOMWrapper`，页面没有这两个按钮。
- R-04 在修复前失败：已登录时登录提示仍在 DOM 中（只是折叠），`expected '本机 · 局域网Tailscale…' not to contain '未登录 Tailscale'`。
- 修复后 `tests/views/devices.test.ts` 全部通过。
