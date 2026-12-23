# 端口候选范围不进入系统动态端口段

## 背景
被控端候选从 48989 起、控制端回环候选从 49989 起，大部分落在 Windows 与 macOS 动态端口段 49152 到 65535，系统随时分配临时端口。GitHub Windows CI 上回环转发相关用例随机失败（期望 49989 实际 50089），PR #9 合并后 main CI 失败并被 #10 回滚。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | 被控端与回环候选的全部派生端口低于 49152 | 遍历 CandidateBases 与 LoopbackCandidateBases，推导 P+21 与 P+11 | 全部小于 49152，修复前 49189 起的候选失败 | TestCandidatePortsStayBelowDynamicPortRange |
| R2 | 两段候选不重叠 | 取被控端最后一组 P+21 与回环第一组 P-5 比较 | 前者小于后者 | TestHostAndLoopbackCandidateRangesDoNotOverlap |
| R3 | 候选避开标准端口组与 RemoteAPIPort | 遍历全部候选的 P+21 | 小于 RemoteAPIPort 47980 与标准端口组起点 47984 | TestCandidateRangesAvoidStandardPortsAndRemoteAPIPort |
| R4 | 回环转发测试不假设固定端口空闲 | 首次开启、跳过被占用的上次端口、探测后绑定失败三个用例 | 期望值取运行时找到的空闲端口组，连续多次运行结果一致 | TestLoopbackManagerOpenUsesFirstCandidateAndReachesRemote、TestLoopbackManagerOpenSkipsBusyPreviousBase、TestLoopbackManagerOpenFallsBackWhenBindFailsAfterProbe |
| R5 | 选择顺序类用例不依赖真实端口 | SelectPortSet 全部分支 | 空闲判断来自注入的假探测器 | TestSelectPortSet、TestSelectPortSetFromUsesGivenCandidates |

## 结论
根因是候选范围与系统动态端口段重叠，修复为移动候选范围，不是放宽测试断言。
