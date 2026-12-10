# 品牌资源生成
矢量稿与导出文件都由 `build_brand.py` 生成，改动请改脚本后重跑，不要手改 SVG。

## 输出
| 文件 | 用途 |
| --- | --- |
| `apps/desktop/frontend/src/assets/brand/desklink-mark.svg` | 图形标志，透明底，1024 网格 |
| `apps/desktop/frontend/src/assets/brand/desklink-logo.svg` | 横版标志（图形 + 字标），浅色底 |
| `apps/desktop/frontend/src/assets/brand/desklink-logo-dark.svg` | 横版标志，暗色底，"Desk" 改为近白 |
| `apps/desktop/frontend/src/assets/brand/desklink-app-icon.svg` | 应用图标，Apple 图标网格：1024 画布、100 安全边距、连续曲率圆角 |
| `apps/desktop/frontend/src/assets/brand/export/desklink-app-icon-{16..1024}.png` | 应用图标位图 |
| `apps/desktop/frontend/src/assets/brand/export/desklink.icns`、`desklink.ico` | macOS 与 Windows 图标（ico 为铺满版，16 到 256） |
| `apps/desktop/frontend/public/favicon.ico`、`favicon.svg` | 浏览器标签图标（铺满版，16/32/48） |
| `apps/desktop/cmd/desklink/rsrc_windows_{amd64,arm64}.syso`、`apps/installer/cmd/desklink-setup/rsrc_windows_{amd64,arm64}.syso` | Windows exe 内嵌图标资源，由 `winres/` 从 `desklink.ico` 生成；资源编号 3 供 Wails 窗口与托盘、32512 供窗口类，任务栏、标题栏与资源管理器都显示该图标 |

## 输入
| 文件 | 用途 |
| --- | --- |
| `source/Outfit-Bold.ttf` | 字标字体，Outfit Bold（SIL OFL 1.1，许可见 `apps/desktop/frontend/src/assets/licenses/Outfit-OFL.txt`） |
| `source/app-icon-concept.png`、`source/logo-concept-a.png` | 原始概念图，品牌色取自其像素众数，留作溯源 |

品牌色：蓝 `#0168EF`、青 `#00BFB6`、字标深蓝 `#113156`，暗色字标 `#F4F7FB`。字标经 HarfBuzz 排版后转成路径，SVG 不依赖任何字体。

## 重新生成
需要 `rsvg-convert`（librsvg）、`iconutil`（macOS 自带）和 Python 包 `fonttools`、`uharfbuzz`、`pillow`：

```bash
python3 -m venv .venv-brand && .venv-brand/bin/pip install fonttools uharfbuzz pillow
.venv-brand/bin/python tools/brand/build_brand.py
```

在仓库根目录执行；输出路径由脚本相对自身位置计算，与当前目录无关。

`desklink.ico` 更新后重新生成 Windows 资源文件（`tools/brand/winres` 是独立模块，不在 `go.work` 中）：

```bash
cd tools/brand/winres && GOWORK=off go run . -icon ../../../apps/desktop/frontend/src/assets/brand/export/desklink.ico ../../../apps/desktop/cmd/desklink ../../../apps/installer/cmd/desklink-setup
```
