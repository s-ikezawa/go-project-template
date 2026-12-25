#!/usr/bin/env bash
# Claude Code の Stop フック。コミットしていない変更が検査に落ちる間は、作業を終わらせない。
#
# Claude に理由を伝えて止められるのは、終了コード 2 と標準エラーの組み合わせだけ。ほかの失敗コードでは
# 止まらずに終わるので、検査を動かせなかったときも 2 で終わる。
set -uo pipefail

block() {
	printf '%s\n' "$1" >&2
	exit 2
}

cd "$(dirname "${BASH_SOURCE[0]}")/.." || block "プロジェクトのフォルダに移動できませんでした"

changes=$(git status --porcelain) || block "git status を実行できませんでした"
if [[ -z "$changes" ]]; then
	exit 0
fi

failed=()
output=""
for task in lint test:cached; do
	if ! result=$(mise run "$task" 2>&1); then
		failed+=("mise run $task")
		# 長すぎる出力は Claude に届かないので、検査ごとに先頭だけを渡す
		output+=$'\n\n'"== mise run $task"$'\n'"${result:0:4000}"
	fi
done

if ((${#failed[@]} > 0)); then
	block "コミットしていない変更が検査に落ちています。直してから終えてください。
全文を見るには、次を1つずつ動かしてください。
$(printf '%s\n' "${failed[@]}")$output"
fi
