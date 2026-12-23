# 压测说明文档回归用例
> 创建日期：2026-12-05

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | 合并 main 后读取 `test_cases/stress/README.md` | 不含"服务还没有对外接口""ConnectRPC 只有接口定义没有实现"等过期说明 |
| R-02 | 同一文档 | 仍包含 k6 脚本 `remote_api.js` 的说明 |
| R-03 | 文档中以"压测：不适用"开头的段落 | 前一行为空行 |

测试代码：`apps/host-service/internal/daemon/stress_readme_test.go`。
