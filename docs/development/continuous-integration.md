# 継続的インテグレーション

## 一次情報

push と Pull Request で実行するジョブと検査の一次情報は [`.github/workflows/idmagic-ci.yaml`](../../.github/workflows/idmagic-ci.yaml) である。
main に対する Go race 検査の定期実行の一次情報は [`.github/workflows/idmagic-race.yaml`](../../.github/workflows/idmagic-race.yaml) である。
実在の Envoy の試験と CodeQL の定期実行の一次情報は [`.github/workflows/idmagic-scheduled.yaml`](../../.github/workflows/idmagic-scheduled.yaml) である。
main へのイメージ公開と PR でのコンテナのビルドは [`.github/workflows/idmagic-images.yaml`](../../.github/workflows/idmagic-images.yaml) が担う。
公開には OIDC と Workload Identity を使い、サービスアカウントの鍵は登録しない。

## ジョブの一覧

push と Pull Request の CI のジョブは次のとおりである。
「選択」は、`plan-ci` が差分から選んだときだけ動くことを表す。

| ジョブ（表示名） | 実行条件 | 主な検査対象 | 結果の見方 |
| --- | --- | --- | --- |
| `plan`（Plan checks） | 毎回 | 差分から選ぶ検査群 | 出力の JSON と job summary に、群ごとの選択と理由が出る |
| `spec`（Check specification and tools） | 毎回 | TypeSpec、生成物の照合、リポジトリ検査、`tools/` のテスト・型検査・lint、シェル、ワークフロー、シークレット | 失敗したステップのタスクを手元で実行する |
| `dependency-audit`（Check dependencies） | 毎回 | Go と Bun の依存の既知の脆弱性。抑制の理由と期限は `spec` が検査する | 結果は code scanning にも SARIF で上がる |
| `go-lint`（Lint Go） | 選択：Go | golangci-lint、OpenLDAP のタグ付きコード | ログの指摘 |
| `go-test`（Test Go (n/2)） | 選択：Go | Go の単体・統合テスト（PostgreSQL 必須）をパッケージで 2 つに分割。設定・ルート優先度・ゲートウェイの参照は分割 1 だけ | 分割ごとの job summary の要約と artifact `verification-evidence-n`。全体の要約は `verify` に出る |
| `go-directory`（Test LDAP and Active Directory in Docker） | 選択：Go | 実 OpenLDAP の結合試験、Directory Connector E2E、Samba AD、Kerberos | job summary の要約と artifact `directory-verification-evidence` |
| `ui`（Check UI） | 選択：UI | 依存、整形、lint、型検査、単体テスト、ビルド | artifact `frontend-coverage` に UI のカバレッジ |
| `ui-e2e`（Test UI scenarios and browser E2E） | 選択：ブラウザー | 画面シナリオとブラウザー E2E | ログ |
| `gateway-ui`（Test MCP Gateway console） | 選択：MCP Gateway | Gateway の管理画面の依存、整形、lint、型検査、単体テスト、ビルドと、実行ファイルに埋め込んだ画面のブラウザーテスト | ログ |
| `schema-convergence`（Check database schema） | 選択：スキーマ | 空のデータベースへの psqldef の適用と再適用の収束 | ログの差分 |
| `verify`（Require selected checks） | 毎回、先行の失敗時も | 上記の結果の集約と、`go-test` の分割を合わせた証拠の照合 | CI 全体の合否。群ごとの結果と選択理由を job summary に出す |
| `prune-caches`（Prune CI caches） | `main` への push | 検査ではない。古い世代の Go とツールのキャッシュを消す | 消した鍵がログに出る |

定期実行（`idmagic-race.yaml`、`idmagic-scheduled.yaml`）は、Go race、実 Envoy、公式 MCP SDK、CodeQL、Go のカバレッジを担う。
内容は後の節で述べる。
ジョブを追加または削除するときはワークフローを変更する。
表示名は、動詞と目的語の短い英語にする。
静的検査と生成物の照合は Check、lint だけのジョブは Lint、テストの実行は Test で始める。

## 所要時間を保つ構成

完了時刻を決めるのは、`plan`、最も遅い選択ジョブ、`verify` の並びである。
2026-12 の計測で効いた構成を次に挙げる。

- `plan` と `verify` は bun だけを準備し、`MISE_TASK_RUN_AUTO_INSTALL=false` で `mise run` に残りのツールを入れさせない。
  入れさせると、使わない sqlc のソースビルドなどで 1 ジョブにつき 90 秒ほど延びる。
