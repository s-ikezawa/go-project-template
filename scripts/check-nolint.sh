#!/usr/bin/env bash
# lint の指摘を黙らせる //nolint を、理由があっても禁止する。
#
# nolintlint では守りきれない。「//nolint:errcheck,nolintlint」で nolintlint 自身を黙らせられ、
# 「//nolint:errcheck,all // x」は require-specific をすり抜ける。書き方を1つずつ追わず、
# Go のファイルに nolint という文字列があれば、文字列リテラルの中でも落とす。
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# grep の終了コードは、0 があった、1 がなかった、2 以上が失敗。失敗を「なかった」と取り違えない
status=0
grep -rnia --include='*.go' 'nolint' . || status=$?

case "$status" in
0)
	cat >&2 <<'MSG'

//nolint は使えません。指摘されたコードを直してください。
本当に例外が必要なときは、自分で除外を足さず、理由を添えて人間に相談してください。
例外は .golangci.yml の linters.exclusions.rules に、パスと linter を絞って書きます。
MSG
	exit 1
	;;
1) exit 0 ;;
*)
	echo "nolint の検査を実行できませんでした（grep の終了コード: ${status}）" >&2
	exit 1
	;;
esac
