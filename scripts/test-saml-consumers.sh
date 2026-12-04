#!/usr/bin/env bash
# mise run test-saml-consumers の本体。IdMagic の HTTP ハンドラーが SP へ渡す SAML の出力を書き出し、
# IdMagic と XML の正規化と署名の実装を共有しない SP（node-saml）に判定させる。
# 手順と結果の読み方は docs/development/saml-consumers.md が定める。
# 終了コードは、0 が全項目の一致、1 が判定の不一致、3 が出力の書き出しか項目の準備の失敗である。
set -euo pipefail

repo_root=$(git rev-parse --show-toplevel)
out_dir="$repo_root/.saml-consumers/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$out_dir"

echo "==> write the SAML outputs to $out_dir"
if ! SAML_CONSUMERS_OUT="$out_dir" go test -count=1 -tags=samlconsumers \
  -run '^TestExportOutputsForSAMLConsumers$' ./backend/saml/internal/handlers_http; then
  echo 'failed to write the SAML outputs' >&2
  exit 3
fi

echo '==> let node-saml judge the outputs'
status=0
bun run "$repo_root/tools/saml-consumers/src/main.ts" "$out_dir" | tee "$out_dir/node-saml.txt" || status=$?
exit "$status"
