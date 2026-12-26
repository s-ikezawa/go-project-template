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

found=0
# 使い方: reject 見つかったもの 直し方
reject() {
	if [[ -z "$1" ]]; then return; fi
	printf '%s\n\n%s\n\n' "$1" "$2" >&2
	found=1
}

# node_modules の中のリンクは、pnpm などが作る。Go のコードは、下でインポートを禁止する
search() { find "${folders[@]}" -name node_modules -prune -o "$@" -print; }

# リンクを通すと、同じコードが別の名前のパッケージになり、どのモジュールのものか見分けられない
links=$(search -type l | while IFS= read -r link; do
	if [[ -d "$link" || "$link" == *.go ]]; then echo "$link"; fi
done)
reject "$links" 'cmd、modules、shared には、フォルダと Go のファイルへのシンボリックリンクを置けません。ほかのモジュールのコードを使えてしまいます。'

# Go は、vendor という名前のフォルダを特別に扱う。その下は検査されず、中のパッケージもインポートできない
reject "$(search -type d -name vendor)" 'vendor という名前のフォルダは作れません。Go が特別に扱います。仕入先なら supplier のように、別の名前にしてください。'

# どちらも、インポートせずに、ほかのパッケージの関数を呼べてしまう
reject "$(search -name '*.s')" 'アセンブリは使えません。モジュールの境界を越えられます。必要なら、別のリポジトリのライブラリにしてください。'
linknames=$(find "${folders[@]}" -name '*.go' ! -type d -exec awk '/^\/\/go:linkname/ { print FILENAME ":" FNR }' {} +)
reject "$linknames" '//go:linkname は使えません。モジュールの境界を越えられます。必要な機能は、インターフェースで受け取ってください。'

# 親のフォルダに go.work があると、ほかのモジュールの名前が返る
module=$(GOWORK=off go list -m)
# 引用符の中にある、このリポジトリのパッケージの名前をすべて集める。インポートの行だけを見分けようとすると、コメントの
# 書き方などで見落とす。コメントや文字列でも落ちるが、ほかのモジュールの名前を書く用事はない
imports=$(find "${folders[@]}" \( -name testdata -o -name node_modules \) -prune -o -name '*.go' ! -type d -exec awk -v prefix="$module/" '
	FNR == 1 { split(FILENAME, file, "/") }
	index($0, prefix) {
		line = $0
		while (match(line, /["`][^"`]*/)) {
			path = substr(line, RSTART + 1, RLENGTH - 1)
			line = substr(line, RSTART + 1)
			if (index(path, prefix) != 1) continue
			path = substr(path, length(prefix) + 1)
			split(path, to, "/")
			if (path !~ /^(cmd|modules|shared)\// || path ~ /\/(testdata|node_modules|[._][^\/]*)(\/|$)/)
				print "検査されない場所: " FILENAME ":" FNR " → " path
			else if (to[1] == "modules" && file[1] != "cmd" && (file[1] != "modules" || file[2] != to[2]))
				print "ほかのモジュール: " FILENAME ":" FNR " → " path
		}
	}
' {} +)
reject "$imports" '- ほかのモジュール: 必要な機能を usecase のインターフェースで決め、cmd でつないでください。shared は、どのモジュールも使えません。
- 検査されない場所: testdata や、名前が . か _ で始まるフォルダのパッケージはインポートできません。テスト用の部品は _test.go か storetest に、
  ほかは README の「フォルダの構成」にある場所に置いてください。'

exit "$found"
