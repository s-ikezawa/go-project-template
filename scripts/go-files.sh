#!/usr/bin/env bash
# 検査する Go のファイルを、1行に1つずつ出す。検査するものをここだけで決め、スクリプトどうしのずれをなくす。
#
# 次のものは、go と golangci-lint も見ないので除く。
# - 名前が . か _ で始まるものと、testdata。.claude には別の作業ツリーも入る
# - ルートの vendor。cmd、modules、shared の中の vendor は、check-module-deps.sh が禁止する
# 生成コードの modules/<名前>/internal/gen も除く。生成コードだけが入っていることは、check-forbidden.sh が確かめる
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# find の * は / にも合い、もっと深い場所の gen まで除いてしまうので、シェルで1段だけ広げる
gen=()
for dir in ./modules/*/internal/gen; do
	if [[ -d "$dir" ]]; then gen+=(-o -path "$dir"); fi
done
find . \( -name '.?*' -o -name '_*' -o -name testdata -o -path ./vendor ${gen[@]+"${gen[@]}"} \) -prune -o -name '*.go' ! -type d -print
