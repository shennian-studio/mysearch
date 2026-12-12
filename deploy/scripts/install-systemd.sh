#!/usr/bin/env bash
# 安装 mysearch / echproxy 的 systemd user 单元（无需 root，--user 级别）
#
#   ./deploy/scripts/install-systemd.sh              # 安装并启动
#   ./deploy/scripts/install-systemd.sh --no-start   # 只安装不启动
#
# 前置：
#   mysearch 二进制：~/mysearch/mysearch（配置 ~/mysearch/config.json）
#   echproxy 二进制：~/echproxy/run/echproxy（CA ~/echproxy/run/ca.pem）
set -euo pipefail

NO_START=0
[[ "${1:-}" == "--no-start" ]] && NO_START=1

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
UNIT_DIR="$REPO_ROOT/deploy/systemd"
USER_UNIT_DIR="$HOME/.config/systemd/user"

mkdir -p "$USER_UNIT_DIR"
for unit in mysearch echproxy; do
  src="$UNIT_DIR/$unit.service"
  [[ -f "$src" ]] || { echo "找不到 $src" >&2; exit 1; }
  # %i 占位符在 user 单元里替换为当前用户名
  sed "s/%i/$(id -un)/g" "$src" > "$USER_UNIT_DIR/$unit.service"
  echo "==> installed $USER_UNIT_DIR/$unit.service"
  systemctl --user daemon-reload
done

if [[ $NO_START -eq 0 ]]; then
  for unit in mysearch echproxy; do
    systemctl --user enable --now "$unit.service"
    echo "==> $unit: $(systemctl --user is-active "$unit.service")"
  done
  echo
  echo "查看日志: journalctl --user -u mysearch -f"
else
  echo "（未启动）手动启动: systemctl --user start mysearch echproxy"
fi
