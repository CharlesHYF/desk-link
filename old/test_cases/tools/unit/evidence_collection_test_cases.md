# 实机证据采集脚本单元测试用例
> 测试代码：`tools/diagnostics/tests/collect_evidence_macos_test.sh`、`tools/diagnostics/tests/collect_evidence_windows_test.ps1`
> 执行命令：macOS `bash tools/diagnostics/tests/collect_evidence_macos_test.sh`(`make verify` 在 macOS 上自动执行)；Windows `powershell -NoProfile -ExecutionPolicy Bypass -File tools\diagnostics\tests\collect_evidence_windows_test.ps1`
> 两个测试都只在临时目录内造模拟日志与模拟安装目录，不读写真实的 DeskLink 数据，不修改系统设置。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| EC-001 | P0 | 核心脱敏规则对齐 packages/core/redact | 无 | redact_test_cases.md 中的 18 条向量：邮箱、IPv4、IPv6、带冒号尾缀的 IPv6、tskey、nodekey、code、PIN 与 Password、JSON 字段、引号值、驼峰字段、设备名、回环、时间、非法 IPv4 | 与 Go 实现输出逐行一致 | 与预计一致 | Pass | macOS test_core_redact_vectors；Windows Test-CoreRedactVectors |
| EC-002 | P0 | 配对参数、PEM、密钥串、邮箱、IP 与凭据全部替换 | 无 | 含 Moonlight 配对四步参数、Sunshine 调试行、XML 配对值、--pin、rikey、跨行与行内 PEM、tskey、nodekey、邮箱、tailnet IPv4 与 IPv6、code、token 的 16 行样例 | 20 个敏感值全部消失，替换次数 19，参数名与 uniqueid、uuid、phrase、设备名、端口、回环保留，行数不变，CRLF 保留，PEM 正文逐行替换 | 与预计一致 | Pass | macOS test_redact_log_file；Windows Test-ProtectLogFile |
| EC-003 | P0 | 脱敏幂等 | EC-002 的输出 | 再处理一次 | 替换次数 0，内容不变 | 与预计一致 | Pass | 同上 |
| EC-004 | P0 | 时间窗口截取 | 无 | slog 与 Sunshine 两种行首时间，窗口两端边界，续行；Moonlight 相对时间 | 含两端边界，续行归入前一条，窗口外记录与其续行排除；Moonlight 按文件名起点换算 | 与预计一致 | Pass | macOS test_slice_log_window；Windows Test-LogWindow |
| EC-005 | P1 | 读取 Go 内嵌构建信息 | 无 | 含 version.Version、vcs.revision、vcs.modified、tailscale.com 依赖行的模拟程序文件 | 读出版本、提交号、未提交改动标记与 tailscale.com 版本 | 与预计一致 | Pass | macOS test_read_go_buildinfo；Windows Test-GoBuildInfo |
| EC-006 | P1 | 时间窗口参数校验 | 无 | 同时给开始时间与分钟数；分钟数为 0；结束时间格式错误；只给结束时间与 3 分钟 | 前三种报错(macOS 退出码 2)，最后一种开始时间为结束前 3 分钟 | 与预计一致 | Pass | macOS test_window_arguments；Windows Test-WindowArguments |
| EC-007 | P0 | 完整采集流程 | 临时目录中的模拟日志、连接记录与安装目录；跳过时钟探测 | 固定窗口 2026-12-11 15:43:40 至 15:46:40 | 生成一个 zip；包内有 README、SHA256SUMS、元数据、stream-lines、connection-records、系统概况与窗口日志，没有 raw-full；任何文件不含敏感值；窗口外记录排除；stream-lines 带文件与行号；identifiers 含会话与配对标识；SHA256SUMS 覆盖除自身外全部文件且校验通过；macOS zip 内没有扩展属性条目 | 与预计一致 | Pass | macOS test_full_collection；Windows Test-FullCollection |
