# go-project-template

AIが迷わずに書ける、Goのプロジェクトのテンプレートです。規約を文章で頼む代わりに、守られていないコードを機械が止めます。

このブランチは、モジュラーモノリスの構成です。業務をbounded contextごとのモジュールに分け、モジュールどうしのインポートを禁止します。モジュールの中は、クリーンアーキテクチャです。ほかの構成は、[`main`のREADME](https://github.com/s-ikezawa/go-project-template#構成を選ぶ)にあります。

## 使い方

[mise](https://mise.jdx.dev/)が必要です。Goやgolangci-lintなどの道具は、miseが決まった版を入れます。テストの`-race`には、Cコンパイラーも要ります（macOSならXcode Command Line Tools）。

1. このブランチの中身を写して、新しいリポジトリを作ります。GitHubの「Use this template」は、ふつうは`main`だけを写すので、この構成が入りません。

   ```sh
   mkdir <フォルダ名> && cd <フォルダ名>
   curl -fsSL https://github.com/s-ikezawa/go-project-template/archive/refs/heads/arch/modular-monolith.tar.gz | tar xz --strip-components=1
   git init -b main
   ```

2. 道具とコミット前の検査を入れます。

   ```sh
   mise install
   ```

3. モジュール名を、自分のリポジトリに変えます。見本のコードのインポートも、いっしょに変わります。

   ```sh
   mise exec -- scripts/rename-module.sh github.com/<owner>/<repo>
   ```

2は、クローンするたびに必要です。3は、最初の1回だけです。

## フォルダの構成

```
cmd/app/                起動と、モジュールどうしの接続
modules/
  ordering/             注文のモジュール
    ordering.go         入り口。外から使えるのは、このパッケージだけ
    internal/           中身。ほかのモジュールからも、cmdからも見えない
      domain/
      usecase/
      adapter/{controller,repository,gateway}/<名前>/
      gen/
  inventory/            在庫のモジュール。中の形は同じ
shared/
  httpserver/           業務を知らない共通の部品
```

| フォルダ | 置くもの | インポートできるもの |
| --- | --- | --- |
| `cmd/` | 起動と、モジュールどうしの接続 | モジュールの入り口、`shared` |
| `modules/<名前>/` | 入り口。部品の組み立てだけを書く | 自分の`internal`、`shared`、標準ライブラリ、外部のライブラリ |
| `modules/<名前>/internal/domain/` | 業務の決まり | 標準ライブラリの一部 |
| `modules/<名前>/internal/usecase/` | 業務の手順。必要な保存先などを、インターフェースで決める | `domain`、標準ライブラリの一部 |
| `modules/<名前>/internal/adapter/controller/<名前>/` | 外から呼ばれる入り口。REST、gRPC、メッセージの受信など | `usecase`、`domain`、`gen`、`shared/httpserver`、標準ライブラリ、外部のライブラリ |
| `modules/<名前>/internal/adapter/repository/<名前>/` | 自分たちのデータの置き場所。DB、キャッシュ、自分たちのファイルを置くS3など | `usecase`、`domain`、`gen`、標準ライブラリ、外部のライブラリ |
| `modules/<名前>/internal/adapter/gateway/<名前>/` | ほかのサービスを呼ぶ処理。価格や決済のAPI、メールやメッセージの送信など | 同上 |
| `modules/<名前>/internal/gen/` | 道具が生成したコード | 標準ライブラリ、外部のライブラリ |
| `shared/<名前>/` | 業務を知らない共通の部品 | 標準ライブラリ、外部のライブラリ |

### モジュールの分け方

モジュールは、bounded contextごとに1つ作ります。モジュールどうしのインポートは、次の3つで止まります。

| インポートするもの | 止めるもの |
| --- | --- |
| ほかのモジュールの`internal`の中 | Goのコンパイラー |
| ほかのモジュールの入り口 | `mise run lint`（go-arch-lint） |
| ほかのパッケージを通した、間接の利用 | `mise run lint`（`scripts/check-module-deps.sh`） |

ほかのモジュールの機能が要るときは、使う側のモジュールが、必要な機能をインターフェースで決めます。`cmd/app`が、相手のモジュールの機能をそれに合わせて渡します。型とエラーも`cmd/app`で変えます。

金額や商品番号などの業務の型も、モジュールの間で共有しません。それぞれのモジュールが、自分の型を持ちます。`shared`には、許したフォルダのほかは作れません。ただし、足した部品の中身が業務の型かどうかは、機械では見分けられません。`domain`と`usecase`からは使えませんが、入り口と`adapter`からは使えてしまいます。

テーブルもモジュールごとに分け、ほかのモジュールのテーブルは読みません。SQLの中身は、lintでは止められません。DBのスキーマと接続ユーザーをモジュールごとに分け、ほかのスキーマの権限を付けないと、DBが止めます。

モジュールを足すときは、`.go-arch-lint.yml`の`components`と`deps`に、入り口を`ordering`と同じ形で書き足します。`modules/<名前>/**`のように`/**`を付けると、中身の規則が効かなくなるので、`mise run lint`が落とします。中身の`domain`や`usecase`は、書き足さなくても規則が効きます。

### adapterの置き場所

`adapter`の置き場所は、上から順に当てはめて選びます。

1. 外から呼ばれるなら、`controller`
2. 自分たちのデータを保存し、読み出すなら、`repository`。クラウドにあっても同じです
3. ほかのサービスを呼ぶなら、`gateway`

どのSDKを使うかではなく、何のために使うかで決めます。AWSなら、次のようになります。

| 使い方 | 置き場所の例 |
| --- | --- |
| SQSのメッセージを受け取って処理する | `controller/sqsconsumer` |
| DynamoDBに、自分たちのデータを保存する | `repository/dynamodb` |
| S3に、自分たちのファイルを置く | `repository/s3` |
| よその会社がS3に置いたファイルを取りに行く | `gateway/<相手の名前>` |
| SESでメールを送る、SNSやSQSにメッセージを送る | `gateway/ses`、`gateway/sns`、`gateway/sqs` |
| 認証情報やリージョンを読み込む、起動時にSecrets Managerから設定を読む | `cmd/app` |

`gateway/aws`のように、1つにまとめません。`aws.Config`は`cmd`で1回だけ作り、モジュールの`Config`で各`adapter`に渡します。SDKのエラーは、`adapter`の中で`usecase.ErrNotFound`などに変えます。

クリーンアーキテクチャの図との対応は、次のとおりです。

| このテンプレート | 図での呼び名 |
| --- | --- |
| `domain` | Entities |
| `usecase` | Use Cases |
| `adapter/controller` | ControllersとPresenters。Goでは`handler`と呼ぶことが多い |
| `adapter/repository`、`adapter/gateway` | Gateways。図では分けていない |

### 見本

注文（`ordering`）と在庫（`inventory`）の2つのモジュールが入っています。保存先はメモリだけです。単価は、注文するときに価格サービスから取得します。何も指定しなければ、決まった価格を使います。

```sh
mise exec -- go run ./cmd/app
curl --json '{"product_id":"sample","quantity":3}' localhost:8080/orders
curl localhost:8080/orders/<id>
curl -X POST localhost:8080/orders/<id>/cancel
curl localhost:8080/stocks/sample
```

価格サービスにつなぐときは、`-price-url`を渡します。`GET <URL>/prices?product_id=sample`に、`{"unit_price":120}`の形で答えるものを使えます。

```sh
mise exec -- go run ./cmd/app -price-url http://localhost:8081
```

外部のサービスとほかのモジュールは、`usecase.Store`の`InTx`の中では呼ばないでください。相手が遅い間、ほかの処理も待たせます。これは機械では止められません。

自分の機能を1つ作ったら、見本は消してください。使わなくなった`adapter`は、`.go-arch-lint.yml`からも消します。

### モジュールをまたぐ処理

2つのモジュールのデータは、1つのトランザクションでは保存できません。途中で落ちても数が合うように、見本では次のようにしています。

| 順番 | すること | ここで落ちたとき |
| --- | --- | --- |
| 1 | 注文を`pending`で保存する | 引き当てはまだない。続きから進める |
| 2 | `inventory`に、注文の番号を付けて引き当てを頼む | もう一度頼む。同じ番号なので、引き当ては1回だけ |
| 3 | 結果を保存する。引き当てたら`confirmed`、足りなければ`rejected` | もう一度頼むと、同じ答えが返る |

取り消しも、`canceling`で保存する、在庫を戻す、`canceled`で保存する、の順です。途中の注文の続きは、`cmd/app`が起動したときと10秒ごとに`Resume`で進めます。

まねするときは、次の4つを守ってください。機械では止められません。

- **頼む前に保存する。** 先に頼むと、落ちたときに、頼んだことがどこにも残りません。
- **頼まれる側は、同じ番号に同じ答えを返す。** 断ったことも保存します。保存しないと、断ったあとに在庫が増えたとき、やり直しで引き当ててしまいます。
- **手元の古い注文を保存しない。** 返事を待つ間に、ほかの処理が確定や取り消しまで進めていることがあります。`InTx`の中で読み直してから変えます。
- **結果がわからないときは、エラーにせず途中の状態を返す。** 見本のAPIは202を返し、相手は`GET`で結果を確かめます。エラーを返すと、相手がもう一度注文して二重になります。

見本で守れないのは、1の保存の返事だけが失われたときです。相手には500が返り、もう一度注文すると二重になります。本番では、重ならない番号を相手に付けてもらい（`Idempotency-Key`など）、同じ番号の注文を1つにまとめてください。

注文の状態を足したら、`domain.OrderStatuses`にも足します。`storetest`がこの一覧を使って、保存先がその状態を扱えるかを確かめます。足し忘れると、DBに保存した注文を読めなくなります。

やり直しても成功しない注文は、途中のまま残り、10秒ごとにERRORを記録し続けます。`order left unfinished`が続いたら、人に知らせてください。

続きを進める処理は、1件ずつ時間の上限を付け、panicも1件ずつ受け止めます。こうしないと、壊れた注文1件のために、後ろの注文が進まなくなったり、プログラムごと落ちたりします。ほかのモジュールにも続きを進める処理を足すときは、`cmd/app`の`resumes`に並べます。1つの関数にまとめると、詰まったモジュールがほかを待たせます。

つなぐコードは[cmd/app/connect.go](cmd/app/connect.go)にあります。エラーも相手の形に変えます。変え忘れると、断られた注文を、いつまでもやり直します。

### 保存先をDBに替えるとき

- `usecase.Store`の約束は、コメントに書いてあります。特に、同時に動いても在庫を超えて売らないようにします。PostgreSQLの初期設定で`SELECT`と`UPDATE`を並べるだけでは守れません。注文、在庫、引き当てのどれも、読む行をロックします。まだない引き当ての行はロックできないので、番号に一意制約を付け、重なったら`usecase.ErrAlreadyExists`を返します。引き当ての表に、在庫の表への外部キーは付けません。扱っていない商品も、断ったことを保存するためです。
- 保存先のテストから`storetest.Run`を呼びます。業務ごとに分けるときも、フォルダ名は`usecase/<業務>/storetest`のように`storetest`にします。ほかの名前だと、lintが落ちます。`memory`と同じ確認が、本物のDBに対して動きます。DBが要るので、`//go:build integration`を付けます。
- 保存した値は、`domain.ReconstructOrder`で注文に組み立て直します。`repository`とテスト以外で使うと、lintが落ちます。名前で見分けるので、組み立て直す関数の名前は`Reconstruct`で始めます。`domain.PlaceOrder`は、新しい注文を作るときだけ使います。
- 接続は、`cmd/app`の`run`の最初で開き、すぐ`defer`で閉じます。`serve`の直後に閉じると、`Resume`がまだ使っていることがあります。モジュールには、`ordering.Config`に項目を足して渡します。渡さなければ`memory`を使うようにすると、`cmd/app`のテストはDBなしで動きます。見本の`InitialStocks`は、`memory`だけに使います。DBに入れると、起動するたびに在庫が元に戻ります。
- 読むだけの処理は、`InTx`を使いません。行をロックして、書き込みと待ち合います。見本では`Store.ReadOrder`と`Store.ReadStock`です。
- 迷ったら、行のロックを選びます。`SERIALIZABLE`でやり直すなら、10回ほどまでとし、待ち時間を無作為に、回を追うごとに延ばして入れます。すぐにやり直すとぶつかり続け、`storetest`が落ちます。
- PostgreSQLは、NULや正しくないUTF-8を含む文字列をエラーにします。外から受けた番号は、長さと使える文字を先に確かめます。見本では`domain.NewItem`です。URLで受けて探すだけの番号も、DBに替えるときに確かめます。
- 見つからないことは`usecase.ErrNotFound`で返します。ほかのエラーは、`%w`で包んで返します。中身は記録だけされ、相手には見えません。

### ポート

ポートは、次のように扱います。

- **output port**: 保存先やほかのサービスなど、`usecase`から外を呼ぶときのインターフェースです。`usecase`に置き、`adapter`で実装します。見本の`ordering`では`Store`、`Tx`、`Prices`、`Inventory`です。`Inventory`だけは`adapter`ではなく、`cmd/app`でほかのモジュールにつなぎます。
- **input port**: インターフェースは作りません。`restapi`は`usecase.Orders`を直接呼びます。外から内へのインポートなので、規則は守られます。実装が1つだけのインターフェースは、直す場所を増やすだけです。差し替えが必要になったら、使う側の`adapter`に作ります。
- **Presenterへの出力**: `usecase`は結果を戻り値で返し、`restapi`がJSONに変えます。

### 規則

ほかの場所にGoのファイルを置いたときと、表にないものをインポートしたときは、`mise run lint`が落ちます。`adapter`どうしもインポートできません。また、`repository`では`net/http`とEchoを、`gateway`では`database/sql`とEchoを、`controller`では`database/sql`を使えません。

`adapter`を足すときは、`.go-arch-lint.yml`の`components`と`deps`に、`memory`と同じ形で1つずつ書き足します。使うモジュールの入り口の`deps`にも、名前を足します。

`domain`と`usecase`では、テストでも外部のライブラリを使えません。テストの偽物は、`modules/ordering/internal/usecase/order_test.go`の`fakeStore`のように、手で小さく書きます。テスト用の部品は、`storetest`のほかは`_test.go`に置きます。モックを生成して置く場所は、用意していません。

規則を緩めると、`testdata/arch`のわざと破ったコードが通るようになり、`mise run lint`が落ちます。正しいコードの例（`ok*.go`）が止まるようになったときも、落ちます。

### 共通の設定の置き場所

HTTPのフレームワークは[Echo](https://echo.labstack.com/) v5です。知っているのは、`shared/httpserver`、モジュールの入り口、`controller/restapi`だけで、`cmd`には`http.Handler`として渡します。

| もの | 置き場所 |
| --- | --- |
| slogの出力形式やレベル、環境変数やフラグの読み込み、サーバーの起動と停止 | `cmd/app`。環境変数をほかで読むと、lintが落ちる。loggerは引数で渡す。`slog.Info`のように直接呼ぶと、lintが落ちる |
| 全体のミドルウェア（リクエストID、アクセスログ、panicからの復帰、本文の大きさの上限） | `shared/httpserver/middleware.go` |
| モジュールのまとめ | `cmd/app`の`newApp`。`httpserver.New`にモジュールを渡す |
| 機能ごとのルートと処理 | `restapi/orders.go`のように、機能ごとに1ファイル。`register`でルートを登録し、`RegisterRoutes`で呼ぶ |
| 業務のエラーをHTTPの状態に変える処理 | モジュールの`restapi/errors.go`。`httpserver.MapErrors`で`Group`に付ける。各処理は`return err`だけでよい。記録はアクセスログが行う |
| 認証 | トークンの取り出しは`shared/httpserver`のミドルウェア。確認の方法は、認証のモジュールか外部のサービスを、`cmd/app`でつなぐ |
| 「この人が取り消してよいか」などの権限 | `usecase`か`domain` |

Echoをやめるときに書き直すコードは、`shared/httpserver`と、各モジュールの入り口と`restapi`です。`.golangci.yml`の`github.com/labstack/echo`（3か所）と、`testdata/arch/std`の`bad_echo.go`（3つ）も、新しいフレームワークの名前に替えます。替えないと、`cmd`や`gateway`で使っても止まりません。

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

sqlcやtemplなどの道具が生成したコードは、`modules/<名前>/internal/gen`の下に置きます。ここだけは検査も整形もしません。手で書いたコードを置くと、`mise run lint`が落ちます。

## 検査に落ちたら

コードを直してください。`//nolint`や`#nosec`など、検査を黙らせるコメントは、理由を書いても使えません。

本当に例外が必要なときは、`.golangci.yml`の`linters.exclusions.rules`に、パスとlinterを絞って書きます。理由もコメントに残してください。

## 設定の場所

| ファイル | 内容 |
| --- | --- |
| [mise.toml](mise.toml) | 道具の版とコマンド |
| [.golangci.yml](.golangci.yml) | lintと整形の規則。層ごとに使える標準ライブラリ |
| [.go-arch-lint.yml](.go-arch-lint.yml) | フォルダの構成と、フォルダどうしのインポートの規則 |
| [hk.pkl](hk.pkl) | コミットの前に動かす検査 |
| [.claude/settings.json](.claude/settings.json) | Claude Codeのフック |
| [scripts/](scripts/) | 検査とフックのスクリプト |

それぞれの規則を選んだ理由は、設定ファイルのコメントにあります。落ちることを確かめたコードや欠点は、その行のコミットメッセージにあります。

```sh
git blame .golangci.yml   # 行ごとのコミットを調べる
git show <コミット>       # 理由を読む
```

テンプレートから作ったリポジトリには、この履歴が引き継がれません。理由を調べるときは、このリポジトリを見てください。
