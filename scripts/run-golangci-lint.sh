#!/usr/bin/env bash
# golangci-lint を動かす。Go のファイルが1つもないときだけ、検査せずに成功とする。
#
# golangci-lint は Go のファイルがないと終了コード 5 で落ちる。作ったばかりのプロジェクトで
# フックや CI が落ちないようにする。終了コード 5 を成功に読み替えると、ファイルがあるのに
# 検査されなかった場合まで通るので、ファイルの有無を自分で確かめる。
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

files=$(find . -name .git -prune -o -name '*.go' -print)
if [[ -z "$files" ]]; then
	echo "Go のファイルがないので、golangci-lint は動かしません"
	exit 0
fi

golangci-lint run
