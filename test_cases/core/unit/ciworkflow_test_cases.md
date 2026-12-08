# CI 构建 job 自托管 runner 约束测试用例
> 被测代码：`.github/workflows/verify.yml` 的 build job，测试代码：`packages/core/ciworkflow/verify_workflow_test.go`
> 提权步骤执行测试：`packages/core/ciworkflow/elevation_step_test.go`，用假的 whoami.exe 与总是失败的 net 在 bash 中执行步骤脚本
> 求值辅助：`packages/core/ciworkflow/runner_expression_test.go`，用 gopkg.in/yaml.v3 解析并按 GitHub Actions 的 && 与 || 语义求值
> 执行命令：`cd packages/core && go test ./ciworkflow -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| CIWF-001 | P0 | Windows 矩阵项使用自托管 runner | - | 读取 build job | 含 `os: desklink-win` 与 `["self-hosted", "desklink-win"]`，不直接写 windows-latest | 与预计一致 | Pass | 验收点 |
| CIWF-002 | P0 | 四种触发场景落到正确的 runner | - | 解析 verify.yml 中 desklink-win 矩阵项的 runner 表达式，对 push、workflow_dispatch、同仓库 PR、fork PR 分别求值 | 前三种得到 `["self-hosted", "desklink-win"]`，fork PR 得到 `["windows-latest"]` | 与预计一致 | Pass | 安全边界 |
| CIWF-006 | P0 | 变异用例：runner 表达式被改坏时测试必须失败 | - | 把表达式的两个结果交换、去掉 fork 守卫、全部回退托管 runner | 三种变异都至少有一个场景不符 | 与预计一致 | Pass | 防止守卫取反后测试仍通过 |
| CIWF-003 | P1 | build job 按矩阵 runner 运行 | - | 读取 runs-on | 为 `fromJSON(matrix.runner)`，macOS 项为 macos-latest | 与预计一致 | Pass | - |
| CIWF-004 | P0 | 提权用例不会静默跳过 | - | 读取 build job 环境变量与步骤 | desklink-win 项设置 DESKLINK_REQUIRE_ELEVATED=1，并有基于 `whoami.exe /groups` 的提权核验步骤 | 与预计一致 | Pass | winsys 的 requireElevated 读取该变量 |
| CIWF-005 | P1 | 提权核验先于检出 | - | 对比步骤顺序 | `whoami.exe` 核验出现在 checkout 之前 | 与预计一致 | Pass | 未提权机器不执行 PR 代码 |
| CIWF-007 | P0 | 提权核验按完整性级别判定，不依赖 net session | 复现 PR CI 失败：net session 在 Server 服务未启动时已提权也返回非零 | 假 whoami /groups 分别输出 High、System、Medium 完整性，net 恒失败 | High 与 System 通过，Medium 以 `[NG]` 失败 | 与预计一致 | Pass | 旧脚本在 High 场景失败（回归） |
| CIWF-008 | P0 | whoami 自身失败时核验失败 | - | 假 whoami 退出 1 | 步骤以 `[NG]` 失败，不放行 | 与预计一致 | Pass | pipefail 生效 |
| CIWF-009 | P1 | 脚本不含 net session | - | 读取步骤脚本 | 不含 `net session` | 与预计一致 | Pass | - |
| CIWF-010 | P1 | 模块文档写明 runner 必须以管理员或 LocalSystem 运行及原因 | - | 读取 `docs/modules/core/ciworkflow.md` | 含 LocalSystem、NETWORK SERVICE、管理员、HKLM 与 desklink-win | 与预计一致 | Pass | 对应 NETWORK SERVICE 无权创建服务导致 CI 失败 |
| CIWF-011 | P1 | 提权失败文案与模块文档一致 | - | 对比 build job 与文档中的 `[NG]` 文案 | 两处都含 `runner 进程未以管理员或 SYSTEM 身份运行` | 与预计一致 | Pass | 文案改动时文档同步 |
| CIWF-012 | P0 | 决定与触发范围如实描述 runner 安全边界 | 复现 PR 审查：文档称 fork PR 回退托管 runner 就不会在自托管机器执行外部代码，但守卫在 PR 自带的 workflow 文件中 | 读取 `docs/decisions.md` 第 28 条与 `ciworkflow.md` 触发范围小节，测试文件 `security_boundary_doc_test.go` | 不含已证伪的 "不在自托管机器上执行代码" 表述；含私有仓库、Require approval for all outside collaborators、runner 组、不是安全边界、仓库可见性与待项目负责人确认 | 与预计一致 | Pass | 旧文档下失败（回归） |
| CIWF-013 | P0 | 任务分支不触发 push CI | - | 解析 verify.yml 的 on 字段（`workflow_trigger_test.go`） | push.branches 与 pull_request.branches 都只有 main | 与预计一致 | Pass | 旧配置含 feature/** 与 agents/** 时失败 |
| CIWF-014 | P1 | 自托管构建不使用 GitHub 缓存服务 | - | 读取 build job（`workflow_trigger_test.go`） | setup-go 与 setup-node 的 cache 在 desklink-win 上为关闭 | 与预计一致 | Pass | 旧配置下失败 |
