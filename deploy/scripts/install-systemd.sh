#!/usr/bin/env bash
# 安装 mysearch / echproxy 的 systemd user 单元（无需 root，--user 级别）
#
#   ./deploy/scripts/install-systemd.sh                     # 默认 ~/mysearch 与 ~/echproxy
#   ./deploy/scripts/install-systemd.sh --dir ~/app         # mysearch 在别的目录
#   ./deploy/scripts/install-systemd.sh --ech-dir ~/proxy   # echproxy 在别的目录
#   ./deploy/scripts/install-systemd.sh --no-start          # 只安装不启动
#
# 前置：
#   mysearch 二进制：<mysearch-dir>/mysearch（配置 <mysearch-dir>/config.json）
#   echproxy 二进制：<ech-dir>/run/echproxy（CA <ech-dir>/run/ca.pem）
#   echproxy 目录不存在时自动跳过该单元。
set -euo pipefail

NO_START=0
MYSEARCH_DIR="$HOME/mysearch"
ECH_DIR="$HOME/echproxy"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-start) NO_START=1; shift ;;
    --dir) MYSEARCH_DIR="$2"; shift 2 ;;
    --ech-dir) ECH_DIR="$2"; shift 2 ;;
    *) echo "未知参数: $1" >&2; exit 1 ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
UNIT_DIR="$REPO_ROOT/deploy/systemd"
USER_UNIT_DIR="$HOME/.config/systemd/user"

mkdir -p "$USER_UNIT_DIR"

install_unit() {
  local unit="$1"; shift
  local src="$UNIT_DIR/$unit.service"
  [[ -f "$src" ]] || { echo "找不到 $src" >&2; exit 1; }
  # %i → 当前用户名；@PLACEHOLDER@ → 实际目录
  sed -e "s/%i/$(id -un)/g" \
      -e "s|@MYSEARCH_DIR@|$MYSEARCH_DIR|g" \
      -e "s|@ECH_DIR@|$ECH_DIR|g" \
      "$src" > "$USER_UNIT_DIR/$unit.service"
  echo "==> installed $USER_UNIT_DIR/$unit.service"
}

install_unit mysearch
if [[ -x "$ECH_DIR/run/echproxy" ]]; then
  install_unit echproxy
else
  echo "==> 跳过 echproxy（$ECH_DIR/run/echproxy 不存在）"
  rm -f "$USER_UNIT_DIR/echproxy.service"
fi

systemctl --user daemon-reload

if [[ $NO_START -eq 0 ]]; then
  units=(mysearch)
  [[ -x "$ECH_DIR/run/echproxy" ]] && units+=(echproxy)
  for unit in "${units[@]}"; do
    systemctl --user enable --now "$unit.service"
    echo "==> $unit: $(systemctl --user is-active "$unit.service")"
  done
  echo
  echo "查看日志: journalctl --user -u mysearch -f"
else
  echo "（未启动）手动启动: systemctl --user start ${units[*]:-mysearch}"
fi
