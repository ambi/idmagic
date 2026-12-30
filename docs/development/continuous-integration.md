# 継続的インテグレーション

この文書は、CI の構成とその理由、失敗したときの調べ方、デプロイと運用に使うファイルの検証を示す。
ジョブと検査の一次情報はワークフローにある。

| ワークフロー | 内容 |
| --- | --- |
| [`idmagic-ci.yaml`](../../.github/workflows/idmagic-ci.yaml) | push と Pull Request の検査 |
| [`idmagic-race.yaml`](../../.github/workflows/idmagic-race.yaml) | `main` に対する Go race 検査の定期実行 |
| [`idmagic-scheduled.yaml`](../../.github/workflows/idmagic-scheduled.yaml) | そのほかの定期実行 |
| [`idmagic-images.yaml`](../../.github/workflows/idmagic-images.yaml) | `main` へのイメージ公開と、PR でのコンテナのビルド。公開には OIDC と Workload Identity を使い、サービスアカウントの鍵は登録しない |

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

表示名は、動詞と目的語の短い英語にする。
静的検査と生成物の照合は Check、lint だけのジョブは Lint、テストの実行は Test で始める。

## 検査の選択と集約

仕様とリポジトリ検査はすべての変更で実行する。
製品検査の選択は `mise run plan-ci -- <base> <head>` だけが判断し、各ジョブはその出力を参照する。

| 変更 | 選ぶ製品検査 |
| --- | --- |
| `docs/development/` の Markdown | なし。ほかの文書は、規範や実行可能な例を含むので対象外にしない |
| `idmagic/frontend/` | UI とブラウザー |
| `idmagic/` の Go のモジュールに閉じた変更 | Go とブラウザー |
| `mcpgateway/` | Go と Gateway の管理画面 |
| 共有 Go コードと組み立て入口、初期データ、Go の依存、スキーマ、公開契約、規範文書、検証基盤、未知の入力 | すべて |
| 空差分、比較基準の不在、差分の取得失敗 | すべて |

`verify` は、計画と常時実行の検査、および選択したすべての群が成功した場合だけ成功する。
選択した群の失敗、取消、スキップ、結果の欠落は成功として扱わない。
この集約を保つため、workflow 全体の paths フィルターは置かない。

Go の検証では DB を必須にし、DB や Docker の起動失敗とスキップを成功にしない。
テスト結果は再利用しない。
既存バージョン API との互換性は[公開状態](release.md#公開状態と日常開発)に応じて検査する。

## 所要時間を保つ構成

次の構成は所要時間のために選んでいる。変えるときは、前後の時間を測る。

- `plan` と `verify` は bun だけを準備し、`MISE_TASK_RUN_AUTO_INSTALL=false` で残りのツールを入れさせない。
- ツールのキャッシュの鍵は `mise.toml` の `[tools]` の節だけから作る。全体を鍵にすると、タスクを変えただけでキャッシュが空から始まる。
- Go のキャッシュは `main` への push ごとに新しい世代として保存し、PR は復元だけを行う。鍵が変わったときだけ保存すると、コミットが進むほど中身が古くなる。
- `prune-caches` が古い世代を消す。総量の上限を超えると、GitHub が使用中の世代も消し得るためである。
- `go-test` はパッケージで 2 つに分ける。Go はテスト用バイナリーのリンクの結果をキャッシュしないので、一つのジョブでは短くならない。全パッケージがちょうど一度実行されたことは、`verify` が両方の結果を合わせて確かめる。
- Docker を使うディレクトリの試験は、コンテナの起動を待つ時間が長いので、`go-test` と並行する `go-directory` で動かす。
- 画面シナリオとブラウザー E2E は一つのジョブで続けて実行する。分けると、API のビルドとツールの準備を繰り返す時間のほうが長い。

## 定期実行

時間に比べて日常の変更で結果が変わりにくい検査は、毎日一回と手動の起動（`workflow_dispatch`）で実行する。
対応する箇所を変えるときは、手元でも実行する。

| 検査 | 手元で実行する変更 |
| --- | --- |
| Go 全体の race 検査（`mise run test-go-race`） | [共有状態の管理](testing-results.md#go-の通常テストと-race-検査)を新しく書くか変える |
| 実在の Envoy の試験（`mise run test-envoy-mcp-gateway`） | Envoy の設定例か `mcpgateway/` |
| 公式の MCP TypeScript SDK で [MCP の執行の手順](../../examples/mcp-client-walkthrough/README.md)を再現する試験（`mise run test-mcp-client-walkthrough`） | クライアント認証、保護リソースのメタデータ、`mcpgateway/` |
| CodeQL | なし。警告は次の定期実行で分かる |
| Go のカバレッジ（`mise run test-go-cover -- [package] [skip-pattern]`） | なし。閾値は置かず、結果は artifact `go-coverage` と job summary に出る |

定期実行が失敗すると、GitHub は cron を最後に変更した利用者へ通知する。
data race は実行のたびに現れるとは限らないので、次の順で原因を探す。

1. 失敗した実行の artifact とログから、`DATA RACE` を報告したパッケージとテストを特定する。
2. 失敗した実行と、直前に成功した実行の、それぞれのコミットを Actions の実行一覧で確かめる。原因はその範囲にある。
3. 手元で、該当パッケージを race 検出器付きで実行して再現する（`mise run test-go-package -- <package> --race`）。一度で現れなければ、繰り返し実行する。
4. 再現したら範囲を二分して原因のコミットを特定し、通常の issue として直す。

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

Docker Compose、Kubernetes、監視、負荷試験の検証は、イメージの取得と Docker の実行環境が必要で変更の頻度も低いので、集約タスクにも CI にも入れない。
`infra/` を変更したときは、対応するタスクを手元で実行する。
PostgreSQL のスキーマ収束（`check-schema`）だけは、データの意味に直結するため CI で実行する。

## 手元での再現

失敗したステップが呼ぶ `mise run <task>` を、同じ固定したツールのバージョンで実行する。

| 再現するもの | 手順 |
| --- | --- |
| 検査の選択 | `mise run plan-ci -- <base> <head>` の JSON を読む |
| 分割した Go のテストと照合 | `mise run test-go-shard -- 1/2`、`mise run test-go-shard -- 2/2`、`mise run merge-go-verification` の順に実行する |
| 最終チェック | `CI_NEEDS` に各ジョブの結果を含む `needs` JSON を渡して `mise run check-ci-results` を実行する |

検査を恒常的に無効化せず、不安定な検査は所有者と期限を持つ issue で修復または削除する。