- ツールのキャッシュの鍵は、`mise.toml` の `[tools]` の節だけから作る。
  Go を使うジョブのキャッシュの鍵は、ジョブ、OS、Go と golangci-lint のバージョン、`go.sum` から作る。
  `mise.toml` 全体を鍵にすると、タスクを変えただけでキャッシュが空から始まる。
- Go のキャッシュは `main` への push ごとに新しい世代として保存し、復元は同じ鍵の接頭辞の最新の世代から行う。
  鍵が変わったときだけ保存すると、コミットが進むほど中身が古くなり、コンパイルし直す範囲が広がる。
  保存の前に、その実行で使わなかった結果を捨てる。
  PR は復元だけを行う。
  テスト結果は `GOFLAGS=-count=1` で再利用しない。
- `prune-caches` は、Go のキャッシュを直前の世代まで、ツールのキャッシュを最新だけ残して消す。
  リポジトリのキャッシュには総量の上限があり、超えると GitHub が使用中の世代も消し得る。
- `go-test` は、パッケージをテストコードの大きい順に交互に配って 2 つに分ける。
  Go はテスト用バイナリーのリンクの結果をキャッシュしないので、キャッシュが新しくても一つのジョブでは短くならない。
  全パッケージがちょうど一度実行されたことと、変更操作の証拠は、`verify` が両方の結果を合わせて確かめる。
  手元では `mise run test-go-shard -- 1/2`、`mise run test-go-shard -- 2/2`、`mise run merge-go-verification` の順で同じ照合ができる。
- OpenLDAP と Samba AD を Docker で起動する専用試験は、`go-test` と並行する `go-directory` で動かす。
  `mise run test-directories` が、Samba AD の試験と、残りの三つを順に動かす列を並行に動かす。
  待ち時間の多くはコンテナの起動なので、直列にすると、`go-test` を分けた後はこのジョブが完了時刻を決める。
- `server_http` のテストは、PostgreSQL のプールを共有するものを除いて `t.Parallel()` で並行に動かす。
- 画面シナリオとブラウザー E2E は、一つのジョブで続けて実行する。
  テスト本体が短く、分割すると API のビルドとツールの準備を繰り返す時間のほうが長くなる。

仕様とリポジトリ検査はすべての変更で実行する。
製品検査の選択は `mise run plan-ci -- <base> <head>` が一か所で判断し、workflow の各ジョブはその出力を参照する。
PR は base/head、push は before/after の commit を比較する。
削除と移動は新旧のパスを含めて扱う。
空差分、比較基準の不在、差分の取得失敗では全群を選ぶ。

製品検査の対象外にできる文書は `docs/development/` の Markdown に限定する。
これらを読むリポジトリ検査は維持する。
`idmagic/frontend/` の変更は UI とブラウザー、`idmagic/` の Go のモジュールに閉じた変更は Go とブラウザー、`mcpgateway/` の変更は Go と Gateway の管理画面を選ぶ。
共有 Go コードと組み立て入口、`idmagic/seed/` の初期データ、Go の依存、スキーマ入力、公開契約、規範文書、検証基盤、未知の入力は全群を選ぶ。
複数種類の変更では各選択の和集合を取る。
文書の拡張子だけを根拠に、規範と実行可能な仕様例を除外しない。

