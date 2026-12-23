# CI 自托管 Windows runner 约束（ciworkflow）
> 模块职责：约束 `.github/workflows/verify.yml` 的 build job 在自托管 Windows runner 上的运行身份、触发范围与提权核验
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（`ciworkflow` 只含测试，不提供运行时接口）
> 关联表：无
> 关联服务：`.github/workflows/verify.yml` build job、`apps/installer/internal/winsys` 的提权用例
> 需求来源：docs/decisions.md 第 28 条（Windows 构建改用自托管 runner）

## 总览
```ascii
+-----------------+     +----------------------+     +------------------+
| PR / push 触发  | --> | build (desklink-win) | --> | 提权核验步骤     |
+-----------------+     +----------------------+     +------------------+
                                                            |
                                                            | High 或 System
                                                            v
                                                     +-------------------+
                                                     | 检出并运行 winsys |
                                                     +-------------------+
```

## runner 运行身份
### 功能描述
自托管 runner 的 Windows 服务必须以管理员或 LocalSystem 身份运行，不得使用默认的 NETWORK SERVICE。

### 原因
- 安装器的 winsys 测试会创建 Windows 服务、添加防火墙规则并写入 HKLM，这三项都要求管理员权限。
- NETWORK SERVICE 账户没有上述权限，用例会因权限不足失败，而不是因为代码有问题。
- build job 设置 `DESKLINK_REQUIRE_ELEVATED=1`，未提权时用例失败而不是跳过，所以身份不对会直接让构建失败。

### 配置要求
| 项 | 要求 |
| --- | --- |
| 服务登录账户 | LocalSystem，或属于本机 Administrators 的账户 |
| 标签 | `self-hosted`、`desklink-win` |
| 修改账户后 | 重启 runner 服务，并重跑失败的构建 |

## 提权核验
### 功能描述
build job 的第一步用 System32 的 `whoami.exe /groups` 检查进程完整性级别，High（`S-1-16-12288`）或 System（`S-1-16-16384`）通过，其余以 `[NG]` 失败。

### 业务流程
1. 在检出代码之前执行核验，未提权的机器不会运行 PR 代码。
2. 不使用 `net session`：它依赖 Server 服务，服务未启动时已提权也会返回非零。
3. whoami 自身失败时核验同样失败，不放行。

## 自托管构建的缓存
- Windows 自托管 runner 的 `setup-go` 与 `setup-node` 关闭 GitHub 缓存服务，Go 构建缓存、模块缓存与 npm 缓存直接使用 runner 本机磁盘上的持久目录。
- 原因：2026-12-08 实测一次 Windows 构建 32 分钟中，`setup-go` 用 14 分 05 秒、`setup-node` 用 10 分 07 秒、收尾保存缓存 1 分 39 秒，编译与测试合计不到 6 分钟；时间主要花在经网络下载与上传缓存包。GitHub 托管的 macOS 构建每次是新机器，继续使用缓存服务。

## 触发范围
### 功能描述
- 只有 main 的 push、对 main 的 PR 与 workflow_dispatch 触发云端 CI；子任务合并进 `feature/*` 集成分支、推送 `agents/*` 分支时不触发，只跑本地 `make ci-local`，整个任务对 main 开 PR 后再跑一次云端 CI（2026-12-08 项目负责人决定，避免唯一的自托管 runner 被子任务排满）。
- push、workflow_dispatch 与同仓库 PR 使用自托管 runner。
- 来自 fork 的 PR 由 runner 表达式路由到 GitHub 托管的 `windows-latest`，这只对善意的 fork PR 生效，不是安全边界。

### 原因
- `pull_request` 事件使用 PR 合并提交里的 workflow 文件，判断 fork 的表达式本身由 PR 提供。
- 恶意 PR 可以删掉该判断或写 `runs-on: [self-hosted, desklink-win]`，在自托管机器上执行任意代码。
- runner 以管理员或 LocalSystem 运行，攻击成功即取得宿主机 SYSTEM 级控制。
- GitHub 官方建议自托管 runner 只用于私有仓库，公开仓库的 fork 可经 PR workflow 在 runner 上运行危险代码。

### 仓库与 runner 设置
满足下表至少一项才允许注册自托管 runner：

| 设置 | 要求 |
| --- | --- |
| 仓库可见性 | 私有仓库 |
| Actions 对外部协作者的审批 | Settings > Actions > General 选 Require approval for all outside collaborators |
| runner 组 | 把 runner 放入 runner 组，限制该组只能被指定仓库与指定 workflow 使用 |

### 待项目负责人确认
合并前由项目负责人确认仓库可见性与上表设置已生效，结果记入 `docs/decisions.md` 第 28 条；未确认前不得注册自托管 runner。

## 独立验证先行
### 功能描述
独立验证 `independent-verification` 是 `verify.yml` 的第一个 job，只在 `pull_request` 上运行。规范校验、提交信息扫描、测试、构建、Protobuf 检查都依赖它：它失败时这些 job 跳过，`ci` 汇总失败；在 push 与手动触发时它跳过，其余 job 照常运行。

### 原因
独立验证失败说明合并条件不满足，此时再占用自托管 Windows runner 跑构建没有意义。验证证据应在开 PR 之前推送到 `refs/notes/charles-coding-verify`，使首次运行即可通过；证据补推后用"重跑失败的 job"重跑，依赖它的 job 会一起重跑。

## 异常与错误码
| 现象 | 原因 | 处理 |
| --- | --- | --- |
| 核验步骤输出 `[NG] runner 进程未以管理员或 SYSTEM 身份运行` | runner 服务账户不是管理员或 LocalSystem | 把服务登录账户改为 LocalSystem，重启服务后重跑 |
| winsys 用例报无权创建服务、防火墙规则或写 HKLM | runner 以 NETWORK SERVICE 运行 | 同上 |
| `independent-verification` 失败，提示缺少 PR 级独立验证证据，其余 job 显示跳过 | 验证证据晚于开 PR | 证据推送后对该次 verify 运行执行 `gh run rerun <运行号> --failed` |
