# 项目交付校验、构建与代码生成命令入口
# 创建日期：2026-07-29
# 修改日期：2026-12-07

.DEFAULT_GOAL := help
.PHONY: help setup verify verify-all lint lint-all check test ci ci-local author commit rebase
.PHONY: frontend-install frontend-dev build build-desktop build-host-service build-installer build-macos-app run-desktop run-host-service
.PHONY: proto proto-lint proto-check
.PHONY: bundle

FRONTEND_DIR := apps/desktop/frontend
BIN_DIR := bin
BUF_VERSION := v1.76.0
BUF := go run github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.0.0-dev)
VERSION_PACKAGE := github.com/CharlesHYF/desk-link/packages/core/version
LDFLAGS := -X $(VERSION_PACKAGE).Version=$(VERSION)
# 应用包版本：显式给 VERSION 用该值，未内置 Sunshine 时用开发版本，内置 Sunshine 时取 git describe
MACOS_APP_VERSION := $(if $(filter command line environment,$(origin VERSION)),$(VERSION),$(if $(SUNSHINE_APP),$(VERSION),0.0.0-dev))
MACOS_APP_LDFLAGS := -X $(VERSION_PACKAGE).Version=$(MACOS_APP_VERSION)
UNAME_SYSTEM := $(shell uname -s)
RUN_DESKTOP_DEPENDENCY := $(if $(filter Darwin,$(UNAME_SYSTEM)),build-macos-app,build-desktop)
COMMAND_ARGS := $(wordlist 2,$(words $(MAKECMDGOALS)),$(MAKECMDGOALS))

# ---------------------- 通用 ----------------------
help: ## 显示按分组排列的命令
	@awk 'BEGIN { FS = ":.*?## " } /^# -+ .+ -+$$/ { gsub(/^# -+ | -+$$/, ""); printf "\n%s\n", $$0 } /^[a-zA-Z_-]+:.*?## / { printf "  %-24s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
setup: ## 检查工具并安装 pre-push 钩子
	bash scripts/setup.sh
lint: ## 增量规范校验（禁用字符/文件头/注释语法/注释篇幅/注释黑话/必需文件/命名/模块边界/样式注释/import 排版/测试位置/压测/集合写法/类型注解/错误处理）
	bash scripts/check.sh --changed
lint-all: ## 全量规范校验
	bash scripts/check.sh --all
test: ## 运行前端与 Go 工作区全部测试
	bash scripts/test.sh
check: ## 运行项目测试（兼容旧入口）
	bash scripts/test.sh
verify: ## 增量校验和测试
	bash scripts/check.sh --changed
	bash scripts/test.sh
verify-all: ## 全量校验和测试
	bash scripts/check.sh --all
	bash scripts/test.sh
ci-local: ## 推送前在本机复现 GitHub CI（规范、测试、Protobuf、本机与 Windows 交叉编译）
	bash scripts/ci-local.sh
ci: ## 团队模式的 CI 闸门（增量规范校验 + 测试）
	bash scripts/check.sh --changed
	bash scripts/test.sh

# ---------------------- 前端 ----------------------
frontend-install: ## 按锁文件安装桌面前端依赖
	cd $(FRONTEND_DIR) && npm ci --no-audit --no-fund
frontend-dev: ## 在浏览器中启动桌面前端开发服务（使用模拟数据）
	cd $(FRONTEND_DIR) && npm run dev

# ---------------------- 构建与运行 ----------------------
build: build-desktop build-host-service build-installer ## 构建全部应用到 bin/
build-desktop: ## 构建前端并编译桌面应用
	cd $(FRONTEND_DIR) && npm run build
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/desklink ./apps/desktop/cmd/desklink
build-host-service: ## 编译 desk-link 后台服务
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/desk-link ./apps/host-service/cmd/desk-link
build-installer: ## 构建前端并编译 Windows 安装器
	cd $(FRONTEND_DIR) && npm run build
	go build -o $(BIN_DIR)/desklink-setup ./apps/installer/cmd/desklink-setup
bundle: ## 组装 Windows 安装器的离线组件包，参数经 BUNDLE_ARGS 传入
	go run ./apps/installer/cmd/desklink-bundle $(BUNDLE_ARGS)
build-macos-app: ## 构建 bin/DeskLink.app，可用 SUNSHINE_APP、MOONLIGHT_APP 内置完整 .app（仅 macOS）
	cd $(FRONTEND_DIR) && npm run build
	BIN_DIR="$(CURDIR)/$(BIN_DIR)" VERSION="$(MACOS_APP_VERSION)" LDFLAGS="$(MACOS_APP_LDFLAGS)" SUNSHINE_APP="$(SUNSHINE_APP)" MOONLIGHT_APP="$(MOONLIGHT_APP)" bash scripts/build-macos-app.sh
run-desktop: $(RUN_DESKTOP_DEPENDENCY) ## 构建并启动桌面应用（macOS 启动 bin/DeskLink.app）
	if [ "$(UNAME_SYSTEM)" = "Darwin" ]; then open $(BIN_DIR)/DeskLink.app; else ./$(BIN_DIR)/desklink; fi
run-host-service: ## 前台运行 desk-link 后台服务
	go run ./apps/host-service/cmd/desk-link

# ---------------------- Protobuf ----------------------
proto: ## 按 buf.gen.yaml 重新生成 Go 与 TypeScript 代码
	cd packages/proto && $(BUF) lint && $(BUF) generate
proto-lint: ## 检查 .proto 规范
	cd packages/proto && $(BUF) lint
proto-check: proto ## 重新生成并确认提交的生成代码没有过期
	git diff --exit-code -- packages/proto/gen
	@test -z "$$(git ls-files --others --exclude-standard -- packages/proto/gen)" || { echo "[NG] packages/proto/gen 有未纳入版本控制的生成文件"; exit 1; }

# ---------------------- Git ----------------------
author: ## 设置 Git 姓名和邮箱
author commit rebase:
	@bash scripts/git-commands.sh $@ $(foreach arg,$(COMMAND_ARGS),'$(arg)')
commit: ## 暂存并提交修改
rebase: ## 将当前分支变基合入 main

ifneq ($(filter author commit rebase,$(firstword $(MAKECMDGOALS))),)
$(COMMAND_ARGS):
	@:
endif
