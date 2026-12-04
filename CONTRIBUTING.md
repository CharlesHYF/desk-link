# 贡献指南

## 分支策略
- `main`：稳定分支，禁止直接推送，只接受通过合并条件检查的 PR
- `feature/<任务>`：每个任务一个，只接收经独立验证的合并，用它对 `main` 开 PR，合并后自动删除
- `agents/feature/<任务>-<n>`：AI 写代码的工作分支，AI 代码只能提交到此命名空间，不推远端
- 全流程自动，不需要人工审批或合并；人工可以随时喊停或强行接管

## AI 协作边界
- AI 助手只能在 `agents/` 开头的分支上生成代码和提交
- 禁止 AI 直接推送到 `main`；AI 可以发起、审查与合并 Pull Request
- AI 合并必须满足合并条件：CI 全绿、未参与编写的 agent 完成独立验证并附实跑证据；`main` 的 ruleset 把 `ci` 与 `independent-verification` 设为 required checks，未通过的合并由 GitHub 拒绝
- 仓库无法配置 ruleset 时，AI 只发起 PR，由项目负责人合并

## 提交规范
- 遵循 Conventional Commits，提交信息用中文，例如：
  - `feat: 新增设备列表的直连与中继标识`
  - `fix: 修复端口组全部被占用时未提示的问题`
  - `docs: 更新弹性端口模块文档`
- 正文写清做了什么、为什么；一个任务交付时整理为一个 commit
- author 与 committer 为提交者本人的 git 身份(`git config user.name` / `user.email`)，禁止 AI 身份与任何 AI 联合署名

## 代码审查要点
- `make verify` 全绿，规范类问题以 `scripts/check.sh` 结论为准
- 新功能先有 `docs/modules/<应用名>/<模块>.md`，用例写进 `test_cases/<应用名>/<测试类型>/`
- 修改 `.proto` 后执行 `make proto` 并提交生成代码
- 安全相关：被控端只接受同账号、临时码、固定密码三种身份；日志与诊断包不写入连接码、密码、密钥、令牌

## 本地开发
- 环境要求与常用命令见 [README.md](README.md)
- 首次克隆后执行 `make setup` 安装 pre-push 钩子
