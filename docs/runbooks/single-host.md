# 単一ホストの構築と運用

対象は利用者を受け入れる前の新しい GCE 環境である。
配置と現在の適用状況は[デプロイメントアーキテクチャ](../design/architecture/deployment.md#デプロイプロファイル)、費用と移行判断は[プラットフォーム設計](../design/infrastructure/platform.md#単一ホストの費用)を参照する。
構成の変更を main に取り込んでから適用する。
以下の GCP プロジェクト、バケット、ドメインは運用者が指定する。

## 事前の準備

適用を始めるときに、プロジェクト ID、利用する課金アカウント、OpenTofu の認証情報を用意する。
コードの編集、イメージのビルド、ローカルの構成検査には GCP のアカウントも CLI も要らない。
運用者にはリソースの作成、API の有効化、IAM の設定に必要な権限が要る。
SSH を使う運用者には IAP の TCP 転送、Compute の閲覧、OS Admin Login、VM のサービスアカウントの使用権限が要る。
サービスアカウントの鍵ファイルは作らない。

プロジェクトと状態保存用バケットは OpenTofu の bootstrap で作る。
GCP の API を使える既存の認証情報があれば、Google Cloud CLI は使わない。
人の Google アカウントで Application Default Credentials を取得する場合にだけ、任意のタスクで CLI を導入する。
IAP 接続とバックアップの取得にも同じ任意タスクを使える。

```bash
# 実適用の段階で、人のログインを使う場合だけ実行する。
mise run gcp -- auth application-default login
```

`infra/deploy/single-host/bootstrap/environment.tfvars` に `project_id` と `billing_account` を置く。
bootstrap の plan で新しい専用プロジェクトと非公開の状態保存用バケットだけが作られ、既存のプロジェクトを変更しないことを確認する。

```bash
mise run init-single-host-bootstrap
mise run plan-single-host-bootstrap -- -var-file=environment.tfvars -out=bootstrap.tfplan
# レビューと main への取り込みを済ませてから実行する。
mise run apply-single-host-bootstrap -- bootstrap.tfplan
mise run migrate-single-host-bootstrap-state -- <出力された状態保存用バケット名>
mise run init-single-host -- <出力された状態保存用バケット名>
```

バケットを作る最初の適用だけは bootstrap の状態をローカルに置く。
作成後に状態を同じバケットの `idmagic/bootstrap` へ移し、以後の環境の状態は `idmagic/single-host` に分ける。
移行は既存の状態を GCS にコピーする確認を求めるので、保存先を確かめて進める。
別の端末では、同じ backend の設定を指定して既存の状態に接続し、bootstrap の適用をローカルの空状態からやり直さない。

続いて `infra/deploy/single-host/tofu/environment.tfvars` に同じ `project_id` を置く。
`public_host` を省くと静的 IP を使う sslip.io のホスト名を出力する。
独自ドメインを使うなら `public_host` も指定し、出力される IP に A レコードを向ける。

```bash
mise run check-single-host
mise run plan-single-host -- -var-file=environment.tfvars -out=environment.tfplan
```

plan でネットワーク、二つの受信ルール、VM と保持するディスク、静的 IP、レジストリ、OIDC 連携、二つのサービスアカウント、バックアップ専用バケットだけが新設されることを確認する。
既存環境の変更や削除があれば中止する。
状態、plan、環境ファイルは Git に加えない。

## 基盤の適用

```bash
mise run apply-single-host -- environment.tfplan
mise run plan-single-host -- -var-file=environment.tfvars -detailed-exitcode
```

二度目の plan が終了コード 0 で変更なしになることを確認する。
出力の `public_host`、`external_ip`、`backup_bucket`、`image_repository`、`workload_identity_provider`、`ci_service_account` を記録する。
GitHub の repository variables に `GCP_PROJECT_ID`、`GCP_WORKLOAD_IDENTITY_PROVIDER`、`GCP_CI_SERVICE_ACCOUNT` を設定する。
値は OpenTofu の出力に合わせ、GitHub の secrets に GCP の鍵を登録しない。
公開ジョブは三つの変数が揃ってから実行される。
設定後の main への push で二つのイメージを公開する。
レジストリの読み取り権限を持つ運用者の短命トークンで、ジョブ要約の二つのダイジェストを確認する。
`IDMAGIC_IMAGE` と `FRONTEND_IMAGE` には、ジョブ要約にある完全なイメージ参照を設定する。
稼働中、切り戻し先、保存中のバックアップが参照するダイジェストを保持できるまでは、レジストリのクリーンアップを試算だけにする。

```bash
(
  export DOCKER_CONFIG
  DOCKER_CONFIG=$(mktemp -d)
  trap 'rm -rf "$DOCKER_CONFIG"' EXIT
  mise run gcp -- auth print-access-token |
    docker login -u oauth2accesstoken --password-stdin https://asia-northeast1-docker.pkg.dev
  mise run inspect-container-image -- "$IDMAGIC_IMAGE"
  mise run inspect-container-image -- "$FRONTEND_IMAGE"
)
```

VM の管理では、必要なら `mise run gcp -- auth login` で人の CLI のログインを用意し、`mise run gcp -- compute ssh idmagic-single-host --project "$GCP_PROJECT_ID" --zone asia-northeast1-b --tunnel-through-iap` で接続する。
`sudo cloud-init status --wait` が正常終了し、Docker が動いていることを確かめる。
cloud-init の変更は既存 VM 上では再実行されないため、既存 VM の更新ではホストスクリプトと unit も配置し直し、`systemctl daemon-reload` を行う。

## シークレットとリリースの配置

`runtime.env.example` を参考に `/etc/idmagic/runtime.env` を root 所有、0600 で作る。
公開ホスト名、バックアップ専用バケット名、ランダムな hex の DB パスワードを入れる。
シェルが読むファイルなので、値を引用する必要がある文字を使わない。
パスワードは初回作成後にファイルだけを書き換えず、DB の資格情報の変更と合わせて更新する。

`mise run generate-data-master-keyset` で環境専用のマスター鍵を安全なファイルに作り、VM の `/etc/idmagic/data-master-keyset.json` へ配置する。
所有者を 65532:65532、権限を 0400 にし、上位ディレクトリは root 所有、0700 にする。
開発用の鍵は使わない。
鍵のオフライン保管も行い、鍵を作り直して既存 DB を起動しない。

同じコミットの `infra/` 一式と `mise.toml` を `/opt/idmagic/releases/<コミット SHA>/` に置く。
release の `infra/deploy/single-host/images.env` に、CI のバックエンドと frontend の二つのダイジェスト、および検証済みの PostgreSQL と psqldef のダイジェストを置く。
PostgreSQL は開発環境と同じメジャーバージョンを使う。
release は root 所有にし、一般利用者の書き込みを認めない。
VM に mise がなければ、直接 `sudo /usr/local/bin/idmagic-host` で同じ操作を実行できる。

```bash
mise run deploy-single-host -- /opt/idmagic/releases/<コミット SHA>
```

この操作は更新前のバックアップ、短命トークンでの pull、DB の起動、毎回の schema 適用、API と worker と frontend の起動、discovery の issuer の照合を順に行う。
schema または疎通が失敗したら以降の受け入れを中止し、コンテナのログを調べる。
成功した release だけを `current` に記録し、その前を `previous` に残す。
root で所有している環境ファイルと release だけを実行する。

## 初期構築と動作確認

Compose の常駐サービスはデモ seed を実行しない。
初期化は同じ Compose と環境ファイルを使って明示的に実行する。
以下は VM 上で `PUBLIC_HOST` に公開ホスト名を設定して行う。
seed 用ディレクトリがない既存 VM では、最初に `sudo install -d -m 0750 -o root -g 65532 /etc/idmagic/seed` を実行する。

```bash
mise run seed-single-host -- --environment production --profile bootstrap \
  --first-party-redirect-uris "https://$PUBLIC_HOST/realms/default/callback" --mode apply
```

この操作でファーストパーティークライアントを作る。
最初の運用者を登録するには、同じリリースの `bootstrap-admin.yaml.example` を VM の `/etc/idmagic/seed/bootstrap-admin.yaml` にコピーし、新しい UUID と運用者の利用者名を入れる。
同じディレクトリの `initial-admin-password` に、この運用者専用の初期パスワードを安全な方法で保存する。
ディレクトリは root:65532、0750、両ファイルは root:65532、0440 とする。
ファイルは seed コンテナだけが読み取る。

```bash
mise run seed-single-host -- --environment production --profile bootstrap \
  --first-party-redirect-uris "https://$PUBLIC_HOST/realms/default/callback" \
  --manifest /run/idmagic-seed/bootstrap-admin.yaml --mode dry_run
mise run seed-single-host -- --environment production --profile bootstrap \
  --first-party-redirect-uris "https://$PUBLIC_HOST/realms/default/callback" \
  --manifest /run/idmagic-seed/bootstrap-admin.yaml --mode apply
```

`https://<公開ホスト名>/realms/default/admin` に登録した運用者で入れることを確認し、VM の初期パスワードファイルとマニフェストを取り除く。

`https://<公開ホスト名>/realms/default/.well-known/openid-configuration` の issuer が `https://<公開ホスト名>/realms/default` と一致することを確認する。
k6 の実行前に、管理コンソールから `default` realm に試験専用の一般利用者を作り、使い捨てのパスワードを設定する。
試験専用の機密クライアントも作り、認証方式を `client_secret_basic`、グラント種別を `authorization_code, refresh_token, client_credentials`、応答種別を `code` とする。
リダイレクト URI は `https://<公開ホスト名>/realms/default/callback`、スコープは `openid offline_access` を設定する。
クライアントに利用者の割り当てを求める設定なら、作成した試験利用者を割り当てる。
`IDMAGIC_CLIENT_ID`、`IDMAGIC_CLIENT_SECRET`、`IDMAGIC_USERNAME`、`IDMAGIC_PASSWORD`、`IDMAGIC_REDIRECT_URI`、`IDMAGIC_BROWSER_ORIGIN` に、試験利用者とクライアントの値を設定する。
開発用の既知のパスワードを公開環境へ投入しない。
次の k6 は、Docker を使える手元のリポジトリで、`PUBLIC_HOST` を設定して実行する。

```bash
mise run test-k6-smoke -- "https://$PUBLIC_HOST/realms/default" "https://$PUBLIC_HOST"
```

検証後は管理コンソールから試験利用者とクライアントを削除し、手元の資格情報を破棄する。
VM を再起動し、同じテナント、利用者、署名鍵の ID、マスター鍵で復号したデータが残ることを確認する。
Caddy の永続ボリュームの証明書の指紋と発行時刻が同じで、再発行されていないことを照合する。
外部から 5432 と 8081 へ到達できず、受信ルールが web と IAP だけであることを確認する。

## バックアップと復元試験

ホストの timer は毎日バックアップを送信し、毎時保守バッチを起動する。
`systemctl list-timers 'idmagic-*'` と `journalctl -u idmagic-backup.service -u idmagic-batch.service` で成功と最終実行時刻を調べる。
失敗時は空きディスク、GCS、DB の疎通を調べ、手動で再実行する。

```bash
mise run backup-single-host
```

GCS は非公開で、保存時に暗号化される。
アーカイブは DB、チェックサム、マスター鍵、イメージ参照を含むため、復元者だけに読み取りを認める。
VM のアカウントには読み取りを与えず、運用者が GCS から定期バックアップを取得して VM に転送する。

```bash
mise run gcp -- storage cp gs://<専用バケット>/<バックアップ>.tar.gz <安全な保存先>
# VM へ安全に転送した後、VM 上で実行する。
mise run restore-single-host -- <取得したアーカイブの絶対パス>
```

復元は別の PostgreSQL コンテナの空 DB `idmagic_restore` に戻し、一時状態を削除して、保存したイメージと鍵で整合性を確認する。
稼働 DB の永続ボリュームはマウントせず、試験終了後に試験用 DB と復元した鍵を消す。
整合性検査だけでは実際の復号は保証できないため、鍵を使うデータの代表例の照合も行う。
本番の切り替えでは、まず隔離した永続 DB へ同じ試験を行い、業務データと削除済み個人データの扱いを確認してから接続先を切り替える。
既存の DB を上書きしない。

記録にはバックアップのオブジェクト名、実行時刻、復元先、件数の比較、検査結果、所要時間と復旧時点を残し、鍵と資格情報は含めない。

## ロールバックと中止

スキーマ変更は新旧イメージが共存できる拡張に限る。
旧イメージとの互換性を確かめてから戻す。

```bash
mise run rollback-single-host
```

更新の途中で失敗した場合、この操作は最後に疎通を確認したリリースへ戻す。
更新が成功した後に実行すると、一つ前のリリースへ戻す。
初回デプロイが失敗した場合は、原因を直してデプロイをやり直す。
更新が中断した状態では、デプロイかロールバックを完了してからバックアップ、保守バッチ、seed を再開する。
ロールバックではスキーマ適用を省き、DB のボリュームを保持する。
スキーマと互換性がない場合はイメージの後退を中止し、隔離 DB での復元と移行を計画する。
VM とディスクとバケットは削除保護があるため、廃止時はバックアップの保管と復元を確認する別の作業で扱う。
