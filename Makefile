# go-mvc-server 构建与质量检查入口
# 在 Windows 上可通过 WSL / Git Bash 使用；PowerShell 用户请改用 scripts/*.ps1。
# 执行 `make help` 查看全部目标。

SHELL         := /bin/sh
.DEFAULT_GOAL := help

MODULE     := example.com/server
APP        := server
BIN_DIR    := bin
MAIN_PKG   := ./cmd/server
GO         := go
GOOS       := $(shell $(GO) env GOOS)
GOARCH     := $(shell $(GO) env GOARCH)

VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE       ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

PKG        := $(MODULE)/pkg/buildinfo
LDFLAGS    := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)
GOFLAGS    := -trimpath

COVER_FILE := coverage.out
COVER_FUNC := 60

##@ 通用

.PHONY: help
help: ## 显示本帮助
	@awk 'BEGIN {FS = ":.*##"; printf "\n用法: make \033[36m<target>\033[0m\n"} \
	  /^[a-zA-Z0-9_.-]+:.*##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 } \
	  /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' $(MAKEFILE_LIST)

##@ 开发

.PHONY: tidy
tidy: ## 整理 go.mod / go.sum
	$(GO) mod tidy

.PHONY: run
run: ## 本地启动服务（开发模式）
	APP_ENV=development LOG_LEVEL=debug LOG_FORMAT=text $(GO) run $(MAIN_PKG)

.PHONY: build
build: ## 编译当前平台二进制到 bin/
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(APP) $(MAIN_PKG)
	@echo "已生成 $(BIN_DIR)/$(APP)  version=$(VERSION) commit=$(COMMIT)"

.PHONY: build-linux
build-linux: ## 交叉编译 Linux/amd64 二进制（用于容器部署）
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(APP)-linux-amd64 $(MAIN_PKG)

##@ 质量

.PHONY: fmt
fmt: ## 使用 gofmt + goimports 格式化代码
	@gofmt -l -w .
	@command -v goimports >/dev/null 2>&1 && goimports -l -w -local $(MODULE) . || echo "提示: 未安装 goimports，可执行 go install golang.org/x/tools/cmd/goimports@latest"

.PHONY: fmt-check
fmt-check: ## 检查格式（不修改文件，CI 使用）
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "以下文件未格式化:"; echo "$$out"; exit 1; fi

.PHONY: vet
vet: ## 运行 go vet 静态检查
	$(GO) vet ./...

.PHONY: lint
lint: ## 运行 golangci-lint（需预先安装）
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run ./... || echo "提示: 未安装 golangci-lint，参见 README「工具链」章节"

.PHONY: test
test: ## 运行单元测试
	$(GO) test ./... -count=1

.PHONY: test-race
test-race: ## 运行单元测试并开启竞态检测
	$(GO) test ./... -race -count=1

.PHONY: cover
cover: ## 运行测试并生成覆盖率报告，低于阈值时失败
	$(GO) test ./... -count=1 -covermode=atomic -coverprofile=$(COVER_FILE)
	$(GO) tool cover -func=$(COVER_FILE) | tail -n 1
	@total=$$($(GO) tool cover -func=$(COVER_FILE) | tail -n 1 | awk '{print $$3}' | tr -d '%'); \
	  if [ "$$(printf '%s\n' "$(COVER_FUNC)" "$$total" | sort -n | head -n1)" != "$(COVER_FUNC)" ]; then \
	    echo "覆盖率 $$total% 低于阈值 $(COVER_FUNC)%"; exit 1; \
	  fi

.PHONY: cover-html
cover-html: cover ## 生成 HTML 覆盖率报告 coverage.html
	$(GO) tool cover -html=$(COVER_FILE) -o coverage.html

.PHONY: bench
bench: ## 运行基准测试
	$(GO) test ./... -run '^$$' -bench=. -benchmem

.PHONY: check
check: fmt-check vet test-race ## CI 一键检查：格式 + vet + 竞态测试

##@ 容器

.PHONY: docker-build
docker-build: ## 构建容器镜像
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(APP):$(VERSION) .

.PHONY: docker-run
docker-run: ## 本地运行容器镜像
	docker run --rm -p 8080:8080 $(APP):$(VERSION)

.PHONY: clean
clean: ## 清理构建产物
	rm -rf $(BIN_DIR) $(COVER_FILE) coverage.html
	$(GO) clean -cache -testcache ./... 2>/dev/null || true
