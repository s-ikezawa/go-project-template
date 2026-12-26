#!/usr/bin/env bash
# モジュール名を変え、Go のファイルのインポートと、depguard の許可リストにあるホスト名も合わせる。
# 使い方: scripts/rename-module.sh github.com/<owner>/<repo>
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

if (($# != 1)) || [[ "$1" != ?*.?*/?* ]]; then
	echo "使い方: scripts/rename-module.sh github.com/<owner>/<repo>" >&2
	exit 2
fi

# 親のフォルダに go.work があると、ほかのモジュールの名前が返る
export GOWORK=off
OLD=$(go list -m)
NEW=$1
export OLD NEW
go mod edit -module "$NEW"

files=$(scripts/go-files.sh)
# 生成コードは検査しないので一覧にないが、名前は変える。生成の設定に名前が書いてあれば、それは手で直す
for gen in modules/*/internal/gen; do
	if [[ -d "$gen" ]]; then files+=$'\n'$(find "$gen" -name '*.go' ! -type d); fi
done
while IFS= read -r file; do
	# 名前が途中まで同じ、別のモジュールは変えない
	if [[ -n "$file" ]]; then perl -pi -e 's{"\Q$ENV{OLD}\E(?=["/])}{"$ENV{NEW}}g' "$file"; fi
done <<<"$files"

export OLD_HOST=${OLD%%/*} NEW_HOST=${NEW%%/*}
perl -pi -e 's{^(\s*- )\Q$ENV{OLD_HOST}\E/$}{$1$ENV{NEW_HOST}/}' .golangci.yml

# 名前が変わると、インポートの並び順も変わる
golangci-lint fmt
echo "モジュール名を変えました: $OLD → $NEW"
