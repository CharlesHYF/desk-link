# 同批次同名顶层文件夹互相覆盖回归用例
> 创建日期：2026-12-08
> 修改日期：2026-12-08

## 问题
同一批次选择 `/a/docs` 与 `/b/docs` 两个文件夹发送时，两边文件的相对路径都是 `docs/readme.txt`，接收端两次都返回成功，磁盘上只剩后一个文件，违反 docs/prd.md 的"重名时自动加(1)后缀"。

## 根因
1. 发送端 `scanFolder` 用 `filepath.Base(root)` 作为顶层名，同名文件夹的相对路径无法区分。
2. 接收端 `resolveTopName` 按顶层名缓存文件夹，第二个 `docs` 复用第一个目录，`writeFile` 随后用 `root.Rename` 直接覆盖已存在的目标文件。

## 修复
发送端 `Scan` 为同一批次内重名（忽略大小写）的顶层文件夹加 " (n)" 后缀；接收端在锁内检查叶子文件名并重命名，已存在时按文件规则加后缀，不覆盖，超过上限返回 `ErrUploadInvalid`。

## 用例

| 编号 | 复现步骤 | 修复前 | 修复后 | 测试 |
| --- | --- | --- | --- | --- |
| RG-FOLDER-001 | 同一批次 PrepareUpload 后两次 ReceiveFile，相对路径都是 docs/readme.txt，内容 AAAA 与 BBBB | 两次都成功，docs 下只有一个 readme.txt，内容为 BBBB | 两次都成功，保存路径不同，docs 下有 readme.txt（AAAA）与 readme (1).txt（BBBB） | TestReceiveFileKeepsBothFilesWhenSamePathArrivesTwiceInBatch |
| RG-FOLDER-002 | 批次内已解析 docs 文件夹后，在 docs 下预先创建 readme.txt，再接收 docs/readme.txt | 原文件被覆盖 | 新文件保存为 readme (1).txt，原文件内容不变 | TestReceiveFileRenamesWhenLeafExistsInResolvedFolder |
| RG-FOLDER-003 | readme.txt 与 readme (1).txt 已存在且重名尝试上限为 2，再接收 docs/readme.txt | 原文件被覆盖 | 返回 ErrUploadInvalid，不留临时文件，已有文件不变 | TestReceiveFileRejectsLeafWhenRenameAttemptsExhausted |
| RG-FOLDER-004 | 发送端 Scan([/a/docs, /b/docs, /c/docs]) | 相对路径都以 docs/ 开头 | 顶层名依次为 docs、docs (1)、docs (2)，AbsolutePath、Name、SizeBytes 与顺序不变 | TestScanSuffixesDuplicateTopLevelFolderNames |
| RG-FOLDER-005 | Scan([/a/docs, /b/Docs]) 大小写不同 | 顶层名为 docs 与 Docs，大小写不敏感文件系统上合并 | 第二个为 Docs (1) | TestScanSuffixesTopLevelFolderNamesIgnoringCase |
| RG-FOLDER-006 | Scan 同时含 docs、docs、docs (1) 文件夹与 docs (2) 文件 | 无后缀处理 | 后缀不与本批次已用顶层名冲突，得到 docs、docs (1)、docs (1) (1)，顶层文件名不变 | TestScanSuffixAvoidsTopLevelNamesAlreadyUsedInBatch |
| RG-FOLDER-007 | Scan 先选顶层文件 docs，再选文件夹 docs | 文件与文件夹顶层名相同 | 文件夹改为 docs (1) | TestScanSuffixesFolderNameThatMatchesEarlierTopLevelFile |
