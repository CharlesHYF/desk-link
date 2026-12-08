# 文件接收器模块（filerecv）
> 模块职责：被控端 desk-link 服务接收控制端上传的文件：保存接收目录，按批次预检文件数量与磁盘空间，重名自动改名，写盘失败或取消时不留下半个文件
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/host-service
> 关联表：无
> 关联服务：tailnet 接口的 FileService 处理器（apps/host-service/internal/remoteapi/file_service.go）调用本模块，限额常量来自 packages/core/transferlimit，接口见 docs/modules/proto/remote-api.md
> 需求来源：docs/prd.md 3.8 文件传输、第 4 章安全底线，docs/decisions.md 决定 28、29、32、35、36、37

## 当前状态
已实现控制端到被控端的上传：`DirectoryStore` 保存接收目录，`Receiver` 实现 `remoteapi.FileReceiver`。`daemon` 已接线（见文末"daemon 接线"），`remoteapi.Dependencies.Files` 为 nil 时 FileService 仍返回 `Unimplemented`。被控端发往控制端的 `Download` 本次不做（决定 33）。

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
```

## DirectoryStore
### 功能描述
把接收目录保存在服务数据目录下的 `receive-dir.json`（`filerecv.DirectoryFileName`），内容 `{"receive_directory": "<绝对路径>"}`，文件权限 0600。桌面端启动时经本地接口登记目录，服务重启后沿用记录。

### 接口信息
| 方法 | 入参 | 返回 | 说明 |
| --- | --- | --- | --- |
| `NewDirectoryStore(path)` | 记录文件路径 | `*DirectoryStore` | 文件在第一次 `Set` 时才创建 |
| `Get()` | 无 | 目录与错误 | 从未设置返回空串且无错误；记录文件无法读取或内容损坏返回错误，不静默当作未设置 |
| `Set(path)` | 接收目录 | 错误 | 要求绝对路径，否则返回 `ErrDirectoryNotAbsolute` |

### 业务流程
1. `Set` 要求绝对路径并清理为规范形式。
2. 目录不存在时逐级创建缺失的目录（权限 0755）；unix 上每个新目录的属主改为最近一个已存在父目录的属主。路径已存在但不是目录时返回错误。
3. 把记录写入数据目录下的临时文件，再重命名为 `receive-dir.json`，崩溃时不会留下半个记录。

## 预检 PrepareUpload
### 功能描述
控制端发送一批文件前调用，被控端检查文件数量、接收目录与磁盘剩余空间，通过后返回 `transfer_id`。

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| sessionID | string | 是 | 由调用方保证与令牌对应的会话一致 | 批次绑定到该会话 |
| fileCount | uint32 | 是 | 1 到 1000（`transferlimit.MaxFilesPerTransfer`） | 为 0 或超过上限返回 `ErrUploadInvalid` |
| totalBytes | uint64 | 是 | 不大于接收目录所在磁盘的剩余空间 | 不额外预留（决定 35） |

### 返回
16 字节随机数的十六进制串（32 个字符），作为 `transfer_id`。接收器记录会话编号、声明的文件数与字节数、已收文件数与字节数、文件夹改名映射与最近活动时间。

### 业务流程
```ascii
PrepareUpload
  |
  +-- fileCount 为 0 或大于 1000 ---------------> ErrUploadInvalid
  +-- 接收目录未设置 ---------------------------> ErrReceiveDirectoryNotSet
  +-- 接收目录被删除 --> 重新创建
  +-- 剩余空间 < totalBytes --------------------> ErrInsufficientSpace，信息含需要与可用字节
  +-- 生成 transfer_id，会话与当前不同时先丢弃旧会话的全部批次，再登记新批次
