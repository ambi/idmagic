#!/usr/bin/env bash
# Regenerates infra/schema/schema.json, the schema reference the documentation
# site renders, from postgres.sql applied by psqldef to an empty embedded
# PostgreSQL (see empty-database.sh). check-convergence.sh fails when the
# committed file differs from what this script writes.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."
# shellcheck source=infra/schema/empty-database.sh
. infra/schema/empty-database.sh

start_empty_database
psqldef_run --apply >/dev/null
write_schema_reference infra/schema/schema.json
echo "wrote infra/schema/schema.json"
