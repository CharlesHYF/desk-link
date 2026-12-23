# LaunchDaemon 日志中的 MallocStackLogging 提示
## 现象
macOS 上 `core.log` 出现 `MallocStackLogging` 相关提示，淹没有效日志。

## 根因
未确认。仓库内没有任何位置设置该变量，`BuildCorePlist` 与 `BuildSunshinePlist` 不写 `EnvironmentVariables`。该提示由 libmalloc 在进程环境带 `MallocStackLogging` 时输出，更可能来自 launchd 域环境或手动启动方式，查证过程与确认方法见 `docs/notes.md` 调查记录：文件日志与 core.log 中 MallocStackLogging 提示（devtest-fixes T4，2026-12-08）。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | plist 不声明环境变量 | 分别生成 core 与 Sunshine plist | 顶层没有 `EnvironmentVariables` 键，内容不含 `MallocStackLogging` 与 `MallocStackLoggingNoCompact` | TestBuildPlistDeclaresNoEnvironmentVariables |

## 预期
`go test ./packages/core/macdeploy/...` 在 macOS 通过。该用例是防止今后在 plist 中写入该环境的守卫，修改前后都通过，不是对现象的复现；现象本身的来源待在出现提示的机器上按 notes 中的命令确认。
