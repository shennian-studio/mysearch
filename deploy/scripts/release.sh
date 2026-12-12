#!/usr/bin/env bash
# 发布：打 tag + 构建带版本号的二进制 + 推 tag
#
#   ./deploy/scripts/release.sh v1.2.3
#
# 产物：mysearch（版本已注入）、dist/ 里的 linux-amd64 / linux-arm64 二进制
set -euo pipefail

VER="${1:-}"
[[ "$VER" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "用法: $0 v1.2.3" >&2; exit 1; }
[[ -z "$(git status --porcelain)" ]] || { echo "工作区有未提交改动，先提交" >&2; exit 1; }

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

echo "==> 构建 $VER"
make build VERSION="$VER"

echo "==> 交叉编译"
mkdir -p dist
for target in linux/amd64 linux/arm64; do
  GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 \
    go build -ldflags "-X main.version=$VER" -o "dist/mysearch-${target%/*}-${target#*/}" ./cmd/mysearch
  echo "    dist/mysearch-${target%/*}-${target#*/}"
done

echo "==> 打 tag"
git tag -a "$VER" -m "release $VER"
git push origin "$VER"

echo
echo "完成：$VER"
echo "  二进制: ./mysearch, dist/mysearch-linux-{amd64,arm64}"
echo "  发布 release: gh release create $VER dist/mysearch-linux-* --title '$VER'"
