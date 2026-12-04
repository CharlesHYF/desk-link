# Windows 安装器总览（installer）
> 模块职责：DeskLink Windows 安装器的 Wails 窗口骨架与占位页面
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/installer
> 关联表：无
> 关联服务：后续安装与卸载 desk-link、desk-link-sunshine 两个 Windows 服务
> 需求来源：docs/prd.md 3.1 安装、卸载与组件管理中的 Windows 安装与卸载

## 当前状态
只有窗口骨架：启动后打开 720 x 520 不可缩放的窗口，加载内嵌的占位页面，提示"安装流程将在后续版本中接入"。欢迎与许可、安装位置、安装进度、完成四步，服务创建、防火墙规则、卸载项、覆盖安装与失败回滚均未实现。后续计划复用桌面前端的 `/installer` 与 `/uninstaller` 页面，替换占位页面。

## 目录结构
```text
apps/installer/
  cmd/desklink-setup/main.go   安装器入口，创建 Wails 应用与窗口
  internal/ui/ui.go            用 go:embed 内嵌页面文件
  internal/ui/index.html       占位页面
  internal/winsys/             Windows 系统适配层，见 winsys.md
```

## 安装器窗口
### 功能描述
入口创建名为"DeskLink 安装程序"的 Wails v3 应用，资源由 `ui.Pages` 提供，窗口关闭后应用退出；运行失败时记录"安装器异常退出"并以退出码 1 结束。

### 接口信息
| 项 | 值 |
| --- | --- |
| 可执行文件 | `desklink-setup`，由 `make build-installer` 构建到 `bin/` |
| 嵌入资源 | `ui.Pages`（`embed.FS`），入口页面 `index.html` |

### 入参要求
无命令行参数。

### 返回
无返回值，进程退出码 0 表示正常关闭，1 表示 Wails 应用运行失败。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| 安装器异常退出 | `app.Run` 返回错误 | 记录日志并以退出码 1 结束 |

## 测试
当前没有单元测试：骨架里没有可独立验证的业务逻辑，窗口创建依赖 Wails 运行时。验收方式是 `make build` 能编译出 `desklink-setup`，由 CI 构建矩阵在 Windows 与 macOS 上覆盖。安装流程接入后按 `test_cases/installer/` 补用例。

## 安装布局、进度与离线组件包
安装器的纯 Go 基础包，不依赖 Windows API，已有单元测试；安装与卸载流程、系统调用层与界面接入后复用它们。

```text
apps/installer/
  internal/layout/             安装路径、服务与防火墙规则定义、所有权判定
  internal/progress/           安装与卸载共用的进度类型与步骤标题
  internal/payload/            离线组件包：清单、打开校验、逐文件校验解压、go:embed 入口
  cmd/desklink-bundle/main.go  组装离线组件包的命令行工具
```

详见 `layout.md`（layout 与 progress）与 `payload.md`（payload 与 desklink-bundle）。

## Windows 系统适配层
安装与卸载引擎通过 `internal/winsys` 的接口操作服务、防火墙、注册表、快捷方式、进程与文件权限，真实实现只在 Windows 编译，引擎测试使用 `winsysfake`。接口、行为与测试见 `docs/modules/installer/winsys.md`，用例见 `test_cases/installer/unit/winsys_test_cases.md`。

## Windows 卸载引擎
卸载引擎在 `internal/teardown`，按卸载步骤停止并删除 DeskLink 的服务、防火墙规则、程序文件、快捷方式、卸载项与数据，单步失败时继续并返回残留报告。步骤表、残留处理与会话探测见 `docs/modules/installer/teardown.md`，用例见 `test_cases/installer/unit/teardown_test_cases.md`。

## 安装引擎
`internal/setup` 实现全新安装、覆盖安装与失败回滚，按 `internal/progress` 的步骤 ID 上报进度，通过 `winsys` 接口操作系统，尚未接入安装器界面。步骤、回滚与错误见 `docs/modules/installer/setup.md`，用例见 `test_cases/installer/unit/setup_test_cases.md`。
