# 同账号自动配对两台真机实测步骤
> 用途：两台真机上验证 PRD 3.4 的同账号自动配对与串流，覆盖 `docs/modules/desktop/moonlight.md`、`docs/modules/host-service/connection.md`、`pairing.md` 描述的行为
> 类型：手工实测，没有对应的自动化测试代码；单元测试用例见 `test_cases/desktop/unit/` 与 `test_cases/host-service/unit/`
> 关联图：`docs/diagrams/auto-pair.png`

## 前置条件
### 设备与账号
- 两台电脑，分别作被控端与控制端（macOS 与 Windows 任意组合，建议两个方向各测一遍）。
- 两台电脑登录同一个 Tailscale 账号，在各自的 desk-link 服务里完成登录（服务日志出现 `tailnet 登录完成`，状态为 Running；Windows 安装版没有日志文件，改用下文前台运行查看）。
- 账号不一致、正被控两条用例需要额外的另一账号与另一台同账号电脑，见各用例前置。

### 被控端
按下面三种方式任选其一，推荐前两种，它们不需要设置 `DESKLINK_SUNSHINE_BIN`。
- 安装版（Windows）：运行 `DeskLink-Setup-<版本>-windows-x64.exe` 安装。`desk-link` 服务自动启动并定位 `<安装目录>\sunshine\sunshine.exe`，`desk-link-sunshine` 为手动启动，由 `desk-link` 写好 `sunshine.conf` 后启动。`desk-link` 只把日志写到标准错误，作为 Windows 服务运行时没有日志文件，`C:\ProgramData\DeskLink\logs` 目录为空；需要核对日志时，用管理员终端执行 `sc stop desk-link` 停止服务，再前台运行 `<安装目录>\desk-link.exe run`，日志写在该终端，核对完 Ctrl+C 并执行 `sc start desk-link` 恢复服务。
- 部署版（macOS）：执行 `make build-macos-app SUNSHINE_APP=<Sunshine.app> MOONLIGHT_APP=<Moonlight.app>`，把 `bin/DeskLink.app` 拖进"应用程序"打开，在部署页授权，`desk-link` 服务按 `/Library/Application Support/DeskLink/bin/Sunshine.app` 自动定位 Sunshine。服务日志在 `/Library/Logs/DeskLink/core.log`。
- 开发覆盖（仅开发机）：准备 Sunshine 二进制，设置环境变量 `DESKLINK_SUNSHINE_BIN` 为它的绝对路径，Sunshine 以子进程启动，不经过系统服务；开发时用 `DESKLINK_DATA_DIR` 指向用户目录（macOS 系统目录需要 root），要启动 Sunshine 时该路径里必须带以 DeskLink 开头的目录名，例如 `~/DeskLink-dev`；再前台运行 `make run-host-service`（或直接运行 `bin/desk-link`），日志写在这个终端的标准错误里。

三种方式启动后日志（Windows 安装版为前台运行的终端输出）都应依次看到 `Sunshine 已启动`、`tailnet 状态变化`、`被控端端口转发已启动`。最后确认允许被远程控制为开（默认状态以 `GetLocalStatus` 返回为准）。

### 控制端
1. Moonlight 定位顺序为 `DESKLINK_MOONLIGHT_BIN`、内置位置（Windows `<安装目录>\moonlight\Moonlight.exe`，macOS `DeskLink.app/Contents/Resources/Moonlight.app`）、系统安装位置（macOS `/Applications/Moonlight.app`，Windows `%ProgramFiles%\Moonlight Game Streaming\Moonlight.exe`）。安装版与部署版已内置 Moonlight，但内置位置只对随安装包放置的 `desklink` 程序生效；第 3 步编译到 `bin/desklink-connect` 的控制端命令不在应用包或安装目录内，不会使用内置 Moonlight。该命令需要先在系统安装位置装好 Moonlight，或设置 `DESKLINK_MOONLIGHT_BIN` 指向内置的可执行文件（Windows `<安装目录>\moonlight\Moonlight.exe`，macOS `/Applications/DeskLink.app/Contents/Resources/Moonlight.app/Contents/MacOS/Moonlight`）；开发覆盖时同样设置 `DESKLINK_MOONLIGHT_BIN` 为可执行文件绝对路径。
2. 安装版与部署版的 `desk-link` 服务已在后台运行，不需要再执行 `make run-host-service`。开发覆盖时同样设置 `DESKLINK_DATA_DIR`（与本机 desk-link 服务一致），前台运行 `make run-host-service`。
3. 构建控制端命令：`cd apps/desktop && go build -o ../../bin/desklink-connect ./cmd/desklink-connect`。

