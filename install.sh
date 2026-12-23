#!/usr/bin/env bash
# One-command installer for Vaidyantra.
#
#   curl -fsSL https://raw.githubusercontent.com/Raktim94/Vaidyantra/main/install.sh | bash
#   (or, from a clone:  ./install.sh)
#
# Needs Docker with the compose plugin. Creates ./vaidyantra (or the current checkout),
# writes a .env with a random database password, starts the app + PostgreSQL, waits until
# it is healthy and prints the address and the one-time setup token. Safe to re-run: it
# never overwrites an existing .env and never touches stored data. No demo data is created.
set -euo pipefail

VERSION="${VAIDYANTRA_VERSION:-0.3.0}"
PORT="${VAIDYANTRA_PORT:-18080}"
RAW="https://raw.githubusercontent.com/Raktim94/Vaidyantra/main"

die() { echo "Error: $*" >&2; exit 1; }
command -v docker >/dev/null 2>&1 || die "Docker is not installed. See https://docs.docker.com/get-docker/ then re-run this script."
docker compose version >/dev/null 2>&1 || die "the 'docker compose' plugin was not found. Update Docker to a version that includes Compose v2."
docker info >/dev/null 2>&1 || die "Docker is not running, or your user cannot use it (on Linux add yourself to the 'docker' group, or run with sudo)."
command -v curl >/dev/null 2>&1 || die "curl is required."

here="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" 2>/dev/null && pwd || pwd)"
if [ -f "$here/compose.yaml" ] && [ -f "$here/Dockerfile" ]; then
  mode=source; dir="$here"
  compose=(docker compose -f compose.yaml)
else
  mode=release; dir="${VAIDYANTRA_DIR:-$PWD/vaidyantra}"
  mkdir -p "$dir"
  curl -fsSL "$RAW/deploy/release/compose.yaml" -o "$dir/compose.yaml" || die "could not download compose.yaml"
  compose=(docker compose -f compose.yaml)
fi
cd "$dir"

if [ ! -f .env ]; then
  if command -v openssl >/dev/null 2>&1; then pw="$(openssl rand -hex 16)"; else pw="$(head -c24 /dev/urandom | base64 | tr -dc 'a-zA-Z0-9' | head -c32)"; fi
  cat > .env <<ENV
DB_PASSWORD=$pw
VAIDYANTRA_PORT=$PORT
# 0.0.0.0 = reachable from other computers on your network; 127.0.0.1 = this machine only.
VAIDYANTRA_BIND=0.0.0.0
VAIDYANTRA_VERSION=$VERSION
ENV
  chmod 600 .env
  echo "Created .env with a random database password."
fi
# Read back the port the stack will really use.
PORT="$(sed -n 's/^VAIDYANTRA_PORT=//p' .env | tail -n 1)"; PORT="${PORT:-18080}"

if [ "$mode" = source ]; then
  echo "Building Vaidyantra and starting the stack (first run can take a few minutes)..."
  "${compose[@]}" up -d --build
else
  echo "Pulling Vaidyantra $VERSION and starting the stack..."
  "${compose[@]}" up -d --pull always
fi

host="${VAIDYANTRA_CHECK_HOST:-127.0.0.1}"
echo "Waiting for the app to come online..."
deadline=$((SECONDS + 120)); ready=false
while (( SECONDS < deadline )); do
  if curl -sf --max-time 5 "http://$host:$PORT/healthz" >/dev/null 2>&1; then ready=true; break; fi
  sleep 1
done
if [ "$ready" != true ]; then
  echo "The app did not respond within 120s. Check: (cd $dir && docker compose logs)" >&2
  exit 1
fi

token="$("${compose[@]}" logs app 2>/dev/null | sed -n 's/.*setup token: //p' | tail -n 1 | tr -d '[:space:]')"
echo
echo "Vaidyantra is running."
if curl -sf "http://$host:$PORT/api/setup/status" | grep -q '"setupRequired":true'; then
  echo "Open  http://localhost:$PORT   (from another computer: http://<this-machine>:$PORT)"
  echo "Then paste this one-time setup token and create your administrator:"
  echo "  ${token:-(not found: run  docker compose logs app | grep 'FIRST-RUN SETUP')}"
else
  echo "Open  http://localhost:$PORT  and sign in. Setup was already completed."
fi
echo "Folder: $dir   Stop: docker compose down   Update: re-run this script after setting VAIDYANTRA_VERSION in .env"
