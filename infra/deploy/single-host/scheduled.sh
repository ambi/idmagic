#!/usr/bin/env bash
set -euo pipefail
umask 077

# Ansible は同じ flock で操作ディレクトリを作り、複数タスクにまたがる排他を保つ。
exec 9>/run/lock/idmagic-host.lock
flock -n 9 || { echo "another operation is running" >&2; exit 1; }
if [[ -d /run/lock/idmagic-operation && ${2:-} != --operation-lock ]]; then
  echo "an operator is running an exclusive operation" >&2
  exit 1
fi
if [[ -e /opt/idmagic/deploy-pending ]]; then
  echo "resume or roll back the interrupted deployment" >&2
  exit 1
fi

revision=$(jq -er '.current | select(test("^[a-f0-9]{40}$"))' /opt/idmagic/release.json)
release="/opt/idmagic/releases/$revision/infra/deploy/single-host"
runtime=/etc/idmagic/runtime.env

compose() {
  docker compose --project-name idmagic --env-file "$runtime" \
    --env-file "$release/images.env" -f "$release/compose.yaml" "$@"
}

backup() (
  export BACKUP_DIR
  BACKUP_DIR=$(mktemp -d /var/lib/idmagic/backup/run.XXXXXX)
  trap 'rm -rf "$BACKUP_DIR"' EXIT
  compose run --rm -T backup
  local dump archive token bucket
  local dumps=("$BACKUP_DIR"/*.dump)
  dump=${dumps[0]}
  archive="${dump%.dump}.tar.gz"
  cp /etc/idmagic/data-master-keyset.json "$BACKUP_DIR/data-master-keyset.json"
  cp "$release/images.env" "$BACKUP_DIR/images.env"
  tar -czf "$archive" -C "$BACKUP_DIR" "$(basename "$dump")" \
    "$(basename "$dump").sha256" data-master-keyset.json images.env
  bucket=$(awk -F= '$1 == "BACKUP_BUCKET" {print $2}' "$runtime")
  [[ "$bucket" =~ ^[a-z0-9][-a-z0-9.]+[a-z0-9]$ ]]
  token=$(curl --fail --silent --show-error --noproxy '*' -H 'Metadata-Flavor: Google' \
    http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token | jq -er .access_token)
  # curl の標準入力だけに短命トークンを渡す。
  printf 'header = "Authorization: Bearer %s"\n' "$token" | \
    curl --config - --fail --silent --show-error -X POST \
      -H 'Content-Type: application/gzip' --data-binary "@$archive" \
      "https://storage.googleapis.com/upload/storage/v1/b/${bucket}/o?uploadType=media&ifGenerationMatch=0&name=$(basename "$archive")" >/dev/null
  echo "backup uploaded: gs://${bucket}/$(basename "$archive")"
)

case "${1:-}" in
  backup) backup ;;
  batch)
    compose run --rm -T batch retention-sweep
    compose run --rm -T batch signing-key-lifecycle --cadence-days=90 --grace-days=7
    compose run --rm -T batch data-key-lifecycle --cadence-days=90 ;;
  *) echo "usage: idmagic-scheduled {backup|batch}" >&2; exit 2 ;;
esac
