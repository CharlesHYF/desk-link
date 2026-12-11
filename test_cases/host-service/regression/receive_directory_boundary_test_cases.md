# 接收目录写入越出用户目录回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-11

## 问题
接收目录由普通用户进程经本地接口登记，却由以 root 或 LocalSystem 运行的 desk-link 服务写入。Windows 标准用户可读到 `local-api.json` 令牌，把接收目录设为 `C:\Windows\System32` 等目录；macOS 用户可在接收目录内把已建的子目录换成指向任意位置的符号链接。服务随后以特权身份写到这些位置。

## 根因
`DirectoryStore.Set` 只校验绝对路径；`createDirectories`、`writeFile`、`writePartFile` 都用路径式 `os.Stat`、`os.Mkdir`、`os.OpenFile`、`os.Rename`，会跟随符号链接与目录联接，校验与使用之间也没有绑定同一个目录。

## 修复
新增 `policy.go`、`policy_unix.go`、`policy_windows.go`：`Set` 与每次预检、接收都用 `os.OpenRoot` 打开接收目录并校验已打开的目录（unix 特权时属主不能是 root，Windows 特权时真实路径必须位于控制台用户配置目录内）；接收目录内的写操作全部经 `os.Root`。`localtransfer.SetReceiveDirectory` 把 `ErrDirectoryNotAllowed` 映射为 `InvalidArgument`。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-RECVDIR-001 | 特权策略下 Set("/usr")、Set("/") | 成功并写入 receive-dir.json | 返回 `ErrDirectoryNotAllowed`，没有记录文件 | TestDirectoryStoreSetRejectsRootOwnedDirectoryWhenPrivileged |
| RG-RECVDIR-002 | 特权策略下 Set 一个指向 /usr 的符号链接 | 成功 | 返回 `ErrDirectoryNotAllowed` | TestDirectoryStoreSetRejectsSymlinkToRootOwnedDirectoryWhenPrivileged |
| RG-RECVDIR-003 | 特权策略下 Set("/usr/desklink-policy-test/incoming") | 在 root 属主目录下新建目录 | 返回 `ErrDirectoryNotAllowed`，没有新建目录 | TestDirectoryStoreSetDoesNotCreateDirectoriesUnderRootOwnedAncestorWhenPrivileged |
| RG-RECVDIR-004 | 同批次接收 sub/a.txt 后把 sub 换成指向外部目录的符号链接，再接收 sub/b.txt | b.txt 与 .desklink-part 写进外部目录，返回成功 | 返回错误，外部目录为空 | TestReceiveFileRejectsSymlinkedSubdirectory |
| RG-RECVDIR-005 | receive-dir.json 直接写入 /usr，特权策略下 PrepareUpload 与 ReceiveFile | 照常预检并写入 | 都返回 `ErrReceiveDirectoryNotSet`，/usr 下没有新文件 | TestReceiveFileRejectsStoredDirectoryNotAllowed |
| RG-RECVDIR-006 | SetReceiveDirectory 存储返回 `ErrDirectoryNotAllowed` | 返回 Internal | 返回 InvalidArgument | TestSetReceiveDirectoryReturnsInvalidArgumentWhenNotAllowed |
| RG-RECVDIR-007（已作废，2026-12-11 Windows 改为写入权限校验，isPathWithin 与该用例一并删除，见 receive_directory_outside_profile_test_cases.md） | isPathWithin 对比 C:\Users\bob 与 Downloads 子目录、System32、alice、bobby | 无该判断 | 子目录为真，其余为假，bobby 不算在 bob 内 | TestIsPathWithinHandlesWindowsPaths |
| RG-RECVDIR-008 | 显式非特权策略下 Set(t.TempDir()) 与原有全部用例 | 通过 | 仍通过，断言不变 | store_test.go、receiver_test.go 原有用例 |
| RG-RECVDIR-009 | root.Mkdir 后目录名被删除并换成指向接收目录外文件的硬链接，再调用 applyDirectoryOwner | root.Lchown 成功，外部文件属主被改 | 返回错误，外部文件不受影响 | TestApplyDirectoryOwnerRejectsHardlinkedFileReplacingDirectory |
| RG-RECVDIR-010 | 以 SYSTEM 或 root 运行测试，在 t.TempDir() 下 Set 接收目录 | 进程身份判定为特权，临时目录被特权策略拒绝，返回 `ErrDirectoryNotAllowed`，用例失败 | 测试显式使用非特权策略（`directoryPolicy{}`），结果不依赖进程身份；localtransfer 用内存存储 | TestUnsetReceiverEnvUsesUnprivilegedPolicy、TestDirectoryStoreSetCreatesNestedDirectoryAndPersists、TestSetAndGetReceiveDirectory |
| RG-RECVDIR-011 | 以 LocalSystem 运行 daemon 测试，经本地接口 SetReceiveDirectory(t.TempDir()) 与远端上传 | daemon 用 `NewDirectoryStore` 与 `NewReceiver` 取进程身份默认策略，临时目录 C:\Windows\SystemTemp 被拒绝，两个用例在 apiservers_test.go:443、:472 失败 | 两个用例经 `useUnprivilegedReceivePolicy` 注入非特权策略后通过，生产路径不注入时仍按进程身份判定 | TestStartAPIServersLocalInterfaceReadsAndWritesReceiveDirectory、TestStartAPIServersRemoteInterfaceReceivesUploadedFile、TestReceiveDirectoryPolicyOverrideIsNilByDefault、TestNewDirectoryStoreWithPolicyUsesGivenPolicy、TestNewDirectoryStoreKeepsProcessDefaultPolicy、TestNewReceiverUsesPolicyFromOptions、TestNewReceiverKeepsProcessDefaultPolicyWhenOptionIsNil |

RG-RECVDIR-001、002、003、005 先在修复前的代码上以编译失败（缺少 `directoryPolicy` 与 `ErrDirectoryNotAllowed`）复现；RG-RECVDIR-004 在修复前的代码上实跑失败（`An error is expected but got nil`，文件写进外部目录）。Windows 的联接与真实路径校验（`policy_windows.go`）在本机无 Windows 环境，只做了 `GOOS=windows go vet`，需要在 Windows 上实机核验。

RG-RECVDIR-011 已在 Windows 虚拟机以 SYSTEM 身份实跑：修复前的提交上两个用例失败，报"不在用户目录 C:\Users\w1400 内: 接收目录不允许由服务写入"；修复后两个用例与 filerecv 包全部通过。

测试代码：`apps/host-service/internal/daemon/apiservers_test.go`、`apps/host-service/internal/filerecv/policy_test.go`、`store_test.go`、`receiver_test.go` 与 `apps/host-service/internal/localtransfer/service_test.go`。
