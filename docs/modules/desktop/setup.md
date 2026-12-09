# macOS 部署与权限服务（setup）
> 模块职责：桌面应用首次启动与更新后，检查并部署 macOS 后台服务，检测屏幕录制与辅助功能权限，判定更新后是否需要重新授权
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/desktop（`apps/desktop/internal/setup`）
> 关联表：无
> 关联服务：packages/core/macdeploy（QueryStatus、Layout、CommandRunner）、packages/core/version；desk-link 服务程序的 `install` 子命令由 host-service 提供
> 需求来源：docs/prd.md 3.1 macOS 安装第 3 至 5 条、3.2 权限引导（macOS）、验收标准 5

## 总览
```ascii
+----------------+  Wails 绑定   +----------------+
| 前端部署页     | ------------> | setup.Service  |
| 前端权限引导页 |               +----------------+
+----------------+                |    |    |
                                  |    |    +--> CGPreflightScreenCaptureAccess / AXIsProcessTrusted
                                  |    |
                                  |    +--> osascript(管理员授权) / open(系统设置)
                                  |
                                  +--> macdeploy.QueryStatus(launchctl、helper version)
                                  |
                                  +--> 用户配置目录 DeskLink/permission-state.json
```

- 全部系统调用经接口注入：`macdeploy.CommandRunner`（osascript、open、launchctl）、`PermissionProbe`、`ReauthStore`、`BundlePathResolver`，单元测试不执行真实 osascript 与 open，也不读写真实用户目录。
- 本模块没有网络接口与持久化业务数据，是桌面进程内的本机调用，不适用三层架构。

部署调用链：

```ascii
+-----------------+     +------------------------+     +----------------------+
| 前端部署页      | --> | services/modules/      | --> | Wails 绑定           |
| (store/desk)    |     | wails.ts Call.ByName   |     | setup.Service.Deploy |
+-----------------+     +------------------------+     +----------------------+
                                                                  |
                                                                  v
+------------------------------------------+     +-------------------------------+
| <App>/Contents/Resources/desk-link       | <-- | osascript -e                  |
| install --app-bundle <App>               |     | do shell script ... with      |
| (root 权限，见 host-service/overview.md) |     | administrator privileges      |
+------------------------------------------+     +-------------------------------+
```

图注：`DESKLINK_HELPER_BINARY` 非空时替换 helper 路径；开发构建追加 `--allow-missing-sunshine`；Deploy 返回前重新调用 `macdeploy.QueryStatus` 取最终状态。

## Wails 绑定名
`main.go` 用 `application.NewService(setup.NewService())` 注册。Wails v3 以 `<包路径>.<类型>.<方法>` 生成绑定名，前端用生成的绑定模块或 `Call.ByName` 调用；下表第一列是文档中统一使用的简称，第二列是完整名。

| 简称 | 完整绑定名 |
| --- | --- |
| `setup.Service.GetDeployStatus` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.GetDeployStatus` |
| `setup.Service.Deploy` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.Deploy` |
| `setup.Service.GetPermissionStatus` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.GetPermissionStatus` |
| `setup.Service.OpenPermissionSettings` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.OpenPermissionSettings` |
| `setup.Service.AcknowledgeReauth` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.AcknowledgeReauth` |

## 常量与错误
| 名称 | 值或含义 |
| --- | --- |
| 部署状态 | `not-deployed`、`outdated`、`stopped`、`ready`、`unsupported`、`bundle-not-installed` |
| 权限状态 | `granted`、`missing`、`not-required` |
| 权限类型 | `screen-recording`、`accessibility` |
| `SettingsEntryName` | `DeskLink`，系统设置权限列表中需要勾选的条目名称 |
| `ErrDeployCanceled` | 文案"已取消管理员授权"，用户取消了授权框 |
| `ErrDeployInProgress` | 上一次部署还没结束 |
| `ErrBundleNotFound` | 当前进程不在 `.app` 内运行 |
| `ErrPermissionKindInvalid` | 权限类型不是约定的两个取值 |
| `ErrPermissionSettingsUnsupported` | 非 macOS 没有权限设置页可打开 |

## 响应类型
JSON 字段为小驼峰。

`DeployStatusResponse`

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| state | string | 部署状态，取值见上表 |
| appVersion | string | 当前应用版本，来自 `version.Get()` |
| serviceVersion | string | 已部署服务的版本，取不到时为空字符串 |
| message | string | 给用户看的一句话说明 |

`PermissionStatusResponse`

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| screenRecording | string | 屏幕录制权限状态 |
| accessibility | string | 辅助功能权限状态 |
| isReauthRequired | bool | 更新后权限失效，需要弹出重新授权引导 |
| settingsEntryName | string | 固定 `DeskLink` |

`OpenPermissionSettingsRequest`

| 字段 | 类型 | 校验规则 |
| --- | --- | --- |
| kind | string | 必填，只能是 `screen-recording` 或 `accessibility` |

## 查询部署状态
### 功能描述
`GetDeployStatus` 每次启动调用，决定显示"继续部署"还是直接进入权限引导。

### 接口信息
| 项 | 值 |
| --- | --- |
| 绑定名 | `setup.Service.GetDeployStatus` |
| 签名 | `GetDeployStatus(ctx context.Context) (DeployStatusResponse, error)` |
| 入参 | 无 |

### 业务流程
```ascii
+------------+  否   +-------------+
| darwin ?   | ----> | unsupported |
+------------+       +-------------+
      | 是
      v
