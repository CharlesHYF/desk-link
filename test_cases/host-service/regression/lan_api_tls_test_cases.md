# 局域网直连接口明文传输凭据回归用例
> 创建日期：2026-12-07
> 修改日期：2026-12-07

## 问题
控制端按 IP 直连时用 `http://<IP>:47980` 发送 RequestSession、SubmitPairingPin 与 Heartbeat，被控端局域网接口用明文监听，临时码、固定密码与会话令牌在网络上明文出现，同网段嗅探或路径上的攻击者抓一次包即可长期无人值守控制。

## 根因
`newDefaultSessionClient` 对所有地址拼 `http://`，`lanAPIServer.Start` 用 `net.Listen` 直接交给明文 `remoteapi.Serve`，没有任何传输层加密。

## 修复
局域网接口改为 TLS 1.3（自签名证书持久化在数据目录）；控制端对非 tailnet 地址走 HTTPS，握手只接受用户从被控端首页核对过的证书指纹，核对前与指纹不符时都不发送凭据；核对过的指纹按 IP 持久化；tailnet 地址保持明文。取舍见 docs/decisions.md 第 27 条。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-TLS-001 | 控制端用固定密码直连回环测试服务，在 TLS 之下抓取原始字节 | 原始字节含固定密码与会话令牌 | 原始字节不含两者，被控端仍收到正确凭据与令牌 | TestDefaultSessionClientEncryptsDirectCredential |
| RG-TLS-002 | 控制端还没有核对指纹就直连 | 无校验，凭据发给任何对端 | 握手被拒绝，凭据与令牌都不发出，错误携带对端实际指纹 | TestDefaultSessionClientWithholdsCredentialUntilFingerprintVerified、TestConnectByCodeWithholdsCredentialUntilFingerprintVerified |
| RG-TLS-003 | 对端在直连地址上只提供明文接口 | 凭据以明文发出 | 连接失败，凭据不发出 | TestDefaultSessionClientRefusesPlaintextServerOnDirectAddress |
| RG-TLS-004 | tailnet 地址创建客户端并发起请求 | 走 tailnet 拨号 | 仍走 tailnet 拨号，不叠加 TLS 握手 | TestDefaultSessionClientUsesTailnetDialerWithoutTLS |
| RG-TLS-005 | 用明文 HTTP 向局域网接口提交固定密码的会话申请 | 返回会话令牌 | 请求失败，无成功响应 | TestLANAPIRefusesPlaintextCredential |
| RG-TLS-006 | 用 TLS 1.3 与 TLS 1.2 各连一次局域网接口 | 无 TLS | 1.3 成功，1.2 被拒 | TestLANAPIRequiresTLS13 |
| RG-TLS-007 | 带证书路径启动服务两次 | 无证书 | 两次证书指纹相同 | TestLANAPIKeepsCertificateAcrossRestarts |
| RG-TLS-008 | 证书文件不存在、损坏、路径为空、目录不可写 | 无证书 | 生成新证书（权限 0600）；不可写时用内存证书继续 | TestLoadOrCreateLANCertificateIsStableWhenPersisted、TestLoadOrCreateLANCertificateRegeneratesCorruptFile、TestLoadOrCreateLANCertificateWithoutPathStaysInMemory、TestLoadOrCreateLANCertificateKeepsRunningWhenSaveFails |
| RG-TLS-009 | 用户核对过的指纹与对端出示的证书不一致（中间人换了证书） | 首次使用信任，凭据发给攻击者 | 握手被拒绝，攻击者收不到凭据 | TestDefaultSessionClientRejectsCertificateDifferentFromVerifiedFingerprint、TestConnectByCodeRejectsWrongFingerprint |
| RG-TLS-010 | 控制端重启后同一 IP 换了证书 | 重启后重新信任，攻击者拿到固定密码 | 已核对指纹持久化，重启后仍拒绝，攻击者收不到凭据 | TestConnectByCodeRejectsReplacedCertificateAfterRestart、TestDefaultSessionClientKeepsFingerprintCheckAfterFactoryRecreated |
| RG-TLS-011 | 用户核对后连接，重启后再连同一 IP | 无 | 第一次带指纹成功并持久化，重启后不带指纹也成功 | TestConnectByCodeSendsCredentialAfterFingerprintVerified、TestConnectByCodeReusesVerifiedFingerprintAfterRestart |
| RG-TLS-012 | 指纹格式不合法 | 无 | 返回 InvalidArgument，不发请求 | TestConnectByCodeRejectsMalformedFingerprint |
| RG-TLS-013 | 被控端本机首页取得证书指纹 | 无指纹可核对 | GetConnectCodeInfo 返回的指纹等于局域网接口出示的证书指纹 | TestLocalAPIExposesLANCertificateFingerprint、TestConnectCodeInfoReportsCertificateFingerprint |
| RG-TLS-014 | 界面收到未核对指纹的失败 | 无 | 显示对端指纹，核对一致才带指纹重发，不一致取消并清除 | 连接码页面测试"对方证书指纹未核对时显示指纹并暂停"与"用户判定指纹不一致时取消" |
