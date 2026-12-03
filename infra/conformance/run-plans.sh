#!/bin/sh
# runner コンテナの中で、plans.txt の試験計画をスイートの run-test-plan.py で実行する。
# mise run test-conformance が起動する。結果の zip と標準出力の写しを /results に残す。
# 利用者の操作が要る画面は、ホストで動く tools/conformance のブラウザーの駆動が進める。
set -eu

pip install --quiet --root-user-action=ignore -r /suite/scripts/requirements.txt

while IFS= read -r plan; do
  case "$plan" in
    '' | '#'*) continue ;;
    oidcc-client-basic-certification-test-plan*)
      set -- "$@" "$plan" /rp-config/oidcc-rp-config.json ;;
    *) set -- "$@" "$plan" /conformance/oidcc-config.json ;;
  esac
done </conformance/plans.txt

# sh には pipefail がないので、tee を挟まずに終了コードを保つ。
status=0
PYTHONPATH=/suite/scripts python3 -u /conformance/run-suite.py \
  --no-parallel \
  --export-dir /results \
  --expected-failures-file /conformance/expected-failures.json \
  --expected-skips-file /conformance/expected-skips.json \
  "$@" >/results/run-test-plan.log 2>&1 || status=$?
cat /results/run-test-plan.log
exit "$status"
