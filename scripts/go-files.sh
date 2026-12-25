#!/usr/bin/env bash
# 検査する Go のファイルを、1行に1つずつ出す。検査するものをここだけで決め、スクリプトどうしのずれをなくす。
#
# 次のものは、go と golangci-lint も見ないので除く。
# - 名前が . か _ で始まるものと、testdata。.claude には別の作業ツリーも入る
# - ルートの vendor。ほかの場所の vendor は普通のパッケージなので除かない
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

find . \( -name '.?*' -o -name '_*' -o -name testdata -o -path ./vendor \) -prune -o -name '*.go' ! -type d -print
