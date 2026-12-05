#!/usr/bin/env bash
# Verifies that infra/schema/postgres.sql converges under psqldef against an
# empty PostgreSQL database: apply -> dry-run (no-op) -> apply -> dry-run
# (no-op). The database is a disposable embedded PostgreSQL (see
# empty-database.sh). See wi-308-reconsider-psqldef-adoption in work-items/done/
# for the bug classes this specifically guards against.
# It then regenerates the schema reference from the converged database and
# fails if infra/schema/schema.json differs, so the committed reference cannot
# fall behind postgres.sql. psqldef and tbls are the versions pinned in mise.toml.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."
# shellcheck source=infra/schema/empty-database.sh
. infra/schema/empty-database.sh

readonly NO_OP_MARKER="-- Nothing is modified --"
readonly REFERENCE="infra/schema/schema.json"

check_converged() {
  local label="$1" out
  out="$(psqldef_run --dry-run)"
  if [ "$out" != "$NO_OP_MARKER" ]; then
    echo "psqldef dry-run produced DDL $label:" >&2
    echo "$out" >&2
    echo "See infra/schema/README.md Rules for known psqldef bug classes (wi-308)." >&2
    exit 1
  fi
}

start_empty_database

echo "== apply (1st, empty database) =="
psqldef_run --apply >/dev/null

echo "== dry-run (expect no-op) =="
check_converged "after applying to an empty database"

echo "== apply (2nd, should be a no-op) =="
psqldef_run --apply >/dev/null

echo "== dry-run (expect no-op again) =="
check_converged "after a second, supposedly no-op apply"

echo "schema convergence check passed"

echo "== schema reference (expect $REFERENCE to be current) =="
write_schema_reference "$WORK_DIR/schema.json"
if ! diff -u "$REFERENCE" "$WORK_DIR/schema.json" >"$WORK_DIR/reference.diff"; then
  head -n 80 "$WORK_DIR/reference.diff" >&2
  echo "$REFERENCE is stale; run: mise run generate-schema-reference" >&2
  exit 1
fi

echo "schema reference check passed"
