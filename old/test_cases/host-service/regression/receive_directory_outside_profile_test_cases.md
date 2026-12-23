# Windows 接收目录不能放在用户目录之外回归用例
> 创建日期：2026-12-11
> 修改日期：2026-12-11

## 问题
被控端为 Windows 时，在设置中把接收目录改为 `D:\download-stores` 失败，提示"D:\download-stores 的真实路径 D:\download-stores 不在用户目录 C:\Users\w1400 内: 接收目录不允许由服务写入"。

## 根因
`policy_windows.go` 在服务以 LocalSystem 运行时要求接收目录的真实路径位于控制台用户的配置目录内，用户自己可以写入的其他磁盘目录也被拒绝。

## 修复
改为用控制台用户令牌对真实路径做 `AccessCheck`，用户同时具有新建文件与新建子目录权限才允许，依据见 `docs/decisions.md` 第 63 条。

## 用例
| 编号 | 场景 | 期望 | 测试 |
| --- | --- | --- | --- |
| RG-RECVDIR-OUT-001 | 特权策略，接收目录为系统盘根目录下当前用户新建的目录（位于用户配置目录之外） | 允许打开 | TestCheckOpenedDirectoryAllowsWritableDirectoryOutsideUserProfile |
| RG-RECVDIR-OUT-002 | 特权策略，目录的访问控制只给 Everyone 读取与遍历 | 返回 `ErrDirectoryNotAllowed` | TestCheckOpenedDirectoryRejectsDirectoryUserCannotWrite |
| RG-RECVDIR-OUT-003 | 特权策略，取不到控制台用户令牌 | 返回 `ErrDirectoryNotAllowed` | TestCheckOpenedDirectoryRejectsWhenUserTokenUnavailable |

## 复现测试先失败的记录
| 测试 | 修复前 | 修复后 |
| --- | --- | --- |
| 修复前代码上的临时复现用例：特权策略、允许范围为当前用户目录、接收目录为 `C:\desklink-download-stores-*`，在 Windows 虚拟机以普通用户 w1400 运行 | 失败："C:\desklink-download-stores-3347810474 的真实路径 C:\desklink-download-stores-3347810474 不在用户目录 C:\Users\w1400 内: 接收目录不允许由服务写入" | 不适用（该用例只用于复现，未提交） |
| RG-RECVDIR-OUT-001 至 003 | 编译失败：`undefined: platformPolicy` | Windows 虚拟机（windows/arm64）以普通用户实跑通过，filerecv 包全部通过 |
