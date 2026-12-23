# 连接码首次使用信任与去掉连接详情回归用例
> 创建日期：2026-12-10

## 问题

| 编号 | 问题 | 复现步骤 | 原因 |
| --- | --- | --- | --- |
| R-01 | 首页本机卡片的"连接详情"太碍眼，首次连接码连接需要用户核对指纹并多点一次 | 新装两台电脑，控制端输入 IP 与连接码提交 | 控制端在没有已保存指纹时拒绝握手，要求用户带外核对 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| C-01 | 首次连接某个 IP | 自动信任对方证书，凭据只在 TLS 握手成功后发出一次，保存该指纹 | `apps/host-service/internal/connection/direct_fingerprint_test.go` `TestConnectByCodeTrustsCertificateOnFirstUse` |
| C-02 | 对方证书与已保存指纹不同 | 握手失败、凭据不发出 | `TestConnectByCodeRejectsReplacedCertificateAfterRestart` |
| C-03 | 连接码页收到证书变化 | 显示"与上次连接时不同"警告，确认后带新指纹重新提交，取消不提交 | `apps/desktop/frontend/tests/views/connectCode.test.ts` |
| C-04 | 本机卡片有证书指纹 | 不显示连接详情与指纹 | `apps/desktop/frontend/tests/views/onboarding.test.ts` |

## 复现测试先失败的记录
- C-01 修复前失败：`failed_precondition: 尚未核对对方电脑的证书指纹，凭据没有发送`。
- C-03、C-04 修复前 3 个用例失败。
