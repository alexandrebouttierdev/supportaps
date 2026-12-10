#!/bin/sh
set -eu

work=$(mktemp -d)
cleanup() {
  if [ -n "${server_pid:-}" ]; then
    kill -TERM "$server_pid" 2>/dev/null || true
    wait "$server_pid" || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
export APP_ENV=development APP_ADMIN_HOST=127.0.0.1 APP_HOST=127.0.0.1 APP_PORT=3100
export DATABASE_PATH="$work/supportops.db"
go run ./tests/e2e/seed
go build -o "$work/supportops" ./cmd/supportops
"$work/supportops" &
server_pid=$!
wait "$server_pid"
