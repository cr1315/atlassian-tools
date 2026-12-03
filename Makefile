# 使い方：make help
BINS      := atc
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS   := -s -w -X main.version=$(VERSION)
export CGO_ENABLED := 0

.PHONY: help check fmt vet lint test cover build cross snapshot tidy clean

help: ## この一覧
	@grep -E '^[a-z]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-9s %s\n", $$1, $$2}'

check: fmt vet lint test ## コミットの前に流す（整形・vet・lint・テスト）

fmt: ## 整形（gofumpt）
	gofumpt -l -w .

vet: ## go vet
	go vet ./...

lint: ## golangci-lint
	golangci-lint run ./...

test: ## テスト（-race は cgo が要るので、ここだけ CGO_ENABLED=1。配る物は 0 のまま）
	CGO_ENABLED=1 go test -race -count=1 ./...

cover: ## テストのカバレッジ（coverage.out）
	go test -count=1 -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -n 1

build: ## 今の OS 向け（dist/）
	go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ ./cmd/...

cross: ## すべての OS 向け（dist/<os>-<arch>/）
	@for p in $(PLATFORMS); do for b in $(BINS); do \
	  os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
	  echo "$$os/$$arch $$b"; \
	  GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$$os-$$arch/$$b$$ext ./cmd/$$b || exit 1; \
	done; done

snapshot: ## リリースと同じものを手元で（タグなし）
	goreleaser release --snapshot --clean

tidy: ## go.mod と go.sum を整える
	go mod tidy

clean: ## 作ったものを消す
	rm -rf dist coverage.out
