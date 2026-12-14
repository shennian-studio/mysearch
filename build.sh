#!/usr/bin/env bash
# 本地构建（推荐入口）：先确保前端同步到 embed，再 go build。
# 等价于 make build-go，但自动纠正"改了前端忘了拷贝"。
set -euo pipefail
cd "$(dirname "$0")"
./deploy/scripts/check-frontend.sh --sync
VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
echo "==> go build -o mysearch ./cmd/mysearch ($VERSION)"
go build -ldflags "-X main.version=$VERSION" -o mysearch ./cmd/mysearch
echo "==> 产物 ./mysearch"
