#!/usr/bin/env bash
# 構成の規則が効いていることを、わざと破ったコードで確かめる。落ちるはずのコードが1つでも通れば失敗する。
# 正しいコードを誤って止めないことも確かめる。
# 規則を緩めたときや、道具の版を上げて動きが変わったときに見つかる。
#
# - testdata/arch/layers  .go-arch-lint.yml が止めるもの
# - testdata/arch/std     .golangci.yml が止めるもの
#   bad_call_*.go は、インポートではなく呼び出しの違反。落ちる行の末尾に「// want 出るはずの文」と書く
#   ok*.go は、止まってはいけないコード。1件でも指摘が出たら失敗する
# そのほかの bad*.go には、違反するインポートを1つだけ書く。MODULE は、go.mod のモジュール名に置き換わる。
# adapter とモジュールをインポートする違反は、今あるものから作るので、足しても書き足さなくてよい。
# モジュールの中身の規則は、どのモジュールにも同じものが効くので、zz_sample という架空のモジュールで確かめる
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
root=$PWD

# 親のフォルダに go.work があると、ほかのモジュールの名前が返る
export GOWORK=off
module=$(go list -m)
tmp=$(mktemp -d)
# 最後まで進んだときだけ成功にする。macOS の bash 3.2 は、変数の間違いなどで途中で終わっても、trap があると成功を返す
status=1
trap 'rm -rf "$tmp"; exit "$status"' EXIT

cp -R testdata/arch/layers testdata/arch/std "$tmp/"
cp go.mod .go-arch-lint.yml "$tmp/layers/"
cp go.mod .golangci.yml "$tmp/std/"
# ないと、外部のライブラリをインポートする違反を読み込めず、depguard が1件も指摘しない
if [[ -f go.sum ]]; then cp go.sum "$tmp/std/"; fi

# 使わなくなった外部のライブラリの違反は、読み込めないので外す。残すと、depguard がほかの違反も指摘しなくなる
while IFS= read -r file; do
	import=$(sed -n 's/^import _ "\(.*\)"$/\1/p' "$file")
	if [[ "${import%%/*}" == *.* ]] && ! go list "$import" >/dev/null 2>&1; then
		echo "go.mod にないので確かめません: ${file#"$tmp"/std/}（${import}）"
		rm "$file"
	fi
done < <(find "$tmp/std" -name '*.go')

# フォルダがないと、その component もないと見なされ、規則を緩めてもインポートが止まってしまう
inside=modules/zz_sample/internal
mkdir -p "$tmp/layers/cmd/app" "$tmp/layers/$inside/gen/db"

