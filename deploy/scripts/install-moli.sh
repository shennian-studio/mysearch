#!/usr/bin/env bash
# 安装 moli（Rust 自研无头浏览器内核）
#
#   ./deploy/scripts/install-moli.sh              # 自动识别架构，装到 /usr/local/bin
#   ./deploy/scripts/install-moli.sh --version v1.1.31
#   ./deploy/scripts/install-moli.sh --prefix ~/.local/bin
#
# 来源：https://github.com/lexmount/moli/releases
set -euo pipefail

PREFIX="/usr/local/bin"
VERSION=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix) PREFIX="$2"; shift 2 ;;
    --version) VERSION="$2"; shift 2 ;;
    *) echo "未知参数: $1" >&2; exit 1 ;;
  esac
done

log() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) TARGET="x86_64-unknown-linux-gnu" ;;
  aarch64|arm64) TARGET="aarch64-unknown-linux-gnu" ;;
  *) echo "不支持的架构: $ARCH（请手动从 releases 下载）" >&2; exit 1 ;;
esac

REPO="lexmount/moli"
if [[ -z "$VERSION" ]]; then
  log "查询最新版本"
  VERSION="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | grep -m1 '"tag_name"' | cut -d'"' -f4)"
  [[ "$VERSION" == v* ]] || VERSION="v$VERSION"
fi

FILE="moli-${VERSION}-${TARGET}.tar.gz"
URL="https://github.com/$REPO/releases/download/$VERSION/$FILE"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

log "下载 $URL"
curl -fsSL "$URL" -o "$TMP/$FILE"
tar -xzf "$TMP/$FILE" -C "$TMP" moli

mkdir -p "$PREFIX"
install -m755 "$TMP/moli" "$PREFIX/moli"
log "已安装: $PREFIX/moli ($("$PREFIX/moli" --version))"
