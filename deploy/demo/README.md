# Public demo (demo.kpivia.com)

A self-contained stack for a public, read-mostly demo of Kpivia with fictional data ("Meridian Tech", a made-up technology reseller). Tracks issue #191.

```
visitor -> Cloudflare (HTTPS, DDoS, rate limiting) -> Tunnel -> cloudflared -> kpivia -> postgres
                                                     (outbound only; no open web ports on the server)
```

## What is locked down

| Concern | How |
| --- | --- |
| Inbound exposure | No ports published by Docker. `ufw` denies everything except SSH (rate limited). Traffic arrives only through the outbound Cloudflare Tunnel. |
| Accounts | Two public accounts with the built-in **Viewer** and **Analyst** roles: no SQL, no model editing, no data source management, no user or settings access, no API tokens. The administrator password is random and only on the server (`.env`). Credentials of the two public accounts are shown on kpivia.com's demo page. |
| Data | Kpivia queries the demo database with `meridian_ro`: a `SELECT`-only, read-only role. Write-back and input tables have no data source to write to. Data sources can only reach the demo database (`KPIVIA_DATASOURCE_EGRESS_ALLOW`). |
| Outgoing email | Disabled (no SMTP configured); report recipients are restricted to `demo.invalid` even if SMTP were added. |
| Other outbound calls | Update check off, Have I Been Pwned off. The internal network has no internet access. |
| Abuse | Cloudflare rate limit (step 4 below), sign-in lockout after 10 failures, 15 s statement timeout, memory caps on every container (app 1 GB, database 512 MB) and a 2 GB swapfile. |
| Cleanup | Unless switched off with `bin/reset-timer.sh off`, nightly at 03:30 UTC everything is restored from a snapshot: anything visitors saved, changed passwords and lockouts disappear. Uploaded files (CSV, Excel; at most 400 MB each) live on their own volume that the reset always empties, and snapshots never contain them. |
| Secrets | Generated on the server by `bootstrap.sh` into `.env` and `secrets/` (both mode 600/700, never committed). |

## Setup (about 20 minutes, once)

You need: a server (Ubuntu 24.04, at least 1 vCPU / 2 GB, e.g. Hetzner CPX12 in Helsinki), SSH access as root, and the kpivia.com zone on Cloudflare.

### 1. Create the Cloudflare Tunnel

1. Cloudflare dashboard, **Zero Trust** (left sidebar; pick the free plan the first time), **Networks**, **Tunnels**, **Create a tunnel**.
2. Choose **Cloudflared**, name it `kpivia-demo`, save.
3. On the "Install connector" screen, pick **Docker** and copy the long token that follows `--token` (starts with `eyJ`). Treat it as a password. Do not run the command shown; bootstrap does that.

### 2. Run the script on the server

```sh
ssh root@<server-ip>
curl -fsSL https://raw.githubusercontent.com/AxelBroberg/kpivia/main/deploy/demo/bin/bootstrap.sh -o bootstrap.sh
less bootstrap.sh                 # read it; press q to leave
bash bootstrap.sh                 # paste the tunnel token when asked (input is hidden)
```

It installs Docker and the firewall, builds or pulls Kpivia, creates secrets, loads the demo company, creates the accounts and dashboards, snapshots the result and installs the nightly reset. It prints the administrator password at the end: save it in your password manager. Run it again any time to update the demo to the latest `main` (existing secrets and the snapshot are kept; delete `/opt/kpivia-demo/stack/snapshots` first to re-provision from scratch).

### 3. Point the hostname at the tunnel

Back in the tunnel (Zero Trust, Networks, Tunnels, `kpivia-demo`, **Published application routes**, **Add**):

- Subdomain `demo`, domain `kpivia.com`, path empty
- Service type **HTTP**, URL `kpivia:8080`

Cloudflare creates the DNS record itself. Within a minute `https://demo.kpivia.com` loads. The tunnel shows **Healthy** once the server is connected.

### Alternative: tunnel without a token (CLI-managed)

If you cannot use the dashboard token (this is how the first demo went live), create the tunnel from the server instead. Run in `/opt/kpivia-demo/stack` after `bootstrap.sh` has started (give it any non-empty `TUNNEL_TOKEN` in `.env`):

