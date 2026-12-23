# macOS 部署与权限服务（setup）
> 模块职责：检查并部署 macOS 后台服务，呈现 Sunshine 的屏幕录制与键鼠控制权限，判定是否需要重新授权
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
                                  |    |    +--> LocalService / Sunshine 权限检查
                                  |    |
                                  |    +--> osascript(管理员授权) / open(系统设置)
                                  |
                                  +--> macdeploy.QueryStatus(launchctl、helper version)
                                  |
                                  +--> 用户配置目录 DeskLink/permission-state.json
```

- 部署命令、权限客户端、重新授权状态存储和应用路径解析均可注入。单元测试使用隔离路径与假服务。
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
| `setup.Service.UpdatePermissionCheck` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.UpdatePermissionCheck` |
| `setup.Service.OpenPermissionSettings` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.OpenPermissionSettings` |
| `setup.Service.AcknowledgeReauth` | `github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service.AcknowledgeReauth` |

## 常量与错误
| 名称 | 值或含义 |
| --- | --- |
| 部署状态 | `not-deployed`、`outdated`、`stopped`、`ready`、`unsupported`、`bundle-not-installed` |
| 权限状态 | `granted`、`missing`、`not-determined`、`not-required`、`unknown` |
| 权限类型 | `screen-recording`、`input` |
| 系统设置条目 | Sunshine；权限结果只对应实际运行的 Sunshine 身份 |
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
| screenRecording | object | 录屏项，含 `status`、`isRequired`、`isVerifiable`、`isRequestable`、`settingsEntryName` |
| input | object | 键鼠投递项，字段同录屏项 |
| checkStatus | string | 当前检查状态，用于区分组件缺失、无用户会话、未开始、过期、旧版本与查询失败 |
| isHostReady | bool | 必需权限和当前执行进程均已通过检查，可继续启用被控 |
| isRestartRequired | bool | 需要重新启动 Sunshine，再核对实际权限结果 |
| isReauthRequired | bool | 更新后权限失效，需要弹出重新授权引导 |

`OpenPermissionSettingsRequest`

| 字段 | 类型 | 校验规则 |
| --- | --- | --- |
| kind | string | 必填，只能是 `screen-recording` 或 `input` |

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

## 普通打开恢复

`GetDeployStatus` 只读取部署与运行状态。`macdeploy.QueryStatus` 负责判断程序、版本、部署定义和 core job 是否加载。桌面再通过已认证 `GetRuntimeStatus` 核验运行就绪。原先用 `launchctl print` 成功显示"后台服务运行正常"的规则作废。Windows 也由桌面 Go 的同一恢复协调流程处理，macOS 的部署、迁移和权限引导分别走对应模块。

| 观察结果 | 界面及动作 |
| --- | --- |
| 程序、部署定义缺失或版本过旧 | 继续使用原有 `not-deployed`、`outdated` 和授权部署流程。 |
| 程序和版本匹配，但激活定义尚未升级、服务未加载或读权限被拒 | 显示已部署但不可恢复及实际原因。由现有部署入口处理需要管理员的修复，查询本身保持只读。 |
| 已加载，业务未运行 | 显示可恢复的 `stopped`，另在响应中标记 `isServiceLoaded`。明确打开入口可发一次平台激活，后台登录项与状态刷新只显示观察结果。 |
| 已进入认证或业务初始化 | 显示正在启动。通过原有本机令牌调用 `GetRuntimeStatus`，只对受用户明确打开驱动的同一实例提交一次 `StartRuntime`。业务初始化中只读取进度。 |
| 已认证确认 `running` | 显示 `ready`，恢复刷新本机、权限和设备状态。Sunshine 权限与采集就绪按现有独立检查判定。 |
| 本次系统运行内的上一次明确退出未完全停止 | 从固定结果文件显示已核对的失败阶段。若激活后 core 仍等待清理，保留停止意图并显示"重试退出"。用户可先完成残留清理，下一次普通打开可恢复业务。 |

桌面启动时在后台工作任务中做上述判断，主窗口照常响应。恢复先使用当前可信发现文件，发现旧代次、启动中或停止中状态时按同一流程有界等待。确需激活时 macOS 连接已安装的 launchd socket，Windows 打开已注册的本机 named pipe。握手成功后重新读取发现文件，核对新实例、凭据与可启动状态再提交 `StartRuntime`。整次明确打开的恢复上限初定 25 秒，超时、拒绝和需要更新显示各自状态。后续业务激活由新的普通打开动作发起。用户明确点"重试退出"时可单独激活控制入口来清理自有残留。只读刷新、重连、权限检查和窗口可见性均不发起平台激活。

显式打开入口见 [Presence](presence.md#明确退出与普通打开)。已有 `--background` 登录启动即使按用户设置显示窗口，也保持只读。开机时 core 由系统策略启动。更新后的重开带维护原因，恢复结果由安装/升级流程负责，不作为同次系统运行内的隐式人工激活。主窗口订阅当前进程的明确打开恢复状态，显示实际错误原因。后续恢复成功后清除错误提示。后台登录项初始化时不触发恢复提示。旧部署修复入口由部署检查保留。 [本机启停契约](../proto/local-api.md#安装态运行生命周期)

首次部署页取消并退出时，`not-deployed` 只是初步判断。桌面使用已安装程序和定义的路径检查、受保护的记录、已知系统服务及受管残留状态核验无需停止。`macdeploy.QueryStatus` 的 `HasResidue` 只检查数据与日志目录。任一已安装路径、系统注册或进程身份不能核验时仍报告原因，保留重试。首次授权取消与已有安装的更新取消沿各自入口处理。

## 管理员授权部署
### 功能描述
`Deploy` 在安装需要更新或修复时以管理员权限运行应用包内的 `desk-link install`。完成部署后，等待已加载的后台以认证接口确认业务已运行。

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
7. 先核对当前版本、程序内容和 core 作业。当前版本已经安装并加载时，直接进入运行状态确认。需要安装或修复时执行 `osascript -e <脚本>`，命令成功后重新核对安装和加载状态。
8. 已核验加载的服务最多等待 25 秒。发现文件暂缺、连接尚未建立、接口尚未挂载或状态为 `starting` 时，限时重新读取已认证的 `GetRuntimeStatus`。确认 `running` 后返回 `ready`，明确失败、认证或信任校验失败、取消和超时均呈现实际提示。状态确认不会主动启动后台。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrDeployCanceled` | osascript 的错误信息或标准输出含 `-128` | 前端显示"已取消管理员授权"，保留"继续"按钮 |
| 包装错误 | 其他 osascript 失败 | 错误文本含标准输出前 256 字节摘要与底层错误（含 stderr 摘要），前端显示失败并允许重试 |
| `ErrDeployInProgress` | 并发调用 Deploy | 前端忽略，等待第一次结果 |
| `ErrBundleNotFound` | 不在 `.app` 内运行 | 开发时请把构建产物放进 `.app` 再部署 |
| `ErrSunshineBundleMissing` | 非开发版本的应用包缺少 `Contents/Resources/Sunshine.app` | 提示重新安装完整的 DeskLink，不弹授权框 |

