#!/usr/bin/env bash
# mise run test-easyssf の本体。独立した SSF の受信側 easyssf を、固定した版と内容で取得し、手元で動かす
# IdMagic へ接続させる。手順と結果の読み方は docs/development/easyssf.md が定める。
set -euo pipefail

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
jars="$repo_root/.easyssf"
mkdir -p "$jars"
while read -r sum path; do
  jar="$jars/$(basename "$path")"
  if ! echo "$sum  $jar" | shasum -a 256 -c --status 2>/dev/null; then
    curl -fsSL -o "$jar.part" "https://repo1.maven.org/maven2/$path"
    echo "$sum  $jar.part" | shasum -a 256 -c --status || { echo "checksum mismatch: $path" >&2; exit 1; }
    mv "$jar.part" "$jar"
  fi
done <<'JARS'
b6efb2182cdd3a59d0268047b56efb307004141a1fd248c79e2723f66a429fd4 org/easyssf/easyssf-core/0.9.0/easyssf-core-0.9.0.jar
6a351ec8ca005ea0949f6130890e138cf3615b733206e55989fb5cbf73d79736 org/easyssf/easyssf-receiver/0.9.0/easyssf-receiver-0.9.0.jar
33152ea83ec50d22706fdaf3b07acbcd716f9a68edcabdd7c4d02843cbdcdcf6 com/nimbusds/nimbus-jose-jwt/10.9.1/nimbus-jose-jwt-10.9.1.jar
7b751d952061954d5abfed7181c1f645d336091b679891591d63329c622eb832 org/slf4j/slf4j-api/2.0.17/slf4j-api-2.0.17.jar
ddfea59ac074c6d3e24ac2c38622d2d963895e17f70b38ed4bdae4d780be6964 org/slf4j/slf4j-simple/2.0.17/slf4j-simple-2.0.17.jar
JARS

receiver="$jars/receiver"
cat >"$receiver" <<RECEIVER
#!/usr/bin/env bash
exec java -cp "$jars/*" "$repo_root/tools/easyssf-receiver/Receiver.java" "\$@"
RECEIVER
chmod +x "$receiver"

cd "$repo_root"
golangci-lint run --allow-serial-runners --build-tags=easyssf ./backend/shared/http/server_http
VERIFICATION_RUN_ID=$(date +%s) EASYSSF_RECEIVER="$receiver" bun run tools/verification/src/main.ts \
  --require-test TestEasyssfConnectsToIdMagic --report .verification/test-easyssf.json -- \
  -tags=easyssf ./backend/shared/http/server_http -run '^TestEasyssfConnectsToIdMagic$'
