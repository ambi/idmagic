# インフラストラクチャガイド

この手引きは IdMagic のデプロイ、監視、セキュリティ設定を扱う。

## 構成の生成

複数の構成が使う値と段階ごとの値は [`parameters.ts`](parameters.ts) で編集する。
対象に固有の構成は[生成器とテンプレート](../tools/generate-infra/)が持つ。
生成先は単一ホストの Compose と OpenTofu のパラメーター、Cloud Run と GKE の OpenTofu、Kubernetes の定期バッチと GKE 用 overlay である。
生成物は Git で追跡し、差分をレビューする。

```bash
mise run generate-infra
mise run check-generated-infra
mise run check-single-host
mise run check-cloud-infra -- cloud-run
mise run check-cloud-infra -- gke
mise run check-k8s gke
```

シークレットの値、リリースのイメージ参照、OpenTofu の状態は適用先で管理する。
Cloud Run と GKE の適用前に必要な入力と順序は[運用手順](../docs/runbooks/cloud-deployment.md)を参照する。

## Kubernetes、監視、負荷スモークテスト

Kubernetes のベース構成は API、フロントエンドゲートウェイ、永続ジョブを処理する `worker` を独立した Deployment に分け、PostgreSQL と共通の OTLP 接続先を使用する。`worker` は実行レーンごとの Deployment（`idmagic-worker-{latency-sensitive,default,bulk}`）に分かれ、それぞれがメトリクス専用の Service を持つ。この Service は `/metrics` だけを公開し、アプリケーション用 HTTP エンドポイントは持たない。プラットフォームが参照先の Secret（`idmagic-<environment>-runtime-secrets`、`idmagic-<environment>-worker-secrets`）を作成した後にだけ、レンダリング済みの環境を適用する。シークレットの値、リリースイメージのダイジェスト、クラウド固有のデータベースエンドポイントは、このリポジトリには決して保存しない。

```bash
mise run check-k8s dev
# 対象プロジェクトと、公開された二つのイメージ参照を overlay に設定してから適用する。
mise run deploy-k8s dev
```

本番環境のレプリカ数は `infra/k8s/overlays/prod/` が持つ。API のレプリカ数は HorizontalPodAutoscaler が決めるため、Deployment に固定値を書かない。リリースパイプラインで本番オーバーレイのゼロダイジェストのプレースホルダーを置き換え、検証してから適用する。ロールバックでは直前のリリースのダイジェストオーバーレイを適用する。Kubernetes は以前の ReplicaSet を保持するため、必要なら直ちに `mise run rollback-k8s idmagic-api` を実行できる。

API は `/startupz`、`/livez`、`/readyz` を直接プローブする。その NetworkPolicy が受信を許可するのはフロントエンドゲートウェイと Prometheus のスクレイプ通信だけで、送信先は DNS と PostgreSQL に限る。各 `worker` レーンの NetworkPolicy が受信を許可するのは Prometheus のスクレイプ通信（`/metrics`、ポート 8080）だけで、送信先は DNS と PostgreSQL に限る。`worker` はアプリケーションの通信を処理しないため、レディネスプローブとライブネスプローブを持たない。

`infra/k8s/monitoring` は Docker の例と同じ HTTP RED、認証記録ルール、アラートルールに加え、レーンごとのジョブのゴールデンシグナル（キュー深度、取得レイテンシー、失敗率、再試行率）をまとめる。`TokenLatency`、`TokenErrorRate`、`LoginLatency`、`LoginErrorRate`、可用性の証跡を、リクエスト率、エラー率、レイテンシー、ログイン、トークンの各パネルに対応付ける。`monitoring/operator` ディレクトリは Prometheus Operator がインストール済みの場合にだけ適用する。その `idmagic-worker` ServiceMonitor は 3 個のレーンの Service をすべて対象とする。それ以外の場合は、Prometheus が `idmagic-api` と `idmagic-worker-{latency-sensitive,default,bulk}` の Service にある `/metrics` をスクレイプするよう設定する。

```bash
mise run check-monitoring
mise run deploy-monitoring
mise run deploy-monitoring-operator # Prometheus Operator を使う場合だけ
```

k6 スモークテストは、テナント内に閉じた 1 組の seed フィクスチャーを使い、認可コードと S256 PKCE、リフレッシュトークンのローテーション、クライアントクレデンシャルズを扱う。デフォルトのクライアントには開発用 seed の固定 UUID を使い、テナントをまたぐデータの作成や再利用は行わない。最初に、意図的に seed を投入した開発環境の対象を起動する。デフォルト値を使えない場合は、使い捨てのフィクスチャー用資格情報だけを環境変数で渡す。

```bash
mise run test-k6-smoke # デフォルト値: http://host.docker.internal:8080/realms/default
# ローカルの `mise run dev-memory` API: mise run test-k6-smoke http://host.docker.internal:8081 http://localhost:5173
mise run check-k6
```

スモークテストのしきい値は [SLO-TOKEN-LATENCY と SLO-PRIMARY-ERRORS](../docs/requirements/quality.md#サービス目標) から導く。数値はここに再掲せず、`load/k6/oauth-smoke.js` が持つ値がその目標に由来することだけを記録する。CI はフィクスチャーを用意した後、隔離したサービス URL に対して同じレシピを実行する。本番テナントに対して実行してはならない。

宣言的な PostgreSQL スキーマだけを再適用する。

```bash
docker compose -f infra/docker/docker-compose.dev.yaml run --rm schema
```

Docker Compose のスタックに対して OAuth / OIDC のデモスクリプトを実行する。

```bash
BASE=http://localhost:8080 ./demo.sh
```

## 設計

単一ホストの構成は `infra/deploy/single-host/` にあり、[構築と運用の手順](../docs/runbooks/single-host.md)から適用、後退、バックアップと復元を実行する。
`mise run check-single-host` が Compose、Caddy、OpenTofu を検証する。
開発用 Compose は本番に使わない。

## テナントのサブドメインルーティング

Ingress に `*.${TENANT_BASE_DOMAIN}` のワイルドカード DNS とワイルドカード TLS 証明書がある場合にだけ `TENANT_BASE_DOMAIN` を設定する。エンドポイント形式が `subdomain` のテナントには `{realm}.${TENANT_BASE_DOMAIN}` だけで到達でき、パス形式のテナントには `/realms/{realm}` だけで到達できる。アプリケーションはテナントのレスポンスに `Vary: Host` を返すため、CDN やリバースプロキシはキャッシュキーにホストを含めなければならない。証明書の発行と更新はプラットフォームの責任である。

エンドポイント形式を変えると、発行者、Cookie のスコープ、WebAuthn の RP ID が変わる。システムテナントのコンソールで切り替える前に、RP メタデータの変更とパスキーの再登録を調整する。

これらの構成ファイルが実装する横断的なランタイムの設計は、ここではなくリポジトリの設計記録に記載する。実行単位は [Runtime Architecture](../docs/design/architecture/runtime.md)、高可用性は [Availability Design](../docs/design/reliability/availability.md)、HTTP とネットワーク境界は [Network Design](../docs/design/infrastructure/network.md)、リクエストの相関付けと信号の契約は [Observability Design](../docs/design/observability/) を参照する。この文書には、スタックを動かすコマンドと設定手順を記載する。
