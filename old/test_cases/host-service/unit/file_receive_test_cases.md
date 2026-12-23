# 文件接收器单元测试用例
> 被测代码：`apps/host-service/internal/filerecv/*.go`，测试代码：同目录 `*_test.go`
> 执行命令：`cd apps/host-service && go test ./internal/filerecv -race -v`
> 替身说明：磁盘剩余空间与时钟由 Options 注入，文件系统一律是 `t.TempDir()` 下的临时目录，不触碰真实下载目录；Windows 磁盘写满错误码由 `isNoSpaceError` 单独识别，对应用例在 Windows 上跳过

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| FR-001 | P0 | 文件数量越界被拒 | 已设置接收目录 | PrepareUpload 文件数 0、1001、4294967295；再用 1000 | 前三者 `ErrUploadInvalid`，1000 成功 | 与预计一致 | Pass | TestPrepareUploadRejectsInvalidFileCount |
| FR-002 | P0 | 未设置接收目录 | 没有调用过 Set | PrepareUpload | `ErrReceiveDirectoryNotSet` | 与预计一致 | Pass | TestPrepareUploadRejectsWhenDirectoryNotSet |
| FR-003 | P0 | 磁盘空间不足，不额外预留 | 注入剩余 100 字节 | total_bytes 101；再用 100 | 101 返回 `ErrInsufficientSpace` 且信息含 101 与 100；100 成功 | 与预计一致 | Pass | TestPrepareUploadChecksFreeSpaceWithoutReserve |
| FR-004 | P1 | 磁盘空间查询失败 | 注入查询返回错误 | PrepareUpload | 返回包装后的原始错误 | 与预计一致 | Pass | TestPrepareUploadReportsFreeSpaceQueryFailure |
| FR-005 | P1 | 接收目录被删除后重新创建 | 已设置目录后删除该目录 | PrepareUpload | 成功，目录重新存在 | 与预计一致 | Pass | TestPrepareUploadRecreatesDeletedDirectory |
| FR-006 | P0 | transfer_id 是 32 位十六进制且不重复 | 已设置接收目录 | 连续两次 PrepareUpload | 均匹配 `^[0-9a-f]{32}$` 且互不相同 | 与预计一致 | Pass | TestPrepareUploadReturnsUniqueHexIdentifiers |
| FR-007 | P0 | 正常接收并核对内容 | 已预检 1 个 11 字节文件 | 分块发送 hello world | 保存路径在接收目录下，内容一致，目录里只有目标文件 | 与预计一致 | Pass | TestReceiveFileSavesContentAndLeavesNoPartFile |
| FR-008 | P1 | 空文件 | 已预检 1 个 0 字节文件 | 不发分块直接结束 | 保存成功，内容为空 | 与预计一致 | Pass | TestReceiveFileSavesEmptyFile |
| FR-009 | P0 | 重名文件依次加 (1)、(2) | 目录已有 a.txt，同一批次 2 个文件 | 连续接收两个 a.txt | 得到 `a (1).txt` 与 `a (2).txt`，原 a.txt 内容不变 | 与预计一致 | Pass | TestReceiveFileRenamesDuplicateFileBeforeExtension |
| FR-010 | P0 | 跨批次的重名 | 已设置接收目录 | 三个批次各接收一个 a.txt | 依次得到 `a.txt`、`a (1).txt`、`a (2).txt` | 与预计一致 | Pass | TestReceiveFileRenamesDuplicateAcrossTransfers |
| FR-011 | P1 | 名称后缀的位置 | - | a.txt、a.tar.gz、README、.bashrc、文件夹 photos、文件夹 v1.0 | `a (1).txt`、`a.tar (2).gz`、`README (1)`、`.bashrc (1)`、`photos (1)`、`v1.0 (3)` | 与预计一致 | Pass | TestAddNameSuffixHandlesExtensionsAndFolders |
| FR-012 | P0 | 文件夹重名时同一批次落在同一个新文件夹 | 目录已有 photos/old.jpg，批次 3 个文件 | 接收 photos/a.jpg、photos/2026/b.jpg、photos/c.jpg；之后新批次接收 photos/d.jpg | 前三个都在 `photos (1)/`（含子目录），旧文件不动；新批次在 `photos (2)/` | 与预计一致 | Pass | TestReceiveFileKeepsFolderFilesTogetherWhenFolderExists |
| FR-013 | P0 | 非法路径被拒且不占用额度 | 已预检 1 个文件 | `../x`、`/etc/passwd`、`C:\x`、`C:/x`、`a/../../x`、空串、含 NUL | 全部 `ErrUploadInvalid`，目录为空；随后合法文件仍可接收 | 与预计一致 | Pass | TestReceiveFileRejectsUnsafePathsWithoutConsumingQuota |
| FR-014 | P0 | 路径解析的合法与非法输入 | - | 单文件、子目录、反斜杠、`./`、连续斜杠、中文与空格、点开头文件；上级目录、网络共享路径、盘符、备用数据流等 | 合法输入拆成正确路径段，非法输入 `ErrUploadInvalid` | 与预计一致 | Pass | TestParseRelativePathAcceptsValidPaths、TestParseRelativePathRejectsInvalidPaths |
| FR-015 | P0 | 实收字节与 size_bytes 不符 | 已预检，目标在子目录 dir 下 | 实收少于声明、多于声明、声明非零实收为空 | `ErrUploadInvalid`，接收目录为空（无 .desklink-part、无目标文件、无空目录）；同一批次随后可正常接收 | 与预计一致 | Pass | TestReceiveFileRejectsSizeMismatchWithoutLeftovers |
| FR-016 | P0 | 累计字节超过声明总字节 | 声明 3 个文件共 10 字节 | 依次接收 6、5、4 字节 | 第二个 `ErrUploadInvalid` 且不留文件，第三个成功 | 与预计一致 | Pass | TestReceiveFileRejectsCumulativeBytesOverDeclaredTotal |
| FR-017 | P0 | 超过声明文件数 | 声明 1 个文件 | 接收两个文件 | 第二个 `ErrUploadInvalid`，只保留第一个 | 与预计一致 | Pass | TestReceiveFileRejectsMoreFilesThanDeclared |
| FR-018 | P0 | ctx 中途取消不留未完成文件 | 目标 folder/sub/big.bin | 第二个分块时取消 ctx | 返回 `context.Canceled`，接收目录为空 | 与预计一致 | Pass | TestReceiveFileDeletesIncompleteFileWhenContextCanceled |
| FR-019 | P0 | 读流出错不留未完成文件 | 目标 big.bin | 第三个分块返回错误 | 返回的错误可 `errors.Is` 到原错误，接收目录为空 | 与预计一致 | Pass | TestReceiveFileDeletesIncompleteFileWhenStreamFails |
| FR-020 | P1 | 取消只清理本文件 | 同批次已成功接收 folder/a.bin | 对 folder/sub/b.bin 取消 | 只保留 folder/a.bin，folder 下没有 sub 空目录 | 与预计一致 | Pass | TestReceiveFileKeepsEarlierFilesWhenLaterFileIsCanceled |
| FR-021 | P0 | transfer_id 不存在或会话不符 | 已预检属于 session-1 | 未知 id；用 other-session 带正确 id；之后用正确会话 | 前两者 `ErrTransferNotFound`，后者成功 | 与预计一致 | Pass | TestReceiveFileRejectsUnknownTransferAndWrongSession |
| FR-022 | P1 | 缺少文件信息与未设置目录 | - | info 为 nil；未设置目录时接收 | `ErrUploadInvalid`；`ErrReceiveDirectoryNotSet` | 与预计一致 | Pass | TestReceiveFileRejectsMissingFileInfoAndDirectory |
| FR-023 | P0 | 空闲 10 分钟过期并随活动刷新 | 假时钟，空闲时间 10 分钟 | 推进 9 分 59 秒接收；再推进 9 分 59 秒接收；再推进 10 分钟接收 | 前两次成功（活动刷新空闲时间），第三次 `ErrTransferNotFound` | 与预计一致 | Pass | TestTransferExpiresAfterIdleTimeout |
| FR-024 | P1 | 过期批次在下次预检时清除 | 一个批次已过期 | 推进 11 分钟后再次 PrepareUpload | 过期批次不再保存在接收器里 | 与预计一致 | Pass | TestExpiredTransfersAreRemovedOnNextPrepare |
| FR-025 | P0 | 换会话后旧 transfer 失效 | session-1 已有批次 | session-2 PrepareUpload 后，用 session-1 与 session-2 接收旧 id；用 session-2 接收新 id | 旧 id 在两个会话下都 `ErrTransferNotFound`，新 id 成功 | 与预计一致 | Pass | TestTransfersOfOldSessionAreDroppedWhenSessionChanges |
| FR-026 | P1 | 同一批次不允许并发上传 | 第一个文件阻塞在读取分块 | 并发接收第二个文件 | 第二个 `ErrUploadInvalid`；第一个结束后目录为空 | 与预计一致 | Pass | TestReceiveFileRejectsConcurrentUploadsOnSameTransfer |
| FR-027 | P0 | 写盘磁盘写满映射为 ErrInsufficientSpace | unix 平台 | ENOSPC 包装的 PathError；其他错误 | 前者同时满足 `ErrInsufficientSpace` 与 `ENOSPC`；其他错误原样返回 | 与预计一致 | Pass | TestConvertWriteErrorMapsDiskFullToInsufficientSpace |
| FR-028 | P1 | 磁盘剩余空间查询 | 存在的目录与不存在的目录 | getFreeBytes | 存在的目录返回正数，不存在的目录返回错误 | 与预计一致 | Pass | TestGetFreeBytesReportsSpaceOfExistingDirectory |
| FR-029 | P2 | Options 零值取默认 | - | NewReceiver(store, Options{}) | 空闲时间 10 分钟，时钟、空间查询与日志不为空 | 与预计一致 | Pass | TestNewReceiverUsesDefaults |
| FR-030 | P1 | 新文件属主与接收目录一致 | 临时目录 | 读取目录属主后应用到文件 | 无错误 | 与预计一致 | Pass | TestFileOwnerCanBeAppliedToNewFile |
| FR-031 | P0 | 保存路径不越出接收目录 | 已预检 | 接收 a/b/./c.txt | 保存路径以接收目录开头，只有 a/b/c.txt | 与预计一致 | Pass | TestReceiveFileSavedPathStaysInsideReceiveDirectory |
| FR-032 | P0 | 未设置时 Get 返回空串 | 记录文件不存在 | Get | 空串且无错误 | 与预计一致 | Pass | TestDirectoryStoreGetReturnsEmptyWhenNeverSet |
| FR-033 | P0 | Set 创建多级目录并持久化 | 数据目录与接收目录都不存在 | Set，再用新的 DirectoryStore 读取 | 目录已创建，读取结果等于设置值 | 与预计一致 | Pass | TestDirectoryStoreSetCreatesNestedDirectoryAndPersists |
| FR-034 | P0 | Set 拒绝相对路径与文件路径 | - | 相对路径；已存在的普通文件路径 | `ErrDirectoryNotAbsolute` 且未写入记录；返回错误 | 与预计一致 | Pass | TestDirectoryStoreSetRejectsRelativePath、TestDirectoryStoreSetRejectsPathThatIsFile |
| FR-035 | P0 | 记录原子替换不留临时文件 | 连续两次 Set | 数据目录列表 | 读取到第二次的值，数据目录里只有 receive-dir.json | 与预计一致 | Pass | TestDirectoryStoreSetReplacesRecordWithoutLeavingTemporaryFiles |
| FR-036 | P1 | 记录文件损坏 | 记录内容不是 JSON | Get | 返回错误，不当作未设置 | 与预计一致 | Pass | TestDirectoryStoreGetReportsCorruptedRecord |
| FR-037 | P1 | 只返回新建的目录并沿用父目录属主（零值策略，非特权） | 临时目录 | 创建 a/b 两次；检查 a 的属主 | 第一次返回 a 与 a/b，第二次为空；a 的属主等于父目录属主 | 与预计一致 | Pass | TestCreateDirectoriesReturnsOnlyNewDirectories、TestCreateDirectoriesKeepsOwnerOfExistingParent |
| FR-038 | P1 | 接收目录记录损坏时预检失败 | 记录文件内容不是 JSON | PrepareUpload | 返回错误且不是 `ErrReceiveDirectoryNotSet` | 与预计一致 | Pass | TestPrepareUploadReportsCorruptedDirectoryRecord |
| FR-039 | P2 | 重名检查遇到文件系统错误 | 接收目录内 blocker 是普通文件 | findUniqueName 探测 blocker/a.txt | 返回检查失败的错误，不当作 `ErrUploadInvalid` | 与预计一致 | Pass | TestFindUniqueNameReportsPathCheckFailure |
| FR-040（已作废，2026-12-11 Windows 改为写入权限校验，isPathWithin 与该测试已删除，见 regression/receive_directory_outside_profile_test_cases.md） | P0 | 路径包含判断（Windows 路径，大小写不敏感） | - | isPathWithin 用 C:\Users\bob 对比 Downloads 子目录（大小写不同）、自身、C:\Windows\System32、C:\Users\alice\x、C:\Users\bobby、上级 C:\Users、空父路径；以及大小写敏感时的 /home/bob | 子目录与自身为真，其余为假，bobby 不算在 bob 内 | 与预计一致 | Pass | TestIsPathWithinHandlesWindowsPaths |
| FR-041 | P1 | 非特权打开接收目录 | 临时目录、不存在的目录、普通文件 | openReceiveRoot 零值策略 | 临时目录成功；不存在的目录与文件返回错误 | 与预计一致 | Pass | TestOpenReceiveRootAcceptsDirectoryWithoutPrivilege、TestOpenReceiveRootReportsMissingDirectoryAndFile |
| FR-042 | P0 | 特权时 Set 拒绝 root 属主目录 | unix，策略 isPrivileged 为 true | Set("/usr")、Set("/") | 返回 `ErrDirectoryNotAllowed`，receive-dir.json 未创建 | 与预计一致 | Pass | TestDirectoryStoreSetRejectsRootOwnedDirectoryWhenPrivileged |
| FR-043 | P0 | 特权时 Set 拒绝指向 root 属主目录的符号链接 | unix，临时目录下 link 指向 /usr | Set(link) | 返回 `ErrDirectoryNotAllowed`，记录文件未创建 | 与预计一致 | Pass | TestDirectoryStoreSetRejectsSymlinkToRootOwnedDirectoryWhenPrivileged |
| FR-044 | P0 | 特权时不在 root 属主的祖先目录下新建目录 | unix，策略 isPrivileged 为 true | Set("/usr/desklink-policy-test/incoming") | 返回 `ErrDirectoryNotAllowed`，没有创建 /usr/desklink-policy-test | 与预计一致 | Pass | TestDirectoryStoreSetDoesNotCreateDirectoriesUnderRootOwnedAncestorWhenPrivileged |
| FR-045 | P1 | 特权时用户属主目录可用 | unix，非 root 账号 | Set(临时目录下新路径)；预检并接收 sub/a.txt | 成功，保存路径正确 | 与预计一致 | Pass | TestDirectoryStoreSetAcceptsUserOwnedDirectoryWhenPrivileged、TestReceiveFileKeepsWorkingWhenPrivilegedAndDirectoryIsUserOwned |
| FR-046 | P0 | 同批次后续文件遇到子目录被换成外部链接 | unix，批次 2 个文件 | 接收 sub/a.txt；把 sub 换成指向外部目录的符号链接；接收 sub/b.txt | 第二个返回错误，外部目录没有新文件也没有 .desklink-part | 与预计一致 | Pass | TestReceiveFileRejectsSymlinkedSubdirectory |
| FR-047 | P1 | 接收目录里预先存在的符号链接文件夹按重名处理 | unix，接收目录下 sub 是指向外部目录的链接 | 接收 sub/a.txt | 保存到 `sub (1)/a.txt`，外部目录为空 | 与预计一致 | Pass | TestReceiveFileRenamesPreexistingSymlinkedFolder |
| FR-048 | P0 | 记录的目录不允许写入时预检与接收失败 | unix，receive-dir.json 写入 /usr，策略 isPrivileged 为 true | PrepareUpload；用旧 transfer_id ReceiveFile | 都满足 `errors.Is(err, remoteapi.ErrReceiveDirectoryNotSet)`，/usr 下没有新文件 | 与预计一致 | Pass | TestReceiveFileRejectsStoredDirectoryNotAllowed |
| FR-049 | P0 | 刚建的子目录名被换成指向接收目录外文件的硬链接时不修改外部属主 | unix，root.Mkdir("sub") 后删除并建硬链接 | applyDirectoryOwner(root, "sub", owner) | 返回错误，外部文件不受影响 | 与预计一致 | Pass | TestApplyDirectoryOwnerRejectsHardlinkedFileReplacingDirectory |