# 使い方: violate フォルダ インポートするフォルダ
violate() {
	local name=${2//\//_}
	for file in "bad_$name.go" "bad_${name}_test.go"; do
		printf 'package bad\n\nimport _ "MODULE/%s"\n' "$2" >"$tmp/layers/$1/$file"
	done
}

adapters=()
while IFS= read -r dir; do
	if [[ -n "$dir" ]]; then adapters+=("$inside/adapter/$dir"); fi
done < <(for dir in modules/*/internal/adapter/*/*/; do
	if [[ -d "$dir" && "$dir" != */testdata/* ]]; then echo "${dir#modules/*/internal/adapter/}"; fi
done | sed 's|/$||' | sort -u)
modules=()
for dir in modules/*/; do
	if [[ -d "$dir" && "$dir" != */testdata/* ]]; then modules+=("${dir%/}"); fi
done
shared=()
for dir in shared/*/; do
	if [[ -d "$dir" && "$dir" != */testdata/* ]]; then shared+=("${dir%/}"); fi
done

for dir in "$inside/domain" "$inside/usecase" "$inside/gen/bad" ${adapters[@]+"${adapters[@]}"} ${shared[@]+"${shared[@]}"} ${modules[@]+"${modules[@]}"}; do
	mkdir -p "$tmp/layers/$dir"
done
for from in ${adapters[@]+"${adapters[@]}"} ${shared[@]+"${shared[@]}"} ${modules[@]+"${modules[@]}"}; do violate "$from" cmd/app; done
for to in ${adapters[@]+"${adapters[@]}"}; do
	for from in "$inside/domain" "$inside/usecase" "$inside/gen/bad" "${adapters[@]}"; do
		if [[ "$from" != "$to" ]]; then violate "$from" "$to"; fi
	done
done
# ほかのモジュールの入り口は、どこからもインポートできない
for to in ${modules[@]+"${modules[@]}"}; do
	for from in "$inside/domain" "$inside/usecase" "$inside/gen/bad" ${adapters[@]+"${adapters[@]}"} ${shared[@]+"${shared[@]}"} "${modules[@]}"; do
		if [[ "$from" != "$to" ]]; then violate "$from" "$to"; fi
	done
done
for to in ${shared[@]+"${shared[@]}"}; do
	for from in "$inside/domain" "$inside/usecase" "$inside/gen/bad"; do violate "$from" "$to"; done
done
if [[ -d shared/httpserver ]]; then
	for from in ${adapters[@]+"${adapters[@]}"}; do
		if [[ "$from" != */controller/* ]]; then violate "$from" shared/httpserver; fi
	done
fi

find "$tmp" -name '*.go' -exec env MODULE="$module" perl -pi -e 's/\bMODULE\b/$ENV{MODULE}/' {} +

# ほかのモジュールを、testdata の下のパッケージを通して使う違反。go-arch-lint では止まらない
deps=$tmp/deps
mkdir -p "$deps/modules/one/testdata/bridge" "$deps/modules/two"
printf 'module example.com/deps\n' >"$deps/go.mod"
printf 'package two\n' >"$deps/modules/two/two.go"
printf 'package bridge\n\nimport _ "example.com/deps/modules/two"\n' >"$deps/modules/one/testdata/bridge/bridge.go"
# 今の OS では使わないファイルだけのパッケージや、cgo も、正しいコードとして通す
printf '//go:build someday\n\npackage one\n\n/*\nconst int x = 1;\n*/\nimport "C"\n\nimport _ "example.com/deps/modules/one/sub"\n' >"$deps/modules/one/one.go"
if ! scripts/check-module-deps.sh "$deps"; then
	echo 'check-module-deps.sh が、正しいコードを止めました' >&2
	exit 1
fi
deps_fail() {
	printf '%spackage one\n\nimport _ "example.com/deps/%s"\n' "$2" "$3" >"$deps/modules/one/$1"
	if scripts/check-module-deps.sh "$deps" 2>/dev/null; then
		echo "check-module-deps.sh を、違反が通りました: $1 → $3" >&2
		exit 1
	fi
	rm "$deps/modules/one/$1"
}
deps_fail one_test.go '' modules/one/testdata/bridge
deps_fail one_tag.go $'//go:build someday\n\n' modules/two
deps_fail one_link.go '' other/two
deps_fail one_comment.go $'/*\n */' modules/two

# 指摘の件数を省かせない。終了コードは、違反があるので必ず失敗になる。落ちた理由は、下で1件ずつ確かめる
layers=$(cd "$tmp/layers" && go-arch-lint check --output-color=false --max-warnings 32768 2>&1) || true
# --enable-only は付けない。付けると、.golangci.yml で depguard を外しても気づけない
std=$(cd "$tmp/std" && golangci-lint run --output.text.print-issued-lines=false 2>&1) || true

# 「フォルダ/パス インポート」の形にそろえ、書いた違反と、止まった違反を1回で比べる。1件ずつ grep すると、adapter が増えたときに遅い
find "$tmp/layers" "$tmp/std" -name 'bad*.go' ! -name 'bad_call_*' -exec awk -v root="$tmp/" '
	/^import _ "/ { split($0, part, "\""); print substr(FILENAME, length(root) + 1), part[2] }
' {} + >"$tmp/want"
{
	# どの component にも入らないファイルは、インポートが何でも落ちる
	while IFS= read -r path; do
		grep -F -- "layers/$path " "$tmp/want" || true
	done < <(sed -n 's|.*File /\(.*\) not attached to any component.*|\1|p' <<<"$layers")
	sed -n "s|.*shouldn't depend on \([^ ]*\) in .*/layers/\([^:]*\):.*|layers/\2 \1|p" <<<"$layers"
	sed -n "s|^\([^:]*\):3:8: import '\([^']*\)' is not allowed from list.*|std/\1 \2|p" <<<"$std"
} >"$tmp/got"
passed=$(LC_ALL=C comm -23 <(LC_ALL=C sort -u "$tmp/want") <(LC_ALL=C sort -u "$tmp/got"))
count=$(wc -l <"$tmp/want")
if ((count != $(find "$tmp/layers" "$tmp/std" -name 'bad*.go' ! -name 'bad_call_*' | wc -l))); then
	echo 'testdata/arch の bad*.go は、3行目に import _ "..." を1つだけ書いてください' >&2
	exit 1
fi

while IFS= read -r file; do
	count=$((count + 1))
	path=${file#"$tmp"/std/}
	want=$(grep -n '// want ' "$file" || true)
	found=$(grep -F -- "${want##*// want }" <<<"$std" || true)
	if [[ -z "$want" || $'\n'"$found" != *$'\n'"$path:${want%%:*}:"* ]]; then passed+=$'\n'"std/$path"; fi
done < <(find "$tmp/std" -name 'bad_call_*.go' | sort)

# 正しいコードが止まると、規則を緩めたくなる
stopped=$(grep -E '^([^:]*/)?ok[^/:]*\.go:' <<<"$std" || true)
if [[ -n "$stopped" ]]; then
	printf '%s\n\n%s\n' "$stopped" '正しいコード（testdata/arch/std の ok*.go）が止まりました。.golangci.yml の例外を確かめてください。' >&2
	exit 1
fi

if ((count == 0)); then
	echo "確かめる違反が1つもありません: $root/testdata/arch" >&2
	exit 1
fi
if [[ -n "$passed" ]]; then
	sed -n 's/^[^/]*\/\([^ ]*\) \{0,1\}\(.*\)$/止まるはずの違反が通りました: \1 \2/p' <<<"$passed" >&2
	printf '\n%s\n\n' '構成の規則が効いていません。.go-arch-lint.yml か .golangci.yml を緩めたなら、元に戻してください。
違反のコードを読み込めなかったときも、ここに来ます。次に、道具の出力から、正しく止まった分を除いて出します。' >&2
	grep -vE "shouldn't depend on|not attached to any component|is not allowed from list|/bad_call_[^:]*:|^\* |^[0-9]+ issues" <<<"$layers"$'\n'"$std" >&2 || true
	exit 1
fi
echo "構成の規則: わざと破った ${count} 件が、すべて止まりました"
status=0
