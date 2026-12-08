# docs/modules/ 目录说明
> 每个功能模块一个 `.md`，按应用分子目录，目录名与 `apps/<应用名>/` 一致；共享库 `packages/<库名>/` 用库名作目录名。

```text
docs/modules/
  README.md
  desktop/        apps/desktop 的模块文档(overview.md、setup.md、moonlight.md、update.md、quality.md、streaming.md、desk-service.md、settings.md、presence.md)
  host-service/   apps/host-service 的模块文档(overview.md、appwatch.md、cleanup.md、pairing.md、connection.md、hostinfo.md、connect-code.md、records.md、diagnostics.md)
  installer/      apps/installer 的模块文档(overview.md、layout.md、payload.md、winsys.md、setup.md、teardown.md)
  core/           packages/core 的模块文档(ports.md、tailnet.md、sunshine.md、macdeploy.md、updater.md、display.md、ciworkflow.md、logging.md、logfile.md、redact.md；localapi 见 proto/local-api.md)
  proto/          packages/proto 的模块文档(host-info.md、remote-api.md、local-api.md、connection-api.md、mobile-client.md)
```

## 要求
- 编码前先写模块文档，评审通过后再进入编码
- 文档模板见 charles-coding skill 的 `templates/module-doc.md`
- 每个功能包含：功能描述、接口信息、入参要求、返回、业务流程、异常与错误码
- 文档随功能变更同步更新，代码实现须与文档一致

## 索引追加
- `desktop/desk-service.md`：桌面应用 DeskService，Wails 绑定、本地接口转交、节点状态事件与设备连接流程
- `desktop/settings.md`：桌面端设置持久化（开机启动界面、关闭到托盘、语言、防窥自动开启、文件接收目录），SettingsService 与 Go 侧变更订阅
- `desktop/presence.md`：桌面端正在被控提示条、托盘与菜单栏、关闭到托盘、登录项（`--background`）与卸载时的登录项清理
- `core/logging.md`：轮转日志，带大小轮转的文件日志、各平台日志目录与打开失败时降级为 stderr
