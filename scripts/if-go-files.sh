#!/usr/bin/env bash
# 渡されたコマンドを動かす。Go のファイルが1つもないときだけ、動かさずに成功とする。
# 使い方: scripts/if-go-files.sh golangci-lint run
#
# golangci-lint は Go のファイルがないと終了コード 5 で落ちる。作ったばかりのプロジェクトで
# フックや CI が落ちないようにする。終了コードを成功に読み替えると、ファイルがあるのに
# 検査されなかった場合まで通るので、ファイルの有無を自分で確かめる。
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

files=$(find . \( -name .git -o -name .claude -o -name vendor \) -prune -o -name '*.go' -print)
if [[ -z "$files" ]]; then
	echo "Go のファイルがないので、動かしません: $*"
	exit 0
fi

exec "$@"
