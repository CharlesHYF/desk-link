# 诊断包与日志中的配对参数脱敏

## 背景
Moonlight 日志逐条记录请求 URL（`Executing request: "http://[::1]:41989/pair?...&salt=...&clientcert=..."`），Sunshine 在 debug 级别以 `name -- value` 打印同样的查询参数。`salt` 与 PIN 派生 AES 密钥，`clientchallenge`、`serverchallengeresp` 是用该密钥加密的挑战值，三者同时泄露即可离线穷举 4 位 PIN；`clientpairingsecret`、`pairingsecret`、`challengeresponse` 属于同一次配对的秘密材料；`rikey` 是 `/launch` 与 `/resume` 下发的串流输入加密密钥。修复前 `redact.RedactText` 只处理 `code`、`password`、`pin`、`token`、`credential`、`secret` 后缀加 `=` 或 `:` 的字段，上述参数值原样进入桌面端导出的 `desktop/moonlight/*.log` 与被控端诊断包的 `logs/sunshine/`。按安全 Bug 处理。

排查范围与结论：desk-link 服务与桌面端自己的日志、错误消息不含 PIN、连接码、固定密码与会话令牌（配对提交只记 `session_id`、`pairing_id`，Moonlight `pair` 命令输出中的 PIN 已替换为 `****`，tsnet 登录链接由 `tailnet.newUserLogf` 丢弃）；泄露只发生在外部程序日志被采集进诊断包这一处，修复点为 `packages/core/redact`，调用点 `diagnostics.Collector.addLog` 与桌面端 Moonlight 日志导出已经统一经过 `RedactText`，无需改动。另把自有 Sunshine 实例日志级别显式固定为 `info`，避免 debug 级别逐条记录请求参数与串流输入。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | Moonlight 请求 URL 的 `salt`、`clientcert`、`clientchallenge`、`serverchallengeresp`、`clientpairingsecret` 与 `/launch` 的 `rikey` | 对五种请求行调用 RedactText | 值替换为 `***`，`uniqueid`、`uuid`、`devicename`、`rikeyid` 保留；修复前 4 个子用例失败，明文 salt `3fb3e35f...` 原样出现 | TestRedactTextMasksPairingParametersInMoonlightRequests |
| R2 | Sunshine debug 日志 `salt -- <值>` 等 9 行 | 调用 RedactText | 6 个秘密参数值替换为 `***`，`uniqueid`、`devicename`、`phrase` 保留；修复前失败 | TestRedactTextMasksPairingParametersInSunshineDebugLog |
| R3 | XML 响应 `<challengeresponse>`、`<pairingsecret>` | 调用 RedactText | 元素内容替换为 `***`；修复前失败 | TestRedactTextMasksPairingValuesInResponseXML |
| R4 | 被控端诊断包采集含配对参数的 sunshine.log | Collector.Export | `logs/sunshine/sunshine.log` 不含 salt、clientpairingsecret、rikey 明文；修复前三条 NotContains 断言失败 | TestExportMasksPairingParametersInSunshineDebugLog |
| R5 | 桌面端导出含配对参数的 Moonlight 日志 | DeskService.ExportDiagnostics | `desktop/moonlight/` 条目不含 salt、clientchallenge、serverchallengeresp 明文；修复前失败 | TestExportDiagnosticsMasksMoonlightPairingParameters |
| R6 | 定位字段不误伤、重复脱敏幂等 | 调用 RedactText 一次与两次 | 定位字段原样保留，两次结果一致 | TestRedactTextKeepsPairingLocatorFields、TestRedactTextMasksPairingParametersIdempotently |
| R7 | Sunshine 自有实例日志级别 | RenderConfigWithOutput、WriteConfig | 配置含且只含一行 `min_log_level = info` | TestRenderConfigWritesInfoLogLevel、TestWriteConfigPersistsInfoLogLevel |

## 结论
根因是脱敏规则只按凭据字段名后缀匹配，不认识 Moonlight 与 Sunshine 的配对参数名与 `name -- value` 写法。修复为在 `RedactText` 中按参数名单增加 URL 参数、debug 日志与 XML 元素三种写法的替换，参数名单按 Sunshine 源码 `src/nvhttp.cpp` 的读取与响应字段核实，见 `docs/modules/core/redact.md`。
