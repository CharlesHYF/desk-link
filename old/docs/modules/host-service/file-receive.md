# 文件接收器模块（filerecv）
> 模块职责：被控端 desk-link 服务接收控制端上传的文件：保存接收目录，按批次预检文件数量与磁盘空间，重名自动改名，写盘失败或取消时不留下半个文件
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：tailnet 接口的 FileService 处理器（apps/host-service/internal/remoteapi/file_service.go）调用本模块，限额常量来自 packages/core/transferlimit，接口见 docs/modules/proto/remote-api.md
> 需求来源：docs/prd.md 3.8 文件传输、第 4 章安全底线，docs/decisions.md 决定 35、36、39、42、43、44

## 当前状态
已实现控制端到被控端的上传：`DirectoryStore` 保存接收目录，`Receiver` 实现 `remoteapi.FileReceiver`。`daemon` 已接线（见文末"daemon 接线"），`remoteapi.Dependencies.Files` 为 nil 时 FileService 仍返回 `Unimplemented`。被控端发往控制端的 `Download` 本次不做（决定 40）。

## 总览
```ascii
控制端                      remoteapi.fileService                 filerecv
  |  PrepareUpload              |                                    |
  |---------------------------->|  PrepareUpload(session, n, bytes)  |
  |                             |----------------------------------->| 校验数量、目录、磁盘空间
  |<----------------------------|<-----------------------------------| 返回 transfer_id
  |  Upload(file_info + 分块)   |                                    |
  |---------------------------->|  ReceiveFile(session, info, next)  |
  |                             |----------------------------------->| 写 .desklink-part 再 rename
  |<----------------------------|<-----------------------------------| 返回 saved_path
```

### 处理流程
```ascii
+------------------------------------------+                                                +---------------------------+
| PrepareUpload 预检                       | 不通过                                         | ErrUploadInvalid          |
| 文件数 1 到 1000                         |----------------------------------------------->| ErrReceiveDirectoryNotSet |
| 接收目录已设置，被删除时重建             |                                                | ErrInsufficientSpace      |
| 剩余空间 >= total_bytes                  |                                                +---------------------------+
+------------------------------------------+
                      | 通过
                      v
+------------------------------------------+
| 返回 transfer_id                         |
| 批次绑定会话，空闲 10 分钟失效           |
+------------------------------------------+
                      | 控制端顺序上传每个文件
                      v
+------------------------------------------+                                                +---------------------+
| Upload 开始                              | 不通过                                         | ErrTransferNotFound |
| 校验 transfer_id、路径与数量             |----------------------------------------------->| ErrUploadInvalid    |
| 确定不重名的保存位置                     |                                                +---------------------+
+------------------------------------------+
                      | 通过
                      v
+------------------------------------------+ 取消、读流出错、超出 size_bytes、写盘失败      +--------------------------+
| 写 <目标名>.desklink-part                |----------------------------------------------->| 删除 .desklink-part      |
| 循环读取分块并累计字节                   |                                                | 倒序删除本次新建的空目录 |
+------------------------------------------+                                                | 同批已成功的文件保留     |
                      | 写入完成                                                            +--------------------------+
                      v
+------------------------------------------+ 不符 ErrUploadInvalid                          +------------------+
| 读到 io.EOF，核对 实收字节 == size_bytes |----------------------------------------------->| 同上，走清理分支 |
+------------------------------------------+                                                +------------------+
                      | 相符
                      v
+------------------------------------------+
| rename 为目标名                          |
| 返回 saved_path                          |
+------------------------------------------+
```

### 目录结构
```text
apps/host-service/internal/filerecv/
  store.go             接收目录记录 DirectoryStore，目录创建与原子写文件
  receiver.go          Receiver：预检、批次状态、重名改名、写盘与清理
  path.go              上传相对路径校验与拆分
  space_unix.go        unix 磁盘剩余空间与磁盘写满错误识别
  space_windows.go     Windows 磁盘剩余空间与磁盘写满错误识别
  owner_unix.go        unix 读取目录属主并修改新文件与新目录的属主
  owner_windows.go     Windows 不修改属主，依赖继承的 ACL
  policy.go            ErrDirectoryNotAllowed、校验策略 directoryPolicy（导出别名 DirectoryPolicy 与测试用 NewUnprivilegedPolicy）、路径包含判断与按目录句柄打开接收目录
  policy_unix.go       unix 特权判定（euid 为 0）与目录属主不是 root 的校验
  policy_windows.go    Windows 特权判定（LocalSystem）与控制台用户对真实路径的写入权限校验
```

## DirectoryStore
### 功能描述
把接收目录保存在服务数据目录下的 `receive-dir.json`（`filerecv.DirectoryFileName`），内容 `{"receive_directory": "<绝对路径>"}`，文件权限 0600。桌面端启动时经本地接口登记目录，服务重启后沿用记录。

