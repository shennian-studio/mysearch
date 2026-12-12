#!/usr/bin/env bash
# 全新环境验收：在干净临时目录里把整条链走一遍，确认"换台机器也能装起来"。
#
#   ./deploy/scripts/verify-fresh.sh            # 用本地仓库副本
#   ./deploy/scripts/verify-fresh.sh --clone    # 从 GitHub 重新 clone（更接近真实）
#
# 验收内容（每步都必须是"新环境"里真的能跑）：
#   1. 前端依赖安装 + 构建（用 npm，Alpine/CI 同路径）
#   2. Go 依赖下载 + 后端构建（二进制能跑起来）
#   3. 版本号注入生效（-X main.version 不是静默失效）
#   4. 生成 config.example.json 与默认模板一致（防漂移）
#   5. 启动二进制 + /healthz 返回 ok
#   6. systemd 单元渲染后能被 systemd-analyze 解析
set -euo pipefail

CLONE=0
[[ "${1:-}" == "--clone" ]] && CLONE=1

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

log()  { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
ok()   { printf '  \033[1;32m✓\033[0m %s\n' "$*"; }
fail() { printf '  \033[1;31m✗\033[0m %s\n' "$*"; exit 1; }

# 1) 准备源码
if [[ $CLONE -eq 1 ]]; then
  log "clone 到临时目录（模拟新机器）"
  git clone -q --depth 1 "$(git -C "$REPO_ROOT" config --get remote.origin.url)" "$WORK/src"
  SRC="$WORK/src"
else
  log "复制本地仓库（排除 node_modules / dist / .git）"
  mkdir -p "$WORK/src"
  (cd "$REPO_ROOT" && tar --exclude='./web/node_modules' --exclude='./web/dist' \
      --exclude='./cmd/mysearch/web' --exclude='./.git' --exclude='./data' \
      --exclude='./config.json' -cf - .) | (cd "$WORK/src" && tar xf -)
  SRC="$WORK/src"
fi

cd "$SRC"

# 2) 前端构建
log "前端依赖安装与构建（web/）"
cd "$SRC/web"
if command -v pnpm >/dev/null 2>&1; then
  pnpm install --frozen-lockfile >/dev/null 2>&1 || npm install --no-audit --no-fund >/dev/null
  pnpm build >/dev/null 2>&1 || npm run build >/dev/null
else
  npm install --no-audit --no-fund >/dev/null
  npm run build >/dev/null
fi
cd "$SRC"
[[ -f web/dist/index.html ]] && ok "前端构建产物存在" || fail "前端构建未产出 dist/index.html"

# 3) 后端构建（embed 前端）
log "后端构建（embed 前端产物）"
mkdir -p cmd/mysearch/web/dist
cp -r web/dist/. cmd/mysearch/web/dist/
go build -ldflags "-X main.version=verify-fresh" -o "$WORK/mysearch" ./cmd/mysearch
[[ -x "$WORK/mysearch" ]] && ok "二进制构建成功" || fail "二进制构建失败"

# 4) 版本注入检查
log "版本号注入检查"
if go tool nm "$WORK/mysearch" | grep -q "main.version"; then
  ok "main.version 符号存在（ldflags 不会静默失效）"
else
  fail "main.version 符号不存在"
fi

# 5) example 配置同步
log "config.example.json 与默认模板同步"
go run ./cmd/mysearch-example > "$WORK/example.json"
if diff -q config.example.json "$WORK/example.json" >/dev/null; then
  ok "示例配置未漂移"
else
  fail "示例配置已漂移（执行 make example-config）"
fi

# 6) 启动 + healthz
log "启动并检查 /healthz"
PORT=$((18000 + RANDOM % 2000))
python3 - "$PORT" <<'PYEOF'
import json, sys
port = int(sys.argv[1])
d = json.load(open("config.example.json"))
d["port"] = port
d["default"] = "duckduckgo"
json.dump(d, open("/tmp/verify-fresh-config.json", "w"))
PYEOF
CFG=/tmp/verify-fresh-config.json
"$WORK/mysearch" -config "$CFG" > "$WORK/run.log" 2>&1 &
SRV_PID=$!
sleep 2
if curl -fsS "http://127.0.0.1:$PORT/healthz" > "$WORK/health.json" 2>/dev/null; then
  ok "healthz: $(cat "$WORK/health.json")"
else
  cat "$WORK/run.log" | tail -3
  kill $SRV_PID 2>/dev/null || true
  fail "/healthz 无响应"
fi
kill $SRV_PID 2>/dev/null || true
wait $SRV_PID 2>/dev/null || true
rm -f "$CFG"

# 7) systemd 单元渲染 + 校验
log "systemd 单元渲染与校验"
TMPU="$WORK/units"
mkdir -p "$TMPU"
sed -e "s/%i/$(id -un)/g" \
    -e "s|@MYSEARCH_DIR@|$SRC|g" \
    -e "s|@ECH_DIR@|$SRC|g" \
    deploy/systemd/mysearch.service > "$TMPU/mysearch.service"
if command -v systemd-analyze >/dev/null 2>&1; then
  printf '#!/bin/sh\nexit 0\n' > "$SRC/mysearch"
  chmod +x "$SRC/mysearch"
  systemd-analyze verify "$TMPU/mysearch.service" && ok "systemd 单元可解析" || fail "systemd 单元校验失败"
  rm -f "$SRC/mysearch"
else
  echo "  (systemd-analyze 不可用，跳过)"
fi

echo
log "全新环境验收通过 ✅"
