# 被控端防窥模式（privacy-mode）
> 模块职责：保存被控端"防窥模式"设置，在会话开始时按设置打开 Sunshine 的会话防窥开关，会话结束、Sunshine 启动时关闭该开关
> 负责人：Claude Opus 5.5
> 所属应用：apps/host-service（设置保存、会话接线）、apps/desktop（设置页开关）、Sunshine 分支（遮罩窗口）
> 关联表：无，设置保存在 `remote-control.json`
> 关联服务：`hostinfo.Provider`、`session.Manager`、`daemon.hostStream`、`packages/core/sunshine.Client`、Sunshine 分支 `/api/desklink/privacy-mode`
> 需求来源：docs/prd.md 3.10，验收标准 23、24；取舍见 docs/decisions.md 64 至 66

## 总览
```ascii
设置页开关 --SetPrivacyModeEnabled--> LocalService --> hostinfo.Provider (remote-control.json)
                                                              |
会话建立 (session.Manager open 处理) --读取设置--------------+
      |
      v
hostStream.HandleSessionOpen --POST /api/desklink/privacy-mode {"enabled":true}--> Sunshine
                                                                                   |
                                              抓屏开始时显示遮罩，遮罩不进入抓屏画面
会话结束 (end 处理) --{"enabled":false}--> Sunshine 立即移除遮罩
Sunshine 启动 / 切换显示器重启 --{"enabled":false} 或按设置恢复--> Sunshine
```

- 遮罩窗口由 Sunshine 进程创建并持有，抓屏开始时显示，抓屏结束 5 秒后或会话防窥开关关闭时立即移除。
- desk-link 只负责在合适的时间设置 Sunshine 的会话开关，不直接操作屏幕，也不改 `sunshine.conf`，不重启 Sunshine。
- 控制端 `SessionService.SetPrivacyMode` 不在本次范围，仍返回 `Unimplemented`。

## 设置保存
### 功能描述
`hostinfo.Provider` 在 `remote-control.json` 中新增 `is_privacy_mode_enabled` 字段，与"允许被远程控制"写在同一个文件。

| 场景 | 行为 |
| --- | --- |
| 首次安装、文件不存在 | 防窥关闭 |
| 旧版本写入的文件没有该字段 | 防窥关闭，不触发损坏处理 |
| `SetPrivacyModeEnabled(true/false)` | 写文件成功后更新内存值；写失败返回错误，内存值保持原值 |
| 服务重启 | 从文件读取上次保存的值 |

### 接口
`LocalService.SetPrivacyModeEnabled(SetPrivacyModeEnabledRequest{is_enabled})`，返回空消息；未接入设置时返回 `Unimplemented`，保存失败返回 `Internal`，消息"保存防窥设置失败"。`GetLocalStatusResponse.is_privacy_mode_enabled` 返回当前设置。桌面应用经 Wails 绑定 `DeskService.SetPrivacyModeEnabled` 与 `GetLocalStatus` 读写。

## 会话接线
### 功能描述
| 时机 | 位置 | 调用 | 失败处理 |
| --- | --- | --- | --- |
| 会话建立后，`RequestSession` 返回前 | `session.Manager` open 处理 -> `hostStream.HandleSessionOpen` | `SetPrivacyMode(设置值)` | 记录警告日志，会话照常建立，本次不显示遮罩 |
| 会话结束（远端结束、本机断开、租约过期） | `hostStream.HandleSessionEnd`，在 `CloseApp` 之前 | `SetPrivacyMode(false)` | 记录警告日志，继续关闭串流；Sunshine 在抓屏结束 5 秒后自行移除遮罩 |
| Sunshine 启动成功后 | `hostStream.startInstance` | `SetPrivacyMode(false)` | 记录警告日志 |
| 会话中切换显示器重启 Sunshine 后 | `streamOutputController.SetOutputName` | 有进行中会话时按设置重新设置 | 记录警告日志 |

- 会话建立处理在 `session.Manager.Open` 返回前同步执行，先于控制端启动 Moonlight，抓屏开始时开关已经生效。
- 同一设备重连替换旧会话时不执行结束处理，新会话的建立处理按设置重新设置开关。
- 单次调用超时 3 秒（`privacyModeTimeout`），Sunshine 无响应时不会长时间阻塞申请会话。
- Sunshine 不支持该接口（返回 404）时 `SetPrivacyMode` 返回 `ErrPrivacyAPIUnsupported`，按失败处理。

### 恢复保证
| 场景 | 恢复方式 |
| --- | --- |
| 控制端主动断开、本机点"断开" | 会话结束处理关闭开关，Sunshine 立即移除遮罩 |
| 网络中断 | 会话租约 30 秒过期后执行结束处理；Sunshine 侧抓屏结束（Moonlight 超时断开）5 秒后也会移除遮罩，先到者生效 |
| desk-link 服务异常退出 | Sunshine 不受影响，抓屏结束 5 秒后移除遮罩；服务重启后启动 Sunshine 时关闭开关 |
| Sunshine 崩溃或被结束 | 遮罩窗口属于 Sunshine 进程，系统随进程回收；新进程的会话开关默认关闭 |

## 平台实现（Sunshine 分支）
- macOS：已有遮罩实现（`src/platform/macos/desklink_privacy_overlay.mm`），本次补齐主线程事件循环与全部显示器覆盖，见 Sunshine 分支 `docs/modules/macos-privacy.md`。
- Windows：新增 `src/platform/windows/desklink_privacy_overlay.cpp`，每个显示器一个置顶、鼠标穿透的黑色窗口，`SetWindowDisplayAffinity(WDA_EXCLUDEFROMCAPTURE)` 排除出抓屏，见 Sunshine 分支 `docs/modules/windows-privacy.md`。

## 已知限制
- 被控端本地鼠标指针仍可见；Windows 安全桌面（UAC、锁屏）与 macOS 系统通知、权限弹窗可能显示在遮罩之上。
- 会话中新接入的显示器不会被覆盖，下次会话开始时覆盖。
- 本地用户无法在被控端自行取消遮罩，需要在本机点"断开"或等待会话结束。

## 测试
- Go：`apps/host-service/internal/hostinfo/provider_test.go`（默认关闭、重启保留、旧文件、保存失败）、`internal/localservice/privacy_mode_test.go`、`internal/session/manager_test.go`（open 处理顺序）、`internal/daemon/privacy_mode_test.go`（启动重置、开始与结束调用顺序、租约过期、失败不阻断、切换显示器恢复）、`packages/core/sunshine/privacy_test.go`、`apps/desktop/internal/deskservice/service_test.go`。
- 前端：`tests/views/hostSection.test.ts`、`tests/store/desk.test.ts`、`tests/services/desk.test.ts`。
- 用例说明见 `test_cases/host-service/unit/privacy_mode_test_cases.md`，实机验收见 `test_cases/desktop/manual/privacy_mode.md`。
