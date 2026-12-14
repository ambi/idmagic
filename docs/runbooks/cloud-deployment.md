# Cloud Run と GKE の構成の確認と適用

## 着手条件

段階 2 の Cloud Run または段階 3 の GKE に IdMagic のリリースを配置する。
参照構成のローカル検査は GCP へ接続せずに実行できる。
実環境での検証状況は[デプロイプロファイル](../design/architecture/deployment.md#デプロイプロファイル)を参照する。

## 最初に確認すること

1. [インフラストラクチャガイド](../../infra/README.md#構成の生成)に従って生成物を検査する。対象段階の OpenTofu 構成と保存済み plan は、環境に適用する前にレビューする。
2. デプロイ先のプロジェクト、課金先、非公開の GCS 状態バケット、公開 DNS ホスト名を用意する。Cloud Run と GKE の状態は別のプレフィックスに保存する。
3. Secret Manager に以下のシークレットを用意する。OpenTofu とマニフェストには、シークレット名と数値のバージョンを渡す。

| シークレット参照 | 格納する値 |
| --- | --- |
| `runtime_database_secret` | アプリケーション用 PostgreSQL ロールの接続 URL。対象のプライベート IP と TLS モードを含める |
| `keyset_secret` | データ暗号化用のマスター鍵セット。移行時は復元したデータに対応する鍵セットを使う |
| `ddl_secret` | スキーマ管理専用の PostgreSQL ロールのパスワード |

Cloud SQL のプライベート IP が決まったら、管理用の接続経路から DDL ロールとアプリケーション用ロールを用意し、接続 URL を Secret Manager に登録する。
スキーマ所有権は DDL ロールに置き、アプリケーション用ロールにテーブルとシーケンスの利用に必要な権限を与える。
新しい環境では、利用者を受け入れる前に初期管理者の seed を明示して実施する。
既存環境からのデータと鍵の移行は[段階間の移行](../design/infrastructure/platform.md#段階間の移行)に従う。

バックエンドと frontend は同じリリースのダイジェストを控える。
同じリビジョンからスキーマ用イメージを作って Artifact Registry へ公開し、そのダイジェストも控える。
公開したイメージを取得できるよう、Cloud Run のサービスエージェントにイメージ用リポジトリの読み取りを付与する。
GKE では OpenTofu が専用ノードサービスアカウントにその権限を付与する。

```bash
mise run build-cloud-schema-image -- "$SCHEMA_IMAGE_TAG"
```

環境用の `.tfvars` に `project_id`、`public_host`、`secret_project_id`、`ddl_user` とシークレット参照を置く。
参照の書式は `runtime_database_secret = { name = "database-url", version = "1" }` と同じである。
Cloud Run には `backend_image`、`frontend_image`、`schema_image` をダイジェストで渡し、外部連携が必要な場合は `external_https_cidrs` に許可先を列挙する。
GKE には `image_project_id` を指定し、イメージのダイジェストは Kubernetes の描画時に渡す。
環境ファイルと plan はリポジトリの外で管理する。

## 実施

### Cloud Run

1. `mise run cloud-tofu -- cloud-run init -backend-config="bucket=$STATE_BUCKET"` で状態に接続する。
2. 初回は `google_sql_database.main` を対象に plan を作り、レビュー後に適用する。出力の DB の IP を確かめ、DDL ロール、アプリケーション用ロールとシークレットの準備を完了する。
3. `google_cloud_run_v2_job.schema` を対象に plan を作り、レビュー後に適用する。`mise run gcp -- run jobs execute idmagic-run-schema --region "$REGION" --project "$PROJECT_ID" --wait` でスキーマを先に適用する。通常の更新も同じ順序で行う。
4. リソースの対象を絞らずに計画し、レビュー済み plan で frontend、API、worker、バッチを更新する。`public_ip` の出力に DNS を向け、証明書の発行を確認する。

次のコマンドで plan を保存し、確認結果を適用に引き継ぐ。
`ENV_TFVARS` と `PLAN_FILE` には絶対パスを使う。
初回の基盤とスキーマ用の plan では、該当リソースの `-target` を `plan` に加える。

```bash
mise run cloud-tofu -- cloud-run plan -var-file="$ENV_TFVARS" -out="$PLAN_FILE"
mise run cloud-tofu -- cloud-run show "$PLAN_FILE"
mise run cloud-tofu -- cloud-run apply "$PLAN_FILE"
```

### GKE

1. `mise run cloud-tofu -- gke init -backend-config="bucket=$STATE_BUCKET"` で状態に接続する。Cloud Run と同じ plan、show、apply の順で、GKE 用の plan を作成して適用する。
2. `mise run gcp -- container clusters get-credentials idmagic-gke --region "$REGION" --project "$PROJECT_ID" --dns-endpoint` で適用先を設定する。Cloud SQL のプライベート IP を確認し、初回の DB ロールとシークレットを準備する。
3. `mise run cloud-tofu -- gke output -json overlay_inputs` を `OVERLAY_INPUTS` が指すファイルへ保存する。出力にシークレットの値は含まれない。
4. `foundation` を描画して、名前空間、NetworkPolicy、Secret Manager の同期設定を適用する。新しいバージョンに切り替える場合は、同期状態と利用中のプロセスへの影響を先に確認する。
5. `schema` を描画してスキーマの Job を一度実行する。Job の名前にはスキーマイメージのダイジェストが入る。成功を確認したら `workloads` を描画して適用する。
6. `public_ip` の出力に DNS を向け、Ingress に関連付いた証明書の発行を確認する。外部連携を使う場合は、必要な宛先だけを選んで NetworkPolicy を追加する。

対象プロファイルとイメージを固定したまま、次のコマンドの `PHASE` を順に `foundation`、`schema`、`workloads` に切り替える。

```bash
mise run render-gke -- "$PHASE" "$OVERLAY_INPUTS" \
  "$BACKEND_IMAGE" "$FRONTEND_IMAGE" "$SCHEMA_IMAGE" > "$MANIFEST"
mise exec -- kubectl apply --dry-run=server -f "$MANIFEST"
mise exec -- kubectl apply -f "$MANIFEST"
```

基盤の適用後は `idmagic` 名前空間に `idmagic-runtime-secrets`、`idmagic-data-master-keyset`、`idmagic-schema-secret` が同期されたことを確認する。
内容を出力する必要はない。
スキーマ用マニフェストは Job 一件を含むので、`mise exec -- kubectl wait --for=condition=complete --timeout=30m -f "$MANIFEST"` で成功を待ってから実行構成へ進む。

## 確認

- 同じ入力でもう一度 OpenTofu の plan を作り、意図しない差分がないことを確認する。
- 公開 HTTPS で discovery の issuer が一致し、テスト利用者のログインが通ることを確認する。Cloud Run のデフォルト URL と公開 DB への経路は拒否されることを確認する。
- ワーカーがジョブを取り出し、定期バッチが成功することを観測する。Cloud SQL のバックアップと Secret Manager の鍵を使い、隔離環境で復旧手順を確認する。

## 失敗したとき

スキーマの Job が失敗した場合は新しい実行構成へ進まず、接続、DDL ロール、スキーマ差分を調べる。
更新で障害が出た場合は同じ DB を使える直前のダイジェストで再描画し、実行構成を戻す。
DB に互換性のない変更がある場合は、データベースの復旧とアプリケーションの切り戻しをまとめて計画する。
原因を特定できない場合は、プロジェクト、リリース、該当する Job またはリビジョンと観測結果を環境の運用責任者に伝える。
