# 桌面端设置（desktop / settings）
> 模块职责：持久化桌面应用的用户设置，经 Wails 绑定提供给设置页，并通过 Go 接口与变更订阅提供给托盘与窗口行为
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop
> 关联表：无
> 关联服务：无，设置只保存在本机文件，不经过 desk-link 服务
> 需求来源：docs/prd.md 3.14 设置与诊断（通用与被控分组中的桌面端设置）

## 当前状态
`apps/desktop/internal/settings` 已实现并注册到 `cmd/desklink/main.go`。本次只负责持久化与校验：`isLaunchAtLogin` 与 `isCloseToTray` 的行为由 `internal/presence` 读取 `Store.Get()` 并订阅 `OnChange` 实现，见 `presence.md`，`fileReceiveDir` 的使用由文件接收任务实现。

## 目录结构
```text
apps/desktop/internal/settings/store.go     Settings、Store：读取、校验、原子保存、变更订阅
apps/desktop/internal/settings/service.go   SettingsService：Wails 服务，请求与响应结构、目录选择
```

## 总览
```ascii
+-----------+  GetSettings / SaveSettings   +-----------------+   Save    +-------+  rename  +-------------------------+
| 设置页    | ----------------------------> | SettingsService | --------> | Store | -------> | desktop-settings.json   |
| (Vue)     | <---------------------------- |                 |           |       |          +-------------------------+
+-----------+      SettingsResponse         +-----------------+           +-------+
      |  ChooseFileReceiveDir                      |  ChooseDirectory          |
      +------------------------------------------->|  (系统目录选择框)         | OnChange(listener)
                                                                               v
                                                                  托盘、窗口行为等 Go 侧订阅方
```
Wails 绑定名固定为 `github.com/CharlesHYF/desk-link/apps/desktop/internal/settings.SettingsService`，方法名与 JSON 字段名是界面的调用契约，不得改名。

## 字段与默认值
| 字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| isLaunchAtLogin | bool | false | 开机自动启动：开启时注册登录项，登录后在后台启动且不打开窗口；关闭时移除登录项。后台服务始终随系统启动，与此无关 |
| isCloseToTray | bool | true | 关闭窗口时最小化到托盘或菜单栏 |
| language | string | `zh-CN` | 界面语言，1.0 只接受 `zh-CN` |
| fileReceiveDir | string | 用户主目录下 `Downloads/DeskLink` | 文件接收目录，必须是绝对路径，本次只持久化 |

## 存储位置
| 项 | 规则 |
| --- | --- |
| 文件 | `<用户配置目录>/DeskLink/desktop-settings.json`，用户配置目录为 `os.UserConfigDir()` |
| 覆盖 | 环境变量 `DESKLINK_DESKTOP_CONFIG_DIR` 非空时，文件为 `<该目录>/desktop-settings.json`，供测试与便携部署使用 |
| 格式 | 缩进 2 空格的 JSON，字段名与上表一致，权限 0600，目录权限 0700 |
| 写入 | 先写同目录临时文件（`desktop-settings.json.*.tmp`）再 `rename`，失败时删除临时文件，旧文件保持不变 |
| 缺失 | 文件不存在使用默认值，不创建文件 |
| 字段缺失 | 旧版本文件缺少某字段时该字段取默认值 |
| 旧字段迁移 | 文件没有 `isLaunchAtLogin` 而有 2026-12-12 之前的 `isOpenWindowAtLogin` 时，取旧字段的值；下次保存只写新字段 |
| 损坏 | JSON 无法解析，或语言不是 `zh-CN`、文件接收目录为空时，把文件改名为 `desktop-settings.json.corrupt`（覆盖上一份备份），记录 Warn 日志并使用默认值；改名失败只记录日志 |
| 不可读 | 权限等原因读取失败，记录 Error 日志并使用默认值，不改动文件 |

## 方法
Go 方法没有 `ctx` 参数，界面调用时同样不传。

| 方法 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| GetSettings | 无 | SettingsResponse | 当前全部设置，不会返回错误 |
| SaveSettings | SettingsSaveRequest | SettingsResponse | 全量保存，校验通过后写文件并返回保存后的设置 |
| ChooseFileReceiveDir | 无 | string | 打开系统目录选择框，起始位置为当前文件接收目录（目录存在时），返回所选目录；用户取消返回空串；不保存设置，界面拿到目录后调用 `SaveSettings` |

### SettingsSaveRequest 与 SettingsResponse
两者字段相同：`isLaunchAtLogin`、`isCloseToTray`、`language`、`fileReceiveDir`，类型见上表。请求是全量字段，不支持只传部分字段。旧版本写入的 `isPrivacyAutoOn` 键已随防窥推迟（decisions.md 31）删除，读取旧文件时按未知字段忽略，不触发 `.corrupt`，下次保存时从文件中消失。

### 校验
```ascii
SaveSettings
  |
  +-- language 不是 zh-CN -------------------> ErrUnsupportedLanguage
  +-- fileReceiveDir 不是绝对路径 -----------> ErrFileReceiveDirNotAbsolute
  +-- fileReceiveDir 不存在或不是目录 -------> ErrFileReceiveDirNotFound
  |     (例外: 路径等于默认文件接收目录且不存在时先创建，创建失败返回错误)
  v
写临时文件 -> rename -> 更新内存 -> 依次调用 OnChange 订阅方
```
校验失败不写文件、不改内存、不通知订阅方；写文件失败同样不通知。默认目录例外的原因：默认值指向的 `Downloads/DeskLink` 首次使用时通常还不存在，否则界面读取默认设置后只切换一个开关就无法保存。

