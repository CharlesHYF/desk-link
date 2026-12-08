# 真实环境不显示模拟数据回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | Wails 窗口内最近连接、传输、组件版本等显示模拟记录 | 在真实环境打开连接码页 | `loadDeskSnapshot` 在 Wails 环境先展开 `mockDeskDataSource.loadSnapshot()` 再覆盖真实字段 |
| R-02 | 串流页延迟、码率与曲线是随机模拟值 | 在真实环境连接后查看串流工具栏 | 视图自己按定时器生成随机值，不来自数据源 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| D-01 | Wails 环境读取快照 | 账号、本机名称、tailnet IP、设备为真实值，其余字段为空值或安全默认值，`streamStats` 为 null | `tests/services/desk.test.ts` |
| D-02 | Wails 环境真实服务读取失败 | 账号与设备为空，连接码为空 | `tests/services/desk.test.ts` |
| D-03 | 浏览器预览读取快照 | 仍返回模拟的连接码与串流统计 | `tests/services/desk.test.ts` |
| S-01 | 串流统计为 null | 显示"暂无数据"，不出现 ms、Mbps 数值 | `tests/views/stream.test.ts` |
| S-02 | 统计为 null 并经过多个统计周期 | 仍无数值，视图不生成随机值 | `tests/views/stream.test.ts` |
| S-03 | 数据源提供统计 | 显示延迟与码率数值，不显示"暂无数据" | `tests/views/stream.test.ts` |

## 复现测试先失败的记录
- D-01、D-02 在修复前失败：快照含模拟的传输与组件版本，连接码为 482913。
- D-03 在修复前失败：快照没有 `streamStats`。
- S-01、S-02、S-03 在修复前失败：找不到 `data-testid="stream-stats"` 元素。

## 已知遗留
- 连接记录不再属于快照，改由 `ListConnectionRecords` 读取。
- 连接码页最近连接列表为空时在页面内显示空状态（`data-testid="recent-empty"`）。
- 设置页 HostSection 已有空状态（records 为空时显示"暂无连接记录"），无需改动。
- `TransferPanel` 的模拟收文件入口在 `incomingFileNames` 为空时取不到文件名，该文件不在本任务范围。
