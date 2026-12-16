#!/usr/bin/env bash
# Upgrades a Docker Compose installation of Kpivia: backup, pull, migrate,
# restart, readiness check. Run it from this directory (next to
# docker-compose.yml and .env), as the user that runs docker compose:
#
#   ./update.sh              upgrade to the image in KPIVIA_IMAGE (default: latest)
#   ./update.sh 1.4.0        upgrade to that release (sets the image tag for this run)
#   ./update.sh --check      only report the running and the latest version
#
# It stops at the first failure and tells you how to roll back. It never
# touches the encryption keys, and no container gets access to the Docker
# socket. To pin a release permanently, set KPIVIA_IMAGE in .env.
set -euo pipefail
cd "$(dirname "$0")"

url="${KPIVIA_URL:-http://127.0.0.1:${KPIVIA_PORT:-8080}}"
compose=(docker compose)

say() { printf '==> %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

command -v docker >/dev/null || die "docker is not installed"
[ -f docker-compose.yml ] || die "run this script from the directory with docker-compose.yml"

running() { curl -fsS "$url/api/v1/version" 2>/dev/null | sed -n 's/.*"version":"\([^"]*\)".*/\1/p'; }

if [ "${1:-}" = "--check" ]; then
  say "running: $(running || true)"
  latest=$(curl -fsS "${KPIVIA_UPDATE_CHECK_URL:-https://api.github.com/repos/AxelBroberg/kpivia/releases/latest}" 2>/dev/null \
    | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -1)
  say "latest: ${latest:-unknown}"
  exit 0
fi

if [ -n "${1:-}" ]; then
  [[ "$1" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "version must look like 1.4.0"
  export KPIVIA_IMAGE="ghcr.io/axelbroberg/kpivia:$1"
fi

before=$(running || true)
say "running version: ${before:-not reachable}"

say "backing up the database to ./backups"
mkdir -p backups
"${compose[@]}" run --rm --user "$(id -u):$(id -g)" backup \
  || die "backup failed; nothing was changed"
newest=$(ls -t backups/*.dump 2>/dev/null | head -1)
[ -n "$newest" ] || die "no backup file found; nothing was changed"
say "backup: $newest"

rollback() {
  cat >&2 <<EOF

The upgrade did not complete. To roll back:
  1. Set KPIVIA_IMAGE in .env to the previous version${before:+ ($before)}.
  2. docker compose stop kpivia
  3. docker compose run --rm --user "\$(id -u):\$(id -g)" restore /$newest
  4. docker compose up -d --wait
Your backup is $newest.
EOF
  exit 1
}

say "pulling the new image"
"${compose[@]}" pull kpivia migrate || rollback
say "applying migrations and restarting"
"${compose[@]}" up -d --wait || rollback
say "checking readiness"
for _ in $(seq 1 30); do
  if curl -fsS "$url/readyz" >/dev/null 2>&1; then
    say "ready; now running version: $(running || echo unknown)"
    [ -z "${1:-}" ] || say "to keep this version on later restarts, set KPIVIA_IMAGE=$KPIVIA_IMAGE in .env"
    exit 0
  fi
  sleep 2
done
rollback