+------------------+  在 /Volumes/ 或含 AppTranslocation  +----------------------+
| 解析当前应用包   | -----------------------------------> | bundle-not-installed |
+------------------+                                      +----------------------+
      | 其余(含不在 .app 内)
      v
+----------------------------+
| macdeploy.QueryStatus      |
| Version=version.Get        |
| HelperSourcePath=应用内    |
| desk-link(存在时)          |
+----------------------------+
      |
      v
 not-deployed / outdated / stopped / ready
```

- 不在 `.app` 内运行（开发时直接运行二进制）时跳过应用包位置检查，直接查询服务状态。
- 在 `.app` 内运行时用 `resolveHelperPath` 得到服务程序来源（`DESKLINK_HELPER_BINARY` 优先，否则 `Contents/Resources/desk-link`）传给 `ExpectedService.HelperSourcePath`，版本号相同而内容不同时返回 `outdated`；来源文件不存在时传空路径，不比较内容；不在 `.app` 内时不比较内容。
- 状态与 message 对应：not-deployed"后台服务尚未部署"、outdated"后台服务需要更新"、stopped"后台服务已部署但没有运行"、ready"后台服务运行正常"、bundle-not-installed"请先把 DeskLink 拖进'应用程序'再打开"。

### 异常与错误码
| 情况 | 返回 |
| --- | --- |
| 读取可执行文件路径失败 | 返回错误 |
| macdeploy 查询出错（检查路径失败） | 返回包装后的错误 |

## 管理员授权部署
### 功能描述
`Deploy` 弹出系统管理员授权框，以管理员权限运行应用包内的 desk-link 服务程序 `install` 子命令，完成部署后重新查询状态返回。

### 接口信息
| 项 | 值 |
| --- | --- |
| 绑定名 | `setup.Service.Deploy` |
| 签名 | `Deploy(ctx context.Context) (DeployStatusResponse, error)` |
| 入参 | 无 |

### 业务流程
1. 非 darwin：返回 `unsupported`，不执行任何命令。
2. 已有部署在进行：返回 `ErrDeployInProgress`，不弹第二个授权框。
3. 解析应用包路径；不在 `.app` 内返回包装了 `ErrBundleNotFound` 的错误；位于 `/Volumes/` 或含 `/AppTranslocation/` 时返回 `bundle-not-installed` 状态且不执行 osascript。
4. 版本不是 `0.0.0-dev` 且应用包缺少 `Contents/Resources/Sunshine.app` 目录（路径取 `macdeploy.SunshineBundleRelativePath`）：返回 `ErrSunshineBundleMissing`，不执行 osascript，不弹管理员授权；开发构建跳过该检查。
5. 取 helper 来源：环境变量 `DESKLINK_HELPER_BINARY` 非空时用它，否则 `<App>/Contents/Resources/desk-link`。
6. `buildDeployScript` 生成 AppleScript：`do shell script (quoted form of "<helper>") & " install --app-bundle " & (quoted form of "<bundle>") with administrator privileges`；版本为 `0.0.0-dev`（开发构建）时在 `with administrator privileges` 前追加 `& " --allow-missing-sunshine"`。路径中的反斜杠、双引号、换行、回车、制表符按 AppleScript 字符串规则转义，路径再经 `quoted form of` 交给 shell，空格与单引号由它处理。
7. 执行 `osascript -e <脚本>`。成功后重新调用查询并返回状态。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrDeployCanceled` | osascript 的错误信息或标准输出含 `-128` | 前端显示"已取消管理员授权"，保留"继续"按钮 |
| 包装错误 | 其他 osascript 失败 | 错误文本含标准输出前 256 字节摘要与底层错误（含 stderr 摘要），前端显示失败并允许重试 |
| `ErrDeployInProgress` | 并发调用 Deploy | 前端忽略，等待第一次结果 |
| `ErrBundleNotFound` | 不在 `.app` 内运行 | 开发时请把构建产物放进 `.app` 再部署 |
| `ErrSunshineBundleMissing` | 非开发版本的应用包缺少 `Contents/Resources/Sunshine.app` | 提示重新安装完整的 DeskLink，不弹授权框 |

## 检测权限
### 功能描述
`GetPermissionStatus` 在引导页打开、应用回到前台和每次启动时调用，返回两项权限状态与是否需要重新授权。

### 接口信息
| 项 | 值 |
| --- | --- |
| 绑定名 | `setup.Service.GetPermissionStatus` |
| 签名 | `GetPermissionStatus(ctx context.Context) (PermissionStatusResponse, error)` |
| 入参 | 无 |

