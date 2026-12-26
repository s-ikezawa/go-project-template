#!/usr/bin/env bash
# モジュールが、ほかのモジュールを使っていないことを、Go が実際に使うパッケージをたどって確かめる。
# 使い方: scripts/check-module-deps.sh [調べるフォルダ]
#
# go-arch-lint は、ファイルに書かれたインポートだけを見る。testdata の下のパッケージは調べないのに、Go はインポートできるので、
# そこを通すと、ほかのモジュールを使えてしまう。ここでは、間接に使うものとテストまで調べる。
# 使うファイルは OS で変わるので、主な OS のそれぞれについて調べる
set -euo pipefail

cd "${1:-"$(dirname "${BASH_SOURCE[0]}")/.."}"

# 親のフォルダに go.work があると、ほかのモジュールの名前が返る
export GOWORK=off

roots=()
for dir in modules shared; do
	if [[ -d "$dir" ]]; then
		roots+=("./$dir/...")
	fi
done
if ((${#roots[@]} == 0)); then exit 0; fi

# リンクを通すと、同じコードが別の名前のパッケージになり、どのモジュールのものか見分けられない
links=$(find . \( -name .git -o -name .claude -o -name node_modules -o -path ./vendor \) -prune -o -type l -print | while IFS= read -r link; do
	if [[ -d "$link" || "$link" == *.go ]]; then echo "$link"; fi
done)
if [[ -n "$links" ]]; then
	printf '%s\n\n%s\n' "$links" 'フォルダと Go のファイルには、シンボリックリンクを使えません。ほかのモジュールのコードを使えてしまいます。' >&2
	exit 1
fi

module=$(go list -m)
# -deps は、間接に使うパッケージもすべて出す。その1つずつについて、直接インポートしているものを見る
deps=$(for os in linux darwin windows; do GOOS=$os go list -deps -test -tags integration -f '{{$from := .ImportPath}}{{range .Imports}}{{$from}}{{"\t"}}{{.}}{{"\n"}}{{end}}' "${roots[@]}" || exit; done)
found=$(awk -F'\t' -v prefix="$module/modules/" '
	# パッケージの名前から、モジュールの名前を取り出す。モジュールでなければ空
	function owner(path) {
		if (index(path, prefix) != 1) return ""
		path = substr(path, length(prefix) + 1)
		sub(/[\/ ].*/, "", path)
		# テストのパッケージは、名前の後ろに付く
		sub(/(_test|\.test)$/, "", path)
		return path
	}
	{ from = owner($1); to = owner($2) }
	to != "" && from != to { print $1 " → " $2 }
' <<<"$deps" | sed 's/ \[[^]]*\]//g' | sort -u)
if [[ -n "$found" ]]; then
	printf '%s\n\n%s\n' "$found" 'ほかのモジュールを使っています。直接インポートしていなくても、途中のパッケージを通して使えば同じです。
必要な機能を usecase のインターフェースで決め、cmd でつないでください。shared は、どのモジュールも使えません。' >&2
	exit 1
fi
