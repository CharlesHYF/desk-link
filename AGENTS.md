# AGENTS.md
DeskLink 重做版，在 [remote-control](https://github.com/Peteroooooooo/remote-control) v1.3.6 上修改，许可为 AGPL-3.0。模块位置与构建命令见 `CLAUDE.md`，方案见本机的 `docs/rebuild-plan.md`。

## 目录
- 根目录是新代码，来自上游，保留了上游的提交历史。
- 旧实现（Go、Wails、Sunshine、Moonlight）已删除，要查时看提交 `e2d63b81` 里的 `old/`。
- `docs/rebuild-plan.md` 含家庭网络信息，本仓库是公开的，不要提交它。

## 改动范围
- 只构建和发布 macOS（Apple 芯片）与 Windows。安卓、iOS、鸿蒙、Linux 的源码保留，不修改。
- 上游已有的文件保持上游的写法，不整体重排，不补文件头。只动需要的行，便于以后挑上游的修复。
- 我们新增的文件遵循下面的 "代码写法"，动手前必须读。没有写到的细则看 charles-coding 对应语言的分册。
- 界面用 egui 实现，布局、配色、组件样子和动画参考 `/Library/CodeProject/ch-template`，不引入 Vue 或 React。

## 代码写法
只对我们新增的文件生效。

### 命名
- 名称说清业务含义，不用单字母（循环下标除外）、`tmp`、`data`、`obj`、`item1` 这类名称，不用拼音。
- 函数名是动词加名词，同一个动作全项目用同一个动词。
- 布尔用 `is`、`has`、`can`、`should` 开头，集合用复数。

### 注释
- 一律用中文，写在被说明对象的上一行，正文最多 3 行，一句话不折行。
- 写清为什么，不复述代码，不写方案比较和排查过程，这些写进 `docs/modules/` 或提交信息。
- 说具体的位置、输入和行为，不用比喻。日志、错误和界面文字同样如此。

### 文件头
源码文件开头写三行：一句话职责、`创建日期：YYYY-MM-DD`、`修改日期：YYYY-MM-DD`，冒号用全角。职责不加前缀，句尾不加句号。改了文件就更新修改日期，创建日期不动。

Python 第一行是 `# -*- coding: utf-8 -*-`，文件头和函数说明用独占首末行的三引号。Rust 文件头用 `/*! */`，Go 用 `//`，Shell、YAML 用 `#`。

### 禁用字符
代码、注释、文档和提交信息里不用弯引号、角引号、全角引号、长破折号和 Emoji。只有两处例外：界面文字引用名称时和上游一样用角引号；处理日志的代码要识别这些字符。

### 各语言
| 语言 | 要求 |
| --- | --- |
| Rust | 非测试代码不用 `.unwrap()`；`unsafe` 上一行写 `// SAFETY:`；一条迭代器链只做一件事；每行最多 120 列；`cargo clippy` 对新文件没有警告 |
| Python | 参数和返回值都写类型；用显式循环，不用推导式、`map()`、`filter()` 和海象运算符；通过 `ruff format --line-length 120` 和 `mypy --strict` |
| Go | 通过 `gofmt` 和 `go vet`；不自写 `Map`、`Filter` 这类辅助函数 |

上游没有统一跑过 `cargo fmt` 和 `clippy`，不要对整个仓库执行格式化。新增的 Rust 文件用 `tools/check_style.sh` 检查排版和 `clippy`，单个文件排版用 `rustfmt --config-path rustfmt.toml < 文件`。

### 组织
- 含义不直观、多处使用或可能调整的数字写成常量，其余直接写。
- Rust 单元测试写在文件末尾，Go 测试和源码同目录。

## 变更类型
| 类型 | 文档 | 测试 |
| --- | --- | --- |
| 新功能 | 先写 `docs/modules/<模块>.md`，确认后再写代码 | 补单元测试，能在虚拟机里测的补进 `tools/vm_*.py` |
| 改需求 | 改对应的模块文档 | 改测试并全部重跑 |
| 修问题 | 文档和实现不一致时才改 | 先写能重现问题的测试并确认它失败，再改代码 |
| 重构 | 不改 | 现有测试全部通过，不改断言、不删用例、不放宽限制 |
| 升级依赖 | 不写 | 重新编译并确认主要功能能用，记录版本变化 |

判断不了时按更严的一类做。

## 汇报
- 先说结果，再说必要的依据。没有实跑的写未验证并说明原因，失败的写出关键输出。
- 有两个以上问题或需要用户决定时，每个问题写清问题描述、存在的隐患和解决方案。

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
- 改了防窥、电源操作或后台服务，跑 `tools/vm_host.py`。它会锁屏、重启和关机，跑之前先备份虚拟机，跑完用备份还原。
- 改了依赖，用 `python3 tools/build_licenses.py` 重新生成第三方许可清单。
- CI 在 `.github/workflows/ci.yml`。合入 `main` 要经过 PR，`ci` 和 `independent-verification` 两项检查都通过，后者读取 `refs/notes/charles-coding-verify` 里由另一个模型写的验证证据。
- 发布前在 `CHANGELOG.md` 写好这个版本的一节，再推送 `v` 开头的标签，`release.yml` 会测试、构建、签名并发布。

## 安全底线
- 不读写、不停止用户自己装的 Sunshine、Tailscale、Moonlight 和 UU 远程。
- 不加遥测。
- 日志和诊断包不得包含验证码、固定密码、私钥、连接码和 IP。
- 程序和脚本默认不读写 macOS 钥匙串，`make-app.sh` 默认用临时签名。`RC_SIGN_MODE=dev-cert` 会用到钥匙串，用户同意后才能用。
- 更新签名的私钥只放在仓库外，不提交，不写进日志。
