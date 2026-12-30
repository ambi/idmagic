# エージェント指示

エージェントが利用者へ向けて書く文章は日本語にする。作業の報告、提案、確認、要約、差分の説明など、会話へ出す文章をすべて含む。

## 作業ごとの参照先

編集やレビューの前に、変更の種類で読む文書を決め、触れる対象の文書を足す。表にない作業は[開発文書の索引](docs/development/README.md)から探す。

| 変更の種類 | 読む文書 |
| --- | --- |
| 今の仕様どおりに直す局所的な不具合修正 | [IdMagic での適用](docs/development/idmagic-conventions.md)、[信頼境界で守るルール](docs/development/trust-boundaries.md)、[テスト方針](docs/development/testing.md)を読み、直す前に失敗するテストを書く。仕様か公開契約を変える、または認証、認可、テナント境界、暗号、保存データの移行に触れると分かったら、次の行に従う |
| 製品の振る舞いを変える（機能追加、上に当たらない不具合修正） | [開発ワークフロー](docs/development/workflow.md)と[仕様の置き場所と生成](docs/development/specification-changes.md)に従い、実装前に担当する仕様を更新する。コードを書く前に[IdMagic での適用](docs/development/idmagic-conventions.md)、[信頼境界で守るルール](docs/development/trust-boundaries.md)、[コーディングスタイル](docs/development/coding-style.md)、[テスト方針](docs/development/testing.md)を読む |
| 振る舞いを保って製品のコードを変える（リファクタリング、性能改善） | [既存コードの変更](docs/development/existing-code.md)、[IdMagic での適用](docs/development/idmagic-conventions.md)、[信頼境界で守るルール](docs/development/trust-boundaries.md)、[コーディングスタイル](docs/development/coding-style.md) |
| 文書だけを変える | [文書ガイド](docs/formats/documentation-guide.md)。AGENTS.md と skill なら[エージェント向けの指示](docs/development/agent-guidance.md) |
| 検査、`mise` タスク、CI を変える | [リポジトリツール](tools/README.md)、[継続的インテグレーション](docs/development/continuous-integration.md) |

どの種類でも、完了前に[検証の進め方](docs/development/verification.md)で検査を選び、[変更の記録](docs/development/change-record.md)に従って仕様影響と証拠を書く。

次の対象に触れるなら、当たる行をすべて足す。

