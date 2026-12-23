# 开发构建版本号不变时必须按服务程序内容判定需要更新

## 背景
开发构建的版本号恒为 `0.0.0-dev`，`QueryStatus` 原先只比较已部署服务程序 `version` 输出与期望版本，新构建的应用沿用旧服务程序，部署页不提示更新。修复后版本一致时再比较已部署与应用内服务程序的 SHA-256，内容不同判定为 `outdated`。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | 版本相同内容不同 | 已部署服务程序内容为 x，应用内为 new-build，二者 version 均为 0.0.0-dev | State 为 outdated，ServiceVersion 为 0.0.0-dev，不调用 launchctl print | TestQueryStatusOutdatedWhenSameVersionButContentDiffers |
| R2 | 版本相同内容相同 | 两个文件内容一致 | 继续 launchctl 检查，返回 ready 或 stopped | TestQueryStatusContinuesToLaunchctlWhenContentSame |
| R3 | 版本不同 | 已部署 version 为 0.9.0，期望 1.0.0，内容相同 | 仍为 outdated，ServiceVersion 为 0.9.0 | TestQueryStatusOutdatedWhenVersionDiffersEvenIfContentSame、TestQueryStatusOutdatedWhenVersionDiffers |
| R4 | 来源路径为空 | HelperSourcePath 为空 | 跳过内容比较，行为与修复前一致 | TestQueryStatusSkipsContentCompareWhenSourcePathEmpty |
| R5 | 应用内文件读取失败 | HelperSourcePath 指向不存在的文件 | 返回错误，错误链含 os.ErrNotExist | TestQueryStatusReturnsErrorWhenSourceUnreadable |
| R6 | 已部署文件读取失败 | 已部署服务程序权限为 000 | 返回 outdated，不返回错误 | TestQueryStatusOutdatedWhenDeployedHelperUnreadable |
| R7 | 桌面端传入应用内服务程序 | 应用包内服务程序内容与已部署不同或相同 | GetDeployStatus 分别返回 outdated 与 ready | TestGetDeployStatusOutdatedWhenBundleHelperContentDiffers |
| R8 | 应用内服务程序不存在 | 应用包没有 Contents/Resources/desk-link | 传空路径，不比较内容，不报错 | TestResolveExistingHelperPath |

## 结论
开发构建重新打包后，只要服务程序内容变化，部署页就判定需要更新；正式版本号不同的判定与既有用例保持不变。
