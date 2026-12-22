#!/usr/bin/env bash
# Saves the current state of both databases as the state the nightly reset restores.
set -euo pipefail
cd "$(dirname "$0")/.."
for db in kpivia meridian; do
  docker compose exec -T postgres pg_dump -U kpivia -Fc --no-owner "$db" > "snapshots/$db.dump.tmp"
  mv "snapshots/$db.dump.tmp" "snapshots/$db.dump"
done
# Uploaded files are deliberately not part of the snapshot: reset.sh empties them.
echo "Snapshot saved: $(ls -l snapshots | tail -n +2 | awk '{print $9" "$5}' | tr '\n' ' ')"
