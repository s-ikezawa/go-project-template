#!/usr/bin/env bash
# 構成の規則が効いていることを、わざと破ったコードで確かめる。落ちるはずのコードが1つでも通れば失敗する。
# 規則を緩めたときや、道具の版を上げて動きが変わったときに見つかる。
#
# - testdata/arch/layers  .go-arch-lint.yml が止めるもの
# - testdata/arch/std     .golangci.yml が止めるもの
#   bad_call_*.go は、インポートではなく呼び出しの違反。落ちる行の末尾に「// want 出るはずの文」と書く
# そのほかの bad*.go には、違反するインポートを1つだけ書く。MODULE は、go.mod のモジュール名に置き換わる。
# adapter をインポートする違反は、今ある adapter から作るので、adapter を足しても書き足さなくてよい
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
root=$PWD

module=$(go list -m)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cp -R testdata/arch/layers testdata/arch/std "$tmp/"
cp go.mod .go-arch-lint.yml "$tmp/layers/"
cp go.mod .golangci.yml "$tmp/std/"
# ないと、外部のライブラリをインポートする違反を読み込めず、depguard が1件も指摘しない
if [[ -f go.sum ]]; then cp go.sum "$tmp/std/"; fi

# 使わなくなった外部のライブラリの違反は、読み込めないので外す。残すと、depguard がほかの違反も指摘しなくなる
while IFS= read -r file; do
	import=$(sed -n 's/^import _ "\(.*\)"$/\1/p' "$file")
	if [[ "${import%%/*}" == *.* ]] && ! go list "$import" >/dev/null 2>&1; then rm "$file"; fi
done < <(find "$tmp/std" -name '*.go')

# フォルダがないと、その component もないと見なされ、規則を緩めてもインポートが止まってしまう
mkdir -p "$tmp/layers/cmd/app" "$tmp/layers/internal/gen/db"

# 使い方: violate フォルダ ファイル名 インポートするフォルダ
violate() {
	mkdir -p "$tmp/layers/$1"
	printf 'package bad\n\nimport _ "MODULE/%s"\n' "$3" >"$tmp/layers/$1/$2"
}

adapters=()
for dir in internal/adapter/*/*/; do
	if [[ -d "$dir" && "$dir" != */testdata/* ]]; then adapters+=("${dir%/}"); fi
done
for from in ${adapters[@]+"${adapters[@]}"}; do violate "$from" bad_cmd.go cmd/app; done
for to in ${adapters[@]+"${adapters[@]}"}; do
	name=$(tr / _ <<<"${to#internal/adapter/}")
	mkdir -p "$tmp/layers/$to"
	violate internal/gen/bad "bad_$name.go" "$to"
	for from in internal/domain internal/usecase "${adapters[@]}"; do
		if [[ "$from" != "$to" ]]; then
			violate "$from" "bad_$name.go" "$to"
			violate "$from" "bad_${name}_test.go" "$to"
		fi
	done
done

find "$tmp" -name '*.go' -exec env MODULE="$module" perl -pi -e 's/\bMODULE\b/$ENV{MODULE}/' {} +

# 指摘の件数を省かせない。終了コードは、違反があるので必ず失敗になる。落ちた理由は、下で1件ずつ確かめる
layers=$(cd "$tmp/layers" && go-arch-lint check --output-color=false --max-warnings 10000 2>&1) || true
# --enable-only は付けない。付けると、.golangci.yml で depguard を外しても気づけない
std=$(cd "$tmp/std" && golangci-lint run --output.text.print-issued-lines=false 2>&1) || true

failed=0
count=0
while IFS= read -r file; do
	count=$((count + 1))
	path=${file#"$tmp"/*/}
	import=$(sed -n 's/^import _ "\(.*\)"$/\1/p' "$file")
	hit=0
	case "$file" in
	*/bad_call_*.go)
		import=''
		want=$(grep -n '// want ' "$file" || true)
		text=${want##*// want }
		found=$(grep -F -- "$text" <<<"$std" || true)
		if [[ -n "$want" && $'\n'"$found" == *$'\n'"$path:${want%%:*}:"* ]]; then hit=1; fi
		;;
	"$tmp"/std/*)
		if [[ $'\n'"$std" == *$'\n'"$path:3:8: import '$import' is not allowed from list"* ]]; then hit=1; fi
		;;
	*)
		# ほかのファイルへの指摘を取り違えないように、パスの始まりから比べる
		if [[ "$layers" == *"File /$path not attached to any component"* ]]; then hit=1; fi
		found=$(grep -F -- "shouldn't depend on $import in " <<<"$layers" || true)
		if [[ "$found" == *"/layers/$path:"* ]]; then hit=1; fi
		;;
	esac
	if ((hit == 0)); then
		echo "止まるはずの違反が通りました: $path${import:+ が $import をインポート}" >&2
		failed=1
	fi
done < <(find "$tmp/layers" "$tmp/std" -name 'bad*.go' | sort)

if ((count == 0)); then
	echo "確かめる違反が1つもありません: $root/testdata/arch" >&2
	exit 1
fi
if ((failed == 1)); then
	printf '\n%s\n\n' '構成の規則が効いていません。.go-arch-lint.yml か .golangci.yml を緩めたなら、元に戻してください。
違反のコードを読み込めなかったときも、ここに来ます。次に、道具の出力から、正しく止まった分を除いて出します。' >&2
	grep -vE "shouldn't depend on|not attached to any component|is not allowed from list" <<<"$layers"$'\n'"$std" >&2 || true
	exit 1
fi
echo "構成の規則: わざと破った ${count} 件が、すべて止まりました"
