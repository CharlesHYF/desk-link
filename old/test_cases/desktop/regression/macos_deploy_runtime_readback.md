# macOS 授权部署后等待后台运行确认

管理员授权完成后，已注册的 core 仍需要时间建立本机接口并启动业务。现场首次回读早于后台启动完成，向向导返回 `stopped`，界面留在部署步骤。后续认证查询已返回 `running`。默认接收目录权限告警仅记录日志，与向导等待的部署状态独立。

| 用例 | 输入 | 预期结果 |
| --- | --- | --- |
| `TestDeployWaitsForAuthenticatedRuntimeAfterAuthorization` | 授权成功，运行查询先找不到发现文件、随后返回 404、`starting`、`running` | 先等待认证确认，再返回 `ready`。再次点击时只核验现有部署，不重新请求授权 |
| `TestDeployReportsRuntimeFailureWithoutRequestingAuthorizationAgain` | 当前安装及加载已核验，后台明确等待、启动失败、认证失败或没有读取权限 | 返回实际失败，不声明就绪且不再次提权 |
| `TestDeployRuntimeWaitReportsTimeoutAndCancellation` | 后台持续启动中且期限届满，或在回读完成前用户取消 | 返回超时或取消，不把晚到的成功当作已就绪 |
| `TestGetDeployStatusDistinguishesRegisteredServiceFromRunningBusiness` | 普通状态查询读取已经注册或已经开始运行的服务 | 单次只读查询准确区分 `stopped` 与 `ready` |
| `TestDeployDoesNotRequestAuthorizationAfterPreflightCancellation` | 安装核对过程中调用已取消 | 返回取消，不再执行管理员命令 |
| `后台未加载时保留状态并显示部署错误` | 安装返回未加载状态及说明 | 前端结束加载并显示实际提示 |
