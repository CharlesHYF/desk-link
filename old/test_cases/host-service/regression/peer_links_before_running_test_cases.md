# 节点刚运行时设备列表为空回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-11

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | 打开应用后"我的设备"先显示"同一账号下还没有其他设备……"，约 5 秒后设备才出现，加载态没有起作用 | 后台服务刚启动时打开应用，已登录 Tailscale | 链路监视器在服务启动时立即读取一次对端状态，此时节点仍在启动，快照为空；节点进入运行状态后界面立即读取设备列表，`ListPeerLinks` 返回这份运行前的空快照，界面标记为已加载并显示空列表，下一次刷新要等 5 秒 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 最近一次快照取自节点运行前，节点已运行 | `GetRunningLinks` 立即刷新并返回对端 | `packages/core/tailnet/monitor_test.go` `TestGetRunningLinksRefreshesWhenSnapshotTakenBeforeRunning` |
| C-02 | 最近一次快照取自节点运行后 | 直接返回快照，不再读取状态 | `monitor_test.go` `TestGetRunningLinksReusesSnapshotTakenWhileRunning` |
| C-03 | 本地接口读取设备列表 | 使用运行后读取的链路，不返回运行前的空快照 | `apps/host-service/internal/localservice/service_test.go` `TestListPeerLinksUsesLinksReadAfterNodeRunning` |

## 复现测试先失败的记录
- C-01、C-02 修复前编译失败：`monitor.GetRunningLinks undefined`。
- C-03 修复前失败：`节点刚进入运行状态时不能返回运行前的空快照`，返回 0 条。
