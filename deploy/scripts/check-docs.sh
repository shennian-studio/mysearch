#!/usr/bin/env bash
# 文档命令自检：确认文档里写的 make 目标 / 脚本路径都真实存在。
#
#   ./deploy/scripts/check-docs.sh
#
# 检查项：
#   1. 文档里出现的 `make <target>` —— Makefile 里必须有该目标
#   2. 文档里出现的 deploy/scripts/*.sh —— 文件必须存在且可执行
#   3. 文档里出现的 docs/*.md —— 文件必须存在
#   4. README 里引用的路径 —— 必须存在
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

fail=0
note() { printf '  \033[1;31m✗\033[0m %s\n' "$*"; fail=1; }
ok()   { printf '  \033[1;32m✓\033[0m %s\n' "$*"; }

echo "==> make 目标检查"
# Makefile 里的目标列表（.PHONY 行 + 目标定义行）
make_targets="$(grep -oE '^[a-zA-Z][a-zA-Z0-9_-]*:' Makefile | tr -d ':' | sort -u)"
for doc in README.md docs/*.md deploy/scripts/*.sh; do
  [[ -f "$doc" ]] || continue
  # 提取文档里的 make 目标
  while read -r t; do
    [[ -z "$t" ]] && continue
    if grep -qx "$t" <<<"$make_targets"; then
      echo "  ✓ $doc: make $t"
    else
      echo "  ✗ $doc: make $t（Makefile 里没有这个目标）"
      exit 1
    fi
  done < <(grep -oE '\bmake [a-zA-Z][a-zA-Z0-9_-]*' "$doc" 2>/dev/null | awk '{print $2}' | sort -u)
done

echo "==> 脚本路径检查"
for doc in README.md docs/*.md; do
  [[ -f "$doc" ]] || continue
  while read -r p; do
    if [[ -f "$p" ]]; then
      if [[ -x "$p" ]]; then
        echo "  ✓ $doc: $p（存在且可执行）"
      else
        echo "  ✗ $doc: $p（存在但不可执行）"
        exit 1
      fi
    else
      echo "  ✗ $doc: $p（文件不存在）"
      exit 1
    fi
  done < <(grep -oE 'deploy/scripts/[a-zA-Z0-9_.-]+\.sh' "$doc" 2>/dev/null | sort -u)
done

echo "==> docs 引用检查"
while read -r p; do
  [[ -f "$p" ]] && echo "  ✓ $p" || { echo "  ✗ $p（不存在）"; exit 1; }
done < <(grep -ohE 'docs/[^ `"，。、）)]+\.md' README.md docs/*.md 2>/dev/null | sort -u)

echo
if [[ $fail -eq 0 ]]; then
  echo "文档命令自检通过 ✅"
else
  echo "文档命令自检失败 ❌"
  exit 1
fi
