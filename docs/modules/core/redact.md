# 文本脱敏（redact）
> 模块职责：对邮箱、IP、私钥、密钥串、凭据字段与配对参数做脱敏，诊断包写入前对全部内容调用
> 负责人：Claude Sonnet 5.5
> 所属应用：packages/core（`redact`），被 apps/host-service 的诊断包生成使用，桌面端复用
> 关联表：无
> 关联服务：docs/modules/host-service/diagnostics.md
> 需求来源：docs/prd.md 3.14 诊断包的脱敏规则，第 4 节安全与隐私底线

## 功能描述
### MaskEmail
`alice@example.com` 变为 `a***@example.com`：保留首字符与域名；没有 `@` 时返回 `***`，空串返回空串。

### MaskIP
IPv4 末段替换为 `x`（`100.64.1.23` 变为 `100.64.1.x`），IPv6 末组替换为 `x`（`fd7a:115c:a1e0::1234` 变为 `fd7a:115c:a1e0::x`）；无法解析时原样返回。

### RedactText
对任意文本按下表依次处理，函数幂等（对结果再处理一次不变）：

| 顺序 | 对象 | 处理 |
| --- | --- | --- |
| 1 | PEM 私钥块（`-----BEGIN ... PRIVATE KEY-----` 到 `END`） | 整体替换为 `[已移除私钥]`；没有结束行时替换到文本末尾；文本以私钥中段开头、只剩结束行时，连同前面的 base64 行一并替换 |
| 2 | `tskey-` 开头的密钥串，`nodekey:`、`privkey:`、`mkey:`、`discokey:`、`machinekey:` 后跟十六进制 | 替换为 `[已移除密钥]` |
| 3 | 邮箱 | 同 MaskEmail |
| 4 | IPv4 | 末段替换为 `x`；回环地址（127.x）与超出范围的数字串不处理，端口号保持原样 |
| 5 | IPv6 | 含两个以上冒号且能解析为 IPv6 的片段，末组替换为 `x`；`::1` 与 `::` 不处理，时间 `12:30:45` 不是 IPv6 |
| 6 | 配对与启动参数 `salt`、`clientcert`、`clientchallenge`、`serverchallengeresp`、`serverchallenge`、`clientpairingsecret`、`challengeresponse`、`pairingsecret`、`plaincert`、`rikey`（大小写不敏感） | 三种写法的值替换为 `***`，保留参数名：Moonlight 请求 URL 的 `name=value`（值到空白、`&`、引号或 `<` 为止）、Sunshine debug 日志的 `name -- value`、XML 响应的 `<name>value</`。`uniqueid`、`uuid`、`devicename`、`phrase`、`updateState`、`rikeyid` 保留，用于定位请求 |
| 7 | `code`、`password`、`pin`、`token`、`credential`、`secret` 字段（大小写不敏感，`=` 或 `:` 分隔，含 JSON 的 `"key":"value"`） | 值替换为 `***`，保留字段名与引号；带引号的值整体替换，不带引号的值到空白、逗号、分号、`&`、`}`、`]` 为止 |

设备名不脱敏。

### 配对参数为什么必须脱敏
Moonlight 默认把每个请求的完整 URL 写入日志（`Executing request: "http://[::1]:41989/pair?...&salt=...&clientcert=..."`）。`salt` 与 PIN 派生 AES 密钥，`clientchallenge` 与 `serverchallengeresp` 是用该密钥加密的挑战值，拿到三者即可离线穷举 4 位 PIN；`clientpairingsecret`、`pairingsecret`、`challengeresponse` 属于同一次配对的秘密材料；`rikey` 是 `/launch` 与 `/resume` 下发的串流输入加密密钥。Sunshine 在 debug 级别以 `name -- value` 形式打印同样的查询参数，依据见 `docs/modules/core/sunshine.md` 的"日志级别"。参数名按 Sunshine 源码 `src/nvhttp.cpp` 的读取与响应字段核实：`get_arg(args, "salt")`、`"clientcert"`、`"rikey"`，`args.find("clientchallenge")`、`"serverchallengeresp"`、`"clientpairingsecret"`，响应 `root.plaincert`、`root.challengeresponse`、`root.pairingsecret`。

Sunshine debug 日志另以 PEM 原文打印一次客户端证书，证书是公开信息，不处理。

## 已知限制
- 字段名按关键词后缀匹配，`status_code=200` 这类含 `code` 的普通字段值也会被替换为 `***`，脱敏宁可多不可少。
- 日志被截取到末尾 10 MiB 时，开头可能是半条日志，被截断在字段中间的敏感值不一定能识别。
- `clientpairingsecret` 在 Moonlight URL 末尾、后面紧跟引号时，第 7 步的 `secret` 字段规则会把结尾引号一起替换，值仍被遮住，只影响引号。
- 性能：约 80 ms 每 MiB，10 MiB 日志约 0.8 秒。
