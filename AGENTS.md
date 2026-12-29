# エージェント指示

エージェントが利用者へ向けて書く文章は日本語にする。作業の報告、提案、確認、要約、差分の説明など、会話へ出す文章をすべて含む。

## 作業ごとの参照先

編集やレビューの前に、今回の作業に当てはまる参照先を開き、必要な節を読む。表にない作業は[開発文書の索引](docs/development/README.md)から探す。

| 作業 | 読む文書 |
| --- | --- |
| 製品の振る舞いを変更する | [開発サイクル](docs/development/workflow.md#開発サイクル)に従い、実装前に担当する仕様を更新する |
| 変更に必要な検証を計画する | [証拠の要件](docs/development/workflow.md#証拠の要件)でリスクに応じた検証を選ぶ |
| 本番コードを変更する | [仕様影響の宣言](docs/development/workflow.md#仕様影響の宣言)に従って判断と宣言を残す |
| 中核ロジックの型や副作用を設計する | [型と副作用の設計](docs/development/workflow.md#型と副作用の設計) |
| モジュールの責務、公開範囲、依存、データ所有を変える | [境界を選ぶ判断手順](docs/development/module-design.md#境界を選ぶ判断手順)に従って候補を比べる |
| 公開 HTTP 契約を変更する | [API ガイドライン](docs/design/application/api-guidelines.md)と[TypeSpec の範囲](docs/formats/specification-format.md#typespec-の範囲) |
| 外部から値を受ける経路や項目、外部への接続、一回限りの資格情報や秘密の保存を追加または変更する | [セキュリティの開発ルール](docs/design/security/README.md#外部入力の扱い)の「外部入力の扱い」以降の節 |
| 認可や信頼境界を変更する | [認可設計](docs/design/security/authorization.md)と[脅威モデル](docs/design/security/threat-model.md#読み方) |
| 画面、フォーム、通知、画面遷移を編集またはレビューする | [UI 設計](docs/design/application/user-interface.md)から対象の操作に関わる節を選ぶ |

## mise

`mise.toml` は、ツールのバージョン、環境、リポジトリコマンドを集約する唯一の場所である。検証、ビルド、テスト、静的検査、整形、開発サーバー、デモ、コード生成などの基本操作は、下位のツールを直接呼ばず `mise run <task>` で実行する。

実行前に `mise tasks` で該当タスクを探す。一般的な操作にタスクがなければ `mise.toml` へ追加する。
対象、ファイル、操作の種類だけが違うものは、新しいタスクにせず既存のタスクの引数にする。CI やほかのタスクだけが呼ぶ部品には `hide = true` を付ける。

一度だけの調査または移行に使い、反復利用しないコマンドは `mise` タスクにせず直接実行する。

`go test`、`go vet`、`gofmt`、`golangci-lint`、`bun test` のような下位ツールは、1 パッケージだけの確認であっても直接呼ばない。その用途には `mise run test-go-package -- <package>`、`test-go-one`、`format-go`、`lint-go` を使う。

`mise run test-ui-e2e`、`test-gateway-ui-e2e`、`verify-full` と Chrome／Bun.WebView の起動確認は、localhost の待受けとブラウザーの起動を必要とするため、初回からサンドボックスの外で実行する。
`mise run verify`、`check-schema`、`test-mcp-client-walkthrough`、Go の HTTP 統合テストと DB を使うテストも localhost の待受けを使うため、同じ実行方法に従う。
`git worktree add` と `remove`、`git branch -d` と `-m`、上流の設定（`git push -u`、`git branch --set-upstream-to`）も、`.git/worktrees` または `.git/config` へ書き込むため、同じ実行方法に従う。
`git branch -d` は、ブランチ名の `branch.<name>.*` の設定があれば、エディターなどのほかの道具が書いたものでも消す。
権限昇格が必要な実行環境では、最初の呼び出しから実行ツールの権限昇格を指定する。
DB を起動できなければ、DB を使うテストはデフォルトで失敗する。
検証を省く必要があるときだけ `PGTEST_ALLOW_SKIP=1` で Skip を許し、その実行は未検証として扱う（[検証結果の区分](docs/development/testing.md#検証結果の区分)）。

テストが規範の被覆を主張する場合は[規範 ID の参照](docs/development/workflow.md#規範-id-をテストから参照する)に従う。
検出能力を測る場合は[ミューテーションテスト](docs/development/testing.md#ミューテーションテスト)で適用条件、手動注入の分担、引数を選ぶ。

## ツール

ファイルの読み書きと値の抽出では、実行環境に公開されている、目的に合う専用ツールを先に使う。
ツールの名前と提供範囲はエージェントの実行環境によって異なるため、特定の名前のツールが必ずあるとは仮定しない。
専用の読み取りツールがなければ、`cat` や `sed -n 'N,Mp'` で必要な範囲を読む。
標準コマンドで足りる読み取りを、Perl やその場限りのスクリプトへ置き換えない。

| 作業 | 使用するもの | 使用しないもの |
| --- | --- | --- |
| ファイルまたは一部の読み取り | 公開されていれば専用の読み取りツール。なければシェル実行ツールで `cat` や `sed -n 'N,Mp'` | 読み取りだけの Perl やその場限りの解析スクリプト |
| ファイルまたは部分木の構造把握 | `ast-grep outline` | 入口を探すための全ファイル読み取り |
| コードの編集 | 公開されている専用の編集ツール | `sed -i`、ファイルを書き換える `python3` または `bun` のヒアドキュメント |
| JSON の照会、抽出、変更 | `jq` | その場限りの `python3 -c` または `bun -e` |
| YAML の照会、抽出、変更 | `yq` | インデントを前提とする `grep` |
| 内容の検索 | `rg`。検索先を必ず書く（全体なら `rg <pattern> .`） | `grep -r`、`find … -exec grep` |
| 名前によるファイル検索 | `fd` | `find` |
| 同じ構造の複数箇所の書き換え | `ast-grep run -p <pattern> -r <rewrite> -U`。一致が 0 件なら終了コード 1 で止まる | 複数行の正規表現、廃止された `sg` 別名 |
| 同じ文字列の複数箇所の書き換え | `rg -c -F --hidden -g '!.git' -- '<old>' <パス>...` で一致したファイルと行数を確かめ、同じ引数の `-c` を `-l0` に変えた出力を `xargs -0 -r sd -F -- '<old>' '<new>'` へ渡す。`--` の後の値は `-` で始まってもバックスラッシュや `$` を含んでも文字どおりに読む。対象は `<パス>` と `-g '*.md'` で絞る。一致 0 件でも sd は何も出さず終了コード 0 で終わるので、適用後に `git diff --stat` で変わったファイルを確かめる。改行をまたぐ値には `sd -A` が要る | `srgn`、`sed -i`、`perl -pi`、一致しないファイルも書き直す `fd -X sd` |
| HTML ページの読み取りと抽出 | `ax` | `curl` と解析スクリプト |
| GitHub の Pull Request、Issue、API | `gh` | GitHub API への `curl` |

ast-grep のパターンを書くときと、一致が 0 件のときは、[ast-grep のパターンの解析](docs/development/agent-guidance.md#ast-grep-のパターンの解析)を読む。
表のツールが失敗したら、エラーと引数の解析を確かめて同じツールで直し、原因を確かめないまま表の「使用しないもの」や編集ツールへ切り替えない。
必要な CLI がなければ `mise install` を実行する。

## 開発プロセスの設定

共通の値とラベルは[開発プロセスの設定](docs/development/settings.md)に従う。

| 設定項目 | 値 |
| --- | --- |
| 開発記録の言語 | issue、Pull Request、マージコミットは日本語、通常のコミットは英語 |
| リモート issue の管理先 | [GitHub Issues](https://github.com/ambi/idmagic/issues) |
| ローカル issue の Git 管理 | 追跡しない |
| 局所検査 | [検証の進め方](docs/development/workflow.md#検証の進め方) |
| 集約検査 | `mise run verify-changed -- <基準のコミット>` |
| 仕様の置き場所、インターフェース定義、設計文書 | [IdMagic の配置と生成](docs/development/workflow.md#仕様と設計を変えるときの-idmagic-の配置と生成) |
| 規範 ID | [要件一件の書式](docs/formats/specification-format.md#要件一件の書式)と[テストからの参照](docs/development/workflow.md#規範-id-をテストから参照する) |
| 公開状態 | [公開状態と日常開発](docs/development/release.md#公開状態と日常開発) |
| Pull Request とマージコミットの書式 | [取り込みの記録](docs/development/workflow.md#pull-request-とマージコミットの書式) |
| 判断記録 | 複数のアーキテクチャ文書に作用する判断は `docs/design/architecture/decisions.md`、一つのモジュールに閉じる判断はそのモジュールの `decisions.md` |

skills の上流は [ambi/skills](https://github.com/ambi/skills) である。開発規則は[開発文書](docs/development/README.md)、HTTP の規則は[API ガイドライン](docs/design/application/api-guidelines.md)を使う。
