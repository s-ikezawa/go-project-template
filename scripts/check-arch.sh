#!/usr/bin/env bash
# フォルダの構成と、フォルダどうしのインポートを検査する。規則は .go-arch-lint.yml にある。
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# go-arch-lint は、除くファイルを絶対パスで見分ける。ここが testdata の下だと、全部が除かれて成功になる
if [[ "$PWD/" == */testdata/* ]]; then
	echo "testdata という名前のフォルダの下では、構成を検査できません。リポジトリをほかの場所に移してください: $PWD" >&2
	exit 1
fi

go-arch-lint check --output-color=false
