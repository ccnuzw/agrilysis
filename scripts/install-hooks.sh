#!/usr/bin/env bash
# 安装 git 钩子：把 core.hooksPath 指向 scripts/hooks，之后每次提交自动跑 check.sh。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if ! git rev-parse --git-dir >/dev/null 2>&1; then
  echo "当前目录不是 git 仓库，先执行 git init。" >&2
  exit 1
fi

chmod +x scripts/check.sh scripts/hooks/pre-commit
git config core.hooksPath scripts/hooks

echo "已安装 git 钩子：core.hooksPath=scripts/hooks"
echo "之后每次 git commit 都会先跑 scripts/check.sh（按改动选端）。"
echo "钩子报错就修问题，不要用 --no-verify 跳过。"
