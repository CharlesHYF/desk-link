# 卸载清理执行器模块（cleanup）
> 模块职责：确认 DeskLink.app 被删除后，按固定顺序清理后台服务、数据、防窥辅助程序、pf 规则、用户数据与授权记录，最后移除服务自身
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：路径布局、路径校验与命令执行来自 packages/core/macdeploy；由 appwatch 的 OnConfirmDelete 回调触发，重新安装时由部署流程以残留模式调用
> 需求来源：docs/prd.md 3.1 macOS 卸载第 5 至 7 条，验收标准 3、4

## 总览
```ascii
+---------+   +-----------+   +---------+   +-----------+
| 1 结束  |-->| 2 Sunshine|-->| 3 数据  |-->| 4 防窥    |
| 界面进程|   | 服务+plist|   | 与日志  |   | 辅助程序  |
+---------+   +-----------+   +---------+   +-----------+
                                                  |
+---------+   +-----------+   +---------+         v
| 8 移除  |<--| 7 授权记录|<--| 6 用户  |<--+-----------+
| 自身    |   | tccutil   |   | 数据    |   | 5 pf 规则 |
+---------+   +-----------+   +---------+   +-----------+
```

## 执行步骤
### 功能描述
`cleanup.Run` 严格按下表顺序执行，任何一步失败都继续后续步骤。

| 步骤 | 动作 | 成功判定 |
| --- | --- | --- |
| 1 结束界面与 Moonlight | `pkill -f 'DeskLink\.app/Contents/'`，只按应用包路径匹配，不碰用户自己的 Moonlight | 退出码 0 或 1（无匹配进程） |
| 2 移除 Sunshine 服务 | `launchctl bootout system/com.desklink.sunshine`，再删除其 plist | 服务未加载（退出码 3、5、113，或 stderr 含 Could not find、No such process，由 `macdeploy.IsServiceNotLoaded` 判定）视为成功 |
| 3 删除数据与日志 | 删除 `/Library/Application Support/DeskLink` 与 `/Library/Logs/DeskLink` | 路径不存在视为成功 |
| 4 移除防窥辅助程序 | `launchctl bootout system/com.desklink.privacy`，删除 `/Library/LaunchDaemons/com.desklink.privacy.plist` 与 `/Library/PrivilegedHelperTools/com.desklink.privacy` | 服务未加载（规则同步骤 2，退出码 3、5、113 等）与路径不存在均视为成功 |
| 5 清除 pf 规则 | 仅当 `/etc/pf.anchors/com.desklink` 存在时执行 `pfctl -a com.desklink -F all` 并删除该文件 | pfctl 失败仍删除文件，失败计入报告 |
| 6 删除用户数据 | 枚举 UsersRoot 下含 `Library` 目录的用户，删除 `Layout.UserDataPaths(home)` 的四个路径与桌面应用登录项 `Library/LaunchAgents/com.desklink.desktop.plist` | 路径不存在视为成功 |
| 7 清除授权记录 | `tccutil reset ScreenCapture com.desklink.app` 与 `tccutil reset Accessibility com.desklink.app` | 失败只记日志，不计入失败步骤 |
| 8 移除自身 | 删除 CorePlist 与 HelperBinary，最后执行 `launchctl bootout system/com.desklink.core` | 该命令会终止本进程，所以放最后 |

规则：

- 每次删除前调用 `macdeploy.ValidateOwnedPath`，不通过则跳过并记为失败；删除符号链接时只删链接本身，不进入指向的目录。
- 步骤 1 至 6 有任一失败时跳过步骤 8，保留服务，下次开机 appwatch 会再次走判定与清理。
- 残留模式（`IsResidueMode = true`，重新安装时清理旧残留）跳过步骤 1 与步骤 8，其余照常。
- 失败项先用 Logger 记录；步骤 3 删除日志目录之后改为执行 `logger -t desk-link <消息>` 写入系统统一日志，该命令失败时回退到 Logger。
- 保留不碰：`/Applications/Sunshine.app`、`~/Library/Application Support/Tailscale`、用户自己的 Moonlight 与其配置。

`Run` 的执行顺序与失败分支：

```ascii
Run
 |
 +-- 非残留模式 --> 步骤 1 结束界面与 Moonlight
 |
 +-- 步骤 2 Sunshine 服务 --> 步骤 3 数据与日志 --> 步骤 4 防窥辅助程序
 |        --> 步骤 5 pf 规则 --> 步骤 6 用户数据
 |
 +-- 记录步骤 1 至 6 是否有失败
 |
 +-- 步骤 7 授权记录 tccutil（失败只记日志，不计入失败）
 |
 +-- 残留模式 -----------> 跳过步骤 8，只记日志
 +-- 步骤 1 至 6 有失败 --> 跳过步骤 8，保留服务，下次开机重试
 +-- 其余 ---------------> 步骤 8 移除自身（最后执行 bootout，进程随之结束）
```

图注：每个步骤失败都不中断后续步骤，失败项汇总进 `Report.FailedSteps`。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/host-service/internal/cleanup` |
| 函数 | `func Run(ctx context.Context, options Options) Report` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| Layout | macdeploy.Layout | 是 | 由 `NewLayout` 创建 | 所有路径经它推导，测试用临时根目录 |
| Runner | macdeploy.CommandRunner | 否 | 为 nil 时用真实的 `ExecRunner` | 测试必须传假实现 |
| Logger | *slog.Logger | 否 | 为 nil 丢弃日志 | 失败与跳过的日志 |
| UsersRoot | string | 否 | 为空取 `<root>/Users` | 用户主目录的父目录 |
| IsResidueMode | bool | 否 | 默认 false | true 表示清理旧残留 |

### 返回
`Report{FailedSteps []StepFailure}`，每个失败含步骤名与错误；FailedSteps 为空表示步骤 1 至 6 与 8 全部成功。

### 异常与错误码
| 场景 | 处理方式 |
| --- | --- |
| 路径不属于 DeskLink（ValidateOwnedPath 失败） | 不删除，计入失败，错误可用 `errors.Is(err, macdeploy.ErrPathInvalid)` 判断 |
| 删除失败（权限、占用） | 计入失败，继续后续步骤 |
| 命令失败（launchctl、pkill、pfctl） | 计入失败，继续后续步骤 |
| UsersRoot 不存在 | 视为没有用户，不计入失败 |
| UsersRoot 无法读取 | 计入失败 |
| tccutil 失败 | 只记日志 |

## 目录结构
```text
apps/host-service/internal/cleanup/
  cleanup.go   Options、Report、Run 与日志输出
  steps.go     各清理步骤与路径删除、pkill 退出码判断
  users.go     用户主目录枚举与用户数据删除
```