### 接口信息
| 方法 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| `NewDirectoryStore(path)` | 记录文件路径 | `*DirectoryStore` | 文件在第一次 `Set` 时才创建 |
| `NewDirectoryStoreWithPolicy(path, policy)` | 记录文件路径与校验策略 | `*DirectoryStore` | 只供测试注入非特权策略，生产路径用 `NewDirectoryStore` 按进程身份取默认策略；`Options.Policy` 同理 |
| `Get()` | 无 | 目录与错误 | 从未设置返回空串且无错误；记录文件无法读取或内容损坏返回错误，不静默当作未设置 |
| `Set(path)` | 接收目录 | 错误 | 要求绝对路径，否则返回 `ErrDirectoryNotAbsolute`；服务以特权身份运行且目录不允许写入时返回包装 `ErrDirectoryNotAllowed` 的错误，且不写记录文件 |

### 业务流程
1. `Set` 要求绝对路径并清理为规范形式。
2. 目录不存在时先按"安全边界"校验最近一个已存在的祖先目录，再经该祖先的目录句柄逐级创建缺失的目录（权限 0755）；unix 上每个新目录的属主改为该祖先的属主。路径已存在但不是目录时返回错误。
3. 用目录句柄校验最终的接收目录，不允许时返回 `ErrDirectoryNotAllowed`，不写记录。
4. 把记录写入数据目录下的临时文件，再重命名为 `receive-dir.json`，崩溃时不会留下半个记录。

## 预检 PrepareUpload
### 功能描述
控制端发送一批文件前调用，被控端检查文件数量、接收目录与磁盘剩余空间，通过后返回 `transfer_id`。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| sessionID | string | 是 | 由调用方保证与令牌对应的会话一致 | 批次绑定到该会话 |
| fileCount | uint32 | 是 | 1 到 1000（`transferlimit.MaxFilesPerTransfer`） | 为 0 或超过上限返回 `ErrUploadInvalid` |
| totalBytes | uint64 | 是 | 不大于接收目录所在磁盘的剩余空间 | 不额外预留（决定 42） |

### 返回
16 字节随机数的十六进制串（32 个字符），作为 `transfer_id`。接收器记录会话编号、声明的文件数与字节数、已收文件数与字节数、文件夹改名映射与最近活动时间。

### 业务流程
```ascii
PrepareUpload
  |
  +-- fileCount 为 0 或大于 1000 ---------------> ErrUploadInvalid
  +-- 接收目录未设置 ---------------------------> ErrReceiveDirectoryNotSet
  +-- 接收目录被删除 --> 重新创建
  +-- 接收目录不允许由服务写入 -----------------> ErrReceiveDirectoryNotSet，文案说明接收目录不可用
  +-- 剩余空间 < totalBytes --------------------> ErrInsufficientSpace，信息含需要与可用字节
  +-- 生成 transfer_id，会话与当前不同时先丢弃旧会话的全部批次，再登记新批次
```

### 异常与错误码
| 错误 | 触发条件 | Connect 错误码 |
| --- | --- | --- |
| `ErrUploadInvalid` | 文件数为 0 或超过 1000 | `InvalidArgument` |
| `ErrReceiveDirectoryNotSet` | 没有设置过接收目录，或记录的目录不允许由服务写入（旧版本写入的非法目录、目录事后被替换） | `FailedPrecondition` |
| `ErrInsufficientSpace` | 剩余空间小于 `totalBytes` | `ResourceExhausted` |
| 其他错误 | 读取记录、创建目录或查询磁盘失败 | `Internal` |

## 接收 ReceiveFile
### 功能描述
接收一个文件：校验批次与路径，确定不重名的保存位置，先写 `<目标名>.desklink-part`，收完并核对字节数后重命名为目标名，返回保存的绝对路径。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| sessionID | string | 是 | 必须与批次绑定的会话一致 | 不一致按不存在处理 |
| info.transfer_id | string | 是 | 存在、未过期、属于该会话 | 否则 `ErrTransferNotFound` |
| info.relative_path | string | 是 | 见"路径校验" | 文件夹内的文件保留子目录 |
| info.size_bytes | uint64 | 是 | 等于实收字节数 | 不符返回 `ErrUploadInvalid` |
| nextChunk | func | 是 | 读到流结束返回 `io.EOF` | 返回的其他错误会原样包装后向上返回 |

