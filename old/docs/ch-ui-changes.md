# CH UI 组件库改动记录

桌面前端（`apps/desktop/frontend`，由 DeskLink 原型迁入）的组件库从 `/Library/CodeProject/ch-template/vue` 复制而来，以下是相对模板的改动，便于以后同步回模板。

| 位置 | 改动 | 原因 |
| --- | --- | --- |
| `src/utils/icons.ts` | 新增图标 `monitor`、`laptop`、`apple`、`windows`、`power`、`shield`、`lock`、`key`、`plug`、`zap`、`sliders`、`clipboard`、`wifi`、`relay`、`expand` | 设备、系统、连接方式、串流工具条需要的图标，模板没有 |
| `src/style/modules/tokens.css` | `--ch-font` 与 `--ch-font-mono` 去掉 Geist，改为系统字体栈 | 原型不加载任何外部字体 |
| `src/constants/modules/theme.ts` | 新建，承接 `THEME_STORAGE_KEY`、`DEFAULT_THEME`、`MOTION_SPEEDS` | 原来在展示站的 `demoCommon.ts` 里，删除展示站前迁出；存储键改为 `desk-link-theme` |
| `src/types/modules/theme.ts` | 新建，承接 `ThemeState` 等主题类型 | 原来在 `types/modules/demo.ts` |
| `src/composables/useTheme.ts` | 只改了文件头描述 | 去掉"展示页"字样 |
| `src/components/ChSidebar/index.vue` | 两个折叠按钮加 `@mousedown.prevent`，鼠标点击不再把焦点留在按钮上 | 点击后焦点留在按钮上，之后任意按键（含 Shift）会让 `:focus-visible` 命中，出现粗蓝框 |
| `src/style/modules/sidebar-scroll.css` | 折叠按钮键盘焦点环改为 `0 0 0 3px var(--ch-primary-ring)` | 与 `.ch-btn` 一致，比原来 2px 实色内描边轻 |
| `src/components/ChSidebar/index.vue` | 新增 prop `collapsedWidth`（默认 `68px`，与原硬编码值相同），替换常量 `COLLAPSED_WIDTH` | DeskLink 主侧边栏折叠后要 60px |
| `src/style/modules/tokens.css` | `--ch-primary` 改为品牌蓝 `#0168ef`；`--ch-primary-hover` 由 `color-mix` 改为按 OKLCH 亮度推导的固定值（浅色 `#045bd2`，暗色 `#0e6ff6`）；新增 `--ch-primary-active`（浅色 `#004dbb`，暗色 `#0360dd`） | 品牌主色；暗色原来的悬停色混白后白字对比度降到 4.0，不到 AA |
| `src/style/modules/button.css` | `.ch-btn--primary:active` 使用 `--ch-primary-active` | 按下态需要比悬停更深的一档 |
| `src/composables/useTheme.ts`、`src/constants/modules/theme.ts`、`src/types/modules/theme.ts` | 去掉主题状态里的 `accent`，不再在根元素行内写 `--ch-primary` | DeskLink 主色固定为品牌蓝，由令牌文件负责，包括暗色；行内值会盖住令牌，且旧的本地存储里残留 `#3d63f5` |
| `src/utils/confetti.ts` | 读不到主色时的兜底色改为 `#0168ef` | 与主色一致 |
| `src/components/Ch*`、`src/composables/`、`src/utils/` 共 60 余个文件 | `eslint --fix` 在 `return` 前补空行，仅格式化，无行为变更 | 迁入 DeskLink 后 ESLint 进入交付闸门，规则见 `apps/desktop/frontend/eslint.config.js`；其中 17 处嵌套三元暂时豁免，待模板侧改写后同步 |

除 `ChSidebar` 折叠按钮的鼠标聚焦行为和新增的 `collapsedWidth`（默认值不变）外，未改动任何 `Ch*` 组件的 props、slots 或默认行为。主色从模板的 `#3d63f5` 换成品牌蓝，属于有意的视觉改动。

## 新增的应用级组件（不属于组件库）

| 组件 | 作用 |
| --- | --- |
| `src/components/DeskStatePane` | 按原型状态切换空、加载、成功、错误四种内容 |
| `src/components/DeskQualityPicker` | 按目标设备与本机能力的交集给出画质选项 |
| `src/components/DeskBrandLogo` | 横版标志，按 `data-ch-theme` 切换浅色与暗色字标 |

三者在 `main.ts` 中显式注册，命名不带 `Ch` 前缀，避免被组件库的自动注册扫描到。
