# デプロイメントアーキテクチャ

この文書は、[ランタイムアーキテクチャ](runtime.md)が宣言する実行単位を、どこへ置き、どうつなぐかを示す。
プロファイルごとの構成では、この文書が構成要素の配置と接続を、[プラットフォーム設計](../infrastructure/platform.md)が各構成要素の実現方式と選定理由を担当する。
`infra/` の下にある Docker Compose ファイル、Kubernetes マニフェスト、OpenTofu を、この文書では**構成ファイル**と呼ぶ。

## 共通トポロジー

**共通トポロジー**は、どのデプロイ先でも共通する公開入口と、実行単位の起動の対応である。
実行単位と通信の全体は、[ランタイムアーキテクチャの通信](runtime.md#通信)の Container 図で示す。
配置では、次の順序を保つ。

1. 利用者と管理者のブラウザーと連携アプリケーションは、同じエッジへ到達する。
2. エッジは TLS を終端し、健全な `idmagic-frontend` へ送る。単一ホストは frontend の Caddy がエッジを兼ねる。開発用 Compose は TLS を使わない。
3. リリース工程は、新しい API の起動前に `psqldef` でスキーマを適用する。
4. 環境の初回には `idmagic-seed` を起動する。ローカル Docker Compose は API の起動時に初期投入を行う。
5. スケジューラーは保守処理ごとに `idmagic-batch` を起動する。一回限りの処理は完了後に停止する。

### 構成要素

| 構成要素 | 実行形態 |
| --- | --- |
| エッジ | デプロイ先のロードバランサーまたは Ingress |
| `idmagic-frontend`、`idmagic-api` | 複数インスタンスの常駐プロセス |
| `idmagic-worker` | 実行レーン（`latency_sensitive`、`default`、`bulk`）ごとの常駐プロセス。台数はレーンごとに決める |
| `idmagic-batch` | スケジューラーが処理ごとに起動する一回限りのプロセス |
| `idmagic-seed` | 環境の作成直後に一度だけ起動するプロセス |
| `idmagic-mcp-gateway` | 任意で置く常駐プロセス。IdMagic のデプロイ構成には含まれず、自身の DB を使い、運用者が[手引き](../../runbooks/mcp-gateway.md)に従って別に配置する |
| `psqldef` | リリースごとに、新しい API の起動前に一度だけ起動するプロセス |
| PostgreSQL | デプロイ先のマネージドサービスまたはオペレーター |

レーンが与える隔離と順序の扱いは[Jobs の内部設計](../../modules/jobs/features/queue.md#実現方式)で定める。
ローカル Docker Compose と段階 1、2 は、一つのプロセスで全レーンを処理する。
フロントエンドゲートウェイの中継パスは設定上の許可リストで管理し、経路の契約は[フロントエンド設計](../application/frontend.md#ページの一覧)で定める。

## デプロイプロファイル

共通トポロジーの各構成要素を、具体の製品とリソースへ割り当てた構成を**デプロイプロファイル**と呼ぶ。
稼働環境を三段階に分ける。
各段階の参照構成を、リポジトリのパラメーター定義と対象ごとの構成から生成する。

| プロファイル | 構成ファイル | 用途 | 検証状況 |
| --- | --- | --- | --- |
| 1. 単一ホスト | `infra/deploy/single-host/` | GCE 一台を Ansible で構成し、Compose の PostgreSQL と Caddy を同居させる | 構成ファイルあり。静的検査とローカル Ubuntu VM での構築、再適用、ドリフト修正を確認済み。GCP は未適用 |
| 2. 中間 | `infra/deploy/cloud-run/` | 外部 HTTPS ロードバランサー、Cloud Run の frontend と API、常時一台の worker pool、小規模 Cloud SQL | ローカルで OpenTofu の検証と模擬 plan を実施。GCP は未適用 |
| 3. 想定規模 | `infra/deploy/gke/`、`infra/k8s/overlays/gke/` | GKE Autopilot と冗長 Cloud SQL。汎用 Kubernetes の本番用 overlay を土台にする | ローカルで OpenTofu の検証と模擬 plan、マニフェストの描画を実施。GCP は未適用 |
| ローカル Docker Compose | `infra/docker/` | 開発専用。デモと復元試験 | `mise run check-compose` と日常の開発で使用 |
| 汎用 Kubernetes | `infra/k8s/` | 段階 3 の土台 | 描画とスキーマの検査のみ。実環境で未検証 |

移行の指標と費用は[段階を上がる条件](../infrastructure/platform.md#段階を上がる条件)で扱う。
適用と復元の手順は[単一ホスト](../../runbooks/single-host.md)と[Cloud Run と GKE](../../runbooks/cloud-deployment.md)に分ける。

汎用 Kubernetes の dev は縮小した API を試す構成で、prod は API の HPA、frontend と worker の冗長性、レーンごとの worker と中断予算を保つ構成である。
最小 Autopilot は費用比較の条件であり、専用 overlay は作成していない。
既存 overlay のレプリカ、要求量、HPA、PDB、レーン設定はそれぞれの用途に合わせて維持する。
dev と prod はそれぞれ 22 リソースの描画とスキーマ検査を通過した。

### 単一ホストの配置

```mermaid
flowchart TB
  Browser["ブラウザーと連携先"] -->|HTTPS| Caddy["frontend<br/>Caddy と証明書の永続ボリューム"]
  Caddy --> Api["api"]
  Schema["毎回のデプロイの psqldef"] --> Pg[("PostgreSQL<br/>永続ボリューム")]
  Api --> Pg
  Worker["worker<br/>全レーン"] --> Pg
  Timer["ホストの systemd timer"] --> Batch["batch"]
  Batch --> Pg
  Timer --> Backup["pg_dump とマスター鍵の保管"]
  Pg --> Backup
  Backup --> Bucket["専用 GCS バケット"]
```

API と PostgreSQL にホストへの公開ポートはない。
VM の永続ディスクに DB、Caddy の証明書、外部から配置したマスター鍵を置く。
初期化は `idmagic-seed` の bootstrap を明示的に実行し、デモ用の初期データは常設しない。

キャパシティ算出の設計入力である[想定ワークロード](../performance/capacity.md#想定ワークロード)とは別の概念である。
前者は想定する負荷、デプロイプロファイルは構成要素の置き場所を指す。

### 構成要素の配置先

構成ファイルがまだ無い配置は、末尾に（仮）と書く。

| 構成要素 | ローカル Docker Compose | 汎用 Kubernetes | Google Cloud |
| --- | --- | --- | --- |
| エッジ | 設けない。`frontend` サービスがホストのポートを直接開く | クラスターの Ingress。構成ファイルは宣言しない | GKE Ingress で構成する外部アプリケーションロードバランサー |
| `idmagic-frontend` | `frontend` サービス | Deployment と Service `idmagic-frontend` | 汎用 Kubernetes と同じ |
| `idmagic-api` | `api` サービスの単一インスタンス | Deployment と Service `idmagic-api` | 汎用 Kubernetes と同じ |
| `idmagic-worker` | `worker` サービス。一つのプロセスで全レーンを処理する | レーンごとの Deployment `idmagic-worker-latency-sensitive`、`-default`、`-bulk` | 汎用 Kubernetes と同じ |
| `idmagic-batch` | 常設のサービスとして実行しない | 保守処理ごとの CronJob | 汎用 Kubernetes と同じ |
| `idmagic-seed` | 独立して実行しない。`api` が起動時に `SEED_PROFILE` の投入を一度だけ行う | 初回だけ起動する Job（仮） | 汎用 Kubernetes と同じ（仮） |
| `psqldef` | `schema` サービス | リリースパイプラインが起動する Job（仮） | GKE 向け overlay が宣言する Job |
| PostgreSQL | `postgres` サービス | [CloudNativePG のクラスター](../infrastructure/platform.md#汎用-kubernetes)（仮） | Cloud SQL for PostgreSQL |

seed の実行単位はバックエンドのイメージに含める。

### プロファイルごとの構成

各図の破線の要素は（仮）であり、構成ファイルがまだ無い。
プロファイルの図は、通信、基盤からの制御、未作成の構成要素を一図で区別するため、flowchart を使う。

#### ローカル Docker Compose

一台のホストに全サービスを並べる。
`frontend` サービスの Caddy が同一オリジンを組み立て、エッジは設けない。

```mermaid
flowchart TB
  Browser["ブラウザー"] --> Caddy["frontend<br/>Caddy"]
  Caddy -->|API の経路だけを中継| Api["api<br/>idmagic"]
  Schema["schema<br/>psqldef"] -->|起動前に一度だけ適用| Pg[("postgres")]
  Api --> Pg
  Worker["worker<br/>一つのプロセスで全レーン"] --> Pg
  subgraph Obs["オブザーバビリティのコンテナ群"]
    Otel["otel-collector"]
    Prom["prometheus"]
    Alloy["alloy"]
    Loki["loki"]
    Graf["grafana"]
  end
  Api -->|OTLP| Otel
  Worker -->|OTLP| Otel
  Prom -->|/metrics を定期取得| Api
  Prom -->|/metrics を定期取得| Worker
  Alloy -->|Docker Engine API から全コンテナのログ| Loki
  Graf --> Prom
  Graf --> Loki
```

`schema` が正常終了するまで、`api` と `worker` は起動しない。
ローカルプロファイルのログ収集経路は[ログ設計](../observability/logging.md#収集経路)で定める。

#### 汎用 Kubernetes

クラウド事業者に依存しない構成である。
エッジはクラスターの Ingress に任せる。

```mermaid
flowchart TB
  Ingress["クラスターの Ingress<br/>エッジと TLS 終端"] --> SvcF["Service<br/>idmagic-frontend"]
  SvcF --> DepF["Deployment<br/>idmagic-frontend"]
  DepF -->|BACKEND_ADDRESS| SvcA["Service<br/>idmagic-api"]
  SvcA --> DepA["Deployment<br/>idmagic-api"]
  Hpa["HorizontalPodAutoscaler"] -.->|レプリカ数を決める| DepA
  PdbA["PodDisruptionBudget"] -.->|最小限の稼働数を守る| DepA
  DepA --> Pg[("PostgreSQL<br/>CloudNativePG")]
  subgraph Lanes["レーンごとの Deployment"]
    L1["idmagic-worker-latency-sensitive"]
    L2["idmagic-worker-default"]
    L3["idmagic-worker-bulk"]
  end
  Lanes --> Pg
  PdbL["PodDisruptionBudget"] -.->|最小限の稼働数を守る| L1
  Cron["CronJob<br/>idmagic-batch"] --> Pg
  SchemaJob["Job<br/>psqldef"] --> Pg
  SeedJob["Job<br/>idmagic-seed"] --> Pg
  Cm["ConfigMap<br/>idmagic-runtime"] -.->|環境変数| DepA
  Sec["Secret<br/>プラットフォームが先に作る"] -.->|環境変数| DepA
  Np["NetworkPolicy"] -.->|受信元と送信先を限る| DepA
  Np -.-> Lanes
  Prom["Prometheus"] -->|レーンごとの Service の /metrics を定期取得| Lanes
  classDef tentative stroke-dasharray: 5 5
  class Pg,SchemaJob,SeedJob tentative
```

`latency_sensitive` だけが PodDisruptionBudget を持つのは、ノードの退避やロールアウトの最中も、このレーンの処理枠を一つ以上残すためである。

#### Google Cloud

汎用 Kubernetes の構成を GKE Autopilot で動かし、エッジ、データベース、シークレット、鍵をマネージドサービスに任せる。
構成ファイルがまだ無いため、この構成は全体が（仮）である。

```mermaid
flowchart TB
  Clients["利用者と管理者のブラウザー<br/>連携アプリケーション"] --> Lb["外部アプリケーションロードバランサー<br/>GKE Ingress で構成、TLS 終端"]
  Cdn["Cloud CDN<br/>静的アセットのキャッシュ"] -.-|バックエンドサービスに付ける| Lb
  Armor["Cloud Armor<br/>WAF とレート制限"] -.-|バックエンドサービスに付ける| Lb
  subgraph Gke["GKE Autopilot リージョンクラスター"]
    Front["idmagic-frontend"]
    Api["idmagic-api"]
    subgraph Lanes["レーンごとの Deployment"]
      L1["latency_sensitive"]
      L2["default"]
      L3["bulk"]
    end
    Cron["idmagic-batch<br/>CronJob"]
    SchemaJob["psqldef<br/>Job"]
    SeedJob["idmagic-seed<br/>Job"]
  end
  Lb --> Front
  Front -->|API の経路だけを中継| Api
  Api --> Sql[("Cloud SQL for PostgreSQL<br/>REGIONAL、プライベート IP")]
  Lanes --> Sql
  Cron --> Sql
  SchemaJob --> Sql
  SeedJob --> Sql
  Sm["Secret Manager"] -.->|Kubernetes Secret へ同期| Api
  Api --> Kms["Cloud KMS"]
  Gmp["Managed Service for Prometheus"] -->|/metrics を定期取得| Api
  Gmp -->|/metrics を定期取得| Lanes
```

各構成要素の説明と、GKE Autopilot を採った判断は[プラットフォーム設計](../infrastructure/platform.md#google-cloud)に書く。

## デプロイの不変条件

どのプロファイルでも守る条件である。

| 不変条件 | 違反時の影響 |
| --- | --- |
| `idmagic-api` を複数インスタンスで動かすなら `PERSISTENCE=postgres` にする | メモリ実装はインスタンス間で状態を共有しないため、認証セッションや認可コードを作ったインスタンス以外へリクエストが届いた時点で、その状態は見つからない |
| `idmagic-api` のレプリカ数は HorizontalPodAutoscaler だけが決め、Deployment には書かない | 両方が値を持つと、構成ファイルを適用するたびにレプリカ数が固定値へ戻され、自動スケールが決めた数と取り合いになる |
| シークレットは環境ごとの外部の Secret から注入し、構成ファイルには値を書かない | Git の履歴へ入った値は後から取り消せず、リポジトリを読める全員が読める |
| `idmagic-frontend` は `MetricsExposition` の経路を中継しない | 指標の公開では認証しないため、公開入口から読めると運用の内情が外部へ出る |
| ロードバランサーへ受付の停止を伝えてから、処理中のリクエストを終わらせる | 逆の順序では、ロードバランサーがまだ振り分けてくるリクエストを、閉じた受け口が拒否する |
| スキーマの変更は、新旧のアプリケーションが同時に動ける拡張と縮小の段階に分ける | ローリング更新の途中では新旧両方のバージョンが同じデータベースを読み書きするため、片方しか解釈できない形へ一度に変えると、更新中のリクエストが失敗する |

## 関連文書

各プロファイルの構成要素の実現方式と選定理由は[プラットフォーム設計](../infrastructure/platform.md)で、エッジ、ファイアウォールルール、DNS は[ネットワーク設計](../infrastructure/network.md)で定める。
負荷に応じた拡張は[スケーリング・負荷設計](../performance/scaling.md)で、障害時の配置と切替は[可用性設計](../reliability/availability.md)で定める。
