# 桌面端设置单元测试用例
> 测试代码：`apps/desktop/internal/settings/`（Go 测试与源码同目录）
> 执行命令：`cd apps/desktop && go test -race ./internal/settings/...`

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| ST-001 | P0 | 文件缺失返回默认值 | 设置文件不存在 | NewStore 后 Get | 开机启动 false、关闭到托盘 true、语言 zh-CN、接收目录为默认目录；不创建文件 | 与预计一致 | Pass | TestNewStoreMissingFileUsesDefaults（`store_test.go`） |
| ST-002 | P0 | 保存后重新加载一致 | 临时目录 | Save 全量设置，再用同一路径 NewStore | 重新加载的设置与保存的完全一致；目录下只有设置文件，不残留临时文件 | 与预计一致 | Pass | TestSaveThenReloadKeepsSettings（`store_test.go`） |
| ST-003 | P0 | 损坏文件备份为 .corrupt | 设置文件内容为 `{not json` | NewStore | 返回默认值；原文件改名为 `.corrupt` 且内容保留 | 与预计一致 | Pass | TestNewStoreCorruptFileIsBackedUp（`store_test.go`） |
| ST-004 | P1 | 文件中语言非 zh-CN 视为损坏 | 设置文件含 `"language":"en"` | NewStore | 语言回到 zh-CN，原文件备份为 `.corrupt` | 与预计一致 | Pass | TestNewStoreUnsupportedLanguageInFileIsBackedUp（`store_test.go`） |
| ST-005 | P1 | 旧文件缺字段取默认值 | 文件只含 `isLaunchAtLogin` | NewStore | 该字段为 true，其余字段取默认值，不生成 `.corrupt` | 与预计一致 | Pass | TestNewStorePartialFileKeepsDefaultsForMissingFields（`store_test.go`） |
| ST-005A | P0 | 旧字段迁移为开机自启 | 文件含旧字段 `isOpenWindowAtLogin` | 旧字段 true；旧字段 false；新旧字段同时存在 | 分别为 true、false；新字段优先；不生成 `.corrupt` | 与预计一致 | Pass | TestNewStoreMigratesLegacyOpenWindowAtLoginToLaunchAtLogin（`store_test.go`） |
| ST-006 | P0 | 非法设置保存失败且不写文件 | 空存储 | 语言 en-US 与空串；接收目录为相对路径、空串、不存在的目录、普通文件 | 分别返回 ErrUnsupportedLanguage、ErrFileReceiveDirNotAbsolute、ErrFileReceiveDirNotFound；文件未生成；内存设置不变 | 与预计一致 | Pass | TestSaveRejectsInvalidSettingsWithoutWriting 六个子用例（`store_test.go`） |
| ST-007 | P1 | 默认接收目录不存在时保存自动创建 | 默认目录尚未创建 | Save 默认设置并修改一个开关 | 保存成功，默认目录被创建 | 与预计一致 | Pass | TestSaveCreatesMissingDefaultDirectory（`store_test.go`） |
| ST-008 | P0 | OnChange 成功保存调用一次 | 已订阅 | 一次成功 Save，再一次语言非法的 Save | 第一次后订阅方收到一次且参数为保存的设置；第二次失败后仍为一次 | 与预计一致 | Pass | TestOnChangeCalledOncePerSuccessfulSave（`store_test.go`） |
| ST-009 | P1 | 写入失败不改设置不通知 | 设置文件所在目录路径被普通文件占用 | Save 合法设置 | 返回错误，内存设置不变，订阅方未被调用 | 与预计一致 | Pass | TestSaveWriteFailureKeepsOldSettingsAndSkipsListeners（`store_test.go`） |
| ST-010 | P1 | 环境变量覆盖配置目录 | 设置 DESKLINK_DESKTOP_CONFIG_DIR | NewStore 后 Save | 文件写在该目录下的 desktop-settings.json | 与预计一致 | Pass | TestNewStoreUsesConfigDirEnv（`store_test.go`） |
| ST-011 | P0 | SettingsService 读取与保存 | 空存储 | GetSettings；SaveSettings 全量字段 | 先返回默认值，保存后返回保存的值，文件已生成 | 与预计一致 | Pass | TestSettingsServiceGetAndSave（`service_test.go`） |
| ST-012 | P0 | SettingsService 拒绝非法请求 | 空存储 | 语言 en；接收目录不存在 | 返回 ErrUnsupportedLanguage、ErrFileReceiveDirNotFound，不写文件 | 与预计一致 | Pass | TestSettingsServiceSaveRejectsInvalidRequest（`service_test.go`） |
| ST-013 | P0 | 选择文件接收目录 | 假目录选择框 | 选择返回 /picked；再返回空串 | 返回所选目录且以当前接收目录为起始位置，不保存设置；取消返回空串 | 与预计一致 | Pass | TestSettingsServiceChooseFileReceiveDir（`service_test.go`） |
| ST-014 | P1 | 目录选择框不可用或出错 | 无选择框；选择框返回错误 | ChooseFileReceiveDir | 分别返回 ErrDirectoryChooserUnavailable、包装了原错误的错误 | 与预计一致 | Pass | TestSettingsServiceChooseFileReceiveDirErrors（`service_test.go`） |
| ST-015 | P0 | 旧文件含已删除的 isPrivacyAutoOn 键 | 设置文件含 `isPrivacyAutoOn`（decisions.md 31 删除该字段）与其余合法字段 | NewStore | 忽略未知键，其余字段按文件值读取，原文件保留，不生成 `.corrupt` | 与预计一致 | Pass | TestNewStoreIgnoresRemovedPrivacyAutoOnKey（`store_test.go`） |
