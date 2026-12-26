#!/usr/bin/env bash
# mise run test-conformance の本体。OpenID Foundation の適合試験スイートと IdMagic を使い捨てのスタックで起動し、
# infra/conformance/plans.txt の試験計画を実行して、結果を .conformance/results/<時刻>/ に残し、スタックを破棄する。
#
# Docker、localhost の待受け、ホストの Chrome を使うので、サンドボックスの外で実行する。
# 手順と結果の読み方は docs/development/conformance-suite.md が定める。
set -euo pipefail

if [[ $# -ne 0 && ( $# -ne 2 || $1 != --rerun || -z $2 ) ]]; then
  echo 'usage: mise run test-conformance [-- --rerun <plan-number>]' >&2
  exit 2
fi

# スイートのイメージの版と、イメージに入っていない実行器（scripts/run-test-plan.py）を取るリポジトリの commit。
# 二つは同じ版を指す。版を上げるときは両方を変え、期待どおりの失敗と省略の一覧を見直す。
suite_tag=release-v5.3.6
suite_commit=20a8e959e9502c3a48a04c895b06f17afcf9c02e
suite_repository=https://gitlab.com/openid/conformance-suite.git

repo_root=$(git rev-parse --show-toplevel)
# Colima はホームディレクトリの外を共有しないので、コンテナへ渡すものはリポジトリの中に置く。
work_dir="$repo_root/.conformance"
results_dir="$work_dir/results/$(date -u +%Y%m%dT%H%M%SZ)"
compose=(docker compose -f "$repo_root/infra/conformance/docker-compose.yaml")

mkdir -p "$work_dir/bin" "$results_dir"

echo '==> build the IdMagic API and worker for the container'
arch=$(docker version --format '{{.Server.Arch}}')
GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -o "$work_dir/bin/" "$repo_root/idmagic/cmd/idmagic" "$repo_root/idmagic/cmd/idmagic-worker"

echo '==> build the UI'
mise run build-ui

echo "==> fetch the suite runner at $suite_commit"
suite_dir="$work_dir/suite-$suite_commit"
if [[ ! -d "$suite_dir/scripts" ]]; then
  rm -rf "$suite_dir"
  git init --quiet "$suite_dir"
  git -C "$suite_dir" fetch --quiet --depth 1 "$suite_repository" "$suite_commit"
  git -C "$suite_dir" checkout --quiet FETCH_HEAD
fi

CONFORMANCE_SUITE_TAG=$suite_tag
CONFORMANCE_SUITE_DIR=$suite_dir
CONFORMANCE_BIN_DIR=$work_dir/bin
CONFORMANCE_UI_DIR=$repo_root/idmagic/frontend/dist
CONFORMANCE_RESULTS_DIR=$results_dir
# 使い捨てのスタックだけで使う値なので、実行ごとに作り、残さない。
CONFORMANCE_CLIENT_SECRET=$(openssl rand -hex 24)
CONFORMANCE_USER_PASSWORD=$(openssl rand -hex 24)
CONFORMANCE_DB_PASSWORD=$(openssl rand -hex 24)
export CONFORMANCE_SUITE_TAG CONFORMANCE_SUITE_DIR CONFORMANCE_BIN_DIR CONFORMANCE_UI_DIR \
  CONFORMANCE_RESULTS_DIR CONFORMANCE_CLIENT_SECRET CONFORMANCE_USER_PASSWORD CONFORMANCE_DB_PASSWORD

CONFORMANCE_RP_CONFIG_DIR=$(mktemp -d "$work_dir/rp-config.XXXXXX")
export CONFORMANCE_RP_CONFIG_DIR
stop_file="$results_dir/.stop-browser"
driver_pid=''
driver_status=0
cleanup() {
  touch "$stop_file"
  if [[ -n "$driver_pid" ]]; then wait "$driver_pid" || driver_status=$?; fi
  "${compose[@]}" logs --no-color >"$results_dir/stack.log" 2>&1 || true
  "${compose[@]}" --profile runner down --volumes --remove-orphans >/dev/null 2>&1 || true
  rm -f "$stop_file"
  rm -f "$CONFORMANCE_RP_CONFIG_DIR/oidcc-rp-config.json"
  rmdir "$CONFORMANCE_RP_CONFIG_DIR"
  echo "results: $results_dir (${SECONDS}s)"
}
# 中断されてもスタックを残さない。INT と TERM は EXIT の後片付けへ進める。
trap 'exit 130' INT TERM
trap cleanup EXIT

jq --arg secret "$CONFORMANCE_CLIENT_SECRET" 'del(.browser_expected_failures) | .client.client_secret = $secret' \
  "$repo_root/infra/conformance/oidcc-rp-config.json" >"$CONFORMANCE_RP_CONFIG_DIR/oidcc-rp-config.json"

echo '==> start the stack'
# 強制終了した前回の実行が残したスタックがあれば、ポートを塞がないよう先に消す。
"${compose[@]}" --profile runner down --volumes --remove-orphans >/dev/null 2>&1 || true
"${compose[@]}" up --detach --quiet-pull

wait_for() {
  local name=$1 url=$2
  for ((attempt = 0; attempt < 120; attempt++)); do
    if curl --silent --fail --insecure --output /dev/null --resolve "idmagic.test:9443:127.0.0.1" \
      --resolve "localhost.emobix.co.uk:8443:127.0.0.1" "$url"; then
      return 0
    fi
    sleep 1
  done
  echo "$name did not become ready: $url" >&2
  return 1
}
wait_for 'IdMagic' 'https://idmagic.test:9443/realms/default/.well-known/openid-configuration'
wait_for 'the conformance suite' 'https://localhost.emobix.co.uk:8443/api/runner/available'

# 全計画の試験は、動的登録で 100 を超えるクライアントをデフォルトのテナントに作る。製品のデフォルトの上限（テナントあたり
# 100）に達すると、後半の計画の登録が quota_exceeded で拒否され、試験が中断する。使い捨てのスタックなので、
# 試験の前にデフォルトのテナントの上限だけを上書きする。シードと設定には上限を変える経路がない。
echo '==> raise the OAuth2 client quota of the default tenant'
"${compose[@]}" exec -T postgres psql -U idmagic -d idmagic -v ON_ERROR_STOP=1 --quiet -c \
  "INSERT INTO tenant_quotas (tenant_id, oauth2_clients) VALUES ('00000000-0000-4000-8000-000000000000', 1000)
   ON CONFLICT (tenant_id) DO UPDATE SET oauth2_clients = EXCLUDED.oauth2_clients"

echo '==> drive the browser and run the test plans'
bun run "$repo_root/tools/conformance/src/main.ts" "$stop_file" 2>&1 | tee "$results_dir/browser.log" &
driver_pid=$!

status=0
"${compose[@]}" --profile runner run --rm runner "$@" || status=$?
# 途中で失敗したときと中断されたときは trap が後片付けをする。正常の終わりでは直接呼ぶ。
trap - EXIT
cleanup
if [[ $status -eq 0 ]]; then status=$driver_status; fi
exit "$status"
