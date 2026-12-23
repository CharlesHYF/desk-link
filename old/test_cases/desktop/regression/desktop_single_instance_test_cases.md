# 桌面应用重复启动回归用例
> 创建日期：2026-12-10

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Windows 安装完成页快速连点"完成"，启动两个 desklink.exe，两个实例互相替换剪贴板本地流并重复恢复后台服务 | 安装完成页勾选"启动 DeskLink"，在启动返回前连续点击"完成" | 完成按钮在启动过程中仍可点击，`finish` 没有重入保护；桌面应用没有配置单实例 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 启动未结束时连续点击"完成" | 只调用一次启动，按钮保持禁用，启动结束后只退出一次 | `apps/desktop/frontend/tests/views/installer.test.ts` |
| C-02 | 启动失败后再次点击"完成" | 按钮恢复可用，再次点击会重新启动 | `apps/desktop/frontend/tests/views/installer.test.ts` |
| C-03 | 普通启动与登录项后台启动 | 都启用单实例，标识为 `com.desklink.app` | `apps/desktop/cmd/desklink/single_instance_test.go` |
| C-04 | 更新后带 `--maintenance-relaunch` 重新打开 | 不启用单实例，旧实例未退出时新实例不被拦下 | `apps/desktop/cmd/desklink/single_instance_test.go` |
| C-05 | 已运行时用户再次打开应用 | 已运行的实例打开主窗口，第二个实例退出 | `apps/desktop/cmd/desklink/single_instance_test.go` |
| C-06 | 已运行时登录项带 `--background` 再次启动 | 不打开主窗口 | `apps/desktop/cmd/desklink/single_instance_test.go` |

## 复现测试先失败的记录
- C-01 在修复前失败：expected spy to be called 1 times, but got 2 times。
- C-03 至 C-06 在修复前编译失败：undefined: buildSingleInstanceOptions。
