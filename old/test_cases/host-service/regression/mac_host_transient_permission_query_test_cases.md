# macOS 被控端权限查询短暂失败结束会话回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Windows 用账号直连 Mac，Moonlight 提示到 DeskLink 输入 PIN 后连接失败；Mac 连接记录结束原因为"被控开关关闭"，用户并未关闭开关 | Mac（g2768142）开启被控并登录同一账号，Windows 选中 Mac 直连 | Mac 被控端每 2 秒查询一次 Sunshine 权限状态，查询超时 2 秒。会话建立后约 5 到 8 秒 Sunshine 管理接口停顿（同时段 `/api/apps/close` 也超时），一次查询失败返回 UNAVAILABLE，`reconcileMacSunshine` 立即关闭转发并以"被控开关关闭"结束会话；8 秒后查询恢复又自动重新开放 |

实机证据（诊断包 `desklink-diagnostics-20261210-022557.zip`）：`desk-link.log` 02:23:17 会话开始，02:23:25 "被控端端口转发已停止"，02:23:33 "被控开关已关闭，已结束当前会话"后立即"被控端端口转发已启动"；连续三次相同；Sunshine 进程自 02:16:48 起未重启。

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 已可被控时权限查询短暂失败 | 保持被控准入与当前会话，恢复后清除失败起点 | `apps/host-service/internal/daemon/sunshine_permissions_test.go` `TestMacHostKeepsAdmissionWhenPermissionQueryFailsBriefly` |
| C-02 | 查询连续失败超过 15 秒 | 关闭被控准入并结束会话 | `TestMacHostClosesAdmissionWhenPermissionQueryKeepsFailing` |
| C-03 | 屏幕录制权限被撤销 | 立即关闭被控准入 | `TestMacHostClosesAdmissionImmediatelyWhenScreenPermissionRevoked` |

## 复现测试先失败的记录
- C-01 在只加字段不改逻辑时失败：`Should be true`，`Sunshine 权限查询短暂失败时不应关闭被控准入并结束会话`。

## 未确认
- Sunshine 管理接口在会话建立时停顿的原因未确认，需要实机抓取 Sunshine 调试日志。
- 会话保持后 PIN 能否在停顿结束后提交成功，需要实机确认。
