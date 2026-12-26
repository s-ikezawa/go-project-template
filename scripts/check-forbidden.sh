#!/usr/bin/env bash
# golangci-lint では止められない書き方を、Go のファイルの文字列から探して止める。
# 文字列リテラルの中でも落とす。書き方を1つずつ見分けるより、単純で漏れにくい。
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

found=0

list=$(scripts/go-files.sh)
files=()
while IFS= read -r file; do
	if [[ -n "$file" ]]; then files+=("$file"); fi
done <<<"$list"

# 検査するファイルから探す。終了コードは grep と同じで、0 があった、1 がなかった、2 以上が失敗
search() {
	if ((${#files[@]} == 0)); then return 1; fi
	grep -HnaE "$@" -- "${files[@]}"
}

# 使い方: forbid [grep のオプション] パターン 直し方
forbid() {
	local message=${*: -1}
	# 失敗を「なかった」と取り違えない
	local status=0
	search "${@:1:$#-1}" || status=$?
	case "$status" in
	0)
		printf '\n%s\n\n' "$message" >&2
		found=1
		;;
	1) ;;
	*)
		echo "禁止した書き方の検査を実行できませんでした（grep の終了コード: ${status}）" >&2
		exit 1
		;;
	esac
}

# lint の指摘を黙らせるコメント。理由があっても禁止する。
# nolintlint では守りきれない。「//nolint:errcheck,nolintlint」で nolintlint 自身を黙らせられる。
# //lint: は unused を、//exhaustive は exhaustive を、#nosec と gosec:disable は gosec を、
# revive:disable は revive を、gocognit:ignore は gocognit を、
# bodyclose:handled は bodyclose を、@contextcheck は contextcheck を黙らせる。
# 有効な linter のソースを調べて並べた。linter を足すときや版を上げるときは、新しい書き方がないかを確かめる
forbid -i 'nolint|//lint:|//exhaustive|#nosec|gosec:disable|revive:disable|gocognit:ignore|bodyclose:handled|@contextcheck' \
	'lint を黙らせるコメントは使えません。指摘されたコードを直してください。
本当に例外が必要なときは、自分で除外を足さず、理由を添えて人間に相談してください。
例外は .golangci.yml の linters.exclusions.rules に、パスと linter を絞って書きます。'

# 生成コードの目印。.golangci.yml で generated: disable にしても、revive、unused、ineffassign、unparam、
# staticcheck の一部は、自分で目印を見つけてそのファイルを飛ばす。スクリプトは modules/<名前>/internal/gen を見ない
forbid '(//|/\*).*(Code generated|DO NOT EDIT|Created by cgo)' \
	'生成コードの目印は modules/<名前>/internal/gen の外では使えません。検査の一部が動かなくなります。
手で書いたコードなら目印を消し、道具が生成したコードなら modules/<名前>/internal/gen に出力してください。'

# errcheck は関数の戻り値だけを見るので、受け取ったあとに捨てる書き方は通ってしまう
forbid '_ = (err|[A-Za-z0-9]*Err)[0-9]*([^A-Za-z0-9_]|$)' \
	'_ = err でエラーを捨てられません。返すか、記録するか、処理してください。'

# インポートせずに、ほかのパッケージの関数を呼べてしまう
forbid '^//go:linkname' \
	'//go:linkname は使えません。モジュールの境界を越えてしまいます。必要な機能は、インターフェースで受け取ってください。'

# godox は小文字も見るので、「// Todo は、やることの1件」という説明まで落とす。大文字だけを見る。
# コメントの先頭か、区切りの記号が続くものに限る。「// TODOリストを返す」のような説明は通す
forbid '(//|/\*)([[:space:]]*(TODO|FIXME|HACK|XXX)([[:space:]:(]|：|、|。|（|$)|.*[^A-Za-z0-9_.](TODO|FIXME|HACK|XXX)(:|：|\(|（))' \
	'TODO などのコメントは残せません。今終わらせるか、残すことを人間に伝えて、コメントは消してください。'

# golangci-lint は、ほかの形式の設定ファイルがあると、.golangci.yml より先に読む
for config in .golangci.yaml .golangci.toml .golangci.json; do
	if [[ -e "$config" ]]; then
		printf '%s\n\n%s\n\n' "$config" 'この設定ファイルがあると .golangci.yml が使われません。消して、.golangci.yml にまとめてください。' >&2
		found=1
	fi
done

# ルートで動かす golangci-lint と go test は、入れ子のモジュールを見ない。見なかったことも知らせない
nested=$(find . \( -path ./.git -o -path ./.claude -o -path ./vendor -o -name testdata \) -prune -o -name go.mod ! -path ./go.mod -print)
if [[ -n "$nested" ]]; then
	printf '%s\n\n%s\n\n' "$nested" '入れ子の go.mod は置けません。その下のコードが、検査もテストもされなくなります。1つのモジュールにまとめてください。' >&2
	found=1
fi

