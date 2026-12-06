# macOS 部署测试在 Windows 构建任务中失败回归用例
> 创建日期：2026-12-07

## 现象

`.github/workflows/verify.yml` 的 build 任务在 windows-latest 上对 `go.work` 的每个模块执行 `go vet ./... && go test ./...`，`apps/desktop` 的 `TestFindBundlePath` 失败：

```text
--- FAIL: TestFindBundlePath
    expected: "/Applications/Desk Link.app"
    actual  : "\\Applications\\Desk Link.app"
```

步骤用 `bash -e` 执行 for 循环，`apps/desktop` 失败后直接退出，`apps/host-service` 与 `packages/core` 没有在 Windows 上跑过测试。

## 根因

部署相关测试用 POSIX 路径字面量（`/Applications/...`、`/Library/...`）做断言，被测代码用 `path/filepath`，其行为随主机系统变化：

- Windows 上 `filepath.Clean` 与 `filepath.Join` 把 `/` 改写成 `\`。
- Windows 上 `filepath.IsAbs("/Library/...")` 返回 false，`ValidateOwnedPath` 的有效用例判定失败。

这些包实现的是 LaunchDaemon、`/Library` 部署、应用删除监视与清理，生产代码只在 `GOOS==darwin` 时执行，测试只对 POSIX 路径有意义。

## 修复

在下列测试文件第一行加 `//go:build !windows`，不改生产代码、断言与用例：

- `apps/desktop/internal/setup/deploy_test.go`
- `packages/core/macdeploy/` 下的 `layout_test.go`、`pause_test.go`、`plist_test.go`、`record_test.go`、`runner_test.go`、`status_test.go`
- `apps/host-service/internal/appwatch/` 下的 `finder_test.go`、`judge_test.go`、`watcher_test.go`
- `apps/host-service/internal/cleanup/` 下的 `cleanup_test.go`、`steps_test.go`、`users_test.go`
- `apps/host-service/internal/deploy/` 下的 `command_test.go`、`install_test.go`、`pause_test.go`

`apps/desktop/internal/setup` 只约束 `deploy_test.go`，`service_test.go`、`permission_test.go`、`reauth_test.go` 含跨平台逻辑，继续在 Windows 上编译运行。

## 复现命令

在对应模块目录下执行，列出 Windows 平台参与编译的测试文件：

```bash
cd apps/desktop && GOOS=windows go list -f '{{.TestGoFiles}}' ./internal/setup
cd packages/core && GOOS=windows go list -f '{{.TestGoFiles}}' ./macdeploy
cd apps/host-service && GOOS=windows go list -f '{{.TestGoFiles}}' ./internal/appwatch ./internal/cleanup ./internal/deploy
```

## 用例

| 编号 | 场景 | 期望 |
| --- | --- | --- |
| R-01 | 修复前执行 `apps/desktop` 的 `go list`（GOOS=windows） | 输出包含 `deploy_test.go`，对应 Windows 上 `TestFindBundlePath` 失败 |
| R-02 | 修复后执行 `apps/desktop` 的 `go list`（GOOS=windows） | 输出不含 `deploy_test.go`，仍含 `service_test.go`、`permission_test.go`、`reauth_test.go` |
| R-03 | 修复后对 `packages/core/macdeploy` 执行 `go list`（GOOS=windows） | 输出 `[]` |
| R-04 | 修复后对 `appwatch`、`cleanup`、`deploy` 三个包执行 `go list`（GOOS=windows） | 三行输出都是 `[]` |
| R-05 | 修复后在 `apps/desktop`、`apps/host-service`、`packages/core` 执行 `GOOS=windows go vet ./...` | 退出码均为 0，剩余测试没有缺失辅助函数 |
| R-06 | 修复后在 darwin 执行 `go test -count=1 -v ./internal/setup -run TestFindBundlePath` | 测试仍会执行且 PASS |

## 覆盖范围

被排除的测试仍由 ubuntu 的 test 任务与 macos-latest 的 build 任务覆盖，只有 windows-latest 不再编译它们。不使用 `_darwin_test.go` 后缀，避免 ubuntu 的 test 任务丢失这些测试。

测试代码：以上各 `_test.go` 文件，Go 测试与被测源码同目录。