## Go 侧接口
| 接口 | 说明 |
| --- | --- |
| `NewStore(StoreOptions) (*Store, error)` | `StoreOptions` 的 `Path`、`DefaultFileReceiveDir`、`Logger` 为空时取真实默认值，获取用户配置目录或主目录失败返回错误 |
| `(*Store).Get() Settings` | 当前设置的副本，供托盘读取 `IsCloseToTray`、`IsLaunchAtLogin` |
| `(*Store).Save(Settings) error` | 与 `SaveSettings` 相同的校验与写入 |
| `(*Store).OnChange(func(Settings))` | 订阅保存成功事件，回调在调用 `Save` 的 goroutine 中按订阅顺序执行，每次成功保存各一次，回调里可以调用 `Get`，不得再调用 `Save` |
| `(*Store).GetDefaults() Settings` | 默认设置 |
| `NewSettingsService(store, chooser)` | `chooser` 为 `DirectoryChooser` 接口，桌面应用由 `appBridge` 实现，为空时 `ChooseFileReceiveDir` 返回 `ErrDirectoryChooserUnavailable` |

## 错误文案
| 场景 | 文案 |
| --- | --- |
| 语言不是 zh-CN | 不支持的界面语言，1.0 仅支持 zh-CN |
| 文件接收目录不是绝对路径（含空串） | 文件接收目录必须是绝对路径 |
| 文件接收目录不存在或是文件 | 文件接收目录不存在，请选择一个已有的文件夹 |
| 创建默认文件接收目录失败 | 创建默认文件接收目录失败: {原因} |
| 写入设置文件失败 | 创建桌面设置目录失败 / 创建桌面设置临时文件失败 / 写入桌面设置临时文件失败 / 替换桌面设置文件失败: {原因} |
| 没有目录选择框 | 目录选择框不可用 |
| 打开目录选择框失败 | 打开目录选择框失败: {原因} |

## 异常与边界
| 情况 | 行为 |
| --- | --- |
| 多个 goroutine 同时保存 | 写文件在互斥锁内串行，通知在锁外执行 |
| 订阅方 panic | 不捕获，由订阅方自行保证不 panic |
| 保存后文件接收目录被删除 | `Get` 仍返回原路径，下一次 `SaveSettings` 会因目录不存在而失败，使用该目录的功能自行处理 |
| 设置文件被手工改成其他语言 | 视为损坏，备份后回到默认值 |

## 测试
用例见 `test_cases/desktop/unit/settings_test_cases.md`，执行 `cd apps/desktop && go test -race ./internal/settings/`。

## 前端接入
前端经 `frontend/src/services/modules/settings.ts` 调用本服务，状态在 `store/modules/settings.ts`：通用设置与被控设置的文件接收目录读取同一份 `settingsState.settings`；保存失败回滚界面值并提示错误原文，语言只有 `zh-CN`。界面规则见 `docs/modules/desktop/overview.md` 的"设置页数据接入"。

### 被控开关入口
打开或关闭"允许本机被远程控制"有三个界面入口：设备页本机卡片、设置页被控设置、首次启动引导页的"允许本机被远程控制？"步骤，都绑定 `store/modules/permissionGuide.ts` 的 `requestRemoteControlAllowed(isAllowed)`，不直接调用 `setRemoteControlAllowed`。macOS 缺屏幕录制或辅助功能权限时不调用后台，开关经 `permissionGuideState.resetNonce` 重新挂载回到关闭并打开权限引导；Windows 或权限齐全时直接开启。引导页在 Shell 的 `bare` 布局下渲染，复用 Shell 挂载的 `PermissionGuideDialog`。

引导页入口的回归用例在 `tests/views/onboarding.test.ts` 的"引导页允许被控开关经权限引导"：

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| OA-01 | 挂载 Shell 后进入 `/onboarding`，屏幕录制与辅助功能都缺失，打开开关 | 不调用后台，`permissionGuideState.isOpen` 与 `pendingAllow` 为 true，对话框可见，开关保持关闭 |
| OA-02 | 挂载 Shell 后进入 `/onboarding`，只缺辅助功能，打开开关 | 同 OA-01 |
| OA-03 | 权限齐全，打开开关 | 以 `{ isAllowed: true }` 调用后台 1 次，引导不打开 |
| OA-04 | 无需授权（Windows），打开开关 | 直接调用后台，引导不打开 |
| OA-05 | 开关已开启，点击关闭 | 以 `{ isAllowed: false }` 直接调用后台，不检测权限 |
| OA-06 | 挂载 Shell 后进入 `/onboarding`，缺权限打开开关 | `document.body` 中 `data-testid="permission-guide"` 只有 1 个 |

## 数据流图
```text
设置页 (Vue)
    |
    |  桌面端设置: getSettings / saveSettings / ChooseFileReceiveDir
    v
+-----------------+     +----------------+     +-----------------------+
| SettingsService | --> | settings.Store | --> | desktop-settings.json |
+-----------------+     +----------------+     +-----------------------+
                              |
                              | OnChange(listener)
                              v
                        托盘、窗口行为等 Go 侧订阅方 (presence)

设置页 (Vue)
    |
    |  被控端安全开关: SetRemoteControlAllowed / SetLANConnectAllowed
    |  SetConnectConfirmRequired / SetFixedPassword / ClearFixedPassword
    v
+-------------------------+     +----------------------------+
| DeskService 与本地接口  | --> | host-service LocalService  |
+-------------------------+     +----------------------------+
                                      |
                                      v
                        +-----------------------------+
                        | remote-control.json         |
                        | connect-code.json           |
                        +-----------------------------+
```

- 桌面端设置只保存在 `desktop-settings.json`，不经过 host-service；被控开关保存在 `remote-control.json`，局域网连接、连接确认与固定密码保存在 `connect-code.json`，均由 host-service 写入。
- 两类设置在同一个设置页里展示，保存时各走各的通道，互不回滚。
