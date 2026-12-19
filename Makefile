# mysearch 构建/发布流程
#
# 常用：
#   make build          构建前端 + 后端（产物 ./mysearch）
#   make test           跑单元测试
#   make check          fmt + vet + test（提交前跑）
#   make install        安装到 GOPATH/bin
#   make release        按 git tag 注入版本号构建（make release VERSION=v1.2.3）
#   make clean          清理构建产物

SHELL       := /bin/bash
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS     := -X main.version=$(VERSION)
BIN         := mysearch
WEB_DIR     := web
DIST_DIR    := $(WEB_DIR)/dist
EMBED_DIR   := cmd/mysearch/web/dist
GO          ?= go
GOFLAGS     ?=

.PHONY: all build build-web build-go test typecheck backup vuln check-docs e2e verify-deploy verify-deploy-clone vet fmt fmt-check check clean install release example-config docker help frontend-check

all: build

## build: 构建前端 + 后端（前端产物 embed 进二进制）
build: build-web build-go

build-web:
	@echo "==> build frontend（npm ci：严格按 package-lock.json）"
	cd $(WEB_DIR) && npm ci --no-audit --no-fund && npm run build

build-go:
	@echo "==> build backend ($(VERSION))"
	@mkdir -p $(EMBED_DIR)
	@rm -rf $(EMBED_DIR)/*
	@cp -r $(DIST_DIR)/. $(EMBED_DIR)/
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/mysearch

## frontend-check: 检查前端是否已同步到 embed（改了前端却裸 go build 会嵌入旧 UI）
frontend-check:
	@./deploy/scripts/check-frontend.sh

## build-local: 本地快捷构建（自动同步前端 + go build，build.sh 的 make 版本）
build-local:
	@./build.sh

## test: 跑单元测试
test:
	$(GO) test ./...

## typecheck: 前端类型检查（tsc --noEmit）
typecheck:
	cd $(WEB_DIR) && npm ci --no-audit --no-fund && npm run typecheck

## backup: 备份记忆库（data/mysearch.db → backups/）
backup: build-go
	@mkdir -p backups
	$(GO) run ./cmd/mysearch-backup -db data/mysearch.db \
	  -out "backups/mysearch-$(shell date +%Y%m%d-%H%M%S).db" -verify -keep 20

## verify-deploy: 部署链路验收（clone/复制 → 构建 → systemd 拉起 → 崩溃恢复）
verify-deploy:
	./deploy/scripts/verify-deploy.sh

## verify-deploy-clone: 同上，但从 GitHub 重新克隆（最接近新机器）
verify-deploy-clone:
	./deploy/scripts/verify-deploy.sh --clone

## e2e: 前端冒烟测试（需先启动服务 + playwright 浏览器）
e2e:
	@command -v node >/dev/null 2>&1 || { echo "需要 node"; exit 1; }
	cd $(WEB_DIR) && (test -d node_modules/playwright || npm install --no-save --no-audit --no-fund playwright@1.66.0) \
	  && (npx playwright install chromium || true) \
	  && node e2e/smoke.mjs http://127.0.0.1:8788

## check-docs: 文档命令自检（make 目标 / 脚本路径 / docs 引用是否存在）
check-docs:
	./deploy/scripts/check-docs.sh

## vuln: 依赖漏洞扫描（govulncheck）
vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

## vet: 静态检查
vet:
	$(GO) vet ./...

## fmt: 格式化
fmt:
	gofmt -w $$(find . -name '*.go' -not -path './web/*')

fmt-check:
	@out=$$(gofmt -l $$(find . -name '*.go' -not -path './web/*')); \
	if [ -n "$$out" ]; then echo "需要 gofmt:"; echo "$$out"; exit 1; fi

## check: 提交前完整检查
check: fmt-check vet test
	@echo "==> all checks passed"

## clean: 清理
clean:
	rm -f $(BIN) $(BIN).new
	rm -rf $(DIST_DIR) $(EMBED_DIR)

## hooks: 启用版本库内 pre-commit hook（从根源上拒绝编译产物/大文件入库）
hooks:
	@git config core.hooksPath .githooks
	@echo "==> pre-commit hook 已启用（.githooks/pre-commit）"
	@echo "    从此每次 git commit 自动检查，编译产物/超 1MB 文件将被拒绝"

## install: 安装到 GOPATH/bin（网关 + AI CLI + 辅助工具）
install:
	$(GO) install $(GOFLAGS) -ldflags "$(LDFLAGS)" ./cmd/mysearch
	$(GO) install $(GOFLAGS) -ldflags "$(LDFLAGS)" ./cmd/mysearch-cli
	$(GO) install $(GOFLAGS) -ldflags "$(LDFLAGS)" ./cmd/mysearch-backup
	$(GO) install $(GOFLAGS) -ldflags "$(LDFLAGS)" ./cmd/mysearch-fetch

## release: 按版本号构建（VERSION=v1.2.3 make release）
release:
	@test -n "$(VERSION)" || (echo "need VERSION=v1.2.3"; exit 1)
	$(MAKE) build VERSION=$(VERSION)
	@echo "==> built $(BIN) $(VERSION)"

## example-config: 重新生成 config.example.json（与内置默认模板同源）
example-config:
	@go run ./cmd/mysearch-example > config.example.json
	@echo "==> config.example.json regenerated"

## docker: 构建镜像
docker:
	docker build -t mysearch:$(VERSION) -t mysearch:latest .

help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## //'
