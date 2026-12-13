#!/usr/bin/env bash
set -euo pipefail
umask 077

test "$(id -u)" -eq 0 || { echo "run as root" >&2; exit 1; }
exec 9>/run/lock/idmagic-host.lock
flock -n 9 || { echo "another operation is running" >&2; exit 1; }

# runtime.env は運用者が root 専用で置く。任意の利用者が書いたファイルを source しない。
test "$(stat -c '%u:%a' /etc/idmagic/runtime.env)" = "0:600" || {
  echo "runtime.env must be root-owned with mode 0600" >&2; exit 1;
}
set -a
# shellcheck source=/dev/null
source /etc/idmagic/runtime.env
set +a
: "${PUBLIC_HOST:?}" "${BACKUP_BUCKET:?}"
pending=/opt/idmagic/deploy-pending
release=""
if test -L /opt/idmagic/current; then release=$(readlink -f /opt/idmagic/current); fi

compose() {
  test -n "$release" || { echo "no deployed release" >&2; return 1; }
  docker compose --project-name idmagic --env-file /etc/idmagic/runtime.env \
    --env-file "$release/infra/deploy/single-host/images.env" \
    -f "$release/infra/deploy/single-host/compose.yaml" "$@"
}

metadata_token() {
  curl --fail --silent --show-error --noproxy '*' -H 'Metadata-Flavor: Google' \
    http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token | jq -er .access_token
}

login_registry() {
  export DOCKER_CONFIG
  DOCKER_CONFIG=$(mktemp -d)
  metadata_token | docker login -u oauth2accesstoken --password-stdin https://asia-northeast1-docker.pkg.dev
}

