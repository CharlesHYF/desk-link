# make build-macos-app 应用包构建手工验证步骤
> 用途：在 macOS 上验证 `scripts/build-macos-app.sh` 产出的 `bin/DeskLink.app` 结构、内置 Sunshine.app 与 Moonlight.app 的复制和参数校验
> 类型：手工执行。签名与原生文件选择器自动化回归见 `test_cases/desktop/regression/macos_app_bundle_identity.md`，Moonlight 定位用例见 `test_cases/desktop/unit/moonlight_test_cases.md`。

## 前置条件
- macOS，已安装 Go 与 Node.js，已执行 `make frontend-install`。
- 准备可严格验签的 Sunshine.app 与 Moonlight.app，分别保存到下文的 `$SUNSHINE_APP` 和 `$MOONLIGHT_APP` 路径。
- macOS 权限修复本地验收使用维护提交 `89be477e5caeb6724b6ba83e515d7134b36dde9e` 的完整 Sunshine 开发归档，SHA-256 为 `159ad3964ab179035c9dfaa969cc5296b1daa5110d70cb53cd7a2cbdd941cf12`。用 `ditto -x -k` 解压到隔离目录，严格验签后将其中的 Sunshine.app 传给构建命令。该候选仅验证 macOS 26.5.1 arm64，实际依赖要求至少 macOS 26.0。发行版还需兼容目标系统的完整构建与发布签名。旧 Sunshine 权限接口返回 HTTP 404 时更换为包含权限接口的构建。

## 用例
| 编号 | 优先级 | 步骤 | 预计结果 | 实际结果 | 是否通过 |
| --- | --- | --- | --- | --- | --- |
| BA-01 | P0 | `make build-macos-app` | 退出码 0，输出两行 `跳过：未指定 ...`，`plutil -lint` 输出 `Info.plist: OK`，版本字段为 `0.0.0-dev` | | |
| BA-02 | P0 | `ls -l bin/DeskLink.app/Contents/MacOS/desklink bin/DeskLink.app/Contents/Resources/desk-link` | 两个文件存在且带可执行位 | | |
| BA-03 | P0 | `plutil -p bin/DeskLink.app/Contents/Info.plist` | `CFBundleIdentifier` 为 `com.desklink.app`，`CFBundleExecutable` 为 `desklink`，`CFBundleName` 为 `DeskLink`，`CFBundlePackageType` 为 `APPL`，两个版本字段为构建版本去掉非法字符后的值：不带 `SUNSHINE_APP` 时为 `0.0.0-dev` | | |
| BA-04 | P0 | `make build-macos-app SUNSHINE_APP="$SUNSHINE_APP" MOONLIGHT_APP="$MOONLIGHT_APP"` | `Contents/Resources/Sunshine.app` 与 `Moonlight.app` 整包出现，内部文件齐全且分别通过严格验签 | | |
| BA-05 | P0 | `make build-macos-app SUNSHINE_APP=/tmp/none.app` | 输出 `[NG] SUNSHINE_APP 路径不存在或不是目录`，退出码非 0 | | |
| BA-06 | P1 | `make build-macos-app MOONLIGHT_APP=/tmp/fake` | 输出 `[NG] MOONLIGHT_APP 必须以 .app 结尾`，退出码非 0 | | |
| BA-07 | P1 | 先执行 BA-04 再执行 BA-01 | 签名及验签后替换旧应用包，旧的 Sunshine.app 与 Moonlight.app 不残留 | | |
| BA-08 | P1 | `make build-macos-app VERSION=v1.2.3-4-g_abc` | 版本字段为 `1.2.3-4-gabc` | | |
| BA-09 | P2 | 在非 macOS 系统执行 `bash scripts/build-macos-app.sh` | 输出 `[NG] build-macos-app 只能在 macOS 上执行`，退出码 1 | | |
| BA-10 | P1 | `make run-desktop`（macOS） | 先构建应用包，再 `open bin/DeskLink.app` 启动桌面应用，应用包版本为 `0.0.0-dev`，可以完成部署 | | |
| BA-11 | P0 | `make build-macos-app SUNSHINE_APP="$SUNSHINE_APP"`（不带 `VERSION`） | 版本字段为 `git describe --tags --always --dirty` 的结果 | | |
| BA-12 | P0 | 执行 `codesign --verify --deep --strict --verbose=2 bin/DeskLink.app`，并对内置的两个应用包分别执行同一检查 | 根应用与内置应用均通过严格验签，根应用显示 `satisfies its Designated Requirement` | | |
| BA-13 | P0 | 从隔离构建产物的 `Contents/Resources/Sunshine.app/Contents/MacOS/<CFBundleExecutable>` 执行 `--help` | 本地开发 Sunshine 能加载依赖并打印帮助，退出码为 0 | | |

## 记录约定
结果为不通过时，把终端输出原文贴到备注，并写明现象。
