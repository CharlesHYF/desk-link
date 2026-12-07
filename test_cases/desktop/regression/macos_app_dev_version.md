# build-macos-app 未内置 Sunshine 时应用包不是开发版本回归用例
> 创建日期：2026-12-07

## 现象
不带 `SUNSHINE_APP` 执行 `make build-macos-app` 或 `make run-desktop`，应用包版本是提交号（如 `2424bba`），部署时 `checkSunshineBundle` 返回 `ErrSunshineBundleMissing`，无法完成部署。
## 根因
Makefile 的 `VERSION` 默认取 `git describe`，`build-macos-app` 把它原样经 `LDFLAGS` 传入；`apps/desktop/internal/setup/deploy.go` 只在版本等于 `devVersion`（`0.0.0-dev`）时允许缺少 Sunshine.app。
## 修复
Makefile 新增 `MACOS_APP_VERSION`：显式给 `VERSION` 用该值；未给且 `SUNSHINE_APP` 为空用 `0.0.0-dev`；未给但 `SUNSHINE_APP` 非空取 `git describe`。只有 `build-macos-app` 使用它，其他目标的版本来源不变。
## 用例
| 编号 | 步骤 | 期望 |
| --- | --- | --- |
| R-01 | `make -n build-macos-app \| grep -c 'Version=0.0.0-dev'` | 输出不小于 1（修复前输出 0，命令行里是 `Version=<提交号>`） |
| R-02 | `make -n build-macos-app \| grep -o 'Version=[^ "]*'` | 只出现 `Version=0.0.0-dev`，不出现 `git describe` 的值 |
| R-03 | `make -n build-macos-app SUNSHINE_APP=/tmp/x/Sunshine.app \| grep -o 'Version=[^ "]*'` | 输出 `git describe --tags --always --dirty` 的结果，不含 `0.0.0-dev` |
| R-04 | `make -n build-macos-app VERSION=1.2.3 \| grep -o 'Version=[^ "]*'` | 输出 `Version=1.2.3`；环境变量 `VERSION=1.2.3 make -n build-macos-app` 同样 |
| R-05 | `make -n build-desktop \| grep -o 'Version=[^ "]*'` | 仍为 `git describe` 的结果 |
| R-06 | `make -n run-desktop`（macOS） | 输出含 `Version=0.0.0-dev` 与 `open bin/DeskLink.app` |
| R-07 | `make build-macos-app` 后 `plutil -lint bin/DeskLink.app/Contents/Info.plist`、`plutil -p` 与 `strings bin/DeskLink.app/Contents/MacOS/desklink \| grep -c 0.0.0-dev` | `OK`；`CFBundleShortVersionString` 为 `0.0.0-dev`；计数不小于 1 |
测试代码：Makefile 配方的干跑输出由上表命令检查，没有独立的自动化测试代码；`deploy.go` 的 `devVersion` 判定由现有单元测试覆盖，本次未改动。
