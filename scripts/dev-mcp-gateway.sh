#!/usr/bin/env bash
# 起動中の mise run dev（または dev-memory）の IdMagic に、管理画面を持つ MCP Gateway をつなぐ。
# 平文の HTTP はループバックだけで使える (REQ-MCPGATEWAY-001)。

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
REALM_URL=${REALM_URL:-http://localhost:5173/realms/default}
GATEWAY_PORT=${GATEWAY_PORT:-8090}
SAMPLE_PORT=${SAMPLE_PORT:-8091}
PUBLIC_URL=http://localhost:$GATEWAY_PORT
RUN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/idmagic-dev-mcp-gateway.XXXXXX")
INFRA_PID=
GATEWAY_PID=
SAMPLE_PID=

cleanup() {
  # 端末の Ctrl-C に続けて呼び出し元の SIGTERM も届き得るので、後始末の途中で止まらないようにする。
  trap - EXIT
  trap '' INT TERM
  # 組み込み PostgreSQL は、起動した idmagic-dev-infra が終わるときに止める。
  for pid in "$GATEWAY_PID" "$SAMPLE_PID" "$INFRA_PID"; do
    if [ -n "$pid" ]; then
      kill "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
    fi
  done
  rm -rf "$RUN_DIR"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

curl --fail --silent --output /dev/null "$REALM_URL/.well-known/openid-configuration" || {
  echo "IdMagic is not running at $REALM_URL; start it first with: mise run dev" >&2
  exit 1
}

cd "$ROOT_DIR"
echo "Building local development binaries..."
go build -o "$RUN_DIR/" ./idmagic/cmd/idmagic-dev-infra ./mcpgateway/cmd/idmagic-mcp-gateway

# ゲートウェイは IdMagic と DB を共有しない。
cat mcpgateway/internal/upstreamoauth/selfhost/schema.sql mcpgateway/internal/upstreamoauth/selfhost/connectors.sql \
  mcpgateway/schema.sql >"$RUN_DIR/schema.sql"
"$RUN_DIR/idmagic-dev-infra" --postgres-port 0 --schema "$RUN_DIR/schema.sql" --ready-file "$RUN_DIR/ready.json" &
INFRA_PID=$!
for _ in $(seq 300); do
  [ -f "$RUN_DIR/ready.json" ] && break
  kill -0 "$INFRA_PID" 2>/dev/null || {
    echo "The gateway database exited before becoming ready" >&2
    exit 1
  }
  sleep 0.5
done
jq -er .database_url "$RUN_DIR/ready.json" >"$RUN_DIR/database-url"
printf '%s' "${DEMO_CLIENT_SECRET:-demo-client-secret}" >"$RUN_DIR/client-secret"

# クライアントは開発用のシードの「MCP Gateway」で、鍵はデモのクライアントと同じ、リポジトリにある開発専用のものである。
cat >"$RUN_DIR/gateway.yaml" <<YAML
listen: 127.0.0.1:$GATEWAY_PORT
management:
  public_url: $PUBLIC_URL
  database_url_file: $RUN_DIR/database-url
  keyset_file: $ROOT_DIR/infra/docker/data-master-keyset.dev.json
  tenants:
    - name: default
      idmagic:
        realm_url: $REALM_URL
        client_id: 00000000-0000-4000-8000-000000000024
        client_secret_file: $RUN_DIR/client-secret
      private_networks: [127.0.0.0/8, "::1/128"]
      login:
        client_id: 00000000-0000-4000-8000-000000000024
        client_secret_file: $RUN_DIR/client-secret
        scopes: [openid, profile]
        signing_algorithm: PS256
        admin_claim: preferred_username
        admin_values: [alice]
YAML

# 上流として登録して試すための、認可のコードを持たない MCP サーバーである。
(
  cd examples/mcp-client-walkthrough
  bun install --frozen-lockfile --silent
  PORT=$SAMPLE_PORT exec bun run server.ts
) &
SAMPLE_PID=$!

echo "Sample upstream:   http://127.0.0.1:$SAMPLE_PORT/ (steps: docs/development/local-development.md)"
echo "MCP Gateway admin: $PUBLIC_URL/t/default/admin (alice / demo-password-1234)"
"$RUN_DIR/idmagic-mcp-gateway" --config "$RUN_DIR/gateway.yaml" &
GATEWAY_PID=$!
wait "$GATEWAY_PID"
