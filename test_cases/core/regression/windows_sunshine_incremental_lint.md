# Windows Sunshine 静态检查回归

`make ci-local` 对 Go 工作区的每个模块执行 Windows amd64 增量静态检查。基线取当前提交与 `origin/main` 的共同祖先，本地没有这个远端跟踪引用时使用本地 `main`。原有 Go 静态检查规则和桌面入口包的完整检查继续执行。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| WIN-LINT-01 | P0 | 检出 Windows Sunshine 新代码问题 | 已构建桌面前端资源，仓库存在 `origin/main` | 用 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 在各模块执行 `golangci-lint run --new-from-rev "$base" ./...` | 旧代码报告两条 `ST1005`，修复后五个模块退出 0 | 旧代码仅 `packages/core` 退出 1，命中 Sunshine 进程编号及进程路径核验错误文案两处；修复后五个模块均报告零问题 | Pass | 原有问题按变更行基线过滤 |
| WIN-LINT-02 | P0 | 缺少 main 基线 | 临时仓库有提交，只有工作分支 | 执行 `scripts/ci-local.sh`，再添加本地 `main` 并重放 | 缺少基线时脚本失败；本地 `main` 存在时进入规范校验 | 首次退出 1 并报告无法确定基线；添加后进入规范校验 | Pass | 不使用当前提交作为默认基线 |