## 检测 Sunshine 权限

被控端的录屏和键鼠事件投递均由登录用户会话中的 Sunshine 完成。桌面端经已有本地令牌访问 desk-link 服务，读取同一 Sunshine 实例的权限检查。历史上通过 DeskLink 进程检查自身录屏与辅助功能的做法作废。界面分别提示系统设置中的 Sunshine 项目：

| 页面检查项 | Sunshine 字段 | 系统设置位置 |
| --- | --- | --- |
| 屏幕录制 | `screen_recording` | 隐私与安全性 > 屏幕与系统音频录制 |
| 键鼠控制 | `input` | 隐私与安全性 > 辅助功能 |

`GetPermissionStatus` 只读取真实结果，返回每项的 `status`、`isRequired`、`isVerifiable`、`isRequestable`、`settingsEntryName`，以及实例可用状态和被控就绪状态。非 macOS 继续返回两项均无须检查。受支持的 macOS 上，按以下规则显示和判断：

| 条件 | 界面状态 |
| --- | --- |
| `required=false`，字段完整且结果来自当前实例 | 无需授权 |
| `required=true`、`verifiable=true`，且当前采集进程结果为 `granted` | 已授权 |
| 需要验证且状态为 `denied` / `not_determined` | 未授权 / 尚未申请；`denied` 仅表示当前无访问权 |
| 相关字段缺失、重复、不可验证、值未识别或版本尚无接口（HTTP 404） | 未确认，提示缺少检查结果或更新 Sunshine |
| 没有可用 GUI 会话、被控关闭且未启动检查、服务不可达、认证失败 | 分别显示等待登录、待开始检查或暂不可用 |
| 录屏已授予，但刚得到授权的进程尚未重新初始化屏幕采集 | 需要重启 Sunshine 并重新检查 |

