#!/usr/bin/env bash
# dev container を作ったときに 1 回だけ動く。道具の版はここで固定する（上げるときはここだけを直す）。
set -euo pipefail

GOLANGCI_LINT_VERSION=v2.1.6     # https://github.com/golangci/golangci-lint/releases
GORELEASER_VERSION=v2.9.0        # https://github.com/goreleaser/goreleaser/releases
GOFUMPT_VERSION=v0.8.0           # https://github.com/mvdan/gofumpt/releases

# GOPATH（/go）を丸ごと vscode の持ち物にする（何度流しても同じ）
#   - /go/pkg/mod（名前付きのボリューム）と /go/pkg（sumdb の置き場所）は root の持ち物で作られる
#   - /go/bin は、イメージを作ったときの uid（1000）の持ち物。dev container は vscode の uid をホストに合わせて
#     付け替えるので、持ち主がずれる。/go/bin には sticky bit があり、持ち主でないとイメージに入っている
#     golangci-lint などを置き換えられない（install: cannot remove ... Operation not permitted）
sudo chown -R "$(id -u):$(id -g)" /go "${HOME}/"

(
	cd && git clone -b dev_docker --single-branch --depth 1 https://github.com/cr1315/.rayrc.git && source .rayrc/install
)

# golangci-lint は go install ではなく、公式の配布物を入れる（公式の推奨）
curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh \
  | sh -s -- -b "$(go env GOPATH)/bin" "${GOLANGCI_LINT_VERSION}"

go install "github.com/goreleaser/goreleaser/v2@${GORELEASER_VERSION}"
go install "mvdan.cc/gofumpt@${GOFUMPT_VERSION}"

go mod download

echo
go version
golangci-lint version
goreleaser --version | head -n 1
echo "GOPATH=$(go env GOPATH)  GOMODCACHE=$(go env GOMODCACHE)  GOCACHE=$(go env GOCACHE)"
