#!/usr/bin/env bash
set -euo pipefail
export PUBLIC_HOST=validation.example.com BACKUP_BUCKET=validation
export POSTGRES_PASSWORD="${RANDOM}${RANDOM}"
digest=sha256:0000000000000000000000000000000000000000000000000000000000000000
export IDMAGIC_IMAGE="asia-northeast1-docker.pkg.dev/validation/idmagic/idmagic@$digest"
export FRONTEND_IMAGE="asia-northeast1-docker.pkg.dev/validation/idmagic/idmagic-frontend@$digest"
export POSTGRES_IMAGE="postgres@$digest" PSQLDEF_IMAGE="sqldef/psqldef@$digest"
docker compose -f infra/deploy/single-host/compose.yaml --profile tools --profile restore config --quiet
docker run --rm -e SITE_ADDRESS=validation.example.com -e BACKEND_ADDRESS=http://api:8081 \
  -v "$PWD/frontend/Caddyfile:/etc/caddy/Caddyfile:ro" caddy:2.11.9-alpine \
  caddy adapt --config /etc/caddy/Caddyfile --validate >/dev/null
tofu -chdir=infra/deploy/single-host/tofu fmt -check
tofu -chdir=infra/deploy/single-host/tofu init -backend=false -input=false
tofu -chdir=infra/deploy/single-host/tofu validate
tofu -chdir=infra/deploy/single-host/tofu test
tofu -chdir=infra/deploy/single-host/bootstrap fmt -check
tofu -chdir=infra/deploy/single-host/bootstrap init -backend=false -input=false
tofu -chdir=infra/deploy/single-host/bootstrap validate
shellcheck infra/deploy/single-host/host.sh infra/deploy/single-host/check.sh
