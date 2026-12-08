# Windows 真机 desk-link-sunshine 服务拉起 sunshine.exe 手工验证步骤
> 用途：在 Windows 真机上验证 sunshinesvc.exe 安装到 `sunshine\tools` 后，服务能在控制台用户会话拉起 sunshine.exe，并读取 `sunshine\config\sunshine.conf`
> 类型：手工执行，没有自动化测试代码，CI 无法创建真实 SCM 服务与用户会话；自动化用例见 `test_cases/installer/regression/sunshine_service_tools_layout.md`
> 依据：`docs/decisions.md` 第 31 条、`docs/notes.md` 的 devtest-fixes T2 调查记录

## 前置条件
- Windows 10 或 11 真机（x64 或 ARM64），有一个已登录的控制台用户（session 1），管理员权限的 PowerShell。
- 用 `desklink-bundle` 组装离线包并用 `desklink-setup` 安装，`-sunshine-dir` 指向 Sunshine lite 包解压后的 `Sunshine` 子目录。
- 安装目录以 `C:\Program Files\DeskLink` 为例，数据目录为 `C:\ProgramData\DeskLink`。

## 用例
| 编号 | 优先级 | 步骤 | 预计结果 | 实际结果 | 是否通过 |
| --- | --- | --- | --- | --- | --- |
| WSL-01 | P0 | `Get-ChildItem -Recurse "C:\Program Files\DeskLink\sunshine" -Filter sunshinesvc.exe` | 只有 `sunshine\tools\sunshinesvc.exe` 一个，`sunshine\` 根目录下没有 | | |
| WSL-02 | P0 | `Test-Path "C:\Program Files\DeskLink\sunshine\sunshine.exe"` | 输出 True，与 `tools` 的上一级同目录 | | |
| WSL-03 | P0 | `sc.exe qc desk-link-sunshine` | BINARY_PATH_NAME 为 `"C:\Program Files\DeskLink\sunshine\tools\sunshinesvc.exe"`，后面没有参数，START_TYPE 为 DEMAND_START | | |
| WSL-04 | P0 | 从旧版本覆盖安装后重复 WSL-01 与 WSL-03 | 旧的 `sunshine\sunshinesvc.exe` 不存在，服务 BINARY_PATH_NAME 已指向 tools 子路径，`desk-link` 为自动启动并在运行 | | |
| WSL-05 | P0 | 让 desk-link 启用被控（桌面应用开启被控，或触发 desk-link 启动 Sunshine），再执行 `sc.exe query desk-link-sunshine` | STATE 为 RUNNING | | |
| WSL-06 | P0 | `Get-CimInstance Win32_Process -Filter "Name='sunshine.exe'" \| Select-Object ProcessId,SessionId,ExecutablePath,CommandLine` | 出现 sunshine.exe，SessionId 为控制台会话 ID（通常 1），ExecutablePath 为 `C:\Program Files\DeskLink\sunshine\sunshine.exe`，CommandLine 没有 conf 路径参数 | | |
| WSL-07 | P0 | `Get-Content "C:\Program Files\DeskLink\sunshine\config\sunshine.conf"` | 文件存在，port 为 desk-link 选定的基准端口，bind_address 为 127.0.0.1，`file_state`、`credentials_file`、`pkey`、`cert`、`log_path`、`file_apps` 均为 `C:\ProgramData\DeskLink\sunshine\...` 的绝对路径 | | |
| WSL-08 | P0 | 查看 `C:\ProgramData\DeskLink\sunshine` | 有 `sunshine_state.json`、`desklink-instance.json`、`credentials\`，没有 `sunshine.conf` | | |
| WSL-09 | P0 | 启用被控后 30 秒内查看 desk-link 状态或日志 | Sunshine 健康检查通过，没有 `等待 Sunshine 启动超时` | | |
| WSL-10 | P1 | `Test-NetConnection 127.0.0.1 -Port <conf 里的 port>` | 本机回环可连通；用本机其他网卡 IP 连同一端口不通 | | |
| WSL-11 | P1 | 关闭被控后 `sc.exe query desk-link-sunshine` 与 `Get-Process sunshine` | 服务为 STOPPED，sunshine.exe 随之退出 | | |
| WSL-12 | P1 | 卸载 DeskLink | `C:\Program Files\DeskLink` 与 `C:\ProgramData\DeskLink` 被删除，包含 `sunshine\config\sunshine.conf`；服务与进程不残留 | | |

## 已知缺口
- desk-link 把 `sunshineLaunch.ConfigFile` 传给 Manager 的接线需要 `sunshine.Options`、`daemon.Options` 增加配置文件字段，本任务文件范围不含 `manager.go`、`daemon.go`、`hoststream.go`。接线之前 WSL-07 会看到 conf 仍写在 `C:\ProgramData\DeskLink\sunshine\sunshine.conf`，WSL-06 至 WSL-09 会因 Sunshine 读到空配置而失败，属已知，不是安装布局问题。
