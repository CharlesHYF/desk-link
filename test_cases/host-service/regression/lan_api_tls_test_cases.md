# 局域网直连接口明文传输凭据回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
控制端按 IP 直连时用 `http://<IP>:47980` 发送 RequestSession、SubmitPairingPin 与 Heartbeat，被控端局域网接口用明文监听，临时码、固定密码与会话令牌在网络上明文出现，同网段嗅探或路径上的攻击者抓一次包即可长期无人值守控制。

## 根因
`newDefaultSessionClient` 对所有地址拼 `http://`，`lanAPIServer.Start` 用 `net.Listen` 直接交给明文 `remoteapi.Serve`，没有任何传输层加密。

## 修复
局域网接口改为 TLS 1.3（自签名证书持久化在数据目录）；控制端对非 tailnet 地址走 HTTPS 并固定首次握手的证书指纹，指纹变化时拒绝连接且不发送凭据；tailnet 地址保持明文。取舍见 docs/decisions.md 第 27 条。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-TLS-001 | 控制端用固定密码直连回环测试服务，在 TLS 之下抓取原始字节 | 原始字节含固定密码与会话令牌 | 原始字节不含两者，被控端仍收到正确凭据与令牌 | TestDefaultSessionClientEncryptsDirectCredential |
| RG-TLS-002 | 同一对端 IP 第二次握手出示不同证书 | 无校验，凭据发给任何对端 | 返回 ErrDirectCertificateChanged，凭据不发出 | TestDefaultSessionClientRejectsChangedDirectCertificate |
| RG-TLS-003 | 对端在直连地址上只提供明文接口 | 凭据以明文发出 | 连接失败，凭据不发出 | TestDefaultSessionClientRefusesPlaintextServerOnDirectAddress |
| RG-TLS-004 | tailnet 地址创建客户端并发起请求 | 走 tailnet 拨号 | 仍走 tailnet 拨号，不叠加 TLS 握手 | TestDefaultSessionClientUsesTailnetDialerWithoutTLS |
| RG-TLS-005 | 用明文 HTTP 向局域网接口提交固定密码的会话申请 | 返回会话令牌 | 请求失败，无成功响应 | TestLANAPIRefusesPlaintextCredential |
| RG-TLS-006 | 用 TLS 1.3 与 TLS 1.2 各连一次局域网接口 | 无 TLS | 1.3 成功，1.2 被拒 | TestLANAPIRequiresTLS13 |
| RG-TLS-007 | 带证书路径启动服务两次 | 无证书 | 两次证书指纹相同 | TestLANAPIKeepsCertificateAcrossRestarts |
| RG-TLS-008 | 证书文件不存在、损坏、路径为空、目录不可写 | 无证书 | 生成新证书（权限 0600）；不可写时用内存证书继续 | TestLoadOrCreateLANCertificateIsStableWhenPersisted、TestLoadOrCreateLANCertificateRegeneratesCorruptFile、TestLoadOrCreateLANCertificateWithoutPathStaysInMemory、TestLoadOrCreateLANCertificateKeepsRunningWhenSaveFails |