### 取得被控端 device_id
`device_id` 是对端的 Tailscale StableNodeID，没有图形界面时用本地接口查询：
1. 在控制端打开数据目录下的 `local-api.json`（安装版为 `C:\ProgramData\DeskLink`，部署版为 `/Library/Application Support/DeskLink`，开发覆盖为 `DESKLINK_DATA_DIR`），读出 `address` 与 `token`。
2. 执行：`curl -s -X POST http://<address>/desklink.v1.LocalService/ListPeerLinks -H "Authorization: Bearer <token>" -H "Content-Type: application/json" -d '{}'`。
3. 在返回的链路里按 `name` 找到被控端，取它的 `deviceId`（即 `device_id`）。被控端不在列表里说明两端尚未进入同一 tailnet。

### 日志与文件位置
| 内容 | 位置 |
| --- | --- |
| 两端 desk-link 服务日志 | 部署版为 `/Library/Logs/DeskLink/core.log`，Windows 安装版与开发覆盖为前台运行 `desk-link` 的终端标准错误 |
| 进度与失败文案 | 控制端 `desklink-connect` 终端，进度在标准输出，失败在标准错误 |
| Sunshine 日志 | 被控端 `<数据目录>/sunshine/sunshine.log`，部署版另有 `/Library/Logs/DeskLink/sunshine.log` |
| 控制端设备记录 | 控制端 `<数据目录>/connections.json`，字段 `loopback_base`、`is_paired` |
| Moonlight 独立配置 | macOS `~/Library/Application Support/DeskLink/moonlight`，Windows `%AppData%\DeskLink\moonlight` |

### 记录约定
- 每条用例末尾的记录表由实测人填写；耗时从执行命令起算，取秒数。
- 结果为不通过时，把终端输出原文贴进日志位置所指的文件，并在备注写现象。
- 全部用例的结论回写 `docs/notes.md` 待实测清单对应项。

## 用例总览
| 编号 | 优先级 | 场景 |
| --- | --- | --- |
| M-001 | P0 | 首次连接自动配对并出画面 |
| M-002 | P0 | 再次连接跳过配对 |
| M-003 | P0 | 会话结束后两端清理 |
| M-004 | P0 | 本机断开 |
| M-005 | P1 | 被控端关闭被控 |
| M-006 | P1 | 账号不一致 |
| M-007 | P1 | 被控端正被控 |
| M-008 | P1 | 配对超时 |
| M-009 | P1 | Moonlight 路径错误 |
| M-010 | P0 | 回环端口被占用导致端口变化后仍不重新配对 |
| M-011 | P1 | 忘记配对后重新配对 |
| M-012 | P0 | Moonlight 独立配置目录不影响用户自己的 Moonlight |

## M-001 首次连接自动配对并出画面
优先级：P0

### 前置与步骤
- 前置：两端 desk-link 服务已运行；控制端没有该设备的配对记录（全新环境，或先执行 `desklink-connect -device <device_id> -forget`）；被控端已开启允许被远程控制。
- 步骤：
  1. 控制端执行 `desklink-connect -device <device_id>`。
  2. 观察终端进度与被控端、控制端屏幕。
  3. 在控制端 Moonlight 窗口里移动鼠标、输入文字，确认被控端有响应。