```sh
mkdir -p ../cloudflared && chown 65532:65532 ../cloudflared
CF="docker run --rm -it -v /opt/kpivia-demo/cloudflared:/home/nonroot/.cloudflared cloudflare/cloudflared:2025.11.1"
$CF tunnel login                                  # open the printed URL, pick kpivia.com
$CF tunnel create kpivia-demo-server              # prints the tunnel id
$CF tunnel route dns kpivia-demo-server demo.kpivia.com
cat > ../cloudflared/config.yml <<'YML'
tunnel: <tunnel id>
credentials-file: /etc/cloudflared/<tunnel id>.json
ingress:
  - hostname: demo.kpivia.com
    service: http://kpivia:8080
  - service: http_status:404
YML
rm ../cloudflared/cert.pem                        # the account-wide login is no longer needed
cat > docker-compose.override.yml <<'YML'
services:
  cloudflared:
    command: [tunnel, --no-autoupdate, --config, /etc/cloudflared/config.yml, run]
    environment: !reset {}
    volumes:
      - ../cloudflared:/etc/cloudflared:ro
YML
docker compose up -d cloudflared
```

The credentials file stays on the server and is mounted read-only. Skip steps 1 and 3 above when you use this route.

### 4. Rate limiting and bot protection (Cloudflare, free plan)

Dashboard, `kpivia.com`, **Security**, **WAF**, **Rate limiting rules**, **Create rule**:

- Name `demo sign-in`; if *Hostname equals* `demo.kpivia.com` *and URI Path equals* `/api/v1/auth/login`; 5 requests per 10 seconds per IP; action **Block** for 10 seconds (free plan limits apply).

Also under **Security**, **Settings**, set **Security level** to Medium and turn on **Bot Fight Mode**.

### 5. Check

Open https://demo.kpivia.com and sign in as `viewer@demo.kpivia.com`, `analyst@demo.kpivia.com` or `analyst2@demo.kpivia.com` (a second Analyst, so two visitors can build side by side; password `meridian-demo-2026`), then merge the "Try the demo" website change (see below).

## Operating it

The nightly reset can be switched off and on again: `bin/reset-timer.sh off|on|status` (as root, in `/opt/kpivia-demo/stack`). While it is off nothing is restored or deleted, so visitors' work piles up and uploaded files stay; turning it on again makes the next 03:30 UTC run restore the last snapshot (databases) and delete all uploaded files, so take a snapshot first with `bin/snapshot.sh` if you want to keep the current databases. Re-running `bootstrap.sh` respects the switch.

```sh
cd /opt/kpivia-demo/stack
docker compose ps                      # status
docker compose logs -f kpivia          # app logs
bin/reset.sh                           # reset to the snapshot now
bin/snapshot.sh                        # make the current state the new baseline (after editing the demo content as admin)
systemctl list-timers kpivia-demo-reset.timer
```

Changing the demo content: edit `analytics/` in this directory (models and dashboards as YAML, see docs/semantic/git-sync.md) and the dataset in `seed/meridian.sql`, merge, then delete the snapshot directory and run `bootstrap.sh` again. Or edit as the administrator in the UI and run `bin/snapshot.sh`.

Stop everything: `docker compose down` (add `-v` to delete the database). Remove the tunnel route in Cloudflare to take the site offline immediately.

## Files

| Path | Purpose |
| --- | --- |
| `docker-compose.yml` | Kpivia, PostgreSQL 18, cloudflared. No published ports. |
| `bin/bootstrap.sh` | One-time server setup, run over SSH. |
| `bin/provision.sh` | Creates admin, data source, models, dashboards, demo accounts through the API and `kpivia content push`. |
| `bin/snapshot.sh`, `bin/reset.sh` | Save and restore the baseline; reset is scheduled nightly. |
| `bin/reset-timer.sh` | Turn the nightly reset on or off. |
| `postgres-init/` | Creates the demo database and its read-only role. |
| `seed/meridian.sql` | Deterministic fictional dataset (480 customers, 12 products, 9,000 orders). |
| `analytics/` | Semantic model and, in `content/`, the Sales questions, overview dashboard and example documents (Q4 sales review, Meridian Tech sales report), pushed by `provision.sh` through content sync. |

## Sizing

Tuned for a 2 GB, 1 vCPU server: PostgreSQL uses small buffers and no parallel workers, the app is capped at 6 database connections, a 48 MB result cache and one CPU thread, and extracts (DuckDB) are off. First install builds the image from source when no published image exists; that needs the swapfile and takes several minutes. The image build raises Node's heap limit itself (`WEB_BUILD_HEAP_MB`, default 1536 in the Dockerfile), so no patched Dockerfile is needed on the server. The demo's swapfile covers the rest. It will feel slower than a bigger server under many simultaneous visitors; resize the server in Hetzner (CPX22) if it does.
