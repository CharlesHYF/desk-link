# 模块文档目录说明回归用例
> 创建日期：2026-12-05

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | 解析 `docs/modules/README.md` 的 text 代码块 | 每个以 `/` 结尾的目录名只出现一行 |
| R-02 | 读取 `desktop/` 行 | 同时包含 `overview.md` 与 `moonlight.md` |
| R-03 | 读取 `host-service/` 行 | 同时包含 `overview.md`、`pairing.md` 与 `connection.md` |

测试代码：`apps/host-service/internal/daemon/modules_readme_test.go`。
