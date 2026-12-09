# 登录等待后暂不登录再重新进入回归用例
> 创建日期：2026-12-09

## 问题与根因

| 编号 | 问题 | 复现步骤 | 根因 |
| --- | --- | --- | --- |
| R-01 | 引导页点"登录 Tailscale"进入等待后点"不登录，用连接码连接"，回到首页再进入引导页登录步骤，仍显示"请在浏览器中完成登录" | 登录步骤点登录，点不登录，进入 `/devices`，再次进入 `/onboarding` 并走到登录步骤 | `skipLogin` 只写完成标记并跳转，没有清除全局状态 `deskStatus.isLoginPending` 与 `loginError`；`loginPhase` 在 `isLoginPending` 为 true 时判定为 waiting，重新挂载的页面沿用该状态 |

## 用例

| 编号 | 场景 | 期望 | 对应测试 |
| --- | --- | --- | --- |
| LS-01 | 登录等待中不登录、回首页、再进入登录步骤 | 显示可点击的登录按钮，不显示等待文案；再点登录 `startLogin` 共调用 2 次并进入等待，可重新打开登录页 | `tests/views/onboardingLoginSkip.test.ts` |
| LS-02 | 登录等待中不登录 | 不调用 `logout`，`nodeState` 与 `authUrl` 保持不变 | `tests/views/onboardingLoginSkip.test.ts` |
| LS-03 | 重新进入后点登录再点重新打开登录页 | `openLoginPage` 调用 1 次 | `tests/views/onboardingLoginSkip.test.ts` |
| LS-04 | 连续 3 轮登录、不登录、重新进入 | 每轮进入时都有登录按钮，`isLoginPending` 都为 false | `tests/views/onboardingLoginSkip.test.ts` |
| LS-05 | 同一页面连续点两次不登录 | 不报错，`isLoginPending` 为 false，`loginError` 为空 | `tests/views/onboardingLoginSkip.test.ts` |
| LS-06 | `startLogin` 失败显示错误后不登录，再进入 | 不再显示旧错误，可重新发起登录 | `tests/views/onboardingLoginSkip.test.ts` |
| LS-07 | `startLogin` 请求未返回时不登录，请求随后失败 | 失败不写入 `loginError`，`isLoginPending` 为 false，再进入无错误区 | `tests/views/onboardingLoginSkip.test.ts` |
| LS-08 | 不登录后旧浏览器完成登录，推送 `running` | `nodeState` 为 `running`，`isSignedIn` 为 true，账号同步，不调用 `logout` | `tests/views/onboardingLoginSkip.test.ts` |
| LS-09 | LS-08 之后重新进入登录步骤 | 不显示等待文案，显示"已登录 owner@example.com"与下一步按钮，不显示登录按钮 | `tests/views/onboardingLoginSkip.test.ts` |
| LS-10 | 不登录后后台推送带 `errorMessage` 的 `needs-login` 事件 | `isLoginPending` 为 false，`loginError` 保留该新错误，重新进入显示该错误且不显示等待文案 | `tests/views/onboardingLoginSkip.test.ts` |

## 复现测试先失败的记录
- 修复前命令：`npx vitest run tests/views/onboardingLoginSkip.test.ts`，9 项中 6 项失败。
- LS-01、LS-04、LS-05 失败：`expected true to be false`，对应 `deskStatus.isLoginPending` 跳过后仍为 true。
- LS-03 失败：`Cannot call trigger on an empty DOMWrapper`，重新进入后没有登录按钮。
- LS-06 失败：`expected '服务未响应' to be ''`。
- LS-07 失败：`expected '连接超时' to be ''`。
- LS-02、LS-08、LS-09、LS-10 在修复前已通过，作为防回退用例保留。LS-09 与 LS-10 来自 PR 审查意见，只补强断言与边界覆盖，不改实现。