### 业务流程
- 屏幕录制：`CGPreflightScreenCaptureAccess()`，只检测，不弹系统授权框；辅助功能：`AXIsProcessTrusted()`，同样不弹框。cgo 实现在 `permission_darwin.go`，链接 CoreGraphics 与 ApplicationServices。
- 非 macOS（`permission_other.go`）两项都返回 `not-required`；两项都是 `not-required` 时不读写状态文件，`isReauthRequired` 为 false。
- 重新授权判定见下一节。

### 异常与错误码
| 情况 | 返回 |
| --- | --- |
| 状态文件读写失败（非"不存在"） | 返回包装后的错误 |

## 打开系统设置
### 功能描述
点"去授权"时跳转到系统设置对应页面，界面同时显示 `settingsEntryName` 提示要勾选的条目。

### 接口信息
| 项 | 值 |
| --- | --- |
| 绑定名 | `setup.Service.OpenPermissionSettings` |
| 签名 | `OpenPermissionSettings(ctx context.Context, request OpenPermissionSettingsRequest) error` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 |
| --- | --- | --- | --- |
| request.kind | string | 是 | `screen-recording` 或 `accessibility`，区分大小写 |

### 业务流程
执行 `open <深链>`：`screen-recording` 对应 `x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture`，`accessibility` 对应 `...?Privacy_Accessibility`。

### 异常与错误码
| 错误 | 触发条件 |
| --- | --- |
| `ErrPermissionKindInvalid` | kind 不在两个取值内，不执行命令 |
| `ErrPermissionSettingsUnsupported` | 非 macOS |
| 包装错误 | `open` 执行失败 |

## 更新后重新授权判定
### 功能描述
使用本地 ad-hoc 签名时，应用的代码要求随构建内容变化，更新后原有授权可能失效（prd 3.2）。服务在每用户状态文件里记录上次的版本与授权情况，据此判断"更新后丢失"。

### 状态文件
路径 `os.UserConfigDir()/DeskLink/permission-state.json`（macOS 为 `~/Library/Application Support/DeskLink/permission-state.json`），内容：

```json
{"lastVersion": "1.0.0", "wasAllGranted": true}
```

文件不存在、不是合法 JSON 或 `lastVersion` 为空都视为没有文件。写入先写 `.part` 再重命名。该目录在 macdeploy 的每用户数据路径内，删除应用后的清理会一并删除。

### 判定规则
`GetPermissionStatus` 每次调用按下表处理，"当前全部满足"指没有任何一项为 `missing`。

| 条件 | isReauthRequired | 状态文件 |
| --- | --- | --- |
| 没有文件 | false | 写入 `{当前版本, 当前是否全部满足}` |
| 当前全部满足 | false | 写入 `{当前版本, true}`（内容已相同则不写） |
| 当前有 missing，`lastVersion` 与当前版本相同 | false | 不变 |
| 当前有 missing，版本不同，`wasAllGranted` 为 false | false | 不变 |
| 当前有 missing，版本不同，`wasAllGranted` 为 true | true | 不变，因此后续调用持续为 true |

`AcknowledgeReauth` 重新检测两项权限，写入 `{当前版本, 当前是否全部满足}` 作为新基线：用户知晓后不再重复提示；若此时仍缺权限，`wasAllGranted` 记为 false，之后的更新不再把"早已缺失"当作更新导致的失效。两项恢复授权后下一次 `GetPermissionStatus` 自动写回 `true` 并停止提示。

### 异常与错误码
状态文件读取失败（权限、目录等）与写入失败返回包装错误，不静默忽略。

## 开发调试
- `DESKLINK_HELPER_BINARY`：覆盖 helper 来源，只影响部署时复制的 desk-link 服务程序。
- 开发构建指版本恰好为 `0.0.0-dev` 的构建，部署时自动追加 `--allow-missing-sunshine`，应用包缺少 Sunshine.app 时也能完成部署；非开发版本缺少 Sunshine.app 会在授权前报错。Makefile 的 `VERSION` 默认取 `git describe`，默认版本的 `make` 产物不会追加该参数；构建开发包须执行 `make build-desktop VERSION=0.0.0-dev`，或不带 ldflags 直接 `go build`；`make build-macos-app` 与 `make run-desktop` 在未给 `SUNSHINE_APP` 且未显式给 `VERSION` 时默认以 `0.0.0-dev` 构建，给了 `SUNSHINE_APP` 时取 `git describe`。
- 部署必须在 `.app` 内运行；`make run-desktop` 在 macOS 上构建并 `open bin/DeskLink.app`，可以完成部署；直接运行裸二进制（如 `bin/desklink` 或其他系统）时只能查询状态。

## 已知限制
- 权限检测的是 DeskLink 桌面应用进程自己的授权。实际抓屏与注入输入的 Sunshine 以 LaunchDaemon 运行，系统把权限归到哪个进程，需要在真实机器上实测确认（见 notes.md 待实测）。
