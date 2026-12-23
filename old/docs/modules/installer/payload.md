# 离线组件包（payload）与组装工具（desklink-bundle）
> 模块职责：定义安装器内嵌的离线组件包格式，提供打开、完整性校验、许可文本读取与逐文件校验解压；并提供组装该组件包的命令行工具
> 负责人：Claude Sonnet 5.5
> 所属应用：apps/installer（internal/payload、cmd/desklink-bundle）
> 关联表：无
> 关联服务：安装流程在复制文件步骤调用 Extract，欢迎与许可页调用 LicenseText，磁盘空间检查调用 RequiredBytes
> 需求来源：docs/prd.md 3.1 Windows 安装第 3 条（Sunshine 分支与 Moonlight 全部离线打包，安装过程不联网下载任何组件）

## 总览
```ascii
+-----------------+  写出  +-------------------+  内嵌  +----------------+
| desklink-bundle | -----> | bundle/           | -----> | 安装器 exe     |
| (组装工具)      |        | manifest.json     |        | payload.Open   |
+-----------------+        | payload.zip       |        +----------------+
                           +-------------------+                |
                                                                | Extract
                                                                v
                                                    +-------------------+
                                                    | 安装目录          |
                                                    | (逐文件校验)      |
                                                    +-------------------+
```

- 包格式：`manifest.json` 加 `payload.zip`（deflate），两者在同一目录。
- 仓库只提交 `bundle/.gitkeep`，`.gitignore` 忽略 `bundle/` 下其余文件；没有组装过组件包时 `Embedded()` 返回 `ErrBundleMissing`。
- 安装过程完全离线，Extract 只读内嵌的 zip，不访问网络。

## 清单格式
```json
{
  "productVersion": "1.0.0",
  "components": [
    {"id": "sunshine", "name": "Sunshine", "version": "2025.1", "license": "GPL-3.0", "licenseFile": "licenses/sunshine.txt"}
  ],
  "files": [
    {"path": "sunshine/sunshine.exe", "size": 123, "sha256": "<64 位小写十六进制>", "component": "sunshine"}
  ]
}
```

| 约束 | 说明 |
| --- | --- |
| 组件 ID | 必需四个：`desklink`、`desk-link`、`sunshine`、`moonlight` |
| 必需文件 | `desklink.exe`、`desk-link.exe`、`desklink.ico`、`sunshine/tools/sunshinesvc.exe`、`sunshine/sunshine.exe`、`moonlight/Moonlight.exe`、`licenses/LICENSE` |
| 路径 | 斜杠分隔的相对路径；不含 `..`、`.`、空段、反斜杠、盘符与前导斜杠；不区分大小写后不得重复 |
| 许可文件 | 组件的 `licenseFile` 非空时必须在 `files` 里；`desklink` 与 `desk-link` 共用 `licenses/LICENSE` |
| exe 图标 | `desklink.ico` 只用于快捷方式与卸载项；`desklink.exe` 与 `desklink-setup.exe` 自身的图标来自编译时链接的 `rsrc_windows_<架构>.syso`，生成方法见 `tools/brand/README.md`（2026-12-10 起） |

## 打开组件包
### 功能描述
`Open(fsys)` 读取 `fsys` 根目录下的 `manifest.json` 与 `payload.zip`，依次校验清单格式、必需组件与文件、压缩包条目路径安全以及清单里的每个文件都在压缩包内。`Embedded()` 对内嵌的 `bundle` 目录调用 `Open`。

