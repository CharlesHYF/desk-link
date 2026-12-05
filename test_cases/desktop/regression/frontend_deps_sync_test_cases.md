# 锁文件变化后重新安装前端依赖回归用例
> 创建日期：2026-12-06

根因：`scripts/test.sh` 只在 `node_modules` 不存在时安装依赖，集成目录沿用旧的 `node_modules`，合并新增依赖的任务后 CI 找不到依赖而失败。修复为记录 `package-lock.json` 的 SHA-256，摘要不一致时执行 `npm ci`。

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | `node_modules` 不存在 | 执行 1 次 `npm ci --no-audit --no-fund`，退出码 0 |
| R-02 | `node_modules` 存在，摘要文件内容与锁文件不一致 | 执行 1 次 `npm ci`，摘要文件更新为当前锁文件的 SHA-256 |
| R-03 | `node_modules` 存在，没有摘要文件 | 执行 1 次 `npm ci` |
| R-04 | `node_modules` 存在，摘要与锁文件一致 | 不执行 `npm ci`，退出码 0 |
| R-05 | 摘要不一致且 `npm ci` 失败 | 脚本退出码非 0，摘要文件保持旧值，下一次仍会重装 |
| R-06 | 摘要一致后修改锁文件内容 | 再次执行时触发 `npm ci` |

测试代码：`apps/desktop/frontend/tests/scripts/syncFrontendDeps.test.ts`，用假 `npm` 放在 `PATH` 最前记录调用。被测脚本：`scripts/sync-frontend-deps.sh`。
