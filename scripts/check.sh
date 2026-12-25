#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_URL:?Set DATABASE_URL to a fresh disposable PostgreSQL database}"
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
scratch="$(mktemp -d)"
server_pid=
cleanup() {
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT

cd "$root/api"
go vet ./...
go test -race -count=1 ./...
go build -o "$scratch/front-desk" .

cd "$root/web"
npm run build
FRONT_DESK_DEMO=1 FRONT_DESK_WEB_DIR="$root/web/out" "$scratch/front-desk" > "$scratch/server.log" 2>&1 &
server_pid=$!
ready=
for attempt in {1..40}; do
  if ! kill -0 "$server_pid" 2>/dev/null; then
    break
  fi
  if curl -fsS http://127.0.0.1:8080/api/patients >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep .25
done
if [[ -z "$ready" ]]; then
  cat "$scratch/server.log" >&2
  exit 1
fi
npm run e2e

# Staff workspace: restart the same synthetic server with staff sessions and the
# demo-only sign-in, then exercise the signed-in browser workflow.
kill "$server_pid" 2>/dev/null || true
wait "$server_pid" 2>/dev/null || true
FRONT_DESK_DEMO=1 FRONT_DESK_ACCESS_MODE=staff FRONT_DESK_DEMO_STAFF_LOGIN=1 FRONT_DESK_WEB_DIR="$root/web/out" "$scratch/front-desk" > "$scratch/staff-server.log" 2>&1 &
server_pid=$!
ready=
for attempt in {1..40}; do
  if curl -fsS http://127.0.0.1:8080/api/staff/demo-accounts >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep .25
done
if [[ -z "$ready" ]]; then
  cat "$scratch/staff-server.log" >&2
  exit 1
fi
node --test e2e/staff-workspace.mjs
node --test e2e/walkthrough.mjs
node --test e2e/a11y-smoke.mjs
node --test e2e/nursing-obs.mjs

# Real installation: no demo flags. A new database shows first-run setup; the
# administrator adds staff who sign in with their own passwords.
kill "$server_pid" 2>/dev/null || true
wait "$server_pid" 2>/dev/null || true
# The demo configured a facility; a new installation starts from an empty database.
(cd "$root/api" && go run ./testdata/resetschema)
FRONT_DESK_SETUP_TOKEN=first-run-test-token-0001 FRONT_DESK_WEB_DIR="$root/web/out" "$scratch/front-desk" > "$scratch/real-server.log" 2>&1 &
server_pid=$!
ready=
for attempt in {1..40}; do
  if curl -fsS http://127.0.0.1:8080/api/setup/status 2>/dev/null | grep -q '"setupRequired":true'; then
    ready=1
    break
  fi
  sleep .25
done
if [[ -z "$ready" ]]; then
  cat "$scratch/real-server.log" >&2
  exit 1
fi
FRONT_DESK_SETUP_TOKEN=first-run-test-token-0001 node --test e2e/first-run.mjs