```

### 异常与错误码
| 错误 | 触发条件 | Connect 错误码 |
| --- | --- | --- |
| `ErrUploadInvalid` | 文件数为 0 或超过 1000 | `InvalidArgument` |
| `ErrReceiveDirectoryNotSet` | 没有设置过接收目录 | `FailedPrecondition` |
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
3. 同一批次同一时刻只接收一个文件，并发的第二个调用返回 `ErrUploadInvalid`（决定 38 约定控制端顺序上传）。
4. 失败的文件不计入已收数量与字节，批次保持有效，控制端可以继续发送其余文件。

### 路径校验
`parseRelativePath` 把反斜杠先转换为 `/`，再按 `/` 分段，空段与 `.` 段去掉。出现以下情况返回 `ErrUploadInvalid`：路径为空或去掉后没有路径段、以 `/` 开头（含网络共享路径）、含 NUL 字符、任一路径段是 `..`、任一路径段含冒号（盘符与备用数据流）。

### 重名规则
1. 每个批次第一次遇到某个顶层名称时解析一次不重名的名称，目标名或它的 `.desklink-part` 已存在即视为重名，依次尝试 " (1)"、" (2)"。
2. 单个文件在扩展名前加后缀：`a.txt` 变为 `a (1).txt`；没有扩展名或以点开头的文件名加在末尾（`README (1)`、`.bashrc (1)`）。
3. 文件夹后缀加在名称末尾：`photos` 变为 `photos (1)`，同一批次内该文件夹下的所有文件都落在改名后的文件夹里，子目录按需创建。
4. 顶层单个文件每次接收都重新解析，所以同一批次里两次上传 `a.txt` 得到 `a (1).txt` 与 `a (2).txt`，不会互相覆盖。

### 写盘与清理
```ascii
ReceiveFile
  |
  +-- 校验路径、读取接收目录、登记批次占用 ---> 失败直接返回，不创建任何文件
  +-- 创建缺失的子目录（记录新建目录）
  +-- 创建 <目标名>.desklink-part
  +-- 循环读取分块 --- ctx 已取消 / 读流出错 / 超过 size_bytes / 写盘失败 --+
  +-- 读到 io.EOF，核对实收字节 == size_bytes                             |
  +-- 重命名为目标名，返回保存路径                                         |
                                                                           v
                                   删除 .desklink-part，倒序删除本次新建的空目录
```

- ctx 取消、读流出错、校验失败、写盘失败都走清理分支，接收目录里不留 `.desklink-part`，也不留本次新建的空目录；同一批次已成功的文件保留。
- 写盘失败的错误是 `ENOSPC` 或配额用尽（unix），或 `ERROR_DISK_FULL`（Windows）时映射为 `ErrInsufficientSpace`，同时保留原始错误供 `errors.Is` 判断。
- unix 上新建的文件与目录属主改为接收目录属主（服务以 root 运行，文件要归用户所有）；文件系统不支持属主或当前账号无权修改时保持原属主，不视为失败。Windows 依赖接收目录继承的 ACL。
- 阻塞在读取下一个分块时的取消由 Connect 流的 ctx 保证，接收器在每个分块之间检查 ctx。

### 返回
保存的绝对路径，重名时带 " (n)" 后缀。

### 异常与错误码
| 错误 | 触发条件 | Connect 错误码 |
| --- | --- | --- |
| `ErrTransferNotFound` | `transfer_id` 不存在、已过期或不属于该会话 | `NotFound` |
| `ErrUploadInvalid` | 路径非法、数量或累计字节超出声明、实收与 `size_bytes` 不符、同批次并发上传 | `InvalidArgument` |
| `ErrReceiveDirectoryNotSet` | 接收目录记录为空 | `FailedPrecondition` |
| `ErrInsufficientSpace` | 写盘时磁盘空间用尽 | `ResourceExhausted` |
| 其他错误 | 创建目录、写文件、重命名失败 | `Internal` |

## 注入与测试
`NewReceiver(source, Options)` 的 `Options` 可注入时钟 `Now`、空闲时间 `IdleTimeout`、磁盘空间查询 `GetFreeBytes` 与日志 `Logger`，零值取默认。测试代码在 `apps/host-service/internal/filerecv/*_test.go`，用例清单见 `test_cases/host-service/unit/file_receive_test_cases.md`。压测由 daemon 接线任务统一提供，见 `test_cases/stress/`。

## daemon 接线
`daemon` 已接线：`startAPIServers` 在 `Options.ConnectionStatePath` 非空时（接收目录记录文件 `receive-dir.json` 与它同目录）创建 `DirectoryStore` 与 `Receiver` 并填入 `remoteapi.Dependencies.Files`，本地接口的 `GetReceiveDirectory` 与 `SetReceiveDirectory` 读写同一个 `DirectoryStore`，控制端文件转发见 `clipboard-sync.md`。上文"当前状态"中"daemon 尚未接线"的说法以本节为准。文件上传压测见 `test_cases/stress/file_upload.js`。
