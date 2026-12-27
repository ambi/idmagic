#!/usr/bin/env bash
# IdMagic と MCP Gateway をビルドし、examples/mcp-client-walkthrough のスクリプトを実行する。

set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
BIN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/idmagic-mcp-bin.XXXXXX")
trap 'rm -rf "$BIN_DIR"' EXIT
# Ctrl-C は子のスクリプトが受けて後始末をするので、その終了を待ってから実行ファイルを消す。
trap : INT TERM

cd "$ROOT_DIR"
echo "Building IdMagic and the MCP Gateway..."
go build -o "$BIN_DIR/" ./idmagic/cmd/idmagic ./mcpgateway/cmd/idmagic-mcp-gateway
cd examples/mcp-client-walkthrough
bun install --frozen-lockfile --silent
IDMAGIC_BIN="$BIN_DIR/idmagic" MCP_GATEWAY_BIN="$BIN_DIR/idmagic-mcp-gateway" bun run "$@"