`verify` が計画、仕様、Go、UI、ブラウザー、スキーマの結果を集約する。
計画と常時実行の検査、および選択したすべての群が成功した場合だけ成功する。
選択した群の失敗、取消、スキップ、結果の欠落は成功として扱わない。
対象外は計画の理由と `skipped` の結果を表示し、成功したテスト数へ加えない。
計画の欠落と不正な形式、対象外のジョブの失敗も拒否する。
workflow 全体の paths フィルターは置かず、計画は毎回起動し、最終チェックは先行ジョブの失敗時も起動する。
GitHub Actions の [依存ジョブと `always()` の仕様](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#jobsjob_idneeds)に従う。
ジョブごとに必要な依存だけを準備する。
仕様ジョブは `check-ci-spec` で生成物、リポジトリ規則、実リポジトリの設定と文書を読むツールのテストを検査する。
公開 API の互換性検査もこの中で実行し、直後に同じ検査を繰り返さない。
設定、ルート優先度、ゲートウェイの Go 参照検査は、通常テストの直後に同じジョブで実行する。
Go テストが作ったビルド結果を利用し、仕様ジョブでバックエンドを別にコンパイルする費用を避ける。
手元の `check` は引き続き両方の検査を含む。

push と Pull Request の Go 全体テストは `mise run test-go` と同じ通常構成を分割して実行し、race 検出器を使わない。
OpenLDAP の結合試験、Connector の E2E、Samba AD、Kerberos は、同じ選択で並行に動く `go-directory` で、`mise run test-directories` からそれぞれの専用タスクとして実行する。
タグ付きコードの静的検査も Go の lint に加える。
Docker を使う経路を通常試験から分離し、選択した専用試験では Docker の不在を失敗として扱う。
実行区分と前提環境は[OpenLDAP 試験の実行区分](testing.md#openldap-試験の実行区分)に従う。
data race の自動検査は、main の全体を `mise run test-go-race` で検査する定期実行だけが担う。
実行は毎日一回（UTC 18:17）と手動の起動（`workflow_dispatch`）で、実行履歴や経過日数による切り替えは行わない。
構成は Go 全体テストと同じく DB を必須にし、検証の証拠を失敗時も artifact として残す。
通常テストの成功は data race を検査した証拠にはしない。

実在の Envoy の試験（`mise run test-envoy-mcp-gateway`）と CodeQL は、毎日一回（UTC 18:47）と手動の起動で実行する。
どちらも時間に比べて日常の変更で結果が変わりにくいためである。
Envoy の設定例の迂回につながる誤りは、通常テストの `TestEnvoyExampleDoesNotAllowABypass` が毎回検出する。
CodeQL の新たな警告と Envoy の更新や設定例の変更による破損は、取り込みの後、次の定期実行で分かる。
設定例か `mcpgateway/` を変えるときは、手元で `mise run test-envoy-mcp-gateway` を実行する。

公式の MCP TypeScript SDK のクライアントで [MCP の執行の手順](../../examples/mcp-client-walkthrough/README.md)を再現する試験（`mise run test-mcp-client-walkthrough`）も、同じ定期実行で動く。
IdMagic とゲートウェイの実行ファイルを毎回ビルドし、外部の SDK を使うので、時間に比べて日常の変更で結果が変わりにくいためである。
クライアント認証、保護リソースのメタデータ、`mcpgateway/` を変えるときは、手元でも実行する。

Go のカバレッジ（`mise run test-go-cover`）も同じ定期実行で計測する。
計装すると通常の Go テストの完了が遅れるので、push と Pull Request では計測しない。
結果は実行の artifact `go-coverage` にあり、`coverage.out` がプロファイル、`coverage-func.txt` が関数ごとの集計で、全体の率は job summary にも出る。
手元では `mise run test-go-cover -- [package] [skip-pattern]` で同じファイルを作り、`go tool cover -html=coverage.out` で行ごとに見られる。
閾値は置かない。

定期実行が失敗すると、GitHub は cron を最後に変更した利用者へ通知する。
data race は実行のたびに現れるとは限らないので、次の順で原因を探す。

1. 失敗した実行の artifact とログから、`DATA RACE` を報告したパッケージとテストを特定する。
2. 失敗した実行と、直前に成功した実行の、それぞれのコミットを Actions の実行一覧で確かめる。原因はその範囲にある。
3. 手元で、該当パッケージを race 検出器付きで実行して再現する（`mise run test-go-package -- <package> --race`）。一度で現れなければ、繰り返し実行する。
4. 再現したら範囲を二分して原因のコミットを特定し、通常の issue として直す。

既存バージョン API との互換性は[公開状態](release.md#公開状態と日常開発)に応じて検査する。
初回公開前は互換性比較を省略し、公開後は破壊的変更を拒否する。
現在の TypeSpec と実装の整合、セキュリティとデータの検査は公開状態によらず実行する。

Go の検証では DB を必須にし、起動失敗やスキップを成功にしない。
変更操作のうち静的解析が不完全なものには、同じ実行で成功した契約テストを要求する。
変更基準には Pull Request の base SHA または push 前の SHA を渡す。
判定と代替証拠の形式は[テスト方針](testing.md#検証結果の区分)が定める。
実行結果の要約を job summary に表示し、失敗した場合も `.verification/` の構造化結果と生の Go イベントを artifact に保存する。
CI の通常テストの報告には、分割ごとの `.verification/test-go-<n>.json` と、合わせた `.verification/test-go.json` を明示し、別の race 実行の結果を参照しない。
OpenLDAP の結合試験と E2E はそれぞれ `.verification/test-go-openldap-integration.json` と `.verification/test-go-openldap-e2e.json` を報告する。
テスト実行まで到達しなかった場合は結果の欠落として表示され、以前の実行を成功の証拠に使わない。

## 宣言的なファイルの検証

デプロイと運用に使うファイルは、実行して初めて意味が決まる。
書き間違えても、プロダクトのコードを対象とするテストは失敗しない。
対象は Kubernetes のマニフェスト、Docker Compose の構成、Prometheus の規則と収集エージェントの構成と Grafana のダッシュボード、PostgreSQL のスキーマ、そして実装から生成する[設定リファレンス](../operations/configuration.md)と[経路の優先度リファレンス](../operations/route-priority.md)である。
これらの合否は、テストの成功ではなく、書いた内容が意図どおりに解釈されるかで判断する。

| 対象 | 実行 | 合否条件 |
| --- | --- | --- |
| Kubernetes のオーバーレイ | `mise run check-k8s -- dev`、`mise run check-k8s -- prod` | 双方のオーバーレイがレンダリングでき、結果が API スキーマに厳密に適合する |
| Docker Compose の開発スタック | `mise run check-compose` | 構成が解決でき、参照する環境変数とイメージが揃う |
| Prometheus の規則、収集エージェントの構成、ダッシュボード、監視のオーバーレイ | `mise run check-monitoring` | 規則と構成が構文として妥当で、ダッシュボードが JSON として読め、監視のオーバーレイがレンダリングできる |
| PostgreSQL スキーマの収束 | `mise run check-schema` | 空のデータベースへ適用したあと、再適用が差分を出さない |
| 固定した第三者イメージ | `mise run check-container-images -- <image...>` | 宣言したダイジェストまたはタグが解決できる |
| 負荷試験スクリプト | `mise run check-k6` | スクリプトが解析でき、宣言したシナリオと閾値を読み出せる |
| 生成した設定リファレンス | `mise run check-config-reference` | 設定スキーマから再生成した内容がコミット済みの文書と一致する |
| 生成した経路の優先順位 | `mise run check-route-reference` | ルーティングの実装から再生成した内容がコミット済みの文書と一致する |

いずれもリポジトリ内で実行でき、Kubernetes、Docker Compose、監視資産、イメージ、負荷試験スクリプトの検証は Docker を要する。
どれを CI に入れるかは次節が定める。

この検証が示すのは、ファイルが意図どおり解釈されることまでである。
リソースの割り当て、スケジューリング、ネットワークポリシー、アラートが意図した事象で発報するかは、[可用性設計の障害試験](../design/reliability/availability.md#障害試験と復元試験)が引き受ける。

## CI で検証しないもの

**infra の宣言的アセットは CI で検証しない。**
Docker Compose の構成、Kubernetes のオーバーレイ、Prometheus の規則、k6 のモジュールには、それぞれ `mise run check-compose` / `check-k8s` / `check-monitoring` / `check-k6` があるが、どの集約タスクにも CI にも入れていない。
Kubernetes の描画には mise が固定するネイティブの kustomize を使い、描画に成功した出力を kubeconform のイメージへ渡す。
監視設定や負荷テストにも promtool、Alloy、k6 のイメージ取得と Docker の実行環境が必要になるため、変更頻度の低いアセットの検査を毎 Pull Request で実行する構成は採らない。

これらのタスクは `mise tasks` から個別に呼べる状態を保つ。`infra/` を変更したときは、対応するタスクを手元で実行してから Pull Request を出す。PostgreSQL のスキーマ収束 (`check-schema`) だけは例外で、データの意味に直結するため CI で実行する。

## 手元での再現

検査の選択は `mise run plan-ci -- <base> <head>` の JSON で確認できる。
CI は同じ計画と群ごとの結果を job summary に表示する。
最終チェックの再現には `CI_NEEDS` に計画ジョブの出力と各ジョブの結果を含む `needs` JSON を渡して `mise run check-ci-results` を実行する。

失敗したステップが呼ぶ `mise run <task>` を同じ固定したツールのバージョンで実行する。集約ゲート (`check`、`verify-spec`、`verify`) は最初の失敗で打ち切らず、落ちたゲートを全部並べて終わるので、ログが挙げた分をまとめて手元で再現できる。検査を恒常的に無効化せず、不安定な検査は所有者と期限を持つ issue で修復または削除する。

ブラウザー E2E (`test-ui-e2e`、`test-gateway-ui-e2e`) は手元の `verify` には入っていない。Go のビルド、サーバーの起動、初期データの投入をこのテストだけが要求し、静的検査と単体テストのたびに毎回払う費用ではないからである。手元では `mise run verify-full` で、CI では独立した job で実行する。
OpenLDAP の専用試験も `verify` には含めず、`verify-full` と CI の `go-directory` で実行する。

Pull Request の要件は [コントリビューション](../../CONTRIBUTING.md)で、変更中に検査を広げる順序は [検証の進め方](specification-first-workflow.md#検証の進め方)で定める。
