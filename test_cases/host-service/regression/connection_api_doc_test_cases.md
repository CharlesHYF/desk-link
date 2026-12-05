# 连接编排接口文档回归用例
> 创建日期：2026-12-05

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | 读取 `docs/modules/proto/connection-api.md` | 不含 Unimplemented、"属后续任务"、"随服务端实现任务补充"等过期说明 |
| R-02 | 其他错误码表 | 不含 NotFound 行，Unavailable 行说明与 PEER_OFFLINE 的区别 |
| R-03 | ConnectFailureReason 表 PEER_PERMISSION_MISSING 一行 | 注明本模块不产生 |
| R-04 | ConnectFailureReason 表六个原因的界面文案列 | 与 `apps/desktop/internal/connector/failure.go` 的 BuildFailureMessage 一致 |
| R-05 | FindPeer 返回 `tailnet.ErrPeerNotFound` 时调用 ConnectDevice | 返回 `Unavailable`，失败详情 reason 为 PEER_OFFLINE，不向被控端申请会话 |

测试代码：`apps/host-service/internal/connection/connection_api_doc_test.go`。
