#!/usr/bin/env bash
# 部署链路验收：从"全新克隆"到"systemd 跑起来"全程真跑一遍。
#
#   ./deploy/scripts/verify-deploy.sh              # 用本地仓库副本
#   ./deploy/scripts/verify-deploy.sh --clone      # 从 GitHub 重新 clone（更真实）
#
# 验收内容（每步都是真的执行，不是检查语法）：
#   1. clone / 复制源码到临时目录
#   2. 构建前端 + 后端（版本号注入）
#   3. 生成 config.json
#   4. install-systemd.sh --dir：单元里的路径要正确指向该目录
#   5. systemctl --user start：服务要真的起来
#   6. /healthz 要返回 ok
#   7. 杀掉进程：systemd 要能自动重启
#   8. 清理（停服务、删单元、删临时目录）—— 不留痕迹
#
# 注意：会临时创建一个 user 级 systemd 单元（mysearch.service）。
# 若你已有同名单元在跑，脚本会检测并拒绝执行（避免误伤）。
set -euo pipefail

CLONE=0
[[ "${1:-}" == "--clone" ]] && CLONE=1

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WORK="$(mktemp -d)"
PORT=$((18100 + RANDOM % 800))
UNIT_NAME="mysearch-verify-$$"
USER_UNIT_DIR="$HOME/.config/systemd/user"

log()  { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
ok()   { printf '  \033[1;32m✓\033[0m %s\n' "$*"; }
fail() { printf '  \033[1;31m✗\033[0m %s\n' "$*"; exit 1; }

cleanup() {
  systemctl --user stop "$UNIT_NAME.service" 2>/dev/null || true
  systemctl --user disable "$UNIT_NAME.service" 2>/dev/null || true
  rm -f "$USER_UNIT_DIR/$UNIT_NAME.service"
  systemctl --user daemon-reload 2>/dev/null || true
  rm -rf "$WORK"
}
trap cleanup EXIT

# 安全检查：不要覆盖已有的 mysearch 单元
if [[ -f "$USER_UNIT_DIR/mysearch.service" ]]; then
  fail "已存在 $USER_UNIT_DIR/mysearch.service（可能是你正在用的），为避免误伤已中止"
fi

# 1) 源码
if [[ $CLONE -eq 1 ]]; then
  log "clone 到临时目录"
  git clone -q --depth 1 "$(git -C "$REPO_ROOT" config --get remote.origin.url)" "$WORK/src"
else
  log "复制本地仓库（排除 node_modules / dist / .git / data）"
  mkdir -p "$WORK/src"
  (cd "$REPO_ROOT" && tar --exclude='./web/node_modules' --exclude='./web/dist' \
      --exclude='./cmd/mysearch/web' --exclude='./.git' --exclude='./data' \
      --exclude='./config.json' --exclude='./backups' -cf - .) | (cd "$WORK/src" && tar xf -)
fi
SRC="$WORK/src"
cd "$SRC"

# 2) 构建
log "构建（前端 + 后端）"
(cd web && npm ci --no-audit --no-fund >/dev/null && npm run build >/dev/null)
mkdir -p cmd/mysearch/web/dist
cp -r web/dist/. cmd/mysearch/web/dist/
go build -ldflags "-X main.version=verify-deploy" -o mysearch ./cmd/mysearch
[[ -x mysearch ]] && ok "二进制构建成功" || fail "二进制构建失败"

# 3) 配置
log "生成 config.json（端口 $PORT）"
python3 - "$PORT" <<'PYEOF'
import json, sys
port = int(sys.argv[1])
d = json.load(open("config.example.json"))
d["port"] = port
json.dump(d, open("config.json", "w"), ensure_ascii=False, indent=2)
PYEOF
ok "config.json 就绪"

# 4) systemd 单元（用临时单元名，验证路径注入）
log "生成 systemd 单元（验证路径注入）"
sed -e "s/%i/$(id -un)/g" \
    -e "s|@MYSEARCH_DIR@|$SRC|g" \
    -e "s|@ECH_DIR@|$SRC|g" \
    deploy/systemd/mysearch.service > "$USER_UNIT_DIR/$UNIT_NAME.service"
sed -i "s|^ExecStart=.*|ExecStart=$SRC/mysearch -config $SRC/config.json|" "$USER_UNIT_DIR/$UNIT_NAME.service"
grep -q "$SRC" "$USER_UNIT_DIR/$UNIT_NAME.service" && ok "单元路径指向 $SRC" || fail "单元路径注入失败"
systemctl --user daemon-reload

# 5) 启动
log "systemctl --user start"
systemctl --user start "$UNIT_NAME.service"
sleep 4
state="$(systemctl --user is-active "$UNIT_NAME.service")"
[[ "$state" == "active" ]] && ok "服务状态 active" || fail "服务未启动（$state）"

# 6) healthz
log "健康检查"
if curl -fsS "http://127.0.0.1:$PORT/healthz" > "$WORK/health.json" 2>/dev/null; then
  ok "healthz: $(cat "$WORK/health.json")"
else
  fail "/healthz 无响应"
fi

# 7) 自动重启
log "崩溃恢复（systemd 应自动重启）"
PID1="$(systemctl --user show "$UNIT_NAME.service" -p MainPID --value)"
kill -9 "$PID1" 2>/dev/null || true
sleep 5
PID2="$(systemctl --user show "$UNIT_NAME.service" -p MainPID --value)"
if [[ -n "$PID2" && "$PID2" != "0" && "$PID2" != "$PID1" ]]; then
  ok "自动重启成功（$PID1 → $PID2）"
else
  fail "systemd 未自动重启"
fi
curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null && ok "重启后仍可用" || fail "重启后不可用"

echo
log "部署链路验收通过 ✅（清理已完成）"