### 业务规则
1. 批次存在性与有效期：`transfer_id` 不存在、不属于该会话或空闲满 10 分钟（`DefaultIdleTimeout`）返回 `ErrTransferNotFound`；每次预检与每个文件接收开始、结束都会刷新空闲时间；过期批次在查找时或下一次预检时删除。
2. 数量与字节：已收文件数达到声明数量、本文件的 `size_bytes` 加上已收字节超过声明总字节，开始接收前就返回 `ErrUploadInvalid`；写入过程中累计字节超过 `size_bytes` 立即停止，收完后实收字节与 `size_bytes` 不符同样返回 `ErrUploadInvalid`。
3. 同一批次同一时刻只接收一个文件，并发的第二个调用返回 `ErrUploadInvalid`（决定 45 约定控制端顺序上传）。
4. 失败的文件不计入已收数量与字节，批次保持有效，控制端可以继续发送其余文件。

### 路径校验
`parseRelativePath` 把反斜杠先转换为 `/`，再按 `/` 分段，空段与 `.` 段去掉。出现以下情况返回 `ErrUploadInvalid`：路径为空或去掉后没有路径段、以 `/` 开头（含网络共享路径）、含 NUL 字符、任一路径段是 `..`、任一路径段含冒号（盘符与备用数据流）。

### 重名规则
1. 每个批次第一次遇到某个顶层名称时解析一次不重名的名称，目标名或它的 `.desklink-part` 已存在即视为重名，依次尝试 " (1)"、" (2)"。
2. 单个文件在扩展名前加后缀：`a.txt` 变为 `a (1).txt`；没有扩展名或以点开头的文件名加在末尾（`README (1)`、`.bashrc (1)`）。
3. 文件夹后缀加在名称末尾：`photos` 变为 `photos (1)`，同一批次内该文件夹下的所有文件都落在改名后的文件夹里，子目录按需创建。
4. 顶层单个文件每次接收都重新解析，所以同一批次里两次上传 `a.txt` 得到 `a (1).txt` 与 `a (2).txt`，不会互相覆盖。
5. 同一路径的文件在批次内重复到达（例如两个同名文件夹 `docs/readme.txt` 复用同一个顶层目录），或目标叶子文件在接收前已存在于该文件夹内时，叶子文件按文件规则在同一父目录内加后缀（`readme (1).txt`），不覆盖已有文件。
6. 叶子文件的重名检查与重命名在同一把锁内完成，写文件内容不在锁内；依次尝试 " (1)"、" (2)" 至 10000 次仍重名时返回 `ErrUploadInvalid`，并删除临时文件与本次新建的空目录。

### 写盘与清理
```ascii
ReceiveFile
  |
  +-- 校验路径、打开并校验接收目录、登记批次占用 ---> 失败直接返回，不创建任何文件
  +-- 经接收目录的 os.Root 逐级 Mkdir 缺失的子目录（记录新建目录）
  +-- 经 os.Root 创建 <目标名>.desklink-part（O_EXCL）
  +-- 循环读取分块 --- ctx 已取消 / 读流出错 / 超过 size_bytes / 写盘失败 --+
  +-- 读到 io.EOF，核对实收字节 == size_bytes                             |
  +-- 经 os.Root 重命名为目标名，返回保存路径                                         |
                                                                           v
                                   删除 .desklink-part，倒序删除本次新建的空目录
```

- ctx 取消、读流出错、校验失败、写盘失败都走清理分支，接收目录里不留 `.desklink-part`，也不留本次新建的空目录；同一批次已成功的文件保留。
- 写盘失败的错误是 `ENOSPC` 或配额用尽（unix），或 `ERROR_DISK_FULL`（Windows）时映射为 `ErrInsufficientSpace`，同时保留原始错误供 `errors.Is` 判断。
- unix 上新建的文件（已打开文件的 fchown）与目录（以 `O_DIRECTORY|O_NOFOLLOW` 打开后 fchown）属主改为接收目录属主（服务以 root 运行，文件要归用户所有）；文件系统不支持属主或当前账号无权修改时保持原属主，不视为失败。Windows 不修改属主，新文件沿用接收目录继承的 ACL，安全性由"安全边界"的位置校验保证，不再单靠继承的 ACL。
- 阻塞在读取下一个分块时的取消由 Connect 流的 ctx 保证，接收器在每个分块之间检查 ctx。

### 返回
保存的绝对路径，重名时带 " (n)" 后缀。

### 异常与错误码
| 错误 | 触发条件 | Connect 错误码 |
| --- | --- | --- |
| `ErrTransferNotFound` | `transfer_id` 不存在、已过期或不属于该会话 | `NotFound` |
| `ErrUploadInvalid` | 路径非法、数量或累计字节超出声明、实收与 `size_bytes` 不符、同批次并发上传 | `InvalidArgument` |
| `ErrReceiveDirectoryNotSet` | 接收目录记录为空，或记录的目录不允许由服务写入 | `FailedPrecondition` |
| `ErrInsufficientSpace` | 写盘时磁盘空间用尽 | `ResourceExhausted` |
| 其他错误 | 创建目录、写文件、重命名失败，以及子目录被换成指向接收目录之外的链接 | `Internal` |

