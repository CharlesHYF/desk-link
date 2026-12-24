# AGENTS.md
DeskLink 重做版，在 [remote-control](https://github.com/Peteroooooooo/remote-control) v1.3.6 上修改，许可为 AGPL-3.0。模块位置与构建命令见 `CLAUDE.md`，方案见本机的 `docs/rebuild-plan.md`。

## 目录
- 根目录是新代码，来自上游，保留了上游的提交历史。
- `old/` 是旧实现（Go、Wails、Sunshine、Moonlight），只作参考，不再修改，不参与构建和测试。
- 从 `old/` 取用代码时复制到新目录再改，新代码不得引用 `old/` 里的文件。
- `docs/rebuild-plan.md` 含家庭网络信息，本仓库是公开的，不要提交它。

## 改动范围
- 只构建和发布 macOS 与 Windows。安卓、iOS、鸿蒙、Linux 的源码保留，不修改。
- 上游已有的文件保持上游的写法，不整体重排，不补文件头。只动需要的行，便于以后挑上游的修复。
- 我们新增的文件遵循 `old/AGENTS.md` 第 1 至 6 节：中文注释、文件头三行、块注释写法、命名规则。动手前必须读。
- 交流格式、固定状态词和结果汇报沿用 `old/AGENTS.md` 第 7 节，变更类型和提交粒度沿用第 8 节。
- 界面用 egui 实现，布局、配色、组件样子和动画参考 `/Library/CodeProject/ch-template`，不引入 Vue 或 React。

## 分支与提交
- 任务分支为 `feature/<任务>`，写代码在 `agents/feature/<任务>-<n>`，不直接改 `main`。
- 一次提交只做一件事。补漏洞、升级依赖、改功能分开提交。
- 提交信息不加任何 AI 署名。
- 从上游挑来的提交，在提交信息里写明上游的提交号。
- `upstream` 远端只用来拉取，不能推送。不要推送上游的版本标签，它们会触发发布流程。

## 交付前
- 跑受影响模块的 `cargo test --locked`，全部通过才算完成。
- 两个系统都要编译通过。在 Mac 上编 Windows 版用 `x86_64-pc-windows-gnu` 目标，需要 Homebrew 的 `mingw-w64`。
- Windows 版在虚拟机里和上一版对比，帧率下降超过 5% 不合入。用 `tools/vm_compare.py run` 各跑几次，再用 `diff` 比较；跑的时候本机不要同时编译。
- `apps/rc-relay/tests/relay.rs` 里有一个测试要用 `127.0.0.2`，macOS 默认没有这个地址，要编成 Windows 程序在虚拟机里跑。
- 没有实跑的检查写成未验证，不写成通过。
- 改了安装、更新或远程协助，再跑 `tools/vm_installer.py`、`tools/vm_update.py`、`tools/vm_assist.py`，它们在 Windows 测试虚拟机里检查，跑完会自己清理。
- 改了防窥、电源操作或后台服务，跑 `tools/vm_host.py`。它会锁屏、重启和关机，跑之前先备份虚拟机，跑完用备份还原
- 改了依赖，用 `python3 tools/build_licenses.py` 重新生成第三方许可清单。
- CI 在 `.github/workflows/ci.yml`，还没有推送运行过。CI 全部通过之前不合入 `main`。

## 安全底线
- 不读写、不停止用户自己装的 Sunshine、Tailscale、Moonlight 和 UU 远程。
- 不加遥测。
- 日志和诊断包不得包含验证码、固定密码、私钥、连接码和 IP。
- 程序和脚本默认不读写 macOS 钥匙串，`make-app.sh` 默认用临时签名。`RC_SIGN_MODE=dev-cert` 会用到钥匙串，用户同意后才能用。
- 更新签名的私钥只放在仓库外，不提交，不写进日志。
