# test_cases/ 目录说明
> 先按应用名、再按测试类型(unit / smoke / e2e / blackbox / whitebox)分两级，应用名与 `apps/<应用名>/` 一致，共享库用库名。压测不分应用，统一放 `stress/`。

```text
test_cases/
  desktop/unit/         桌面前端单元测试用例
  host-service/unit/    desk-link 服务单元测试用例
  core/unit/            共享库单元测试用例
  core/regression/      共享库回归说明(含文件日志轮转、LaunchDaemon 环境变量)
  installer/unit/       Windows 安装器单元测试用例(app、layout、payload、setup、teardown、winsys)
  installer/regression/ Windows 安装器回归用例
  installer/manual/     Windows 安装器真机手工验证步骤
  tools/unit/           仓库工具脚本单元测试用例(实机证据采集脚本)
  proto/                接口定义由 make proto-check 校验，接口行为测试在 host-service 与 core 的用例中
  stress/               压测脚本与报告，见 stress/README.md
```

## 要求
- 每个功能都要写测试用例，覆盖正向、异常、边界、并发场景
- 用例用表格记录，表头为：测试编号、优先级、测试用例、前置条件、输入内容、预计结果、实际结果、是否通过、备注
- 用例对应的测试代码放各生态标准位置：Go 为同目录 `xxx_test.go`，前端为 `apps/desktop/frontend/tests/`
