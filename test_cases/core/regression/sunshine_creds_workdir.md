# Sunshine --creds 工作目录必须是可执行文件目录
## 现象
安装版或部署版启动被控端后管理接口认证失败，配置目录下没有凭据文件。`sunshine <conf> --creds` 输出 `Failed to apply config: filesystem error ...`，退出码却是 0，`writeCredentials` 把它当作成功。

## 根因
`writeCredentials` 与 `spawn` 把子进程工作目录设为配置目录。Sunshine 在 `file_apps` 不存在时按相对路径 `SUNSHINE_ASSETS_DIR "/apps.json"` 复制默认应用清单，配置目录下没有 `assets`，复制失败后配置整体不生效，凭据未写入。依据与平台差异见 `docs/notes.md` 调查记录：Sunshine --creds 工作目录与 assets 查找方式。

## 用例
| 编号 | 场景 | 步骤 | 期望 | 对应测试 |
| --- | --- | --- | --- | --- |
| R1 | 工作目录为可执行文件目录 | 替身可执行文件与 `assets/apps.json` 同目录，调用 writeCredentials | 返回 nil，凭据文件存在且非空，应用清单被复制，替身记录的工作目录等于可执行文件目录 | TestWriteCredentialsRunsInBinaryDirectory |
| R2 | 同目录没有 assets | 替身可执行文件目录下没有 assets，替身输出 `Failed to apply config` 且退出码为 0 | 返回 ErrCredentialsFailed，错误信息含替身输出，不含密码，凭据文件不存在 | TestWriteCredentialsFailsWhenAssetsMissingNextToBinary |
| R3 | 退出码 0 但没有写凭据文件 | 替身退出码 0 且不写文件 | 返回 ErrCredentialsFailed，错误信息含 `凭据文件未生成`，不含密码 | TestWriteCredentialsFailsWhenCredentialsFileNotWritten |
| R4 | 凭据文件为空 | 凭据文件存在但大小为 0 | verifyCredentialsFile 返回 ErrCredentialsFailed | TestWriteCredentialsFailsWhenCredentialsFileEmpty |
| R5 | 子进程工作目录 | 子进程模式调用 Start | `--creds` 与正式启动两次调用的工作目录都等于可执行文件目录 | TestStartSpawnsInBinaryDirectory |
| R6 | 退出码非 0 分支不变 | 替身 `--creds` 返回 1 | 返回 ErrCredentialsFailed，错误信息不含密码 | TestStartFailsWhenCredentialsCommandFails |

## 预期
`go test ./packages/core/sunshine/...` 在 macOS 与 Windows runner 均通过；R1 至 R5 在修复前失败（凭据文件不存在或错误为 nil），修复后通过。
