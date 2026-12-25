#!/usr/bin/env bash
# Claude Code のフックが検査するフォルダを出す。
#
# 途中で別の作業ツリーに移っても、CLAUDE_PROJECT_DIR は元のままになる。フックは今いるフォルダで動くので、
# そこが同じリポジトリの作業ツリーなら、そちらを選ぶ。
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)

common_dir() {
	git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null
}

here=$(git rev-parse --show-toplevel 2>/dev/null) || here=$root
if [[ "$(common_dir "$here")" != "$(common_dir "$root")" ]]; then
	here=$root
fi
printf '%s\n' "$here"
