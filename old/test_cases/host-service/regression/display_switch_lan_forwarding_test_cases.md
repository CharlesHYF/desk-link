# 切换显示器后端口组变化局域网转发仍指向旧端口组回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
被控端切换显示器会重启 Sunshine，端口组可能变化。连接码直连的 Moonlight 经局域网转发连接被控端，转发仍指向旧端口组时无法连上新的 Sunshine。

## 根因
`hostStream.syncPortSet` 在端口组变化时只清空并关闭 tailnet 转发，没有处理 `lanForward`。随后的转发判定调用 `startLANForwarding`，发现 `lanForward` 非空就直接跳过，旧转发一直保留。

## 修复
`syncPortSet` 在 hasChanged 时于同一把锁内同时取出并清空 `forwarding` 与 `lanForward`，锁外关闭两者，再调用 `HandleTailnetEvent`，由 `reconcileSunshineForwardingLocked` 按被控开关、登录状态与 `IsLANForwardingEnabled` 决定是否用新端口组重建。端口组不变时不动任何转发。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-DSL-001 | tailnet 未登录，假 Sunshine 以端口组 A 启动并打开局域网转发，SetOutputName 使端口组变为 B | 旧局域网转发没有关闭，只打开过端口组 A 的转发 | 旧局域网转发被关闭，新局域网转发以端口组 B 打开 | TestSwitchOutputRebuildsLANForwardingWhenPortSetChanges |
| RG-DSL-002 | tailnet 已登录且允许局域网转发，局域网与 tailnet 转发都已打开，SetOutputName 后端口组不变 | 无 | 两种转发都不关闭、不重建 | TestSwitchOutputKeepsForwardingWhenPortSetUnchanged |

测试代码：`apps/host-service/internal/daemon/hoststream_test.go`。
