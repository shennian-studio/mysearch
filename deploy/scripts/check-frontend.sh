#!/usr/bin/env bash
# 检测前端是否已同步到 embed 目录。
# 手动跑 go build 时经常忘掉 make build 的拷贝步骤，导致二进制嵌旧前端。
# 用法:
#   ./deploy/scripts/check-frontend.sh            # 检测，不同步则 exit 1（给 CI / 人工检查）
#   ./deploy/scripts/check-frontend.sh --sync     # 检测并自动同步（给本地 build.sh 用）
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WEB="$ROOT/web/dist/index.html"
EMBED="$ROOT/cmd/mysearch/web/dist/index.html"

if [ ! -f "$WEB" ]; then
  echo "error: 前端未构建（缺 $WEB），先运行 make build-web 或 make build" >&2
  exit 1
fi
if [ ! -f "$EMBED" ]; then
  echo "info: embed 目录无 index.html，将拷贝 web/dist" >&2
  if [ "${1:-}" = "--sync" ]; then
    rm -rf "$ROOT/cmd/mysearch/web/dist" && mkdir -p "$ROOT/cmd/mysearch/web/dist" \
      && cp -r "$ROOT/web/dist/." "$ROOT/cmd/mysearch/web/dist/"
    echo "已同步 web/dist -> cmd/mysearch/web/dist" >&2
  fi
  exit 0
fi

web_assets="$(grep -oE 'index-[^"]+\.(js|css)' "$WEB" | sort)"
embed_assets="$(grep -oE 'index-[^"]+\.(js|css)' "$EMBED" | sort)"

if [ "$web_assets" != "$embed_assets" ]; then
  echo "error: 前端已变更但 embed 未同步" >&2
  echo "  web/dist    : $web_assets" >&2
  echo "  embed(实际) : $embed_assets" >&2
  echo "请用 make build（自动拷贝），勿用裸 go build，否则二进制约不到新前端。" >&2
  if [ "${1:-}" = "--sync" ]; then
    rm -rf "$ROOT/cmd/mysearch/web/dist" && mkdir -p "$ROOT/cmd/mysearch/web/dist" \
      && cp -r "$ROOT/web/dist/." "$ROOT/cmd/mysearch/web/dist/"
    echo "已自动同步 web/dist -> cmd/mysearch/web/dist" >&2
  else
    exit 1
  fi
else
  echo "ok: 前端已同步（$web_assets）" >&2
fi
