# 単一ホストの構築と運用

この手順書は、利用者を受け入れる前の新しい GCE 環境に単一ホストの構成を作り、運用する作業を扱う。
配置と現在の適用状況は[デプロイメントアーキテクチャ](../design/architecture/deployment.md#デプロイプロファイル)、費用は[プラットフォーム設計の費用](../design/infrastructure/platform.md#費用)、移行の判断は[段階を上がる条件](../design/infrastructure/platform.md#段階を上がる条件)を参照する。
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
mise run single-host-tofu -- bootstrap init
mise run single-host-tofu -- bootstrap plan -var-file=environment.tfvars -out=bootstrap.tfplan
# レビューと main への取り込みを済ませてから実行する。
mise run single-host-tofu -- bootstrap apply bootstrap.tfplan
mise run single-host-tofu -- bootstrap migrate-state <出力された状態保存用バケット名>
mise run single-host-tofu -- environment init <出力された状態保存用バケット名>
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
mise run single-host-tofu -- environment plan -var-file=environment.tfvars -out=environment.tfplan
```

plan でネットワーク、二つの受信ルール、VM と保持するディスク、静的 IP、レジストリ、OIDC 連携、二つのサービスアカウント、バックアップ専用バケットだけが新設されることを確認する。
既存環境の変更や削除があれば中止する。
状態、plan、環境ファイルは Git に加えない。

## 基盤の適用

```bash
mise run single-host-tofu -- environment apply environment.tfplan
mise run single-host-tofu -- environment plan -var-file=environment.tfvars -detailed-exitcode
```

1. 二度目の plan が終了コード 0 で変更なしになることを確認する。
2. 出力の `public_host`、`external_ip`、`backup_bucket`、`image_repository`、`workload_identity_provider`、`ci_service_account` を記録する。
3. GitHub の repository variables に `GCP_PROJECT_ID`、`GCP_WORKLOAD_IDENTITY_PROVIDER`、`GCP_CI_SERVICE_ACCOUNT` を設定する。
   値は OpenTofu の出力に合わせ、GitHub の secrets に GCP の鍵を登録しない。
4. main へ push し、二つのイメージを公開する。
   公開ジョブは三つの変数が揃ってから実行される。
5. レジストリの読み取り権限を持つ運用者の短命トークンで、ジョブ要約の二つのダイジェストを確認する。
6. `IDMAGIC_IMAGE` と `FRONTEND_IMAGE` には、ジョブ要約にある完全なイメージ参照を設定する。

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

## ホストの初回構築と再適用

運用端末で Ansible を導入し、OS Login に期限付き SSH 鍵を登録する。
同名の VM を取り違えないよう、プロジェクト ID と VM の ID を確認する。
初回接続時には信頼できる経路から得た SSH ホスト鍵の指紋を照合する。

```bash
mise run single-host -- install
mise run gcp -- auth login
mise run gcp -- compute ssh idmagic-single-host --project "$GCP_PROJECT_ID" \
  --zone asia-northeast1-b --tunnel-through-iap --ssh-key-expire-after=30m \
  --strict-host-key-checking=ask --command 'id -un && sudo -n true'
```

運用端末の SSH 設定に接続先の別名を用意する。
`PROJECT_ID` と `NUMERIC_VM_ID` を実際の値に置き換え、接続時に使ったユーザー名を inventory に書く。
VM を再作成した場合は新しい VM の ID とホスト鍵を確認する。
[IAP を使った SSH 接続](https://docs.cloud.google.com/compute/docs/connect/ssh-using-iap)。

```sshconfig
Host idmagic-validation
    IdentityFile ~/.ssh/google_compute_engine
    IdentitiesOnly yes
    HostKeyAlias compute.NUMERIC_VM_ID
    UserKnownHostsFile ~/.ssh/google_compute_known_hosts
    StrictHostKeyChecking yes
    ProxyCommand mise run gcp -- compute start-iap-tunnel idmagic-single-host %p --listen-on-stdin --project=PROJECT_ID --zone=asia-northeast1-b --verbosity=warning
```

`infra/deploy/single-host/ansible/inventory.example.yml` を作業ツリーの外にコピーし、SSH の別名、運用者の OS Login ユーザー名、OpenTofu が出力した公開名を指定する。
以下の `$INVENTORY` はそのファイルの絶対パスである。
以降の mise タスクは運用端末のリポジトリルートから実行する。
SSH 鍵が期限切れなら、接続確認のコマンドで登録し直す。

```bash
mise run single-host -- configure -i "$INVENTORY" --check --diff
mise run single-host -- configure -i "$INVENTORY"
mise run single-host -- configure -i "$INVENTORY"
```

初回の事前差分からパッケージ、ディレクトリ、unit と実行ファイルを確認する。
二回目の適用で直前の変更が収束し、`changed=0` となることを確認する。
ドリフトの検証では、検証環境で定期処理の実行ファイルの内容と権限を変え、timer を停止する。
事前差分、修正する適用、その次の変更なしを記録し、ファイルがリポジトリと一致し、timer が active であることを照合する。

## シークレットとリリースの配置

運用端末で `runtime.env.example` を参照し、公開ホスト名、バックアップ専用バケット名、32 桁以上のランダムな 16 進数の DB パスワードを作業ツリー外の 0600 のファイルに保存する。
同じ保管場所に `mise run generate-data-master-keyset` の出力を保存し、別途オフラインにも保管する。

VM 上のファイルは Ansible が所定の所有者と権限で配置する。
すでに VM にファイルがあれば同じ内容のときだけ権限を修正する。

パスワード変更と鍵の更新は、DB の資格情報と鍵の復旧手順に合わせて計画する。

```bash
mise run single-host -- provision-secrets -i "$INVENTORY" \
  -e "single_host_runtime_file=$SECRET_DIR/runtime.env" \
  -e "single_host_master_key_file=$SECRET_DIR/data-master-keyset.json"
```

次の変数を YAML ファイルに保存し、`$RELEASE_VARS` にそのパスを指定する。
アプリケーションイメージは同じコミットの CI のジョブ要約から取り、PostgreSQL と psqldef は `images.env.example` を参照して検証済みの linux/amd64 ダイジェストを指定する。

```yaml
single_host_revision: "完全なコミット SHA"
single_host_backend_image: "バックエンドのダイジェスト付き参照"
single_host_frontend_image: "frontend のダイジェスト付き参照"
single_host_postgres_image: "PostgreSQL のダイジェスト付き参照"
single_host_psqldef_image: "psqldef のダイジェスト付き参照"
```

```bash
mise run single-host -- deploy -i "$INVENTORY" -e "@$RELEASE_VARS"
```

Ansible は指定コミットの Compose、スキーマとバックアップ実行ファイルを VM のリリースディレクトリに配置する。
短命トークンでイメージを取得し、更新の場合は稼働中の DB と鍵を退避してから DB を起動し、毎回新しいコンテナでスキーマを適用する。
API、worker、frontend を起動し、運用端末から HTTPS で discovery の issuer を照合する。

成功したリリースと一つ前のリリースは `/opt/idmagic/release.json` に記録する。
スキーマまたは疎通が失敗したら、リリースの受け入れを中止し、VM でコンテナのログを調べる。

すでに旧 cloud-init 方式で稼働しているホストは、DB、マスター鍵、稼働中のリリースを保全し、別途移行手順をレビューする。

## 初期構築と動作確認

Compose の常駐サービスはデモ seed を実行しない。
初期化は同じ Compose と環境ファイルを使って明示的に実行する。
以下の内容を YAML に保存し、`$SEED_VARS` にファイルのパスを指定する。

```yaml
single_host_seed_args:
  - --environment
  - production
  - --profile
  - bootstrap
  - --first-party-redirect-uris
  - https://idmagic.example.com/realms/default/callback
  - --mode
  - apply
```

```bash
mise run single-host -- seed -i "$INVENTORY" -e "@$SEED_VARS"
```

この操作でファーストパーティークライアントを作る。

続けて、最初の運用者を登録する。

1. 運用端末の安全な場所に `bootstrap-admin.yaml.example` をコピーし、新しい UUID と運用者の利用者名を入れ、専用の初期パスワードを別ファイルに保存する。
2. `$SEED_VARS` に二つのファイルの絶対パスを `single_host_seed_manifest` と `single_host_seed_password` で指定し、引数に `--manifest` と `/run/idmagic-seed/bootstrap-admin.yaml` を加える。
3. `--mode` を `dry_run` にして同じタスクを実行し、成功後に `apply` に戻して再実行する。
4. `https://<公開ホスト名>/realms/default/admin` に登録した運用者で入れることを確認する。

Ansible は呼び出しごとにファイルを配置し、正常終了と処理失敗のどちらでも取り除く。

`https://<公開ホスト名>/realms/default/.well-known/openid-configuration` の issuer が `https://<公開ホスト名>/realms/default` と一致することを確認する。

続けて、k6 の実行を準備する。

1. 管理コンソールから `default` realm に試験専用の一般利用者を作り、使い捨てのパスワードを設定する。
2. 試験専用の機密クライアントも作り、認証方式を `client_secret_basic`、グラント種別を `authorization_code, refresh_token, client_credentials`、応答種別を `code` とする。
   リダイレクト URI は `https://<公開ホスト名>/realms/default/callback`、スコープは `openid offline_access` を設定する。
3. クライアントに利用者の割り当てを求める設定なら、作成した試験利用者を割り当てる。
4. `IDMAGIC_CLIENT_ID`、`IDMAGIC_CLIENT_SECRET`、`IDMAGIC_USERNAME`、`IDMAGIC_PASSWORD`、`IDMAGIC_REDIRECT_URI`、`IDMAGIC_BROWSER_ORIGIN` に、試験利用者とクライアントの値を設定する。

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
mise run single-host -- backup -i "$INVENTORY"
```

GCS は非公開で、保存時に暗号化される。
アーカイブは DB、チェックサム、マスター鍵、イメージ参照を含むため、復元者だけに読み取りを認める。
運用者が専用の読み取り権限で GCS からバックアップを取り、運用端末から隔離復元を実行する。

```bash
mise run gcp -- storage cp "$BACKUP_OBJECT" "$LOCAL_ARCHIVE"
mise run single-host -- restore -i "$INVENTORY" -e "single_host_restore_archive=$LOCAL_ARCHIVE"
```

復元は信頼できる自環境のアーカイブを使う。
ダンプのチェックサムを照合し、内部ネットワークと一時ストレージを持つ空 DB `idmagic_restore` に戻す。
保存したイメージと鍵で整合性を確認し、試験終了後に試験用 DB と VM 上の復元ファイルを消す。
整合性検査だけでは実際の復号は保証できないため、鍵を使うデータの代表例の照合も行う。

本番の切り替えでは、まず隔離した永続 DB へ同じ試験を行い、業務データと削除済み個人データの扱いを確認してから接続先を切り替える。
既存の DB を上書きしない。

記録にはバックアップのオブジェクト名、実行時刻、復元先、件数の比較、検査結果、所要時間と復旧時点を残し、鍵と資格情報は含めない。

## ロールバックと中止

スキーマ変更は新旧イメージが共存できる拡張に限る。
旧イメージとの互換性を確かめてから戻す。

```bash
mise run single-host -- rollback -i "$INVENTORY"
```

更新の途中で失敗した場合、この操作は最後に疎通を確認したリリースへ戻す。
更新が成功した後に実行すると、一つ前のリリースへ戻す。
初回デプロイが失敗した場合は、原因を直してデプロイをやり直す。
更新が中断した状態では、デプロイかロールバックを完了してからバックアップ、保守バッチ、seed を再開する。

端末や SSH が途中で切れた場合は、運用者全員の Ansible 実行が終わり、VM に起動中の Compose 操作がないことを確かめる。
そのうえで、残留した `/run/lock/idmagic-operation` が空なら `sudo rmdir /run/lock/idmagic-operation` で解放し、デプロイまたはロールバックを再実行する。
`/opt/idmagic/deploy-pending` は疎通に成功した playbook が消す。

強制中断した隔離復元では `/var/lib/idmagic/restore.*` に鍵とダンプが残り得るため、動作が止まったことを確認して除去する。
強制中断した管理者 seed では `/etc/idmagic/seed/` に残った入力ファイルも除去する。

ロールバックではスキーマ適用を省き、DB のボリュームを保持する。
スキーマと互換性がない場合はイメージの後退を中止し、隔離 DB での復元と移行を計画する。

VM とディスクとバケットは削除保護があるため、廃止時はバックアップの保管と復元を確認する別の作業で扱う。

## OS 更新と検証環境の記録

運用者はメンテナンス時間内にバックアップの成功を確認し、IAP 経由で Ubuntu のパッケージ更新候補を確認する。
通常のホスト再適用は不足パッケージの導入と設定の修正を行う。

OS の更新が必要なら運用者が `sudo apt-get update` と `sudo apt-get upgrade` を実行し、`/var/run/reboot-required` または更新内容に応じて `sudo systemctl reboot` を行う。
再起動後は同じ inventory でホストの構成を再適用し、Docker、timer、HTTPS と DB データおよび Caddy の証明書の保持を確認する。

VM を交換する場合は保持した起動ディスクをレビュー済みの OpenTofu plan で接続し、同じ確認を行う。
ディスクを失った場合は専用バケットのバックアップを隔離環境で復元してから切り替える。

検証記録には、OpenTofu と Ansible の適用前差分、二度目の適用、ドリフト修正、IAP と公開ポート、HTTPS、再起動後のデータと証明書、GCS バックアップ取得と隔離復元の結果を残す。
切り戻し試験では互換性のある二つのリリースを使い、失敗時の `current` の保持と、スキーマを逆適用せずに HTTPS が戻ることを確かめる。
ローカルの構成検査とクラウド環境の観測結果は区別して記録する。
