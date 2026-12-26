#!/usr/bin/env bash
# モジュールが、ほかのモジュールを使っていないことを確かめる。
# 使い方: scripts/check-module-deps.sh [調べるフォルダ]
#
# go-arch-lint は testdata の下を調べないのに、Go はそこのパッケージもインポートできる。そこを通すと、ほかのモジュールを
# 使えてしまう。検査されない場所へのインポートをすべて禁止すると、間接に使う道もなくなる。
#
# go list ではなく、ファイルのインポートを直接読む。go list は、今の OS、CPU、ビルドタグで使うファイルしか見ない。
# 条件を変えて何度も動かすと、cgo や特定の OS だけの正しいパッケージで落ちる
set -euo pipefail

cd "${1:-"$(dirname "${BASH_SOURCE[0]}")/.."}"

folders=()
for dir in cmd modules shared; do
	if [[ -d "$dir" ]]; then folders+=("$dir"); fi
done
if ((${#folders[@]} == 0)); then exit 0; fi

# リンクを通すと、同じコードが別の名前のパッケージになり、どのモジュールのものか見分けられない
links=$(find "${folders[@]}" -type l | while IFS= read -r link; do
	if [[ -d "$link" || "$link" == *.go ]]; then echo "$link"; fi
done)
if [[ -n "$links" ]]; then
	printf '%s\n\n%s\n' "$links" 'cmd、modules、shared には、フォルダと Go のファイルへのシンボリックリンクを置けません。ほかのモジュールのコードを使えてしまいます。' >&2
	exit 1
fi

# 親のフォルダに go.work があると、ほかのモジュールの名前が返る
module=$(GOWORK=off go list -m)
# インポートは、最初の宣言より前にしか書けない。そこにある、このリポジトリのパッケージの名前を集める
found=$(find "${folders[@]}" -name testdata -prune -o -name '*.go' ! -type d -exec awk -v prefix="$module/" '
	FNR == 1 { header = 1; comment = 0; split(FILENAME, file, "/") }
	!header { next }
	comment { if (/\*\//) comment = 0; next }
	/^[[:space:]]*\/\// { next }
	/^[[:space:]]*\/\*/ { if (!/\*\//) { comment = 1; next } }
	/^(func|var|const|type)[[:space:](]/ { header = 0; next }
	{
		line = $0
		while (match(line, /"[^"]*"|`[^`]*`/)) {
			path = substr(line, RSTART + 1, RLENGTH - 2)
			line = substr(line, RSTART + RLENGTH)
			if (index(path, prefix) != 1) continue
			path = substr(path, length(prefix) + 1)
			split(path, to, "/")
			if (path !~ /^(cmd|modules|shared)\// || path ~ /\/(testdata|[._][^\/]*)(\/|$)/)
				print "検査されない場所: " FILENAME " → " path
			else if (to[1] == "modules" && file[1] != "cmd" && (file[1] != "modules" || file[2] != to[2]))
				print "ほかのモジュール: " FILENAME " → " path
		}
	}
' {} +)
if [[ -n "$found" ]]; then
	printf '%s\n\n%s\n' "$found" '- ほかのモジュール: 必要な機能を usecase のインターフェースで決め、cmd でつないでください。shared は、どのモジュールも使えません。
- 検査されない場所: testdata や、名前が . か _ で始まるフォルダのパッケージはインポートできません。テスト用の部品は _test.go か storetest に、
  ほかは README の「フォルダの構成」にある場所に置いてください。' >&2
	exit 1
fi
