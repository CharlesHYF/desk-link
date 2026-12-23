# 原生窗口与画质折叠行收起动画回归用例
> 创建日期：2026-12-06

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| Q-01 | 原生窗口内出现双重标题栏 | 在 Wails 窗口或浏览器开发模式打开任意路由 | `views/Shell/index.vue` 仍渲染 `.shell__titlebar`（模拟红绿灯、Windows 标题栏按钮与标题），并给窗口加了固定尺寸、圆角与阴影；Wails 窗口本身已是系统原生标题栏 |
| Q-02 | 画质详情行从自定义切回预设时没有收起动画 | 串流页打开画质面板，选自定义后点击任一预设 | 详情行自身的 `.desk-expand` 容器始终在 DOM 中并只切换 `is-open`，该路径的过渡由 `grid-template-rows` 驱动；复现测试确认这一路径的 DOM 行为正确，需保持不回退 |
| Q-03 | 中继提示条件变为 false 时没有收起动画 | 串流页中继连接时打开画质面板，切回直连 | 提示 `ChAlert` 用 `v-if="relayLimited"` 渲染，条件变 false 的同一帧节点被卸载，容器内容高度立即为 0，`grid-template-rows` 没有可过渡的高度；防窥虚拟显示器提示同理 |
| Q-04 | 嵌套折叠容器内层不播放淡出 | 提示区外层与内层同时存在 `.desk-expand` | `.desk-expand.is-open .desk-expand__content` 使用后代选择器，外层展开时内层未展开的内容也变为不透明，改为子代选择器 `.desk-expand.is-open > .desk-expand__inner > .desk-expand__content` |
| Q-05 | 移除模拟窗口框后界面右侧出现一条灰色空隙 | 在使用经典滚动条的内核(Windows WebView2、Chromium)打开任意路由 | `overlay.css` 对 `html` 设了 `scrollbar-gutter: stable`，在根节点预留约 15px 滚动条槽位并用 `--desk-stage-bg` 绘制；原先模拟窗口居中于带内边距的舞台，槽位不明显，窗口框移除后界面铺满内容区，槽位显露为空隙。`desk-app.css` 在 `html` 上重置为 `scrollbar-gutter: auto` |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| S-01 | main、bare、installer 三种布局 | 不渲染 `.shell__titlebar`、`.shell__lights`、`.shell__win-buttons`、`.shell__win-icon`、`.shell__title`，窗口容器类名仍为 `shell__window--<布局>` | `tests/views/shell.test.ts` |
| S-02 | main 布局 | 侧边栏 `.shell__nav` 与内容区 `.shell__content` 保留 | `tests/views/shell.test.ts` |
| S-03 | 被控提示条 | main 布局下 `isBeingControlled` 为 true 时 `.shell__banner-wrap` 带 `is-open`，installer 布局不带 | `tests/views/shell.test.ts` |
| P-01 | compact 模式且预设为自定义 | 详情行容器带 `is-open` | `tests/components/deskQualityPicker.test.ts` |
| P-02 | compact 模式从自定义点击预设 | 详情行容器移除 `is-open`，`.quality__detail` 仍在 DOM 中 | `tests/components/deskQualityPicker.test.ts` |
| P-03 | 中继提示条件由 true 变 false | 提示区外层容器移除 `is-open`，提示文字仍在 DOM 中 | `tests/components/deskQualityPicker.test.ts` |
| P-04 | 中继提示自身容器 | 随 `relayLimited` 切换 `is-open` 与 `aria-hidden`，收起后文字保留 | `tests/components/deskQualityPicker.test.ts` |
| P-05 | compact 模式预设态切到自定义 | 详情行容器由收起变为带 `is-open` | `tests/components/deskQualityPicker.test.ts` |
| S-04 | 根节点滚动条槽位 | `desk-app.css` 的 `html` 规则设置 `scrollbar-gutter: auto`，且 `index.css` 中 `desk-app.css` 在 `overlay.css` 之后导入 | `tests/views/shell.test.ts` |

## 复现测试先失败的记录
- S-01 在修复前失败：`.shell__titlebar: expected true to be false`。
- P-03 在修复前失败：`expected '' to contain '中继连接'`，提示节点已被 `v-if` 卸载。
- P-02 在修复前已通过，说明详情行路径本身没有被 `v-if` 卸载；该用例作为防回退用例保留。jsdom 不执行 CSS 过渡，过渡视觉效果需在浏览器开发模式人工确认。
- S-04 在修复前失败：`expected null not to be null`，`desk-app.css` 中没有 `html` 规则。jsdom 不计算滚动条槽位，实际宽度需在浏览器确认。
