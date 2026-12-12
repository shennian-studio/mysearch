#!/usr/bin/env bash
# 发布：构建 + 打 tag + 推 tag（release 由 CI 自动创建）
#
#   ./deploy/scripts/release.sh v1.2.3
#
# 职责划分（不要两处都发）：
#   本脚本 —— 本地构建验证 + 打 tag + 推 tag
#   CI（.github/workflows/release.yml）—— tag 推送后自动构建 4 平台产物并创建 GitHub Release
#
# 本地产物（仅供本地验证，不入库）：mysearch、dist/mysearch-<os>-<arch>
set -euo pipefail

VER="${1:-}"
[[ "$VER" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "用法: $0 v1.2.3" >&2; exit 1; }
[[ -z "$(git status --porcelain)" ]] || { echo "工作区有未提交改动，先提交" >&2; exit 1; }

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

if git rev-parse -q --verify "refs/tags/$VER" >/dev/null; then
  echo "tag $VER 已存在，先删除或换版本号" >&2
  exit 1
fi

echo "==> 构建 $VER（本地验证）"
make build VERSION="$VER"

echo "==> 交叉编译（本地验证产物）"
mkdir -p dist
for target in linux/amd64 linux/arm64; do
  GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 \
    go build -ldflags "-X main.version=$VER" -o "dist/mysearch-${target%/*}-${target#*/}" ./cmd/mysearch
  echo "    dist/mysearch-${target%/*}-${target#*/}"
done

echo "==> 打 tag"
git tag -a "$VER" -m "release $VER"

echo "==> 推 tag（CI 会自动构建 4 平台产物并创建 Release）"
git push origin "$VER"

echo
echo "完成：$VER"
echo "  本地验证产物: ./mysearch, dist/mysearch-linux-{amd64,arm64}（dist/ 已 gitignore，不入库）"
echo "  Release: https://github.com/$(git config --get remote.origin.url | sed 's|.*github.com[:/]||; s|\.git$||')/releases/tag/$VER"
echo "  （CI 跑完后 Release 页面可下载 darwin/linux 产物）"
