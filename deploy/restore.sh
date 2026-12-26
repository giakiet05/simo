#!/bin/sh
# Restores a file made by backup.sh into an empty database.
#
#   DATABASE_URL=... ./restore.sh /backups/simo-20270101T000000Z.dump
#
# Try it regularly on a separate database: an untested backup is only a guess.
set -eu
: "${DATABASE_URL:?}" "${1:?usage: restore.sh FILE}"
tables=$(psql "$DATABASE_URL" -Atc "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")
if [ "$tables" != 0 ]; then
  echo "the target database is not empty, nothing was changed" >&2
  exit 1
fi
pg_restore --single-transaction --exit-on-error --no-owner --no-privileges --dbname="$DATABASE_URL" "$1"
psql "$DATABASE_URL" -Atc "SELECT count(*) || ' users, ' || (SELECT count(*) FROM transactions) || ' transactions restored' FROM users"