### 预期结果
- 终端依次打印 `[1/4] 检查网络`、`[2/4] 验证身份`、`[3/4] 配对`、`[4/4] 启动画面`，随后打印 `已连接 <设备名>，按 Ctrl+C 结束`。
- 全程没有任何 PIN 输入框，也没有打开 Sunshine 管理网页。
- 控制端出现被控端桌面画面，键盘鼠标可操作。
- 被控端日志有 `Sunshine 已启动` 与 `被控端端口转发已启动`；控制端 `connections.json` 中该设备 `is_paired` 为 true，`loopback_base` 有值。
- 耗时参考 PRD 目标：首次连接 8 秒内（待实测修正，见 docs/notes.md）。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-002 再次连接跳过配对
优先级：P0

### 前置与步骤
- 前置：M-001 已通过并正常结束会话；两端服务保持运行。
- 步骤：
  1. 控制端再次执行 `desklink-connect -device <device_id>`。
  2. 观察终端进度。

### 预期结果
- 终端打印 `[1/4]`、`[2/4]`、`[4/4]`，不出现 `[3/4] 配对`。
- 被控端日志没有新的配对提交，Sunshine 管理界面没有新的待配对请求。
- 出现画面，操作正常。
- 耗时参考 PRD 目标：再次连接 4 秒内（待实测修正）。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-003 会话结束后两端清理
优先级：P0

### 前置与步骤
- 前置：已按 M-001 或 M-002 建立连接并出画面。
- 步骤（分两种结束方式各做一遍）：
  1. 方式一：在 `desklink-connect` 终端按 Ctrl+C。
  2. 方式二：重新连接后，直接关闭 Moonlight 窗口。
  3. 结束后控制端执行 `ps` 或任务管理器检查 Moonlight 进程；用 `lsof -nP -iTCP:<loopback_base>`（macOS）或 `netstat -ano | findstr <loopback_base>`（Windows）检查回环端口监听。
  4. 被控端检查 Sunshine 是否仍有进行中的串流，并查看服务日志。
  5. 立即再次连接，确认被控端不再返回正被控。

### 预期结果
- 方式一终端打印 `已结束连接，会话已清理`，方式二打印 `Moonlight 已退出，会话已清理`，退出码均为 0。
- 控制端：Moonlight 进程已退出；回环转发端口不再监听。
- 被控端：服务日志有 `会话已结束，已关闭 Sunshine 串流`；Sunshine 没有进行中的串流；Sunshine 进程本身仍在运行。
- 步骤 5 的新连接成功，没有 `正在被 ... 控制` 提示。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-004 本机断开
优先级：P0

### 前置与步骤
- 前置：已建立连接并出画面。
- 步骤：
  1. 在被控端用本地接口断开当前会话：`curl -s -X POST http://<地址>/desklink.v1.LocalService/EndActiveSession -H "Authorization: Bearer <令牌>" -H "Content-Type: application/json" -d '{}'`，地址与令牌取自被控端 `local-api.json`。
  2. 观察被控端 Sunshine 串流、控制端画面与 `desklink-connect` 终端，计时到控制端清理完成。
  3. 控制端再次连接。

### 预期结果
- 命令返回成功；被控端日志有 `会话已结束，已关闭 Sunshine 串流`。
- 被控端会话结束后令牌失效，控制端的心跳在鉴权阶段收到 `Unauthenticated`（不是 `PermissionDenied`），控制端服务把它当作普通失败，连续 3 次失败后才清理连接并关闭回环转发，从断开起约 20 至 35 秒；控制端日志依次有 3 条 `心跳失败`，`count` 为 1、2、3。
- Moonlight 窗口随串流关闭而退出或停止刷新，退出后 `desklink-connect` 打印 `Moonlight 已退出，会话已清理`；Moonlight 在串流被关闭后是否自行退出以实测为准，记入备注。
- 步骤 3 能重新连接成功。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-005 被控端关闭被控
优先级：P1

### 前置与步骤
- 前置：被控端服务运行。
- 步骤：
  1. 被控端调用 `SetRemoteControlAllowed`：`curl -s -X POST http://<地址>/desklink.v1.LocalService/SetRemoteControlAllowed -H "Authorization: Bearer <令牌>" -H "Content-Type: application/json" -d '{"isAllowed": false}'`。
  2. 控制端执行 `desklink-connect -device <device_id>`。
  3. 恢复开关：同一命令把 `isAllowed` 改为 true，再连接一次确认恢复。

