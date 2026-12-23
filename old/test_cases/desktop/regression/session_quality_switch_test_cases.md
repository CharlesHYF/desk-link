# 会话中保存画质档位回归用例
> 创建日期：2026-12-08

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 会话中在画质面板保存新档位，状态栏显示新档位，Moonlight 实际仍用旧参数 | 以均衡档连接，会话中保存流畅档 | `streaming.Service.SaveQualitySelection` 只写入 `quality.json`，不读取 `SessionRegistry`，也不调用活动会话的 `Restream` |
| R-02 | 中继降档后恢复直连，重新读取画质选项显示已保存的原档位，实际仍是流畅档 | 以高清档连接，链路变中继自动降为流畅，再恢复直连后刷新画质选项 | `buildResponse` 总用已保存设置作为请求档位，不读取会话登记里正在使用的 `Selection` |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| SQ-01 | 会话登记为 balanced，直连下保存 smooth | Restream 调用 1 次且 Preset 为 smooth，响应与会话登记的 Selection.Preset 为 smooth | `internal/streaming/service_test.go` 的 `TestSaveQualitySelectionDuringSessionRestreams` |
| SQ-02 | 会话登记为 balanced，`quality.json` 直接写入 hd | `GetQualityOptions` 返回 balanced，会话结束后返回 hd | `internal/streaming/service_test.go` 的 `TestGetQualityOptionsReturnsSessionSelectionInsteadOfSaved` |
| SQ-03 | 会话已降档为 smooth，链路已恢复直连 | `GetQualityOptions` 返回 smooth，isRelay 为 false | `internal/streaming/service_test.go` 的 `TestGetQualityOptionsReturnsDowngradedSessionSelectionAfterDirectRestored` |
| SQ-04 | 链路中继、会话已降档为 smooth，保存 hd，之后链路改为直连并恢复 | 保存时不 Restream，PreviousSelection 为 hd 且 IsDowngraded 为 true，恢复时以 hd 重新串流 | `internal/streaming/service_test.go` 的 `TestSaveQualitySelectionDuringRelayUpdatesRestoreTarget` |
| SQ-05 | Restream 返回错误 | 返回含"按新档位重新串流失败"的错误，会话登记 Selection 不变，`quality.json` 已保存新档位 | `internal/streaming/service_test.go` 的 `TestSaveQualitySelectionReturnsErrorWhenRestreamFails` |
| SQ-06 | 没有会话时保存 | 不创建会话登记，响应为保存的档位 | `internal/streaming/service_test.go` 的 `TestSaveQualitySelectionWithoutSessionDoesNotRestream` |
| SQ-07 | 恢复按钮显示时直连下保存成功（isRelay 为 false） | `restorePreset` 清空 | `tests/store/quality.test.ts` 的"会话中直连保存成功后清空恢复按钮" |
| SQ-08 | 恢复按钮显示时中继下保存成功（isRelay 为 true） | `restorePreset` 保持不变 | `tests/store/quality.test.ts` 的"中继下保存成功后保留恢复按钮" |
| SQ-09 | 恢复按钮显示时保存失败 | `restorePreset` 保持不变 | `tests/store/quality.test.ts` 的"保存失败时保留恢复按钮" |

## 复现测试先失败的记录
- SQ-01 在修复前失败：`"[]" should have 1 item(s), but has 0`，即 Restream 调用 0 次。
- SQ-02 至 SQ-05 在修复前失败：响应档位取已保存设置而不是会话登记的档位，Restream 错误被吞掉，中继期间不更新恢复目标。
- SQ-07 在修复前失败：保存成功后 `restorePreset` 仍为 hd。
