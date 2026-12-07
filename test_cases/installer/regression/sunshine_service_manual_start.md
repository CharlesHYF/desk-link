# desk-link-sunshine 手动启动回归用例
> 被测代码：`apps/installer/internal/layout/layout.go`(Services)、`apps/installer/internal/setup/steps.go`(registerServices、startServices)、`apps/installer/internal/winsys`(ServiceSpec.StartType)、`apps/installer/cmd/desklink-bundle/main.go`(sunshinesvc.exe 查找)
> 执行命令：`cd apps/installer && go test ./internal/layout ./internal/winsys/... ./internal/setup ./cmd/desklink-bundle -race -count=1 -v`；Windows 交叉编译检查：`GOOS=windows GOARCH=amd64 go vet ./internal/... ./cmd/desklink-bundle`
> 根因：安装器把 desk-link-sunshine 注册为自动启动，并在安装末尾先于 desk-link 启动它，此时只有 desk-link 会写的 sunshine.conf 还不存在；上游 lite 压缩包的 sunshinesvc.exe 不一定在目录根下，bundle 工具要求根目录存在而失败
> 修复：desk-link-sunshine 改为手动启动，安装流程只启动自动启动的服务；bundle 在根目录没有时自动使用 tools 子目录下的 sunshinesvc.exe
> 复现方式：新增用例在修复前的提交上编译失败或断言失败，修复后通过；服务真实创建与启动类型读回需在 Windows 管理员权限实跑
> 取代关系：SET-001、SET-003、UPG-001 中"两个服务自动启动且已运行""先 desk-link-sunshine 后 desk-link 启动"的描述作废，以本文件为准

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| REG-SSM-001 | P0 | 服务启动类型 | 无 | layout.Services() | desk-link-sunshine 为手动，desk-link 为自动 | 与预计一致 | Pass | TestServicesStartTypes |
| REG-SSM-002 | P0 | 全新安装只启动 desk-link | 无已有安装 | Run | 调用记录只有一次 service.start 且对象为 desk-link；desk-link-sunshine 已创建、启动类型为手动、状态为 stopped，desk-link 为自动且 running；启动发生在快捷方式创建之后；服务程序与参数不变 | 与预计一致 | Pass | TestRunStartsOnlyAutomaticServiceAfterEverythingElse、TestRunFreshInstall |
| REG-SSM-003 | P0 | 覆盖安装把旧版自动启动改为手动 | 已装 1.0.0，desk-link-sunshine 预置为自动启动且运行中 | Run 2.0.0 | UpdateConfig 后 desk-link-sunshine 启动类型为手动，程序与参数为新定义；desk-link 仍为自动 | 与预计一致 | Pass | TestRunUpgradeChangesSunshineServiceFromAutomaticToManual |
| REG-SSM-004 | P0 | 覆盖安装只启动 desk-link | 已装 1.0.0 | Run 2.0.0 | 升级过程停止两个服务，只启动 desk-link；desk-link-sunshine 保持 stopped；停止顺序、UpdateConfig 顺序不变 | 与预计一致 | Pass | TestRunUpgradeStopsServicesThenProcessesThenStartsServices |
| REG-SSM-005 | P1 | 覆盖安装回滚恢复旧启动类型 | 已装 1.0.0，desk-link-sunshine 预置为自动启动，desk-link 启动失败 | Run 2.0.0 | 回滚后 desk-link-sunshine 启动类型恢复为自动 | 与预计一致 | Pass | 异常，TestRunUpgradeRollbackRestoresPreviousServiceStartType；回滚用例中 desk-link-sunshine 恢复为 running 的断言已改为 stopped（原本停止的服务不再被回滚启动），见 REG-SSM-011 |
| REG-SSM-006 | P1 | winsysfake 记录并回读启动类型 | 无 | Create 手动、Query、UpdateConfig 自动 | Query 返回手动；UpdateConfig 后记录为自动 | 与预计一致 | Pass | TestServiceControllerRecordsStartType |
| REG-SSM-007 | P1 | 真实 SCM 创建与更新启动类型 | Windows 管理员 | Create 默认类型、Query、UpdateConfig 手动、Query | 先读到自动，更新后读到手动 | 未验证（未在 Windows 实跑，仅 GOOS=windows go vet） | 未验证 | TestServiceLifecycleCreateUpdateDelete，需要连接 SCM |
| REG-SSM-008 | P0 | bundle 使用 tools 下的 sunshinesvc.exe | 根目录没有、tools 下有 | buildBundle | 成功，包内 sunshine/sunshinesvc.exe 内容取自 tools | 与预计一致 | Pass | 同 BND-010 |
| REG-SSM-009 | P0 | bundle 两处都缺失 | 根目录与 tools 下都没有 | buildBundle | 报错并写明已查两个路径 | 与预计一致 | Pass | 同 BND-012 |
| REG-SSM-010 | P1 | 上游压缩包真实结构与 sunshinesvc.exe 参数转交 | 能联网的环境 | 解压 Sunshine-Windows-AMD64-lite.zip v2026.914.233613 与 moonlight-qt v6.2.0 便携包；读 tools/sunshinesvc.cpp | 目录结构与 desklink-bundle 的查找一致；sunshinesvc.exe 把 sunshine.conf 路径转交给 sunshine.exe | 未确认：本次无法联网；本机一份来源不明的 lite 包显示 sunshinesvc.exe 只在 Sunshine/tools/ 下，见 docs/notes.md 的 T4 installer 调查记录 | 未确认 | 需联网或真机实测 |
| REG-SSM-011 | P0 | 覆盖安装回滚不启动原本停止的 desk-link-sunshine | 已装 1.0.0，desk-link-sunshine 为 stopped，desk-link 启动失败 | Run 2.0.0 | RollbackErrors 为空；调用记录没有 service.start desk-link-sunshine；desk-link-sunshine 仍为 stopped | 与预计一致 | Pass | 异常，TestRunUpgradeRollbackDoesNotStartStoppedSunshine；停止服务失败的回滚见 TestRunUpgradeStopFailureRestartsAlreadyStoppedServices |
| REG-SSM-012 | P1 | 覆盖安装回滚重新启动原本运行的服务 | 已装 1.0.0，desk-link-sunshine 预置为 running，desk-link 启动失败 | Run 2.0.0 | desk-link-sunshine 回滚后为 running | 与预计一致 | Pass | 异常，TestRunUpgradeRollbackRestartsRunningSunshine |
