# ローカル開発

## 環境の準備

ツールのバージョンとコマンドは `mise.toml` が一次情報である。ただし **mise 自身は `mise.toml` では導入できない**ので、最初の 1 つだけは外から入れる。

```bash
curl https://mise.run | sh
```

`mise.toml` は `min_version` で必要な下限を宣言している。これより古い mise は設定を読んだ時点で止まるので、上のコマンドで入れ直す。

続けて、固定したツールとリポジトリの依存を導入する。

```bash
mise install
mise run setup
```

利用できる処理は `mise tasks` で確認する。Go、Bun、Docker、各種生成器を直接呼ばず、対応する `mise run <task>` を使う。

## ローカルスタック

組み込み PostgreSQL、バックエンド API、永続ジョブのワーカー、フロントエンドを含む Docker 不要のローカルスタックを起動する。

```bash
mise run dev
```

初回実行時は組み込み PostgreSQL のバイナリと、同じリリースの supervisor をダウンロードする。
embedded-postgres v2 がバイナリキャッシュの展開をプロセス間で排他し、supervisor が親プロセス終了後の PostgreSQL の停止を担う。
開発用とテスト用のキャッシュは v1 と分け、データと作業領域は実行ごとに分離する。
開発データは一時的で、スタックの停止時に削除される。
ブラウザーで <http://localhost:5173/> を開き、ローカルデモ認証を選択する。
`alice` はテナント管理者、`root` はテナント管理者とシステム管理者を兼ね、どちらも開発用パスワードは `demo-password-1234` である。
システムコンソールは MFA で成立した認証を求めるので、`root` では先に `/account/security` で認証アプリを登録する。

目的に応じて次のスタックも使える。

```bash
mise run dev-memory
mise run dev-compose
mise run demo-ciba
```

`dev-memory` は永続ジョブとワーカーを使わない最小構成である。`dev-compose` は PostgreSQL、OpenTelemetry Collector、Prometheus、API、フロントエンドゲートウェイを <http://localhost:8080/> で起動する。

### MCP Gateway

MCP Gateway は IdMagic と別のプロセスで動くので、`mise run dev` では起動しない。
`mise run dev` か `mise run dev-memory` を動かしたまま、別の端末で次を実行する。

```bash
mise run dev-mcp-gateway
```

管理画面は <http://localhost:8090/t/default/admin> に開く。
ログインできるのは、`alice` だけである。
設定は専用の一時的な DB に保存し、停止すると消える。
手元の MCP サーバーも上流に登録できるよう、ループバックへの接続を許す。

### 転送プロキシが必須の環境

外向きの通信に `HTTP_PROXY`／`HTTPS_PROXY` が必須のネットワークでも、そのままの環境変数でローカルスタックを動かせる。
`mise.toml` の `[env]` が、すべての `mise run` の環境へ `localhost,127.0.0.1,::1` を `NO_PROXY`／`no_proxy` へ連結するため、タスクからの localhost への待ち合わせと検査は利用者の `NO_PROXY` の値によらず直接接続する。
Go と curl は小文字の `no_proxy` を優先するので、両方へ同じ値を入れている。
`mise install`、`go mod download`、`bun install` など外部への取得は環境のプロキシをそのまま使う。

`docker compose -f infra/docker/docker-compose.dev.yaml build` は、compose の `build.args` で `HTTP_PROXY`／`HTTPS_PROXY`／`NO_PROXY` をビルドへ渡し、イメージ内の `go mod download` や `bun install` がプロキシを通る。
イメージの pull 自体は Docker デーモン側のプロキシ設定に従う。

起動したサーバー自身の外向きの通信も、同じ `HTTP_PROXY`／`HTTPS_PROXY`／`NO_PROXY` を読む。
宛先が非公開アドレスへ解決する場合はプロキシ経由でも拒否する。規則は [REQ-SYSTEM-038](../modules/system/features/startup-configuration.md#req-system-038-外向きの-http-通信は運用者の転送プロキシを検査済みの宛先に限って使う) が定める。

## ビルドと検証

```bash
mise run build-go
mise run build-ui
mise run verify
```

通常の Go 検証では Docker を使う OpenLDAP 試験を実行しない。
OpenLDAP の結合試験と Connector の E2E を検証するときは、Docker CLI と接続先の Docker エンジンを用意し、エンジンを起動してから次を実行する。
Docker のエンジンと CLI はホスト環境で管理し、リポジトリの `setup` ではインストールしない。

```bash
mise run test-go-openldap
```

このタスクは隔離した OpenLDAP コンテナを起動し、試験終了時に削除する。
Docker に接続できない場合はスキップせず失敗する。
イメージの初回取得にはネットワーク接続が必要である。
実行する試験の水準と個別タスクは[OpenLDAP 試験の実行区分](testing.md#openldap-試験の実行区分)に従う。
`mise run verify-full` は通常検証、OpenLDAP の専用試験、ブラウザー E2E をまとめて実行する。

Go のバージョン情報は `VERSION`、`GIT_COMMIT`、`BUILD_DATE` から埋め込む。`VERSION` を指定しなければ開発用の `0.0.0-dev` になる。リリース用の値と成果物の扱いは [リリース](release.md) が定める。

依存の準備、局所検証、並列タスクの引数、失敗の収集は[検証の進め方](specification-first-workflow.md#検証の進め方)に従う。
最終検査とブラウザー E2E の範囲は[最終検査の選択](specification-first-workflow.md#最終検査の選択)、Go の `-race` の有無は[通常テストと race 検査](testing.md#go-の通常テストと-race-検査)で判断する。

ゲートごとの所要時間は次で測る。

```bash
mise run time-verify
```

lint のアナライザー別のログが必要なら、`GL_DEBUG=goanalysis/analyze mise run lint-go` を実行する。
コールド実行を測る場合は、先に `mise run clean-lint-cache` を実行する。

issue 着手時の読む節と検証候補は、[作業文脈の導出](task-context.md#起点と追加取得)から取得する。

## 生成の関係

生成物は編集せず、入力を変更して対応するタスクで再生成する。

```mermaid
flowchart LR
  TypeSpec[spec/**/*.tsp] --> OpenAPI[spec/generated/openapi]
  TypeSpec --> Contract[生成された経路メタデータ]
  Canonical[docs/**/*.md] --> Site[site/]
  Config[起動時設定の宣言] --> ConfigReference[設定リファレンス]
  SQL[SQL クエリとスキーマ] --> SQLC[sqlc 生成コード]
  Routes[フロントエンドの経路定義] --> RouteTree[生成された経路ツリー]
```

| 変更した入力 | 再生成 |
| --- | --- |
| TypeSpec または一次情報の Markdown | `mise run build-site`。TypeSpec の操作を変えたときは `mise run generate-contract` も実行する |
| 起動時設定の宣言 | `mise run generate-config-reference` |
| SQL または sqlc のクエリ | `mise run generate-sqlc` |
| フロントエンドの経路 | `mise run generate-routes` |

生成結果を含むかどうかは各タスクの所有規則に従う。`spec/generated/` と `site/` は追跡しない派生表示であり、リリース用の OpenAPI 互換性ベースラインは [リリース](release.md) でだけ更新する。

## 外部サービスのローカル代替

メール配信の確認には Mailpit などのローカル SMTP サーバーを使い、本番の資格情報を開発環境へ持ち込まない。起動時設定の型、デフォルト値、条件付き要件、機密区分は [設定リファレンス](../operations/configuration.md) を参照する。