运行中的 Sunshine 读不到之后在系统设置中授予的录屏与键鼠权限，两项都会一直返回 `denied`，只有新启动的进程能读到授权结果（2026-12-10 在 macOS 26.5.1 实测：授权后查询仍为 denied，重启 Sunshine 后两项均为 granted）。因此用户点"去授权"打开系统设置后，授权引导、首次引导的权限步骤与重新授权弹框在窗口重新获得焦点或回到前台时，若仍有必需权限未授权，先发起 `restart` 重启 Sunshine 再检测，每次打开系统设置只复查一次。权限列表在仍有未授权项时提供"已在系统设置授权，重新检查"按钮，设置页等没有焦点复查的入口可手动发起。服务端的 `restart` 在需要重启或仍有必需且可验证的权限为 `denied` / `not_determined` 时都允许执行，权限已就绪时拒绝。

启动检查与点击单项"去授权"均经认证本地接口。启动检查在已允许被控时使用当前进程。被控关闭时，由用户操作发起最多三分钟的临时检查，期间保持被控开关关闭及外部转发关闭。Sunshine 自身启动可能发起必要权限提示。单项动作只有在当前结果明确需要验证且可以申请时才执行，成功响应表示动作已发起。打开引导、回到前台以及执行授权后重新查询，全部必要权限及重启检查都通过后才能完成待开启的被控操作。无法确认权限时仍允许使用控制端功能。 被控开关以最新显式操作为准。关闭使已经等待的开启查询和旧引导失效。已经提交的保存按顺序完成，避免旧请求在较新的关闭请求后重新打开被控。

## 更新后重新授权判定

用户状态文件 `~/Library/Application Support/DeskLink/permission-state.json` 记录上次验证成功的 Sunshine 签名身份与必需权限情况。原先记录 DeskLink 自身授权状态的文件不作为 Sunshine 基线。查询临时不可用或结果不完整时保留已知基线。当前 Sunshine 签名身份改变且必需项从已授权变为明确未授权时进入重新授权引导。若尚未取得有效签名身份或实际授权结果，保持未确认。确认引导只更新提示基线，不会改动系统权限。

本地 ad-hoc 签名的代码要求可能随 Sunshine 构建变化，重建后可能需要重新授权。采集和投递仍以最终运行的 Sunshine 进程为准。

ad-hoc 签名的 Sunshine 重建后，系统设置里旧的 Sunshine 条目仍显示打开，但 TCC 按旧的 cdhash 核对，新进程读到的仍是未授权，开关看起来已打开却不生效(决定 80)。权限列表只要有可申请的未授权项就显示提示：在系统设置的列表中选中"Sunshine"，点"-"删除后再点"去授权"重新添加；重新授权弹框的说明文字给出同样的步骤。2026-12-13 起不再等用户点"已在系统设置授权，重新检查"后才显示（原规则作废）：设备主人看到开关已打开就不会去点复查，提示也就一直不出现；当天本机 tccd 日志记录 `Failed to match existing code requirement for subject dev.lizardbyte.app.Sunshine and service kTCCServiceScreenCapture`（PostEvent 同样），证实旧条目对新构建无效。

## 开发调试
- `DESKLINK_HELPER_BINARY`：覆盖 helper 来源，只影响部署时复制的 desk-link 服务程序。
- 开发构建指版本恰好为 `0.0.0-dev` 的构建，部署时自动追加 `--allow-missing-sunshine`，应用包缺少 Sunshine.app 时也能完成部署；非开发版本缺少 Sunshine.app 会在授权前报错。Makefile 的 `VERSION` 默认取 `git describe`，默认版本的 `make` 产物不会追加该参数；构建开发包须执行 `make build-desktop VERSION=0.0.0-dev`，或不带 ldflags 直接 `go build`；`make build-macos-app` 与 `make run-desktop` 在未给 `SUNSHINE_APP` 且未显式给 `VERSION` 时默认以 `0.0.0-dev` 构建，给了 `SUNSHINE_APP` 时取 `git describe`。
- 部署必须在 `.app` 内运行；`make run-desktop` 在 macOS 上构建并 `open bin/DeskLink.app`，可以完成部署；直接运行裸二进制（如 `bin/desklink` 或其他系统）时只能查询状态。

## 已知限制
- 最终 macOS 验收须核对系统设置实际显示的条目、授权前后的首帧与键鼠输入，并覆盖 Sunshine 禁用托盘的原生请求路径。
