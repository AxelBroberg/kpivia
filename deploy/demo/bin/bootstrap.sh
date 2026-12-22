#!/usr/bin/env bash
# One-shot setup of the public Kpivia demo on a fresh Ubuntu 24.04 server.
# Run as root over SSH (see deploy/demo/README.md):
#
#   curl -fsSL https://raw.githubusercontent.com/AxelBroberg/kpivia/main/deploy/demo/bin/bootstrap.sh -o bootstrap.sh
#   less bootstrap.sh        # read it first
#   sudo TUNNEL_TOKEN=... bash bootstrap.sh
#
# Safe to run again: existing secrets are kept. Nothing secret is stored in the repository.
set -euo pipefail

REPO="${KPIVIA_REPO:-https://github.com/AxelBroberg/kpivia.git}"
REF="${KPIVIA_REF:-main}"
DIR="${DEMO_DIR:-/opt/kpivia-demo}"
IMAGE_REMOTE="${KPIVIA_IMAGE_REMOTE:-ghcr.io/axelbroberg/kpivia:latest}"

[ "$(id -u)" = 0 ] || { echo "Run as root (sudo)." >&2; exit 1; }
. /etc/os-release; [ "$ID" = ubuntu ] || echo "Warning: written for Ubuntu 24.04, found $PRETTY_NAME." >&2

echo "==> Packages (docker, ufw, git, jq)"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl git jq ufw openssl unattended-upgrades >/dev/null
if ! command -v docker >/dev/null; then curl -fsSL https://get.docker.com | sh; fi

echo "==> 2 GB swapfile (safety net on a 2 GB server)"
if ! swapon --show | grep -q /swapfile; then
  [ -f /swapfile ] || { fallocate -l 2G /swapfile && chmod 600 /swapfile && mkswap /swapfile >/dev/null; }
  swapon /swapfile
  grep -q '^/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
  echo 'vm.swappiness=10' > /etc/sysctl.d/99-kpivia-demo.conf; sysctl -q -p /etc/sysctl.d/99-kpivia-demo.conf
fi

echo "==> Firewall: deny all incoming except SSH (the tunnel needs no open port)"
ufw default deny incoming >/dev/null
ufw default allow outgoing >/dev/null
ufw limit OpenSSH >/dev/null
ufw --force enable >/dev/null

echo "==> Code in $DIR"
if [ -d "$DIR/src/.git" ]; then git -C "$DIR/src" fetch -q origin "$REF" && git -C "$DIR/src" checkout -q FETCH_HEAD
else mkdir -p "$DIR" && git clone -q "$REPO" "$DIR/src" && git -C "$DIR/src" checkout -q "$REF"; fi
# The stack lives in a copy outside the checkout, so .env and snapshots survive updates.
mkdir -p "$DIR/stack"
cp -r "$DIR/src/deploy/demo/." "$DIR/stack/"
cd "$DIR/stack"

echo "==> Image"
if docker pull -q "$IMAGE_REMOTE" >/dev/null 2>&1; then IMAGE="$IMAGE_REMOTE"
else echo "No published image yet; building from source (a few minutes)."; docker build -q -t kpivia:demo "$DIR/src"; IMAGE=kpivia:demo; fi

echo "==> Secrets"
umask 077
if [ ! -f .env ]; then
  TUNNEL_TOKEN="${TUNNEL_TOKEN:-}"
  if [ -z "$TUNNEL_TOKEN" ]; then read -rsp "Cloudflare Tunnel token: " TUNNEL_TOKEN; echo; fi
  cat > .env <<ENV
KPIVIA_IMAGE=$IMAGE
POSTGRES_PASSWORD=$(openssl rand -hex 24)
DEMO_RO_PASSWORD=$(openssl rand -hex 24)
DEMO_ADMIN_PASSWORD=$(openssl rand -base64 24 | tr -d '/+=' | cut -c1-24)Aa1-
TUNNEL_TOKEN=$TUNNEL_TOKEN
ENV
else sed -i "s|^KPIVIA_IMAGE=.*|KPIVIA_IMAGE=$IMAGE|" .env; fi
mkdir -p -m 700 secrets snapshots
if [ ! -f secrets/encryption-keys ]; then
  docker run --rm "$IMAGE" keys generate > secrets/encryption-keys
  chmod 644 secrets/encryption-keys   # the server runs as uid 65532; the directory stays 700
fi
chmod 755 postgres-init/10-demo-db.sh bin/*.sh

if [ ! -f snapshots/kpivia.dump ]; then
  echo "==> First start: database, demo company, accounts"
  docker compose up -d --wait postgres
  docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U kpivia -d meridian < seed/meridian.sql
  docker compose run --rm migrate
  docker compose up -d --wait kpivia
  bin/provision.sh
  bin/snapshot.sh
fi

echo "==> Tunnel and nightly reset"
docker compose up -d
cat > /etc/systemd/system/kpivia-demo-reset.service <<UNIT
[Unit]
Description=Reset the Kpivia demo to its snapshot
[Service]
Type=oneshot
ExecStart=$DIR/stack/bin/reset.sh
UNIT
cat > /etc/systemd/system/kpivia-demo-reset.timer <<UNIT
[Unit]
Description=Nightly reset of the Kpivia demo
[Timer]
OnCalendar=*-*-* 03:30:00 UTC
Persistent=true
[Install]
WantedBy=timers.target
UNIT
systemctl daemon-reload
if [ -f .reset-disabled ]; then
  systemctl disable --now kpivia-demo-reset.timer >/dev/null 2>&1 || true
  echo "Nightly reset is switched off (marker .reset-disabled); bin/reset-timer.sh on turns it back on."
else
  systemctl enable --now kpivia-demo-reset.timer >/dev/null
fi

echo
echo "Done. Containers:"; docker compose ps --format 'table {{.Service}}\t{{.Status}}'
echo "Administrator login (keep private): admin@kpivia.com / $(grep ^DEMO_ADMIN_PASSWORD .env | cut -d= -f2)"
echo "Public demo logins are on the login page: viewer@demo.kpivia.com, analyst@demo.kpivia.com and analyst2@demo.kpivia.com."
echo "Next: in Cloudflare add the public hostname demo.kpivia.com -> http://kpivia:8080 to the tunnel (README step 3)."