backup() (
  install -d -m 0700 /var/lib/idmagic/backup
  export BACKUP_DIR
  BACKUP_DIR=$(mktemp -d /var/lib/idmagic/backup/run.XXXXXX)
  trap 'rm -rf "$BACKUP_DIR"' EXIT
  compose run --rm -T backup
  local dump archive token
  local dumps=("$BACKUP_DIR"/*.dump)
  dump=${dumps[0]}
  archive="${dump%.dump}.tar.gz"
  # DB とマスター鍵を同じ時点の組として保管する。バケットは非公開で暗号化される。
  cp /etc/idmagic/data-master-keyset.json "$BACKUP_DIR/data-master-keyset.json"
  cp "$release/infra/deploy/single-host/images.env" "$BACKUP_DIR/images.env"
  (cd "$BACKUP_DIR" && tar -czf "$archive" "$(basename "$dump")" \
    "$(basename "$dump").sha256" data-master-keyset.json images.env)
  token=$(metadata_token)
  # トークンを引数やログに出さず、curl の標準入力から設定する。
  printf 'header = "Authorization: Bearer %s"\n' "$token" | \
    curl --config - --fail --silent --show-error -X POST \
      -H 'Content-Type: application/gzip' --data-binary "@$archive" \
      "https://storage.googleapis.com/upload/storage/v1/b/${BACKUP_BUCKET}/o?uploadType=media&ifGenerationMatch=0&name=$(basename "$archive")" >/dev/null
  echo "backup uploaded: gs://${BACKUP_BUCKET}/$(basename "$archive")"
)

deploy() {
  local next=$1 schema_mode=$2 previous registry issuer
  next=$(realpath "$next")
  case "$next" in /opt/idmagic/releases/*) ;; *) echo "release must be under /opt/idmagic/releases" >&2; exit 2;; esac
  previous=$release
  if test ! -f "$pending" && test -n "$previous"; then
    backup
  fi
  release=$next
  # config の出力にはシークレットが含まれるので表示しない。
  compose config --quiet
  while IFS='=' read -r key value; do
    case "$key" in
      IDMAGIC_IMAGE|FRONTEND_IMAGE|POSTGRES_IMAGE|PSQLDEF_IMAGE)
        [[ "$value" =~ @sha256:[a-f0-9]{64}$ ]] || { echo "$key must use a digest" >&2; exit 2; } ;;
      ''|'#'*) ;;
      *) echo "unexpected images.env key: $key" >&2; exit 2;;
    esac
  done < "$release/infra/deploy/single-host/images.env"
  registry=$(compose config --format json | jq -er '.services.api.image | split("/")[0]')
  [[ "$registry" = "asia-northeast1-docker.pkg.dev" ]] || { echo "unexpected registry" >&2; exit 2; }
  trap 'if test -n "${DOCKER_CONFIG:-}"; then rm -rf "$DOCKER_CONFIG"; fi' EXIT
  login_registry
  compose --profile tools pull
  # ここから先が失敗した場合、rollback は最後に疎通を確認した current へ戻す。
  touch "$pending"
  compose up -d --wait postgres
  if test "$schema_mode" = apply; then
    # run で新規コンテナを作り、過去の schema の正常終了を使い回さない。
    compose run --rm -T schema
  fi
  compose up -d api worker frontend
  issuer="https://${PUBLIC_HOST}/realms/default"
  curl --fail --silent --show-error --retry 30 --retry-all-errors --retry-delay 5 \
    "$issuer/.well-known/openid-configuration" | \
    jq -e --arg issuer "$issuer" '.issuer == $issuer' >/dev/null
  if test -n "$previous" && test "$previous" != "$release"; then
    ln -sfn "$previous" /opt/idmagic/previous
  fi
  ln -sfn "$release" /opt/idmagic/current
  rm -f "$pending"
  echo "deployed: $release"
}

operation=${1:-}
if test -f "$pending"; then
  case "$operation" in
    backup|batch|seed)
      echo "finish the interrupted deployment or roll back before running $operation" >&2
      exit 1 ;;
  esac
fi

case "$operation" in
  deploy)
    test "$#" -eq 2 || { echo "usage: idmagic-host deploy <release-dir>" >&2; exit 2; }
    deploy "$2" apply ;;
  rollback)
    target=/opt/idmagic/previous
    if test -f "$pending"; then target=/opt/idmagic/current; fi
    test -L "$target" || { echo "no verified release to roll back to" >&2; exit 2; }
    deploy "$(readlink -f "$target")" keep ;;
  backup) backup ;;
  batch)
    compose run --rm -T batch retention-sweep
    compose run --rm -T batch signing-key-lifecycle --cadence-days=90 --grace-days=7
    compose run --rm -T batch data-key-lifecycle --cadence-days=90 ;;
  seed)
    shift
    compose run --rm -T seed "$@" ;;
  restore)
    test "$#" -eq 2 || { echo "usage: idmagic-host restore <local-backup.tar.gz>" >&2; exit 2; }
    restore_dir=$(mktemp -d /var/lib/idmagic/restore.XXXXXX)
    # 信頼する自環境のバックアップだけを指定する。
    tar -xzf "$(realpath "$2")" --no-same-owner -C "$restore_dir"
    chown 65532:65532 "$restore_dir/data-master-keyset.json"
    chmod 0400 "$restore_dir/data-master-keyset.json"
    export DATA_MASTER_KEYSET_FILE="$restore_dir/data-master-keyset.json"
    compose_restore() {
      docker compose --project-name idmagic --env-file /etc/idmagic/runtime.env \
        --env-file "$restore_dir/images.env" -f "$release/infra/deploy/single-host/compose.yaml" "$@"
    }
    cleanup_restore() {
      compose_restore --profile restore rm -sf restore-postgres || true
      rm -rf "$restore_dir"
      if test -n "${DOCKER_CONFIG:-}"; then rm -rf "$DOCKER_CONFIG"; fi
    }
    trap cleanup_restore EXIT
    login_registry
    compose_restore --profile restore pull restore-postgres batch
    compose_restore --profile restore rm -sf restore-postgres
    compose_restore up -d --wait restore-postgres
    dumps=("$restore_dir"/*.dump)
    test "${#dumps[@]}" -eq 1
    dump=${dumps[0]}
    # 元の checksum は出力先の絶対パスを含むため、内容のハッシュだけを比較する。
    test "$(sha256sum "$dump" | cut -d ' ' -f1)" = "$(cut -d ' ' -f1 "${dump}.sha256")"
    compose_restore exec -T restore-postgres pg_restore -U idmagic -d idmagic_restore \
      --exit-on-error --no-owner --no-privileges < "$dump"
    compose_restore exec -T restore-postgres psql -v ON_ERROR_STOP=1 -U idmagic -d idmagic_restore -c \
      'TRUNCATE oauth2_authorization_requests, oauth2_authorization_codes, oauth2_par_requests, oauth2_device_codes, oauth2_replay_jtis, oauth2_token_exchange_grants, oauth2_access_token_denylist, webauthn_sessions, login_throttle_counters, saml_authnrequest_replays'
    compose_restore run --no-deps --rm -T -e "DATABASE_URL=postgres://idmagic:${POSTGRES_PASSWORD}@restore-postgres:5432/idmagic_restore?sslmode=disable" \
      batch restore-consistency-check
    echo "isolated restore completed; production volume was not mounted" ;;
  *) echo "usage: idmagic-host {deploy <release>|rollback|backup|batch|seed <args>|restore <archive>}" >&2; exit 2 ;;
esac
