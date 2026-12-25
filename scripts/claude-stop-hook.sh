#!/usr/bin/env bash
# Claude Code の Stop フック。コミットしていない変更が検査に落ちる間は、作業を終わらせない。
#
# 終了コード 2 で止め、標準エラーで Claude に理由を伝える。ほかの失敗コードでは止まらずに終わるので、
# 検査を動かせなかったときも 2 で終わる。
set -uo pipefail

block() {
	# 標準出力が空で、標準エラーに「No such file」があると、Claude Code はこのスクリプトがないと見て
	# 止めない。ファイルを開けないテストの失敗にもこの文が出るので、標準出力にも必ず書く
	echo "検査に落ちました"
	printf '%s\n' "$1" >&2
	exit 2
}

root=$("$(dirname "${BASH_SOURCE[0]}")/claude-root.sh") || block "プロジェクトのフォルダがわかりませんでした"
cd "$root" || block "プロジェクトのフォルダに移動できませんでした"

changes=$(git status --porcelain --untracked-files=normal) || block "git status を実行できませんでした"
if [[ -z "$changes" ]]; then
	exit 0
fi

failed=()
output=""
for task in lint test:cached; do
	if ! result=$(mise run "$task" 2>&1); then
		failed+=("mise run $task")
		# 長すぎる出力は Claude に届かないので、成功したパッケージの行を除き、検査ごとに先頭だけを渡す
		result=$(grep -vE '^(ok|\?)[[:space:]]' <<<"$result")
		output+=$'\n\n'"== mise run $task"$'\n'"${result:0:4000}"
	fi
done

if ((${#failed[@]} > 0)); then
	block "コミットしていない変更が検査に落ちています。直してから終えてください。
全文を見るには、次を1つずつ動かしてください。
$(printf '%s\n' "${failed[@]}")$output"
fi
