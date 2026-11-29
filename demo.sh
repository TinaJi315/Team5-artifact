#!/usr/bin/env bash
# Run the whole Team5 demo on this computer: database, API and website.
#
#   ./demo.sh            start everything (first run also loads demo data)
#   ./demo.sh reset      delete the demo database and start fresh
#
# Postgres: uses Docker (docker-compose.yml) unless DATABASE_URL is already set,
# in which case that database is used as is.
set -euo pipefail

cd "$(dirname "$0")"
ROOT=$(pwd)
API_PORT=${API_PORT:-8090}
WEB_PORT=${WEB_PORT:-3001}

need() { command -v "$1" >/dev/null 2>&1 || { echo "Missing: $1 ($2)" >&2; exit 1; }; }
need go "install Go 1.27+ from https://go.dev/dl/"
need node "install Node.js 20.9+ from https://nodejs.org/"
need npm "comes with Node.js"

in_use() { (echo >"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
for port in "$API_PORT" "$WEB_PORT"; do
  if in_use "$port"; then
    echo "Port $port is already in use (another copy running?). Stop it, or pick other ports:" >&2
    echo "  API_PORT=8091 WEB_PORT=3002 ./demo.sh" >&2
    exit 1
  fi
done

if [[ "${1:-}" == "reset" ]]; then
  if [[ -n "${DATABASE_URL:-}" ]]; then
    echo "reset only works with the Docker database; drop your own database by hand" >&2; exit 1
  fi
  need docker "install Docker Desktop from https://www.docker.com/"
  docker compose down -v
  rm -f backend/seed-accounts.md
  rm -rf backend/uploads
  echo "Demo data removed."
  shift
fi

if [[ -z "${DATABASE_URL:-}" ]]; then
  need docker "install Docker Desktop from https://www.docker.com/, or set DATABASE_URL to your own Postgres"
  echo "Starting Postgres in Docker…"
  docker compose up -d --wait db
  export DATABASE_URL="postgres://pcstore:pcstore@127.0.0.1:55432/pcstore?sslmode=disable"
fi

echo "Building the API…"
(cd backend && go build -o bin/pcstore ./cmd/pcstore)

if [[ ! -f backend/seed-accounts.md ]]; then
  echo "Loading demo data…"
  (cd backend && ./bin/pcstore seed)
fi

if [[ ! -d frontend/node_modules ]]; then
  echo "Installing website packages (first run only)…"
  (cd frontend && npm ci)
fi

export ADDR="127.0.0.1:$API_PORT"
export PUBLIC_URL="http://localhost:$WEB_PORT"
export API_URL="http://127.0.0.1:$API_PORT"

(cd backend && ./bin/pcstore) &
API_PID=$!
trap 'kill $API_PID 2>/dev/null || true' EXIT INT TERM

# Wait for the API before starting the website.
for _ in $(seq 1 60); do
  kill -0 "$API_PID" 2>/dev/null || { echo "The API stopped; see the messages above." >&2; exit 1; }
  in_use "$API_PORT" && break
  sleep 0.5
done
in_use "$API_PORT" || { echo "The API did not start on port $API_PORT." >&2; exit 1; }

cat <<EOF

  Team5 is starting on  http://localhost:$WEB_PORT
  Demo logins:          $ROOT/backend/seed-accounts.md
  Stop with Ctrl+C.

EOF
cd frontend
npx next dev -p "$WEB_PORT"