### 接口信息
| 项 | 值 |
| --- | --- |
| 包 | `github.com/CharlesHYF/desk-link/apps/installer/internal/payload` |
| 函数 | `func Open(fsys fs.FS) (*Bundle, error)`、`func Embedded() (*Bundle, error)` |
| 释放 | `func (*Bundle) Close() error`，释放 `payload.zip` 的文件句柄 |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| fsys | fs.FS | 是 | 根目录含 `manifest.json` 与 `payload.zip` | 内嵌文件系统、`os.DirFS` 或测试用 `fstest.MapFS` |

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrBundleMissing` | 缺 `manifest.json` 或 `payload.zip` | 提示安装包损坏，终止安装 |
| `ErrManifestInvalid` | JSON 错误、版本为空、路径含 `..` 或为绝对路径、路径重复、摘要格式错误、大小为负、引用不存在的组件、组件 ID 重复 | 同上 |
| `ErrBundleIncomplete` | 缺必需组件或文件、缺组件许可文件、压缩包缺清单里的文件，错误信息列出全部缺项 | 同上 |
| `ErrPayloadInvalid` | `payload.zip` 不是合法 zip | 同上 |
| `ErrUnsafePath` | 压缩包里有逃出目标目录的条目名 | 同上 |

## 读取与统计
| 方法 | 说明 |
| --- | --- |
| `Manifest()` | 返回清单副本，修改副本不影响 Bundle |
| `RequiredBytes()` | 全部文件大小合计，用于磁盘空间检查 |
| `ProductLicenseText()` | 读取 `licenses/LICENSE` 全文 |
| `LicenseText(componentID)` | 读取组件许可文本；组件不存在返回 `ErrComponentNotFound`，组件没有登记许可文件返回 `ErrLicenseMissing` |

许可文本读取时核对大小与 SHA-256，不符返回 `ErrChecksumMismatch`；单个许可文件上限 4 MiB。

## 解压
### 功能描述
`Extract(ctx, destDir, onProgress)` 按清单顺序逐文件解压：先写到目标目录内的临时文件，核对大小与 SHA-256 通过后重命名到目标路径，失败时删除临时文件，已存在的同名文件被替换。每个分块之前检查 `ctx`，取消时立即返回。

### 接口信息
| 项 | 值 |
| --- | --- |
| 函数 | `func (*Bundle) Extract(ctx context.Context, destDir string, onProgress func(written, total int64)) ([]string, error)` |

### 入参要求
| 参数名 | 类型 | 必填 | 校验规则 | 说明 |
| --- | --- | --- | --- | --- |
| ctx | context.Context | 是 | - | 取消后返回包装了 `context.Canceled` 的错误 |
| destDir | string | 是 | 不存在时自动创建 | 解压目标目录，转换为绝对路径 |
| onProgress | func(written, total int64) | 否 | 可为 nil | 每写入一个分块（256 KiB）回调一次，written 为累计字节，total 为 `RequiredBytes()` |

### 返回
已写入的文件绝对路径列表。出错时同时返回出错之前已写入的文件，供调用方回滚；只含文件，不含解压创建的目录。

### 异常与错误码
| 错误 | 触发条件 | 处理方式 |
| --- | --- | --- |
| `ErrChecksumMismatch` | 大小或 SHA-256 与清单不符，或压缩数据损坏，错误信息含文件名 | 回滚已写入的文件并提示安装包损坏 |
| `ErrUnsafePath` | 清单路径解析后落在目标目录之外 | 同上 |
| 包装的 `context.Canceled` | 调用方取消 | 回滚已写入的文件 |

## 组装工具 desklink-bundle
### 功能描述
`go run ./apps/installer/cmd/desklink-bundle` 或 `make bundle BUNDLE_ARGS="..."` 把已构建的程序与第三方组件打成组件包。核心逻辑在 `buildBundle`，`main` 只解析参数并转换退出码。写出的文件先写 `.part` 临时文件再重命名；压缩包不写修改时间，相同输入得到相同输出；完成后用 `payload.Open` 回读校验。

### 入参要求
| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-out` | `apps/installer/internal/payload/bundle` | 输出目录 |
| `-version` | `dev` | DeskLink 产品版本号，不可为空 |
| `-desktop-exe` | 无 | `desklink.exe` 路径，必需 |
| `-core-exe` | 无 | `desk-link.exe` 路径，必需 |
| `-icon` | 无 | `desklink.ico` 路径，必需 |
| `-sunshine-dir` | 无 | Sunshine 程序目录，整目录递归打入 `sunshine/`，必须含 `sunshine.exe`，以及 `tools\` 子目录或根目录下的 `sunshinesvc.exe` |
| `-sunshine-version` | 无 | Sunshine 版本号 |
| `-moonlight-dir` | 无 | Moonlight 程序目录，整目录递归打入 `moonlight/`，根目录必须含 `Moonlight.exe` |
| `-moonlight-version` | 无 | Moonlight 版本号 |
| `-license` | `LICENSE` | 产品许可证，打入 `licenses/LICENSE`，默认相对当前目录，在仓库根运行即为根目录 LICENSE |
| `-sunshine-license`、`-moonlight-license` | 无 | 组件许可文件，打入 `licenses/sunshine.txt`、`licenses/moonlight.txt`；缺省时在组件目录里找 `LICENSE`、`LICENSE.txt`、`LICENSE.md`、`COPYING`，找不到则该组件不登记许可文件 |

### 推荐版本
- Sunshine：LizardByte `v2026.914.233613`，使用 `Sunshine-Windows-AMD64-lite.zip` 解压后的目录。
- Moonlight：`moonlight-qt v6.2.0`，使用 Windows 便携包解压后的目录。
- 以上版本写在 `desklink-bundle -h` 的帮助文案里。Sunshine lite 包的所有文件在顶层 `Sunshine/` 目录下，`-sunshine-dir` 要指向这个子目录；Moonlight 便携包的结构尚未确认，见 `docs/notes.md` 的 T4 installer 调查记录；sunshinesvc.exe 不转交服务参数，已核实，见 `docs/notes.md` devtest-fixes T2 调查记录。

### sunshinesvc.exe 的查找
`sunshinesvc.exe` 先找 `-sunshine-dir` 下 `tools\sunshinesvc.exe`，再找根目录。无论来源，都登记为包内的 `sunshine/tools/sunshinesvc.exe`（安装器按这个路径注册服务）；两处都有时以 `tools\` 为准；根目录来源不再在包内 `sunshine/` 根目录留一份。两处都没有时报错，信息写明已查找的 tools 与根目录两个磁盘路径。

### 返回
| 退出码 | 含义 |
| --- | --- |
| 0 | 成功，标准输出打印文件数与总字节 |
| 1 | 缺必需文件、版本为空或写入失败，标准错误列出全部缺项（包内路径、对应参数与磁盘路径） |
| 2 | 命令行参数错误，或使用 `-h` 查看帮助 |

组件许可证默认登记为 `GPL-3.0`；组件的实际许可证以上游为准，发布前由人工核对。

## 测试
用例见 `test_cases/installer/unit/payload_test_cases.md`，执行命令 `cd apps/installer && go test ./internal/payload ./cmd/desklink-bundle -race -v`。
