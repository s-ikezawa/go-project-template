#!/usr/bin/env bash
# フォルダの構成と、フォルダどうしのインポートを検査する。規則は .go-arch-lint.yml にある。
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# go-arch-lint は、除くファイルを絶対パスで見分ける。ここが testdata の下だと、全部が除かれて成功になる
if [[ "$PWD/" == */testdata/* ]]; then
	echo "testdata という名前のフォルダの下では、構成を検査できません。リポジトリをほかの場所に移してください: $PWD" >&2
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
