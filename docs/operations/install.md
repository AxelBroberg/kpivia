# Installing Kpivia

Kpivia ships as a container image, `ghcr.io/axelbroberg/kpivia`, for linux/amd64 and linux/arm64, and as standalone binaries for Linux, macOS and Windows (amd64 and arm64) attached to each [GitHub release](https://github.com/AxelBroberg/kpivia/releases). PostgreSQL 18 is the only other service it needs.

The image is built on distroless (no shell, no package manager) and runs as the unprivileged user `65532:65532` (`nonroot`). It works with a read-only root filesystem, no Linux capabilities and `no-new-privileges`. Every release image is signed with cosign (keyless), carries a CycloneDX SBOM attestation and SLSA build provenance; see [Verifying a release](#verifying-a-release).

## Quick start with Docker Compose

Requirements: Docker Engine 24+ with the Compose plugin.

```sh
mkdir kpivia && cd kpivia
curl -fsSLO https://raw.githubusercontent.com/AxelBroberg/kpivia/main/deploy/compose/docker-compose.yml
curl -fsSL -o .env https://raw.githubusercontent.com/AxelBroberg/kpivia/main/deploy/compose/.env.example

# Set a strong database password (URL-safe characters only).
sed -i "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$(openssl rand -hex 32)/" .env
# Create the encryption keyring and back it up separately (see encryption.md).
# The directory keeps other host users out; the file must be readable by the
# container user (uid 65532).
mkdir -m 700 secrets
docker run --rm ghcr.io/axelbroberg/kpivia:latest keys generate > secrets/encryption-keys
chmod 644 secrets/encryption-keys

docker compose up -d --wait
curl -fsS http://127.0.0.1:8080/readyz     # {"checks":[{"name":"database","status":"ok"}],"status":"ok"}
```

Open http://127.0.0.1:8080. From a source checkout, `make compose-up` does the same with a locally built image (`make docker`) and creates `deploy/compose/.env` with a random password on first use, and `deploy/compose/secrets/encryption-keys` with a new keyring.

What the compose file sets up:

| Service | Details |
|---|---|
| `migrate` | One-shot job with the same image: `kpivia migrate up` applies pending database migrations and exits. Runs on every `docker compose up`; a no-op when the schema is current. |
| `kpivia` | Starts only after `migrate` succeeded (the server refuses to start with pending migrations). Published on `127.0.0.1:8080` only. Read-only root filesystem, `cap_drop: ALL`, `no-new-privileges`, tmpfs `/tmp`. Configured with `KPIVIA_*` variables, including `KPIVIA_DATABASE_URL` pointing at the bundled PostgreSQL. |
| `postgres` | PostgreSQL 18, data in the named volume `postgres-data`, SCRAM password authentication, data checksums, `pg_isready` healthcheck. Not published on the host; only on the `backend` network, which is `internal` (no outside access). |

Uploaded files and file-based data sources live in the named volume `kpivia-data` (`KPIVIA_DATA_DIR=/var/lib/kpivia`). If your `docker-compose.yml` predates it, copy that variable and volume from the current one. A reverse proxy in front of Kpivia may cap upload size below `KPIVIA_UPLOAD_MAX_MB` (nginx: `client_max_body_size`, 1 MB by default; Cloudflare free plan: 100 MB).

Database TLS: Kpivia verifies the database server certificate by default (`sslmode=verify-full`). The compose file sets `sslmode=disable` because the connection never leaves the internal `backend` network. When you point Kpivia at an external database, use `verify-full` (see [database.md](database.md)).

Metrics: set `KPIVIA_METRICS_ADDR=:9464` in `.env` to enable the Prometheus endpoint. The port is not published; scrape `http://kpivia:9464/metrics` from a container attached to the `backend` network. See [observability.md](observability.md).

Settings live in `.env` (see the comments in `.env.example`): the image (`KPIVIA_IMAGE`; pin a version and digest in production), the host address and port (`KPIVIA_BIND`, `KPIVIA_PORT`), logging and the database credentials. The encryption keyring is mounted as a compose secret from `secrets/encryption-keys` and read through `KPIVIA_ENCRYPTION_KEYS_FILE` ([encryption.md](encryption.md)). All server settings are listed in `internal/platform/config/config.go`.

### Exposing Kpivia

The compose file publishes the port on loopback only. To serve users, put a TLS-terminating reverse proxy (Caddy, nginx, Traefik, a cloud load balancer) in front of it, or set `KPIVIA_TLS_CERT_FILE` and `KPIVIA_TLS_KEY_FILE` (mount the files read-only) and `KPIVIA_BIND=0.0.0.0`.

### Update notices

Once a day Kpivia asks GitHub for the latest release and, when it is newer than the running version, shows people with the `settings.manage` permission (administrators) a banner with the release notes and the upgrade commands. The request is one unauthenticated `GET` to `KPIVIA_UPDATE_CHECK_URL` (default: the GitHub releases API for Kpivia) that carries only a `User-Agent: kpivia/<version>`; no instance data is sent. Releases whose notes contain a `Security:` line or a "Security" heading are flagged as security releases and the banner cannot be dismissed.

Set `KPIVIA_UPDATE_CHECK=false` to turn it off (air-gapped or privacy-sensitive installations), or point `KPIVIA_UPDATE_CHECK_URL` at an internal mirror that serves the same JSON. Local `dev` builds never report updates. Kpivia never updates itself; upgrading stays your decision (see below).

### Upgrading with the update script

`deploy/compose/update.sh` does the upgrade steps below in one go and stops at the first failure with rollback instructions: it takes a backup (the `backup` service), pulls the image, applies migrations and restarts (`docker compose up -d --wait`), then waits for `/readyz`. Run it from the directory with `docker-compose.yml`:

```sh
./update.sh --check   # running and latest version
./update.sh           # upgrade to the image in KPIVIA_IMAGE (default: latest)
./update.sh 1.4.0     # upgrade to a specific release
```

It is a plain script that you run yourself or from cron. No container gets access to the Docker socket, so Kpivia cannot upgrade itself from the browser, which is deliberate: the update notice in the admin banner tells you when to run it.

### Upgrading and backups

```sh
# Upgrade: change KPIVIA_IMAGE in .env (or pull a moving tag), then
# (the migrate job applies the new release's migrations before kpivia starts)
docker compose pull && docker compose up -d --wait

# Back up the database into ./backups (run as yourself so the file is yours)
docker compose run --rm --user "$(id -u):$(id -g)" backup

# Restore (replaces the data in the dump; stop kpivia first)
docker compose stop kpivia
docker compose run --rm --user "$(id -u):$(id -g)" restore /backups/kpivia-<time>.dump
docker compose run --rm migrate && docker compose up -d --wait
```

The `backup` and `restore` services use the PostgreSQL client tools of the pinned PostgreSQL image, because the Kpivia image is distroless and ships none. The database dump does not contain uploaded files: back up the `kpivia-data` volume too. Back up `secrets/encryption-keys` separately; a dump without it cannot decrypt stored secrets.

Moving to a new PostgreSQL major version requires `pg_upgrade` or a dump and restore; the PostgreSQL image is pinned for that reason.

## Health checks

The image deliberately has no shell or HTTP client, so it declares no Docker `HEALTHCHECK` and the compose service has none. Probe the server over HTTP from outside the container instead:

| Endpoint | Meaning |
|---|---|
| `GET /healthz` | Liveness: the process is up and serving. 200 when healthy. |
| `GET /readyz` | Readiness: dependencies (such as the database) are usable. 200 when ready, 503 otherwise. |

For example, in Kubernetes:

```yaml
securityContext:
  runAsNonRoot: true
  readOnlyRootFilesystem: true
  allowPrivilegeEscalation: false
  capabilities: { drop: [ALL] }
livenessProbe:
  httpGet: { path: /healthz, port: 8080 }
  periodSeconds: 10
readinessProbe:
  httpGet: { path: /readyz, port: 8080 }
  periodSeconds: 5
```

Mount an `emptyDir` at `/tmp` when the root filesystem is read-only. On Kubernetes, use the [Helm chart](kubernetes.md), which does this for you. Otherwise run `kpivia migrate up` (same image, `args: [migrate, up]`) as an init container or a Job before the new version starts, or set `KPIVIA_DATABASE_AUTO_MIGRATE=true`.

## Verifying a release

Releases are built by the [`release` workflow](../../.github/workflows/release.yml) on GitHub-hosted runners. Verify before you deploy; replace `0.1.0` with the version you install, and prefer deploying by digest (`ghcr.io/axelbroberg/kpivia@sha256:...`) once verified.

### Container image signature (cosign)

```sh
cosign verify ghcr.io/axelbroberg/kpivia:0.1.0 \
  --certificate-identity https://github.com/AxelBroberg/kpivia/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

This checks that the image was signed by the release workflow of this repository, running on `main`, and that the signature is recorded in the public Sigstore transparency log.

### SBOM (CycloneDX)

```sh
cosign verify-attestation ghcr.io/axelbroberg/kpivia:0.1.0 \
  --type cyclonedx \
  --certificate-identity https://github.com/AxelBroberg/kpivia/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  | jq -r '.payload' | base64 -d | jq '.predicate' > kpivia-sbom.cdx.json
```

The same SBOM is attached to the GitHub release as `kpivia_<version>_sbom.cdx.json`. Feed it to your vulnerability scanner, for example `grype sbom:kpivia-sbom.cdx.json`.

### Build provenance (SLSA)

```sh
gh attestation verify oci://ghcr.io/axelbroberg/kpivia:0.1.0 \
  --repo AxelBroberg/kpivia \
  --signer-workflow AxelBroberg/kpivia/.github/workflows/release.yml
```

### Binaries

Download the binary for your platform and `kpivia_<version>_checksums.txt` from the release, then:

```sh
sha256sum --check --ignore-missing kpivia_0.1.0_checksums.txt
gh attestation verify kpivia_0.1.0_linux_amd64 \
  --repo AxelBroberg/kpivia \
  --signer-workflow AxelBroberg/kpivia/.github/workflows/release.yml
```

On macOS use `shasum -a 256 --check --ignore-missing`. Run `kpivia migrate up`, then `kpivia serve`, with `KPIVIA_DATABASE_URL` set; it listens on `127.0.0.1:8080` unless `KPIVIA_HTTP_ADDR` says otherwise.

## Building the image yourself

```sh
make docker                                   # kpivia:dev for the host platform
docker buildx build --platform linux/amd64,linux/arm64 -t kpivia:dev .
```

The `Dockerfile` builds the web UI with pnpm, compiles the Go binary with the UI embedded (`-tags embedui -trimpath`, version information via `-ldflags`) and with cgo for the embedded DuckDB engine, and copies it into `gcr.io/distroless/cc-debian13:nonroot`. `--build-arg CGO_ENABLED=0` builds a fully static binary on `gcr.io/distroless/static-debian13:nonroot` instead; that binary cannot open DuckDB sources or uploaded files.

Release binaries for Linux (amd64, arm64) include DuckDB. The macOS and Windows binaries are built without cgo, because cgo cannot be cross-compiled from the Linux release runner: they work for every other data source, but DuckDB sources and uploaded files report that the binary was built without cgo. Use the container image or a Linux binary when you need them.

## Default language

`KPIVIA_DEFAULT_LANGUAGE` sets the UI language for people who have not chosen one (`en`, `sv`, `de`, `fr`, `nl`, or the Belgian variants `nl-BE`, `fr-BE`, `de-BE`). Unset, the browser language decides. A person's own choice in the language menu always wins and is stored in their browser.

## In-app help links

The web app has a **Help** button and short first-use tips that open the matching page of the [user guide](../user-guide/index.md). `KPIVIA_DOCS_URL` is the base URL of that guide, by default the published guide at `https://axelbroberg.github.io/kpivia/user-guide`. Pages are expected at `<url>/<page>` (the site uses clean URLs, so a plain file server needs a rule such as nginx `try_files $uri $uri.html`) and the Swedish pages under `<url>/sv/`; other languages use the English pages.

For a self-hosted or offline installation, build the documentation site (`site/`) and serve it inside your network, then set `KPIVIA_DOCS_URL` to its user guide address, for example `https://docs.example.com/kpivia/user-guide`. Set it to `off` to hide the help button and tips.

The links are ordinary links that a person opens in a new tab. Neither the server nor the browser fetches anything from this address, nothing is sent to it from the app, and the content security policy is unchanged.

## Offline dashboard snapshots

Kpivia is an installable web app (PWA): the application shell is cached so it opens without a connection. Data is **not** cached unless you allow it. Set `KPIVIA_OFFLINE_SNAPSHOTS=true` to let administrators enable encrypted offline snapshots per dashboard (`PUT /api/v1/dashboards/{id}/offline`, needs `settings.manage`, audited). Dashboards that show data a viewer's row or column policies restrict are excluded unless the administrator allows them explicitly. A device keeps a snapshot for `KPIVIA_OFFLINE_SNAPSHOT_RETENTION` (default `24h`, at most `168h`) and deletes it on sign-out. Read the data-at-rest and GDPR notes in ADR-0036 (`docs/adr/0036-pwa-and-offline-snapshots.md`) and `docs/security-compliance.md` before turning it on.
