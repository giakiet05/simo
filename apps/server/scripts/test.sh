#!/bin/sh
# Runs the tests against a throwaway PostgreSQL container, or against TEST_DATABASE_URL
# when it is set. Arguments go to `go test`.
set -eu
cd "$(dirname "$0")/.."

if [ -z "${TEST_DATABASE_URL:-}" ]; then
  container=$(docker run --rm -d -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=test --tmpfs /var/lib/postgresql \
    postgres:18-alpine -c fsync=off -c max_connections=300)
  trap 'docker stop "$container" >/dev/null' EXIT INT TERM
  # The image starts a temporary server first, which listens on the socket only.
  tries=0
  until docker exec "$container" pg_isready -q -h 127.0.0.1 -U postgres; do
    tries=$((tries + 1))
    [ "$tries" -lt 60 ] || { echo "PostgreSQL did not start" >&2; exit 1; }
    sleep 0.5
  done
  TEST_DATABASE_URL="postgres://postgres:test@$(docker port "$container" 5432/tcp)/postgres"
  export TEST_DATABASE_URL
fi
go test -race "$@"
