#!/usr/bin/env bash
# Restores the demo to its snapshot: removes everything visitors created, resets
# demo passwords and lockouts. Run nightly by kpivia-demo-reset.timer; safe to run by hand.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -s snapshots/kpivia.dump ] && [ -s snapshots/meridian.dump ] || { echo "No snapshot; run bootstrap.sh first." >&2; exit 1; }

docker compose stop kpivia
psql() { docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U kpivia -d postgres "$@"; }
for db in kpivia meridian; do
  psql -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '$db' AND pid <> pg_backend_pid()" >/dev/null
  psql -c "DROP DATABASE IF EXISTS $db WITH (FORCE)"
  psql -c "CREATE DATABASE $db OWNER kpivia"
  docker compose exec -T postgres pg_restore -U kpivia -d "$db" --no-owner --exit-on-error < "snapshots/$db.dump"
done
# Grants inside meridian are in the dump; the connect right is database-level.
psql -c "REVOKE ALL ON DATABASE meridian FROM PUBLIC" -c "GRANT CONNECT ON DATABASE meridian TO meridian_ro"
# Uploaded files never outlive a reset (visitors and the owner may upload real data to this public server).
docker compose run --rm -T --no-deps --entrypoint sh data-init -c 'find /var/lib/kpivia -mindepth 1 -delete; chown 65532:65532 /var/lib/kpivia'
docker compose run --rm migrate     # a no-op unless the image was upgraded since the snapshot
docker compose start kpivia
echo "Demo reset at $(date -u +%FT%TZ)"
