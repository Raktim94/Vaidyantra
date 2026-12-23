#!/usr/bin/env bash
# Runs on 192.168.1.76. usage: vq.sh <dir> [go-test-regex] [e2e-file] [e2e-name-pattern]
# <dir> is a rsynced copy of a worktree (no node_modules). Fresh throwaway Postgres; stops everything at exit.
set -uo pipefail
export PATH="$HOME/.nvm/versions/node/v24.22.0/bin:$PATH"
PGB="$HOME/pgwork/node_modules/@embedded-postgres/linux-x64/native"; export LD_LIBRARY_PATH="$PGB/lib"
dir="$1"; gore="${2:-}"; e2e="${3:-}"; pat="${4:-}"
cd "$dir" || exit 2; export GOFLAGS=-buildvcs=false
[ -e web/node_modules ] || cp -a "$HOME/vtest/_shared/node_modules" web/node_modules
rm -rf .vq-pg; "$PGB/bin/initdb" -D .vq-pg -U vt -A trust >/dev/null || exit 91
port=$((57000 + RANDOM % 900))
"$PGB/bin/pg_ctl" -D .vq-pg -o "-p $port -k $PWD -c listen_addresses=127.0.0.1 -c fsync=off" -l .vq-pg.log -w start >/dev/null || exit 92
srv=
cleanup(){ [ -n "$srv" ] && kill "$srv" 2>/dev/null; "$PGB/bin/pg_ctl" -D .vq-pg stop -m immediate >/dev/null 2>&1; rm -rf .vq-pg .vq-pg.log .s.PGSQL*; }
trap cleanup EXIT
export DATABASE_URL="postgres://vt@127.0.0.1:$port/postgres?sslmode=disable"
rc=0
echo "== go vet/build"; (cd api && go vet ./... && go build -o /dev/null ./...) 2>&1 | tail -30 || rc=1
if [ -n "$gore" ]; then echo "== go test -run '$gore'"; (cd api && go test -race -count=1 -run "$gore" ./... 2>&1 | tail -60); [ "${PIPESTATUS[0]}" = 0 ] || true; fi
echo "== web build + tsc"; (cd web && npm run build 2>&1 | tail -6 && npx tsc --noEmit 2>&1 | tail -20)
if [ -n "$e2e" ]; then
  eport=$((58000 + RANDOM % 900))
  (cd api && go build -o ../.vq-fd .) || exit 3
  mode="FRONT_DESK_ACCESS_MODE=staff FRONT_DESK_DEMO_STAFF_LOGIN=1"; [ "$e2e" = front-desk.mjs ] && mode="FRONT_DESK_ACCESS_MODE="
  env FRONT_DESK_DEMO=1 $mode FRONT_DESK_LISTEN=127.0.0.1:$eport FRONT_DESK_WEB_DIR="$PWD/web/out" ./.vq-fd > .vq-server.log 2>&1 & srv=$!
  for i in $(seq 60); do curl -fs "http://127.0.0.1:$eport/api/patients" >/dev/null && break; sleep .5; done
  echo "== e2e $e2e ${pat:+(pattern: $pat)}"
  (cd web && FRONT_DESK_TEST_URL="http://127.0.0.1:$eport" STAFF_TEST_BASE_URL="http://127.0.0.1:$eport" node --test ${pat:+--test-name-pattern="$pat"} "e2e/$e2e" 2>&1 | grep -v '^VISUAL_' | grep -E "^(✔|✖)|ℹ (tests|pass|fail)|Error|expected|actual|locator|waiting for" | head -60)
  rm -f .vq-fd
fi
echo "== vq done"