# 使えるタグ以外の付いたファイルは、検査されずに通る。タグを増やすときは .golangci.yml の build-tags にも足す
tags='integration|unix|linux|darwin|windows|freebsd|amd64|arm64|cgo'
status=0
constraints=$(search '^[[:space:]]*//(go:build|[[:space:]]*\+build)') || status=$?
if ((status > 1)); then
	echo "ビルドタグの検査を実行できませんでした（grep の終了コード: ${status}）" >&2
	exit 1
fi
# 使えるタグだけの行を除き、残りを違反とする。!integration は、検査のときに外れるので使えない
bad=$(grep -vE "://go:build [ ()!&|]*(($tags)[ ()!&|]*)+\$" <<<"$constraints" || true)
bad+=$(grep -E '![ (]*integration' <<<"$constraints" || true)
if [[ -n "$bad" ]]; then
	printf '%s\n\n%s\n\n' "$bad" "このビルドタグを付けたファイルは検査されません。時間のかかるテストや外部のサービスが要るテストには //go:build integration を使ってください。
道具として動かすコードは、ignore を付けずに cmd/ に置いてください。使えるタグ: ${tags//|/、}" >&2
	found=1
fi

# Go は、名前の終わりが _ios や _js などのファイルを、別の OS・CPU 用と見て使わない。上で使えるタグの分は除く
# 一覧は Go のソースの internal/syslist から取った
other_os='aix|android|dragonfly|hurd|illumos|ios|js|nacl|netbsd|openbsd|plan9|solaris|wasip1|zos'
other_arch='386|amd64p32|arm|armbe|arm64be|loong64|mips|mipsle|mips64|mips64le|mips64p32|mips64p32le|ppc|ppc64|ppc64le|riscv|riscv64|s390|s390x|sparc|sparc64|wasm'
named=$(grep -E "_($other_os|$other_arch|($other_os)_(amd64|arm64))(_test)?\\.go\$" <<<"$list" || true)
if [[ -n "$named" ]]; then
	printf '%s\n\n%s\n\n' "$named" 'このファイル名は、別の OS・CPU 用と見なされ、検査もテストもされません。末尾の語を変えてください（例: push_ios.go → ios_push.go）。' >&2
	found=1
fi

# テストを動かさずに成功と見せる書き方。
# - TestMain が m.Run を呼ばないか、os.Exit(0) で終わると、失敗するテストがあっても ok と出る
# - 名前が _test.go で終わらないファイルのテストは動かない
status=0
found_tests=$(search 'os\.Exit\(0\)|^func (TestMain\([A-Za-z_]+ \*testing\.M\)|(Test|Fuzz|Benchmark)[A-Za-z0-9_]*\([a-z]+ \*testing\.[TFB]\) *\{)') || status=$?
if ((status > 1)); then
	echo "テストの検査を実行できませんでした（grep の終了コード: ${status}）" >&2
	exit 1
fi
while IFS= read -r line; do
	file=${line%%:*}
	if [[ -z "$line" ]]; then
		continue
	elif [[ "$line" == *'os.Exit(0)'* ]]; then
		if [[ "$file" == *_test.go ]]; then
			printf '%s\n\n%s\n\n' "$line" 'テストを os.Exit(0) で終わらせると、失敗が隠れます。TestMain では m.Run() を呼ぶだけにし、子プロセスとして動かすテストは return で終わらせてください。' >&2
			found=1
		fi
	elif [[ "$file" != *_test.go ]]; then
		printf '%s\n\n%s\n\n' "$line" 'このテストは動きません。ファイルの名前を _test.go で終わらせてください。' >&2
		found=1
	elif [[ "$line" == *TestMain* ]]; then
		# m.Run() を呼ぶか、goleak.VerifyTestMain(m) のように m を渡していればよい
		m=${line#*TestMain(}
		m=${m%% *}
		if ! grep -qE "(^|[^A-Za-z0-9_.])$m\.Run\(\)|[(,] *$m *[,)]" "$file"; then
			printf '%s\n\n%s\n\n' "$line" 'TestMain が m.Run() を呼んでいないので、テストが1つも動きません。' >&2
			found=1
		fi
	fi
done <<<"$found_tests"

# modules/<名前>/internal/gen は検査しないので、手で書いたコードを置かせない。目印は、Go が決めている生成コードの書き方
for gen in modules/*/internal/gen; do
	if [[ ! -d "$gen" ]]; then continue; fi
	status=0
	handwritten=$(find "$gen" -name '*.go' ! -type d -exec sh -c '
		for file; do grep -qE "^// Code generated .* DO NOT EDIT\.[[:space:]]*$" "$file" || printf "%s\n" "$file"; done
	' sh {} +) || status=$?
	if ((status != 0)); then
		echo "$gen の検査を実行できませんでした（find の終了コード: ${status}）" >&2
		exit 1
	fi
	if [[ -n "$handwritten" ]]; then
		printf '%s\n\n%s\n\n' "$handwritten" "$gen には、道具が生成したコードだけを置けます。手で書いたコードは、ほかのフォルダへ移してください。" >&2
		found=1
	fi
done

exit "$found"
