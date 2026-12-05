# Starts a disposable, empty embedded PostgreSQL for the schema scripts in this
# directory. Source it from bash after `set -euo pipefail`, then call
# start_empty_database. It runs idmagic-dev-infra on a free port, so the
# callers need no Docker and never touch a developer's running dev stack.
#
# After start_empty_database returns, WORK_DIR is a scratch directory removed on
# exit, DATABASE_URL is the connection URL, and PG_USER, PG_HOST, PG_PORT,
# PG_DATABASE and the exported PGPASSWORD carry the same values for psqldef.
#
# shellcheck shell=bash

readonly SCHEMA="infra/schema/postgres.sql"

WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/idmagic-schema.XXXXXX")"
INFRA_PID=

stop_empty_database() {
  if [ -n "$INFRA_PID" ]; then
    kill "$INFRA_PID" 2>/dev/null || true
    wait "$INFRA_PID" 2>/dev/null || true
  fi
  rm -rf "$WORK_DIR"
}
trap stop_empty_database EXIT

start_empty_database() {
  local ready_file="$WORK_DIR/ready.json" ready_wait=0
  go build -o "$WORK_DIR/" ./backend/cmd/idmagic-dev-infra
  "$WORK_DIR/idmagic-dev-infra" --empty --postgres-port 0 --ready-file "$ready_file" \
    --schema "$SCHEMA" >/dev/null &
  INFRA_PID=$!

  while [ ! -f "$ready_file" ]; do
    if ! kill -0 "$INFRA_PID" 2>/dev/null; then
      wait "$INFRA_PID" || true
      INFRA_PID=
      echo "embedded PostgreSQL exited before becoming ready" >&2
      exit 1
    fi
    if [ "$ready_wait" -ge 300 ]; then
      echo "timed out waiting for embedded PostgreSQL" >&2
      exit 1
    fi
    sleep 1
    ready_wait=$((ready_wait + 1))
  done

  # database_url is postgres://<user>:<password>@<host>:<port>/<database>?sslmode=disable.
  DATABASE_URL="$(jq -r .database_url "$ready_file")"
  local rest credentials host_port database
  rest="${DATABASE_URL#postgres://}"
  credentials="${rest%%@*}"
  rest="${rest#*@}"
  host_port="${rest%%/*}"
  database="${rest#*/}"
  PG_USER="${credentials%%:*}"
  PG_HOST="${host_port%:*}"
  PG_PORT="${host_port##*:}"
  PG_DATABASE="${database%%\?*}"
  export PGPASSWORD="${credentials#*:}"
}

psqldef_run() {
  psqldef -U "$PG_USER" -h "$PG_HOST" -p "$PG_PORT" "$PG_DATABASE" --file "$SCHEMA" "$@"
}

# Writes the schema reference JSON for the database to $1. tbls extracts it;
# jq removes what depends on the build machine or repeats another field, and
# orders the arrays by name so the PostgreSQL collation cannot reorder them.
# Columns keep their definition order.
write_schema_reference() {
  local raw="$WORK_DIR/tbls.json"
  tbls out -t json --dsn "$DATABASE_URL" -o "$raw" 2>"$WORK_DIR/tbls.log" || {
    cat "$WORK_DIR/tbls.log" >&2
    return 1
  }
  jq --indent 2 '
    del(.driver.database_version, .functions)
    | .tables |= (map(
        .indexes |= sort_by(.name)
        | .constraints |= (map(select(.type != "n")) | sort_by(.name))
        | if .triggers then .triggers |= sort_by(.name) else . end
      ) | sort_by(.name))
    | .relations |= sort_by(.table, .def)
  ' "$raw" >"$1"
}