### 预期结果
- 步骤 2 在 `[2/4] 验证身份` 之后失败，标准错误打印 `失败（验证身份）：<设备名> 没有开启'允许被远程控制'`，退出码 1。
- 没有启动 Moonlight，控制端回环端口不监听，被控端没有会话。
- 步骤 3 恢复后连接成功。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-006 账号不一致
优先级：P1

### 前置与步骤
- 前置：需要一台与被控端不同 Tailscale 账号的控制端。做法：用 Tailscale 设备共享把被控端分享给另一个账号，该账号登录的控制端上能看到被控端；无法共享时本条记为阻塞。
- 步骤：
  1. 另一账号的控制端获取被控端 `device_id`（`ListPeerLinks`）。
  2. 执行 `desklink-connect -device <device_id>`。

### 预期结果
- 在 `[2/4] 验证身份` 失败，标准错误打印 `失败（验证身份）：<设备名> 不属于当前账号，请改用设备 ID 和验证码连接`，退出码 1。
- 被控端没有创建会话，也没有向 Sunshine 提交 PIN。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-007 被控端正被控
优先级：P1

### 前置与步骤
- 前置：被控端已被控制端 A 连接并出画面；准备同账号的另一台控制端 B。同一设备重连会替换旧会话，不算正被控，必须换设备。
- 步骤：
  1. 控制端 B 执行 `desklink-connect -device <device_id>`。
  2. 观察失败文案，并确认控制端 A 的画面不受影响。

### 预期结果
- 控制端 B 在 `[2/4] 验证身份` 失败，打印 `失败（验证身份）：<设备名> 正在被 <A 的设备名> 控制`，退出码 1；拿不到名字时为 `正在被其他设备控制`。
- 控制端 A 的串流持续，被控端会话仍属于 A。
- B 没有留下回环转发，也没有残留 Moonlight 进程。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-008 配对超时
优先级：P1

### 前置与步骤
- 前置：控制端没有配对记录（先 `-forget`）；准备一个只等待、不发起配对的假 Moonlight 脚本，内容为 `#!/bin/sh` 加 `exec sleep 120`，并赋予执行权限。必须用 `exec`：不用 `exec` 时 `sleep` 是子进程，超时后只杀掉 `sh`，`sleep` 仍占着输出管道，配对要等到 `sleep` 结束（约 120 秒）才返回。
- 步骤：
  1. 控制端设置 `DESKLINK_MOONLIGHT_BIN` 指向该脚本。
  2. 执行 `desklink-connect -device <device_id>`，从打印 `[3/4] 配对` 开始计时。
  3. 恢复真实 Moonlight 路径，再连接一次确认可恢复。

### 预期结果
- 约 30 秒后（被控端配对窗口）失败，标准错误打印 `失败（配对）：自动配对超时，请重试；多次失败可导出诊断信息`，退出码 1；最长不超过 70 秒。
- 被控端日志中没有对任何待配对请求的提交；配对锁已释放，立刻再连一次不会被排队卡住。
- 控制端回环转发已关闭，被控端会话已结束。
- 步骤 3 恢复后配对成功。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-009 Moonlight 路径错误
优先级：P1

### 前置与步骤
- 前置：控制端两种情况各做一遍。
- 步骤：
  1. 情况一：`DESKLINK_MOONLIGHT_BIN` 指向不存在的文件，执行 `desklink-connect -device <device_id>`。
  2. 情况二：取消 `DESKLINK_MOONLIGHT_BIN`，并保证默认安装位置没有 Moonlight（改名默认目录或在未安装的机器上），再执行同一命令。

