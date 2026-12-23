# docs/modules/ 目录说明
> 每个功能模块一个 `.md`，按应用分子目录，目录名与 `apps/<应用名>/` 一致；共享库 `packages/<库名>/` 用库名作目录名。

```text
docs/modules/
  README.md
  desktop/        apps/desktop 的模块文档(overview.md、setup.md、moonlight.md、update.md、clipboard.md、file-transfer.md、quality.md、streaming.md、desk-service.md、settings.md、presence.md)
  host-service/   apps/host-service 的模块文档(overview.md、appwatch.md、cleanup.md、pairing.md、connection.md、hostinfo.md、connect-code.md、clipboard-sync.md、file-receive.md、records.md、diagnostics.md)
  installer/      apps/installer 的模块文档(overview.md、layout.md、payload.md、winsys.md、setup.md、teardown.md)
  core/           packages/core 的模块文档(ports.md、tailnet.md、sunshine.md、macdeploy.md、updater.md、display.md、ciworkflow.md、logging.md、redact.md；localapi 见 proto/local-api.md)
  proto/          packages/proto 的模块文档(host-info.md、remote-api.md、local-api.md、connection-api.md、mobile-client.md、local-transfer.md)
  tools/          仓库工具脚本的模块文档(evidence-collection.md)
```

## 要求
- 编码前先写模块文档，评审通过后再进入编码
- 文档模板见 charles-coding skill 的 `templates/module-doc.md`
- 每个功能包含：功能描述、接口信息、入参要求、返回、业务流程、异常与错误码
- 文档随功能变更同步更新，代码实现须与文档一致

## 索引追加
- `desktop/desk-service.md`：桌面应用 DeskService，Wails 绑定、本地接口转交、节点状态事件与设备连接流程
- `desktop/settings.md`：桌面端设置持久化（开机启动界面、关闭到托盘、语言、文件接收目录），SettingsService 与 Go 侧变更订阅
- `desktop/presence.md`：桌面端正在被控提示条、托盘与菜单栏、关闭到托盘、登录项（`--background`）与卸载时的登录项清理
- `core/logging.md`：轮转日志，带大小轮转的文件日志、各平台日志目录、近期日志文件列表与打开失败时降级为 stderr
- `desktop/clipboard.md`：桌面端剪贴板同步，Access 平台实现、Agent 的轮询去抖、大小校验、回环抑制与接收写入路径
- `desktop/file-transfer.md`：桌面端文件发送，扫描、预检、顺序上传、进度事件与取消、错误分支
- `host-service/clipboard-sync.md`：剪贴板转发中枢 Hub、控制角色 Controller 与本地传输接口 LocalTransferService 的实现
- `host-service/file-receive.md`：被控端文件接收器，接收目录、预检、`.desklink-part` 写盘与重命名
- `proto/local-transfer.md`：桌面端调用本机 desk-link 的 LocalTransferService 接口与限额常量
- 端到端数据流图见 `docs/diagrams/clipboard-file.drawio`（同名 PNG 为导出图）
- `tools/evidence-collection.md`：实机证据采集脚本，macOS 与 Windows 按时间窗口只读采集版本、日志与系统概况并输出脱敏 zip
