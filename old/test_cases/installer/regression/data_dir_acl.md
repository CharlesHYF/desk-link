# 数据目录 DACL 授予 Users 根目录文件读取回归用例
> 被测代码：`apps/installer/internal/winsys/system_windows.go`(secureDataDirSDDL、SecureDataDir)
> 执行命令：`cd apps/installer && go test ./internal/winsys -run TestSecureDataDirGrantsUsersReadOnRootFilesOnly -v`，需要在 Windows 上以管理员身份运行
> 根因：`secureDataDirSDDL` 只授权 SYSTEM 与管理员，desk-link 服务写入的 `local-api.json` 继承该 ACL，以非提权令牌运行的桌面应用与 `desklink-connect` 读取时被拒绝访问，与决定 16 要求的 Users 读取权限不一致
> 复现方式：新增用例在旧 SDDL 上失败(根目录文件没有 Users 的 ACE)，改为 `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;;0x1200a9;;;BU)(A;OINP;FR;;;BU)` 后通过；本机为 macOS，没有实跑，由 CI 的 desklink-win 自托管 runner(管理员身份，DESKLINK_REQUIRE_ELEVATED=1 时未提权即失败)执行

| 测试编号 | 优先级 | 测试用例 | 前置条件 | 输入内容 | 预计结果 | 实际结果 | 是否通过 | 备注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| REG-ACL-001 | P0 | 根目录下预先存在的文件拿到 Users 读取 | 管理员进程；数据目录下已有 `local-api.json` | SecureDataDir 后读取该文件 DACL | 存在 BUILTIN\Users 允许 ACE，访问掩码包含 FILE_GENERIC_READ，不含写入、删除、改权限位 | 未验证（未在 Windows 实跑） | 未验证 | 覆盖安装场景，TestSecureDataDirGrantsUsersReadOnRootFilesOnly |
| REG-ACL-002 | P0 | 根目录下新建的文件继承 Users 读取 | SecureDataDir 已执行 | 在根目录新建 `connections.json`，读取其 DACL | 存在 BUILTIN\Users 允许 ACE，访问掩码包含 FILE_GENERIC_READ，不含写入、删除、改权限位 | 未验证（未在 Windows 实跑） | 未验证 | 服务写 `local-api.json` 的路径，TestSecureDataDirGrantsUsersReadOnRootFilesOnly |
| REG-ACL-003 | P0 | 子目录及其文件没有 Users ACE | 数据目录下已有 `sunshine` 子目录与其中文件；SecureDataDir 已执行 | 读取 `sunshine` 目录、其中已有文件与新建文件的 DACL | 三者都没有 BUILTIN\Users 的 ACE | 未验证（未在 Windows 实跑） | 未验证 | 凭据目录保持只限 SYSTEM 与管理员，TestSecureDataDirGrantsUsersReadOnRootFilesOnly |
| REG-ACL-004 | P0 | 根目录 DACL 保护型且 Users 无写入 | SecureDataDir 已执行 | 读取根目录控制位与 DACL | 带 SE_DACL_PROTECTED；Users 的 ACE 访问掩码包含 FILE_GENERIC_READ，不含写入、删除、改权限位 | 未验证（未在 Windows 实跑） | 未验证 | 边界，TestSecureDataDirGrantsUsersReadOnRootFilesOnly |
