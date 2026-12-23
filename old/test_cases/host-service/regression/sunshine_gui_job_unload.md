# 覆盖部署等待旧 Sunshine 用户作业卸载

macOS `launchctl bootout` 返回成功时，正在处理终止信号的作业可能仍可被 `launchctl print` 查到。macOS 26.5.1 的隔离作业在 5 次带延迟退出的测试中有 4 次出现相同 PID 及 `SIGTERMed` 状态，之后才返回 113。部署流程应在原停止期限内继续核验，自有进程已退出且作业确认不存在后再替换文件。

| 用例 | 输入 | 预期结果 |
| --- | --- | --- |
| `TestInstallWaitsForPreviousSunshineUserJobToUnload` | 覆盖部署有可信旧用户记录，`bootout` 接受后作业短暂可见，随后返回 113 | 只发一次 `bootout`，等待作业卸载后完成部署 |
| `TestStopSunshineVerifiesLaunchJobIsUnloaded` | 已核验归属的作业在停止期限内始终可见 | 停止失败，向调用方保留超时原因 |
| `TestStopSunshineRejectsUnverifiedJobAfterProcessStop` | 连续核验进程后遇到作业归属变化、查询 I/O 错误或完成前取消 | 停止失败，保留真实错误，不重复卸载作业 |
