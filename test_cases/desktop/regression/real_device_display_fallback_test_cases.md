# 真实设备空显示器列表与空设备列表回归用例
> 创建日期：2026-12-07

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 连接真实设备后打开串流页报 `TypeError: Cannot read properties of undefined (reading 'id')` | 登录后在设备列表连接任一真实设备 | `buildDeskDevice` 把真实设备的 `displays` 设为空数组，串流页 `onMounted` 仍直接读 `device.displays[0].id`，`findDisplay` 在列表为空时返回 `undefined`，`DeskQualityPicker` 随后读 `.label` 报错 |
| R-02 | 未登录或同账号没有其他设备时直接访问串流页报 `reading 'os'` | `deskData.devices` 为空时打开 `/stream/:deviceId` | 串流页 `device` 在列表找不到时回退到 `deskData.devices[0]`，列表为空时为 `undefined`，模板直接读 `device.os` |
| R-03 | 未登录或同账号没有其他设备时打开设置页画质区报 `reading 'displays'` | `deskData.devices` 为空时打开 `/settings/quality` | `QualitySection` 的 `host` 在列表为空时为 `undefined`，模板读 `host.displays.length`，设备选择的 setter 读 `displays[0].id` |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| D-01 | `findDisplay` 的设备没有显示器信息 | 返回 `DEFAULT_DISPLAY`：编号 `m1`、1080p、60 Hz、无 HDR、主屏 | `tests/utils/streamQuality.test.ts` |
| D-02 | `findDisplay` 的编号不存在但设备有显示器 | 仍返回第一块显示器 | `tests/utils/streamQuality.test.ts` |
| D-03 | 默认显示器参与画质计算 | `computeQualityOptions` 给出至少一个预设 | `tests/utils/streamQuality.test.ts` |
| D-04 | 串流页挂载 `displays` 为空的设备 | 不抛错，`qualityHostId` 为设备编号，`qualityMonitorId` 为默认显示器编号 | `tests/views/stream.test.ts` |
| D-05 | 上述设备打开画质面板与显示器面板 | 画质选择器正常渲染，显示器面板列出默认显示器 | `tests/views/stream.test.ts` |
| D-06 | `deskData.devices` 为空时挂载串流页 | 不抛错，跳转到 `/devices`，不渲染串流画面 | `tests/views/stream.test.ts` |
| D-07 | 路由设备编号不在列表中 | 不回退到第一台设备，跳转到 `/devices`，不改写画质状态 | `tests/views/stream.test.ts` |
| D-08 | `deskData.devices` 为空时挂载画质区 | 不抛错，只显示空态提示，不渲染折叠行、设备选择与画质选择器 | `tests/views/qualitySection.test.ts` |
| D-09 | 设备 `displays` 为空时挂载画质区 | 不抛错，画质选择器按默认显示器渲染，显示器折叠行保持收起 | `tests/views/qualitySection.test.ts` |
| D-10 | 设备列表由空变为非空 | 空态提示消失，画质选择器出现 | `tests/views/qualitySection.test.ts` |

## 复现测试先失败的记录
- D-01 在修复前失败：`AssertionError: expected undefined to match object`。
- D-03 在修复前失败：`TypeError: Cannot read properties of undefined (reading 'nativeResolution')`。
- D-04、D-05、D-07 在修复前失败：`TypeError: Cannot read properties of undefined (reading 'id')`。
- D-06 在修复前失败：`TypeError: Cannot read properties of undefined (reading 'os')`。
- D-08、D-10 在修复前失败：`TypeError: Cannot read properties of undefined (reading 'displays')`。
- D-09 在修复前失败：`expected false to be true`，画质选择器未渲染。
- D-02 在修复前已通过，作为防回退用例保留。