### 预期结果
- 情况一：失败文案为 `失败（启动画面）：画面组件启动失败，请重新安装 DeskLink 或导出诊断信息`，退出码 1；已发起的连接被清理，控制端回环端口不监听，被控端会话结束。
- 情况二：`desklink-connect` 在连接前就打印 `定位 Moonlight 失败:` 与 `未找到 Moonlight 可执行文件`，并以退出码 1 结束，不会向被控端申请会话。
- 两种情况都没有残留的 Moonlight 进程。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-010 回环端口被占用导致端口变化后仍不重新配对
优先级：P0

### 前置与步骤
- 前置：M-001 已通过并结束会话，`connections.json` 里记录了 `loopback_base`（默认从 44989 起）。
- 步骤：
  1. 在控制端用任意程序占用该端口，如 `python3 -m http.server <loopback_base> --bind 127.0.0.1`，保持运行。
  2. 执行 `desklink-connect -device <device_id>`。
  3. 观察进度、`connections.json` 里的 `loopback_base` 与 Moonlight 使用的地址。
  4. 结束连接并停止占用程序，再连接一次。

### 预期结果
- 步骤 2 不出现 `[3/4] 配对`，直接出画面：Moonlight 地址的端口已换成新的基准端口（候选从 44989 起每次加 100），`is_paired` 仍为 true。
- 被控端没有新的配对提交。
- 步骤 4 端口恢复后仍不重新配对。
- 该用例同时验证 `docs/notes.md` 待实测项：Moonlight 改主机地址（端口变化）后是否保持配对；若 Moonlight 要求重新配对，记录实际现象并回改文档。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-011 忘记配对后重新配对
优先级：P1

### 前置与步骤
- 前置：已配对状态。
- 步骤：
  1. 控制端执行 `desklink-connect -device <device_id> -forget`。
  2. 再执行 `desklink-connect -device <device_id>`。

### 预期结果
- 步骤 1 打印 `已删除配对记录` 并退出 0；`connections.json` 中该设备 `is_paired` 为 false，`loopback_base` 保留。
- 步骤 2 重新出现 `[3/4] 配对` 并自动完成，出画面。
- 若 Moonlight 独立配置里仍保留被控端旧证书导致配对异常，记录现象并补入 `docs/notes.md`。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |

## M-012 Moonlight 独立配置目录不影响用户自己的 Moonlight
优先级：P0

### 前置与步骤
- 前置：控制端已安装 Moonlight，并用它自己的配置连过一台其他主机（或至少记下其主机列表与设置）；备份用户配置：macOS 为 `~/Library/Preferences/com.moonlight-stream.Moonlight.plist` 与 `~/Library/Application Support/Moonlight Game Streaming Project`，Windows 为注册表 `HKCU\Software\Moonlight Game Streaming Project`。
- 步骤：
  1. 执行一次完整连接（M-001），结束。
  2. 检查 DeskLink 独立配置目录：macOS 为 `~/Library/Application Support/DeskLink/moonlight`，Windows 为 `%AppData%\DeskLink\moonlight`，应存在空文件 `portable.dat`，并出现 Moonlight 写入的配置文件。
  3. 对比用户自己的 Moonlight 配置与步骤前备份，打开用户自己的 Moonlight 查看主机列表。
  4. 反向检查：在用户自己的 Moonlight 里新增或删除一台主机，再用 DeskLink 连接。

### 预期结果
- 步骤 2：独立目录存在 `portable.dat`，配置写在该目录，不在用户自己的位置。
- 步骤 3：用户配置与备份一致，主机列表没有出现 DeskLink 的被控端。
- 步骤 4：DeskLink 连接不受用户自己 Moonlight 改动的影响，用户的改动也没有进入 DeskLink 配置。
- 若 Moonlight 没有按 `portable.dat` 使用工作目录配置，本条不通过，记录实际落点并回改 `docs/modules/desktop/moonlight.md` 与 `docs/notes.md`。

### 记录表
| 项 | 内容 |
| --- | --- |
| 实测结果 | 通过 / 不通过 / 阻塞（填写）： |
| 耗时 | 从执行命令到出现目标现象，单位秒（填写）： |
| 日志位置 | 控制端终端与被控端终端输出、Sunshine 日志、截图路径（填写）： |
| 备注 | |