## 安全边界
接收目录由普通用户进程经本地接口登记，却由以 root 或 LocalSystem 运行的服务写入，所以服务必须自己确认目录可写且写入不会逃出该目录。

| 威胁 | 做法 |
| --- | --- |
| Windows 标准用户读到 `local-api.json` 令牌，把接收目录设为 `C:\Windows\System32` 等目录，由 SYSTEM 写入 | 特权（LocalSystem）运行时，当前控制台会话用户必须对真实路径有新建文件与新建子目录的权限，否则返回 `ErrDirectoryNotAllowed` |
| macOS 上用户把接收目录内的子目录换成指向任意位置的符号链接，root 随后跟随链接写文件 | 接收目录内的所有写操作经 `os.Root`（`Mkdir`、`OpenFile`、`Rename`、`Remove`、`Lstat`），指向接收目录之外的链接被拒绝 |
| 校验通过后目录被替换 | 校验的是已打开的目录句柄，不是路径字符串；每次 `PrepareUpload` 与 `ReceiveFile` 都重新打开并校验 |

1. 特权判定：unix 为 `os.Geteuid() == 0`；Windows 为进程令牌用户是 LocalSystem（读取失败按特权处理）。非特权运行（开发、CI、测试）时写入受操作系统按当前账号限制，跳过属主与位置校验，`os.Root` 写入仍然生效。
2. unix 校验：特权时对 `os.OpenRoot(接收目录)` 的 `root.Stat(".")` 要求属主 uid 不为 0。`Set` 在创建缺失目录前对最近一个已存在的祖先目录做同样校验，不在 root 属主的目录下替用户新建目录。
3. Windows 校验：特权时用 `CreateFile(FILE_FLAG_BACKUP_SEMANTICS)` 与 `GetFinalPathNameByHandle` 取得解析联接与符号链接后的真实路径，用 `os.SameFile` 确认它与 `root.Stat(".")` 是同一目录，再取控制台会话用户的令牌（`WTSGetActiveConsoleSessionId`、`WTSQueryUserToken`），复制为模拟令牌后对真实路径的安全描述符调用 `AccessCheck`，要求同时具有 `FILE_ADD_FILE` 与 `FILE_ADD_SUBDIRECTORY`（`hasDirectoryWriteAccess`）。取不到控制台用户或权限不足时返回 `ErrDirectoryNotAllowed`。这样其他磁盘上用户可写的目录可以使用，`%SystemRoot%`、`%ProgramFiles%` 与其他用户的配置目录因用户没有写入权限被拒绝，依据见 `docs/decisions.md` 第 63 条。
4. 属主修改不用 `root.Chown`（unix 上有竞争）：文件用已打开文件的 `file.Chown`；目录先经 `root.OpenFile(O_RDONLY|O_DIRECTORY|O_NOFOLLOW)` 打开再 `file.Chown`，不用 `root.Lchown`，因为刚建的目录名可能在 `Mkdir` 与修改属主之间被换成指向外部 root 属主文件的硬链接（`os.Root` 不拦截硬链接），`O_DIRECTORY` 会让这种名称打开失败。
5. 子目录逐级 `root.Mkdir`，已存在时用 `root.Stat` 确认它在接收目录内解析为目录；批次内文件夹名只解析一次，同批次后续文件会复用该名称，所以目录被换成外部链接后写入会被 `os.Root` 拒绝，不会写出接收目录。

已知限制：本地接口的鉴权方式与安装器的 `local-api.json` 访问控制不在本模块范围；Windows 位置校验依赖控制台会话，没有用户登录控制台时所有目录都不允许，上传返回 `FailedPrecondition`。

## 注入与测试
`NewReceiver(source, Options)` 的 `Options` 可注入时钟 `Now`、空闲时间 `IdleTimeout`、磁盘空间查询 `GetFreeBytes` 与日志 `Logger`，零值取默认。测试代码在 `apps/host-service/internal/filerecv/*_test.go`，用例清单见 `test_cases/host-service/unit/file_receive_test_cases.md`。压测由 daemon 接线任务统一提供，见 `test_cases/stress/`。

## daemon 接线
`daemon` 已接线：`startAPIServers` 在 `Options.ConnectionStatePath` 非空时（接收目录记录文件 `receive-dir.json` 与它同目录）创建 `DirectoryStore` 与 `Receiver` 并填入 `remoteapi.Dependencies.Files`，本地接口的 `GetReceiveDirectory` 与 `SetReceiveDirectory` 读写同一个 `DirectoryStore`，控制端文件转发见 `clipboard-sync.md`。上文"当前状态"中"daemon 尚未接线"的说法以本节为准。文件上传压测见 `test_cases/stress/file_upload.js`。
