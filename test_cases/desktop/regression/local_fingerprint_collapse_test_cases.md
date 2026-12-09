# 首页证书指纹默认收起回归用例
> 作废（2026-12-10）：本机卡片不再显示连接详情，见 `connect_code_first_use_trust_test_cases.md`。
> 创建日期：2026-12-09

## 需求变更

| 编号 | 变更 | 来源 |
| --- | --- | --- |
| R-01 | 首页本机卡片的证书指纹默认隐藏，按需展开"连接详情"查看 | 负责人 2026-12-09 评审通过 |
| R-02 | 连接码页指纹核对面板提示指向对方首页的"连接详情" | 同上 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 有指纹，首次渲染 | 存在原生 `details`，`open` 为 false，摘要文字"连接详情" | `tests/views/onboarding.test.ts` |
| C-02 | 点击摘要 | 展开并显示四字符分组指纹，再次点击收起 | `tests/views/onboarding.test.ts` |
| C-03 | 键盘操作 | Tab 聚焦原生 `summary`，Enter 与空格均可展开或收起 | `tests/views/onboarding.test.ts` 校验原生控件，浏览器实测按键 |
| C-04 | 指纹为空 | 不渲染连接详情入口与指纹 | `tests/views/onboarding.test.ts` |
| C-05 | 折叠状态 | 局域网 IP、Tailscale 与连接码仍显示 | `tests/views/onboarding.test.ts` |
| C-06 | 连接码页指纹面板 | 提示含"首页"、"连接详情"、"证书指纹"，保留"提交连接码"与"不一致，取消"按钮 | `tests/views/connectCode.test.ts` |

## 回归结果

- 在 `902a0afe` 的前端源码上运行本次新增用例，命令为 `npx vitest run tests/views/onboarding.test.ts tests/views/connectCode.test.ts`，退出码 1，5 项失败、69 项通过。C-01 至 C-04 找不到 `local-details`，C-06 的提示缺少展开"连接详情"的路径。
- 本次改动上运行 `npm test`，828 项通过。原始日志见调查目录 `implementation-evidence/fingerprint-details/before.txt` 和 `after.txt`。
- 在 macOS 的 Chrome 158 中打开模拟数据首页，验证默认隐藏，Tab 可聚焦，Enter、空格和鼠标均可展开与收起。日志见 `implementation-evidence/fingerprint-details/browser.txt`，原生桌面窗口待验收。
