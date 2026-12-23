# Windows 服务会话 0 查不到显示器回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-11

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | 控制端连接 Windows 被控端时日志反复出现"计算画质可选项失败: 被控端没有可用的显示器"，画质只能按默认值连接 | macOS 控制端选中 Windows 设备，打开画质选项或发起连接 | Windows 上 desk-link 服务以 LocalSystem 运行在会话 0，`QueryDisplayConfig` 在会话 0 返回 0 条活动路径且不报错，`HostInfo.displays` 始终为空 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 查询进程输出显示器 JSON | 控制台会话查询函数解析出与输出一致的显示器列表 | `apps/host-service/internal/hostinfo/console_displays_test.go` `TestConsoleDisplayListerParsesHelperOutput` |
| C-02 | 1 秒轮询连续调用 | 3 秒内复用上一次结果，超过后重新启动查询进程 | `TestConsoleDisplayListerReusesResultWithinCacheDuration` |
| C-03 | 没有控制台登录用户或输出不是 JSON | 返回错误，由提供者保留上一次结果 | `TestConsoleDisplayListerReturnsErrorWhenHelperFails`、`TestConsoleDisplayListerRejectsInvalidOutput` |
| C-04 | daemon 配置了显示器查询函数 | 提供者上报注入函数返回的显示器，而不是直接调用 `display.List` | `apps/host-service/internal/daemon/apiservers_test.go` `TestNewProviderUsesConfiguredDisplayLister` |
| C-05 | Windows 虚拟机上分别以 SYSTEM 与登录用户运行 | 修复前 SYSTEM 下 `display.List` 返回 `count=0 err=<nil>`、登录用户下 `count=1`；修复后 SYSTEM 下 `SelectDisplayLister` 选中控制台会话查询并返回 `count=1` | 手工实测，计划任务 `/ru SYSTEM` 与 `/it` 各运行一次 |

## 复现测试先失败的记录
- C-01 至 C-03：修复前编译失败 `undefined: newConsoleDisplayLister`。
- C-04：去掉 `apiservers.go` 中注入显示器查询函数的一行后失败，上报的是本机真实显示器而不是注入的显示器。
- C-05：修复前 SYSTEM 输出 `count=0 err=<nil> displays=[]`。
