SHELL   := /bin/sh
BINARY  := navi
PKG     := ./cmd/navi
WEB     := web
DIST    := internal/web/dist
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GOOS    := $(shell go env GOOS)
GOARCH  := $(shell go env GOARCH)
EXT     := $(if $(filter windows,$(GOOS)),.exe,)
TARGETS := linux/arm64 linux/amd64 windows/amd64
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
GOBUILD := CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

.PHONY: all deps dev dev-server frontend build build-all test test-go test-web lint run clean tidy $(TARGETS)
all: build

deps:
	go mod download
	cd $(WEB) && npm ci

dev:
	@go run $(PKG) & cd $(WEB) && npm run dev

dev-server:
	go run $(PKG)

frontend:
	cd $(WEB) && npm run build
	go run ./cmd/navi frontend $(WEB)/dist/index.html $(DIST)

build: frontend
	$(GOBUILD) -o bin/$(BINARY)-$(GOOS)-$(GOARCH)$(EXT) $(PKG)

build-all: frontend $(TARGETS)
$(TARGETS):
	@os=$(word 1,$(subst /, ,$@)); arch=$(word 2,$(subst /, ,$@)); ext=""; [ "$$os" = "windows" ] && ext=".exe"; \
	CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY)-$$os-$$arch$$ext $(PKG)

test: test-go test-web

test-go:
	@go test -race ./... || go test ./...

test-web:
	cd $(WEB) && npm run test -- --run

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	cd $(WEB) && npm run lint

run: build
	./bin/$(BINARY)-$(GOOS)-$(GOARCH)$(EXT)

clean:
	go run ./cmd/navi clean

tidy:
	go mod tidy
