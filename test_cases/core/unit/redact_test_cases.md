# 文本脱敏单元测试用例
> 测试代码：`packages/core/redact/redact_test.go`
> 执行命令：`cd packages/core && go test ./redact/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| RD-001 | P0 | 邮箱掩码 | 无 | alice@example.com、单字符本地部分、无 @、空串 | a***@example.com、a***@example.com、***、空串 | 与预计一致 | Pass | TestMaskEmail |
| RD-002 | P0 | IP 末段掩码 | 无 | 100.64.1.23、fd7a:115c:a1e0::1234、无法解析的文本 | 末段或末组为 x，无法解析原样返回 | 与预计一致 | Pass | TestMaskIP |
| RD-003 | P0 | 邮箱、IPv4、IPv6 被替换 | 无 | 含邮箱、100.64.1.23:47989、fd7a:115c:a1e0::1234 的文本 | 邮箱与 IP 被掩码，端口号保持 | 与预计一致 | Pass | TestRedactText 的邮箱、IPv4 保留端口、IPv6 子用例 |
| RD-004 | P0 | PEM 私钥块整体替换 | 无 | 完整私钥块、没有结束行的私钥块 | 替换为 [已移除私钥]，前后文本保留 | 与预计一致 | Pass | TestRedactText 的 PEM 子用例 |
| RD-005 | P0 | 密钥串替换 | 无 | tskey-auth-...、nodekey:...、privkey:... | 替换为 [已移除密钥] | 与预计一致 | Pass | TestRedactText 的 tskey、nodekey、privkey 子用例 |
| RD-006 | P0 | 凭据字段值替换 | 无 | code=123456、PIN=4321 Password=abc12345、JSON "password":"abc12345"、带空格的引号值、驼峰字段 temporaryCode | 值替换为 ***，字段名与引号保留，大小写不敏感 | 与预计一致 | Pass | TestRedactText 的 code 等号、大小写、JSON、引号值、驼峰子用例 |
| RD-007 | P0 | 设备名与回环保持原样 | 无 | work-mac、127.0.0.1:47980、::1 | 原样保留 | 与预计一致 | Pass | TestRedactText 的设备名、回环子用例 |
| RD-008 | P1 | 不误伤时间与非法 IPv4 | 无 | 12:30:45、999.1.1.1 | 原样保留 | 与预计一致 | Pass | TestRedactText 的时间、非法 IPv4 子用例 |
| RD-009 | P1 | 同一行多种敏感内容 | 无 | 邮箱、IP、code=、password= 同行 | 全部被处理 | 与预计一致 | Pass | TestRedactTextHandlesMultipleSecretsInOneLine |
| RD-010 | P0 | 幂等 | 无 | 对已脱敏文本再次脱敏 | 结果不变，不出现 ::xx | 与预计一致 | Pass | TestRedactTextIsIdempotent |
