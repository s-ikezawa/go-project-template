#!/usr/bin/env bash
# フォルダの構成と、フォルダどうしのインポートを検査する。規則は .go-arch-lint.yml にある。
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# go-arch-lint は、除くファイルを絶対パスで見分ける。ここが testdata の下だと、全部が除かれて成功になる
if [[ "$PWD/" == */testdata/* ]]; then
	echo "testdata という名前のフォルダの下では、構成を検査できません。リポジトリをほかの場所に移してください: $PWD" >&2
	exit 1
fi

# 設定に書ける場所の形を決める。同じフォルダに2つの component が当たると、go-arch-lint は片方だけを選び、もう片方の規則は
# 黙って効かなくなる。どちらが選ばれるかは、ファイルの数で変わることがある
name='[A-Za-z0-9_.-]+'
shapes="cmd/\*\*|vendor/\*\*|shared/$name|modules/$name|modules/\*/internal/(domain|usecase|gen)/\*\*"
shapes+="|modules/\*/internal/adapter/(controller|repository|gateway)/$name/\*\*"
places=$(tr -d \"\' <.go-arch-lint.yml | sed -n 's/#.*//; s/.*[{ ]in:[[:space:]]*\(.*\)/\1/p' | sed 's/[[:space:]}]*$//; s/^$/in: のあとで改行しています/')
wrong=$(grep -vxE "$shapes" <<<"$places" || true)
if [[ -n "$wrong" ]]; then
	printf '%s\n\n' "$wrong" >&2
	cat >&2 <<'EOF'
.go-arch-lint.yml の components に、決めていない形の in: があります。次のどれかに合わせ、in: と同じ行に1つだけ書いてください。
- モジュールの入り口: modules/<名前>（最後に /** を付けると、中身の規則が効かなくなります）
- adapter: modules/*/internal/adapter/<controller か repository か gateway>/<名前>/**（モジュールの名前は書かず、* にします）
- 共通の部品: shared/<名前>（その下には、フォルダを分けられません）
EOF
	exit 1
fi

if ! go-arch-lint check --output-color=false; then
	cat >&2 <<'EOF'

- not attached: 決めていない場所に Go のファイルがあります。README の「フォルダの構成」にある場所へ移してください。
  adapter を足したときは、.go-arch-lint.yml の components と deps に、memory と同じ形で書き足し、使うモジュールの入り口の deps にも足してください。
  モジュールを足したときは、ordering と同じ形で、入り口を書き足してください。
  node_modules など、道具が置いた他人のコードなら、そのフォルダを .go-arch-lint.yml の exclude に足してください。
- shouldn't depend on: 許していないインポートです。足したばかりの adapter なら、deps に自分の名前と usecase、domain、gen があるかを確かめてください。
  必要な処理は usecase にインターフェースを作り、adapter で実装し、モジュールの入り口で渡してください。
  ほかのモジュールは、入り口もインポートできません。必要な機能をインターフェースで決め、cmd でつないでください。
  domain と usecase は、テストでも外部のライブラリを使えません。比較は標準ライブラリで書いてください。
EOF
	exit 1
fi
