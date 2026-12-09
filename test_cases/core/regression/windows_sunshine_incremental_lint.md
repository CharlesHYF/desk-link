# Windows Sunshine 静态检查回归

`make ci-local` 对 Go 工作区的每个模块执行 Windows amd64 增量静态检查。基线取当前提交与 `origin/main` 的共同祖先，本地没有这个远端跟踪引用时使用本地 `main`。原有 Go 静态检查规则和桌面入口包的完整检查继续执行。

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| WIN-LINT-01 | P0 | 检出 Windows Sunshine 新代码问题 | 已构建桌面前端资源，仓库存在 `origin/main` | 用 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` 在各模块执行 `golangci-lint run --new-from-rev "$base" ./...` | 旧代码报告两条 `ST1005`，修复后五个模块退出 0 | 旧代码仅 `packages/core` 退出 1，命中 Sunshine 进程编号及进程路径核验错误文案两处；修复后五个模块均报告零问题 | Pass | 原有问题按变更行基线过滤 |
| WIN-LINT-02 | P0 | 缺少 main 基线 | 临时仓库有提交，只有工作分支 | 执行 `scripts/ci-local.sh`，再添加本地 `main` 并重放 | 缺少基线时脚本失败；本地 `main` 存在时进入规范校验 | 首次退出 1 并报告无法确定基线；添加后进入规范校验 | Pass | 不使用当前提交作为默认基线 |
| WIN-LINT-03 | P0 | 推送钩子识别模块内的改动 | 在独立的 Git 附加工作树中准备已构建的前端资源和干净源码 | 直接执行 `scripts/ci-local.sh` 中的 Windows 模块检查，再通过 `git push --dry-run` 到本地临时仓库的钩子执行同一检查 | 两种执行方式在同一基线得到相同结果 | 旧脚本由钩子触发时报五条已有 `errcheck`；修复后两种方式的五个模块均为零问题 | Pass | Git 钩子实际导出 `GIT_DIR` |
| WIN-LINT-04 | P0 | 推送钩子阻止新增 Windows 问题 | 使用相同 Git 附加工作树和基线，加入一个未检查 `os.Chdir` 返回值的 Windows 测试文件并暂存 | 通过 `git push --dry-run` 到本地临时仓库，由钩子执行 Windows 模块检查 | 只报告新文件中的 `errcheck` 并拒绝推送 | 报告一条 `errcheck`，退出 1，临时接收仓库没有新增引用 | Pass | 测试文件仅存在于临时仓库 |
