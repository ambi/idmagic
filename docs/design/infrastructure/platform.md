# プラットフォーム設計

## 対象範囲

IdMagic を動かすコンピューティング、ストレージ、コンテナイメージのサプライチェーン、サービスアカウントと IAM、リリース、構成管理を扱う。
デプロイプロファイルの一覧、構成要素の配置と接続は[デプロイメントアーキテクチャ](../architecture/deployment.md)で定める。
この文書は配置先の表を繰り返さず、各構成要素の実現方式と選定理由を定める。
エッジ、セグメンテーション、ファイアウォールルール、DNS は[ネットワーク設計](network.md)で定める。

## この文書の読み方

表の内容の末尾にある（仮）は、この文書が選んだ案であり、構成ファイルにもコードにもまだ反映していないことを示す。
適用済みでも検証済みでもなく、採用する環境が決まった時点で、この案を出発点にして確定する。
（仮）の付かない行は、構成ファイルかコードがすでにそう実装している。
選ぶ材料がまだ無い行は「未決定」と書き、何が揃えば選べるかを添える。

設定値は生成に使うパラメーター定義か、対象に固有の構成に置く。
この文書は、構成の責務と方式を扱う。
変更と再生成の入口は[インフラストラクチャガイド](../../../infra/README.md#構成の生成)を参照する。

## プロファイルの比較

稼働環境は次の順に拡張する。
後続の表でいう Google Cloud は、特記しない限り段階 3 を指す。
ローカル Compose は開発専用、汎用 Kubernetes は段階 3 の土台として残す。

| 段階 | 実現方式 | 制約 |
| --- | --- | --- |
| 1. 単一ホスト | GCE `e2-small`、永続ディスク、Compose、同居する PostgreSQL、Caddy | ホスト障害と更新中の停止を受容する。全レーンを一つの worker で処理する |
| 2. 中間 | 外部 HTTPS ロードバランサー、Cloud Run、常時一台の worker pool、小規模 Cloud SQL | レーンの隔離と長い終了猶予を要求しない段階で使う |
| 3. 想定規模 | GKE Autopilot と Cloud SQL の冗長化構成 | レーン、HPA、終了猶予を分ける |

### 段階を上がる条件

閾値は[キャパシティ設計](../performance/capacity.md)を基にした暫定値で、実測後に見直す。

| 移行 | 観測する指標と判断 |
| --- | --- |
| 1 から 2 | 月間停止時間が利用側の許容値を超える、または CPU 70% 以上、メモリ 80% 以上が 15 分続く。DB と worker を含む使用量を測り、設定不備を除く |
| 2 から 3 | ジョブの待ち時間がレーンの目標を 15 分超過し bulk が他のレーンを圧迫する、必要な終了猶予が Cloud Run の 10 秒を超える、または PostgreSQL キューを基準に台数を増減する必要がある |

ホスト障害を受容できないときは、段階 2 で DB の単一障害点が残らない構成と費用を再評価する。
必要なら段階 2 を経ず段階 3 へ進む。

### 段階間の移行

1. 同じ PostgreSQL メジャーバージョンの Cloud SQL に空 DB を用意し、マスター鍵と署名鍵を含む復元を隔離環境で試す。
2. 同じダイジェストの API と全レーン worker を移行先に置く。段階 3 ではレーン、終了猶予、スケールを設定する。
3. 書き込みと worker、batch を止め、最後の `pg_dump` を復元する。整合性検査、discovery と代表経路を確認する。
4. ホスト名と issuer を保ったまま DNS を切り替え、TTL が経過するまで旧環境を止めたまま残す。
5. 移行先が書き込みを受ける前なら旧環境を再開できる。受けた後は差分を旧 DB へ戻す計画なしに DNS だけを戻さない。

sslip.io のテスト名から本番名へ変えるときは issuer と WebAuthn RP ID が変わるため、テストデータを再利用せず新しい環境を作る。

### 単一ホストの実現方式

OpenTofu が専用プロジェクト、状態保存用バケット、VM、ネットワーク、IAM を管理する。
最初の bootstrap の状態はバケット作成後に GCS へ移す。
Ansible は運用端末から IAP と OS Login で接続し、同じ playbook で初回のパッケージ導入、設定変更、ドリフト修正を行う。
既存の Ubuntu イメージが備える SSH と Python を接続に使う。

| 道具 | 所有する対象 |
| --- | --- |
| OpenTofu | クラウドリソースと OS Login の VM メタデータ |
| Ansible | Ubuntu パッケージ、ディレクトリ、権限、unit、リリースとシークレットの配置、デプロイと切り戻しの順序 |
| Dockerfile | CI が作る実行イメージ |
| Compose | サービス、ネットワーク、永続ボリューム、スキーマ適用と復元の実行単位 |
| systemd | Docker の自動起動とバックアップ、保守バッチの時刻 |

定期処理用の実行ファイルは、Ansible が用意した Compose を呼び出し、VM 内の排他とバックアップの梱包および送信を担当する。
運用者の端末と VM 内の保護されたファイルだけに、初回配置のシークレットを置く。
Ansible はシークレットの転送と関連コマンドでログと差分表示を抑止する。
署名鍵は DB に置き、API、worker、batch、seed は同じマスター鍵を読む。
毎日、DB、マスター鍵、イメージのダイジェストを一組で非公開の暗号化された GCS バケットへ送る。
VM にはレジストリ単位の reader と専用バケット単位の objectCreator だけを付け、読み取りと削除は運用者が担う。
毎日の論理バックアップは最大約 24 時間の損失を許容する段階の方式で、本番の PITR の代替とはしない。

main の push で CI が二つのイメージを公開し、PR はビルドだけを行う。
Workload Identity はリポジトリと main の push に限定し、公開用アカウントにはレジストリ単位の writer だけを付ける。
VM はメタデータの短命トークンで pull し、デプロイ後に Docker の認証ファイルを消す。

### 単一ホストの費用

単一ホストと GKE の比較は[費用](#費用)を参照する。

| 観点 | ローカル Docker Compose | 汎用 Kubernetes | Google Cloud |
| --- | --- | --- | --- |
| コンピューティング | 一台のホストの Docker。各サービスは一インスタンス | 構成要素ごとの Deployment と、保守処理ごとの CronJob | GKE Autopilot のリージョンクラスター。汎用 Kubernetes のマニフェストに GKE 向けの overlay を重ねる（仮） |
| データベース | `postgres` コンテナ。永続ボリュームを宣言しないため、停止すると状態が消える | CloudNativePG オペレーターが管理する PostgreSQL クラスター（仮） | Cloud SQL for PostgreSQL。可用性の種類を REGIONAL（同期スタンバイ）にする |
| スキーマ適用 | `schema` サービスが `psqldef` を実行し、その正常終了を `api` と `worker` の起動条件にする | リリースパイプラインが `psqldef` の Job を起動し、完了を待ってから Deployment を更新する（仮） | 汎用 Kubernetes と同じ（仮） |
| スケール単位 | 独立に増減できる単位がない | `idmagic-api` は HorizontalPodAutoscaler、`idmagic-worker` はレーンごとの Deployment、`idmagic-frontend` はレプリカ数で増減する。PodDisruptionBudget が、計画的な中断のときに最小限の稼働数を守る | 汎用 Kubernetes と同じ。ノードの台数は Autopilot が Pod の要求量から決める |
| メトリクスとログの収集経路 | `api` と `worker` が OTLP をコレクターへ送る。Prometheus が `/metrics` を定期的に取得する。ログは[ログ設計の収集経路](../observability/logging.md#収集経路)に従う | `/metrics` は Prometheus または ServiceMonitor が取得する。ログは[ログ設計の収集経路](../observability/logging.md#収集経路)に従う | `/metrics` は Managed Service for Prometheus が PodMonitoring の指定に従って取得し、コンテナの標準出力は Cloud Logging が収集する（仮）。シグナルの契約は[オブザーバビリティ設計](../observability/README.md)で定める |

ステートフルな基盤は、どのプロファイルでも PostgreSQL 一つである。
業務データ、BLOB、認証セッション、認可コード、ジョブのような短命状態を同じデータベースへ置き、二つ目のステートフル基盤は設けない。

開発用 Compose と Google Cloud の作成例は PostgreSQL のメジャー版を揃え、同じ版で SQL の互換性を確認する。
Cloud SQL の作成例は既存のカスタムマシン構成を使うため、Enterprise エディションを明示し、メジャー版からエディションが自動選択されることを避ける。

汎用 Kubernetes のマニフェストには、現在 PostgreSQL とスキーマ適用を定義していない。
これでは、このプロファイルだけでは IdMagic が動かない。
PostgreSQL は CloudNativePG で実行し、スキーマ適用と初期データ投入は Job として実行して（仮）、プロファイル単体で動く状態を目標にする。

## 命名とラベル

名前の組み立て規則は、構成ファイルに書く個々の名前と違い、構成要素を足すたびに再び使う決定である。

| 命名対象 | 命名規則 |
| --- | --- |
| Kubernetes の Deployment と Service | `idmagic-<構成要素>`。レーンを持つ構成要素は `idmagic-worker-<レーン>` とし、レーン名のアンダースコアをハイフンに置き換える |
| Kubernetes のラベルセレクター | `app.kubernetes.io/name` に製品名、`app.kubernetes.io/component` に構成要素を置き、この二つだけで選ぶ。`part-of` は選択に使わない |
| Kubernetes の Secret | `idmagic-<環境>-<用途>-secrets`。用途は `worker` とそれ以外で分ける |
| コンテナのポート | 番号ではなく名前で参照する。アプリケーション用は `http`、メトリクス専用は `metrics` |
| クラウドのリソース | `idmagic-<環境>-<リソースの種類>`（仮） |
| リソースのラベル | `env`、`component`、`owner`、`cost-center` の四つ（仮） |

ポートを名前で参照するのは、Probe と Service の定義がポート番号の変更に追従しなくて済むようにするためである。

## Probe（コンテナの状態確認）

Kubernetes がコンテナの状態を確かめるために、`idmagic-api` の HTTP エンドポイントを定期的に呼ぶ。

| Probe | エンドポイント | 判定内容 | 失敗時の動作 |
| --- | --- | --- | --- |
| `startupProbe` | `/startupz` | 初期化の完了 | 成功するまで他の Probe を評価しない。失敗が続くとコンテナを再起動する |
| `livenessProbe` | `/livez` | プロセスの応答可否。データベースの障害だけでは失敗としない | コンテナの再起動 |
| `readinessProbe` | `/readyz` | 新しいリクエストの処理可否。データベースに到達できなければ失敗とする | Service の振り分け先からの除外。コンテナは再起動しない |

`livenessProbe` と `readinessProbe` を分けるのは、データベースの障害でコンテナの再起動を繰り返させないためである。
再起動してもデータベースへ到達できない状態は直らず、復旧した時点で全インスタンスの再接続が一度に押し寄せる。

`idmagic-worker` はアプリケーションの HTTP エンドポイントを公開しないため、`livenessProbe` と `readinessProbe` を設定しない。
`idmagic-frontend` には現在 Probe を設定していない。
静的な経路で `readinessProbe` を設定する（仮）。

## リソース階層と環境の分離

Google Cloud ではプロジェクトが IAM、課金、API の有効化の単位になるため、プロジェクトの境界がそのまま環境の分離の単位になる。

| 項目 | 内容 |
| --- | --- |
| 環境の数と名前 | `development`、`staging`、`production` の三つ。同じ構成ファイルを段階的に適用するには、本番と同じ形をした手前の環境が要る。Kubernetes の `overlays/` は現在 `dev` と `prod` だけを持つ（仮） |
| 環境の分離単位 | 環境ごとに別のプロジェクトへ置く。プロジェクトをまたいで権限を与える操作が明示的になり、開発用の権限が本番へ及ばない（仮） |
| 共通プロジェクト | ネットワーク、セキュリティ（鍵とシークレット）、ログ、コンテナイメージの四つを、環境から独立したプロジェクトへ置く（仮） |
| フォルダー構成 | 組織の下に共通フォルダーと環境フォルダーを置く。組織のポリシー制約と階層型ファイアウォールポリシーを、フォルダーの単位で適用できる（仮） |
| 組織のポリシー制約 | 外部 IP の付与、サービスアカウント鍵の作成、バケットの一般公開、データベースの公開 IP を組織全体で禁じ、共有先を自組織のドメインに限る。いずれも一度作られると後から気付きにくい（仮） |
| リソースのラベル | 全リソースへ「命名とラベル」の四つのラベルを付け、費用をこの四つの軸で分けられるようにする（仮） |
| リージョンの数 | 単一のリージョンに閉じる。構成要素とデータベースの間の遅延と、リージョン間の転送料金を抑えるためである |
| 使うリージョン | `asia-northeast1`。主な利用者の所在と、データを国内に置く要求への備えによる（仮） |
| 複数リージョンへの展開 | 行わない。[可用性設計](../reliability/availability.md)が広域障害への要求を出していない段階で二重化すると、費用と切り替えの複雑さだけが増える。単一リージョンの構成はリージョン全体の障害に耐えられない、という制限を受け入れる（仮） |

## コンピューティング

| 項目 | 内容 |
| --- | --- |
| 構成要素ごとのリソースの要求量と上限 | `base/` が要求量と上限を宣言し、`overlays/prod/` が本番用の値で上書きする。GKE Autopilot は要求量に対して課金し、CPU とメモリの比が許容範囲から外れた要求は Autopilot が引き上げる |
| 要求量の根拠 | [キャパシティ設計](../performance/capacity.md#サイジング計算式)のサイジング計算式の前提値を暫定で使う。計算式が求める「レプリカあたりの持続可能な処理率」はまだ測っていないため、ステージングで測った後に置き換える（仮） |
| リクエストのタイムアウト | ロードバランサーのバックエンドのタイムアウトを、アプリケーションのリクエストのタイムアウトより長くする。短いと、アプリケーションが処理を続けているのにクライアントへ 502 が返る（仮） |
| コンピューティングクラス | Autopilot の汎用のコンピューティング プラットフォームから始める。負荷の傾向を測るまで、性能重視のクラスや Arm へ寄せる根拠がない（仮） |
| ノードの OS とパッチの適用 | 汎用 Kubernetes では、クラスターを提供する運用基盤が行う。GKE Autopilot では Google が行う |
| クラスターのアップグレード | リリースチャネルは Regular とし、メンテナンスの時間枠を利用の少ない時間帯に置く。自動アップグレードを止めると、サポート期間の切れたバージョンに取り残される（仮） |
| 終了猶予 | `terminationGracePeriodSeconds` が Pod の終了猶予を決め、アプリケーションの `DRAIN_GRACE_PERIOD_SECONDS` はその内側に収める |

## コンテナイメージのサプライチェーン

ソースコードからコンテナイメージを作り、各環境で起動するまでの経路である。

| 項目 | 内容 |
| --- | --- |
| バックエンドのベースイメージ | distroless の静的リンク用イメージ。使用するタグは [Dockerfile](../../../infra/docker/Dockerfile) で定める。CGO を使わない静的リンクの実行ファイルを置くため、シェルとパッケージ管理を含まないイメージで足りる |
| バックエンドのイメージに入る実行ファイル | `idmagic`、`idmagic-worker`、`idmagic-batch`、`idmagic-seed` |
| フロントエンドのイメージ | Caddy のイメージに、ビルドした静的アセットを入れる |
| レジストリ | Artifact Registry の東京リージョン。Kubernetes の `PROJECT_ID` は対象プロジェクトへ置き換える |
| 本番でのイメージの指定 | ダイジェストで固定する。`overlays/prod/` はダイジェストのプレースホルダーを持ち、リリースパイプラインが置き換える |
| 環境間でのイメージの同一性 | 同じダイジェストのイメージを三つの環境へ順に適用し、環境ごとにビルドし直さない（仮） |
| 脆弱性スキャン | レジストリへ登録した時点で走査し、深刻度が最も高い未修正の脆弱性を含むイメージは本番へ進めない。`mise run audit-dependencies` は依存関係を調べるが、イメージのレイヤーは走査しない（仮） |
| 署名と検証 | パイプラインがイメージに署名し、クラスターは署名の検証を通ったイメージだけを起動する。検証しないと、レジストリへ直接登録されたイメージを区別できない（仮） |
| ビルドの来歴 | どのコミットとどのビルダーから作ったかを記録した来歴を、イメージに添付する（仮） |

## サービスアカウントと IAM

| 項目 | 内容 |
| --- | --- |
| コンテナの実行ユーザー | root 以外で動かし、特権の昇格を禁じ、ルートファイルシステムを読み取り専用にし、Linux capability をすべて外す |
| Kubernetes の ServiceAccount | 汎用 Kubernetes のマニフェストでは全構成要素が `idmagic` を共有する。Kubernetes API を呼ばないため、Role を与えない |
| Google Cloud での実行主体 | GKE の Workload Identity Federation で、Kubernetes の ServiceAccount をそのまま IAM のプリンシパルとして扱う。構成要素ごとに権限を分けるため、GKE 向けの overlay で ServiceAccount を構成要素ごとに分ける（仮） |
| 運用者への権限の付与 | 職務ごとのグループ（基盤管理、運用、閲覧）へ与え、個人へ直接与えない。異動のたびに個人単位で外し忘れる余地を残さないためである（仮） |
| 本番への変更の経路 | 本番のリソースを変更するのはパイプラインのサービスアカウントだけとし、人には閲覧権限を与える。障害対応で人が変更するときは、期限付きで権限を昇格し、その記録を残す（仮） |
| パイプラインの認証 | 外部の CI からは Workload Identity 連携で認証し、長期間有効なサービスアカウント鍵を作らない。鍵ファイルは一度配ると回収できない（仮） |

構成要素ごとに必要な操作は次のとおりである。
どのロールがその操作を与えるかはクラウド事業者ごとに違うが、必要な操作の集合は変わらない。

| 構成要素 | データベース権限 | シークレット権限 | 鍵の権限 | その他の権限 |
| --- | --- | --- | --- | --- |
| `idmagic-api` | 接続、読み取り、書き込み | 起動時に使うシークレットの読み取り | 署名鍵を外部の鍵管理に置く場合の暗号化と復号 | なし |
| `idmagic-worker` | 接続、読み取り、書き込み | 起動時に使うシークレットの読み取り | 同上 | 下流の送信先の資格情報の読み取り |
| `idmagic-batch` | 接続、読み取り、書き込み | 起動時に使うシークレットの読み取り | 同上 | なし |
| `idmagic-seed` | 接続、書き込み | 起動時に使うシークレットの読み取り | なし | なし |
| `idmagic-frontend` | なし | なし | なし | なし（静的アセットはイメージに含む） |
| `psqldef` | DDL の実行 | DDL 用の接続情報の読み取り | なし | なし |

表で分けた目的は、与えない操作を明示することにある。
どの構成要素も、シークレットの一覧、鍵の作成と破棄、他の構成要素のシークレットを必要としない。
`idmagic-frontend` はデータベースへ接続する必要がまったくない。

運用者と管理者がプラットフォームをどう操作できるかは、ここでいう権限の話である。
IdMagic 自身が提供する認可は[認可設計](../security/authorization.md)で定め、混ぜない。

## ストレージ

| 項目 | 内容 |
| --- | --- |
| 業務データと短命状態 | すべて PostgreSQL に置く。構造は[データベース設計](../data/database.md)で定める |
| BLOB | PostgreSQL に置く。オブジェクトストレージを二つ目の状態の置き場所にしない |
| 静的アセット | `idmagic-frontend` のイメージへビルド時に入れ、オブジェクトストレージへ別に置かない。キャッシュは[ネットワーク設計](network.md)で定める |
| 保存データの暗号化 | データベースを、共通プロジェクトの鍵による顧客管理の暗号鍵（CMEK）で暗号化する（仮）。鍵の管理主体とローテーションは[シークレット設計](../security/secrets.md)が決める |
| Kubernetes Secret の保護 | クラスターのアプリケーション層のシークレット暗号化を有効にし、共通プロジェクトの鍵で暗号化する。Secret Manager から同期した値がクラスター内にも置かれるためである（仮） |
| ストレージの増加 | 自動増加を有効にし、使用率が上限に近づいた時点で通知する。自動増加だけに任せると、増え続ける原因に気付かない（仮） |
| 保持期間 | 値は各モジュールの仕様と[品質要件](../../requirements/quality.md)で、値を変えるときの順序は[データライフサイクル設計](../data/lifecycle.md#保持期間を変えるときの順序)で定める |

## バックアップと復旧

| 項目 | 内容 |
| --- | --- |
| 取得の手段 | バックアップ処理が `pg_dump` の出力と、検証用のチェックサムを作る |
| 定期実行 | マネージドサービスの自動バックアップを日次で取り、ポイントインタイムリカバリを併用する。スクリプトは、論理的な取り出しと復元試験のために残す（仮） |
| 保管先 | 本番のバックアップを別のリージョンへ複製する。リージョン全体の障害では、同じリージョンの複製ごと失われる（仮） |
| 保持期間 | 運用者が復旧要件と配置の消去方針から有限の上限を決め、バックアップの運用開始前に保存先へ設定する。製品共通のデフォルト値は設けない |
| 期限切れの削除 | 運用者が保管先のライフサイクル機能やマネージドサービスの保持設定を使う。複製先、オブジェクトの旧バージョン、WAL アーカイブも対象に含め、期限切れのバックアップを復元に利用できないことを確認する。アプリケーション独自の保存管理と削除処理は設けない |
| 復元試験 | 月に一度、取得したバックアップから復元し、`mise run restore-drill` と同じ手順で確かめる（仮） |
| 復旧目標と復旧の手順 | [リカバリ設計](../reliability/recovery.md)で定める。目標値は未検証である |

保持期間は、削除前のデータを復旧できる期間と、バックアップにデータが残る期間を決める。
`GDPR-ERASURE` の法定の消去期限として扱わず、期限内の復元で消去済みデータが戻らない保証とも区別する（[バックアップとの相互作用](../data/lifecycle.md#バックアップとの相互作用)）。
リポジトリは本番の保管先とその保持設定を持たないため、実環境での設定と削除の確認は運用者が行う。

## スキーマ適用と初期データ投入

| 項目 | 内容 |
| --- | --- |
| スキーマを適用する時点 | デプロイ工程で、新しい `idmagic-api` を動かす前に適用する。アプリケーションの起動時には適用しない。レプリカが同時に起動する環境では、起動時の適用が同じ DDL を並行して実行してしまう |
| 破壊的な変更 | `--enable-drop` を使わない。カラムやテーブルの削除は、拡張と縮小に分けた縮小の段階として明示的に行う |
| 適用する主体と権限 | パイプラインだけが使う DDL 用のロールで適用し、アプリケーションの接続ロールには DDL の権限を与えない。同じロールを使うと、アプリケーションの欠陥がスキーマまで壊せる（仮） |
| Kubernetes での適用 | リリースパイプラインが `psqldef` のイメージで Job を起動し、完了を確かめてから Deployment を更新する（仮） |
| 初期データの投入 | 環境を作った直後に `idmagic-seed` の Job を一度だけ起動する。そのためにバックエンドのイメージへ `idmagic-seed` を加える（仮）。ローカルでは `api` が起動時に `SEED_PROFILE` で投入する |

## シークレットと鍵

| 項目 | 内容 |
| --- | --- |
| 起動時シークレットの供給元 | プロファイルごとの供給元、プロセスへの渡り方、保存時の保護は[シークレット設計](../security/secrets.md#起動時シークレットの供給元)が定める |
| 署名鍵の保管先 | デフォルトはデータベースである。全レプリカで JWKS が一致する代わりに、秘密鍵が平文でデータベースとそのバックアップに入る |
| 鍵素材を外部の鍵管理に置く場合 | 条件は[シークレット設計](../security/secrets.md)で定める |
| ローテーション | [シークレット設計](../security/secrets.md)で定める |
| 鍵とシークレットの置き場所 | 共通のセキュリティ用プロジェクトへ集め、環境のプロジェクトの実行主体に IAM で利用を許可する。環境ごとに置くと、誰がどの鍵を使えるかを環境の数だけ確かめることになる（仮） |
| Secret Manager からクラスターへの同期 | GKE 標準の同期と Workload Identity を使う。実行用と DDL 用で同期主体を分け、各主体に必要なシークレットの参照を許可する。アプリケーションは同期された Kubernetes Secret から接続 URL と鍵ファイルを受け取る |

## リリース

| 項目 | 内容 |
| --- | --- |
| 更新の方式 | Deployment のローリング更新である |
| 環境へ適用する順序 | `development`、`staging`、`production` の順に、同じダイジェストのイメージを適用する（仮） |
| 段階的な公開 | 本番では新しいバージョンのレプリカを少数だけ先に起動し、エラー率とレイテンシーを確かめてから全体を置き換える（仮） |
| ロールバック | 一つ前のリリースのダイジェストを適用する |
| スキーマとアプリケーションの順序 | [デプロイメントアーキテクチャ](../architecture/deployment.md#デプロイの不変条件)の不変条件が定める |
| 停止時の処理 | ロードバランサーへ受付の停止を伝えた後、処理中のリクエストとジョブに猶予を与えてから終了する |

## 構成管理

`infra/k8s/base/` には環境に共通のマニフェストを、`overlays/` には環境ごとの差分を、`infra/docker/` にはローカルの構成を置く。
アプリケーションの設定項目、デフォルト値、検証規則は、コードから生成する[設定リファレンス](../../operations/configuration.md)が示す。
構成間で共有する値と段階別の値をパラメーター定義に集める。
生成物は Git で追跡し、通常の検査で再生成結果との一致を調べる。
環境固有の設定、リリースのイメージダイジェスト、シークレットへの参照は適用時に渡す。

| 項目 | 内容 |
| --- | --- |
| Kubernetes のマニフェストの管理 | Kustomize の base と overlay で管理する |
| GKE 向けの差分 | 汎用 Kubernetes の本番用 overlay に、エッジ、Cloud SQL への接続、シークレット同期とスキーマ Job を重ねる |
| クラウドのリソースの管理 | OpenTofu でクラスター、VPC、Cloud SQL、IAM を管理する。GKE のエッジと証明書はマニフェストから GKE のコントローラーが管理する |
| OpenTofu の状態ファイルの保管 | 共通プロジェクトの Cloud Storage バケットに置き、オブジェクトのバージョンを残す。同時に適用しないための排他も同じ仕組みで行う（仮） |
| OpenTofu の分割単位 | 組織とプロジェクトを作る単位、共通リソースの単位、環境ごとのワークロードの単位の三つに分け、単位の間を出力と入力で結ぶ。担当する人の範囲と一致させるためである（仮） |
| 適用前の検査 | 変更の差分を出した後、組織のポリシー制約に反する構成をパイプラインが拒否する。`mise run check-k8s` はレンダリングとスキーマを検査するが、方針への違反は調べない（仮） |
| クォータと上限 | リージョンの vCPU、Pod と Service に割り当てる IP アドレスの範囲、データベースの接続数を、サイジング計算式が求める値より余裕を持って確保する。HPA の上限まで Pod が増えたときに、ノードかアドレスが先に尽きると、上限の値が意味を失う（仮） |

## 監査とセキュリティ監視

| 項目 | 内容 |
| --- | --- |
| アプリケーションのメトリクス、ログ、トレース | [オブザーバビリティ設計](../observability/README.md)で収集と保持の契約を定める |
| 監査ログの集約 | 組織の集約ログシンクで、全環境の管理操作の記録を共通のログ用プロジェクトのログバケットへ転送し、一年を超えて保持する。環境のプロジェクトに置いたままだと、その環境の権限を得た人が消せる（仮） |
| 構成の変化の検知 | 公開設定と権限付与の変更を監査ログから検出して通知する。組織のポリシー制約で拒否できる構成は事前に止まるが、制約の外の構成は後から気付くしかない（仮） |
| 実行中のコンテナの監視 | 未決定。実行時の脅威検知を入れるかを決めていない。distroless の非 root イメージと読み取り専用のファイルシステムで攻撃面を狭めた後に、残る検知の必要性を評価する |

脅威と攻撃者の想定は[脅威モデル](../security/threat-model.md)で定める。
この文書が扱うのは、その想定に対して基盤側で何を監視するかである。

## 費用

2026-12-14 に公式料金表を参照した。
東京（`asia-northeast1`）の一環境を従量制で月 730 時間動かす場合の固定費を USD で比較する。
東京の単価を閲覧した料金表から直接取得できなかった項目には、以下に示す照合値と仮の単価幅を使った。

| 構成 | Pod または VM | PostgreSQL | エッジ | 月額の試算 |
| --- | --- | --- | --- | --- |
| 単一 VM | `e2-small` 約 15.7、`pd-balanced` 20 GiB 約 2.6 | 同居し、VM とディスクに含む | 外部 IPv4 約 3.65 | 約 22 |
| 最小 Autopilot | frontend、API、全レーン worker 各 1 Pod。合計 0.5 vCPU、1.25 GiB で約 23〜33 | Cloud SQL Enterprise `db-f1-micro`、単一ゾーン、SSD 10 GiB で約 12〜13。共有 CPU は Cloud SQL SLA の対象外 | 転送ルール相当の仮置きで約 18〜25 | 約 53〜71 |
| 冗長化 Autopilot | prod overlay の HPA 下限と最小レプリカ数。合計 5 vCPU、5.5 GiB で約 203〜288 | Cloud SQL Enterprise `REGIONAL`、2〜4 vCPU、8〜16 GiB、SSD 100 GiB で約 303〜586 | 転送ルール相当の仮置きで約 18〜25 | 約 524〜899 |

VM は東京で 10 GiB のディスク込み月 16.99 USD、ディスクは 10 GiB あたり月 1.30 USD の掲載値を使った。
VM 使用中の IPv4 は 1 時間あたり 0.005 USD とした。
[Compute Engine 料金](https://cloud.google.com/products/compute/pricing)、[ディスク料金](https://cloud.google.com/compute/disks-image-pricing)、[VPC 料金](https://cloud.google.com/vpc/pricing)、[東京の VM とディスクの掲載値](https://vmprices.com/gcp/asia-northeast1/)。

Autopilot の試算には、1 時間あたり vCPU 0.05〜0.07 USD、メモリ 1 GiB あたり 0.005〜0.008 USD の感度幅を置いた。
最小構成の要求量は計算用の仮定で、実環境の性能は未測定である。
本番構成の要求量は描画した宣言値である。
いずれも admission による引き上げ、コンテナの追加、HPA の増分、Job と CronJob の稼働分、一時ストレージ料金は計上していない。
管理料金は 1 時間あたり 0.10 USD で、表は同じ請求先の月 74.40 USD のクレジットに空きがある場合を示す。
クレジットを使い切っていれば月 73 USD が加わる。
[GKE 料金](https://cloud.google.com/kubernetes-engine/pricing)、[Autopilot の要求量の規則](https://docs.cloud.google.com/kubernetes-engine/docs/concepts/autopilot-resource-requests)。

Cloud SQL は、東京の共有 CPU を 1 時間あたり 0.014 USD、冗長構成の vCPU を 0.1074 USD、メモリ 1 GiB を 0.0182 USD の照合値とし、SSD は月 1 GiB あたり単一ゾーン 0.20〜0.30 USD、冗長構成 0.40〜0.60 USD の仮定で計算した。
エッジは公式資料の米国の転送ルール例 0.025 USD/時を起点とした幅で、東京の選択 SKU は未確認である。
各行には税、割引契約、外向き転送、ロードバランサーの処理量、Cloud CDN、ログ、バックアップの保存と操作、Artifact Registry、追加のネットワークと鍵管理の費用を含めない。
稼働前に料金計算ツールで東京の SKU と割引を確かめ、Autopilot では admission 後の実際の要求量で引き直す。
[Cloud SQL 料金](https://cloud.google.com/sql/pricing)、[東京の共有 CPU の照合値](https://instances.usage.ai/gcp/sql/region/asia-northeast1)、[日本の Cloud SQL SKU の参考資料](https://assets.applytosupply.digitalmarketplace.service.gov.uk/g-cloud-14/documents/92204/376845800688799-pricing-document-2024-05-07-1223.pdf)、[ロードバランサー料金](https://cloud.google.com/load-balancing/pricing)。

## プロファイルごとの実現方式

### ローカル Docker Compose

開発者の手元での開発、デモ、復元試験のための構成である。

ログの収集経路とホストへの依存は[ログ設計](../observability/logging.md#収集経路)で定める。

このプロファイルは、TLS の終端、シークレットの隔離、レーンの分離、レプリカの冗長化、データベースの永続化、保守処理の定期実行を提供しない。
本番の前提を欠く構成なので、開発と復元試験の範囲を超えて使わない。

### 汎用 Kubernetes

クラウド事業者に依存しない、クラスターへのデプロイのための構成である。

レーンが与える隔離と順序の扱いは[Jobs の内部設計](../../modules/jobs/features/queue.md#実現方式)で定める。

現在のマニフェストには、エッジと証明書、PostgreSQL、スキーマ適用、初期データ投入を定義していない。
エッジと証明書はクラスターの運用基盤が提供する前提とする。
PostgreSQL は CloudNativePG オペレーターのクラスターとして、スキーマ適用と初期データ投入は Job として、このプロファイルに加える（仮）。
CloudNativePG を選ぶのは、ストリーミングレプリケーション、自動フェイルオーバー、オブジェクトストレージへのバックアップを、オペレーターが Kubernetes のリソースとして管理するためである。

### Cloud Run

frontend を受信用コンテナ、API を同じサービスのサイドカーにする。
frontend は localhost を使って API に接続する。
ワーカーは全レーンを処理する worker pool を一台稼働させる。
Cloud Scheduler は対象 Job だけを起動できる実行主体で、定期バッチを起動する。
スキーマ適用には別の Job と DDL 用の資格情報を使い、成功を確認してから新しいリリースを適用する。
Cloud SQL は単一ゾーンの Enterprise を使い、エッジと VPC の境界は[ネットワーク設計](network.md#段階-2)が定める。

### Google Cloud

GKE Autopilot のリージョンクラスターと Cloud SQL for PostgreSQL を、単一の VPC と単一のリージョンに置く構成である。
クラスターの中身は汎用 Kubernetes のマニフェストを使い、GKE に固有の差分だけを overlay に置く。
このプロファイルの構成ファイルの有無と（仮）の範囲は[デプロイメントアーキテクチャ](../architecture/deployment.md#デプロイプロファイル)で定める。
生成する参照構成は、環境プロジェクト内の専用 VPC を使う。
シークレットとイメージについては共通プロジェクトを指定できる。

#### リソース階層

組織全体の運用へ広げる場合の設計案として、組織の下に共通フォルダーと環境フォルダーを置き、その下にプロジェクトを並べる。

```mermaid
flowchart TB
  Org["組織"]
  SharedF["共通フォルダー"]
  EnvF["環境フォルダー"]
  NetP["ネットワーク用プロジェクト"]
  SecP["セキュリティ用プロジェクト"]
  LogP["ログ用プロジェクト"]
  ImgP["イメージ用プロジェクト"]
  Dev["development プロジェクト"]
  Stg["staging プロジェクト"]
  Prod["production プロジェクト"]

  Org --> SharedF
  Org --> EnvF
  SharedF --> NetP
  SharedF --> SecP
  SharedF --> LogP
  SharedF --> ImgP
  EnvF --> Dev
  EnvF --> Stg
  EnvF --> Prod
```

環境プロジェクトと共通プロジェクトの関係は、図の線ではなく次の表で示す。

| 共通プロジェクト | 保持するリソース | 環境プロジェクトからの利用方法 |
| --- | --- | --- |
| ネットワーク用プロジェクト | Shared VPC の VPC とサブネット、公開 DNS ゾーン、Cloud NAT、ファイアウォールルール | 環境プロジェクトは Shared VPC のサービスプロジェクトとして参加し、ホストのサブネットにクラスターを置く |
| セキュリティ用プロジェクト | Cloud KMS の鍵、Secret Manager のシークレット | 環境プロジェクトの実行主体へ、必要な鍵とシークレットの利用だけを IAM で許可する |
| ログ用プロジェクト | 監査ログを保持するログバケット | 組織の集約ログシンク（組織配下の全プロジェクトのログを一か所へ転送する設定）が、環境プロジェクトの監査ログをここへ転送する |
| イメージ用プロジェクト | Artifact Registry | 三つの環境のクラスターが、ダイジェストで指定した同じイメージを取得する |

環境プロジェクトのうち、`staging` は `production` と同じ構成、`development` は冗長化しない構成にする。

#### production プロジェクトの構成

```mermaid
flowchart LR
  Clients["利用者と管理者のブラウザー<br/>連携アプリケーション"]
  subgraph Prod["production プロジェクト"]
    subgraph EdgeG["エッジ"]
      Lb["外部アプリケーション<br/>ロードバランサー"]
      Addons["Cloud Armor<br/>Cloud CDN<br/>Google マネージド証明書"]
    end
    subgraph Gke["GKE Autopilot リージョンクラスター"]
      Front["idmagic-frontend"]
      Api["idmagic-api"]
      Lanes["idmagic-worker<br/>レーンごとの Deployment"]
      Jobs["idmagic-batch の CronJob<br/>psqldef の Job<br/>idmagic-seed の Job"]
    end
    Sql[("Cloud SQL for PostgreSQL<br/>REGIONAL")]
    Gmp["Managed Service<br/>for Prometheus"]
  end
  subgraph SharedRes["共通プロジェクトのリソース"]
    Sm["Secret Manager<br/>Cloud KMS"]
    Ar["Artifact Registry"]
  end

  Clients --> Lb
  Addons -.- Lb
  Lb --> Front
  Front --> Api
  Api --> Sql
  Lanes --> Sql
  Jobs --> Sql
  Gmp -.->|/metrics の取得| Gke
  Gke -.->|シークレットと鍵の利用| Sm
  Gke -.->|イメージの取得| Ar
```

実線はリクエストとデータの流れ、破線は設定や管理の関係を表す。

#### 構成要素

| 構成要素 | 役割 |
| --- | --- |
| 外部アプリケーションロードバランサー | インターネットからの唯一の入口。TLS を終端し、`idmagic-frontend` の Pod へ直接振り分ける。クラスター内の Ingress リソースから GKE が作る |
| Ingress、BackendConfig、FrontendConfig | ロードバランサーの構成を Kubernetes のリソースとして書く。BackendConfig は Cloud Armor、Cloud CDN、接続ドレイン、ヘルスチェックを、FrontendConfig は SSL ポリシーと HTTPS へのリダイレクトを指定する |
| Cloud Armor | ロードバランサーのバックエンドサービスに付くセキュリティポリシー。WAF のルールとレート制限を評価する |
| Cloud CDN | ロードバランサーのバックエンドサービスに付くキャッシュ。`idmagic-frontend` が保存を許した静的アセットだけを保持する |
| Google マネージド証明書 | 公開ドメインの TLS 証明書。Google が発行と更新を行う |
| `idmagic-frontend` | Caddy のコンテナ。イメージに入った静的アセットを返し、API の経路に当たるリクエストだけを `idmagic-api` へ中継する。静的な画面と API を同じオリジンに並べるため、`idmagic-api` の前に置く |
| `idmagic-api`、`idmagic-worker`、`idmagic-batch` | [デプロイメントアーキテクチャ](../architecture/deployment.md#構成要素)の構成要素と同じ |
| `psqldef` の Job | リリースパイプラインが、新しい `idmagic-api` を動かす前に起動し、スキーマを適用する |
| `idmagic-seed` の Job | 環境を作った直後に一度だけ起動し、初期データを投入する |
| Cloud SQL for PostgreSQL | 唯一の状態の置き場所。REGIONAL は、同じリージョンの別ゾーンに同期スタンバイを置く構成である。プライベート IP だけで接続を受ける |
| Managed Service for Prometheus | GKE Autopilot でデフォルトで有効な、Prometheus 互換のメトリクス収集。PodMonitoring の指定に従って `/metrics` を取得する |
| リリースパイプライン | 図には描かない。`psqldef` の Job をリリースごとに、`idmagic-seed` の Job を環境の作成直後に起動する |

#### リリースの流れ

```mermaid
flowchart LR
  Commit["コミット"] --> Build["イメージのビルド"]
  Build --> Scan["脆弱性スキャン"]
  Scan --> Sign["署名と来歴の添付"]
  Sign --> Reg["Artifact Registry へ登録<br/>ダイジェストが決まる"]
  Reg --> Dev["development へ適用"]
  Dev --> Stg["staging へ適用"]
  Stg --> Schema["production へ拡張側のスキーマを適用"]
  Schema --> Canary["production の一部のレプリカを更新"]
  Canary --> Full["production の全レプリカを更新"]
  Full --> Shrink["次のリリースで縮小側のスキーマを適用"]
```

同じダイジェストのイメージを三つの環境へ順に適用する。
環境ごとにビルドし直すと、本番で動くイメージをどの環境でも試していないことになる。

#### アーキテクチャの選択

| 判断領域 | 採用 | 採用理由 | 不採用の選択肢 |
| --- | --- | --- | --- |
| コンピューティング | GKE Autopilot のリージョンクラスター | 汎用 Kubernetes のマニフェストが表す設計を、置き換えずに動かせる。ノードの管理を Google に任せ、Pod の要求量に対して課金される | Cloud Run（次の表）。GKE Standard は、ノードプールの大きさとパッチを自分で管理する自由度が、この規模では利点にならない |
| エッジ | GKE Ingress | GKE の Gateway API のクラスは Cloud CDN に対応していない。Ingress は BackendConfig で Cloud CDN と Cloud Armor の両方を指定できる | Gateway API |
| 静的アセットの配信元 | `idmagic-frontend` のイメージ。Cloud CDN でキャッシュする | API へ中継する経路の判定を Caddy の一か所だけに保てる | Cloud Storage のバケット。ロードバランサーの URL マップで経路を分けることになり、経路の判定が二か所に分かれる |
| データベース | Cloud SQL for PostgreSQL の REGIONAL | 同期スタンバイ、バックアップ、パッチの適用をマネージドサービスに任せられる | クラスター内の CloudNativePG。汎用 Kubernetes では使うが、マネージドサービスがあるなら運用を持ち込まない |
| シークレット | Secret Manager を正本とし、Kubernetes Secret へ同期する | アプリケーションは環境変数でシークレットを読む | Secret Manager のシークレットをファイルとしてマウントする方式 |
| メトリクスとログ | Managed Service for Prometheus と Cloud Logging | GKE Autopilot でデフォルトで有効であり、収集基盤を自分で動かさなくてよい | クラスター内の Prometheus、Alloy、Loki |

Cloud Run と比べた結果は次のとおりである。
可用性だけを比べれば、Cloud Run の Service もリージョン内の複数ゾーンへ自動で複製されるため、大きな差はない。
差が出るのは、汎用 Kubernetes のマニフェストが表す設計を、そのまま実現できるかどうかである。

| 設計要件 | GKE Autopilot での実現 | Cloud Run での実現 |
| --- | --- | --- |
| レーンごとの `idmagic-worker` と台数の増減 | 可能（Deployment をそのまま使用） | 不可。worker pools の自動スケールの基準は CPU 使用率と Pub/Sub の滞留に限られ、PostgreSQL のキューの滞留を使えない |
| HPA のスケール挙動（即時の増加と、待機を挟む減少） | 可能（マニフェストをそのまま使用） | 同等の粒度では指定不可 |
| `latency_sensitive` の PodDisruptionBudget | 可能（マニフェストをそのまま使用） | 相当する機能なし |
| 終了猶予の指定 | 可能（`terminationGracePeriodSeconds`） | 不可。SIGTERM から SIGKILL までは 10 秒固定 |
| `/metrics` の定期取得 | 可能（Managed Service for Prometheus がデフォルトで有効） | サービスごとにサイドカーが必要 |
| 構成要素ごとの NetworkPolicy | 可能（Dataplane V2 がデフォルトで有効） | 不可。ファイアウォールルールと IAM による置き換えが必要 |
| API 経路の判定箇所の一元化 | 可能（Caddy のみ） | `idmagic-api` をロードバランサーから直接公開する場合、URL マップにも経路の判定が必要 |

この比較は段階 3 の要件に対するものである。
レーンの分離と長い終了猶予を求めない段階 2 では Cloud Run を使う。
段階 2 と 3 の参照構成はローカルで検証する。
移行時にサービスの制約、料金、割り当て、実環境の接続を確認する。

#### 汎用 Kubernetes のマニフェストから変える点

汎用 Kubernetes のマニフェストには、そのままでは GKE で期待どおりに動かない箇所がある。
GKE 向けの overlay で次のとおり変える。

| 変更対象 | 汎用 Kubernetes | GKE 向け overlay |
| --- | --- | --- |
| PostgreSQL への Egress | `app.kubernetes.io/name: postgresql` の Pod をラベルで許可 | プライベートサービスアクセスで割り当てた IP アドレス範囲を `ipBlock` で許可（Cloud SQL はクラスター外にあるため） |
| メタデータサーバーへの Egress | 許可なし | GKE のメタデータサーバーを許可（Workload Identity によるトークン取得のため） |
| `/metrics` の取得元 | `app.kubernetes.io/name: prometheus` の Pod | Managed Service for Prometheus の収集用 Pod |
| `/metrics` の取得対象の指定 | ServiceMonitor、または Prometheus の静的設定 | PodMonitoring |
| ServiceAccount | 全構成要素で `idmagic` を共有 | 構成要素ごとに分割し、Workload Identity Federation で IAM のプリンシパルへ対応付け |
| エッジ | 宣言なし | Ingress、BackendConfig、FrontendConfig |
| `idmagic-frontend` の Probe | なし | 静的な経路による `readinessProbe` |
| ログの収集 | Alloy の DaemonSet と Loki | なし（Cloud Logging がコンテナの標準出力を収集） |
| PostgreSQL | CloudNativePG のクラスター（仮） | なし（Cloud SQL へ接続） |

#### 既知の制限

署名鍵のデフォルトの保管先がデータベースであるため、バックアップの保存先を暗号化することが前提になる。
Secret Manager からクラスターへシークレットを同期する仕組みが決まっていない。
GKE 向けの overlay も OpenTofu もまだ無く、この節の記述はすべて構成ファイルに裏付けられていない。

## 確定していない項目の扱い

（仮）と未決定の項目は、確定に必要な入力の違いで三つに分かれる。

**採用するデプロイ先が決まると確定できる項目**：リージョン、リソース階層、組織のポリシー制約、クラウドの実行主体と権限、OpenTofu の分割、クラスターのリリースチャネルとメンテナンスの時間枠、クォータ、費用。

**測定が済むと確定できる項目**：リソースの要求量の根拠、コンピューティングクラス、リクエストのタイムアウト、ストレージの上限。
[キャパシティ設計](../performance/capacity.md)の前提をステージングで測るまで、現在の値は見積もりのままである。

**このリポジトリの中で確定できる項目**：GKE 向けの overlay、汎用 Kubernetes の PostgreSQL とスキーマ適用と初期データ投入の Job、イメージへの `idmagic-seed` の追加、脆弱性スキャン、署名と検証、ビルドの来歴、スキーマを適用するロール、バックアップの定期実行と保持、段階的な公開、環境へ適用する順序、適用前の検査。
外部からの入力を待っておらず、構成ファイルとコードへ書けば確定する。

**未決定のまま残る項目**：Secret Manager からクラスターへの同期の仕組みと、実行中のコンテナの監視。
