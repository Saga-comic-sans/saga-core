#!/bin/sh
# Load the demo seed into one hospital's database (dev only). Wipes the seeded tables first.
#   backend/db/seeds/seed.sh a        hospital a = CHU Alger (node-03)
#   backend/db/seeds/seed.sh b        hospital b = CHU Oran (node-07)
#   backend/db/seeds/seed.sh c        hospital c = CHU Constantine (node-11)
# DATABASE_URL overrides the target (default: the compose port of that hospital).
# The SQL files are generated from web/src/mocks: cd web && node scripts/export-seeds.mjs
set -eu
H="${1:-a}"
case "$H" in
  a) SELF=node-03; PORT=5441 ;;
  b) SELF=node-07; PORT=5442 ;;
  c) SELF=node-11; PORT=5443 ;;
  *) echo "usage: $0 a|b|c" >&2; exit 2 ;;
esac
URL="${DATABASE_URL:-postgres://saga:saga@localhost:$PORT/saga?sslmode=disable}"
DIR="$(cd "$(dirname "$0")" && pwd)"

# ponytail: every hospital gets the same clinical data, owned by itself; per-hospital datasets when demos need them
{
  echo "BEGIN;"
  echo "TRUNCATE peers, node_settings, outbox, inbox, audit_events, departments, roles, staff, credentials, second_factors, sessions, invites, preferences, patients, patient_columns, record_versions, record_events, comments, vitals, medications, files, shares, access_requests, resources, loans, notifications CASCADE;"
  cat "$DIR"/0*.sql
  echo "COMMIT;"
} | psql -v ON_ERROR_STOP=1 -q -v self="$SELF" "$URL"
echo "seed: hospital $H ($SELF) loaded"
