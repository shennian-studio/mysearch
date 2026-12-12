#!/usr/bin/env bash
# mysearch 一键安装（自用场景，user 级 systemd，不需 root）
#
#   ./deploy/scripts/bootstrap.sh              # 安装到 ~/mysearch
#   ./deploy/scripts/bootstrap.sh --dir ~/app  # 换目录
#   ./deploy/scripts/bootstrap.sh --with-echproxy   # 同时装 echproxy（境外源需要）
#   ./deploy/scripts/bootstrap.sh --no-start        # 装好但不启动
#
# 做的事：
#   1. clone 仓库（已有则 pull）
#   2. 构建前端 + 后端
#   3. 生成 config.json（已有则保留）
#   4. 安装 systemd user 单元并启动
#   5. 提示安装 moli（浏览器类源必需）
set -euo pipefail

DIR="$HOME/mysearch"
WITH_ECH=0
NO_START=0
DRY_RUN=0
REPO="https://github.com/shennian-studio/mysearch.git"
ECH_REPO="https://github.com/chentianxiong123/echproxy.git"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir) DIR="$2"; shift 2 ;;
    --with-echproxy) WITH_ECH=1; shift ;;
    --no-start) NO_START=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    --repo) REPO="$2"; shift 2 ;;
    *) echo "未知参数: $1" >&2; exit 1 ;;
  esac
done

log() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }

if [[ $DRY_RUN -eq 1 ]]; then
  log "[dry-run] 目标目录: $DIR"
  log "[dry-run] echproxy: $([[ $WITH_ECH -eq 1 ]] && echo "装（$(dirname "$DIR")/echproxy）" || echo "不装")"
  log "[dry-run] systemd: $([[ $NO_START -eq 0 ]] && echo "安装并启动" || echo "只安装不启动")"
  log "[dry-run] 将执行: clone/pull → make build → 生成 config.json → 安装 systemd 单元"
  exit 0
fi

# 1) 源码
if [[ -d "$DIR/.git" ]]; then
  log "更新已有仓库 $DIR"
  git -C "$DIR" pull --ff-only
else
  log "克隆 $REPO -> $DIR"
  git clone "$REPO" "$DIR"
fi
cd "$DIR"

# 2) 构建
log "构建（前端 + 后端）"
if command -v pnpm >/dev/null 2>&1; then
  make build
else
  log "未找到 pnpm，改用 npm"
  (cd web && npm install && npm run build)
  mkdir -p cmd/mysearch/web/dist
  cp -r web/dist/. cmd/mysearch/web/dist/
  go build -o mysearch ./cmd/mysearch
fi

# 3) 配置
if [[ ! -f config.json ]]; then
  log "生成 config.json"
  cp config.example.json config.json
  chmod 600 config.json
else
  log "保留已有 config.json"
fi

# 4) echproxy（可选）
ECH_DIR="$(dirname "$DIR")/echproxy"
if [[ $WITH_ECH -eq 1 ]]; then
  if [[ -d "$ECH_DIR/.git" ]]; then
    git -C "$ECH_DIR" pull --ff-only
  else
    log "克隆 echproxy -> $ECH_DIR"
    git clone "$ECH_REPO" "$ECH_DIR"
  fi
  (cd "$ECH_DIR" && go build -o run/echproxy ./cmd/echproxy)
  log "echproxy 已构建：$ECH_DIR/run/echproxy"
fi

# 5) systemd
ECH_DIR_ARG=()
[[ $WITH_ECH -eq 1 ]] && ECH_DIR_ARG=(--ech-dir "$ECH_DIR")

if [[ $NO_START -eq 0 ]]; then
  log "安装并启动 systemd user 单元"
  ./deploy/scripts/install-systemd.sh --dir "$DIR" "${ECH_DIR_ARG[@]}"
else
  ./deploy/scripts/install-systemd.sh --dir "$DIR" "${ECH_DIR_ARG[@]}" --no-start
fi

# 6) moli 提示
if ! command -v moli >/dev/null 2>&1; then
  cat <<'EOF'

==> 浏览器类搜索源（百度/Bing/SearXNG/360/…）需要 moli：
    https://github.com/lexmount/moli/releases 下载对应架构二进制
    sudo install -m755 moli-<ver>-<arch> /usr/local/bin/moli
    （国内源可直连；境外被封站另需 echproxy，见 docs/部署指南.md）

EOF
fi

if [[ $DRY_RUN -eq 1 ]]; then
  log "[dry-run] 到此为止，未实际改动系统"
fi

log "完成。访问 http://127.0.0.1:8788"
