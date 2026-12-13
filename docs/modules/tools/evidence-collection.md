# 实机证据采集脚本
> 模块职责：在 macOS 与 Windows 上按时间窗口只读采集 DeskLink、Sunshine、Moonlight 的版本、日志与系统概况，输出脱敏 zip，供两端对照分析
> 所属位置：`tools/diagnostics/collect-evidence-macos.sh`、`tools/diagnostics/collect-evidence-windows.ps1`，测试在 `tools/diagnostics/tests/`
> 关联服务：docs/modules/core/redact.md(脱敏规则对齐)、docs/modules/host-service/diagnostics.md(界面导出的诊断包)
> 使用说明：docs/guides/real-device-test.md

## 功能描述
与界面导出的诊断包相比，这两个脚本面向实机测试失败后的现场：不依赖 desk-link 服务在运行，按时间窗口截取日志，并汇总版本、提交号、串流参数行、连接记录、显示器与网络接口。脚本只读，不修改任何配置，不需要管理员权限；读不到的项写进 `metadata/collection-status.json` 后跳过。

## 参数
| macOS | Windows | 说明 |
| --- | --- | --- |
| `--start "YYYY-MM-DD HH:MM:SS"` | `-Start` | 窗口开始，本机本地时间 |
| `--end "YYYY-MM-DD HH:MM:SS"` | `-End` | 窗口结束，缺省为当前时间 |
| `--minutes N` | `-Minutes N` | 取结束时间前 N 分钟，与开始时间只能给一个；都不给时取 30 分钟 |
| `--output DIR` | `-Output DIR` | 输出目录，缺省为桌面 |
| 无 | `-InstallDir DIR` | 安装目录，缺省取卸载项 InstallLocation，再缺省为 `%ProgramFiles%\DeskLink` |

参数错误时 macOS 脚本退出码为 2，Windows 脚本抛出异常。环境变量 `DESKLINK_EVIDENCE_SKIP_CLOCK_PROBE=1` 跳过网络时间探测，供测试使用。

## 日志位置与依据
| 日志 | macOS | Windows | 代码依据 |
| --- | --- | --- | --- |
| 桌面端 | `~/Library/Logs/DeskLink/desklink.log*` | `%LOCALAPPDATA%\DeskLink\logs\desklink.log*` | `packages/core/logging/logdir.go:16-30`，文件名 `apps/desktop/cmd/desklink/main.go:176` |
| desk-link 服务 | `/Library/Logs/DeskLink/desk-link.log*`，launchd 输出 `core.log` | `%ProgramData%\DeskLink\logs\desk-link.log*` | `apps/host-service/internal/daemon/logdir.go:22-35`、`packages/core/macdeploy/layout.go:122-124`、`packages/core/macdeploy/plist.go:34`；Windows 布局 `apps/installer/internal/layout/layout.go:239-254` |
| Sunshine | `/Library/Application Support/DeskLink/sunshine/runtime/sunshine.log*` | `sunshine.conf` 的 `log_path`，读不到时为 `%ProgramData%\DeskLink\sunshine\sunshine.log*` | `packages/core/sunshine/layout.go:147-149`、`packages/core/sunshine/config.go:85`、`packages/core/macdeploy/layout.go:108-110`、`apps/host-service/internal/daemon/options.go:127-132` |
| Moonlight | `~/Library/Application Support/DeskLink/moonlight/Moonlight-*.log` | `%APPDATA%\DeskLink\moonlight\Moonlight-desklink-*.log` | `apps/desktop/internal/moonlight/moonlight.go:58`、`:114`、`:227`(`os.UserConfigDir()` 下 `DeskLink/moonlight`) |
| 连接记录 | `/Library/Application Support/DeskLink/connection-records.json`(仅 root 可读) | `%ProgramData%\DeskLink\connection-records.json` | `apps/host-service/internal/records/records.go:24-25` |

## 业务流程
1. 解析并校验时间窗口。
2. 逐个日志文件脱敏到临时工作目录，再按行首时间截取窗口内的记录放进包内；没有时间戳的续行归入前一条，Moonlight 行首相对时间按文件名里的进程起点换算。包内不含窗口外的日志与未脱敏原文。
3. 记录程序路径、SHA-256、文件版本；Go 程序另外从内嵌构建信息读取 DeskLink 版本、提交号、是否有未提交改动与 tailscale.com 版本(tsnet 版本)，写到 `metadata/buildinfo/`。
4. 读取桌面端 `Build Info:` 行、Sunshine 与 Moonlight 版本行、tailnet 节点与转发启动行，汇总窗口内的 session_id、pairing_id、device_id 与 uniqueid。
5. 汇总串流参数行到 `metadata/stream-lines.txt`，每行带包内文件与行号：Sunshine 的分辨率、刷新率、请求帧率、编码器、码率、最低帧率目标、会话开始与客户端连上；Moonlight 的视频格式、码率、包大小、垂直同步与解码器。
6. 脱敏后复制连接记录；采集系统版本、显示器(不含序列号)、网络接口(不含 MAC，地址脱敏)、端口快照与时钟偏差(macOS `sntp`，Windows `w32tm`)。
7. 写 README 与元数据，生成 `SHA256SUMS.txt`，打包 zip：macOS 用 `ditto -c -k --norsrc --noextattr --keepParent`，Windows 用 `System.IO.Compression`，条目统一用 `/` 分隔。

## 脱敏规则
按顺序处理每一行，结果幂等：
1. PEM 块逐行替换为 `[已移除 PEM]`，不删行。
2. 与 `packages/core/redact` 一致：`tskey-` 与 `nodekey:` 等密钥串替换为 `[已移除密钥]`；邮箱只留首字符与域名；非回环 IPv4 末段、非回环 IPv6 末组替换为 `x`；`code`、`password`、`pin`、`token`、`credential`、`secret` 字段值替换为 `***`。
3. Moonlight 配对与串流参数(`salt`、`clientcert`、`clientchallenge`、`serverchallengeresp`、`clientpairingsecret`、`serverchallenge`、`pairingsecret`、`challengeresponse`、`plaincert`、`encodedcipher`、`rikey`、`rikeyid`、`pin`)的值以 `name=value`、`name -- value`、`<name>value` 与 `--pin value` 形式出现时替换为 `***`。

保留参数名、uniqueid、请求 uuid、phrase、设备名、端口与回环地址。

## 异常与降级
| 场景 | 处理 |
| --- | --- |
| 目录或文件不存在 | 状态 `missing`，继续其他项 |
| 无读取权限(如 root 专属的连接记录) | 状态 `unreadable`，提示可提权重跑 |
| 时间服务器不可达 | 状态 `failed`，README 说明手工换算方法 |
| Sunshine 未运行 | serverinfo 状态 `failed`，其余照常 |
| 时间参数错误 | macOS 退出码 2，Windows 抛出异常，不产生 zip |

## 测试
- macOS：`bash tools/diagnostics/tests/collect_evidence_macos_test.sh`，已接入 `scripts/test.sh`，只在 macOS 上执行。
- Windows：`powershell -NoProfile -ExecutionPolicy Bypass -File tools\diagnostics\tests\collect_evidence_windows_test.ps1`，需在 Windows 上手动执行，CI 未接入。
- 用例见 `test_cases/tools/unit/evidence_collection_test_cases.md`。
