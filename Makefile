WEB_DIST := web/dist
BUNDLE_DIR := internal/webui/bundle
APP_VERSION := $(or $(patsubst v%,%,$(shell git describe --tags --match 'v[0-9]*' --exclude 'v*-*' --abbrev=0 2>/dev/null)),dev)

.DEFAULT_GOAL := build

.PHONY: deps dev dev-api dev-web build bundle test lint clean

# 安装 Web 依赖并下载 Go 模块。
deps:
	npm --prefix web ci
	go mod download

# 并行启动后端与 Vite 开发服务器。
dev:
	$(MAKE) -j2 dev-api dev-web

dev-api:
	go run ./cmd/webtotp

dev-web:
	npm --prefix web run dev

# 构建 Web 应用、复制到内嵌目录并编译注入最近版本 tag（取不到时为 dev）的 bin/webtotp。
build:
	npm --prefix web run build
	$(MAKE) bundle
	CGO_ENABLED=0 go build -ldflags "-X main.version=$(APP_VERSION)" -o bin/webtotp ./cmd/webtotp

# 用 web/dist 的构建产物替换内嵌目录的内容，保留 .gitkeep。
bundle:
	@test -f $(WEB_DIST)/index.html || { echo "No web build found at $(WEB_DIST)/index.html. Build the web app first: npm --prefix web run build" >&2; exit 1; }
	mkdir -p $(BUNDLE_DIR)
	find $(BUNDLE_DIR) -mindepth 1 -maxdepth 1 ! -name .gitkeep -exec rm -rf {} +
	cp -R $(WEB_DIST)/. $(BUNDLE_DIR)/

test:
	go test ./...
	npm --prefix web test

lint:
	go vet ./...
	@files=$$(gofmt -l cmd internal) || exit 1; if [ -n "$$files" ]; then echo "gofmt -l reports unformatted files:" >&2; echo "$$files" >&2; exit 1; fi
	npm --prefix web run lint

clean:
	rm -rf bin $(WEB_DIST)
	find $(BUNDLE_DIR) -mindepth 1 -maxdepth 1 ! -name .gitkeep -exec rm -rf {} +
