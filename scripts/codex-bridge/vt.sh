#!/usr/bin/env bash
# usage: vt.sh <git-ref>  — fresh worktree + fresh throwaway Postgres + scripts/check.sh
set -uo pipefail
export PATH="$HOME/.nvm/versions/node/v24.22.0/bin:/usr/local/go/bin:$PATH"
ref="${1:-origin/main}"
PGB="$HOME/pgwork/node_modules/@embedded-postgres/linux-x64/native"
export LD_LIBRARY_PATH="$PGB/lib"
run="$HOME/vtest/run-$(date +%H%M%S)"; mkdir -p "$run"
cd ~/vdev && git fetch -q origin '+refs/heads/*:refs/remotes/origin/*' && git worktree add -q --detach "$run/src" "$ref" || exit 90
port=$((55000 + RANDOM % 900))
"$PGB/bin/initdb" -D "$run/pg" -U vt -A trust >/dev/null || exit 91
"$PGB/bin/pg_ctl" -D "$run/pg" -o "-p $port -k $run -c listen_addresses=127.0.0.1 -c fsync=off" -l "$run/pg.log" -w start >/dev/null || { tail "$run/pg.log"; exit 92; }
cleanup(){ "$PGB/bin/pg_ctl" -D "$run/pg" stop -m immediate >/dev/null 2>&1; cd ~/vdev; git worktree remove --force "$run/src" 2>/dev/null; }
trap cleanup EXIT
export DATABASE_URL="postgres://vt@127.0.0.1:$port/postgres?sslmode=disable"
cd "$run/src/web" && npm ci --no-audit --no-fund >"$run/npm.log" 2>&1 || { tail -20 "$run/npm.log"; exit 93; }
cd "$run/src" && flock -w 1500 /tmp/vt-8080.lock bash scripts/check.sh 2>&1 | grep -v '^VISUAL_' > "$run/check.log"; rc=${PIPESTATUS[0]}
tail -60 "$run/check.log"; echo "VT_EXIT=$rc ref=$ref head=$(git -C "$run/src" rev-parse --short HEAD)"
exit $rc
