# 传输限额与剪贴板大小校验单元测试用例
> 测试代码：`packages/core/transferlimit/limits_test.go`
> 执行命令：`cd packages/core && go test ./transferlimit -race -v`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| TL-001 | P1 | 文本空内容 | - | TEXT，0 字节 | 通过 | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-002 | P0 | 文本恰好 1 MiB | - | TEXT，1048576 字节 | 通过 | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-003 | P0 | 文本超过 1 MiB | - | TEXT，1048577 字节 | `ErrClipboardTooLarge` | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-004 | P0 | PNG 恰好 16 MiB | - | IMAGE_PNG，16777216 字节 | 通过 | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-005 | P0 | PNG 超过 16 MiB | - | IMAGE_PNG，16777217 字节 | `ErrClipboardTooLarge` | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-006 | P1 | 文本不套用 PNG 上限 | - | TEXT，2 MiB | `ErrClipboardTooLarge` | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-007 | P0 | 类型未指定 | - | UNSPECIFIED，1 字节 | `ErrClipboardTypeUnsupported` | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-008 | P1 | 未知类型 | - | 枚举值 99，1 字节 | `ErrClipboardTypeUnsupported` | 与预计一致 | Pass | TestValidateClipboardSize |
| TL-009 | P1 | 常量取值 | - | 读取各常量 | 与需求一致，`FileReadMaxBytes` 大于 `FileChunkBytes` | 与预计一致 | Pass | TestConstantsMatchSpecification |
