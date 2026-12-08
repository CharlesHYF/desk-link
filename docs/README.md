# DeskLink 文档

DeskLink 是一款开源免费（GPL-3.0）的远程桌面应用，把 Tailscale、Sunshine、Moonlight 打包成一个安装包，下载一次即可在 macOS 与 Windows 之间低延迟一对一直连控制。

当前状态：1.0 规划中，尚未开工。

| 文档 | 内容 |
| --- | --- |
| [prd.md](prd.md) | 产品定义与 1.0 需求：用户、范围、功能模块、流程、关键数值、验收标准、风险 |
| [decisions.md](decisions.md) | 不可逆或影响较大的取舍及理由 |
| [notes.md](notes.md) | 需求确认记录、调查记录（含来源链接）、待实测项 |
| [modules/README.md](modules/README.md) | 模块文档目录与索引，含剪贴板同步与文件传输的模块文档 |
| [diagrams/clipboard-file.drawio](diagrams/clipboard-file.drawio) | 剪贴板同步与文件传输的数据流图，导出图为同名 PNG |

原型：交互原型由单独的本地 Vue 原型维护，不在本仓库文档内。

## 协作约定
- 不确定的数值与细节由执行方调研后直接决定并修改，依据记入 notes.md 调查记录，取舍以体验最佳为准；只有范围、权限、安全边界等产品方向问题才找设备主人确认。
- 原型只约束交互逻辑与状态，正式开发的视觉样式可重新设计。
- 本项目文档为普通 Markdown，不采用 charles-prd 规范。