| 触れる対象 | 読む文書 |
| --- | --- |
| 新しい型、ポート、作用、エラー | [モジュールの設計](docs/development/module-design.md) |
| モジュールの責務、公開範囲、依存、データ所有 | [モジュールの境界](docs/development/module-boundaries.md)と[モジュール間の依存規則](docs/design/application/backend.md#モジュール間の依存規則) |
| 公開 HTTP 契約 | [API ガイドライン](docs/design/application/api-guidelines.md)と[TypeSpec の範囲](docs/formats/specification-format.md#typespec-の範囲) |
| HTTP の入口、必須の依存の配線、イベントの payload、エラー応答 | [HTTP と配線のテスト](docs/development/testing-http.md) |
| ライブラリや開発ツールの追加と削除 | [依存の選び方](docs/development/dependencies.md) |
| 認可、信頼境界 | [認可設計](docs/design/security/authorization.md)と[脅威モデル](docs/design/security/threat-model.md#読み方) |
| 画面、フォーム、通知、画面遷移 | [UI 設計](docs/design/application/user-interface.md)から対象の操作に関わる節と、[画面のテスト](docs/development/testing-ui.md) |
| PostgreSQL のスキーマ、保存と照会 | [データベース設計](docs/design/data/database.md)から対象の節と、[PostgreSQL を使うテスト](docs/development/testing-postgresql.md) |
| 外部の標準や製品との連携、外部へ要求を送るクライアント | [外部契約のテスト](docs/development/testing-external-contracts.md)と[記録の置き場所](docs/development/testing-external-records.md) |

issue を起票するときは、[issue の分類](docs/development/issue-labels.md)と[作業領域](docs/development/issue-groups.md)からラベルを選ぶ。利用者から見える振る舞いを決める issue では、[製品と外部制約の調査](docs/development/product-comparison.md)に従って既存の製品と比べる。
コミットの前に、指示や道具でつまずいたことと、作業中に利用者から受けた訂正を見直し、あれば[作業中の妨げの記録](docs/development/agent-friction.md)に従って残す。

## skill のデフォルトと違うところ

- 取り込み方法：直接取り込み。Pull Request を作らず、`main` へ取り込んで push する。
- 開発記録の言語：issue、Pull Request、マージコミットは日本語、通常のコミットは英語。

## mise

`mise.toml` は、ツールのバージョン、環境、リポジトリコマンドを集約する唯一の場所である。検証、ビルド、テスト、整形、開発サーバー、コード生成などの基本操作は、`mise tasks` で探して `mise run <task>` で実行する。
`go test`、`go vet`、`gofmt`、`golangci-lint`、`bun test` のような下位ツールは、1 パッケージだけの確認であっても直接呼ばず、`mise run test-go-package -- <package>`、`test-go-one`、`format-go`、`lint-go` を使う。

取り込み前のテストと lint には `mise run verify-changed -- <基準のコミット>` を使う。

一般的な操作にタスクがなければ `mise.toml` へ追加する。
対象、ファイル、操作の種類だけが違うものは、既存のタスクの引数にする。CI やほかのタスクだけが呼ぶ部品には `hide = true` を付ける。
一度だけの調査または移行に使うコマンドは、タスクにせず直接実行する。

次の操作は、初回からサンドボックスの外で実行する。権限昇格が必要な実行環境では、最初の呼び出しから指定する。

| 操作 | 必要とするもの |
| --- | --- |
| `mise run test-ui-e2e`、`test-gateway-ui-e2e`、`verify-full`、Chrome／Bun.WebView の起動確認 | ブラウザーの起動 |
| `mise run verify`、`verify-changed`、`check-schema`、`test-mcp-client-walkthrough`、DB を使う Go のテスト | 共有メモリを確保する PostgreSQL の起動 |
| `git worktree add` と `remove`、`git branch -d` と `-m`、上流の設定（`git push -u`、`git branch --set-upstream-to`） | `.git/worktrees` または `.git/config` への書き込み |

DB を使わない Go のテストは、HTTP 統合テストも含めて、サンドボックスの中で実行する。
DB を起動できなければ、DB を使うテストは失敗する。検証を省く必要があるときだけ `PGTEST_ALLOW_SKIP=1` で Skip を許し、その実行は未検証として扱う。
`git branch -d` は、ブランチ名の `branch.<name>.*` の設定があれば、エディターなどのほかの道具が書いたものでも消す。

## ツール

ファイルの読み書きと値の抽出では、実行環境に公開されている、目的に合う専用ツールを先に使う。
ツールの名前と提供範囲は実行環境によって異なるので、特定の名前のツールが必ずあるとは仮定しない。

| 作業 | 使用するもの | 使用しないもの |
| --- | --- | --- |
| ファイルまたは一部の読み取り | 専用の読み取りツール。なければ `cat` や `sed -n 'N,Mp'` | 読み取りだけの Perl やその場限りの解析スクリプト |
| ファイルまたは部分木の構造把握 | `ast-grep outline` | 入口を探すための全ファイル読み取り |
| コードの編集 | 専用の編集ツール | `sed -i`、ファイルを書き換える `python3` または `bun` のヒアドキュメント |
| JSON の照会、抽出、変更 | `jq` | その場限りの `python3 -c` または `bun -e` |
| YAML の照会、抽出、変更 | `yq` | インデントを前提とする `grep` |
| 内容の検索 | `rg`。検索先を必ず書く（全体なら `rg <pattern> .`） | `grep -r`、`find … -exec grep` |
| 名前によるファイル検索 | `fd` | `find` |
| 同じ構造の複数箇所の書き換え | `ast-grep run -p <pattern> -r <rewrite> -U`。一致が 0 件なら終了コード 1 で止まる。書く前に[パターンの解析](docs/development/ast-grep.md)を読む | 複数行の正規表現、廃止された `sg` 別名 |
| 同じ文字列の複数箇所の書き換え | `rg -c -F --hidden -g '!.git' -- '<old>' <パス>...` で一致したファイルと行数を確かめ、同じ引数の `-c` を `-l0` に変えた出力を `xargs -0 -r sd -F -- '<old>' '<new>'` へ渡す。改行をまたぐ値には `sd -A` が要る。sd は一致 0 件でも終了コード 0 で終わるので、`git diff --stat` で変わったファイルを確かめる | `srgn`、`sed -i`、`perl -pi`、一致しないファイルも書き直す `fd -X sd` |
| HTML ページの読み取りと抽出 | `ax` | `curl` と解析スクリプト |
| GitHub の Pull Request、Issue、API | `gh` | GitHub API への `curl` |

表のツールが失敗したら、エラーと引数の解析を確かめて同じツールで直す。原因を確かめないまま別の手段へ切り替えない。
必要な CLI がなければ `mise install` を実行する。
