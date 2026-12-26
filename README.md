# go-project-template

AIが迷わずに書ける、Goのプロジェクトのテンプレートです。規約を文章で頼む代わりに、守られていないコードを機械が止めます。

## 構成を選ぶ

フォルダの構成ごとに、ブランチを分けています。どれも、`main`の検査の上に、構成を守らせる規則と、小さな見本を足したものです。

| ブランチ | 構成 |
| --- | --- |
| `main` | 構成を決めない。どのブランチにも共通する検査だけ |
| [`arch/clean`](https://github.com/s-ikezawa/go-project-template/tree/arch/clean) | クリーンアーキテクチャ。REST APIの見本付き |
| [`arch/modular-monolith`](https://github.com/s-ikezawa/go-project-template/tree/arch/modular-monolith) | モジュラーモノリス。bounded contextごとのモジュールに分け、モジュールどうしのインポートを禁止する。中はクリーンアーキテクチャ。注文と在庫をつなぐ見本付き |

`main`以外から始めるときは、そのブランチのREADMEの「使い方」に従ってください。GitHubの「Use this template」は、ふつうは`main`だけを写します。

## 使い方

`main`から始めるときの手順です。

[mise](https://mise.jdx.dev/)が必要です。Goやgolangci-lintなどの道具は、miseが決まった版を入れます。テストの`-race`には、Cコンパイラーも要ります（macOSならXcode Command Line Tools）。

1. このテンプレートから新しいリポジトリを作り、クローンします。
2. クローンしたフォルダで、道具とコミット前の検査を入れます。

   ```sh
   mise install
   ```

3. モジュール名を、自分のリポジトリに変えます。

   ```sh
   mise exec -- go mod edit -module github.com/<owner>/<repo>
   ```

2は、クローンするたびに必要です。3は、最初の1回だけです。

## 検査が動くところ

| いつ | 動くもの | 落ちたとき |
| --- | --- | --- |
| Claude Codeが編集したあと | 整形 | － |
| Claude Codeが作業を終えるとき | コミットしていない変更のlintとテスト | 止めて、直させる（続けて8回止めると終わる） |
| コミットの前 | 秘密の検査、整形、lint、テスト | コミットできない |
| 衝突のない`git merge`のとき | lint、テスト | マージのコミットができない |
| プッシュの前 | lint、テスト | プッシュできない |

CIは入っていません。このテンプレートから作ったプロジェクトで用意し、下のコマンドを呼んでください。手元の検査は`--no-verify`などで飛ばせるので、確実に止めるにはCIが必要です。

## コマンド

| コマンド | すること |
| --- | --- |
| `mise run lint` | Goのコードを検査する |
| `mise run test` | テストをすべて、順番を入れ替えて動かす。CI向け |
| `mise run test:cached` | 変わったパッケージのテストだけ動かす。コミットの前に動くもの |
| `mise run vuln` | 使っているライブラリとGoに、既知の脆弱性がないか調べる。CI向け |

`mise run vuln`は、コミットの前には動きません。脆弱性の情報をネットワークから取るうえ、コードを変えていなくても、新しい脆弱性が見つかると落ちるからです。プロジェクトのCIで、プッシュのときと、1日1回などの決まった時刻に動かしてください。落ちたら、出力の`Fixed in`の版に上げます。

時間のかかるテストや、外部のサービスが要るテストには、ファイルの先頭に`//go:build integration`を付けます。lintの対象にはなりますが、上のコマンドでは動きません。動かすときは`mise exec -- go test -tags integration ./...`を使います。`e2e`や`ignore`などのほかのタグは、検査されなくなるので使えません。タグを増やすときは、`.golangci.yml`の`build-tags`と`scripts/check-forbidden.sh`の`tags`の両方に足してください。

sqlcやtemplなどの道具が生成したコードは、`internal/gen`の下に置きます。ここだけは検査も整形もしません。手で書いたコードを置くと、`mise run lint`が落ちます。

## 検査に落ちたら

コードを直してください。`//nolint`や`#nosec`など、検査を黙らせるコメントは、理由を書いても使えません。

本当に例外が必要なときは、`.golangci.yml`の`linters.exclusions.rules`に、パスとlinterを絞って書きます。理由もコメントに残してください。

## 設定の場所

| ファイル | 内容 |
| --- | --- |
| [mise.toml](mise.toml) | 道具の版とコマンド |
| [.golangci.yml](.golangci.yml) | lintと整形の規則 |
| [hk.pkl](hk.pkl) | コミットの前に動かす検査 |
| [.claude/settings.json](.claude/settings.json) | Claude Codeのフック |
| [scripts/](scripts/) | 検査とフックのスクリプト |

それぞれの規則を選んだ理由は、設定ファイルのコメントにあります。落ちることを確かめたコードや欠点は、その行のコミットメッセージにあります。

```sh
git blame .golangci.yml   # 行ごとのコミットを調べる
git show <コミット>       # 理由を読む
```

テンプレートから作ったリポジトリには、この履歴が引き継がれません。理由を調べるときは、このリポジトリを見てください。
