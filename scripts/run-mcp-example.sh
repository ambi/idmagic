#!/usr/bin/env bash
# IdMagic、MCP Gateway、開発用 PostgreSQL の起動コマンドをビルドし、MCP の例を実行する。

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
BIN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/idmagic-mcp-bin.XXXXXX")
trap 'rm -rf "$BIN_DIR"' EXIT
# Ctrl-C は子のスクリプトが受けて後始末をするので、その終了を待ってから実行ファイルを消す。
trap : INT TERM

cd "$ROOT_DIR"
echo "IdMagic、MCP Gateway、開発環境の起動コマンドをビルドしています"
go build -o "$BIN_DIR/" ./idmagic/cmd/idmagic ./idmagic/cmd/idmagic-dev-infra ./mcpgateway/cmd/idmagic-mcp-gateway
cd examples/mcp-client-walkthrough
bun install --frozen-lockfile --silent
IDMAGIC_BIN="$BIN_DIR/idmagic" IDMAGIC_DEV_INFRA_BIN="$BIN_DIR/idmagic-dev-infra" \
  MCP_GATEWAY_BIN="$BIN_DIR/idmagic-mcp-gateway" bun run "$@"
